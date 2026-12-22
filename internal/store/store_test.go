package store

import (
	"litemedia/internal/domain"
	"testing"
)

func TestProgressStorePersistenceAndAutoWatched(t *testing.T) {
	dir := t.TempDir()
	st, err := NewProgressStore(dir)
	if err != nil {
		t.Fatalf("NewProgressStore failed: %v", err)
	}

	p, err := st.UpdatePosition("vid1", 120, 1000)
	if err != nil || p.Watched || p.PositionSec != 120 {
		t.Fatalf("unexpected mid-video progress: %+v err=%v", p, err)
	}

	p, err = st.UpdatePosition("vid1", 930, 1000)
	if err != nil || !p.Watched {
		t.Fatalf("expected >=92%% progress to auto-mark watched, got %+v err=%v", p, err)
	}

	p, err = st.SetFavorite("vid1", true)
	if err != nil || !p.Favorite {
		t.Fatalf("expected favorite=true, got %+v err=%v", p, err)
	}

	// Reload from disk
	st2, err := NewProgressStore(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	got, ok := st2.Get("vid1")
	if !ok || !got.Favorite || !got.Watched {
		t.Fatalf("persisted state mismatch: ok=%v got=%+v", ok, got)
	}
}

func TestCatalogStoreInvalidation(t *testing.T) {
	dir := t.TempDir()
	cs, err := NewCatalogStore(dir)
	if err != nil {
		t.Fatalf("NewCatalogStore failed: %v", err)
	}
	meta := domain.MediaMeta{DurationSec: 42.5, Width: 1920, Height: 1080, VideoCodec: "h264", AudioCodec: "aac", Probed: true}
	cs.Put("Movies/test.mp4", 1024, 1700000000, meta)
	if err := cs.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	cs2, err := NewCatalogStore(dir)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if got, ok := cs2.Get("Movies/test.mp4", 1024, 1700000000); !ok || got.Height != 1080 {
		t.Fatalf("expected cache hit, got ok=%v meta=%+v", ok, got)
	}
	if _, ok := cs2.Get("Movies/test.mp4", 2048, 1700000000); ok {
		t.Fatalf("expected cache miss when file size changed")
	}
}
