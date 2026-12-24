package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func (a *App) selectedEntries(t *Tab) []provider.Entry {
	if t == nil {
		return nil
	}
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 {
			return nil
		}
		if len(t.SelectedSet) > 0 {
			out := make([]provider.Entry, 0, len(t.SelectedSet))
			for _, r := range t.TreeRows {
				if r.Kind == TreeRowEntry && t.SelectedSet[r.Entry.Path] {
					out = append(out, r.Entry)
				}
			}
			if len(out) > 0 {
				return out
			}
		}
		if ent, ok := a.selectedEntry(t); ok {
			return []provider.Entry{ent}
		}
		return nil
	}
	if len(t.Filtered) == 0 {
		return nil
	}
	if len(t.SelectedSet) > 0 {
		out := make([]provider.Entry, 0, len(t.SelectedSet))
		for _, e := range t.Filtered {
			if t.SelectedSet[e.Path] {
				out = append(out, e)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if ent, ok := a.selectedEntry(t); ok {
		return []provider.Entry{ent}
	}
	return nil
}

func (a *App) handleRowClick(t *Tab, idx int, mods ui.Modifiers) {
	a.handleRowClickWithContext(nil, t, idx, mods)
}

func (a *App) handleRowClickWithContext(c *ui.Context, t *Tab, idx int, mods ui.Modifiers) {
	if t == nil {
		return
	}
	a.focusPaneForTab(t)
	// An explicit row interaction may switch preview away from the Changes tab.
	t.devChangesSelectionKey = ""
	if a.effectiveViewMode(t) == ViewTree {
		if idx < 0 || idx >= len(t.TreeRows) || t.TreeRows[idx].Kind != TreeRowEntry {
			return
		}
		a.markWindowInteracted()
		ent := t.TreeRows[idx].Entry
		switch {
		case mods&ui.Shift != 0:
			t.clearPendingAutoPreview()
			anchor := t.AnchorIdx
			if anchor < 0 {
				anchor = idx
				t.AnchorIdx = idx
			}
			lo, hi := anchor, idx
			if lo > hi {
				lo, hi = hi, lo
			}
			if lo < 0 {
				lo = 0
			}
			if hi >= len(t.TreeRows) {
				hi = len(t.TreeRows) - 1
			}
			t.SelectedSet = make(map[string]bool, hi-lo+1)
			for k := lo; k <= hi; k++ {
				if t.TreeRows[k].Kind == TreeRowEntry {
					t.SelectedSet[t.TreeRows[k].Entry.Path] = true
				}
			}
			t.SelectedIdx = idx
		case mods&(ui.Cmd|ui.Ctrl) != 0:
			t.clearPendingAutoPreview()
			if t.SelectedSet == nil {
				t.SelectedSet = make(map[string]bool)
				if prev, ok := a.selectedEntry(t); ok {
					t.SelectedSet[prev.Path] = true
				}
			}
			if t.SelectedSet[ent.Path] {
				delete(t.SelectedSet, ent.Path)
			} else {
				t.SelectedSet[ent.Path] = true
			}
			if len(t.SelectedSet) == 0 {
				t.deselectAll()
			} else {
				t.SelectedIdx = idx
				t.AnchorIdx = idx
			}
		default:
			t.clearSelection()
			t.SelectedIdx = idx
			t.AnchorIdx = idx
			if a.isColumnPreviewContainer(ent) {
				t.clearPendingAutoPreview()
				a.clearEphemeralPreviewForTab(t)
				return
			}
			if c != nil && t.AutoPreview && !t.ShowPreview {
				a.scheduleAutoPreviewExpand(c, t, ent)
				return
			}
			t.clearPendingAutoPreview()
			a.maybeAutoExpandPreviewForSelection(t)
		}
		a.syncPreviewForTab(t)
		return
	}

	if idx < 0 || idx >= len(t.Filtered) {
		return
	}
	a.markWindowInteracted()
	ent := t.Filtered[idx]
	switch {
	case mods&ui.Shift != 0:
		t.clearPendingAutoPreview()
		anchor := t.AnchorIdx
		if anchor < 0 {
			anchor = idx
			t.AnchorIdx = idx
		}
		lo, hi := anchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(t.Filtered) {
			hi = len(t.Filtered) - 1
		}
		t.SelectedSet = make(map[string]bool, hi-lo+1)
		for k := lo; k <= hi; k++ {
			t.SelectedSet[t.Filtered[k].Path] = true
		}
		t.SelectedIdx = idx
	case mods&(ui.Cmd|ui.Ctrl) != 0:
		t.clearPendingAutoPreview()
		if t.SelectedSet == nil {
			t.SelectedSet = make(map[string]bool)
			if prev, ok := a.selectedEntry(t); ok {
				t.SelectedSet[prev.Path] = true
			}
		}
		if t.SelectedSet[ent.Path] {
			delete(t.SelectedSet, ent.Path)
		} else {
			t.SelectedSet[ent.Path] = true
		}
		if len(t.SelectedSet) == 0 {
			t.deselectAll()
		} else {
			t.SelectedIdx = idx
			t.AnchorIdx = idx
		}
	default:
		t.clearSelection()
		t.SelectedIdx = idx
		t.AnchorIdx = idx
		if a.isGalleryActive(t) {
			t.clearPendingAutoPreview()
		} else {
			if a.isColumnPreviewContainer(ent) {
				a.clearEphemeralPreviewForTab(t)
				if a.canMultiColumnInTab(t) {
					if t.MultiCol.Active {
						t.clearPendingAutoPreview()
						a.openMultiColumnForEntry(t, ent)
					} else if c != nil && t.AutoPreview {
						a.scheduleAutoPreviewExpand(c, t, ent)
					} else if c == nil && t.AutoPreview {
						t.clearPendingAutoPreview()
						a.openMultiColumnForEntry(t, ent)
					} else {
						t.clearPendingAutoPreview()
					}
				} else {
					t.clearPendingAutoPreview()
				}
				return
			}
			if t.MultiCol.Active {
				a.closeMultiColumn(t)
			}
			if c != nil && t.AutoPreview && !t.ShowPreview {
				a.scheduleAutoPreviewExpand(c, t, ent)
				return
			}
			t.clearPendingAutoPreview()
			a.maybeAutoExpandPreviewForSelection(t)
		}
	}
	a.syncPreviewForTab(t)
}

func (a *App) selectAllInTab(t *Tab) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	if a.effectiveViewMode(t) == ViewTree {
		n := t.visibleTreeEntryCount()
		if n == 0 {
			return
		}
		a.markWindowInteracted()
		t.SelectedSet = make(map[string]bool, n)
		for _, r := range t.TreeRows {
			if r.Kind == TreeRowEntry {
				t.SelectedSet[r.Entry.Path] = true
			}
		}
		a.statusNote = a.tf("note.selected_all", n)
		return
	}
	if len(t.Filtered) == 0 {
		return
	}
	a.markWindowInteracted()
	t.SelectedSet = make(map[string]bool, len(t.Filtered))
	for _, e := range t.Filtered {
		t.SelectedSet[e.Path] = true
	}
	a.statusNote = a.tf("note.selected_all", len(t.Filtered))
}

func (a *App) extendSelectionByDelta(t *Tab, delta int) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	if a.effectiveViewMode(t) == ViewTree {
		if len(t.TreeRows) == 0 {
			return
		}
		next, ok := a.nextSelectableTreeIdx(t, t.SelectedIdx, delta)
		if !ok {
			return
		}
		a.markWindowInteracted()
		if len(t.SelectedSet) == 0 {
			if t.SelectedIdx >= 0 {
				t.AnchorIdx = t.SelectedIdx
			} else {
				t.AnchorIdx = next
			}
		}
		lo, hi := t.AnchorIdx, next
		if lo > hi {
			lo, hi = hi, lo
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(t.TreeRows) {
			hi = len(t.TreeRows) - 1
		}
		t.SelectedSet = make(map[string]bool, hi-lo+1)
		for k := lo; k <= hi; k++ {
			if t.TreeRows[k].Kind == TreeRowEntry {
				t.SelectedSet[t.TreeRows[k].Entry.Path] = true
			}
		}
		t.SelectedIdx = next
		t.TreeState.ScrollIntoView(next)
		a.syncPreview()
		return
	}
	if len(t.Filtered) == 0 {
		return
	}
	a.markWindowInteracted()
	var next int
	if t.SelectedIdx < 0 {
		if delta > 0 {
			next = 0
		} else {
			next = len(t.Filtered) - 1
		}
	} else {
		next = t.SelectedIdx + delta
		if next < 0 {
			next = 0
		}
		if next >= len(t.Filtered) {
			next = len(t.Filtered) - 1
		}
	}
	if len(t.SelectedSet) == 0 {
		if t.SelectedIdx >= 0 {
			t.AnchorIdx = t.SelectedIdx
		} else {
			t.AnchorIdx = next
		}
	}
	lo, hi := t.AnchorIdx, next
	if lo > hi {
		lo, hi = hi, lo
	}
	t.SelectedSet = make(map[string]bool, hi-lo+1)
	for k := lo; k <= hi; k++ {
		t.SelectedSet[t.Filtered[k].Path] = true
	}
	t.SelectedIdx = next
	t.ListState.ScrollIntoView(next)
	t.GridState.ScrollIntoView(next)
	if a.isGalleryActive(t) {
		a.ensureGallerySelectionVisible(t, a.win != nil)
	}
	a.syncPreview()
}

func (a *App) dragPayloadFor(t *Tab, ent provider.Entry, idx int) DragPayload {
	copyOnly := t != nil && t.appResourceView()
	if t.isPathSelected(ent.Path, idx) && len(t.SelectedSet) > 1 {
		ents := a.selectedEntries(t)
		paths := make([]string, 0, len(ents))
		for _, e := range ents {
			path, _ := a.appResourceEffectiveExportPath(t, e)
			paths = append(paths, path)
		}
		return DragPayload{HostID: ent.HostID, Paths: paths, CopyOnly: copyOnly}
	}
	path, _ := a.appResourceEffectiveExportPath(t, ent)
	return DragPayload{HostID: ent.HostID, Paths: []string{path}, IsDir: ent.IsDir && !a.isLocalMacApp(ent), CopyOnly: copyOnly}
}

// handleDropToDir moves (same-host, single undoable batch with conflict resolution) or transfers (cross-host) dragged items into dstDir.
func (a *App) handleDropToDir(payload DragPayload, dstHost provider.HostID, dstDir string) {
	if len(payload.Paths) == 0 || dstDir == "" {
		return
	}
	if a.isReadOnlyPathForHost(dstHost, dstDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if payload.HostID == dstHost {
		if isS3Host(dstHost) || a.isAndroidShare(dstHost) {
			return
		}
		if payload.CopyOnly && dstHost == provider.LocalHostID {
			a.copyLocalPathsToDir(payload.Paths, dstDir)
			return
		}
		a.initiateSameHostMove(dstHost, payload.Paths, dstDir)
		return
	}
	// All cross-host transfers (Local <-> SSH/Connect/S3/Android Share, and Remote A <-> Remote B)
	// go through the unified async resumable transfer engine.
	cleanDst := dstDir
	if !isS3Host(dstHost) {
		cleanDst = cleanPathForHost(dstHost, dstDir)
	}
	a.initiateTransfer(payload.HostID, dstHost, payload.Paths, cleanDst, nil)
}

// handleExternalOSDrop imports files dropped from the OS (Finder / Desktop) into the active directory.
func (a *App) handleExternalOSDrop(t *Tab, externalPaths []string) {
	if t == nil || t.CategoryID != "" || len(externalPaths) == 0 {
		return
	}
	a.handleExternalOSDropToDir(t.HostID, t.Dir, externalPaths)
}

// handleExternalOSDropToDir imports OS-dropped local files/folders into a specific host & directory.
func (a *App) handleExternalOSDropToDir(dstHost provider.HostID, dstDir string, externalPaths []string) {
	if dstDir == "" || len(externalPaths) == 0 {
		return
	}
	if a.isReadOnlyPathForHost(dstHost, dstDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if dstHost != provider.LocalHostID {
		cleanDst := dstDir
		if !isS3Host(dstHost) {
			cleanDst = cleanPathForHost(dstHost, dstDir)
		}
		a.initiateTransfer(provider.LocalHostID, dstHost, externalPaths, cleanDst, nil)
		return
	}
	a.markWindowInteracted()
	a.importExternalOSDropToLocal(dstDir, externalPaths)
}

func (a *App) handleDirBlankClick(t *Tab) {
	if t == nil {
		return
	}
	t.clearPendingAutoPreview()
	a.focusPaneForTab(t)
	t.deselectAll()
	if a.isGalleryActive(t) {
		a.syncPreviewForTab(t)
		return
	}
	a.closeMultiColumn(t)
	if t.ShowPreview {
		a.setTabPreviewOpen(t, false)
	}
}
