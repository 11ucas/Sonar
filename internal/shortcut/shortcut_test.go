package shortcut

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestParseFormatRoundTrip(t *testing.T) {
	tests := []string{
		"CmdOrCtrl+K",
		"CmdOrCtrl+Shift+F",
		"CmdOrCtrl+BracketLeft",
		"CmdOrCtrl+BracketRight",
		"CmdOrCtrl+Backslash",
		"Alt+Shift+Space",
		"CmdOrCtrl+,",
		"F2",
		"Delete",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			first, err := Parse(input)
			if err != nil {
				t.Fatalf("Parse(%q): %v", input, err)
			}
			formatted := first.String()
			second, err := Parse(formatted)
			if err != nil {
				t.Fatalf("Parse(%q) formatted as %q: %v", input, formatted, err)
			}
			if !first.Equal(second) {
				t.Fatalf("round trip changed %q: %#v != %#v", input, first, second)
			}
		})
	}
}

func TestFromUIMapsPrimaryModifierToCmdOrCtrl(t *testing.T) {
	b := FromUI(ui.Cmd|ui.Shift, ui.KeyK)
	if got := b.String(); got != "CmdOrCtrl+Shift+K" {
		t.Fatalf("unexpected portable recording: %q", got)
	}
	if got := b.UIMods(); got != ui.Cmd|ui.Shift {
		t.Fatalf("recording did not resolve back to the platform modifiers: %v", got)
	}
}

func TestChordValidation(t *testing.T) {
	bareLetter, _ := Parse("A")
	if err := validateChord(bareLetter); !errors.Is(err, ErrInvalidChord) {
		t.Fatalf("expected bare letter to be invalid, got %v", err)
	}
	if err := validateChord(Binding{Mods: ModCtrl}); !errors.Is(err, ErrInvalidChord) {
		t.Fatalf("expected modifier-only chord to be invalid, got %v", err)
	}
	for _, raw := range []string{"F2", "Delete", "Backspace", "Space"} {
		b, err := Parse(raw)
		if err != nil {
			t.Fatalf("Parse(%q): %v", raw, err)
		}
		if err := validateChord(b); err != nil {
			t.Fatalf("expected %q to be allowed, got %v", raw, err)
		}
	}
	if err := validateChord(Binding{Mods: ModCtrl, Key: ui.KeyContextMenu}); !errors.Is(err, ErrInvalidChord) {
		t.Fatalf("expected unsupported key to be invalid, got %v", err)
	}
	shiftA, _ := Parse("Shift+A")
	if err := validateChord(shiftA); err != nil {
		t.Fatalf("expected modifier combination to be allowed, got %v", err)
	}
	if _, err := Parse("Ctrl"); err == nil {
		t.Fatalf("expected modifier-only shortcut string to fail parsing")
	}
}

func TestKeymapConflictsAndGlobalQuickJumpException(t *testing.T) {
	km := NewKeymap(nil, "")

	toggleSidebar, err := Parse("CmdOrCtrl+B")
	if err != nil {
		t.Fatal(err)
	}
	err = km.Validate(ActionQuickJump, 0, toggleSidebar)
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.ActionID != ActionToggleSidebar {
		t.Fatalf("expected conflict with toggle sidebar, got %v", err)
	}

	quickJump, err := Parse(km.Accelerator(ActionQuickJump))
	if err != nil {
		t.Fatal(err)
	}
	if err := km.Validate(ActionGlobalQuickJump, 0, quickJump); err != nil {
		t.Fatalf("expected global Quick Jump to overlap Quick Jump, got %v", err)
	}

	if err := km.Validate(ActionCopy, 0, Binding{Mods: ModCtrl, Key: ui.KeyJ}); !errors.Is(err, ErrInvalidChord) {
		t.Fatalf("expected fixed system action to reject edits, got %v", err)
	}
	if err := km.Validate("unknown_action", 0, Binding{Mods: ModCtrl, Key: ui.KeyJ}); !errors.Is(err, ErrInvalidChord) {
		t.Fatalf("expected unknown action to reject edits, got %v", err)
	}
}

func TestPlatformDefaultsAndDisplay(t *testing.T) {
	global, ok := ActionByID(ActionGlobalQuickJump)
	if !ok {
		t.Fatal("global Quick Jump action missing")
	}
	if got := global.DefaultBindings("darwin"); len(got) != 1 || got[0] != "CmdOrCtrl+Shift+F" {
		t.Fatalf("unexpected macOS global default: %#v", got)
	}
	if got := global.DefaultBindings("linux"); len(got) != 1 || got[0] != "Alt+Shift+Space" {
		t.Fatalf("unexpected Linux global default: %#v", got)
	}

	closeWindow, ok := ActionByID(ActionCloseWindow)
	if !ok {
		t.Fatal("close window action missing")
	}
	if got := closeWindow.DefaultBindings("darwin"); len(got) != 1 || got[0] != "Alt+CmdOrCtrl+W" {
		t.Fatalf("unexpected macOS close-window default: %#v", got)
	}
	if got := closeWindow.DefaultBindings("linux"); len(got) != 1 || got[0] != "" {
		t.Fatalf("unexpected Linux close-window default: %#v", got)
	}

	b, err := Parse("CmdOrCtrl+Shift+F")
	if err != nil {
		t.Fatal(err)
	}
	if got := b.Display("darwin"); got != "⇧⌘F" {
		t.Fatalf("unexpected macOS display %q", got)
	}
	if got := b.Display("linux"); got != "Ctrl+Shift+F" {
		t.Fatalf("unexpected Linux display %q", got)
	}
}

func TestKeymapOverridesFallbackLegacyAndUnknownActions(t *testing.T) {
	custom, err := Parse("Ctrl+J")
	if err != nil {
		t.Fatal(err)
	}
	km := NewKeymap(map[string][]string{
		ActionQuickJump: {"Ctrl+J"},
	}, "")
	bindings := km.Bindings(ActionQuickJump)
	if len(bindings) != 2 || !bindings[0].Equal(custom) || bindings[1].IsZero() {
		t.Fatalf("missing slot should fall back independently, got %#v", bindings)
	}
	if got := km.Accelerator(ActionQuickJump); got != "Ctrl+J" {
		t.Fatalf("unexpected portable accelerator %q", got)
	}

	invalid := NewKeymap(map[string][]string{
		ActionQuickJump: {"not a shortcut", ""},
	}, "")
	bindings = invalid.Bindings(ActionQuickJump)
	if got := bindings[0].String(); got != "CmdOrCtrl+K" {
		t.Fatalf("invalid slot should fall back to default, got %q", got)
	}
	if !bindings[1].IsZero() {
		t.Fatalf("explicit empty slot should remain empty, got %#v", bindings[1])
	}

	legacy := NewKeymap(nil, "Ctrl+Alt+L")
	if got := legacy.Accelerator(ActionGlobalQuickJump); got != "Ctrl+Alt+L" {
		t.Fatalf("legacy global shortcut not used: %q", got)
	}
	override := NewKeymap(map[string][]string{
		ActionGlobalQuickJump: {"Ctrl+Alt+G"},
	}, "Ctrl+Alt+L")
	if got := override.Accelerator(ActionGlobalQuickJump); got != "Ctrl+Alt+G" {
		t.Fatalf("shortcuts override should take priority over legacy: %q", got)
	}

	unknown := NewKeymap(map[string][]string{
		"future_action": {"Ctrl+Alt+U"},
	}, "")
	if len(unknown.Bindings("future_action")) != 0 {
		t.Fatalf("unknown actions must not affect runtime bindings")
	}
}
