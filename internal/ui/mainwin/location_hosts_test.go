package mainwin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func countText(tt *ui.Tester, text string) int {
	count := 0
	for _, got := range tt.Texts() {
		if got == text {
			count++
		}
	}
	return count
}

func frameUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for condition")
}

func TestDeviceSurfacesOnlyListSonarConnectHosts(t *testing.T) {
	app, eng, _ := newSettingsDevicesTestApp(t)
	nas := &stubRemoteProvider{id: "daemon-nas", name: "nas-device", kind: "daemon", homeDir: "/srv/nas", online: true}
	prod := &stubRemoteProvider{id: "ssh-prod", name: "prod-ssh", kind: "ssh", homeDir: "/home/ops", online: true}
	bucket := &stubRemoteProvider{id: "s3-photos", name: "photo-bucket", kind: "s3", homeDir: "photos", online: true}
	eng.Registry.Register(nas)
	eng.Registry.Register(prod)
	eng.Registry.Register(bucket)

	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()

	// Navigate to the daemon host so the local Locations list does not contribute SSH/S3 names.
	app.SelectDevice(nas.id, nas.homeDir)
	tt.Frame()
	if countText(tt, "nas-device") != 1 {
		t.Fatalf("expected daemon host trigger only before opening dropdown, got %d", countText(tt, "nas-device"))
	}
	// Top-left device selector lists only This Machine + Sonar Connect/legacy daemon hosts.
	if err := tt.Click("nas-device"); err != nil {
		t.Fatalf("open device selector: %v", err)
	}
	tt.Frame()
	if countText(tt, "nas-device") != 2 || tt.HasText("prod-ssh") || tt.HasText("photo-bucket") || !tt.HasText("Add Device...") {
		t.Fatalf("device selector should list only Connect devices, got %v", tt.Texts())
	}

	// Adding from the device selector opens the Sonar Connect form directly, without kind cards.
	if err := tt.Click("Add Device..."); err != nil {
		t.Fatalf("click Add Device: %v", err)
	}
	tt.Frame()
	if !app.addHostOpen || app.addHostOrigin != "device" || app.addHostKind != "daemon" {
		t.Fatalf("unexpected add device modal state: open=%v origin=%q kind=%q", app.addHostOpen, app.addHostOrigin, app.addHostKind)
	}
	if !tt.HasText(app.t("remote.title")) || !tt.HasText(app.t("remote.connect_url")) {
		t.Fatalf("expected direct Sonar Connect URL form in Add Device modal, got %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleRadio, app.t("remote.object_storage")); ok {
		t.Fatal("Add Device modal must not show Object Storage kind card")
	}
	if _, ok := tt.AccessByRole(ui.RoleRadio, app.t("remote.ssh")); ok {
		t.Fatal("Add Device modal must not show SSH / SFTP kind card")
	}
	app.closeHostModal()
	tt.Frame()

	// Settings -> Devices keeps This Machine read-only and drops SSH/S3 rows.
	app.OpenSettingsModal(SettingsTabDevices)
	tt.Frame()
	if !tt.HasText(app.t("device.this_machine")) || !tt.HasText("nas-device") {
		t.Fatalf("expected local row and Connect device in Settings, got %v", tt.Texts())
	}
	if tt.HasText("prod-ssh") || tt.HasText("photo-bucket") {
		t.Fatalf("Settings Devices must not list SSH/S3 hosts")
	}
	if got := countRoleButtons(tt, app.t("settings.devices_edit")); got != 1 {
		t.Fatalf("expected only the daemon row to be editable, got %d", got)
	}
	clickRoleButton(t, tt, app.t("device.add_device"))
	tt.Frame()
	if !app.addHostOpen || app.addHostOrigin != "device" || !tt.HasText(app.t("remote.connect_url")) {
		t.Fatalf("expected Add Device from Settings to open the Sonar Connect form")
	}
	app.closeHostModal()
}

func TestAddLocationModalCardsByPlatform(t *testing.T) {
	t.Run("macOS", func(t *testing.T) {
		app, _, _ := newLocationsTestApp(t, i18n.LangEN)
		app.openAddLocationModal()
		if app.addHostOrigin != "location" || app.addHostKind != "connect-server" {
			t.Fatalf("unexpected mac default location modal: origin=%q kind=%q", app.addHostOrigin, app.addHostKind)
		}
		tt := ui.NewTester(app.View, 1280, 860)
		tt.Frame()
		if !tt.HasText(app.t("locations.add_title")) {
			t.Fatalf("expected Add Location title")
		}
		for _, label := range []string{app.t("sidebar.connect_server"), app.t("remote.object_storage"), app.t("remote.ssh")} {
			if _, ok := tt.AccessByRole(ui.RoleRadio, label); !ok {
				t.Fatalf("expected macOS card %q", label)
			}
		}
		radio, ok := tt.AccessByRole(ui.RoleRadio, app.t("sidebar.connect_server"))
		if !ok || !radio.Checked {
			t.Fatalf("expected Connect to Server card checked by default")
		}
		clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.object_storage"))
		if app.addHostKind != "s3" {
			t.Fatalf("expected s3 after clicking Object Storage, got %q", app.addHostKind)
		}
		clickAccessRole(t, tt, ui.RoleRadio, app.t("remote.ssh"))
		if app.addHostKind != "ssh" {
			t.Fatalf("expected ssh after clicking SSH / SFTP, got %q", app.addHostKind)
		}
	})

	t.Run("Windows", func(t *testing.T) {
		app, _, _ := newLocationsTestApp(t, i18n.LangEN)
		app.SetChromePlatform("windows")
		app.platformLocDetectFn = func(string) []locations.Item {
			return []locations.Item{{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: "C:\\"}}
		}
		app.refreshPlatformLocationsSync()
		app.openAddLocationModal()
		if app.addHostKind != "map-drive" {
			t.Fatalf("expected map-drive default on Windows, got %q", app.addHostKind)
		}
		tt := ui.NewTester(app.View, 1280, 860)
		tt.Frame()
		labels := []string{
			app.t("sidebar.map_network_drive"),
			app.t("sidebar.open_unc"),
			app.t("remote.object_storage"),
			app.t("remote.ssh"),
		}
		bounds := make([]ui.Rect, 0, len(labels))
		for _, label := range labels {
			info, ok := tt.AccessByRole(ui.RoleRadio, label)
			if !ok {
				t.Fatalf("expected Windows card %q", label)
			}
			bounds = append(bounds, info.Bounds)
		}
		if bounds[0].Y != bounds[1].Y || bounds[2].Y != bounds[3].Y || bounds[2].Y <= bounds[0].Y {
			t.Fatalf("expected Windows 2x2 card layout, got bounds %+v", bounds)
		}
		if bounds[0].X >= bounds[1].X || bounds[2].X >= bounds[3].X || bounds[2].X != bounds[0].X {
			t.Fatalf("expected Windows 2x2 columns aligned, got bounds %+v", bounds)
		}
		radio, _ := tt.AccessByRole(ui.RoleRadio, app.t("sidebar.map_network_drive"))
		if !radio.Checked {
			t.Fatal("expected Map Network Drive card checked by default")
		}
		clickAccessRole(t, tt, ui.RoleRadio, app.t("sidebar.open_unc"))
		if app.addHostKind != "open-unc" {
			t.Fatalf("expected open-unc after clicking Open UNC, got %q", app.addHostKind)
		}
	})

	t.Run("Linux", func(t *testing.T) {
		app, _, _ := newLocationsTestApp(t, i18n.LangEN)
		app.SetChromePlatform("linux")
		app.platformLocDetectFn = func(string) []locations.Item {
			return []locations.Item{{Kind: locations.KindRoot, ID: "root", Path: "/"}}
		}
		app.refreshPlatformLocationsSync()
		tt := ui.NewTester(app.View, 1280, 860)
		tt.Frame()
		clickAccessRole(t, tt, ui.RoleButton, app.t("locations.add_menu"))
		if !app.addHostOpen || app.addHostKind != "s3" || app.addHostOrigin != "location" {
			t.Fatalf("expected Linux + to open Add Location with Object Storage default: open=%v kind=%q origin=%q", app.addHostOpen, app.addHostKind, app.addHostOrigin)
		}
		if _, ok := tt.AccessByRole(ui.RoleRadio, app.t("sidebar.connect_server")); ok {
			t.Fatal("Linux Add Location must not show Connect to Server")
		}
		for _, label := range []string{app.t("remote.object_storage"), app.t("remote.ssh")} {
			if _, ok := tt.AccessByRole(ui.RoleRadio, label); !ok {
				t.Fatalf("expected Linux card %q", label)
			}
		}
		// Escape closes Add Location and clears the origin state.
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if app.addHostOpen {
			t.Fatal("expected Escape to close Add Location modal")
		}
	})
}

func TestAddLocationNetworkSubmitFromSSHContextOpensLocalMount(t *testing.T) {
	t.Run("macOS connect server", func(t *testing.T) {
		app, _, _ := newLocationsTestApp(t, i18n.LangEN)
		app.dirLoadAsyncFn = func(func()) {}
		app.macVolumesDetectFn = func(context.Context) []macVolumeInfo { return nil }
		app.networkCredLoadFn = func(string) (string, bool, error) { return "", false, nil }
		app.networkCredSaveFn = func(string, string) error { return nil }
		ssh := &stubRemoteProvider{id: "ssh-box", name: "box", kind: "ssh", homeDir: "/home/ops", online: true}
		app.eng.Registry.Register(ssh)
		app.navigateTo(app.curTab(), ssh.id, ssh.homeDir, "")
		tt := ui.NewTester(app.View, 1280, 860)
		tt.Frame()

		mountDir := t.TempDir()
		app.macConnectFn = func(_ context.Context, target locations.ServerTarget, _, _ string) (locations.MacMountResult, error) {
			return locations.MacMountResult{Target: target, MountPoint: mountDir}, nil
		}
		app.openAddLocationModal()
		tt.Frame()
		if app.addHostKind != "connect-server" {
			t.Fatalf("expected connect-server kind, got %q", app.addHostKind)
		}
		app.connectServerAddr = "smb://nas.local/share"
		app.connectServerRemember = false
		clickRoleButton(t, tt, app.t("locations.connect_btn"))
		frameUntil(t, func() bool { return !app.addHostOpen })
		tt.Frame()
		if app.curTab().HostID != provider.LocalHostID || app.curTab().Dir != mountDir {
			t.Fatalf("expected current tab to open local mount %q, got %s:%s", mountDir, app.curTab().HostID, app.curTab().Dir)
		}
		if !strings.Contains(app.statusNote, "Connected to smb://nas.local/share") {
			t.Fatalf("expected connected status note, got %q", app.statusNote)
		}
	})

	t.Run("Windows map drive and UNC", func(t *testing.T) {
		app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
		app.SetChromePlatform("windows")
		app.dirLoadAsyncFn = func(func()) {}
		app.platformLocDetectFn = func(string) []locations.Item {
			return []locations.Item{{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: "C:\\"}}
		}
		app.refreshPlatformLocationsSync()
		app.networkCredLoadFn = func(string) (string, bool, error) { return "", false, nil }
		app.networkCredSaveFn = func(string, string) error { return nil }
		ssh := &stubRemoteProvider{id: "ssh-win", name: "win-box", kind: "ssh", homeDir: "/home/ops", online: true}
		app.eng.Registry.Register(ssh)
		app.navigateTo(app.curTab(), ssh.id, ssh.homeDir, "")

		tt := ui.NewTester(app.View, 1280, 860)
		tt.Frame()
		app.platformMapDriveFn = func(locations.WindowsMapRequest) error { return nil }
		app.openAddLocationModal()
		tt.Frame()
		if app.addHostKind != "map-drive" || app.mapDriveLetter != "Z:" {
			t.Fatalf("unexpected map-drive defaults: kind=%q letter=%q", app.addHostKind, app.mapDriveLetter)
		}
		app.mapDriveLetter = "1"
		app.mapDriveUNC = "//nas/share"
		app.submitAddHost()
		tt.Frame()
		if !app.addHostOpen || app.mapDriveErr == "" || !tt.HasText(app.mapDriveErr) {
			t.Fatalf("expected validation error to stay in unified modal, open=%v err=%q", app.addHostOpen, app.mapDriveErr)
		}
		app.mapDriveLetter = "Z"
		app.mapDriveUNC = "//nas/share"
		app.mapDriveUser = "alice"
		app.mapDrivePass = "pw"
		clickRoleButton(t, tt, app.t("locations.map_btn"))
		frameUntil(t, func() bool { return !app.addHostOpen })
		tt.Frame()
		if app.curTab().HostID != provider.LocalHostID || app.curTab().Dir != "Z:\\" {
			t.Fatalf("expected mapped drive tab, got %s:%s", app.curTab().HostID, app.curTab().Dir)
		}

		// Open UNC from the SSH context also switches the current tab to the local UNC path.
		app.navigateTo(app.curTab(), ssh.id, ssh.homeDir, "")
		tt.Frame()
		app.openAddLocationModal()
		tt.Frame()
		clickAccessRole(t, tt, ui.RoleRadio, app.t("sidebar.open_unc"))
		if app.addHostKind != "open-unc" {
			t.Fatalf("expected open-unc kind, got %q", app.addHostKind)
		}
		app.openUNCInput = "//nas/share/photos"
		clickRoleButton(t, tt, app.t("locations.open_btn"))
		tt.Frame()
		if app.addHostOpen {
			t.Fatal("expected unified modal to close after opening UNC")
		}
		if got := app.curTab().Dir; got != `\\nas\share\photos` || app.curTab().HostID != provider.LocalHostID {
			t.Fatalf("expected local UNC tab, got %s:%s (home=%s)", app.curTab().HostID, got, homeDir)
		}
	})
}

func TestLocationsListOrderPersistenceNavigationAndDeviceSurfaces(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.dirLoadAsyncFn = func(func()) {}
	extVol := t.TempDir()
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo {
		return []macVolumeInfo{{Name: "LocalDisk", Path: extVol, Kind: macVolumeExternal}, {Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal}}
	}
	app.refreshMacLocationsSync()
	app.SetDeviceSwitchMode(config.DeviceSwitchNewWindow)
	var opened []WindowTarget
	app.SetOpenWindowHandler(func(target WindowTarget) { opened = append(opened, target) })

	ssh := &stubRemoteProvider{id: "ssh-zeta", name: "Zeta SSH", kind: "ssh", homeDir: "/home/zeta", online: true}
	s3 := &stubRemoteProvider{id: "s3-alpha", name: "Alpha Bucket", kind: "s3", homeDir: "/bucket", online: true}
	daemon := &stubRemoteProvider{id: "daemon-remote", name: "Remote PC", kind: "daemon", homeDir: "/remote", online: true}
	app.eng.Registry.Register(ssh)
	app.eng.Registry.Register(s3)
	app.eng.Registry.Register(daemon)
	app.refreshLocationHosts()

	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	if !tt.HasText("Alpha Bucket") || !tt.HasText("Zeta SSH") || !tt.HasText("LocalDisk") || !tt.HasText("Trash") {
		t.Fatalf("expected system and SSH/S3 locations, got %v", tt.Texts())
	}
	alpha, ok1 := tt.Find("Alpha Bucket")
	zeta, ok2 := tt.Find("Zeta SSH")
	trash, ok3 := tt.Find("Trash")
	localDisk, ok4 := tt.Find("LocalDisk")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		t.Fatalf("expected location text bounds, ok=%v/%v/%v/%v", ok1, ok2, ok3, ok4)
	}
	if !(localDisk.Y < alpha.Y && alpha.Y < zeta.Y && zeta.Y < trash.Y) {
		t.Fatalf("expected system -> SSH/S3 (name sorted) -> Trash order, got local=%v alpha=%v zeta=%v trash=%v", localDisk.Y, alpha.Y, zeta.Y, trash.Y)
	}

	// Clicking an SSH location opens it in the current tab without following the New Window device policy.
	if err := tt.Click("Alpha Bucket"); err != nil {
		t.Fatalf("click S3 location: %v", err)
	}
	tt.Frame()
	if len(opened) != 0 || app.curTab().HostID != s3.id || app.curTab().Dir != s3.homeDir {
		t.Fatalf("expected in-place S3 navigation, opened=%v tab=%s:%s", opened, app.curTab().HostID, app.curTab().Dir)
	}
	// Locations remains visible while inside an SSH/S3 location.
	if !tt.HasText("LocalDisk") || !tt.HasText("Trash") || !tt.HasText("Zeta SSH") {
		t.Fatalf("expected persistent Locations section inside S3 tab, got %v", tt.Texts())
	}
	// Selector trigger shows the active location name and icon but keeps the dropdown device-only.
	if !tt.HasText("Alpha Bucket") {
		t.Fatal("expected selector trigger to show active S3 location")
	}
	// Local system locations navigate back to the local host.
	if err := tt.Click("LocalDisk"); err != nil {
		t.Fatalf("click local volume from S3 context: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != provider.LocalHostID || app.curTab().Dir != extVol {
		t.Fatalf("expected local volume navigation, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}

	// Clicking an active SSH row returns to its start directory.
	if err := tt.Click("Zeta SSH"); err != nil {
		t.Fatalf("click SSH location: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != ssh.id || app.curTab().Dir != ssh.homeDir {
		t.Fatalf("expected SSH location home, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	app.navigateTo(app.curTab(), ssh.id, "/home/zeta/sub", "")
	tt.Frame()
	var editInfo ui.AccessInfo
	foundEdit := false
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == app.t("location.edit") {
			if !foundEdit || info.Bounds.Y > editInfo.Bounds.Y {
				editInfo = info
				foundEdit = true
			}
		}
	}
	if !foundEdit {
		t.Fatal("expected SSH location hover edit action")
	}
	tt.ClickAt(editInfo.Bounds.X-80, editInfo.Bounds.Y+editInfo.Bounds.H/2)
	tt.Frame()
	if app.curTab().HostID != ssh.id || app.curTab().Dir != ssh.homeDir {
		t.Fatalf("expected clicking active SSH row to return home, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	if len(opened) != 0 {
		t.Fatalf("location navigation must not open new windows: %+v", opened)
	}

	// Sonar Connect daemon hides the local Locations section (including the + button).
	app.SetDeviceSwitchMode(config.DeviceSwitchCurrentWindow)
	app.SelectDevice(daemon.id, daemon.homeDir)
	tt.Frame()
	if tt.HasText("LocalDisk") || tt.HasText("Trash") || tt.HasText("Zeta SSH") {
		t.Fatalf("expected Locations hidden on daemon host, got %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("locations.add_menu")); ok {
		t.Fatal("expected Add Location button hidden on daemon host")
	}
}

func TestAddLocationHostOpensInCurrentTabDespiteNewWindowPolicy(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.dirLoadAsyncFn = func(func()) {}
	app.SetDeviceSwitchMode(config.DeviceSwitchNewWindow)
	var opened []WindowTarget
	app.SetOpenWindowHandler(func(target WindowTarget) { opened = append(opened, target) })
	ssh := &stubRemoteProvider{id: "ssh-new", name: "New SSH", kind: "ssh", homeDir: "/home/new", online: true}
	app.eng.Registry.Register(ssh)
	app.openAddLocationModal()
	app.completeHostAdd(ssh.id, ssh.homeDir)
	if len(opened) != 0 {
		t.Fatalf("adding a location must not open a new window, got %+v", opened)
	}
	if app.curTab().HostID != ssh.id || app.curTab().Dir != ssh.homeDir {
		t.Fatalf("expected new location opened in current tab, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	if !tt.HasText("New SSH") {
		t.Fatalf("expected new location in Locations list")
	}
}

func TestLocationHostStatusRowsEditAndRemove(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.dirLoadAsyncFn = func(func()) {}
	ssh := &stubRemoteProvider{id: "ssh-alpha", name: "Alpha SSH", kind: "ssh", homeDir: "/home/alpha", online: true}
	app.eng.Registry.Register(ssh)
	app.refreshLocationHosts()
	app.locationHosts = []engine.HostDevice{
		{ID: "s3-session", Name: "Session Bucket", Kind: "s3", Online: true, SessionOnly: true, Editable: true, HomeDir: "/bucket"},
		{ID: "s3-creds", Name: "Creds Bucket", Kind: "s3", Online: false, NeedsCredentials: true, Persisted: true, Editable: true, HomeDir: "/bucket"},
		{ID: "ssh-offline", Name: "Offline Box", Kind: "ssh", Online: false, Persisted: true, Editable: true, HomeDir: "/home/offline"},
		{ID: ssh.id, Name: ssh.name, Kind: ssh.kind, HomeDir: ssh.homeDir, Online: ssh.online, Editable: true},
	}
	app.locationHostsSet = true
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	for _, want := range []string{"This session", "Credentials needed", "Offline", "Session Bucket", "Creds Bucket", "Offline Box", "Alpha SSH"} {
		if !tt.HasText(want) {
			t.Fatalf("expected location host status %q, got %v", want, tt.Texts())
		}
	}
	if got := countRoleButtons(tt, app.t("location.edit")); got != 4 {
		t.Fatalf("expected edit hover action for every location host, got %d", got)
	}
	if got := countRoleButtons(tt, app.t("location.remove")); got != 4 {
		t.Fatalf("expected remove hover action for every location host, got %d", got)
	}

	// Restore the real cache and test edit/remove on a persisted SSH location.
	app.refreshLocationHosts()
	tt.Frame()
	if err := tt.Click("Alpha SSH"); err != nil {
		t.Fatalf("click Alpha SSH: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != ssh.id {
		t.Fatalf("expected SSH tab, got %s", app.curTab().HostID)
	}

	// Hover edit opens the location editor.
	clickAccessRole(t, tt, ui.RoleButton, app.t("location.edit"))
	if !app.addHostOpen || app.addHostMode != "edit" || app.addHostOrigin != "location" || app.addHostKind != "ssh" {
		t.Fatalf("unexpected edit location state: open=%v mode=%q origin=%q kind=%q", app.addHostOpen, app.addHostMode, app.addHostOrigin, app.addHostKind)
	}
	if !tt.HasText(app.t("remote.edit_location_title")) || !tt.HasText(app.t("remote.save_changes")) {
		t.Fatalf("expected Edit Location modal copy, got %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("dialog.cancel"))
	tt.Frame()

	// Hover remove uses location-specific destructive confirmation and returns tabs to local home.
	clickAccessRole(t, tt, ui.RoleButton, app.t("location.remove"))
	req := app.currentConfirm()
	if req == nil {
		t.Fatal("expected remove location confirmation")
	}
	if req.title != app.t("location.remove") || req.message != app.tf("location.remove_confirm", "Alpha SSH") ||
		req.action != app.t("location.remove_action") || !req.destructive {
		t.Fatalf("unexpected remove location confirmation: %+v", req)
	}
	app.resolveConfirm(req, false)
	tt.Frame()
	if _, ok := app.eng.Registry.Get(ssh.id); !ok {
		t.Fatal("cancelled removal must keep the location")
	}
	clickAccessRole(t, tt, ui.RoleButton, app.t("location.remove"))
	req = app.currentConfirm()
	if req == nil {
		t.Fatal("expected second remove confirmation")
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if _, ok := app.eng.Registry.Get(ssh.id); ok {
		t.Fatal("confirmed removal must remove the location host")
	}
	if app.curTab().HostID != provider.LocalHostID || app.curTab().Dir != app.homeDir {
		t.Fatalf("expected tab back at local home after removal, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	if !strings.Contains(app.statusNote, "Removed location Alpha SSH") {
		t.Fatalf("expected removed location status note, got %q", app.statusNote)
	}
}

func TestOfflinePersistedLocationStaysInLocationsContext(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.locationHosts = []engine.HostDevice{{
		ID:               "s3-missing",
		Name:             "Missing Bucket",
		Kind:             "s3",
		Online:           false,
		NeedsCredentials: true,
		Persisted:        true,
		Editable:         true,
	}}
	app.locationHostsSet = true
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	if err := tt.Click("Missing Bucket"); err != nil {
		t.Fatalf("click offline persisted location: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != provider.HostID("s3-missing") {
		t.Fatalf("expected tab to enter persisted location, got %q", app.curTab().HostID)
	}
	if !tt.HasText("Missing Bucket") || !tt.HasText("Trash") {
		t.Fatalf("expected Locations list and offline location name to stay visible, got %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("locations.add_menu")); !ok {
		t.Fatal("expected Add Location button to stay available for offline persisted location")
	}
	if info := app.currentHostInfo(); info.ID != "s3-missing" || info.Kind != "s3" || info.Name != "Missing Bucket" {
		t.Fatalf("expected current host info to use cached location, got %+v", info)
	}
}

func TestLocationHostRowContextMenu(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.dirLoadAsyncFn = func(func()) {}
	ssh := &stubRemoteProvider{id: "ssh-menu", name: "Menu SSH", kind: "ssh", homeDir: "/home/menu", online: true}
	app.eng.Registry.Register(ssh)
	app.refreshLocationHosts()
	tt := ui.NewTester(app.View, 1280, 860)
	tt.Frame()
	if err := tt.RightClick("Menu SSH"); err != nil {
		t.Fatalf("right click location host: %v", err)
	}
	tt.Frame()
	menu := entryMenuTopLabels(tt.Menu())
	requireMenuLabels(t, menu, []string{
		app.t("location.open"),
		app.t("location.edit_menu"),
		app.t("location.remove_menu"),
	}, []string{
		app.t("sidebar.refresh_locations"),
	})
	tt.CloseMenu()
	tt.Frame()
}
