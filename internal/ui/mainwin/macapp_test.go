package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func encodeSolidPNG(t *testing.T, size int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func hasColorNear(img *image.RGBA, target color.RGBA, tol int) bool {
	b := img.Bounds()
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px := img.RGBAAt(x, y)
			if abs(int(px.R)-int(target.R)) <= tol &&
				abs(int(px.G)-int(target.G)) <= tol &&
				abs(int(px.B)-int(target.B)) <= tol {
				return true
			}
		}
	}
	return false
}

func newMacAppTestApp(t *testing.T, lang string) (*App, *ui.Tester, string, string, string) {
	t.Helper()
	tmp := t.TempDir()
	sampleApp := filepath.Join(tmp, "Sample.app")
	if err := os.MkdirAll(filepath.Join(sampleApp, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sampleApp, "Contents", "Info.plist"), []byte("<plist/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	regularDir := filepath.Join(tmp, "RegularDir")
	if err := os.MkdirAll(regularDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(regularDir, "note.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	cfg.Language = lang
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(tmp, "test.db"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, tmp)
	t.Cleanup(func() { app.Close() })
	app.SetChromePlatform("darwin")
	app.showSidebar = false

	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	return app, tt, tmp, sampleApp, regularDir
}

func TestMacAppIconRenderingLaunchAndContextMenu(t *testing.T) {
	app, tt, rootDir, sampleApp, regularDir := newMacAppTestApp(t, i18n.LangZH)
	regularFile := filepath.Join(rootDir, "readme.txt")
	if err := os.WriteFile(regularFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.refreshTabPreserveSelection(app.curTab())

	markerColor := color.RGBA{R: 255, G: 59, B: 48, A: 255}
	var mu sync.Mutex
	var requested []struct {
		path string
		size int
	}
	app.thumbs.SetFileIconLoader(func(path string, size int) ([]byte, error) {
		mu.Lock()
		requested = append(requested, struct {
			path string
			size int
		}{path: path, size: size})
		mu.Unlock()
		return encodeSolidPNG(t, size, markerColor), nil
	})

	var launched []string
	app.openPathFn = func(path string) error {
		launched = append(launched, path)
		return nil
	}

	tt.Frame()
	if !hasColorNear(tt.Image(), markerColor, 12) {
		t.Fatal("expected a native application icon in List View")
	}
	mu.Lock()
	listPaths := make(map[string]bool)
	for _, r := range requested {
		listPaths[r.path] = true
	}
	mu.Unlock()
	if !listPaths[sampleApp] {
		t.Errorf("expected a native application icon lookup for %q", sampleApp)
	}
	for _, path := range []string{regularDir, regularFile} {
		if listPaths[path] {
			t.Errorf("expected built-in vector artwork without a native icon lookup for %q", path)
		}
	}
	if !hasColorNear(tt.Image(), color.RGBA{R: 0x2e, G: 0x73, B: 0xe5, A: 0xff}, 24) {
		t.Fatal("expected the text file's built-in artwork in List View")
	}

	// 2. Grid View requests 128px app icon and paints it.
	app.SetViewMode(ViewGrid)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if !hasColorNear(tt.Image(), markerColor, 12) {
		t.Fatalf("expected Grid View to paint macOS app icon bitmap for Sample.app")
	}
	mu.Lock()
	saw128 := false
	for _, r := range requested {
		if r.path == sampleApp && r.size == 128 {
			saw128 = true
		}
	}
	mu.Unlock()
	if !saw128 {
		t.Fatalf("expected Grid View to load 128px icon for Sample.app")
	}
	mu.Lock()
	for _, r := range requested {
		if r.path != sampleApp {
			t.Errorf("expected only Sample.app to use a native icon, got %q", r.path)
		}
	}
	mu.Unlock()

	// Switch back to List View and verify double-clicking Sample (Sample.app) launches it instead of navigating inside.
	app.SetViewMode(ViewList)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	rect, ok := tt.Find("Sample")
	if !ok {
		t.Fatalf("could not find Sample row for Sample.app")
	}
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.ClickAt(cx, cy)
	tt.ClickAt(cx, cy)
	tt.Frame()
	if len(launched) != 1 || launched[0] != sampleApp {
		t.Fatalf("expected double-clicking Sample.app to launch %q, got %v", sampleApp, launched)
	}
	if app.curTab().Dir != rootDir {
		t.Fatalf("expected double-clicking Sample.app to stay in %q, got %q", rootDir, app.curTab().Dir)
	}

	// 3. Right-click context menu on Sample (zh-CN) includes 「打开应用内容」 and opens package contents.
	if err := tt.RightClick("Sample"); err != nil {
		t.Fatalf("right-click Sample: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if !tt.HasText("打开应用内容") {
		t.Fatalf("expected zh-CN context menu for Sample.app to contain '打开应用内容'")
	}
	if tt.HasText("AI 整理目录...") {
		t.Fatalf("expected context menu for Sample.app not to show 'AI 整理目录...'")
	}
	if err := tt.Click("打开应用内容"); err != nil {
		t.Fatalf("click '打开应用内容': %v", err)
	}
	tt.Frame()
	if app.curTab().Dir != sampleApp {
		t.Fatalf("expected clicking '打开应用内容' to navigate into %q, got %q", sampleApp, app.curTab().Dir)
	}
	if !tt.HasText("Contents") {
		t.Fatalf("expected 'Contents' directory inside Sample.app after opening package contents")
	}

	// Navigate back and verify regular directory does NOT show '打开应用内容' and double-click enters it.
	app.goBack(app.curTab())
	tt.Frame()
	if err := tt.RightClick("RegularDir"); err != nil {
		t.Fatalf("right-click RegularDir: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if tt.HasText("打开应用内容") {
		t.Fatalf("expected regular directory context menu not to contain '打开应用内容'")
	}
	tt.CloseMenu()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	dirRect, ok := tt.Find("RegularDir")
	if !ok {
		t.Fatalf("could not find RegularDir row")
	}
	tt.ClickAt(dirRect.X+dirRect.W/2, dirRect.Y+dirRect.H/2)
	tt.ClickAt(dirRect.X+dirRect.W/2, dirRect.Y+dirRect.H/2)
	tt.Frame()
	if app.curTab().Dir != regularDir {
		t.Fatalf("expected double-clicking RegularDir to enter %q, got %q", regularDir, app.curTab().Dir)
	}
	if len(launched) != 1 {
		t.Fatalf("expected double-clicking RegularDir not to invoke launchLocalPath, got %v", launched)
	}
}

func TestMacAppTreeModeEnglishMenuAndNonMacPlatform(t *testing.T) {
	app, tt, rootDir, sampleApp, _ := newMacAppTestApp(t, i18n.LangEN)

	var launched []string
	app.openPathFn = func(path string) error {
		launched = append(launched, path)
		return nil
	}

	// 1. In Tree View, single-clicking Sample selects it without expanding Contents inline.
	app.SetViewMode(ViewTree)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	if err := tt.Click("Sample"); err != nil {
		t.Fatalf("click Sample in Tree View: %v", err)
	}
	tt.Frame()
	if tt.HasText("Contents") {
		t.Fatalf("expected single-clicking Sample.app in Tree View not to expand Contents inline")
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if tt.HasText("Contents") {
		t.Fatalf("expected Right arrow on Sample.app in Tree View not to expand Contents inline")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(launched) != 1 || launched[0] != sampleApp {
		t.Fatalf("expected Enter on Sample.app in Tree View to launch %q, got %v", sampleApp, launched)
	}

	// 2. English context menu shows "Show Package Contents" even in Tree View.
	if err := tt.RightClick("Sample"); err != nil {
		t.Fatalf("right-click Sample in Tree View: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if !tt.HasText("Show Package Contents") {
		t.Fatalf("expected EN context menu for Sample.app to contain 'Show Package Contents'")
	}
	if err := tt.Click("Show Package Contents"); err != nil {
		t.Fatalf("click 'Show Package Contents': %v", err)
	}
	tt.Frame()
	if app.curTab().Dir != sampleApp {
		t.Fatalf("expected 'Show Package Contents' to navigate into %q, got %q", sampleApp, app.curTab().Dir)
	}

	// 3. On non-macOS platforms (e.g. linux), .app directories behave as normal directories.
	app.SetChromePlatform("linux")
	app.navigateTo(app.curTab(), app.curTab().HostID, rootDir, "")
	app.SetViewMode(ViewList)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	if err := tt.RightClick("Sample.app"); err != nil {
		t.Fatalf("right-click Sample.app on linux: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if tt.HasText("Show Package Contents") {
		t.Fatalf("expected non-macOS platform not to show 'Show Package Contents'")
	}
	tt.CloseMenu()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	rect, ok := tt.Find("Sample.app")
	if !ok {
		t.Fatalf("could not find Sample.app row on linux")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if app.curTab().Dir != sampleApp {
		t.Fatalf("expected double-clicking Sample.app on linux to enter directory %q, got %q", sampleApp, app.curTab().Dir)
	}
}

func TestWindowsExeAndLnkIconsAndLaunch(t *testing.T) {
	tmp := t.TempDir()
	exePath := filepath.Join(tmp, "Sonar.exe")
	lnkPath := filepath.Join(tmp, "Code.lnk")
	txtPath := filepath.Join(tmp, "readme.txt")
	for _, p := range []string{exePath, lnkPath, txtPath} {
		if err := os.WriteFile(p, []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	cfg.Language = i18n.LangEN
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(tmp, "test.db"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, tmp)
	t.Cleanup(func() { app.Close() })
	app.SetChromePlatform("windows")
	app.showSidebar = false

	markerColor := color.RGBA{R: 0, G: 122, B: 255, A: 255}
	var mu sync.Mutex
	requested := map[string]bool{}
	app.thumbs.SetFileIconLoader(func(path string, size int) ([]byte, error) {
		mu.Lock()
		requested[path] = true
		mu.Unlock()
		return encodeSolidPNG(t, size, markerColor), nil
	})

	var launched []string
	app.openPathFn = func(path string) error {
		launched = append(launched, path)
		return nil
	}

	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	mu.Lock()
	if len(requested) != 0 {
		t.Errorf("expected Windows to use custom artwork without asking for native icons, got %v", requested)
	}
	mu.Unlock()

	// Windows hides .lnk suffix while keeping .exe visible.
	if !tt.HasText("Code") {
		t.Fatalf("expected Code.lnk to display as 'Code'")
	}

	// Double-click Sonar.exe launches via OpenPath.
	rect, ok := tt.Find("Sonar.exe")
	if !ok {
		t.Fatalf("could not find Sonar.exe")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if len(launched) != 1 || launched[0] != exePath {
		t.Fatalf("expected double-clicking Sonar.exe to launch %q, got %v", exePath, launched)
	}

	// Right-click on Sonar.exe must NOT show macOS-only "Show Package Contents".
	if err := tt.RightClick("Sonar.exe"); err != nil {
		t.Fatalf("right-click Sonar.exe: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	if tt.HasText("Show Package Contents") {
		t.Fatalf("expected Windows .exe context menu not to show 'Show Package Contents'")
	}
}

func TestLinuxDesktopEntryIconsAndLaunch(t *testing.T) {
	tmp := t.TempDir()
	desktopPath := filepath.Join(tmp, "sonar.desktop")
	txtPath := filepath.Join(tmp, "notes.txt")
	if err := os.WriteFile(desktopPath, []byte("[Desktop Entry]\nType=Application\nName=Sonar\nExec=sonar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	cfg.Language = i18n.LangEN
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(tmp, "test.db"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, tmp)
	t.Cleanup(func() { app.Close() })
	app.SetChromePlatform("linux")
	app.showSidebar = false

	markerColor := color.RGBA{R: 52, G: 199, B: 89, A: 255}
	var mu sync.Mutex
	requested := map[string]bool{}
	app.thumbs.SetFileIconLoader(func(path string, size int) ([]byte, error) {
		mu.Lock()
		requested[path] = true
		mu.Unlock()
		return encodeSolidPNG(t, size, markerColor), nil
	})

	var launchedApps []string
	var openedPaths []string
	app.launchAppFn = func(path string) error {
		launchedApps = append(launchedApps, path)
		return nil
	}
	app.openPathFn = func(path string) error {
		openedPaths = append(openedPaths, path)
		return nil
	}

	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)

	mu.Lock()
	if len(requested) != 0 {
		t.Errorf("expected Linux to use custom artwork without asking for native icons, got %v", requested)
	}
	mu.Unlock()

	// Double-click Sonar (sonar.desktop) launches via LaunchApp (not plain text OpenPath).
	rect, ok := tt.Find("Sonar")
	if !ok {
		t.Fatalf("could not find Sonar row for sonar.desktop")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if len(launchedApps) != 1 || launchedApps[0] != desktopPath {
		t.Fatalf("expected double-clicking sonar.desktop to call LaunchApp(%q), got %v", desktopPath, launchedApps)
	}
	if len(openedPaths) != 0 {
		t.Fatalf("expected double-clicking valid .desktop not to fall back to OpenPath, got %v", openedPaths)
	}

	// If LaunchApp fails (e.g. non-application .desktop), fall back to OpenPath.
	tt.Advance(600 * time.Millisecond)
	app.launchAppFn = func(path string) error {
		return os.ErrInvalid
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	if len(openedPaths) != 1 || openedPaths[0] != desktopPath {
		t.Fatalf("expected failed LaunchApp on .desktop to fall back to OpenPath(%q), got %v", desktopPath, openedPaths)
	}
}
