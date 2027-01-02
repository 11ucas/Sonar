package mainwin

import (
	"context"
	"errors"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type stubTreeRemoteProvider struct {
	id      provider.HostID
	name    string
	homeDir string
	mu      sync.Mutex
	dirs    map[string][]provider.Entry
	calls   map[string]int
	errs    map[string]error
}

func (s *stubTreeRemoteProvider) HostID() provider.HostID { return s.id }
func (s *stubTreeRemoteProvider) DisplayName() string     { return s.name }
func (s *stubTreeRemoteProvider) Kind() string            { return "ssh" }
func (s *stubTreeRemoteProvider) HomeDir() string         { return s.homeDir }
func (s *stubTreeRemoteProvider) Online() bool            { return true }
func (s *stubTreeRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}
func (s *stubTreeRemoteProvider) ListDir(_ context.Context, dirPath string) ([]provider.Entry, error) {
	clean := path.Clean(dirPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.calls == nil {
		s.calls = make(map[string]int)
	}
	s.calls[clean]++
	if err := s.errs[clean]; err != nil {
		return nil, err
	}
	ents := s.dirs[clean]
	out := make([]provider.Entry, len(ents))
	copy(out, ents)
	return out, nil
}
func (s *stubTreeRemoteProvider) callCount(dirPath string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[path.Clean(dirPath)]
}
func (s *stubTreeRemoteProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	return provider.Entry{HostID: s.id, Path: p, Name: path.Base(p), IsDir: true}, nil
}
func (s *stubTreeRemoteProvider) OpenRead(_ context.Context, _ string, _ provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, os.ErrNotExist
}
func (s *stubTreeRemoteProvider) WriteFile(_ context.Context, _ string, _ io.Reader, _ time.Time) error {
	return nil
}
func (s *stubTreeRemoteProvider) Mkdir(_ context.Context, _ string) error     { return nil }
func (s *stubTreeRemoteProvider) Rename(_ context.Context, _, _ string) error { return nil }
func (s *stubTreeRemoteProvider) Copy(_ context.Context, _, _ string) error   { return nil }
func (s *stubTreeRemoteProvider) MoveToTrash(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (s *stubTreeRemoteProvider) DeletePermanent(_ context.Context, _ string) error { return nil }

func newTestAppForTree(t *testing.T, startDir string) (*App, *engine.Engine) {
	t.Helper()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.ShowHidden = false
	cfg.IndexRoots = []string{startDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	return NewApp(eng, startDir), eng
}

func TestFolderSortByAddedTime(t *testing.T) {
	root := t.TempDir()
	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	tab := app.curTab()
	tab.ViewMode = ViewList
	tab.dirSkeleton.reset()
	older := time.Date(2024, 3, 4, 5, 6, 0, 0, time.Local)
	newer := older.Add(time.Hour)
	folder := filepath.Join(root, "folder")
	tab.Entries = []provider.Entry{
		{Path: filepath.Join(root, "unknown"), Name: "unknown"},
		{Path: filepath.Join(root, "z-new"), Name: "z-new", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: newer})},
		{Path: folder, Name: "folder", IsDir: true},
		{Path: filepath.Join(root, "a-new"), Name: "a-new", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: newer})},
		{Path: filepath.Join(root, "old"), Name: "old", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: older})},
	}
	app.applyFilterAndSort(tab)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	assertList := func(want ...string) {
		t.Helper()
		var got []string
		for _, entry := range tab.Filtered {
			got = append(got, entry.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("list order = %v, want %v", got, want)
		}
	}

	click("Date Added")
	assertList("folder", "a-new", "z-new", "old", "unknown")
	if !tt.HasText("Date Added ↓") || !tt.HasText(app.tr.CalendarTime(newer, time.Now())) || !tt.HasText("--") {
		t.Fatal("expected descending sort indicator, calendar time, and missing-time placeholder")
	}
	click("Date Added ↓")
	assertList("folder", "old", "a-new", "z-new", "unknown")

	tab.ViewMode = ViewTree
	tab.TreeExpanded = map[string]bool{folder: true}
	tab.TreeChildren = map[string][]provider.Entry{
		folder: {
			{Path: filepath.Join(folder, "child-new"), Name: "child-new", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: newer})},
			{Path: filepath.Join(folder, "child-unknown"), Name: "child-unknown"},
			{Path: filepath.Join(folder, "child-old"), Name: "child-old", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: older})},
		},
	}
	app.applyFilterAndSort(tab)
	tt.Frame()
	assertTree := func(want ...string) {
		t.Helper()
		var got []string
		for _, row := range tab.TreeRows {
			got = append(got, row.Entry.Name)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("tree order = %v, want %v", got, want)
		}
	}
	assertTree("folder", "child-old", "child-new", "child-unknown", "old", "a-new", "z-new", "unknown")
	click("Date Added ↑")
	assertTree("folder", "child-new", "child-old", "child-unknown", "a-new", "z-new", "old", "unknown")
	if field, desc := app.folderSort(true); field != SortName || desc {
		t.Fatalf("category sort = (%v, %v), want ascending name", field, desc)
	}
}

func TestModifiedTimeColumnIsHidden(t *testing.T) {
	root := t.TempDir()
	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	tab := app.curTab()
	tab.ViewMode = ViewList
	tab.SortField = SortModified
	tab.SortDesc = true
	tab.dirSkeleton.reset()
	tab.Entries = []provider.Entry{
		{
			HostID:  provider.LocalHostID,
			Path:    filepath.Join(root, "missing.md"),
			Name:    "missing.md",
			Ext:     ".md",
			Size:    1,
			ModTime: time.Unix(0, 0),
			Extras:  provider.NewEntryExtras(provider.EntryExtras{AddedTime: time.Now().Add(-time.Hour)}),
		},
		{
			HostID:  provider.LocalHostID,
			Path:    filepath.Join(root, "valid.md"),
			Name:    "valid.md",
			Ext:     ".md",
			Size:    1,
			ModTime: time.Date(2024, 3, 4, 5, 6, 0, 0, time.UTC),
			Extras:  provider.NewEntryExtras(provider.EntryExtras{AddedTime: time.Now().Add(-time.Hour)}),
		},
	}
	app.applyFilterAndSort(tab)

	tt := ui.NewTester(app.View, 1280, 800)
	assertRendered := func(view string) {
		t.Helper()
		tt.Frame()
		if tt.HasText("Modified ↓") || tt.HasText("Modified ↑") {
			t.Fatalf("%s view rendered the modified-time column header", view)
		}
		if tt.HasText("2024-03-04") {
			t.Fatalf("%s view rendered a modified date: %q", view, tt.Texts())
		}
	}

	assertRendered("list")
	tab.ViewMode = ViewTree
	app.applyFilterAndSort(tab)
	assertRendered("tree")
}

func TestGitRepoAutoTreeAndPreferenceRules(t *testing.T) {
	root := t.TempDir()
	plainDir := filepath.Join(root, "plain")
	gitRepo := filepath.Join(root, "myrepo")
	gitSubdir := filepath.Join(gitRepo, "pkg")
	worktreeRepo := filepath.Join(root, "wt-repo")

	for _, d := range []string{plainDir, filepath.Join(gitRepo, ".git"), gitSubdir, worktreeRepo} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(worktreeRepo, ".git"), []byte("gitdir: ../myrepo/.git/worktrees/wt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainDir, "readme.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitSubdir, "mod.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, plainDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Non-git dir starts in default List view.
	if app.curViewMode() != ViewList {
		t.Fatalf("expected plainDir to start in ViewList, got %v", app.curViewMode())
	}

	// Manually switch non-git dir to Grid -> updates preferredViewMode.
	tt.Key(ui.Cmd, ui.Key2)
	tt.Frame()
	if app.curViewMode() != ViewGrid || app.preferredViewMode != ViewGrid {
		t.Fatalf("expected ViewGrid preference, got cur=%v pref=%v", app.curViewMode(), app.preferredViewMode)
	}

	// Enter Git repo root -> auto switches to ViewTree even though showHidden is false.
	app.navigateTo(app.curTab(), provider.LocalHostID, gitRepo, "")
	tt.Frame()
	if !app.curTab().IsGitRepo || app.curViewMode() != ViewTree {
		t.Fatalf("expected git repo root to auto-switch to ViewTree, isGit=%v mode=%v", app.curTab().IsGitRepo, app.curViewMode())
	}

	// View switching inside Git Project mode is locked to ViewTree and does not change preferredViewMode.
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	if app.curViewMode() != ViewTree {
		t.Fatalf("expected ViewTree to remain locked inside git project mode, got %v", app.curViewMode())
	}
	if app.preferredViewMode != ViewGrid {
		t.Fatalf("view switch attempt inside git repo should not change preferredViewMode; got %v", app.preferredViewMode)
	}

	// Entering subdirectory inside git repo (no .git in subdir) reverts to preferredViewMode (ViewGrid).
	app.navigateTo(app.curTab(), provider.LocalHostID, gitSubdir, "")
	tt.Frame()
	if app.curTab().IsGitRepo {
		t.Fatalf("expected subdir without .git not to be treated as git root")
	}
	if app.curViewMode() != ViewGrid {
		t.Fatalf("expected subdir to restore preferred ViewGrid, got %v", app.curViewMode())
	}

	// Entering worktree repo (with .git file) also triggers Tree Mode.
	app.navigateTo(app.curTab(), provider.LocalHostID, worktreeRepo, "")
	tt.Frame()
	if !app.curTab().IsGitRepo || app.curViewMode() != ViewTree {
		t.Fatalf("expected .git file worktree repo to auto-switch to ViewTree")
	}

	// Per-tab independence: open second tab in plainDir -> List/Grid while tab 0 remains Tree.
	nt := app.newWorkspaceTab(provider.LocalHostID, plainDir)
	pane := app.activeDirPane()
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = 1
	app.loadTab(nt)
	tt.Frame()
	if pane.Tabs[0].ViewMode != ViewTree || pane.Tabs[1].ViewMode != ViewGrid {
		t.Fatalf("expected per-tab view modes [Tree, Grid], got [%v, %v]", pane.Tabs[0].ViewMode, pane.Tabs[1].ViewMode)
	}

	// Toggle General setting GitAutoTree off -> immediately switches open git tab off Tree Mode.
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if !tt.HasText(app.t("settings.git_auto_tree")) {
		t.Fatalf("expected General settings modal to show %q toggle", app.t("settings.git_auto_tree"))
	}
	app.SetLanguage(i18n.LangZH)
	tt.Frame()
	if !tt.HasText(app.t("settings.git_auto_tree")) {
		t.Fatalf("expected Chinese General settings modal to show %q", app.t("settings.git_auto_tree"))
	}
	app.SetLanguage(i18n.LangEN)
	app.CloseSettingsModal()

	app.SetGitAutoTree(false)
	tt.Frame()
	if pane.Tabs[0].ViewMode != ViewGrid {
		t.Fatalf("expected disabling GitAutoTree to revert open git tab to preferred ViewGrid, got %v", pane.Tabs[0].ViewMode)
	}
	// Re-navigating into gitRepo with GitAutoTree disabled stays in preferredViewMode.
	app.navigateTo(app.curTab(), provider.LocalHostID, gitRepo, "")
	tt.Frame()
	if app.curViewMode() != ViewGrid {
		t.Fatalf("expected git repo to stay in ViewGrid when GitAutoTree is false, got %v", app.curViewMode())
	}

	// Finder tag collections fall back from ViewTree to ViewList.
	app.SetViewMode(ViewTree)
	app.curTab().CategoryID = nativeTagCategoryID("code")
	if app.effectiveViewMode(app.curTab()) != ViewList {
		t.Fatalf("expected Finder tag view to fall back from ViewTree to ViewList")
	}
}

func TestTreeInteractionsKeyboardFilterAndFileOps(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(root, "src")
	compDir := filepath.Join(srcDir, "components")
	docsDir := filepath.Join(root, "docs")
	for _, d := range []string{compDir, docsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "app.go"), []byte("package src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(compDir, "button.tsx"), []byte("export const B = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "guide.md"), []byte("# Guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false // ensure tt.Click targets Tree View rows rather than sidebar folder shortcuts
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Root is a git repo -> starts in Git Project Tree Mode with hidden files shown (.git, docs, src, main.go)
	if app.curViewMode() != ViewTree {
		t.Fatalf("expected ViewTree")
	}
	if len(app.curTab().TreeRows) != 4 {
		t.Fatalf("expected 4 top-level tree rows (including .git), got %d", len(app.curTab().TreeRows))
	}

	// Single-click "src" selects and expands it (VSCode style).
	if err := tt.Click("src"); err != nil {
		t.Fatalf("failed to click src row: %v", err)
	}
	tt.Frame()
	if !app.curTab().TreeExpanded[srcDir] {
		t.Fatalf("expected single-click on folder to expand src")
	}
	if !tt.HasText("components") || !tt.HasText("app.go") {
		t.Fatalf("expected children of src (components, app.go) to render after expand")
	}

	// Keyboard Right on already-expanded src moves to first child (components).
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	ent, ok := app.selectedEntry(app.curTab())
	if !ok || ent.Name != "components" {
		t.Fatalf("expected Right on expanded src to select components, got %+v", ent)
	}

	// Keyboard Enter on collapsed folder toggles expand.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.curTab().TreeExpanded[compDir] || !tt.HasText("button.tsx") {
		t.Fatalf("expected Enter to expand components and show button.tsx")
	}

	// Move down to button.tsx; Cmd+N creates a new file inside components/ (parent of selected nested file).
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	ent, _ = app.selectedEntry(app.curTab())
	if ent.Name != "button.tsx" {
		t.Fatalf("expected button.tsx selected, got %s", ent.Name)
	}
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Frame()
	if !app.dialogOpen || app.dialogDir != compDir {
		t.Fatalf("expected Cmd+N target dir to be %s, got %s", compDir, app.dialogDir)
	}
	app.dialogInput = "input.tsx"
	app.submitDialog()
	tt.Frame()
	if _, err := os.Stat(filepath.Join(compDir, "input.tsx")); err != nil {
		t.Fatalf("expected input.tsx to be created inside components/: %v", err)
	}
	if !tt.HasText("input.tsx") {
		t.Fatalf("expected newly created input.tsx to appear in expanded tree")
	}

	// Directory search skips expanded descendants, then restores the tree.
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("button")
	if len(app.curTab().TreeRows) != 0 {
		t.Fatalf("directory search included a descendant: %+v", app.curTab().TreeRows)
	}
	tt.Key(0, ui.KeyEscape)
	if app.curTab().SearchOpen || !tt.HasText("button.tsx") {
		t.Fatal("closing search should restore the expanded tree")
	}

	// Keyboard Left on nested file jumps to parent folder (components), then second Left collapses components.
	app.selectPathInTab(app.curTab(), filepath.Join(compDir, "button.tsx"))
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	ent, _ = app.selectedEntry(app.curTab())
	if ent.Name != "components" {
		t.Fatalf("expected Left from button.tsx to jump to parent components, got %s", ent.Name)
	}
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if app.curTab().TreeExpanded[compDir] {
		t.Fatalf("expected second Left to collapse components")
	}

	// Switching Tree -> List -> Tree preserves expanded state (src remains expanded).
	tt.Key(ui.Cmd, ui.Key1)
	tt.Frame()
	tt.Key(ui.Cmd, ui.Key3)
	tt.Frame()
	if !app.curTab().TreeExpanded[srcDir] {
		t.Fatalf("expected switching List/Tree in same dir to preserve expanded state")
	}

	// In Dev Mode, opening docs creates a pinned folder preview tab instead of navigating into it.
	app.selectPathInTab(app.curTab(), docsDir)
	app.openEntry(app.curTab(), provider.Entry{HostID: provider.LocalHostID, Path: docsDir, Name: "docs", IsDir: true})
	tt.Frame()
	if app.curTab().Dir != root {
		t.Fatalf("expected Dev Mode openEntry to stay in %s, got %s", root, app.curTab().Dir)
	}
	if app.curTab().PreviewRoot == nil {
		t.Fatalf("expected folder preview tab in Dev Mode")
	}
	foundDocsTab := false
	app.curTab().PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
		if pt != nil && pt.Path == docsDir && pt.Pinned {
			foundDocsTab = true
		}
	})
	if !foundDocsTab {
		t.Fatalf("expected pinned folder preview tab for %s", docsDir)
	}
}

func TestTreeRemoteOnDemandLoadingAndCaching(t *testing.T) {
	root := t.TempDir()
	app, eng := newTestAppForTree(t, root)

	remoteID := provider.HostID("ssh-prod")
	stub := &stubTreeRemoteProvider{
		id:      remoteID,
		name:    "prod-box",
		homeDir: "/srv/app",
		dirs: map[string][]provider.Entry{
			"/srv/app": {
				{HostID: remoteID, Path: "/srv/app/.git", Name: ".git", IsDir: true, IsHidden: true},
				{HostID: remoteID, Path: "/srv/app/cmd", Name: "cmd", IsDir: true},
				{HostID: remoteID, Path: "/srv/app/broken", Name: "broken", IsDir: true},
				{HostID: remoteID, Path: "/srv/app/go.mod", Name: "go.mod", Ext: ".mod", Size: 120},
			},
			"/srv/app/cmd": {
				{HostID: remoteID, Path: "/srv/app/cmd/main.go", Name: "main.go", Ext: ".go", Size: 400},
			},
		},
		errs: map[string]error{
			"/srv/app/broken": errors.New("permission denied"),
		},
	}
	eng.Registry.Register(stub)

	var pending []func()
	app.treeLoadAsyncFn = func(fn func()) {
		pending = append(pending, fn)
	}

	app.navigateTo(app.curTab(), remoteID, "/srv/app", "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Git auto-tree detected from initial ListDir with zero extra remote calls.
	if app.curViewMode() != ViewTree {
		t.Fatalf("expected remote git repo to enter ViewTree")
	}
	if stub.callCount("/srv/app") != 1 || stub.callCount("/srv/app/cmd") != 0 {
		t.Fatalf("expected lazy loading: root=1 cmd=0, got root=%d cmd=%d",
			stub.callCount("/srv/app"), stub.callCount("/srv/app/cmd"))
	}

	reveals := captureSkeletonReveals(t, app)
	// Expanding /srv/app/cmd shows inline skeletons only after the delay.
	app.expandTreeDir(app.curTab(), "/srv/app/cmd")
	tt.Frame()
	if app.curTab().treeLoads["/srv/app/cmd"] == nil {
		t.Fatalf("expected /srv/app/cmd to be in loading state")
	}
	hasLoadingRow := func() bool {
		for _, r := range app.curTab().TreeRows {
			if r.Kind == TreeRowLoading && r.ParentPath == "/srv/app/cmd" {
				return true
			}
		}
		return false
	}
	if hasLoadingRow() {
		t.Fatal("unexpected inline skeleton before the reveal delay")
	}
	(*reveals)[0]()
	tt.Frame()
	if !hasLoadingRow() {
		t.Fatalf("expected TreeRowLoading skeleton row while remote directory fetch is in flight")
	}
	if tt.HasText("Loading...") {
		t.Fatalf("expected skeleton placeholder instead of literal Loading... text")
	}
	if len(pending) != 1 {
		t.Fatalf("expected 1 pending async load, got %d", len(pending))
	}

	// Complete async fetch -> main.go appears.
	pending[0]()
	pending = nil
	tt.Frame()
	if app.curTab().treeLoads["/srv/app/cmd"] != nil || hasLoadingRow() {
		t.Fatalf("expected loading state cleared after fetch")
	}
	if !tt.HasText("main.go") {
		t.Fatalf("expected remote child main.go after fetch completes")
	}
	if stub.callCount("/srv/app/cmd") != 1 {
		t.Fatalf("expected exactly 1 ListDir call for /srv/app/cmd, got %d", stub.callCount("/srv/app/cmd"))
	}

	// Collapse and re-expand -> served from cache without calling ListDir again.
	app.collapseTreeDir(app.curTab(), "/srv/app/cmd")
	tt.Frame()
	app.expandTreeDir(app.curTab(), "/srv/app/cmd")
	tt.Frame()
	if stub.callCount("/srv/app/cmd") != 1 || len(pending) != 0 {
		t.Fatalf("expected cached re-expand with 0 new network calls, got calls=%d pending=%d",
			stub.callCount("/srv/app/cmd"), len(pending))
	}

	// Collapsing invalidates both the pending result and any queued reveal.
	tab := app.curTab()
	app.expandTreeDir(tab, "/srv/app/broken")
	app.collapseTreeDir(tab, "/srv/app/broken")
	app.expandTreeDir(tab, "/srv/app/broken")
	(*reveals)[1]()
	pending[0]()
	load := tab.treeLoads["/srv/app/broken"]
	if load == nil || load.skeleton.visible || tab.TreeErrors["/srv/app/broken"] != "" {
		t.Fatal("a collapsed request affected the reopened node")
	}
	// A user-initiated permission failure collapses the node and opens the shared modal.
	pending[1]()
	pending = nil
	tt.Frame()
	if tab.TreeExpanded["/srv/app/broken"] || tab.TreeErrors["/srv/app/broken"] != "" {
		t.Fatal("expected the permission-blocked node to collapse without an inline error")
	}
	if !app.dirPermissionModalOpen || app.dirPermissionModalPath != "/srv/app/broken" {
		t.Fatal("expected the permission modal to open for the failed remote expand")
	}
	if !tt.HasText("Permission Denied") || !tt.HasText("Retry") {
		t.Fatal("expected the remote permission modal to offer retry")
	}
	if tt.HasText("Failed to load: permission denied") {
		t.Fatal("raw permission error should not be rendered inline")
	}
	app.closeDirPermissionModal()
	tt.Frame()
	if tab.TreeExpanded["/srv/app/broken"] {
		t.Fatal("closing the permission modal must leave the node collapsed")
	}
}

func TestTreeSymlinkCycleProtection(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	loopLink := filepath.Join(sub, "loop")
	if err := os.Symlink(root, loopLink); err != nil {
		t.Skipf("symlinks unsupported on this platform: %v", err)
	}

	app, _ := newTestAppForTree(t, root)
	app.SetViewMode(ViewTree)
	app.expandTreeDir(app.curTab(), sub)
	app.expandTreeDir(app.curTab(), loopLink)

	// Should terminate immediately without exploding row count.
	if len(app.curTab().TreeRows) > 10 {
		t.Fatalf("expected symlink cycle guard to prevent infinite expansion, got %d rows", len(app.curTab().TreeRows))
	}
}

func TestDoubleClickAndCollapseDoNotPanic(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	alphaDir := filepath.Join(root, "alpha")
	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(alphaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaDir, "child1.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaDir, "child2.go"), []byte("package a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "zzz.txt"), []byte("tail\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, root)
	app.showSidebar = false
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Tree Mode: expand alpha (index 0) and then collapse it via single click while siblings exist below.
	if err := tt.Click("alpha"); err != nil {
		t.Fatalf("click expand alpha failed: %v", err)
	}
	tt.Frame()
	if !app.curTab().TreeExpanded[alphaDir] || len(app.curTab().TreeRows) != 6 {
		t.Fatalf("expected alpha expanded with 6 rows (including .git), got expanded=%v rows=%d",
			app.curTab().TreeExpanded[alphaDir], len(app.curTab().TreeRows))
	}
	tt.Advance(600 * time.Millisecond) // ensure next click is a fresh single-click, not double-click
	if err := tt.Click("alpha"); err != nil {
		t.Fatalf("click collapse alpha failed: %v", err)
	}
	tt.Frame()
	if app.curTab().TreeExpanded[alphaDir] || len(app.curTab().TreeRows) != 4 {
		t.Fatalf("expected alpha collapsed cleanly with 4 rows (including .git), got expanded=%v rows=%d",
			app.curTab().TreeExpanded[alphaDir], len(app.curTab().TreeRows))
	}

	// 2. Tree Mode in Dev Mode: double-click empty folder opens a folder preview tab without leaving root.
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("empty"); err != nil {
		t.Fatalf("first click on empty failed: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click("empty"); err != nil {
		t.Fatalf("second click (double-click) on empty failed: %v", err)
	}
	tt.Frame()
	if app.curTab().Dir != root {
		t.Fatalf("expected Dev Mode Tree double-click to stay in %s, got %s", root, app.curTab().Dir)
	}
	if app.curTab().TreeExpanded[emptyDir] {
		t.Fatalf("expected double-click on empty folder to keep tree expansion unchanged")
	}
	foundEmptyPreview := false
	if app.curTab().PreviewRoot != nil {
		app.curTab().PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt != nil && pt.Path == emptyDir && pt.Pinned {
				foundEmptyPreview = true
			}
		})
	}
	if !foundEmptyPreview {
		t.Fatalf("expected pinned folder preview tab for %s", emptyDir)
	}

	// 3. List Mode: disable auto Dev Mode, double-click empty folder without panic.
	app.SetGitAutoTree(false)
	tt.Frame()
	app.SetViewMode(ViewList)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	rEmpty, ok := tt.Find("empty")
	if !ok {
		t.Fatalf("list could not find empty row")
	}
	emptyX, emptyY := rEmpty.X+20, rEmpty.Y+rEmpty.H/2
	tt.ClickAt(emptyX, emptyY)
	tt.Advance(50 * time.Millisecond)
	tt.ClickAt(emptyX, emptyY)
	tt.Frame()
	if app.curTab().Dir != emptyDir {
		t.Fatalf("expected List Mode double-click to navigate into %s, got %s", emptyDir, app.curTab().Dir)
	}

	// 4. Grid Mode: navigate back to root, switch to Grid Mode, double-click empty dir without panic.
	app.goBack(app.curTab())
	app.SetViewMode(ViewGrid)
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	rGridEmpty, ok := tt.Find("empty")
	if !ok {
		t.Fatalf("grid could not find empty card")
	}
	gridX, gridY := rGridEmpty.X+rGridEmpty.W/2, rGridEmpty.Y+rGridEmpty.H/2
	tt.ClickAt(gridX, gridY)
	tt.Advance(50 * time.Millisecond)
	tt.ClickAt(gridX, gridY)
	tt.Frame()
	if app.curTab().Dir != emptyDir {
		t.Fatalf("expected Grid Mode double-click to navigate into %s, got %s", emptyDir, app.curTab().Dir)
	}
}

func TestRenderTreeSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_TREE_SNAPSHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_TREE_SNAPSHOT_DIR to render Tree Mode snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	rootDir, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.Theme = config.ThemeDark
	cfg.IndexRoots = []string{rootDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewApp(eng, rootDir)
	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 1320, 840)
	tt.SetScale(2)
	tt.Frame()

	// Root is a git repo -> automatically in Tree Mode; expand nested dirs to showcase hierarchy.
	internalDir := filepath.Join(rootDir, "internal")
	configDir := filepath.Join(internalDir, "config")
	uiDir := filepath.Join(internalDir, "ui")
	mainwinDir := filepath.Join(uiDir, "mainwin")
	app.expandTreeDir(app.curTab(), internalDir)
	app.expandTreeDir(app.curTab(), configDir)
	app.expandTreeDir(app.curTab(), uiDir)
	app.expandTreeDir(app.curTab(), mainwinDir)
	app.selectPathInTab(app.curTab(), filepath.Join(mainwinDir, "tree.go"))
	app.syncPreview()
	tt.Frame()

	savePNG := func(name string) {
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

	savePNG("tree-mode-dark.png")

	app.SetThemeMode(config.ThemeLight)
	tt.Frame()
	savePNG("tree-mode-light.png")

	app.SetThemeMode(config.ThemeDark)
	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	savePNG("settings-general-tree.png")
}

func TestGitAutoTreeDuringAsyncNavigationAndLiveRefresh(t *testing.T) {
	root := t.TempDir()
	plainDir := filepath.Join(root, "plain")
	gitRepo := filepath.Join(root, "repo")
	if err := os.MkdirAll(plainDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(gitRepo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitRepo, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, plainDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if app.curViewMode() != ViewList {
		t.Fatalf("expected initial plainDir in ViewList, got %v", app.curViewMode())
	}

	var queued []func()
	app.dirLoadAsyncFn = func(fn func()) {
		queued = append(queued, fn)
	}

	// 1. Navigate asynchronously into a Git repo while live index/watcher refreshes fire mid-flight.
	app.navigateTo(app.curTab(), provider.LocalHostID, gitRepo, "")
	if !app.curTab().DirLoading || len(queued) != 1 {
		t.Fatalf("expected async dir load queued for gitRepo")
	}

	app.refreshLiveLocalTabs()
	app.refreshDirsIfVisible([]string{gitRepo})
	if !app.curTab().DirLoading {
		t.Fatalf("live refresh must not cancel an in-flight async directory navigation")
	}

	// Complete the async load -> must detect .git and auto-switch to ViewTree.
	queued[0]()
	tt.Frame()
	if !app.curTab().IsGitRepo || app.curViewMode() != ViewTree {
		t.Fatalf("expected async gitRepo navigation to auto-switch to ViewTree, isGit=%v mode=%v", app.curTab().IsGitRepo, app.curViewMode())
	}

	// 2. Navigate back to plainDir and then into gitRepo again; even an explicit reloadVisibleTabs
	// while DirLoading=true must still apply auto view mode.
	app.navigateTo(app.curTab(), provider.LocalHostID, plainDir, "")
	queued[1]()
	if app.curViewMode() != ViewList {
		t.Fatalf("expected plainDir to restore ViewList, got %v", app.curViewMode())
	}

	app.navigateTo(app.curTab(), provider.LocalHostID, gitRepo, "")
	app.reloadVisibleTabs()
	tt.Frame()
	if !app.curTab().IsGitRepo || app.curViewMode() != ViewTree {
		t.Fatalf("expected explicit reload during in-flight gitRepo load to still switch to ViewTree, isGit=%v mode=%v", app.curTab().IsGitRepo, app.curViewMode())
	}
}

func TestSidebarFavoriteOpensGitRepoInTreeMode(t *testing.T) {
	root := t.TempDir()
	plainDir := filepath.Join(root, "plain")
	gitRepo := filepath.Join(root, "myrepo")
	worktreeRepo := filepath.Join(root, "wt-repo")
	parentDir := filepath.Join(root, "projects")
	nestedRepo := filepath.Join(parentDir, "nested")
	for _, d := range []string{plainDir, filepath.Join(gitRepo, ".git"), worktreeRepo, filepath.Join(nestedRepo, ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(gitRepo, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktreeRepo, ".git"), []byte("gitdir: ../myrepo/.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedRepo, "lib.go"), []byte("package nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.ShowHidden = false
	cfg.GitAutoTree = true
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{
		{Path: plainDir, Kind: FavKindCustom, Label: "PlainFav"},
		{Path: gitRepo, Kind: FavKindCustom, Label: "GitFav"},
		{Path: worktreeRepo, Kind: FavKindCustom, Label: "WorktreeFav"},
		{Path: parentDir, Kind: FavKindCustom, Label: "ProjectsFav"},
	}
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })

	app := NewApp(eng, plainDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	clickFav := func(label, wantDir string, wantGit bool, wantMode ViewMode) {
		t.Helper()
		openOnboardingForTest(t, app, tt)
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Frame()
		tab := app.curTab()
		if tab.Dir != wantDir || tab.IsGitRepo != wantGit || app.curViewMode() != wantMode {
			t.Fatalf("after %s: dir=%s git=%v mode=%v, want dir=%s git=%v mode=%v",
				label, tab.Dir, tab.IsGitRepo, app.curViewMode(), wantDir, wantGit, wantMode)
		}
	}

	clickFav("GitFav", gitRepo, true, ViewTree)
	if len(app.curTab().TreeRows) < 2 || app.curTab().TreeRows[0].Entry.Name != ".git" || app.curTab().TreeRows[1].Entry.Name != "main.go" {
		t.Fatalf("expected tree rows [.git, main.go] for git favorite, got %+v", app.curTab().TreeRows)
	}

	clickFav("PlainFav", plainDir, false, ViewList)
	clickFav("WorktreeFav", worktreeRepo, true, ViewTree)

	// A favorite that only contains a repo is not itself a git root.
	clickFav("ProjectsFav", parentDir, false, ViewList)
	app.openEntry(app.curTab(), provider.Entry{HostID: provider.LocalHostID, Path: nestedRepo, Name: "nested", IsDir: true})
	tt.Frame()
	if !app.curTab().IsGitRepo || app.curViewMode() != ViewTree || app.curTab().Dir != nestedRepo {
		t.Fatalf("opening nested repo from a favorite parent: dir=%s git=%v mode=%v",
			app.curTab().Dir, app.curTab().IsGitRepo, app.curViewMode())
	}

	// Async path used by a real window: the click must still land on Tree after the load resolves.
	var queued []func()
	app.dirLoadAsyncFn = func(fn func()) { queued = append(queued, fn) }
	openOnboardingForTest(t, app, tt)
	if err := tt.Click("GitFav"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(queued) != 1 || !app.curTab().DirLoading {
		t.Fatalf("expected async favorite load, queued=%d loading=%v", len(queued), app.curTab().DirLoading)
	}
	queued[0]()
	tt.Frame()
	if app.curTab().Dir != gitRepo || !app.curTab().IsGitRepo || app.curViewMode() != ViewTree {
		t.Fatalf("async favorite git repo: dir=%s git=%v mode=%v", app.curTab().Dir, app.curTab().IsGitRepo, app.curViewMode())
	}
}
