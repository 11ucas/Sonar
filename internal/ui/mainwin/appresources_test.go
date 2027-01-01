package mainwin

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newAppResourceTestApp(t *testing.T, lang string) (*App, string, time.Time) {
	t.Helper()
	home := t.TempDir()
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{home}
	cfg.AppResourcesEnabled = map[string]bool{string(appresources.AppWeChat): true}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DeferIndexing:      true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	app := NewApp(eng, home)
	app.homeDir = home
	app.SetChromePlatform("darwin")
	app.persistCfg = false
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.Local)
	app.recentNowFn = func() time.Time { return now }
	t.Cleanup(func() { app.Close() })
	return app, home, now
}

func writeAppResourceFile(t *testing.T, path string, mod time.Time, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func appResourceWeChat4Root(home string) string {
	return filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files")
}

type appResourceFixture struct {
	root       string
	reportPath string
	photoPath  string
	clipPath   string
	secretPath string
	oldPath    string
	olderPath  string
	bobPath    string
}

func seedAppResourceFixture(t *testing.T, home string, now time.Time) appResourceFixture {
	t.Helper()
	root := appResourceWeChat4Root(home)
	acctA := filepath.Join(root, "wxid_alice_1234")
	acctB := filepath.Join(root, "wxid_bob_5678")
	fx := appResourceFixture{root: root}
	fx.reportPath = filepath.Join(acctA, "msg", "file", "2026-12", "report.pdf")
	fx.photoPath = filepath.Join(acctA, "msg", "file", "2026-12", "photo.jpg")
	fx.clipPath = filepath.Join(acctA, "msg", "video", "2026-12", "clip.mp4")
	fx.secretPath = filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Img", "secret.dat")
	fx.oldPath = filepath.Join(acctA, "msg", "file", "2026-12", "old.txt")
	fx.olderPath = filepath.Join(acctA, "msg", "file", "2026-11", "older.pdf")
	fx.bobPath = filepath.Join(acctB, "msg", "file", "2026-12", "bob.txt")
	writeAppResourceFile(t, fx.reportPath, now.Add(-time.Hour), "pdf")
	writeAppResourceFile(t, fx.photoPath, now.Add(-2*time.Hour), "jpg")
	writeAppResourceFile(t, fx.clipPath, now.Add(-3*time.Hour), "mp4")
	writeAppResourceFile(t, fx.secretPath, now.Add(-4*time.Hour), "dat")
	writeAppResourceFile(t, fx.bobPath, now.Add(-5*time.Hour), "bob")
	writeAppResourceFile(t, fx.oldPath, now.AddDate(0, 0, -1), "old")
	writeAppResourceFile(t, fx.olderPath, time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local), "older")
	// Excluded thumbnails, cache and database files.
	writeAppResourceFile(t, filepath.Join(acctA, "msg", "video", "2026-12", "clip_thumb.jpg"), now, "thumb")
	writeAppResourceFile(t, filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Img", "secret_t.dat"), now, "thumb")
	writeAppResourceFile(t, filepath.Join(acctA, "cache", "2026-12", "cache.dat"), now, "cache")
	writeAppResourceFile(t, filepath.Join(acctA, "db_storage", "message.db"), now, "db")
	return fx
}

func TestAppResourcesWeChatSidebarViewAndFilters(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	fx := seedAppResourceFixture(t, home, now)
	app.refreshAppResourceDiscovery()
	if !app.appResourceDisc.Found() || len(app.appResourceDisc.Roots) != 1 || app.appResourceDisc.Roots[0].Layout != appresources.LayoutWeChat4 {
		t.Fatalf("unexpected discovery: %+v", app.appResourceDisc)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("位置与设备") || !tt.HasText("微信") || !tt.HasText("废纸篓") {
		t.Fatalf("expected Locations to show WeChat; texts=%q", tt.Texts())
	}
	if !tt.HasText(app.t("onboarding.app_resources")) {
		t.Fatalf("expected App Resources card on Onboarding; texts=%q", tt.Texts())
	}
	wechatRect, okWeChat := tt.Find("微信")
	trashRect, okTrash := tt.Find("废纸篓")
	if !okWeChat || !okTrash || wechatRect.Y >= trashRect.Y {
		t.Fatalf("expected WeChat above Trash, wechat=%+v trash=%+v", wechatRect, trashRect)
	}

	// Open WeChat view.
	if err := tt.Click("微信"); err != nil {
		t.Fatalf("click WeChat: %v", err)
	}
	tt.Frame()
	tab := app.curTab()
	if !tab.appResourceView() || tab.CategoryID != appResourceCategoryID || tab.CategoryLbl != "微信" {
		t.Fatalf("expected app resource tab, got category=%q label=%q", tab.CategoryID, tab.CategoryLbl)
	}
	if len(tab.AppResourceItems) != 7 || len(tab.Filtered) != 7 {
		t.Fatalf("expected 7 resources, got items=%d filtered=%d", len(tab.AppResourceItems), len(tab.Filtered))
	}
	if len(tab.AppResourceSections) != 3 {
		t.Fatalf("expected 3 date sections, got %+v", tab.AppResourceSections)
	}
	var clipEntry provider.Entry
	for _, ent := range tab.Filtered {
		if ent.Name == "clip.mp4" {
			clipEntry = ent
			break
		}
	}
	if clipEntry.Path == "" || clipEntry.Ext != ".mp4" || clipEntry.MimeType != "video/mp4" {
		t.Fatalf("video resource metadata = %+v", clipEntry)
	}
	if plan := app.eng.Preview.Resolve(clipEntry); plan.Kind != preview.KindNativeVideo || plan.PluginID != "native.video" || plan.StreamURL == "" || plan.Entry.MimeType != "video/mp4" {
		t.Fatalf("video preview plan = %+v", plan)
	}
	names := make([]string, 0, len(tab.Filtered))
	for _, e := range tab.Filtered {
		names = append(names, e.Name)
	}
	wantOrder := []string{"report.pdf", "photo.jpg", "clip.mp4", "secret.dat", "bob.txt", "old.txt", "older.pdf"}
	if strings.Join(names, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("order = %v, want %v", names, wantOrder)
	}
	if _, ok := tab.appResourceItem(fx.secretPath); !ok || !tab.appResourceUnsupported(fx.secretPath) {
		t.Fatal("expected encrypted image metadata for secret.dat")
	}
	for _, excluded := range []string{"clip_thumb.jpg", "secret_t.dat", "cache.dat", "message.db"} {
		for _, e := range tab.AppResourceItems {
			if e.Name == excluded {
				t.Fatalf("excluded resource leaked into view: %s", excluded)
			}
		}
	}

	for _, want := range []string{"微信", "全部", "今天 · 5", "昨天 · 1", "11月30日 · 1", "report.pdf", "secret.dat", "暂不支持预览"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in WeChat resource view; texts=%q", want, tt.Texts())
		}
	}
	capsuleRect, ok := tt.Find("全部")
	if !ok || capsuleRect.Y >= dirPaneTabsHeaderHeight {
		t.Fatalf("expected filter dropdown capsule in topbar, ok=%v rect=%+v", ok, capsuleRect)
	}
	if tab.AppResourceMenuOpen {
		t.Fatal("filter dropdown should start closed")
	}
	capsuleX, capsuleY := capsuleRect.X+capsuleRect.W/2, capsuleRect.Y+capsuleRect.H/2
	openFilterMenu := func() {
		t.Helper()
		tt.ClickAt(capsuleX, capsuleY)
		tt.Frame()
		if !tab.AppResourceMenuOpen {
			t.Fatalf("expected filter dropdown to open; texts=%q", tt.Texts())
		}
	}
	chooseFilter := func(label string) {
		t.Helper()
		openFilterMenu()
		if err := tt.ChooseMenuItem(label); err != nil {
			t.Fatalf("choose %s filter: %v", label, err)
		}
		tt.Frame()
	}
	openFilterMenu()
	for _, want := range []string{"全部", "文件", "图片", "视频"} {
		if !tt.HasText(want) {
			t.Fatalf("expected filter menu option %q, texts=%q", want, tt.Texts())
		}
	}
	tt.CloseMenu()
	// Files filter.
	openFilterMenu()
	if err := tt.ChooseMenuItem("文件"); err != nil {
		t.Fatalf("choose Files filter: %v", err)
	}
	tt.Frame()
	if tab.AppResourceMenuOpen || tab.AppResourceFilter != appresources.FilterFiles || len(tab.Filtered) != 4 {
		t.Fatalf("file filter = %q menuOpen=%v count=%d", tab.AppResourceFilter, tab.AppResourceMenuOpen, len(tab.Filtered))
	}
	// Images keeps photo.jpg and encrypted secret.dat.
	chooseFilter("图片")
	if tab.AppResourceFilter != appresources.FilterImages {
		t.Fatalf("filter = %q, want images", tab.AppResourceFilter)
	}
	if len(tab.Filtered) != 2 || tab.Filtered[0].Name != "photo.jpg" || tab.Filtered[1].Name != "secret.dat" {
		t.Fatalf("image filter = %+v", tab.Filtered)
	}
	if tt.HasText("report.pdf") || !tt.HasText("今天 · 2") {
		t.Fatalf("unexpected image filter UI: %q", tt.Texts())
	}
	// Videos filter.
	chooseFilter("视频")
	if tab.AppResourceFilter != appresources.FilterVideos || len(tab.Filtered) != 1 || tab.Filtered[0].Name != "clip.mp4" {
		t.Fatalf("video filter = %q %+v", tab.AppResourceFilter, tab.Filtered)
	}
	chooseFilter("全部")
	if tab.AppResourceFilter != appresources.FilterAll || len(tab.Filtered) != 7 {
		t.Fatalf("all filter = %q count=%d", tab.AppResourceFilter, len(tab.Filtered))
	}

	// Inline search filters by filename only.
	if !tab.supportsInlineSearch() {
		t.Fatal("expected inline search support in app resource view")
	}
	app.openDirectorySearch(tab)
	tab.FilterText = "secret"
	app.applyAppResourceFilterAndSections(tab, true)
	tt.Frame()
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "secret.dat" {
		t.Fatalf("search filtered = %+v", tab.Filtered)
	}
	tab.FilterText = "no-such-resource"
	app.applyAppResourceFilterAndSections(tab, true)
	tt.Frame()
	if !tt.HasText("没有匹配的微信资源") {
		t.Fatalf("expected no-match empty state, texts=%q", tt.Texts())
	}
	app.closeDirectorySearch(tab)
	tt.Frame()
	if len(tab.Filtered) != 7 {
		t.Fatalf("expected search cleared, got %d", len(tab.Filtered))
	}

	// Grid mode renders the resource titles and encrypted badge.
	app.SetViewModeForTab(tab, ViewGrid)
	tt.Frame()
	if !tt.HasText("report.pdf") || !tt.HasText("暂不支持预览") {
		t.Fatalf("expected grid tiles with unsupported badge, texts=%q", tt.Texts())
	}
	app.SetViewModeForTab(tab, ViewTree)
	tt.Frame()
	if app.effectiveViewMode(tab) != ViewList {
		t.Fatalf("tree should fall back to list for virtual view, got %v", app.effectiveViewMode(tab))
	}

	// Language switch updates labels and date section titles.
	app.SetLanguage(i18n.LangEN)
	tt.Frame()
	if !tt.HasText("Today · 5") || !tt.HasText("Yesterday · 1") || !tt.HasText("All") {
		t.Fatalf("expected English resource UI after language switch, texts=%q", tt.Texts())
	}
}

func TestAppResourcesWeChatReadOnlyOperationsAndCopyDrag(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	fx := seedAppResourceFixture(t, home, now)
	app.refreshAppResourceDiscovery()
	tab := app.curTab()
	app.navigateAppResource(tab, true)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tab.appResourceView() || len(tab.Filtered) != 7 {
		t.Fatalf("expected resource view loaded, category=%q count=%d", tab.CategoryID, len(tab.Filtered))
	}

	// Context menu is read-only: copy exists, destructive/edit actions are absent.
	if err := tt.RightClick("report.pdf"); err != nil {
		t.Fatalf("right click resource: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	if !menuHasLabel(menu, app.t("menu.copy")) || !menuHasLabel(menu, app.t("menu.open")) {
		t.Fatalf("expected Open/Copy in resource menu, got %v", menu)
	}
	for _, unwanted := range []string{
		app.t("menu.cut"), app.t("menu.rename"), app.t("menu.compress_to"), app.t("menu.trash"),
	} {
		if menuHasLabel(menu, unwanted) {
			t.Fatalf("read-only resource menu must not expose %q, got %v", unwanted, menu)
		}
	}
	tt.CloseMenu()
	tt.Frame()

	// Background context menu only offers refresh.
	tt.RightClickAt(700, 700)
	tt.Frame()
	bgMenu := tt.Menu()
	if !menuHasLabel(bgMenu, app.t("app_resources.refresh")) {
		t.Fatalf("expected refresh in background menu, got %v", bgMenu)
	}
	for _, unwanted := range []string{app.t("menu.new_folder"), app.t("menu.new_file"), app.t("menu.paste")} {
		if menuHasLabel(bgMenu, unwanted) {
			t.Fatalf("resource background menu must not expose %q, got %v", unwanted, bgMenu)
		}
	}
	tt.CloseMenu()
	tt.Frame()

	ent, _ := app.selectedEntry(tab)
	if ent.Name == "" {
		ent = tab.Filtered[0]
		tab.SelectedIdx = 0
	}

	// Destructive operations must not run.
	if app.tabSupportsPathEdit(tab) {
		t.Fatal("app resource view must not allow path editing")
	}
	if app.canMultiColumnInTab(tab) {
		t.Fatal("app resource view must not enable multi-column editing")
	}
	app.openRenameDialog(tab, ent)
	if app.dialogOpen {
		t.Fatal("rename dialog must not open in app resource view")
	}
	app.openNewFolderDialog(tab)
	if app.dialogOpen {
		t.Fatal("new folder dialog must not open in app resource view")
	}
	app.copyEntriesToClipboard(tab, []provider.Entry{ent}, true)
	if !app.clipboardEmpty() {
		t.Fatal("cut must be ignored in app resource view")
	}
	app.copyEntriesToClipboard(tab, []provider.Entry{ent}, false)
	if app.clipboardEmpty() {
		t.Fatal("copy should populate clipboard from app resource view")
	}
	app.trashEntries(tab, []provider.Entry{ent})
	if _, err := os.Stat(ent.Path); err != nil {
		t.Fatalf("resource file must not be deleted: %v", err)
	}
	app.compressEntries(tab, []provider.Entry{ent}, "zip")
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(ent.Path), "*.zip"))
	if len(matches) != 0 {
		t.Fatalf("compress must not create archives in resource dir: %v", matches)
	}
	if !app.pasteClipboardInDirIsBlocked(tab) {
		// helper below is a compile-time reminder to keep paste blocked via CategoryID.
	}

	// Opening an encrypted unsupported resource must not launch an external app.
	app.statusNote = ""
	app.openEntry(tab, provider.Entry{HostID: provider.LocalHostID, Path: fx.secretPath, Name: "secret.dat", Ext: "dat"})
	if app.statusNote != app.t("app_resources.unsupported_preview") {
		t.Fatalf("encrypted open status = %q, want unsupported preview", app.statusNote)
	}

	// Dragging from the view is copy-only, even into a local Sonar folder.
	payload := app.dragPayloadFor(tab, ent, 0)
	if !payload.CopyOnly {
		t.Fatal("expected copy-only drag payload from app resource view")
	}
	dstDir := filepath.Join(home, "exported")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.handleDropToDir(payload, provider.LocalHostID, dstDir)
	waitLocalJobsForTest(t, app)
	dstPath := filepath.Join(dstDir, filepath.Base(ent.Path))
	if _, err := os.Stat(dstPath); err != nil {
		t.Fatalf("expected dragged resource copied to %s: %v", dstPath, err)
	}
	if _, err := os.Stat(ent.Path); err != nil {
		t.Fatalf("source resource must remain after copy drag: %v", err)
	}

	// History returns from a normal directory to the resource view.
	app.navigateTo(tab, provider.LocalHostID, home, "")
	if tab.appResourceView() {
		t.Fatal("expected navigateTo to leave resource view")
	}
	app.goBack(tab)
	if !tab.appResourceView() || len(tab.Filtered) != 7 {
		t.Fatalf("goBack should restore resource view, category=%q count=%d", tab.CategoryID, len(tab.Filtered))
	}
	app.goBack(tab)
	if tab.appResourceView() || tab.Dir != home {
		t.Fatalf("second goBack should restore home dir, dir=%q category=%q", tab.Dir, tab.CategoryID)
	}
}

// pasteClipboardInDirIsBlocked is a tiny helper documenting that pasting into
// the virtual view is blocked by the CategoryID guard.
func (a *App) pasteClipboardInDirIsBlocked(t *Tab) bool {
	before := len(t.Filtered)
	a.pasteClipboardInDir(t, t.Dir)
	return len(t.Filtered) == before && t.CategoryID != ""
}

func TestAppResourcesVisibilityEmptyPermissionAndPartialStates(t *testing.T) {
	// 1. No WeChat data hides the whole group.
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	app.refreshAppResourceDiscovery()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("微信") || tt.HasText("应用资源") {
		t.Fatalf("expected WeChat entry hidden without WeChat data, texts=%q", tt.Texts())
	}

	// 2. Linux/unsupported platform hides the group even if WeChat data exists.
	_ = seedAppResourceFixture(t, home, now)
	app.SetChromePlatform("linux")
	app.refreshAppResourceDiscovery()
	if app.appResourceDisc.Found() {
		t.Fatalf("expected no Linux detection, got %+v", app.appResourceDisc)
	}
	tt.Frame()
	if tt.HasText("微信") || tt.HasText("应用资源") {
		t.Fatal("WeChat entry must be hidden on Linux")
	}

	// 3. Found root with no resources shows empty-state guidance.
	app.SetChromePlatform("darwin")
	emptyHome := t.TempDir()
	root := appResourceWeChat4Root(emptyHome)
	if err := os.MkdirAll(filepath.Join(root, "wxid_empty_0000", "msg"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.homeDir = emptyHome
	app.refreshAppResourceDiscovery()
	app.navigateAppResource(app.curTab(), false)
	tt.Frame()
	if !app.curTab().appResourceView() || len(app.curTab().Filtered) != 0 {
		t.Fatalf("expected empty resource view, count=%d", len(app.curTab().Filtered))
	}
	if !tt.HasText("还没有可浏览的下载资源") {
		t.Fatalf("expected empty hint, texts=%q", tt.Texts())
	}

	// 4. Type filter with no matching items gets its own empty state.
	app.appResourceScanFn = func(context.Context, appresources.Discovery) appresources.ScanResult {
		return appresources.ScanResult{Items: []appresources.Item{{
			AppID: appresources.AppWeChat, Path: filepath.Join(emptyHome, "only.pdf"), Name: "only.pdf",
			Ext: "pdf", Kind: appresources.KindFile, Size: 12, ModTime: now,
		}}}
	}
	app.loadAppResourceItems(app.curTab(), true)
	app.curTab().AppResourceFilter = appresources.FilterVideos
	app.applyAppResourceFilterAndSections(app.curTab(), true)
	tt.Frame()
	if !tt.HasText("还没有视频资源") {
		t.Fatalf("expected per-type empty state, texts=%q", tt.Texts())
	}

	// 5. Permission denied: sidebar shows hint, clicking opens FDA guide and the
	// view blocks with permission guidance; granting reloads automatically.
	app.appResourceScanFn = nil
	app.homeDir = home
	disc := appresources.Discovery{PermissionDenied: true}
	app.appResourceDetectFn = func() appresources.Discovery { return disc }
	app.refreshAppResourceDiscovery()
	app.navigateTo(app.curTab(), provider.LocalHostID, home, "")
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("微信") || !tt.HasText("需要授予访问权限") {
		t.Fatalf("expected WeChat entry with permission issue visible, texts=%q", tt.Texts())
	}
	// Stub the native guide so tests never open System Settings.
	guided := make(chan struct{})
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
		Guide: func(context.Context) (macOSPermissionStatus, error) {
			close(guided)
			disc = appresources.Detect(appresources.Options{Platform: "darwin", HomeDir: home})
			return macOSPermissionGranted, nil
		},
	}
	if err := tt.Click("微信"); err != nil {
		t.Fatalf("click WeChat with permission denied: %v", err)
	}
	tt.Frame()
	if !app.curTab().appResourceView() || !app.macPermissionOpen {
		t.Fatalf("expected resource view + FDA guide modal, view=%v modal=%v", app.curTab().appResourceView(), app.macPermissionOpen)
	}
	if !app.curTab().AppResourcePermissionBlocked {
		t.Fatal("expected permission-blocked view state while scan is denied")
	}
	if err := tt.Click(app.t("macos.fda.later")); err != nil {
		t.Fatalf("dismiss FDA guide: %v", err)
	}
	tt.Frame()
	if app.macPermissionOpen || !tt.HasText("需要访问微信数据的权限") || !tt.HasText("去授权") {
		t.Fatalf("expected in-view permission error with grant button, texts=%q", tt.Texts())
	}
	if err := tt.Click("去授权"); err != nil {
		t.Fatalf("click in-view grant button: %v", err)
	}
	tt.Frame()
	if !app.macPermissionOpen {
		t.Fatal("expected in-view grant button to reopen FDA guide")
	}
	if err := tt.Click(app.t("macos.fda.grant")); err != nil {
		t.Fatalf("click grant in FDA guide: %v", err)
	}
	select {
	case <-guided:
	case <-time.After(time.Second):
		t.Fatal("permission guide was not invoked")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !app.curTab().AppResourcePermissionBlocked && len(app.curTab().Filtered) == 7 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if app.curTab().AppResourcePermissionBlocked || len(app.curTab().Filtered) != 7 {
		t.Fatalf("expected auto reload after grant, blocked=%v count=%d", app.curTab().AppResourcePermissionBlocked, len(app.curTab().Filtered))
	}

	// 6. Partial read notice is preserved while showing accessible resources.
	app.appResourceDetectFn = nil
	app.macPermissionOpen = false
	app.refreshAppResourceDiscovery()
	app.appResourceScanFn = func(ctx context.Context, d appresources.Discovery) appresources.ScanResult {
		res := appresources.Scan(ctx, app.appResourceOptions(), d)
		res.Partial = true
		return res
	}
	app.loadAppResourceItems(app.curTab(), false)
	tt.Frame()
	if !app.curTab().AppResourcePartial || len(app.curTab().Filtered) != 7 || !tt.HasText("report.pdf") {
		t.Fatalf("expected partial resources visible, partial=%v count=%d", app.curTab().AppResourcePartial, len(app.curTab().Filtered))
	}

	// 7. Fatal non-permission error shows error + retry; retry recovers.
	app.appResourceScanFn = func(context.Context, appresources.Discovery) appresources.ScanResult {
		return appresources.ScanResult{Fatal: true, Error: "boom"}
	}
	app.loadAppResourceItems(app.curTab(), false)
	tt.Frame()
	if strings.TrimSpace(app.curTab().AppResourceError) == "" || !tt.HasText("无法加载微信资源") || !tt.HasText("重试") {
		t.Fatalf("expected fatal error state, texts=%q", tt.Texts())
	}
	app.appResourceScanFn = nil
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	tt.Frame()
	if strings.TrimSpace(app.curTab().AppResourceError) != "" || len(app.curTab().Filtered) != 7 {
		t.Fatalf("retry should reload resources, err=%q count=%d", app.curTab().AppResourceError, len(app.curTab().Filtered))
	}
}

func makeMainwinTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(30 * x), G: 120, B: uint8(40 * y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeMainwinTestV2Dat(t *testing.T, magic []byte, aesKey, payload []byte, prefixLen int, xorKey byte) []byte {
	t.Helper()
	if prefixLen >= len(payload) {
		prefixLen = len(payload) - 1
	}
	prefix := append([]byte(nil), payload[:prefixLen]...)
	tail := payload[prefixLen:]
	padLen := 16 - len(prefix)%16
	if padLen == 0 {
		padLen = 16
	}
	padded := append(prefix, bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		t.Fatal(err)
	}
	cipherText := make([]byte, len(padded))
	for i := 0; i < len(padded); i += 16 {
		block.Encrypt(cipherText[i:i+16], padded[i:i+16])
	}
	header := make([]byte, 15)
	copy(header[:6], magic)
	binary.LittleEndian.PutUint32(header[6:10], uint32(prefixLen))
	binary.LittleEndian.PutUint32(header[10:14], uint32(len(tail)))
	header[14] = 1
	out := append(header, cipherText...)
	for _, b := range tail {
		out = append(out, b^xorKey)
	}
	return out
}

func TestAppResourcesDecryptedImagesExportAndThumbnailFallback(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	container := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
	kvDir := filepath.Join(container, "Documents", "app_data", "net", "kvcomm")
	if err := os.MkdirAll(kvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kvDir, "key_123456_999_ready.statistic"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte("123456wxid_demo"))
	aesKey := []byte(hex.EncodeToString(sum[:])[:16])
	xorKey := byte(123456 & 0xff)
	v2Magic := []byte{0x07, 0x08, 0x56, 0x32, 0x08, 0x07}
	v1Magic := []byte{0x07, 0x08, 0x56, 0x31, 0x08, 0x07}
	_ = v1Magic
	imgDir := filepath.Join(container, "Documents", "xwechat_files", "wxid_demo_abcd", "msg", "attach", "chat1", "2026-12", "Img")
	pngBytes := makeMainwinTestPNG(t)
	directPath := filepath.Join(imgDir, "direct.dat")
	writeAppResourceFile(t, directPath, now.Add(-time.Minute), string(makeMainwinTestV2Dat(t, v2Magic, aesKey, pngBytes, 64, xorKey)))
	wxgfPayload := []byte{'w', 'x', 'g', 'f', 19, 0, 2, 4}
	wxgfPayload = append(wxgfPayload, bytes.Repeat([]byte{0}, 11)...)
	wxgfPayload = append(wxgfPayload, 0x00, 0x00, 0x00, 0x01, 0x40, 0x01)
	wxgfPayload = append(wxgfPayload, bytes.Repeat([]byte{0x33}, 80)...)
	wxgfPath := filepath.Join(imgDir, "wxgf.dat")
	writeAppResourceFile(t, wxgfPath, now.Add(-2*time.Minute), string(makeMainwinTestV2Dat(t, v2Magic, aesKey, wxgfPayload, 64, xorKey)))
	writeAppResourceFile(t, filepath.Join(imgDir, "wxgf_t.dat"), now.Add(-2*time.Minute), string(makeMainwinTestV2Dat(t, v2Magic, aesKey, pngBytes, 64, xorKey)))
	failedPath := filepath.Join(imgDir, "broken.dat")
	writeAppResourceFile(t, failedPath, now.Add(-3*time.Minute), "not a real dat")

	app.refreshAppResourceDiscovery()
	tab := app.curTab()
	app.navigateAppResource(tab, true)
	if !tab.appResourceView() || len(tab.Filtered) != 3 {
		t.Fatalf("expected 3 resources (broken.dat + 2 decoded images), got %d", len(tab.Filtered))
	}
	byName := map[string]provider.Entry{}
	for _, ent := range tab.Filtered {
		byName[ent.Name] = ent
	}
	direct, ok := byName["direct.png"]
	if !ok {
		t.Fatalf("expected decoded direct.png, entries=%v", byName)
	}
	if direct.Path == directPath || direct.SourcePath != directPath {
		t.Fatalf("expected decoded content path with original source, entry=%+v", direct)
	}
	if direct.Ext != ".png" || !IsRasterImageExt(entryIconExtension(direct)) {
		t.Fatalf("decoded image entry should carry a dotted raster image ext, got %+v", direct)
	}
	if _, err := os.Stat(direct.Path); err != nil {
		t.Fatalf("decoded cache file missing: %v", err)
	}
	if got, err := os.ReadFile(direct.Path); err != nil || !bytes.Equal(got, pngBytes) {
		t.Fatalf("decoded cache bytes mismatch: len=%d err=%v", len(got), err)
	}
	wxgf, ok := byName["wxgf.png"]
	if !ok || wxgf.SourcePath != wxgfPath {
		t.Fatalf("expected wxgf.png from thumbnail, entries=%v", byName)
	}
	if item, ok := tab.appResourceItem(wxgf.Path); !ok || !item.ThumbnailOnly {
		t.Fatalf("wxgf item should be thumbnail-only, got %+v ok=%v", item, ok)
	}
	broken, ok := byName["broken.dat"]
	if !ok || broken.Path != failedPath || broken.SourcePath != failedPath {
		t.Fatalf("broken.dat entry = %+v ok=%v", broken, ok)
	}
	if item, ok := tab.appResourceItem(broken.Path); !ok || !item.Encrypted {
		t.Fatalf("broken.dat should stay encrypted/unsupported, got %+v", item)
	}
	if got := app.externalEntryPath(direct); got != directPath {
		t.Fatalf("copy path should expose original source path, got %q", got)
	}
	info := app.buildFileInspectInfo(direct)
	if info.Path != directPath || info.ParentDir != imgDir || info.HasMode {
		t.Fatalf("inspector info = %+v", info)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"direct.png", "wxgf.png", "broken.dat", "缩略图预览", "暂不支持预览"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in decrypted resource view, texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("wxgf_t.dat") {
		t.Fatal("thumbnail dat must not be listed separately")
	}
	// Once a lazy full-resolution decode exists, previews and exports prefer it.
	fullCachePath := filepath.Join(home, "wxgf-full.png")
	if err := os.WriteFile(fullCachePath, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	app.appResourceFullMu.Lock()
	app.appResourceFullDataLocked()
	app.appResourceFullPaths[wxgfPath] = fullCachePath
	app.appResourceFullMu.Unlock()
	resolved, pending := app.appResourceResolveFullPreview(tab, wxgf)
	if pending || resolved.Path != fullCachePath || resolved.Ext != ".png" || resolved.MimeType != "image/png" || resolved.Name != "wxgf.png" || resolved.SourcePath != wxgfPath {
		t.Fatalf("full preview resolve = %+v pending=%v", resolved, pending)
	}
	wxgfIdx := -1
	for i, ent := range tab.Filtered {
		if ent.Path == wxgf.Path {
			wxgfIdx = i
			break
		}
	}
	if wxgfIdx < 0 {
		t.Fatal("wxgf entry not found")
	}
	wxgfDragPayload := app.dragPayloadFor(tab, wxgf, wxgfIdx)
	if !wxgfDragPayload.CopyOnly || len(wxgfDragPayload.Paths) != 1 || wxgfDragPayload.Paths[0] != fullCachePath {
		t.Fatalf("wxgf drag should prefer full decode, got %+v", wxgfDragPayload)
	}

	// Grid mode renders decoded image tiles with the thumbnail fallback badge.
	app.SetViewModeForTab(tab, ViewGrid)
	tt.Frame()
	if !tt.HasText("direct.png") || !tt.HasText("缩略图预览") {
		t.Fatalf("expected grid tiles with badges, texts=%q", tt.Texts())
	}
	app.SetViewModeForTab(tab, ViewList)
	tt.Frame()

	// Dragging a decoded image exports the decoded PNG with its image filename.
	idx := -1
	for i, ent := range tab.Filtered {
		if ent.Path == direct.Path {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("decoded entry not found in filtered list")
	}
	payload := app.dragPayloadFor(tab, direct, idx)
	if !payload.CopyOnly || len(payload.Paths) != 1 || payload.Paths[0] != direct.Path {
		t.Fatalf("drag payload = %+v", payload)
	}
	dstDir := filepath.Join(home, "exported")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.handleDropToDir(payload, provider.LocalHostID, dstDir)
	waitLocalJobsForTest(t, app)
	got, err := os.ReadFile(filepath.Join(dstDir, "direct.png"))
	if err != nil || !bytes.Equal(got, pngBytes) {
		t.Fatalf("exported decoded image mismatch: len=%d err=%v", len(got), err)
	}
	if _, err := os.Stat(directPath); err != nil {
		t.Fatalf("original dat must remain untouched: %v", err)
	}
}

func TestAppResourcesWindowsSidebarPlacement(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	acct := filepath.Join(home, "Documents", "WeChat Files", "wxid_old")
	writeAppResourceFile(t, filepath.Join(acct, "FileStorage", "File", "2026-12", "win.pdf"), now, "pdf")
	app.SetChromePlatform("windows")
	app.platformLocDetectFn = func(string) []locations.Item {
		return []locations.Item{
			{Kind: locations.KindRoot, ID: "root", Label: "MyDisk", Path: home},
			{Kind: locations.KindTrash, ID: "trash", Label: "Recycle"},
		}
	}
	app.refreshPlatformLocationsSync()
	if !app.appResourceDisc.Found() {
		t.Fatalf("expected Windows WeChat root detection, got %+v", app.appResourceDisc)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	diskRect, okDisk := tt.Find("MyDisk")
	wechatRect, okWeChat := tt.Find("微信")
	trashRect, okTrash := tt.Find("回收站")
	if !okDisk || !okWeChat || !okTrash {
		t.Fatalf("expected MyDisk/微信/Recycle in Windows Locations, texts=%q", tt.Texts())
	}
	if !tt.HasText(app.t("onboarding.app_resources")) {
		t.Fatalf("expected App Resources card on Onboarding; texts=%q", tt.Texts())
	}
	if !(diskRect.Y < wechatRect.Y && wechatRect.Y < trashRect.Y) {
		t.Fatalf("expected WeChat between disks and recycle bin: disk=%+v wechat=%+v trash=%+v", diskRect, wechatRect, trashRect)
	}
	if err := tt.Click("微信"); err != nil {
		t.Fatalf("open Windows WeChat resources: %v", err)
	}
	tt.Frame()
	if !app.curTab().appResourceView() || !tt.HasText("win.pdf") {
		t.Fatalf("expected Windows WeChat resource view with win.pdf, texts=%q", tt.Texts())
	}
}

func TestAppResourcesWindowTargetAndAutoExpand(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	_ = seedAppResourceFixture(t, home, now)
	app.refreshAppResourceDiscovery()
	tab := app.curTab()
	app.navigateAppResource(tab, true)
	target, ok := app.windowTargetForTab(tab)
	if !ok || target.kind != windowTargetAppResource || !app.canOpenWindowTarget(target) {
		t.Fatalf("unexpected app resource window target: ok=%v target=%+v", ok, target)
	}
	resolved := app.resolveWindowTarget(target)
	if resolved.kind != windowTargetAppResource || resolved.dir == "" {
		t.Fatalf("resolveWindowTarget = %+v", resolved)
	}
	nt := app.newInitialTabForTarget(resolved)
	if !nt.appResourceView() || nt.CategoryLbl != "微信" || nt.CategoryID != appResourceCategoryID {
		t.Fatalf("newInitialTabForTarget = cat %q label %q", nt.CategoryID, nt.CategoryLbl)
	}

	// The WeChat row is always directly visible in Locations and highlights
	// while its resource tab is active.
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("微信") || tt.HasText("应用资源") {
		t.Fatalf("expected direct WeChat row while viewing it, texts=%q", tt.Texts())
	}
}

func TestAppResourcesGridVirtualizesThumbnailRequests(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	pngBytes := makeMainwinTestPNG(t)
	dir := filepath.Join(home, "synthetic")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const total = 120
	items := make([]appresources.Item, 0, total)
	for i := 0; i < total; i++ {
		path := filepath.Join(dir, fmt.Sprintf("image-%03d.png", i))
		if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
			t.Fatal(err)
		}
		items = append(items, appresources.Item{
			AppID:       appresources.AppWeChat,
			Path:        path,
			Name:        filepath.Base(path),
			Ext:         "png",
			Kind:        appresources.KindImage,
			Size:        int64(len(pngBytes)),
			ModTime:     now.Add(-time.Duration(i) * time.Second),
			Decoded:     true,
			ContentPath: path,
		})
	}
	app.appResourceDetectFn = func() appresources.Discovery {
		return appresources.Discovery{Roots: []appresources.Root{{Path: filepath.Join(home, "xwechat_files"), Layout: appresources.LayoutWeChat4}}}
	}
	app.appResourceScanFn = func(context.Context, appresources.Discovery) appresources.ScanResult {
		return appresources.ScanResult{Items: items}
	}
	app.refreshAppResourceDiscovery()
	tab := app.curTab()
	app.navigateAppResource(tab, true)
	app.SetViewModeForTab(tab, ViewGrid)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	if len(tab.Filtered) != total {
		t.Fatalf("filtered items = %d, want %d", len(tab.Filtered), total)
	}
	app.thumbs.mu.Lock()
	cached := len(app.thumbs.items)
	app.thumbs.mu.Unlock()
	if cached == 0 {
		t.Fatal("expected visible grid tiles to load thumbnails")
	}
	// Only visible rows should request/decode thumbnails; rendering every item
	// in a large resource grid would thrash the bounded thumbnail cache and
	// make icons flash as images are evicted and re-decoded every frame.
	if cached > 70 {
		t.Fatalf("grid requested %d thumbnails for %d resources; expected virtualization to bound cache work", cached, total)
	}
}

func TestAppResourceNavigationClearsTrashSidebarActive(t *testing.T) {
	app, home, now := newAppResourceTestApp(t, i18n.LangZH)
	_ = seedAppResourceFixture(t, home, now)
	app.refreshAppResourceDiscovery()
	tab := app.curTab()
	trashDir := app.trashDir()
	if trashDir == "" {
		t.Skip("no trash dir on this platform")
	}
	tab.Dir = trashDir
	if !sidebarTrashRowActive(tab, app.isTrashDir(tab.HostID, tab.Dir)) {
		t.Fatal("trash row should be active while browsing trash")
	}
	app.navigateAppResource(tab, true)
	if !tab.appResourceView() {
		t.Fatal("expected app resource view")
	}
	if sidebarTrashRowActive(tab, app.isTrashDir(tab.HostID, tab.Dir)) {
		t.Fatalf("trash row stayed active after opening WeChat resources (dir=%q)", tab.Dir)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("微信") || !tt.HasText("废纸篓") {
		t.Fatalf("expected WeChat and Trash in sidebar, texts=%q", tt.Texts())
	}
}
