//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
)

// TestE2ETrashLifecyclePersistsRestoreMetadata verifies the end-to-end trash flow
// across an engine restart: delete -> persisted original-location metadata ->
// list -> put back (including conflicts and recreated parents) -> clear.
func TestE2ETrashLifecyclePersistsRestoreMetadata(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	workDir := filepath.Join(root, "work")
	trashDir := filepath.Join(root, ".Trash")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fileOrigin := filepath.Join(workDir, "文档 报告.txt")
	if err := os.WriteFile(fileOrigin, []byte("persist me"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirOrigin := filepath.Join(workDir, "folder")
	if err := os.MkdirAll(dirOrigin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirOrigin, "inside.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(root, "index.db")
	trashSeq := 0
	trashFn := func(p string) (string, error) {
		trashSeq++
		dst := filepath.Join(trashDir, filepath.Base(p))
		if _, err := os.Stat(dst); err == nil {
			dst = filepath.Join(trashDir, filepath.Base(p)+"."+time.Now().Format("150405.000000"))
		}
		return dst, os.Rename(p, dst)
	}
	newEngine := func() *engine.Engine {
		cfg := config.Default()
		cfg.Language = i18n.LangEN
		cfg.IndexRoots = []string{workDir}
		eng, err := engine.New(cfg, engine.Options{
			DBPath:             dbPath,
			IdentityDir:        filepath.Join(root, "identity"),
			UserPluginsDir:     filepath.Join(root, "plugins"),
			TrashFn:            trashFn,
			DisableWatcher:     true,
			DisableConnect:     true,
			DisableRemoteHosts: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		return eng
	}

	eng1 := newEngine()
	n, err := eng1.FileOps.BatchTrash(ctx, provider.LocalHostID, []string{fileOrigin, dirOrigin})
	if err != nil || n != 2 {
		t.Fatalf("BatchTrash n=%d err=%v", n, err)
	}
	if err := eng1.Close(); err != nil {
		t.Fatal(err)
	}

	// Restart the engine on the same DB: persisted metadata must still allow Put Back.
	eng2 := newEngine()
	defer eng2.Close()
	svc := trash.NewService(&trash.MacBackend{TrashDir: trashDir}, eng2.Store)
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 trash items after restart, got %+v", items)
	}
	for _, it := range items {
		if !it.Restorable || it.OriginalPath == "" || it.DeletedAt.IsZero() {
			t.Fatalf("expected persisted restore metadata, got %+v", it)
		}
	}

	// Recreate the original file with new content to force conflict-safe Put Back.
	if err := os.WriteFile(fileOrigin, []byte("new original"), 0o644); err != nil {
		t.Fatal(err)
	}
	var fileItem, dirItem trash.Item
	for _, it := range items {
		if it.Name == "文档 报告.txt" {
			fileItem = it
		} else if it.Name == "folder" {
			dirItem = it
		}
	}
	if err := os.RemoveAll(dirOrigin); err != nil { // missing original parent must be recreated
		t.Fatal(err)
	}
	results := svc.RestoreItems(ctx, []trash.Item{fileItem, dirItem})
	if len(results) != 2 {
		t.Fatalf("expected 2 restore results, got %+v", results)
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("restore failed for %q: %v", r.Item.Name, r.Err)
		}
	}
	if data, _ := os.ReadFile(fileOrigin); string(data) != "new original" {
		t.Fatalf("conflict original overwritten: %q", string(data))
	}
	restoredFile := filepath.Join(workDir, "文档 报告 (restored).txt")
	if data, err := os.ReadFile(restoredFile); err != nil || string(data) != "persist me" {
		t.Fatalf("conflict-safe restored file missing: %v %q", err, string(data))
	}
	if data, err := os.ReadFile(filepath.Join(dirOrigin, "inside.txt")); err != nil || string(data) != "inside" {
		t.Fatalf("directory with recreated parent not restored: %v %q", err, string(data))
	}
	if recs, _ := eng2.Store.ListTrashRecords(ctx); len(recs) != 0 {
		t.Fatalf("expected restore records cleared after Put Back, got %+v", recs)
	}

	// Unknown-origin item remains non-restorable with a typed error.
	external := filepath.Join(trashDir, "external.txt")
	if err := os.WriteFile(external, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, _ = svc.List(ctx)
	var ext trash.Item
	for _, it := range items {
		if it.Name == "external.txt" {
			ext = it
		}
	}
	if ext.Restorable {
		t.Fatalf("expected external item non-restorable: %+v", ext)
	}
	res := svc.RestoreItems(ctx, []trash.Item{ext})
	if len(res) != 1 || !errors.Is(res[0].Err, trash.ErrNoOriginalPath) {
		t.Fatalf("expected ErrNoOriginalPath, got %+v", res)
	}
	if _, err := svc.Empty(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(external); !os.IsNotExist(err) {
		t.Fatalf("expected trash emptied, err=%v", err)
	}
}
