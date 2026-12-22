package httpapi

import (
	"context"
	"litemedia/internal/domain"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type playbackManifest struct {
	DirectURL   string              `json:"direct_url"`
	RemuxURL    string              `json:"remux_url"`
	HLSURL      string              `json:"hls_url"`
	ThumbURL    string              `json:"thumb_url"`
	Recommended domain.PlaybackMode `json:"recommended_mode"`
}

type mediaDetailResponse struct {
	Item       domain.MediaItem `json:"item"`
	Resolution string           `json:"resolution"`
	PrevID     string           `json:"prev_id,omitempty"`
	NextID     string           `json:"next_id,omitempty"`
	Playback   playbackManifest `json:"playback"`
}

func (s *Server) handleLibraryBrowse(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	folder := q.Get("folder")
	search := q.Get("q")
	filter := q.Get("filter")
	sortBy := q.Get("sort")
	flat := q.Get("flat") == "1" || q.Get("flat") == "true"

	res := s.deps.Library.Browse(folder, search, filter, sortBy, flat)
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			offset = n
		}
	}
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if offset > 0 || limit > 0 {
		total := len(res.Items)
		res.TotalItems = total
		res.Offset = offset
		if offset >= total {
			res.Items = []domain.MediaItem{}
			res.HasMore = false
		} else {
			end := total
			if limit > 0 && offset+limit < end {
				end = offset + limit
			}
			res.Items = res.Items[offset:end]
			res.HasMore = end < total
		}
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleContinueWatching(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}
	items := s.deps.Library.ContinueWatching(limit)
	if items == nil {
		items = []domain.MediaItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func (s *Server) handleRescan(w http.ResponseWriter, _ *http.Request) {
	go func() {
		_, _ = s.deps.Library.Scan(context.Background())
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) handleMediaDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, _, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	prevID, nextID := s.deps.Library.Neighbors(id)
	resp := mediaDetailResponse{
		Item:       item,
		Resolution: domain.ResolutionBadge(item.Meta.Height),
		PrevID:     prevID,
		NextID:     nextID,
		Playback: playbackManifest{
			DirectURL:   "/api/v1/stream/" + id,
			RemuxURL:    "/api/v1/hls/" + id + "/index.m3u8?mode=remux",
			HLSURL:      "/api/v1/hls/" + id + "/index.m3u8?mode=hls",
			ThumbURL:    "/api/v1/thumb/" + id,
			Recommended: item.Recommended,
		},
	}
	writeJSON(w, http.StatusOK, resp)
}

type progressRequest struct {
	PositionSec float64 `json:"position_sec"`
	DurationSec float64 `json:"duration_sec"`
}

func (s *Server) handleUpdateProgress(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, _, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	var req progressRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	dur := req.DurationSec
	if dur <= 0 {
		dur = item.Meta.DurationSec
	}
	prog, err := s.deps.Progress.UpdatePosition(id, req.PositionSec, dur)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving progress")
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

type boolToggleRequest struct {
	Value bool `json:"value"`
}

func (s *Server) handleSetFavorite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, _, ok := s.deps.Library.Get(id); !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	var req boolToggleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	prog, err := s.deps.Progress.SetFavorite(id, req.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving favorite")
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

func (s *Server) handleSetWatched(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, _, ok := s.deps.Library.Get(id); !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	var req boolToggleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	prog, err := s.deps.Progress.SetWatched(id, req.Value)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed saving watched state")
		return
	}
	writeJSON(w, http.StatusOK, prog)
}

type deleteMediaResponse struct {
	OK            bool                       `json:"ok"`
	ID            string                     `json:"id"`
	FileDeleted   bool                       `json:"file_deleted"`
	TorrentAction domain.TorrentDeleteAction `json:"torrent_action"`
	TorrentID     string                     `json:"torrent_id,omitempty"`
	TorrentName   string                     `json:"torrent_name,omitempty"`
}

func (s *Server) handleDeleteMedia(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}

	// Ensure target path stays strictly inside media library root
	relCheck, err := filepath.Rel(s.deps.Library.RootDir(), absPath)
	if err != nil || relCheck == "." || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
		writeError(w, http.StatusBadRequest, "invalid media path")
		return
	}

	torRes := domain.TorrentDeleteResult{Action: domain.TorrentActionNone}
	if s.deps.Torrents != nil {
		torRes, err = s.deps.Torrents.HandleFileDeletion(r.Context(), item.RelPath)
		if err != nil {
			log.Printf("[delete] LT-Seed coordination failed for %s (%s): %v", id, item.RelPath, err)
			writeError(w, http.StatusBadGateway, "LT-Seed error: "+err.Error())
			return
		}
	}

	// Remove file on disk (if LT-Seed deleted a single-file torrent, os.ErrNotExist is expected)
	if err := os.Remove(absPath); err != nil && !os.IsNotExist(err) {
		log.Printf("[delete] Failed removing file %s: %v", absPath, err)
		writeError(w, http.StatusInternalServerError, "failed removing file from disk: "+err.Error())
		return
	}

	s.deps.Library.Remove(id)
	log.Printf("[delete] Deleted media %s (%s), torrent_action=%s torrent_id=%s",
		id, item.RelPath, torRes.Action, torRes.TorrentID)

	writeJSON(w, http.StatusOK, deleteMediaResponse{
		OK:            true,
		ID:            id,
		FileDeleted:   true,
		TorrentAction: torRes.Action,
		TorrentID:     torRes.TorrentID,
		TorrentName:   torRes.TorrentName,
	})
}
