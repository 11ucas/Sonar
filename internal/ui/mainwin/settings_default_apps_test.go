package mainwin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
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
	if !tt.HasText("Git 项目快捷打开") || !tt.HasText("文件默认打开应用") {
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
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click 关闭 failed: %v", err)
	}
	tt.Frame()
	if app.GitQuickOpenApp() != config.GitQuickOpenOff {
		t.Fatalf("expected GitQuickOpenApp=off, got %q", app.GitQuickOpenApp())
	}

	// Open dropdown for the first category ("图片", initially "跟随系统") and pick "从应用中选择…".
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("click 跟随系统 dropdown failed: %v", err)
	}
	tt.Frame()
	if err := tt.Click("从应用中选择…"); err != nil {
		t.Fatalf("click 从应用中选择… failed: %v", err)
	}
	tt.Frame()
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

	if !app.curTab().IsGitRepo {
		t.Fatalf("expected gitRepo to be marked IsGitRepo")
	}
	if !tt.HasText("VSCode") {
		t.Fatalf("expected VSCode quick-open button in Git repository")
	}
	if err := tt.Click("VSCode"); err != nil {
		t.Fatalf("click VSCode button failed: %v", err)
	}
	tt.Frame()
	if openedDir != gitRepo || openedEditor != config.GitQuickOpenVSCode {
		t.Fatalf("opened (%q, %q), want (%q, %q)", openedDir, openedEditor, gitRepo, config.GitQuickOpenVSCode)
	}

	// Switch preference to Zed.
	app.SetGitQuickOpenApp(config.GitQuickOpenZed)
	tt.Frame()
	if !tt.HasText("Zed") {
		t.Fatalf("expected Zed quick-open button after switching setting")
	}
	if err := tt.Click("Zed"); err != nil {
		t.Fatalf("click Zed button failed: %v", err)
	}
	tt.Frame()
	if openedDir != gitRepo || openedEditor != config.GitQuickOpenZed {
		t.Fatalf("opened (%q, %q), want (%q, %q)", openedDir, openedEditor, gitRepo, config.GitQuickOpenZed)
	}

	// Editor launch failure surfaces statusNote.
	app.openDirInEditorFn = func(dir, editor string) error {
		return errors.New("Zed not found")
	}
	if err := tt.Click("Zed"); err != nil {
		t.Fatalf("click Zed button failed: %v", err)
	}
	tt.Frame()
	if app.statusNote == "" {
		t.Fatalf("expected statusNote when editor launch fails")
	}

	// Turning setting Off hides the button.
	app.statusNote = ""
	app.SetGitQuickOpenApp(config.GitQuickOpenOff)
	tt.Frame()
	if tt.HasText("Zed") || tt.HasText("VSCode") {
		t.Fatalf("expected Git quick-open button hidden when set to off")
	}

	// Non-git directory hides the button even when setting is VSCode.
	app.SetGitQuickOpenApp(config.GitQuickOpenVSCode)
	app.navigateTo(app.curTab(), provider.LocalHostID, plainDir, "")
	tt.Frame()
	if tt.HasText("VSCode") {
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
