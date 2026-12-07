package remote_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/provider/remote"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/transfer"
)

func TestDaemonResumableAndArchiveTransfers(t *testing.T) {
	ctx := context.Background()

	// Spin up a real mTLS daemon server.
	serverStore, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer serverStore.Close()
	serverFS := local.New(nil)
	serverSearch := search.New(serverStore)
	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: t.TempDir(),
		DisplayName: "test-daemon",
		LocalFS:     serverFS,
		Store:       serverStore,
		Search:      serverSearch,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	code, err := srv.GeneratePairingCode(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	clientID, err := daemon.LoadOrCreateIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := remote.PairWithDaemon(ctx, "https://"+srv.Addr(), code, "client", clientID)
	if err != nil {
		t.Fatal(err)
	}
	dp := remote.NewDaemonProvider(cfg, clientID)
	info, err := dp.Ping(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Capabilities.ResumableUpload || !info.Capabilities.ArchiveTransfer {
		t.Fatalf("expected daemon to advertise ResumableUpload & ArchiveTransfer, got %+v", info.Capabilities)
	}

	// Build transfer Manager on client side.
	clientStore, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer clientStore.Close()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	reg.Register(dp)

	mgr := transfer.NewManager(reg, clientStore, transfer.Options{CacheDir: t.TempDir()})
	defer mgr.Close()

	// 1. Single multi-chunk resumable upload (2.5 MiB).
	bigPayload := bytes.Repeat([]byte("Z"), 2*1024*1024+512*1024)
	localSrc := filepath.Join(t.TempDir(), "chunked.bin")
	if err := os.WriteFile(localSrc, bigPayload, 0o755); err != nil {
		t.Fatal(err)
	}
	remoteDst := t.TempDir()
	tv, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   dp.HostID(),
		SourcePaths:  []string{localSrc},
		DestDir:      remoteDst,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitDone := func(id string) transfer.TaskView {
		deadline := time.Now().Add(15 * time.Second)
		for time.Now().Before(deadline) {
			v, ok := mgr.Get(id)
			if ok && v.Status.IsTerminal() {
				return v
			}
			time.Sleep(25 * time.Millisecond)
		}
		v, _ := mgr.Get(id)
		t.Fatalf("timeout waiting for task %s (status=%s, err=%s)", id, v.Status, v.ErrorMsg)
		return transfer.TaskView{}
	}
	done := waitDone(tv.ID)
	if done.Status != transfer.StatusCompleted {
		t.Fatalf("chunked upload failed: %s", done.ErrorMsg)
	}
	got, err := os.ReadFile(filepath.Join(remoteDst, "chunked.bin"))
	if err != nil || !bytes.Equal(got, bigPayload) {
		t.Fatalf("uploaded payload mismatch: len=%d err=%v", len(got), err)
	}

	// 2. >50 files archive upload + archive download over real mTLS Daemon.
	bundleDir := filepath.Join(t.TempDir(), "many")
	if err := os.MkdirAll(bundleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 55; i++ {
		if err := os.WriteFile(filepath.Join(bundleDir, fmt.Sprintf("f-%02d.txt", i)), []byte(fmt.Sprintf("v-%d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remoteArchDst := t.TempDir()
	tvArch, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   dp.HostID(),
		SourcePaths:  []string{bundleDir},
		DestDir:      remoteArchDst,
	})
	if err != nil {
		t.Fatal(err)
	}
	doneArch := waitDone(tvArch.ID)
	if doneArch.Status != transfer.StatusCompleted || !doneArch.ArchiveMode {
		t.Fatalf("archive upload failed: status=%s archive=%v err=%s", doneArch.Status, doneArch.ArchiveMode, doneArch.ErrorMsg)
	}
	if data, err := os.ReadFile(filepath.Join(remoteArchDst, "many", "f-54.txt")); err != nil || string(data) != "v-54" {
		t.Fatalf("missing extracted file on daemon: %q err=%v", string(data), err)
	}

	// Download those 55 files back via archive download.
	localDL := t.TempDir()
	tvDL, err := mgr.Enqueue(transfer.EnqueueRequest{
		SourceHostID: dp.HostID(),
		DestHostID:   provider.LocalHostID,
		SourcePaths:  []string{filepath.Join(remoteArchDst, "many")},
		DestDir:      localDL,
	})
	if err != nil {
		t.Fatal(err)
	}
	doneDL := waitDone(tvDL.ID)
	if doneDL.Status != transfer.StatusCompleted || !doneDL.ArchiveMode {
		t.Fatalf("archive download failed: status=%s archive=%v err=%s", doneDL.Status, doneDL.ArchiveMode, doneDL.ErrorMsg)
	}
	if data, err := os.ReadFile(filepath.Join(localDL, "many", "f-54.txt")); err != nil || string(data) != "v-54" {
		t.Fatalf("missing downloaded file locally: %q err=%v", string(data), err)
	}
}
