package mainwin

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// nativeImageMotion is the restrained spring used for button/menu/keyboard
// driven zoom, rotate and fit transitions. MyGo snaps it under ReduceMotion.
var nativeImageMotion = ui.Animation{
	Spring: ui.SpringOptions{
		Duration:  170 * time.Millisecond,
		Bounce:    0.08,
		Precision: 0.01,
	},
}

type nativeImageStatus uint8

const (
	nativeImageLoading nativeImageStatus = iota
	nativeImageReady
	nativeImageUnsupported
	nativeImageTooLarge
	nativeImageDecodeFailed
	nativeImageReadFailed
)

// nativeImageDoc is the state behind one native image preview tab.
type nativeImageDoc struct {
	hostID provider.HostID
	path   string
	gen    uint64

	cancel          context.CancelFunc
	highCancel      context.CancelFunc
	viewCheckQueued bool

	status   nativeImageStatus
	label    string // unsupported format label (GIF, SVG, APNG…)
	animated bool

	entry  provider.Entry
	format string

	width, height int // original oriented dimensions

	data []byte // full source bytes of the current image (for on-demand high-res decode)

	fitBitmap    *ui.Bitmap
	fitMaxSide   int
	highBitmap   *ui.Bitmap
	highMaxSide  int
	highComplete bool // highest safe resolution already decoded
	highLoading  bool
	highFailed   bool

	// Interactive view state: scale is DIP per image pixel (1 = actual size).
	scale     float32
	tx, ty    float32
	rot       int // accumulated clockwise degrees (multiples of 90)
	fit       bool
	fitKnown  bool
	animating bool

	dragging                 bool
	dragStartX, dragStartY   float32
	dragStartTX, dragStartTY float32
	focusRequested           bool

	// Viewport metrics captured while painting (DIP and device pixel ratio).
	viewW, viewH float32
	viewDPR      float32
}

func (d *nativeImageDoc) effectiveDPR() float32 {
	if d != nil && d.viewDPR > 0 {
		return d.viewDPR
	}
	return 1
}

func (d *nativeImageDoc) rotatedDims() (dw, dh float32) {
	w, h := float32(d.width), float32(d.height)
	if d.rot%180 != 0 {
		return h, w
	}
	return w, h
}

func (d *nativeImageDoc) rotatedMaxSide() float32 {
	return max(float32(d.width), float32(d.height))
}

// baseScale is the fit-to-window scale: the image fits inside the viewport
// but images smaller than the viewport are shown at actual size (no upscale).
func (d *nativeImageDoc) baseScale() float32 {
	if d.width <= 0 || d.height <= 0 || d.viewW <= 0 || d.viewH <= 0 {
		return 1
	}
	dw, dh := d.rotatedDims()
	if dw <= 0 || dh <= 0 {
		return 1
	}
	return min(min(d.viewW/dw, d.viewH/dh), 1)
}

func (d *nativeImageDoc) minScale() float32 {
	return max(float32(0.01), d.baseScale()*0.2)
}

func (d *nativeImageDoc) maxScale() float32 {
	return max(d.baseScale()*8, 1)
}

func (d *nativeImageDoc) clampScale(s float32) float32 {
	return min(max(s, d.minScale()), d.maxScale())
}

func (d *nativeImageDoc) isActualSize() bool {
	return !d.fit && math.Abs(float64(d.scale-1)) < 0.001
}

func (d *nativeImageDoc) ensureFit() {
	if d.width <= 0 || d.height <= 0 {
		return
	}
	if d.fit || !d.fitKnown {
		d.scale = d.baseScale()
		d.tx, d.ty = 0, 0
		d.fit = true
		d.fitKnown = true
	}
	d.clampPan()
}

func (d *nativeImageDoc) clampPan() {
	if d.viewW <= 0 || d.viewH <= 0 || d.scale <= 0 {
		return
	}
	dw, dh := d.rotatedDims()
	maxX := max(float32(0), (dw*d.scale-d.viewW)/2)
	maxY := max(float32(0), (dh*d.scale-d.viewH)/2)
	if maxX == 0 {
		d.tx = 0
	} else {
		d.tx = min(max(d.tx, -maxX), maxX)
	}
	if maxY == 0 {
		d.ty = 0
	} else {
		d.ty = min(max(d.ty, -maxY), maxY)
	}
}

func (d *nativeImageDoc) pannable() bool {
	if d.viewW <= 0 || d.viewH <= 0 || d.scale <= 0 {
		return false
	}
	dw, dh := d.rotatedDims()
	return dw*d.scale > d.viewW+0.5 || dh*d.scale > d.viewH+0.5
}

// setScaleAt changes the display scale keeping the content point under
// (px, py) in the viewport's local coordinates stationary.
func (d *nativeImageDoc) setScaleAt(newScale, px, py float32) {
	if d.viewW <= 0 || d.viewH <= 0 || d.scale <= 0 {
		d.scale = d.clampScale(newScale)
		d.fit = false
		return
	}
	newScale = d.clampScale(newScale)
	cx := px - d.viewW/2
	cy := py - d.viewH/2
	ratio := newScale / d.scale
	d.tx = cx - (cx-d.tx)*ratio
	d.ty = cy - (cy-d.ty)*ratio
	d.scale = newScale
	d.fit = false
	d.clampPan()
}

func (d *nativeImageDoc) bitmapForScale(scale, dpr float32) *ui.Bitmap {
	if d == nil {
		return nil
	}
	if d.fitBitmap != nil {
		if d.highBitmap != nil {
			if dpr <= 0 {
				dpr = 1
			}
			if d.rotatedMaxSide()*scale*dpr > float32(d.fitMaxSide)+0.5 {
				return d.highBitmap
			}
		}
		return d.fitBitmap
	}
	return d.highBitmap
}

func (d *nativeImageDoc) currentBitmap() *ui.Bitmap {
	if d == nil {
		return nil
	}
	return d.bitmapForScale(d.scale, d.effectiveDPR())
}

func (a *App) nativeImages() *nativeImageCache {
	if a.nativeImageCache == nil {
		a.nativeImageCache = newNativeImageCache(nativeImageCacheBudget)
	}
	return a.nativeImageCache
}

// resetNativeImage cancels in-flight work and drops the native image state.
func (pt *PreviewTab) resetNativeImage() {
	if pt == nil || pt.nativeImage == nil {
		return
	}
	d := pt.nativeImage
	pt.nativeImage = nil
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	if d.highCancel != nil {
		d.highCancel()
		d.highCancel = nil
	}
}

// startNativeImageLoad begins loading the fit-stage bitmap for ent, either
// installing a cached bitmap immediately or decoding off the UI thread.
func (a *App) startNativeImageLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	entPath := ent.Path
	if entPath == "" {
		entPath = pt.Path
	}
	ent.Path = entPath
	pt.resetNativeImage()
	viewW, viewH, dpr := pt.nativeImageViewW, pt.nativeImageViewH, pt.nativeImageViewDPR
	doc := &nativeImageDoc{
		hostID:  ent.HostID,
		path:    entPath,
		gen:     gen,
		entry:   ent,
		status:  nativeImageLoading,
		fit:     true,
		viewW:   viewW,
		viewH:   viewH,
		viewDPR: dpr,
	}
	pt.nativeImage = doc

	cache := a.nativeImages()
	if v := cache.get(nativeImageCacheKeyFor(ent, "fit")); v != nil && v.bitmap != nil {
		doc.status = nativeImageReady
		doc.format = v.format
		doc.width, doc.height = v.width, v.height
		doc.fitBitmap = v.bitmap
		doc.fitMaxSide = v.maxSide
		doc.highComplete = v.full
		doc.focusRequested = true
		doc.ensureFit()
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	doc.cancel = cancel
	if a.win == nil {
		res := a.readAndClassifyNativeImage(ctx, ent)
		if res.status == nativeImageReady && !res.cancelled {
			res = a.buildNativeImageFit(ctx, ent, res, cache, viewW, viewH, dpr)
		}
		cancel()
		doc.cancel = nil
		a.installNativeImage(pt, doc, gen, res)
		return
	}
	go func() {
		res := a.readAndClassifyNativeImage(ctx, ent)
		if res.status == nativeImageReady && !res.cancelled {
			res = a.buildNativeImageFit(ctx, ent, res, cache, viewW, viewH, dpr)
		}
		cancel()
		win := a.win
		if win == nil {
			return
		}
		win.Update(func() {
			if doc.cancel != nil {
				doc.cancel = nil
			}
			a.installNativeImage(pt, doc, gen, res)
		})
	}()
}

// installNativeImage applies a finished decode result on the UI thread.
func (a *App) installNativeImage(pt *PreviewTab, doc *nativeImageDoc, gen uint64, res nativeImageLoadResult) {
	if pt == nil || pt.nativeImage != doc || pt.LoadGen != gen || res.cancelled {
		return
	}
	doc.format = res.format
	doc.width, doc.height = res.width, res.height
	doc.label = res.label
	doc.animated = res.animated
	doc.status = res.status
	if res.status == nativeImageReady {
		doc.fitBitmap = res.fitBitmap
		doc.fitMaxSide = res.fitMaxSide
		doc.highComplete = res.full
		doc.data = res.data
		if res.full {
			// The fit-stage bitmap already holds the original resolution.
			doc.data = nil
		}
		doc.fit = true
		doc.fitKnown = false
		doc.animating = false
		doc.focusRequested = true
		doc.ensureFit()
	} else {
		doc.fitBitmap = nil
		doc.data = nil
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) retryNativeImageLoad(pt *PreviewTab) {
	if pt == nil || !pt.isNativeImage() || pt.Plan.Entry.Path == "" {
		return
	}
	ent := pt.Plan.Entry
	pt.LoadGen++
	gen := pt.LoadGen
	a.startNativeImageLoad(pt, ent, gen)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// maybeRequestNativeImageHighRes starts decoding the highest-resolution
// bitmap once the display needs more detail than the fit-stage bitmap holds
// (zoomed in, 1:1, or a large/high-DPI viewport).
func (a *App) maybeRequestNativeImageHighRes(pt *PreviewTab, d *nativeImageDoc) {
	if pt == nil || pt.nativeImage != d || d.status != nativeImageReady || d.fitBitmap == nil {
		return
	}
	if d.highComplete || d.highBitmap != nil || d.highLoading || d.highFailed {
		return
	}
	maxSide := d.rotatedMaxSide()
	if maxSide <= 0 {
		return
	}
	need := int(math.Ceil(float64(maxSide) * float64(d.scale) * float64(d.effectiveDPR())))
	if need <= d.fitMaxSide+1 {
		return
	}
	target := nativeImageHighTarget(d.width, d.height)
	if target <= d.fitMaxSide {
		d.highComplete = true
		return
	}
	cache := a.nativeImages()
	key := nativeImageCacheKeyFor(d.entry, "high")
	if v := cache.get(key); v != nil && v.bitmap != nil {
		d.highBitmap = v.bitmap
		d.highMaxSide = v.maxSide
		d.highComplete = v.full
		return
	}
	d.highLoading = true
	ctx, cancel := context.WithCancel(context.Background())
	d.highCancel = cancel

	data := d.data
	hostID, path := d.hostID, d.path
	ent := d.entry
	width, height := d.width, d.height
	format := d.format
	gen := pt.LoadGen

	finish := func(bm *ui.Bitmap, side int, full bool, err error) {
		if err == nil && bm != nil {
			cache.put(&nativeImageCacheValue{
				key: key, bitmap: bm, maxSide: side, width: width, height: height,
				format: format, full: full, bytes: bitmapByteSize(bm),
			})
		}
	}
	if a.win == nil {
		bm, side, full, err := a.decodeNativeImageHigh(ctx, data, hostID, path, ent, width, height, target)
		cancel()
		d.highCancel = nil
		d.highLoading = false
		if err == nil && bm != nil {
			finish(bm, side, full, nil)
			d.highBitmap, d.highMaxSide, d.highComplete = bm, side, full
		} else {
			d.highFailed = true
		}
		d.data = nil
		return
	}
	go func() {
		bm, side, full, err := a.decodeNativeImageHigh(ctx, data, hostID, path, ent, width, height, target)
		cancel()
		if err == nil && bm != nil {
			finish(bm, side, full, nil)
		}
		win := a.win
		if win == nil {
			return
		}
		win.Update(func() {
			if pt.LoadGen != gen || pt.nativeImage != d {
				return
			}
			d.highCancel = nil
			d.highLoading = false
			d.data = nil
			if err == nil && bm != nil {
				d.highBitmap, d.highMaxSide, d.highComplete = bm, side, full
			} else {
				d.highFailed = true
			}
			win.Invalidate()
		})
	}()
}

// queueNativeImageHighResCheck re-checks sharpness needs after the viewport
// was measured or resized while painting.
func (a *App) queueNativeImageHighResCheck(pt *PreviewTab, d *nativeImageDoc) {
	if a.win == nil || pt == nil || d == nil || d.viewCheckQueued {
		return
	}
	d.viewCheckQueued = true
	win := a.win
	gen := pt.LoadGen
	go func() {
		win.Update(func() {
			d.viewCheckQueued = false
			if pt.LoadGen != gen || pt.nativeImage != d {
				return
			}
			a.maybeRequestNativeImageHighRes(pt, d)
			win.Invalidate()
		})
	}()
}

func (a *App) invalidateNativeImage(pt *PreviewTab, d *nativeImageDoc) {
	if pt == nil || pt.nativeImage != d {
		return
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

// dispatchNativeImageToolbarAction handles the floating top image controls
// (zoom out / zoom in / rotate / fit menu) directly on the native viewer.
func (a *App) dispatchNativeImageToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil {
		return
	}
	d := pt.nativeImage
	if d == nil || d.status != nativeImageReady {
		return
	}
	switch id {
	case "zoom-in":
		a.nativeImageZoomBy(pt, d, 1.25, true)
	case "zoom-out":
		a.nativeImageZoomBy(pt, d, 1/1.25, true)
	case "rotate":
		a.nativeImageRotate(pt, d)
	case "fit":
		opt, _ := event["option"].(string)
		if opt == "actual-size" {
			a.nativeImageSetActual(pt, d)
		} else {
			a.nativeImageSetFit(pt, d)
		}
	}
}

func (a *App) nativeImageZoomBy(pt *PreviewTab, d *nativeImageDoc, factor float32, animate bool) {
	d.ensureFit()
	px, py := d.viewW/2, d.viewH/2
	a.nativeImageZoomTo(pt, d, d.scale*factor, px, py, animate)
}

func (a *App) nativeImageZoomTo(pt *PreviewTab, d *nativeImageDoc, target, px, py float32, animate bool) {
	d.ensureFit()
	if d.viewW > 0 && d.viewH > 0 {
		d.setScaleAt(target, px, py)
	} else {
		d.scale = d.clampScale(target)
		d.fit = false
	}
	d.animating = animate
	a.maybeRequestNativeImageHighRes(pt, d)
	a.invalidateNativeImage(pt, d)
}

func (a *App) nativeImageSetFit(pt *PreviewTab, d *nativeImageDoc) {
	d.ensureFit()
	d.fit = true
	d.scale = d.baseScale()
	d.tx, d.ty = 0, 0
	d.animating = true
	a.invalidateNativeImage(pt, d)
}

func (a *App) nativeImageSetActual(pt *PreviewTab, d *nativeImageDoc) {
	d.ensureFit()
	d.fit = false
	d.scale = d.clampScale(1)
	d.tx, d.ty = 0, 0
	d.animating = true
	a.maybeRequestNativeImageHighRes(pt, d)
	a.invalidateNativeImage(pt, d)
}

func (a *App) nativeImageRotate(pt *PreviewTab, d *nativeImageDoc) {
	d.ensureFit()
	d.rot += 90
	if d.fit {
		d.scale = d.baseScale()
	} else {
		d.scale = d.clampScale(d.scale)
	}
	d.tx, d.ty = 0, 0
	d.animating = true
	a.maybeRequestNativeImageHighRes(pt, d)
	a.invalidateNativeImage(pt, d)
}

func (a *App) nativeImageDoubleClick(pt *PreviewTab, d *nativeImageDoc, px, py float32) {
	d.ensureFit()
	if d.fit {
		d.setScaleAt(1, px, py)
	} else {
		d.fit = true
		d.scale = d.baseScale()
		d.tx, d.ty = 0, 0
	}
	d.animating = true
	a.maybeRequestNativeImageHighRes(pt, d)
	a.invalidateNativeImage(pt, d)
}

func (a *App) nativeImageScroll(pt *PreviewTab, d *nativeImageDoc, ev ui.InputEvent) bool {
	if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		if ev.DY == 0 {
			return true
		}
		factor := float32(math.Exp(float64(-ev.DY) * 0.01))
		a.nativeImageZoomTo(pt, d, d.scale*factor, ev.X, ev.Y, false)
		return true
	}
	if ev.DX == 0 && ev.DY == 0 {
		return false
	}
	if d.pannable() {
		d.tx -= ev.DX
		d.ty -= ev.DY
		d.clampPan()
		d.animating = false
		a.invalidateNativeImage(pt, d)
		return true
	}
	if ev.DY == 0 {
		return true
	}
	var factor float32
	if ev.Precise {
		factor = float32(math.Exp(float64(-ev.DY) * 0.004))
	} else if ev.DY < 0 {
		factor = 1.15
	} else {
		factor = 1 / 1.15
	}
	a.nativeImageZoomTo(pt, d, d.scale*factor, ev.X, ev.Y, false)
	return true
}

// nativeImageInput handles pointer, wheel, pinch and keyboard interaction on
// the native image viewer.
func (a *App) nativeImageInput(pt *PreviewTab, d *nativeImageDoc, ev ui.InputEvent) bool {
	if pt == nil || pt.nativeImage != d || d.status != nativeImageReady {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		d.focusRequested = true
		if ev.Clicks >= 2 {
			a.nativeImageDoubleClick(pt, d, ev.X, ev.Y)
			return true
		}
		if d.pannable() {
			d.dragging = true
			d.dragStartX, d.dragStartY = ev.X, ev.Y
			d.dragStartTX, d.dragStartTY = d.tx, d.ty
			d.animating = false
		}
		a.invalidateNativeImage(pt, d)
		return true
	case ui.InputPointerMove:
		if !d.dragging {
			return false
		}
		d.tx = d.dragStartTX + (ev.X - d.dragStartX)
		d.ty = d.dragStartTY + (ev.Y - d.dragStartY)
		d.clampPan()
		d.animating = false
		a.invalidateNativeImage(pt, d)
		return true
	case ui.InputPointerUp:
		if !d.dragging {
			return false
		}
		d.dragging = false
		a.invalidateNativeImage(pt, d)
		return true
	case ui.InputScroll:
		return a.nativeImageScroll(pt, d, ev)
	case ui.InputZoom:
		if ev.Scale <= 0 || ev.Scale == 1 {
			return false
		}
		a.nativeImageZoomTo(pt, d, d.scale*ev.Scale, ev.X, ev.Y, false)
		return true
	case ui.InputKeyDown:
		if ev.Mods&^ui.Shift != 0 {
			return false
		}
		switch ev.Key {
		case ui.KeyEqual:
			a.nativeImageZoomBy(pt, d, 1.25, true)
			return true
		case ui.KeyMinus:
			a.nativeImageZoomBy(pt, d, 1/1.25, true)
			return true
		case ui.Key0:
			a.nativeImageSetFit(pt, d)
			return true
		case ui.KeyR:
			a.nativeImageRotate(pt, d)
			return true
		}
	}
	return false
}

func nativeImageContentPadding(gallery bool) (top, right, bottom, left float32) {
	if gallery {
		return 14, 14, 14, 14
	}
	return 82, 18, previewFABBottomClearance, 18
}

// viewPreviewNativeImage renders the native image preview content: a loading
// skeleton, the pan/zoom canvas, or a status card for unsupported/failed
// images.
func (a *App) viewPreviewNativeImage(c *ui.Context, pt *PreviewTab, gallery bool) {
	if pt == nil {
		return
	}
	d := pt.nativeImage
	if d == nil {
		a.viewNativeImageSkeleton(c, gallery)
		return
	}
	switch d.status {
	case nativeImageReady:
		if d.fitBitmap == nil && d.highBitmap == nil {
			a.viewNativeImageSkeleton(c, gallery)
			return
		}
		a.viewNativeImageCanvas(c, pt, d)
	case nativeImageLoading:
		a.viewNativeImageSkeleton(c, gallery)
	default:
		a.viewNativeImageStateCard(c, pt, d, gallery)
	}
}

func (a *App) viewNativeImageSkeleton(c *ui.Context, gallery bool) {
	top, right, bottom, left := nativeImageContentPadding(gallery)
	ui.Column(c.Key("native-image-skeleton")).Fill().Padding(top, right, bottom, left).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.skeletonBar(c, 10).Width(280).MaxWidthPercent(80).Height(190).MaxHeightPercent(60)
	})
}

func (a *App) viewNativeImageCanvas(c *ui.Context, pt *PreviewTab, d *nativeImageDoc) {
	d.ensureFit()
	a.maybeRequestNativeImageHighRes(pt, d)

	// The viewer covers the whole preview card; the top image controls and
	// the bottom action group float above it, just like the old WebView surface.
	keyBase := fmt.Sprintf("native-image:%d", pt.ID)
	outer := ui.Box(c.Key(keyBase)).Fill().Clip()
	outer.Children(func() {
		el := ui.Box(c.Key(keyBase + ":viewer")).Fill().Clip().Focusable().
			Role(ui.RoleImage).Label(pt.Title())
		if d.pannable() {
			if d.dragging {
				el = el.Cursor(ui.CursorGrabbing)
			} else {
				el = el.Cursor(ui.CursorGrab)
			}
		}
		if d.focusRequested {
			d.focusRequested = false
			el = el.Focus()
		}
		el = el.HandleInput(func(ev ui.InputEvent) bool {
			return a.nativeImageInput(pt, d, ev)
		})

		var scaleVis, txVis, tyVis, rotVis float32
		if d.animating {
			scaleVis = el.AnimateTo("img-scale", d.scale, nativeImageMotion)
			txVis = el.AnimateTo("img-tx", d.tx, nativeImageMotion)
			tyVis = el.AnimateTo("img-ty", d.ty, nativeImageMotion)
			rotVis = el.AnimateTo("img-rot", float32(d.rot), nativeImageMotion)
		} else {
			scaleVis = el.Jump("img-scale", d.scale)
			txVis = el.Jump("img-tx", d.tx)
			tyVis = el.Jump("img-ty", d.ty)
			rotVis = el.Jump("img-rot", float32(d.rot))
		}

		el = el.Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 || d.width <= 0 || d.height <= 0 {
				return
			}
			localScale, localTX, localTY, localRot := scaleVis, txVis, tyVis, rotVis
			viewChanged := r.W != d.viewW || r.H != d.viewH || p.Scale() != d.viewDPR
			if viewChanged {
				// Adopt the measured viewport immediately and snap layout-driven
				// changes (resize / first layout) instead of springing them.
				d.viewW, d.viewH, d.viewDPR = r.W, r.H, p.Scale()
				pt.nativeImageViewW, pt.nativeImageViewH, pt.nativeImageViewDPR = d.viewW, d.viewH, d.viewDPR
				d.animating = false
				d.ensureFit()
				d.clampPan()
				localScale, localTX, localTY, localRot = d.scale, d.tx, d.ty, float32(d.rot)
				p.AnimationFrame()
				a.queueNativeImageHighResCheck(pt, d)
			}
			bm := d.bitmapForScale(localScale, p.Scale())
			if bm == nil {
				return
			}
			cx := r.X + r.W/2 + localTX
			cy := r.Y + r.H/2 + localTY
			dw := float32(d.width) * localScale
			dh := float32(d.height) * localScale
			if dw <= 0 || dh <= 0 {
				return
			}
			p.Clip(r, 0, func() {
				p.Transform(ui.Rotation(localRot), cx, cy, func() {
					// The image itself stays square-cornered; only the preview
					// card's own rounded clip rounds anything at its edges.
					dest := ui.Rect{X: cx - dw/2, Y: cy - dh/2, W: dw, H: dh}
					p.Image(bm, dest, ui.FillBox)
				})
			})
		})
		_ = el
	})
}

func (a *App) viewNativeImageStateCard(c *ui.Context, pt *PreviewTab, d *nativeImageDoc, gallery bool) {
	p := a.palette
	_, _, bottom, _ := nativeImageContentPadding(gallery)
	padBottom := max(bottom, 24)

	var title, desc string
	icon := theme.IconImage
	switch d.status {
	case nativeImageUnsupported:
		title = a.t("preview.image_unsupported_title")
		label := d.label
		if label == "" {
			label = nativeImageFormatLabel("", pt.Plan.Entry.Ext)
		}
		if d.animated {
			desc = a.tf("preview.image_animated_desc", label)
		} else {
			desc = a.tf("preview.image_unsupported_desc", label)
		}
	case nativeImageTooLarge:
		title = a.t("preview.image_too_large_title")
		if d.width > 0 && d.height > 0 {
			desc = a.tf("preview.image_too_large_desc", d.width, d.height)
		} else {
			desc = a.t("preview.image_too_large_desc_generic")
		}
		icon = theme.IconWarning
	case nativeImageDecodeFailed:
		title = a.t("preview.image_decode_failed_title")
		desc = a.t("preview.image_decode_failed_desc")
		icon = theme.IconWarning
	case nativeImageReadFailed:
		title = a.t("preview.image_read_failed_title")
		desc = a.t("preview.image_read_failed_desc")
		icon = theme.IconWarning
	default:
		return
	}

	ui.Column(c.Key(fmt.Sprintf("native-image-card:%d", pt.ID))).Fill().
		Padding(24, 24, padBottom, 24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c).MaxWidth(360).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(44, 44).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(22, 22).TextColor(p.TextMuted)
			})
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, desc).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
			if pt.Plan.Entry.HostID == provider.LocalHostID || d.status == nativeImageReadFailed {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Margin(4, 0, 0, 0).Children(func() {
					if pt.Plan.Entry.HostID == provider.LocalHostID {
						label := a.previewOpenExternalLabel(pt.Plan.Entry)
						btn := a.nativeImageCardButton(c, fmt.Sprintf("native-image-open:%d", pt.ID), label, theme.IconExternal, true)
						if btn.Clicked() {
							a.openPreviewExternal(nil, nil, pt)
						}
					}
					if d.status == nativeImageReadFailed {
						label := a.t("preview.image_retry")
						btn := a.nativeImageCardButton(c, fmt.Sprintf("native-image-retry:%d", pt.ID), label, theme.IconRefresh, pt.Plan.Entry.HostID != provider.LocalHostID)
						if btn.Clicked() {
							a.retryNativeImageLoad(pt)
						}
					}
				})
			}
		})
	})
}

func (a *App) nativeImageCardButton(c *ui.Context, key, label string, icon *ui.SVG, primary bool) ui.Element {
	p := a.palette
	bg := p.BgActive
	fg := p.TextPrimary
	iconColor := p.TextSecondary
	if primary {
		bg = p.TechBlue
		fg = ui.Hex("#FFFFFF")
		iconColor = fg
	}
	btn := ui.Row(c.Key(key)).Height(32).PaddingX(14).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Radius(8).
		Background(bg).Cursor(ui.CursorPointer).Label(label).Role(ui.RoleButton)
	if primary {
		if btn.Hovered() {
			btn.Background(p.TechBlueHover)
		}
	} else {
		btn = btn.Border(1, p.BorderDefault)
		if btn.Hovered() {
			btn = btn.Background(p.BgHover).Border(1, p.BorderStrong)
		}
	}
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(iconColor)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn
}
