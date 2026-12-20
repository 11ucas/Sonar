package mainwin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) capacitySummaryText(total, free uint64) string {
	return a.tf("location.capacity_free_of", locations.FormatBytes(free), locations.FormatBytes(total))
}

func (a *App) capacityTooltipText(total, free uint64) string {
	used := locations.UsedBytes(total, free)
	return a.tf("location.capacity_tooltip", locations.FormatBytes(used), locations.FormatBytes(locations.ClampFreeBytes(total, free)), locations.FormatBytes(total))
}

func (a *App) networkErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	var ne *locations.NetworkError
	detail := ""
	if errors.As(err, &ne) {
		detail = ne.Detail
	}
	if detail == "" {
		detail = err.Error()
	}
	switch locations.NetworkErrorKindOf(err) {
	case locations.NetworkErrEmptyAddress:
		return a.t("locations.err_empty_address")
	case locations.NetworkErrUnsupportedProtocol:
		return a.tf("locations.err_unsupported_protocol", detail)
	case locations.NetworkErrMissingHost:
		return a.t("locations.err_missing_host")
	case locations.NetworkErrMissingShare:
		return a.t("locations.err_missing_share")
	case locations.NetworkErrEmbeddedPassword:
		return a.t("locations.err_embedded_password")
	case locations.NetworkErrInvalidAddress:
		return a.t("locations.err_invalid_address")
	case locations.NetworkErrInvalidDrive:
		return a.t("locations.err_invalid_drive")
	case locations.NetworkErrInvalidUNC:
		return a.t("locations.err_invalid_unc")
	case locations.NetworkErrAuthFailed:
		return a.t("locations.err_auth_failed")
	case locations.NetworkErrUnreachable:
		return a.t("locations.err_unreachable")
	case locations.NetworkErrNotFound:
		return a.t("locations.err_not_found")
	case locations.NetworkErrPermission:
		return a.t("locations.err_permission")
	case locations.NetworkErrTimeout:
		return a.t("locations.err_timeout")
	case locations.NetworkErrCanceled:
		return a.t("locations.err_canceled")
	case locations.NetworkErrCredentialConflict:
		return a.t("locations.err_credential_conflict")
	case locations.NetworkErrDriveInUse:
		return a.t("locations.err_drive_in_use")
	case locations.NetworkErrUnsupportedPlatform:
		return a.t("locations.err_unsupported_platform")
	default:
		return a.tf("locations.err_unknown", detail)
	}
}

func (a *App) showNetworkAlert(title, message string) {
	a.networkAlertTitle = title
	a.networkAlertMessage = message
	a.networkAlertOpen = true
}

func (a *App) credentialLoad(account string) (string, bool, error) {
	if a.networkCredLoadFn != nil {
		return a.networkCredLoadFn(account)
	}
	return locations.LoadNetworkCredential(nil, account)
}

func (a *App) credentialSave(account, secret string) error {
	if a.networkCredSaveFn != nil {
		return a.networkCredSaveFn(account, secret)
	}
	return locations.SaveNetworkCredential(nil, account, secret)
}

// OpenConnectServer opens the macOS Connect to Server modal (app menu entry).
func (a *App) OpenConnectServer() {
	if a.win != nil {
		a.win.Update(func() {
			a.openConnectServerModal()
		})
		a.win.Show()
		a.win.Focus()
		return
	}
	a.openConnectServerModal()
}

func (a *App) prepareConnectServerForm() {
	a.connectServerGen++
	if a.connectServerCancel != nil {
		a.connectServerCancel()
		a.connectServerCancel = nil
	}
	a.connectServerAddr = ""
	a.connectServerUser = ""
	a.connectServerPass = ""
	a.connectServerRemember = true
	a.connectServerErr = ""
	a.connectServerBusy = false
}

func (a *App) openConnectServerModal() {
	if a.effectivePlatform() != "darwin" {
		return
	}
	a.markWindowInteracted()
	a.prepareConnectServerForm()
	a.connectServerOpen = true
}

func (a *App) closeConnectServerModal() {
	a.connectServerGen++
	if a.connectServerCancel != nil {
		a.connectServerCancel()
		a.connectServerCancel = nil
	}
	a.connectServerOpen = false
	a.connectServerBusy = false
	a.connectServerPass = ""
	a.connectServerErr = ""
}

func (a *App) connectServerFormActive(fromAddLocation bool) bool {
	if a.connectServerOpen {
		return true
	}
	return fromAddLocation && a.addHostOpen && a.addHostOrigin == "location" && a.addHostKind == "connect-server"
}

func (a *App) submitConnectServer() {
	if a.connectServerBusy {
		return
	}
	fromAddLocation := a.addHostOpen && a.addHostOrigin == "location" && a.addHostKind == "connect-server"
	target, err := locations.ParseServerAddress(a.connectServerAddr)
	if err != nil {
		a.connectServerErr = a.networkErrorMessage(err)
		return
	}
	username := strings.TrimSpace(a.connectServerUser)
	if username == "" {
		username = target.User
	}
	password := a.connectServerPass
	remember := a.connectServerRemember
	account := locations.NetworkCredentialAccount(target, username)
	if password == "" && remember {
		if stored, ok, loadErr := a.credentialLoad(account); loadErr == nil && ok {
			password = stored
		}
	}
	a.connectServerErr = ""
	a.connectServerBusy = true
	a.connectServerGen++
	gen := a.connectServerGen
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.connectServerCancel = cancel
	connectFn := a.macConnectFn
	if connectFn == nil {
		connectFn = locations.MountMacServer
	}
	win := a.win
	go func() {
		res, mountErr := connectFn(ctx, target, username, password)
		cancel()
		var saveErr error
		if mountErr == nil && remember && password != "" {
			saveErr = a.credentialSave(account, password)
		}
		apply := func() {
			if gen != a.connectServerGen || !a.connectServerFormActive(fromAddLocation) {
				return
			}
			a.connectServerCancel = nil
			if mountErr != nil {
				a.connectServerErr = a.networkErrorMessage(mountErr)
				a.connectServerBusy = false
				if win != nil {
					win.Invalidate()
				}
				return
			}
			a.connectServerBusy = false
			if fromAddLocation {
				a.closeHostModal()
			} else {
				a.connectServerOpen = false
				a.connectServerAddr = ""
				a.connectServerUser = ""
				a.connectServerPass = ""
				a.connectServerErr = ""
				a.connectServerGen++
			}
			a.statusNote = a.tf("note.connected_server", target.DisplayURL())
			a.refreshMacLocationsAsync()
			if fromAddLocation {
				if t := a.curTab(); t != nil && res.MountPoint != "" {
					a.navigateTo(t, provider.LocalHostID, res.MountPoint, "")
				}
			} else if t := a.curTab(); t != nil && t.HostID == provider.LocalHostID && t.CategoryID == "" {
				a.navigateTo(t, provider.LocalHostID, res.MountPoint, "")
			}
			if saveErr != nil {
				a.showNetworkAlert(a.t("locations.alert_title"), a.tf("locations.keychain_save_failed", saveErr.Error()))
			}
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) suggestWindowsDriveLetter() string {
	used := make([]string, 0, len(a.platformLocations))
	for _, item := range a.platformLocations {
		if item.VolumeTag != "" {
			used = append(used, item.VolumeTag)
		}
	}
	return locations.NextAvailableWindowsDriveLetter(used)
}

func (a *App) windowsDriveInUse(drive string) bool {
	for _, item := range a.platformLocations {
		if item.VolumeTag != "" && strings.EqualFold(item.VolumeTag, drive) {
			return true
		}
	}
	return false
}

func (a *App) prepareMapDriveForm() {
	a.mapDriveGen++
	a.mapDriveLetter = a.suggestWindowsDriveLetter()
	a.mapDriveUNC = ""
	a.mapDriveUser = ""
	a.mapDrivePass = ""
	a.mapDrivePersistent = true
	a.mapDriveRemember = true
	a.mapDriveErr = ""
	a.mapDriveBusy = false
}

func (a *App) openMapDriveModal() {
	if a.effectivePlatform() != "windows" {
		return
	}
	a.markWindowInteracted()
	a.prepareMapDriveForm()
	a.mapDriveOpen = true
}

func (a *App) closeMapDriveModal() {
	a.mapDriveGen++
	a.mapDriveOpen = false
	a.mapDriveBusy = false
	a.mapDrivePass = ""
	a.mapDriveErr = ""
}

func (a *App) mapDriveFormActive(fromAddLocation bool) bool {
	if a.mapDriveOpen {
		return true
	}
	return fromAddLocation && a.addHostOpen && a.addHostOrigin == "location" && a.addHostKind == "map-drive"
}

func (a *App) submitMapDrive() {
	if a.mapDriveBusy {
		return
	}
	fromAddLocation := a.addHostOpen && a.addHostOrigin == "location" && a.addHostKind == "map-drive"
	req, err := locations.ValidateWindowsMapRequest(locations.WindowsMapRequest{
		Drive:      a.mapDriveLetter,
		UNC:        a.mapDriveUNC,
		Username:   a.mapDriveUser,
		Password:   a.mapDrivePass,
		Persistent: a.mapDrivePersistent,
	})
	if err != nil {
		a.mapDriveErr = a.networkErrorMessage(err)
		return
	}
	if a.windowsDriveInUse(req.Drive) {
		a.mapDriveErr = a.networkErrorMessage(&locations.NetworkError{Kind: locations.NetworkErrDriveInUse})
		return
	}
	remember := a.mapDriveRemember
	account := locations.WindowsCredentialKey(req.UNC, req.Username)
	if req.Password == "" && remember {
		if stored, ok, loadErr := a.credentialLoad(account); loadErr == nil && ok {
			req.Password = stored
		}
	}
	password := req.Password
	a.mapDriveErr = ""
	a.mapDriveBusy = true
	a.mapDriveGen++
	gen := a.mapDriveGen
	mapFn := a.platformMapDriveFn
	if mapFn == nil {
		mapFn = locations.MapWindowsNetworkDrive
	}
	win := a.win
	go func() {
		mapErr := mapFn(req)
		var saveErr error
		if mapErr == nil && remember && password != "" {
			saveErr = a.credentialSave(account, password)
		}
		apply := func() {
			if gen != a.mapDriveGen || !a.mapDriveFormActive(fromAddLocation) {
				return
			}
			if mapErr != nil {
				a.mapDriveErr = a.networkErrorMessage(mapErr)
				a.mapDriveBusy = false
				if win != nil {
					win.Invalidate()
				}
				return
			}
			a.mapDriveBusy = false
			if fromAddLocation {
				a.closeHostModal()
			} else {
				a.mapDriveOpen = false
				a.mapDriveLetter = ""
				a.mapDriveUNC = ""
				a.mapDriveUser = ""
				a.mapDrivePass = ""
				a.mapDriveErr = ""
				a.mapDriveGen++
			}
			a.statusNote = a.tf("note.mapped_drive", req.Drive, req.UNC)
			a.refreshPlatformLocationsAsync()
			if t := a.curTab(); t != nil {
				if fromAddLocation || (t.HostID == provider.LocalHostID && t.CategoryID == "") {
					a.navigateTo(t, provider.LocalHostID, req.Drive+"\\", "")
				}
			}
			if saveErr != nil {
				a.showNetworkAlert(a.t("locations.alert_title"), a.tf("locations.keychain_save_failed", saveErr.Error()))
			}
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) prepareOpenUNCForm() {
	a.openUNCInput = ""
	a.openUNCErr = ""
}

func (a *App) openUNCPathModal() {
	if a.effectivePlatform() != "windows" {
		return
	}
	a.markWindowInteracted()
	a.prepareOpenUNCForm()
	a.openUNCOpen = true
}

func (a *App) closeUNCPathModal() {
	a.openUNCOpen = false
	a.openUNCInput = ""
	a.openUNCErr = ""
}

func (a *App) submitOpenUNC() {
	fromAddLocation := a.addHostOpen && a.addHostOrigin == "location" && a.addHostKind == "open-unc"
	unc, err := locations.NormalizeWindowsUNC(a.openUNCInput)
	if err != nil {
		a.openUNCErr = a.networkErrorMessage(err)
		return
	}
	if fromAddLocation {
		a.closeHostModal()
	} else {
		a.openUNCOpen = false
		a.openUNCInput = ""
		a.openUNCErr = ""
	}
	if t := a.curTab(); t != nil {
		a.navigateTo(t, provider.LocalHostID, unc, "")
	}
}

func (a *App) disconnectPlatformDrive(item locations.Item) {
	if item.VolumeTag == "" {
		return
	}
	drive := item.VolumeTag
	label := a.locationDisplayLabel(item)
	fn := a.platformDisconnectFn
	if fn == nil {
		fn = locations.DisconnectWindowsNetworkDrive
	}
	win := a.win
	fallback := a.homeDir
	if fallback == "" {
		fallback = "/"
	}
	go func() {
		err := fn(drive)
		apply := func() {
			if err != nil {
				a.statusNote = a.tf("note.disconnect_failed", label, a.networkErrorMessage(err))
				a.showNetworkAlert(a.t("locations.alert_title"), a.tf("note.disconnect_failed", label, a.networkErrorMessage(err)))
			} else {
				a.statusNote = a.tf("note.disconnected_drive", label)
				a.redirectTabsLeavingWindowsDrive(drive+"\\", fallback)
				a.refreshPlatformLocationsAsync()
			}
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) ejectPlatformVolume(item locations.Item) {
	if item.Path == "" {
		return
	}
	label := a.locationDisplayLabel(item)
	fn := a.platformEjectFn
	if fn == nil {
		fn = locations.EjectWindowsVolume
	}
	win := a.win
	fallback := a.homeDir
	if fallback == "" {
		fallback = "/"
	}
	go func() {
		err := fn(item.Path)
		apply := func() {
			if err != nil {
				a.statusNote = a.tf("note.eject_drive_failed", label, a.networkErrorMessage(err))
				a.showNetworkAlert(a.t("locations.alert_title"), a.tf("note.eject_drive_failed", label, a.networkErrorMessage(err)))
			} else {
				a.statusNote = a.tf("note.ejected_drive", label)
				if item.VolumeTag != "" {
					a.redirectTabsLeavingWindowsDrive(item.VolumeTag+"\\", fallback)
				}
				a.refreshPlatformLocationsAsync()
			}
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) redirectTabsLeavingWindowsDrive(driveRoot, fallbackDir string) {
	if driveRoot == "" || fallbackDir == "" {
		return
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab.HostID != provider.LocalHostID {
			continue
		}
		if locations.PathWithinWindowsDrive(tab.Dir, driveRoot) {
			a.navigateTo(tab, provider.LocalHostID, fallbackDir, "")
		}
	}
}

func (a *App) viewSidebarLocationsHeader(c *ui.Context) {
	p := a.palette
	header := ui.Row(c.Key("sidebar:locations-header")).FillWidth().Padding(12, 8, 4, 8).AlignItems(ui.Center).Gap(4)
	header.Children(func() {
		ui.Text(c, a.t("sidebar.locations")).FontSize(11).FontWeight(500).TextColor(p.TextMuted).Grow(1)
		tip := a.t("locations.add_menu")
		addBtn := ui.Box(c.Key("sidebar:loc:add")).Size(20, 20).Radius(5).
			AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(tip)
		a.glassTooltip(c, addBtn, tip)
		if addBtn.Hovered() {
			addBtn.Background(p.BgHover)
		}
		addBtn.Children(func() {
			ui.Icon(c, theme.IconPlus).Size(12, 12).TextColor(p.TextMuted)
		})
		if addBtn.Clicked() {
			a.openAddLocationModal()
		}
	})
	header.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("locations.add_menu")).Chosen() {
			a.openAddLocationModal()
		}
		m.Separator()
		if m.Item(a.t("sidebar.refresh_locations")).Chosen() {
			a.refreshLocationsAsync()
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	}, a.contextMenuOptions())
}

func (a *App) viewNetworkModalField(c *ui.Context, key, label string, val *string, placeholder string, password bool, disabled bool, optional bool, tip string, onSubmit func()) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, key, label, optional, tip, "", nil, nil)
		field := ui.Row(c).FillWidth().Height(32).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
		field.Children(func() {
			inp := a.styledTextInput(c, val).Placeholder(placeholder).Disabled(disabled)
			if password {
				inp.Password()
			}
			if onSubmit != nil && inp.Submitted() && !disabled {
				onSubmit()
			}
		})
		a.highlightFocusedInputFrame(field)
	})
}

func (a *App) viewNetworkCheckbox(c *ui.Context, key, label, tip string, value *bool, disabled bool) {
	p := a.palette
	cb := ui.CheckboxBase(c.Key("chk:"+key), value).
		AlignItems(ui.Center).Gap(7).Padding(3, 2).Radius(5).
		Cursor(ui.CursorPointer).Label(label).Disabled(disabled)
	if tip != "" {
		a.glassTooltip(c, cb, tip)
	}
	checked := *value
	hovered := cb.Hovered() && !disabled
	boxBorder := p.BorderDefault
	if hovered {
		boxBorder = p.BorderStrong
	}
	fg := p.TextSecondary
	if checked || hovered {
		fg = p.TextPrimary
	}
	if disabled {
		fg = p.TextMuted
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
	})
}

func (a *App) viewNetworkModalError(c *ui.Context, message string) {
	if message == "" {
		return
	}
	p := a.palette
	ui.Box(c).FillWidth().Padding(9, 12).Radius(7).
		Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
		ui.Text(c, message).FontSize(11.5).TextColor(p.AccentDanger)
	})
}

func (a *App) viewNetworkModalFooter(c *ui.Context, cancelKey, cancelLabel string, cancelDisabled bool, cancel func(), submitKey, submitLabel string, submitDisabled bool, submit func()) {
	p := a.palette
	ui.Row(c).FillWidth().Padding(12, 20).AlignItems(ui.Center).Justify(ui.End).Gap(8).
		Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
		cancelBtn := ui.Box(c.Key(cancelKey)).Padding(7, 14).Radius(7).
			Background(p.BgActive).Border(1, p.BorderDefault).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(cancelLabel).
			Disabled(cancelDisabled)
		if cancelBtn.Hovered() && !cancelDisabled {
			cancelBtn.Border(1, p.BorderStrong)
		}
		cancelBtn.Children(func() {
			ui.Text(c, cancelLabel).FontSize(12.5).TextColor(p.TextSecondary)
		})
		if cancelBtn.Clicked() && !cancelDisabled {
			cancel()
		}
		okBtn := ui.Box(c.Key(submitKey)).Padding(7, 16).Radius(7).
			Background(p.TextPrimary).Cursor(ui.CursorPointer).
			Role(ui.RoleButton).Label(submitLabel).Disabled(submitDisabled)
		okBtn.Children(func() {
			ui.Text(c, submitLabel).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
		})
		if okBtn.Clicked() && !submitDisabled {
			submit()
		}
	})
}

func (a *App) viewConnectServerFields(c *ui.Context, busy bool) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		a.viewNetworkModalField(c, "connect-addr", a.t("locations.connect_addr"), &a.connectServerAddr,
			a.t("locations.connect_addr_ph"), false, busy, false, a.t("locations.connect_addr_tip"), a.submitConnectServer)
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.viewNetworkModalField(c, "connect-user", a.t("remote.username"), &a.connectServerUser,
					a.t("remote.username_ph"), false, busy, true, "", a.submitConnectServer)
			})
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.viewNetworkModalField(c, "connect-pass", a.t("remote.password"), &a.connectServerPass,
					a.t("remote.password_ph"), true, busy, true, "", a.submitConnectServer)
			})
		})
		a.viewNetworkCheckbox(c, "connect-remember", a.t("locations.connect_remember"), "", &a.connectServerRemember, busy)
		a.viewNetworkModalError(c, a.connectServerErr)
	})
}

func (a *App) viewMapDriveFields(c *ui.Context, busy bool) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Width(112).Children(func() {
				a.viewNetworkModalField(c, "map-drive-letter", a.t("locations.map_drive_letter"), &a.mapDriveLetter,
					"Z:", false, busy, false, "", a.submitMapDrive)
			})
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.viewNetworkModalField(c, "map-unc", a.t("locations.map_unc"), &a.mapDriveUNC,
					a.t("locations.map_unc_ph"), false, busy, false, "", a.submitMapDrive)
			})
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.viewNetworkModalField(c, "map-user", a.t("remote.username"), &a.mapDriveUser,
					a.t("remote.username_ph"), false, busy, true, "", a.submitMapDrive)
			})
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.viewNetworkModalField(c, "map-pass", a.t("remote.password"), &a.mapDrivePass,
					a.t("remote.password_ph"), true, busy, true, "", a.submitMapDrive)
			})
		})
		ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center).Children(func() {
			a.viewNetworkCheckbox(c, "map-persistent", a.t("locations.map_persistent"), "", &a.mapDrivePersistent, busy)
			a.viewNetworkCheckbox(c, "map-remember", a.t("locations.map_remember"), "", &a.mapDriveRemember, busy)
		})
		a.viewNetworkModalError(c, a.mapDriveErr)
	})
}

func (a *App) viewOpenUNCFields(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		a.viewNetworkModalField(c, "open-unc", a.t("locations.map_unc"), &a.openUNCInput,
			a.t("locations.open_unc_ph"), false, false, false, "", a.submitOpenUNC)
		a.viewNetworkModalError(c, a.openUNCErr)
	})
}

func (a *App) viewConnectServerModal(c *ui.Context) {
	p := a.palette
	busy := a.connectServerBusy
	ui.Column(c).Width(520).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconNetworkDrive).Size(14, 14).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("locations.connect_title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "connect-server-close", false, a.closeConnectServerModal)
		})
		ui.Column(c).FillWidth().Padding(14, 20).Gap(10).Children(func() {
			a.viewConnectServerFields(c, busy)
		})
		submitLabel := a.t("locations.connect_btn")
		if busy {
			submitLabel = a.t("locations.connecting")
		}
		a.viewNetworkModalFooter(c, "connect-cancel", a.t("dialog.cancel"), false, a.closeConnectServerModal,
			"connect-submit", submitLabel, busy, a.submitConnectServer)
	})
}

func (a *App) viewMapDriveModal(c *ui.Context) {
	p := a.palette
	busy := a.mapDriveBusy
	ui.Column(c).Width(540).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconNetworkDrive).Size(14, 14).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("locations.map_title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "map-drive-close", false, a.closeMapDriveModal)
		})
		ui.Column(c).FillWidth().Padding(14, 20).Gap(10).Children(func() {
			a.viewMapDriveFields(c, busy)
		})
		submitLabel := a.t("locations.map_btn")
		if busy {
			submitLabel = a.t("locations.mapping")
		}
		a.viewNetworkModalFooter(c, "map-cancel", a.t("dialog.cancel"), false, a.closeMapDriveModal,
			"map-submit", submitLabel, busy, a.submitMapDrive)
	})
}

func (a *App) viewOpenUNCModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(480).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconNetworkDrive).Size(14, 14).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("locations.open_unc_title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "open-unc-close", false, a.closeUNCPathModal)
		})
		ui.Column(c).FillWidth().Padding(14, 20).Gap(10).Children(func() {
			a.viewOpenUNCFields(c)
		})
		a.viewNetworkModalFooter(c, "open-unc-cancel", a.t("dialog.cancel"), false, a.closeUNCPathModal,
			"open-unc-submit", a.t("locations.open_btn"), false, a.submitOpenUNC)
	})
}

func (a *App) viewNetworkAlertModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(440).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentDanger.Alpha(0.14)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconWarning).Size(17, 17).TextColor(p.AccentDanger)
			})
			ui.Text(c, a.networkAlertTitle).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
		})
		ui.Text(c, a.networkAlertMessage).FontSize(12.5).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			okBtn := a.glassActionButton(c, "network-alert:ok", a.t("locations.ok"), glassControlAccent)
			if okBtn.Clicked() {
				a.networkAlertOpen = false
			}
		})
	})
}
