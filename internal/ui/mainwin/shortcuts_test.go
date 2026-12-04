package mainwin

import (
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

func mustShortcutBinding(t *testing.T, raw string) shortcut.Binding {
	t.Helper()
	b, err := shortcut.Parse(raw)
	if err != nil {
		t.Fatalf("Parse(%q): %v", raw, err)
	}
	return b
}

func TestShortcutRuntimeRebindClearAndReset(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	rebound := mustShortcutBinding(t, "CmdOrCtrl+J")
	if err := app.setShortcutSlot(shortcut.ActionQuickJump, 0, rebound); err != nil {
		t.Fatalf("set Quick Jump: %v", err)
	}

	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("old Quick Jump binding should be inactive after rebind")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("new Quick Jump binding should open the modal")
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()

	if err := app.clearShortcutSlot(shortcut.ActionQuickJump, 0); err != nil {
		t.Fatalf("clear Quick Jump slot: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("cleared Quick Jump slot should be inactive")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("other Quick Jump alias should remain active after clearing one slot")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	tt.Frame()

	if err := app.resetShortcutAction(shortcut.ActionQuickJump); err != nil {
		t.Fatalf("reset Quick Jump: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("reset should restore the default Quick Jump binding")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()

	sidebar := mustShortcutBinding(t, "CmdOrCtrl+Alt+B")
	if err := app.setShortcutSlot(shortcut.ActionToggleSidebar, 0, sidebar); err != nil {
		t.Fatalf("set sidebar binding: %v", err)
	}
	if err := app.resetAllShortcuts(); err != nil {
		t.Fatalf("reset all shortcuts: %v", err)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionToggleSidebar); got != "CmdOrCtrl+B" {
		t.Fatalf("reset all should restore defaults, got %q", got)
	}
}

func TestShortcutRuntimeConflictAndFixedActions(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	before := app.ShortcutAccelerator(shortcut.ActionQuickJump)
	err := app.setShortcutSlot(shortcut.ActionQuickJump, 0, mustShortcutBinding(t, "CmdOrCtrl+B"))
	var conflict *shortcut.ConflictError
	if !errors.As(err, &conflict) || conflict.ActionID != shortcut.ActionToggleSidebar {
		t.Fatalf("expected conflict with toggle sidebar, got %v", err)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionQuickJump); got != before {
		t.Fatalf("conflicting edit changed the binding: %q != %q", got, before)
	}

	err = app.setShortcutSlot(shortcut.ActionCopy, 0, mustShortcutBinding(t, "CmdOrCtrl+Alt+C"))
	if !errors.Is(err, shortcut.ErrInvalidChord) {
		t.Fatalf("fixed system action should reject edits, got %v", err)
	}
	err = app.setShortcutSlot(shortcut.ActionQuickJump, 0, mustShortcutBinding(t, "A"))
	if !errors.Is(err, shortcut.ErrInvalidChord) {
		t.Fatalf("bare letter should be rejected, got %v", err)
	}
}

func TestShortcutGlobalHandlerSuccessAndRollback(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	before := app.ShortcutAccelerator(shortcut.ActionGlobalQuickJump)
	var calls []string
	fail := true
	app.SetGlobalShortcutHandler(func(acc string) error {
		calls = append(calls, acc)
		if fail {
			return errors.New("desktop rejected hotkey")
		}
		return nil
	})

	candidate := mustShortcutBinding(t, "CmdOrCtrl+Alt+G")
	err := app.setShortcutSlot(shortcut.ActionGlobalQuickJump, 0, candidate)
	if !errors.Is(err, errShortcutUnavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionGlobalQuickJump); got != before {
		t.Fatalf("failed global registration changed binding: %q != %q", got, before)
	}
	if _, ok := app.eng.Config.Shortcuts[shortcut.ActionGlobalQuickJump]; ok {
		t.Fatalf("failed global registration persisted a shortcut override")
	}
	if len(calls) != 1 || calls[0] != "CmdOrCtrl+Alt+G" {
		t.Fatalf("unexpected host callback calls: %#v", calls)
	}

	fail = false
	if err := app.setShortcutSlot(shortcut.ActionGlobalQuickJump, 0, candidate); err != nil {
		t.Fatalf("successful global registration: %v", err)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionGlobalQuickJump); got != "CmdOrCtrl+Alt+G" {
		t.Fatalf("global binding did not update: %q", got)
	}
	if got := app.eng.Config.GlobalShortcut; got != "CmdOrCtrl+Alt+G" {
		t.Fatalf("GlobalShortcut was not synchronized: %q", got)
	}
	if len(calls) != 2 {
		t.Fatalf("expected two host callback calls, got %#v", calls)
	}
}

func TestLegacyGlobalShortcutCountsAsCustomization(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	app.eng.Config.Shortcuts = nil
	app.eng.Config.GlobalShortcut = "Ctrl+Alt+L"
	app.refreshShortcutKeymap()
	if !app.shortcutActionCustomized(shortcut.ActionGlobalQuickJump) {
		t.Fatalf("legacy global_shortcut should offer a per-row reset")
	}
	if !app.shortcutHasCustomizations() {
		t.Fatalf("legacy global_shortcut should enable Reset all")
	}
}

func TestShortcutSettingsRecordingErrorsAndCheatSheet(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	var capture []bool
	app.SetShortcutCaptureHandler(func(active bool) {
		capture = append(capture, active)
	})

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	app.OpenSettingsModal(SettingsTabShortcuts)
	tt.Frame()
	if !tt.HasText("Shortcuts") || !tt.HasText("Quick Jump fuzzy search") {
		t.Fatalf("expected Shortcuts settings page to render")
	}

	app.beginShortcutRecording(shortcut.ActionQuickJump, 0)
	tt.Frame()
	if app.shortcutRecordingAction == "" || !tt.HasText("Press keys…") {
		t.Fatalf("expected recorder state to render")
	}
	if app.handleShortcutCaptureInput(ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, Mods: ui.Ctrl}) != true {
		t.Fatalf("modifier-only input should be consumed")
	}
	if app.shortcutRecordingAction == "" {
		t.Fatalf("modifier-only input should not stop recording")
	}

	tt.Key(ui.Cmd, ui.KeyJ)
	tt.Frame()
	if len(capture) != 2 || !capture[0] || capture[1] {
		t.Fatalf("unexpected capture handler lifecycle: %#v", capture)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionQuickJump); got != "CmdOrCtrl+J" {
		t.Fatalf("recorded binding was not applied: %q", got)
	}
	recordedDisplay := mustShortcutBinding(t, "CmdOrCtrl+J").Display(runtime.GOOS)
	if !app.settingsOpen || app.shortcutRecordingAction != "" || !tt.HasText(recordedDisplay) {
		t.Fatalf("expected settings to stay open and show the new binding")
	}

	app.beginShortcutRecording(shortcut.ActionQuickJump, 0)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyB)
	tt.Frame()
	if app.shortcutErr == nil || !strings.Contains(app.shortcutErrorMessage(app.shortcutErr), "Toggle sidebar") {
		t.Fatalf("expected inline conflict error, got %v", app.shortcutErr)
	}
	if got := app.ShortcutAccelerator(shortcut.ActionQuickJump); got != "CmdOrCtrl+J" {
		t.Fatalf("conflicting recording changed the binding: %q", got)
	}
	if !app.settingsOpen || !tt.HasText("Already used by Toggle sidebar") {
		t.Fatalf("expected conflict error to render without closing settings")
	}

	app.beginShortcutRecording(shortcut.ActionQuickJump, 0)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !app.settingsOpen || app.shortcutRecordingAction != "" {
		t.Fatalf("Escape should cancel recording without closing settings")
	}
	if got := app.ShortcutAccelerator(shortcut.ActionQuickJump); got != "CmdOrCtrl+J" {
		t.Fatalf("canceled recording changed the binding: %q", got)
	}

	app.CloseSettingsModal()
	tt.Frame()
	app.shortcutsOpen = true
	app.shortcutsQuery = ""
	tt.Frame()
	if !tt.HasText("Keyboard Shortcuts") || !tt.HasText(app.ShortcutDisplay(shortcut.ActionQuickJump)) {
		t.Fatalf("cheat sheet should show the current binding")
	}
	if err := tt.Click("Customize…"); err != nil {
		t.Fatalf("click Customize: %v", err)
	}
	tt.Frame()
	if !app.settingsOpen || app.settingsTab != SettingsTabShortcuts || app.shortcutsOpen {
		t.Fatalf("Customize should open Settings > Shortcuts")
	}
}
