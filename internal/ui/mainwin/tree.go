package mainwin

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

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
	IsLoading  bool
	Message    string
}

func cleanPathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		return path.Clean(p)
	}
	return filepath.Clean(p)
}

func dirPathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		return path.Dir(p)
	}
	return filepath.Dir(p)
}

func joinPathForHost(hostID provider.HostID, dir, name string) string {
	if hostID != provider.LocalHostID {
		return path.Join(dir, name)
	}
	return filepath.Join(dir, name)
}

func hasGitMarker(entries []provider.Entry) bool {
	for _, e := range entries {
		if strings.EqualFold(e.Name, ".git") {
			return true
		}
	}
	return false
}

func (t *Tab) resetTreeState() {
	if t == nil {
		return
	}
	t.TreeGen++
	t.s3TreeNext = nil
	for _, cancel := range t.s3TreeCancel {
		cancel()
	}
	t.s3TreeCancel = nil
	t.TreeExpanded = nil
	t.TreeChildren = nil
	t.TreeLoading = nil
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
	if t.TreeLoading == nil {
		t.TreeLoading = make(map[string]bool)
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
// AI smart category views always fall back from Tree Mode to List View.
func (a *App) effectiveViewMode(t *Tab) ViewMode {
	if t == nil {
		return a.preferredViewMode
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
	for _, tab := range a.tabs {
		if tab == nil || tab.CategoryID != "" || !tab.IsGitRepo {
			continue
		}
		var prevPath string
		if ent, ok := a.selectedEntry(tab); ok {
			prevPath = ent.Path
		}
		if enabled {
			if tab.ViewMode != ViewTree {
				tab.ViewMode = ViewTree
				a.rebuildTreeRows(tab)
				if prevPath != "" {
					a.selectPathInTab(tab, prevPath)
				}
				changed = true
			}
		} else if tab.ViewMode == ViewTree && a.preferredViewMode != ViewTree {
			tab.ViewMode = a.preferredViewMode
			if prevPath != "" {
				a.selectPathInTab(tab, prevPath)
			} else if tab.SelectedIdx >= len(tab.Filtered) {
				tab.SelectedIdx = max(0, len(tab.Filtered)-1)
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
// Switching in a non-Git directory updates the preferred view mode for subsequent non-Git directories;
// switching inside a Git repository overrides only the current directory without changing the preference.
func (a *App) SetViewMode(mode ViewMode) {
	t := a.curTab()
	if t == nil {
		a.preferredViewMode = mode
		return
	}
	if t.CategoryID != "" && mode == ViewTree {
		mode = ViewList
	}
	prevMode := a.effectiveViewMode(t)
	var prevPath string
	if ent, ok := a.selectedEntry(t); ok {
		prevPath = ent.Path
	}

	t.ViewMode = mode
	if !t.IsGitRepo && t.CategoryID == "" {
		a.preferredViewMode = mode
	}

	if a.effectiveViewMode(t) == ViewTree {
		a.rebuildTreeRows(t)
		if prevPath != "" {
			a.selectPathInTab(t, prevPath)
		}
	} else if prevMode == ViewTree {
		if prevPath != "" {
			if !a.selectPathInTab(t, prevPath) {
				t.SelectedIdx = 0
				t.AnchorIdx = 0
			}
		} else if t.SelectedIdx >= len(t.Filtered) {
			t.SelectedIdx = max(0, len(t.Filtered)-1)
		}
		a.pruneSelectionSet(t)
	}
	a.syncActiveDirWatches()
	a.syncPreview()
}

// applyAutoViewMode sets the tab's view mode when entering a directory based on Git detection and preferences.
func (a *App) applyAutoViewMode(t *Tab) {
	if t == nil {
		return
	}
	if t.CategoryID != "" {
		if a.preferredViewMode == ViewGrid {
			t.ViewMode = ViewGrid
		} else {
			t.ViewMode = ViewList
		}
		return
	}
	if a.eng.Config.GitAutoTree && t.IsGitRepo {
		t.ViewMode = ViewTree
	} else {
		t.ViewMode = a.preferredViewMode
	}
}

func (a *App) sortEntries(out []provider.Entry) {
	if len(out) <= 1 {
		return
	}
	type sortItem struct {
		entry     provider.Entry
		dispLower string
		rawLower  string
	}
	items := make([]sortItem, len(out))
	for i, e := range out {
		rawLower := strings.ToLower(e.Name)
		disp := a.entryDisplayName(e)
		dispLower := rawLower
		if disp != e.Name {
			dispLower = strings.ToLower(disp)
		}
		items[i] = sortItem{
			entry:     e,
			dispLower: dispLower,
			rawLower:  rawLower,
		}
	}

	compareName := func(x, y sortItem) bool {
		if x.dispLower != y.dispLower {
			return x.dispLower < y.dispLower
		}
		return x.rawLower < y.rawLower
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].entry.IsDir != items[j].entry.IsDir {
			return items[i].entry.IsDir
		}
		var less bool
		switch a.sortField {
		case SortSize:
			if items[i].entry.Size != items[j].entry.Size {
				less = items[i].entry.Size < items[j].entry.Size
			} else {
				less = compareName(items[i], items[j])
			}
		case SortAdded:
			x, y := items[i].entry.AddedTime, items[j].entry.AddedTime
			if x.IsZero() != y.IsZero() {
				return !x.IsZero()
			}
			if x.Equal(y) {
				return compareName(items[i], items[j])
			}
			if a.sortDesc {
				return x.After(y)
			}
			return x.Before(y)
		case SortModified:
			if !items[i].entry.ModTime.Equal(items[j].entry.ModTime) {
				less = items[i].entry.ModTime.Before(items[j].entry.ModTime)
			} else {
				less = compareName(items[i], items[j])
			}
		default:
			less = compareName(items[i], items[j])
		}
		if a.sortDesc {
			return !less
		}
		return less
	})
	for i := range items {
		out[i] = items[i].entry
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

	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	rootClean := cleanPathForHost(t.HostID, t.Dir)
	ancestors := map[string]bool{rootClean: true}
	if t.HostID == provider.LocalHostID {
		if realRoot, err := filepath.EvalSymlinks(rootClean); err == nil && realRoot != "" {
			ancestors[filepath.Clean(realRoot)] = true
		}
	}

	var buildLevel func(parentClean string, raw []provider.Entry, depth int, visited map[string]bool) ([]TreeRow, bool)
	buildLevel = func(parentClean string, raw []provider.Entry, depth int, visited map[string]bool) ([]TreeRow, bool) {
		items := make([]provider.Entry, 0, len(raw))
		for _, e := range raw {
			if !a.showHidden && e.IsHidden && q == "" {
				continue
			}
			items = append(items, e)
		}
		a.sortEntries(items)

		rows := make([]TreeRow, 0, len(items))
		anyMatch := false

		for _, e := range items {
			cleanP := cleanPathForHost(t.HostID, e.Path)
			nameMatch := a.entryMatchesFilter(e, q)

			if !e.IsDir {
				if nameMatch {
					rows = append(rows, TreeRow{
						Kind:       TreeRowEntry,
						Entry:      e,
						ParentPath: parentClean,
						Depth:      depth,
					})
					anyMatch = true
				}
				continue
			}

			expanded := t.TreeExpanded[cleanP]
			loading := t.TreeLoading[cleanP]
			errMsg := t.TreeErrors[cleanP]

			if !expanded {
				if nameMatch {
					rows = append(rows, TreeRow{
						Kind:       TreeRowEntry,
						Entry:      e,
						ParentPath: parentClean,
						Depth:      depth,
						IsExpanded: false,
						IsLoading:  false,
					})
					anyMatch = true
				}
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
			if hasCached && canRecurse {
				visited[cleanP] = true
				if realKey != "" {
					visited[realKey] = true
				}
				childRows, childMatched := buildLevel(cleanP, children, depth+1, visited)
				delete(visited, cleanP)
				if realKey != "" {
					delete(visited, realKey)
				}

				if q != "" && !nameMatch && !childMatched {
					continue
				}
				rows = append(rows, TreeRow{
					Kind:       TreeRowEntry,
					Entry:      e,
					ParentPath: parentClean,
					Depth:      depth,
					IsExpanded: true,
					IsLoading:  loading,
				})
				if q == "" && errMsg != "" {
					rows = append(rows, TreeRow{
						Kind:       TreeRowError,
						ParentPath: cleanP,
						Depth:      depth + 1,
						Message:    errMsg,
					})
				} else {
					rows = append(rows, childRows...)
				}
				anyMatch = true
				continue
			}

			// Expanded directory not yet cached (loading or error or cycle).
			if q != "" && !nameMatch {
				continue
			}
			rows = append(rows, TreeRow{
				Kind:       TreeRowEntry,
				Entry:      e,
				ParentPath: parentClean,
				Depth:      depth,
				IsExpanded: true,
				IsLoading:  loading,
			})
			if q == "" {
				if loading {
					rows = append(rows, TreeRow{
						Kind:       TreeRowLoading,
						ParentPath: cleanP,
						Depth:      depth + 1,
					})
				} else if errMsg != "" {
					rows = append(rows, TreeRow{
						Kind:       TreeRowError,
						ParentPath: cleanP,
						Depth:      depth + 1,
						Message:    errMsg,
					})
				}
			}
			anyMatch = true
		}

		if t.s3TreeNext[parentClean] != "" {
			rows = append(rows, TreeRow{Kind: TreeRowMore, ParentPath: parentClean, Depth: depth})
			anyMatch = true
		}
		return rows, anyMatch
	}

	rows, _ := buildLevel(rootClean, t.Entries, 0, ancestors)
	t.TreeRows = rows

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
		}
	} else {
		t.SelectedIdx = a.nearestSelectableTreeIdx(t, t.SelectedIdx)
	}

	if a.effectiveViewMode(t) == ViewTree {
		a.pruneSelectionSet(t)
	}
}

func (a *App) nearestSelectableTreeIdx(t *Tab, idx int) int {
	if t == nil || len(t.TreeRows) == 0 {
		return 0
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
	return 0
}

func (a *App) nextSelectableTreeIdx(t *Tab, from, delta int) (int, bool) {
	if t == nil || len(t.TreeRows) == 0 || delta == 0 {
		return from, false
	}
	step := 1
	if delta < 0 {
		step = -1
	}
	for i := from + step; i >= 0 && i < len(t.TreeRows); i += step {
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
	if t == nil || t.CategoryID != "" || dirPath == "" {
		return
	}
	a.markWindowInteracted()
	clean := cleanPathForHost(t.HostID, dirPath)
	t.ensureTreeMaps()
	t.TreeExpanded[clean] = true

	if _, cached := t.TreeChildren[clean]; cached {
		a.rebuildTreeRows(t)
		a.syncActiveDirWatches()
		return
	}
	if t.TreeLoading[clean] {
		a.rebuildTreeRows(t)
		return
	}
	a.fetchTreeDir(t, clean)
}

func (a *App) collapseTreeDir(t *Tab, dirPath string) {
	if t == nil || dirPath == "" {
		return
	}
	a.markWindowInteracted()
	clean := cleanPathForHost(t.HostID, dirPath)
	if t.TreeExpanded != nil {
		delete(t.TreeExpanded, clean)
	}
	a.rebuildTreeRows(t)
	a.syncActiveDirWatches()
	a.syncPreview()
}

func (a *App) toggleTreeDir(t *Tab, dirPath string) {
	if t == nil || dirPath == "" {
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
	a.rebuildTreeRows(t)
	a.syncActiveDirWatches()
	a.syncPreview()
}

func (a *App) fetchTreeDir(t *Tab, clean string) {
	a.fetchTreeDirPage(t, clean, "")
}

func (a *App) fetchTreeDirPage(t *Tab, clean, token string) {
	if t == nil || t.TreeLoading[clean] {
		return
	}
	t.ensureTreeMaps()
	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.TreeErrors[clean] = a.t("note.host_unavailable")
		a.rebuildTreeRows(t)
		return
	}
	t.TreeLoading[clean] = true
	delete(t.TreeErrors, clean)
	a.rebuildTreeRows(t)

	gen := t.TreeGen
	hostID := t.HostID
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	if isS3Host(hostID) {
		if t.s3TreeCancel == nil {
			t.s3TreeCancel = make(map[string]context.CancelFunc)
		}
		t.s3TreeCancel[clean] = cancel
	}

	applyResult := func(entries []provider.Entry, next string, err error) {
		if t.TreeGen != gen || t.HostID != hostID {
			return
		}
		delete(t.s3TreeCancel, clean)
		delete(t.TreeLoading, clean)
		if err != nil {
			t.TreeErrors[clean] = err.Error()
		} else {
			delete(t.TreeErrors, clean)
			if token == "" {
				t.TreeChildren[clean] = entries
			} else {
				t.TreeChildren[clean] = appendNewEntries(t.TreeChildren[clean], entries)
			}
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
	if !useSelection || a.effectiveViewMode(t) != ViewTree {
		return t.Dir
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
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
