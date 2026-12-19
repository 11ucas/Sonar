package mainwin

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/egoist/mygo/ui"
)

func TestOpenSendToRemoteModalAppendsPathsWhenAlreadyOpen(t *testing.T) {
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, t.TempDir())
	defer app.Close()
	defer eng.Close()

	root := t.TempDir()
	first := filepath.Join(root, "first file.txt")
	second := filepath.Join(root, "第二 个文件.txt")
	app.OpenSendToRemoteModal("", []string{first})
	app.OpenSendToRemoteModal("", []string{second})
	if !app.remotePickerOpen || app.remotePicker == nil {
		t.Fatal("send picker did not open")
	}
	if len(app.remotePicker.SourcePaths) != 2 || app.remotePicker.SourcePaths[0] != first || app.remotePicker.SourcePaths[1] != second {
		t.Fatalf("send picker paths = %v, want [%q %q]", app.remotePicker.SourcePaths, first, second)
	}
	// Duplicate paths do not accumulate.
	app.OpenSendToRemoteModal("", []string{second})
	if len(app.remotePicker.SourcePaths) != 2 {
		t.Fatalf("duplicate path changed send picker paths: %v", app.remotePicker.SourcePaths)
	}
}

func TestOSMenuDescriptionKeyPlatforms(t *testing.T) {
	if got := osMenuDescriptionKey("windows", osmenu.Status{Supported: true, Managed: true}); got != "transfer.os_menu_windows_desc" {
		t.Fatalf("windows desc key = %q", got)
	}
	if got := osMenuDescriptionKey("linux", osmenu.Status{Supported: true, Managed: true}); got != "transfer.os_menu_linux_desc" {
		t.Fatalf("linux desc key = %q", got)
	}
	if got := osMenuDescriptionKey("darwin", osmenu.Status{Supported: true}); got != "transfer.os_menu_macos_desc" {
		t.Fatalf("darwin desc key = %q", got)
	}
}

func TestSettingsTransfersRendersOSMenuCard(t *testing.T) {
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, t.TempDir())
	defer app.Close()
	defer eng.Close()
	tt := ui.NewTester(app.View, 1100, 720)
	app.OpenSettingsModal(SettingsTabTransfers)
	tt.Frame()
	if !tt.HasText(app.t("transfer.os_menu_title")) {
		t.Fatalf("settings transfers missing OS integration card title")
	}
	descKey := osMenuDescriptionKey(runtime.GOOS, osmenu.CurrentStatus())
	if !tt.HasText(app.t(descKey)) {
		t.Fatalf("settings transfers missing OS integration description %q", descKey)
	}
}
