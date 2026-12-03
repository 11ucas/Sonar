package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func TestPrivacyFence(t *testing.T) {
	home, _ := os.UserHomeDir()
	cfg := config.Default().AI
	cfg.BaseURL = "https://api.openai.com/v1"
	cfg.Model = "gpt-4o-mini"
	cfg.PrivacyMode = "local_only"

	// 1. Cloud endpoint must be blocked in local_only mode
	ok, _, reason := AllowLLMCall(cfg, filepath.Join(home, "Documents", "notes.md"))
	if ok || reason == "" {
		t.Fatalf("expected cloud call blocked under local_only mode")
	}

	// 2. Hybrid mode allows normal doc, but blocks never_upload_paths
	cfg.PrivacyMode = "hybrid"
	ok, src, _ := AllowLLMCall(cfg, filepath.Join(home, "Documents", "notes.md"))
	if !ok || src != "cloud_llm" {
		t.Fatalf("expected normal doc allowed in hybrid mode, got ok=%v src=%q", ok, src)
	}
	ok, _, reason = AllowLLMCall(cfg, filepath.Join(home, "Finance", "tax_2026.pdf"))
	if ok || reason == "" {
		t.Fatalf("expected sensitive path ~/Finance blocked in hybrid mode")
	}

	// 3. Local loopback endpoint is always allowed as local_llm
	cfg.BaseURL = "http://127.0.0.1:11434/v1"
	cfg.PrivacyMode = "local_only"
	ok, src, _ = AllowLLMCall(cfg, filepath.Join(home, "Finance", "tax_2026.pdf"))
	if !ok || src != "local_llm" {
		t.Fatalf("expected local Ollama endpoint allowed even for sensitive path, got ok=%v src=%q", ok, src)
	}
}

func TestAIClassificationManualLockAndOrganizeUndo(t *testing.T) {
	// Mock OpenAI-compatible local LLM server
	var llmCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llmCalls++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"category_id":"finance","tags":["invoice","q4","cloud"],"summary":"Quarterly cloud hosting invoice for Q4","confidence":0.96}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	tmp := t.TempDir()
	docPath := filepath.Join(tmp, "scan_0042.txt")
	zipPath := filepath.Join(tmp, "backup.zip")
	imgPath := filepath.Join(tmp, "Screenshot_2026.png")

	_ = os.WriteFile(docPath, []byte("Cloud Hosting Invoice #42 - Total Due $199.00\n"), 0o644)
	_ = os.WriteFile(zipPath, []byte("PK\x05\x06"+string(make([]byte, 18))), 0o644)
	_ = os.WriteFile(imgPath, []byte("\x89PNG\r\n\x1a\n"), 0o644)

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	idx := index.New(st, []string{tmp}, nil, nil)
	idx.ScanAll(context.Background())

	aiCfg := config.Default().AI
	aiCfg.Enabled = true
	aiCfg.BaseURL = srv.URL // 127.0.0.1 loopback -> local_llm
	aiCfg.Model = "qwen2.5:7b"
	aiCfg.ContentRoots = []string{tmp}

	svc := NewService(st, aiCfg, nil)
	svc.ScanContentAndEnqueue(context.Background(), []string{tmp})
	processed := svc.ProcessBatch(context.Background(), 10)
	if processed != 3 {
		t.Fatalf("expected 3 processed jobs, got %d", processed)
	}
	// Only scan_0042.txt should hit the LLM; backup.zip & Screenshot_2026.png are zero-token rule hits!
	if llmCalls != 1 {
		t.Fatalf("expected exactly 1 LLM call (rule engine should filter zip/png), got %d", llmCalls)
	}

	meta, ok, err := st.GetFileAIMeta(context.Background(), "local", docPath)
	if err != nil || !ok || meta.CategoryID != "finance" || meta.Source != "local_llm" || meta.Summary == "" {
		t.Fatalf("unexpected AI meta for docPath: %+v ok=%v err=%v", meta, ok, err)
	}

	// Verify manual override sets is_locked=true and resists subsequent re-classification
	if err := st.SetManualCategory(context.Background(), "local", docPath, "work_docs"); err != nil {
		t.Fatal(err)
	}
	meta2, err := svc.ClassifyPath(context.Background(), provider.LocalHostID, docPath)
	if err != nil || meta2.CategoryID != "work_docs" || !meta2.IsLocked {
		t.Fatalf("expected locked manual category 'work_docs' to be preserved, got %+v err=%v", meta2, err)
	}

	// Build & Execute Organize Plan + Verify single-step Batch Undo!
	plan, err := svc.BuildOrganizePlan(context.Background(), provider.LocalHostID, tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Proposals) != 3 {
		t.Fatalf("expected 3 organize proposals, got %d", len(plan.Proposals))
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	fops := fileops.New(reg)

	moved, err := svc.ExecuteOrganizePlan(context.Background(), plan, fops)
	if err != nil || moved != 3 {
		t.Fatalf("expected 3 moved files, got %d err=%v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "Work Docs", "scan_0042.txt")); err != nil {
		t.Fatalf("expected scan_0042.txt moved into Work Docs/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "Archives", "backup.zip")); err != nil {
		t.Fatalf("expected backup.zip moved into Archives/: %v", err)
	}

	// Single Cmd+Z Undo must restore ALL 3 files and clean up the empty created category folders!
	if _, err := fops.Undo(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, orig := range []string{docPath, zipPath, imgPath} {
		if _, err := os.Stat(orig); err != nil {
			t.Fatalf("expected undo to restore %s: %v", orig, err)
		}
	}
	if _, err := os.Stat(filepath.Join(tmp, "Archives")); !os.IsNotExist(err) {
		t.Fatalf("expected empty created folder Archives to be removed on undo")
	}
	_ = time.Now()
}
