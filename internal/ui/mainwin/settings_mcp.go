package mainwin

import (
	"context"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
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
	a.refreshMCPAuditCount()
	if a.settingsMCPSubTab == mcpSettingsTabAudit && !a.settingsMCPAuditLoaded {
		a.refreshMCPAudit()
	}
}

func (a *App) refreshMCPAuditCount() {
	if a.eng == nil || a.eng.Store == nil {
		a.settingsMCPAuditCount = 0
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	count, err := a.eng.Store.CountMCPAuditLogs(ctx)
	cancel()
	if err == nil {
		a.settingsMCPAuditCount = count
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
	count, countErr := a.eng.Store.CountMCPAuditLogs(ctx)
	cancel()
	if countErr == nil {
		a.settingsMCPAuditCount = count
	}
	if err != nil {
		a.settingsMCPAuditErr = err.Error()
		return
	}
	a.settingsMCPAudit = records
	found := false
	for _, rec := range records {
		if rec.ID == a.settingsMCPAuditExpandedID {
			found = true
			break
		}
	}
	if a.settingsMCPAuditExpandedID == 0 || !found {
		a.settingsMCPAuditExpandedID = 0
		for _, rec := range records {
			decision := strings.ToLower(strings.TrimSpace(rec.Decision))
			if decision == "denied" || decision == "deny" || decision == "error" {
				a.settingsMCPAuditExpandedID = rec.ID
				break
			}
		}
	}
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
	ui.Column(c).Fill().Padding(4, 28, 22, 28).Gap(12).Children(func() {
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
					a.viewMCPPermissionsTab(c)
				case mcpSettingsTabClients:
					a.viewMCPClientsTab(c)
				case mcpSettingsTabAudit:
					if !a.settingsMCPAuditLoaded {
						a.refreshMCPAudit()
					}
					a.viewMCPAuditTab(c)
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
	statusLabel := a.t("settings.mcp_status_stopped")
	dotCol := p.TextMuted
	textCol := p.TextSecondary
	if status.Error != "" {
		statusLabel = a.t("settings.mcp_status_error")
		dotCol = p.AccentDanger
		textCol = p.AccentDanger
	} else if status.Running {
		statusLabel = a.t("settings.mcp_status_running")
		dotCol = p.AccentSuccess
		textCol = p.AccentSuccess
	}
	a.settingsCard(c).Children(func() {
		ui.Row(c).FillWidth().Padding(15, 18).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Box(c).Size(8, 8).Radius(99).Background(dotCol)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Text(c, a.t("settings.mcp_heading")).FontSize(13.5).FontWeight(600).TextColor(p.TextPrimary)
					ui.Box(c).Padding(2, 7).Radius(6).Background(p.BgKbd).Children(func() {
						ui.Text(c, "MCP").FontSize(10).FontWeight(600).TextColor(p.TextSecondary).SingleLine()
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
					ui.Text(c, statusLabel).FontSize(12).FontWeight(500).TextColor(textCol)
					ui.Text(c, "·").FontSize(12).TextColor(p.TextMuted)
					ui.Text(c, a.t("settings.mcp_status_read_only")).FontSize(12).TextColor(p.TextSecondary)
					if status.Running {
						ui.Text(c, "·").FontSize(12).TextColor(p.TextMuted)
						ui.Text(c, a.tf("settings.mcp_clients_connected", status.ConnectedClients)).FontSize(12).TextColor(p.TextSecondary)
					}
				})
			})
			if next, changed := a.viewSwitch(c, "switch:mcp-enabled", a.t("settings.mcp_enable"), cfg.Enabled); changed {
				a.eng.Config.MCP.Enabled = next
				a.saveMCPConfig()
			}
		})
		if strings.TrimSpace(status.Error) != "" {
			ui.Column(c).FillWidth().Padding(0, 18, 14, 18).Children(func() {
				ui.Text(c, status.Error).FontSize(11.5).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
			})
		}
	})
}

func (a *App) mcpPermissionsCount() int {
	if a.eng == nil || a.eng.Config == nil {
		return 0
	}
	total := 0
	for _, rule := range a.eng.Config.MCP.Hosts {
		if rule.Permission != config.MCPHostPermRead && rule.Permission != config.MCPHostPermReadWrite {
			continue
		}
		if len(rule.AllowedRoots) > 0 {
			total += len(rule.AllowedRoots)
		} else if rule.HostID != string(provider.LocalHostID) {
			total++
		}
	}
	return total
}

func (a *App) mcpConfiguredClientsCount() int {
	n := 0
	for _, spec := range a.settingsMCPClients {
		if spec.Configured {
			n++
		}
	}
	return n
}

func (a *App) orderedMCPClients() []clientcfg.ClientSpec {
	order := map[clientcfg.ClientID]int{
		clientcfg.ClientClaudeCode:    0,
		clientcfg.ClientCursor:        1,
		clientcfg.ClientCodexCLI:      2,
		clientcfg.ClientClaudeDesktop: 3,
	}
	out := append([]clientcfg.ClientSpec(nil), a.settingsMCPClients...)
	sort.SliceStable(out, func(i, j int) bool {
		oi, iok := order[out[i].ID]
		oj, jok := order[out[j].ID]
		if !iok {
			oi = 99
		}
		if !jok {
			oj = 99
		}
		return oi < oj
	})
	return out
}

func (a *App) viewMCPSubTabs(c *ui.Context) {
	p := a.palette
	tabs := []struct {
		id, key, badge string
	}{
		{mcpSettingsTabGateway, "settings.mcp_tab_gateway", ""},
		{mcpSettingsTabPermissions, "settings.mcp_tab_permissions", ""},
		{mcpSettingsTabClients, "settings.mcp_tab_clients", fmt.Sprintf("%d/%d", a.mcpConfiguredClientsCount(), len(a.settingsMCPClients))},
		{mcpSettingsTabAudit, "settings.mcp_tab_audit", ""},
	}
	if n := a.mcpPermissionsCount(); n > 0 {
		tabs[1].badge = strconv.Itoa(n)
	}
	if a.settingsMCPAuditCount > 0 {
		tabs[3].badge = strconv.Itoa(a.settingsMCPAuditCount)
	}
	ui.Row(c.Key("settings-mcp-tabs")).FillWidth().Padding(4).Radius(12).Background(p.SettingsCard).
		Border(1, p.SettingsCardBorder).Gap(4).AlignItems(ui.Center).Children(func() {
		for _, info := range tabs {
			info := info
			active := a.settingsMCPSubTab == info.id
			label := a.t(info.key)
			btn := ui.Box(c.Key("settings-mcp-tab:" + info.id)).Grow(1).Height(32).Radius(7).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(label)
			if active {
				btn.Background(p.BgActive)
			} else if btn.Hovered() {
				btn.Background(p.BgHover)
			}
			btn.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
					col := p.TextSecondary
					weight := 500
					if active {
						col = p.TextPrimary
						weight = 600
					}
					ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(col).SingleLine()
					if info.badge != "" {
						ui.Box(c).Padding(1, 6).Radius(99).Background(p.BgKbd).Children(func() {
							ui.Text(c, info.badge).FontSize(9.5).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
						})
					}
				})
			})
			if btn.Clicked() {
				a.selectMCPSettingsTab(info.id)
			}
		}
	})
}

func (a *App) viewMCPInfoCard(c *ui.Context, key, title, desc string, icon *ui.SVG, tint ui.Color, onClick func()) {
	p := a.palette
	card := ui.Column(c.Key(key)).Grow(1).MinWidth(0).Padding(13, 15).Radius(12).
		Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Gap(7)
	if onClick != nil {
		card.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(title)
		if card.Hovered() {
			card.Border(1, p.BorderStrong)
		}
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(tint)
			ui.Spacer(c).Grow(1)
			if onClick != nil {
				ui.Icon(c, theme.IconChevronRight).Size(13, 13).TextColor(p.TextMuted)
			}
		})
		ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
		ui.Text(c, desc).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
	})
	if onClick != nil && card.Clicked() {
		onClick()
	}
}

func (a *App) viewMCPEndpointIcon(c *ui.Context, icon *ui.SVG, tint ui.Color) {
	p := a.palette
	ui.Box(c).Size(34, 34).Radius(8).Background(p.BgHover).Border(1, p.BorderSubtle).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(tint)
	})
}

func (a *App) mcpIconButton(c *ui.Context, key any, label string, icon *ui.SVG, bordered bool) bool {
	p := a.palette
	btn := ui.Box(c.Key(key)).Size(28, 28).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	if bordered {
		btn.Background(p.BgCanvas).Border(1, p.BorderSubtle)
	}
	if btn.Hovered() {
		btn.Background(p.BgHover)
	}
	a.glassTooltip(c, btn, label)
	btn.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(p.TextSecondary)
	})
	return btn.Clicked()
}

func (a *App) mcpSmallButton(c *ui.Context, key any, icon *ui.SVG, label string, primary bool) bool {
	p := a.palette
	btn := ui.Row(c.Key(key)).Padding(5, 10).Radius(7).AlignItems(ui.Center).Gap(5).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	if primary {
		btn.Background(p.TechBlueBg).Border(1, p.TechBlueText.Alpha(0.35))
	} else {
		btn.Background(p.BgHover).Border(1, p.BorderSubtle)
	}
	if btn.Hovered() {
		btn.Background(p.BgActive)
	}
	btn.Children(func() {
		iconCol := p.TextSecondary
		textCol := p.TextPrimary
		if primary {
			iconCol = p.TechBlueText
			textCol = p.TechBlueText
		}
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(iconCol)
		}
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(textCol).SingleLine()
	})
	return btn.Clicked()
}

func (a *App) viewMCPGatewayTab(c *ui.Context) {
	p := a.palette
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	status := a.mcpStatus()
	cats := policy.SensitiveCategoriesSummary()
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Gap(10).Children(func() {
		a.viewMCPInfoCard(c, "mcp-card-readonly", a.t("settings.mcp_status_read_only"), a.t("settings.mcp_readonly_desc"),
			theme.IconEye, p.AccentInfo, nil)
		a.viewMCPInfoCard(c, "mcp-card-guard", a.tf("settings.mcp_guard_short_fmt", len(cats)), a.t("settings.mcp_guard_short_desc"),
			theme.IconShield, p.AccentWarning, func() {
				a.settingsMCPGuardrailOpen = true
				a.selectMCPSettingsTab(mcpSettingsTabPermissions)
			})
		a.viewMCPInfoCard(c, "mcp-card-audit", a.t("settings.mcp_audit_short_title"), a.tf("settings.mcp_clients_connected", status.ConnectedClients),
			theme.IconActivity, p.AccentSuccess, func() {
				a.selectMCPSettingsTab(mcpSettingsTabAudit)
			})
	})

	ui.Text(c, a.t("settings.mcp_endpoints_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
	ui.Column(c.Key("mcp-endpoints-card")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			ipcDisplay := strings.TrimSpace(strings.TrimPrefix(status.IPCAddr, "ipc://"))
			if ipcDisplay == "" {
				ipcDisplay = a.t("settings.mcp_not_ready")
			}
			ui.Row(c.Key("mcp-endpoint-ipc")).FillWidth().Padding(11, 14).AlignItems(ui.Center).Gap(10).Children(func() {
				a.viewMCPEndpointIcon(c, theme.IconServer, p.AccentInfo)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, a.t("settings.mcp_ipc_name")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
						ui.Box(c).Padding(1, 6).Radius(5).Background(p.AccentSuccess.Alpha(0.12)).Children(func() {
							ui.Text(c, a.t("settings.mcp_default_badge")).FontSize(9.5).TextColor(p.AccentSuccess).SingleLine()
						})
					})
					ui.Text(c, ipcDisplay).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if strings.TrimSpace(status.IPCAddr) != "" {
					if a.mcpIconButton(c, "mcp-copy-ipc", a.t("settings.mcp_copy"), theme.IconCopy, false) {
						c.WriteClipboard(status.IPCAddr)
						a.setMCPFeedback(a.t("settings.mcp_endpoint_copied"), false)
					}
				}
				ready := status.Running && status.Error == ""
				readyLabel := a.t("settings.mcp_not_ready")
				readyFg := p.TextMuted
				readyBg := p.BgKbd
				if ready {
					readyLabel = a.t("settings.mcp_ready")
					readyFg = p.AccentSuccess
					readyBg = p.AccentSuccess.Alpha(0.12)
				}
				ui.Row(c).Padding(2, 8).Radius(99).Background(readyBg).AlignItems(ui.Center).Gap(5).Children(func() {
					ui.Box(c).Size(5, 5).Radius(99).Background(readyFg)
					ui.Text(c, readyLabel).FontSize(10).FontWeight(500).TextColor(readyFg).SingleLine()
				})
			})
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			httpDisplay := strings.TrimSpace(status.HTTPAddr)
			if httpDisplay == "" {
				port := config.DefaultMCPHTTPPort
				if a.eng.Config.MCP.HTTPPort > 0 {
					port = a.eng.Config.MCP.HTTPPort
				}
				httpDisplay = fmt.Sprintf("http://127.0.0.1:%d", port)
			}
			ui.Row(c.Key("mcp-endpoint-http")).FillWidth().Padding(11, 14).AlignItems(ui.Center).Gap(10).Children(func() {
				a.viewMCPEndpointIcon(c, theme.IconGlobe, p.TextSecondary)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, "Streamable HTTP").FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
						ui.Row(c).Padding(1, 6).Radius(5).Background(p.BgKbd).AlignItems(ui.Center).Gap(4).Children(func() {
							ui.Icon(c, theme.IconLock).Size(9, 9).TextColor(p.TextMuted)
							ui.Text(c, a.t("settings.mcp_local_only_token")).FontSize(9.5).TextColor(p.TextMuted).SingleLine()
						})
					})
					ui.Text(c, httpDisplay).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
				if a.mcpIconButton(c, "mcp-copy-http", a.t("settings.mcp_copy"), theme.IconCopy, false) {
					c.WriteClipboard(httpDisplay)
					a.setMCPFeedback(a.t("settings.mcp_endpoint_copied"), false)
				}
				if next, changed := a.viewSwitch(c, "switch:mcp-http", a.t("settings.mcp_http"), a.eng.Config.MCP.HTTPEnabled); changed {
					a.eng.Config.MCP.HTTPEnabled = next
					if next {
						a.eng.Config.MCP.HTTPPort = config.DefaultMCPHTTPPort
					}
					a.saveMCPConfig()
				}
			})
		})

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, a.t("settings.mcp_stdio_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
		ui.Text(c, a.t("settings.mcp_stdio_hint")).FontSize(10.5).TextColor(p.TextMuted)
	})
	ui.Row(c.Key("mcp-stdio-command")).FillWidth().Padding(9, 12).Radius(12).Background(p.SettingsCard).
		Border(1, p.SettingsCardBorder).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, "$").Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted)
		ui.Text(c, "sonar mcp --when-closed=launch").Font("DejaVu Sans Mono").FontSize(12).
			TextColor(p.TextPrimary).Grow(1).SingleLine().TruncateMiddle()
		if a.mcpSmallButton(c, "mcp-copy-command", theme.IconCopy, a.t("settings.mcp_copy"), false) {
			c.WriteClipboard("sonar mcp --when-closed=launch")
			a.setMCPFeedback(a.t("settings.mcp_command_copied"), false)
		}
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

func (a *App) viewMCPPermissionsTab(c *ui.Context) {
	p := a.palette
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	cfg := &a.eng.Config.MCP
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.t("settings.mcp_permissions_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
		ui.Text(c, a.t("settings.mcp_permissions_hint")).FontSize(10.5).TextColor(p.TextMuted)
	})
	ui.Column(c.Key("mcp-permissions-card")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			if a.settingsMCPDevicesErr != "" {
				ui.Box(c).Padding(10, 14).Children(func() {
					ui.Text(c, a.settingsMCPDevicesErr).FontSize(11.5).TextColor(p.AccentDanger)
				})
				return
			}
			for i, device := range a.settingsMCPDevices {
				device := device
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				}
				a.viewMCPDeviceBlock(c, cfg, device)
			}
		})

	ui.Text(c, a.t("settings.mcp_app_sources_title")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
	ui.Column(c.Key("mcp-app-sources-card")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			ui.Row(c).FillWidth().Padding(11, 14).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Box(c).Size(34, 34).Radius(8).Background(p.AccentSuccess.Alpha(0.12)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, theme.IconChat).Size(16, 16).TextColor(p.AccentSuccess)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, a.t("settings.mcp_wechat")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
						ui.Box(c).Padding(1, 6).Radius(5).Background(p.BgKbd).Children(func() {
							ui.Text(c, a.t("settings.mcp_wechat_badge")).Font("DejaVu Sans Mono").FontSize(9.5).TextColor(p.TextMuted).SingleLine()
						})
					})
					ui.Text(c, a.t("settings.mcp_wechat_row_desc")).FontSize(10.5).TextColor(p.TextMuted)
				})
				if next, changed := a.viewSwitch(c, "switch:mcp-wechat", a.t("settings.mcp_wechat"), cfg.WeChatEnabled); changed {
					cfg.WeChatEnabled = next
					a.saveMCPConfig()
				}
			})
		})
	a.viewMCPGuardrail(c)
}

func (a *App) viewMCPDeviceBlock(c *ui.Context, cfg *config.MCPConfig, device engine.HostDevice) {
	p := a.palette
	rule, ok := cfg.HostRule(string(device.ID))
	if !ok {
		rule = config.MCPHostRule{HostID: string(device.ID)}
	}
	name := a.mcpDeviceName(device)
	readAllowed := rule.Permission == config.MCPHostPermRead || rule.Permission == config.MCPHostPermReadWrite
	dotColor := p.TextMuted
	if device.Online {
		dotColor = p.AccentSuccess
	}
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c.Key("mcp-device:"+string(device.ID))).FillWidth().Padding(11, 14).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(36, 36).Radius(8).Background(p.BgHover).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconDevice).Size(17, 17).TextColor(p.TextSecondary)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					ui.Box(c).Size(5, 5).Radius(99).Background(dotColor)
					ui.Text(c, a.tf("settings.mcp_authorized_roots_fmt", len(rule.AllowedRoots))).FontSize(10.5).TextColor(p.TextMuted)
				})
			})
			a.viewMCPPermissionToggle(c, cfg, device, rule, readAllowed)
		})
		if !readAllowed {
			return
		}
		if len(rule.AllowedRoots) == 0 {
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Box(c).Padding(9, 14).Children(func() {
				ui.Text(c, a.t("settings.mcp_no_roots")).FontSize(10.5).TextColor(p.AccentWarning)
			})
		}
		for idx, root := range rule.AllowedRoots {
			idx, root := idx, root
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Row(c.Key(fmt.Sprintf("mcp-root:%s:%d", device.ID, idx))).FillWidth().Padding(8, 14).
				AlignItems(ui.Center).Gap(9).Children(func() {
				ui.Icon(c, theme.IconFolder).Size(15, 15).TextColor(p.AccentInfo)
				label, displayPath := a.mcpRootDisplayForHost(device.ID, root)
				ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				ui.Text(c, displayPath).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				if a.mcpIconButton(c, fmt.Sprintf("mcp-root-remove:%s:%d", device.ID, idx), a.tf("settings.mcp_remove_root", label), theme.IconClose, false) {
					next := config.MCPHostRule{
						HostID:       string(device.ID),
						Permission:   rule.Permission,
						AllowedRoots: removeString(root, rule.AllowedRoots),
					}
					cfg.SetHostRule(next)
					a.saveMCPConfig()
					a.refreshSettingsMCPDevices()
				}
			})
		}
		ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
		a.viewMCPQuickAddRow(c, cfg, device, rule.AllowedRoots)
	})
}

func (a *App) viewMCPPermissionToggle(c *ui.Context, cfg *config.MCPConfig, device engine.HostDevice, rule config.MCPHostRule, readAllowed bool) {
	p := a.palette
	labels := []string{a.t("settings.mcp_permission_deny"), a.t("settings.mcp_permission_read")}
	ui.Row(c.Key("mcp-host-perm:"+string(device.ID))).Padding(2).Radius(8).Background(p.BgCanvas).
		Border(1, p.BorderSubtle).Gap(2).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := (i == 1) == readAllowed
			btn := ui.Box(c.Key(fmt.Sprintf("mcp-host-perm:%s:%d", device.ID, i))).Padding(4, 11).Radius(6).
				Cursor(ui.CursorPointer).Role(ui.RoleRadio).Label(label)
			if active {
				btn.Background(p.BgActive)
			} else if btn.Hovered() {
				btn.Background(p.BgHover)
			}
			btn.Children(func() {
				col := p.TextSecondary
				weight := 400
				if active {
					col = p.TextPrimary
					weight = 500
				}
				ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(col).SingleLine()
			})
			if btn.Clicked() && !active {
				if i == 0 {
					cfg.SetHostRule(config.MCPHostRule{
						HostID:       string(device.ID),
						Permission:   config.MCPHostPermDeny,
						AllowedRoots: rule.AllowedRoots,
					})
				} else {
					next := config.MCPHostRule{
						HostID:       string(device.ID),
						Permission:   config.MCPHostPermRead,
						AllowedRoots: rule.AllowedRoots,
					}
					if device.ID == provider.LocalHostID && len(next.AllowedRoots) == 0 {
						next.AllowedRoots = a.mcpSafeDefaultRoots()
					}
					cfg.SetHostRule(next)
				}
				a.saveMCPConfig()
				a.refreshSettingsMCPDevices()
			}
		}
	})
}

func (a *App) viewMCPQuickAddRow(c *ui.Context, cfg *config.MCPConfig, device engine.HostDevice, roots []string) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(8, 14).Gap(8).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if a.mcpSmallButton(c, "mcp-pick-root", theme.IconPlus, a.t("settings.mcp_add_custom"), false) {
				if device.ID == provider.LocalHostID {
					if paths := a.pickMCPRoots(); len(paths) > 0 {
						a.reportMCPRootsAdded(a.addMCPRoots(device.ID, paths...))
					}
				} else {
					a.openMCPRootPicker(device)
				}
			}
			if device.ID == provider.LocalHostID {
				presets := []struct{ key, folder string }{
					{"settings.mcp_add_desktop", "Desktop"},
					{"settings.mcp_add_pictures", "Pictures"},
					{"settings.mcp_add_documents", "Documents"},
					{"settings.mcp_add_downloads", "Downloads"},
				}
				for _, preset := range presets {
					path := filepath.Join(a.mcpHomeDir(), preset.folder)
					if mcpContainsPath(roots, path) {
						continue
					}
					info, err := os.Stat(path)
					if err != nil || !info.IsDir() {
						continue
					}
					label := "+ " + a.t(preset.key)
					if a.mcpQuickChip(c, "mcp-add-root:"+preset.folder, label) {
						a.addMCPLocalRoot(path)
					}
				}
			}
			ui.Spacer(c).Grow(1)
			manualLabel := a.t("settings.mcp_manual_path")
			manual := ui.Box(c.Key("mcp-manual-path-toggle")).Padding(3, 6).Radius(5).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(manualLabel)
			if manual.Hovered() {
				manual.Background(p.BgHover)
			}
			manual.Children(func() {
				ui.Text(c, manualLabel).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
			})
			if manual.Clicked() {
				if a.settingsMCPManualPathOpen && a.settingsMCPManualPathHost == string(device.ID) {
					a.settingsMCPManualPathOpen = false
					a.settingsMCPManualPathHost = ""
				} else {
					a.settingsMCPManualPathOpen = true
					a.settingsMCPManualPathHost = string(device.ID)
				}
			}
		})
		if a.settingsMCPManualPathOpen && a.settingsMCPManualPathHost == string(device.ID) {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				a.glassTextField(c, "mcp-root-input", &a.settingsMCPRootInput, a.t("settings.mcp_custom_placeholder"), a.t("settings.mcp_custom_placeholder")).Grow(1).MinWidth(0)
				if a.mcpSmallButton(c, "mcp-add-path", nil, a.t("settings.mcp_add_path"), false) {
					if err := a.addMCPCustomRootForHost(device.ID, a.settingsMCPRootInput); err != nil {
						a.setMCPFeedback(a.t(err.Error()), true)
					}
				}
			})
		}
	})
}

func mcpContainsPath(values []string, target string) bool {
	for _, value := range values {
		if filepath.Clean(value) == filepath.Clean(target) {
			return true
		}
	}
	return false
}

func (a *App) mcpQuickChip(c *ui.Context, key any, label string) bool {
	p := a.palette
	chip := ui.Box(c.Key(key)).Padding(4, 9).Radius(7).Background(p.BgHover).Border(1, p.BorderSubtle).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	if chip.Hovered() {
		chip.Border(1, p.BorderStrong)
	}
	chip.Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
	})
	return chip.Clicked()
}

func (a *App) mcpRootDisplay(path string) (string, string) {
	clean := filepath.Clean(path)
	home := filepath.Clean(a.mcpHomeDir())
	display := clean
	if rel, err := filepath.Rel(home, clean); err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
		display = "~/" + filepath.ToSlash(rel)
	}
	base := filepath.Base(clean)
	label := base
	switch strings.ToLower(base) {
	case "documents":
		label = a.t("settings.mcp_add_documents")
	case "downloads":
		label = a.t("settings.mcp_add_downloads")
	case "desktop":
		label = a.t("settings.mcp_add_desktop")
	case "pictures":
		label = a.t("settings.mcp_add_pictures")
	}
	return label, display
}

func (a *App) mcpRootDisplayForHost(hostID provider.HostID, path string) (string, string) {
	if hostID == provider.LocalHostID {
		return a.mcpRootDisplay(path)
	}
	clean := cleanPathForHost(hostID, path)
	label := clean
	slash := strings.ReplaceAll(clean, "\\", "/")
	if base := pathpkg.Base(strings.TrimRight(slash, "/")); base != "" && base != "." && base != "/" {
		label = base
	}
	switch strings.ToLower(label) {
	case "documents":
		label = a.t("settings.mcp_add_documents")
	case "downloads":
		label = a.t("settings.mcp_add_downloads")
	case "desktop":
		label = a.t("settings.mcp_add_desktop")
	case "pictures":
		label = a.t("settings.mcp_add_pictures")
	}
	return label, clean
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

func (a *App) pickMCPRoots() []string {
	if a.pickMCPRootsFn != nil {
		return append([]string(nil), a.pickMCPRootsFn(a.homeDir)...)
	}
	if a.win == nil {
		return nil
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: a.t("settings.mcp_pick_folder"), DefaultPath: a.homeDir, Directory: true, Multiple: true,
	})
	if err != nil || len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		if picked := strings.TrimSpace(path); picked != "" {
			out = append(out, picked)
		}
	}
	return out
}

func (a *App) reportMCPRootsAdded(added int) {
	if added > 0 {
		a.setMCPFeedback(a.tf("settings.mcp_roots_added_fmt", added), false)
		return
	}
	a.setMCPFeedback(a.t("settings.mcp_roots_already_added"), false)
}

type errorStringKey string

func (e errorStringKey) Error() string { return string(e) }

func (a *App) addMCPRoots(hostID provider.HostID, paths ...string) int {
	if a.eng == nil || a.eng.Config == nil || hostID == "" {
		return 0
	}
	cfg := &a.eng.Config.MCP
	rule, _ := cfg.HostRule(string(hostID))
	perm := rule.Permission
	if perm != config.MCPHostPermRead && perm != config.MCPHostPermReadWrite {
		perm = config.MCPHostPermRead
	}
	roots := append([]string(nil), rule.AllowedRoots...)
	added := 0
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		clean := cleanPathForHost(hostID, raw)
		if clean == "" || clean == "." {
			continue
		}
		exists := false
		for _, existing := range roots {
			if samePathForHost(hostID, existing, clean) {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		roots = append(roots, clean)
		added++
	}
	if added == 0 && perm == rule.Permission && len(roots) == len(rule.AllowedRoots) {
		return 0
	}
	cfg.SetHostRule(config.MCPHostRule{
		HostID:       string(hostID),
		Permission:   perm,
		AllowedRoots: roots,
	})
	a.saveMCPConfig()
	a.refreshSettingsMCPDevices()
	return added
}

func (a *App) addMCPLocalRoot(path string) {
	a.addMCPRoots(provider.LocalHostID, path)
}

func (a *App) addMCPCustomRoot(raw string) error {
	return a.addMCPCustomRootForHost(provider.LocalHostID, raw)
}

func (a *App) addMCPCustomRootForHost(hostID provider.HostID, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errorStringKey("settings.mcp_add_path_empty")
	}
	if hostID == provider.LocalHostID {
		if raw == "~" {
			raw = a.mcpHomeDir()
		} else if strings.HasPrefix(raw, "~/") || strings.HasPrefix(raw, "~"+string(os.PathSeparator)) {
			raw = filepath.Join(a.mcpHomeDir(), raw[2:])
		}
		if !filepath.IsAbs(raw) {
			return errorStringKey("settings.mcp_add_path_invalid")
		}
		info, err := os.Stat(raw)
		if err != nil || !info.IsDir() {
			return errorStringKey("settings.mcp_add_path_missing")
		}
		added := a.addMCPRoots(hostID, raw)
		a.reportMCPRootsAdded(added)
		a.settingsMCPRootInput = ""
		a.settingsMCPManualPathOpen = false
		a.settingsMCPManualPathHost = ""
		return nil
	}
	if a.eng == nil || a.eng.Registry == nil {
		return errorStringKey("settings.mcp_root_picker_host_missing")
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok || prov == nil {
		return errorStringKey("settings.mcp_root_picker_host_missing")
	}
	if !prov.Online() {
		return errorStringKey("settings.mcp_root_picker_offline")
	}
	home := strings.TrimSpace(prov.HomeDir())
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		if home == "" {
			return errorStringKey("settings.mcp_add_path_invalid")
		}
		if raw == "~" {
			raw = home
		} else {
			raw = joinPathForHost(hostID, home, strings.TrimPrefix(raw, "~/"))
		}
	}
	parsed := a.remotePickerParseInput(prov, raw)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	entry, err := prov.Stat(ctx, parsed)
	cancel()
	if err != nil || !entry.IsDir {
		return errorStringKey("settings.mcp_add_path_missing")
	}
	added := a.addMCPRoots(hostID, parsed)
	a.reportMCPRootsAdded(added)
	a.settingsMCPRootInput = ""
	a.settingsMCPManualPathOpen = false
	a.settingsMCPManualPathHost = ""
	return nil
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
	cats := policy.SensitiveCategoriesSummary()
	ui.Column(c.Key("mcp-guardrail-card")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			head := ui.Row(c.Key("mcp-guardrail-toggle")).FillWidth().Padding(11, 14).Radius(10).
				AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("settings.mcp_guard_title"))
			if head.Hovered() {
				head.Background(p.BgHover)
			}
			head.Children(func() {
				ui.Icon(c, theme.IconLock).Size(16, 16).TextColor(p.AccentWarning)
				ui.Text(c, a.t("settings.mcp_guard_title")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.tf("settings.mcp_guard_summary_fmt", len(cats))).FontSize(10.5).TextColor(p.TextMuted).
					Grow(1).SingleLine().TruncateMiddle()
				ruleLabel := a.t("settings.mcp_view_rules")
				if a.settingsMCPGuardrailOpen {
					ruleLabel = a.t("settings.mcp_hide_rules")
				}
				ui.Text(c, ruleLabel).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
				ui.Icon(c, theme.IconChevronDown).Size(12, 12).TextColor(p.TextMuted)
			})
			if head.Clicked() {
				a.settingsMCPGuardrailOpen = !a.settingsMCPGuardrailOpen
			}
			if a.settingsMCPGuardrailOpen {
				ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				ui.Column(c).FillWidth().Padding(10, 14).Gap(7).Children(func() {
					ui.Text(c, a.t("settings.mcp_guard_desc")).FontSize(10.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
						for _, category := range cats {
							a.viewMCPMetaChip(c, category, p.AccentWarning, p.AccentWarning.Alpha(0.10))
						}
					})
				})
			}
		})
}

func (a *App) viewMCPClientsTab(c *ui.Context) {
	p := a.palette
	configured := a.mcpConfiguredClientsCount()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.t("settings.mcp_clients_section")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary).Grow(1)
		ui.Text(c, a.tf("settings.mcp_clients_summary_fmt", configured, len(a.settingsMCPClients))).FontSize(10.5).TextColor(p.TextMuted)
	})
	ui.Column(c.Key("mcp-clients-card")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			for i, client := range a.orderedMCPClients() {
				client := client
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				}
				a.viewMCPClientRow(c, client)
			}
		})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(2, 4).Children(func() {
		ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(p.TextMuted)
		ui.Text(c, a.t("settings.mcp_clients_footer")).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
	})
}

func (a *App) mcpClientVisual(id clientcfg.ClientID) (*ui.SVG, ui.Color, ui.Color) {
	switch id {
	case clientcfg.ClientClaudeCode:
		fg := ui.Hex("#FF9F5A")
		return theme.IconCommand, fg, fg.Alpha(0.14)
	case clientcfg.ClientCursor:
		fg := ui.Hex("#5AA7FF")
		return theme.IconGrid, fg, fg.Alpha(0.14)
	case clientcfg.ClientCodexCLI:
		fg := ui.Hex("#34C759")
		return theme.IconTerminal, fg, fg.Alpha(0.14)
	case clientcfg.ClientClaudeDesktop:
		fg := ui.Hex("#FFB340")
		return theme.IconDevice, fg, fg.Alpha(0.14)
	default:
		fg := a.palette.TextSecondary
		return theme.IconTerminal, fg, fg.Alpha(0.14)
	}
}

func (a *App) mcpAbbrevHomePath(path string) string {
	clean := filepath.Clean(path)
	home := filepath.Clean(a.mcpHomeDir())
	if clean == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, clean); err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
		return "~/" + filepath.ToSlash(rel)
	}
	return path
}

func (a *App) mcpClientActionButton(c *ui.Context, key any, label string, configured bool) bool {
	p := a.palette
	btn := ui.Box(c.Key(key)).Padding(5, 12).Radius(7).Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Label(label)
	if configured {
		btn.Background(p.BgHover).Border(1, p.BorderSubtle)
	} else {
		btn.Background(p.TechBlueBg).Border(1, p.TechBlueText.Alpha(0.35))
	}
	if btn.Hovered() {
		btn.Background(p.BgActive)
	}
	textCol := p.TechBlueText
	if configured {
		textCol = p.TextPrimary
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(textCol).SingleLine()
	})
	return btn.Clicked()
}

func (a *App) viewMCPClientRow(c *ui.Context, spec clientcfg.ClientSpec) {
	p := a.palette
	icon, tint, tintBg := a.mcpClientVisual(spec.ID)
	row := ui.Column(c.Key("mcp-client:"+string(spec.ID))).FillWidth().Padding(11, 14).Gap(6)
	if spec.Configured {
		row.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("settings.mcp_client_remove")).Chosen() {
				a.applyMCPClient(spec, false)
			}
		}, a.contextMenuOptions())
	}
	row.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(tintBg).Border(1, tint.Alpha(0.25)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(16, 16).TextColor(tint)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
					ui.Text(c, spec.DisplayName).FontSize(12.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
					dotCol := p.TextMuted
					statusLabel := a.t("settings.mcp_client_not_configured")
					statusCol := p.TextMuted
					if spec.Configured {
						dotCol = p.AccentSuccess
						statusLabel = a.t("settings.mcp_client_configured")
						statusCol = p.AccentSuccess
					}
					ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
						ui.Box(c).Size(5, 5).Radius(99).Background(dotCol)
						ui.Text(c, statusLabel).FontSize(10.5).TextColor(statusCol).SingleLine()
					})
				})
				ui.Text(c, a.mcpAbbrevHomePath(spec.ConfigPath)).Font("DejaVu Sans Mono").FontSize(10).
					TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			copyLabel := a.t("settings.mcp_client_copy_command")
			copyValue := spec.CLICommand
			if spec.ID == clientcfg.ClientCursor || spec.ID == clientcfg.ClientClaudeDesktop {
				copyLabel = a.t("settings.mcp_client_copy_json")
				copyValue = spec.Snippet
			}
			if strings.TrimSpace(copyValue) == "" {
				copyValue = spec.Snippet
			}
			if a.mcpIconButton(c, "mcp-client-copy:"+string(spec.ID), copyLabel, theme.IconCopy, false) {
				c.WriteClipboard(copyValue)
				a.setMCPFeedback(a.tf("settings.mcp_client_copy_note", spec.DisplayName), false)
			}
			actionLabel := a.t("settings.mcp_client_configure")
			if spec.Configured {
				actionLabel = a.t("settings.mcp_client_reconfigure")
			}
			if a.mcpClientActionButton(c, "mcp-client-action:"+string(spec.ID), actionLabel, spec.Configured) {
				a.applyMCPClient(spec, true)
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

func (a *App) mcpAuditToolLabel(tool string) string {
	switch strings.ToLower(strings.TrimSpace(tool)) {
	case "sonar_read_file", "read_file":
		return a.t("settings.mcp_tool_read_file")
	case "sonar_search", "search":
		return a.t("settings.mcp_tool_search")
	case "sonar_list_dir", "list_dir":
		return a.t("settings.mcp_tool_list_dir")
	case "sonar_stat", "stat":
		return a.t("settings.mcp_tool_stat")
	case "sonar_list_hosts", "list_hosts":
		return a.t("settings.mcp_tool_list_hosts")
	case "sonar_space_stage", "space_stage":
		return a.t("settings.mcp_tool_space_stage")
	}
	if strings.TrimSpace(tool) == "" {
		return a.t("settings.mcp_audit_tool_unknown")
	}
	return tool
}

func (a *App) mcpAuditReasonShort(reason string) string {
	lower := strings.ToLower(reason)
	switch {
	case strings.Contains(lower, "sensitive path"), strings.Contains(lower, "denylist"):
		return a.t("settings.mcp_reason_sensitive")
	case strings.Contains(lower, "allowed roots"), strings.Contains(lower, "outside"), strings.Contains(lower, "path is outside"):
		return a.t("settings.mcp_reason_outside_roots")
	case strings.Contains(lower, "host is not allowed"), strings.Contains(lower, "host not allowed"):
		return a.t("settings.mcp_reason_host")
	case strings.Contains(lower, "disabled"):
		return a.t("settings.mcp_reason_disabled")
	case strings.Contains(lower, "wechat"):
		return a.t("settings.mcp_reason_wechat")
	case strings.Contains(lower, "read-only"), strings.Contains(lower, "read only"), strings.Contains(lower, "writes"):
		return a.t("settings.mcp_reason_readonly")
	default:
		return a.t("settings.mcp_reason_policy")
	}
}

func (a *App) mcpAuditPathParts(rawPath, hostID string) (string, string) {
	raw := strings.TrimSpace(rawPath)
	if raw == "" {
		host := strings.TrimSpace(hostID)
		if host == "" {
			return a.t("settings.mcp_audit_tool_unknown"), ""
		}
		return a.t("settings.mcp_audit_filter_host"), host
	}
	display := filepath.ToSlash(a.mcpAbbrevHomePath(raw))
	name := pathpkg.Base(display)
	dir := pathpkg.Dir(display)
	if dir == "." || dir == "/" {
		dir = ""
	} else {
		dir += "/"
	}
	return name, dir
}

func (a *App) viewMCPAuditTab(c *ui.Context) {
	p := a.palette
	resultFilter := []struct{ value, key string }{
		{"", "settings.mcp_audit_filter_all"},
		{"allowed", "settings.mcp_audit_decision_allowed"},
		{"denied", "settings.mcp_audit_decision_denied"},
		{"error", "settings.mcp_audit_decision_error"},
	}
	ui.Row(c.Key("mcp-audit-toolbar")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Row(c.Key("mcp-audit-result-filter")).Padding(2).Radius(8).Background(p.BgCanvas).
			Border(1, p.BorderSubtle).Gap(2).Children(func() {
			for _, opt := range resultFilter {
				opt := opt
				active := a.settingsMCPAuditResult == opt.value
				label := a.t(opt.key)
				btn := ui.Box(c.Key("mcp-audit-result-filter-value:"+opt.value)).Padding(4, 10).Radius(6).
					Cursor(ui.CursorPointer).Role(ui.RoleRadio).Label(label)
				if active {
					btn.Background(p.BgActive)
				} else if btn.Hovered() {
					btn.Background(p.BgHover)
				}
				btn.Children(func() {
					col := p.TextSecondary
					weight := 400
					if active {
						col = p.TextPrimary
						weight = 500
					}
					ui.Text(c, label).FontSize(11).FontWeight(weight).TextColor(col).SingleLine()
				})
				if btn.Clicked() && !active {
					a.settingsMCPAuditResult = opt.value
					a.settingsMCPAuditExpandedID = 0
				}
			}
		})
		ui.Spacer(c).Grow(1)
		clientOpts := []lg.SelectOption{{Value: "", Label: a.t("settings.mcp_audit_filter_all_clients")}}
		seenClients := map[string]bool{"": true}
		for _, rec := range a.settingsMCPAudit {
			client := strings.TrimSpace(rec.ClientName)
			if client != "" && !seenClients[client] {
				seenClients[client] = true
				clientOpts = append(clientOpts, lg.SelectOption{Value: client, Label: client})
			}
		}
		if !seenClients[a.settingsMCPAuditClient] {
			clientOpts = append(clientOpts, lg.SelectOption{Value: a.settingsMCPAuditClient, Label: a.settingsMCPAuditClient})
		}
		prevClient := a.settingsMCPAuditClient
		valClient := prevClient
		a.glassSelect(c, "mcp-audit-client-filter", &valClient, clientOpts, 150,
			a.t("settings.mcp_audit_filter_client"), nil, func(open bool) {
				a.settingsMCPAuditClientOpen = open
			})
		if valClient != prevClient {
			a.settingsMCPAuditClient = valClient
			a.settingsMCPAuditExpandedID = 0
		}
		timeOpts := []lg.SelectOption{
			{Value: "24h", Label: a.t("settings.mcp_audit_time_24h_label")},
			{Value: "7d", Label: a.t("settings.mcp_audit_time_7d_label")},
			{Value: "all", Label: a.t("settings.mcp_audit_time_all")},
		}
		prevTime := a.settingsMCPAuditTime
		valTime := prevTime
		a.glassSelect(c, "mcp-audit-time-filter", &valTime, timeOpts, 130,
			a.t("settings.mcp_audit_filter_time"), nil, func(open bool) {
				a.settingsMCPAuditTimeOpen = open
			})
		if valTime != prevTime {
			a.settingsMCPAuditTime = valTime
			a.settingsMCPAuditExpandedID = 0
		}
		if a.mcpIconButton(c, "mcp-audit-refresh", a.t("settings.mcp_audit_refresh"), theme.IconRefresh, true) {
			a.refreshMCPAudit()
		}
	})

	if a.settingsMCPAuditErr != "" {
		ui.Column(c.Key("mcp-audit-list")).FillWidth().Radius(12).Background(p.SettingsCard).
			Border(1, p.SettingsCardBorder).Padding(12, 14).Children(func() {
			ui.Text(c, a.tf("settings.mcp_audit_load_error", a.settingsMCPAuditErr)).FontSize(11.5).TextColor(p.AccentDanger)
		})
		return
	}
	if len(a.settingsMCPAudit) == 0 {
		ui.Column(c.Key("mcp-audit-list")).FillWidth().Radius(12).Background(p.SettingsCard).
			Border(1, p.SettingsCardBorder).Padding(14, 16).Children(func() {
			ui.Text(c, a.t("settings.mcp_audit_empty")).FontSize(11.5).TextColor(p.TextMuted)
		})
		return
	}
	records := a.filteredMCPAuditRecords()
	if len(records) == 0 {
		ui.Column(c.Key("mcp-audit-list")).FillWidth().Radius(12).Background(p.SettingsCard).
			Border(1, p.SettingsCardBorder).Padding(14, 16).Children(func() {
			ui.Text(c, a.t("settings.mcp_audit_no_match")).FontSize(11.5).TextColor(p.TextMuted)
		})
		return
	}
	if len(records) > 20 {
		records = records[:20]
	}
	ui.Column(c.Key("mcp-audit-list")).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).
		Children(func() {
			for i, record := range records {
				record := record
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
				}
				a.viewMCPAuditRow(c, record)
			}
		})
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Padding(2, 4).Children(func() {
		ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(p.TextMuted)
		ui.Text(c, a.t("settings.mcp_audit_hint")).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
	})
}

func (a *App) mcpAuditDetailRow(c *ui.Context, label, value string, valueColor ui.Color) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(p.TextMuted).Width(86).Shrink(0)
		ui.Text(c, value).Font("DejaVu Sans Mono").FontSize(10).TextColor(valueColor).
			Grow(1).MinWidth(0).SingleLine().TruncateMiddle().TextAlign(ui.End)
	})
}

func (a *App) viewMCPAuditRow(c *ui.Context, record store.MCPAuditRecord) {
	p := a.palette
	decision := strings.ToLower(strings.TrimSpace(record.Decision))
	decisionKey := "settings.mcp_audit_decision_error"
	dotColor := p.AccentDanger
	fg := p.AccentDanger
	switch decision {
	case "allowed", "allow":
		decisionKey = "settings.mcp_audit_decision_allowed"
		dotColor = p.AccentSuccess
		fg = p.AccentSuccess
	case "denied", "deny":
		decisionKey = "settings.mcp_audit_decision_denied"
		dotColor = p.AccentWarning
		fg = p.AccentWarning
	}
	clientName := strings.TrimSpace(record.ClientName)
	if clientName == "" {
		clientName = a.t("settings.mcp_audit_client_unknown")
	}
	toolName := a.mcpAuditToolLabel(record.ToolName)
	fileName, dirDisplay := a.mcpAuditPathParts(record.Path, record.HostID)
	hostName := strings.TrimSpace(record.HostID)
	if hostName != "" {
		hostName = a.hostDisplayLabel(provider.HostID(record.HostID))
	}
	fullReason := strings.TrimSpace(record.Reason)
	shortReason := ""
	if fullReason != "" && (decision == "denied" || decision == "deny" || decision == "error") {
		shortReason = a.mcpAuditReasonShort(fullReason)
	}
	timeLabel := a.tr.AbsTime(record.Timestamp, "15:04")
	if !sameDay(record.Timestamp, time.Now()) {
		timeLabel = a.tr.AbsTime(record.Timestamp, "01-02 15:04")
	}
	expanded := a.settingsMCPAuditExpandedID == record.ID
	row := ui.Column(c.Key(fmt.Sprintf("mcp-audit-row:%d", record.ID))).FillWidth().
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(fileName)
	if row.Hovered() {
		row.Background(p.BgHover)
	}
	row.Children(func() {
		ui.Column(c).FillWidth().Padding(10, 14).Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Size(6, 6).Radius(99).Background(dotColor)
				ui.Text(c, fileName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				if dirDisplay != "" {
					ui.Text(c, dirDisplay).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().MinWidth(0)
				}
				ui.Spacer(c).Grow(1)
				ui.Text(c, a.t(decisionKey)).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
				ui.Text(c, timeLabel).Font("DejaVu Sans Mono").FontSize(10).TextColor(p.TextMuted).SingleLine()
			})
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, clientName).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
				ui.Text(c, "·").FontSize(10.5).TextColor(p.TextMuted)
				ui.Text(c, toolName).FontSize(10.5).TextColor(p.TextSecondary).SingleLine()
				if shortReason != "" {
					ui.Box(c).Padding(1, 6).Radius(4).Background(fg.Alpha(0.12)).Children(func() {
						ui.Text(c, shortReason).FontSize(9.5).FontWeight(500).TextColor(fg).SingleLine()
					})
				}
			})
		})
		if expanded {
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Column(c).FillWidth().Padding(5, 14, 11, 14).Gap(5).Children(func() {
				a.mcpAuditDetailRow(c, a.t("settings.mcp_audit_detail_path"), a.mcpAbbrevHomePath(record.Path), p.TextSecondary)
				toolLine := toolName
				if hostName != "" {
					toolLine += " · " + hostName
				}
				a.mcpAuditDetailRow(c, a.t("settings.mcp_audit_detail_tool"), toolLine, p.TextSecondary)
				if fullReason != "" {
					a.mcpAuditDetailRow(c, a.t("settings.mcp_audit_detail_policy"), fullReason, p.AccentDanger)
				}
			})
		}
	})
	if row.Clicked() {
		if expanded {
			a.settingsMCPAuditExpandedID = 0
		} else {
			a.settingsMCPAuditExpandedID = record.ID
		}
	}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}
