package mainwin

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const nativeTagCategoryPrefix = "native:"

type nativeTagPickerTag struct {
	Key   string
	Name  string
	Color uint8
	Mixed bool
	State int // 0 unchecked, 1 checked, 2 mixed
}

func nativeTagCategoryID(key string) string {
	return nativeTagCategoryPrefix + key
}

func (t *Tab) nativeTagView() bool {
	return t != nil && strings.HasPrefix(t.CategoryID, nativeTagCategoryPrefix)
}

func (a *App) nativeTagCount(key string) int {
	for _, summary := range a.nativeTags {
		if summary.Key == key {
			return summary.Count
		}
	}
	return 0
}

func (a *App) categoryTotalCountForTab(t *Tab) int {
	if t != nil && t.nativeTagView() {
		return a.nativeTagCount(t.NativeTagKey)
	}
	return 0
}

// ensureNativeTagsLoaded refreshes the host-scoped sidebar cache only when the
// active host changes or an edit has invalidated it.
func (a *App) ensureNativeTagsLoaded(hostID provider.HostID) {
	if !a.eng.NativeTagIndexSupported(hostID) {
		a.nativeTags = nil
		a.nativeTagsHost = hostID
		a.nativeTagsLoaded = true
		a.nativeTagsLoading = false
		return
	}
	if a.nativeTagsLoaded && a.nativeTagsHost == hostID {
		return
	}
	a.refreshNativeTagSummaries(hostID)
}

func (a *App) refreshNativeTagSummaries(hostID provider.HostID) {
	if !a.eng.NativeTagIndexSupported(hostID) {
		a.nativeTags = nil
		a.nativeTagsHost = hostID
		a.nativeTagsLoaded = true
		a.nativeTagsLoading = false
		return
	}
	if a.nativeTagsHost != hostID {
		a.nativeTags = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	summaries, err := a.eng.NativeTagSummaries(ctx, hostID)
	a.nativeTagsHost = hostID
	a.nativeTagsLoaded = true
	a.nativeTagsLoading = false
	if err == nil {
		a.nativeTags = summaries
	}
}

func (a *App) invalidateNativeTags(hostID provider.HostID) {
	if a.nativeTagsHost == hostID {
		a.nativeTagsLoaded = false
	}
}

// syncNativeTagsForEntries refreshes xattr-derived cache rows from a live
// directory listing and then updates sidebar counts.
func (a *App) syncNativeTagsForEntries(ctx context.Context, hostID provider.HostID, entries []provider.Entry) {
	if !a.eng.NativeTagIndexSupported(hostID) {
		return
	}
	hasKnown := false
	for _, ent := range entries {
		if ent.NativeTagsKnown {
			hasKnown = true
			break
		}
	}
	if !hasKnown {
		return
	}
	if synced, err := a.eng.SyncNativeTagsForEntries(ctx, hostID, entries); err == nil && synced > 0 {
		a.refreshNativeTagSummaries(hostID)
	}
}

// hydrateNativeTagsAsync fills in Finder tags for directories where ListDir
// deliberately deferred per-file xattr reads (large directories). The call
// returns immediately; tags are read and cached in the background, then
// applied to the tab if it is still showing the same directory.
func (a *App) hydrateNativeTagsAsync(t *Tab, hostID provider.HostID, dir string, gen uint64, entries []provider.Entry) {
	if t == nil || !a.eng.NativeTagIndexSupported(hostID) {
		return
	}
	pending := make([]provider.Entry, 0)
	for _, ent := range entries {
		if !ent.NativeTagsKnown {
			pending = append(pending, ent)
		}
	}
	if len(pending) == 0 {
		return
	}
	if a.win == nil && a.dirLoadAsyncFn == nil {
		tags, synced := a.readNativeTagsBatch(hostID, pending)
		a.applyHydratedNativeTags(t, hostID, tags)
		if synced > 0 {
			a.refreshNativeTagSummaries(hostID)
		}
		return
	}
	go func() {
		tags, synced := a.readNativeTagsBatch(hostID, pending)
		if len(tags) == 0 {
			return
		}
		win := a.win
		if win == nil {
			return
		}
		win.Update(func() {
			if a.win != win || t.HostID != hostID || t.Dir != dir || t.DirGen != gen {
				return
			}
			a.applyHydratedNativeTags(t, hostID, tags)
			if synced > 0 {
				a.invalidateNativeTags(hostID)
				a.refreshNativeTagSummaries(hostID)
			}
		})
	}()
}

func (a *App) readNativeTagsBatch(hostID provider.HostID, pending []provider.Entry) (map[string][]provider.NativeTag, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tags := make(map[string][]provider.NativeTag, len(pending))
	var mu sync.Mutex
	jobs := make(chan provider.Entry)
	var wg sync.WaitGroup
	workers := 8
	if len(pending) < workers {
		workers = len(pending)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ent := range jobs {
				if ctx.Err() != nil {
					return
				}
				read, err := a.eng.ReadNativeTags(ctx, hostID, ent.Path)
				if err != nil {
					continue
				}
				mu.Lock()
				tags[ent.Path] = read
				mu.Unlock()
			}
		}()
	}
sendJobs:
	for _, ent := range pending {
		select {
		case jobs <- ent:
		case <-ctx.Done():
			break sendJobs
		}
	}
	close(jobs)
	wg.Wait()

	hydrated := make([]provider.Entry, 0, len(tags))
	for _, ent := range pending {
		read, ok := tags[ent.Path]
		if !ok {
			continue
		}
		ent.NativeTags = read
		ent.NativeTagsKnown = true
		hydrated = append(hydrated, ent)
	}
	synced := 0
	if len(hydrated) > 0 {
		if n, err := a.eng.SyncNativeTagsForEntries(ctx, hostID, hydrated); err == nil {
			synced = n
		}
	}
	return tags, synced
}

func (a *App) applyHydratedNativeTags(t *Tab, hostID provider.HostID, tags map[string][]provider.NativeTag) {
	if t == nil || len(tags) == 0 {
		return
	}
	changed := false
	for i := range t.Entries {
		if read, ok := tags[t.Entries[i].Path]; ok {
			t.Entries[i].NativeTags = read
			t.Entries[i].NativeTagsKnown = true
			changed = true
		}
	}
	for i := range t.TreeChildren {
		for j := range t.TreeChildren[i] {
			if read, ok := tags[t.TreeChildren[i][j].Path]; ok {
				t.TreeChildren[i][j].NativeTags = read
				t.TreeChildren[i][j].NativeTagsKnown = true
			}
		}
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab.PreviewRoot == nil {
			continue
		}
		tab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.HostID != hostID {
				return
			}
			if read, ok := tags[pt.Path]; ok {
				pt.Plan.Entry.NativeTags = read
				pt.Plan.Entry.NativeTagsKnown = true
			}
		})
	}
	if changed {
		a.applyFilterAndSort(t)
	}
}

func (a *App) refreshNativeTagsFromIndex() {
	t := a.curTab()
	if t == nil || !a.eng.NativeTagIndexSupported(t.HostID) {
		return
	}
	a.refreshNativeTagSummaries(t.HostID)
	if t.nativeTagView() && !t.browsingResultsPending() && !t.CategoryLoadingMore {
		a.loadCategoryPage(t, false, false)
	}
}

func finderTagColor(color uint8, mixed bool, p theme.Palette) ui.Color {
	if mixed {
		return p.TextMuted
	}
	switch color {
	case 1:
		return ui.Hex("#8E8E93")
	case 2:
		return ui.Hex("#34C759")
	case 3:
		return ui.Hex("#AF52DE")
	case 4:
		return ui.Hex("#007AFF")
	case 5:
		return ui.Hex("#FFCC00")
	case 6:
		return ui.Hex("#FF3B30")
	case 7:
		return ui.Hex("#FF9500")
	default:
		return p.BorderStrong
	}
}

func (a *App) viewNativeTagSidebar(c *ui.Context, t *Tab) {
	hostID := provider.LocalHostID
	if !a.eng.NativeTagIndexSupported(hostID) {
		return
	}
	a.ensureNativeTagsLoaded(hostID)
	if len(a.nativeTags) == 0 {
		return
	}
	p := a.palette
	ui.Row(c).FillWidth().Padding(12, 8, 4, 8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.t("sidebar.tags")).FontSize(11).FontWeight(500).TextColor(p.TextMuted).Grow(1)
	})
	for _, summary := range a.nativeTags {
		tag := summary
		active := t != nil && t.nativeTagView() && t.HostID == hostID && t.NativeTagKey == tag.Key
		row := ui.Row(c.Key("sidebar:native-tag:" + string(hostID) + ":" + tag.Key)).
			FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer).
			Drag(SidebarDragPayload{
				Kind:     SidebarDragNativeTag,
				HostID:   hostID,
				TagKey:   tag.Key,
				TagName:  tag.Name,
				TagColor: tag.Color,
				TagMixed: tag.Mixed,
			})
		targetBg := transparentOf(p.BgHover)
		targetText := p.TextSecondary
		if active {
			targetBg = p.BgActive
			targetText = p.TextPrimary
		} else if row.Hovered() {
			targetBg = p.BgHover
			targetText = p.TextPrimary
		}
		bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
		textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
		if bg.A > 0 {
			row.Background(bg)
		}
		if payload, over := ui.DragOver[DragPayload](row); over && !payload.CopyOnly {
			row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DragPayload](row); ok && !payload.CopyOnly {
			if payload.HostID == hostID {
				a.applyNativeTagToPaths(payload.HostID, payload.Paths, tag)
			} else {
				a.statusNote = a.t("native_tags.same_host_only")
			}
		}
		row.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openNativeTagInNewTab(a.activeDirPaneID, hostID, tag)
			}
			a.appendOpenInNewWindowItem(m, NewNativeTagWindowTarget(hostID, tag))
			canSplit := a.dirPaneCount() < maxDirPanes
			if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
				a.splitDirWithNativeTag(a.activeDirPaneID, hostID, tag, SplitHorizontal)
			}
			if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
				a.splitDirWithNativeTag(a.activeDirPaneID, hostID, tag, SplitVertical)
			}
		}, a.contextMenuOptions())
		row.Children(func() {
			ui.Box(c).Size(9, 9).Radius(99).Background(finderTagColor(tag.Color, tag.Mixed, p))
			ui.Text(c, "#"+tag.Name).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
			pill := ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg)
			pill.Children(func() {
				ui.Text(c, formatCompactCount(tag.Count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo).SingleLine()
			})
		})
		if row.Clicked() {
			a.navigateSidebarNativeTag(t, tag)
		}
	}
	ui.Box(c).FillWidth().Height(2)
}

func (a *App) navigateSidebarNativeTag(t *Tab, summary store.NativeTagSummary) {
	if t == nil {
		return
	}
	hostID := provider.LocalHostID
	if t.HostID != hostID {
		a.navigateSidebarLocation(t, hostID, a.hostHomeDir(hostID))
	}
	a.navigateNativeTag(t, summary)
}

// prepareNativeTagTab switches tab state to a Finder tag collection without
// loading its pages. Initial window seeding and navigation share it.
func (a *App) prepareNativeTagTab(t *Tab, summary store.NativeTagSummary) {
	if t == nil {
		return
	}
	a.clearOnboardingState(t)
	a.clearWorkspaceContext(t)
	if t.NativeTagKey != summary.Key || t.FilterText != "" {
		t.clearBrowsingResults()
	}
	t.resetCategoryLoading()
	t.NativeTagKey = summary.Key
	t.NativeTagName = summary.Name
	t.NativeTagColor = summary.Color
	t.NativeTagMixed = summary.Mixed
	t.CategoryID = nativeTagCategoryID(summary.Key)
	t.CategoryLbl = "#" + summary.Name
	t.CategoryTotal = summary.Count
	t.clearAppResourceState()
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.deselectAll()
}

func (a *App) navigateNativeTag(t *Tab, summary store.NativeTagSummary) {
	if t == nil || !a.eng.NativeTagIndexSupported(t.HostID) {
		return
	}
	a.markWindowInteracted()
	a.prepareNativeTagTab(t, summary)
	a.syncActiveDirWatches()
	a.loadTab(t)
}

func (a *App) applyNativeTagToPaths(hostID provider.HostID, paths []string, summary store.NativeTagSummary) {
	if !a.eng.NativeTagsSupported(hostID) || len(paths) == 0 {
		return
	}
	color := summary.Color
	if c, ok := a.eng.NativeTagColor(context.Background(), hostID, summary.Name); ok {
		color = c
	}
	apply := func() {
		res, err := a.eng.ApplyNativeTags(context.Background(), hostID, paths, []engine.NativeTagChange{{
			Tag: provider.NativeTag{Name: summary.Name, Color: color},
			Add: true,
		}})
		if a.win != nil {
			a.win.Update(func() { a.finishNativeTagApply(hostID, paths, res, err) })
			return
		}
		a.finishNativeTagApply(hostID, paths, res, err)
	}
	if a.win != nil {
		go apply()
		return
	}
	apply()
}

func (a *App) openNativeTagPicker(t *Tab, ent provider.Entry) {
	if t == nil || t.readOnlyVirtualView() || !a.eng.NativeTagsSupported(ent.HostID) || !ent.NativeTagsKnown {
		return
	}
	a.markWindowInteracted()
	ents := a.selectedEntries(t)
	selected := false
	for _, candidate := range ents {
		if candidate.Path == ent.Path && candidate.HostID == ent.HostID {
			selected = true
			break
		}
	}
	if !selected {
		ents = []provider.Entry{ent}
	}
	for _, candidate := range ents {
		if !candidate.NativeTagsKnown {
			a.statusNote = a.t("native_tags.unavailable")
			return
		}
	}
	paths := make([]string, 0, len(ents))
	type candidateTag struct {
		name   string
		color  uint8
		colors map[uint8]int
		mixed  bool
	}
	candidates := make(map[string]candidateTag)
	present := make(map[string]int)
	addCandidate := func(tags []provider.NativeTag) {
		for _, tag := range tags {
			key := nativetag.Key(tag.Name)
			if key == "" {
				continue
			}
			if existing, ok := candidates[key]; !ok {
				candidates[key] = candidateTag{
					name: tag.Name, color: tag.Color,
					colors: map[uint8]int{tag.Color: 1},
				}
			} else {
				if existing.colors == nil {
					existing.colors = make(map[uint8]int)
				}
				existing.colors[tag.Color]++
				if existing.name == "" || tag.Name < existing.name {
					existing.name = tag.Name
				}
				if existing.color != tag.Color {
					existing.mixed = true
				}
				candidates[key] = existing
			}
		}
	}
	candidatePaths := make(map[string]struct{}, len(t.Entries))
	for _, candidate := range t.Entries {
		candidatePaths[candidate.Path] = struct{}{}
		if candidate.NativeTagsKnown {
			addCandidate(candidate.NativeTags)
		}
	}
	for _, candidate := range ents {
		paths = append(paths, candidate.Path)
		if _, ok := candidatePaths[candidate.Path]; !ok {
			addCandidate(candidate.NativeTags)
		}
		seen := make(map[string]struct{}, len(candidate.NativeTags))
		for _, tag := range candidate.NativeTags {
			key := nativetag.Key(tag.Name)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			present[key]++
		}
	}
	if a.eng.NativeTagIndexSupported(ent.HostID) {
		for _, summary := range a.nativeTagsForHost(ent.HostID) {
			key := summary.Key
			if existing, ok := candidates[key]; !ok {
				candidates[key] = candidateTag{name: summary.Name, color: summary.Color, mixed: summary.Mixed}
			} else {
				if existing.name == "" || summary.Name < existing.name {
					existing.name = summary.Name
				}
				if summary.Mixed {
					existing.mixed = true
				}
				candidates[key] = existing
			}
		}
	}
	keys := make([]string, 0, len(candidates))
	for key := range candidates {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	tags := make([]nativeTagPickerTag, 0, len(keys))
	initial := make(map[string]int, len(keys))
	for _, key := range keys {
		cand := candidates[key]
		if len(cand.colors) > 0 {
			bestColor := uint8(0)
			bestCount := -1
			for color, count := range cand.colors {
				if count > bestCount || (count == bestCount && color < bestColor) {
					bestColor = color
					bestCount = count
				}
			}
			cand.color = bestColor
			if len(cand.colors) > 1 {
				cand.mixed = true
			}
		}
		state := 0
		switch {
		case present[key] > 0 && present[key] == len(paths):
			state = 1
		case present[key] > 0:
			state = 2
		}
		tags = append(tags, nativeTagPickerTag{
			Key: key, Name: cand.name, Color: cand.color, Mixed: cand.mixed, State: state,
		})
		initial[key] = state
	}
	a.nativeTagPickerOpen = true
	a.nativeTagPickerHost = ent.HostID
	a.nativeTagPickerPaths = paths
	a.nativeTagPickerQuery = ""
	a.nativeTagPickerTags = tags
	a.nativeTagPickerInitial = initial
	a.nativeTagPickerErr = ""
	a.nativeTagPickerNewName = ""
	a.nativeTagPickerNewColor = 0
	a.nativeTagPickerBusy = false
}

func (a *App) nativeTagsForHost(hostID provider.HostID) []store.NativeTagSummary {
	if a.nativeTagsHost == hostID && a.nativeTagsLoaded {
		return a.nativeTags
	}
	a.refreshNativeTagSummaries(hostID)
	return a.nativeTags
}

func (a *App) toggleNativeTagPickerTag(index int) {
	if index < 0 || index >= len(a.nativeTagPickerTags) {
		return
	}
	tag := &a.nativeTagPickerTags[index]
	switch tag.State {
	case 1:
		tag.State = 0
	case 2:
		tag.State = 1
	default:
		tag.State = 1
	}
}

func (a *App) addNativeTagFromPicker() {
	name := strings.TrimSpace(a.nativeTagPickerNewName)
	if name == "" {
		a.nativeTagPickerErr = a.t("native_tags.name_empty")
		return
	}
	if err := nativetag.Validate([]provider.NativeTag{{Name: name, Color: a.nativeTagPickerNewColor}}); err != nil {
		a.nativeTagPickerErr = err.Error()
		return
	}
	key := nativetag.Key(name)
	for i := range a.nativeTagPickerTags {
		if a.nativeTagPickerTags[i].Key == key {
			a.nativeTagPickerTags[i].State = 1
			a.nativeTagPickerNewName = ""
			a.nativeTagPickerErr = ""
			return
		}
	}
	a.nativeTagPickerTags = append(a.nativeTagPickerTags, nativeTagPickerTag{
		Key: key, Name: name, Color: a.nativeTagPickerNewColor, State: 1,
	})
	sort.SliceStable(a.nativeTagPickerTags, func(i, j int) bool {
		return strings.ToLower(a.nativeTagPickerTags[i].Name) < strings.ToLower(a.nativeTagPickerTags[j].Name)
	})
	a.nativeTagPickerNewName = ""
	a.nativeTagPickerErr = ""
}

func (a *App) applyNativeTagPicker() {
	if a.nativeTagPickerBusy || len(a.nativeTagPickerPaths) == 0 {
		return
	}
	changes := make([]engine.NativeTagChange, 0, len(a.nativeTagPickerTags))
	for _, tag := range a.nativeTagPickerTags {
		initial, existed := a.nativeTagPickerInitial[tag.Key]
		if !existed {
			initial = 0
		}
		if tag.State == initial || tag.State == 2 {
			continue
		}
		color := tag.Color
		if tag.State == 1 {
			if dominant, ok := a.eng.NativeTagColor(context.Background(), a.nativeTagPickerHost, tag.Name); ok {
				color = dominant
			}
		}
		changes = append(changes, engine.NativeTagChange{
			Tag: provider.NativeTag{Name: strings.TrimSpace(tag.Name), Color: color},
			Add: tag.State == 1,
		})
	}
	if len(changes) == 0 {
		a.nativeTagPickerOpen = false
		return
	}
	a.nativeTagPickerBusy = true
	a.nativeTagPickerErr = ""
	hostID := a.nativeTagPickerHost
	paths := append([]string(nil), a.nativeTagPickerPaths...)
	apply := func() {
		res, err := a.eng.ApplyNativeTags(context.Background(), hostID, paths, changes)
		if a.win != nil {
			a.win.Update(func() {
				a.nativeTagPickerBusy = false
				a.finishNativeTagApply(hostID, paths, res, err)
			})
			return
		}
		a.nativeTagPickerBusy = false
		a.finishNativeTagApply(hostID, paths, res, err)
	}
	if a.win != nil {
		go apply()
		return
	}
	apply()
}

func (a *App) finishNativeTagApply(hostID provider.HostID, paths []string, res engine.NativeTagApplyResult, err error) {
	if err != nil {
		msg := err.Error()
		if a.nativeTagPickerOpen {
			a.nativeTagPickerErr = msg
		}
		a.statusNote = a.tf("native_tags.apply_failed", msg)
		return
	}
	if a.nativeTagPickerOpen {
		a.nativeTagPickerOpen = false
	}
	a.updateVisibleNativeTags(hostID, paths)
	a.invalidateNativeTags(hostID)
	a.refreshNativeTagSummaries(hostID)
	a.reloadVisibleTabs()
	if res.Updated > 0 {
		a.statusNote = a.tf("native_tags.applied", res.Updated)
	}
	if res.IndexErr != nil {
		a.statusNote = a.tf("native_tags.index_failed", res.IndexErr.Error())
	}
}

func (a *App) updateVisibleNativeTags(hostID provider.HostID, paths []string) {
	targets := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		targets[path] = struct{}{}
	}
	updates := make(map[string][]provider.NativeTag)
	read := func(path string) []provider.NativeTag {
		if tags, ok := updates[path]; ok {
			return tags
		}
		tags, err := a.eng.ReadNativeTags(context.Background(), hostID, path)
		if err != nil {
			return nil
		}
		updates[path] = tags
		return tags
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil || t.HostID != hostID {
			continue
		}
		for i := range t.Entries {
			ent := &t.Entries[i]
			if _, ok := targets[ent.Path]; !ok {
				continue
			}
			ent.NativeTags = read(ent.Path)
			ent.NativeTagsKnown = true
		}
		for i := range t.TreeChildren {
			for j := range t.TreeChildren[i] {
				ent := &t.TreeChildren[i][j]
				if _, ok := targets[ent.Path]; !ok {
					continue
				}
				ent.NativeTags = read(ent.Path)
				ent.NativeTagsKnown = true
			}
		}
		a.applyFilterAndSort(t)
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab.PreviewRoot == nil {
			continue
		}
		tab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.HostID != hostID {
				return
			}
			if _, ok := targets[pt.Path]; !ok {
				return
			}
			pt.Plan.Entry.NativeTags = read(pt.Path)
			pt.Plan.Entry.NativeTagsKnown = true
		})
	}
}

func (a *App) viewNativeTagPicker(c *ui.Context) {
	p := a.palette
	hasChanges := false
	for _, tag := range a.nativeTagPickerTags {
		initial, ok := a.nativeTagPickerInitial[tag.Key]
		if !ok {
			initial = 0
		}
		if tag.State != initial && tag.State != 2 {
			hasChanges = true
			break
		}
	}
	ui.Column(c).Width(560).MaxHeight(560).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(15, 15).TextColor(p.TextSecondary)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, a.tf("native_tags.picker_title", len(a.nativeTagPickerPaths))).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("native_tags.picker_subtitle")).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
		})

		ui.Box(c).FillWidth().Padding(10, 14, 6, 14).Children(func() {
			field := ui.Row(c.Key("native-tags:search")).FillWidth().Height(34).PaddingX(9).AlignItems(ui.Center).Gap(7).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
			field.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).TextColor(p.TextMuted)
				a.styledTextInput(c, &a.nativeTagPickerQuery).Placeholder(a.t("native_tags.search_placeholder")).AutoFocus()
			})
		})

		query := strings.ToLower(strings.TrimSpace(a.nativeTagPickerQuery))
		visible := make([]int, 0, len(a.nativeTagPickerTags))
		for i, tag := range a.nativeTagPickerTags {
			if query == "" || strings.Contains(strings.ToLower(tag.Name), query) {
				visible = append(visible, i)
			}
		}
		if len(visible) == 0 {
			ui.Box(c).FillWidth().Padding(22).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("native_tags.no_existing")).FontSize(12.5).TextColor(p.TextMuted)
			})
		} else {
			ui.Scroll(c).FillWidth().Height(float32(min(280, 38*len(visible)+8))).Children(func() {
				ui.Column(c).FillWidth().PaddingX(8).Gap(1).Children(func() {
					for _, idx := range visible {
						i := idx
						tag := a.nativeTagPickerTags[i]
						row := ui.Row(c.Key("native-tags:row:" + tag.Key)).FillWidth().Height(36).PaddingX(8).Gap(9).
							AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
						if row.Hovered() {
							row.Background(p.BgHover)
						}
						row.Children(func() {
							chk := ui.Box(c).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
							switch tag.State {
							case 1:
								chk.Background(p.TextPrimary).Children(func() {
									ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(p.BgCanvas)
								})
							case 2:
								chk.Background(p.BgActive).Border(1, p.BorderStrong).Children(func() {
									ui.Box(c).Width(8).Height(2).Radius(1).Background(p.TextPrimary)
								})
							default:
								chk.Border(1, p.BorderStrong)
							}
							ui.Box(c).Size(10, 10).Radius(99).Background(finderTagColor(tag.Color, tag.Mixed, p))
							ui.Text(c, "#"+tag.Name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
						})
						if row.Clicked() {
							a.toggleNativeTagPickerTag(i)
						}
					}
				})
			})
		}

		ui.Box(c).FillWidth().Padding(8, 14).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Column(c).FillWidth().Gap(7).Children(func() {
				ui.Text(c, a.t("native_tags.new_tag")).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted)
				row := ui.Row(c).FillWidth().Height(34).Gap(8).AlignItems(ui.Center)
				row.Children(func() {
					field := ui.Row(c.Key("native-tags:new-name")).Grow(1).Height(32).PaddingX(8).AlignItems(ui.Center).
						Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
					field.Children(func() {
						inp := a.styledTextInput(c, &a.nativeTagPickerNewName).
							Placeholder(a.t("native_tags.new_placeholder"))
						if inp.Submitted() {
							a.addNativeTagFromPicker()
						}
					})
					for color := uint8(0); color <= 7; color++ {
						swatchColor := color
						sw := ui.Box(c.Key(fmt.Sprintf("native-tags:color:%d", color))).Size(18, 18).Radius(99).
							Background(finderTagColor(swatchColor, false, p)).Cursor(ui.CursorPointer)
						if a.nativeTagPickerNewColor == swatchColor {
							sw.Border(2, p.TextPrimary)
						} else {
							sw.Border(1, p.BorderDefault)
						}
						a.glassTooltip(c, sw, a.tf("native_tags.color", swatchColor))
						if sw.Clicked() {
							a.nativeTagPickerNewColor = swatchColor
						}
					}
					add := ui.Box(c.Key("native-tags:add")).Padding(5, 9).Radius(6).Background(p.BgActive).Cursor(ui.CursorPointer).Children(func() {
						ui.Text(c, a.t("native_tags.add")).FontSize(11.5).TextColor(p.TextPrimary)
					})
					if add.Clicked() {
						a.addNativeTagFromPicker()
					}
				})
			})
		})

		if a.nativeTagPickerErr != "" {
			ui.Box(c).FillWidth().Padding(2, 16).Children(func() {
				ui.Text(c, a.nativeTagPickerErr).FontSize(11.5).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			})
		}

		ui.Row(c).FillWidth().Padding(11, 16).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Text(c, a.tf("native_tags.selected", len(a.nativeTagPickerPaths))).FontSize(11.5).TextColor(p.TextMuted)
			ui.Spacer(c)
			cancel := ui.Box(c.Key("native-tags:cancel")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancel.Clicked() {
				a.nativeTagPickerOpen = false
			}
			apply := ui.Box(c.Key("native-tags:apply")).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				label := a.t("native_tags.apply")
				if a.nativeTagPickerBusy {
					label = a.t("native_tags.applying")
				}
				ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if apply.Clicked() && (hasChanges || a.nativeTagPickerBusy) {
				a.applyNativeTagPicker()
			}
		})
	})
}

// entryNativeTagDisplay returns the primary Finder tag for tag-capable hosts.
func (a *App) entryNativeTagDisplay(ent provider.Entry) (string, int, uint8, bool) {
	if !a.eng.NativeTagsSupported(ent.HostID) || len(ent.NativeTags) == 0 {
		return "", 0, 0, false
	}
	first := ent.NativeTags[0]
	return first.Name, len(ent.NativeTags) - 1, first.Color, true
}

func (a *App) crossHostTransferNote(srcHost, dstHost provider.HostID, note string) string {
	if srcHost == dstHost || !a.eng.NativeTagsSupported(srcHost) || a.eng.NativeTagsSupported(dstHost) {
		return note
	}
	return note + " " + a.tf("note.native_tags_not_copied", dstHost)
}

const inlineNativeTagMaxWidth float32 = 120

// viewEntryInlineTag renders the compact primary Finder tag immediately after
// the entry name. Entries without tags render nothing at all.
func (a *App) viewEntryInlineTag(c *ui.Context, t *Tab, ent provider.Entry) {
	tag, extra, color, isNative := a.entryNativeTagDisplay(ent)
	if tag == "" {
		return
	}
	p := a.palette
	native := a.eng.NativeTagsSupported(ent.HostID)
	editable := native && ent.NativeTagsKnown && t != nil && !t.readOnlyVirtualView()
	cell := ui.Box(c.Key("inlinetag:" + string(ent.HostID) + ":" + ent.Path)).
		MaxWidth(inlineNativeTagMaxWidth).Shrink(0).AlignItems(ui.Start)
	if editable {
		cell.Cursor(ui.CursorPointer)
		a.glassTooltip(c, cell, a.t("native_tags.edit_hint"))
	} else if native && !ent.NativeTagsKnown {
		a.glassTooltip(c, cell, a.t("native_tags.unavailable"))
	}
	cell.Children(func() {
		pill := ui.Box(c).MaxWidth(inlineNativeTagMaxWidth).Padding(1, 6).Radius(99).Border(1, p.BorderDefault)
		pill.Children(func() {
			ui.Row(c).MaxWidthPercent(100).AlignItems(ui.Center).Gap(4).Children(func() {
				if isNative {
					ui.Box(c).Size(6, 6).Radius(99).Background(finderTagColor(color, false, p)).Shrink(0)
				}
				label := "#" + tag
				if extra > 0 {
					label += fmt.Sprintf(" +%d", extra)
				}
				ui.Text(c, label).FontSize(10.5).TextColor(p.TextSecondary).
					SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
			})
		})
	})
	if editable && cell.Clicked() {
		if !t.isPathSelected(ent.Path, t.SelectedIdx) {
			t.clearSelection()
			a.selectPathInTab(t, ent.Path)
		}
		a.openNativeTagPicker(t, ent)
	}
}

func (a *App) viewInspectorNativeTags(c *ui.Context, pt *PreviewTab) bool {
	if pt == nil {
		return false
	}
	ent := pt.Plan.Entry
	if !a.eng.NativeTagsSupported(ent.HostID) {
		return false
	}
	p := a.palette
	a.inspectorSectionHeader(c, a.t("inspector.native_tags"), &pt.InspectNativeTagsOpen)
	if !pt.InspectNativeTagsOpen {
		return true
	}
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		if len(ent.NativeTags) == 0 {
			ui.Text(c, a.t("native_tags.none")).FontSize(12).TextColor(p.TextMuted)
		} else {
			for _, tag := range ent.NativeTags {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Box(c).Size(8, 8).Radius(99).Background(finderTagColor(tag.Color, false, p))
					ui.Text(c, "#"+tag.Name).FontSize(12).TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1)
				})
			}
		}
		label := a.t("native_tags.edit_hint")
		col := p.AccentInfo
		if !ent.NativeTagsKnown {
			label = a.t("native_tags.unavailable")
			col = p.TextMuted
		}
		edit := ui.Box(c.Key("inspector:edit-native-tags")).Padding(3, 0)
		if ent.NativeTagsKnown {
			edit.Cursor(ui.CursorPointer)
		}
		edit.Children(func() {
			ui.Text(c, label).FontSize(11.5).TextColor(col)
		})
		if edit.Clicked() && ent.NativeTagsKnown {
			t := a.curTab()
			if t == nil || t.HostID != ent.HostID {
				t = &Tab{HostID: ent.HostID, Dir: dirPathForHost(ent.HostID, ent.Path)}
			}
			a.openNativeTagPicker(t, ent)
		}
	})
	return true
}
