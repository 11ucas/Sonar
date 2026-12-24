package smb

import (
	"context"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type fakeNode struct {
	name    string
	dir     bool
	data    []byte
	mod     time.Time
	mode    os.FileMode
	symlink bool
}

type fakeFS struct {
	mu    sync.Mutex
	nodes map[string]*fakeNode
	now   time.Time
}

func newFakeFS() *fakeFS {
	fs := &fakeFS{nodes: make(map[string]*fakeNode), now: time.Unix(1700000000, 0)}
	fs.nodes[""] = &fakeNode{name: "", dir: true, mod: fs.now, mode: os.ModeDir | 0o755}
	return fs
}

func fakeKey(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	p = strings.Trim(p, "/")
	if p == "" || p == "." {
		return ""
	}
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		out = append(out, strings.ToLower(part))
	}
	return strings.Join(out, "/")
}

func fakeBase(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

func fakeParent(key string) string {
	if i := strings.LastIndexByte(key, '/'); i >= 0 {
		return key[:i]
	}
	return ""
}

func (f *fakeFS) ensureParentsLocked(key string, mod time.Time) {
	parts := strings.Split(key, "/")
	cur := ""
	for i, part := range parts[:len(parts)-1] {
		cur = remoteJoin(cur, part)
		if _, ok := f.nodes[cur]; !ok {
			f.nodes[cur] = &fakeNode{name: parts[i], dir: true, mod: mod, mode: os.ModeDir | 0o755}
		}
	}
}

func (f *fakeFS) addDir(remote string, mod time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fakeKey(remote)
	f.ensureParentsLocked(key, mod)
	f.nodes[key] = &fakeNode{name: fakeBase(remote), dir: true, mod: mod, mode: os.ModeDir | 0o755}
}

func (f *fakeFS) addFile(remote string, data []byte, mod time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fakeKey(remote)
	f.ensureParentsLocked(key, mod)
	f.nodes[key] = &fakeNode{name: fakeBase(remote), data: append([]byte(nil), data...), mod: mod, mode: 0o666}
}

func (f *fakeFS) addSymlink(remote string, mod time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := fakeKey(remote)
	f.ensureParentsLocked(key, mod)
	f.nodes[key] = &fakeNode{name: fakeBase(remote), mod: mod, mode: os.ModeSymlink | 0o777, symlink: true}
}

func (f *fakeFS) get(remote string) (*fakeNode, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.nodes[fakeKey(remote)]
	return n, ok
}

type fakeFileInfo struct {
	name string
	size int64
	mode os.FileMode
	mod  time.Time
}

func (fi fakeFileInfo) Name() string       { return fi.name }
func (fi fakeFileInfo) Size() int64        { return fi.size }
func (fi fakeFileInfo) Mode() os.FileMode  { return fi.mode }
func (fi fakeFileInfo) ModTime() time.Time { return fi.mod }
func (fi fakeFileInfo) IsDir() bool        { return fi.mode.IsDir() }
func (fi fakeFileInfo) Sys() any           { return nil }

func infoForNode(n *fakeNode) os.FileInfo {
	mode := n.mode
	if mode == 0 {
		if n.dir {
			mode = os.ModeDir | 0o755
		} else {
			mode = 0o666
		}
	}
	return fakeFileInfo{name: n.name, size: int64(len(n.data)), mode: mode, mod: n.mod}
}

type fakeClient struct {
	fs     *fakeFS
	mu     sync.Mutex
	closed bool
	errFor map[string]error
	files  []*fakeFile
}

func newFakeClient(fs *fakeFS) *fakeClient {
	return &fakeClient{fs: fs, errFor: make(map[string]error)}
}

func (c *fakeClient) setErr(op string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		delete(c.errFor, op)
		return
	}
	c.errFor[op] = err
}

func (c *fakeClient) injected(op string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return &fakeClosedError{}
	}
	if err := c.errFor[op]; err != nil {
		return err
	}
	return nil
}

type fakeClosedError struct{}

func (*fakeClosedError) Error() string { return "fake client is closed" }

func (c *fakeClient) Lstat(_ context.Context, name string) (os.FileInfo, error) {
	if err := c.injected("lstat"); err != nil {
		return nil, err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	n, ok := c.fs.nodes[fakeKey(name)]
	if !ok {
		return nil, os.ErrNotExist
	}
	return infoForNode(n), nil
}

func (c *fakeClient) ReadDir(_ context.Context, name string) ([]os.FileInfo, error) {
	if err := c.injected("readdir"); err != nil {
		return nil, err
	}
	key := fakeKey(name)
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	n, ok := c.fs.nodes[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	if !n.dir || n.symlink {
		return nil, syscall.ENOTDIR
	}
	var out []os.FileInfo
	for k, child := range c.fs.nodes {
		if k == "" || fakeParent(k) != key {
			continue
		}
		out = append(out, infoForNode(child))
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name()) < strings.ToLower(out[j].Name()) })
	return out, nil
}

func (c *fakeClient) OpenFile(_ context.Context, name string, flag int, perm os.FileMode) (smbFile, error) {
	if err := c.injected("open"); err != nil {
		return nil, err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	key := fakeKey(name)
	if key == "" {
		return nil, syscall.EISDIR
	}
	node, exists := c.fs.nodes[key]
	parent, parentOK := c.fs.nodes[fakeParent(key)]
	if !parentOK || !parent.dir {
		return nil, os.ErrNotExist
	}
	writing := flag&(os.O_WRONLY|os.O_RDWR) != 0
	if exists {
		if flag&os.O_CREATE != 0 && flag&os.O_EXCL != 0 {
			return nil, os.ErrExist
		}
		if node.symlink {
			return nil, os.ErrPermission
		}
		if node.dir && (writing || flag&os.O_TRUNC != 0) {
			return nil, syscall.EISDIR
		}
		if writing && flag&os.O_TRUNC != 0 {
			node.data = nil
			node.mod = time.Now()
		}
	} else {
		if flag&os.O_CREATE == 0 {
			return nil, os.ErrNotExist
		}
		if writing && parent == nil {
			return nil, os.ErrNotExist
		}
		mode := perm
		if mode == 0 {
			mode = 0o666
		}
		node = &fakeNode{name: fakeBase(name), mod: time.Now(), mode: mode}
		c.fs.nodes[key] = node
	}
	ff := &fakeFile{fs: c.fs, node: node, nodeKey: key, client: c}
	c.mu.Lock()
	c.files = append(c.files, ff)
	c.mu.Unlock()
	return ff, nil
}

func (c *fakeClient) Mkdir(_ context.Context, name string, _ os.FileMode) error {
	if err := c.injected("mkdir"); err != nil {
		return err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	key := fakeKey(name)
	if key == "" {
		return os.ErrExist
	}
	if _, ok := c.fs.nodes[key]; ok {
		return os.ErrExist
	}
	parent, ok := c.fs.nodes[fakeParent(key)]
	if !ok || !parent.dir {
		return os.ErrNotExist
	}
	c.fs.nodes[key] = &fakeNode{name: fakeBase(name), dir: true, mod: time.Now(), mode: os.ModeDir | 0o755}
	return nil
}

func (c *fakeClient) Remove(_ context.Context, name string) error {
	if err := c.injected("remove"); err != nil {
		return err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	key := fakeKey(name)
	if key == "" {
		return os.ErrPermission
	}
	n, ok := c.fs.nodes[key]
	if !ok {
		return os.ErrNotExist
	}
	if n.dir && !n.symlink {
		for k := range c.fs.nodes {
			if k != key && fakeParent(k) == key {
				return syscall.ENOTEMPTY
			}
		}
	}
	delete(c.fs.nodes, key)
	return nil
}

func (c *fakeClient) Rename(_ context.Context, oldPath, newPath string) error {
	if err := c.injected("rename"); err != nil {
		return err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	oldKey := fakeKey(oldPath)
	newKey := fakeKey(newPath)
	if oldKey == "" {
		return os.ErrPermission
	}
	node, ok := c.fs.nodes[oldKey]
	if !ok {
		return os.ErrNotExist
	}
	if newKey == oldKey {
		node.name = fakeBase(newPath)
		return nil
	}
	if _, ok := c.fs.nodes[newKey]; ok {
		return os.ErrExist
	}
	parent, ok := c.fs.nodes[fakeParent(newKey)]
	if !ok || !parent.dir {
		return os.ErrNotExist
	}
	prefix := oldKey + "/"
	moved := make(map[string]*fakeNode)
	for k, n := range c.fs.nodes {
		if k == oldKey {
			moved[newKey] = n
			delete(c.fs.nodes, k)
		} else if strings.HasPrefix(k, prefix) {
			moved[newKey+strings.TrimPrefix(k, oldKey)] = n
			delete(c.fs.nodes, k)
		}
	}
	for k, n := range moved {
		c.fs.nodes[k] = n
	}
	node.name = fakeBase(newPath)
	return nil
}

func (c *fakeClient) Chtimes(_ context.Context, name string, _, mtime time.Time) error {
	if err := c.injected("chtimes"); err != nil {
		return err
	}
	c.fs.mu.Lock()
	defer c.fs.mu.Unlock()
	n, ok := c.fs.nodes[fakeKey(name)]
	if !ok {
		return os.ErrNotExist
	}
	n.mod = mtime
	return nil
}

func (c *fakeClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	for _, f := range c.files {
		f.closed = true
	}
	return nil
}

func (c *fakeClient) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

type fakeFile struct {
	fs      *fakeFS
	node    *fakeNode
	nodeKey string
	client  *fakeClient
	offset  int64
	closed  bool
}

func (f *fakeFile) Read(p []byte) (int, error) {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.closed {
		return 0, os.ErrClosed
	}
	if f.offset >= int64(len(f.node.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.node.data[f.offset:])
	f.offset += int64(n)
	return n, nil
}

func (f *fakeFile) Write(p []byte) (int, error) {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	if f.closed {
		return 0, os.ErrClosed
	}
	if f.offset > int64(len(f.node.data)) {
		f.node.data = append(f.node.data, make([]byte, f.offset-int64(len(f.node.data)))...)
	}
	if end := f.offset + int64(len(p)); end > int64(len(f.node.data)) {
		f.node.data = append(f.node.data, make([]byte, end-int64(len(f.node.data)))...)
	}
	n := copy(f.node.data[f.offset:], p)
	f.offset += int64(n)
	f.node.mod = time.Now()
	return n, nil
}

func (f *fakeFile) Seek(offset int64, whence int) (int64, error) {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	switch whence {
	case io.SeekStart:
		f.offset = offset
	case io.SeekCurrent:
		f.offset += offset
	case io.SeekEnd:
		f.offset = int64(len(f.node.data)) + offset
	default:
		return 0, errors.New("invalid whence")
	}
	if f.offset < 0 {
		return 0, errors.New("negative position")
	}
	return f.offset, nil
}

func (f *fakeFile) Close() error {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeFile) Stat() (os.FileInfo, error) {
	f.fs.mu.Lock()
	defer f.fs.mu.Unlock()
	return infoForNode(f.node), nil
}

type fakeFactory struct {
	fs       *fakeFS
	mu       sync.Mutex
	dials    int
	dialErr  error
	clients  []*fakeClient
	onClient func(*fakeClient)
}

func newFakeFactory(fs *fakeFS) *fakeFactory {
	return &fakeFactory{fs: fs}
}

func (f *fakeFactory) dial(_ context.Context, _ Config) (smbClient, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dials++
	if f.dialErr != nil {
		return nil, f.dialErr
	}
	c := newFakeClient(f.fs)
	if f.onClient != nil {
		f.onClient(c)
	}
	f.clients = append(f.clients, c)
	return c, nil
}

func (f *fakeFactory) last() *fakeClient {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.clients) == 0 {
		return nil
	}
	return f.clients[len(f.clients)-1]
}
