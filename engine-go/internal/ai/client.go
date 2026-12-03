package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vaultclean/engine/internal/types"
)

// Client calls Gemini, Grok (xAI), or NVIDIA NIM REST APIs.
type Client struct {
	http *http.Client
}

func NewClient() *Client {
	return &Client{
		http: &http.Client{Timeout: 25 * time.Second},
	}
}

// SongHintInput is sent to the LLM when embedded tags lack release year or version.
type SongHintInput struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Title    string `json:"title,omitempty"`
	Artist   string `json:"artist,omitempty"`
	Album    string `json:"album,omitempty"`
}

// SongHintOutput is the structured inference returned by the LLM.
type SongHintOutput struct {
	ID          string `json:"id"`
	ReleaseYear int    `json:"release_year"`
	Version     string `json:"version"` // Original | Remaster | Remix | Live | Acoustic
	Artist      string `json:"artist,omitempty"`
}

// DocHintInput is sent to the LLM for document topic categorization.
type DocHintInput struct {
	ID        string `json:"id"`
	Filename  string `json:"filename"`
	Extension string `json:"extension"`
}

type DocHintOutput struct {
	ID    string `json:"id"`
	Topic string `json:"topic"` // Invoices | Resumes | Contracts | Study | Finance | Personal | Reports | General
}

// TestConnection verifies an API key by sending a tiny prompt.
func (c *Client) TestConnection(ctx context.Context, provider types.AIProvider, apiKey, model, baseURL string) (string, error) {
	if strings.TrimSpace(apiKey) == "" {
		return "", fmt.Errorf("API key is empty")
	}
	reply, err := c.complete(ctx, provider, apiKey, model, baseURL, `Reply with exactly the JSON: {"ok":true}`)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply), nil
}

// ClassifySongs enriches songs that lack release year metadata.
func (c *Client) ClassifySongs(ctx context.Context, provider types.AIProvider, apiKey, model, baseURL string, items []SongHintInput) (map[string]SongHintOutput, error) {
	out := make(map[string]SongHintOutput)
	if len(items) == 0 || strings.TrimSpace(apiKey) == "" {
		return out, nil
	}

	const batchSize = 20
	for i := 0; i < len(items); i += batchSize {
		end := i + batchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[i:end]
		payload, _ := json.Marshal(batch)
		prompt := fmt.Sprintf(`You are a music archivist. For each song item in this JSON array, estimate its original release_year (4-digit integer, 0 if completely unknown), version (one of: "Original", "Remaster", "Remix", "Live", "Acoustic"), and artist name if inferable.
Return ONLY a valid JSON array of objects with fields: id, release_year, version, artist. No markdown fences.
Input: %s`, string(payload))

		raw, err := c.complete(ctx, provider, apiKey, model, baseURL, prompt)
		if err != nil {
			return out, err
		}
		cleaned := extractJSONArray(raw)
		var parsed []SongHintOutput
		if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
			continue
		}
		for _, p := range parsed {
			if p.ID != "" {
				out[p.ID] = p
			}
		}
	}
	return out, nil
}

// ClassifyDocuments infers high-level folders for documents.
func (c *Client) ClassifyDocuments(ctx context.Context, provider types.AIProvider, apiKey, model, baseURL string, items []DocHintInput) (map[string]string, error) {
	out := make(map[string]string)
	if len(items) == 0 || strings.TrimSpace(apiKey) == "" {
		return out, nil
	}
	const batchSize = 25
	for i := 0; i < len(items); i += batchSize {
		end := i + batchSize
		if end > len(items) {
			end = len(items)
		}
		batch := items[i:end]
		payload, _ := json.Marshal(batch)
		prompt := fmt.Sprintf(`Categorize each file by filename and extension into one short folder name from: Invoices, Resumes, Contracts, Study, Finance, Reports, Personal, General.
Return ONLY a JSON array of {"id": "...", "topic": "..."} with no markdown fences.
Input: %s`, string(payload))

		raw, err := c.complete(ctx, provider, apiKey, model, baseURL, prompt)
		if err != nil {
			return out, err
		}
		cleaned := extractJSONArray(raw)
		var parsed []DocHintOutput
		if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
			continue
		}
		for _, p := range parsed {
			if p.ID != "" && p.Topic != "" {
				out[p.ID] = p.Topic
			}
		}
	}
	return out, nil
}

func (c *Client) complete(ctx context.Context, provider types.AIProvider, apiKey, model, baseURL, prompt string) (string, error) {
	switch provider {
	case types.ProviderGemini:
		return c.callGemini(ctx, apiKey, model, baseURL, prompt)
	case types.ProviderGrok, types.ProviderNvidiaNIM:
		return c.callOpenAICompat(ctx, provider, apiKey, model, baseURL, prompt)
	default:
		return "", fmt.Errorf("unsupported AI provider: %s", provider)
	}
}

func (c *Client) callGemini(ctx context.Context, apiKey, model, baseURL, prompt string) (string, error) {
	if baseURL == "" {
		baseURL = "https://generativelanguage.googleapis.com"
	}
	if model == "" {
		model = "gemini-2.5-flash"
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent?key=%s", strings.TrimRight(baseURL, "/"), model, apiKey)

	body := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]string{{"text": prompt}},
			},
		},
		"generationConfig": map[string]any{
			"temperature": 0.1,
		},
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("gemini HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty gemini response")
	}
	return parsed.Candidates[0].Content.Parts[0].Text, nil
}

func (c *Client) callOpenAICompat(ctx context.Context, provider types.AIProvider, apiKey, model, baseURL, prompt string) (string, error) {
	if baseURL == "" {
		if provider == types.ProviderGrok {
			baseURL = "https://api.x.ai/v1"
		} else {
			baseURL = "https://integrate.api.nvidia.com/v1"
		}
	}
	if model == "" {
		if provider == types.ProviderGrok {
			model = "grok-3-mini"
		} else {
			model = "meta/llama-3.3-70b-instruct"
		}
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/chat/completions"

	body := map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0.1,
		"max_tokens":  1024,
	}
	rawBody, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("%s HTTP %d: %s", provider, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("empty %s response", provider)
	}
	return parsed.Choices[0].Message.Content, nil
}

func extractJSONArray(s string) string {
	start := strings.IndexByte(s, '[')
	end := strings.LastIndexByte(s, ']')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return strings.TrimSpace(s)
}
