package mainwin

import (
	"context"
	"fmt"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

const tabDragHoverSwitchDelay = 500 * time.Millisecond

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

type moveTabTarget struct {
	Tab   *Tab
	Label string
}

type marqueeItemRect struct {
	Path   string
	Idx    int
	Bounds ui.Rect
}

type marqueeState struct {
	Tracking     bool
	Active       bool
	Tab          *Tab
	ContainerID  uint64
	AnchorX      float32
	AnchorY      float32
	PressY       float32
	BaseSet      map[string]bool
	SeenItems    map[int]marqueeItemRect
	LastScrollAt time.Time
}

func basePathForHost(hostID provider.HostID, p string) string {
	if hostID != provider.LocalHostID {
		return path.Base(p)
	}
	return filepath.Base(p)
}

func pathSepForHost(hostID provider.HostID) string {
	if hostID != provider.LocalHostID {
		return "/"
	}
	return string(os.PathSeparator)
}

// isDescendantPathForHost reports whether candidate is strictly inside ancestor.
func isDescendantPathForHost(hostID provider.HostID, candidate, ancestor string) bool {
	cand := cleanPathForHost(hostID, candidate)
	anc := cleanPathForHost(hostID, ancestor)
	if cand == anc {
		return false
	}
	sep := pathSepForHost(hostID)
	if strings.HasSuffix(anc, sep) {
		return strings.HasPrefix(cand, anc)
	}
	return strings.HasPrefix(cand, anc+sep)
}

// dedupeMovePaths cleans paths, removes duplicates, and drops any path whose
// strict ancestor is already present in paths (preserving original order).
func dedupeMovePaths(hostID provider.HostID, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(paths))
	cleaned := make([]string, 0, len(paths))
	for _, raw := range paths {
		if raw == "" {
			continue
		}
		cp := cleanPathForHost(hostID, raw)
		if seen[cp] {
			continue
		}
		seen[cp] = true
		cleaned = append(cleaned, cp)
	}
	out := make([]string, 0, len(cleaned))
	for _, cand := range cleaned {
		redundant := false
		for _, other := range cleaned {
			if other != cand && isDescendantPathForHost(hostID, cand, other) {
				redundant = true
				break
			}
		}
		if !redundant {
			out = append(out, cand)
		}
	}
	return out
}

// filterMovablePaths deduplicates selected paths and skips items that cannot or
// need not move into dstDir (self, ancestor of dstDir, or already in dstDir).
func (a *App) filterMovablePaths(hostID provider.HostID, rawPaths []string, dstDir string) []string {
	if len(rawPaths) == 0 || dstDir == "" {
		return nil
	}
	cleanDst := cleanPathForHost(hostID, dstDir)
	deduped := dedupeMovePaths(hostID, rawPaths)
	out := make([]string, 0, len(deduped))
	for _, src := range deduped {
		if hostID == provider.LocalHostID && a.isProtectedICloudAppContainerPath(src) {
			continue
		}
		if src == cleanDst ||
			isDescendantPathForHost(hostID, cleanDst, src) ||
			dirPathForHost(hostID, src) == cleanDst {
			continue
		}
		out = append(out, src)
	}
	return out
}

// canMovePayloadToTab reports whether payload can be moved into target workspace tab.
// Only same-host ordinary directory tabs with at least one movable item are eligible.
func (a *App) canMovePayloadToTab(payload DragPayload, target *Tab) bool {
	if target == nil || target.CategoryID != "" || target.Dir == "" {
		return false
	}
	if len(payload.Paths) == 0 || payload.HostID != target.HostID || isS3Host(payload.HostID) {
		return false
	}
	return len(a.filterMovablePaths(payload.HostID, payload.Paths, target.Dir)) > 0
}

func (a *App) indexOfTab(target *Tab) int {
	pane := a.activeDirPane()
	if pane == nil {
		return -1
	}
	return pane.indexOfTab(target)
}

// moveToTabTargets returns eligible same-host directory tabs across all panes,
// disambiguating duplicate titles by appending a compact display path.
func (a *App) moveToTabTargets(hostID provider.HostID, rawPaths []string) []moveTabTarget {
	if len(rawPaths) == 0 || isS3Host(hostID) {
		return nil
	}
	all := a.allTabs()
	eligible := make([]*Tab, 0, len(all))
	titleCount := make(map[string]int, len(all))
	for _, tab := range all {
		if tab == nil || tab.CategoryID != "" || tab.Dir == "" || tab.HostID != hostID {
			continue
		}
		if len(a.filterMovablePaths(hostID, rawPaths, tab.Dir)) == 0 {
			continue
		}
		eligible = append(eligible, tab)
		titleCount[a.tabDisplayTitle(tab)]++
	}
	if len(eligible) == 0 {
		return nil
	}
	targets := make([]moveTabTarget, 0, len(eligible))
	for _, tab := range eligible {
		lbl := a.tabDisplayTitle(tab)
		if titleCount[lbl] > 1 {
			lbl = fmt.Sprintf("%s (%s)", lbl, a.compactDisplayPath(tab.HostID, tab.Dir))
		}
		targets = append(targets, moveTabTarget{Tab: tab, Label: lbl})
	}
	return targets
}

// uniqueTargetPathForHost returns a non-colliding path in dir on hostID using the
// host provider's Stat (and checking already-reserved destination paths in used).
func (a *App) uniqueTargetPathForHost(ctx context.Context, hostID provider.HostID, dir, name string, isDir bool, used map[string]bool) string {
	exists := func(cand string) bool {
		if used != nil && used[cand] {
			return true
		}
		if p, ok := a.eng.Registry.Get(hostID); ok {
			_, err := p.Stat(ctx, cand)
			return err == nil
		}
		if hostID == provider.LocalHostID {
			_, err := os.Lstat(cand)
			return err == nil
		}
		return false
	}

	dst := joinPathForHost(hostID, dir, name)
	if !exists(dst) {
		return dst
	}
	ext := ""
	stem := name
	if !isDir {
		ext = filepath.Ext(name)
		stem = strings.TrimSuffix(name, ext)
	}
	for n := 1; n < 1000; n++ {
		suffix := " copy"
		if n > 1 {
			suffix = fmt.Sprintf(" copy %d", n)
		}
		cand := joinPathForHost(hostID, dir, stem+suffix+ext)
		if !exists(cand) {
			return cand
		}
	}
	return joinPathForHost(hostID, dir, fmt.Sprintf("%s_%d%s", stem, time.Now().UnixNano(), ext))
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
	for _, pair := range pairs {
		if hostID == provider.LocalHostID && a.eng.Store != nil {
			_ = a.eng.Store.RenameRecentOpen(ctx, string(hostID), pair.Src, pair.Dst)
		}
		touchedDirs[dirPathForHost(hostID, pair.Src)] = true
		a.syncPreviewTabsOnRename(hostID, pair.Src, pair.Dst)
	}

	if cur := a.curTab(); cur != nil {
		cur.clearSelection()
	}
	if skipped > 0 {
		a.statusNote = a.tf("note.drop_moved_skipped", moved, dstLabel, skipped)
	} else {
		a.statusNote = a.tf("note.drop_moved", moved, dstLabel)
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
	for _, pair := range completed {
		if hostID == provider.LocalHostID && a.eng.Store != nil {
			_ = a.eng.Store.RenameRecentOpen(ctx, string(hostID), pair.Src, pair.Dst)
		}
		touchedDirs[dirPathForHost(hostID, pair.Src)] = true
		a.syncPreviewTabsOnRename(hostID, pair.Src, pair.Dst)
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

func normalizedMarqueeRect(x1, y1, x2, y2 float32) ui.Rect {
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	return ui.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

func rectsIntersect(a, b ui.Rect) bool {
	if a.W <= 0 || a.H <= 0 || b.W <= 0 || b.H <= 0 {
		return false
	}
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

// updateMarqueeSelection handles blank-area rubber-band (marquee) multi-selection
// and blank-area click-to-deselect for List, Tree, and Grid containers.
func (a *App) updateMarqueeSelection(c *ui.Context, t *Tab, container ui.Element, scroll *ui.ScrollState, items []marqueeItemRect, anyItemInteracted bool) {
	if t == nil {
		return
	}
	cb := container.Bounds()
	px, py, ptrOver := container.PointerPosition()
	pressed := container.Pressed()
	pointInAnyItem := func(x, y float32) bool {
		for _, it := range items {
			b := it.Bounds
			if b.W > 0 && b.H > 0 && x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H {
				return true
			}
		}
		return false
	}

	if !a.marquee.Tracking {
		if pressed && ptrOver && !anyItemInteracted && cb.W > 0 && cb.H > 0 {
			additive := c.Modifiers()&(ui.Cmd|ui.Ctrl|ui.Shift) != 0
			var baseSet map[string]bool
			if additive {
				baseSet = make(map[string]bool)
				for k, v := range t.SelectedSet {
					if v {
						baseSet[k] = true
					}
				}
				if len(baseSet) == 0 {
					if ent, ok := a.selectedEntry(t); ok {
						baseSet[ent.Path] = true
					}
				}
			}
			a.marquee = marqueeState{
				Tracking:    true,
				Tab:         t,
				ContainerID: container.ID(),
				AnchorX:     px,
				AnchorY:     py + scroll.Y,
				PressY:      py,
				BaseSet:     baseSet,
				SeenItems:   make(map[int]marqueeItemRect),
			}
		} else if !anyItemInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
			a.handleDirBlankClick(t)
		}
		return
	}

	m := &a.marquee
	if m.Tab != t || m.ContainerID != container.ID() || container.PressCanceled() {
		a.marquee = marqueeState{}
		return
	}

	// Dragged follows the captured press beyond the viewport.
	if _, _, held := container.Dragged(); held {
		if !m.Active && (math.Abs(float64(px-m.AnchorX)) >= 4 || math.Abs(float64(py-m.PressY)) >= 4) {
			m.Active = true
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
		}

		if m.Active {
			endX := max(0, min(px, cb.W))
			endY := max(0, min(py, cb.H))
			selRect := normalizedMarqueeRect(m.AnchorX, m.AnchorY, endX, endY+scroll.Y)

			// Virtualized rows disappear as they scroll away. Keep the bounds
			// of rows the gesture has seen so it can also shrink on reversal.
			for _, it := range items {
				if rectsIntersect(cb, it.Bounds) {
					it.Bounds.X -= cb.X
					it.Bounds.Y += scroll.Y - cb.Y
					m.SeenItems[it.Idx] = it
				}
			}
			nextSet := make(map[string]bool, len(m.BaseSet))
			maps.Copy(nextSet, m.BaseSet)
			lastIdx := -1
			for _, it := range m.SeenItems {
				if rectsIntersect(selRect, it.Bounds) {
					nextSet[it.Path] = true
					lastIdx = max(lastIdx, it.Idx)
				}
			}
			if !maps.Equal(t.SelectedSet, nextSet) {
				c.AnimationFrame()
			}
			if len(nextSet) > 0 {
				t.SelectedSet = nextSet
				if lastIdx >= 0 {
					t.SelectedIdx = lastIdx
					t.AnchorIdx = lastIdx
				}
			} else {
				t.SelectedSet = nil
			}

			accent := a.palette.AccentInfo
			fill := accent.Alpha(0.16)
			anchorX, anchorY := m.AnchorX, m.AnchorY
			container.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				overlay := normalizedMarqueeRect(r.X+anchorX, r.Y+anchorY-scroll.Y, r.X+endX, r.Y+endY)
				pt.Clip(r, 0, func() {
					pt.Fill(overlay, fill, 3)
					pt.Stroke(overlay, accent, 3, 1)
				})
			})
			m.scrollAtEdge(c, container, scroll, py, cb.H)
		}
		return
	}

	// Pointer released
	wasActive := a.marquee.Active
	a.marquee = marqueeState{}
	if wasActive {
		if len(t.SelectedSet) == 1 {
			t.SelectedSet = nil
		} else if len(t.SelectedSet) == 0 {
			t.deselectAll()
		}
		a.syncPreviewForTab(t)
	} else if !anyItemInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
		a.handleDirBlankClick(t)
	}
}

func (m *marqueeState) scrollAtEdge(c *ui.Context, container ui.Element, scroll *ui.ScrollState, y, height float32) {
	const (
		edgeSize = 28
		maxSpeed = 720 // DIPs per second
	)
	edge := min(float32(edgeSize), height/2)
	var speed float32
	switch {
	case y < edge && scroll.Y > 0:
		speed = -maxSpeed * min(1, (edge-y)/edge)
	case y > height-edge && scroll.Y < scroll.MaxY:
		speed = maxSpeed * min(1, (y-height+edge)/edge)
	default:
		m.LastScrollAt = time.Time{}
		return
	}

	now := c.Now()
	if !m.LastScrollAt.IsZero() && now.After(m.LastScrollAt) {
		elapsed := min(now.Sub(m.LastScrollAt), 32*time.Millisecond)
		scroll.Y = max(0, min(scroll.Y+speed*float32(elapsed.Seconds()), scroll.MaxY))
		// Apply the offset before the List lays out and writes back its position.
		container.TrackScroll(scroll)
	}
	m.LastScrollAt = now
	c.AnimationFrame()
}
