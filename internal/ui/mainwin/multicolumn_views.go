package mainwin

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	millerRowHeight float32 = 32
	millerColPadX   float32 = 6
	millerDivHitW   float32 = 6
)

func (a *App) viewMultiColumnBrowser(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, openProg float32, shellWidth float32, closing bool) {
	if t == nil {
		return
	}
	if openProg < 0 {
		openProg = 0
	} else if openProg > 1 {
		openProg = 1
	}

	cols := t.MultiCol.Columns
	if closing {
		cols = t.MultiCol.ClosingColumns
	}

	rootTarget := t.MultiCol.ensureRootWidth()
	rootW := rootTarget
	if shellWidth > rootTarget && openProg < 1 {
		rootW = shellWidth + (rootTarget-shellWidth)*openProg
	}

	// Track active preview tab and viewport width changes so opening/resizing
	// the right-hand preview pane or switching preview tabs keeps the owning
	// column scrolled into the visible viewport.
	if !closing {
		var actTab *PreviewTab
		var actTabID uint64
		if t.ShowPreview {
			if pane := a.activePreviewPaneFor(t); pane != nil {
				actTab = pane.activeTab()
				if actTab != nil {
					actTabID = actTab.ID
				}
			}
		}
		previewOpened := t.ShowPreview && !t.MultiCol.LastPreviewOpen
		previewTabChanged := t.ShowPreview && actTabID != 0 && actTabID != t.MultiCol.LastPreviewTabID
		viewportShrank := t.ShowPreview && shellWidth > 0 && t.MultiCol.LastShellWidth > 0 && shellWidth < t.MultiCol.LastShellWidth-0.5

		if previewOpened || previewTabChanged || viewportShrank {
			if ownerCol := a.multiColumnIndexForPreviewTab(t, actTab); ownerCol >= 0 {
				t.MultiCol.ScrollTargetCol = ownerCol
				t.MultiCol.ScrollTargetSmooth = !viewportShrank
				t.MultiCol.ScrollTargetStart = time.Time{}
			}
		}
		t.MultiCol.LastPreviewOpen = t.ShowPreview
		t.MultiCol.LastPreviewTabID = actTabID
		if shellWidth > 0 {
			t.MultiCol.LastShellWidth = shellWidth
		}
	}

	// Compute planned column spans for scroll positioning.
	colWidths := make([]float32, len(cols)+1)
	colWidths[0] = rootW
	if openProg > 0.01 {
		colWidths[0] += 1
	}
	for idx, col := range cols {
		colW := col.ensureWidth()
		displayW := colW
		if openProg < 1 {
			displayW = colW * openProg
		}
		colWidths[idx+1] = displayW + 1
	}

	// Update ScrollState BEFORE TrackScroll runs so MyGo applies the scroll offset
	// on this very frame, and keep tracking until Collapse/open animations have
	// actually pushed MaxX to the full content width and ScrollState.X has arrived.
	var scrollTargetIntoView = -1
	if !closing && t.MultiCol.ScrollTargetCol >= 0 {
		now := c.Now()
		if t.MultiCol.ScrollTargetStart.IsZero() {
			t.MultiCol.ScrollTargetStart = now
		}
		target := t.MultiCol.ScrollTargetCol
		if target > len(cols) {
			target = len(cols)
		}
		vpW := shellWidth
		if vpW <= 0 {
			vpW = t.MultiCol.LastShellWidth
		}
		if vpW > 0 {
			prevX := t.MultiCol.ScrollState.X
			prevMaxX := t.MultiCol.ScrollState.MaxX

			var fullLeft, fullTotal float32
			for i, w := range colWidths {
				if i == target {
					fullLeft = fullTotal
				}
				fullTotal += w
			}
			fullRight := fullLeft + colWidths[target]
			expectedMaxX := fullTotal - vpW
			if expectedMaxX < 0 {
				expectedMaxX = 0
			}
			fullWant := computeColumnScrollX(prevX, vpW, fullTotal, fullLeft, fullRight)
			layoutReady := openProg >= 0.999 && prevMaxX >= expectedMaxX-4.0

			if diff := fullWant - prevX; diff < -0.5 || diff > 0.5 {
				if t.MultiCol.ScrollTargetSmooth && layoutReady {
					if !t.MultiCol.ScrollState.Scrolling() {
						t.MultiCol.ScrollState.ScrollTo(fullWant, 0, panelExpandAnim)
					}
				} else {
					t.MultiCol.ScrollState.X = fullWant
					scrollTargetIntoView = target
				}
			} else if !layoutReady {
				scrollTargetIntoView = target
			}

			arrived := fullWant-prevX >= -1.5 && fullWant-prevX <= 1.5
			timedOut := now.Sub(t.MultiCol.ScrollTargetStart) > 500*time.Millisecond
			if ((layoutReady && arrived) || timedOut) && !t.MultiCol.ScrollState.Scrolling() {
				t.MultiCol.ScrollTargetCol = -1
				t.MultiCol.ScrollTargetSmooth = false
				t.MultiCol.ScrollTargetStart = time.Time{}
			}
		}
	}

	host := ui.Box(c.Key(fmt.Sprintf("multicolumn:host:%d", t.ID))).Grow(1).FillWidth().FillHeight()
	host.Children(func() {
		scrollEl := ui.ScrollHorizontal(c.Key(fmt.Sprintf("multicolumn:scroll:%d", t.ID))).
			Fill().TrackScroll(&t.MultiCol.ScrollState)

		scrollEl.Children(func() {
			ui.Row(c.Key("multicolumn:row")).FillHeight().AlignItems(ui.Stretch).Children(func() {
				rootEl := a.viewMultiColumnRoot(c, t, dragState, topOffset, rootW, openProg)
				if scrollTargetIntoView == 0 {
					rootEl.ScrollIntoView(ui.ScrollIntoViewOptions{Inline: ui.ScrollStart})
				}
				if openProg > 0.01 {
					a.viewMultiColumnDivider(c, fmt.Sprintf("mcol-div:%d:0", t.ID), &t.MultiCol.RootWidth, openProg, topOffset+fileListHeaderHeight)
				}

				for idx, col := range cols {
					colIdx := idx + 1
					colW := col.ensureWidth()
					displayW := colW
					if openProg < 1 {
						displayW = colW * openProg
					}
					unit := ui.Row(c.Key(fmt.Sprintf("mcol-unit:%d", col.ID))).
						Width(displayW + 1).FillHeight().Shrink(0).Clip()
					if !closing && openProg >= 0.999 {
						unit.Transition(millerColumnTransition)
					}
					if openProg < 1 {
						unit.Opacity(openProg)
					}
					if closing {
						unit.PassThrough()
					}
					unit.Children(func() {
						a.viewMultiColumnChild(c, t, colIdx, col, dragState, topOffset, colW)
						a.viewMultiColumnDivider(c, fmt.Sprintf("mcol-div:%d:%d", t.ID, col.ID), &col.Width, openProg, topOffset+fileListHeaderHeight)
					})
					if scrollTargetIntoView == colIdx {
						unit.ScrollIntoView(ui.ScrollIntoViewOptions{Inline: ui.ScrollEnd})
					}
				}
			})
		})

		// Fade the list column header out during expand (1 -> 0) and back in during collapse (0 -> 1)
		// without changing vertical space.
		if headerAlpha := 1 - openProg; headerAlpha > 0.005 {
			a.viewFadingListColumnHeader(c, t, topOffset, headerAlpha)
		}
	})
}

func (a *App) viewFadingListColumnHeader(c *ui.Context, t *Tab, topOffset float32, alpha float32) {
	p := a.palette
	header := a.stickyFileListHeader(c, "folder:column-header", topOffset).Opacity(alpha).PassThrough()
	if t.recentView() {
		cols := a.recentFileListColumns(header)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(p.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(p.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Time {
				ui.Text(c, a.recentTimeColumnTitle(t.RecentTab)+" ↓").FontSize(11.5).TextColor(p.TextSecondary).Width(fileListTimeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})
		return
	}
	cols := a.fileListColumns(header, t.CategoryID == "", false)
	header.Children(func() {
		a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Shrink(1).MinWidth(0)
		a.viewFileListMetaHeaders(c, t, cols)
	})
}

func (a *App) viewMultiColumnRoot(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, w float32, openProg float32) ui.Element {
	p := a.palette
	items := t.Filtered
	if t.CategoryID != "" && !t.recentView() {
		t.ListState.NearEnd = 20
		t.ListState.EndReached = func(int) {
			a.loadMoreCategoryEntries(t)
		}
	} else {
		t.ListState.EndReached = nil
	}

	rightPad := filePaneEdgeInset + (millerColPadX-filePaneEdgeInset)*openProg
	metaAlpha := 1 - openProg
	var metaCols fileListColumns
	if metaAlpha > 0.005 && !t.recentView() {
		metaCols = fileListColumnsForWidth(w-rightPad-fileListRowPadX*2, fileListLeadingWidth(false), t.CategoryID == "", false)
	}

	colBox := ui.Column(c.Key(fmt.Sprintf("mcol:root:%d", t.ID))).Width(w).Shrink(0).FillHeight().Clip()
	colBox.Children(func() {
		var pendingAction func()
		anyInteracted := false
		listEl := ui.List(c.Key("mcol:root-list"), &t.ListState, len(items), func(i int) {
			ent := items[i]
			selected := t.isPathSelected(ent.Path, i)
			expandable := a.isColumnPreviewContainer(ent)
			row := a.attachEntryDrag(
				ui.Row(c.Key("mcol-root-row:"+string(ent.HostID)+":"+ent.Path)).
					FillWidth().Height(millerRowHeight).PaddingX(fileListRowPadX).Gap(fileListColumnGap).
					AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, i,
			)
			if row.Pressed() || row.Dragging() {
				anyInteracted = true
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			focusedSelected := (selected || menuOpen) && t.MultiCol.FocusedCol == 0 && t.MultiCol.Active
			ancestorSelected := (selected || menuOpen) && (t.MultiCol.FocusedCol > 0 || !t.MultiCol.Active)

			fg := a.entryNameColor(ent)
			chevCol := p.TextMuted
			switch {
			case focusedSelected:
				row.Background(p.TechBlue)
				fg = ui.Hex("#FFFFFF")
				chevCol = ui.RGBA(255, 255, 255, 0.85)
			case ancestorSelected:
				row.Background(p.BgActive)
				chevCol = p.TextSecondary
			case hovered:
				row.Background(p.BgHover)
				chevCol = p.TextSecondary
			}

			if ent.IsDir && !a.isLocalMacApp(ent) {
				if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
			}

			row.Children(func() {
				a.viewEntryRowIcon(c, ent)
				ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(fg).
					SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				if metaAlpha > 0.005 && (metaCols.Size || metaCols.Time || metaCols.Added) {
					ui.Row(c).AlignItems(ui.Center).Gap(fileListColumnGap).Opacity(metaAlpha).Children(func() {
						a.viewFileListMetaCells(c, ent, metaCols)
					})
				}
				if expandable && openProg > 0.005 {
					ic := ui.Icon(c, theme.IconChevronRight).Size(11, 11).TextColor(chevCol)
					if openProg < 1 {
						ic.Opacity(openProg)
					}
				}
			})

			if a.handleEntryClick(c, row, t, i, ent, menuOpen, nil, &pendingAction) {
				anyInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, rightPad, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		if topOffset == 0 {
			listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
		}
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		if listEl.Clicked() && !anyInteracted {
			a.handleDirBlankClick(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		if pendingAction != nil {
			pendingAction()
		}
	})
	return colBox
}

func (a *App) viewMultiColumnChild(c *ui.Context, t *Tab, colIdx int, col *PreviewColumn, dragState *dirPaneDragState, topOffset float32, w float32) ui.Element {
	p := a.palette

	colBox := ui.Column(c.Key(fmt.Sprintf("mcol:%d", col.ID))).Width(w).Shrink(0).FillHeight().Clip()
	colBox.Children(func() {
		switch {
		case col.ICloudOnly:
			a.viewMultiColumnICloudPlaceholder(c, t, col, topOffset)
		case col.NeedsConfirm:
			a.viewMultiColumnRemoteConfirm(c, t, col, topOffset)
		case col.Encrypted:
			a.viewMultiColumnEncryptedPlaceholder(c, t, col, topOffset)
		case col.DirAccess != nil:
			a.viewMultiColumnDirPermission(c, t, col, topOffset)
		case col.ErrMsg != "":
			ui.Column(c).Fill().Padding(topOffset+16, 14, 16, 14).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, col.ErrMsg).FontSize(12).TextColor(p.AccentDanger).TextAlign(ui.Center)
			})
		case col.Loading:
			a.viewMultiColumnLoading(c, col, topOffset)
		case len(col.Items) == 0:
			emptyKey := "column.empty_folder"
			if col.Kind == ColumnArchive {
				emptyKey = "archive.empty"
			}
			ui.Column(c).Fill().Padding(topOffset+16, 14, 16, 14).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Text(c, a.t(emptyKey)).FontSize(12.5).TextColor(p.TextMuted)
			})
		default:
			a.viewMultiColumnItems(c, t, colIdx, col, dragState, topOffset)
		}
	})
	return colBox
}

func (a *App) viewMultiColumnItems(c *ui.Context, t *Tab, colIdx int, col *PreviewColumn, dragState *dirPaneDragState, topOffset float32) {
	p := a.palette
	var pendingAction func()
	items := col.Items

	listEl := ui.List(c.Key(fmt.Sprintf("mcol-list:%d", col.ID)), &col.ListState, len(items), func(i int) {
		item := items[i]
		selected := col.SelectedIdx == i
		expandable := a.colItemCanExpand(item)

		rowKey := fmt.Sprintf("mcol-row:%d:%s", col.ID, colItemKey(item))
		row := ui.Row(c.Key(rowKey)).
			FillWidth().Height(millerRowHeight).PaddingX(fileListRowPadX).Gap(fileListColumnGap).
			AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)

		if !item.IsArchiveMember {
			row.Drag(DragPayload{
				HostID: item.Entry.HostID,
				Paths:  []string{item.Entry.Path},
				IsDir:  item.Entry.IsDir && !a.isLocalMacApp(item.Entry),
			})
			if item.Entry.IsDir && !a.isLocalMacApp(item.Entry) {
				if a.attachDirDropWithSplit(c, row, item.Entry.HostID, item.Entry.Path, dragState, func(fn func()) { pendingAction = fn }) {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
			}
		}

		menuOpen := false
		menuOpts := a.contextMenuOptions()
		stylePanel := menuOpts.Panel
		menuOpts.Panel = func(panel ui.Element) {
			menuOpen = true
			if stylePanel != nil {
				stylePanel(panel)
			}
		}
		if !item.IsArchiveMember {
			targetEnt := item.Entry
			row.PopoverMenu(func(m *ui.Menu) {
				a.focusPaneForTab(t)
				t.MultiCol.FocusedCol = colIdx
				col.SelectedIdx = i
				a.buildColumnDirItemContextMenu(c, m, t, col, targetEnt)
			}, menuOpts)
		} else {
			targetItem := item
			row.PopoverMenu(func(m *ui.Menu) {
				a.focusPaneForTab(t)
				t.MultiCol.FocusedCol = colIdx
				col.SelectedIdx = i
				a.buildArchiveItemContextMenu(m, t, col, targetItem)
			}, menuOpts)
		}

		hovered := row.Hovered()
		focusedSelected := (selected || menuOpen) && t.MultiCol.FocusedCol == colIdx
		ancestorSelected := (selected || menuOpen) && t.MultiCol.FocusedCol > colIdx

		fg := p.TextPrimary
		if !item.IsArchiveMember {
			fg = a.entryNameColor(item.Entry)
		} else if strings.HasPrefix(item.Name, ".") {
			fg = p.TextMuted
		}
		chevCol := p.TextMuted
		switch {
		case focusedSelected:
			row.Background(p.TechBlue)
			fg = ui.Hex("#FFFFFF")
			chevCol = ui.RGBA(255, 255, 255, 0.85)
		case ancestorSelected:
			row.Background(p.BgActive)
			chevCol = p.TextSecondary
		case hovered:
			row.Background(p.BgHover)
			chevCol = p.TextSecondary
		}

		row.Children(func() {
			a.viewMultiColumnItemIcon(c, item)
			ui.Text(c, item.Name).FontSize(13).TextColor(fg).
				SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			if item.Encrypted {
				ui.Icon(c, theme.IconLock).Size(11, 11).TextColor(chevCol)
			} else if expandable {
				ui.Icon(c, theme.IconChevronRight).Size(11, 11).TextColor(chevCol)
			}
		})

		targetIdx := i
		targetItem := item
		if row.DoubleClicked() {
			pendingAction = func() {
				a.focusPaneForTab(t)
				t.MultiCol.FocusedCol = colIdx
				col.SelectedIdx = targetIdx
				a.activateMultiColumnItem(t, colIdx, targetItem)
			}
		} else if row.Clicked() {
			pendingAction = func() {
				a.focusPaneForTab(t)
				a.selectMultiColumnItem(t, colIdx, targetIdx)
			}
		}
	}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, millerColPadX, filePaneBottomInset, millerColPadX).ScrollbarStyle(fileTreeScrollbarStyle())
	if topOffset == 0 {
		listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
	}
	listEl.TrackScroll(&col.ScrollState)

	if listEl.Pressed() {
		a.focusPaneForTab(t)
		t.MultiCol.FocusedCol = colIdx
	}

	if col.Kind == ColumnDir && col.S3Next != "" {
		ui.Row(c).FillWidth().Padding(4, 8, 8, 8).Justify(ui.Center).Children(func() {
			if col.S3LoadingMore {
				a.skeletonBar(c, 4).Size(64, 12)
			} else if a.s3Button(c, fmt.Sprintf("mcol-s3-more:%d", col.ID), a.t("s3.more")).Clicked() {
				a.loadMoreDirColumnS3(t, col)
			}
		})
	}

	if pendingAction != nil {
		pendingAction()
	}
}

func (a *App) viewMultiColumnItemIcon(c *ui.Context, item ColumnItem) {
	if !item.IsArchiveMember {
		a.viewEntryRowIcon(c, item.Entry)
		return
	}
	synth := provider.Entry{
		HostID: item.ArchiveHostID,
		Name:   item.Name,
		IsDir:  item.IsDir,
		Ext:    strings.ToLower(filepath.Ext(item.Name)),
	}
	ui.Box(c).Size(fileListIconWidth, fileListIconWidth).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.viewFileIcon(c, synth, 15, 64)
	})
}

func (a *App) viewMultiColumnLoading(c *ui.Context, col *PreviewColumn, topOffset float32) {
	p := a.palette
	if col.Downloading {
		prog := a.eng.Preview.RemoteCacheProgress(col.ArchiveEntry)
		ui.Column(c).Fill().Padding(topOffset+24, 16, 16, 16).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, a.t("archive.remote_downloading")).FontSize(12.5).FontWeight(500).TextColor(p.TextSecondary).TextAlign(ui.Center)
			if prog.BytesTotal > 0 {
				ui.Text(c, fmt.Sprintf("%s / %s", formatSize(prog.BytesDone), formatSize(prog.BytesTotal))).
					FontSize(11.5).TextColor(p.TextMuted)
			}
		})
		return
	}
	if !col.Skeleton.visible {
		return
	}
	ui.Column(c).Fill().Padding(topOffset+fileListHeaderHeight+4, 10, 10, 10).Gap(10).Children(func() {
		for _, pct := range []float32{62, 78, 54, 70, 48, 66} {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				a.skeletonBar(c, 4).Size(15, 15)
				a.skeletonBar(c, 4).WidthPercent(pct).Height(11)
			})
		}
	})
}

func (a *App) viewMultiColumnICloudPlaceholder(c *ui.Context, t *Tab, col *PreviewColumn, topOffset float32) {
	p := a.palette
	ent := col.ArchiveEntry
	state := a.entryCloudState(ent)
	ui.Column(c).Fill().Padding(topOffset+24, 16, 16, 16).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, theme.IconCloud).Size(24, 24).TextColor(p.TextMuted)
		ui.Text(c, a.t("icloud.preview_title")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.t("icloud.preview_desc")).FontSize(11.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
		if state == provider.CloudDownloading {
			ui.Text(c, a.t("icloud.downloading")).FontSize(12).TextColor(p.TextMuted)
		} else {
			btn := ui.Box(c.Key(fmt.Sprintf("mcol-icloud-dl:%d", col.ID))).
				Padding(6, 12).Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("icloud.menu_download")).
				Children(func() {
					ui.Text(c, a.t("icloud.menu_download")).FontSize(12).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
				})
			if btn.Clicked() {
				a.downloadICloudEntry(t, ent, false)
			}
		}
	})
}

func (a *App) viewMultiColumnRemoteConfirm(c *ui.Context, t *Tab, col *PreviewColumn, topOffset float32) {
	p := a.palette
	ui.Column(c).Fill().Padding(topOffset+24, 16, 16, 16).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, a.t("archive.remote_confirm_title")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.tf("archive.remote_confirm_desc", formatSize(col.ArchiveEntry.Size))).
			FontSize(11.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
		btn := ui.Box(c.Key(fmt.Sprintf("mcol-remote-dl:%d", col.ID))).
			Padding(6, 12).Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("archive.remote_download_btn")).
			Children(func() {
				ui.Text(c, a.t("archive.remote_download_btn")).FontSize(12).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
			})
		if btn.Clicked() {
			a.startColumnLoad(t, col, true)
		}
	})
}

func (a *App) viewMultiColumnEncryptedPlaceholder(c *ui.Context, t *Tab, col *PreviewColumn, topOffset float32) {
	p := a.palette
	ui.Column(c).Fill().Padding(topOffset+24, 16, 16, 16).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, theme.IconLock).Size(24, 24).TextColor(p.AccentWarning)
		ui.Text(c, a.t("archive.encrypted_title")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
		ui.Text(c, a.t("archive.encrypted_desc")).FontSize(11.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
		btn := ui.Box(c.Key(fmt.Sprintf("mcol-enc-extract:%d", col.ID))).
			Padding(6, 12).Radius(7).Background(p.TechBlue).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("archive.enter_password_extract")).
			Children(func() {
				ui.Text(c, a.t("archive.enter_password_extract")).FontSize(12).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
			})
		if btn.Clicked() {
			a.openArchivePasswordModal(t, col.ArchiveEntry, "", false, "")
		}
	})
}

func (a *App) viewMultiColumnDirPermission(c *ui.Context, t *Tab, col *PreviewColumn, topOffset float32) {
	p := a.palette
	ui.Column(c).Fill().Padding(topOffset+24, 16, 16, 16).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, theme.IconLock).Size(22, 22).TextColor(p.TextMuted)
		ui.Text(c, a.t("preview.dir_inspect_err")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).TextAlign(ui.Center)
		btn := ui.Box(c.Key(fmt.Sprintf("mcol-dir-perm:%d", col.ID))).
			Padding(6, 12).Radius(7).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("preview.locked")).
			Children(func() {
				ui.Text(c, a.t("preview.locked")).FontSize(12).TextColor(p.TextPrimary)
			})
		if btn.Clicked() && col.DirAccess != nil {
			a.openDirPermissionModal(t, col.DirAccess.Path)
		}
	})
}

func (a *App) viewMultiColumnDivider(c *ui.Context, key string, widthPtr *float32, alpha float32, topInset float32) {
	p := a.palette
	slot := ui.Box(c.Key(key)).Width(1).FillHeight().Shrink(0).PaddingTop(topInset)
	handle := ui.Box(c.Key(key + ":grip")).
		Absolute().Top(topInset).Bottom(0).Left(-(millerDivHitW - 1) / 2).Width(millerDivHitW).
		Cursor(ui.CursorResizeEW).ZIndex(5)
	dx, _, held := handle.Dragged()
	active := held || handle.Hovered()
	if handle.DoubleClicked() {
		*widthPtr = defaultMillerColWidth
	} else if held && dx != 0 {
		next := *widthPtr + dx
		if next < minMillerColWidth {
			next = minMillerColWidth
		} else if next > maxMillerColWidth {
			next = maxMillerColWidth
		}
		*widthPtr = next
	}
	lineCol := p.BorderSubtle
	if active {
		lineCol = p.BorderStrong
	}
	if alpha < 1 {
		lineCol = lineCol.Alpha(alpha)
	}
	slot.Children(func() {
		ui.Box(c).Fill().Background(lineCol)
		_ = handle
	})
}

// buildColumnDirItemContextMenu builds a full context menu for a real filesystem entry
// inside an expanded folder column (Column 1..N).
func (a *App) buildColumnDirItemContextMenu(c *ui.Context, m *ui.Menu, t *Tab, col *PreviewColumn, ent provider.Entry) {
	isMacApp := a.isLocalMacApp(ent)
	isProtectedApp := a.isProtectedICloudAppContainer(ent)

	if isMacApp {
		if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
			a.openEntry(t, ent)
		}
		if m.Item(a.t("menu.show_package_contents")).Chosen() {
			a.openPackageContents(t, ent)
		}
	} else {
		if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
			a.openEntry(t, ent)
		}
		if !ent.IsDir && ent.HostID == provider.LocalHostID {
			a.buildOpenWithSubmenu(m, ent)
		}
	}

	if m.Item(a.t("menu.open_preview_tab")).Chosen() {
		a.openFileInNewPreviewTab(ent)
	}
	if m.Item(a.t("menu.split_preview_right")).Chosen() {
		a.splitEntryRight(ent)
	}
	if !ent.IsDir && a.isArchiveEntry(ent) {
		if m.Item(a.t("preview.fab_extract_here")).Chosen() {
			a.extractArchiveEntry(t, ent, "", false)
		}
		if m.Item(a.t("preview.fab_extract_pick")).Chosen() {
			a.extractArchiveEntry(t, ent, "", true)
		}
	}
	if ent.IsDir {
		if m.Item(a.t("menu.open_new_tab")).Chosen() {
			a.openEntryInNewTabInPane(a.paneIDForTab(t), ent)
		}
		if !isMacApp {
			a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(ent.HostID, ent.Path))
		}
		termLabel, termIcon := a.terminalMenuLabelAndIcon()
		if m.Item(termLabel).Icon(termIcon).Chosen() {
			a.openInTerminal(ent.Path, ent.IsDir)
		}
	}
	m.Separator()
	if m.Item(a.t("menu.copy")).Chosen() {
		a.ensureClipboard().Set([]fileops.ClipboardItem{{HostID: ent.HostID, Path: ent.Path, Name: ent.Name, IsDir: ent.IsDir}}, false)
		a.statusNote = a.tf("note.copied", 1)
	}
	if !isProtectedApp && !isS3Host(ent.HostID) {
		if m.Item(a.t("menu.cut")).Chosen() {
			a.ensureClipboard().Set([]fileops.ClipboardItem{{HostID: ent.HostID, Path: ent.Path, Name: ent.Name, IsDir: ent.IsDir}}, true)
			a.statusNote = a.tf("note.cut", 1)
		}
	}
	if m.Item(a.t("menu.copy_path")).Chosen() {
		a.markWindowInteracted()
		c.WriteClipboard(a.externalEntryPath(ent))
		a.statusNote = a.t("note.copied_path")
	}
	if !isProtectedApp && !isS3Host(ent.HostID) {
		m.Separator()
		if m.Item(a.t("menu.rename")).Chosen() {
			a.openRenameDialog(t, ent)
		}
		if m.Item(a.t("menu.trash")).Chosen() {
			a.trashEntries(t, []provider.Entry{ent})
			a.refreshMultiColumnDirs(t)
		}
	}
}

func (a *App) buildArchiveItemContextMenu(m *ui.Menu, t *Tab, col *PreviewColumn, item ColumnItem) {
	if !item.IsDir {
		if m.Item(a.t("menu.open_preview_tab")).Chosen() {
			a.previewArchiveInnerItem(t, item, true)
		}
		if m.Item(a.t("archive.extract_item_to")).Chosen() {
			a.extractArchiveEntry(t, col.ArchiveEntry, item.InnerPath, true)
		}
		m.Separator()
	}
	if m.Item(a.t("preview.fab_extract_here")).Chosen() {
		a.extractArchiveEntry(t, col.ArchiveEntry, "", false)
	}
	if m.Item(a.t("preview.fab_extract_pick")).Chosen() {
		a.extractArchiveEntry(t, col.ArchiveEntry, "", true)
	}
}

func (a *App) viewArchivePasswordModal(c *ui.Context) {
	p := a.palette
	st := &a.archivePwd
	title := a.t("archive.password_title")
	desc := a.tf("archive.password_desc", st.Entry.Name)

	ui.Column(c).Width(380).MaxWidthPercent(92).Padding(20).Gap(12).Radius(12).
		Background(p.BgElevated).Border(1, p.BorderDefault).
		Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.35)).Children(func() {
		ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, desc).FontSize(12.5).TextColor(p.TextSecondary)

		field := ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
		field.Children(func() {
			inp := a.styledTextInput(c.Key("archive-pwd-input"), &st.Password).
				Placeholder(a.t("archive.password_placeholder")).
				Password().
				Disabled(st.Busy)
			if st.FocusReq {
				inp.AutoFocus()
				st.FocusReq = false
			}
		})
		a.highlightFocusedInputFrame(field)

		if st.ErrMsg != "" {
			ui.Text(c, st.ErrMsg).FontSize(12).TextColor(p.AccentDanger)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).PaddingTop(4).Children(func() {
			cancelBtn := ui.Box(c.Key("archive-pwd-cancel")).Padding(7, 14).Radius(7).
				Background(p.BgHover).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("dialog.cancel")).
				Children(func() {
					ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextPrimary)
				})
			if cancelBtn.Clicked() && !st.Busy {
				a.closeArchivePasswordModal()
			}

			okLabel := a.t("preview.fab_extract_to")
			if st.Busy {
				okLabel = a.t("archive.extracting")
			}
			okBtn := ui.Box(c.Key("archive-pwd-ok")).Padding(7, 14).Radius(7).
				Background(p.TechBlue).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(okLabel).
				Children(func() {
					ui.Text(c, okLabel).FontSize(12.5).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
				})
			if okBtn.Clicked() && !st.Busy {
				a.submitArchivePasswordModal()
			}
		})
	})

	_ = time.Second
}
