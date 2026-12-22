package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// FreeTranslator translates subtitle lines into natural Russian:
// 1) Uses OpenRouter LLM (e.g. google/gemma-4-26b-a4b-it:free) when an API key is configured
//    for context-aware, idiomatic Russian dialogue translation.
// 2) Automatically falls back to Google's free gtx endpoint on rate limits (50/day free tier)
//    or any error/safety refusal so subtitles never stall.
type FreeTranslator struct {
	client          *http.Client
	openRouterKey   string
	openRouterModel string
}

func NewFreeTranslator(openRouterKey, openRouterModel string) *FreeTranslator {
	model := strings.TrimSpace(openRouterModel)
	if model == "" {
		model = "google/gemma-4-26b-a4b-it:free"
	}
	return &FreeTranslator{
		client:          &http.Client{Timeout: 20 * time.Second},
		openRouterKey:   strings.TrimSpace(openRouterKey),
		openRouterModel: model,
	}
}

func (tr *FreeTranslator) TranslateBatchToRU(ctx context.Context, lines []string) []string {
	out := make([]string, len(lines))
	copy(out, lines)

	var idxBatch []int
	var textBatch []string
	curLen := 0

	flush := func() {
		if len(textBatch) == 0 {
			return
		}
		if tr.openRouterKey != "" {
			if translated, err := tr.translateViaOpenRouter(ctx, textBatch); err == nil && len(translated) == len(idxBatch) {
				for i, origIdx := range idxBatch {
					if s := strings.TrimSpace(translated[i]); s != "" {
						out[origIdx] = s
					}
				}
				idxBatch = idxBatch[:0]
				textBatch = textBatch[:0]
				curLen = 0
				return
			} else if err != nil {
				log.Printf("[translator] OpenRouter fallback to free gtx: %v", err)
			}
		}

		// Unlimited free fallback: Google Translate gtx
		joined := strings.Join(textBatch, "\n")
		translated, err := tr.translateGoogleSingle(ctx, joined)
		if err == nil {
			parts := strings.Split(translated, "\n")
			if len(parts) == len(idxBatch) {
				for i, origIdx := range idxBatch {
					if s := strings.TrimSpace(parts[i]); s != "" {
						out[origIdx] = s
					}
				}
			} else {
				for i, origIdx := range idxBatch {
					if one, err2 := tr.translateGoogleSingle(ctx, textBatch[i]); err2 == nil && strings.TrimSpace(one) != "" {
						out[origIdx] = strings.TrimSpace(one)
					}
				}
			}
		}
		idxBatch = idxBatch[:0]
		textBatch = textBatch[:0]
		curLen = 0
	}

	for i, raw := range lines {
		clean := strings.TrimSpace(strings.ReplaceAll(raw, "\n", " "))
		if clean == "" || isPredominantlyCyrillic(clean) {
			out[i] = clean
			continue
		}
		if curLen+len(clean) > 1400 || len(textBatch) >= 24 {
			flush()
		}
		idxBatch = append(idxBatch, i)
		textBatch = append(textBatch, clean)
		curLen += len(clean) + 1
	}
	flush()
	return out
}

func (tr *FreeTranslator) translateViaOpenRouter(ctx context.Context, lines []string) ([]string, error) {
	inputJSON, err := json.Marshal(lines)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"model":       tr.openRouterModel,
		"temperature": 0.2,
		"messages": []map[string]string{
			{
				"role":    "system",
				"content": "You are a concise subtitle translator. Translate each string in the input JSON array into natural spoken Russian. Keep the exact same array length and order. Return ONLY a raw JSON array of strings, no markdown fences, no commentary.",
			},
			{
				"role":    "user",
				"content": string(inputJSON),
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tr.openRouterKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "https://litemedia.local")
	req.Header.Set("X-Title", "LiteMedia")

	resp, err := tr.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("openrouter HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Choices) == 0 {
		return nil, fmt.Errorf("openrouter empty choices")
	}
	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	// Strip optional ```json ... ``` fences if model wraps output
	if idx := strings.IndexByte(content, '['); idx >= 0 {
		if end := strings.LastIndexByte(content, ']'); end > idx {
			content = content[idx : end+1]
		}
	}
	var result []string
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		return nil, fmt.Errorf("openrouter invalid JSON array: %w", err)
	}
	if len(result) != len(lines) {
		return nil, fmt.Errorf("openrouter length mismatch: got %d want %d", len(result), len(lines))
	}
	return result, nil
}

func (tr *FreeTranslator) translateGoogleSingle(ctx context.Context, text string) (string, error) {
	u := "https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=ru&dt=t&q=" + url.QueryEscape(text)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := tr.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translate HTTP %d", resp.StatusCode)
	}
	var payload []any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if len(payload) == 0 {
		return "", fmt.Errorf("empty translate response")
	}
	sentences, ok := payload[0].([]any)
	if !ok {
		return "", fmt.Errorf("unexpected translate structure")
	}
	var b strings.Builder
	for _, item := range sentences {
		pair, ok := item.([]any)
		if !ok || len(pair) == 0 {
			continue
		}
		if frag, ok := pair[0].(string); ok {
			b.WriteString(frag)
		}
	}
	return b.String(), nil
}

func isPredominantlyCyrillic(s string) bool {
	cyr, lat := 0, 0
	for _, r := range s {
		if unicode.In(r, unicode.Cyrillic) {
			cyr++
		} else if unicode.In(r, unicode.Latin) {
			lat++
		}
	}
	return cyr > 0 && cyr >= lat*2
}
