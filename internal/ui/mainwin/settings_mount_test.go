package mainwin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/egoist/mygo/ui"
)

func mountReadyStatus(platform string) mountdep.Status {
	component := map[string]string{"windows": "WinFsp", "darwin": "FSKit", "linux": "FUSE3"}[platform]
	return mountdep.Status{
		Platform: platform, Supported: true, Ready: true, Component: component,
		Version: "1.0", Detail: component + " is installed.",
	}
}

func mountWindowsMissingStatus() mountdep.Status {
	return mountdep.Status{
		Platform: "windows", Supported: true, Ready: false, Component: "WinFsp",
		Detail: "WinFsp is not installed.", Action: "Install official WinFsp.",
		InstallURL: mountdep.WinFspDownloadURL,
	}
}

func TestSettingsMountPageShowsControlsAndDefaultOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = false
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return mountReadyStatus("windows") })
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	if app.settingsTab != SettingsTabMount {
		t.Fatalf("settingsTab = %q", app.settingsTab)
	}
	if eng.Config.Mount.Enabled {
		t.Fatal("mount must be disabled by default")
	}
	for _, want := range []string{
		app.t("settings.cat_mount"),
		app.t("settings.mount_title"),
		app.t("settings.mount_desc"),
		app.t("settings.mount_enable"),
		app.t("settings.mount_dependency_title"),
		app.t("settings.mount_ready"),
		app.t("settings.mount_scope_note"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing text %q; texts=%q", want, tt.Texts())
		}
	}
	if _, ok := findAccessRole(tt, ui.RoleSwitch, app.t("settings.mount_enable")); !ok {
		t.Fatal("missing mount enable switch")
	}
}

func TestSettingsMountEnableDisableAndPersistence(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = true
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return mountReadyStatus("linux") })
	unmountCalls := 0
	app.SetMountUnmountAllHandler(func(context.Context) error {
		unmountCalls++
		return nil
	})
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	if !eng.Config.Mount.Enabled {
		t.Fatal("mount switch did not enable config")
	}
	if !tt.HasText(app.t("settings.mount_saved")) {
		t.Fatalf("missing saved feedback; texts=%q", tt.Texts())
	}
	// Persisted asynchronously.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if loaded, err := config.Load(); err == nil && loaded.Mount.Enabled {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if loaded, err := config.Load(); err != nil || !loaded.Mount.Enabled {
		t.Fatalf("mount enabled did not persist: %+v err=%v", loaded, err)
	}
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	if eng.Config.Mount.Enabled {
		t.Fatal("mount switch did not disable config")
	}
	if unmountCalls != 1 {
		t.Fatalf("unmount calls = %d, want 1", unmountCalls)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if loaded, err := config.Load(); err == nil && !loaded.Mount.Enabled {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if loaded, err := config.Load(); err != nil || loaded.Mount.Enabled {
		t.Fatalf("mount disabled did not persist: %+v err=%v", loaded, err)
	}
}

func TestSettingsMountWindowsGuideAndRecheck(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = false
	status := mountWindowsMissingStatus()
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return status })
	installCalls := 0
	app.SetMountInstallHandler(func(context.Context) error {
		installCalls++
		return nil
	})
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if eng.Config.Mount.Enabled {
		t.Fatal("missing WinFsp must not enable mount")
	}
	if !app.mountGuideOpen {
		t.Fatal("expected WinFsp guide modal")
	}
	for _, want := range []string{
		app.t("settings.mount_guide_title"),
		app.t("settings.mount_guide_desc"),
		app.t("settings.mount_guide_license"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("guide missing text %q; texts=%q", want, tt.Texts())
		}
	}
	clickAccessByName(t, tt, ui.RoleButton, app.t("settings.mount_guide_install"))
	if installCalls != 1 {
		t.Fatalf("install calls = %d, want 1", installCalls)
	}
	if !tt.HasText(app.t("settings.mount_install_started")) {
		t.Fatalf("missing install started feedback; texts=%q", tt.Texts())
	}
	// Simulate the user installing WinFsp and re-checking.
	status = mountReadyStatus("windows")
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return status })
	clickAccessByName(t, tt, ui.RoleButton, app.t("settings.mount_guide_recheck"))
	tt.Frame()
	if !eng.Config.Mount.Enabled {
		t.Fatal("re-check should enable mount after WinFsp becomes ready")
	}
	if app.mountGuideOpen {
		t.Fatal("guide should close after successful re-check")
	}
	if !tt.HasText(app.t("settings.mount_saved")) {
		t.Fatalf("missing saved feedback; texts=%q", tt.Texts())
	}
}

func TestSettingsMountWindowsGuideCancel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = false
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return mountWindowsMissingStatus() })
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if !app.mountGuideOpen {
		t.Fatal("expected guide open")
	}
	clickAccessByName(t, tt, ui.RoleButton, app.t("settings.mount_guide_cancel"))
	tt.Frame()
	if app.mountGuideOpen {
		t.Fatal("cancel should close guide")
	}
	if eng.Config.Mount.Enabled {
		t.Fatal("cancel must keep mount disabled")
	}
}

func TestSettingsMountUnsupportedAndMissingDependency(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = false
	status := mountdep.Status{
		Platform: "darwin", Supported: false, Ready: false, Component: "FSKit",
		Detail: "Disk mounting requires macOS 26 or later.", Action: "Update macOS to 26 or later.",
	}
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return status })
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	if !tt.HasText(app.t("settings.mount_unsupported")) {
		t.Fatal("expected unsupported badge")
	}
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	tt.Frame()
	if eng.Config.Mount.Enabled || app.mountGuideOpen {
		t.Fatal("unsupported platform must stay disabled without guide")
	}
	if !tt.HasText("Update macOS to 26 or later.") {
		t.Fatalf("missing action feedback; texts=%q", tt.Texts())
	}
	// Linux missing fuse3, then re-check becomes ready.
	linuxMissing := mountdep.Status{
		Platform: "linux", Supported: true, Ready: false, Component: "FUSE3",
		Detail: "fuse3 / fusermount3 was not found.", Action: "Install fuse3.",
	}
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return linuxMissing })
	app.refreshMountSettings()
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	tt.Frame()
	if eng.Config.Mount.Enabled {
		t.Fatal("missing fuse3 must keep mount disabled")
	}
	if !tt.HasText("Install fuse3.") {
		t.Fatalf("missing linux action; texts=%q", tt.Texts())
	}
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return mountReadyStatus("linux") })
	app.refreshMountSettings()
	tt.Frame()
	if !tt.HasText(app.t("settings.mount_ready")) {
		t.Fatal("expected ready badge after re-check")
	}
}

func TestSettingsMountDisableFailureKeepsEnabled(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	app, eng, _ := newMCPSettingsTestApp(t)
	app.persistCfg = false
	eng.Config.Mount.Enabled = true
	app.SetMountDetectProvider(func(context.Context) mountdep.Status { return mountReadyStatus("linux") })
	app.SetMountUnmountAllHandler(func(context.Context) error { return errors.New("device busy") })
	app.OpenSettingsModal(SettingsTabMount)
	tt := ui.NewTester(app.View, 1280, 900)
	tt.Frame()
	clickMCPAccessRole(t, tt, ui.RoleSwitch, app.t("settings.mount_enable"))
	tt.Frame()
	if !eng.Config.Mount.Enabled {
		t.Fatal("failed unmount must keep mount enabled")
	}
	if !tt.HasText(app.tf("settings.mount_unmount_failed", "device busy")) {
		// Status text may be truncated by access; check feedback field.
		if !strings.Contains(app.mountSettingsFeedback, "device busy") {
			t.Fatalf("missing unmount failure feedback: %q", app.mountSettingsFeedback)
		}
	}
}

func clickAccessByName(t *testing.T, tt *ui.Tester, role ui.Role, name string) {
	t.Helper()
	info, ok := findAccessRole(tt, role, name)
	if !ok {
		t.Fatalf("missing role=%v name=%q; access=%+v", role, name, tt.AccessAll())
	}
	// Modal content animates in; wait for bounds if needed.
	if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
		info, ok = findAccessRole(tt, role, name)
		if !ok {
			t.Fatalf("missing role=%v name=%q after settle", role, name)
		}
	}
	clickAccessInfo(t, tt, info)
	tt.Frame()
}
