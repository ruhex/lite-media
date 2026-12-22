package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// ThumbGenerator generates 16:9 JPEG frame thumbnails via ffmpeg with bounded concurrency
// and singleflight deduplication so concurrent card requests never spawn duplicate ffmpeg jobs.
type ThumbGenerator struct {
	binPath string
	dir     string
	sem     chan struct{}

	mu          sync.Mutex
	inflight    map[string]*thumbFlight
	failedUntil map[string]time.Time
}

type thumbFlight struct {
	done chan struct{}
	path string
	err  error
}

func NewThumbGenerator(stateDir string, workers int) (*ThumbGenerator, error) {
	dir := filepath.Join(stateDir, "thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if workers < 1 {
		workers = 2
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		bin = "ffmpeg"
	}
	return &ThumbGenerator{
		binPath:     bin,
		dir:         dir,
		sem:         make(chan struct{}, workers),
		inflight:    make(map[string]*thumbFlight),
		failedUntil: make(map[string]time.Time),
	}, nil
}

func (g *ThumbGenerator) thumbPath(id string) string {
	return filepath.Join(g.dir, id+".jpg")
}

func (g *ThumbGenerator) PathIfReady(id string) (string, bool) {
	p := g.thumbPath(id)
	st, err := os.Stat(p)
	if err != nil || st.Size() == 0 {
		return "", false
	}
	return p, true
}

func (g *ThumbGenerator) Ensure(ctx context.Context, id, absPath string, durationSec float64) (string, error) {
	if p, ok := g.PathIfReady(id); ok {
		return p, nil
	}

	g.mu.Lock()
	if until, failed := g.failedUntil[id]; failed && time.Now().Before(until) {
		g.mu.Unlock()
		return "", fmt.Errorf("thumbnail recently failed (incomplete or unreadable file)")
	}
	if fl, exists := g.inflight[id]; exists {
		g.mu.Unlock()
		select {
		case <-fl.done:
			return fl.path, fl.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	fl := &thumbFlight{done: make(chan struct{})}
	g.inflight[id] = fl
	g.mu.Unlock()

	defer func() {
		g.mu.Lock()
		delete(g.inflight, id)
		g.mu.Unlock()
		close(fl.done)
	}()

	select {
	case g.sem <- struct{}{}:
		defer func() { <-g.sem }()
	case <-ctx.Done():
		fl.err = ctx.Err()
		return "", ctx.Err()
	}

	if p, ok := g.PathIfReady(id); ok {
		fl.path = p
		return p, nil
	}

	// Pick a frame ~15% into the video (clamped 3s..120s) to skip black intros
	seekSec := 5.0
	if durationSec > 0 {
		seekSec = durationSec * 0.15
		if seekSec < 1 {
			seekSec = durationSec * 0.5
		}
		if seekSec > 120 {
			seekSec = 120
		}
	}

	outPath := g.thumbPath(id)
	tmpPath := outPath + ".tmp.jpg"
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	err := g.runFFmpegThumb(runCtx, absPath, tmpPath, seekSec)
	if err != nil && seekSec > 0.5 {
		// Fallback to very start for short/corrupt-index clips
		err = g.runFFmpegThumb(runCtx, absPath, tmpPath, 0)
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		g.mu.Lock()
		g.failedUntil[id] = time.Now().Add(60 * time.Second)
		g.mu.Unlock()
		fl.err = err
		return "", err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		_ = os.Remove(tmpPath)
		fl.err = err
		return "", err
	}
	fl.path = outPath
	return outPath, nil
}

func (g *ThumbGenerator) runFFmpegThumb(ctx context.Context, src, dst string, seekSec float64) error {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
	}
	if seekSec > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", seekSec))
	}
	args = append(args,
		"-i", src,
		"-frames:v", "1",
		"-update", "1",
		"-vf", "scale=480:-2:force_original_aspect_ratio=decrease",
		"-q:v", "4",
		dst,
	)
	cmd := exec.CommandContext(ctx, g.binPath, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg thumb failed: %w (%s)", err, string(out))
	}
	st, err := os.Stat(dst)
	if err != nil || st.Size() == 0 {
		return fmt.Errorf("ffmpeg produced empty thumbnail")
	}
	return nil
}
