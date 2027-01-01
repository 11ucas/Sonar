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
	"sync"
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
	root := &fuseNode{mfs: req.FS, path: "/", writes: newFuseOpenWrites()}
	timeout := time.Second
	mountOpts := []string{}
	if !req.FS.Writable() {
		mountOpts = append(mountOpts, "ro")
	}
	opts := &fs.Options{
		MountOptions: fuse.MountOptions{
			FsName:        "sonar@" + req.Device,
			Name:          "sonar",
			Options:       mountOpts,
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
		flushErr := req.FS.FlushWrites(context.Background())
		unmountErr := server.Unmount()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		if flushErr != nil {
			return fmt.Errorf("mount: flush staged writes before unmount: %w", flushErr)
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
	mfs    *mountfs.FS
	path   string
	writes *fuseOpenWrites
}

// currentPath derives the node's current virtual path from the go-fuse inode
// hierarchy so operations on moved inodes (and their descendants) follow a
// rename without mutating shared node state. Manually constructed nodes that
// are not attached to a mounted bridge fall back to path.
func (n *fuseNode) currentPath() string {
	inode := n.EmbeddedInode()
	if inode == nil || inode.Operations() == nil {
		return n.path
	}
	root := inode.Root()
	if inode == root {
		if inode.IsRoot() {
			return "/"
		}
		return n.path
	}
	p := inode.Path(root)
	if p == "" || strings.HasPrefix(p, ".go-fuse.") {
		return n.path
	}
	return "/" + p
}

type fuseOpenWrites struct {
	mu     sync.Mutex
	byPath map[string][]*fuseWriteHandle
}

func newFuseOpenWrites() *fuseOpenWrites {
	return &fuseOpenWrites{byPath: make(map[string][]*fuseWriteHandle)}
}

func (s *fuseOpenWrites) add(h *fuseWriteHandle) {
	if s == nil || h == nil || h.wh == nil {
		return
	}
	s.mu.Lock()
	s.byPath[h.wh.Path()] = append(s.byPath[h.wh.Path()], h)
	s.mu.Unlock()
}

func (s *fuseOpenWrites) remove(h *fuseWriteHandle) {
	if s == nil || h == nil || h.wh == nil {
		return
	}
	path := h.wh.Path()
	s.mu.Lock()
	list := s.byPath[path]
	for i := len(list) - 1; i >= 0; i-- {
		if list[i] == h {
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(s.byPath, path)
	} else {
		s.byPath[path] = list
	}
	s.mu.Unlock()
}

func (s *fuseOpenWrites) latest(path string) *fuseWriteHandle {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.byPath[path]
	if len(list) == 0 {
		return nil
	}
	return list[len(list)-1]
}

var (
	_ fs.NodeLookuper  = (*fuseNode)(nil)
	_ fs.NodeGetattrer = (*fuseNode)(nil)
	_ fs.NodeReaddirer = (*fuseNode)(nil)
	_ fs.NodeOpener    = (*fuseNode)(nil)
	_ fs.NodeStatfser  = (*fuseNode)(nil)
	_ fs.NodeOpendirer = (*fuseNode)(nil)
	_ fs.NodeCreater   = (*fuseNode)(nil)
	_ fs.NodeMkdirer   = (*fuseNode)(nil)
	_ fs.NodeUnlinker  = (*fuseNode)(nil)
	_ fs.NodeRmdirer   = (*fuseNode)(nil)
	_ fs.NodeRenamer   = (*fuseNode)(nil)
	_ fs.NodeSetattrer = (*fuseNode)(nil)
)

func validChildName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00")
}

func (n *fuseNode) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if !validChildName(name) {
		return nil, syscall.EINVAL
	}
	childPath := path.Join(n.currentPath(), name)
	entry, err := n.mfs.Stat(ctx, childPath)
	if err != nil {
		return nil, errnoFromError(err)
	}
	fillFUSEAttr(&out.Attr, entry)
	stable := fs.StableAttr{Mode: fuseTypeMode(entry.IsDir), Ino: fuseInodeNumber(childPath)}
	child := n.NewInode(ctx, &fuseNode{mfs: n.mfs, path: childPath, writes: n.writes}, stable)
	return child, 0
}

func (n *fuseNode) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	if h, ok := f.(*fuseWriteHandle); ok && h != nil && h.wh != nil {
		attr := fuse.Attr{Mode: syscall.S_IFREG | 0o444, Nlink: 1, Size: uint64(h.wh.Size()), Blksize: 4096}
		if entry, err := n.mfs.Stat(ctx, n.currentPath()); err == nil {
			fillFUSEAttr(&attr, entry)
			attr.Size = uint64(h.wh.Size())
			attr.Blocks = (attr.Size + 511) / 512
		}
		out.Attr = attr
		return 0
	}
	entry, err := n.mfs.Stat(ctx, n.currentPath())
	if err != nil {
		return errnoFromError(err)
	}
	fillFUSEAttr(&out.Attr, entry)
	return 0
}

func (n *fuseNode) Opendir(context.Context) syscall.Errno { return 0 }

func (n *fuseNode) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	entries, err := n.mfs.ListDir(ctx, n.currentPath())
	if err != nil {
		return nil, errnoFromError(err)
	}
	dirEntries := make([]fuse.DirEntry, 0, len(entries))
	for _, entry := range entries {
		childPath := path.Join(n.currentPath(), entry.Name)
		dirEntries = append(dirEntries, fuse.DirEntry{
			Name: entry.Name,
			Mode: fuseTypeMode(entry.IsDir),
			Ino:  fuseInodeNumber(childPath),
		})
	}
	return fs.NewListDirStream(dirEntries), 0
}

func (n *fuseNode) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	needWrite := flags&syscall.O_ACCMODE != syscall.O_RDONLY || flags&syscall.O_TRUNC != 0
	if !needWrite {
		file, err := n.mfs.Open(ctx, n.currentPath())
		if err != nil {
			return nil, 0, errnoFromError(err)
		}
		return &fuseFileHandle{file: file}, 0, 0
	}
	if !n.mfs.Writable() {
		return nil, 0, syscall.EROFS
	}
	wh, err := n.mfs.OpenWrite(ctx, n.currentPath(), mountfs.OpenWriteOptions{Truncate: flags&syscall.O_TRUNC != 0})
	if err != nil {
		return nil, 0, errnoFromError(err)
	}
	h := &fuseWriteHandle{wh: wh, writes: n.writes}
	n.writes.add(h)
	return h, 0, 0
}

func linuxCreateOpenOptions(flags uint32) mountfs.OpenWriteOptions {
	return mountfs.OpenWriteOptions{
		Create:    true,
		Exclusive: flags&syscall.O_EXCL != 0,
		Truncate:  flags&syscall.O_TRUNC != 0,
	}
}

func (n *fuseNode) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	if !validChildName(name) {
		return nil, nil, 0, syscall.EINVAL
	}
	if !n.mfs.Writable() {
		return nil, nil, 0, syscall.EROFS
	}
	childPath := path.Join(n.currentPath(), name)
	wh, err := n.mfs.OpenWrite(ctx, childPath, linuxCreateOpenOptions(flags))
	if err != nil {
		return nil, nil, 0, errnoFromError(err)
	}
	entry := provider.Entry{IsDir: false, Size: 0, ModTime: time.Now()}
	fillFUSEAttr(&out.Attr, entry)
	child := n.NewInode(ctx, &fuseNode{mfs: n.mfs, path: childPath, writes: n.writes}, fs.StableAttr{Mode: syscall.S_IFREG, Ino: fuseInodeNumber(childPath)})
	h := &fuseWriteHandle{wh: wh, writes: n.writes}
	n.writes.add(h)
	return child, h, 0, 0
}

func (n *fuseNode) Mkdir(ctx context.Context, name string, mode uint32, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if !validChildName(name) {
		return nil, syscall.EINVAL
	}
	if !n.mfs.Writable() {
		return nil, syscall.EROFS
	}
	childPath := path.Join(n.currentPath(), name)
	if err := n.mfs.Mkdir(ctx, childPath); err != nil {
		return nil, errnoFromError(err)
	}
	fillFUSEAttr(&out.Attr, provider.Entry{IsDir: true, ModTime: time.Now()})
	child := n.NewInode(ctx, &fuseNode{mfs: n.mfs, path: childPath, writes: n.writes}, fs.StableAttr{Mode: syscall.S_IFDIR, Ino: fuseInodeNumber(childPath)})
	return child, 0
}

func (n *fuseNode) Unlink(ctx context.Context, name string) syscall.Errno {
	if !validChildName(name) {
		return syscall.EINVAL
	}
	if !n.mfs.Writable() {
		return syscall.EROFS
	}
	childPath := path.Join(n.currentPath(), name)
	entry, err := n.mfs.Stat(ctx, childPath)
	if err != nil {
		return errnoFromError(err)
	}
	if entry.IsDir {
		return syscall.EISDIR
	}
	if err := n.mfs.Remove(ctx, childPath); err != nil {
		return errnoFromError(err)
	}
	return 0
}

func (n *fuseNode) Rmdir(ctx context.Context, name string) syscall.Errno {
	if !validChildName(name) {
		return syscall.EINVAL
	}
	if !n.mfs.Writable() {
		return syscall.EROFS
	}
	childPath := path.Join(n.currentPath(), name)
	entry, err := n.mfs.Stat(ctx, childPath)
	if err != nil {
		return errnoFromError(err)
	}
	if !entry.IsDir {
		return syscall.ENOTDIR
	}
	if err := n.mfs.Remove(ctx, childPath); err != nil {
		return errnoFromError(err)
	}
	return 0
}

func (n *fuseNode) Rename(ctx context.Context, name string, newParent fs.InodeEmbedder, newName string, flags uint32) syscall.Errno {
	if flags != 0 {
		return syscall.EOPNOTSUPP
	}
	if !validChildName(name) || !validChildName(newName) {
		return syscall.EINVAL
	}
	if !n.mfs.Writable() {
		return syscall.EROFS
	}
	parent, ok := newParent.(*fuseNode)
	if !ok || parent == nil || parent.mfs != n.mfs {
		return syscall.EXDEV
	}
	oldPath := path.Join(n.currentPath(), name)
	newPath := path.Join(parent.currentPath(), newName)
	if err := n.mfs.Rename(ctx, oldPath, newPath); err != nil {
		return errnoFromError(err)
	}
	return 0
}

func (n *fuseNode) Setattr(ctx context.Context, f fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	size, hasSize := in.GetSize()
	if !hasSize {
		return 0
	}
	var wh *mountfs.WriteHandle
	owned := false
	if h, ok := f.(*fuseWriteHandle); ok && h != nil && h.wh != nil {
		wh = h.wh
	} else if active := n.writes.latest(n.currentPath()); active != nil && active.wh != nil {
		wh = active.wh
	} else {
		if !n.mfs.Writable() {
			return syscall.EROFS
		}
		opened, err := n.mfs.OpenWrite(ctx, n.currentPath(), mountfs.OpenWriteOptions{})
		if err != nil {
			return errnoFromError(err)
		}
		wh = opened
		owned = true
	}
	if err := wh.Truncate(ctx, int64(size)); err != nil {
		if owned {
			_ = wh.Discard()
		}
		return errnoFromError(err)
	}
	if owned {
		if err := wh.Close(ctx); err != nil {
			return errnoFromError(err)
		}
	}
	if entry, err := n.mfs.Stat(ctx, n.currentPath()); err == nil {
		fillFUSEAttr(&out.Attr, entry)
	}
	out.Attr.Size = uint64(wh.Size())
	return 0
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

type fuseWriteHandle struct {
	wh     *mountfs.WriteHandle
	writes *fuseOpenWrites
}

var (
	_ fs.FileReader   = (*fuseWriteHandle)(nil)
	_ fs.FileWriter   = (*fuseWriteHandle)(nil)
	_ fs.FileFlusher  = (*fuseWriteHandle)(nil)
	_ fs.FileFsyncer  = (*fuseWriteHandle)(nil)
	_ fs.FileReleaser = (*fuseWriteHandle)(nil)
)

func (h *fuseWriteHandle) Read(ctx context.Context, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	if h == nil || h.wh == nil {
		return nil, syscall.EBADF
	}
	data, err := h.wh.Read(ctx, off, len(dest))
	if err != nil {
		return nil, errnoFromError(err)
	}
	if len(data) == 0 {
		return fuse.ReadResultData(nil), 0
	}
	return fuse.ReadResultData(data), 0
}

func (h *fuseWriteHandle) Write(ctx context.Context, data []byte, off int64) (uint32, syscall.Errno) {
	if h == nil || h.wh == nil {
		return 0, syscall.EBADF
	}
	n, err := h.wh.WriteAt(ctx, data, off)
	if err != nil {
		return uint32(n), errnoFromError(err)
	}
	return uint32(n), 0
}

func (h *fuseWriteHandle) Flush(ctx context.Context) syscall.Errno {
	if h == nil || h.wh == nil {
		return syscall.EBADF
	}
	if err := h.wh.Flush(ctx); err != nil {
		return errnoFromError(err)
	}
	return 0
}

func (h *fuseWriteHandle) Fsync(ctx context.Context, _ uint32) syscall.Errno {
	return h.Flush(ctx)
}

func (h *fuseWriteHandle) Release(ctx context.Context) syscall.Errno {
	if h == nil || h.wh == nil {
		return 0
	}
	h.writes.remove(h)
	if err := h.wh.Close(ctx); err != nil {
		return errnoFromError(err)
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
	case errors.Is(err, mountfs.ErrNoSpace):
		return syscall.ENOSPC
	case errors.Is(err, mountfs.ErrNoStaging):
		return syscall.EROFS
	case errors.Is(err, mountfs.ErrConflict):
		return syscall.EEXIST
	case errors.Is(err, provider.ErrUnsupported):
		return syscall.EOPNOTSUPP
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, provider.ErrHostOffline):
		return syscall.EIO
	default:
		return syscall.EIO
	}
}
