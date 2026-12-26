//go:build darwin

package mountcli

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
)

type ipcRequest struct {
	Op        string `json:"op"`
	Token     string `json:"token,omitempty"`
	Path      string `json:"path,omitempty"`
	NewPath   string `json:"newPath,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
	Length    int    `json:"length,omitempty"`
	Data      string `json:"data,omitempty"`
	Handle    uint64 `json:"handle,omitempty"`
	Size      int64  `json:"size,omitempty"`
	Create    bool   `json:"create,omitempty"`
	Exclusive bool   `json:"exclusive,omitempty"`
	Truncate  bool   `json:"truncate,omitempty"`
}

type ipcEntry struct {
	Name        string `json:"name"`
	IsDir       bool   `json:"isDir"`
	Size        int64  `json:"size"`
	ModTime     int64  `json:"modTime"`
	ModTimeNsec int64  `json:"modTimeNsec"`
}

type ipcResponse struct {
	OK      bool       `json:"ok"`
	Entry   *ipcEntry  `json:"entry,omitempty"`
	Entries []ipcEntry `json:"entries,omitempty"`
	Data    string     `json:"data,omitempty"`
	Handle  uint64     `json:"handle,omitempty"`
	Count   int        `json:"count,omitempty"`
	Errno   int        `json:"errno,omitempty"`
	Error   string     `json:"error,omitempty"`
}

func ipcEntryFromProvider(entry provider.Entry) ipcEntry {
	return ipcEntry{
		Name: entry.Name, IsDir: entry.IsDir, Size: entry.Size,
		ModTime: entry.ModTime.Unix(), ModTimeNsec: int64(entry.ModTime.Nanosecond()),
	}
}

func ipcErrno(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, context.Canceled) {
		return int(syscall.EINTR)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return int(syscall.ETIMEDOUT)
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return int(errno)
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return int(syscall.ENOENT)
	case errors.Is(err, os.ErrPermission), errors.Is(err, provider.ErrHostAccessDenied):
		return int(syscall.EACCES)
	case errors.Is(err, mountfs.ErrNotDir):
		return int(syscall.ENOTDIR)
	case errors.Is(err, mountfs.ErrIsDir):
		return int(syscall.EISDIR)
	case errors.Is(err, mountfs.ErrInvalidPath):
		return int(syscall.EINVAL)
	case errors.Is(err, provider.ErrReadOnly):
		return int(syscall.EROFS)
	case errors.Is(err, mountfs.ErrNoSpace):
		return int(syscall.ENOSPC)
	case errors.Is(err, mountfs.ErrNoStaging):
		return int(syscall.EROFS)
	case errors.Is(err, mountfs.ErrConflict):
		return int(syscall.EEXIST)
	case errors.Is(err, provider.ErrUnsupported):
		return int(syscall.EOPNOTSUPP)
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, provider.ErrHostOffline):
		return int(syscall.EIO)
	default:
		return int(syscall.EIO)
	}
}

func ipcFailure(err error) ipcResponse {
	return ipcResponse{OK: false, Errno: ipcErrno(err), Error: err.Error()}
}

type mountIPC struct {
	fs         *mountfs.FS
	token      string
	dir        string
	socketPath string
	ln         net.Listener

	mu          sync.Mutex
	writeHandle map[uint64]*mountfs.WriteHandle
	nextHandle  uint64

	done      chan struct{}
	closeOnce sync.Once
}

// mountIPCBaseDir is overridden by tests to avoid touching the real FSKit
// sandbox container.
var mountIPCBaseDir = darwinFSKitIPCBaseDir

// darwinFSKitIPCBaseDir returns the only shared directory where the sandboxed
// FSKit app extension can connect to a Unix socket: its application container.
// The host app is not sandboxed and creates the container directory before the
// extension launches; containermanagerd adopts it on first extension launch.
func darwinFSKitIPCBaseDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("mount IPC home directory: %w", err)
	}
	return filepath.Join(home, "Library", "Containers", mountdep.FSKitExtensionBundleID, "Data", "tmp"), nil
}

func startMountIPC(fs *mountfs.FS, token string) (*mountIPC, error) {
	if fs == nil {
		return nil, errors.New("mount IPC: filesystem core is nil")
	}
	if token == "" {
		return nil, errors.New("mount IPC: session token is required")
	}
	baseDir, err := mountIPCBaseDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(baseDir, 0o700); err != nil {
		return nil, fmt.Errorf("mount IPC create base directory: %w", err)
	}
	dir, err := os.MkdirTemp(baseDir, "sm-")
	if err != nil {
		return nil, fmt.Errorf("mount IPC create session directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("mount IPC directory permissions: %w", err)
	}
	// Keep the socket name short: sockaddr_un.sun_path is only 104 bytes on
	// macOS and the sandbox container path already consumes most of it.
	socketPath := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("mount IPC listen: %w", err)
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("mount IPC permissions: %w", err)
	}
	s := &mountIPC{
		fs: fs, token: token, dir: dir, socketPath: socketPath, ln: ln,
		writeHandle: make(map[uint64]*mountfs.WriteHandle),
		done:        make(chan struct{}),
	}
	go s.acceptLoop()
	return s, nil
}

func (s *mountIPC) SocketPath() string { return s.socketPath }

func (s *mountIPC) Dir() string { return s.dir }

func (s *mountIPC) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			select {
			case <-s.done:
				return
			default:
				if ne, ok := err.(net.Error); ok && ne.Temporary() {
					continue
				}
				return
			}
		}
		go s.serveConn(conn)
	}
}

func (s *mountIPC) serveConn(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewScanner(conn)
	reader.Buffer(make([]byte, 64<<10), 16<<20)
	writer := bufio.NewWriter(conn)
	for reader.Scan() {
		var req ipcRequest
		var resp ipcResponse
		if err := json.Unmarshal(reader.Bytes(), &req); err != nil {
			resp = ipcFailure(fmt.Errorf("%w: invalid IPC request", ErrInvalidIPC))
		} else {
			resp = s.handle(req)
		}
		data, err := json.Marshal(resp)
		if err != nil {
			return
		}
		data = append(data, '\n')
		if _, err := writer.Write(data); err != nil {
			return
		}
		if err := writer.Flush(); err != nil {
			return
		}
	}
}

var ErrInvalidIPC = errors.New("invalid mount IPC request")

func (s *mountIPC) handle(req ipcRequest) ipcResponse {
	if req.Token != s.token {
		return ipcResponse{OK: false, Errno: int(syscall.EACCES), Error: "invalid mount IPC token"}
	}
	ctx := context.Background()
	switch req.Op {
	case "ping":
		return ipcResponse{OK: true}
	case "stat":
		entry, err := s.fs.Stat(ctx, req.Path)
		if err != nil {
			return ipcFailure(err)
		}
		out := ipcEntryFromProvider(entry)
		return ipcResponse{OK: true, Entry: &out}
	case "list":
		entries, err := s.fs.ListDir(ctx, req.Path)
		if err != nil {
			return ipcFailure(err)
		}
		out := make([]ipcEntry, 0, len(entries))
		for _, entry := range entries {
			out = append(out, ipcEntryFromProvider(entry))
		}
		return ipcResponse{OK: true, Entries: out}
	case "read":
		file, err := s.fs.Open(ctx, req.Path)
		if err != nil {
			return ipcFailure(err)
		}
		defer file.Close()
		length := req.Length
		if length <= 0 {
			length = 128 << 10
		}
		if length > 16<<20 {
			length = 16 << 20
		}
		data, err := file.Read(ctx, req.Offset, length)
		if err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true, Data: base64.StdEncoding.EncodeToString(data), Count: len(data)}
	case "openWrite":
		wh, err := s.fs.OpenWrite(ctx, req.Path, mountfs.OpenWriteOptions{
			Create: req.Create, Exclusive: req.Exclusive, Truncate: req.Truncate,
		})
		if err != nil {
			return ipcFailure(err)
		}
		s.mu.Lock()
		s.nextHandle++
		handle := s.nextHandle
		s.writeHandle[handle] = wh
		s.mu.Unlock()
		return ipcResponse{OK: true, Handle: handle}
	case "write":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		data, err := base64.StdEncoding.DecodeString(req.Data)
		if err != nil {
			return ipcFailure(ErrInvalidIPC)
		}
		n, err := wh.WriteAt(ctx, data, req.Offset)
		if err != nil {
			return ipcResponse{OK: false, Errno: ipcErrno(err), Error: err.Error(), Count: n}
		}
		return ipcResponse{OK: true, Count: n}
	case "readHandle":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		length := req.Length
		if length <= 0 {
			length = 128 << 10
		}
		if length > 16<<20 {
			length = 16 << 20
		}
		data, err := wh.Read(ctx, req.Offset, length)
		if err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true, Data: base64.StdEncoding.EncodeToString(data), Count: len(data)}
	case "statHandle":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		entry := ipcEntry{Name: path.Base(wh.Path()), Size: wh.Size(), ModTime: time.Now().Unix()}
		if providerEntry, err := s.fs.Stat(ctx, wh.Path()); err == nil {
			entry = ipcEntryFromProvider(providerEntry)
			entry.Size = wh.Size()
		}
		return ipcResponse{OK: true, Entry: &entry}
	case "truncate":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		if err := wh.Truncate(ctx, req.Size); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "truncatePath":
		wh, err := s.fs.OpenWrite(ctx, req.Path, mountfs.OpenWriteOptions{})
		if err != nil {
			return ipcFailure(err)
		}
		if err := wh.Truncate(ctx, req.Size); err != nil {
			_ = wh.Discard()
			return ipcFailure(err)
		}
		if err := wh.Close(ctx); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "flush":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		if err := wh.Flush(ctx); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "close":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		delete(s.writeHandle, req.Handle)
		s.mu.Unlock()
		if wh == nil {
			return ipcResponse{OK: false, Errno: int(syscall.EBADF), Error: "invalid write handle"}
		}
		if err := wh.Close(ctx); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "discard":
		s.mu.Lock()
		wh := s.writeHandle[req.Handle]
		delete(s.writeHandle, req.Handle)
		s.mu.Unlock()
		if wh != nil {
			_ = wh.Discard()
		}
		return ipcResponse{OK: true}
	case "mkdir":
		if err := s.fs.Mkdir(ctx, req.Path); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "remove":
		if err := s.fs.Remove(ctx, req.Path); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "rename":
		if err := s.fs.Rename(ctx, req.Path, req.NewPath); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	case "flushAll":
		if err := s.fs.FlushWrites(ctx); err != nil {
			return ipcFailure(err)
		}
		return ipcResponse{OK: true}
	default:
		return ipcResponse{OK: false, Errno: int(syscall.ENOSYS), Error: "unknown mount IPC operation"}
	}
}

func (s *mountIPC) Close(ctx context.Context) error {
	var closeErr error
	s.closeOnce.Do(func() {
		close(s.done)
		if err := s.fs.FlushWrites(ctx); err != nil {
			closeErr = err
		}
		_ = s.ln.Close()
		_ = os.Remove(s.socketPath)
		_ = os.RemoveAll(s.dir)
		s.mu.Lock()
		handles := make([]*mountfs.WriteHandle, 0, len(s.writeHandle))
		for _, wh := range s.writeHandle {
			handles = append(handles, wh)
		}
		s.writeHandle = make(map[uint64]*mountfs.WriteHandle)
		s.mu.Unlock()
		for _, wh := range handles {
			_ = wh.Discard()
		}
	})
	return closeErr
}
