package mainwin

import (
	"context"
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
)

// TreeRowKind distinguishes normal filesystem entries from inline async status rows in Tree Mode.
type TreeRowKind int

const (
	TreeRowEntry TreeRowKind = iota
	TreeRowLoading
	TreeRowError
	TreeRowMore
)

// TreeRow is a single flattened visual row rendered by the virtual list in Tree Mode.
type TreeRow struct {
	Kind       TreeRowKind
	Entry      provider.Entry
	ParentPath string
	Depth      int
	IsExpanded bool
	Message    string
}

type treeDirectoryLoad struct {
	cancel   context.CancelFunc
	skeleton delayedSkeleton
}

func (t *Tab) cancelTreeLoad(dir string) {
	load := t.treeLoads[dir]
	delete(t.treeLoads, dir)
	load.skeleton.reset()
	load.cancel()
}

func cleanPathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		if favorites.LooksLikeWindowsPath(p) {
			return favorites.CleanWindowsPath(p)
		}
		return path.Clean(p)
	}
	return filepath.Clean(p)
}

func samePathForHost(hostID provider.HostID, a, b string) bool {
	ca := cleanPathForHost(hostID, a)
	cb := cleanPathForHost(hostID, b)
	if hostID != provider.LocalHostID && (favorites.LooksLikeWindowsPath(ca) || favorites.LooksLikeWindowsPath(cb)) {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func dirPathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		if favorites.LooksLikeWindowsPath(p) {
			return dirWindowsPath(p)
		}
		return path.Dir(p)
	}
	return filepath.Dir(p)
}

func joinPathForHost(hostID provider.HostID, dir, name string) string {
	if hostID != provider.LocalHostID {
		if favorites.LooksLikeWindowsPath(dir) {
			return joinWindowsPath(dir, name)
		}
		return path.Join(dir, name)
	}
	return filepath.Join(dir, name)
}

func isAbsPathForHost(hostID provider.HostID, p string) bool {
	if hostID == provider.LocalHostID {
		return filepath.IsAbs(p)
	}
	if favorites.LooksLikeWindowsPath(p) {
		return true
	}
	return path.IsAbs(p)
}

func dirWindowsPath(p string) string {
	clean := favorites.CleanWindowsPath(p)
	if clean == "" {
		return ""
	}
	// Drive root (e.g. C:\)
	if len(clean) == 3 && clean[1] == ':' && clean[2] == '\\' {
		return clean
	}
	// UNC root (e.g. \\server\share)
	if strings.HasPrefix(clean, `\\`) {
		rest := strings.TrimPrefix(clean, `\\`)
		parts := strings.Split(rest, `\`)
		if len(parts) <= 2 {
			return clean
		}
		return `\\` + strings.Join(parts[:len(parts)-1], `\`)
	}
	idx := strings.LastIndexByte(clean, '\\')
	if idx < 0 {
		return clean
	}
	if idx == 2 && clean[1] == ':' {
		return clean[:3]
	}
	return clean[:idx]
}

func joinWindowsPath(dir, name string) string {
	cleanDir := favorites.CleanWindowsPath(dir)
	cleanName := strings.TrimLeft(strings.ReplaceAll(strings.TrimSpace(name), "/", `\`), `\`)
	if cleanName == "" {
		return cleanDir
	}
	if cleanDir == "" {
		return favorites.CleanWindowsPath(cleanName)
	}
	if strings.HasSuffix(cleanDir, `\`) {
		return favorites.CleanWindowsPath(cleanDir + cleanName)
	}
	return favorites.CleanWindowsPath(cleanDir + `\` + cleanName)
}

func hasGitMarker(entries []provider.Entry) bool {
	for _, e := range entries {
		if strings.EqualFold(e.Name, ".git") {
			return true
		}
	}
	return false
}

// isImagePrimary reports whether entries are mostly images.
// Directories are ignored. Hidden files are ignored when showHidden is false.
// Junk names and sidecar extensions are ignored. The check passes at 4 or more
// images and at least 80% of the counted files.
func isImagePrimary(entries []provider.Entry, showHidden bool) bool {
	images := 0
	counted := 0
	for _, e := range entries {
		if e.IsDir || (!showHidden && e.IsHidden) || isImageRatioNoise(e.Name) {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name))
		if isImageSidecarExt(ext) {
			continue
		}
		counted++
		if isGridImageExt(ext) {
			images++
		}
	}
	return images >= 4 && images*5 >= counted*4
}

func isImageRatioNoise(name string) bool {
	switch strings.ToLower(name) {
	case ".ds_store", "thumbs.db", "desktop.ini", ".localized":
		return true
	default:
		return false
	}
}

func isImageSidecarExt(ext string) bool {
	switch ext {
	case ".xmp", ".aae", ".thm", ".pp3", ".on1", ".dop":
		return true
	default:
		return false
	}
}

func isGridImageExt(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff",
		".heic", ".heif", ".avif", ".svg", ".ico",
		".cr2", ".nef", ".arw", ".dng", ".orf", ".rw2", ".raf", ".pef", ".srw", ".raw":
		return true
	default:
		return false
	}
}

func (a *App) clearDirTraits(t *Tab) {
	if t == nil {
		return
	}
	t.IsGitRepo = false
	t.ImagePrimary = false
	a.syncGitProjectState(t)
}

func (a *App) setDirTraits(t *Tab, entries []provider.Entry) {
	if t == nil {
		return
	}
	t.IsGitRepo = !isS3Host(t.HostID) && hasGitMarker(entries)
	a.syncGitProjectState(t)
	t.ImagePrimary = isImagePrimary(entries, a.tabShowHidden(t))
}

func (t *Tab) resetTreeState() {
	if t == nil {
		return
	}
	for dir := range t.treeLoads {
		t.cancelTreeLoad(dir)
	}
	t.s3TreeNext = nil
	t.TreeExpanded = nil
	t.TreeChildren = nil
	t.treeLoads = nil
	t.TreeErrors = nil
	t.TreeRows = nil
}

func (t *Tab) ensureTreeMaps() {
	if t.TreeExpanded == nil {
		t.TreeExpanded = make(map[string]bool)
	}
	if t.TreeChildren == nil {
		t.TreeChildren = make(map[string][]provider.Entry)
	}
	if t.treeLoads == nil {
		t.treeLoads = make(map[string]*treeDirectoryLoad)
	}
	if t.TreeErrors == nil {
		t.TreeErrors = make(map[string]string)
	}
}

func (t *Tab) visibleTreeEntryCount() int {
	n := 0
	for _, r := range t.TreeRows {
		if r.Kind == TreeRowEntry {
			n++
		}
	}
	return n
}

// effectiveViewMode returns the active view mode for tab t.
// Finder tag collection views always fall back from Tree Mode to List View.
func (a *App) effectiveViewMode(t *Tab) ViewMode {
	if t == nil {
		return a.preferredViewMode
	}
	if a.isGitProjectMode(t) {
		return ViewTree
	}
	if t.ViewMode == ViewGallery {
		if a.galleryAllowedForTab(t) {
			return ViewGallery
		}
		return a.galleryFallbackModeForTab(t)
	}
	if t.CategoryID != "" && t.ViewMode == ViewTree {
		return ViewList
	}
	return t.ViewMode
}

func (a *App) curViewMode() ViewMode {
	return a.effectiveViewMode(a.curTab())
}

// GitAutoTree reports whether directories containing .git default to Tree Mode.
func (a *App) GitAutoTree() bool {
	return a.eng.Config.GitAutoTree
}

// SetGitAutoTree updates the General setting for defaulting Git repositories to Tree Mode,
// persists it, and immediately updates any open Git repository tabs.
func (a *App) SetGitAutoTree(enabled bool) {
	if a.eng.Config.GitAutoTree == enabled {
		return
	}
	a.eng.Config.GitAutoTree = enabled
	a.applyGitAutoTreeToOpenTabs(enabled)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) applyGitAutoTreeToOpenTabs(enabled bool) {
	changed := false
	for _, tab := range a.allTabs() {
		if tab == nil || tab.CategoryID != "" || !tab.IsGitRepo {
			continue
		}
		var prevPath string
		if ent, ok := a.selectedEntry(tab); ok {
			prevPath = ent.Path
		}
		a.syncGitProjectState(tab)
		if enabled {
			if a.isGitProjectMode(tab) {
				tab.ViewMode = ViewTree
				a.applyFilterAndSort(tab)
				a.rebuildTreeRows(tab)
				if prevPath != "" {
					a.selectPathInTab(tab, prevPath)
				}
				changed = true
			} else if tab.ViewMode != ViewTree {
				tab.ViewMode = ViewTree
				a.rebuildTreeRows(tab)
				if prevPath != "" {
					a.selectPathInTab(tab, prevPath)
				}
				changed = true
			}
		} else {
			if !tab.GitProjectActive && tab.ViewMode == ViewTree && a.preferredViewMode != ViewTree && !tab.gitSavedStateValid {
				tab.ViewMode = a.autoViewModeFor(tab)
			}
			a.applyFilterAndSort(tab)
			if prevPath != "" {
				if !a.selectPathInTab(tab, prevPath) {
					tab.deselectAll()
				}
			} else if tab.SelectedIdx >= len(tab.Filtered) {
				if len(tab.Filtered) == 0 {
					tab.deselectAll()
				} else {
					tab.SelectedIdx = len(tab.Filtered) - 1
				}
			}
			changed = true
		}
	}
	if changed {
		a.syncActiveDirWatches()
		a.syncPreview()
	}
}

// ImageAutoGrid reports whether image-primary folders default to Grid view.
func (a *App) ImageAutoGrid() bool {
	return a.eng.Config.ImageAutoGrid
}

// SetImageAutoGrid updates the General setting for image-primary folders,
// persists it, and immediately updates any open image-primary tabs.
func (a *App) SetImageAutoGrid(enabled bool) {
	if a.eng.Config.ImageAutoGrid == enabled {
		return
	}
	a.eng.Config.ImageAutoGrid = enabled
	a.applyImageAutoGridToOpenTabs(enabled)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

// ShowHiddenDefault reports whether newly opened directory tabs show hidden files by default.
func (a *App) ShowHiddenDefault() bool {
	if a.eng == nil || a.eng.Config == nil {
		return false
	}
	return a.eng.Config.ShowHidden
}

func (a *App) tabShowHidden(t *Tab) bool {
	if t == nil {
		return a.ShowHiddenDefault()
	}
	if a.isGitProjectMode(t) {
		return true
	}
	return t.ShowHidden
}

// SetShowHiddenDefault updates the General setting for showing hidden files by default,
// persists it, and updates open directory tabs that have not been manually overridden.
func (a *App) SetShowHiddenDefault(enabled bool) {
	if a.eng == nil || a.eng.Config == nil || a.eng.Config.ShowHidden == enabled {
		return
	}
	a.eng.Config.ShowHidden = enabled
	a.applyShowHiddenDefaultToOpenTabs(enabled)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) applyShowHiddenDefaultToOpenTabs(enabled bool) {
	for _, tab := range a.allTabs() {
		if tab == nil || tab.CategoryID != "" || tab.ShowHiddenOverridden || tab.ShowHidden == enabled {
			continue
		}
		tab.ShowHidden = enabled
		a.refreshTabHiddenFilesState(tab)
	}
}

func (a *App) toggleTabShowHidden(t *Tab) {
	if t == nil || t.CategoryID != "" || a.isGitProjectMode(t) {
		return
	}
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	t.ShowHidden = !t.ShowHidden
	t.ShowHiddenOverridden = true
	a.refreshTabHiddenFilesState(t)
}

func (a *App) refreshTabHiddenFilesState(t *Tab) {
	if t == nil || t.CategoryID != "" {
		return
	}
	var prevPath string
	prevIdx := t.SelectedIdx
	if ent, ok := a.selectedEntry(t); ok {
		prevPath = ent.Path
	}
	gallery := a.isGalleryActive(t)

	prevImagePrimary := t.ImagePrimary
	t.ImagePrimary = isImagePrimary(t.Entries, t.ShowHidden)
	if a.ImageAutoGrid() && !(a.GitAutoTree() && t.IsGitRepo) {
		if !prevImagePrimary && t.ImagePrimary && t.ViewMode == a.preferredViewMode {
			t.ViewMode = ViewGrid
		} else if prevImagePrimary && !t.ImagePrimary && t.ViewMode == ViewGrid && a.preferredViewMode != ViewGrid {
			t.ViewMode = a.resolveViewModeForContext(t, a.preferredViewMode)
		}
	}
	if gallery && !a.isGalleryActive(t) {
		a.clearGalleryPreview(t)
	}

	a.applyFilterAndSort(t)
	if a.effectiveViewMode(t) == ViewTree {
		if t.ShowHidden {
			a.resumeExpandedTreeLoads(t, t.Entries)
		}
		a.rebuildTreeRows(t)
	}

	if prevPath != "" {
		if !a.selectPathInTab(t, prevPath) && !gallery {
			t.deselectAll()
		}
		if gallery && a.isGalleryActive(t) {
			if _, ok := a.selectedEntry(t); !ok && len(t.Filtered) > 0 {
				idx := prevIdx
				if idx < 0 {
					idx = 0
				}
				if idx >= len(t.Filtered) {
					idx = len(t.Filtered) - 1
				}
				t.SelectedIdx = idx
				t.AnchorIdx = idx
			}
		}
	}
	a.pruneSelectionSet(t)
	a.syncActiveDirWatches()
	a.syncPreview()
}

// autoViewModeFor chooses the view for a directory tab. Git tree wins over image grid.
