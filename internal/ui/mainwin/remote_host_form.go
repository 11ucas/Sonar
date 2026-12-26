package mainwin

import (
	lg "github.com/11ucas/mygo-liquid-glass"

	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette
	busy := a.addHostFormBusy()
	titleKey := "remote.title"
	if a.addHostMode == "edit" {
		titleKey = "remote.edit_title"
	}

	ui.Column(c).Width(600).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
			})
			ui.Text(c, a.t(titleKey)).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			if a.addHostMode == "edit" {
				a.viewModalKindBadge(c, a.addHostKind)
			}
			ui.Spacer(c)
			if a.addHostMode != "edit" && a.addHostKind != "netloc" && a.addHostKind != "unc" {
				importBtn := a.glassButton(c, "add-host-import-rclone", a.t("settings.devices_import_rclone"), glassControlNeutral, theme.IconUpload, true).
					Disabled(busy)
				if importBtn.Clicked() && !busy {
					a.closeHostModal()
					a.openRcloneImportModal()
				}
			}
			a.viewModalCloseButton(c, "add-host-close", busy, a.closeHostModal)
		})

		// Scrollable Body
		ui.Scroll(c).FillWidth().MaxHeight(640).Children(func() {
			ui.Column(c).FillWidth().Padding(10, 20, 10, 20).Gap(8).Children(func() {
				if a.addHostMode != "edit" {
					a.viewAddKindCards(c)
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}

				ui.Column(c).FillWidth().Gap(9).Children(func() {
					if a.addHostMode != "edit" && isNetworkAddKind(a.addHostKind) {
						a.viewAddNetworkKindSelector(c)
					}
					switch a.addHostKind {
					case "netloc":
						if a.effectivePlatform() == "darwin" {
							a.viewConnectServerFields(c, a.connectServerBusy)
						} else if a.effectivePlatform() == "windows" {
							a.viewNetworkLocationModeSwitch(c, busy)
							a.viewMapDriveFields(c, a.mapDriveBusy)
						}
					case "unc":
						if a.effectivePlatform() == "windows" {
							a.viewNetworkLocationModeSwitch(c, busy)
						}
						a.viewOpenUNCFields(c, busy)
					case "daemon":
						a.viewDaemonFormFields(c)
					case "s3":
						a.viewS3ConnectionFields(c)
					case "smb":
						a.viewSMBFormFields(c)
					case "webdav":
						a.viewWebDAVFormFields(c)
					default:
						a.viewSSHFormFields(c)
					}

					errMsg := a.addHostErr
					switch a.addHostKind {
					case "netloc":
						if a.effectivePlatform() == "darwin" {
							errMsg = a.connectServerErr
						} else if a.effectivePlatform() == "windows" {
							errMsg = a.mapDriveErr
						}
					case "unc":
						errMsg = a.openUNCErr
					}
					if errMsg != "" {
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
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			cancelBtn := a.glassButton(c, "add-host-cancel", a.t("dialog.cancel"), glassControlNeutral, nil, true).Disabled(busy)
			if cancelBtn.Clicked() && !busy {
				a.closeHostModal()
			}

			ctaLabel := a.t("remote.pair_connect")
			switch a.addHostKind {
			case "netloc":
				if a.effectivePlatform() == "darwin" {
					ctaLabel = a.t("locations.connect_btn")
					if a.connectServerBusy {
						ctaLabel = a.t("locations.connecting")
					}
				} else {
					ctaLabel = a.t("locations.map_btn")
					if a.mapDriveBusy {
						ctaLabel = a.t("locations.mapping")
					}
				}
			case "unc":
				ctaLabel = a.t("locations.open_btn")
			case "daemon":
				ctaLabel = a.t("remote.connect")
			case "ssh":
				ctaLabel = a.t("remote.connect_ssh")
			case "smb":
				ctaLabel = a.t("remote.connect_smb")
			case "webdav":
				ctaLabel = a.t("remote.connect_webdav")
			case "s3":
				ctaLabel = a.t("remote.connect_s3")
			}
			if a.addHostMode == "edit" {
				ctaLabel = a.t("remote.save_changes")
				if a.addHostBusy {
					ctaLabel = a.t("remote.saving")
				}
			} else if busy && a.addHostKind != "netloc" {
				ctaLabel = a.t("remote.connecting")
			}
			okBtn := a.glassPrimaryButton(c, "add-host-submit", ctaLabel, nil, true).Disabled(busy)
			if okBtn.Clicked() && !busy {
				a.submitAddHost()
			}
		})
	})
}

func (a *App) viewModalCloseButton(c *ui.Context, key string, disabled bool, onClose func()) {
	btn := a.glassIconButton(c, key, a.t("settings.close"), theme.IconClose, 28).Disabled(disabled)
	a.glassTooltip(c, btn, a.t("settings.close"))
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
	case "smb":
		icon = theme.IconServer
		label = a.t("device.smb_badge")
		tint = p.IconAmber
	case "webdav":
		icon = theme.IconGlobe
		label = a.t("device.webdav_badge")
		tint = p.IconIndigo
	}
	ui.Row(c).Padding(3, 8).Radius(6).Gap(5).AlignItems(ui.Center).
		Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
		ui.Icon(c, icon).Size(12, 12).TextColor(tint)
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
	})
}

type addHostKindChoice struct {
	id    string
	label string
	icon  *ui.SVG
	tint  ui.Color
}

func isNetworkAddKind(kind string) bool {
	return kind == "ssh" || kind == "smb" || kind == "webdav" || kind == "netloc" || kind == "unc"
}

func (a *App) selectAddHostKind(kind string) {
	if a.addHostFormBusy() {
		return
	}
	if kind == "network" {
		if isNetworkAddKind(a.addHostKind) {
			return
		}
		kind = a.addHostNetworkKind
		if kind == "" {
			kind = "ssh"
		}
	}
	if kind == a.addHostKind {
		return
	}
	if a.addHostKind == "netloc" || a.addHostKind == "unc" {
		a.resetNetworkLocationState()
	}
	a.addHostKind = kind
	if isNetworkAddKind(kind) {
		if kind == "unc" {
			a.addHostNetworkKind = "netloc"
		} else {
			a.addHostNetworkKind = kind
		}
	}
	a.s3ProviderOpen = false
	a.addHostErr = ""
	switch kind {
	case "netloc":
		switch a.effectivePlatform() {
		case "darwin":
			a.connectServerRemember = true
		case "windows":
			a.mapDriveLetter = a.suggestWindowsDriveLetter()
			a.mapDrivePersistent = true
			a.mapDriveRemember = true
		}
	case "unc":
		a.openUNCInput = ""
		a.openUNCErr = ""
	}
}

func (a *App) viewAddKindCards(c *ui.Context) {
	p := a.palette
	choices := []addHostKindChoice{
		{"daemon", a.t("remote.daemon"), theme.IconConnect, p.IconCyan},
		{"s3", a.t("remote.object_storage"), theme.IconCloud, p.IconBlue},
		{"network", a.t("remote.network_location"), theme.IconNetworkDrive, p.AccentInfo},
	}
	current := a.addHostKind
	if isNetworkAddKind(current) {
		current = "network"
	}
	ui.RadioGroup(c, func() {
		for _, ch := range choices {
			cur := current
			if a.viewVerticalRadioCard(c, "add-host-kind:"+ch.id, &cur, ch.id, ch.icon, ch.label, ch.tint) {
				a.selectAddHostKind(ch.id)
			}
		}
	}).Row().FillWidth().Gap(8).Label(a.t("remote.kind_group"))
}

func (a *App) viewAddNetworkKindSelector(c *ui.Context) {
	p := a.palette
	locationLabelKey := "remote.connect_server_card"
	if a.effectivePlatform() == "windows" {
		locationLabelKey = "remote.map_drive_card"
	}
	choices := []addHostKindChoice{
		{"ssh", a.t("remote.ssh"), theme.IconTerminal, p.IconTeal},
		{"smb", a.t("remote.smb"), theme.IconServer, p.IconAmber},
		{"webdav", a.t("remote.webdav"), theme.IconGlobe, p.IconIndigo},
	}
	if a.osNetworkLocationSupported() {
		choices = append(choices, addHostKindChoice{
			"netloc", a.t(locationLabelKey), theme.IconNetworkDrive, p.AccentInfo,
		})
	}
	selected := a.addHostKind
	if selected == "unc" {
		selected = "netloc"
	}
	ui.Text(c, a.t("remote.network_kind_group")).FontSize(11).FontWeight(500).TextColor(p.TextMuted)
	ui.RadioGroup(c, func() {
		cur := selected
		for _, ch := range choices {
			curChoice := cur
			if a.viewCompactRadioCard(c, "add-network-kind:"+ch.id, &curChoice, ch.id, ch.icon, ch.label, ch.tint) {
				a.selectAddHostKind(ch.id)
			}
		}
	}).Row().FillWidth().Gap(8).Label(a.t("remote.network_kind_group"))
}

func (a *App) viewNetworkLocationModeSwitch(c *ui.Context, busy bool) {
	selected := "netloc"
	if a.addHostKind == "unc" {
		selected = "unc"
	}
	ui.RadioGroup(c, func() {
		cur := selected
		if a.viewCompactRadioCard(c, "add-location-mode:map", &cur, "netloc", theme.IconNetworkDrive, a.t("locations.map_title"), a.palette.AccentInfo) {
			a.selectAddHostKind("netloc")
		}
		if a.viewCompactRadioCard(c, "add-location-mode:unc", &cur, "unc", theme.IconFolder, a.t("locations.open_unc_title"), a.palette.IconBlue) {
			a.selectAddHostKind("unc")
		}
	}).Row().FillWidth().Gap(8).Label(a.t("remote.location_group"))
}

func (a *App) viewVerticalRadioCard(c *ui.Context, key string, selected *string, value string, icon *ui.SVG, label string, tint ui.Color) bool {
	p := a.palette
	active := *selected == value
	card := ui.RadioBase(c.Key(key), selected, value).
		Grow(1).MinWidth(0).Height(58).Radius(10).Padding(8, 4).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label(label).Disabled(a.addHostFormBusy())

	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetIcon := p.TextMuted
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
		targetIcon = tint
		targetText = p.TextPrimary
	} else if card.Hovered() && !a.addHostFormBusy() {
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
			ui.Text(c, label).FontSize(11.5).FontWeight(weight).TextColor(fg).SingleLine()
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
		Cursor(ui.CursorPointer).Label(label).Disabled(a.addHostFormBusy())

	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetIcon := p.TextMuted
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
		targetIcon = tint
		targetText = p.TextPrimary
	} else if card.Hovered() && !a.addHostFormBusy() {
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
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, spec.key, spec.label, spec.optional, spec.tip, spec.actionLabel, spec.actionIcon, spec.onAction)
		scope := a.glassScope(c)
		lg.TextField(c.Key("modal-field:"+spec.key), spec.val, lg.TextFieldOptions{
			Scope:       &scope,
			Label:       spec.label,
			Placeholder: spec.placeholder,
			FocusColor:  a.palette.AccentInfo,
			Disabled:    a.addHostBusy,
			Password:    spec.password,
		})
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
			btn := a.glassButton(c, "field-action:"+key, actionLabel, glassControlNeutral, actionIcon, true).
				Height(24).Padding(0, 6).Radius(12).Disabled(disabled)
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
	spec := modalFieldSpec{
		key:         "daemon-endpoint",
		label:       label,
		val:         &a.addHostEndpoint,
		placeholder: placeholder,
		tip:         tip,
	}
	if a.addHostMode == "add" && a.addHostKind == "daemon" {
		spec.actionLabel = a.t("remote.scan_phone")
		if a.pairingState != "" && a.pairingState != "creating" {
			spec.actionLabel = a.t("remote.scan_phone_again")
		}
		spec.actionIcon = theme.IconQRCode
		spec.onAction = a.startPhonePairing
	}
	a.viewModalField(c, spec)
	if a.addHostMode == "add" && a.addHostKind == "daemon" {
		a.viewPhonePairingPanel(c)
	}
}

func (a *App) viewSSHFormFields(c *ui.Context) {
	if a.addHostMode == "add" {
		a.viewSSHConfigImport(c)
	}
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

	a.viewModalField(c, modalFieldSpec{
		key:         "ssh-proxy-jump",
		label:       a.t("remote.proxy_jump"),
		val:         &a.addHostSSHProxyJump,
		placeholder: a.t("remote.proxy_jump_ph"),
		optional:    true,
		tip:         a.t("remote.proxy_jump_tip"),
	})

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

func (a *App) formFieldRow(c *ui.Context, label string, val *string, placeholder string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12.5).TextColor(p.TextSecondary).Width(104)
		scope := a.glassScope(c)
		lg.TextField(c.Key("form-field:"+label), val, lg.TextFieldOptions{
			Scope:       &scope,
			Label:       label,
			Placeholder: placeholder,
			FocusColor:  p.AccentInfo,
		}).Grow(1).MinWidth(0)
	})
}
