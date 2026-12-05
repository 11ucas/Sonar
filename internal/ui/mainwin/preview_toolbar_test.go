package mainwin

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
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

func TestPreviewUnifiedToolbarExpansionMemoryAIAndSearch(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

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

	openPreviewToolbarTestFile("a.go")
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

	pt2 := openPreviewToolbarTestFile("b.md")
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

	pt2.HasAI = true
	pt2.AIMeta = store.AIMeta{CategoryID: "zz-toolbar-test", Tags: []string{"unit", "toolbar"}, Summary: "Toolbar regression"}
	tt.Frame()
	aiLabel := app.categoryDisplayName(pt2.AIMeta.CategoryID)
	if err := tt.Click(aiLabel); err != nil {
		t.Fatalf("open AI details from toolbar: %v", err)
	}
	tt.Frame()
	if !app.previewToolbarExpanded {
		t.Fatal("clicking AI details must expand the toolbar")
	}
	if !tt.HasText("#unit") || !tt.HasText("Toolbar regression") {
		t.Fatal("expected AI tags and summary in the expanded row")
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
	layout.showAI = false
	layout.showMeta = false
	layout.meta = nil
	visible, overflow, _, _, _, _ := previewSecondaryFit(layout, entries, pt)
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
		HasAI:  true,
		AIMeta: store.AIMeta{CategoryID: "docs"},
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
	if math.Abs(float64(layout.width-320)) > 0.01 {
		t.Fatalf("single pane width = %v, want 320", layout.width)
	}
	if len(layout.primary) == 0 {
		t.Fatal("expected at least one primary control to fit")
	}
	if len(layout.primary) >= len(spec.Primary) {
		t.Fatalf("expected wide controls to push later actions to the secondary row, primary=%d", len(layout.primary))
	}
	hasMode := app.previewHasModeControl(pt)
	used := previewToolbarMainWidth(layout.primary, hasMode, layout.showAI, layout.showInfo, layout.showExternal)
	if used > layout.width-2 {
		t.Fatalf("primary row overflows: used=%v width=%v", used, layout.width)
	}
	next := spec.Primary[len(layout.primary)]
	withNext := previewToolbarMainWidth(append(layout.primary, next), hasMode, layout.showAI, layout.showInfo, layout.showExternal)
	if withNext <= layout.width-2 {
		t.Fatalf("expected the next control to exceed the row: used=%v width=%v", withNext, layout.width)
	}
}

func TestPreviewToolbarMoreMenuContainsOverflowActions(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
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
	app.curTab().PreviewWidth = 240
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

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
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

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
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
	app.curTab().PreviewWidth = 240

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
