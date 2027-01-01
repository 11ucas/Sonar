package semantic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
)

func TestChunkTextOverlapAndUnicode(t *testing.T) {
	got := ChunkText("abcdefghij", 4, 2)
	want := []string{"abcd", "cdef", "efgh", "ghij"}
	if len(got) != len(want) {
		t.Fatalf("chunks = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chunk %d = %q, want %q (all=%q)", i, got[i], want[i], got)
		}
	}
	cjk := ChunkText("一二三四五六", 4, 1)
	if len(cjk) < 2 || cjk[0] != "一二三四" || cjk[1] != "四五六" {
		t.Fatalf("cjk chunks = %q", cjk)
	}
	if got := ChunkText("  \n\t ", 10, 2); got != nil {
		t.Fatalf("whitespace chunks = %q", got)
	}
	if got := ChunkText("short", 100, 499); len(got) != 1 || got[0] != "short" {
		t.Fatalf("single chunk = %q", got)
	}
	if HashText("a") == HashText("b") || HashText("a") != HashText("a") {
		t.Fatal("HashText unstable")
	}
}

func TestCosineSimilarity(t *testing.T) {
	if got := CosineSimilarity([]float32{1, 0}, []float32{1, 0}); got < 0.999 {
		t.Fatalf("same = %v", got)
	}
	if got := CosineSimilarity([]float32{1, 0}, []float32{0, 1}); got != 0 {
		t.Fatalf("orthogonal = %v", got)
	}
	if got := CosineSimilarity([]float32{1, 0}, []float32{-1, 0}); got > -0.999 {
		t.Fatalf("opposite = %v", got)
	}
	if got := CosineSimilarity([]float32{1, 0}, []float32{1, 0, 0}); got != 0 {
		t.Fatalf("mismatch dim = %v", got)
	}
	if got := CosineSimilarity([]float32{0, 0}, []float32{1, 0}); got != 0 {
		t.Fatalf("zero vector = %v", got)
	}
}

func TestNewEmbedderDisabledDoesNotCreateClient(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(500)
	}))
	defer srv.Close()
	cfg := config.DefaultSemanticConfig()
	cfg.Enabled = false
	cfg.Endpoint = srv.URL
	emb, err := NewEmbedder(cfg)
	if !errors.Is(err, ErrDisabled) || emb != nil {
		t.Fatalf("disabled embedder = %v err=%v", emb, err)
	}
	if hits.Load() != 0 {
		t.Fatal("disabled embedder contacted the network")
	}
}

func TestOllamaEmbedModernAndLegacyFallback(t *testing.T) {
	var modernCalls, legacyCalls atomic.Int32
	var received []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
		}
		switch r.URL.Path {
		case "/api/embed":
			modernCalls.Add(1)
			var req struct {
				Model string   `json:"model"`
				Input []string `json:"input"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode: %v", err)
			}
			if req.Model != "test-model" || len(req.Input) != 2 {
				t.Errorf("modern request = %+v", req)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embeddings": [][]float32{{1, 0}, {0, 1}},
			})
		case "/api/embeddings":
			legacyCalls.Add(1)
			var req struct {
				Model  string `json:"model"`
				Prompt string `json:"prompt"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode legacy: %v", err)
			}
			received = append(received, req.Prompt)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"embedding": []float32{float32(len(received)), 1},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cfg := config.DefaultSemanticConfig()
	cfg.Enabled = true
	cfg.Provider = config.SemanticProviderOllama
	cfg.Endpoint = srv.URL + "/"
	cfg.Model = "test-model"
	emb, err := NewEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	vecs, err := emb.Embed(context.Background(), []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	if modernCalls.Load() != 1 || legacyCalls.Load() != 0 || len(vecs) != 2 || vecs[1][1] != 1 {
		t.Fatalf("modern: calls=%d/%d vecs=%v", modernCalls.Load(), legacyCalls.Load(), vecs)
	}

	legacy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/embed" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path != "/api/embeddings" {
			http.NotFound(w, r)
			return
		}
		legacyCalls.Add(1)
		var req struct {
			Prompt string `json:"prompt"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		received = append(received, req.Prompt)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"embedding": []float32{float32(len(received)), 1},
		})
	}))
	defer legacy.Close()
	cfg.Endpoint = legacy.URL
	legacyEmb, err := NewEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	legacyCalls.Store(0)
	received = nil
	vecs, err = legacyEmb.Embed(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if legacyCalls.Load() != 2 || len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][0] != 2 {
		t.Fatalf("legacy: calls=%d vecs=%v prompts=%v", legacyCalls.Load(), vecs, received)
	}
}

func TestOpenAICompatibleEmbedAuthPathOrderAndErrors(t *testing.T) {
	var gotPath, gotAuth string
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		if req.Model != "embed-model" || len(req.Input) != 2 {
			t.Errorf("request = %+v", req)
		}
		// Return items out of order to verify index sorting.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]any{
				{"index": 1, "embedding": []float32{0, 1}},
				{"index": 0, "embedding": []float32{1, 0}},
			},
		})
	}))
	defer srv.Close()

	cfg := config.DefaultSemanticConfig()
	cfg.Enabled = true
	cfg.Provider = config.SemanticProviderOpenAICompatible
	cfg.Endpoint = srv.URL + "/v1/"
	cfg.Model = "embed-model"
	cfg.APIKey = "sk-secret"
	emb, err := NewEmbedder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	vecs, err := emb.Embed(context.Background(), []string{"first", "second"})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/embeddings" || gotAuth != "Bearer sk-secret" || calls.Load() != 1 {
		t.Fatalf("path=%q auth=%q calls=%d", gotPath, gotAuth, calls.Load())
	}
	if len(vecs) != 2 || vecs[0][0] != 1 || vecs[1][1] != 1 {
		t.Fatalf("vectors not sorted by index: %v", vecs)
	}

	cfg.Endpoint = srv.URL + "/v1"
	again, _ := NewEmbedder(cfg)
	if _, err := again.Embed(context.Background(), []string{"x", "y"}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/embeddings" {
		t.Fatalf("duplicate v1 path: %q", gotPath)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer bad.Close()
	cfg.Endpoint = bad.URL
	failing, _ := NewEmbedder(cfg)
	if _, err := failing.Embed(context.Background(), []string{"x"}); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Fatalf("expected HTTP error, got %v", err)
	}

	short := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer short.Close()
	cfg.Endpoint = short.URL
	cfg.TimeoutMs = 25
	slow, _ := NewEmbedder(cfg)
	start := time.Now()
	if _, err := slow.Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("expected timeout error")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}

	var malformed atomic.Int32
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		malformed.Add(1)
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer empty.Close()
	cfg.Endpoint = empty.URL
	cfg.TimeoutMs = 1000
	badData, _ := NewEmbedder(cfg)
	if _, err := badData.Embed(context.Background(), []string{"x"}); err == nil {
		t.Fatal("expected count validation error")
	}
}
