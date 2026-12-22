package mainwin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func newDefaultAppsTestApp(t *testing.T, lang, startDir string) (*App, *engine.Engine) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{startDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(eng, startDir)
	app.persistCfg = false
	return app, eng
}

func TestSettingsDefaultAppsAndAppPickerFlow(t *testing.T) {
	root := t.TempDir()
	app, eng := newDefaultAppsTestApp(t, i18n.LangZH, root)
	defer app.Close()
	defer eng.Close()

	app.installedAppsFn = func() ([]mygo.InstalledApp, error) {
		return []mygo.InstalledApp{
			{Name: "Preview", ID: "com.apple.Preview", Path: "/Applications/Preview.app"},
			{Name: "Visual Studio Code", ID: "com.microsoft.VSCode", Path: "/Applications/Visual Studio Code.app"},
			{Name: "Google Chrome", ID: "com.google.Chrome", Path: "/Applications/Google Chrome.app"},
		}, nil
	}

	app.OpenSettingsModal(SettingsTabShortcuts)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Verify "默认应用" tab exists and navigates to the new page.
	if err := tt.Click("默认应用"); err != nil {
		t.Fatalf("click 默认应用 nav failed: %v", err)
	}
	tt.Frame()
	if app.settingsTab != SettingsTabDefaultApps {
		t.Fatalf("settingsTab = %q, want %q", app.settingsTab, SettingsTabDefaultApps)
	}
	if !tt.HasText("Dev Mode 快捷打开") || !tt.HasText("文件默认打开应用") {
		t.Fatalf("expected Default Apps settings sections to render")
	}
	for _, want := range []string{"图片", "Word 文档", "PPT", "Excel", "代码文件", "音频", "视频", "网页"} {
		if !tt.HasText(want) {
			t.Fatalf("missing category label %q in Default Apps settings", want)
		}
	}

	// Switch Git quick open setting: VSCode (default) -> Zed -> 关闭
	if app.GitQuickOpenApp() != config.GitQuickOpenVSCode {
		t.Fatalf("expected initial GitQuickOpenApp=vscode, got %q", app.GitQuickOpenApp())
	}
	if err := tt.Click("Zed"); err != nil {
		t.Fatalf("click Zed failed: %v", err)
	}
	tt.Frame()
	if app.GitQuickOpenApp() != config.GitQuickOpenZed {
		t.Fatalf("expected GitQuickOpenApp=zed, got %q", app.GitQuickOpenApp())
	}
	clickAccessRole(t, tt, ui.RoleRadio, "关闭")
	if app.GitQuickOpenApp() != config.GitQuickOpenOff {
		t.Fatalf("expected GitQuickOpenApp=off, got %q", app.GitQuickOpenApp())
	}

	// Open dropdown for the first category ("图片", initially "跟随系统") and pick "从应用中选择…".
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("click 跟随系统 dropdown failed: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if err := tt.Click("从应用中选择…"); err != nil {
		t.Fatalf("click 从应用中选择… failed: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if !app.appPickerOpen || app.appPickerCategory != config.DefaultAppCategoryImage {
		t.Fatalf("expected app picker open for image, got open=%v cat=%q", app.appPickerOpen, app.appPickerCategory)
	}
	if !tt.HasText("Preview") || !tt.HasText("Google Chrome") {
		t.Fatalf("expected installed apps in picker modal")
	}

	// Search filters apps and clicking selects immediately and closes the modal.
	app.appPickerQuery = "prev"
	tt.Frame()
	if tt.HasText("Google Chrome") {
		t.Fatalf("expected search query to filter out Google Chrome")
	}
	if err := tt.Click("Preview"); err != nil {
		t.Fatalf("click Preview in picker failed: %v", err)
	}
	tt.Frame()
	if app.appPickerOpen {
		t.Fatalf("expected app picker to close after selecting an app")
	}
	gotImg := app.DefaultAppForCategory(config.DefaultAppCategoryImage)
	if gotImg.Name != "Preview" || gotImg.ID != "com.apple.Preview" {
		t.Fatalf("unexpected configured image app: %+v", gotImg)
	}
	if !tt.HasText("Preview") {
		t.Fatalf("expected dropdown trigger to show selected app Preview")
	}

	// Test "Browse Other App…" fallback in picker.
	app.pickAppFileFn = func() (string, error) {
		return "/Applications/Pixelmator Pro.app", nil
	}
	app.openAppPickerModal(config.DefaultAppCategoryImage)
	tt.Frame()
	if err := tt.Click("浏览其他应用…"); err != nil {
		t.Fatalf("click 浏览其他应用… failed: %v", err)
	}
	tt.Frame()
	if app.appPickerOpen {
		t.Fatalf("expected app picker to close after browse selection")
	}
	gotImg = app.DefaultAppForCategory(config.DefaultAppCategoryImage)
	if gotImg.Name != "Pixelmator Pro" || gotImg.Path != "/Applications/Pixelmator Pro.app" {
		t.Fatalf("unexpected browsed image app: %+v", gotImg)
	}

	// Reset back to "跟随系统".
	if err := tt.Click("Pixelmator Pro"); err != nil {
		t.Fatalf("click Pixelmator Pro dropdown failed: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("click 跟随系统 option failed: %v", err)
	}
	tt.Frame()
	if app.DefaultAppForCategory(config.DefaultAppCategoryImage).IsConfigured() {
		t.Fatalf("expected image app reset to system default")
	}
}

func TestGitQuickOpenButtonVisibilityAndAction(t *testing.T) {
	root := t.TempDir()
	gitRepo := filepath.Join(root, "my-repo")
	plainDir := filepath.Join(root, "plain-dir")
	if err := os.MkdirAll(filepath.Join(gitRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(plainDir, 0o755); err != nil {
		t.Fatal(err)
	}

	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, gitRepo)
	defer app.Close()
	defer eng.Close()

	var openedDir, openedEditor string
	app.openDirInEditorFn = func(dir, editor string) error {
		openedDir = dir
		openedEditor = editor
		return nil
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !app.curTab().IsGitRepo || !app.isGitProjectMode(app.curTab()) {
		t.Fatalf("expected gitRepo to be in Dev Mode")
	}
	// In Dev Mode the quick-open action moved from the More menu to a top-bar button.
	openFeatureMoreMenu(t, tt, app)
	if menu := tt.Menu(); menuHasItem(menu, "Open in VS Code") {
		t.Fatalf("expected Open in VS Code removed from the more menu in Dev Mode, got %v", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	vscodeLabel := app.tf("pane.open_git_editor_tip", "VS Code")
	btn, ok := tt.AccessByRole(ui.RoleButton, vscodeLabel)
	if !ok {
		t.Fatalf("expected Open in VS Code top-bar button")
	}
	tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	tt.Frame()
	if openedDir != gitRepo || openedEditor != config.GitQuickOpenVSCode {
		t.Fatalf("opened (%q, %q), want (%q, %q)", openedDir, openedEditor, gitRepo, config.GitQuickOpenVSCode)
	}

	// Switch preference to Zed.
	app.SetGitQuickOpenApp(config.GitQuickOpenZed)
	tt.Frame()
	zedLabel := app.tf("pane.open_git_editor_tip", "Zed")
	btn, ok = tt.AccessByRole(ui.RoleButton, zedLabel)
	if !ok {
		t.Fatalf("expected Open in Zed top-bar button")
	}
	tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	tt.Frame()
	if openedDir != gitRepo || openedEditor != config.GitQuickOpenZed {
		t.Fatalf("opened (%q, %q), want (%q, %q)", openedDir, openedEditor, gitRepo, config.GitQuickOpenZed)
	}

	// Editor launch failure surfaces statusNote.
	app.openDirInEditorFn = func(dir, editor string) error {
		return errors.New("Zed not found")
	}
	btn, _ = tt.AccessByRole(ui.RoleButton, zedLabel)
	tt.ClickAt(btn.Bounds.X+btn.Bounds.W/2, btn.Bounds.Y+btn.Bounds.H/2)
	tt.Frame()
	if app.statusNote == "" {
		t.Fatalf("expected statusNote when editor launch fails")
	}

	// Turning setting Off hides the button.
	app.statusNote = ""
	app.SetGitQuickOpenApp(config.GitQuickOpenOff)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, zedLabel); ok {
		t.Fatalf("expected quick-open button hidden when set to off")
	}

	// Non-git directory hides the button even when setting is VSCode.
	app.SetGitQuickOpenApp(config.GitQuickOpenVSCode)
	app.navigateTo(app.curTab(), provider.LocalHostID, plainDir, "")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, vscodeLabel); ok {
		t.Fatalf("expected VSCode button hidden in non-git directory")
	}
}

func TestDefaultAppRoutingFallbackAndPreviewTooltip(t *testing.T) {
	root := t.TempDir()
	imgPath := filepath.Join(root, "photo.png")
	pdfPath := filepath.Join(root, "doc.pdf")
	if err := os.WriteFile(imgPath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, root)
	defer app.Close()
	defer eng.Close()

	app.SetDefaultAppForCategory(config.DefaultAppCategoryImage, config.DefaultAppConfig{
		Name: "Preview",
		ID:   "com.apple.Preview",
		Path: "/Applications/Preview.app",
	})
	app.SetDefaultAppForCategory(config.DefaultAppCategoryWeb, config.DefaultAppConfig{
		Name: "Arc",
		ID:   "company.thebrowser.Browser",
		Path: "/Applications/Arc.app",
	})

	var appOpened []string
	var osOpened []string
	var extURLOpened []string
	var failApp bool
	app.openTargetWithAppFn = func(target string, cfgApp config.DefaultAppConfig) error {
		if failApp {
			return errors.New("missing")
		}
		appOpened = append(appOpened, cfgApp.Name+":"+target)
		return nil
	}
	app.openPathFn = func(path string) error {
		osOpened = append(osOpened, path)
		return nil
	}
	app.openExternalURLFn = func(rawURL string) error {
		extURLOpened = append(extURLOpened, rawURL)
		return nil
	}

	imgEnt := provider.Entry{HostID: provider.LocalHostID, Path: imgPath, Name: "photo.png"}
	pdfEnt := provider.Entry{HostID: provider.LocalHostID, Path: pdfPath, Name: "doc.pdf"}

	// Preview toolbar tooltip reflects configured app for photo.png and system default for doc.pdf.
	if got := app.previewOpenExternalLabel(imgEnt); got != "Open in Preview" {
		t.Fatalf("previewOpenExternalLabel(img) = %q, want %q", got, "Open in Preview")
	}
	if got := app.previewOpenExternalLabel(pdfEnt); got != "Open in default app" {
		t.Fatalf("previewOpenExternalLabel(pdf) = %q, want %q", got, "Open in default app")
	}

	// Opening photo.png routes through configured Preview app; doc.pdf routes through OS default.
	app.openLocalEntryWithOS(imgEnt)
	app.openLocalEntryWithOS(pdfEnt)
	if len(appOpened) != 1 || appOpened[0] != "Preview:"+imgPath {
		t.Fatalf("appOpened = %v, want [Preview:%s]", appOpened, imgPath)
	}
	if len(osOpened) != 1 || osOpened[0] != pdfPath {
		t.Fatalf("osOpened = %v, want [%s]", osOpened, pdfPath)
	}

	// External https URL routes through configured web browser.
	app.openExternalURL("https://example.com")
	if len(appOpened) != 2 || appOpened[1] != "Arc:https://example.com" {
		t.Fatalf("appOpened = %v, want Arc:https://example.com", appOpened)
	}

	// Configured app failure falls back to OS default and sets statusNote.
	failApp = true
	app.statusNote = ""
	app.openLocalEntryWithOS(imgEnt)
	if len(osOpened) != 2 || osOpened[1] != imgPath {
		t.Fatalf("expected fallback to openPathFn for %s, got %v", imgPath, osOpened)
	}
	if app.statusNote == "" {
		t.Fatalf("expected statusNote on default app fallback")
	}

	app.statusNote = ""
	app.openExternalURL("https://example.com")
	if len(extURLOpened) != 1 || extURLOpened[0] != "https://example.com" {
		t.Fatalf("expected fallback to openExternalURLFn, got %v", extURLOpened)
	}
	if app.statusNote == "" {
		t.Fatalf("expected statusNote on external URL fallback")
	}
}

func TestFileAndFolderContextMenuOpenWithAndLabels(t *testing.T) {
	root := t.TempDir()
	imgPath := filepath.Join(root, "photo.png")
	pdfPath := filepath.Join(root, "manual.pdf")
	dirPath := filepath.Join(root, "docs")
	if err := os.WriteFile(imgPath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}

	app, eng := newDefaultAppsTestApp(t, i18n.LangZH, root)
	defer app.Close()
	defer eng.Close()

	// Verify Finder tag menu labels in both ZH and EN.
	if got := app.t("menu.finder_tags"); got != "设置 Finder 标签" {
		t.Fatalf("ZH menu.finder_tags = %q, want 设置 Finder 标签", got)
	}
	if got := app.tf("menu.finder_tags_n", 2); got != "设置 2 项的 Finder 标签" {
		t.Fatalf("ZH menu.finder_tags_n = %q", got)
	}
	enBundle := i18n.New(i18n.LangEN)
	if got := enBundle.T("menu.finder_tags"); got != "Set Finder Tags" {
		t.Fatalf("EN menu.finder_tags = %q, want Set Finder Tags", got)
	}
	if got := enBundle.Tf("menu.finder_tags_n", 2); got != "Set Finder Tags for 2 Items" {
		t.Fatalf("EN menu.finder_tags_n = %q", got)
	}

	app.SetChromePlatform("darwin")
	eng.Config.TerminalCmd = "true"
	app.recommendedAppsFn = func(path string) []fileops.RecommendedApp {
		return []fileops.RecommendedApp{
			{Name: "Preview", ID: "com.apple.Preview", Path: "/Applications/Preview.app"},
			{Name: "Photoshop", ID: "com.adobe.Photoshop", Path: "/Applications/Photoshop.app"},
		}
	}
	app.installedAppsFn = func() ([]mygo.InstalledApp, error) {
		return []mygo.InstalledApp{
			{Name: "Preview", ID: "com.apple.Preview", Path: "/Applications/Preview.app"},
			{Name: "Pixelmator", ID: "com.pixelmator", Path: "/Applications/Pixelmator.app"},
		}, nil
	}

	var openedApps []string
	var openedURLs []string
	app.openTargetWithAppFn = func(target string, cfgApp config.DefaultAppConfig) error {
		openedApps = append(openedApps, cfgApp.Name+":"+target)
		return nil
	}
	app.openExternalURLFn = func(rawURL string) error {
		openedURLs = append(openedURLs, rawURL)
		return nil
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	termLabel, _ := app.terminalMenuLabelAndIcon()

	// 1. Folder right-click keeps open destinations in the "打开到" submenu and has no "打开方式".
	if err := tt.RightClick("docs"); err != nil {
		t.Fatalf("right click docs folder failed: %v", err)
	}
	tt.Frame()
	folderMenu := tt.Menu()
	if !menuHasLabel(folderMenu, "打开到") || !menuHasLabel(folderMenu, "更多") {
		t.Fatalf("expected folder menu to include 打开到 and 更多 submenus, got %v", folderMenu)
	}
	if menuHasLabel(folderMenu, "打开方式") {
		t.Fatalf("folder menu must not expose 打开方式, got %v", folderMenu)
	}
	if menuHasLabel(folderMenu, "在新标签页中打开") || menuHasLabel(folderMenu, termLabel) {
		t.Fatalf("folder menu must keep open destinations in 打开到 submenu, got %v", folderMenu)
	}
	if err := tt.ChooseMenuItem("打开到", termLabel); err != nil {
		t.Fatalf("expected folder 打开到 submenu to keep terminal item: %v", err)
	}
	tt.Frame()

	// 2. File right-click removes "在新标签页中打开" & "在终端中打开", adds "打开方式" below "打开".
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatalf("right click photo.png failed: %v", err)
	}
	tt.Frame()
	fileMenu := tt.Menu()
	if menuHasLabel(fileMenu, "在新标签页中打开") || menuHasLabel(fileMenu, termLabel) {
		t.Fatalf("file menu must not contain 新标签页 or 终端, got %v", fileMenu)
	}
	openIdx, openWithIdx := -1, -1
	openToIdx := -1
	for i, lbl := range fileMenu {
		if lbl == "打开" {
			openIdx = i
		}
		if lbl == "打开方式" {
			openWithIdx = i
		}
		if lbl == "打开到" {
			openToIdx = i
		}
	}
	if openIdx < 0 || openWithIdx != openIdx+1 {
		t.Fatalf("expected 打开方式 right below 打开, got openIdx=%d openWithIdx=%d menu=%v", openIdx, openWithIdx, fileMenu)
	}
	if openToIdx < 0 {
		t.Fatalf("expected file menu to include 打开到 submenu, got %v", fileMenu)
	}
	if eng.NativeTagsSupported(provider.LocalHostID) {
		if err := tt.ChooseMenuItem("更多", "设置 Finder 标签"); err != nil {
			t.Fatalf("expected 更多 submenu to expose 设置 Finder 标签: %v", err)
		}
		tt.Frame()
		if !app.nativeTagPickerOpen {
			t.Fatal("expected choosing 设置 Finder 标签 from 更多 to open the tag picker")
		}
		app.nativeTagPickerOpen = false
		tt.Frame()
		if err := tt.RightClick("photo.png"); err != nil {
			t.Fatalf("right click photo.png failed: %v", err)
		}
		tt.Frame()
	}

	// Choose recommended app from "打开方式" submenu.
	if err := tt.ChooseMenuItem("打开方式", "Preview（默认）"); err != nil {
		t.Fatalf("choose Preview（默认）failed: %v", err)
	}
	tt.Frame()
	if len(openedApps) != 1 || openedApps[0] != "Preview:"+imgPath {
		t.Fatalf("openedApps = %v, want [Preview:%s]", openedApps, imgPath)
	}

	// Choose "App Store" on macOS.
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开方式", "App Store"); err != nil {
		t.Fatalf("choose App Store failed: %v", err)
	}
	tt.Frame()
	if len(openedURLs) != 1 || openedURLs[0] != "macappstore://ax.search.itunes.apple.com/WebObjects/MZSearch.woa/wa/search?q=png" {
		t.Fatalf("openedURLs = %v", openedURLs)
	}

	// Non-macOS hides App Store item.
	app.SetChromePlatform("linux")
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开方式", "App Store"); err == nil {
		t.Fatalf("expected App Store item to be absent on linux")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Choose "其他" on categorized file (photo.png): shows "始终以此应用打开" checkbox.
	app.SetChromePlatform("darwin")
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开方式", "其他"); err != nil {
		t.Fatalf("choose 其他 failed: %v", err)
	}
	tt.Frame()
	if !app.appPickerOpen || app.appPickerTargetEntry == nil || app.appPickerTargetEntry.Path != imgPath {
		t.Fatalf("expected app picker opened for photo.png, open=%v target=%+v", app.appPickerOpen, app.appPickerTargetEntry)
	}
	if !tt.HasText("始终以此应用打开") {
		t.Fatalf("expected 始终以此应用打开 checkbox for categorized file")
	}
	// Click Pixelmator WITHOUT checking always-open: opens file once, does NOT persist DefaultApps.
	if err := tt.Click("Pixelmator"); err != nil {
		t.Fatalf("click Pixelmator failed: %v", err)
	}
	tt.Frame()
	if app.appPickerOpen {
		t.Fatalf("expected app picker to close")
	}
	if len(openedApps) != 2 || openedApps[1] != "Pixelmator:"+imgPath {
		t.Fatalf("openedApps = %v", openedApps)
	}
	if app.DefaultAppForCategory(config.DefaultAppCategoryImage).IsConfigured() {
		t.Fatalf("expected image default app to remain unconfigured when checkbox unchecked")
	}

	// Open "其他" again, check "始终以此应用打开", then click Pixelmator -> persists DefaultApps["image"].
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开方式", "其他"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("始终以此应用打开"); err != nil {
		t.Fatalf("click 始终以此应用打开 checkbox failed: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Pixelmator"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := app.DefaultAppForCategory(config.DefaultAppCategoryImage); got.Name != "Pixelmator" {
		t.Fatalf("expected DefaultApps[image]=Pixelmator, got %+v", got)
	}

	// Uncategorized file (manual.pdf) -> "其他" hides "始终以此应用打开" checkbox.
	if err := tt.RightClick("manual.pdf"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("打开方式", "其他"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("始终以此应用打开") {
		t.Fatalf("expected 始终以此应用打开 checkbox hidden for uncategorized .pdf file")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Multi-select hides "打开方式".
	app.curTab().SelectedSet = map[string]bool{imgPath: true, pdfPath: true}
	tt.Frame()
	if err := tt.RightClick("photo.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if menuHasLabel(tt.Menu(), "打开方式") {
		t.Fatalf("multi-select menu must not expose 打开方式, got %v", tt.Menu())
	}
}
