package mainwin

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/gitops"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	devSidebarWidth    float32 = 220
	devPreviewMinWidth float32 = 160
	devPRThrottle              = 30 * time.Second
)

// activeDevModeTab returns the active directory tab when it is in Dev Mode.
func (a *App) activeDevModeTab() *Tab {
	t := a.curTab()
	if t == nil || !a.isGitProjectMode(t) || !t.GitProjectActive {
		return nil
	}
	return t
}

// usesWorkspaceDevTopBar reports whether the active Dev Mode workspace renders
// one full-width top bar spanning both the main workspace and Dev sidebar.
func (a *App) usesWorkspaceDevTopBar() bool {
	return a.activeDevModeTab() != nil && a.dirLeafCount() == 1
}

// previewSplitBoundsForTab returns split minimums adjusted for Dev Mode.
func (a *App) previewSplitBoundsForTab(t *Tab, leafCount int) (sideMin, mainMin float32) {
	sideMin, mainMin = previewSplitBoundsForLeafCount(leafCount)
	if a.isGitProjectMode(t) {
		sideMin = devPreviewMinWidth
	}
	return sideMin, mainMin
}

func (a *App) viewDevModeSidebar(c *ui.Context, t *Tab) {
	if t == nil {
		return
	}
	p := a.palette
	sidebar := ui.Column(c.Key("dev-sidebar")).
		Width(devSidebarWidth).Shrink(0).FillHeight().
		BorderWidth(0, 1, 0, 0).BorderColor(p.BorderSubtle)
	sidebar.Children(func() {
		scroll := ui.Scroll(c.Key("dev-sidebar-scroll")).FillWidth().Grow(1)
		scroll.Children(func() {
			topPad := float32(12)
			if a.usesWorkspaceDevTopBar() {
				// Align the sidebar's first row with the file pane column header.
				topPad = dirPaneTabsHeaderHeight + filePaneTopInset
			}
			ui.Column(c.Key("dev-sidebar-content")).FillWidth().Padding(topPad, 12, 12, 12).Gap(4).Children(func() {
				a.viewDevSidebarWorktreeRow(c, t)
				a.viewDevSidebarBranchRow(c, t)
				a.viewDevSidebarChangesRow(c, t)
				a.viewDevSidebarPullRequests(c, t)
			})
		})
	})
}

func (a *App) devSidebarRowStyle(c *ui.Context, row ui.Element, selected bool) ui.Element {
	p := a.palette
	targetBg := transparentOf(p.BgHover)
	if selected {
		targetBg = popupSelectedBackground(p)
	} else if row.Hovered() {
		targetBg = popupHoverBackground(p)
	}
	if bg := row.AnimateColor("dev-sidebar-row-bg", targetBg, hoverColorAnim); bg.A > 0 {
		row.Background(bg)
	}
	return row
}

func (a *App) viewDevSidebarWorktreeRow(c *ui.Context, t *Tab) {
	p := a.palette
	wtName := t.GitStatus.CurrentWorktreeName
	if wtName == "" {
		wtName = "main"
	}
	row := ui.Row(c.Key("dev-worktree-row")).
		FillWidth().Height(32).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("git.worktree_tip"))
	a.glassTooltip(c, row, a.t("git.worktree_tip"))
	row = a.devSidebarRowStyle(c, row, t.GitWorktreeMenuOpen)
	row.Children(func() {
		ui.Icon(c, theme.IconWorktree).Size(14, 14).Shrink(0).TextColor(p.AccentInfo)
		ui.Text(c, wtName).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		ui.Icon(c, theme.IconChevronDown).Size(11, 11).Shrink(0).TextColor(p.TextMuted)
	})
	if row.Clicked() {
		a.markWindowInteracted()
		a.focusPaneForTab(t)
		t.GitBranchMenuOpen = false
		t.GitWorktreeMenuOpen = !t.GitWorktreeMenuOpen
		if t.GitWorktreeMenuOpen {
			t.GitWorktreeQuery = ""
			t.gitWorktreeFocusReq = true
			a.refreshTabGitStatusAsync(t)
		}
	}
	a.viewGitWorktreePopover(c, row, t)
}

func (a *App) viewDevSidebarBranchRow(c *ui.Context, t *Tab) {
	p := a.palette
	branchName := t.GitStatus.CurrentBranch
	if branchName == "" {
		branchName = "..."
	}
	iconCol := p.TextMuted
	if t.GitStatus.IsRepo {
		iconCol = gitBranchColorOther
		if t.GitStatus.Dirty {
			iconCol = gitBranchColorDirty
		} else if t.GitStatus.IsMainBranch {
			iconCol = gitBranchColorMain
		}
	}
	row := ui.Row(c.Key("dev-branch-row")).
		FillWidth().Height(32).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("git.branch_tip"))
	a.glassTooltip(c, row, a.t("git.branch_tip"))
	row = a.devSidebarRowStyle(c, row, t.GitBranchMenuOpen)
	row.Children(func() {
		ui.Icon(c, theme.IconGitBranch).Size(14, 14).Shrink(0).TextColor(iconCol)
		ui.Text(c, branchName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		ui.Icon(c, theme.IconChevronDown).Size(11, 11).Shrink(0).TextColor(p.TextMuted)
	})
	if row.Clicked() {
		a.markWindowInteracted()
		a.focusPaneForTab(t)
		t.GitWorktreeMenuOpen = false
		t.GitBranchMenuOpen = !t.GitBranchMenuOpen
		if t.GitBranchMenuOpen {
			t.GitBranchQuery = ""
			t.gitBranchFocusReq = true
			a.refreshTabGitStatusAsync(t)
		}
	}
	a.viewGitBranchPopover(c, row, t)
}

func (a *App) devChangesTotals(files []gitops.ChangeFile) (added, deleted int) {
	for _, f := range files {
		added += f.Added
		deleted += f.Deleted
	}
	return added, deleted
}

func (a *App) viewDevSidebarChangesRow(c *ui.Context, t *Tab) {
	p := a.palette
	row := ui.Row(c.Key("dev-changes-row")).
		FillWidth().Height(30).PaddingX(8).Gap(8).Radius(7).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("dev.changes"))
	row = a.devSidebarRowStyle(c, row, dirTabHasVisibleChangesTab(t))
	row.Children(func() {
		ui.Icon(c, theme.IconCode).Size(14, 14).Shrink(0).TextColor(p.TextMuted)
		ui.Text(c, a.t("dev.changes")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).Grow(1)
		if len(t.GitChanges) > 0 {
			added, deleted := a.devChangesTotals(t.GitChanges)
			if added > 0 {
				ui.Text(c, fmt.Sprintf("+%d", added)).FontSize(11.5).FontWeight(500).TextColor(p.AccentSuccess).Shrink(0)
			}
			if deleted > 0 {
				ui.Text(c, fmt.Sprintf("-%d", deleted)).FontSize(11.5).FontWeight(500).TextColor(p.AccentDanger).Shrink(0)
			}
		}
	})
	if row.Clicked() {
		a.markWindowInteracted()
		a.focusPaneForTab(t)
		a.openChangesTab(t)
	}
}

func (a *App) viewDevSidebarPullRequests(c *ui.Context, t *Tab) {
	p := a.palette
	ui.Box(c.Key("dev-sidebar-divider")).FillWidth().Height(1).Background(p.BorderSubtle).Margin(8, 0, 8, 0)
	header := ui.Row(c.Key("dev-pr-header")).FillWidth().Height(26).PaddingX(8).AlignItems(ui.Center).Gap(6)
	header.Children(func() {
		ui.Text(c, a.t("dev.pull_requests")).FontSize(11).FontWeight(600).TextColor(p.TextMuted).Grow(1)
		refreshBtn := ui.Box(c.Key("dev-pr-refresh")).Size(22, 22).Radius(5).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("dev.pr_refresh"))
		a.glassTooltip(c, refreshBtn, a.t("dev.pr_refresh"))
		if refreshBtn.Hovered() {
			refreshBtn.Background(p.BgHover)
		}
		refreshBtn.Children(func() {
			ui.Icon(c, theme.IconRefresh).Size(12, 12).TextColor(p.TextMuted)
		})
		if refreshBtn.Clicked() {
			a.markWindowInteracted()
			a.focusPaneForTab(t)
			a.refreshTabPRAsync(t, true)
		}
	})

	body := ui.Column(c.Key("dev-pr-list")).FillWidth().Gap(4)
	body.Children(func() {
		if t.GitPRLoading && len(t.GitPRs) == 0 && t.GitPRErrCode == "" {
			ui.Box(c).FillWidth().PaddingX(8).PaddingY(4).Children(func() {
				ui.Text(c, a.t("dev.pr_loading")).FontSize(11.5).TextColor(p.TextMuted)
			})
			return
		}
		if len(t.GitPRs) == 0 && t.GitPRErrCode == "" {
			ui.Box(c).FillWidth().PaddingX(8).PaddingY(4).Children(func() {
				ui.Text(c, a.t("dev.pr_empty")).FontSize(11.5).TextColor(p.TextMuted)
			})
		}
		for _, pr := range t.GitPRs {
			a.viewDevSidebarPRCard(c, pr)
		}
		if t.GitPRErrCode != "" {
			hint := a.devPRErrorHint(t)
			if hint != "" {
				ui.Box(c).FillWidth().PaddingX(8).PaddingY(4).Children(func() {
					ui.Text(c, hint).FontSize(11).TextColor(p.TextMuted)
				})
			}
		}
	})
}

func (a *App) devPRStatusLabel(status gitops.PullRequestStatus) string {
	switch status {
	case gitops.PRStatusDraft:
		return a.t("dev.pr_status_draft")
	case gitops.PRStatusChecksFailing:
		return a.t("dev.pr_status_checks_failing")
	case gitops.PRStatusChecksPending:
		return a.t("dev.pr_status_checks_pending")
	case gitops.PRStatusChangesRequest:
		return a.t("dev.pr_status_changes_requested")
	case gitops.PRStatusConflicts:
		return a.t("dev.pr_status_conflicts")
	case gitops.PRStatusBlocked:
		return a.t("dev.pr_status_blocked")
	case gitops.PRStatusReadyToMerge:
		return a.t("dev.pr_status_ready")
	default:
		return a.t("dev.pr_status_open")
	}
}

func (a *App) devPRStatusColor(status gitops.PullRequestStatus) ui.Color {
	p := a.palette
	switch status {
	case gitops.PRStatusReadyToMerge:
		return p.AccentSuccess
	case gitops.PRStatusChecksFailing, gitops.PRStatusConflicts, gitops.PRStatusChangesRequest:
		return p.AccentDanger
	case gitops.PRStatusChecksPending, gitops.PRStatusBlocked:
		return p.AccentWarning
	case gitops.PRStatusDraft:
		return p.TextMuted
	default:
		return p.TextSecondary
	}
}

func (a *App) viewDevSidebarPRCard(c *ui.Context, pr gitops.PullRequest) {
	p := a.palette
	card := ui.Column(c.Key(fmt.Sprintf("dev-pr-card:%d", pr.Number))).
		FillWidth().Padding(8, 8, 8, 8).Gap(3).Radius(8).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(pr.Title)
	if card.Hovered() {
		card.Background(popupHoverBackground(p))
	}
	card.Children(func() {
		titleRow := ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center)
		titleRow.Children(func() {
			ui.Icon(c, theme.IconGitPullRequest).Size(13, 13).Shrink(0).TextColor(p.TextSecondary)
			title := pr.Title
			if title == "" {
				title = fmt.Sprintf("#%d", pr.Number)
			}
			ui.Text(c, title).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
		})
		statusText := fmt.Sprintf("#%d · %s", pr.Number, a.devPRStatusLabel(pr.Status))
		ui.Text(c, statusText).FontSize(11).TextColor(a.devPRStatusColor(pr.Status)).SingleLine().TruncateMiddle().Padding(0, 20, 0, 0)
	})
	if card.Clicked() {
		a.markWindowInteracted()
		if pr.URL != "" {
			a.openExternalURL(pr.URL)
		}
	}
}

func (a *App) devPRErrorHint(t *Tab) string {
	switch t.GitPRErrCode {
	case "gh_missing":
		return a.t("dev.pr_need_gh")
	case "gh_auth":
		return a.t("dev.pr_need_auth")
	case "not_github":
		return a.t("dev.pr_not_github")
	case "error":
		if t.GitPRErrDetail != "" {
			return a.tf("dev.pr_load_failed_detail", t.GitPRErrDetail)
		}
		return a.t("dev.pr_load_failed")
	default:
		return ""
	}
}

func (a *App) viewDevModeOpenEditorButton(c *ui.Context, pane *DirPane, t *Tab, searchOpen bool) {
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff || t == nil || t.Dir == "" {
		return
	}
	p := a.palette
	prefs := c.Preferences()
	icon := theme.IconVSCode
	if mode == config.GitQuickOpenZed {
		icon = theme.IconZed
	}
	edName, _ := a.editorDisplayNameAndIcon(mode)
	tip := a.tf("pane.open_git_editor_tip", edName)

	btn := ui.Row(c.Key(fmt.Sprintf("git-open-editor:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Gap(5).Radius(99).AlignItems(ui.Center)
	if !searchOpen {
		btn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(tip)
		a.glassTooltip(c, btn, tip)
	}
	btn = a.styleTopbarGlassSurface(c, btn,
		topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
		topbarControlGlassMaterialFor(p, topbarControlDefault, !searchOpen),
		true,
	)
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).Shrink(0).TextColor(p.TextPrimary)
		ui.Text(c, edName).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine().MaxWidth(110).TruncateMiddle()
	})
	if !searchOpen && btn.Clicked() {
		a.markWindowInteracted()
		a.focusPaneForTab(t)
		a.openGitDirInEditor(t.Dir)
	}
}

// ---- Changes data ----

func copyBoolMap(src map[string]bool) map[string]bool {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]bool, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (a *App) refreshTabChangesAsync(t *Tab) {
	if t == nil || !a.isGitProjectMode(t) || t.Dir == "" {
		return
	}
	withDiffs := dirTabHasChangesTab(t)
	if t.GitChangesDir != t.Dir {
		t.GitChanges = nil
		t.GitChangesDir = t.Dir
		t.DevDiffExpanded = nil
		t.DevDiffCollapsed = nil
	}
	t.GitChangesGen++
	gen := t.GitChangesGen
	dir := t.Dir
	fullFiles := copyBoolMap(t.DevDiffExpanded)
	t.GitChangesLoading = true
	t.GitChangesErr = ""

	apply := func(files []gitops.ChangeFile, err error) {
		if t.GitChangesGen != gen || t.Dir != dir || !a.isGitProjectMode(t) {
			return
		}
		t.GitChangesLoading = false
		if err != nil {
			t.GitChangesErr = err.Error()
			return
		}
		t.GitChanges = files
		t.GitChangesErr = ""
	}

	run := func() ([]gitops.ChangeFile, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		files, err := gitops.InspectChanges(ctx, dir)
		if err != nil {
			return nil, err
		}
		if withDiffs {
			files, err = gitops.LoadChangeDiffs(ctx, dir, files, gitops.ChangesOptions{FullFiles: fullFiles})
			if err != nil {
				return nil, err
			}
		}
		return files, nil
	}

	if a.win == nil {
		files, err := run()
		apply(files, err)
		return
	}
	go func() {
		files, err := run()
		if a.win != nil {
			a.win.Update(func() {
				apply(files, err)
			})
		}
	}()
}

func (a *App) refreshTabPRAsync(t *Tab, force bool) {
	if t == nil || !a.isGitProjectMode(t) || t.Dir == "" {
		return
	}
	if !force {
		if t.GitPRLoading {
			return
		}
		if !t.GitPRFetchedAt.IsZero() && time.Since(t.GitPRFetchedAt) < devPRThrottle {
			return
		}
	}
	if t.GitPRDir != t.Dir {
		t.GitPRs = nil
		t.GitPRDir = t.Dir
		t.GitPRErrCode = ""
		t.GitPRErrDetail = ""
	}
	t.GitPRGen++
	gen := t.GitPRGen
	dir := t.Dir
	t.GitPRLoading = true

	apply := func(prs []gitops.PullRequest, err error) {
		if t.GitPRGen != gen || t.Dir != dir || !a.isGitProjectMode(t) {
			return
		}
		t.GitPRLoading = false
		t.GitPRFetchedAt = time.Now()
		if err == nil {
			t.GitPRs = prs
			t.GitPRErrCode = ""
			t.GitPRErrDetail = ""
			return
		}
		switch {
		case errors.Is(err, gitops.ErrGhMissing):
			t.GitPRErrCode = "gh_missing"
			t.GitPRErrDetail = ""
		case errors.Is(err, gitops.ErrGhNotAuthenticated):
			t.GitPRErrCode = "gh_auth"
			t.GitPRErrDetail = ""
		case errors.Is(err, gitops.ErrNoGitHubRemote):
			t.GitPRErrCode = "not_github"
			t.GitPRErrDetail = ""
		default:
			t.GitPRErrCode = "error"
			t.GitPRErrDetail = err.Error()
		}
	}

	run := func() ([]gitops.PullRequest, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return gitops.InspectPullRequests(ctx, dir)
	}

	if a.win == nil {
		prs, err := run()
		apply(prs, err)
		return
	}
	go func() {
		prs, err := run()
		if a.win != nil {
			a.win.Update(func() {
				apply(prs, err)
			})
		}
	}()
}

// ---- Changes preview tab ----

func findChangesTabInTree(root *PreviewSplitNode) (*PreviewPane, int, *PreviewTab) {
	if root == nil {
		return nil, -1, nil
	}
	var foundPane *PreviewPane
	var foundIdx int
	var foundTab *PreviewTab
	root.walkPanes(func(pane *PreviewPane) {
		if foundTab != nil {
			return
		}
		for i, pt := range pane.Tabs {
			if pt != nil && pt.IsChanges {
				foundPane, foundIdx, foundTab = pane, i, pt
				return
			}
		}
	})
	return foundPane, foundIdx, foundTab
}

func dirTabHasChangesTab(t *Tab) bool {
	if t == nil || t.PreviewRoot == nil {
		return false
	}
	_, _, pt := findChangesTabInTree(t.PreviewRoot)
	return pt != nil
}

func dirTabHasVisibleChangesTab(t *Tab) bool {
	if t == nil || t.PreviewRoot == nil {
		return false
	}
	found := false
	t.PreviewRoot.walkPanes(func(pane *PreviewPane) {
		if act := pane.activeTab(); act != nil && act.IsChanges {
			found = true
		}
	})
	return found
}

func devSelectionKeyForEntry(ent provider.Entry) string {
	if ent.Path == "" {
		return ""
	}
	return string(ent.HostID) + ":" + cleanPathForHost(ent.HostID, ent.Path)
}

func (a *App) captureDevChangesSelectionKey(t *Tab) {
	if t == nil {
		return
	}
	if ent, ok := a.selectedEntry(t); ok {
		t.devChangesSelectionKey = devSelectionKeyForEntry(ent)
	} else {
		t.devChangesSelectionKey = ""
	}
}

func (a *App) openChangesTab(t *Tab) {
	if t == nil {
		return
	}
	a.ensureTabPreviewTree(t)
	a.captureDevChangesSelectionKey(t)
	if pane, idx, pt := findChangesTabInTree(t.PreviewRoot); pt != nil {
		pane.ActiveIdx = idx
		t.ActivePreviewPaneID = pane.ID
		a.refreshTabChangesAsync(t)
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return
	}
	pt := a.newPreviewTab(true)
	pt.IsChanges = true
	pt.HostID = provider.LocalHostID
	pt.DisplayTitle = a.t("dev.changes")
	pt.DisplayTooltip = a.t("dev.changes")
	pt.Plan = preview.Plan{Kind: preview.KindNative}
	pane.Tabs = append(pane.Tabs, pt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	t.ActivePreviewPaneID = pane.ID
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	a.refreshTabChangesAsync(t)
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) closeChangesTabsForTab(t *Tab) {
	if t == nil || t.PreviewRoot == nil {
		return
	}
	var emptyPaneIDs []uint64
	t.PreviewRoot.walkPanes(func(pane *PreviewPane) {
		kept := pane.Tabs[:0]
		for _, pt := range pane.Tabs {
			if pt != nil && pt.IsChanges {
				continue
			}
			kept = append(kept, pt)
		}
		pane.Tabs = kept
		if len(pane.Tabs) == 0 {
			pane.ActiveIdx = 0
			emptyPaneIDs = append(emptyPaneIDs, pane.ID)
			return
		}
		if pane.ActiveIdx >= len(pane.Tabs) {
			pane.ActiveIdx = len(pane.Tabs) - 1
		}
		if pane.ActiveIdx < 0 {
			pane.ActiveIdx = 0
		}
	})
	for _, id := range emptyPaneIDs {
		if t.PreviewRoot != nil && t.PreviewRoot.leafCount() > 1 {
			t.PreviewRoot = collapseEmptyPane(t.PreviewRoot, id)
		}
	}
	if t.PreviewRoot != nil && t.PreviewRoot.findPane(t.ActivePreviewPaneID) == nil {
		if first := t.PreviewRoot.firstLeaf(); first != nil {
			t.ActivePreviewPaneID = first.ID
		}
	}
}

func (a *App) viewChangesTab(c *ui.Context, dirTab *Tab) {
	p := a.palette
	root := ui.Box(c.Key("dev-changes-tab")).Fill()
	root.Children(func() {
		if dirTab.GitChangesLoading && len(dirTab.GitChanges) == 0 && dirTab.GitChangesErr == "" {
			ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.t("dev.changes_loading")).FontSize(12.5).TextColor(p.TextMuted)
			})
			return
		}
		if dirTab.GitChangesErr != "" && len(dirTab.GitChanges) == 0 {
			ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Padding(24).Children(func() {
				ui.Text(c, a.t("dev.changes_load_failed")).FontSize(12.5).TextColor(p.AccentDanger).TextAlign(ui.Center)
				ui.Text(c, dirTab.GitChangesErr).FontSize(11).TextColor(p.TextMuted).TextAlign(ui.Center)
			})
			return
		}
		if len(dirTab.GitChanges) == 0 {
			ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
				ui.Icon(c, theme.IconCode).Size(24, 24).TextColor(p.TextMuted)
				ui.Text(c, a.t("dev.changes_empty")).FontSize(12.5).TextColor(p.TextMuted)
			})
			return
		}
		scroll := ui.Scroll(c.Key("dev-changes-scroll")).Fill()
		scroll.Children(func() {
			ui.Column(c.Key("dev-changes-list")).FillWidth().Padding(12, 12, 12, 12).Gap(10).Children(func() {
				if dirTab.GitChangesLoading {
					ui.Text(c, a.t("dev.changes_loading")).FontSize(11).TextColor(p.TextMuted)
				}
				if dirTab.GitChangesErr != "" {
					ui.Text(c, a.t("dev.changes_load_failed")).FontSize(11).TextColor(p.AccentDanger)
				}
				for i := range dirTab.GitChanges {
					a.viewChangeCard(c, dirTab, dirTab.GitChanges[i])
				}
			})
		})
	})
}

func (a *App) viewChangeCard(c *ui.Context, dirTab *Tab, f gitops.ChangeFile) {
	p := a.palette
	if dirTab.DevDiffCollapsed == nil {
		dirTab.DevDiffCollapsed = map[string]bool{}
	}
	if dirTab.DevDiffExpanded == nil {
		dirTab.DevDiffExpanded = map[string]bool{}
	}
	card := ui.Column(c.Key("dev-change-card:"+f.Path)).
		FillWidth().Background(p.BgElevated).Border(1, p.BorderSubtle).Radius(10).Clip()
	card.Children(func() {
		header := ui.Row(c.Key("dev-change-header:"+f.Path)).
			FillWidth().Padding(8, 10, 8, 10).Gap(8).AlignItems(ui.Center)
		header.Children(func() {
			left := ui.Row(c).Grow(1).MinWidth(0).Gap(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			left.Children(func() {
				ent := provider.Entry{
					Name:     filepath.Base(f.Path),
					Path:     filepath.Join(dirTab.Dir, filepath.FromSlash(f.Path)),
					Ext:      strings.ToLower(filepath.Ext(f.Path)),
					HostID:   provider.LocalHostID,
					MimeType: "",
				}
				a.viewFileIcon(c, ent, 14, 64)
				name := filepath.Base(f.Path)
				ui.Text(c, name).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().Shrink(0)
				dir := filepath.Dir(f.Path)
				if dir != "." && dir != "" {
					ui.Text(c, filepath.ToSlash(dir)+"/").FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				} else {
					ui.Box(c).Grow(1).MinWidth(0)
				}
				if f.OldPath != "" && f.OldPath != f.Path {
					ui.Text(c, "← "+f.OldPath).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().MaxWidth(160)
				}
			})
			if left.Clicked() {
				dirTab.DevDiffCollapsed[f.Path] = !dirTab.DevDiffCollapsed[f.Path]
			}
			if f.Added > 0 || !f.Binary {
				ui.Text(c, fmt.Sprintf("+%d", f.Added)).FontSize(11.5).FontWeight(500).TextColor(p.AccentSuccess).Shrink(0)
				ui.Text(c, fmt.Sprintf("-%d", f.Deleted)).FontSize(11.5).FontWeight(500).TextColor(p.AccentDanger).Shrink(0)
			}
			more := ui.Box(c.Key("dev-change-more:"+f.Path)).Size(22, 22).Radius(5).Shrink(0).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("dev.changes_more"))
			if more.Hovered() {
				more.Background(p.BgHover)
			}
			more.Children(func() {
				ui.Icon(c, theme.IconMore).Size(13, 13).TextColor(p.TextMuted)
			})
			more.PopoverMenuButton(func(m *ui.Menu) {
				absPath := filepath.Join(dirTab.Dir, filepath.FromSlash(f.Path))
				canOpen := f.Status != gitops.ChangeDeleted
				if m.Item(a.t("dev.changes_menu_open")).Disabled(!canOpen).Chosen() {
					if ent, ok := a.statEntryForPreview(provider.LocalHostID, absPath); ok {
						a.openFileInNewPreviewTab(ent)
					}
				}
				if m.Item(a.t("dev.changes_menu_copy")).Chosen() {
					c.WriteClipboard(absPath)
					a.statusNote = a.t("note.copied_path")
				}
				edMode := a.GitQuickOpenApp()
				if m.Item(a.tf("dev.changes_menu_editor", fileops.EditorDisplayName(edMode))).Disabled(edMode == config.GitQuickOpenOff || !canOpen).Chosen() {
					a.openPathInConfiguredEditor(absPath)
				}
			}, a.featureMenuButtonOptions())
		})
		if dirTab.DevDiffCollapsed[f.Path] {
			return
		}
		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
		body := ui.Column(c.Key("dev-change-body:" + f.Path)).FillWidth()
		body.Children(func() {
			if f.Binary {
				ui.Box(c).FillWidth().Padding(10, 10, 10, 10).Children(func() {
					ui.Text(c, a.t("dev.changes_binary")).FontSize(11.5).TextColor(p.TextMuted)
				})
				return
			}
			expanded := dirTab.DevDiffExpanded[f.Path]
			if len(f.Hunks) == 0 {
				ui.Box(c).FillWidth().Padding(10, 10, 10, 10).Children(func() {
					ui.Text(c, a.t("dev.changes_no_diff")).FontSize(11.5).TextColor(p.TextMuted)
				})
			}
			for hi, h := range f.Hunks {
				if h.BeforeGap > 0 && !expanded {
					a.viewDevDiffGapRow(c, dirTab, f, h.BeforeGap, fmt.Sprintf("h%d", hi))
				}
				for _, line := range h.Lines {
					a.viewDevDiffLine(c, line)
				}
			}
			if f.TrailingGap > 0 && !expanded {
				a.viewDevDiffGapRow(c, dirTab, f, f.TrailingGap, "tail")
			}
			if f.Truncated {
				ui.Box(c).FillWidth().Padding(6, 10, 6, 10).Background(p.BgHover).Children(func() {
					ui.Text(c, a.t("dev.changes_truncated")).FontSize(11).TextColor(p.TextMuted)
				})
			}
		})
	})
}

func (a *App) viewDevDiffGapRow(c *ui.Context, dirTab *Tab, f gitops.ChangeFile, count int, gapKey string) {
	p := a.palette
	row := ui.Row(c.Key(fmt.Sprintf("dev-diff-gap:%s:%s", f.Path, gapKey))).
		FillWidth().Height(24).PaddingX(10).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Background(p.BgHover.Alpha(0.5))
	row.Children(func() {
		ui.Text(c, a.tf("dev.changes_unchanged_lines", count)).FontSize(11).TextColor(p.TextMuted)
	})
	if row.Clicked() {
		dirTab.DevDiffExpanded[f.Path] = true
		a.refreshTabChangesAsync(dirTab)
	}
}

func (a *App) viewDevDiffLine(c *ui.Context, line gitops.DiffLine) {
	p := a.palette
	bg := ui.Color{}
	fg := p.TextPrimary
	numCol := p.TextMuted
	switch line.Kind {
	case gitops.DiffAdd:
		bg = p.AccentSuccess.Alpha(0.14)
		fg = p.TextPrimary
	case gitops.DiffDel:
		bg = p.AccentDanger.Alpha(0.14)
		fg = p.TextPrimary
	}
	row := ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Padding(1, 8, 1, 8).Background(bg)
	row.Children(func() {
		oldNo := ""
		newNo := ""
		switch line.Kind {
		case gitops.DiffAdd:
			newNo = fmt.Sprintf("%d", line.NewNo)
		case gitops.DiffDel:
			oldNo = fmt.Sprintf("%d", line.OldNo)
		default:
			if line.OldNo > 0 {
				oldNo = fmt.Sprintf("%d", line.OldNo)
			}
			if line.NewNo > 0 {
				newNo = fmt.Sprintf("%d", line.NewNo)
			}
		}
		ui.Text(c, oldNo).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(numCol).Width(34).TextAlign(ui.End).Shrink(0)
		ui.Text(c, newNo).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(numCol).Width(34).TextAlign(ui.End).Shrink(0)
		text := strings.ReplaceAll(line.Text, "\t", "    ")
		if text == "" {
			text = " "
		}
		ui.Text(c, text).Font("DejaVu Sans Mono").FontSize(12).TextColor(fg).Grow(1).MinWidth(0)
	})
}

func (a *App) openPathInConfiguredEditor(path string) {
	if path == "" {
		return
	}
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff {
		return
	}
	var err error
	if a.openDirInEditorFn != nil {
		err = a.openDirInEditorFn(path, mode)
	} else {
		err = fileops.OpenDirInEditor(path, mode)
	}
	if err != nil {
		a.statusNote = a.t("note.git_open_failed")
	}
}

// scheduleDevModeWatcherRefresh debounces fsnotify changes for visible Changes tabs.
func (a *App) scheduleDevModeWatcherRefresh() {
	need := false
	for _, t := range a.visibleDirTabs() {
		if t != nil && a.isGitProjectMode(t) && dirTabHasVisibleChangesTab(t) {
			need = true
			break
		}
	}
	if !need {
		return
	}
	if a.devChangesTimer != nil {
		a.devChangesTimer.Stop()
	}
	a.devChangesTimer = time.AfterFunc(300*time.Millisecond, func() {
		if a.win != nil {
			a.win.Update(func() {
				a.refreshVisibleDevChanges()
			})
			return
		}
		a.refreshVisibleDevChanges()
	})
}

func (a *App) refreshVisibleDevChanges() {
	for _, t := range a.visibleDirTabs() {
		if t != nil && a.isGitProjectMode(t) && dirTabHasVisibleChangesTab(t) {
			a.refreshTabChangesAsync(t)
		}
	}
}

func (a *App) refreshDevTabsOnFocus() {
	for _, t := range a.visibleDirTabs() {
		if t == nil || !a.isGitProjectMode(t) {
			continue
		}
		a.refreshTabGitStatusAsync(t)
		a.refreshTabChangesAsync(t)
		a.refreshTabPRAsync(t, false)
	}
}

func (a *App) refreshDevTabsAfterSave(hostID provider.HostID, path string) {
	if hostID != provider.LocalHostID || path == "" {
		return
	}
	for _, t := range a.visibleDirTabs() {
		if t == nil || !a.isGitProjectMode(t) || t.Dir == "" {
			continue
		}
		if !pathWithinDir(t.Dir, path) {
			continue
		}
		a.refreshTabGitStatusAsync(t)
		a.refreshTabChangesAsync(t)
	}
}

func pathWithinDir(dir, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}

func (a *App) refreshActiveDevTabOnFocusChange(t *Tab) {
	if t == nil || !a.isGitProjectMode(t) {
		return
	}
	a.refreshTabGitStatusAsync(t)
	a.refreshTabChangesAsync(t)
	a.refreshTabPRAsync(t, false)
}

func (a *App) recordDevModeFolderClick(t *Tab, path string) {
	if t == nil {
		return
	}
	t.devFolderClickPath = path
	t.devFolderClickPrev = t.TreeExpanded[path]
	t.devFolderClickAt = time.Now()
}

func (a *App) restoreDevModeFolderExpansion(t *Tab, path string) {
	if t == nil || path == "" || t.devFolderClickPath != path {
		return
	}
	if time.Since(t.devFolderClickAt) > 800*time.Millisecond {
		t.devFolderClickPath = ""
		return
	}
	prev := t.devFolderClickPrev
	t.devFolderClickPath = ""
	if t.TreeExpanded[path] != prev {
		a.toggleTreeDir(t, path)
	}
}

func (a *App) openFolderPreviewTab(t *Tab, ent provider.Entry) {
	if t == nil || ent.Path == "" {
		return
	}
	a.ensureTabPreviewTree(t)
	// Reuse an existing preview tab for this folder anywhere in the preview tree.
	var foundPane *PreviewPane
	var foundIdx int
	t.PreviewRoot.walkPanes(func(pane *PreviewPane) {
		if foundPane != nil {
			return
		}
		for i, pt := range pane.Tabs {
			if pt != nil && pt.HostID == ent.HostID && pt.Path == cleanPathForHost(ent.HostID, ent.Path) {
				foundPane, foundIdx = pane, i
				return
			}
		}
	})
	if foundPane != nil {
		foundPane.Tabs[foundIdx].Pinned = true
		foundPane.ActiveIdx = foundIdx
		t.ActivePreviewPaneID = foundPane.ID
		t.ShowPreview = true
		if t == a.curTab() {
			a.showPreview = true
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	a.openEntriesInPreviewPane(t, pane.ID, []provider.Entry{ent}, true, -1)
}
