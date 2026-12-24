package mainwin

import (
	"context"
	"image/color"
	"io/fs"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func newDirPermissionTestApp(t *testing.T, lang string) (*App, *stubTreeRemoteProvider, string) {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		DeferIndexing:  true,
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	stub := &stubTreeRemoteProvider{
		id:      provider.LocalHostID,
		name:    "local",
		homeDir: root,
		dirs:    map[string][]provider.Entry{},
		errs:    map[string]error{},
	}
	eng.Registry.Register(stub)
	app := NewApp(eng, root)
	t.Cleanup(app.Close)
	app.homeDir = root
	app.SetChromePlatform("darwin")
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	return app, stub, root
}

func setStubDir(t *testing.T, stub *stubTreeRemoteProvider, dir string, entries []provider.Entry, err error) {
	t.Helper()
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.dirs == nil {
		stub.dirs = make(map[string][]provider.Entry)
	}
	if stub.errs == nil {
		stub.errs = make(map[string]error)
	}
	stub.dirs[dir] = entries
	if err == nil {
		delete(stub.errs, dir)
	} else {
		stub.errs[dir] = err
	}
}

func waitForDirPermission(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !condition() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !condition() {
		t.Fatal("timed out waiting for directory permission state")
	}
}

func TestDirPermissionErrorClassification(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "fs permission", err: fs.ErrPermission, want: true},
		{name: "context canceled", err: context.Canceled, want: false},
		{name: "operation not permitted", err: errText("open /Users/test: operation not permitted"), want: true},
		{name: "s3 access denied", err: errText("AccessDenied: Access Denied"), want: true},
		{name: "ssh permission", err: errText("permission denied"), want: true},
		{name: "ordinary", err: errText("connection refused"), want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isDirPermissionError(test.err); got != test.want {
				t.Fatalf("isDirPermissionError(%v) = %v, want %v", test.err, got, test.want)
			}
		})
	}
}

func TestTCCDirPermissionErrorClassification(t *testing.T) {
	if isTCCDirPermissionError(fs.ErrPermission) {
		t.Fatal("POSIX EACCES must not be classified as a TCC denial")
	}
	if !isTCCDirPermissionError(syscall.EPERM) {
		t.Fatal("EPERM must be classified as a TCC denial")
	}
	if !isTCCDirPermissionError(errText("open /Users/test/Documents: operation not permitted")) {
		t.Fatal("operation not permitted text must be classified as a TCC denial")
	}
}

func TestDirPermissionScopeClassification(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "Users", "alice")
	for name, path := range map[string]string{
		"Desktop":   filepath.Join(home, "Desktop"),
		"Documents": filepath.Join(home, "Documents", "notes"),
		"Downloads": filepath.Join(home, "Downloads", "archive"),
	} {
		if !dirPermissionPathInHomeFolder(home, path, name) {
			t.Fatalf("expected %s to be inside %s", path, name)
		}
	}
	for _, path := range []string{
		home,
		filepath.Join(home, "Documents2"),
		filepath.Join(home, "Library", "Documents"),
		filepath.Join(string(filepath.Separator), "tmp", "Documents"),
	} {
		if dirPermissionPathInTCCScope(home, path) {
			t.Fatalf("expected %s to be outside TCC folder scope", path)
		}
	}
}

type errText string

func (e errText) Error() string { return string(e) }

func tccPermissionError() error {
	return errText("operation not permitted")
}

func setupPreviewDirPermissionTest(t *testing.T, app *App, root, blocked string) (*Tab, *PreviewTab) {
	t.Helper()
	ent := provider.Entry{
		HostID:  provider.LocalHostID,
		Path:    blocked,
		Name:    filepath.Base(blocked),
		IsDir:   true,
		ModTime: time.Now(),
	}
	tab := app.curTab()
	tab.HostID = provider.LocalHostID
	tab.Dir = root
	tab.CategoryID = ""
	tab.Entries = []provider.Entry{ent}
	tab.Filtered = []provider.Entry{ent}
	tab.SelectedIdx = 0
	tab.ShowPreview = true
	tab.ViewMode = ViewList
	app.ensureTabPreviewTree(tab)
	app.openFileInNewPreviewTab(ent)
	pane := app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil {
		t.Fatal("failed to open directory preview")
	}
	return tab, pane.activeTab()
}

func TestPreviewDirPermissionShowsTagAndGrantButton(t *testing.T) {
	app, _, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	denied := true
	app.previewDirCountFn = func(_ context.Context, _ provider.FileProvider, _ provider.HostID, dirPath string) (int, bool, error) {
		if denied && samePathForHost(provider.LocalHostID, dirPath, blocked) {
			return 0, false, tccPermissionError()
		}
		return 0, false, nil
	}
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermissionChecked = true
	settingsOpened := false
	app.dirPermissionOpenSettingsFn = func() error {
		settingsOpened = true
		return nil
	}
	requestedPath := ""
	app.dirPermissionRequestFn = func(path string) (dirPermissionRequestOutcome, error) {
		requestedPath = path
		if denied {
			return dirPermissionRequestTCCDenied, tccPermissionError()
		}
		return dirPermissionRequestGranted, nil
	}
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}

	tab, pt := setupPreviewDirPermissionTest(t, app, root, blocked)
	if pt.DirAccess == nil || tab.childDirAccess(provider.LocalHostID, blocked) == nil {
		t.Fatal("preview permission failure did not mark the subdirectory")
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"Access Required", "Grant Access to Sonar", "Unable to inspect directory"} {
		if !tt.HasText(want) {
			t.Fatalf("preview permission state does not contain %q", want)
		}
	}
	if tt.HasText("operation not permitted") || tt.HasText("permission denied") {
		t.Fatal("preview permission state leaked the raw error")
	}

	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatalf("preview grant button is not clickable: %v", err)
	}
	if requestedPath != blocked {
		t.Fatalf("preview grant requested %q, want %q", requestedPath, blocked)
	}
	if settingsOpened {
		t.Fatal("preview grant button must not open System Settings before the system prompt is denied")
	}
	tt.Frame()
	if !tt.HasText("Check Again") || !tt.HasText("Open System Settings") {
		t.Fatal("preview permission denial did not offer recheck and System Settings")
	}
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatal(err)
	}
	if !settingsOpened {
		t.Fatal("explicit System Settings action did not open Files & Folders settings")
	}

	denied = false
	if err := tt.Click("Check Again"); err != nil {
		t.Fatal(err)
	}
	waitForDirPermission(t, func() bool {
		return pt.DirAccess == nil && tab.childDirAccess(provider.LocalHostID, blocked) == nil
	})
	tt.Frame()
	if tt.HasText("Access Required") || tt.HasText("Grant Access to Sonar") {
		t.Fatal("preview permission state did not clear after access was granted")
	}
}

func TestPreviewDirPermissionDeniedOffersRetry(t *testing.T) {
	app, _, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "restricted")
	denied := true
	app.previewDirCountFn = func(_ context.Context, _ provider.FileProvider, _ provider.HostID, dirPath string) (int, bool, error) {
		if denied && samePathForHost(provider.LocalHostID, dirPath, blocked) {
			return 0, false, fs.ErrPermission
		}
		return 0, false, nil
	}
	app.macPermissionStatus = macOSPermissionGranted
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionGranted, nil },
	}

	tab, pt := setupPreviewDirPermissionTest(t, app, root, blocked)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Access Required") || !tt.HasText("Retry") {
		t.Fatal("denied preview state is missing its tag or retry action")
	}
	if tt.HasText("Grant Access to Sonar") {
		t.Fatal("denied preview state must not offer system authorization")
	}

	denied = false
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitForDirPermission(t, func() bool {
		return pt.DirAccess == nil && tab.childDirAccess(provider.LocalHostID, blocked) == nil
	})
	tt.Frame()
	if tt.HasText("Access Required") {
		t.Fatal("denied preview state did not clear after retry succeeded")
	}
}

func TestPreviewDirPermissionTagVisibleInTreeView(t *testing.T) {
	app, _, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	app.previewDirCountFn = func(_ context.Context, _ provider.FileProvider, _ provider.HostID, dirPath string) (int, bool, error) {
		if samePathForHost(provider.LocalHostID, dirPath, blocked) {
			return 0, false, fs.ErrPermission
		}
		return 0, false, nil
	}
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}

	tab, _ := setupPreviewDirPermissionTest(t, app, root, blocked)
	app.SetViewModeForTab(tab, ViewTree)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Access Required") {
		t.Fatal("tree view is missing the directory permission tag")
	}
}

func TestPreviewDirPermissionFocusRetry(t *testing.T) {
	app, _, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	denied := true
	app.previewDirCountFn = func(_ context.Context, _ provider.FileProvider, _ provider.HostID, dirPath string) (int, bool, error) {
		if denied && samePathForHost(provider.LocalHostID, dirPath, blocked) {
			return 0, false, fs.ErrPermission
		}
		return 0, false, nil
	}
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}

	tab, pt := setupPreviewDirPermissionTest(t, app, root, blocked)
	app.retryVisibleDirPermissionTabs()
	if pt.DirAccess == nil || tab.childDirAccess(provider.LocalHostID, blocked) == nil {
		t.Fatal("focus retry unexpectedly cleared a still-blocked preview")
	}

	denied = false
	app.retryVisibleDirPermissionTabs()
	if pt.DirAccess != nil || tab.childDirAccess(provider.LocalHostID, blocked) != nil {
		t.Fatal("focus retry did not clear preview access after it became available")
	}
}

func TestPreviewDirPermissionIgnoresOrdinaryErrors(t *testing.T) {
	app, _, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "broken")
	app.previewDirCountFn = func(_ context.Context, _ provider.FileProvider, _ provider.HostID, _ string) (int, bool, error) {
		return 0, false, errText("connection refused")
	}
	tab, pt := setupPreviewDirPermissionTest(t, app, root, blocked)
	if pt.DirAccess != nil || tab.childDirAccess(provider.LocalHostID, blocked) != nil {
		t.Fatal("ordinary preview errors must not be marked as permission issues")
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("Access Required") {
		t.Fatal("ordinary preview errors must not show the permission tag")
	}
}

func TestDirPermissionFallbackGrantFlow(t *testing.T) {
	if unsupported := theme.FolderLockLogo.Unsupported(); len(unsupported) > 0 {
		t.Fatalf("FolderLockLogo uses unsupported SVG features: %v", unsupported)
	}
	if img := theme.FolderLockLogo.Image(64, 64, color.Black); img == nil || img.Bounds().Empty() {
		t.Fatal("FolderLockLogo failed to rasterize")
	}

	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "note.txt"),
		Name:   "note.txt",
	}}, tccPermissionError())

	app.macPermissionStatus = macOSPermissionDenied
	app.macPermissionChecked = true
	settingsOpened := false
	app.dirPermissionOpenSettingsFn = func() error {
		settingsOpened = true
		return nil
	}
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	requestedPath := ""
	app.dirPermissionRequestFn = func(path string) (dirPermissionRequestOutcome, error) {
		requestedPath = path
		return dirPermissionRequestGranted, nil
	}

	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, tccPermissionError())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, want := range []string{"Folder Access Required", "Grant Access to Sonar", "~" + string(filepath.Separator) + "Documents"} {
		if !tt.HasText(want) {
			t.Fatalf("permission fallback does not contain %q", want)
		}
	}
	if tt.HasText("operation not permitted") || tt.HasText("permission denied") {
		t.Fatal("permission fallback leaked the raw error")
	}
	if _, ok := tt.Find(app.t("pane.more_actions")); ok {
		t.Fatal("permission fallback should hide the tab-bar actions")
	}
	termLabel, _ := app.terminalMenuLabelAndIcon()
	if _, ok := tt.Find(termLabel); ok {
		t.Fatal("permission fallback should hide the path-bar actions")
	}

	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText("当前目录未获取访问权限") || !tt.HasText("授权给 Sonar") {
		t.Fatal("permission fallback is missing Chinese copy")
	}
	app.SetLanguage(i18n.LangEN)
	tt.Frame()

	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "note.txt"),
		Name:   "note.txt",
	}}, nil)
	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatalf("grant button is not clickable: %v", err)
	}
	if requestedPath != blocked {
		t.Fatalf("grant requested %q, want %q", requestedPath, blocked)
	}
	if settingsOpened {
		t.Fatal("grant button must not open System Settings")
	}
	waitForDirPermission(t, func() bool {
		return tab.DirAccess == nil && len(tab.Filtered) == 1
	})
	tt.Frame()
	if _, ok := tt.Find(app.t("pane.more_actions")); !ok {
		t.Fatal("tab-bar actions did not return after access was granted")
	}
	openFeatureMoreMenu(t, tt, app)
	termLabelAfter, _ := app.terminalMenuLabelAndIcon()
	if menu := tt.Menu(); !menuHasItem(menu, termLabelAfter) {
		t.Fatalf("path-bar actions did not return after access was granted: %v", menu)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}

func TestDirPermissionGrantReloadsAllBlockedTabs(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	firstPath := filepath.Join(root, "Documents")
	secondPath := filepath.Join(root, "Desktop")
	for _, dir := range []string{firstPath, secondPath} {
		setStubDir(t, stub, dir, []provider.Entry{{
			HostID: provider.LocalHostID,
			Path:   filepath.Join(dir, "file.txt"),
			Name:   "file.txt",
		}}, tccPermissionError())
	}
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	settingsOpened := false
	app.dirPermissionOpenSettingsFn = func() error {
		settingsOpened = true
		return nil
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestGranted, nil
	}

	first := app.curTab()
	first.Dir = firstPath
	app.applyDirLoadError(first, provider.LocalHostID, firstPath, tccPermissionError())
	second := app.openNewTabInPane(app.activeDirPaneID)
	if second == nil {
		t.Fatal("failed to create second tab")
	}
	second.Dir = secondPath
	app.applyDirLoadError(second, provider.LocalHostID, secondPath, tccPermissionError())

	for _, dir := range []string{firstPath, secondPath} {
		setStubDir(t, stub, dir, []provider.Entry{{
			HostID: provider.LocalHostID,
			Path:   filepath.Join(dir, "file.txt"),
			Name:   "file.txt",
		}}, nil)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatal(err)
	}
	if settingsOpened {
		t.Fatal("grant button must not open System Settings")
	}
	waitForDirPermission(t, func() bool {
		return first.DirAccess == nil && second.DirAccess == nil &&
			len(first.Filtered) == 1 && len(second.Filtered) == 1
	})
}

func TestDirPermissionGrantShowsWaitingState(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestTCCDenied, tccPermissionError()
	}
	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, tccPermissionError())
	app.dirPermissionBusy = true

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Waiting for System Permission…") {
		t.Fatal("grant flow did not show its system permission waiting state")
	}
}

func TestDirPermissionTCCDenialShowsRecheckAndSettings(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	opened := false
	app.dirPermissionOpenSettingsFn = func() error {
		opened = true
		return nil
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestTCCDenied, tccPermissionError()
	}
	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, tccPermissionError())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatal(err)
	}
	if opened {
		t.Fatal("grant button must not open System Settings before the system prompt is denied")
	}
	tt.Frame()
	if !tt.HasText("Check Again") || !tt.HasText("Open System Settings") {
		t.Fatal("TCC denial did not reveal the recheck and System Settings actions")
	}
	if !tt.HasText("macOS did not grant access") {
		t.Fatal("TCC denial did not update the fallback guidance")
	}
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatal(err)
	}
	if !opened {
		t.Fatal("explicit System Settings action did not open Files & Folders settings")
	}

	setStubDir(t, stub, blocked, nil, nil)
	if err := tt.Click("Check Again"); err != nil {
		t.Fatal(err)
	}
	waitForDirPermission(t, func() bool { return tab.DirAccess == nil })
}

func TestDirPermissionSettingsOpenFailureShowsNote(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestTCCDenied, tccPermissionError()
	}
	app.dirPermissionOpenSettingsFn = func() error { return errText("open failed") }

	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, tccPermissionError())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatal(err)
	}
	if app.statusNote != app.t("dir_perm.open_settings_failed") {
		t.Fatalf("unexpected settings failure note: %q", app.statusNote)
	}
}

func TestDirPermissionDeniedFallbackRetries(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "restricted")
	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	app.macPermissionStatus = macOSPermissionGranted
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionGranted, nil },
	}
	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, fs.ErrPermission)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("Permission Denied") || !tt.HasText("Retry") {
		t.Fatal("denied fallback is missing its retry state")
	}
	if tt.HasText("Grant Access to Sonar") {
		t.Fatal("denied fallback must not offer system authorization")
	}

	setStubDir(t, stub, blocked, nil, nil)
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitForDirPermission(t, func() bool { return tab.DirAccess == nil })
}

func TestDirPermissionFallbackClearsWhenOpeningRecent(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, fs.ErrPermission)
	if tab.DirAccess == nil {
		t.Fatal("expected a directory permission issue")
	}

	app.navigateRecent(tab, recent.TabOpened, false)
	if tab.DirAccess != nil {
		t.Fatal("opening Recent must clear the directory permission fallback")
	}
	if !tab.recentView() {
		t.Fatal("expected the tab to switch to the Recent view")
	}
}

func TestDirPermissionNonTCCPathDoesNotOfferGrant(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "restricted")
	setStubDir(t, stub, blocked, nil, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	requested := false
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		requested = true
		return dirPermissionRequestGranted, nil
	}

	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, tccPermissionError())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Permission Denied") || !tt.HasText("Retry") {
		t.Fatal("non-TCC permission failure is missing the denied retry state")
	}
	if tt.HasText("Grant Access to Sonar") || tt.HasText("Open System Settings") {
		t.Fatal("non-TCC permission failure must not offer system authorization")
	}
	if requested {
		t.Fatal("non-TCC permission failure unexpectedly requested system access")
	}
}

func TestDirPermissionPosixDenialDoesNotOfferGrant(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}

	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, fs.ErrPermission)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Permission Denied") || !tt.HasText("Retry") {
		t.Fatal("POSIX permission failure is missing the denied retry state")
	}
	if tt.HasText("Grant Access to Sonar") {
		t.Fatal("POSIX permission failure must not offer the TCC prompt")
	}
}

func TestTreePermissionModalGrantReopensDirectory(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, root, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   blocked,
		Name:   "Documents",
		IsDir:  true,
	}}, nil)
	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "inside.txt"),
		Name:   "inside.txt",
	}}, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	settingsOpened := false
	app.dirPermissionOpenSettingsFn = func() error {
		settingsOpened = true
		return nil
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestGranted, nil
	}
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}

	tab := app.curTab()
	app.refreshTabPreserveSelection(tab)
	app.SetViewMode(ViewTree)
	app.expandTreeDir(tab, blocked)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !app.dirPermissionModalOpen || tab.TreeExpanded[blocked] || tab.TreeErrors[blocked] != "" {
		t.Fatal("tree permission failure must collapse the node and open the modal")
	}
	if !tt.HasText("Folder Access Required") || !tt.HasText("Grant Access to Sonar") {
		t.Fatal("tree permission modal is missing grantable copy")
	}

	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "inside.txt"),
		Name:   "inside.txt",
	}}, nil)
	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatal(err)
	}
	if settingsOpened {
		t.Fatal("tree grant button must not open System Settings")
	}
	waitForDirPermission(t, func() bool {
		return !app.dirPermissionModalOpen && tab.TreeExpanded[blocked] && len(tab.TreeChildren[blocked]) == 1
	})
}

func TestTreePermissionDeniedModalRetries(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "blocked")
	setStubDir(t, stub, root, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   blocked,
		Name:   "blocked",
		IsDir:  true,
	}}, nil)
	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	app.macPermissionStatus = macOSPermissionGranted
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionGranted, nil },
	}

	tab := app.curTab()
	app.refreshTabPreserveSelection(tab)
	app.SetViewMode(ViewTree)
	app.expandTreeDir(tab, blocked)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Permission Denied") || !tt.HasText("Retry") {
		t.Fatal("expected the denied tree modal to offer retry")
	}

	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "inside.txt"),
		Name:   "inside.txt",
	}}, nil)
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	waitForDirPermission(t, func() bool {
		return !app.dirPermissionModalOpen && tab.TreeExpanded[blocked] && len(tab.TreeChildren[blocked]) == 1
	})
}

func TestTreePermissionModalTCCDenialOffersSettings(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, root, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   blocked,
		Name:   "Documents",
		IsDir:  true,
	}}, nil)
	setStubDir(t, stub, blocked, nil, tccPermissionError())
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	app.dirPermissionRequestFn = func(string) (dirPermissionRequestOutcome, error) {
		return dirPermissionRequestTCCDenied, tccPermissionError()
	}
	settingsOpened := false
	app.dirPermissionOpenSettingsFn = func() error {
		settingsOpened = true
		return nil
	}

	tab := app.curTab()
	app.refreshTabPreserveSelection(tab)
	app.SetViewMode(ViewTree)
	app.expandTreeDir(tab, blocked)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("Grant Access to Sonar"); err != nil {
		t.Fatal(err)
	}
	if settingsOpened {
		t.Fatal("tree grant button must not open System Settings automatically")
	}
	tt.Frame()
	if !tt.HasText("Check Again") || !tt.HasText("Open System Settings") {
		t.Fatal("tree TCC denial did not reveal recheck and System Settings")
	}
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatal(err)
	}
	if !settingsOpened {
		t.Fatal("tree System Settings action did not open Files & Folders settings")
	}
}

func TestVisibleDirPermissionFocusRetry(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "Documents")
	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	app.macPermissionStatus = macOSPermissionDenied
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	tab := app.curTab()
	tab.Dir = blocked
	app.applyDirLoadError(tab, provider.LocalHostID, blocked, fs.ErrPermission)

	app.retryVisibleDirPermissionTabs()
	if tab.DirAccess == nil {
		t.Fatal("focus retry unexpectedly cleared a still-blocked directory")
	}

	setStubDir(t, stub, blocked, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   filepath.Join(blocked, "visible.txt"),
		Name:   "visible.txt",
	}}, nil)
	app.retryVisibleDirPermissionTabs()
	if tab.DirAccess != nil || len(tab.Filtered) != 1 {
		t.Fatal("focus retry did not open the directory after access became available")
	}
}

func TestBackgroundTreeRefreshKeepsInlineError(t *testing.T) {
	app, stub, root := newDirPermissionTestApp(t, i18n.LangEN)
	blocked := filepath.Join(root, "blocked")
	setStubDir(t, stub, root, []provider.Entry{{
		HostID: provider.LocalHostID,
		Path:   blocked,
		Name:   "blocked",
		IsDir:  true,
	}}, nil)
	setStubDir(t, stub, blocked, nil, nil)
	app.refreshTabPreserveSelection(app.curTab())
	app.SetViewMode(ViewTree)
	app.expandTreeDir(app.curTab(), blocked)
	if !app.curTab().TreeExpanded[blocked] {
		t.Fatal("expected directory to expand before refresh")
	}

	setStubDir(t, stub, blocked, nil, fs.ErrPermission)
	app.refreshExpandedTreeDirs(app.curTab(), map[string]bool{blocked: true})
	if app.curTab().TreeErrors[blocked] == "" {
		t.Fatal("background refresh should retain its inline error")
	}
	if app.dirPermissionModalOpen {
		t.Fatal("background refresh must not open the permission modal")
	}
}

func TestICloudPermissionErrorKeepsICloudFlow(t *testing.T) {
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, false)
	tab := fx.app.curTab()
	fx.app.applyDirLoadError(tab, provider.LocalHostID, fx.driveRoot, fs.ErrPermission)
	if tab.DirAccess != nil {
		t.Fatal("iCloud permission errors must not use the generic directory fallback")
	}
	if !fx.app.icloudEnableOpen || fx.app.icloudEnableState != "denied" {
		t.Fatal("iCloud permission errors must keep the existing iCloud enable flow")
	}
}

func TestICloudPreviewPermissionErrorKeepsICloudFlow(t *testing.T) {
	fx := newICloudTestFixtureWithEnabled(t, true, i18n.LangEN, false)
	tab := fx.app.curTab()
	ent := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   fx.driveRoot,
		Name:   filepath.Base(fx.driveRoot),
		IsDir:  true,
	}
	pt := &PreviewTab{
		HostID: provider.LocalHostID,
		Path:   fx.driveRoot,
	}
	fx.app.applyPreviewDirCountResult(tab, pt, ent, nil, fs.ErrPermission)
	if pt.DirAccess != nil || tab.childDirAccess(provider.LocalHostID, fx.driveRoot) != nil {
		t.Fatal("iCloud preview permission errors must not use the generic directory tag")
	}
	if !fx.app.icloudEnableOpen || fx.app.icloudEnableState != "denied" {
		t.Fatal("iCloud preview permission errors must keep the existing iCloud enable flow")
	}
}
