package mainwin

import (
	"errors"
	"testing"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestSettingsDefaultFolderHandlerFlow(t *testing.T) {
	root := t.TempDir()
	app, eng := newDefaultAppsTestApp(t, i18n.LangZH, root)
	defer app.Close()
	defer eng.Close()

	status := fileops.DefaultFolderStatus{
		Supported:      true,
		Settable:       true,
		IsDefault:      false,
		CurrentHandler: "Finder",
	}
	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus { return status }
	setCalls := 0
	app.setDefaultFolderFn = func() error {
		setCalls++
		status.IsDefault = true
		status.CurrentHandler = "Sonar"
		return nil
	}

	app.OpenSettingsModal(SettingsTabDefaultApps)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("默认文件夹打开方式") || !tt.HasText("当前默认：Finder") {
		t.Fatal("expected default folder handler card with current handler")
	}
	if err := tt.Click("设为默认文件夹打开方式"); err != nil {
		t.Fatalf("click set default folder failed: %v", err)
	}
	tt.Frame()
	if setCalls != 1 {
		t.Fatalf("setDefaultFolderFn calls = %d, want 1", setCalls)
	}
	if !tt.HasText("已设为默认") || !tt.HasText("Sonar 当前已是系统默认的文件夹打开应用。") {
		t.Fatal("expected card to reflect default state after setting")
	}
	if tt.HasText("设为默认文件夹打开方式") {
		t.Fatal("set button should be hidden once Sonar is default")
	}

	// Failed set keeps the button visible and surfaces the error message.
	status = fileops.DefaultFolderStatus{Supported: true, Settable: true, CurrentHandler: "Finder"}
	app.setDefaultFolderFn = func() error { return errors.New("permission denied") }
	app.refreshDefaultFolderStatus()
	tt.Frame()
	if err := tt.Click("设为默认文件夹打开方式"); err != nil {
		t.Fatalf("click set default folder retry failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("permission denied") {
		t.Fatal("expected set error to be shown")
	}
	if !tt.HasText("设为默认文件夹打开方式") {
		t.Fatal("set button should remain after failure")
	}
}

func TestSettingsDefaultFolderGuideForWindows(t *testing.T) {
	root := t.TempDir()
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, root)
	defer app.Close()
	defer eng.Close()

	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus {
		return fileops.DefaultFolderStatus{
			Supported:       true,
			Settable:        false,
			CanOpenSettings: true,
			Registered:      true,
			CurrentHandler:  "Explorer",
		}
	}
	openCalls := 0
	app.openDefaultFolderSettingsFn = func() error {
		openCalls++
		return nil
	}

	app.OpenSettingsModal(SettingsTabDefaultApps)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Open With Registered") || !tt.HasText("Open System Settings") {
		t.Fatal("expected Windows open-with registration status and settings guide")
	}
	if tt.HasText("Set as Default Folder App") {
		t.Fatal("direct set button must not render when Settable is false")
	}
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatalf("click open system settings failed: %v", err)
	}
	tt.Frame()
	if openCalls != 1 {
		t.Fatalf("openDefaultFolderSettingsFn calls = %d, want 1", openCalls)
	}
}

func TestSettingsDefaultFolderHiddenWhenUnsupported(t *testing.T) {
	root := t.TempDir()
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, root)
	defer app.Close()
	defer eng.Close()

	app.defaultFolderStatusFn = func() fileops.DefaultFolderStatus { return fileops.DefaultFolderStatus{} }
	app.OpenSettingsModal(SettingsTabDefaultApps)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("Default Folder App") {
		t.Fatal("default folder card should be hidden on unsupported platforms")
	}
}
