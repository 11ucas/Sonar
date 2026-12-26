//go:build linux

package mountcli

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type linuxPlatform struct{}

func platformForOS() Platform { return linuxPlatform{} }

func (linuxPlatform) Mount(ctx context.Context, req MountRequest) error {
	if req.FS == nil {
		return errors.New("mount: filesystem core is nil")
	}
	if _, err := exec.LookPath("fusermount3"); err != nil {
		return fmt.Errorf("mount: fuse3/fusermount3 is required: %w", err)
	}
	if _, err := os.Stat("/dev/fuse"); err != nil {
		return fmt.Errorf("mount: /dev/fuse is unavailable: %w", err)
	}
	root := &fuseNode{mfs: req.FS, path: "/"}
	timeout := time.Second
	opts := &fs.Options{
		MountOptions: fuse.MountOptions{
			FsName:        "sonar@" + req.Device,
			Name:          "sonar",
			Options:       []string{"ro"},
			DisableXAttrs: true,
			MaxWrite:      1 << 20,
		},
		EntryTimeout:    &timeout,
		AttrTimeout:     &timeout,
		NegativeTimeout: &timeout,
		UID:             uint32(os.Getuid()),
		GID:             uint32(os.Getgid()),
		RootStableAttr:  &fs.StableAttr{Mode: syscall.S_IFDIR, Ino: 2},
	}
	server, err := fs.Mount(req.Mountpoint, root, opts)
	if err != nil {
		return fmt.Errorf("mount: %w", err)
	}
	if err := server.WaitMount(); err != nil {
		_ = server.Unmount()
		return fmt.Errorf("mount: wait for mount: %w", err)
	}
	if req.OnMounted != nil {
		req.OnMounted()
	}
	done := make(chan struct{})
	go func() {
		server.Wait()
		close(done)
	}()
	select {
	case <-ctx.Done():
		unmountErr := server.Unmount()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		if unmountErr != nil && !errors.Is(unmountErr, syscall.ENOENT) {
			return unmountErr
		}
		return nil
	case <-done:
		return nil
	}
}

func (linuxPlatform) Unmount(ctx context.Context, req UnmountRequest) error {
	if strings.TrimSpace(req.Mountpoint) == "" {
		return errors.New("unmount: mountpoint is required")
	}
	args := buildFUSEUnmountArgs(req.Mountpoint, req.Force)
	cmd := exec.CommandContext(ctx, "fusermount3", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("unmount: fusermount3 failed: %w", err)
		}
		return fmt.Errorf("unmount: fusermount3 failed: %w: %s", err, msg)
	}
	return nil
}

func buildFUSEUnmountArgs(mountpoint string, force bool) []string {
	args := []string{"-u"}
	if force {
		args = append(args, "-z")
	}
	return append(args, mountpoint)
}

type fuseNode struct {
	fs.Inode
	mfs  *mountfs.FS
	path string
}

var (
	_ fs.NodeLookuper  = (*fuseNode)(nil)
	_ fs.NodeGetattrer = (*fuseNode)(nil)
	_ fs.NodeReaddirer = (*fuseNode)(nil)
	_ fs.NodeOpener    = (*fuseNode)(nil)
	_ fs.NodeStatfser  = (*fuseNode)(nil)
	_ fs.NodeOpendirer = (*fuseNode)(nil)
)

func validChildName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

func (n *fuseNode) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if !validChildName(name) {
		return nil, syscall.EINVAL
	}
	childPath := path.Join(n.path, name)
	entry, err := n.mfs.Stat(ctx, childPath)
	if err != nil {
		return nil, errnoFromError(err)
	}
	fillFUSEAttr(&out.Attr, entry)
	stable := fs.StableAttr{Mode: fuseTypeMode(entry.IsDir), Ino: fuseInodeNumber(childPath)}
	child := n.NewInode(ctx, &fuseNode{mfs: n.mfs, path: childPath}, stable)
	return child, 0
}

func (n *fuseNode) Getattr(ctx context.Context, _ fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	entry, err := n.mfs.Stat(ctx, n.path)
	if err != nil {
		return errnoFromError(err)
	}
	fillFUSEAttr(&out.Attr, entry)
	return 0
}

func (n *fuseNode) Opendir(context.Context) syscall.Errno { return 0 }

func (n *fuseNode) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	entries, err := n.mfs.ListDir(ctx, n.path)
	if err != nil {
		return nil, errnoFromError(err)
	}
	dirEntries := make([]fuse.DirEntry, 0, len(entries))
	for _, entry := range entries {
		childPath := path.Join(n.path, entry.Name)
		dirEntries = append(dirEntries, fuse.DirEntry{
			Name: entry.Name,
			Mode: fuseTypeMode(entry.IsDir),
			Ino:  fuseInodeNumber(childPath),
		})
	}
	return fs.NewListDirStream(dirEntries), 0
}

func (n *fuseNode) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	if flags&syscall.O_ACCMODE != syscall.O_RDONLY || flags&(syscall.O_WRONLY|syscall.O_RDWR) != 0 {
		return nil, 0, syscall.EROFS
	}
	file, err := n.mfs.Open(ctx, n.path)
	if err != nil {
		return nil, 0, errnoFromError(err)
	}
	return &fuseFileHandle{file: file}, 0, 0
}

func (n *fuseNode) Statfs(_ context.Context, out *fuse.StatfsOut) syscall.Errno {
	out.Bsize = 4096
	out.Frsize = 4096
	out.NameLen = 255
	out.Blocks = 1 << 20
	out.Bfree = 1 << 20
	out.Bavail = 1 << 20
	out.Files = 1 << 20
	out.Ffree = 1 << 20
	return 0
}

type fuseFileHandle struct {
	file *mountfs.File
}

var (
	_ fs.FileReader   = (*fuseFileHandle)(nil)
	_ fs.FileReleaser = (*fuseFileHandle)(nil)
)

func (h *fuseFileHandle) Read(ctx context.Context, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	if h == nil || h.file == nil {
		return nil, syscall.EBADF
	}
	data, err := h.file.Read(ctx, off, len(dest))
	if err != nil {
		return nil, errnoFromError(err)
	}
	if len(data) == 0 {
		return fuse.ReadResultData(nil), 0
	}
	return fuse.ReadResultData(data), 0
}

func (h *fuseFileHandle) Release(context.Context) syscall.Errno {
	if h != nil && h.file != nil {
		_ = h.file.Close()
	}
	return 0
}

func fuseTypeMode(isDir bool) uint32 {
	if isDir {
		return syscall.S_IFDIR
	}
	return syscall.S_IFREG
}

func fillFUSEAttr(attr *fuse.Attr, entry provider.Entry) {
	if entry.IsDir {
		attr.Mode = syscall.S_IFDIR | 0o555
		attr.Nlink = 2
	} else {
		attr.Mode = syscall.S_IFREG | 0o444
		attr.Nlink = 1
	}
	if entry.Size > 0 {
		attr.Size = uint64(entry.Size)
	}
	if !entry.ModTime.IsZero() {
		attr.Mtime = uint64(entry.ModTime.Unix())
		attr.Mtimensec = uint32(entry.ModTime.Nanosecond())
	}
	attr.Blksize = 4096
	attr.Blocks = (attr.Size + 511) / 512
}

func fuseInodeNumber(virtualPath string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(virtualPath))
	ino := h.Sum64()
	if ino <= 2 {
		ino += 3
	}
	return ino
}

func errnoFromError(err error) syscall.Errno {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		return syscall.EINTR
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return syscall.ETIMEDOUT
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return syscall.ENOENT
	case errors.Is(err, os.ErrPermission), errors.Is(err, provider.ErrHostAccessDenied):
		return syscall.EACCES
	case errors.Is(err, mountfs.ErrNotDir):
		return syscall.ENOTDIR
	case errors.Is(err, mountfs.ErrIsDir):
		return syscall.EISDIR
	case errors.Is(err, mountfs.ErrInvalidPath):
		return syscall.EINVAL
	case errors.Is(err, provider.ErrReadOnly):
		return syscall.EROFS
	case errors.Is(err, provider.ErrUnsupported):
		return syscall.EOPNOTSUPP
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, provider.ErrHostOffline):
		return syscall.EIO
	default:
		return syscall.EIO
	}
}
