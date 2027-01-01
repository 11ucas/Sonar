//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

type e2eRelayProvider struct {
	*e2eRemoteFavoritesProvider
	path provider.ConnectionPath
}

func (p *e2eRelayProvider) DisplayName() string                     { return "relay-e2e" }
func (p *e2eRelayProvider) Kind() string                            { return "daemon" }
func (p *e2eRelayProvider) ConnectionPath() provider.ConnectionPath { return p.path }

func TestE2ESidebarLocationsPolish(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	localDir := t.TempDir()
	localFavorite := filepath.Join(localDir, "local-only")
	if err := os.Mkdir(localFavorite, 0o755); err != nil {
		t.Fatal(err)
	}
	hostID := provider.HostID("ssh-e2e")
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{localDir}
	cfg.FavoritesInitialized = true
	cfg.Favorites = []config.FavoriteConfig{{
		Path:  localFavorite,
		Label: "LOCAL-ONLY",
		Kind:  mainwin.FavKindCustom,
	}}
	cfg.HostFavorites = []config.HostFavoritesConfig{{
		HostID:      string(hostID),
		Initialized: true,
		Items: []config.FavoriteConfig{
			{Path: "/home/ops", Kind: mainwin.FavKindHome},
			{Path: "/home/ops/Work", Kind: mainwin.FavKindCustom, Label: "Work"},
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

	sshHost := &e2eRemoteFavoritesProvider{
		id:      hostID,
		homeDir: "/home/ops",
		entries: []provider.Entry{
			{HostID: hostID, Path: "/home/ops/Extra", Name: "Extra", IsDir: true},
		},
	}
	eng.Registry.Register(sshHost)
	relayHost := &e2eRelayProvider{
		e2eRemoteFavoritesProvider: &e2eRemoteFavoritesProvider{
			id:      "relay-e2e",
			homeDir: "/srv/relay",
		},
		path: provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathNotSameLAN},
	}
	eng.Registry.Register(relayHost)

	app := mainwin.NewApp(eng, localDir)
	app.EnableConfigPersistence()
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Remote favorites live in the global Favorites section above, with a
	// remote host tooltip marker rather than nested under device rows.
	for _, want := range []string{"LOCAL-ONLY", "Work", "Remote host · e2e-ssh"} {
		if !tt.HasText(want) {
			t.Fatalf("global Favorites missing %q; texts=%v", want, tt.Texts())
		}
	}
	for _, hidden := range []string{"Sonar Connect", "Via relay"} {
		if tt.HasText(hidden) {
			t.Fatalf("connection badge %q should not render inline before hover", hidden)
		}
	}

	// Hovering a remote device shows connection details in a popover on the right.
	rect, ok := tt.Find("relay-e2e")
	if !ok {
		t.Fatalf("could not find relay device row; texts=%v", tt.Texts())
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
	for _, want := range []string{
		"Sonar Connect",
		"Via relay",
		"Type",
		"Status",
		"Connection",
		"/srv/relay",
	} {
		if !tt.HasText(want) {
			t.Fatalf("connection popover missing %q; texts=%v", want, tt.Texts())
		}
	}
	tt.Move(900, 600)
	tt.Frame()

	// Pin a Locations entry from its context menu; ordering persists in config.
	if err := tt.RightClick("relay-e2e"); err != nil {
		t.Fatalf("right-click relay location: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Pin to Top"); err != nil {
		t.Fatalf("choose pin: %v", err)
	}
	tt.Frame()
	order, pinned := eng.SidebarLocationsSnapshot()
	if len(pinned) != 1 || pinned[0] != "remote:relay-e2e" || len(order) == 0 || order[0] != "remote:relay-e2e" {
		t.Fatalf("unexpected persisted Locations prefs: order=%v pinned=%v", order, pinned)
	}

	// Add a remote folder from the folder context menu: it appears in Favorites
	// above immediately while the sidebar stays global.
	if err := tt.Click("e2e-ssh"); err != nil {
		t.Fatalf("open remote host: %v", err)
	}
	tt.Frame()
	if err := tt.RightClick("Extra"); err != nil {
		t.Fatalf("right-click Extra folder: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("More", "Add to Favorites"); err != nil {
		t.Fatalf("choose More -> Add to Favorites: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		if tt.HasText("Extra") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("remote favorite Extra did not appear in global Favorites; texts=%v", tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !tt.HasText("LOCAL-ONLY") {
		t.Fatal("local favorite disappeared while viewing remote host")
	}
	_, items := eng.HostFavoritesSnapshot(hostID)
	foundExtra := false
	for _, item := range items {
		if item.Path == "/home/ops/Extra" && item.Label == "Extra" {
			foundExtra = true
		}
	}
	if !foundExtra {
		t.Fatalf("expected Extra in persisted host favorites, got %+v", items)
	}
}
