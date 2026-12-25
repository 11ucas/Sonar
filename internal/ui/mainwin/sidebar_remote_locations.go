package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) remoteSidebarHosts() []provider.HostInfo {
	if a.eng == nil || a.eng.Registry == nil {
		return nil
	}
	hosts := a.eng.Registry.Hosts()
	out := make([]provider.HostInfo, 0, len(hosts))
	for _, host := range hosts {
		if host.ID == provider.LocalHostID {
			continue
		}
		out = append(out, host)
	}
	return out
}

func (a *App) isSidebarRemoteExpanded(hostID provider.HostID) bool {
	return a.sidebarRemoteExpanded != nil && a.sidebarRemoteExpanded[hostID]
}

func (a *App) setSidebarRemoteExpanded(hostID provider.HostID, expanded bool) {
	if hostID == "" || hostID == provider.LocalHostID {
		return
	}
	if a.sidebarRemoteExpanded == nil {
		a.sidebarRemoteExpanded = make(map[provider.HostID]bool)
	}
	if expanded {
		a.sidebarRemoteExpanded[hostID] = true
		return
	}
	delete(a.sidebarRemoteExpanded, hostID)
}

func (a *App) toggleSidebarRemoteExpanded(hostID provider.HostID) {
	a.setSidebarRemoteExpanded(hostID, !a.isSidebarRemoteExpanded(hostID))
}

// navigateSidebarLocation opens a sidebar destination in the active tab and
// clears any workspace-member breadcrumb context: sidebar locations are real
// folders, while workspace context only survives navigation within a member.
func (a *App) navigateSidebarLocation(t *Tab, hostID provider.HostID, dir string) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	a.clearWorkspaceMemberContext(t)
	a.navigateTo(t, hostID, dir, "")
}

func (a *App) openSidebarRemoteLocation(t *Tab, hostID provider.HostID, dir string) {
	if t == nil || hostID == "" || hostID == provider.LocalHostID {
		return
	}
	if dir == "" {
		dir = a.hostHomeDir(hostID)
	}
	a.navigateSidebarLocation(t, hostID, dir)
}

func (a *App) reconnectSidebarRemoteHost(host provider.HostInfo) {
	t := a.curTab()
	if t == nil {
		return
	}
	dir := a.hostHomeDir(host.ID)
	if t.HostID == host.ID && t.CategoryID == "" && t.Dir != "" && !t.workspaceCtxValid() {
		dir = t.Dir
	}
	a.openSidebarRemoteLocation(t, host.ID, dir)
}

func (a *App) viewSidebarRemoteLocations(c *ui.Context, t *Tab) {
	p := a.palette
	hosts := a.remoteSidebarHosts()
	ui.Box(c).FillWidth().Height(1).Margin(4, 6).Background(p.BorderSubtle)
	for _, host := range hosts {
		a.viewSidebarRemoteHostRow(c, t, host)
	}
	a.viewSidebarAddRemoteDeviceRow(c)
}

func (a *App) viewSidebarRemoteHostRow(c *ui.Context, t *Tab, host provider.HostInfo) {
	p := a.palette
	hostID := host.ID
	name := a.hostDisplayName(host)
	homeDir := cleanPathForHost(hostID, a.hostHomeDir(hostID))
	expanded := a.isSidebarRemoteExpanded(hostID)
	active := t != nil && t.HostID == hostID && t.CategoryID == "" && !t.workspaceView() && !t.workspaceCtxValid()

	row := ui.Row(c.Key("sidebar:remote:" + string(hostID))).FillWidth().Height(30).PaddingX(4).Gap(4).
		AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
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

	statusLabel := a.t("settings.devices_offline")
	dotColor := p.TextMuted
	if host.Online {
		statusLabel = a.t("device.online")
		dotColor = p.AccentSuccess
	}
	expandTip := a.tf("sidebar.remote_expand_tip", name)
	var toggled bool
	row.Children(func() {
		chev := ui.Box(c.Key("sidebar:remote-expand:"+string(hostID))).Size(18, 18).Radius(4).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(expandTip)
		a.glassTooltip(c, chev, expandTip)
		if chev.Hovered() {
			chev.Background(p.BgHover)
		}
		chevIcon := theme.IconChevronRight
		if expanded {
			chevIcon = theme.IconChevronDown
		}
		chev.Children(func() {
			ui.Icon(c, chevIcon).Size(11, 11).TextColor(p.TextMuted)
		})
		if chev.Clicked() {
			toggled = true
			a.toggleSidebarRemoteExpanded(hostID)
		}

		ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
		ui.Text(c, name).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if host.Kind == "daemon" {
			a.viewConnectionPathBadge(c, host.Path)
		}
		a.viewDeviceKindBadge(c, host.Kind, host.Badge)
		dot := ui.Box(c).Size(6, 6).Radius(99).Background(dotColor).Role(ui.RoleText).Label(statusLabel)
		a.glassTooltip(c, dot, statusLabel)
	})

	ent := provider.Entry{HostID: hostID, Path: homeDir, Name: name, IsDir: true}
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildSidebarRemoteHostContextMenu(m, host, homeDir, ent)
	}, a.contextMenuOptions())
	if !toggled && row.Clicked() {
		a.openSidebarRemoteLocation(t, hostID, homeDir)
	}

	if expanded {
		a.viewSidebarRemoteFavorites(c, t, host)
	}
}

func (a *App) buildSidebarRemoteHostContextMenu(m *ui.Menu, host provider.HostInfo, homeDir string, ent provider.Entry) {
	name := a.hostDisplayName(host)
	if m.Item(a.t("menu.open_new_tab")).Chosen() {
		a.openInNewTab(ent)
	}
	a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(host.ID, homeDir))
	canSplit := a.dirPaneCount() < maxDirPanes
	if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, ent, SplitHorizontal)
	}
	if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, ent, SplitVertical)
	}
	m.Separator()
	if m.Item(a.t("device.reconnect")).Chosen() {
		a.reconnectSidebarRemoteHost(host)
	}
	if m.Item(a.t("settings.devices_edit")).Chosen() {
		a.openEditHostModal(host.ID)
	}
	m.Separator()
	if m.Item(a.t("device.remove_host")).Danger().Chosen() {
		a.confirmRemoveRemoteHost(host.ID, name)
	}
}

func (a *App) viewSidebarRemoteFavorites(c *ui.Context, t *Tab, host provider.HostInfo) {
	favorites, favoritesLoading := a.favoritesForHost(host.ID)
	if favoritesLoading {
		return
	}
	if len(favorites) == 0 {
		a.viewSidebarRemoteFavoritesEmpty(c, host.ID)
		return
	}
	for idx, fav := range favorites {
		a.viewSidebarRemoteFavoriteRow(c, t, host.ID, fav, idx, len(favorites))
	}
}

func (a *App) viewSidebarRemoteFavoritesEmpty(c *ui.Context, hostID provider.HostID) {
	p := a.palette
	ui.Row(c.Key("sidebar:remote-fav-empty:"+string(hostID))).FillWidth().Padding(0, 8, 0, 28).
		MinHeight(26).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, a.t("sidebar.favorites_empty")).FontSize(11.5).TextColor(p.TextMuted).SingleLine().Grow(1)
		if a.canEditFavoritesForHost(hostID) {
			resetBtn := ui.Box(c.Key("sidebar:remote-fav-reset:"+string(hostID))).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer)
			if resetBtn.Hovered() {
				resetBtn.Background(p.BgHover)
			}
			resetBtn.Children(func() {
				ui.Text(c, a.t("sidebar.favorites_reset")).FontSize(11).FontWeight(500).TextColor(p.AccentInfo)
			})
			if resetBtn.Clicked() {
				a.resetDefaultFavoritesForHost(hostID)
			}
		}
	})
}

func (a *App) viewSidebarRemoteFavoriteRow(c *ui.Context, t *Tab, hostID provider.HostID, fav favoriteItem, idx, total int) {
	p := a.palette
	label := a.favoriteDisplayLabelForHost(hostID, fav)
	active := t != nil && t.HostID == hostID && t.CategoryID == "" && !t.workspaceView() && !t.workspaceCtxValid() &&
		samePathForHost(hostID, t.Dir, fav.Path)
	row := ui.Row(c.Key("sidebar:remote-fav:"+string(hostID)+":"+fav.Path)).
		FillWidth().Height(28).Padding(0, 8, 0, 28).Gap(7).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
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
	row.Children(func() {
		ui.Icon(c, fav.Icon).Size(14, 14).TextColor(favoriteIconColorForKind(p, fav.Kind))
		ui.Text(c, label).FontSize(12.5).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if badge := a.favoriteHomeBadgeForHost(hostID, fav); badge != "" {
			ui.Text(c, badge).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
		}
	})
	row.Drag(SidebarDragPayload{
		Kind:   SidebarDragFavorite,
		HostID: hostID,
		Path:   fav.Path,
		Name:   label,
	})
	if _, over := ui.DragOver[DragPayload](row); over {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok {
		a.handleDropToDir(payload, hostID, fav.Path)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildFavoriteContextMenu(m, fav, hostID, idx, total)
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.navigateSidebarLocation(t, hostID, fav.Path)
	}
}

func (a *App) viewSidebarAddRemoteDeviceRow(c *ui.Context) {
	p := a.palette
	row := ui.Row(c.Key("sidebar:remote-add")).FillWidth().Height(30).PaddingX(8).Gap(8).
		AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	row.Children(func() {
		ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(p.TextSecondary)
		ui.Text(c, a.t("device.add_device")).FontSize(12.5).TextColor(textCol).SingleLine().Grow(1)
	})
	if row.Clicked() {
		a.openAddHostModal()
	}
}
