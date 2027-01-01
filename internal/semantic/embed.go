package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
)

// ErrDisabled is returned when semantic search is not enabled.
var ErrDisabled = errors.New("semantic search is disabled")

// Embedder converts text inputs into embedding vectors. Implementations must
// honor ctx and never perform network I/O while semantic search is disabled.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Model() string
}

type httpEmbedder struct {
	provider string
	endpoint string
	model    string
	apiKey   string
	timeout  time.Duration
	client   *http.Client
}

func (e *httpEmbedder) Model() string { return e.model }

// NewEmbedder constructs an HTTP embedding client from a normalized semantic
// configuration. Disabled configs return ErrDisabled without creating a client.
func NewEmbedder(cfg config.SemanticConfig) (Embedder, error) {
	cfg = config.NormalizeSemanticConfig(cfg)
	if !cfg.Enabled {
		return nil, ErrDisabled
	}
	timeout := cfg.EffectiveTimeout()
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &httpEmbedder{
		provider: cfg.Provider,
		endpoint: strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/"),
		model:    cfg.Model,
		apiKey:   cfg.APIKey,
		timeout:  timeout,
		client:   &http.Client{Timeout: timeout},
	}, nil
}

func (e *httpEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok && e.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.timeout)
		defer cancel()
	}
	switch e.provider {
	case config.SemanticProviderOpenAICompatible:
		return e.embedOpenAI(ctx, texts)
	default:
		return e.embedOllama(ctx, texts)
	}
}

func (e *httpEmbedder) postJSON(ctx context.Context, path string, payload any, auth bool) ([]byte, int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if auth && strings.TrimSpace(e.apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(e.apiKey))
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	// Embeddings are large but bounded; cap response reads to avoid OOM on
	// misconfigured endpoints.
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if readErr != nil {
		return nil, resp.StatusCode, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return data, resp.StatusCode, fmt.Errorf("embedding endpoint %s returned HTTP %d: %s", path, resp.StatusCode, msg)
	}
	return data, resp.StatusCode, nil
}

func validateVectors(vectors [][]float32, expected int) error {
	if len(vectors) != expected {
		return fmt.Errorf("embedding endpoint returned %d vectors, want %d", len(vectors), expected)
	}
	dim := 0
	for i, vec := range vectors {
		if len(vec) == 0 {
			return fmt.Errorf("embedding endpoint returned empty vector %d", i)
		}
		if dim == 0 {
			dim = len(vec)
		} else if len(vec) != dim {
			return fmt.Errorf("embedding endpoint returned inconsistent dimensions %d and %d", dim, len(vec))
		}
	}
	return nil
}

func (e *httpEmbedder) embedOllama(ctx context.Context, texts []string) ([][]float32, error) {
	data, status, err := e.postJSON(ctx, "/api/embed", map[string]any{
		"model": e.model,
		"input": texts,
	}, false)
	if err != nil {
		// Older Ollama servers only expose /api/embeddings. Fall back only when
		// the modern endpoint is missing, not on timeouts/auth failures.
		if status != http.StatusNotFound && status != http.StatusMethodNotAllowed {
			return nil, err
		}
		return e.embedOllamaLegacy(ctx, texts)
	}
	var parsed struct {
		Embeddings [][]float32 `json:"embeddings"`
		Embedding  []float32   `json:"embedding"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("decode Ollama embedding response: %w", err)
	}
	vectors := parsed.Embeddings
	if len(vectors) == 0 && len(texts) == 1 && len(parsed.Embedding) > 0 {
		vectors = [][]float32{parsed.Embedding}
	}
	if err := validateVectors(vectors, len(texts)); err != nil {
		return nil, err
	}
	return vectors, nil
}

func (e *httpEmbedder) embedOllamaLegacy(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		data, _, err := e.postJSON(ctx, "/api/embeddings", map[string]any{
			"model":  e.model,
			"prompt": text,
		}, false)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			Embedding []float32 `json:"embedding"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("decode Ollama embeddings response: %w", err)
		}
		if len(parsed.Embedding) == 0 {
			return nil, errors.New("embedding endpoint returned empty embedding")
		}
		out = append(out, parsed.Embedding)
	}
	if err := validateVectors(out, len(texts)); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *httpEmbedder) embedOpenAI(ctx context.Context, texts []string) ([][]float32, error) {
	path := "/v1/embeddings"
	if strings.HasSuffix(e.endpoint, "/v1") {
		path = "/embeddings"
	}
	data, _, err := e.postJSON(ctx, path, map[string]any{
		"model": e.model,
		"input": texts,
	}, true)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("decode OpenAI-compatible embedding response: %w", err)
	}
	if len(parsed.Data) != len(texts) {
		return nil, fmt.Errorf("embedding endpoint returned %d items, want %d", len(parsed.Data), len(texts))
	}
	// Most servers include index; preserve response order when indices are
	// absent/duplicated.
	indexed := len(texts) > 1
	seen := make(map[int]bool, len(texts))
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(texts) || seen[item.Index] {
			indexed = false
			break
		}
		seen[item.Index] = true
	}
	items := append([]struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	}(nil), parsed.Data...)
	if indexed {
		sort.SliceStable(items, func(i, j int) bool { return items[i].Index < items[j].Index })
	}
	vectors := make([][]float32, len(items))
	for i, item := range items {
		vectors[i] = item.Embedding
	}
	if err := validateVectors(vectors, len(texts)); err != nil {
		return nil, err
	}
	return vectors, nil
}
