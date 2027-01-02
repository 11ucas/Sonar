package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newBrowserTestApp(t *testing.T) (*App, *engine.Engine, string) {
	t.Helper()
	tmp := t.TempDir()
	for name, body := range map[string]string{
		"alpha.go":  "package main\n",
		"README.md": "# hello\n",
	} {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(tmp, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{tmp}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	eng.Indexer.ScanAll(context.Background())
	_ = eng.Search.Reload(context.Background())
	app := NewApp(eng, tmp)
	return app, eng, tmp
}

func TestOnboardingTabRenderingAndNavigation(t *testing.T) {
	app, _, tmp := newBrowserTestApp(t)
	tt := ui.NewTester(app.View, 1440, 960)
	tt.Frame()

	if !tt.HasText("alpha.go") {
		t.Fatal("expected initial directory tab to render alpha.go")
	}
	if tt.HasText("Locations & Devices") {
		t.Fatal("old sidebar content should no longer render on browsing tabs")
	}

	app.openNewTab()
	tt.Frame()
	tab := app.curTab()
	if tab == nil || !tab.Onboarding {
		t.Fatal("new tab should open Onboarding")
	}
	if app.totalTabCount() != 2 {
		t.Fatalf("expected 2 tabs, got %d", app.totalTabCount())
	}
	for _, want := range []string{"Tabs", "New Tab", "Favorites", "Recently Added", "Locations & Devices", "Select a file to preview"} {
		if !tt.HasText(want) {
			t.Fatalf("expected onboarding UI to contain %q", want)
		}
	}
	if tt.HasText("Date Added") {
		t.Fatal("onboarding tab should not render the file list")
	}

	// Navigate from Onboarding to a real folder: same tab leaves onboarding and
	// Back returns to Onboarding.
	app.navigateSidebarLocation(tab, provider.LocalHostID, tmp)
	tt.Frame()
	if tab.Onboarding || tab.CategoryID == onboardingCategoryID || !strings.HasPrefix(tab.Dir, tmp) {
		t.Fatalf("expected tab to leave onboarding, got onboarding=%v dir=%q", tab.Onboarding, tab.Dir)
	}
	if !tt.HasText("alpha.go") {
		t.Fatal("expected directory listing after navigating from onboarding")
	}
	app.goBack(tab)
	tt.Frame()
	if !tab.Onboarding {
		t.Fatal("expected Back to return to Onboarding")
	}
	app.goForward(tab)
	tt.Frame()
	if tab.Onboarding {
		t.Fatal("expected Forward to return to directory")
	}
}

func TestOnboardingSearch(t *testing.T) {
	app, _, _ := newBrowserTestApp(t)
	tt := ui.NewTester(app.View, 1440, 960)
	tt.Frame()

	app.openNewTab()
	tt.Frame()
	tab := app.curTab()
	tab.OnboardingQuery = "alpha"
	tab.OnboardingPendingQ = "alpha"
	app.runOnboardingSearch(tab, "alpha")
	tt.Frame()
	if len(tab.OnboardingHits) == 0 {
		t.Fatal("expected onboarding search hits for alpha")
	}
	if !tt.HasText("Folders") && !tt.HasText("Files") {
		t.Fatal("expected search result section headings")
	}
	app.submitOnboardingQuery(tab)
	if tab.Onboarding {
		t.Fatal("expected submitted search hit to navigate away from onboarding")
	}
}

func TestCloseLastTabResetsToOnboardingAndReopen(t *testing.T) {
	app, _, tmp := newBrowserTestApp(t)
	tt := ui.NewTester(app.View, 1440, 960)
	tt.Frame()

	pane := app.activeDirPane()
	first := app.curTab()
	app.closeDirTab(pane.ID, first.ID)
	tt.Frame()
	if app.totalTabCount() != 1 || !app.curTab().Onboarding {
		t.Fatalf("expected last tab close to reset to Onboarding, tabs=%d onboarding=%v", app.totalTabCount(), app.curTab().Onboarding)
	}
	app.reopenLastClosedTab()
	if app.curTab().Onboarding || !strings.HasPrefix(app.curTab().Dir, tmp) {
		t.Fatalf("expected reopened tab to be the closed directory, onboarding=%v dir=%q", app.curTab().Onboarding, app.curTab().Dir)
	}
}
func TestBrowserSessionSaveAndRestore(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	app, eng, tmp := newBrowserTestApp(t)
	app.persistCfg = true
	sub := filepath.Join(tmp, "subdir")
	app.navigateTo(app.curTab(), provider.LocalHostID, sub, "")
	app.openNewTab()
	tt := ui.NewTester(app.View, 1440, 960)
	tt.Frame()
	if !app.curTab().Onboarding {
		t.Fatal("expected active tab to be Onboarding")
	}
	app.saveBrowserSession()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(browserSessionPath()); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("browser session file was not written")
		}
		time.Sleep(10 * time.Millisecond)
	}
	other := NewApp(eng, tmp)
	other.persistCfg = true
	if !other.RestoreBrowserSession() {
		t.Fatal("expected RestoreBrowserSession to load saved tabs")
	}
	if other.totalTabCount() != 2 {
		t.Fatalf("expected 2 restored tabs, got %d", other.totalTabCount())
	}
	if !other.curTab().Onboarding {
		t.Fatalf("expected active restored tab to be Onboarding, got dir=%q", other.curTab().Dir)
	}
	if tabs := other.allTabs(); len(tabs) != 2 || tabs[0].Onboarding || tabs[0].Dir != sub {
		t.Fatalf("expected first restored tab at %q, got %+v", sub, tabs)
	}
	other.closeDirTab(other.activeDirPaneID, other.curTab().ID)
	if other.curTab().Onboarding || other.totalTabCount() != 1 {
		t.Fatal("expected closing onboarding tab to reveal restored directory tab")
	}
	other.closeDirTab(other.activeDirPaneID, other.curTab().ID)
	if !other.curTab().Onboarding || other.totalTabCount() != 1 {
		t.Fatal("closing last tab should fall back to Onboarding")
	}
}
