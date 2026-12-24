package mainwin

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

func (a *App) allocPreviewID() uint64 {
	a.nextPreviewID++
	return a.nextPreviewID
}

func (a *App) ensureTabPreviewTree(t *Tab) {
	if t == nil {
		return
	}
	if t.PreviewWidth <= 0 {
		t.PreviewWidth = defaultPreviewWidth
	}
	if t.PreviewRoot == nil {
		pane := &PreviewPane{ID: a.allocPreviewID()}
		t.PreviewRoot = &PreviewSplitNode{
			ID:   a.allocPreviewID(),
			Pane: pane,
		}
		t.ActivePreviewPaneID = pane.ID
	}
}

func (a *App) curPreviewRoot() *PreviewSplitNode {
	t := a.curTab()
	if t == nil {
		return nil
	}
	a.ensureTabPreviewTree(t)
	return t.PreviewRoot
}

func (a *App) activePreviewPaneFor(t *Tab) *PreviewPane {
	if t == nil {
		return nil
	}
	a.ensureTabPreviewTree(t)
	if p := t.PreviewRoot.findPane(t.ActivePreviewPaneID); p != nil {
		return p
	}
	p := t.PreviewRoot.firstLeaf()
	if p != nil {
		t.ActivePreviewPaneID = p.ID
	}
	return p
}

func (a *App) dirTabForPreviewPane(paneID uint64) *Tab {
	if paneID != 0 {
		for _, t := range a.allTabs() {
			if t != nil && t.PreviewRoot != nil && t.PreviewRoot.findPane(paneID) != nil {
				return t
			}
		}
	}
	return a.curTab()
}

func (a *App) activePreviewPane() *PreviewPane {
	return a.activePreviewPaneFor(a.curTab())
}

func (a *App) activePreviewTab() *PreviewTab {
	p := a.activePreviewPane()
	if p == nil {
		return nil
	}
	return p.activeTab()
}

func (a *App) newPreviewTab(pinned bool) *PreviewTab {
	pt := &PreviewTab{
		ID:                    a.allocPreviewID(),
		Pinned:                pinned,
		InspectGeneralOpen:    true,
		InspectPermsOpen:      true,
		InspectNativeTagsOpen: true,
	}
	pt.onWebViewGone = func(token string) {
		a.eng.Preview.ClearToolbar(token)
	}
	return pt
}

const maxDirCountProbe = 10001

func (a *App) countPreviewDirEntries(ctx context.Context, p provider.FileProvider, hostID provider.HostID, dirPath string) (count int, truncated bool, err error) {
	if a.previewDirCountFn != nil {
		return a.previewDirCountFn(ctx, p, hostID, dirPath)
	}
	return countDirEntriesFast(ctx, p, hostID, dirPath)
}

// countDirEntriesFast counts entries inside dirPath without statting every child on local disks.
func countDirEntriesFast(ctx context.Context, p provider.FileProvider, hostID provider.HostID, dirPath string) (count int, truncated bool, err error) {
	if hostID == provider.LocalHostID {
		f, openErr := os.Open(dirPath)
		if openErr != nil {
			return 0, false, openErr
		}
		defer f.Close()
		names, readErr := f.Readdirnames(maxDirCountProbe)
		if readErr != nil && readErr != io.EOF {
			return 0, false, readErr
		}
		if len(names) >= maxDirCountProbe {
			return maxDirCountProbe - 1, true, nil
		}
		return len(names), false, nil
	}
	if p == nil {
		return 0, false, os.ErrNotExist
	}
	sub, next, listErr := listDirectoryPage(ctx, p, dirPath, "")
	return len(sub), next != "", listErr
}

func (a *App) formatDirSummary(count int, truncated bool) string {
	if !truncated {
		return a.tf("preview.dir_items", count)
	}
	base := a.tf("preview.dir_items", count)
	return strings.Replace(base, strconv.Itoa(count), formatCommas(int64(count))+"+", 1)
}

// loadPreviewTabEntry resolves preview plan, metadata, inspector info, and fallback/WebView content for pt.
func (a *App) loadPreviewTabEntry(dirTab *Tab, pt *PreviewTab, ent provider.Entry) {
	if pt == nil {
		return
	}
	if dirTab != nil && dirTab.appResourceView() {
		var needDecode bool
		ent, needDecode = a.appResourceResolveFullPreview(dirTab, ent)
		if needDecode {
			defer a.appResourceScheduleFullPreview(dirTab, pt, ent)
		}
	}
	a.closePreviewToolbarSearch(pt)
	if pt.Plan.Token != "" {
		a.eng.Preview.ClearToolbar(pt.Plan.Token)
	}
	pt.ToolbarInputs = nil
	pt.LoadGen++
	gen := pt.LoadGen
	hadPrev := pt.Path != ""
	pt.stopMetaTimer()
	pt.MetaLoading = false
	pt.MetaSkeleton = false
	pt.HostID = ent.HostID
	pt.Path = cleanPathForHost(ent.HostID, ent.Path)
	pt.ReadOnly = false
	pt.DisplayTitle = ""
	pt.DisplayTooltip = ""
	pt.ArchiveSourcePath = ""
	pt.ArchiveInnerPath = ""
	pt.EditMode = false
	pt.ShowInspector = false
	pt.DirSummary = ""
	previousDirAccess := pt.DirAccess
	pt.NativeTextBody = ""
	pt.DirAccess = nil

	if ent.Path == "" {
		pt.Plan = preview.Plan{Kind: preview.KindNative}
		pt.InspectInfo = FileInspectInfo{}
		return
	}

	// Guardrail: never stat-sniff, open, thumbnail, or spawn a WebView for undownloaded iCloud files.
	if ent.IsCloudOnly() {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
			Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
		}
		pt.MetaLoading = false
		pt.MetaSkeleton = false
		return
	}

	if ent.IsDir {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		if a.win == nil {
			pt.InspectInfo = a.buildFileInspectInfo(ent)
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				cnt, trunc, err := a.countPreviewDirEntries(context.Background(), p, ent.HostID, ent.Path)
				if err == nil {
					pt.DirSummary = a.formatDirSummary(cnt, trunc)
				} else {
					pt.DirSummary = a.t("preview.dir_inspect_err")
				}
				a.applyPreviewDirCountResult(dirTab, pt, ent, previousDirAccess, err)
			}
			return
		}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
		}
		pt.MetaLoading = true
		if !hadPrev {
			pt.MetaSkeleton = true
		} else {
			pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if pt.LoadGen != gen || !pt.MetaLoading {
						return
					}
					pt.MetaSkeleton = true
				})
			})
		}
		p, _ := a.eng.Registry.Get(ent.HostID)
		go func() {
			info := a.buildFileInspectInfo(ent)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cnt, trunc, countErr := a.countPreviewDirEntries(ctx, p, ent.HostID, ent.Path)
			cancel()
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen {
					return
				}
				pt.stopMetaTimer()
				pt.MetaLoading = false
				pt.MetaSkeleton = false
				pt.InspectInfo = info
				if countErr == nil {
					pt.DirSummary = a.formatDirSummary(cnt, trunc)
				} else {
					pt.DirSummary = a.t("preview.dir_inspect_err")
				}
				a.applyPreviewDirCountResult(dirTab, pt, ent, previousDirAccess, countErr)
			})
		}()
		return
	}

	// Archives opened in a preview tab render metadata-only natively without mounting
	// the legacy sonar.archive WebView plugin.
	if a.isArchiveEntry(ent) {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		if a.win == nil {
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				if full, err := p.Stat(context.Background(), ent.Path); err == nil {
					ent = full
					pt.Plan.Entry = ent
				}
			}
			pt.InspectInfo = a.buildFileInspectInfo(ent)
			return
		}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
			Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
		}
		pt.MetaLoading = true
		if !hadPrev {
			pt.MetaSkeleton = true
		} else {
			pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if pt.LoadGen != gen || !pt.MetaLoading {
						return
					}
					pt.MetaSkeleton = true
				})
			})
		}
		p, hasProv := a.eng.Registry.Get(ent.HostID)
		needSniff := hasProv && (ent.MimeType == "" || ent.MimeType == "application/octet-stream")
		go func() {
			resolvedEnt := ent
			if needSniff {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				if full, err := p.Stat(ctx, ent.Path); err == nil {
					resolvedEnt = full
				}
				cancel()
			}
			info := a.buildFileInspectInfo(resolvedEnt)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen {
					return
				}
				pt.stopMetaTimer()
				pt.MetaLoading = false
				pt.MetaSkeleton = false
				pt.InspectInfo = info
				pt.Plan.Entry = resolvedEnt
			})
		}()
		return
	}

	if a.win == nil {
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if full, err := p.Stat(context.Background(), ent.Path); err == nil {
				ent = full
			}
		}
		plan := a.eng.Preview.Resolve(ent)
		pt.Plan = plan
		pt.InspectInfo = a.buildFileInspectInfo(ent)
		a.maybeEnterDevModeDefaultEdit(dirTab, pt)

		if strings.HasPrefix(ent.MimeType, "text/") || ent.MimeType == "application/json" {
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				if rc, _, err := p.OpenRead(context.Background(), ent.Path, provider.ReadRange{Length: 8192}); err == nil {
					buf := make([]byte, 8192)
					n, _ := rc.Read(buf)
					rc.Close()
					pt.NativeTextBody = string(buf[:n])
				}
			}
		}
		return
	}

	// Live GUI path: resolve fast in-memory preview plan immediately, and load
	// OS permissions / MIME sniffing asynchronously off the UI thread.
	plan := a.eng.Preview.Resolve(ent)
	pt.Plan = plan
	a.maybeEnterDevModeDefaultEdit(dirTab, pt)
	pt.InspectInfo = FileInspectInfo{
		Path:      ent.Path,
		ParentDir: dirPathForHost(ent.HostID, ent.Path),
		Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
	}
	pt.MetaLoading = true
	if !hadPrev {
		pt.MetaSkeleton = true
	} else {
		pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen || !pt.MetaLoading {
					return
				}
				pt.MetaSkeleton = true
			})
		})
	}
	if pt.needsWebView() {
		a.ensureTabWebView(pt)
	}

	p, hasProv := a.eng.Registry.Get(ent.HostID)
	needSniff := hasProv && (ent.MimeType == "" || ent.MimeType == "application/octet-stream")
	initialKind := plan.Kind
	initialPluginID := plan.PluginID
	go func() {
		resolvedEnt := ent
		if needSniff {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if full, err := p.Stat(ctx, ent.Path); err == nil {
				resolvedEnt = full
			}
			cancel()
		}
		info := a.buildFileInspectInfo(resolvedEnt)
		var upgradedPlan *preview.Plan
		if needSniff && resolvedEnt.MimeType != ent.MimeType {
			next := a.eng.Preview.Resolve(resolvedEnt)
			if next.Kind != initialKind || next.PluginID != initialPluginID {
				upgradedPlan = &next
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen {
				return
			}
			pt.stopMetaTimer()
			pt.MetaLoading = false
			pt.MetaSkeleton = false
			pt.InspectInfo = info
			if upgradedPlan != nil {
				pt.Plan = *upgradedPlan
				a.maybeEnterDevModeDefaultEdit(dirTab, pt)
				if pt.needsWebView() {
					a.ensureTabWebView(pt)
				}
				a.syncTabAdaptivePreviewWidth(dirTab, 0)
			} else if needSniff {
				pt.Plan.Entry = resolvedEnt
			}
		})
	}()
}

func (a *App) ensureVisiblePreviewWebViewsForTab(t *Tab) {
	if t == nil || t.PreviewRoot == nil || a.win == nil {
		return
	}
	if a.isGalleryActive(t) {
		if pt := t.GalleryPreview; pt != nil && !t.galleryPreviewLoading && t.galleryPreviewDue.IsZero() && pt.needsWebView() {
			a.ensureTabWebView(pt)
		}
		return
	}
	if !t.ShowPreview {
		return
	}
	t.PreviewRoot.walkPanes(func(pp *PreviewPane) {
		if act := pp.activeTab(); act != nil && act.needsWebView() {
			a.ensureTabWebView(act)
		}
	})
}

func (a *App) ensureVisiblePreviewWebViews() {
	if a.win == nil {
		return
	}
	for _, t := range a.visibleDirTabs() {
		a.ensureVisiblePreviewWebViewsForTab(t)
	}
}

func replaceURLQueryParam(rawURL, key, val string) string {
	if rawURL == "" {
		return rawURL
	}
	prefix := key + "="
	idx := strings.Index(rawURL, "?"+prefix)
	if idx < 0 {
		idx = strings.Index(rawURL, "&"+prefix)
	}
	if idx < 0 {
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		return rawURL + sep + prefix + val
	}
	start := idx + 1 + len(prefix)
	end := strings.IndexByte(rawURL[start:], '&')
	if end < 0 {
		return rawURL[:start] + val
	}
	return rawURL[:start] + val + rawURL[start+end:]
}

func (a *App) refreshAllPreviewThemes() {
	themeName := a.palette.Name
	if themeName != "light" {
		themeName = "dark"
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.Plan.URL != "" {
				pt.Plan.URL = replaceURLQueryParam(pt.Plan.URL, "theme", themeName)
			}
			if pt.WV != nil && !pt.WV.IsDestroyed() {
				_ = pt.WV.SetBackgroundColor(a.palette.CanvasHex)
				pt.LoadedURL = pt.Plan.URL
				_, _ = pt.WV.Page().Eval(`window.sonarSetTheme && window.sonarSetTheme("` + themeName + `")`)
			}
		})
	}
}

func (a *App) refreshAllPreviewLanguages() {
	lang := a.tr.Lang()
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.Plan.Entry.IsDir && pt.Path != "" {
				a.loadPreviewTabEntry(dirTab, pt, pt.Plan.Entry)
				return
			}
			if pt.Plan.URL != "" {
				pt.Plan.URL = replaceURLQueryParam(pt.Plan.URL, "lang", lang)
			}
			if pt.WV != nil && !pt.WV.IsDestroyed() {
				pt.LoadedURL = pt.Plan.URL
				_, _ = pt.WV.Page().Eval(`window.sonarSetLang && window.sonarSetLang("` + lang + `")`)
			}
		})
	}
}

// syncPreview updates the focused directory tab's active preview pane ephemeral tab when file selection changes.
func (a *App) syncPreview() {
	a.syncPreviewForTab(a.curTab())
}

// clearEphemeralPreviewForTab removes any non-pinned (ephemeral) preview tab from
// dirTab's active preview pane without disturbing pinned preview tabs. If no tabs
// remain across the preview tree, it collapses the preview pane.
func (a *App) clearEphemeralPreviewForTab(dirTab *Tab) {
	if dirTab == nil || dirTab.PreviewRoot == nil {
		return
	}
	pane := a.activePreviewPaneFor(dirTab)
	if pane == nil {
		return
	}
	if idx, eph := pane.findEphemeralTab(); eph != nil {
		eph.destroyWebView()
		pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = max(0, len(pane.Tabs)-1)
		}
		if len(pane.Tabs) == 0 && dirTab.PreviewRoot.leafCount() > 1 {
			dirTab.PreviewRoot = collapseEmptyPane(dirTab.PreviewRoot, pane.ID)
			if dirTab.ActivePreviewPaneID == pane.ID {
				if first := dirTab.PreviewRoot.firstLeaf(); first != nil {
					dirTab.ActivePreviewPaneID = first.ID
				}
			}
		} else if dirTab.PreviewRoot.totalTabCount() == 0 {
			a.setTabPreviewOpen(dirTab, false)
		}
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
	}
}

// syncPreviewForTab updates dirTab's active preview pane ephemeral tab when its selection changes.
func (a *App) syncPreviewForTab(dirTab *Tab) {
	if dirTab == nil {
		return
	}
	a.syncDirSizeScopes()
	if a.isGalleryActive(dirTab) {
		if !dirTab.galleryModeActive {
			dirTab.galleryModeActive = true
			a.ensureGalleryDefaultSelection(dirTab)
		}
		a.syncGalleryPreviewForTab(dirTab)
		return
	}
	dirTab.galleryModeActive = false
	if dirTab.GalleryPreview != nil && (dirTab.galleryPreviewLoading || !dirTab.galleryPreviewDue.IsZero() || dirTab.GalleryPreview.Path != "" || dirTab.GalleryPreview.WV != nil) {
		a.clearGalleryPreview(dirTab)
	}
	if !dirTab.ShowPreview {
		return
	}
	pane := a.activePreviewPaneFor(dirTab)
	if pane == nil {
		return
	}
	// If multi-column browsing has focused a deeper column (k >= 1), the active
	// preview is managed by the multi-column selection, not Column 0.
	if dirTab.MultiCol.Active && dirTab.MultiCol.FocusedCol > 0 {
		return
	}
	ent, ok := a.selectedEntry(dirTab)
	if !ok {
		dirTab.devChangesSelectionKey = ""
		a.clearEphemeralPreviewForTab(dirTab)
		return
	}
	if a.isGitProjectMode(dirTab) && ent.IsDir {
		dirTab.devChangesSelectionKey = devSelectionKeyForEntry(ent)
		return
	}
	if a.isColumnPreviewContainer(ent) {
		dirTab.devChangesSelectionKey = devSelectionKeyForEntry(ent)
		a.clearEphemeralPreviewForTab(dirTab)
		return
	}

	// While the Dev Mode Changes tab is active, background directory refreshes
	// must not steal focus back to the currently selected file.
	if act := pane.activeTab(); act != nil && act.IsChanges && a.isGitProjectMode(dirTab) {
		if devSelectionKeyForEntry(ent) == dirTab.devChangesSelectionKey {
			return
		}
	}

	// Same-pane deduplication: if this path is already open in the active pane, activate it.
	if idx, existing := pane.findTabByPath(ent.HostID, ent.Path); existing != nil {
		pane.ActiveIdx = idx
		if existing.needsWebView() && a.win != nil {
			a.ensureTabWebView(existing)
		}
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
		return
	}

	// Reuse existing ephemeral preview tab in the active pane (no tab accumulation, no WebView churn).
	if idx, eph := pane.findEphemeralTab(); eph != nil {
		a.loadPreviewTabEntry(dirTab, eph, ent)
		pane.ActiveIdx = idx
		a.syncTabAdaptivePreviewWidth(dirTab, 0)
		return
	}

	// Otherwise append a fresh ephemeral tab.
	pt := a.newPreviewTab(false)
	a.loadPreviewTabEntry(dirTab, pt, ent)
	pane.Tabs = append(pane.Tabs, pt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	a.syncTabAdaptivePreviewWidth(dirTab, 0)
}

func (a *App) statEntryForPreview(hostID provider.HostID, path string) (provider.Entry, bool) {
	if path == "" {
		return provider.Entry{}, false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return provider.Entry{}, false
	}
	ent, err := p.Stat(context.Background(), path)
	if err != nil {
		return provider.Entry{}, false
	}
	return ent, true
}

func (a *App) filterDraggedPreviewFiles(payload DragPayload) []provider.Entry {
	var files []provider.Entry
	for _, p := range payload.Paths {
		ent, ok := a.statEntryForPreview(payload.HostID, p)
		if !ok {
			continue
		}
		files = append(files, ent)
	}
	return files
}

// openEntriesInPreviewPane opens one or more file entries as tabs in target pane (same-pane dedup).
func (a *App) openEntriesInPreviewPane(t *Tab, paneID uint64, entries []provider.Entry, pinned bool, insertIdx int) {
	if t == nil || len(entries) == 0 || a.isGalleryActive(t) {
		return
	}
	t.clearPendingAutoPreview()
	a.ensureTabPreviewTree(t)
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	t.ActivePreviewPaneID = pane.ID

	pos := insertIdx
	for _, ent := range entries {
		if idx, existing := pane.findTabByPath(ent.HostID, ent.Path); existing != nil {
			if pinned {
				existing.Pinned = true
			}
			pane.ActiveIdx = idx
			if existing.needsWebView() && a.win != nil {
				a.ensureTabWebView(existing)
			}
			continue
		}
		pt := a.newPreviewTab(pinned)
		a.loadPreviewTabEntry(t, pt, ent)
		if pos >= 0 && pos <= len(pane.Tabs) {
			pane.Tabs = append(pane.Tabs, nil)
			copy(pane.Tabs[pos+1:], pane.Tabs[pos:])
			pane.Tabs[pos] = pt
			pane.ActiveIdx = pos
			pos++
		} else {
			pane.Tabs = append(pane.Tabs, pt)
			pane.ActiveIdx = len(pane.Tabs) - 1
		}
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

// openFileInNewPreviewTab opens a single file, folder, or archive entry as a pinned tab
// in the current directory tab's focused preview pane.
func (a *App) openFileInNewPreviewTab(ent provider.Entry) {
	if ent.Path == "" {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	pane := a.activePreviewPaneFor(t)
	a.openEntriesInPreviewPane(t, pane.ID, []provider.Entry{ent}, true, -1)
}

// splitEntryRight opens a single file, folder, or archive entry in a new right-hand
// preview split pane in the current directory tab.
func (a *App) splitEntryRight(ent provider.Entry) {
	if ent.Path == "" {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	if t != nil {
		t.ShowPreview = true
		a.showPreview = true
	}
	pane := a.activePreviewPaneFor(t)
	a.splitPaneWithEntries(t, pane.ID, DropZoneRight, []provider.Entry{ent})
}

func (a *App) handleDropFilesToPreview(payload DragPayload, paneID uint64, zone PreviewDropZone, insertIdx int) {
	files := a.filterDraggedPreviewFiles(payload)
	if len(files) == 0 {
		a.statusNote = a.t("note.preview_files_only")
		return
	}
	a.markWindowInteracted()
	for _, f := range files {
		a.recordExplicitFileOpen(f)
	}
	t := a.dirTabForPreviewPane(paneID)
	a.focusPaneForTab(t)
	switch zone {
	case DropZoneLeft, DropZoneRight, DropZoneTop, DropZoneBottom:
		a.splitPaneWithEntries(t, paneID, zone, files)
	default:
		a.openEntriesInPreviewPane(t, paneID, files, true, insertIdx)
	}
}

func (a *App) splitPaneWithEntries(t *Tab, targetPaneID uint64, zone PreviewDropZone, entries []provider.Entry) {
	if t == nil || len(entries) == 0 || a.isGalleryActive(t) {
		return
	}
	a.ensureTabPreviewTree(t)
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane := t.PreviewRoot.findPane(targetPaneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	if len(pane.Tabs) == 0 || t.PreviewRoot.leafCount() >= maxPreviewPanes {
		if len(pane.Tabs) > 0 && t.PreviewRoot.leafCount() >= maxPreviewPanes {
			a.statusNote = a.t("note.preview_max_splits")
		}
		a.openEntriesInPreviewPane(t, pane.ID, entries, true, -1)
		return
	}

	hadHoriz := t.PreviewRoot.hasAxis(SplitHorizontal)
	newPane := &PreviewPane{ID: a.allocPreviewID()}
	for _, ent := range entries {
		if idx, existing := newPane.findTabByPath(ent.HostID, ent.Path); existing != nil {
			newPane.ActiveIdx = idx
			continue
		}
		pt := a.newPreviewTab(true)
		a.loadPreviewTabEntry(t, pt, ent)
		newPane.Tabs = append(newPane.Tabs, pt)
		newPane.ActiveIdx = len(newPane.Tabs) - 1
	}

	axis, before := dropZoneToSplit(zone)
	t.PreviewRoot = a.insertSplitNode(t.PreviewRoot, pane.ID, newPane, axis, before)
	t.ActivePreviewPaneID = newPane.ID
	if axis == SplitHorizontal && !hadHoriz {
		a.autoExpandPreviewWidthForHorizontalSplit(t)
	} else {
		a.syncTabAdaptivePreviewWidth(t, 0)
	}
}

func (a *App) splitPreviewTab(paneID, tabID uint64, axis SplitAxis) {
	a.markWindowInteracted()
	t := a.dirTabForPreviewPane(paneID)
	if t == nil {
		return
	}
	if a.isGalleryActive(t) {
		return
	}
	a.focusPaneForTab(t)
	t.ShowPreview = true
	a.showPreview = true
	a.ensureTabPreviewTree(t)
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		pane = a.activePreviewPaneFor(t)
	}
	if pane == nil {
		return
	}
	var src *PreviewTab
	if tabID != 0 {
		_, src = pane.findTabByID(tabID)
	} else {
		src = pane.activeTab()
	}
	if src == nil || src.Path == "" {
		return
	}
	if t.PreviewRoot.leafCount() >= maxPreviewPanes {
		a.statusNote = a.t("note.preview_max_splits")
		return
	}
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	ent := src.Plan.Entry
	if ent.Path == "" {
		ent.HostID = src.HostID
		ent.Path = src.Path
	}
	a.splitPaneWithEntries(t, pane.ID, zone, []provider.Entry{ent})
}

func (a *App) handleDropPreviewTab(payload PreviewTabDragPayload, dstPaneID uint64, zone PreviewDropZone, insertIdx int) {
	if payload.PaneID == 0 || payload.TabID == 0 {
		return
	}
	a.markWindowInteracted()
	t := a.dirTabForPreviewPane(dstPaneID)
	if t == nil {
		return
	}
	a.focusPaneForTab(t)
	a.ensureTabPreviewTree(t)
	srcPane := t.PreviewRoot.findPane(payload.PaneID)
	dstPane := t.PreviewRoot.findPane(dstPaneID)
	if srcPane == nil || dstPane == nil {
		return
	}
	srcIdx, tab := srcPane.findTabByID(payload.TabID)
	if tab == nil {
		return
	}

	isSplitZone := zone == DropZoneLeft || zone == DropZoneRight || zone == DropZoneTop || zone == DropZoneBottom
	if isSplitZone {
		if srcPane.ID == dstPane.ID && len(srcPane.Tabs) <= 1 {
			return
		}
		if len(dstPane.Tabs) == 0 {
			a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, -1)
			return
		}
		effLeaves := t.PreviewRoot.leafCount()
		willCollapseSrc := srcPane.ID != dstPane.ID && len(srcPane.Tabs) == 1
		if willCollapseSrc {
			effLeaves--
		}
		if effLeaves >= maxPreviewPanes {
			a.statusNote = a.t("note.preview_max_splits")
			a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, -1)
			return
		}

		hadHoriz := t.PreviewRoot.hasAxis(SplitHorizontal)
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if srcPane.ActiveIdx >= len(srcPane.Tabs) {
			srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
		}
		if willCollapseSrc {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
		}

		tab.Pinned = true
		newPane := &PreviewPane{
			ID:        a.allocPreviewID(),
			Tabs:      []*PreviewTab{tab},
			ActiveIdx: 0,
		}
		axis, before := dropZoneToSplit(zone)
		t.PreviewRoot = a.insertSplitNode(t.PreviewRoot, dstPane.ID, newPane, axis, before)
		t.ActivePreviewPaneID = newPane.ID
		if axis == SplitHorizontal && !hadHoriz {
			a.autoExpandPreviewWidthForHorizontalSplit(t)
		} else {
			a.syncTabAdaptivePreviewWidth(t, 0)
		}
		if tab.needsWebView() && a.win != nil {
			a.ensureTabWebView(tab)
		}
		return
	}

	a.movePreviewTabToPane(t, srcPane, srcIdx, dstPane, insertIdx)
}

func (a *App) movePreviewTabToPane(t *Tab, srcPane *PreviewPane, srcIdx int, dstPane *PreviewPane, insertIdx int) {
	if t == nil || srcPane == nil || dstPane == nil || srcIdx < 0 || srcIdx >= len(srcPane.Tabs) {
		return
	}
	tab := srcPane.Tabs[srcIdx]

	// Same pane reorder
	if srcPane.ID == dstPane.ID {
		if insertIdx < 0 || insertIdx > len(srcPane.Tabs) {
			insertIdx = len(srcPane.Tabs)
		}
		if insertIdx == srcIdx || insertIdx == srcIdx+1 {
			srcPane.ActiveIdx = srcIdx
			t.ActivePreviewPaneID = srcPane.ID
			return
		}
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if insertIdx > srcIdx {
			insertIdx--
		}
		if insertIdx < 0 {
			insertIdx = 0
		}
		if insertIdx > len(srcPane.Tabs) {
			insertIdx = len(srcPane.Tabs)
		}
		srcPane.Tabs = append(srcPane.Tabs, nil)
		copy(srcPane.Tabs[insertIdx+1:], srcPane.Tabs[insertIdx:])
		srcPane.Tabs[insertIdx] = tab
		srcPane.ActiveIdx = insertIdx
		t.ActivePreviewPaneID = srcPane.ID
		return
	}

	// Cross-pane move: same-pane dedup in dstPane.
	if dupIdx, dup := dstPane.findTabByPath(tab.HostID, tab.Path); dup != nil {
		if tab.Pinned {
			dup.Pinned = true
		}
		dstPane.ActiveIdx = dupIdx
		t.ActivePreviewPaneID = dstPane.ID
		tab.destroyWebView()
		srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
		if srcPane.ActiveIdx >= len(srcPane.Tabs) {
			srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
		}
		if len(srcPane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
		}
		if dup.needsWebView() && a.win != nil {
			a.ensureTabWebView(dup)
		}
		return
	}

	// Detach from srcPane and insert into dstPane.
	srcPane.Tabs = append(srcPane.Tabs[:srcIdx], srcPane.Tabs[srcIdx+1:]...)
	if srcPane.ActiveIdx >= len(srcPane.Tabs) {
		srcPane.ActiveIdx = max(0, len(srcPane.Tabs)-1)
	}
	tab.Pinned = true
	if insertIdx >= 0 && insertIdx <= len(dstPane.Tabs) {
		dstPane.Tabs = append(dstPane.Tabs, nil)
		copy(dstPane.Tabs[insertIdx+1:], dstPane.Tabs[insertIdx:])
		dstPane.Tabs[insertIdx] = tab
		dstPane.ActiveIdx = insertIdx
	} else {
		dstPane.Tabs = append(dstPane.Tabs, tab)
		dstPane.ActiveIdx = len(dstPane.Tabs) - 1
	}
	t.ActivePreviewPaneID = dstPane.ID
	if len(srcPane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
		t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, srcPane.ID)
	}
	if tab.needsWebView() && a.win != nil {
		a.ensureTabWebView(tab)
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) closePreviewTabIn(t *Tab, paneID, tabID uint64) {
	if t == nil || t.PreviewRoot == nil || a.isGalleryActive(t) {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	idx, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	a.markWindowInteracted()
	tab.destroyWebView()
	pane.Tabs = append(pane.Tabs[:idx], pane.Tabs[idx+1:]...)
	if pane.ActiveIdx >= len(pane.Tabs) {
		pane.ActiveIdx = max(0, len(pane.Tabs)-1)
	}
	if len(pane.Tabs) == 0 && t.PreviewRoot.leafCount() > 1 {
		t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, pane.ID)
		if t.ActivePreviewPaneID == pane.ID {
			if first := t.PreviewRoot.firstLeaf(); first != nil {
				t.ActivePreviewPaneID = first.ID
			}
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	if t.PreviewRoot.totalTabCount() == 0 {
		a.setTabPreviewOpen(t, false)
		return
	}
	if act := pane.activeTab(); act != nil && act.needsWebView() && a.win != nil {
		a.ensureTabWebView(act)
	}
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) closePreviewTab(paneID, tabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	_, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	if tab.Dirty {
		a.confirmDiscardDirtyPreviewTabs([]*PreviewTab{tab}, func() {
			a.closePreviewTabIn(t, paneID, tabID)
		})
		return
	}
	a.closePreviewTabIn(t, paneID, tabID)
}

func (a *App) closeActivePreviewTab() {
	t := a.curTab()
	if a.isGalleryActive(t) {
		return
	}
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return
	}
	act := pane.activeTab()
	if act == nil {
		return
	}
	a.closePreviewTab(pane.ID, act.ID)
}

func (a *App) closeOtherPreviewTabs(paneID, keepTabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	var others []*PreviewTab
	for _, pt := range pane.Tabs {
		if pt.ID != keepTabID {
			others = append(others, pt)
		}
	}
	a.confirmDiscardDirtyPreviewTabs(others, func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		a.markWindowInteracted()
		var kept []*PreviewTab
		for _, pt := range pane.Tabs {
			if pt.ID == keepTabID {
				kept = append(kept, pt)
			} else {
				pt.destroyWebView()
			}
		}
		pane.Tabs = kept
		pane.ActiveIdx = 0
	})
}

func (a *App) closePreviewTabsToRight(paneID, tabID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	idx, _ := pane.findTabByID(tabID)
	if idx < 0 || idx >= len(pane.Tabs)-1 {
		return
	}
	affected := append([]*PreviewTab(nil), pane.Tabs[idx+1:]...)
	a.confirmDiscardDirtyPreviewTabs(affected, func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		idx, _ := pane.findTabByID(tabID)
		if idx < 0 || idx >= len(pane.Tabs)-1 {
			return
		}
		a.markWindowInteracted()
		for _, pt := range pane.Tabs[idx+1:] {
			pt.destroyWebView()
		}
		pane.Tabs = pane.Tabs[:idx+1]
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = len(pane.Tabs) - 1
		}
	})
}

func (a *App) closeAllPreviewTabsInPane(paneID uint64) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	a.confirmDiscardDirtyPreviewTabs(append([]*PreviewTab(nil), pane.Tabs...), func() {
		t := a.dirTabForPreviewPane(paneID)
		if t == nil || t.PreviewRoot == nil {
			return
		}
		pane := t.PreviewRoot.findPane(paneID)
		if pane == nil {
			return
		}
		a.markWindowInteracted()
		for _, pt := range pane.Tabs {
			pt.destroyWebView()
		}
		pane.Tabs = nil
		pane.ActiveIdx = 0
		if t.PreviewRoot.leafCount() > 1 {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, pane.ID)
			if t.ActivePreviewPaneID == pane.ID {
				if first := t.PreviewRoot.firstLeaf(); first != nil {
					t.ActivePreviewPaneID = first.ID
				}
			}
		}
		if t.PreviewRoot.totalTabCount() == 0 {
			a.setTabPreviewOpen(t, false)
			return
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
	})
}

func (a *App) pinPreviewTab(paneID, tabID uint64, pinned bool) {
	t := a.dirTabForPreviewPane(paneID)
	if t == nil || t.PreviewRoot == nil {
		return
	}
	pane := t.PreviewRoot.findPane(paneID)
	if pane == nil {
		return
	}
	_, tab := pane.findTabByID(tabID)
	if tab == nil {
		return
	}
	a.markWindowInteracted()
	if !pinned {
		for _, other := range pane.Tabs {
			if other.ID != tab.ID && !other.Pinned {
				other.Pinned = true
			}
		}
	}
	tab.Pinned = pinned
}

func (a *App) setPreviewTabEditMode(pt *PreviewTab, enabled bool) {
	a.setPreviewTabEditModeOpts(pt, enabled, enabled)
}

func (a *App) setPreviewTabEditModeOpts(pt *PreviewTab, enabled, pin bool) {
	if pt == nil || !pt.Plan.Editable {
		return
	}
	if enabled && pt.EditBlockReason != "" {
		return
	}
	a.markWindowInteracted()
	pt.EditMode = enabled
	if enabled && pin {
		pt.Pinned = true
	}
	a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, enabled)
	if pt.WV != nil && !pt.WV.IsDestroyed() {
		flag := "false"
		if enabled {
			flag = "true"
		}
		_, _ = pt.WV.Page().Eval("window.sonarSetEditMode && window.sonarSetEditMode(" + flag + ")")
	}
}

func devModeDefaultEditPlugin(pluginID string) bool {
	switch pluginID {
	case "sonar.code", "sonar.json", "sonar.markdown":
		return true
	default:
		return false
	}
}

// maybeEnterDevModeDefaultEdit makes editable Code/JSON/Markdown previews
// start in edit mode while in Dev Mode, without pinning the tab yet.
func (a *App) maybeEnterDevModeDefaultEdit(dirTab *Tab, pt *PreviewTab) {
	if dirTab == nil || pt == nil || !a.isGitProjectMode(dirTab) || pt.ReadOnly {
		return
	}
	if !pt.Plan.Editable || pt.EditBlockReason != "" || !devModeDefaultEditPlugin(pt.Plan.PluginID) {
		return
	}
	a.setPreviewTabEditModeOpts(pt, true, false)
}

// syncPreviewTabsOnRename updates any open preview tab across all directory tabs referencing oldPath.
func (a *App) syncPreviewTabsOnRename(hostID provider.HostID, oldPath, newPath string) {
	cleanOld := filepath.Clean(oldPath)
	ent, hasNew := a.statEntryForPreview(hostID, newPath)
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.HostID == hostID && filepath.Clean(pt.Path) == cleanOld {
				if hasNew {
					a.loadPreviewTabEntry(dirTab, pt, ent)
				} else {
					pt.Path = filepath.Clean(newPath)
					pt.Plan.Entry.Path = pt.Path
					pt.Plan.Entry.Name = filepath.Base(newPath)
				}
			}
		})
	}
}

// syncPreviewTabsOnTrash closes open preview tabs across all directory tabs whose files were moved to Trash.
func (a *App) syncPreviewTabsOnTrash(hostID provider.HostID, trashedPaths []string) {
	if len(trashedPaths) == 0 {
		return
	}
	trashed := make(map[string]bool, len(trashedPaths))
	for _, p := range trashedPaths {
		trashed[cleanPathForHost(hostID, p)] = true
	}
	type tabRef struct {
		dirTab *Tab
		paneID uint64
		tabID  uint64
	}
	var toClose []tabRef
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(pp *PreviewPane, pt *PreviewTab) {
			if pt.HostID == hostID && trashed[cleanPathForHost(hostID, pt.Path)] {
				toClose = append(toClose, tabRef{dirTab: dirTab, paneID: pp.ID, tabID: pt.ID})
			}
		})
	}
	for _, ref := range toClose {
		a.closePreviewTabIn(ref.dirTab, ref.paneID, ref.tabID)
	}
}

func (a *App) autoExpandPreviewWidthForHorizontalSplit(t *Tab) {
	if t == nil {
		return
	}
	if !t.PreviewWidthManual {
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	if t.PreviewWidth >= 640 {
		return
	}
	avail := a.estimateDirPaneWidth(t)
	if avail <= 0 {
		avail = 1280
	}
	target := avail * 0.58
	if target < 640 {
		target = 640
	}
	_, mainMin := a.previewSplitBounds()
	maxAllowed := avail - mainMin
	if maxAllowed < mainMin {
		maxAllowed = mainMin
	}
	if target > maxAllowed {
		target = maxAllowed
	}
	if target > t.PreviewWidth {
		t.PreviewWidth = target
	}
}
