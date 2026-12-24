package mainwin

import (
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

func primaryModifier() ui.Modifiers {
	if runtime.GOOS == "darwin" {
		return ui.Cmd
	}
	return ui.Ctrl
}

func TestShortcutDispatchPrecedenceAndModalScopes(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	tab := app.curTab()
	mod := primaryModifier()

	// Plain Space and Cmd/Ctrl+P both dispatch ActionTogglePreview.
	if tab.ShowPreview {
		t.Fatal("preview should start collapsed")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatal("Space did not toggle preview open")
	}
	tt.Key(mod, ui.KeyP)
	tt.Frame()
	if tab.ShowPreview {
		t.Fatal("primary+ P did not toggle preview closed")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !tab.ShowPreview {
		t.Fatal("Space did not reopen preview")
	}

	// Cmd/Ctrl+B toggles sidebar through the global action dispatch.
	oldSidebar := app.showSidebar
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if app.showSidebar == oldSidebar {
		t.Fatal("primary+B did not toggle sidebar")
	}
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if app.showSidebar != oldSidebar {
		t.Fatal("primary+B did not restore sidebar")
	}

	// A pending confirmation owns the keyboard: shortcuts must not leak through.
	confirmDone := 0
	req := &confirmRequest{title: "Confirm", message: "Blocked", action: "OK", cancel: "Cancel"}
	app.confirmThen(req, func(ok bool) {
		confirmDone++
		if ok {
			t.Error("expected canceled confirmation callback")
		}
	})
	previewBefore := tab.ShowPreview
	sidebarBefore := app.showSidebar
	tt.Key(0, ui.KeySpace)
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if tab.ShowPreview != previewBefore || app.showSidebar != sidebarBefore {
		t.Fatal("shortcuts leaked while confirmation was pending")
	}
	app.resolveConfirm(app.currentConfirm(), false)
	tt.Frame()
	if confirmDone != 1 {
		t.Fatalf("confirm callback count = %d, want 1", confirmDone)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if tab.ShowPreview == previewBefore {
		t.Fatal("shortcuts remained blocked after confirmation resolved")
	}
	previewBefore = tab.ShowPreview

	// Shortcut recording captures/suspends dispatch and releases the host hook.
	var captured []bool
	app.SetShortcutCaptureHandler(func(on bool) { captured = append(captured, on) })
	app.beginShortcutRecording(shortcut.ActionRename, 0)
	tt.Key(0, ui.KeySpace)
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if tab.ShowPreview != previewBefore || app.showSidebar != sidebarBefore {
		t.Fatal("shortcuts dispatched while recording a shortcut")
	}
	app.stopShortcutCapture()
	if len(captured) != 2 || !captured[0] || captured[1] {
		t.Fatalf("capture hook calls = %v, want [true false]", captured)
	}

	// Settings open consumes most shortcuts; primary+P does not toggle preview.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Key(mod, ui.KeyP)
	tt.Frame()
	if !app.settingsOpen || tab.ShowPreview != previewBefore {
		t.Fatalf("shortcut leaked into workspace while settings open: open=%v preview=%v", app.settingsOpen, tab.ShowPreview)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("Escape did not close Settings")
	}

	// Sync history is a nested subpage: first Escape backs out to Sync settings,
	// second Escape closes Settings.
	app.settingsOpen = true
	app.settingsTab = SettingsTabSync
	app.settingsSyncHistoryOpen = true
	app.settingsSyncHistoryConfigID = "cfg"
	app.settingsSyncHistoryPath = "/tmp/x"
	app.settingsSyncHistoryIsDir = true
	app.settingsSyncHistoryLimit = 100
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !app.settingsOpen || app.settingsTab != SettingsTabSync || app.settingsSyncHistoryOpen ||
		app.settingsSyncHistoryConfigID != "" || app.settingsSyncHistoryPath != "" ||
		app.settingsSyncHistoryIsDir || app.settingsSyncHistoryLimit != 0 {
		t.Fatalf("first Escape should only leave sync history: open=%v tab=%q history=%v cfg=%q limit=%d",
			app.settingsOpen, app.settingsTab, app.settingsSyncHistoryOpen,
			app.settingsSyncHistoryConfigID, app.settingsSyncHistoryLimit)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen {
		t.Fatal("second Escape did not close Settings")
	}

	// Shortcuts cheat-sheet modal blocks workspace shortcuts and closes on its toggle.
	app.shortcutsOpen = true
	tt.Frame()
	sidebarBefore = app.showSidebar
	tt.Key(mod, ui.KeyB)
	tt.Frame()
	if app.showSidebar != sidebarBefore {
		t.Fatal("primary+B toggled sidebar while cheat sheet was open")
	}
	tt.Key(mod, ui.KeySlash)
	tt.Frame()
	if app.shortcutsOpen {
		t.Fatal("primary+/ did not close the shortcuts cheat sheet")
	}
}
