package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewTreeEntries(c *ui.Context, t *Tab, cols fileListColumns, dragState *dirPaneDragState, topOffset float32) {
	p := a.palette
	rows := t.TreeRows
	multiActive := len(t.SelectedSet) > 1
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	listEl := ui.List(c.Key("folder:tree-list"), &t.TreeState, len(rows), func(i int) {
		tr := rows[i]
		if tr.Kind == TreeRowLoading {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 0, cols)
				a.viewTreeChildLoadingSkeletonRow(c, tr.Depth, 1, cols)
			})
			return
		}
		if tr.Kind == TreeRowError {
			ui.Row(c).FillWidth().Height(28).PaddingX(10).AlignItems(ui.Center).Children(func() {
				for d := 0; d < tr.Depth; d++ {
					ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
						ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
					})
				}
				ui.Box(c).Width(16).Height(16)
				ui.Text(c, a.tf("tree.load_error", tr.Message)).FontSize(12).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			})
			return
		}

		if tr.Kind == TreeRowMore {
			ui.Row(c).FillWidth().Padding(2, 10+16*float32(tr.Depth)).Children(func() {
				if load := t.treeLoads[tr.ParentPath]; load != nil {
					if load.skeleton.visible {
						a.skeletonBar(c, 4).Size(64, 12)
					}
				} else if a.s3Button(c, "s3-tree-more:"+tr.ParentPath, a.t("s3.more")).Clicked() {
					anyItemInteracted = true
					a.fetchTreeDirPage(t, tr.ParentPath, t.s3TreeNext[tr.ParentPath], false, nil)
				}
				if message := t.TreeErrors[tr.ParentPath]; message != "" {
					ui.Text(c, message).FontSize(11).TextColor(p.AccentDanger).SingleLine()
				}
			})
			return
		}
		ent := tr.Entry
		selected := t.isPathSelected(ent.Path, i)
		row := a.attachEntryDrag(
			ui.Row(c.Key("trow:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(32).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
			t, ent, i,
		)
		itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
		if row.Pressed() || row.Dragging() {
			anyItemInteracted = true
		}
		menuOpen := a.entryContextMenu(c, row, t, ent, selected)
		hovered := row.Hovered()
		if selected || menuOpen {
			row.Background(p.BgActive)
		} else if hovered {
			row.Background(p.BgHover)
		}
		isMacApp := a.isLocalMacApp(ent)
		if ent.IsDir && !isMacApp {
			if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
				row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
			}
		}
		syncIconClicked := false
		rowActionClicked := false
		row.Children(func() {
			// Name column (checkbox + indent guides + disclosure chevron + icon + filename)
			ui.Row(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().AlignItems(ui.Center).Gap(6).Children(func() {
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

				// Indent guides + disclosure chevron slot (zero gap so each guide sits dead-center under its parent chevron)
				ui.Row(c).FillHeight().AlignItems(ui.Center).Children(func() {
					for d := 0; d < tr.Depth; d++ {
						ui.Box(c).Width(16).FillHeight().Padding(0, 0, 0, 7).Children(func() {
							ui.Box(c).Width(1).FillHeight().Background(p.BorderSubtle)
						})
					}
					chevSlot := ui.Box(c).Size(16, 16).AlignItems(ui.Center).Justify(ui.Center)
					if ent.IsDir && !isMacApp && !t.directorySearching() {
						chevIcon := theme.IconChevronRight
						if tr.IsExpanded {
							chevIcon = theme.IconChevronDown
						}
						chevCol := p.TextMuted
						if selected || hovered {
							chevCol = p.TextSecondary
						}
						chevSlot.Children(func() {
							ui.Icon(c, chevIcon).Size(11, 11).TextColor(chevCol)
						})
					}
				})

				a.viewEntryRowIcon(c, ent)

				ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(a.entryNameColor(ent)).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
					a.viewEntryInlineTag(c, t, ent)
					a.viewEntryDirPermissionTag(c, t, ent)
					if _, clicked := a.viewEntrySyncIcon(c, "tree-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
						syncIconClicked = true
					}
				})
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)
			})
			a.viewFileListMetaCells(c, ent, cols)
			if hovered && a.isGitProjectMode(t) && ent.IsDir && !isMacApp && !t.directorySearching() {
				actions := ui.Row(c.Key("dev-folder-actions:" + ent.Path)).Shrink(0).AlignItems(ui.Center).Gap(2)
				actions.Children(func() {
					newFileBtn := ui.Box(c.Key("dev-folder-new-file:"+ent.Path)).Size(22, 22).Radius(5).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(a.t("menu.new_file"))
					a.glassTooltip(c, newFileBtn, a.t("menu.new_file"))
					newFileCol := p.TextMuted
					if newFileBtn.Hovered() {
						newFileBtn.Background(p.BgActive)
						newFileCol = p.TextPrimary
					}
					newFileBtn.Children(func() {
						ui.Icon(c, theme.IconFilePlus).Size(13, 13).TextColor(newFileCol)
					})
					if newFileBtn.Clicked() {
						rowActionClicked = true
						a.markWindowInteracted()
						a.focusPaneForTab(t)
						a.openNewFileDialogInDir(t, ent.Path)
					}

					newFolderBtn := ui.Box(c.Key("dev-folder-new-folder:"+ent.Path)).Size(22, 22).Radius(5).Shrink(0).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(a.t("menu.new_folder"))
					a.glassTooltip(c, newFolderBtn, a.t("menu.new_folder"))
					newFolderCol := p.TextMuted
					if newFolderBtn.Hovered() {
						newFolderBtn.Background(p.BgActive)
						newFolderCol = p.TextPrimary
					}
					newFolderBtn.Children(func() {
						ui.Icon(c, theme.IconFolderPlus).Size(13, 13).TextColor(newFolderCol)
					})
					if newFolderBtn.Clicked() {
						rowActionClicked = true
						a.markWindowInteracted()
						a.focusPaneForTab(t)
						a.openNewFolderDialogInDir(t, ent.Path)
					}
				})
			}
		})
		target := ent
		if !syncIconClicked && !rowActionClicked && a.handleEntryClick(c, row, t, i, ent, menuOpen, func(mods ui.Modifiers) {
			if target.IsDir && !a.isLocalMacApp(target) && mods == 0 {
				if a.isGitProjectMode(t) {
					a.recordDevModeFolderClick(t, target.Path)
				}
				a.toggleTreeDir(t, target.Path)
			}
		}, &pendingAction) {
			anyItemInteracted = true
		}
	}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	if topOffset == 0 {
		listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
	}
	listEl.TrackScroll(&t.treeScroll)
	if listEl.Pressed() {
		a.focusPaneForTab(t)
	}
	listEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, listEl, &t.treeScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}

// handleEntryClick wires single-click (with delayed auto-preview expansion)
// and double-click (open entry) consistently across list, tree, grid, and recent views.
func (a *App) handleEntryClick(c *ui.Context, el ui.Element, t *Tab, idx int, ent provider.Entry, menuOpen bool, onSingleClick func(mods ui.Modifiers), pendingAction *func()) bool {
	if el.Dragging() || menuOpen {
		t.clearPendingAutoPreview()
	}
	suppressed := t.doubleClickSuppress.active &&
		t.doubleClickSuppress.hostID == ent.HostID &&
		samePathForHost(ent.HostID, t.doubleClickSuppress.path, ent.Path)

	if el.DoubleClicked() {
		t.clearPendingAutoPreview()
		if el.Pressed() && !el.Clicked() {
			t.doubleClickSuppress = doubleClickSuppressState{
				active: true,
				hostID: ent.HostID,
				path:   ent.Path,
			}
		} else {
			t.clearDoubleClickSuppress()
		}
		targetIdx, target := idx, ent
		*pendingAction = func() {
			t.clearPendingAutoPreview()
			t.clearSelection()
			t.SelectedIdx = targetIdx
			a.openEntry(t, target)
		}
		return true
	}
	if el.Clicked() {
		if suppressed {
			// MyGo fires Clicked() on the release of a double-click's second press
			// via quietClick; suppress it so double-clicking a file does not re-arm
			// the delayed auto-preview timer.
			t.clearDoubleClickSuppress()
			return true
		}
		t.clearDoubleClickSuppress()
		targetIdx, mods := idx, el.ClickModifiers()
		*pendingAction = func() {
			a.handleRowClickWithContext(c, t, targetIdx, mods)
			if onSingleClick != nil {
				onSingleClick(mods)
			}
		}
		return true
	}
	if suppressed && !el.Pressed() {
		t.clearDoubleClickSuppress()
	}
	return false
}
