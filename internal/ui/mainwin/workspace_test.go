package mainwin

import (
	"os"
	"path/filepath"
	"testing"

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
	if !tt.HasText(app.t("sidebar.workspaces")) {
		t.Fatalf("expected workspace section header")
	}
	if !tt.HasText(app.t("sidebar.workspaces_empty")) {
		t.Fatalf("expected empty-workspace hint")
	}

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
