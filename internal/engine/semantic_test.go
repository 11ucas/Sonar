package engine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/search"
)

func fakeOllamaEmbedServer(t *testing.T, fail *atomic.Bool, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		if r.URL.Path != "/api/embed" {
			http.NotFound(w, r)
			return
		}
		if fail != nil && fail.Load() {
			http.Error(w, "provider down", http.StatusServiceUnavailable)
			return
		}
		var req struct {
			Input json.RawMessage `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode embed request: %v", err)
			return
		}
		var texts []string
		if err := json.Unmarshal(req.Input, &texts); err != nil {
			var single string
			if err2 := json.Unmarshal(req.Input, &single); err2 != nil {
				t.Errorf("decode input: %v / %v", err, err2)
				return
			}
			texts = []string{single}
		}
		vecs := make([][]float32, len(texts))
		for i, text := range texts {
			if strings.Contains(strings.ToLower(text), "budget") {
				vecs[i] = []float32{1, 0}
			} else {
				vecs[i] = []float32{0, 1}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": vecs})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func semanticTestConfig(root, endpoint string) *config.Config {
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.Semantic.Enabled = true
	cfg.Semantic.Provider = config.SemanticProviderOllama
	cfg.Semantic.Endpoint = endpoint
	cfg.Semantic.Model = "test-embed"
	cfg.Semantic.ChunkSize = 200
	cfg.Semantic.ChunkOverlap = 20
	cfg.Semantic.ThrottleMs = 0
	return cfg
}

func waitEngineSemantic(t *testing.T, eng *Engine, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("semantic condition not met; status=%+v", eng.SemanticStatus())
}

func TestEngineSemanticBackgroundIndexingSearchAndConfigToggle(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	report := filepath.Join(root, "report.md")
	if err := os.WriteFile(report, []byte("budget plan for next quarter"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "garden.txt"), []byte("tomato garden notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	srv := fakeOllamaEmbedServer(t, nil, &hits)
	cfg := semanticTestConfig(root, srv.URL)
	eng, err := New(cfg, Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
		DisableSync:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Search.DisableNativeSystemSearch()

	waitEngineSemantic(t, eng, func() bool {
		st := eng.SemanticStatus()
		return st.IndexedFiles == 2 && !st.Running && st.Available
	})
	if hits.Load() == 0 {
		t.Fatal("enabled semantic indexing never called embedding endpoint")
	}

	res := eng.Search.Query(ctx, search.Request{Query: "?budget forecast"}, nil)
	if res.Status != search.Complete || len(res.Hits) == 0 {
		t.Fatalf("semantic global search = %+v", res)
	}
	if res.Hits[0].Path != report || !strings.Contains(res.Hits[0].Snippet, "budget") {
		t.Fatalf("semantic hit = %+v", res.Hits)
	}

	// Disabling through SetSemanticConfig stops the manager and restores the
	// legacy path-only content behavior (Unavailable without OS keyword search).
	baseSemantic := cfg.Semantic
	disabled := baseSemantic
	disabled.Enabled = false
	eng.SetSemanticConfig(disabled)
	if eng.Config.Semantic.Enabled {
		t.Fatal("SetSemanticConfig did not update engine config")
	}
	if st := eng.SemanticStatus(); st.Enabled || st.Running {
		t.Fatalf("disabled status = %+v", st)
	}
	if res := eng.Search.Query(ctx, search.Request{Query: "?budget forecast"}, nil); res.Status != search.Unavailable || len(res.Hits) != 0 {
		t.Fatalf("disabled fallback = %+v", res)
	}

	// Re-enabling with a failing provider records status without breaking search.
	var fail atomic.Bool
	fail.Store(true)
	bad := fakeOllamaEmbedServer(t, &fail, nil)
	if err := os.WriteFile(filepath.Join(root, "extra.txt"), []byte("new budget item"), 0o600); err != nil {
		t.Fatal(err)
	}
	enabled := baseSemantic
	enabled.Enabled = true
	enabled.Endpoint = bad.URL
	eng.SetSemanticConfig(enabled)
	waitEngineSemantic(t, eng, func() bool {
		st := eng.SemanticStatus()
		return st.LastError != "" && !st.Running && !st.Available
	})
	if res := eng.Search.Query(ctx, search.Request{Query: "?budget forecast"}, nil); res.Status != search.Unavailable || len(res.Hits) != 0 {
		t.Fatalf("failing provider fallback = %+v", res)
	}
}

func TestEngineSemanticDisabledPerformsNoNetwork(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("budget plan"), 0o600); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	srv := fakeOllamaEmbedServer(t, nil, &hits)
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	cfg.Semantic.Endpoint = srv.URL // disabled, but pointed at a live server
	eng, err := New(cfg, Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
		DisableSync:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Search.DisableNativeSystemSearch()
	time.Sleep(30 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("disabled semantic search contacted endpoint %d times", hits.Load())
	}
	st := eng.SemanticStatus()
	if st.Enabled || st.IndexedFiles != 0 || st.IndexedChunks != 0 {
		t.Fatalf("disabled status = %+v", st)
	}
	if res := eng.Search.Query(ctx, search.Request{Query: "?budget"}, nil); res.Status != search.Unavailable || len(res.Hits) != 0 {
		t.Fatalf("disabled content query changed behavior: %+v", res)
	}
	if hits.Load() != 0 {
		t.Fatalf("disabled content query contacted endpoint %d times", hits.Load())
	}
}
