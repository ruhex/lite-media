package httpapi

import (
	"fmt"
	"litemedia/internal/domain"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	f, err := os.Open(absPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "file unavailable")
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.IsDir() {
		writeError(w, http.StatusNotFound, "file unavailable")
		return
	}

	etag := fmt.Sprintf(`"%s-%d-%d"`, id, st.Size(), st.ModTime().Unix())
	w.Header().Set("ETag", etag)
	w.Header().Set("Content-Type", videoMIME(item.Ext))
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Disposition", inlineDisposition(filepath.Base(absPath)))

	// http.ServeContent natively handles HTTP 206 Partial Content, Accept-Ranges, If-Range, ETag, and HEAD.
	http.ServeContent(w, r, filepath.Base(absPath), st.ModTime(), f)
}

func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	item, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	if s.deps.Thumbs == nil {
		writeError(w, http.StatusServiceUnavailable, "thumbnails disabled")
		return
	}
	thumbPath, err := s.deps.Thumbs.Ensure(r.Context(), id, absPath, item.Meta.DurationSec)
	if err != nil {
		writeError(w, http.StatusNotFound, "thumbnail unavailable")
		return
	}
	f, err := os.Open(thumbPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "thumbnail unavailable")
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "thumbnail unavailable")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("ETag", fmt.Sprintf(`"thumb-%s-%d"`, id, st.Size()))
	http.ServeContent(w, r, id+".jpg", st.ModTime(), f)
}

func (s *Server) handleTrickplayMeta(w http.ResponseWriter, r *http.Request) {
	if s.deps.Trickplay == nil {
		writeJSON(w, http.StatusOK, domain.TrickplayInfo{Ready: false})
		return
	}
	id := r.PathValue("id")
	item, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	dur := item.Meta.DurationSec
	if dur <= 0 {
		if raw := r.URL.Query().Get("duration"); raw != "" {
			if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
				dur = parsed
			}
		}
	}
	info := s.deps.Trickplay.GetOrTrigger(id, absPath, dur)
	status := http.StatusOK
	if !info.Ready && info.Generating {
		status = http.StatusAccepted
	}
	writeJSON(w, status, info)
}

func (s *Server) handleTrickplaySprite(w http.ResponseWriter, r *http.Request) {
	if s.deps.Trickplay == nil {
		writeError(w, http.StatusNotFound, "trickplay unavailable")
		return
	}
	id := r.PathValue("id")
	if _, _, ok := s.deps.Library.Get(id); !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	spritePath, ok := s.deps.Trickplay.SpritePath(id)
	if !ok {
		writeError(w, http.StatusNotFound, "sprite not ready")
		return
	}
	f, err := os.Open(spritePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "sprite not ready")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "sprite not ready")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("ETag", fmt.Sprintf(`"tp-%s-%d"`, id, st.Size()))
	http.ServeContent(w, r, id+"-sprite.jpg", st.ModTime(), f)
}

func (s *Server) handleSubtitlesStart(w http.ResponseWriter, r *http.Request) {
	if s.deps.Subtitles == nil {
		writeError(w, http.StatusServiceUnavailable, "subtitles disabled")
		return
	}
	id := r.PathValue("id")
	item, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	fromSec := 0.0
	if raw := r.URL.Query().Get("from"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
			fromSec = parsed
		}
	}
	dur := item.Meta.DurationSec
	if dur <= 0 {
		if raw := r.URL.Query().Get("duration"); raw != "" {
			if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed > 0 {
				dur = parsed
			}
		}
	}
	resp := s.deps.Subtitles.StartOrPrioritize(id, absPath, dur, fromSec)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSubtitlesPoll(w http.ResponseWriter, r *http.Request) {
	if s.deps.Subtitles == nil {
		writeError(w, http.StatusServiceUnavailable, "subtitles disabled")
		return
	}
	id := r.PathValue("id")
	posSec := -1.0
	if raw := r.URL.Query().Get("pos"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil && parsed >= 0 {
			posSec = parsed
		}
	}
	resp := s.deps.Subtitles.Poll(id, posSec)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSubtitlesVTT(w http.ResponseWriter, r *http.Request) {
	if s.deps.Subtitles == nil {
		writeError(w, http.StatusNotFound, "subtitles unavailable")
		return
	}
	id := r.PathValue("id")
	vtt, ok := s.deps.Subtitles.WebVTT(id)
	if !ok {
		writeError(w, http.StatusNotFound, "subtitles not ready")
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(vtt))
}

func (s *Server) handleHLSPlaylist(w http.ResponseWriter, r *http.Request) {
	if s.deps.HLS == nil {
		writeError(w, http.StatusServiceUnavailable, "HLS streaming unavailable")
		return
	}
	id := r.PathValue("id")
	_, absPath, ok := s.deps.Library.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "media not found")
		return
	}
	mode := parseHLSMode(r.URL.Query().Get("mode"))
	playlistPath, err := s.deps.HLS.EnsurePlaylist(r.Context(), id, absPath, mode)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	raw, err := os.ReadFile(playlistPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed reading playlist")
		return
	}

	// Preserve ?mode= (and optional ?token= for native Safari / Android ExoPlayer query auth) on each segment URI.
	qTok := strings.TrimSpace(r.URL.Query().Get("token"))
	suffix := "?mode=" + string(mode)
	if qTok != "" {
		suffix += "&token=" + url.QueryEscape(qTok)
	}
	rewritten := rewritePlaylistSegments(string(raw), suffix)

	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(rewritten))
}

func (s *Server) handleHLSSegment(w http.ResponseWriter, r *http.Request) {
	if s.deps.HLS == nil {
		writeError(w, http.StatusServiceUnavailable, "HLS streaming unavailable")
		return
	}
	id := r.PathValue("id")
	seg := r.PathValue("seg")
	mode := parseHLSMode(r.URL.Query().Get("mode"))
	segPath, ok := s.deps.HLS.SegmentPath(id, mode, seg)
	if !ok {
		writeError(w, http.StatusNotFound, "segment not found")
		return
	}
	f, err := os.Open(segPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "segment not found")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "segment not found")
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeContent(w, r, seg, st.ModTime(), f)
}

func parseHLSMode(raw string) domain.PlaybackMode {
	if strings.EqualFold(raw, string(domain.PlaybackRemux)) {
		return domain.PlaybackRemux
	}
	return domain.PlaybackHLS
}

func rewritePlaylistSegments(playlist, suffix string) string {
	lines := strings.Split(playlist, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasSuffix(trimmed, ".ts") {
			lines[i] = trimmed + suffix
		}
	}
	return strings.Join(lines, "\n")
}

func videoMIME(ext string) string {
	switch strings.ToLower(ext) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mkv":
		return "video/x-matroska"
	case ".mov":
		return "video/quicktime"
	case ".avi":
		return "video/x-msvideo"
	case ".ts", ".m2ts":
		return "video/mp2t"
	case ".wmv":
		return "video/x-ms-wmv"
	case ".flv":
		return "video/x-flv"
	default:
		return "application/octet-stream"
	}
}

func inlineDisposition(name string) string {
	ascii := strings.Map(func(r rune) rune {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' && r != ';' {
			return r
		}
		return '_'
	}, name)
	return fmt.Sprintf(`inline; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(name))
}
