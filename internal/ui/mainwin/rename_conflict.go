package mainwin

import (
	"context"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
)

func (a *App) resolveRenameConflict(t *Tab, ent provider.Entry, name, newPath string, dstIsDir bool) {
	entryCopy := ent
	tab := t
	conflicts := []moveConflictItem{{
		Src:      ent.Path,
		Dst:      newPath,
		Name:     name,
		SrcIsDir: ent.IsDir,
		DstIsDir: dstIsDir,
	}}
	used := map[string]bool{}
	a.markWindowInteracted()
	a.moveConflict = &moveConflictState{
		HostID:    ent.HostID,
		DstDir:    dirPathForHost(ent.HostID, ent.Path),
		Conflicts: conflicts,
		UsedDsts:  used,
		Action:    "rename",
		OnResolved: func(pairs []fileops.MovePair, skipped int) {
			if len(pairs) == 0 {
				return
			}
			pair := pairs[0]
			ctx := context.Background()
			label := "Rename " + name
			if _, err := a.eng.FileOps.BatchMove(ctx, entryCopy.HostID, []fileops.MovePair{pair}, label); err != nil {
				a.statusNote = a.tf("note.rename_failed", err.Error())
				return
			}
			if cleanPathForHost(entryCopy.HostID, pair.Dst) != cleanPathForHost(entryCopy.HostID, entryCopy.Path) {
				a.applyRenameSuccess(tab, entryCopy, pair.Dst)
				a.reloadVisibleTabs()
				if tab != nil && a.isGalleryActive(tab) && a.selectPathInTab(tab, pair.Dst) {
					a.ensureGallerySelectionVisible(tab, false)
					a.syncPreviewForTab(tab)
				}
				if tab != nil {
					a.refreshMultiColumnDirs(tab)
				}
			}
		},
	}
	a.moveConflictOpen = true
}
