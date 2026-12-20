package mainwin

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// delayedSkeleton is updated on the UI thread, including the reveal callback.
type delayedSkeleton struct {
	visible    bool
	generation uint64
	stop       func()
}

func (s *delayedSkeleton) reset() {
	s.generation++
	if s.stop != nil {
		s.stop()
		s.stop = nil
	}
	s.visible = false
}

func (a *App) delaySkeleton(s *delayedSkeleton, onReveal func()) {
	s.reset()
	generation := s.generation
	reveal := func() {
		if s.generation != generation {
			return
		}
		s.stop = nil
		s.visible = true
		if onReveal != nil {
			onReveal()
		}
	}
	if a.scheduleSkeletonFn != nil {
		s.stop = a.scheduleSkeletonFn(skeletonRevealDelay, reveal)
	} else if win := a.win; win != nil {
		timer := time.AfterFunc(skeletonRevealDelay, func() { win.Update(reveal) })
		s.stop = func() { timer.Stop() }
	}
}

func (t *Tab) browsingSkeletonVisible() bool {
	if t.CategoryID != "" {
		return t.CategoryLoading && t.categorySkeleton.visible
	}
	return t.DirLoading && t.dirSkeleton.visible
}

func (t *Tab) browsingResultsPending() bool {
	if t.CategoryID != "" {
		return t.CategoryLoading || t.categoryFilterTimer != nil
	}
	return t.DirLoading || t.directorySearching() && t.s3Next != "" && t.s3PageErr == ""
}

// skeletonColors returns the monochrome base and shimmer highlight colors
// tuned for both Dark and Light palettes.
func (a *App) skeletonColors() (base, highlight ui.Color) {
	if a.palette.Dark {
		return ui.Hex("#1C1E23"), ui.Hex("#2C303A")
	}
	return ui.Hex("#E9ECEF"), ui.Hex("#F7F8FA")
}

// skeletonBar renders a rounded monochrome skeleton placeholder with a subtle
// synchronized shimmer sweep (automatically degrading to a static block under
// OS ReduceMotion).
func (a *App) skeletonBar(c *ui.Context, radius float32) ui.Element {
	base, hi := a.skeletonColors()
	el := ui.Box(c).Radius(radius)
	el.Draw(func(painter *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		painter.Fill(r, base, radius)
		if painter.Preferences().ReduceMotion {
			return
		}
		painter.AnimationFrame()
		const periodMs = 1500
		phase := float32(painter.Now().UnixMilli()%periodMs) / float32(periodMs)
		bandW := max(r.W*0.65, 120)
		// Synchronize the sweep across the window so rows shimmer as one calm wave.
		const virtualSpan = float32(1100)
		waveX := phase*(virtualSpan+bandW) - bandW
		if r.X > virtualSpan {
			waveX = r.X + phase*(r.W+bandW) - bandW
		}
		if waveX+bandW < r.X || waveX > r.X+r.W {
			return
		}
		painter.Clip(r, radius, func() {
			band := ui.Rect{X: waveX, Y: r.Y, W: bandW, H: r.H}
			painter.FillGradient(band, ui.LinearGradient{
				Angle: 90,
				Stops: []ui.GradientStop{
					{Color: transparentOf(hi), At: 0},
					{Color: hi, At: 0.5},
					{Color: transparentOf(hi), At: 1},
				},
			}, 0)
		})
	})
	return el
}

// --- Sidebar Skeletons ---

func (a *App) viewSidebarFavoritesSkeleton(c *ui.Context) {
	widths := []float32{78, 96, 86, 68}
	for _, w := range widths {
		ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Children(func() {
			a.skeletonBar(c, 4).Size(15, 15)
			a.skeletonBar(c, 4).Width(w).Height(11)
		})
	}
}

func (a *App) viewSidebarCountPillSkeleton(c *ui.Context) {
	a.skeletonBar(c, 4).Size(24, 15)
}

// --- Folder Pane Skeletons (List / Grid / Tree / Incremental) ---

func (a *App) viewFolderSkeleton(c *ui.Context, t *Tab) {
	switch a.effectiveViewMode(t) {
	case ViewGrid:
		a.viewGridSkeleton(c, t)
	case ViewTree:
		a.viewTreeSkeleton(c)
	default:
		a.viewListSkeleton(c, t.CategoryID == "")
	}
}

func (a *App) viewSkeletonColumnHeader(c *ui.Context, showAdded bool, tree bool) fileListColumns {
	p := a.palette
	header := ui.Row(c.Key("folder:column-header")).AlignSelf(ui.Stretch).Height(26).MarginRight(filePaneEdgeInset).PaddingX(fileListRowPadX).AlignItems(ui.Center).
		Gap(fileListColumnGap).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
	cols := a.fileListColumns(header, showAdded, tree)
	header.Children(func() {
		ui.Text(c, a.t("pane.col_name")).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
		if cols.Size {
			ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
		}
		if cols.Added {
			ui.Text(c, a.t("pane.col_added")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListAddedColumnWidth).Shrink(0).TextAlign(ui.End)
		}
	})
	return cols
}

func (a *App) viewListSkeleton(c *ui.Context, showAdded bool) {
	cols := a.viewSkeletonColumnHeader(c, showAdded, false)
	rows := []struct {
		namePct float32
		hasTag  bool
		sizeW   float32
		timeW   float32
	}{
		{46, false, 24, 52},
		{62, false, 24, 56},
		{38, false, 24, 48},
		{72, true, 46, 58},
		{54, true, 40, 50},
		{66, true, 48, 54},
		{44, false, 38, 60},
		{58, true, 44, 52},
		{50, true, 42, 48},
		{68, true, 50, 56},
		{42, false, 36, 50},
	}
	ui.Column(c).Grow(1).FillWidth().Padding(4, 0).Gap(2).Clip().Children(func() {
		for _, spec := range rows {
			a.viewListSkeletonRow(c, spec.namePct, spec.hasTag, spec.sizeW, spec.timeW, cols)
		}
	})
}

func (a *App) viewListSkeletonRow(c *ui.Context, namePct float32, hasTag bool, sizeW, timeW float32, cols fileListColumns) {
	ui.Row(c).AlignSelf(ui.Stretch).Height(32).MarginRight(filePaneEdgeInset).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Children(func() {
		a.skeletonBar(c, 4).Size(15, 15).Shrink(0)
		ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Box(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Children(func() {
				a.skeletonBar(c, 4).WidthPercent(namePct).Height(11)
			})
			if hasTag {
				a.skeletonBar(c, 99).Width(46).Height(16).Shrink(0)
			}
		})
		if cols.Size {
			ui.Box(c).Width(fileListSizeColumnWidth).Shrink(0).AlignItems(ui.End).Children(func() {
				a.skeletonBar(c, 4).Width(sizeW).Height(10)
			})
		}
		if cols.Added {
			a.viewAddedTimeSkeleton(c, timeW, 10)
		}
	})
}

func (a *App) viewCategoryLoadMoreSkeleton(c *ui.Context, cols fileListColumns) {
	ui.Column(c).FillWidth().Padding(2, 0).Gap(2).Children(func() {
		a.viewListSkeletonRow(c, 58, true, 44, 54, cols)
		a.viewListSkeletonRow(c, 46, true, 38, 48, cols)
		a.viewListSkeletonRow(c, 64, true, 48, 52, cols)
	})
}

func (a *App) viewGridSkeleton(c *ui.Context, t *Tab) {
	titleWidths := []float32{74, 60, 82, 66, 70, 56, 78, 64, 72, 62, 80, 68}
	subWidths := []float32{44, 38, 48, 40, 46, 36, 42, 44, 38, 46, 40, 42}
	_, colGap := a.gridColumnMetrics(t, ui.Element{}, 0)
	ui.Row(c).Grow(1).FillWidth().Wrap().Padding(10, filePaneEdgeInset, 10, 0).GapX(colGap).GapY(gridColMinGap).AlignItems(ui.Start).Clip().Children(func() {
		for i := range titleWidths {
			tw, sw := titleWidths[i], subWidths[i]
			ui.Column(c).Width(gridItemMinWidth).Height(gridItemHeight).Padding(4).Gap(4).
				AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(gridIconFrameWidth, gridIconFrameHeight).AlignItems(ui.Center).
					Justify(ui.Center).Children(func() {
					a.skeletonBar(c, 14).Size(gridIconSize, gridIconSize)
				})
				ui.Column(c).Height(gridNameSlotHeight).Gap(3).AlignItems(ui.Center).
					Justify(ui.Center).Children(func() {
					a.skeletonBar(c, 4).WidthPercent(tw).Height(10)
					a.skeletonBar(c, 4).WidthPercent(tw * 0.7).Height(10)
				})
				a.skeletonBar(c, 4).WidthPercent(sw).Height(8)
			})
		}
	})
}

func (a *App) viewTreeSkeleton(c *ui.Context) {
	p := a.palette
	cols := a.viewSkeletonColumnHeader(c, true, true)
	rows := []struct {
		depth   int
		namePct float32
		hasTag  bool
		sizeW   float32
		timeW   float32
	}{
		{0, 44, false, 24, 52},
		{1, 56, false, 24, 50},
		{2, 62, true, 44, 54},
		{2, 48, true, 38, 48},
		{1, 52, true, 46, 56},
		{0, 38, false, 24, 50},
		{1, 60, true, 42, 52},
		{1, 50, true, 40, 48},
		{0, 66, true, 48, 58},
		{0, 54, true, 40, 52},
		{0, 46, false, 36, 48},
	}
	ui.Column(c).Grow(1).FillWidth().Padding(4, 0).Gap(2).Clip().Children(func() {
		for _, spec := range rows {
			ui.Row(c).AlignSelf(ui.Stretch).Height(32).MarginRight(filePaneEdgeInset).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Row(c).FillHeight().Shrink(0).AlignItems(ui.Center).Children(func() {
						for d := 0; d < spec.depth; d++ {
							ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
								ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
							})
						}
						ui.Box(c).Size(16, 16)
					})
					a.skeletonBar(c, 4).Size(15, 15).Shrink(0)
					ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Box(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Children(func() {
							a.skeletonBar(c, 4).WidthPercent(spec.namePct).Height(11)
						})
						if spec.hasTag {
							a.skeletonBar(c, 99).Width(44).Height(16).Shrink(0)
						}
					})
				})
				if cols.Size {
					ui.Box(c).Width(fileListSizeColumnWidth).Shrink(0).AlignItems(ui.End).Children(func() {
						a.skeletonBar(c, 4).Width(spec.sizeW).Height(10)
					})
				}
				if cols.Added {
					a.viewAddedTimeSkeleton(c, spec.timeW, 10)
				}
			})
		}
	})
}

func (a *App) viewTreeChildLoadingSkeletonRow(c *ui.Context, depth int, variant int, cols fileListColumns) {
	p := a.palette
	widths := []float32{54, 42}
	namePct := widths[variant%len(widths)]
	ui.Row(c).FillWidth().Height(28).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Row(c).FillHeight().Shrink(0).AlignItems(ui.Center).Children(func() {
				for d := 0; d < depth; d++ {
					ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
						ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
					})
				}
				ui.Box(c).Size(16, 16)
			})
			a.skeletonBar(c, 4).Size(14, 14).Shrink(0)
			ui.Box(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Start).Children(func() {
				a.skeletonBar(c, 4).WidthPercent(namePct).Height(10)
			})
		})
		if cols.Size {
			ui.Box(c).Width(fileListSizeColumnWidth).Shrink(0).AlignItems(ui.End).Children(func() {
				a.skeletonBar(c, 4).Width(36).Height(9)
			})
		}
		if cols.Added {
			a.viewAddedTimeSkeleton(c, 46, 9)
		}
	})
}

func (a *App) viewAddedTimeSkeleton(c *ui.Context, width, height float32) {
	ui.Box(c).Width(fileListAddedColumnWidth).Shrink(0).AlignItems(ui.End).Children(func() {
		a.skeletonBar(c, 4).Width(width).Height(height)
	})
}

// --- Preview Pane Skeletons ---

func (a *App) viewPreviewStartupSkeleton(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Padding(20, 18).Gap(14).AlignItems(ui.Start).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			a.skeletonBar(c, 10).Size(44, 44)
			ui.Column(c).Grow(1).Gap(7).Children(func() {
				a.skeletonBar(c, 4).WidthPercent(62).Height(13)
				a.skeletonBar(c, 4).WidthPercent(38).Height(10)
			})
		})
		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
		ui.Column(c).FillWidth().Gap(9).Children(func() {
			a.skeletonBar(c, 4).WidthPercent(94).Height(11)
			a.skeletonBar(c, 4).WidthPercent(86).Height(11)
			a.skeletonBar(c, 4).WidthPercent(72).Height(11)
			a.skeletonBar(c, 8).FillWidth().Height(120)
			a.skeletonBar(c, 4).WidthPercent(90).Height(11)
			a.skeletonBar(c, 4).WidthPercent(64).Height(11)
		})
		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, w := range []float32{64, 46, 54, 42} {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					a.skeletonBar(c, 4).Width(64).Height(10)
					ui.Box(c).Grow(1).AlignItems(ui.End).Children(func() {
						a.skeletonBar(c, 4).WidthPercent(w).Height(10)
					})
				})
			}
		})
	})
}

func (a *App) viewPreviewWebViewSkeleton(c *ui.Context, pluginID string) {
	p := a.palette
	ov := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(p.BgCanvas).ZIndex(10)

	ov.Children(func() {
		switch pluginID {
		case "sonar.code", "sonar.json", "builtin.code":
			// Code toolbar + numbered code lines with indentation
			ui.Row(c).FillWidth().Height(36).PaddingX(12).AlignItems(ui.Center).Gap(8).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				a.skeletonBar(c, 5).Width(150).Height(22)
				ui.Spacer(c)
				a.skeletonBar(c, 4).Width(62).Height(12)
			})
			lines := []struct{ indent, pct float32 }{
				{0, 42}, {0, 0}, {0, 58}, {16, 72}, {16, 64}, {32, 54},
				{32, 68}, {16, 36}, {0, 18}, {0, 0}, {0, 52}, {16, 76},
				{16, 60}, {32, 48}, {16, 44}, {0, 22},
			}
			ui.Column(c).Grow(1).FillWidth().Padding(14, 14).Gap(9).Clip().Children(func() {
				for _, ln := range lines {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
						a.skeletonBar(c, 3).Width(22).Height(10)
						ui.Row(c).Grow(1).AlignItems(ui.Center).PaddingLeft(ln.indent).Children(func() {
							if ln.pct > 0 {
								a.skeletonBar(c, 4).WidthPercent(ln.pct).Height(10)
							}
						})
					})
				}
			})
		case "sonar.table", "sonar.excel", "builtin.table":
			// Filter bar + sticky header + tabular rows
			ui.Row(c).FillWidth().Height(36).PaddingX(12).AlignItems(ui.Center).Gap(8).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				a.skeletonBar(c, 5).Width(168).Height(22)
				a.skeletonBar(c, 4).Width(78).Height(11)
			})
			ui.Row(c).FillWidth().Height(30).PaddingX(12).AlignItems(ui.Center).Gap(12).
				Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				a.skeletonBar(c, 4).WidthPercent(24).Height(10)
				a.skeletonBar(c, 4).WidthPercent(30).Height(10)
				a.skeletonBar(c, 4).WidthPercent(20).Height(10)
				a.skeletonBar(c, 4).WidthPercent(16).Height(10)
			})
			ui.Column(c).Grow(1).FillWidth().Clip().Children(func() {
				for i := 0; i < 10; i++ {
					ui.Row(c).FillWidth().Height(30).PaddingX(12).AlignItems(ui.Center).Gap(12).
						BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
						a.skeletonBar(c, 4).WidthPercent(22 + float32((i%3)*4)).Height(10)
						a.skeletonBar(c, 4).WidthPercent(28 + float32(((i+1)%3)*4)).Height(10)
						a.skeletonBar(c, 4).WidthPercent(18 + float32((i%2)*6)).Height(10)
						a.skeletonBar(c, 4).WidthPercent(14 + float32((i%3)*3)).Height(10)
					})
				}
			})
		case "builtin.archive":
			ui.Row(c).FillWidth().Height(34).PaddingX(12).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				a.skeletonBar(c, 4).Width(160).Height(11)
			})
			ui.Column(c).Grow(1).FillWidth().Padding(8, 12).Gap(8).Clip().Children(func() {
				for i, pct := range []float32{48, 62, 54, 70, 44, 58, 66, 50, 40} {
					pad := float32(0)
					if i%3 != 0 {
						pad = 14
					}
					ui.Row(c).FillWidth().Height(24).PaddingLeft(pad).AlignItems(ui.Center).Gap(10).Children(func() {
						a.skeletonBar(c, 4).WidthPercent(pct).Height(10)
						ui.Spacer(c)
						a.skeletonBar(c, 4).Width(42).Height(10)
					})
				}
			})
		case "sonar.word":
			// Centered paper sheet with heading, body lines and table grid
			ui.Row(c).Fill().AlignItems(ui.Start).Justify(ui.Center).Padding(22, 20).Clip().Children(func() {
				ui.Column(c).WidthPercent(72).Grow(1).Background(p.BgElevated).Gap(11).Padding(28, 30).BorderWidth(1).BorderColor(p.BorderSubtle).Children(func() {
					a.skeletonBar(c, 6).WidthPercent(52).Height(18)
					a.skeletonBar(c, 4).WidthPercent(84).Height(11)
					a.skeletonBar(c, 4).WidthPercent(94).Height(11)
					a.skeletonBar(c, 4).WidthPercent(72).Height(11)
					ui.Column(c).FillWidth().Gap(0).Children(func() {
						for i := 0; i < 3; i++ {
							ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(10).PaddingX(8).
								BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
								a.skeletonBar(c, 4).WidthPercent(28).Height(10)
								a.skeletonBar(c, 4).WidthPercent(36).Height(10)
								a.skeletonBar(c, 4).WidthPercent(22).Height(10)
							})
						}
					})
					a.skeletonBar(c, 4).WidthPercent(88).Height(11)
					a.skeletonBar(c, 4).WidthPercent(64).Height(11)
				})
			})
		default:
			// Markdown / PDF / Media / CLI document layout
			ui.Column(c).Fill().Padding(20, 22).Gap(12).Clip().Children(func() {
				a.skeletonBar(c, 5).WidthPercent(58).Height(18)
				a.skeletonBar(c, 4).WidthPercent(34).Height(11)
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				a.skeletonBar(c, 4).WidthPercent(96).Height(11)
				a.skeletonBar(c, 4).WidthPercent(90).Height(11)
				a.skeletonBar(c, 4).WidthPercent(76).Height(11)
				a.skeletonBar(c, 8).FillWidth().Height(140)
				a.skeletonBar(c, 4).WidthPercent(92).Height(11)
				a.skeletonBar(c, 4).WidthPercent(84).Height(11)
				a.skeletonBar(c, 4).WidthPercent(60).Height(11)
			})
		}
	})
}

func (a *App) viewPreviewImageHeroSkeleton(c *ui.Context) {
	a.skeletonBar(c, 9).Fill()
}
