package mainwin

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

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
