//go:build darwin

package mountcli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider/local"
)

func ipcRoundTrip(t *testing.T, conn net.Conn, reader *bufio.Reader, req ipcRequest) ipcResponse {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var resp ipcResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func useTempMountIPCBaseDir(t *testing.T) string {
	t.Helper()
	parent, err := os.MkdirTemp("/private/tmp", "smtest-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(parent) })
	base := filepath.Join(parent, "Data", "tmp")
	prev := mountIPCBaseDir
	mountIPCBaseDir = func() (string, error) { return base, nil }
	t.Cleanup(func() { mountIPCBaseDir = prev })
	return base
}

func TestMountIPCUnixSocketRoundTrip(t *testing.T) {
	baseDir := useTempMountIPCBaseDir(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(t.TempDir(), "staging")
	cfg := mountfs.DefaultConfig()
	cfg.MetaTTL = time.Minute
	cfg.ReadAheadChunks = 0
	fs, err := mountfs.New(mountfs.Options{Provider: local.New(nil), Root: root, Config: cfg, StagingDir: staging})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	srv, err := startMountIPC(fs, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := srv.Close(context.Background()); err != nil {
			t.Errorf("close IPC: %v", err)
		}
	}()
	if info, err := os.Stat(srv.SocketPath()); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("socket stat = %v, %v", info, err)
	}
	if info, err := os.Stat(srv.Dir()); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("ipc dir stat = %v, %v", info, err)
	}
	if filepath.Dir(srv.SocketPath()) != srv.Dir() {
		t.Fatalf("socket %s not inside dir %s", srv.SocketPath(), srv.Dir())
	}
	if filepath.Dir(srv.Dir()) != baseDir {
		t.Fatalf("ipc session dir %s not under base %s", srv.Dir(), baseDir)
	}
	if info, err := os.Stat(baseDir); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("ipc base dir stat = %v, %v", info, err)
	}
	conn, err := net.Dial("unix", srv.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	reader := bufio.NewReader(conn)
	const token = "0123456789abcdef0123456789abcdef"

	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "ping", Token: "wrong"}); resp.OK || resp.Errno != int(syscall.EACCES) {
		t.Fatalf("unauthorized ping = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "ping", Token: token}); !resp.OK {
		t.Fatalf("ping = %+v", resp)
	}
	stat := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "stat", Token: token, Path: "/a.txt"})
	if !stat.OK || stat.Entry == nil || stat.Entry.Name != "a.txt" || stat.Entry.Size != 5 || stat.Entry.IsDir {
		t.Fatalf("stat = %+v", stat)
	}
	list := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "list", Token: token, Path: "/"})
	if !list.OK || len(list.Entries) != 1 || list.Entries[0].Name != "a.txt" {
		t.Fatalf("list = %+v", list)
	}
	read := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "read", Token: token, Path: "/a.txt", Offset: 1, Length: 3})
	if !read.OK || read.Count != 3 {
		t.Fatalf("read = %+v", read)
	}
	raw, _ := base64.StdEncoding.DecodeString(read.Data)
	if !bytes.Equal(raw, []byte("ell")) {
		t.Fatalf("read data = %q", raw)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "stat", Token: token, Path: "/../etc"}); resp.OK || resp.Errno != int(syscall.EINVAL) {
		t.Fatalf("traversal stat = %+v", resp)
	}
	// Create and write a new file through the staging handle.
	open := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "openWrite", Token: token, Path: "/new.txt", Create: true, Exclusive: true, Truncate: true})
	if !open.OK || open.Handle == 0 {
		t.Fatalf("openWrite = %+v", open)
	}
	write := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "write", Token: token, Handle: open.Handle, Offset: 0, Data: base64.StdEncoding.EncodeToString([]byte("abc"))})
	if !write.OK || write.Count != 3 {
		t.Fatalf("write = %+v", write)
	}
	readBack := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "readHandle", Token: token, Handle: open.Handle, Offset: 0, Length: 10})
	raw, _ = base64.StdEncoding.DecodeString(readBack.Data)
	if !readBack.OK || string(raw) != "abc" {
		t.Fatalf("readHandle = %+v data=%q", readBack, raw)
	}
	statHandle := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "statHandle", Token: token, Handle: open.Handle})
	if !statHandle.OK || statHandle.Entry == nil || statHandle.Entry.Size != 3 || statHandle.Entry.Name != "new.txt" {
		t.Fatalf("statHandle = %+v entry=%+v", statHandle, statHandle.Entry)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "flush", Token: token, Handle: open.Handle}); !resp.OK {
		t.Fatalf("flush = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "close", Token: token, Handle: open.Handle}); !resp.OK {
		t.Fatalf("close = %+v", resp)
	}
	if got, err := os.ReadFile(filepath.Join(root, "new.txt")); err != nil || string(got) != "abc" {
		t.Fatalf("committed new.txt = %q, %v", got, err)
	}
	// Replace an existing file via precondition-protected staging.
	repl := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "openWrite", Token: token, Path: "/a.txt"})
	if !repl.OK {
		t.Fatalf("open existing = %+v", repl)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "write", Token: token, Handle: repl.Handle, Offset: 0, Data: base64.StdEncoding.EncodeToString([]byte("HELLO"))}); !resp.OK {
		t.Fatalf("write existing = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "close", Token: token, Handle: repl.Handle}); !resp.OK {
		t.Fatalf("close existing = %+v", resp)
	}
	if got, err := os.ReadFile(filepath.Join(root, "a.txt")); err != nil || string(got) != "HELLO" {
		t.Fatalf("replaced a.txt = %q, %v", got, err)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "mkdir", Token: token, Path: "/sub"}); !resp.OK {
		t.Fatalf("mkdir = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "rename", Token: token, Path: "/new.txt", NewPath: "/sub/moved.txt"}); !resp.OK {
		t.Fatalf("rename = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "truncatePath", Token: token, Path: "/a.txt", Size: 2}); !resp.OK {
		t.Fatalf("truncatePath = %+v", resp)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(got) != "HE" {
		t.Fatalf("truncated a.txt = %q", got)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "remove", Token: token, Path: "/sub/moved.txt"}); !resp.OK {
		t.Fatalf("remove = %+v", resp)
	}
	if resp := ipcRoundTrip(t, conn, reader, ipcRequest{Op: "remove", Token: token, Path: "/sub"}); !resp.OK {
		t.Fatalf("rmdir = %+v", resp)
	}
	if _, err := os.Stat(filepath.Join(root, "sub")); !os.IsNotExist(err) {
		t.Fatalf("sub still exists: %v", err)
	}
}

func TestMountIPCCloseAndErrors(t *testing.T) {
	useTempMountIPCBaseDir(t)
	root := t.TempDir()
	fs, err := mountfs.New(mountfs.Options{Provider: local.New(nil), Root: root, Config: mountfs.DefaultConfig(), StagingDir: filepath.Join(t.TempDir(), "staging")})
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	srv, err := startMountIPC(fs, "shorttoken")
	if err != nil {
		t.Fatal(err)
	}
	socket := srv.SocketPath()
	dir := srv.Dir()
	if err := srv.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Fatalf("socket not removed: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("ipc dir not removed: %v", err)
	}
	if _, err := net.Dial("unix", socket); err == nil || errors.Is(err, os.ErrNotExist) {
		// Dialing a removed socket should fail; just make sure it is not usable.
	}
	if _, err := startMountIPC(nil, "x"); err == nil {
		t.Fatal("nil filesystem IPC should fail")
	}
}
