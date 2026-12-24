package mainwin

import (
	"context"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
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
				if challenge := newSSHHostKeyChallenge(err); challenge != nil {
					a.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
						a.submitAddHost()
					})
					return
				}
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
				if challenge := newSSHHostKeyChallenge(err); challenge != nil {
					a.resolveSSHHostKeyChallenge(context.Background(), challenge, func() {
						a.submitEditHost()
					})
					return
				}
				a.addHostErr = err.Error()
				return
			}
			if hostName == "" {
				hostName = name
			}
			a.closeHostModal()
			a.refreshSettingsDevices()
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
