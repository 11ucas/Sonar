package mainwin

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type mockICloudSyncOps struct {
	downloadCalls []string
	evictCalls    []string
	downloadFn    func(ctx context.Context, path string) error
	evictFn       func(ctx context.Context, path string) error
}

func (m *mockICloudSyncOps) Download(ctx context.Context, path string) error {
	m.downloadCalls = append(m.downloadCalls, path)
	if m.downloadFn != nil {
		return m.downloadFn(ctx, path)
	}
	return nil
}

func (m *mockICloudSyncOps) Evict(ctx context.Context, path string) error {
	m.evictCalls = append(m.evictCalls, path)
	if m.evictFn != nil {
		return m.evictFn(ctx, path)
	}
	return nil
}

type icloudTestFixture struct {
	home         string
	mobileDocs   string
	driveRoot    string
	pagesDocs    string
	previewDocs  string
	reportsDir   string
	localDoc     string
	stubPath     string
	datalessPath string
	homeDesktop  string
	trashDir     string
	eng          *engine.Engine
	app          *App
}

func newICloudTestFixture(t *testing.T, createICloud bool, lang string) *icloudTestFixture {
	return newICloudTestFixtureWithEnabled(t, createICloud, lang, true)
}

func newICloudTestFixtureWithEnabled(t *testing.T, createICloud bool, lang string, enabled bool) *icloudTestFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	trashDir := t.TempDir()
	md := icloud.MobileDocsDir(home)
	driveRoot := icloud.DriveRoot(home)
	pagesDocs := filepath.Join(md, "com~apple~Pages", "Documents")
	previewDocs := filepath.Join(md, "com~apple~Preview", "Documents")
	reportsDir := filepath.Join(driveRoot, "Reports")
	localDoc := filepath.Join(driveRoot, "hello.txt")
	stubPath := filepath.Join(driveRoot, ".CloudNote.txt.icloud")
	datalessPath := filepath.Join(driveRoot, "CloudPhoto.png")

	if createICloud {
		for _, d := range []string{driveRoot, reportsDir, filepath.Join(pagesDocs, "Drafts"), previewDocs, filepath.Join(driveRoot, "Desktop")} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(localDoc, []byte("local iCloud content"), 0o644); err != nil {
			t.Fatal(err)
		}
		stubXML := `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>
			<key>NSURLNameKey</key><string>CloudNote.txt</string>
			<key>NSURLFileSizeKey</key><integer>4096</integer>
		</dict></plist>`
		if err := os.WriteFile(stubPath, []byte(stubXML), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(datalessPath, []byte("placeholder-bytes"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pagesDocs, "Drafts", "Essay.pages"), []byte("pages"), 0o644); err != nil {
			t.Fatal(err)
		}
		// iCloud's synced ~/Desktop is a macOS-only symlink. Windows runners
		// usually lack SeCreateSymbolicLinkPrivilege, so skip it there.
		if runtime.GOOS != "windows" {
			homeDesktop := filepath.Join(home, "Desktop")
			if err := os.Symlink(filepath.Join(driveRoot, "Desktop"), homeDesktop); err != nil {
				t.Fatal(err)
			}
		}
	}

	cfg := config.Default()
	cfg.Language = lang
	cfg.ICloudEnabled = enabled
	cfg.IndexRoots = []string{home}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{{
		Path:  home,
		Label: "Home",
		Kind:  FavKindHome,
	}}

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
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, home)
	t.Cleanup(app.Close)
	app.homeDir = home
	app.SetChromePlatform("darwin")

	return &icloudTestFixture{
		home:         home,
		mobileDocs:   md,
		driveRoot:    driveRoot,
		pagesDocs:    pagesDocs,
		previewDocs:  previewDocs,
		reportsDir:   reportsDir,
		localDoc:     localDoc,
		stubPath:     stubPath,
		datalessPath: datalessPath,
		homeDesktop:  filepath.Join(home, "Desktop"),
		trashDir:     trashDir,
		eng:          eng,
		app:          app,
	}
}

func TestSidebarICloudVisibilityPlatformAndOptInModal(t *testing.T) {
	// Verify iCloud Logo SVG uses only supported MyGo SVG primitives and rasterizes cleanly.
	if unsup := theme.ICloudLogo.Unsupported(); len(unsup) > 0 {
		t.Fatalf("ICloudLogo uses unsupported SVG features: %v", unsup)
	}
	if img := theme.ICloudLogo.Image(64, 64, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("ICloudLogo failed to rasterize")
	}

	// 1. Default macOS launch: ICloudEnabled is false, ZERO disk detection calls occur,
	//    and sidebar still shows iCloud Drive entry.
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, false)
	detectCalls := 0
	var detectResult icloud.Status
	fx.app.icloudDetectFn = func(home, platformOS string) icloud.Status {
		detectCalls++
		if detectResult.RootDir != "" || detectResult.PermissionDenied || !detectResult.Available {
			return detectResult
		}
		return icloud.Detect(home, platformOS)
	}
	detectResult = icloud.Detect(fx.home, "darwin")

	// Refreshing or granting FDA while iCloud is disabled MUST NOT probe Mobile Documents.
	fx.app.refreshICloudStatus()
	fx.app.applyMacOSPermissionResult(macOSPermissionGranted, nil)
	if detectCalls != 0 {
		t.Fatalf("expected 0 iCloud detection calls while disabled, got %d", detectCalls)
	}

	tt := ui.NewTester(fx.app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, fx.app, tt)
	if !tt.HasText("iCloud") || !tt.HasText("iCloud Drive") {
		t.Fatal("expected iCloud section and iCloud Drive row on macOS Onboarding even while disabled")
	}

	// Verify Chinese localization
	fx.app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("iCloud") || !tt.HasText("iCloud 云盘") {
		t.Fatal("expected localized 'iCloud 云盘' entry in zh-CN")
	}

	// Clicking Onboarding entry opens the centered enable modal WITHOUT probing disk yet.
	if err := tt.Click("iCloud 云盘"); err != nil {
		t.Fatalf("failed clicking iCloud Drive onboarding card: %v", err)
	}
	tt.Frame()
	if !fx.app.icloudEnableOpen {
		t.Fatal("expected clicking disabled iCloud Drive to open enable modal")
	}
	if detectCalls != 0 {
		t.Fatalf("opening enable modal must not probe disk before user clicks enable, got %d", detectCalls)
	}
	if !fx.app.curTab().Onboarding || fx.app.curTab().Dir != "" {
		t.Fatalf("expected active tab to remain on Onboarding, onboarding=%v dir=%q", fx.app.curTab().Onboarding, fx.app.curTab().Dir)
	}
	if !tt.HasText("是否开启 iCloud 云盘？") || !tt.HasText("开启 iCloud 云盘") {
		t.Fatal("expected enable modal prompt and enable button")
	}

	// 2. Permission denied: stays disabled and shows inline System Settings + Retry buttons.
	detectResult = icloud.Status{
		Available:        true,
		PermissionDenied: true,
		RootDir:          fx.driveRoot,
		MobileDocsDir:    fx.mobileDocs,
	}
	settingsOpened := 0
	fx.app.icloudOpenSettingsFn = func() error {
		settingsOpened++
		return nil
	}
	if err := tt.Click("开启 iCloud 云盘"); err != nil {
		t.Fatalf("failed clicking enable button: %v", err)
	}
	tt.Frame()
	if detectCalls != 1 {
		t.Fatalf("expected 1 detection call after clicking enable, got %d", detectCalls)
	}
	if fx.eng.Config.ICloudEnabled || !fx.app.icloudEnableOpen || fx.app.icloudEnableState != "denied" {
		t.Fatalf("expected denied state to keep iCloud disabled and modal open, enabled=%v open=%v state=%q",
			fx.eng.Config.ICloudEnabled, fx.app.icloudEnableOpen, fx.app.icloudEnableState)
	}
	if !tt.HasText("需要 iCloud 云盘访问权限") || !tt.HasText("打开系统设置") || !tt.HasText("重新检测") {
		t.Fatal("expected inline permission-denied guidance and buttons inside enable modal")
	}
	if err := tt.Click("打开系统设置"); err != nil {
		t.Fatalf("failed clicking Open System Settings: %v", err)
	}
	if settingsOpened != 1 {
		t.Fatalf("expected system settings opener to be called once, got %d", settingsOpened)
	}

	// 3. System iCloud Drive unavailable: stays disabled and shows unavailable state.
	detectResult = icloud.Status{}
	if err := tt.Click("重新检测"); err != nil {
		t.Fatalf("failed clicking Check Again: %v", err)
	}
	tt.Frame()
	if fx.eng.Config.ICloudEnabled || !fx.app.icloudEnableOpen || fx.app.icloudEnableState != "unavailable" {
		t.Fatalf("expected unavailable state, enabled=%v open=%v state=%q",
			fx.eng.Config.ICloudEnabled, fx.app.icloudEnableOpen, fx.app.icloudEnableState)
	}
	if !tt.HasText("未检测到 iCloud 云盘") {
		t.Fatal("expected unavailable notice in enable modal")
	}

	// 4. Grant permission & retry: persists ICloudEnabled=true, closes modal, navigates to iCloud Drive.
	detectResult = icloud.Detect(fx.home, "darwin")
	if err := tt.Click("重新检测"); err != nil {
		t.Fatalf("failed clicking Check Again to succeed: %v", err)
	}
	tt.Frame()
	if !fx.eng.Config.ICloudEnabled || fx.app.icloudEnableOpen {
		t.Fatalf("expected iCloud enabled and modal closed, enabled=%v open=%v",
			fx.eng.Config.ICloudEnabled, fx.app.icloudEnableOpen)
	}
	if got := fx.app.curTab().Dir; got != fx.driveRoot {
		t.Fatalf("expected navigation to %q after enabling, got %q", fx.driveRoot, got)
	}

	// Non-macOS platforms hide iCloud section
	fx.app.statusNote = ""
	openOnboardingForTest(t, fx.app, tt)
	fx.app.SetChromePlatform("linux")
	tt.Frame()
	if tt.HasText("iCloud 云盘") {
		t.Fatal("expected iCloud section hidden on Linux")
	}
	fx.app.SetChromePlatform("windows")
	tt.Frame()
	if tt.HasText("iCloud 云盘") {
		t.Fatal("expected iCloud section hidden on Windows")
	}

	// Onboarding locations are window-global: viewing a remote host keeps local Locations on screen.
	fx.app.SetChromePlatform("darwin")
	sshHost := &stubRemoteProvider{id: "ssh-dev", name: "dev", kind: "ssh", homeDir: "/home/dev", online: true}
	fx.eng.Registry.Register(sshHost)
	fx.app.SelectDevice(sshHost.id, sshHost.homeDir)
	tt.Frame()
	openOnboardingForTest(t, fx.app, tt)
	if !tt.HasText("iCloud 云盘") || !tt.HasText("dev") {
		t.Fatal("expected global Onboarding to keep local Locations and list remote device while viewing remote host")
	}

	// 5. macOS when iCloud Drive does NOT exist on disk -> Onboarding entry still visible (zero probe),
	//    clicking Enable shows unavailable state.
	fxMissing := newICloudTestFixtureWithEnabled(t, false, i18n.LangEN, false)
	ttMissing := ui.NewTester(fxMissing.app.View, 1280, 800)
	ttMissing.Frame()
	openOnboardingForTest(t, fxMissing.app, ttMissing)
	if !ttMissing.HasText("iCloud Drive") {
		t.Fatal("expected iCloud Drive entry visible on macOS without probing disk")
	}
}

func TestICloudDisabledInterceptsDirectNavigation(t *testing.T) {
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, false)
	app := fx.app
	tab := app.curTab()

	// 1. Address bar entry into Mobile Documents is intercepted without navigating.
	app.startPathEdit(tab)
	tab.PathInput = fx.reportsDir
	app.submitPathInput(tab)
	if !app.icloudEnableOpen || tab.Dir != fx.home {
		t.Fatalf("expected submitPathInput to intercept iCloud path, open=%v dir=%q", app.icloudEnableOpen, tab.Dir)
	}
	// Confirming inside the modal navigates directly to the intercepted target directory.
	app.requestEnableICloud(false)
	if app.icloudEnableOpen || !app.icloudActive() || tab.Dir != fx.reportsDir {
		t.Fatalf("expected enabling from intercepted modal to open %q, open=%v active=%v dir=%q",
			fx.reportsDir, app.icloudEnableOpen, app.icloudActive(), tab.Dir)
	}

	// 2. Disable iCloud again; Back/Forward and openInNewTab must also intercept.
	app.disableICloud(false)
	if tab.Dir != fx.home {
		t.Fatalf("expected active iCloud tab to return home on disable, got %q", tab.Dir)
	}
	tab.BackStack = []string{fx.reportsDir}
	app.goBack(tab)
	if !app.icloudEnableOpen || tab.Dir != fx.home {
		t.Fatalf("expected goBack to iCloud path to be intercepted, open=%v dir=%q", app.icloudEnableOpen, tab.Dir)
	}
	app.closeICloudEnableModal()

	app.openInNewTab(provider.Entry{
		HostID: provider.LocalHostID,
		Path:   fx.reportsDir,
		Name:   "Reports",
		IsDir:  true,
	})
	if !app.icloudEnableOpen || app.totalTabCount() != 1 {
		t.Fatalf("expected openInNewTab to iCloud path to be intercepted, open=%v tabs=%d", app.icloudEnableOpen, app.totalTabCount())
	}
}

func TestICloudSettingsToggleAndDisableCleanup(t *testing.T) {
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, false)
	app := fx.app
	tt := ui.NewTester(app.View, 1280, 800)

	// Open Settings -> General on macOS: iCloud Drive card is visible and OFF.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.HasText("iCloud Drive") || !tt.HasText("Disabled") {
		t.Fatal("expected iCloud Drive card in General settings on macOS")
	}

	// Attempt enabling while denied -> switch stays OFF and inline error appears.
	app.icloudDetectFn = func(home, platformOS string) icloud.Status {
		return icloud.Status{
			Available:        true,
			PermissionDenied: true,
			RootDir:          fx.driveRoot,
			MobileDocsDir:    fx.mobileDocs,
		}
	}
	app.requestEnableICloud(true)
	tt.Frame()
	if app.icloudActive() || app.icloudSettingsErr != "denied" {
		t.Fatalf("expected settings enable denial to stay disabled, active=%v err=%q", app.icloudActive(), app.icloudSettingsErr)
	}
	if !tt.HasText("Open System Settings") || !tt.HasText("Check Again") {
		t.Fatal("expected inline permission-denied buttons in General settings card")
	}

	// Grant permission and enable from Settings.
	app.icloudDetectFn = nil
	app.requestEnableICloud(true)
	tt.Frame()
	if !app.icloudActive() || !fx.eng.Config.ICloudEnabled || app.icloudSettingsErr != "" {
		t.Fatalf("expected iCloud enabled from settings, active=%v cfg=%v err=%q",
			app.icloudActive(), fx.eng.Config.ICloudEnabled, app.icloudSettingsErr)
	}

	// Navigate tab into iCloud Drive, open preview on an iCloud file, and seed SQLite + Search cache.
	app.CloseSettingsModal()
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, fx.localDoc)
	tt.Frame()
	if tab.Dir != fx.driveRoot {
		t.Fatalf("expected tab in iCloud Drive, got %q", tab.Dir)
	}
	pt := app.activePreviewPane().activeTab()
	if pt == nil || pt.Path != fx.localDoc {
		t.Fatalf("expected active preview tab for %q, got %+v", fx.localDoc, pt)
	}

	ctx := context.Background()
	if err := fx.eng.Store.UpsertFiles(ctx, []store.FileRecord{{
		HostID:     string(provider.LocalHostID),
		Path:       fx.localDoc,
		ParentPath: fx.driveRoot,
		Name:       "hello.txt",
		Ext:        ".txt",
		Size:       20,
		IndexedAt:  1,
	}}); err != nil {
		t.Fatal(err)
	}
	if err := fx.eng.Store.UpsertContentFTS(ctx, string(provider.LocalHostID), fx.localDoc, "hello.txt", "icloud secret body"); err != nil {
		t.Fatal(err)
	}
	if err := fx.eng.Store.RecordVisit(ctx, string(provider.LocalHostID), fx.localDoc); err != nil {
		t.Fatal(err)
	}
	_ = fx.eng.Search.Reload(ctx)

	// Turn OFF iCloud Drive via Settings flow -> evicts open tabs, closes iCloud previews, purges index!
	app.disableICloud(true)
	tt.Frame()
	if fx.eng.Config.ICloudEnabled || app.icloudActive() {
		t.Fatal("expected iCloud disabled after turning off")
	}
	if tab.Dir != fx.home {
		t.Fatalf("expected open iCloud tab to fall back to home %q, got %q", fx.home, tab.Dir)
	}
	if afterPT := app.activePreviewPane().activeTab(); afterPT != nil && app.isLocalMobileDocsPath(afterPT.Path) {
		t.Fatalf("expected iCloud preview tab to be closed on disable, still have %q", afterPT.Path)
	}
	if _, ok, err := fx.eng.Store.GetFileByPath(ctx, string(provider.LocalHostID), fx.localDoc); err != nil || ok {
		t.Fatalf("expected iCloud file purged from SQLite files table, ok=%v err=%v", ok, err)
	}
	if hits, err := fx.eng.Store.SearchContent(ctx, "secret", 10); err != nil || len(hits) != 0 {
		t.Fatalf("expected iCloud content purged from FTS, hits=%+v err=%v", hits, err)
	}
	if frec, err := fx.eng.Store.LoadFrecency(ctx); err != nil {
		t.Fatalf("load frecency: %v", err)
	} else if _, exists := frec[string(provider.LocalHostID)+"\x00"+fx.localDoc]; exists {
		t.Fatalf("expected iCloud frecency purged, frec=%+v", frec)
	}

	// On Linux, General settings does not show the iCloud Drive card.
	app.statusNote = ""
	app.SetChromePlatform("linux")
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if tt.HasText("iCloud Drive") {
		t.Fatal("expected iCloud Drive card hidden on Linux settings")
	}
}

func TestICloudExternalRevocationAutoReverts(t *testing.T) {
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, true)
	app := fx.app
	ctx := context.Background()

	// Seed an iCloud record and navigate into iCloud Drive.
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")
	if err := fx.eng.Store.UpsertFiles(ctx, []store.FileRecord{{
		HostID:     string(provider.LocalHostID),
		Path:       fx.localDoc,
		ParentPath: fx.driveRoot,
		Name:       "hello.txt",
		Ext:        ".txt",
		Size:       20,
		IndexedAt:  1,
	}}); err != nil {
		t.Fatal(err)
	}

	// Simulate macOS permission externally revoked on next startup/refresh.
	detectCalls := 0
	app.icloudDetectFn = func(home, platformOS string) icloud.Status {
		detectCalls++
		return icloud.Status{
			Available:        true,
			PermissionDenied: true,
			RootDir:          fx.driveRoot,
			MobileDocsDir:    fx.mobileDocs,
		}
	}
	app.refreshICloudStatus()

	if fx.eng.Config.ICloudEnabled || app.icloudActive() {
		t.Fatal("expected external permission revocation to auto-revert ICloudEnabled to false")
	}
	if tab.Dir != fx.home {
		t.Fatalf("expected active iCloud tab to fall back to home %q, got %q", fx.home, tab.Dir)
	}
	if _, ok, err := fx.eng.Store.GetFileByPath(ctx, string(provider.LocalHostID), fx.localDoc); err != nil || ok {
		t.Fatalf("expected stale iCloud SQLite record purged on auto-revert, ok=%v err=%v", ok, err)
	}

	// Subsequent refresh must NOT probe disk again because config reverted to disabled.
	app.refreshICloudStatus()
	if detectCalls != 1 {
		t.Fatalf("expected no further detection probes after auto-revert, got %d", detectCalls)
	}
}

func TestICloudAggregationBreadcrumbsNavigationAndTree(t *testing.T) {
	fx := newICloudTestFixture(t, true, i18n.LangZH)
	app := fx.app
	tab := app.curTab()

	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")

	// Verify App containers are aggregated and localized in zh-CN
	names := make(map[string]provider.Entry, len(tab.Filtered))
	for _, e := range tab.Filtered {
		names[app.entryDisplayName(e)] = e
	}
	if _, ok := names["Pages 文稿"]; !ok {
		t.Fatalf("expected localized Pages App container in iCloud root, got %v", names)
	}
	if _, ok := names["预览"]; !ok {
		t.Fatalf("expected localized Preview App container ('预览') in iCloud root, got %v", names)
	}
	if _, ok := names["CloudNote.txt"]; !ok {
		t.Fatalf("expected unhidden .icloud stub 'CloudNote.txt' in iCloud root, got %v", names)
	}

	// Verify Tree Mode also shows and expands App containers
	app.SetViewMode(ViewTree)
	app.expandTreeDir(tab, fx.pagesDocs)
	foundDrafts := false
	for _, row := range tab.TreeRows {
		if row.Kind == TreeRowEntry && row.Entry.Name == "Drafts" && row.Depth == 1 {
			foundDrafts = true
			break
		}
	}
	if !foundDrafts {
		t.Fatalf("expected Tree Mode to expand Pages App container and show Drafts at depth 1")
	}

	// Verify breadcrumbs inside iCloud Drive and inside App container
	app.navigateTo(tab, provider.LocalHostID, fx.reportsDir, "")
	crumbs := app.breadcrumbsForTab(tab)
	if len(crumbs) != 2 || crumbs[0].label != "iCloud 云盘" || crumbs[0].path != fx.driveRoot || crumbs[1].label != "Reports" {
		t.Fatalf("unexpected iCloud Drive breadcrumbs: %+v", crumbs)
	}

	draftsDir := filepath.Join(fx.pagesDocs, "Drafts")
	app.navigateTo(tab, provider.LocalHostID, draftsDir, "")
	appCrumbs := app.breadcrumbsForTab(tab)
	if len(appCrumbs) != 3 || appCrumbs[0].label != "iCloud 云盘" || appCrumbs[1].label != "Pages 文稿" || appCrumbs[2].label != "Drafts" {
		t.Fatalf("unexpected App container breadcrumbs: %+v", appCrumbs)
	}

	// Verify address bar edit keeps real POSIX path
	app.startPathEdit(tab)
	if !strings.Contains(filepath.ToSlash(tab.PathInput), "Library/Mobile Documents/com~apple~Pages/Documents/Drafts") {
		t.Fatalf("expected real POSIX path in address bar edit, got %q", tab.PathInput)
	}
	app.cancelPathEdit(tab)

	// Verify parent navigation: Drafts -> Pages root -> iCloud Drive root -> stops at iCloud Drive root
	if got := app.parentDirForTab(tab); got != fx.pagesDocs {
		t.Fatalf("parent of Drafts = %q, want %q", got, fx.pagesDocs)
	}
	app.navigateTo(tab, provider.LocalHostID, fx.pagesDocs, "")
	if got := app.tabDisplayTitle(tab); got != "Pages 文稿" {
		t.Fatalf("tabDisplayTitle for Pages container = %q, want %q", got, "Pages 文稿")
	}
	if got := app.parentDirForTab(tab); got != fx.driveRoot {
		t.Fatalf("parent of Pages container = %q, want %q", got, fx.driveRoot)
	}
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")
	if got := app.parentDirForTab(tab); got != fx.driveRoot {
		t.Fatalf("parent of iCloud Drive root must stay at root %q, got %q", fx.driveRoot, got)
	}
}

func TestICloudPreviewGuardrailDownloadAndEvict(t *testing.T) {
	fx := newICloudTestFixture(t, true, i18n.LangEN)
	app := fx.app

	restore := icloud.SetDatalessTestHook(func(path string) bool {
		return filepath.Clean(path) == filepath.Clean(fx.datalessPath)
	})
	defer restore()

	ops := &mockICloudSyncOps{}
	app.icloudOps = ops

	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, fx.stubPath)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Single-clicking / selecting cloud-only file MUST NOT trigger download or WebView
	if len(ops.downloadCalls) != 0 {
		t.Fatalf("selecting cloud-only file must not trigger download, got %v", ops.downloadCalls)
	}
	if !tt.HasText("This file is stored only in iCloud") || !tt.HasText("Download Now") {
		t.Fatal("expected iCloud placeholder preview card with Download Now button")
	}
	pt := app.activePreviewPane().activeTab()
	if pt == nil || pt.needsWebView() || pt.NativeTextBody != "" {
		t.Fatalf("cloud-only preview must not use WebView or read file body: %+v", pt)
	}

	// Grid view with dataless image must NOT decode image thumbnail
	app.SetViewMode(ViewGrid)
	app.selectPathInTab(tab, fx.datalessPath)
	app.syncPreview()
	tt.Frame()
	if pt2 := app.activePreviewPane().activeTab(); pt2 == nil || pt2.isRasterImage() {
		t.Fatalf("dataless image must not be treated as local raster image in preview")
	}

	// Test async download: stays in CloudDownloading until runner executes, then materializes & refreshes
	var pending []func()
	app.icloudAsyncFn = func(fn func()) { pending = append(pending, fn) }
	materializedPath := filepath.Join(fx.driveRoot, "CloudNote.txt")
	ops.downloadFn = func(ctx context.Context, path string) error {
		_ = os.Remove(fx.stubPath)
		return os.WriteFile(materializedPath, []byte("freshly downloaded text"), 0o644)
	}

	var openedPaths []string
	app.openPathFn = func(path string) error {
		openedPaths = append(openedPaths, path)
		return nil
	}

	app.SetViewMode(ViewList)
	app.selectPathInTab(tab, fx.stubPath)
	stubEnt, ok := app.selectedEntry(tab)
	if !ok {
		t.Fatal("expected stub entry selected")
	}
	app.openEntry(tab, stubEnt)
	if app.entryCloudState(stubEnt) != provider.CloudDownloading {
		t.Fatalf("expected CloudDownloading while download is in-flight")
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 queued download task, got %d", len(pending))
	}
	pending[0]()

	if len(ops.downloadCalls) != 1 || ops.downloadCalls[0] != fx.stubPath {
		t.Fatalf("unexpected download calls: %v", ops.downloadCalls)
	}
	if len(openedPaths) != 1 || openedPaths[0] != materializedPath {
		t.Fatalf("expected downloaded file to open after double-click, got %v", openedPaths)
	}
	if sel, ok := app.selectedEntry(tab); !ok || sel.Path != materializedPath || sel.IsCloudOnly() {
		t.Fatalf("expected refreshed materialized entry selected, got ok=%v ent=%+v", ok, sel)
	}
	if pt3 := app.activePreviewPane().activeTab(); pt3 == nil || !strings.Contains(pt3.NativeTextBody, "freshly downloaded text") {
		t.Fatalf("expected preview to refresh with downloaded file content, got %+v", pt3)
	}

	// Test Evict ("Remove Download"): converts materialized file back to stub
	app.icloudAsyncFn = nil
	ops.evictFn = func(ctx context.Context, path string) error {
		_ = os.Remove(path)
		return os.WriteFile(fx.stubPath, []byte(`<?xml version="1.0"?><plist><dict><key>NSURLNameKey</key><string>CloudNote.txt</string><key>NSURLFileSizeKey</key><integer>23</integer></dict></plist>`), 0o644)
	}
	matEnt, _ := app.selectedEntry(tab)
	app.evictICloudEntry(tab, matEnt)
	if len(ops.evictCalls) != 1 || ops.evictCalls[0] != materializedPath {
		t.Fatalf("unexpected evict calls: %v", ops.evictCalls)
	}
	if sel, ok := app.selectedEntry(tab); !ok || sel.CloudState() != provider.CloudOnly {
		t.Fatalf("expected evicted file to transition back to CloudOnly, got ok=%v ent=%+v", ok, sel)
	}

	// Verify synced ~/Desktop file is recognized as iCloud path on macOS.
	if runtime.GOOS != "windows" && !app.isICloudPath(filepath.Join(fx.homeDesktop, "desk.txt")) {
		t.Fatal("expected synced ~/Desktop file to be treated as iCloud path")
	}
}

func TestICloudSafetyProtectionsDeleteConfirmStubGuardAndDrop(t *testing.T) {
	fx := newICloudTestFixture(t, true, i18n.LangEN)
	app := fx.app
	tab := app.curTab()
	app.navigateTo(tab, provider.LocalHostID, fx.driveRoot, "")

	// 1. Top-level App container (Pages) is protected from rename, trash, cut, and move
	app.selectPathInTab(tab, fx.pagesDocs)
	pagesEnt, ok := app.selectedEntry(tab)
	if !ok || !app.isProtectedICloudAppContainer(pagesEnt) {
		t.Fatalf("expected Pages container selected and protected, got ok=%v ent=%+v", ok, pagesEnt)
	}
	app.openRenameDialog(tab, pagesEnt)
	if app.dialogOpen {
		t.Fatal("protected App container must not open rename dialog")
	}
	app.copySelectedToClipboard(tab, true)
	if app.clipboard != nil {
		t.Fatal("protected App container must not be cut to clipboard")
	}
	app.trashSelected(tab)
	if app.icloudDeleteOpen {
		t.Fatal("protected App container must not enter trash confirmation")
	}
	if _, err := os.Stat(fx.pagesDocs); err != nil {
		t.Fatal("protected App container must remain on disk")
	}
	if movable := app.filterMovablePaths(provider.LocalHostID, []string{fx.pagesDocs}, fx.reportsDir); len(movable) != 0 {
		t.Fatalf("protected App container must not be movable, got %v", movable)
	}

	// 2. Legacy .icloud stub rename/copy opens download-first guardrail instead of corrupting stub
	app.selectPathInTab(tab, fx.stubPath)
	stubEnt, ok := app.selectedEntry(tab)
	if !ok {
		t.Fatal("expected stub selected")
	}
	app.openRenameDialog(tab, stubEnt)
	if app.dialogOpen || !app.icloudStubGuardOpen || app.icloudStubGuardAction != "rename" {
		t.Fatalf("expected stub rename guardrail modal, got dialogOpen=%v stubGuard=%v action=%q", app.dialogOpen, app.icloudStubGuardOpen, app.icloudStubGuardAction)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Download Required First") {
		t.Fatal("expected stub guardrail modal text to render")
	}
	app.cancelICloudStubGuard()

	app.copySelectedToClipboard(tab, false)
	if app.clipboard != nil || !app.icloudStubGuardOpen || app.icloudStubGuardAction != "copy" {
		t.Fatalf("expected stub copy guardrail modal, got clipboard=%v stubGuard=%v action=%q", app.clipboard, app.icloudStubGuardOpen, app.icloudStubGuardAction)
	}
	app.cancelICloudStubGuard()

	// 3. Deleting an iCloud file opens confirmation modal warning about all iCloud devices
	app.selectPathInTab(tab, fx.localDoc)
	app.trashSelected(tab)
	if !app.icloudDeleteOpen {
		t.Fatal("expected iCloud delete confirmation modal to open")
	}
	tt.Frame()
	if !tt.HasText("Delete from iCloud Drive?") {
		t.Fatal("expected iCloud delete confirmation modal title")
	}
	// Cancel keeps the file intact
	app.cancelICloudDelete()
	if _, err := os.Stat(fx.localDoc); err != nil {
		t.Fatalf("cancelling iCloud delete must keep file: %v", err)
	}
	// Confirm moves the file to Trash
	app.trashSelected(tab)
	app.confirmICloudDelete()
	if _, err := os.Stat(fx.localDoc); !os.IsNotExist(err) {
		t.Fatalf("confirming iCloud delete should move file out of iCloud Drive, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(fx.trashDir, "hello.txt")); err != nil {
		t.Fatalf("expected deleted iCloud file in Trash: %v", err)
	}

	// 4. Dragging a local file onto iCloud Drive moves it into iCloud Drive
	outsideFile := filepath.Join(fx.home, "dragme.txt")
	if err := os.WriteFile(outsideFile, []byte("moved to icloud"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.handleDropToDir(DragPayload{
		HostID: provider.LocalHostID,
		Paths:  []string{outsideFile},
	}, provider.LocalHostID, fx.driveRoot)
	waitLocalJobsForTest(t, app)
	if _, err := os.Stat(filepath.Join(fx.driveRoot, "dragme.txt")); err != nil {
		t.Fatalf("expected dragged file moved into iCloud Drive: %v", err)
	}
	if _, err := os.Stat(outsideFile); !os.IsNotExist(err) {
		t.Fatalf("expected original file moved (not left behind), stat err=%v", err)
	}
}
