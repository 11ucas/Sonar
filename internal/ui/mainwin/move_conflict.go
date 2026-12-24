package mainwin

import (
	"context"
	"os"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type moveConflictChoice int

const (
	conflictOverwrite moveConflictChoice = iota
	conflictRename
	conflictSkip
)

type moveConflictItem struct {
	Src      string
	Dst      string
	Name     string
	SrcIsDir bool
	DstIsDir bool
}

type moveConflictState struct {
	HostID     provider.HostID
	DstDir     string
	ReadyPairs []fileops.MovePair
	Conflicts  []moveConflictItem
	Cursor     int
	ApplyAll   bool
	Skipped    int
	UsedDsts   map[string]bool
	// Action labels the operation using this dialog (move/copy/import/rename).
	Action string
	// OnResolved, when non-nil, receives the resolved batch instead of the
	// default same-host move executor. Used by paste/import/rename flows.
	OnResolved func(pairs []fileops.MovePair, skipped int)
}

// initiateSameHostMove plans a same-host move into dstDir. If there are no name
// conflicts, it executes immediately; otherwise it opens the conflict dialog.
func (a *App) initiateSameHostMove(hostID provider.HostID, rawPaths []string, dstDir string) {
	movable := a.filterMovablePaths(hostID, rawPaths, dstDir)
	if len(movable) == 0 {
		return
	}
	a.markWindowInteracted()
	cleanDst := cleanPathForHost(hostID, dstDir)
	ctx := context.Background()
	prov, hasProv := a.eng.Registry.Get(hostID)

	usedDsts := make(map[string]bool, len(movable))
	ready := make([]fileops.MovePair, 0, len(movable))
	var conflicts []moveConflictItem

	for _, src := range movable {
		base := basePathForHost(hostID, src)
		desiredDst := joinPathForHost(hostID, cleanDst, base)

		dstExists := usedDsts[desiredDst]
		dstIsDir := false
		if !dstExists && hasProv {
			if st, err := prov.Stat(ctx, desiredDst); err == nil {
				dstExists = true
				dstIsDir = st.IsDir
			}
		} else if !dstExists && hostID == provider.LocalHostID {
			if fi, err := os.Stat(desiredDst); err == nil {
				dstExists = true
				dstIsDir = fi.IsDir()
			}
		}

		if !dstExists {
			usedDsts[desiredDst] = true
			ready = append(ready, fileops.MovePair{Src: src, Dst: desiredDst})
			continue
		}

		srcIsDir := false
		if hasProv {
			if st, err := prov.Stat(ctx, src); err == nil {
				srcIsDir = st.IsDir
			}
		} else if hostID == provider.LocalHostID {
			if fi, err := os.Stat(src); err == nil {
				srcIsDir = fi.IsDir()
			}
		}
		conflicts = append(conflicts, moveConflictItem{
			Src:      src,
			Dst:      desiredDst,
			Name:     base,
			SrcIsDir: srcIsDir,
			DstIsDir: dstIsDir,
		})
	}

	if len(conflicts) == 0 {
		a.executePreparedMove(hostID, cleanDst, ready, 0)
		return
	}

	a.moveConflict = &moveConflictState{
		HostID:     hostID,
		DstDir:     cleanDst,
		ReadyPairs: ready,
		Conflicts:  conflicts,
		Cursor:     0,
		ApplyAll:   false,
		Skipped:    0,
		UsedDsts:   usedDsts,
	}
	a.moveConflictOpen = true
}

func (a *App) cancelMoveConflict() {
	a.moveConflict = nil
	a.moveConflictOpen = false
}

func (a *App) applyMoveConflictChoice(choice moveConflictChoice) {
	st := a.moveConflict
	if st == nil || st.Cursor >= len(st.Conflicts) {
		a.cancelMoveConflict()
		return
	}
	ctx := context.Background()
	for st.Cursor < len(st.Conflicts) {
		item := st.Conflicts[st.Cursor]
		switch choice {
		case conflictOverwrite:
			st.UsedDsts[item.Dst] = true
			st.ReadyPairs = append(st.ReadyPairs, fileops.MovePair{
				Src:       item.Src,
				Dst:       item.Dst,
				Overwrite: true,
			})
		case conflictRename:
			uniqueDst := a.uniqueTargetPathForHost(ctx, st.HostID, st.DstDir, item.Name, item.SrcIsDir, st.UsedDsts)
			st.UsedDsts[uniqueDst] = true
			st.ReadyPairs = append(st.ReadyPairs, fileops.MovePair{
				Src: item.Src,
				Dst: uniqueDst,
			})
		case conflictSkip:
			st.Skipped++
		}
		st.Cursor++
		if !st.ApplyAll {
			break
		}
	}

	if st.Cursor >= len(st.Conflicts) {
		hostID := st.HostID
		dstDir := st.DstDir
		pairs := st.ReadyPairs
		skipped := st.Skipped
		onResolved := st.OnResolved
		a.cancelMoveConflict()
		if onResolved != nil {
			onResolved(pairs, skipped)
			return
		}
		a.executePreparedMove(hostID, dstDir, pairs, skipped)
	}
}

func (a *App) executePreparedMove(hostID provider.HostID, cleanDst string, pairs []fileops.MovePair, skipped int) {
	if len(pairs) == 0 {
		if skipped > 0 {
			a.statusNote = a.tf("note.move_skipped_only", skipped)
		}
		return
	}
	dstLabel := basePathForHost(hostID, cleanDst)
	lbl := a.tf("note.drop_move_label", len(pairs), dstLabel)
	if hostID == provider.LocalHostID && a.eng != nil && a.eng.FileOps != nil {
		pairsCopy := append([]fileops.MovePair(nil), pairs...)
		if _, err := a.startLocalJob(fileops.JobMove, hostID, pairsCopy, lbl, func(jv fileops.JobView) {
			a.finishPreparedMove(jv, hostID, cleanDst, pairsCopy, skipped)
		}); err != nil {
			a.statusNote = a.tf("note.drop_move_failed", err.Error())
		}
		return
	}
	ctx := context.Background()
	moved, err := a.eng.FileOps.BatchMove(ctx, hostID, pairs, lbl)
	if err != nil {
		a.statusNote = a.tf("note.drop_move_failed", err.Error())
		return
	}

	touchedDirs := make(map[string]bool, len(pairs)+1)
	touchedDirs[cleanDst] = true
	wsChanged := 0
	for _, pair := range pairs {
		if hostID == provider.LocalHostID && a.eng.Store != nil {
			_ = a.eng.Store.RenameRecentOpen(ctx, string(hostID), pair.Src, pair.Dst)
		}
		touchedDirs[dirPathForHost(hostID, pair.Src)] = true
		a.syncPreviewTabsOnRename(hostID, pair.Src, pair.Dst)
		wsChanged += a.rewriteWorkspaceMemberPaths(hostID, pair.Src, pair.Dst)
	}

	if cur := a.curTab(); cur != nil {
		cur.clearSelection()
	}
	if skipped > 0 {
		a.statusNote = a.tf("note.drop_moved_skipped", moved, dstLabel, skipped)
	} else {
		a.statusNote = a.tf("note.drop_moved", moved, dstLabel)
	}
	if wsChanged > 0 {
		a.statusNote = a.t("note.workspace_path_updated")
	}
	a.reloadAffectedTabs(hostID, touchedDirs)
}

func (a *App) finishPreparedMove(jv fileops.JobView, hostID provider.HostID, cleanDst string, pairs []fileops.MovePair, skipped int) {
	ctx := context.Background()
	dstLabel := basePathForHost(hostID, cleanDst)
	completed := make([]fileops.MovePair, 0, len(pairs))
	failed := 0
	for i, it := range jv.Items {
		if i >= len(pairs) {
			break
		}
		switch it.Status {
		case fileops.JobItemCompleted:
			completed = append(completed, pairs[i])
		case fileops.JobItemFailed:
			failed++
		}
	}
	touchedDirs := make(map[string]bool, len(completed)+1)
	touchedDirs[cleanDst] = true
	wsChanged := 0
	for _, pair := range completed {
		if hostID == provider.LocalHostID && a.eng.Store != nil {
			_ = a.eng.Store.RenameRecentOpen(ctx, string(hostID), pair.Src, pair.Dst)
		}
		touchedDirs[dirPathForHost(hostID, pair.Src)] = true
		a.syncPreviewTabsOnRename(hostID, pair.Src, pair.Dst)
		wsChanged += a.rewriteWorkspaceMemberPaths(hostID, pair.Src, pair.Dst)
	}
	if len(completed) > 0 {
		if cur := a.curTab(); cur != nil {
			cur.clearSelection()
		}
	}
	moved := len(completed)
	switch {
	case jv.Status == fileops.JobCanceled && moved == 0 && failed == 0:
		a.statusNote = a.t("note.local_canceled")
	case failed > 0 && moved > 0:
		a.statusNote = a.tf("note.local_partial", moved, failed)
	case failed > 0:
		errMsg := jv.ErrorMsg
		if errMsg == "" {
			errMsg = a.tf("note.local_partial", moved, failed)
		}
		a.statusNote = a.tf("note.drop_move_failed", errMsg)
	case skipped > 0:
		a.statusNote = a.tf("note.drop_moved_skipped", moved, dstLabel, skipped)
	default:
		a.statusNote = a.tf("note.drop_moved", moved, dstLabel)
	}
	if wsChanged > 0 {
		a.statusNote = a.t("note.workspace_path_updated")
	}
	a.reloadAffectedTabs(hostID, touchedDirs)
}

// reloadAffectedTabs refreshes the active tab plus any other open tabs on hostID
// whose directory, expanded tree folder, or category view may have changed.
func (a *App) reloadAffectedTabs(hostID provider.HostID, touchedDirs map[string]bool) {
	cur := a.curTab()
	if cur != nil {
		a.refreshTabPreserveSelection(cur)
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab == cur {
			continue
		}
		if tab.CategoryID != "" {
			if hostID == "" || tab.HostID == hostID {
				a.refreshTabPreserveSelection(tab)
			}
			continue
		}
		if hostID != "" && tab.HostID != hostID {
			continue
		}
		if touchedDirs == nil {
			a.refreshTabPreserveSelection(tab)
			continue
		}
		tabDir := cleanPathForHost(tab.HostID, tab.Dir)
		affected := touchedDirs[tabDir]
		if !affected && len(tab.TreeExpanded) > 0 {
			for expDir := range tab.TreeExpanded {
				if touchedDirs[cleanPathForHost(tab.HostID, expDir)] {
					affected = true
					break
				}
			}
		}
		if affected {
			a.refreshTabPreserveSelection(tab)
		}
	}
}

func (a *App) reloadAllOpenTabs() {
	a.reloadAffectedTabs("", nil)
}

func (a *App) viewMoveConflictDialog(c *ui.Context) {
	st := a.moveConflict
	if st == nil || st.Cursor >= len(st.Conflicts) {
		return
	}
	p := a.palette
	item := st.Conflicts[st.Cursor]
	total := len(st.Conflicts)
	remaining := total - st.Cursor
	dstDisplay := a.compactDisplayPath(st.HostID, st.DstDir)
	noteKey := "dialog.conflict_file_note"
	if item.DstIsDir || item.SrcIsDir {
		noteKey = "dialog.conflict_folder_note"
	}

	ui.Column(c).Width(460).Padding(18).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("dialog.conflict_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			if total > 1 {
				ui.Text(c, a.tf("dialog.conflict_remaining", st.Cursor+1, total)).FontSize(11.5).TextColor(p.TextMuted)
			}
		})

		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, a.tf("dialog.conflict_message", item.Name, dstDisplay)).FontSize(13).TextColor(p.TextPrimary)
			ui.Text(c, a.t(noteKey)).FontSize(11.5).TextColor(p.TextMuted)
		})

		if remaining > 1 {
			chkRow := ui.Row(c.Key("conflict:apply-all")).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
				box := ui.Box(c).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				if st.ApplyAll {
					box.Background(p.TextPrimary).Children(func() {
						ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(p.BgCanvas)
					})
				} else {
					box.Border(1, p.BorderStrong)
				}
				ui.Text(c, a.t("dialog.conflict_apply_all")).FontSize(12).TextColor(p.TextSecondary)
			})
			if chkRow.Clicked() {
				st.ApplyAll = !st.ApplyAll
			}
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.Box(c.Key("conflict:cancel")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.cancelMoveConflict()
			}

			skipBtn := ui.Box(c.Key("conflict:skip")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.conflict_skip")).FontSize(12.5).TextColor(p.TextPrimary)
			})
			if skipBtn.Clicked() {
				a.applyMoveConflictChoice(conflictSkip)
			}

			renameBtn := ui.Box(c.Key("conflict:rename")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderStrong).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.conflict_rename")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
			})
			if renameBtn.Clicked() {
				a.applyMoveConflictChoice(conflictRename)
			}

			overwriteBtn := ui.Box(c.Key("conflict:overwrite")).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.conflict_overwrite")).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if overwriteBtn.Clicked() {
				a.applyMoveConflictChoice(conflictOverwrite)
			}
		})
	})
}
