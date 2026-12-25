//go:build e2e

package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func waitSyncE2E(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestE2ESonarSyncDaemonTarget exercises real daemon pairing + resumable upload,
// additive folder sync, history, and the Settings > Sync list UI.
func TestE2ESonarSyncDaemonTarget(t *testing.T) {
	ctx := context.Background()
	remoteRoot := t.TempDir()
	targetDir := filepath.Join(remoteRoot, "sync-target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	remoteCfg := config.Default()
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         filepath.Join(remoteRoot, "remote.db"),
		IdentityDir:    filepath.Join(remoteRoot, "remote-id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()
	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: filepath.Join(remoteRoot, "daemon-id"),
		DisplayName: "e2e-sync-host",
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
	sourceDir := filepath.Join(clientRoot, "source")
	if err := os.MkdirAll(filepath.Join(sourceDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "a.txt"), []byte("alpha-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "sub", "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "ignored.log"), []byte("log"), 0o644); err != nil {
		t.Fatal(err)
	}

	clientCfg := config.Default()
	clientCfg.Language = i18n.LangEN
	clientCfg.IndexRoots = []string{clientRoot}
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(clientRoot, "client-id"),
		UserPluginsDir: filepath.Join(clientRoot, "plugins"),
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
	dp, err := clientEng.PairAndAddDaemon(ctx, "e2e-sync-host", srv.Addr(), code)
	if err != nil {
		t.Fatalf("pair daemon failed: %v", err)
	}
	cfgView, err := clientEng.Sync.CreateConfig(ctx, sonarsync.ConfigInput{
		SourcePath: sourceDir, TargetHostID: dp.HostID(), TargetPath: targetDir,
		Mode:   sonarsync.ModeRealtime,
		Ignore: []sonarsync.Rule{{Type: sonarsync.RuleSuffix, Suffix: "log"}},
	})
	if err != nil {
		t.Fatalf("create sync config: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	initialSynced := false
	for time.Now().Before(deadline) {
		a, e1 := os.ReadFile(filepath.Join(targetDir, "a.txt"))
		b, e2 := os.ReadFile(filepath.Join(targetDir, "sub", "b.txt"))
		_, e3 := os.Stat(filepath.Join(targetDir, "ignored.log"))
		if e1 == nil && e2 == nil && string(a) == "alpha-v1" && string(b) == "beta" && os.IsNotExist(e3) {
			initialSynced = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !initialSynced {
		hist, _ := clientEng.Sync.History(cfgView.ID, "", false)
		entries, _ := os.ReadDir(targetDir)
		t.Fatalf("timed out waiting for initial daemon sync; configs=%+v history=%+v targetEntries=%v", clientEng.Sync.Configs(), hist, entries)
	}
	waitSyncE2E(t, "sync history", func() bool {
		return len(clientEng.Sync.History(cfgView.ID, "", false)) >= 2
	})

	// A cached offline provider state must auto-reconnect before syncing.
	dp.SetOnline(false)
	if err := os.WriteFile(filepath.Join(sourceDir, "auto.txt"), []byte("reconnected"), 0o644); err != nil {
		t.Fatal(err)
	}
	clientEng.Sync.SyncNow(cfgView.ID)
	waitSyncE2E(t, "auto-reconnect offline daemon target", func() bool {
		b, err := os.ReadFile(filepath.Join(targetDir, "auto.txt"))
		return err == nil && string(b) == "reconnected" && dp.Online()
	})

	// UI: Settings > Sync lists the configured folder and target.
	app := mainwin.NewApp(clientEng, clientRoot)
	defer app.Close()
	app.OpenSettingsModal(mainwin.SettingsTabSync)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("source") || !tt.HasText("e2e-sync-host") || !tt.HasText("Immediate") {
		t.Fatalf("expected sync list row in UI, texts=%v", tt.Texts())
	}

	// Source delete/rename stays additive; source updates overwrite target.
	if err := os.Remove(filepath.Join(sourceDir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(sourceDir, "sub", "b.txt"), filepath.Join(sourceDir, "sub", "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "c.txt"), []byte("gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	clientEng.Sync.SyncNow(cfgView.ID)
	waitSyncE2E(t, "additive rename/new sync", func() bool {
		_, e1 := os.Stat(filepath.Join(targetDir, "sub", "renamed.txt"))
		b, e2 := os.ReadFile(filepath.Join(targetDir, "c.txt"))
		return e1 == nil && e2 == nil && string(b) == "gamma"
	})
	waitSyncE2E(t, "cycle settles", func() bool {
		vs := clientEng.Sync.Configs()
		return len(vs) == 1 && !vs[0].Checking
	})
	if _, err := os.Stat(filepath.Join(targetDir, "a.txt")); err != nil {
		t.Fatalf("deleted source file must stay on target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "sub", "b.txt")); err != nil {
		t.Fatalf("old target name must stay after source rename: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "sub", "renamed.txt"), []byte("renamed-v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	clientEng.Sync.SyncNow(cfgView.ID)
	waitSyncE2E(t, "source update overwrite", func() bool {
		b, err := os.ReadFile(filepath.Join(targetDir, "sub", "renamed.txt"))
		return err == nil && string(b) == "renamed-v2"
	})
	waitSyncE2E(t, "metadata summary", func() bool {
		rows := clientEng.Sync.FileStates(filepath.Join(sourceDir, "sub", "renamed.txt"))
		return len(rows) == 1 && rows[0].Status == "success" && rows[0].LastAttemptAt > 0
	})
}
