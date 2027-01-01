package mainwin

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *App) viewImageEditorCanvas(c *ui.Context) {
	m := a.editorModel
	if m == nil {
		return
	}
	root := ui.Box(c.Key("image-editor-canvas")).Fill()
	root.Children(func() {
		if m.loadErr != "" {
			a.viewEditorCanvasMessage(c, a.t("imageeditor.load_failed"))
			return
		}
		if !m.ready {
			a.viewEditorCanvasLoading(c)
			return
		}
		a.viewEditorCanvasSurface(c, m)
		if m.cropActive {
			a.viewEditorCropPanel(c, m)
		}
		if m.resizeOpen {
			a.viewEditorResizePanel(c, m)
		}
		if a.editorToastKey != "" {
			a.viewEditorToast(c)
		}
	})
}

func (a *App) viewEditorCanvasLoading(c *ui.Context) {
	p := a.palette
	ui.Column(c.Key("image-editor-loading")).Fill().Background(p.BgCanvas).AlignItems(ui.Center).Justify(ui.Center).Gap(10).
		HandleInput(func(ui.InputEvent) bool { return true }).Children(func() {
		ui.Spinner(c).FontSize(28).TextColor(p.AccentInfo)
		ui.Text(c, a.t("imageeditor.loading")).FontSize(13).TextColor(p.TextSecondary).SingleLine()
	})
}

func (a *App) viewEditorCanvasMessage(c *ui.Context, text string) {
	p := a.palette
	ui.Column(c.Key("image-editor-load-message")).Fill().Background(p.BgCanvas).AlignItems(ui.Center).Justify(ui.Center).
		HandleInput(func(ui.InputEvent) bool { return true }).Children(func() {
		ui.Text(c, text).FontSize(13).TextColor(p.TextSecondary)
	})
}

func (a *App) viewEditorCanvasSurface(c *ui.Context, m *imageEditorModel) {
	name := m.info.Name
	if name == "" {
		name = m.info.Path
	}
	el := ui.Box(c.Key("image-editor-canvas:surface")).Fill().Clip().Focusable().Role(ui.RoleImage).Label(name)
	if m.focusRequested {
		m.focusRequested = false
		el = el.Focus()
	}
	el = el.Cursor(m.canvasCursor())
	el = el.HandleInput(func(ev ui.InputEvent) bool { return m.canvasInput(ev) })
	el = el.Draw(func(p *ui.Painter, r ui.Rect) { a.drawImageEditorCanvas(p, r, m) })
	_ = el
}

func (a *App) drawImageEditorCanvas(p *ui.Painter, r ui.Rect, m *imageEditorModel) {
	pal := a.palette
	p.Fill(r, pal.BgCanvas, 0)
	m.adoptViewport(r.W, r.H, p.Scale())
	if m.bitmap == nil || m.renderPreviewW <= 0 || m.renderPreviewH <= 0 {
		return
	}
	s := m.displayScale()
	if s <= 0 {
		return
	}
	dest := ui.Rect{
		X: r.X + m.panX,
		Y: r.Y + m.panY,
		W: float32(m.renderPreviewW) * s,
		H: float32(m.renderPreviewH) * s,
	}
	if dest.W <= 0 || dest.H <= 0 {
		return
	}
	p.Clip(r, 0, func() {
		p.Shadow(dest, 0, 0, 8, 36, 0, ui.RGBA(0, 0, 0, 0.32))
		if m.info.HasAlpha {
			a.drawEditorChecker(p, r, dest, p.Scale(), editorCheckerPalette{dark: pal.Dark, name: pal.Name})
		}
		p.Image(m.bitmap, dest, ui.FillBox)
		if m.cropActive {
			a.drawEditorCropOverlay(p, r, m, s)
		}
	})
}

func intersectEditorRect(a, b ui.Rect) ui.Rect {
	x0 := max(a.X, b.X)
	y0 := max(a.Y, b.Y)
	x1 := min(a.X+a.W, b.X+b.W)
	y1 := min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return ui.Rect{}
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func modEditorFloat(v, mod float32) float32 {
	if mod <= 0 {
		return 0
	}
	r := float32(math.Mod(float64(v), float64(mod)))
	if r < 0 {
		r += mod
	}
	return r
}

const editorCheckerCells = 8

func (a *App) drawEditorChecker(p *ui.Painter, r, dest ui.Rect, dpr float32, pal editorCheckerPalette) {
	area := intersectEditorRect(r, dest)
	if area.W <= 0 || area.H <= 0 {
		return
	}
	tile, period := a.editorCheckerTile(dpr, pal)
	if tile == nil || period <= 0 {
		return
	}
	startX := dest.X + float32(math.Floor(float64((area.X-dest.X)/period)))*period
	startY := dest.Y + float32(math.Floor(float64((area.Y-dest.Y)/period)))*period
	p.Clip(area, 0, func() {
		for y := startY; y < area.Y+area.H; y += period {
			for x := startX; x < area.X+area.W; x += period {
				p.Image(tile, ui.Rect{X: x, Y: y, W: period, H: period}, ui.FillBox)
			}
		}
	})
}

type editorCheckerPalette struct {
	dark bool
	name string
}

func (a *App) editorCheckerTile(dpr float32, pal editorCheckerPalette) (*ui.Bitmap, float32) {
	if dpr <= 0 {
		dpr = 1
	}
	cellPx := max(1, int(math.Round(9*float64(dpr))))
	tilePx := 2 * editorCheckerCells * cellPx
	periodDip := float32(tilePx) / dpr
	key := fmt.Sprintf("%d|%d|%.3f|%v|%s", tilePx, cellPx, dpr, pal.dark, pal.name)
	if a.editorChecker != nil && a.editorCheckerKey == key {
		return a.editorChecker, periodDip
	}
	c1 := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	c2 := color.NRGBA{R: 0xc8, G: 0xc8, B: 0xc8, A: 0xff}
	if pal.dark {
		c1 = color.NRGBA{R: 0x26, G: 0x26, B: 0x26, A: 0xff}
		c2 = color.NRGBA{R: 0x3a, G: 0x3a, B: 0x3a, A: 0xff}
	}
	img := image.NewNRGBA(image.Rect(0, 0, tilePx, tilePx))
	for y := 0; y < tilePx; y++ {
		yy := y / cellPx
		row := img.Pix[y*img.Stride : y*img.Stride+tilePx*4]
		for x := 0; x < tilePx; x++ {
			c := c2
			if (x/cellPx+yy)&1 == 0 {
				c = c1
			}
			i := x * 4
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, c.A
		}
	}
	a.editorChecker = ui.NewBitmap(img)
	a.editorCheckerKey = key
	return a.editorChecker, periodDip
}

func (a *App) drawEditorCropOverlay(p *ui.Painter, r ui.Rect, m *imageEditorModel, s float32) {
	bx := r.X + m.panX + m.cropRect.X*s
	by := r.Y + m.panY + m.cropRect.Y*s
	bw := m.cropRect.W * s
	bh := m.cropRect.H * s
	if bw <= 0 || bh <= 0 {
		return
	}
	dim := ui.RGBA(0, 0, 0, 0.46)
	// Top and bottom bands.
	if by > r.Y {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(by, r.Y+r.H) - r.Y}, dim, 0)
	}
	bottomStart := max(by+bh, r.Y)
	if bottomStart < r.Y+r.H {
		p.Fill(ui.Rect{X: r.X, Y: bottomStart, W: r.W, H: r.Y + r.H - bottomStart}, dim, 0)
	}
	midTop := max(by, r.Y)
	midBottom := min(by+bh, r.Y+r.H)
	if midBottom > midTop {
		if bx > r.X {
			p.Fill(ui.Rect{X: r.X, Y: midTop, W: min(bx, r.X+r.W) - r.X, H: midBottom - midTop}, dim, 0)
		}
		rightStart := max(bx+bw, r.X)
		if rightStart < r.X+r.W {
			p.Fill(ui.Rect{X: rightStart, Y: midTop, W: r.X + r.W - rightStart, H: midBottom - midTop}, dim, 0)
		}
	}
	box := ui.Rect{X: bx, Y: by, W: bw, H: bh}
	p.Stroke(ui.Rect{X: bx - 1, Y: by - 1, W: bw + 2, H: bh + 2}, ui.RGBA(0, 0, 0, 0.4), 0, 1)
	p.Stroke(box, ui.RGBA(255, 255, 255, 1), 0, 1.5)
	grid := ui.RGBA(255, 255, 255, 0.35)
	p.Clip(box, 0, func() {
		for i := 1; i < 3; i++ {
			fx := bx + bw*float32(i)/3
			fy := by + bh*float32(i)/3
			p.Line(fx, by, fx, by+bh, 1, grid)
			p.Line(bx, fy, bx+bw, fy, 1, grid)
		}
	})
	for _, name := range m.cropHandleNames() {
		hx, hy := m.cropHandleCenter(name, bx, by, bw, bh)
		hr := float32(editorCropHandleSize)
		handle := ui.Rect{X: hx - hr, Y: hy - hr, W: hr * 2, H: hr * 2}
		p.Shadow(handle, 99, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.35))
		p.Fill(handle, ui.RGBA(255, 255, 255, 1), 99)
		p.Stroke(handle, ui.RGBA(0, 0, 0, 0.45), 99, 1)
	}
}

func (a *App) viewEditorCropPanel(c *ui.Context, m *imageEditorModel) {
	p := a.palette
	outer := ui.Row(c.Key("image-editor-crop-panel:anchor")).Absolute().Top(14).Left(0).Right(0).Justify(ui.Center).PassThrough()
	outer.Children(func() {
		panel := ui.Row(c.Key("image-editor-crop-panel")).Height(42).PaddingX(10).AlignItems(ui.Center).Gap(8).Radius(11).
			Background(p.BgElevated).Border(1, p.BorderDefault).Shadow(0, 10, 32, 0, ui.RGBA(0, 0, 0, 0.32))
		panel.Children(func() {
			origRatio := float32(0)
			if m.renderActualH > 0 {
				origRatio = float32(m.renderActualW) / float32(m.renderActualH)
			}
			freeActive := m.cropRatio <= 0
			a.editorPillButton(c, "crop-ratio:free", a.t("imageeditor.crop.free"), freeActive, false, false, func() { m.setCropRatio(0) })
			for _, item := range []struct {
				key, label string
				ratio      float32
			}{
				{"1:1", "1:1", 1},
				{"4:3", "4:3", 4.0 / 3.0},
				{"3:2", "3:2", 3.0 / 2.0},
				{"16:9", "16:9", 16.0 / 9.0},
			} {
				active := m.cropRatioActive(item.ratio)
				r := item.ratio
				a.editorPillButton(c, "crop-ratio:"+item.key, item.label, active, false, false, func() { m.setCropRatio(r) })
			}
			origActive := m.cropRatio > 0 && origRatio > 0 && absF32(m.cropRatio-origRatio) < 0.0001
			a.editorPillButton(c, "crop-ratio:orig", a.t("imageeditor.crop.original"), origActive, false, false, func() { m.setCropRatio(origRatio) })
			ui.Box(c).Width(1).Height(14).Background(p.BorderDefault).Shrink(0)
			ui.Text(c, a.t("imageeditor.crop.width")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
			a.editorNumberField(c, "crop-w", a.t("imageeditor.field.width"), &m.cropWText, 66, "", func() { m.cropFieldChanged("w") })
			ui.Text(c, "×").FontSize(12).TextColor(p.TextSecondary)
			a.editorNumberField(c, "crop-h", a.t("imageeditor.field.height"), &m.cropHText, 66, "", func() { m.cropFieldChanged("h") })
			a.editorPillButton(c, "crop-apply", a.t("imageeditor.crop.apply"), false, true, false, func() { m.applyCrop() })
			a.editorPillButton(c, "crop-cancel", a.t("imageeditor.crop.cancel"), false, false, false, func() { m.cancelTool() })
		})
	})
}

func (a *App) viewEditorResizePanel(c *ui.Context, m *imageEditorModel) {
	p := a.palette
	outer := ui.Row(c.Key("image-editor-resize-panel:anchor")).Absolute().Top(14).Left(0).Right(0).Justify(ui.Center).PassThrough()
	outer.Children(func() {
		panel := ui.Row(c.Key("image-editor-resize-panel")).Height(42).PaddingX(10).AlignItems(ui.Center).Gap(8).Radius(11).
			Background(p.BgElevated).Border(1, p.BorderDefault).Shadow(0, 10, 32, 0, ui.RGBA(0, 0, 0, 0.32))
		panel.Children(func() {
			ui.Text(c, a.t("imageeditor.crop.width")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
			a.editorNumberField(c, "resize-w", a.t("imageeditor.field.width"), &m.resizeWText, 66, "", func() { m.resizeFieldChanged("w") })
			ui.Text(c, "×").FontSize(12).TextColor(p.TextSecondary)
			ui.Text(c, a.t("imageeditor.crop.height")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
			a.editorNumberField(c, "resize-h", a.t("imageeditor.field.height"), &m.resizeHText, 66, "", func() { m.resizeFieldChanged("h") })
			a.editorNumberField(c, "resize-pct", a.t("imageeditor.field.scale"), &m.resizePct, 70, "%", func() { m.resizeFieldChanged("pct") })
			ui.Checkbox(c, &m.resizeLock, a.t("imageeditor.resize.lock_ratio"))
			if m.resizeErrKey != "" {
				ui.Text(c, a.t(m.resizeErrKey)).FontSize(11.5).TextColor(p.AccentDanger).SingleLine()
			}
			a.editorPillButton(c, "resize-apply", a.t("imageeditor.resize.apply"), false, true, false, func() { m.applyResize() })
			a.editorPillButton(c, "resize-cancel", a.t("imageeditor.resize.cancel"), false, false, false, func() { m.cancelTool() })
		})
	})
}

func (a *App) editorNumberField(c *ui.Context, key, label string, value *string, width float32, suffix string, onChanged func()) ui.Element {
	p := a.palette
	field := ui.Row(c.Key("editor-field:"+key)).Height(26).Width(width).PaddingX(7).AlignItems(ui.Center).Gap(3).Radius(6).
		Background(p.BgInput).Border(1, p.BorderStrong)
	field.Children(func() {
		inp := ui.TextInput(c, value).Grow(1).FontSize(12).TextColor(p.TextPrimary).Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
			CaretColor(p.AccentInfo).CaretWidth(inputCaretWidth).Label(label)
		if onChanged != nil {
			inp.OnChange(onChanged)
		}
		if suffix != "" {
			ui.Text(c, suffix).FontSize(11.5).TextColor(p.TextSecondary).Shrink(0)
		}
	})
	a.highlightFocusedInputFrame(field)
	return field
}

func (a *App) editorPillButton(c *ui.Context, key, label string, active, primary, disabled bool, onClick func()) ui.Element {
	p := a.palette
	b := ui.Row(c.Key("editor-pill:" + key)).Height(26).PaddingX(9).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
		Gap(4).Role(ui.RoleButton).Label(label).Disabled(disabled).Shrink(0)
	fg := p.TextSecondary
	if active || primary {
		b = b.Background(p.AccentInfo)
		fg = ui.Hex("#FFFFFF")
	} else if !disabled && b.Hovered() {
		b = b.Background(p.BgHover)
		fg = p.TextPrimary
	}
	if disabled {
		fg = p.TextMuted.Alpha(0.55)
	}
	if !disabled {
		b = b.Cursor(ui.CursorPointer)
	}
	weight := 400
	if primary {
		weight = 600
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(fg).SingleLine()
	})
	if !disabled && b.Clicked() && onClick != nil {
		onClick()
	}
	return b
}

func (a *App) viewEditorToast(c *ui.Context) {
	ui.Row(c.Key("image-editor-toast")).Absolute().Left(0).Right(0).Bottom(54).Justify(ui.Center).PassThrough().Children(func() {
		ui.Row(c.Key("image-editor-toast-pill")).PaddingX(14).PaddingY(7).Radius(99).Background(ui.RGBA(20, 20, 24, 0.9)).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, a.t(a.editorToastKey)).FontSize(12.5).TextColor(ui.Hex("#FFFFFF")).SingleLine()
		})
	})
}

func (a *App) showEditorToast(key string) {
	if key == "" {
		return
	}
	a.editorToastKey = key
	if a.editorToastTimer != nil {
		a.editorToastTimer.Stop()
	}
	a.editorToastTimer = time.AfterFunc(1800*time.Millisecond, func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.win == nil || a.editorToastKey != key {
				return
			}
			a.editorToastKey = ""
			a.win.Invalidate()
		})
	})
	if a.win != nil {
		a.win.Invalidate()
	}
}
