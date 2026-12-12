package mainwin

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openRenameDialog(t *Tab, ent provider.Entry) {
	if t != nil && t.recentView() {
		return
	}
	if t != nil && t.workspaceView() {
		if rm, ok := a.workspaceMemberForEntry(t, ent); ok && rm.unavailable() {
			a.statusNote = a.workspaceUnavailableBadge(rm)
			return
		}
	}
	if isS3Host(ent.HostID) || (a.isAndroidShare(ent.HostID) && filepath.Dir(ent.Path) == "/") {
		return
	}
	if a.isProtectedICloudAppContainer(ent) {
		a.statusNote = a.t("icloud.note_container_protected")
		return
	}
	if a.isLegacyICloudStubEntry(ent) {
		a.openICloudStubGuardModal(t, ent, "rename")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogRename
	a.dialogTarget = t
	a.dialogEntry = ent
	a.dialogInput = ent.Name
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFolderDialog(t *Tab) {
	if t == nil {
		return
	}
	a.openNewFolderDialogInDir(t, t.Dir)
}

func (a *App) openNewFolderDialogInDir(t *Tab, targetDir string) {
	if t == nil || t.CategoryID != "" {
		return
	}
	if t.workspaceView() {
		a.statusNote = a.t("workspace.root_new_hint")
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if p, ok := a.s3Provider(t.HostID); ok && !p.ConditionalWrites() {
		a.statusNote = a.t("s3.write_unavailable")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogNewFolder
	a.dialogTarget = t
	a.dialogDir = targetDir
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFileDialog(t *Tab) {
	if t == nil {
		return
	}
	a.openNewFileDialogInDir(t, t.Dir)
}

func (a *App) openNewFileDialogInDir(t *Tab, targetDir string) {
	if t == nil || t.CategoryID != "" {
		return
	}
	if t.workspaceView() {
		a.statusNote = a.t("workspace.root_new_hint")
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if p, ok := a.s3Provider(t.HostID); ok && !p.Capabilities().Writable {
		a.statusNote = a.t("s3.write_unavailable")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogNewFile
	a.dialogTarget = t
	a.dialogDir = targetDir
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) submitDialog() {
	name := strings.TrimSpace(a.dialogInput)
	if name == "" || strings.ContainsAny(name, `/\`) {
		a.dialogErr = a.t("dialog.err_invalid_name")
		return
	}
	t := a.dialogTarget
	if t == nil {
		a.dialogOpen = false
		return
	}
	targetDir := a.dialogDir
	if targetDir == "" {
		targetDir = t.Dir
	}
	if p, ok := a.s3Provider(t.HostID); ok {
		if a.s3Task != nil {
			a.dialogErr = a.t("s3.busy")
			return
		}
		folder := a.dialogKind == DialogNewFolder
		target, err := s3prov.Child(targetDir, name, folder)
		if err != nil {
			a.dialogErr = err.Error()
			return
		}
		a.dialogOpen = false
		a.dialogKind = DialogNone
		a.dialogDir = ""
		a.startS3Create(p, target, folder)
		return
	}
	ctx := context.Background()
	var err error
	switch a.dialogKind {
	case DialogRename:
		newPath := joinPathForHost(a.dialogEntry.HostID, dirPathForHost(a.dialogEntry.HostID, a.dialogEntry.Path), name)
		if newPath == a.dialogEntry.Path {
			a.dialogOpen = false
			return
		}
		err = a.eng.FileOps.Rename(ctx, a.dialogEntry.HostID, a.dialogEntry.Path, newPath)
		if err == nil {
			if a.dialogEntry.IsDir {
				oldClean := cleanPathForHost(a.dialogEntry.HostID, a.dialogEntry.Path)
				newClean := cleanPathForHost(a.dialogEntry.HostID, newPath)
				if t.TreeExpanded[oldClean] {
					delete(t.TreeExpanded, oldClean)
					t.TreeExpanded[newClean] = true
				}
				delete(t.TreeChildren, oldClean)
			}
			if a.dialogEntry.HostID == provider.LocalHostID && a.eng.Store != nil {
				_ = a.eng.Store.RenameRecentOpen(ctx, string(a.dialogEntry.HostID), a.dialogEntry.Path, newPath)
			}
			a.syncPreviewTabsOnRename(a.dialogEntry.HostID, a.dialogEntry.Path, newPath)
			a.statusNote = a.tf("note.renamed", name)
			a.rewriteWorkspaceMemberPaths(a.dialogEntry.HostID, a.dialogEntry.Path, newPath)
		}
	case DialogNewFolder:
		dirPath := joinPathForHost(t.HostID, targetDir, name)
		err = a.eng.FileOps.Mkdir(ctx, t.HostID, dirPath)
		if err == nil {
			a.statusNote = a.tf("note.created_folder", name)
		}
	case DialogNewFile:
		filePath := joinPathForHost(t.HostID, targetDir, name)
		err = a.eng.FileOps.CreateFile(ctx, t.HostID, filePath)
		if err == nil {
			a.statusNote = a.tf("note.created_file", name)
		}
	}
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	if (a.dialogKind == DialogNewFolder || a.dialogKind == DialogNewFile) &&
		a.effectiveViewMode(t) == ViewTree &&
		cleanPathForHost(t.HostID, targetDir) != cleanPathForHost(t.HostID, t.Dir) {
		t.ensureTreeMaps()
		t.TreeExpanded[cleanPathForHost(t.HostID, targetDir)] = true
	}
	a.dialogOpen = false
	a.dialogKind = DialogNone
	a.dialogDir = ""
	a.reloadVisibleTabs()
}

func (a *App) viewActionDialog(c *ui.Context) {
	p := a.palette
	title := a.t("dialog.action")
	placeholder := a.t("dialog.enter_name")
	confirmLabel := a.t("dialog.confirm")
	switch a.dialogKind {
	case DialogRename:
		title = a.t("dialog.rename_title")
		placeholder = a.t("dialog.rename_placeholder")
		confirmLabel = a.t("dialog.rename_confirm")
	case DialogNewFolder:
		title = a.t("dialog.new_folder_title")
		placeholder = a.t("dialog.new_folder_placeholder")
		confirmLabel = a.t("dialog.create")
	case DialogNewFile:
		title = a.t("dialog.new_file_title")
		placeholder = a.t("dialog.new_file_placeholder")
		confirmLabel = a.t("dialog.create")
	}

	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		if a.dialogKind == DialogRename {
			ui.Text(c, a.dialogEntry.Path).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		} else if a.dialogDir != "" {
			ui.Text(c, a.dialogDir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		} else if a.dialogTarget != nil {
			ui.Text(c, a.dialogTarget.Dir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		dialogField := ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderStrong).Radius(7)
		dialogField.Children(func() {
			inp := a.styledTextInput(c, &a.dialogInput).Placeholder(placeholder)
			if inp.Submitted() {
				a.submitDialog()
			}
		})
		a.highlightFocusedInputFrame(dialogField)

		if a.dialogErr != "" {
			ui.Text(c, a.dialogErr).FontSize(11.5).TextColor(p.AccentDanger)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := a.glassActionButton(c, "dialog:cancel", a.t("dialog.cancel"), glassControlNeutral)
			if cancelBtn.Clicked() {
				a.dialogOpen = false
			}
			okBtn := a.glassActionButton(c, "dialog:confirm", confirmLabel, glassControlAccent)
			if okBtn.Clicked() {
				a.submitDialog()
			}
		})
	})
}

func (a *App) entryContextMenu(c *ui.Context, trigger ui.Element, t *Tab, ent provider.Entry, selected bool) bool {
	open := false
	options := a.contextMenuOptions()
	stylePanel := options.Panel
	// MyGo styles the panel only while it is drawn, so the highlight follows dismissal.
	options.Panel = func(panel ui.Element) {
		open = true
		stylePanel(panel)
	}
	trigger.PopoverMenu(func(m *ui.Menu) {
		a.markWindowInteracted()
		entries := []provider.Entry{ent}
		actionDir := a.targetDirForEntry(t, ent)
		if selected {
			entries = a.selectedEntries(t)
			actionDir = a.targetDirForAction(t, true)
		}
		a.buildEntryContextMenu(c, m, t, ent, entries, actionDir)
	}, options)
	return open
}

func (a *App) buildOpenWithSubmenu(m *ui.Menu, ent provider.Entry) {
	m.Submenu(a.t("menu.open_with"), func(sub *ui.Menu) {
		apps := a.openWithAppsForEntry(ent)
		if len(apps) == 0 {
			sub.Item(a.t("menu.open_with_none")).Disabled(true)
		} else {
			for i, rec := range apps {
				label := rec.Name
				if i == 0 {
					label = a.tf("menu.open_with_default", rec.Name)
				}
				it := sub.Item(label)
				if ic := a.menuIconForAppPath(rec.Path); ic != nil {
					it.Icon(ic)
				}
				if it.Chosen() {
					a.openEntryWithSpecificApp(ent, config.DefaultAppConfig{
						Name: rec.Name,
						ID:   rec.ID,
						Path: rec.Path,
					})
				}
				if i == 0 && len(apps) > 1 {
					sub.Separator()
				}
			}
		}
		sub.Separator()
		if a.effectivePlatform() == "darwin" {
			if sub.Item(a.t("menu.open_with_app_store")).Chosen() {
				a.openAppStoreForEntry(ent)
			}
		}
		if sub.Item(a.t("menu.open_with_other")).Chosen() {
			a.openAppPickerForEntry(ent)
		}
	})
}

func (a *App) buildEntryContextMenu(c *ui.Context, m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry, actionDir string) {
	t.clearPendingAutoPreview()
	if t != nil && t.workspaceView() {
		a.buildWorkspaceEntryMenu(c, m, t, ent, selEnts)
		return
	}
	if p, ok := a.s3Provider(ent.HostID); ok {
		a.buildS3EntryMenu(c, m, t, p, ent, selEnts)
		return
	}
	if a.isAndroidShare(ent.HostID) {
		a.androidEntryMenu(m, t, ent, selEnts)
		return
	}
	selCount := len(selEnts)
	multi := selCount > 1
	readOnly := t.recentView()

	inTree := a.effectiveViewMode(t) == ViewTree
	isMacApp := a.isLocalMacApp(ent)
	isProtectedApp := a.isProtectedICloudAppContainer(ent)
	allProtectedApps := len(selEnts) > 0
	for _, se := range selEnts {
		if !a.isProtectedICloudAppContainer(se) {
			allProtectedApps = false
			break
		}
	}
	if !multi {
		if isMacApp {
			if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
				a.openEntry(t, ent)
			}
			if m.Item(a.t("menu.show_package_contents")).Chosen() {
				a.openPackageContents(t, ent)
			}
		} else if inTree && ent.IsDir {
			clean := cleanPathForHost(ent.HostID, ent.Path)
			toggleLbl := a.t("menu.expand_folder")
			if t.TreeExpanded[clean] {
				toggleLbl = a.t("menu.collapse_folder")
			}
			if m.Item(toggleLbl).Shortcut(0, ui.KeyEnter).Chosen() {
				a.toggleTreeDir(t, ent.Path)
			}
			if m.Item(a.t("menu.enter_folder")).Chosen() {
				a.openEntry(t, ent)
			}
		} else {
			if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
				a.openEntry(t, ent)
			}
			if !ent.IsDir && ent.HostID == provider.LocalHostID {
				a.buildOpenWithSubmenu(m, ent)
			}
		}
		if !ent.IsDir && ent.HostID == provider.LocalHostID {
			switch a.entryCloudState(ent) {
			case provider.CloudOnly:
				if m.Item(a.t("icloud.menu_download")).Chosen() {
					a.downloadICloudEntry(t, ent, false)
				}
			case provider.CloudDownloading:
				m.Item(a.t("icloud.downloading")).Disabled(true)
			default:
				if !readOnly && a.isICloudPath(ent.Path) {
					if m.Item(a.t("icloud.menu_evict")).Chosen() {
						a.evictICloudEntry(t, ent)
					}
				}
			}
		}
		if t.CategoryID != "" {
			if m.Item(a.t("menu.reveal_in_folder")).Chosen() {
				parentDir := dirPathForHost(ent.HostID, ent.Path)
				a.navigateTo(t, ent.HostID, parentDir, ent.Name)
			}
		}
		if !ent.IsDir {
			if m.Item(a.t("menu.open_preview_tab")).Chosen() {
				a.openFileInNewPreviewTab(ent)
			}
			if a.menuShortcut(m.Item(a.t("menu.split_preview_right")), shortcut.ActionSplitPreviewRight).Chosen() {
				a.splitEntryRight(ent)
			}
		}
		if ent.IsDir {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openEntryInNewTabInPane(a.paneIDForTab(t), ent)
			}
			if !isMacApp {
				canSplit := a.dirPaneCount() < maxDirPanes
				if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
					a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitHorizontal)
				}
				if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
					a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitVertical)
				}
			}
			if m.Item(a.t("menu.open_terminal")).Chosen() {
				a.openInTerminal(ent.Path, ent.IsDir)
			}
		}
		if ent.IsDir && !isMacApp && ent.HostID == provider.LocalHostID {
			if a.isFavoritePath(ent.Path) {
				if m.Item(a.t("menu.remove_favorite")).Chosen() {
					a.removeFavorite(ent.Path)
				}
			} else {
				if m.Item(a.t("menu.add_favorite")).Chosen() {
					a.addFavorite(ent.Path)
				}
			}
		}
		a.buildAddToWorkspaceMenu(m, selEnts)
		m.Separator()
	}

	if multi {
		a.buildAddToWorkspaceMenu(m, selEnts)
	}

	if len(selEnts) > 0 {
		selPaths := make([]string, 0, len(selEnts))
		for _, e := range selEnts {
			selPaths = append(selPaths, e.Path)
		}
		if ent.HostID != provider.LocalHostID {
			dlLbl := a.t("transfer.menu_download_local")
			if multi {
				dlLbl = a.tf("transfer.menu_download_local_n", selCount)
			}
			if m.Item(dlLbl).Chosen() {
				a.startDownloadToLocal(ent.HostID, selPaths)
			}
			m.Separator()
		} else {
			remoteHosts := a.remoteHosts()
			m.Submenu(a.t("transfer.menu_send_to_remote"), func(sub *ui.Menu) {
				if len(remoteHosts) == 0 {
					sub.Item(a.t("transfer.menu_no_remote_hosts")).Disabled(true)
					return
				}
				for _, h := range remoteHosts {
					host := h
					label := host.Name
					if !host.Capabilities.Writable {
						label += " (RO)"
					}
					if sub.Item(label).Disabled(!host.Capabilities.Writable).Chosen() {
						a.OpenSendToRemoteModal(host.ID, selPaths)
					}
				}
			})
			m.Separator()
		}
	}

	if !readOnly && a.eng.NativeTagsSupported(ent.HostID) {
		tagLbl := a.t("menu.finder_tags")
		if multi {
			tagLbl = a.tf("menu.finder_tags_n", selCount)
		}
		editable := ent.NativeTagsKnown
		for _, selected := range selEnts {
			if !selected.NativeTagsKnown {
				editable = false
				break
			}
		}
		if m.Item(tagLbl).Disabled(!editable).Chosen() {
			a.openNativeTagPicker(t, ent)
		}
		m.Separator()
	}

	copyLbl, cutLbl, trashLbl := a.t("menu.copy"), a.t("menu.cut"), a.t("menu.trash")
	if multi {
		copyLbl = a.tf("menu.copy_n", selCount)
		cutLbl = a.tf("menu.cut_n", selCount)
		trashLbl = a.tf("menu.trash_n", selCount)
	}
	if a.menuShortcut(m.Item(copyLbl), shortcut.ActionCopy).Chosen() {
		a.copyEntriesToClipboard(t, selEnts, false)
	}
	if !readOnly && !allProtectedApps {
		if a.menuShortcut(m.Item(cutLbl), shortcut.ActionCut).Chosen() {
			a.copyEntriesToClipboard(t, selEnts, true)
		}
	}
	if a.menuShortcut(m.Item(a.t("menu.paste")), shortcut.ActionPaste).Disabled(a.clipboard == nil || len(a.clipboard.Paths) == 0 || t.CategoryID != "" || t.workspaceView()).Chosen() {
		a.pasteClipboardInDir(t, actionDir)
	}
	if len(selEnts) > 0 {
		selPaths := make([]string, 0, len(selEnts))
		for _, e := range selEnts {
			selPaths = append(selPaths, e.Path)
		}
		hostID := selEnts[0].HostID
		if tabTargets := a.moveToTabTargets(hostID, selPaths); !readOnly && len(tabTargets) > 0 {
			moveLbl := a.t("menu.move_to_tab")
			if multi {
				moveLbl = a.tf("menu.move_to_tab_n", selCount)
			}
			m.Submenu(moveLbl, func(sub *ui.Menu) {
				for _, target := range tabTargets {
					dstDir := target.Tab.Dir
					if sub.Item(target.Label).Chosen() {
						a.initiateSameHostMove(hostID, selPaths, dstDir)
					}
				}
			})
		}
	}
	if !multi {
		if a.menuShortcut(m.Item(a.t("menu.copy_path")), shortcut.ActionCopyPath).Chosen() {
			c.WriteClipboard(ent.Path)
			a.statusNote = a.t("note.copied_path")
		}
	}
	if !readOnly {
		m.Separator()
		if !multi && !isProtectedApp {
			if a.menuShortcut(m.Item(a.t("menu.rename")), shortcut.ActionRename).Chosen() {
				a.openRenameDialog(t, ent)
			}
		}
		if t.CategoryID == "" && !t.workspaceView() {
			if a.menuShortcut(m.Item(a.t("menu.new_folder")), shortcut.ActionNewFolder).Chosen() {
				a.openNewFolderDialogInDir(t, actionDir)
			}
			if a.menuShortcut(m.Item(a.t("menu.new_file")), shortcut.ActionNewFile).Chosen() {
				a.openNewFileDialogInDir(t, actionDir)
			}
		}
		m.Separator()
		if !allProtectedApps {
			if a.menuShortcut(m.Item(trashLbl), shortcut.ActionTrash).Danger().Chosen() {
				a.trashEntries(t, selEnts)
			}
		}
	}
}

func (a *App) buildDirContextMenu(m *ui.Menu, t *Tab) {
	t.clearPendingAutoPreview()
	if p, ok := a.s3Provider(t.HostID); ok {
		a.buildS3DirMenu(m, t, p, t.Dir)
		return
	}
	if a.isAndroidShare(t.HostID) {
		a.androidDirectoryMenu(m, t, t.Dir)
		return
	}
	if a.menuShortcut(m.Item(a.t("menu.new_folder")), shortcut.ActionNewFolder).Disabled(t.CategoryID != "" || t.workspaceView()).Chosen() {
		a.openNewFolderDialog(t)
	}
	if a.menuShortcut(m.Item(a.t("menu.new_file")), shortcut.ActionNewFile).Disabled(t.CategoryID != "" || t.workspaceView()).Chosen() {
		a.openNewFileDialog(t)
	}
	if a.menuShortcut(m.Item(a.t("menu.paste")), shortcut.ActionPaste).Disabled(a.clipboard == nil || t.CategoryID != "" || t.workspaceView()).Chosen() {
		a.pasteClipboardInDir(t, t.Dir)
	}
	if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
		m.Separator()
		if m.Item(a.t("menu.collapse_all")).Chosen() {
			a.collapseAllTreeDirs(t)
		}
	}
	m.Separator()
	if m.Item(a.t("menu.open_terminal")).Disabled(t.CategoryID != "").Chosen() {
		a.openInTerminal(t.Dir, true)
	}
	if t.CategoryID == "" && t.HostID == provider.LocalHostID && t.Dir != "" {
		m.Separator()
		if a.isFavoritePath(t.Dir) {
			if m.Item(a.t("menu.remove_favorite")).Chosen() {
				a.removeFavorite(t.Dir)
			}
		} else {
			if m.Item(a.t("menu.add_favorite")).Chosen() {
				a.addFavorite(t.Dir)
			}
		}
	}
}

func (a *App) buildFavoriteContextMenu(m *ui.Menu, fav favoriteItem, hostID provider.HostID, idx, total int) {
	favEnt := provider.Entry{
		HostID: hostID,
		Path:   fav.Path,
		Name:   a.favoriteDisplayLabelForHost(hostID, fav),
		IsDir:  true,
	}
	if m.Item(a.t("menu.open_new_tab")).Chosen() {
		a.openInNewTab(favEnt)
	}
	canSplit := a.dirPaneCount() < maxDirPanes
	if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, favEnt, SplitHorizontal)
	}
	if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, favEnt, SplitVertical)
	}
	if hostID != provider.LocalHostID {
		return
	}
	if m.Item(a.t("menu.open_terminal")).Chosen() {
		a.openInTerminal(fav.Path, true)
	}
	m.Separator()
	if m.Item(a.t("menu.move_up")).Disabled(idx <= 0).Chosen() {
		a.moveFavorite(fav.Path, -1)
	}
	if m.Item(a.t("menu.move_down")).Disabled(idx >= total-1).Chosen() {
		a.moveFavorite(fav.Path, 1)
	}
	m.Separator()
	if m.Item(a.t("menu.remove_favorite")).Danger().Chosen() {
		a.removeFavorite(fav.Path)
	}
	if m.Item(a.t("menu.reset_favorites")).Chosen() {
		a.resetDefaultFavorites()
	}
}

func (a *App) viewQuickJumpModal(c *ui.Context) {
	p := a.palette
	pq := search.ParseQuery(a.quickQuery)

	ui.Column(c).Width(640).MaxHeight(450).Children(func() {
		var submitted bool
		// Top Search Input + Mode Pills
		quickField := ui.Row(c).FillWidth().Height(48).PaddingX(14).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
		quickField.Children(func() {
			ui.Icon(c, theme.IconSearch).Size(16, 16).TextColor(p.TextSecondary)
			inp := a.styledTextInput(c, &a.quickQuery).
				Placeholder(a.t("quick.placeholder")).
				AutoFocus().
				OnTextKey(func(k ui.TextKey) bool {
					switch {
					case k.Mods == ui.Ctrl && k.Key == ui.KeyN:
						a.moveQuickSelection(1)
						return true
					case k.Mods == ui.Ctrl && k.Key == ui.KeyP:
						a.moveQuickSelection(-1)
						return true
					case k.Mods == 0 && k.Key == ui.KeyTab:
						if _, ok := a.quickWorkspaceTarget(); ok {
							a.toggleQuickWorkspaceScope()
							return true
						}
						if _, ok := a.quickDirectoryTarget(); ok {
							a.toggleQuickScope()
							return true
						}
					}
					return false
				})
			if a.quickQuery != a.quickPendingQ {
				a.scheduleQuickSearch()
			}
			a.quickScopeTab(c)
			submitted = inp.Submitted()
			a.modePill(c, a.t("quick.pill_dirs"), pq.Mode == search.ModeDirsOnly, "/")
			a.modePill(c, a.t("quick.pill_tag"), pq.Mode == search.ModeTag, "#")
			a.modePill(c, a.t("quick.pill_text"), pq.Mode == search.ModeContent, "?")
			a.modePill(c, a.t("quick.pill_host"), pq.Mode == search.ModeHost, "@")
		})
		a.highlightFocusedInputUnderline(quickField)

		// Register all Quick-Jump shortcuts unconditionally inside the modal scope
		// so every key stays registered across frames without short-circuiting.
		toggleClose := a.shortcut(c, shortcut.ActionQuickJump)
		moveDown := c.Shortcut(0, ui.KeyDown)
		moveDownCtrl := c.Shortcut(ui.Ctrl, ui.KeyN)
		moveUp := c.Shortcut(0, ui.KeyUp)
		moveUpCtrl := c.Shortcut(ui.Ctrl, ui.KeyP)
		enterKey := c.Shortcut(0, ui.KeyEnter)
		cmdEnter := c.Shortcut(ui.Cmd, ui.KeyEnter)
		altEnter := c.Shortcut(ui.Alt, ui.KeyEnter)

		var keyAction func()
		switch {
		case toggleClose:
			keyAction = func() { a.closeQuickJump() }
		case (submitted || enterKey) && a.quickSearchTimer != nil:
			keyAction = a.runQuickSearch
		case moveDown || moveDownCtrl:
			a.moveQuickSelection(1)
		case moveUp || moveUpCtrl:
			a.moveQuickSelection(-1)
		}
		if keyAction == nil && a.quickQuery == a.quickResultsQ && len(a.quickHits) > 0 {
			if a.quickSelected < 0 {
				a.quickSelected = 0
			} else if a.quickSelected >= len(a.quickHits) {
				a.quickSelected = len(a.quickHits) - 1
			}
			hit := a.quickHits[a.quickSelected]
			switch {
			case submitted || enterKey:
				keyAction = func() { a.activateQuickHit(hit) }
			case cmdEnter && hit.HostID == provider.LocalHostID:
				keyAction = func() { a.withCurrentQuickHit(hit, a.openLocalEntryWithOS) }
			case altEnter && hit.HostID == provider.LocalHostID:
				keyAction = func() {
					a.withCurrentQuickHit(hit, func(entry provider.Entry) { a.openInTerminal(entry.Path, entry.IsDir) })
				}
			}
		}

		// Section header
		ui.Row(c).FillWidth().Padding(8, 14, 4, 14).Children(func() {
			ui.Spacer(c)
			ui.Text(c, a.tf("quick.hits", len(a.quickHits))).FontSize(10.5).TextColor(p.TextMuted)
		})

		if a.quickWorkspaceID != "" {
			name := a.quickWorkspaceID
			if ws, ok := a.workspaceByID(a.quickWorkspaceID); ok {
				name = ws.Name
			}
			ui.Text(c, a.tf("quick.workspace_scope", name)).FontSize(11).TextColor(p.TextMuted)
		} else if a.quickScanDir != "" {
			ui.Text(c, a.tf("quick.scan_scope", a.quickScanDir)).FontSize(11).TextColor(p.TextMuted)
		} else if pq.Mode == search.ModeTag {
			ui.Text(c, a.t("quick.known_scope")).FontSize(11).TextColor(p.TextMuted)
		}

		// Results list with character-level fuzzy match highlighting.
		// No hits stay in one compact block while the search is in flight,
		// so the palette does not grow into the loading skeleton and then
		// shrink back when nothing matches.
		var pendingHit *search.Hit
		if len(a.quickHits) == 0 {
			label := a.t("quick.empty")
			switch {
			case a.quickSearching:
				label = a.t("quick.searching")
			case a.quickStatus == search.Unavailable:
				label = a.t("quick.unavailable")
			case a.quickStatus == search.Canceled:
				label = a.t("quick.canceled")
			}
			ui.Box(c).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			hits := a.quickHits
			ui.List(c, &a.quickList, len(hits), func(i int) {
				hit := hits[i]
				sel := i == a.quickSelected
				row := ui.Row(c).FillWidth().Height(36).PaddingX(10).Gap(8).
					AlignItems(ui.Center).Radius(7).Cursor(ui.CursorPointer).KeepFocus()
				hovered := row.Hovered()
				if sel {
					row.Background(p.BgActive)
				} else if hovered {
					row.Background(p.BgHover)
				}
				row.Children(func() {
					ent := provider.Entry{
						HostID: hit.HostID,
						Path:   hit.Path,
						Name:   hit.Name,
						IsDir:  hit.IsDir,
					}
					if ent.Name == "" {
						ent.Name = filepath.Base(hit.Path)
					}
					a.viewFileIcon(c, ent, 15, 64)
					spans := buildMatchSpans(hit.DisplayPath, hit.MatchIndices, p)
					ui.Column(c).Grow(1).Children(func() {
						ui.RichText(c, spans...).FontSize(13).SingleLine().TruncateStart()
						if hit.Line > 0 {
							ui.Text(c, a.tf("quick.line", hit.Line, hit.Snippet)).FontSize(10.5).SingleLine()
						}
					})
					tagName, _, tagColor, native := a.entryNativeTagDisplay(provider.Entry{
						HostID:     hit.HostID,
						NativeTags: hit.NativeTags,
					})
					if tagName != "" {
						ui.Box(c).Padding(1, 6).Radius(4).Border(1, p.BorderDefault).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
								if native {
									ui.Box(c).Size(6, 6).Radius(99).Background(finderTagColor(tagColor, false, p))
								}
								ui.Text(c, "#"+tagName).FontSize(10.5).TextColor(p.TextSecondary)
							})
						})
					}
					ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgKbd).Children(func() {
						ui.Text(c, "@"+string(hit.HostID)).FontSize(10.5).TextColor(p.TextMuted)
					})
				})
				if row.Clicked() {
					h := hit
					pendingHit = &h
				}
			}).Height(296).FillWidth().PaddingX(8).PaddingY(4)
		}

		// Footer shortcut hints
		ui.Row(c).FillWidth().Height(34).PaddingX(14).AlignItems(ui.Center).Gap(14).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			a.kbdHint(c, "↑↓", a.t("quick.hint_nav"))
			a.kbdHint(c, "↵", a.t("quick.hint_jump"))
			a.kbdHint(c, "⌘↵", a.t("quick.hint_open"))
			a.kbdHint(c, "⌥↵", a.t("quick.hint_term"))
			ui.Spacer(c)
			a.kbdHint(c, "Esc", a.t("quick.hint_close"))
		})

		if keyAction != nil {
			keyAction()
		} else if pendingHit != nil {
			a.activateQuickHit(*pendingHit)
		}
	})
}

func (a *App) quickScopeTab(c *ui.Context) {
	p := a.palette
	if wsID, ok := a.quickWorkspaceTarget(); ok {
		_ = wsID
		label := a.t("quick.tab_scope_subdir")
		fg := p.TextMuted
		if a.quickWorkspaceID != "" {
			label = a.t("quick.tab_scope_global")
			fg = p.AccentInfo
		}
		b := ui.Box(c).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).KeepFocus()
		if b.Hovered() {
			b.Background(p.BgHover)
		}
		b.Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(fg)
		})
		if b.Clicked() {
			a.toggleQuickWorkspaceScope()
		}
		return
	}
	if _, ok := a.quickDirectoryTarget(); !ok {
		return
	}
	label := a.t("quick.tab_scope_subdir")
	fg := p.TextMuted
	if a.quickScanDir != "" {
		label = a.t("quick.tab_scope_global")
		fg = p.AccentInfo
	}
	b := ui.Box(c).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).KeepFocus()
	if b.Hovered() {
		b.Background(p.BgHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(fg)
	})
	if b.Clicked() {
		a.toggleQuickScope()
	}
}

func buildMatchSpans(displayPath string, matchIndices []int, p theme.Palette) []ui.Span {
	if len(matchIndices) == 0 {
		return []ui.Span{{Text: displayPath, Color: p.TextPrimary}}
	}
	hitSet := make(map[int]bool, len(matchIndices))
	for _, idx := range matchIndices {
		hitSet[idx] = true
	}
	runes := []rune(displayPath)
	var spans []ui.Span
	var buf strings.Builder
	curHit := hitSet[0]

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		if curHit {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextMatch, Weight: 600})
		} else {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextSecondary})
		}
		buf.Reset()
	}

	for i, r := range runes {
		isHit := hitSet[i]
		if i > 0 && isHit != curHit {
			flush()
			curHit = isHit
		}
		buf.WriteRune(r)
	}
	flush()
	return spans
}

func (a *App) modePill(c *ui.Context, label string, active bool, prefix string) {
	p := a.palette
	b := ui.Box(c).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).KeepFocus()
	targetBg := p.BgInput
	targetBorder := p.BorderDefault
	targetFg := p.TextMuted
	if active {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
		targetFg = p.TextPrimary
	} else if b.Hovered() {
		targetBg = p.BgHover
		targetBorder = p.BorderStrong
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	border := b.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := b.AnimateColor("fg", targetFg, hoverColorAnim)
	b.Background(bg).Border(1, border).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(fg)
	})
	if b.Clicked() {
		a.quickQuery = prefix
		a.quickSelected = 0
		a.quickList.ScrollIntoView(0)
		a.runQuickSearch()
	}
}

func (a *App) kbdHint(c *ui.Context, key, label string) {
	p := a.palette
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
			ui.Text(c, key).FontSize(10.5).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted)
	})
}
