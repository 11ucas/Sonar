package index

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/fsnotify/fsnotify"
)

// DefaultMaxEntries bounds path-only index scans so giant network or NAS mounts
// cannot exhaust memory or run indefinitely.
const DefaultMaxEntries = 300_000

// Status describes the live state of the local indexer.
type Status struct {
	Indexing    bool
	Indexed     int
	LastScanAt  time.Time
	WatchingCnt int
	Truncated   bool
}

// Indexer maintains the base-layer path & metadata index and real-time fsnotify watcher.
type Indexer struct {
	store            *store.Store
	roots            []string
	icloudMobileDocs string
	ignoreSet        map[string]struct{}
	ignorePrefixes   []string
	onUpdated        func()
	onStatusChanged  func()
	onDelta          func(upserts []store.FileRecord, deletedPaths []string)
	nativeTagReader  func(string) ([]provider.NativeTag, error)
	mu               sync.RWMutex
	status           Status
	maxWatches       int
	maxEntries       int
	scannedOnce      bool
}

func New(st *store.Store, roots []string, ignoreNames []string, onUpdated func()) *Indexer {
	ig := make(map[string]struct{}, len(ignoreNames))
	for _, n := range ignoreNames {
		ig[n] = struct{}{}
	}
	return &Indexer{
		store:      st,
		roots:      roots,
		ignoreSet:  ig,
		onUpdated:  onUpdated,
		maxWatches: 2048, // safe cap for Linux inotify limits
		maxEntries: DefaultMaxEntries,
	}
}

// SetRoots replaces the configured scan/watch roots.
func (idx *Indexer) SetRoots(roots []string) {
	cleaned := make([]string, 0, len(roots))
	for _, r := range roots {
		if r = strings.TrimSpace(r); r != "" {
			cleaned = append(cleaned, filepath.Clean(r))
		}
	}
	idx.mu.Lock()
	idx.roots = cleaned
	idx.mu.Unlock()
}

// SetMaxEntries sets a hard entry cap per scan. A value <= 0 disables the cap.
func (idx *Indexer) SetMaxEntries(limit int) {
	idx.mu.Lock()
	idx.maxEntries = limit
	idx.mu.Unlock()
}

// SetICloudMobileDocs registers the macOS ~/Library/Mobile Documents directory so that
// iCloud Drive (com~apple~CloudDocs) and App container Documents folders are scanned and watched
// while bypassing the default "Library" ignore entry.
func (idx *Indexer) SetICloudMobileDocs(dir string) {
	idx.mu.Lock()
	if strings.TrimSpace(dir) == "" {
		idx.icloudMobileDocs = ""
	} else {
		idx.icloudMobileDocs = filepath.Clean(dir)
	}
	idx.mu.Unlock()
}

func (idx *Indexer) effectiveRoots() []string {
	idx.mu.RLock()
	md := idx.icloudMobileDocs
	configured := append([]string(nil), idx.roots...)
	idx.mu.RUnlock()

	seen := make(map[string]struct{}, len(configured)+8)
	out := make([]string, 0, len(configured)+8)
	add := func(r string) {
		if strings.TrimSpace(r) == "" {
			return
		}
		c := filepath.Clean(r)
		if _, ok := seen[c]; ok {
			return
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	for _, r := range configured {
		add(r)
	}
	if md != "" {
		for _, r := range icloud.IndexRoots(md) {
			add(r)
		}
	}
	return out
}

// SetIgnorePrefixes registers absolute directory prefixes (such as Sonar's own DB directory)
// that are skipped during both scanning and fsnotify watching.
func (idx *Indexer) SetIgnorePrefixes(prefixes ...string) {
	cleaned := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		if p = strings.TrimSpace(p); p != "" {
			cleaned = append(cleaned, filepath.Clean(p))
		}
	}
	idx.mu.Lock()
	idx.ignorePrefixes = cleaned
	idx.mu.Unlock()
}

// SetOnStatusChanged registers a lightweight callback fired when Indexing starts/finishes
// without triggering a full search index reload.
func (idx *Indexer) SetOnStatusChanged(fn func()) {
	idx.mu.Lock()
	idx.onStatusChanged = fn
	idx.mu.Unlock()
}

// SetOnDelta registers an incremental callback fired when the fsnotify watcher flushes
// small batches of file upserts/deletions, avoiding a full SQLite reload.
func (idx *Indexer) SetOnDelta(fn func(upserts []store.FileRecord, deletedPaths []string)) {
	idx.mu.Lock()
	idx.onDelta = fn
	idx.mu.Unlock()
}

func (idx *Indexer) SetNativeTagReader(fn func(string) ([]provider.NativeTag, error)) {
	idx.mu.Lock()
	idx.nativeTagReader = fn
	idx.mu.Unlock()
}

func (idx *Indexer) readNativeTags(path string) ([]provider.NativeTag, bool) {
	idx.mu.RLock()
	fn := idx.nativeTagReader
	idx.mu.RUnlock()
	if fn == nil {
		return nil, false
	}
	tags, err := fn(path)
	if err != nil {
		return nil, false
	}
	return tags, true
}

func (idx *Indexer) Status() Status {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return idx.status
}

func (idx *Indexer) shouldIgnore(name string) bool {
	if _, ok := idx.ignoreSet[name]; ok {
		return true
	}
	return false
}

func (idx *Indexer) shouldIgnorePath(fullPath, name string) bool {
	if idx.shouldIgnore(name) {
		return true
	}
	clean := filepath.Clean(fullPath)
	slash := filepath.ToSlash(clean)
	if strings.HasSuffix(slash, "/go/pkg/mod") || strings.Contains(slash, "/go/pkg/mod/") {
		return true
	}
	idx.mu.RLock()
	prefixes := idx.ignorePrefixes
	idx.mu.RUnlock()
	if len(prefixes) == 0 {
		return false
	}
	for _, pref := range prefixes {
		if pathEqualOrUnder(clean, pref, string(os.PathSeparator), false) {
			return true
		}
		if strings.ContainsRune(pref, '\\') && pathEqualOrUnder(fullPath, pref, `\`, true) {
			return true
		}
	}
	return false
}

func pathEqualOrUnder(path, root, sep string, fold bool) bool {
	equal := func(a, b string) bool {
		if fold {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	if equal(path, root) {
		return true
	}
	prefix := path[:min(len(path), len(root))]
	if len(path) <= len(root)+len(sep) || !equal(prefix, root) {
		return false
	}
	if path[len(root):len(root)+len(sep)] != sep {
		return false
	}
	return true
}

// isGitWorktreeDir reports whether dir is a linked Git worktree checkout
// (identified by a regular `.git` file whose gitdir points into `/.git/worktrees/`).
// Primary repositories have a `.git` directory and submodules point into `/.git/modules/`,
// so only duplicate worktree checkouts are skipped.
func isGitWorktreeDir(dir string) bool {
	gitPath := filepath.Join(dir, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil || info.IsDir() || !info.Mode().IsRegular() {
		return false
	}
	if info.Size() <= 0 || info.Size() > 4096 {
		return false
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return false
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "gitdir:") {
		return false
	}
	target := filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(line, "gitdir:")))
	return strings.Contains(target, "/.git/worktrees/")
}

// Run performs an initial baseline scan and then listens for incremental filesystem events.
func (idx *Indexer) Run(ctx context.Context) {
	idx.ScanAll(ctx)
	idx.Watch(ctx)
}

// Watch listens for incremental filesystem events under the configured roots.
func (idx *Indexer) Watch(ctx context.Context) {
	idx.watch(ctx, nil)
}

// WatchRoots listens for incremental filesystem events under the explicitly provided roots.
func (idx *Indexer) WatchRoots(ctx context.Context, roots []string) {
	if len(roots) == 0 {
		return
	}
	idx.watch(ctx, roots)
}

// ScanAll incrementally scans all configured roots, skipping unchanged files and only
// writing added/modified rows or removing deleted paths in batched SQLite transactions.
func (idx *Indexer) ScanAll(ctx context.Context) {
	idx.scanRoots(ctx, idx.effectiveRoots())
}

// ScanRoots incrementally scans the provided root directories without touching other configured roots.
func (idx *Indexer) ScanRoots(ctx context.Context, roots []string) {
	if len(roots) == 0 {
		return
	}
	idx.scanRoots(ctx, roots)
}

func (idx *Indexer) scanRoots(ctx context.Context, roots []string) {
	idx.mu.Lock()
	if idx.status.Indexing {
		idx.mu.Unlock()
		return
	}
	idx.status.Indexing = true
	hadInitial := idx.scannedOnce
	maxEntries := idx.maxEntries
	idx.mu.Unlock()
	idx.notifyStatus()

	scanStart := time.Now().Unix()
	backfillNativeTags := idx.store.NativeTagBackfillRequired(ctx)
	const batchSize = 512
	batch := make([]store.FileRecord, 0, batchSize)
	upsertedCount := 0
	deletedCount := 0
	batchesFlushed := 0
	seenEntries := 0
	scanFailed := false
	truncated := false

	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := idx.store.UpsertFiles(ctx, batch); err == nil {
			upsertedCount += len(batch)
		} else {
			scanFailed = true
		}
		batch = batch[:0]
		batchesFlushed++
		// Yield briefly between write batches on large scans to keep desktop UI & SSD responsive.
		if batchesFlushed > 1 {
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Millisecond):
			}
		}
	}

	visitedDirs := make(map[dirIdentity]struct{}, 256)
	for _, root := range roots {
		if root == "" {
			continue
		}
		if truncated || ctx.Err() != nil {
			break
		}
		cleanRoot := filepath.Clean(root)
		existing, fpErr := idx.store.ListFileFingerprints(ctx, string(provider.LocalHostID), cleanRoot)
		igStack := newIgnoreStack(cleanRoot)
		rootTruncated := false

		walkErr := filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				scanFailed = true
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			name := d.Name()
			isDir := d.IsDir()
			if path != cleanRoot {
				if idx.shouldIgnorePath(path, name) || (isDir && isGitWorktreeDir(path)) || igStack.Match(path, name, isDir) {
					if isDir {
						return filepath.SkipDir
					}
					return nil
				}
			}
			if maxEntries > 0 && seenEntries >= maxEntries {
				truncated = true
				rootTruncated = true
				return fs.SkipAll
			}
			seenEntries++
			info, err := d.Info()
			if err != nil {
				return nil
			}
			if isDir {
				// Deduplicate synced physical directories (e.g., iCloud Desktop & Documents)
				// so Quick Jump never surfaces duplicate entries for the same folder.
				if id, ok := physicalDirID(info); ok {
					if _, dup := visitedDirs[id]; dup {
						return filepath.SkipDir
					}
					visitedDirs[id] = struct{}{}
				}
				igStack.EnterDir(path)
			}

			recordName := name
			size := info.Size()
			mtimeNs := info.ModTime().UnixNano()
			ctimeNs := fileCTimeNs(info)
			if !isDir && icloud.IsPlaceholderName(name) {
				stubInfo, _ := icloud.ParsePlaceholderPath(path)
				if stubInfo.LogicalName != "" {
					recordName = stubInfo.LogicalName
				}
				size = stubInfo.LogicalSize
			}

			if fpErr == nil && existing != nil {
				if fp, ok := existing[path]; ok {
					delete(existing, path)
					if !backfillNativeTags && fp.Size == size && fp.ModTimeNs == mtimeNs && fp.CtimeNs == ctimeNs && fp.IsDir == isDir {
						return nil // unchanged: skip SQLite write completely
					}
				}
			}

			ext := ""
			if !isDir {
				ext = strings.ToLower(filepath.Ext(recordName))
			}
			nativeTags, nativeKnown := idx.readNativeTags(path)
			batch = append(batch, store.FileRecord{
				HostID:          string(provider.LocalHostID),
				Path:            path,
				ParentPath:      filepath.Dir(path),
				Name:            recordName,
				Ext:             ext,
				IsDir:           isDir,
				Size:            size,
				ModTimeNs:       mtimeNs,
				CtimeNs:         ctimeNs,
				IndexedAt:       scanStart,
				NativeTags:      nativeTags,
				NativeTagsKnown: nativeKnown,
			})
			if len(batch) >= batchSize {
				flush()
			}
			return nil
		})
		if walkErr != nil {
			scanFailed = true
		}
		flush()
		// Never prune stale entries when the walk was capped early; unvisited paths may still exist.
		if ctx.Err() == nil && !rootTruncated {
			if fpErr == nil && len(existing) > 0 {
				stale := make([]string, 0, len(existing))
				for p := range existing {
					stale = append(stale, p)
				}
				if err := idx.store.DeletePathsBatch(ctx, string(provider.LocalHostID), stale); err == nil {
					deletedCount += len(stale)
				} else {
					scanFailed = true
				}
			} else if fpErr != nil {
				_ = idx.store.PruneStale(ctx, string(provider.LocalHostID), cleanRoot, scanStart)
			}
		}
	}

	total := idx.store.TotalFiles(ctx, string(provider.LocalHostID))
	if backfillNativeTags && ctx.Err() == nil && !scanFailed && !truncated {
		_ = idx.store.CompleteNativeTagBackfill(ctx)
	}
	idx.mu.Lock()
	idx.status.Indexing = false
	idx.status.Indexed = total
	idx.status.LastScanAt = time.Now()
	idx.status.Truncated = truncated
	idx.scannedOnce = true
	idx.mu.Unlock()
	idx.notifyStatus()
	if upsertedCount > 0 || deletedCount > 0 || !hadInitial {
		idx.notify()
	}
}

func (idx *Indexer) watch(ctx context.Context, explicitRoots []string) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	defer watcher.Close()

	roots := explicitRoots
	if len(roots) == 0 {
		roots = idx.effectiveRoots()
	}

	watched := 0
	watchedDirs := make(map[dirIdentity]struct{}, 256)
	for _, root := range roots {
		if root == "" {
			continue
		}
		cleanRoot := filepath.Clean(root)
		igStack := newIgnoreStack(cleanRoot)
		_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			if path != cleanRoot && (idx.shouldIgnorePath(path, d.Name()) || isGitWorktreeDir(path) || igStack.Match(path, d.Name(), true)) {
				return filepath.SkipDir
			}
			if info, statErr := d.Info(); statErr == nil {
				if id, ok := physicalDirID(info); ok {
					if _, dup := watchedDirs[id]; dup {
						return filepath.SkipDir
					}
					watchedDirs[id] = struct{}{}
				}
			}
			igStack.EnterDir(path)
			if watched >= idx.maxWatches {
				return filepath.SkipDir
			}
			// Prioritize top 3 directory levels so watcher slots stay useful.
			rel, _ := filepath.Rel(cleanRoot, path)
			if rel != "." && strings.Count(rel, string(os.PathSeparator)) >= 3 {
				return filepath.SkipDir
			}
			if err := watcher.Add(path); err == nil {
				watched++
			}
			return nil
		})
	}

	idx.mu.Lock()
	idx.status.WatchingCnt = watched
	idx.mu.Unlock()

	pendingUpserts := make(map[string]struct{})
	pendingDeletes := make(map[string]struct{})
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	flushPending := func() {
		if len(pendingUpserts) == 0 && len(pendingDeletes) == 0 {
			return
		}
		now := time.Now().Unix()
		var upserts []store.FileRecord
		for p := range pendingUpserts {
			delete(pendingUpserts, p)
			name := filepath.Base(p)
			if idx.shouldIgnorePath(p, name) {
				continue
			}
			info, err := os.Stat(p)
			if err != nil {
				pendingDeletes[p] = struct{}{}
				continue
			}
			if idx.shouldIgnoreEventPath(p, info.IsDir()) {
				continue
			}
			recordName := name
			size := info.Size()
			if !info.IsDir() && icloud.IsPlaceholderName(name) {
				stubInfo, _ := icloud.ParsePlaceholderPath(p)
				if stubInfo.LogicalName != "" {
					recordName = stubInfo.LogicalName
				}
				size = stubInfo.LogicalSize
			}
			ext := ""
			if !info.IsDir() {
				ext = strings.ToLower(filepath.Ext(recordName))
			} else if watched < idx.maxWatches {
				if err := watcher.Add(p); err == nil {
					watched++
				}
			}
			nativeTags, nativeKnown := idx.readNativeTags(p)
			upserts = append(upserts, store.FileRecord{
				HostID:          string(provider.LocalHostID),
				Path:            p,
				ParentPath:      filepath.Dir(p),
				Name:            recordName,
				Ext:             ext,
				IsDir:           info.IsDir(),
				Size:            size,
				ModTimeNs:       info.ModTime().UnixNano(),
				CtimeNs:         fileCTimeNs(info),
				IndexedAt:       now,
				NativeTags:      nativeTags,
				NativeTagsKnown: nativeKnown,
			})
		}
		if len(upserts) > 0 {
			_ = idx.store.UpsertFiles(ctx, upserts)
		}
		var deletedPaths []string
		for p := range pendingDeletes {
			delete(pendingDeletes, p)
			deletedPaths = append(deletedPaths, p)
			_ = idx.store.DeletePath(ctx, string(provider.LocalHostID), p)
		}
		if len(upserts) == 0 && len(deletedPaths) == 0 {
			return
		}
		total := idx.store.TotalFiles(ctx, string(provider.LocalHostID))
		idx.mu.Lock()
		idx.status.Indexed = total
		deltaFn := idx.onDelta
		idx.mu.Unlock()
		if deltaFn != nil {
			deltaFn(upserts, deletedPaths)
		} else {
			idx.notify()
		}
	}

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-watcher.Events:
			if !ok {
				return
			}
			name := filepath.Base(ev.Name)
			if idx.shouldIgnorePath(ev.Name, name) {
				continue
			}
			if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
				pendingDeletes[ev.Name] = struct{}{}
				delete(pendingUpserts, ev.Name)
			}
			if ev.Op&(fsnotify.Create|fsnotify.Write) != 0 {
				pendingUpserts[ev.Name] = struct{}{}
				delete(pendingDeletes, ev.Name)
			}
		case <-watcher.Errors:
			// Ignore transient watch errors.
		case <-ticker.C:
			flushPending()
		}
	}
}

func (idx *Indexer) shouldIgnoreEventPath(fullPath string, isDir bool) bool {
	cleanPath := filepath.Clean(fullPath)
	for _, root := range idx.effectiveRoots() {
		if root == "" {
			continue
		}
		cleanRoot := filepath.Clean(root)
		if cleanPath == cleanRoot || strings.HasPrefix(cleanPath, cleanRoot+string(os.PathSeparator)) {
			if isDir && cleanPath != cleanRoot && isGitWorktreeDir(cleanPath) {
				return true
			}
			return isIgnoredByRepoRules(cleanRoot, cleanPath, isDir)
		}
	}
	return false
}

func (idx *Indexer) notify() {
	if idx.onUpdated != nil {
		idx.onUpdated()
	}
}

func (idx *Indexer) notifyStatus() {
	idx.mu.RLock()
	fn := idx.onStatusChanged
	idx.mu.RUnlock()
	if fn != nil {
		fn()
	}
}
