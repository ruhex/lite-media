package media

import (
	"context"
	"encoding/json"
	"litemedia/internal/domain"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type FFProbe struct {
	BinPath string
	Timeout time.Duration
}

func NewFFProbe() *FFProbe {
	bin, err := exec.LookPath("ffprobe")
	if err != nil {
		bin = "ffprobe"
	}
	return &FFProbe{BinPath: bin, Timeout: 10 * time.Second}
}

type ffprobeOut struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
		BitRate  string `json:"bit_rate"`
	} `json:"format"`
}

func (p *FFProbe) Probe(ctx context.Context, absPath string) (domain.MediaMeta, error) {
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, p.BinPath,
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		absPath,
	)
	out, err := cmd.Output()
	if err != nil {
		return domain.MediaMeta{}, err
	}

	var parsed ffprobeOut
	if err := json.Unmarshal(out, &parsed); err != nil {
		return domain.MediaMeta{}, err
	}

	meta := domain.MediaMeta{Probed: true}
	if d, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); err == nil && d > 0 {
		meta.DurationSec = d
	}
	if br, err := strconv.ParseInt(strings.TrimSpace(parsed.Format.BitRate), 10, 64); err == nil && br > 0 {
		meta.Bitrate = br
	}
	for _, s := range parsed.Streams {
		switch s.CodecType {
		case "video":
			if meta.VideoCodec == "" && s.CodecName != "mjpeg" && s.CodecName != "png" {
				meta.VideoCodec = s.CodecName
				meta.Width = s.Width
				meta.Height = s.Height
			}
		case "audio":
			if meta.AudioCodec == "" {
				meta.AudioCodec = s.CodecName
			}
		}
	}
	return meta, nil
}
