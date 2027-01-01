package mainwin

import (
	"path/filepath"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

func (a *App) applyPreviewState(state preview.PreviewState) {
	if state.Token == "" {
		return
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt == nil || pt.Plan.Token != state.Token {
				return
			}
			pt.Dirty = state.Dirty
			pt.EditBlockReason = state.EditBlockReason
			if state.Dirty && pt.EditMode && !pt.Pinned {
				// Auto-entered Dev Mode edit tabs stay reusable until the user
				// actually modifies them; then pin them to protect unsaved work.
				pt.Pinned = true
			}
			if state.EditBlockReason != "" && pt.EditMode {
				pt.EditMode = false
				a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, false)
				if pt.WV != nil && !pt.WV.IsDestroyed() {
					_, _ = pt.WV.Page().Eval("window.sonarSetEditMode && window.sonarSetEditMode(false)")
				}
			}
		})
	}
}

func (a *App) applyPreviewSaved(hostID provider.HostID, path string) {
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt == nil || pt.HostID != hostID || pt.Path != path {
				return
			}
			if ent, ok := a.statEntryForPreview(hostID, path); ok {
				pt.Plan.Entry = ent
			}
			pt.Dirty = false
		})
	}
}

func (a *App) dirtyPreviewTabCount(tabs []*PreviewTab) int {
	n := 0
	for _, pt := range tabs {
		if pt != nil && pt.Dirty {
			n++
		}
	}
	return n
}

func (a *App) dirtyPreviewTabsInDirTab(t *Tab) []*PreviewTab {
	if t == nil || t.PreviewRoot == nil {
		return nil
	}
	var out []*PreviewTab
	t.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
		if pt != nil && pt.Dirty {
			out = append(out, pt)
		}
	})
	return out
}

func (a *App) allDirtyPreviewTabs() []*PreviewTab {
	var out []*PreviewTab
	for _, t := range a.allTabs() {
		out = append(out, a.dirtyPreviewTabsInDirTab(t)...)
	}
	return out
}

func (a *App) confirmDiscardDirtyPreviewTabs(tabs []*PreviewTab, onDiscard func()) {
	n := a.dirtyPreviewTabCount(tabs)
	if n == 0 {
		onDiscard()
		return
	}
	msg := a.t("preview.dirty_close_message")
	if n > 1 {
		msg = a.tf("preview.dirty_close_message_many", n)
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("preview.dirty_close_title"),
		message:     msg,
		action:      a.t("preview.discard_changes"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(ok bool) {
		if ok {
			onDiscard()
		}
	})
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
	if pt.Plan.Kind == preview.KindNativeMarkdown {
		if enabled {
			if doc := pt.nativeMarkdown; doc != nil && doc.loaded {
				a.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, pin)
			}
		} else if doc := pt.nativeMarkdown; doc != nil && doc.loaded {
			a.setNativeMarkdownMode(pt, nativeMarkdownPreview, false)
		}
		return
	}
	if pt.Plan.Kind == preview.KindNativeCode {
		if doc := pt.nativeCode; doc != nil && doc.st != nil {
			doc.st.ReadOnly = !enabled || !doc.editable
			if enabled && doc.editable && pin {
				pt.nativeFocus = true
			}
		}
		a.syncNativeCodeToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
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
