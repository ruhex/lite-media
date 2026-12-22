package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"litemedia/internal/auth"
	"litemedia/internal/scanner"
	"litemedia/internal/store"
	"litemedia/web"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAPIv1EndToEndAndroidAndWeb(t *testing.T) {
	mediaDir := t.TempDir()
	stateDir := t.TempDir()

	// Create sample folder + fake mp4 payload
	movieDir := filepath.Join(mediaDir, "SciFi")
	if err := os.MkdirAll(movieDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleBytes := bytes.Repeat([]byte("0123456789ABCDEF"), 128)
	if err := os.WriteFile(filepath.Join(movieDir, "Demo Movie.mp4"), sampleBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	authMgr, err := auth.NewManager(auth.Config{
		StateDir:      stateDir,
		Username:      "admin",
		Password:      "tvpass",
		SessionTTL:    time.Hour,
		SessionRotate: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	progStore, err := store.NewProgressStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	catStore, err := store.NewCatalogStore(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	lib := scanner.NewLibrary(mediaDir, nil, catStore, progStore, nil)
	n, err := lib.Scan(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("expected 1 video scanned, got %d err=%v", n, err)
	}

	srv := NewServer(Deps{
		Auth:     authMgr,
		Library:  lib,
		Progress: progStore,
		WebFS:    web.FS,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Public discovery endpoint (Android TV before login)
	resp, err := http.Get(ts.URL + "/api/v1/server/info")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("server/info failed: %v status=%v", err, resp)
	}
	var info map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&info)
	resp.Body.Close()
	if info["name"] != "LiteMedia" || info["auth_required"] != true {
		t.Fatalf("unexpected server/info: %+v", info)
	}

	// 2. Protected library rejects unauthenticated requests
	resp, _ = http.Get(ts.URL + "/api/v1/library")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// 3. Login returns Bearer token (Android TV) + Set-Cookie (Web)
	loginBody := bytes.NewBufferString(`{"username":"admin","password":"tvpass"}`)
	resp, err = http.Post(ts.URL+"/api/v1/auth/login", "application/json", loginBody)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: %v", err)
	}
	var loginData struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginData)
	cookies := resp.Cookies()
	resp.Body.Close()
	if loginData.Token == "" || len(cookies) == 0 {
		t.Fatalf("expected both bearer token and session cookie")
	}

	// 4. Browse root using Bearer auth -> sees SciFi folder
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/library", nil)
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("browse failed: %v", err)
	}
	var browse scanner.BrowseResult
	_ = json.NewDecoder(resp.Body).Decode(&browse)
	resp.Body.Close()
	if len(browse.Folders) != 1 || browse.Folders[0].Name != "SciFi" {
		t.Fatalf("expected SciFi folder, got %+v", browse.Folders)
	}

	// 5. Browse inside SciFi -> gets video ID
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/library?folder=SciFi", nil)
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	resp, _ = http.DefaultClient.Do(req)
	var sub scanner.BrowseResult
	_ = json.NewDecoder(resp.Body).Decode(&sub)
	resp.Body.Close()
	if len(sub.Items) != 1 || sub.Items[0].Name != "Demo Movie" {
		t.Fatalf("expected Demo Movie item, got %+v", sub.Items)
	}
	vidID := sub.Items[0].ID

	// 6. Save progress & verify Continue Watching
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/media/"+vidID+"/progress",
		bytes.NewBufferString(`{"position_sec":45.5,"duration_sec":600}`))
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("progress update failed: %d", resp.StatusCode)
	}
	resp.Body.Close()

	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/continue", nil)
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	resp, _ = http.DefaultClient.Do(req)
	var cont struct {
		Items []struct {
			ID          string  `json:"id"`
			PositionSec float64 `json:"position_sec"`
		} `json:"items"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&cont)
	resp.Body.Close()
	if len(cont.Items) != 1 || cont.Items[0].ID != vidID || cont.Items[0].PositionSec != 45.5 {
		t.Fatalf("unexpected continue watching: %+v", cont.Items)
	}

	// 7. Range streaming (HTTP 206 Partial Content) with ?token= query param
	req, _ = http.NewRequest(http.MethodGet, ts.URL+"/api/v1/stream/"+vidID+"?token="+loginData.Token, nil)
	req.Header.Set("Range", "bytes=0-15")
	resp, _ = http.DefaultClient.Do(req)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "0123456789ABCDEF" {
		t.Fatalf("expected 206 + 16 bytes, got status=%d body=%q", resp.StatusCode, string(body))
	}

	// 8. Cross-origin cookie POST must be rejected (CSRF protection)
	req, _ = http.NewRequest(http.MethodPost, ts.URL+"/api/v1/media/"+vidID+"/favorite",
		bytes.NewBufferString(`{"value":true}`))
	req.AddCookie(cookies[0])
	req.Header.Set("Origin", "https://evil.example")
	resp, _ = http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin cookie POST, got %d", resp.StatusCode)
	}

	// 9. DELETE /api/v1/media/{id} removes file from disk and library index
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/media/"+vidID, nil)
	req.Header.Set("Authorization", "Bearer "+loginData.Token)
	resp, _ = http.DefaultClient.Do(req)
	var delResp struct {
		OK            bool   `json:"ok"`
		FileDeleted   bool   `json:"file_deleted"`
		TorrentAction string `json:"torrent_action"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&delResp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !delResp.OK || !delResp.FileDeleted || delResp.TorrentAction != "none" {
		t.Fatalf("unexpected delete response: status=%d body=%+v", resp.StatusCode, delResp)
	}
	if _, err := os.Stat(filepath.Join(movieDir, "Demo Movie.mp4")); !os.IsNotExist(err) {
		t.Fatalf("expected deleted video file to be gone from disk")
	}
	if _, _, ok := lib.Get(vidID); ok {
		t.Fatalf("expected deleted video to be removed from library index")
	}
}

func TestLocaleKeyParity(t *testing.T) {
	ruRaw, err := web.FS.ReadFile("locales/ru.json")
	if err != nil {
		t.Fatal(err)
	}
	enRaw, err := web.FS.ReadFile("locales/en.json")
	if err != nil {
		t.Fatal(err)
	}
	var ru, en map[string]string
	if err := json.Unmarshal(ruRaw, &ru); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(enRaw, &en); err != nil {
		t.Fatal(err)
	}
	for k := range ru {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q present in ru.json but missing in en.json", k)
		}
	}
	for k := range en {
		if _, ok := ru[k]; !ok {
			t.Errorf("key %q present in en.json but missing in ru.json", k)
		}
	}
}
