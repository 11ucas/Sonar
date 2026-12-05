package mainwin

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) openAddHostModal() {
	a.resetHostModal("daemon", false, "")
}

func (a *App) openAddHostModalFromSettings() {
	a.resetHostModal("daemon", true, "")
}

func (a *App) openEditHostModal(hostID provider.HostID) {
	state, err := a.eng.GetHostEditState(context.Background(), hostID)
	if err != nil {
		a.statusNote = err.Error()
		return
	}
	a.resetHostModal(state.Device.Kind, true, hostID)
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
		}
	default:
		a.statusNote = "unsupported host kind: " + state.Device.Kind
		return
	}
	a.addHostOpen = true
}

func (a *App) resetHostModal(kind string, fromSettings bool, editID provider.HostID) {
	a.addHostOpen = true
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
	a.s3Config = s3prov.Config{Region: "us-east-1", ConditionalWrites: true}
	a.s3Credentials = s3prov.Credentials{}
	a.s3Preset = "aws"
	a.s3R2Advanced = false
	a.s3R2Temporary = false
}

func (a *App) closeHostModal() {
	a.addHostOpen = false
	a.addHostBusy = false
	a.addHostCode = ""
	a.addHostSSHPass = ""
	a.addHostSSHClearPass = false
	a.s3Credentials = s3prov.Credentials{}
}

func (a *App) completeHostAdd(hostID provider.HostID, homeDir string) {
	fromSettings := a.addHostFromSettings
	a.closeHostModal()
	a.refreshSettingsDevices()
	if !fromSettings {
		a.SelectDevice(hostID, homeDir)
	}
}

func (a *App) submitAddHost() {
	if a.addHostBusy {
		return
	}
	a.addHostErr = ""
	if a.addHostMode == "edit" {
		a.submitEditHost()
		return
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
			a.refreshSettingsDevices()
			a.statusNote = a.tf("note.host_updated", hostName)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) syncRemoteSnapshotAsync(hostID provider.HostID, name string) {
	a.statusNote = a.tf("note.syncing_snapshot", name)
	go func() {
		n, err := a.eng.SyncHostSnapshot(context.Background(), hostID)
		finish := func() {
			if err != nil {
				a.statusNote = a.tf("note.snapshot_failed", err.Error())
				return
			}
			a.statusNote = a.tf("note.snapshot_cached", n, name)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) removeRemoteHost(hostID provider.HostID, name string) {
	if err := a.eng.RemoveHost(context.Background(), hostID); err != nil {
		a.statusNote = a.tf("note.remove_host_failed", err.Error())
		return
	}
	a.statusNote = a.tf("note.removed_host", name)
}

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette
	titleKey := "remote.title"
	if a.addHostMode == "edit" {
		titleKey = "remote.edit_title"
	}

	ui.Column(c).Width(520).Background(p.BgElevated).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(14, 18).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconDevice).Size(16, 16).TextColor(p.IconCyan)
			ui.Text(c, a.t(titleKey)).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			if a.addHostMode == "edit" {
				a.viewDeviceKindBadge(c, a.addHostKind)
			} else {
				ui.Row(c).Padding(2).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
					if a.segBtn(c, "add-host-kind", "daemon", a.t("remote.daemon"), a.addHostKind == "daemon").Clicked() && !a.addHostBusy {
						a.addHostKind = "daemon"
						a.addHostErr = ""
					}
					if a.segBtn(c, "add-host-kind", "s3", "S3", a.addHostKind == "s3").Clicked() && !a.addHostBusy {
						a.addHostKind, a.addHostErr = "s3", ""
					}
					if a.segBtn(c, "add-host-kind", "ssh", a.t("remote.ssh"), a.addHostKind == "ssh").Clicked() && !a.addHostBusy {
						a.addHostKind = "ssh"
						a.addHostErr = ""
					}
				})
			}
		})

		// Body
		ui.Column(c).FillWidth().Padding(16, 18).Gap(11).Children(func() {
			if a.addHostKind == "daemon" {
				if a.addHostMode == "edit" {
					a.formFieldRow(c, a.t("remote.display_name"), &a.addHostName, a.t("remote.display_name_ph"))
				}
				if a.addHostIsRelay && a.addHostMode == "edit" {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, a.t("remote.connect_url")).FontSize(12.5).TextColor(p.TextSecondary).Width(104)
						ui.Text(c, a.addHostEndpoint).Font("DejaVu Sans Mono").FontSize(10).
							TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
					})
				} else {
					label := a.t("remote.connect_url")
					placeholder := a.t("remote.connect_url_ph")
					if a.addHostMode == "edit" && !a.addHostIsRelay {
						label = a.t("remote.endpoint")
						placeholder = a.t("remote.endpoint_ph")
					}
					a.formFieldRow(c, label, &a.addHostEndpoint, placeholder)
				}
				ui.Box(c).FillWidth().Padding(8, 10).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					hintKey := "remote.connect_hint"
					if a.addHostMode == "edit" {
						hintKey = "remote.connect_edit_hint"
						if !a.addHostIsRelay {
							hintKey = "remote.daemon_edit_hint"
						}
					}
					ui.Text(c, a.t(hintKey)).
						FontSize(11).TextColor(p.TextMuted)
				})
			} else if a.addHostKind == "s3" {
				a.formFieldRow(c, a.t("remote.display_name"), &a.addHostName, a.t("remote.display_name_ph"))
				a.viewS3ConnectionFields(c)
			} else {
				a.formFieldRow(c, a.t("remote.display_name"), &a.addHostName, a.t("remote.display_name_ph"))
				a.formFieldRow(c, a.t("remote.host_port"), &a.addHostEndpoint, a.t("remote.host_port_ph"))
				a.formFieldRow(c, a.t("remote.username"), &a.addHostSSHUser, a.t("remote.username_ph"))
				a.formFieldRow(c, a.t("remote.private_key"), &a.addHostSSHKey, a.t("remote.private_key_ph"))
				passwordPlaceholder := a.t("remote.password_ph")
				if a.addHostMode == "edit" && a.addHostSSHHasPassword {
					passwordPlaceholder = a.t("remote.password_saved")
				}
				a.formFieldRow(c, a.t("remote.password"), &a.addHostSSHPass, passwordPlaceholder)
				if a.addHostSSHPass != "" {
					a.addHostSSHClearPass = false
				}
				if a.addHostMode == "edit" && a.addHostSSHHasPassword {
					if next, changed := a.viewSwitch(c, "switch:ssh-clear-pass", a.t("remote.clear_password"), a.addHostSSHClearPass); changed {
						a.addHostSSHClearPass = next
						if next {
							a.addHostSSHPass = ""
						}
					}
				}
				a.formFieldRow(c, a.t("remote.root_path"), &a.addHostSSHRoot, a.t("remote.root_path_ph"))
			}

			if a.addHostErr != "" {
				ui.Text(c, a.addHostErr).FontSize(11.5).TextColor(p.AccentDanger)
			}
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Gap(8).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			if a.eng.Identity != nil {
				ui.Text(c, a.tf("remote.device_id", a.eng.Identity.ShortID)).Font("DejaVu Sans Mono").FontSize(11).TextColor(p.TextMuted)
			}
			ui.Spacer(c)
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() && !a.addHostBusy {
				a.closeHostModal()
			}
			ctaLabel := a.t("remote.pair_connect")
			switch a.addHostKind {
			case "daemon":
				ctaLabel = a.t("remote.connect")
			case "ssh":
				ctaLabel = a.t("remote.connect_ssh")
			case "s3":
				ctaLabel = a.t("remote.connect_s3")
			}
			if a.addHostMode == "edit" {
				ctaLabel = a.t("remote.save_changes")
			}
			if a.addHostBusy {
				if a.addHostMode == "edit" {
					ctaLabel = a.t("remote.saving")
				} else {
					ctaLabel = a.t("remote.connecting")
				}
			}
			okBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, ctaLabel).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() && !a.addHostBusy {
				a.submitAddHost()
			}
		})
	})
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

func (a *App) prepareS3Config() (s3prov.Config, bool) {
	cfg := a.s3Config
	cfg.Name = strings.TrimSpace(a.addHostName)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Profile = strings.TrimSpace(cfg.Profile)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if a.s3Preset != "aws" && cfg.Endpoint == "" {
		a.addHostErr = a.t("remote.err_endpoint")
		return cfg, false
	}
	if a.s3Preset == "r2" {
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
	if a.s3Preset == "r2" && cfg.Manual {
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
	endpoint := strings.ToLower(strings.TrimSpace(cfg.Endpoint))
	if strings.Contains(endpoint, ".r2.cloudflarestorage.com") {
		return "r2"
	}
	if endpoint != "" {
		return "custom"
	}
	return "aws"
}

func (a *App) viewS3ConnectionFields(c *ui.Context) {
	cfg := &a.s3Config
	ui.Row(c).Gap(5).Children(func() {
		for _, choice := range []struct{ id, label, region string }{
			{"aws", "AWS S3", "us-east-1"},
			{"r2", "Cloudflare R2", "auto"},
			{"custom", a.t("s3.custom"), "us-east-1"},
		} {
			if a.segBtn(c, "s3-preset", choice.id, choice.label, a.s3Preset == choice.id).Clicked() && !a.addHostBusy {
				if choice.id == "r2" && a.s3Preset != "r2" && a.addHostMode == "add" {
					cfg.Manual = true
				}
				a.s3Preset, cfg.Region = choice.id, choice.region
				cfg.Endpoint = ""
				cfg.PathStyle = choice.id != "aws"
				cfg.ConditionalWrites = choice.id != "custom"
			}
		}
	})
	a.formFieldRow(c, a.t("s3.bucket"), &cfg.Bucket, "my-bucket")
	a.formFieldRow(c, a.t("s3.prefix"), &cfg.Prefix, "photos/")
	r2 := a.s3Preset == "r2"
	if r2 {
		a.formFieldRow(c, "S3 API Endpoint", &cfg.Endpoint, "https://<account-id>.r2.cloudflarestorage.com")
		a.s3Toggle(c, "r2-advanced", a.t("s3.r2_advanced"), &a.s3R2Advanced)
	}
	if !r2 || a.s3R2Advanced {
		regionPlaceholder := "us-east-1"
		if r2 {
			regionPlaceholder = "auto"
		}
		a.formFieldRow(c, a.t("s3.region"), &cfg.Region, regionPlaceholder)
	}
	if a.s3Preset == "custom" {
		a.formFieldRow(c, "Endpoint", &cfg.Endpoint, "https://…")
	}
	ui.Row(c).Gap(5).Children(func() {
		if !r2 || a.s3R2Advanced {
			a.s3Toggle(c, "path-style", a.t("s3.path_style"), &cfg.PathStyle)
		}
		a.s3Toggle(c, "read-only", a.t("s3.read_only"), &cfg.ReadOnly)
		if a.s3Preset == "custom" {
			a.s3Toggle(c, "conditional", a.t("s3.conditional"), &cfg.ConditionalWrites)
		}
	})
	ui.Row(c).Gap(5).Children(func() {
		if a.segBtn(c, "s3-auth", "profile", "AWS Profile", !cfg.Manual).Clicked() && !a.addHostBusy {
			cfg.Manual = false
		}
		if a.segBtn(c, "s3-auth", "manual", a.t("s3.manual"), cfg.Manual).Clicked() && !a.addHostBusy {
			cfg.Manual = true
		}
	})
	if cfg.Manual {
		accessPlaceholder := ""
		secretPlaceholder := ""
		tokenPlaceholder := ""
		if a.addHostMode == "edit" && a.addHostS3HasCredentials {
			accessPlaceholder = a.t("remote.keep_credentials")
			secretPlaceholder = a.t("remote.keep_credentials")
			tokenPlaceholder = a.t("remote.keep_credentials")
		}
		accessLabel, secretLabel := "Access Key", "Secret Key"
		if r2 {
			accessLabel, secretLabel = "Access Key ID", "Secret Access Key"
		}
		a.formFieldRow(c, accessLabel, &a.s3Credentials.AccessKey, accessPlaceholder)
		a.s3SecretField(c, secretLabel, &a.s3Credentials.SecretKey, secretPlaceholder)
		if r2 {
			ui.Text(c, a.t("s3.r2_api_token_hint")).FontSize(12).TextColor(a.palette.TextSecondary)
			a.s3Toggle(c, "r2-temporary", a.t("s3.r2_temporary"), &a.s3R2Temporary)
			tokenPlaceholder = a.t("s3.r2_session_token_hint")
		}
		if !r2 || a.s3R2Temporary {
			a.s3SecretField(c, "Session Token", &a.s3Credentials.SessionToken, tokenPlaceholder)
		}
	} else {
		a.formFieldRow(c, "AWS Profile", &cfg.Profile, "default")
	}
}

func (a *App) s3Toggle(c *ui.Context, id, label string, value *bool) {
	if a.segBtn(c, "s3-options", id, label, *value).Clicked() && !a.addHostBusy {
		*value = !*value
	}
}

func (a *App) s3SecretField(c *ui.Context, label string, value *string, placeholder string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, label).Width(104).FontSize(12.5).TextColor(p.TextSecondary)
		field := ui.Row(c).Grow(1).Height(32).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
		field.Children(func() {
			a.styledTextInput(c, value).Password().Placeholder(placeholder)
		})
		a.highlightFocusedInputFrame(field)
	})
}
