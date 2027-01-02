//go:build e2e

package e2e_test

import (
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func TestE2EUnifiedAddLocationOrDeviceModal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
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

	app := mainwin.NewApp(eng, root)
	app.SetChromePlatform("darwin")
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	app.OpenNewTab()
	tt.Frame()

	for _, want := range []string{"Locations & Devices"} {
		if !tt.HasText(want) {
			t.Fatalf("sidebar missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("Add Location or Device…") {
		t.Fatalf("bottom add row should be removed; texts=%v", tt.Texts())
	}

	// Header + opens the unified modal with Sonar Connect first and Network
	// Location grouping SSH/SMB/WebDAV/Connect Server.
	info, ok := tt.AccessByRole(ui.RoleButton, "Add Device")
	if !ok {
		t.Fatalf("could not find Locations & Devices add button; texts=%v", tt.Texts())
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	for _, want := range []string{
		"Add Location or Device", "Sonar Connect", "Object Storage", "Network Location",
		"SSH / SFTP", "SMB", "WebDAV", "Connect Server", "Connect to Server",
		"Server Address", "Remember password in Keychain",
	} {
		if !tt.HasText(want) {
			t.Fatalf("unified modal missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Selecting a top-level type card swaps the form without leaving the modal.
	if err := tt.Click("Sonar Connect"); err != nil {
		t.Fatalf("switch to Sonar Connect card: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Sonar Connect URL") || !tt.HasText("Network Location") {
		t.Fatalf("expected Sonar Connect form with Network Location still selectable; texts=%v", tt.Texts())
	}
	if err := tt.Click("Network Location"); err != nil {
		t.Fatalf("switch to Network Location card: %v", err)
	}
	tt.Frame()
	if err := tt.Click("SMB"); err != nil {
		t.Fatalf("switch to SMB connection type: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Share") {
		t.Fatalf("expected SMB form fields; texts=%v", tt.Texts())
	}
	if err := tt.Click("Connect Server"); err != nil {
		t.Fatalf("switch to Connect Server connection type: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Connect to Server") || !tt.HasText("Server Address") {
		t.Fatalf("expected Connect to Server form; texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
}
