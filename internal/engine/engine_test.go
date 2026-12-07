package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/search"
)

func TestSearchStartupDoesNotPersistMetadata(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	file := filepath.Join(root, "invoice.txt")
	if err := os.WriteFile(file, []byte("needle"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.IndexRoots = []string{root}
	eng, err := New(cfg, Options{DBPath: ":memory:", IdentityDir: t.TempDir(), DisableConnect: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	if count := eng.Store.TotalFiles(ctx, "local"); count != 0 {
		t.Fatalf("startup read or indexed file metadata: %d rows", count)
	}
	result := eng.Search.Query(ctx, search.Request{Directory: root, Query: "?needle"}, nil)
	if len(result.Hits) != 1 || result.Hits[0].Path != file {
		t.Fatalf("live search: %+v", result)
	}
	if count := eng.Store.TotalFiles(ctx, "local"); count != 0 {
		t.Fatalf("live search persisted file metadata: %d rows", count)
	}
}

func TestEngineSetICloudEnabledToggleAndPurge(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("HOME", home)
	md := icloud.MobileDocsDir(home)
	driveRoot := icloud.DriveRoot(home)
	if err := os.MkdirAll(driveRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	cloudFile := filepath.Join(driveRoot, "report.txt")
	if err := os.WriteFile(cloudFile, []byte("cloud quarterly report"), 0o600); err != nil {
		t.Fatal(err)
	}
	localFile := filepath.Join(home, "notes.txt")
	if err := os.WriteFile(localFile, []byte("local notes"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	if cfg.ICloudEnabled {
		t.Fatal("default config must have ICloudEnabled=false")
	}
	cfg.IndexRoots = []string{home}

	eng, err := New(cfg, Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// 1. Disabled: the Indexer skips Mobile Documents completely.
	eng.SetICloudEnabled(ctx, false, md)
	eng.Indexer.ScanRoots(ctx, cfg.IndexRoots)
	if _, ok, err := eng.Store.GetFileByPath(ctx, "local", cloudFile); err != nil || ok {
		t.Fatalf("disabled iCloud must not index cloudFile, ok=%v err=%v", ok, err)
	}
	if _, ok, err := eng.Store.GetFileByPath(ctx, "local", localFile); err != nil || !ok {
		t.Fatalf("expected localFile to be indexed, ok=%v err=%v", ok, err)
	}

	// 2. Enabled: Indexer includes iCloud Drive.
	eng.SetICloudEnabled(ctx, true, md)
	eng.Indexer.ScanRoots(ctx, icloud.IndexRoots(md))
	if _, ok, err := eng.Store.GetFileByPath(ctx, "local", cloudFile); err != nil || !ok {
		t.Fatalf("expected enabled iCloud scan to index cloudFile, ok=%v err=%v", ok, err)
	}

	// 3. Disabled again: purges iCloud records from SQLite while keeping local records intact.
	eng.SetICloudEnabled(ctx, false, md)
	if _, ok, err := eng.Store.GetFileByPath(ctx, "local", cloudFile); err != nil || ok {
		t.Fatalf("expected disabling iCloud to purge cloudFile, ok=%v err=%v", ok, err)
	}
	if _, ok, err := eng.Store.GetFileByPath(ctx, "local", localFile); err != nil || !ok {
		t.Fatalf("disabling iCloud must keep non-iCloud localFile, ok=%v err=%v", ok, err)
	}
}
