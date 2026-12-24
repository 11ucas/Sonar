package mainwin

import (
	"errors"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestNormalizeSettingsTabGolden(t *testing.T) {
	tabs := []string{
		SettingsTabGeneral,
		SettingsTabAppearance,
		SettingsTabDevices,
		SettingsTabTransfers,
		SettingsTabConnect,
		SettingsTabSync,
		SettingsTabTimeline,
		SettingsTabPlans,
		SettingsTabShortcuts,
		SettingsTabDefaultApps,
		SettingsTabAppResources,
		SettingsTabAbout,
	}
	seen := map[string]bool{}
	for _, tab := range tabs {
		if seen[tab] {
			t.Fatalf("duplicate settings tab id %q", tab)
		}
		seen[tab] = true
		if got := normalizeSettingsTab(tab); got != tab {
			t.Errorf("normalizeSettingsTab(%q) = %q, want itself", tab, got)
		}
	}
	for _, raw := range []string{"", " ", "General", " unknown ", "TRANSFERS", "connections", "recent"} {
		if got := normalizeSettingsTab(raw); got != SettingsTabGeneral {
			t.Errorf("normalizeSettingsTab(%q) = %q, want %q", raw, got, SettingsTabGeneral)
		}
	}
}

func TestSettingsModalCategoryListAndSubpageNavigation(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{}
	}

	pages := []struct {
		id       string
		titleKey string
	}{
		{SettingsTabGeneral, "settings.cat_general"},
		{SettingsTabAppearance, "settings.cat_appearance"},
		{SettingsTabDevices, "settings.cat_devices"},
		{SettingsTabTransfers, "settings.cat_transfers"},
		{SettingsTabConnect, "settings.cat_connect"},
		{SettingsTabSync, "settings.cat_sync"},
		{SettingsTabTimeline, "settings.cat_timeline"},
		{SettingsTabPlans, "settings.cat_plans"},
		{SettingsTabShortcuts, "settings.cat_shortcuts"},
		{SettingsTabDefaultApps, "settings.cat_default_apps"},
		{SettingsTabAppResources, "settings.cat_app_resources"},
		{SettingsTabAbout, "settings.cat_about"},
	}

	app.OpenSettingsModal(SettingsTabGeneral)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)

	for _, page := range pages {
		label := app.t(page.titleKey)
		if !tt.HasText(label) {
			t.Fatalf("settings nav missing category label %q", label)
		}
	}

	for _, page := range pages[1:] {
		label := app.t(page.titleKey)
		if err := tt.Click(label); err != nil {
			t.Fatalf("click category %q: %v", page.id, err)
		}
		tt.Frame()
		if app.settingsTab != page.id {
			t.Fatalf("clicked %q but settingsTab = %q", page.id, app.settingsTab)
		}
		if !tt.HasText(app.t(page.titleKey)) {
			t.Fatalf("page %q missing title %q", page.id, app.t(page.titleKey))
		}
	}

	// Switching language re-renders every category with localized labels.
	app.SetLanguage(i18n.LangZH)
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, page := range pages {
		if !tt.HasText(app.t(page.titleKey)) {
			t.Fatalf("zh settings nav missing category label %q", app.t(page.titleKey))
		}
	}
}

func TestSettingsModalOpenResetsTransientStatePerCategory(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{}
	}
	tabs := []string{
		SettingsTabGeneral,
		SettingsTabAppearance,
		SettingsTabDevices,
		SettingsTabTransfers,
		SettingsTabConnect,
		SettingsTabSync,
		SettingsTabTimeline,
		SettingsTabPlans,
		SettingsTabShortcuts,
		SettingsTabDefaultApps,
		SettingsTabAppResources,
		SettingsTabAbout,
	}

	for _, tab := range tabs {
		app.deviceMenuOpen = true
		app.settingsLangOpen = true
		app.settingsSyncHistoryOpen = true
		app.settingsSyncHistoryConfigID = "cfg"
		app.settingsSyncHistoryPath = "/tmp/x"
		app.settingsSyncHistoryIsDir = true
		app.settingsSyncHistoryRows = []store.SyncHistoryRecord{{}}
		app.settingsSyncHistoryLimit = 100
		app.syncRulePicker = "rule"
		app.syncDeviceSelectOpen = true
		app.savedPlanDraftOpen = true
		app.savedPlanDraftID = "plan-stale"
		app.savedPlanDraft.Name = "Stale"
		app.savedPlanDraftErr = "stale error"
		app.savedPlanDraftConfirm = "weak"
		app.savedPlansErr = "stale plans error"
		app.settingsAppResourceTab = appResourceSettingsTabEnabled
		app.connectTab = connectTabPaired
		app.transferScopeAll = false

		app.OpenSettingsModal(tab)
		if !app.settingsOpen || app.settingsTab != tab {
			t.Fatalf("OpenSettingsModal(%q): open=%v tab=%q", tab, app.settingsOpen, app.settingsTab)
		}
		if app.deviceMenuOpen || app.settingsLangOpen || app.syncRulePicker != "" || app.syncDeviceSelectOpen {
			t.Fatalf("OpenSettingsModal(%q) left transient UI state: deviceMenu=%v lang=%v rule=%q deviceSelect=%v",
				tab, app.deviceMenuOpen, app.settingsLangOpen, app.syncRulePicker, app.syncDeviceSelectOpen)
		}
		if app.settingsSyncHistoryOpen || app.settingsSyncHistoryConfigID != "" ||
			app.settingsSyncHistoryPath != "" || app.settingsSyncHistoryIsDir ||
			app.settingsSyncHistoryRows != nil || app.settingsSyncHistoryLimit != 0 {
			t.Fatalf("OpenSettingsModal(%q) did not reset sync history: open=%v cfg=%q path=%q dir=%v rows=%d limit=%d",
				tab, app.settingsSyncHistoryOpen, app.settingsSyncHistoryConfigID,
				app.settingsSyncHistoryPath, app.settingsSyncHistoryIsDir,
				len(app.settingsSyncHistoryRows), app.settingsSyncHistoryLimit)
		}
		if tab == SettingsTabConnect && app.connectTab != connectTabLink {
			t.Fatalf("Connect open did not select link subpage: %q", app.connectTab)
		}
		if tab == SettingsTabAppResources && app.settingsAppResourceTab != "" {
			t.Fatalf("App Resources open did not reset subpage: %q", app.settingsAppResourceTab)
		}
		if app.savedPlanDraftOpen || app.savedPlanDraftID != "" || app.savedPlanDraft.Name != "" ||
			app.savedPlanDraftErr != "" || app.savedPlanDraftConfirm != "" || app.savedPlanBusy == nil {
			t.Fatalf("OpenSettingsModal(%q) did not reset saved plan transient state: open=%v id=%q name=%q err=%q confirm=%q busy=%v",
				tab, app.savedPlanDraftOpen, app.savedPlanDraftID, app.savedPlanDraft.Name, app.savedPlanDraftErr, app.savedPlanDraftConfirm, app.savedPlanBusy)
		}
		if tab == SettingsTabTransfers && !app.transferScopeAll {
			t.Fatal("local Transfers open should show all-scope jobs")
		}
		if tab == SettingsTabDevices && !app.settingsDevicesSet {
			t.Fatal("Devices open should refresh device list")
		}
		app.CloseSettingsModal()
		if app.settingsOpen {
			t.Fatalf("CloseSettingsModal left settingsOpen=true after %q", tab)
		}
	}

	// Unknown categories normalize to General even through the public opener.
	app.OpenSettingsModal("not-a-tab")
	if app.settingsTab != SettingsTabGeneral {
		t.Fatalf("fallback settingsTab = %q, want %q", app.settingsTab, SettingsTabGeneral)
	}
	app.CloseSettingsModal()
}

func TestSettingsModalCloseCleanupOwnsSubpagesAndShortcutCapture(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	var captured []bool
	app.SetShortcutCaptureHandler(func(on bool) { captured = append(captured, on) })
	app.settingsOpen = true
	app.shortcutRecordingAction = "rename"
	app.shortcutRecordingSlot = 1
	app.shortcutErr = errors.New("bad binding")
	app.shortcutErrAction = "rename"
	app.shortcutErrSlot = 1
	app.shortcutPageErr = errors.New("page error")
	app.settingsLangOpen = true
	app.appPickerOpen = true
	app.appPickerTargetEntry = &provider.Entry{Path: "/tmp/a"}
	app.appPickerQuery = "query"
	app.appPickerErr = "picker error"
	app.appPickerAlwaysOpen = true
	app.syncEditOpen = true
	app.syncEditID = "sync-1"
	app.syncDraftErr = "draft error"
	app.syncRulePicker = "rule"
	app.syncDeviceSelectOpen = true
	app.syncFolderPickerOpen = true
	app.syncFolderPicker = &syncFolderPickerState{HostID: "h"}
	app.settingsSyncHistoryOpen = true
	app.settingsSyncHistoryConfigID = "cfg"
	app.settingsSyncHistoryPath = "/tmp/x"
	app.settingsSyncHistoryIsDir = true
	app.settingsSyncHistoryRows = []store.SyncHistoryRecord{{}}
	app.settingsSyncHistoryLimit = 50

	app.CloseSettingsModal()

	if app.settingsOpen {
		t.Fatal("CloseSettingsModal left settingsOpen=true")
	}
	if len(captured) != 1 || captured[0] {
		t.Fatalf("shortcut capture release = %v, want [false]", captured)
	}
	if app.shortcutRecordingAction != "" || app.shortcutRecordingSlot != -1 {
		t.Fatalf("recording state not cleared: action=%q slot=%d", app.shortcutRecordingAction, app.shortcutRecordingSlot)
	}
	if app.shortcutErr != nil || app.shortcutErrAction != "" || app.shortcutErrSlot != -1 || app.shortcutPageErr != nil {
		t.Fatalf("shortcut errors not cleared: err=%v action=%q slot=%d page=%v",
			app.shortcutErr, app.shortcutErrAction, app.shortcutErrSlot, app.shortcutPageErr)
	}
	if app.settingsLangOpen {
		t.Fatal("language dropdown left open")
	}
	if app.appPickerOpen || app.appPickerTargetEntry != nil || app.appPickerQuery != "" ||
		app.appPickerErr != "" || app.appPickerAlwaysOpen {
		t.Fatalf("app picker not cleared: open=%v target=%v query=%q err=%q always=%v",
			app.appPickerOpen, app.appPickerTargetEntry, app.appPickerQuery, app.appPickerErr, app.appPickerAlwaysOpen)
	}
	if app.syncEditOpen || app.syncEditID != "" || app.syncDraftErr != "" ||
		app.syncRulePicker != "" || app.syncDeviceSelectOpen ||
		app.syncFolderPickerOpen || app.syncFolderPicker != nil {
		t.Fatalf("sync subpage state not cleared: edit=%v id=%q err=%q rule=%q deviceSelect=%v pickerOpen=%v picker=%v",
			app.syncEditOpen, app.syncEditID, app.syncDraftErr, app.syncRulePicker,
			app.syncDeviceSelectOpen, app.syncFolderPickerOpen, app.syncFolderPicker)
	}
	if app.settingsSyncHistoryOpen || app.settingsSyncHistoryConfigID != "" ||
		app.settingsSyncHistoryPath != "" || app.settingsSyncHistoryIsDir ||
		app.settingsSyncHistoryRows != nil || app.settingsSyncHistoryLimit != 0 {
		t.Fatalf("sync history not cleared: open=%v cfg=%q path=%q dir=%v rows=%d limit=%d",
			app.settingsSyncHistoryOpen, app.settingsSyncHistoryConfigID,
			app.settingsSyncHistoryPath, app.settingsSyncHistoryIsDir,
			len(app.settingsSyncHistoryRows), app.settingsSyncHistoryLimit)
	}
}
