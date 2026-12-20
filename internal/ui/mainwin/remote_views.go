package mainwin

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) openAddHostModal() {
	a.resetHostModal("daemon", false, "")
	a.addHostOrigin = "device"
}

func (a *App) openAddHostModalFromSettings() {
	a.resetHostModal("daemon", true, "")
	a.addHostOrigin = "device"
}

func (a *App) defaultAddLocationKind() string {
	switch a.effectivePlatform() {
	case "darwin":
		return "connect-server"
	case "windows":
		return "map-drive"
	default:
		return "s3"
	}
}

func (a *App) addLocationKinds() []string {
	switch a.effectivePlatform() {
	case "darwin":
		return []string{"connect-server", "s3", "ssh"}
	case "windows":
		return []string{"map-drive", "open-unc", "s3", "ssh"}
	default:
		return []string{"s3", "ssh"}
	}
}

func (a *App) openAddLocationModal() {
	kind := a.defaultAddLocationKind()
	a.resetHostModal(kind, false, "")
	a.addHostOrigin = "location"
	a.selectAddLocationKind(kind)
}

func (a *App) prepareAddLocationKind(kind string) {
	switch kind {
	case "connect-server":
		if a.effectivePlatform() == "darwin" {
			a.prepareConnectServerForm()
		}
	case "map-drive":
		if a.effectivePlatform() == "windows" {
			a.prepareMapDriveForm()
		}
	case "open-unc":
		if a.effectivePlatform() == "windows" {
			a.prepareOpenUNCForm()
		}
	}
}

func (a *App) selectAddLocationKind(kind string) {
	a.addHostKind = kind
	a.addHostErr = ""
	a.s3ProviderOpen = false
	a.prepareAddLocationKind(kind)
}

func (a *App) openEditHostModal(hostID provider.HostID) {
	state, err := a.eng.GetHostEditState(context.Background(), hostID)
	if err != nil {
		a.statusNote = err.Error()
		return
	}
	origin := "device"
	if isLocationHostKind(state.Device.Kind) {
		origin = "location"
	}
	a.resetHostModal(state.Device.Kind, origin == "device", hostID)
	a.addHostOrigin = origin
	a.addHostMode = "edit"
	a.addHostKind = state.Device.Kind
	a.addHostEditID = hostID
	a.addHostName = state.Device.Name

	switch state.Device.Kind {
	case "daemon":
		if state.Daemon != nil {
			a.addHostName = state.Daemon.Name
			a.addHostEndpoint = state.Daemon.Endpoint
			a.addHostIsRelay = state.Daemon.IsRelay()
		}
	case "ssh":
		if state.SSH != nil {
			a.addHostName = state.SSH.Name
			a.addHostEndpoint = state.SSH.Addr
			a.addHostSSHUser = state.SSH.User
			a.addHostSSHKey = state.SSH.KeyPath
			a.addHostSSHPass = ""
			a.addHostSSHRoot = state.SSH.RootDir
			a.addHostSSHHasPassword = state.HasSSHPassword
		}
	case "s3":
		if state.S3 != nil {
			a.s3Config = *state.S3
			a.addHostName = state.S3.Name
			a.addHostS3HasCredentials = state.HasS3Credentials
			a.s3Preset = inferS3Preset(*state.S3)
			a.s3Config.Provider = a.s3Preset
			if preset, ok := s3prov.PresetByID(a.s3Preset); ok {
				if preset.ManualOnly {
					a.s3Config.Manual = true
				}
				if preset.AutoEndpoint {
					a.s3R2Advanced = strings.TrimSpace(a.s3Config.Endpoint) != "" ||
						a.s3Config.PathStyle != preset.DefaultPathStyle ||
						a.s3Config.ConditionalWrites != preset.DefaultConditionalWrites
				} else if a.s3Preset == s3prov.ProviderR2 {
					a.s3R2Advanced = strings.TrimSpace(a.s3Config.Region) != preset.DefaultRegion ||
						a.s3Config.PathStyle != preset.DefaultPathStyle
				}
			}
		}
	default:
		a.statusNote = "unsupported host kind: " + state.Device.Kind
		return
	}
	a.addHostOpen = true
}

func (a *App) resetHostModal(kind string, fromSettings bool, editID provider.HostID) {
	a.addHostOpen = true
	a.addHostOrigin = "device"
	a.addHostMode = "add"
	a.addHostFromSettings = fromSettings
	a.addHostEditID = editID
	a.addHostKind = kind
	a.addHostIsRelay = false
	a.addHostName = ""
	a.addHostEndpoint = ""
	a.addHostCode = ""
	a.addHostSSHUser = ""
	a.addHostSSHKey = "~/.ssh/id_ed25519"
	a.addHostSSHPass = ""
	a.addHostSSHRoot = ""
	a.addHostSSHHasPassword = false
	a.addHostSSHClearPass = false
	a.addHostS3HasCredentials = false
	a.addHostErr = ""
	a.addHostBusy = false
	a.addHostPickingKey = false
	a.s3Config = s3prov.Config{Provider: s3prov.ProviderAWS, Region: "us-east-1", ConditionalWrites: true}
	a.s3Credentials = s3prov.Credentials{}
	a.s3Preset = s3prov.ProviderAWS
	a.s3ProviderOpen = false
	a.s3R2Advanced = false
	a.s3R2Temporary = false
}

func (a *App) closeHostModal() {
	if a.addHostOrigin == "location" {
		switch a.addHostKind {
		case "connect-server":
			a.closeConnectServerModal()
		case "map-drive":
			a.closeMapDriveModal()
		case "open-unc":
			a.closeUNCPathModal()
		}
	}
	a.addHostOpen = false
	a.addHostOrigin = ""
	a.addHostBusy = false
	a.addHostPickingKey = false
	a.addHostCode = ""
	a.addHostSSHPass = ""
	a.addHostSSHClearPass = false
	a.s3ProviderOpen = false
	a.s3Credentials = s3prov.Credentials{}
}

func (a *App) addHostModalBusy() bool {
	if a.addHostBusy {
		return true
	}
	switch a.addHostKind {
	case "connect-server":
		return a.connectServerBusy
	case "map-drive":
		return a.mapDriveBusy
	}
	return false
}

func (a *App) completeHostAdd(hostID provider.HostID, homeDir string) {
	fromSettings := a.addHostFromSettings
	origin := a.addHostOrigin
	a.closeHostModal()
	a.refreshSettingsDevices()
	a.refreshLocationHosts()
	if origin == "location" {
		if t := a.curTab(); t != nil {
			a.openLocationHost(t, hostID, homeDir)
		}
		return
	}
	if !fromSettings {
		a.SelectDevice(hostID, homeDir)
	}
}

func (a *App) submitAddHost() {
	if a.addHostModalBusy() {
		return
	}
	a.addHostErr = ""
	if a.addHostMode == "edit" {
		a.submitEditHost()
		return
	}
	if a.addHostOrigin == "location" {
		switch a.addHostKind {
		case "connect-server":
			a.submitConnectServer()
			return
		case "map-drive":
			a.submitMapDrive()
			return
		case "open-unc":
			a.submitOpenUNC()
			return
		}
	}
	if a.addHostKind == "s3" {
		a.submitS3Host()
		return
	}
	endpoint := strings.TrimSpace(a.addHostEndpoint)
	if endpoint == "" {
		a.addHostErr = a.t("remote.err_endpoint")
		return
	}

	name := strings.TrimSpace(a.addHostName)
	if name == "" {
		name = endpoint
	}

	if a.addHostKind == "daemon" {
		a.addHostBusy = true
		go func() {
			dp, err := a.eng.AddConnectHost(context.Background(), endpoint)
			finish := func() {
				a.addHostBusy = false
				if err != nil {
					a.addHostErr = err.Error()
					return
				}
				a.statusNote = a.tf("note.connected_host", dp.DisplayName(), dp.HostID())
				a.completeHostAdd(dp.HostID(), dp.HomeDir())
			}
			if a.win != nil {
				a.win.Update(finish)
			} else {
				finish()
			}
		}()
		return
	}

	// SSH / SFTP mode
	user := strings.TrimSpace(a.addHostSSHUser)
	if user == "" {
		a.addHostErr = a.t("remote.err_ssh_user")
		return
	}
	cfg := sshprov.Config{
		Name:     name,
		Addr:     endpoint,
		User:     user,
		KeyPath:  strings.TrimSpace(a.addHostSSHKey),
		Password: a.addHostSSHPass,
		RootDir:  strings.TrimSpace(a.addHostSSHRoot),
	}
	a.addHostBusy = true
	go func() {
		sp, err := a.eng.AddSSHHost(context.Background(), cfg)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			a.statusNote = a.tf("note.connected_ssh", sp.DisplayName())
			a.completeHostAdd(sp.HostID(), sp.HomeDir())
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) submitEditHost() {
	name := strings.TrimSpace(a.addHostName)
	var run func(context.Context) (string, error)
	switch a.addHostKind {
	case "daemon":
		endpoint := strings.TrimSpace(a.addHostEndpoint)
		if endpoint == "" && !a.addHostIsRelay {
			a.addHostErr = a.t("remote.err_endpoint")
			return
		}
		if name == "" {
			name = endpoint
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateDaemonHost(ctx, a.addHostEditID, name, endpoint)
			if err != nil {
				return "", err
			}
			return updated.DisplayName(), nil
		}
	case "ssh":
		endpoint := strings.TrimSpace(a.addHostEndpoint)
		user := strings.TrimSpace(a.addHostSSHUser)
		if endpoint == "" {
			a.addHostErr = a.t("remote.err_endpoint")
			return
		}
		if user == "" {
			a.addHostErr = a.t("remote.err_ssh_user")
			return
		}
		password := engine.SecretKeep
		if a.addHostSSHPass != "" {
			password = engine.SecretReplace
		} else if a.addHostSSHClearPass {
			password = engine.SecretClear
		}
		cfg := sshprov.Config{
			Name:     name,
			Addr:     endpoint,
			User:     user,
			KeyPath:  strings.TrimSpace(a.addHostSSHKey),
			Password: a.addHostSSHPass,
			RootDir:  strings.TrimSpace(a.addHostSSHRoot),
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateSSHHost(ctx, a.addHostEditID, cfg, password)
			if err != nil {
				return "", err
			}
			return updated.DisplayName(), nil
		}
	case "s3":
		cfg, ok := a.prepareS3Config()
		if !ok {
			return
		}
		value, ok := a.prepareS3Credentials(cfg)
		if !ok {
			return
		}
		var creds *s3prov.Credentials
		if cfg.Manual && value != (s3prov.Credentials{}) {
			if value.AccessKey == "" || value.SecretKey == "" {
				a.addHostErr = a.t("remote.err_s3_credentials")
				return
			}
			creds = &value
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateS3Host(ctx, a.addHostEditID, cfg, creds)
			if err != nil {
				return "", err
			}
			return updated.DisplayName(), nil
		}
	default:
		a.addHostErr = "unsupported host kind"
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	a.addHostBusy = true
	go func() {
		defer cancel()
		hostName, err := run(ctx)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			if hostName == "" {
				hostName = name
			}
			a.closeHostModal()
			a.settingsDevicesSet = false
			a.refreshSettingsDevices()
			a.locationHostsSet = false
			a.refreshLocationHosts()
			a.statusNote = a.tf("note.host_updated", hostName)
			a.saveConfigAsync()
			a.notifyPrefsChanged()
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) removeRemoteHost(hostID provider.HostID, name string) {
	a.removeHostWithNote(hostID, name, "note.removed_host")
}

func (a *App) removeLocationHost(hostID provider.HostID, name string) {
	a.removeHostWithNote(hostID, name, "note.removed_location")
}

func (a *App) removeHostWithNote(hostID provider.HostID, name, noteKey string) {
	if err := a.eng.RemoveHost(context.Background(), hostID); err != nil {
		a.statusNote = a.tf("note.remove_host_failed", err.Error())
		return
	}
	a.hostMetaMu.Lock()
	delete(a.sshProbeInFlight, hostID)
	delete(a.sshProbeAttempted, hostID)
	a.hostMetaMu.Unlock()
	a.locationHostsSet = false
	a.refreshLocationHosts()
	a.statusNote = a.tf(noteKey, name)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) addHostModalTitle() string {
	if a.addHostMode == "edit" {
		if a.addHostOrigin == "location" {
			return a.t("remote.edit_location_title")
		}
		return a.t("remote.edit_title")
	}
	if a.addHostOrigin == "location" {
		return a.t("locations.add_title")
	}
	return a.t("remote.title")
}

func (a *App) addHostModalIcon() (*ui.SVG, ui.Color) {
	p := a.palette
	switch a.addHostKind {
	case "s3":
		return theme.IconCloud, p.IconBlue
	case "ssh":
		return theme.IconTerminal, p.IconTeal
	case "connect-server", "map-drive", "open-unc":
		return theme.IconNetworkDrive, p.IconBlue
	default:
		return theme.IconDevice, p.IconCyan
	}
}

func (a *App) addHostModalError() string {
	switch a.addHostKind {
	case "connect-server", "map-drive", "open-unc":
		// Network location forms render their own inline validation error.
		return ""
	default:
		return a.addHostErr
	}
}

func (a *App) addHostModalCTA() string {
	busy := a.addHostModalBusy()
	if a.addHostMode == "edit" {
		if a.addHostBusy {
			return a.t("remote.saving")
		}
		return a.t("remote.save_changes")
	}
	switch a.addHostKind {
	case "daemon":
		if busy {
			return a.t("remote.connecting")
		}
		return a.t("remote.connect")
	case "s3":
		if busy {
			return a.t("remote.connecting")
		}
		return a.t("remote.connect_s3")
	case "ssh":
		if busy {
			return a.t("remote.connecting")
		}
		return a.t("remote.connect_ssh")
	case "connect-server":
		if a.connectServerBusy {
			return a.t("locations.connecting")
		}
		return a.t("locations.connect_btn")
	case "map-drive":
		if a.mapDriveBusy {
			return a.t("locations.mapping")
		}
		return a.t("locations.map_btn")
	case "open-unc":
		return a.t("locations.open_btn")
	default:
		return a.t("remote.connect")
	}
}

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette
	busy := a.addHostModalBusy()
	headerIcon, headerTint := a.addHostModalIcon()

	ui.Column(c).Width(560).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, headerIcon).Size(14, 14).TextColor(headerTint)
			})
			ui.Text(c, a.addHostModalTitle()).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			if a.addHostMode == "edit" {
				a.viewModalKindBadge(c, a.addHostKind)
			}
			ui.Spacer(c)
			a.viewModalCloseButton(c, "add-host-close", busy, a.closeHostModal)
		})

		// Scrollable Body
		ui.Scroll(c).FillWidth().MaxHeight(640).Children(func() {
			ui.Column(c).FillWidth().Padding(14, 20, 14, 20).Gap(10).Children(func() {
				if a.addHostMode != "edit" && a.addHostOrigin == "location" {
					a.viewAddLocationKindCards(c)
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}

				ui.Column(c).FillWidth().Gap(9).Children(func() {
					switch a.addHostKind {
					case "daemon":
						a.viewDaemonFormFields(c)
					case "s3":
						a.viewS3ConnectionFields(c)
					case "connect-server":
						a.viewConnectServerFields(c, a.connectServerBusy)
					case "map-drive":
						a.viewMapDriveFields(c, a.mapDriveBusy)
					case "open-unc":
						a.viewOpenUNCFields(c)
					default:
						a.viewSSHFormFields(c)
					}

					if errMsg := a.addHostModalError(); errMsg != "" {
						ui.Box(c).FillWidth().Padding(9, 12).Radius(7).
							Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
							ui.Text(c, errMsg).FontSize(11.5).TextColor(p.AccentDanger)
						})
					}
				})
			})
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 20).AlignItems(ui.Center).Justify(ui.End).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			cancelBtn := ui.Box(c.Key("add-host-cancel")).Padding(7, 14).Radius(7).
				Background(p.BgActive).Border(1, p.BorderDefault).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("dialog.cancel")).
				Disabled(busy)
			if cancelBtn.Hovered() && !busy {
				cancelBtn.Border(1, p.BorderStrong)
			}
			cancelBtn.Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() && !busy {
				a.closeHostModal()
			}

			ctaLabel := a.addHostModalCTA()
			okBtn := ui.Box(c.Key("add-host-submit")).Padding(7, 16).Radius(7).
				Background(p.TextPrimary).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(ctaLabel).Disabled(busy)
			okBtn.Children(func() {
				ui.Text(c, ctaLabel).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() && !busy {
				a.submitAddHost()
			}
		})
	})
}

func (a *App) viewModalCloseButton(c *ui.Context, key string, disabled bool, onClose func()) {
	p := a.palette
	btn := ui.Box(c.Key(key)).Size(28, 28).Radius(99).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(a.t("settings.close")).Disabled(disabled)
	a.glassTooltip(c, btn, a.t("settings.close"))
	targetBg := transparentOf(p.BgHover)
	targetBorder := p.BorderSubtle
	targetFg := p.TextMuted
	if btn.Hovered() && !disabled {
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
		targetFg = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	border := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		btn.Background(bg)
	}
	btn.Border(1, border).Children(func() {
		ui.Icon(c, theme.IconClose).Size(13, 13).TextColor(fg)
	})
	if btn.Clicked() && !disabled {
		onClose()
	}
}

func (a *App) viewModalKindBadge(c *ui.Context, kind string) {
	p := a.palette
	icon := theme.IconCloud
	label := s3prov.BadgeLabel(a.s3Preset, a.s3Config.Endpoint)
	tint := p.IconBlue
	switch kind {
	case "daemon":
		icon = theme.IconConnect
		label = a.t("device.connect_badge")
		tint = p.IconCyan
	case "ssh":
		icon = theme.IconTerminal
		label = a.t("device.ssh_badge")
		tint = p.IconTeal
	}
	ui.Row(c).Padding(3, 8).Radius(6).Gap(5).AlignItems(ui.Center).
		Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
		ui.Icon(c, icon).Size(12, 12).TextColor(tint)
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
	})
}

func (a *App) addLocationCardMeta(kind string) (label string, icon *ui.SVG, tint ui.Color) {
	p := a.palette
	switch kind {
	case "connect-server":
		return a.t("sidebar.connect_server"), theme.IconNetworkDrive, p.IconBlue
	case "map-drive":
		return a.t("sidebar.map_network_drive"), theme.IconNetworkDrive, p.IconBlue
	case "open-unc":
		return a.t("sidebar.open_unc"), theme.IconNetworkDrive, p.IconBlue
	case "s3":
		return a.t("remote.object_storage"), theme.IconCloud, p.IconBlue
	default:
		return a.t("remote.ssh"), theme.IconTerminal, p.IconTeal
	}
}

func (a *App) viewAddLocationKindCards(c *ui.Context) {
	busy := a.addHostModalBusy()
	card := func(kind string) {
		label, icon, tint := a.addLocationCardMeta(kind)
		cur := a.addHostKind
		if a.viewVerticalRadioCard(c, "add-location-kind:"+kind, &cur, kind, icon, label, tint) && !busy {
			a.selectAddLocationKind(kind)
		}
	}
	kinds := a.addLocationKinds()
	if len(kinds) == 4 {
		ui.RadioGroup(c, func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					card(kinds[0])
					card(kinds[1])
				})
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					card(kinds[2])
					card(kinds[3])
				})
			})
		}).FillWidth().Label(a.t("remote.kind_group"))
		return
	}
	ui.RadioGroup(c, func() {
		for _, kind := range kinds {
			card(kind)
		}
	}).Row().FillWidth().Gap(10).Label(a.t("remote.kind_group"))
}

func (a *App) viewVerticalRadioCard(c *ui.Context, key string, selected *string, value string, icon *ui.SVG, label string, tint ui.Color) bool {
	p := a.palette
	active := *selected == value
	card := ui.RadioBase(c.Key(key), selected, value).
		Grow(1).MinWidth(0).Height(58).Radius(10).Padding(8, 10).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label(label).Disabled(a.addHostModalBusy())

	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetIcon := p.TextMuted
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
		targetIcon = tint
		targetText = p.TextPrimary
	} else if card.Hovered() && !a.addHostModalBusy() {
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
		targetIcon = p.TextSecondary
		targetText = p.TextPrimary
	}

	bg := card.AnimateColor("bg", targetBg, hoverColorAnim)
	border := card.AnimateColor("border", targetBorder, hoverColorAnim)
	icCol := card.AnimateColor("icon", targetIcon, hoverColorAnim)
	fg := card.AnimateColor("fg", targetText, hoverColorAnim)

	card.Background(bg).Border(1, border).Children(func() {
		if active {
			ui.Box(c).Size(5, 5).Radius(99).Background(tint).
				Absolute().Top(7).Right(7).PassThrough()
		}
		ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(icCol)
			weight := 400
			if active {
				weight = 500
			}
			ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(fg).SingleLine()
		})
	})
	return card.Changed()
}

func (a *App) viewCompactRadioCard(c *ui.Context, key string, selected *string, value string, icon *ui.SVG, label string, tint ui.Color) bool {
	p := a.palette
	active := *selected == value
	card := ui.RadioBase(c.Key(key), selected, value).
		Grow(1).MinWidth(0).Height(31).Radius(8).PaddingX(8).Gap(5).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label(label).Disabled(a.addHostBusy)

	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetIcon := p.TextMuted
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
		targetIcon = tint
		targetText = p.TextPrimary
	} else if card.Hovered() && !a.addHostBusy {
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
		targetIcon = p.TextSecondary
		targetText = p.TextPrimary
	}

	bg := card.AnimateColor("bg", targetBg, hoverColorAnim)
	border := card.AnimateColor("border", targetBorder, hoverColorAnim)
	icCol := card.AnimateColor("icon", targetIcon, hoverColorAnim)
	fg := card.AnimateColor("fg", targetText, hoverColorAnim)

	card.Background(bg).Border(1, border).Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(icCol)
		weight := 400
		if active {
			weight = 500
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(weight).TextColor(fg).SingleLine()
		if active {
			ui.Box(c).Size(5, 5).Radius(99).Background(tint).
				Absolute().Top(5).Right(5).PassThrough()
		}
	})
	return card.Changed()
}

type modalFieldSpec struct {
	key         string
	label       string
	val         *string
	placeholder string
	optional    bool
	password    bool
	tip         string
	actionLabel string
	actionIcon  *ui.SVG
	onAction    func()
}

func (a *App) viewModalField(c *ui.Context, spec modalFieldSpec) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, spec.key, spec.label, spec.optional, spec.tip, spec.actionLabel, spec.actionIcon, spec.onAction)
		field := ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
		field.Children(func() {
			inp := a.styledTextInput(c, spec.val).Placeholder(spec.placeholder).Disabled(a.addHostBusy)
			if spec.password {
				inp.Password()
			}
		})
		a.highlightFocusedInputFrame(field)
	})
}

func (a *App) viewModalFieldPair(c *ui.Context, left, right modalFieldSpec) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			a.viewModalField(c, left)
		})
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			a.viewModalField(c, right)
		})
	})
}

func (a *App) viewFieldLabelRow(c *ui.Context, key, label string, optional bool, tip string, actionLabel string, actionIcon *ui.SVG, onAction func()) {
	p := a.palette
	ui.Row(c).FillWidth().MinHeight(18).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
		if optional {
			ui.Text(c, a.t("remote.optional")).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
		}
		if tip != "" {
			a.viewInfoTip(c, "tip:"+key, label, tip)
		}
		if actionLabel != "" && onAction != nil {
			ui.Spacer(c)
			disabled := a.addHostBusy || a.addHostPickingKey
			btn := ui.Row(c.Key("field-action:" + key)).Height(18).PaddingX(5).Radius(4).Gap(4).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(actionLabel).Disabled(disabled)
			fg := p.TextSecondary
			if btn.Hovered() && !disabled {
				btn.Background(p.BgHover)
				fg = p.TextPrimary
			}
			btn.Children(func() {
				if actionIcon != nil {
					ui.Icon(c, actionIcon).Size(11, 11).TextColor(fg)
				}
				ui.Text(c, actionLabel).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
			})
			if btn.Clicked() && !disabled {
				onAction()
			}
		}
	})
}

func (a *App) viewInfoTip(c *ui.Context, key, label, tip string) {
	p := a.palette
	info := ui.Box(c.Key(key)).Size(16, 16).Radius(99).
		AlignItems(ui.Center).Justify(ui.Center).Label(label)
	a.glassTooltip(c, info, tip)
	fg := p.TextMuted
	if info.Hovered() {
		fg = p.TextPrimary
	}
	info.Children(func() {
		ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(fg)
	})
}

func (a *App) viewModalCheckbox(c *ui.Context, key, label, tip string, value *bool) {
	p := a.palette
	cb := ui.CheckboxBase(c.Key("chk:"+key), value).
		AlignItems(ui.Center).Gap(7).Padding(3, 2).Radius(5).
		Cursor(ui.CursorPointer).Label(label).Disabled(a.addHostBusy)
	if tip != "" {
		a.glassTooltip(c, cb, tip)
	}
	checked := *value
	hovered := cb.Hovered() && !a.addHostBusy
	boxBorder := p.BorderDefault
	if hovered {
		boxBorder = p.BorderStrong
	}
	fg := p.TextSecondary
	if checked || hovered {
		fg = p.TextPrimary
	}
	infoCol := p.TextMuted
	if hovered {
		infoCol = p.TextSecondary
	}
	cb.Children(func() {
		box := ui.Box(c).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
		if checked {
			box.Background(p.TextPrimary).Children(func() {
				ui.Icon(c, theme.IconCheck).Size(10, 10).TextColor(p.BgCanvas)
			})
		} else {
			box.Background(p.BgInput).Border(1, boxBorder)
		}
		ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
		if tip != "" {
			ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(infoCol)
		}
	})
}

func (a *App) viewDaemonFormFields(c *ui.Context) {
	p := a.palette
	if a.addHostMode == "edit" {
		a.viewModalField(c, modalFieldSpec{
			key:         "daemon-name",
			label:       a.t("remote.display_name"),
			val:         &a.addHostName,
			placeholder: a.t("remote.display_name_ph"),
			optional:    true,
		})
	}
	if a.addHostIsRelay && a.addHostMode == "edit" {
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			a.viewFieldLabelRow(c, "connect-url-readonly", a.t("remote.connect_url"), false, a.t("remote.connect_edit_hint"), "", nil, nil)
			row := ui.Row(c).FillWidth().Height(34).PaddingX(10).Gap(8).AlignItems(ui.Center).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Radius(7).
				Children(func() {
					ui.Icon(c, theme.IconLock).Size(12, 12).TextColor(p.TextMuted)
					ui.Text(c, a.addHostEndpoint).Font("DejaVu Sans Mono").FontSize(11).
						TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
				})
			a.glassTooltip(c, row, a.addHostEndpoint)
		})
		return
	}

	label := a.t("remote.connect_url")
	placeholder := a.t("remote.connect_url_ph")
	tip := a.t("remote.connect_hint")
	if a.addHostMode == "edit" && !a.addHostIsRelay {
		label = a.t("remote.endpoint")
		placeholder = a.t("remote.endpoint_ph")
		tip = a.t("remote.daemon_edit_hint")
	}
	a.viewModalField(c, modalFieldSpec{
		key:         "daemon-endpoint",
		label:       label,
		val:         &a.addHostEndpoint,
		placeholder: placeholder,
		tip:         tip,
	})
}

func (a *App) viewSSHFormFields(c *ui.Context) {
	a.viewModalField(c, modalFieldSpec{
		key:         "ssh-name",
		label:       a.t("remote.display_name"),
		val:         &a.addHostName,
		placeholder: a.t("remote.display_name_ph"),
		optional:    true,
	})
	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "ssh-addr",
			label:       a.t("remote.host_port"),
			val:         &a.addHostEndpoint,
			placeholder: a.t("remote.host_port_ph"),
		},
		modalFieldSpec{
			key:         "ssh-user",
			label:       a.t("remote.username"),
			val:         &a.addHostSSHUser,
			placeholder: a.t("remote.username_ph"),
		},
	)

	passwordPlaceholder := a.t("remote.password_ph")
	if a.addHostMode == "edit" && a.addHostSSHHasPassword {
		passwordPlaceholder = a.t("remote.password_saved")
	}
	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "ssh-key",
			label:       a.t("remote.private_key"),
			val:         &a.addHostSSHKey,
			placeholder: a.t("remote.private_key_ph"),
			optional:    true,
			tip:         a.t("remote.private_key_tip"),
			actionLabel: a.t("remote.import_private_key"),
			actionIcon:  theme.IconFolder,
			onAction:    a.pickSSHPrivateKey,
		},
		modalFieldSpec{
			key:         "ssh-pass",
			label:       a.t("remote.password"),
			val:         &a.addHostSSHPass,
			placeholder: passwordPlaceholder,
			optional:    true,
			password:    true,
		},
	)
	if a.addHostSSHPass != "" {
		a.addHostSSHClearPass = false
	}
	if a.addHostMode == "edit" && a.addHostSSHHasPassword {
		prev := a.addHostSSHClearPass
		a.viewModalCheckbox(c, "ssh-clear-pass", a.t("remote.clear_password"), "", &a.addHostSSHClearPass)
		if !prev && a.addHostSSHClearPass {
			a.addHostSSHPass = ""
		}
	}

	a.viewModalField(c, modalFieldSpec{
		key:         "ssh-root",
		label:       a.t("remote.root_path"),
		val:         &a.addHostSSHRoot,
		placeholder: a.t("remote.root_path_ph"),
		optional:    true,
		tip:         a.t("remote.root_path_tip"),
	})
}

func (a *App) sshKeyPickerDefaultPath() string {
	home := strings.TrimSpace(a.homeDir)
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	if cur := strings.TrimSpace(a.addHostSSHKey); cur != "" {
		if strings.HasPrefix(cur, "~/") && home != "" {
			cur = filepath.Join(home, cur[2:])
		}
		if info, err := os.Stat(cur); err == nil {
			if info.IsDir() {
				return cur
			}
			return filepath.Dir(cur)
		}
		parent := filepath.Dir(cur)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return parent
		}
	}
	if home != "" {
		sshDir := filepath.Join(home, ".ssh")
		if info, err := os.Stat(sshDir); err == nil && info.IsDir() {
			return sshDir
		}
		return home
	}
	return ""
}

func (a *App) pickSSHPrivateKey() {
	if a.addHostBusy || a.addHostPickingKey {
		return
	}
	defaultPath := a.sshKeyPickerDefaultPath()
	apply := func(selected string, err error) {
		a.addHostPickingKey = false
		if err != nil {
			a.addHostErr = err.Error()
			return
		}
		if selected != "" {
			a.addHostSSHKey = selected
			a.addHostErr = ""
		}
	}
	if a.pickSSHKeyFn != nil {
		a.addHostPickingKey = true
		selected, err := a.pickSSHKeyFn(defaultPath)
		apply(selected, err)
		return
	}
	if a.win == nil {
		return
	}
	win := a.win
	title := a.t("remote.import_private_key_title")
	a.addHostPickingKey = true
	go func() {
		names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:          win,
			Title:           title,
			DefaultPath:     defaultPath,
			ShowHiddenFiles: true,
		})
		selected := ""
		if err == nil && len(names) > 0 {
			selected = names[0]
		}
		win.Update(func() {
			apply(selected, err)
		})
	}()
}

func (a *App) formFieldRow(c *ui.Context, label string, val *string, placeholder string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(p.TextSecondary).Width(104)
		field := ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
		field.Children(func() {
			a.styledTextInput(c, val).Placeholder(placeholder)
		})
		a.highlightFocusedInputFrame(field)
	})
}

func (a *App) submitS3Host() {
	cfg, ok := a.prepareS3Config()
	if !ok {
		return
	}
	creds, ok := a.prepareS3Credentials(cfg)
	if !ok {
		return
	}
	a.addHostBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		p, session, err := a.eng.AddS3(ctx, cfg, &creds)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			if session {
				a.statusNote = a.t("s3.session_only")
			}
			a.completeHostAdd(p.HostID(), p.HomeDir())
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func s3UsesTemporaryToggle(presetID string) bool {
	if presetID == s3prov.ProviderR2 {
		return true
	}
	preset, ok := s3prov.PresetByID(presetID)
	return ok && preset.ManualOnly
}

func (a *App) prepareS3Config() (s3prov.Config, bool) {
	cfg := a.s3Config
	cfg.Provider = s3prov.ResolveProvider(a.s3Preset, cfg.Endpoint)
	cfg.Name = strings.TrimSpace(a.addHostName)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = s3prov.NormalizeRegion(cfg.Provider, cfg.Region)
	cfg.Profile = strings.TrimSpace(cfg.Profile)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	externalURL, err := s3prov.NormalizeExternalURL(cfg.ExternalURL)
	if err != nil {
		a.addHostErr = a.t("s3.external_url_invalid")
		return cfg, false
	}
	cfg.ExternalURL = externalURL

	preset, _ := s3prov.PresetByID(cfg.Provider)
	if preset.ManualOnly {
		cfg.Manual = true
		cfg.Profile = ""
	}
	if preset.AutoEndpoint {
		if cfg.Endpoint == "" && !s3prov.ValidRegionSlug(cfg.Region) {
			a.addHostErr = a.tf("s3.region_required", preset.DefaultRegion)
			return cfg, false
		}
		return cfg, true
	}
	if cfg.Provider != s3prov.ProviderAWS && cfg.Endpoint == "" {
		a.addHostErr = a.t("remote.err_endpoint")
		return cfg, false
	}
	if cfg.Provider == s3prov.ProviderR2 {
		endpoint, err := url.Parse(cfg.Endpoint)
		if err != nil || endpoint.Scheme != "https" || !strings.HasSuffix(strings.ToLower(endpoint.Hostname()), ".r2.cloudflarestorage.com") {
			a.addHostErr = a.t("s3.r2_endpoint")
			return cfg, false
		}
	}
	return cfg, true
}

func (a *App) prepareS3Credentials(cfg s3prov.Config) (s3prov.Credentials, bool) {
	creds := a.s3Credentials
	if s3UsesTemporaryToggle(a.s3Preset) && cfg.Manual {
		if !a.s3R2Temporary {
			creds.SessionToken = ""
		} else if creds.SessionToken == "" &&
			(a.addHostMode != "edit" || !a.addHostS3HasCredentials || creds != (s3prov.Credentials{})) {
			a.addHostErr = a.t("s3.r2_token_required")
			return creds, false
		}
	}
	return creds, true
}

func inferS3Preset(cfg s3prov.Config) string {
	return s3prov.ResolveProvider(cfg.Provider, cfg.Endpoint)
}

func (a *App) selectS3Preset(id string) {
	preset, ok := s3prov.PresetByID(id)
	if !ok {
		return
	}
	cfg := &a.s3Config
	prev := a.s3Preset
	if preset.ManualOnly {
		cfg.Manual = true
		cfg.Profile = ""
	} else if preset.ID == s3prov.ProviderR2 && prev != s3prov.ProviderR2 && a.addHostMode == "add" {
		cfg.Manual = true
	}
	a.s3Preset = preset.ID
	cfg.Provider = preset.ID
	cfg.Region = preset.DefaultRegion
	cfg.Endpoint = ""
	cfg.PathStyle = preset.DefaultPathStyle
	cfg.ConditionalWrites = preset.DefaultConditionalWrites
	a.s3R2Advanced = false
	a.s3R2Temporary = false
	a.addHostErr = ""
}

func (a *App) s3PresetDisplayMeta(id string) (label string, icon *ui.SVG, tint ui.Color) {
	p := a.palette
	switch id {
	case s3prov.ProviderAWS:
		return a.t("s3.provider.aws"), theme.IconDatabase, p.IconAmber
	case s3prov.ProviderR2:
		return a.t("s3.provider.r2"), theme.IconGlobe, p.IconAmber
	case s3prov.ProviderAliyunOSS:
		return a.t("s3.provider.aliyun_oss"), theme.IconCloud, p.IconAmber
	case s3prov.ProviderTencentCOS:
		return a.t("s3.provider.tencent_cos"), theme.IconCloud, p.IconBlue
	case s3prov.ProviderQiniuKodo:
		return a.t("s3.provider.qiniu_kodo"), theme.IconCloud, p.IconCyan
	case s3prov.ProviderVolcengineTOS:
		return a.t("s3.provider.volcengine_tos"), theme.IconCloud, p.IconIndigo
	default:
		return a.t("s3.custom"), theme.IconServer, p.IconBlue
	}
}

func (a *App) s3ProviderFieldHints(id string) (regionTip, bucketPh, bucketTip, accessLabel, secretLabel, accessTip string) {
	bucketPh = "my-bucket"
	accessLabel, secretLabel = "Access Key", "Secret Key"
	switch id {
	case s3prov.ProviderR2:
		accessLabel, secretLabel = "Access Key ID", "Secret Access Key"
		accessTip = a.t("s3.r2_access_key_tip")
	case s3prov.ProviderAliyunOSS:
		regionTip = a.t("s3.aliyun_region_tip")
		accessLabel, secretLabel = "AccessKey ID", "AccessKey Secret"
		accessTip = a.t("s3.aliyun_access_key_tip")
	case s3prov.ProviderTencentCOS:
		bucketPh = "my-bucket-1250000000"
		bucketTip = a.t("s3.tencent_bucket_tip")
		regionTip = a.t("s3.tencent_region_tip")
		accessLabel, secretLabel = "SecretId", "SecretKey"
		accessTip = a.t("s3.tencent_access_key_tip")
	case s3prov.ProviderQiniuKodo:
		regionTip = a.t("s3.qiniu_region_tip")
		accessLabel, secretLabel = "AccessKey", "SecretKey"
		accessTip = a.t("s3.qiniu_access_key_tip")
	case s3prov.ProviderVolcengineTOS:
		regionTip = a.t("s3.volcengine_region_tip")
		accessLabel, secretLabel = "Access Key ID", "Secret Access Key"
		accessTip = a.t("s3.volcengine_access_key_tip")
	}
	return
}

func (a *App) viewS3ProviderSelect(c *ui.Context) {
	p := a.palette
	allPresets := s3prov.Presets()
	curID := a.s3Preset
	selVal := curID
	curLabel, curIcon, curTint := a.s3PresetDisplayMeta(curID)

	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, "s3-provider", a.t("s3.provider_group"), false, "", "", nil, nil)

		sel := ui.SelectBaseOpen(c.Key("s3-provider-select"), &selVal, &a.s3ProviderOpen)

		targetBg := p.BgInput
		targetBorder := p.BorderDefault
		if a.s3ProviderOpen {
			targetBg = p.BgActive
			targetBorder = p.BorderStrong
		} else if sel.Trigger.Hovered() && !a.addHostBusy {
			targetBg = p.BgHover
			targetBorder = p.BorderStrong
		}
		triggerBg := sel.Trigger.AnimateColor("bg", targetBg, hoverColorAnim)
		triggerBorder := sel.Trigger.AnimateColor("border", targetBorder, hoverColorAnim)

		sel.Trigger.FillWidth().Height(32).PaddingX(10).Radius(7).
			Background(triggerBg).Border(1, triggerBorder).
			AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).
			Cursor(ui.CursorPointer).Label(a.t("s3.provider_group")).Disabled(a.addHostBusy).
			Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Icon(c, curIcon).Size(14, 14).TextColor(curTint)
					ui.Text(c, curLabel).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				})
				a.viewAnimatedChevron(c, "s3-provider-chevron", a.s3ProviderOpen, 12, p.TextMuted)
			})

		sel.Popup(func(panel ui.Element) {
			panel.Width(520).Margin(4, 0, 0, 0).Padding(4).Radius(8).
				Transition(dropdownTransition)
			a.styleGlassPanel(panel)
			for _, preset := range allPresets {
				optID := preset.ID
				optLabel, optIcon, optTint := a.s3PresetDisplayMeta(optID)
				isSelected := optID == curID
				item := sel.Item(optID).FillWidth().Height(30).PaddingX(10).Radius(6).
					AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).
					Cursor(ui.CursorPointer).Label(optLabel)

				itemBgTarget := transparentOf(p.BgHover)
				itemFgTarget := p.TextSecondary
				itemIconTarget := p.TextMuted
				weight := 400
				if isSelected {
					itemBgTarget = popupSelectedBackground(p)
					itemFgTarget = p.TextPrimary
					itemIconTarget = optTint
					weight = 500
				} else if item.Highlighted() || item.Hovered() {
					itemBgTarget = popupHoverBackground(p)
					itemFgTarget = p.TextPrimary
					itemIconTarget = optTint
				}
				bg := item.AnimateColor("bg", itemBgTarget, hoverColorAnim)
				fg := item.AnimateColor("fg", itemFgTarget, hoverColorAnim)
				ic := item.AnimateColor("icon", itemIconTarget, hoverColorAnim)
				if bg.A > 0 {
					item.Background(bg)
				}
				item.Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Icon(c, optIcon).Size(14, 14).TextColor(ic)
						ui.Text(c, optLabel).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
					})
					if isSelected {
						ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
					}
				})
			}
		})

		if !a.addHostBusy && (sel.Trigger.Changed() || selVal != curID) {
			a.selectS3Preset(selVal)
		}
	})
}

func (a *App) viewS3ConnectionFields(c *ui.Context) {
	p := a.palette
	cfg := &a.s3Config
	a.viewS3ProviderSelect(c)

	activePreset, _ := s3prov.PresetByID(a.s3Preset)
	r2 := a.s3Preset == s3prov.ProviderR2
	autoEP := activePreset.AutoEndpoint
	hasAdvanced := r2 || autoEP
	usesTempToggle := s3UsesTemporaryToggle(a.s3Preset)
	regionTip, bucketPh, bucketTip, accessLabel, secretLabel, accessTip := a.s3ProviderFieldHints(a.s3Preset)

	if a.s3Preset == s3prov.ProviderAWS || autoEP {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(2).MinWidth(0).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-name",
					label:       a.t("remote.display_name"),
					val:         &a.addHostName,
					placeholder: a.t("remote.display_name_ph"),
					optional:    true,
				})
			})
			ui.Box(c).Width(172).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-region",
					label:       a.t("s3.region"),
					val:         &cfg.Region,
					placeholder: activePreset.DefaultRegion,
					tip:         regionTip,
				})
			})
		})
		if autoEP && strings.TrimSpace(cfg.Endpoint) == "" {
			if derived := s3prov.DeriveEndpoint(a.s3Preset, cfg.Region); derived != "" {
				ui.Text(c, a.tf("s3.derived_endpoint", derived)).
					Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			}
		}
	} else {
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-name",
			label:       a.t("remote.display_name"),
			val:         &a.addHostName,
			placeholder: a.t("remote.display_name_ph"),
			optional:    true,
		})
	}

	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "s3-bucket",
			label:       a.t("s3.bucket"),
			val:         &cfg.Bucket,
			placeholder: bucketPh,
			tip:         bucketTip,
		},
		modalFieldSpec{
			key:         "s3-prefix",
			label:       a.t("s3.prefix"),
			val:         &cfg.Prefix,
			placeholder: "photos/",
			optional:    true,
			tip:         a.t("s3.prefix_tip"),
		},
	)

	a.viewModalField(c, modalFieldSpec{
		key:         "s3-external-url",
		label:       a.t("s3.external_url"),
		val:         &cfg.ExternalURL,
		placeholder: "https://cdn.example.com/files",
		optional:    true,
		tip:         a.t("s3.external_url_tip"),
	})

	switch a.s3Preset {
	case s3prov.ProviderR2:
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-r2-endpoint",
			label:       "S3 API Endpoint",
			val:         &cfg.Endpoint,
			placeholder: "https://<account-id>.r2.cloudflarestorage.com",
		})
	case s3prov.ProviderCustom:
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(2).MinWidth(0).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-endpoint",
					label:       "Endpoint",
					val:         &cfg.Endpoint,
					placeholder: "https://…",
				})
			})
			ui.Box(c).Width(152).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-region",
					label:       a.t("s3.region"),
					val:         &cfg.Region,
					placeholder: "us-east-1",
				})
			})
		})
	}

	ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
		a.viewModalCheckbox(c, "s3-read-only", a.t("s3.read_only"), a.t("s3.read_only_tip"), &cfg.ReadOnly)
		if !hasAdvanced {
			a.viewModalCheckbox(c, "s3-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
		}
		if a.s3Preset == s3prov.ProviderCustom {
			a.viewModalCheckbox(c, "s3-conditional", a.t("s3.conditional"), a.t("s3.conditional_tip"), &cfg.ConditionalWrites)
		}
		if hasAdvanced {
			ui.Spacer(c)
			advLabel := a.t("s3.advanced")
			if r2 {
				advLabel = a.t("s3.r2_advanced")
			}
			adv := ui.Row(c.Key("s3-r2-advanced")).Height(24).PaddingX(6).Radius(5).
				AlignItems(ui.Center).Gap(5).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(advLabel).
				Expanded(a.s3R2Advanced).Disabled(a.addHostBusy)
			advFg := p.TextSecondary
			if adv.Hovered() && !a.addHostBusy {
				adv.Background(p.BgHover)
				advFg = p.TextPrimary
			}
			adv.Children(func() {
				icon := theme.IconChevronRight
				if a.s3R2Advanced {
					icon = theme.IconChevronDown
				}
				ui.Icon(c, icon).Size(12, 12).TextColor(p.TextMuted)
				ui.Text(c, advLabel).FontSize(11.5).FontWeight(500).TextColor(advFg).SingleLine()
			})
			if adv.Clicked() && !a.addHostBusy {
				a.s3R2Advanced = !a.s3R2Advanced
			}
		}
	})

	if hasAdvanced && a.s3R2Advanced {
		if r2 {
			ui.Row(c).FillWidth().Padding(10, 12).Gap(14).Radius(8).AlignItems(ui.End).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Children(func() {
					a.viewModalField(c, modalFieldSpec{
						key:         "s3-r2-region",
						label:       a.t("s3.region"),
						val:         &cfg.Region,
						placeholder: "auto",
					})
				})
				ui.Box(c).PaddingBottom(4).Children(func() {
					a.viewModalCheckbox(c, "s3-r2-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
				})
			})
		} else {
			derivedPh := s3prov.DeriveEndpoint(a.s3Preset, cfg.Region)
			if derivedPh == "" {
				derivedPh = s3prov.DeriveEndpoint(a.s3Preset, activePreset.DefaultRegion)
			}
			ui.Column(c).FillWidth().Padding(10, 12).Gap(10).Radius(8).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				a.viewModalField(c, modalFieldSpec{
					key:         "s3-custom-override-endpoint",
					label:       a.t("s3.custom_endpoint"),
					val:         &cfg.Endpoint,
					placeholder: derivedPh,
					optional:    true,
					tip:         a.t("s3.custom_endpoint_tip"),
				})
				ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
					a.viewModalCheckbox(c, "s3-adv-path-style", a.t("s3.path_style"), a.t("s3.path_style_tip"), &cfg.PathStyle)
					a.viewModalCheckbox(c, "s3-adv-conditional", a.t("s3.conditional"), a.t("s3.conditional_tip"), &cfg.ConditionalWrites)
				})
			})
		}
	}

	ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

	if activePreset.ManualOnly {
		cfg.Manual = true
	} else {
		authMode := "profile"
		if cfg.Manual {
			authMode = "manual"
		}
		ui.RadioGroup(c, func() {
			curProfile := authMode
			if a.viewCompactRadioCard(c, "s3-auth:profile", &curProfile, "profile", theme.IconUser, "AWS Profile", p.IconIndigo) && !a.addHostBusy {
				cfg.Manual = false
			}
			curManual := authMode
			if a.viewCompactRadioCard(c, "s3-auth:manual", &curManual, "manual", theme.IconKey, a.t("s3.manual"), p.IconCyan) && !a.addHostBusy {
				cfg.Manual = true
			}
		}).Row().FillWidth().Gap(8).Label(a.t("s3.auth_group"))
	}

	if cfg.Manual {
		accessPlaceholder := ""
		secretPlaceholder := ""
		tokenPlaceholder := ""
		if a.addHostMode == "edit" && a.addHostS3HasCredentials {
			accessPlaceholder = a.t("remote.keep_credentials")
			secretPlaceholder = a.t("remote.keep_credentials")
			tokenPlaceholder = a.t("remote.keep_credentials")
		}
		if usesTempToggle && tokenPlaceholder == "" {
			tokenPlaceholder = a.t("s3.r2_session_token_hint")
		}
		a.viewModalFieldPair(c,
			modalFieldSpec{
				key:         "s3-access-key",
				label:       accessLabel,
				val:         &a.s3Credentials.AccessKey,
				placeholder: accessPlaceholder,
				tip:         accessTip,
			},
			modalFieldSpec{
				key:         "s3-secret-key",
				label:       secretLabel,
				val:         &a.s3Credentials.SecretKey,
				placeholder: secretPlaceholder,
				password:    true,
			},
		)
		if usesTempToggle {
			tempLabel := a.t("s3.temporary_credentials")
			tempTip := a.t("s3.temporary_tip")
			if r2 {
				tempLabel = a.t("s3.r2_temporary")
				tempTip = a.t("s3.r2_temporary_tip")
			}
			a.viewModalCheckbox(c, "s3-r2-temporary", tempLabel, tempTip, &a.s3R2Temporary)
		}
		if !usesTempToggle || a.s3R2Temporary {
			a.viewModalField(c, modalFieldSpec{
				key:         "s3-session-token",
				label:       "Session Token",
				val:         &a.s3Credentials.SessionToken,
				placeholder: tokenPlaceholder,
				optional:    !usesTempToggle,
				password:    true,
				tip:         a.t("s3.session_token_tip"),
			})
		}
	} else {
		a.viewModalField(c, modalFieldSpec{
			key:         "s3-profile",
			label:       "AWS Profile",
			val:         &cfg.Profile,
			placeholder: "default",
			optional:    true,
			tip:         a.t("s3.profile_tip"),
		})
	}
}
