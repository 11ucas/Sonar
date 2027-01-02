package mainwin

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/egoist/mygo/ui"
)

// newWorkspaceTestApp builds an App over a real temp tree:
// <root>/alpha/ (dir member), <root>/beta.txt (file member),
// <root>/alpha/inner/nested_needle.txt (Quick Jump target).
func newWorkspaceTestApp(t *testing.T) (*App, *engine.Engine, string) {
	t.Helper()
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	inner := filepath.Join(alpha, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beta.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "nested_needle.txt"), []byte("needle"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alpha, "top.txt"), []byte("top"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	cfg.Workspaces = []config.WorkspaceConfig{{
		ID: "ws-test", Name: "DemoWS", Icon: "folder",
		Members: []config.WorkspaceMemberConfig{
			{HostID: string(provider.LocalHostID), Path: alpha, Name: "alpha", IsDir: true},
			{HostID: string(provider.LocalHostID), Path: filepath.Join(root, "beta.txt"), Name: "beta.txt", Ext: ".txt"},
			{HostID: "ghost-host", Path: "/srv/ghost/file.log", Name: "file.log", Ext: ".log"},
		},
	}}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	app := NewApp(eng, root)
	t.Cleanup(func() { app.Close() })
	return app, eng, root
}

func TestWorkspaceSidebarEmptyStateAndCreate(t *testing.T) {
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	app := NewApp(eng, root)
	defer app.Close()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText(app.t("sidebar.workspaces")) {
		t.Fatalf("expected workspace section header")
	}
	if !tt.HasText(app.t("sidebar.workspaces_empty")) {
		t.Fatalf("expected empty-workspace hint")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("sidebar.workspaces_add")); !ok {
		t.Fatalf("sidebar icon add-workspace button missing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, app.t("compare_plan.sidebar")); ok {
		t.Fatalf("Compare & Plan sidebar entry should be removed")
	}
	clickRoleButton(t, tt, app.t("sidebar.workspaces_add"))
	if !app.workspaceEditOpen {
		t.Fatalf("sidebar icon button must open workspace editor")
	}
	app.closeWorkspaceEditor()
	tt.Frame()

	// Create via the editor directly (deterministic, no pixel clicking).
	app.openWorkspaceEditor("")
	if !app.workspaceEditOpen {
		t.Fatalf("expected workspace editor to open")
	}
	app.workspaceEditName = "First"
	app.workspaceEditMembers = nil
	app.saveWorkspaceEditor()
	if app.workspaceEditOpen {
		t.Fatalf("editor must close after successful save: err=%q", app.workspaceEditErr)
	}
	if len(app.workspaces) != 1 || app.workspaces[0].Name != "First" {
		t.Fatalf("expected one workspace named First, got %+v", app.workspaces)
	}
	if got := eng.WorkspacesSnapshot(); len(got) != 1 {
		t.Fatalf("engine must persist the new workspace, got %+v", got)
	}
	tt.Frame()
	if tt.HasText(app.t("sidebar.workspaces_empty")) {
		t.Fatalf("empty hint must disappear after creating a workspace")
	}
}

func TestWorkspaceNavigateRootAndBreadcrumbs(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	if tab == nil {
		t.Fatal("expected initial tab")
	}
	app.navigateWorkspace(tab, "ws-test", true)
	if !tab.workspaceView() || tab.WorkspaceID != "ws-test" {
		t.Fatalf("expected workspace root view, got id=%q", tab.WorkspaceID)
	}
	if len(tab.Entries) != 3 {
		t.Fatalf("expected 3 resolved members, got %d: %+v", len(tab.Entries), tab.Entries)
	}
	rm, ok := app.workspaceMemberForEntry(tab, provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(root, "beta.txt")})
	if !ok || rm.unavailable() {
		t.Fatalf("local file member must resolve available: %+v ok=%v", rm, ok)
	}
	ghost, ok := app.workspaceMemberForEntry(tab, provider.Entry{HostID: "ghost-host", Path: "/srv/ghost/file.log"})
	if !ok || !ghost.HostRemoved || !ghost.unavailable() {
		t.Fatalf("ghost member must be host-removed/unavailable: %+v ok=%v", ghost, ok)
	}

	// Enter the folder member: context is set, breadcrumbs become virtual.
	alphaEnt := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(root, "alpha"), Name: "alpha", IsDir: true}
	app.openEntry(tab, alphaEnt)
	if tab.workspaceView() {
		t.Fatalf("entering a member must leave the virtual root")
	}
	if tab.WorkspaceCtxID != "ws-test" || !tab.workspaceCtxValid() {
		t.Fatalf("expected valid member context, got id=%q root=%q", tab.WorkspaceCtxID, tab.WorkspaceCtxRoot)
	}
	crumbs := app.breadcrumbsForTab(tab)
	if len(crumbs) != 2 || crumbs[0].label != "DemoWS" || crumbs[1].label != "alpha" {
		t.Fatalf("unexpected member breadcrumbs: %+v", crumbs)
	}

	// Deeper navigation keeps the prefix; clicking the workspace crumb
	// goes back to the virtual root.
	app.navigateTo(tab, provider.LocalHostID, filepath.Join(root, "alpha", "inner"), "")
	if !tab.workspaceCtxValid() {
		t.Fatalf("context must survive navigation inside the member")
	}
	crumbs = app.breadcrumbsForTab(tab)
	if len(crumbs) != 3 || crumbs[2].label != "inner" {
		t.Fatalf("unexpected nested breadcrumbs: %+v", crumbs)
	}
	if wsID := decodeWorkspaceCrumbPath(crumbs[0].path); wsID != "ws-test" {
		t.Fatalf("workspace crumb must encode the workspace id, got %q", crumbs[0].path)
	}
	app.navigateWorkspace(tab, "ws-test", true)
	if tab.WorkspaceCtxID != "" {
		t.Fatalf("returning to the root must clear member context")
	}
}

func TestWorkspaceRemoveOnlyAndOfflineMember(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)

	beta := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(root, "beta.txt"), Name: "beta.txt"}
	app.removeMembersFromWorkspace("ws-test", []string{memberKeyForEntry(beta)})
	ws, ok := app.workspaceByID("ws-test")
	if !ok || len(ws.Members) != 2 {
		t.Fatalf("expected 2 members after remove-only, got %+v", ws.Members)
	}
	if _, err := os.Stat(filepath.Join(root, "beta.txt")); err != nil {
		t.Fatalf("remove-only must not delete the real file: %v", err)
	}
	// Removing again is a no-op (already gone).
	if n := app.removeMembersFromWorkspace("ws-test", []string{memberKeyForEntry(beta)}); n != 0 {
		t.Fatalf("second remove must be a no-op, got %d", n)
	}

	// Offline (registered but offline) member is kept, greyed, removable.
	off := &stubRemoteProvider{id: "off-host", name: "off-box", kind: "ssh", homeDir: "/home/ops", online: false}
	app.eng.Registry.Register(off)
	if n := app.addMembersToWorkspace("ws-test", []provider.Entry{{HostID: "off-host", Path: "/home/ops/x.txt", Name: "x.txt"}}); n != 1 {
		t.Fatalf("expected offline member added, got %d", n)
	}
	app.navigateWorkspace(tab, "ws-test", false)
	rm, ok := app.workspaceMemberForEntry(tab, provider.Entry{HostID: "off-host", Path: "/home/ops/x.txt"})
	if !ok || !rm.Offline || !rm.unavailable() {
		t.Fatalf("expected offline member, got %+v ok=%v", rm, ok)
	}
	// openEntry on an unavailable member is a guarded no-op.
	before := tab.Dir
	beforeHost := tab.HostID
	app.openEntry(tab, provider.Entry{HostID: "off-host", Path: "/home/ops/x.txt", Name: "x.txt"})
	if tab.Dir != before || tab.HostID != beforeHost {
		t.Fatalf("unavailable member must not navigate (dir %q->%q host %q->%q)", before, tab.Dir, beforeHost, tab.HostID)
	}
	if n := app.removeMembersFromWorkspace("ws-test", []string{memberKeyForEntry(provider.Entry{HostID: "off-host", Path: "/home/ops/x.txt"})}); n != 1 {
		t.Fatalf("offline member must be removable, got %d", n)
	}
}

func TestWorkspaceAddMembersDedupe(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	alphaPath := filepath.Join(root, "alpha")
	ents := []provider.Entry{
		{HostID: provider.LocalHostID, Path: alphaPath, Name: "alpha", IsDir: true},
		{HostID: provider.LocalHostID, Path: filepath.Join(root, "beta.txt"), Name: "beta.txt"},
		{HostID: provider.LocalHostID, Path: filepath.Join(root, "gamma.txt"), Name: "gamma.txt"},
	}
	if n := app.addMembersToWorkspace("ws-test", ents); n != 1 {
		t.Fatalf("only gamma.txt is new, got %d additions", n)
	}
	ws, _ := app.workspaceByID("ws-test")
	if len(ws.Members) != 4 {
		t.Fatalf("expected 4 members after dedupe add, got %+v", ws.Members)
	}
}

func TestWorkspaceRenameRewritesMemberPaths(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	oldPath := filepath.Join(root, "beta.txt")
	newPath := filepath.Join(root, "beta-renamed.txt")
	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	app.rewriteWorkspaceMemberPaths(provider.LocalHostID, oldPath, newPath)
	ws, _ := app.workspaceByID("ws-test")
	found := false
	for _, m := range ws.Members {
		if m.Path == newPath {
			found = true
			if m.Name != "beta-renamed.txt" {
				t.Fatalf("cached name must follow rename, got %q", m.Name)
			}
		}
	}
	if !found {
		t.Fatalf("member path not rewritten: %+v", ws.Members)
	}
}

func TestWorkspaceMemberBackReturnsToVirtualRoot(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", true)
	alphaPath := filepath.Join(root, "alpha")
	app.openEntry(tab, provider.Entry{HostID: provider.LocalHostID, Path: alphaPath, Name: "alpha", IsDir: true})
	if tab.workspaceView() || !tab.workspaceCtxValid() {
		t.Fatalf("expected member-internal tab, id=%q ctx=%q", tab.WorkspaceID, tab.WorkspaceCtxID)
	}
	app.goBack(tab)
	if !tab.workspaceView() || tab.WorkspaceID != "ws-test" {
		t.Fatalf("back from member must return to virtual root, id=%q dir=%q", tab.WorkspaceID, tab.Dir)
	}
	if tab.WorkspaceCtxID != "" {
		t.Fatalf("root view must clear member context, got %q", tab.WorkspaceCtxID)
	}
	if len(tab.Entries) != 3 {
		t.Fatalf("root entries after back = %d", len(tab.Entries))
	}
}

func TestWorkspaceQuickJumpScope(t *testing.T) {
	app, eng, _ := newWorkspaceTestApp(t)
	eng.Search.ConfigureSystemSearch(nil)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)

	var queued []func()
	app.quickSearchAsyncFn = func(fn func()) { queued = append(queued, fn) }
	app.quickOpen = true
	app.quickWorkspaceID = "ws-test"
	app.quickQuery = "needle"
	app.quickSearchGen++
	gen := app.quickSearchGen
	pq := parseQuickTestQuery("needle")
	app.searchQuickJumpWorkspace(gen, "needle", pq)
	if len(queued) != 1 {
		t.Fatalf("expected 1 queued workspace search, got %d", len(queued))
	}
	queued[0]()
	found := false
	for _, h := range app.quickHits {
		if h.Name == "nested_needle.txt" {
			found = true
			if h.DisplayPath == "" {
				t.Fatalf("workspace hit must carry a virtual display path")
			}
		}
	}
	if !found {
		t.Fatalf("expected nested_needle.txt hit, got %+v", app.quickHits)
	}

	// File members match by name.
	app.quickSearchGen++
	gen2 := app.quickSearchGen
	app.searchQuickJumpWorkspace(gen2, "beta", parseQuickTestQuery("beta"))
	if len(queued) != 2 {
		t.Fatalf("expected 2nd queued search, got %d", len(queued))
	}
	queued[1]()
	foundFile := false
	for _, h := range app.quickHits {
		if h.Name == "beta.txt" {
			foundFile = true
		}
	}
	if !foundFile {
		t.Fatalf("expected beta.txt file-member hit, got %+v", app.quickHits)
	}
}

func parseQuickTestQuery(q string) search.ParsedQuery {
	return search.ParseQuery(q)
}

func TestWorkspaceIconGlyphMapping(t *testing.T) {
	cases := map[string]string{
		"":         "📁",
		"folder":   "📁",
		"star":     "⭐",
		"code":     "💻",
		"terminal": "⌨️",
		" FOLDER ": "📁",
	}
	for in, want := range cases {
		if got := workspaceIconGlyph(in); got != want {
			t.Fatalf("workspaceIconGlyph(%q) = %q, want %q", in, got, want)
		}
	}
	// Custom emoji values render as-is.
	if got := workspaceIconGlyph("🚀"); got != "🚀" {
		t.Fatalf("custom emoji must pass through, got %q", got)
	}
	// Unknown preset-like keys fall back to the folder glyph.
	if got := workspaceIconGlyph("nope"); got != "📁" {
		t.Fatalf("unknown key must fall back to folder, got %q", got)
	}
	// Multi-rune emoji keep their full first grapheme cluster.
	for in, want := range map[string]string{
		"🖼️":     "🖼️",  // base + variation selector
		"👨‍💻":    "👨‍💻", // ZWJ sequence
		"🇨🇳xyz":  "🇨🇳",  // regional-indicator flag + trailing text
		"👍🏽!":    "👍🏽",  // skin tone + trailing text
		"🚀abc":   "🚀",   // trailing ASCII dropped
		"  🚀  ":  "🚀",   // trimmed
		"⭐extra": "⭐",   // BMP dingbat + trailing text
	} {
		if got := workspaceIconGlyph(in); got != want {
			t.Fatalf("workspaceIconGlyph(%q) = %q, want %q", in, got, want)
		}
	}
	if len(workspaceIconPresets) != 24 {
		t.Fatalf("expected 24 emoji presets, got %d", len(workspaceIconPresets))
	}
	for _, k := range workspaceIconPresets {
		if workspaceIconGlyph(k) == "" {
			t.Fatalf("preset %q must map to a non-empty glyph", k)
		}
	}
	var app App
	if _, ok := app.workspaceAccentColor(""); ok {
		t.Fatalf("empty color must not report accent")
	}
	if _, ok := app.workspaceAccentColor("blue"); !ok {
		t.Fatalf("blue color must report accent")
	}
}

func TestWorkspaceSidebarSectionVisibleAcrossDevicesAndClickable(t *testing.T) {
	app, eng, _ := newWorkspaceTestApp(t)
	sshHost := &stubRemoteProvider{
		id: "ssh-sidebar", name: "linux-box", kind: "ssh",
		homeDir: "/home/ops", online: true,
		entries: []provider.Entry{{HostID: "ssh-sidebar", Path: "/home/ops/work", Name: "work", IsDir: true}},
	}
	eng.Registry.Register(sshHost)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText(app.t("sidebar.workspaces")) || !tt.HasText("DemoWS") {
		t.Fatalf("expected workspace section and row on Onboarding")
	}
	if err := tt.Click("DemoWS"); err != nil {
		t.Fatalf("click workspace row: %v", err)
	}
	tt.Frame()
	if tab := app.curTab(); !tab.workspaceView() || tab.WorkspaceID != "ws-test" {
		t.Fatalf("clicking workspace row must open virtual root, got id=%q cat=%q", tab.WorkspaceID, tab.CategoryID)
	}

	app.SelectDevice(sshHost.id, sshHost.homeDir)
	tt.Frame()
	if got := app.curTab().HostID; got != sshHost.id {
		t.Fatalf("expected ssh device, got %q", got)
	}
	app.OpenNewTab()
	tt.Frame()
	if !tt.HasText(app.t("sidebar.workspaces")) || !tt.HasText("DemoWS") {
		t.Fatalf("workspace section must stay visible on remote host Onboarding")
	}
	if err := tt.Click("DemoWS"); err != nil {
		t.Fatalf("click workspace row from remote device: %v", err)
	}
	tt.Frame()
	if tab := app.curTab(); !tab.workspaceView() || tab.WorkspaceID != "ws-test" {
		t.Fatalf("workspace row must open virtual root from remote device, got id=%q", tab.WorkspaceID)
	}
}

func TestWorkspaceEditorCrossHostPickerValidationAndSave(t *testing.T) {
	app, eng, root := newWorkspaceTestApp(t)
	nas := &stubRemoteProvider{
		id: "nas-1", name: "linux-nas", kind: "daemon",
		homeDir: "/srv/nas", online: true,
		entries: []provider.Entry{
			{HostID: "nas-1", Path: "/srv/nas/media", Name: "media", IsDir: true},
			{HostID: "nas-1", Path: "/srv/nas/readme.md", Name: "readme.md", IsDir: false},
		},
	}
	eng.Registry.Register(nas)

	app.openWorkspaceEditor("")
	if !app.workspaceEditOpen {
		t.Fatal("editor should open")
	}
	app.workspaceEditName = "   "
	app.saveWorkspaceEditor()
	if app.workspaceEditErr != app.t("workspace.name_required") || !app.workspaceEditOpen {
		t.Fatalf("empty name must be rejected, err=%q open=%v", app.workspaceEditErr, app.workspaceEditOpen)
	}
	app.workspaceEditName = " demoWs "
	app.saveWorkspaceEditor()
	if app.workspaceEditErr != app.t("workspace.name_taken") {
		t.Fatalf("duplicate case-insensitive name must be rejected, err=%q", app.workspaceEditErr)
	}

	app.workspaceEditName = "Cross Host"
	app.workspaceEditIcon = "rocket"
	app.workspaceEditColor = "teal"
	app.workspacePickerHost = nas.id
	app.loadWorkspacePickerDir("/srv/nas")
	if len(app.workspacePickerEntries) != 2 || app.workspacePickerErr != "" {
		t.Fatalf("remote picker entries = %+v err=%q", app.workspacePickerEntries, app.workspacePickerErr)
	}
	for _, ent := range app.workspacePickerEntries {
		app.workspacePickerToggleMember(ent)
	}
	// Toggle twice removes and re-adds (dedupe/identity check).
	app.workspacePickerToggleMember(app.workspacePickerEntries[0])
	if app.workspacePickerIsMember(app.workspacePickerEntries[0]) {
		t.Fatal("second toggle should remove member")
	}
	app.workspacePickerToggleMember(app.workspacePickerEntries[0])
	app.workspacePickerHost = provider.LocalHostID
	app.loadWorkspacePickerDir(root)
	for _, ent := range app.workspacePickerEntries {
		if ent.Name == "beta.txt" {
			app.workspacePickerToggleMember(ent)
		}
	}
	if len(app.workspaceEditMembers) != 3 {
		t.Fatalf("expected 3 selected members across hosts, got %+v", app.workspaceEditMembers)
	}

	app.saveWorkspaceEditor()
	if app.workspaceEditOpen || app.workspaceEditErr != "" {
		t.Fatalf("save should succeed: open=%v err=%q", app.workspaceEditOpen, app.workspaceEditErr)
	}
	created, ok := wsByName(app.workspaces, "Cross Host")
	if !ok || created.Icon != "rocket" || created.Color != "teal" || len(created.Members) != 3 {
		t.Fatalf("unexpected created workspace: %+v", created)
	}
	hosts := map[string]bool{}
	for _, m := range created.Members {
		hosts[m.HostID] = true
	}
	if !hosts["local"] || !hosts["nas-1"] {
		t.Fatalf("members must span local and remote hosts: %+v", created.Members)
	}
	if snap := eng.WorkspacesSnapshot(); len(snap) != 2 {
		t.Fatalf("engine must persist the new workspace, got %+v", snap)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("Cross Host") {
		t.Fatalf("workspace chip must appear immediately after save")
	}
}

func wsByName(items []config.WorkspaceConfig, name string) (config.WorkspaceConfig, bool) {
	for _, ws := range items {
		if ws.Name == name {
			return ws, true
		}
	}
	return config.WorkspaceConfig{}, false
}

func TestWorkspaceRenameDialogUpdatesMemberPathAndHint(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)
	betaPath := filepath.Join(root, "beta.txt")
	var beta provider.Entry
	for _, ent := range tab.Entries {
		if samePathForHost(ent.HostID, ent.Path, betaPath) {
			beta = ent
		}
	}
	if beta.Path == "" {
		t.Fatalf("beta member missing from root entries: %+v", tab.Entries)
	}
	app.openRenameDialog(tab, beta)
	if !app.dialogOpen || app.dialogKind != DialogRename {
		t.Fatalf("rename dialog did not open")
	}
	newPath := filepath.Join(root, "beta-renamed.txt")
	app.dialogInput = "beta-renamed.txt"
	app.submitDialog()
	if app.dialogOpen {
		t.Fatalf("rename dialog should close on success: err=%q", app.dialogErr)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("renamed file missing: %v", err)
	}
	if _, err := os.Stat(betaPath); !os.IsNotExist(err) {
		t.Fatalf("old file should be gone, err=%v", err)
	}
	ws, ok := app.workspaceByID("ws-test")
	if !ok {
		t.Fatal("workspace disappeared")
	}
	found := false
	for _, m := range ws.Members {
		if m.Path == newPath {
			found = true
			if m.Name != "beta-renamed.txt" {
				t.Fatalf("member display name not refreshed: %+v", m)
			}
		}
		if m.Path == betaPath {
			t.Fatalf("member path still old after rename: %+v", m)
		}
	}
	if !found {
		t.Fatalf("renamed member not found in workspace: %+v", ws.Members)
	}
	if app.statusNote != app.t("note.workspace_path_updated") {
		t.Fatalf("expected workspace path updated hint, got %q", app.statusNote)
	}
}

func TestWorkspaceRootDeleteThreeChoiceAndUnavailableOnlyRemove(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)
	betaPath := filepath.Join(root, "beta.txt")
	var beta provider.Entry
	for _, ent := range tab.Entries {
		if samePathForHost(ent.HostID, ent.Path, betaPath) {
			beta = ent
		}
	}
	if beta.Path == "" {
		t.Fatal("beta member missing")
	}
	app.trashEntries(tab, []provider.Entry{beta})
	if !app.workspaceDeleteOpen || len(app.workspaceDeleteEntries) != 1 {
		t.Fatalf("root delete must open three-choice modal, open=%v entries=%d", app.workspaceDeleteOpen, len(app.workspaceDeleteEntries))
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, label := range []string{
		app.t("workspace.delete_title"),
		app.t("workspace.remove_member"),
		app.t("workspace.delete_real_trash"),
		app.t("dialog.cancel"),
	} {
		if !tt.HasText(label) {
			t.Fatalf("delete modal missing %q", label)
		}
	}
	if _, err := os.Stat(betaPath); err != nil {
		t.Fatalf("opening modal must not touch real file: %v", err)
	}
	app.confirmRemoveMembersOnly()
	if app.workspaceDeleteOpen {
		t.Fatal("modal must close after remove-only")
	}
	if _, err := os.Stat(betaPath); err != nil {
		t.Fatalf("remove-only must keep real file: %v", err)
	}
	ws, _ := app.workspaceByID("ws-test")
	if len(ws.Members) != 2 {
		t.Fatalf("expected reference removed, got %+v", ws.Members)
	}

	// Unavailable member: no real delete availability, only remove.
	if n := app.addMembersToWorkspace("ws-test", []provider.Entry{{HostID: "off-host", Path: "/home/ops/x.txt", Name: "x.txt"}}); n != 1 {
		t.Fatalf("add offline member = %d", n)
	}
	off := &stubRemoteProvider{id: "off-host", name: "off-box", kind: "ssh", homeDir: "/home/ops", online: false}
	app.eng.Registry.Register(off)
	app.navigateWorkspace(tab, "ws-test", false)
	ghostIdx := -1
	var ghost provider.Entry
	for i, ent := range tab.Filtered {
		if string(ent.HostID) == "ghost-host" {
			ghostIdx, ghost = i, ent
		}
	}
	if ghostIdx < 0 {
		t.Fatalf("ghost entry missing: %+v", tab.Filtered)
	}
	tab.SelectedIdx = ghostIdx
	tab.SelectedSet = nil
	st := app.MenuState()
	if st.CanRename || st.CanTrash || st.CanOpenNewTab {
		t.Fatalf("unavailable member menu state must disable real actions: %+v", st)
	}
	app.requestWorkspaceMemberDelete(tab, []provider.Entry{ghost})
	if !app.workspaceDeleteOpen {
		t.Fatal("expected delete modal for unavailable member")
	}
	app.confirmDeleteRealMembers()
	ws, _ = app.workspaceByID("ws-test")
	stillThere := false
	for _, m := range ws.Members {
		if m.HostID == "ghost-host" {
			stillThere = true
		}
	}
	if !stillThere {
		t.Fatalf("unavailable member must not be removed by real-delete path")
	}
	app.requestWorkspaceMemberDelete(tab, []provider.Entry{ghost})
	app.confirmRemoveMembersOnly()
	ws, _ = app.workspaceByID("ws-test")
	for _, m := range ws.Members {
		if m.HostID == "ghost-host" {
			t.Fatalf("unavailable member should be removable: %+v", ws.Members)
		}
	}
}

func TestWorkspaceRootCreatePasteDisabledWithHint(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)

	app.openNewFolderDialogInDir(tab, "")
	if app.dialogOpen || app.statusNote != app.t("workspace.root_new_hint") {
		t.Fatalf("new folder in root must be rejected with hint, open=%v note=%q", app.dialogOpen, app.statusNote)
	}
	app.statusNote = ""
	app.openNewFileDialogInDir(tab, "")
	if app.dialogOpen || app.statusNote != app.t("workspace.root_new_hint") {
		t.Fatalf("new file in root must be rejected with hint, open=%v note=%q", app.dialogOpen, app.statusNote)
	}
	app.statusNote = ""
	beta := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(root, "beta.txt"), Name: "beta.txt"}
	app.copyEntriesToClipboard(tab, []provider.Entry{beta}, false)
	app.pasteClipboardInDir(tab, "")
	if app.statusNote != app.t("workspace.root_new_hint") {
		t.Fatalf("paste in root must show hint, got %q", app.statusNote)
	}
	if _, err := os.Stat(filepath.Join(root, "beta copy.txt")); !os.IsNotExist(err) {
		t.Fatalf("paste in root must not create files, err=%v", err)
	}
	app.startPathEdit(tab)
	if tab.PathEditing {
		t.Fatal("path edit must be disabled at workspace root")
	}
}

func TestWorkspaceDragDropJoinAndMoveRewrite(t *testing.T) {
	app, _, root := newWorkspaceTestApp(t)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)
	gammaPath := filepath.Join(root, "gamma.txt")
	if err := os.WriteFile(gammaPath, []byte("gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := DragPayload{HostID: provider.LocalHostID, Paths: []string{gammaPath}}
	app.handleDropPayloadToWorkspace(payload, "ws-test")
	ws, _ := app.workspaceByID("ws-test")
	if len(ws.Members) != 4 {
		t.Fatalf("drop onto workspace row must add member, got %+v", ws.Members)
	}
	if app.statusNote != app.tf("note.workspace_member_added", "DemoWS") {
		t.Fatalf("unexpected add note %q", app.statusNote)
	}
	app.handleDropPayloadToWorkspace(payload, "ws-test")
	if app.statusNote != app.tf("note.workspace_member_exists", "gamma.txt", "DemoWS") {
		t.Fatalf("duplicate drop note = %q", app.statusNote)
	}

	app.navigateWorkspace(tab, "ws-test", false)
	var gammaIdx int
	var gammaEnt provider.Entry
	for i, ent := range tab.Filtered {
		if samePathForHost(ent.HostID, ent.Path, gammaPath) {
			gammaIdx, gammaEnt = i, ent
		}
	}
	if gammaEnt.Path == "" {
		t.Fatalf("gamma missing after navigate: %+v", tab.Filtered)
	}
	tab.SelectedIdx = gammaIdx
	tab.SelectedSet = map[string]bool{
		workspaceSelectionKey(provider.LocalHostID, gammaPath):     true,
		workspaceSelectionKey("ghost-host", "/srv/ghost/file.log"): true,
	}
	drag := app.dragPayloadFor(tab, gammaEnt, gammaIdx)
	if drag.HostID != provider.LocalHostID || len(drag.Paths) != 1 || drag.Paths[0] != gammaPath {
		t.Fatalf("workspace multi-host drag payload must only carry same-host paths: %+v", drag)
	}
	tab.clearSelection()

	// Drop the member row onto the alpha folder member: real move + path rewrite.
	alphaPath := filepath.Join(root, "alpha")
	app.handleDropToDir(DragPayload{HostID: provider.LocalHostID, Paths: []string{gammaPath}}, provider.LocalHostID, alphaPath)
	movedPath := filepath.Join(alphaPath, "gamma.txt")
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, statErr := os.Stat(movedPath)
		wsNow, _ := app.workspaceByID("ws-test")
		updated := false
		for _, m := range wsNow.Members {
			if m.Path == movedPath {
				updated = true
			}
		}
		if statErr == nil && updated {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("drag move did not finish/rewrite in time: movedErr=%v members=%+v", statErr, wsNow.Members)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if app.statusNote != app.t("note.workspace_path_updated") {
		t.Fatalf("expected path updated hint after move, got %q", app.statusNote)
	}
}

func TestWorkspaceQuickJumpDefaultScopeAndReveal(t *testing.T) {
	app, eng, root := newWorkspaceTestApp(t)
	eng.Search.ConfigureSystemSearch(nil)
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", false)

	var queued []func()
	app.quickSearchAsyncFn = func(fn func()) { queued = append(queued, fn) }
	app.openQuickJump()
	if app.quickWorkspaceID != "ws-test" {
		t.Fatalf("opening Quick Jump on workspace root must default to workspace scope, got %q", app.quickWorkspaceID)
	}
	app.quickQuery = "needle"
	app.quickSearchGen++
	gen := app.quickSearchGen
	app.searchQuickJump("")
	if len(queued) == 0 {
		t.Fatal("expected queued quick search")
	}
	queued[len(queued)-1]()
	if len(app.quickHits) == 0 {
		t.Fatal("expected workspace-scoped hits")
	}
	var needle search.Hit
	for _, hit := range app.quickHits {
		if hit.Name == "nested_needle.txt" {
			needle = hit
		}
	}
	if needle.Path == "" {
		t.Fatalf("missing nested_needle hit: %+v", app.quickHits)
	}
	if !strings.HasPrefix(needle.DisplayPath, "DemoWS › alpha") {
		t.Fatalf("workspace hit display path = %q", needle.DisplayPath)
	}
	_ = gen
	app.revealQuickHitInSonar(needle, false)
	if tab.WorkspaceID != "" {
		t.Fatalf("revealing a hit must leave the virtual root")
	}
	if tab.Dir != filepath.Join(root, "alpha", "inner") {
		t.Fatalf("reveal navigated to %q", tab.Dir)
	}
	if tab.WorkspaceCtxID != "ws-test" || tab.WorkspaceCtxLabel != "alpha" {
		t.Fatalf("reveal must preserve workspace member context: id=%q label=%q", tab.WorkspaceCtxID, tab.WorkspaceCtxLabel)
	}
	crumbs := app.breadcrumbsForTab(tab)
	if len(crumbs) != 3 || crumbs[0].label != "DemoWS" || crumbs[1].label != "alpha" || crumbs[2].label != "inner" {
		t.Fatalf("unexpected crumbs after reveal: %+v", crumbs)
	}
	app.closeQuickJump()
}

func TestWorkspaceDeleteDefinitionFallsBackTabs(t *testing.T) {
	app, eng, root := newWorkspaceTestApp(t)
	app.homeDir = root
	tab := app.curTab()
	app.navigateWorkspace(tab, "ws-test", true)
	alphaEnt := provider.Entry{HostID: provider.LocalHostID, Path: filepath.Join(root, "alpha"), Name: "alpha", IsDir: true}
	app.openEntry(tab, alphaEnt)
	inner := filepath.Join(root, "alpha", "inner")
	app.navigateTo(tab, provider.LocalHostID, inner, "")
	if !tab.workspaceCtxValid() {
		t.Fatal("member tab should carry workspace context")
	}
	rootTab := app.openWorkspaceInNewTab(app.activeDirPaneID, "ws-test")
	if rootTab == nil || !rootTab.workspaceView() {
		t.Fatalf("expected workspace root tab, got %+v", rootTab)
	}
	if !app.deleteWorkspace("ws-test") {
		t.Fatal("deleteWorkspace returned false")
	}
	if got := eng.WorkspacesSnapshot(); len(got) != 0 {
		t.Fatalf("workspace definition must be removed from engine: %+v", got)
	}
	if app.statusNote != app.tf("note.workspace_removed", "DemoWS") {
		t.Fatalf("unexpected delete note %q", app.statusNote)
	}
	if tab.Dir != inner || tab.WorkspaceCtxID != "" {
		t.Fatalf("member tab must stay on real dir and drop ctx: dir=%q ctx=%q", tab.Dir, tab.WorkspaceCtxID)
	}
	if rootTab.WorkspaceID != "" || rootTab.CategoryID != "" || rootTab.Dir != root {
		t.Fatalf("root tab must fall back to local home: dir=%q id=%q cat=%q", rootTab.Dir, rootTab.WorkspaceID, rootTab.CategoryID)
	}
	if _, ok := app.workspaceByID("ws-test"); ok {
		t.Fatal("workspace cache should no longer contain deleted workspace")
	}
}

func TestWorkspaceMultiWindowEditorConflictWarnsThenOverwrites(t *testing.T) {
	app, eng, root := newWorkspaceTestApp(t)
	app2 := NewApp(eng, root)
	t.Cleanup(func() { app2.Close() })
	gammaPath := filepath.Join(root, "gamma.txt")
	if err := os.WriteFile(gammaPath, []byte("gamma"), 0o644); err != nil {
		t.Fatal(err)
	}
	app2.openWorkspaceEditor("ws-test")
	app2.workspaceEditName = "Renamed From Peer"
	app2.workspaceEditMembers = append(app2.workspaceEditMembers, config.WorkspaceMemberConfig{
		HostID: "local", Path: gammaPath, Name: "gamma.txt", Ext: ".txt",
	})

	// Peer window edits the workspace while app2's editor is open.
	if n := app.addMembersToWorkspace("ws-test", []provider.Entry{{HostID: provider.LocalHostID, Path: filepath.Join(root, "alpha", "top.txt"), Name: "top.txt"}}); n != 1 {
		t.Fatalf("peer add = %d", n)
	}
	app2.saveWorkspaceEditor()
	if app2.workspaceEditErr != app2.t("workspace.conflict_overwrite") || !app2.workspaceEditConfirmOverwrite || !app2.workspaceEditOpen {
		t.Fatalf("expected conflict warning first: err=%q confirm=%v open=%v", app2.workspaceEditErr, app2.workspaceEditConfirmOverwrite, app2.workspaceEditOpen)
	}
	if ws, _ := app2.workspaceByID("ws-test"); ws.Name != "DemoWS" {
		t.Fatalf("conflict must not overwrite before confirmation: %+v", ws)
	}
	app2.saveWorkspaceEditor()
	if app2.workspaceEditOpen || app2.workspaceEditErr != "" {
		t.Fatalf("second save should overwrite and close: open=%v err=%q", app2.workspaceEditOpen, app2.workspaceEditErr)
	}
	snap := eng.WorkspacesSnapshot()
	if len(snap) != 1 || snap[0].Name != "Renamed From Peer" {
		t.Fatalf("overwrite not applied: %+v", snap)
	}
}

// TestWorkspaceRenderSnapshots renders workspace UI states for issue/PR
// evidence. Guarded by SF_SNAPSHOT_DIR like TestRenderSnapshots; the
// screenshots are attached to Issue #134 rather than committed.
func TestWorkspaceRenderSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_SNAPSHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_SNAPSHOT_DIR to render workspace snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Deterministic sample tree with a local dir+file member and a
	// registered remote host (stub) member for the cross-host badge.
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	inner := filepath.Join(proj, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"README.md":                    "# demo\n",
		"main.go":                      "package main\n",
		filepath.Join("inner", "x.go"): "package inner\n",
		filepath.Join("alpha.txt"):     "alpha\n",
	} {
		p := filepath.Join(proj, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "beta.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "gamma.txt"), []byte("gamma"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{root}
	cfg.Workspaces = []config.WorkspaceConfig{{
		ID: "ws-demo", Name: "演示工作区", Icon: "code", Color: "blue",
		Members: []config.WorkspaceMemberConfig{
			{HostID: string(provider.LocalHostID), Path: proj, Name: "proj", IsDir: true},
			{HostID: string(provider.LocalHostID), Path: filepath.Join(root, "beta.txt"), Name: "beta.txt", Ext: ".txt"},
			{HostID: "demo-nas", Path: "/srv/nas/media", Name: "media", IsDir: true},
			{HostID: "ghost-host", Path: "/srv/ghost/file.log", Name: "file.log", Ext: ".log"},
		},
	}}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	eng.Registry.Register(&stubRemoteProvider{
		id: "demo-nas", name: "linux-nas", kind: "daemon",
		homeDir: "/srv/nas", online: true,
		entries: []provider.Entry{{HostID: "demo-nas", Path: "/srv/nas/media", Name: "media", IsDir: true}},
	})
	eng.Search.ConfigureSystemSearch(nil)

	app := NewApp(eng, root)
	defer app.Close()
	app.SetChromePlatform("darwin")
	tt := ui.NewTester(app.View, 1320, 840)
	tt.SetScale(2)
	tt.Frame()

	savePNG := func(name string) {
		t.Helper()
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

	tab := app.curTab()
	tt.Frame()
	savePNG("workspace-sidebar-zh-dark.png")

	app.navigateWorkspace(tab, "ws-demo", true)
	tt.Frame()
	savePNG("workspace-root-zh-dark.png")

	app.openWorkspaceEditor("ws-demo")
	tt.Frame()
	savePNG("workspace-editor-zh-dark.png")
	app.nextWorkspaceEditorStep()
	tt.Frame()
	savePNG("workspace-editor-members-zh-dark.png")
	app.closeWorkspaceEditor()
	tt.Frame()

	app.openEntry(tab, provider.Entry{HostID: provider.LocalHostID, Path: proj, Name: "proj", IsDir: true})
	tt.Frame()
	// Expand the active tab's feature bar so the virtual breadcrumb
	// (演示工作区 › proj) is visible in the screenshot.
	if pane := app.activeDirPane(); pane != nil {
		app.ensureFeatureTabExpanded(pane, tab)
	}
	tt.Frame()
	savePNG("workspace-member-inner-zh-dark.png")

	app.navigateWorkspace(tab, "ws-demo", true)
	var queued []func()
	app.quickSearchAsyncFn = func(fn func()) { queued = append(queued, fn) }
	app.openQuickJump()
	tt.Frame()
	for _, fn := range queued {
		fn()
	}
	queued = nil
	tt.Frame()
	app.quickWorkspaceID = "ws-demo"
	app.quickQuery = "inner"
	app.quickSearchGen++
	app.searchQuickJumpWorkspace(app.quickSearchGen, "inner", parseQuickTestQuery("inner"))
	for _, fn := range queued {
		fn()
	}
	tt.Frame()
	savePNG("workspace-quickjump-zh-dark.png")
	app.closeQuickJump()
}

type connectableStubRemoteProvider struct {
	*stubRemoteProvider
	onlineFlag atomic.Bool
	connects   atomic.Int32
	connectErr error
}

func (p *connectableStubRemoteProvider) Online() bool { return p.onlineFlag.Load() }

func (p *connectableStubRemoteProvider) Connect(context.Context) error {
	p.connects.Add(1)
	if p.connectErr != nil {
		return p.connectErr
	}
	p.onlineFlag.Store(true)
	return nil
}

func waitWorkspaceCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWorkspaceEditorTwoStepFlowAndOfflineHostReconnect(t *testing.T) {
	app, eng, _ := newWorkspaceTestApp(t)
	nas := &connectableStubRemoteProvider{stubRemoteProvider: &stubRemoteProvider{
		id: "nas-offline", name: "nas-offline", kind: "ssh", homeDir: "/srv/nas",
		entries: []provider.Entry{{HostID: "nas-offline", Path: "/srv/nas/media", Name: "media", IsDir: true}},
	}}
	eng.Registry.Register(nas)
	bad := &connectableStubRemoteProvider{
		stubRemoteProvider: &stubRemoteProvider{
			id: "bad-offline", name: "bad-offline", kind: "smb", homeDir: "/srv/bad",
		},
		connectErr: errors.New("permission denied"),
	}
	eng.Registry.Register(bad)
	plain := &stubRemoteProvider{id: "plain-offline", name: "plain-offline", kind: "daemon", homeDir: "/srv/plain"}
	eng.Registry.Register(plain)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.openWorkspaceEditor("")
	tt.Frame()

	// Step 1 is focused on name/icon/color only; members are not shown yet.
	if app.workspaceEditStep != workspaceEditorStepDetails || !tt.HasText(app.t("workspace.icon")) || !tt.HasText(app.t("workspace.color")) {
		t.Fatalf("expected step 1 details, step=%d texts=%v", app.workspaceEditStep, tt.Texts())
	}
	if tt.HasText(app.t("workspace.pick_hint")) || tt.HasText(app.t("workspace.selected")) {
		t.Fatalf("members picker must not render on step 1: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("workspace.next_members"))
	if app.workspaceEditStep != workspaceEditorStepDetails || app.workspaceEditErr != app.t("workspace.name_required") {
		t.Fatalf("empty name must stay on step 1 with error, step=%d err=%q", app.workspaceEditStep, app.workspaceEditErr)
	}

	app.workspaceEditName = " Two Step WS "
	app.workspaceEditIcon = "rocket"
	app.workspaceEditColor = "teal"
	tt.Frame()
	clickRoleButton(t, tt, app.t("workspace.next_members"))
	if app.workspaceEditStep != workspaceEditorStepMembers || app.workspaceEditErr != "" {
		t.Fatalf("next must enter step 2 cleanly, step=%d err=%q", app.workspaceEditStep, app.workspaceEditErr)
	}
	if !tt.HasText(app.t("workspace.selected")) || !tt.HasText(app.t("workspace.pick_hint")) {
		t.Fatalf("step 2 must show the member picker: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("workspace.back"))
	if app.workspaceEditStep != workspaceEditorStepDetails || !tt.HasText(app.t("workspace.icon")) {
		t.Fatalf("back must return to step 1")
	}
	clickRoleButton(t, tt, app.t("workspace.next_members"))

	// Selecting an offline host should attempt a real connection first,
	// then show its member picker instead of an immediate offline error.
	if err := tt.Click("nas-offline"); err != nil {
		t.Fatalf("click offline host: %v", err)
	}
	tt.Frame()
	waitWorkspaceCondition(t, 2*time.Second, "offline host connect and load", func() bool {
		return nas.connects.Load() == 1 && app.workspacePickerConnectingHost == "" && len(app.workspacePickerEntries) == 1
	})
	tt.Frame()
	if app.workspacePickerHost != "nas-offline" || app.workspacePickerErr != "" {
		t.Fatalf("expected connected host picker, host=%q err=%q", app.workspacePickerHost, app.workspacePickerErr)
	}
	if !tt.HasText("media") {
		t.Fatalf("connected host entries must render: %v", tt.Texts())
	}
	if err := tt.Click("media"); err != nil {
		t.Fatalf("select connected entry: %v", err)
	}
	tt.Frame()
	if app.workspacePickerSelectedKey != "nas-offline:/srv/nas/media" || len(app.workspaceEditMembers) != 0 {
		t.Fatalf("left row click must select only, key=%q members=%+v", app.workspacePickerSelectedKey, app.workspaceEditMembers)
	}
	clickRoleButton(t, tt, app.t("workspace.add_selected"))
	if len(app.workspaceEditMembers) != 1 || app.workspaceEditMembers[0].HostID != "nas-offline" {
		t.Fatalf("expected media member from reconnected host, got %+v", app.workspaceEditMembers)
	}
	if app.workspacePickerSelectedKey != "" {
		t.Fatalf("selection should clear after moving to right, got %q", app.workspacePickerSelectedKey)
	}
	// Shuttle back from right to left, then re-add before saving.
	app.workspaceMemberSelectedKey = "nas-offline\x00/srv/nas/media"
	tt.Frame()
	clickRoleButton(t, tt, app.t("workspace.remove_selected"))
	if len(app.workspaceEditMembers) != 0 || app.workspaceMemberSelectedKey != "" {
		t.Fatalf("remove selected must move member back, members=%+v selected=%q", app.workspaceEditMembers, app.workspaceMemberSelectedKey)
	}
	if err := tt.Click("media"); err != nil {
		t.Fatalf("re-select connected entry: %v", err)
	}
	tt.Frame()
	clickRoleButton(t, tt, app.t("workspace.add_selected"))
	if len(app.workspaceEditMembers) != 1 {
		t.Fatalf("expected media member re-added, got %+v", app.workspaceEditMembers)
	}

	// If reconnect actually fails, show the connection failure (not just "offline").
	if err := tt.Click("bad-offline"); err != nil {
		t.Fatalf("click failing offline host: %v", err)
	}
	tt.Frame()
	waitWorkspaceCondition(t, 2*time.Second, "failing host connect", func() bool {
		return bad.connects.Load() == 1 && app.workspacePickerConnectingHost == ""
	})
	tt.Frame()
	wantErr := app.tf("workspace.connect_failed", "bad-offline", "permission denied")
	if app.workspacePickerErr != wantErr || app.workspacePickerHost != "bad-offline" {
		t.Fatalf("expected connect_failed %q, got %q host=%q", wantErr, app.workspacePickerErr, app.workspacePickerHost)
	}
	if app.workspacePickerErr == app.tf("workspace.member_offline", "bad-offline") {
		t.Fatalf("failed connect must not collapse into a generic offline message")
	}

	// Hosts without on-demand connection support explain why they cannot connect.
	if err := tt.Click("plain-offline"); err != nil {
		t.Fatalf("click non-connectable offline host: %v", err)
	}
	tt.Frame()
	if app.workspacePickerErr != app.tf("workspace.connect_unavailable", "plain-offline") {
		t.Fatalf("expected connect_unavailable, got %q", app.workspacePickerErr)
	}

	// Switch back to the connected host and save the workspace from step 2.
	if err := tt.Click("nas-offline"); err != nil {
		t.Fatalf("re-select connected host: %v", err)
	}
	tt.Frame()
	waitWorkspaceCondition(t, 2*time.Second, "reconnected host entries", func() bool {
		return app.workspacePickerConnectingHost == "" && app.workspacePickerHost == "nas-offline" && len(app.workspacePickerEntries) == 1
	})
	tt.Frame()
	clickRoleButton(t, tt, app.t("dialog.confirm"))
	if app.workspaceEditOpen || app.workspaceEditErr != "" {
		t.Fatalf("save from step 2 failed: open=%v err=%q", app.workspaceEditOpen, app.workspaceEditErr)
	}
	created, ok := wsByName(app.workspaces, "Two Step WS")
	if !ok || created.Icon != "rocket" || created.Color != "teal" || len(created.Members) != 1 || created.Members[0].HostID != "nas-offline" {
		t.Fatalf("unexpected created workspace: %+v ok=%v", created, ok)
	}
}
