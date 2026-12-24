package mainwin

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	wsdef "github.com/11ucas/sonar/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func (a *App) openWorkspaceEditor(wsID string) {
	a.markWindowInteracted()
	a.workspaceEditOpen = true
	a.workspaceEditErr = ""
	a.workspaceEditConfirmOverwrite = false
	a.workspaceEditBaseRev = a.workspaceMemberVersion
	a.workspaceEditBaseSnapshot = nil
	if wsID == "" {
		a.workspaceEditID = ""
		a.workspaceEditName = ""
		a.workspaceEditIcon = "folder"
		a.workspaceEditColor = ""
		a.workspaceEditMembers = nil
		a.workspacePickerHost = provider.LocalHostID
		a.workspacePickerDir = a.homeDir
		a.loadWorkspacePickerDir(a.workspacePickerDir)
		return
	}
	ws, ok := wsdef.Find(a.workspacesSnapshot(), wsID)
	if !ok {
		a.workspaceEditOpen = false
		return
	}
	base := ws
	base.Members = slices.Clone(ws.Members)
	a.workspaceEditBaseSnapshot = &base
	a.workspaceEditID = ws.ID
	a.workspaceEditName = ws.Name
	a.workspaceEditIcon = ws.Icon
	if a.workspaceEditIcon == "" {
		a.workspaceEditIcon = "folder"
	}
	a.workspaceEditColor = ws.Color
	a.workspaceEditMembers = slices.Clone(ws.Members)
	a.workspacePickerHost = provider.LocalHostID
	a.workspacePickerDir = a.homeDir
	a.loadWorkspacePickerDir(a.workspacePickerDir)
}

func (a *App) closeWorkspaceEditor() {
	a.workspaceEditOpen = false
	a.workspaceEditErr = ""
	a.workspaceEditConfirmOverwrite = false
	a.workspaceEditMembers = nil
	a.workspaceEditBaseSnapshot = nil
	a.workspacePickerEntries = nil
	a.workspacePickerErr = ""
}

func (a *App) loadWorkspacePickerDir(dir string) {
	if a.eng == nil || a.eng.Registry == nil {
		return
	}
	hostID := a.workspacePickerHost
	if hostID == "" {
		hostID = provider.LocalHostID
	}
	prov, ok := a.eng.Registry.Get(hostID)
	if !ok {
		a.workspacePickerErr = a.t("note.host_unavailable")
		a.workspacePickerEntries = nil
		return
	}
	if dir == "" {
		dir = prov.HomeDir()
		if dir == "" {
			dir = "/"
		}
	}
	dir = cleanPathForHost(hostID, dir)
	a.workspacePickerDir = dir
	a.workspacePickerErr = ""
	entries, err := prov.ListDir(context.Background(), dir)
	a.workspacePickerEntries = nil
	if err != nil {
		a.workspacePickerErr = err.Error()
		return
	}
	for _, e := range entries {
		e.HostID = hostID
		a.workspacePickerEntries = append(a.workspacePickerEntries, e)
	}
}

func (a *App) workspacePickerToggleMember(ent provider.Entry) {
	key := wsdef.MemberKey(ent.HostID, ent.Path)
	for i, m := range a.workspaceEditMembers {
		if wsdef.MemberKey(provider.HostID(m.HostID), m.Path) == key {
			a.workspaceEditMembers = append(a.workspaceEditMembers[:i], a.workspaceEditMembers[i+1:]...)
			return
		}
	}
	a.workspaceEditMembers = append(a.workspaceEditMembers, wsdef.MemberFromEntry(ent))
}

func (a *App) workspacePickerIsMember(ent provider.Entry) bool {
	key := wsdef.MemberKey(ent.HostID, ent.Path)
	for _, m := range a.workspaceEditMembers {
		if wsdef.MemberKey(provider.HostID(m.HostID), m.Path) == key {
			return true
		}
	}
	return false
}

// workspacesEqual compares two workspace definitions field-by-field
// (members in order) for the editor conflict guard.
func workspacesEqual(a, b config.WorkspaceConfig) bool {
	if a.ID != b.ID || a.Name != b.Name || a.Icon != b.Icon || a.Color != b.Color || a.Version != b.Version {
		return false
	}
	if len(a.Members) != len(b.Members) {
		return false
	}
	for i := range a.Members {
		if a.Members[i] != b.Members[i] {
			return false
		}
	}
	return true
}

func (a *App) saveWorkspaceEditor() {
	a.workspaceEditErr = ""
	name := strings.TrimSpace(a.workspaceEditName)
	if name == "" {
		a.workspaceEditErr = a.t("workspace.name_required")
		return
	}
	items := a.workspacesSnapshot()
	if wsdef.NameTaken(items, name, a.workspaceEditID) {
		a.workspaceEditErr = a.t("workspace.name_taken")
		return
	}
	// Multi-window last-write-wins guard (Q24): compare against the
	// snapshot taken when the editor opened. Read the latest engine
	// snapshot rather than the per-window cache so a peer window's write
	// is detected even before SyncFromConfig reaches this window.
	if a.workspaceEditID != "" && !a.workspaceEditConfirmOverwrite {
		if cur, ok := wsdef.Find(items, a.workspaceEditID); ok {
			base := a.workspaceEditBaseSnapshot
			if base == nil || !workspacesEqual(*base, cur) {
				a.workspaceEditErr = a.t("workspace.conflict_overwrite")
				a.workspaceEditConfirmOverwrite = true
				return
			}
		}
	}
	if a.workspaceEditID == "" {
		ws := config.WorkspaceConfig{
			ID:      wsdef.NewID(),
			Name:    name,
			Icon:    a.workspaceEditIcon,
			Color:   a.workspaceEditColor,
			Version: wsdef.CurrentVersion,
			Members: slices.Clone(a.workspaceEditMembers),
		}
		items = append(items, ws)
		a.persistWorkspaces(items)
		a.statusNote = a.tf("note.workspace_created", name)
		a.closeWorkspaceEditor()
		a.saveConfigAsync()
		a.notifyPrefsChanged()
		return
	}
	idx := wsdef.IndexOf(items, a.workspaceEditID)
	if idx < 0 {
		a.workspaceEditErr = a.t("workspace.name_taken")
		return
	}
	items[idx].Name = name
	items[idx].Icon = a.workspaceEditIcon
	items[idx].Color = a.workspaceEditColor
	items[idx].Version = wsdef.CurrentVersion
	items[idx].Members = slices.Clone(a.workspaceEditMembers)
	a.persistWorkspaces(items)
	a.statusNote = a.tf("note.workspace_updated", name)
	a.closeWorkspaceEditor()
	a.refreshWorkspaceTabs(a.workspaceEditID)
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) viewWorkspaceEditorModal(c *ui.Context) {
	p := a.palette
	title := a.t("workspace.create")
	if a.workspaceEditID != "" {
		title = a.t("workspace.edit")
	}
	ui.Column(c).Width(680).MaxHeight(680).Padding(18).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			a.viewModalCloseButton(c, "workspace-editor:close", false, func() { a.closeWorkspaceEditor() })
		})

		// The middle (icon/color/picker/selected members) scrolls so the
		// footer buttons stay visible even on short windows; a plain
		// MaxHeight column would clip them.
		ui.Scroll(c).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				field := ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
					Background(p.BgInput).Border(1, p.BorderStrong).Radius(7)
				field.Children(func() {
					inp := a.styledTextInput(c, &a.workspaceEditName).Placeholder(a.t("workspace.name_placeholder"))
					if inp.Submitted() {
						a.saveWorkspaceEditor()
					}
				})
				a.highlightFocusedInputFrame(field)

				ui.Text(c, a.t("workspace.icon")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
				const iconsPerRow = 12
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					for start := 0; start < len(workspaceIconPresets); start += iconsPerRow {
						end := min(start+iconsPerRow, len(workspaceIconPresets))
						ui.Row(c.Key(fmt.Sprintf("workspace-icon-row:%d", start))).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
							for _, key := range workspaceIconPresets[start:end] {
								k := key
								btn := ui.Box(c.Key("workspace-icon:"+k)).Size(30, 30).Radius(7).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
								if a.workspaceEditIcon == k {
									btn.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
								} else if btn.Hovered() {
									btn.Background(p.BgHover)
								}
								btn.Children(func() {
									ui.Text(c, workspaceIconGlyph(k)).FontSize(15).SingleLine()
								})
								if btn.Clicked() {
									a.workspaceEditIcon = k
								}
							}
						})
					}
				})

				ui.Text(c, a.t("workspace.color")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					noneBtn := ui.Box(c.Key("workspace-color:none")).Size(30, 30).Radius(99).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					if a.workspaceEditColor == "" {
						noneBtn.Background(p.AccentInfoBg).Border(1, p.AccentInfo)
					} else if noneBtn.Hovered() {
						noneBtn.Background(p.BgHover)
					}
					noneBtn.Children(func() {
						ui.Text(c, a.t("workspace.color_none")).FontSize(11).TextColor(p.TextSecondary)
					})
					if noneBtn.Clicked() {
						a.workspaceEditColor = ""
					}
					for _, key := range workspaceColorPresets {
						k := key
						sw := ui.Box(c.Key("workspace-color:"+k)).Size(24, 24).Radius(99).Background(a.workspaceColorForKey(k)).Cursor(ui.CursorPointer)
						if a.workspaceEditColor == k {
							sw.Border(2, p.TextPrimary)
						}
						if sw.Clicked() {
							a.workspaceEditColor = k
						}
					}
					ui.Spacer(c).Grow(1)
					preview := ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 8).Radius(6)
					accentCol, hasColor := a.workspaceAccentColor(a.workspaceEditColor)
					if hasColor {
						preview.Background(accentCol.Alpha(0.16)).Border(1, accentCol.Alpha(0.45))
					} else {
						preview.Background(p.BgHover)
					}
					preview.Children(func() {
						a.viewWorkspaceIcon(c, a.workspaceEditIcon, 15)
						lbl := strings.TrimSpace(a.workspaceEditName)
						if lbl == "" {
							lbl = a.t("workspace.name_placeholder")
						}
						ui.Text(c, lbl).FontSize(13).TextColor(p.TextPrimary)
						if hasColor {
							ui.Box(c).Size(6, 6).Radius(99).Background(accentCol)
						}
					})
				})

				ui.Text(c, a.t("workspace.members")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
				ui.Text(c, a.t("workspace.pick_hint")).FontSize(11).TextColor(p.TextMuted)
				a.viewWorkspacePicker(c)

				ui.Text(c, a.t("workspace.selected")).FontSize(11.5).FontWeight(500).TextColor(p.TextSecondary)
				if len(a.workspaceEditMembers) == 0 {
					ui.Text(c, a.t("workspace.no_members")).FontSize(12).TextColor(p.TextMuted)
				} else {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						for i, m := range a.workspaceEditMembers {
							idx := i
							member := m
							ui.Row(c.Key(fmt.Sprintf("workspace-member:%d", idx))).FillWidth().Gap(8).AlignItems(ui.Center).Padding(4, 8).Radius(6).Background(p.BgHover).Children(func() {
								ui.Icon(c, func() *ui.SVG {
									if member.IsDir {
										return theme.IconFolder
									}
									return theme.IconFile
								}()).Size(15, 15).TextColor(p.TextSecondary)
								ui.Column(c).Grow(1).MinWidth(0).Children(func() {
									ui.Text(c, wsdef.DisplayNameOf(member)).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
									ui.Text(c, "@"+a.hostDisplayLabel(provider.HostID(member.HostID))+" · "+member.Path).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
								})
								rm := ui.Box(c.Key(fmt.Sprintf("workspace-member-remove:%d", idx))).Size(24, 24).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
								rm.Children(func() { ui.Icon(c, theme.IconClose).Size(13, 13).TextColor(p.TextSecondary) })
								if rm.Clicked() {
									a.workspaceEditMembers = append(a.workspaceEditMembers[:idx], a.workspaceEditMembers[idx+1:]...)
								}
							})
						}
					})
				}
			})
		})

		if a.workspaceEditErr != "" {
			ui.Text(c, a.workspaceEditErr).FontSize(11.5).TextColor(p.AccentDanger)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := a.glassActionButton(c, "workspace-editor:cancel", a.t("dialog.cancel"), glassControlNeutral)
			if cancelBtn.Clicked() {
				a.closeWorkspaceEditor()
			}
			okBtn := a.glassActionButton(c, "workspace-editor:save", a.t("dialog.confirm"), glassControlAccent)
			if okBtn.Clicked() {
				a.saveWorkspaceEditor()
			}
		})
	})
}

func (a *App) viewWorkspacePicker(c *ui.Context) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			hosts := a.allHostsForPicker()
			for _, h := range hosts {
				host := h
				label := host.Name
				if host.ID == provider.LocalHostID {
					label = a.t("device.local_badge")
				}
				btn := ui.Box(c.Key("workspace-pick-host:"+string(host.ID))).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
				active := a.workspacePickerHost == host.ID
				if active {
					btn.Background(p.AccentInfoBg)
				} else if btn.Hovered() {
					btn.Background(p.BgHover)
				}
				btn.Children(func() {
					col := p.TextSecondary
					if active {
						col = p.TextPrimary
					}
					if !host.Online {
						col = col.Alpha(0.55)
					}
					ui.Text(c, label).FontSize(12).TextColor(col)
				})
				if btn.Clicked() && host.Online {
					a.workspacePickerHost = host.ID
					start := host.HomeDir
					if start == "" {
						start = "/"
					}
					a.loadWorkspacePickerDir(start)
				} else if btn.Clicked() && !host.Online {
					a.workspacePickerErr = a.tf("workspace.member_offline", host.Name)
				}
			}
		})
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.workspacePickerDir).FontSize(11.5).TextColor(p.TextMuted).Grow(1).SingleLine().TruncateMiddle()
			parent := dirPathForHost(a.workspacePickerHost, a.workspacePickerDir)
			if parent != a.workspacePickerDir && parent != "" {
				up := ui.Box(c.Key("workspace-pick-up")).Padding(3, 8).Radius(5).Cursor(ui.CursorPointer).Background(p.BgHover)
				up.Children(func() { ui.Text(c, "..").FontSize(12).TextColor(p.TextSecondary) })
				if up.Clicked() {
					a.loadWorkspacePickerDir(parent)
				}
			}
		})
		if a.workspacePickerErr != "" {
			ui.Text(c, a.workspacePickerErr).FontSize(11.5).TextColor(p.AccentDanger)
		}
		ui.Scroll(c).FillWidth().Height(180).ScrollbarStyle(fileTreeScrollbarStyle()).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if len(a.workspacePickerEntries) == 0 {
					ui.Text(c, a.t("pane.empty")).FontSize(12).TextColor(p.TextMuted).Padding(8)
				}
				for _, ent := range a.workspacePickerEntries {
					e := ent
					row := ui.Row(c.Key("workspace-pick:"+string(e.HostID)+":"+e.Path)).FillWidth().Gap(8).AlignItems(ui.Center).Padding(4, 8).Radius(6).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(p.BgHover)
					}
					row.Children(func() {
						chk := ui.Box(c).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
						if a.workspacePickerIsMember(e) {
							chk.Background(p.AccentInfo).Children(func() {
								ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(ui.Hex("#FFFFFF"))
							})
						} else {
							chk.Border(1, p.BorderDefault)
						}
						icon := theme.IconFile
						if e.IsDir {
							icon = theme.IconFolder
						}
						ui.Icon(c, icon).Size(15, 15).TextColor(p.TextSecondary)
						ui.Text(c, e.Name).FontSize(12.5).TextColor(p.TextPrimary).Grow(1).SingleLine().TruncateMiddle()
						if e.IsDir {
							// Separate tap target: chevron enters the folder
							// without toggling membership.
							chev := ui.Box(c.Key("workspace-pick-enter:"+string(e.HostID)+":"+e.Path)).Size(22, 22).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
							if chev.Hovered() {
								chev.Background(p.AccentInfoBg)
							}
							chev.Children(func() {
								ui.Text(c, "›").FontSize(14).TextColor(p.TextMuted)
							})
							if chev.Clicked() {
								a.loadWorkspacePickerDir(e.Path)
							}
						}
					})
					if row.Clicked() {
						a.workspacePickerToggleMember(e)
					}
				}
			})
		})
	})
}

func (a *App) allHostsForPicker() []provider.HostInfo {
	if a.eng == nil || a.eng.Registry == nil {
		return nil
	}
	return a.eng.Registry.Hosts()
}

func (a *App) requestWorkspaceMemberDelete(t *Tab, ents []provider.Entry) {
	if t == nil || len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	a.workspaceDeleteTab = t
	a.workspaceDeleteEntries = append([]provider.Entry(nil), ents...)
	a.workspaceDeleteDirWarn = false
	for _, e := range ents {
		if e.IsDir {
			a.workspaceDeleteDirWarn = true
		}
		if rm, ok := a.workspaceMemberForEntry(t, e); ok && rm.Entry.IsDir {
			a.workspaceDeleteDirWarn = true
		}
	}
	a.workspaceDeleteOpen = true
}

func (a *App) cancelWorkspaceMemberDelete() {
	a.workspaceDeleteOpen = false
	a.workspaceDeleteTab = nil
	a.workspaceDeleteEntries = nil
}

func (a *App) confirmRemoveMembersOnly() {
	t := a.workspaceDeleteTab
	ents := a.workspaceDeleteEntries
	a.cancelWorkspaceMemberDelete()
	if t == nil || !t.workspaceView() {
		return
	}
	keys := make([]string, 0, len(ents))
	for _, e := range ents {
		keys = append(keys, memberKeyForEntry(e))
	}
	n := a.removeMembersFromWorkspace(t.WorkspaceID, keys)
	if n > 0 {
		if len(ents) == 1 {
			a.statusNote = a.tf("note.workspace_member_removed", ents[0].Name)
		} else {
			a.statusNote = a.tf("note.workspace_members_removed", len(ents))
		}
	}
}

func (a *App) confirmDeleteRealMembers() {
	t := a.workspaceDeleteTab
	ents := append([]provider.Entry(nil), a.workspaceDeleteEntries...)
	a.cancelWorkspaceMemberDelete()
	if t == nil || len(ents) == 0 {
		return
	}
	// Only available (non-missing/offline) members reach the danger button.
	available := make([]provider.Entry, 0, len(ents))
	for _, e := range ents {
		if rm, ok := a.workspaceMemberForEntry(t, e); ok {
			if rm.unavailable() {
				continue
			}
			available = append(available, rm.Entry)
		} else {
			available = append(available, e)
		}
	}
	if len(available) == 0 {
		return
	}
	a.deleteRealEntriesFromWorkspace(t, available)
}

// deleteRealEntriesFromWorkspace deletes the real files behind workspace
// members, grouped by host. Each provider keeps its dedicated flow (S3
// permanent-delete task, Android single-file confirm task, iCloud
// container-protection + its own confirm modal, otherwise the engine
// trash). Member references are removed only after the underlying
// deletion succeeds where the flow is asynchronous; synchronous flows
// remove their refs here.
func (a *App) deleteRealEntriesFromWorkspace(t *Tab, ents []provider.Entry) {
	if t == nil || len(ents) == 0 {
		return
	}
	byHost := make(map[provider.HostID][]provider.Entry)
	var order []provider.HostID
	for _, e := range ents {
		if _, seen := byHost[e.HostID]; !seen {
			order = append(order, e.HostID)
		}
		byHost[e.HostID] = append(byHost[e.HostID], e)
	}
	for _, hostID := range order {
		group := byHost[hostID]
		switch {
		case isS3Host(hostID):
			a.deleteRealS3Members(t, group)
		case a.isAndroidShare(hostID):
			a.deleteRealAndroidMembers(t, group)
		default:
			a.deleteRealLocalOrRemoteMembers(t, group)
		}
	}
}

func (a *App) deleteRealS3Members(t *Tab, group []provider.Entry) {
	p, ok := a.s3Provider(group[0].HostID)
	if !ok {
		return
	}
	wsID := t.WorkspaceID
	a.workspacePendingRealDelete = append(a.workspacePendingRealDelete, group...)
	tr := a.tr
	label := tr.T("s3.delete")
	paths := make([]string, len(group))
	for i, entry := range group {
		paths[i] = a.externalEntryPath(entry)
	}
	var deleted []string
	a.startS3Task(label, func(ctx context.Context, progress func(string)) (string, error) {
		if !a.confirmWaitContext(ctx, &confirmRequest{
			title:       label,
			message:     tr.Tf("s3.confirm_delete", len(group), p.Bucket()),
			detail:      strings.Join(paths, "\n"),
			action:      label,
			cancel:      tr.T("dialog.cancel"),
			destructive: true,
		}) {
			return a.tf("note.workspace_delete_canceled"), nil
		}
		pending := group
		for len(pending) > 0 {
			removed, failed, issues, err := deleteS3Entries(ctx, p, pending, progress)
			deleted = append(deleted, removed...)
			if err != nil {
				return "", err
			}
			if len(failed) == 0 {
				break
			}
			detail := strings.Join(issues, "\n")
			message := tr.Tf("s3.delete_partial", len(deleted), len(failed))
			if !a.confirmWaitContext(ctx, &confirmRequest{
				title:   label,
				message: message,
				detail:  detail,
				action:  tr.T("s3.retry_failed"),
				cancel:  tr.T("dialog.cancel"),
			}) {
				return message, nil
			}
			pending = failed
		}
		return tr.Tf("s3.deleted", len(deleted)), nil
	}, func() {
		a.workspaceFinishRealS3Delete(wsID, group, deleted, p.HostID())
	})
}

func (a *App) workspaceFinishRealS3Delete(wsID string, group []provider.Entry, deleted []string, hostID provider.HostID) {
	deletedSet := make(map[string]bool, len(deleted))
	for _, pth := range deleted {
		deletedSet[pth] = true
	}
	var succeeded []provider.Entry
	for _, e := range group {
		a.workspacePendingRealDelete = removePendingEntry(a.workspacePendingRealDelete, e)
		if deletedSet[e.Path] {
			succeeded = append(succeeded, e)
		}
	}
	a.syncPreviewTabsOnTrash(hostID, deleted)
	a.refreshS3Tabs(hostID)
	if len(succeeded) == 0 {
		return
	}
	keys := make([]string, 0, len(succeeded))
	for _, e := range succeeded {
		keys = append(keys, memberKeyForEntry(e))
	}
	if n := a.removeMembersFromWorkspace(wsID, keys); n > 0 {
		a.statusNote = a.tf("note.workspace_member_removed", succeeded[0].Name)
	}
}

func removePendingEntry(list []provider.Entry, target provider.Entry) []provider.Entry {
	out := list[:0]
	for _, e := range list {
		if e.HostID == target.HostID && e.Path == target.Path {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (a *App) deleteRealAndroidMembers(t *Tab, group []provider.Entry) {
	if len(group) != 1 || group[0].IsDir {
		a.statusNote = a.t("android.single_file")
		return
	}
	ent := group[0]
	if a.win == nil || a.s3Task != nil {
		return
	}
	p, _ := a.eng.Registry.Get(ent.HostID)
	fs, ok := p.(provider.SafeFileProvider)
	if !ok {
		return
	}
	wsID := t.WorkspaceID
	a.workspacePendingRealDelete = append(a.workspacePendingRealDelete, ent)
	tr := a.tr
	label := tr.T("android.delete")
	a.confirmThen(&confirmRequest{
		title:       label,
		message:     tr.Tf("android.delete_confirm", ent.Name),
		action:      label,
		cancel:      tr.T("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed {
			a.workspacePendingRealDelete = removePendingEntry(a.workspacePendingRealDelete, ent)
			return
		}
		var removed bool
		a.startS3Task(label, func(ctx context.Context, _ func(string)) (string, error) {
			if err := fs.RemoveSingle(ctx, ent.Path); err != nil {
				return "", fmt.Errorf("%s: %w", label, err)
			}
			removed = true
			return tr.Tf("android.deleted", ent.Name), nil
		}, func() {
			a.workspacePendingRealDelete = removePendingEntry(a.workspacePendingRealDelete, ent)
			if removed {
				t.clearSelection()
				a.syncPreviewTabsOnTrash(ent.HostID, []string{ent.Path})
				a.removeMembersFromWorkspace(wsID, []string{memberKeyForEntry(ent)})
				a.statusNote = a.tf("note.workspace_member_removed", ent.Name)
			}
			a.reloadVisibleTabs()
		})
	})
}

func (a *App) deleteRealLocalOrRemoteMembers(t *Tab, group []provider.Entry) {
	// Protect top-level aggregated iCloud App container directories.
	deletable := make([]provider.Entry, 0, len(group))
	blockedContainer := false
	hasICloud := false
	for _, e := range group {
		if a.isProtectedICloudAppContainer(e) {
			blockedContainer = true
			continue
		}
		if e.HostID == provider.LocalHostID && a.isICloudPath(e.Path) {
			hasICloud = true
		}
		deletable = append(deletable, e)
	}
	if len(deletable) == 0 {
		if blockedContainer {
			a.statusNote = a.t("icloud.note_container_protected")
		}
		return
	}
	if hasICloud {
		// Defer member cleanup to confirmICloudDelete (see icloud.go):
		// after its own confirm modal succeeds, executeTrashEntries runs
		// and the workspacePendingRealDelete refs are dropped there.
		a.workspacePendingRealDelete = append(a.workspacePendingRealDelete, deletable...)
		a.requestICloudDelete(t, deletable)
		return
	}
	// Drop the refs only after the underlying deletion succeeds so the
	// root does not keep dangling rows, nor lose members when trash fails.
	if a.executeTrashEntries(t, deletable) {
		keys := make([]string, 0, len(deletable))
		for _, e := range deletable {
			keys = append(keys, memberKeyForEntry(e))
		}
		a.removeMembersFromWorkspace(t.WorkspaceID, keys)
	}
}

func (a *App) viewWorkspaceDeleteModal(c *ui.Context) {
	p := a.palette
	t := a.workspaceDeleteTab
	ents := a.workspaceDeleteEntries
	hosts := make(map[string]bool)
	anyDir := false
	readonly := false
	for _, e := range ents {
		hosts[string(e.HostID)] = true
		if e.IsDir {
			anyDir = true
		}
		if a.eng != nil && a.eng.Registry != nil {
			if prov, ok := a.eng.Registry.Get(e.HostID); ok && !prov.Capabilities().Writable {
				readonly = true
			}
		}
	}
	ui.Column(c).Width(440).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("workspace.delete_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		if len(ents) == 1 {
			e := ents[0]
			ui.Text(c, a.tf("workspace.delete_detail", e.Name, string(e.HostID), e.Path)).FontSize(12).TextColor(p.TextSecondary)
		} else {
			ui.Text(c, a.tf("workspace.delete_count", len(ents), len(hosts))).FontSize(12).TextColor(p.TextSecondary)
		}
		if anyDir || a.workspaceDeleteDirWarn {
			ui.Text(c, a.t("workspace.delete_dir_note")).FontSize(11.5).TextColor(p.AccentWarning)
		}
		ui.Text(c, a.t("workspace.remove_only_note")).FontSize(11.5).TextColor(p.TextMuted)
		if readonly {
			ui.Text(c, a.t("workspace.readonly_note")).FontSize(11.5).TextColor(p.TextMuted)
		}
		anyAvailable := false
		for _, e := range ents {
			if t != nil {
				if rm, ok := a.workspaceMemberForEntry(t, e); ok {
					if !rm.unavailable() {
						anyAvailable = true
					}
					continue
				}
			}
			anyAvailable = true
		}
		_ = t
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := a.glassActionButton(c, "workspace-delete:cancel", a.t("dialog.cancel"), glassControlNeutral)
			if cancelBtn.Clicked() {
				a.cancelWorkspaceMemberDelete()
			}
			removeBtn := a.glassActionButton(c, "workspace-delete:remove", a.t("workspace.remove_member"), glassControlAccent)
			if removeBtn.Clicked() {
				a.confirmRemoveMembersOnly()
			}
			dangerLabel := a.t("workspace.delete_real_trash")
			for _, e := range ents {
				if isS3Host(e.HostID) {
					dangerLabel = a.t("workspace.delete_real_permanent")
				}
			}
			dangerBtn := a.glassActionButton(c, "workspace-delete:real", dangerLabel, glassControlDanger)
			if readonly || !anyAvailable {
				dangerBtn.Disabled(true)
			}
			if dangerBtn.Clicked() && !readonly && anyAvailable {
				a.confirmDeleteRealMembers()
			}
		})
	})
}

func (a *App) viewWorkspaceConfirmDeleteModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("workspace.delete_confirm")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.tf("workspace.delete_confirm_detail", a.workspaceDeleteName)).FontSize(12).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := a.glassActionButton(c, "workspace-confirm-delete:cancel", a.t("dialog.cancel"), glassControlNeutral)
			if cancelBtn.Clicked() {
				a.workspaceDeleteOpen = false
			}
			okBtn := a.glassActionButton(c, "workspace-confirm-delete:ok", a.t("workspace.delete_confirm"), glassControlDanger)
			if okBtn.Clicked() {
				id := a.workspaceDeleteID
				a.workspaceDeleteOpen = false
				a.deleteWorkspace(id)
			}
		})
	})
}
