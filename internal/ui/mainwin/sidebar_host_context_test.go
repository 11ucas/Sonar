package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newGlobalSidebarTestApp(t *testing.T, extraWorkspaces []config.WorkspaceConfig) (*App, *engine.Engine, string, *stubRemoteProvider, *stubRemoteProvider, string) {
	t.Helper()
	localDir := t.TempDir()
	localFavorite := filepath.Join(localDir, "local-only")
	if err := os.Mkdir(localFavorite, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{{
		Path:  localFavorite,
		Label: "LOCAL-ONLY",
		Kind:  FavKindCustom,
	}}
	cfg.Workspaces = extraWorkspaces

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

	sshHost := &stubRemoteProvider{
		id:      "ssh-linux",
		name:    "linux-box",
		kind:    "ssh",
		homeDir: "/home/ops",
		online:  true,
		entries: []provider.Entry{
			{HostID: "ssh-linux", Path: "/home/ops/Projects", Name: "Projects", IsDir: true},
			{HostID: "ssh-linux", Path: "/home/ops/docs", Name: "docs", IsDir: true},
		},
	}
	daemonHost := &stubRemoteProvider{
		id:      "daemon-nas",
		name:    "nas",
		kind:    "daemon",
		homeDir: "/srv/nas",
		online:  true,
		indexed: true,
		entries: []provider.Entry{
			{HostID: "daemon-nas", Path: "/srv/nas/media", Name: "media", IsDir: true},
		},
	}
	eng.Registry.Register(sshHost)
	eng.Registry.Register(daemonHost)

	app := NewApp(eng, localDir)
	t.Cleanup(func() { app.Close() })
	return app, eng, localDir, sshHost, daemonHost, localFavorite
}

func TestSidebarStaysGlobalAcrossRemoteHostNavigation(t *testing.T) {
	app, _, _, sshHost, daemonHost, localFavorite := newGlobalSidebarTestApp(t, nil)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if !tt.HasText("LOCAL-ONLY") {
		t.Fatal("expected local favorites in Onboarding")
	}
	for _, want := range []string{"linux-box", "nas"} {
		if !tt.HasText(want) {
			t.Fatalf("expected remote devices in Onboarding Locations: %q", want)
		}
	}
	if tt.HasText("This Machine") || tt.HasText("AI Categories") {
		t.Fatal("expected no top-left device selector or retired AI categories")
	}

	if err := tt.Click("linux-box"); err != nil {
		t.Fatalf("click remote device row: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != sshHost.id || app.curTab().Dir != sshHost.homeDir {
		t.Fatalf("expected current tab on ssh host, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	if app.WindowTitle() != "Sonar" {
		t.Fatalf("window title should stay neutral for remote folders, got %q", app.WindowTitle())
	}
	if got := strings.Count(strings.Join(tt.Texts(), "\n"), "linux-box"); got < 1 {
		t.Fatalf("expected path host badge for linux-box, count=%d", got)
	}

	// Onboarding stays global while a separate remote directory tab exists.
	openOnboardingForTest(t, app, tt)
	for _, want := range []string{"LOCAL-ONLY", "Favorites", "Workspaces", "Locations & Devices", "linux-box", "nas"} {
		if !tt.HasText(want) {
			t.Fatalf("global Onboarding should keep showing %q while viewing remote directory", want)
		}
	}

	// Connection route details are not shown inline on the device card.
	tt.Move(900, 600)
	tt.Frame()
	for _, hidden := range []string{app.t("settings.path_relay"), app.t("settings.path_lan")} {
		if tt.HasText(hidden) {
			t.Fatalf("connection route %q should only appear in the hover popover; texts=%v", hidden, tt.Texts())
		}
	}

	// Mobile/daemon remote host navigation still leaves local tiles visible.
	if err := tt.Click("nas"); err != nil {
		t.Fatalf("click second remote device: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != daemonHost.id {
		t.Fatalf("expected daemon navigation, host=%s", app.curTab().HostID)
	}
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("LOCAL-ONLY") || !tt.HasText(sshHost.name) {
		t.Fatalf("expected daemon navigation without losing global Onboarding content; texts=%v", tt.Texts())
	}

	if err := tt.Click("LOCAL-ONLY"); err != nil {
		t.Fatalf("click local favorite from remote directory: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != provider.LocalHostID || !samePathForHost(provider.LocalHostID, app.curTab().Dir, localFavorite) {
		t.Fatalf("local favorite should navigate back locally, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("LOCAL-ONLY") || !tt.HasText("linux-box") {
		t.Fatal("global Onboarding should remain stable after returning local")
	}
}

func TestWorkspaceRemoteMemberKeepsSidebarAndShowsPathBadge(t *testing.T) {
	ws := []config.WorkspaceConfig{{
		ID: "ws-remote", Name: "RemoteWS", Icon: "folder", Color: "blue",
		Members: []config.WorkspaceMemberConfig{{
			HostID: "ssh-linux", Path: "/home/ops/Projects", Name: "Projects", IsDir: true,
		}},
	}}
	app, _, _, sshHost, _, _ := newGlobalSidebarTestApp(t, ws)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if err := tt.Click("RemoteWS"); err != nil {
		t.Fatalf("open workspace: %v", err)
	}
	tt.Frame()
	if !app.curTab().workspaceView() {
		t.Fatal("expected workspace virtual root")
	}
	app.openEntry(app.curTab(), provider.Entry{HostID: sshHost.id, Path: "/home/ops/Projects", Name: "Projects", IsDir: true})
	tt.Frame()
	tab := app.curTab()
	if tab.HostID != sshHost.id || !tab.workspaceCtxValid() {
		t.Fatalf("expected remote workspace member context, got host=%s dir=%s ctx=%q", tab.HostID, tab.Dir, tab.WorkspaceCtxID)
	}
	for _, want := range []string{"Projects", "linux-box"} {
		if !tt.HasText(want) {
			t.Fatalf("expected remote workspace member view to show %q; texts=%v", want, tt.Texts())
		}
	}
	if !app.tabShowsPathHostBadge(tab) {
		t.Fatal("remote workspace member should expose host badge in path bar")
	}
	beforeBadge := strings.Count(strings.Join(tt.Texts(), "\n"), sshHost.name)
	if beforeBadge < 1 {
		t.Fatalf("remote workspace member breadcrumb missing device badge (count=%d)", beforeBadge)
	}
	app.ensureFeatureTabExpanded(app.activeDirPane(), tab)
	tt.Frame()
	if afterBadge := strings.Count(strings.Join(tt.Texts(), "\n"), sshHost.name); afterBadge < 1 {
		t.Fatalf("remote workspace member breadcrumb missing device badge after expand (count=%d)", afterBadge)
	}
	app.collapseFeatureTab(app.activeDirPane())
	tt.Frame()
	if title := app.WindowTitle(); title != "Sonar — RemoteWS" {
		t.Fatalf("workspace window title = %q, want workspace name", title)
	}

	openOnboardingForTest(t, app, tt)
	for _, want := range []string{"LOCAL-ONLY", "RemoteWS", "linux-box", "nas", "Locations & Devices"} {
		if !tt.HasText(want) {
			t.Fatalf("expected global Onboarding to stay visible inside remote workspace member; missing %q", want)
		}
	}
	if err := tt.Click("LOCAL-ONLY"); err != nil {
		t.Fatalf("leave workspace via local favorite: %v", err)
	}
	tt.Frame()
	tab = app.curTab()
	if tab.HostID != provider.LocalHostID || tab.WorkspaceCtxID != "" {
		t.Fatalf("expected Onboarding location navigation to clear workspace context, host=%s ctx=%q", tab.HostID, tab.WorkspaceCtxID)
	}
}

func TestCrossHostBackForwardHistory(t *testing.T) {
	app, _, localDir, sshHost, _, localFavorite := newGlobalSidebarTestApp(t, nil)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()

	app.navigateSidebarLocation(tab, sshHost.id, sshHost.homeDir)
	app.navigateSidebarLocation(tab, sshHost.id, "/home/ops/docs")
	app.navigateSidebarLocation(tab, provider.LocalHostID, localFavorite)
	tt.Frame()
	if tab.HostID != provider.LocalHostID || !samePathForHost(provider.LocalHostID, tab.Dir, localFavorite) {
		t.Fatalf("setup local target failed: %s:%s", tab.HostID, tab.Dir)
	}

	check := func(step string, hostID provider.HostID, dir string) {
		t.Helper()
		if tab.HostID != hostID || !samePathForHost(hostID, tab.Dir, dir) {
			t.Fatalf("%s: got %s:%s, want %s:%s", step, tab.HostID, tab.Dir, hostID, dir)
		}
	}
	app.goBack(tab)
	tt.Frame()
	check("back 1", sshHost.id, "/home/ops/docs")
	app.goBack(tab)
	check("back 2", sshHost.id, "/home/ops")
	app.goBack(tab)
	check("back 3", provider.LocalHostID, localDir)
	app.goForward(tab)
	check("forward 1", sshHost.id, "/home/ops")
	app.goForward(tab)
	check("forward 2", sshHost.id, "/home/ops/docs")
	app.goForward(tab)
	check("forward 3", provider.LocalHostID, localFavorite)
}

func TestSidebarRemoteDeviceContextMenuAndGlobalFavoriteAdd(t *testing.T) {
	app, _, _, sshHost, _, _ := newGlobalSidebarTestApp(t, nil)
	app.favoriteAsyncFn = func(fn func()) { fn() }
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if err := tt.RightClick("linux-box"); err != nil {
		t.Fatalf("right-click remote location: %v", err)
	}
	tt.Frame()
	for _, want := range []string{app.t("device.reconnect"), app.t("settings.devices_edit"), app.t("device.remove_host")} {
		if !tt.HasText(want) {
			t.Fatalf("remote location context menu missing %q", want)
		}
	}
	if err := tt.Click(app.t("settings.devices_edit")); err != nil {
		t.Fatalf("choose edit device: %v", err)
	}
	tt.Frame()
	if !app.addHostOpen || app.addHostMode != "edit" || app.addHostEditID != sshHost.id {
		t.Fatalf("expected edit-host modal for %s, open=%v mode=%q edit=%q", sshHost.id, app.addHostOpen, app.addHostMode, app.addHostEditID)
	}
	app.closeHostModal()
	tt.Frame()

	if err := tt.RightClick("linux-box"); err != nil {
		t.Fatalf("right-click remote location for reconnect: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.t("device.reconnect")); err != nil {
		t.Fatalf("choose reconnect: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != sshHost.id || app.curTab().Dir != sshHost.homeDir {
		t.Fatalf("reconnect should open remote location, got %s:%s", app.curTab().HostID, app.curTab().Dir)
	}

	// Adding a remote favorite puts it in the global Favorites section above,
	// labeled with its host and online status.
	app.addFavoriteForHost(sshHost.id, "/home/ops/OnlyFavorite")
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("OnlyFavorite") {
		t.Fatalf("expected remote favorite in global Favorites; texts=%v", tt.Texts())
	}
	if !tt.HasText(sshHost.name + " · " + app.t("device.online")) {
		t.Fatalf("expected remote favorite host status label for %q; texts=%v", sshHost.name, tt.Texts())
	}
}

func TestPathBarShowsRemoteHostBadge(t *testing.T) {
	app, _, _, sshHost, _, _ := newGlobalSidebarTestApp(t, nil)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if app.tabShowsPathHostBadge(app.curTab()) {
		t.Fatal("local directory must not show remote host badge")
	}
	countName := func() int {
		return strings.Count(strings.Join(tt.Texts(), "\n"), sshHost.name)
	}

	app.navigateSidebarLocation(app.curTab(), sshHost.id, sshHost.homeDir)
	tt.Frame()
	collapsedCount := countName()
	if collapsedCount < 1 {
		t.Fatalf("breadcrumb should render host badge with %q immediately (count=%d)", sshHost.name, collapsedCount)
	}
	app.ensureFeatureTabExpanded(app.activeDirPane(), app.curTab())
	tt.Frame()
	if !app.tabShowsPathHostBadge(app.curTab()) {
		t.Fatal("remote directory should show path host badge")
	}
	if expandedCount := countName(); expandedCount < 1 {
		t.Fatalf("breadcrumb should keep rendering host badge with %q after expand (count=%d)", sshHost.name, expandedCount)
	}
}
