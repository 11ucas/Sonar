package config

import "strings"

// ToolActionConfig is a saved command-panel tool action. It can be invoked
// from Quick Jump's "$" mode by name or alias. Actions are stored in
// config.toml under [[tool_actions]].
type ToolActionConfig struct {
	Name        string   `toml:"name" json:"name"`
	Aliases     []string `toml:"aliases,omitempty" json:"aliases,omitempty"`
	Command     string   `toml:"command" json:"command"`
	Description string   `toml:"description,omitempty" json:"description,omitempty"`
}

// NormalizeToolActions returns a canonical copy of actions: names, commands
// and aliases are trimmed, empty or NUL-containing entries are dropped, aliases
// are deduplicated case-insensitively, and duplicate action names keep the
// first definition to match FindToolAction's lookup order.
func NormalizeToolActions(actions []ToolActionConfig) []ToolActionConfig {
	if len(actions) == 0 {
		return nil
	}
	out := make([]ToolActionConfig, 0, len(actions))
	seenNames := make(map[string]struct{}, len(actions))
	for _, action := range actions {
		normalized, ok := normalizeToolAction(action)
		if !ok {
			continue
		}
		key := strings.ToLower(normalized.Name)
		if _, exists := seenNames[key]; exists {
			continue
		}
		seenNames[key] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeToolAction(action ToolActionConfig) (ToolActionConfig, bool) {
	name := strings.TrimSpace(action.Name)
	command := strings.TrimSpace(action.Command)
	if name == "" || command == "" || strings.ContainsRune(name, 0) || strings.ContainsRune(command, 0) {
		return ToolActionConfig{}, false
	}
	out := ToolActionConfig{
		Name:        name,
		Command:     command,
		Description: strings.TrimSpace(action.Description),
	}
	if strings.ContainsRune(out.Description, 0) {
		out.Description = strings.ReplaceAll(out.Description, "\x00", "")
	}
	if len(action.Aliases) > 0 {
		seen := make(map[string]struct{}, len(action.Aliases))
		nameKey := strings.ToLower(name)
		for _, raw := range action.Aliases {
			alias := strings.TrimSpace(strings.ReplaceAll(raw, "\x00", ""))
			if alias == "" {
				continue
			}
			key := strings.ToLower(alias)
			if key == nameKey {
				continue
			}
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			out.Aliases = append(out.Aliases, alias)
		}
	}
	return out, true
}

// FindToolAction returns the action whose name or alias matches query
// case-insensitively. Names take precedence over aliases.
func FindToolAction(actions []ToolActionConfig, query string) (ToolActionConfig, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return ToolActionConfig{}, false
	}
	for _, action := range actions {
		if strings.ToLower(strings.TrimSpace(action.Name)) == query {
			return action, true
		}
	}
	for _, action := range actions {
		for _, alias := range action.Aliases {
			if strings.ToLower(strings.TrimSpace(alias)) == query {
				return action, true
			}
		}
	}
	return ToolActionConfig{}, false
}

// UpsertToolAction replaces the action with the same name (case-insensitive)
// in place, or appends a new normalized action. Invalid actions leave the list
// unchanged (normalized).
func UpsertToolAction(actions []ToolActionConfig, action ToolActionConfig) []ToolActionConfig {
	normalized := NormalizeToolActions(actions)
	next, ok := normalizeToolAction(action)
	if !ok {
		return normalized
	}
	nameKey := strings.ToLower(next.Name)
	for i := range normalized {
		if strings.ToLower(normalized[i].Name) == nameKey {
			normalized[i] = next
			return normalized
		}
	}
	return append(normalized, next)
}
