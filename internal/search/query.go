package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

type Status string

const (
	Complete    Status = "complete"
	Partial     Status = "partial"
	Canceled    Status = "canceled"
	Unavailable Status = "unavailable"
)

type Request struct {
	HostID provider.HostID
	// Directory selects an explicit, recursive live scan through the file provider.
	Directory   string
	Query       string
	Limit       int
	Categorized bool
	MediaLimit  int
	AppLimit    int
	OtherLimit  int
	Platform    string
	Lang        string
}

type Result struct {
	Hits   []Hit  `json:"hits"`
	Media  []Hit  `json:"media,omitempty"`
	Apps   []Hit  `json:"apps,omitempty"`
	Others []Hit  `json:"others,omitempty"`
	Status Status `json:"status"`
}

// systemIndex only returns paths. The search engine validates their scope and
// obtains current file metadata before a path can be returned to any caller.
type systemIndex interface {
	paths(context.Context, []string, ParsedQuery, int) ([]string, error)
}

type mediaSystemIndex interface {
	mediaPaths(context.Context, []string, ParsedQuery, int) ([]string, error)
}

type remoteSystemIndex interface {
	RemoteSystemSearch(context.Context, string, int) (Result, error)
}

func (e *Engine) ConfigureSystemSearch(roots []string) {
	e.mu.Lock()
	e.system = platformSystemIndex()
	e.setSearchRootsLocked(roots)
	e.mu.Unlock()
}

// SetSearchRoots replaces the allowed global search roots without modifying
// the active OS system search backend.
func (e *Engine) SetSearchRoots(roots []string) {
	e.mu.Lock()
	e.setSearchRootsLocked(roots)
	e.mu.Unlock()
}

func (e *Engine) setSearchRootsLocked(roots []string) {
	e.searchRoots = nil
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		if absolute, err := filepath.Abs(root); err == nil && !slices.Contains(e.searchRoots, absolute) {
			e.searchRoots = append(e.searchRoots, absolute)
		}
	}
}

// DisableNativeSystemSearch clears the OS-native search backend so the engine
// exercises the path-only fallback path (useful on platforms or tests without
// Spotlight / Windows Search).
func (e *Engine) DisableNativeSystemSearch() {
	e.mu.Lock()
	e.system = nil
	e.mu.Unlock()
}

// SetPathIndexEnabled controls the lightweight path-only fallback index used
// on platforms without an OS system search backend (e.g., Linux desktop and
// headless Linux/NAS daemons).
func (e *Engine) SetPathIndexEnabled(enabled bool) {
	e.mu.Lock()
	e.pathIndexEnabled = enabled
	if !enabled {
		e.pathIndexTruncated = false
	}
	e.mu.Unlock()
}

// SetPathIndexTruncated records whether the most recent path-only scan hit its
// entry cap so callers can report Partial status.
func (e *Engine) SetPathIndexTruncated(truncated bool) {
	e.mu.Lock()
	e.pathIndexTruncated = truncated
	e.mu.Unlock()
}

// HasNativeSystemSearch reports whether an OS-native search backend (Spotlight
// or Windows Search) is configured for this engine.
func (e *Engine) HasNativeSystemSearch() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.system != nil && len(e.searchRoots) != 0
}

// HasPathIndex reports whether the lightweight path-only fallback index is
// active for global path/directory/media search (when no OS search exists).
func (e *Engine) HasPathIndex() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.system == nil && e.pathIndexEnabled && len(e.searchRoots) != 0
}

// HasSystemSearch reports whether global search is available via either an OS
// system index or the lightweight path-only fallback index.
func (e *Engine) HasSystemSearch() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.searchRoots) != 0 && (e.system != nil || e.pathIndexEnabled)
}

// Query runs a search and optionally emits result batches. Live scans emit each
// discovery as it arrives, while the final result contains the ranked top hits.
func (e *Engine) Query(ctx context.Context, req Request, emit func([]Hit)) Result {
	req.Limit = searchLimit(req.Limit)
	if req.HostID == "" {
		req.HostID = provider.LocalHostID
	}
	pq := ParseQuery(req.Query)
	if ctx.Err() != nil {
		return Result{Status: Canceled}
	}
	if len(req.Query) > 4096 || strings.ContainsRune(req.Query, 0) {
		return Result{Status: Unavailable}
	}
	if req.Categorized {
		return e.queryCategorized(ctx, req, pq, emit)
	}
	if req.Directory != "" {
		return e.scanDirectory(ctx, req, pq, emit)
	}

	var result Result
	switch {
	case pq.Mode == ModeHost:
		result = e.queryHosts(ctx, pq, req.Limit)
	case pq.Mode == ModeTag, pq.Terms == "" && (pq.Mode == ModeAll || pq.Mode == ModeDirsOnly):
		result = e.queryKnown(ctx, req.HostID, pq, req.Limit)
	case req.HostID == provider.LocalHostID:
		result = e.QuerySystem(ctx, req.Query, req.Limit)
	default:
		result = e.queryHost(ctx, req.HostID, req.Query, req.Limit)
	}
	if emit != nil && len(result.Hits) > 0 && ctx.Err() == nil {
		emit(result.Hits)
	}
	return result
}

func (e *Engine) QuerySystem(ctx context.Context, raw string, limit int) Result {
	limit = searchLimit(limit)
	pq := ParseQuery(raw)
	if pq.Mode == ModeHost || pq.Mode == ModeTag {
		return Result{Status: Unavailable}
	}
	if pq.Terms == "" {
		return Result{Status: Complete}
	}
	if pq.Mode == ModeContent && (!e.HasSystemSearch() || !e.HasNativeSystemSearch()) {
		// Path-only fallback never queries legacy content_fts. Semantic recall is
		// optional and returns ok=false when disabled/unavailable so behavior is
		// unchanged in that case.
		if res, ok := e.querySemanticSystem(ctx, pq, limit); ok {
			return res
		}
		return Result{Status: Unavailable}
	}
	if !e.HasSystemSearch() {
		return Result{Status: Unavailable}
	}
	if !e.HasNativeSystemSearch() {
		return e.queryPathIndex(ctx, pq, limit, false)
	}

	e.mu.RLock()
	sys := e.system
	searchRoots := append([]string(nil), e.searchRoots...)
	e.mu.RUnlock()

	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	candidateLimit := max(128, limit*8)
	paths, err := sys.paths(queryCtx, searchRoots, pq, candidateLimit)
	result := Result{Status: Complete}
	if ctx.Err() != nil {
		return Result{Status: Canceled}
	}
	switch {
	case err != nil && !errors.Is(err, context.DeadlineExceeded):
		result.Status = Unavailable
	case err != nil || len(paths) >= candidateLimit:
		result.Status = Partial
	}

	roots := make([]string, 0, len(searchRoots))
	for _, root := range searchRoots {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			roots = append(roots, resolved)
		}
	}
	records := make([]store.FileRecord, 0, len(paths))
	seen := make(map[string]bool)
	for _, path := range paths {
		if ctx.Err() != nil {
			return Result{Status: Canceled}
		}
		if !filepath.IsAbs(path) || e.isExcludedPath(path) || !inRoots(path, searchRoots) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || e.isExcludedPath(resolved) || !inRoots(resolved, roots) || seen[pathKey(resolved)] {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || pq.Mode == ModeDirsOnly && !info.IsDir() || pq.Mode == ModeContent && info.IsDir() {
			continue
		}
		seen[pathKey(resolved)] = true
		records = append(records, store.FileRecord{
			HostID: string(provider.LocalHostID), Path: path, Name: filepath.Base(path),
			IsDir: info.IsDir(), Size: info.Size(), ModTimeNs: info.ModTime().UnixNano(),
		})
	}
	result.Hits = e.rankRecords(ctx, pq, records, limit)
	if pq.Mode == ModeContent {
		if merged, ok := e.mergeSemanticIntoSystemResult(ctx, pq, limit, result, searchRoots); ok {
			result = merged
		}
	}
	return result
}

func (e *Engine) queryPathIndex(ctx context.Context, pq ParsedQuery, limit int, mediaOnly bool) Result {
	if ctx.Err() != nil {
		return Result{Status: Canceled}
	}
	rawTokens := strings.Fields(strings.ToLower(pq.Terms))
	if len(rawTokens) == 0 {
		return Result{Status: Complete}
	}
	tokens := make([]compiledToken, len(rawTokens))
	for i, tok := range rawTokens {
		ascii := isASCIIString(tok)
		var runes []rune
		if !ascii {
			runes = []rune(tok)
		}
		tokens[i] = compiledToken{raw: tok, runes: runes, isASCII: ascii}
	}

	candidateLimit := max(64, limit*4)
	invTokens := 0.55 / float64(len(tokens))

	e.mu.RLock()
	entries := e.entries
	searchRoots := append([]string(nil), e.searchRoots...)
	truncated := e.pathIndexTruncated
	h := newTopKHeap(candidateLimit)

	for i := range entries {
		if i&8191 == 0 && ctx.Err() != nil {
			e.mu.RUnlock()
			return Result{Status: Canceled}
		}
		ent := &entries[i]
		if ent.hostID != string(provider.LocalHostID) {
			continue
		}
		if pq.Mode == ModeDirsOnly && !ent.isDir {
			continue
		}
		if mediaOnly && (ent.isDir || ClassifyMediaKind(ent.name, false) == MediaNone) {
			continue
		}
		upper := 0.55 + ent.baseScore
		if h.full() && upper < h.minScore() {
			continue
		}

		matchedAll := true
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
				matchedAll = false
				break
			}
			totalTokenScore += sc
		}
		if !matchedAll {
			continue
		}
		cand := scoredCandidate{idx: i, score: totalTokenScore*invTokens + ent.baseScore, dispLen: len(ent.displayPath)}
		if !h.full() || worseCandidate(h.items[0], cand) {
			h.push(cand)
		}
	}

	winners := h.sortedDesc()
	candidates := make([]Hit, len(winners))
	for i, w := range winners {
		ent := &entries[w.idx]
		var matchedIdx []int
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
		candidates[i] = hitFromEntry(ent, w.score, matchedIdx)
	}
	e.mu.RUnlock()

	roots := make([]string, 0, len(searchRoots))
	for _, root := range searchRoots {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			roots = append(roots, resolved)
		}
	}

	hits := make([]Hit, 0, min(limit, len(candidates)))
	seen := make(map[string]bool, len(candidates))
	for _, hit := range candidates {
		if ctx.Err() != nil {
			return Result{Status: Canceled}
		}
		if !filepath.IsAbs(hit.Path) || e.isExcludedPath(hit.Path) || !inRoots(hit.Path, searchRoots) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(hit.Path)
		if err != nil || e.isExcludedPath(resolved) || !inRoots(resolved, roots) || seen[pathKey(resolved)] {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || (pq.Mode == ModeDirsOnly && !info.IsDir()) || (mediaOnly && info.IsDir()) {
			continue
		}
		seen[pathKey(resolved)] = true
		hit.IsDir = info.IsDir()
		hit.Size = info.Size()
		hit.ModTime = info.ModTime().UnixNano()
		hits = append(hits, hit)
		if len(hits) >= limit {
			break
		}
	}

	status := Complete
	if truncated {
		status = Partial
	}
	return Result{Hits: hits, Status: status}
}

func (e *Engine) querySystemMedia(ctx context.Context, pq ParsedQuery, limit int) []Hit {
	if limit <= 0 {
		limit = DefaultMediaLimit
	}
	if pq.Mode != ModeAll || pq.Terms == "" || !e.HasSystemSearch() {
		return nil
	}
	if !e.HasNativeSystemSearch() {
		return e.queryPathIndex(ctx, pq, limit, true).Hits
	}
	e.mu.RLock()
	sys := e.system
	searchRoots := append([]string(nil), e.searchRoots...)
	e.mu.RUnlock()
	mediaIdx, ok := sys.(mediaSystemIndex)
	if !ok {
		return nil
	}
	queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	candidateLimit := max(64, limit*4)
	paths, err := mediaIdx.mediaPaths(queryCtx, searchRoots, pq, candidateLimit)
	if ctx.Err() != nil || (err != nil && !errors.Is(err, context.DeadlineExceeded) && len(paths) == 0) {
		return nil
	}
	roots := make([]string, 0, len(searchRoots))
	for _, root := range searchRoots {
		if resolved, err := filepath.EvalSymlinks(root); err == nil {
			roots = append(roots, resolved)
		}
	}
	records := make([]store.FileRecord, 0, len(paths))
	seen := make(map[string]bool)
	for _, p := range paths {
		if ctx.Err() != nil {
			return nil
		}
		if !filepath.IsAbs(p) || e.isExcludedPath(p) || !inRoots(p, searchRoots) {
			continue
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil || e.isExcludedPath(resolved) || !inRoots(resolved, roots) || seen[pathKey(resolved)] {
			continue
		}
		info, err := os.Stat(resolved)
		if err != nil || info.IsDir() {
			continue
		}
		if ClassifyMediaKind(info.Name(), false) == MediaNone {
			continue
		}
		seen[pathKey(resolved)] = true
		records = append(records, store.FileRecord{
			HostID: string(provider.LocalHostID), Path: p, Name: filepath.Base(p),
			IsDir: false, Size: info.Size(), ModTimeNs: info.ModTime().UnixNano(),
		})
	}
	return e.rankRecords(ctx, pq, records, limit)
}

func (e *Engine) queryCategorized(ctx context.Context, req Request, pq ParsedQuery, emit func([]Hit)) Result {
	mediaLimit := req.MediaLimit
	if mediaLimit <= 0 {
		mediaLimit = DefaultMediaLimit
	}
	appLimit := req.AppLimit
	if appLimit <= 0 {
		appLimit = DefaultAppLimit
	}
	otherLimit := req.OtherLimit
	if otherLimit <= 0 {
		otherLimit = DefaultOtherLimit
	}
	platform := req.Platform
	if platform == "" {
		platform = runtime.GOOS
	}
	poolLimit := searchLimit(max(req.Limit, mediaLimit+appLimit+otherLimit))

	finalize := func(status Status, mediaIn, appIn, generalIn []Hit) Result {
		media, apps, others := PartitionCategorized(mediaIn, appIn, generalIn, platform, mediaLimit, appLimit, otherLimit)
		combined := make([]Hit, 0, len(media)+len(apps)+len(others))
		combined = append(combined, media...)
		combined = append(combined, apps...)
		combined = append(combined, others...)
		return Result{
			Hits:   combined,
			Media:  media,
			Apps:   apps,
			Others: others,
			Status: status,
		}
	}

	if req.Directory != "" {
		scanReq := req
		scanReq.Categorized = false
		scanReq.Limit = poolLimit
		res := e.scanDirectory(ctx, scanReq, pq, emit)
		return finalize(res.Status, nil, nil, res.Hits)
	}

	includeInstalledApps := req.HostID == provider.LocalHostID && pq.Mode == ModeAll

	var result Result
	switch {
	case pq.Mode == ModeHost:
		res := e.queryHosts(ctx, pq, poolLimit)
		result = finalize(res.Status, nil, nil, res.Hits)
	case pq.Mode == ModeTag, pq.Terms == "" && (pq.Mode == ModeAll || pq.Mode == ModeDirsOnly):
		var knownRes Result
		var appHits []Hit
		var wg sync.WaitGroup
		wg.Go(func() {
			knownRes = e.queryKnown(ctx, req.HostID, pq, poolLimit)
		})
		if includeInstalledApps {
			wg.Go(func() {
				appHits = e.queryInstalledApps(ctx, pq, req.Lang, platform, appLimit)
			})
		}
		wg.Wait()
		if ctx.Err() != nil {
			return Result{Status: Canceled}
		}
		status := knownRes.Status
		if status == Unavailable && len(appHits) > 0 {
			status = Complete
		}
		result = finalize(status, nil, appHits, knownRes.Hits)
	case req.HostID == provider.LocalHostID:
		var sysRes Result
		var mediaHits []Hit
		var appHits []Hit
		var wg sync.WaitGroup
		wg.Go(func() {
			sysRes = e.QuerySystem(ctx, req.Query, poolLimit)
		})
		if pq.Mode == ModeAll {
			wg.Go(func() {
				mediaHits = e.querySystemMedia(ctx, pq, mediaLimit)
			})
		}
		if includeInstalledApps {
			wg.Go(func() {
				appHits = e.queryInstalledApps(ctx, pq, req.Lang, platform, appLimit)
			})
		}
		wg.Wait()
		if ctx.Err() != nil {
			return Result{Status: Canceled}
		}
		result = finalize(sysRes.Status, mediaHits, appHits, sysRes.Hits)
	default:
		res := e.queryHost(ctx, req.HostID, req.Query, poolLimit)
		result = finalize(res.Status, nil, nil, res.Hits)
	}

	if emit != nil && len(result.Hits) > 0 && ctx.Err() == nil {
		emit(result.Hits)
	}
	return result
}

func inRoots(path string, roots []string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(pathKey(root), pathKey(path))
		if err == nil && rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

func searchLimit(limit int) int {
	if limit <= 0 {
		return 30
	}
	return min(limit, 100)
}

func (e *Engine) queryHost(ctx context.Context, id provider.HostID, raw string, limit int) Result {
	if e.reg == nil {
		return Result{Status: Unavailable}
	}
	p, ok := e.reg.Get(id)
	if !ok || !p.Online() || !p.Capabilities().SystemSearch {
		return Result{Status: Unavailable}
	}
	remote, ok := p.(remoteSystemIndex)
	if !ok {
		return Result{Status: Unavailable}
	}
	result, err := remote.RemoteSystemSearch(ctx, raw, limit)
	if err != nil {
		return Result{Status: Unavailable}
	}
	for index := range result.Hits {
		result.Hits[index].HostID = id
	}
	return result
}

func (e *Engine) queryHosts(ctx context.Context, pq ParsedQuery, limit int) Result {
	fctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	wanted := func(id provider.HostID, name string) bool {
		return pq.Host == "" || pq.Host == "all" ||
			strings.Contains(strings.ToLower(string(id)), pq.Host) ||
			strings.Contains(strings.ToLower(name), pq.Host)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	result := Result{Status: Unavailable}
	success, failures := 0, 0
	run := func(query func() Result) {
		wg.Go(func() {
			next := query()
			mu.Lock()
			defer mu.Unlock()
			result.Hits = append(result.Hits, next.Hits...)
			switch next.Status {
			case Complete:
				success++
			case Partial:
				success++
				failures++
			default:
				failures++
			}
		})
	}
	if e.HasSystemSearch() && wanted(provider.LocalHostID, "") {
		run(func() Result { return e.QuerySystem(fctx, pq.Terms, limit) })
	}
	if e.reg != nil {
		for _, host := range e.reg.Hosts() {
			if host.ID != provider.LocalHostID && host.Online && host.Capabilities.SystemSearch && wanted(host.ID, host.Name) {
				run(func() Result { return e.queryHost(fctx, host.ID, pq.Terms, limit) })
			}
		}
	}
	wg.Wait()
	if ctx.Err() != nil {
		return Result{Status: Canceled}
	}
	if success > 0 {
		result.Status = Complete
		if failures > 0 {
			result.Status = Partial
		}
	}
	result.Hits = topHits(result.Hits, limit)
	return result
}

func (e *Engine) queryKnown(ctx context.Context, host provider.HostID, pq ParsedQuery, limit int) Result {
	result := Result{Status: Complete}
	if e.store == nil {
		return result
	}
	records, err := e.store.SearchKnownFiles(ctx, string(host), pq.Tag, pq.TagExact, pq.Mode == ModeTag)
	if err != nil {
		return Result{Status: Unavailable}
	}
	var fs provider.FileProvider
	if e.reg != nil {
		fs, _ = e.reg.Get(host)
	}
	if fs == nil || (host != provider.LocalHostID && !fs.Online()) {
		return Result{Status: Unavailable}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if host == provider.LocalHostID {
		filtered := make([]store.FileRecord, 0, len(records))
		for _, rec := range records {
			if !e.isExcludedPath(rec.Path) {
				filtered = append(filtered, rec)
			}
		}
		records = filtered
	}
	if pq.Mode != ModeTag {
		var current []store.FileRecord
		for _, record := range records {
			if ctx.Err() != nil {
				break
			}
			if host == provider.LocalHostID && fs.Kind() == "local" {
				if info, err := os.Stat(record.Path); err == nil {
					record.IsDir, record.Name, record.Size, record.ModTimeNs = info.IsDir(), info.Name(), info.Size(), info.ModTime().UnixNano()
					if pq.Mode != ModeDirsOnly || record.IsDir {
						current = append(current, record)
					}
				}
			} else if entry, err := fs.Stat(ctx, record.Path); err == nil {
				record.IsDir, record.Name, record.Size, record.ModTimeNs = entry.IsDir, entry.Name, entry.Size, entry.ModTime.UnixNano()
				if pq.Mode != ModeDirsOnly || record.IsDir {
					current = append(current, record)
				}
			}
			if len(current) >= max(limit*2, 128) {
				break
			}
		}
		records = current
	}
	for _, hit := range e.rankRecords(ctx, pq, records, limit*4) {
		if pq.Mode == ModeTag {
			if _, err := fs.Stat(ctx, hit.Path); err != nil {
				continue
			}
		}
		result.Hits = append(result.Hits, hit)
		if len(result.Hits) >= limit {
			break
		}
	}
	if ctx.Err() != nil {
		result.Status = Partial
	}
	return result
}

func (e *Engine) rankRecords(ctx context.Context, pq ParsedQuery, records []store.FileRecord, limit int) []Hit {
	if len(records) == 0 {
		return nil
	}
	frecency := map[string]float64{}
	if e.store != nil {
		frecency, _ = e.store.LoadCandidateFrecency(ctx, records)
	}
	var hits []Hit
	for _, r := range records {
		if ctx.Err() != nil {
			break
		}
		entry := e.buildMemEntry(r, frecency[r.HostID+"\x00"+r.Path])
		if hit, ok := matchEntry(&entry, pq); ok {
			hits = append(hits, hit)
		}
	}
	return topHits(hits, limit)
}

func matchEntry(ent *memEntry, pq ParsedQuery) (Hit, bool) {
	score := ent.baseScore
	if pq.Mode == ModeContent {
		return hitFromEntry(ent, score, nil), true
	}
	if pq.Mode == ModeDirsOnly && !ent.isDir {
		return Hit{}, false
	}
	if pq.Mode == ModeTag && pq.Tag != "" {
		exact := func(s string) bool { return strings.EqualFold(strings.TrimSpace(s), pq.Tag) }
		switch {
		case slices.ContainsFunc(ent.nativeTags, func(t provider.NativeTag) bool { return exact(t.Name) }):
			score += nativeTagExactBoost
		case !pq.TagExact && strings.Contains(ent.nativeLower, pq.Tag):
			score += nativeTagPartialBoost
		default:
			return Hit{}, false
		}
	}
	tokens := strings.Fields(strings.ToLower(pq.Terms))
	if len(tokens) == 0 {
		return hitFromEntry(ent, score+0.275, nil), true
	}
	var indices []int
	for _, token := range tokens {
		var value float64
		var matched bool
		if ent.isASCII && isASCIIString(token) {
			value, matched = fuzzyScoreASCII(ent.lowerPath, ent.displayPath, ent.lastSlash, token)
			if matched {
				indices = appendASCIIIndices(indices, ent.lowerPath, token)
			}
		} else {
			var positions []int
			value, positions, matched = fuzzyMatchPath(ent.lowerPath, ent.displayPath, token)
			indices = append(indices, positions...)
		}
		if !matched {
			return Hit{}, false
		}
		score += value * 0.55 / float64(len(tokens))
	}
	return hitFromEntry(ent, score, indices), true
}

func topHits(hits []Hit, limit int) []Hit {
	slices.SortFunc(hits, func(a, b Hit) int {
		switch {
		case a.Score > b.Score:
			return -1
		case a.Score < b.Score:
			return 1
		case len(a.DisplayPath) != len(b.DisplayPath):
			return len(a.DisplayPath) - len(b.DisplayPath)
		default:
			return strings.Compare(a.DisplayPath, b.DisplayPath)
		}
	})
	return hits[:min(len(hits), limit)]
}
