//go:build windows && livewinfsp

package mountcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider/local"
)

func liveWinMount(t *testing.T, fs *mountfs.FS, mountpoint string) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	mounted := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- (windowsPlatform{}).Mount(ctx, MountRequest{
			FS: fs, Mountpoint: mountpoint, Device: "WinLiveTest", Token: "abcdef0123456789abcdef0123456789",
			OnMounted: func() { close(mounted) },
		})
	}()
	select {
	case <-mounted:
		return cancel, errCh
	case err := <-errCh:
		cancel()
		t.Fatalf("mount failed: %v", err)
	case <-time.After(20 * time.Second):
		cancel()
		t.Fatal("timed out waiting for mount")
	}
	return cancel, errCh
}

func liveWinWaitRead(t *testing.T, path string, want []byte) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && bytes.Equal(data, want) {
			return
		}
		lastErr = err
		if err == nil {
			lastErr = errors.New("unexpected content: " + string(data))
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("read %s: %v", path, lastErr)
}

func TestLiveWinFspMountReadWrite(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello from sonar"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dir", "nested.txt"), []byte("nested-data"), 0o644); err != nil {
		t.Fatal(err)
	}
	mountRoot := filepath.ToSlash(root)
	if vol := filepath.VolumeName(root); vol != "" {
		mountRoot = strings.TrimPrefix(mountRoot, vol)
	}
	if !strings.HasPrefix(mountRoot, "/") {
		mountRoot = "/" + mountRoot
	}
	mountpoint := filepath.Join(t.TempDir(), "mount")
	if err := os.Mkdir(mountpoint, 0o755); err != nil {
		t.Fatal(err)
	}
	fs, err := mountfs.New(mountfs.Options{Provider: local.New(nil), Root: mountRoot, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	cancel, errCh := liveWinMount(t, fs, mountpoint)
	stopped := false
	defer func() {
		if !stopped {
			cancel()
			select {
			case <-errCh:
			case <-time.After(5 * time.Second):
			}
		}
	}()
	liveWinWaitRead(t, filepath.Join(mountpoint, "hello.txt"), []byte("hello from sonar"))
	liveWinWaitRead(t, filepath.Join(mountpoint, "dir", "nested.txt"), []byte("nested-data"))
	entries, err := os.ReadDir(mountpoint)
	if err != nil || len(entries) != 2 {
		t.Fatalf("readdir = %v, %v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(mountpoint, "written.txt"), []byte("from mounted fs"), 0o644); err != nil {
		t.Fatalf("write mounted file: %v", err)
	}
	liveWinWaitRead(t, filepath.Join(mountpoint, "written.txt"), []byte("from mounted fs"))
	if err := os.WriteFile(filepath.Join(mountpoint, "hello.txt"), []byte("hello updated"), 0o644); err != nil {
		t.Fatalf("overwrite hello: %v", err)
	}
	liveWinWaitRead(t, filepath.Join(mountpoint, "hello.txt"), []byte("hello updated"))
	if err := os.Truncate(filepath.Join(mountpoint, "dir", "nested.txt"), 3); err != nil {
		t.Fatalf("truncate nested: %v", err)
	}
	liveWinWaitRead(t, filepath.Join(mountpoint, "dir", "nested.txt"), []byte("nes"))
	if err := os.Mkdir(filepath.Join(mountpoint, "newdir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Rename(filepath.Join(mountpoint, "written.txt"), filepath.Join(mountpoint, "newdir", "moved.txt")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	liveWinWaitRead(t, filepath.Join(mountpoint, "newdir", "moved.txt"), []byte("from mounted fs"))
	if err := os.Remove(filepath.Join(mountpoint, "newdir", "moved.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := os.Remove(filepath.Join(mountpoint, "newdir")); err != nil {
		t.Fatalf("rmdir: %v", err)
	}
	cancel()
	stopped = true
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("mount returned error: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for unmount")
	}
	rootHello, err := os.ReadFile(filepath.Join(root, "hello.txt"))
	if err != nil || string(rootHello) != "hello updated" {
		t.Fatalf("provider hello.txt = %q, %v", rootHello, err)
	}
	rootNested, err := os.ReadFile(filepath.Join(root, "dir", "nested.txt"))
	if err != nil || string(rootNested) != "nes" {
		t.Fatalf("provider nested = %q, %v", rootNested, err)
	}
	if _, err := os.Stat(filepath.Join(root, "written.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("provider written.txt should be removed, err=%v", err)
	}
}

func TestLiveWinFspMountUnmountCycles(t *testing.T) {
	raw := os.Getenv("SONAR_WINFSP_LIVE_CYCLES")
	if raw == "" {
		t.Skip("set SONAR_WINFSP_LIVE_CYCLES=100 to run mount/unmount cycles")
	}
	cycles, err := strconv.Atoi(raw)
	if err != nil || cycles < 1 {
		t.Fatalf("invalid SONAR_WINFSP_LIVE_CYCLES=%q", raw)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "probe.txt"), []byte("cycle-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	mountRoot := filepath.ToSlash(root)
	if vol := filepath.VolumeName(root); vol != "" {
		mountRoot = strings.TrimPrefix(mountRoot, vol)
	}
	if !strings.HasPrefix(mountRoot, "/") {
		mountRoot = "/" + mountRoot
	}
	for i := 0; i < cycles; i++ {
		mountpoint := filepath.Join(t.TempDir(), "mount")
		if err := os.Mkdir(mountpoint, 0o755); err != nil {
			t.Fatalf("cycle %d: create mountpoint: %v", i+1, err)
		}
		fs, err := mountfs.New(mountfs.Options{
			Provider: local.New(nil), Root: mountRoot, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir(),
		})
		if err != nil {
			t.Fatalf("cycle %d: create fs: %v", i+1, err)
		}
		cancel, errCh := liveWinMount(t, fs, mountpoint)
		liveWinWaitRead(t, filepath.Join(mountpoint, "probe.txt"), []byte("cycle-ok"))
		cancel()
		select {
		case err := <-errCh:
			if err != nil {
				_ = fs.Close()
				t.Fatalf("cycle %d: unmount: %v", i+1, err)
			}
		case <-time.After(20 * time.Second):
			_ = fs.Close()
			t.Fatalf("cycle %d: timed out waiting for unmount", i+1)
		}
		_ = fs.Close()
		if entries, err := os.ReadDir(mountpoint); err != nil || len(entries) != 0 {
			t.Fatalf("cycle %d: mountpoint after unmount = %v, %v", i+1, entries, err)
		}
	}
}
