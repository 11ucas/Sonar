package mainwin

import (
	"strings"

	lg "github.com/11ucas/mygo-liquid-glass"
	sshprov "github.com/11ucas/sonar/internal/provider/ssh"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// loadSSHConfigHosts parses ~/.ssh/config once per modal session. The import
// list is intentionally read lazily so opening Add Device stays lightweight.
func (a *App) loadSSHConfigHosts() {
	if a.sshConfigLoaded {
		return
	}
	a.sshConfigLoaded = true
	hosts, err := sshprov.LoadDefaultSSHConfig()
	if err != nil {
		a.sshConfigLoadErr = err.Error()
		return
	}
	a.sshConfigHosts = hosts
}

func (a *App) resetSSHConfigCache() {
	a.sshConfigHosts = nil
	a.sshConfigLoadErr = ""
	a.sshConfigLoaded = false
}

func (a *App) viewSSHConfigImport(c *ui.Context) {
	a.loadSSHConfigHosts()
	p := a.palette
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		a.viewFieldLabelRow(c, "ssh-config-import", a.t("remote.ssh_config_import"), false, a.t("remote.ssh_config_import_tip"), "", nil, nil)
		if a.sshConfigLoadErr != "" {
			ui.Text(c, a.tf("remote.ssh_config_load_failed", a.sshConfigLoadErr)).
				FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			return
		}
		if len(a.sshConfigHosts) == 0 {
			ui.Text(c, a.t("remote.ssh_config_empty")).
				FontSize(10.5).TextColor(p.TextMuted).SingleLine()
			return
		}
		options := make([]lg.SelectOption, 0, len(a.sshConfigHosts))
		for _, host := range a.sshConfigHosts {
			options = append(options, lg.SelectOption{Value: host.Alias, Label: host.Alias, Icon: theme.IconTerminal})
		}
		selection := a.addHostSSHImportAlias
		scope := a.glassScope(c)
		lg.Select(c.Key("ssh-config-select"), &selection, []lg.SelectGroup{{
			Label:   a.t("remote.ssh_config_group"),
			Options: options,
		}}, lg.SelectOptions{
			Scope:    &scope,
			Label:    a.t("remote.ssh_config_import"),
			Width:    520,
			Disabled: a.addHostBusy,
			OnChange: func(alias string) {
				a.applySSHConfigHost(alias)
			},
		})
	})
}

// applySSHConfigHost fills the form from a selected alias while leaving every
// field editable for last-minute adjustments.
func (a *App) applySSHConfigHost(alias string) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return
	}
	host, ok := sshprov.FindSSHConfigHost(a.sshConfigHosts, alias)
	if !ok {
		return
	}
	a.addHostSSHImportAlias = alias
	if host.Name != "" {
		a.addHostName = host.Name
	}
	if addr := sshprov.HostAddress(host.HostName, host.Port); addr != "" {
		a.addHostEndpoint = addr
	}
	if host.User != "" {
		a.addHostSSHUser = host.User
	}
	if host.IdentityFile != "" {
		a.addHostSSHKey = host.IdentityFile
	}
	a.addHostSSHProxyJump = host.ProxyJump
	a.addHostErr = ""
}
