package mainwin

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/config"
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
			a.addHostSSHProxyJump = state.SSH.ProxyJump
			a.addHostSSHHasPassword = state.HasSSHPassword
		}
	case "smb":
		if state.Network != nil {
			a.addHostName = state.Network.Name
			a.addHostSMBAddr = state.Network.Address
			if state.Network.Port > 0 {
				a.addHostSMBPort = strconv.Itoa(state.Network.Port)
			}
			a.addHostSMBShare = state.Network.Share
			a.addHostSMBRoot = state.Network.RootDir
			a.addHostSMBUser = state.Network.Username
			a.addHostSMBPass = ""
			a.addHostSMBDomain = state.NetworkDomain
			a.addHostSMBHasPassword = state.HasNetworkPassword
			a.addHostSMBClearPass = false
		}
	case "webdav":
		if state.Network != nil {
			a.addHostName = state.Network.Name
			a.addHostWebDAVURL = state.Network.Address
			a.addHostWebDAVRoot = state.Network.RootDir
			a.addHostWebDAVUser = state.Network.Username
			a.addHostWebDAVPass = ""
			a.addHostWebDAVToken = ""
			a.addHostWebDAVAuth = state.Network.AuthMethod
			if a.addHostWebDAVAuth != config.NetworkAuthToken {
				a.addHostWebDAVAuth = config.NetworkAuthPassword
			}
			a.addHostWebDAVHasPassword = state.HasNetworkPassword
			a.addHostWebDAVHasToken = state.HasNetworkBearerToken
			a.addHostWebDAVClearCred = false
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
	a.cancelPhonePairing()
	a.resetSSHConfigCache()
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
	a.addHostSSHProxyJump = ""
	a.addHostSSHImportAlias = ""
	a.addHostSSHKeyPassphrase = ""
	a.addHostSSHKeyPersist = false
	a.addHostSSHHasPassword = false
	a.addHostSSHClearPass = false
	a.addHostSMBAddr = ""
	a.addHostSMBPort = ""
	a.addHostSMBShare = ""
	a.addHostSMBRoot = ""
	a.addHostSMBUser = ""
	a.addHostSMBPass = ""
	a.addHostSMBDomain = ""
	a.addHostSMBHasPassword = false
	a.addHostSMBClearPass = false
	a.addHostWebDAVURL = ""
	a.addHostWebDAVRoot = ""
	a.addHostWebDAVUser = ""
	a.addHostWebDAVPass = ""
	a.addHostWebDAVToken = ""
	a.addHostWebDAVAuth = config.NetworkAuthPassword
	a.addHostWebDAVHasPassword = false
	a.addHostWebDAVHasToken = false
	a.addHostWebDAVClearCred = false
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
	a.cancelPhonePairing()
	a.addHostOpen = false
	a.addHostBusy = false
	a.addHostPickingKey = false
	a.addHostCode = ""
	a.addHostSSHPass = ""
	a.addHostSSHClearPass = false
	a.addHostSSHImportAlias = ""
	a.addHostSSHKeyPassphrase = ""
	a.addHostSSHKeyPersist = false
	a.addHostSMBPass = ""
	a.addHostSMBClearPass = false
	a.addHostWebDAVPass = ""
	a.addHostWebDAVToken = ""
	a.addHostWebDAVClearCred = false
	a.s3ProviderOpen = false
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
	if a.addHostKind == "smb" {
		a.submitAddSMBHost()
		return
	}
	if a.addHostKind == "webdav" {
		a.submitAddWebDAVHost()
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
		Name:          name,
		Addr:          endpoint,
		User:          user,
		KeyPath:       strings.TrimSpace(a.addHostSSHKey),
		Password:      strings.TrimSpace(a.addHostSSHPass),
		ProxyJump:     strings.TrimSpace(a.addHostSSHProxyJump),
		RootDir:       strings.TrimSpace(a.addHostSSHRoot),
		KeyPassphrase: a.addHostSSHKeyPassphrase,
	}
	a.addHostBusy = true
	go func() {
		sp, err := a.eng.AddSSHHost(context.Background(), cfg)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				if challenge := newSSHHostKeyChallenge(err); challenge != nil {
					a.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
						a.submitAddHost()
					})
					return
				}
				if a.handleSSHAuthPrompt(err, a.applyAddHostKeyPassphrase, a.submitAddHost) {
					return
				}
				a.addHostErr = err.Error()
				return
			}
			a.statusNote = a.tf("note.connected_ssh", sp.DisplayName())
			if a.eng.SSHPasswordSessionOnly(sp.HostID()) {
				a.statusNote = a.t("remote.ssh_password_session_only")
			}
			a.persistAddHostKeyPassphrase()
			a.completeHostAdd(sp.HostID(), sp.HomeDir())
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func rootHasParentTraversal(root string) bool {
	slash := strings.ReplaceAll(strings.TrimSpace(root), "\\", "/")
	for _, segment := range strings.Split(slash, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func (a *App) parseNetworkHostPort(raw string) (int, bool) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return 0, true
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		a.addHostErr = a.t("remote.err_port")
		return 0, false
	}
	return port, true
}

func (a *App) validateSMBHostInput(host config.NetworkHost) bool {
	if strings.TrimSpace(host.Address) == "" {
		a.addHostErr = a.t("remote.err_smb_addr")
		return false
	}
	if strings.Contains(host.Address, "://") {
		a.addHostErr = a.t("remote.err_smb_addr")
		return false
	}
	share := strings.TrimSpace(host.Share)
	if share == "" {
		a.addHostErr = a.t("remote.err_smb_share")
		return false
	}
	if strings.ContainsAny(share, "/\\\x00") {
		a.addHostErr = a.t("remote.err_smb_share_invalid")
		return false
	}
	if rootHasParentTraversal(host.RootDir) {
		a.addHostErr = a.t("remote.err_root_invalid")
		return false
	}
	return true
}

func (a *App) validateWebDAVHostInput(host config.NetworkHost) bool {
	raw := strings.TrimSpace(host.Address)
	if raw == "" {
		a.addHostErr = a.t("remote.err_webdav_url")
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		a.addHostErr = a.t("remote.err_webdav_url")
		return false
	}
	if u.User != nil {
		a.addHostErr = a.t("remote.err_webdav_url_creds")
		return false
	}
	if rootHasParentTraversal(host.RootDir) {
		a.addHostErr = a.t("remote.err_root_invalid")
		return false
	}
	return true
}

func (a *App) prepareSMBHost() (config.NetworkHost, config.NetworkCredentials, bool) {
	port, ok := a.parseNetworkHostPort(a.addHostSMBPort)
	if !ok {
		return config.NetworkHost{}, config.NetworkCredentials{}, false
	}
	host := config.NetworkHost{
		Protocol:   config.NetworkProtocolSMB,
		Name:       strings.TrimSpace(a.addHostName),
		Address:    strings.TrimSpace(a.addHostSMBAddr),
		Port:       port,
		RootDir:    strings.TrimSpace(a.addHostSMBRoot),
		Share:      strings.TrimSpace(a.addHostSMBShare),
		Username:   strings.TrimSpace(a.addHostSMBUser),
		AuthMethod: config.NetworkAuthPassword,
	}
	if !a.validateSMBHostInput(host) {
		return config.NetworkHost{}, config.NetworkCredentials{}, false
	}
	creds := config.NetworkCredentials{
		Password: strings.TrimSpace(a.addHostSMBPass),
		Domain:   strings.TrimSpace(a.addHostSMBDomain),
	}
	return host, creds, true
}

func (a *App) prepareSMBUpdate() (config.NetworkHost, engine.NetworkCredentialUpdate, bool) {
	host, creds, ok := a.prepareSMBHost()
	if !ok {
		return config.NetworkHost{}, engine.NetworkCredentialUpdate{}, false
	}
	host.HostID = string(a.addHostEditID)
	update := engine.NetworkCredentialUpdate{Credentials: config.NetworkCredentials{Domain: creds.Domain}}
	switch {
	case creds.Password != "":
		update.Mode = engine.SecretReplace
		update.Credentials.Password = creds.Password
	case a.addHostSMBClearPass:
		update.Mode = engine.SecretClear
	case a.addHostSMBHasPassword:
		update.Mode = engine.SecretKeep
	default:
		update.Mode = engine.SecretReplace
	}
	return host, update, true
}

func (a *App) prepareWebDAVHost() (config.NetworkHost, config.NetworkCredentials, bool) {
	auth := strings.TrimSpace(a.addHostWebDAVAuth)
	if auth != config.NetworkAuthToken {
		auth = config.NetworkAuthPassword
	}
	host := config.NetworkHost{
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       strings.TrimSpace(a.addHostName),
		Address:    strings.TrimSpace(a.addHostWebDAVURL),
		RootDir:    strings.TrimSpace(a.addHostWebDAVRoot),
		Username:   strings.TrimSpace(a.addHostWebDAVUser),
		AuthMethod: auth,
	}
	if !a.validateWebDAVHostInput(host) {
		return config.NetworkHost{}, config.NetworkCredentials{}, false
	}
	var creds config.NetworkCredentials
	if auth == config.NetworkAuthToken {
		token := strings.TrimSpace(a.addHostWebDAVToken)
		if token == "" {
			a.addHostErr = a.t("remote.err_webdav_token")
			return config.NetworkHost{}, config.NetworkCredentials{}, false
		}
		creds.BearerToken = token
	} else {
		creds.Password = strings.TrimSpace(a.addHostWebDAVPass)
	}
	return host, creds, true
}

func (a *App) prepareWebDAVUpdate() (config.NetworkHost, engine.NetworkCredentialUpdate, bool) {
	host, creds, ok := a.prepareWebDAVUpdateBase()
	if !ok {
		return config.NetworkHost{}, engine.NetworkCredentialUpdate{}, false
	}
	update := engine.NetworkCredentialUpdate{}
	if host.AuthMethod == config.NetworkAuthToken {
		switch {
		case creds.BearerToken != "":
			update.Mode = engine.SecretReplace
			update.Credentials.BearerToken = creds.BearerToken
		case a.addHostWebDAVClearCred:
			update.Mode = engine.SecretClear
			host.AuthMethod = config.NetworkAuthPassword
		case a.addHostWebDAVHasToken:
			update.Mode = engine.SecretKeep
		default:
			a.addHostErr = a.t("remote.err_webdav_token")
			return config.NetworkHost{}, engine.NetworkCredentialUpdate{}, false
		}
	} else {
		switch {
		case creds.Password != "":
			update.Mode = engine.SecretReplace
			update.Credentials.Password = creds.Password
		case a.addHostWebDAVClearCred:
			update.Mode = engine.SecretClear
		case a.addHostWebDAVHasPassword:
			update.Mode = engine.SecretKeep
		default:
			update.Mode = engine.SecretReplace
		}
	}
	return host, update, true
}

func (a *App) prepareWebDAVUpdateBase() (config.NetworkHost, config.NetworkCredentials, bool) {
	auth := strings.TrimSpace(a.addHostWebDAVAuth)
	if auth != config.NetworkAuthToken {
		auth = config.NetworkAuthPassword
	}
	host := config.NetworkHost{
		HostID:     string(a.addHostEditID),
		Protocol:   config.NetworkProtocolWebDAV,
		Name:       strings.TrimSpace(a.addHostName),
		Address:    strings.TrimSpace(a.addHostWebDAVURL),
		RootDir:    strings.TrimSpace(a.addHostWebDAVRoot),
		Username:   strings.TrimSpace(a.addHostWebDAVUser),
		AuthMethod: auth,
	}
	if !a.validateWebDAVHostInput(host) {
		return config.NetworkHost{}, config.NetworkCredentials{}, false
	}
	var creds config.NetworkCredentials
	if auth == config.NetworkAuthToken {
		creds.BearerToken = strings.TrimSpace(a.addHostWebDAVToken)
	} else {
		creds.Password = strings.TrimSpace(a.addHostWebDAVPass)
	}
	return host, creds, true
}

func (a *App) submitAddSMBHost() {
	host, creds, ok := a.prepareSMBHost()
	if !ok {
		return
	}
	a.addHostBusy = true
	go func() {
		p, err := a.eng.AddNetworkHost(context.Background(), host, creds)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			a.statusNote = a.tf("note.connected_smb", p.DisplayName())
			if a.eng.NetworkCredentialsSessionOnly(p.HostID()) {
				a.statusNote = a.t("remote.credentials_session_only")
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

func (a *App) submitAddWebDAVHost() {
	host, creds, ok := a.prepareWebDAVHost()
	if !ok {
		return
	}
	a.addHostBusy = true
	go func() {
		p, err := a.eng.AddNetworkHost(context.Background(), host, creds)
		finish := func() {
			a.addHostBusy = false
			if err != nil {
				a.addHostErr = err.Error()
				return
			}
			a.statusNote = a.tf("note.connected_webdav", p.DisplayName())
			if a.eng.NetworkCredentialsSessionOnly(p.HostID()) {
				a.statusNote = a.t("remote.credentials_session_only")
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
			Name:          name,
			Addr:          endpoint,
			User:          user,
			KeyPath:       strings.TrimSpace(a.addHostSSHKey),
			Password:      strings.TrimSpace(a.addHostSSHPass),
			ProxyJump:     strings.TrimSpace(a.addHostSSHProxyJump),
			RootDir:       strings.TrimSpace(a.addHostSSHRoot),
			KeyPassphrase: a.addHostSSHKeyPassphrase,
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateSSHHost(ctx, a.addHostEditID, cfg, password)
			if err != nil {
				return "", err
			}
			return updated.DisplayName(), nil
		}
	case "smb":
		host, update, ok := a.prepareSMBUpdate()
		if !ok {
			return
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateNetworkHost(ctx, a.addHostEditID, host, update)
			if err != nil {
				return "", err
			}
			return updated.DisplayName(), nil
		}
	case "webdav":
		host, update, ok := a.prepareWebDAVUpdate()
		if !ok {
			return
		}
		run = func(ctx context.Context) (string, error) {
			updated, err := a.eng.UpdateNetworkHost(ctx, a.addHostEditID, host, update)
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
				if challenge := newSSHHostKeyChallenge(err); challenge != nil {
					a.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
						a.submitEditHost()
					})
					return
				}
				if a.handleSSHAuthPrompt(err, a.applyAddHostKeyPassphrase, a.submitEditHost) {
					return
				}
				a.addHostErr = err.Error()
				return
			}
			if hostName == "" {
				hostName = name
			}
			sessionOnlyPassword := a.addHostKind == "ssh" && a.eng.SSHPasswordSessionOnly(a.addHostEditID)
			sessionOnlyNetwork := (a.addHostKind == "smb" || a.addHostKind == "webdav") &&
				a.eng.NetworkCredentialsSessionOnly(a.addHostEditID)
			a.persistAddHostKeyPassphrase()
			a.closeHostModal()
			a.refreshSettingsDevices()
			a.statusNote = a.tf("note.host_updated", hostName)
			if sessionOnlyPassword {
				a.statusNote = a.t("remote.ssh_password_session_only")
			}
			if sessionOnlyNetwork {
				a.statusNote = a.t("remote.credentials_session_only")
			}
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
	if err := a.eng.RemoveHost(context.Background(), hostID); err != nil {
		a.statusNote = a.tf("note.remove_host_failed", err.Error())
		return
	}
	a.hostMetaMu.Lock()
	delete(a.sshProbeInFlight, hostID)
	delete(a.sshProbeAttempted, hostID)
	a.hostMetaMu.Unlock()
	a.statusNote = a.tf("note.removed_host", name)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) viewAddHostModal(c *ui.Context) {
	p := a.palette
	titleKey := "remote.title"
	if a.addHostMode == "edit" {
		titleKey = "remote.edit_title"
	}

	ui.Column(c).Width(560).Children(func() {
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
			if a.addHostMode != "edit" {
				importBtn := a.glassButton(c, "add-host-import-rclone", a.t("settings.devices_import_rclone"), glassControlNeutral, theme.IconUpload, true).
					Disabled(a.addHostBusy)
				if importBtn.Clicked() && !a.addHostBusy {
					a.closeHostModal()
					a.openRcloneImportModal()
				}
			}
			a.viewModalCloseButton(c, "add-host-close", a.addHostBusy, a.closeHostModal)
		})

		// Scrollable Body
		ui.Scroll(c).FillWidth().MaxHeight(640).Children(func() {
			ui.Column(c).FillWidth().Padding(10, 20, 10, 20).Gap(8).Children(func() {
				if a.addHostMode != "edit" {
					a.viewDeviceKindCards(c)
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}

				ui.Column(c).FillWidth().Gap(9).Children(func() {
					switch a.addHostKind {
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

					if a.addHostErr != "" {
						ui.Box(c).FillWidth().Padding(9, 12).Radius(7).
							Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
							ui.Text(c, a.addHostErr).FontSize(11.5).TextColor(p.AccentDanger)
						})
					}
				})
			})
		})

		// Footer
		ui.Row(c).FillWidth().Padding(12, 20).AlignItems(ui.Center).Justify(ui.End).Gap(8).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			cancelBtn := a.glassButton(c, "add-host-cancel", a.t("dialog.cancel"), glassControlNeutral, nil, true).Disabled(a.addHostBusy)
			if cancelBtn.Clicked() && !a.addHostBusy {
				a.closeHostModal()
			}

			ctaLabel := a.t("remote.pair_connect")
			switch a.addHostKind {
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
			}
			if a.addHostBusy {
				if a.addHostMode == "edit" {
					ctaLabel = a.t("remote.saving")
				} else {
					ctaLabel = a.t("remote.connecting")
				}
			}
			okBtn := a.glassPrimaryButton(c, "add-host-submit", ctaLabel, nil, true).Disabled(a.addHostBusy)
			if okBtn.Clicked() && !a.addHostBusy {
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

func (a *App) viewDeviceKindCards(c *ui.Context) {
	p := a.palette
	choices := []struct {
		id    string
		label string
		icon  *ui.SVG
		tint  ui.Color
	}{
		{"daemon", a.t("remote.daemon"), theme.IconConnect, p.IconCyan},
		{"s3", a.t("remote.object_storage"), theme.IconCloud, p.IconBlue},
		{"ssh", a.t("remote.ssh"), theme.IconTerminal, p.IconTeal},
		{"smb", a.t("remote.smb"), theme.IconServer, p.IconAmber},
		{"webdav", a.t("remote.webdav"), theme.IconGlobe, p.IconIndigo},
	}

	ui.RadioGroup(c, func() {
		for _, ch := range choices {
			cur := a.addHostKind
			if a.viewVerticalRadioCard(c, "add-host-kind:"+ch.id, &cur, ch.id, ch.icon, ch.label, ch.tint) && !a.addHostBusy {
				a.addHostKind = ch.id
				a.s3ProviderOpen = false
				a.addHostErr = ""
			}
		}
	}).Row().FillWidth().Gap(10).Label(a.t("remote.kind_group"))
}

func (a *App) viewVerticalRadioCard(c *ui.Context, key string, selected *string, value string, icon *ui.SVG, label string, tint ui.Color) bool {
	p := a.palette
	active := *selected == value
	card := ui.RadioBase(c.Key(key), selected, value).
		Grow(1).MinWidth(0).Height(58).Radius(10).Padding(8, 10).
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

func (a *App) viewSMBFormFields(c *ui.Context) {
	a.viewModalField(c, modalFieldSpec{
		key:         "smb-name",
		label:       a.t("remote.display_name"),
		val:         &a.addHostName,
		placeholder: a.t("remote.display_name_ph"),
		optional:    true,
	})
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			a.viewModalField(c, modalFieldSpec{
				key:         "smb-addr",
				label:       a.t("remote.smb_address"),
				val:         &a.addHostSMBAddr,
				placeholder: a.t("remote.smb_address_ph"),
			})
		})
		ui.Box(c).Width(120).Children(func() {
			a.viewModalField(c, modalFieldSpec{
				key:         "smb-port",
				label:       a.t("remote.port"),
				val:         &a.addHostSMBPort,
				placeholder: "445",
				optional:    true,
			})
		})
	})
	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "smb-share",
			label:       a.t("remote.smb_share"),
			val:         &a.addHostSMBShare,
			placeholder: a.t("remote.smb_share_ph"),
		},
		modalFieldSpec{
			key:         "smb-root",
			label:       a.t("remote.root_path"),
			val:         &a.addHostSMBRoot,
			placeholder: a.t("remote.smb_root_ph"),
			optional:    true,
			tip:         a.t("remote.smb_root_tip"),
		},
	)
	a.viewModalFieldPair(c,
		modalFieldSpec{
			key:         "smb-domain",
			label:       a.t("remote.smb_domain"),
			val:         &a.addHostSMBDomain,
			placeholder: a.t("remote.smb_domain_ph"),
			optional:    true,
		},
		modalFieldSpec{
			key:         "smb-user",
			label:       a.t("remote.username"),
			val:         &a.addHostSMBUser,
			placeholder: a.t("remote.username_ph"),
			optional:    true,
		},
	)
	passwordPlaceholder := a.t("remote.password_ph")
	if a.addHostMode == "edit" && a.addHostSMBHasPassword {
		passwordPlaceholder = a.t("remote.password_saved")
	}
	a.viewModalField(c, modalFieldSpec{
		key:         "smb-pass",
		label:       a.t("remote.password"),
		val:         &a.addHostSMBPass,
		placeholder: passwordPlaceholder,
		optional:    true,
		password:    true,
	})
	if a.addHostSMBPass != "" {
		a.addHostSMBClearPass = false
	}
	if a.addHostMode == "edit" && a.addHostSMBHasPassword {
		prev := a.addHostSMBClearPass
		a.viewModalCheckbox(c, "smb-clear-pass", a.t("remote.clear_password"), "", &a.addHostSMBClearPass)
		if !prev && a.addHostSMBClearPass {
			a.addHostSMBPass = ""
		}
	}
}

func (a *App) viewWebDAVFormFields(c *ui.Context) {
	a.viewModalField(c, modalFieldSpec{
		key:         "webdav-name",
		label:       a.t("remote.display_name"),
		val:         &a.addHostName,
		placeholder: a.t("remote.display_name_ph"),
		optional:    true,
	})
	a.viewModalField(c, modalFieldSpec{
		key:         "webdav-url",
		label:       a.t("remote.webdav_url"),
		val:         &a.addHostWebDAVURL,
		placeholder: a.t("remote.webdav_url_ph"),
		tip:         a.t("remote.webdav_url_tip"),
	})
	a.viewModalField(c, modalFieldSpec{
		key:         "webdav-root",
		label:       a.t("remote.root_path"),
		val:         &a.addHostWebDAVRoot,
		placeholder: a.t("remote.webdav_root_ph"),
		optional:    true,
		tip:         a.t("remote.webdav_root_tip"),
	})
	authMode := strings.TrimSpace(a.addHostWebDAVAuth)
	if authMode != config.NetworkAuthToken {
		authMode = config.NetworkAuthPassword
	}
	ui.RadioGroup(c, func() {
		curPassword := authMode
		if a.viewCompactRadioCard(c, "webdav-auth:password", &curPassword, config.NetworkAuthPassword, theme.IconUser, a.t("remote.webdav_auth_password"), a.palette.IconCyan) && !a.addHostBusy {
			a.addHostWebDAVAuth = config.NetworkAuthPassword
			a.addHostErr = ""
		}
		curToken := authMode
		if a.viewCompactRadioCard(c, "webdav-auth:token", &curToken, config.NetworkAuthToken, theme.IconKey, a.t("remote.webdav_auth_token"), a.palette.IconAmber) && !a.addHostBusy {
			a.addHostWebDAVAuth = config.NetworkAuthToken
			a.addHostErr = ""
		}
	}).Row().FillWidth().Gap(8).Label(a.t("remote.webdav_auth_group"))

	if authMode == config.NetworkAuthToken {
		tokenPlaceholder := a.t("remote.webdav_token_ph")
		if a.addHostMode == "edit" && a.addHostWebDAVHasToken {
			tokenPlaceholder = a.t("remote.password_saved")
		}
		a.viewModalField(c, modalFieldSpec{
			key:         "webdav-token",
			label:       a.t("remote.webdav_token"),
			val:         &a.addHostWebDAVToken,
			placeholder: tokenPlaceholder,
			password:    true,
		})
		if a.addHostWebDAVToken != "" {
			a.addHostWebDAVClearCred = false
		}
		if a.addHostMode == "edit" && a.addHostWebDAVHasToken {
			prev := a.addHostWebDAVClearCred
			a.viewModalCheckbox(c, "webdav-clear-cred", a.t("remote.clear_password"), "", &a.addHostWebDAVClearCred)
			if !prev && a.addHostWebDAVClearCred {
				a.addHostWebDAVToken = ""
			}
		}
	} else {
		a.viewModalField(c, modalFieldSpec{
			key:         "webdav-user",
			label:       a.t("remote.username"),
			val:         &a.addHostWebDAVUser,
			placeholder: a.t("remote.username_ph"),
			optional:    true,
		})
		passwordPlaceholder := a.t("remote.password_ph")
		if a.addHostMode == "edit" && a.addHostWebDAVHasPassword {
			passwordPlaceholder = a.t("remote.password_saved")
		}
		a.viewModalField(c, modalFieldSpec{
			key:         "webdav-pass",
			label:       a.t("remote.password"),
			val:         &a.addHostWebDAVPass,
			placeholder: passwordPlaceholder,
			optional:    true,
			password:    true,
		})
		if a.addHostWebDAVPass != "" {
			a.addHostWebDAVClearCred = false
		}
		if a.addHostMode == "edit" && a.addHostWebDAVHasPassword {
			prev := a.addHostWebDAVClearCred
			a.viewModalCheckbox(c, "webdav-clear-cred", a.t("remote.clear_password"), "", &a.addHostWebDAVClearCred)
			if !prev && a.addHostWebDAVClearCred {
				a.addHostWebDAVPass = ""
			}
		}
	}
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
		scope := a.glassScope(c)
		lg.TextField(c.Key("form-field:"+label), val, lg.TextFieldOptions{
			Scope:       &scope,
			Label:       label,
			Placeholder: placeholder,
			FocusColor:  p.AccentInfo,
		}).Grow(1).MinWidth(0)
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
	allPresets := s3prov.Presets()
	curID := a.s3Preset
	selVal := curID
	options := make([]lg.SelectOption, 0, len(allPresets))
	for _, preset := range allPresets {
		optLabel, optIcon, _ := a.s3PresetDisplayMeta(preset.ID)
		options = append(options, lg.SelectOption{Value: preset.ID, Label: optLabel, Icon: optIcon})
	}

	ui.Column(c).FillWidth().Gap(4).Children(func() {
		a.viewFieldLabelRow(c, "s3-provider", a.t("s3.provider_group"), false, "", "", nil, nil)
		scope := a.glassScope(c)
		lg.Select(c.Key("s3-provider-select"), &selVal, []lg.SelectGroup{{Options: options}}, lg.SelectOptions{
			Scope:    &scope,
			Label:    a.t("s3.provider_group"),
			Width:    520,
			Disabled: a.addHostBusy,
			OnOpenChange: func(open bool) {
				a.s3ProviderOpen = open
			},
			TriggerLeading: func(lc *ui.Context, value string) {
				_, icon, tint := a.s3PresetDisplayMeta(value)
				if icon != nil {
					ui.Icon(lc, icon).Size(18, 18).TextColor(tint)
				}
			},
		})
		if !a.addHostBusy && selVal != curID {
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
			icon := theme.IconChevronRight
			if a.s3R2Advanced {
				icon = theme.IconChevronDown
			}
			adv := a.glassButton(c, "s3-r2-advanced", advLabel, glassControlNeutral, icon, true).
				Expanded(a.s3R2Advanced).Disabled(a.addHostBusy)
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
