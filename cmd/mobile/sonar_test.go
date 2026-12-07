package mobile_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/cmd/mobile"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
)

func TestMobileClientFacadeAgainstLiveDaemon(t *testing.T) {
	ctx := context.Background()
	srvRoot := t.TempDir()
	docsDir := filepath.Join(srvRoot, "Docs")
	_ = os.MkdirAll(docsDir, 0o755)
	notePath := filepath.Join(docsDir, "travel_plan.md")
	_ = os.WriteFile(notePath, []byte("# Kyoto Trip\nFlight NH802\n"), 0o644)

	cfg := config.Default()
	cfg.IndexRoots = []string{docsDir}
	cfg.AI.Enabled = false
	srvEng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(srvRoot, "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer srvEng.Close()
	srvEng.Indexer.ScanAll(ctx)
	srvEng.Search.ConfigureSystemSearch(nil)

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(srvRoot, "daemon-id"),
		DisplayName: "home-mac",
		LocalFS:     srvEng.Registry.Local(),
		Store:       srvEng.Store,
		Search:      srvEng.Search,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	// Android gomobile client lifecycle
	mob, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer mob.Close()
	if mob.DeviceFingerprint() == "" {
		t.Fatalf("expected non-empty mobile device fingerprint")
	}

	hostID, err := mob.PairDaemon("home-mac", srv.Addr(), code)
	if err != nil || hostID == "" {
		t.Fatalf("mobile PairDaemon failed: id=%q err=%v", hostID, err)
	}

	listJSON, err := mob.ListDirJSON(hostID, docsDir)
	if err != nil || !strings.Contains(listJSON, "travel_plan.md") {
		t.Fatalf("unexpected ListDirJSON: %s err=%v", listJSON, err)
	}

	searchJSON, err := mob.SearchJSON("@all travel_plan", 10)
	if err != nil {
		t.Fatal(err)
	}
	var hits []map[string]any
	if err := json.Unmarshal([]byte(searchJSON), &hits); err != nil || len(hits) != 0 {
		t.Fatalf("an older path catalog must not return global results: %s", searchJSON)
	}

	sliceBytes, err := mob.ReadFileSlice(hostID, notePath, 0, 12)
	if err != nil || string(sliceBytes) != "# Kyoto Trip" {
		t.Fatalf("unexpected ReadFileSlice: %q err=%v", string(sliceBytes), err)
	}

	snapCount, err := mob.SyncSnapshot(hostID)
	if err == nil || snapCount != 0 {
		t.Fatalf("expected retired snapshot sync, got %d err=%v", snapCount, err)
	}
}
