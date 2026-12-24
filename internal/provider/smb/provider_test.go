package smb

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/hirochachacha/go-smb2"
)

func newTestProvider(t *testing.T) (*Provider, *fakeFS, *fakeFactory) {
	t.Helper()
	fs := newFakeFS()
	factory := newFakeFactory(fs)
	p := New(Config{HostID: "smb-test", Name: "Test SMB", Addr: "192.0.2.10", Share: "share", Username: "user", Password: "pass"})
	p.dial = factory.dial
	return p, fs, factory
}

func TestProviderMetadataAndCapabilities(t *testing.T) {
	p := New(Config{Name: "Office NAS", Addr: "192.168.1.10", Share: "team", Username: "u"})
	if got := p.HostID(); got != "smb-office-nas" {
		t.Fatalf("HostID = %q", got)
	}
	if p.Kind() != "smb" || p.DisplayName() != "Office NAS" || p.Badge() != "SMB" {
		t.Fatalf("unexpected metadata: kind=%q name=%q badge=%q", p.Kind(), p.DisplayName(), p.Badge())
	}
	if p.HomeDir() != "/" || p.Online() {
		t.Fatalf("HomeDir=%q Online=%v", p.HomeDir(), p.Online())
	}
	caps := p.Capabilities()
	if !caps.Readable || !caps.Writable {
		t.Fatalf("expected readable+writable, got %+v", caps)
	}
	if caps.Watchable || caps.Indexed || caps.NativeTags || caps.SafeMutations || caps.SystemSearch || caps.ResumableUpload || caps.ArchiveTransfer {
		t.Fatalf("unexpected optional capabilities: %+v", caps)
	}
	cfg := p.Config()
	if cfg.HostID != "smb-office-nas" || cfg.Share != "team" {
		t.Fatalf("Config() = %+v", cfg)
	}
	explicit := New(Config{HostID: "custom", Name: "N", Share: "s", Addr: "h"})
	if explicit.HostID() != "custom" {
		t.Fatalf("explicit HostID = %q", explicit.HostID())
	}
}

func TestListStatAndSymlinkSafety(t *testing.T) {
	p, fs, _ := newTestProvider(t)
	mod := time.Unix(1700000100, 0)
	fs.addDir("Docs", mod)
	fs.addFile("Docs/Readme.MD", []byte("hello"), mod)
	fs.addFile("alpha.txt", []byte("a"), mod)
	fs.addFile(".hidden", []byte("h"), mod)
	fs.addFile("target.txt", []byte("secret"), mod)
	fs.addSymlink("link", mod)

	entries, err := p.ListDir(context.Background(), "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("root entries = %d: %+v", len(entries), entries)
	}
	if !entries[0].IsDir || entries[0].Name != "Docs" || entries[0].Path != "/Docs" {
		t.Fatalf("dirs should sort first: %+v", entries[0])
	}
	var linkEntry *provider.Entry
	for i := range entries {
		if entries[i].Name == "link" {
			linkEntry = &entries[i]
		}
		if entries[i].Name == ".hidden" && !entries[i].IsHidden {
			t.Fatalf("dotfile should be hidden: %+v", entries[i])
		}
	}
	if linkEntry == nil || linkEntry.Symlink == "" || linkEntry.IsDir {
		t.Fatalf("symlink entry = %+v", linkEntry)
	}

	stat, err := p.Stat(context.Background(), "/docs\\readme.md")
	if err != nil {
		t.Fatal(err)
	}
	if stat.IsDir || stat.Size != 5 || stat.Ext != "md" || stat.MimeType != "text/markdown" {
		t.Fatalf("stat = %+v", stat)
	}
	if stat.Path != "/docs/readme.md" || !stat.ModTime.Equal(mod) {
		t.Fatalf("stat path/mod = %+v", stat)
	}
	linkStat, err := p.Stat(context.Background(), "/link")
	if err != nil {
		t.Fatal(err)
	}
	if linkStat.Symlink == "" || linkStat.IsDir {
		t.Fatalf("link stat = %+v", linkStat)
	}
	if _, _, err := p.OpenRead(context.Background(), "/link", provider.ReadRange{}); !errors.Is(err, ErrSymlinkTraversal) {
		t.Fatalf("OpenRead symlink error = %v, want ErrSymlinkTraversal", err)
	}
	if _, err := p.ListDir(context.Background(), "/link"); !errors.Is(err, ErrSymlinkTraversal) {
		t.Fatalf("ListDir symlink error = %v, want ErrSymlinkTraversal", err)
	}
	if err := p.WriteFile(context.Background(), "/link", strings.NewReader("x"), time.Time{}); !errors.Is(err, ErrSymlinkTraversal) {
		t.Fatalf("WriteFile symlink error = %v, want ErrSymlinkTraversal", err)
	}
	if _, err := p.Stat(context.Background(), "/missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing stat error = %v", err)
	}
	if _, err := p.ListDir(context.Background(), "/../target"); !errors.Is(err, ErrPathEscape) {
		t.Fatalf("traversal error = %v, want ErrPathEscape", err)
	}
	if err := p.DeletePermanent(context.Background(), "/link"); err != nil {
		t.Fatalf("delete symlink: %v", err)
	}
	if _, ok := fs.get("link"); ok {
		t.Fatal("symlink should be deleted")
	}
	if _, ok := fs.get("target.txt"); !ok {
		t.Fatal("symlink deletion must not delete its target")
	}
}

func TestReadWriteRangeAndConflict(t *testing.T) {
	p, _, _ := newTestProvider(t)
	ctx := context.Background()
	if err := p.Mkdir(ctx, "/work/sub"); err != nil {
		t.Fatal(err)
	}
	file := "/work/sub/a.txt"
	if err := p.WriteFile(ctx, file, strings.NewReader("abcdef"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	rc, size, err := p.OpenRead(ctx, file, provider.ReadRange{})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if size != 6 || string(data) != "abcdef" {
		t.Fatalf("read size=%d data=%q", size, data)
	}
	rc, _, err = p.OpenRead(ctx, file, provider.ReadRange{Offset: 2, Length: 3})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(rc)
	_ = rc.Close()
	if string(data) != "cde" {
		t.Fatalf("range data = %q", data)
	}
	rc, _, err = p.OpenRead(ctx, file, provider.ReadRange{Offset: 4})
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(rc)
	_ = rc.Close()
	if string(data) != "ef" {
		t.Fatalf("offset-to-eof data = %q", data)
	}
	if _, _, err := p.OpenRead(ctx, "/work", provider.ReadRange{}); !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("open dir error = %v, want EISDIR", err)
	}

	stat, err := p.Stat(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteFile(ctx, file, strings.NewReader("new"), stat.ModTime.Add(time.Second)); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("stale write error = %v, want ErrConflict", err)
	}
	if err := p.WriteFile(ctx, file, strings.NewReader("new"), stat.ModTime); err != nil {
		t.Fatalf("matching mtime write: %v", err)
	}
	stat2, _ := p.Stat(ctx, file)
	if stat2.Size != 3 {
		t.Fatalf("size after overwrite = %d", stat2.Size)
	}
	if err := p.WriteFile(ctx, "/auto/new/file.txt", strings.NewReader("nested"), time.Time{}); err != nil {
		t.Fatalf("write nested: %v", err)
	}
	if err := p.WriteFile(ctx, "/new-missing.txt", strings.NewReader("created"), time.Unix(123, 0)); err != nil {
		t.Fatalf("write with expected mtime for missing file: %v", err)
	}
}

func TestMkdirRenameCopyDelete(t *testing.T) {
	p, fs, _ := newTestProvider(t)
	ctx := context.Background()
	if err := p.Mkdir(ctx, "/a\\b\\c"); err != nil {
		t.Fatal(err)
	}
	if err := p.Mkdir(ctx, "/a/b"); err != nil {
		t.Fatalf("Mkdir existing dir should be idempotent: %v", err)
	}
	fs.addFile("a/file", []byte("data"), time.Unix(1700000200, 0))
	if err := p.Mkdir(ctx, "/a/file/sub"); !errors.Is(err, provider.ErrConflict) || !errors.Is(err, os.ErrExist) {
		t.Fatalf("Mkdir over file error = %v", err)
	}
	fs.addSymlink("a/sl", time.Unix(1700000200, 0))
	if err := p.Mkdir(ctx, "/a/sl/sub"); !errors.Is(err, ErrSymlinkTraversal) {
		t.Fatalf("Mkdir through symlink error = %v", err)
	}

	if err := p.Rename(ctx, "/a/file", "/a/renamed"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Stat(ctx, "/a/file"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old stat error = %v", err)
	}
	if err := p.Rename(ctx, "/a/renamed", "/a/renamed"); err != nil {
		t.Fatalf("same-path rename: %v", err)
	}
	if err := p.Rename(ctx, "/a/missing", "/a/missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("same-path missing rename error = %v", err)
	}
	fs.addFile("a/other", []byte("other"), time.Unix(1700000200, 0))
	if err := p.Rename(ctx, "/a/renamed", "/a/other"); !errors.Is(err, provider.ErrConflict) || !errors.Is(err, os.ErrExist) {
		t.Fatalf("rename over existing error = %v", err)
	}
	if err := p.Rename(ctx, "/a/renamed", "/a/renamed/inside"); err == nil {
		t.Fatal("rename into itself should fail")
	}
	if err := p.Rename(ctx, "/a/renamed", "/a/RENAMED"); err != nil {
		t.Fatalf("case-only rename: %v", err)
	}
	stat, err := p.Stat(ctx, "/a/RENAMED")
	if err != nil || stat.Name != "RENAMED" {
		t.Fatalf("case-only rename stat=%+v err=%v", stat, err)
	}
	if err := p.Rename(ctx, "/a/missing", "/a/new"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rename missing error = %v", err)
	}

	if err := p.Copy(ctx, "/a/RENAMED", "/copy.txt"); err != nil {
		t.Fatal(err)
	}
	rc, _, err := p.OpenRead(ctx, "/copy.txt", provider.ReadRange{})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(data) != "data" {
		t.Fatalf("copy content = %q", data)
	}
	if err := p.Copy(ctx, "/a/RENAMED", "/copy.txt"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("copy onto existing error = %v", err)
	}
	if err := p.Copy(ctx, "/a/RENAMED", "/a/RENAMED"); err == nil {
		t.Fatal("copy same path should fail")
	}
	if err := p.Copy(ctx, "/a", "/a/inside"); err == nil {
		t.Fatal("copy into itself should fail")
	}
	fs.addDir("tree/child", time.Unix(1700000300, 0))
	fs.addFile("tree/root.txt", []byte("r"), time.Unix(1700000300, 0))
	fs.addFile("tree/child/deep.txt", []byte("d"), time.Unix(1700000300, 0))
	fs.addSymlink("tree/link", time.Unix(1700000300, 0))
	if err := p.Copy(ctx, "/tree", "/tree-copy"); !errors.Is(err, ErrSymlinkTraversal) {
		t.Fatalf("copy tree with symlink error = %v", err)
	}
	if err := p.DeletePermanent(ctx, "/tree-copy"); err != nil {
		t.Fatal(err)
	}
	if err := p.DeletePermanent(ctx, "/tree/link"); err != nil {
		t.Fatal(err)
	}
	if err := p.Copy(ctx, "/tree", "/tree-copy"); err != nil {
		t.Fatalf("copy tree: %v", err)
	}
	if stat, err := p.Stat(ctx, "/tree-copy/child/deep.txt"); err != nil || stat.Size != 1 {
		t.Fatalf("copied deep stat=%+v err=%v", stat, err)
	}
	if err := p.Copy(ctx, "/tree", "/tree-copy"); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("copy dir merge over existing files error = %v, want ErrConflict", err)
	}

	if err := p.DeletePermanent(ctx, "/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Stat(ctx, "/a"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted dir stat error = %v", err)
	}
	if err := p.DeletePermanent(ctx, "/does-not-exist"); err != nil {
		t.Fatalf("DeletePermanent missing should be nil: %v", err)
	}
	if err := p.DeletePermanent(ctx, "/"); err == nil {
		t.Fatal("DeletePermanent root should fail")
	}
	if err := p.Rename(ctx, "/", "/x"); err == nil {
		t.Fatal("Rename root should fail")
	}
	if err := p.Copy(ctx, "/", "/x"); err == nil {
		t.Fatal("Copy root should fail")
	}
}

func TestMoveToTrash(t *testing.T) {
	p, fs, _ := newTestProvider(t)
	ctx := context.Background()
	fs.addFile("note.txt", []byte("hello"), time.Unix(1700000500, 0))

	if _, err := p.MoveToTrash(ctx, "/"); err == nil {
		t.Fatal("trashing root should fail")
	}
	if _, err := p.MoveToTrash(ctx, "/missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trash missing error = %v", err)
	}
	trashed, err := p.MoveToTrash(ctx, "/note.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(trashed, "/.sonar-trash/note.txt_") {
		t.Fatalf("trashed path = %q", trashed)
	}
	if _, ok := fs.get("note.txt"); ok {
		t.Fatal("source should be gone after trash")
	}
	if _, err := p.Stat(ctx, trashed); err != nil {
		t.Fatalf("trashed stat: %v", err)
	}
	entries, err := p.ListDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != trashDirName || !entries[0].IsDir || !entries[0].IsHidden {
		t.Fatalf("root entries after trash = %+v", entries)
	}
	if _, err := p.MoveToTrash(ctx, trashed); err == nil {
		t.Fatal("trashing item already in trash should fail")
	}
	if err := p.DeletePermanent(ctx, trashed); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Stat(ctx, trashed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trashed delete stat error = %v", err)
	}

	// A file blocking the trash directory makes trash unavailable.
	fs2 := newFakeFS()
	factory2 := newFakeFactory(fs2)
	p2 := New(Config{HostID: "smb-test2", Addr: "192.0.2.10", Share: "share", Username: "u"})
	p2.dial = factory2.dial
	fs2.addFile(trashDirName, []byte("block"), time.Unix(1700000500, 0))
	fs2.addFile("a.txt", []byte("a"), time.Unix(1700000500, 0))
	if _, err := p2.MoveToTrash(ctx, "/a.txt"); !errors.Is(err, provider.ErrTrashUnavailable) {
		t.Fatalf("blocked trash error = %v, want ErrTrashUnavailable", err)
	}
}

func TestTrashUnavailableOnReadOnlyMkdir(t *testing.T) {
	p, fs, factory := newTestProvider(t)
	ctx := context.Background()
	fs.addFile("a.txt", []byte("a"), time.Unix(1700000500, 0))
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	factory.last().setErr("mkdir", &smb2.ResponseError{Code: statusMediaWriteProtected})
	_, err := p.MoveToTrash(ctx, "/a.txt")
	if !errors.Is(err, provider.ErrTrashUnavailable) || !errors.Is(err, provider.ErrReadOnly) {
		t.Fatalf("read-only trash error = %v", err)
	}
}

func TestProviderErrorMappingAndInvalidation(t *testing.T) {
	p, fs, factory := newTestProvider(t)
	ctx := context.Background()
	fs.addFile("a.txt", []byte("a"), time.Unix(1700000500, 0))
	if _, err := p.ListDir(ctx, "/"); err != nil {
		t.Fatal(err)
	}
	client := factory.last()

	client.setErr("readdir", &smb2.ResponseError{Code: statusAccessDenied})
	if _, err := p.ListDir(ctx, "/"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("access denied error = %v", err)
	}
	if !p.Online() {
		t.Fatal("permission denial should keep session online")
	}

	client.setErr("readdir", &smb2.ResponseError{Code: statusLogonFailure})
	if _, err := p.ListDir(ctx, "/"); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("auth error = %v", err)
	}
	if p.Online() || !client.isClosed() {
		t.Fatalf("auth failure should invalidate session: online=%v closed=%v", p.Online(), client.isClosed())
	}
}

func TestConnectFailuresAndReconnect(t *testing.T) {
	ctx := context.Background()
	fs := newFakeFS()
	fs.addFile("a.txt", []byte("a"), time.Unix(1700000500, 0))
	factory := newFakeFactory(fs)
	p := New(Config{HostID: "smb-test", Addr: "192.0.2.10", Share: "share", Username: "u"})
	p.dial = factory.dial

	factory.dialErr = &smb2.ResponseError{Code: statusLogonFailure}
	if err := p.Connect(ctx); !errors.Is(err, provider.ErrHostAccessDenied) {
		t.Fatalf("auth connect error = %v", err)
	}
	if p.Online() {
		t.Fatal("failed auth should leave provider offline")
	}

	factory.dialErr = &smb2.TransportError{Err: io.EOF}
	if err := p.Connect(ctx); !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("offline connect error = %v", err)
	}

	factory.dialErr = &net.OpError{Op: "dial", Net: "tcp", Err: net.ErrClosed}
	if err := p.Connect(ctx); !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("net connect error = %v", err)
	}

	// Cancelled context must not dial.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	dialsBefore := factory.dials
	if _, err := p.Stat(canceled, "/a.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled stat error = %v", err)
	}
	if factory.dials != dialsBefore {
		t.Fatal("canceled request should not dial")
	}

	factory.dialErr = nil
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	connectedDials := factory.dials
	if !p.Online() {
		t.Fatal("provider should be online after connect")
	}
	first := factory.last()
	first.setErr("lstat", &smb2.TransportError{Err: io.EOF})
	if _, err := p.Stat(ctx, "/a.txt"); !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("disconnect stat error = %v", err)
	}
	if p.Online() || !first.isClosed() {
		t.Fatalf("disconnect should drop session: online=%v closed=%v", p.Online(), first.isClosed())
	}
	// Lazy reconnect on the next operation.
	if _, err := p.Stat(ctx, "/a.txt"); err != nil {
		t.Fatalf("reconnect stat: %v", err)
	}
	if !p.Online() || factory.dials != connectedDials+1 {
		t.Fatalf("reconnect online=%v dials=%d want %d", p.Online(), factory.dials, connectedDials+1)
	}
	second := factory.last()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p.Online() || !second.isClosed() {
		t.Fatalf("Close online=%v closed=%v", p.Online(), second.isClosed())
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := p.Stat(ctx, "/a.txt"); err != nil {
		t.Fatalf("reconnect after Close: %v", err)
	}
}

func TestConnectValidatesConfigAndContext(t *testing.T) {
	ctx := context.Background()
	fs := newFakeFS()
	factory := newFakeFactory(fs)
	p := New(Config{Addr: "server", Username: "u"}) // missing share
	p.dial = factory.dial
	if err := p.Connect(ctx); err == nil {
		t.Fatal("expected config validation error")
	}
	if factory.dials != 0 || p.Online() {
		t.Fatalf("invalid config should not dial: dials=%d online=%v", factory.dials, p.Online())
	}

	ctx2, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
	defer cancel()
	if err := p.Connect(ctx2); err == nil {
		t.Fatal("expected error for missing share")
	}
}
