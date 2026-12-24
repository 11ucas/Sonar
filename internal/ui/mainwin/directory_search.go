package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo/ui"
)

func (t *Tab) supportsInlineSearch() bool {
	return t != nil && (t.CategoryID == "" || t.recentView() || t.spaceView() || t.nativeTagView() || t.appResourceView())
}

func (t *Tab) inlineSearchActive() bool {
	return t.supportsInlineSearch() && t.SearchOpen && strings.TrimSpace(t.FilterText) != ""
}

func (t *Tab) directorySearching() bool {
	return t.CategoryID == "" && t.SearchOpen && strings.TrimSpace(t.FilterText) != ""
}

func (a *App) inlineSearchLabels(t *Tab) (placeholder, findTip, closeTip string) {
	switch {
	case t.recentView():
		return a.t("recent.find"), a.tf("recent.find_tip", a.ShortcutDisplay(shortcut.ActionFind)), a.t("recent.close_search")
	case t.spaceView():
		return a.t("space.find"), a.tf("space.find_tip", a.ShortcutDisplay(shortcut.ActionFind)), a.t("space.close_search")
	case t.nativeTagView():
		return a.t("native_tags.find"), a.tf("native_tags.find_tip", a.ShortcutDisplay(shortcut.ActionFind)), a.t("native_tags.close_search")
	case t.appResourceView():
		return a.t("app_resources.find"), a.tf("app_resources.find_tip", a.ShortcutDisplay(shortcut.ActionFind)), a.t("app_resources.close_search")
	default:
		return a.t("pane.find_directory"), a.tf("pane.find_directory_tip", a.ShortcutDisplay(shortcut.ActionFind)), a.t("pane.close_directory_search")
	}
}

func (a *App) openDirectorySearch(t *Tab) {
	a.markWindowInteracted()
	a.cancelPathEdit(t)
	if pane, _ := a.dirRoot.findTabPtr(t); pane != nil {
		a.collapseFeatureTab(pane)
	}
	t.SearchOpen = true
	t.searchFocusReq = true
}

func (a *App) closeDirectorySearch(t *Tab) {
	a.markWindowInteracted()
	hadQuery := strings.TrimSpace(t.FilterText) != ""
	pendingCategoryReload := t.categoryFilterTimer != nil
	t.resetDirectorySearch()
	if t.recentView() {
		if hadQuery {
			a.applyRecentFilterAndSections(t, true)
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.spaceView() {
		if hadQuery {
			a.applySpaceFilterAndGroups(t, true)
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.appResourceView() {
		if hadQuery {
			a.applyAppResourceFilterAndSections(t, true)
			a.syncPreviewForTab(t)
		}
		return
	}
	if t.CategoryID != "" {
		if hadQuery || pendingCategoryReload {
			t.resetCategoryLoading()
			t.clearBrowsingResults()
			t.ErrMsg = ""
			a.loadCategoryPage(t, false, true)
		}
		return
	}
	a.applyFilterAndSort(t)
	a.syncPreview()
}

func (t *Tab) resetDirectorySearch() {
	t.SearchOpen = false
	t.searchFocusReq = false
	t.FilterText = ""
	t.stopS3SearchPage()
	t.s3PageErr = ""
}

func (a *App) handleDirectoryFindShortcuts(c *ui.Context) bool {
	t := a.curTab()
	if a.quickOpen {
		return false
	}
	pt := a.focusedPreviewTab(c, t)
	if pt != nil && pt.ToolbarSearchOpen && c.Shortcut(0, ui.KeyEscape) {
		a.closePreviewToolbarSearch(pt)
		return true
	}
	supportsSearch := t.supportsInlineSearch()
	if !supportsSearch && pt == nil {
		return false
	}

	if supportsSearch && t.SearchOpen && t.searchInput.Focused(c) && c.Shortcut(0, ui.KeyEscape) {
		a.closeDirectorySearch(t)
		return true
	}
	if !a.shortcut(c, shortcut.ActionFind) {
		return false
	}
	if pt != nil && a.openFocusedPreviewFind(pt) {
		return true
	}
	if supportsSearch {
		a.openDirectorySearch(t)
		return true
	}
	return false
}

func (a *App) directoryIconButton(c *ui.Context, key string, icon *ui.SVG, tip string) ui.Element {
	return a.styleIconButton(c, ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(tip), icon, tip)
}

func (a *App) directoryToggleIconButton(c *ui.Context, key string, icon *ui.SVG, tip string, active bool) ui.Element {
	return a.styleToggleIconButton(c, ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(tip), icon, tip, active)
}

func (a *App) hiddenFilesTooltip(t *Tab) string {
	sc := a.ShortcutDisplay(shortcut.ActionHiddenFiles)
	if a.tabShowHidden(t) {
		if sc != "" {
			return a.tf("pane.hide_hidden_files_tip", sc)
		}
		return a.t("pane.hide_hidden_files")
	}
	if sc != "" {
		return a.tf("pane.show_hidden_files_tip", sc)
	}
	return a.t("pane.show_hidden_files")
}

func (a *App) viewDirectorySearchInput(c *ui.Context, t *Tab) {
	previous := t.FilterText
	label, _, _ := a.inlineSearchLabels(t)
	inp := a.styledTextInput(c, &t.FilterText).Placeholder(label).Label(label).FontSize(12.5).Bind(&t.searchInput)
	if t.searchFocusReq {
		inp.Focus(ui.FocusOptions{PreventScroll: true})
		t.searchFocusReq = false
	}
	if t.FilterText != previous {
		a.markWindowInteracted()
		if t.recentView() {
			a.applyRecentFilterAndSections(t, true)
			a.syncPreviewForTab(t)
			return
		}
		if t.spaceView() {
			a.applySpaceFilterAndGroups(t, true)
			a.syncPreviewForTab(t)
			return
		}
		if t.appResourceView() {
			a.applyAppResourceFilterAndSections(t, true)
			a.syncPreviewForTab(t)
			return
		}
		if t.CategoryID != "" {
			a.scheduleCategoryFilter(t)
			return
		}
		t.s3PageErr = ""
		a.applyFilterAndSort(t)
		if !t.DirLoading && (len(t.Filtered) > 0 || !t.browsingResultsPending()) {
			a.syncPreviewForTab(t)
		}
		if t.directorySearching() {
			// An in-flight S3 page belongs to the directory and is filtered
			// against the latest query when it arrives.
			a.continueS3Search(t)
		} else {
			t.stopS3SearchPage()
		}
	}
}

func (a *App) viewDirectoryBreadcrumbs(c *ui.Context, t *Tab, segs []crumb) {
	if len(segs) == 0 {
		return
	}
	p := a.palette
	if len(segs) > 1 {
		ui.Row(c.Key("directory:ancestors")).MinWidth(0).Shrink(100).ClipX().AlignItems(ui.Center).Gap(4).Children(func() {
			for _, seg := range segs[:len(segs)-1] {
				a.viewDirectoryCrumb(c, t, seg, false)
				ui.Text(c, "/").Shrink(0).FontSize(12).TextColor(p.TextMuted)
			}
		})
	}
	a.viewDirectoryCrumb(c, t, segs[len(segs)-1], true)
}

func (a *App) viewDirectoryCrumb(c *ui.Context, t *Tab, seg crumb, isLast bool) {
	p := a.palette
	targetCol := p.TextSecondary
	tip := a.tf("pane.open_path", seg.path)
	if isLast {
		targetCol = p.TextPrimary
		if a.tabSupportsPathEdit(t) {
			tip = a.t("pane.click_edit_path")
		} else {
			tip = ""
		}
	}
	btn := ui.Box(c.Key("crumb:"+seg.path)).Padding(2, 5).Radius(4)
	if !isLast || a.tabSupportsPathEdit(t) {
		btn.Cursor(ui.CursorPointer)
	}
	if tip != "" {
		a.glassTooltip(c, btn, tip)
	}
	if isLast {
		btn.MinWidth(0).ClipX()
	} else {
		btn.Shrink(0)
	}
	targetBg := transparentOf(p.BgHover)
	if wsID := decodeWorkspaceCrumbPath(seg.path); wsID != "" {
		if ws, ok := a.workspaceByID(wsID); ok {
			if accentCol, hasColor := a.workspaceAccentColor(ws.Color); hasColor {
				targetBg = accentCol.Alpha(0.16)
				if btn.Hovered() {
					targetBg = accentCol.Alpha(0.24)
					targetCol = p.TextPrimary
				}
			}
		}
	} else if btn.Hovered() {
		targetBg = p.BgHover
		targetCol = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	col := btn.AnimateColor("fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		btn.Background(bg)
	}
	btn.Children(func() {
		ui.Text(c, seg.label).FontSize(12.5).TextColor(col).SingleLine().TruncateMiddle()
	})
	if !isLast {
		var pendingCrumbDrop func()
		isWorkspaceCrumb := decodeWorkspaceCrumbPath(seg.path) != ""
		if !isWorkspaceCrumb && a.attachDirDrop(btn, t.HostID, seg.path, func(fn func()) { pendingCrumbDrop = fn }) {
			btn.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if pendingCrumbDrop != nil {
			pendingCrumbDrop()
		}
	}
	if btn.Clicked() {
		if isLast {
			if a.tabSupportsPathEdit(t) {
				a.startPathEdit(t)
			}
		} else {
			if wsID := decodeWorkspaceCrumbPath(seg.path); wsID != "" {
				a.navigateWorkspace(t, wsID, true)
			} else {
				a.navigateTo(t, t.HostID, seg.path, "")
			}
		}
	}
}
