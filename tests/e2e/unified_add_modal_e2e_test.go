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

	for _, want := range []string{"Locations & Devices"} {
		if !tt.HasText(want) {
			t.Fatalf("sidebar missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText("Add Location or Device…") {
		t.Fatalf("bottom add row should be removed; texts=%v", tt.Texts())
	}

	// Header + opens the unified modal with all location/device types in one list.
	info, ok := tt.AccessByRole(ui.RoleButton, "Add Location or Device")
	if !ok {
		t.Fatalf("could not find Locations & Devices add button; texts=%v", tt.Texts())
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	for _, want := range []string{
		"Add Location or Device", "Connect Server", "Sonar Connect", "Object Storage",
		"SSH / SFTP", "SMB", "WebDAV", "Connect to Server", "Server Address",
		"Remember password in Keychain",
	} {
		if !tt.HasText(want) {
			t.Fatalf("unified modal missing %q; texts=%v", want, tt.Texts())
		}
	}

	// Selecting a device type card swaps the form without leaving the modal.
	if err := tt.Click("Sonar Connect"); err != nil {
		t.Fatalf("switch to Sonar Connect card: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Sonar Connect URL") || !tt.HasText("Connect Server") {
		t.Fatalf("expected Sonar Connect form with Connect Server still selectable; texts=%v", tt.Texts())
	}
	if err := tt.Click("SSH / SFTP"); err != nil {
		t.Fatalf("switch to SSH card: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Connect Server"); err != nil {
		t.Fatalf("switch back to Connect Server card: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Connect to Server") || !tt.HasText("Server Address") {
		t.Fatalf("expected Connect to Server form; texts=%v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

}
