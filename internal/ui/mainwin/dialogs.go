package mainwin

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openRenameDialog(t *Tab, ent provider.Entry) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if isS3Host(ent.HostID) || (a.isAndroidShare(ent.HostID) && filepath.Dir(ent.Path) == "/") {
		return
	}
	if a.isReadOnlyPathForHost(ent.HostID, path.Dir(ent.Path)) {
		a.statusNote = a.t("android.read_only")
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
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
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
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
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
	var renamedPath string
	switch a.dialogKind {
	case DialogRename:
		oldEntry := a.dialogEntry
		newPath := joinPathForHost(oldEntry.HostID, dirPathForHost(oldEntry.HostID, oldEntry.Path), name)
		if newPath == oldEntry.Path {
			a.dialogOpen = false
			return
		}
		if exists, dstIsDir := a.pathExistsForHost(ctx, oldEntry.HostID, newPath); exists {
			a.dialogOpen = false
			a.dialogKind = DialogNone
			a.dialogDir = ""
			a.resolveRenameConflict(t, oldEntry, name, newPath, dstIsDir)
			return
		}
		err = a.eng.FileOps.Rename(ctx, oldEntry.HostID, oldEntry.Path, newPath)
		if errors.Is(err, provider.ErrConflict) {
			a.dialogOpen = false
			a.dialogKind = DialogNone
			a.dialogDir = ""
			_, dstIsDir := a.pathExistsForHost(ctx, oldEntry.HostID, newPath)
			a.resolveRenameConflict(t, oldEntry, name, newPath, dstIsDir)
			return
		}
		if err == nil {
			a.applyRenameSuccess(t, oldEntry, newPath)
			renamedPath = newPath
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
	if renamedPath != "" && a.isGalleryActive(t) && a.selectPathInTab(t, renamedPath) {
		a.ensureGallerySelectionVisible(t, false)
		a.syncPreviewForTab(t)
	}
	a.refreshMultiColumnDirs(t)
}

func (a *App) applyRenameSuccess(t *Tab, ent provider.Entry, newPath string) {
	ctx := context.Background()
	if ent.IsDir && t != nil {
		oldClean := cleanPathForHost(ent.HostID, ent.Path)
		newClean := cleanPathForHost(ent.HostID, newPath)
		if t.TreeExpanded[oldClean] {
			delete(t.TreeExpanded, oldClean)
			t.TreeExpanded[newClean] = true
		}
		delete(t.TreeChildren, oldClean)
	}
	if ent.HostID == provider.LocalHostID && a.eng.Store != nil {
		_ = a.eng.Store.RenameRecentOpen(ctx, string(ent.HostID), ent.Path, newPath)
	}
	a.syncPreviewTabsOnRename(ent.HostID, ent.Path, newPath)
	a.statusNote = a.tf("note.renamed", filepath.Base(newPath))
}

// resolveRenameConflict opens the unified conflict dialog when an inline rename
// targets an existing file or directory. The source item is never overwritten
// unless the user explicitly chooses Overwrite.
func (a *App) resolveRenameConflict(t *Tab, ent provider.Entry, name, newPath string, dstIsDir bool) {
	entryCopy := ent
	tab := t
	conflicts := []moveConflictItem{{
		Src:      ent.Path,
		Dst:      newPath,
		Name:     name,
		SrcIsDir: ent.IsDir,
		DstIsDir: dstIsDir,
	}}
	used := map[string]bool{}
	a.markWindowInteracted()
	a.moveConflict = &moveConflictState{
		HostID:    ent.HostID,
		DstDir:    dirPathForHost(ent.HostID, ent.Path),
		Conflicts: conflicts,
		UsedDsts:  used,
		Action:    "rename",
		OnResolved: func(pairs []fileops.MovePair, skipped int) {
			if len(pairs) == 0 {
				return
			}
			pair := pairs[0]
			ctx := context.Background()
			label := "Rename " + name
			if _, err := a.eng.FileOps.BatchMove(ctx, entryCopy.HostID, []fileops.MovePair{pair}, label); err != nil {
				a.statusNote = a.tf("note.rename_failed", err.Error())
				return
			}
			if cleanPathForHost(entryCopy.HostID, pair.Dst) != cleanPathForHost(entryCopy.HostID, entryCopy.Path) {
				a.applyRenameSuccess(tab, entryCopy, pair.Dst)
				a.reloadVisibleTabs()
				if tab != nil && a.isGalleryActive(tab) && a.selectPathInTab(tab, pair.Dst) {
					a.ensureGallerySelectionVisible(tab, false)
					a.syncPreviewForTab(tab)
				}
				if tab != nil {
					a.refreshMultiColumnDirs(tab)
				}
			}
		},
	}
	a.moveConflictOpen = true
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
		if selected {
			entries = a.selectedEntries(t)
		}
		a.buildEntryContextMenu(c, m, t, ent, entries)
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

// buildOpenToSubmenu groups secondary opening surfaces (tabs, windows, split
// views, preview tabs and terminal) under one submenu so the top-level entry
// menu stays focused on high-frequency actions.
func (a *App) buildOpenToSubmenu(m *ui.Menu, t *Tab, ent provider.Entry, isMacApp bool) {
	m.Submenu(a.t("menu.open_to"), func(sub *ui.Menu) {
		if ent.IsDir {
			if sub.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openEntryInNewTabInPane(a.paneIDForTab(t), ent)
			}
			if !isMacApp {
				a.appendOpenInNewWindowItem(sub, NewDirectoryWindowTarget(ent.HostID, ent.Path))
				canSplit := a.dirPaneCount() < maxDirPanes
				if sub.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
					a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitHorizontal)
				}
				if sub.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
					a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitVertical)
				}
			}
		}
		if !a.isGalleryActive(t) {
			if sub.Item(a.t("menu.open_preview_tab")).Chosen() {
				a.openFileInNewPreviewTab(ent)
			}
			if a.menuShortcut(sub.Item(a.t("menu.split_preview_right")), shortcut.ActionSplitPreviewRight).Chosen() {
				a.splitEntryRight(ent)
			}
		}
		if ent.IsDir {
			termLabel, termIcon := a.terminalMenuLabelAndIcon()
			if sub.Item(termLabel).Icon(termIcon).Chosen() {
				a.openInTerminal(ent.Path, ent.IsDir)
			}
		}
	})
}

// buildMoreEntrySubmenu groups low-frequency and state-dependent actions for
// the selection, avoiding another batch of flat items in the entry menu.
func (a *App) buildMoreEntrySubmenu(c *ui.Context, m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry, readOnly bool) {
	selCount := len(selEnts)
	multi := selCount > 1
	isMacApp := a.isLocalMacApp(ent)

	hasFavorite := !multi && ent.IsDir && !isMacApp && a.canEditFavoritesForHost(ent.HostID)
	hasSpace := selCount > 0 && !(t != nil && t.appResourceView())
	hasTags := !readOnly && a.eng.NativeTagsSupported(ent.HostID)
	hasCopyPath := !multi
	hasReveal := !multi && t.CategoryID != "" && !(t != nil && t.appResourceView())
	hasICloud := !multi && !ent.IsDir && ent.HostID == provider.LocalHostID && !(t != nil && t.appResourceView())
	if !hasFavorite && !hasSpace && !hasTags && !hasCopyPath && !hasReveal && !hasICloud {
		return
	}
	m.Submenu(a.t("menu.more"), func(sub *ui.Menu) {
		if hasFavorite {
			if a.isFavoritePathForHost(ent.HostID, ent.Path) {
				if sub.Item(a.t("menu.remove_favorite")).Chosen() {
					a.removeFavoriteForHost(ent.HostID, ent.Path)
				}
			} else if sub.Item(a.t("menu.add_favorite")).Chosen() {
				a.addFavoriteForHost(ent.HostID, ent.Path)
			}
		}
		if hasSpace {
			allIn, _ := a.spaceRefPresence(selEnts)
			stageLbl := a.t("menu.add_to_space")
			if allIn {
				stageLbl = a.t("menu.remove_from_space")
			}
			if sub.Item(stageLbl).Chosen() {
				a.toggleSpaceForEntries(selEnts)
			}
		}
		if hasTags {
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
			if sub.Item(tagLbl).Disabled(!editable).Chosen() {
				a.openNativeTagPicker(t, ent)
			}
		}
		if hasCopyPath {
			if a.menuShortcut(sub.Item(a.t("menu.copy_path")), shortcut.ActionCopyPath).Chosen() {
				c.WriteClipboard(entryDisplaySourcePath(ent))
				a.statusNote = a.t("note.copied_path")
			}
		}
		if hasReveal {
			if sub.Item(a.t("menu.reveal_in_folder")).Chosen() {
				parentDir := dirPathForHost(ent.HostID, ent.Path)
				a.navigateTo(t, ent.HostID, parentDir, ent.Name)
			}
		}
		if hasICloud {
			switch a.entryCloudState(ent) {
			case provider.CloudOnly:
				if sub.Item(a.t("icloud.menu_download")).Chosen() {
					a.downloadICloudEntry(t, ent, false)
				}
			case provider.CloudDownloading:
				sub.Item(a.t("icloud.downloading")).Disabled(true)
			default:
				if !readOnly && a.isICloudPath(ent.Path) {
					if sub.Item(a.t("icloud.menu_evict")).Chosen() {
						a.evictICloudEntry(t, ent)
					}
				}
			}
		}
	})
}

func (a *App) buildEntryContextMenu(c *ui.Context, m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry) {
	t.clearPendingAutoPreview()
	if t != nil && t.spaceView() {
		a.buildSpaceEntryMenu(m, t, ent, selEnts)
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
	if t != nil && t.trashView() {
		a.buildTrashViewEntryMenu(m, t, ent, selEnts)
		return
	}
	selCount := len(selEnts)
	multi := selCount > 1
	readOnly := t.readOnlyVirtualView()

	inTree := !t.MultiCol.Active && a.effectiveViewMode(t) == ViewTree
	isMacApp := a.isLocalMacApp(ent)
	isProtectedApp := a.isProtectedICloudAppContainer(ent)
	allProtectedApps := len(selEnts) > 0
	for _, se := range selEnts {
		if !a.isProtectedICloudAppContainer(se) {
			allProtectedApps = false
			break
		}
	}
	inTrash := len(selEnts) > 0 && selEnts[0].HostID == provider.LocalHostID && a.isTrashEntry(selEnts[0])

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
			if !a.isGitProjectMode(t) {
				if m.Item(a.t("menu.enter_folder")).Chosen() {
					a.openEntry(t, ent)
				}
			}
		} else {
			if m.Item(a.t("menu.open")).Shortcut(0, ui.KeyEnter).Chosen() {
				a.openEntry(t, ent)
			}
			if !ent.IsDir && ent.HostID == provider.LocalHostID {
				a.buildOpenWithSubmenu(m, ent)
			}
		}
		a.buildOpenToSubmenu(m, t, ent, isMacApp)
		if !readOnly && !ent.IsDir && a.isArchiveEntry(ent) {
			m.Submenu(a.t("menu.extract"), func(sub *ui.Menu) {
				if sub.Item(a.t("preview.fab_extract_here")).Chosen() {
					a.extractArchiveEntry(t, ent, "", false)
				}
				if sub.Item(a.t("preview.fab_extract_pick")).Chosen() {
					a.extractArchiveEntry(t, ent, "", true)
				}
			})
		}
		m.Separator()
	}

	if inTrash {
		putLbl := a.t("menu.put_back")
		if multi {
			putLbl = a.tf("menu.put_back_n", selCount)
		}
		if m.Item(putLbl).Chosen() {
			a.restoreTrashEntries(t, selEnts)
		}
		m.Separator()
	}
	copyLbl, cutLbl, trashLbl := a.t("menu.copy"), a.t("menu.cut"), a.t("menu.trash")
	if inTrash {
		trashLbl = a.t("menu.delete_permanently")
	}
	if multi {
		copyLbl = a.tf("menu.copy_n", selCount)
		cutLbl = a.tf("menu.cut_n", selCount)
		if inTrash {
			trashLbl = a.tf("menu.delete_permanently_n", selCount)
		} else {
			trashLbl = a.tf("menu.trash_n", selCount)
		}
	}
	if a.menuShortcut(m.Item(copyLbl), shortcut.ActionCopy).Chosen() {
		a.copyEntriesToClipboard(t, selEnts, false)
	}
	if !readOnly && !allProtectedApps {
		if a.menuShortcut(m.Item(cutLbl), shortcut.ActionCut).Chosen() {
			a.copyEntriesToClipboard(t, selEnts, true)
		}
	}
	if !readOnly && !multi && !isProtectedApp {
		if a.menuShortcut(m.Item(a.t("menu.rename")), shortcut.ActionRename).Chosen() {
			a.openRenameDialog(t, ent)
		}
	}
	if !readOnly && !inTrash && !allProtectedApps && a.canCompressEntries(selEnts) {
		m.Submenu(a.t("menu.compress_to"), func(sub *ui.Menu) {
			for _, fmtInfo := range fileops.SupportedArchiveFormats() {
				info := fmtInfo
				if sub.Item(info.Label).Chosen() {
					a.compressEntries(t, selEnts, info.Format)
				}
			}
		})
	}
	m.Separator()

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
		if ent.HostID != provider.LocalHostID {
			dlLbl := a.t("transfer.menu_download_local")
			if multi {
				dlLbl = a.tf("transfer.menu_download_local_n", selCount)
			}
			if m.Item(dlLbl).Chosen() {
				a.startDownloadToLocal(ent.HostID, selPaths)
			}
		} else if remoteHosts := a.remoteHosts(); len(remoteHosts) > 0 {
			m.Submenu(a.t("transfer.menu_send_to_remote"), func(sub *ui.Menu) {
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
		}
	}
	a.buildMoreEntrySubmenu(c, m, t, ent, selEnts, readOnly)
	if !readOnly && !allProtectedApps {
		m.Separator()
		if a.menuShortcut(m.Item(trashLbl), shortcut.ActionTrash).Danger().Chosen() {
			if inTrash {
				a.requestDeleteImmediately(t, selEnts)
			} else {
				a.trashEntries(t, selEnts)
			}
		}
	}
}

func (a *App) buildDirContextMenu(m *ui.Menu, t *Tab) {
	t.clearPendingAutoPreview()
	if p, ok := a.s3Provider(t.HostID); ok {
		a.buildS3DirMenu(m, t, p, t.Dir)
		a.appendOpenCurrentDirInNewWindowItem(m, t)
		return
	}
	if a.isAndroidShare(t.HostID) {
		a.androidDirectoryMenu(m, t, t.Dir)
		a.appendOpenCurrentDirInNewWindowItem(m, t)
		return
	}
	if t != nil && t.trashView() {
		a.buildTrashViewDirMenu(m, t)
		return
	}
	if a.isTrashDir(t.HostID, t.Dir) {
		if a.appendOpenCurrentDirInNewWindowItem(m, t) {
			m.Separator()
		}
		if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!a.trashHasItems()).Chosen() {
			a.requestEmptyTrash()
		}
		return
	}
	if t != nil && t.appResourceView() {
		if m.Item(a.t("app_resources.refresh")).Chosen() {
			a.refreshAppResourceDiscovery()
			a.loadAppResourceItems(t, false)
		}
		return
	}
	if a.menuShortcut(m.Item(a.t("menu.new_folder")), shortcut.ActionNewFolder).Disabled(t.CategoryID != "").Chosen() {
		a.openNewFolderDialog(t)
	}
	if a.menuShortcut(m.Item(a.t("menu.new_file")), shortcut.ActionNewFile).Disabled(t.CategoryID != "").Chosen() {
		a.openNewFileDialog(t)
	}
	if a.menuShortcut(m.Item(a.t("menu.paste")), shortcut.ActionPaste).Disabled(a.clipboardEmpty() || t.CategoryID != "").Chosen() {
		a.pasteClipboardInDir(t, t.Dir)
	}
	a.appendOpenCurrentDirInNewWindowItem(m, t)
	if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
		m.Separator()
		if m.Item(a.t("menu.collapse_all")).Chosen() {
			a.collapseAllTreeDirs(t)
		}
	}
	m.Separator()
	termLabel, termIcon := a.terminalMenuLabelAndIcon()
	if m.Item(termLabel).Icon(termIcon).Disabled(t.CategoryID != "").Chosen() {
		a.openInTerminal(t.Dir, true)
	}
	if t.CategoryID == "" && a.canEditFavoritesForHost(t.HostID) && t.Dir != "" {
		m.Separator()
		if a.isFavoritePathForHost(t.HostID, t.Dir) {
			if m.Item(a.t("menu.remove_favorite")).Chosen() {
				a.removeFavoriteForHost(t.HostID, t.Dir)
			}
		} else {
			if m.Item(a.t("menu.add_favorite")).Chosen() {
				a.addFavoriteForHost(t.HostID, t.Dir)
			}
		}
	}
}

func (a *App) appendFavoriteToggleMenuItem(m *ui.Menu, hostID provider.HostID, dirPath string) bool {
	if !a.canEditFavoritesForHost(hostID) || dirPath == "" {
		return false
	}
	if a.isFavoritePathForHost(hostID, dirPath) {
		if m.Item(a.t("menu.remove_favorite")).Chosen() {
			a.removeFavoriteForHost(hostID, dirPath)
		}
	} else if m.Item(a.t("menu.add_favorite")).Chosen() {
		a.addFavoriteForHost(hostID, dirPath)
	}
	return true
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
	a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(hostID, fav.Path))
	canSplit := a.dirPaneCount() < maxDirPanes
	if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, favEnt, SplitHorizontal)
	}
	if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, favEnt, SplitVertical)
	}
	if !a.canEditFavoritesForHost(hostID) {
		return
	}
	if hostID == provider.LocalHostID {
		termLabel2, termIcon2 := a.terminalMenuLabelAndIcon()
		if m.Item(termLabel2).Icon(termIcon2).Chosen() {
			a.openInTerminal(fav.Path, true)
		}
	}
	m.Separator()
	if m.Item(a.t("menu.move_up")).Disabled(idx <= 0).Chosen() {
		a.moveFavoriteForHost(hostID, fav.Path, -1)
	}
	if m.Item(a.t("menu.move_down")).Disabled(idx >= total-1).Chosen() {
		a.moveFavoriteForHost(hostID, fav.Path, 1)
	}
	m.Separator()
	if m.Item(a.t("menu.remove_favorite")).Danger().Chosen() {
		a.removeFavoriteForHost(hostID, fav.Path)
	}
	if m.Item(a.t("menu.reset_favorites")).Chosen() {
		a.resetDefaultFavoritesForHost(hostID)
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

func (a *App) kbdHint(c *ui.Context, key, label string) {
	p := a.palette
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
			ui.Text(c, key).FontSize(10.5).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted)
	})
}
