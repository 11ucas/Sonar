package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type sidebarGlobalFavorite struct {
	Host  provider.HostInfo
	Item  favoriteItem
	Index int
	Total int
}

func (a *App) sidebarRemoteFavoriteEntries() []sidebarGlobalFavorite {
	hosts := a.remoteSidebarHosts()
	var out []sidebarGlobalFavorite
	for _, host := range hosts {
		a.maybeProbeSSHDefaults(host.ID)
		items, _ := a.favoritesForSidebarHost(host.ID)
		for idx, item := range items {
			out = append(out, sidebarGlobalFavorite{
				Host:  host,
				Item:  item,
				Index: idx,
				Total: len(items),
			})
		}
	}
	return out
}

func (a *App) sidebarFavoriteDropTargets(t *Tab, payload DragPayload) (provider.HostID, []string) {
	if payload.HostID == provider.LocalHostID {
		return provider.LocalHostID, a.payloadLocalDirs(payload)
	}
	if payload.HostID == "" || !a.supportsEditableRemoteFavorites(payload.HostID) {
		return "", nil
	}
	if t != nil && t.HostID == payload.HostID {
		if dirs := a.payloadFavoriteDirsForHost(t, payload); len(dirs) > 0 {
			return payload.HostID, dirs
		}
	}
	if len(payload.Paths) == 1 && payload.IsDir {
		if clean := a.cleanFavoritePathForHost(payload.HostID, payload.Paths[0]); clean != "" {
			return payload.HostID, []string{clean}
		}
	}
	return "", nil
}

func (a *App) viewSidebarRemoteFavoriteRow(c *ui.Context, t *Tab, entry sidebarGlobalFavorite) {
	p := a.palette
	host := entry.Host
	hostID := host.ID
	favItem := entry.Item
	label := a.favoriteDisplayLabelForHost(hostID, favItem)
	active := t != nil && t.HostID == hostID && t.CategoryID == "" && !t.workspaceView() && !t.workspaceCtxValid() &&
		samePathForHost(hostID, t.Dir, favItem.Path)
	row := ui.Row(c.Key("sidebar:fav:" + string(hostID) + ":" + favItem.Path)).
		FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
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
	hostName := a.hostDisplayName(host)
	row.Children(func() {
		iconWrap := ui.Box(c).Size(18, 18).AlignItems(ui.Center).Justify(ui.Center)
		iconWrap.Children(func() {
			ui.Icon(c, favItem.Icon).Size(15, 15).TextColor(favoriteIconColorForKind(p, favItem.Kind))
			tip := a.tf("sidebar.favorite_remote_tip", hostName)
			marker := ui.Box(c).Absolute().Right(-1).Bottom(-1).Size(10, 10).Radius(99).
				Background(p.BgSidebar).AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleText).Label(tip)
			a.glassTooltip(c, marker, tip)
			marker.Children(func() {
				ui.Icon(c, theme.IconDevice).Size(8, 8).TextColor(p.IconCyan)
			})
		})
		badge := a.favoriteHomeBadgeForHost(hostID, favItem)
		if badge != "" {
			ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().Shrink(0)
				ui.Box(c).Padding(1, 7).Radius(99).Background(p.TechBlueBg).MinWidth(0).Shrink(1).Children(func() {
					ui.Text(c, badge).FontSize(11).FontWeight(500).TextColor(p.TechBlueText).SingleLine().TruncateMiddle()
				})
			})
		} else {
			ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}
	})
	row.Drag(SidebarDragPayload{
		Kind:   SidebarDragFavorite,
		HostID: hostID,
		Path:   favItem.Path,
		Name:   label,
	})
	if _, over := ui.DragOver[DragPayload](row); over {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok {
		a.handleDropToDir(payload, hostID, favItem.Path)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildFavoriteContextMenu(m, favItem, hostID, entry.Index, entry.Total)
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.navigateSidebarLocation(t, hostID, favItem.Path)
	}
}
