package media

import (
	"context"
	"encoding/json"
	"fmt"
	"litemedia/internal/domain"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const (
	trickplayTileW    = 160
	trickplayTileH    = 90
	trickplayCols     = 10
	trickplayMaxTiles = 100
)

// TrickplayGenerator lazily builds 10xN storyboard sprite sheets via ffmpeg using keyframe-only
// decoding (-skip_frame nokey) for fast, low-CPU timeline scrubbing previews on Android TV & Web.
type TrickplayGenerator struct {
	binPath string
	dir     string
	sem     chan struct{}

	mu          sync.Mutex
	inProgress  map[string]bool
	failedUntil map[string]time.Time
}

func NewTrickplayGenerator(stateDir string) (*TrickplayGenerator, error) {
	dir := filepath.Join(stateDir, "trickplay")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	bin, err := exec.LookPath("ffmpeg")
	if err != nil {
		bin = "ffmpeg"
	}
	return &TrickplayGenerator{
		binPath:     bin,
		dir:         dir,
		sem:         make(chan struct{}, 1), // 1 concurrent storyboard job keeps NAS CPU quiet
		inProgress:  make(map[string]bool),
		failedUntil: make(map[string]time.Time),
	}, nil
}

func (g *TrickplayGenerator) metaPath(id string) string {
	return filepath.Join(g.dir, id+".json")
}

func (g *TrickplayGenerator) spritePath(id string) string {
	return filepath.Join(g.dir, id+".jpg")
}

func (g *TrickplayGenerator) SpritePath(id string) (string, bool) {
	p := g.spritePath(id)
	st, err := os.Stat(p)
	if err != nil || st.Size() == 0 {
		return "", false
	}
	return p, true
}

func (g *TrickplayGenerator) readMeta(id string) (domain.TrickplayInfo, bool) {
	if _, ok := g.SpritePath(id); !ok {
		return domain.TrickplayInfo{}, false
	}
	raw, err := os.ReadFile(g.metaPath(id))
	if err != nil {
		return domain.TrickplayInfo{}, false
	}
	var info domain.TrickplayInfo
	if err := json.Unmarshal(raw, &info); err != nil || !info.Ready || info.Count <= 0 {
		return domain.TrickplayInfo{}, false
	}
	info.SpriteURL = "/api/v1/trickplay/" + id + "/sprite.jpg"
	return info, true
}

// GetOrTrigger returns ready storyboard metadata immediately or kicks off async background generation.
func (g *TrickplayGenerator) GetOrTrigger(id, absPath string, durationSec float64) domain.TrickplayInfo {
	if info, ok := g.readMeta(id); ok {
		return info
	}
	if durationSec < 10 {
		return domain.TrickplayInfo{Ready: false, Generating: false}
	}

	g.mu.Lock()
	if until, failed := g.failedUntil[id]; failed && time.Now().Before(until) {
		g.mu.Unlock()
		return domain.TrickplayInfo{Ready: false, Generating: false}
	}
	if g.inProgress[id] {
		g.mu.Unlock()
		return domain.TrickplayInfo{Ready: false, Generating: true}
	}
	g.inProgress[id] = true
	g.mu.Unlock()

	go g.generateAsync(id, absPath, durationSec)
	return domain.TrickplayInfo{Ready: false, Generating: true}
}

func (g *TrickplayGenerator) generateAsync(id, absPath string, durationSec float64) {
	defer func() {
		g.mu.Lock()
		delete(g.inProgress, id)
		g.mu.Unlock()
	}()

	g.sem <- struct{}{}
	defer func() { <-g.sem }()

	if _, ok := g.readMeta(id); ok {
		return
	}

	interval := int(math.Ceil(durationSec / float64(trickplayMaxTiles)))
	if interval < 5 {
		interval = 5
	}
	count := int(math.Ceil(durationSec / float64(interval)))
	if count < 1 {
		count = 1
	}
	if count > trickplayMaxTiles {
		count = trickplayMaxTiles
	}
	rows := (count + trickplayCols - 1) / trickplayCols
	if rows < 1 {
		rows = 1
	}

	tmpImg := g.spritePath(id) + ".tmp.jpg"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// Fast keyframe-only pass first; fallback to full decode if keyframe spacing is sparse
	err := g.runFFmpegSprite(ctx, absPath, tmpImg, interval, rows, true)
	if err != nil {
		err = g.runFFmpegSprite(ctx, absPath, tmpImg, interval, rows, false)
	}
	if err != nil {
		_ = os.Remove(tmpImg)
		g.mu.Lock()
		g.failedUntil[id] = time.Now().Add(2 * time.Minute)
		g.mu.Unlock()
		log.Printf("[trickplay] Failed for %s: %v", id, err)
		return
	}

	if err := os.Rename(tmpImg, g.spritePath(id)); err != nil {
		_ = os.Remove(tmpImg)
		return
	}

	meta := domain.TrickplayInfo{
		Ready:       true,
		IntervalSec: interval,
		TileWidth:   trickplayTileW,
		TileHeight:  trickplayTileH,
		Columns:     trickplayCols,
		Rows:        rows,
		Count:       count,
		SpriteURL:   "/api/v1/trickplay/" + id + "/sprite.jpg",
	}
	if raw, err := json.Marshal(meta); err == nil {
		tmpMeta := g.metaPath(id) + ".tmp"
		if os.WriteFile(tmpMeta, raw, 0o644) == nil {
			_ = os.Rename(tmpMeta, g.metaPath(id))
		}
	}
	log.Printf("[trickplay] Generated %dx%d sprite (%d tiles, step=%ds) for %s", trickplayCols, rows, count, interval, id)
}

func (g *TrickplayGenerator) runFFmpegSprite(ctx context.Context, src, dst string, interval, rows int, keyframesOnly bool) error {
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if keyframesOnly {
		args = append(args, "-skip_frame", "nokey")
	}
	vf := fmt.Sprintf(
		"fps=1/%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,tile=%dx%d",
		interval, trickplayTileW, trickplayTileH, trickplayTileW, trickplayTileH, trickplayCols, rows,
	)
	args = append(args,
		"-i", src,
		"-an", "-sn", "-dn",
		"-vf", vf,
		"-frames:v", "1",
		"-update", "1",
		"-q:v", "6",
		dst,
	)
	cmd := exec.CommandContext(ctx, g.binPath, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg trickplay: %w (%s)", err, string(out))
	}
	st, err := os.Stat(dst)
	if err != nil || st.Size() < 512 {
		return fmt.Errorf("ffmpeg produced empty trickplay sprite")
	}
	return nil
}
