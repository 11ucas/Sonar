package mountfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// Options configures one mounted filesystem view over a provider.
type Options struct {
	// Provider supplies file data; required.
	Provider provider.FileProvider
	// Root is the provider subpath exposed as the virtual root "/". Empty means
	// the provider root.
	Root string
	// Config bounds caches, concurrency and retries. Zero uses DefaultConfig.
	Config Config
	// StagingDir holds local copy-on-write files for writable handles. When
	// empty, staged write handles are unavailable (whole-file WriteFile still works).
	StagingDir string
	// ReadOnly forces the mount to reject all mutations even if the provider is writable.
	ReadOnly bool
}

// Stats is a point-in-time snapshot of mount cache and retry counters.
type Stats struct {
	MetadataHits   uint64
	MetadataMisses uint64
	MetaEntries    int
	DirEntries     int
	MetaBytes      int64
	ChunkHits      uint64
	ChunkMisses    uint64
	ChunkEntries   int
	ChunkBytes     int64
	Evictions      uint64
	Retries        uint64
	ReadAhead      uint64
}

// FS is an OS-agnostic read-only VFS over a single provider subtree.
type FS struct {
	p      provider.FileProvider
	cfg    Config
	mapper pathMapper
	meta   *metaCache
	chunks *chunkCache
	flight flightGroup
	sem    chan struct{}

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	forceReadOnly bool
	stagingDir    string
	stagingQuota  int64
	stagingMu     sync.Mutex
	stagingUsage  int64
	activeWrites  map[*WriteHandle]struct{}
	recovered     []StagingRecord

	now        func() time.Time
	retries    atomic.Uint64
	readAhead  atomic.Uint64
	cacheEpoch atomic.Uint64
	// cacheMu serializes cache population with invalidation so a fetch that
	// started before a mutation cannot re-insert stale metadata/chunks after
	// the mutation cleared the cache.
	cacheMu sync.Mutex
}

// New creates a mounted VFS view over opts.Provider.
func New(opts Options) (*FS, error) {
	if opts.Provider == nil {
		return nil, errors.New("mountfs: provider is required")
	}
	mapper, err := newPathMapper(opts.Provider, opts.Root)
	if err != nil {
		return nil, err
	}
	cfg := normalizeConfig(opts.Config)
	ctx, cancel := context.WithCancel(context.Background())
	fs := &FS{
		p:             opts.Provider,
		cfg:           cfg,
		mapper:        mapper,
		meta:          newMetaCache(cfg.MaxMetaEntries, cfg.MaxMetaBytes),
		chunks:        newChunkCache(cfg.MaxChunkBytes),
		sem:           make(chan struct{}, cfg.MaxConcurrent),
		ctx:           ctx,
		cancel:        cancel,
		now:           time.Now,
		forceReadOnly: opts.ReadOnly,
		stagingDir:    strings.TrimSpace(opts.StagingDir),
		stagingQuota:  cfg.StagingQuotaBytes,
		activeWrites:  make(map[*WriteHandle]struct{}),
	}
	if err := fs.initStaging(); err != nil {
		cancel()
		return nil, err
	}
	return fs, nil
}

// Provider returns the underlying provider.
func (fs *FS) Provider() provider.FileProvider { return fs.p }

// Close cancels background read-ahead and waits for it to exit.
func (fs *FS) Close() error {
	fs.cancel()
	fs.wg.Wait()
	return nil
}

func (fs *FS) nowTime() time.Time {
	if fs.now != nil {
		return fs.now()
	}
	return time.Now()
}

func (fs *FS) expiry() time.Time {
	if fs.cfg.MetaTTL <= 0 {
		return time.Time{}
	}
	return fs.nowTime().Add(fs.cfg.MetaTTL)
}

func (fs *FS) getMeta(v string) (provider.Entry, bool) {
	if fs.cfg.MetaTTL <= 0 {
		fs.meta.misses.Add(1)
		return provider.Entry{}, false
	}
	return fs.meta.getMeta(v, fs.nowTime())
}

func (fs *FS) putMeta(v string, entry provider.Entry) {
	if fs.cfg.MetaTTL <= 0 {
		return
	}
	fs.meta.setMeta(v, entry, fs.expiry())
}

func (fs *FS) putMetaIfEpoch(v string, entry provider.Entry, epoch uint64) {
	if fs.cfg.MetaTTL <= 0 {
		return
	}
	fs.cacheMu.Lock()
	defer fs.cacheMu.Unlock()
	if fs.cacheEpoch.Load() != epoch {
		return
	}
	fs.meta.setMeta(v, entry, fs.expiry())
}

func (fs *FS) peekMeta(v string) (provider.Entry, bool) {
	if fs.cfg.MetaTTL <= 0 || !fs.meta.enabled() {
		return provider.Entry{}, false
	}
	return fs.meta.peekMeta(v, fs.nowTime())
}

// Stat returns metadata for a virtual path, using the metadata cache when
// possible. S3 paths are probed as objects then prefixes because the provider
// path encoding differs for files and directories.
func (fs *FS) Stat(ctx context.Context, virtualPath string) (provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return provider.Entry{}, err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return provider.Entry{}, err
	}
	if entry, ok := fs.getMeta(v); ok {
		return entry, nil
	}
	epoch := fs.cacheEpoch.Load()
	val, err := fs.flight.Do("m:"+v, func() (any, error) {
		if entry, ok := fs.getMeta(v); ok {
			return entry, nil
		}
		entry, err := fs.fetchStat(ctx, v)
		if err != nil {
			return provider.Entry{}, err
		}
		fs.putMetaIfEpoch(v, entry, epoch)
		return entry, nil
	})
	if err != nil {
		return provider.Entry{}, err
	}
	return val.(provider.Entry), nil
}

func (fs *FS) fetchStat(ctx context.Context, v string) (provider.Entry, error) {
	if v == "/" {
		pp, err := fs.mapper.providerPath("/", true)
		if err != nil {
			return provider.Entry{}, err
		}
		raw, err := fs.statProvider(ctx, pp)
		if err != nil {
			return provider.Entry{}, err
		}
		if !raw.IsDir {
			return provider.Entry{}, ErrNotDir
		}
		return fs.rewriteEntry(raw, v), nil
	}
	if fs.mapper.kind == "s3" {
		filePath, err := fs.mapper.providerPath(v, false)
		if err != nil {
			return provider.Entry{}, err
		}
		entry, err := fs.statProvider(ctx, filePath)
		if err == nil {
			return fs.rewriteEntry(entry, v), nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return provider.Entry{}, err
		}
		dirPath, derr := fs.mapper.providerPath(v, true)
		if derr != nil {
			return provider.Entry{}, derr
		}
		dirEntry, derr := fs.statProvider(ctx, dirPath)
		if derr != nil {
			if errors.Is(derr, os.ErrNotExist) {
				return provider.Entry{}, fmt.Errorf("%s: %w", v, os.ErrNotExist)
			}
			return provider.Entry{}, derr
		}
		return fs.rewriteEntry(dirEntry, v), nil
	}
	pp, err := fs.mapper.providerPath(v, false)
	if err != nil {
		return provider.Entry{}, err
	}
	entry, err := fs.statProvider(ctx, pp)
	if err != nil {
		return provider.Entry{}, err
	}
	return fs.rewriteEntry(entry, v), nil
}

func (fs *FS) statProvider(ctx context.Context, providerPath string) (provider.Entry, error) {
	var entry provider.Entry
	err := fs.doProvider(ctx, func(actx context.Context) error {
		if err := provider.EnsureOnline(actx, fs.p); err != nil {
			return err
		}
		got, err := fs.p.Stat(actx, providerPath)
		if err != nil {
			return err
		}
		entry = got
		return nil
	})
	if err != nil {
		return provider.Entry{}, err
	}
	return entry, nil
}

func (fs *FS) rewriteEntry(entry provider.Entry, virtualPath string) provider.Entry {
	entry = cloneEntry(entry)
	entry.Path = virtualPath
	if virtualPath == "/" {
		entry.Name = "/"
	} else {
		entry.Name = path.Base(virtualPath)
	}
	if entry.HostID == "" {
		entry.HostID = fs.p.HostID()
	}
	return entry
}

// ListDir returns entries for a virtual directory. Results are sorted by name
// and cached with the metadata TTL.
func (fs *FS) ListDir(ctx context.Context, virtualPath string) ([]provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return nil, err
	}
	if entry, ok := fs.peekMeta(v); ok && !entry.IsDir {
		return nil, ErrNotDir
	}
	if entries, ok := fs.meta.getDir(v, fs.nowTime()); ok {
		return entries, nil
	}
	epoch := fs.cacheEpoch.Load()
	val, err := fs.flight.Do("d:"+v, func() (any, error) {
		if entries, ok := fs.meta.getDir(v, fs.nowTime()); ok {
			return entries, nil
		}
		if entry, ok := fs.peekMeta(v); ok && !entry.IsDir {
			return nil, ErrNotDir
		}
		entries, err := fs.fetchList(ctx, v)
		if err != nil {
			return nil, err
		}
		fs.cacheMu.Lock()
		defer fs.cacheMu.Unlock()
		if fs.cacheEpoch.Load() == epoch {
			if expiry := fs.expiry(); !expiry.IsZero() && fs.meta.enabled() {
				for _, entry := range entries {
					fs.meta.setMeta(entry.Path, entry, expiry)
				}
				fs.meta.setDir(v, entries, expiry)
			}
		}
		return entries, nil
	})
	if err != nil {
		return nil, err
	}
	return val.([]provider.Entry), nil
}

func (fs *FS) fetchList(ctx context.Context, v string) ([]provider.Entry, error) {
	pp, err := fs.mapper.providerPath(v, true)
	if err != nil {
		return nil, err
	}
	var raw []provider.Entry
	err = fs.doProvider(ctx, func(actx context.Context) error {
		if err := provider.EnsureOnline(actx, fs.p); err != nil {
			return err
		}
		got, err := fs.p.ListDir(actx, pp)
		if err != nil {
			return err
		}
		raw = got
		return nil
	})
	if err != nil {
		return nil, err
	}
	entries := make([]provider.Entry, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		name := entry.Name
		if name == "" || name == "." || name == ".." || name == "/" ||
			strings.Contains(name, "/") || strings.ContainsRune(name, 0) {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		entries = append(entries, fs.rewriteEntry(entry, path.Join(v, name)))
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}

// Open opens a read-only file handle for a virtual path.
func (fs *FS) Open(ctx context.Context, virtualPath string) (*File, error) {
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return nil, err
	}
	entry, err := fs.Stat(ctx, v)
	if err != nil {
		return nil, err
	}
	if entry.IsDir {
		return nil, ErrIsDir
	}
	return &File{fs: fs, path: v, size: entry.Size, entry: entry}, nil
}

// Invalidate drops metadata, directory listings and chunks for a virtual path
// and everything beneath it. "/" clears the whole mount.
func (fs *FS) Invalidate(virtualPath string) error {
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return err
	}
	fs.cacheMu.Lock()
	fs.cacheEpoch.Add(1)
	fs.meta.invalidate(v)
	fs.chunks.invalidatePath(v)
	fs.cacheMu.Unlock()
	return nil
}

// Stats returns a snapshot of cache hits, evictions and retry counters.
func (fs *FS) Stats() Stats {
	metaEntries, dirEntries, metaBytes, dirBytes := fs.meta.stats()
	chunkEntries, chunkBytes := fs.chunks.stats()
	return Stats{
		MetadataHits:   fs.meta.hits.Load(),
		MetadataMisses: fs.meta.misses.Load(),
		MetaEntries:    metaEntries,
		DirEntries:     dirEntries,
		MetaBytes:      metaBytes + dirBytes,
		ChunkHits:      fs.chunks.hits.Load(),
		ChunkMisses:    fs.chunks.misses.Load(),
		ChunkEntries:   chunkEntries,
		ChunkBytes:     chunkBytes,
		Evictions:      fs.meta.evictions.Load() + fs.chunks.evictions.Load(),
		Retries:        fs.retries.Load(),
		ReadAhead:      fs.readAhead.Load(),
	}
}

// doProvider acquires a concurrency slot and executes one provider operation
// with per-attempt timeout and bounded retries for transient failures.
func (fs *FS) doProvider(ctx context.Context, fn func(context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case fs.sem <- struct{}{}:
		defer func() { <-fs.sem }()
	case <-ctx.Done():
		return ctx.Err()
	case <-fs.ctx.Done():
		return fs.ctx.Err()
	}
	attempts := 1 + fs.cfg.MaxRetries
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fs.ctx.Err(); err != nil {
			return err
		}
		actx := ctx
		cancel := func() {}
		if fs.cfg.OpTimeout > 0 {
			actx, cancel = context.WithTimeout(ctx, fs.cfg.OpTimeout)
		}
		err := fn(actx)
		cancel()
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !retryableMountError(err) || attempt == attempts-1 {
			return err
		}
		fs.retries.Add(1)
		if fs.cfg.RetryBackoff > 0 {
			timer := time.NewTimer(fs.cfg.RetryBackoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-fs.ctx.Done():
				timer.Stop()
				return fs.ctx.Err()
			case <-timer.C:
			}
		}
	}
	return lastErr
}

func retryableMountError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, provider.ErrHostAccessDenied) ||
		errors.Is(err, provider.ErrUnsupported) ||
		errors.Is(err, provider.ErrReadOnly) ||
		errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, ErrInvalidPath) ||
		errors.Is(err, ErrNotDir) ||
		errors.Is(err, ErrIsDir) ||
		errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, provider.ErrHostOffline) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ETIMEDOUT) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.EHOSTUNREACH)
}

func chunkFlightKey(virtualPath string, index int64) string {
	return "c:" + virtualPath + ":" + strconv.FormatInt(index, 10)
}
