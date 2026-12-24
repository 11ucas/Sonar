package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/transfer"
)

func (a *App) copySelectedToClipboard(t *Tab, cut bool) {
	a.copyEntriesToClipboard(t, a.selectedEntries(t), cut)
}

func (a *App) copyEntriesToClipboard(t *Tab, ents []provider.Entry, cut bool) {
	if t != nil && isS3Host(t.HostID) {
		return
	}
	if cut && t != nil && t.readOnlyVirtualView() {
		return
	}
	if len(ents) == 0 {
		return
	}
	if cut {
		filtered := make([]provider.Entry, 0, len(ents))
		blockedContainer := false
		for _, e := range ents {
			if a.isProtectedICloudAppContainer(e) {
				blockedContainer = true
				continue
			}
			filtered = append(filtered, e)
		}
		if len(filtered) == 0 {
			if blockedContainer {
				a.statusNote = a.t("icloud.note_container_protected")
			}
			return
		}
		ents = filtered
	} else {
		for _, e := range ents {
			if a.isLegacyICloudStubEntry(e) {
				a.openICloudStubGuardModal(t, e, "copy")
				return
			}
		}
	}
	a.markWindowInteracted()
	if t != nil && t.spaceView() {
		a.copySpaceItemsToClipboard(a.spaceItemsForEntries(t, ents), cut)
		return
	}
	items := make([]fileops.ClipboardItem, 0, len(ents))
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		exportPath, exportName := a.appResourceEffectiveExportPath(t, e)
		name := exportName
		if name == "" {
			name = spaceBaseName(exportPath)
		}
		items = append(items, fileops.ClipboardItem{HostID: e.HostID, Path: exportPath, Name: name, IsDir: e.IsDir})
		paths = append(paths, exportPath)
	}
	cb := a.ensureClipboard()
	a.setClipboardEntries(cb, items, cut)
	if cut {
		if len(paths) == 1 {
			a.statusNote = a.tf("note.cut_one", ents[0].Name)
		} else {
			a.statusNote = a.tf("note.cut_many", len(paths))
		}
	} else {
		if len(paths) == 1 {
			a.statusNote = a.tf("note.copied_one", ents[0].Name)
		} else {
			a.statusNote = a.tf("note.copied_many", len(paths))
		}
	}
}

func (a *App) pasteClipboard(t *Tab) {
	a.pasteClipboardInDir(t, a.targetDirForAction(t, true))
}

func (a *App) pasteClipboardInDir(t *Tab, targetDir string) {
	if t == nil || t.CategoryID != "" {
		return
	}
	items, isCut, fromSystem := a.clipboardPasteSource()
	if len(items) == 0 {
		return
	}
	if isS3Host(t.HostID) {
		if fromSystem {
			a.showSystemClipboardLocalOnlyNotice()
		}
		return
	}
	if fromSystem && t.HostID != provider.LocalHostID {
		a.showSystemClipboardLocalOnlyNotice()
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	a.markWindowInteracted()
	filtered := make([]fileops.ClipboardItem, 0, len(items))
	for _, it := range items {
		if isCut && it.HostID == provider.LocalHostID && a.isProtectedICloudAppContainerPath(it.Path) {
			a.statusNote = a.t("icloud.note_container_protected")
			continue
		}
		if !isCut && a.isLegacyICloudStubPath(it.HostID, it.Path) {
			a.statusNote = a.t("icloud.note_download_before_action")
			return
		}
		filtered = append(filtered, it)
	}
	if len(filtered) == 0 {
		return
	}
	reqs := make([]localConflictRequest, 0, len(filtered))
	for _, it := range filtered {
		name := baseNameOrPath(it.Name, it.Path)
		reqs = append(reqs, localConflictRequest{
			Src:      it.Path,
			Dst:      joinPathForHost(t.HostID, targetDir, name),
			Name:     name,
			SrcIsDir: it.IsDir,
		})
	}
	localSameHost := t.HostID == provider.LocalHostID && allLocalItems(filtered)
	a.resolveLocalConflictPlan(t.HostID, targetDir, "paste", reqs, func(pairs []fileops.MovePair, skipped int) {
		if localSameHost {
			a.pasteLocalPlan(t, targetDir, isCut, fromSystem, filtered, pairs, skipped)
			return
		}
		a.pasteCrossHostPlan(t, targetDir, isCut, fromSystem, filtered, pairs, skipped)
	})
}

// pasteCrossHostPlan runs non-local/cross-host pastes off the UI thread using
// SpaceOps with per-item policies derived from the unified conflict dialog.
func (a *App) pasteCrossHostPlan(t *Tab, targetDir string, isCut, fromSystem bool, filtered []fileops.ClipboardItem, pairs []fileops.MovePair, skipped int) {
	if len(pairs) == 0 {
		if skipped > 0 {
			a.statusNote = a.tf("note.move_skipped_only", skipped)
		}
		return
	}
	opsItems := make([]spacepkg.Item, 0, len(filtered))
	for _, it := range filtered {
		opsItems = append(opsItems, spacepkg.Item{
			ID: it.SpaceID, HostID: it.HostID, Path: it.Path, Name: it.Name, IsDir: it.IsDir, Kind: spacepkg.KindRef,
		})
	}
	policies := policiesFromResolved(opsItems, pairs, t.HostID, targetDir)
	cb := a.clipboard
	if cb == nil && a.eng != nil {
		cb = a.eng.Clipboard
	}
	go func() {
		if a.eng == nil || a.eng.SpaceOps == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		var (
			res spacepkg.BatchResult
			err error
		)
		if isCut {
			res, err = a.eng.SpaceOps.MoveItemsWithPolicies(ctx, opsItems, t.HostID, targetDir, transfer.ConflictRename, policies)
		} else {
			res, err = a.eng.SpaceOps.CopyItemsWithPolicies(ctx, opsItems, t.HostID, targetDir, transfer.ConflictRename, policies)
		}
		a.runOnUI(func() {
			if err != nil {
				a.statusNote = a.tf("note.paste_failed", err.Error())
				return
			}
			if res.FailedCount() > 0 {
				for _, r := range res.Items {
					if r.Status == "failed" {
						a.statusNote = a.tf("note.paste_failed", r.Error)
						break
					}
				}
			} else {
				pasted := res.CompletedCount()
				srcHost := filtered[0].HostID
				allSameSource := true
				for _, it := range filtered[1:] {
					if it.HostID != srcHost {
						allSameSource = false
						break
					}
				}
				if allSameSource && srcHost != t.HostID {
					a.statusNote = a.crossHostTransferNote(srcHost, t.HostID, a.tf("note.transferred_host", pasted, t.HostID))
				} else if isCut {
					a.statusNote = a.tf("note.moved_items", pasted)
				} else {
					a.statusNote = a.tf("note.pasted_items", pasted)
				}
			}
			if isCut && res.FailedCount() == 0 {
				if cb != nil {
					cb.Clear()
				}
				a.clearSystemClipboardAfterCut(fromSystem, filtered)
			}
			if a.effectiveViewMode(t) == ViewTree && cleanPathForHost(t.HostID, targetDir) != cleanPathForHost(t.HostID, t.Dir) {
				t.ensureTreeMaps()
				t.TreeExpanded[cleanPathForHost(t.HostID, targetDir)] = true
			}
			a.reloadVisibleTabs()
			a.refreshSpaceTabsNow()
		})
	}()
}

func (a *App) trashSelected(t *Tab) {
	a.trashEntries(t, a.selectedEntries(t))
}

func (a *App) trashEntries(t *Tab, ents []provider.Entry) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if len(ents) == 0 {
		return
	}
	if p, ok := a.s3Provider(ents[0].HostID); ok {
		a.startS3Delete(p, ents)
		return
	}

	if a.isAndroidShare(ents[0].HostID) {
		if len(ents) != 1 || ents[0].IsDir {
			a.statusNote = a.t("android.single_file")
			return
		}
		a.deleteAndroidFile(t, ents[0])
		return
	}
	if ents[0].HostID == provider.LocalHostID && a.isTrashEntry(ents[0]) {
		a.requestDeleteImmediately(t, ents)
		return
	}

	// Protect top-level aggregated iCloud App container directories from deletion.
	deletable := make([]provider.Entry, 0, len(ents))
	blockedContainer := false
	hasICloud := false
	for _, e := range ents {
		if a.isProtectedICloudAppContainer(e) {
			blockedContainer = true
			continue
		}
		if e.HostID == provider.LocalHostID && a.isICloudPath(e.Path) {
			hasICloud = true
		}
		deletable = append(deletable, e)
	}
	if len(deletable) == 0 {
		if blockedContainer {
			a.statusNote = a.t("icloud.note_container_protected")
		}
		return
	}
	if hasICloud {
		a.requestICloudDelete(t, deletable)
		return
	}
	a.executeTrashEntries(t, deletable)
}

func (a *App) executeTrashEntries(t *Tab, ents []provider.Entry) {
	if len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	paths := make([]string, 0, len(ents))
	for _, e := range ents {
		paths = append(paths, e.Path)
	}
	n, err := a.eng.FileOps.BatchTrash(context.Background(), ents[0].HostID, paths)
	if err != nil {
		a.statusNote = a.trashFailureNote(err)
		return
	}
	t.clearSelection()
	if ents[0].HostID == provider.LocalHostID && a.eng.Store != nil {
		for _, p := range paths {
			_ = a.eng.Store.DeleteRecentOpen(context.Background(), string(ents[0].HostID), p)
		}
	}
	a.syncPreviewTabsOnTrash(ents[0].HostID, paths)
	if n == 1 {
		a.statusNote = a.tf("note.trashed_one", ents[0].Name)
	} else {
		a.statusNote = a.tf("note.trashed_many", n)
	}
	if t != nil && t.trashView() {
		a.trashNotice = a.statusNote
	}
	if ents[0].HostID == provider.LocalHostID && (a.effectivePlatform() == "darwin" || a.effectivePlatform() == "linux") {
		a.macTrashHasItems = detectTrashHasItems(a.trashDir())
	}
	a.reloadVisibleTabs()
	a.refreshMultiColumnDirs(t)
}

func (a *App) canCompressEntries(ents []provider.Entry) bool {
	if len(ents) == 0 || a.eng == nil || a.eng.Registry == nil || a.eng.FileOps == nil {
		return false
	}
	hostID := ents[0].HostID
	if hostID == "" || isS3Host(hostID) || a.isAndroidShare(hostID) {
		return false
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok || !p.Capabilities().Writable {
		return false
	}
	for _, e := range ents {
		if e.HostID != hostID || e.Path == "" {
			return false
		}
	}
	return true
}

func (a *App) compressDestinationDir(t *Tab, ents []provider.Entry) string {
	hostID := ents[0].HostID
	firstParent := dirPathForHost(hostID, ents[0].Path)
	sameParent := firstParent != ""
	for _, e := range ents[1:] {
		if dirPathForHost(hostID, e.Path) != firstParent {
			sameParent = false
			break
		}
	}
	if sameParent {
		return firstParent
	}
	if t != nil && t.CategoryID == "" && t.Dir != "" {
		return t.Dir
	}
	return firstParent
}

func (a *App) compressEntries(t *Tab, ents []provider.Entry, format fileops.ArchiveFormat) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if !a.canCompressEntries(ents) {
		return
	}
	spec, ok := fileops.ArchiveFormatSpec(format)
	if !ok {
		return
	}
	for _, e := range ents {
		if a.isProtectedICloudAppContainer(e) {
			a.statusNote = a.t("icloud.note_container_protected")
			return
		}
		if a.isLegacyICloudStubEntry(e) || e.IsCloudOnly() {
			a.statusNote = a.t("icloud.note_download_before_action")
			return
		}
	}
	destDir := a.compressDestinationDir(t, ents)
	if destDir == "" {
		return
	}
	hostID := ents[0].HostID
	srcPaths := make([]string, 0, len(ents))
	for _, e := range ents {
		srcPaths = append(srcPaths, e.Path)
	}
	stem := fileops.ArchiveStemForEntries(ents, a.t("menu.compress_archive_name"))
	a.markWindowInteracted()
	a.statusNote = a.tf("note.compressing", stem+spec.Ext)

	run := func() {
		outPath, err := a.eng.FileOps.CompressToDir(context.Background(), hostID, srcPaths, destDir, stem, format)
		finish := func() {
			if err != nil {
				a.statusNote = a.tf("note.compress_failed", err.Error())
				return
			}
			a.statusNote = a.tf("note.compressed", basePathForHost(hostID, outPath))
			a.reloadVisibleTabs()
			a.refreshMultiColumnDirs(t)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func uniqueTargetPath(dir, name string) string {
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); os.IsNotExist(err) {
		return dst
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		cand := filepath.Join(dir, stem+suffix+ext)
		if _, err := os.Stat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext))
}
