package semantic

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/store"
)

type fakeEmbedder struct {
	mu    sync.Mutex
	calls int
	texts [][]string
	fail  error
	block bool
	fn    func([]string) ([][]float32, error)
}

func (f *fakeEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	f.mu.Lock()
	f.calls++
	copied := append([]string(nil), texts...)
	f.texts = append(f.texts, copied)
	fail := f.fail
	block := f.block
	fn := f.fn
	f.mu.Unlock()
	if block {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
	if fail != nil {
		return nil, fail
	}
	if fn != nil {
		return fn(texts)
	}
	vecs := make([][]float32, len(texts))
	for i, text := range texts {
		if strings.Contains(strings.ToLower(text), "budget") || strings.Contains(text, "预算") {
			vecs[i] = []float32{1, 0}
		} else {
			vecs[i] = []float32{0, 1}
		}
	}
	return vecs, nil
}

func (f *fakeEmbedder) Model() string { return "fake-model" }

func (f *fakeEmbedder) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeEmbedder) SetFail(err error) {
	f.mu.Lock()
	f.fail = err
	f.mu.Unlock()
}

func managerConfig() config.SemanticConfig {
	cfg := config.DefaultSemanticConfig()
	cfg.Enabled = true
	cfg.Provider = config.SemanticProviderOllama
	cfg.Endpoint = "http://127.0.0.1:11434"
	cfg.Model = "fake-model"
	cfg.ChunkSize = 30
	cfg.ChunkOverlap = 5
	cfg.MaxFilesPerRun = 100
	cfg.MaxChunksPerRun = 100
	cfg.MaxBytesPerRun = 1 << 20
	cfg.ThrottleMs = 0
	return cfg
}

func newTestManager(t *testing.T, cfg config.SemanticConfig, roots []string, emb *fakeEmbedder) (*Manager, *store.Store) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	m := NewManager(st, cfg, Options{
		Roots:           roots,
		IgnoreNames:     []string{"ignored"},
		ExcludePrefixes: []string{filepath.Join(roots[0], "excluded")},
		MaxFileBytes:    1 << 20,
		EmbedderFactory: func(config.SemanticConfig) (Embedder, error) {
			return emb, nil
		},
	})
	t.Cleanup(func() { m.Close() })
	return m, st
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestManagerIndexesSearchesAndUpdatesIncrementally(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	budgetFile := filepath.Join(root, "notes", "budget.md")
	gardenFile := filepath.Join(root, "notes", "garden.md")
	budgetText := "quarterly budget forecast budget planning budget review for the next year"
	writeFile(t, budgetFile, budgetText)
	writeFile(t, gardenFile, "garden tomatoes need summer sunlight")
	writeFile(t, filepath.Join(root, "notes", "binary.txt"), "abc\x00def")
	writeFile(t, filepath.Join(root, ".ssh", "id_rsa"), "budget secret key")
	writeFile(t, filepath.Join(root, "ignored", "secret.txt"), "budget ignored dir")
	writeFile(t, filepath.Join(root, "excluded", "secret.txt"), "budget excluded dir")
	writeFile(t, filepath.Join(root, "notes", "image.png"), "not text")

	emb := &fakeEmbedder{}
	m, st := newTestManager(t, managerConfig(), []string{root}, emb)
	if err := m.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if emb.Calls() != 2 {
		t.Fatalf("embed calls = %d, want 2", emb.Calls())
	}
	status := m.Status()
	if !status.Enabled || !status.Available || status.IndexedFiles != 2 || status.IndexedChunks < 2 || status.LastError != "" || status.LastRun.IsZero() {
		t.Fatalf("status = %+v", status)
	}
	state, ok, err := st.GetSemanticFileState(ctx, "local", budgetFile)
	if err != nil || !ok {
		t.Fatalf("budget state ok=%v err=%v", ok, err)
	}
	if state.ChunkCount < 2 || state.Model != "fake-model" || state.Dim != 2 || state.ContentHash == "" || state.Size != int64(len(budgetText)) {
		t.Fatalf("state = %+v", state)
	}
	for _, p := range []string{
		filepath.Join(root, ".ssh", "id_rsa"),
		filepath.Join(root, "ignored", "secret.txt"),
		filepath.Join(root, "excluded", "secret.txt"),
		filepath.Join(root, "notes", "image.png"),
		filepath.Join(root, "notes", "binary.txt"),
	} {
		if _, ok, _ := st.GetSemanticFileState(ctx, "local", p); ok {
			t.Fatalf("unexpected semantic state for %s", p)
		}
	}

	matches, err := m.Search(ctx, "budget forecast", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) < 1 || matches[0].Path != budgetFile || matches[0].Score < 0.99 || !strings.Contains(matches[0].Snippet, "budget") {
		t.Fatalf("matches = %+v", matches)
	}
	if len([]rune(matches[0].Snippet)) > snippetMaxRunes+1 {
		t.Fatalf("snippet too long: %d", len([]rune(matches[0].Snippet)))
	}

	// Unchanged files are skipped without embedding requests.
	calls := emb.Calls()
	if err := m.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if emb.Calls() != calls {
		t.Fatalf("incremental run re-embedded unchanged files: calls %d -> %d", calls, emb.Calls())
	}

	// Rewriting one file re-embeds only that file and replaces its chunks.
	writeFile(t, gardenFile, "garden budget herbs and tomatoes")
	newTime := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(gardenFile, newTime, newTime); err != nil {
		t.Fatal(err)
	}
	if err := m.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if emb.Calls() != calls+1 {
		t.Fatalf("changed file calls = %d, want %d", emb.Calls(), calls+1)
	}
	matches, err = m.Search(ctx, "garden budget", 5)
	if err != nil {
		t.Fatal(err)
	}
	foundGarden := false
	for _, match := range matches {
		if match.Path == gardenFile {
			foundGarden = true
		}
	}
	if !foundGarden {
		t.Fatalf("updated garden not searchable: %+v", matches)
	}

	// Deleting a file clears its semantic rows on the next full scan.
	if err := os.Remove(budgetFile); err != nil {
		t.Fatal(err)
	}
	if err := m.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.GetSemanticFileState(ctx, "local", budgetFile); err != nil || ok {
		t.Fatalf("deleted file kept state: ok=%v err=%v", ok, err)
	}
	if m.Status().IndexedFiles != 1 {
		t.Fatalf("status after delete = %+v", m.Status())
	}
	matches, err = m.Search(ctx, "budget", 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range matches {
		if match.Path == budgetFile {
			t.Fatalf("deleted file still recalled: %+v", matches)
		}
	}
}

func TestManagerBudgetsAndCancellation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeFile(t, filepath.Join(root, name), strings.Repeat(name[:1], 10))
	}

	cfg := managerConfig()
	cfg.MaxFilesPerRun = 1
	emb := &fakeEmbedder{}
	m, st := newTestManager(t, cfg, []string{root}, emb)
	for i := 0; i < 3; i++ {
		if err := m.IndexNow(ctx); err != nil {
			t.Fatal(err)
		}
		if i < 2 && !m.Status().BudgetExhausted {
			t.Fatalf("run %d: expected budget exhausted status to be recorded", i)
		}
	}
	if files, chunks, err := st.SemanticIndexCounts(ctx); err != nil || files != 3 || chunks != 3 {
		t.Fatalf("max files budget counts = %d/%d err=%v", files, chunks, err)
	}

	// Chunk budget also progresses one file per run.
	root2 := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeFile(t, filepath.Join(root2, name), strings.Repeat(name[:1], 10))
	}
	cfg2 := managerConfig()
	cfg2.MaxChunksPerRun = 1
	emb2 := &fakeEmbedder{}
	m2, st2 := newTestManager(t, cfg2, []string{root2}, emb2)
	for i := 0; i < 3; i++ {
		if err := m2.IndexNow(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if files, chunks, err := st2.SemanticIndexCounts(ctx); err != nil || files != 3 || chunks != 3 {
		t.Fatalf("max chunks budget counts = %d/%d err=%v", files, chunks, err)
	}

	// Byte budget stops mid-scan and resumes on the next run.
	root3 := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
		writeFile(t, filepath.Join(root3, name), "1234567890")
	}
	cfg3 := managerConfig()
	cfg3.MaxBytesPerRun = 12
	emb3 := &fakeEmbedder{}
	m3, st3 := newTestManager(t, cfg3, []string{root3}, emb3)
	if err := m3.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if files, _, _ := st3.SemanticIndexCounts(ctx); files != 1 {
		t.Fatalf("first byte-budget run indexed %d files, want 1", files)
	}
	for i := 0; i < 2; i++ {
		if err := m3.IndexNow(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if files, chunks, err := st3.SemanticIndexCounts(ctx); err != nil || files != 3 || chunks != 3 {
		t.Fatalf("byte budget resume counts = %d/%d err=%v", files, chunks, err)
	}

	// Cancelling during a request aborts cleanly.
	root4 := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		writeFile(t, filepath.Join(root4, name), "cancel me")
	}
	blocking := &fakeEmbedder{block: true}
	m4, _ := newTestManager(t, managerConfig(), []string{root4}, blocking)
	cctx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- m4.IndexNow(cctx) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("IndexNow did not honor cancellation")
	}
}

func TestManagerThrottleStatusFailureClearAndConfigure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), "first file")
	writeFile(t, filepath.Join(root, "b.txt"), "second file")

	cfg := managerConfig()
	cfg.ThrottleMs = 40
	emb := &fakeEmbedder{}
	m, st := newTestManager(t, cfg, []string{root}, emb)
	start := time.Now()
	if err := m.IndexNow(ctx); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 35*time.Millisecond {
		t.Fatalf("throttle not applied between requests: %v", elapsed)
	}

	// Provider failure is reported without panic; subsequent search fails and
	// recovers when the provider recovers.
	emb.SetFail(errors.New("provider down"))
	writeFile(t, filepath.Join(root, "c.txt"), "third file")
	if err := m.IndexNow(ctx); err == nil || !strings.Contains(err.Error(), "provider down") {
		t.Fatalf("expected provider failure, got %v", err)
	}
	status := m.Status()
	if status.Available || !strings.Contains(status.LastError, "provider down") || status.LastRun.IsZero() {
		t.Fatalf("failure status = %+v", status)
	}
	if _, err := m.Search(ctx, "first", 5); err == nil {
		t.Fatal("expected search error while provider is down")
	}
	emb.SetFail(nil)
	matches, err := m.Search(ctx, "first", 5)
	if err != nil || len(matches) == 0 {
		t.Fatalf("recovered search = %+v err=%v", matches, err)
	}
	if !m.Status().Available {
		t.Fatalf("status not marked available after recovery: %+v", m.Status())
	}

	if err := m.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if files, chunks, err := st.SemanticIndexCounts(ctx); err != nil || files != 0 || chunks != 0 {
		t.Fatalf("clear counts = %d/%d err=%v", files, chunks, err)
	}
	if st := m.Status(); st.Available || !st.LastRun.IsZero() {
		t.Fatalf("clear status = %+v", st)
	}

	// Configure disable/enable restarts the background worker safely.
	m.Configure(cfg)
	waitFor(t, func() bool { return m.Status().IndexedFiles == 3 && !m.Status().Running })
	disabled := cfg
	disabled.Enabled = false
	m.Configure(disabled)
	if st := m.Status(); st.Enabled || st.Running {
		t.Fatalf("disabled status = %+v", st)
	}
	if _, err := m.Search(ctx, "first", 5); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled search error = %v", err)
	}
	m.Configure(cfg)
	waitFor(t, func() bool { return m.Status().Enabled && m.Status().IndexedFiles == 3 })
	m.Close()
	m.Close()
	m.Start() // no-op after close
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met before deadline")
}
