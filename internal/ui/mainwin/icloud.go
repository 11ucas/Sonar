package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
)

func (a *App) icloudSyncOps() icloud.SyncOps {
	if a.icloudOps != nil {
		return a.icloudOps
	}
	return icloud.DefaultSyncOps{}
}

func (a *App) icloudEnabled() bool {
	return a.eng != nil && a.eng.Config != nil && a.eng.Config.ICloudEnabled
}

func (a *App) icloudActive() bool {
	return a.effectivePlatform() == "darwin" && a.icloudEnabled() && a.icloudStatus.Available && !a.icloudStatus.PermissionDenied
}

func (a *App) localMobileDocsDir() string {
	if a.effectivePlatform() != "darwin" || strings.TrimSpace(a.homeDir) == "" {
		return ""
	}
	return icloud.MobileDocsDir(a.homeDir)
}

func (a *App) localICloudRootDir() string {
	if a.effectivePlatform() != "darwin" || strings.TrimSpace(a.homeDir) == "" {
		return ""
	}
	return icloud.DriveRoot(a.homeDir)
}

func (a *App) isLocalMobileDocsPath(path string) bool {
	if a.effectivePlatform() != "darwin" || strings.TrimSpace(path) == "" {
		return false
	}
	return icloud.IsUnderMobileDocs(a.localMobileDocsDir(), path)
}

func (a *App) shouldInterceptICloudPath(hostID provider.HostID, path string) bool {
	return hostID == provider.LocalHostID && !a.icloudActive() && a.isLocalMobileDocsPath(path)
}

func (a *App) detectICloudStatus() icloud.Status {
	if a.icloudDetectFn != nil {
		return a.icloudDetectFn(a.homeDir, a.effectivePlatform())
	}
	return icloud.Detect(a.homeDir, a.effectivePlatform())
}

func (a *App) openICloudSystemSettings() {
	if a.icloudOpenSettingsFn != nil {
		_ = a.icloudOpenSettingsFn()
		return
	}
	_ = mygo.Shell.OpenExternal(macOSFilesAndFoldersSettingsURL)
}

func (a *App) refreshICloudStatus() {
	if a.effectivePlatform() != "darwin" {
		a.icloudStatus = icloud.Status{}
		return
	}
	if !a.icloudEnabled() {
		a.icloudStatus = icloud.Status{}
		if a.eng != nil {
			a.eng.SetICloudEnabled(context.Background(), false, a.localMobileDocsDir())
		}
		return
	}
	a.applyDetectedICloudStatus(a.detectICloudStatus())
}

func (a *App) applyDetectedICloudStatus(status icloud.Status) {
	if a.effectivePlatform() != "darwin" || !a.icloudEnabled() {
		a.icloudStatus = icloud.Status{}
		return
	}
	if !status.Available || status.PermissionDenied {
		// Permission was externally revoked or system iCloud Drive was turned off:
		// auto-revert to disabled and purge stale local index entries.
		a.disableICloud(true)
		return
	}
	a.icloudStatus = status
	a.icloudSettingsErr = ""
	if a.eng != nil {
		a.eng.SetICloudEnabled(context.Background(), true, status.MobileDocsDir)
	}
}

func (a *App) showICloudSection() bool {
	return a.effectivePlatform() == "darwin"
}

func (a *App) icloudRootDir() string {
	if a.icloudStatus.RootDir != "" {
		return a.icloudStatus.RootDir
	}
	return a.localICloudRootDir()
}

func (a *App) icloudMobileDocsDir() string {
	if a.icloudStatus.MobileDocsDir != "" {
		return a.icloudStatus.MobileDocsDir
	}
	return a.localMobileDocsDir()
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
	if !a.icloudActive() || path == "" {
		return false
	}
	return icloud.IsICloudPath(a.homeDir, a.icloudStatus.MobileDocsDir, path)
}

func (a *App) isProtectedICloudAppContainerPath(path string) bool {
	if !a.icloudActive() || path == "" {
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
	dir := a.tabDisplayDir(t)
	if t.CategoryID == "" && t.HostID == provider.LocalHostID {
		if a.isTrashDir(t.HostID, dir) {
			return a.t("sidebar.trash")
		}
		if vol, ok := a.macVolumeForDir(t.HostID, dir); ok {
			return vol.Name
		}
	}
	if t.CategoryID == "" && t.HostID == provider.LocalHostID && a.icloudActive() {
		cleanDir := filepath.Clean(dir)
		if icloud.IsDriveRoot(a.icloudStatus.MobileDocsDir, cleanDir) {
			return a.icloudDriveLabel()
		}
		if app, ok := icloud.MatchAppContainerRoot(a.icloudStatus.MobileDocsDir, cleanDir, a.currentLang()); ok {
			return app.DisplayName
		}
	}
	if t.CategoryID == "" && a.isAndroidShare(t.HostID) {
		if item, ok := a.advertisedFavoriteItemForHostPath(t.HostID, dir); ok {
			return a.favoriteDisplayLabelForHost(t.HostID, item)
		}
	}
	return t.TitleForDir(dir)
}

func (a *App) parentDirForTab(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.HostID == provider.LocalHostID && a.icloudActive() {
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
	dir := a.tabDisplayDir(t)
	if s3, ok := a.s3Provider(t.HostID); ok {
		return s3Breadcrumbs(dir, s3.Bucket()+"/"+s3.Prefix())
	}
	if t.HostID == provider.LocalHostID && a.icloudActive() {
		if icrumbs, ok := icloud.Breadcrumbs(a.icloudStatus.MobileDocsDir, dir, a.icloudDriveLabel(), a.currentLang()); ok {
			out := make([]crumb, len(icrumbs))
			for i, ic := range icrumbs {
				out[i] = crumb{label: ic.Label, path: ic.Path}
			}
			return out
		}
	}
	crumbs := breadcrumbSegments(dir, a.hostHomeDir(t.HostID))
	if t.CategoryID == "" && a.isAndroidShare(t.HostID) {
		for i := range crumbs {
			if item, ok := a.advertisedFavoriteItemForHostPath(t.HostID, crumbs[i].path); ok {
				crumbs[i].label = a.favoriteDisplayLabelForHost(t.HostID, item)
			}
		}
	}
	return crumbs
}

func (a *App) openICloudSidebarEntry(t *Tab) {
	if !a.showICloudSection() {
		return
	}
	a.markWindowInteracted()
	if !a.icloudActive() {
		a.openICloudEnableModal(t, a.localICloudRootDir(), "", false)
		return
	}
	a.navigateTo(t, provider.LocalHostID, a.icloudStatus.RootDir, "")
}

func (a *App) openICloudEnableModal(t *Tab, targetPath, selectFile string, openInNewTab bool) {
	if a.effectivePlatform() != "darwin" {
		return
	}
	a.markWindowInteracted()
	if strings.TrimSpace(targetPath) == "" {
		targetPath = a.localICloudRootDir()
	}
	a.icloudEnableTargetTab = t
	a.icloudEnableTargetPath = targetPath
	a.icloudEnableTargetFile = selectFile
	a.icloudEnableOpenNewTab = openInNewTab
	a.icloudEnableState = ""
	a.icloudEnableBusy = false
	a.icloudEnableOpen = true
}

func (a *App) closeICloudEnableModal() {
	a.icloudEnableOpen = false
	a.icloudEnableBusy = false
	a.icloudEnableState = ""
	a.icloudEnableTargetTab = nil
	a.icloudEnableTargetPath = ""
	a.icloudEnableTargetFile = ""
	a.icloudEnableOpenNewTab = false
}

func (a *App) requestEnableICloud(fromSettings bool) {
	if a.icloudEnableBusy || a.effectivePlatform() != "darwin" {
		return
	}
	a.markWindowInteracted()
	a.icloudEnableBusy = true
	if fromSettings {
		a.icloudSettingsErr = ""
	} else {
		a.icloudEnableState = ""
	}

	win := a.win
	run := func() {
		status := a.detectICloudStatus()
		dispatchUI(win, func() {
			a.icloudEnableBusy = false
			if status.PermissionDenied {
				a.icloudStatus = icloud.Status{}
				if fromSettings {
					a.icloudSettingsErr = "denied"
				} else {
					a.icloudEnableState = "denied"
				}
				a.statusNote = a.t("icloud.note_permission_required")
				return
			}
			if !status.Available {
				a.icloudStatus = icloud.Status{}
				if fromSettings {
					a.icloudSettingsErr = "unavailable"
				} else {
					a.icloudEnableState = "unavailable"
				}
				return
			}

			a.icloudStatus = status
			a.icloudEnableState = ""
			a.icloudSettingsErr = ""
			if a.eng != nil {
				a.eng.SetICloudEnabled(context.Background(), true, status.MobileDocsDir)
			}
			a.saveConfigAsync()
			a.notifyPrefsChanged()
			a.statusNote = a.t("icloud.note_enabled")

			if !fromSettings {
				targetTab := a.icloudEnableTargetTab
				targetPath := a.icloudEnableTargetPath
				targetFile := a.icloudEnableTargetFile
				openNewTab := a.icloudEnableOpenNewTab
				a.closeICloudEnableModal()
				if strings.TrimSpace(targetPath) == "" {
					targetPath = status.RootDir
				}
				if openNewTab {
					entPath := targetPath
					isDir := true
					if targetFile != "" {
						entPath = targetFile
						isDir = false
					}
					a.openInNewTab(provider.Entry{
						HostID: provider.LocalHostID,
						Path:   entPath,
						Name:   filepath.Base(entPath),
						IsDir:  isDir,
					})
					return
				}
				if targetTab == nil || a.indexOfTab(targetTab) < 0 {
					targetTab = a.curTab()
				}
				if targetTab != nil {
					a.navigateTo(targetTab, provider.LocalHostID, targetPath, targetFile)
				}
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

func (a *App) disableICloud(persist bool) {
	a.icloudStatus = icloud.Status{}
	a.icloudSettingsErr = ""
	a.icloudEnableState = ""
	a.icloudEnableBusy = false
	if a.eng != nil {
		a.eng.SetICloudEnabled(context.Background(), false, a.localMobileDocsDir())
	}
	if persist {
		a.saveConfigAsync()
		a.notifyPrefsChanged()
	}
	a.evictOpenICloudTabsAndPreviews()
}

func (a *App) evictOpenICloudTabsAndPreviews() {
	home := a.homeDir
	if strings.TrimSpace(home) == "" {
		home = a.hostHomeDir(provider.LocalHostID)
	}
	type previewRef struct {
		paneID uint64
		tabID  uint64
	}
	for _, tab := range a.allTabs() {
		if tab == nil {
			continue
		}
		if tab.PreviewRoot != nil {
			var toClose []previewRef
			tab.PreviewRoot.walkTabs(func(pane *PreviewPane, pt *PreviewTab) {
				if pane != nil && pt != nil && pt.HostID == provider.LocalHostID && a.isLocalMobileDocsPath(pt.Path) {
					toClose = append(toClose, previewRef{paneID: pane.ID, tabID: pt.ID})
				}
			})
			for _, ref := range toClose {
				a.closePreviewTabIn(tab, ref.paneID, ref.tabID)
			}
		}
		if tab.HostID == provider.LocalHostID && tab.CategoryID == "" && a.isLocalMobileDocsPath(tab.Dir) {
			a.loadDirInternal(tab, provider.LocalHostID, home, "")
		}
	}
	a.syncActiveDirWatches()
	a.refreshNativeTagsFromIndex()
	a.syncPreview()
}

func (a *App) handleICloudDirError(hostID provider.HostID, dir string, err error) bool {
	if err == nil || hostID != provider.LocalHostID || !os.IsPermission(err) {
		return false
	}
	if a.isLocalMobileDocsPath(dir) || a.isICloudPath(dir) {
		a.statusNote = a.t("icloud.note_permission_required")
		a.disableICloud(true)
		a.openICloudEnableModal(a.curTab(), dir, "", false)
		a.icloudEnableState = "denied"
		return true
	}
	return false
}
