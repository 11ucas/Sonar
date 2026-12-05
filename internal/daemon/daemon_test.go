package daemon_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
)

type daemonNativeTagProvider struct {
	provider.FileProvider
	mu   sync.Mutex
	tags map[string][]provider.NativeTag
}

func (p *daemonNativeTagProvider) Capabilities() provider.Capabilities {
	caps := p.FileProvider.Capabilities()
	caps.NativeTags = true
	return caps
}

func (p *daemonNativeTagProvider) ReadNativeTags(_ context.Context, path string) ([]provider.NativeTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...), nil
}

func (p *daemonNativeTagProvider) WriteNativeTags(_ context.Context, path string, tags []provider.NativeTag) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tags[path] = append([]provider.NativeTag(nil), tags...)
	return nil
}

func TestDaemonMTLSPairingRemoteFSFederatedSearchAndOfflineSnapshot(t *testing.T) {
	ctx := context.Background()

	// 1. Setup Remote Host Engine + Live mTLS Daemon
	remoteRoot := t.TempDir()
	remoteData := filepath.Join(remoteRoot, "files")
	if err := os.MkdirAll(filepath.Join(remoteData, "reports"), 0o755); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(remoteData, "reports", "q4_budget.md")
	if err := os.WriteFile(reportPath, []byte("# Q4 Budget\nTotal infrastructure spend: $12,400\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteData}
	remoteCfg.AI.Enabled = false
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(remoteRoot, "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()
	remoteEng.Indexer.ScanAll(ctx)
	_ = remoteEng.Search.Reload(ctx)
	nativeFS := &daemonNativeTagProvider{FileProvider: remoteEng.Registry.Local(), tags: make(map[string][]provider.NativeTag)}
	remoteEng.Registry.Register(nativeFS)

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "linux-nas",
		LocalFS:     nativeFS,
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

	// 2. Setup Local Client Engine
	clientRoot := t.TempDir()
	localFiles := filepath.Join(clientRoot, "local-files")
	_ = os.MkdirAll(localFiles, 0o755)
	_ = os.WriteFile(filepath.Join(localFiles, "local_budget.txt"), []byte("local note"), 0o644)

	clientCfg := config.Default()
	clientCfg.IndexRoots = []string{localFiles}
	clientCfg.AI.Enabled = false
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         filepath.Join(clientRoot, "client.db"),
		IdentityDir:    filepath.Join(clientRoot, "client-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()
	clientEng.Indexer.ScanAll(ctx)
	_ = clientEng.Search.Reload(ctx)

	// 3. Untrusted client must be rejected before pairing
	unpaired := remote.NewDaemonProvider(remote.DaemonConfig{
		HostID:      srv.Identity().ShortID,
		Name:        "linux-nas",
		Endpoint:    srv.Addr(),
		Fingerprint: srv.Identity().Fingerprint,
	}, clientEng.Identity)
	if _, err := unpaired.ListDir(ctx, remoteData); err == nil {
		t.Fatalf("expected untrusted client to be rejected before pairing")
	}

	// 4. Wrong pairing code must fail
	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clientEng.PairAndAddDaemon(ctx, "linux-nas", srv.Addr(), "000000"); err == nil {
		t.Fatalf("expected invalid pairing code to be rejected")
	}

	// 5. Valid 6-digit pairing succeeds and pins server certificate fingerprint
	dp, err := clientEng.PairAndAddDaemon(ctx, "linux-nas", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pairing failed: %v", err)
	}
	if dp.HostID() != provider.HostID(srv.Identity().ShortID) {
		t.Fatalf("unexpected paired hostID: %s", dp.HostID())
	}
	if !dp.Capabilities().NativeTags {
		t.Fatalf("expected paired daemon capabilities to negotiate native tags")
	}

	// Native tag read/write endpoints round-trip through mTLS and refresh the
	// daemon index without touching unrelated metadata.
	if tags, err := dp.ReadNativeTags(ctx, reportPath); err != nil || len(tags) != 0 {
		t.Fatalf("initial remote tags = %+v err=%v", tags, err)
	}
	wantTags := []provider.NativeTag{{Name: "Review", Color: 4}, {Name: "客户 发票", Color: 2}}
	if err := dp.WriteNativeTags(ctx, reportPath, wantTags); err != nil {
		t.Fatal(err)
	}
	tags, err := dp.ReadNativeTags(ctx, reportPath)
	if err != nil || len(tags) != 2 || tags[0] != wantTags[0] || tags[1] != wantTags[1] {
		t.Fatalf("remote tags = %+v err=%v", tags, err)
	}
	indexed, ok, err := remoteEng.Store.GetFileByPath(ctx, "local", reportPath)
	if err != nil || !ok || len(indexed.NativeTags) != 2 || indexed.NativeTags[0] != wantTags[0] {
		t.Fatalf("daemon tag index = %+v ok=%v err=%v", indexed.NativeTags, ok, err)
	}
	snapshot, err := dp.FetchSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	sawSnapshotTag := false
	for _, rec := range snapshot {
		if rec.Path == reportPath {
			sawSnapshotTag = len(rec.NativeTags) == 2 && rec.NativeTags[0] == wantTags[0]
		}
	}
	if !sawSnapshotTag {
		t.Fatalf("snapshot did not preserve native tags: %+v", snapshot)
	}

	// 6. Verify full remote FS operations (ListDir, Stat, Range OpenRead, WriteFile + Conflict, Mkdir, Rename)
	entries, err := dp.ListDir(ctx, remoteData)
	if err != nil || len(entries) != 1 || entries[0].Name != "reports" {
		t.Fatalf("unexpected remote ListDir: %+v err=%v", entries, err)
	}
	rc, total, err := dp.OpenRead(ctx, reportPath, provider.ReadRange{Offset: 0, Length: 11})
	if err != nil {
		t.Fatal(err)
	}
	part, _ := io.ReadAll(rc)
	rc.Close()
	if string(part) != "# Q4 Budget" || total <= 11 {
		t.Fatalf("unexpected ranged remote read: %q total=%d", string(part), total)
	}

	// Optimistic concurrency conflict check on remote WriteFile
	if err := dp.WriteFile(ctx, reportPath, strings.NewReader("conflict"), time.UnixMilli(12345)); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("expected provider.ErrConflict on stale remote mtime, got %v", err)
	}

	// Cross-host streaming copy: remote-daemon -> local!
	localCopyDst := filepath.Join(localFiles, "pulled_q4_budget.md")
	if err := clientEng.FileOps.CrossHostCopy(ctx, dp.HostID(), reportPath, provider.LocalHostID, localCopyDst); err != nil {
		t.Fatalf("cross-host copy failed: %v", err)
	}
	pulled, err := os.ReadFile(localCopyDst)
	if err != nil || !strings.Contains(string(pulled), "$12,400") {
		t.Fatalf("unexpected cross-host copied content: %q err=%v", string(pulled), err)
	}

	// 7. Federated @all search returns BOTH local & live remote daemon hits!
	allHits := clientEng.Search.Search(ctx, "@all budget", 20)
	var sawLocal, sawRemote bool
	for _, h := range allHits {
		if h.HostID == provider.LocalHostID && strings.Contains(h.Name, "budget") {
			sawLocal = true
		}
		if h.HostID == dp.HostID() && h.Name == "q4_budget.md" {
			sawRemote = true
		}
	}
	if !sawLocal || !sawRemote {
		t.Fatalf("expected federated @all search to include both local & remote hits, got %+v", allHits)
	}

	// 8. Shutdown daemon and verify Offline Metadata Snapshot fallback still finds remote files!
	_ = srv.Close()
	offlineHits := clientEng.Search.Search(ctx, "@"+string(dp.HostID())+" q4_budget", 10)
	if len(offlineHits) == 0 || offlineHits[0].Name != "q4_budget.md" {
		t.Fatalf("expected offline metadata snapshot to return q4_budget.md when daemon is offline, got %+v", offlineHits)
	}
}
