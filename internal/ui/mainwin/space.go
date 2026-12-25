package mainwin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// StagedDragItem identifies one staged reference carried by a DragPayload.
type StagedDragItem struct {
	ID     string
	HostID provider.HostID
	Path   string
	Name   string
	IsDir  bool
}

// HasStaged reports whether this drag originated from the staging area.
func (p DragPayload) HasStaged() bool { return len(p.Staged) > 0 }

type spaceTileRect struct {
	ID     string
	Bounds ui.Rect
}

type spacePanelMarquee struct {
	Tracking     bool
	Active       bool
	ContainerID  uint64
	AnchorX      float32 // content coordinates: local X + scroll.X
	AnchorY      float32 // local Y
	PressX       float32
	BaseSet      map[string]bool
	LastScrollAt time.Time
}

func spaceEntryKey(hostID provider.HostID, path string) string {
	return string(hostID) + "\x00" + path
}

// SetSpaceAlreadyStagedHandler configures an optional callback invoked when a
// user tries to stage items that are already present in the staging area.
func (a *App) SetSpaceAlreadyStagedHandler(fn func()) {
	a.spaceAlreadyStagedFn = fn
}

func (a *App) notifySpaceAlreadyStaged() {
	if a != nil && a.spaceAlreadyStagedFn != nil {
		go a.spaceAlreadyStagedFn()
	}
}

// SpaceNotchEnabled reports whether the macOS notch drag-to-stage animation is enabled.
func (a *App) SpaceNotchEnabled() bool {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return true
	}
	return a.eng.Config.SpaceNotchEnabled
}

// SetSpaceNotchEnabled updates the macOS notch drag-to-stage animation preference,
// persists it, and notifies peer windows / the process-wide HUD controller.
func (a *App) SetSpaceNotchEnabled(enabled bool) {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.eng.Config.SpaceNotchEnabled == enabled {
		return
	}
	a.eng.Config.SpaceNotchEnabled = enabled
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

// SonarDragFormatString returns the MIME format used by cross-window and remote
// Sonar file drags so external drop targets such as the macOS notch HUD can
// accept them without importing mainwin.
func SonarDragFormatString() string {
	return string(sonarDragFormat)
}

// DecodeSonarDragRefs decodes raw sonarDragFormat bytes into staging-area refs.
func DecodeSonarDragRefs(raw []byte) ([]spacepkg.Ref, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var payload DragPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.HostID == "" || len(payload.Paths) == 0 {
		return nil, false
	}
	if payload.HasStaged() {
		return nil, false
	}
	refs := make([]spacepkg.Ref, 0, len(payload.Paths))
	for _, p := range payload.Paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		refs = append(refs, spacepkg.Ref{
			HostID: payload.HostID,
			Path:   p,
			Name:   spaceBaseName(p),
			IsDir:  payload.IsDir,
		})
	}
	if len(refs) == 0 {
		return nil, false
	}
	return refs, true
}

// IsStagedDragPayload reports whether raw sonar drag bytes carry items dragged
// out of the staging area (used by the macOS notch HUD to skip its drop prompt).
func IsStagedDragPayload(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var payload DragPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	return payload.HasStaged()
}

func spaceBaseName(p string) string {
	p = strings.TrimRight(p, "/\\")
	if i := strings.LastIndexAny(p, "/\\"); i >= 0 {
		if p[i+1:] != "" {
			return p[i+1:]
		}
	}
	return p
}

func (a *App) refreshSpacePanel() {
	a.reloadSpaceItems()
}

// reloadSpaceItems refreshes the window's staging cache and prunes selection.
func (a *App) reloadSpaceItems() {
	var items []spacepkg.Item
	if a.eng != nil && a.eng.Space != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		items, _ = a.eng.Space.List(ctx)
		cancel()
	}
	a.spaceItems = items
	a.spaceStagedKeys = make(map[string]bool, len(items))
	for _, it := range items {
		a.spaceStagedKeys[spaceEntryKey(it.HostID, it.Path)] = true
	}
	a.spaceStatuses = a.spaceStatusesForItems(items)
	if a.spaceSelected == nil {
		a.spaceSelected = map[string]bool{}
	}
	live := make(map[string]bool, len(items))
	for _, it := range items {
		live[it.ID] = true
	}
	for id := range a.spaceSelected {
		if !live[id] {
			delete(a.spaceSelected, id)
		}
	}
	if a.spaceAnchorID != "" && !live[a.spaceAnchorID] {
		a.spaceAnchorID = ""
	}
}

func (a *App) spaceStatusesForItems(items []spacepkg.Item) map[string]string {
	out := map[string]string{}
	if a.eng == nil || a.eng.Registry == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, it := range items {
		prov, ok := a.eng.Registry.Get(it.HostID)
		if !ok {
			out[it.ID] = "offline"
			continue
		}
		if it.HostID != provider.LocalHostID && !prov.Online() {
			out[it.ID] = "offline"
			continue
		}
		if it.HostID == provider.LocalHostID {
			if _, err := prov.Stat(ctx, it.Path); err != nil {
				out[it.ID] = "missing"
			}
		}
	}
	return out
}

func (a *App) ensureClipboard() *FileClipboard {
	if a.clipboard == nil {
		if a.eng != nil && a.eng.Clipboard != nil {
			a.clipboard = a.eng.Clipboard
		} else {
			a.clipboard = &FileClipboard{}
		}
	}
	return a.clipboard
}

func (a *App) clipboardEmpty() bool {
	if bridge := a.systemClipboardBridge(); bridge != nil {
		bridge.Refresh()
	}
	if a.clipboard != nil && !a.clipboard.Empty() {
		return false
	}
	if a.eng != nil && a.eng.Clipboard != nil && !a.eng.Clipboard.Empty() {
		return false
	}
	if bridge := a.systemClipboardBridge(); bridge != nil && len(bridge.System().Paths) > 0 {
		return false
	}
	return true
}

func (a *App) spaceHostName(hostID provider.HostID) string {
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok && p.DisplayName() != "" {
			return p.DisplayName()
		}
	}
	if hostID == provider.LocalHostID {
		return a.t("device.this_machine")
	}
	return string(hostID)
}

func (a *App) addSpaceFromDragPayload(payload DragPayload) {
	if payload.HasStaged() {
		return
	}
	if payload.HostID == "" || len(payload.Paths) == 0 {
		return
	}
	refs := make([]spacepkg.Ref, 0, len(payload.Paths))
	for _, p := range payload.Paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		name := spaceBaseName(p)
		isDir := payload.IsDir
		if a.eng != nil && a.eng.Registry != nil {
			if prov, ok := a.eng.Registry.Get(payload.HostID); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				if ent, err := prov.Stat(ctx, p); err == nil {
					isDir = ent.IsDir
					if ent.Name != "" {
						name = ent.Name
					}
				}
				cancel()
			}
		}
		refs = append(refs, spacepkg.Ref{HostID: payload.HostID, Path: p, Name: name, IsDir: isDir})
	}
	a.addSpaceRefs(refs)
}

func (a *App) addSpaceLocalPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	refs := make([]spacepkg.Ref, 0, len(paths))
	var prov provider.FileProvider
	if a.eng != nil && a.eng.Registry != nil {
		prov, _ = a.eng.Registry.Get(provider.LocalHostID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		name := filepath.Base(p)
		isDir := false
		if prov != nil {
			if ent, err := prov.Stat(ctx, p); err == nil {
				isDir = ent.IsDir
				if ent.Name != "" {
					name = ent.Name
				}
			}
		} else if fi, err := os.Stat(p); err == nil {
			isDir = fi.IsDir()
		}
		refs = append(refs, spacepkg.Ref{HostID: provider.LocalHostID, Path: p, Name: name, IsDir: isDir})
	}
	a.addSpaceRefs(refs)
}

func (a *App) addSpaceRefs(refs []spacepkg.Ref) {
	if a.eng == nil || a.eng.Space == nil || len(refs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	res, err := a.eng.Space.AddRefs(ctx, refs)
	cancel()
	if err != nil {
		a.statusNote = a.tf("space.add_failed", err.Error())
		return
	}
	if len(res.Added) == 0 {
		a.statusNote = a.t("space.already_staged")
		a.notifySpaceAlreadyStaged()
	} else if len(res.Added) == 1 {
		a.statusNote = a.tf("space.added_one", res.Added[0].Name)
	} else {
		a.statusNote = a.tf("space.added_many", len(res.Added))
	}
	a.reloadSpaceItems()
}

func (a *App) spaceRefPresence(ents []provider.Entry) (allIn bool, present map[string]bool) {
	present = map[string]bool{}
	if a.eng == nil || a.eng.Space == nil || len(ents) == 0 {
		return false, present
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	items, err := a.eng.Space.List(ctx)
	cancel()
	if err != nil {
		return false, present
	}
	for _, it := range items {
		present[spaceEntryKey(it.HostID, it.Path)] = true
	}
	allIn = true
	for _, e := range ents {
		if !present[spaceEntryKey(e.HostID, e.Path)] {
			allIn = false
		}
	}
	return allIn, present
}

func (a *App) toggleSpaceForEntries(ents []provider.Entry) {
	if len(ents) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	allIn, present := a.spaceRefPresence(ents)
	if allIn {
		a.removeSpaceForEntries(ents)
		return
	}
	byHost := map[provider.HostID][]spacepkg.Ref{}
	order := []provider.HostID{}
	for _, e := range ents {
		if present[spaceEntryKey(e.HostID, e.Path)] {
			continue
		}
		if _, seen := byHost[e.HostID]; !seen {
			order = append(order, e.HostID)
		}
		name := e.Name
		if name == "" {
			name = spaceBaseName(e.Path)
		}
		byHost[e.HostID] = append(byHost[e.HostID], spacepkg.Ref{HostID: e.HostID, Path: e.Path, Name: name, IsDir: e.IsDir})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	added := 0
	for _, host := range order {
		res, err := a.eng.Space.AddRefs(ctx, byHost[host])
		if err != nil {
			a.statusNote = a.tf("space.add_failed", err.Error())
			return
		}
		added += len(res.Added)
	}
	if added == 0 {
		a.statusNote = a.t("space.already_staged")
		a.notifySpaceAlreadyStaged()
	} else if added == 1 {
		a.statusNote = a.t("space.added_many_one")
	} else {
		a.statusNote = a.tf("space.added_many", added)
	}
	a.reloadSpaceItems()
}

func (a *App) removeSpaceForEntries(ents []provider.Entry) {
	if len(ents) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	byHost := map[provider.HostID][]string{}
	for _, e := range ents {
		byHost[e.HostID] = append(byHost[e.HostID], e.Path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	removed := 0
	for host, paths := range byHost {
		items, err := a.eng.Space.RemoveRefsByHostPaths(ctx, host, paths)
		if err != nil {
			a.statusNote = a.tf("space.remove_failed", err.Error())
			return
		}
		removed += len(items)
	}
	if removed == 0 {
		a.statusNote = a.t("space.not_staged")
	} else if removed == 1 {
		a.statusNote = a.t("space.removed_one")
	} else {
		a.statusNote = a.tf("space.removed_many", removed)
	}
	a.reloadSpaceItems()
}

// unstageSpaceItems is the "put back" action: it drops staging references only
// and never moves, copies or deletes the source files.
func (a *App) unstageSpaceItems(items []spacepkg.Item) {
	if len(items) == 0 || a.eng == nil || a.eng.Space == nil {
		return
	}
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	removed, err := a.eng.Space.Remove(ctx, ids)
	cancel()
	if err != nil {
		a.statusNote = a.tf("space.remove_failed", err.Error())
		return
	}
	if len(removed) == 1 {
		a.statusNote = a.tf("space.removed_item", removed[0].Name)
	} else if len(removed) > 1 {
		a.statusNote = a.tf("space.removed_many", len(removed))
	}
	a.reloadSpaceItems()
}

func (a *App) removeSpaceItems(items []spacepkg.Item) {
	a.unstageSpaceItems(items)
}

func (a *App) spacePanelSelectedItems() []spacepkg.Item {
	if len(a.spaceSelected) == 0 {
		return nil
	}
	out := make([]spacepkg.Item, 0, len(a.spaceSelected))
	for _, it := range a.spaceItems {
		if a.spaceSelected[it.ID] {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) spacePanelAllSelected() bool {
	return len(a.spaceItems) > 0 && len(a.spaceSelected) >= len(a.spaceItems)
}

func (a *App) selectSpaceTile(id string, mods ui.Modifiers, idx int) {
	a.markWindowInteracted()
	if a.spaceSelected == nil {
		a.spaceSelected = map[string]bool{}
	}
	switch {
	case mods&ui.Shift != 0:
		anchor := -1
		for i, it := range a.spaceItems {
			if it.ID == a.spaceAnchorID {
				anchor = i
				break
			}
		}
		if anchor < 0 || anchor >= len(a.spaceItems) || idx < 0 || idx >= len(a.spaceItems) {
			anchor = idx
		}
		lo, hi := anchor, idx
		if lo > hi {
			lo, hi = hi, lo
		}
		next := map[string]bool{}
		for i := lo; i <= hi && i < len(a.spaceItems); i++ {
			if i >= 0 {
				next[a.spaceItems[i].ID] = true
			}
		}
		a.spaceSelected = next
		if a.spaceAnchorID == "" {
			a.spaceAnchorID = id
		}
	case mods&(ui.Cmd|ui.Ctrl) != 0:
		if a.spaceSelected[id] {
			delete(a.spaceSelected, id)
			if a.spaceAnchorID == id {
				a.spaceAnchorID = ""
			}
		} else {
			a.spaceSelected[id] = true
			a.spaceAnchorID = id
		}
	default:
		a.spaceSelected = map[string]bool{id: true}
		a.spaceAnchorID = id
	}
}

func (a *App) spaceTileSourceLine(it spacepkg.Item) (string, ui.Color) {
	status := ""
	if a.spaceStatuses != nil {
		status = a.spaceStatuses[it.ID]
	}
	switch status {
	case "missing":
		return a.t("space.status_missing"), a.palette.AccentDanger
	case "offline":
		return a.t("space.status_offline"), a.palette.TextMuted
	}
	host := a.spaceHostName(it.HostID)
	parent := a.compactParentPath(it.HostID, it.Path)
	if parent != "" {
		return host + " · " + parent, a.palette.TextMuted
	}
	return host, a.palette.TextMuted
}

func (a *App) spaceTileTooltip(it spacepkg.Item) string {
	src := a.compactDisplayPath(it.HostID, it.Path)
	host := a.spaceHostName(it.HostID)
	if src != "" {
		return host + " · " + src
	}
	return host
}

func (a *App) spaceDragPayload(items []spacepkg.Item) DragPayload {
	payload := DragPayload{}
	for _, it := range items {
		payload.Staged = append(payload.Staged, StagedDragItem{
			ID: it.ID, HostID: it.HostID, Path: it.Path, Name: it.Name, IsDir: it.IsDir,
		})
	}
	return payload
}

func (a *App) attachSpaceTileDrag(el ui.Element, items []spacepkg.Item) ui.Element {
	if len(items) == 0 {
		return el
	}
	payload := a.spaceDragPayload(items)
	el.Drag(payload)
	if a.win == nil {
		return el
	}
	entries := make([]promisedDragEntry, 0, len(items))
	for _, it := range items {
		entries = append(entries, promisedDragEntry{
			HostID: it.HostID, Path: it.Path, Name: it.Name, IsDir: it.IsDir,
		})
	}
	allSameHost := true
	host := items[0].HostID
	for _, it := range items[1:] {
		if it.HostID != host {
			allSameHost = false
			break
		}
	}
	if runtime.GOOS == "darwin" && allSameHost && host != provider.LocalHostID && el.Dragging() {
		pp := payload
		pp.HostID = host
		if a.maybeStartMacOSPromiseDrag(pp, entries) {
			return el
		}
	}
	opts := mygotransfer.DragOptions{Operations: mygotransfer.Copy}
	el.DragDataFrom(func() mygotransfer.Data {
		sonarItem := mygotransfer.NewItem(mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(payload)))
		dragItems := []mygotransfer.Item{sonarItem}
		localPaths := make([]string, 0, len(items))
		for _, it := range items {
			if it.HostID == provider.LocalHostID {
				localPaths = append(localPaths, it.Path)
			}
		}
		if len(localPaths) > 0 {
			if fd, err := mygotransfer.FileData(localPaths...); err == nil {
				dragItems = append(dragItems, fd.Items()...)
			}
		} else if runtime.GOOS != "darwin" && len(entries) == 1 && !entries[0].IsDir {
			single := entries[0]
			dragItems[0] = mygotransfer.NewItem(
				mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(payload)),
				mygotransfer.Lazy(mygotransfer.FileList, func() ([]byte, error) {
					staged, err := a.stageSmallRemoteFileForOSDrag(single)
					if err != nil {
						return nil, err
					}
					fd, err := mygotransfer.FileData(staged)
					if err != nil {
						return nil, err
					}
					return fd.Read(mygotransfer.FileList)
				}),
			)
		}
		return mygotransfer.New(dragItems...)
	}, opts)
	return el
}

// moveStagedDragToDir handles dragging staged items out to a Sonar folder:
// successful items are moved and removed from staging.
func (a *App) moveStagedDragToDir(refs []StagedDragItem, destHost provider.HostID, destDir string) {
	if len(refs) == 0 || a.eng == nil || a.eng.Space == nil || a.eng.SpaceOps == nil {
		return
	}
	if a.isReadOnlyPathForHost(destHost, destDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	current, err := a.eng.Space.List(ctx)
	cancel()
	if err != nil {
		a.statusNote = a.tf("space.operation_failed", err.Error())
		return
	}
	byID := make(map[string]spacepkg.Item, len(current))
	for _, it := range current {
		byID[it.ID] = it
	}
	items := make([]spacepkg.Item, 0, len(refs))
	seen := map[string]bool{}
	var sameDirIDs []string
	for _, ref := range refs {
		if seen[ref.ID] {
			continue
		}
		seen[ref.ID] = true
		it, ok := byID[ref.ID]
		if !ok {
			continue
		}
		if it.HostID == destHost && samePathForHost(destHost, dirPathForHost(destHost, it.Path), destDir) {
			sameDirIDs = append(sameDirIDs, it.ID)
			continue
		}
		items = append(items, it)
	}
	if len(sameDirIDs) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = a.eng.Space.Remove(ctx, sameDirIDs)
		cancel()
		a.reloadSpaceItems()
		if len(items) == 0 {
			a.statusNote = a.t("space.already_in_destination")
			return
		}
	}
	if len(items) == 0 {
		return
	}
	itemsCopy := append([]spacepkg.Item(nil), items...)
	go func() {
		reqs := make([]localConflictRequest, 0, len(itemsCopy))
		for _, it := range itemsCopy {
			name := it.Name
			if name == "" {
				name = filepath.Base(it.Path)
			}
			reqs = append(reqs, localConflictRequest{
				Src:      it.Path,
				Dst:      joinPathForHost(destHost, destDir, name),
				Name:     name,
				SrcIsDir: it.IsDir,
			})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		ready, conflicts, used := a.planLocalConflicts(ctx, destHost, destDir, reqs)
		cancel()
		a.runOnUI(func() {
			a.openLocalConflictPlan(destHost, destDir, "space", ready, conflicts, used, func(pairs []fileops.MovePair, skipped int) {
				if len(pairs) == 0 {
					if skipped > 0 {
						a.statusNote = a.tf("note.move_skipped_only", skipped)
					}
					return
				}
				policies := policiesFromResolved(itemsCopy, pairs, destHost, destDir)
				a.launchSpaceMoveWithPolicies(itemsCopy, destHost, destDir, policies)
			})
		})
	}()
}

func (a *App) launchSpaceMoveWithPolicies(itemsCopy []spacepkg.Item, destHost provider.HostID, destDir string, policies map[string]transfer.ConflictPolicy) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		res, err := a.eng.SpaceOps.MoveItemsWithPolicies(ctx, itemsCopy, destHost, destDir, transfer.ConflictRename, policies)
		a.runOnUI(func() {
			if err != nil {
				a.statusNote = a.tf("space.operation_failed", err.Error())
				a.reloadSpaceItems()
				return
			}
			done := res.CompletedCount()
			failed := res.FailedCount()
			skipped := len(res.Items) - done - failed
			if failed == 0 && skipped == 0 {
				if done == 1 {
					a.statusNote = a.t("space.moved_one")
				} else {
					a.statusNote = a.tf("space.moved_many", done)
				}
			} else {
				a.statusNote = a.tf("space.partial_result", done, failed+skipped)
				resCopy := res
				a.spaceResult = &resCopy
				a.spaceResultOpen = true
				a.spaceResultTitle = a.t("space.move_result_title")
			}
			a.reloadSpaceItems()
			a.reloadVisibleTabs()
		})
	}()
}

func (a *App) viewSpaceResultModal(c *ui.Context) {
	p := a.palette
	res := a.spaceResult
	if res == nil {
		return
	}
	ui.Column(c).Width(520).Height(420).Padding(18).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, a.spaceResultTitle).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.tf("space.result_summary", res.CompletedCount(), len(res.Items)-res.CompletedCount())).FontSize(11.5).TextColor(p.TextMuted)
			})
			a.viewModalCloseButton(c, "space-result:close", false, func() {
				a.spaceResultOpen = false
				a.spaceResult = nil
			})
		})
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for i, r := range res.Items {
					row := ui.Row(c.Key("space-result:" + fmt.Sprintf("%d", i))).FillWidth().Height(34).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Background(p.BgSidebar)
					row.Children(func() {
						a.viewEntryRowIcon(c, r.Item.Entry())
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
							ui.Text(c, r.Item.Name).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
							if r.Error != "" {
								ui.Text(c, r.Error).FontSize(11).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
							}
						})
						status := a.t("space.result_completed")
						col := p.TextMuted
						if r.Status == "failed" {
							status = a.t("space.result_failed")
							col = p.AccentDanger
						} else if r.Status == "skipped" {
							status = a.t("space.result_skipped")
						}
						ui.Text(c, status).FontSize(11.5).FontWeight(500).TextColor(col).Shrink(0)
					})
				}
			})
		})
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			okBtn := ui.Box(c.Key("space-result:ok")).Padding(6, 16).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.ok")).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() {
				a.spaceResultOpen = false
				a.spaceResult = nil
			}
		})
	})
}

func (a *App) runOnUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

func (a *App) viewSpacePanelButton(c *ui.Context, key, label string, disabled, primary bool) bool {
	p := a.palette
	fg := p.TextSecondary
	if primary {
		fg = p.TechBlueText
	}
	if disabled {
		fg = p.TextMuted
	}
	btn := ui.Row(c.Key(key)).Height(24).Padding(0, 9).Radius(6).AlignItems(ui.Center).Gap(4).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label).Disabled(disabled)
	if btn.Hovered() && !disabled {
		btn.Background(p.BgHover)
	}
	if disabled {
		btn.Opacity(0.55)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	return !disabled && btn.Clicked()
}

func (a *App) viewSpacePanel(c *ui.Context) {
	items := a.spaceItems
	if len(items) == 0 {
		return
	}
	p := a.palette
	selectedItems := a.spacePanelSelectedItems()
	allSelected := a.spacePanelAllSelected()
	anySelected := len(selectedItems) > 0

	panel := ui.Column(c.Key("space-panel")).FillWidth().Height(106).Background(p.BgSidebar).
		BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle)

	dropOpts := mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}
	var pendingDrop func()
	dropHover := false
	if payload, over := ui.DragOver[DragPayload](panel); over && !payload.HasStaged() {
		dropHover = true
	}
	if _, over := ui.DataDragOver(panel, dropOpts); over {
		dropHover = true
	}
	if panel.FileDragOver() {
		dropHover = true
	}
	if payload, ok := ui.Drop[DragPayload](panel); ok {
		p := payload
		if !p.HasStaged() {
			pendingDrop = func() { a.addSpaceFromDragPayload(p) }
		}
	}
	if drop, ok := ui.DropData(panel, dropOpts); ok {
		d := drop
		pendingDrop = func() {
			if payload, ok := decodeSonarDragData(d.Data); ok {
				if !payload.HasStaged() {
					a.addSpaceFromDragPayload(payload)
				}
				return
			}
			if files, err := d.Data.Files(); err == nil && len(files) > 0 {
				a.addSpaceLocalPaths(files)
			}
		}
	}
	if files := panel.DroppedFiles(); len(files) > 0 {
		filesCopy := append([]string(nil), files...)
		pendingDrop = func() { a.addSpaceLocalPaths(filesCopy) }
	}
	if dropHover {
		panel.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
	}

	var actionAfterBuild func()

	panel.Children(func() {
		// Header: title, count, select all, put back, put all back.
		ui.Row(c.Key("space-panel:header")).FillWidth().Height(34).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, theme.IconSpace).Size(14, 14).TextColor(p.TechBlueText)
			ui.Text(c, a.t("space.panel.title")).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
			ui.Text(c, a.tf("space.panel.count", len(items))).FontSize(11).TextColor(p.TextMuted).SingleLine()
			ui.Spacer(c)
			selectAllLabel := a.t("space.panel.select_all")
			if allSelected {
				selectAllLabel = a.t("space.panel.deselect_all")
			}
			if a.viewSpacePanelButton(c, "space-panel:select-all", selectAllLabel, false, false) {
				if allSelected {
					a.spaceSelected = map[string]bool{}
					a.spaceAnchorID = ""
				} else {
					next := make(map[string]bool, len(items))
					for _, it := range items {
						next[it.ID] = true
					}
					a.spaceSelected = next
					if len(items) > 0 {
						a.spaceAnchorID = items[0].ID
					}
				}
			}
			if a.viewSpacePanelButton(c, "space-panel:restore", a.t("space.panel.restore"), !anySelected, false) {
				toRestore := a.spacePanelSelectedItems()
				actionAfterBuild = func() { a.unstageSpaceItems(toRestore) }
			}
			if a.viewSpacePanelButton(c, "space-panel:restore-all", a.t("space.panel.restore_all"), false, true) {
				actionAfterBuild = func() { a.unstageSpaceItems(append([]spacepkg.Item(nil), items...)) }
			}
		})

		// Horizontal small grid of tiles.
		var tileRects []spaceTileRect
		anyTileInteracted := false
		scrollEl := ui.ScrollHorizontal(c.Key("space-panel:scroll")).Grow(1).MinWidth(0).FillWidth().Height(68).
			Scrollbars(false).Padding(0, 12, 4, 12).Gap(6).AlignItems(ui.Center).TrackScroll(&a.spaceScroll)
		scrollEl.Children(func() {
			for idx, it := range items {
				tile := a.viewSpaceTile(c, idx, it, selectedItems, anySelected, allSelected, &tileRects, &anyTileInteracted)
				_ = tile
			}
		})
		a.updateSpacePanelMarquee(c, scrollEl, &a.spaceScroll, tileRects, anyTileInteracted)
	})

	if pendingDrop != nil {
		pendingDrop()
	}
	if actionAfterBuild != nil {
		actionAfterBuild()
	}
}

func (a *App) viewSpaceTile(c *ui.Context, idx int, it spacepkg.Item, selectedItems []spacepkg.Item, anySelected, allSelected bool, tileRects *[]spaceTileRect, anyTileInteracted *bool) ui.Element {
	p := a.palette
	selected := a.spaceSelected != nil && a.spaceSelected[it.ID]
	status := ""
	if a.spaceStatuses != nil {
		status = a.spaceStatuses[it.ID]
	}
	tile := ui.Column(c.Key("space-tile:"+it.ID)).Width(88).Height(60).Padding(3, 4).Gap(1).AlignItems(ui.Center).
		Radius(8).Border(1, transparentOf(p.BorderSubtle)).Cursor(ui.CursorPointer)

	dragItems := []spacepkg.Item{it}
	if selected && len(selectedItems) > 0 {
		dragItems = selectedItems
	}
	tile = a.attachSpaceTileDrag(tile, dragItems)
	iRect := tile.Bounds()
	if iRect.W > 0 && iRect.H > 0 {
		*tileRects = append(*tileRects, spaceTileRect{ID: it.ID, Bounds: iRect})
	}
	if tile.Pressed() || tile.Dragging() {
		*anyTileInteracted = true
	}
	a.glassTooltip(c, tile, a.spaceTileTooltip(it))

	if selected {
		tile.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
	} else if tile.Hovered() {
		tile.Background(p.BgHover)
	}
	if status == "missing" {
		tile.Opacity(0.72)
	}

	tile.PopoverMenu(func(m *ui.Menu) {
		restoreLabel := a.t("space.panel.restore")
		toRestore := []spacepkg.Item{it}
		if selected && len(selectedItems) > 0 {
			toRestore = append([]spacepkg.Item(nil), selectedItems...)
		}
		if m.Item(restoreLabel).Chosen() {
			a.unstageSpaceItems(toRestore)
		}
		if m.Item(a.t("space.panel.restore_all")).Chosen() {
			a.unstageSpaceItems(append([]spacepkg.Item(nil), a.spaceItems...))
		}
	}, a.contextMenuOptions())

	tile.Children(func() {
		iconWrap := ui.Box(c.Key("space-tile-icon:"+it.ID)).Size(24, 24).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		iconWrap.Children(func() {
			a.viewFileIcon(c, it.Entry(), 22, 64)
		})
		ui.Text(c, it.Name).FontSize(11).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().MaxWidth(80).Shrink(0)
		srcLine, srcCol := a.spaceTileSourceLine(it)
		ui.Text(c, srcLine).FontSize(9.5).TextColor(srcCol).SingleLine().TruncateMiddle().MaxWidth(80).Shrink(0)
		if selected || anySelected {
			chk := ui.Box(c.Key("space-tile-check:"+it.ID)).Absolute().Right(3).Top(3).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center).PassThrough()
			if selected {
				chk.Background(p.TechBlue).Children(func() {
					ui.Text(c, "✓").FontSize(9).FontWeight(700).TextColor(ui.Hex("#FFFFFF"))
				})
			} else {
				chk.Background(p.BgCanvas.Alpha(0.75)).Border(1, p.BorderDefault)
			}
		}
	})

	if tile.Clicked() {
		a.selectSpaceTile(it.ID, c.Modifiers(), idx)
	}
	return tile
}

func (a *App) viewSpaceDropStrip(c *ui.Context) {
	if len(a.spaceItems) > 0 {
		return
	}
	p := a.palette
	strip := ui.Row(c.Key("space-drop-strip")).Absolute().Right(14).Bottom(12).ZIndex(5).Width(190).Height(38).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		Radius(19).Background(p.BgElevated).Border(1, p.BorderDefault)
	dropOpts := mygotransfer.DropOptions{
		Formats:    []mygotransfer.Format{sonarDragFormat, mygotransfer.FileList},
		Operations: mygotransfer.Copy,
	}
	var pendingDrop func()
	dropHover := false
	if payload, over := ui.DragOver[DragPayload](strip); over && !payload.HasStaged() {
		dropHover = true
	}
	if _, over := ui.DataDragOver(strip, dropOpts); over {
		dropHover = true
	}
	if strip.FileDragOver() {
		dropHover = true
	}
	if payload, ok := ui.Drop[DragPayload](strip); ok {
		p := payload
		if !p.HasStaged() {
			pendingDrop = func() { a.addSpaceFromDragPayload(p) }
		}
	}
	if drop, ok := ui.DropData(strip, dropOpts); ok {
		d := drop
		pendingDrop = func() {
			if payload, ok := decodeSonarDragData(d.Data); ok {
				if !payload.HasStaged() {
					a.addSpaceFromDragPayload(payload)
				}
				return
			}
			if files, err := d.Data.Files(); err == nil && len(files) > 0 {
				a.addSpaceLocalPaths(files)
			}
		}
	}
	if files := strip.DroppedFiles(); len(files) > 0 {
		filesCopy := append([]string(nil), files...)
		pendingDrop = func() { a.addSpaceLocalPaths(filesCopy) }
	}
	if dropHover {
		strip.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
	}
	strip.Children(func() {
		ui.Icon(c, theme.IconSpace).Size(14, 14).TextColor(p.TechBlueText)
		ui.Text(c, a.t("space.panel.drop_here")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
		if dropHover {
			ui.Text(c, a.t("space.panel.drop_release")).FontSize(11).TextColor(p.AccentInfo)
		}
	})
	if pendingDrop != nil {
		pendingDrop()
	}
}

func (a *App) updateSpacePanelMarquee(c *ui.Context, container ui.Element, scroll *ui.ScrollState, tiles []spaceTileRect, anyTileInteracted bool) {
	cb := container.Bounds()
	px, py, ptrOver := container.PointerPosition()
	pressed := container.Pressed()
	pointInAnyItem := func(x, y float32) bool {
		for _, it := range tiles {
			b := it.Bounds
			if b.W > 0 && b.H > 0 && x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H {
				return true
			}
		}
		return false
	}
	tileSelection := func(sel ui.Rect) map[string]bool {
		sel = ui.Rect{X: sel.X - 1, Y: sel.Y - 1, W: sel.W + 2, H: sel.H + 2}
		next := map[string]bool{}
		if a.spaceMarquee.BaseSet != nil {
			for id, v := range a.spaceMarquee.BaseSet {
				if v {
					next[id] = true
				}
			}
		}
		for _, it := range tiles {
			// Convert window-space bounds into content-space coordinates.
			b := ui.Rect{X: it.Bounds.X - cb.X + scroll.X, Y: it.Bounds.Y - cb.Y, W: it.Bounds.W, H: it.Bounds.H}
			if rectsIntersect(sel, b) {
				next[it.ID] = true
			}
		}
		return next
	}

	if !a.spaceMarquee.Tracking {
		if pressed && ptrOver && !anyTileInteracted && cb.W > 0 && cb.H > 0 {
			additive := c.Modifiers()&(ui.Cmd|ui.Ctrl|ui.Shift) != 0
			var base map[string]bool
			if additive {
				base = make(map[string]bool)
				for id, v := range a.spaceSelected {
					if v {
						base[id] = true
					}
				}
			}
			a.spaceMarquee = spacePanelMarquee{
				Tracking:    true,
				ContainerID: container.ID(),
				AnchorX:     px + scroll.X,
				AnchorY:     py,
				PressX:      px,
				BaseSet:     base,
			}
		} else if !anyTileInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
			if c.Modifiers()&(ui.Cmd|ui.Ctrl) == 0 {
				a.spaceSelected = map[string]bool{}
				a.spaceAnchorID = ""
			}
		}
		return
	}

	m := &a.spaceMarquee
	if m.ContainerID != container.ID() || container.PressCanceled() {
		a.spaceMarquee = spacePanelMarquee{}
		return
	}
	if _, _, held := container.Dragged(); held {
		if !m.Active && (absFloat(px-m.PressX) >= 4 || absFloat(py-m.AnchorY) >= 4) {
			m.Active = true
			a.markWindowInteracted()
		}
		if m.Active {
			endX := max(0, min(px, cb.W))
			endY := max(0, min(py, cb.H))
			selRect := normalizedMarqueeRect(m.AnchorX, m.AnchorY, endX+scroll.X, endY)
			next := tileSelection(selRect)
			if !mapsEqualBool(a.spaceSelected, next) {
				c.AnimationFrame()
			}
			a.spaceSelected = next
			if len(next) > 0 && a.spaceAnchorID == "" && len(a.spaceItems) > 0 {
				a.spaceAnchorID = a.spaceItems[0].ID
			}
			accent := a.palette.AccentInfo
			fill := accent.Alpha(0.16)
			anchorX, anchorY := m.AnchorX, m.AnchorY
			scrollX := scroll.X
			container.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				overlay := normalizedMarqueeRect(r.X+anchorX-scrollX, r.Y+anchorY, r.X+endX, r.Y+endY)
				pt.Clip(r, 0, func() {
					pt.Fill(overlay, fill, 3)
					pt.Stroke(overlay, accent, 3, 1)
				})
			})
			m.scrollAtEdgeX(c, container, scroll, px, cb.W)
		}
		return
	}

	wasActive := a.spaceMarquee.Active
	a.spaceMarquee = spacePanelMarquee{}
	if wasActive {
		if len(a.spaceSelected) == 0 {
			a.spaceAnchorID = ""
		}
	} else if !anyTileInteracted && !pointInAnyItem(cb.X+px, cb.Y+py) && container.Clicked() {
		if c.Modifiers()&(ui.Cmd|ui.Ctrl) == 0 {
			a.spaceSelected = map[string]bool{}
			a.spaceAnchorID = ""
		}
	}
}

func (m *spacePanelMarquee) scrollAtEdgeX(c *ui.Context, container ui.Element, scroll *ui.ScrollState, x, width float32) {
	const (
		edgeSize = 28
		maxSpeed = 720
	)
	edge := min(float32(edgeSize), width/2)
	var speed float32
	switch {
	case x < edge && scroll.X > 0:
		speed = -maxSpeed * min(1, (edge-x)/edge)
	case x > width-edge && scroll.X < scroll.MaxX:
		speed = maxSpeed * min(1, (x-width+edge)/edge)
	default:
		m.LastScrollAt = time.Time{}
		return
	}
	now := c.Now()
	if !m.LastScrollAt.IsZero() && now.After(m.LastScrollAt) {
		elapsed := min(now.Sub(m.LastScrollAt), 32*time.Millisecond)
		scroll.X = max(0, min(scroll.X+speed*float32(elapsed.Seconds()), scroll.MaxX))
		container.TrackScroll(scroll)
	}
	m.LastScrollAt = now
	c.AnimationFrame()
}

func absFloat(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func mapsEqualBool(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
