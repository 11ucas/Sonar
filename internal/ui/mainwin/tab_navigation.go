package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

func (a *App) loadTab(t *Tab) {
	a.loadTabInternal(t, true)
}

func (a *App) loadTabInternal(t *Tab, resetView bool) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	ctx := context.Background()
	t.resetDirLoading()
	t.ErrMsg = ""
	t.DirAccess = nil

	if t.trashView() {
		if resetView {
			t.resetTreeState()
			t.ViewMode = ViewList
		}
		a.loadTrashItems(t, resetView)
		return
	}

	if t.CategoryID != "" {
		a.clearDirTraits(t)
		if resetView {
			t.resetTreeState()
			a.applyAutoViewMode(t)
		}
		if t.recentView() {
			a.loadRecentItems(t, resetView)
			return
		}
		if t.appResourceView() {
			a.loadAppResourceItems(t, resetView)
			return
		}
		if t.spaceView() {
			a.loadSpaceItems(t, resetView)
			return
		}
		a.loadCategoryPage(t, false, resetView)
		return
	}

	if resetView {
		t.resetTreeState()
	}

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		if t.HostID != provider.LocalHostID {
			t.RemoteUnavailable = remoteUnavailableOffline
			a.scheduleRemoteHostRetry(t, t.HostID, t.Dir)
		}
		t.DirAccess = nil
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	entries, next, err := listDirectoryPage(ctx, p, t.Dir, "")
	if err != nil {
		a.applyDirLoadError(t, t.HostID, t.Dir, err)
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		if resetView {
			a.applyAutoViewMode(t)
		}
		return
	}
	t.DirAccess = nil
	a.enrichTrashEntries(t.HostID, t.Dir, entries)
	t.Entries = entries
	t.s3Next = next
	a.syncNativeTagsForEntries(ctx, t.HostID, entries)
	a.setDirTraits(t, entries)
	if resetView {
		a.applyAutoViewMode(t)
	}
	a.applyFilterAndSort(t)
	if t == a.curTab() {
		a.syncPreview()
	}
}

// loadDirAsync asynchronously lists dir on hostID with generation tracking and
// a ~120ms anti-flicker window so fast local SSD navigation replaces entries
// seamlessly while slow/remote directories smoothly transition into skeletons.
func (a *App) loadDirAsync(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	if t == nil {
		return
	}
	t.resetDirLoading()
	gen := t.DirGen
	t.ErrMsg = ""
	t.DirAccess = nil

	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		t.ErrMsg = a.t("note.host_unavailable")
		if hostID != provider.LocalHostID {
			t.RemoteUnavailable = remoteUnavailableOffline
			a.scheduleRemoteHostRetry(t, hostID, dir)
		}
		t.DirAccess = nil
		t.Entries = nil
		t.Filtered = nil
		t.TreeRows = nil
		a.clearDirTraits(t)
		t.resetTreeState()
		a.applyAutoViewMode(t)
		return
	}

	t.DirLoading = true
	a.delaySkeleton(&t.dirSkeleton, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.dirCancel = cancel

	applyResult := func(entries []provider.Entry, next string, listErr error) {
		defer cancel()
		if t.DirGen != gen || t.HostID != hostID || t.Dir != dir || t.CategoryID != "" {
			return
		}
		t.dirCancel = nil
		t.dirSkeleton.reset()
		t.DirLoading = false
		t.resetTreeState()
		t.deselectAll()
		t.ListState = ui.ListState{}
		t.GridState = gridViewState{}
		t.TreeState = ui.ListState{}

		if listErr != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			a.applyDirLoadError(t, hostID, dir, listErr)
			t.Entries = nil
			t.Filtered = nil
			t.TreeRows = nil
			a.clearDirTraits(t)
			a.applyAutoViewMode(t)
			return
		}

		t.ErrMsg = ""
		t.DirAccess = nil
		a.enrichTrashEntries(hostID, dir, entries)
		t.Entries = entries
		t.s3Next = next
		a.syncNativeTagsForEntries(ctx, hostID, entries)
		a.setDirTraits(t, entries)
		a.applyAutoViewMode(t)
		a.applyFilterAndSort(t)
		if a.isGalleryActive(t) {
			a.restoreGallerySelectionAfterLoad(t, selectFile)
		} else if selectFile != "" && a.selectPathInTab(t, selectFile) {
			a.maybeAutoExpandPreviewForSelection(t)
		}
		if !isS3Host(hostID) {
			a.eng.Search.RecordVisitAsync(hostID, t.Dir)
		}
		a.syncActiveDirWatches()
		a.syncPreviewForTab(t)
		if t == a.curTab() {
			a.continueS3Search(t)
		}
	}

	if a.dirLoadAsyncFn != nil {
		a.dirLoadAsyncFn(func() {
			entries, next, err := listDirectoryPage(ctx, p, dir, "")
			applyResult(entries, next, err)
		})
		return
	}

	go func() {
		entries, next, err := listDirectoryPage(ctx, p, dir, "")
		if a.win != nil {
			a.win.Update(func() {
				applyResult(entries, next, err)
			})
		} else {
			cancel()
		}
	}()
}

func (a *App) applyFilterAndSort(t *Tab) {
	if t != nil && t.trashView() {
		a.applyTrashFilterAndSort(t)
		return
	}
	q := strings.ToLower(strings.TrimSpace(t.FilterText))
	galleryMode := a.isGalleryActive(t)
	prevIdx := t.SelectedIdx
	var prevPath, prevAnchorPath string
	if galleryMode {
		if old, ok := a.selectedEntry(t); ok {
			prevPath = old.Path
		}
		if t.AnchorIdx >= 0 && t.AnchorIdx < len(t.Filtered) {
			prevAnchorPath = t.Filtered[t.AnchorIdx].Path
		}
	}
	hadFilter := t.galleryFilterActive
	activeQuery := q != ""
	if galleryMode {
		if activeQuery && !hadFilter {
			t.galleryFilterAnchor = prevPath
		}
		t.galleryFilterActive = activeQuery
	}

	out := make([]provider.Entry, 0, len(t.Entries))
	for _, e := range t.Entries {
		if !a.tabShowHidden(t) && e.IsHidden && q == "" {
			continue
		}
		if q != "" && !a.entryMatchesFilter(e, q) {
			continue
		}
		out = append(out, e)
	}

	a.sortEntries(out, t.SortField, t.SortDesc)

	t.Filtered = out
	a.syncDirSizeScopes()
	if t.MultiCol.Active {
		a.syncMultiColumnSortAndHidden(t)
	}
	if a.effectiveViewMode(t) == ViewTree {
		a.rebuildTreeRows(t)
		return
	}
	if galleryMode {
		find := func(path string) int {
			if path == "" {
				return -1
			}
			for i, e := range out {
				if e.Path == path || samePathForHost(t.HostID, e.Path, path) {
					return i
				}
			}
			return -1
		}
		setSelection := func(idx int) {
			t.SelectedIdx = idx
			t.AnchorIdx = idx
		}
		oldIdx := t.SelectedIdx
		switch {
		case hadFilter && !activeQuery:
			restore := t.galleryFilterAnchor
			t.galleryFilterAnchor = ""
			idx := find(restore)
			if idx < 0 && prevPath != "" && prevPath != restore {
				idx = find(prevPath)
			}
			if idx < 0 && len(out) > 0 {
				idx = 0
			}
			if idx >= 0 {
				setSelection(idx)
				if idx != oldIdx {
					t.SelectedSet = nil
				}
			} else {
				t.deselectAll()
			}
		case activeQuery && prevPath != "":
			if idx := find(prevPath); idx >= 0 {
				t.SelectedIdx = idx
				if ai := find(prevAnchorPath); ai >= 0 {
					t.AnchorIdx = ai
				} else {
					t.AnchorIdx = idx
				}
			} else {
				t.SelectedSet = nil
				if len(out) > 0 {
					setSelection(0)
				} else {
					t.deselectAll()
				}
			}
		case prevPath != "":
			if idx := find(prevPath); idx >= 0 {
				t.SelectedIdx = idx
				if ai := find(prevAnchorPath); ai >= 0 {
					t.AnchorIdx = ai
				} else {
					t.AnchorIdx = idx
				}
			} else {
				t.SelectedSet = nil
				if len(out) > 0 {
					idx := prevIdx
					if idx < 0 {
						idx = 0
					}
					if idx >= len(out) {
						idx = len(out) - 1
					}
					setSelection(idx)
				} else {
					t.deselectAll()
				}
			}
		case activeQuery:
			t.SelectedSet = nil
			if len(out) > 0 {
				setSelection(0)
			} else {
				t.deselectAll()
			}
		default:
			if t.SelectedIdx >= len(out) {
				if len(out) == 0 {
					t.SelectedIdx = -1
					t.AnchorIdx = -1
				} else {
					t.SelectedIdx = len(out) - 1
				}
			}
		}
		a.pruneSelectionSet(t)
		return
	}
	if t.SelectedIdx >= len(t.Filtered) {
		if len(t.Filtered) == 0 {
			t.SelectedIdx = -1
			t.AnchorIdx = -1
		} else {
			t.SelectedIdx = len(t.Filtered) - 1
		}
	}
}

func (a *App) toggleSortForTab(t *Tab, field SortField) {
	if t == nil || t.recentView() || t.spaceView() || t.appResourceView() {
		return
	}
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	currentField, currentDesc := a.folderSortForTab(t)
	t.SortField = field
	if currentField == field {
		t.SortDesc = !currentDesc
	} else {
		t.SortDesc = field == SortModified || field == SortSize || field == SortAdded
	}
	if t.CategoryID != "" {
		a.loadCategoryPage(t, false, true)
		return
	}
	a.applyFilterAndSort(t)
}

func (a *App) toggleSort(field SortField) {
	a.toggleSortForTab(a.curTab(), field)
}

func (a *App) navigateTo(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	a.markWindowInteracted()
	cleanDir := cleanPathForHost(hostID, dir)
	if a.shouldInterceptICloudPath(hostID, cleanDir) {
		a.openICloudEnableModal(t, cleanDir, selectFile, false)
		return
	}
	if t.HostID != hostID && (isS3Host(t.HostID) || isS3Host(hostID)) {
		t.BackStack, t.ForwardStack = nil, nil
	} else if cur := tabCurrentHistoryEntry(t); cur != "" && (cur != cleanDir || t.HostID != hostID) {
		t.BackStack = append(t.BackStack, cur)
		if len(t.BackStack) > 40 {
			t.BackStack = t.BackStack[1:]
		}
		t.ForwardStack = nil
	}
	a.loadDirInternal(t, hostID, cleanDir, selectFile)
	a.updateWindowTitle()
}

func (a *App) loadDirInternal(t *Tab, hostID provider.HostID, dir string, selectFile string) {
	t.clearPendingAutoPreview()
	a.closeMultiColumnImmediate(t)
	t.clearDoubleClickSuppress()
	a.rememberGalleryDirState(t)
	a.clearGalleryPreview(t)
	previousHostID := t.HostID
	targetDir := cleanPathForHost(hostID, dir)
	if previousHostID != hostID || t.CategoryID != "" || t.FilterText != "" || !samePathForHost(hostID, t.Dir, targetDir) {
		t.clearBrowsingResults()
		t.resetTreeState()
	}
	t.resetCategoryLoading()
	t.HostID = hostID
	t.Dir = targetDir
	t.CategoryID = ""
	t.CategoryLbl = ""
	t.TrashView = false
	t.TrashItems = nil
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.clearAppResourceState()
	t.resetDirectorySearch()
	t.galleryFilterAnchor = ""
	t.galleryFilterActive = false
	t.galleryFallbackValid = false
	t.PathEditing = false
	t.PathErr = ""
	if previousHostID != hostID && t == a.curTab() {
		if hostID != provider.LocalHostID {
			a.refreshRemoteHostMetadataAsync(hostID)
		}
	}
	if a.win != nil || a.dirLoadAsyncFn != nil {
		a.loadDirAsync(t, hostID, t.Dir, selectFile)
		return
	}
	t.deselectAll()
	a.loadTab(t)
	if a.isGalleryActive(t) {
		a.restoreGallerySelectionAfterLoad(t, selectFile)
	} else if selectFile != "" && a.selectPathInTab(t, selectFile) {
		a.maybeAutoExpandPreviewForSelection(t)
	}
	if !isS3Host(hostID) {
		a.eng.Search.RecordVisitAsync(hostID, t.Dir)
	}
	a.syncActiveDirWatches()
	a.syncPreviewForTab(t)
}

func (a *App) goBack(t *Tab) {
	if len(t.BackStack) == 0 {
		return
	}
	a.markWindowInteracted()
	prev := t.BackStack[len(t.BackStack)-1]
	if prev == trashHistoryEntry {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadTrashInternal(t)
		return
	}
	if prev == appResourceHistoryEntry {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadAppResourceInternal(t)
		a.updateWindowTitle()
		return
	}
	if subTab, ok := decodeRecentHistory(prev); ok {
		t.BackStack = t.BackStack[:len(t.BackStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.ForwardStack = append(t.ForwardStack, cur)
		}
		a.loadRecentInternal(t, subTab)
		a.updateWindowTitle()
		return
	}
	if a.shouldInterceptICloudPath(t.HostID, prev) {
		a.openICloudEnableModal(t, prev, "", false)
		return
	}
	t.BackStack = t.BackStack[:len(t.BackStack)-1]
	if cur := tabCurrentHistoryEntry(t); cur != "" {
		t.ForwardStack = append(t.ForwardStack, cur)
	}
	a.loadDirInternal(t, t.HostID, prev, "")
}

func (a *App) goForward(t *Tab) {
	if len(t.ForwardStack) == 0 {
		return
	}
	a.markWindowInteracted()
	next := t.ForwardStack[len(t.ForwardStack)-1]
	if next == trashHistoryEntry {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadTrashInternal(t)
		return
	}
	if next == appResourceHistoryEntry {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadAppResourceInternal(t)
		a.updateWindowTitle()
		return
	}
	if subTab, ok := decodeRecentHistory(next); ok {
		t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
		if cur := tabCurrentHistoryEntry(t); cur != "" {
			t.BackStack = append(t.BackStack, cur)
		}
		a.loadRecentInternal(t, subTab)
		a.updateWindowTitle()
		return
	}
	if a.shouldInterceptICloudPath(t.HostID, next) {
		a.openICloudEnableModal(t, next, "", false)
		return
	}
	t.ForwardStack = t.ForwardStack[:len(t.ForwardStack)-1]
	if cur := tabCurrentHistoryEntry(t); cur != "" {
		t.BackStack = append(t.BackStack, cur)
	}
	a.loadDirInternal(t, t.HostID, next, "")
}

func (a *App) startPathEdit(t *Tab) {
	if !a.tabSupportsPathEdit(t) {
		return
	}
	a.markWindowInteracted()
	disp := a.tabDisplayDir(t)
	if isS3Host(t.HostID) {
		disp = s3prov.DisplayPath(disp)
	}
	hostHome := a.hostHomeDir(t.HostID)
	if disp == "" {
		disp = hostHome
	}
	if !isS3Host(t.HostID) && hostHome != "" {
		cleanDisp := cleanPathForHost(t.HostID, disp)
		cleanHome := cleanPathForHost(t.HostID, hostHome)
		if samePathForHost(t.HostID, cleanDisp, cleanHome) {
			disp = "~"
		} else if t.HostID != provider.LocalHostID && favorites.LooksLikeWindowsPath(cleanHome) {
			prefix := cleanHome
			if !strings.HasSuffix(prefix, `\`) {
				prefix += `\`
			}
			if len(cleanDisp) >= len(prefix) && strings.EqualFold(cleanDisp[:len(prefix)], prefix) {
				disp = `~\` + cleanDisp[len(prefix):]
			}
		} else {
			sep := "/"
			if t.HostID == provider.LocalHostID {
				sep = string(os.PathSeparator)
			}
			if strings.HasPrefix(cleanDisp, cleanHome+sep) {
				disp = "~" + cleanDisp[len(cleanHome):]
			}
		}
	}
	t.PathInput = disp
	t.PathErr = ""
	t.PathEditing = true
	t.PathFocusReq = true
	if pane, _ := a.dirRoot.findTabPtr(t); pane != nil {
		a.ensureFeatureTabExpanded(pane, t)
	}
}

func (a *App) cancelPathEdit(t *Tab) {
	if t == nil {
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
}

func (a *App) submitPathInput(t *Tab) {
	if t == nil {
		return
	}
	if p, ok := a.s3Provider(t.HostID); ok {
		raw := t.PathInput
		a.submitS3DirectoryPath(t, p, raw)
		return
	}
	raw := strings.TrimSpace(t.PathInput)
	if raw == "" {
		a.cancelPathEdit(t)
		return
	}
	resolved := raw
	hostHome := a.hostHomeDir(t.HostID)
	baseDir := a.tabDisplayDir(t)
	if resolved == "~" {
		if hostHome != "" {
			resolved = hostHome
		}
	} else if (strings.HasPrefix(resolved, "~/") || strings.HasPrefix(resolved, `~\`)) && hostHome != "" {
		resolved = joinPathForHost(t.HostID, hostHome, resolved[2:])
	} else if t.HostID == provider.LocalHostID && a.effectivePlatform() == "windows" && favorites.LooksLikeWindowsPath(resolved) {
		resolved = favorites.CleanWindowsPath(resolved)
	} else if !isAbsPathForHost(t.HostID, resolved) && baseDir != "" {
		resolved = joinPathForHost(t.HostID, baseDir, resolved)
	}
	resolved = cleanPathForHost(t.HostID, resolved)
	if a.shouldInterceptICloudPath(t.HostID, resolved) {
		t.PathEditing = false
		t.PathFocusReq = false
		t.PathErr = ""
		a.openICloudEnableModal(t, resolved, "", false)
		return
	}
	// UNC paths can point at an offline server; navigate directly so directory
	// loading (not the UI thread) handles any connection failure.
	if t.HostID == provider.LocalHostID && a.effectivePlatform() == "windows" &&
		strings.HasPrefix(resolved, "\\\\") && (a.win != nil || a.dirLoadAsyncFn != nil) {
		t.PathEditing = false
		t.PathFocusReq = false
		t.PathErr = ""
		a.navigateTo(t, t.HostID, resolved, "")
		return
	}

	p, ok := a.eng.Registry.Get(t.HostID)
	if !ok {
		t.PathErr = a.t("note.host_unavailable")
		return
	}
	ent, err := p.Stat(context.Background(), resolved)
	if err != nil {
		t.PathErr = a.tf("note.path_not_found", raw)
		a.statusNote = t.PathErr
		return
	}
	t.PathEditing = false
	t.PathFocusReq = false
	t.PathErr = ""
	if ent.IsDir {
		a.navigateTo(t, t.HostID, resolved, "")
	} else {
		a.navigateTo(t, t.HostID, dirPathForHost(t.HostID, resolved), resolved)
	}
}

func (a *App) selectedEntry(t *Tab) (provider.Entry, bool) {
	if t == nil {
		return provider.Entry{}, false
	}
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.TreeRows) {
			return provider.Entry{}, false
		}
		if t.TreeRows[t.SelectedIdx].Kind != TreeRowEntry {
			return provider.Entry{}, false
		}
		return t.TreeRows[t.SelectedIdx].Entry, true
	}
	if len(t.Filtered) == 0 || t.SelectedIdx < 0 || t.SelectedIdx >= len(t.Filtered) {
		return provider.Entry{}, false
	}
	return t.Filtered[t.SelectedIdx], true
}

func (a *App) loadCategoryPage(t *Tab, appendPage bool, resetScroll bool) {
	if t == nil || !t.nativeTagView() {
		return
	}
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	if appendPage {
		if t.CategoryLoading || t.CategoryLoadingMore || !t.CategoryHasMore {
			return
		}
		t.CategoryLoadingMore = true
	} else {
		t.DirAccess = nil
		t.resetCategoryLoading()
		t.CategoryLoading = true
		t.CategoryTotal = a.nativeTagCount(t.NativeTagKey)
		t.ErrMsg = ""
	}
	a.delaySkeleton(&t.categorySkeleton, nil)

	gen := t.CategoryGen
	catID := t.CategoryID
	hostID := string(t.HostID)
	if hostID == "" {
		hostID = a.activeCategoryHostID()
	}
	offset := 0
	if appendPage {
		offset = len(t.Entries)
	}
	_, sortDesc := a.folderSortForTab(t)
	sortBy := a.categorySortFieldForTab(t)
	filter := strings.TrimSpace(t.FilterText)
	nativeKey := t.NativeTagKey
	loadPage := func(ctx context.Context) ([]store.FileRecord, bool, error) {
		res, err := a.eng.Store.FilesByNativeTagPage(ctx, store.NativeTagPageOptions{
			HostID:   hostID,
			TagKey:   nativeKey,
			Filter:   filter,
			SortBy:   sortBy,
			SortDesc: sortDesc,
			Offset:   offset,
			Limit:    categoryPageSize,
		})
		return res.Records, res.HasMore, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.categoryCancel = cancel

	applyResult := func(records []store.FileRecord, hasMore bool, err error) {
		defer cancel()
		if t.CategoryGen != gen || t.CategoryID != catID {
			return
		}
		t.categoryCancel = nil
		t.categorySkeleton.reset()
		t.CategoryLoading = false
		t.CategoryLoadingMore = false
		if err != nil {
			if ctx.Err() == context.Canceled {
				return
			}
			if !appendPage {
				t.ErrMsg = err.Error()
				t.Entries = nil
				t.Filtered = nil
				t.TreeRows = nil
			} else {
				a.statusNote = a.tf("pane.error_prefix", err.Error())
			}
			return
		}

		pageEntries := entriesFromStoreRecords(records)
		if appendPage {
			if len(pageEntries) > 0 {
				existing := make(map[string]struct{}, len(t.Entries))
				for _, e := range t.Entries {
					existing[string(e.HostID)+"\x00"+e.Path] = struct{}{}
				}
				for _, e := range pageEntries {
					k := string(e.HostID) + "\x00" + e.Path
					if _, dup := existing[k]; dup {
						continue
					}
					existing[k] = struct{}{}
					t.Entries = append(t.Entries, e)
					t.Filtered = append(t.Filtered, e)
				}
			}
		} else {
			t.Entries = pageEntries
			t.Filtered = pageEntries
			if resetScroll {
				t.TreeRows = nil
				t.deselectAll()
				t.ListState = ui.ListState{}
				t.GridState = gridViewState{}
			}
			if t.SelectedIdx >= len(t.Filtered) {
				if len(t.Filtered) == 0 {
					t.SelectedIdx = -1
					t.AnchorIdx = -1
				} else {
					t.SelectedIdx = len(t.Filtered) - 1
				}
			}
		}

		t.CategoryHasMore = hasMore
		if filter == "" {
			if !hasMore {
				t.CategoryTotal = len(t.Filtered)
			} else if cnt := a.categoryTotalCountForTab(t); cnt > len(t.Filtered) {
				t.CategoryTotal = cnt
			} else {
				t.CategoryTotal = len(t.Filtered)
			}
		}
		if !appendPage {
			a.syncPreviewForTab(t)
		}
		a.syncDirSizeScopes()
	}

	if a.categoryLoadAsyncFn != nil {
		a.categoryLoadAsyncFn(func() {
			records, hasMore, err := loadPage(ctx)
			applyResult(records, hasMore, err)
		})
		return
	}

	if a.win != nil {
		go func() {
			records, hasMore, err := loadPage(ctx)
			if a.win != nil {
				a.win.Update(func() {
					applyResult(records, hasMore, err)
				})
			} else {
				cancel()
			}
		}()
		return
	}

	records, hasMore, err := loadPage(ctx)
	applyResult(records, hasMore, err)
}

func (a *App) loadMoreCategoryEntries(t *Tab) {
	a.loadCategoryPage(t, true, false)
}

func (a *App) scheduleCategoryFilter(t *Tab) {
	if t == nil || t.CategoryID == "" {
		return
	}
	if t.spaceView() {
		a.applySpaceFilterAndGroups(t, true)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.recentView() {
		a.applyRecentFilterAndSections(t, true)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.appResourceView() {
		a.applyAppResourceFilterAndSections(t, true)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		return
	}
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.ErrMsg = ""

	if a.win == nil || a.categoryLoadAsyncFn != nil {
		a.loadCategoryPage(t, false, true)
		return
	}
	catID := t.CategoryID
	gen := t.CategoryGen
	win := a.win
	t.categoryFilterTimer = time.AfterFunc(120*time.Millisecond, func() {
		win.Update(func() {
			if t.CategoryID == catID && t.CategoryGen == gen {
				a.loadCategoryPage(t, false, true)
			}
		})
	})
}

func entriesFromStoreRecords(recs []store.FileRecord) []provider.Entry {
	entries := make([]provider.Entry, 0, len(recs))
	for _, r := range recs {
		entries = append(entries, provider.Entry{
			HostID:          provider.HostID(r.HostID),
			Path:            r.Path,
			Name:            r.Name,
			Ext:             r.Ext,
			IsDir:           r.IsDir,
			Size:            r.Size,
			ModTime:         time.Unix(0, r.ModTimeNs),
			MimeType:        r.MimeType,
			NativeTags:      r.NativeTags,
			NativeTagsKnown: r.NativeTagsKnown,
		})
	}
	return entries
}

func (a *App) refreshTabPreserveSelection(t *Tab) {
	if t == nil {
		return
	}
	if t.HostID == provider.LocalHostID && t.CategoryID == "" {
		a.invalidateDirSizes(t.Dir)
	}
	if t.HostID != provider.LocalHostID {
		a.refreshRemoteHostMetadataAsync(t.HostID)
	}
	wasLoading := t.DirLoading
	var prevPath string
	prevIdx := t.SelectedIdx
	if !wasLoading {
		if ent, ok := a.selectedEntry(t); ok {
			prevPath = ent.Path
		}
	}
	if isS3Host(t.HostID) && t.CategoryID == "" && (a.win != nil || a.dirLoadAsyncFn != nil) {
		if a.isGalleryActive(t) {
			a.clearGalleryPreview(t)
			t.galleryFallbackIdx = prevIdx
			t.galleryFallbackValid = prevPath != ""
		}
		a.loadDirAsync(t, t.HostID, t.Dir, prevPath)
		return
	}
	a.loadTabInternal(t, wasLoading)
	if a.effectiveViewMode(t) == ViewTree {
		a.refreshExpandedTreeDirs(t, nil)
	}
	found := false
	if prevPath != "" {
		found = a.selectPathInTab(t, prevPath)
	}
	if a.isGalleryActive(t) {
		if !found {
			t.SelectedSet = nil
			if len(t.Filtered) > 0 {
				idx := prevIdx
				if idx < 0 {
					idx = 0
				}
				if idx >= len(t.Filtered) {
					idx = len(t.Filtered) - 1
				}
				t.SelectedIdx = idx
				t.AnchorIdx = idx
			} else {
				t.deselectAll()
			}
		}
		a.clearGalleryPreview(t)
	}
	a.pruneSelectionSet(t)
	a.syncPreviewForTab(t)
}

func (a *App) reloadVisibleTabs() {
	for _, t := range a.visibleDirTabs() {
		a.refreshTabPreserveSelection(t)
	}
}

// refreshLiveLocalTabs auto-refreshes visible local directories on real-time fsnotify index updates
// without disturbing the user's current selection or active path input.
func (a *App) refreshLiveLocalTabs() {
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
			continue
		}
		a.refreshTabPreserveSelection(t)
	}
}

func (a *App) refreshDirsIfVisible(dirs []string) {
	a.invalidateDirSizes(dirs...)
	dirty := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		dirty[filepath.Clean(d)] = true
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.DirLoading {
			continue
		}
		rootDirty := dirty[filepath.Clean(t.Dir)]
		if !rootDirty && a.icloudStatus.Available && icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, t.Dir) && dirty[filepath.Clean(a.icloudStatus.MobileDocsDir)] {
			rootDirty = true
		}
		var dirtyExpanded map[string]bool
		if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
			for exp := range t.TreeExpanded {
				if dirty[exp] {
					if dirtyExpanded == nil {
						dirtyExpanded = make(map[string]bool)
					}
					dirtyExpanded[exp] = true
				}
			}
		}
		if rootDirty {
			a.refreshTabPreserveSelection(t)
			continue
		}
		if len(dirtyExpanded) > 0 {
			a.refreshExpandedTreeDirs(t, dirtyExpanded)
			a.syncPreviewForTab(t)
		}
	}
}

func (a *App) syncActiveDirWatches() {
	a.syncDirSizeScopes()
	if a.dirWatcher == nil {
		return
	}
	seen := make(map[string]bool)
	var dirs []string
	addDir := func(d string) {
		if d == "" {
			return
		}
		clean := filepath.Clean(d)
		if seen[clean] {
			return
		}
		seen[clean] = true
		dirs = append(dirs, d)
	}
	const maxWatchedTotal = 128
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != provider.LocalHostID || t.CategoryID != "" || t.Dir == "" {
			continue
		}
		addDir(t.Dir)
		if a.icloudStatus.Available && icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, t.Dir) {
			addDir(a.icloudStatus.MobileDocsDir)
		}
		if a.effectiveViewMode(t) == ViewTree && len(t.TreeExpanded) > 0 {
			for exp := range t.TreeExpanded {
				if len(dirs) >= maxWatchedTotal {
					break
				}
				addDir(exp)
			}
		}
	}
	a.dirWatcher.SetDirs(dirs...)
}

func (a *App) activeCategoryHostID() string {
	if t := a.curTab(); t != nil && t.HostID != "" {
		return string(t.HostID)
	}
	if a.initialHostID != "" {
		return string(a.initialHostID)
	}
	return string(provider.LocalHostID)
}

func (a *App) compactDisplayPath(hostID provider.HostID, fullPath string) string {
	if fullPath == "" {
		return ""
	}
	if isS3Host(hostID) {
		return s3prov.DisplayPath(fullPath)
	}
	if hostID == provider.LocalHostID && a.icloudStatus.Available {
		if compact, ok := icloud.CompactDisplayPath(a.icloudStatus.MobileDocsDir, fullPath, a.icloudDriveLabel(), a.currentLang()); ok {
			return compact
		}
	}
	clean := cleanPathForHost(hostID, fullPath)
	home := a.hostHomeDir(hostID)
	if home != "" {
		cleanHome := cleanPathForHost(hostID, home)
		if samePathForHost(hostID, clean, cleanHome) {
			return "~"
		}
		if hostID != provider.LocalHostID && favorites.LooksLikeWindowsPath(cleanHome) {
			prefix := cleanHome
			if !strings.HasSuffix(prefix, `\`) {
				prefix += `\`
			}
			if len(clean) >= len(prefix) && strings.EqualFold(clean[:len(prefix)], prefix) {
				return "~" + `\` + clean[len(prefix):]
			}
		} else {
			sep := "/"
			if hostID == provider.LocalHostID {
				sep = string(os.PathSeparator)
			}
			if strings.HasPrefix(clean, cleanHome+sep) {
				return "~" + clean[len(cleanHome):]
			}
		}
	}
	return clean
}

func (a *App) compactParentPath(hostID provider.HostID, fullPath string) string {
	if fullPath == "" {
		return ""
	}
	return a.compactDisplayPath(hostID, dirPathForHost(hostID, fullPath))
}

func (a *App) folderSortForTab(t *Tab) (SortField, bool) {
	if t == nil {
		return SortName, false
	}
	if t.CategoryID != "" && t.SortField == SortAdded {
		return SortName, false
	}
	return t.SortField, t.SortDesc
}

func (a *App) folderSort(category bool) (SortField, bool) {
	t := a.curTab()
	if t == nil {
		return SortName, false
	}
	if category && t.SortField == SortAdded {
		return SortName, false
	}
	return t.SortField, t.SortDesc
}

func (a *App) categorySortFieldForTab(t *Tab) store.NativeTagSort {
	if t == nil {
		return store.NativeTagSortName
	}
	switch t.SortField {
	case SortSize:
		return store.NativeTagSortSize
	case SortModified:
		return store.NativeTagSortModified
	default:
		return store.NativeTagSortName
	}
}
