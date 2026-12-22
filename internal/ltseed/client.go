package ltseed

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"litemedia/internal/domain"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// Client integrates LiteMedia with an external LT-Seed torrent daemon via API Key.
type Client struct {
	baseURL       string
	apiKey        string
	downloadsRoot string
	httpClient    *http.Client
}

func NewClient(baseURL, apiKey, downloadsRoot string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	root := strings.TrimRight(strings.TrimSpace(downloadsRoot), "/")
	if root == "" {
		root = "/downloads"
	}
	return &Client{
		baseURL:       base,
		apiKey:        strings.TrimSpace(apiKey),
		downloadsRoot: root,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

type torrentSummary struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

type torrentsListResp struct {
	Torrents []torrentSummary `json:"torrents"`
}

type torrentFileEntry struct {
	Index  int    `json:"index"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Done   int64  `json:"done"`
	Exists bool   `json:"exists"`
}

type torrentFilesResp struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	SavePath string             `json:"save_path"`
	Files    []torrentFileEntry `json:"files"`
}

// HandleFileDeletion finds the torrent owning relPath in LT-Seed and:
//   - If the torrent contains only 1 file (or <= 1 remaining existing file on disk),
//     deletes the entire torrent with delete_files=true.
//   - If the torrent contains multiple existing files, pauses the torrent so the
//     caller can safely delete only the single target video file from disk.
//   - If no torrent owns relPath, returns TorrentActionNone.
func (c *Client) HandleFileDeletion(ctx context.Context, relPath string) (domain.TorrentDeleteResult, error) {
	target := normalizeRelPath(relPath)
	if target == "" {
		return domain.TorrentDeleteResult{Action: domain.TorrentActionNone}, nil
	}

	torrents, err := c.listTorrents(ctx)
	if err != nil {
		return domain.TorrentDeleteResult{}, err
	}

	topSeg := firstSegment(target)
	baseName := path.Base(target)

	// Fast path: match torrents whose name equals target or its top folder segment.
	var primary, fallback []torrentSummary
	for _, t := range torrents {
		tName := normalizeRelPath(t.Name)
		if tName == target || (topSeg != "" && tName == topSeg) {
			primary = append(primary, t)
		} else if strings.Contains(strings.ToLower(target), strings.ToLower(tName)) ||
			strings.Contains(strings.ToLower(tName), strings.ToLower(strings.TrimSuffix(baseName, path.Ext(baseName)))) {
			fallback = append(fallback, t)
		}
	}

	match, err := c.findMatchingTorrent(ctx, target, primary)
	if err != nil {
		return domain.TorrentDeleteResult{}, err
	}
	if match == nil && len(fallback) > 0 {
		match, err = c.findMatchingTorrent(ctx, target, fallback)
		if err != nil {
			return domain.TorrentDeleteResult{}, err
		}
	}

	if match == nil {
		return domain.TorrentDeleteResult{Action: domain.TorrentActionNone}, nil
	}

	existingCount := 0
	for _, f := range match.Files {
		if f.Exists {
			existingCount++
		}
	}

	// Single-file torrent (or last remaining file on disk) -> delete entire torrent + files.
	if len(match.Files) <= 1 || existingCount <= 1 {
		if err := c.deleteTorrent(ctx, match.ID, true); err != nil {
			return domain.TorrentDeleteResult{}, err
		}
		return domain.TorrentDeleteResult{
			Action:       domain.TorrentActionDeleted,
			TorrentID:    match.ID,
			TorrentName:  match.Name,
			FilesRemoved: true,
		}, nil
	}

	// Multi-file torrent -> pause torrent so caller deletes only the target video file.
	if err := c.pauseTorrent(ctx, match.ID); err != nil {
		return domain.TorrentDeleteResult{}, err
	}
	return domain.TorrentDeleteResult{
		Action:       domain.TorrentActionPaused,
		TorrentID:    match.ID,
		TorrentName:  match.Name,
		FilesRemoved: false,
	}, nil
}

func (c *Client) findMatchingTorrent(ctx context.Context, target string, candidates []torrentSummary) (*torrentFilesResp, error) {
	for _, cand := range candidates {
		info, err := c.getTorrentFiles(ctx, cand.ID)
		if err != nil {
			return nil, err
		}
		if info == nil {
			continue
		}
		subdir := c.saveSubdir(info.SavePath)
		for _, f := range info.Files {
			fp := normalizeRelPath(f.Path)
			if subdir != "" {
				fp = normalizeRelPath(subdir + "/" + fp)
			}
			if fp == target {
				return info, nil
			}
		}
	}
	return nil, nil
}

func (c *Client) saveSubdir(savePath string) string {
	sp := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(savePath), "\\", "/"), "/")
	if sp == "" || sp == c.downloadsRoot {
		return ""
	}
	if strings.HasPrefix(sp, c.downloadsRoot+"/") {
		return strings.TrimPrefix(sp, c.downloadsRoot+"/")
	}
	return ""
}

func (c *Client) listTorrents(ctx context.Context) ([]torrentSummary, error) {
	var resp torrentsListResp
	if err := c.doJSON(ctx, http.MethodGet, "/api/torrents", &resp); err != nil {
		return nil, fmt.Errorf("list torrents: %w", err)
	}
	return resp.Torrents, nil
}

func (c *Client) getTorrentFiles(ctx context.Context, id string) (*torrentFilesResp, error) {
	var resp torrentFilesResp
	err := c.doJSON(ctx, http.MethodGet, "/api/torrents/"+url.PathEscape(id)+"/files", &resp)
	if err != nil {
		if strings.Contains(err.Error(), "HTTP 404") {
			return nil, nil
		}
		return nil, fmt.Errorf("get torrent files (%s): %w", id, err)
	}
	return &resp, nil
}

func (c *Client) pauseTorrent(ctx context.Context, id string) error {
	if err := c.doJSON(ctx, http.MethodPost, "/api/torrents/"+url.PathEscape(id)+"/pause", nil); err != nil {
		return fmt.Errorf("pause torrent (%s): %w", id, err)
	}
	return nil
}

func (c *Client) deleteTorrent(ctx context.Context, id string, deleteFiles bool) error {
	q := "false"
	if deleteFiles {
		q = "true"
	}
	if err := c.doJSON(ctx, http.MethodDelete, "/api/torrents/"+url.PathEscape(id)+"?delete_files="+q, nil); err != nil {
		return fmt.Errorf("delete torrent (%s): %w", id, err)
	}
	return nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return fmt.Errorf("HTTP %d: %s", res.StatusCode, msg)
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return err
		}
	}
	return nil
}

func normalizeRelPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = path.Clean("/" + p)
	return strings.TrimPrefix(p, "/")
}

func firstSegment(rel string) string {
	if i := strings.IndexByte(rel, '/'); i > 0 {
		return rel[:i]
	}
	return rel
}
