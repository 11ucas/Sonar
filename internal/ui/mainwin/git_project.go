package mainwin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/gitops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

var (
	gitBranchColorMain  = ui.Hex("#2563EB") // Tech blue
	gitBranchColorOther = ui.Hex("#16A34A") // Green
	gitBranchColorDirty = ui.Hex("#D97706") // Warning yellow/amber with high white-text contrast
	gitBranchTextColor  = ui.Hex("#FFFFFF")
)

func (a *App) isGitProjectMode(t *Tab) bool {
	return t != nil &&
		t.CategoryID == "" &&
		t.HostID == provider.LocalHostID &&
		t.IsGitRepo &&
		a.GitAutoTree()
}

func (a *App) syncGitProjectState(t *Tab) {
	if t == nil {
		return
	}
	if a.isGitProjectMode(t) {
		if !t.GitProjectActive {
			t.gitSavedViewMode = t.ViewMode
			t.gitSavedShowHidden = t.ShowHidden
			t.gitSavedHiddenOver = t.ShowHiddenOverridden
			t.gitSavedShowPreview = t.ShowPreview
			t.gitSavedStateValid = true
			t.GitProjectActive = true
		}
		t.ViewMode = ViewTree
		t.ShowHidden = true
		t.ShowPreview = true
		if t == a.curTab() {
			a.showPreview = true
		}
		a.refreshTabGitStatusAsync(t)
		return
	}

	if t.GitProjectActive {
		t.GitProjectActive = false
		t.GitWorktreeMenuOpen = false
		t.GitBranchMenuOpen = false
		t.GitStatus = gitops.RepoStatus{}
		t.GitStatusDir = ""
		t.GitStatusLoading = false
		if t.gitSavedStateValid {
			t.ShowHidden = t.gitSavedShowHidden
			t.ShowHiddenOverridden = t.gitSavedHiddenOver
			t.ShowPreview = t.gitSavedShowPreview
			t.ViewMode = a.resolveViewModeForContext(t, t.gitSavedViewMode)
			t.gitSavedStateValid = false
			if t == a.curTab() {
				a.showPreview = t.ShowPreview
			}
		}
	}
}

func (a *App) refreshTabGitStatusAsync(t *Tab) {
	if t == nil || !a.isGitProjectMode(t) || t.Dir == "" {
		return
	}
	if t.GitStatusDir != t.Dir {
		t.GitStatus = gitops.RepoStatus{}
	}
	t.GitStatusGen++
	gen := t.GitStatusGen
	dir := t.Dir
	t.GitStatusLoading = true
	t.GitStatusDir = dir

	apply := func(st gitops.RepoStatus, err error) {
		if t.GitStatusGen != gen || t.Dir != dir || !a.isGitProjectMode(t) {
			return
		}
		t.GitStatusLoading = false
		if err == nil && st.IsRepo {
			t.GitStatus = st
		}
	}

	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		st, err := gitops.Inspect(ctx, dir)
		apply(st, err)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		st, err := gitops.Inspect(ctx, dir)
		if a.win != nil {
			a.win.Update(func() {
				apply(st, err)
			})
		}
	}()
}

func (a *App) runGitActionAsync(t *Tab, dir string, fn func(context.Context) error, onSuccess func()) {
	if t == nil || dir == "" {
		return
	}
	apply := func(err error) {
		if err != nil {
			a.statusNote = err.Error()
			return
		}
		if onSuccess != nil {
			onSuccess()
		}
		a.refreshTabGitStatusAsync(t)
		a.reloadVisibleTabs()
	}

	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		apply(fn(ctx))
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := fn(ctx)
		if a.win != nil {
			a.win.Update(func() {
				apply(err)
			})
		}
	}()
}

func (a *App) gitSwitchWorktree(t *Tab, targetPath string) {
	if t == nil || targetPath == "" {
		return
	}
	t.GitWorktreeMenuOpen = false
	if filepath.Clean(targetPath) == filepath.Clean(t.Dir) {
		return
	}
	a.focusPaneForTab(t)
	a.navigateTo(t, t.HostID, targetPath, "")
}

func (a *App) gitCreateWorktree(t *Tab, name, baseRef string) {
	if t == nil || t.Dir == "" {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "wt-" + time.Now().Format("0102-150405")
	}
	t.GitWorktreeMenuOpen = false
	dir := t.Dir

	apply := func(createdPath string, err error) {
		if err != nil {
			a.statusNote = err.Error()
			return
		}
		a.focusPaneForTab(t)
		a.navigateTo(t, t.HostID, createdPath, "")
	}

	if a.win == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p, err := gitops.CreateWorktree(ctx, dir, name, baseRef)
		apply(p, err)
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		p, err := gitops.CreateWorktree(ctx, dir, name, baseRef)
		if a.win != nil {
			a.win.Update(func() {
				apply(p, err)
			})
		}
	}()
}

func (a *App) gitCheckoutBranch(t *Tab, b gitops.Branch) {
	if t == nil || t.Dir == "" || b.IsCurrent {
		if t != nil {
			t.GitBranchMenuOpen = false
		}
		return
	}
	t.GitBranchMenuOpen = false
	dir := t.Dir
	a.runGitActionAsync(t, dir, func(ctx context.Context) error {
		return gitops.CheckoutBranch(ctx, dir, b)
	}, nil)
}

func (a *App) gitCreateBranch(t *Tab, name string) {
	if t == nil || t.Dir == "" {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	t.GitBranchMenuOpen = false
	dir := t.Dir
	a.runGitActionAsync(t, dir, func(ctx context.Context) error {
		return gitops.CreateAndCheckoutBranch(ctx, dir, name)
	}, nil)
}

func (a *App) openGitBranchDeleteConfirm(t *Tab, b gitops.Branch) {
	if t == nil || t.Dir == "" || b.IsRemote || b.IsCurrent {
		return
	}
	dir := t.Dir
	a.confirmThen(&confirmRequest{
		title:       a.t("git.branch_delete_title"),
		message:     a.tf("git.branch_delete_body", b.Name),
		action:      a.t("git.branch_delete_confirm"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		a.runGitActionAsync(t, dir, func(ctx context.Context) error {
			return gitops.DeleteLocalBranch(ctx, dir, b.Name, false)
		}, nil)
	})
}

func (a *App) viewGitProjectHeaderRight(c *ui.Context, pane *DirPane, t *Tab, searchTip string, searchAllowed, searchOpen, searchMorphActive bool) {
	p := a.palette
	prefs := c.Preferences()

	// 1. Worktree Pill
	wtName := t.GitStatus.CurrentWorktreeName
	if wtName == "" {
		wtName = "main"
	}
	wtBtn := ui.Row(c.Key(fmt.Sprintf("git-worktree-pill:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Gap(5).Radius(99).
		AlignItems(ui.Center)
	if !searchOpen {
		wtBtn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("git.worktree_tip"))
		a.glassTooltip(c, wtBtn, a.t("git.worktree_tip"))
	}
	wtState := topbarControlDefault
	if t.GitWorktreeMenuOpen {
		wtState = topbarControlNeutralActive
	}
	wtBtn = a.styleTopbarGlassSurface(c, wtBtn,
		topbarControlStyleFor(p, prefs, wtState).surface,
		topbarControlGlassMaterialFor(p, wtState, !searchOpen),
		true,
	)
	wtBtn.Children(func() {
		ui.Icon(c, theme.IconWorktree).Size(13, 13).Shrink(0).TextColor(p.AccentInfo)
		ui.Text(c, wtName).FontSize(12).FontWeight(600).TextColor(p.TextPrimary).SingleLine().MaxWidth(140).TruncateMiddle()
	})
	if !searchOpen && wtBtn.Clicked() {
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
	a.viewGitWorktreePopover(c, wtBtn, t)

	// 2. Branch Pill
	branchName := t.GitStatus.CurrentBranch
	if branchName == "" {
		branchName = "..."
	}
	branchBtn := ui.Row(c.Key(fmt.Sprintf("git-branch-pill:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).PaddingX(10).Gap(5).Radius(99).
		AlignItems(ui.Center)
	if !searchOpen {
		branchBtn.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("git.branch_tip"))
		a.glassTooltip(c, branchBtn, a.t("git.branch_tip"))
	}
	iconFg := gitBranchTextColor
	labelFg := gitBranchTextColor
	if !t.GitStatus.IsRepo {
		// Detection not finished yet: use default topbar button style instead of flashing green.
		brState := topbarControlDefault
		if t.GitBranchMenuOpen {
			brState = topbarControlNeutralActive
		}
		branchBtn = a.styleTopbarGlassSurface(c, branchBtn,
			topbarControlStyleFor(p, prefs, brState).surface,
			topbarControlGlassMaterialFor(p, brState, !searchOpen),
			true,
		)
		iconFg = p.TextSecondary
		labelFg = p.TextPrimary
	} else {
		branchBg := gitBranchColorOther
		if t.GitStatus.Dirty {
			branchBg = gitBranchColorDirty
		} else if t.GitStatus.IsMainBranch {
			branchBg = gitBranchColorMain
		}
		if !searchOpen && t.GitBranchMenuOpen {
			branchBg = branchBg.Alpha(0.88)
		} else if !searchOpen && branchBtn.Hovered() {
			branchBg = branchBg.Alpha(0.90)
		}
		branchBtn.Background(branchBg)
	}
	branchBtn.Children(func() {
		ui.Icon(c, theme.IconGitBranch).Size(13, 13).Shrink(0).TextColor(iconFg)
		ui.Text(c, branchName).FontSize(12).FontWeight(600).TextColor(labelFg).SingleLine().MaxWidth(150).TruncateMiddle()
		ui.Icon(c, theme.IconChevronDown).Size(11, 11).Shrink(0).TextColor(iconFg.Alpha(0.85))
	})
	if !searchOpen && branchBtn.Clicked() {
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
	a.viewGitBranchPopover(c, branchBtn, t)

	// 3. ButtonGroup: New File, New Folder, Search, More (...)
	actions := ui.Row(c.Key(fmt.Sprintf("feature-actions:%d", pane.ID))).
		Shrink(0).Height(topbarControlSize).Padding(dirPaneFeatureGroupPad).Radius(99).
		AlignItems(ui.Center).Gap(0)
	actions = a.styleTopbarGlassSurface(c, actions,
		topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
		topbarControlGlassMaterialFor(p, topbarControlDefault, !searchOpen),
		true,
	)
	actions.Children(func() {
		newFileBtn := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-new-file:%d", pane.ID), theme.IconFilePlus, a.t("menu.new_file"), false, searchOpen)
		if !searchOpen && newFileBtn.Clicked() {
			a.markWindowInteracted()
			a.focusPaneForTab(t)
			a.openNewFileDialog(t)
		}

		newFolderBtn := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-new-folder:%d", pane.ID), theme.IconFolderPlus, a.t("menu.new_folder"), false, searchOpen)
		if !searchOpen && newFolderBtn.Clicked() {
			a.markWindowInteracted()
			a.focusPaneForTab(t)
			a.openNewFolderDialog(t)
		}

		if searchAllowed {
			search := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-search:%d", pane.ID), theme.IconSearch, searchTip, false, searchMorphActive)
			if !searchMorphActive && search.Clicked() {
				a.focusPaneForTab(t)
				a.openDirectorySearch(t)
			}
		}

		more := a.featureGroupIconButtonHidden(c, fmt.Sprintf("feature-more:%d", pane.ID), theme.IconMore, a.t("pane.more_actions"), false, searchOpen)
		if !searchOpen {
			more.PopoverMenuButton(func(m *ui.Menu) {
				a.buildFeatureMoreMenu(c, m, pane, t)
			}, a.featureMenuButtonOptions())
		}
	})
}


func (a *App) viewGitWorktreePopover(c *ui.Context, anchor ui.Element, t *Tab) {
	p := a.palette
	ui.PopoverBase(c, anchor, &t.GitWorktreeMenuOpen, func(panel ui.Element) {
		panel.MinWidth(340).MaxWidth(400).Margin(4, 0, 0, 0).Padding(8).Radius(10).Transition(dropdownTransition)
		a.styleGlassPanel(panel)

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			// Search / Create input
			searchBox := ui.Row(c).FillWidth().Height(32).PaddingX(8).Gap(6).AlignItems(ui.Center).
				Radius(7).Background(p.BgInput).Border(1, p.BorderDefault)
			searchBox.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).Shrink(0).TextColor(p.TextMuted)
				inp := a.styledTextInput(c, &t.GitWorktreeQuery).
					Placeholder(a.t("git.worktree_search_hint")).
					Label(a.t("git.worktree_search_hint")).
					FontSize(12.5).
					Bind(&t.gitWorktreeInput)
				if t.gitWorktreeFocusReq {
					inp.Focus(ui.FocusOptions{PreventScroll: true})
					t.gitWorktreeFocusReq = false
				}
			})

			query := strings.TrimSpace(t.GitWorktreeQuery)

			// Create actions
			baseDefault := t.GitStatus.DefaultBranch
			if baseDefault == "" {
				baseDefault = "HEAD"
			}
			createDefaultRow := a.viewGitPopoverActionRow(c, "wt-create-default", a.tf("git.worktree_create_based", baseDefault))
			if createDefaultRow.Clicked() {
				a.gitCreateWorktree(t, query, baseDefault)
			}

			if cur := t.GitStatus.CurrentBranch; cur != "" && cur != baseDefault {
				createCurRow := a.viewGitPopoverActionRow(c, "wt-create-current", a.tf("git.worktree_create_based", cur))
				if createCurRow.Clicked() {
					a.gitCreateWorktree(t, query, cur)
				}
			}

			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			// Existing worktrees list
			qLower := strings.ToLower(query)
			var filtered []gitops.Worktree
			for _, wt := range t.GitStatus.Worktrees {
				if qLower == "" ||
					strings.Contains(strings.ToLower(wt.Display), qLower) ||
					strings.Contains(strings.ToLower(wt.Branch), qLower) ||
					strings.Contains(strings.ToLower(wt.Path), qLower) {
					filtered = append(filtered, wt)
				}
			}

			scroll := ui.Scroll(c.Key("wt-scroll")).FillWidth().MaxHeight(260)
			scroll.Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					if len(filtered) == 0 {
						ui.Box(c).FillWidth().Padding(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, a.t("git.worktree_empty")).FontSize(12).TextColor(p.TextMuted)
						})
						return
					}
					for _, wt := range filtered {
						w := wt
						row := ui.Row(c.Key("wt-row:"+w.Path)).FillWidth().Padding(6, 8).Gap(8).
							AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
						targetBg := transparentOf(p.BgHover)
						if w.IsCurrent {
							targetBg = popupSelectedBackground(p)
						} else if row.Hovered() {
							targetBg = popupHoverBackground(p)
						}
						if bg := row.AnimateColor("bg", targetBg, hoverColorAnim); bg.A > 0 {
							row.Background(bg)
						}
						row.Children(func() {
							ui.Box(c).Width(14).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
								if w.IsCurrent {
									ui.Text(c, "✓").FontSize(12).FontWeight(600).TextColor(p.AccentInfo)
								}
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								title := w.Display
								if w.IsMain {
									title = a.t("git.worktree_main_label")
								}
								weight := 500
								if w.IsCurrent {
									weight = 600
								}
								ui.Text(c, title).FontSize(12.5).FontWeight(weight).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
								sub := fmt.Sprintf("%s • %s • %s", w.Branch, w.Head, compactHomePath(w.Path))
								ui.Text(c, sub).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
							})
						})
						if row.Clicked() {
							a.gitSwitchWorktree(t, w.Path)
						}
					}
				})
			})
		})
	})
}

func (a *App) viewGitBranchPopover(c *ui.Context, anchor ui.Element, t *Tab) {
	p := a.palette
	ui.PopoverBase(c, anchor, &t.GitBranchMenuOpen, func(panel ui.Element) {
		panel.MinWidth(360).MaxWidth(420).Margin(4, 0, 0, 0).Padding(8).Radius(10).Transition(dropdownTransition)
		a.styleGlassPanel(panel)

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			// Search / Create input
			var submitted bool
			searchBox := ui.Row(c).FillWidth().Height(32).PaddingX(8).Gap(6).AlignItems(ui.Center).
				Radius(7).Background(p.BgInput).Border(1, p.BorderDefault)
			searchBox.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(13, 13).Shrink(0).TextColor(p.TextMuted)
				inp := a.styledTextInput(c, &t.GitBranchQuery).
					Placeholder(a.t("git.branch_search_hint")).
					Label(a.t("git.branch_search_hint")).
					FontSize(12.5).
					Bind(&t.gitBranchInput)
				if t.gitBranchFocusReq {
					inp.Focus(ui.FocusOptions{PreventScroll: true})
					t.gitBranchFocusReq = false
				}
				submitted = inp.Submitted()
			})

			query := strings.TrimSpace(t.GitBranchQuery)
			qLower := strings.ToLower(query)

			exactLocal := false
			var localFiltered, remoteFiltered []gitops.Branch
			for _, b := range t.GitStatus.LocalBranches {
				if b.Name == query {
					exactLocal = true
				}
				if qLower == "" ||
					strings.Contains(strings.ToLower(b.Name), qLower) ||
					strings.Contains(strings.ToLower(b.Author), qLower) ||
					strings.Contains(strings.ToLower(b.Subject), qLower) {
					localFiltered = append(localFiltered, b)
				}
			}
			for _, b := range t.GitStatus.RemoteBranches {
				if qLower == "" ||
					strings.Contains(strings.ToLower(b.Name), qLower) ||
					strings.Contains(strings.ToLower(b.Author), qLower) ||
					strings.Contains(strings.ToLower(b.Subject), qLower) {
					remoteFiltered = append(remoteFiltered, b)
				}
			}

			if query != "" && !exactLocal {
				createRow := a.viewGitPopoverActionRow(c, "branch-create", a.tf("git.branch_create", query))
				if createRow.Clicked() || submitted {
					a.gitCreateBranch(t, query)
					return
				}
			}

			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			scroll := ui.Scroll(c.Key("branch-scroll")).FillWidth().MaxHeight(320)
			scroll.Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					if len(localFiltered) == 0 && len(remoteFiltered) == 0 {
						ui.Box(c).FillWidth().Padding(10).AlignItems(ui.Center).Children(func() {
							ui.Text(c, a.t("git.branch_empty")).FontSize(12).TextColor(p.TextMuted)
						})
						return
					}

					if len(localFiltered) > 0 {
						ui.Text(c, a.t("git.branch_local")).FontSize(11).FontWeight(600).TextColor(p.TextMuted).Padding(2, 6)
						for _, b := range localFiltered {
							a.viewGitBranchRow(c, t, b)
						}
					}

					if len(remoteFiltered) > 0 {
						if len(localFiltered) > 0 {
							ui.Box(c).FillWidth().Height(1).Margin(2, 0).Background(p.BorderSubtle)
						}
						ui.Text(c, a.t("git.branch_remote")).FontSize(11).FontWeight(600).TextColor(p.TextMuted).Padding(2, 6)
						for _, b := range remoteFiltered {
							a.viewGitBranchRow(c, t, b)
						}
					}
				})
			})
		})
	})
}

func (a *App) viewGitBranchRow(c *ui.Context, t *Tab, b gitops.Branch) {
	p := a.palette
	prefix := "local"
	if b.IsRemote {
		prefix = "remote"
	}
	row := ui.Row(c.Key("branch-row:"+prefix+":"+b.Name)).FillWidth().Padding(5, 8).Gap(6).
		AlignItems(ui.Center).Radius(6)
	targetBg := transparentOf(p.BgHover)
	if b.IsCurrent {
		targetBg = popupSelectedBackground(p)
	} else if row.Hovered() {
		targetBg = popupHoverBackground(p)
	}
	if bg := row.AnimateColor("bg", targetBg, hoverColorAnim); bg.A > 0 {
		row.Background(bg)
	}

	var deleteClicked bool
	var itemClicked bool
	row.Children(func() {
		item := ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		item.Children(func() {
			ui.Box(c).Width(14).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				if b.IsCurrent {
					ui.Text(c, "✓").FontSize(12).FontWeight(600).TextColor(p.AccentInfo)
				} else {
					ui.Icon(c, theme.IconGitBranch).Size(12, 12).TextColor(p.TextMuted)
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				weight := 500
				if b.IsCurrent {
					weight = 600
				}
				ui.Text(c, b.Name).FontSize(12.5).FontWeight(weight).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				meta := a.formatBranchMeta(b)
				if meta != "" {
					ui.Text(c, meta).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				}
			})
		})
		itemClicked = item.Clicked()

		if !b.IsRemote && !b.IsCurrent && row.Hovered() {
			delBtn := ui.Box(c.Key("branch-del:"+b.Name)).Size(24, 24).Radius(5).Shrink(0).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(a.t("git.branch_delete_tip"))
			a.glassTooltip(c, delBtn, a.t("git.branch_delete_tip"))
			iconCol := p.TextMuted
			if delBtn.Hovered() {
				delBtn.Background(p.AccentDanger.Alpha(0.15))
				iconCol = p.AccentDanger
			}
			delBtn.Children(func() {
				ui.Icon(c, theme.IconTrash).Size(12, 12).TextColor(iconCol)
			})
			deleteClicked = delBtn.Clicked()
		}
	})

	if deleteClicked {
		a.openGitBranchDeleteConfirm(t, b)
		return
	}
	if itemClicked {
		a.gitCheckoutBranch(t, b)
	}
}

func (a *App) viewGitPopoverActionRow(c *ui.Context, key, label string) ui.Element {
	p := a.palette
	row := ui.Row(c.Key(key)).FillWidth().Padding(6, 8).Gap(8).AlignItems(ui.Center).
		Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	if row.Hovered() {
		targetBg = popupHoverBackground(p)
	}
	if bg := row.AnimateColor("bg", targetBg, hoverColorAnim); bg.A > 0 {
		row.Background(bg)
	}
	row.Children(func() {
		ui.Icon(c, theme.IconPlus).Size(13, 13).Shrink(0).TextColor(p.AccentInfo)
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
	})
	return row
}

func (a *App) formatBranchMeta(b gitops.Branch) string {
	var parts []string
	if b.Author != "" {
		parts = append(parts, b.Author)
	}
	if !b.CommitTime.IsZero() {
		parts = append(parts, a.formatRelativeGitTime(b.CommitTime))
	}
	if b.Subject != "" {
		parts = append(parts, b.Subject)
	}
	return strings.Join(parts, " • ")
}

func (a *App) formatRelativeGitTime(t time.Time) string {
	d := time.Since(t)
	if d < time.Minute {
		return a.t("git.time_just_now")
	}
	if d < time.Hour {
		return a.tf("git.time_minutes", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return a.tf("git.time_hours", int(d.Hours()))
	}
	return a.tf("git.time_days", int(d.Hours()/24))
}

func compactHomePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if p == home {
			return "~"
		}
		if strings.HasPrefix(p, home+string(filepath.Separator)) {
			return "~" + p[len(home):]
		}
	}
	return p
}
