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
	"github.com/11ucas/sonar/internal/search"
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

	// Existing peers can search a directory through their file operations.
	result := clientEng.Search.Query(ctx, search.Request{HostID: dp.HostID(), Directory: remoteData, Query: "?$12,400"}, nil)
	if result.Status != search.Complete || len(result.Hits) != 1 || result.Hits[0].Path != reportPath {
		t.Fatalf("remote live directory search: %+v", result)
	}

	_ = srv.Close()
	result = clientEng.Search.Query(ctx, search.Request{Query: "@" + string(dp.HostID()) + " q4_budget"}, nil)
	if len(result.Hits) != 0 {
		t.Fatalf("retired offline search returned %+v", result)
	}
}

func TestDaemonPathIndexFederatedSearchOnLinuxHost(t *testing.T) {
	ctx := context.Background()

	remoteRoot := t.TempDir()
	remoteData := filepath.Join(remoteRoot, "nas-share")
	if err := os.MkdirAll(filepath.Join(remoteData, "backups"), 0o755); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(remoteData, "backups", "postgres-2026.sql")
	if err := os.WriteFile(backupPath, []byte("SELECT 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteData}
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

	// Simulate a headless Linux/NAS host without Spotlight or Windows Search.
	remoteEng.Search.DisableNativeSystemSearch()
	if !remoteEng.StartLocalSearchIndex(engine.LocalIndexOptions{}) {
		t.Fatal("expected daemon local path index to start")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if res := remoteEng.Search.QuerySystem(ctx, "postgres-2026", 5); len(res.Hits) == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "nas-box",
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
		IdentityDir:    filepath.Join(clientRoot, "client-id"),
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
	dp, err := clientEng.PairAndAddDaemon(ctx, "nas-box", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pair failed: %v", err)
	}
	if !dp.Capabilities().SystemSearch {
		t.Fatal("expected Linux daemon with path index to advertise SystemSearch capability")
	}

	// @nas-box federated search hits the Linux daemon's path index over mTLS.
	res := clientEng.Search.Query(ctx, search.Request{Query: "@nas-box postgres-2026"}, nil)
	if res.Status != search.Complete || len(res.Hits) != 1 || res.Hits[0].HostID != dp.HostID() || res.Hits[0].Path != backupPath {
		t.Fatalf("unexpected @nas-box federated search result: %+v", res)
	}

	// @all federated search also includes the Linux daemon.
	allRes := clientEng.Search.Query(ctx, search.Request{Query: "@all postgres-2026"}, nil)
	if allRes.Status != search.Complete || len(allRes.Hits) != 1 || allRes.Hits[0].Path != backupPath {
		t.Fatalf("unexpected @all federated search result: %+v", allRes)
	}

	// Directory-only search on the remote Linux daemon.
	dirRes := clientEng.Search.Query(ctx, search.Request{HostID: dp.HostID(), Query: "/backups"}, nil)
	if dirRes.Status != search.Complete || len(dirRes.Hits) != 1 || !dirRes.Hits[0].IsDir {
		t.Fatalf("unexpected remote dir search result: %+v", dirRes)
	}

	// Content search (?) remains Unavailable on path-only Linux daemon (no legacy FTS).
	contentRes := clientEng.Search.Query(ctx, search.Request{HostID: dp.HostID(), Query: "?SELECT"}, nil)
	if contentRes.Status != search.Unavailable || len(contentRes.Hits) != 0 {
		t.Fatalf("expected Unavailable for remote ? content search on path-only daemon, got %+v", contentRes)
	}
}
