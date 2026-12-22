package httpapi

import (
	"context"
	"encoding/json"
	"io/fs"
	"litemedia/internal/auth"
	"litemedia/internal/domain"
	"litemedia/internal/media"
	"litemedia/internal/scanner"
	"net"
	"net/http"
	"net/url"
	"strings"
)

const (
	AppName    = "LiteMedia"
	AppVersion = "0.1.0"
	APIVersion = 1
)

type ctxKey string

const ctxUserKey ctxKey = "username"

type Deps struct {
	Auth      *auth.Manager
	Library   *scanner.Library
	Progress  domain.ProgressRepository
	Thumbs    domain.ThumbnailService
	Trickplay domain.TrickplayService
	Subtitles domain.SubtitleService
	Torrents  domain.TorrentIntegrator
	HLS       *media.HLSManager
	WebFS     fs.FS
}

type Server struct {
	deps Deps
	pair *auth.PairManager
	mux  *http.ServeMux
}

func NewServer(deps Deps) *Server {
	s := &Server{
		deps: deps,
		pair: auth.NewPairManager(deps.Auth),
		mux:  http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) registerRoutes() {
	// Public health & server discovery (used by Android Smart TV / Web clients before login)
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/server/info", s.handleServerInfo)

	// Authentication (dual Cookie + Bearer token + Quick Connect TV pairing)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.requireSameOrigin(s.handleLogin))
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.requireSameOrigin(s.handleLogout))
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleAuthMe)
	s.mux.HandleFunc("POST /api/v1/auth/refresh", s.requireSameOrigin(s.requireAuth(false, s.handleAuthRefresh)))
	s.mux.HandleFunc("POST /api/v1/auth/pair/start", s.handlePairStart)
	s.mux.HandleFunc("GET /api/v1/auth/pair/status", s.handlePairStatus)
	s.mux.HandleFunc("POST /api/v1/auth/pair/approve", s.requireSameOrigin(s.requireAuth(false, s.handlePairApprove)))

	// Library & Playback metadata
	s.mux.HandleFunc("GET /api/v1/library", s.requireAuth(false, s.handleLibraryBrowse))
	s.mux.HandleFunc("GET /api/v1/continue", s.requireAuth(false, s.handleContinueWatching))
	s.mux.HandleFunc("POST /api/v1/library/rescan", s.requireSameOrigin(s.requireAuth(false, s.handleRescan)))
	s.mux.HandleFunc("GET /api/v1/media/{id}", s.requireAuth(false, s.handleMediaDetail))
	s.mux.HandleFunc("DELETE /api/v1/media/{id}", s.requireSameOrigin(s.requireAuth(false, s.handleDeleteMedia)))
	s.mux.HandleFunc("POST /api/v1/media/{id}/progress", s.requireSameOrigin(s.requireAuth(false, s.handleUpdateProgress)))
	s.mux.HandleFunc("POST /api/v1/media/{id}/favorite", s.requireSameOrigin(s.requireAuth(false, s.handleSetFavorite)))
	s.mux.HandleFunc("POST /api/v1/media/{id}/watched", s.requireSameOrigin(s.requireAuth(false, s.handleSetWatched)))

	// Streaming, thumbnails, trickplay & HLS (support Cookie, Bearer header, or ?token= for native/Safari players)
	s.mux.HandleFunc("GET /api/v1/stream/{id}", s.requireAuth(true, s.handleStream))
	s.mux.HandleFunc("HEAD /api/v1/stream/{id}", s.requireAuth(true, s.handleStream))
	s.mux.HandleFunc("GET /api/v1/thumb/{id}", s.requireAuth(true, s.handleThumb))
	s.mux.HandleFunc("GET /api/v1/trickplay/{id}", s.requireAuth(false, s.handleTrickplayMeta))
	s.mux.HandleFunc("GET /api/v1/trickplay/{id}/sprite.jpg", s.requireAuth(true, s.handleTrickplaySprite))
	s.mux.HandleFunc("POST /api/v1/subtitles/{id}/ru/start", s.requireSameOrigin(s.requireAuth(false, s.handleSubtitlesStart)))
	s.mux.HandleFunc("GET /api/v1/subtitles/{id}/ru", s.requireAuth(false, s.handleSubtitlesPoll))
	s.mux.HandleFunc("GET /api/v1/subtitles/{id}/ru.vtt", s.requireAuth(true, s.handleSubtitlesVTT))
	s.mux.HandleFunc("GET /api/v1/hls/{id}/index.m3u8", s.requireAuth(true, s.handleHLSPlaylist))
	s.mux.HandleFunc("GET /api/v1/hls/{id}/{seg}", s.requireAuth(true, s.handleHLSSegment))

	// Embedded Web UI static assets
	if s.deps.WebFS != nil {
		fileServer := http.FileServer(http.FS(s.deps.WebFS))
		s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusNotFound, "not found")
				return
			}
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				w.Header().Set("Cache-Control", "no-store")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"app":    AppName,
	})
}

func (s *Server) handleServerInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":          AppName,
		"version":       AppVersion,
		"api_version":   APIVersion,
		"auth_required": s.deps.Auth.Enabled(),
		"capabilities": map[string]bool{
			"direct_play":    true,
			"range_requests": true,
			"hls_remux":      s.deps.HLS != nil,
			"hls_transcode":  s.deps.HLS != nil,
			"thumbnails":     s.deps.Thumbs != nil,
			"trickplay":          s.deps.Trickplay != nil,
			"subtitles_ru":       s.deps.Subtitles != nil,
			"delete_media":       true,
			"ltseed_integration": s.deps.Torrents != nil,
			"bearer_auth":        true,
			"cookie_auth":    true,
			"quick_connect":  true,
		},
	})
}

func (s *Server) requireAuth(allowQueryToken bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.deps.Auth.Enabled() {
			ctx := context.WithValue(r.Context(), ctxUserKey, s.deps.Auth.Username())
			next(w, r.WithContext(ctx))
			return
		}
		tok, fromBearer := auth.ExtractToken(r, allowQueryToken)
		// Rotate cookies seamlessly; keep Bearer tokens stable unless explicitly refreshed via /api/v1/auth/refresh
		res := s.deps.Auth.Authenticate(tok, !fromBearer)
		if !res.Authenticated {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if res.RotatedCookieToken != "" && !fromBearer {
			s.deps.Auth.SetSessionCookie(w, res.RotatedCookieToken, isSecureRequest(r))
		}
		ctx := context.WithValue(r.Context(), ctxUserKey, res.Username)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) requireSameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Native Android TV clients use Bearer auth and omit browser Origin header
		if _, fromBearer := auth.ExtractToken(r, false); fromBearer {
			next(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(u.Host, r.Host) {
				writeError(w, http.StatusForbidden, "cross-origin request rejected")
				return
			}
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	return dec.Decode(dst)
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}
