package mainwin

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type remotePickerState struct {
	SourcePaths     []string
	HostID          provider.HostID
	CurrentDir      string
	PathInput       string
	Entries         []provider.Entry
	SelectedSubPath string
	Loading         bool
	Err             string
	ReadOnly        bool
	Offline         bool
	NewFolderOpen   bool
	NewFolderName   string
	Gen             uint64
	Action          string
	SpaceItems      []spacepkg.Item
	AllHosts        bool
}

// OpenSendToRemoteModalAsync safely opens the remote directory picker from any goroutine.
func (a *App) OpenSendToRemoteModalAsync(hostID provider.HostID, localPaths []string) {
	pathsCopy := append([]string(nil), localPaths...)
	if a.win != nil {
		a.win.Update(func() {
			a.OpenSendToRemoteModal(hostID, pathsCopy)
		})
		return
	}
	a.OpenSendToRemoteModal(hostID, pathsCopy)
}

// OpenSendToRemoteModal opens the remote target directory picker for uploading localPaths.
// If hostID is empty, the modal selects the first available remote host and displays a host switcher.
func (a *App) OpenSendToRemoteModal(hostID provider.HostID, localPaths []string) {
	if len(localPaths) == 0 {
		return
	}
	var cleanPaths []string
	for _, p := range localPaths {
		p = strings.TrimSpace(p)
		if p != "" {
			cleanPaths = append(cleanPaths, p)
		}
	}
	if len(cleanPaths) == 0 {
		return
	}

	hosts := a.remoteHosts()
	chosenHost := hostID
	if chosenHost == "" && len(hosts) > 0 {
		chosenHost = hosts[0].ID
	}

	// Explorer launches one process per selected file, so a multi-file
	// "Send to Sonar" reaches an already-open send picker as several calls.
	// Merge those paths instead of replacing the pending selection.
	if a.remotePickerOpen && a.remotePicker != nil && a.remotePicker.Action == "" &&
		(hostID == "" || hostID == a.remotePicker.HostID) && len(a.remotePicker.SourcePaths) > 0 {
		seen := make(map[string]bool, len(a.remotePicker.SourcePaths))
		for _, p := range a.remotePicker.SourcePaths {
			seen[p] = true
		}
		changed := false
		for _, p := range cleanPaths {
			if !seen[p] {
				a.remotePicker.SourcePaths = append(a.remotePicker.SourcePaths, p)
				seen[p] = true
				changed = true
			}
		}
		if changed && a.win != nil {
			a.win.Invalidate()
		}
		return
	}

	st := &remotePickerState{
		SourcePaths: cleanPaths,
		HostID:      chosenHost,
	}
	a.remotePicker = st
	a.remotePickerOpen = true

	if chosenHost != "" {
		a.selectRemotePickerHost(chosenHost)
	}
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) closeRemotePicker() {
	a.remotePickerOpen = false
	a.remotePicker = nil
}

// OpenSpaceDestinationModal opens the shared destination picker for staged items.
func (a *App) OpenSpaceDestinationModal(action string, items []spacepkg.Item) {
	if len(items) == 0 || a.eng == nil || a.eng.SpaceOps == nil {
		return
	}
	st := &remotePickerState{
		Action:     action,
		SpaceItems: append([]spacepkg.Item(nil), items...),
		AllHosts:   true,
		HostID:     provider.LocalHostID,
	}
	a.remotePicker = st
	a.remotePickerOpen = true
	a.selectRemotePickerHost(provider.LocalHostID)
}

func (a *App) pickerHosts(st *remotePickerState) []provider.HostInfo {
	if st == nil || !st.AllHosts {
		return a.remoteHosts()
	}
	all := a.eng.Registry.Hosts()
	out := make([]provider.HostInfo, 0, len(all))
	for _, h := range all {
		if h.ID == provider.LocalHostID {
			out = append(out, h)
		}
	}
	for _, h := range all {
		if h.ID != provider.LocalHostID {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) remoteHosts() []provider.HostInfo {
	if a.eng == nil || a.eng.Registry == nil {
		return nil
	}
	all := a.eng.Registry.Hosts()
	var out []provider.HostInfo
	for _, h := range all {
		if h.ID != provider.LocalHostID {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) selectRemotePickerHost(hostID provider.HostID) {
	st := a.remotePicker
	if st == nil {
		return
	}
	st.HostID = hostID
	st.SelectedSubPath = ""
	st.NewFolderOpen = false
	st.NewFolderName = ""
	st.Err = ""

	startDir := "/"
	if a.eng != nil && a.eng.Transfers != nil && hostID != provider.LocalHostID {
		if last := a.eng.Transfers.LastRemoteUploadDir(hostID); last != "" {
			startDir = last
		}
	}
	if prov, ok := a.eng.Registry.Get(hostID); ok {
		if (startDir == "/" || st.AllHosts) && prov.HomeDir() != "" {
			startDir = prov.HomeDir()
		}
		st.ReadOnly = !prov.Capabilities().Writable || a.isReadOnlyPathForHost(hostID, startDir)
		st.Offline = !prov.Online()
	}
	a.loadRemotePickerDir(startDir)
}

func (a *App) loadRemotePickerDir(dir string) {
	st := a.remotePicker
	if st == nil || st.HostID == "" {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok {
		st.Err = "Host not found"
		return
	}
	if dir == "" {
		dir = prov.HomeDir()
		if dir == "" {
			dir = "/"
		}
	}
	st.CurrentDir = dir
	st.PathInput = a.remotePickerDisplayPath(prov, dir)
	st.SelectedSubPath = ""
	st.Loading = true
	st.Err = ""
	st.Gen++
	gen := st.Gen
	hostID := st.HostID

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		entries, err := prov.ListDir(ctx, dir)
		cancel()

		var dirs []provider.Entry
		if err == nil {
			for _, e := range entries {
				if e.IsDir {
					dirs = append(dirs, e)
				}
			}
		}

		apply := func() {
			if a.remotePicker == nil || a.remotePicker.Gen != gen || a.remotePicker.HostID != hostID {
				return
			}
			a.remotePicker.Loading = false
			a.remotePicker.Offline = !prov.Online()
			a.remotePicker.ReadOnly = !prov.Capabilities().Writable || a.isReadOnlyPathForHost(hostID, dir)
			if err != nil {
				a.remotePicker.Err = err.Error()
				a.remotePicker.Entries = nil
			} else {
				a.remotePicker.Err = ""
				a.remotePicker.Entries = dirs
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

func (a *App) remotePickerDisplayPath(prov provider.FileProvider, raw string) string {
	if prov != nil && prov.Kind() == "s3" {
		return s3prov.DisplayPath(raw)
	}
	return raw
}

func (a *App) remotePickerParseInput(prov provider.FileProvider, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return prov.HomeDir()
	}
	if prov != nil && prov.Kind() == "s3" {
		return s3prov.DirectoryPath(raw)
	}
	if prov != nil && prov.Kind() == "local" {
		return filepath.Clean(raw)
	}
	return path.Clean(raw)
}

func (a *App) createRemotePickerFolder() {
	st := a.remotePicker
	if st == nil || st.HostID == "" {
		return
	}
	name := strings.TrimSpace(st.NewFolderName)
	if name == "" || strings.ContainsAny(name, `/\`) {
		return
	}
	prov, ok := a.eng.Registry.Get(st.HostID)
	if !ok {
		return
	}
	var target string
	var err error
	if pr, ok := prov.(provider.PathResolver); ok {
		target, err = pr.JoinChild(st.CurrentDir, name, true)
	} else {
		target = path.Join(st.CurrentDir, name)
	}
	if err != nil {
		st.Err = err.Error()
		return
	}
	st.NewFolderOpen = false
	st.NewFolderName = ""
	st.Loading = true

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		mkErr := prov.Mkdir(ctx, target)
		cancel()
		apply := func() {
			if a.remotePicker == nil {
				return
			}
			if mkErr != nil {
				a.remotePicker.Loading = false
				a.remotePicker.Err = mkErr.Error()
			} else {
				a.loadRemotePickerDir(target)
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

func (a *App) confirmRemotePickerSend() {
	st := a.remotePicker
	if st == nil || st.HostID == "" || st.ReadOnly {
		return
	}
	destDir := st.CurrentDir
	if st.SelectedSubPath != "" {
		destDir = st.SelectedSubPath
	}
	hostID := st.HostID
	if st.AllHosts && len(st.SpaceItems) > 0 {
		items := append([]spacepkg.Item(nil), st.SpaceItems...)
		action := st.Action
		if a.eng != nil && a.eng.Transfers != nil && hostID != provider.LocalHostID {
			a.eng.Transfers.SetLastRemoteUploadDir(hostID, destDir)
		}
		a.closeRemotePicker()
		if action == "move" {
			a.launchSpaceBatch(spacepkg.ActionMove, items, hostID, destDir)
		} else {
			a.launchSpaceBatch(spacepkg.ActionCopy, items, hostID, destDir)
		}
		return
	}
	paths := append([]string(nil), st.SourcePaths...)
	if a.eng != nil && a.eng.Transfers != nil {
		a.eng.Transfers.SetLastRemoteUploadDir(hostID, destDir)
	}
	a.closeRemotePicker()
	a.initiateTransfer(provider.LocalHostID, hostID, paths, destDir, nil)
}

func (a *App) viewRemoteDirPickerModal(c *ui.Context) {
	st := a.remotePicker
	if st == nil {
		return
	}
	p := a.palette
	hosts := a.pickerHosts(st)
	var prov provider.FileProvider
	if st.HostID != "" && a.eng != nil && a.eng.Registry != nil {
		prov, _ = a.eng.Registry.Get(st.HostID)
	}

	ui.Column(c).Width(580).Height(480).Padding(18).Gap(10).Children(func() {
		// Header
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, theme.IconSend).Size(16, 16).TextColor(p.TechBlue)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				titleKey := "transfer.picker_title"
				if st.AllHosts {
					titleKey = "space.picker_send_title"
					if st.Action == "move" {
						titleKey = "space.picker_move_title"
					}
				}
				ui.Text(c, a.t(titleKey)).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
				var srcSummary string
				if st.AllHosts && len(st.SpaceItems) > 0 {
					if len(st.SpaceItems) == 1 {
						srcSummary = a.tf("space.picker_sources_one", st.SpaceItems[0].Name)
					} else {
						srcSummary = a.tf("space.picker_sources_many", len(st.SpaceItems), st.SpaceItems[0].Name)
					}
				} else if len(st.SourcePaths) == 1 {
					srcSummary = a.tf("transfer.picker_sources_one", filepath.Base(st.SourcePaths[0]))
				} else {
					srcSummary = a.tf("transfer.picker_sources_many", len(st.SourcePaths), filepath.Base(st.SourcePaths[0]))
				}
				ui.Text(c, srcSummary).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			})
			closeBtn := ui.Box(c.Key("rpicker:close")).Size(26, 26).Radius(99).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if closeBtn.Hovered() {
				closeBtn.Background(p.BgHover)
			}
			closeBtn.Children(func() {
				ui.Icon(c, theme.IconClose).Size(13, 13).TextColor(p.TextSecondary)
			})
			if closeBtn.Clicked() {
				a.closeRemotePicker()
			}
		})

		if len(hosts) == 0 {
			ui.Column(c).Grow(1).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.t("transfer.picker_no_hosts")).FontSize(12.5).TextColor(p.TextMuted)
			})
			return
		}

		// Host switcher strip
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, a.t("transfer.picker_host_label")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			for _, h := range hosts {
				host := h
				active := host.ID == st.HostID
				bg := p.BgCanvas
				border := p.BorderSubtle
				fg := p.TextSecondary
				if active {
					bg = p.BgActive
					border = p.BorderStrong
					fg = p.TextPrimary
				}
				chip := ui.Row(c.Key("rpicker-host:"+string(host.ID))).Padding(4, 9).Gap(5).
					AlignItems(ui.Center).Radius(6).Background(bg).Border(1, border).Cursor(ui.CursorPointer)
				chip.Children(func() {
					dotCol := p.TechBlue
					if !host.Online {
						dotCol = p.TextMuted
					}
					ui.Box(c).Size(6, 6).Radius(99).Background(dotCol)
					ui.Text(c, host.Name).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
				})
				if chip.Clicked() && host.ID != st.HostID {
					a.selectRemotePickerHost(host.ID)
				}
			}
		})

		// Path bar + Up + Refresh + New Folder
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			upBtn := ui.Box(c.Key("rpicker:up")).Size(28, 28).Radius(6).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).
				Cursor(ui.CursorPointer)
			a.glassTooltip(c, upBtn, a.t("transfer.picker_up"))
			upBtn.Children(func() {
				ui.Icon(c, theme.IconBack).Size(13, 13).TextColor(p.TextSecondary)
			})
			if upBtn.Clicked() {
				a.loadRemotePickerDir(formatRemoteParentDir(prov, st.CurrentDir))
			}

			pathIn := a.styledTextInput(c.Key("rpicker:path-input"), &st.PathInput).
				Placeholder(a.t("transfer.picker_path_placeholder")).Height(28)
			if pathIn.Submitted() && prov != nil {
				a.loadRemotePickerDir(a.remotePickerParseInput(prov, st.PathInput))
			}

			refBtn := ui.Box(c.Key("rpicker:refresh")).Size(28, 28).Radius(6).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			refBtn.Children(func() {
				ui.Icon(c, theme.IconRefresh).Size(13, 13).TextColor(p.TextSecondary)
			})
			if refBtn.Clicked() {
				a.loadRemotePickerDir(st.CurrentDir)
			}

			if !st.ReadOnly {
				nfBtn := ui.Row(c.Key("rpicker:new-folder")).Height(28).PaddingX(8).Gap(5).
					AlignItems(ui.Center).Radius(6).Background(p.BgCanvas).
					Border(1, p.BorderSubtle).Cursor(ui.CursorPointer)
				nfBtn.Children(func() {
					ui.Icon(c, theme.IconFolderPlus).Size(13, 13).TextColor(p.TextSecondary)
					ui.Text(c, a.t("transfer.picker_new_folder")).FontSize(11.5).TextColor(p.TextPrimary).SingleLine()
				})
				if nfBtn.Clicked() {
					st.NewFolderOpen = !st.NewFolderOpen
					st.NewFolderName = ""
				}
			}
		})

		// Inline New Folder creation bar
		if st.NewFolderOpen {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
				nfIn := a.styledTextInput(c.Key("rpicker:nf-input"), &st.NewFolderName).
					Placeholder(a.t("transfer.picker_new_folder_ph")).Height(28)
				if nfIn.Submitted() {
					a.createRemotePickerFolder()
				}
				createBtn := ui.Box(c.Key("rpicker:nf-create")).Padding(5, 10).Radius(6).
					Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, a.t("transfer.picker_create")).FontSize(11.5).FontWeight(500).TextColor(p.BgCanvas).SingleLine()
				})
				if createBtn.Clicked() {
					a.createRemotePickerFolder()
				}
			})
		}

		// Offline / ReadOnly / Error banners
		if st.ReadOnly {
			ui.Box(c).FillWidth().Padding(7, 10).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, a.t("transfer.picker_readonly")).FontSize(11.5).TextColor(p.AccentDanger)
			})
		} else if st.Offline || st.Err != "" {
			msg := st.Err
			if msg == "" {
				msg = a.t("transfer.picker_offline")
			}
			ui.Row(c).FillWidth().Padding(7, 10).Gap(8).AlignItems(ui.Center).Radius(6).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				ui.Text(c, msg).FontSize(11.5).TextColor(p.AccentDanger).Grow(1)
				reconn := ui.Box(c.Key("rpicker:reconnect")).Padding(3, 8).Radius(5).Background(p.BgActive).Cursor(ui.CursorPointer).Children(func() {
					ui.Text(c, a.t("transfer.picker_reconnect")).FontSize(11).TextColor(p.TextPrimary).SingleLine()
				})
				if reconn.Clicked() {
					a.loadRemotePickerDir(st.CurrentDir)
				}
			})
		}

		// Body: left quick locations (Home + Remote Favorites) + right folder list
		ui.Row(c).Grow(1).FillWidth().Gap(10).Children(func() {
			// Quick shortcuts column
			ui.Column(c).Width(144).FillHeight().Padding(6).Gap(3).Radius(8).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
				if prov != nil {
					homeDir := prov.HomeDir()
					if homeDir == "" {
						homeDir = "/"
					}
					a.remotePickerQuickRow(c, "rpq:home", a.t("transfer.picker_home"), homeDir, st.CurrentDir == homeDir)
					if fp, ok := prov.(provider.HostFavoritesProvider); ok {
						if favs, known := fp.HostFavorites(); known {
							for idx, fav := range favs {
								lbl := fav.Label
								if lbl == "" {
									lbl = path.Base(fav.Path)
								}
								a.remotePickerQuickRow(c, fmt.Sprintf("rpq:fav:%d", idx), lbl, fav.Path, st.CurrentDir == fav.Path)
							}
						}
					}
				}
			})

			// Subfolders list
			ui.Box(c).Grow(1).FillHeight().Radius(8).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				if st.Loading {
					ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, a.t("transfer.picker_loading")).FontSize(12).TextColor(p.TextMuted)
					})
				} else if len(st.Entries) == 0 {
					ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, a.t("transfer.picker_empty")).FontSize(12).TextColor(p.TextMuted)
					})
				} else {
					ui.Scroll(c).Fill().Padding(6).Children(func() {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							for i, ent := range st.Entries {
								item := ent
								selected := st.SelectedSubPath == item.Path
								row := ui.Row(c.Key(fmt.Sprintf("rpicker-dir:%d:%s", i, item.Path))).
									FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).
									Radius(6).Cursor(ui.CursorPointer)
								if selected {
									row.Background(p.BgActive)
								} else if row.Hovered() {
									row.Background(p.BgHover)
								}
								row.Children(func() {
									ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.TextSecondary)
									ui.Text(c, item.Name).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().Grow(1)
									ui.Icon(c, theme.IconChevronRight).Size(12, 12).TextColor(p.TextMuted)
								})
								if row.DoubleClicked() {
									a.loadRemotePickerDir(item.Path)
								} else if row.Clicked() {
									st.SelectedSubPath = item.Path
								}
							}
						})
					})
				}
			})
		})

		// Footer: target path preview + Cancel + Send Here
		targetDir := st.CurrentDir
		if st.SelectedSubPath != "" {
			targetDir = st.SelectedSubPath
		}
		targetDisplay := a.remotePickerDisplayPath(prov, targetDir)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, targetDisplay).FontSize(11).TextColor(p.TextMuted).SingleLine().Grow(1)

			cancelBtn := ui.Box(c.Key("rpicker:cancel")).Padding(6, 12).Radius(6).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.closeRemotePicker()
			}

			sendBtn := ui.Box(c.Key("rpicker:confirm")).Padding(6, 14).Radius(6).Cursor(ui.CursorPointer)
			if st.ReadOnly || st.HostID == "" {
				sendBtn.Background(p.BgActive).Children(func() {
					ui.Text(c, a.t("transfer.picker_send_here")).FontSize(12.5).TextColor(p.TextMuted)
				})
			} else {
				confirmLbl := a.t("transfer.picker_send_here")
				if st.AllHosts {
					confirmLbl = a.t("space.picker_send_here")
					if st.Action == "move" {
						confirmLbl = a.t("space.picker_move_here")
					}
				}
				sendBtn.Background(p.TextPrimary).Children(func() {
					ui.Text(c, confirmLbl).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
				})
				if sendBtn.Clicked() {
					a.confirmRemotePickerSend()
				}
			}
		})
	})
}

func (a *App) remotePickerQuickRow(c *ui.Context, key, label, target string, active bool) {
	p := a.palette
	row := ui.Row(c.Key(key)).FillWidth().Height(28).PaddingX(8).Gap(6).
		AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	if active {
		row.Background(p.BgActive)
	} else if row.Hovered() {
		row.Background(p.BgHover)
	}
	row.Children(func() {
		ui.Icon(c, theme.IconFolder).Size(13, 13).TextColor(p.TextMuted)
		ui.Text(c, label).FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
	})
	if row.Clicked() {
		a.loadRemotePickerDir(target)
	}
}
