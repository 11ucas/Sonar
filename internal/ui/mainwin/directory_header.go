package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewFloatingDirectoryHeader(c *ui.Context, t *Tab) fileListColumns {
	p := a.palette
	if t == nil {
		return fileListColumns{}
	}
	headerHeight := a.directoryHeaderInset(t)
	bodyHeight := headerHeight - dirTopBarHeight
	if bodyHeight < 0 {
		bodyHeight = 0
	}
	header := ui.Box(c.Key("directory:floating-header")).
		Absolute().Top(dirTopBarHeight).Left(0).Right(0).Height(bodyHeight).ZIndex(10)

	var cols fileListColumns
	header.Children(func() {
		scrim := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
		if c.Preferences().ReduceTransparency {
			scrim.Background(p.BgCanvas)
		} else {
			scrim.Gradient(p.BgCanvas.Alpha(0.94), p.BgCanvas.Alpha(0.74), 180)
			ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(10).PassThrough().
				Material(glass.ScrollEdge{Background: p.BgCanvas})
		}

		ui.Column(c).Absolute().Top(0).Left(filePaneEdgeInset).Right(0).Bottom(0).
			PaddingTop(dirBreadcrumbTopInset).Gap(dirHeaderGap).Children(func() {
			// Back / Forward + Breadcrumb (click empty area, active segment, or ⌘L
			// to edit path directly) + Quick Actions.
			ui.Row(c).FillWidth().Height(dirBreadcrumbHeight).PaddingRight(filePaneEdgeInset).
				AlignItems(ui.Center).Gap(4).Children(func() {
				if a.navArrowBtn(c, theme.IconBack, a.t("pane.back"), len(t.BackStack) > 0).Clicked() {
					a.focusPaneForTab(t)
					a.goBack(t)
				}
				if a.navArrowBtn(c, theme.IconForward, a.t("pane.forward"), len(t.ForwardStack) > 0).Clicked() {
					a.focusPaneForTab(t)
					a.goForward(t)
				}

				if t.PathEditing {
					borderC := p.BorderStrong
					if t.PathErr != "" {
						borderC = p.AccentDanger
					}
					pathField := ui.Row(c).Grow(1).MinWidth(0).Height(26).PaddingX(8).AlignItems(ui.Center).Gap(6).
						Background(p.BgInput).Border(1, borderC).Radius(8)
					pathField.Children(func() {
						inp := a.styledTextInput(c, &t.PathInput).
							Placeholder(a.t("pane.path_placeholder"))
						if t.PathFocusReq {
							inp.Focus(ui.FocusOptions{PreventScroll: true})
							inp.SetTextSelection(0, len([]rune(t.PathInput)))
							t.PathFocusReq = false
						}
						if inp.Submitted() {
							a.submitPathInput(t)
						} else if inp.FocusLeft() {
							a.cancelPathEdit(t)
						}
						if a.directoryIconButton(c, "path-go-btn", theme.IconForward, a.t("pane.go_path")).KeepFocus().Clicked() {
							a.submitPathInput(t)
						}
					})
					if t.PathErr == "" {
						a.highlightFocusedInputFrame(pathField)
					}
				} else {
					ui.Row(c.Key("directory:breadcrumbs")).Grow(1).MinWidth(0).Height(26).AlignItems(ui.Center).ClipX().Children(func() {
						if t.recentView() {
							ui.Text(c, a.t("sidebar.recent")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
							return
						}
						if t.CategoryID != "" {
							crumbLabel := a.t("sidebar.tags")
							ui.Text(c, crumbLabel).FontSize(12).TextColor(p.TextMuted).SingleLine()
							ui.Text(c, "/").FontSize(12).TextColor(p.TextMuted)
							ui.Text(c, t.CategoryLbl).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
						} else {
							segs := a.breadcrumbsForTab(t)
							a.viewDirectoryBreadcrumbs(c, t, segs)
						}
						editStrip := ui.Box(c.Key("directory:edit-strip")).Grow(1).Height(26).Cursor(ui.CursorText).Tooltip(a.t("pane.click_edit_strip"))
						if editStrip.Clicked() {
							a.focusPaneForTab(t)
							a.startPathEdit(t)
						}
					})
				}

				if t.DirAccess == nil {
					switch {
					case t.recentView():
						if a.directoryIconButton(c, "recent:refresh", theme.IconRefresh, a.t("recent.refresh")).Clicked() {
							a.focusPaneForTab(t)
							a.loadRecentItems(t, false)
						}
					case t.CategoryID == "" && isS3Host(t.HostID):
						if s3, ok := a.s3Provider(t.HostID); ok {
							a.viewS3DirectoryActions(c, t, s3)
						}
					case t.CategoryID == "" && a.isAndroidShare(t.HostID):
						if a.directoryIconButton(c, "android-refresh", theme.IconRefresh, a.t("s3.refresh")).Clicked() {
							a.refreshTabPreserveSelection(t)
						}
						if t.Dir != "/" {
							if a.directoryIconButton(c, "android-upload", theme.IconUpload, a.t("android.upload")).Clicked() {
								a.pickAndroidUpload(t.HostID, t.Dir)
							}
							if a.directoryIconButton(c, "android-mkdir", theme.IconFolderPlus, a.t("menu.new_folder")).Clicked() {
								a.openNewFolderDialog(t)
							}
						}
					case t.CategoryID == "" && !isS3Host(t.HostID):
						if t.HostID == provider.LocalHostID && t.IsGitRepo {
							a.viewGitQuickOpenButton(c, t)
						}
						if a.directoryIconButton(c, "directory:new-folder", theme.IconFolderPlus, a.t("pane.new_folder_tip")).Clicked() {
							a.openNewFolderDialog(t)
						}
						if a.directoryIconButton(c, "directory:terminal", theme.IconTerminal, a.t("pane.open_terminal_dir")).Clicked() {
							a.openInTerminal(t.Dir, true)
						}
					}
					if t.CategoryID == "" {
						showHidden := a.tabShowHidden(t)
						if a.directoryToggleIconButton(c, "directory:hidden-files", theme.IconHiddenFiles, a.hiddenFilesTooltip(t), showHidden).Clicked() {
							a.toggleTabShowHidden(t)
						}
						tip := a.tf("pane.find_directory_tip", a.ShortcutDisplay(shortcut.ActionFind))
						if t.SearchOpen {
							tip = a.t("pane.close_directory_search")
						}
						if a.directoryIconButton(c, "directory:search", theme.IconSearch, tip).Clicked() {
							a.focusPaneForTab(t)
							if t.SearchOpen {
								a.closeDirectorySearch(t)
							} else {
								a.openDirectorySearch(t)
							}
						}
					}
				}
			})

			if t.CategoryID != "" || t.SearchOpen {
				a.viewDirectoryFilter(c, t)
			}
			if t.recentView() {
				a.viewRecentSubTabs(c, t)
			}

			if a.showsDirectoryColumnHeader(t) {
				headerRow := ui.Row(c.Key("folder:column-header")).AlignSelf(ui.Stretch).
					Height(dirColumnHeaderHeight).MarginRight(filePaneEdgeInset).PaddingX(fileListRowPadX).
					AlignItems(ui.Center).Gap(fileListColumnGap).
					Background(p.BgCanvas.Alpha(0.90)).
					BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
				cols = a.viewDirectoryColumnHeader(c, t, headerRow)
			}
		})
	})
	return cols
}

func (a *App) viewDirectoryColumnHeader(c *ui.Context, t *Tab, header ui.Element) fileListColumns {
	showTag := a.eng.NativeTagsSupported(t.HostID)
	if t.recentView() {
		cols := a.fileListColumns(header, false, false, showTag)
		header.Children(func() {
			ui.Text(c, a.t("pane.col_name")).FontSize(11.5).TextColor(a.palette.TextMuted).Grow(1).Shrink(1).MinWidth(0)
			if cols.Tag {
				ui.Text(c, a.t("pane.col_tag")).FontSize(11.5).TextColor(a.palette.TextMuted).Width(fileListTagColumnWidth).Shrink(0)
			}
			if cols.Size {
				ui.Text(c, a.t("pane.col_size")).FontSize(11.5).TextColor(a.palette.TextMuted).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
			}
			if cols.Modified {
				ui.Text(c, a.recentTimeColumnTitle(t.RecentTab)+" ↓").FontSize(11.5).TextColor(a.palette.TextSecondary).Width(fileListModifiedColumnWidth).Shrink(0).TextAlign(ui.End)
			}
		})
		return cols
	}

	showAdded := t.CategoryID == ""
	tree := a.effectiveViewMode(t) == ViewTree
	cols := a.fileListColumns(header, showAdded, tree, showTag)
	header.Children(func() {
		if a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Shrink(1).MinWidth(0).Clicked() {
			a.toggleSortForTab(t, SortName)
		}
		if cols.Tag {
			ui.Text(c, a.t("pane.col_tag")).FontSize(11.5).TextColor(a.palette.TextMuted).Width(fileListTagColumnWidth).Shrink(0)
		}
		a.viewFileListMetaHeaders(c, t, cols)
	})
	return cols
}
