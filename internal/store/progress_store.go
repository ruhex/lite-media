package store

import (
	"encoding/json"
	"litemedia/internal/domain"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type ProgressStore struct {
	path string
	mu   sync.RWMutex
	data map[string]domain.WatchProgress
}

func NewProgressStore(stateDir string) (*ProgressStore, error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, err
	}
	s := &ProgressStore{
		path: filepath.Join(stateDir, "progress.json"),
		data: make(map[string]domain.WatchProgress),
	}
	if raw, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(raw, &s.data)
	}
	return s, nil
}

func (s *ProgressStore) Get(id string) (domain.WatchProgress, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.data[id]
	return v, ok
}

func (s *ProgressStore) All() map[string]domain.WatchProgress {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make(map[string]domain.WatchProgress, len(s.data))
	for k, v := range s.data {
		cp[k] = v
	}
	return cp
}

func (s *ProgressStore) UpdatePosition(id string, posSec, durSec float64) (domain.WatchProgress, error) {
	if posSec < 0 {
		posSec = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.data[id]
	cur.PositionSec = posSec
	if durSec > 0 {
		cur.DurationSec = durSec
		// Mark watched automatically once >= 92% completed
		if posSec/durSec >= 0.92 {
			cur.Watched = true
		} else if posSec > 10 {
			cur.Watched = false
		}
	}
	cur.UpdatedAt = time.Now().Unix()
	s.data[id] = cur
	return cur, s.saveLocked()
}

func (s *ProgressStore) SetWatched(id string, watched bool) (domain.WatchProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.data[id]
	cur.Watched = watched
	if watched {
		cur.PositionSec = 0
	}
	cur.UpdatedAt = time.Now().Unix()
	s.data[id] = cur
	return cur, s.saveLocked()
}

func (s *ProgressStore) SetFavorite(id string, favorite bool) (domain.WatchProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.data[id]
	cur.Favorite = favorite
	s.data[id] = cur
	return cur, s.saveLocked()
}

func (s *ProgressStore) saveLocked() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
