package mainwin

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/egoist/mygo/ui"
)

func TestMainWindowHeadlessInteractions(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "alpha.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "zeta.md"), []byte("# Z\nhello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, tmp)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if len(app.curTab().Filtered) != 3 {
		t.Fatalf("expected 3 entries in temp dir, got %d", len(app.curTab().Filtered))
	}
	localName := app.hostDisplayName(app.currentHostInfo())
	if !tt.HasText(localName) || !tt.HasText("alpha.go") {
		t.Fatalf("expected rendered UI to contain local device %q and alpha.go", localName)
	}
	if tt.HasText("Sonar") {
		t.Fatalf("expected brand title 'Sonar' to be replaced by top-left device selector")
	}
	if tt.HasText("Devices") {
		t.Fatalf("expected old sidebar 'Devices' section to be removed")
	}
	if tt.HasText("Folders") || tt.HasText(".. (") {
		t.Fatalf("expected sidebar 'Folders' section to be removed")
	}

	// Sort descending by name -> dirs still stay first, zeta.md before alpha.go
	app.toggleSort(SortName)
	tt.Frame()
	if app.curTab().Filtered[0].Name != "subdir" || app.curTab().Filtered[1].Name != "zeta.md" {
		t.Fatalf("unexpected sort order: %+v", app.curTab().Filtered)
	}

	// Switch to Grid view (Cmd+2), Tree view (Cmd+3), and back to List (Cmd+1)
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if app.curViewMode() != ViewGrid {
		t.Fatalf("expected ViewGrid after Cmd+2")
	}
	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if app.curViewMode() != ViewTree {
		t.Fatalf("expected ViewTree after Cmd+3")
	}
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if app.curViewMode() != ViewList {
		t.Fatalf("expected ViewList after Cmd+1")
	}

	// New Folder modal via Cmd+Shift+N
	tt.Key(ui.Cmd|ui.Shift, ui.KeyN)
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFolder {
		t.Fatalf("expected New Folder dialog to open")
	}
	app.dialogInput = "created-dir"
	app.submitDialog()
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "created-dir")); err != nil {
		t.Fatalf("expected created-dir on disk: %v", err)
	}

	// Copy & Paste file via clipboard helpers
	for i, e := range app.curTab().Filtered {
		if e.Name == "alpha.go" {
			app.curTab().SelectedIdx = i
			break
		}
	}
	app.copySelectedToClipboard(app.curTab(), false)
	app.pasteClipboard(app.curTab())
	tt.Frame()
	if !app.moveConflictOpen || !tt.HasText("Name Conflict") {
		t.Fatal("expected pasting into the same folder to open the unified conflict dialog")
	}
	if err := tt.Click("Keep Both (Rename)"); err != nil {
		t.Fatalf("click Keep Both failed: %v", err)
	}
	waitLocalJobsForTest(t, app)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "alpha copy.go")); err != nil {
		t.Fatalf("expected pasted copy 'alpha copy.go': %v", err)
	}

	// Navigate into subdir and test Back/Forward history
	app.navigateTo(app.curTab(), app.curTab().HostID, filepath.Join(tmp, "subdir"), "")
	if filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected dir subdir, got %s", app.curTab().Dir)
	}
	app.goBack(app.curTab())
	if app.curTab().Dir != tmp {
		t.Fatalf("expected Back to return to %s, got %s", tmp, app.curTab().Dir)
	}
	app.goForward(app.curTab())
	if filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected Forward to return to subdir, got %s", app.curTab().Dir)
	}

	// Open Quick-Jump via Cmd+K
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen || !tt.HasText(app.tf("quick.hits", len(app.quickHits))) {
		t.Fatalf("expected Quick-Jump modal to render")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Open unified Settings modal via Cmd+,
	tt.Key(ui.Cmd, ui.KeyComma)
	tt.Frame()
	if !app.settingsOpen || app.settingsTab != SettingsTabGeneral || !tt.HasText("General") || !tt.HasText("Appearance") {
		t.Fatalf("expected unified Settings modal to render on General tab")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.settingsOpen {
		t.Fatalf("expected Escape to close Settings modal")
	}

	// Verify permission toggle updates real file mode & symbolic string
	app.goBack(app.curTab())
	alphaPath := filepath.Join(tmp, "alpha.go")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(alphaPath, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, e := range app.curTab().Filtered {
		if e.Name == "alpha.go" {
			app.handleRowClick(app.curTab(), i, 0)
			break
		}
	}
	actPrev := app.activePreviewTab()
	if actPrev == nil {
		t.Fatal("expected an active preview tab for alpha.go")
	}
	if runtime.GOOS != "windows" && formatPermSymbolic(actPrev.InspectInfo.Mode) != "rw-r--r--" {
		t.Fatalf("unexpected initial mode: %s", formatPermSymbolic(actPrev.InspectInfo.Mode))
	}
	if runtime.GOOS != "windows" {
		app.toggleTabPermissionBit(actPrev, 0o100) // toggle owner X
		if formatPermSymbolic(actPrev.InspectInfo.Mode) != "rwxr--r--" {
			t.Fatalf("expected rwxr--r-- after toggle, got %s", formatPermSymbolic(actPrev.InspectInfo.Mode))
		}
	}

	// Editable breadcrumb address bar (Cmd+L -> enter dir path / file path / invalid path / Esc)
	tt.Key(ui.Cmd, ui.KeyL)
	tt.Frame()
	if !app.curTab().PathEditing {
		t.Fatalf("expected PathEditing=true after Cmd+L")
	}
	// Relative subdir navigation
	app.curTab().PathInput = "subdir"
	app.submitPathInput(app.curTab())
	tt.Frame()
	if app.curTab().PathEditing || filepath.Base(app.curTab().Dir) != "subdir" {
		t.Fatalf("expected direct path jump to subdir, got dir=%q editing=%v", app.curTab().Dir, app.curTab().PathEditing)
	}
	// Direct file path jumps to parent and selects that file
	app.startPathEdit(app.curTab())
	app.curTab().PathInput = filepath.Join(tmp, "zeta.md")
	app.submitPathInput(app.curTab())
	tt.Frame()
	if ent, ok := app.selectedEntry(app.curTab()); !ok || ent.Name != "zeta.md" {
		t.Fatalf("expected direct file path to select zeta.md, got %+v ok=%v", ent, ok)
	}
	// Invalid path keeps editing open with error feedback, Esc cancels
	app.startPathEdit(app.curTab())
	app.curTab().PathInput = filepath.Join(tmp, "does-not-exist-xyz")
	app.submitPathInput(app.curTab())
	if !app.curTab().PathEditing || app.curTab().PathErr == "" {
		t.Fatalf("expected invalid path to stay in PathEditing with error")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.curTab().PathEditing {
		t.Fatalf("expected Escape to exit PathEditing")
	}

	// Open Add Device modal (v0.3)
	app.openAddHostModal()
	tt.Frame()
	if !app.addHostOpen || !tt.HasText(app.t("remote.title")) {
		t.Fatalf("expected Add Device modal to render")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Multi-select (Cmd+A), live directory refresh preserving selection, and batch copy/paste
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Frame()
	if len(app.selectedEntries(app.curTab())) < 2 {
		t.Fatalf("expected multi-select to select all entries after Cmd+A")
	}
	// Live refresh should pick up an externally created file without losing current selection
	extFile := filepath.Join(tmp, "external_live.txt")
	_ = os.WriteFile(extFile, []byte("from terminal"), 0o644)
	app.refreshLiveLocalTabs()
	tt.Frame()
	if !tt.HasText("external_live.txt") {
		t.Fatalf("expected live refresh to surface external_live.txt")
	}
	// Escape clears multi-select
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(app.curTab().SelectedSet) != 0 {
		t.Fatalf("expected Escape to clear multi-select")
	}

	// Keyboard Shortcuts Cheat Sheet modal via Cmd+/ + live query filtering
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if !app.shortcutsOpen || !tt.HasText("Keyboard Shortcuts") {
		t.Fatalf("expected Keyboard Shortcuts modal to open via Cmd+/")
	}
	app.shortcutsQuery = "drag"
	tt.Frame()
	if !tt.HasText("Drag & Drop") || tt.HasText("Toggle preview pane") {
		t.Fatalf("expected shortcuts filter 'drag' to show Drag & Drop and hide unrelated shortcuts")
	}
	app.shortcutsQuery = ""
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if app.shortcutsOpen {
		t.Fatalf("expected second Cmd+/ to close Keyboard Shortcuts modal")
	}
}

func TestMultiSelectDragDropAndExternalImport(t *testing.T) {
	tmp := t.TempDir()
	extDir := t.TempDir()
	targetDir := filepath.Join(tmp, "dest")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(tmp, "a_report.md")
	f2 := filepath.Join(tmp, "b_notes.txt")
	f3 := filepath.Join(tmp, "c_script.go")
	for _, p := range []string{f1, f2, f3} {
		if err := os.WriteFile(p, []byte("sample content"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	extFile := filepath.Join(extDir, "from_finder.txt")
	if err := os.WriteFile(extFile, []byte("dropped from OS"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, tmp)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Filtered order (dirs first, alpha asc): [0]=dest, [1]=a_report.md, [2]=b_notes.txt, [3]=c_script.go
	tab := app.curTab()
	tab.SelectedIdx = 1
	tab.AnchorIdx = 1

	// Keyboard Shift+Down extends multi-selection from index 1 -> 2 -> 3
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 2 {
		t.Fatalf("expected 2 selected items after Shift+Down, got %d", got)
	}
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 3 {
		t.Fatalf("expected 3 selected items after second Shift+Down, got %d", got)
	}
	// Shift+Up shrinks back to 2 selected items (a_report.md, b_notes.txt)
	tt.Key(ui.Shift, ui.KeyUp)
	tt.Frame()
	if got := len(app.selectedEntries(tab)); got != 2 {
		t.Fatalf("expected 2 selected items after Shift+Up, got %d", got)
	}

	// Build DragPayload from one of the selected items -> carries both selected paths
	payload := app.dragPayloadFor(tab, tab.Filtered[1], 1)
	if len(payload.Paths) != 2 {
		t.Fatalf("expected drag payload to carry 2 selected files, got %d", len(payload.Paths))
	}

	// Self-drop guard: dropping dest onto dest is a no-op
	app.handleDropToDir(DragPayload{HostID: provider.LocalHostID, Paths: []string{targetDir}}, provider.LocalHostID, targetDir)
	if _, err := os.Stat(targetDir); err != nil {
		t.Fatalf("self-drop should not disturb dest: %v", err)
	}

	// Drop the 2 selected files into dest/
	app.handleDropToDir(payload, provider.LocalHostID, targetDir)
	waitLocalJobsForTest(t, app)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(targetDir, "a_report.md")); err != nil {
		t.Fatalf("expected a_report.md in dest/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(targetDir, "b_notes.txt")); err != nil {
		t.Fatalf("expected b_notes.txt in dest/: %v", err)
	}

	// Single Cmd+Z undoes the entire multi-file drag-drop move!
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if _, err := os.Stat(f1); err != nil {
		t.Fatalf("expected Undo to restore a_report.md: %v", err)
	}
	if _, err := os.Stat(f2); err != nil {
		t.Fatalf("expected Undo to restore b_notes.txt: %v", err)
	}

	// External OS file drop imports file into current directory
	app.handleExternalOSDrop(tab, []string{extFile})
	waitLocalJobsForTest(t, app)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(tmp, "from_finder.txt")); err != nil {
		t.Fatalf("expected external OS drop to import from_finder.txt: %v", err)
	}
}

func TestLanguageHotSwitchENAndZH(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "readme.md"), []byte("# Hi\n"), 0o644)

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewApp(eng, tmp)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if !tt.HasText("Favorites") {
		t.Fatalf("expected English sidebar labels initially")
	}
	if tt.HasText("AI Categories") {
		t.Fatalf("expected retired AI categories to be absent")
	}

	// Switch to Simplified Chinese at runtime
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if app.Language() != i18n.LangZH {
		t.Fatalf("expected active language %s, got %s", i18n.LangZH, app.Language())
	}
	if !tt.HasText("常用位置") {
		t.Fatalf("expected Chinese sidebar labels after SetLanguage(zh-CN)")
	}
	if tt.HasText("AI 智能分类") {
		t.Fatalf("expected retired AI categories to remain absent in Chinese")
	}

	// Open Shortcuts modal and filter by Chinese keyword "拖拽"
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()
	if !tt.HasText("键盘快捷键") {
		t.Fatalf("expected Chinese shortcuts modal title")
	}
	app.shortcutsQuery = "拖拽"
	tt.Frame()
	if !tt.HasText("Drag & Drop") || tt.HasText("显示 / 隐藏侧边栏") {
		t.Fatalf("expected Chinese keyword '拖拽' to filter shortcuts cleanly")
	}
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Frame()

	// Toggle back to English
	app.toggleLanguage()
	tt.Frame()
	if app.Language() != i18n.LangEN || !tt.HasText("Favorites") {
		t.Fatalf("expected toggleLanguage to restore English UI")
	}
}

type stubRemoteProvider struct {
	id      provider.HostID
	name    string
	kind    string
	homeDir string
	online  bool
	indexed bool
	entries []provider.Entry
}

func (s *stubRemoteProvider) HostID() provider.HostID { return s.id }
func (s *stubRemoteProvider) DisplayName() string     { return s.name }
func (s *stubRemoteProvider) Kind() string            { return s.kind }
func (s *stubRemoteProvider) HomeDir() string         { return s.homeDir }
func (s *stubRemoteProvider) Online() bool            { return s.online }
func (s *stubRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true, Indexed: s.indexed}
}
func (s *stubRemoteProvider) ListDir(_ context.Context, _ string) ([]provider.Entry, error) {
	return append([]provider.Entry(nil), s.entries...), nil
}
func (s *stubRemoteProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	return provider.Entry{HostID: s.id, Path: p, Name: filepath.Base(p), IsDir: true}, nil
}
func (s *stubRemoteProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, os.ErrNotExist
}
func (s *stubRemoteProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return nil
}
func (s *stubRemoteProvider) Mkdir(context.Context, string) error                 { return nil }
func (s *stubRemoteProvider) Rename(context.Context, string, string) error        { return nil }
func (s *stubRemoteProvider) Copy(context.Context, string, string) error          { return nil }
func (s *stubRemoteProvider) MoveToTrash(context.Context, string) (string, error) { return "", nil }
func (s *stubRemoteProvider) DeletePermanent(context.Context, string) error       { return nil }

func TestDeviceSelectorAndSwitchLogic(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "a.txt"), []byte("hello"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "b.txt"), []byte("world"), 0o644)
	subDir := filepath.Join(tmp, "sub")
	_ = os.Mkdir(subDir, 0o755)

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	nas := &stubRemoteProvider{
		id:      "nas-1",
		name:    "linux-nas",
		kind:    "daemon",
		homeDir: "/srv/nas",
		online:  true,
		entries: []provider.Entry{
			{HostID: "nas-1", Path: "/srv/nas/media", Name: "media", IsDir: true},
		},
	}
	prod := &stubRemoteProvider{
		id:      "ssh-prod",
		name:    "prod-box",
		kind:    "ssh",
		homeDir: "/home/ops",
		online:  true,
		entries: []provider.Entry{
			{HostID: "ssh-prod", Path: "/home/ops/app.log", Name: "app.log", Ext: ".log"},
		},
	}
	eng.Registry.Register(nas)
	eng.Registry.Register(prod)

	type openReq struct {
		hostID provider.HostID
		dir    string
	}
	var opened []openReq

	newTestApp := func() (*App, *ui.Tester) {
		opened = nil
		a := NewApp(eng, tmp)
		a.SetOpenWindowHandler(func(target WindowTarget) {
			if target.kind != windowTargetDirectory {
				t.Fatalf("expected directory window target, got kind=%v", target.kind)
			}
			opened = append(opened, openReq{hostID: target.hostID, dir: target.dir})
		})
		tt := ui.NewTester(a.View, 1280, 800)
		tt.Frame()
		return a, tt
	}

	// 1. Default auto mode: top-left selector opens dropdown with local, remote devices, and Add Device
	app, tt := newTestApp()
	defer app.Close()
	if !app.IsCleanInitialState() {
		t.Fatalf("expected fresh window to be in clean initial state")
	}
	if app.DeviceSwitchMode() != config.DeviceSwitchAuto {
		t.Fatalf("expected default DeviceSwitchMode=%q, got %q", config.DeviceSwitchAuto, app.DeviceSwitchMode())
	}

	localName := app.hostDisplayName(app.currentHostInfo())
	if err := tt.Click(localName); err != nil {
		t.Fatalf("expected top-left device selector trigger %q to be clickable: %v", localName, err)
	}
	tt.Frame()
	if !app.deviceMenuOpen {
		t.Fatalf("expected device dropdown to open after clicking trigger")
	}
	if !tt.HasText("linux-nas") || !tt.HasText("prod-box") || !tt.HasText("Add Device...") {
		t.Fatalf("expected dropdown to list remote devices and bottom 'Add Device...' option")
	}
	// Just opening/closing dropdown should NOT mark the window as interacted
	if !app.IsCleanInitialState() {
		t.Fatalf("opening device selector dropdown should keep window clean")
	}

	// Clicking "Add Device..." closes dropdown and opens Add Remote Host modal
	if err := tt.Click("Add Device..."); err != nil {
		t.Fatalf("expected 'Add Device...' option to be clickable: %v", err)
	}
	tt.Frame()
	if app.deviceMenuOpen || !app.addHostOpen {
		t.Fatalf("expected 'Add Device...' to close dropdown and open Add Remote Host modal")
	}
	app.addHostOpen = false
	tt.Frame()

	// 2. Rule 1: Clean window switches device in-place (current window)
	app.SelectDevice(nas.id, nas.homeDir)
	tt.Frame()
	if len(opened) != 0 {
		t.Fatalf("expected clean window switch to stay in current window, but opened %+v", opened)
	}
	if app.curTab().HostID != nas.id || app.curTab().Dir != nas.homeDir {
		t.Fatalf("expected current window to switch to %s:%s, got %s:%s", nas.id, nas.homeDir, app.curTab().HostID, app.curTab().Dir)
	}
	if !app.IsCleanInitialState() {
		t.Fatalf("expected clean device switch to keep window clean at new device root")
	}
	// Switching again before interacting still switches in-place
	app.SelectDevice(prod.id, prod.homeDir)
	if len(opened) != 0 || app.curTab().HostID != prod.id {
		t.Fatalf("expected second clean switch to stay in current window on %s, got host=%s opened=%+v", prod.id, app.curTab().HostID, opened)
	}

	// 3. Rule 2: Once interacted (selection, preview toggle, navigation, filter, new tab), switching opens a new window
	cases := []struct {
		name string
		act  func(a *App, tt *ui.Tester)
	}{
		{"row_click_selection", func(a *App, tt *ui.Tester) { a.handleRowClick(a.curTab(), 0, 0) }},
		{"keyboard_selection", func(a *App, tt *ui.Tester) { tt.Key(0, ui.KeyDown); tt.Frame() }},
		{"toggle_preview", func(a *App, tt *ui.Tester) { tt.Key(0, ui.KeySpace); tt.Frame() }},
		{"navigate_subdir", func(a *App, tt *ui.Tester) { a.navigateTo(a.curTab(), provider.LocalHostID, subDir, "") }},
		{"new_tab", func(a *App, tt *ui.Tester) { tt.Key(ui.Cmd, ui.KeyT); tt.Frame() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, ttr := newTestApp()
			defer a.Close()
			tc.act(a, ttr)
			if a.IsCleanInitialState() {
				t.Fatalf("expected action %s to mark window as interacted", tc.name)
			}
			a.SelectDevice(nas.id, nas.homeDir)
			if len(opened) != 1 || opened[0].hostID != nas.id || opened[0].dir != nas.homeDir {
				t.Fatalf("expected action %s to open %s in a new window, got %+v", tc.name, nas.id, opened)
			}
			if a.curTab().HostID != provider.LocalHostID {
				t.Fatalf("expected original window to stay on local host, got %s", a.curTab().HostID)
			}
		})
	}

	// 4. Settings customization: Current Window mode always switches in-place even after interaction
	aCur, ttCur := newTestApp()
	defer aCur.Close()
	aCur.OpenSettingsModal(SettingsTabGeneral)
	ttCur.Frame()
	ttCur.Advance(320 * time.Millisecond)
	if !ttCur.HasText("Device Switch") || !ttCur.HasText("Smart (Default)") || !ttCur.HasText("Current Window") || !ttCur.HasText("New Window") {
		t.Fatalf("expected settings modal to display device switch customization options")
	}
	if err := ttCur.Click("Current Window"); err != nil {
		t.Fatalf("expected 'Current Window' option in settings modal to be clickable: %v", err)
	}
	ttCur.Frame()
	if aCur.DeviceSwitchMode() != config.DeviceSwitchCurrentWindow {
		t.Fatalf("expected DeviceSwitchMode=%q after click, got %q", config.DeviceSwitchCurrentWindow, aCur.DeviceSwitchMode())
	}
	aCur.CloseSettingsModal()
	aCur.handleRowClick(aCur.curTab(), 0, 0) // interact
	aCur.SelectDevice(nas.id, nas.homeDir)
	if len(opened) != 0 || aCur.curTab().HostID != nas.id {
		t.Fatalf("expected Current Window mode to switch in-place even after interaction, opened=%+v host=%s", opened, aCur.curTab().HostID)
	}

	// 5. Settings customization: New Window mode always opens a new window even when clean
	aNew, ttNew := newTestApp()
	defer aNew.Close()
	aNew.SetLanguage(i18n.LangZH)
	aNew.OpenSettingsModal(SettingsTabGeneral)
	ttNew.Frame()
	ttNew.Advance(320 * time.Millisecond)
	if !ttNew.HasText("设备切换") || !ttNew.HasText("智能（默认）") || !ttNew.HasText("新窗口") {
		t.Fatalf("expected Chinese settings labels for device switch mode")
	}
	if err := ttNew.Click("新窗口"); err != nil {
		t.Fatalf("expected '新窗口' option to be clickable: %v", err)
	}
	ttNew.Frame()
	aNew.CloseSettingsModal()
	if aNew.DeviceSwitchMode() != config.DeviceSwitchNewWindow {
		t.Fatalf("expected DeviceSwitchMode=%q, got %q", config.DeviceSwitchNewWindow, aNew.DeviceSwitchMode())
	}
	if !aNew.IsCleanInitialState() {
		t.Fatalf("changing settings should not mark window as interacted")
	}
	aNew.SelectDevice(prod.id, prod.homeDir)
	if len(opened) != 1 || opened[0].hostID != prod.id {
		t.Fatalf("expected New Window mode to open new window even when clean, got %+v", opened)
	}
}

func TestRenderSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_SNAPSHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_SNAPSHOT_DIR to render visual UI snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootDir, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	previewDir := filepath.Join(rootDir, "internal", "preview")

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{rootDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Indexer.ScanAll(context.Background())
	if err := eng.Search.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(eng, previewDir)
	tt := ui.NewTester(app.View, 1320, 840)
	tt.SetScale(2)
	tt.Frame()

	savePNG := func(name string) {
		tt.Advance(300 * time.Millisecond)
		img := tt.Image()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Main Dark Monochrome 3-pane window (macOS chrome with 3-color traffic lights)
	app.SetChromePlatform("darwin")
	tt.Frame()
	savePNG("main-dark.png")
	savePNG("main-macos-dark.png")

	// 1a. Top-left Device Selector dropdown open (macOS chrome + sample remote device)
	eng.Registry.Register(&stubRemoteProvider{
		id:      "demo-nas",
		name:    "linux-nas",
		kind:    "daemon",
		homeDir: "/srv/nas",
		online:  true,
	})
	app.deviceMenuOpen = true
	tt.Frame()
	savePNG("device-dropdown-dark.png")
	app.deviceMenuOpen = false

	// 1a-win. Linux / Windows chrome with top-right minimize/maximize/close controls
	app.SetChromePlatform("linux")
	tt.Frame()
	savePNG("main-win-linux-dark.png")
	app.SetChromePlatform("darwin")
	tt.Frame()

	// 1b. Editable Breadcrumb Address Bar state
	app.startPathEdit(app.curTab())
	tt.Frame()
	savePNG("address-edit-dark.png")
	app.cancelPathEdit(app.curTab())
	tt.Frame()

	// 2. Right-click Popover Context Menu on archive.go
	_ = tt.RightClick("archive.go")
	tt.Frame()
	savePNG("context-menu-dark.png")
	tt.CloseMenu()
	tt.Frame()

	// 3. Grid View in dark monochrome (browsing internal/)
	app.navigateTo(app.curTab(), app.curTab().HostID, filepath.Join(rootDir, "internal"), "")
	app.SetViewMode(ViewGrid)
	if tab := app.curTab(); len(tab.Filtered) > 0 {
		app.selectPathInTab(tab, tab.Filtered[0].Path)
	}
	tt.Frame()
	savePNG("grid-view-dark.png")

	// 4. Quick-Jump Fuzzy Search Modal with matched character highlights ("int/pv")
	app.SetViewMode(ViewList)
	app.navigateTo(app.curTab(), app.curTab().HostID, previewDir, "")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	app.quickQuery = "int/pv"
	app.runQuickSearch()
	tt.Frame()
	savePNG("quick-jump-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6b. v0.3 Add Remote Host Modal (Daemon / SSH)
	app.openAddHostModal()
	tt.Frame()
	savePNG("add-host-modal-dark.png")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// 6c. Multi-Select & Keyboard Shortcuts Cheat Sheet Modal
	app.selectAllInTab(app.curTab())
	tt.Frame()
	savePNG("multiselect-dark.png")
	app.curTab().clearSelection()

	app.shortcutsOpen = true
	tt.Frame()
	savePNG("shortcuts-modal-dark.png")
	app.shortcutsOpen = false
	tt.Frame()

	// 7. Image Gallery Grid View + Right-Pane Native Image Inspector (browsing docs/screenshots/)
	shotsDir := filepath.Join(rootDir, "docs", "screenshots")
	app.navigateTo(app.curTab(), app.curTab().HostID, shotsDir, "")
	app.SetViewMode(ViewGrid)
	tt.Frame()
	savePNG("image-gallery-dark.png")

	// 8. Light Monochrome + Split Preview
	app.SetViewMode(ViewList)
	app.navigateTo(app.curTab(), app.curTab().HostID, previewDir, "")
	app.toggleTheme()
	app.splitPreviewTab(0, 0, SplitHorizontal)
	tt.Frame()
	savePNG("main-light-split.png")

	// 9. Simplified Chinese (zh-CN) Dark Mode + Device Dropdown + Settings + Shortcuts Modal
	app.closeActivePreviewTab()
	app.toggleTheme() // back to dark
	app.SetLanguage(i18n.LangZH)
	app.SetChromePlatform("darwin")
	tt.Frame()
	savePNG("main-zh-dark.png")
	app.deviceMenuOpen = true
	tt.Frame()
	savePNG("device-dropdown-zh-dark.png")
	app.deviceMenuOpen = false
	app.SetChromePlatform("linux")
	tt.Frame()
	savePNG("main-zh-win-linux-dark.png")
	app.SetChromePlatform("darwin")
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	savePNG("settings-general-zh-dark.png")
	app.settingsLangOpen = true
	tt.Frame()
	savePNG("settings-lang-open-zh-dark.png")
	app.settingsLangOpen = false
	app.settingsTab = SettingsTabAppearance
	tt.Frame()
	savePNG("settings-appearance-zh-dark.png")
	app.SetThemeMode(config.ThemeLight)
	tt.Frame()
	savePNG("settings-appearance-zh-light.png")
	app.SetThemeMode(config.ThemeDark)
	app.CloseSettingsModal()
	app.shortcutsQuery = ""
	app.shortcutsOpen = true
	tt.Frame()
	savePNG("shortcuts-zh-dark.png")
	app.shortcutsOpen = false
}

func TestSettingsModalGeneralAndAppearance(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "note.txt"), []byte("hello"), 0o644)

	// Verify system language default (zh) and fallback (en)
	t.Setenv("SONAR_LANG", "zh_CN.UTF-8")
	if got := i18n.New(config.Default().Language).Lang(); got != i18n.LangZH {
		t.Fatalf("expected default language to resolve from system locale to %s, got %s", i18n.LangZH, got)
	}
	t.Setenv("SONAR_LANG", "fr_FR.UTF-8")
	if got := i18n.New(config.Default().Language).Lang(); got != i18n.LangEN {
		t.Fatalf("expected unsupported system locale to fall back to %s, got %s", i18n.LangEN, got)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	if cfg.Theme != config.ThemeSystem {
		t.Fatalf("expected config.Default().Theme=%q, got %q", config.ThemeSystem, cfg.Theme)
	}

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	sysDark := true
	app := NewApp(eng, tmp)
	defer app.Close()
	app.SetSystemDarkProvider(func() bool { return sysDark })

	peer := NewApp(eng, tmp)
	defer peer.Close()
	peer.SetSystemDarkProvider(func() bool { return sysDark })
	app.SetOnPrefsChanged(func() { peer.SyncFromConfig() })

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Top toolbar should not contain removed theme/language pills; sidebar should have Settings button
	if tt.HasText("Light") || tt.HasText("Dark") || tt.HasText("中文") {
		t.Fatalf("expected theme/language quick pills to be removed from main toolbar")
	}
	if !tt.HasText("Settings") {
		t.Fatalf("expected bottom-left Settings button in sidebar")
	}

	// Click bottom-left Settings button to open Settings page on General
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("expected sidebar Settings button to be clickable: %v", err)
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if !app.settingsOpen || app.settingsTab != SettingsTabGeneral {
		t.Fatalf("expected Settings modal open on General, got open=%v tab=%q", app.settingsOpen, app.settingsTab)
	}
	if !tt.HasText("General") || !tt.HasText("Appearance") || !tt.HasText("Devices") ||
		!tt.HasText("Connect") || !tt.HasText("Shortcuts") || !tt.HasText("About") {
		t.Fatalf("expected the six remaining settings categories")
	}
	for _, text := range tt.Texts() {
		if strings.TrimSpace(text) == "AI" {
			t.Fatalf("expected retired AI settings category to be absent")
		}
	}
	if tt.HasText(formattedVersionShort()) {
		t.Fatalf("expected version info to be moved out of General into About")
	}

	// Open language select dropdown and switch to 中文 (fixed native option label)
	if err := tt.Click("English"); err != nil {
		t.Fatalf("expected language Select trigger 'English' to be clickable: %v", err)
	}
	tt.Frame()
	if !app.settingsLangOpen || !tt.HasText("中文") {
		t.Fatalf("expected language Select dropdown to open with native '中文' option")
	}
	tt.Advance(450 * time.Millisecond)
	if err := tt.Click("中文"); err != nil {
		t.Fatalf("expected '中文' option to be selectable: %v", err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if app.Language() != i18n.LangZH || peer.Language() != i18n.LangZH {
		t.Fatalf("expected both app and peer window to switch to zh-CN, got app=%s peer=%s", app.Language(), peer.Language())
	}
	if !tt.HasText("通用") || !tt.HasText("外观") || !tt.HasText("关于") {
		t.Fatalf("expected Chinese labels after selecting 中文")
	}

	// Switch to About (关于) category and verify moved version row + copy action
	if err := tt.Click("关于"); err != nil {
		t.Fatalf("expected '关于' category to be clickable: %v", err)
	}
	tt.Frame()
	if app.settingsTab != SettingsTabAbout || !tt.HasText("版本") || !tt.HasText(formattedVersionShort()) {
		t.Fatalf("expected About tab with moved version info")
	}
	if err := tt.Click(formattedVersionShort()); err != nil {
		t.Fatalf("expected version row in About to be clickable: %v", err)
	}
	tt.Frame()
	if app.statusNote != "已复制版本信息" {
		t.Fatalf("expected copied version status note, got %q", app.statusNote)
	}

	// Switch to Appearance (外观) category and test System / Light / Dark
	if err := tt.Click("外观"); err != nil {
		t.Fatalf("expected '外观' category to be clickable: %v", err)
	}
	tt.Frame()
	if app.settingsTab != SettingsTabAppearance || !tt.HasText("跟随系统") || !tt.HasText("深色") || !tt.HasText("浅色") {
		t.Fatalf("expected Appearance tab with System/Dark/Light theme options")
	}

	// System mode dynamically follows OS appearance
	sysDark = false
	app.RefreshSystemTheme()
	tt.Frame()
	if app.palette.Dark {
		t.Fatalf("expected system mode to resolve to light palette when OS is light")
	}
	sysDark = true
	app.RefreshSystemTheme()
	tt.Frame()
	if !app.palette.Dark {
		t.Fatalf("expected system mode to resolve to dark palette when OS is dark")
	}

	// Click explicit Light (浅色) and verify peer sync
	if err := tt.Click("浅色"); err != nil {
		t.Fatalf("expected '浅色' button to be clickable: %v", err)
	}
	tt.Frame()
	if app.ThemeMode() != config.ThemeLight || app.palette.Dark || peer.ThemeMode() != config.ThemeLight || peer.palette.Dark {
		t.Fatalf("expected explicit light theme synced across windows")
	}

	// Click explicit System (跟随系统) again
	if err := tt.Click("跟随系统"); err != nil {
		t.Fatalf("expected '跟随系统' button to be clickable: %v", err)
	}
	tt.Frame()
	if app.ThemeMode() != config.ThemeSystem || !app.palette.Dark {
		t.Fatalf("expected theme mode back to system (dark), got mode=%q dark=%v", app.ThemeMode(), app.palette.Dark)
	}

	app.CloseSettingsModal()
	tt.Frame()
	if app.settingsOpen {
		t.Fatalf("expected settings modal to be closed")
	}
}

func TestSettingsAboutAndUpdateFlow(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "readme.txt"), []byte("hello"), 0o644)

	// Build a fake Linux release tarball served by httptest
	newBin := []byte("#!/bin/sh\necho sonar-0.4.0\n")
	var tarBuf bytes.Buffer
	gz := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{
		Name:     "sonar-0.4.0-linux-amd64/bin/sonar",
		Mode:     0o755,
		Size:     int64(len(newBin)),
		Typeflag: tar.TypeReg,
	})
	_, _ = tw.Write(newBin)
	_ = tw.Close()
	_ = gz.Close()
	archive := tarBuf.Bytes()
	sumArr := sha256.Sum256(archive)
	sumHex := hex.EncodeToString(sumArr[:])
	assetName := "sonar-0.4.0-linux-amd64.tar.gz"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v0.4.0",
				"html_url": "https://github.com/11ucas/Sonar/releases/tag/v0.4.0",
				"assets": []map[string]any{
					{"name": assetName, "size": len(archive), "browser_download_url": srv.URL + "/asset"},
					{"name": "SHA256SUMS.txt", "browser_download_url": srv.URL + "/sums"},
				},
			})
		case "/sums":
			fmt.Fprintf(w, "%s  %s\n", sumHex, assetName)
		case "/asset":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(archive)))
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	fakeExec := filepath.Join(tmp, "sonar-bin")
	_ = os.WriteFile(fakeExec, []byte("old-0.3.0"), 0o755)
	var relaunched atomic.Bool

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Updater = updater.New(updater.Options{
		CurrentVersion: "0.3.0",
		APIURL:         srv.URL + "/latest",
		GOOS:           "linux",
		GOARCH:         "amd64",
		HTTPClient:     srv.Client(),
		ReloadDelay:    -1,
		ExecPathFn:     func() (string, error) { return fakeExec, nil },
		RelaunchFn:     func() { relaunched.Store(true) },
	})

	app := NewApp(eng, tmp)
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Before update check: no "新版本" capsule next to "设置"
	if !tt.HasText("设置") {
		t.Fatalf("expected sidebar Settings button in zh-CN")
	}
	if tt.HasText("新版本") {
		t.Fatalf("did not expect '新版本' capsule before an update is available")
	}

	saveShot := func(name string) {
		dir := os.Getenv("SONAR_UPDATE_SHOT_DIR")
		if dir == "" {
			return
		}
		_ = os.MkdirAll(dir, 0o755)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("create shot %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode shot %s: %v", name, err)
		}
	}

	// Discover new version v0.4.0 -> sidebar displays tech-blue "新版本" capsule
	if _, err := eng.Updater.Check(context.Background(), false); err != nil {
		t.Fatalf("updater Check failed: %v", err)
	}
	tt.Frame()
	if !tt.HasText("新版本") {
		t.Fatalf("expected '新版本' capsule next to '设置' when update is available")
	}
	saveShot("01-sidebar-new-version-pill.png")

	// Clicking "设置" opens General tab
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	tt.Frame()
	if !app.settingsOpen || app.settingsTab != SettingsTabGeneral {
		t.Fatalf("expected clicking 设置 to open General tab, got open=%v tab=%q", app.settingsOpen, app.settingsTab)
	}
	app.CloseSettingsModal()
	tt.Frame()

	// Clicking "新版本" capsule opens About tab directly with Update button
	if err := tt.Click("新版本"); err != nil {
		t.Fatalf("click 新版本 capsule: %v", err)
	}
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	if !app.settingsOpen || app.settingsTab != SettingsTabAbout {
		t.Fatalf("expected clicking 新版本 capsule to open About tab, got open=%v tab=%q", app.settingsOpen, app.settingsTab)
	}
	if !tt.HasText("发现新版本 v0.4.0") || !tt.HasText("立即更新") {
		t.Fatalf("expected new version title and update button in About tab")
	}
	saveShot("02-settings-about-available.png")

	// Verify circular progress ring renders cleanly during download state (64%)
	savedAvailable := eng.Updater.State()
	eng.Updater.SetStateForTesting(updater.State{
		Status:          updater.StatusDownloading,
		CurrentVersion:  "0.3.0",
		Latest:          savedAvailable.Latest,
		Progress:        0.64,
		DownloadedBytes: 12800000,
		TotalBytes:      20000000,
	})
	tt.Frame()
	if !tt.HasText("正在下载 v0.4.0…") || !tt.HasText("64%") {
		t.Fatalf("expected circular progress ring with 64%% and download label")
	}
	// Render raster snapshot to ensure custom Draw circular progress ring paints cleanly without panic
	if img := tt.Image(); img == nil || img.Bounds().Empty() {
		t.Fatalf("expected non-empty rendered image for circular progress ring")
	}
	saveShot("03-settings-about-downloading-ring.png")

	// Restore available state, click "立即更新" -> downloads, verifies SHA256, replaces binary, reloads
	eng.Updater.SetStateForTesting(savedAvailable)
	tt.Frame()
	if err := tt.Click("立即更新"); err != nil {
		t.Fatalf("click 立即更新: %v", err)
	}
	tt.Frame()

	deadline := time.Now().Add(5 * time.Second)
	for !relaunched.Load() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !relaunched.Load() {
		t.Fatalf("expected relaunch callback to fire after clicking update, state=%+v", eng.Updater.State())
	}
	tt.Frame()
	if !tt.HasText("更新完毕，正在重启…") {
		t.Fatalf("expected restarting completion UI state")
	}
	gotBin, err := os.ReadFile(fakeExec)
	if err != nil || !bytes.Equal(gotBin, newBin) {
		t.Fatalf("expected replaced binary after UI-triggered update, err=%v", err)
	}
}

func TestCloseTabThenWindowShortcutAndMenu(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "hello.txt"), []byte("hello"), 0o644)

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewApp(eng, tmp)
	defer app.Close()

	closedCount := 0
	app.SetCloseWindowHandler(func() {
		closedCount++
	})

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Start with 1 tab -> Cmd+T twice -> 3 tabs
	tt.Key(ui.Cmd, ui.KeyT)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyT)
	tt.Frame()
	if app.totalTabCount() != 3 {
		t.Fatalf("expected 3 tabs after two Cmd+T presses, got %d", app.totalTabCount())
	}

	// Cmd+Shift+W closes active preview tab only, never workspace tab or window
	tt.Key(ui.Cmd|ui.Shift, ui.KeyW)
	tt.Frame()
	if app.totalTabCount() != 3 || closedCount != 0 {
		t.Fatalf("expected Cmd+Shift+W not to close workspace tab or window, got tabs=%d closed=%d", app.totalTabCount(), closedCount)
	}

	// Cmd+W closes active tab (3 -> 2 -> 1) without closing the window
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if app.totalTabCount() != 2 || closedCount != 0 {
		t.Fatalf("expected 2 tabs and window still open, got tabs=%d closed=%d", app.totalTabCount(), closedCount)
	}

	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if app.totalTabCount() != 1 || closedCount != 0 {
		t.Fatalf("expected 1 tab and window still open, got tabs=%d closed=%d", app.totalTabCount(), closedCount)
	}

	// Cmd+W on the last remaining tab closes the window
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if app.totalTabCount() != 1 || closedCount != 1 {
		t.Fatalf("expected Cmd+W on last tab to close window once, got tabs=%d closed=%d", app.totalTabCount(), closedCount)
	}

	// Same progression via macOS File menu handlers: OpenNewTab + CloseActiveTabOrWindow
	app.OpenNewTab()
	if app.totalTabCount() != 2 {
		t.Fatalf("expected 2 tabs after OpenNewTab, got %d", app.totalTabCount())
	}
	app.CloseActiveTabOrWindow()
	if app.totalTabCount() != 1 || closedCount != 1 {
		t.Fatalf("expected CloseActiveTabOrWindow with 2 tabs to close only tab, got tabs=%d closed=%d", app.totalTabCount(), closedCount)
	}
	app.CloseActiveTabOrWindow()
	if closedCount != 2 {
		t.Fatalf("expected CloseActiveTabOrWindow on last tab to close window, got closed=%d", closedCount)
	}
}

func TestDeferredStartupAndFastDirCount(t *testing.T) {
	tmp := t.TempDir()
	sub := filepath.Join(tmp, "many")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("f_%02d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	// Deferred startup must construct immediately with DirLoading=true without
	// synchronously listing the initial directory.
	app := NewAppForHostDeferred(eng, provider.LocalHostID, tmp)
	if !app.curTab().DirLoading {
		t.Fatalf("expected initial tab DirLoading=true before deferred load")
	}
	if len(app.curTab().Entries) != 0 {
		t.Fatalf("expected no synchronous dir listing during deferred construction, got %d entries", len(app.curTab().Entries))
	}
	if app.CanvasBackgroundHex() == "" {
		t.Fatalf("expected non-empty CanvasBackgroundHex")
	}

	firstFrames := 0
	app.SetOnFirstFrame(func() { firstFrames++ })
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	tt.Frame()
	if firstFrames != 1 {
		t.Fatalf("expected SetOnFirstFrame to fire exactly once, got %d", firstFrames)
	}

	// Fast directory item counter counts local entries without statting children.
	cnt, trunc, err := countDirEntriesFast(context.Background(), nil, provider.LocalHostID, sub)
	if err != nil {
		t.Fatal(err)
	}
	if cnt != 12 || trunc {
		t.Fatalf("expected count=12 trunc=false, got count=%d trunc=%v", cnt, trunc)
	}
	if got := app.formatDirSummary(10000, true); !strings.Contains(got, "10,000+") {
		t.Fatalf("expected truncated dir summary to contain 10,000+, got %q", got)
	}
}

func TestFormatCompactCountAndSidebarPill(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{259, "259"},
		{999, "999"},
		{1_000, "1K"},
		{1_049, "1K"},
		{1_050, "1.1K"},
		{5_799, "5.8K"},
		{9_950, "10K"},
		{24_718, "24.7K"},
		{99_949, "99.9K"},
		{99_950, "100K"},
		{204_883, "205K"},
		{688_477, "688K"},
		{999_499, "999K"},
		{999_500, "1M"},
		{1_234_567, "1.2M"},
		{24_700_000, "24.7M"},
		{204_883_000, "205M"},
		{999_500_000, "1B"},
		{1_500_000_000, "1.5B"},
		{2_000_000_000, "2B"},
	}
	for _, tc := range cases {
		if got := formatCompactCount(tc.in); got != tc.want {
			t.Errorf("formatCompactCount(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}

	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	eng.Registry.Register(newFakeNativeProvider(nil))
	app := NewApp(eng, tmp)
	defer app.Close()
	app.nativeTags = []store.NativeTagSummary{
		{Key: "docs", Name: "Work Docs", Count: 204883},
		{Key: "finance", Name: "Finance", Count: 259},
		{Key: "code", Name: "Code Projects", Count: 1_250_000},
		{Key: "media", Name: "Media", Count: 2_300_000_000},
	}
	app.nativeTagsHost = provider.LocalHostID
	app.nativeTagsLoaded = true
	app.nativeTagsLoading = false

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, want := range []string{"205K", "259", "1.3M", "2.3B"} {
		if !tt.HasText(want) {
			t.Fatalf("expected sidebar tag count pill %q to be rendered", want)
		}
	}
	if tt.HasText("204883") || tt.HasText("1250000") {
		t.Fatalf("expected raw large tag counts not to be rendered directly in sidebar")
	}

	// Clicking directly on the formatted count pill must still navigate to that tag.
	if err := tt.Click("205K"); err != nil {
		t.Fatalf("expected count pill to be clickable: %v", err)
	}
	tt.Frame()
	if app.curTab().CategoryID != nativeTagCategoryID("docs") {
		t.Fatalf("expected clicking count pill to select the docs tag, got %q", app.curTab().CategoryID)
	}
}

func TestQuickJumpAsyncSearchNonBlockingAndStaleDiscard(t *testing.T) {
	tmp := t.TempDir()
	alpha := filepath.Join(tmp, "alpha_report.md")
	beta := filepath.Join(tmp, "beta_service.go")
	if err := os.WriteFile(alpha, []byte("# Alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beta, []byte("package beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Search.ConfigureSystemSearch(nil)
	eng.Search.SetAppDiscoverFn(func(string) []search.InstalledApp { return nil })
	eng.Search.RecordVisit(context.Background(), provider.LocalHostID, filepath.Join(tmp, "alpha_report.md"))

	app := NewApp(eng, tmp)
	defer app.Close()

	var queued []func()
	app.quickSearchAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Opening Quick-Jump loads recent paths without blocking the animation.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("expected Cmd+K to open Quick-Jump")
	}
	if len(queued) != 1 || !app.quickSearching {
		t.Fatalf("expected recent paths to load asynchronously, queued=%d searching=%v", len(queued), app.quickSearching)
	}
	queued[0]()
	queued = nil
	if len(app.quickHits) == 0 {
		t.Fatal("expected a recently visited path")
	}

	// 2. Typing non-empty queries runs asynchronously and discards stale superseded responses.
	app.quickHits = nil
	app.quickQuery = "alpha"
	tt.Frame()
	if !app.quickSearching || len(queued) != 1 {
		t.Fatalf("expected async search queued for alpha, searching=%v queued=%d", app.quickSearching, len(queued))
	}

	// Supersede with "beta" before "alpha" resolves.
	app.quickQuery = "beta"
	tt.Frame()
	if len(queued) != 2 {
		t.Fatalf("expected 2nd async search queued for beta, got %d", len(queued))
	}

	// Flushing stale "alpha" must NOT populate hits or clear quickSearching.
	queued[0]()
	if !app.quickSearching || len(app.quickHits) != 0 {
		t.Fatalf("stale alpha result must be ignored: searching=%v hits=%d", app.quickSearching, len(app.quickHits))
	}

	// Flushing current "beta" resolves hits cleanly.
	queued[1]()
	tt.Frame()
	if app.quickSearching || len(app.quickHits) == 0 || app.quickHits[0].Name != "beta_service.go" {
		t.Fatalf("expected beta_service.go hit after flush, searching=%v hits=%+v", app.quickSearching, app.quickHits)
	}

	// 3. Closing Quick-Jump cancels in-flight searches so late completions do not mutate state.
	app.quickQuery = "alpha"
	tt.Frame()
	if len(queued) != 3 {
		t.Fatalf("expected 3rd async search queued, got %d", len(queued))
	}
	app.closeQuickJump()
	queued[2]()
	if app.quickSearching || len(app.quickHits) != 0 {
		t.Fatalf("closed modal must ignore late search completion")
	}
}

func TestQuickSearchDebounceCoalescesTyping(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "alpha_report.md"), []byte("# Alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Search.ConfigureSystemSearch(nil)
	eng.Search.SetAppDiscoverFn(func(string) []search.InstalledApp { return nil })
	eng.Search.RecordVisit(context.Background(), provider.LocalHostID, filepath.Join(tmp, "alpha_report.md"))

	app := NewApp(eng, tmp)
	defer app.Close()
	app.quickSearchDelay = time.Hour

	var queued []func()
	app.quickSearchAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}
	wake := make(chan func(), 4)
	app.quickSearchWake = func(fn func()) {
		wake <- fn
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if len(queued) != 1 {
		t.Fatalf("expected one recent paths request, queued=%d", len(queued))
	}
	queued[0]()
	(<-wake)()
	queued = nil
	if !app.quickOpen || len(app.quickHits) == 0 {
		t.Fatalf("expected Quick-Jump to open with recent paths, open=%v hits=%d", app.quickOpen, len(app.quickHits))
	}
	settled := len(app.quickHits)

	// Deleting back to the last committed query before the delay must not search.
	app.quickQuery = "a"
	tt.Frame()
	app.quickQuery = ""
	tt.Frame()
	if app.quickSearchTimer != nil || len(queued) != 0 || app.quickSearching || len(app.quickHits) != settled {
		t.Fatalf("reverted query still pending or searched: pending=%v queued=%d searching=%v hits=%d",
			app.quickSearchTimer != nil, len(queued), app.quickSearching, len(app.quickHits))
	}

	app.quickQuery = "a"
	tt.Frame()
	app.quickSearchDelay = 40 * time.Millisecond
	app.quickQuery = "al"
	tt.Frame()
	if len(queued) != 0 || app.quickSearching || len(app.quickHits) != settled {
		t.Fatalf("typing must keep the current results until the pause: queued=%d searching=%v hits=%d", len(queued), app.quickSearching, len(app.quickHits))
	}

	select {
	case fn := <-wake:
		fn()
	case <-time.After(time.Second):
		t.Fatal("debounced search did not run")
	}
	if len(queued) != 1 {
		t.Fatalf("expected one coalesced search for al, queued=%d", len(queued))
	}
	if app.quickSearchTimer != nil {
		t.Fatal("debounced search left a pending timer")
	}

	// Changing the query cancels the in-flight search for al. Returning to al
	// before the new debounce ends must queue another search for it.
	app.quickSearchDelay = time.Hour
	app.quickQuery = "alp"
	tt.Frame()
	app.quickSearchDelay = 40 * time.Millisecond
	app.quickQuery = "al"
	tt.Frame()
	queued[0]()
	(<-wake)() // Ignore the completion of the canceled query.
	select {
	case fn := <-wake:
		fn()
	case <-time.After(time.Second):
		t.Fatal("returning to the canceled query did not start a new search")
	}
	if len(queued) != 2 {
		t.Fatalf("expected a replacement search for al, queued=%d", len(queued))
	}
	queued[1]()
	(<-wake)()

	// Pressing Enter before the debounce fires should search the new query.
	app.quickSearchDelay = time.Hour
	app.quickQuery = "alpha_report.md"
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.quickOpen || len(queued) != 3 {
		t.Fatalf("expected Enter to start the pending search, open=%v queued=%d", app.quickOpen, len(queued))
	}
	queued[2]()
	(<-wake)()
	if len(app.quickHits) != 1 || app.quickHits[0].Name != "alpha_report.md" {
		t.Fatalf("expected a match for alpha_report.md, got query=%q hits=%+v", app.quickQuery, app.quickHits)
	}
}

func TestQuickJumpKeyboardNavigationAndSelection(t *testing.T) {
	tmp := t.TempDir()
	for _, dir := range []string{"dir_alpha", "dir_beta", "dir_gamma"} {
		if err := os.MkdirAll(filepath.Join(tmp, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Search.ConfigureSystemSearch(nil)

	app := NewApp(eng, tmp)
	defer app.Close()

	var launchedPath string
	app.openPathFn = func(path string) error {
		launchedPath = path
		return nil
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Open Quick-Jump via Cmd+K and type query directly into auto-focused input.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen || app.quickSelected != 0 {
		t.Fatalf("expected Quick-Jump open with selection 0, open=%v sel=%d", app.quickOpen, app.quickSelected)
	}

	tt.Type("dir_")
	tt.Frame()
	if app.quickQuery != "dir_" {
		t.Fatalf("expected Quick-Jump input to receive typed query 'dir_', got %q", app.quickQuery)
	}
	if len(app.quickHits) < 3 {
		t.Fatalf("expected at least 3 directory hits for 'dir_', got %d", len(app.quickHits))
	}
	if app.quickSelected != 0 {
		t.Fatalf("expected query update to reset quickSelected to 0, got %d", app.quickSelected)
	}

	// 2. Navigate down and up with Arrow keys and Ctrl+N / Ctrl+P.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSelected != 1 {
		t.Fatalf("expected KeyDown to move selection to 1, got %d", app.quickSelected)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSelected != 2 {
		t.Fatalf("expected second KeyDown to move selection to 2, got %d", app.quickSelected)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if app.quickSelected != 1 {
		t.Fatalf("expected KeyUp to move selection back to 1, got %d", app.quickSelected)
	}
	tt.Key(ui.Ctrl, ui.KeyP)
	tt.Frame()
	if app.quickSelected != 0 {
		t.Fatalf("expected Ctrl+P to move selection to 0, got %d", app.quickSelected)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if app.quickSelected != 0 {
		t.Fatalf("expected KeyUp at top to clamp at 0, got %d", app.quickSelected)
	}
	tt.Key(ui.Ctrl, ui.KeyN)
	tt.Frame()
	if app.quickSelected != 1 {
		t.Fatalf("expected Ctrl+N to move selection to 1, got %d", app.quickSelected)
	}

	// 3. Press Enter while TextInput is focused to jump to the selected hit.
	chosen := app.quickHits[1]
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("expected Enter to close Quick-Jump modal")
	}
	wantDir := chosen.Path
	if !chosen.IsDir {
		wantDir = filepath.Dir(chosen.Path)
	}
	if app.curTab().Dir != wantDir {
		t.Fatalf("expected Enter to navigate to %q, got %q", wantDir, app.curTab().Dir)
	}

	// 4. Return to the directory with matches, reopen (cleared to initial state), search again, and launch.
	app.navigateTo(app.curTab(), provider.LocalHostID, tmp, "")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen || app.quickSelected != 0 || app.quickQuery != "" {
		t.Fatalf("expected Quick-Jump reopened in initial state, open=%v sel=%d query=%q", app.quickOpen, app.quickSelected, app.quickQuery)
	}
	tt.Type("dir_")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if app.quickSelected != 1 {
		t.Fatalf("expected KeyDown after reopen to select 1, got %d", app.quickSelected)
	}
	launchHit := app.quickHits[1]
	tt.Key(ui.Cmd, ui.KeyEnter)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("expected Cmd+Enter to close Quick-Jump modal")
	}
	if launchedPath != launchHit.Path {
		t.Fatalf("expected Cmd+Enter to launch %q, got %q", launchHit.Path, launchedPath)
	}

	// 5. Cmd+K while open toggles Quick-Jump closed.
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !app.quickOpen {
		t.Fatalf("expected Cmd+K to open Quick-Jump")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if app.quickOpen {
		t.Fatalf("expected second Cmd+K to toggle Quick-Jump closed")
	}
}
