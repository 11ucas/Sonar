package mainwin

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	wsdef "github.com/11ucas/sonar/internal/workspace"
	"github.com/egoist/mygo/ui"
)

const (
	workspaceCategoryPrefix = "workspace:"
	workspaceHistoryPrefix  = "\x00workspace:"
)

func workspaceCategoryID(id string) string { return workspaceCategoryPrefix + id }

func workspaceIDFromCategory(cat string) string {
	return strings.TrimPrefix(cat, workspaceCategoryPrefix)
}

func encodeWorkspaceHistory(id string) string { return workspaceHistoryPrefix + id }

func decodeWorkspaceHistory(raw string) (string, bool) {
	if !strings.HasPrefix(raw, workspaceHistoryPrefix) {
		return "", false
	}
	id := strings.TrimPrefix(raw, workspaceHistoryPrefix)
	return id, id != ""
}

// decodeWorkspaceCrumbPath extracts the workspace ID from a virtual
// breadcrumb path (see breadcrumbsForTab), empty for real paths.
func decodeWorkspaceCrumbPath(p string) string {
	if id, ok := decodeWorkspaceHistory(p); ok {
		return id
	}
	return ""
}

func (t *Tab) workspaceView() bool {
	return t != nil && t.WorkspaceID != ""
}

func (t *Tab) workspaceRoot() string {
	if t == nil || !t.workspaceView() {
		return ""
	}
	return t.WorkspaceID
}

type workspaceResolvedMember struct {
	Member      config.WorkspaceMemberConfig
	Entry       provider.Entry
	HostID      provider.HostID
	HostOK      bool
	HostOnline  bool
	HostRemoved bool
	Missing     bool
	Offline     bool
}

func (m workspaceResolvedMember) unavailable() bool {
	return m.Missing || m.Offline || m.HostRemoved || !m.HostOK
}

func (a *App) workspacesSnapshot() []config.WorkspaceConfig {
	if a.eng == nil {
		return nil
	}
	return a.eng.WorkspacesSnapshot()
}

func (a *App) rebuildWorkspacesFromConfig() {
	a.workspaces = a.workspacesSnapshot()
}

func (a *App) persistWorkspaces(items []config.WorkspaceConfig) {
	if a.eng == nil {
		return
	}
	a.eng.SetWorkspaces(items)
	a.workspaceMemberVersion++
	a.rebuildWorkspacesFromConfig()
}

func (a *App) workspaceByID(id string) (config.WorkspaceConfig, bool) {
	return wsdef.Find(a.workspaces, id)
}

func (a *App) workspaceNameTaken(name, excludeID string) bool {
	return wsdef.NameTaken(a.workspaces, name, excludeID)
}

// workspaceIconGlyph maps the persisted preset key to an emoji-style glyph.
// Custom emoji values render as their first grapheme cluster, so a pasted
// emoji (with variation selector / ZWJ sequence) keeps working. Unknown
// preset-like keys fall back to the folder glyph.
func workspaceIconGlyph(key string) string {
	trimmed := strings.TrimSpace(key)
	switch strings.ToLower(trimmed) {
	case "folder", "":
		return "📁"
	case "star":
		return "⭐"
	case "code":
		return "💻"
	case "image":
		return "🖼️"
	case "archive":
		return "🗄️"
	case "home":
		return "🏠"
	case "cloud":
		return "☁️"
	case "database":
		return "🗃️"
	case "briefcase":
		return "💼"
	case "terminal":
		return "⌨️"
	case "doc":
		return "📄"
	case "grid":
		return "🧩"
	case "rocket":
		return "🚀"
	case "gear":
		return "⚙️"
	case "package":
		return "📦"
	case "globe":
		return "🌐"
	case "server":
		return "🖥️"
	case "lock":
		return "🔒"
	case "music":
		return "🎵"
	case "video":
		return "🎬"
	case "book":
		return "📚"
	case "wrench":
		return "🔧"
	case "flask":
		return "🧪"
	case "sparkles":
		return "✨"
	default:
		if isEmojiLikeKey(trimmed) {
			return firstGrapheme(trimmed)
		}
		return "📁"
	}
}

// isEmojiLikeKey reports whether a custom icon value should be treated as
// an emoji/symbol rather than an unknown preset key: it must contain a
// rune above the BMP or a common dingbat/emoji presentation code point.
func isEmojiLikeKey(s string) bool {
	for _, r := range s {
		if r > 0xFFFF {
			return true
		}
		switch {
		case r >= 0x2190 && r <= 0x2BFF: // arrows, dingbats, misc symbols
			return true
		case r >= 0xFE00 && r <= 0xFE0F: // variation selectors
			return true
		}
	}
	return false
}

// firstGrapheme returns the first grapheme cluster of s: the base rune
// plus any following variation selectors, ZWJ sequences, skin tones,
// enclosing marks and regional indicators.
func firstGrapheme(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return ""
	}
	n := 1
	// Regional indicator pairs (flags).
	if isRegionalIndicator(runes[0]) && len(runes) > 1 && isRegionalIndicator(runes[1]) {
		n = 2
	}
	for n < len(runes) {
		r := runes[n]
		switch {
		case r >= 0xFE00 && r <= 0xFE0F: // variation selector
			n++
		case r >= 0x1F3FB && r <= 0x1F3FF: // skin tone modifier
			n++
		case r == 0x20E3: // combining enclosing keycap
			n++
		case r == 0x200D: // ZWJ: consume connector + following base rune
			n++
			if n < len(runes) {
				n++
			}
		default:
			return string(runes[:n])
		}
	}
	return string(runes[:n])
}

func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// viewWorkspaceIcon renders the workspace emoji glyph at the given size.
func (a *App) viewWorkspaceIcon(c *ui.Context, key string, size float32) {
	// Emoji glyphs render larger than their font size in most fonts, so
	// scale the text size to the slot; keep the 14px breadcrumb slot from
	// being overwhelmed by a minimum that is larger than the slot itself.
	textSize := size
	if textSize > 12 {
		textSize *= 0.85
	}
	if textSize < 9 {
		textSize = 9
	}
	ui.Text(c, workspaceIconGlyph(key)).FontSize(textSize).SingleLine()
}

var workspaceIconPresets = []string{
	"folder", "star", "code", "image", "archive", "home",
	"cloud", "database", "briefcase", "terminal", "doc", "grid",
	"rocket", "gear", "package", "globe", "server", "lock",
	"music", "video", "book", "wrench", "flask", "sparkles",
}

// workspaceAccentColor returns the Finder-aligned accent color for key and
// reports whether a non-empty color preset was selected.
func (a *App) workspaceAccentColor(key string) (ui.Color, bool) {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "red":
		return ui.Hex("#FF3B30"), true
	case "orange":
		return ui.Hex("#FF9500"), true
	case "yellow":
		return ui.Hex("#FFCC00"), true
	case "green":
		return ui.Hex("#34C759"), true
	case "teal":
		return ui.Hex("#5AC8FA"), true
	case "blue":
		return ui.Hex("#007AFF"), true
	case "purple":
		return ui.Hex("#AF52DE"), true
	case "gray":
		return ui.Hex("#8E8E93"), true
	default:
		return ui.Color{}, false
	}
}

// workspaceColorForKey maps the persisted preset key to a Finder-aligned color.
func (a *App) workspaceColorForKey(key string) ui.Color {
	if col, ok := a.workspaceAccentColor(key); ok {
		return col
	}
	if a != nil {
		return a.palette.IconFolderT
	}
	return ui.Color{}
}

// tabWorkspaceInfo returns the active workspace's icon and color key when t is
// either on a workspace root or browsing inside a workspace member directory.
func (a *App) tabWorkspaceInfo(t *Tab) (icon, colorKey string, ok bool) {
	if t == nil {
		return "", "", false
	}
	if t.workspaceView() {
		return t.WorkspaceIcon, t.WorkspaceColor, true
	}
	if t.workspaceCtxValid() {
		if ws, found := a.workspaceByID(t.WorkspaceCtxID); found {
			return ws.Icon, ws.Color, true
		}
		return "folder", "", true
	}
	return "", "", false
}

var workspaceColorPresets = []string{"red", "orange", "yellow", "green", "teal", "blue", "purple", "gray"}

func (a *App) hostDisplayLabel(hostID provider.HostID) string {
	if hostID == provider.LocalHostID {
		return a.t("device.local_badge")
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			if name := strings.TrimSpace(p.DisplayName()); name != "" {
				return name
			}
		}
		for _, h := range a.eng.Registry.Hosts() {
			if h.ID == hostID && strings.TrimSpace(h.Name) != "" {
				return h.Name
			}
		}
	}
	return string(hostID)
}

func (a *App) resolveMember(m config.WorkspaceMemberConfig, prov provider.FileProvider, reachable bool) workspaceResolvedMember {
	hostID := provider.HostID(m.HostID)
	res := workspaceResolvedMember{
		Member:     m,
		HostID:     hostID,
		HostOK:     prov != nil,
		HostOnline: reachable && prov != nil && prov.Online(),
	}
	name := wsdef.DisplayNameOf(m)
	ext := m.Ext
	if ext == "" {
		ext = wsdef.ExtOf(hostID, m.Path)
	}
	res.Entry = provider.Entry{
		HostID:  hostID,
		Path:    wsdef.CleanPathForHost(hostID, m.Path),
		Name:    name,
		Ext:     ext,
		IsDir:   m.IsDir,
		Size:    m.Size,
		ModTime: wsdef.CachedModTimeOf(m),
	}
	return res
}

func isNotExistErr(err error, hostID provider.HostID) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, fs.ErrNotExist) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, frag := range []string{"no such file", "not exist", "not found", "404", "does not exist", "no_such_key", "nosuchkey"} {
		if strings.Contains(msg, frag) {
			return true
		}
	}
	return false
}

func (a *App) statWorkspaceMember(ctx context.Context, m config.WorkspaceMemberConfig) workspaceResolvedMember {
	hostID := provider.HostID(m.HostID)
	res := a.resolveMember(m, nil, false)
	if a.eng == nil || a.eng.Registry == nil {
		res.HostRemoved = true
		res.Offline = true
		return res
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok {
		res.HostRemoved = true
		res.Offline = true
		return res
	}
	res.HostOK = true
	if !prov.Online() {
		res.Offline = true
		res.HostOnline = false
		return res
	}
	res.HostOnline = true
	ent, err := prov.Stat(ctx, res.Entry.Path)
	if err != nil {
		if isNotExistErr(err, hostID) {
			res.Missing = true
		} else {
			res.Offline = true
		}
		return res
	}
	ent.HostID = hostID
	if ent.Path == "" {
		ent.Path = res.Entry.Path
	}
	if ent.Name == "" {
		ent.Name = res.Entry.Name
	}
	if ent.Ext == "" {
		ent.Ext = res.Entry.Ext
	}
	res.Entry = ent
	res.Member.Name = ent.Name
	res.Member.IsDir = ent.IsDir
	res.Member.Ext = ent.Ext
	res.Member.Size = ent.Size
	if !ent.ModTime.IsZero() {
		res.Member.ModTime = ent.ModTime.UTC().Format(time.RFC3339)
	}
	return res
}

func (a *App) resolveWorkspaceMembers(ws config.WorkspaceConfig) []workspaceResolvedMember {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out := make([]workspaceResolvedMember, len(ws.Members))
	var wg sync.WaitGroup
	for i, m := range ws.Members {
		wg.Add(1)
		go func(idx int, member config.WorkspaceMemberConfig) {
			defer wg.Done()
			out[idx] = a.statWorkspaceMember(ctx, member)
		}(i, m)
	}
	wg.Wait()
	return out
}

func (a *App) navigateWorkspace(t *Tab, wsID string, pushHistory bool) {
	if a.settingsOpen {
		a.CloseSettingsModal()
	}
	if t == nil {
		return
	}
	ws, ok := a.workspaceByID(wsID)
	if !ok {
		return
	}
	a.markWindowInteracted()
	a.clearWorkspaceMemberContext(t)
	if pushHistory {
		if cur := tabCurrentHistoryEntry(t); cur != "" && !t.workspaceView() {
			t.BackStack = append(t.BackStack, cur)
			if len(t.BackStack) > 40 {
				t.BackStack = t.BackStack[1:]
			}
			t.ForwardStack = nil
		}
	}
	a.clearOnboardingState(t)
	t.WorkspaceID = ws.ID
	t.WorkspaceName = ws.Name
	t.WorkspaceIcon = ws.Icon
	t.WorkspaceColor = ws.Color
	t.CategoryID = workspaceCategoryID(ws.ID)
	t.CategoryLbl = ws.Name
	t.HostID = provider.LocalHostID
	t.Dir = ""
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	t.WorkspaceGen++
	gen := t.WorkspaceGen
	t.WorkspaceLoading = true
	t.clearPendingAutoPreview()
	t.clearDoubleClickSuppress()
	t.resetDirLoading()
	t.resetCategoryLoading()
	t.clearBrowsingResults()
	t.resetTreeState()
	t.resetDirectorySearch()
	t.PathEditing = false
	t.PathErr = ""
	t.ErrMsg = ""
	t.DirAccess = nil
	a.clearDirTraits(t)
	a.applyAutoViewMode(t)
	a.syncActiveDirWatches()

	resolve := func() []workspaceResolvedMember {
		return a.resolveWorkspaceMembers(ws)
	}
	apply := func(resolved []workspaceResolvedMember) {
		if t.WorkspaceGen != gen || !t.workspaceView() || t.WorkspaceID != ws.ID {
			return
		}
		t.WorkspaceLoading = false
		t.WorkspaceMembers = resolved
		entries := make([]provider.Entry, 0, len(resolved))
		for _, rm := range resolved {
			entries = append(entries, rm.Entry)
		}
		t.Entries = entries
		a.applyFilterAndSort(t)
		if t == a.curTab() {
			a.syncPreviewForTab(t)
		}
		// Refresh cached name/size/modtime from live stat without re-saving
		// on every open: only the in-memory view updates here; persistence
		// happens on the next explicit workspace write.
	}
	_ = resolve
	if a.win != nil {
		go func() {
			resolved := resolve()
			a.deliverUI(func() { apply(resolved) })
		}()
	} else {
		apply(resolve())
	}
	a.updateWindowTitle()
}

func (a *App) openWorkspaceInNewTab(paneID uint64, wsID string) *Tab {
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	ws, ok := a.workspaceByID(wsID)
	if !ok {
		return nil
	}
	a.markWindowInteracted()
	nt := a.newWorkspaceTab(provider.LocalHostID, "")
	pane.Tabs = append(pane.Tabs, nt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = nt.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = nt.ShowPreview
	a.navigateWorkspace(nt, ws.ID, false)
	a.updateWindowTitle()
	return nt
}

func (a *App) splitDirWithWorkspace(targetPaneID uint64, wsID string, axis SplitAxis) *DirPane {
	zone := DropZoneRight
	if axis == SplitVertical {
		zone = DropZoneBottom
	}
	return a.splitDirWithWorkspaceAtZone(targetPaneID, wsID, zone)
}

func (a *App) splitDirWithWorkspaceAtZone(targetPaneID uint64, wsID string, zone PreviewDropZone) *DirPane {
	a.ensureDirTree()
	if a.dirRoot.leafCount() >= maxDirPanes {
		a.statusNote = a.t("note.dir_max_splits")
		return nil
	}
	if _, ok := a.workspaceByID(wsID); !ok {
		return nil
	}
	nt := a.newWorkspaceTab(provider.LocalHostID, "")
	a.navigateWorkspace(nt, wsID, false)
	return a.splitDirPaneWithTab(targetPaneID, zone, nt)
}

func (a *App) clearWorkspaceContext(t *Tab) {
	if t == nil {
		return
	}
	t.WorkspaceID = ""
	t.WorkspaceName = ""
	t.WorkspaceIcon = ""
	t.WorkspaceColor = ""
	t.WorkspaceMembers = nil
	a.clearWorkspaceMemberContext(t)
	if strings.HasPrefix(t.CategoryID, workspaceCategoryPrefix) {
		t.CategoryID = ""
		t.CategoryLbl = ""
	}
}

// clearWorkspaceMemberContext drops the "entered from a member" breadcrumb
// context (Q11). Called on any navigation that leaves the member subtree.
func (a *App) clearWorkspaceMemberContext(t *Tab) {
	if t == nil {
		return
	}
	t.WorkspaceCtxID = ""
	t.WorkspaceCtxName = ""
	t.WorkspaceCtxRoot = ""
	t.WorkspaceCtxHostID = ""
	t.WorkspaceCtxLabel = ""
}

// setWorkspaceMemberContext remembers that the tab entered member path on
// hostID from workspace wsID, for breadcrumb rendering inside the subtree.
func (a *App) setWorkspaceMemberContext(t *Tab, wsID, wsName, rootPath string, hostID provider.HostID) {
	if t == nil {
		return
	}
	t.WorkspaceCtxID = wsID
	t.WorkspaceCtxName = wsName
	t.WorkspaceCtxRoot = cleanPathForHost(hostID, rootPath)
	t.WorkspaceCtxHostID = hostID
}

// applyWorkspaceMemberContextForNewTab seeds the breadcrumb context on a
// freshly created tab opened from a workspace root entry (new-tab / split,
// Q20), so the member-internal breadcrumb survives into the new tab.
// File members land on the real parent directory and keep the context too
// (the parent is the member root's folder; the breadcrumb still reads
// Workspace › Member for the file's home when it is the member itself).
func (a *App) applyWorkspaceMemberContextForNewTab(nt *Tab, ent provider.Entry, cleanDir, selectFile string) {
	if nt == nil {
		return
	}
	src := a.curTab()
	if src == nil || !src.workspaceView() {
		return
	}
	label := ent.Name
	if rm, ok := a.workspaceMemberForEntry(src, ent); ok {
		label = wsdef.DisplayNameOf(rm.Member)
		root := rm.Entry.Path
		if !rm.Entry.IsDir {
			root = dirPathForHost(rm.HostID, root)
		}
		a.setWorkspaceMemberContext(nt, src.WorkspaceID, src.WorkspaceName, root, rm.HostID)
	} else if ent.IsDir {
		a.setWorkspaceMemberContext(nt, src.WorkspaceID, src.WorkspaceName, ent.Path, ent.HostID)
	} else {
		return
	}
	nt.WorkspaceCtxLabel = label
	_ = cleanDir
	_ = selectFile
}

// workspaceCtxValid reports whether the tab is still inside the remembered
// member subtree (same host and at or below the member root).
func (t *Tab) workspaceCtxValid() bool {
	if t == nil || t.WorkspaceCtxID == "" || t.WorkspaceCtxRoot == "" {
		return false
	}
	if t.WorkspaceCtxHostID != t.HostID {
		return false
	}
	root := cleanPathForHost(t.HostID, t.WorkspaceCtxRoot)
	cur := cleanPathForHost(t.HostID, t.Dir)
	if cur == root || samePathForHost(t.HostID, cur, root) {
		return true
	}
	// Parent chain walk handles host separators uniformly.
	for {
		parent := dirPathForHost(t.HostID, cur)
		if parent == cur || parent == "" {
			return false
		}
		cur = parent
		if samePathForHost(t.HostID, cur, root) {
			return true
		}
	}
}

func (a *App) refreshWorkspaceTabs(wsID string) {
	for _, t := range a.allTabs() {
		if t.workspaceView() && t.WorkspaceID == wsID {
			if _, ok := a.workspaceByID(wsID); !ok {
				continue
			}
			a.navigateWorkspace(t, wsID, false)
		}
	}
}

func (a *App) handleWorkspaceDeleted(wsID string) {
	historyEntry := encodeWorkspaceHistory(wsID)
	stripHistory := func(items []string) []string {
		out := items[:0]
		for _, item := range items {
			if item != historyEntry {
				out = append(out, item)
			}
		}
		return out
	}
	for _, t := range a.allTabs() {
		t.BackStack = stripHistory(t.BackStack)
		t.ForwardStack = stripHistory(t.ForwardStack)
		if t.workspaceView() && t.WorkspaceID == wsID {
			a.clearWorkspaceContext(t)
			a.navigateTo(t, provider.LocalHostID, a.homeDir, "")
		} else if t.WorkspaceCtxID == wsID {
			// Member-internal tabs become ordinary real-directory tabs
			// (Q19): keep the current real Dir, drop the virtual prefix.
			a.clearWorkspaceMemberContext(t)
		}
	}
}

func (a *App) moveWorkspace(id string, delta int) bool {
	items := a.workspacesSnapshot()
	idx := wsdef.IndexOf(items, id)
	if idx < 0 {
		return false
	}
	target := idx + delta
	if target < 0 || target >= len(items) {
		return false
	}
	items[idx], items[target] = items[target], items[idx]
	a.persistWorkspaces(items)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) deleteWorkspace(id string) bool {
	items := a.workspacesSnapshot()
	idx := wsdef.IndexOf(items, id)
	if idx < 0 {
		return false
	}
	name := items[idx].Name
	items = append(items[:idx], items[idx+1:]...)
	a.persistWorkspaces(items)
	a.handleWorkspaceDeleted(id)
	a.statusNote = a.tf("note.workspace_removed", name)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return true
}

func (a *App) addMembersToWorkspace(wsID string, entries []provider.Entry) int {
	items := a.workspacesSnapshot()
	idx := wsdef.IndexOf(items, wsID)
	if idx < 0 {
		return 0
	}
	added := 0
	for _, ent := range entries {
		if wsdef.ContainsMember(items[idx], ent.HostID, ent.Path) {
			continue
		}
		items[idx].Members = append(items[idx].Members, wsdef.MemberFromEntry(ent))
		added++
	}
	if added == 0 {
		return 0
	}
	a.persistWorkspaces(items)
	a.refreshWorkspaceTabs(wsID)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return added
}

func (a *App) addEntriesToWorkspacePrompt(entries []provider.Entry, presetNew bool) {
	if len(entries) == 0 {
		return
	}
	a.markWindowInteracted()
	a.workspaceEditOpen = true
	a.workspaceEditID = ""
	a.workspaceEditStep = workspaceEditorStepDetails
	a.workspaceEditName = ""
	a.workspaceEditIcon = "folder"
	a.workspaceEditColor = ""
	a.workspaceEditErr = ""
	a.workspaceEditMembers = nil
	a.workspaceEditBaseSnapshot = nil
	a.workspaceEditBaseRev = a.workspaceMemberVersion
	a.workspaceEditConfirmOverwrite = false
	a.workspacePickerConnectingHost = ""
	a.workspacePickerConnectGen++
	a.workspacePickerSelectedKey = ""
	a.workspaceMemberSelectedKey = ""
	if !presetNew {
		for _, ent := range entries {
			a.workspaceEditMembers = append(a.workspaceEditMembers, wsdef.MemberFromEntry(ent))
		}
	}
	a.workspacePickerHost = entries[0].HostID
	a.workspacePickerDir = dirPathForHost(entries[0].HostID, entries[0].Path)
	a.loadWorkspacePickerDir(a.workspacePickerDir)
}

func (a *App) removeMembersFromWorkspace(wsID string, keys []string) int {
	if wsID == "" || len(keys) == 0 {
		return 0
	}
	items := a.workspacesSnapshot()
	idx := wsdef.IndexOf(items, wsID)
	if idx < 0 {
		return 0
	}
	keySet := make(map[string]bool, len(keys))
	for _, k := range keys {
		keySet[k] = true
	}
	kept := make([]config.WorkspaceMemberConfig, 0, len(items[idx].Members))
	removed := 0
	for _, m := range items[idx].Members {
		if keySet[wsdef.MemberKey(provider.HostID(m.HostID), m.Path)] {
			removed++
			continue
		}
		kept = append(kept, m)
	}
	if removed == 0 {
		return 0
	}
	items[idx].Members = kept
	a.persistWorkspaces(items)
	a.refreshWorkspaceTabs(wsID)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	return removed
}

func (a *App) rewriteWorkspaceMemberPaths(hostID provider.HostID, oldPath, newPath string) int {
	items := a.workspacesSnapshot()
	if changed := wsdef.RewriteMemberPaths(items, hostID, oldPath, newPath); changed > 0 {
		a.persistWorkspaces(items)
		a.statusNote = a.t("note.workspace_path_updated")
		a.saveConfigAsync()
		a.notifyPrefsChanged()
		for _, ws := range items {
			a.refreshWorkspaceTabs(ws.ID)
		}
		return changed
	}
	return 0
}

// memberKeyForEntry identifies a root entry inside its workspace.
func memberKeyForEntry(ent provider.Entry) string {
	return wsdef.MemberKey(ent.HostID, ent.Path)
}

// workspaceSelectionKey scopes SelectedSet entries in the virtual root so
// identical path strings on different hosts stay independent selections.
func workspaceSelectionKey(hostID provider.HostID, p string) string {
	return string(hostID) + "\x00" + p
}

func (a *App) workspaceMemberForEntry(t *Tab, ent provider.Entry) (workspaceResolvedMember, bool) {
	if t == nil || !t.workspaceView() {
		return workspaceResolvedMember{}, false
	}
	key := memberKeyForEntry(ent)
	for _, rm := range t.WorkspaceMembers {
		if wsdef.MemberKey(rm.HostID, rm.Entry.Path) == key {
			return rm, true
		}
	}
	return workspaceResolvedMember{}, false
}

// workspaceMemberForHit finds the top-level workspace member that contains a
// Quick-Jump hit (same host, exact file or directory subtree).
func (a *App) workspaceMemberForHit(t *Tab, hostID provider.HostID, p string) (workspaceResolvedMember, bool) {
	if t == nil || !t.workspaceView() {
		return workspaceResolvedMember{}, false
	}
	hitClean := wsdef.CleanPathForHost(hostID, p)
	for _, rm := range t.WorkspaceMembers {
		if rm.HostID != hostID {
			continue
		}
		memberClean := wsdef.CleanPathForHost(hostID, rm.Entry.Path)
		if samePathForHost(hostID, memberClean, hitClean) {
			return rm, true
		}
		if rm.Entry.IsDir && relPathBelowRoot(hostID, memberClean, hitClean) != "" {
			return rm, true
		}
	}
	return workspaceResolvedMember{}, false
}

func (a *App) deliverUI(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
		return
	}
	fn()
}

// searchQuickJumpWorkspace runs the quick palette scoped to one workspace:
// each member is queried against its own host (recursive directory scan for
// folder members, filename match for file members) and hits are rebased onto
// a virtual display path "Workspace › Member › relative". Offline/missing
// members simply contribute no hits (Q18).
func (a *App) searchQuickJumpWorkspace(gen uint64, query string, pq search.ParsedQuery) {
	wsID := a.quickWorkspaceID
	ws, ok := a.workspaceByID(wsID)
	if !ok {
		a.quickWorkspaceID = ""
		return
	}
	a.quickSearching = true
	ctx, cancel := context.WithCancel(context.Background())
	a.quickSearchCancel = cancel
	run := func() {
		defer cancel()
		var mu sync.Mutex
		var hits []search.Hit
		var wg sync.WaitGroup
		limitPerMember := 24
		for _, m := range ws.Members {
			member := m
			wg.Add(1)
			go func() {
				defer wg.Done()
				if ctx.Err() != nil {
					return
				}
				hostID := provider.HostID(member.HostID)
				if a.eng == nil || a.eng.Registry == nil || a.eng.Search == nil {
					return
				}
				prov, pok := a.eng.Registry.Get(hostID)
				if !pok || !prov.Online() {
					return
				}
				memberName := wsdef.DisplayNameOf(member)
				collect := func(found []search.Hit) {
					for _, h := range found {
						rel := h.Path
						if member.IsDir {
							rel = relToMember(member.Path, h.Path, hostID)
						}
						disp := memberName
						if rel != "" && rel != memberName {
							disp = memberName + " › " + rel
						}
						h.DisplayPath = ws.Name + " › " + disp
						h.HostID = hostID
						mu.Lock()
						hits = append(hits, h)
						mu.Unlock()
					}
				}
				if member.IsDir {
					res := a.eng.Search.Query(ctx, search.Request{HostID: hostID, Directory: member.Path, Query: query, Limit: limitPerMember}, nil)
					collect(res.Hits)
				} else {
					lower := strings.ToLower(strings.TrimSpace(pq.Terms))
					name := wsdef.BaseName(hostID, member.Path)
					if lower == "" || a.entryMatchesFilter(provider.Entry{HostID: hostID, Path: member.Path, Name: name}, lower) {
						collect([]search.Hit{{HostID: hostID, Path: member.Path, Name: name, IsDir: false, Size: member.Size}})
					}
				}
			}()
		}
		wg.Wait()
		// Stable order: by host then display path so results don't jitter
		// between keystrokes.
		slices.SortFunc(hits, func(x, y search.Hit) int {
			if x.HostID != y.HostID {
				if x.HostID < y.HostID {
					return -1
				}
				return 1
			}
			if x.DisplayPath < y.DisplayPath {
				return -1
			}
			if x.DisplayPath > y.DisplayPath {
				return 1
			}
			return 0
		})
		if len(hits) > 24 {
			hits = hits[:24]
		}
		a.deliverQuickSearch(func() {
			if a.quickSearchGen != gen || !a.quickOpen {
				return
			}
			a.quickSearchCancel = nil
			a.quickSearching = false
			a.quickResultsQ = query
			a.quickResultsValid = true
			status := search.Complete
			if len(hits) == 0 {
				status = search.Complete
			}
			a.quickStatus = status
			a.quickHits = hits
			if a.quickSelected >= len(a.quickHits) {
				a.quickSelected = max(0, len(a.quickHits)-1)
			}
		})
	}
	switch {
	case a.quickSearchAsyncFn != nil:
		a.quickSearchAsyncFn(run)
	case a.win != nil:
		go run()
	default:
		run()
	}
}

func relToMember(memberPath, hitPath string, hostID provider.HostID) string {
	memberClean := wsdef.CleanPathForHost(hostID, memberPath)
	hitClean := wsdef.CleanPathForHost(hostID, hitPath)
	sep := workspacePathSep(hostID, memberClean, hitClean)
	prefix := memberClean
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	eq := func(a, b string) bool {
		if sep == `\` {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	if len(hitClean) > len(prefix) && eq(hitClean[:len(prefix)], prefix) {
		return hitClean[len(prefix):]
	}
	if eq(hitClean, memberClean) {
		return ""
	}
	return wsdef.BaseName(hostID, hitClean)
}

// workspacePathSep returns the separator for workspace member paths:
// backslash for Windows-looking paths, otherwise the host separator
// (pathSepForHost in tab_move.go).
func workspacePathSep(hostID provider.HostID, a, b string) string {
	if looksLikeWindowsPath(a) || looksLikeWindowsPath(b) {
		return `\`
	}
	return pathSepForHost(hostID)
}

// looksWindowsPath reports whether p uses Windows path conventions.
func looksLikeWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.HasPrefix(p, `\\`)
}

// wsBaseName returns the display base name of p on host conventions.
func wsBaseName(hostID provider.HostID, p string) string {
	return wsdef.BaseName(hostID, p)
}

// relPathBelowRoot returns cur relative to root (both cleaned), or "" when
// cur is root itself. Returns "" for paths outside root.
func relPathBelowRoot(hostID provider.HostID, root, cur string) string {
	rootClean := cleanPathForHost(hostID, root)
	curClean := cleanPathForHost(hostID, cur)
	if samePathForHost(hostID, curClean, rootClean) {
		return ""
	}
	sep := workspacePathSep(hostID, rootClean, curClean)
	eq := func(a, b string) bool {
		if sep == `\` {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	prefix := rootClean
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	if len(curClean) > len(prefix) && eq(curClean[:len(prefix)], prefix) {
		return curClean[len(prefix):]
	}
	return ""
}

func splitPathParts(hostID provider.HostID, rel string) []string {
	sep := workspacePathSep(hostID, rel, "")
	parts := strings.Split(rel, sep)
	out := parts[:0]
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// joinPathForHost (tree.go) joins dir+name, re-prefixing the current
// directory while walking breadcrumbs.

func (a *App) quickWorkspaceTarget() (string, bool) {
	t := a.curTab()
	if t == nil || !t.workspaceView() {
		return "", false
	}
	pq := search.ParseQuery(a.quickQuery)
	if pq.Terms == "" || pq.Mode == search.ModeHost || pq.Mode == search.ModeTag {
		return "", false
	}
	return t.WorkspaceID, true
}

func (a *App) toggleQuickWorkspaceScope() {
	wsID, ok := a.quickWorkspaceTarget()
	if !ok {
		return
	}
	if a.quickWorkspaceID == "" {
		a.quickWorkspaceID = wsID
		a.quickScanDir = ""
		a.searchQuickJump("")
		return
	}
	a.quickWorkspaceID = ""
	a.runQuickSearch()
}

func (a *App) viewSidebarWorkspacesSection(c *ui.Context, t *Tab) {
	p := a.palette
	ui.Row(c.Key("sidebar:ws-header")).FillWidth().Padding(12, 8, 4, 8).Radius(6).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, a.t("sidebar.workspaces")).FontSize(11).FontWeight(500).TextColor(p.TextMuted).Grow(1)
		addBtn := ui.Box(c.Key("sidebar:ws-add")).Size(20, 20).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("sidebar.workspaces_add"))
		hovered := addBtn.Hovered()
		if hovered {
			addBtn.Background(p.BgHover)
		}
		a.glassTooltip(c, addBtn, a.t("sidebar.workspaces_add"))
		addBtn.Children(func() {
			col := p.TextSecondary
			if hovered {
				col = p.TextPrimary
			}
			ui.Icon(c, theme.IconPlus).Size(13, 13).TextColor(col)
		})
		if addBtn.Clicked() {
			a.openWorkspaceEditor("")
		}
	})
	items := a.workspaces
	if len(items) == 0 {
		ui.Row(c.Key("sidebar:ws-empty")).FillWidth().Padding(4, 8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("sidebar.workspaces_empty")).FontSize(12).TextColor(p.TextMuted)
		})
		return
	}
	for idx, ws := range items {
		wsCopy := ws
		wsIdx := idx
		active := t != nil && t.workspaceView() && t.WorkspaceID == wsCopy.ID ||
			(t != nil && t.WorkspaceCtxID == wsCopy.ID && t.workspaceCtxValid())
		dotCol, _ := a.workspaceAccentColor(wsCopy.Color)
		row := a.sidebarRowGlyph(
			c.Key("sidebar:ws:"+wsCopy.ID),
			workspaceIconGlyph(wsCopy.Icon),
			nil,
			a.workspaceColorForKey(wsCopy.Color),
			wsCopy.Name,
			0, false, active, dotCol,
		).Drag(SidebarDragPayload{
			Kind:        SidebarDragWorkspace,
			WorkspaceID: wsCopy.ID,
			Name:        wsCopy.Name,
		})
		if _, over := ui.DragOver[DragPayload](row); over {
			row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DragPayload](row); ok {
			a.handleDropPayloadToWorkspace(payload, wsCopy.ID)
		}
		// Reorder: dropping a workspace row onto another workspace row swaps them.
		if payload, ok := ui.Drop[SidebarDragPayload](row); ok && payload.Kind == SidebarDragWorkspace && payload.WorkspaceID != wsCopy.ID {
			a.reorderWorkspace(payload.WorkspaceID, wsCopy.ID)
		}
		row.PopoverMenu(func(m *ui.Menu) {
			a.buildWorkspaceContextMenu(m, wsCopy, wsIdx, len(items))
		}, a.contextMenuOptions())
		if row.Clicked() {
			if t != nil {
				a.navigateWorkspace(t, wsCopy.ID, true)
			}
		}
	}
}

func (a *App) handleDropPayloadToWorkspace(payload DragPayload, wsID string) {
	ents := make([]provider.Entry, 0, len(payload.Paths))
	for _, pth := range payload.Paths {
		ents = append(ents, provider.Entry{HostID: payload.HostID, Path: pth, Name: wsdef.BaseName(payload.HostID, pth), IsDir: payload.IsDir})
	}
	// Stat each for an accurate cached snapshot when reachable.
	if a.eng != nil && a.eng.Registry != nil {
		if prov, ok := a.eng.Registry.Get(payload.HostID); ok && prov.Online() {
			for i := range ents {
				if st, err := prov.Stat(context.Background(), ents[i].Path); err == nil {
					st.HostID = payload.HostID
					ents[i] = st
				}
			}
		}
	}
	added := a.addMembersToWorkspace(wsID, ents)
	if added == 0 && len(ents) > 0 {
		if ws, ok := a.workspaceByID(wsID); ok {
			a.statusNote = a.tf("note.workspace_member_exists", ents[0].Name, ws.Name)
		}
	} else if added > 0 {
		if ws, ok := a.workspaceByID(wsID); ok {
			a.statusNote = a.tf("note.workspace_member_added", ws.Name)
		}
	}
}

func (a *App) reorderWorkspace(srcID, dstID string) {
	items := a.workspacesSnapshot()
	src := wsdef.IndexOf(items, srcID)
	dst := wsdef.IndexOf(items, dstID)
	if src < 0 || dst < 0 || src == dst {
		return
	}
	moved := items[src]
	items = append(items[:src], items[src+1:]...)
	if dst > src {
		dst--
	}
	items = append(items, config.WorkspaceConfig{})
	copy(items[dst+1:], items[dst:])
	items[dst] = moved
	a.persistWorkspaces(items)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) buildWorkspaceContextMenu(m *ui.Menu, ws config.WorkspaceConfig, idx, total int) {
	if m.Item(a.t("workspace.open")).Chosen() {
		if t := a.curTab(); t != nil {
			a.navigateWorkspace(t, ws.ID, true)
		}
	}
	if m.Item(a.t("workspace.open_new_tab")).Chosen() {
		a.openWorkspaceInNewTab(a.activeDirPaneID, ws.ID)
	}
	if m.Item(a.t("workspace.open_new_window")).Disabled(a.openWindowFn == nil).Chosen() {
		a.openWorkspaceInNewWindow(ws.ID)
	}
	canSplit := a.dirPaneCount() < maxDirPanes
	if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
		a.splitDirWithWorkspace(a.activeDirPaneID, ws.ID, SplitHorizontal)
	}
	if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
		a.splitDirWithWorkspace(a.activeDirPaneID, ws.ID, SplitVertical)
	}
	m.Separator()
	if m.Item(a.t("workspace.edit")).Chosen() {
		a.openWorkspaceEditor(ws.ID)
	}
	if m.Item(a.t("menu.move_up")).Disabled(idx <= 0).Chosen() {
		a.moveWorkspace(ws.ID, -1)
	}
	if m.Item(a.t("menu.move_down")).Disabled(idx >= total-1).Chosen() {
		a.moveWorkspace(ws.ID, 1)
	}
	m.Separator()
	if m.Item(a.t("workspace.delete")).Danger().Chosen() {
		a.workspaceDeleteID = ws.ID
		a.workspaceDeleteName = ws.Name
		a.workspaceDeleteOpen = true
	}
}

func (a *App) openWorkspaceInNewWindow(wsID string) {
	if a.openWindowFn == nil {
		return
	}
	ws, ok := a.workspaceByID(wsID)
	if !ok {
		return
	}
	// New windows always start on a real directory; land on the first
	// reachable member folder, else home. The user can click the sidebar
	// row in the new window to enter the virtual root.
	target := a.homeDir
	host := provider.LocalHostID
	for _, m := range ws.Members {
		hostID := provider.HostID(m.HostID)
		if a.eng != nil && a.eng.Registry != nil {
			if prov, ok := a.eng.Registry.Get(hostID); ok && prov.Online() && m.IsDir {
				host = hostID
				target = m.Path
				break
			}
		}
		if hostID == provider.LocalHostID && m.IsDir {
			host = hostID
			target = m.Path
			break
		}
	}
	a.openWindowFn(NewDirectoryWindowTarget(host, target))
}

func (a *App) buildAddToWorkspaceMenu(m *ui.Menu, selEnts []provider.Entry) {
	if len(selEnts) == 0 {
		return
	}
	entries := append([]provider.Entry(nil), selEnts...)
	m.Submenu(a.t("menu.add_to_workspace"), func(sub *ui.Menu) {
		if len(a.workspaces) == 0 {
			sub.Item(a.t("sidebar.workspaces_empty")).Disabled(true)
		}
		for _, ws := range a.workspaces {
			w := ws
			if sub.Item(w.Name).Chosen() {
				added := a.addMembersToWorkspace(w.ID, entries)
				if added == 0 {
					a.statusNote = a.tf("note.workspace_member_exists", entries[0].Name, w.Name)
				} else {
					a.statusNote = a.tf("note.workspace_member_added", w.Name)
				}
			}
		}
		sub.Separator()
		if sub.Item(a.t("menu.new_workspace")).Chosen() {
			a.addEntriesToWorkspacePrompt(entries, false)
		}
	})
}

func (a *App) buildWorkspaceEntryMenu(c *ui.Context, m *ui.Menu, t *Tab, ent provider.Entry, selEnts []provider.Entry) {
	rm, hasRM := a.workspaceMemberForEntry(t, ent)
	unavailable := hasRM && rm.unavailable()
	sel := selEnts
	if len(sel) == 0 {
		sel = []provider.Entry{ent}
	}
	if !unavailable {
		if m.Item(a.t("menu.open")).Disabled(unavailable).Chosen() {
			a.openEntry(t, ent)
		}
		if ent.IsDir {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openEntryInNewTabInPane(a.paneIDForTab(t), ent)
			}
			canSplit := a.dirPaneCount() < maxDirPanes
			if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitHorizontal)
			}
			if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitVertical)
			}
			if m.Item(a.t("menu.open_terminal")).Chosen() {
				a.openInTerminal(ent.Path, ent.IsDir)
			}
		} else {
			if m.Item(a.t("menu.open_preview_tab")).Chosen() {
				a.openFileInNewPreviewTab(ent)
			}
			if a.menuShortcut(m.Item(a.t("menu.split_preview_right")), shortcut.ActionSplitPreviewRight).Chosen() {
				a.splitEntryRight(ent)
			}
		}
		// Copy / cut / path
		if a.menuShortcut(m.Item(a.t("menu.copy")), shortcut.ActionCopy).Chosen() {
			a.copyEntriesToClipboard(t, sel, false)
		}
		if a.menuShortcut(m.Item(a.t("menu.cut")), shortcut.ActionCut).Chosen() {
			a.copyEntriesToClipboard(t, sel, true)
		}
		// Real download/send-to-remote parity with normal entries
		if ent.HostID != provider.LocalHostID {
			paths := make([]string, 0, len(sel))
			for _, e := range sel {
				paths = append(paths, e.Path)
			}
			if m.Item(a.t("transfer.menu_download_local")).Chosen() {
				a.startDownloadToLocal(ent.HostID, paths)
			}
		}
		if len(sel) == 1 {
			if a.menuShortcut(m.Item(a.t("menu.copy_path")), shortcut.ActionCopyPath).Chosen() {
				c.WriteClipboard(a.externalEntryPath(ent))
				a.statusNote = a.t("note.copied_path")
			}
			if m.Item(a.t("menu.reveal_in_folder")).Chosen() {
				a.navigateTo(t, ent.HostID, dirPathForHost(ent.HostID, ent.Path), ent.Name)
			}
			if !isS3Host(ent.HostID) {
				if a.menuShortcut(m.Item(a.t("menu.rename")), shortcut.ActionRename).Chosen() {
					a.openRenameDialog(t, ent)
				}
			}
		}
	}
	m.Separator()
	if m.Item(a.t("workspace.remove_member")).Chosen() {
		ents := sel
		keys := make([]string, 0, len(ents))
		for _, e := range ents {
			keys = append(keys, memberKeyForEntry(e))
		}
		n := a.removeMembersFromWorkspace(t.WorkspaceID, keys)
		if n > 0 {
			a.statusNote = a.tf("note.workspace_member_removed", ent.Name)
		}
	}
	if !unavailable {
		trashLbl := a.t("menu.trash")
		if len(sel) > 1 {
			trashLbl = a.tf("menu.trash_n", len(sel))
		}
		if a.menuShortcut(m.Item(trashLbl), shortcut.ActionTrash).Danger().Chosen() {
			a.requestWorkspaceMemberDelete(t, sel)
		}
	}
	if ws, ok := a.workspaceByID(t.WorkspaceID); ok {
		m.Separator()
		if m.Item(a.t("workspace.edit")).Chosen() {
			a.openWorkspaceEditor(ws.ID)
		}
	}
}

func (a *App) workspaceUnavailableBadge(rm workspaceResolvedMember) string {
	if rm.Missing {
		return a.t("workspace.member_missing")
	}
	if rm.HostRemoved {
		return a.t("workspace.member_host_removed")
	}
	if rm.Offline {
		return a.tf("workspace.member_offline", a.hostDisplayLabel(rm.HostID))
	}
	return ""
}

func (a *App) viewWorkspaceHostBadge(c *ui.Context, rm workspaceResolvedMember) {
	p := a.palette
	label := a.hostDisplayLabel(rm.HostID)
	badge := a.workspaceUnavailableBadge(rm)
	ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgKbd).Children(func() {
		ui.Text(c, "@"+label).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
	})
	if badge != "" {
		col := p.AccentWarning
		if rm.Missing || rm.HostRemoved {
			col = p.AccentDanger
		}
		ui.Box(c).Padding(1, 6).Radius(4).Border(1, col).Children(func() {
			ui.Text(c, badge).FontSize(10.5).TextColor(col).SingleLine()
		})
	}
}

func (a *App) viewWorkspaceResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, underlay bool) {
	p := a.palette
	if t.WorkspaceLoading {
		a.viewFolderSkeleton(c, t)
		return
	}
	ws, ok := a.workspaceByID(t.WorkspaceID)
	if !ok {
		ui.Box(c).Padding(16).Children(func() {
			ui.Text(c, a.t("workspace.member_host_removed")).FontSize(12.5).TextColor(p.TextMuted)
		})
		return
	}
	if len(ws.Members) == 0 {
		ui.Box(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(8).Children(func() {
				a.viewWorkspaceIcon(c, t.WorkspaceIcon, 36)
				ui.Text(c, a.t("workspace.empty_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, a.t("workspace.empty_hint")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
				btn := a.glassActionButton(c, "workspace-empty:add", a.t("workspace.add_members"), glassControlAccent)
				if btn.Clicked() {
					a.openWorkspaceEditor(ws.ID)
				}
			})
		})
		return
	}
	mode := a.effectiveViewMode(t)
	topOffset := float32(0)
	if underlay {
		topOffset = dirPaneTabsHeaderHeight + filePaneTopInset
	}
	if mode == ViewGrid {
		a.viewWorkspaceGridResults(c, t, dragState, topOffset)
		return
	}
	a.viewWorkspaceListResults(c, t, dragState, topOffset, underlay)
	unavailable := 0
	for _, rm := range t.WorkspaceMembers {
		if rm.unavailable() {
			unavailable++
		}
	}
	if unavailable > 0 {
		ui.Box(c).Padding(6, 10).Children(func() {
			ui.Text(c, a.tf("note.workspace_unavailable", unavailable)).FontSize(11).TextColor(p.TextMuted)
		})
	}
}

func (a *App) viewWorkspaceListResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32, underlay bool) {
	p := a.palette
	ui.Column(c.Key("workspace:list-content")).Grow(1).FillWidth().Transition(contentRevealTransition).Children(func() {
		header := a.stickyFileListHeader(c, "workspace:column-header", topOffset)
		cols := a.fileListColumns(header, true, false)
		header.Children(func() {
			if a.sortHeaderBtn(c, t, a.t("pane.col_name"), SortName, ui.Start).Grow(1).Shrink(1).MinWidth(0).Clicked() {
				a.toggleSortForTab(t, SortName)
			}
			a.viewFileListMetaHeaders(c, t, cols)
		})
		items := t.Filtered
		if len(items) == 0 {
			ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("pane.empty")).FontSize(13).TextColor(p.TextMuted)
			})
			return
		}
		t.ListState.EndReached = nil
		var pendingAction func()
		var itemRects []marqueeItemRect
		anyItemInteracted := false
		listEl := ui.List(c.Key("workspace:plain-list"), &t.ListState, len(items), func(i int) {
			ent := items[i]
			rm, hasRM := a.workspaceMemberForEntry(t, ent)
			unavailable := hasRM && rm.unavailable()
			selected := t.isPathSelected(ent.Path, i)
			multiActive := len(t.SelectedSet) > 1
			row := a.attachEntryDrag(
				ui.Row(c.Key("workspace:row:"+string(ent.HostID)+":"+ent.Path)).FillWidth().Height(44).PaddingX(fileListRowPadX).Gap(fileListColumnGap).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer),
				t, ent, i,
			)
			itemRects = append(itemRects, marqueeItemRect{Path: ent.Path, Idx: i, Bounds: row.Bounds()})
			if row.Pressed() || row.Dragging() {
				anyItemInteracted = true
			}
			menuOpen := a.entryContextMenu(c, row, t, ent, selected)
			hovered := row.Hovered()
			if selected || menuOpen {
				row.Background(p.BgActive)
			} else if hovered {
				row.Background(p.BgHover)
			}
			if unavailable {
				row.Opacity(0.55)
			}
			if ent.IsDir && !a.isLocalMacApp(ent) && !unavailable {
				if a.attachDirDropWithSplit(c, row, ent.HostID, ent.Path, dragState, func(fn func()) { pendingAction = fn }) {
					row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
				}
			}
			row.Children(func() {
				if multiActive {
					chk := ui.Box(c).Size(14, 14).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					if selected {
						chk.Background(p.TextPrimary).Children(func() {
							ui.Text(c, "✓").FontSize(9.5).FontWeight(700).TextColor(p.BgCanvas)
						})
					} else {
						chk.Border(1, p.BorderDefault)
					}
				}
				a.viewEntryRowIcon(c, ent)
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						nameCol := a.entryNameColor(ent)
						if unavailable {
							nameCol = p.TextMuted
						}
						ui.Text(c, a.entryDisplayName(ent)).FontSize(13).TextColor(nameCol).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
						if hasRM {
							a.viewWorkspaceHostBadge(c, rm)
						}
					})
					parentDisp := a.compactParentPath(ent.HostID, ent.Path)
					if parentDisp != "" {
						ui.Text(c, parentDisp).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					}
				})
				a.viewFileListMetaCells(c, ent, cols)
			})
			if a.handleEntryClick(c, row, t, i, ent, menuOpen, nil, &pendingAction) {
				anyItemInteracted = true
			}
		}).Grow(1).FillWidth().Padding(topOffset+fileListHeaderHeight, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
		if !underlay {
			listEl.ClipInset(fileListHeaderHeight, 0, 0, 0, 0)
		}
		listEl.TrackScroll(&t.listScroll)
		if listEl.Pressed() {
			a.focusPaneForTab(t)
		}
		listEl.PopoverMenu(func(m *ui.Menu) {
			a.focusPaneForTab(t)
			a.buildDirContextMenu(m, t)
		}, a.contextMenuOptions())
		a.updateMarqueeSelection(c, t, listEl, &t.listScroll, itemRects, anyItemInteracted)
		if pendingAction != nil {
			pendingAction()
		}
	})
}

func (a *App) viewWorkspaceGridResults(c *ui.Context, t *Tab, dragState *dirPaneDragState, topOffset float32) {
	syncLoad := a.win == nil
	items := t.Filtered
	if len(items) == 0 {
		ui.Box(c).Grow(1).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("pane.empty")).FontSize(13).TextColor(a.palette.TextMuted)
		})
		return
	}
	var pendingAction func()
	var itemRects []marqueeItemRect
	anyItemInteracted := false
	multiActive := len(t.SelectedSet) > 1

	cols, colGap := a.gridColumnMetrics(t, ui.Element{}, 0)
	prevCols := t.GridState.cols
	t.GridState.cols = cols
	if prevCols != cols && prevCols > 0 {
		if t.SelectedIdx >= 0 && t.SelectedIdx < len(items) {
			t.GridState.ScrollIntoView(t.SelectedIdx)
		} else if first, _ := t.GridState.Visible(); first > 0 {
			t.GridState.ListState.ScrollTo(first*prevCols/cols, ui.Start)
		}
	}
	rows := (len(items) + cols - 1) / cols
	gridEl := ui.List(c.Key("workspace:grid-list"), &t.GridState.ListState, rows, func(r int) {
		ui.Row(c).Gap(colGap).FillWidth().Children(func() {
			for i := r * cols; i < min(len(items), (r+1)*cols); i++ {
				ent := items[i]
				rm, hasRM := a.workspaceMemberForEntry(t, ent)
				spec := gridTileSpec{
					key:               "workspace:grid:" + string(ent.HostID) + ":" + ent.Path,
					tab:               t,
					idx:               i,
					ent:               ent,
					selected:          t.isPathSelected(ent.Path, i),
					multiActive:       multiActive,
					dragState:         dragState,
					pendingAction:     &pendingAction,
					itemRects:         &itemRects,
					anyItemInteracted: &anyItemInteracted,
					syncLoad:          syncLoad,
					tooltip:           true,
					dropTargets:       true,
					fixedWidth:        gridItemMinWidth,
				}
				if hasRM {
					member := rm
					spec.workspaceBadge = &member
					if member.unavailable() {
						spec.dropTargets = false
					}
				}
				a.viewGridTile(c, spec)
			}
		})
	}).Grow(1).FillWidth().Gap(10).Padding(topOffset+6, filePaneEdgeInset, filePaneBottomInset, 0).ScrollbarStyle(fileTreeScrollbarStyle())
	gridEl.TrackScroll(&t.gridScroll)
	if gridEl.Pressed() {
		a.focusPaneForTab(t)
	}
	gridEl.PopoverMenu(func(m *ui.Menu) {
		a.focusPaneForTab(t)
		a.buildDirContextMenu(m, t)
	}, a.contextMenuOptions())
	a.updateMarqueeSelection(c, t, gridEl, &t.gridScroll, itemRects, anyItemInteracted)
	if pendingAction != nil {
		pendingAction()
	}
}
