package domain

import "context"

// ProgressRepository persists Continue Watching positions, watched flags, and favorites.
type ProgressRepository interface {
	Get(id string) (WatchProgress, bool)
	All() map[string]WatchProgress
	UpdatePosition(id string, posSec, durSec float64) (WatchProgress, error)
	SetWatched(id string, watched bool) (WatchProgress, error)
	SetFavorite(id string, favorite bool) (WatchProgress, error)
}

// CatalogCache persists probed ffprobe metadata keyed by file identity.
type CatalogCache interface {
	Get(relPath string, size, modTime int64) (MediaMeta, bool)
	Put(relPath string, size, modTime int64, meta MediaMeta)
	Flush() error
}

// MediaProber extracts video/audio metadata from a media file.
type MediaProber interface {
	Probe(ctx context.Context, absPath string) (MediaMeta, error)
}

// ThumbnailService lazily generates and caches JPEG thumbnails on disk.
type ThumbnailService interface {
	PathIfReady(id string) (string, bool)
	Ensure(ctx context.Context, id, absPath string, durationSec float64) (string, error)
}

// TrickplayInfo describes a generated storyboard sprite sheet for timeline scrubbing previews.
type TrickplayInfo struct {
	Ready       bool   `json:"ready"`
	Generating  bool   `json:"generating,omitempty"`
	IntervalSec int    `json:"interval_sec,omitempty"`
	TileWidth   int    `json:"tile_width,omitempty"`
	TileHeight  int    `json:"tile_height,omitempty"`
	Columns     int    `json:"columns,omitempty"`
	Rows        int    `json:"rows,omitempty"`
	Count       int    `json:"count,omitempty"`
	SpriteURL   string `json:"sprite_url,omitempty"`
}

// TrickplayService lazily generates and caches storyboard sprite sheets on disk.
type TrickplayService interface {
	GetOrTrigger(id, absPath string, durationSec float64) TrickplayInfo
	SpritePath(id string) (string, bool)
}

type SubtitleCue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

type SubtitleResponse struct {
	Ready      bool          `json:"ready"`
	Generating bool          `json:"generating"`
	Language   string        `json:"language,omitempty"`
	Source     string        `json:"source,omitempty"` // "cache" | "sidecar" | "embedded" | "asr"
	Error      string        `json:"error,omitempty"`
	Cues       []SubtitleCue `json:"cues"`
}

// SubtitleService provides real-time Russian subtitles from embedded/sidecar tracks or chunked ASR.
type SubtitleService interface {
	StartOrPrioritize(id, absPath string, durationSec, fromSec float64) SubtitleResponse
	Poll(id string, posSec float64) SubtitleResponse
	WebVTT(id string) (string, bool)
}

type TorrentDeleteAction string

const (
	TorrentActionNone    TorrentDeleteAction = "none"
	TorrentActionPaused  TorrentDeleteAction = "paused_torrent"
	TorrentActionDeleted TorrentDeleteAction = "deleted_torrent"
)

type TorrentDeleteResult struct {
	Action       TorrentDeleteAction `json:"torrent_action"`
	TorrentID    string              `json:"torrent_id,omitempty"`
	TorrentName  string              `json:"torrent_name,omitempty"`
	FilesRemoved bool                `json:"-"`
}

// TorrentIntegrator coordinates media file deletion with an external torrent daemon (LT-Seed).
type TorrentIntegrator interface {
	HandleFileDeletion(ctx context.Context, relPath string) (TorrentDeleteResult, error)
}
