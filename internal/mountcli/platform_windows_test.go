//go:build windows

package mountcli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/winfsp/cgofuse/fuse"
)

type winTestProvider struct{ online bool }

func (p *winTestProvider) HostID() provider.HostID { return "win-test" }
func (p *winTestProvider) DisplayName() string     { return "Win Test" }
func (p *winTestProvider) Kind() string            { return "daemon" }
func (p *winTestProvider) HomeDir() string         { return "/" }
func (p *winTestProvider) Online() bool            { return p.online }
func (p *winTestProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (p *winTestProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return []provider.Entry{{Name: "hello.txt", Path: "/hello.txt", Size: 5}}, nil
}
func (p *winTestProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	switch path {
	case "/":
		return provider.Entry{Path: "/", Name: "/", IsDir: true}, nil
	case "/hello.txt":
		return provider.Entry{Path: "/hello.txt", Name: "hello.txt", Size: 5, ModTime: time.Unix(1700000000, 0)}, nil
	default:
		return provider.Entry{}, os.ErrNotExist
	}
}
func (p *winTestProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return io.NopCloser(stringsReader("hello")), 5, nil
}
func (p *winTestProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrReadOnly
}
func (p *winTestProvider) Mkdir(context.Context, string) error          { return provider.ErrReadOnly }
func (p *winTestProvider) Rename(context.Context, string, string) error { return provider.ErrReadOnly }
func (p *winTestProvider) Copy(context.Context, string, string) error   { return provider.ErrReadOnly }
func (p *winTestProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrReadOnly
}
func (p *winTestProvider) DeletePermanent(context.Context, string) error { return provider.ErrReadOnly }

type stringReader struct{ s string }

func (r *stringReader) Read(p []byte) (int, error) {
	if r.s == "" {
		return 0, io.EOF
	}
	n := copy(p, r.s)
	r.s = r.s[n:]
	return n, nil
}

func stringsReader(s string) io.Reader { return &stringReader{s: s} }

func TestWindowsStatErrnoAndPathHelpers(t *testing.T) {
	var dir fuse.Stat_t
	fillWinStat(&dir, provider.Entry{IsDir: true}, false)
	if dir.Mode&fuse.S_IFDIR != fuse.S_IFDIR || dir.Mode&0o777 != 0o555 || dir.Nlink != 2 {
		t.Fatalf("read-only dir stat = %+v", dir)
	}
	fillWinStat(&dir, provider.Entry{IsDir: true}, true)
	if dir.Mode&fuse.S_IFDIR != fuse.S_IFDIR || dir.Mode&0o777 != 0o777 || dir.Nlink != 2 {
		t.Fatalf("writable dir stat = %+v", dir)
	}
	var file fuse.Stat_t
	fillWinStat(&file, provider.Entry{Size: 1025, ModTime: time.Unix(1700, 5)}, false)
	if file.Mode&fuse.S_IFREG != fuse.S_IFREG || file.Mode&0o777 != 0o444 || file.Size != 1025 || file.Blocks != 3 || file.Mtim.Sec != 1700 {
		t.Fatalf("read-only file stat = %+v", file)
	}
	fillWinStat(&file, provider.Entry{Size: 1025, ModTime: time.Unix(1700, 5)}, true)
	if file.Mode&fuse.S_IFREG != fuse.S_IFREG || file.Mode&0o777 != 0o666 || file.Size != 1025 || file.Blocks != 3 || file.Mtim.Sec != 1700 {
		t.Fatalf("writable file stat = %+v", file)
	}
	cases := []struct {
		err  error
		want int
	}{
		{os.ErrNotExist, fuse.ENOENT},
		{os.ErrPermission, fuse.EACCES},
		{mountfs.ErrNotDir, fuse.ENOTDIR},
		{mountfs.ErrIsDir, fuse.EISDIR},
		{mountfs.ErrInvalidPath, fuse.EINVAL},
		{provider.ErrReadOnly, fuse.EROFS},
		{provider.ErrUnsupported, fuse.ENOTSUP},
		{provider.ErrHostOffline, fuse.EIO},
		{provider.ErrConflict, fuse.EEXIST},
		{mountfs.ErrNoSpace, fuse.ENOSPC},
		{mountfs.ErrNoStaging, fuse.EROFS},
		{context.Canceled, fuse.EINTR},
		{context.DeadlineExceeded, fuse.ETIMEDOUT},
		{errors.New("other"), fuse.EIO},
	}
	for _, tc := range cases {
		if got := winFuseErrno(tc.err); got != tc.want {
			t.Errorf("winFuseErrno(%v) = %d, want %d", tc.err, got, tc.want)
		}
	}
	if winVirtualPath("") != "/" || winVirtualPath("\\hello.txt") != "/hello.txt" || winVirtualPath("/a/b") != "/a/b" {
		t.Fatalf("winVirtualPath mismatch: %q %q %q", winVirtualPath(""), winVirtualPath("\\hello.txt"), winVirtualPath("/a/b"))
	}
}

func TestWindowsFSReadOnlyOperations(t *testing.T) {
	mfs, err := mountfs.New(mountfs.Options{Provider: &winTestProvider{online: true}, Config: mountfs.DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	defer mfs.Close()
	wfs := newWindowsFS(mfs)
	wfs.Init()
	select {
	case <-wfs.mounted:
	default:
		t.Fatal("Init did not signal mounted")
	}
	var stat fuse.Stat_t
	if code := wfs.Getattr("/hello.txt", &stat, 0); code != 0 || stat.Size != 5 {
		t.Fatalf("getattr code=%d stat=%+v", code, stat)
	}
	var names []string
	if code := wfs.Readdir("/", func(name string, _ *fuse.Stat_t, _ int64) bool {
		names = append(names, name)
		return true
	}, 0, 0); code != 0 || len(names) != 1 || names[0] != "hello.txt" {
		t.Fatalf("readdir code=%d names=%v", code, names)
	}
	if code, _ := wfs.Opendir("/hello.txt"); code != -fuse.ENOTDIR {
		t.Fatalf("opendir file code = %d", code)
	}
	if code, _ := wfs.Open("/hello.txt", fuse.O_WRONLY); code != -fuse.EROFS {
		t.Fatalf("write open code = %d", code)
	}
	code, fh := wfs.Open("/hello.txt", fuse.O_RDONLY)
	if code != 0 || fh == 0 {
		t.Fatalf("open code=%d fh=%d", code, fh)
	}
	buf := make([]byte, 5)
	if n := wfs.Read("/hello.txt", buf, 0, fh); n != 5 || string(buf) != "hello" {
		t.Fatalf("read n=%d buf=%q", n, buf)
	}
	if code := wfs.Release("/hello.txt", fh); code != 0 {
		t.Fatalf("release code=%d", code)
	}
	var sf fuse.Statfs_t
	if code := wfs.Statfs("/", &sf); code != 0 || sf.Bsize != 4096 || sf.Namemax != 255 {
		t.Fatalf("statfs code=%d sf=%+v", code, sf)
	}
}

func TestPrepareWindowsMountpoint(t *testing.T) {
	base := t.TempDir()
	emptyDir := filepath.Join(base, "empty")
	if err := os.Mkdir(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	restore, err := prepareWindowsMountpoint(emptyDir)
	if err != nil {
		t.Fatalf("prepare empty dir: %v", err)
	}
	if _, err := os.Stat(emptyDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty dir should be removed, err=%v", err)
	}
	restore()
	if info, err := os.Stat(emptyDir); err != nil || !info.IsDir() {
		t.Fatalf("restore did not recreate mountpoint: %v, %v", info, err)
	}
	if _, err := prepareWindowsMountpoint(emptyDir); err != nil {
		t.Fatalf("prepare recreated empty dir: %v", err)
	}
	// The previous call removed emptyDir; prepare again removes it and returns restore.
	nonEmpty := filepath.Join(base, "nonempty")
	if err := os.Mkdir(nonEmpty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWindowsMountpoint(nonEmpty); err == nil || !strings.Contains(err.Error(), "must be empty") {
		t.Fatalf("non-empty mountpoint err = %v", err)
	}
	filePath := filepath.Join(base, "file")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareWindowsMountpoint(filePath); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("file mountpoint err = %v", err)
	}
	missing := filepath.Join(base, "missing")
	restore, err = prepareWindowsMountpoint(missing)
	if err != nil {
		t.Fatalf("missing mountpoint should be allowed for WinFsp: %v", err)
	}
	restore()
	if _, err := prepareWindowsMountpoint(" "); err == nil {
		t.Fatal("empty mountpoint should fail")
	}
}

type winWritableMemoryProvider struct {
	winTestProvider
	mu    sync.Mutex
	files map[string]string
}

func newWinWritableMemoryProvider() *winWritableMemoryProvider {
	return &winWritableMemoryProvider{
		winTestProvider: winTestProvider{online: true},
		files:           map[string]string{"/existing.txt": "old"},
	}
}

func (p *winWritableMemoryProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}

func (p *winWritableMemoryProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if path == "/" {
		return provider.Entry{Path: "/", Name: "/", IsDir: true}, nil
	}
	data, ok := p.files[path]
	if !ok {
		return provider.Entry{}, os.ErrNotExist
	}
	return provider.Entry{Path: path, Name: strings.TrimPrefix(path, "/"), Size: int64(len(data)), ModTime: time.Unix(1700000000, 0)}, nil
}

func (p *winWritableMemoryProvider) ListDir(_ context.Context, dir string) ([]provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if dir != "/" {
		return nil, os.ErrNotExist
	}
	out := make([]provider.Entry, 0, len(p.files))
	for path, data := range p.files {
		name := strings.TrimPrefix(path, "/")
		if strings.Contains(name, "/") {
			continue
		}
		out = append(out, provider.Entry{Path: path, Name: name, Size: int64(len(data)), ModTime: time.Unix(1700000000, 0)})
	}
	return out, nil
}

func (p *winWritableMemoryProvider) OpenRead(_ context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data, ok := p.files[path]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	start := int(r.Offset)
	if start < 0 {
		start = 0
	}
	if start > len(data) {
		start = len(data)
	}
	return io.NopCloser(bytes.NewReader([]byte(data[start:]))), int64(len(data)), nil
}

func (p *winWritableMemoryProvider) WriteFile(_ context.Context, path string, r io.Reader, _ time.Time) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.files[path] = string(data)
	p.mu.Unlock()
	return nil
}

func TestWindowsWritableStagedFileVisibility(t *testing.T) {
	prov := newWinWritableMemoryProvider()
	mfs, err := mountfs.New(mountfs.Options{Provider: prov, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer mfs.Close()
	wfs := newWindowsFS(mfs)
	var stat fuse.Stat_t
	if code := wfs.Getattr("/existing.txt", &stat, 0); code != 0 || stat.Mode&fuse.S_IFREG != fuse.S_IFREG || stat.Mode&0o777 != 0o666 {
		t.Fatalf("writable existing stat code=%d mode=%o", code, stat.Mode)
	}
	code, fh := wfs.Create("/created.txt", fuse.O_CREAT|fuse.O_EXCL|fuse.O_RDWR, 0o666)
	if code != 0 || fh == 0 {
		t.Fatalf("create staged file code=%d fh=%d", code, fh)
	}
	if code := wfs.Getattr("/created.txt", &stat, 0); code != 0 || stat.Mode&fuse.S_IFREG != fuse.S_IFREG || stat.Mode&0o777 != 0o666 {
		t.Fatalf("staged getattr code=%d mode=%o", code, stat.Mode)
	}
	var names []string
	if code := wfs.Readdir("/", func(name string, _ *fuse.Stat_t, _ int64) bool {
		names = append(names, name)
		return true
	}, 0, 0); code != 0 {
		t.Fatalf("readdir code=%d", code)
	}
	found := false
	for _, name := range names {
		if name == "created.txt" {
			found = true
		}
	}
	if !found {
		t.Fatalf("staged file not in readdir: %v", names)
	}
	if n := wfs.Write("/created.txt", []byte("new"), 0, fh); n != 3 {
		t.Fatalf("write staged file n=%d", n)
	}
	if code := wfs.Getattr("/created.txt", &stat, 0); code != 0 || stat.Size != 3 {
		t.Fatalf("staged size after write code=%d size=%d", code, stat.Size)
	}
	if code := wfs.Release("/created.txt", fh); code != 0 {
		t.Fatalf("release staged file code=%d", code)
	}
	prov.mu.Lock()
	data := prov.files["/created.txt"]
	prov.mu.Unlock()
	if data != "new" {
		t.Fatalf("provider created.txt = %q", data)
	}
}

func TestWindowsCreateOpenOptions(t *testing.T) {
	opts := windowsCreateOpenOptions(fuse.O_WRONLY | fuse.O_CREAT | fuse.O_TRUNC)
	if !opts.Create || opts.Exclusive || !opts.Truncate {
		t.Fatalf("create options = %+v", opts)
	}
	excl := windowsCreateOpenOptions(fuse.O_WRONLY | fuse.O_CREAT | fuse.O_EXCL)
	if !excl.Create || !excl.Exclusive {
		t.Fatalf("exclusive create options = %+v", excl)
	}
}
