package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	CookieName        = "litemedia_sid"
	defaultIterations = 100000
	graceWindow       = 60 * time.Second
	maxFailedAttempts = 8
	rateWindow        = 5 * time.Minute
	lockoutDuration   = 5 * time.Minute
)

type Config struct {
	StateDir      string
	Username      string
	Password      string
	PasswordHash  string
	SessionTTL    time.Duration
	SessionRotate time.Duration
	Disabled      bool
}

type SessionResult struct {
	Authenticated      bool
	Username           string
	RotatedCookieToken string
}

type LoginResult struct {
	OK            bool
	RateLimited   bool
	RetryAfterSec int
	Username      string
	CookieToken   string
	Error         string
}

type authFile struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
}

type sessionRecord struct {
	Username          string `json:"username"`
	TokenHash         string `json:"token_hash"`
	PrevTokenHash     string `json:"prev_token_hash,omitempty"`
	PrevExpiresUnix   int64  `json:"prev_expires_unix,omitempty"`
	RotatedAtUnix     int64  `json:"rotated_at_unix"`
	ExpiresAtUnix     int64  `json:"expires_at_unix"`
}

type sessionsFile struct {
	Sessions []sessionRecord `json:"sessions"`
}

type ipAttempt struct {
	Failures    int
	WindowStart time.Time
	LockedUntil time.Time
}

type Manager struct {
	cfg          Config
	authPath     string
	sessionsPath string

	mu            sync.Mutex
	username      string
	passwordHash  string
	generatedPass string
	sessions      []sessionRecord
	attempts      map[string]*ipAttempt
}

func NewManager(cfg Config) (*Manager, error) {
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = 30 * 24 * time.Hour
	}
	if cfg.SessionRotate <= 0 {
		cfg.SessionRotate = time.Hour
	}
	if cfg.Username == "" {
		cfg.Username = "admin"
	}
	m := &Manager{
		cfg:          cfg,
		authPath:     filepath.Join(cfg.StateDir, "auth.json"),
		sessionsPath: filepath.Join(cfg.StateDir, "sessions.json"),
		username:     cfg.Username,
		attempts:     make(map[string]*ipAttempt),
	}
	if cfg.Disabled {
		return m, nil
	}
	if err := os.MkdirAll(cfg.StateDir, 0o755); err != nil {
		return nil, err
	}
	if err := m.initCredentials(); err != nil {
		return nil, err
	}
	m.loadSessions()
	return m, nil
}

func (m *Manager) Enabled() bool { return !m.cfg.Disabled }

func (m *Manager) GeneratedPassword() string { return m.generatedPass }

func (m *Manager) Username() string { return m.username }

func (m *Manager) initCredentials() error {
	if m.cfg.PasswordHash != "" {
		m.passwordHash = m.cfg.PasswordHash
		return nil
	}
	if m.cfg.Password != "" {
		h, err := HashPassword(m.cfg.Password)
		if err != nil {
			return err
		}
		m.passwordHash = h
		return nil
	}
	if data, err := os.ReadFile(m.authPath); err == nil {
		var af authFile
		if json.Unmarshal(data, &af) == nil && af.PasswordHash != "" {
			if af.Username != "" {
				m.username = af.Username
			}
			m.passwordHash = af.PasswordHash
			return nil
		}
	}
	// First boot: generate strong random 16-char password and persist hash with 0600
	pass, err := randomPassword(16)
	if err != nil {
		return err
	}
	h, err := HashPassword(pass)
	if err != nil {
		return err
	}
	m.passwordHash = h
	m.generatedPass = pass
	return writeJSONAtomic(m.authPath, authFile{
		Username:     m.username,
		PasswordHash: m.passwordHash,
	}, 0o600)
}

func (m *Manager) Login(username, password, remoteIP string) LoginResult {
	if m.cfg.Disabled {
		return LoginResult{OK: true, Username: m.username}
	}

	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()

	att := m.attempts[remoteIP]
	if att != nil && now.Before(att.LockedUntil) {
		retry := int(time.Until(att.LockedUntil).Seconds()) + 1
		return LoginResult{
			RateLimited:   true,
			RetryAfterSec: retry,
			Error:         "too many failed login attempts",
		}
	}

	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(m.username)) == 1
	passOK := VerifyPassword(password, m.passwordHash)
	if !userOK || !passOK {
		if att == nil || now.Sub(att.WindowStart) > rateWindow {
			att = &ipAttempt{WindowStart: now}
			m.attempts[remoteIP] = att
		}
		att.Failures++
		if att.Failures >= maxFailedAttempts {
			att.LockedUntil = now.Add(lockoutDuration)
		}
		return LoginResult{Error: "invalid username or password"}
	}

	delete(m.attempts, remoteIP)
	token, err := randomHex(32)
	if err != nil {
		return LoginResult{Error: "failed to generate session token"}
	}
	now = time.Now()
	m.pruneExpiredLocked(now.Unix())
	m.sessions = append(m.sessions, sessionRecord{
		Username:      m.username,
		TokenHash:     sha256Hex(token),
		RotatedAtUnix: now.Unix(),
		ExpiresAtUnix: now.Add(m.cfg.SessionTTL).Unix(),
	})
	_ = m.saveSessionsLocked()

	return LoginResult{
		OK:          true,
		Username:    m.username,
		CookieToken: token,
	}
}

// IssueSession creates a new persisted session token for an already-authenticated user
// (used by Quick Connect TV device pairing).
func (m *Manager) IssueSession(username string) (string, error) {
	if username == "" {
		username = m.username
	}
	if m.cfg.Disabled {
		return "", nil
	}
	now := time.Now()
	token, err := randomHex(32)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now = time.Now()
	m.pruneExpiredLocked(now.Unix())
	m.sessions = append(m.sessions, sessionRecord{
		Username:      username,
		TokenHash:     sha256Hex(token),
		RotatedAtUnix: now.Unix(),
		ExpiresAtUnix: now.Add(m.cfg.SessionTTL).Unix(),
	})
	if err := m.saveSessionsLocked(); err != nil {
		return "", err
	}
	return token, nil
}

func (m *Manager) Logout(cookieToken string) {
	if m.cfg.Disabled || cookieToken == "" {
		return
	}
	h := sha256Hex(cookieToken)
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.sessions[:0]
	for _, s := range m.sessions {
		if s.TokenHash != h && s.PrevTokenHash != h {
			kept = append(kept, s)
		}
	}
	m.sessions = kept
	_ = m.saveSessionsLocked()
}

func (m *Manager) Authenticate(cookieToken string, allowRotate bool) SessionResult {
	if m.cfg.Disabled {
		return SessionResult{Authenticated: true, Username: m.username}
	}
	if cookieToken == "" {
		return SessionResult{}
	}

	now := time.Now()
	nowUnix := now.Unix()
	h := sha256Hex(cookieToken)

	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := m.pruneExpiredLocked(nowUnix)
	for i := range m.sessions {
		s := &m.sessions[i]
		matchCur := subtle.ConstantTimeCompare([]byte(s.TokenHash), []byte(h)) == 1
		matchPrev := s.PrevTokenHash != "" && nowUnix <= s.PrevExpiresUnix &&
			subtle.ConstantTimeCompare([]byte(s.PrevTokenHash), []byte(h)) == 1
		if !matchCur && !matchPrev {
			continue
		}

		res := SessionResult{Authenticated: true, Username: s.Username}
		if allowRotate && matchCur && nowUnix-s.RotatedAtUnix >= int64(m.cfg.SessionRotate.Seconds()) {
			if nextTok, err := randomHex(32); err == nil {
				s.PrevTokenHash = s.TokenHash
				s.PrevExpiresUnix = now.Add(graceWindow).Unix()
				s.TokenHash = sha256Hex(nextTok)
				s.RotatedAtUnix = nowUnix
				s.ExpiresAtUnix = now.Add(m.cfg.SessionTTL).Unix()
				res.RotatedCookieToken = nextTok
				dirty = true
			}
		} else {
			// Sliding TTL refresh on activity (persisted lazily on rotation or logout)
			s.ExpiresAtUnix = now.Add(m.cfg.SessionTTL).Unix()
		}
		if dirty {
			_ = m.saveSessionsLocked()
		}
		return res
	}
	if dirty {
		_ = m.saveSessionsLocked()
	}
	return SessionResult{}
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string, secure bool) {
	maxAge := int(m.cfg.SessionTTL.Seconds())
	if token == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func ExtractCookie(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// ExtractToken supports both native clients (Authorization: Bearer <token>)
// and web browsers (HttpOnly cookie), with optional query ?token= for media players.
func ExtractToken(r *http.Request, allowQuery bool) (token string, fromBearer bool) {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:]), true
	}
	if tok := ExtractCookie(r); tok != "" {
		return tok, false
	}
	if allowQuery {
		if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
			return q, true
		}
	}
	return "", false
}

func (m *Manager) pruneExpiredLocked(nowUnix int64) bool {
	orig := len(m.sessions)
	kept := m.sessions[:0]
	for _, s := range m.sessions {
		if s.ExpiresAtUnix > nowUnix {
			kept = append(kept, s)
		}
	}
	m.sessions = kept
	return len(m.sessions) != orig
}

func (m *Manager) loadSessions() {
	data, err := os.ReadFile(m.sessionsPath)
	if err != nil {
		return
	}
	var sf sessionsFile
	if json.Unmarshal(data, &sf) == nil {
		m.sessions = sf.Sessions
		m.pruneExpiredLocked(time.Now().Unix())
	}
}

func (m *Manager) saveSessionsLocked() error {
	return writeJSONAtomic(m.sessionsPath, sessionsFile{Sessions: m.sessions}, 0o600)
}

// HashPassword produces pbkdf2_sha256$<iterations>$<salt_b64>$<dk_b64>.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(password), salt, defaultIterations, 32)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s",
		defaultIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk)), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 10000 || iter > 5000000 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(password), salt, iter, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// Pure Go stdlib RFC 2898 PBKDF2-HMAC-SHA256.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := func(data []byte) []byte {
		mac := hmac.New(sha256.New, password)
		mac.Write(data)
		return mac.Sum(nil)
	}
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	var out []byte
	buf := make([]byte, len(salt)+4)
	copy(buf, salt)

	for block := 1; block <= numBlocks; block++ {
		buf[len(salt)] = byte(block >> 24)
		buf[len(salt)+1] = byte(block >> 16)
		buf[len(salt)+2] = byte(block >> 8)
		buf[len(salt)+3] = byte(block)

		u := prf(buf)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			u = prf(u)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func randomPassword(length int) (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, length)
	for i := range out {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out), nil
}

func writeJSONAtomic(path string, v any, perm os.FileMode) error {
	if path == "" {
		return errors.New("empty path")
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
