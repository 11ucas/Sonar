package mainwin

import (
	"fmt"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/egoist/mygo/ui"
)

func (a *App) spaceGroupLabel(g spacepkg.Group, count int) string {
	start := g.Start.Local()
	end := g.End.Local()
	var rng string
	if start.Year() == end.Year() && start.YearDay() == end.YearDay() {
		rng = fmt.Sprintf("%s – %s", start.Format("01-02 15:04"), end.Format("15:04"))
	} else {
		rng = fmt.Sprintf("%s – %s", start.Format("01-02 15:04"), end.Format("01-02 15:04"))
	}
	if count == 1 {
		return a.tf("space.group_title_one", rng)
	}
	return a.tf("space.group_title", rng, count)
}

func (a *App) viewSpaceSectionHeader(c *ui.Context, key string, t *Tab, groupIdx, count int, topPad float32) {
	if t == nil || groupIdx < 0 || groupIdx >= len(t.SpaceGroups) {
		return
	}
	p := a.palette
	label := a.spaceGroupLabel(t.SpaceGroups[groupIdx], count)
	ui.Row(c.Key(key)).FillWidth().Height(28+topPad).Padding(topPad, fileListRowPadX, 2, fileListRowPadX).
		AlignItems(ui.End).Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) spaceItemForRow(t *Tab, ent provider.Entry) (spacepkg.Item, bool) {
	if t == nil || t.spaceItemByEntry == nil {
		return spacepkg.Item{}, false
	}
	it, ok := t.spaceItemByEntry[spaceEntryKey(ent.HostID, ent.Path)]
	return it, ok
}

func (a *App) spaceRowSubtitle(t *Tab, ent provider.Entry, it spacepkg.Item) string {
	if it.Kind == spacepkg.KindManaged {
		return a.t("space.managed_subtitle")
	}
	host := a.spaceHostName(ent.HostID)
	parent := a.compactParentPath(ent.HostID, ent.Path)
	if parent != "" {
		return host + " · " + parent
	}
	return host
}

func (a *App) spaceRowStatusText(t *Tab, it spacepkg.Item) (string, ui.Color) {
	st := ""
	if t != nil && t.SpaceStatuses != nil {
		st = t.SpaceStatuses[it.ID]
	}
	switch st {
	case "missing":
		return a.t("space.status_missing"), a.palette.AccentDanger
	case "offline":
		return a.t("space.status_offline"), a.palette.TextMuted
	}
	return "", a.palette.TextMuted
}

func (a *App) viewSpaceListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, reveal bool) {
	p := a.palette
	listCol := ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth()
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
				ui.Text(c, a.t("space.col_added")).FontSize(11.5).TextColor(p.TextSecondary).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})

		rows := t.SpaceRows
		t.ListState.EndReached = nil
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false

		listEl := ui.List(c.Key("space:sectioned-list"), &t.ListState, len(rows), func(rowIdx int) {
			r := rows[rowIdx]
			if r.IsHeader {
				topPad := float32(6)
				if rowIdx == 0 {
					topPad = 2
				}
				a.viewSpaceSectionHeader(c, fmt.Sprintf("space:sec:%d", r.GroupIdx), t, r.GroupIdx, r.Count, topPad)
				return
			}
			idx := r.EntryIdx
			if idx < 0 || idx >= len(t.Filtered) {
				return
			}
			ent := t.Filtered[idx]
			it, _ := a.spaceItemForRow(t, ent)
			selected := t.isPathSelected(ent.Path, idx)
			multiActive := len(t.SelectedSet) > 1
			row := a.attachEntryDrag(
				ui.Row(c.Key("space:row:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(46).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, idx,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: idx, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, ent.Path))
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
				dispName := a.entryDisplayName(ent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, dispName).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						if stText, stCol := a.spaceRowStatusText(t, it); stText != "" {
							ui.Text(c, stText).FontSize(10.5).FontWeight(500).TextColor(stCol).Shrink(0)
						}
					})
					sub := a.spaceRowSubtitle(t, ent, it)
					if sub != "" {
						ui.Text(c, sub).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					}
				})
				if cols.Size {
					sizeTxt := "--"
					if size, ok := a.entryDisplaySize(ent); ok {
						sizeTxt = formatSize(size)
					}
					ui.Text(c, sizeTxt).FontSize(12).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
				}
				if cols.Time {
					ui.Text(c, a.tr.CalendarTime(it.AddedAt, a.recentNow())).FontSize(12).TextColor(p.TextMuted).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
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

func (a *App) viewSpaceGridResults(c *ui.Context, t *Tab, _ *dirPaneDragState, topOffset float32, gridHost ui.Element) {
	syncLoad := a.win == nil
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	scrollEl := ui.Scroll(c.Key("space:sectioned-grid")).Grow(1).FillWidth().ScrollbarStyle(fileTreeScrollbarStyle())
	scrollEl.TrackScroll(&t.gridScroll)
	cols, colGap := a.gridColumnMetrics(t, gridHost, scrollEl.Bounds().W-filePaneEdgeInset)
	t.GridState.cols = cols
	scrollEl.Children(func() {
		ui.Column(c).FillWidth().Padding(4+topOffset, filePaneEdgeInset, filePaneBottomInset, 0).Gap(8).Children(func() {
			flatIdx := 0
			for gi, g := range t.SpaceGroups {
				topPad := float32(8)
				if gi == 0 {
					topPad = 0
				}
				a.viewSpaceSectionHeader(c, fmt.Sprintf("space:grid-sec:%d", gi), t, gi, len(g.Items), topPad)
				startIdx := flatIdx
				ui.Grid(c.Key(fmt.Sprintf("space:grid-group:%d", gi))).FillWidth().Columns(cols).GapX(colGap).GapY(gridColMinGap).JustifyItems(ui.Start).Children(func() {
					for off := range g.Items {
						idx := startIdx + off
						if idx >= len(t.Filtered) {
							break
						}
						ent := t.Filtered[idx]
						a.viewGridTile(c, gridTileSpec{
							key: "space:grid:" + string(ent.HostID) + ":" + ent.Path, tab: t, idx: idx, ent: ent,
							selected: t.isPathSelected(ent.Path, idx), multiActive: multiActive,
							pendingAction: &pendingAction, itemRects: &itemRects, anyItemInteracted: &anyItemInteracted,
							syncLoad: syncLoad, tooltip: true, fixedWidth: gridItemMinWidth,
						})
					}
				})
				flatIdx += len(g.Items)
			}
		})
	})
	if scrollEl.Pressed() {
		a.focusPaneForTab(t)
	}
	scrollEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, scrollEl, &t.gridScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) spaceItemsMutable(items []spacepkg.Item) bool {
	if a.eng == nil || a.eng.Registry == nil {
		return false
	}
	for _, it := range items {
		p, ok := a.eng.Registry.Get(it.HostID)
		if !ok || !p.Capabilities().Writable || p.Kind() == "s3" || p.Capabilities().AndroidShare {
			return false
		}
	}
	return len(items) > 0
}

func (a *App) buildSpaceEntryMenu(m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry) {
	items := a.spaceItemsForEntries(t, selEnts)
	if len(items) == 0 {
		return
	}
	n := len(items)
	multi := n > 1
	mutable := a.spaceItemsMutable(items)

	if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
		a.openSpaceItems(t, items)
	}
	m.Separator()

	copyLbl, cutLbl := a.t("menu.copy"), a.t("menu.cut")
	moveLbl, sendLbl := a.t("space.move"), a.t("space.send")
	deleteLbl, removeLbl := a.t("space.delete"), a.t("menu.remove_from_space")
	if multi {
		copyLbl = a.tf("menu.copy_n", n)
		cutLbl = a.tf("menu.cut_n", n)
		moveLbl = a.tf("space.move_n", n)
		sendLbl = a.tf("space.send_n", n)
		deleteLbl = a.tf("space.delete_n", n)
		removeLbl = a.tf("menu.remove_from_space_n", n)
	}
	if m.Item(copyLbl).Chosen() {
		a.copySpaceItemsToClipboard(items, false)
	}
	if m.Item(cutLbl).Disabled(!mutable).Chosen() {
		a.copySpaceItemsToClipboard(items, true)
	}
	if m.Item(moveLbl).Disabled(!mutable).Chosen() {
		a.OpenSpaceDestinationModal("move", items)
	}
	if m.Item(sendLbl).Chosen() {
		a.OpenSpaceDestinationModal("send", items)
	}
	m.Submenu(a.t("space.compress"), func(sub *ui.Menu) {
		for _, info := range fileops.SupportedArchiveFormats() {
			fi := info
			if sub.Item(fi.Label).Chosen() {
				a.archiveSpaceItems(items, fi.Format)
			}
		}
	})
	m.Separator()
	if m.Item(removeLbl).Chosen() {
		a.removeSpaceItems(items)
	}
	if m.Item(deleteLbl).Danger().Disabled(!mutable).Chosen() {
		a.launchSpaceBatch(spacepkg.ActionDelete, items, "", "")
	}
}

func (a *App) viewSpaceResultModal(c *ui.Context) {
	p := a.palette
	res := a.spaceResult
	if res == nil {
		return
	}
	ui.Column(c).Width(520).Height(420).Padding(18).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, a.spaceResultTitle).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.tf("space.result_summary", res.CompletedCount(), len(res.Items)-res.CompletedCount())).FontSize(11.5).TextColor(p.TextMuted)
			})
			a.viewModalCloseButton(c, "space-result:close", false, func() {
				a.spaceResultOpen = false
				a.spaceResult = nil
			})
		})
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for i, r := range res.Items {
					row := ui.Row(c.Key(fmt.Sprintf("space-result:%d", i))).FillWidth().Height(34).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Background(p.BgSidebar)
					row.Children(func() {
						a.viewEntryRowIcon(c, r.Item.Entry())
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
							ui.Text(c, r.Item.Name).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
							if r.Error != "" {
								ui.Text(c, r.Error).FontSize(11).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
							}
						})
						status := a.t("space.result_completed")
						col := p.TextMuted
						if r.Status == "failed" {
							status = a.t("space.result_failed")
							col = p.AccentDanger
						} else if r.Status == "skipped" {
							status = a.t("space.result_skipped")
						}
						ui.Text(c, status).FontSize(11.5).FontWeight(500).TextColor(col).Shrink(0)
					})
				}
			})
		})
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			okBtn := ui.Box(c.Key("space-result:ok")).Padding(6, 16).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.ok")).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() {
				a.spaceResultOpen = false
				a.spaceResult = nil
			}
		})
	})
}
