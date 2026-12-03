package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/store"
)

// ClassifyRequest bundles metadata and an optional text excerpt for the LLM.
type ClassifyRequest struct {
	Filename   string
	RelPath    string
	Ext        string
	Excerpt    string
	Categories []store.Category
}

// ClassifyResponse is the structured JSON returned by the OpenAI-compatible LLM.
type ClassifyResponse struct {
	CategoryID string   `json:"category_id"`
	Tags       []string `json:"tags"`
	Summary    string   `json:"summary"`
	Confidence float64  `json:"confidence"`
}

// Client speaks the standard OpenAI-compatible /chat/completions protocol
// (supporting Ollama, llama.cpp, LM Studio, OpenAI, Gemini, DeepSeek).
type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 25 * time.Second},
	}
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	ResponseFormat *respFormat   `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type respFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// Classify calls the configured OpenAI-compatible endpoint to classify a single file.
func (c *Client) Classify(ctx context.Context, cfg config.AIConfig, req ClassifyRequest) (ClassifyResponse, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		return ClassifyResponse{}, errors.New("empty AI base_url")
	}
	endpoint := base + "/chat/completions"

	catLines := make([]string, 0, len(req.Categories))
	validCats := make(map[string]bool, len(req.Categories))
	for _, cat := range req.Categories {
		catLines = append(catLines, fmt.Sprintf("- %s (%s)", cat.ID, cat.Name))
		validCats[cat.ID] = true
	}

	excerpt := strings.TrimSpace(req.Excerpt)
	if len(excerpt) > 3000 {
		excerpt = excerpt[:3000]
	}

	sysPrompt := "You are a precise file classification engine for Sonar file manager. " +
		"Respond ONLY with a single JSON object matching: " +
		`{"category_id":"<one of allowed IDs>","tags":["tag1","tag2"],"summary":"<one short sentence <= 100 chars>","confidence":0.9}` +
		". Provide 1 to 3 lowercase single-word tags without #."

	userPrompt := fmt.Sprintf("Allowed categories:\n%s\n\nFile:\n- Name: %s\n- Path: %s\n- Extension: %s\n",
		strings.Join(catLines, "\n"), req.Filename, req.RelPath, req.Ext)
	if excerpt != "" {
		userPrompt += fmt.Sprintf("\nContent Excerpt:\n%s\n", excerpt)
	}

	payload := chatRequest{
		Model: cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: sysPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature:    0.1,
		ResponseFormat: &respFormat{Type: "json_object"},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ClassifyResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ClassifyResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if key := cfg.EffectiveAPIKey(); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return ClassifyResponse{}, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return ClassifyResponse{}, err
	}
	if resp.StatusCode >= 400 {
		return ClassifyResponse{}, fmt.Errorf("AI HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed chatResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return ClassifyResponse{}, err
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return ClassifyResponse{}, errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return ClassifyResponse{}, errors.New("empty choices from AI endpoint")
	}

	content := extractJSONObject(parsed.Choices[0].Message.Content)
	var out ClassifyResponse
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return ClassifyResponse{}, fmt.Errorf("invalid AI JSON %q: %w", content, err)
	}

	// Sanitize fields against store constraints.
	if out.CategoryID != "" && !validCats[out.CategoryID] {
		out.CategoryID = "work_docs"
	}
	cleanTags := make([]string, 0, min(3, len(out.Tags)))
	for _, t := range out.Tags {
		t = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(t), "#"))
		if t != "" {
			cleanTags = append(cleanTags, t)
			if len(cleanTags) == 3 {
				break
			}
		}
	}
	out.Tags = cleanTags
	if len(out.Summary) > 140 {
		out.Summary = out.Summary[:140]
	}
	if out.Confidence <= 0 || out.Confidence > 1 {
		out.Confidence = 0.85
	}
	return out, nil
}

func extractJSONObject(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
