package mainwin

import (
	"context"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type mcpRootPickerState struct {
	HostID        provider.HostID
	HostName      string
	CurrentDir    string
	PathInput     string
	Entries       []provider.Entry
	Selected      map[string]bool
	SelectedOrder []string
	Loading       bool
	Connecting    bool
	Offline       bool
	Err           string
	Gen           uint64
	ConnectGen    uint64
}

func (st *mcpRootPickerState) toggle(path string) {
	if st == nil {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	if st.Selected == nil {
		st.Selected = map[string]bool{}
	}
	if st.Selected[path] {
		delete(st.Selected, path)
		out := st.SelectedOrder[:0]
		for _, item := range st.SelectedOrder {
			if item != path {
				out = append(out, item)
			}
		}
		st.SelectedOrder = out
		return
	}
	st.Selected[path] = true
	st.SelectedOrder = append(st.SelectedOrder, path)
}

func (st *mcpRootPickerState) selectedPaths() []string {
	if st == nil || len(st.SelectedOrder) == 0 {
		return nil
	}
	out := make([]string, 0, len(st.SelectedOrder))
	for _, item := range st.SelectedOrder {
		if st.Selected[item] {
			out = append(out, item)
		}
	}
	return out
}

func (a *App) closeMCPRootPicker() {
	a.mcpRootPickerOpen = false
	a.mcpRootPicker = nil
}

func (a *App) openMCPRootPicker(device engine.HostDevice) {
	if a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(device.ID)
	if !ok || prov == nil {
		a.setMCPFeedback(a.t("settings.mcp_root_picker_host_missing"), true)
		return
	}
	start := strings.TrimSpace(prov.HomeDir())
	if start == "" {
		start = "/"
	}
	st := &mcpRootPickerState{
		HostID:     device.ID,
		HostName:   a.mcpDeviceName(device),
		CurrentDir: start,
		Selected:   map[string]bool{},
		Loading:    true,
		Offline:    !prov.Online(),
	}
	st.PathInput = a.remotePickerDisplayPath(prov, start)
	a.mcpRootPicker = st
	a.mcpRootPickerOpen = true
	if !prov.Online() {
		if _, ok := prov.(provider.Connector); ok {
			a.connectMCPRootPickerAsync(st)
			return
		}
		st.Loading = false
		st.Connecting = false
		st.Err = a.t("settings.mcp_root_picker_offline")
		return
	}
	a.loadMCPRootPickerDir(start)
}

func (a *App) connectMCPRootPickerAsync(st *mcpRootPickerState) {
	if st == nil || a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok || prov == nil {
		st.Loading = false
		st.Connecting = false
		st.Offline = true
		st.Err = a.t("settings.mcp_root_picker_host_missing")
		return
	}
	if _, ok := prov.(provider.Connector); !ok {
		st.Loading = false
		st.Connecting = false
		st.Offline = true
		st.Err = a.t("settings.mcp_root_picker_offline")
		return
	}
	st.Connecting = true
	st.Loading = true
	st.Offline = true
	st.Err = ""
	st.ConnectGen++
	gen := st.ConnectGen
	hostID := st.HostID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := provider.EnsureOnline(ctx, prov)
		cancel()
		finish := func() {
			if a.mcpRootPicker != st || st.ConnectGen != gen || st.HostID != hostID {
				return
			}
			st.Connecting = false
			if err != nil {
				st.Loading = false
				st.Offline = true
				st.Err = a.tf("settings.mcp_root_picker_connect_failed", err.Error())
				if a.win != nil {
					a.win.Invalidate()
				}
				return
			}
			st.Offline = false
			start := strings.TrimSpace(st.CurrentDir)
			if start == "" {
				start = strings.TrimSpace(prov.HomeDir())
				if start == "" {
					start = "/"
				}
			}
			a.loadMCPRootPickerDir(start)
		}
		if a.win != nil {
			a.win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) retryMCPRootPicker() {
	st := a.mcpRootPicker
	if st == nil || st.Connecting {
		return
	}
	if a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok || prov == nil {
		st.Offline = true
		st.Loading = false
		st.Err = a.t("settings.mcp_root_picker_host_missing")
		return
	}
	if prov.Online() {
		a.loadMCPRootPickerDir(st.CurrentDir)
		return
	}
	if _, ok := prov.(provider.Connector); ok {
		a.connectMCPRootPickerAsync(st)
		return
	}
	st.Offline = true
	st.Loading = false
	st.Connecting = false
	st.Err = a.t("settings.mcp_root_picker_offline")
}

func (a *App) loadMCPRootPickerDir(dir string) {
	st := a.mcpRootPicker
	if st == nil || st.HostID == "" || a.eng == nil || a.eng.Registry == nil {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok || prov == nil {
		st.Loading = false
		st.Err = a.t("settings.mcp_root_picker_host_missing")
		return
	}
	if strings.TrimSpace(dir) == "" {
		dir = prov.HomeDir()
		if dir == "" {
			dir = "/"
		}
	}
	st.CurrentDir = dir
	st.PathInput = a.remotePickerDisplayPath(prov, dir)
	st.Loading = true
	st.Err = ""
	st.Gen++
	gen := st.Gen
	hostID := st.HostID
	if !prov.Online() {
		st.Loading = false
		st.Offline = true
		st.Err = a.t("settings.mcp_root_picker_offline")
		if _, ok := prov.(provider.Connector); ok {
			a.connectMCPRootPickerAsync(st)
		}
		return
	}
	st.Offline = false
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		entries, err := prov.ListDir(ctx, dir)
		cancel()
		var dirs []provider.Entry
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir {
					dirs = append(dirs, entry)
				}
			}
		}
		apply := func() {
			if a.mcpRootPicker != st || st.Gen != gen || st.HostID != hostID {
				return
			}
			st.Loading = false
			st.Offline = !prov.Online()
			if err != nil {
				st.Err = err.Error()
				st.Entries = nil
			} else {
				st.Err = ""
				st.Entries = dirs
			}
			if a.win != nil {
				a.win.Invalidate()
			}
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) confirmMCPRootPicker() {
	st := a.mcpRootPicker
	if st == nil || st.Loading || st.Connecting || st.Offline || st.Err != "" {
		return
	}
	paths := st.selectedPaths()
	if len(paths) == 0 {
		if strings.TrimSpace(st.CurrentDir) == "" {
			return
		}
		paths = []string{st.CurrentDir}
	}
	added := a.addMCPRoots(st.HostID, paths...)
	if added > 0 {
		a.setMCPFeedback(a.tf("settings.mcp_roots_added_fmt", added), false)
	} else {
		a.setMCPFeedback(a.t("settings.mcp_roots_already_added"), false)
	}
	a.closeMCPRootPicker()
}

func (a *App) viewMCPRootPickerModal(c *ui.Context) {
	st := a.mcpRootPicker
	if st == nil {
		return
	}
	p := a.palette
	var prov provider.FileProvider
	if a.eng != nil && a.eng.Registry != nil {
		prov, _ = a.eng.Registry.Get(st.HostID)
	}
	ui.Column(c.Key("mcp-root-picker")).Width(600).Height(500).Padding(18).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, theme.IconFolder).Size(16, 16).TextColor(p.AccentInfo)
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.tf("settings.mcp_root_picker_title", st.HostName)).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				ui.Text(c, a.t("settings.mcp_root_picker_hint")).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			a.viewModalCloseButton(c, "mcp-root-picker-close", false, a.closeMCPRootPicker)
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			upBtn := a.glassIconButton(c, "mcp-root-picker-up", a.t("settings.mcp_root_picker_up"), theme.IconBack, 32)
			a.glassTooltip(c, upBtn, a.t("settings.mcp_root_picker_up"))
			if upBtn.Clicked() && prov != nil {
				a.loadMCPRootPickerDir(formatRemoteParentDir(prov, st.CurrentDir))
			}
			pfScope := a.glassScope(c)
			lg.TextField(c.Key("mcp-root-picker-path"), &st.PathInput, lg.TextFieldOptions{
				Scope:       &pfScope,
				Label:       a.t("settings.mcp_root_picker_path_placeholder"),
				Placeholder: a.t("settings.mcp_root_picker_path_placeholder"),
				FocusColor:  p.AccentInfo,
				OnSubmit: func(string) {
					if prov != nil {
						a.loadMCPRootPickerDir(a.remotePickerParseInput(prov, st.PathInput))
					}
				},
			}).Grow(1).MinWidth(0)
			refBtn := a.glassIconButton(c, "mcp-root-picker-refresh", a.t("settings.mcp_root_picker_refresh"), theme.IconRefresh, 32)
			a.glassTooltip(c, refBtn, a.t("settings.mcp_root_picker_refresh"))
			if refBtn.Clicked() {
				a.retryMCPRootPicker()
			}
		})

		if st.Offline || st.Err != "" {
			msg := st.Err
			if msg == "" {
				msg = a.t("settings.mcp_root_picker_offline")
			}
			ui.Row(c).FillWidth().Padding(7, 10).Gap(8).AlignItems(ui.Center).Radius(6).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, msg).FontSize(11.5).TextColor(p.AccentDanger).Grow(1).MinWidth(0).TruncateMiddle()
				reconn := a.glassButton(c, "mcp-root-picker-reconnect", a.t("settings.mcp_root_picker_reconnect"), glassControlNeutral, nil, true)
				if reconn.Clicked() {
					a.retryMCPRootPicker()
				}
			})
		}

		ui.Box(c).Grow(1).FillWidth().Radius(8).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
			if st.Loading || st.Connecting {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, a.t("settings.mcp_root_picker_loading")).FontSize(12).TextColor(p.TextMuted)
				})
			} else if len(st.Entries) == 0 {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					if st.Err == "" {
						ui.Text(c, a.t("settings.mcp_root_picker_empty")).FontSize(12).TextColor(p.TextMuted)
					}
				})
			} else {
				ui.Scroll(c).Fill().Padding(6).Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, ent := range st.Entries {
							item := ent
							selected := st.Selected[item.Path]
							ui.Row(c.Key("mcp-root-picker-dir:" + item.Path)).FillWidth().Height(32).PaddingX(8).Gap(8).
								AlignItems(ui.Center).Radius(6).Children(func() {
								selectRow := ui.Row(c.Key("mcp-root-picker-select:" + item.Path)).Grow(1).Height(24).
									AlignItems(ui.Center).Gap(8).Cursor(ui.CursorPointer).
									Role(ui.RoleCheckBox).Label(item.Name).Checked(selected)
								selectRow.Children(func() {
									box := ui.Box(c).Size(17, 17).Radius(5).AlignItems(ui.Center).Justify(ui.Center)
									if selected {
										box.Background(p.AccentInfo).Border(1, p.AccentInfo)
									} else {
										box.Border(1, p.BorderStrong)
									}
									box.Children(func() {
										if selected {
											ui.Icon(c, theme.IconCheck).Size(12, 12).TextColor(ui.Hex("#FFFFFF"))
										}
									})
									ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.AccentInfo)
									ui.Text(c, item.Name).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().Grow(1).MinWidth(0).TruncateMiddle()
								})
								if selectRow.Clicked() {
									st.toggle(item.Path)
								}
								openBtn := ui.Box(c.Key("mcp-root-picker-open:"+item.Path)).Size(24, 24).Radius(5).
									AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
									Role(ui.RoleButton).Label(a.tf("settings.mcp_root_picker_open_folder", item.Name))
								if openBtn.Hovered() {
									openBtn.Background(p.BgHover)
								}
								openBtn.Children(func() {
									ui.Icon(c, theme.IconChevronRight).Size(13, 13).TextColor(p.TextMuted)
								})
								if openBtn.Clicked() && prov != nil {
									a.loadMCPRootPickerDir(item.Path)
								}
							})
						}
					})
				})
			}
		})

		selectedPaths := st.selectedPaths()
		selectedCount := len(selectedPaths)
		targetDir := st.CurrentDir
		targetDisplay := a.remotePickerDisplayPath(prov, targetDir)
		footerInfo := targetDisplay
		if selectedCount > 0 {
			footerInfo = a.tf("settings.mcp_root_picker_selected_fmt", selectedCount)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, footerInfo).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			cancel := a.glassButton(c, "mcp-root-picker-cancel", a.t("dialog.cancel"), glassControlNeutral, nil, true)
			if cancel.Clicked() {
				a.closeMCPRootPicker()
			}
			confirmLabel := a.t("settings.mcp_root_picker_add_current")
			if selectedCount > 0 {
				confirmLabel = a.tf("settings.mcp_root_picker_add_selected", selectedCount)
			}
			confirmDisabled := st.Loading || st.Connecting || st.Offline || st.Err != ""
			if selectedCount == 0 && strings.TrimSpace(st.CurrentDir) == "" {
				confirmDisabled = true
			}
			confirm := a.glassPrimaryButton(c, "mcp-root-picker-confirm", confirmLabel, nil, true).Disabled(confirmDisabled)
			if !confirmDisabled && confirm.Clicked() {
				a.confirmMCPRootPicker()
			}
		})
	})
}
