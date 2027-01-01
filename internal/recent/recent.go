package recent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// TabKind identifies one of the three sub-tabs inside the Recent view.
type TabKind int

const (
	TabOpened TabKind = iota
	TabAdded
	TabModified
)

func (k TabKind) String() string {
	switch k {
	case TabOpened:
		return "opened"
	case TabAdded:
		return "added"
	case TabModified:
		return "modified"
	default:
		return "opened"
	}
}

// SectionKind identifies the mutually exclusive sliding time buckets.
type SectionKind int

const (
	SectionJustNow SectionKind = iota
	SectionToday
	SectionThisWeek
)

const (
	JustNowWindow = 5 * time.Minute
	TodayWindow   = 24 * time.Hour
	WeekWindow    = 7 * 24 * time.Hour
	DefaultLimit  = 200

	// recentCacheTTL bounds how long platform scans for Recently Added/Modified
	// are reused before querying the OS metadata index again.
	recentCacheTTL = 15 * time.Second
)

// Item pairs a resolved local file Entry with the timestamp relevant to the active sub-tab.
type Item struct {
	Entry     provider.Entry
	EventTime time.Time
}

// Section groups recent items falling into a single time bucket.
type Section struct {
	Kind  SectionKind
	Items []Item
}

type candidate struct {
	Path      string
	Timestamp time.Time
}

// SectionForAge maps an item's age (now - EventTime) to its sliding bucket.
// Future timestamps (slight clock skew) are treated as JustNow.
// Items strictly older than 7*24h return ok=false and must not be shown.
func SectionForAge(age time.Duration) (SectionKind, bool) {
	if age < 0 {
		age = 0
	}
	switch {
	case age < JustNowWindow:
		return SectionJustNow, true
	case age < TodayWindow:
		return SectionToday, true
	case age <= WeekWindow:
		return SectionThisWeek, true
	default:
		return 0, false
	}
}

// GroupItems sorts items newest-first, filters out anything older than WeekWindow,
// and groups them into non-empty time sections (JustNow -> Today -> ThisWeek).
func GroupItems(items []Item, now time.Time) []Section {
	if len(items) == 0 {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	sorted := make([]Item, 0, len(items))
	for _, it := range items {
		if it.EventTime.IsZero() {
			continue
		}
		if _, ok := SectionForAge(now.Sub(it.EventTime)); !ok {
			continue
		}
		sorted = append(sorted, it)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if !sorted[i].EventTime.Equal(sorted[j].EventTime) {
			return sorted[i].EventTime.After(sorted[j].EventTime)
		}
		return sorted[i].Entry.Path < sorted[j].Entry.Path
	})

	var buckets [3][]Item
	for _, it := range sorted {
		sec, ok := SectionForAge(now.Sub(it.EventTime))
		if !ok {
			continue
		}
		buckets[sec] = append(buckets[sec], it)
	}

	out := make([]Section, 0, 3)
	for _, kind := range []SectionKind{SectionJustNow, SectionToday, SectionThisWeek} {
		if len(buckets[kind]) > 0 {
			out = append(out, Section{
				Kind:  kind,
				Items: buckets[kind],
			})
		}
	}
	return out
}

// FilterItems filters items by whitespace-separated case-insensitive substrings
// matched against Entry.Name or Entry.Path.
func FilterItems(items []Item, query string) []Item {
	q := strings.TrimSpace(query)
	if q == "" {
		return items
	}
	tokens := strings.Fields(strings.ToLower(q))
	if len(tokens) == 0 {
		return items
	}
	out := make([]Item, 0, len(items))
	for _, it := range items {
		nameLower := strings.ToLower(it.Entry.Name)
		pathLower := strings.ToLower(it.Entry.Path)
		matched := true
		for _, tok := range tokens {
			if !strings.Contains(nameLower, tok) && !strings.Contains(pathLower, tok) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, it)
		}
	}
	return out
}

// AllowedPath reports whether path lies inside one of roots and does not traverse
// any hidden segment, ignored directory/file name, or (on macOS) .app bundle.
func AllowedPath(path string, roots []string, ignoreNames map[string]struct{}, isDarwin bool) bool {
	if strings.TrimSpace(path) == "" || len(roots) == 0 {
		return false
	}
	clean := filepath.Clean(path)
	var bestRel string
	foundRoot := false
	for _, rawRoot := range roots {
		if strings.TrimSpace(rawRoot) == "" {
			continue
		}
		root := filepath.Clean(rawRoot)
		rel, ok := relativeUnderRoot(root, clean)
		if !ok || rel == "" || rel == "." {
			continue
		}
		// Pick the most specific matching root so an explicit iCloud root inside
		// ~/Library/Mobile Documents is not rejected by "Library" in ignoreNames.
		if !foundRoot || len(rel) < len(bestRel) {
			bestRel = rel
			foundRoot = true
		}
	}
	if !foundRoot {
		return false
	}

	parts := strings.Split(filepath.ToSlash(bestRel), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
		if strings.HasPrefix(part, ".") {
			return false
		}
		if _, ignored := ignoreNames[part]; ignored {
			return false
		}
		if isDarwin && strings.HasSuffix(strings.ToLower(part), ".app") {
			return false
		}
	}
	return true
}

func relativeUnderRoot(root, target string) (string, bool) {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return "", false
	}
	if rel == "." || rel == ".." {
		return "", false
	}
	if strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || strings.HasPrefix(rel, "../") {
		return "", false
	}
	if filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

// NormalizeRoots cleans and deduplicates non-empty root directories.
func NormalizeRoots(roots []string) []string {
	seen := make(map[string]struct{}, len(roots))
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		clean := filepath.Clean(r)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

type cacheKey struct {
	kind  TabKind
	roots string
}

type cachedCollect struct {
	items    []Item
	loadedAt time.Time
	limit    int
}

// Service collects recent local files across platform metadata sources and Sonar's own open log.
type Service struct {
	store           *store.Store
	local           provider.FileProvider
	ignoreNames     map[string]struct{}
	rootsFn         func() []string
	nowFn           func() time.Time
	isDarwin        bool
	platformCollect func(ctx context.Context, kind TabKind, roots []string, since time.Time, ignoreNames map[string]struct{}, limit int) ([]candidate, error)

	cacheMu  sync.Mutex
	cache    map[cacheKey]cachedCollect
	cacheGen uint64
}

// Options configures a Service instance.
type Options struct {
	Store       *store.Store
	Local       provider.FileProvider
	IgnoreNames []string
	RootsFn     func() []string
	NowFn       func() time.Time
}

// New creates a new recent files Service.
func New(opts Options) *Service {
	names := opts.IgnoreNames
	if len(names) == 0 {
		names = config.DefaultIgnoreNames()
	}
	ignore := make(map[string]struct{}, len(names))
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n != "" {
			ignore[n] = struct{}{}
		}
	}
	nowFn := opts.NowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	rootsFn := opts.RootsFn
	if rootsFn == nil {
		rootsFn = func() []string {
			if home, err := os.UserHomeDir(); err == nil && home != "" {
				return []string{home}
			}
			return nil
		}
	}
	return &Service{
		store:           opts.Store,
		local:           opts.Local,
		ignoreNames:     ignore,
		rootsFn:         rootsFn,
		nowFn:           nowFn,
		isDarwin:        runtime.GOOS == "darwin",
		platformCollect: collectPlatformCandidates,
	}
}

// RecordOpen synchronously records an explicit local file open.
func (s *Service) RecordOpen(ctx context.Context, hostID provider.HostID, path string, at time.Time) error {
	if s == nil || s.store == nil || hostID != provider.LocalHostID || strings.TrimSpace(path) == "" {
		return nil
	}
	if at.IsZero() {
		at = s.nowFn()
	}
	return s.store.RecordFileOpen(ctx, string(hostID), path, at)
}

// RecordOpenAsync records an explicit local file open in a background goroutine.
func (s *Service) RecordOpenAsync(hostID provider.HostID, path string) {
	if s == nil || s.store == nil || hostID != provider.LocalHostID || strings.TrimSpace(path) == "" {
		return
	}
	now := s.nowFn()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = s.store.RecordFileOpen(ctx, string(hostID), path, now)
	}()
}

// Collect queries and resolves up to limit recent local files for kind within the past 7 days.
// Recently Added and Recently Modified results are briefly cached; Recently Opened is always
// read fresh so explicit opens recorded by Sonar appear immediately.
func (s *Service) Collect(ctx context.Context, kind TabKind, limit int) ([]Item, error) {
	return s.collect(ctx, kind, limit, false)
}

// CollectFresh bypasses and replaces any cached result for kind.
func (s *Service) CollectFresh(ctx context.Context, kind TabKind, limit int) ([]Item, error) {
	return s.collect(ctx, kind, limit, true)
}

func (s *Service) collect(ctx context.Context, kind TabKind, limit int, fresh bool) ([]Item, error) {
	if s == nil {
		return nil, nil
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	now := s.nowFn()
	roots := NormalizeRoots(s.rootsFn())
	if len(roots) == 0 {
		return nil, nil
	}
	if kind == TabOpened {
		return s.collectNow(ctx, kind, limit, now, roots)
	}

	key := cacheKey{kind: kind, roots: strings.Join(roots, "\x00")}
	var gen uint64
	if fresh {
		s.cacheMu.Lock()
		s.cacheGen++
		gen = s.cacheGen
		delete(s.cache, key)
		s.cacheMu.Unlock()
	} else {
		s.cacheMu.Lock()
		gen = s.cacheGen
		if ent, ok := s.cache[key]; ok && ent.limit >= limit {
			age := now.Sub(ent.loadedAt)
			if age >= 0 && age < recentCacheTTL {
				items := append([]Item(nil), ent.items[:min(limit, len(ent.items))]...)
				s.cacheMu.Unlock()
				return items, nil
			}
		}
		s.cacheMu.Unlock()
	}

	items, err := s.collectNow(ctx, kind, limit, now, roots)
	if err != nil {
		return items, err
	}
	s.cacheMu.Lock()
	if s.cacheGen == gen {
		if s.cache == nil {
			s.cache = make(map[cacheKey]cachedCollect)
		}
		s.cache[key] = cachedCollect{
			items:    append([]Item(nil), items...),
			loadedAt: now,
			limit:    limit,
		}
	}
	s.cacheMu.Unlock()
	return items, nil
}

func (s *Service) collectNow(ctx context.Context, kind TabKind, limit int, now time.Time, roots []string) ([]Item, error) {
	since := now.Add(-WeekWindow)

	merged := make(map[string]time.Time, limit*2)
	addCandidate := func(path string, ts time.Time) {
		if path == "" || ts.IsZero() {
			return
		}
		if now.Sub(ts) > WeekWindow {
			return
		}
		clean := filepath.Clean(path)
		if !AllowedPath(clean, roots, s.ignoreNames, s.isDarwin) {
			return
		}
		if prev, exists := merged[clean]; !exists || ts.After(prev) {
			merged[clean] = ts
		}
	}

	var firstErr error
	if kind == TabOpened && s.store != nil {
		recs, err := s.store.ListRecentOpens(ctx, string(provider.LocalHostID), since, limit*3)
		if err == nil {
			for _, rec := range recs {
				addCandidate(rec.Path, rec.OpenedAt)
			}
		} else {
			firstErr = err
		}
	}

	if s.platformCollect != nil {
		cands, err := s.platformCollect(ctx, kind, roots, since, s.ignoreNames, limit*3)
		if err == nil {
			for _, c := range cands {
				addCandidate(c.Path, c.Timestamp)
			}
		} else if firstErr == nil {
			firstErr = err
		}
	}

	if len(merged) == 0 {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, firstErr
	}

	cands := make([]candidate, 0, len(merged))
	for p, ts := range merged {
		cands = append(cands, candidate{Path: p, Timestamp: ts})
	}
	sort.Slice(cands, func(i, j int) bool {
		if !cands[i].Timestamp.Equal(cands[j].Timestamp) {
			return cands[i].Timestamp.After(cands[j].Timestamp)
		}
		return cands[i].Path < cands[j].Path
	})

	items := make([]Item, 0, min(limit, len(cands)))
	for _, c := range cands {
		if len(items) >= limit {
			break
		}
		if ctx.Err() != nil {
			return items, ctx.Err()
		}
		ent, ok := s.statCandidate(ctx, c.Path)
		if !ok {
			continue
		}
		eventTime := c.Timestamp
		switch kind {
		case TabModified:
			if !ent.ModTime.IsZero() {
				eventTime = ent.ModTime
			}
		case TabAdded:
			addedTime := ent.AddedTime()
			if !addedTime.IsZero() && addedTime.After(eventTime) {
				eventTime = addedTime
			} else if addedTime.IsZero() {
				ent.SetAddedTime(eventTime)
			}
		}
		if eventTime.IsZero() || now.Sub(eventTime) > WeekWindow {
			continue
		}
		items = append(items, Item{
			Entry:     ent,
			EventTime: eventTime,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].EventTime.Equal(items[j].EventTime) {
			return items[i].EventTime.After(items[j].EventTime)
		}
		return items[i].Entry.Path < items[j].Entry.Path
	})
	return items, nil
}

func (s *Service) statCandidate(ctx context.Context, path string) (provider.Entry, bool) {
	if s.local != nil {
		ent, err := s.local.Stat(ctx, path)
		if err != nil || ent.IsDir || ent.IsHidden {
			return provider.Entry{}, false
		}
		if s.isDarwin && strings.HasSuffix(strings.ToLower(ent.Name), ".app") {
			return provider.Entry{}, false
		}
		return ent, true
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return provider.Entry{}, false
	}
	name := filepath.Base(path)
	if strings.HasPrefix(name, ".") {
		return provider.Entry{}, false
	}
	if s.isDarwin && strings.HasSuffix(strings.ToLower(name), ".app") {
		return provider.Entry{}, false
	}
	return provider.Entry{
		HostID:  provider.LocalHostID,
		Path:    filepath.Clean(path),
		Name:    name,
		Ext:     strings.ToLower(filepath.Ext(name)),
		IsDir:   false,
		Size:    info.Size(),
		Mode:    uint32(info.Mode().Perm()),
		ModTime: info.ModTime(),
	}, true
}
