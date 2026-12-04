package search

import (
	"context"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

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
	Raw      string
	Mode     QueryMode
	Host     string
	Category string
	Terms    string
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

// Hit represents a ranked search match ready for UI display.
type Hit struct {
	HostID        provider.HostID
	Path          string
	DisplayPath   string
	Name          string
	IsDir         bool
	Size          int64
	CategoryID    string
	Tags          []string
	Snippet       string
	Score         float64
	MatchIndices  []int // rune offsets matched inside DisplayPath
}

type memEntry struct {
	hostID      string
	path        string
	displayPath string
	lowerPath   string
	lowerName   string
	name        string
	isDir       bool
	size        int64
	depth       int
	categoryID  string
	tags        []string
	tagsLower   string
}

// Engine executes fast in-memory fuzzy path searches, FTS5 content lookups, and federated remote queries.
type Engine struct {
	store     *store.Store
	reg       *provider.Registry
	homeDir   string
	mu        sync.RWMutex
	entries   []memEntry
	pathIndex map[string]int // "hostID\x00path" -> index in entries
	frecency  map[string]float64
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
		me := e.buildMemEntry(r)
		pathIdx[r.HostID+"\x00"+r.Path] = len(entries)
		entries = append(entries, me)
	}

	e.mu.Lock()
	e.entries = entries
	e.pathIndex = pathIdx
	e.frecency = frec
	e.mu.Unlock()
	return nil
}

func (e *Engine) buildMemEntry(r store.FileRecord) memEntry {
	disp := r.Path
	if e.homeDir != "" && strings.HasPrefix(disp, e.homeDir) {
		disp = "~" + disp[len(e.homeDir):]
	}
	catID := r.CategoryID
	tags := r.Tags
	if !r.IsDir && catID == "" {
		if rc, rt := store.RuleClassify(r.Name, r.Ext); rc != "" {
			catID = rc
			if len(tags) == 0 && rt != "" {
				tags = []string{rt}
			}
		}
	}
	return memEntry{
		hostID:      r.HostID,
		path:        r.Path,
		displayPath: disp,
		lowerPath:   strings.ToLower(disp),
		lowerName:   strings.ToLower(r.Name),
		name:        r.Name,
		isDir:       r.IsDir,
		size:        r.Size,
		depth:       strings.Count(disp, "/"),
		categoryID:  strings.ToLower(catID),
		tags:        tags,
		tagsLower:   strings.ToLower(strings.Join(tags, " ")),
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
		me := e.buildMemEntry(r)
		if idx, ok := e.pathIndex[key]; ok {
			// Preserve existing AI category/tags when watcher only observed a file stat update.
			if r.CategoryID == "" && e.entries[idx].categoryID != "" {
				me.categoryID = e.entries[idx].categoryID
				me.tags = e.entries[idx].tags
				me.tagsLower = e.entries[idx].tagsLower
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
}

// RecordVisit persists a frecency bump and updates the in-memory cache immediately.
func (e *Engine) RecordVisit(ctx context.Context, hostID provider.HostID, path string) {
	_ = e.store.RecordVisit(ctx, string(hostID), path)
	key := string(hostID) + "\x00" + path
	e.mu.Lock()
	e.frecency[key] = e.frecency[key] + 1.0
	e.mu.Unlock()
}

// RecordVisitAsync updates the in-memory frecency cache immediately and persists to SQLite off the UI thread.
func (e *Engine) RecordVisitAsync(hostID provider.HostID, path string) {
	key := string(hostID) + "\x00" + path
	e.mu.Lock()
	e.frecency[key] = e.frecency[key] + 1.0
	e.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = e.store.RecordVisit(ctx, string(hostID), path)
	}()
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

// SearchLocalOnly searches only this node's SQLite/in-memory index (no remote fan-out).
func (e *Engine) SearchLocalOnly(ctx context.Context, rawQuery string, limit int) []Hit {
	if limit <= 0 {
		limit = 30
	}
	pq := ParseQuery(rawQuery)

	if pq.Mode == ModeContent {
		return e.searchContent(ctx, pq.Terms, limit)
	}

	e.mu.RLock()
	entries := e.entries
	frec := e.frecency
	e.mu.RUnlock()

	terms := strings.ToLower(pq.Terms)
	tokens := strings.Fields(terms)

	hits := make([]Hit, 0, min(limit*2, 128))
	for i := range entries {
		ent := &entries[i]

		switch pq.Mode {
		case ModeDirsOnly:
			if !ent.isDir {
				continue
			}
		case ModeCategory:
			if pq.Category != "" && !strings.Contains(ent.categoryID, pq.Category) && !strings.Contains(ent.tagsLower, pq.Category) {
				continue
			}
		case ModeHost:
			if pq.Host != "" && pq.Host != "all" && !strings.Contains(strings.ToLower(ent.hostID), pq.Host) {
				continue
			}
		}

		var fuzzyScore float64
		var matchedIdx []int
		if len(tokens) == 0 {
			// No search terms: rank by frecency & shallow depth.
			fuzzyScore = 0.5
		} else {
			ok := true
			totalTokenScore := 0.0
			for _, tok := range tokens {
				sc, idxs, matched := fuzzyMatchPath(ent.lowerPath, ent.displayPath, tok)
				if !matched {
					ok = false
					break
				}
				totalTokenScore += sc
				matchedIdx = append(matchedIdx, idxs...)
			}
			if !ok {
				continue
			}
			fuzzyScore = totalTokenScore / float64(len(tokens))
		}

		// Compute composite score:
		// 0.55*Fuzzy + 0.30*Frecency + 0.10*DirBonus + 0.05*ShallowBonus
		frecRaw := frec[ent.hostID+"\x00"+ent.path]
		frecNorm := 0.0
		if frecRaw > 0 {
			frecNorm = math.Min(1.0, math.Log1p(frecRaw)/math.Log1p(25.0))
		}
		dirBonus := 0.0
		if ent.isDir {
			dirBonus = 1.0
		}
		shallowBonus := 1.0 / float64(1+ent.depth)
		total := 0.55*fuzzyScore + 0.30*frecNorm + 0.10*dirBonus + 0.05*shallowBonus

		hits = append(hits, Hit{
			HostID:       provider.HostID(ent.hostID),
			Path:         ent.path,
			DisplayPath:  ent.displayPath,
			Name:         ent.name,
			IsDir:        ent.isDir,
			Size:         ent.size,
			CategoryID:   ent.categoryID,
			Tags:         ent.tags,
			Score:        total,
			MatchIndices: matchedIdx,
		})
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return len(hits[i].DisplayPath) < len(hits[j].DisplayPath)
	})

	if len(hits) > limit {
		hits = hits[:limit]
	}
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

// fuzzyMatchPath performs path-aware subsequence matching (great for queries like "sf/int/pv").
// Returns normalized score in (0, 1], matched rune positions, and match boolean.
func fuzzyMatchPath(lowerTarget, origTarget, lowerPattern string) (float64, []int, bool) {
	if lowerPattern == "" {
		return 0.5, nil, true
	}
	tRunes := []rune(lowerTarget)
	oRunes := []rune(origTarget)
	pRunes := []rune(lowerPattern)
	if len(pRunes) > len(tRunes) {
		return 0, nil, false
	}

	// Fast subsequence check & greedy boundary-aware match.
	idxs := make([]int, 0, len(pRunes))
	pIdx := 0
	for i := 0; i < len(tRunes) && pIdx < len(pRunes); i++ {
		if tRunes[i] == pRunes[pIdx] {
			idxs = append(idxs, i)
			pIdx++
		}
	}
	if pIdx < len(pRunes) {
		return 0, nil, false
	}

	// Score rewards: consecutive matches, word/path boundary hits, basename hits, compactness.
	lastSlash := -1
	for i := len(tRunes) - 1; i >= 0; i-- {
		if tRunes[i] == '/' {
			lastSlash = i
			break
		}
	}

	points := 0.0
	maxPossible := float64(len(pRunes)) * 10.0
	for k, pos := range idxs {
		points += 2.0
		// Consecutive match bonus.
		if k > 0 && pos == idxs[k-1]+1 {
			points += 4.0
		}
		// Path / word boundary bonus.
		if pos == 0 || isBoundary(oRunes, pos) {
			points += 3.0
		}
		// Basename match bonus.
		if pos > lastSlash {
			points += 1.0
		}
	}

	// Penalize huge spread across the path.
	span := float64(idxs[len(idxs)-1] - idxs[0] + 1)
	compactness := float64(len(pRunes)) / span
	norm := (points / maxPossible) * (0.7 + 0.3*compactness)
	if norm > 1.0 {
		norm = 1.0
	}
	return norm, idxs, true
}

func isBoundary(runes []rune, pos int) bool {
	prev := runes[pos-1]
	cur := runes[pos]
	if prev == '/' || prev == '-' || prev == '_' || prev == '.' || prev == ' ' {
		return true
	}
	if unicode.IsLower(prev) && unicode.IsUpper(cur) {
		return true
	}
	return false
}
