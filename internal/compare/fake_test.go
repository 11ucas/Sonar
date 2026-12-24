package compare

import (
	"context"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// baseFake is a read-only in-memory FileProvider. It embeds a nil
// provider.FileProvider so any accidental write/lifecycle call panics instead of
// succeeding.
type baseFake struct {
	provider.FileProvider

	id       provider.HostID
	entries  map[string]provider.Entry
	children map[string][]string
	listErrs map[string]error
	statErrs map[string]error
	listHook func(ctx context.Context, dir string) error

	mu        sync.Mutex
	listCalls []string
}

func (f *baseFake) HostID() provider.HostID { return f.id }
func (f *baseFake) DisplayName() string     { return string(f.id) }
func (f *baseFake) Kind() string            { return "fake" }
func (f *baseFake) HomeDir() string         { return "/" }
func (f *baseFake) Online() bool            { return true }
func (f *baseFake) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Hash: false}
}

func (f *baseFake) Stat(ctx context.Context, p string) (provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return provider.Entry{}, err
	}
	if err := f.statErrs[p]; err != nil {
		return provider.Entry{}, err
	}
	entry, ok := f.entries[p]
	if !ok {
		return provider.Entry{}, os.ErrNotExist
	}
	return entry, nil
}

func (f *baseFake) ListDir(ctx context.Context, dir string) ([]provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.listCalls = append(f.listCalls, dir)
	f.mu.Unlock()
	if f.listHook != nil {
		if err := f.listHook(ctx, dir); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := f.listErrs[dir]; err != nil {
		return nil, err
	}
	if entry, ok := f.entries[dir]; !ok || !entry.IsDir {
		return nil, os.ErrNotExist
	}
	names := append([]string(nil), f.children[dir]...)
	sort.Strings(names)
	out := make([]provider.Entry, 0, len(names))
	for _, name := range names {
		if e, ok := f.entries[path.Join(dir, name)]; ok {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *baseFake) listCallPaths() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.listCalls...)
}

type fakeNode struct {
	dir    bool
	size   int64
	mod    time.Time
	digest string
}

func fileNode(size int64, mod time.Time, digest string) fakeNode {
	return fakeNode{size: size, mod: mod, digest: digest}
}

func dirNode() fakeNode { return fakeNode{dir: true} }

func newFakeTree(id provider.HostID, root string, nodes map[string]fakeNode) (*baseFake, map[string]provider.HashResult) {
	f := &baseFake{
		id:       id,
		entries:  make(map[string]provider.Entry),
		children: make(map[string][]string),
		listErrs: make(map[string]error),
		statErrs: make(map[string]error),
	}
	f.entries[root] = provider.Entry{
		HostID: id, Path: root, Name: path.Base(root), IsDir: true,
	}
	hashes := make(map[string]provider.HashResult)
	// Ensure parent directories exist for all declared entries.
	var addDir func(string)
	addDir = func(full string) {
		if full == root || full == "/" {
			return
		}
		parent := path.Dir(full)
		name := path.Base(full)
		if _, exists := f.entries[full]; !exists {
			f.entries[full] = provider.Entry{
				HostID: id, Path: full, Name: name, IsDir: true,
			}
		}
		if !containsString(f.children[parent], name) {
			f.children[parent] = append(f.children[parent], name)
		}
		addDir(parent)
	}
	for rel, n := range nodes {
		full := path.Join(root, rel)
		if n.dir {
			addDir(full)
			continue
		}
		addDir(path.Dir(full))
		name := path.Base(full)
		if !containsString(f.children[path.Dir(full)], name) {
			f.children[path.Dir(full)] = append(f.children[path.Dir(full)], name)
		}
		ext := path.Ext(name)
		f.entries[full] = provider.Entry{
			HostID: id, Path: full, Name: name, Ext: strings.TrimPrefix(ext, "."),
			IsDir: false, Size: n.size, ModTime: n.mod,
			IsHidden: strings.HasPrefix(name, "."),
		}
		if n.digest != "" {
			hashes[full] = provider.HashResult{
				Algorithm:  provider.HashAlgorithmSHA256,
				Digest:     n.digest,
				Size:       n.size,
				ModTime:    n.mod,
				Confidence: provider.HashConfidenceStrong,
				Reason:     "test content digest",
			}
		}
	}
	for parent := range f.children {
		sort.Strings(f.children[parent])
	}
	return f, hashes
}

func newSingleFileFake(id provider.HostID, full string, size int64, mod time.Time, digest string) (*baseFake, map[string]provider.HashResult) {
	f := &baseFake{
		id:       id,
		entries:  make(map[string]provider.Entry),
		children: make(map[string][]string),
		listErrs: make(map[string]error),
		statErrs: make(map[string]error),
	}
	name := path.Base(full)
	f.entries[full] = provider.Entry{
		HostID: id, Path: full, Name: name, Ext: strings.TrimPrefix(path.Ext(name), "."),
		Size: size, ModTime: mod,
	}
	hashes := make(map[string]provider.HashResult)
	if digest != "" {
		hashes[full] = provider.HashResult{
			Algorithm: provider.HashAlgorithmSHA256, Digest: digest,
			Size: size, ModTime: mod, Confidence: provider.HashConfidenceStrong,
			Reason: "test content digest",
		}
	}
	return f, hashes
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// hashFake adds the optional provider.Hasher capability.
type hashFake struct {
	*baseFake
	hashes    map[string]provider.HashResult
	hashErrs  map[string]error
	hashDelay time.Duration

	mu        sync.Mutex
	hashCalls int
	active    int
	maxActive int
}

func newHashFake(base *baseFake, hashes map[string]provider.HashResult) *hashFake {
	return &hashFake{
		baseFake: base,
		hashes:   hashes,
		hashErrs: make(map[string]error),
	}
}

func (h *hashFake) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Hash: true}
}

func (h *hashFake) Hash(ctx context.Context, p string) (provider.HashResult, error) {
	h.mu.Lock()
	h.hashCalls++
	h.active++
	if h.active > h.maxActive {
		h.maxActive = h.active
	}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.active--
		h.mu.Unlock()
	}()
	if h.hashDelay > 0 {
		timer := time.NewTimer(h.hashDelay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return provider.HashResult{}, ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return provider.HashResult{}, err
	}
	if err := h.hashErrs[p]; err != nil {
		return provider.HashResult{}, err
	}
	if res, ok := h.hashes[p]; ok {
		return res, nil
	}
	return provider.HashResult{}, provider.ErrUnsupported
}

func (h *hashFake) hashStats() (calls, maxActive int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hashCalls, h.maxActive
}

// batchHashFake adds provider.BatchHasher on top of hashFake.
type batchHashFake struct {
	*hashFake
	batchErr   error
	omitPath   string
	batchCalls atomic.Int64
}

func (b *batchHashFake) HashMany(ctx context.Context, paths []string) (map[string]provider.HashResult, error) {
	b.batchCalls.Add(1)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.batchErr != nil {
		return nil, b.batchErr
	}
	out := make(map[string]provider.HashResult, len(paths))
	for _, p := range paths {
		if b.omitPath != "" && p == b.omitPath {
			continue
		}
		if res, ok := b.hashes[p]; ok {
			out[p] = res
		}
	}
	return out, nil
}

func resolverFor(providers map[provider.HostID]provider.FileProvider) ResolverFunc {
	return func(id provider.HostID) (provider.FileProvider, error) {
		p, ok := providers[id]
		if !ok {
			return nil, fmt.Errorf("unknown host %s", id)
		}
		return p, nil
	}
}

func findItem(t *testing.T, res *Result, rel string) Item {
	t.Helper()
	for _, item := range res.Items {
		if item.RelPath == rel {
			return item
		}
	}
	t.Fatalf("missing item %q in %+v", rel, res.Items)
	return Item{}
}

func itemPaths(res *Result) []string {
	out := make([]string, 0, len(res.Items))
	for _, item := range res.Items {
		out = append(out, item.RelPath)
	}
	return out
}
