package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) icloudSyncOps() icloud.SyncOps {
	if a.icloudOps != nil {
		return a.icloudOps
	}
	return icloud.DefaultSyncOps{}
}

func (a *App) refreshICloudStatus() {
	status := icloud.Detect(a.homeDir, a.effectivePlatform())
	a.icloudStatus = status
	if a.eng != nil && a.eng.Registry != nil {
		if lp, ok := a.eng.Registry.Local().(*local.Provider); ok {
			if status.Available {
				lp.SetICloudMobileDocs(status.MobileDocsDir)
			} else {
				lp.SetICloudMobileDocs("")
			}
		}
	}
}

func (a *App) showICloudSection() bool {
	return a.effectivePlatform() == "darwin" && a.icloudStatus.Available
}

func (a *App) icloudRootDir() string {
	return a.icloudStatus.RootDir
}

func (a *App) icloudMobileDocsDir() string {
	return a.icloudStatus.MobileDocsDir
}

func (a *App) icloudDriveLabel() string {
	return a.t("sidebar.icloud_drive")
}

func (a *App) currentLang() string {
	if a.tr != nil {
		return a.tr.Lang()
	}
	return i18n.LangEN
}

func (a *App) isICloudPath(path string) bool {
	if !a.icloudStatus.Available || path == "" {
		return false
	}
	return icloud.IsICloudPath(a.homeDir, a.icloudStatus.MobileDocsDir, path)
}

func (a *App) isProtectedICloudAppContainerPath(path string) bool {
	if !a.icloudStatus.Available || path == "" {
		return false
	}
	_, ok := icloud.MatchAppContainerRoot(a.icloudStatus.MobileDocsDir, path, a.currentLang())
	return ok
}

func (a *App) isProtectedICloudAppContainer(ent provider.Entry) bool {
	if ent.HostID != provider.LocalHostID || !ent.IsDir {
		return false
	}
	if ent.CloudAppDir {
		return true
	}
	return a.isProtectedICloudAppContainerPath(ent.Path)
}

func (a *App) isLegacyICloudStubEntry(ent provider.Entry) bool {
	if ent.HostID != provider.LocalHostID || ent.IsDir {
		return false
	}
	return ent.IsLegacyCloudStub() || icloud.IsPlaceholderName(filepath.Base(ent.Path))
}

func (a *App) isLegacyICloudStubPath(hostID provider.HostID, path string) bool {
	if hostID != provider.LocalHostID || path == "" {
		return false
	}
	return icloud.IsPlaceholderName(filepath.Base(path))
}

func (a *App) entryCloudState(ent provider.Entry) provider.CloudState {
	if ent.HostID != provider.LocalHostID || ent.IsDir {
		return provider.CloudNone
	}
	if len(a.icloudDownloading) > 0 {
		clean := filepath.Clean(ent.Path)
		if a.icloudDownloading[clean] {
			return provider.CloudDownloading
		}
		if lp := ent.LogicalPath(); lp != "" && a.icloudDownloading[filepath.Clean(lp)] {
			return provider.CloudDownloading
		}
	}
	return ent.CloudState
}

func (a *App) tabDisplayTitle(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.CategoryID == "" && t.HostID == provider.LocalHostID && a.icloudStatus.Available {
		cleanDir := filepath.Clean(t.Dir)
		if icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, cleanDir) {
			return a.icloudDriveLabel()
		}
		if app, ok := icloud.MatchAppContainerRoot(a.icloudStatus.MobileDocsDir, cleanDir, a.currentLang()); ok {
			return app.DisplayName
		}
	}
	return t.Title()
}

func (a *App) parentDirForTab(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.HostID == provider.LocalHostID && a.icloudStatus.Available {
		if parent, ok := icloud.ParentDir(a.icloudStatus.MobileDocsDir, t.Dir); ok {
			return parent
		}
	}
	return dirPathForHost(t.HostID, t.Dir)
}

func (a *App) breadcrumbsForTab(t *Tab) []crumb {
	if t == nil {
		return nil
	}
	if s3, ok := a.s3Provider(t.HostID); ok {
		return s3Breadcrumbs(t.Dir, s3.Bucket()+"/"+s3.Prefix())
	}
	if t.HostID == provider.LocalHostID && a.icloudStatus.Available {
		if icrumbs, ok := icloud.Breadcrumbs(a.icloudStatus.MobileDocsDir, t.Dir, a.icloudDriveLabel(), a.currentLang()); ok {
			out := make([]crumb, len(icrumbs))
			for i, ic := range icrumbs {
				out[i] = crumb{label: ic.Label, path: ic.Path}
			}
			return out
		}
	}
	return breadcrumbSegments(t.Dir, a.hostHomeDir(t.HostID))
}

func (a *App) openICloudSidebarEntry(t *Tab) {
	if !a.icloudStatus.Available {
		return
	}
	a.markWindowInteracted()
	if a.icloudStatus.PermissionDenied {
		a.statusNote = a.t("icloud.note_permission_required")
		if a.macPermission != nil {
			a.macPermissionOpen = true
		}
		return
	}
	a.navigateTo(t, provider.LocalHostID, a.icloudStatus.RootDir, "")
}

func (a *App) handleICloudDirError(hostID provider.HostID, dir string, err error) {
	if err == nil || hostID != provider.LocalHostID || !os.IsPermission(err) {
		return
	}
	if a.isICloudPath(dir) {
		a.statusNote = a.t("icloud.note_permission_required")
		if a.macPermission != nil {
			a.macPermissionOpen = true
		}
	}
}

func (a *App) viewSidebarICloudSection(c *ui.Context, t *Tab) {
	if t == nil || t.HostID != provider.LocalHostID || !a.showICloudSection() {
		return
	}
	p := a.palette
	rootDir := a.icloudRootDir()
	cleanCurDir := cleanPathForHost(t.HostID, t.Dir)
	active := t.CategoryID == "" && cleanCurDir == cleanPathForHost(t.HostID, rootDir)

	a.sidebarSectionLabel(c.Key("sidebar:icloud-header"), a.t("sidebar.icloud"))

	row := a.sidebarRow(
		c.Key("sidebar:icloud:drive"),
		theme.IconCloud,
		p.IconCyan,
		a.icloudDriveLabel(),
		0,
		false,
		active,
		ui.Color{},
	)
	if !a.icloudStatus.PermissionDenied {
		if _, over := ui.DragOver[DragPayload](row); over {
			row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DragPayload](row); ok {
			a.handleDropToDir(payload, provider.LocalHostID, rootDir)
		}
		row.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openInNewTab(provider.Entry{
					HostID: provider.LocalHostID,
					Path:   rootDir,
					Name:   a.icloudDriveLabel(),
					IsDir:  true,
				})
			}
			if m.Item(a.t("menu.open_terminal")).Chosen() {
				a.openInTerminal(rootDir, true)
			}
		}, a.contextMenuOptions())
	}
	if row.Clicked() {
		a.openICloudSidebarEntry(t)
	}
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

	btn := ui.Box(c.Key("cloud-dl-btn:"+ent.Path)).Padding(3).Radius(5).
		Cursor(ui.CursorPointer).Tooltip(a.t("icloud.download_tip"))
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
					if !ent.ModTime.IsZero() {
						a.inspectorKV(c, a.t("inspector.modified"), ent.ModTime.Format("2006-01-02, 15:04"))
					}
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
				dlBtn := ui.Row(c.Key("icloud-preview-download:"+ent.Path)).FillWidth().Height(34).PaddingX(14).Gap(7).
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
	for _, dirTab := range a.tabs {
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
				a.loadPreviewTabEntry(pt, updated)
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

	ui.Column(c).Width(440).Background(p.BgElevated).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentDanger.Alpha(0.14)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconCloud).Size(17, 17).TextColor(p.AccentDanger)
			})
			ui.Text(c, a.t("icloud.delete_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		})

		ui.Text(c, body).FontSize(12.5).TextColor(p.TextSecondary)

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.Box(c.Key("icloud-delete-cancel")).Padding(6, 13).Radius(6).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextPrimary)
			})
			if cancelBtn.Clicked() {
				a.cancelICloudDelete()
			}
			confirmBtn := ui.Box(c.Key("icloud-delete-confirm")).Padding(6, 14).Radius(6).
				Background(p.AccentDanger).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("icloud.delete_confirm")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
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

	ui.Column(c).Width(440).Background(p.BgElevated).Padding(20).Gap(14).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentInfoBg).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconCloudDownload).Size(17, 17).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("icloud.stub_guard_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		})

		ui.Text(c, body).FontSize(12.5).TextColor(p.TextSecondary)

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.Box(c.Key("icloud-stub-cancel")).Padding(6, 13).Radius(6).
				Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextPrimary)
			})
			if cancelBtn.Clicked() {
				a.cancelICloudStubGuard()
			}
			dlBtn := ui.Row(c.Key("icloud-stub-download")).Padding(6, 14).Gap(6).Radius(6).
				AlignItems(ui.Center).Background(p.TechBlue).Cursor(ui.CursorPointer).Children(func() {
				ui.Icon(c, theme.IconCloudDownload).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
				ui.Text(c, a.t("icloud.download_now")).FontSize(12.5).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
			})
			if dlBtn.Clicked() {
				a.confirmICloudStubDownload()
			}
		})
	})
}
