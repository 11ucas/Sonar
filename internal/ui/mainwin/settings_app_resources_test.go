package mainwin

import (
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestSettingsAppResourcesEnableConfirmAndDisableFlow(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	_ = seedAppResourceFixture(t, home, now)
	app.eng.Config.AppResourcesEnabled = nil
	app.refreshAppResourceDiscovery()
	if app.appResourceDisc.Found() || app.appResourcesSectionVisible() {
		t.Fatalf("disabled app resources must not probe or show in sidebar: %+v", app.appResourceDisc)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("微信") {
		t.Fatalf("WeChat sidebar entry should stay hidden while disabled; texts=%q", tt.Texts())
	}

	app.OpenSettingsModal(SettingsTabAppResources)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	for _, want := range []string{
		app.t("settings.cat_app_resources"),
		app.t("settings.app_resources_tab_enabled"),
		app.t("settings.app_resources_tab_disabled"),
		app.t("app_resources.wechat"),
		app.t("settings.app_resources_wechat_desc"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in App Resources settings; texts=%q", want, tt.Texts())
		}
	}
	if got := app.effectiveAppResourceSettingsTab(); got != appResourceSettingsTabDisabled {
		t.Fatalf("default tab = %q, want disabled", got)
	}
	if app.appResourceAppEnabled("wechat") {
		t.Fatal("WeChat should be off by default")
	}

	clickSwitch := func() {
		t.Helper()
		info, ok := tt.AccessByRole(ui.RoleSwitch, app.t("app_resources.wechat"))
		if !ok {
			t.Fatalf("expected WeChat switch; access=%+v", tt.AccessAll())
		}
		tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
		tt.Frame()
	}

	// Enabling requires confirmation.
	clickSwitch()
	if app.appResourceAppEnabled("wechat") {
		t.Fatal("switch click enabled WeChat before confirmation")
	}
	if !app.hasConfirmRequests() {
		t.Fatal("expected confirmation before enabling WeChat app resources")
	}
	req := app.currentConfirm()
	if !strings.Contains(req.message, "探测文件系统") || !strings.Contains(req.message, "位置") {
		t.Fatalf("confirmation should explain filesystem probing and sidebar entry, got %q", req.message)
	}
	if !tt.HasText(req.title) || !tt.HasText(req.message) {
		t.Fatalf("confirmation dialog not rendered: title=%q message=%q", req.title, req.message)
	}
	tt.Frame()
	app.resolveConfirm(req, false)
	tt.Frame()
	if app.appResourceAppEnabled("wechat") || app.appResourceDisc.Found() {
		t.Fatal("canceling confirmation must leave WeChat disabled")
	}

	// Confirming enables it, probes the filesystem, and reveals the sidebar entry.
	clickSwitch()
	req = app.currentConfirm()
	if req == nil {
		t.Fatal("expected second confirmation")
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if !app.appResourceAppEnabled("wechat") {
		t.Fatal("confirming did not enable WeChat app resources")
	}
	if !app.appResourceDisc.Found() || !app.appResourcesSectionVisible() {
		t.Fatalf("enabling did not probe WeChat data: %+v", app.appResourceDisc)
	}
	if got := app.effectiveAppResourceSettingsTab(); got != appResourceSettingsTabEnabled {
		t.Fatalf("tab after enabling = %q, want enabled", got)
	}
	if !tt.HasText(app.t("settings.app_resources_wechat_desc")) {
		t.Fatalf("enabled tab should still show the WeChat card; texts=%q", tt.Texts())
	}

	app.CloseSettingsModal()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("微信") {
		t.Fatalf("Onboarding should show WeChat after enabling; texts=%q", tt.Texts())
	}

	// Disabling is immediate, clears discovery, and hides the sidebar entry.
	app.OpenSettingsModal(SettingsTabAppResources)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if got := app.effectiveAppResourceSettingsTab(); got != appResourceSettingsTabEnabled {
		t.Fatalf("reopened tab = %q, want enabled", got)
	}
	clickSwitch()
	if app.appResourceAppEnabled("wechat") {
		t.Fatal("disabling did not take effect immediately")
	}
	if app.hasConfirmRequests() {
		t.Fatal("disabling should not require confirmation")
	}
	if app.appResourceDisc.Found() {
		t.Fatalf("disabling should clear discovery, got %+v", app.appResourceDisc)
	}
	if got := app.effectiveAppResourceSettingsTab(); got != appResourceSettingsTabDisabled {
		t.Fatalf("tab after disabling = %q, want disabled", got)
	}
	app.CloseSettingsModal()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if app.appResourcesSectionVisible() || tt.HasText("已开启") {
		t.Fatalf("Onboarding WeChat location entry should disappear after disabling; texts=%q", tt.Texts())
	}
	weChatLabels := 0
	for _, txt := range tt.Texts() {
		if strings.TrimSpace(txt) == "微信" {
			weChatLabels++
		}
	}
	if weChatLabels != 1 || !tt.HasText(app.t("onboarding.disabled")) {
		t.Fatalf("expected only the disabled App Resources card to mention WeChat; texts=%q", tt.Texts())
	}
}
