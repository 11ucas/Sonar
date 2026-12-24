//go:build e2e

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/search"
)

func TestE2ELinuxDaemonPathIndexFederatedSearch(t *testing.T) {
	ctx := context.Background()

	remoteRoot := t.TempDir()
	sharedDir := filepath.Join(remoteRoot, "nas-docs")
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	invoice := filepath.Join(sharedDir, "2026-q4-invoice.pdf")
	if err := os.WriteFile(invoice, []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{sharedDir}
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(remoteRoot, "id"),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()

	// Exercise the Linux / headless NAS path-only fallback index end to end.
	remoteEng.Search.DisableNativeSystemSearch()
	if !remoteEng.StartLocalSearchIndex(engine.LocalIndexOptions{}) {
		t.Fatal("expected StartLocalSearchIndex to start on headless Linux host")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r := remoteEng.Search.QuerySystem(ctx, "2026-q4-invoice", 5); len(r.Hits) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "nas-linux",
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
	clientCfg.IndexRoots = []string{clientRoot}
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(clientRoot, "id"),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()
	clientEng.Search.DisableNativeSystemSearch()

	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	dp, err := clientEng.PairAndAddDaemon(ctx, "nas-linux", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pair failed: %v", err)
	}
	if !dp.Capabilities().SystemSearch {
		t.Fatal("expected Linux daemon to expose SystemSearch capability")
	}

	res := clientEng.Search.Query(ctx, search.Request{Query: "@all 2026-q4-invoice"}, nil)
	if res.Status != search.Complete || len(res.Hits) != 1 || res.Hits[0].Path != invoice {
		t.Fatalf("expected federated @all hit %q, got %+v", invoice, res)
	}
}
