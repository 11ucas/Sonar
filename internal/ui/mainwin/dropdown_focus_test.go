package mainwin

import (
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestSettingsLanguageDropdownDismissAndSelectReducedMotion(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{}
	}
	app.SetLanguage(i18n.LangEN)
	app.OpenSettingsModal(SettingsTabGeneral)

	// Simulate Windows with "Animation effects" disabled (SPI_GETCLIENTAREAANIMATION == 0).
	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	// 1. Open Language dropdown -> click outside -> closes and releases focus/backdrop.
	clickAccessRole(t, tt, ui.RolePopUpButton, app.t("settings.language"))
	if !app.settingsLangOpen || !tt.HasText(app.t("settings.lang_zh")) {
		t.Fatalf("expected language dropdown to open: settingsLangOpen=%v", app.settingsLangOpen)
	}
	// Click outside on empty area; must dismiss without locking focus.
	tt.ClickAt(1200, 740)
	if app.settingsLangOpen {
		t.Fatalf("language dropdown remained open after outside click under reduced motion")
	}
	// Moving pointer and clicking another settings category must work (not reopen dropdown).
	tt.Move(40, 40)
	if app.settingsLangOpen {
		t.Fatalf("language dropdown reopened on pointer move after outside click")
	}
	if err := tt.Click(app.t("settings.cat_appearance")); err != nil {
		t.Fatalf("click Appearance category after dismissing dropdown: %v", err)
	}
	if app.settingsTab != SettingsTabAppearance {
		t.Fatalf("expected Appearance tab after clicking sidebar item, got %q (dropdown backdrop still blocking)", app.settingsTab)
	}

	// 2. Return to General -> open Language dropdown -> select Chinese -> closes and releases focus.
	if err := tt.Click(app.t("settings.cat_general")); err != nil {
		t.Fatalf("return to General tab: %v", err)
	}
	clickAccessRole(t, tt, ui.RolePopUpButton, app.t("settings.language"))
	if err := tt.Click(app.t("settings.lang_zh")); err != nil {
		t.Fatalf("select Chinese option: %v", err)
	}
	if app.Language() != i18n.LangZH {
		t.Fatalf("expected language=%q, got %q", i18n.LangZH, app.Language())
	}
	if app.settingsLangOpen {
		t.Fatalf("language dropdown remained open after choosing option under reduced motion")
	}
	tt.Move(50, 50)
	if app.settingsLangOpen {
		t.Fatalf("language dropdown reopened on pointer move after choosing option")
	}
	if err := tt.Click(app.t("settings.cat_about")); err != nil {
		t.Fatalf("click About category after choosing language: %v", err)
	}
	if app.settingsTab != SettingsTabAbout {
		t.Fatalf("expected About tab after clicking sidebar item, got %q", app.settingsTab)
	}
}

func TestAddHostS3ProviderDropdownDismissAndSelectReducedMotion(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.openAddHostModal()
	app.addHostKind = "s3"

	tt := ui.NewTesterWith(app.View, 1280, 860, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	curLabel, _, _ := app.s3PresetDisplayMeta(app.s3Preset)
	if err := tt.Click(curLabel); err != nil {
		t.Fatalf("click S3 provider trigger %q: %v", curLabel, err)
	}
	if !app.s3ProviderOpen {
		t.Fatalf("expected S3 provider dropdown to open")
	}

	// Click outside dropdown (on modal area) -> dismisses dropdown without closing modal or locking focus.
	tt.ClickAt(20, 20)
	if app.s3ProviderOpen {
		t.Fatalf("S3 provider dropdown remained open after outside click under reduced motion")
	}
	if !app.addHostOpen {
		t.Fatalf("outside click dismissing dropdown should not dismiss the parent modal")
	}
	tt.Move(30, 30)
	if app.s3ProviderOpen {
		t.Fatalf("S3 provider dropdown reopened on pointer move after outside click")
	}

	// Reopen and select Cloudflare R2 -> switches preset, closes dropdown, and allows interacting with modal.
	if err := tt.Click(curLabel); err != nil {
		t.Fatalf("reopen S3 provider trigger: %v", err)
	}
	if err := tt.Click("Cloudflare R2"); err != nil {
		t.Fatalf("select Cloudflare R2: %v", err)
	}
	if app.s3Preset != "r2" {
		t.Fatalf("expected s3Preset=r2, got %q", app.s3Preset)
	}
	if app.s3ProviderOpen {
		t.Fatalf("S3 provider dropdown remained open after selecting Cloudflare R2")
	}
	tt.Move(35, 35)
	if app.s3ProviderOpen {
		t.Fatalf("S3 provider dropdown reopened on pointer move after selection")
	}

	// Clicking Close button on the modal must work (not intercepted by stuck dropdown backdrop).
	clickAccessRole(t, tt, ui.RoleButton, app.t("settings.close"))
	if app.addHostOpen {
		t.Fatalf("expected modal close button to work after dropdown closed")
	}
}

func TestSettingsLanguageDropdownDismissAndSelectWithMotion(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{}
	}
	app.SetLanguage(i18n.LangEN)
	app.OpenSettingsModal(SettingsTabGeneral)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)

	// Open -> click outside -> settles closed and allows navigating to another category.
	clickAccessRole(t, tt, ui.RolePopUpButton, app.t("settings.language"))
	tt.Advance(500 * time.Millisecond)
	if !app.settingsLangOpen {
		t.Fatalf("expected language dropdown to open")
	}
	tt.ClickAt(1200, 740)
	tt.Advance(500 * time.Millisecond)
	if app.settingsLangOpen {
		t.Fatalf("expected language dropdown to close after outside click")
	}
	if err := tt.Click(app.t("settings.cat_appearance")); err != nil {
		t.Fatalf("click Appearance category after dismissing dropdown: %v", err)
	}
	if app.settingsTab != SettingsTabAppearance {
		t.Fatalf("expected Appearance tab, got %q", app.settingsTab)
	}
}

func TestSettingsMCPDropdownEscapeKeepsSettingsOpen(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{}
	}
	app.OpenSettingsModal(SettingsTabMCP)
	app.settingsMCPSubTab = mcpSettingsTabAudit
	app.settingsMCPAuditLoaded = true

	tt := ui.NewTesterWith(app.View, 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	tt.Frame()

	clickAccessRole(t, tt, ui.RolePopUpButton, app.t("settings.mcp_audit_filter_time"))
	if !app.settingsMCPAuditTimeOpen {
		t.Fatalf("expected MCP time filter dropdown to open")
	}
	if !app.hasSettingsDropdownOpen() {
		t.Fatalf("expected hasSettingsDropdownOpen() to report true while MCP filter dropdown is open")
	}
	tt.Key(0, ui.KeyEscape)
	if app.settingsMCPAuditTimeOpen {
		t.Fatalf("expected Escape to close MCP time filter dropdown")
	}
	if !app.settingsOpen {
		t.Fatalf("expected Escape on MCP filter dropdown not to close Settings page")
	}
}
