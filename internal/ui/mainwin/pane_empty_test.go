package mainwin

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestPaneEmptySpecsByContext(t *testing.T) {
	for _, lang := range []string{i18n.LangEN, i18n.LangZH} {
		t.Run(lang, func(t *testing.T) {
			root := t.TempDir()
			app, _ := newGalleryTestApp(t, root, func(cfg *config.Config) {
				cfg.Language = lang
			})
			cases := []struct {
				name         string
				tab          *Tab
				wantIcon     *ui.SVG
				wantTitleKey string
				wantHintKey  string
			}{
				{
					name:         "empty folder",
					tab:          &Tab{},
					wantIcon:     theme.IconFolder,
					wantTitleKey: "pane.empty",
					wantHintKey:  "pane.empty_hint",
				},
				{
					name:         "filtered folder",
					tab:          &Tab{SearchOpen: true, FilterText: "zzz"},
					wantIcon:     theme.IconSearch,
					wantTitleKey: "pane.no_directory_matches",
					wantHintKey:  "pane.filter_empty_hint",
				},
				{
					name:         "recent empty",
					tab:          &Tab{CategoryID: recentCategoryID},
					wantIcon:     theme.IconClock,
					wantTitleKey: "recent.empty",
					wantHintKey:  "recent.empty_hint",
				},
				{
					name:         "recent filtered",
					tab:          &Tab{CategoryID: recentCategoryID, SearchOpen: true, FilterText: "zzz"},
					wantIcon:     theme.IconSearch,
					wantTitleKey: "recent.no_matches",
					wantHintKey:  "pane.filter_empty_hint",
				},
				{
					name:         "space empty",
					tab:          &Tab{CategoryID: spaceCategoryID},
					wantIcon:     theme.IconSpace,
					wantTitleKey: "space.empty",
					wantHintKey:  "space.empty_hint",
				},
				{
					name:         "space filtered",
					tab:          &Tab{CategoryID: spaceCategoryID, SearchOpen: true, FilterText: "zzz"},
					wantIcon:     theme.IconSearch,
					wantTitleKey: "space.no_matches",
					wantHintKey:  "pane.filter_empty_hint",
				},
				{
					name:         "native tag empty",
					tab:          &Tab{CategoryID: nativeTagCategoryID("work")},
					wantIcon:     theme.IconTag,
					wantTitleKey: "native_tags.empty",
					wantHintKey:  "native_tags.empty_hint",
				},
				{
					name:         "native tag filtered",
					tab:          &Tab{CategoryID: nativeTagCategoryID("work"), SearchOpen: true, FilterText: "zzz"},
					wantIcon:     theme.IconSearch,
					wantTitleKey: "native_tags.no_matches",
					wantHintKey:  "pane.filter_empty_hint",
				},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					got := app.paneEmptySpecFor(tc.tab)
					if got.icon != tc.wantIcon {
						t.Fatalf("icon mismatch for %s", tc.name)
					}
					if want := app.t(tc.wantTitleKey); got.title != want || want == "" {
						t.Fatalf("title = %q, want %q", got.title, want)
					}
					if want := app.t(tc.wantHintKey); got.hint != want || want == "" {
						t.Fatalf("hint = %q, want %q", got.hint, want)
					}
				})
			}
		})
	}
}

func TestPaneEmptyStateRendersAndKeepsContextMenu(t *testing.T) {
	root := t.TempDir()
	app, _ := newGalleryTestApp(t, root, nil)
	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()

	title := app.t("pane.empty")
	hint := app.t("pane.empty_hint")
	titleRect, ok := tt.Find(title)
	if !ok {
		t.Fatalf("expected empty-state title %q, got %v", title, tt.Texts())
	}
	hintRect, ok := tt.Find(hint)
	if !ok {
		t.Fatalf("expected empty-state hint %q, got %v", hint, tt.Texts())
	}
	if hintRect.Y <= titleRect.Y {
		t.Fatalf("expected hint below title: title=%+v hint=%+v", titleRect, hintRect)
	}

	// Blank context menu remains available over the fallback state.
	tt.RightClickAt(600, 520)
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.new_folder")); err != nil {
		t.Fatalf("empty pane context menu missing New Folder: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !app.dialogOpen || app.dialogKind != DialogNewFolder {
		t.Fatal("New Folder dialog did not open from empty pane context menu")
	}
	app.dialogOpen = false
}

func TestPaneEmptyStateFilteredAndGalleryCopy(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "alpha.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, _ := newGalleryTestApp(t, root, nil)
	tt := ui.NewTester(app.View, 1200, 760)
	tt.Frame()

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("zzz")
	tt.Frame()
	if !tt.HasText(app.t("pane.no_directory_matches")) || !tt.HasText(app.t("pane.filter_empty_hint")) {
		t.Fatalf("expected filtered empty copy, got %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)

	emptyRoot := t.TempDir()
	galleryApp, _ := newGalleryTestApp(t, emptyRoot, nil)
	galleryApp.SetViewMode(ViewGallery)
	galleryTT := ui.NewTester(galleryApp.View, 1000, 740)
	galleryTT.Frame()
	if !galleryTT.HasText(galleryApp.t("pane.empty")) || !galleryTT.HasText(galleryApp.t("pane.empty_hint")) {
		t.Fatalf("expected gallery empty copy, got %v", galleryTT.Texts())
	}
}

func TestRenderPaneEmptyStateSnapshots(t *testing.T) {
	outDir := os.Getenv("SF_PANE_EMPTY_SHOT_DIR")
	if outDir == "" {
		t.Skip("set SF_PANE_EMPTY_SHOT_DIR to render pane empty-state snapshots")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	app, _ := newGalleryTestApp(t, root, func(cfg *config.Config) {
		cfg.Language = i18n.LangZH
	})
	app.SetChromePlatform("darwin")
	app.setTabPreviewOpen(app.curTab(), false)
	save := func(tt *ui.Tester, name string) {
		tt.Frame()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(app.View, 1400, 760)
	app.SetThemeMode(config.ThemeLight)
	save(tt, "pane-empty-light.png")
	app.SetThemeMode(config.ThemeDark)
	save(tt, "pane-empty-dark.png")

	filterRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(filterRoot, "alpha.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	filterApp, _ := newGalleryTestApp(t, filterRoot, func(cfg *config.Config) {
		cfg.Language = i18n.LangZH
	})
	filterApp.SetChromePlatform("darwin")
	filterApp.setTabPreviewOpen(filterApp.curTab(), false)
	filterApp.SetThemeMode(config.ThemeLight)
	filterTT := ui.NewTester(filterApp.View, 1400, 760)
	filterTT.Frame()
	filterTT.Key(ui.Cmd, ui.KeyF)
	filterTT.Type("zzz")
	save(filterTT, "pane-empty-filtered-light.png")

	enRoot := t.TempDir()
	enApp, _ := newGalleryTestApp(t, enRoot, nil)
	enApp.SetChromePlatform("darwin")
	enApp.setTabPreviewOpen(enApp.curTab(), false)
	enApp.SetThemeMode(config.ThemeLight)
	enTT := ui.NewTester(enApp.View, 1400, 760)
	save(enTT, "pane-empty-en-light.png")

	galleryApp, _ := newGalleryTestApp(t, t.TempDir(), nil)
	galleryApp.SetChromePlatform("darwin")
	galleryApp.SetThemeMode(config.ThemeDark)
	galleryApp.SetViewMode(ViewGallery)
	galleryTT := ui.NewTester(galleryApp.View, 1200, 760)
	save(galleryTT, "pane-empty-gallery-dark.png")
}
