package search

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	semanticQueryTimeout  = 3 * time.Second
	semanticKeywordWeight = 0.35
	semanticVectorWeight  = 0.65
)

// SemanticMatch is one semantic recall candidate returned by an optional
// semantic matcher wired in by the engine.
type SemanticMatch struct {
	HostID  string
	Path    string
	Snippet string
	Score   float64
}

// SemanticMatcher embeds query and searches the local semantic index. It must
// return an error when semantic search is disabled/unavailable so search can
// fall back to its existing keyword/path behavior.
type SemanticMatcher func(ctx context.Context, query string, limit int) ([]SemanticMatch, error)

// SetSemanticMatcher installs (or clears) semantic recall for content queries.
func (e *Engine) SetSemanticMatcher(fn SemanticMatcher) {
	e.semanticMu.Lock()
	e.semanticMatcher = fn
	e.semanticMu.Unlock()
}

func (e *Engine) semanticMatches(ctx context.Context, query string, limit int) ([]SemanticMatch, bool) {
	e.semanticMu.RLock()
	fn := e.semanticMatcher
	e.semanticMu.RUnlock()
	if fn == nil || strings.TrimSpace(query) == "" || limit <= 0 {
		return nil, false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, false
	}
	candidateLimit := max(limit*3, 24)
	if candidateLimit > 100 {
		candidateLimit = 100
	}
	queryCtx, cancel := context.WithTimeout(ctx, semanticQueryTimeout)
	defer cancel()
	matches, err := fn(queryCtx, query, candidateLimit)
	if err != nil || ctx.Err() != nil {
		return nil, false
	}
	return matches, true
}

func (e *Engine) filterSemanticMatches(matches []SemanticMatch, roots []string, requireRoots bool, directory string) []SemanticMatch {
	if len(matches) == 0 {
		return nil
	}
	out := make([]SemanticMatch, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, match := range matches {
		path := strings.TrimSpace(match.Path)
		if path == "" || e.isExcludedPath(path) {
			continue
		}
		hostID := strings.TrimSpace(match.HostID)
		if hostID == "" {
			hostID = string(provider.LocalHostID)
		}
		if hostID == string(provider.LocalHostID) {
			if requireRoots && len(roots) > 0 && !inRoots(path, roots) {
				continue
			}
			if directory != "" && !pathWithinDirectory(path, directory) {
				continue
			}
		}
		key := hostID + "\x00" + path
		if seen[key] {
			continue
		}
		seen[key] = true
		match.HostID = hostID
		match.Path = path
		out = append(out, match)
	}
	return out
}

func pathWithinDirectory(path, dir string) bool {
	rel, err := filepath.Rel(pathKey(dir), pathKey(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (e *Engine) displayContentPath(path string) string {
	disp := path
	if e.homeDir != "" && strings.HasPrefix(disp, e.homeDir) {
		disp = "~" + disp[len(e.homeDir):]
	}
	return disp
}

// hybridContentHits fuses existing keyword/FTS/path hits with semantic recall,
// deduping by host/path and preferring semantic chunk snippets for semantic
// matches. Existing behavior is untouched when semantic returns no matches.
func (e *Engine) hybridContentHits(existing []Hit, semantic []SemanticMatch, limit int) []Hit {
	if len(semantic) == 0 {
		return topHits(existing, limit)
	}
	type fused struct {
		hit          Hit
		keywordScore float64
		vectorScore  float64
		hasKeyword   bool
		hasVector    bool
	}
	merged := make(map[string]*fused, len(existing)+len(semantic))
	order := make([]string, 0, len(existing)+len(semantic))
	get := func(key string) *fused {
		if item, ok := merged[key]; ok {
			return item
		}
		item := &fused{}
		merged[key] = item
		order = append(order, key)
		return item
	}
	for _, hit := range existing {
		hostID := string(hit.HostID)
		if hostID == "" {
			hostID = string(provider.LocalHostID)
			hit.HostID = provider.LocalHostID
		}
		key := hostID + "\x00" + hit.Path
		item := get(key)
		item.hit = hit
		score := clamp01(hit.Score)
		if !item.hasKeyword || score > item.keywordScore {
			item.keywordScore = score
		}
		item.hasKeyword = true
	}
	for _, match := range semantic {
		hostID := match.HostID
		if hostID == "" {
			hostID = string(provider.LocalHostID)
		}
		key := hostID + "\x00" + match.Path
		item := get(key)
		vecScore := clamp01(match.Score)
		if item.hasVector && item.vectorScore >= vecScore {
			continue
		}
		item.vectorScore = vecScore
		item.hasVector = true
		if !item.hasKeyword {
			item.hit = Hit{
				HostID:      provider.HostID(hostID),
				Path:        match.Path,
				DisplayPath: e.displayContentPath(match.Path),
				Name:        filepath.Base(match.Path),
				Snippet:     match.Snippet,
			}
		}
		if match.Snippet != "" {
			item.hit.Snippet = match.Snippet
		}
	}
	out := make([]Hit, 0, len(order))
	for _, key := range order {
		item := merged[key]
		score := 0.0
		if item.hasKeyword {
			score += semanticKeywordWeight * item.keywordScore
		}
		if item.hasVector {
			score += semanticVectorWeight * item.vectorScore
		}
		item.hit.Score = score
		out = append(out, item.hit)
	}
	return topHits(out, limit)
}

func (e *Engine) querySemanticSystem(ctx context.Context, pq ParsedQuery, limit int) (Result, bool) {
	matches, ok := e.semanticMatches(ctx, pq.Terms, limit)
	if !ok {
		return Result{}, false
	}
	e.mu.RLock()
	roots := append([]string(nil), e.searchRoots...)
	e.mu.RUnlock()
	filtered := e.filterSemanticMatches(matches, roots, true, "")
	hits := e.hybridContentHits(nil, filtered, limit)
	return Result{Hits: hits, Status: Complete}, true
}

func (e *Engine) mergeSemanticIntoSystemResult(ctx context.Context, pq ParsedQuery, limit int, result Result, roots []string) (Result, bool) {
	matches, ok := e.semanticMatches(ctx, pq.Terms, limit)
	if !ok {
		return result, false
	}
	filtered := e.filterSemanticMatches(matches, roots, true, "")
	if len(filtered) == 0 {
		return result, false
	}
	result.Hits = e.hybridContentHits(result.Hits, filtered, limit)
	if result.Status == Unavailable {
		result.Status = Complete
	}
	return result, true
}
