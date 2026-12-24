package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func entryMenuTopLabels(menu []string) []string {
	out := make([]string, 0, len(menu))
	for _, label := range menu {
		if label != "-" {
			out = append(out, label)
		}
	}
	return out
}

func requireMenuLabels(t *testing.T, menu []string, want []string, unwanted []string) {
	t.Helper()
	for _, label := range want {
		if !menuHasLabel(menu, label) {
			t.Fatalf("expected menu item %q, got %v", label, menu)
		}
	}
	for _, label := range unwanted {
		if menuHasLabel(menu, label) {
			t.Fatalf("menu must not expose %q, got %v", label, menu)
		}
	}
}

func TestEntryContextMenuSimplifiedLayout(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "note.txt")
	folderPath := filepath.Join(root, "docs")
	zipPath := filepath.Join(root, "bundle.zip")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	createTestZip(t, zipPath, map[string]string{"inside.txt": "inside"})

	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, root)
	defer app.Close()
	defer eng.Close()
	app.persistCfg = false

	if got := app.t("menu.open_to"); got != "Open In" {
		t.Fatalf("menu.open_to = %q, want Open In", got)
	}
	if got := app.t("menu.more"); got != "More" {
		t.Fatalf("menu.more = %q, want More", got)
	}
	if got := app.t("menu.extract"); got != "Extract" {
		t.Fatalf("menu.extract = %q, want Extract", got)
	}
	zh := i18n.New(i18n.LangZH)
	if zh.T("menu.open_to") != "打开到" || zh.T("menu.more") != "更多" || zh.T("menu.extract") != "解压" {
		t.Fatalf("unexpected ZH menu submenu labels: %q %q %q", zh.T("menu.open_to"), zh.T("menu.more"), zh.T("menu.extract"))
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// 1. Single file: high-frequency actions stay flat; destinations and extras
	// are grouped into Open In / More and directory-level actions are removed.
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatalf("right click note.txt: %v", err)
	}
	tt.Frame()
	fileMenu := tt.Menu()
	fileTop := entryMenuTopLabels(fileMenu)
	if len(fileTop) > 10 {
		t.Fatalf("single file context menu has %d top-level items, want <= 10: %v", len(fileTop), fileTop)
	}
	requireMenuLabels(t, fileTop, []string{
		app.t("menu.open"),
		app.t("menu.open_with"),
		app.t("menu.open_to"),
		app.t("menu.copy"),
		app.t("menu.cut"),
		app.t("menu.rename"),
		app.t("menu.compress_to"),
		app.t("menu.more"),
		app.t("menu.trash"),
	}, []string{
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
		app.t("menu.open_preview_tab"),
		app.t("menu.split_preview_right"),
		app.t("menu.copy_path"),
		app.t("menu.add_to_space"),
		app.t("menu.finder_tags"),
		app.t("menu.open_new_tab"),
		app.t("menu.open_new_window"),
		app.t("menu.open_terminal"),
	})
	if fileTop[0] != app.t("menu.open") || fileTop[1] != app.t("menu.open_with") || fileTop[2] != app.t("menu.open_to") {
		t.Fatalf("unexpected open group order: %v", fileTop)
	}
	tt.CloseMenu()
	tt.Frame()

	// Open In still exposes preview actions.
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.open_to"), app.t("menu.open_preview_tab")); err != nil {
		t.Fatalf("choose Open In -> Open in New Preview Tab: %v", err)
	}
	tt.Frame()
	if pt := app.activePreviewTab(); pt == nil || pt.Path != filePath {
		t.Fatalf("expected preview tab for %s, got %+v", filePath, pt)
	}

	// More still exposes Copy Full Path.
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.more"), app.t("menu.copy_path")); err != nil {
		t.Fatalf("choose More -> Copy Full Path: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != filePath {
		t.Fatalf("expected copied path %q, got %q", filePath, got)
	}

	// 2. Single folder: destinations are in Open In, extras in More.
	if err := tt.RightClick("docs"); err != nil {
		t.Fatalf("right click docs: %v", err)
	}
	tt.Frame()
	folderMenu := tt.Menu()
	folderTop := entryMenuTopLabels(folderMenu)
	if len(folderTop) > 10 {
		t.Fatalf("single folder context menu has %d top-level items, want <= 10: %v", len(folderTop), folderTop)
	}
	requireMenuLabels(t, folderTop, []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.copy"),
		app.t("menu.cut"),
		app.t("menu.rename"),
		app.t("menu.compress_to"),
		app.t("menu.more"),
		app.t("menu.trash"),
	}, []string{
		app.t("menu.open_with"),
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
		app.t("menu.open_preview_tab"),
		app.t("menu.split_preview_right"),
		app.t("menu.open_new_tab"),
		app.t("menu.open_new_window"),
		app.t("menu.split_view_vertical"),
		app.t("menu.split_view_horizontal"),
		app.t("menu.open_terminal"),
		app.t("menu.add_favorite"),
		app.t("menu.add_to_space"),
		app.t("menu.finder_tags"),
	})
	tt.CloseMenu()
	tt.Frame()

	// 3. Multi-select stays compact and hides single-item / directory-level actions.
	tab := app.curTab()
	tab.SelectedIdx = 0
	tab.SelectedSet = map[string]bool{filePath: true, folderPath: true}
	tt.Frame()
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatalf("right click multi-select: %v", err)
	}
	tt.Frame()
	multiMenu := tt.Menu()
	multiTop := entryMenuTopLabels(multiMenu)
	if len(multiTop) > 8 {
		t.Fatalf("multi-select context menu has %d top-level items, want <= 8: %v", len(multiTop), multiTop)
	}
	requireMenuLabels(t, multiTop, []string{
		app.tf("menu.copy_n", 2),
		app.tf("menu.cut_n", 2),
		app.t("menu.compress_to"),
		app.t("menu.more"),
		app.tf("menu.trash_n", 2),
	}, []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.open_with"),
		app.t("menu.rename"),
		app.t("menu.copy_path"),
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
	})
	tt.CloseMenu()
	tab.SelectedSet = nil
	tab.SelectedIdx = -1
	tt.Frame()

	// 4. Archive exposes an Extract submenu instead of two flat extraction items.
	if err := tt.RightClick("bundle.zip"); err != nil {
		t.Fatalf("right click bundle.zip: %v", err)
	}
	tt.Frame()
	archiveMenu := tt.Menu()
	archiveTop := entryMenuTopLabels(archiveMenu)
	if len(archiveTop) > 11 {
		t.Fatalf("archive context menu has %d top-level items, want <= 11: %v", len(archiveTop), archiveTop)
	}
	requireMenuLabels(t, archiveTop, []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.extract"),
		app.t("menu.add_to_workspace"),
		app.t("menu.more"),
	}, []string{
		app.t("preview.fab_extract_here"),
		app.t("preview.fab_extract_pick"),
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
	})
	tt.CloseMenu()
	tt.Frame()

	// 5. Directory background menu keeps the directory-level actions.
	tt.RightClickAt(700, 560)
	tt.Frame()
	bgMenu := tt.Menu()
	requireMenuLabels(t, bgMenu, []string{
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
		app.t("menu.paste"),
	}, []string{
		app.t("menu.rename"),
		app.t("menu.copy"),
	})
	tt.CloseMenu()
	tt.Frame()

	// 6. Extract submenu performs the extraction actions.
	if err := tt.RightClick("bundle.zip"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.extract"), app.t("preview.fab_extract_here")); err != nil {
		t.Fatalf("choose Extract -> Extract to folder: %v", err)
	}
	tt.Frame()
	extracted := filepath.Join(root, "bundle", "inside.txt")
	if data, err := os.ReadFile(extracted); err != nil || string(data) != "inside" {
		t.Fatalf("expected extracted file at %q, err=%v data=%q", extracted, err, string(data))
	}
}

func TestColumnContextMenuItemUsesSharedSimplifiedLayout(t *testing.T) {
	root := t.TempDir()
	subDir := filepath.Join(root, "folder1", "sub_dir")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(subDir, "deep.txt")
	if err := os.WriteFile(filePath, []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, eng := newDefaultAppsTestApp(t, i18n.LangEN, root)
	defer app.Close()
	defer eng.Close()
	app.persistCfg = false

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if err := tt.Click("folder1"); err != nil {
		t.Fatalf("click folder1: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if !app.curTab().MultiCol.Active {
		t.Fatal("expected multi-column browsing to be active")
	}
	if err := tt.RightClick("sub_dir"); err != nil {
		t.Fatalf("right click sub_dir in subcolumn: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	top := entryMenuTopLabels(menu)
	if len(top) > 10 {
		t.Fatalf("column folder context menu has %d top-level items, want <= 10: %v", len(top), top)
	}
	requireMenuLabels(t, top, []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.copy"),
		app.t("menu.cut"),
		app.t("menu.rename"),
		app.t("menu.more"),
		app.t("menu.trash"),
	}, []string{
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
		app.t("menu.copy_path"),
		app.t("menu.open_preview_tab"),
		app.t("menu.open_new_tab"),
		app.t("menu.open_terminal"),
	})
	tt.CloseMenu()
	tt.Frame()

	if err := tt.Click("sub_dir"); err != nil {
		t.Fatalf("click sub_dir: %v", err)
	}
	tt.Frame()
	tt.Advance(220 * time.Millisecond)
	tt.Frame()
	if err := tt.RightClick("deep.txt"); err != nil {
		t.Fatalf("right click deep.txt in subcolumn: %v", err)
	}
	tt.Frame()
	fileTop := entryMenuTopLabels(tt.Menu())
	if len(fileTop) > 11 {
		t.Fatalf("column file context menu has %d top-level items, want <= 11: %v", len(fileTop), fileTop)
	}
	requireMenuLabels(t, fileTop, []string{
		app.t("menu.open"),
		app.t("menu.open_to"),
		app.t("menu.copy"),
		app.t("menu.cut"),
		app.t("menu.rename"),
		app.t("menu.add_to_workspace"),
		app.t("menu.more"),
		app.t("menu.trash"),
	}, []string{
		app.t("menu.paste"),
		app.t("menu.new_folder"),
		app.t("menu.new_file"),
		app.t("menu.copy_path"),
		app.t("menu.open_preview_tab"),
	})
	tt.CloseMenu()
	tt.Frame()
}
