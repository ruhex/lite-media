package scanner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"litemedia/internal/domain"
	"log"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var videoExts = map[string]bool{
	".mp4": true, ".m4v": true, ".mkv": true, ".webm": true,
	".mov": true, ".avi": true, ".ts": true, ".m2ts": true, ".wmv": true, ".flv": true,
}

type indexedFile struct {
	item    domain.MediaItem
	absPath string
}

type Library struct {
	rootDir  string
	prober   domain.MediaProber
	cache    domain.CatalogCache
	progress domain.ProgressRepository
	thumbs   domain.ThumbnailService

	mu       sync.RWMutex
	byID     map[string]indexedFile
	ordered  []string
	scanning bool
	lastScan int64
}

func NewLibrary(rootDir string, prober domain.MediaProber, cache domain.CatalogCache,
	progress domain.ProgressRepository, thumbs domain.ThumbnailService) *Library {
	cleanRoot, err := filepath.Abs(rootDir)
	if err != nil {
		cleanRoot = rootDir
	}
	return &Library{
		rootDir:  cleanRoot,
		prober:   prober,
		cache:    cache,
		progress: progress,
		thumbs:   thumbs,
		byID:     make(map[string]indexedFile),
	}
}

func (l *Library) RootDir() string { return l.rootDir }

func (l *Library) Scan(ctx context.Context) (int, error) {
	l.mu.Lock()
	if l.scanning {
		n := len(l.byID)
		l.mu.Unlock()
		return n, nil
	}
	l.scanning = true
	l.mu.Unlock()

	defer func() {
		l.mu.Lock()
		l.scanning = false
		l.lastScan = time.Now().Unix()
		l.mu.Unlock()
	}()

	found := make(map[string]indexedFile)
	var toProbe []indexedFile

	err := filepath.WalkDir(l.rootDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") {
			if d.IsDir() && p != l.rootDir {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !videoExts[ext] {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() == 0 {
			return nil
		}
		relOS, err := filepath.Rel(l.rootDir, p)
		if err != nil {
			return nil
		}
		rel := filepath.ToSlash(relOS)
		folder := path.Dir(rel)
		if folder == "." {
			folder = ""
		}

		id := stableID(rel)
		meta, ok := l.cache.Get(rel, info.Size(), info.ModTime().Unix())
		item := domain.MediaItem{
			ID:          id,
			Name:        strings.TrimSuffix(name, filepath.Ext(name)),
			RelPath:     rel,
			Folder:      folder,
			Ext:         ext,
			Size:        info.Size(),
			ModTime:     info.ModTime().Unix(),
			Meta:        meta,
			Recommended: domain.RecommendPlayback(ext, meta),
		}
		entry := indexedFile{item: item, absPath: p}
		found[id] = entry
		if !ok && l.prober != nil {
			toProbe = append(toProbe, entry)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	l.replaceIndex(found)

	// Probe new/modified files asynchronously in background so server starts instantaneously
	if len(toProbe) > 0 {
		go l.probeBatch(context.Background(), toProbe)
	}
	return len(found), nil
}

func (l *Library) probeBatch(ctx context.Context, list []indexedFile) {
	sem := make(chan struct{}, 2)
	var wg sync.WaitGroup
	var probedCount atomic.Int64
	for _, entry := range list {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(e indexedFile) {
			defer wg.Done()
			defer func() { <-sem }()
			meta, err := l.prober.Probe(ctx, e.absPath)
			if err != nil {
				return
			}
			l.cache.Put(e.item.RelPath, e.item.Size, e.item.ModTime, meta)
			l.mu.Lock()
			if cur, ok := l.byID[e.item.ID]; ok {
				cur.item.Meta = meta
				cur.item.Recommended = domain.RecommendPlayback(cur.item.Ext, meta)
				l.byID[e.item.ID] = cur
			}
			l.mu.Unlock()
			if probedCount.Add(1)%25 == 0 {
				_ = l.cache.Flush()
			}
		}(entry)
	}
	wg.Wait()
	if err := l.cache.Flush(); err != nil {
		log.Printf("[scanner] Failed flushing catalog cache: %v", err)
	}
}

func (l *Library) replaceIndex(found map[string]indexedFile) {
	ids := make([]string, 0, len(found))
	for id := range found {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return found[ids[i]].item.RelPath < found[ids[j]].item.RelPath
	})
	l.mu.Lock()
	l.byID = found
	l.ordered = ids
	l.mu.Unlock()
}

func (l *Library) Get(id string) (domain.MediaItem, string, bool) {
	l.mu.RLock()
	e, ok := l.byID[id]
	l.mu.RUnlock()
	if !ok {
		return domain.MediaItem{}, "", false
	}
	return l.enrich(e.item), e.absPath, true
}

// Remove deletes a media item from the in-memory index immediately after file removal.
func (l *Library) Remove(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.byID[id]; !ok {
		return false
	}
	delete(l.byID, id)
	kept := l.ordered[:0]
	for _, oid := range l.ordered {
		if oid != id {
			kept = append(kept, oid)
		}
	}
	l.ordered = kept
	return true
}

func (l *Library) Neighbors(id string) (prevID, nextID string) {
	l.mu.RLock()
	e, ok := l.byID[id]
	if !ok {
		l.mu.RUnlock()
		return "", ""
	}
	folder := e.item.Folder
	var siblings []indexedFile
	for _, oid := range l.ordered {
		se := l.byID[oid]
		if se.item.Folder == folder {
			siblings = append(siblings, se)
		}
	}
	l.mu.RUnlock()

	sort.Slice(siblings, func(i, j int) bool {
		return strings.ToLower(siblings[i].item.Name) < strings.ToLower(siblings[j].item.Name)
	})
	for i, s := range siblings {
		if s.item.ID == id {
			if i > 0 {
				prevID = siblings[i-1].item.ID
			}
			if i+1 < len(siblings) {
				nextID = siblings[i+1].item.ID
			}
			break
		}
	}
	return prevID, nextID
}

type BrowseResult struct {
	Folder      string              `json:"folder"`
	Folders     []domain.FolderItem `json:"folders"`
	Items       []domain.MediaItem  `json:"items"`
	TotalItems  int                 `json:"total_items"`
	Offset      int                 `json:"offset"`
	HasMore     bool                `json:"has_more"`
	TotalVideos int                 `json:"total_videos"`
	TotalSize   int64               `json:"total_size"`
	Scanning    bool                `json:"scanning"`
	LastScan    int64               `json:"last_scan"`
}

// Browse lists either direct children of a folder (folder mode) or all videos (flat/search/filter mode).
func (l *Library) Browse(folder, query, filter, sortBy string, flat bool) BrowseResult {
	folder = strings.Trim(path.Clean("/"+folder), "/")
	q := strings.ToLower(strings.TrimSpace(query))

	l.mu.RLock()
	all := make([]domain.MediaItem, 0, len(l.byID))
	var totalSize int64
	for _, id := range l.ordered {
		it := l.byID[id].item
		totalSize += it.Size
		all = append(all, it)
	}
	scanning := l.scanning
	lastScan := l.lastScan
	l.mu.RUnlock()

	progMap := l.progress.All()
	enrichWith := func(it domain.MediaItem) domain.MediaItem {
		if p, ok := progMap[it.ID]; ok {
			it.PositionSec = p.PositionSec
			it.Watched = p.Watched
			it.Favorite = p.Favorite
			it.LastPlayed = p.UpdatedAt
			if it.Meta.DurationSec == 0 && p.DurationSec > 0 {
				it.Meta.DurationSec = p.DurationSec
			}
		}
		if l.thumbs != nil {
			_, it.ThumbReady = l.thumbs.PathIfReady(it.ID)
		}
		return it
	}

	subFolders := make(map[string]*domain.FolderItem)
	items := make([]domain.MediaItem, 0)
	flatMode := flat || q != "" || filter == "favorites" || filter == "unwatched" || filter == "watched"

	for _, raw := range all {
		it := enrichWith(raw)
		if filter == "favorites" && !it.Favorite {
			continue
		}
		if filter == "unwatched" && it.Watched {
			continue
		}
		if filter == "watched" && !it.Watched {
			continue
		}
		if q != "" {
			hay := strings.ToLower(it.Name + " " + it.RelPath)
			if !strings.Contains(hay, q) {
				continue
			}
		}

		if flatMode {
			if folder == "" || it.Folder == folder || strings.HasPrefix(it.Folder, folder+"/") {
				items = append(items, it)
			}
			continue
		}

		if it.Folder == folder {
			items = append(items, it)
			continue
		}
		// Direct subfolder child?
		var rest string
		if folder == "" {
			rest = it.Folder
		} else if strings.HasPrefix(it.Folder, folder+"/") {
			rest = strings.TrimPrefix(it.Folder, folder+"/")
		} else {
			continue
		}
		childName := rest
		if idx := strings.IndexByte(rest, '/'); idx >= 0 {
			childName = rest[:idx]
		}
		childPath := childName
		if folder != "" {
			childPath = folder + "/" + childName
		}
		sf, exists := subFolders[childPath]
		if !exists {
			sf = &domain.FolderItem{Name: childName, Path: childPath, CoverID: it.ID}
			subFolders[childPath] = sf
		}
		sf.VideoCount++
		sf.TotalSize += it.Size
	}

	folders := make([]domain.FolderItem, 0, len(subFolders))
	for _, f := range subFolders {
		folders = append(folders, *f)
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i].Name) < strings.ToLower(folders[j].Name)
	})

	sortMediaItems(items, sortBy)

	return BrowseResult{
		Folder:      folder,
		Folders:     folders,
		Items:       items,
		TotalItems:  len(items),
		TotalVideos: len(all),
		TotalSize:   totalSize,
		Scanning:    scanning,
		LastScan:    lastScan,
	}
}

func (l *Library) ContinueWatching(limit int) []domain.MediaItem {
	if limit <= 0 {
		limit = 20
	}
	progMap := l.progress.All()
	l.mu.RLock()
	var list []domain.MediaItem
	for id, p := range progMap {
		if p.Watched || p.PositionSec < 5 {
			continue
		}
		e, ok := l.byID[id]
		if !ok {
			continue
		}
		it := e.item
		it.PositionSec = p.PositionSec
		it.Watched = p.Watched
		it.Favorite = p.Favorite
		it.LastPlayed = p.UpdatedAt
		if it.Meta.DurationSec == 0 && p.DurationSec > 0 {
			it.Meta.DurationSec = p.DurationSec
		}
		if l.thumbs != nil {
			_, it.ThumbReady = l.thumbs.PathIfReady(it.ID)
		}
		list = append(list, it)
	}
	l.mu.RUnlock()

	sort.Slice(list, func(i, j int) bool {
		return list[i].LastPlayed > list[j].LastPlayed
	})
	if len(list) > limit {
		list = list[:limit]
	}
	return list
}

func (l *Library) enrich(it domain.MediaItem) domain.MediaItem {
	if p, ok := l.progress.Get(it.ID); ok {
		it.PositionSec = p.PositionSec
		it.Watched = p.Watched
		it.Favorite = p.Favorite
		it.LastPlayed = p.UpdatedAt
		if it.Meta.DurationSec == 0 && p.DurationSec > 0 {
			it.Meta.DurationSec = p.DurationSec
		}
	}
	if l.thumbs != nil {
		_, it.ThumbReady = l.thumbs.PathIfReady(it.ID)
	}
	return it
}

func sortMediaItems(items []domain.MediaItem, sortBy string) {
	switch sortBy {
	case "name":
		sort.Slice(items, func(i, j int) bool {
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
	case "size":
		sort.Slice(items, func(i, j int) bool {
			if items[i].Size != items[j].Size {
				return items[i].Size > items[j].Size
			}
			return items[i].Name < items[j].Name
		})
	case "duration":
		sort.Slice(items, func(i, j int) bool {
			if items[i].Meta.DurationSec != items[j].Meta.DurationSec {
				return items[i].Meta.DurationSec > items[j].Meta.DurationSec
			}
			return items[i].Name < items[j].Name
		})
	default: // "recent"
		sort.Slice(items, func(i, j int) bool {
			if items[i].ModTime != items[j].ModTime {
				return items[i].ModTime > items[j].ModTime
			}
			return items[i].Name < items[j].Name
		})
	}
}

func stableID(relPath string) string {
	sum := sha256.Sum256([]byte(relPath))
	return hex.EncodeToString(sum[:10]) // 20 hex chars, URL-safe, deterministic across rescans
}
