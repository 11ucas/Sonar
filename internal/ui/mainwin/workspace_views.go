package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewWorkspace(c *ui.Context) {
	p := a.palette
	renderMain := func() {
		if active := a.activeLocalJobs(); len(active) > 0 {
			ui.Column(c).Fill().Background(p.BgCanvas).Children(func() {
				a.viewLocalOpsBanner(c, active)
				ui.Box(c).Grow(1).FillWidth().Children(func() {
					a.viewDirArea(c)
				})
			})
			return
		}
		ui.Box(c).Fill().Background(p.BgCanvas).Children(func() {
			a.viewDirArea(c)
		})
	}
	if devTab := a.activeDevModeTab(); devTab != nil {
		singlePane := a.dirLeafCount() == 1
		ui.Box(c.Key("workspace:dev-mode")).Fill().Background(p.BgCanvas).Children(func() {
			ui.Row(c.Key("workspace:dev-mode-row")).Fill().Children(func() {
				ui.Box(c.Key("workspace:dev-main")).Grow(1).MinWidth(0).FillHeight().Children(func() {
					renderMain()
				})
				a.viewDevModeSidebar(c, devTab)
			})
			// Dev Mode's top bar spans the entire workspace, passing across the
			// right-hand Dev sidebar so sidebar content starts beneath it.
			if singlePane {
				if pane := a.activeDirPane(); pane != nil {
					a.viewDirPaneTopBar(c, pane, pane.activeTab(), dirPanePos{topEdge: true, topLeft: true, topRight: true}, 1)
				}
			}
		})
		return
	}
	renderMain()
}

// filePaneEdgeInset keeps file pane content away from the pane edges.
// Scroll containers extend to the right edge to keep their scrollbars flush.
const filePaneEdgeInset float32 = 14

// filePaneTopInset separates file pane content from the feature bar.
// The feature bar glass extends across this inset so the sticky column
// header reads as part of the same translucent surface.
const filePaneTopInset float32 = 8

// filePaneBottomInset leaves room to start a marquee below the last item.
const filePaneBottomInset float32 = 24

// fileTreeScrollbarStyle draws the thumb on the outer edge of its track,
// with no gap at either end, so the bar meets the pane edge.
func fileTreeScrollbarStyle() ui.ScrollbarStyle {
	return ui.ScrollbarStyle{TrackWidth: 6, ThumbWidth: 6, Flush: true}
}

func (a *App) stickyFileListHeader(c *ui.Context, key string, top float32) ui.Element {
	header := ui.Row(c.Key(key)).
		Absolute().Top(top).Left(0).Right(filePaneEdgeInset).Height(fileListHeaderHeight).
		PaddingX(fileListRowPadX).AlignItems(ui.Center).Gap(fileListColumnGap).
		BorderWidth(0, 0, 1, 0).BorderColor(a.palette.BorderSubtle).
		PassThrough().ZIndex(2)
	a.fileListHeaderGlassBackground(c, key, fileListHeaderHeight)
	return header
}

func (a *App) filePaneUnderlaysTopbar(t *Tab) bool {
	if t == nil ||
		t.DirAccess != nil || t.ErrMsg != "" || t.browsingSkeletonVisible() {
		return false
	}
	if a.isGalleryActive(t) {
		return false
	}
	if a.effectiveViewMode(t) == ViewTree {
		return len(t.TreeRows) > 0
	}
	return len(t.Filtered) > 0
}

func (a *App) viewFilePane(c *ui.Context, t *Tab, dragState *dirPaneDragState) {
	p := a.palette
	underlay := a.filePaneUnderlaysTopbar(t)

	paneShell := ui.Box(c).Fill()
	if t.CategoryID == "" {
		var pendingPaneDrop func()
		var paneDropHovered bool
		if a.isGalleryActive(t) {
			paneDropHovered = a.attachDirDrop(paneShell, t.HostID, t.Dir, func(fn func()) { pendingPaneDrop = fn })
		} else {
			paneDropHovered = a.attachDirDropWithSplit(c, paneShell, t.HostID, t.Dir, dragState, func(fn func()) { pendingPaneDrop = fn })
		}
		if paneDropHovered {
			paneShell.Border(1, p.AccentInfo)
		}
		if pendingPaneDrop != nil {
			pendingPaneDrop()
		}
	}
	paneTopPad := dirPaneTabsHeaderHeight + filePaneTopInset
	if underlay {
		paneTopPad = 0
	}
	paneShell.Children(func() {
		ui.Column(c.Key("file-pane-content")).Fill().Padding(paneTopPad, 0, 0, filePaneEdgeInset).Gap(8).Children(func() {
			ui.Column(c.Key("directory:results")).Grow(1).MinHeight(0).FillWidth().Children(func() {
				switch {
				case t.appResourceView() && t.AppResourcePermissionBlocked:
					a.viewAppResourceErrorState(c, t, true)
				case t.appResourceView() && t.AppResourceError != "":
					a.viewAppResourceErrorState(c, t, false)
				case t.DirAccess != nil:
					a.viewDirPermissionFallback(c, t)
				case t.RemoteUnavailable != "":
					a.viewRemoteHostFallback(c, t)
				case t.ErrMsg != "":
					ui.Box(c).Padding(16).Children(func() {
						ui.Text(c, a.tf("pane.error_prefix", t.ErrMsg)).FontSize(12.5).TextColor(p.AccentDanger)
					})
				case t.workspaceView():
					a.viewWorkspaceResults(c, t, dragState, underlay)
				case t.browsingSkeletonVisible():
					a.viewFolderSkeleton(c, t)
				default:
					a.viewDirectoryResults(c, t, dragState, underlay)
				}
			})
			if isS3Host(t.HostID) && t.CategoryID == "" {
				a.viewS3DirectoryFooter(c, t)
			}
			if t.trashView() {
				a.viewTrashViewFooter(c, t)
			} else if a.isTrashDir(t.HostID, t.Dir) && t.CategoryID == "" {
				a.viewTrashDirectoryFooter(c, t)
			}
		})
	})
}

func (a *App) viewDirectoryResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, underlay bool) {
	if t.trashView() {
		topOffset := float32(0)
		if underlay {
			topOffset = dirPaneTabsHeaderHeight + filePaneTopInset
		}
		a.viewTrashListResults(c, t, dragState, topOffset)
		return
	}
	mode := a.effectiveViewMode(t)
	if mode == ViewGallery {
		a.viewGalleryWorkspace(c, t, dragState, underlay)
		return
	}
	isEmpty := len(t.Filtered) == 0
	if mode == ViewTree {
		isEmpty = len(t.TreeRows) == 0
	}
	if isEmpty {
		emptyBox := ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if t.browsingResultsPending() || t.directorySearching() && t.s3PageErr != "" {
				return
			}
			a.viewPaneEmptyState(c, a.paneEmptySpecFor(t))
		})
		emptyBox.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		if emptyBox.Clicked() {
			a.handleDirBlankClick(t)
		}
		return
	}

	topOffset := float32(0)
	if underlay {
		topOffset = dirPaneTabsHeaderHeight + filePaneTopInset
	}

	if a.isTrashDirListing(t) {
		a.viewStandardListResults(c, t, dragState, topOffset, underlay, true)
		return
	}

	if t.appResourceView() {
		if mode == ViewGrid {
			gridHost := ui.Column(c.Key("folder:grid-content")).Grow(1).FillWidth().Transition(contentRevealTransition)
			gridHost.Children(func() {
				a.viewAppResourceGridResults(c, t, dragState, topOffset, gridHost)
			})
			return
		}
		a.viewAppResourceListResults(c, t, dragState, topOffset, true)
		return
	}

	if mode == ViewGrid {
		gridHost := ui.Column(c.Key("folder:grid-content")).Grow(1).FillWidth().Transition(contentRevealTransition)
		gridHost.Children(func() {
			if t.recentView() {
				a.viewRecentGridResults(c, t, dragState, topOffset, gridHost)
				return
			}
			if t.spaceView() {
				a.viewSpaceGridResults(c, t, dragState, topOffset, gridHost)
				return
			}
			a.viewGridEntries(c, t, dragState, topOffset, gridHost)
		})
		return
	}

	if mode == ViewList && a.canMultiColumnInTab(t) {
		shell := ui.Column(c.Key(fmt.Sprintf("list-mcol-shell:%d", t.ID))).Grow(1).MinHeight(0).FillWidth()
		openTarget := float32(0)
		anim := panelCollapseAnim
		if t.MultiCol.Active {
			openTarget = 1
			anim = panelExpandAnim
		}
		var openProg float32
		justFinishedClosing := false
		if t.MultiCol.Active || t.MultiCol.Closing {
			openProg = shell.AnimateTo("mcol-open", openTarget, anim)
			if !t.MultiCol.Active && shell.Settled("mcol-open") && openProg <= 0.001 {
				t.MultiCol.Closing = false
				t.MultiCol.ClosingColumns = nil
				openProg = 0
				justFinishedClosing = true
			}
		} else {
			openProg = shell.Jump("mcol-open", 0)
		}
		if t.MultiCol.Active || t.MultiCol.Closing {
			shellW := shell.Bounds().W
			shell.Children(func() {
				a.viewMultiColumnBrowser(c, t, dragState, topOffset, openProg, shellW, !t.MultiCol.Active)
			})
			return
		}
		shell.Children(func() {
			if t.recentView() {
				a.viewRecentListResults(c, t, dragState, topOffset, !justFinishedClosing)
				return
			}
			if t.spaceView() {
				a.viewSpaceListResults(c, t, dragState, topOffset, !justFinishedClosing)
				return
			}
			a.viewStandardListResults(c, t, dragState, topOffset, underlay, !justFinishedClosing)
		})
		return
	}

	if t.recentView() {
		a.viewRecentListResults(c, t, dragState, topOffset, true)
		return
	}
	if t.spaceView() {
		a.viewSpaceListResults(c, t, dragState, topOffset, true)
		return
	}

	a.viewStandardListResults(c, t, dragState, topOffset, underlay, true)
}

func (a *App) viewStandardListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, underlay bool, reveal bool) {
	p := a.palette
	mode := a.effectiveViewMode(t)
	showAdded := t.CategoryID == ""
	tree := mode == ViewTree
	trashListing := a.isTrashDirListing(t)
	// List & Tree view shared clickable sort headers
	listCol := ui.Column(c.Key("folder:list-content")).Grow(1).FillWidth()
	if reveal {
		listCol.Transition(contentRevealTransition)
	}
	listCol.Children(func() {
		header := a.stickyFileListHeader(c, "folder:column-header", topOffset)
		cols := a.fileListColumns(header, showAdded, tree)
		header.Children(func() {
			if a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Shrink(1).MinWidth(0).Clicked() {
				a.toggleSortForTab(t, SortName)
			}
			a.viewFileListMetaHeaders(c, t, cols)
		})

		if tree {
			a.viewTreeEntries(c, t, cols, dragState, topOffset)
			return
		}

		items := t.Filtered
		if t.CategoryID != "" {
			t.ListState.NearEnd = 20
			t.ListState.EndReached = func(int) {
				a.loadMoreCategoryEntries(t)
			}
		} else {
			t.ListState.EndReached = nil
		}
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false
		listEl := ui.List(c.Key("folder:plain-list"), &t.ListState, len(items), func(i int) {
			ent := items[i]
			selected := t.isPathSelected(ent.Path, i)
			multiActive := len(t.SelectedSet) > 1
			rowHeight := float32(32)
			if t.CategoryID != "" || trashListing {
				rowHeight = 44
			}
			row := a.attachEntryDrag(
				ui.Row(c.Key("row:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(rowHeight).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, i,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			if t.CategoryID != "" {
				a.glassTooltip(c, row, a.compactDisplayPath(ent.HostID, ent.Path))
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
			if ent.IsDir && !a.isLocalMacApp(ent) {
				if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
			}
			syncIconClicked := false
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
				nameCol := a.entryNameColor(ent)
				if t.CategoryID != "" || trashListing {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
						ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, dispName).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
							a.viewEntryInlineTag(c, t, ent)
							a.viewEntryDirPermissionTag(c, t, ent)
							if _, clicked := a.viewEntrySyncIcon(c, "row-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
								syncIconClicked = true
							}
						})
						subtitle := ""
						if trashListing {
							if strings.TrimSpace(ent.TrashOriginalPath) != "" {
								subtitle = a.tf("trash.origin_prefix", ent.TrashOriginalPath)
							} else {
								subtitle = a.t("trash.origin_unknown")
							}
						} else {
							subtitle = a.compactParentPath(ent.HostID, ent.Path)
						}
						if subtitle != "" {
							ui.Text(c, subtitle).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
						}
					})
				} else {
					ui.Row(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, dispName).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						a.viewEntryInlineTag(c, t, ent)
						a.viewEntryDirPermissionTag(c, t, ent)
						if _, clicked := a.viewEntrySyncIcon(c, "row-sync:"+string(ent.HostID)+":"+ent.Path, ent); clicked {
							syncIconClicked = true
						}
					})
				}
				a.viewEntryCloudStatus(c, t, ent, &pendingAction)
				a.viewFileListMetaCells(c, ent, cols)
			})
			if !syncIconClicked && a.handleEntryClick(c, row, t, i, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		if !underlay {
			listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
		}
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
		if t.CategoryID != "" && t.CategoryLoadingMore && t.categorySkeleton.visible {
			a.viewCategoryLoadMoreSkeleton(c, cols)
		}
		if pendingAction != nil {
			pendingAction()
		}
	})
}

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
