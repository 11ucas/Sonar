package mainwin

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func isLocationHostKind(kind string) bool {
	return kind == "ssh" || kind == "s3"
}

func isDeviceHostKind(kind string) bool {
	return kind == "local" || kind == "daemon"
}

func (a *App) locationHostKind(hostID provider.HostID) (string, bool) {
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok {
			return p.Kind(), true
		}
	}
	if !a.locationHostsSet {
		a.refreshLocationHosts()
	}
	for _, host := range a.locationHosts {
		if host.ID == hostID {
			return host.Kind, true
		}
	}
	return "", false
}

func (a *App) locationHostInfo(hostID provider.HostID) (engine.HostDevice, bool) {
	if !a.locationHostsSet {
		a.refreshLocationHosts()
	}
	for _, host := range a.locationHosts {
		if host.ID == hostID {
			return host, true
		}
	}
	return engine.HostDevice{}, false
}

func locationHostDisplayName(device engine.HostDevice) string {
	if name := strings.TrimSpace(device.Name); name != "" {
		return name
	}
	return string(device.ID)
}

// refreshLocationHosts refreshes the cached SSH/S3 entries shown in the Locations section.
func (a *App) refreshLocationHosts() {
	a.locationHostsSet = true
	if a.eng == nil {
		a.locationHosts = nil
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	devices, err := a.eng.ListHostDevices(ctx)
	if err != nil {
		return
	}
	out := make([]engine.HostDevice, 0, len(devices))
	for _, device := range devices {
		if isLocationHostKind(device.Kind) {
			out = append(out, device)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		left := strings.ToLower(locationHostDisplayName(out[i]))
		right := strings.ToLower(locationHostDisplayName(out[j]))
		if left != right {
			return left < right
		}
		return out[i].ID < out[j].ID
	})
	a.locationHosts = out
}

func (a *App) locationHostStatus(host engine.HostDevice) (label, tip string) {
	switch {
	case host.SessionOnly:
		return a.t("settings.devices_session"), a.t("location.session_only_tip")
	case host.NeedsCredentials:
		return a.t("settings.devices_credentials"), a.t("location.credentials_tip")
	case !host.Online:
		return a.t("settings.devices_offline"), a.t("location.host_offline_tip")
	default:
		return "", ""
	}
}

func (a *App) locationHostIcon(host engine.HostDevice) (*ui.SVG, ui.Color) {
	if host.Kind == "s3" {
		return theme.IconCloud, a.palette.IconBlue
	}
	return theme.IconTerminal, a.palette.IconTeal
}

// openLocationHost opens an SSH/S3 location in the current window's active tab.
// Locations ignore the Sonar Connect device-switch window policy.
func (a *App) openLocationHost(t *Tab, hostID provider.HostID, dir string) {
	if t == nil {
		return
	}
	if strings.TrimSpace(dir) == "" {
		dir = a.hostHomeDir(hostID)
	}
	a.navigateTo(t, hostID, dir, "")
}

func (a *App) viewSidebarLocationHosts(c *ui.Context, t *Tab) {
	if len(a.locationHosts) == 0 {
		return
	}
	for _, item := range a.locationHosts {
		host := item
		a.viewSidebarLocationHostRow(c, t, host)
	}
}

func (a *App) viewSidebarLocationHostRow(c *ui.Context, t *Tab, host engine.HostDevice) {
	p := a.palette
	label := locationHostDisplayName(host)
	statusLabel, statusTip := a.locationHostStatus(host)
	active := t != nil && t.HostID == host.ID && !t.spaceView()
	rowH := float32(30)
	if statusLabel != "" {
		rowH = 44
	}

	row := ui.Row(c.Key("sidebar:loc:host:" + string(host.ID))).FillWidth().Height(rowH).PaddingX(8).Gap(6).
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

	icon, iconColor := a.locationHostIcon(host)
	var editClicked, removeClicked bool
	row.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		if statusLabel != "" {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle()
				statusTxt := ui.Text(c, statusLabel).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				if statusTip != "" {
					a.glassTooltip(c, statusTxt, statusTip)
				}
			})
		} else {
			ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}

		editBtn := ui.Box(c.Key("sidebar:loc:host-edit:"+string(host.ID))).Size(22, 22).Radius(5).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("location.edit"))
		a.glassTooltip(c, editBtn, a.t("location.edit"))
		targetEditFg := p.TextMuted
		if editBtn.Hovered() {
			editBtn.Background(p.BgActive)
			targetEditFg = p.TextPrimary
		}
		editBtn.Children(func() {
			ui.Icon(c, theme.IconEdit).Size(12, 12).TextColor(targetEditFg)
		})
		if editBtn.Clicked() {
			editClicked = true
		}

		removeBtn := ui.Box(c.Key("sidebar:loc:host-remove:"+string(host.ID))).Size(22, 22).Radius(5).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(a.t("location.remove"))
		a.glassTooltip(c, removeBtn, a.t("location.remove"))
		targetRemoveFg := p.TextMuted
		if removeBtn.Hovered() {
			removeBtn.Background(p.BgActive)
			targetRemoveFg = p.AccentDanger
		}
		removeBtn.Children(func() {
			ui.Icon(c, theme.IconClose).Size(12, 12).TextColor(targetRemoveFg)
		})
		if removeBtn.Clicked() {
			removeClicked = true
		}
	})

	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("location.open")).Chosen() {
			a.openLocationHost(t, host.ID, host.HomeDir)
		}
		if m.Item(a.t("location.edit_menu")).Chosen() {
			a.deviceMenuOpen = false
			a.openEditHostModal(host.ID)
		}
		m.Separator()
		if m.Item(a.t("location.remove_menu")).Danger().Chosen() {
			a.deviceMenuOpen = false
			a.confirmRemoveLocation(host.ID, label)
		}
	}, a.contextMenuOptions())

	if editClicked {
		a.deviceMenuOpen = false
		a.openEditHostModal(host.ID)
	} else if removeClicked {
		a.deviceMenuOpen = false
		a.confirmRemoveLocation(host.ID, label)
	} else if row.Clicked() {
		dir := host.HomeDir
		if strings.TrimSpace(dir) == "" {
			dir = a.hostHomeDir(host.ID)
		}
		a.openLocationHost(t, host.ID, dir)
	}
}

func (a *App) confirmRemoveLocation(hostID provider.HostID, name string) {
	if confirm := a.confirmHostRemovalFn; confirm != nil {
		if confirm(name) {
			a.removeLocationHost(hostID, name)
		}
		return
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("location.remove"),
		message:     a.tf("location.remove_confirm", name),
		detail:      a.t("location.remove_confirm_detail"),
		action:      a.t("location.remove_action"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			a.removeLocationHost(hostID, name)
		}
	})
}
