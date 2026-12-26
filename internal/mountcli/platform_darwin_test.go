//go:build darwin

package mountcli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider/local"
)

func TestDarwinPlatformValidationAndHelpers(t *testing.T) {
	if err := (darwinPlatform{}).Mount(context.Background(), MountRequest{}); err == nil {
		t.Fatal("nil filesystem should fail")
	}
	if err := (darwinPlatform{}).Mount(context.Background(), MountRequest{FS: &mountfs.FS{}}); err == nil {
		t.Fatal("empty mountpoint should fail")
	}
	if err := (darwinPlatform{}).Unmount(context.Background(), UnmountRequest{}); err == nil {
		t.Fatal("empty unmount should fail")
	}
	if err := unmountDarwinPath(context.Background(), " ", false); err == nil {
		t.Fatal("empty unmount path should fail")
	}
	if got := sanitizeFSKitVolumeName(" My:NAS/Share "); got != "My-NAS-Share" {
		t.Fatalf("volume name = %q", got)
	}
	if got := sanitizeFSKitVolumeName("bad\nname\x00"); got != "badname" {
		t.Fatalf("sanitized control chars = %q", got)
	}
	if got := sanitizeFSKitVolumeName(""); got != "Sonar Mount" {
		t.Fatalf("default volume name = %q", got)
	}
	if got := sanitizeFSKitVolumeName(strings.Repeat("a", 100)); len(got) != 64 {
		t.Fatalf("long volume name length = %d", len(got))
	}
	if got := buildDarwinMountArgs("/private/tmp/sonar-mount-x", "/Users/me/mnt"); !reflect.DeepEqual(got, []string{"-F", "-t", "sonarmount", "/private/tmp/sonar-mount-x", "/Users/me/mnt"}) {
		t.Fatalf("mount args = %#v", got)
	}
	cmds := darwinUnmountCommands("/Volumes/Test", false)
	if len(cmds) != 2 || !reflect.DeepEqual(cmds[0].args, []string{"/Volumes/Test"}) || !reflect.DeepEqual(cmds[1].args, []string{"unmount", "/Volumes/Test"}) {
		t.Fatalf("unmount commands = %#v", cmds)
	}
	cmds = darwinUnmountCommands("/Volumes/Test", true)
	if !reflect.DeepEqual(cmds[0].args, []string{"-f", "/Volumes/Test"}) || !reflect.DeepEqual(cmds[1].args, []string{"unmount", "force", "/Volumes/Test"}) {
		t.Fatalf("force unmount commands = %#v", cmds)
	}
	mountBin, err := findDarwinMountBinary()
	if err != nil || mountBin == "" {
		t.Fatalf("mount binary = %q, %v", mountBin, err)
	}
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, darwinMountJSON)
	cfg := darwinMountConfig{Token: "tok", Name: "Sonar", Socket: filepath.Join(dir, "ipc.sock"), Writable: true}
	if err := writeDarwinMountConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(cfgPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config stat = %v, %v", info, err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded darwinMountConfig
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != cfg {
		t.Fatalf("decoded config = %+v, %v", decoded, err)
	}
	if err := writeDarwinMountConfig(filepath.Join(dir, "missing", darwinMountJSON), cfg); err == nil {
		t.Fatal("writing config to missing dir should fail")
	}
}

func TestDarwinFSKitIPCBaseDirUsesExtensionContainer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := darwinFSKitIPCBaseDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "Library", "Containers", "com.11ucas.sonar.mountfs", "Data", "tmp")
	if got != want {
		t.Fatalf("IPC base dir = %q, want %q", got, want)
	}
}

func TestDarwinPlatformMountGatesOnFSKitReadiness(t *testing.T) {
	if status := mountdep.Detect(context.Background()); status.Ready {
		t.Skip("FSKit extension is enabled on this host; readiness gate requires an unavailable extension")
	}
	root := t.TempDir()
	fs, err := mountfs.New(mountfs.Options{Provider: local.New(nil), Root: root, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	err = (darwinPlatform{}).Mount(context.Background(), MountRequest{FS: fs, Mountpoint: root, Device: "Test", Token: "0123456789abcdef0123456789abcdef"})
	if err == nil {
		t.Fatal("expected FSKit readiness or mount error on test host")
	}
	if !strings.Contains(err.Error(), "FSKit") && !strings.Contains(err.Error(), "macOS 26") && !strings.Contains(err.Error(), "mount") {
		t.Fatalf("unexpected mount error: %v", err)
	}
	if errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("darwin adapter returned unsupported platform: %v", err)
	}
}
