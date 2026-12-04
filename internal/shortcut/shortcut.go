package shortcut

import (
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Modifiers are portable chord modifiers. CmdOrCtrl resolves to Command on
// macOS and Control elsewhere; Cmd and Ctrl remain explicit modifiers.
type Modifiers uint8

const (
	ModCmdOrCtrl Modifiers = 1 << iota
	ModCmd
	ModCtrl
	ModAlt
	ModShift
)

// Binding is one parsed keyboard chord.
type Binding struct {
	Mods Modifiers
	Key  ui.Key
}

// IsZero reports whether the binding is an empty slot.
func (b Binding) IsZero() bool { return b.Key == ui.KeyUnknown && b.Mods == 0 }

// Equal reports whether two bindings are the same chord.
func (b Binding) Equal(other Binding) bool {
	return b.UIMods() == other.UIMods() && b.Key == other.Key
}

// UIMods resolves portable modifiers for the current platform.
func (b Binding) UIMods() ui.Modifiers {
	var mods ui.Modifiers
	if b.Mods&ModCmdOrCtrl != 0 {
		mods |= ui.Cmd
	}
	if b.Mods&ModCmd != 0 {
		mods |= ui.Super
	}
	if b.Mods&ModCtrl != 0 {
		mods |= ui.Ctrl
	}
	if b.Mods&ModAlt != 0 {
		mods |= ui.Alt
	}
	if b.Mods&ModShift != 0 {
		mods |= ui.Shift
	}
	return mods
}

// FromUI converts a recorded MyGo chord to its portable representation.
// The platform primary modifier is stored as CmdOrCtrl so recordings remain
// portable between macOS, Linux and Windows.
func FromUI(mods ui.Modifiers, key ui.Key) Binding {
	var portable Modifiers
	if mods&ui.Cmd != 0 {
		portable |= ModCmdOrCtrl
		mods &^= ui.Cmd
	}
	if mods&ui.Ctrl != 0 {
		portable |= ModCtrl
		mods &^= ui.Ctrl
	}
	if mods&ui.Super != 0 {
		portable |= ModCmd
		mods &^= ui.Super
	}
	if mods&ui.Alt != 0 {
		portable |= ModAlt
		mods &^= ui.Alt
	}
	if mods&ui.Shift != 0 {
		portable |= ModShift
	}
	return Binding{Mods: portable, Key: key}
}

// Parse parses a portable shortcut string such as "CmdOrCtrl+Shift+K".
// An empty string parses to an empty binding.
func Parse(s string) (Binding, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Binding{}, nil
	}
	parts := strings.Split(s, "+")
	var mods Modifiers
	var key ui.Key
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if m, ok := parseModifier(part); ok {
			mods |= m
			continue
		}
		k, ok := parseKey(part)
		if !ok {
			return Binding{}, fmt.Errorf("unknown key %q", part)
		}
		if key != ui.KeyUnknown {
			return Binding{}, fmt.Errorf("multiple keys in %q", s)
		}
		key = k
	}
	if key == ui.KeyUnknown {
		return Binding{}, errors.New("shortcut has no key")
	}
	return Binding{Mods: mods, Key: key}, nil
}

// String formats a binding as a portable config string.
func (b Binding) String() string {
	if b.IsZero() {
		return ""
	}
	var parts []string
	if b.Mods&ModCmdOrCtrl != 0 {
		parts = append(parts, "CmdOrCtrl")
	}
	if b.Mods&ModCmd != 0 {
		parts = append(parts, "Cmd")
	}
	if b.Mods&ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if b.Mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if b.Mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, keyName(b.Key))
	return strings.Join(parts, "+")
}

// Display formats a binding for the given OS ("darwin", "linux", "windows").
func (b Binding) Display(goos string) string {
	if b.IsZero() {
		return ""
	}
	if goos == "darwin" {
		var parts []string
		if b.Mods&ModCtrl != 0 {
			parts = append(parts, "⌃")
		}
		if b.Mods&ModAlt != 0 {
			parts = append(parts, "⌥")
		}
		if b.Mods&ModShift != 0 {
			parts = append(parts, "⇧")
		}
		if b.Mods&(ModCmdOrCtrl|ModCmd) != 0 {
			parts = append(parts, "⌘")
		}
		parts = append(parts, macKeyName(b.Key))
		return strings.Join(parts, "")
	}
	var parts []string
	if b.Mods&(ModCmdOrCtrl|ModCtrl) != 0 {
		parts = append(parts, "Ctrl")
	}
	if b.Mods&ModCmd != 0 {
		parts = append(parts, "Cmd")
	}
	if b.Mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if b.Mods&ModShift != 0 {
		parts = append(parts, "Shift")
	}
	parts = append(parts, keyName(b.Key))
	return strings.Join(parts, "+")
}

func parseModifier(s string) (Modifiers, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "cmdorctrl", "commandorcontrol", "mod":
		return ModCmdOrCtrl, true
	case "cmd", "command", "super", "meta":
		return ModCmd, true
	case "ctrl", "control":
		return ModCtrl, true
	case "alt", "option", "opt":
		return ModAlt, true
	case "shift":
		return ModShift, true
	default:
		return 0, false
	}
}

func parseKey(s string) (ui.Key, bool) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if len([]rune(norm)) == 1 {
		r := []rune(norm)[0]
		switch {
		case r >= 'a' && r <= 'z':
			return ui.KeyA + ui.Key(r-'a'), true
		case r >= '0' && r <= '9':
			return ui.Key0 + ui.Key(r-'0'), true
		}
		switch r {
		case '-':
			return ui.KeyMinus, true
		case '=':
			return ui.KeyEqual, true
		case ',':
			return ui.KeyComma, true
		case '.':
			return ui.KeyPeriod, true
		case '/':
			return ui.KeySlash, true
		case ';':
			return ui.KeySemicolon, true
		case '\'':
			return ui.KeyQuote, true
		case '[':
			return ui.KeyBracketLeft, true
		case ']':
			return ui.KeyBracketRight, true
		case '\\':
			return ui.KeyBackslash, true
		case '`':
			return ui.KeyBackquote, true
		}
	}
	switch norm {
	case "enter", "return":
		return ui.KeyEnter, true
	case "escape", "esc":
		return ui.KeyEscape, true
	case "backspace":
		return ui.KeyBackspace, true
	case "tab":
		return ui.KeyTab, true
	case "space":
		return ui.KeySpace, true
	case "delete", "del":
		return ui.KeyDelete, true
	case "insert", "ins":
		return ui.KeyInsert, true
	case "home":
		return ui.KeyHome, true
	case "end":
		return ui.KeyEnd, true
	case "pageup", "pgup":
		return ui.KeyPageUp, true
	case "pagedown", "pgdn":
		return ui.KeyPageDown, true
	case "left", "arrowleft":
		return ui.KeyLeft, true
	case "right", "arrowright":
		return ui.KeyRight, true
	case "up", "arrowup":
		return ui.KeyUp, true
	case "down", "arrowdown":
		return ui.KeyDown, true
	case "minus":
		return ui.KeyMinus, true
	case "equal", "equals":
		return ui.KeyEqual, true
	case "comma":
		return ui.KeyComma, true
	case "period", "dot":
		return ui.KeyPeriod, true
	case "slash":
		return ui.KeySlash, true
	case "semicolon":
		return ui.KeySemicolon, true
	case "quote", "apostrophe":
		return ui.KeyQuote, true
	case "bracketleft", "leftbracket":
		return ui.KeyBracketLeft, true
	case "bracketright", "rightbracket":
		return ui.KeyBracketRight, true
	case "backslash":
		return ui.KeyBackslash, true
	case "backquote", "grave":
		return ui.KeyBackquote, true
	case "plus":
		return ui.KeyEqual, true
	}
	if strings.HasPrefix(norm, "f") {
		n := 0
		if _, err := fmt.Sscanf(norm, "f%d", &n); err == nil && n >= 1 && n <= 12 {
			return ui.KeyF1 + ui.Key(n-1), true
		}
	}
	return ui.KeyUnknown, false
}

func keyName(k ui.Key) string {
	switch k {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	}
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('A' + int(k-ui.KeyA)))
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return string(rune('0' + int(k-ui.Key0)))
	}
	if k >= ui.KeyF1 && k <= ui.KeyF12 {
		return fmt.Sprintf("F%d", int(k-ui.KeyF1)+1)
	}
	return ""
}

func macKeyName(k ui.Key) string {
	switch k {
	case ui.KeyEnter:
		return "↵"
	case ui.KeyEscape:
		return "Esc"
	case ui.KeyBackspace:
		return "⌫"
	case ui.KeyTab:
		return "⇥"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "⌦"
	case ui.KeyLeft:
		return "←"
	case ui.KeyRight:
		return "→"
	case ui.KeyUp:
		return "↑"
	case ui.KeyDown:
		return "↓"
	}
	return keyName(k)
}

// ErrInvalidChord reports a chord that cannot be saved.
var ErrInvalidChord = errors.New("invalid shortcut")

// ErrReservedShortcut reports a chord owned by the operating system.
var ErrReservedShortcut = errors.New("reserved shortcut")

// ConflictError identifies the action already using a chord.
type ConflictError struct {
	ActionID string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("shortcut conflicts with %s", e.ActionID)
}

// Keymap is a compiled, platform-resolved shortcut set.
type Keymap struct {
	bindings  map[string][]Binding
	overrides map[string][]string
}

// NewKeymap compiles overrides over the registry defaults. legacyGlobal is
// used only when the overrides map has no global Quick Jump entry.
func NewKeymap(overrides map[string][]string, legacyGlobal string) *Keymap {
	km := &Keymap{
		bindings:  make(map[string][]Binding, len(Actions)),
		overrides: cloneOverrides(overrides),
	}
	if km.overrides == nil {
		km.overrides = map[string][]string{}
	}
	if _, ok := overrides[ActionGlobalQuickJump]; !ok && strings.TrimSpace(legacyGlobal) != "" {
		km.overrides[ActionGlobalQuickJump] = []string{strings.TrimSpace(legacyGlobal)}
	}
	for _, action := range Actions {
		km.bindings[action.ID] = km.compileAction(action)
	}
	return km
}

func cloneOverrides(in map[string][]string) map[string][]string {
	if in == nil {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func (k *Keymap) compileAction(action Action) []Binding {
	defaults := action.DefaultBindings(runtime.GOOS)
	if !action.Customizable {
		out := make([]Binding, 0, len(defaults))
		for _, s := range defaults {
			b, err := Parse(s)
			if err != nil {
				return out
			}
			out = append(out, b)
		}
		return out
	}
	override, exists := k.overrides[action.ID]
	out := make([]Binding, len(defaults))
	for i := range defaults {
		raw := defaults[i]
		if exists {
			if i < len(override) {
				raw = override[i]
			} else if len(override) == 0 {
				raw = ""
			}
		}
		b, err := Parse(raw)
		if err != nil {
			b, _ = Parse(defaults[i])
		}
		out[i] = b
	}
	return out
}

// Bindings returns all slots for an action, including empty slots.
func (k *Keymap) Bindings(actionID string) []Binding {
	return append([]Binding(nil), k.bindings[actionID]...)
}

// Primary returns the first non-empty slot for menu accelerator display.
func (k *Keymap) Primary(actionID string) (Binding, bool) {
	for _, b := range k.bindings[actionID] {
		if !b.IsZero() {
			return b, true
		}
	}
	return Binding{}, false
}

// Accelerator returns the portable config string for the primary binding.
func (k *Keymap) Accelerator(actionID string) string {
	if b, ok := k.Primary(actionID); ok {
		return b.String()
	}
	return ""
}

// Display returns all non-empty slots joined for the cheat sheet and settings.
func (k *Keymap) Display(actionID, goos string) string {
	var out []string
	for _, b := range k.bindings[actionID] {
		if !b.IsZero() {
			out = append(out, b.Display(goos))
		}
	}
	return strings.Join(out, " / ")
}

// Validate checks a candidate slot against registry rules and other bindings.
func (k *Keymap) Validate(actionID string, slot int, candidate Binding) error {
	action, ok := ActionByID(actionID)
	if !ok || !action.Customizable {
		return ErrInvalidChord
	}
	if candidate.IsZero() {
		return nil
	}
	if err := validateChord(candidate); err != nil {
		return err
	}
	if isReserved(candidate) {
		return ErrReservedShortcut
	}
	for _, other := range Actions {
		otherBindings := k.bindings[other.ID]
		for i, b := range otherBindings {
			if b.IsZero() {
				continue
			}
			if other.ID == actionID && i == slot {
				continue
			}
			if candidate.Equal(b) && other.ID == actionID {
				return &ConflictError{ActionID: actionID}
			}
			if candidate.Equal(b) && !sameCommandAllowed(actionID, other.ID) {
				return &ConflictError{ActionID: other.ID}
			}
		}
	}
	return nil
}

func sameCommandAllowed(a, b string) bool {
	return (a == ActionQuickJump && b == ActionGlobalQuickJump) ||
		(a == ActionGlobalQuickJump && b == ActionQuickJump)
}

func validateChord(b Binding) error {
	if b.Key == ui.KeyUnknown {
		return ErrInvalidChord
	}
	if keyName(b.Key) == "" {
		return ErrInvalidChord
	}
	if isBareTextKey(b.Key) && b.Mods == 0 {
		return ErrInvalidChord
	}
	return nil
}

func isBareTextKey(key ui.Key) bool {
	return (key >= ui.KeyA && key <= ui.KeyZ) || (key >= ui.Key0 && key <= ui.Key9)
}

func isReserved(b Binding) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	mods := b.UIMods()
	for _, reserved := range []Binding{
		{Mods: ModCmdOrCtrl, Key: ui.KeyQ},
		{Mods: ModCmdOrCtrl, Key: ui.KeyH},
		{Mods: ModCmdOrCtrl, Key: ui.KeyM},
		{Mods: ModCmdOrCtrl | ModAlt, Key: ui.KeyH},
		{Mods: ModCmdOrCtrl | ModCtrl, Key: ui.KeyF},
	} {
		if mods == reserved.UIMods() && b.Key == reserved.Key {
			return true
		}
	}
	return false
}

// DefaultSlots returns a copy of the action's platform default slots.
func DefaultSlots(actionID string) []string {
	action, ok := ActionByID(actionID)
	if !ok {
		return nil
	}
	return action.DefaultBindings(runtime.GOOS)
}

// DefaultGlobalShortcut returns the platform default for global Quick Jump.
func DefaultGlobalShortcut() string {
	action, _ := ActionByID(ActionGlobalQuickJump)
	for _, raw := range action.DefaultBindings(runtime.GOOS) {
		if strings.TrimSpace(raw) != "" {
			return raw
		}
	}
	return ""
}

// EffectiveGlobalShortcut resolves the global Quick Jump slot from overrides
// and the legacy global_shortcut value.
func EffectiveGlobalShortcut(overrides map[string][]string, legacy string) string {
	km := NewKeymap(overrides, legacy)
	return km.Accelerator(ActionGlobalQuickJump)
}

// IsCustomized reports whether an action has an explicit override entry.
func IsCustomized(overrides map[string][]string, actionID string) bool {
	_, ok := overrides[actionID]
	return ok
}
