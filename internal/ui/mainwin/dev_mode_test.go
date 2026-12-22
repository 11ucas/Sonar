package mainwin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/gitops"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func devTreeRowIndex(tab *Tab, path string) int {
	if tab == nil {
		return -1
	}
	for i, r := range tab.TreeRows {
		if r.Kind == TreeRowEntry && samePathForHost(r.Entry.HostID, r.Entry.Path, path) {
			return i
		}
	}
	return -1
}

func TestDevModeSidebarLayoutAndChangesTab(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	// Tracked file with two separated edits so the diff has a collapsed gap.
	runGit := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repoDir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	longLines := make([]string, 0, 40)
	for i := 1; i <= 40; i++ {
		longLines = append(longLines, "line "+strings.Repeat("x", 1))
	}
	// Create main.txt and commit it.
	content := strings.Join(longLines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(repoDir, "main.txt"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "main.txt")
	runGit("commit", "-m", "add main.txt")
	// Modify line 2 and line 38.
	lines := append([]string(nil), longLines...)
	lines[1] = "line two changed"
	lines[37] = "line thirty-eight changed"
	if err := os.WriteFile(filepath.Join(repoDir, "main.txt"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Untracked file.
	if err := os.WriteFile(filepath.Join(repoDir, "new.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	tab := app.curTab()
	if !app.isGitProjectMode(tab) || !tab.GitProjectActive {
		t.Fatalf("expected Dev Mode active")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("git.worktree_tip")); !ok {
		t.Fatalf("expected worktree row in Dev sidebar")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("git.branch_tip")); !ok {
		t.Fatalf("expected branch row in Dev sidebar")
	}
	changesInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("dev.changes"))
	if !ok {
		t.Fatalf("expected Changes row in Dev sidebar")
	}
	// Sidebar should sit at the right edge, 220px wide.
	if changesInfo.Bounds.X < 1280-260 || changesInfo.Bounds.X > 1280-50 {
		t.Fatalf("expected Changes row inside right sidebar, bounds=%+v", changesInfo.Bounds)
	}

	// Dev Mode changes data loaded synchronously in tests.
	if len(tab.GitChanges) != 2 {
		t.Fatalf("expected 2 changed files, got %+v", tab.GitChanges)
	}
	byPath := map[string]int{}
	for i, f := range tab.GitChanges {
		byPath[f.Path] = i
	}
	newIdx, ok := byPath["new.txt"]
	if !ok || tab.GitChanges[newIdx].Added != 2 || !tab.GitChanges[newIdx].Untracked {
		t.Fatalf("unexpected new.txt change: %+v", tab.GitChanges[newIdx])
	}

	// Preview defaults to filling all space left of the Dev sidebar / minimum tree width.
	sideMin, mainMin := app.previewSplitBoundsForTab(tab, 1)
	if sideMin != devPreviewMinWidth || mainMin != 280 {
		t.Fatalf("unexpected Dev Mode split bounds: side=%v main=%v", sideMin, mainMin)
	}
	_, _, width := app.computeAdaptivePreviewWidth(tab, 900, sideMin, mainMin)
	if width != 620 {
		t.Fatalf("expected Dev Mode preview width 900-280=620, got %v", width)
	}

	// Click Changes opens a single reusable pinned Changes tab.
	tt.ClickAt(changesInfo.Bounds.X+changesInfo.Bounds.W/2, changesInfo.Bounds.Y+changesInfo.Bounds.H/2)
	tt.Frame()
	pane, _, pt := findChangesTabInTree(tab.PreviewRoot)
	if pt == nil || pane == nil || !pt.IsChanges || !pt.Pinned {
		t.Fatalf("expected pinned Changes tab, got %+v", pt)
	}
	if !tt.HasText("new.txt") {
		t.Fatalf("expected new.txt card in Changes tab")
	}
	// Gap count between hunks depends on context; just verify an unchanged lines label appears.
	foundGap := false
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "unchanged lines") {
			foundGap = true
			break
		}
	}
	if !foundGap {
		t.Fatalf("expected collapsed unchanged lines row in diff")
	}

	// Expanding the gap reloads full context and removes the gap.
	mainIdx := byPath["main.txt"]
	mainChange := tab.GitChanges[mainIdx]
	if len(mainChange.Hunks) < 2 {
		t.Fatalf("expected 2 hunks with gap for main.txt, got %d", len(mainChange.Hunks))
	}
	tab.DevDiffExpanded["main.txt"] = true
	app.refreshTabChangesAsync(tab)
	tt.Frame()
	for _, f := range tab.GitChanges {
		if f.Path == "main.txt" && len(f.Hunks) != 1 {
			t.Fatalf("expected full-context single hunk after expanding gap, got %d", len(f.Hunks))
		}
	}

	// Clicking Changes again reuses the same tab.
	changesInfo, _ = tt.AccessByRole(ui.RoleButton, app.t("dev.changes"))
	tt.ClickAt(changesInfo.Bounds.X+changesInfo.Bounds.W/2, changesInfo.Bounds.Y+changesInfo.Bounds.H/2)
	tt.Frame()
	if n := tab.PreviewRoot.totalTabCount(); n != 1 {
		t.Fatalf("expected reusable single Changes tab, got %d", n)
	}

	// Leaving Dev Mode closes the Changes tab and clears state.
	plainDir := t.TempDir()
	app.navigateTo(tab, provider.LocalHostID, plainDir, "")
	tt.Frame()
	if app.isGitProjectMode(tab) {
		t.Fatalf("expected Dev Mode inactive in plain directory")
	}
	_, _, remaining := findChangesTabInTree(tab.PreviewRoot)
	if remaining != nil {
		t.Fatalf("expected Changes tab removed on exiting Dev Mode")
	}
}

func findChangesTab(root *PreviewSplitNode) *PreviewTab {
	_, _, pt := findChangesTabInTree(root)
	return pt
}

func TestDevModeDefaultEditAndPin(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	for _, name := range []string{"main.go", "second.go"} {
		if err := os.WriteFile(filepath.Join(repoDir, name), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()
	if !app.isGitProjectMode(tab) {
		t.Fatalf("expected Dev Mode")
	}

	// Selecting a code file auto-enters edit mode without pinning.
	idx := devTreeRowIndex(tab, filepath.Join(repoDir, "main.go"))
	if idx < 0 {
		t.Fatalf("main.go row not found")
	}
	app.handleRowClick(tab, idx, 0)
	app.syncPreviewForTab(tab)
	tt.Frame()
	pane := app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil {
		t.Fatalf("expected preview tab for main.go")
	}
	pt := pane.activeTab()
	if pt.Path != filepath.Join(repoDir, "main.go") {
		t.Fatalf("unexpected preview path %s", pt.Path)
	}
	if !pt.EditMode {
		t.Fatalf("expected Code preview to default to Edit mode in Dev Mode")
	}
	if pt.Pinned {
		t.Fatalf("expected auto-edit tab not pinned before edits")
	}

	// First dirty state pins the tab.
	app.applyPreviewState(preview.PreviewState{Token: pt.Plan.Token, Dirty: true, EditAvailable: true})
	if !pt.Pinned {
		t.Fatalf("expected dirty auto-edit tab to be pinned")
	}

	// User switching back to Preview is respected; a newly opened file still defaults to Edit.
	app.setPreviewTabEditMode(pt, false)
	if pt.EditMode {
		t.Fatalf("expected manual Preview toggle")
	}
	ent2, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(repoDir, "second.go"))
	if !ok {
		t.Fatalf("stat second.go failed")
	}
	app.openFileInNewPreviewTab(ent2)
	tt.Frame()
	pt2 := app.activePreviewPaneFor(tab).activeTab()
	if pt2.Path != filepath.Join(repoDir, "second.go") {
		t.Fatalf("expected second.go active, got %s", pt2.Path)
	}
	if !pt2.EditMode {
		t.Fatalf("expected second.go to default to Edit mode in Dev Mode")
	}
	// Blocked edit state leaves edit mode and refuses re-entry.
	app.applyPreviewState(preview.PreviewState{Token: pt2.Plan.Token, Dirty: false, EditAvailable: false, EditBlockReason: "too_large"})
	if pt2.EditMode || pt2.EditBlockReason != "too_large" {
		t.Fatalf("expected blocked state to disable edit mode, edit=%v reason=%q", pt2.EditMode, pt2.EditBlockReason)
	}
	app.setPreviewTabEditMode(pt2, true)
	if pt2.EditMode {
		t.Fatalf("expected blocked tab to refuse edit mode")
	}

	// Outside Dev Mode, code previews still default to Preview.
	plainDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(plainDir, "plain.go"), []byte("package plain\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plainApp, _ := newTestAppForTree(t, plainDir)
	ptt := ui.NewTester(plainApp.View, 1280, 800)
	ptt.Frame()
	pEnt, ok := plainApp.statEntryForPreview(provider.LocalHostID, filepath.Join(plainDir, "plain.go"))
	if !ok {
		t.Fatalf("stat plain.go failed")
	}
	plainApp.openFileInNewPreviewTab(pEnt)
	ptt.Frame()
	plainPt := plainApp.activePreviewPaneFor(plainApp.curTab()).activeTab()
	if plainPt == nil || plainPt.EditMode {
		t.Fatalf("expected non-Dev-Mode code preview to stay in Preview mode")
	}
}

func TestDevModePRCardRendersAndOpensBrowser(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()
	var openedURL string
	app.openExternalURLFn = func(rawURL string) error {
		openedURL = rawURL
		return nil
	}
	tab.GitPRErrCode = ""
	tab.GitPRErrDetail = ""
	tab.GitPRs = []gitops.PullRequest{{
		Number: 476,
		Title:  "Close mobile menu on tap",
		URL:    "https://github.com/11ucas/Sonar/pull/476",
		Status: gitops.PRStatusReadyToMerge,
	}}
	tt.Frame()
	if !tt.HasText("Close mobile menu on tap") || !tt.HasText("#476 · Ready to merge") {
		t.Fatalf("expected PR card title and status, got %v", tt.Texts())
	}
	card, ok := tt.AccessByRole(ui.RoleButton, "Close mobile menu on tap")
	if !ok {
		t.Fatalf("expected clickable PR card")
	}
	tt.ClickAt(card.Bounds.X+card.Bounds.W/2, card.Bounds.Y+card.Bounds.H/2)
	tt.Frame()
	if openedURL != "https://github.com/11ucas/Sonar/pull/476" {
		t.Fatalf("expected PR card click to open %s, got %q", "https://github.com/11ucas/Sonar/pull/476", openedURL)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Merge"); ok {
		t.Fatalf("did not expect Merge button")
	}
}

func TestDevModePRFallbackAndHints(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()
	if tab.GitPRErrCode != "not_github" {
		t.Fatalf("expected not_github PR hint without GitHub remote, got %q (%s)", tab.GitPRErrCode, tab.GitPRErrDetail)
	}
	if !tt.HasText(app.t("dev.pr_not_github")) {
		t.Fatalf("expected non-GitHub PR hint in sidebar")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("dev.pr_refresh")); !ok {
		t.Fatalf("expected PR refresh button")
	}
	// No Merge action is rendered.
	for _, txt := range tt.Texts() {
		if strings.EqualFold(strings.TrimSpace(txt), "Merge") {
			t.Fatalf("did not expect Merge button in Dev sidebar")
		}
	}
}

func TestDevModeChangesTabStaysActiveOnBackgroundRefresh(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	if err := os.WriteFile(filepath.Join(repoDir, "hello.ts"), []byte("const a = 1;\nconsole.log(a)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "package.json"), []byte("{\"name\":\"demo\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()
	if !app.isGitProjectMode(tab) {
		t.Fatalf("expected Dev Mode")
	}
	// Open the selected code file as a pinned preview tab.
	helloPath := filepath.Join(repoDir, "hello.ts")
	if idx := devTreeRowIndex(tab, helloPath); idx < 0 {
		t.Fatalf("hello.ts row missing")
	}
	if ent, ok := app.statEntryForPreview(provider.LocalHostID, helloPath); ok {
		app.openFileInNewPreviewTab(ent)
	}
	tt.Frame()
	pkgEnt, _ := app.statEntryForPreview(provider.LocalHostID, filepath.Join(repoDir, "package.json"))
	app.openFileInNewPreviewTab(pkgEnt)
	tt.Frame()

	// Open Changes; it should become active.
	app.openChangesTab(tab)
	tt.Frame()
	pane := app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil || !pane.activeTab().IsChanges {
		t.Fatalf("expected Changes tab active after opening")
	}

	// A background directory refresh must not steal focus back to the selected file.
	app.refreshTabPreserveSelection(tab)
	tt.Frame()
	pane = app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil || !pane.activeTab().IsChanges {
		t.Fatalf("background refresh switched away from Changes tab to %+v", pane.activeTab())
	}

	// Re-activating the Changes tab via its pill updates the preserved selection key.
	app.captureDevChangesSelectionKey(tab)
	app.refreshTabPreserveSelection(tab)
	pane = app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil || !pane.activeTab().IsChanges {
		t.Fatalf("refresh after explicit Changes activation switched away")
	}

	// An explicit row click on the selected file still switches preview to it.
	idx := devTreeRowIndex(tab, helloPath)
	app.handleRowClick(tab, idx, 0)
	tt.Frame()
	pane = app.activePreviewPaneFor(tab)
	if pane == nil || pane.activeTab() == nil || pane.activeTab().IsChanges {
		t.Fatalf("expected explicit file click to switch preview away from Changes, got %+v", pane.activeTab())
	}
}

func TestDevModeSaveDoesNotReloadEditorOrShowSkeleton(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	codePath := filepath.Join(repoDir, "main.go")
	if err := os.WriteFile(codePath, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	ent, ok := app.statEntryForPreview(provider.LocalHostID, codePath)
	if !ok {
		t.Fatal("stat main.go failed")
	}
	app.openFileInNewPreviewTab(ent)
	tt.Frame()
	pt := app.activePreviewPaneFor(app.curTab()).activeTab()
	if pt == nil || !pt.EditMode || !pt.Plan.Editable {
		t.Fatalf("expected editable edit-mode tab, got %+v", pt)
	}
	token := pt.Plan.Token
	loadGen := pt.LoadGen
	pt.Dirty = true
	// Simulate the preview save hook: it must not reload the editor tab.
	app.applyPreviewSaved(provider.LocalHostID, codePath)
	app.refreshPreviewTabsForSavedFile(provider.LocalHostID, codePath)
	tt.Frame()
	if pt.Plan.Token != token || pt.LoadGen != loadGen {
		t.Fatalf("saving reloaded the editor tab (token %q -> %q, gen %d -> %d)", token, pt.Plan.Token, loadGen, pt.LoadGen)
	}
	if !pt.EditMode {
		t.Fatalf("saving left edit mode")
	}
	if pt.Dirty {
		t.Fatalf("saving should clear dirty state")
	}
	if pt.MetaLoading {
		t.Fatalf("saving should not trigger metadata skeleton loading")
	}
}

func TestDevModeFolderContextMenuHidesOpenAsRoot(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	if err := os.MkdirAll(filepath.Join(repoDir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.RightClick("src"); err != nil {
		t.Fatalf("right click src: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	for _, item := range menu {
		if item == app.t("menu.enter_folder") {
			t.Fatalf("Dev Mode folder context menu must not show %q: %v", app.t("menu.enter_folder"), menu)
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}

func TestDevModeFolderHoverQuickCreate(t *testing.T) {
	repoDir := initMainwinGitRepo(t)
	srcDir := filepath.Join(repoDir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app, _ := newTestAppForTree(t, repoDir)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	findRowAction := func(row ui.Rect, label string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleButton && info.Name == label &&
				info.Bounds.Y >= row.Y-6 && info.Bounds.Y <= row.Y+row.H+6 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}

	row, ok := tt.Find("src")
	if !ok {
		t.Fatalf("src row not found")
	}
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	newFileInfo, ok := findRowAction(row, app.t("menu.new_file"))
	if !ok {
		t.Fatalf("expected hover New File button on folder row")
	}
	newFolderInfo, ok := findRowAction(row, app.t("menu.new_folder"))
	if !ok {
		t.Fatalf("expected hover New Folder button on folder row")
	}
	tt.ClickAt(newFolderInfo.Bounds.X+newFolderInfo.Bounds.W/2, newFolderInfo.Bounds.Y+newFolderInfo.Bounds.H/2)
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFolder || filepath.Clean(app.dialogDir) != filepath.Clean(srcDir) {
		t.Fatalf("new folder action opened kind=%v dir=%q open=%v", app.dialogKind, app.dialogDir, app.dialogOpen)
	}
	app.dialogOpen = false
	tt.Frame()
	tt.Move(row.X+row.W/2, row.Y+row.H/2)
	tt.Frame()
	newFileInfo, ok = findRowAction(row, app.t("menu.new_file"))
	if !ok {
		t.Fatalf("expected hover New File button again")
	}
	tt.ClickAt(newFileInfo.Bounds.X+newFileInfo.Bounds.W/2, newFileInfo.Bounds.Y+newFileInfo.Bounds.H/2)
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFile || filepath.Clean(app.dialogDir) != filepath.Clean(srcDir) {
		t.Fatalf("new file action opened kind=%v dir=%q open=%v", app.dialogKind, app.dialogDir, app.dialogOpen)
	}
}
