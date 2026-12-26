package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func newNativeEditorTestApp(t *testing.T, w, h int, fill func(*image.NRGBA)) (*App, string, func()) {
	t.Helper()
	app, tmp, cleanup := newTestAppForPreview(t)
	path := filepath.Join(tmp, "native.png")
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if fill == nil {
		fill = func(img *image.NRGBA) {
			for y := 0; y < img.Rect.Dy(); y++ {
				for x := 0; x < img.Rect.Dx(); x++ {
					img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 9), B: 120, A: 255})
				}
			}
		}
	}
	fill(img)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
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
		ed.Close()
		cleanup()
		t.Fatalf("editor preview failed to load: %+v", ed.editorModel)
	}
	teardown := func() {
		ed.Close()
		cleanup()
	}
	return ed, path, teardown
}

func TestNativeEditorOpsHistoryAndSaveDirty(t *testing.T) {
	ed, _, teardown := newNativeEditorTestApp(t, 12, 8, nil)
	defer teardown()
	m := ed.editorModel
	if m.actualW != 12 || m.actualH != 8 || m.renderPreviewW != 12 || m.renderPreviewH != 8 || m.bitmap == nil {
		t.Fatalf("unexpected initial model: actual=%dx%d preview=%dx%d", m.actualW, m.actualH, m.renderPreviewW, m.renderPreviewH)
	}
	if m.dirty() || m.canUndo() || m.canRedo() {
		t.Fatal("fresh editor should be clean with empty history")
	}

	ed.editorCommand("rotate-right")
	if len(m.ops) != 1 || m.ops[0].Type != "rotate" || m.actualW != 8 || m.actualH != 12 || m.renderPreviewW != 8 || m.renderPreviewH != 12 {
		t.Fatalf("rotate-right state wrong: ops=%+v actual=%dx%d preview=%dx%d", m.ops, m.actualW, m.actualH, m.renderPreviewW, m.renderPreviewH)
	}
	if !m.dirty() || !m.canUndo() || m.canRedo() {
		t.Fatal("rotate-right dirty/history wrong")
	}
	ed.editorCommand("flip-h")
	ed.editorCommand("flip-v")
	if len(m.ops) != 3 || !m.canUndo() {
		t.Fatalf("expected 3 ops, got %+v", m.ops)
	}
	ed.editorCommand("undo")
	if len(m.ops) != 2 || !m.canRedo() {
		t.Fatalf("undo wrong: %+v", m.ops)
	}
	ed.editorCommand("redo")
	if len(m.ops) != 3 || m.canRedo() {
		t.Fatalf("redo wrong: %+v", m.ops)
	}

	// History is capped at 50 snapshots.
	for i := 0; i < editorHistoryLimit+10; i++ {
		ed.editorCommand("rotate-right")
	}
	if len(m.past) != editorHistoryLimit {
		t.Fatalf("past length = %d, want %d", len(m.past), editorHistoryLimit)
	}

	// Saving a snapshot clears dirty only when the ops still match.
	snap := m.snapshotOps()
	if !m.markSaved(snap) || m.dirty() {
		t.Fatal("markSaved should clear dirty")
	}
	ed.editorCommand("flip-h")
	if m.markSaved(snap) || !m.dirty() {
		t.Fatal("changes made during save must keep dirty")
	}
}

func TestNativeEditorCropWorkflow(t *testing.T) {
	ed, _, teardown := newNativeEditorTestApp(t, 12, 8, nil)
	defer teardown()
	m := ed.editorModel
	m.adoptViewport(600, 400, 1)

	ed.editorCommand("crop")
	if !m.cropActive || m.cropRect.W != 12 || m.cropRect.H != 8 || m.cropWText != "12" || m.cropHText != "8" {
		t.Fatalf("enter crop wrong: active=%v rect=%+v fields=%q/%q", m.cropActive, m.cropRect, m.cropWText, m.cropHText)
	}
	// No-op apply must not add an op or dirty the doc.
	m.applyCrop()
	if m.cropActive || len(m.ops) != 0 || m.dirty() || ed.editorToastKey != "imageeditor.crop.not_changed" {
		t.Fatalf("crop noop wrong: active=%v ops=%d dirty=%v toast=%q", m.cropActive, len(m.ops), m.dirty(), ed.editorToastKey)
	}

	// Aspect ratio preset fits the current box around its center.
	ed.editorCommand("crop")
	m.setCropRatio(1)
	if math.Abs(float64(m.cropRect.W-m.cropRect.H)) > 0.001 || m.cropRect.W != 8 || m.cropRect.X != 2 || m.cropRect.Y != 0 {
		t.Fatalf("1:1 ratio rect = %+v", m.cropRect)
	}
	if m.cropWText != "8" || m.cropHText != "8" {
		t.Fatalf("ratio fields = %q/%q", m.cropWText, m.cropHText)
	}
	if !m.cropRatioActive(1) || m.cropRatioActive(4.0/3.0) {
		t.Fatalf("ratio active flags wrong: ratio=%v", m.cropRatio)
	}

	// Drag the selected box to the right edge; it clamps at x=4.
	bx, by, bw, bh := m.cropBoxScreen()
	cx, cy := bx+bw/2, by+bh/2
	if !m.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, X: cx, Y: cy}) {
		t.Fatal("pointer down on crop box was not consumed")
	}
	if m.cropDragMode != "move" {
		t.Fatalf("expected move drag, got %q", m.cropDragMode)
	}
	s := m.displayScale()
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerMove, X: cx + s*10, Y: cy})
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerUp, X: cx + s*10, Y: cy})
	if m.cropRect.X != 4 || m.cropRect.W != 8 {
		t.Fatalf("moved rect = %+v, want x=4 w=8", m.cropRect)
	}
	m.applyCrop()
	if len(m.ops) != 1 || m.ops[0] != (imageedit.Op{Type: "crop", X: 4, Y: 0, W: 8, H: 8}) {
		t.Fatalf("crop op = %+v", m.ops)
	}
	if m.actualW != 8 || m.actualH != 8 || m.renderPreviewW != 8 || m.renderPreviewH != 8 {
		t.Fatalf("after crop dims actual=%dx%d preview=%dx%d", m.actualW, m.actualH, m.renderPreviewW, m.renderPreviewH)
	}

	// Free crop via typed dimensions and a corner handle drag.
	ed.editorCommand("undo")
	if m.actualW != 12 || m.actualH != 8 {
		t.Fatalf("undo crop dims = %dx%d", m.actualW, m.actualH)
	}
	ed.editorCommand("crop")
	m.cropWText = "6"
	m.cropHText = "4"
	m.cropFieldChanged("w")
	if m.cropRect.W != 6 || m.cropRect.H != 4 {
		t.Fatalf("typed crop rect = %+v", m.cropRect)
	}
	m.applyCrop()
	if m.actualW != 6 || m.actualH != 4 {
		t.Fatalf("typed crop dims = %dx%d", m.actualW, m.actualH)
	}

	// Corner handle drag on a fresh full crop.
	ed.editorCommand("undo")
	ed.editorCommand("crop")
	m.adoptViewport(600, 400, 1)
	bx, by, _, _ = m.cropBoxScreen()
	if !m.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, X: bx, Y: by}) || m.cropDragMode != "nw" {
		t.Fatalf("nw handle hit failed: mode=%q", m.cropDragMode)
	}
	s = m.displayScale()
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerMove, X: bx + s*2, Y: by + s})
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerUp, X: bx + s*2, Y: by + s})
	if m.cropRect.X != 2 || m.cropRect.Y != 1 || m.cropRect.W != 10 || m.cropRect.H != 7 {
		t.Fatalf("nw drag rect = %+v", m.cropRect)
	}
	m.cancelTool()
	if m.cropActive {
		t.Fatal("cancelTool should exit crop")
	}

	// Ratio-locked corner drag keeps the ratio.
	ed.editorCommand("crop")
	m.setCropRatio(1)
	bx, by, bw, bh = m.cropBoxScreen()
	seX, seY := bx+bw, by+bh
	if !m.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, X: seX, Y: seY}) || m.cropDragMode != "se" {
		t.Fatalf("se handle hit failed: mode=%q", m.cropDragMode)
	}
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerMove, X: seX - m.displayScale()*2, Y: seY - m.displayScale()})
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerUp, X: seX - m.displayScale()*2, Y: seY - m.displayScale()})
	if math.Abs(float64(m.cropRect.W-m.cropRect.H)) > 0.01 || m.cropRect.W >= 8 {
		t.Fatalf("ratio-locked drag rect = %+v", m.cropRect)
	}
	m.cancelTool()
}

func TestNativeEditorResizeWorkflow(t *testing.T) {
	ed, _, teardown := newNativeEditorTestApp(t, 12, 8, nil)
	defer teardown()
	m := ed.editorModel

	ed.editorCommand("resize")
	if !m.resizeOpen || m.resizeWText != "12" || m.resizeHText != "8" || m.resizePct != "100" || !m.resizeLock {
		t.Fatalf("enter resize wrong: %+v fields=%q/%q/%q", m.resizeOpen, m.resizeWText, m.resizeHText, m.resizePct)
	}
	m.resizeWText = "6"
	m.resizeFieldChanged("w")
	if m.resizeHText != "4" || m.resizePct != "50" {
		t.Fatalf("locked width link wrong: %q %q", m.resizeHText, m.resizePct)
	}
	m.resizePct = "25"
	m.resizeFieldChanged("pct")
	if m.resizeWText != "3" || m.resizeHText != "2" {
		t.Fatalf("pct link wrong: %q %q", m.resizeWText, m.resizeHText)
	}
	m.resizeLock = false
	m.resizeWText = "5"
	m.resizeFieldChanged("w")
	if m.resizeWText != "5" || m.resizeHText != "2" {
		t.Fatalf("unlocked width should not change height: %q %q", m.resizeWText, m.resizeHText)
	}
	m.applyResize()
	if m.resizeOpen || len(m.ops) != 1 || m.ops[0] != (imageedit.Op{Type: "resize", Width: 5, Height: 2}) {
		t.Fatalf("resize op wrong: open=%v ops=%+v", m.resizeOpen, m.ops)
	}
	if m.actualW != 5 || m.actualH != 2 || m.renderPreviewW != 5 || m.renderPreviewH != 2 {
		t.Fatalf("resize dims actual=%dx%d preview=%dx%d", m.actualW, m.actualH, m.renderPreviewW, m.renderPreviewH)
	}

	// Exceeding the pixel budget is rejected and keeps the panel open.
	ed.editorCommand("resize")
	m.resizeLock = false
	m.resizeWText = "20000"
	m.resizeHText = "20000"
	m.applyResize()
	if !m.resizeOpen || m.resizeErrKey != "imageeditor.resize.too_large" || len(m.ops) != 1 {
		t.Fatalf("oversize validation wrong: open=%v err=%q ops=%d", m.resizeOpen, m.resizeErrKey, len(m.ops))
	}
	// Same-size apply is a no-op.
	m.resizeWText = "5"
	m.resizeHText = "2"
	m.applyResize()
	if m.resizeOpen || len(m.ops) != 1 {
		t.Fatalf("same-size resize should be noop: open=%v ops=%d", m.resizeOpen, len(m.ops))
	}
	m.cancelTool()
}

func TestNativeEditorViewportZoomPan(t *testing.T) {
	ed, _, teardown := newNativeEditorTestApp(t, 100, 80, nil)
	defer teardown()
	m := ed.editorModel
	m.adoptViewport(600, 400, 1)
	if !m.fitMode || m.zoom != 1 || math.Abs(float64(m.fitScale-4.6)) > 0.001 {
		t.Fatalf("fit view wrong: mode=%v zoom=%v fitScale=%v", m.fitMode, m.zoom, m.fitScale)
	}
	if math.Abs(float64(m.panX-(600-100*4.6)/2)) > 0.01 || math.Abs(float64(m.panY-(400-80*4.6)/2)) > 0.01 {
		t.Fatalf("fit pan wrong: %v,%v", m.panX, m.panY)
	}
	m.zoomByCenter(2)
	if m.zoom != 2 || m.fitMode {
		t.Fatalf("zoomByCenter wrong: zoom=%v fit=%v", m.zoom, m.fitMode)
	}
	m.zoomActual()
	if math.Abs(float64(m.displayScale())-1) > 0.001 || m.fitMode {
		t.Fatalf("actual size wrong: displayScale=%v zoom=%v", m.displayScale(), m.zoom)
	}
	// Wheel zoom (trackpad precise) and Ctrl/Cmd finer zoom.
	before := m.zoom
	m.canvasInput(ui.InputEvent{Kind: ui.InputScroll, Precise: true, DY: -10, X: 300, Y: 200})
	if m.zoom <= before {
		t.Fatalf("wheel zoom in failed: %v -> %v", before, m.zoom)
	}
	if got, want := float64(m.zoom), float64(before)*math.Exp(0.04); math.Abs(got-want) > 1e-4 {
		t.Fatalf("precise wheel factor: got %v want %v", got, want)
	}
	before = m.zoom
	m.canvasInput(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Cmd, Precise: true, DY: 10, X: 300, Y: 200})
	if got, want := float64(m.zoom), float64(before)*math.Exp(-0.1); math.Abs(got-want) > 1e-4 {
		t.Fatalf("cmd wheel factor: got %v want %v", got, want)
	}
	// Drag pan then double click to refit.
	m.zoomByCenter(4)
	px, py := m.panX, m.panY
	if !m.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, X: 300, Y: 200}) || !m.dragging {
		t.Fatal("pan drag did not start")
	}
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerMove, X: 330, Y: 210})
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerUp, X: 330, Y: 210})
	if m.panX == px && m.panY == py {
		t.Fatal("pan drag did not move viewport")
	}
	m.canvasInput(ui.InputEvent{Kind: ui.InputPointerDown, Clicks: 2, X: 300, Y: 200})
	if !m.fitMode || m.zoom != 1 {
		t.Fatalf("double click should fit: zoom=%v fit=%v", m.zoom, m.fitMode)
	}
	// Window resize keeps fit mode fitted.
	m.adoptViewport(300, 150, 2)
	if !m.fitMode || math.Abs(float64(m.fitScale-0.92*min(300.0/100.0, 150.0/80.0))) > 0.001 {
		t.Fatalf("adoptViewport fit wrong: fitScale=%v", m.fitScale)
	}
}

func TestNativeEditorRenderedPanelsAndTransparentCanvas(t *testing.T) {
	ed, _, teardown := newNativeEditorTestApp(t, 10, 6, func(img *image.NRGBA) {
		for y := 0; y < 6; y++ {
			for x := 0; x < 10; x++ {
				a := uint8(0)
				if x >= 5 {
					a = 255
				}
				img.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: a})
			}
		}
	})
	defer teardown()
	m := ed.editorModel
	if !m.info.HasAlpha {
		t.Fatal("expected alpha info for transparent test image")
	}
	tt := ui.NewTester(ed.View, 900, 640)
	tt.Frame()

	// Crop panel opens from the native toolbar; ratio pill and Apply work.
	if err := tt.Click(ed.t("imageeditor.crop")); err != nil {
		t.Fatalf("click crop: %v", err)
	}
	if !m.cropActive {
		t.Fatal("crop tool did not open")
	}
	tt.Frame()
	for _, key := range []string{"imageeditor.crop.free", "imageeditor.crop.original", "imageeditor.crop.apply", "imageeditor.crop.cancel"} {
		if _, ok := tt.Find(ed.t(key)); !ok {
			t.Fatalf("crop panel missing %q", key)
		}
	}
	if err := tt.Click("4:3"); err != nil {
		t.Fatalf("click 4:3 ratio: %v", err)
	}
	if math.Abs(float64(m.cropRect.W/m.cropRect.H-4.0/3.0)) > 0.01 {
		t.Fatalf("4:3 panel click rect = %+v", m.cropRect)
	}
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.crop.apply")); err != nil {
		t.Fatalf("click crop apply: %v", err)
	}
	if m.cropActive || len(m.ops) != 1 || m.ops[0] != (imageedit.Op{Type: "crop", X: 1, Y: 0, W: 8, H: 6}) || m.actualW != 8 || m.actualH != 6 {
		t.Fatalf("panel crop apply failed: active=%v ops=%+v dims=%dx%d", m.cropActive, m.ops, m.actualW, m.actualH)
	}

	// Resize panel opens, shows validation, and applies.
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.resize")); err != nil {
		t.Fatalf("click resize: %v", err)
	}
	tt.Frame()
	for _, key := range []string{"imageeditor.resize.lock_ratio", "imageeditor.resize.apply", "imageeditor.resize.cancel"} {
		if _, ok := tt.Find(ed.t(key)); !ok {
			t.Fatalf("resize panel missing %q", key)
		}
	}
	// Type into the width field; the bound model and locked height sync.
	if err := tt.Click(ed.t("imageeditor.field.width")); err != nil {
		t.Fatalf("click resize width field: %v", err)
	}
	tt.Command("selectAll")
	tt.Type("6")
	tt.Frame()
	if m.resizeWText != "6" || m.resizeHText != "5" || m.resizePct != "75" {
		t.Fatalf("typed width link wrong: %q %q %q", m.resizeWText, m.resizeHText, m.resizePct)
	}
	m.resizeLock = false
	m.resizeWText = "20000"
	m.resizeHText = "20000"
	m.applyResize()
	tt.Frame()
	if _, ok := tt.Find(ed.t("imageeditor.resize.too_large")); !ok {
		t.Fatal("expected oversize error text in resize panel")
	}
	m.resizeWText = "3"
	m.resizeHText = "2"
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.resize.apply")); err != nil {
		t.Fatalf("click resize apply: %v", err)
	}
	if m.resizeOpen || len(m.ops) != 2 || m.ops[1] != (imageedit.Op{Type: "resize", Width: 3, Height: 2}) {
		t.Fatalf("panel resize apply failed: open=%v ops=%+v", m.resizeOpen, m.ops)
	}

	// Zoom controls remain clickable and update the viewport.
	tt.Frame()
	if err := tt.Click(ed.t("imageeditor.toolbar.zoom_in")); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	if m.zoom <= 1 {
		t.Fatalf("zoom in control did not zoom: %v", m.zoom)
	}
}
