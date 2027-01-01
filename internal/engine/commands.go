package engine

import (
	"github.com/11ucas/sonar/internal/config"
)

// UpdatePolicyConfig replaces the live shared policy configuration used by the
// exec guard and keeps the in-memory engine config in sync.
func (e *Engine) UpdatePolicyConfig(cfg config.PolicyConfig) {
	if e == nil {
		return
	}
	norm := config.NormalizePolicyConfig(cfg)
	e.mu.Lock()
	if e.Config != nil {
		e.Config.Policy = norm
	}
	guard := e.PolicyGuard
	e.mu.Unlock()
	if guard != nil {
		guard.UpdateConfig(norm)
	}
}

// ToolActions returns a deep copy of the saved command-panel tool actions.
func (e *Engine) ToolActions() []config.ToolActionConfig {
	if e == nil {
		return nil
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.Config == nil {
		return nil
	}
	return cloneToolActions(e.Config.ToolActions)
}

// UpsertToolAction saves a tool action into the engine config, replacing any
// action with the same name. Callers persist the config when appropriate.
func (e *Engine) UpsertToolAction(action config.ToolActionConfig) []config.ToolActionConfig {
	actions := e.ToolActions()
	updated := config.UpsertToolAction(actions, action)
	cloned := cloneToolActions(updated)
	e.mu.Lock()
	if e.Config != nil {
		e.Config.ToolActions = cloned
	}
	e.mu.Unlock()
	return cloneToolActions(cloned)
}

func cloneToolActions(actions []config.ToolActionConfig) []config.ToolActionConfig {
	if len(actions) == 0 {
		return nil
	}
	out := make([]config.ToolActionConfig, len(actions))
	for i, action := range actions {
		out[i] = action
		out[i].Aliases = append([]string(nil), action.Aliases...)
	}
	return out
}
