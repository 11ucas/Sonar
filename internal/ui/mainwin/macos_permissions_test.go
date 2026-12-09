package mainwin

import (
	"context"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func newMacPermissionTestApp(t *testing.T) (*App, *engine.Engine, string) {
	t.Helper()
	root := t.TempDir()
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:        ":memory:",
		IdentityDir:   t.TempDir(),
		DeferIndexing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(eng, root)
	return app, eng, root
}

func TestMacOSPermissionCheckDoesNotPrompt(t *testing.T) {
	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) { return macOSPermissionDenied, nil },
	}
	app.evaluateMacOSPermissionForWindow(nil)
	if app.macPermissionStatus != macOSPermissionDenied || app.macPermissionOpen || eng.Config.MacOSFDAPrompted {
		t.Fatal("checking disk access must not open an onboarding prompt")
	}
}

func TestMacOSPermissionGuideRefreshesStatus(t *testing.T) {
	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	guided := make(chan struct{})
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) {
			return macOSPermissionDenied, nil
		},
		Guide: func(context.Context) (macOSPermissionStatus, error) {
			close(guided)
			return macOSPermissionGranted, nil
		},
	}

	app.OpenMacOSPermissionGuide()
	select {
	case <-guided:
	case <-time.After(time.Second):
		t.Fatal("permission guide was not invoked")
	}
	deadline := time.Now().Add(time.Second)
	for app.macPermissionStatus != macOSPermissionGranted && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if app.macPermissionStatus != macOSPermissionGranted {
		t.Fatal("permission status was not refreshed after the guide")
	}
}

func TestMacOSPermissionUIAndLaterDismissal(t *testing.T) {
	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) {
			return macOSPermissionDenied, nil
		},
	}
	app.macPermissionChecked = true
	app.macPermissionOpen = true

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{"Full Disk Access", "Open System Settings", "Later"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("FDA onboarding does not contain %q", want)
		}
	}
	if err := tt.Click("Later"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if app.macPermissionOpen {
		t.Fatal("Later did not dismiss the FDA onboarding")
	}

	app.OpenSettingsModal(SettingsTabGeneral)
	tt.Frame()
	if _, ok := tt.Find("Full Disk Access"); !ok {
		t.Fatal("General settings does not show the Full Disk Access card")
	}
	if _, ok := tt.Find("Required"); !ok {
		t.Fatal("General settings does not show the missing permission state")
	}
}

func TestMacOSPermissionSettingsCanReopenGuide(t *testing.T) {
	app, eng, _ := newMacPermissionTestApp(t)
	defer app.Close()
	defer eng.Close()
	guided := make(chan struct{}, 1)
	releaseGuide := make(chan struct{})
	app.macPermission = &macOSPermissionProvider{
		Check: func() (macOSPermissionStatus, error) {
			return macOSPermissionDenied, nil
		},
		Guide: func(context.Context) (macOSPermissionStatus, error) {
			guided <- struct{}{}
			<-releaseGuide
			return macOSPermissionDenied, nil
		},
	}
	app.evaluateMacOSPermissionForWindow(nil)
	app.OpenSettingsModal(SettingsTabGeneral)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Scroll(700, 500, 0, 400)
	tt.Frame()
	if err := tt.Click("Open System Settings"); err != nil {
		t.Fatalf("General settings FDA button is not clickable: %v", err)
	}
	select {
	case <-guided:
	case <-time.After(time.Second):
		t.Fatal("General settings did not reopen the FDA guide")
	}
	close(releaseGuide)
}
