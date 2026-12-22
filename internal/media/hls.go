package media

import (
	"context"
	"fmt"
	"litemedia/internal/domain"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HLSManager spawns on-demand ffmpeg HLS sessions (remux copy or H.264/AAC transcode)
// and automatically cleans up idle sessions + temporary segments.
type HLSManager struct {
	binPath     string
	baseDir     string
	idleTimeout time.Duration

	mu       sync.Mutex
	sessions map[string]*hlsSession
	stopCh   chan struct{}
}

type hlsSession struct {
	key        string
	dir        string
	cancel     context.CancelFunc
	cmd        *exec.Cmd
	done       chan struct{}
	lastAccess time.Time
}

func NewHLSManager(baseDir string, idleTimeout time.Duration) (*HLSManager, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, err
	}
	if idleTimeout <= 0 {
		idleTimeout = 5 * time.Minute
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		bin = "ffmpeg"
	}
	m := &HLSManager{
		binPath:     bin,
		baseDir:     baseDir,
		idleTimeout: idleTimeout,
		sessions:    make(map[string]*hlsSession),
		stopCh:      make(chan struct{}),
	}
	go m.gcLoop()
	return m, nil
}

func (m *HLSManager) Close() {
	close(m.stopCh)
	m.mu.Lock()
	all := make([]*hlsSession, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.sessions = make(map[string]*hlsSession)
	m.mu.Unlock()
	for _, s := range all {
		s.cancel()
		<-s.done
		_ = os.RemoveAll(s.dir)
	}
}

func sessionKey(id string, mode domain.PlaybackMode) string {
	return id + "_" + string(mode)
}

// EnsurePlaylist starts (or reuses) an ffmpeg HLS session and waits until index.m3u8 has >=1 segment.
func (m *HLSManager) EnsurePlaylist(ctx context.Context, id, absPath string, mode domain.PlaybackMode) (string, error) {
	if mode != domain.PlaybackRemux {
		mode = domain.PlaybackHLS
	}
	key := sessionKey(id, mode)

	m.mu.Lock()
	sess, exists := m.sessions[key]
	if exists {
		sess.lastAccess = time.Now()
		m.mu.Unlock()
	} else {
		dir := filepath.Join(m.baseDir, key)
		_ = os.RemoveAll(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			m.mu.Unlock()
			return "", err
		}
		runCtx, cancel := context.WithCancel(context.Background())
		playlistPath := filepath.Join(dir, "index.m3u8")
		segPattern := filepath.Join(dir, "seg_%05d.ts")

		args := buildFFmpegHLSArgs(absPath, playlistPath, segPattern, mode)
		cmd := exec.CommandContext(runCtx, m.binPath, args...)
		if err := cmd.Start(); err != nil {
			cancel()
			_ = os.RemoveAll(dir)
			m.mu.Unlock()
			return "", fmt.Errorf("failed to start ffmpeg HLS: %w", err)
		}
		sess = &hlsSession{
			key:        key,
			dir:        dir,
			cancel:     cancel,
			cmd:        cmd,
			done:       make(chan struct{}),
			lastAccess: time.Now(),
		}
		m.sessions[key] = sess
		m.mu.Unlock()

		log.Printf("[hls] Started %s session for %s", mode, id)
		go func(s *hlsSession) {
			_ = s.cmd.Wait()
			close(s.done)
		}(sess)
	}

	playlistPath := filepath.Join(sess.dir, "index.m3u8")
	deadline := time.NewTimer(15 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()

	for {
		if raw, err := os.ReadFile(playlistPath); err == nil && strings.Contains(string(raw), ".ts") {
			return playlistPath, nil
		}
		select {
		case <-sess.done:
			if raw, err := os.ReadFile(playlistPath); err == nil && strings.Contains(string(raw), ".ts") {
				return playlistPath, nil
			}
			return "", fmt.Errorf("ffmpeg exited before producing HLS segments")
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", fmt.Errorf("timed out waiting for HLS playlist")
		case <-ticker.C:
		}
	}
}

func (m *HLSManager) SegmentPath(id string, mode domain.PlaybackMode, segName string) (string, bool) {
	if mode != domain.PlaybackRemux {
		mode = domain.PlaybackHLS
	}
	if strings.Contains(segName, "/") || strings.Contains(segName, "\\") || strings.Contains(segName, "..") {
		return "", false
	}
	key := sessionKey(id, mode)
	m.mu.Lock()
	sess, ok := m.sessions[key]
	if ok {
		sess.lastAccess = time.Now()
	}
	m.mu.Unlock()
	if !ok {
		return "", false
	}
	p := filepath.Join(sess.dir, segName)
	if _, err := os.Stat(p); err != nil {
		return "", false
	}
	return p, true
}

func (m *HLSManager) gcLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			var expired []*hlsSession
			m.mu.Lock()
			for k, s := range m.sessions {
				if now.Sub(s.lastAccess) > m.idleTimeout {
					expired = append(expired, s)
					delete(m.sessions, k)
				}
			}
			m.mu.Unlock()
			for _, s := range expired {
				s.cancel()
				<-s.done
				_ = os.RemoveAll(s.dir)
				log.Printf("[hls] Cleaned up idle session %s", s.key)
			}
		}
	}
}

func buildFFmpegHLSArgs(src, playlist, segPattern string, mode domain.PlaybackMode) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", src,
		"-map", "0:v:0",
		"-map", "0:a:0?",
	}
	if mode == domain.PlaybackRemux {
		args = append(args,
			"-c:v", "copy",
			"-c:a", "copy",
		)
	} else {
		args = append(args,
			"-c:v", "libx264",
			"-preset", "veryfast",
			"-crf", "23",
			"-pix_fmt", "yuv420p",
			"-g", "60",
			"-sc_threshold", "0",
			"-c:a", "aac",
			"-b:a", "160k",
			"-ac", "2",
		)
	}
	args = append(args,
		"-f", "hls",
		"-hls_time", "4",
		"-hls_list_size", "0",
		"-hls_playlist_type", "event",
		"-hls_segment_filename", segPattern,
		playlist,
	)
	return args
}
