package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

const (
	SonarReleasesURL = "https://github.com/11ucas/Sonar/releases"
	SonarIssuesURL   = "https://github.com/11ucas/Sonar/issues"
)

// NewFolder opens the New Folder dialog for the active directory.
func (a *App) NewFolder() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || t.CategoryID != "" || t.trashView() || a.isTrashDirListing(t) {
			return
		}
		a.openNewFolderDialogInDir(t, a.targetDirForAction(t, true))
		a.notifyMenuStateIfChanged()
	})
}

// NewFile opens the New File dialog for the active directory.
func (a *App) NewFile() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || t.CategoryID != "" || t.trashView() || a.isTrashDirListing(t) {
			return
		}
		a.openNewFileDialogInDir(t, a.targetDirForAction(t, true))
		a.notifyMenuStateIfChanged()
	})
}

// OpenSelected opens the currently selected entry.
func (a *App) OpenSelected() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if ent, ok := a.selectedEntry(t); ok {
			a.openEntry(t, ent)
			a.notifyMenuStateIfChanged()
		}
	})
}

// OpenSelectedInNewTab opens the selected entry in a new tab.
func (a *App) OpenSelectedInNewTab() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if ent, ok := a.selectedEntry(t); ok {
			a.openInNewTab(ent)
			a.notifyMenuStateIfChanged()
		}
	})
}

// OpenSelectedInNewWindow opens the selected directory in a new window.
func (a *App) OpenSelectedInNewWindow() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || a.openWindowFn == nil {
			return
		}
		if ent, ok := a.selectedEntry(t); ok && ent.IsDir {
			a.openWindowFn(NewDirectoryWindowTarget(ent.HostID, ent.Path))
		}
	})
}

// RenameSelected opens the rename dialog for the selected entry.
func (a *App) RenameSelected() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || t.trashView() || a.isTrashDirListing(t) || t.spaceView() {
			return
		}
		if ent, ok := a.selectedEntry(t); ok {
			a.openRenameDialog(t, ent)
			a.notifyMenuStateIfChanged()
		}
	})
}

// ToggleSpaceForSelected adds or removes the selected entries from Sonar Space.
func (a *App) ToggleSpaceForSelected() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if t.spaceView() {
			items := a.selectedSpaceItems(t)
			if len(items) > 0 {
				a.removeSpaceItems(items)
				a.notifyMenuStateIfChanged()
			}
			return
		}
		ents := a.selectedEntries(t)
		if len(ents) > 0 {
			a.toggleSpaceForEntries(ents)
			a.notifyMenuStateIfChanged()
		}
	})
}

// TrashSelected moves selected entries to Trash.
func (a *App) TrashSelected() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || t.trashView() || a.isTrashDirListing(t) || t.spaceView() {
			return
		}
		a.trashSelected(t)
		a.notifyMenuStateIfChanged()
	})
}

// EmptyTrash prompts to empty the Trash / Recycle Bin.
func (a *App) EmptyTrash() {
	a.runOnUI(func() {
		a.requestEmptyTrash()
		a.notifyMenuStateIfChanged()
	})
}

// CloseActivePreviewTab closes the currently focused preview tab if any.
func (a *App) CloseActivePreviewTab() {
	a.runOnUI(func() {
		a.closeActivePreviewTab()
		a.notifyMenuStateIfChanged()
	})
}

// CopySelectedPath writes the selected entry's external path to the clipboard.
func (a *App) CopySelectedPath() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if ent, ok := a.selectedEntry(t); ok {
			a.markWindowInteracted()
			path := a.externalEntryPath(ent)
			if path != "" {
				_ = mygo.Clipboard.Write(transfer.TextData(path))
				a.statusNote = a.t("note.copied_path")
			}
		}
	})
}

// FindInFolder opens the inline search bar in the active tab or focused preview.
func (a *App) FindInFolder() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if t.supportsInlineSearch() {
			a.openDirectorySearch(t)
		}
	})
}

// SetSortField sets the active tab's sort column, keeping current direction when valid.
func (a *App) SetSortField(field SortField) {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		if t.CategoryID != "" && field == SortAdded {
			return
		}
		a.setSortForTab(t, field, t.SortDesc)
		a.notifyMenuStateIfChanged()
	})
}

// SetSortDesc sets the active tab's sort order (ascending/descending).
func (a *App) SetSortDesc(desc bool) {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		field, _ := a.folderSortForTab(t)
		a.setSortForTab(t, field, desc)
		a.notifyMenuStateIfChanged()
	})
}

// ToggleSidebar shows or hides the left sidebar.
func (a *App) ToggleSidebar() {
	a.runOnUI(func() {
		a.setSidebarOpen(!a.showSidebar)
		a.notifyMenuStateIfChanged()
	})
}

// TogglePreview toggles the preview pane (or multi-column preview).
func (a *App) TogglePreview() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || a.isGitProjectMode(t) {
			return
		}
		a.markWindowInteracted()
		a.togglePreviewOrMultiColumn(t)
		a.notifyMenuStateIfChanged()
	})
}

// ToggleHiddenFiles toggles hidden-file visibility in the active tab.
func (a *App) ToggleHiddenFiles() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.toggleTabShowHidden(t)
		a.notifyMenuStateIfChanged()
	})
}

// SplitPreviewRight splits the active preview pane horizontally (right).
func (a *App) SplitPreviewRight() {
	a.runOnUI(func() {
		if a.IsImageEditor() {
			return
		}
		a.splitPreviewTab(0, 0, SplitHorizontal)
		a.notifyMenuStateIfChanged()
	})
}

// SplitPreviewDown splits the active preview pane vertically (down).
func (a *App) SplitPreviewDown() {
	a.runOnUI(func() {
		if a.IsImageEditor() {
			return
		}
		a.splitPreviewTab(0, 0, SplitVertical)
		a.notifyMenuStateIfChanged()
	})
}

// SplitDirVertical splits the active directory pane side by side.
func (a *App) SplitDirVertical() {
	a.runOnUI(func() {
		if a.IsImageEditor() {
			return
		}
		a.splitDirTab(a.activeDirPaneID, 0, SplitHorizontal)
		a.notifyMenuStateIfChanged()
	})
}

// SplitDirHorizontal splits the active directory pane top and bottom.
func (a *App) SplitDirHorizontal() {
	a.runOnUI(func() {
		if a.IsImageEditor() {
			return
		}
		a.splitDirTab(a.activeDirPaneID, 0, SplitVertical)
		a.notifyMenuStateIfChanged()
	})
}

// RefreshActiveView reloads open tabs and mounted locations.
func (a *App) RefreshActiveView() {
	a.runOnUI(func() {
		a.markWindowInteracted()
		a.reloadAllOpenTabs()
		a.refreshLocationsAsync()
		a.notifyMenuStateIfChanged()
	})
}

// GoBack navigates back in the active tab's history.
func (a *App) GoBack() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.goBack(t)
		a.notifyMenuStateIfChanged()
	})
}

// GoForward navigates forward in the active tab's history.
func (a *App) GoForward() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.goForward(t)
		a.notifyMenuStateIfChanged()
	})
}

// GoParent navigates to the enclosing folder of the active tab.
func (a *App) GoParent() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() || t.CategoryID != "" || t.trashView() || a.isTrashDirListing(t) {
			return
		}
		parent := a.parentDirForTab(t)
		if parent != "" && parent != t.Dir {
			a.markWindowInteracted()
			a.navigateTo(t, t.HostID, parent, t.Dir)
			a.notifyMenuStateIfChanged()
		}
	})
}

// GoRecent switches the active tab to the Recents view.
func (a *App) GoRecent() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.markWindowInteracted()
		a.navigateRecent(t, recent.TabOpened, true)
		a.updateWindowTitle()
		a.notifyMenuStateIfChanged()
	})
}

// GoLocalDir navigates the active tab to a local filesystem directory.
func (a *App) GoLocalDir(dir string) {
	if dir == "" {
		return
	}
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.markWindowInteracted()
		a.navigateTo(t, provider.LocalHostID, dir, "")
		a.notifyMenuStateIfChanged()
	})
}

// GoICloudDrive navigates the active tab to iCloud Drive (or shows the setup modal).
func (a *App) GoICloudDrive() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.markWindowInteracted()
		a.openICloudSidebarEntry(t)
		a.notifyMenuStateIfChanged()
	})
}

// GoTrash navigates the active tab to the system Trash / Recycle Bin.
func (a *App) GoTrash() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.markWindowInteracted()
		if td := a.trashDir(); td != "" {
			a.navigateTo(t, provider.LocalHostID, td, "")
		} else {
			a.loadTrashInternal(t)
		}
		a.notifyMenuStateIfChanged()
	})
}

// EditPath enters address-bar editing mode for Go to Folder.
func (a *App) EditPath() {
	a.runOnUI(func() {
		t := a.curTab()
		if t == nil || a.IsImageEditor() {
			return
		}
		a.closeQuickJump()
		a.startPathEdit(t)
		a.notifyMenuStateIfChanged()
	})
}

// ToggleShortcutsModal toggles the Keyboard Shortcuts cheat sheet modal.
func (a *App) ToggleShortcutsModal() {
	a.runOnUI(func() {
		a.shortcutsOpen = !a.shortcutsOpen
		if a.shortcutsOpen {
			a.shortcutsQuery = ""
		}
	})
}

// CheckForUpdates opens the About settings tab and triggers an update check.
func (a *App) CheckForUpdates() {
	a.runOnUI(func() {
		a.OpenSettingsModal(SettingsTabAbout)
		if a.eng != nil && a.eng.Updater != nil {
			a.eng.Updater.CheckNow()
		}
	})
}

// OpenReleaseNotes opens the Sonar GitHub Releases page in the browser.
func (a *App) OpenReleaseNotes() {
	a.openExternalURL(SonarReleasesURL)
}

// OpenReportIssue opens the Sonar GitHub Issues page in the browser.
func (a *App) OpenReportIssue() {
	a.openExternalURL(SonarIssuesURL)
}
