package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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
		if t.workspaceView() {
			allUnavailable := true
			for _, e := range ents {
				if rm, ok := a.workspaceMemberForEntry(t, e); !ok || !rm.unavailable() {
					allUnavailable = false
					break
				}
			}
			if allUnavailable {
				s.CanRename = false
				s.CanTrash = false
				s.CanOpenNewTab = false
				s.CanOpenNewWindow = false
			}
		}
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
