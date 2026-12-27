//go:build linux && livefuse

package mountcli

// Run on a Linux host with fuse3 and /dev/fuse available:
//
//	go test -tags livefuse -run TestLiveFUSE -v ./internal/mountcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider/local"
)

func liveFUSEMount(t *testing.T, fsys *mountfs.FS, mountpoint string) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	mounted := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- (linuxPlatform{}).Mount(ctx, MountRequest{
			FS: fsys, Mountpoint: mountpoint, Device: "LiveFUSETest", Token: "abcdef0123456789abcdef0123456789",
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

func TestLiveFUSEMountReadWrite(t *testing.T) {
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
	mountpoint := filepath.Join(t.TempDir(), "mount")
	if err := os.Mkdir(mountpoint, 0o755); err != nil {
		t.Fatal(err)
	}
	fsys, err := mountfs.New(mountfs.Options{Provider: local.New(nil), Root: root, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	cancel, errCh := liveFUSEMount(t, fsys, mountpoint)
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
	got, err := os.ReadFile(filepath.Join(mountpoint, "hello.txt"))
	if err != nil || !bytes.Equal(got, []byte("hello from sonar")) {
		t.Fatalf("read hello.txt = %q, %v", got, err)
	}
	nested, err := os.ReadFile(filepath.Join(mountpoint, "dir", "nested.txt"))
	if err != nil || !bytes.Equal(nested, []byte("nested-data")) {
		t.Fatalf("read nested = %q, %v", nested, err)
	}
	entries, err := os.ReadDir(mountpoint)
	if err != nil || len(entries) != 2 {
		t.Fatalf("readdir = %v, %v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(mountpoint, "written.txt"), []byte("from mounted fs"), 0o644); err != nil {
		t.Fatalf("write mounted file: %v", err)
	}
	back, err := os.ReadFile(filepath.Join(mountpoint, "written.txt"))
	if err != nil || string(back) != "from mounted fs" {
		t.Fatalf("read back written = %q, %v", back, err)
	}
	if err := os.WriteFile(filepath.Join(mountpoint, "hello.txt"), []byte("hello updated"), 0o644); err != nil {
		t.Fatalf("overwrite hello: %v", err)
	}
	updated, err := os.ReadFile(filepath.Join(mountpoint, "hello.txt"))
	if err != nil || string(updated) != "hello updated" {
		t.Fatalf("read updated = %q, %v", updated, err)
	}
	if err := os.Truncate(filepath.Join(mountpoint, "dir", "nested.txt"), 3); err != nil {
		t.Fatalf("truncate nested: %v", err)
	}
	truncated, err := os.ReadFile(filepath.Join(mountpoint, "dir", "nested.txt"))
	if err != nil || string(truncated) != "nes" {
		t.Fatalf("truncated content = %q, %v", truncated, err)
	}
	if err := os.Mkdir(filepath.Join(mountpoint, "newdir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Rename(filepath.Join(mountpoint, "written.txt"), filepath.Join(mountpoint, "newdir", "moved.txt")); err != nil {
		t.Fatalf("rename: %v", err)
	}
	moved, err := os.ReadFile(filepath.Join(mountpoint, "newdir", "moved.txt"))
	if err != nil || string(moved) != "from mounted fs" {
		t.Fatalf("read moved = %q, %v", moved, err)
	}
	if err := os.Remove(filepath.Join(mountpoint, "newdir", "moved.txt")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if err := os.Remove(filepath.Join(mountpoint, "newdir")); err != nil {
		t.Fatalf("rmdir: %v", err)
	}
	if err := os.Rename(filepath.Join(mountpoint, "dir"), filepath.Join(mountpoint, "renameddir")); err != nil {
		t.Fatalf("rename directory: %v", err)
	}
	movedNested, err := os.ReadFile(filepath.Join(mountpoint, "renameddir", "nested.txt"))
	if err != nil || string(movedNested) != "nes" {
		t.Fatalf("read renamed directory child = %q, %v", movedNested, err)
	}
	if err := os.Rename(filepath.Join(mountpoint, "renameddir"), filepath.Join(mountpoint, "dir")); err != nil {
		t.Fatalf("rename directory back: %v", err)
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
	if _, err := os.Stat(filepath.Join(mountpoint, "hello.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mountpoint still has hello.txt: %v", err)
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

func TestLiveFUSEMountUnmountCycles(t *testing.T) {
	raw := os.Getenv("SONAR_FUSE_LIVE_CYCLES")
	if raw == "" {
		t.Skip("set SONAR_FUSE_LIVE_CYCLES=100 to run mount/unmount cycles")
	}
	cycles, err := strconv.Atoi(raw)
	if err != nil || cycles < 1 {
		t.Fatalf("invalid SONAR_FUSE_LIVE_CYCLES=%q", raw)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "probe.txt"), []byte("cycle-ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cycles; i++ {
		mountpoint := t.TempDir()
		fsys, err := mountfs.New(mountfs.Options{
			Provider: local.New(nil), Root: root, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir(),
		})
		if err != nil {
			t.Fatalf("cycle %d: create fs: %v", i+1, err)
		}
		cancel, errCh := liveFUSEMount(t, fsys, mountpoint)
		data, err := os.ReadFile(filepath.Join(mountpoint, "probe.txt"))
		if err != nil || string(data) != "cycle-ok" {
			cancel()
			_ = fsys.Close()
			t.Fatalf("cycle %d: read probe = %q, %v", i+1, data, err)
		}
		cancel()
		select {
		case err := <-errCh:
			if err != nil {
				_ = fsys.Close()
				t.Fatalf("cycle %d: unmount: %v", i+1, err)
			}
		case <-time.After(20 * time.Second):
			_ = fsys.Close()
			t.Fatalf("cycle %d: timed out waiting for unmount", i+1)
		}
		_ = fsys.Close()
		if entries, err := os.ReadDir(mountpoint); err != nil || len(entries) != 0 {
			t.Fatalf("cycle %d: mountpoint after unmount = %v, %v", i+1, entries, err)
		}
	}
}
