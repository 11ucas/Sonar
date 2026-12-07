package search

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// QueryMode denotes the parsed search scope prefix.
type QueryMode int

const (
	ModeAll      QueryMode = iota // Default: paths & filenames
	ModeDirsOnly                  // Prefix "/"
	ModeCategory                  // Prefix "#"
	ModeContent                   // Prefix "?"
	ModeHost                      // Prefix "@host"
)

// ParsedQuery represents a user query split into mode, optional filter, and search terms.
type ParsedQuery struct {
	Raw           string
	Mode          QueryMode
	Host          string
	Category      string
	CategoryExact bool
	Terms         string
}

// ParseQuery interprets prefix syntax: `/`, `#`, `?`, `@host`.
func ParseQuery(raw string) ParsedQuery {
	s := strings.TrimSpace(raw)
	q := ParsedQuery{Raw: raw, Mode: ModeAll, Terms: s}
	if s == "" {
		return q
	}
	switch s[0] {
	case '/':
		q.Mode = ModeDirsOnly
		q.Terms = strings.TrimSpace(s[1:])
	case '#':
		q.Mode = ModeCategory
		rest := strings.TrimSpace(s[1:])
		if strings.HasPrefix(rest, `"`) {
			if value, remainder, ok := parseQuotedPrefix(rest); ok {
				q.Category = strings.ToLower(strings.TrimSpace(value))
				q.CategoryExact = true
				q.Terms = strings.TrimSpace(remainder)
				break
			}
		}
		if sp := strings.IndexByte(rest, ' '); sp >= 0 {
			q.Category = strings.ToLower(rest[:sp])
			q.Terms = strings.TrimSpace(rest[sp+1:])
		} else {
			q.Category = strings.ToLower(rest)
			q.Terms = ""
		}
	case '?':
		q.Mode = ModeContent
		q.Terms = strings.TrimSpace(s[1:])
	case '@':
		q.Mode = ModeHost
		rest := strings.TrimSpace(s[1:])
		if sp := strings.IndexByte(rest, ' '); sp >= 0 {
			q.Host = strings.ToLower(rest[:sp])
			q.Terms = strings.TrimSpace(rest[sp+1:])
		} else {
			q.Host = strings.ToLower(rest)
			q.Terms = ""
		}
	}
	return q
}

func parseQuotedPrefix(value string) (string, string, bool) {
	if len(value) == 0 || value[0] != '"' {
		return "", "", false
	}
	var out strings.Builder
	escaped := false
	for i := 1; i < len(value); i++ {
		ch := value[i]
		if escaped {
			out.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			return out.String(), value[i+1:], true
		}
		out.WriteByte(ch)
	}
	return "", "", false
}

// Hit represents a ranked search match ready for UI display.
type Hit struct {
	HostID       provider.HostID
	Path         string
	DisplayPath  string
	Name         string
	IsDir        bool
	Size         int64
	CategoryID   string
	Tags         []string
	NativeTags   []provider.NativeTag
	Snippet      string
	Line         int
	Score        float64
	MatchIndices []int // rune offsets matched inside DisplayPath
}

type memEntry struct {
	hostID      string
	hostLower   string
	path        string
	displayPath string
	lowerPath   string
	lowerName   string
	name        string
	isDir       bool
	isASCII     bool
	size        int64
	depth       int
	lastSlash   int
	categoryID  string
	tags        []string
	tagsLower   string
	nativeTags  []provider.NativeTag
	nativeLower string
	frecNorm    float64
	baseScore   float64
}

const defaultTopCacheCap = 64

const (
	// The remaining score range is baseScore + fuzzyScore <= 1.0. A 1.5 gap
	// between exact native and exact AI tags makes the native-first rule strict
	// even when the AI-tagged file has a much better path/frecency score.
	nativeTagExactBoost   = 2.0
	nativeTagPartialBoost = 0.10
	aiTagExactBoost       = 0.5
)

var log1p25 = math.Log1p(25.0)

func nativeTagNames(tags []provider.NativeTag) []string {
	names := make([]string, len(tags))
	for i := range tags {
		names[i] = tags[i].Name
	}
	return names
}

func isASCIIString(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func computeFrecNorm(raw float64) float64 {
	if raw <= 0 {
		return 0
	}
	return math.Min(1.0, math.Log1p(raw)/log1p25)
}

func computeBaseScore(frecNorm float64, isDir bool, depth int) float64 {
	dirBonus := 0.0
	if isDir {
		dirBonus = 1.0
	}
	shallowBonus := 1.0 / float64(1+depth)
	return 0.30*frecNorm + 0.10*dirBonus + 0.05*shallowBonus
}

// Engine executes fast in-memory fuzzy path searches, FTS5 content lookups, and federated remote queries.
type Engine struct {
	store            *store.Store
	system           systemIndex
	searchRoots      []string
	reg              *provider.Registry
	homeDir          string
	icloudMobileDocs string
	excludePrefixes  []string
	mu               sync.RWMutex
	entries          []memEntry
	pathIndex        map[string]int // "hostID\x00path" -> index in entries
	frecency         map[string]float64
	defaultTopAll    []Hit
	defaultTopDirs   []Hit
	defaultTopValid  bool
}

func New(st *store.Store) *Engine {
	home, _ := os.UserHomeDir()
	return &Engine{
		store:     st,
		homeDir:   home,
		pathIndex: make(map[string]int),
		frecency:  make(map[string]float64),
	}
}

// SetICloudMobileDocs configures the Mobile Documents path used to format friendly
// iCloud Drive display paths in Quick Jump search results.
func (e *Engine) SetICloudMobileDocs(dir string) {
	e.mu.Lock()
	if strings.TrimSpace(dir) == "" {
		e.icloudMobileDocs = ""
	} else {
		e.icloudMobileDocs = filepath.Clean(dir)
	}
	e.mu.Unlock()
}

// SetExcludePrefixes configures absolute local path prefixes excluded from system search,
// known-file search, and live directory scans without touching the filesystem.
func (e *Engine) SetExcludePrefixes(prefixes ...string) {
	cleaned := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		if p = strings.TrimSpace(p); p != "" {
			cleaned = append(cleaned, filepath.Clean(p))
		}
	}
	e.mu.Lock()
	e.excludePrefixes = cleaned
	e.mu.Unlock()
}

func (e *Engine) isExcludedPath(target string) bool {
	if strings.TrimSpace(target) == "" {
		return false
	}
	e.mu.RLock()
	prefixes := e.excludePrefixes
	e.mu.RUnlock()
	if len(prefixes) == 0 {
		return false
	}
	clean := filepath.Clean(target)
	for _, pref := range prefixes {
		if icloud.IsUnderMobileDocs(pref, clean) {
			return true
		}
	}
	return false
}

// RemovePathPrefix purges all cached in-memory search entries and frecency records
// for hostID equal to or inside prefix.
func (e *Engine) RemovePathPrefix(hostID, prefix string) {
	if strings.TrimSpace(prefix) == "" {
		return
	}
	cleanPref := filepath.Clean(prefix)
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(e.entries) > 0 {
		kept := make([]memEntry, 0, len(e.entries))
		pathIdx := make(map[string]int, len(e.entries))
		for _, ent := range e.entries {
			if ent.hostID == hostID && icloud.IsUnderMobileDocs(cleanPref, ent.path) {
				continue
			}
			pathIdx[ent.hostID+"\x00"+ent.path] = len(kept)
			kept = append(kept, ent)
		}
		e.entries = kept
		e.pathIndex = pathIdx
		e.defaultTopValid = false
	}
	for k := range e.frecency {
		prefixHost := hostID + "\x00"
		if strings.HasPrefix(k, prefixHost) && icloud.IsUnderMobileDocs(cleanPref, k[len(prefixHost):]) {
			delete(e.frecency, k)
		}
	}
}

// SetRegistry binds the provider registry to enable federated cross-host queries (@host / @all).
func (e *Engine) SetRegistry(reg *provider.Registry) {
	e.mu.Lock()
	e.reg = reg
	e.mu.Unlock()
}

// Reload refreshes the in-memory path & frecency snapshot from SQLite.
func (e *Engine) Reload(ctx context.Context) error {
	records, err := e.store.LoadAllPaths(ctx)
	if err != nil {
		return err
	}
	frec, err := e.store.LoadFrecency(ctx)
	if err != nil {
		return err
	}

	entries := make([]memEntry, 0, len(records))
	pathIdx := make(map[string]int, len(records))
	for _, r := range records {
		if r.HostID == string(provider.LocalHostID) && e.isExcludedPath(r.Path) {
			continue
		}
		key := r.HostID + "\x00" + r.Path
		me := e.buildMemEntry(r, frec[key])
		pathIdx[key] = len(entries)
		entries = append(entries, me)
	}

	topAll, topDirs := buildDefaultTopCaches(entries, defaultTopCacheCap)

	e.mu.Lock()
	e.entries = entries
	e.pathIndex = pathIdx
	e.frecency = frec
	e.defaultTopAll = topAll
	e.defaultTopDirs = topDirs
	e.defaultTopValid = true
	e.mu.Unlock()
	return nil
}

func (e *Engine) buildMemEntry(r store.FileRecord, frecRaw float64) memEntry {
	e.mu.RLock()
	icloudMD := e.icloudMobileDocs
	e.mu.RUnlock()
	return e.buildMemEntryWithICloud(r, frecRaw, icloudMD)
}

func (e *Engine) buildMemEntryLocked(r store.FileRecord, frecRaw float64) memEntry {
	return e.buildMemEntryWithICloud(r, frecRaw, e.icloudMobileDocs)
}

func (e *Engine) buildMemEntryWithICloud(r store.FileRecord, frecRaw float64, icloudMD string) memEntry {
	disp := r.Path
	if r.HostID == string(provider.LocalHostID) && icloudMD != "" {
		if compact, ok := icloud.CompactDisplayPath(icloudMD, r.Path, "iCloud Drive", i18n.LangEN); ok {
			disp = compact
		}
	}
	if disp == r.Path && e.homeDir != "" && strings.HasPrefix(disp, e.homeDir) {
		disp = "~" + disp[len(e.homeDir):]
	}
	if e.reg != nil {
		if fs, ok := e.reg.Get(provider.HostID(r.HostID)); ok {
			if formatter, ok := fs.(interface{ DisplayPath(string) string }); ok {
				disp = formatter.DisplayPath(r.Path)
			}
		}
	}
	isCloudStub := r.HostID == string(provider.LocalHostID) && icloud.IsPlaceholderName(filepath.Base(r.Path))
	catID := r.CategoryID
	tags := r.Tags
	if !r.IsDir && catID == "" && !isCloudStub {
		if rc, rt := store.RuleClassifyPath(r.Path, r.Name, r.Ext); rc != "" {
			catID = rc
			if len(tags) == 0 && rt != "" {
				tags = []string{rt}
			}
		}
	}
	depth := strings.Count(disp, "/") + strings.Count(disp, "\\")
	frecNorm := computeFrecNorm(frecRaw)
	ascii := isASCIIString(disp)
	return memEntry{
		hostID:      r.HostID,
		hostLower:   strings.ToLower(r.HostID),
		path:        r.Path,
		displayPath: disp,
		lowerPath:   strings.ToLower(disp),
		lowerName:   strings.ToLower(r.Name),
		name:        r.Name,
		isDir:       r.IsDir,
		isASCII:     ascii,
		size:        r.Size,
		depth:       depth,
		lastSlash:   strings.LastIndexAny(disp, "/\\"),
		categoryID:  strings.ToLower(catID),
		tags:        tags,
		tagsLower:   strings.ToLower(strings.Join(tags, " ")),
		nativeTags:  r.NativeTags,
		nativeLower: strings.ToLower(strings.Join(nativeTagNames(r.NativeTags), " ")),
		frecNorm:    frecNorm,
		baseScore:   computeBaseScore(frecNorm, r.IsDir, depth),
	}
}

// ApplyDelta incrementally applies filesystem upserts and deletions to the in-memory
// search index in O(K) without reloading all paths from SQLite.
func (e *Engine) ApplyDelta(hostID string, upserts []store.FileRecord, deletedPaths []string) {
	if len(upserts) == 0 && len(deletedPaths) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.pathIndex == nil {
		e.pathIndex = make(map[string]int, len(e.entries))
		for i, ent := range e.entries {
			e.pathIndex[ent.hostID+"\x00"+ent.path] = i
		}
	}

	for _, r := range upserts {
		if r.HostID == "" {
			r.HostID = hostID
		}
		key := r.HostID + "\x00" + r.Path
		me := e.buildMemEntryLocked(r, e.frecency[key])
		if idx, ok := e.pathIndex[key]; ok {
			// Preserve existing AI category/tags when watcher only observed a file stat update.
			if r.CategoryID == "" && e.entries[idx].categoryID != "" {
				me.categoryID = e.entries[idx].categoryID
				me.tags = e.entries[idx].tags
				me.tagsLower = e.entries[idx].tagsLower
			}
			if !r.NativeTagsKnown {
				me.nativeTags = e.entries[idx].nativeTags
				me.nativeLower = e.entries[idx].nativeLower
			}
			e.entries[idx] = me
		} else {
			e.pathIndex[key] = len(e.entries)
			e.entries = append(e.entries, me)
		}
	}

	if len(deletedPaths) > 0 {
		var dirPrefixes []string
		for _, p := range deletedPaths {
			key := hostID + "\x00" + p
			if idx, ok := e.pathIndex[key]; ok {
				wasDir := e.entries[idx].isDir
				delete(e.pathIndex, key)
				last := len(e.entries) - 1
				if idx != last {
					moved := e.entries[last]
					e.entries[idx] = moved
					e.pathIndex[moved.hostID+"\x00"+moved.path] = idx
				}
				e.entries = e.entries[:last]
				if wasDir {
					dirPrefixes = append(dirPrefixes, strings.TrimRight(p, "/")+"/")
				}
			} else {
				dirPrefixes = append(dirPrefixes, strings.TrimRight(p, "/")+"/")
			}
		}
		if len(dirPrefixes) > 0 {
			for i := len(e.entries) - 1; i >= 0; i-- {
				ent := e.entries[i]
				if ent.hostID != hostID {
					continue
				}
				matched := false
				for _, pref := range dirPrefixes {
					if strings.HasPrefix(ent.path, pref) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
				key := ent.hostID + "\x00" + ent.path
				delete(e.pathIndex, key)
				last := len(e.entries) - 1
				if i != last {
					moved := e.entries[last]
					e.entries[i] = moved
					e.pathIndex[moved.hostID+"\x00"+moved.path] = i
				}
				e.entries = e.entries[:last]
			}
		}
	}

	e.defaultTopValid = false
}

func (e *Engine) updateEntryFrecencyLocked(key string, raw float64) {
	if idx, ok := e.pathIndex[key]; ok && idx >= 0 && idx < len(e.entries) {
		ent := &e.entries[idx]
		ent.frecNorm = computeFrecNorm(raw)
		ent.baseScore = computeBaseScore(ent.frecNorm, ent.isDir, ent.depth)
	}
	e.defaultTopValid = false
}

// RecordVisit persists a frecency bump and updates the in-memory cache immediately.
func (e *Engine) RecordVisit(ctx context.Context, hostID provider.HostID, path string) {
	_ = e.store.RecordVisit(ctx, string(hostID), path)
	key := string(hostID) + "\x00" + path
	e.mu.Lock()
	next := e.frecency[key] + 1.0
	e.frecency[key] = next
	e.updateEntryFrecencyLocked(key, next)
	e.mu.Unlock()
}

// RecordVisitAsync updates the in-memory frecency cache and persists to SQLite off the UI thread.
func (e *Engine) RecordVisitAsync(hostID provider.HostID, path string) {
	go func() {
		key := string(hostID) + "\x00" + path
		e.mu.Lock()
		next := e.frecency[key] + 1.0
		e.frecency[key] = next
		e.updateEntryFrecencyLocked(key, next)
		e.mu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = e.store.RecordVisit(ctx, string(hostID), path)
	}()
}

// FastDefaultHits returns cached top frecency/shallow hits in O(K) (~microseconds)
// when the precomputed cache is valid and rawQuery has no search terms ("" or "/").
func (e *Engine) FastDefaultHits(rawQuery string, limit int) ([]Hit, bool) {
	if limit <= 0 {
		limit = 30
	}
	if limit > defaultTopCacheCap {
		return nil, false
	}
	pq := ParseQuery(rawQuery)
	if pq.Terms != "" || (pq.Mode != ModeAll && pq.Mode != ModeDirsOnly) {
		return nil, false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if !e.defaultTopValid {
		return nil, false
	}
	src := e.defaultTopAll
	if pq.Mode == ModeDirsOnly {
		src = e.defaultTopDirs
	}
	n := min(limit, len(src))
	out := make([]Hit, n)
	copy(out, src[:n])
	return out, true
}

// Search executes a query across local index, offline snapshots, and (for @host/@all) live federated remote daemons.
func (e *Engine) Search(ctx context.Context, rawQuery string, limit int) []Hit {
	if limit <= 0 {
		limit = 30
	}
	pq := ParseQuery(rawQuery)

	if pq.Mode != ModeHost {
		return e.SearchLocalOnly(ctx, rawQuery, limit)
	}

	// Federated search: fan out in parallel to matching online remote daemons (800ms budget)
	// and merge with local / cached offline snapshot hits.
	e.mu.RLock()
	reg := e.reg
	e.mu.RUnlock()

	liveHosts := make(map[provider.HostID]bool)
	var remoteHits []Hit

	if reg != nil {
		sps := reg.SearchProviders()
		var matching []provider.SearchProvider
		for _, sp := range sps {
			if pq.Host == "" || pq.Host == "all" ||
				strings.Contains(strings.ToLower(string(sp.HostID())), pq.Host) ||
				strings.Contains(strings.ToLower(sp.DisplayName()), pq.Host) {
				matching = append(matching, sp)
			}
		}

		if len(matching) > 0 {
			fctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
			defer cancel()

			var wg sync.WaitGroup
			var mu sync.Mutex
			for _, sp := range matching {
				wg.Add(1)
				go func(p provider.SearchProvider) {
					defer wg.Done()
					rh, err := p.RemoteSearch(fctx, pq.Terms, limit)
					if err != nil {
						return
					}
					mu.Lock()
					liveHosts[p.HostID()] = true
					for _, h := range rh {
						remoteHits = append(remoteHits, Hit{
							HostID:       h.HostID,
							Path:         h.Path,
							DisplayPath:  h.DisplayPath,
							Name:         h.Name,
							IsDir:        h.IsDir,
							Size:         h.Size,
							CategoryID:   h.CategoryID,
							Tags:         h.Tags,
							NativeTags:   h.NativeTags,
							Snippet:      h.Snippet,
							Score:        h.Score,
							MatchIndices: h.MatchIndices,
						})
					}
					mu.Unlock()
				}(sp)
			}
			wg.Wait()
		}
	}

	// Include local hits (when @all or @local) and offline cached snapshots for hosts that didn't respond live.
	localAndSnapshots := e.SearchLocalOnly(ctx, rawQuery, limit)
	merged := make([]Hit, 0, len(remoteHits)+len(localAndSnapshots))
	merged = append(merged, remoteHits...)
	for _, h := range localAndSnapshots {
		if liveHosts[h.HostID] {
			continue // prefer live results over cached snapshot for the same online host
		}
		merged = append(merged, h)
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Score != merged[j].Score {
			return merged[i].Score > merged[j].Score
		}
		return len(merged[i].DisplayPath) < len(merged[j].DisplayPath)
	})
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return merged
}

type scoredCandidate struct {
	idx     int
	score   float64
	dispLen int
}

// worseCandidate reports whether a ranks strictly lower than b (so a belongs closer to the min-heap root).
func worseCandidate(a, b scoredCandidate) bool {
	if a.score != b.score {
		return a.score < b.score
	}
	return a.dispLen > b.dispLen
}

type topKHeap struct {
	items []scoredCandidate
	limit int
}

func newTopKHeap(limit int) topKHeap {
	return topKHeap{
		items: make([]scoredCandidate, 0, limit),
		limit: limit,
	}
}

func (h *topKHeap) full() bool {
	return len(h.items) >= h.limit
}

func (h *topKHeap) minScore() float64 {
	return h.items[0].score
}

func (h *topKHeap) push(cand scoredCandidate) {
	if len(h.items) < h.limit {
		h.items = append(h.items, cand)
		h.siftUp(len(h.items) - 1)
		return
	}
	if worseCandidate(h.items[0], cand) {
		h.items[0] = cand
		h.siftDown(0)
	}
}

func (h *topKHeap) siftUp(i int) {
	for i > 0 {
		parent := (i - 1) / 2
		if !worseCandidate(h.items[i], h.items[parent]) {
			break
		}
		h.items[i], h.items[parent] = h.items[parent], h.items[i]
		i = parent
	}
}

func (h *topKHeap) siftDown(i int) {
	n := len(h.items)
	for {
		left := 2*i + 1
		if left >= n {
			break
		}
		worst := left
		if right := left + 1; right < n && worseCandidate(h.items[right], h.items[left]) {
			worst = right
		}
		if !worseCandidate(h.items[worst], h.items[i]) {
			break
		}
		h.items[i], h.items[worst] = h.items[worst], h.items[i]
		i = worst
	}
}

func (h *topKHeap) sortedDesc() []scoredCandidate {
	out := h.items
	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].dispLen < out[j].dispLen
	})
	return out
}

func hitFromEntry(ent *memEntry, score float64, matchIdx []int) Hit {
	return Hit{
		HostID:       provider.HostID(ent.hostID),
		Path:         ent.path,
		DisplayPath:  ent.displayPath,
		Name:         ent.name,
		IsDir:        ent.isDir,
		Size:         ent.size,
		CategoryID:   ent.categoryID,
		Tags:         ent.tags,
		NativeTags:   ent.nativeTags,
		Score:        score,
		MatchIndices: matchIdx,
	}
}

func buildDefaultTopCaches(entries []memEntry, capK int) ([]Hit, []Hit) {
	hAll := newTopKHeap(capK)
	hDirs := newTopKHeap(capK)
	const emptyFuzzyPart = 0.55 * 0.5

	for i := range entries {
		ent := &entries[i]
		score := emptyFuzzyPart + ent.baseScore
		cand := scoredCandidate{idx: i, score: score, dispLen: len(ent.displayPath)}
		if !hAll.full() || worseCandidate(hAll.items[0], cand) {
			hAll.push(cand)
		}
		if ent.isDir && (!hDirs.full() || worseCandidate(hDirs.items[0], cand)) {
			hDirs.push(cand)
		}
	}

	allSorted := hAll.sortedDesc()
	topAll := make([]Hit, len(allSorted))
	for i, c := range allSorted {
		topAll[i] = hitFromEntry(&entries[c.idx], c.score, nil)
	}
	dirsSorted := hDirs.sortedDesc()
	topDirs := make([]Hit, len(dirsSorted))
	for i, c := range dirsSorted {
		topDirs[i] = hitFromEntry(&entries[c.idx], c.score, nil)
	}
	return topAll, topDirs
}

type compiledToken struct {
	raw     string
	runes   []rune
	isASCII bool
}

// SearchLocalOnly searches only this node's SQLite/in-memory index (no remote fan-out).
func (e *Engine) SearchLocalOnly(ctx context.Context, rawQuery string, limit int) []Hit {
	if limit <= 0 {
		limit = 30
	}
	pq := ParseQuery(rawQuery)

	if pq.Mode == ModeContent {
		return e.searchContent(ctx, pq.Terms, limit)
	}

	terms := strings.ToLower(pq.Terms)
	rawTokens := strings.Fields(terms)

	// Fast O(K) path when the precomputed top-K cache for "" or "/" is valid.
	if len(rawTokens) == 0 && limit <= defaultTopCacheCap && (pq.Mode == ModeAll || pq.Mode == ModeDirsOnly) {
		if cached, ok := e.FastDefaultHits(rawQuery, limit); ok {
			return cached
		}
	}

	var tokens []compiledToken
	if len(rawTokens) > 0 {
		tokens = make([]compiledToken, len(rawTokens))
		for i, tok := range rawTokens {
			ascii := isASCIIString(tok)
			var runes []rune
			if !ascii {
				runes = []rune(tok)
			}
			tokens[i] = compiledToken{raw: tok, runes: runes, isASCII: ascii}
		}
	}

	e.mu.RLock()
	entries := e.entries

	// If this is an empty-terms default query and cache was invalidated, rebuild and cache it.
	if len(tokens) == 0 && (pq.Mode == ModeAll || pq.Mode == ModeDirsOnly) && !e.defaultTopValid {
		topAll, topDirs := buildDefaultTopCaches(entries, defaultTopCacheCap)
		src := topAll
		if pq.Mode == ModeDirsOnly {
			src = topDirs
		}
		var out []Hit
		if limit <= defaultTopCacheCap {
			n := min(limit, len(src))
			out = make([]Hit, n)
			copy(out, src[:n])
		}
		e.mu.RUnlock()

		// Populate cache opportunistically under write lock if entries slice wasn't replaced concurrently.
		e.mu.Lock()
		if !e.defaultTopValid && len(e.entries) == len(entries) {
			e.defaultTopAll = topAll
			e.defaultTopDirs = topDirs
			e.defaultTopValid = true
		}
		e.mu.Unlock()

		if out != nil {
			return out
		}
		// Fallback for limit > defaultTopCacheCap: re-acquire RLock and run general top-K scan below.
		e.mu.RLock()
		entries = e.entries
	}

	h := newTopKHeap(limit)
	const emptyFuzzyPart = 0.55 * 0.5
	invTokens := 0.0
	if len(tokens) > 0 {
		invTokens = 0.55 / float64(len(tokens))
	}

	for i := range entries {
		if i&8191 == 0 && ctx.Err() != nil {
			e.mu.RUnlock()
			return nil
		}
		ent := &entries[i]

		tagBoost := 0.0
		switch pq.Mode {
		case ModeDirsOnly:
			if !ent.isDir {
				continue
			}
		case ModeCategory:
			if pq.Category != "" {
				aiExact := strings.EqualFold(ent.categoryID, pq.Category)
				if !aiExact {
					for _, tag := range ent.tags {
						if strings.EqualFold(strings.TrimSpace(tag), pq.Category) {
							aiExact = true
							break
						}
					}
				}
				nativeExact := false
				for _, tag := range ent.nativeTags {
					if strings.EqualFold(strings.TrimSpace(tag.Name), pq.Category) {
						nativeExact = true
						break
					}
				}
				aiMatched := aiExact || strings.Contains(ent.categoryID, pq.Category) || strings.Contains(ent.tagsLower, pq.Category)
				nativeMatched := nativeExact || strings.Contains(ent.nativeLower, pq.Category)
				if pq.CategoryExact {
					aiMatched = aiExact
					nativeMatched = nativeExact
				}
				if !aiMatched && !nativeMatched {
					continue
				}
				switch {
				case nativeExact:
					tagBoost = nativeTagExactBoost
				case nativeMatched:
					tagBoost = nativeTagPartialBoost
				case aiExact:
					tagBoost = aiTagExactBoost
				}
			}
		case ModeHost:
			if pq.Host != "" && pq.Host != "all" && !strings.Contains(ent.hostLower, pq.Host) {
				continue
			}
		}

		if len(tokens) == 0 {
			score := emptyFuzzyPart + ent.baseScore
			score += tagBoost
			cand := scoredCandidate{idx: i, score: score, dispLen: len(ent.displayPath)}
			if !h.full() || worseCandidate(h.items[0], cand) {
				h.push(cand)
			}
			continue
		}

		// Upper-bound pruning: fuzzyScore <= 1.0 so total <= 0.55 + ent.baseScore.
		upper := 0.55 + ent.baseScore
		upper += tagBoost
		if h.full() && upper < h.minScore() {
			continue
		}

		ok := true
		totalTokenScore := 0.0
		for k := range tokens {
			tok := &tokens[k]
			var sc float64
			var matched bool
			if ent.isASCII && tok.isASCII {
				sc, matched = fuzzyScoreASCII(ent.lowerPath, ent.displayPath, ent.lastSlash, tok.raw)
			} else {
				pRunes := tok.runes
				if pRunes == nil {
					pRunes = []rune(tok.raw)
				}
				sc, _, matched = fuzzyMatchPathRunes(ent.lowerPath, ent.displayPath, pRunes, false)
			}
			if !matched {
				ok = false
				break
			}
			totalTokenScore += sc
		}
		if !ok {
			continue
		}

		total := totalTokenScore*invTokens + ent.baseScore
		total += tagBoost
		cand := scoredCandidate{idx: i, score: total, dispLen: len(ent.displayPath)}
		if !h.full() || worseCandidate(h.items[0], cand) {
			h.push(cand)
		}
	}

	winners := h.sortedDesc()
	hits := make([]Hit, len(winners))
	for i, w := range winners {
		ent := &entries[w.idx]
		var matchedIdx []int
		if len(tokens) > 0 {
			for k := range tokens {
				tok := &tokens[k]
				if ent.isASCII && tok.isASCII {
					matchedIdx = appendASCIIIndices(matchedIdx, ent.lowerPath, tok.raw)
				} else {
					pRunes := tok.runes
					if pRunes == nil {
						pRunes = []rune(tok.raw)
					}
					_, idxs, _ := fuzzyMatchPathRunes(ent.lowerPath, ent.displayPath, pRunes, true)
					matchedIdx = append(matchedIdx, idxs...)
				}
			}
		}
		hits[i] = hitFromEntry(ent, w.score, matchedIdx)
	}
	e.mu.RUnlock()
	return hits
}

func (e *Engine) searchContent(ctx context.Context, terms string, limit int) []Hit {
	contentHits, err := e.store.SearchContent(ctx, terms, limit)
	if err != nil {
		return nil
	}
	out := make([]Hit, 0, len(contentHits))
	for _, ch := range contentHits {
		disp := ch.Path
		if e.homeDir != "" && strings.HasPrefix(disp, e.homeDir) {
			disp = "~" + disp[len(e.homeDir):]
		}
		out = append(out, Hit{
			HostID:      provider.HostID(ch.HostID),
			Path:        ch.Path,
			DisplayPath: disp,
			Name:        ch.Title,
			Snippet:     ch.Snippet,
			Score:       1.0 / (1.0 + math.Abs(ch.Rank)),
		})
	}
	return out
}

// fuzzyScoreASCII performs zero-allocation path-aware subsequence scoring for pure ASCII
// targets and patterns, matching the exact scoring formula of fuzzyMatchPath.
func fuzzyScoreASCII(lowerTarget, origTarget string, lastSlash int, lowerPattern string) (float64, bool) {
	pLen := len(lowerPattern)
	if pLen == 0 {
		return 0.5, true
	}
	tLen := len(lowerTarget)
	if pLen > tLen {
		return 0, false
	}

	pIdx := 0
	firstPos := -1
	prevPos := -2
	points := 0.0

	for i := 0; i < tLen && pIdx < pLen; i++ {
		if tLen-i < pLen-pIdx {
			return 0, false
		}
		if lowerTarget[i] == lowerPattern[pIdx] {
			points += 2.0
			if pIdx == 0 {
				firstPos = i
			} else if i == prevPos+1 {
				points += 4.0
			}
			if i == 0 || isBoundaryASCII(origTarget[i-1], origTarget[i]) {
				points += 3.0
			}
			if i > lastSlash {
				points += 1.0
			}
			prevPos = i
			pIdx++
		}
	}
	if pIdx < pLen {
		return 0, false
	}

	maxPossible := float64(pLen) * 10.0
	span := float64(prevPos - firstPos + 1)
	compactness := float64(pLen) / span
	norm := (points / maxPossible) * (0.7 + 0.3*compactness)
	if norm > 1.0 {
		norm = 1.0
	}
	return norm, true
}

func appendASCIIIndices(dst []int, lowerTarget, lowerPattern string) []int {
	pIdx := 0
	for i := 0; i < len(lowerTarget) && pIdx < len(lowerPattern); i++ {
		if lowerTarget[i] == lowerPattern[pIdx] {
			dst = append(dst, i)
			pIdx++
		}
	}
	return dst
}

func isBoundaryASCII(prev, cur byte) bool {
	if prev == '/' || prev == '\\' || prev == '-' || prev == '_' || prev == '.' || prev == ' ' {
		return true
	}
	return prev >= 'a' && prev <= 'z' && cur >= 'A' && cur <= 'Z'
}

// fuzzyMatchPath performs path-aware subsequence matching (great for queries like "sf/int/pv").
// Returns normalized score in (0, 1], matched rune positions, and match boolean.
func fuzzyMatchPath(lowerTarget, origTarget, lowerPattern string) (float64, []int, bool) {
	if lowerPattern == "" {
		return 0.5, nil, true
	}
	return fuzzyMatchPathRunes(lowerTarget, origTarget, []rune(lowerPattern), true)
}

func fuzzyMatchPathRunes(lowerTarget, origTarget string, pRunes []rune, needIndices bool) (float64, []int, bool) {
	if len(pRunes) == 0 {
		return 0.5, nil, true
	}
	tRunes := []rune(lowerTarget)
	if len(pRunes) > len(tRunes) {
		return 0, nil, false
	}

	var idxs []int
	if needIndices {
		idxs = make([]int, 0, len(pRunes))
	}
	oRunes := []rune(origTarget)

	pIdx := 0
	firstPos := -1
	prevPos := -2
	lastSlash := -1
	for i := len(tRunes) - 1; i >= 0; i-- {
		if tRunes[i] == '/' || tRunes[i] == '\\' {
			lastSlash = i
			break
		}
	}

	points := 0.0
	for i := 0; i < len(tRunes) && pIdx < len(pRunes); i++ {
		if len(tRunes)-i < len(pRunes)-pIdx {
			return 0, nil, false
		}
		if tRunes[i] == pRunes[pIdx] {
			if needIndices {
				idxs = append(idxs, i)
			}
			points += 2.0
			if pIdx == 0 {
				firstPos = i
			} else if i == prevPos+1 {
				points += 4.0
			}
			if i == 0 || isBoundary(oRunes, i) {
				points += 3.0
			}
			if i > lastSlash {
				points += 1.0
			}
			prevPos = i
			pIdx++
		}
	}
	if pIdx < len(pRunes) {
		return 0, nil, false
	}

	maxPossible := float64(len(pRunes)) * 10.0
	span := float64(prevPos - firstPos + 1)
	compactness := float64(len(pRunes)) / span
	norm := (points / maxPossible) * (0.7 + 0.3*compactness)
	if norm > 1.0 {
		norm = 1.0
	}
	return norm, idxs, true
}

func isBoundary(runes []rune, pos int) bool {
	if pos <= 0 || pos >= len(runes) {
		return false
	}
	prev := runes[pos-1]
	cur := runes[pos]
	if prev == '/' || prev == '\\' || prev == '-' || prev == '_' || prev == '.' || prev == ' ' {
		return true
	}
	if unicode.IsLower(prev) && unicode.IsUpper(cur) {
		return true
	}
	return false
}
