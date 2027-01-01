package mountfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type fakeNode struct {
	isDir   bool
	data    []byte
	modTime time.Time
}

type fakeProvider struct {
	mu         sync.Mutex
	kind       string
	hostID     provider.HostID
	nodes      map[string]*fakeNode
	online     bool
	connect    int
	connectErr error

	statCalls    int
	listCalls    int
	openCalls    int
	openRanges   []provider.ReadRange
	active       int
	maxActive    int
	statHook     func(string)
	openHook     func(provider.ReadRange)
	statFailures int
	statErr      error
	openFailures int
	openErr      error
}

func newFakeProvider(kind string, files map[string]string) *fakeProvider {
	f := &fakeProvider{
		kind:   kind,
		hostID: "fake-host",
		nodes:  make(map[string]*fakeNode),
		online: true,
	}
	f.nodes["/"] = &fakeNode{isDir: true, modTime: time.Unix(1700000000, 0)}
	keys := make([]string, 0, len(files))
	for p := range files {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		f.addFileLocked(p, []byte(files[p]))
	}
	return f
}

func (f *fakeProvider) addFileLocked(p string, data []byte) {
	f.nodes[p] = &fakeNode{data: data, modTime: time.Unix(1700000000, 0)}
	dir := path.Dir(p)
	for dir != "/" {
		if _, ok := f.nodes[dir]; !ok {
			f.nodes[dir] = &fakeNode{isDir: true, modTime: time.Unix(1700000000, 0)}
		}
		next := path.Dir(dir)
		if next == dir {
			break
		}
		dir = next
	}
	if _, ok := f.nodes["/"]; !ok {
		f.nodes["/"] = &fakeNode{isDir: true, modTime: time.Unix(1700000000, 0)}
	}
}

func (f *fakeProvider) setFile(p string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.addFileLocked(p, data)
}

func (f *fakeProvider) setOnline(online bool) {
	f.mu.Lock()
	f.online = online
	f.mu.Unlock()
}

func (f *fakeProvider) setStatFailure(n int, err error) {
	f.mu.Lock()
	f.statFailures = n
	f.statErr = err
	f.mu.Unlock()
}

func (f *fakeProvider) setOpenFailure(n int, err error) {
	f.mu.Lock()
	f.openFailures = n
	f.openErr = err
	f.mu.Unlock()
}

func (f *fakeProvider) setStatHook(fn func(string)) {
	f.mu.Lock()
	f.statHook = fn
	f.mu.Unlock()
}

func (f *fakeProvider) setOpenHook(fn func(provider.ReadRange)) {
	f.mu.Lock()
	f.openHook = fn
	f.mu.Unlock()
}

func (f *fakeProvider) HostID() provider.HostID { return f.hostID }
func (f *fakeProvider) DisplayName() string     { return "Fake" }
func (f *fakeProvider) Kind() string            { return f.kind }
func (f *fakeProvider) HomeDir() string         { return "/" }
func (f *fakeProvider) Online() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online
}
func (f *fakeProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: false}
}

func (f *fakeProvider) Connect(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connect++
	if f.connectErr != nil {
		return f.connectErr
	}
	f.online = true
	return nil
}

// virtualPath decodes S3 d-/f- component paths back to the virtual namespace
// used by the test tree.
func (f *fakeProvider) virtualPath(providerPath string) (string, error) {
	if f.kind != "s3" {
		return providerPath, nil
	}
	if providerPath == "/" {
		return "/", nil
	}
	if !strings.HasPrefix(providerPath, "/") {
		return "", ErrInvalidPath
	}
	parts := strings.Split(providerPath[1:], "/")
	for i, part := range parts {
		if len(part) < 2 || part[1] != '-' || (part[0] != 'd' && part[0] != 'f') {
			return "", ErrInvalidPath
		}
		name, err := url.PathUnescape(part[2:])
		if err != nil || name == "" || strings.Contains(name, "/") {
			return "", ErrInvalidPath
		}
		parts[i] = name
	}
	return "/" + strings.Join(parts, "/"), nil
}

func (f *fakeProvider) Stat(ctx context.Context, providerPath string) (provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return provider.Entry{}, err
	}
	f.mu.Lock()
	f.statCalls++
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	hook := f.statHook
	f.mu.Unlock()
	if hook != nil {
		hook(providerPath)
	}
	defer func() {
		f.mu.Lock()
		f.active--
		f.mu.Unlock()
	}()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.statFailures > 0 {
		f.statFailures--
		return provider.Entry{}, f.statErr
	}
	v, err := f.virtualPath(providerPath)
	if err != nil {
		return provider.Entry{}, err
	}
	node, ok := f.nodes[v]
	if !ok {
		return provider.Entry{}, os.ErrNotExist
	}
	name := path.Base(v)
	if v == "/" {
		name = "/"
	}
	return provider.Entry{
		HostID: f.hostID, Path: v, Name: name, IsDir: node.isDir,
		Size: int64(len(node.data)), ModTime: node.modTime,
	}, nil
}

func (f *fakeProvider) ListDir(ctx context.Context, providerPath string) ([]provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	v, err := f.virtualPath(providerPath)
	if err != nil {
		return nil, err
	}
	node, ok := f.nodes[v]
	if !ok {
		return nil, os.ErrNotExist
	}
	if !node.isDir {
		return nil, ErrNotDir
	}
	var names []string
	for key := range f.nodes {
		if key == v || path.Dir(key) != v {
			continue
		}
		names = append(names, path.Base(key))
	}
	sort.Strings(names)
	out := make([]provider.Entry, 0, len(names))
	for _, name := range names {
		child := path.Join(v, name)
		n := f.nodes[child]
		out = append(out, provider.Entry{
			HostID: f.hostID, Path: child, Name: name, IsDir: n.isDir,
			Size: int64(len(n.data)), ModTime: n.modTime,
		})
	}
	return out, nil
}

func (f *fakeProvider) OpenRead(ctx context.Context, providerPath string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	f.mu.Lock()
	f.openCalls++
	f.active++
	if f.active > f.maxActive {
		f.maxActive = f.active
	}
	f.openRanges = append(f.openRanges, r)
	hook := f.openHook
	f.mu.Unlock()
	if hook != nil {
		hook(r)
	}
	defer func() {
		f.mu.Lock()
		f.active--
		f.mu.Unlock()
	}()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.openFailures > 0 {
		f.openFailures--
		return nil, 0, f.openErr
	}
	v, err := f.virtualPath(providerPath)
	if err != nil {
		return nil, 0, err
	}
	node, ok := f.nodes[v]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	if node.isDir {
		return nil, 0, ErrIsDir
	}
	size := int64(len(node.data))
	if r.Offset < 0 || r.Offset > size {
		r.Offset = size
	}
	end := size
	if r.Length > 0 && r.Offset+r.Length < end {
		end = r.Offset + r.Length
	}
	data := node.data[r.Offset:end]
	return io.NopCloser(bytes.NewReader(data)), size, nil
}

func (f *fakeProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrReadOnly
}
func (f *fakeProvider) Mkdir(context.Context, string) error          { return provider.ErrReadOnly }
func (f *fakeProvider) Rename(context.Context, string, string) error { return provider.ErrReadOnly }
func (f *fakeProvider) Copy(context.Context, string, string) error   { return provider.ErrReadOnly }
func (f *fakeProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrReadOnly
}
func (f *fakeProvider) DeletePermanent(context.Context, string) error { return provider.ErrReadOnly }

func (f *fakeProvider) counts() (stat, list, open int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.statCalls, f.listCalls, f.openCalls
}

func (f *fakeProvider) rangeSnapshot() []provider.ReadRange {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]provider.ReadRange(nil), f.openRanges...)
}

var errFakeConnect = errors.New("fake connect failed")
