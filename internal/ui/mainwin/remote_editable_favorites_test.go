package mainwin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/egoist/mygo/ui"
)

type stubSSHProbeProvider struct {
	stubRemoteProvider
	hostOS     string
	epoch      uint64
	probeFavs  []provider.Favorite
	probeErr   error
	probeCalls int
}

func (s *stubSSHProbeProvider) HostOS() string { return s.hostOS }

func (s *stubSSHProbeProvider) ConnectionGeneration() uint64 { return s.epoch }

func (s *stubSSHProbeProvider) ProbeDefaultFavorites(context.Context) ([]provider.Favorite, error) {
	s.probeCalls++
	if s.probeErr != nil {
		return nil, s.probeErr
	}
	return append([]provider.Favorite(nil), s.probeFavs...), nil
}

func newS3FavoritesTestApp(t *testing.T) (*App, *engine.Engine) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("list-type") != "2" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprint(w, "<ListBucketResult>")
		prefix := q.Get("prefix")
		switch prefix {
		case "start/":
			if q.Get("delimiter") == "/" {
				fmt.Fprint(w, "<CommonPrefixes><Prefix>start/logs/</Prefix></CommonPrefixes><CommonPrefixes><Prefix>start/docs/</Prefix></CommonPrefixes>")
			}
		case "start/logs/", "start/docs/":
			fmt.Fprintf(w, "<Contents><Key>%sfile.txt</Key><Size>1</Size></Contents>", prefix)
		}
		fmt.Fprint(w, "</ListBucketResult>")
	}))
	t.Cleanup(server.Close)

	localDir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = nil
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
	p, err := s3prov.New(context.Background(), s3prov.Config{
		ID: "s3-fav", Bucket: "test-bucket", Prefix: "start/", Region: "auto",
		PathStyle: true, Manual: true, ReadOnly: true, Endpoint: server.URL,
	}, &s3prov.Credentials{AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	eng.Registry.Register(p)
	app := NewAppForHost(eng, p.HostID(), "/")
	t.Cleanup(app.Close)
	app.favoriteAsyncFn = func(fn func()) { fn() }
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	app.treeLoadAsyncFn = func(fn func()) { fn() }
	return app, eng
}

func TestS3EditableFavoritesMenusLabelsAndValidation(t *testing.T) {
	app, eng := newS3FavoritesTestApp(t)
	hostID := provider.HostID("s3-fav")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	onb := openOnboardingForTest(t, app, tt)

	if !tt.HasText("Home") {
		t.Fatal("expected S3 default root favorite to render as Home on Onboarding")
	}
	if initialized, items := eng.HostFavoritesSnapshot(hostID); initialized || len(items) != 0 {
		t.Fatalf("S3 must not probe or persist defaults eagerly: initialized=%v items=%+v", initialized, items)
	}
	app.closeDirTab(app.activeDirPane().ID, onb.ID)
	tt.Frame()
	s3Tab := app.curTab()

	// Folder entry menu adds the S3 virtual directory and stores a decoded label.
	if err := tt.RightClick("logs"); err != nil {
		t.Fatalf("right click logs folder: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.add_favorite")); err != nil {
		t.Fatalf("choose More -> Add to Favorites: %v", err)
	}
	tt.Frame()
	initialized, items := eng.HostFavoritesSnapshot(hostID)
	if !initialized || len(items) != 2 || items[0].Path != "/" || items[1].Path != "/d-logs" || items[1].Label != "logs" || items[1].Kind != FavKindCustom {
		t.Fatalf("unexpected S3 favorites after add: initialized=%v items=%+v", initialized, items)
	}

	// Duplicate add uses normalized path comparison and reports already exists.
	app.addRemoteFavoriteValidated(hostID, "/d-logs")
	if !strings.Contains(app.statusNote, "already in Favorites") {
		t.Fatalf("expected duplicate status note, got %q", app.statusNote)
	}
	app.addFavoriteForHost(hostID, "/d-logs/")
	if !strings.Contains(app.statusNote, "already in Favorites") {
		t.Fatalf("expected duplicate status note for trailing slash, got %q", app.statusNote)
	}
	if _, items = eng.HostFavoritesSnapshot(hostID); len(items) != 2 {
		t.Fatalf("duplicate add changed favorites: %+v", items)
	}

	// Missing S3 prefix is rejected via provider Stat validation.
	app.addFavoriteForHost(hostID, "/d-missing")
	if !strings.Contains(app.statusNote, "/missing") {
		t.Fatalf("expected missing path note, got %q", app.statusNote)
	}
	if _, items = eng.HostFavoritesSnapshot(hostID); len(items) != 2 {
		t.Fatalf("invalid add changed favorites: %+v", items)
	}

	// Encoded S3 paths display the decoded basename, never the internal d- segment.
	app.addRemoteFavoriteValidated(hostID, "/d-hello%20world")
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("hello world") || tt.HasText("d-hello%20world") {
		t.Fatal("expected decoded S3 favorite label")
	}

	// Header drop helper accepts only same-host directories.
	tab := s3Tab
	if dirs := app.payloadFavoriteDirsForHost(tab, DragPayload{HostID: hostID, Paths: []string{"/d-docs"}, IsDir: true}); len(dirs) != 1 || dirs[0] != "/d-docs" {
		t.Fatalf("same-host directory payload = %v, want [/d-docs]", dirs)
	}
	if dirs := app.payloadFavoriteDirsForHost(tab, DragPayload{HostID: "ssh-other", Paths: []string{"/d-docs"}, IsDir: true}); len(dirs) != 0 {
		t.Fatalf("cross-host payload must be rejected, got %v", dirs)
	}
	if dirs := app.payloadFavoriteDirsForHost(tab, DragPayload{HostID: hostID, Paths: []string{"/d-docs"}, IsDir: false}); len(dirs) != 0 {
		t.Fatalf("non-directory payload must be rejected, got %v", dirs)
	}

	// Sidebar favorite context menu supports move and reset on S3 hosts.
	if err := tt.RightClick("hello world"); err != nil {
		t.Fatalf("right click remote favorite: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.move_up")); err != nil {
		t.Fatalf("choose move up: %v", err)
	}
	tt.Frame()
	_, items = eng.HostFavoritesSnapshot(hostID)
	gotOrder := make([]string, 0, len(items))
	for _, it := range items {
		gotOrder = append(gotOrder, it.Path)
	}
	if strings.Join(gotOrder, ",") != "/,/d-hello%20world,/d-logs" {
		t.Fatalf("unexpected order after move up: %v", gotOrder)
	}

	if err := tt.RightClick("hello world"); err != nil {
		t.Fatalf("right click remote favorite for reset: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.reset_favorites")); err != nil {
		t.Fatalf("choose reset favorites: %v", err)
	}
	tt.Frame()
	if initialized, items = eng.HostFavoritesSnapshot(hostID); initialized || len(items) != 0 {
		t.Fatalf("reset should clear host favorites state, got initialized=%v items=%+v", initialized, items)
	}
	favs, _ := app.favoritesForHost(hostID)
	if len(favs) != 1 || favs[0].Path != "/" || favs[0].Kind != FavKindHome {
		t.Fatalf("S3 reset should fall back to root entry, got %+v", favs)
	}

	// Removing the implicit default root persists an explicitly empty list.
	if !app.removeFavoriteForHost(hostID, "/") {
		t.Fatal("expected removing default S3 root favorite to succeed")
	}
	if initialized, items = eng.HostFavoritesSnapshot(hostID); !initialized || len(items) != 0 {
		t.Fatalf("removing default root should persist empty initialized list, got initialized=%v items=%+v", initialized, items)
	}
	tt.Frame()
	if favs, _ := app.favoritesForSidebarHost(hostID); len(favs) != 0 {
		t.Fatalf("expected no S3 favorites after removing root, got %+v", favs)
	}
	if !tt.HasText("No favorites") {
		t.Fatal("expected global empty favorites state when no local or remote favorites exist")
	}
	// The remote host context menu restores default favorites even when the
	// host currently has no favorite rows in the global list.
	remoteHosts := app.remoteSidebarHosts()
	if len(remoteHosts) != 1 {
		t.Fatalf("expected one remote host, got %+v", remoteHosts)
	}
	if err := tt.RightClick(app.hostDisplayName(remoteHosts[0])); err != nil {
		t.Fatalf("right click remote host row: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.reset_favorites")); err != nil {
		t.Fatalf("choose reset favorites from host row: %v", err)
	}
	tt.Frame()
	if favs, _ := app.favoritesForSidebarHost(hostID); len(favs) != 1 || favs[0].Path != "/" || favs[0].Kind != FavKindHome {
		t.Fatalf("expected reset S3 favorites to restore root entry, got %+v", favs)
	}
	if !tt.HasText("Home") {
		t.Fatal("expected restored S3 root favorite in global Favorites")
	}
}

func TestSSHProbedFavoritesPersistAndResetReprobes(t *testing.T) {
	localDir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = nil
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

	host := &stubSSHProbeProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "ssh-prod",
			name:    "prod",
			kind:    "ssh",
			homeDir: "/home/ops",
			online:  true,
			entries: []provider.Entry{
				{HostID: "ssh-prod", Path: "/home/ops/Work", Name: "Work", IsDir: true},
			},
		},
		hostOS: "darwin",
		epoch:  1,
		probeFavs: []provider.Favorite{
			{Kind: FavKindHome, Label: "Home", Path: "/home/ops"},
			{Kind: FavKindDocuments, Label: "Documents", Path: "/home/ops/Documents"},
			{Kind: FavKindApplications, Label: "Applications", Path: "/Applications"},
		},
	}
	eng.Registry.Register(host)

	app := NewApp(eng, localDir)
	defer app.Close()
	app.favoriteAsyncFn = func(fn func()) { fn() }
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.SelectDevice(host.id, host.homeDir)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if host.probeCalls != 1 {
		t.Fatalf("probe calls = %d, want 1", host.probeCalls)
	}
	if initialized, items := eng.HostFavoritesSnapshot(host.id); !initialized || len(items) != 3 {
		t.Fatalf("probed favorites not persisted: initialized=%v items=%+v", initialized, items)
	}
	for _, want := range []string{"主目录", "文稿", "应用程序"} {
		if !tt.HasText(want) {
			t.Fatalf("expected SSH probed sidebar to show %q", want)
		}
	}

	// Subsequent frames and reconnects read cached favorites and do not re-probe.
	tt.Frame()
	host.epoch++
	tt.Frame()
	if host.probeCalls != 1 {
		t.Fatalf("initialized favorites must not re-probe, calls=%d", host.probeCalls)
	}

	// Removing a probed default is remembered across reconnects.
	if err := tt.RightClick("应用程序"); err != nil {
		t.Fatalf("right click probed favorite: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.remove_favorite")); err != nil {
		t.Fatalf("remove probed favorite: %v", err)
	}
	tt.Frame()
	if initialized, items := eng.HostFavoritesSnapshot(host.id); !initialized || len(items) != 2 {
		t.Fatalf("expected removed probed favorite to persist, initialized=%v items=%+v", initialized, items)
	}
	host.epoch++
	tt.Frame()
	if host.probeCalls != 1 || tt.HasText("应用程序") {
		t.Fatal("removed probed favorite reappeared or triggered a new probe")
	}

	// Adding a custom directory uses provider validation and appends after probed entries.
	app.addFavoriteForHost(host.id, "/home/ops/Work")
	tt.Frame()
	if initialized, items := eng.HostFavoritesSnapshot(host.id); !initialized || len(items) != 3 || items[2].Path != "/home/ops/Work" || items[2].Label != "Work" {
		t.Fatalf("unexpected favorites after adding custom dir: initialized=%v items=%+v", initialized, items)
	}

	// Reset clears state and immediately re-probes on the same live connection.
	if err := tt.RightClick("文稿"); err != nil {
		t.Fatalf("right click favorite for reset: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.reset_favorites")); err != nil {
		t.Fatalf("reset probed favorites: %v", err)
	}
	tt.Frame()
	if host.probeCalls != 2 {
		t.Fatalf("reset should re-probe, calls=%d", host.probeCalls)
	}
	if initialized, items := eng.HostFavoritesSnapshot(host.id); !initialized || len(items) != 3 {
		t.Fatalf("favorites not restored after reset: initialized=%v items=%+v", initialized, items)
	}
	if !tt.HasText("应用程序") {
		t.Fatal("expected reset to restore probed Applications entry")
	}
}

func TestSSHProbeFailureRetriesOnNextConnectionAndUserEditWins(t *testing.T) {
	localDir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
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

	host := &stubSSHProbeProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "ssh-retry",
			name:    "retry",
			kind:    "ssh",
			homeDir: "/home/ops",
			online:  true,
			entries: []provider.Entry{{HostID: "ssh-retry", Path: "/home/ops/Work", Name: "Work", IsDir: true}},
		},
		hostOS:    "linux",
		epoch:     1,
		probeErr:  errors.New("timeout"),
		probeFavs: []provider.Favorite{{Kind: FavKindHome, Label: "Home", Path: "/home/ops"}, {Kind: FavKindDocuments, Label: "Documents", Path: "/home/ops/Documents"}},
	}
	eng.Registry.Register(host)

	app := NewApp(eng, localDir)
	defer app.Close()
	app.favoriteAsyncFn = func(fn func()) { fn() }
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.SelectDevice(host.id, host.homeDir)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if host.probeCalls != 1 {
		t.Fatalf("probe calls = %d, want 1", host.probeCalls)
	}
	if initialized, _ := eng.HostFavoritesSnapshot(host.id); initialized {
		t.Fatal("failed probe must keep host favorites uninitialized")
	}
	if !tt.HasText("Home") {
		t.Fatal("failed probe should fall back to Home entry")
	}
	// Multiple frames on the same connection do not retry endlessly.
	tt.Frame()
	tt.Frame()
	if host.probeCalls != 1 {
		t.Fatalf("probe retried on same connection: calls=%d", host.probeCalls)
	}

	// A new connection retries and persists discovered defaults.
	host.probeErr = nil
	host.epoch++
	tt.Frame()
	if host.probeCalls != 2 {
		t.Fatalf("expected retry on new connection, calls=%d", host.probeCalls)
	}
	if initialized, items := eng.HostFavoritesSnapshot(host.id); !initialized || len(items) != 2 {
		t.Fatalf("expected probe result after reconnect, initialized=%v items=%+v", initialized, items)
	}

	// User edits that land before a probe result wins and discards the probe.
	resetHost := &stubSSHProbeProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "ssh-race",
			name:    "race",
			kind:    "ssh",
			homeDir: "/home/ops",
			online:  true,
		},
		hostOS:    "linux",
		epoch:     1,
		probeFavs: []provider.Favorite{{Kind: FavKindHome, Label: "Home", Path: "/home/ops"}, {Kind: FavKindDocuments, Label: "Documents", Path: "/home/ops/Documents"}},
	}
	eng.Registry.Register(resetHost)
	var queued []func()
	app.favoriteAsyncFn = func(fn func()) { queued = append(queued, fn) }
	app.SelectDevice(resetHost.id, resetHost.homeDir)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if len(queued) != 1 {
		t.Fatalf("expected one queued probe, got %d", len(queued))
	}
	if !app.addRemoteFavoriteValidated(resetHost.id, "/home/ops/Custom") {
		t.Fatal("expected validated user favorite add to succeed")
	}
	queued[0]()
	if initialized, items := eng.HostFavoritesSnapshot(resetHost.id); !initialized || len(items) != 2 || items[1].Path != "/home/ops/Custom" {
		t.Fatalf("late probe overwrote user edit: initialized=%v items=%+v", initialized, items)
	}
	if resetHost.probeCalls != 1 {
		t.Fatalf("expected late probe to run once, calls=%d", resetHost.probeCalls)
	}
}

func TestSSHEntryContextMenuAddsFavoriteAndOfflineRejects(t *testing.T) {
	localDir := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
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
	host := &stubSSHProbeProvider{
		stubRemoteProvider: stubRemoteProvider{
			id:      "ssh-menu",
			name:    "menu",
			kind:    "ssh",
			homeDir: "/home/ops",
			online:  true,
			entries: []provider.Entry{
				{HostID: "ssh-menu", Path: "/home/ops/Work", Name: "Work", IsDir: true},
			},
		},
		hostOS: "linux",
		epoch:  1,
	}
	eng.Registry.Register(host)
	app := NewAppForHost(eng, host.id, host.homeDir)
	defer app.Close()
	app.favoriteAsyncFn = func(fn func()) { fn() }
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.RightClick("Work"); err != nil {
		t.Fatalf("right click SSH folder: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.add_favorite")); err != nil {
		t.Fatalf("choose More -> Add to Favorites: %v", err)
	}
	tt.Frame()
	initialized, items := eng.HostFavoritesSnapshot(host.id)
	if !initialized || len(items) != 2 || items[1].Path != "/home/ops/Work" || items[1].Label != "Work" {
		t.Fatalf("unexpected SSH favorite added from menu: initialized=%v items=%+v", initialized, items)
	}

	// Offline hosts reject new favorites without probing or mutating saved entries.
	host.online = false
	app.addFavoriteForHost(host.id, "/home/ops/Offline")
	if app.statusNote != app.t("note.favorite_host_offline") {
		t.Fatalf("status note = %q, want offline note", app.statusNote)
	}
	if _, after := eng.HostFavoritesSnapshot(host.id); len(after) != len(items) {
		t.Fatalf("offline add mutated favorites: %+v", after)
	}
	// Non-editable daemon hosts keep the read-only mirror behavior and hidden add menu.
	daemon := &stubRemoteProvider{id: "daemon-fav", name: "daemon", kind: "daemon", homeDir: "/srv/nas", online: true}
	eng.Registry.Register(daemon)
	app.SelectDevice(daemon.id, daemon.homeDir)
	tt.Frame()
	if app.canEditFavoritesForHost(daemon.id) {
		t.Fatal("daemon hosts must remain read-only mirror")
	}
	if app.isFavoritePathForHost(daemon.id, "/srv/nas") {
		t.Fatal("daemon hosts must not use local editable favorites")
	}
}
