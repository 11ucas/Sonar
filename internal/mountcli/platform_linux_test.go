//go:build linux

package mountcli

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type linuxTestProvider struct {
	online bool
}

func (p *linuxTestProvider) HostID() provider.HostID { return "linux-test" }
func (p *linuxTestProvider) DisplayName() string     { return "Linux Test" }
func (p *linuxTestProvider) Kind() string            { return "daemon" }
func (p *linuxTestProvider) HomeDir() string         { return "/" }
func (p *linuxTestProvider) Online() bool            { return p.online }
func (p *linuxTestProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (p *linuxTestProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return []provider.Entry{
		{Name: "hello.txt", Path: "/hello.txt", Size: 5},
		{Name: "sub", Path: "/sub", IsDir: true},
	}, nil
}
func (p *linuxTestProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	switch path {
	case "/":
		return provider.Entry{Path: "/", Name: "/", IsDir: true}, nil
	case "/hello.txt":
		return provider.Entry{Path: "/hello.txt", Name: "hello.txt", Size: 5, ModTime: time.Unix(1700000000, 0)}, nil
	case "/sub":
		return provider.Entry{Path: "/sub", Name: "sub", IsDir: true}, nil
	default:
		return provider.Entry{}, os.ErrNotExist
	}
}
func (p *linuxTestProvider) OpenRead(_ context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if path != "/hello.txt" {
		return nil, 0, os.ErrNotExist
	}
	data := []byte("hello")
	if r.Offset > 5 {
		r.Offset = 5
	}
	end := int64(len(data))
	if r.Length > 0 && r.Offset+r.Length < end {
		end = r.Offset + r.Length
	}
	return io.NopCloser(strings.NewReader(string(data[r.Offset:end]))), int64(len(data)), nil
}
func (p *linuxTestProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrReadOnly
}
func (p *linuxTestProvider) Mkdir(context.Context, string) error { return provider.ErrReadOnly }
func (p *linuxTestProvider) Rename(context.Context, string, string) error {
	return provider.ErrReadOnly
}
func (p *linuxTestProvider) Copy(context.Context, string, string) error { return provider.ErrReadOnly }
func (p *linuxTestProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrReadOnly
}
func (p *linuxTestProvider) DeletePermanent(context.Context, string) error {
	return provider.ErrReadOnly
}

func TestLinuxFUSEAttrErrnoAndUnmountArgs(t *testing.T) {
	var dirAttr fuse.Attr
	fillFUSEAttr(&dirAttr, provider.Entry{IsDir: true})
	if dirAttr.Mode&syscall.S_IFMT != syscall.S_IFDIR || dirAttr.Mode&0o777 != 0o555 || dirAttr.Nlink != 2 {
		t.Fatalf("dir attr = %+v", dirAttr)
	}
	var fileAttr fuse.Attr
	fillFUSEAttr(&fileAttr, provider.Entry{Size: 1025, ModTime: time.Unix(1700, 5)})
	if fileAttr.Mode&syscall.S_IFMT != syscall.S_IFREG || fileAttr.Mode&0o777 != 0o444 || fileAttr.Size != 1025 || fileAttr.Blocks != 3 || fileAttr.Mtime != 1700 || fileAttr.Mtimensec != 5 {
		t.Fatalf("file attr = %+v", fileAttr)
	}
	if got := fuseInodeNumber("/a"); got == 0 || got == 1 || got != fuseInodeNumber("/a") {
		t.Fatalf("inode = %d", got)
	}
	cases := []struct {
		err  error
		want syscall.Errno
	}{
		{os.ErrNotExist, syscall.ENOENT},
		{os.ErrPermission, syscall.EACCES},
		{mountfs.ErrNotDir, syscall.ENOTDIR},
		{mountfs.ErrIsDir, syscall.EISDIR},
		{mountfs.ErrInvalidPath, syscall.EINVAL},
		{provider.ErrReadOnly, syscall.EROFS},
		{provider.ErrUnsupported, syscall.EOPNOTSUPP},
		{mountfs.ErrNoSpace, syscall.ENOSPC},
		{mountfs.ErrNoStaging, syscall.EROFS},
		{mountfs.ErrConflict, syscall.EEXIST},
		{provider.ErrHostOffline, syscall.EIO},
		{context.Canceled, syscall.EINTR},
		{context.DeadlineExceeded, syscall.ETIMEDOUT},
		{errors.New("other"), syscall.EIO},
	}
	for _, tc := range cases {
		if got := errnoFromError(tc.err); got != tc.want {
			t.Errorf("errnoFromError(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
	if got := buildFUSEUnmountArgs("/mnt/x", false); len(got) != 2 || got[0] != "-u" || got[1] != "/mnt/x" {
		t.Fatalf("unmount args = %v", got)
	}
	if got := buildFUSEUnmountArgs("/mnt/x", true); len(got) != 3 || got[1] != "-z" {
		t.Fatalf("force unmount args = %v", got)
	}
}

func TestLinuxFUSENodeReadOnlyOperations(t *testing.T) {
	mfs, err := mountfs.New(mountfs.Options{Provider: &linuxTestProvider{online: true}, Config: mountfs.DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	defer mfs.Close()
	ctx := context.Background()
	root := &fuseNode{mfs: mfs, path: "/"}
	var attr fuse.AttrOut
	if errno := root.Getattr(ctx, nil, &attr); errno != 0 || attr.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		t.Fatalf("root getattr errno=%v attr=%+v", errno, attr)
	}
	stream, errno := root.Readdir(ctx)
	if errno != 0 {
		t.Fatalf("readdir errno=%v", errno)
	}
	var names []string
	for stream.HasNext() {
		ent, e := stream.Next()
		if e != 0 {
			t.Fatalf("next errno=%v", e)
		}
		names = append(names, ent.Name)
	}
	stream.Close()
	if len(names) != 2 || names[0] != "hello.txt" || names[1] != "sub" {
		t.Fatalf("names = %v", names)
	}
	if errno := root.Opendir(ctx); errno != 0 {
		t.Fatalf("opendir errno=%v", errno)
	}
	var sf fuse.StatfsOut
	if errno := root.Statfs(ctx, &sf); errno != 0 || sf.NameLen != 255 || sf.Bsize != 4096 {
		t.Fatalf("statfs errno=%v out=%+v", errno, sf)
	}
	fileNode := &fuseNode{mfs: mfs, path: "/hello.txt"}
	if _, _, errno := fileNode.Open(ctx, syscall.O_WRONLY); errno != syscall.EROFS {
		t.Fatalf("write open errno = %v, want EROFS", errno)
	}
	fh, _, errno := fileNode.Open(ctx, syscall.O_RDONLY)
	if errno != 0 || fh == nil {
		t.Fatalf("read open errno=%v fh=%v", errno, fh)
	}
	result, errno := fh.(*fuseFileHandle).Read(ctx, make([]byte, 5), 0)
	if errno != 0 {
		t.Fatalf("read errno=%v", errno)
	}
	data, status := result.Bytes(make([]byte, 5))
	if status != fuse.OK || string(data) != "hello" {
		t.Fatalf("read data=%q status=%v", data, status)
	}
	if errno := fh.(*fuseFileHandle).Release(ctx); errno != 0 {
		t.Fatalf("release errno=%v", errno)
	}
}
