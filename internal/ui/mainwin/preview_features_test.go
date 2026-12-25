package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestPreviewLiveThemeLangInspectorAndUnsupportedFallback(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Add an unsupported binary file to verify default native file metadata fallback.
	binPath := filepath.Join(tmp, "installer.dmg")
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05}, 0o644); err != nil {
		t.Fatal(err)
	}
	app.reloadVisibleTabs()

	// 1. Open b.md -> should route to sonar.markdown as an editable content plugin.
	mdEnt, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "b.md"))
	if !ok {
		t.Fatal("failed to stat b.md")
	}
	app.openFileInNewPreviewTab(mdEnt)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindWebView || pt.Plan.PluginID != "sonar.markdown" || !pt.Plan.Editable {
		t.Fatalf("unexpected markdown preview tab plan: %+v", pt)
	}
	if preview.IsReadonlyDataPlugin(pt.Plan.PluginID) {
		t.Fatalf("expected sonar.markdown to use the top content toolbar, got %+v", pt.Plan)
	}
	origToken := pt.Plan.Token

	// 2. Theme switch must update URL theme param in-place without invalidating file token.
	app.SetThemeMode(config.ThemeLight)
	if pt.Plan.Token != origToken {
		t.Fatalf("expected live theme switch to preserve file token %q, got %q", origToken, pt.Plan.Token)
	}
	if !strings.Contains(pt.Plan.URL, "theme=light") {
		t.Fatalf("expected theme=light in URL, got %q", pt.Plan.URL)
	}

	// 3. Language switch must sync Preview Manager and URL lang param in-place.
	app.SetLanguage(i18n.LangZH)
	if app.eng.Preview.Lang() != i18n.LangZH {
		t.Fatalf("expected preview manager lang %q, got %q", i18n.LangZH, app.eng.Preview.Lang())
	}
	if !strings.Contains(pt.Plan.URL, "lang=zh-CN") {
		t.Fatalf("expected lang=zh-CN in URL, got %q", pt.Plan.URL)
	}

	// 4. Toggling ShowInspector yields WebView and renders native Inspector metadata.
	if !pt.needsWebView() {
		t.Fatalf("expected b.md to need WebView before Inspector toggle")
	}
	pt.ShowInspector = true
	if pt.needsWebView() {
		t.Fatalf("expected needsWebView() == false when ShowInspector is enabled")
	}

	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if _, found := tt.Find(app.t("inspector.general")); !found {
		t.Fatalf("expected native Inspector General section when ShowInspector=true")
	}
	if _, found := tt.Find(app.t("inspector.permissions")); !found {
		t.Fatalf("expected native Inspector Permissions section when ShowInspector=true")
	}

	// 5. Unsupported binary file must fall back to KindNative and render default file metadata Inspector.
	binEnt, ok := app.statEntryForPreview(provider.LocalHostID, binPath)
	if !ok {
		t.Fatal("failed to stat installer.dmg")
	}
	app.openFileInNewPreviewTab(binEnt)
	binTab := app.activePreviewTab()
	if binTab == nil || binTab.Plan.Kind != preview.KindNative || binTab.needsWebView() {
		t.Fatalf("expected installer.dmg to use KindNative default metadata view, got %+v", binTab)
	}
	tt.Frame()
	if _, found := tt.Find("installer.dmg"); !found {
		t.Fatalf("expected installer.dmg name in default metadata fallback")
	}
	if _, found := tt.Find(app.t("inspector.general")); !found {
		t.Fatalf("expected General metadata section in default fallback for unsupported file")
	}
}
