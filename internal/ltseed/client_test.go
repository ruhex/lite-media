package ltseed

import (
	"context"
	"encoding/json"
	"litemedia/internal/domain"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestHandleFileDeletionRules(t *testing.T) {
	var mu sync.Mutex
	var pausedIDs []string
	var deletedIDs []string
	var deletedWithFiles []bool

	const validKey = "lts_test_secret_key"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+validKey {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/torrents":
			_ = json.NewEncoder(w).Encode(torrentsListResp{
				Torrents: []torrentSummary{
					{ID: "single1", Name: "Movie.mp4", Status: "seeding"},
					{ID: "multi1", Name: "PackA", Status: "seeding"},
					{ID: "multiLast", Name: "PackLast", Status: "paused"},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/torrents/single1/files":
			_ = json.NewEncoder(w).Encode(torrentFilesResp{
				ID: "single1", Name: "Movie.mp4", SavePath: "/downloads",
				Files: []torrentFileEntry{
					{Index: 0, Path: "Movie.mp4", Size: 1000, Done: 1000, Exists: true},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/torrents/multi1/files":
			_ = json.NewEncoder(w).Encode(torrentFilesResp{
				ID: "multi1", Name: "PackA", SavePath: "/downloads",
				Files: []torrentFileEntry{
					{Index: 0, Path: "PackA/ep1.mp4", Size: 1000, Done: 1000, Exists: true},
					{Index: 1, Path: "PackA/ep2.mp4", Size: 1000, Done: 1000, Exists: true},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/torrents/multiLast/files":
			_ = json.NewEncoder(w).Encode(torrentFilesResp{
				ID: "multiLast", Name: "PackLast", SavePath: "/downloads",
				Files: []torrentFileEntry{
					{Index: 0, Path: "PackLast/ep1.mp4", Size: 1000, Done: 1000, Exists: false},
					{Index: 1, Path: "PackLast/ep2.mp4", Size: 1000, Done: 1000, Exists: true},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/torrents/multi1/pause":
			mu.Lock()
			pausedIDs = append(pausedIDs, "multi1")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.Method == http.MethodDelete && (r.URL.Path == "/api/torrents/single1" || r.URL.Path == "/api/torrents/multiLast"):
			id := r.URL.Path[len("/api/torrents/"):]
			mu.Lock()
			deletedIDs = append(deletedIDs, id)
			deletedWithFiles = append(deletedWithFiles, r.URL.Query().Get("delete_files") == "true")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, validKey, "/downloads")
	ctx := context.Background()

	// 1. Single-file torrent -> delete entire torrent with delete_files=true
	res1, err := client.HandleFileDeletion(ctx, "Movie.mp4")
	if err != nil {
		t.Fatalf("single file error: %v", err)
	}
	if res1.Action != domain.TorrentActionDeleted || res1.TorrentID != "single1" || !res1.FilesRemoved {
		t.Fatalf("unexpected single result: %+v", res1)
	}

	// 2. Multi-file torrent -> pause torrent, caller deletes only the video file
	res2, err := client.HandleFileDeletion(ctx, "PackA/ep1.mp4")
	if err != nil {
		t.Fatalf("multi file error: %v", err)
	}
	if res2.Action != domain.TorrentActionPaused || res2.TorrentID != "multi1" || res2.FilesRemoved {
		t.Fatalf("unexpected multi result: %+v", res2)
	}

	// 3. Multi-file torrent with only 1 existing file left on disk -> delete entire torrent
	res3, err := client.HandleFileDeletion(ctx, "PackLast/ep2.mp4")
	if err != nil {
		t.Fatalf("last remaining file error: %v", err)
	}
	if res3.Action != domain.TorrentActionDeleted || res3.TorrentID != "multiLast" || !res3.FilesRemoved {
		t.Fatalf("unexpected last-file result: %+v", res3)
	}

	// 4. Standalone file (not in LT-Seed) -> none
	res4, err := client.HandleFileDeletion(ctx, "Standalone/home_video.mp4")
	if err != nil {
		t.Fatalf("standalone error: %v", err)
	}
	if res4.Action != domain.TorrentActionNone || res4.FilesRemoved {
		t.Fatalf("unexpected standalone result: %+v", res4)
	}

	// 5. Invalid API key -> returns error (must NOT silently delete!)
	badClient := NewClient(srv.URL, "lts_wrong", "/downloads")
	if _, err := badClient.HandleFileDeletion(ctx, "Movie.mp4"); err == nil {
		t.Fatalf("expected error on unauthorized LT-Seed client")
	}

	if len(pausedIDs) != 1 || pausedIDs[0] != "multi1" {
		t.Fatalf("unexpected pausedIDs: %v", pausedIDs)
	}
	if len(deletedIDs) != 2 || deletedIDs[0] != "single1" || deletedIDs[1] != "multiLast" {
		t.Fatalf("unexpected deletedIDs: %v", deletedIDs)
	}
	if !deletedWithFiles[0] || !deletedWithFiles[1] {
		t.Fatalf("expected delete_files=true for all torrent deletions")
	}
}
