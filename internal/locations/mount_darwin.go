//go:build darwin

package locations

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// MountMacServer mounts a remote share under the user's Sonar data directory.
// The caller owns ctx cancellation/timeouts.
func MountMacServer(ctx context.Context, target ServerTarget, username, password string) (MacMountResult, error) {
	if target.Host == "" || target.Protocol == "" {
		return MacMountResult{}, &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return MacMountResult{}, &NetworkError{Kind: NetworkErrUnknown, Detail: "home directory unavailable", Err: err}
	}
	root := DefaultMacNetworkMountsRoot(home)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return MacMountResult{}, &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
	}
	mountPoint, err := createMacMountPoint(root, target)
	if err != nil {
		return MacMountResult{}, err
	}
	bin, args, err := BuildMacMountCommand(MacMountRequest{
		Target:     target,
		Username:   username,
		Password:   password,
		MountPoint: mountPoint,
	})
	if err != nil {
		_ = os.Remove(mountPoint)
		return MacMountResult{}, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	out, runErr := cmd.CombinedOutput()
	if runErr != nil {
		_ = os.Remove(mountPoint)
		return MacMountResult{}, ClassifyMountError(ctx, string(out), runErr, password)
	}
	return MacMountResult{
		Target:      target,
		MountPoint:  mountPoint,
		DisplayName: target.DisplayName(),
	}, nil
}

func createMacMountPoint(root string, target ServerTarget) (string, error) {
	base := SanitizeMountName(target.DisplayName())
	for i := 1; i <= 100; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		candidate := filepath.Join(root, name)
		info, err := os.Stat(candidate)
		if os.IsNotExist(err) {
			if err := os.Mkdir(candidate, 0o700); err != nil {
				return "", &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
			}
			return candidate, nil
		}
		if err != nil {
			return "", &NetworkError{Kind: NetworkErrUnknown, Detail: err.Error(), Err: err}
		}
		if !info.IsDir() || macPathIsMountPoint(candidate) {
			continue
		}
		entries, readErr := os.ReadDir(candidate)
		if readErr == nil && len(entries) == 0 {
			return candidate, nil
		}
	}
	return "", &NetworkError{Kind: NetworkErrUnknown, Detail: "no available mount point"}
}

func macPathIsMountPoint(path string) bool {
	parent := filepath.Dir(path)
	if parent == path {
		return false
	}
	var a, b unix.Stat_t
	if err := unix.Stat(path, &a); err != nil {
		return false
	}
	if err := unix.Stat(parent, &b); err != nil {
		return false
	}
	return a.Dev != b.Dev
}

// UnmountMacVolume detaches a mounted network volume and cleans up its
// app-managed mount point directory when empty.
func UnmountMacVolume(ctx context.Context, mountPath string) error {
	mountPath = strings.TrimSpace(mountPath)
	if mountPath == "" {
		return &NetworkError{Kind: NetworkErrInvalidAddress}
	}
	cmd := exec.CommandContext(ctx, "/sbin/umount", mountPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		clean := strings.TrimSpace(string(out))
		if clean == "" {
			clean = err.Error()
		}
		low := strings.ToLower(clean)
		kind := NetworkErrUnknown
		if strings.Contains(low, "not mounted") || strings.Contains(low, "no such file") {
			kind = NetworkErrNotFound
		} else if strings.Contains(low, "permission") || strings.Contains(low, "not permitted") {
			kind = NetworkErrPermission
		}
		return &NetworkError{Kind: kind, Detail: clean, Err: err}
	}
	if home, herr := os.UserHomeDir(); herr == nil && home != "" {
		if root := DefaultMacNetworkMountsRoot(home); pathWithinDir(root, mountPath) {
			_ = os.Remove(mountPath)
		}
	}
	return nil
}
