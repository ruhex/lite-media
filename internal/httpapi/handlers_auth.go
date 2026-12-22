package httpapi

import (
	"litemedia/internal/auth"
	"net/http"
	"strconv"
	"strings"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.deps.Auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": true,
			"auth_required": false,
			"username":      s.deps.Auth.Username(),
		})
		return
	}
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		username = s.deps.Auth.Username()
	}

	res := s.deps.Auth.Login(username, req.Password, clientIP(r))
	if res.RateLimited {
		w.Header().Set("Retry-After", strconv.Itoa(res.RetryAfterSec))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":           res.Error,
			"retry_after_sec": res.RetryAfterSec,
		})
		return
	}
	if !res.OK {
		writeError(w, http.StatusUnauthorized, res.Error)
		return
	}

	// Set HttpOnly cookie for Web UI AND return Bearer token for native Android TV / mobile clients.
	s.deps.Auth.SetSessionCookie(w, res.CookieToken, isSecureRequest(r))
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      res.Username,
		"token":         res.CookieToken,
		"token_type":    "Bearer",
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	tok, _ := auth.ExtractToken(r, false)
	s.deps.Auth.Logout(tok)
	s.deps.Auth.SetSessionCookie(w, "", isSecureRequest(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	if !s.deps.Auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": true,
			"auth_required": false,
			"username":      s.deps.Auth.Username(),
		})
		return
	}
	tok, fromBearer := auth.ExtractToken(r, false)
	res := s.deps.Auth.Authenticate(tok, !fromBearer)
	if !res.Authenticated {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"auth_required": true,
		})
		return
	}
	if res.RotatedCookieToken != "" && !fromBearer {
		s.deps.Auth.SetSessionCookie(w, res.RotatedCookieToken, isSecureRequest(r))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"auth_required": true,
		"username":      res.Username,
	})
}

func (s *Server) handleAuthRefresh(w http.ResponseWriter, r *http.Request) {
	tok, fromBearer := auth.ExtractToken(r, false)
	res := s.deps.Auth.Authenticate(tok, true)
	if !res.Authenticated {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	nextTok := tok
	if res.RotatedCookieToken != "" {
		nextTok = res.RotatedCookieToken
		if !fromBearer {
			s.deps.Auth.SetSessionCookie(w, nextTok, isSecureRequest(r))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      res.Username,
		"token":         nextTok,
		"rotated":       res.RotatedCookieToken != "",
	})
}

type pairStartRequest struct {
	DeviceName string `json:"device_name"`
}

func (s *Server) handlePairStart(w http.ResponseWriter, r *http.Request) {
	var req pairStartRequest
	_ = decodeJSON(r, &req)
	res, err := s.pair.Start(req.DeviceName, clientIP(r))
	if err != nil {
		writeError(w, http.StatusTooManyRequests, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handlePairStatus(w http.ResponseWriter, r *http.Request) {
	secret := strings.TrimSpace(r.URL.Query().Get("secret"))
	res := s.pair.Poll(secret)
	writeJSON(w, http.StatusOK, res)
}

type pairApproveRequest struct {
	Code string `json:"code"`
}

func (s *Server) handlePairApprove(w http.ResponseWriter, r *http.Request) {
	var req pairApproveRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	user, _ := r.Context().Value(ctxUserKey).(string)
	dev, err := s.pair.Approve(req.Code, user)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"device_name": dev,
	})
}
