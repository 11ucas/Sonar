package mainwin

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/egoist/mygo"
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
	a.resetNetworkLocationState()
	a.addHostOpen = true
	a.addHostMode = "add"
	a.addHostFromSettings = fromSettings
	a.addHostEditID = editID
	a.addHostKind = kind
	a.addHostNetworkKind = ""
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
	a.resetNetworkLocationState()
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
	if a.addHostKind == "netloc" {
		switch a.effectivePlatform() {
		case "darwin":
			a.submitConnectServer()
		case "windows":
			a.submitMapDrive()
		}
		return
	}
	if a.addHostKind == "unc" {
		a.submitOpenUNC()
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
