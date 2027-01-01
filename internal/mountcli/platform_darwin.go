//go:build darwin

package mountcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/mountfs"
)

const (
	sonarMountFSName = "sonarmount"
	darwinMountJSON  = "mount.json"
)

type darwinMountConfig struct {
	Token    string `json:"token"`
	Name     string `json:"name"`
	Socket   string `json:"socket"`
	Writable bool   `json:"writable"`
}

type darwinPlatform struct{}

func platformForOS() Platform { return darwinPlatform{} }

func (darwinPlatform) Mount(ctx context.Context, req MountRequest) error {
	if req.FS == nil {
		return errors.New("mount: filesystem core is nil")
	}
	if strings.TrimSpace(req.Mountpoint) == "" {
		return errors.New("mount: mountpoint is required")
	}
	status := mountdep.Detect(ctx)
	if !status.Supported {
		return fmt.Errorf("mount: %s %s", status.Detail, status.Action)
	}
	if !status.Ready {
		msg := strings.TrimSpace(status.Detail)
		if action := strings.TrimSpace(status.Action); action != "" {
			if msg != "" {
				msg += " "
			}
			msg += action
		}
		return fmt.Errorf("mount: macOS 26+ FSKit extension is not enabled: %s", msg)
	}
	ipc, err := startMountIPC(req.FS, req.Token)
	if err != nil {
		return err
	}
	defer func() { _ = ipc.Close(context.Background()) }()

	cfg := darwinMountConfig{
		Token:    req.Token,
		Name:     sanitizeFSKitVolumeName(req.Device),
		Socket:   ipc.SocketPath(),
		Writable: req.FS.Writable(),
	}
	if err := writeDarwinMountConfig(filepath.Join(ipc.Dir(), darwinMountJSON), cfg); err != nil {
		return err
	}

	mountBin, err := findDarwinMountBinary()
	if err != nil {
		return err
	}
	args := buildDarwinMountArgs(ipc.Dir(), req.Mountpoint)
	cmd := exec.CommandContext(ctx, mountBin, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(output))
		if msg == "" {
			return fmt.Errorf("mount: %s %s failed: %w", mountBin, strings.Join(args, " "), err)
		}
		return fmt.Errorf("mount: %s %s failed: %w: %s", mountBin, strings.Join(args, " "), err, msg)
	}
	if req.OnMounted != nil {
		req.OnMounted()
	}

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return finishDarwinMount(req.FS, req.Mountpoint)
		case <-ticker.C:
			if !darwinMountActive(ctx, req.Mountpoint) {
				flushCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				_ = req.FS.FlushWrites(flushCtx)
				cancel()
				return nil
			}
		}
	}
}

func finishDarwinMount(fs *mountfs.FS, mountpoint string) error {
	var errs []error
	unmountCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := unmountDarwinPath(unmountCtx, mountpoint, false); err != nil {
		errs = append(errs, fmt.Errorf("mount: unmount: %w", err))
	}
	if fs != nil {
		if err := fs.FlushWrites(unmountCtx); err != nil {
			errs = append(errs, fmt.Errorf("mount: flush staged writes before unmount: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (darwinPlatform) Unmount(ctx context.Context, req UnmountRequest) error {
	if strings.TrimSpace(req.Mountpoint) == "" {
		return errors.New("unmount: mountpoint is required")
	}
	return unmountDarwinPath(ctx, req.Mountpoint, req.Force)
}

func buildDarwinMountArgs(sourceDir, mountpoint string) []string {
	return []string{"-F", "-t", sonarMountFSName, sourceDir, mountpoint}
}

func writeDarwinMountConfig(path string, cfg darwinMountConfig) error {
	data, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("mount: encode mount config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("mount: write mount config: %w", err)
	}
	return nil
}

func findDarwinMountBinary() (string, error) {
	for _, candidate := range []string{"/sbin/mount", "mount"} {
		if path, err := exec.LookPath(candidate); err == nil && path != "" {
			return path, nil
		}
	}
	return "", errors.New("mount: /sbin/mount was not found")
}

func darwinMountActive(ctx context.Context, mountpoint string) bool {
	// Use a short independent timeout so an unmount or busy daemon can never
	// wedge the mount session loop.
	checkCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return false
		}
	}
	out, err := exec.CommandContext(checkCtx, "/sbin/mount").Output()
	if err != nil {
		return true
	}
	needle := " on " + mountpoint + " ("
	suffix := " on " + mountpoint
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.Contains(line, needle) || strings.HasSuffix(line, suffix) {
			return true
		}
	}
	return false
}

func unmountDarwinPath(ctx context.Context, mountpoint string, force bool) error {
	if strings.TrimSpace(mountpoint) == "" {
		return errors.New("unmount: mountpoint is required")
	}
	var errs []error
	for _, candidate := range darwinUnmountCommands(mountpoint, force) {
		cmd := exec.CommandContext(ctx, candidate.name, candidate.args...)
		out, err := cmd.CombinedOutput()
		if err == nil {
			return nil
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			errs = append(errs, fmt.Errorf("%s: %w", candidate.name, err))
		} else {
			errs = append(errs, fmt.Errorf("%s: %w: %s", candidate.name, err, msg))
		}
	}
	return errors.Join(errs...)
}

type darwinCommand struct {
	name string
	args []string
}

func darwinUnmountCommands(mountpoint string, force bool) []darwinCommand {
	umountArgs := []string{}
	diskutilArgs := []string{"unmount"}
	if force {
		umountArgs = append(umountArgs, "-f")
		diskutilArgs = append(diskutilArgs, "force")
	}
	umountArgs = append(umountArgs, mountpoint)
	diskutilArgs = append(diskutilArgs, mountpoint)
	return []darwinCommand{
		{name: "/sbin/umount", args: umountArgs},
		{name: "/usr/sbin/diskutil", args: diskutilArgs},
	}
}

func sanitizeFSKitVolumeName(raw string) string {
	name := strings.Map(func(r rune) rune {
		if r < 0x20 || unicode.Is(unicode.C, r) || r == 0x7f {
			return -1
		}
		switch r {
		case '/', ':', '\\':
			return '-'
		}
		return r
	}, strings.TrimSpace(raw))
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Sonar Mount"
	}
	if runes := []rune(name); len(runes) > 64 {
		name = strings.TrimSpace(string(runes[:64]))
	}
	if name == "" {
		name = "Sonar Mount"
	}
	return name
}
