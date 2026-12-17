package mainwin

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func previewToolbarTestSpec() preview.ToolbarSpec {
	return preview.ToolbarSpec{
		Primary: []preview.ToolbarItem{
			{ID: "search", Kind: "search", Icon: "search", Tooltip: "Find in preview", Placeholder: "Find in preview"},
			{ID: "wrap", Kind: "toggle", Icon: "wrap", Tooltip: "Wrap lines", Active: true},
			{ID: "copy", Kind: "button", Icon: "copy", Tooltip: "Copy content"},
		},
		Secondary: []preview.ToolbarItem{
			{ID: "expand-all", Kind: "button", Icon: "expand-all", Tooltip: "Expand all nodes"},
			{ID: "collapse-all", Kind: "button", Icon: "collapse-all", Tooltip: "Collapse all nodes"},
		},
		Meta: []string{"Go", "UTF-8", "3 lines"},
	}
}

// writePreviewToolbarPDF creates a minimal PDF fixture: pdf previews
// keep the top toolbar, while the readonly data plugins (code, markdown,
// json, csv, excel) moved to the floating bottom group.
func writePreviewToolbarPDF(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "doc.pdf"), []byte("%PDF-1.4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewUnifiedToolbarExpansionMemoryAndSearch(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	writePreviewToolbarPDF(t, tmp)

	openPreviewToolbarTestFile := func(name string) *PreviewTab {
		t.Helper()
		ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, name))
		if !ok {
			t.Fatalf("failed to stat %s", name)
		}
		app.openFileInNewPreviewTab(ent)
		pt := app.activePreviewTab()
		if pt == nil || pt.Plan.Token == "" {
			t.Fatalf("expected an authorized preview tab for %s", name)
		}
		if err := app.eng.Preview.SetToolbar(pt.Plan.Token, previewToolbarTestSpec()); err != nil {
			t.Fatalf("set toolbar: %v", err)
		}
		return pt
	}

	openPreviewToolbarTestFile("doc.pdf")
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()

	if app.previewToolbarExpanded {
		t.Fatal("toolbar must start collapsed")
	}
	if _, ok := tt.Find("Expand all nodes"); ok {
		t.Fatal("secondary actions must not render while the toolbar is collapsed")
	}
	if _, ok := tt.Find("More actions"); !ok {
		t.Fatal("expected the expand button to be exposed to assistive technology")
	}
	if _, ok := tt.Find("Wrap lines"); !ok {
		t.Fatal("expected a primary plugin action with its tooltip as accessible name")
	}

	if err := tt.Click("More actions"); err != nil {
		t.Fatalf("expand toolbar: %v", err)
	}
	tt.Frame()
	if !app.previewToolbarExpanded {
		t.Fatal("expected the toolbar to expand")
	}
	if _, ok := tt.Find("Expand all nodes"); !ok {
		t.Fatal("expected secondary actions after expanding")
	}
	if !tt.HasText("Go · UTF-8 · 3 lines") {
		t.Fatal("expected collapsed metadata in the second toolbar row")
	}

	writePreviewToolbarPDF(t, tmp)
	pt2 := openPreviewToolbarTestFile("doc.pdf")
	tt.Frame()
	if !app.previewToolbarExpanded {
		t.Fatal("toolbar expansion state must survive preview file changes")
	}

	if err := tt.Click("Collapse actions"); err != nil {
		t.Fatalf("collapse toolbar: %v", err)
	}
	tt.Frame()
	if app.previewToolbarExpanded {
		t.Fatal("expected the toolbar to collapse")
	}

	tt.Frame()
	if err := tt.Click("Find in preview"); err != nil {
		t.Fatalf("open inline search: %v", err)
	}
	tt.Frame()
	if !pt2.ToolbarSearchOpen || pt2.ToolbarSearchID != "search" {
		t.Fatalf("expected inline search state, got open=%v id=%q", pt2.ToolbarSearchOpen, pt2.ToolbarSearchID)
	}
	pt2.ToolbarSearchQuery = "partial query"
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if pt2.ToolbarSearchOpen || pt2.ToolbarSearchQuery != "" {
		t.Fatalf("Escape must close and clear inline search, got open=%v query=%q", pt2.ToolbarSearchOpen, pt2.ToolbarSearchQuery)
	}
}

func TestPreviewToolbarNarrowLayoutDemotesOverflow(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	pt := &PreviewTab{
		Plan: preview.Plan{
			Kind:     preview.KindWebView,
			Editable: true,
			Entry:    provider.Entry{Path: "/tmp/a.go", Name: "a.go", HostID: provider.LocalHostID},
		},
	}
	dirTab := &Tab{PreviewWidth: 180}
	spec := preview.ToolbarSpec{}
	for _, id := range []string{"one", "two", "three", "four", "five", "six"} {
		spec.Primary = append(spec.Primary, preview.ToolbarItem{
			ID: id, Kind: "button", Icon: "copy", Tooltip: id,
		})
	}
	layout := app.previewToolbarLayoutForPane(dirTab, &PreviewPane{}, pt, spec)
	if len(layout.primary) >= len(spec.Primary) {
		t.Fatalf("expected narrow layout to demote actions, primary=%d", len(layout.primary))
	}
	if len(layout.secondary) != len(spec.Primary)-len(layout.primary) {
		t.Fatalf("expected every demoted action in the secondary row, got %d", len(layout.secondary))
	}

	entries := make([]previewToolbarEntry, 0, 12)
	for i := 0; i < 12; i++ {
		entries = append(entries, previewToolbarEntry{
			label: "Action",
			item:  preview.ToolbarItem{ID: "a", Kind: "button", Icon: "copy", Tooltip: "Action"},
		})
	}
	layout.showMeta = false
	layout.meta = nil
	visible, overflow, _, _ := previewSecondaryFit(layout, entries)
	if len(overflow) == 0 {
		t.Fatalf("expected a More menu for overflowing secondary actions, visible=%d", len(visible))
	}
	if len(visible)+len(overflow) != len(entries) {
		t.Fatalf("secondary fit lost actions: visible=%d overflow=%d", len(visible), len(overflow))
	}
}

func TestPreviewToolbarWidthUsesSplitRatioAndWideControls(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	pane1 := &PreviewPane{ID: 101}
	pane2 := &PreviewPane{ID: 102}
	pane3 := &PreviewPane{ID: 103}
	root := &PreviewSplitNode{
		Axis:  SplitHorizontal,
		Ratio: 50,
		First: &PreviewSplitNode{Pane: pane1},
		Second: &PreviewSplitNode{
			Axis:   SplitHorizontal,
			Ratio:  50,
			First:  &PreviewSplitNode{Pane: pane2},
			Second: &PreviewSplitNode{Pane: pane3},
		},
	}
	if got := previewPaneAllocatedWidth(root, pane3.ID, 720); math.Abs(float64(got-180)) > 0.01 {
		t.Fatalf("nested pane width = %v, want 180", got)
	}

	pt := &PreviewTab{
		Plan: preview.Plan{
			Kind:     preview.KindWebView,
			Editable: true,
			Entry:    provider.Entry{Path: "/tmp/a.go", Name: "a.go", HostID: provider.LocalHostID},
		},
	}
	spec := preview.ToolbarSpec{
		Primary: []preview.ToolbarItem{
			{ID: "view", Kind: "segmented", Icon: "tree", Tooltip: "View", Items: []preview.ToolbarMenuItem{
				{ID: "tree", Label: "Tree", Icon: "tree"},
				{ID: "raw", Label: "Raw", Icon: "code"},
			}},
			{ID: "page", Kind: "stepper", Icon: "outline", Tooltip: "Page", Value: 12, Total: 200, Min: 1, Max: 200},
			{ID: "copy", Kind: "button", Icon: "copy", Tooltip: "Copy"},
			{ID: "save", Kind: "button", Icon: "save", Tooltip: "Save"},
		},
	}
	dirTab := &Tab{PreviewWidth: 320, PreviewRoot: &PreviewSplitNode{Pane: pane1}}
	layout := app.previewToolbarLayoutForPane(dirTab, pane1, pt, spec)
	if math.Abs(float64(layout.width-300)) > 0.01 {
		t.Fatalf("single pane width = %v, want 300", layout.width)
	}
	if len(layout.primary) == 0 {
		t.Fatal("expected at least one primary control to fit")
	}
	if len(layout.primary) >= len(spec.Primary) {
		t.Fatalf("expected wide controls to push later actions to the secondary row, primary=%d", len(layout.primary))
	}
	hasMode := app.previewHasModeControl(pt)
	used := previewToolbarMainWidth(layout.primary, hasMode, layout.showInfo, layout.showExternal)
	if used > layout.width-2 {
		t.Fatalf("primary row overflows: used=%v width=%v", used, layout.width)
	}
	next := spec.Primary[len(layout.primary)]
	withNext := previewToolbarMainWidth(append(layout.primary, next), hasMode, layout.showInfo, layout.showExternal)
	if withNext <= layout.width-2 {
		t.Fatalf("expected the next control to exceed the row: used=%v width=%v", withNext, layout.width)
	}
}

func TestPreviewToolbarMoreMenuContainsOverflowActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	writePreviewToolbarPDF(t, tmp)

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "doc.pdf"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("expected an active preview tab")
	}
	spec := preview.ToolbarSpec{
		Primary: []preview.ToolbarItem{
			{ID: "copy", Kind: "button", Icon: "copy", Tooltip: "Copy content"},
		},
	}
	for i := 0; i < 16; i++ {
		spec.Secondary = append(spec.Secondary, preview.ToolbarItem{
			ID: fmt.Sprintf("action-%02d", i), Kind: "button", Icon: "copy",
			Tooltip: fmt.Sprintf("Overflow action %02d", i),
		})
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, spec); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}
	app.setTabPreviewWidthManual(app.curTab(), 240)
	app.previewToolbarExpanded = true

	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	if _, ok := tt.Find("Overflow action 15"); ok {
		t.Fatal("expected the last secondary action to be folded into More")
	}
	if err := tt.Click("More actions"); err != nil {
		t.Fatalf("open secondary overflow menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	found := false
	for _, label := range menu {
		if label == "Overflow action 15" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("overflow action missing from More menu: %v", menu)
	}
	tt.CloseMenu()
}

func TestPreviewToolbarMenuButtonOpensOnClick(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	writePreviewToolbarPDF(t, tmp)

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "doc.pdf"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("expected an active preview tab")
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, preview.ToolbarSpec{
		Primary: []preview.ToolbarItem{{
			ID: "delimiter", Kind: "menu", Icon: "sliders", Tooltip: "Delimiter",
			Items: []preview.ToolbarMenuItem{
				{ID: "comma", Label: "Comma"},
				{ID: "semicolon", Label: "Semicolon"},
			},
		}},
	}); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}

	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	if err := tt.Click("Delimiter"); err != nil {
		t.Fatalf("open toolbar menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	if len(menu) != 2 || menu[0] != "Comma" || menu[1] != "Semicolon" {
		t.Fatalf("unexpected toolbar menu: %v", menu)
	}
	tt.CloseMenu()
}

func TestPreviewToolbarNarrowSearchKeepsCloseButton(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	writePreviewToolbarPDF(t, tmp)

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "doc.pdf"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("expected an active preview tab")
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, preview.ToolbarSpec{
		Primary: []preview.ToolbarItem{{
			ID: "find", Kind: "search", Icon: "search", Tooltip: "Find in preview",
			Placeholder: "Find in preview",
		}},
	}); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}
	app.setTabPreviewWidthManual(app.curTab(), 240)

	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	if err := tt.Click("Find in preview"); err != nil {
		t.Fatalf("open narrow search: %v", err)
	}
	tt.Frame()
	if !pt.ToolbarSearchOpen {
		t.Fatal("expected inline search to open")
	}
	if err := tt.Click("Close find"); err != nil {
		t.Fatalf("close narrow search: %v", err)
	}
	tt.Frame()
	if pt.ToolbarSearchOpen || pt.ToolbarSearchQuery != "" {
		t.Fatalf("close button did not clear search: open=%v query=%q", pt.ToolbarSearchOpen, pt.ToolbarSearchQuery)
	}
}

func TestPreviewReadonlyDataFloatingActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "d.json"))
	if !ok {
		t.Fatal("failed to stat d.json")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.PluginID != "sonar.json" {
		t.Fatalf("expected a json preview tab, got %+v", pt)
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("expected json preview to use the floating action group")
	}
	// Even with a registered plugin toolbar, the top toolbar must not
	// render for readonly data plugins; the FAB replaces it.
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, previewToolbarTestSpec()); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("expected the Preview button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_metadata")); !ok {
		t.Fatal("expected the Metadata button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_more")); !ok {
		t.Fatal("expected the More button in the floating group")
	}
	if _, ok := tt.Find("Wrap lines"); ok {
		t.Fatal("expected no top plugin toolbar for readonly data previews")
	}
	if _, ok := tt.Find(app.t("preview.tab_edit")); ok {
		t.Fatal("expected no edit affordance for readonly data previews")
	}

	// The group floats 20px above the preview-card content bottom
	// (plus the 10px card inset and 1px border in the headless frame).
	previewBtn, ok := tt.Find(app.t("preview.tab_preview"))
	if !ok {
		t.Fatal("expected the Preview button to measure")
	}
	metaBtn, _ := tt.Find(app.t("preview.fab_metadata"))
	moreBtn, _ := tt.Find(app.t("preview.fab_more"))
	if _, ok := tt.Find(app.t("preview.fab_metadata")); !ok {
		t.Fatal("expected metadata bounds")
	}
	_, _ = metaBtn, moreBtn
	// Headless frame: group bottom sits 20px above the card content
	// bottom; the card itself ends 10px (inset) + 1px (border) above
	// the 820px window bottom, plus 3px internal pill padding (~34px total).
	grpBottom := previewBtn.Y + previewBtn.H
	if gap := float32(820) - grpBottom; gap < 28 || gap > 38 {
		t.Fatalf("expected floating group 20px above the card bottom, gap=%v bounds=%+v", gap, previewBtn)
	}

	// Metadata switches to the native inspector; the group stays so
	// the user can switch back to Preview.
	if err := tt.Click(app.t("preview.fab_metadata")); err != nil {
		t.Fatalf("open metadata from floating group: %v", err)
	}
	tt.Frame()
	if !pt.ShowInspector {
		t.Fatal("expected Metadata to show the native inspector")
	}
	if _, ok := tt.Find(app.t("inspector.general")); !ok {
		t.Fatal("expected inspector content after switching to Metadata")
	}
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("expected the floating group to remain available in Metadata")
	}

	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("switch back to preview: %v", err)
	}
	tt.Frame()
	if pt.ShowInspector {
		t.Fatal("expected Preview to hide the inspector again")
	}

	// More opens a dropdown with default-app and terminal actions.
	if err := tt.Click(app.t("preview.fab_more")); err != nil {
		t.Fatalf("open floating More menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	wantDefault := app.previewOpenExternalLabel(pt.Plan.Entry)
	wantTerminal := app.t("preview.open_terminal")
	var foundDefault, foundTerminal bool
	for _, label := range menu {
		foundDefault = foundDefault || label == wantDefault
		foundTerminal = foundTerminal || label == wantTerminal
	}
	if !foundDefault || !foundTerminal {
		t.Fatalf("expected default-app and terminal items in More menu, got %v", menu)
	}
	tt.CloseMenu()
}

func TestPreviewArchiveFloatingActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	if err := os.WriteFile(filepath.Join(tmp, "bundle.zip"), []byte("PK\x03\x04dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "bundle.zip"))
	if !ok {
		t.Fatal("failed to stat bundle.zip")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.PluginID != "sonar.archive" {
		t.Fatalf("expected archive preview tab, got %+v", pt)
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("expected archive preview to use the floating action group")
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, previewToolbarTestSpec()); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if _, ok := tt.Find(app.t("preview.fab_extract_to")); !ok {
		t.Fatal("expected Extract-to button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_meta_info")); !ok {
		t.Fatal("expected Meta info button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_more")); !ok {
		t.Fatal("expected More button in the floating group")
	}
	if _, ok := tt.Find("Wrap lines"); ok {
		t.Fatal("expected no top plugin toolbar for archive previews")
	}
	// Extract-to menu offers sibling + pick destinations.
	if err := tt.Click(app.t("preview.fab_extract_to")); err != nil {
		t.Fatalf("open extract menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	var foundHere, foundPick bool
	for _, label := range menu {
		foundHere = foundHere || label == app.t("preview.fab_extract_here")
		foundPick = foundPick || label == app.t("preview.fab_extract_pick")
	}
	if !foundHere || !foundPick {
		t.Fatalf("expected extract destinations in menu, got %v", menu)
	}
	tt.CloseMenu()
	// Meta info switches to the native inspector; group stays.
	if err := tt.Click(app.t("preview.fab_meta_info")); err != nil {
		t.Fatalf("open meta info: %v", err)
	}
	tt.Frame()
	if !pt.ShowInspector {
		t.Fatal("expected Meta info to show the native inspector")
	}
	if _, ok := tt.Find(app.t("inspector.general")); !ok {
		t.Fatal("expected inspector content after switching to Meta info")
	}
	if err := tt.Click(app.t("preview.fab_meta_info")); err != nil {
		t.Fatalf("switch back from meta info: %v", err)
	}
	tt.Frame()
	if pt.ShowInspector {
		t.Fatal("expected Meta info toggle to hide the inspector again")
	}
	// More contains default-app only (no terminal) for archives.
	if err := tt.Click(app.t("preview.fab_more")); err != nil {
		t.Fatalf("open floating More menu: %v", err)
	}
	tt.Frame()
	menu = tt.Menu()
	wantDefault := app.previewOpenExternalLabel(pt.Plan.Entry)
	var foundDefault, foundTerminal bool
	for _, label := range menu {
		foundDefault = foundDefault || label == wantDefault
		foundTerminal = foundTerminal || label == app.t("preview.open_terminal")
	}
	if !foundDefault {
		t.Fatalf("expected default-app item in More menu, got %v", menu)
	}
	if foundTerminal {
		t.Fatalf("archive More menu must not contain terminal item, got %v", menu)
	}
	tt.CloseMenu()
}

func TestPreviewMediaImageFloatingActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	if err := os.WriteFile(filepath.Join(tmp, "photo.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "photo.png"))
	if !ok {
		t.Fatal("failed to stat photo.png")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.PluginID != "sonar.media" {
		t.Fatalf("expected media preview tab, got %+v", pt)
	}
	if !pt.isMediaImage() {
		t.Fatal("expected photo.png to be a media image")
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("expected media image to use the floating action group")
	}
	if !app.previewUsesTopImageControls(pt) {
		t.Fatal("expected media image to use the top icon group")
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, previewToolbarTestSpec()); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !pt.needsWebView() {
		t.Fatal("media image must start directly on the WebView")
	}
	if _, ok := tt.Find(app.t("preview.fab_zoom_out")); !ok {
		t.Fatal("expected Zoom out button in the top group")
	}
	if _, ok := tt.Find(app.t("preview.fab_zoom_in")); !ok {
		t.Fatal("expected Zoom in button in the top group")
	}
	if _, ok := tt.Find(app.t("preview.fab_rotate")); !ok {
		t.Fatal("expected Rotate button in the top group")
	}
	if _, ok := tt.Find(app.t("preview.fab_view_mode")); !ok {
		t.Fatal("expected View button in the top group")
	}
	if _, ok := tt.Find("Wrap lines"); ok {
		t.Fatal("expected no top plugin toolbar for media images")
	}
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("expected Preview button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_meta_info")); !ok {
		t.Fatal("expected Meta info button in the floating group")
	}
	// View menu offers fit / actual size (and rotate).
	if err := tt.Click(app.t("preview.fab_view_mode")); err != nil {
		t.Fatalf("open view menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	var foundFit, foundActual bool
	for _, label := range menu {
		foundFit = foundFit || label == app.t("preview.fab_fit_view")
		foundActual = foundActual || label == app.t("preview.fab_actual_size")
	}
	if !foundFit || !foundActual {
		t.Fatalf("expected fit/actual-size items in View menu, got %v", menu)
	}
	tt.CloseMenu()
	// Meta info switches to the native image inspector; top group hides.
	if err := tt.Click(app.t("preview.fab_meta_info")); err != nil {
		t.Fatalf("open meta info: %v", err)
	}
	tt.Frame()
	if !pt.ShowInspector {
		t.Fatal("expected Meta info to enable ShowInspector")
	}
	if pt.needsWebView() {
		t.Fatal("expected ShowInspector=true to disable WebView")
	}
	if _, ok := tt.Find(app.t("inspector.general")); !ok {
		t.Fatal("expected inspector content after switching to Meta info")
	}
	if _, ok := tt.Find(app.t("preview.fab_zoom_in")); ok {
		t.Fatal("expected top icon group hidden in Meta info")
	}
	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("switch back to preview: %v", err)
	}
	tt.Frame()
	if pt.ShowInspector {
		t.Fatal("expected Preview to clear ShowInspector")
	}
	if !pt.needsWebView() {
		t.Fatal("switching back to Preview must restore WebView")
	}
	if got := previewFABSurfaceFill(app.palette); got.R != 36 || got.G != 38 || got.B != 43 {
		t.Fatalf("dark floating pill fill = %+v, want fixed RGBA(36,38,43)", got)
	}
	// More contains default-app only (no terminal) for media images.
	if err := tt.Click(app.t("preview.fab_more")); err != nil {
		t.Fatalf("open floating More menu: %v", err)
	}
	tt.Frame()
	menu = tt.Menu()
	wantDefault := app.previewOpenExternalLabel(pt.Plan.Entry)
	var foundDefault, foundTerminal bool
	for _, label := range menu {
		foundDefault = foundDefault || label == wantDefault
		foundTerminal = foundTerminal || label == app.t("preview.open_terminal")
	}
	if !foundDefault {
		t.Fatalf("expected default-app item in More menu, got %v", menu)
	}
	if foundTerminal {
		t.Fatalf("media More menu must not contain terminal item, got %v", menu)
	}
	tt.CloseMenu()

	// Clicking top zoom-in works directly over the live WebView without mode switching.
	app.testPreviewWebView = &mygo.WebView{}
	tt.Frame()
	if !app.hasVisiblePreviewWebView() {
		t.Fatal("expected image preview to mount live WebView")
	}
	if err := tt.Click(app.t("preview.fab_zoom_in")); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Frame()
	if !pt.needsWebView() || !app.hasVisiblePreviewWebView() {
		t.Fatal("expected image preview to remain on live WebView")
	}
}

func TestPreviewIncompatiblePluginUpgradeCard(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	pt.Plan.Kind = preview.KindIncompatible
	pt.Plan.PluginID = "legacy.code"
	pt.Plan.PluginName = "Legacy Code"
	pt.Plan.PluginPath = filepath.Join(tmp, "plugins", "legacy-code")

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText(app.t("preview.incompatible_title")) {
		t.Fatal("expected an upgrade title for an incompatible plugin")
	}
	if !tt.HasText("Legacy Code") || !tt.HasText(pt.Plan.PluginPath) {
		t.Fatal("expected the incompatible card to name the plugin and its path")
	}
}

func TestPreviewBottomClearanceForFAB(t *testing.T) {
	if previewFABBottomClearance < previewFABBottom+previewFABHeight {
		t.Fatalf("previewFABBottomClearance=%v must be >= %v", previewFABBottomClearance, previewFABBottom+previewFABHeight)
	}

	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	pt.ShowInspector = true
	pt.InspectGeneralOpen = true
	pt.InspectPermsOpen = true
	pt.InspectInfo.HasMode = true
	pt.InspectInfo.Mode = 0o644
	pt.InspectInfo.Owner = "test-owner"
	pt.InspectInfo.Group = "test-group"

	tt := ui.NewTester(app.View, 1320, 480)
	tt.Frame()

	previewBtn, ok := tt.Find(app.t("preview.tab_preview"))
	if !ok {
		t.Fatal("expected floating Preview button")
	}

	// Scroll the inspector all the way to the bottom and verify the last row
	// clears the floating button group.
	tt.Scroll(previewBtn.X, 240, 0, 2000)
	tt.Frame()
	groupRect, ok := tt.Find("test-group")
	if !ok {
		t.Fatal("expected test-group row after scrolling inspector to bottom")
	}
	if groupRect.Y+groupRect.H > previewBtn.Y {
		t.Fatalf("expected inspector bottom row (%+v) to clear floating button group (%+v)", groupRect, previewBtn)
	}

	// Also verify native text fallback leaves bottom clearance above the floating group.
	pt.ShowInspector = false
	var lines []string
	for i := 1; i <= 40; i++ {
		lines = append(lines, fmt.Sprintf("fallback-line-%02d", i))
	}
	pt.NativeTextBody = strings.Join(lines, "\n")
	tt.Frame()
	tt.Scroll(previewBtn.X, 240, 0, 2000)
	tt.Frame()
	lastLine, ok := tt.Find("fallback-line-40")
	if !ok {
		t.Fatal("expected fallback-line-40 after scrolling text fallback to bottom")
	}
	if lastLine.Y+lastLine.H > previewBtn.Y {
		t.Fatalf("expected text fallback bottom line (%+v) to clear floating button group (%+v)", lastLine, previewBtn)
	}
}

func TestPreviewNativeFileFloatingActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	dmgPath := filepath.Join(tmp, "ChatGPTInstaller.dmg")
	if err := os.WriteFile(dmgPath, []byte{0x00, 0x01, 0x02, 0x03, 0x04}, 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, dmgPath)
	if !ok {
		t.Fatal("failed to stat ChatGPTInstaller.dmg")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNative {
		t.Fatalf("expected native preview tab, got %+v", pt)
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("expected native preview to use the floating action group")
	}
	if !app.previewFABUsesNativeGlass(pt) {
		t.Fatal("expected native preview floating group to use native Liquid Glass")
	}

	pt.InspectGeneralOpen = true
	pt.InspectPermsOpen = true
	pt.InspectInfo.HasMode = true
	pt.InspectInfo.Mode = 0o644
	pt.InspectInfo.Owner = "test-owner"
	pt.InspectInfo.Group = "test-group"

	app.previewToolbarExpanded = true
	tt := ui.NewTester(app.View, 1320, 480)
	tt.Frame()

	// No top toolbar controls should appear for native previews (even when expanded).
	if _, ok := tt.Find(app.t("preview.toggle_inspector")); ok {
		t.Fatal("expected no top toolbar Info button for native preview")
	}
	if _, ok := tt.Find(app.t("preview.split_right_tip")); ok {
		t.Fatal("expected no expanded top toolbar split button for native preview")
	}

	extLabel := app.previewOpenExternalLabel(pt.Plan.Entry)
	extBtn, ok := tt.Find(extLabel)
	if !ok {
		t.Fatalf("expected %q button in floating group", extLabel)
	}
	if _, ok := tt.Find(app.t("preview.fab_more")); !ok {
		t.Fatal("expected More button in floating group")
	}

	grpBottom := extBtn.Y + extBtn.H
	if gap := float32(480) - grpBottom; gap < 28 || gap > 38 {
		t.Fatalf("expected floating group 20px above the card bottom, gap=%v bounds=%+v", gap, extBtn)
	}

	// Scrolling the inspector to the bottom must clear the floating button group.
	tt.Scroll(extBtn.X, 240, 0, 2000)
	tt.Frame()
	groupRect, ok := tt.Find("test-group")
	if !ok {
		t.Fatal("expected test-group row after scrolling inspector to bottom")
	}
	if groupRect.Y+groupRect.H > extBtn.Y {
		t.Fatalf("expected native inspector bottom row (%+v) to clear floating button group (%+v)", groupRect, extBtn)
	}

	// More menu provides Open in Terminal + Split actions without duplicating Open in default app.
	if err := tt.Click(app.t("preview.fab_more")); err != nil {
		t.Fatalf("open floating More menu: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	wantTerminal := app.t("preview.open_terminal")
	wantSplitR := app.t("preview.menu_split_right")
	wantSplitD := app.t("preview.menu_split_down")
	var foundExt, foundTerm, foundSplitR, foundSplitD bool
	for _, label := range menu {
		foundExt = foundExt || label == extLabel
		foundTerm = foundTerm || label == wantTerminal
		foundSplitR = foundSplitR || strings.HasPrefix(label, wantSplitR)
		foundSplitD = foundSplitD || strings.HasPrefix(label, wantSplitD)
	}
	if foundExt {
		t.Fatalf("native More menu must not duplicate primary %q button, got %v", extLabel, menu)
	}
	if !foundTerm || !foundSplitR || !foundSplitD {
		t.Fatalf("expected terminal and split items in native More menu, got %v", menu)
	}
	if err := tt.ChooseMenuItem(wantSplitR); err != nil {
		t.Fatalf("click Split Right from native More menu: %v", err)
	}
	tt.Frame()
	if app.curPreviewRoot().leafCount() != 2 {
		t.Fatalf("expected Split Right to create 2 preview panes, got %d", app.curPreviewRoot().leafCount())
	}
}

func TestPreviewNativeDirectoryAndHiddenStatesFloatingActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	app.handleRowClick(app.curTab(), 0, 0) // folder1
	pt := app.activePreviewTab()
	if pt == nil || pt.Plan.Kind != preview.KindNative || !pt.Plan.Entry.IsDir {
		t.Fatalf("expected native directory preview tab, got %+v", pt)
	}
	if !app.previewUsesFloatingActions(pt) {
		t.Fatal("expected native directory preview to use the floating action group")
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if _, ok := tt.Find(app.t("preview.toggle_inspector")); ok {
		t.Fatal("expected no top toolbar for directory preview")
	}
	if _, ok := tt.Find(app.previewOpenExternalLabel(pt.Plan.Entry)); !ok {
		t.Fatal("expected Open in default app button in directory floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_more")); !ok {
		t.Fatal("expected More button in directory floating group")
	}

	// Placeholder / error / cloud-only states must suppress the floating group.
	dirTab := app.curTab()
	pt.Pinned = false
	dirTab.ErrMsg = "read failed"
	if app.previewFloatingActionsVisible(dirTab, pt) {
		t.Fatal("expected floating group hidden when directory tab has ErrMsg")
	}
	dirTab.ErrMsg = ""
	dirTab.DirAccess = &dirAccessIssue{Path: tmp}
	if app.previewFloatingActionsVisible(dirTab, pt) {
		t.Fatal("expected floating group hidden when directory tab has DirAccess issue")
	}
	dirTab.DirAccess = nil
	pt.Plan.Entry.CloudState = provider.CloudOnly
	if app.previewFloatingActionsVisible(dirTab, pt) {
		t.Fatal("expected floating group hidden for cloud-only placeholder")
	}
}
