package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("super-secret-123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("super-secret-123", hash) {
		t.Fatalf("expected valid password to verify")
	}
	if VerifyPassword("wrong-pass", hash) {
		t.Fatalf("expected wrong password to fail")
	}
}

func TestLoginRotationAndRateLimit(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(Config{
		StateDir:      dir,
		Username:      "admin",
		Password:      "secret",
		SessionTTL:    time.Hour,
		SessionRotate: time.Second,
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	// Rate limit after 8 bad attempts
	for i := 0; i < maxFailedAttempts; i++ {
		res := mgr.Login("admin", "bad", "10.0.0.5")
		if res.OK || res.RateLimited {
			t.Fatalf("attempt %d: unexpected result %+v", i, res)
		}
	}
	locked := mgr.Login("admin", "secret", "10.0.0.5")
	if !locked.RateLimited || locked.RetryAfterSec <= 0 {
		t.Fatalf("expected IP to be rate-limited, got %+v", locked)
	}

	// Valid login from different IP
	ok := mgr.Login("admin", "secret", "10.0.0.6")
	if !ok.OK || ok.CookieToken == "" {
		t.Fatalf("expected login success, got %+v", ok)
	}

	// Immediate authenticate succeeds without rotation
	s1 := mgr.Authenticate(ok.CookieToken, true)
	if !s1.Authenticated || s1.RotatedCookieToken != "" {
		t.Fatalf("unexpected initial auth: %+v", s1)
	}

	// After rotate interval, token rotates and old token still works during grace window
	time.Sleep(1100 * time.Millisecond)
	s2 := mgr.Authenticate(ok.CookieToken, true)
	if !s2.Authenticated || s2.RotatedCookieToken == "" {
		t.Fatalf("expected token rotation, got %+v", s2)
	}
	sGrace := mgr.Authenticate(ok.CookieToken, false)
	if !sGrace.Authenticated {
		t.Fatalf("expected previous token to work during grace window")
	}
	sNew := mgr.Authenticate(s2.RotatedCookieToken, false)
	if !sNew.Authenticated {
		t.Fatalf("expected rotated token to work")
	}

	// Logout revokes session
	mgr.Logout(s2.RotatedCookieToken)
	if mgr.Authenticate(s2.RotatedCookieToken, false).Authenticated {
		t.Fatalf("expected logged out token to fail")
	}
}

func TestExtractToken(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/stream/abc?token=qtok", nil)
	tok, bearer := ExtractToken(req, true)
	if tok != "qtok" || !bearer {
		t.Fatalf("expected query token, got %q bearer=%v", tok, bearer)
	}
	tokNoQ, _ := ExtractToken(req, false)
	if tokNoQ != "" {
		t.Fatalf("expected empty token when allowQuery=false, got %q", tokNoQ)
	}

	req.Header.Set("Authorization", "Bearer btok")
	tok, bearer = ExtractToken(req, false)
	if tok != "btok" || !bearer {
		t.Fatalf("expected bearer token, got %q bearer=%v", tok, bearer)
	}
}

func TestQuickConnectPairing(t *testing.T) {
	mgr, err := NewManager(Config{
		StateDir: t.TempDir(),
		Username: "admin",
		Password: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	pm := NewPairManager(mgr)
	started, err := pm.Start("MiTV", "10.0.0.5")
	if err != nil || len(started.Code) != 6 || started.Secret == "" {
		t.Fatalf("Start failed: %+v err=%v", started, err)
	}

	if st := pm.Poll(started.Secret); st.Status != "pending" {
		t.Fatalf("expected pending, got %+v", st)
	}

	// Approve with formatted code "123-456"
	formatted := started.Code[:3] + "-" + started.Code[3:]
	dev, err := pm.Approve(formatted, "admin")
	if err != nil || dev != "MiTV" {
		t.Fatalf("Approve failed: dev=%q err=%v", dev, err)
	}

	st := pm.Poll(started.Secret)
	if st.Status != "approved" || st.Token == "" || st.Username != "admin" {
		t.Fatalf("expected approved with token, got %+v", st)
	}
	// Token must actually authenticate
	if !mgr.Authenticate(st.Token, false).Authenticated {
		t.Fatalf("issued pairing token failed Authenticate")
	}
	// Second poll must be expired (one-time pickup)
	if st2 := pm.Poll(started.Secret); st2.Status != "expired" {
		t.Fatalf("expected one-time consume, got %+v", st2)
	}
}
