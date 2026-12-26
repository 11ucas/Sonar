//go:build windows

package mountcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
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
	mountpoint := strings.TrimSpace(req.Mountpoint)
	restoreMountpoint, err := prepareWindowsMountpoint(mountpoint)
	if err != nil {
		return err
	}
	defer restoreMountpoint()
	wfs := newWindowsFS(req.FS)
	host := fuse.NewFileSystemHost(wfs)
	// Map file ownership to the current Windows user and allow
	// FILE_WRITE_EA so standard Windows create/open/delete operations pass
	// WinFsp's FUSE permission checks.
	opts := []string{"-o", "uid=-1,gid=-1,AddWriteEAAccess"}
	if !req.FS.Writable() {
		opts = append(opts, "-o", "ro")
	}
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("mount: WinFsp failed: %v", r)
			}
		}()
		if host.Mount(mountpoint, opts) {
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

// prepareWindowsMountpoint validates the mountpoint and removes an existing
// empty directory because WinFsp creates the directory mount point itself and
// rejects an existing target. The returned restore function recreates the
// original empty directory after unmount.
func prepareWindowsMountpoint(mountpoint string) (func(), error) {
	mountpoint = strings.TrimSpace(mountpoint)
	if mountpoint == "" {
		return nil, errors.New("mount: mountpoint is required")
	}
	info, err := os.Stat(mountpoint)
	if err != nil {
		if os.IsNotExist(err) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("mount: inspect mountpoint: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("mount: Windows mountpoint %s is not a directory", mountpoint)
	}
	entries, err := os.ReadDir(mountpoint)
	if err != nil {
		return nil, fmt.Errorf("mount: inspect mountpoint: %w", err)
	}
	if len(entries) > 0 {
		return nil, fmt.Errorf("mount: Windows mountpoint %s must be empty", mountpoint)
	}
	if err := os.Remove(mountpoint); err != nil {
		return nil, fmt.Errorf("mount: prepare mountpoint: %w", err)
	}
	return func() {
		if _, err := os.Stat(mountpoint); os.IsNotExist(err) {
			_ = os.Mkdir(mountpoint, 0o755)
		}
	}, nil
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
	writeFiles map[uint64]*mountfs.WriteHandle

	mounted   chan struct{}
	mountOnce sync.Once
}

func newWindowsFS(mfs *mountfs.FS) *windowsFS {
	return &windowsFS{mfs: mfs, files: make(map[uint64]*mountfs.File), writeFiles: make(map[uint64]*mountfs.WriteHandle), mounted: make(chan struct{})}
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

func fillWinStat(stat *fuse.Stat_t, entry provider.Entry, writable bool) {
	if entry.IsDir {
		mode := uint32(0o555)
		if writable {
			// WinFsp's FUSE layer derives the Windows DACL from POSIX mode
			// bits; grant write to all classes for writable mounts.
			mode = 0o777
		}
		stat.Mode = fuse.S_IFDIR | mode
		stat.Nlink = 2
	} else {
		mode := uint32(0o444)
		if writable {
			mode = 0o666
		}
		stat.Mode = fuse.S_IFREG | mode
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
	case errors.Is(err, mountfs.ErrNoSpace):
		return fuse.ENOSPC
	case errors.Is(err, mountfs.ErrNoStaging):
		return fuse.EROFS
	case errors.Is(err, mountfs.ErrConflict):
		return fuse.EEXIST
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, provider.ErrHostOffline):
		return fuse.EIO
	default:
		return fuse.EIO
	}
}

// stagedWriteInfo reports whether a staged write handle exists for the
// virtual path, returning its current staged size.
func (w *windowsFS) stagedWriteInfo(v string) (int64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, wh := range w.writeFiles {
		if wh != nil && winVirtualPath(wh.Path()) == v {
			return wh.Size(), true
		}
	}
	return 0, false
}

func (w *windowsFS) Getattr(filePath string, stat *fuse.Stat_t, _ uint64) int {
	v := winVirtualPath(filePath)
	entry, err := w.mfs.Stat(context.Background(), v)
	size, staged := w.stagedWriteInfo(v)
	if staged {
		if err != nil && errors.Is(err, os.ErrNotExist) {
			entry = provider.Entry{Path: v, Name: path.Base(v), Size: size, ModTime: time.Now()}
			err = nil
		} else if err == nil && !entry.IsDir {
			entry.Size = size
			entry.ModTime = time.Now()
		}
	}
	if err != nil {
		return -winFuseErrno(err)
	}
	fillWinStat(stat, entry, w.mfs.Writable())
	return 0
}

func (w *windowsFS) Readdir(dirPath string, fill func(name string, stat *fuse.Stat_t, ofst int64) bool, _ int64, _ uint64) int {
	v := winVirtualPath(dirPath)
	entries, err := w.mfs.ListDir(context.Background(), v)
	if err != nil {
		return -winFuseErrno(err)
	}
	writable := w.mfs.Writable()
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		seen[entry.Name] = true
		stat := &fuse.Stat_t{}
		fillWinStat(stat, entry, writable)
		if !fill(entry.Name, stat, 0) {
			return 0
		}
	}
	// Windows expects newly created staged files to appear in directory
	// listings and Getattr responses immediately, before the write handle is
	// closed and committed to the provider.
	type stagedEntry struct {
		name string
		size int64
	}
	var staged []stagedEntry
	w.mu.Lock()
	for _, wh := range w.writeFiles {
		if wh == nil {
			continue
		}
		vp := winVirtualPath(wh.Path())
		if path.Dir(vp) != v {
			continue
		}
		name := path.Base(vp)
		if seen[name] {
			continue
		}
		seen[name] = true
		staged = append(staged, stagedEntry{name: name, size: wh.Size()})
	}
	w.mu.Unlock()
	for _, entry := range staged {
		stat := &fuse.Stat_t{}
		fillWinStat(stat, provider.Entry{Name: entry.name, Size: entry.size, ModTime: time.Now()}, writable)
		if !fill(entry.name, stat, 0) {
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
	needWrite := flags&fuse.O_ACCMODE != fuse.O_RDONLY || flags&fuse.O_TRUNC != 0
	if !needWrite {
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
	if !w.mfs.Writable() {
		return -fuse.EROFS, 0
	}
	wh, err := w.mfs.OpenWrite(context.Background(), winVirtualPath(path), mountfs.OpenWriteOptions{
		Create: flags&fuse.O_CREAT != 0, Truncate: flags&fuse.O_TRUNC != 0,
	})
	if err != nil {
		return -winFuseErrno(err), 0
	}
	w.mu.Lock()
	w.nextHandle++
	handle := w.nextHandle
	w.writeFiles[handle] = wh
	w.mu.Unlock()
	return 0, handle
}

func windowsCreateOpenOptions(flags int) mountfs.OpenWriteOptions {
	return mountfs.OpenWriteOptions{
		Create:    true,
		Exclusive: flags&fuse.O_EXCL != 0,
		Truncate:  flags&fuse.O_TRUNC != 0,
	}
}

func (w *windowsFS) Create(path string, flags int, mode uint32) (int, uint64) {
	if !w.mfs.Writable() {
		return -fuse.EROFS, 0
	}
	wh, err := w.mfs.OpenWrite(context.Background(), winVirtualPath(path), windowsCreateOpenOptions(flags))
	if err != nil {
		return -winFuseErrno(err), 0
	}
	w.mu.Lock()
	w.nextHandle++
	handle := w.nextHandle
	w.writeFiles[handle] = wh
	w.mu.Unlock()
	return 0, handle
}

func (w *windowsFS) Read(path string, buff []byte, ofst int64, fh uint64) int {
	w.mu.Lock()
	file := w.files[fh]
	wh := w.writeFiles[fh]
	w.mu.Unlock()
	var data []byte
	var err error
	switch {
	case file != nil:
		data, err = file.Read(context.Background(), ofst, len(buff))
	case wh != nil:
		data, err = wh.Read(context.Background(), ofst, len(buff))
	default:
		return -fuse.EBADF
	}
	if err != nil {
		return -winFuseErrno(err)
	}
	copy(buff, data)
	return len(data)
}

func (w *windowsFS) Write(path string, buff []byte, ofst int64, fh uint64) int {
	w.mu.Lock()
	wh := w.writeFiles[fh]
	w.mu.Unlock()
	if wh == nil {
		return -fuse.EBADF
	}
	n, err := wh.WriteAt(context.Background(), buff, ofst)
	if err != nil {
		return -winFuseErrno(err)
	}
	return n
}

func (w *windowsFS) Truncate(path string, size int64, fh uint64) int {
	w.mu.Lock()
	wh := w.writeFiles[fh]
	w.mu.Unlock()
	if wh != nil {
		if err := wh.Truncate(context.Background(), size); err != nil {
			return -winFuseErrno(err)
		}
		return 0
	}
	if !w.mfs.Writable() {
		return -fuse.EROFS
	}
	opened, err := w.mfs.OpenWrite(context.Background(), winVirtualPath(path), mountfs.OpenWriteOptions{})
	if err != nil {
		return -winFuseErrno(err)
	}
	if err := opened.Truncate(context.Background(), size); err != nil {
		_ = opened.Discard()
		return -winFuseErrno(err)
	}
	if err := opened.Close(context.Background()); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Mkdir(path string, mode uint32) int {
	if !w.mfs.Writable() {
		return -fuse.EROFS
	}
	if err := w.mfs.Mkdir(context.Background(), winVirtualPath(path)); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Unlink(path string) int {
	if !w.mfs.Writable() {
		return -fuse.EROFS
	}
	v := winVirtualPath(path)
	entry, err := w.mfs.Stat(context.Background(), v)
	if err != nil {
		return -winFuseErrno(err)
	}
	if entry.IsDir {
		return -fuse.EISDIR
	}
	if err := w.mfs.Remove(context.Background(), v); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Rmdir(path string) int {
	if !w.mfs.Writable() {
		return -fuse.EROFS
	}
	v := winVirtualPath(path)
	entry, err := w.mfs.Stat(context.Background(), v)
	if err != nil {
		return -winFuseErrno(err)
	}
	if !entry.IsDir {
		return -fuse.ENOTDIR
	}
	if err := w.mfs.Remove(context.Background(), v); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Rename(oldpath string, newpath string) int {
	if !w.mfs.Writable() {
		return -fuse.EROFS
	}
	if err := w.mfs.Rename(context.Background(), winVirtualPath(oldpath), winVirtualPath(newpath)); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Flush(_ string, fh uint64) int {
	w.mu.Lock()
	wh := w.writeFiles[fh]
	w.mu.Unlock()
	if wh == nil {
		return 0
	}
	if err := wh.Flush(context.Background()); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Fsync(_ string, _ bool, fh uint64) int {
	w.mu.Lock()
	wh := w.writeFiles[fh]
	w.mu.Unlock()
	if wh == nil {
		return 0
	}
	if err := wh.Flush(context.Background()); err != nil {
		return -winFuseErrno(err)
	}
	return 0
}

func (w *windowsFS) Release(_ string, fh uint64) int {
	w.mu.Lock()
	file := w.files[fh]
	delete(w.files, fh)
	wh := w.writeFiles[fh]
	delete(w.writeFiles, fh)
	w.mu.Unlock()
	if file != nil {
		_ = file.Close()
	}
	if wh != nil {
		if err := wh.Close(context.Background()); err != nil {
			return -winFuseErrno(err)
		}
	}
	return 0
}

func (w *windowsFS) Access(string, uint32) int           { return 0 }
func (w *windowsFS) Chmod(string, uint32) int            { return 0 }
func (w *windowsFS) Chown(string, uint32, uint32) int    { return 0 }
func (w *windowsFS) Utimens(string, []fuse.Timespec) int { return 0 }
func (w *windowsFS) Releasedir(string, uint64) int       { return 0 }
func (w *windowsFS) Fsyncdir(string, bool, uint64) int   { return 0 }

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
