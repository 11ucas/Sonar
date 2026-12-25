package engine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/store"
)

// TestHeadlessOptionsDoNotDisturbDesktopState proves the three MCP isolation
// flags keep a headless Engine from touching a running Desktop instance's
// persisted transfer state or opening a preview server.
func TestHeadlessOptionsDoNotDisturbDesktopState(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "sonar.db")

	// Simulate an active Desktop transfer persisted in SQLite.
	seed, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("seed store: %v", err)
	}
	const transferID = "desktop-active-transfer"
	if err := seed.UpsertTransfer(ctx, store.TransferRecord{
		ID:           transferID,
		Direction:    "upload",
		SourceHostID: "local",
		DestHostID:   "remote-1",
		DisplayName:  "Desktop upload",
		Status:       "running",
		Phase:        "transferring",
		TotalFiles:   3,
		TotalBytes:   1024,
		CreatedAt:    time.Now().Unix(),
		UpdatedAt:    time.Now().Unix(),
	}); err != nil {
		t.Fatalf("seed transfer: %v", err)
	}
	if err := seed.Close(); err != nil {
		t.Fatalf("close seed store: %v", err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	cfg.Connect.Enabled = false
	eng, err := New(cfg, Options{
		DBPath:                 dbPath,
		IdentityDir:            t.TempDir(),
		DisableWatcher:         true,
		DisableConnect:         true,
		DisablePreviewServer:   true,
		DisableSync:            true,
		DisableTransferRestore: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}

	if eng.Preview != nil {
		t.Error("expected Preview to be nil when DisablePreviewServer is set")
	}
	if eng.Sync != nil {
		t.Error("expected Sync to be nil when DisableSync is set")
	}
	if eng.Transfers != nil {
		t.Error("expected Transfers to be nil when DisableTransferRestore is set")
	}
	// SpaceOps must be constructed with a nil transfer manager and remain usable.
	if eng.SpaceOps == nil {
		t.Fatal("expected SpaceOps to be constructed even without a transfer manager")
	}

	// The active Desktop transfer must still be running, not corrupted to paused.
	rec, ok, err := eng.Store.GetTransfer(ctx, transferID)
	if err != nil {
		t.Fatalf("GetTransfer: %v", err)
	}
	if !ok {
		t.Fatalf("transfer %q disappeared", transferID)
	}
	if rec.Status != "running" {
		t.Fatalf("headless engine mutated Desktop transfer status: got %q, want %q", rec.Status, "running")
	}

	// Close must be clean with the three managers nil.
	if err := eng.Close(); err != nil {
		t.Fatalf("engine.Close: %v", err)
	}

	// Re-open to confirm the record survived the headless shutdown unchanged.
	verify, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer verify.Close()
	if rec, ok, err := verify.GetTransfer(ctx, transferID); err != nil || !ok || rec.Status != "running" {
		t.Fatalf("transfer after close: ok=%v status=%q err=%v", ok, rec.Status, err)
	}
}

// TestDefaultEngineStillBuildsManagers ensures the isolation flags default to
// false so the desktop/daemon path keeps its preview, sync, and transfer
// managers.
func TestDefaultEngineStillBuildsManagers(t *testing.T) {
	cfg := config.Default()
	cfg.IndexRoots = []string{t.TempDir()}
	cfg.Connect.Enabled = false
	eng, err := New(cfg, Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		DeferIndexing:  true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer eng.Close()
	if eng.Preview == nil {
		t.Error("expected Preview manager by default")
	}
	if eng.Sync == nil {
		t.Error("expected Sync manager by default")
	}
	if eng.Transfers == nil {
		t.Error("expected Transfers manager by default")
	}
}

// TestAppResourcesOptionsMatchesDesktopPaths proves the Engine-level options
// resolve the same per-platform decoded cache directory the desktop UI uses.
func TestAppResourcesOptionsMatchesDesktopPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	resolvedHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}

	eng := &Engine{}
	opts := eng.AppResourcesOptions()
	if opts.Platform != runtime.GOOS {
		t.Errorf("platform = %q, want %q", opts.Platform, runtime.GOOS)
	}
	if opts.HomeDir != resolvedHome {
		t.Errorf("homeDir = %q, want %q", opts.HomeDir, resolvedHome)
	}
	if opts.Env == nil {
		t.Error("expected Env to be set")
	}

	var wantCache string
	switch runtime.GOOS {
	case "darwin":
		wantCache = filepath.Join(resolvedHome, "Library", "Caches", "sonar", "wechat-resources")
	case "windows":
		wantCache = filepath.Join(resolvedHome, "AppData", "Local", "sonar", "wechat-resources")
	default:
		wantCache = filepath.Join(resolvedHome, ".cache", "sonar", "wechat-resources")
	}
	if opts.CacheDir != wantCache {
		t.Errorf("cacheDir = %q, want %q", opts.CacheDir, wantCache)
	}
}

func TestEngineDetectAndScanWeChatResourcesAreSafeWithoutWeChat(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("AppData", "")

	eng := &Engine{}
	disc := eng.DetectWeChatResources()
	if disc.Found() {
		t.Fatalf("unexpected WeChat discovery in an empty home: %+v", disc)
	}
	res := eng.ScanWeChatResources(context.Background(), appresources.FilterImages, "none")
	if res.Fatal {
		t.Fatalf("scan of an empty home should not be fatal: %+v", res)
	}
	if len(res.Items) != 0 {
		t.Fatalf("scan of an empty home returned %d items", len(res.Items))
	}

	// A nil engine must not panic.
	var nilEng *Engine
	if got := nilEng.DetectWeChatResources(); got.Found() {
		t.Errorf("nil engine discovery = %+v", got)
	}
	if got := nilEng.ScanWeChatResources(context.Background(), appresources.FilterAll, ""); !got.Fatal {
		t.Errorf("nil engine scan = %+v", got)
	}
}
