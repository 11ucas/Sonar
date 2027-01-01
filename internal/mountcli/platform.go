package mountcli

import (
	"context"
	"errors"
	"fmt"

	"github.com/11ucas/sonar/internal/mountfs"
)

// ErrUnsupportedPlatform reports that the native mount adapter is not wired for
// this operating system yet.
var ErrUnsupportedPlatform = errors.New("native mount adapter is not available on this platform yet")

// MountRequest describes one blocking native mount session.
type MountRequest struct {
	FS         *mountfs.FS
	Mountpoint string
	Device     string
	HostID     string
	Subpath    string
	Token      string
	OnMounted  func()
}

// UnmountRequest describes a native unmount operation.
type UnmountRequest struct {
	Mountpoint string
	PID        int
	Force      bool
}

// Platform binds the OS-agnostic mount core to a native filesystem adapter.
type Platform interface {
	// Mount blocks until the mount is unmounted or ctx is cancelled.
	Mount(ctx context.Context, req MountRequest) error
	Unmount(ctx context.Context, req UnmountRequest) error
}

type unsupportedPlatform struct{}

func (unsupportedPlatform) Mount(context.Context, MountRequest) error {
	return ErrUnsupportedPlatform
}

func (unsupportedPlatform) Unmount(context.Context, UnmountRequest) error {
	return ErrUnsupportedPlatform
}

func platformError(op string) error {
	return fmt.Errorf("%s: %w", op, ErrUnsupportedPlatform)
}
