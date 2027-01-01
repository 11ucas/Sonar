package mainwin

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func waitForLocationsCondition(t *testing.T, cond func() bool) {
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

func TestCapacityFormattingTranslations(t *testing.T) {
	en, _, _ := newLocationsTestApp(t, i18n.LangEN)
	if got := en.capacitySummaryText(100*1024*1024*1024, 25*1024*1024*1024); got != "25.0 GB free of 100 GB" {
		t.Fatalf("EN capacity summary = %q", got)
	}
	if got := en.capacityTooltipText(100*1024*1024*1024, 25*1024*1024*1024); got != "Used 75.0 GB · Free 25.0 GB · Total 100 GB" {
		t.Fatalf("EN capacity tooltip = %q", got)
	}
	zh, _, _ := newLocationsTestApp(t, i18n.LangZH)
	if got := zh.capacitySummaryText(100*1024*1024*1024, 25*1024*1024*1024); got != "剩余 25.0 GB，共 100 GB" {
		t.Fatalf("ZH capacity summary = %q", got)
	}
	if got := zh.capacityTooltipText(100*1024*1024*1024, 25*1024*1024*1024); got != "已用 75.0 GB · 剩余 25.0 GB · 共 100 GB" {
		t.Fatalf("ZH capacity tooltip = %q", got)
	}
}

func TestNetworkErrorMessages(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	cases := map[locations.NetworkErrorKind]string{
		locations.NetworkErrEmptyAddress:        "Enter a server address.",
		locations.NetworkErrMissingHost:         "Enter a server host name or IP address.",
		locations.NetworkErrMissingShare:        "Enter a share or export path, for example smb://server/share.",
		locations.NetworkErrEmbeddedPassword:    "Do not put the password in the server address. Use the password field below.",
		locations.NetworkErrAuthFailed:          "Authentication failed. Check the username and password.",
		locations.NetworkErrUnreachable:         "The server could not be reached. Check the address and network connection.",
		locations.NetworkErrPermission:          "Permission denied.",
		locations.NetworkErrTimeout:             "The connection timed out.",
		locations.NetworkErrCredentialConflict:  "Another connection uses different credentials. Disconnect it first.",
		locations.NetworkErrDriveInUse:          "Drive is already in use.",
		locations.NetworkErrUnsupportedPlatform: "This action is not supported on this platform.",
	}
	for kind, want := range cases {
		got := app.networkErrorMessage(&locations.NetworkError{Kind: kind})
		if got != want {
			t.Errorf("kind %q message = %q, want %q", kind, got, want)
		}
	}
	if got := app.networkErrorMessage(&locations.NetworkError{Kind: locations.NetworkErrUnsupportedProtocol, Detail: "ftp"}); !strings.Contains(got, `Unsupported protocol "ftp"`) {
		t.Errorf("unsupported protocol message = %q", got)
	}
	if got := app.networkErrorMessage(errors.New("boom")); got != "Operation failed: boom" {
		t.Errorf("unknown message = %q", got)
	}
}

func TestSidebarMacNetworkVolumeCapacityAndEject(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	mountDir := t.TempDir()
	vols := []macVolumeInfo{
		{Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal, TotalBytes: 500 * 1024 * 1024 * 1024, FreeBytes: 200 * 1024 * 1024 * 1024},
		{Name: "nas", Path: mountDir, Kind: macVolumeNetwork, Ejectable: true, TotalBytes: 100 * 1024 * 1024 * 1024, FreeBytes: 25 * 1024 * 1024 * 1024},
	}
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo { return vols }
	app.refreshMacLocationsSync()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	for _, want := range []string{"nas", "25.0 GB free of 100 GB", "200 GB free of 500 GB"} {
		if !tt.HasText(want) {
			t.Fatalf("expected sidebar Locations to contain %q, got %v", want, tt.Texts())
		}
	}
	if err := tt.Click("nas"); err != nil {
		t.Fatalf("click network volume: %v", err)
	}
	tt.Frame()
	if got := cleanPathForHost(provider.LocalHostID, app.curTab().Dir); got != cleanPathForHost(provider.LocalHostID, mountDir) {
		t.Fatalf("expected tab to navigate to %q, got %q", mountDir, got)
	}

	ejected := make(chan string, 1)
	app.macVolumeEjectFn = func(_ context.Context, mountPath string) error {
		ejected <- mountPath
		vols = vols[:1]
		return nil
	}
	app.ejectMacVolume(vols[1])
	select {
	case got := <-ejected:
		if got != mountDir {
			t.Fatalf("ejected path = %q, want %q", got, mountDir)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for eject")
	}
	waitForLocationsCondition(t, func() bool { return strings.Contains(app.statusNote, "Ejected nas") })
	waitForLocationsCondition(t, func() bool { return app.curTab().Dir == app.homeDir })

	// Eject failure surfaces a clear alert modal.
	app.macVolumeEjectFn = func(context.Context, string) error { return errors.New("resource busy") }
	app.ejectMacVolume(macVolumeInfo{Name: "nas", Path: mountDir, Kind: macVolumeNetwork, Ejectable: true})
	waitForLocationsCondition(t, func() bool { return app.networkAlertOpen })
	if !strings.Contains(app.networkAlertMessage, "Failed to eject nas: resource busy") {
		t.Fatalf("unexpected eject failure alert: %q", app.networkAlertMessage)
	}
	app.networkAlertOpen = false
}

func TestSidebarWindowsNetworkDrivesCapacityOfflineAndActions(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("windows")
	driveC := t.TempDir()
	driveZ := t.TempDir()
	driveW := t.TempDir()
	driveE := t.TempDir()
	items := []locations.Item{
		{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: driveC, TotalBytes: 100 * 1024 * 1024 * 1024, FreeBytes: 40 * 1024 * 1024 * 1024},
		{Kind: locations.KindNetwork, ID: "win:Z:", Label: "share", VolumeTag: "Z:", Path: driveZ, Remote: `\\nas\share`, TotalBytes: 2 * 1024 * 1024 * 1024 * 1024, FreeBytes: 512 * 1024 * 1024 * 1024},
		{Kind: locations.KindNetwork, ID: "win:W:", VolumeTag: "W:", Path: driveW, Offline: true},
		{Kind: locations.KindRemovable, ID: "win:E:", Label: "USB", VolumeTag: "E:", Path: driveE, TotalBytes: 16 * 1024 * 1024 * 1024, FreeBytes: 8 * 1024 * 1024 * 1024},
		{Kind: locations.KindTrash, ID: "trash", ExternalApp: true},
	}
	app.platformLocDetectFn = func(string) []locations.Item { return items }
	app.refreshPlatformLocationsSync()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	for _, want := range []string{
		"System (C:)", "40.0 GB free of 100 GB",
		"share (Z:)", "512 GB free of 2.00 TB",
		"Network Drive (W:)", "Offline",
		"USB (E:)", "8.00 GB free of 16.0 GB",
		"Recycle Bin",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected Windows Locations to contain %q, got %v", want, tt.Texts())
		}
	}

	// Disconnect network drive: invokes OS hook, redirects tabs, refreshes, reports status.
	var disconnectDrive string
	app.platformDisconnectFn = func(drive string) error {
		disconnectDrive = drive
		return nil
	}
	app.curTab().Dir = `Z:\folder`
	app.refreshPlatformLocationsSync()
	app.disconnectPlatformDrive(items[1])
	waitForLocationsCondition(t, func() bool {
		return disconnectDrive == "Z:" && strings.Contains(app.statusNote, "Disconnected share (Z:)")
	})
	waitForLocationsCondition(t, func() bool { return app.curTab().Dir == homeDir })

	// Eject removable disk success.
	var ejectedPath string
	app.platformEjectFn = func(path string) error {
		ejectedPath = path
		return nil
	}
	app.ejectPlatformVolume(items[3])
	waitForLocationsCondition(t, func() bool { return ejectedPath == driveE && strings.Contains(app.statusNote, "Ejected USB (E:)") })

	// Eject failure opens a clear alert modal instead of silently failing.
	app.platformEjectFn = func(string) error {
		return &locations.NetworkError{Kind: locations.NetworkErrPermission}
	}
	app.ejectPlatformVolume(items[3])
	waitForLocationsCondition(t, func() bool { return app.networkAlertOpen })
	tt.Frame()
	if !tt.HasText("Network Location") || !tt.HasText("Failed to eject USB (E:): Permission denied.") {
		t.Fatalf("expected eject failure alert, got %v", tt.Texts())
	}
	app.networkAlertOpen = false
}

func TestOpenUNCPathModal(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("windows")
	app.dirLoadAsyncFn = func(func()) {}
	app.openUNCPathModal()
	if !app.openUNCModalOpen() {
		t.Fatal("expected Open UNC modal to open")
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"Open UNC Path", "Folder", "Open"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Open UNC modal text %q, got %v", want, tt.Texts())
		}
	}
	app.openUNCInput = "not-a-unc"
	app.submitOpenUNC()
	tt.Frame()
	if !app.openUNCModalOpen() || !strings.Contains(app.openUNCErr, "UNC") {
		t.Fatalf("expected validation error, open=%v err=%q", app.openUNCModalOpen(), app.openUNCErr)
	}
	if !tt.HasText(app.openUNCErr) {
		t.Fatalf("expected validation error rendered, got %v", tt.Texts())
	}
	app.openUNCInput = `//nas/share/photos`
	app.submitOpenUNC()
	if app.openUNCModalOpen() {
		t.Fatal("expected modal to close after valid UNC")
	}
	if got := app.curTab().Dir; got != `\\nas\share\photos` {
		t.Fatalf("expected tab Dir to open UNC, got %q", got)
	}

	// UNC typed in the address bar also navigates without blocking on Stat.
	tab := app.curTab()
	tab.PathEditing = true
	tab.PathInput = `\\nas\share\docs`
	app.submitPathInput(tab)
	if tab.PathEditing || tab.PathErr != "" {
		t.Fatalf("expected address bar UNC to submit, editing=%v err=%q", tab.PathEditing, tab.PathErr)
	}
	if got := tab.Dir; got != `\\nas\share\docs` {
		t.Fatalf("expected UNC address bar navigation, got %q", got)
	}
}

func TestConnectServerModalValidationSuccessAndCredentials(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	mountDir := t.TempDir()
	refreshCh := make(chan struct{}, 2)
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo {
		select {
		case refreshCh <- struct{}{}:
		default:
		}
		return nil
	}
	app.openConnectServerModal()
	if !app.connectServerModalOpen() || !app.connectServerRemember {
		t.Fatalf("expected Connect modal with remember default, open=%v remember=%v", app.connectServerModalOpen(), app.connectServerRemember)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"Connect to Server", "Server Address", "Remember password in Keychain", "Connect"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Connect modal text %q, got %v", want, tt.Texts())
		}
	}

	var connected []string
	app.macConnectFn = func(context.Context, locations.ServerTarget, string, string) (locations.MacMountResult, error) {
		t.Fatal("connect should not be called for invalid address")
		return locations.MacMountResult{}, nil
	}
	app.connectServerAddr = "ftp://nas/share"
	app.submitConnectServer()
	if !app.connectServerModalOpen() || !strings.Contains(app.connectServerErr, `Unsupported protocol "ftp"`) {
		t.Fatalf("expected protocol validation error, open=%v err=%q", app.connectServerModalOpen(), app.connectServerErr)
	}
	tt.Frame()
	if !tt.HasText(app.connectServerErr) {
		t.Fatalf("expected error rendered in modal, got %v", tt.Texts())
	}

	saved := map[string]string{}
	loads := map[string]string{}
	var credMu sync.Mutex
	app.networkCredSaveFn = func(account, secret string) error {
		credMu.Lock()
		saved[account] = secret
		credMu.Unlock()
		return nil
	}
	app.networkCredLoadFn = func(account string) (string, bool, error) {
		credMu.Lock()
		defer credMu.Unlock()
		v, ok := loads[account]
		return v, ok, nil
	}
	app.macConnectFn = func(_ context.Context, target locations.ServerTarget, username, password string) (locations.MacMountResult, error) {
		connected = []string{target.DisplayURL(), username, password}
		return locations.MacMountResult{Target: target, MountPoint: mountDir, DisplayName: target.DisplayName()}, nil
	}
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerUser = "alice"
	app.connectServerPass = "s3cret"
	app.submitConnectServer()
	waitForLocationsCondition(t, func() bool { return !app.connectServerBusy && !app.connectServerModalOpen() })
	waitForLocationsCondition(t, func() bool { return strings.Contains(app.statusNote, "Connected to smb://nas.local/share") })
	if len(connected) != 3 || connected[0] != "smb://nas.local/share" || connected[1] != "alice" || connected[2] != "s3cret" {
		t.Fatalf("unexpected connect call: %+v", connected)
	}
	account := "network|smb://nas.local/share|alice"
	credMu.Lock()
	if saved[account] != "s3cret" || strings.Contains(account, "s3cret") {
		t.Fatalf("unexpected saved credentials: %v", saved)
	}
	credMu.Unlock()
	if app.curTab().Dir != mountDir {
		t.Fatalf("expected tab to navigate to mounted volume %q, got %q", mountDir, app.curTab().Dir)
	}
	select {
	case <-refreshCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected macOS locations refresh after connect")
	}

	// Reconnect with blank password loads the stored credential.
	loads[account] = "stored-pass"
	connected = nil
	app.openConnectServerModal()
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerUser = "alice"
	app.submitConnectServer()
	waitForLocationsCondition(t, func() bool { return len(connected) == 3 })
	if connected[2] != "stored-pass" {
		t.Fatalf("expected stored credential to be used, got %q", connected[2])
	}
	waitForLocationsCondition(t, func() bool { return !app.connectServerModalOpen() })
}

func TestConnectServerFailureCancelAndKeychainWarning(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo { return nil }
	app.networkCredLoadFn = func(string) (string, bool, error) { return "", false, nil }
	app.networkCredSaveFn = func(string, string) error { return nil }

	// Authentication failure keeps the modal open with a localized error.
	app.macConnectFn = func(context.Context, locations.ServerTarget, string, string) (locations.MacMountResult, error) {
		return locations.MacMountResult{}, &locations.NetworkError{Kind: locations.NetworkErrAuthFailed}
	}
	app.openConnectServerModal()
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerUser = "alice"
	app.connectServerPass = "wrong"
	app.submitConnectServer()
	waitForLocationsCondition(t, func() bool { return !app.connectServerBusy })
	if !app.connectServerModalOpen() || app.connectServerErr != "Authentication failed. Check the username and password." {
		t.Fatalf("expected auth failure in modal, open=%v err=%q", app.connectServerModalOpen(), app.connectServerErr)
	}

	// Cancel while busy cancels the context and ignores the stale completion.
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	app.macConnectFn = func(ctx context.Context, _ locations.ServerTarget, _, _ string) (locations.MacMountResult, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		<-release
		return locations.MacMountResult{}, ctx.Err()
	}
	app.openConnectServerModal()
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerPass = "pw"
	app.submitConnectServer()
	<-started
	app.closeConnectServerModal()
	<-canceled
	close(release)
	if app.connectServerModalOpen() || app.connectServerBusy || app.connectServerPass != "" {
		t.Fatalf("expected modal fully reset after cancel: open=%v busy=%v pass=%q", app.connectServerModalOpen(), app.connectServerBusy, app.connectServerPass)
	}

	// Keychain save failure still connects but surfaces an alert.
	mountDir := t.TempDir()
	app.networkCredSaveFn = func(string, string) error { return errors.New("keychain locked") }
	app.macConnectFn = func(_ context.Context, target locations.ServerTarget, _, _ string) (locations.MacMountResult, error) {
		return locations.MacMountResult{Target: target, MountPoint: mountDir}, nil
	}
	app.openConnectServerModal()
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerPass = "pw"
	app.submitConnectServer()
	waitForLocationsCondition(t, func() bool { return app.networkAlertOpen })
	if !strings.Contains(app.networkAlertMessage, "could not be saved to the keychain") {
		t.Fatalf("unexpected keychain warning: %q", app.networkAlertMessage)
	}
	if app.connectServerModalOpen() {
		t.Fatal("expected connect modal closed after success")
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Network Location") || !tt.HasText(app.networkAlertMessage) {
		t.Fatalf("expected keychain alert modal rendered, got %v", tt.Texts())
	}
	app.networkAlertOpen = false

	// Remember unchecked does not persist the password.
	saveCalls := 0
	app.networkCredSaveFn = func(string, string) error {
		saveCalls++
		return nil
	}
	app.openConnectServerModal()
	app.connectServerAddr = "smb://nas.local/share"
	app.connectServerPass = "pw"
	app.connectServerRemember = false
	app.submitConnectServer()
	waitForLocationsCondition(t, func() bool { return !app.connectServerModalOpen() && !app.connectServerBusy })
	time.Sleep(20 * time.Millisecond)
	if saveCalls != 0 {
		t.Fatalf("expected no credential save when remember unchecked, got %d", saveCalls)
	}
}

func TestMapDriveModalFlow(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("windows")
	app.dirLoadAsyncFn = func(func()) {}
	driveC := t.TempDir()
	detectCalls := make(chan struct{}, 4)
	app.platformLocDetectFn = func(string) []locations.Item {
		select {
		case detectCalls <- struct{}{}:
		default:
		}
		return []locations.Item{{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: driveC}}
	}
	app.refreshPlatformLocationsSync()
	select {
	case <-detectCalls:
	default:
	}

	app.openMapDriveModal()
	if !app.mapDriveModalOpen() || app.mapDriveLetter != "Z:" || !app.mapDrivePersistent || !app.mapDriveRemember {
		t.Fatalf("unexpected map modal defaults: open=%v letter=%q persistent=%v remember=%v", app.mapDriveModalOpen(), app.mapDriveLetter, app.mapDrivePersistent, app.mapDriveRemember)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"Map Network Drive", "Drive", "Folder", "Reconnect at sign-in", "Map"} {
		if !tt.HasText(want) {
			t.Fatalf("expected map modal text %q, got %v", want, tt.Texts())
		}
	}

	app.mapDriveLetter = "1"
	app.mapDriveUNC = `\\nas\share`
	app.submitMapDrive()
	if !app.mapDriveModalOpen() || !strings.Contains(app.mapDriveErr, "drive letter") {
		t.Fatalf("expected drive validation error, open=%v err=%q", app.mapDriveModalOpen(), app.mapDriveErr)
	}
	app.mapDriveLetter = "C"
	app.mapDriveUNC = `\\nas\share`
	app.submitMapDrive()
	if app.mapDriveErr != "Drive is already in use." {
		t.Fatalf("expected drive-in-use error, got %q", app.mapDriveErr)
	}
	app.mapDriveLetter = "Z"
	app.mapDriveUNC = "bad"
	app.submitMapDrive()
	if !strings.Contains(app.mapDriveErr, "UNC path") {
		t.Fatalf("expected UNC validation error, got %q", app.mapDriveErr)
	}

	var gotReq locations.WindowsMapRequest
	saved := map[string]string{}
	app.networkCredSaveFn = func(account, secret string) error {
		saved[account] = secret
		return nil
	}
	app.networkCredLoadFn = func(string) (string, bool, error) { return "", false, nil }
	app.platformMapDriveFn = func(req locations.WindowsMapRequest) error {
		gotReq = req
		return nil
	}
	app.mapDriveLetter = "z"
	app.mapDriveUNC = "//nas/share/"
	app.mapDriveUser = "alice"
	app.mapDrivePass = "pw"
	app.mapDrivePersistent = true
	app.submitMapDrive()
	waitForLocationsCondition(t, func() bool { return strings.Contains(app.statusNote, "Mapped Z: to \\\\nas\\share") })
	if gotReq.Drive != "Z:" || gotReq.UNC != `\\nas\share` || gotReq.Username != "alice" || gotReq.Password != "pw" || !gotReq.Persistent {
		t.Fatalf("unexpected map request: %+v", gotReq)
	}
	if saved[`windows|\\nas\share|alice`] != "pw" {
		t.Fatalf("expected credential saved, got %v", saved)
	}
	if got := app.curTab().Dir; got != `Z:\` {
		t.Fatalf("expected tab to navigate to mapped drive, got %q", got)
	}
	select {
	case <-detectCalls:
	case <-time.After(2 * time.Second):
		t.Fatal("expected network locations refresh after mapping")
	}
	waitForLocationsCondition(t, func() bool { return !app.mapDriveModalOpen() && !app.mapDriveBusy })

	// Map failure keeps modal open with a clear error.
	app.platformMapDriveFn = func(locations.WindowsMapRequest) error {
		return &locations.NetworkError{Kind: locations.NetworkErrCredentialConflict}
	}
	app.openMapDriveModal()
	app.mapDriveLetter = "Z:"
	app.mapDriveUNC = `\\nas\share`
	app.submitMapDrive()
	waitForLocationsCondition(t, func() bool { return !app.mapDriveBusy })
	if !app.mapDriveModalOpen() || app.mapDriveErr != "Another connection uses different credentials. Disconnect it first." {
		t.Fatalf("expected map failure error in modal, open=%v err=%q", app.mapDriveModalOpen(), app.mapDriveErr)
	}

	// Cancel while busy ignores the stale result.
	started := make(chan struct{})
	release := make(chan struct{})
	app.platformMapDriveFn = func(locations.WindowsMapRequest) error {
		close(started)
		<-release
		return nil
	}
	app.openMapDriveModal()
	app.mapDriveUNC = `\\nas\share`
	app.submitMapDrive()
	<-started
	app.closeMapDriveModal()
	app.statusNote = "sentinel"
	close(release)
	time.Sleep(30 * time.Millisecond)
	if app.statusNote != "sentinel" || app.mapDriveModalOpen() || app.mapDriveBusy {
		t.Fatalf("stale map completion should be ignored: note=%q open=%v busy=%v", app.statusNote, app.mapDriveModalOpen(), app.mapDriveBusy)
	}
}

func TestUnifiedAddLocationOrDeviceModal(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if !tt.HasText("Locations & Devices") || tt.HasText("Add Location or Device…") {
		t.Fatalf("expected renamed Locations & Devices section without bottom add row; texts=%v", tt.Texts())
	}

	// The section header Add Device action opens the unified modal with Network Location
	// selected and Connect Server chosen inside the network connection type selector.
	if err := tt.Click(app.t("onboarding.add_device")); err != nil {
		t.Fatalf("click Add Device: %v", err)
	}
	tt.Frame()
	for _, want := range []string{
		"Add Location or Device", "Sonar Connect", "Object Storage", "Network Location",
		"SSH / SFTP", "SMB", "WebDAV", "Connect Server", "Connect to Server",
		"Server Address", "Remember password in Keychain",
	} {
		if !tt.HasText(want) {
			t.Fatalf("unified modal missing %q; texts=%v", want, tt.Texts())
		}
	}
	var kindLabels []string
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleRadio {
			kindLabels = append(kindLabels, info.Name)
		}
	}
	wantRadios := []string{
		"Sonar Connect", "Object Storage", "Network Location",
		"SSH / SFTP", "SMB", "WebDAV", "Connect Server",
	}
	if len(kindLabels) != len(wantRadios) {
		t.Fatalf("unexpected radio cards: got %v want %v", kindLabels, wantRadios)
	}
	for i := range wantRadios {
		if kindLabels[i] != wantRadios[i] {
			t.Fatalf("radio card %d = %q, want %q (all=%v)", i, kindLabels[i], wantRadios[i], kindLabels)
		}
	}
	if !app.addHostOpen || app.addHostKind != "netloc" || !app.connectServerModalOpen() {
		t.Fatalf("expected unified modal on netloc (darwin), open=%v kind=%q macOpen=%v", app.addHostOpen, app.addHostKind, app.connectServerModalOpen())
	}

	// Selecting a top-level type card swaps the form inside the same unified list.
	if err := tt.Click("Sonar Connect"); err != nil {
		t.Fatalf("choose Sonar Connect card: %v", err)
	}
	tt.Frame()
	if !app.addHostOpen || app.addHostKind != "daemon" || app.connectServerModalOpen() {
		t.Fatalf("expected unified modal to switch to daemon, open=%v kind=%q macOpen=%v", app.addHostOpen, app.addHostKind, app.connectServerModalOpen())
	}
	if !tt.HasText("Sonar Connect URL") || !tt.HasText("Network Location") {
		t.Fatalf("expected daemon form while keeping Network Location choice; texts=%v", tt.Texts())
	}

	// Network Location groups SSH/SFTP, SMB, WebDAV, and Connect Server behind an
	// in-form connection type selector.
	if err := tt.Click("Network Location"); err != nil {
		t.Fatalf("choose Network Location card: %v", err)
	}
	tt.Frame()
	if !isNetworkAddKind(app.addHostKind) {
		t.Fatalf("expected network kind after choosing Network Location, got %q", app.addHostKind)
	}
	if err := tt.Click("SMB"); err != nil {
		t.Fatalf("choose SMB connection type: %v", err)
	}
	tt.Frame()
	if app.addHostKind != "smb" || !tt.HasText(app.t("remote.smb_address")) {
		t.Fatalf("expected SMB form after connection type switch, kind=%q texts=%v", app.addHostKind, tt.Texts())
	}
	if err := tt.Click("SSH / SFTP"); err != nil {
		t.Fatalf("choose SSH connection type: %v", err)
	}
	tt.Frame()
	if app.addHostKind != "ssh" {
		t.Fatalf("expected SSH kind after connection type switch, got %q", app.addHostKind)
	}
	if err := tt.Click("Connect Server"); err != nil {
		t.Fatalf("choose Connect Server connection type: %v", err)
	}
	tt.Frame()
	if app.addHostKind != "netloc" || !tt.HasText("Connect to Server") || !tt.HasText("Server Address") {
		t.Fatalf("expected Connect Server form after connection type switch, kind=%q texts=%v", app.addHostKind, tt.Texts())
	}
	app.closeHostModal()
	tt.Frame()

	// Windows keeps Map Network Drive and Open UNC Path under the same Network
	// Location type via an in-form mode switch.
	app.SetChromePlatform("windows")
	tt.Frame()
	if err := tt.Click(app.t("onboarding.add_device")); err != nil {
		t.Fatalf("click Add Device on Windows: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"Map Drive", "Map Network Drive", "Drive", "Network Location", "SSH / SFTP"} {
		if !tt.HasText(want) {
			t.Fatalf("Windows unified modal missing %q; texts=%v", want, tt.Texts())
		}
	}
	if err := tt.Click("Open UNC Path"); err != nil {
		t.Fatalf("choose UNC mode: %v", err)
	}
	tt.Frame()
	if app.addHostKind != "unc" || !app.openUNCModalOpen() || !tt.HasText("Open UNC Path") {
		t.Fatalf("expected UNC form in unified modal, kind=%q openUNC=%v texts=%v", app.addHostKind, app.openUNCModalOpen(), tt.Texts())
	}
	app.closeHostModal()
	tt.Frame()

	// Linux still exposes the same header + add button and unified device modal
	// with SSH/SMB/WebDAV available under Network Location.
	app.SetChromePlatform("linux")
	tt.Frame()
	if err := tt.Click(app.t("onboarding.add_device")); err != nil {
		t.Fatalf("click Add Device on Linux: %v", err)
	}
	tt.Frame()
	if !app.addHostOpen || app.addHostKind != "daemon" || !tt.HasText("Sonar Connect URL") {
		t.Fatalf("expected Linux header + to open unified add modal, open=%v kind=%q texts=%v", app.addHostOpen, app.addHostKind, tt.Texts())
	}
	if err := tt.Click("Network Location"); err != nil {
		t.Fatalf("choose Network Location on Linux: %v", err)
	}
	tt.Frame()
	if app.addHostKind == "netloc" || app.addHostKind == "unc" || !tt.HasText("SSH / SFTP") || tt.HasText("Connect Server") {
		t.Fatalf("unexpected Linux network choices, kind=%q texts=%v", app.addHostKind, tt.Texts())
	}
	app.closeHostModal()
}
