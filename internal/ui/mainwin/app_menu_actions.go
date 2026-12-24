package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

const (
	SonarReleasesURL = "https://github.com/11ucas/Sonar/releases"
	SonarIssuesURL   = "https://github.com/11ucas/Sonar/issues"
)

// MenuState captures an immutable, allocation-light snapshot of the active
// window state needed to drive native menu bar checkmarks and enabled flags.
type MenuState struct {
	HasWindow        bool
	IsImageEditor    bool
	IsSpaceWindow    bool
	ViewMode         ViewMode
	SortField        SortField
	SortDesc         bool
	ShowSidebar      bool
	ShowPreview      bool
	ShowHidden       bool
	CanGoBack        bool
	CanGoForward     bool
	CanGoParent      bool
	CanCreateInDir   bool
	CanFind          bool
	CanRename        bool
	CanTrash         bool
	CanOpenNewTab    bool
	CanOpenNewWindow bool
	CanSplitDir      bool
	IsCategoryView   bool
	IsGallery        bool
	IsGitProject     bool
	HasSelection     bool
	SelectedIsDir    bool
	SelectedInSpace  bool
	InTrashView      bool
	TrashHasItems    bool
	HasPreviewTab    bool
	HasDesktop       bool
	HasDocuments     bool
	HasDownloads     bool
	HasApplications  bool
}

// Key returns a compact canonical signature for deduplicating native menu rebuilds.
func (s MenuState) Key() string {
	return fmt.Sprintf(
		"%t|%t|%t|%d|%d|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t|%t",
		s.HasWindow, s.IsImageEditor, s.IsSpaceWindow,
		s.ViewMode, s.SortField, s.SortDesc,
		s.ShowSidebar, s.ShowPreview, s.ShowHidden,
		s.CanGoBack, s.CanGoForward, s.CanGoParent,
		s.CanCreateInDir, s.CanFind, s.CanRename, s.CanTrash,
		s.CanOpenNewTab, s.CanOpenNewWindow, s.CanSplitDir,
		s.IsCategoryView, s.IsGallery, s.IsGitProject,
		s.HasSelection, s.SelectedIsDir, s.SelectedInSpace,
		s.InTrashView, s.TrashHasItems, s.HasPreviewTab,
		s.HasDesktop, s.HasDocuments, s.HasDownloads, s.HasApplications,
	)
}

// SetOnMenuStateChanged installs a listener invoked when the window's
// MenuState signature changes (e.g. view mode, sort, selection, history).
func (a *App) SetOnMenuStateChanged(fn func()) {
	a.onMenuStateChanged = fn
}

func (a *App) notifyMenuStateIfChanged() {
	if a == nil || a.onMenuStateChanged == nil {
		return
	}
	key := a.MenuState().Key()
	if key == a.lastMenuStateKey {
		return
	}
	a.lastMenuStateKey = key
	a.onMenuStateChanged()
}

// MenuState computes an in-memory snapshot of the active window/tab state.
// It avoids blocking I/O so it is safe to call from the UI frame loop.
func (a *App) MenuState() MenuState {
	if a == nil {
		return MenuState{}
	}
	s := MenuState{
		HasWindow:     true,
		IsImageEditor: a.IsImageEditor(),
		IsSpaceWindow: a.IsSpaceWindow(),
		ShowSidebar:   a.showSidebar,
	}
	if a.homeDir != "" {
		s.HasDesktop = dirExists(filepath.Join(a.homeDir, "Desktop"))
		s.HasDocuments = dirExists(filepath.Join(a.homeDir, "Documents"))
		s.HasDownloads = dirExists(filepath.Join(a.homeDir, "Downloads"))
	}
	if runtime.GOOS == "darwin" {
		s.HasApplications = dirExists("/Applications")
	}
	if s.IsImageEditor {
		return s
	}

	t := a.curTab()
	if t == nil {
		return s
	}
	s.ViewMode = a.effectiveViewMode(t)
	s.SortField, s.SortDesc = a.folderSortForTab(t)
	s.ShowPreview = t.ShowPreview
	s.ShowHidden = a.tabShowHidden(t)
	s.CanGoBack = len(t.BackStack) > 0
	s.CanGoForward = len(t.ForwardStack) > 0
	s.IsCategoryView = t.CategoryID != ""
	s.IsGallery = a.isGalleryActive(t)
	s.IsGitProject = a.isGitProjectMode(t)
	s.InTrashView = t.trashView() || a.isTrashDirListing(t)
	s.TrashHasItems = a.macTrashHasItems || (s.InTrashView && len(t.Entries) > 0)
	s.CanFind = t.supportsInlineSearch()
	s.CanSplitDir = a.dirPaneCount() < maxDirPanes
	s.HasPreviewTab = a.activePreviewTab() != nil

	if !s.IsCategoryView && !s.InTrashView && t.Dir != "" {
		parent := a.parentDirForTab(t)
		s.CanGoParent = parent != "" && parent != t.Dir
		s.CanCreateInDir = !s.IsGitProject
	}

	ents := a.selectedEntries(t)
	if len(ents) > 0 {
		s.HasSelection = true
		ent := ents[0]
		s.SelectedIsDir = ent.IsDir
		s.SelectedInSpace = t.spaceView()
		if !s.SelectedInSpace && len(ents) == 1 && t.spaceItemByEntry != nil {
			_, s.SelectedInSpace = t.spaceItemByEntry[spaceEntryKey(ent.HostID, ent.Path)]
		}
		s.CanRename = len(ents) == 1 && !s.InTrashView && !t.spaceView()
		s.CanTrash = !s.InTrashView && !t.spaceView()
		s.CanOpenNewTab = len(ents) == 1 && (ent.IsDir || !a.isLocalMacApp(ent))
		s.CanOpenNewWindow = len(ents) == 1 && ent.IsDir
	}
	return s
}

func dirExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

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

// SetChromePlatform overrides the platform window-chrome layout ("darwin", "linux", "windows")
// for testing and cross-platform visual snapshots.
func (a *App) SetChromePlatform(platform string) {
	if platform != "" {
		a.chromePlatform = platform
		a.refreshICloudStatus()
	}
}

func (a *App) isMacChrome() bool {
	if a.chromePlatform != "" {
		return a.chromePlatform == "darwin"
	}
	return runtime.GOOS == "darwin"
}

func (a *App) minimizeWindow() {
	if a.win != nil {
		a.win.Minimize()
	}
}

func (a *App) toggleMaximizeWindow() {
	if a.win != nil {
		a.win.ToggleMaximize()
	}
}

func (a *App) toggleFullScreenWindow() {
	if a.win != nil {
		a.win.ToggleFullScreen()
	}
}

func (a *App) closeWindow() {
	if dirty := a.allDirtyPreviewTabs(); len(dirty) > 0 {
		a.confirmDiscardDirtyPreviewTabs(dirty, a.closeWindowNow)
		return
	}
	a.closeWindowNow()
}

func (a *App) closeWindowNow() {
	if a.closeWindowFn != nil {
		a.closeWindowFn()
		return
	}
	if w := a.win; w != nil {
		// Defer native close out of any active View frame so widgets finish laying out cleanly.
		go w.Close()
	}
}

func (a *App) openNewTab() {
	a.openNewTabInPane(a.activeDirPaneID)
}

// OpenNewTab opens a new workspace tab in this window (safe to call from OS menu handlers).
func (a *App) OpenNewTab() {
	if a.win != nil {
		a.win.Update(a.openNewTab)
		return
	}
	a.openNewTab()
}

func (a *App) closeActiveTabOrWindow() {
	if a.totalTabCount() > 1 {
		if pane := a.activeDirPane(); pane != nil {
			if act := pane.activeTab(); act != nil {
				a.closeDirTab(pane.ID, act.ID)
				return
			}
		}
	}
	a.closeWindow()
}

// CloseActiveTabOrWindow closes the active workspace tab, or closes the window when only one tab remains.
func (a *App) CloseActiveTabOrWindow() {
	if a.win != nil {
		a.win.Update(a.closeActiveTabOrWindow)
		return
	}
	a.closeActiveTabOrWindow()
}

func (a *App) isWindowMaximized() bool {
	return a.win != nil && a.win.IsMaximized()
}

// WindowTitle returns the native OS title for this window.
func (a *App) WindowTitle() string {
	if a.editorActive {
		name := a.editorInfo.Name
		if name == "" {
			name = filepath.Base(a.editorInfo.Path)
		}
		if name == "" || name == "." {
			name = "Image"
		}
		return a.tf("imageeditor.window_title", name)
	}
	if t := a.curTab(); t != nil && t.spaceView() {
		return "Sonar — " + a.t("sidebar.space")
	}
	h := a.currentHostInfo()
	if h.ID != provider.LocalHostID && h.Name != "" {
		return "Sonar — " + h.Name
	}
	return "Sonar"
}

func (a *App) updateWindowTitle() {
	if a.win != nil {
		a.win.SetTitle(a.WindowTitle())
	}
}

func (a *App) currentHostInfo() provider.HostInfo {
	hostID := provider.LocalHostID
	if t := a.curTab(); t != nil && t.HostID != "" {
		hostID = t.HostID
	}
	hosts := a.eng.Registry.Hosts()
	for _, h := range hosts {
		if h.ID == hostID {
			return h
		}
	}
	for _, h := range hosts {
		if h.ID == provider.LocalHostID {
			return h
		}
	}
	return provider.HostInfo{
		ID:      provider.LocalHostID,
		Name:    a.t("device.this_machine"),
		Kind:    "local",
		HomeDir: a.homeDir,
		Online:  true,
	}
}

func (a *App) hostDisplayName(h provider.HostInfo) string {
	if strings.TrimSpace(h.Name) != "" {
		return h.Name
	}
	if h.ID == provider.LocalHostID {
		return a.t("device.this_machine")
	}
	return string(h.ID)
}

func (a *App) hostHomeDir(hostID provider.HostID) string {
	if p, ok := a.eng.Registry.Get(hostID); ok && p.HomeDir() != "" {
		return cleanPathForHost(hostID, p.HomeDir())
	}
	if hostID == provider.LocalHostID && a.homeDir != "" {
		return filepath.Clean(a.homeDir)
	}
	return "/"
}

func (a *App) markWindowInteracted() {
	a.windowInteracted = true
}

// IsCleanInitialState reports whether this window is still untouched at its initial root path.
func (a *App) IsCleanInitialState() bool {
	if a.windowInteracted {
		return false
	}
	if a.totalTabCount() != 1 || a.dirPaneCount() != 1 {
		return false
	}
	t := a.curTab()
	if t == nil {
		return false
	}
	if t.CategoryID != "" || t.PathEditing {
		return false
	}
	if strings.TrimSpace(t.FilterText) != "" {
		return false
	}
	if len(t.BackStack) > 0 || len(t.ForwardStack) > 0 || len(t.SelectedSet) > 0 {
		return false
	}
	if t.HostID != a.initialHostID {
		return false
	}
	return cleanPathForHost(t.HostID, t.Dir) == a.initialDir
}

// DeviceSwitchMode returns the active normalized device switching policy.
func (a *App) DeviceSwitchMode() string {
	return config.NormalizeDeviceSwitchMode(a.eng.Config.DeviceSwitchMode)
}

// SetDeviceSwitchMode updates and persists the device switching policy.
func (a *App) SetDeviceSwitchMode(mode string) {
	a.eng.Config.DeviceSwitchMode = config.NormalizeDeviceSwitchMode(mode)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) shouldOpenDeviceInNewWindow() bool {
	switch a.DeviceSwitchMode() {
	case config.DeviceSwitchCurrentWindow:
		return false
	case config.DeviceSwitchNewWindow:
		return true
	default:
		return !a.IsCleanInitialState()
	}
}

// SelectDevice switches to hostID either in the current window or in a new window
// according to the configured DeviceSwitchMode and window interaction state.
func (a *App) SelectDevice(hostID provider.HostID, targetDir string) {
	a.deviceMenuOpen = false
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	if targetDir == "" {
		targetDir = a.hostHomeDir(hostID)
	}
	targetDir = cleanPathForHost(hostID, targetDir)

	t := a.curTab()
	if t != nil && t.HostID == hostID && t.CategoryID == "" {
		// Picking the device that is already open used to be a silent no-op, so a
		// remote host that went offline could never be retried from the selector.
		a.reopenSelectedRemoteHost(t, hostID)
		return
	}

	if a.shouldOpenDeviceInNewWindow() && a.openWindowFn != nil {
		a.openWindowFn(NewDirectoryWindowTarget(hostID, targetDir))
		name := string(hostID)
		if p, ok := a.eng.Registry.Get(hostID); ok && p.DisplayName() != "" {
			name = p.DisplayName()
		}
		a.statusNote = a.tf("device.opened_new_window", name)
		return
	}

	if a.IsCleanInitialState() {
		a.initialHostID = hostID
		a.initialDir = targetDir
		t.BackStack = nil
		t.ForwardStack = nil
		a.loadDirInternal(t, hostID, targetDir, "")
		a.windowInteracted = false
	} else {
		a.navigateTo(t, hostID, targetDir, "")
	}
	a.updateWindowTitle()
}

// EnableConfigPersistence enables saving UI preference toggles to config.toml.
func (a *App) EnableConfigPersistence() {
	a.persistCfg = true
}

func (a *App) t(key string) string {
	return a.tr.T(key)
}

func (a *App) tf(key string, args ...any) string {
	return a.tr.Tf(key, args...)
}

// Language returns the active normalized language code ("en" or "zh-CN").
func (a *App) Language() string {
	return a.tr.Lang()
}

// SetLanguage hot-switches the UI language without restarting and persists it to config.toml.
func (a *App) SetLanguage(lang string) {
	a.tr = i18n.New(lang)
	a.eng.Config.Language = a.tr.Lang()
	a.eng.Preview.SetLang(a.tr.Lang())
	a.cancelQuickSearch()
	for _, tab := range a.allTabs() {
		if tab.CategoryID != "" {
			if tab.nativeTagView() {
				tab.CategoryLbl = "#" + tab.NativeTagName
			} else if tab.recentView() {
				tab.CategoryLbl = a.t("sidebar.recent")
			} else if tab.appResourceView() {
				tab.CategoryLbl = a.appResourceLabel()
				a.applyAppResourceFilterAndSections(tab, false)
			}
		} else {
			a.applyFilterAndSort(tab)
		}
	}
	a.statusNote = a.t("note.lang_switched")
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	a.refreshAllPreviewLanguages()
}

func (a *App) toggleLanguage() {
	a.SetLanguage(a.tr.ToggleLang())
}

// OpenQuickJump opens the fuzzy search overlay (callable from global hotkey or tray menu).
func (a *App) OpenQuickJump() {
	if a.win != nil {
		a.win.Update(func() {
			a.openQuickJump()
		})
		a.win.Show()
		a.win.Focus()
		return
	}
	a.openQuickJump()
}

// ShowWindow brings the main window to the foreground (used by tray menu).
func (a *App) ShowWindow() {
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
}
