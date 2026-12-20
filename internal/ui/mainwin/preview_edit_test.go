package mainwin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func TestPreviewEditableToolbarEditModeStateAndCloseGuard(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil || !pt.Plan.Editable {
		t.Fatalf("expected editable code preview tab, got %+v", pt)
	}
	if app.previewUsesFloatingActions(pt) {
		t.Fatal("expected editable code preview to use the top toolbar, not floating actions")
	}
	if err := app.eng.Preview.SetToolbar(pt.Plan.Token, previewToolbarTestSpec()); err != nil {
		t.Fatalf("set toolbar: %v", err)
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("expected preview mode control in top toolbar")
	}
	if _, ok := tt.Find(app.t("preview.tab_edit")); !ok {
		t.Fatal("expected edit mode control in top toolbar")
	}
	if err := tt.Click(app.t("preview.tab_edit")); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	tt.Frame()
	if !pt.EditMode || !pt.Pinned {
		t.Fatalf("expected edit mode to enable and pin tab, edit=%v pinned=%v", pt.EditMode, pt.Pinned)
	}

	// Runtime state updates dirty flag and blocked reasons.
	app.applyPreviewState(preview.PreviewState{Token: pt.Plan.Token, Dirty: true, EditAvailable: true})
	if !pt.Dirty {
		t.Fatal("expected dirty flag applied")
	}
	app.applyPreviewState(preview.PreviewState{Token: pt.Plan.Token, Dirty: true, EditAvailable: false, EditBlockReason: "too_large"})
	if pt.EditMode || pt.EditBlockReason != "too_large" {
		t.Fatalf("expected blocked state to leave edit mode, edit=%v reason=%q", pt.EditMode, pt.EditBlockReason)
	}
	app.setPreviewTabEditMode(pt, true)
	if pt.EditMode {
		t.Fatal("expected blocked tab to refuse entering edit mode")
	}

	// Closing a dirty preview tab requires confirmation.
	app.applyPreviewState(preview.PreviewState{Token: pt.Plan.Token, Dirty: true, EditAvailable: true})
	pane := app.activePreviewPane()
	if pane == nil {
		t.Fatal("expected active preview pane")
	}
	app.closePreviewTab(pane.ID, pt.ID)
	if !app.hasConfirmRequests() {
		t.Fatal("expected unsaved close confirmation dialog")
	}
	req := app.currentConfirm()
	app.resolveConfirm(req, false)
	tt.Frame()
	refreshed := app.activePreviewPane()
	if refreshed == nil || len(refreshed.Tabs) != 1 {
		t.Fatalf("cancel must keep dirty preview tab, pane=%+v", refreshed)
	}
	app.closePreviewTab(pane.ID, pt.ID)
	req = app.currentConfirm()
	if req == nil {
		t.Fatal("expected confirmation dialog again")
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if cur := app.curTab(); cur != nil && cur.PreviewRoot != nil && cur.PreviewRoot.totalTabCount() != 0 {
		t.Fatalf("confirm discard must close dirty tab, remaining=%d", cur.PreviewRoot.totalTabCount())
	}
}

func TestPreviewCloseWindowGuardsDirtyTabsAndSavedClearsDirty(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Add a second file used for the saved-hook check.
	notePath := filepath.Join(tmp, "saved-note.md")
	if err := os.WriteFile(notePath, []byte("# saved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("expected preview tab")
	}
	pt.Dirty = true
	app.applyPreviewSaved(provider.LocalHostID, pt.Path)
	if pt.Dirty {
		t.Fatal("expected applyPreviewSaved to clear dirty flag")
	}

	pt.Dirty = true
	closed := 0
	app.SetCloseWindowHandler(func() { closed++ })
	app.closeWindow()
	if !app.hasConfirmRequests() {
		t.Fatal("expected close-window confirmation for dirty tab")
	}
	if closed != 0 {
		t.Fatalf("window must not close before confirmation, closed=%d", closed)
	}
	app.resolveConfirm(app.currentConfirm(), true)
	if closed != 1 {
		t.Fatalf("expected window to close after confirmation, closed=%d", closed)
	}
}
