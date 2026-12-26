package mainwin

import (
	"strings"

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

// navigateSidebarLocation opens a sidebar destination in the active tab and
// clears any workspace-member breadcrumb context: sidebar locations are real
// folders, while workspace context only survives navigation within a member.
func (a *App) navigateSidebarLocation(t *Tab, hostID provider.HostID, dir string) {
	if t == nil {
		return
	}
	a.markWindowInteracted()
	if a.settingsOpen {
		a.CloseSettingsModal()
	}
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

func (a *App) deviceKindLabel(kind, badge string) string {
	switch kind {
	case "local":
		return a.t("device.local_badge")
	case "daemon":
		return a.t("device.connect_badge")
	case "ssh":
		return a.t("device.ssh_badge")
	case "smb":
		return a.t("device.smb_badge")
	case "webdav":
		return a.t("device.webdav_badge")
	case "s3":
		if b := strings.TrimSpace(badge); b != "" {
			return b
		}
		return "S3"
	default:
		if b := strings.TrimSpace(badge); b != "" {
			return b
		}
		return strings.ToUpper(kind)
	}
}

func (a *App) viewSidebarRemoteHostRow(c *ui.Context, t *Tab, host provider.HostInfo) {
	p := a.palette
	hostID := host.ID
	locationID := sidebarRemoteLocationID(hostID)
	name := a.hostDisplayName(host)
	homeDir := cleanPathForHost(hostID, a.hostHomeDir(hostID))
	active := t != nil && t.HostID == hostID && t.CategoryID == "" && !t.workspaceView() && !t.workspaceCtxValid()

	row := ui.Row(c.Key("sidebar:remote:" + string(hostID))).FillWidth().Height(30).PaddingX(8).Gap(8).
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
	row.Children(func() {
		ui.Icon(c, theme.IconDevice).Size(15, 15).TextColor(p.IconCyan)
		ui.Text(c, name).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		dot := ui.Box(c).Size(6, 6).Radius(99).Background(dotColor).Role(ui.RoleText).Label(statusLabel)
		_ = dot
	})

	ent := provider.Entry{HostID: hostID, Path: homeDir, Name: name, IsDir: true}
	row.Drag(SidebarDragPayload{
		Kind:       SidebarDragFavorite,
		HostID:     hostID,
		Path:       homeDir,
		Name:       name,
		LocationID: locationID,
	})
	a.attachSidebarLocationReorder(row, locationID)
	a.appendSidebarPinnedMarker(c, row, locationID)
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildSidebarRemoteHostContextMenu(m, host, homeDir, ent)
		m.Separator()
		a.appendSidebarLocationPinMenuItem(m, locationID)
	}, a.contextMenuOptions())
	if row.Clicked() {
		a.openSidebarRemoteLocation(t, hostID, homeDir)
	}

	open := row.Hovered()
	ui.PopoverBase(c, row, &open, func(panel ui.Element) {
		panel.AttachTo(row, ui.AnchorEnd, ui.AnchorStart).MarginStart(6).
			Width(238).Padding(10).Radius(10).PassThrough().Transition(dropdownTransition)
		a.styleGlassPanel(panel)
		a.viewSidebarRemoteConnectionCard(c, panel, host)
	})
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
	if a.canEditFavoritesForHost(host.ID) {
		if m.Item(a.t("menu.reset_favorites")).Chosen() {
			a.resetDefaultFavoritesForHost(host.ID)
		}
	}
	m.Separator()
	if m.Item(a.t("device.remove_host")).Danger().Chosen() {
		a.confirmRemoveRemoteHost(host.ID, name)
	}
}

func (a *App) viewSidebarRemoteConnectionCard(c *ui.Context, panel ui.Element, host provider.HostInfo) {
	p := a.palette
	name := a.hostDisplayName(host)
	status := a.t("settings.devices_offline")
	dotColor := p.TextMuted
	if host.Online {
		status = a.t("device.online")
		dotColor = p.AccentSuccess
	}
	panel.Children(func() {
		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, theme.IconDevice).Size(15, 15).TextColor(p.IconCyan)
			ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
			ui.Box(c).Size(7, 7).Radius(99).Background(dotColor)
			ui.Text(c, status).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
		ui.Column(c).FillWidth().Margin(9, 0, 0, 0).Gap(6).Children(func() {
			a.viewSidebarConnectionDetail(c, a.t("sidebar.conn_type"), a.deviceKindLabel(host.Kind, host.Badge), "")
			a.viewSidebarConnectionDetail(c, a.t("sidebar.conn_status"), status, "")
			switch host.Path.Mode {
			case provider.ConnectionPathLAN:
				sub := strings.TrimSpace(host.Path.Address)
				a.viewSidebarConnectionDetail(c, a.t("sidebar.conn_link"), a.t("settings.path_lan"), sub)
			case provider.ConnectionPathRelay:
				a.viewSidebarConnectionDetail(c, a.t("sidebar.conn_link"), a.t("settings.path_relay"), a.connectionPathReasonLabel(host.Path.Reason))
			}
			folder := a.hostHomeDir(host.ID)
			if strings.TrimSpace(folder) != "" {
				a.viewSidebarConnectionDetail(c, a.t("sidebar.conn_folder"), folder, "")
			}
		})
	})
}

func (a *App) viewSidebarConnectionDetail(c *ui.Context, label, value, sub string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted).Width(56).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, value).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
			if sub != "" {
				ui.Text(c, sub).FontSize(10.5).TextColor(p.TextMuted).TextAlign(ui.Start)
			}
		})
	})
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
		ui.Text(c, a.t("sidebar.add_location_or_device")).FontSize(12.5).TextColor(textCol).SingleLine().Grow(1)
	})
	if row.Clicked() {
		a.openAddHostModal()
	}
}
