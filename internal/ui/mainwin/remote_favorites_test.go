package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type stubFavoritesRemoteProvider struct {
	stubRemoteProvider
	hostOS    string
	favorites []provider.Favorite
	favKnown  bool
}

func (s *stubFavoritesRemoteProvider) HostOS() string { return s.hostOS }

func (s *stubFavoritesRemoteProvider) HostFavorites() ([]provider.Favorite, bool) {
	if !s.favKnown {
		return nil, false
	}
	out := make([]provider.Favorite, len(s.favorites))
	copy(out, s.favorites)
	return out, true
}

func TestSidebarRemoteFavoritesCrossOSLabelsAndWindowsPaths(t *testing.T) {
	localDir := t.TempDir()
	localOnly := filepath.Join(localDir, "LocalOnlyFolder")
	if err := os.Mkdir(localOnly, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{
		{Path: localOnly, Label: "LocalOnlyFolder", Kind: FavKindCustom},
	}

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

	macRemote := &stubFavoritesRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "daemon-mac",
			name:    "MacBook",
			kind:    "daemon",
			homeDir: "/Users/alice",
			online:  true,
			indexed: true,
		},
		hostOS:   "darwin",
		favKnown: true,
		favorites: []provider.Favorite{
			{Kind: FavKindHome, Label: "Home", Path: "/Users/alice"},
			{Kind: FavKindDocuments, Label: "Documents", Path: "/Users/alice/Documents"},
			{Kind: FavKindApplications, Label: "Applications", Path: "/Applications"},
			{Kind: FavKindCustom, Label: "ClientWork", Path: "/Users/alice/ClientWork"},
		},
	}

	winRemote := &stubFavoritesRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "daemon-win",
			name:    "WinPC",
			kind:    "daemon",
			homeDir: `C:\Users\Alice`,
			online:  true,
			indexed: true,
		},
		hostOS:   "windows",
		favKnown: true,
		favorites: []provider.Favorite{
			{Kind: FavKindHome, Label: "Home", Path: `C:\Users\Alice`},
			{Kind: FavKindDocuments, Label: "Documents", Path: `C:\Users\Alice\Documents`},
			{Kind: FavKindPictures, Label: "Pictures", Path: `C:\Users\Alice\Pictures`},
			{Kind: FavKindCustom, Label: "", Path: `D:\Work\RepoA\`},
		},
	}

	emptyRemote := &stubFavoritesRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "daemon-empty",
			name:    "MinimalLinux",
			kind:    "daemon",
			homeDir: "/home/minimal",
			online:  true,
			indexed: true,
		},
		hostOS:    "linux",
		favKnown:  true,
		favorites: []provider.Favorite{},
	}

	legacyRemote := &stubFavoritesRemoteProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "daemon-legacy",
			name:    "OldDaemon",
			kind:    "daemon",
			homeDir: "/home/old",
			online:  true,
			indexed: true,
		},
		favKnown: false,
	}

	eng.Registry.Register(macRemote)
	eng.Registry.Register(winRemote)
	eng.Registry.Register(emptyRemote)
	eng.Registry.Register(legacyRemote)

	app := NewApp(eng, localDir)
	defer app.Close()
	// Simulate client running on Windows while viewing macOS remote, and vice versa.
	app.SetChromePlatform("windows")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Remote device favorites are folded under the device row in Locations;
	// local Favorites stay visible and do not get mixed with remote favorites.
	app.setSidebarRemoteExpanded(macRemote.id, true)
	tt.Frame()
	if !tt.HasText("LocalOnlyFolder") {
		t.Fatal("global sidebar should keep local favorites visible")
	}
	for _, want := range []string{"主目录", "文稿", "应用程序", "ClientWork"} {
		if !tt.HasText(want) {
			t.Fatalf("expected macOS remote sidebar to show %q", want)
		}
	}
	if err := tt.Click("应用程序"); err != nil {
		t.Fatalf("click remote Applications: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != macRemote.id || app.curTab().Dir != "/Applications" {
		t.Fatalf("unexpected location after clicking remote Applications: host=%q dir=%q", app.curTab().HostID, app.curTab().Dir)
	}

	// 2. Collapse macOS and expand Windows remote while local chrome is darwin:
	// should use Windows ZH term ("文档") + basename "RepoA".
	app.setSidebarRemoteExpanded(macRemote.id, false)
	app.setSidebarRemoteExpanded(winRemote.id, true)
	app.SetChromePlatform("darwin")
	tt.Frame()
	if !tt.HasText("LocalOnlyFolder") {
		t.Fatal("local favorites must remain visible in global sidebar")
	}
	for _, want := range []string{"主目录", "文档", "图片", "RepoA"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Windows remote sidebar to show %q", want)
		}
	}
	if tt.HasText("文稿") || tt.HasText("应用程序") {
		t.Fatal("macOS terms leaked into collapsed macOS device row")
	}
	if err := tt.Click("文档"); err != nil {
		t.Fatalf("click Windows remote Documents: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != winRemote.id || app.curTab().Dir != `C:\Users\Alice\Documents` {
		t.Fatalf("unexpected Windows remote location: host=%q dir=%q", app.curTab().HostID, app.curTab().Dir)
	}
	if !samePathForHost(winRemote.id, `c:\users\alice\documents\`, app.curTab().Dir) {
		t.Fatal("expected Windows remote path comparison to be case-insensitive and trailing-slash tolerant")
	}
	if gotParent := app.parentDirForTab(app.curTab()); gotParent != `C:\Users\Alice` {
		t.Fatalf("parentDirForTab(Windows Documents) = %q, want C:\\Users\\Alice", gotParent)
	}
	if gotRootParent := dirPathForHost(winRemote.id, `C:\`); gotRootParent != `C:\` {
		t.Fatalf("dirPathForHost(C:\\) = %q, want C:\\", gotRootParent)
	}
	if gotTitle := app.tabDisplayTitle(app.curTab()); gotTitle != "Documents" {
		t.Fatalf("tabDisplayTitle(Windows Documents) = %q, want Documents", gotTitle)
	}
	crumbs := app.breadcrumbsForTab(app.curTab())
	if len(crumbs) != 2 || crumbs[0].label != "~" || crumbs[0].path != `C:\Users\Alice` || crumbs[1].label != "Documents" || crumbs[1].path != `C:\Users\Alice\Documents` {
		t.Fatalf("unexpected Windows breadcrumbs: %+v", crumbs)
	}

	if err := tt.Click("RepoA"); err != nil {
		t.Fatalf("click Windows custom RepoA: %v", err)
	}
	tt.Frame()
	if app.curTab().Dir != `D:\Work\RepoA` {
		t.Fatalf("expected cleaned Windows custom dir D:\\Work\\RepoA, got %q", app.curTab().Dir)
	}
	driveCrumbs := app.breadcrumbsForTab(app.curTab())
	if len(driveCrumbs) != 3 || driveCrumbs[0].label != `D:\` || driveCrumbs[1].path != `D:\Work` || driveCrumbs[2].path != `D:\Work\RepoA` {
		t.Fatalf("unexpected non-home Windows breadcrumbs: %+v", driveCrumbs)
	}

	// 3. Expand remote host with explicitly cleared favorites: shows empty state without reset button.
	app.setSidebarRemoteExpanded(winRemote.id, false)
	app.setSidebarRemoteExpanded(emptyRemote.id, true)
	tt.Frame()
	if !tt.HasText("暂无常用位置") {
		t.Fatal("expected empty remote favorites notice")
	}
	if tt.HasText("恢复默认") {
		t.Fatal("read-only remote empty favorites must not render Reset Defaults button")
	}

	// 4. Expand legacy daemon (known=false): falls back to single Home entry.
	app.setSidebarRemoteExpanded(emptyRemote.id, false)
	app.setSidebarRemoteExpanded(legacyRemote.id, true)
	tt.Frame()
	if !tt.HasText("主目录") || tt.HasText("暂无常用位置") {
		t.Fatal("legacy daemon should fall back to single Home entry")
	}
}

func TestSidebarRemoteFavoritesLiveRefreshAndOfflineFallback(t *testing.T) {
	remoteHome := t.TempDir()
	remoteProjects := t.TempDir()
	dirAlpha := filepath.Join(remoteProjects, "AlphaBox")
	dirBeta := filepath.Join(remoteProjects, "BetaBox")
	for _, d := range []string{dirAlpha, dirBeta} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	remoteCfg := config.Default()
	remoteCfg.IndexRoots = []string{remoteHome}
	remoteEng, err := engine.New(remoteCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer remoteEng.Close()

	var favMu sync.RWMutex
	remoteFavs := []provider.Favorite{
		{Kind: FavKindHome, Label: "Home", Path: remoteHome},
		{Kind: FavKindCustom, Label: "AlphaBox", Path: dirAlpha},
	}

	srv, err := daemon.NewServer(daemon.Options{
		IdentityDir: t.TempDir(),
		DisplayName: "RemoteLinux",
		OS:          "linux",
		LocalFS:     remoteEng.Registry.Local(),
		Store:       remoteEng.Store,
		Search:      remoteEng.Search,
		Favorites: func() ([]provider.Favorite, bool) {
			favMu.RLock()
			defer favMu.RUnlock()
			out := make([]provider.Favorite, len(remoteFavs))
			copy(out, remoteFavs)
			return out, true
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start("127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	code, err := srv.GeneratePairingCode(5 * time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	localDir := t.TempDir()
	clientCfg := config.Default()
	clientCfg.Language = i18n.LangEN
	clientCfg.IndexRoots = []string{localDir}
	clientEng, err := engine.New(clientCfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer clientEng.Close()

	dp, err := clientEng.PairAndAddDaemon(context.Background(), "RemoteLinux", "https://"+srv.Addr(), code)
	if err != nil {
		t.Fatal(err)
	}

	app := NewApp(clientEng, localDir)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)

	app.SelectDevice(dp.HostID(), remoteHome)
	app.setSidebarRemoteExpanded(dp.HostID(), true)
	tt.Frame()
	if !tt.HasText("AlphaBox") || tt.HasText("BetaBox") {
		t.Fatal("expected initial synced remote favorite AlphaBox")
	}

	// Update remote favorites and trigger manual tab refresh.
	favMu.Lock()
	remoteFavs = []provider.Favorite{
		{Kind: FavKindHome, Label: "Home", Path: remoteHome},
		{Kind: FavKindCustom, Label: "BetaBox", Path: dirBeta},
	}
	favMu.Unlock()

	app.reloadVisibleTabs()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("BetaBox") && !tt.HasText("AlphaBox") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !tt.HasText("BetaBox") || tt.HasText("AlphaBox") {
		t.Fatal("expected sidebar to refresh to BetaBox after remote update")
	}

	// Shut down remote daemon; sidebar must still display cached BetaBox.
	_ = srv.Close()
	app.reloadVisibleTabs()
	time.Sleep(80 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("BetaBox") {
		t.Fatal("expected offline remote host to keep showing last cached favorite BetaBox")
	}
}
