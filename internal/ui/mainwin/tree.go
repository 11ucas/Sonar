package mainwin

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
func (a *App) autoViewModeFor(t *Tab) ViewMode {
	if t != nil && a.GitAutoTree() && t.IsGitRepo {
		return ViewTree
	}
	if t != nil && a.ImageAutoGrid() && t.ImagePrimary {
		return ViewGrid
	}
	if a.preferredViewMode == ViewGallery && !a.galleryAllowedForTab(t) {
		return a.galleryFallbackModeForTab(t)
	}
	return a.preferredViewMode
}

func (a *App) applyImageAutoGridToOpenTabs(enabled bool) {
	changed := false
	for _, tab := range a.allTabs() {
		if tab == nil || tab.CategoryID != "" || !tab.ImagePrimary {
			continue
		}
		if a.GitAutoTree() && tab.IsGitRepo {
			continue
		}
		var prevPath string
		if ent, ok := a.selectedEntry(tab); ok {
			prevPath = ent.Path
		}
		if enabled {
			if tab.ViewMode == ViewGrid {
				continue
			}
			prevMode := tab.ViewMode
			tab.ViewMode = ViewGrid
			if prevMode == ViewTree {
				if prevPath != "" {
					if !a.selectPathInTab(tab, prevPath) {
						tab.deselectAll()
					}
				}
				a.pruneSelectionSet(tab)
			}
			changed = true
		} else if tab.ViewMode == ViewGrid && a.preferredViewMode != ViewGrid {
			tab.ViewMode = a.resolveViewModeForContext(tab, a.preferredViewMode)
			if tab.ViewMode == ViewTree {
				a.rebuildTreeRows(tab)
				if prevPath != "" {
					a.selectPathInTab(tab, prevPath)
				}
			} else if prevPath != "" {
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

// SetViewMode switches the current tab's view mode.
// Switching in an ordinary directory updates the preferred view mode.
// Switching inside a Git repository or an image-primary folder overrides only the current directory.
func (a *App) SetViewMode(mode ViewMode) {
	a.SetViewModeForTab(a.curTab(), mode)
}

func (a *App) SetViewModeForTab(t *Tab, mode ViewMode) {
	if t == nil {
		a.preferredViewMode = mode
		if mode != ViewGallery {
			a.lastNonGalleryViewMode = mode
		}
		return
	}
	if a.isGitProjectMode(t) {
		return
	}
	if mode == ViewGallery && !a.galleryAllowedForTab(t) {
		return
	}
	a.focusPaneForTab(t)
	if t.CategoryID != "" && mode == ViewTree {
		mode = ViewList
	}
	prevMode := a.effectiveViewMode(t)
	var prevPath string
	if ent, ok := a.selectedEntry(t); ok {
		prevPath = ent.Path
	}

	t.ViewMode = mode
	if a.effectiveViewMode(t) != ViewList {
		a.closeMultiColumnImmediate(t)
	}
	if !t.IsGitRepo && !t.ImagePrimary && t.CategoryID == "" {
		a.preferredViewMode = mode
		if mode != ViewGallery {
			a.lastNonGalleryViewMode = mode
		}
		a.persistViewModePreferences()
	}

	if a.effectiveViewMode(t) == ViewTree {
		a.rebuildTreeRows(t)
		if prevPath != "" {
			a.selectPathInTab(t, prevPath)
		}
	} else if prevMode == ViewTree {
		if prevPath != "" {
			if !a.selectPathInTab(t, prevPath) {
				t.deselectAll()
			}
		} else if t.SelectedIdx >= len(t.Filtered) {
			if len(t.Filtered) == 0 {
				t.deselectAll()
			} else {
				t.SelectedIdx = len(t.Filtered) - 1
			}
		}
		a.pruneSelectionSet(t)
	}
	if mode == ViewGallery {
		if prevMode != ViewGallery {
			a.suspendTabPreviewForGallery(t)
		}
		if _, ok := a.selectedEntry(t); !ok && len(t.Filtered) > 0 {
			t.deselectAll()
			t.SelectedIdx = 0
			t.AnchorIdx = 0
		}
	} else if prevMode == ViewGallery {
		a.clearGalleryPreview(t)
	}
	a.syncActiveDirWatches()
	a.syncPreviewForTab(t)
	if prevMode == ViewGallery && mode != ViewGallery {
		a.ensureVisiblePreviewWebViewsForTab(t)
	}
}

// applyAutoViewMode sets the tab's view mode when entering a directory.
// Git tree wins over image grid. Neither auto rule changes the preferred view.
func (a *App) applyAutoViewMode(t *Tab) {
	if t == nil {
		return
	}
	if t.CategoryID != "" {
		if a.preferredViewMode == ViewGrid || (a.preferredViewMode == ViewGallery && a.lastNonGalleryViewMode == ViewGrid) {
			t.ViewMode = ViewGrid
		} else {
			t.ViewMode = ViewList
		}
		return
	}
	t.ViewMode = a.autoViewModeFor(t)
}

func (a *App) sortEntries(out []provider.Entry, sortField SortField, sortDesc bool) {
	if len(out) <= 1 {
		return
	}
	if sortField == SortName && !sortDesc && a.isDefaultNameSorted(out) {
		return
	}

	type entrySortKey struct {
		name      string
		stamp     time.Time
		metric    int64
		isDir     bool
		sizeKnown bool
	}
	keys := make([]entrySortKey, len(out))
	order := make([]int, len(out))
	for i := range out {
		e := out[i]
		key := entrySortKey{
			name:  a.entryDisplayName(e),
			isDir: e.IsDir,
		}
		switch sortField {
		case SortSize:
			size := e.Size
			key.sizeKnown = true
			if e.IsDir {
				size, key.sizeKnown = a.entryDisplaySize(e)
			}
			key.metric = size
		case SortAdded:
			key.stamp = e.AddedTime()
		case SortModified:
			key.stamp = e.ModTime
		}
		keys[i] = key
		order[i] = i
	}

	compareName := func(xi, yi int) bool {
		if cmp := compareLowerText(keys[xi].name, keys[yi].name); cmp != 0 {
			return cmp < 0
		}
		return compareLowerText(out[xi].Name, out[yi].Name) < 0
	}
	sort.SliceStable(order, func(i, j int) bool {
		xi, yi := order[i], order[j]
		x, y := &keys[xi], &keys[yi]
		if x.isDir != y.isDir {
			return x.isDir
		}
		var less bool
		switch sortField {
		case SortSize:
			if x.isDir && y.isDir && x.sizeKnown != y.sizeKnown {
				return x.sizeKnown
			}
			if x.metric != y.metric {
				less = x.metric < y.metric
			} else {
				less = compareName(xi, yi)
			}
		case SortAdded:
			if x.stamp.IsZero() != y.stamp.IsZero() {
				return !x.stamp.IsZero()
			}
			if x.stamp.Equal(y.stamp) {
				return compareName(xi, yi)
			}
			if sortDesc {
				return x.stamp.After(y.stamp)
			}
			return x.stamp.Before(y.stamp)
		case SortModified:
			if !x.stamp.Equal(y.stamp) {
				less = x.stamp.Before(y.stamp)
			} else {
				less = compareName(xi, yi)
			}
		default:
			less = compareName(xi, yi)
		}
		if sortDesc {
			return !less
		}
		return less
	})

	sorted := false
	for i, idx := range order {
		if idx != i {
			sorted = true
			break
		}
	}
	if !sorted {
		return
	}
	seen := make([]bool, len(out))
	for i := range order {
		if seen[i] {
			continue
		}
		cur := i
		moved := out[i]
		for {
			src := order[cur]
			seen[cur] = true
			if src == i {
				out[cur] = moved
				break
			}
			out[cur] = out[src]
			cur = src
		}
	}
}

func (a *App) isDefaultNameSorted(entries []provider.Entry) bool {
	if len(entries) <= 1 {
		return true
	}
	prev := entries[0]
	prevName := a.entryDisplayName(prev)
	for i := 1; i < len(entries); i++ {
		cur := entries[i]
		if prev.IsDir != cur.IsDir {
			if !prev.IsDir {
				return false
			}
			prev = cur
			prevName = a.entryDisplayName(cur)
			continue
		}
		curName := a.entryDisplayName(cur)
		if cmp := compareLowerText(prevName, curName); cmp != 0 {
			if cmp > 0 {
				return false
			}
		} else if compareLowerText(prev.Name, cur.Name) > 0 {
			return false
		}
		prev = cur
		prevName = curName
	}
	return true
}

// compareLowerText compares x and y by their lowercased Unicode code points
// without allocating for valid UTF-8. It matches strings.Compare(strings.ToLower(x), strings.ToLower(y)).
func compareLowerText(x, y string) int {
	for len(x) > 0 && len(y) > 0 {
		bx, by := x[0], y[0]
		if bx < utf8.RuneSelf && by < utf8.RuneSelf {
			if 'A' <= bx && bx <= 'Z' {
				bx += 'a' - 'A'
			}
			if 'A' <= by && by <= 'Z' {
				by += 'a' - 'A'
			}
			if bx != by {
				if bx < by {
					return -1
				}
				return 1
			}
			x = x[1:]
			y = y[1:]
			continue
		}
		rx, sx := utf8.DecodeRuneInString(x)
		ry, sy := utf8.DecodeRuneInString(y)
		if (rx == utf8.RuneError && sx == 1) || (ry == utf8.RuneError && sy == 1) {
			return strings.Compare(strings.ToLower(x), strings.ToLower(y))
		}
		rx = unicode.ToLower(rx)
		ry = unicode.ToLower(ry)
		if rx != ry {
			if rx < ry {
				return -1
			}
			return 1
		}
		x = x[sx:]
		y = y[sy:]
	}
	switch {
	case len(x) == 0 && len(y) == 0:
		return 0
	case len(x) == 0:
		return -1
	default:
		return 1
	}
}

// rebuildTreeRows flattens the tab's loaded/expanded directory tree into t.TreeRows,
// applying hidden-file filtering, inline name filtering (preserving matching ancestors),
// current sort order, and symlink cycle protection.
func (a *App) rebuildTreeRows(t *Tab) {
	if t == nil {
		return
	}
	if t.CategoryID != "" {
		t.TreeRows = nil
		return
	}

	var prevPath string
	if t.SelectedIdx >= 0 && t.SelectedIdx < len(t.TreeRows) && t.TreeRows[t.SelectedIdx].Kind == TreeRowEntry {
		prevPath = t.TreeRows[t.SelectedIdx].Entry.Path
	}

	rootClean := cleanPathForHost(t.HostID, t.Dir)
	if strings.TrimSpace(t.FilterText) != "" {
		t.TreeRows = make([]TreeRow, 0, len(t.Filtered))
		for _, entry := range t.Filtered {
			t.TreeRows = append(t.TreeRows, TreeRow{Kind: TreeRowEntry, Entry: entry, ParentPath: rootClean})
		}
	} else {
		t.TreeRows = a.buildExpandedTreeRows(t, rootClean)
	}

	if prevPath != "" {
		found := false
		for i, r := range t.TreeRows {
			if r.Kind == TreeRowEntry && r.Entry.Path == prevPath {
				t.SelectedIdx = i
				found = true
				break
			}
		}
		if !found {
			t.SelectedIdx = a.nearestSelectableTreeIdx(t, t.SelectedIdx)
			if t.SelectedIdx < 0 {
				t.AnchorIdx = -1
			}
		}
	} else if t.SelectedIdx >= 0 {
		t.SelectedIdx = a.nearestSelectableTreeIdx(t, t.SelectedIdx)
		if t.SelectedIdx < 0 {
			t.AnchorIdx = -1
		}
	}

	if a.effectiveViewMode(t) == ViewTree {
		a.pruneSelectionSet(t)
	}
	a.syncDirSizeScopes()
}

func (a *App) buildExpandedTreeRows(t *Tab, rootClean string) []TreeRow {
	visited := map[string]bool{rootClean: true}
	if t.HostID == provider.LocalHostID {
		if realRoot, err := filepath.EvalSymlinks(rootClean); err == nil && realRoot != "" {
			visited[filepath.Clean(realRoot)] = true
		}
	}

	var rows []TreeRow
	var buildLevel func(parentClean string, raw []provider.Entry, depth int)
	buildLevel = func(parentClean string, raw []provider.Entry, depth int) {
		items := make([]provider.Entry, 0, len(raw))
		for _, e := range raw {
			if a.tabShowHidden(t) || !e.IsHidden {
				items = append(items, e)
			}
		}
		a.sortEntries(items, t.SortField, t.SortDesc)

		for _, e := range items {
			cleanP := cleanPathForHost(t.HostID, e.Path)
			expanded := e.IsDir && t.TreeExpanded[cleanP]
			load := t.treeLoads[cleanP]
			rows = append(rows, TreeRow{
				Kind: TreeRowEntry, Entry: e, ParentPath: parentClean, Depth: depth,
				IsExpanded: expanded,
			})
			if !expanded {
				continue
			}

			// Symlink cycle guard for expanded directories.
			realKey := ""
			canRecurse := !visited[cleanP]
			if canRecurse && t.HostID == provider.LocalHostID && e.Symlink != "" {
				if resolved, err := filepath.EvalSymlinks(cleanP); err == nil && resolved != "" {
					realKey = filepath.Clean(resolved)
					if visited[realKey] {
						canRecurse = false
					}
				}
			}

			children, hasCached := t.TreeChildren[cleanP]
			if errMsg := t.TreeErrors[cleanP]; errMsg != "" && (hasCached && canRecurse || load == nil) {
				rows = append(rows, TreeRow{Kind: TreeRowError, ParentPath: cleanP, Depth: depth + 1, Message: errMsg})
			} else if hasCached && canRecurse {
				visited[cleanP] = true
				if realKey != "" {
					visited[realKey] = true
				}
				buildLevel(cleanP, children, depth+1)
				delete(visited, cleanP)
				if realKey != "" {
					delete(visited, realKey)
				}
			} else if load != nil && load.skeleton.visible {
				rows = append(rows, TreeRow{Kind: TreeRowLoading, ParentPath: cleanP, Depth: depth + 1})
			}
		}

		if t.s3TreeNext[parentClean] != "" {
			rows = append(rows, TreeRow{Kind: TreeRowMore, ParentPath: parentClean, Depth: depth})
		}
	}
	buildLevel(rootClean, t.Entries, 0)
	return rows
}

func (a *App) nearestSelectableTreeIdx(t *Tab, idx int) int {
	if t == nil || len(t.TreeRows) == 0 {
		return -1
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(t.TreeRows) {
		idx = len(t.TreeRows) - 1
	}
	if t.TreeRows[idx].Kind == TreeRowEntry {
		return idx
	}
	for i := idx + 1; i < len(t.TreeRows); i++ {
		if t.TreeRows[i].Kind == TreeRowEntry {
			return i
		}
	}
	for i := idx - 1; i >= 0; i-- {
		if t.TreeRows[i].Kind == TreeRowEntry {
			return i
		}
	}
	return -1
}

func (a *App) nextSelectableTreeIdx(t *Tab, from, delta int) (int, bool) {
	if t == nil || len(t.TreeRows) == 0 || delta == 0 {
		return from, false
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	start := from + step
	if from < 0 {
		if delta > 0 {
			start = 0
		} else {
			start = len(t.TreeRows) - 1
		}
	}
	for i := start; i >= 0 && i < len(t.TreeRows); i += step {
		if t.TreeRows[i].Kind == TreeRowEntry {
			return i, true
		}
	}
	return from, false
}

func (a *App) selectPathInTab(t *Tab, targetPath string) bool {
	if t == nil || targetPath == "" {
		return false
	}
	if a.effectiveViewMode(t) == ViewTree {
		for i, r := range t.TreeRows {
			if r.Kind == TreeRowEntry && (r.Entry.Path == targetPath || (!isS3Host(t.HostID) && r.Entry.Name == filepath.Base(targetPath))) {
				t.SelectedIdx = i
				t.AnchorIdx = i
				t.TreeState.ScrollIntoView(i)
				return true
			}
		}
		return false
	}
	for i, e := range t.Filtered {
		if e.Path == targetPath || (!isS3Host(t.HostID) && e.Name == filepath.Base(targetPath)) {
			t.SelectedIdx = i
			t.AnchorIdx = i
			t.ListState.ScrollIntoView(i)
			t.GridState.ScrollIntoView(i)
			if a.isGalleryActive(t) {
				a.ensureGallerySelectionVisible(t, false)
			}
			return true
		}
	}
	return false
}

func (a *App) pruneSelectionSet(t *Tab) {
	if t == nil || len(t.SelectedSet) == 0 {
		return
	}
	if a.effectiveViewMode(t) == ViewTree {
		present := make(map[string]bool, len(t.TreeRows))
		for _, r := range t.TreeRows {
			if r.Kind == TreeRowEntry {
				present[r.Entry.Path] = true
			}
		}
		for p := range t.SelectedSet {
			if !present[p] {
				delete(t.SelectedSet, p)
			}
		}
		return
	}
	present := make(map[string]bool, len(t.Filtered))
	for _, e := range t.Filtered {
		present[e.Path] = true
	}
	for p := range t.SelectedSet {
		if !present[p] {
			delete(t.SelectedSet, p)
		}
	}
}

// expandTreeDir expands dirPath in Tree Mode, using cached children if available or loading on demand.
func (a *App) expandTreeDir(t *Tab, dirPath string) {
	if t == nil || t.CategoryID != "" || t.directorySearching() || dirPath == "" {
		return
	}
	a.markWindowInteracted()
	clean := cleanPathForHost(t.HostID, dirPath)
	t.ensureTreeMaps()
	t.TreeExpanded[clean] = true

	if children, cached := t.TreeChildren[clean]; cached {
		a.resumeExpandedTreeLoads(t, children)
		a.rebuildTreeRows(t)
		a.syncActiveDirWatches()
		return
	}
	if t.treeLoads[clean] != nil {
		a.rebuildTreeRows(t)
		return
	}
	a.fetchTreeDirForExpand(t, clean)
}

func (a *App) resumeExpandedTreeLoads(t *Tab, children []provider.Entry) {
	for _, entry := range children {
		if !entry.IsDir || (entry.IsHidden && !a.tabShowHidden(t)) {
			continue
		}
		dir := cleanPathForHost(t.HostID, entry.Path)
		if !t.TreeExpanded[dir] {
			continue
		}
		if nested, cached := t.TreeChildren[dir]; cached {
			a.resumeExpandedTreeLoads(t, nested)
		} else if t.TreeErrors[dir] == "" {
			a.fetchTreeDir(t, dir)
		}
	}
}

func (a *App) collapseTreeDir(t *Tab, dirPath string) {
	if t == nil || t.directorySearching() || dirPath == "" {
		return
	}
	a.markWindowInteracted()
	clean := cleanPathForHost(t.HostID, dirPath)
	delete(t.TreeExpanded, clean)
	for pending := range t.treeLoads {
		for ancestor := pending; ; {
			if samePathForHost(t.HostID, ancestor, clean) {
				t.cancelTreeLoad(pending)
				break
			}
			parent := dirPathForHost(t.HostID, ancestor)
			if parent == ancestor {
				break
			}
			ancestor = parent
		}
	}
	a.rebuildTreeRows(t)
	a.syncActiveDirWatches()
	a.syncPreview()
}

func (a *App) toggleTreeDir(t *Tab, dirPath string) {
	if t == nil || t.directorySearching() || dirPath == "" {
		return
	}
	clean := cleanPathForHost(t.HostID, dirPath)
	if t.TreeExpanded[clean] {
		a.collapseTreeDir(t, clean)
	} else {
		a.expandTreeDir(t, clean)
	}
}

func (a *App) collapseAllTreeDirs(t *Tab) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	t.TreeExpanded = nil
	for dir := range t.treeLoads {
		t.cancelTreeLoad(dir)
	}
	a.rebuildTreeRows(t)
	a.syncActiveDirWatches()
	a.syncPreview()
}

func (a *App) fetchTreeDir(t *Tab, clean string) {
	a.fetchTreeDirPage(t, clean, "", false, nil)
}

func (a *App) fetchTreeDirForExpand(t *Tab, clean string) {
	a.fetchTreeDirPage(t, clean, "", true, nil)
}

func (a *App) fetchTreeDirPage(t *Tab, clean, token string, interactive bool, onDone func(error)) {
	if t == nil || t.treeLoads[clean] != nil {
		return
	}
	t.ensureTreeMaps()
	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.TreeErrors[clean] = a.t("note.host_unavailable")
		a.rebuildTreeRows(t)
		return
	}
	hostID := t.HostID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	load := &treeDirectoryLoad{cancel: cancel}
	t.treeLoads[clean] = load
	delete(t.TreeErrors, clean)
	a.delaySkeleton(&load.skeleton, func() { a.rebuildTreeRows(t) })
	a.rebuildTreeRows(t)

	applyResult := func(entries []provider.Entry, next string, err error) {
		if t.treeLoads[clean] != load {
			if onDone != nil {
				onDone(context.Canceled)
			}
			return
		}
		t.cancelTreeLoad(clean)
		permissionBlocked := false
		if err != nil {
			if interactive && isDirPermissionError(err) {
				delete(t.TreeErrors, clean)
				delete(t.TreeExpanded, clean)
				t.setChildDirAccess(hostID, clean, &dirAccessIssue{
					Path:       cleanPathForHost(hostID, clean),
					Promptable: a.dirPermissionIssuePromptable(hostID, clean, err),
				})
				permissionBlocked = true
			} else {
				t.TreeErrors[clean] = err.Error()
			}
		} else {
			delete(t.TreeErrors, clean)
			t.clearChildDirAccess(hostID, clean)
			a.syncNativeTagsForEntries(context.Background(), hostID, entries)
			if token == "" {
				t.TreeChildren[clean] = entries
			} else {
				t.TreeChildren[clean] = appendNewEntries(t.TreeChildren[clean], entries)
			}
			a.noteLargeDirectoryLoad(len(t.TreeChildren[clean]))
			if next != "" {
				if t.s3TreeNext == nil {
					t.s3TreeNext = make(map[string]string)
				}
				t.s3TreeNext[clean] = next
			} else {
				delete(t.s3TreeNext, clean)
			}
		}
		a.rebuildTreeRows(t)
		a.syncActiveDirWatches()
		if t == a.curTab() {
			a.syncPreview()
		}
		if permissionBlocked {
			a.openDirPermissionModal(t, clean)
		}
		if onDone != nil {
			onDone(err)
		}
	}

	if a.treeLoadAsyncFn != nil {
		a.treeLoadAsyncFn(func() {
			defer cancel()
			entries, next, err := listDirectoryPage(ctx, p, clean, token)
			applyResult(entries, next, err)
		})
		return
	}

	if a.win != nil {
		go func() {
			defer cancel()
			entries, next, err := listDirectoryPage(ctx, p, clean, token)
			if a.win != nil {
				a.win.Update(func() {
					applyResult(entries, next, err)
				})
			}
		}()
		return
	}

	defer cancel()
	entries, next, err := listDirectoryPage(ctx, p, clean, token)
	applyResult(entries, next, err)
}

// refreshExpandedTreeDirs reloads expanded subdirectories (all of them if onlyDirs == nil,
// or only those present in onlyDirs).
func (a *App) refreshExpandedTreeDirs(t *Tab, onlyDirs map[string]bool) {
	if t == nil || t.CategoryID != "" || len(t.TreeExpanded) == 0 {
		return
	}
	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		return
	}

	var targets []string
	for dir := range t.TreeExpanded {
		if onlyDirs == nil || onlyDirs[dir] {
			targets = append(targets, dir)
		}
	}
	if len(targets) == 0 {
		return
	}

	if t.HostID == provider.LocalHostID {
		ctx := context.Background()
		for _, dir := range targets {
			entries, err := p.ListDir(ctx, dir)
			if err != nil {
				if os.IsNotExist(err) {
					delete(t.TreeExpanded, dir)
					delete(t.TreeChildren, dir)
					delete(t.TreeErrors, dir)
				} else {
					t.ensureTreeMaps()
					t.TreeErrors[dir] = err.Error()
				}
				continue
			}
			t.ensureTreeMaps()
			delete(t.TreeErrors, dir)
			t.TreeChildren[dir] = entries
			a.noteLargeDirectoryLoad(len(entries))
		}
		a.rebuildTreeRows(t)
		a.syncActiveDirWatches()
		return
	}

	for _, dir := range targets {
		a.fetchTreeDir(t, dir)
	}
}

// targetDirForAction returns the directory where keyboard/item-context actions (New Folder, New File, Paste)
// should operate. In Tree Mode, this follows the selected node (the folder itself if a folder is selected,
// or the parent folder if a nested file is selected). Otherwise it returns t.Dir.
func (a *App) targetDirForAction(t *Tab, useSelection bool) string {
	if t == nil {
		return ""
	}
	if !useSelection {
		return t.Dir
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
		return t.Dir
	}
	return a.targetDirForEntry(t, ent)
}

func (a *App) targetDirForEntry(t *Tab, ent provider.Entry) string {
	if a.effectiveViewMode(t) != ViewTree {
		return t.Dir
	}
	if ent.IsDir && !a.isLocalMacApp(ent) {
		return ent.Path
	}
	parent := dirPathForHost(t.HostID, ent.Path)
	if parent == "" || parent == "." {
		return t.Dir
	}
	return parent
}

func (a *App) treeNavigateRight(t *Tab) {
	if t == nil || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.TreeRows) {
		return
	}
	row := t.TreeRows[t.SelectedIdx]
	if row.Kind != TreeRowEntry || !row.Entry.IsDir || a.isLocalMacApp(row.Entry) {
		return
	}
	if !row.IsExpanded {
		a.expandTreeDir(t, row.Entry.Path)
		return
	}
	// Already expanded: move to first visible child entry if present.
	if next := t.SelectedIdx + 1; next < len(t.TreeRows) && t.TreeRows[next].Depth > row.Depth && t.TreeRows[next].Kind == TreeRowEntry {
		a.markWindowInteracted()
		t.clearSelection()
		t.SelectedIdx = next
		t.AnchorIdx = next
		t.TreeState.ScrollIntoView(next)
		a.syncPreview()
	}
}

func (a *App) treeNavigateLeft(t *Tab) {
	if t == nil || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.TreeRows) {
		return
	}
	row := t.TreeRows[t.SelectedIdx]
	if row.Kind != TreeRowEntry {
		return
	}
	if row.Entry.IsDir && row.IsExpanded {
		a.collapseTreeDir(t, row.Entry.Path)
		return
	}
	if row.Depth > 0 && row.ParentPath != "" {
		for i := t.SelectedIdx - 1; i >= 0; i-- {
			cand := t.TreeRows[i]
			if cand.Kind == TreeRowEntry && cleanPathForHost(t.HostID, cand.Entry.Path) == row.ParentPath {
				a.markWindowInteracted()
				t.clearSelection()
				t.SelectedIdx = i
				t.AnchorIdx = i
				t.TreeState.ScrollIntoView(i)
				a.syncPreview()
				return
			}
		}
	}
}
