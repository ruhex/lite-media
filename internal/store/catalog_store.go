package store

import (
	"encoding/json"
	"litemedia/internal/domain"
	"os"
	"path/filepath"
	"sync"
)

type cachedMetaEntry struct {
	Size    int64            `json:"size"`
	ModTime int64            `json:"mod_time"`
	Meta    domain.MediaMeta `json:"meta"`
}

type CatalogStore struct {
	path  string
	mu    sync.RWMutex
	dirty bool
	items map[string]cachedMetaEntry
}

func NewCatalogStore(stateDir string) (*CatalogStore, error) {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, err
	}
	s := &CatalogStore{
		path:  filepath.Join(stateDir, "catalog_cache.json"),
		items: make(map[string]cachedMetaEntry),
	}
	if raw, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(raw, &s.items)
	}
	return s, nil
}

func (s *CatalogStore) Get(relPath string, size, modTime int64) (domain.MediaMeta, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.items[relPath]
	if !ok || e.Size != size || e.ModTime != modTime {
		return domain.MediaMeta{}, false
	}
	return e.Meta, true
}

func (s *CatalogStore) Put(relPath string, size, modTime int64, meta domain.MediaMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[relPath] = cachedMetaEntry{Size: size, ModTime: modTime, Meta: meta}
	s.dirty = true
}

func (s *CatalogStore) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil
	}
	raw, err := json.Marshal(s.items)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.dirty = false
	return nil
}
