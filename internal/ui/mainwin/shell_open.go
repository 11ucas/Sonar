package mainwin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
)

func localPathTarget(raw string) (dir, selectFile string) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", ""
	}
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return path, ""
		}
		return filepath.Dir(path), path
	}
	if filepath.Ext(path) != "" {
		return filepath.Dir(path), path
	}
	return path, ""
}

func recordSystemRecentDocument(path string) {
	if runtime.GOOS != "windows" || strings.TrimSpace(path) == "" {
		return
	}
	if !mygo.App.IsReady() {
		return
	}
	_ = mygo.App.AddRecentDocument(path)
}

// FocusLocalPath navigates the current tab to path, selecting a file when path
// is a file. Used for initial launch arguments from Explorer/file associations.
func (a *App) FocusLocalPath(path string) {
	if a == nil || a.eng == nil {
		return
	}
	dir, selectFile := localPathTarget(path)
	if dir == "" {
		return
	}
	t := a.curTab()
	if t == nil {
		return
	}
	a.markWindowInteracted()
	a.navigateTo(t, provider.LocalHostID, dir, selectFile)
	if selectFile != "" {
		recordSystemRecentDocument(selectFile)
	}
}

// FocusLocalPathAsync is the goroutine-safe variant of FocusLocalPath.
func (a *App) FocusLocalPathAsync(path string) {
	if a == nil || path == "" {
		return
	}
	if a.win != nil {
		a.win.Update(func() { a.FocusLocalPath(path) })
		return
	}
	a.FocusLocalPath(path)
}

// OpenLocalPaths opens each local path in a new tab of this window. Directories
// open directly; files open their parent directory with the file selected. This
// is the compatible routing path used by Explorer shell entries and Jump List
// launches, independent of the system-wide open route.
func (a *App) OpenLocalPaths(paths []string) {
	if a == nil || a.eng == nil {
		return
	}
	for _, raw := range paths {
		dir, selectFile := localPathTarget(raw)
		if dir == "" {
			continue
		}
		if !a.openLocalPathInNewTab(dir, selectFile) {
			if t := a.curTab(); t != nil {
				a.navigateTo(t, provider.LocalHostID, dir, selectFile)
			}
		}
		if selectFile != "" {
			recordSystemRecentDocument(selectFile)
		}
	}
}

// OpenLocalPathsAsync is the goroutine-safe variant of OpenLocalPaths.
func (a *App) OpenLocalPathsAsync(paths []string) {
	if a == nil || len(paths) == 0 {
		return
	}
	pathsCopy := append([]string(nil), paths...)
	if a.win != nil {
		a.win.Update(func() { a.OpenLocalPaths(pathsCopy) })
		return
	}
	a.OpenLocalPaths(pathsCopy)
}

func (a *App) openLocalPathInNewTab(dir, selectFile string) bool {
	a.ensureDirTree()
	pane := a.activeDirPane()
	if pane == nil {
		return false
	}
	cur := pane.activeTab()
	a.markWindowInteracted()
	a.clearAllPendingAutoPreviews()
	if cur != nil {
		cur.stopS3SearchPage()
	}
	nt := a.newWorkspaceTab(provider.LocalHostID, dir)
	if cur != nil {
		nt.SortField = cur.SortField
		nt.SortDesc = cur.SortDesc
		nt.AutoPreview = cur.AutoPreview
	}
	nt.ShowPreview = false
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = nt.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = nt.ShowPreview
	a.navigateTo(nt, provider.LocalHostID, dir, selectFile)
	a.updateWindowTitle()
	return true
}
