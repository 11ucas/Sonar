package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/mcp/clientcfg"
	"github.com/11ucas/sonar/internal/mcp/policy"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// MCPGatewayStatus is the live gateway status supplied by cmd/sonar without
// making the desktop UI import the gateway implementation.
type MCPGatewayStatus struct {
	Running          bool
	IPCAddr          string
	HTTPAddr         string
	ConnectedClients int
	Error            string
}

func (a *App) mcpStatus() MCPGatewayStatus {
	if a.mcpStatusProvider != nil {
		return a.mcpStatusProvider()
	}
	return MCPGatewayStatus{}
}

func (a *App) mcpSettingsRunning() bool {
	if a.eng == nil || a.eng.Config == nil || !a.eng.Config.MCP.Enabled {
		return false
	}
	status := a.mcpStatus()
	return status.Running && status.Error == ""
}

func (a *App) effectiveMCPClientOpts() clientcfg.Options {
	if a.mcpClientOptsFn != nil {
		return a.mcpClientOptsFn()
	}
	return clientcfg.Options{}
}

func (a *App) refreshSettingsMCP() {
	a.refreshSettingsMCPDevices()
	a.refreshMCPClients()
	if a.settingsMCPSubTab == mcpSettingsTabAudit && !a.settingsMCPAuditLoaded {
		a.refreshMCPAudit()
	}
}

const (
	mcpSettingsTabGateway     = "gateway"
	mcpSettingsTabPermissions = "permissions"
	mcpSettingsTabClients     = "clients"
	mcpSettingsTabAudit       = "audit"
)

func normalizeMCPSettingsTab(tab string) string {
	switch strings.ToLower(strings.TrimSpace(tab)) {
	case mcpSettingsTabPermissions:
		return mcpSettingsTabPermissions
	case mcpSettingsTabClients:
		return mcpSettingsTabClients
	case mcpSettingsTabAudit:
		return mcpSettingsTabAudit
	default:
		return mcpSettingsTabGateway
	}
}

func (a *App) selectMCPSettingsTab(tab string) {
	tab = normalizeMCPSettingsTab(tab)
	a.settingsMCPSubTab = tab
	a.settingsMCPFeedback = ""
	a.settingsMCPFeedbackErr = false
	if tab == mcpSettingsTabAudit && !a.settingsMCPAuditLoaded {
		a.refreshMCPAudit()
	}
}

func (a *App) refreshSettingsMCPDevices() {
	a.settingsMCPDevicesSet = true
	a.settingsMCPDevicesErr = ""
	a.settingsMCPDevices = nil
	if a.eng != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		devices, err := a.eng.ListHostDevices(ctx)
		cancel()
		if err != nil {
			a.settingsMCPDevicesErr = err.Error()
		} else {
			a.settingsMCPDevices = devices
		}
	}
}

func (a *App) refreshMCPClients() {
	a.settingsMCPClients = clientcfg.ListClients(a.effectiveMCPClientOpts())
}

func (a *App) refreshMCPAudit() {
	a.settingsMCPAuditErr = ""
	a.settingsMCPAudit = nil
	a.settingsMCPAuditLoaded = true
	if a.eng == nil || a.eng.Store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	records, err := a.eng.Store.ListMCPAuditLogs(ctx, 200)
	cancel()
	if err != nil {
		a.settingsMCPAuditErr = err.Error()
		return
	}
	a.settingsMCPAudit = records
}

func (a *App) saveMCPConfig() {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	a.eng.Config.MCP = config.NormalizeMCPConfig(a.eng.Config.MCP)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	if a.onMCPConfigChanged != nil {
		a.onMCPConfigChanged(a.eng.Config.MCP)
	}
}

func (a *App) setMCPFeedback(message string, isErr bool) {
	a.settingsMCPFeedback = message
	a.settingsMCPFeedbackErr = isErr
}

func (a *App) viewSettingsMCP(c *ui.Context) {
	if !a.settingsMCPDevicesSet {
		a.refreshSettingsMCP()
	}
	a.settingsMCPSubTab = normalizeMCPSettingsTab(a.settingsMCPSubTab)
	p := a.palette
	ui.Column(c).Fill().Padding(6, 28, 22, 28).Gap(12).Children(func() {
		a.viewMCPStatusHeader(c)
		a.viewMCPSubTabs(c)
		if strings.TrimSpace(a.settingsMCPFeedback) != "" {
			feedbackColor := p.AccentSuccess
			if a.settingsMCPFeedbackErr {
				feedbackColor = p.AccentDanger
			}
			ui.Box(c).FillWidth().Padding(8, 11).Radius(7).Background(p.BgSidebar).
				Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, a.settingsMCPFeedback).FontSize(11.5).TextColor(feedbackColor)
			})
		}
		ui.Scroll(c).Grow(1).FillWidth().MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				switch a.settingsMCPSubTab {
				case mcpSettingsTabPermissions:
					a.viewMCPDevicesCard(c)
				case mcpSettingsTabClients:
					a.viewMCPClientsCard(c)
				case mcpSettingsTabAudit:
					if !a.settingsMCPAuditLoaded {
						a.refreshMCPAudit()
					}
					a.viewMCPAuditCard(c)
				default:
					a.viewMCPGatewayTab(c)
				}
			})
		})
	})
}

func (a *App) viewMCPStatusHeader(c *ui.Context) {
	p := a.palette
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := a.eng.Config.MCP
	status := a.mcpStatus()
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
		Children(func() {
			ui.Column(c).FillWidth().Padding(12, 16).Gap(7).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Text(c, a.t("settings.mcp_title")).FontSize(13).FontWeight(600).
						TextColor(p.TextPrimary).Grow(1)
					a.viewMCPStatusBadge(c, status)
				})
				ui.Text(c, a.t("settings.mcp_desc")).FontSize(11.5).TextColor(p.TextMuted)
				if status.Running {
					endpoints := make([]string, 0, 2)
					if strings.TrimSpace(status.IPCAddr) != "" {
						endpoints = append(endpoints, a.tf("settings.mcp_endpoint_ipc", status.IPCAddr))
					}
					if strings.TrimSpace(status.HTTPAddr) != "" {
						endpoints = append(endpoints, a.tf("settings.mcp_endpoint_http", status.HTTPAddr))
					}
					if len(endpoints) > 0 || status.ConnectedClients > 0 {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
							for _, endpoint := range endpoints {
								a.viewMCPMetaChip(c, endpoint, p.TextSecondary, p.BgKbd)
							}
							if status.ConnectedClients > 0 {
								a.viewMCPMetaChip(c, a.tf("settings.mcp_connected_clients", status.ConnectedClients), p.AccentSuccess, p.AccentSuccess.Alpha(0.12))
							}
						})
					}
				}
				if strings.TrimSpace(status.Error) != "" {
					ui.Text(c, status.Error).FontSize(11).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.mcp_enable")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.mcp_enable_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:mcp-enabled", a.t("settings.mcp_enable"), cfg.Enabled); changed {
						a.eng.Config.MCP.Enabled = next
						a.saveMCPConfig()
					}
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
					a.viewMCPMetaChip(c, a.t("settings.mcp_mode_badge"), p.TechBlue, p.TechBlue.Alpha(0.12))
					ui.Text(c, a.t("settings.mcp_mode_desc")).FontSize(10.5).TextColor(p.TextMuted).Grow(1)
				})
			})
		})
}

func (a *App) viewMCPSubTabs(c *ui.Context) {
	p := a.palette
	tabs := []struct{ id, key string }{
		{mcpSettingsTabGateway, "settings.mcp_tab_gateway"},
		{mcpSettingsTabPermissions, "settings.mcp_tab_permissions"},
		{mcpSettingsTabClients, "settings.mcp_tab_clients"},
		{mcpSettingsTabAudit, "settings.mcp_tab_audit"},
	}
	ui.Row(c.Key("settings-mcp-tabs")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		for _, info := range tabs {
			info := info
			active := a.settingsMCPSubTab == info.id
			label := a.t(info.key)
			btn := ui.Box(c.Key("settings-mcp-tab:"+info.id)).Padding(6, 12).Radius(7).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
			if active {
				btn.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
			} else {
				btn.Border(1, p.BorderSubtle)
				if btn.Hovered() {
					btn.Background(p.BgHover)
				}
			}
			btn.Children(func() {
				col := p.TextSecondary
				if active {
					col = p.AccentInfo
				}
				ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(col).SingleLine()
			})
			if btn.Clicked() {
				a.selectMCPSettingsTab(info.id)
			}
		}
	})
}

func (a *App) viewMCPGatewayTab(c *ui.Context) {
	p := a.palette
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := a.eng.Config.MCP
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
		Children(func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(9).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.mcp_http")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.tf("settings.mcp_http_desc", config.DefaultMCPHTTPPort)).FontSize(11.5).TextColor(p.TextMuted)
					})
					if next, changed := a.viewSwitch(c, "switch:mcp-http", a.t("settings.mcp_http"), cfg.HTTPEnabled); changed {
						a.eng.Config.MCP.HTTPEnabled = next
						if next {
							a.eng.Config.MCP.HTTPPort = config.DefaultMCPHTTPPort
						}
						a.saveMCPConfig()
					}
				})
				ui.Text(c, a.tf("settings.mcp_http_port_fallback", config.DefaultMCPHTTPPort)).
					FontSize(10.5).TextColor(p.TextMuted)
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				ui.Text(c, a.t("settings.mcp_manual_title")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("settings.mcp_manual_desc")).FontSize(11).TextColor(p.TextMuted)
				ui.Box(c).FillWidth().Padding(8, 10).Radius(6).Background(p.BgSidebar).
					Border(1, p.BorderSubtle).Children(func() {
					ui.Text(c, "sonar mcp --when-closed=launch").Font("DejaVu Sans Mono").
						FontSize(11).TextColor(p.TextPrimary).SingleLine()
				})
				ui.Text(c, a.t("settings.mcp_privacy_note")).FontSize(10.5).TextColor(p.TextMuted)
			})
		})
}

func (a *App) viewMCPStatusBadge(c *ui.Context, status MCPGatewayStatus) {
	p := a.palette
	label := a.t("settings.mcp_status_stopped")
	fg := p.TextMuted
	bg := p.BgKbd
	dot := p.TextMuted
	if status.Error != "" {
		label = a.t("settings.mcp_status_error")
		fg = p.AccentDanger
		bg = p.AccentDanger.Alpha(0.12)
		dot = p.AccentDanger
	} else if status.Running {
		label = a.t("settings.mcp_status_running")
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
		dot = p.AccentSuccess
	}
	badge := ui.Row(c).Padding(3, 8).Radius(99).Background(bg).AlignItems(ui.Center).Gap(5)
	badge.Children(func() {
		ui.Box(c).Size(5, 5).Radius(99).Background(dot)
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
	})
	if status.Error != "" {
		a.glassTooltip(c, badge, status.Error)
	}
}

func (a *App) viewMCPMetaChip(c *ui.Context, text string, fg, bg ui.Color) {
	ui.Box(c).Padding(2, 6).Radius(5).Background(bg).Children(func() {
		ui.Text(c, text).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func (a *App) viewMCPDevicesCard(c *ui.Context) {
	p := a.palette
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := &a.eng.Config.MCP
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
		Children(func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(3).Children(func() {
				ui.Text(c, a.t("settings.mcp_devices_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("settings.mcp_devices_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			if a.settingsMCPDevicesErr != "" {
				ui.Box(c).FillWidth().Padding(9, 11).Children(func() {
					ui.Text(c, a.settingsMCPDevicesErr).FontSize(11.5).TextColor(p.AccentDanger)
				})
			}
			for i, device := range a.settingsMCPDevices {
				device := device
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}
				a.viewMCPDeviceRow(c, cfg, device)
			}
			if len(a.settingsMCPDevices) == 0 && a.settingsMCPDevicesErr == "" {
				ui.Box(c).FillWidth().Padding(12, 16).Children(func() {
					ui.Text(c, a.t("settings.mcp_no_roots")).FontSize(11.5).TextColor(p.TextMuted)
				})
			}
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, a.t("settings.mcp_wechat")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.mcp_wechat_desc")).FontSize(11.5).TextColor(p.TextMuted)
				})
				if next, changed := a.viewSwitch(c, "switch:mcp-wechat", a.t("settings.mcp_wechat"), cfg.WeChatEnabled); changed {
					cfg.WeChatEnabled = next
					a.saveMCPConfig()
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			a.viewMCPGuardrail(c)
		})
}

func (a *App) viewMCPDeviceRow(c *ui.Context, cfg *config.MCPConfig, device engine.HostDevice) {
	p := a.palette
	rule, ok := cfg.HostRule(string(device.ID))
	if !ok {
		rule = config.MCPHostRule{HostID: string(device.ID)}
	}
	name := a.mcpDeviceName(device)
	dotColor := p.TextMuted
	if device.Online {
		dotColor = p.AccentSuccess
	}
	ui.Column(c).FillWidth().Padding(12, 16).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(6, 6).Radius(99).Background(dotColor)
			ui.Text(c, name).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().Grow(1).MinWidth(0)
			a.viewDeviceKindBadge(c, device.Kind, device.Badge)
			idx := 0
			if rule.Permission == config.MCPHostPermRead || rule.Permission == config.MCPHostPermReadWrite {
				idx = 1
			}
			if a.glassSegmented(c, "mcp-host-perm:"+string(device.ID), &idx, []string{
				a.t("settings.mcp_permission_deny"),
				a.t("settings.mcp_permission_read"),
			}, a.tf("settings.mcp_device_permission", name)) {
				if idx == 0 {
					cfg.SetHostRule(config.MCPHostRule{HostID: string(device.ID), Permission: config.MCPHostPermDeny})
				} else {
					next := config.MCPHostRule{HostID: string(device.ID), Permission: config.MCPHostPermRead, AllowedRoots: rule.AllowedRoots}
					if device.ID == provider.LocalHostID && len(next.AllowedRoots) == 0 {
						next.AllowedRoots = a.mcpSafeDefaultRoots()
					}
					cfg.SetHostRule(next)
				}
				a.saveMCPConfig()
				a.refreshSettingsMCPDevices()
			}
		})
		if device.ID == provider.LocalHostID && (rule.Permission == config.MCPHostPermRead || rule.Permission == config.MCPHostPermReadWrite) {
			a.viewMCPLocalRoots(c, cfg, rule)
		}
	})
}

func (a *App) mcpDeviceName(device engine.HostDevice) string {
	if device.ID == provider.LocalHostID {
		return a.t("device.this_machine")
	}
	if strings.TrimSpace(device.Name) != "" {
		return device.Name
	}
	return string(device.ID)
}

func (a *App) mcpSafeDefaultRoots() []string {
	home := a.mcpHomeDir()
	roots := make([]string, 0, 2)
	for _, name := range []string{"Documents", "Downloads"} {
		path := filepath.Join(home, name)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			roots = append(roots, path)
		}
	}
	return roots
}

func (a *App) mcpHomeDir() string {
	if a.homeDir != "" {
		return a.homeDir
	}
	home, _ := os.UserHomeDir()
	return home
}

func (a *App) viewMCPLocalRoots(c *ui.Context, cfg *config.MCPConfig, rule config.MCPHostRule) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(10, 12).Radius(8).Background(p.BgSidebar).
		Border(1, p.BorderSubtle).Gap(8).Children(func() {
		ui.Text(c, a.t("settings.mcp_local_roots")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
		ui.Text(c, a.t("settings.mcp_local_roots_desc")).FontSize(10.5).TextColor(p.TextMuted)
		if len(rule.AllowedRoots) == 0 {
			ui.Text(c, a.t("settings.mcp_no_roots")).FontSize(11).TextColor(p.AccentWarning)
		} else {
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, root := range rule.AllowedRoots {
					root := root
					chip := ui.Row(c).Padding(2, 6).Radius(5).Background(p.BgKbd).
						AlignItems(ui.Center).Gap(4)
					chip.Children(func() {
						ui.Text(c, filepath.Base(root)).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
						remove := ui.Box(c).Size(14, 14).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
							Cursor(ui.CursorPointer).Role(ui.RoleButton).
							Label(a.tf("settings.mcp_remove_root", filepath.Base(root)))
						if remove.Hovered() {
							remove.Background(p.BgHover)
						}
						remove.Children(func() {
							ui.Icon(c, theme.IconClose).Size(9, 9).TextColor(p.TextMuted)
						})
						if remove.Clicked() {
							cfg.SetHostRule(config.MCPHostRule{
								HostID:       string(provider.LocalHostID),
								Permission:   config.MCPHostPermRead,
								AllowedRoots: removeString(root, rule.AllowedRoots),
							})
							a.saveMCPConfig()
							a.refreshSettingsMCPDevices()
						}
					})
					a.glassTooltip(c, chip, root)
				}
			})
		}
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(6).Children(func() {
			for _, preset := range []struct{ key, folder string }{
				{"settings.mcp_add_documents", "Documents"},
				{"settings.mcp_add_downloads", "Downloads"},
				{"settings.mcp_add_desktop", "Desktop"},
			} {
				preset := preset
				path := filepath.Join(a.mcpHomeDir(), preset.folder)
				info, err := os.Stat(path)
				if err != nil || !info.IsDir() {
					continue
				}
				btn := a.glassButton(c, "mcp-add-root:"+preset.folder, a.t(preset.key), glassControlNeutral, theme.IconPlus, true)
				if btn.Clicked() {
					a.addMCPLocalRoot(path)
				}
			}
			if pick := a.glassButton(c, "mcp-pick-root", a.t("settings.mcp_add_custom"), glassControlNeutral, theme.IconFolder, true); pick.Clicked() {
				path, ok := a.pickMCPRoot()
				if ok {
					a.addMCPLocalRoot(path)
				}
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			a.glassTextField(c, "mcp-root-input", &a.settingsMCPRootInput, a.t("settings.mcp_custom_placeholder"), a.t("settings.mcp_custom_placeholder")).Grow(1)
			if add := a.glassButton(c, "mcp-add-path", a.t("settings.mcp_add_path"), glassControlNeutral, nil, true); add.Clicked() {
				if err := a.addMCPCustomRoot(a.settingsMCPRootInput); err != nil {
					a.setMCPFeedback(a.t(err.Error()), true)
				}
			}
		})
	})
}

func (a *App) pickMCPRoot() (string, bool) {
	if a.pickSyncSourceDirFn != nil {
		return a.pickSyncSourceDirFn(a.homeDir)
	}
	if a.win == nil {
		return "", false
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: a.t("settings.mcp_pick_folder"), DefaultPath: a.homeDir, Directory: true,
	})
	if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
		return "", false
	}
	return paths[0], true
}

func (a *App) addMCPCustomRoot(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errorStringKey("settings.mcp_add_path_empty")
	}
	if strings.HasPrefix(raw, "~"+string(os.PathSeparator)) {
		raw = filepath.Join(a.mcpHomeDir(), strings.TrimPrefix(raw, "~"+string(os.PathSeparator)))
	}
	if !filepath.IsAbs(raw) {
		return errorStringKey("settings.mcp_add_path_invalid")
	}
	info, err := os.Stat(raw)
	if err != nil || !info.IsDir() {
		return errorStringKey("settings.mcp_add_path_missing")
	}
	a.addMCPLocalRoot(raw)
	a.settingsMCPRootInput = ""
	return nil
}

type errorStringKey string

func (e errorStringKey) Error() string { return string(e) }

func (a *App) addMCPLocalRoot(path string) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := &a.eng.Config.MCP
	rule, _ := cfg.HostRule(string(provider.LocalHostID))
	roots := append(append([]string(nil), rule.AllowedRoots...), path)
	cfg.SetHostRule(config.MCPHostRule{
		HostID:       string(provider.LocalHostID),
		Permission:   config.MCPHostPermRead,
		AllowedRoots: roots,
	})
	a.saveMCPConfig()
	a.refreshSettingsMCPDevices()
}

func removeString(target string, values []string) []string {
	out := values[:0]
	for _, value := range values {
		if value != target {
			out = append(out, value)
		}
	}
	return out
}

func (a *App) viewMCPGuardrail(c *ui.Context) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, theme.IconLock).Size(13, 13).TextColor(p.AccentWarning)
			ui.Text(c, a.t("settings.mcp_guard_title")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
		})
		ui.Text(c, a.t("settings.mcp_guard_desc")).FontSize(10.5).TextColor(p.TextMuted)
		ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
			for _, category := range policy.SensitiveCategoriesSummary() {
				a.viewMCPMetaChip(c, category, p.AccentWarning, p.AccentWarning.Alpha(0.10))
			}
		})
	})
}

func (a *App) viewMCPClientsCard(c *ui.Context) {
	p := a.palette
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
		Children(func() {
			ui.Column(c).FillWidth().Padding(14, 16).Gap(3).Children(func() {
				ui.Text(c, a.t("settings.mcp_clients_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("settings.mcp_clients_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			for i, client := range a.settingsMCPClients {
				client := client
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}
				a.viewMCPClientRow(c, client)
			}
		})
}

func (a *App) viewMCPClientRow(c *ui.Context, spec clientcfg.ClientSpec) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(12, 16).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, spec.DisplayName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).Grow(1)
			label := a.t("settings.mcp_client_not_configured")
			fg := p.TextMuted
			bg := p.BgKbd
			if spec.Configured {
				label = a.t("settings.mcp_client_configured")
				fg = p.AccentSuccess
				bg = p.AccentSuccess.Alpha(0.12)
			}
			ui.Box(c).Padding(2, 7).Radius(99).Background(bg).Children(func() {
				ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
			})
		})
		ui.Text(c, a.tf("settings.mcp_client_config_path", spec.ConfigPath)).Font("DejaVu Sans Mono").
			FontSize(10).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(7).Children(func() {
			actionLabel := a.t("settings.mcp_client_configure")
			actionKind := glassControlAccent
			if spec.Configured {
				actionLabel = a.t("settings.mcp_client_remove")
				actionKind = glassControlDanger
			}
			actionKey := "mcp-client-action:" + string(spec.ID)
			if btn := a.glassButton(c, actionKey, actionLabel, actionKind, nil, true); btn.Clicked() {
				a.applyMCPClient(spec, !spec.Configured)
			}
			copyLabel := a.t("settings.mcp_client_copy_command")
			copyValue := spec.CLICommand
			if spec.ID == clientcfg.ClientCursor || spec.ID == clientcfg.ClientClaudeDesktop {
				copyLabel = a.t("settings.mcp_client_copy_json")
				copyValue = spec.Snippet
			}
			if strings.TrimSpace(copyValue) == "" {
				copyValue = spec.Snippet
			}
			copyKey := "mcp-client-copy:" + string(spec.ID)
			copyButton := a.glassButton(c, copyKey, copyLabel, glassControlNeutral, theme.IconCopy, true)
			a.glassTooltip(c, copyButton, copyLabel+" "+spec.DisplayName)
			if copyButton.Clicked() {
				c.WriteClipboard(copyValue)
				a.setMCPFeedback(a.tf("settings.mcp_client_copy_note", spec.DisplayName), false)
			}
		})
	})
}

func (a *App) applyMCPClient(spec clientcfg.ClientSpec, install bool) {
	opts := a.effectiveMCPClientOpts()
	var err error
	if install {
		if strings.TrimSpace(clientcfg.ResolveBinaryPath(opts.BinaryPath, opts.GOOS)) == "" {
			a.setMCPFeedback(a.t("settings.mcp_client_no_binary"), true)
			return
		}
		_, _, err = clientcfg.Install(spec.ID, opts)
	} else {
		err = clientcfg.Uninstall(spec.ID, opts)
	}
	a.refreshMCPClients()
	if err != nil {
		a.setMCPFeedback(a.tf("settings.mcp_client_error", spec.DisplayName, err.Error()), true)
		return
	}
	if install {
		a.setMCPFeedback(a.t("settings.mcp_client_configured_note"), false)
	} else {
		a.setMCPFeedback(a.t("settings.mcp_client_removed_note"), false)
	}
}

func (a *App) mcpAuditFilterChip(c *ui.Context, group, label, value string, current *string) {
	p := a.palette
	active := *current == value
	chip := ui.Box(c).Padding(2, 8).Radius(5).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(group + ": " + label)
	if active {
		chip.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
	} else {
		chip.Border(1, p.BorderSubtle)
		if chip.Hovered() {
			chip.Background(p.BgHover)
		}
	}
	chip.Children(func() {
		col := p.TextSecondary
		if active {
			col = p.AccentInfo
		}
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(col).SingleLine()
	})
	if chip.Clicked() {
		*current = value
	}
}

func (a *App) mcpAuditFilterRow(c *ui.Context, title, group string, options [][2]string, current *string) {
	p := a.palette
	ui.Row(c).FillWidth().PaddingX(16).Gap(4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(10).TextColor(p.TextMuted).Width(56)
		for _, opt := range options {
			value, label := opt[0], opt[1]
			a.mcpAuditFilterChip(c, group, label, value, current)
		}
	})
}

func (a *App) filteredMCPAuditRecords() []store.MCPAuditRecord {
	now := time.Now()
	var since time.Time
	switch a.settingsMCPAuditTime {
	case "24h":
		since = now.Add(-24 * time.Hour)
	case "7d":
		since = now.Add(-7 * 24 * time.Hour)
	}
	out := make([]store.MCPAuditRecord, 0, len(a.settingsMCPAudit))
	for _, rec := range a.settingsMCPAudit {
		decision := strings.ToLower(strings.TrimSpace(rec.Decision))
		if a.settingsMCPAuditResult != "" && decision != a.settingsMCPAuditResult {
			continue
		}
		if a.settingsMCPAuditHost != "" && rec.HostID != a.settingsMCPAuditHost {
			continue
		}
		client := strings.TrimSpace(rec.ClientName)
		if a.settingsMCPAuditClient != "" && client != a.settingsMCPAuditClient {
			continue
		}
		if !since.IsZero() && rec.Timestamp.Before(since) {
			continue
		}
		out = append(out, rec)
	}
	return out
}

func (a *App) viewMCPAuditCard(c *ui.Context) {
	p := a.palette
	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
		Children(func() {
			ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, a.t("settings.mcp_audit_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.mcp_audit_desc")).FontSize(11.5).TextColor(p.TextMuted)
				})
				if btn := a.glassButton(c, "mcp-audit-refresh", a.t("settings.mcp_audit_refresh"), glassControlNeutral, theme.IconRefresh, true); btn.Clicked() {
					a.refreshMCPAudit()
				}
			})
			if a.settingsMCPAuditErr != "" {
				ui.Box(c).FillWidth().Padding(9, 16).Children(func() {
					ui.Text(c, a.tf("settings.mcp_audit_load_error", a.settingsMCPAuditErr)).FontSize(11.5).TextColor(p.AccentDanger)
				})
				return
			}
			if len(a.settingsMCPAudit) == 0 {
				ui.Box(c).FillWidth().Padding(14, 16).Children(func() {
					ui.Text(c, a.t("settings.mcp_audit_empty")).FontSize(11.5).TextColor(p.TextMuted)
				})
				return
			}
			allLabel := a.t("settings.mcp_audit_filter_all")
			ui.Column(c).FillWidth().Gap(5).Padding(0, 16, 10, 16).Children(func() {
				a.mcpAuditFilterRow(c, a.t("settings.mcp_audit_filter_result"), a.t("settings.mcp_audit_filter_result"), [][2]string{
					{"", allLabel},
					{"allowed", a.t("settings.mcp_audit_decision_allowed")},
					{"denied", a.t("settings.mcp_audit_decision_denied")},
					{"error", a.t("settings.mcp_audit_decision_error")},
				}, &a.settingsMCPAuditResult)
				a.mcpAuditFilterRow(c, a.t("settings.mcp_audit_filter_time"), a.t("settings.mcp_audit_filter_time"), [][2]string{
					{"", allLabel},
					{"24h", a.t("settings.mcp_audit_filter_24h")},
					{"7d", a.t("settings.mcp_audit_filter_7d")},
				}, &a.settingsMCPAuditTime)
				hostSeen := map[string]bool{}
				hostOpts := [][2]string{{"", allLabel}}
				for _, rec := range a.settingsMCPAudit {
					if rec.HostID != "" && !hostSeen[rec.HostID] {
						hostSeen[rec.HostID] = true
						hostOpts = append(hostOpts, [2]string{rec.HostID, a.hostDisplayLabel(provider.HostID(rec.HostID))})
					}
				}
				if len(hostOpts) > 1 {
					a.mcpAuditFilterRow(c, a.t("settings.mcp_audit_filter_host"), a.t("settings.mcp_audit_filter_host"), hostOpts, &a.settingsMCPAuditHost)
				}
				clientSeen := map[string]bool{}
				clientOpts := [][2]string{{"", allLabel}}
				for _, rec := range a.settingsMCPAudit {
					client := strings.TrimSpace(rec.ClientName)
					if client != "" && !clientSeen[client] {
						clientSeen[client] = true
						clientOpts = append(clientOpts, [2]string{client, client})
					}
				}
				if len(clientOpts) > 1 {
					a.mcpAuditFilterRow(c, a.t("settings.mcp_audit_filter_client"), a.t("settings.mcp_audit_filter_client"), clientOpts, &a.settingsMCPAuditClient)
				}
			})
			records := a.filteredMCPAuditRecords()
			if len(records) == 0 {
				ui.Box(c).FillWidth().Padding(14, 16).Children(func() {
					ui.Text(c, a.t("settings.mcp_audit_no_match")).FontSize(11.5).TextColor(p.TextMuted)
				})
				return
			}
			if len(records) > 20 {
				records = records[:20]
			}
			for i, record := range records {
				record := record
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
				}
				a.viewMCPAuditRow(c, record)
			}
		})
}

func (a *App) viewMCPAuditRow(c *ui.Context, record store.MCPAuditRecord) {
	p := a.palette
	decisionKey := "settings.mcp_audit_decision_error"
	fg := p.AccentDanger
	bg := p.AccentDanger.Alpha(0.12)
	switch strings.ToLower(strings.TrimSpace(record.Decision)) {
	case "allowed", "allow":
		decisionKey = "settings.mcp_audit_decision_allowed"
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	case "denied", "deny":
		decisionKey = "settings.mcp_audit_decision_denied"
		fg = p.AccentWarning
		bg = p.AccentWarning.Alpha(0.12)
	}
	clientName := strings.TrimSpace(record.ClientName)
	if clientName == "" {
		clientName = a.t("settings.mcp_audit_client_unknown")
	}
	toolName := strings.TrimSpace(record.ToolName)
	if toolName == "" {
		toolName = a.t("settings.mcp_audit_tool_unknown")
	}
	target := strings.TrimSpace(record.Path)
	if target == "" {
		target = strings.TrimSpace(record.HostID)
	}
	ui.Row(c).FillWidth().Padding(10, 16).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, a.tr.AbsTime(record.Timestamp, "01-02 15:04")).Font("DejaVu Sans Mono").
			FontSize(9.5).TextColor(p.TextMuted).Shrink(0)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, clientName).FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				ui.Text(c, toolName).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
			})
			if target != "" {
				ui.Text(c, target).Font("DejaVu Sans Mono").FontSize(9.5).TextColor(p.TextMuted).
					SingleLine().TruncateMiddle()
			}
			if reason := strings.TrimSpace(record.Reason); reason != "" && (strings.EqualFold(record.Decision, "denied") || strings.EqualFold(record.Decision, "deny") || strings.EqualFold(record.Decision, "error")) {
				ui.Text(c, a.tf("settings.mcp_audit_reason", reason)).FontSize(10).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			}
		})
		ui.Box(c).Padding(2, 6).Radius(5).Background(bg).Children(func() {
			ui.Text(c, a.t(decisionKey)).FontSize(9.5).FontWeight(500).TextColor(fg).SingleLine()
		})
	})
}
