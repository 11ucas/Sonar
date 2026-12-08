package mainwin

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type dirAccessIssue struct {
	Path      string
	Attempted bool
}

type dirAccessMode int

const (
	dirAccessGrantable dirAccessMode = iota
	dirAccessDenied
)

func isDirPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	message := strings.ToLower(err.Error())
	for _, marker := range []string{
		"permission denied",
		"operation not permitted",
		"access denied",
		"accessdenied",
		"eacces",
		"eperm",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

func (t *Tab) ensureChildDirAccess() map[string]*dirAccessIssue {
	if t.ChildDirAccess == nil {
		t.ChildDirAccess = make(map[string]*dirAccessIssue)
	}
	return t.ChildDirAccess
}

func (t *Tab) childDirAccess(hostID provider.HostID, path string) *dirAccessIssue {
	if t == nil || len(t.ChildDirAccess) == 0 || strings.TrimSpace(path) == "" {
		return nil
	}
	return t.ChildDirAccess[cleanPathForHost(hostID, path)]
}

func (t *Tab) setChildDirAccess(hostID provider.HostID, path string, issue *dirAccessIssue) {
	if t == nil || strings.TrimSpace(path) == "" {
		return
	}
	t.ensureChildDirAccess()[cleanPathForHost(hostID, path)] = issue
}

func (t *Tab) clearChildDirAccess(hostID provider.HostID, path string) {
	if t == nil || len(t.ChildDirAccess) == 0 || strings.TrimSpace(path) == "" {
		return
	}
	delete(t.ChildDirAccess, cleanPathForHost(hostID, path))
}

func (a *App) applyPreviewDirCountResult(dirTab *Tab, pt *PreviewTab, ent provider.Entry, previous *dirAccessIssue, err error) {
	if pt == nil {
		return
	}
	if err == nil || !isDirPermissionError(err) {
		pt.DirAccess = nil
		if dirTab != nil {
			dirTab.clearChildDirAccess(ent.HostID, ent.Path)
		}
		return
	}
	if dirTab != nil && a.handleICloudDirError(ent.HostID, ent.Path, err) {
		pt.DirAccess = nil
		dirTab.clearChildDirAccess(ent.HostID, ent.Path)
		return
	}
	issue := &dirAccessIssue{
		Path: cleanPathForHost(ent.HostID, ent.Path),
	}
	if previous != nil &&
		samePathForHost(ent.HostID, previous.Path, ent.Path) {
		issue.Attempted = previous.Attempted
	}
	pt.DirAccess = issue
	if dirTab != nil {
		dirTab.setChildDirAccess(ent.HostID, ent.Path, issue)
	}
}

func (a *App) applyDirLoadError(t *Tab, hostID provider.HostID, dir string, err error) {
	if t == nil || err == nil {
		return
	}
	if a.handleICloudDirError(hostID, dir, err) {
		t.DirAccess = nil
		t.ErrMsg = err.Error()
		return
	}
	if isDirPermissionError(err) {
		t.DirAccess = &dirAccessIssue{Path: cleanPathForHost(hostID, dir)}
		t.ErrMsg = ""
		return
	}
	t.DirAccess = nil
	t.ErrMsg = err.Error()
}

func (a *App) dirAccessModeFor(hostID provider.HostID) dirAccessMode {
	if hostID != provider.LocalHostID || a.effectivePlatform() != "darwin" || a.macPermission == nil {
		return dirAccessDenied
	}
	if a.macPermissionStatus == macOSPermissionGranted {
		return dirAccessDenied
	}
	return dirAccessGrantable
}

func (a *App) openDirPermissionModal(t *Tab, path string) {
	if t == nil || strings.TrimSpace(path) == "" {
		return
	}
	clean := cleanPathForHost(t.HostID, path)
	sameTarget := a.dirPermissionModalOpen &&
		a.dirPermissionModalTab == t &&
		samePathForHost(t.HostID, a.dirPermissionModalPath, clean)
	a.dirPermissionModalOpen = true
	a.dirPermissionModalTab = t
	a.dirPermissionModalPath = clean
	if !sameTarget {
		a.dirPermissionModalAttempted = false
	}
}

func (a *App) closeDirPermissionModal() {
	a.dirPermissionModalOpen = false
	a.dirPermissionModalTab = nil
	a.dirPermissionModalPath = ""
	a.dirPermissionModalAttempted = false
}

func (a *App) markDirPermissionAttempted(t *Tab, path string, fromModal bool) {
	if fromModal {
		if a.dirPermissionModalOpen &&
			a.dirPermissionModalTab == t &&
			samePathForHost(t.HostID, a.dirPermissionModalPath, path) {
			a.dirPermissionModalAttempted = true
		}
		return
	}
	if t != nil && t.DirAccess != nil && samePathForHost(t.HostID, t.DirAccess.Path, path) {
		t.DirAccess.Attempted = true
	}
}

func (a *App) markPreviewDirPermissionAttempted(t *Tab, pt *PreviewTab, path string) {
	if pt == nil || pt.DirAccess == nil || !samePathForHost(pt.HostID, pt.DirAccess.Path, path) {
		return
	}
	pt.DirAccess.Attempted = true
	if issue := t.childDirAccess(pt.HostID, pt.DirAccess.Path); issue != nil {
		issue.Attempted = true
	}
}

func (a *App) startDirPermissionGuide(t *Tab, path string, fromModal bool) {
	a.startDirPermissionGuideFor(t, path, fromModal, nil)
}

func (a *App) startPreviewDirPermissionGuide(t *Tab, pt *PreviewTab) {
	if pt == nil || pt.DirAccess == nil {
		return
	}
	a.startDirPermissionGuideFor(t, pt.DirAccess.Path, false, pt)
}

func (a *App) startDirPermissionGuideFor(t *Tab, path string, fromModal bool, preview *PreviewTab) {
	if t == nil || a.dirPermissionBusy || a.dirAccessModeFor(t.HostID) != dirAccessGrantable {
		return
	}
	a.dirPermissionBusy = true
	started := a.runMacOSPermissionGuide(func(status macOSPermissionStatus, _ error) {
		a.dirPermissionBusy = false
		if status == macOSPermissionGranted {
			a.clearLocalChildDirAccess()
			a.retryAllLocalDirPermissionTabs()
			a.retryAllLocalPreviewDirPermissionTabs()
			if fromModal &&
				a.dirPermissionModalOpen &&
				a.dirPermissionModalTab == t &&
				samePathForHost(t.HostID, a.dirPermissionModalPath, path) {
				a.closeDirPermissionModal()
				a.expandTreeDir(t, path)
			}
			return
		}
		a.markDirPermissionAttempted(t, path, fromModal)
		a.markPreviewDirPermissionAttempted(t, preview, path)
	})
	if !started {
		a.dirPermissionBusy = false
	}
}

func (a *App) recheckDirPermission(t *Tab, path string, fromModal bool) {
	if t == nil || a.dirPermissionBusy || a.macPermission == nil {
		return
	}
	a.dirPermissionBusy = true
	win := a.win
	run := func() {
		status, err := a.macPermission.Check()
		dispatchUI(win, func() {
			a.dirPermissionBusy = false
			a.applyMacOSPermissionResult(status, err)
			if status == macOSPermissionGranted {
				a.clearLocalChildDirAccess()
			}
			a.retryAllLocalDirPermissionTabs()
			a.retryAllLocalPreviewDirPermissionTabs()
			if fromModal {
				a.retryDirPermissionModal(t, path)
			}
		})
	}
	if a.win == nil {
		run()
		return
	}
	go run()
}

func (a *App) retryPreviewDirPermission(t *Tab, pt *PreviewTab) {
	if t == nil || pt == nil || pt.DirAccess == nil {
		return
	}
	ent := pt.Plan.Entry
	if ent.Path == "" {
		return
	}
	a.loadPreviewTabEntry(t, pt, ent)
}

func (a *App) retryDirPermissionFallback(t *Tab, path string) {
	if t == nil || t.DirAccess == nil || !samePathForHost(t.HostID, t.DirAccess.Path, path) {
		return
	}
	attempted := t.DirAccess.Attempted
	if samePathForHost(t.HostID, t.Dir, path) {
		a.refreshTabPreserveSelection(t)
	} else {
		a.loadDirInternal(t, t.HostID, path, "")
	}
	if t.DirAccess != nil {
		t.DirAccess.Attempted = attempted
	}
}

func (a *App) retryDirPermissionModal(t *Tab, path string) {
	if t == nil {
		a.closeDirPermissionModal()
		return
	}
	clean := cleanPathForHost(t.HostID, path)
	if a.dirPermissionBusy || t.treeLoads[clean] != nil {
		return
	}
	a.dirPermissionBusy = true
	a.fetchTreeDirPage(t, clean, "", true, func(err error) {
		a.dirPermissionBusy = false
		if err != nil {
			return
		}
		if a.dirPermissionModalOpen &&
			a.dirPermissionModalTab == t &&
			samePathForHost(t.HostID, a.dirPermissionModalPath, clean) {
			a.closeDirPermissionModal()
			a.expandTreeDir(t, clean)
		}
	})
}

func (a *App) retryAllLocalDirPermissionTabs() {
	for _, tab := range a.allTabs() {
		if tab == nil || tab.HostID != provider.LocalHostID || tab.CategoryID != "" || tab.DirAccess == nil {
			continue
		}
		a.retryDirPermissionFallback(tab, tab.DirAccess.Path)
	}
}

func (a *App) retryAllLocalPreviewDirPermissionTabs() {
	type target struct {
		tab *Tab
		pt  *PreviewTab
	}
	var targets []target
	for _, tab := range a.allTabs() {
		if tab == nil || tab.PreviewRoot == nil {
			continue
		}
		tab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt != nil && pt.HostID == provider.LocalHostID && pt.DirAccess != nil {
				targets = append(targets, target{tab: tab, pt: pt})
			}
		})
	}
	for _, target := range targets {
		a.retryPreviewDirPermission(target.tab, target.pt)
	}
}

func (a *App) hasVisibleLocalPreviewDirPermissionIssues() bool {
	for _, tab := range a.visibleDirTabs() {
		if tab == nil || tab.PreviewRoot == nil {
			continue
		}
		found := false
		tab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt != nil && pt.HostID == provider.LocalHostID && pt.DirAccess != nil {
				found = true
			}
		})
		if found {
			return true
		}
	}
	return false
}

func (a *App) clearLocalChildDirAccess() {
	for _, tab := range a.allTabs() {
		if tab != nil && tab.HostID == provider.LocalHostID {
			tab.ChildDirAccess = nil
		}
	}
}

func (a *App) retryVisibleDirPermissionTabs() {
	if a.effectivePlatform() != "darwin" || a.macPermission == nil || a.dirPermissionChecking {
		return
	}
	var targets []*Tab
	for _, tab := range a.visibleDirTabs() {
		if tab != nil && tab.HostID == provider.LocalHostID && tab.DirAccess != nil {
			targets = append(targets, tab)
		}
	}
	if len(targets) == 0 && !a.hasVisibleLocalPreviewDirPermissionIssues() {
		return
	}
	a.dirPermissionChecking = true
	win := a.win
	run := func() {
		status, err := a.macPermission.Check()
		dispatchUI(win, func() {
			a.dirPermissionChecking = false
			a.applyMacOSPermissionResult(status, err)
			if status == macOSPermissionGranted {
				a.clearLocalChildDirAccess()
			}
			for _, tab := range targets {
				if tab.DirAccess != nil && a.dirTabExists(tab) {
					a.retryDirPermissionFallback(tab, tab.DirAccess.Path)
				}
			}
			a.retryAllLocalPreviewDirPermissionTabs()
		})
	}
	if a.win == nil {
		run()
		return
	}
	go run()
}

func (a *App) dirTabExists(target *Tab) bool {
	for _, tab := range a.allTabs() {
		if tab == target {
			return true
		}
	}
	return false
}

type dirPermissionPanel struct {
	key       string
	hostID    provider.HostID
	path      string
	attempted bool
	onGrant   func()
	onRecheck func()
	onRetry   func()
}

func (a *App) viewDirPermissionFallback(c *ui.Context, t *Tab) {
	if t == nil || t.DirAccess == nil {
		return
	}
	issue := t.DirAccess
	path := issue.Path
	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.viewDirPermissionPanel(c, dirPermissionPanel{
			key:       fmt.Sprintf("dir-perm-fallback-%d", t.ID),
			hostID:    t.HostID,
			path:      path,
			attempted: issue.Attempted,
			onGrant:   func() { a.startDirPermissionGuide(t, path, false) },
			onRecheck: func() { a.recheckDirPermission(t, path, false) },
			onRetry:   func() { a.retryDirPermissionFallback(t, path) },
		})
	})
}

func (a *App) viewDirPermissionModal(c *ui.Context) {
	t := a.dirPermissionModalTab
	if t == nil || strings.TrimSpace(a.dirPermissionModalPath) == "" {
		a.closeDirPermissionModal()
		return
	}
	p := a.palette
	path := a.dirPermissionModalPath
	ui.Box(c).Width(420).Background(p.BgElevated).Children(func() {
		a.viewDirPermissionPanel(c, dirPermissionPanel{
			key:       "dir-perm-modal",
			hostID:    t.HostID,
			path:      path,
			attempted: a.dirPermissionModalAttempted,
			onGrant:   func() { a.startDirPermissionGuide(t, path, true) },
			onRecheck: func() { a.recheckDirPermission(t, path, true) },
			onRetry:   func() { a.retryDirPermissionModal(t, path) },
		})

		closeBtn := ui.Box(c.Key("dir-perm-modal-close")).Absolute().Top(14).Right(14).
			Size(30, 30).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).Tooltip(a.t("dir_perm.close"))
		targetCloseBg := transparentOf(p.BgHover)
		targetCloseBorder := p.BorderDefault
		targetCloseFg := p.TextSecondary
		if closeBtn.Hovered() {
			targetCloseBg = p.BgHover
			targetCloseBorder = p.BorderStrong
			targetCloseFg = p.TextPrimary
		}
		closeBg := closeBtn.AnimateColor("bg", targetCloseBg, hoverColorAnim)
		closeBorder := closeBtn.AnimateColor("border", targetCloseBorder, hoverColorAnim)
		closeFg := closeBtn.AnimateColor("fg", targetCloseFg, hoverColorAnim)
		if closeBg.A > 0 {
			closeBtn.Background(closeBg)
		}
		closeBtn.Border(1, closeBorder).Children(func() {
			ui.Icon(c, theme.IconClose).Size(14, 14).TextColor(closeFg)
		})
		if closeBtn.Clicked() {
			a.closeDirPermissionModal()
		}
	})
}

func (a *App) viewDirPermissionPanel(c *ui.Context, spec dirPermissionPanel) {
	p := a.palette
	mode := a.dirAccessModeFor(spec.hostID)
	titleKey := "dir_perm.title"
	descKey := "dir_perm.desc"
	if mode == dirAccessDenied {
		titleKey = "dir_perm.denied_title"
		descKey = "dir_perm.denied_desc"
	}
	displayPath := a.compactDisplayPath(spec.hostID, spec.path)

	ui.Column(c).FillWidth().MaxWidth(420).Padding(36, 32, 30, 32).
		Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Image(c, theme.FolderLockLogo).Size(64, 64).Fit(ui.Contain)

		ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t(titleKey)).FontSize(17).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, a.tf(descKey, displayPath)).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
		})

		ui.Row(c).Margin(6, 0, 0, 0).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			if mode == dirAccessGrantable {
				a.viewDirPermissionGrantButton(c, spec)
				if spec.attempted && !a.dirPermissionBusy {
					a.viewDirPermissionRecheckButton(c, spec)
				}
				return
			}
			a.viewDirPermissionRetryButton(c, spec)
		})
	})
}

func (a *App) viewDirPermissionGrantButton(c *ui.Context, spec dirPermissionPanel) {
	p := a.palette
	bg := p.TechBlue
	fg := ui.Hex("#FFFFFF")
	label := a.t("dir_perm.grant_btn")
	if a.dirPermissionBusy {
		bg = p.BgActive
		fg = p.TextMuted
		label = a.t("dir_perm.granting_btn")
	}
	btn := ui.Row(c.Key(spec.key + "-grant")).Height(36).PaddingX(20).Gap(7).
		AlignItems(ui.Center).Justify(ui.Center).Radius(8).
		Background(bg).Cursor(ui.CursorPointer)
	if !a.dirPermissionBusy && btn.Hovered() {
		btn.Background(p.TechBlueHover)
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconLock).Size(14, 14).TextColor(fg)
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && !a.dirPermissionBusy && spec.onGrant != nil {
		spec.onGrant()
	}
}

func (a *App) viewDirPermissionRecheckButton(c *ui.Context, spec dirPermissionPanel) {
	p := a.palette
	btn := ui.Row(c.Key(spec.key+"-recheck")).Height(36).PaddingX(14).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Radius(8).
		Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(p.BgHover).Border(1, p.BorderStrong)
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.TextSecondary)
		ui.Text(c, a.t("dir_perm.retry_check")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
	})
	if btn.Clicked() && spec.onRecheck != nil {
		spec.onRecheck()
	}
}

func (a *App) viewDirPermissionRetryButton(c *ui.Context, spec dirPermissionPanel) {
	p := a.palette
	bg := p.TechBlue
	fg := ui.Hex("#FFFFFF")
	if a.dirPermissionBusy {
		bg = p.BgActive
		fg = p.TextMuted
	}
	btn := ui.Row(c.Key(spec.key + "-retry")).Height(36).PaddingX(18).Gap(6).
		AlignItems(ui.Center).Justify(ui.Center).Radius(8).
		Background(bg).Cursor(ui.CursorPointer)
	if !a.dirPermissionBusy && btn.Hovered() {
		btn.Background(p.TechBlueHover)
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(fg)
		ui.Text(c, a.t("dir_perm.retry_btn")).FontSize(12.5).FontWeight(600).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && !a.dirPermissionBusy && spec.onRetry != nil {
		spec.onRetry()
	}
}

func (a *App) viewEntryDirPermissionTag(c *ui.Context, t *Tab, ent provider.Entry) {
	if t == nil || !ent.IsDir || t.childDirAccess(ent.HostID, ent.Path) == nil {
		return
	}
	p := a.palette
	ui.Box(c.Key("dir-perm-tag:"+ent.Path)).Padding(1, 6).Radius(4).
		Background(p.TechBlueBg).Shrink(0).Children(func() {
		ui.Text(c, a.t("dir_perm.tag_required")).FontSize(10.5).FontWeight(500).
			TextColor(p.TechBlueText).SingleLine()
	})
}

func (a *App) viewPreviewDirPermissionAction(c *ui.Context, t *Tab, pt *PreviewTab) {
	if t == nil || pt == nil || pt.DirAccess == nil {
		return
	}
	if a.dirAccessModeFor(pt.HostID) == dirAccessGrantable {
		a.viewPreviewDirPermissionGrantButton(c, t, pt)
		return
	}
	a.viewPreviewDirPermissionRetryButton(c, t, pt)
}

func (a *App) viewPreviewDirPermissionGrantButton(c *ui.Context, t *Tab, pt *PreviewTab) {
	p := a.palette
	bg := p.TechBlue
	fg := ui.Hex("#FFFFFF")
	label := a.t("dir_perm.grant_btn")
	if a.dirPermissionBusy {
		bg = p.BgActive
		fg = p.TextMuted
		label = a.t("dir_perm.granting_btn")
	}
	btn := ui.Row(c.Key(fmt.Sprintf("preview-dir-perm-grant-%d", pt.ID))).Height(26).
		PaddingX(10).Gap(5).AlignItems(ui.Center).Justify(ui.Center).Radius(6).
		Background(bg).Shrink(0).Cursor(ui.CursorPointer)
	if !a.dirPermissionBusy && btn.Hovered() {
		btn.Background(p.TechBlueHover)
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconLock).Size(12, 12).TextColor(fg)
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(fg).SingleLine()
	})
	if btn.Clicked() && !a.dirPermissionBusy {
		a.startPreviewDirPermissionGuide(t, pt)
	}
}

func (a *App) viewPreviewDirPermissionRetryButton(c *ui.Context, t *Tab, pt *PreviewTab) {
	p := a.palette
	btn := ui.Row(c.Key(fmt.Sprintf("preview-dir-perm-retry-%d", pt.ID))).Height(26).
		PaddingX(9).Gap(5).AlignItems(ui.Center).Justify(ui.Center).Radius(6).
		Background(p.BgActive).Border(1, p.BorderDefault).Shrink(0).Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(p.BgHover).Border(1, p.BorderStrong)
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconRefresh).Size(11, 11).TextColor(p.TextSecondary)
		ui.Text(c, a.t("dir_perm.retry_btn")).FontSize(11.5).FontWeight(500).
			TextColor(p.TextPrimary).SingleLine()
	})
	if btn.Clicked() && !a.dirPermissionBusy {
		a.retryPreviewDirPermission(t, pt)
	}
}
