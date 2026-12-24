package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/rcloneconf"
	"github.com/egoist/mygo/ui"
)

func writeRcloneUITestConfig(t *testing.T) (string, string) {
	t.Helper()
	pass, err := rcloneconf.Obscure("ui-secret")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "rclone.conf")
	content := "[good-dav]\ntype = webdav\nurl = https://dav.example/files\nuser = alice\npass = " + pass +
		"\n\n[drive]\ntype = drive\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, pass
}

func TestSettingsRcloneImportPreviewApplyAndClose(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.OpenSettingsModal(SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	clickRoleButton(t, tt, app.t("settings.devices_import_rclone"))
	if !app.rcloneImportOpen || app.addHostOpen || !app.settingsOpen {
		t.Fatalf("expected rclone import modal above settings: rclone=%v addHost=%v settings=%v",
			app.rcloneImportOpen, app.addHostOpen, app.settingsOpen)
	}
	tt.Frame()
	for _, label := range []string{app.t("rclone.title"), app.t("rclone.desc"), app.t("rclone.path")} {
		if !tt.HasText(label) {
			t.Fatalf("expected modal text %q", label)
		}
	}

	path, obscuredPass := writeRcloneUITestConfig(t)
	app.rcloneImportPath = path
	clickRoleButton(t, tt, app.t("rclone.preview"))
	if app.rcloneImportPreview == nil || app.rcloneImportErr != "" {
		t.Fatalf("expected preview loaded: preview=%v err=%q", app.rcloneImportPreview, app.rcloneImportErr)
	}
	if app.rcloneImportPreview.Supported != 1 || app.rcloneImportPreview.Skipped != 1 {
		t.Fatalf("unexpected preview counts: %+v", app.rcloneImportPreview)
	}
	tt.Frame()
	for _, text := range []string{
		"good-dav",
		"https://dav.example/files",
		"drive",
		app.tf("rclone.summary", 1, 1),
		app.tf("rclone.reason_unsupported_type", "drive"),
		app.t("rclone.ready"),
		app.t("rclone.skipped_badge"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected preview text %q", text)
		}
	}
	if tt.HasText(obscuredPass) || tt.HasText("ui-secret") {
		t.Fatalf("preview rendered credential material")
	}

	applyCalls := 0
	app.rcloneApplyFn = func(ctx context.Context, gotPath string, selection []string) (engine.RcloneImportResult, error) {
		applyCalls++
		if gotPath != path || len(selection) != 0 {
			t.Fatalf("unexpected apply args path=%q selection=%v", gotPath, selection)
		}
		return engine.RcloneImportResult{
			Path:     gotPath,
			Imported: 1,
			Failed:   1,
			Skipped:  1,
			Items: []engine.RcloneImportItemResult{
				{Remote: "good-dav", Name: "good-dav", Backend: "webdav", Protocol: "webdav", Address: "https://dav.example/files", Status: "imported", HostID: "webdav-1"},
				{Remote: "bad-dav", Name: "bad-dav", Backend: "webdav", Protocol: "webdav", Address: "https://bad.example/files", Status: "failed", Error: "WebDAV authentication failed"},
				{Remote: "drive", Name: "drive", Backend: "drive", Status: "skipped", Reason: rcloneconf.ReasonUnsupportedType, Detail: "drive"},
			},
		}, nil
	}
	clickRoleButton(t, tt, app.t("rclone.import"))
	if applyCalls != 1 || !app.rcloneImportApplied || app.rcloneImportResult == nil || app.rcloneImportBusy {
		t.Fatalf("expected apply result state: calls=%d applied=%v busy=%v result=%v",
			applyCalls, app.rcloneImportApplied, app.rcloneImportBusy, app.rcloneImportResult)
	}
	if app.statusNote != app.tf("rclone.imported_note", 1) {
		t.Fatalf("unexpected imported note: %q", app.statusNote)
	}
	tt.Frame()
	for _, text := range []string{
		app.t("rclone.result_title"),
		app.tf("rclone.import_summary", 1, 1, 1),
		app.t("rclone.status_imported"),
		app.t("rclone.status_failed"),
		app.t("rclone.status_skipped"),
		"WebDAV authentication failed",
		app.tf("rclone.reason_unsupported_type", "drive"),
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected result text %q", text)
		}
	}

	clickRoleButton(t, tt, app.t("rclone.close"))
	if app.rcloneImportOpen || !app.settingsOpen {
		t.Fatalf("expected closing import modal to keep settings open")
	}
}

func TestRcloneImportChineseLocalizationPickerAndAddHostEntry(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	path, _ := writeRcloneUITestConfig(t)
	app.SetLanguage(i18n.LangZH)
	app.OpenSettingsModal(SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()

	clickRoleButton(t, tt, app.t("settings.devices_import_rclone"))
	if !tt.HasText("导入 rclone 配置") || !tt.HasText("rclone.conf 路径") || !tt.HasText("选择文件") {
		t.Fatalf("expected Chinese rclone modal copy")
	}
	app.rclonePickFileFn = func(defaultPath string) (string, error) {
		return path, nil
	}
	clickRoleButton(t, tt, app.t("rclone.browse"))
	if app.rcloneImportPath != path || app.rcloneImportPreview == nil {
		t.Fatalf("expected picker to set path and load preview: path=%q preview=%v err=%q",
			app.rcloneImportPath, app.rcloneImportPreview, app.rcloneImportErr)
	}
	tt.Frame()
	for _, text := range []string{
		"good-dav",
		"可导入 1 项 · 跳过 1 项",
		"将导入",
		"已跳过",
		"不支持的 backend 类型：drive",
		"确认导入",
	} {
		if !tt.HasText(text) {
			t.Fatalf("expected Chinese preview text %q", text)
		}
	}

	app.closeRcloneImportModal()
	tt.Frame()
	app.openAddHostModal()
	tt.Frame()
	clickRoleButton(t, tt, app.t("settings.devices_import_rclone"))
	if app.addHostOpen || !app.rcloneImportOpen {
		t.Fatalf("expected Add Device entry to switch to rclone import: addHost=%v rclone=%v",
			app.addHostOpen, app.rcloneImportOpen)
	}
	tt.Frame()
	if !tt.HasText(app.t("rclone.title")) {
		t.Fatalf("expected rclone import modal from Add Device")
	}
}
