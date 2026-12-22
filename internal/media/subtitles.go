package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"litemedia/internal/domain"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	asrChunkSec         = 30
	asrLookaheadChunks  = 8 // Generate up to 4 minutes ahead of current playback position
	asrSessionIdleLimit = 2 * time.Minute
)

type cachedSubFile struct {
	Language string               `json:"language"`
	Source   string               `json:"source"`
	Complete bool                 `json:"complete"`
	DoneMap  map[int]bool         `json:"done_chunks,omitempty"`
	Cues     []domain.SubtitleCue `json:"cues"`
}

type subJob struct {
	id          string
	absPath     string
	durationSec float64

	mu           sync.Mutex
	focusChunk   int
	lastAccess   time.Time
	running      bool
	complete     bool
	source       string
	language     string
	lastErr      string
	doneChunks   map[int]bool
	cues         []domain.SubtitleCue
}

// SubtitleManager coordinates:
// 1) cached RU subtitles on disk (<stateDir>/subs/<id>.json)
// 2) sidecar (.ru.srt/.srt/.vtt) or embedded MKV/MP4 subtitle extraction + free translation
// 3) real-time seek-prioritized 30s chunked local faster-whisper ASR + free translation
type SubtitleManager struct {
	ffmpegBin  string
	dir        string
	asrURL     string
	asrClient  *http.Client
	translator *FreeTranslator

	mu   sync.Mutex
	jobs map[string]*subJob
}

func NewSubtitleManager(stateDir, asrURL, openRouterKey, openRouterModel string) (*SubtitleManager, error) {
	dir := filepath.Join(stateDir, "subs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		bin = "ffmpeg"
	}
	return &SubtitleManager{
		ffmpegBin:  bin,
		dir:        dir,
		asrURL:     strings.TrimRight(strings.TrimSpace(asrURL), "/"),
		asrClient:  &http.Client{Timeout: 90 * time.Second},
		translator: NewFreeTranslator(openRouterKey, openRouterModel),
		jobs:       make(map[string]*subJob),
	}, nil
}

func (m *SubtitleManager) cachePath(id string) string {
	return filepath.Join(m.dir, id+".ru.json")
}

func (m *SubtitleManager) loadCache(id string) (*cachedSubFile, bool) {
	raw, err := os.ReadFile(m.cachePath(id))
	if err != nil {
		return nil, false
	}
	var c cachedSubFile
	if json.Unmarshal(raw, &c) != nil {
		return nil, false
	}
	if c.DoneMap == nil {
		c.DoneMap = make(map[int]bool)
	}
	return &c, true
}

func (m *SubtitleManager) saveCache(id string, c cachedSubFile) {
	raw, err := json.Marshal(c)
	if err != nil {
		return
	}
	tmp := m.cachePath(id) + ".tmp"
	if os.WriteFile(tmp, raw, 0o644) == nil {
		_ = os.Rename(tmp, m.cachePath(id))
	}
}

func (m *SubtitleManager) StartOrPrioritize(id, absPath string, durationSec, fromSec float64) domain.SubtitleResponse {
	if fromSec < 0 {
		fromSec = 0
	}
	targetChunk := int(fromSec) / asrChunkSec

	m.mu.Lock()
	job, exists := m.jobs[id]
	if !exists {
		job = &subJob{
			id:          id,
			absPath:     absPath,
			durationSec: durationSec,
			focusChunk:  targetChunk,
			lastAccess:  time.Now(),
			doneChunks:  make(map[int]bool),
		}
		if cached, ok := m.loadCache(id); ok {
			job.cues = cached.Cues
			job.complete = cached.Complete
			job.source = cached.Source
			job.language = cached.Language
			job.doneChunks = cached.DoneMap
		}
		m.jobs[id] = job
	}
	m.mu.Unlock()

	job.mu.Lock()
	if durationSec > 0 && job.durationSec <= 0 {
		job.durationSec = durationSec
	}
	job.focusChunk = targetChunk
	job.lastAccess = time.Now()
	job.lastErr = ""
	shouldStart := !job.complete && !job.running
	if shouldStart {
		job.running = true
	}
	resp := job.snapshotLocked()
	job.mu.Unlock()

	if shouldStart {
		go m.runJob(job)
	}
	return resp
}

func (m *SubtitleManager) Poll(id string, posSec float64) domain.SubtitleResponse {
	m.mu.Lock()
	job, exists := m.jobs[id]
	m.mu.Unlock()

	if !exists {
		if cached, ok := m.loadCache(id); ok {
			return domain.SubtitleResponse{
				Ready:      len(cached.Cues) > 0 || cached.Complete,
				Generating: false,
				Language:   cached.Language,
				Source:     cached.Source,
				Cues:       nonNilCues(cached.Cues),
			}
		}
		return domain.SubtitleResponse{Ready: false, Generating: false, Cues: []domain.SubtitleCue{}}
	}

	job.mu.Lock()
	job.lastAccess = time.Now()
	if posSec >= 0 {
		job.focusChunk = int(posSec) / asrChunkSec
	}
	shouldWake := !job.complete && !job.running && job.lastErr == ""
	if shouldWake {
		job.running = true
	}
	resp := job.snapshotLocked()
	job.mu.Unlock()

	if shouldWake {
		go m.runJob(job)
	}
	return resp
}

func (m *SubtitleManager) WebVTT(id string) (string, bool) {
	resp := m.Poll(id, -1)
	if len(resp.Cues) == 0 {
		return "", false
	}
	return formatWebVTT(resp.Cues), true
}

func (j *subJob) snapshotLocked() domain.SubtitleResponse {
	cues := make([]domain.SubtitleCue, len(j.cues))
	copy(cues, j.cues)
	return domain.SubtitleResponse{
		Ready:      len(cues) > 0 || j.complete,
		Generating: j.running,
		Language:   j.language,
		Source:     j.source,
		Error:      j.lastErr,
		Cues:       cues,
	}
}

func (m *SubtitleManager) runJob(job *subJob) {
	defer func() {
		job.mu.Lock()
		job.running = false
		job.mu.Unlock()
	}()

	ctx := context.Background()

	// Step 1: Check sidecar or embedded subtitles before falling back to ASR
	job.mu.Lock()
	alreadyHasASR := len(job.doneChunks) > 0
	job.mu.Unlock()

	if !alreadyHasASR {
		if cues, src, ok := m.tryExtractTextSubtitles(ctx, job.absPath); ok && len(cues) > 0 {
			texts := make([]string, len(cues))
			for i, c := range cues {
				texts[i] = c.Text
			}
			translated := m.translateOfflineOrExternal(ctx, texts)
			for i := range cues {
				cues[i].Text = translated[i]
			}
			job.mu.Lock()
			job.cues = cues
			job.source = src
			job.language = "ru"
			job.complete = true
			job.mu.Unlock()
			m.saveCache(job.id, cachedSubFile{
				Language: "ru",
				Source:   src,
				Complete: true,
				Cues:     cues,
			})
			log.Printf("[subs] Ready from %s (%d cues) for %s", src, len(cues), job.id)
			return
		}
	}

	// Step 2: Real-time chunked local faster-whisper ASR + free Russian translation
	if m.asrURL == "" {
		job.mu.Lock()
		job.lastErr = "ASR service not configured and video has no embedded subtitles"
		job.mu.Unlock()
		return
	}

	for {
		job.mu.Lock()
		if time.Since(job.lastAccess) > asrSessionIdleLimit {
			// Pause quietly when user stops watching; resumes automatically if polled again
			job.mu.Unlock()
			return
		}
		dur := job.durationSec
		if dur <= 0 {
			dur = 7200 // Safe upper bound until EOF
		}
		totalChunks := int(math.Ceil(dur / float64(asrChunkSec)))
		if totalChunks < 1 {
			totalChunks = 1
		}
		focus := job.focusChunk
		if focus < 0 {
			focus = 0
		}
		if focus >= totalChunks {
			focus = totalChunks - 1
		}
		windowEnd := focus + asrLookaheadChunks
		if windowEnd > totalChunks {
			windowEnd = totalChunks
		}

		nextChunk := -1
		for c := focus; c < windowEnd; c++ {
			if !job.doneChunks[c] {
				nextChunk = c
				break
			}
		}
		if nextChunk == -1 {
			// Check if entire file is done
			allDone := true
			for c := 0; c < totalChunks; c++ {
				if !job.doneChunks[c] {
					allDone = false
					break
				}
			}
			if allDone {
				job.complete = true
				m.persistJobLocked(job)
			}
			job.mu.Unlock()
			return
		}
		job.mu.Unlock()

		startSec := float64(nextChunk * asrChunkSec)
		wavBytes, err := m.extractAudioChunk(ctx, job.absPath, startSec, asrChunkSec)
		if err != nil || len(wavBytes) < 1000 {
			// Likely past EOF on unprobed video — mark remaining as complete
			job.mu.Lock()
			job.doneChunks[nextChunk] = true
			if len(wavBytes) < 1000 && nextChunk > 0 {
				job.complete = true
			}
			m.persistJobLocked(job)
			job.mu.Unlock()
			continue
		}

		lang, alreadyRU, rawCues, err := m.transcribeChunk(ctx, wavBytes)
		if err != nil {
			log.Printf("[subs] ASR chunk %d failed for %s: %v", nextChunk, job.id, err)
			job.mu.Lock()
			job.lastErr = "ASR error: " + err.Error()
			job.mu.Unlock()
			return
		}

		if len(rawCues) > 0 {
			if !alreadyRU {
				texts := make([]string, len(rawCues))
				for i, c := range rawCues {
					texts[i] = c.Text
				}
				translated := m.translator.TranslateBatchToRU(ctx, texts)
				for i := range rawCues {
					rawCues[i].Text = translated[i]
				}
			}
			for i := range rawCues {
				rawCues[i].Start += startSec
				rawCues[i].End += startSec
			}
		}

		job.mu.Lock()
		job.doneChunks[nextChunk] = true
		job.source = "asr"
		if lang != "" && job.language == "" {
			job.language = lang
		}
		if len(rawCues) > 0 {
			job.cues = append(job.cues, rawCues...)
			sort.Slice(job.cues, func(i, j int) bool {
				return job.cues[i].Start < job.cues[j].Start
			})
		}
		m.persistJobLocked(job)
		job.mu.Unlock()
		log.Printf("[subs] Chunk %d (%.0fs) -> %d RU cues (src=%s) for %s", nextChunk, startSec, len(rawCues), lang, job.id)
	}
}

func (m *SubtitleManager) translateOfflineOrExternal(ctx context.Context, lines []string) []string {
	if m.asrURL != "" {
		body, _ := json.Marshal(map[string]any{"lines": lines})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.asrURL+"/translate", bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			if resp, err := m.asrClient.Do(req); err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					var parsed struct {
						Lines []string `json:"lines"`
					}
					if json.NewDecoder(resp.Body).Decode(&parsed) == nil && len(parsed.Lines) == len(lines) {
						return parsed.Lines
					}
				}
			}
		}
	}
	return m.translator.TranslateBatchToRU(ctx, lines)
}

func (m *SubtitleManager) persistJobLocked(job *subJob) {
	doneCopy := make(map[int]bool, len(job.doneChunks))
	for k, v := range job.doneChunks {
		doneCopy[k] = v
	}
	cuesCopy := make([]domain.SubtitleCue, len(job.cues))
	copy(cuesCopy, job.cues)
	m.saveCache(job.id, cachedSubFile{
		Language: job.language,
		Source:   job.source,
		Complete: job.complete,
		DoneMap:  doneCopy,
		Cues:     cuesCopy,
	})
}

func (m *SubtitleManager) extractAudioChunk(ctx context.Context, src string, startSec float64, durSec int) ([]byte, error) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.2f", startSec),
		"-t", strconv.Itoa(durSec),
		"-i", src,
		"-vn", "-sn", "-dn",
		"-ac", "1", "-ar", "16000",
		"-f", "wav", "pipe:1",
	}
	cmd := exec.CommandContext(runCtx, m.ffmpegBin, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (m *SubtitleManager) transcribeChunk(ctx context.Context, wavBytes []byte) (string, bool, []domain.SubtitleCue, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.asrURL+"/transcribe", bytes.NewReader(wavBytes))
	if err != nil {
		return "", false, nil, err
	}
	req.Header.Set("Content-Type", "audio/wav")
	resp, err := m.asrClient.Do(req)
	if err != nil {
		return "", false, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false, nil, fmt.Errorf("ASR HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Language     string               `json:"language"`
		TranslatedRU bool                 `json:"translated_ru"`
		Cues         []domain.SubtitleCue `json:"cues"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", false, nil, err
	}
	return parsed.Language, parsed.TranslatedRU, parsed.Cues, nil
}

func (m *SubtitleManager) tryExtractTextSubtitles(ctx context.Context, videoPath string) ([]domain.SubtitleCue, string, bool) {
	base := strings.TrimSuffix(videoPath, filepath.Ext(videoPath))
	candidates := []string{
		base + ".ru.vtt", base + ".ru.srt",
		base + ".vtt", base + ".srt",
		base + ".en.vtt", base + ".en.srt",
	}
	for _, p := range candidates {
		if raw, err := os.ReadFile(p); err == nil && len(raw) > 20 {
			if cues := parseSubtitlesText(string(raw)); len(cues) > 0 {
				return cues, "sidecar", true
			}
		}
	}

	// Try extracting first embedded text subtitle track via ffmpeg -> WebVTT
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, m.ffmpegBin,
		"-hide_banner", "-loglevel", "error",
		"-i", videoPath,
		"-map", "0:s:0",
		"-f", "webvtt", "pipe:1",
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err == nil && out.Len() > 20 {
		if cues := parseSubtitlesText(out.String()); len(cues) > 0 {
			return cues, "embedded", true
		}
	}
	return nil, "", false
}

var (
	tsLineRe = regexp.MustCompile(`(\d{1,2}:)?\d{2}:\d{2}[.,]\d{3}\s*-->\s*(\d{1,2}:)?\d{2}:\d{2}[.,]\d{3}`)
	htmlTagRe = regexp.MustCompile(`<[^>]+>|\{[^}]+\}`)
)

func parseSubtitlesText(raw string) []domain.SubtitleCue {
	raw = strings.TrimPrefix(raw, "\uFEFF")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	blocks := strings.Split(raw, "\n\n")
	var cues []domain.SubtitleCue
	for _, blk := range blocks {
		lines := strings.Split(strings.TrimSpace(blk), "\n")
		tsIdx := -1
		for i, l := range lines {
			if tsLineRe.MatchString(l) {
				tsIdx = i
				break
			}
		}
		if tsIdx < 0 || tsIdx+1 >= len(lines) {
			continue
		}
		parts := strings.Split(lines[tsIdx], "-->")
		if len(parts) < 2 {
			continue
		}
		start, ok1 := parseTimestamp(strings.TrimSpace(parts[0]))
		endPart := strings.Fields(strings.TrimSpace(parts[1]))
		if len(endPart) == 0 {
			continue
		}
		end, ok2 := parseTimestamp(endPart[0])
		if !ok1 || !ok2 {
			continue
		}
		text := strings.TrimSpace(htmlTagRe.ReplaceAllString(strings.Join(lines[tsIdx+1:], " "), ""))
		if text == "" {
			continue
		}
		cues = append(cues, domain.SubtitleCue{Start: start, End: end, Text: text})
	}
	return cues
}

func parseTimestamp(s string) (float64, bool) {
	s = strings.ReplaceAll(s, ",", ".")
	parts := strings.Split(s, ":")
	if len(parts) == 2 {
		m, e1 := strconv.Atoi(parts[0])
		sec, e2 := strconv.ParseFloat(parts[1], 64)
		if e1 != nil || e2 != nil {
			return 0, false
		}
		return float64(m)*60 + sec, true
	}
	if len(parts) == 3 {
		h, e0 := strconv.Atoi(parts[0])
		m, e1 := strconv.Atoi(parts[1])
		sec, e2 := strconv.ParseFloat(parts[2], 64)
		if e0 != nil || e1 != nil || e2 != nil {
			return 0, false
		}
		return float64(h)*3600 + float64(m)*60 + sec, true
	}
	return 0, false
}

func formatWebVTT(cues []domain.SubtitleCue) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, c := range cues {
		b.WriteString(fmtVTTTime(c.Start))
		b.WriteString(" --> ")
		b.WriteString(fmtVTTTime(c.End))
		b.WriteByte('\n')
		b.WriteString(c.Text)
		b.WriteString("\n\n")
	}
	return b.String()
}

func fmtVTTTime(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	ms := int64(math.Round(sec * 1000))
	h := ms / 3600000
	ms %= 3600000
	m := ms / 60000
	ms %= 60000
	s := ms / 1000
	ms %= 1000
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

func nonNilCues(in []domain.SubtitleCue) []domain.SubtitleCue {
	if in == nil {
		return []domain.SubtitleCue{}
	}
	return in
}
