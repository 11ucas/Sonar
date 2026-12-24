package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type localConflictRequest struct {
	Src      string
	Dst      string
	Name     string
	SrcIsDir bool
}

// startLocalJob launches an asynchronous local copy/move job. The terminal
// callback is always delivered through runOnUI so it executes on the UI thread
// when a window exists, and synchronously in headless tests.
func (a *App) startLocalJob(kind fileops.JobKind, hostID provider.HostID, pairs []fileops.MovePair, label string, onDone func(fileops.JobView)) (string, error) {
	if a.eng == nil || a.eng.FileOps == nil {
		return "", provider.ErrUnsupported
	}
	wrapped := func(jv fileops.JobView) {
		if onDone == nil {
			return
		}
		a.runOnUI(func() {
			onDone(jv)
		})
	}
	if kind == fileops.JobMove {
		return a.eng.FileOps.StartBatchMoveWithDone(hostID, pairs, label, wrapped)
	}
	return a.eng.FileOps.StartBatchCopyWithDone(hostID, pairs, label, wrapped)
}

func (a *App) pathExistsForHost(ctx context.Context, hostID provider.HostID, path string) (bool, bool) {
	if hostID == provider.LocalHostID {
		if fi, err := os.Lstat(path); err == nil {
			isDir := fi.IsDir()
			if fi.Mode()&os.ModeSymlink != 0 {
				if st, serr := os.Stat(path); serr == nil {
					isDir = st.IsDir()
				}
			}
			return true, isDir
		}
		return false, false
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			if st, err := p.Stat(ctx, path); err == nil {
				return true, st.IsDir
			}
		}
	}
	return false, false
}

func (a *App) planLocalConflicts(ctx context.Context, hostID provider.HostID, dstDir string, reqs []localConflictRequest) ([]fileops.MovePair, []moveConflictItem, map[string]bool) {
	used := make(map[string]bool, len(reqs))
	ready := make([]fileops.MovePair, 0, len(reqs))
	var conflicts []moveConflictItem
	for _, req := range reqs {
		dst := req.Dst
		if dst == "" {
			dst = joinPathForHost(hostID, dstDir, req.Name)
		}
		key := cleanPathForHost(hostID, dst)
		dstExists := used[key]
		dstIsDir := false
		if !dstExists {
			var exists bool
			exists, dstIsDir = a.pathExistsForHost(ctx, hostID, dst)
			dstExists = exists
		}
		if !dstExists {
			used[key] = true
			ready = append(ready, fileops.MovePair{Src: req.Src, Dst: dst})
			continue
		}
		conflicts = append(conflicts, moveConflictItem{
			Src:      req.Src,
			Dst:      dst,
			Name:     req.Name,
			SrcIsDir: req.SrcIsDir,
			DstIsDir: dstIsDir,
		})
	}
	return ready, conflicts, used
}

func (a *App) openLocalConflictPlan(hostID provider.HostID, dstDir, action string, ready []fileops.MovePair, conflicts []moveConflictItem, used map[string]bool, onResolved func(pairs []fileops.MovePair, skipped int)) {
	if len(conflicts) == 0 {
		onResolved(ready, 0)
		return
	}
	a.markWindowInteracted()
	a.moveConflict = &moveConflictState{
		HostID:     hostID,
		DstDir:     dstDir,
		ReadyPairs: ready,
		Conflicts:  conflicts,
		UsedDsts:   used,
		Action:     action,
		OnResolved: onResolved,
	}
	a.moveConflictOpen = true
}

// resolveLocalConflictPlan scans requested destinations and either executes
// directly or opens the unified conflict dialog.
func (a *App) resolveLocalConflictPlan(hostID provider.HostID, dstDir, action string, reqs []localConflictRequest, onResolved func(pairs []fileops.MovePair, skipped int)) {
	if len(reqs) == 0 {
		return
	}
	ready, conflicts, used := a.planLocalConflicts(context.Background(), hostID, dstDir, reqs)
	a.openLocalConflictPlan(hostID, dstDir, action, ready, conflicts, used, onResolved)
}

// importExternalOSDropToLocal imports OS-dropped files/folders into a local
// directory asynchronously, resolving conflicts through the unified dialog.
func (a *App) importExternalOSDropToLocal(dstDir string, externalPaths []string) {
	cleanDst := filepath.Clean(dstDir)
	var reqs []localConflictRequest
	for _, src := range externalPaths {
		cleanSrc := filepath.Clean(src)
		if cleanSrc == "" || filepath.Dir(cleanSrc) == cleanDst {
			continue
		}
		fi, err := os.Lstat(cleanSrc)
		if err != nil {
			continue
		}
		isDir := fi.IsDir()
		base := filepath.Base(cleanSrc)
		reqs = append(reqs, localConflictRequest{
			Src:      cleanSrc,
			Dst:      joinPathForHost(provider.LocalHostID, cleanDst, base),
			Name:     base,
			SrcIsDir: isDir,
		})
	}
	if len(reqs) == 0 {
		return
	}
	a.resolveLocalConflictPlan(provider.LocalHostID, cleanDst, "import", reqs, func(pairs []fileops.MovePair, skipped int) {
		if len(pairs) == 0 {
			if skipped > 0 {
				a.statusNote = a.tf("note.move_skipped_only", skipped)
			}
			return
		}
		label := a.tf("note.importing_external", len(pairs))
		if _, err := a.startLocalJob(fileops.JobCopy, provider.LocalHostID, pairs, label, func(jv fileops.JobView) {
			a.finishExternalImport(jv, skipped)
		}); err != nil {
			a.statusNote = a.tf("note.import_failed", err.Error())
		}
	})
}

// copyLocalPathsToDir copies files dragged out of a read-only virtual view
// into a local destination directory, resolving name conflicts like paste/import.
func (a *App) copyLocalPathsToDir(paths []string, dstDir string) {
	cleanDst := filepath.Clean(dstDir)
	var reqs []localConflictRequest
	for _, src := range paths {
		cleanSrc := filepath.Clean(src)
		if cleanSrc == "" || filepath.Dir(cleanSrc) == cleanDst {
			continue
		}
		fi, err := os.Lstat(cleanSrc)
		if err != nil {
			continue
		}
		base := filepath.Base(cleanSrc)
		reqs = append(reqs, localConflictRequest{
			Src:      cleanSrc,
			Dst:      joinPathForHost(provider.LocalHostID, cleanDst, base),
			Name:     base,
			SrcIsDir: fi.IsDir(),
		})
	}
	if len(reqs) == 0 {
		return
	}
	a.resolveLocalConflictPlan(provider.LocalHostID, cleanDst, "import", reqs, func(pairs []fileops.MovePair, skipped int) {
		if len(pairs) == 0 {
			if skipped > 0 {
				a.statusNote = a.tf("note.move_skipped_only", skipped)
			}
			return
		}
		label := a.tf("note.importing_external", len(pairs))
		if _, err := a.startLocalJob(fileops.JobCopy, provider.LocalHostID, pairs, label, func(jv fileops.JobView) {
			a.finishExternalImport(jv, skipped)
		}); err != nil {
			a.statusNote = a.tf("note.import_failed", err.Error())
		}
	})
}

func (a *App) finishExternalImport(jv fileops.JobView, skipped int) {
	completed := 0
	failed := 0
	for _, it := range jv.Items {
		switch it.Status {
		case fileops.JobItemCompleted:
			completed++
		case fileops.JobItemFailed:
			failed++
		}
	}
	switch {
	case jv.Status == fileops.JobCanceled && completed == 0 && failed == 0:
		a.statusNote = a.t("note.local_canceled")
	case failed > 0 && completed > 0:
		a.statusNote = a.tf("note.local_partial", completed, failed)
	case failed > 0:
		msg := jv.ErrorMsg
		if msg == "" {
			msg = a.tf("note.local_partial", completed, failed)
		}
		a.statusNote = a.tf("note.import_failed", msg)
	case completed > 0:
		a.statusNote = a.tf("note.imported_external", completed)
	}
	if completed > 0 {
		a.reloadVisibleTabs()
	}
}

func (a *App) finishClipboardJob(jv fileops.JobView, targetTab *Tab, targetDir string, isCut, fromSystem bool, items []fileops.ClipboardItem, pairItems []fileops.ClipboardItem, skipped int) {
	ctx := context.Background()
	completed := make([]fileops.ClipboardItem, 0, len(jv.Items))
	pairs := make([]fileops.MovePair, 0, len(jv.Items))
	completedPairs := make([]fileops.MovePair, 0, len(jv.Items))
	failed := 0
	for i, it := range jv.Items {
		if i >= len(pairItems) {
			break
		}
		switch it.Status {
		case fileops.JobItemCompleted:
			completed = append(completed, pairItems[i])
			pair := fileops.MovePair{Src: pairItems[i].Path, Dst: it.Dst}
			pairs = append(pairs, pair)
			completedPairs = append(completedPairs, pair)
		case fileops.JobItemFailed:
			failed++
		}
	}
	touched := map[string]bool{cleanPathForHost(provider.LocalHostID, targetDir): true}
	wsChanged := 0
	if isCut {
		for _, pair := range pairs {
			if a.eng.Store != nil {
				_ = a.eng.Store.RenameRecentOpen(ctx, string(provider.LocalHostID), pair.Src, pair.Dst)
			}
			touched[cleanPathForHost(provider.LocalHostID, dirPathForHost(provider.LocalHostID, pair.Src))] = true
			a.syncPreviewTabsOnRename(provider.LocalHostID, pair.Src, pair.Dst)
			wsChanged += a.rewriteWorkspaceMemberPaths(provider.LocalHostID, pair.Src, pair.Dst)
		}
		// Update Sonar Space staging references for successful cuts.
		var removeIDs []string
		if a.eng.Space != nil {
			for i, ci := range completed {
				if ci.SpaceID != "" && i < len(completedPairs) {
					_ = a.eng.Space.RemapRefs(ctx, ci.HostID, ci.Path, completedPairs[i].Dst, filepath.Base(completedPairs[i].Dst), ci.IsDir)
					removeIDs = append(removeIDs, ci.SpaceID)
				}
			}
			if len(removeIDs) > 0 {
				_, _ = a.eng.Space.Remove(ctx, removeIDs)
			}
		}
	}
	cb := a.clipboard
	if cb == nil && a.eng != nil {
		cb = a.eng.Clipboard
	}
	if isCut && jv.Status == fileops.JobCompleted && jv.FailedItems == 0 {
		if cb != nil {
			cb.Clear()
		}
		a.clearSystemClipboardAfterCut(fromSystem, items)
	}
	completedCount := len(completed)
	switch {
	case jv.Status == fileops.JobCanceled && completedCount == 0 && failed == 0:
		a.statusNote = a.t("note.local_canceled")
	case failed > 0 && completedCount > 0:
		a.statusNote = a.tf("note.local_partial", completedCount, failed)
	case failed > 0:
		msg := jv.ErrorMsg
		if msg == "" {
			msg = a.tf("note.local_partial", completedCount, failed)
		}
		a.statusNote = a.tf("note.paste_failed", msg)
	case isCut:
		a.statusNote = a.tf("note.moved_items", completedCount)
	default:
		a.statusNote = a.tf("note.pasted_items", completedCount)
	}
	if wsChanged > 0 {
		a.statusNote = a.t("note.workspace_path_updated")
	}
	if targetTab != nil && a.effectiveViewMode(targetTab) == ViewTree &&
		cleanPathForHost(targetTab.HostID, targetDir) != cleanPathForHost(targetTab.HostID, targetTab.Dir) {
		targetTab.ensureTreeMaps()
		targetTab.TreeExpanded[cleanPathForHost(targetTab.HostID, targetDir)] = true
	}
	if completedCount > 0 {
		a.reloadAffectedTabs(provider.LocalHostID, touched)
	}
	a.refreshSpaceTabsNow()
}

// pasteLocalPlan executes a resolved local same-host paste plan asynchronously.
func (a *App) pasteLocalPlan(targetTab *Tab, targetDir string, isCut, fromSystem bool, filtered []fileops.ClipboardItem, pairs []fileops.MovePair, skipped int) {
	if len(pairs) == 0 {
		if skipped > 0 {
			a.statusNote = a.tf("note.move_skipped_only", skipped)
		}
		return
	}
	label := a.tf("note.paste_move_label", len(pairs))
	if !isCut {
		label = a.tf("note.paste_copy_label", len(pairs))
	}
	pairItems := make([]fileops.ClipboardItem, len(pairs))
	for i, pair := range pairs {
		for _, ci := range filtered {
			if cleanPathForHost(ci.HostID, ci.Path) == cleanPathForHost(provider.LocalHostID, pair.Src) {
				pairItems[i] = ci
				break
			}
		}
		if pairItems[i].Path == "" {
			pairItems[i] = fileops.ClipboardItem{HostID: provider.LocalHostID, Path: pair.Src, Name: filepath.Base(pair.Src)}
		}
	}
	kind := fileops.JobCopy
	if isCut {
		kind = fileops.JobMove
	}
	if _, err := a.startLocalJob(kind, provider.LocalHostID, pairs, label, func(jv fileops.JobView) {
		a.finishClipboardJob(jv, targetTab, targetDir, isCut, fromSystem, filtered, pairItems, skipped)
	}); err != nil {
		a.statusNote = a.tf("note.paste_failed", err.Error())
	}
}

// policiesFromResolved derives per-source SpaceOps policies from dialog pairs.
func policiesFromResolved(items []spacepkg.Item, pairs []fileops.MovePair, destHost provider.HostID, destDir string) map[string]transfer.ConflictPolicy {
	bySrc := make(map[string]fileops.MovePair, len(pairs))
	for _, pair := range pairs {
		bySrc[pair.Src] = pair
	}
	out := make(map[string]transfer.ConflictPolicy, len(items))
	for _, it := range items {
		pair, ok := bySrc[it.Path]
		if !ok {
			out[it.Path] = transfer.ConflictSkip
			continue
		}
		if pair.Overwrite {
			out[it.Path] = transfer.ConflictOverwrite
			continue
		}
		name := it.Name
		if name == "" {
			name = filepath.Base(it.Path)
		}
		desired := joinPathForHost(destHost, destDir, name)
		if cleanPathForHost(destHost, pair.Dst) != cleanPathForHost(destHost, desired) {
			out[it.Path] = transfer.ConflictRename
		} else {
			out[it.Path] = transfer.ConflictRename
		}
	}
	return out
}

func allLocalItems(items []fileops.ClipboardItem) bool {
	for _, it := range items {
		if it.HostID != provider.LocalHostID {
			return false
		}
	}
	return true
}

func baseNameOrPath(name, p string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return filepath.Base(p)
}

func (a *App) activeLocalJobs() []fileops.JobView {
	if a.eng == nil || a.eng.FileOps == nil {
		return nil
	}
	jobs := a.eng.FileOps.Jobs()
	out := make([]fileops.JobView, 0, len(jobs))
	for _, jv := range jobs {
		if !jv.Status.IsTerminal() {
			out = append(out, jv)
		}
	}
	return out
}

// viewLocalOpsBanner renders a compact always-visible progress strip while
// asynchronous local copy/move jobs are active, with pause/resume/cancel.
func (a *App) viewLocalOpsBanner(c *ui.Context, jobs []fileops.JobView) {
	p := a.palette
	if len(jobs) == 0 {
		return
	}
	jv := jobs[0]
	statusCol := p.TechBlue
	if jv.Status == fileops.JobPaused {
		statusCol = p.TextMuted
	}
	ui.Row(c.Key("localops:banner")).FillWidth().Height(40).Padding(0, 14).Gap(10).AlignItems(ui.Center).
		Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
		ui.Icon(c, theme.IconArrowUpDown).Size(14, 14).TextColor(statusCol)
		ui.Text(c, jv.Label).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine().MaxWidth(260)
		ui.Text(c, a.localJobStatusLabel(jv.Status)).FontSize(11).TextColor(statusCol).SingleLine()
		prog := float32(jv.Progress())
		ui.Row(c).Grow(1).Height(6).Radius(99).Background(p.BgActive).Children(func() {
			if prog > 0 {
				ui.Box(c).Grow(prog).FillHeight().Radius(99).Background(statusCol)
			}
			if prog < 1 {
				ui.Box(c).Grow(1 - prog).FillHeight()
			}
		})
		if jv.TotalBytes > 0 {
			ui.Text(c, fmt.Sprintf("%s / %s", formatSize(jv.CopiedBytes), formatSize(jv.TotalBytes))).FontSize(11).TextColor(p.TextMuted).SingleLine()
		}
		if len(jobs) > 1 {
			ui.Text(c, fmt.Sprintf("+%d", len(jobs)-1)).FontSize(11).TextColor(p.TextMuted).SingleLine()
		}
		if jv.Status == fileops.JobPaused {
			if a.transferMiniIconBtn(c, "localops:banner:resume:"+jv.ID, theme.IconPlay, a.t("transfer.btn_resume")).Clicked() {
				_ = a.eng.FileOps.ResumeJob(jv.ID)
			}
		} else {
			if a.transferMiniIconBtn(c, "localops:banner:pause:"+jv.ID, theme.IconPause, a.t("transfer.btn_pause")).Clicked() {
				_ = a.eng.FileOps.PauseJob(jv.ID)
			}
		}
		if a.transferMiniIconBtn(c, "localops:banner:cancel:"+jv.ID, theme.IconClose, a.t("transfer.btn_cancel")).Clicked() {
			_ = a.eng.FileOps.CancelJob(jv.ID)
		}
	})
}
