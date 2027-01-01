package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func writeEditorTestPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 20), G: uint8(y * 20), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func newTestEditorApp(t *testing.T) (*App, *App, string, string, func()) {
	t.Helper()
	app, tmp, cleanup := newTestAppForPreview(t)
	path := filepath.Join(tmp, "photo.png")
	writeEditorTestPNG(t, path, 12, 8)
	info, err := app.eng.Preview.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	ed := NewAppForWindowTarget(app.eng, NewImageEditorWindowTarget(provider.LocalHostID, path, info.SessionID))
	ed.SetCloseWindowHandler(func() {})
	ed.startEditorPreviewLoad(nil)
	waitFor(t, func() bool {
		return ed.editorModel != nil && (ed.editorModel.ready || ed.editorModel.loadErr != "")
	})
	if ed.editorModel == nil || !ed.editorModel.ready {
		t.Fatalf("editor preview failed to load: %v", ed.editorModel)
	}
	teardown := func() {
		ed.Close()
		cleanup()
	}
	return app, ed, tmp, path, teardown
}

func TestPreviewFABEditEntryAndAvailability(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "photo.png")
	writeEditorTestPNG(t, path, 10, 6)
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	var animBuf bytes.Buffer
	if err := gif.EncodeAll(&animBuf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "anim.gif"), animBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	ent, ok := app.statEntryForPreview(provider.LocalHostID, path)
	if !ok {
		t.Fatal("stat photo.png")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("no preview tab")
	}
	// Frame once to trigger the async inspection, wait for it, then verify the FAB.
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	waitFor(t, func() bool { return pt.ImageEditInspected })
	tt.Frame()
	previewBtn, ok1 := tt.Find(app.t("preview.tab_preview"))
	editBtn, ok2 := tt.Find(app.t("preview.fab_edit"))
	metaBtn, ok3 := tt.Find(app.t("preview.fab_meta_info"))
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("expected preview/edit/meta buttons, got %v %v %v", ok1, ok2, ok3)
	}
	if !(previewBtn.X < editBtn.X && editBtn.X < metaBtn.X) {
		t.Fatalf("edit button should sit right of preview: preview=%+v edit=%+v meta=%+v", previewBtn, editBtn, metaBtn)
	}
	// Clicking Edit creates a session and opens an editor window target.
	var opened WindowTarget
	app.SetOpenWindowHandler(func(target WindowTarget) { opened = target })
	if err := tt.Click(app.t("preview.fab_edit")); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	if !opened.IsImageEditor() || opened.ImageEditorPath() != path || opened.ImageEditorSessionID() == "" {
		t.Fatalf("unexpected editor target: %+v", opened)
	}
	app.eng.Preview.CloseImageEditor(opened.ImageEditorSessionID())

	// Unsupported and animation reasons.
	animPath := filepath.Join(tmp, "anim.gif")
	animStat, _ := os.Stat(animPath)
	animEntry := provider.Entry{HostID: provider.LocalHostID, Path: animPath, Name: "anim.gif", Ext: ".gif", MimeType: "image/gif", ModTime: animStat.ModTime(), Size: animStat.Size()}
	apt := &PreviewTab{HostID: provider.LocalHostID, Path: animEntry.Path, Plan: preview.Plan{Kind: preview.KindNativeImage, Entry: animEntry}}
	info, _ := app.eng.Preview.InspectLocalImage(provider.LocalHostID, animEntry.Path)
	apt.ImageEditInspected = true
	apt.ImageEditInspectKey = app.previewImageEditInspectionKey(apt)
	apt.ImageEditEditable = info.Editable
	apt.ImageEditReason = info.Reason
	if enabled, reason := app.previewImageEditAvailability(apt); enabled || reason != imageedit.ReasonAnimated {
		t.Fatalf("expected animated disabled, got %v %q", enabled, reason)
	}
	remote := &PreviewTab{HostID: provider.HostID("ssh:remote"), Path: "/remote/a.png", Plan: preview.Plan{Kind: preview.KindNativeImage, Entry: provider.Entry{HostID: provider.HostID("ssh:remote"), Path: "/remote/a.png", Name: "a.png", Ext: ".png", MimeType: "image/png"}}}
	if enabled, reason := app.previewImageEditAvailability(remote); enabled || reason != imageedit.ReasonLocalOnly {
		t.Fatalf("expected remote disabled, got %v %q", enabled, reason)
	}
	svg := &PreviewTab{HostID: provider.LocalHostID, Path: "/tmp/a.svg", Plan: preview.Plan{Kind: preview.KindNativeImage, Entry: provider.Entry{HostID: provider.LocalHostID, Path: "/tmp/a.svg", Name: "a.svg", Ext: ".svg", MimeType: "image/svg+xml"}}}
	if enabled, reason := app.previewImageEditAvailability(svg); enabled || reason != imageedit.ReasonUnsupported {
		t.Fatalf("expected svg disabled, got %v %q", enabled, reason)
	}
}

func TestImageEditorWindowToolbarAndSaveFlows(t *testing.T) {
	app, ed, tmp, path, teardown := newTestEditorApp(t)
	defer teardown()
	_ = app
	if !ed.IsImageEditor() || !strings.Contains(ed.WindowTitle(), "photo.png") {
		t.Fatalf("unexpected editor window: active=%v title=%q", ed.IsImageEditor(), ed.WindowTitle())
	}
	if ed.editorFormat != "png" || ed.editorBaseFormat != "png" || ed.editorQuality != 92 || !ed.editorKeepMeta {
		t.Fatalf("unexpected default export settings: format=%s base=%s q=%v meta=%v", ed.editorFormat, ed.editorBaseFormat, ed.editorQuality, ed.editorKeepMeta)
	}
	ed.editorCommand("rotate-right")
	if ed.editorModel.actualW != 8 || ed.editorModel.actualH != 12 || !ed.editorModel.dirty() {
		t.Fatalf("unexpected native editor state after rotate: %+v", ed.editorModel)
	}
	tt := ui.NewTester(ed.View, 1100, 720)
	tt.Frame()
	for _, label := range []string{
		ed.t("imageeditor.rotate_left"), ed.t("imageeditor.rotate_right"),
		ed.t("imageeditor.flip_h"), ed.t("imageeditor.flip_v"),
		ed.t("imageeditor.crop"), ed.t("imageeditor.resize"),
		ed.t("imageeditor.export_settings"), ed.t("imageeditor.undo"),
		ed.t("imageeditor.redo"), ed.t("imageeditor.save"),
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("expected toolbar control %q", label)
		}
	}
	// Status text is drawn as a single label; ensure it mentions dimensions and format.
	statusFound := false
	for _, txt := range tt.Texts() {
		if strings.Contains(txt, "8 × 12") && strings.Contains(txt, "PNG") {
			statusFound = true
			break
		}
	}
	if !statusFound {
		t.Fatalf("expected status with dimensions and format, texts=%v", tt.Texts())
	}

	// Overwrite save renders full resolution and clears dirty state.
	ed.startEditorSave(false)
	waitFor(t, func() bool { return !ed.editorSaving && ed.editorNotice != "" && ed.editorBaseFormat == "png" })
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(saved))
	if err != nil || cfg.Width != 8 || cfg.Height != 12 {
		t.Fatalf("expected rotated 8x12 png, got %+v err=%v", cfg, err)
	}
	if ed.editorModel.dirty() {
		t.Fatal("expected dirty state cleared after save")
	}

	// Save As modal defaults to <name>-edited.<ext> and switches session to the new file.
	ed.editorFormat = "jpeg"
	ed.openEditorSaveAs()
	if !ed.editorSaveAsOpen || ed.editorSaveAsName != "photo-edited.jpg" || ed.editorSaveAsDir != tmp {
		t.Fatalf("unexpected save-as defaults: open=%v name=%q dir=%q", ed.editorSaveAsOpen, ed.editorSaveAsName, ed.editorSaveAsDir)
	}
	tt.Frame()
	if _, ok := tt.Find(ed.t("imageeditor.save_as.title")); !ok {
		t.Fatal("expected save-as modal title")
	}
	ed.editorSaveAsName = "copy.jpg"
	ed.submitEditorSaveAs()
	waitFor(t, func() bool { return !ed.editorSaving && ed.editorInfo.Name == "copy.jpg" && !ed.editorSaveAsOpen })
	copyPath := filepath.Join(tmp, "copy.jpg")
	jpg, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	jcfg, err := jpeg.DecodeConfig(bytes.NewReader(jpg))
	if err != nil || jcfg.Width != 8 || jcfg.Height != 12 {
		t.Fatalf("expected 8x12 jpeg copy, got %+v err=%v", jcfg, err)
	}
	if ed.editorBaseFormat != "jpeg" || !strings.Contains(ed.WindowTitle(), "copy.jpg") {
		t.Fatalf("editor did not switch to copy: base=%s title=%q", ed.editorBaseFormat, ed.WindowTitle())
	}

	// Existing target requires a second confirmation click.
	takenPath := filepath.Join(tmp, "taken.png")
	writeEditorTestPNG(t, takenPath, 3, 3)
	ed.editorFormat = "png"
	ed.openEditorSaveAs()
	ed.editorSaveAsName = "taken.png"
	ed.submitEditorSaveAs()
	if !ed.editorSaveAsConfirm || ed.editorSaveAsErr == "" {
		t.Fatalf("expected overwrite confirmation state, confirm=%v err=%q", ed.editorSaveAsConfirm, ed.editorSaveAsErr)
	}
	ed.submitEditorSaveAs()
	waitFor(t, func() bool { return !ed.editorSaving && ed.editorInfo.Name == "taken.png" })
	newCfg, err := png.DecodeConfig(bytes.NewReader(mustReadEditor(t, takenPath)))
	if err != nil || newCfg.Width != 8 || newCfg.Height != 12 {
		t.Fatalf("expected overwritten taken.png 8x12, got %+v err=%v", newCfg, err)
	}

	// Save As name extension auto-corrects when format changes.
	ed.editorFormat = "webp"
	ed.openEditorSaveAs()
	ed.editorSaveAsName = "share.png"
	ed.replaceEditorSaveAsExt("webp")
	if ed.editorSaveAsName != "share.webp" {
		t.Fatalf("expected extension replaced, got %q", ed.editorSaveAsName)
	}
	ed.editorSaveAsOpen = false

	// Conflict detection and overwrite override.
	ed.editorFormat = "png"
	ed.editorBaseFormat = "png"
	ed.editorInfo.Name = "taken.png"
	ed.editorInfo.Path = takenPath
	ed.editorInfo.Dir = tmp
	_ = ed.editorSessionID // session path already switched by save-as
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(takenPath, append(mustReadEditor(t, takenPath), 0), 0o644); err != nil {
		t.Fatal(err)
	}
	ed.startEditorSave(false)
	waitFor(t, func() bool { return ed.editorConflictOpen && !ed.editorSaving })
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.conflict.overwrite")); err != nil {
		t.Fatalf("click conflict overwrite: %v", err)
	}
	waitFor(t, func() bool {
		return !ed.editorConflictOpen && !ed.editorSaving && ed.editorNotice == ed.t("imageeditor.saved")
	})

	// Close interception with unsaved changes.
	ed.editorCommand("flip-h")
	if !ed.editorModel.dirty() {
		t.Fatal("expected dirty state after flip")
	}
	e := &mygo.CloseEvent{}
	if !ed.HandleWindowClose(e) || !e.DefaultPrevented() || !ed.editorCloseConfirm {
		t.Fatalf("expected close to be intercepted, prevented=%v confirm=%v", e.DefaultPrevented(), ed.editorCloseConfirm)
	}
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.close.discard")); err != nil {
		t.Fatalf("click don't save: %v", err)
	}
	if !ed.editorForceClose {
		t.Fatal("expected force close after discarding changes")
	}

	// Export settings modal switches format and shows mismatch hint/disabled overwrite.
	ed.editorForceClose = false
	ed.editorModel.markSaved(ed.editorModel.snapshotOps())
	ed.editorFormat = "png"
	ed.editorBaseFormat = "png"
	ed.editorExportOpen = true
	tt.Frame()
	if _, ok := tt.Find(ed.t("imageeditor.export.title")); !ok {
		t.Fatal("expected export settings modal")
	}
	if err := tt.Click("WebP"); err != nil {
		t.Fatalf("select webp: %v", err)
	}
	if ed.editorFormat != "webp" {
		t.Fatalf("expected format webp, got %s", ed.editorFormat)
	}
	tt.Frame()
	if _, ok := tt.Find(ed.t("imageeditor.export.format_differs")); !ok {
		t.Fatal("expected format mismatch hint in export modal")
	}
}

func mustReadEditor(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSavedFileRefreshesOpenPreviewTab(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "refresh.png")
	writeEditorTestPNG(t, path, 4, 3)
	ent, ok := app.statEntryForPreview(provider.LocalHostID, path)
	if !ok {
		t.Fatal("stat refresh.png")
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatal("no preview tab")
	}
	if pt.nativeImage == nil || pt.nativeImage.status != nativeImageReady || pt.nativeImage.width != 4 || pt.nativeImage.height != 3 {
		t.Fatalf("expected ready native preview 4x3, got %+v", pt.nativeImage)
	}
	oldDoc := pt.nativeImage
	// Simulate an editor overwrite with different dimensions/bytes.
	info, err := app.eng.Preview.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.eng.Preview.SaveEditorImage(info.SessionID, []imageedit.Op{{Type: "resize", Width: 8, Height: 6}}, imageedit.ExportOptions{Format: "png"}, preview.ImageEditorSaveOptions{Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	app.eng.Preview.CloseImageEditor(info.SessionID)
	app.refreshPreviewTabsForSavedFile(provider.LocalHostID, path)
	if pt.nativeImage == oldDoc || pt.nativeImage == nil || pt.nativeImage.status != nativeImageReady {
		t.Fatalf("expected native image preview to reload after saved file refresh, got %+v", pt.nativeImage)
	}
	if pt.nativeImage.width != 8 || pt.nativeImage.height != 6 {
		t.Fatalf("refreshed native image dims = %dx%d, want 8x6", pt.nativeImage.width, pt.nativeImage.height)
	}
	if pt.Plan.Entry.Size == ent.Size {
		t.Fatal("expected preview entry size to update after save")
	}
}

func TestImageEditorWindowRendersNarrowChromeControls(t *testing.T) {
	_, ed, _, _, teardown := newTestEditorApp(t)
	defer teardown()
	for _, chrome := range []string{"windows", "linux"} {
		ed.SetChromePlatform(chrome)
		tt := ui.NewTester(ed.View, 1000, 680)
		tt.Frame()
		if _, ok := tt.Find(ed.t("imageeditor.save")); !ok {
			t.Fatalf("expected Save control to stay laid out with %s chrome", chrome)
		}
		if _, ok := tt.Find(ed.t("imageeditor.export_settings")); !ok {
			t.Fatalf("expected Export Settings control with %s chrome", chrome)
		}
	}
}

func TestImageEditorTopBarCentersGlassControls(t *testing.T) {
	_, ed, _, _, teardown := newTestEditorApp(t)
	defer teardown()
	ed.editorCommand("flip-h")
	ed.editorCommand("flip-v")
	ed.editorCommand("undo")
	if !ed.editorModel.canUndo() || !ed.editorModel.canRedo() || !ed.editorModel.dirty() {
		t.Fatalf("expected undo/redo+dirty state, got %+v", ed.editorModel)
	}
	tt := ui.NewTester(ed.View, 1100, 720)
	tt.Frame()
	// The editor top bar uses the same 29pt optical center as the main window
	// so native macOS traffic lights (Y=23) share the single center line.
	wantCenter := editorTopBarHeight / 2
	if editorTopBarHeight != 58 {
		t.Fatalf("editor top bar height = %v, want 58 to align with the 29pt traffic-light center", editorTopBarHeight)
	}
	labels := []string{
		ed.t("imageeditor.undo"),
		ed.t("imageeditor.redo"),
		ed.t("imageeditor.save"),
		ed.t("imageeditor.save_as"),
	}
	prevX := float32(-1)
	for _, label := range labels {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing editor top bar control %q", label)
		}
		centerY := rect.Y + rect.H/2
		if diff := centerY - wantCenter; diff < -0.75 || diff > 0.75 {
			t.Fatalf("%q centerY=%v want %v (rect=%+v)", label, centerY, wantCenter, rect)
		}
		if prevX >= 0 && rect.X <= prevX {
			t.Fatalf("%q should sit to the right of previous control: x=%v prev=%v", label, rect.X, prevX)
		}
		prevX = rect.X
	}
	// Left editing tools share the same center line.
	for _, label := range []string{ed.t("imageeditor.rotate_left"), ed.t("imageeditor.crop"), ed.t("imageeditor.export_settings")} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing left tool %q", label)
		}
		if centerY := rect.Y + rect.H/2; centerY < wantCenter-0.75 || centerY > wantCenter+0.75 {
			t.Fatalf("%q centerY=%v want %v (rect=%+v)", label, centerY, wantCenter, rect)
		}
	}
}
