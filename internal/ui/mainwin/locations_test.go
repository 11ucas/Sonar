package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func newLocationsTestApp(t *testing.T, lang string) (*App, string, string) {
	t.Helper()
	homeDir := t.TempDir()
	trashDir := filepath.Join(homeDir, ".Trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{homeDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = nil

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		TrashFn: func(p string) (string, error) {
			dst := filepath.Join(trashDir, filepath.Base(p))
			if err := os.Rename(p, dst); err != nil {
				return "", err
			}
			return dst, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { eng.Close() })

	app := NewApp(eng, homeDir)
	app.homeDir = homeDir
	app.SetChromePlatform("darwin")
	t.Cleanup(func() { app.Close() })
	return app, homeDir, trashDir
}

func TestSidebarLocationsSectionAndNavigation(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangZH)
	extVol := filepath.Join(t.TempDir(), "Sonar")
	optVol := filepath.Join(t.TempDir(), "AudioCD")
	if err := os.MkdirAll(extVol, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(optVol, 0o755); err != nil {
		t.Fatal(err)
	}

	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo {
		return []macVolumeInfo{
			{Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal, Ejectable: false},
			{Name: "Sonar", Path: extVol, Kind: macVolumeExternal, Ejectable: true},
			{Name: "Audio CD", Path: optVol, Kind: macVolumeOptical, Ejectable: true},
		}
	}
	app.refreshMacLocationsSync()
	app.navigateTo(app.curTab(), provider.LocalHostID, extVol, "")

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	for _, want := range []string{"位置与设备", "iCloud 云盘", "Macintosh HD", "Sonar", "Audio CD", "废纸篓"} {
		if !tt.HasText(want) {
			t.Fatalf("expected sidebar Locations to contain %q", want)
		}
	}
	if tt.HasText(filepath.Base(homeDir)) {
		t.Fatalf("expected sidebar Locations not to contain home directory item %q", filepath.Base(homeDir))
	}

	// Click optical disc -> navigates to optVol
	if err := tt.Click("Audio CD"); err != nil {
		t.Fatalf("click Audio CD: %v", err)
	}
	tt.Frame()
	if got := app.curTab().Dir; got != optVol {
		t.Fatalf("expected tab Dir %q after clicking Audio CD, got %q", optVol, got)
	}

	// Click Trash -> navigates to ~/.Trash
	openOnboardingForTest(t, app, tt)
	if err := tt.Click("废纸篓"); err != nil {
		t.Fatalf("click Trash: %v", err)
	}
	tt.Frame()
	if got := cleanPathForHost(provider.LocalHostID, app.curTab().Dir); got != cleanPathForHost(provider.LocalHostID, trashDir) {
		t.Fatalf("expected tab Dir %q after clicking Trash, got %q", trashDir, got)
	}
	if !tt.HasText("清倒废纸篓") {
		t.Fatalf("expected Trash footer with Empty Trash button")
	}

	// Non-macOS platform hides macOS-specific Locations items
	app.navigateTo(app.curTab(), provider.LocalHostID, homeDir, "")
	app.SetChromePlatform("linux")
	openOnboardingForTest(t, app, tt)
	if tt.HasText("废纸篓") || tt.HasText("Audio CD") || tt.HasText("iCloud 云盘") {
		t.Fatalf("expected macOS-specific Locations items hidden on non-darwin platform")
	}

	// Global Onboarding keeps local Mac Locations visible while listing remote devices.
	app.SetChromePlatform("darwin")
	sshHost := &stubRemoteProvider{
		id:      "ssh-linux",
		name:    "linux-box",
		kind:    "ssh",
		homeDir: "/home/ops",
		online:  true,
	}
	app.eng.Registry.Register(sshHost)
	app.SelectDevice(sshHost.id, sshHost.homeDir)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	for _, want := range []string{"废纸篓", "Audio CD", "iCloud 云盘", "linux-box"} {
		if !tt.HasText(want) {
			t.Fatalf("expected global Locations to keep showing %q while viewing remote host", want)
		}
	}
}

func TestLocationsEjectVolumeRedirectsTab(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
	extVol := filepath.Join(t.TempDir(), "ExternalUSB")
	subDir := filepath.Join(extVol, "photos")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	vols := []macVolumeInfo{
		{Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal, Ejectable: false},
		{Name: "ExternalUSB", Path: extVol, Kind: macVolumeExternal, Ejectable: true},
	}
	done := make(chan struct{})
	var ejectedPath string
	detectCalls := 0
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo {
		detectCalls++
		if detectCalls == 2 {
			close(done)
		}
		return vols
	}
	app.macVolumeEjectFn = func(_ context.Context, mountPath string) error {
		ejectedPath = mountPath
		vols = vols[:1]
		return nil
	}
	app.refreshMacLocationsSync()

	app.navigateTo(app.curTab(), provider.LocalHostID, subDir, "")
	app.ejectMacVolume(vols[1])
	<-done

	if ejectedPath != extVol {
		t.Fatalf("expected eject path %q, got %q", extVol, ejectedPath)
	}
	if got := app.curTab().Dir; got != homeDir {
		t.Fatalf("expected tab inside ejected volume to redirect to %q, got %q", homeDir, got)
	}
}

func TestLocationsTrashDropEmptyAndDeleteImmediately(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangEN)
	srcFile := filepath.Join(homeDir, "note.txt")
	if err := os.WriteFile(srcFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Drop onto Trash moves file to ~/.Trash and marks Trash non-empty
	app.trashDroppedPaths(app.curTab(), []string{srcFile})
	if !app.macTrashHasItems {
		t.Fatalf("expected macTrashHasItems=true after trashing file")
	}
	trashedFile := filepath.Join(trashDir, "note.txt")
	if _, err := os.Stat(trashedFile); err != nil {
		t.Fatalf("expected trashed file at %q: %v", trashedFile, err)
	}

	// 2. Deleting an item inside Trash triggers "Delete Immediately?" confirmation and removes it permanently
	app.navigateTo(app.curTab(), provider.LocalHostID, trashDir, "")
	ent := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   trashedFile,
		Name:   "note.txt",
	}
	app.trashEntries(app.curTab(), []provider.Entry{ent})
	req := app.currentConfirm()
	if req == nil || req.title != app.t("trash.delete_confirm_title") {
		t.Fatalf("expected Delete Immediately confirm dialog, got %+v", req)
	}
	app.resolveConfirm(req, true)
	if _, err := os.Stat(trashedFile); !os.IsNotExist(err) {
		t.Fatalf("expected permanently deleted file to be gone, err=%v", err)
	}
	if app.macTrashHasItems {
		t.Fatalf("expected macTrashHasItems=false after deleting only item in Trash")
	}

	// 3. Empty Trash confirmation empties all items in ~/.Trash
	extra := filepath.Join(trashDir, "old.log")
	if err := os.WriteFile(extra, []byte("bye"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.macTrashHasItems = true
	app.requestEmptyTrash()
	emptyReq := app.currentConfirm()
	if emptyReq == nil || emptyReq.title != app.t("trash.empty_confirm_title") {
		t.Fatalf("expected Empty Trash confirm dialog, got %+v", emptyReq)
	}
	app.resolveConfirm(emptyReq, true)
	if _, err := os.Stat(extra); !os.IsNotExist(err) {
		t.Fatalf("expected Empty Trash to remove %q, err=%v", extra, err)
	}
	if app.macTrashHasItems {
		t.Fatalf("expected macTrashHasItems=false after Empty Trash")
	}
}

func TestLocationsDisableTopbarPathEdit(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangZH)
	extVol := filepath.Join(t.TempDir(), "Sonar")
	optVol := filepath.Join(t.TempDir(), "AudioCD")
	if err := os.MkdirAll(extVol, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(optVol, 0o755); err != nil {
		t.Fatal(err)
	}
	app.macVolumesDetectFn = func(context.Context) []macVolumeInfo {
		return []macVolumeInfo{
			{Name: "Macintosh HD", Path: "/", Kind: macVolumeInternal, Ejectable: false},
			{Name: "Sonar", Path: extVol, Kind: macVolumeExternal, Ejectable: true},
			{Name: "Audio CD", Path: optVol, Kind: macVolumeOptical, Ejectable: true},
		}
	}
	app.refreshMacLocationsSync()

	pane := app.dirRoot.findPane(app.activeDirPaneID)
	for _, dir := range []string{"/", extVol, optVol, trashDir} {
		app.navigateTo(app.curTab(), provider.LocalHostID, dir, "")
		if app.tabSupportsPathEdit(app.curTab()) {
			t.Fatalf("expected tabSupportsPathEdit=false for %q", dir)
		}
		app.startPathEdit(app.curTab())
		if app.curTab().PathEditing {
			t.Fatalf("expected startPathEdit to be ignored for %q", dir)
		}
		app.expandFeatureTab(pane, app.curTab(), time.Now())
		if pane != nil && pane.featureExpandedTabID != 0 {
			t.Fatalf("expected expandFeatureTab to be ignored for %q", dir)
		}
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, homeDir, "")
	if !app.tabSupportsPathEdit(app.curTab()) {
		t.Fatalf("expected tabSupportsPathEdit=true for homeDir %q", homeDir)
	}
	app.startPathEdit(app.curTab())
	if !app.curTab().PathEditing {
		t.Fatalf("expected startPathEdit to activate PathEditing for homeDir")
	}
}

func TestSidebarPlatformLocationsWindowsAndLinux(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangZH)
	driveC := filepath.Join(t.TempDir(), "driveC")
	driveD := filepath.Join(t.TempDir(), "driveD")
	usbDir := filepath.Join(t.TempDir(), "USB")
	linuxTrash := filepath.Join(t.TempDir(), "linux-trash")
	for _, d := range []string{driveC, driveD, usbDir, linuxTrash} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Windows Locations: System (C:), unnamed D:, optical E:, and external Recycle Bin
	app.SetChromePlatform("windows")
	trashOpened := 0
	app.openSystemTrashFn = func() error {
		trashOpened++
		return nil
	}
	app.platformLocDetectFn = func(string) []locations.Item {
		return []locations.Item{
			{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: driveC},
			{Kind: locations.KindDisk, ID: "win:D:", VolumeTag: "D:", Path: driveD},
			{Kind: locations.KindOptical, ID: "win:E:", VolumeTag: "E:", Path: filepath.Join(t.TempDir(), "empty-optical")},
			{Kind: locations.KindTrash, ID: "trash", ExternalApp: true},
		}
	}
	app.refreshPlatformLocationsSync()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	for _, want := range []string{"位置与设备", "System (C:)", "本地磁盘 (D:)", "光驱 (E:)", "回收站"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Windows Locations to contain %q", want)
		}
	}

	if err := tt.Click("System (C:)"); err != nil {
		t.Fatalf("click System (C:): %v", err)
	}
	tt.Frame()
	if got := cleanPathForHost(provider.LocalHostID, app.curTab().Dir); got != cleanPathForHost(provider.LocalHostID, driveC) {
		t.Fatalf("expected tab Dir %q after clicking System (C:), got %q", driveC, got)
	}

	// Clicking Recycle Bin opens the in-app recycle bin view instead of an external app
	app.trashSvcFn = func() *trash.Service {
		return trash.NewService(&trash.WindowsBackend{}, app.eng.Store)
	}
	openOnboardingForTest(t, app, tt)
	if err := tt.Click("回收站"); err != nil {
		t.Fatalf("click Recycle Bin: %v", err)
	}
	tt.Frame()
	if trashOpened != 0 {
		t.Fatalf("expected external recycle handler not called, got %d", trashOpened)
	}
	if !app.curTab().trashView() {
		t.Fatalf("expected clicking Recycle Bin to open in-app trash view")
	}

	// 2. Linux Locations: File System (/), removable mount, and Trash directory
	app.navigateTo(app.curTab(), provider.LocalHostID, homeDir, "")
	app.SetChromePlatform("linux")
	app.platformLocDetectFn = func(string) []locations.Item {
		return []locations.Item{
			{Kind: locations.KindRoot, ID: "root", Path: "/"},
			{Kind: locations.KindRemovable, ID: "mount:" + usbDir, Label: "My USB", Path: usbDir},
			{Kind: locations.KindTrash, ID: "trash", Path: linuxTrash},
		}
	}
	app.refreshPlatformLocationsSync()
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	for _, want := range []string{"文件系统", "My USB", "废纸篓"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Linux Locations to contain %q", want)
		}
	}
	if err := tt.Click("My USB"); err != nil {
		t.Fatalf("click My USB: %v", err)
	}
	tt.Frame()
	if got := cleanPathForHost(provider.LocalHostID, app.curTab().Dir); got != cleanPathForHost(provider.LocalHostID, usbDir) {
		t.Fatalf("expected tab Dir %q after clicking My USB, got %q", usbDir, got)
	}
}

func TestSidebarFavoritesHomeTechBlueCapsule(t *testing.T) {
	app, _, _ := newLocationsTestApp(t, i18n.LangEN)
	lucasHome := filepath.Join(t.TempDir(), "lucas")
	if err := os.MkdirAll(lucasHome, 0o755); err != nil {
		t.Fatal(err)
	}
	app.homeDir = lucasHome
	app.favorites = []favoriteItem{
		{Kind: FavKindHome, Label: "Home", Path: lucasHome, Icon: theme.IconHome},
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if !tt.HasText("Home") {
		t.Fatalf("expected Favorites to render Home label, got %v", tt.Texts())
	}
	if !tt.HasText("~") {
		t.Fatalf("expected Home favorite card to render compact home path %q, got %v", "~", tt.Texts())
	}

	if got := app.favoriteHomeBadgeForHost("ssh-linux", favoriteItem{Kind: FavKindHome, Path: "/home/ops"}); got != "ops" {
		t.Fatalf("expected remote Unix home badge %q, got %q", "ops", got)
	}
	if got := app.favoriteHomeBadgeForHost("win-daemon", favoriteItem{Kind: FavKindHome, Path: `C:\Users\Alice`}); got != "Alice" {
		t.Fatalf("expected remote Windows home badge %q, got %q", "Alice", got)
	}
	if got := app.favoriteHomeBadgeForHost(provider.LocalHostID, favoriteItem{Kind: FavKindDesktop, Path: filepath.Join(lucasHome, "Desktop")}); got != "" {
		t.Fatalf("expected non-Home favorite to have empty badge, got %q", got)
	}
}
