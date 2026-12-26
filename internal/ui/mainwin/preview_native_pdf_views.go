package mainwin

import (
	"fmt"
	"math"

	"github.com/11ucas/sonar/internal/pdfnative"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewPreviewNativePDF(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	st := pt.nativePDF
	if st == nil {
		a.viewNativePDFLoading(c)
		return
	}
	switch st.status {
	case nativePDFLoading:
		a.viewNativePDFLoading(c)
		return
	case nativePDFNeedPassword:
		a.viewNativePDFPassword(c, pt, st)
		return
	case nativePDFError:
		a.viewNativePDFError(c, pt, st)
		return
	}
	if st.doc == nil {
		a.viewNativePDFLoading(c)
		return
	}
	if st.sidebarOpen {
		ui.Row(c.Key(fmt.Sprintf("native-pdf-shell:%d", pt.ID))).Fill().Children(func() {
			a.viewNativePDFSidebar(c, pt, st)
			a.viewNativePDFViewer(c, pt, st)
		})
		return
	}
	a.viewNativePDFViewer(c, pt, st)
}

func (a *App) viewNativePDFLoading(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
		a.skeletonBar(c, 12).Size(240, 152)
		a.skeletonBar(c, 6).Size(180, 44)
		a.skeletonBar(c, 6).Size(220, 100)
	})
}

func (a *App) viewNativePDFError(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	p := a.palette
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(24).Gap(10).Children(func() {
		ui.Icon(c, theme.IconWarning).Size(28, 28).TextColor(p.TextMuted)
		ui.Text(c, a.t("preview.pdf_error_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, st.errMsg).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center).MaxWidth(380)
		row := ui.Row(c).Gap(8).PaddingTop(4)
		row.Children(func() {
			if a.nativeImageCardButton(c, "native-pdf-retry", a.t("preview.pdf_retry"), theme.IconRefresh, true).Clicked() {
				a.retryNativePDFLoad(pt)
				a.nativePDFInvalidate()
			}
		})
	})
}

func (a *App) viewNativePDFPassword(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	p := a.palette
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
		card := ui.Column(c.Key(fmt.Sprintf("native-pdf-pwd:%d", pt.ID))).
			Width(340).MaxWidthPercent(92).Padding(20).Gap(10).Radius(12).
			Background(p.BgElevated).Border(1, p.BorderDefault).
			Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.35))
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, theme.IconLock).Size(16, 16).TextColor(p.TextSecondary)
				ui.Text(c, a.t("preview.pdf_password_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
			})
			ui.Text(c, a.tf("preview.pdf_password_desc", pt.Title())).FontSize(12.5).TextColor(p.TextSecondary)
			field := ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
			field.Children(func() {
				inp := a.styledTextInput(c.Key("native-pdf-pwd-input"), &st.passwordInput).
					Placeholder(a.t("preview.pdf_password_placeholder")).
					Password().
					Disabled(st.passwordBusy)
				inp.OnSubmit(func() {
					a.submitNativePDFPassword(pt)
				})
				if st.passwordFocus {
					inp.AutoFocus()
					st.passwordFocus = false
				}
			})
			a.highlightFocusedInputFrame(field)
			if st.passwordError != "" {
				ui.Text(c, st.passwordError).FontSize(12).TextColor(p.AccentDanger)
			}
			btn := ui.Row(c.Key("native-pdf-pwd-open")).
				FillWidth().Height(32).AlignItems(ui.Center).Justify(ui.Center).Radius(8).
				Background(p.TechBlue).Cursor(ui.CursorPointer).Label(a.t("preview.pdf_password_unlock")).Role(ui.RoleButton)
			if st.passwordBusy {
				btn = btn.Background(p.BgActive)
			} else if btn.Hovered() {
				btn = btn.Background(p.TechBlueHover)
			}
			btn.Children(func() {
				label := a.t("preview.pdf_password_unlock")
				if st.passwordBusy {
					label = a.t("preview.pdf_password_opening")
				}
				ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
			})
			if btn.Clicked() && !st.passwordBusy {
				a.submitNativePDFPassword(pt)
			}
		})
	})
}

func (a *App) viewNativePDFViewer(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	p := a.palette
	viewer := ui.Box(c.Key(fmt.Sprintf("native-pdf-viewer:%d", pt.ID))).
		Grow(1).FillHeight().Clip().Background(p.BgSidebar).
		Draw(func(p *ui.Painter, r ui.Rect) {
			dpr := p.Scale()
			if r.W > 0 && r.H > 0 && (r.W != st.viewW || r.H != st.viewH || math.Abs(float64(dpr-st.viewDPR)) > 0.002) {
				st.viewDPR = dpr
				if st.recomputeLayout(r.W, r.H) {
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			}
			if st.layoutValid {
				if _, changed := st.updateCurrentPageFromScroll(); changed {
					a.syncNativePDFToolbar(pt)
					if a.win != nil {
						a.win.Invalidate()
					}
				}
			}
			a.nativePDFEnsureVisible(pt, st)
		})
	viewer.Children(func() {
		ui.Scroll(c.Key(fmt.Sprintf("native-pdf-scroll:%d", pt.ID))).
			Fill().TrackScroll(&st.scroll).Children(func() {
			h := st.totalH
			if h < 1 {
				h = 1
			}
			el := ui.Box(c.Key(fmt.Sprintf("native-pdf-content:%d", pt.ID))).
				FillWidth().Height(h).Focusable().
				Role(ui.RoleImage).Label(pt.Title())
			if st.focusRequest {
				st.focusRequest = false
				el = el.Focus()
			}
			el = el.HandleInput(func(ev ui.InputEvent) bool {
				return a.nativePDFInput(pt, st, c, ev)
			})
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				a.viewNativePDFCanvasDraw(p, r, pt, st)
			})
		})
	})
}

func (a *App) viewNativePDFCanvasDraw(p *ui.Painter, r ui.Rect, pt *PreviewTab, st *nativePDFState) {
	if st == nil || !st.layoutValid || st.pageCount == 0 {
		return
	}
	viewTop := st.scroll.Y
	viewBottom := st.scroll.Y + st.viewH
	for i := 0; i < st.pageCount; i++ {
		py := st.pageY[i]
		ph := st.pageH[i]
		if py+ph < viewTop || py > viewBottom {
			continue
		}
		px := st.pageX[i]
		pw := st.pageW[i]
		dest := ui.Rect{X: r.X + px, Y: r.Y + py, W: pw, H: ph}
		pg := &st.pages[i]
		// Soft page shadow + paper sheet.
		p.Fill(ui.Rect{X: dest.X + 1, Y: dest.Y + 3, W: dest.W, H: dest.H}, ui.RGBA(0, 0, 0, 34.0/255.0), 3)
		p.Fill(dest, ui.RGBA(255, 255, 255, 1), 2)
		if pg.bmp != nil {
			p.Image(pg.bmp, dest, ui.FillBox)
		} else {
			p.Fill(dest, ui.RGBA(128, 128, 128, 24.0/255.0), 2)
			if pg.failed {
				p.Text(dest.X+14, dest.Y+28, a.tf("preview.pdf_page_failed", i+1), 12, a.palette.TextMuted)
			}
		}
		// Text selection highlight.
		if rects := st.selectionRectsForPage(i); len(rects) > 0 {
			for _, rr := range rects {
				p.Fill(ui.Rect{
					X: dest.X + float32(rr.X)*st.scale,
					Y: dest.Y + float32(rr.Y)*st.scale,
					W: float32(rr.W) * st.scale,
					H: float32(rr.H) * st.scale,
				}, ui.RGBA(76, 123, 240, 88.0/255.0), 1)
			}
		}
		// Search match highlights.
		if list := st.searchByPage[i]; len(list) > 0 {
			for _, mi := range list {
				if mi < 0 || mi >= len(st.searchMatches) {
					continue
				}
				m := st.searchMatches[mi]
				col := ui.RGBA(255, 196, 0, 105.0/255.0)
				if mi == st.searchIdx {
					col = ui.RGBA(76, 123, 240, 130.0/255.0)
				}
				for _, rr := range m.rects {
					p.Fill(ui.Rect{
						X: dest.X + float32(rr.X)*st.scale,
						Y: dest.Y + float32(rr.Y)*st.scale,
						W: float32(rr.W) * st.scale,
						H: float32(rr.H) * st.scale,
					}, col, 1)
				}
			}
		}
	}
}

func (a *App) viewNativePDFSidebar(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	p := a.palette
	panel := ui.Column(c.Key(fmt.Sprintf("native-pdf-side:%d", pt.ID))).
		Width(nativePDFSideWidth).FillHeight().Shrink(0).
		Background(p.BgSidebar).BorderWidth(0, 0, 0, 1).BorderColor(p.BorderSubtle)
	panel.Children(func() {
		tabs := ui.Row(c.Key(fmt.Sprintf("native-pdf-side-tabs:%d", pt.ID))).
			FillWidth().Height(34).Padding(4).Gap(4).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
		tabs.Children(func() {
			a.nativePDFSideTabButton(c, pt, st, nativePDFSideThumbs, theme.IconGridDots, a.t("preview.pdf_thumbs"))
			a.nativePDFSideTabButton(c, pt, st, nativePDFSideOutline, theme.IconOutline, a.t("preview.pdf_outline"))
		})
		switch st.sideTab {
		case nativePDFSideOutline:
			a.viewNativePDFOutline(c, pt, st)
		default:
			a.viewNativePDFThumbs(c, pt, st)
		}
	})
}

func (a *App) nativePDFSideTabButton(c *ui.Context, pt *PreviewTab, st *nativePDFState, tab nativePDFSideTab, icon *ui.SVG, tip string) {
	p := a.palette
	b := ui.Box(c.Key(fmt.Sprintf("native-pdf-side-tab:%d:%d", pt.ID, tab))).
		Grow(1).Height(26).Radius(5).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip)
	if st.sideTab == tab {
		b = b.Background(p.BgActive)
	} else if b.Hovered() {
		b = b.Background(p.BgHover)
	}
	a.glassTooltip(c, b, tip)
	col := p.TextSecondary
	if st.sideTab == tab {
		col = p.TextPrimary
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
	if b.Clicked() {
		st.sideTab = tab
		a.nativePDFInvalidate()
	}
}

func (a *App) viewNativePDFThumbs(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	if st.pageCount <= 0 {
		return
	}
	sideH := st.viewH - 34
	if sideH < 100 {
		sideH = 100
	}
	rowH := nativePDFThumbRowHeight
	start := int(st.sideScroll.Y / rowH)
	if start < 0 {
		start = 0
	}
	visible := int(sideH/rowH) + 2
	end := start + visible
	if end > st.pageCount {
		end = st.pageCount
	}
	if start >= st.pageCount {
		start = st.pageCount - 1
		end = st.pageCount
	}
	ui.Scroll(c.Key(fmt.Sprintf("native-pdf-thumbs:%d", pt.ID))).
		Fill().TrackScroll(&st.sideScroll).Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			if start > 0 {
				ui.Box(c).Height(float32(start) * rowH)
			}
			for i := start; i < end; i++ {
				a.nativePDFRequestThumb(pt, st, i)
				label := fmt.Sprintf("%d", i+1)
				item := ui.Column(c.Key(fmt.Sprintf("native-pdf-thumb:%d:%d", pt.ID, i))).
					FillWidth().Height(rowH - 8).AlignItems(ui.Center).Justify(ui.Center).Gap(4).
					Padding(4).Radius(6).Cursor(ui.CursorPointer).Role(ui.RoleButton).
					Label(a.tf("preview.pdf_thumbnail", i+1))
				if i == st.currentPage {
					item = item.Background(a.palette.BgActive).Border(1, a.palette.AccentInfo)
				} else if item.Hovered() {
					item = item.Background(a.palette.BgHover)
				}
				item.Children(func() {
					thumbBox := ui.Box(c).Width(88).Height(rowH - 30).AlignItems(ui.Center).Justify(ui.Center)
					pg := &st.pages[i]
					if pg.thumb != nil {
						thumbBox.Children(func() {
							ui.Image(c, pg.thumb).Fit(ui.Contain).Fill()
						})
					} else {
						thumbBox = thumbBox.Background(ui.RGBA(128, 128, 128, 22.0/255.0)).Radius(3)
					}
					ui.Text(c, label).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(a.palette.TextMuted)
				})
				if item.Clicked() {
					a.nativePDFJumpToPage(pt, st, i)
				}
			}
			if end < st.pageCount {
				ui.Box(c).Height(float32(st.pageCount-end) * rowH)
			}
		})
	})
}

func (a *App) viewNativePDFOutline(c *ui.Context, pt *PreviewTab, st *nativePDFState) {
	p := a.palette
	ui.Scroll(c.Key(fmt.Sprintf("native-pdf-outline:%d", pt.ID))).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(8, 8, 24, 8).Gap(2).Children(func() {
			if st.outlineLoading && !st.outlineLoaded {
				ui.Text(c, a.t("preview.pdf_loading")).FontSize(12).TextColor(p.TextMuted).Padding(4, 6)
				return
			}
			if len(st.outline) == 0 {
				ui.Text(c, a.t("preview.pdf_no_outline")).FontSize(12).TextColor(p.TextMuted).Padding(4, 6)
				return
			}
			var walk func(items []pdfnative.OutlineItem, depth int)
			walk = func(items []pdfnative.OutlineItem, depth int) {
				for _, it := range items {
					title := it.Title
					if title == "" {
						title = a.t("preview.pdf_untitled_outline")
					}
					indent := float32(6 + depth*12)
					item := ui.ButtonBase(c).FillWidth().Height(26).Padding(0, 6).Radius(5).
						AlignItems(ui.Center).Justify(ui.Start).Label(title)
					if item.Hovered() {
						item.Background(p.BgHover)
					}
					item.Children(func() {
						ui.Text(c, title).FontSize(12).TextColor(p.TextSecondary).
							SingleLine().PaddingLeft(indent).Grow(1).MinWidth(0)
					})
					if item.Clicked() && it.Page >= 0 {
						a.nativePDFJumpToPage(pt, st, it.Page)
					}
					walk(it.Children, depth+1)
				}
			}
			walk(st.outline, 0)
		})
	})
}
