package domain

import "strings"

type PlaybackMode string

const (
	PlaybackDirect PlaybackMode = "direct"
	PlaybackRemux  PlaybackMode = "remux"
	PlaybackHLS    PlaybackMode = "hls"
)

type MediaMeta struct {
	DurationSec float64 `json:"duration_sec"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	VideoCodec  string  `json:"video_codec"`
	AudioCodec  string  `json:"audio_codec"`
	Bitrate     int64   `json:"bitrate"`
	Probed      bool    `json:"probed"`
}

type MediaItem struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	RelPath     string    `json:"rel_path"`
	Folder      string    `json:"folder"`
	Ext         string    `json:"ext"`
	Size        int64     `json:"size"`
	ModTime     int64     `json:"mod_time"`
	Meta        MediaMeta `json:"meta"`
	ThumbReady  bool      `json:"thumb_ready"`
	PositionSec float64   `json:"position_sec"`
	Watched     bool      `json:"watched"`
	Favorite    bool      `json:"favorite"`
	LastPlayed  int64     `json:"last_played"`
	Recommended PlaybackMode `json:"recommended_mode"`
}

type FolderItem struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	VideoCount int    `json:"video_count"`
	TotalSize  int64  `json:"total_size"`
	CoverID    string `json:"cover_id,omitempty"`
}

type WatchProgress struct {
	PositionSec float64 `json:"position_sec"`
	DurationSec float64 `json:"duration_sec"`
	Watched     bool    `json:"watched"`
	Favorite    bool    `json:"favorite"`
	UpdatedAt   int64   `json:"updated_at"`
}

// RecommendPlayback picks the cheapest reliable playback mode for standard browsers.
// - MP4/M4V/MOV/WebM with H.264/VP8/VP9/AV1 + AAC/MP3/Opus/Vorbis => Direct Play (0 CPU)
// - MKV/TS with H.264 + AAC => Remux via HLS copy (~1% CPU)
// - Anything else (HEVC/AC3/DTS/AVI/etc.) => HLS transcode
func RecommendPlayback(ext string, meta MediaMeta) PlaybackMode {
	e := strings.ToLower(strings.TrimPrefix(ext, "."))
	vc := strings.ToLower(meta.VideoCodec)
	ac := strings.ToLower(meta.AudioCodec)

	isWebContainer := e == "mp4" || e == "m4v" || e == "mov" || e == "webm"
	if !meta.Probed {
		if isWebContainer {
			return PlaybackDirect
		}
		return PlaybackHLS
	}

	directVideo := vc == "h264" || vc == "avc1" || (e == "webm" && (vc == "vp8" || vc == "vp9" || vc == "av1"))
	directAudio := ac == "" || ac == "aac" || ac == "mp3" || (e == "webm" && (ac == "opus" || ac == "vorbis"))

	if isWebContainer && directVideo && directAudio {
		return PlaybackDirect
	}
	if vc == "h264" && (ac == "" || ac == "aac" || ac == "mp3") {
		return PlaybackRemux
	}
	return PlaybackHLS
}

func ResolutionBadge(height int) string {
	switch {
	case height >= 2100:
		return "4K"
	case height >= 1400:
		return "1440p"
	case height >= 1000:
		return "1080p"
	case height >= 700:
		return "720p"
	case height >= 460:
		return "480p"
	case height > 0:
		return "SD"
	default:
		return ""
	}
}
