package engine

import (
	"context"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/semantic"
)

func (e *Engine) initSemantic(cfg *config.Config) {
	if e == nil || e.Store == nil {
		return
	}
	var semCfg config.SemanticConfig
	if cfg != nil {
		semCfg = cfg.Semantic
	} else {
		semCfg = config.DefaultSemanticConfig()
	}
	roots := []string(nil)
	ignore := []string(nil)
	if cfg != nil {
		roots = append(roots, cfg.IndexRoots...)
		ignore = append(ignore, cfg.IgnoreNames...)
	}
	mgr := semantic.NewManager(e.Store, semCfg, semantic.Options{
		Roots:           roots,
		IgnoreNames:     ignore,
		ExcludePrefixes: append([]string(nil), e.baseIgnorePrefixes...),
	})
	e.Semantic = mgr
	if e.Search != nil {
		e.Search.SetSemanticMatcher(func(ctx context.Context, query string, limit int) ([]search.SemanticMatch, error) {
			if mgr == nil {
				return nil, semantic.ErrDisabled
			}
			matches, err := mgr.Search(ctx, query, limit)
			if err != nil {
				return nil, err
			}
			out := make([]search.SemanticMatch, len(matches))
			for i, match := range matches {
				out[i] = search.SemanticMatch{
					HostID:  match.HostID,
					Path:    match.Path,
					Snippet: match.Snippet,
					Score:   match.Score,
				}
			}
			return out, nil
		})
	}
	// Background indexing never blocks startup; disabled configs are a no-op.
	mgr.Start()
}

// SetSemanticConfig normalizes and applies semantic settings live. Disabling
// stops background indexing immediately; enabling starts a non-blocking scan.
func (e *Engine) SetSemanticConfig(cfg config.SemanticConfig) {
	if e == nil {
		return
	}
	cfg = config.NormalizeSemanticConfig(cfg)
	if e.Config != nil {
		e.Config.Semantic = cfg
	}
	if e.Semantic != nil {
		e.Semantic.Configure(cfg)
	}
}

// SemanticStatus returns the current semantic indexing/service status snapshot.
func (e *Engine) SemanticStatus() semantic.Status {
	if e == nil || e.Semantic == nil {
		return semantic.Status{}
	}
	return e.Semantic.Status()
}
