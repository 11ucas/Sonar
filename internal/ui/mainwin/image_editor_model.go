package mainwin

import (
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/egoist/mygo/ui"
)

const (
	editorHistoryLimit   = 50
	editorFitPadding     = 0.92
	editorMinZoom        = 0.08
	editorMaxZoom        = 32
	editorPanMargin      = 60
	editorCropHandleSize = 5
	editorCropHitPad     = 6
)

// imageEditorHooks connects the pure editor model to the native window.
type imageEditorHooks struct {
	invalidate       func()
	scheduleEstimate func()
	renderOps        func(gen uint64, ops []imageedit.Op, actualW, actualH int)
	toast            func(key string)
}

type editorCropRect struct {
	X, Y, W, H float32
}

// imageEditorModel is the native editor document: operations and history,
// viewport transform, crop/resize tool state, and the rendered preview bitmap.
type imageEditorModel struct {
	info  preview.ImageEditorInfo
	hooks imageEditorHooks

	// Source proxy and rendered preview bitmap.
	proxy          *image.NRGBA
	proxyScale     float64
	baseBitmap     *ui.Bitmap
	bitmap         *ui.Bitmap
	ready          bool
	loadErr        string
	renderGen      uint64
	rendering      bool
	renderPreviewW int
	renderPreviewH int
	renderActualW  int
	renderActualH  int
	renderScale    float64

	// Logical full-resolution dimensions after the current ops.
	actualW int
	actualH int

	// Non-destructive operations and undo/redo history.
	ops      []imageedit.Op
	past     [][]imageedit.Op
	future   [][]imageedit.Op
	savedOps []imageedit.Op
	busy     bool

	// Viewport state (preview pixels -> DIP).
	viewW, viewH float32
	viewDPR      float32
	fitMode      bool
	fitScale     float32
	zoom         float32
	panX, panY   float32

	// Pointer pan drag.
	focusRequested bool
	dragging       bool
	dragStartX     float32
	dragStartY     float32
	dragStartPan   float32
	dragStartPanY  float32

	// Crop tool state (cropRect is in preview pixels).
	cropActive   bool
	cropRect     editorCropRect
	cropRatio    float32
	cropDragMode string
	cropDragX    float32
	cropDragY    float32
	cropDragRect editorCropRect
	cropWText    string
	cropHText    string
	hoverMode    string

	// Resize tool state.
	resizeOpen   bool
	resizeWText  string
	resizeHText  string
	resizePct    string
	resizeLock   bool
	resizeErrKey string
}

func newImageEditorModel(info preview.ImageEditorInfo, hooks imageEditorHooks) *imageEditorModel {
	m := &imageEditorModel{
		info:       info,
		hooks:      hooks,
		ops:        []imageedit.Op{},
		savedOps:   []imageedit.Op{},
		actualW:    info.Width,
		actualH:    info.Height,
		zoom:       1,
		fitMode:    true,
		resizeLock: true,
	}
	m.renderScale = m.fallbackRenderScale()
	return m
}

func cloneEditorOps(ops []imageedit.Op) []imageedit.Op {
	if len(ops) == 0 {
		return []imageedit.Op{}
	}
	return append([]imageedit.Op(nil), ops...)
}

func editorOpsEqual(a, b []imageedit.Op) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *imageEditorModel) invalidate() {
	if m != nil && m.hooks.invalidate != nil {
		m.hooks.invalidate()
	}
}

func (m *imageEditorModel) scheduleEstimate() {
	if m != nil && m.hooks.scheduleEstimate != nil {
		m.hooks.scheduleEstimate()
	}
}

func (m *imageEditorModel) showToast(key string) {
	if m != nil && m.hooks.toast != nil {
		m.hooks.toast(key)
	}
}

func (m *imageEditorModel) snapshotOps() []imageedit.Op {
	if m == nil {
		return nil
	}
	return cloneEditorOps(m.ops)
}

func (m *imageEditorModel) dirty() bool {
	if m == nil {
		return false
	}
	return !editorOpsEqual(m.ops, m.savedOps)
}

func (m *imageEditorModel) canUndo() bool { return m != nil && len(m.past) > 0 }
func (m *imageEditorModel) canRedo() bool { return m != nil && len(m.future) > 0 }

func (m *imageEditorModel) commandAllowed() bool {
	return m != nil && m.ready && !m.busy
}

func (m *imageEditorModel) setBusy(busy bool) {
	if m != nil {
		m.busy = busy
	}
}

func (m *imageEditorModel) fallbackRenderScale() float64 {
	if m == nil {
		return 1
	}
	if m.renderActualW > 0 && m.renderPreviewW > 0 {
		return float64(m.renderPreviewW) / float64(m.renderActualW)
	}
	if m.actualW > 0 && m.proxy != nil {
		return float64(m.proxy.Rect.Dx()) / float64(m.actualW)
	}
	return 1
}

func (m *imageEditorModel) installSource(proxy *image.NRGBA, scale float64, bm *ui.Bitmap) {
	if m == nil || proxy == nil || bm == nil {
		return
	}
	if scale <= 0 && m.info.Width > 0 {
		scale = float64(proxy.Rect.Dx()) / float64(m.info.Width)
	}
	m.proxy = proxy
	m.proxyScale = scale
	m.baseBitmap = bm
	m.bitmap = bm
	m.renderPreviewW, m.renderPreviewH = proxy.Rect.Dx(), proxy.Rect.Dy()
	m.renderActualW, m.renderActualH = m.info.Width, m.info.Height
	m.actualW, m.actualH = m.info.Width, m.info.Height
	m.renderScale = m.fallbackRenderScale()
	m.ready = true
	m.loadErr = ""
	m.fitMode = true
	m.zoom = 1
	m.fitScale = m.computeFitScale()
	m.fitViewInternal()
	m.invalidate()
	m.scheduleEstimate()
}

func (m *imageEditorModel) setLoadError(err error) {
	if m == nil {
		return
	}
	if err == nil {
		m.loadErr = ""
	} else {
		m.loadErr = err.Error()
	}
	m.ready = false
	m.invalidate()
}

func (m *imageEditorModel) renderedCurrent() bool {
	return m != nil && m.renderPreviewW > 0 && m.renderPreviewH > 0 &&
		m.renderActualW == m.actualW && m.renderActualH == m.actualH
}

func (m *imageEditorModel) afterOpsChanged() {
	if m == nil {
		return
	}
	w, h, err := imageedit.ApplyDimensions(m.info.Width, m.info.Height, m.ops)
	if err == nil {
		m.actualW, m.actualH = w, h
	}
	m.renderGen++
	gen := m.renderGen
	m.rendering = true
	m.scheduleEstimate()
	if m.hooks.renderOps != nil {
		m.hooks.renderOps(gen, cloneEditorOps(m.ops), m.actualW, m.actualH)
	}
	m.invalidate()
}

// applyPreviewResult installs a rendered preview bitmap when its generation
// is still current. The render worker calls this on the UI thread.
func (m *imageEditorModel) applyPreviewResult(gen uint64, bm *ui.Bitmap, previewW, previewH, actualW, actualH int) bool {
	if m == nil || gen != m.renderGen {
		return false
	}
	m.rendering = false
	if bm == nil || previewW <= 0 || previewH <= 0 || actualW <= 0 || actualH <= 0 {
		m.invalidate()
		return false
	}
	m.bitmap = bm
	m.renderPreviewW, m.renderPreviewH = previewW, previewH
	m.renderActualW, m.renderActualH = actualW, actualH
	m.renderScale = float64(previewW) / float64(actualW)
	if m.cropActive {
		m.initCropRect()
	}
	if m.viewW > 0 && m.viewH > 0 {
		if m.fitMode || m.zoom == 1 {
			m.fitViewInternal()
		} else {
			m.fitScale = m.computeFitScale()
			m.clampPan()
		}
	}
	m.invalidate()
	return true
}

func (m *imageEditorModel) applyRenderFailure(gen uint64) {
	if m == nil || gen != m.renderGen {
		return
	}
	m.rendering = false
	m.invalidate()
}

func (m *imageEditorModel) markSaved(saved []imageedit.Op) bool {
	if m == nil {
		return false
	}
	m.savedOps = cloneEditorOps(saved)
	m.invalidate()
	return !m.dirty()
}

// ---- Operations and history ----

func (m *imageEditorModel) pushOp(op imageedit.Op) {
	if m == nil {
		return
	}
	m.clearCrop()
	m.clearResize()
	next := append(cloneEditorOps(m.ops), op)
	if _, _, err := imageedit.ApplyDimensions(m.info.Width, m.info.Height, next); err != nil {
		m.invalidate()
		return
	}
	m.past = append(m.past, cloneEditorOps(m.ops))
	if len(m.past) > editorHistoryLimit {
		m.past = m.past[len(m.past)-editorHistoryLimit:]
	}
	m.ops = next
	m.future = nil
	m.afterOpsChanged()
}

func (m *imageEditorModel) rotateLeft() {
	if !m.commandAllowed() {
		return
	}
	m.pushOp(imageedit.Op{Type: "rotate", Degrees: 270})
}

func (m *imageEditorModel) rotateRight() {
	if !m.commandAllowed() {
		return
	}
	m.pushOp(imageedit.Op{Type: "rotate", Degrees: 90})
}

func (m *imageEditorModel) flipH() {
	if !m.commandAllowed() {
		return
	}
	m.pushOp(imageedit.Op{Type: "flip", Axis: "h"})
}

func (m *imageEditorModel) flipV() {
	if !m.commandAllowed() {
		return
	}
	m.pushOp(imageedit.Op{Type: "flip", Axis: "v"})
}

func (m *imageEditorModel) undo() {
	if !m.commandAllowed() || len(m.past) == 0 {
		return
	}
	m.clearCrop()
	m.clearResize()
	m.future = append([][]imageedit.Op{cloneEditorOps(m.ops)}, m.future...)
	m.ops = m.past[len(m.past)-1]
	m.past = m.past[:len(m.past)-1]
	m.afterOpsChanged()
}

func (m *imageEditorModel) redo() {
	if !m.commandAllowed() || len(m.future) == 0 {
		return
	}
	m.clearCrop()
	m.clearResize()
	m.past = append(m.past, cloneEditorOps(m.ops))
	if len(m.past) > editorHistoryLimit {
		m.past = m.past[len(m.past)-editorHistoryLimit:]
	}
	m.ops = m.future[0]
	m.future = m.future[1:]
	m.afterOpsChanged()
}

func (m *imageEditorModel) cancelTool() {
	if m == nil {
		return
	}
	changed := false
	if m.cropActive {
		m.clearCrop()
		changed = true
	}
	if m.resizeOpen {
		m.clearResize()
		changed = true
	}
	if changed {
		m.invalidate()
		m.scheduleEstimate()
	}
}

// ---- Crop tool ----

func (m *imageEditorModel) clearCrop() {
	m.cropActive = false
	m.cropRatio = 0
	m.cropDragMode = ""
	m.hoverMode = ""
}

func (m *imageEditorModel) enterCrop() {
	m.clearResize()
	m.cropActive = true
	m.cropDragMode = ""
	m.hoverMode = ""
	m.initCropRect()
	m.invalidate()
	m.scheduleEstimate()
}

func (m *imageEditorModel) toggleCrop() {
	if !m.commandAllowed() {
		return
	}
	if m.cropActive {
		m.clearCrop()
		m.invalidate()
		m.scheduleEstimate()
		return
	}
	if m.rendering || !m.renderedCurrent() || m.bitmap == nil {
		return
	}
	m.enterCrop()
}

func (m *imageEditorModel) cropActualScale() (sx, sy float32) {
	sx, sy = 1, 1
	if m.renderPreviewW > 0 {
		sx = float32(m.renderActualW) / float32(m.renderPreviewW)
	}
	if m.renderPreviewH > 0 {
		sy = float32(m.renderActualH) / float32(m.renderPreviewH)
	}
	return sx, sy
}

func (m *imageEditorModel) initCropRect() {
	if !m.cropActive {
		return
	}
	m.cropRect = editorCropRect{X: 0, Y: 0, W: float32(m.renderPreviewW), H: float32(m.renderPreviewH)}
	m.cropRatio = 0
	m.syncCropTexts("")
}

func (m *imageEditorModel) syncCropTexts(skip string) {
	sx, sy := m.cropActualScale()
	if skip != "w" {
		m.cropWText = strconv.Itoa(max(1, int(math.Round(float64(m.cropRect.W*sx)))))
	}
	if skip != "h" {
		m.cropHText = strconv.Itoa(max(1, int(math.Round(float64(m.cropRect.H*sy)))))
	}
}

func parseEditorFloat(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func (m *imageEditorModel) setCropRatio(ratio float32) {
	if !m.cropActive {
		return
	}
	if ratio < 0 {
		ratio = 0
	}
	m.cropRatio = ratio
	if ratio > 0 {
		prevW, prevH := float32(m.renderPreviewW), float32(m.renderPreviewH)
		w, h := m.cropRect.W, m.cropRect.W/ratio
		if h > prevH {
			h = prevH
			w = h * ratio
		}
		if w > prevW {
			w = prevW
			h = w / ratio
		}
		cx := m.cropRect.X + m.cropRect.W/2
		cy := m.cropRect.Y + m.cropRect.H/2
		m.cropRect.W = max(1, w)
		m.cropRect.H = max(1, h)
		m.cropRect.X = min(prevW-m.cropRect.W, max(0, cx-w/2))
		m.cropRect.Y = min(prevH-m.cropRect.H, max(0, cy-h/2))
	}
	m.syncCropTexts("")
	m.invalidate()
}

func (m *imageEditorModel) cropRatioActive(ratio float32) bool {
	if m.cropRatio <= 0 {
		return false
	}
	if ratio <= 0 {
		return false
	}
	return math.Abs(float64(m.cropRatio-ratio)) < 0.0001
}

func (m *imageEditorModel) cropFieldChanged(field string) {
	if !m.cropActive {
		return
	}
	sx, sy := m.cropActualScale()
	actualW, actualH := float32(m.renderActualW), float32(m.renderActualH)
	w := float32(math.Round(parseEditorFloat(m.cropWText)))
	h := float32(math.Round(parseEditorFloat(m.cropHText)))
	maxW := actualW - float32(math.Round(float64(m.cropRect.X*sx)))
	maxH := actualH - float32(math.Round(float64(m.cropRect.Y*sy)))
	w = max(1, min(maxW, w))
	h = max(1, min(maxH, h))
	if m.cropRatio > 0 {
		if field == "w" {
			h = max(1, float32(math.Round(float64(w/m.cropRatio))))
		} else {
			w = max(1, float32(math.Round(float64(h*m.cropRatio))))
		}
	}
	prevW, prevH := float32(m.renderPreviewW), float32(m.renderPreviewH)
	m.cropRect.W = max(1, min(prevW-m.cropRect.X, float32(math.Round(float64(w/sx)))))
	m.cropRect.H = max(1, min(prevH-m.cropRect.Y, float32(math.Round(float64(h/sy)))))
	m.syncCropTexts(field)
	m.invalidate()
}

func (m *imageEditorModel) applyCrop() {
	if !m.cropActive {
		return
	}
	sx, sy := m.cropActualScale()
	actualW, actualH := m.renderActualW, m.renderActualH
	x := int(math.Round(float64(m.cropRect.X * sx)))
	y := int(math.Round(float64(m.cropRect.Y * sy)))
	w := int(math.Round(float64(m.cropRect.W * sx)))
	h := int(math.Round(float64(m.cropRect.H * sy)))
	x = min(max(0, x), max(0, actualW-1))
	y = min(max(0, y), max(0, actualH-1))
	w = max(1, min(actualW-x, w))
	h = max(1, min(actualH-y, h))
	if x == 0 && y == 0 && w == actualW && h == actualH {
		m.clearCrop()
		m.invalidate()
		m.scheduleEstimate()
		m.showToast("imageeditor.crop.not_changed")
		return
	}
	m.clearCrop()
	m.pushOp(imageedit.Op{Type: "crop", X: x, Y: y, W: w, H: h})
}

// cropHandleNames returns the visible crop handles in hit-test priority.
func (m *imageEditorModel) cropHandleNames() []string {
	if m.cropRatio > 0 {
		return []string{"nw", "ne", "se", "sw"}
	}
	return []string{"nw", "ne", "se", "sw", "n", "e", "s", "w"}
}

func (m *imageEditorModel) cropBoxScreen() (x, y, w, h float32) {
	s := m.displayScale()
	return m.panX + m.cropRect.X*s, m.panY + m.cropRect.Y*s, m.cropRect.W * s, m.cropRect.H * s
}

func (m *imageEditorModel) cropHandleCenter(name string, bx, by, bw, bh float32) (float32, float32) {
	x, y := bx, by
	if name == "n" || name == "s" {
		x = bx + bw/2
	}
	if name == "ne" || name == "e" || name == "se" {
		x = bx + bw
	}
	if name == "e" || name == "w" {
		y = by + bh/2
	}
	if name == "s" || name == "se" || name == "sw" {
		y = by + bh
	}
	return x, y
}

func (m *imageEditorModel) cropHitMode(px, py float32) string {
	bx, by, bw, bh := m.cropBoxScreen()
	pad := float32(editorCropHandleSize + editorCropHitPad)
	for _, name := range m.cropHandleNames() {
		hx, hy := m.cropHandleCenter(name, bx, by, bw, bh)
		if absF32(px-hx) <= pad && absF32(py-hy) <= pad {
			return name
		}
	}
	if px >= bx && px <= bx+bw && py >= by && py <= by+bh {
		return "move"
	}
	return ""
}

func (m *imageEditorModel) cropDragTo(px, py float32) {
	s := m.displayScale()
	if s <= 0 {
		s = 1
	}
	dx := (px - m.cropDragX) / s
	dy := (py - m.cropDragY) / s
	orig := m.cropDragRect
	prevW, prevH := float32(m.renderPreviewW), float32(m.renderPreviewH)
	mode := m.cropDragMode
	if mode == "move" {
		m.cropRect = editorCropRect{
			X: min(prevW-orig.W, max(0, orig.X+dx)),
			Y: min(prevH-orig.H, max(0, orig.Y+dy)),
			W: orig.W, H: orig.H,
		}
		m.syncCropTexts("")
		return
	}
	if m.cropRatio > 0 {
		anchorLeft := strings.Contains(mode, "e")
		anchorTop := strings.Contains(mode, "s")
		ax := orig.X
		if !anchorLeft {
			ax = orig.X + orig.W
		}
		ay := orig.Y
		if !anchorTop {
			ay = orig.Y + orig.H
		}
		pxr := orig.X + orig.W/2
		if strings.Contains(mode, "w") {
			pxr = orig.X + dx
		} else if strings.Contains(mode, "e") {
			pxr = orig.X + orig.W + dx
		}
		pyr := orig.Y + orig.H/2
		if strings.Contains(mode, "n") {
			pyr = orig.Y + dy
		} else if strings.Contains(mode, "s") {
			pyr = orig.Y + orig.H + dy
		}
		rawW := absF32(pxr - ax)
		rawH := absF32(pyr - ay)
		w := max(rawW, rawH*m.cropRatio)
		if !(w > 0) {
			w = 1
		}
		h := w / m.cropRatio
		maxW := ax
		if anchorLeft {
			maxW = prevW - ax
		}
		maxH := ay
		if anchorTop {
			maxH = prevH - ay
		}
		limitW := min(maxW, maxH*m.cropRatio)
		if w > limitW {
			w = max(1, limitW)
			h = w / m.cropRatio
		}
		if h > maxH {
			h = max(1, maxH)
			w = h * m.cropRatio
		}
		x := ax - w
		if anchorLeft {
			x = ax
		}
		y := ay - h
		if anchorTop {
			y = ay
		}
		x = max(0, min(prevW-w, x))
		y = max(0, min(prevH-h, y))
		m.cropRect = editorCropRect{X: x, Y: y, W: w, H: h}
		m.syncCropTexts("")
		return
	}
	left, top, right, bottom := orig.X, orig.Y, orig.X+orig.W, orig.Y+orig.H
	if strings.Contains(mode, "w") {
		left = min(right-1, max(0, orig.X+dx))
	}
	if strings.Contains(mode, "e") {
		right = max(left+1, min(prevW, orig.X+orig.W+dx))
	}
	if strings.Contains(mode, "n") {
		top = min(bottom-1, max(0, orig.Y+dy))
	}
	if strings.Contains(mode, "s") {
		bottom = max(top+1, min(prevH, orig.Y+orig.H+dy))
	}
	m.cropRect = editorCropRect{X: left, Y: top, W: max(1, right-left), H: max(1, bottom-top)}
	m.syncCropTexts("")
}

// ---- Resize tool ----

func (m *imageEditorModel) clearResize() {
	m.resizeOpen = false
	m.resizeErrKey = ""
}

func (m *imageEditorModel) enterResize() {
	m.clearCrop()
	m.resizeOpen = true
	m.resizeWText = strconv.Itoa(max(1, m.actualW))
	m.resizeHText = strconv.Itoa(max(1, m.actualH))
	m.resizePct = "100"
	m.resizeLock = true
	m.resizeErrKey = ""
	m.invalidate()
	m.scheduleEstimate()
}

func (m *imageEditorModel) toggleResize() {
	if !m.commandAllowed() {
		return
	}
	if m.resizeOpen {
		m.clearResize()
		m.invalidate()
		m.scheduleEstimate()
		return
	}
	m.enterResize()
}

func formatEditorPct(v float64) string {
	v = math.Round(v*10) / 10
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func (m *imageEditorModel) resizeDimValue(text string) int {
	v := math.Round(parseEditorFloat(text))
	if v < 1 {
		v = 1
	}
	if v > 1e9 {
		v = 1e9
	}
	return int(v)
}

func (m *imageEditorModel) resizeFieldChanged(field string) {
	aw, ah := m.actualW, m.actualH
	if aw <= 0 || ah <= 0 {
		return
	}
	switch field {
	case "w":
		w := m.resizeDimValue(m.resizeWText)
		if m.resizeLock {
			h := max(1, int(math.Round(float64(w)*float64(ah)/float64(aw))))
			m.resizeHText = strconv.Itoa(h)
			m.resizePct = formatEditorPct(float64(w) / float64(aw) * 100)
		}
	case "h":
		h := m.resizeDimValue(m.resizeHText)
		if m.resizeLock {
			w := max(1, int(math.Round(float64(h)*float64(aw)/float64(ah))))
			m.resizeWText = strconv.Itoa(w)
			m.resizePct = formatEditorPct(float64(h) / float64(ah) * 100)
		}
	case "pct":
		p := parseEditorFloat(m.resizePct)
		w := max(1, int(math.Round(float64(aw)*p/100)))
		h := max(1, int(math.Round(float64(ah)*p/100)))
		m.resizeWText = strconv.Itoa(w)
		m.resizeHText = strconv.Itoa(h)
	}
	m.invalidate()
}

func (m *imageEditorModel) applyResize() {
	if !m.resizeOpen {
		return
	}
	w := m.resizeDimValue(m.resizeWText)
	h := m.resizeDimValue(m.resizeHText)
	maxPixels := m.info.MaxPixels
	if maxPixels <= 0 {
		maxPixels = imageedit.MaxPixels
	}
	maxSide := m.info.MaxSide
	if maxSide <= 0 {
		maxSide = imageedit.MaxSide
	}
	if w <= 0 || h <= 0 {
		m.resizeErrKey = "imageeditor.resize.invalid"
		m.invalidate()
		return
	}
	if w > maxSide || h > maxSide || int64(w)*int64(h) > int64(maxPixels) {
		m.resizeErrKey = "imageeditor.resize.too_large"
		m.invalidate()
		return
	}
	m.clearResize()
	if w == m.actualW && h == m.actualH {
		m.invalidate()
		m.scheduleEstimate()
		return
	}
	m.pushOp(imageedit.Op{Type: "resize", Width: w, Height: h})
}

// ---- Viewport ----

func (m *imageEditorModel) computeFitScale() float32 {
	if m.renderPreviewW <= 0 || m.renderPreviewH <= 0 || m.viewW <= 0 || m.viewH <= 0 {
		return 1
	}
	return min(m.viewW/float32(m.renderPreviewW), m.viewH/float32(m.renderPreviewH)) * editorFitPadding
}

func (m *imageEditorModel) displayScale() float32 {
	return m.fitScale * m.zoom
}

func (m *imageEditorModel) pannable() bool {
	if m.viewW <= 0 || m.viewH <= 0 || m.displayScale() <= 0 {
		return false
	}
	s := m.displayScale()
	return float32(m.renderPreviewW)*s > m.viewW+0.5 || float32(m.renderPreviewH)*s > m.viewH+0.5
}

func (m *imageEditorModel) fitViewInternal() {
	m.fitScale = m.computeFitScale()
	m.zoom = 1
	m.fitMode = true
	s := m.displayScale()
	m.panX = (m.viewW - float32(m.renderPreviewW)*s) / 2
	m.panY = (m.viewH - float32(m.renderPreviewH)*s) / 2
}

func (m *imageEditorModel) fitView() {
	if m == nil || !m.ready {
		return
	}
	m.fitViewInternal()
	m.invalidate()
}

func (m *imageEditorModel) zoomAt(factor, cx, cy float32) {
	if m == nil || !m.ready || factor <= 0 {
		return
	}
	oldZoom := m.zoom
	next := min(max(oldZoom*factor, editorMinZoom), editorMaxZoom)
	if next == oldZoom {
		return
	}
	m.fitScale = m.computeFitScale()
	oldScale := m.fitScale * oldZoom
	newScale := m.fitScale * next
	if oldScale <= 0 {
		return
	}
	px := (cx - m.panX) / oldScale
	py := (cy - m.panY) / oldScale
	m.panX = cx - px*newScale
	m.panY = cy - py*newScale
	m.zoom = next
	if !(next <= 1.001 && absF32(oldZoom-1) < 0.0001) {
		m.fitMode = false
	}
	m.invalidate()
}

func (m *imageEditorModel) zoomByCenter(factor float32) {
	m.zoomAt(factor, m.viewW/2, m.viewH/2)
}

func (m *imageEditorModel) zoomActual() {
	if m == nil || !m.ready {
		return
	}
	m.fitScale = m.computeFitScale()
	s := m.displayScale()
	if s <= 0 {
		return
	}
	rs := float32(m.renderScale)
	if rs <= 0 {
		rs = 1
	}
	target := (1 / rs) / m.fitScale
	m.zoom = min(editorMaxZoom, max(editorMinZoom, target))
	m.fitMode = false
	s = m.displayScale()
	m.panX = (m.viewW - float32(m.renderPreviewW)*s) / 2
	m.panY = (m.viewH - float32(m.renderPreviewH)*s) / 2
	m.invalidate()
}

func (m *imageEditorModel) clampPan() {
	if m.viewW <= 0 || m.viewH <= 0 || m.displayScale() <= 0 {
		return
	}
	s := m.displayScale()
	w := float32(m.renderPreviewW) * s
	h := float32(m.renderPreviewH) * s
	if w <= m.viewW {
		m.panX = (m.viewW - w) / 2
	} else {
		m.panX = min(editorPanMargin, max(m.viewW-w-editorPanMargin, m.panX))
	}
	if h <= m.viewH {
		m.panY = (m.viewH - h) / 2
	} else {
		m.panY = min(editorPanMargin, max(m.viewH-h-editorPanMargin, m.panY))
	}
}

func (m *imageEditorModel) adoptViewport(w, h, dpr float32) {
	if w <= 0 || h <= 0 {
		return
	}
	if w == m.viewW && h == m.viewH && dpr == m.viewDPR {
		return
	}
	m.viewW, m.viewH, m.viewDPR = w, h, dpr
	if !m.ready || m.renderPreviewW <= 0 {
		return
	}
	m.fitScale = m.computeFitScale()
	if m.fitMode || m.zoom <= 1.001 {
		m.fitViewInternal()
	} else {
		m.clampPan()
	}
}

func (m *imageEditorModel) zoomPct() int {
	if m == nil || m.renderScale <= 0 {
		return 100
	}
	return int(math.Round(float64(m.displayScale()) * m.renderScale * 100))
}

// ---- Canvas input ----

func (m *imageEditorModel) canvasCursor() ui.Cursor {
	if m == nil || !m.ready {
		return ui.CursorDefault
	}
	if m.cropActive {
		mode := m.cropDragMode
		if mode == "" {
			mode = m.hoverMode
		}
		switch mode {
		case "move":
			return ui.CursorMove
		case "nw", "se":
			return ui.CursorResizeNWSE
		case "ne", "sw":
			return ui.CursorResizeNESW
		case "n", "s":
			return ui.CursorResizeNS
		case "e", "w":
			return ui.CursorResizeEW
		}
		return ui.CursorDefault
	}
	if m.dragging {
		return ui.CursorGrabbing
	}
	if m.pannable() {
		return ui.CursorGrab
	}
	return ui.CursorDefault
}

func (m *imageEditorModel) canvasInput(ev ui.InputEvent) bool {
	if m == nil || !m.ready {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		m.focusRequested = true
		if m.cropActive {
			if ev.Button != 0 {
				return true
			}
			mode := m.cropHitMode(ev.X, ev.Y)
			if mode == "" {
				return true
			}
			m.cropDragMode = mode
			m.cropDragX, m.cropDragY = ev.X, ev.Y
			m.cropDragRect = m.cropRect
			m.invalidate()
			return true
		}
		if ev.Button == 1 {
			return false
		}
		if ev.Clicks >= 2 {
			m.fitView()
			return true
		}
		m.dragging = true
		m.dragStartX, m.dragStartY = ev.X, ev.Y
		m.dragStartPan, m.dragStartPanY = m.panX, m.panY
		m.invalidate()
		return true
	case ui.InputPointerMove:
		if m.cropActive {
			if m.cropDragMode != "" {
				m.cropDragTo(ev.X, ev.Y)
				m.invalidate()
				return true
			}
			mode := m.cropHitMode(ev.X, ev.Y)
			if mode != m.hoverMode {
				m.hoverMode = mode
				m.invalidate()
			}
			return true
		}
		if !m.dragging {
			return false
		}
		m.panX = m.dragStartPan + (ev.X - m.dragStartX)
		m.panY = m.dragStartPanY + (ev.Y - m.dragStartY)
		m.fitMode = false
		m.invalidate()
		return true
	case ui.InputPointerUp:
		if m.cropActive {
			if m.cropDragMode != "" {
				m.cropDragMode = ""
				m.invalidate()
			}
			return true
		}
		if !m.dragging {
			return false
		}
		m.dragging = false
		m.invalidate()
		return true
	case ui.InputScroll:
		if ev.DY == 0 {
			return ev.DX != 0
		}
		var factor float64
		if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
			factor = math.Exp(-float64(ev.DY) * 0.01)
		} else if !ev.Precise || ev.DX != 0 {
			factor = math.Exp(-float64(ev.DY) * 0.006)
		} else {
			factor = math.Exp(-float64(ev.DY) * 0.004)
		}
		m.zoomAt(float32(factor), ev.X, ev.Y)
		return true
	case ui.InputZoom:
		if ev.Scale <= 0 || ev.Scale == 1 {
			return false
		}
		m.zoomAt(ev.Scale, ev.X, ev.Y)
		return true
	}
	return false
}

func (a *App) editorCommand(cmd string) {
	m := a.editorModel
	if m == nil {
		return
	}
	switch cmd {
	case "rotate-left":
		m.rotateLeft()
	case "rotate-right":
		m.rotateRight()
	case "flip-h":
		m.flipH()
	case "flip-v":
		m.flipV()
	case "crop":
		m.toggleCrop()
	case "resize":
		m.toggleResize()
	case "undo":
		m.undo()
	case "redo":
		m.redo()
	case "zoom-fit":
		if m.commandAllowed() {
			m.fitView()
		}
	case "zoom-actual":
		if m.commandAllowed() {
			m.zoomActual()
		}
	case "zoom-in":
		if m.commandAllowed() {
			m.zoomByCenter(1.25)
		}
	case "zoom-out":
		if m.commandAllowed() {
			m.zoomByCenter(1 / 1.25)
		}
	case "cancel-tool":
		m.cancelTool()
	}
}

func absF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
