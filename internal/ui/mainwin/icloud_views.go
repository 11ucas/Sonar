package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSidebarICloudRow(c *ui.Context, t *Tab) {
	if t == nil || t.HostID != provider.LocalHostID || !a.showICloudSection() {
		return
	}
	p := a.palette
	rootDir := a.icloudRootDir()
	cleanCurDir := cleanPathForHost(t.HostID, t.Dir)
	active := a.icloudActive() && t.CategoryID == "" && cleanCurDir == cleanPathForHost(t.HostID, rootDir)

	row := ui.Row(c.Key("sidebar:icloud:drive")).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetText = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	if !a.icloudActive() {
		a.glassTooltip(c, row, a.t("sidebar.icloud_not_enabled_tip"))
	}
	row.Children(func() {
		ui.Icon(c, theme.IconCloud).Size(15, 15).TextColor(p.IconCyan)
		ui.Text(c, a.icloudDriveLabel()).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		if !a.icloudActive() {
			ui.Icon(c, theme.IconWarning).Size(13, 13).TextColor(p.TextMuted)
		}
	})
	if a.icloudActive() {
		icloudEnt := provider.Entry{
			HostID: provider.LocalHostID,
			Path:   rootDir,
			Name:   a.icloudDriveLabel(),
			IsDir:  true,
		}
		row.Drag(SidebarDragPayload{
			Kind:   SidebarDragICloud,
			HostID: provider.LocalHostID,
			Path:   rootDir,
			Name:   a.icloudDriveLabel(),
		})
		if _, over := ui.DragOver[DragPayload](row); over {
			row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DragPayload](row); ok {
			a.handleDropToDir(payload, provider.LocalHostID, rootDir)
		}
		row.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openInNewTab(icloudEnt)
			}
			a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(provider.LocalHostID, rootDir))
			canSplit := a.dirPaneCount() < maxDirPanes
			if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.activeDirPaneID, icloudEnt, SplitHorizontal)
			}
			if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.activeDirPaneID, icloudEnt, SplitVertical)
			}
			termLabel, termIcon := a.terminalMenuLabelAndIcon()
			if m.Item(termLabel).Icon(termIcon).Chosen() {
				a.openInTerminal(rootDir, true)
			}
		}, a.contextMenuOptions())
	}
	if row.Clicked() {
		a.openICloudSidebarEntry(t)
	}
}

func (a *App) viewICloudEnableModal(c *ui.Context) {
	p := a.palette
	titleKey := "icloud.enable_title"
	descKey := "icloud.enable_desc"
	switch a.icloudEnableState {
	case "denied":
		titleKey = "icloud.perm_denied_title"
		descKey = "icloud.perm_denied_desc"
	case "unavailable":
		titleKey = "icloud.unavailable_title"
		descKey = "icloud.unavailable_desc"
	}

	ui.Box(c).Width(420).Background(p.BgElevated).Children(func() {
		// Centered content matching settings modal aesthetic
		ui.Column(c).FillWidth().Padding(36, 32, 30, 32).Gap(14).AlignItems(ui.Center).Children(func() {
			ui.Image(c, theme.ICloudLogo).Size(64, 64).Fit(ui.Contain)

			ui.Column(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t(titleKey)).FontSize(17).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
				ui.Text(c, a.t(descKey)).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
			})

			ui.Row(c).Margin(6, 0, 0, 0).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				switch a.icloudEnableState {
				case "denied":
					openBtn := a.glassButton(c, "icloud-enable-open-settings", a.t("icloud.open_system_settings"), glassControlAccent, theme.IconExternal, false)
					if openBtn.Clicked() {
						a.openICloudSystemSettings()
					}

					retryLabel := a.t("icloud.retry_check")
					if a.icloudEnableBusy {
						retryLabel = a.t("icloud.enabling_btn")
					}
					retryBtn := a.glassButton(c, "icloud-enable-retry", retryLabel, glassControlNeutral, theme.IconRefresh, false).Disabled(a.icloudEnableBusy)
					if retryBtn.Clicked() && !a.icloudEnableBusy {
						a.requestEnableICloud(false)
					}

				case "unavailable":
					retryLabel := a.t("icloud.retry_check")
					if a.icloudEnableBusy {
						retryLabel = a.t("icloud.enabling_btn")
					}
					retryBtn := a.glassButton(c, "icloud-enable-retry", retryLabel, glassControlAccent, theme.IconRefresh, false).Disabled(a.icloudEnableBusy)
					if retryBtn.Clicked() && !a.icloudEnableBusy {
						a.requestEnableICloud(false)
					}

				default:
					btnLabel := a.t("icloud.enable_btn")
					if a.icloudEnableBusy {
						btnLabel = a.t("icloud.enabling_btn")
					}
					enableBtn := a.glassButton(c, "icloud-enable-confirm", btnLabel, glassControlAccent, theme.IconCloud, false).Disabled(a.icloudEnableBusy)
					if enableBtn.Clicked() && !a.icloudEnableBusy {
						a.requestEnableICloud(false)
					}
				}
			})
		})

		// Top-right circular close button matching Settings modal
		closeBtn := a.glassIconButton(c, "icloud-enable-close", a.t("icloud.enable_close"), theme.IconClose, 30).Absolute().Top(14).Right(14)
		a.glassTooltip(c, closeBtn, a.t("icloud.enable_close"))
		if closeBtn.Clicked() {
			a.closeICloudEnableModal()
		}
	})
}

func (a *App) viewICloudSettings(c *ui.Context) {
	if a.effectivePlatform() != "darwin" {
		return
	}
	p := a.palette
	enabled := a.icloudActive()
	statusText := a.t("settings.disabled")
	statusColor := p.TextMuted
	iconColor := p.TextMuted
	desc := a.t("settings.icloud_desc_off")
	if enabled {
		statusText = a.t("settings.enabled")
		statusColor = p.AccentSuccess
		iconColor = p.IconCyan
		desc = a.t("settings.icloud_desc_on")
	}

	ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Box(c).Size(30, 30).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconCloud).Size(15, 15).TextColor(iconColor)
			})
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, a.t("settings.icloud_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Box(c).Padding(1, 6).Radius(99).Background(p.BgActive).Children(func() {
						ui.Text(c, statusText).FontSize(10.5).FontWeight(600).TextColor(statusColor)
					})
				})
				ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
				if a.icloudSettingsErr != "" {
					errKey := "settings.icloud_err_unavailable"
					if a.icloudSettingsErr == "denied" {
						errKey = "settings.icloud_err_permission"
					}
					ui.Text(c, a.t(errKey)).FontSize(11).TextColor(p.AccentDanger)
					ui.Row(c).Margin(4, 0, 0, 0).Gap(8).AlignItems(ui.Center).Children(func() {
						if a.icloudSettingsErr == "denied" {
							openBtn := a.glassButton(c, "settings:icloud-open-settings", a.t("icloud.open_system_settings"), glassControlNeutral, theme.IconExternal, true)
							if openBtn.Clicked() {
								a.openICloudSystemSettings()
							}
						}
						retryLabel := a.t("icloud.retry_check")
						if a.icloudEnableBusy {
							retryLabel = a.t("icloud.enabling_btn")
						}
						retryBtn := a.glassButton(c, "settings:icloud-retry", retryLabel, glassControlNeutral, theme.IconRefresh, true).Disabled(a.icloudEnableBusy)
						if retryBtn.Clicked() && !a.icloudEnableBusy {
							a.requestEnableICloud(true)
						}
					})
				}
			})
			if next, changed := a.viewSwitch(c, "switch:icloud-drive", a.t("settings.icloud_title"), enabled); changed && !a.icloudEnableBusy {
				if next {
					a.requestEnableICloud(true)
				} else {
					a.disableICloud(true)
					a.statusNote = a.t("icloud.note_disabled")
				}
			}
		})
	})
}

func (a *App) viewEntryCloudStatus(c *ui.Context, t *Tab, ent provider.Entry, pendingAction *func()) {
	state := a.entryCloudState(ent)
	if state == provider.CloudNone {
		return
	}
	p := a.palette
	if state == provider.CloudDownloading {
		ui.Row(c.Key("cloud-dl-pill:"+ent.Path)).Padding(1, 6).Radius(99).Gap(4).
			AlignItems(ui.Center).Background(p.AccentInfoBg).Children(func() {
			ui.Icon(c, theme.IconCloudDownload).Size(11, 11).TextColor(p.AccentInfo)
			ui.Text(c, a.t("icloud.downloading")).FontSize(10.5).FontWeight(500).TextColor(p.AccentInfo).SingleLine()
		})
		return
	}

	btn := ui.Box(c.Key("cloud-dl-btn:" + ent.Path)).Padding(3).Radius(5).
		Cursor(ui.CursorPointer)
	a.glassTooltip(c, btn, a.t("icloud.download_tip"))
	col := p.TextMuted
	if btn.Hovered() {
		btn.Background(p.BgActive)
		col = p.AccentInfo
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconCloudDownload).Size(13, 13).TextColor(col)
	})
	if btn.Clicked() {
		targetEnt := ent
		*pendingAction = func() {
			a.downloadICloudEntry(t, targetEnt, false)
		}
	}
}

func (a *App) viewGridCloudBadge(c *ui.Context, ent provider.Entry) {
	state := a.entryCloudState(ent)
	if state == provider.CloudNone {
		return
	}
	p := a.palette
	bg := p.BgCanvas.Alpha(0.88)
	border := p.BorderDefault
	fg := p.TextSecondary
	if state == provider.CloudDownloading {
		bg = p.AccentInfoBg
		border = p.AccentInfo
		fg = p.AccentInfo
	}
	ui.Box(c.Key("grid-cloud-badge:"+ent.Path)).Absolute().Right(6).Top(6).
		Padding(3, 5).Radius(99).Background(bg).Border(1, border).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Icon(c, theme.IconCloudDownload).Size(11, 11).TextColor(fg)
	})
}

func (a *App) viewICloudPlaceholderPreview(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	ent := pt.Plan.Entry
	p := a.palette
	state := a.entryCloudState(ent)
	downloading := state == provider.CloudDownloading

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(22, 20, 24, 20).Gap(16).AlignItems(ui.Center).Children(func() {
			card := ui.Column(c).FillWidth().MaxWidth(440).Padding(20, 22).Gap(14).Radius(12).
				Background(p.BgSidebar).Border(1, p.BorderDefault)
			card.Children(func() {
				// Icon + Cloud badge header
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Box(c).Size(46, 46).Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Image(c, entryIcon(ent)).Size(26, 26)
						ui.Box(c).Absolute().Right(-4).Bottom(-4).Size(20, 20).Radius(99).
							Background(p.AccentInfoBg).Border(1, p.BorderDefault).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, theme.IconCloudDownload).Size(11, 11).TextColor(p.AccentInfo)
						})
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, a.entryDisplayName(ent)).FontSize(14.5).FontWeight(600).
							TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
						ui.Text(c, a.t("icloud.preview_title")).FontSize(12).FontWeight(500).
							TextColor(p.AccentInfo)
					})
				})

				ui.Text(c, a.t("icloud.preview_desc")).FontSize(12).TextColor(p.TextSecondary)

				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

				// Metadata summary (without reading file contents)
				ui.Column(c).FillWidth().Gap(6).Children(func() {
					dispParent := a.compactParentPath(ent.HostID, ent.Path)
					if dispParent != "" {
						a.inspectorKV(c, a.t("inspector.path"), dispParent)
					}
					if ent.Size > 0 {
						a.inspectorKV(c, a.t("inspector.size"), a.tf("inspector.size_bytes", formatSize(ent.Size), formatCommas(ent.Size)))
					}
					if ent.Ext != "" {
						a.inspectorKV(c, a.t("inspector.extension"), strings.TrimPrefix(strings.ToLower(ent.Ext), "."))
					}
					if ent.MimeType != "" {
						a.inspectorKV(c, a.t("inspector.type"), ent.MimeType)
					}
					a.inspectorKV(c, a.t("inspector.modified"), a.tr.AbsTime(ent.ModTime, "2006-01-02, 15:04"))
				})

				// Primary Download Now button
				btnLabel := a.t("icloud.download_now")
				btnBg := p.TechBlue
				btnFg := ui.Hex("#FFFFFF")
				if downloading {
					btnLabel = a.t("icloud.downloading_status")
					btnBg = p.BgActive
					btnFg = p.TextMuted
				}
				dlBtn := ui.Row(c.Key("icloud-preview-download:" + ent.Path)).FillWidth().Height(34).PaddingX(14).Gap(7).
					AlignItems(ui.Center).Justify(ui.Center).Radius(8).
					Background(btnBg).Cursor(ui.CursorPointer)
				if !downloading && dlBtn.Hovered() {
					dlBtn.Background(p.TechBlueHover)
				}
				dlBtn.Children(func() {
					ui.Icon(c, theme.IconCloudDownload).Size(14, 14).TextColor(btnFg)
					ui.Text(c, btnLabel).FontSize(12.5).FontWeight(600).TextColor(btnFg)
				})
				if dlBtn.Clicked() && !downloading {
					a.downloadICloudEntry(dirTab, ent, false)
				}
			})
		})
	})
}

func (a *App) downloadICloudEntry(t *Tab, ent provider.Entry, openAfter bool) {
	if ent.HostID != provider.LocalHostID || ent.IsDir || ent.Path == "" {
		return
	}
	cleanPath := filepath.Clean(ent.Path)
	logicalPath := filepath.Clean(ent.LogicalPath())
	if a.icloudDownloading == nil {
		a.icloudDownloading = make(map[string]bool)
	}
	if a.icloudDownloading[cleanPath] || (logicalPath != "" && a.icloudDownloading[logicalPath]) {
		return
	}
	a.markWindowInteracted()
	a.icloudDownloading[cleanPath] = true
	if logicalPath != "" {
		a.icloudDownloading[logicalPath] = true
	}
	a.statusNote = a.tf("icloud.note_downloading", ent.Name)

	ops := a.icloudSyncOps()
	win := a.win
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		err := ops.Download(ctx, cleanPath)
		cancel()
		dispatchUI(win, func() {
			delete(a.icloudDownloading, cleanPath)
			if logicalPath != "" {
				delete(a.icloudDownloading, logicalPath)
			}
			if err != nil {
				a.statusNote = a.tf("icloud.note_download_failed", ent.Name, err.Error())
				return
			}
			a.statusNote = a.tf("icloud.note_downloaded", ent.Name)
			finalPath := logicalPath
			if finalPath == "" {
				finalPath = cleanPath
			}
			if t != nil {
				a.refreshTabPreserveSelection(t)
				a.selectPathInTab(t, finalPath)
			}
			a.refreshPreviewForICloudPath(cleanPath, finalPath)
			if openAfter {
				var downloadedEnt provider.Entry
				if p, ok := a.eng.Registry.Get(provider.LocalHostID); ok {
					if st, statErr := p.Stat(context.Background(), finalPath); statErr == nil {
						downloadedEnt = st
					}
				}
				if downloadedEnt.Path == "" {
					downloadedEnt = provider.Entry{
						HostID: provider.LocalHostID,
						Path:   finalPath,
						Name:   filepath.Base(finalPath),
					}
				}
				a.openLocalEntryWithOS(downloadedEnt)
			}
		})
	}

	if a.icloudAsyncFn != nil {
		a.icloudAsyncFn(run)
		return
	}
	if a.win != nil {
		go run()
		return
	}
	run()
}

func (a *App) evictICloudEntry(t *Tab, ent provider.Entry) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if ent.HostID != provider.LocalHostID || ent.IsDir || ent.Path == "" {
		return
	}
	cleanPath := filepath.Clean(ent.Path)
	a.markWindowInteracted()

	ops := a.icloudSyncOps()
	win := a.win
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err := ops.Evict(ctx, cleanPath)
		cancel()
		dispatchUI(win, func() {
			if err != nil {
				a.statusNote = a.tf("icloud.note_evict_failed", ent.Name, err.Error())
				return
			}
			a.statusNote = a.tf("icloud.note_evicted", ent.Name)
			if t != nil {
				a.refreshTabPreserveSelection(t)
			}
			// After eviction, file may either become a `.name.icloud` stub or an SF_DATALESS file.
			nextPath := cleanPath
			if _, statErr := os.Lstat(cleanPath); os.IsNotExist(statErr) {
				stub := icloud.PlaceholderPathForLogical(cleanPath)
				if _, stubErr := os.Lstat(stub); stubErr == nil {
					nextPath = stub
				}
			}
			if t != nil {
				a.selectPathInTab(t, nextPath)
			}
			a.refreshPreviewForICloudPath(cleanPath, nextPath)
		})
	}

	if a.icloudAsyncFn != nil {
		a.icloudAsyncFn(run)
		return
	}
	if a.win != nil {
		go run()
		return
	}
	run()
}

func (a *App) refreshPreviewForICloudPath(oldPath, newPath string) {
	cleanOld := filepath.Clean(oldPath)
	cleanNew := filepath.Clean(newPath)
	p, hasProv := a.eng.Registry.Get(provider.LocalHostID)
	var updated provider.Entry
	var hasUpdated bool
	if hasProv {
		if st, err := p.Stat(context.Background(), cleanNew); err == nil {
			updated = st
			hasUpdated = true
		}
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.HostID != provider.LocalHostID {
				return
			}
			cur := filepath.Clean(pt.Path)
			if cur != cleanOld && cur != cleanNew {
				return
			}
			if hasUpdated {
				a.loadPreviewTabEntry(dirTab, pt, updated)
			} else {
				pt.destroyWebView()
			}
		})
	}
	a.syncPreview()
}

// --- iCloud Delete Confirmation Modal ---

func (a *App) requestICloudDelete(t *Tab, ents []provider.Entry) {
	if t == nil || len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	a.icloudDeleteTab = t
	a.icloudDeleteEntries = append([]provider.Entry(nil), ents...)
	a.icloudDeleteOpen = true
}

func (a *App) cancelICloudDelete() {
	a.icloudDeleteOpen = false
	a.icloudDeleteTab = nil
	a.icloudDeleteEntries = nil
}

func (a *App) confirmICloudDelete() {
	t := a.icloudDeleteTab
	ents := a.icloudDeleteEntries
	a.icloudDeleteOpen = false
	a.icloudDeleteTab = nil
	a.icloudDeleteEntries = nil
	if t == nil || len(ents) == 0 {
		return
	}
	a.executeTrashEntries(t, ents)
}

func (a *App) viewICloudDeleteModal(c *ui.Context) {
	p := a.palette
	ents := a.icloudDeleteEntries
	if len(ents) == 0 {
		a.cancelICloudDelete()
		return
	}
	var body string
	if len(ents) == 1 {
		body = a.tf("icloud.delete_body_one", a.entryDisplayName(ents[0]))
	} else {
		body = a.tf("icloud.delete_body_many", len(ents))
	}

	ui.Column(c).Width(440).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentDanger.Alpha(0.14)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconCloud).Size(17, 17).TextColor(p.AccentDanger)
			})
			ui.Text(c, a.t("icloud.delete_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		})

		ui.Text(c, body).FontSize(12.5).TextColor(p.TextSecondary)

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.ButtonBase(c.Key("icloud-delete-cancel")).Padding(6, 13).Radius(6).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
				Label(a.t("dialog.cancel")).AutoFocus().Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextPrimary).SingleLine()
			})
			if cancelBtn.Clicked() {
				a.cancelICloudDelete()
			}
			confirmBtn := ui.ButtonBase(c.Key("icloud-delete-confirm")).Padding(6, 14).Radius(6).
				Background(p.AccentDanger).Cursor(ui.CursorPointer).
				Label(a.t("icloud.delete_confirm")).Children(func() {
				ui.Text(c, a.t("icloud.delete_confirm")).FontSize(12.5).FontWeight(600).
					TextColor(ui.Hex("#FFFFFF")).SingleLine()
			})
			if confirmBtn.Clicked() {
				a.confirmICloudDelete()
			}
		})
	})
}

// --- Legacy .icloud Stub Download-First Guardrail Modal ---

func (a *App) openICloudStubGuardModal(t *Tab, ent provider.Entry, action string) {
	a.markWindowInteracted()
	a.icloudStubGuardTab = t
	a.icloudStubGuardEntry = ent
	a.icloudStubGuardAction = action
	a.icloudStubGuardOpen = true
	a.statusNote = a.t("icloud.note_download_before_action")
}

func (a *App) cancelICloudStubGuard() {
	a.icloudStubGuardOpen = false
	a.icloudStubGuardTab = nil
	a.icloudStubGuardEntry = provider.Entry{}
	a.icloudStubGuardAction = ""
}

func (a *App) confirmICloudStubDownload() {
	t := a.icloudStubGuardTab
	ent := a.icloudStubGuardEntry
	a.cancelICloudStubGuard()
	if ent.Path != "" {
		a.downloadICloudEntry(t, ent, false)
	}
}

func (a *App) viewICloudStubGuardModal(c *ui.Context) {
	p := a.palette
	ent := a.icloudStubGuardEntry
	if ent.Path == "" {
		a.cancelICloudStubGuard()
		return
	}
	msgKey := "icloud.stub_guard_rename"
	if a.icloudStubGuardAction == "copy" {
		msgKey = "icloud.stub_guard_copy"
	}
	body := a.tf(msgKey, a.entryDisplayName(ent))

	ui.Column(c).Width(440).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentInfoBg).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconCloudDownload).Size(17, 17).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("icloud.stub_guard_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		})

		ui.Text(c, body).FontSize(12.5).TextColor(p.TextSecondary)

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.ButtonBase(c.Key("icloud-stub-cancel")).Padding(6, 13).Radius(6).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).
				Label(a.t("dialog.cancel")).AutoFocus().Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextPrimary).SingleLine()
			})
			if cancelBtn.Clicked() {
				a.cancelICloudStubGuard()
			}
			dlBtn := ui.ButtonBase(c.Key("icloud-stub-download")).Padding(6, 14).Gap(6).Radius(6).
				AlignItems(ui.Center).Background(p.TechBlue).Cursor(ui.CursorPointer).
				Label(a.t("icloud.download_now")).Children(func() {
				ui.Icon(c, theme.IconCloudDownload).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
				ui.Text(c, a.t("icloud.download_now")).FontSize(12.5).FontWeight(600).
					TextColor(ui.Hex("#FFFFFF")).SingleLine()
			})
			if dlBtn.Clicked() {
				a.confirmICloudStubDownload()
			}
		})
	})
}
