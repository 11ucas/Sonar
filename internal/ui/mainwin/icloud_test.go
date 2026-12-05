package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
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
	t.Helper()
	home := t.TempDir()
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
		// Synced ~/Desktop pointing to iCloud Drive/Desktop
		homeDesktop := filepath.Join(home, "Desktop")
		if err := os.Symlink(filepath.Join(driveRoot, "Desktop"), homeDesktop); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{home}
	cfg.AI.Enabled = false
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

func TestSidebarICloudVisibilityPlatformAndPermission(t *testing.T) {
	// 1. macOS with iCloud Drive present -> visible between Favorites and AI Categories
	fx := newICloudTestFixture(t, true, i18n.LangEN)
	tt := ui.NewTester(fx.app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("iCloud") || !tt.HasText("iCloud Drive") {
		t.Fatal("expected iCloud section and iCloud Drive row on macOS")
	}

	// Verify Chinese localization
	fx.app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("iCloud") || !tt.HasText("iCloud 云盘") {
		t.Fatal("expected localized 'iCloud 云盘' entry in zh-CN")
	}

	// Clicking sidebar entry navigates to iCloud Drive root
	if err := tt.Click("iCloud 云盘"); err != nil {
		t.Fatalf("failed clicking iCloud Drive sidebar item: %v", err)
	}
	tt.Frame()
	if got := fx.app.curTab().Dir; got != fx.driveRoot {
		t.Fatalf("expected navigation to %q, got %q", fx.driveRoot, got)
	}

	// Non-macOS platforms hide iCloud section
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

	// Remote host hides iCloud section even on macOS
	fx.app.SetChromePlatform("darwin")
	sshHost := &stubRemoteProvider{id: "ssh-dev", name: "dev", kind: "ssh", homeDir: "/home/dev", online: true}
	fx.eng.Registry.Register(sshHost)
	fx.app.SelectDevice(sshHost.id, sshHost.homeDir)
	tt.Frame()
	if tt.HasText("iCloud 云盘") {
		t.Fatal("expected iCloud section hidden when viewing remote host")
	}

	// 2. macOS when iCloud Drive does NOT exist -> hidden
	fxMissing := newICloudTestFixture(t, false, i18n.LangEN)
	ttMissing := ui.NewTester(fxMissing.app.View, 1280, 800)
	ttMissing.Frame()
	if ttMissing.HasText("iCloud Drive") {
		t.Fatal("expected iCloud section hidden when iCloud Drive directory does not exist")
	}

	// 3. Permission denied triggers existing macOS permission onboarding modal
	fxPerm := newICloudTestFixture(t, true, i18n.LangEN)
	fxPerm.app.icloudStatus.PermissionDenied = true
	fxPerm.app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	fxPerm.app.openICloudSidebarEntry(fxPerm.app.curTab())
	if !fxPerm.app.macPermissionOpen {
		t.Fatal("expected clicking permission-denied iCloud Drive to open macOS permission modal")
	}
	if fxPerm.app.curTab().Dir == fxPerm.driveRoot {
		t.Fatal("expected navigation not to proceed while permission is denied")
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
	if !strings.Contains(tab.PathInput, "Library/Mobile Documents/com~apple~Pages/Documents/Drafts") {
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
	pt := app.activePreviewPaneFor(tab).activeTab()
	if pt == nil || pt.needsWebView() || pt.NativeTextBody != "" {
		t.Fatalf("cloud-only preview must not use WebView or read file body: %+v", pt)
	}

	// Grid view with dataless image must NOT decode image thumbnail
	app.SetViewMode(ViewGrid)
	app.selectPathInTab(tab, fx.datalessPath)
	app.syncPreview()
	tt.Frame()
	if pt2 := app.activePreviewPaneFor(tab).activeTab(); pt2 == nil || pt2.isRasterImage() {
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
	if pt3 := app.activePreviewPaneFor(tab).activeTab(); pt3 == nil || !strings.Contains(pt3.NativeTextBody, "freshly downloaded text") {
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
	if sel, ok := app.selectedEntry(tab); !ok || sel.CloudState != provider.CloudOnly {
		t.Fatalf("expected evicted file to transition back to CloudOnly, got ok=%v ent=%+v", ok, sel)
	}

	// Verify synced ~/Desktop file is recognized as iCloud path
	if !app.isICloudPath(filepath.Join(fx.homeDesktop, "desk.txt")) {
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
	if _, err := os.Stat(filepath.Join(fx.driveRoot, "dragme.txt")); err != nil {
		t.Fatalf("expected dragged file moved into iCloud Drive: %v", err)
	}
	if _, err := os.Stat(outsideFile); !os.IsNotExist(err) {
		t.Fatalf("expected original file moved (not left behind), stat err=%v", err)
	}
}
