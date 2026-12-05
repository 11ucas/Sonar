package mainwin

import (
	"testing"

	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

func TestLocalSignedAboutDisablesUpdates(t *testing.T) {
	oldSigningMode := version.SigningMode
	version.SigningMode = version.SigningModeLocal
	defer func() {
		version.SigningMode = oldSigningMode
	}()

	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	app.OpenSettingsModal(SettingsTabAbout)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if _, ok := tt.Find("Updates disabled for local signing"); !ok {
		t.Fatal("About page does not explain that local signing disables updates")
	}
}
