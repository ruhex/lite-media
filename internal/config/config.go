package config

import (
	"flag"
	"os"
	"strconv"
	"time"
)

type Config struct {
	ListenAddr       string
	MediaDir         string
	StateDir         string
	ScanInterval     time.Duration
	ThumbWorkers     int
	ASRURL             string
	OpenRouterKey      string
	OpenRouterModel    string
	LTSeedURL          string
	LTSeedAPIKey       string
	LTSeedDownloadsDir string
	HLSTempDir         string
	HLSIdleTimeout   time.Duration
	Username         string
	Password         string
	PasswordHash     string
	SessionTTL       time.Duration
	SessionRotate    time.Duration
	NoAuth           bool
	HashPasswordOnly string
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func Parse(args []string) (Config, error) {
	fs := flag.NewFlagSet("litemedia", flag.ContinueOnError)
	var cfg Config
	var scanSec int
	var ttlDays int
	var rotateMin int

	fs.StringVar(&cfg.ListenAddr, "listen", envOr("LITEMEDIA_LISTEN", "0.0.0.0:8096"), "HTTP listen address")
	fs.StringVar(&cfg.MediaDir, "media-dir", envOr("LITEMEDIA_MEDIA_DIR", "/data/media"), "Root media directory")
	fs.StringVar(&cfg.StateDir, "state-dir", envOr("LITEMEDIA_STATE_DIR", "/data/state"), "Persistent state & cache directory")
	fs.IntVar(&scanSec, "scan-interval", envIntOr("LITEMEDIA_SCAN_INTERVAL", 300), "Periodic background library scan interval (seconds, 0=off)")
	fs.IntVar(&cfg.ThumbWorkers, "thumb-workers", envIntOr("LITEMEDIA_THUMB_WORKERS", 2), "Concurrent ffmpeg thumbnail workers")
	fs.StringVar(&cfg.ASRURL, "asr-url", envOr("LITEMEDIA_ASR_URL", ""), "Optional local faster-whisper ASR service URL (e.g. http://litemedia-asr:8097)")
	fs.StringVar(&cfg.OpenRouterKey, "openrouter-key", envOr("LITEMEDIA_OPENROUTER_API_KEY", ""), "Optional OpenRouter API key for high-quality subtitle translation")
	fs.StringVar(&cfg.OpenRouterModel, "openrouter-model", envOr("LITEMEDIA_OPENROUTER_MODEL", "google/gemma-4-26b-a4b-it:free"), "OpenRouter model slug for subtitle translation")
	fs.StringVar(&cfg.LTSeedURL, "ltseed-url", envOr("LITEMEDIA_LTSEED_URL", ""), "Optional LT-Seed torrent server URL (e.g. http://lt-seed:9091)")
	fs.StringVar(&cfg.LTSeedAPIKey, "ltseed-api-key", envOr("LITEMEDIA_LTSEED_API_KEY", ""), "Optional LT-Seed API key (full scope) for torrent-aware file deletion")
	fs.StringVar(&cfg.LTSeedDownloadsDir, "ltseed-downloads-dir", envOr("LITEMEDIA_LTSEED_DOWNLOADS_DIR", "/downloads"), "LT-Seed container downloads root path mapped to media-dir")
	fs.StringVar(&cfg.HLSTempDir, "hls-dir", envOr("LITEMEDIA_HLS_DIR", ""), "Temporary HLS segment directory (default: <state-dir>/hls)")
	fs.StringVar(&cfg.Username, "user", envOr("LITEMEDIA_USER", "admin"), "Admin username")
	fs.StringVar(&cfg.Password, "password", envOr("LITEMEDIA_PASSWORD", ""), "Plaintext admin password (dev only)")
	fs.StringVar(&cfg.PasswordHash, "password-hash", envOr("LITEMEDIA_PASSWORD_HASH", ""), "PBKDF2 password hash")
	fs.IntVar(&ttlDays, "session-ttl-days", envIntOr("LITEMEDIA_SESSION_TTL_DAYS", 30), "Sliding session TTL in days")
	fs.IntVar(&rotateMin, "session-rotate-min", envIntOr("LITEMEDIA_SESSION_ROTATE_MIN", 60), "Session cookie rotation interval in minutes")
	fs.BoolVar(&cfg.NoAuth, "no-auth", os.Getenv("LITEMEDIA_NO_AUTH") == "1", "Disable login authentication")
	fs.StringVar(&cfg.HashPasswordOnly, "hash-password", "", "Print PBKDF2-HMAC-SHA256 hash for password and exit")

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if cfg.ThumbWorkers < 1 {
		cfg.ThumbWorkers = 1
	}
	if cfg.ThumbWorkers > 8 {
		cfg.ThumbWorkers = 8
	}
	cfg.ScanInterval = time.Duration(scanSec) * time.Second
	cfg.SessionTTL = time.Duration(ttlDays) * 24 * time.Hour
	cfg.SessionRotate = time.Duration(rotateMin) * time.Minute
	cfg.HLSIdleTimeout = 5 * time.Minute
	if cfg.HLSTempDir == "" {
		cfg.HLSTempDir = cfg.StateDir + "/hls"
	}
	return cfg, nil
}
