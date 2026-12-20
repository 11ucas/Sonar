package mainwin

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
	"github.com/zalando/go-keyring"
)

func newSettingsDevicesTestApp(t *testing.T) (*App, *engine.Engine, string) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	app := NewApp(eng, root)
	t.Cleanup(func() { app.Close() })
	return app, eng, root
}

func clickRoleButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("expected %q button", label)
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

func countRoleButtons(tt *ui.Tester, label string) int {
	count := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == label {
			count++
		}
	}
	return count
}

func TestSettingsDevicesNavigationStatesAndLocalReadOnly(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.OpenSettingsModal(SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if app.settingsTab != SettingsTabDevices ||
		!tt.HasText(app.t("settings.cat_devices")) ||
		!tt.HasText(app.t("settings.devices_manage_title")) ||
		!tt.HasText(app.t("settings.devices_no_remote")) {
		t.Fatalf("expected empty Devices settings page")
	}
	if got := countRoleButtons(tt, app.t("settings.devices_edit")); got != 0 {
		t.Fatalf("expected local device to have no edit button, got %d", got)
	}
	if got := countRoleButtons(tt, app.t("device.remove_host")); got != 0 {
		t.Fatalf("expected local device to have no remove button, got %d", got)
	}

	app.settingsDevices = []engine.HostDevice{
		{
			ID:     provider.LocalHostID,
			Name:   "This Machine",
			Kind:   "local",
			Online: true,
		},
		{
			ID:        "daemon-nas",
			Name:      "alpha-nas",
			Kind:      "daemon",
			Location:  "192.168.1.20:9842",
			Persisted: true,
			Editable:  true,
		},
		{
			ID:          "s3-session",
			Name:        "session-bucket",
			Kind:        "s3",
			Location:    "bucket/photos",
			Online:      true,
			SessionOnly: true,
			Editable:    true,
		},
	}
	app.settingsDevicesSet = true
	tt.Frame()

	if !tt.HasText("alpha-nas") || !tt.HasText("Offline") {
		t.Fatalf("expected offline daemon state in Devices settings")
	}
	if got := countRoleButtons(tt, app.t("settings.devices_edit")); got != 1 {
		t.Fatalf("expected edit action only on the daemon row, got %d", got)
	}
	if got := countRoleButtons(tt, app.t("device.remove_host")); got != 1 {
		t.Fatalf("expected remove action only on the daemon row, got %d", got)
	}

	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("设备") || !tt.HasText("已添加的设备") || !tt.HasText("离线") {
		t.Fatalf("expected complete Chinese Devices settings copy")
	}
}

func TestSettingsDeviceEditPrefillAndTypeLock(t *testing.T) {
	type testCase struct {
		name      string
		hostID    provider.HostID
		record    store.HostRecord
		assertApp func(*testing.T, *App)
	}

	daemonCfg := remote.DaemonConfig{
		HostID:      "daemon-nas",
		Name:        "nas",
		Endpoint:    "https://192.168.1.20:9842",
		Fingerprint: "pinned-fingerprint",
	}
	daemonJSON, _ := json.Marshal(daemonCfg)
	sshCfg := sshprov.Config{
		HostID:   "ssh-prod",
		Name:     "prod",
		Addr:     "10.0.0.5:22",
		User:     "ops",
		KeyPath:  "~/.ssh/id_ed25519",
		Password: "saved-secret",
		RootDir:  "/srv/app",
	}
	sshJSON, _ := json.Marshal(sshCfg)
	s3Cfg := s3prov.Config{
		ID:          "s3-photos",
		Name:        "photos",
		Bucket:      "photos-bucket",
		Prefix:      "photos/",
		Region:      "us-east-1",
		Endpoint:    "https://s3.example.test",
		ExternalURL: "https://cdn.example.com/photos",
		Manual:      true,
	}
	s3JSON, _ := json.Marshal(s3Cfg)

	cases := []testCase{
		{
			name:   "daemon",
			hostID: "daemon-nas",
			record: store.HostRecord{
				ID: "daemon-nas", Name: "nas", Kind: "daemon", Endpoint: daemonCfg.Endpoint,
				Fingerprint: daemonCfg.Fingerprint, ConfigJSON: string(daemonJSON),
			},
			assertApp: func(t *testing.T, app *App) {
				t.Helper()
				if app.addHostName != "nas" || app.addHostEndpoint != daemonCfg.Endpoint || app.addHostCode != "" {
					t.Fatalf("unexpected daemon edit prefill: name=%q endpoint=%q code=%q",
						app.addHostName, app.addHostEndpoint, app.addHostCode)
				}
			},
		},
		{
			name:   "ssh",
			hostID: "ssh-prod",
			record: store.HostRecord{
				ID: "ssh-prod", Name: "prod", Kind: "ssh", Endpoint: sshCfg.Addr, ConfigJSON: string(sshJSON),
			},
			assertApp: func(t *testing.T, app *App) {
				t.Helper()
				if app.addHostName != "prod" || app.addHostEndpoint != sshCfg.Addr ||
					app.addHostSSHUser != "ops" || app.addHostSSHKey != "~/.ssh/id_ed25519" ||
					app.addHostSSHRoot != "/srv/app" || app.addHostSSHPass != "" ||
					!app.addHostSSHHasPassword {
					t.Fatalf("unexpected SSH edit prefill: %+v", app)
				}
			},
		},
		{
			name:   "s3",
			hostID: "s3-photos",
			record: store.HostRecord{
				ID: "s3-photos", Name: "photos", Kind: "s3", Endpoint: s3Cfg.Endpoint, ConfigJSON: string(s3JSON),
			},
			assertApp: func(t *testing.T, app *App) {
				t.Helper()
				if app.addHostName != "photos" || app.s3Config.Bucket != "photos-bucket" ||
					app.s3Config.Prefix != "photos/" || app.s3Config.ExternalURL != "https://cdn.example.com/photos" ||
					!app.s3Config.Manual || app.addHostS3HasCredentials || app.s3Preset != "custom" {
					t.Fatalf("unexpected S3 edit prefill: name=%q cfg=%+v preset=%q",
						app.addHostName, app.s3Config, app.s3Preset)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, eng, _ := newSettingsDevicesTestApp(t)
			if err := eng.Store.UpsertHost(context.Background(), tc.record); err != nil {
				t.Fatal(err)
			}
			app.OpenSettingsModal(SettingsTabDevices)
			tt := ui.NewTester(app.View, 1280, 800)
			tt.Frame()
			if tc.name == "daemon" {
				clickRoleButton(t, tt, app.t("settings.devices_edit"))
			} else {
				for _, device := range app.settingsDevices {
					if device.ID == tc.hostID {
						t.Fatalf("expected %s host to be absent from Settings -> Devices", tc.name)
					}
				}
				if got := countRoleButtons(tt, app.t("settings.devices_edit")); got != 0 {
					t.Fatalf("expected no editable Settings device rows for %s host, got %d", tc.name, got)
				}
				app.CloseSettingsModal()
				tt.Frame()
				app.openEditHostModal(tc.hostID)
				tt.Frame()
			}

			if !app.addHostOpen || app.addHostMode != "edit" || app.addHostEditID != tc.hostID {
				t.Fatalf("expected edit modal for %s, got open=%v mode=%q id=%q",
					tc.hostID, app.addHostOpen, app.addHostMode, app.addHostEditID)
			}
			if app.addHostKind != tc.name {
				t.Fatalf("expected locked kind %q, got %q", tc.name, app.addHostKind)
			}
			tc.assertApp(t, app)
			titleKey := "remote.edit_title"
			if tc.name == "daemon" {
				titleKey = "remote.edit_title"
				if app.addHostOrigin != "device" {
					t.Fatalf("expected daemon edit origin=device, got %q", app.addHostOrigin)
				}
			} else {
				titleKey = "remote.edit_location_title"
				if app.addHostOrigin != "location" {
					t.Fatalf("expected %s edit origin=location, got %q", tc.name, app.addHostOrigin)
				}
			}
			if !tt.HasText(app.t(titleKey)) || !tt.HasText(app.t("remote.save_changes")) {
				t.Fatalf("expected shared edit modal copy %q, got %v", app.t(titleKey), tt.Texts())
			}
			if tc.name == "daemon" {
				if tt.HasText(app.t("remote.pairing_code")) || tt.HasText(app.t("remote.ssh")) {
					t.Fatalf("expected daemon edit to hide pairing code and kind selector")
				}
				if !tt.HasText(app.t("device.connect_badge")) {
					t.Fatalf("expected locked daemon kind badge")
				}
			}

			if err := tt.Click(app.t("dialog.cancel")); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if app.addHostOpen {
				t.Fatalf("expected cancel to close host editor")
			}
			if tc.name == "daemon" && (!app.settingsOpen || app.settingsTab != SettingsTabDevices) {
				t.Fatalf("expected cancel to keep Settings open for daemon edit")
			}
		})
	}
}

func TestSettingsAddKeepsCurrentDeviceAndTopLeftAddSwitches(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	host := &stubRemoteProvider{
		id:      "daemon-added",
		name:    "added-host",
		kind:    "daemon",
		homeDir: "/home/added",
		online:  true,
	}
	eng.Registry.Register(host)

	app.OpenSettingsModal(SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.openAddHostModalFromSettings()
	tt.Frame()
	if !app.addHostOpen || !app.addHostFromSettings {
		t.Fatalf("expected Add Device from Settings to remember its origin")
	}
	app.completeHostAdd(host.id, host.homeDir)
	tt.Frame()
	if app.addHostOpen || !app.settingsOpen || app.settingsTab != SettingsTabDevices {
		t.Fatalf("expected Settings to remain open after adding a device")
	}
	if app.curTab().HostID != provider.LocalHostID {
		t.Fatalf("expected Settings add to leave the current device unchanged, got %q", app.curTab().HostID)
	}

	app.CloseSettingsModal()
	tt.Frame()
	app.openAddHostModal()
	tt.Frame()
	app.completeHostAdd(host.id, host.homeDir)
	tt.Frame()
	if app.curTab().HostID != host.id {
		t.Fatalf("expected top-left add flow to switch to %q, got %q", host.id, app.curTab().HostID)
	}
}

func TestRemoveHostConfirmationInSettingsAndDeviceMenu(t *testing.T) {
	t.Run("settings", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		host := &stubRemoteProvider{
			id: "daemon-settings", name: "settings-host", kind: "daemon", homeDir: "/home/settings", online: true,
		}
		eng.Registry.Register(host)
		app.OpenSettingsModal(SettingsTabDevices)
		tt := ui.NewTester(app.View, 1280, 800)
		tt.Frame()

		confirmed := 0
		allowRemoval := false
		app.confirmHostRemovalFn = func(string) bool {
			confirmed++
			return allowRemoval
		}
		clickRoleButton(t, tt, app.t("device.remove_host"))
		if confirmed != 1 {
			t.Fatalf("expected one removal confirmation, got %d", confirmed)
		}
		if _, ok := eng.Registry.Get(host.id); !ok || !app.settingsOpen {
			t.Fatalf("expected cancellation to preserve the host and Settings")
		}

		allowRemoval = true
		clickRoleButton(t, tt, app.t("device.remove_host"))
		if confirmed != 2 {
			t.Fatalf("expected a second removal confirmation, got %d", confirmed)
		}
		if _, ok := eng.Registry.Get(host.id); ok {
			t.Fatalf("expected confirmed Settings removal")
		}
		if !app.settingsOpen || app.settingsTab != SettingsTabDevices || app.curTab().HostID != provider.LocalHostID {
			t.Fatalf("expected Settings removal to remain on Devices and return to local")
		}
	})

	t.Run("device menu", func(t *testing.T) {
		app, eng, _ := newSettingsDevicesTestApp(t)
		host := &stubRemoteProvider{
			id: "daemon-menu", name: "menu-host", kind: "daemon", homeDir: "/home/menu", online: true,
		}
		eng.Registry.Register(host)
		app.deviceMenuOpen = true
		tt := ui.NewTester(app.View, 1280, 800)
		tt.Frame()

		confirmed := 0
		allowRemoval := false
		app.confirmHostRemovalFn = func(string) bool {
			confirmed++
			return allowRemoval
		}
		clickRoleButton(t, tt, app.t("device.remove_host"))
		if confirmed != 1 {
			t.Fatalf("expected one removal confirmation, got %d", confirmed)
		}
		if _, ok := eng.Registry.Get(host.id); !ok {
			t.Fatalf("expected cancellation to preserve the host")
		}

		allowRemoval = true
		clickRoleButton(t, tt, app.t("device.remove_host"))
		if confirmed != 2 {
			t.Fatalf("expected a second removal confirmation, got %d", confirmed)
		}
		if _, ok := eng.Registry.Get(host.id); ok || app.deviceMenuOpen {
			t.Fatalf("expected confirmed device-menu removal")
		}
	})
}

func TestHostRemovalReturnsAllTabsAndWindowsToLocal(t *testing.T) {
	app, eng, root := newSettingsDevicesTestApp(t)
	host := &stubRemoteProvider{
		id: "ssh-shared", name: "shared-host", kind: "ssh", homeDir: "/home/shared", online: true,
	}
	eng.Registry.Register(host)

	other := NewAppForHost(eng, host.id, host.homeDir)
	t.Cleanup(func() { other.Close() })
	other.homeDir = root
	second := other.newWorkspaceTab(host.id, "/home/shared/projects")
	pane := other.activeDirPane()
	pane.Tabs = append(pane.Tabs, second)
	pane.ActiveIdx = 1
	for _, tab := range other.allTabs() {
		tab.BackStack = []string{"/home/shared/history"}
		tab.ForwardStack = []string{"/home/shared/forward"}
	}
	other.settingsOpen = true
	other.settingsTab = SettingsTabDevices
	other.settingsDevicesSet = true
	other.openEditHostModal(host.id)
	otherTT := ui.NewTester(other.View, 1280, 800)
	otherTT.Frame()

	if err := eng.RemoveHost(context.Background(), host.id); err != nil {
		t.Fatal(err)
	}
	otherTT.Frame()

	for i, tab := range other.allTabs() {
		if tab.HostID != provider.LocalHostID || tab.Dir != root {
			t.Fatalf("expected tab %d to return to local %q, got %s:%s", i, root, tab.HostID, tab.Dir)
		}
		if len(tab.BackStack) != 0 || len(tab.ForwardStack) != 0 {
			t.Fatalf("expected tab %d history to be reset after host removal", i)
		}
	}
	if !other.settingsOpen || other.settingsTab != SettingsTabDevices {
		t.Fatalf("expected Devices settings to stay open after host removal")
	}
	if other.addHostOpen || other.deviceMenuOpen {
		t.Fatalf("expected stale host modal and device menu to close")
	}
	if app.curTab().HostID != provider.LocalHostID {
		t.Fatalf("expected the other window to remain local, got %q", app.curTab().HostID)
	}
}

func TestR2CredentialsUseSessionTokenOnlyWhenEnabled(t *testing.T) {
	cfg := s3prov.Config{Manual: true}
	creds := s3prov.Credentials{AccessKey: "access", SecretKey: "secret", SessionToken: "session"}
	app := &App{s3Preset: "r2", s3Credentials: creds}

	app.s3R2Temporary = true
	if got, ok := app.prepareS3Credentials(cfg); !ok || got != creds {
		t.Fatal("expected all three temporary credential fields")
	}

	app.s3R2Temporary = false
	want := creds
	want.SessionToken = ""
	if got, ok := app.prepareS3Credentials(cfg); !ok || got != want {
		t.Fatal("expected only the access key and secret key")
	}

	app.addHostMode = "edit"
	app.addHostS3HasCredentials = true
	app.s3Credentials = s3prov.Credentials{}
	if got, ok := app.prepareS3Credentials(cfg); !ok || got != (s3prov.Credentials{}) {
		t.Fatal("expected an empty edit to reuse saved credentials")
	}

	for _, preset := range []string{"aws", "custom"} {
		app.s3Preset = preset
		app.s3Credentials = creds
		if got, ok := app.prepareS3Credentials(cfg); !ok || got != creds {
			t.Fatalf("expected %s credentials to retain their session token", preset)
		}
	}

	for _, preset := range []string{"aliyun-oss", "tencent-cos", "qiniu-kodo", "volcengine-tos"} {
		app.s3Preset = preset
		app.addHostMode = "add"
		app.s3Credentials = creds
		app.s3R2Temporary = false
		wantNoToken := creds
		wantNoToken.SessionToken = ""
		if got, ok := app.prepareS3Credentials(cfg); !ok || got != wantNoToken {
			t.Fatalf("expected %s to drop session token when temporary disabled, got ok=%v creds=%+v", preset, ok, got)
		}
		app.s3R2Temporary = true
		if got, ok := app.prepareS3Credentials(cfg); !ok || got != creds {
			t.Fatalf("expected %s to retain session token when temporary enabled, got ok=%v creds=%+v", preset, ok, got)
		}
	}
}

func TestSettingsDevicesShowObjectStorageVendorBadges(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	ossCfg := s3prov.Config{
		ID:       "s3-oss",
		Name:     "hangzhou-oss",
		Provider: s3prov.ProviderAliyunOSS,
		Bucket:   "my-oss-bucket",
		Region:   "cn-hangzhou",
		Endpoint: "https://oss.mycompany.example",
		Manual:   true,
	}
	ossJSON, _ := json.Marshal(ossCfg)
	if err := eng.Store.UpsertHost(context.Background(), store.HostRecord{
		ID: ossCfg.ID, Name: ossCfg.Name, Kind: "s3", Endpoint: ossCfg.Endpoint, ConfigJSON: string(ossJSON),
	}); err != nil {
		t.Fatal(err)
	}

	app.OpenSettingsModal(SettingsTabDevices)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, device := range app.settingsDevices {
		if device.Kind == "s3" || device.Kind == "ssh" {
			t.Fatalf("Settings Devices must not contain SSH/S3 host %q", device.Name)
		}
	}
	if got := countRoleButtons(tt, app.t("settings.devices_edit")); got != 0 {
		t.Fatalf("expected no editable Settings device rows for object storage, got %d", got)
	}

	// Object storage connections are managed from Locations; edit preserves vendor badge and advanced state.
	app.CloseSettingsModal()
	tt.Frame()
	app.openEditHostModal(provider.HostID(ossCfg.ID))
	tt.Frame()
	if !tt.HasText(app.t("remote.edit_location_title")) || !tt.HasText("OSS") || !tt.HasText(app.t("s3.custom_endpoint")) {
		t.Fatalf("expected Edit Location modal header badge OSS and expanded custom endpoint field, got %v", tt.Texts())
	}
	if app.s3Preset != s3prov.ProviderAliyunOSS || !app.s3R2Advanced {
		t.Fatalf("expected edit to restore aliyun-oss preset and expand advanced settings for custom endpoint, got preset=%q adv=%v",
			app.s3Preset, app.s3R2Advanced)
	}
}
