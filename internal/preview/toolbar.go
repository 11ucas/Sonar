package preview

import (
	"errors"
	"fmt"
	"strings"
)

const (
	ToolbarProtocolVersion = 1
	maxToolbarItems        = 18
	maxToolbarMenuItems    = 24
	maxToolbarTextLen      = 240
)

// ToolbarMenuItem is one option in a menu or segmented toolbar control.
type ToolbarMenuItem struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Icon     string `json:"icon,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// ToolbarItem describes one plugin-owned control rendered by the native preview toolbar.
// Kind is one of button, toggle, segmented, menu, search or stepper.
type ToolbarItem struct {
	ID          string            `json:"id"`
	Kind        string            `json:"kind"`
	Icon        string            `json:"icon"`
	Tooltip     string            `json:"tooltip"`
	Shortcut    string            `json:"shortcut,omitempty"`
	Active      bool              `json:"active,omitempty"`
	Disabled    bool              `json:"disabled,omitempty"`
	Placeholder string            `json:"placeholder,omitempty"`
	Value       int               `json:"value,omitempty"`
	Total       int               `json:"total,omitempty"`
	Min         int               `json:"min,omitempty"`
	Max         int               `json:"max,omitempty"`
	Selected    string            `json:"selected,omitempty"`
	Items       []ToolbarMenuItem `json:"items,omitempty"`
}

// ToolbarSpec is registered by a WebView plugin after its preview loads.
type ToolbarSpec struct {
	Primary   []ToolbarItem `json:"primary,omitempty"`
	Secondary []ToolbarItem `json:"secondary,omitempty"`
	Meta      []string      `json:"meta,omitempty"`
}

// ToolbarStatePatch updates one registered toolbar item.
type ToolbarStatePatch struct {
	ID       string `json:"id"`
	Active   *bool  `json:"active,omitempty"`
	Disabled *bool  `json:"disabled,omitempty"`
	Value    *int   `json:"value,omitempty"`
	Total    *int   `json:"total,omitempty"`
	Selected string `json:"selected,omitempty"`
}

func normalizeToolbarSpec(spec *ToolbarSpec) error {
	if spec == nil {
		return errors.New("toolbar: empty spec")
	}
	if len(spec.Primary) > maxToolbarItems || len(spec.Secondary) > maxToolbarItems {
		return fmt.Errorf("toolbar: too many items (max %d per row)", maxToolbarItems)
	}
	seen := make(map[string]struct{})
	for _, list := range [][]ToolbarItem{spec.Primary, spec.Secondary} {
		for i := range list {
			item := &list[i]
			item.ID = strings.TrimSpace(item.ID)
			item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
			if item.ID == "" {
				return errors.New("toolbar: item id is required")
			}
			if _, exists := seen[item.ID]; exists {
				return fmt.Errorf("toolbar: duplicate item id %q", item.ID)
			}
			seen[item.ID] = struct{}{}
			if item.Kind == "" {
				item.Kind = "button"
			}
			switch item.Kind {
			case "button", "toggle", "segmented", "menu", "search", "stepper":
			default:
				return fmt.Errorf("toolbar: unsupported item kind %q", item.Kind)
			}
			if len(item.Icon) > 64 || len(item.Tooltip) > maxToolbarTextLen || len(item.Shortcut) > 64 ||
				len(item.Placeholder) > maxToolbarTextLen {
				return errors.New("toolbar: item text is too long")
			}
			if len(item.Items) > maxToolbarMenuItems {
				return fmt.Errorf("toolbar: too many options for %q", item.ID)
			}
			for j := range item.Items {
				opt := &item.Items[j]
				opt.ID = strings.TrimSpace(opt.ID)
				if opt.ID == "" || len(opt.Label) > maxToolbarTextLen || len(opt.Icon) > 64 {
					return fmt.Errorf("toolbar: invalid option for %q", item.ID)
				}
			}
		}
	}
	if len(spec.Meta) > 12 {
		return errors.New("toolbar: too many metadata entries")
	}
	for i := range spec.Meta {
		spec.Meta[i] = strings.TrimSpace(spec.Meta[i])
		if len(spec.Meta[i]) > maxToolbarTextLen {
			return errors.New("toolbar: metadata is too long")
		}
	}
	return nil
}

func cloneToolbarSpec(in ToolbarSpec) ToolbarSpec {
	out := ToolbarSpec{
		Primary:   append([]ToolbarItem(nil), in.Primary...),
		Secondary: append([]ToolbarItem(nil), in.Secondary...),
		Meta:      append([]string(nil), in.Meta...),
	}
	for i := range out.Primary {
		out.Primary[i].Items = append([]ToolbarMenuItem(nil), out.Primary[i].Items...)
	}
	for i := range out.Secondary {
		out.Secondary[i].Items = append([]ToolbarMenuItem(nil), out.Secondary[i].Items...)
	}
	return out
}

// SetToolbar registers the authenticated plugin's native toolbar specification.
func (m *Manager) SetToolbar(token string, spec ToolbarSpec) error {
	if err := normalizeToolbarSpec(&spec); err != nil {
		return err
	}
	m.mu.Lock()
	target, ok := m.targets[token]
	if !ok || target.PluginID == "" {
		m.mu.Unlock()
		return errors.New("toolbar: unknown preview token")
	}
	m.toolbars[token] = cloneToolbarSpec(spec)
	m.mu.Unlock()
	m.notifyToolbar(token)
	return nil
}

// UpdateToolbarState applies a state patch to one toolbar item for a preview token.
func (m *Manager) UpdateToolbarState(token string, patch ToolbarStatePatch) error {
	patch.ID = strings.TrimSpace(patch.ID)
	if patch.ID == "" {
		return errors.New("toolbar: state id is required")
	}
	m.mu.Lock()
	spec, ok := m.toolbars[token]
	if !ok {
		m.mu.Unlock()
		return errors.New("toolbar: toolbar is not registered")
	}
	item := findToolbarItem(&spec, patch.ID)
	if item == nil {
		m.mu.Unlock()
		return fmt.Errorf("toolbar: unknown item %q", patch.ID)
	}
	if patch.Active != nil {
		item.Active = *patch.Active
	}
	if patch.Disabled != nil {
		item.Disabled = *patch.Disabled
	}
	if patch.Value != nil {
		item.Value = *patch.Value
	}
	if patch.Total != nil {
		item.Total = *patch.Total
	}
	if patch.Selected != "" {
		item.Selected = patch.Selected
		for i := range item.Items {
			item.Items[i].Active = item.Items[i].ID == patch.Selected
		}
	}
	m.toolbars[token] = spec
	m.mu.Unlock()
	m.notifyToolbar(token)
	return nil
}

func findToolbarItem(spec *ToolbarSpec, id string) *ToolbarItem {
	for _, list := range [][]ToolbarItem{spec.Primary, spec.Secondary} {
		for i := range list {
			if list[i].ID == id {
				return &list[i]
			}
			for j := range list[i].Items {
				if list[i].Items[j].ID == id {
					return &list[i]
				}
			}
		}
	}
	return nil
}

// Toolbar returns a copy of the toolbar registered for a preview token.
func (m *Manager) Toolbar(token string) (ToolbarSpec, bool) {
	m.mu.RLock()
	spec, ok := m.toolbars[token]
	m.mu.RUnlock()
	if !ok {
		return ToolbarSpec{}, false
	}
	return cloneToolbarSpec(spec), true
}

// ClearToolbar removes registrations for tokens that are no longer live.
func (m *Manager) ClearToolbar(tokens ...string) {
	m.mu.Lock()
	for _, token := range tokens {
		delete(m.toolbars, token)
	}
	m.mu.Unlock()
}

// AddOnToolbarChanged registers a listener invoked when a plugin updates its native toolbar.
func (m *Manager) AddOnToolbarChanged(fn func(token string)) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	if m.onToolbarHooks == nil {
		m.onToolbarHooks = make(map[uint64]func(token string))
	}
	m.nextToolbarID++
	id := m.nextToolbarID
	m.onToolbarHooks[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.onToolbarHooks, id)
		m.mu.Unlock()
	}
}

func (m *Manager) notifyToolbar(token string) {
	m.mu.RLock()
	hooks := make([]func(string), 0, len(m.onToolbarHooks))
	for _, fn := range m.onToolbarHooks {
		hooks = append(hooks, fn)
	}
	m.mu.RUnlock()
	for _, fn := range hooks {
		fn(token)
	}
}
