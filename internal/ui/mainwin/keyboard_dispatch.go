package mainwin

import (
	"context"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

func (a *App) handleShortcuts(c *ui.Context) {
	// The focused shortcut recorder consumes every key while active.
	if a.shortcutRecordingAction != "" {
		return
	}
	// A pending confirmation owns the keyboard and blocks the rest of the app.
	if a.hasConfirmRequests() {
		return
	}
	// If encrypted archive password modal is open, handle Enter / Escape only.
	if a.archivePwd.Open {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitArchivePasswordModal()
		} else if c.Shortcut(0, ui.KeyEscape) && !a.archivePwd.Busy {
			a.closeArchivePasswordModal()
		}
		return
	}
	// If Rename / New Folder / New File dialog is open, handle Enter / Escape only.
	if a.dialogOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitDialog()
		}
		return
	}
	if a.networkAlertOpen {
		if c.Shortcut(0, ui.KeyEnter) || c.Shortcut(0, ui.KeyEscape) {
			a.networkAlertOpen = false
		}
		return
	}
	if a.connectServerOpen {
		if c.Shortcut(0, ui.KeyEnter) && !a.connectServerBusy {
			a.submitConnectServer()
		}
		return
	}
	if a.mapDriveOpen {
		if c.Shortcut(0, ui.KeyEnter) && !a.mapDriveBusy {
			a.submitMapDrive()
		}
		return
	}
	if a.openUNCOpen {
		if c.Shortcut(0, ui.KeyEnter) {
			a.submitOpenUNC()
		}
		return
	}
	if a.shortcut(c, shortcut.ActionShowShortcuts) {
		a.shortcutsOpen = !a.shortcutsOpen
		if a.shortcutsOpen {
			a.shortcutsQuery = ""
		}
		return
	}
	if a.shortcut(c, shortcut.ActionOpenSettings) {
		if a.settingsOpen {
			a.CloseSettingsModal()
		} else if !a.addHostOpen && !a.shortcutsOpen {
			a.OpenSettingsModal(SettingsTabGeneral)
		}
		return
	}
	if a.icloudEnableOpen {
		if c.Shortcut(0, ui.KeyEnter) && a.icloudEnableState == "" && !a.icloudEnableBusy {
			a.requestEnableICloud(false)
		}
		return
	}
	if a.icloudDeleteOpen {
		return
	}
	if a.icloudStubGuardOpen {
		return
	}
	if a.moveConflictOpen || a.transferConflictOpen || a.remotePickerOpen || a.spaceResultOpen {
		return
	}
	if a.settingsOpen {
		if !a.hasSettingsChildModalOpen() && !a.hasSettingsDropdownOpen() {
			if c.Shortcut(0, ui.KeyEscape) || a.shortcut(c, shortcut.ActionHistoryBack) {
				if a.settingsTab == SettingsTabSync && a.settingsSyncHistoryOpen {
					a.resetSyncHistory()
				} else {
					a.CloseSettingsModal()
				}
			}
		}
		return
	}
	if a.addHostOpen || a.shortcutsOpen || a.macPermissionOpen ||
		a.dirPermissionModalOpen || a.nativeTagPickerOpen || a.appPickerOpen ||
		a.connectServerOpen || a.mapDriveOpen || a.openUNCOpen || a.networkAlertOpen ||
		a.syncEditOpen || a.syncFolderPickerOpen {
		return
	}
	if a.deviceMenuOpen {
		return
	}
	if a.shortcut(c, shortcut.ActionEditPath) {
		a.closeQuickJump()
		a.startPathEdit(a.curTab())
		return
	}
	if at := a.curTab(); at != nil && at.PathEditing {
		if c.Shortcut(0, ui.KeyEscape) {
			a.cancelPathEdit(at)
			return
		}
	}
	if a.handleDirectoryFindShortcuts(c) {
		return
	}

	// Global app shortcuts
	if a.shortcut(c, shortcut.ActionQuickJump) {
		if a.quickOpen {
			a.closeQuickJump()
		} else {
			a.markWindowInteracted()
			a.openQuickJump()
		}
		return
	}
	if a.shortcut(c, shortcut.ActionToggleSidebar) {
		a.setSidebarOpen(!a.showSidebar)
	}
	if a.shortcutWithoutPlainSpace(c, shortcut.ActionTogglePreview) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.togglePreviewOrMultiColumn(a.curTab())
		}
	}
	if a.shortcut(c, shortcut.ActionSplitDirHorizontal) {
		a.splitDirTab(a.activeDirPaneID, 0, SplitVertical)
	} else if a.shortcut(c, shortcut.ActionSplitDirVertical) {
		a.splitDirTab(a.activeDirPaneID, 0, SplitHorizontal)
	}
	if a.shortcut(c, shortcut.ActionSplitPreviewDown) {
		a.splitPreviewTab(0, 0, SplitVertical)
	} else if a.shortcut(c, shortcut.ActionSplitPreviewRight) {
		a.splitPreviewTab(0, 0, SplitHorizontal)
	}
	if a.shortcut(c, shortcut.ActionViewList) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewList)
		}
	}
	if a.shortcut(c, shortcut.ActionViewGrid) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewGrid)
		}
	}
	if a.shortcut(c, shortcut.ActionViewTree) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewTree)
		}
	}
	if a.shortcut(c, shortcut.ActionViewGallery) {
		if !a.isGitProjectMode(a.curTab()) {
			a.markWindowInteracted()
			a.SetViewMode(ViewGallery)
		}
	}
	if a.shortcut(c, shortcut.ActionNewTab) {
		a.openNewTab()
	}
	if a.shortcut(c, shortcut.ActionClosePreviewTab) {
		a.closeActivePreviewTab()
	} else if a.shortcut(c, shortcut.ActionCloseTabOrWindow) {
		a.closeActiveTabOrWindow()
	}
	if a.shortcut(c, shortcut.ActionCloseWindow) {
		a.closeWindow()
	}
	if a.shortcut(c, shortcut.ActionUndo) {
		a.markWindowInteracted()
		if lbl, err := a.eng.FileOps.Undo(context.Background()); err == nil {
			a.statusNote = a.tf("note.undid", lbl)
			a.reloadAllOpenTabs()
		}
	}
	if a.shortcut(c, shortcut.ActionHiddenFiles) {
		a.toggleTabShowHidden(a.curTab())
	}

	// Quick-Jump keyboard navigation is handled inside viewQuickJumpModal
	// because window shortcuts outside a Modal() are inert while it is open.
	if a.quickOpen {
		return
	}

	// Skip file shortcuts while typing in a TextInput
	if c.FocusTakesText() {
		return
	}

	t := a.curTab()

	// History Back / Forward
	if a.shortcut(c, shortcut.ActionHistoryBack) || c.Shortcut(0, ui.KeyBack) {
		a.goBack(t)
		return
	}
	if a.shortcut(c, shortcut.ActionHistoryForward) || c.Shortcut(0, ui.KeyForward) {
		a.goForward(t)
		return
	}

	// File operations & multi-select shortcuts
	if a.shortcut(c, shortcut.ActionSelectAll) {
		a.selectAllInTab(t)
		return
	}
	if len(t.SelectedSet) > 0 && c.Shortcut(0, ui.KeyEscape) {
		t.clearSelection()
		return
	}
	if a.shortcut(c, shortcut.ActionNewFolder) {
		a.openNewFolderDialogInDir(t, a.targetDirForAction(t, true))
		return
	}
	if a.shortcut(c, shortcut.ActionNewFile) {
		a.openNewFileDialogInDir(t, a.targetDirForAction(t, true))
		return
	}
	if a.shortcut(c, shortcut.ActionRename) {
		if ent, ok := a.selectedEntry(t); ok {
			a.openRenameDialog(t, ent)
		}
		return
	}
	if a.shortcut(c, shortcut.ActionCopyPath) {
		if ent, ok := a.selectedEntry(t); ok {
			a.markWindowInteracted()
			c.WriteClipboard(a.externalEntryPath(ent))
			a.statusNote = a.t("note.copied_path")
		}
		return
	}
	if a.shortcut(c, shortcut.ActionCopy) {
		a.copySelectedToClipboard(t, false)
		return
	}
	if a.shortcut(c, shortcut.ActionCut) {
		a.copySelectedToClipboard(t, true)
		return
	}
	if a.shortcut(c, shortcut.ActionPaste) {
		a.pasteClipboard(t)
		return
	}
	if a.shortcut(c, shortcut.ActionTrash) {
		a.trashSelected(t)
		return
	}

	if c.Shortcut(ui.Shift, ui.KeyDown) {
		a.extendSelectionByDelta(t, 1)
		return
	}
	if c.Shortcut(ui.Shift, ui.KeyUp) {
		a.extendSelectionByDelta(t, -1)
		return
	}
	if a.isGalleryActive(t) && c.Shortcut(ui.Shift, ui.KeyRight) {
		a.extendSelectionByDelta(t, 1)
		return
	}
	if a.isGalleryActive(t) && c.Shortcut(ui.Shift, ui.KeyLeft) {
		a.extendSelectionByDelta(t, -1)
		return
	}

	if a.handleMultiColumnShortcuts(c, t) {
		if a.shortcutPlainSpace(c, shortcut.ActionTogglePreview) {
			if !a.isGitProjectMode(t) {
				a.markWindowInteracted()
				a.togglePreviewOrMultiColumn(t)
			}
		}
		return
	}

	// List / Grid / Tree navigation
	moveDown := c.Shortcut(0, ui.KeyDown)
	moveUp := c.Shortcut(0, ui.KeyUp)

	if a.effectiveViewMode(t) == ViewTree {
		if moveDown {
			if next, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, 1); ok {
				t.clearPendingAutoPreview()
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = next
				t.AnchorIdx = next
				t.TreeState.ScrollIntoView(next)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
		}
		if moveUp {
			if prev, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, -1); ok {
				t.clearPendingAutoPreview()
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = prev
				t.AnchorIdx = prev
				t.TreeState.ScrollIntoView(prev)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
		}
		if c.Shortcut(0, ui.KeyRight) {
			a.treeNavigateRight(t)
		}
		if c.Shortcut(0, ui.KeyLeft) {
			a.treeNavigateLeft(t)
		}
		if a.shortcut(c, shortcut.ActionGoParent) && t.CategoryID == "" {
			parent := a.parentDirForTab(t)
			if parent != t.Dir {
				a.navigateTo(t, t.HostID, parent, t.Dir)
			}
		}
		if c.Shortcut(0, ui.KeyEnter) {
			if ent, ok := a.selectedEntry(t); ok {
				if ent.IsDir && !a.isLocalMacApp(ent) && !t.directorySearching() {
					a.toggleTreeDir(t, ent.Path)
				} else {
					a.openEntry(t, ent)
				}
			}
		}
	} else if a.isGalleryActive(t) {
		goParent := a.shortcut(c, shortcut.ActionGoParent)
		openSel := c.Shortcut(0, ui.KeyEnter)
		moveLeft := c.Shortcut(0, ui.KeyLeft)
		moveRight := c.Shortcut(0, ui.KeyRight)
		switch {
		case moveRight || moveDown:
			a.moveGallerySelection(t, 1)
		case moveLeft || moveUp:
			a.moveGallerySelection(t, -1)
		}
		if goParent && t.CategoryID == "" {
			parent := a.parentDirForTab(t)
			if parent != t.Dir {
				a.navigateTo(t, t.HostID, parent, t.Dir)
			}
		}
		if openSel {
			if ent, ok := a.selectedEntry(t); ok {
				a.openEntry(t, ent)
			}
		}
	} else {
		goParent := a.shortcut(c, shortcut.ActionGoParent)
		openSel := c.Shortcut(0, ui.KeyEnter)

		if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			t.SelectedIdx++
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			t.GridState.ScrollIntoView(t.SelectedIdx)
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) && t.AutoPreview {
					a.openMultiColumnForEntry(t, ent)
				}
			} else {
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
			if t.CategoryID != "" && t.CategoryHasMore && !t.CategoryLoadingMore && t.SelectedIdx >= len(t.Filtered)-15 {
				a.loadMoreCategoryEntries(t)
			}
		}
		if moveUp && len(t.Filtered) > 0 && (t.SelectedIdx > 0 || t.SelectedIdx < 0) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			if t.SelectedIdx < 0 {
				t.SelectedIdx = len(t.Filtered) - 1
			} else {
				t.SelectedIdx--
			}
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			t.GridState.ScrollIntoView(t.SelectedIdx)
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) && t.AutoPreview {
					a.openMultiColumnForEntry(t, ent)
				}
			} else {
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreview()
			}
		}
		if goParent && t.CategoryID == "" {
			parent := a.parentDirForTab(t)
			if parent != t.Dir {
				a.navigateTo(t, t.HostID, parent, t.Dir)
			}
		}
		if openSel {
			if ent, ok := a.selectedEntry(t); ok {
				a.openEntry(t, ent)
			}
		}
	}
	if a.shortcutPlainSpace(c, shortcut.ActionTogglePreview) {
		if !a.isGitProjectMode(t) {
			a.markWindowInteracted()
			a.togglePreviewOrMultiColumn(t)
		}
	}
}
