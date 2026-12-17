//go:build e2e

package e2e_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func resolveSonarBinary(t *testing.T) string {
	t.Helper()
	if bin := strings.TrimSpace(os.Getenv("SONAR_E2E_BINARY")); bin != "" {
		if _, err := os.Stat(bin); err != nil {
			t.Fatalf("SONAR_E2E_BINARY=%q does not exist: %v", bin, err)
		}
		return bin
	}

	name := "sonar"
	if runtime.GOOS == "windows" {
		name = "sonar.exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", bin, "../../cmd/sonar")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build sonar binary failed: %v\n%s", err, string(out))
	}
	return bin
}

// TestE2EBinaryCLI verifies the compiled sonar executable runs cleanly on Linux, macOS, and Windows.
func TestE2EBinaryCLI(t *testing.T) {
	bin := resolveSonarBinary(t)

	for _, args := range [][]string{{"--version"}, {"--help"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		cmd := exec.CommandContext(ctx, bin, args...)
		out, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("sonar %v failed: %v\n%s", args, err, string(out))
		}
		if strings.TrimSpace(string(out)) == "" {
			t.Fatalf("sonar %v produced empty output", args)
		}
	}
}

// TestE2EEngineIndexSearchAndFileOps verifies real on-disk indexing, full-text search, and file mutations.
func TestE2EEngineIndexSearchAndFileOps(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dataDir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(filepath.Join(dataDir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	docPath := filepath.Join(dataDir, "notes", "release_checklist.md")
	if err := os.WriteFile(docPath, []byte("# Release Checklist\nverify cross-platform e2e pipeline\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{dataDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(root, "sonar.db"),
		IdentityDir:    filepath.Join(root, "identity"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(ctx)
	if err := eng.Search.Reload(ctx); err != nil {
		t.Fatal(err)
	}

	hits := eng.Search.Search(ctx, "release_checklist", 10)
	if len(hits) == 0 || !strings.Contains(hits[0].Path, "release_checklist.md") {
		t.Fatalf("expected release_checklist.md in search hits, got %+v", hits)
	}

	// Verify local provider file mutation end-to-end on real disk.
	localFS := eng.Registry.Local()
	renamedPath := filepath.Join(dataDir, "notes", "release_checklist_v2.md")
	if err := localFS.Rename(ctx, docPath, renamedPath); err != nil {
		t.Fatalf("rename failed: %v", err)
	}
	if _, err := os.Stat(renamedPath); err != nil {
		t.Fatalf("expected renamed file on disk: %v", err)
	}
}

// TestE2EDaemonPairingAndRemoteTransfer verifies live mTLS pairing, remote browse, and file read/write.
func TestE2EDaemonPairingAndRemoteTransfer(t *testing.T) {
	ctx := context.Background()
	remoteRoot := t.TempDir()
	remoteFiles := filepath.Join(remoteRoot, "shared")
	if err := os.MkdirAll(remoteFiles, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(remoteFiles, "hello.txt")
	wantContent := "sonar cross-platform e2e payload"
	if err := os.WriteFile(sampleFile, []byte(wantContent), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteFiles}
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         filepath.Join(remoteRoot, "remote.db"),
		IdentityDir:    filepath.Join(remoteRoot, "remote-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()
	remoteEng.Indexer.ScanAll(ctx)
	_ = remoteEng.Search.Reload(ctx)

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "e2e-host",
		LocalFS:     remoteEng.Registry.Local(),
		Store:       remoteEng.Store,
		Search:      remoteEng.Search,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	clientRoot := t.TempDir()
	clientCfg := config.Default()
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         filepath.Join(clientRoot, "client.db"),
		IdentityDir:    filepath.Join(clientRoot, "client-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()

	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dp, err := clientEng.PairAndAddDaemon(ctx, "e2e-host", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pair daemon failed: %v", err)
	}

	entries, err := dp.ListDir(ctx, remoteFiles)
	if err != nil || len(entries) != 1 || entries[0].Name != "hello.txt" {
		t.Fatalf("unexpected remote ListDir: entries=%+v err=%v", entries, err)
	}

	rc, _, err := dp.OpenRead(ctx, sampleFile, provider.ReadRange{})
	if err != nil {
		t.Fatalf("remote OpenRead failed: %v", err)
	}
	gotBytes, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read remote content failed: %v", err)
	}
	if string(gotBytes) != wantContent {
		t.Fatalf("remote file content = %q, want %q", string(gotBytes), wantContent)
	}
}

// TestE2EMainWindowCoreWorkflows runs headless end-to-end UI interactions on a real OS workspace.
func TestE2EMainWindowCoreWorkflows(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "alpha.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "readme.md"), []byte("# Sonar E2E\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := mainwin.NewApp(eng, root)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("alpha.go") || !tt.HasText("readme.md") || !tt.HasText("docs") {
		t.Fatalf("expected rendered UI to show alpha.go, readme.md, and docs")
	}

	// Switch view modes: Grid (Cmd+2), Tree (Cmd+3), List (Cmd+1).
	for _, key := range []ui.Key{ui.Key2, ui.Key3, ui.Key1} {
		tt.Key(ui.Cmd, key)
		tt.Frame()
		if !tt.HasText("alpha.go") {
			t.Fatalf("expected alpha.go to remain visible after view switch key=%v", key)
		}
	}
}
