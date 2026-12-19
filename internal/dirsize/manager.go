package dirsize

import (
	"context"
	"path/filepath"
	"sync"
	"time"
)

const (
	updateDebounce = 150 * time.Millisecond
	sweepInterval  = 10 * time.Second
)

// ScanFunc performs one local directory size scan.
type ScanFunc func(context.Context, string, Budget) Result

// Options configures a Manager. Zero values receive production defaults.
type Options struct {
	Workers      int
	Budget       Budget
	CacheTTL     time.Duration
	RetryBackoff time.Duration
	Scan         ScanFunc
	OnUpdate     func()
}

type cacheEntry struct {
	bytes   int64
	expires time.Time
}

type sizeJob struct {
	path   string
	ctx    context.Context
	cancel context.CancelFunc
	queued bool
}

// Manager schedules directory size scans with bounded concurrency, deduplicates
// requests across tab scopes, and exposes a shared expiring cache.
type Manager struct {
	mu      sync.Mutex
	enabled bool
	opts    Options

	scopes map[string]map[string]struct{}
	wanted map[string]int
	cache  map[string]cacheEntry
	failed map[string]time.Time

	queue  []string
	jobs   map[string]*sizeJob
	wake   chan struct{}
	closed chan struct{}
	wg     sync.WaitGroup

	notifyMu    sync.Mutex
	notifyTimer *time.Timer
}

// NewManager creates and starts a directory size manager.
func NewManager(opts Options) *Manager {
	if opts.Workers <= 0 {
		opts.Workers = DefaultWorkers
	}
	opts.Budget = opts.Budget.normalized()
	if opts.CacheTTL <= 0 {
		opts.CacheTTL = DefaultCacheTTL
	}
	if opts.RetryBackoff <= 0 {
		opts.RetryBackoff = DefaultRetryBackoff
	}
	m := &Manager{
		enabled: true,
		opts:    opts,
		scopes:  make(map[string]map[string]struct{}),
		wanted:  make(map[string]int),
		cache:   make(map[string]cacheEntry),
		failed:  make(map[string]time.Time),
		jobs:    make(map[string]*sizeJob),
		wake:    make(chan struct{}, 1),
		closed:  make(chan struct{}),
	}
	for i := 0; i < opts.Workers; i++ {
		m.wg.Add(1)
		go m.worker()
	}
	m.wg.Add(1)
	go m.sweeper()
	return m
}

// SetEnabled turns background scans on or off. Disabling cancels all work and
// clears cached values; scope definitions are retained for re-enabling.
func (m *Manager) SetEnabled(enabled bool) {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.enabled == enabled {
		m.mu.Unlock()
		return
	}
	m.enabled = enabled
	m.cache = make(map[string]cacheEntry)
	m.failed = make(map[string]time.Time)
	m.cancelAllJobsLocked()
	if enabled {
		m.enqueueScopesLocked()
	}
	m.mu.Unlock()
}

// SetScopes replaces the full set of visible UI scopes. Paths referenced by any
// scope remain wanted; paths no longer referenced are cancelled.
func (m *Manager) SetScopes(scopes map[string][]string) {
	if m == nil {
		return
	}
	nextScopes := make(map[string]map[string]struct{}, len(scopes))
	for scope, paths := range scopes {
		set := make(map[string]struct{}, len(paths))
		for _, path := range paths {
			path = filepath.Clean(path)
			if path == "" || path == "." {
				continue
			}
			set[path] = struct{}{}
		}
		if len(set) > 0 {
			nextScopes[scope] = set
		}
	}

	m.mu.Lock()
	nextWanted := make(map[string]int)
	for _, paths := range nextScopes {
		for path := range paths {
			nextWanted[path]++
		}
	}
	for path := range m.jobs {
		if nextWanted[path] == 0 {
			m.removeJobLocked(path)
		}
	}
	m.scopes = nextScopes
	m.wanted = nextWanted
	if m.enabled {
		m.enqueueScopesLocked()
	}
	m.mu.Unlock()
}

// Lookup returns a fresh complete cached size.
func (m *Manager) Lookup(path string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	path = filepath.Clean(path)
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.enabled {
		return 0, false
	}
	entry, ok := m.cache[path]
	if !ok {
		return 0, false
	}
	if !entry.expires.After(now) {
		delete(m.cache, path)
		m.enqueueLocked(path)
		return 0, false
	}
	return entry.bytes, true
}

// Invalidate drops cached sizes for changed paths and their ancestors, then
// schedules a refresh when those paths are still visible. Descendant sizes stay
// valid: a change inside a directory does not alter its children's totals.
func (m *Manager) Invalidate(paths ...string) {
	if m == nil || len(paths) == 0 {
		return
	}
	cleaned := make([]string, 0, len(paths))
	for _, path := range paths {
		if path != "" {
			cleaned = append(cleaned, filepath.Clean(path))
		}
	}
	m.mu.Lock()
	for cached := range m.cache {
		for _, changed := range cleaned {
			if cacheAffectedByChange(cached, changed) {
				delete(m.cache, cached)
				delete(m.failed, cached)
				break
			}
		}
	}
	for path := range m.failed {
		for _, changed := range cleaned {
			if cacheAffectedByChange(path, changed) {
				delete(m.failed, path)
				break
			}
		}
	}
	for path := range m.jobs {
		for _, changed := range cleaned {
			if cacheAffectedByChange(path, changed) {
				m.removeJobLocked(path)
				break
			}
		}
	}
	if m.enabled {
		for path := range m.wanted {
			for _, changed := range cleaned {
				if cacheAffectedByChange(path, changed) {
					m.enqueueLocked(path)
					break
				}
			}
		}
	}
	m.mu.Unlock()
}

// Clear cancels pending work and clears all cached results while retaining scopes.
func (m *Manager) Clear() {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.cache = make(map[string]cacheEntry)
	m.failed = make(map[string]time.Time)
	m.cancelAllJobsLocked()
	m.mu.Unlock()
}

// Close stops all workers and releases manager resources.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.notifyMu.Lock()
	if m.notifyTimer != nil {
		m.notifyTimer.Stop()
		m.notifyTimer = nil
	}
	m.notifyMu.Unlock()

	m.mu.Lock()
	select {
	case <-m.closed:
		m.mu.Unlock()
		return
	default:
	}
	close(m.closed)
	m.cancelAllJobsLocked()
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) worker() {
	defer m.wg.Done()
	for {
		m.mu.Lock()
		job := m.nextJobLocked()
		m.mu.Unlock()
		if job == nil {
			select {
			case <-m.closed:
				return
			case <-m.wake:
				continue
			}
		}

		ctx, cancel := context.WithTimeout(job.ctx, m.opts.Budget.MaxDuration)
		result := Result{}
		if m.opts.Scan != nil {
			result = m.opts.Scan(ctx, job.path, m.opts.Budget)
		}
		cancel()

		notify := false
		m.mu.Lock()
		if m.jobs[job.path] == job {
			delete(m.jobs, job.path)
		}
		canceled := job.ctx.Err() != nil
		stillWanted := m.wanted[job.path] > 0
		if !canceled && stillWanted && result.Complete {
			m.publishLocked(result, job.path)
			notify = true
		} else if !canceled && stillWanted {
			m.failed[job.path] = time.Now()
		}
		job.cancel()
		m.mu.Unlock()
		if notify {
			m.signalUpdate()
		}
	}
}

func (m *Manager) sweeper() {
	defer m.wg.Done()
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.closed:
			return
		case now := <-ticker.C:
			m.mu.Lock()
			if m.enabled {
				for path := range m.wanted {
					if entry, ok := m.cache[path]; ok && !entry.expires.After(now) {
						m.enqueueLocked(path)
					}
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) nextJobLocked() *sizeJob {
	for len(m.queue) > 0 {
		path := m.queue[0]
		m.queue = m.queue[1:]
		job := m.jobs[path]
		if job == nil || !job.queued {
			continue
		}
		job.queued = false
		return job
	}
	return nil
}

func (m *Manager) enqueueScopesLocked() {
	for path := range m.wanted {
		m.enqueueLocked(path)
	}
}

func (m *Manager) enqueueLocked(path string) {
	if !m.enabled || m.wanted[path] == 0 {
		return
	}
	if entry, ok := m.cache[path]; ok && entry.expires.After(time.Now()) {
		return
	}
	if _, ok := m.jobs[path]; ok {
		return
	}
	if failedAt, ok := m.failed[path]; ok && time.Since(failedAt) < m.opts.RetryBackoff {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.jobs[path] = &sizeJob{path: path, ctx: ctx, cancel: cancel, queued: true}
	m.queue = append(m.queue, path)
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *Manager) publishLocked(result Result, root string) {
	now := time.Now()
	expires := now.Add(m.opts.CacheTTL)
	if result.Sizes != nil {
		for path, bytes := range result.Sizes {
			m.cache[filepath.Clean(path)] = cacheEntry{bytes: bytes, expires: expires}
			delete(m.failed, filepath.Clean(path))
		}
	}
	if _, ok := m.cache[root]; !ok {
		m.cache[root] = cacheEntry{bytes: result.Bytes, expires: expires}
	}
	for path := range m.cache {
		if job := m.jobs[path]; job != nil {
			job.cancel()
			delete(m.jobs, path)
		}
	}
}

func (m *Manager) removeJobLocked(path string) {
	if job := m.jobs[path]; job != nil {
		job.cancel()
		delete(m.jobs, path)
	}
}

func (m *Manager) cancelAllJobsLocked() {
	for path := range m.jobs {
		m.removeJobLocked(path)
	}
	m.queue = nil
}

func (m *Manager) signalUpdate() {
	if m.opts.OnUpdate == nil {
		return
	}
	m.notifyMu.Lock()
	if m.notifyTimer != nil {
		m.notifyMu.Unlock()
		return
	}
	m.notifyTimer = time.AfterFunc(updateDebounce, func() {
		m.notifyMu.Lock()
		m.notifyTimer = nil
		m.notifyMu.Unlock()
		select {
		case <-m.closed:
			return
		default:
		}
		m.opts.OnUpdate()
	})
	m.notifyMu.Unlock()
}

// cacheAffectedByChange reports whether a cached folder path is affected by a
// change at changed. Only the changed directory and its ancestors change size;
// cached descendants keep their totals.
func cacheAffectedByChange(cached, changed string) bool {
	return cached == changed || pathContains(cached, changed)
}

func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !filepath.IsAbs(rel) &&
		!startsWithParent(rel)
}

func startsWithParent(rel string) bool {
	return len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)
}
