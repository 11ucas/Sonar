//go:build windows

package mountcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/winfsp/cgofuse/fuse"
)

type windowsPlatform struct{}

func platformForOS() Platform { return windowsPlatform{} }

func (windowsPlatform) Mount(ctx context.Context, req MountRequest) error {
	if req.FS == nil {
		return errors.New("mount: filesystem core is nil")
	}
	status := mountdep.Detect(ctx)
	if !status.Supported {
		return fmt.Errorf("mount: %s", status.Detail)
	}
	if !status.Ready {
		msg := strings.TrimSpace(status.Detail)
		if action := strings.TrimSpace(status.Action); action != "" {
			msg += " " + action
		}
		return fmt.Errorf("mount: WinFsp is required: %s", msg)
	}
	wfs := newWindowsFS(req.FS)
	host := fuse.NewFileSystemHost(wfs)
	opts := []string{"-o", "ro"}
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("mount: WinFsp failed: %v", r)
			}
		}()
		if host.Mount(req.Mountpoint, opts) {
			done <- nil
			return
		}
		done <- errors.New("mount: WinFsp failed to mount")
	}()
	select {
	case <-wfs.mounted:
		if req.OnMounted != nil {
			req.OnMounted()
		}
	case err := <-done:
		if err == nil {
			return errors.New("mount: WinFsp exited before mounting")
		}
		return err
	case <-ctx.Done():
		host.Unmount()
		return nil
	}
	select {
	case <-ctx.Done():
		host.Unmount()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return nil
	case err := <-done:
		return err
	}
}

func (windowsPlatform) Unmount(_ context.Context, req UnmountRequest) error {
	if strings.TrimSpace(req.Mountpoint) == "" {
		return errors.New("unmount: mountpoint is required")
	}
	if req.PID <= 0 {
		return errors.New("unmount: mount helper process is not recorded; stop the sonar-mount process")
	}
	proc, err := os.FindProcess(req.PID)
	if err != nil {
		return fmt.Errorf("unmount: find helper process %d: %w", req.PID, err)
	}
	if err := proc.Kill(); err != nil {
		return fmt.Errorf("unmount: stop helper process %d: %w", req.PID, err)
	}
	return nil
}

type windowsFS struct {
	fuse.FileSystemBase
	mfs *mountfs.FS

	mu         sync.Mutex
	nextHandle uint64
	files      map[uint64]*mountfs.File

	mounted   chan struct{}
	mountOnce sync.Once
}

func newWindowsFS(mfs *mountfs.FS) *windowsFS {
	return &windowsFS{mfs: mfs, files: make(map[uint64]*mountfs.File), mounted: make(chan struct{})}
}

func (w *windowsFS) Init() {
	w.mountOnce.Do(func() { close(w.mounted) })
}

func winVirtualPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		return "/" + p
	}
	return p
}

func fillWinStat(stat *fuse.Stat_t, entry provider.Entry) {
	if entry.IsDir {
		stat.Mode = fuse.S_IFDIR | 0o555
		stat.Nlink = 2
	} else {
		stat.Mode = fuse.S_IFREG | 0o444
		stat.Nlink = 1
	}
	stat.Size = entry.Size
	if !entry.ModTime.IsZero() {
		ts := fuse.NewTimespec(entry.ModTime)
		stat.Mtim = ts
		stat.Atim = ts
		stat.Ctim = ts
	}
	stat.Blksize = 4096
	if stat.Size > 0 {
		stat.Blocks = (stat.Size + 511) / 512
	}
}

func winFuseErrno(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		return fuse.EINTR
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fuse.ETIMEDOUT
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return fuse.ENOENT
	case errors.Is(err, os.ErrPermission), errors.Is(err, provider.ErrHostAccessDenied):
		return fuse.EACCES
	case errors.Is(err, mountfs.ErrNotDir):
		return fuse.ENOTDIR
	case errors.Is(err, mountfs.ErrIsDir):
		return fuse.EISDIR
	case errors.Is(err, mountfs.ErrInvalidPath):
		return fuse.EINVAL
	case errors.Is(err, provider.ErrReadOnly):
		return fuse.EROFS
	case errors.Is(err, provider.ErrUnsupported):
		return fuse.ENOTSUP
	case errors.Is(err, provider.ErrConflict):
		return fuse.EEXIST
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, provider.ErrHostOffline):
		return fuse.EIO
	default:
		return fuse.EIO
	}
}

func (w *windowsFS) Getattr(path string, stat *fuse.Stat_t, _ uint64) int {
	entry, err := w.mfs.Stat(context.Background(), winVirtualPath(path))
	if err != nil {
		return -winFuseErrno(err)
	}
	fillWinStat(stat, entry)
	return 0
}

func (w *windowsFS) Readdir(path string, fill func(name string, stat *fuse.Stat_t, ofst int64) bool, _ int64, _ uint64) int {
	entries, err := w.mfs.ListDir(context.Background(), winVirtualPath(path))
	if err != nil {
		return -winFuseErrno(err)
	}
	for _, entry := range entries {
		stat := &fuse.Stat_t{}
		fillWinStat(stat, entry)
		if !fill(entry.Name, stat, 0) {
			break
		}
	}
	return 0
}

func (w *windowsFS) Opendir(path string) (int, uint64) {
	entry, err := w.mfs.Stat(context.Background(), winVirtualPath(path))
	if err != nil {
		return -winFuseErrno(err), 0
	}
	if !entry.IsDir {
		return -fuse.ENOTDIR, 0
	}
	return 0, 0
}

func (w *windowsFS) Open(path string, flags int) (int, uint64) {
	if flags&fuse.O_ACCMODE != fuse.O_RDONLY {
		return -fuse.EROFS, 0
	}
	file, err := w.mfs.Open(context.Background(), winVirtualPath(path))
	if err != nil {
		return -winFuseErrno(err), 0
	}
	w.mu.Lock()
	w.nextHandle++
	handle := w.nextHandle
	w.files[handle] = file
	w.mu.Unlock()
	return 0, handle
}

func (w *windowsFS) Read(path string, buff []byte, ofst int64, fh uint64) int {
	w.mu.Lock()
	file := w.files[fh]
	w.mu.Unlock()
	if file == nil {
		return -fuse.EBADF
	}
	data, err := file.Read(context.Background(), ofst, len(buff))
	if err != nil {
		return -winFuseErrno(err)
	}
	copy(buff, data)
	return len(data)
}

func (w *windowsFS) Release(_ string, fh uint64) int {
	w.mu.Lock()
	file := w.files[fh]
	delete(w.files, fh)
	w.mu.Unlock()
	if file != nil {
		_ = file.Close()
	}
	return 0
}

func (w *windowsFS) Flush(string, uint64) int          { return 0 }
func (w *windowsFS) Fsync(string, bool, uint64) int    { return 0 }
func (w *windowsFS) Releasedir(string, uint64) int     { return 0 }
func (w *windowsFS) Fsyncdir(string, bool, uint64) int { return 0 }

func (w *windowsFS) Statfs(_ string, stat *fuse.Statfs_t) int {
	stat.Bsize = 4096
	stat.Frsize = 4096
	stat.Blocks = 1 << 20
	stat.Bfree = 1 << 20
	stat.Bavail = 1 << 20
	stat.Files = 1 << 20
	stat.Ffree = 1 << 20
	stat.Favail = 1 << 20
	stat.Namemax = 255
	return 0
}
