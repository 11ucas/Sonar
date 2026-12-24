package mainwin

import (
	"fmt"
	"path/filepath"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSidebarAppResourceRow(c *ui.Context, t *Tab) {
	if !a.appResourcesSectionVisible() {
		return
	}
	p := a.palette
	label := a.appResourceLabel()
	active := t != nil && t.appResourceView()
	denied := a.appResourceDisc.PermissionDenied

	row := ui.Row(c.Key("sidebar:appres:wechat")).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetText = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	if denied {
		a.glassTooltip(c, row, a.t("app_resources.permission_hint"))
	}
	row.Children(func() {
		ui.Icon(c, theme.IconChat).Size(15, 15).TextColor(textCol)
		ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if denied {
			ui.Icon(c, theme.IconWarning).Size(12, 12).TextColor(p.TextMuted)
		}
	})
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("menu.open_new_tab")).Chosen() {
			a.openAppResourceInNewTab(a.activeDirPaneID)
		}
		a.appendOpenInNewWindowItem(m, NewAppResourceWindowTarget())
		canSplit := a.dirPaneCount() < maxDirPanes
		if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
			a.splitDirWithAppResourceAtZone(a.activeDirPaneID, DropZoneRight)
		}
		if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
			a.splitDirWithAppResourceAtZone(a.activeDirPaneID, DropZoneBottom)
		}
		m.Separator()
		if m.Item(a.t("app_resources.refresh")).Chosen() {
			a.refreshAppResourceDiscovery()
			a.rescanVisibleAppResourceTabs()
		}
	}, a.contextMenuOptions())
	if row.Clicked() {
		if t != nil {
			a.navigateAppResource(t, true)
		}
		if denied && a.effectivePlatform() == "darwin" {
			a.requestAppResourcePermission()
		}
	}
}

func (a *App) appResourceTypeOrder() []appresources.Filter {
	return []appresources.Filter{
		appresources.FilterAll,
		appresources.FilterFiles,
		appresources.FilterImages,
		appresources.FilterVideos,
	}
}

func (a *App) appResourceFilterLabel(f appresources.Filter) string {
	switch f {
	case appresources.FilterFiles:
		return a.t("app_resources.filter_files")
	case appresources.FilterImages:
		return a.t("app_resources.filter_images")
	case appresources.FilterVideos:
		return a.t("app_resources.filter_videos")
	default:
		return a.t("app_resources.filter_all")
	}
}

func (a *App) appResourceFilterKey(f appresources.Filter) string {
	return filepath.Clean(string(f))
}

func (a *App) setAppResourceFilter(t *Tab, f appresources.Filter) {
	if t == nil || !t.appResourceView() {
		return
	}
	f = normalizeAppResourceFilter(f)
	if normalizeAppResourceFilter(t.AppResourceFilter) == f {
		return
	}
	t.AppResourceMenuOpen = false
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	t.AppResourceFilter = f
	a.applyAppResourceFilterAndSections(t, true)
	if t == a.curTab() {
		a.syncPreviewForTab(t)
	}
}

func (a *App) buildAppResourceFilterMenu(m *ui.Menu, t *Tab) {
	if t == nil || !t.appResourceView() {
		return
	}
	cur := normalizeAppResourceFilter(t.AppResourceFilter)
	for _, opt := range a.appResourceTypeOrder() {
		f := opt
		if m.Item(a.appResourceFilterLabel(f)).Radio(cur == f).Chosen() {
			a.setAppResourceFilter(t, f)
		}
	}
}

func (a *App) viewAppResourceFilterCapsule(c *ui.Context, pane *DirPane, t *Tab, hidden bool) {
	if t == nil || pane == nil || !t.appResourceView() {
		return
	}
	p := a.palette
	prefs := c.Preferences()
	cur := normalizeAppResourceFilter(t.AppResourceFilter)
	label := a.appResourceFilterLabel(cur)
	btn := ui.Row(c.Key(fmt.Sprintf("appres-filter-capsule:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Radius(99).
		AlignItems(ui.Center).Gap(5)
	state := topbarControlDefault
	if !hidden {
		btn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
		a.glassTooltip(c, btn, a.t("app_resources.filter_tip"))
		if t.AppResourceMenuOpen {
			state = topbarControlNeutralActive
		} else if btn.Hovered() {
			state = topbarControlHover
		}
	}
	style := topbarControlStyleFor(p, prefs, state)
	fg := btn.AnimateColor("appres-filter-fg", style.foreground, hoverColorAnim)
	btn = a.styleTopbarGlassSurface(c, btn, style.surface, topbarControlGlassMaterialFor(p, state, !hidden), true)
	btn.Children(func() {
		ui.Icon(c, theme.IconFilter).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
		a.viewAnimatedChevron(c, fmt.Sprintf("appres-filter-chevron:%d", pane.ID), !hidden && t.AppResourceMenuOpen, 11, p.TextMuted)
	})
	if !hidden {
		opts := a.featureMenuButtonOptions()
		opts.Open = &t.AppResourceMenuOpen
		opts.At = ui.AnchorBottomEnd
		opts.Self = ui.AnchorTopEnd
		btn.PopoverMenuButton(func(m *ui.Menu) {
			a.buildAppResourceFilterMenu(m, t)
		}, opts)
	}
}

func (a *App) viewAppResourceSectionHeader(c *ui.Context, key, title string, count int, topPad float32) {
	p := a.palette
	label := fmt.Sprintf("%s · %d", title, count)
	ui.Row(c.Key(key)).FillWidth().Height(28+topPad).Padding(topPad, fileListRowPadX, 2, fileListRowPadX).
		AlignItems(ui.End).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) viewAppResourceTag(c *ui.Context, label, tip string) {
	p := a.palette
	pill := ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgActive).Shrink(0)
	if tip != "" {
		a.glassTooltip(c, pill, tip)
	}
	pill.Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) viewAppResourceUnsupportedTag(c *ui.Context) {
	a.viewAppResourceTag(c, a.t("app_resources.unsupported_preview"), "")
}

func (a *App) viewAppResourceThumbnailOnlyTag(c *ui.Context) {
	a.viewAppResourceTag(c, a.t("app_resources.thumbnail_only"), a.t("app_resources.thumbnail_only_tip"))
}

func (a *App) viewAppResourceListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, reveal bool) {
	p := a.palette
	listCol := ui.Column(c.Key("appres:list-content")).Grow(1).FillWidth()
	if reveal {
		listCol.Transition(contentRevealTransition)
	}
	listCol.Children(func() {
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := a.recentFileListColumns(header)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Time {
				ui.Text(c, a.t("pane.col_modified")+" ↓").FontSize(11.5).TextColor(p.TextSecondary).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})

		rows := t.AppResourceListRows
		t.ListState.EndReached = nil
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false

		listEl := ui.List(c.Key("appres:sectioned-list"), &t.ListState, len(rows), func(rowIdx int) {
			if rowIdx < 0 || rowIdx >= len(rows) {
				return
			}
			r := rows[rowIdx]
			if r.IsHeader {
				topPad := float32(6)
				if rowIdx == 0 {
					topPad = 2
				}
				sec := appResourceSection{}
				if r.SectionIdx >= 0 && r.SectionIdx < len(t.AppResourceSections) {
					sec = t.AppResourceSections[r.SectionIdx]
				}
				a.viewAppResourceSectionHeader(c, fmt.Sprintf("appres:sec:%s", sec.Key), sec.Title, sec.Count, topPad)
				return
			}
			idx := r.EntryIdx
			if idx < 0 || idx >= len(t.Filtered) {
				return
			}
			ent := t.Filtered[idx]
			item, _ := t.appResourceItem(ent.Path)
			selected := t.isPathSelected(ent.Path, idx)
			multiActive := len(t.SelectedSet) > 1

			row := a.attachEntryDrag(
				ui.Row(c.Key("appres:row:"+ent.Path)).FillWidth().Height(44).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, idx,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: idx, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			sourcePath := item.Path
			if sourcePath == "" {
				sourcePath = ent.Path
			}
			a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, sourcePath))
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if row.Hovered() {
				row.Background(p.BgHover)
			}
			row.Children(func() {
				if multiActive {
					chk := ui.Box(c).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(9.5).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderDefault)
					}
				}
				a.viewEntryRowIcon(c, ent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						if item.Encrypted {
							a.viewAppResourceUnsupportedTag(c)
						} else if item.ThumbnailOnly {
							a.viewAppResourceThumbnailOnlyTag(c)
						}
					})
					ui.Text(c, a.appResourceTypeLabel(item)).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if cols.Size {
					sizeTxt := "--"
					if size, ok := a.entryDisplaySize(ent); ok {
						sizeTxt = formatSize(size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
				if cols.Time {
					ui.Text(c, a.tr.CalendarTime(item.ModTime, a.recentNow())).FontSize(12).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
			})
			if a.handleEntryClick(c, row, t, idx, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight+2, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		listEl.ClipInset(topOffset+fileListHeaderHeight, 0, 0, 0, 0)
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
		if pendingAction != nil {
			pendingAction()
		}
	})
}

type appResourceGridRow struct {
	Header     bool
	SectionIdx int
	Start      int
	Count      int
	LoadThumbs bool
}

func (a *App) viewAppResourceGridResults(c *ui.Context, t *Tab, _ *dirPaneDragState, topOffset float32, gridHost ui.Element) {
	syncLoad := a.win == nil
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false

	cols, colGap := a.gridColumnMetrics(t, gridHost, 0)
	if cols < 1 {
		cols = 1
	}
	t.GridState.cols = cols
	viewportH := t.appResourceGridViewportH
	if b := gridHost.Bounds(); b.H > 0 {
		viewportH = b.H
	}
	if viewportH <= 0 {
		viewportH = 700
	}
	scrollY := max(t.gridScroll.Y, 0)
	const thumbOverscan float32 = 120
	visibleFrom := scrollY - thumbOverscan
	visibleTo := scrollY + viewportH + thumbOverscan
	rowY := float32(4 + topOffset)
	rows := make([]appResourceGridRow, 0, len(t.AppResourceSections)+len(t.Filtered)/cols+1)
	for secIdx, sec := range t.AppResourceSections {
		headerH := float32(28)
		if secIdx > 0 {
			headerH += 8
		}
		headerVisible := rowY+headerH >= visibleFrom && rowY <= visibleTo
		rows = append(rows, appResourceGridRow{Header: true, SectionIdx: secIdx, LoadThumbs: headerVisible})
		rowY += headerH + gridColMinGap
		for offset := 0; offset < sec.Count; offset += cols {
			count := min(cols, sec.Count-offset)
			visible := rowY+gridItemHeight >= visibleFrom && rowY <= visibleTo
			rows = append(rows, appResourceGridRow{SectionIdx: secIdx, Start: sec.Start + offset, Count: count, LoadThumbs: visible})
			rowY += gridItemHeight + gridColMinGap
		}
	}

	gridEl := ui.List(c.Key("appres:sectioned-grid"), &t.GridState.ListState, len(rows), func(rowIdx int) {
		if rowIdx < 0 || rowIdx >= len(rows) {
			return
		}
		r := rows[rowIdx]
		if r.Header {
			sec := appResourceSection{}
			if r.SectionIdx >= 0 && r.SectionIdx < len(t.AppResourceSections) {
				sec = t.AppResourceSections[r.SectionIdx]
			}
			topPad := float32(8)
			if r.SectionIdx == 0 {
				topPad = 0
			}
			a.viewAppResourceSectionHeader(c, fmt.Sprintf("appres:grid-sec:%s", sec.Key), sec.Title, sec.Count, topPad)
			return
		}
		ui.Row(c).Gap(colGap).FillWidth().Children(func() {
			for offset := 0; offset < r.Count; offset++ {
				idx := r.Start + offset
				if idx < 0 || idx >= len(t.Filtered) {
					break
				}
				ent := t.Filtered[idx]
				item, _ := t.appResourceItem(ent.Path)
				a.viewGridTile(c, gridTileSpec{
					key:               "appres:grid:" + ent.Path,
					tab:               t,
					idx:               idx,
					ent:               ent,
					selected:          t.isPathSelected(ent.Path, idx),
					multiActive:       multiActive,
					pendingAction:     &pendingAction,
					itemRects:         &itemRects,
					anyItemInteracted: &anyItemInteracted,
					syncLoad:          syncLoad,
					tooltip:           true,
					fixedWidth:        gridItemMinWidth,
					unsupported:       item.Encrypted,
					thumbnailOnly:     item.ThumbnailOnly,
					skipThumb:         !r.LoadThumbs,
				})
			}
		})
	}).Grow(1).FillWidth().Gap(gridColMinGap).Padding(4+topOffset, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	if b := gridEl.Bounds(); b.H > 0 {
		t.appResourceGridViewportH = b.H
	}
	gridEl.TrackScroll(&t.gridScroll)
	if gridEl.Pressed() {
		a.focusPaneForTab(t)
	}
	gridEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, gridEl, &t.gridScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewAppResourceErrorState(c *ui.Context, t *Tab, permission bool) {
	p := a.palette
	title := a.t("app_resources.load_failed_title")
	desc := t.AppResourceError
	if permission {
		title = a.t("app_resources.permission_title")
		desc = a.t("app_resources.permission_desc")
	}
	if desc == "" {
		desc = a.t("app_resources.load_failed_desc")
	}
	ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c.Key("appres:error-state")).MaxWidth(380).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Box(c).Size(56, 56).Radius(16).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconWarning).Size(26, 26).TextColor(p.TextMuted)
			})
			ui.Text(c, title).FontSize(14).FontWeight(500).TextColor(p.TextSecondary).TextAlign(ui.Center)
			ui.Text(c, desc).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if permission && a.effectivePlatform() == "darwin" {
					grant := a.glassActionButton(c, "appres:grant", a.t("app_resources.permission_grant"), glassControlAccent)
					if grant.Clicked() {
						a.requestAppResourcePermission()
					}
				}
				retry := a.glassActionButton(c, "appres:retry", a.t("app_resources.retry"), glassControlNeutral)
				if retry.Clicked() {
					a.loadAppResourceItems(t, false)
				}
			})
		})
	})
}
