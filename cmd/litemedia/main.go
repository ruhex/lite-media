package main

import (
	"context"
	"errors"
	"fmt"
	"litemedia/internal/auth"
	"litemedia/internal/config"
	"litemedia/internal/httpapi"
	"litemedia/internal/ltseed"
	"litemedia/internal/media"
	"litemedia/internal/scanner"
	"litemedia/internal/store"
	"litemedia/web"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	if cfg.HashPasswordOnly != "" {
		h, err := auth.HashPassword(cfg.HashPasswordOnly)
		if err != nil {
			log.Fatalf("hash error: %v", err)
		}
		fmt.Println(h)
		return
	}

	if err := os.MkdirAll(cfg.StateDir, 0o755); err != nil {
		log.Fatalf("failed creating state dir %s: %v", cfg.StateDir, err)
	}

	authMgr, err := auth.NewManager(auth.Config{
		StateDir:      cfg.StateDir,
		Username:      cfg.Username,
		Password:      cfg.Password,
		PasswordHash:  cfg.PasswordHash,
		SessionTTL:    cfg.SessionTTL,
		SessionRotate: cfg.SessionRotate,
		Disabled:      cfg.NoAuth,
	})
	if err != nil {
		log.Fatalf("auth init failed: %v", err)
	}
	if gen := authMgr.GeneratedPassword(); gen != "" {
		log.Printf("================================================================")
		log.Printf("[auth] First boot generated credentials:")
		log.Printf("[auth]   Username: %s", authMgr.Username())
		log.Printf("[auth]   Password: %s", gen)
		log.Printf("[auth] Hash saved to %s/auth.json (0600)", cfg.StateDir)
		log.Printf("================================================================")
	}

	progressStore, err := store.NewProgressStore(cfg.StateDir)
	if err != nil {
		log.Fatalf("progress store failed: %v", err)
	}
	catalogCache, err := store.NewCatalogStore(cfg.StateDir)
	if err != nil {
		log.Fatalf("catalog cache failed: %v", err)
	}
	thumbs, err := media.NewThumbGenerator(cfg.StateDir, cfg.ThumbWorkers)
	if err != nil {
		log.Fatalf("thumb generator failed: %v", err)
	}
	trickplay, err := media.NewTrickplayGenerator(cfg.StateDir)
	if err != nil {
		log.Fatalf("trickplay generator failed: %v", err)
	}
	subtitles, err := media.NewSubtitleManager(cfg.StateDir, cfg.ASRURL, cfg.OpenRouterKey, cfg.OpenRouterModel)
	if err != nil {
		log.Fatalf("subtitle manager failed: %v", err)
	}
	hlsMgr, err := media.NewHLSManager(cfg.HLSTempDir, cfg.HLSIdleTimeout)
	if err != nil {
		log.Fatalf("HLS manager failed: %v", err)
	}
	defer hlsMgr.Close()

	prober := media.NewFFProbe()
	library := scanner.NewLibrary(cfg.MediaDir, prober, catalogCache, progressStore, thumbs)

	if count, err := library.Scan(context.Background()); err != nil {
		log.Printf("[scanner] Initial scan warning (%s): %v", cfg.MediaDir, err)
	} else {
		log.Printf("[scanner] Indexed %d video files in %s", count, library.RootDir())
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.ScanInterval > 0 {
		go func() {
			ticker := time.NewTicker(cfg.ScanInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if n, err := library.Scan(ctx); err == nil {
						log.Printf("[scanner] Periodic scan complete: %d videos", n)
					}
				}
			}
		}()
	}

	var torrentClient *ltseed.Client
	if cfg.LTSeedURL != "" && cfg.LTSeedAPIKey != "" {
		torrentClient = ltseed.NewClient(cfg.LTSeedURL, cfg.LTSeedAPIKey, cfg.LTSeedDownloadsDir)
		log.Printf("[ltseed] Integration enabled (url=%s, downloads_dir=%s)", cfg.LTSeedURL, cfg.LTSeedDownloadsDir)
	}

	srv := httpapi.NewServer(httpapi.Deps{
		Auth:      authMgr,
		Library:   library,
		Progress:  progressStore,
		Thumbs:    thumbs,
		Trickplay: trickplay,
		Subtitles: subtitles,
		Torrents:  torrentClient,
		HLS:       hlsMgr,
		WebFS:     web.FS,
	})

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		log.Printf("[server] Shutting down gracefully...")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutCtx)
	}()

	log.Printf("[server] LiteMedia %s listening on http://%s (auth=%v)", httpapi.AppVersion, cfg.ListenAddr, authMgr.Enabled())
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}
