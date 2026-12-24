package mainwin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// isLocalMacApp reports whether ent is a local macOS .app application bundle directory.
func (a *App) isLocalMacApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "darwin" && ent.HostID == provider.LocalHostID && isMacAppBundle(ent)
}

// isLocalWinApp reports whether ent is a local Windows executable, shortcut, or installer (.exe/.lnk/.msi).
func (a *App) isLocalWinApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "windows" && ent.HostID == provider.LocalHostID && !ent.IsDir && isWindowsAppName(ent.Name)
}

// isLocalLinuxDesktopApp reports whether ent is a local Linux .desktop application entry.
func (a *App) isLocalLinuxDesktopApp(ent provider.Entry) bool {
	return a.effectivePlatform() == "linux" && ent.HostID == provider.LocalHostID && !ent.IsDir && isLinuxDesktopName(ent.Name)
}

// usesNativeFileIcon is limited to paths the macOS workspace can resolve locally.
// Cloud-only placeholders use vector file-type icons so icon resolution never triggers downloads.
func (a *App) usesNativeFileIcon(ent provider.Entry) bool {
	if ent.IsCloudOnly() {
		return false
	}
	return a.effectivePlatform() == "darwin" && ent.HostID == provider.LocalHostID && ent.Path != ""
}

// usesRemoteAppIcon reports whether ent is an application bundle or executable on a
// remote host that can supply its native OS icon.
func (a *App) usesRemoteAppIcon(ent provider.Entry) bool {
	if ent.IsCloudOnly() || ent.HostID == provider.LocalHostID || ent.Path == "" || a.eng == nil || a.eng.Registry == nil {
		return false
	}
	p, ok := a.eng.Registry.Get(ent.HostID)
	if !ok {
		return false
	}
	if _, ok := p.(provider.FileIconProvider); !ok {
		return false
	}
	osName := ""
	if hp, ok := p.(provider.HostOSProvider); ok {
		osName = strings.ToLower(strings.TrimSpace(hp.HostOS()))
	}
	switch osName {
	case "darwin":
		return isMacAppBundle(ent)
	case "windows":
		return !ent.IsDir && isWindowsAppName(ent.Name)
	case "linux":
		return !ent.IsDir && isLinuxDesktopName(ent.Name)
	default:
		return false
	}
}

func (a *App) loadRemoteFileIcon(hostID provider.HostID, path string, size int) ([]byte, error) {
	if a.eng == nil || a.eng.Registry == nil {
		return nil, fmt.Errorf("engine unavailable")
	}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok {
		return nil, fmt.Errorf("host %s not found", hostID)
	}
	iconProvider, ok := p.(provider.FileIconProvider)
	if !ok {
		return nil, provider.ErrUnsupported
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return iconProvider.FileIconPNG(ctx, path, size)
}

func (a *App) launchLocalPath(path string) {
	if path == "" {
		return
	}
	if a.openPathFn != nil {
		_ = a.openPathFn(path)
		return
	}
	if a.win != nil {
		_ = mygo.Shell.OpenPath(path)
	}
}

func (a *App) launchDesktopEntry(path string) {
	if path == "" {
		return
	}
	if a.launchAppFn != nil {
		if err := a.launchAppFn(path); err == nil {
			return
		}
	} else if a.win != nil {
		if err := mygo.Shell.LaunchApp(mygo.InstalledApp{Path: path}); err == nil {
			return
		}
	}
	a.launchLocalPath(path)
}

func (a *App) GitQuickOpenApp() string {
	return config.NormalizeGitQuickOpenApp(a.eng.Config.GitQuickOpenApp)
}

func (a *App) SetGitQuickOpenApp(mode string) {
	norm := config.NormalizeGitQuickOpenApp(mode)
	if a.GitQuickOpenApp() == norm {
		return
	}
	a.eng.Config.GitQuickOpenApp = norm
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) DefaultAppForCategory(cat string) config.DefaultAppConfig {
	if len(a.eng.Config.DefaultApps) == 0 {
		return config.DefaultAppConfig{}
	}
	return a.eng.Config.DefaultApps[cat]
}

func (a *App) SetDefaultAppForCategory(cat string, app config.DefaultAppConfig) {
	cat = strings.ToLower(strings.TrimSpace(cat))
	if !config.IsValidDefaultAppCategory(cat) {
		return
	}
	if !app.IsConfigured() {
		delete(a.eng.Config.DefaultApps, cat)
	} else {
		if a.eng.Config.DefaultApps == nil {
			a.eng.Config.DefaultApps = make(map[string]config.DefaultAppConfig)
		}
		a.eng.Config.DefaultApps[cat] = config.DefaultAppConfig{
			Name: strings.TrimSpace(app.Name),
			ID:   strings.TrimSpace(app.ID),
			Path: strings.TrimSpace(app.Path),
		}
	}
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func (a *App) DefaultAppForEntry(ent provider.Entry) (config.DefaultAppConfig, bool) {
	if ent.IsDir || ent.HostID != provider.LocalHostID {
		return config.DefaultAppConfig{}, false
	}
	cat := config.DefaultAppCategoryForPath(ent.Name)
	if cat == "" {
		cat = config.DefaultAppCategoryForPath(ent.Path)
	}
	if cat == "" {
		return config.DefaultAppConfig{}, false
	}
	app := a.DefaultAppForCategory(cat)
	return app, app.IsConfigured()
}

func (a *App) launchExternalURL(rawURL string) {
	if rawURL == "" {
		return
	}
	if a.openExternalURLFn != nil {
		_ = a.openExternalURLFn(rawURL)
		return
	}
	if a.win != nil {
		_ = mygo.Shell.OpenExternal(rawURL)
	}
}

func (a *App) launchLocalPathWithApp(path string, app config.DefaultAppConfig) {
	if path == "" {
		return
	}
	if a.openTargetWithAppFn != nil {
		if err := a.openTargetWithAppFn(path, app); err != nil {
			a.launchLocalPath(path)
			a.statusNote = a.t("note.default_app_fallback")
		}
		return
	}
	if a.win != nil {
		go func() {
			if err := fileops.OpenTargetWithApp(path, app); err != nil {
				a.win.Update(func() {
					a.launchLocalPath(path)
					a.statusNote = a.t("note.default_app_fallback")
				})
			}
		}()
		return
	}
	if err := fileops.OpenTargetWithApp(path, app); err != nil {
		a.launchLocalPath(path)
		a.statusNote = a.t("note.default_app_fallback")
	}
}

func (a *App) openExternalURL(rawURL string) {
	if rawURL == "" {
		return
	}
	if a.win != nil {
		a.win.Update(func() {
			a.openExternalURLOnUI(rawURL)
		})
		return
	}
	a.openExternalURLOnUI(rawURL)
}

func (a *App) openExternalURLOnUI(rawURL string) {
	if cat := config.DefaultAppCategoryForURL(rawURL); cat != "" {
		if app := a.DefaultAppForCategory(cat); app.IsConfigured() {
			if a.openTargetWithAppFn != nil {
				if err := a.openTargetWithAppFn(rawURL, app); err != nil {
					a.launchExternalURL(rawURL)
					a.statusNote = a.t("note.default_app_fallback")
				}
				return
			}
			if a.win != nil {
				go func() {
					if err := fileops.OpenTargetWithApp(rawURL, app); err != nil {
						a.win.Update(func() {
							a.launchExternalURL(rawURL)
							a.statusNote = a.t("note.default_app_fallback")
						})
					}
				}()
				return
			}
			if err := fileops.OpenTargetWithApp(rawURL, app); err != nil {
				a.launchExternalURL(rawURL)
				a.statusNote = a.t("note.default_app_fallback")
			}
			return
		}
	}
	a.launchExternalURL(rawURL)
}

func (a *App) openGitDirInEditor(dir string) {
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff || dir == "" {
		return
	}
	a.markWindowInteracted()
	if a.openDirInEditorFn != nil {
		if err := a.openDirInEditorFn(dir, mode); err != nil {
			a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
		}
		return
	}
	if a.win != nil {
		go func() {
			if err := fileops.OpenDirInEditor(dir, mode); err != nil {
				a.win.Update(func() {
					a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
				})
			}
		}()
		return
	}
	if err := fileops.OpenDirInEditor(dir, mode); err != nil {
		a.statusNote = a.tf("note.git_open_failed", fileops.EditorDisplayName(mode), err)
	}
}

func (a *App) openLocalEntryWithOS(ent provider.Entry) {
	if ent.HostID != provider.LocalHostID {
		return
	}
	a.recordExplicitFileOpen(ent)
	if a.isLocalLinuxDesktopApp(ent) {
		a.launchDesktopEntry(ent.Path)
		return
	}
	if app, ok := a.DefaultAppForEntry(ent); ok {
		a.launchLocalPathWithApp(ent.Path, app)
		return
	}
	a.launchLocalPath(ent.Path)
}

func (a *App) openEntryWithSpecificApp(ent provider.Entry, app config.DefaultAppConfig) {
	if ent.HostID != provider.LocalHostID || ent.Path == "" {
		return
	}
	a.markWindowInteracted()
	a.recordExplicitFileOpen(ent)
	a.launchLocalPathWithApp(ent.Path, app)
}

func (a *App) openAppStoreForEntry(ent provider.Entry) {
	a.markWindowInteracted()
	a.launchExternalURL(fileops.AppStoreURLForFile(ent.Path))
}

func (a *App) openWithAppsForEntry(ent provider.Entry) []fileops.RecommendedApp {
	if ent.IsDir || ent.HostID != provider.LocalHostID || ent.Path == "" {
		return nil
	}
	var raw []fileops.RecommendedApp
	if a.recommendedAppsFn != nil {
		raw = a.recommendedAppsFn(ent.Path)
	} else {
		ext := strings.ToLower(filepath.Ext(ent.Name))
		if ext == "" {
			ext = strings.ToLower(filepath.Ext(ent.Path))
		}
		cacheKey := "ext:" + ext
		if ext == "" {
			cacheKey = "path:" + ent.Path
		}
		if a.openWithRecCache == nil {
			a.openWithRecCache = make(map[string][]fileops.RecommendedApp, 16)
		}
		if cached, ok := a.openWithRecCache[cacheKey]; ok {
			raw = cached
		} else {
			if len(a.openWithRecCache) >= 128 {
				clear(a.openWithRecCache)
			}
			raw = fileops.RecommendedAppsForFile(ent.Path)
			a.openWithRecCache[cacheKey] = raw
		}
	}

	out := make([]fileops.RecommendedApp, 0, len(raw)+1)
	seenPath := make(map[string]bool, len(raw)+1)
	seenID := make(map[string]bool, len(raw)+1)
	add := func(r fileops.RecommendedApp) {
		if r.Name == "" && r.Path == "" && r.ID == "" {
			return
		}
		if r.Name == "" {
			r.Name = (config.DefaultAppConfig{ID: r.ID, Path: r.Path}).DisplayName()
		}
		if r.Path != "" {
			if seenPath[r.Path] {
				return
			}
			seenPath[r.Path] = true
		}
		if r.ID != "" {
			if seenID[r.ID] {
				return
			}
			seenID[r.ID] = true
		}
		out = append(out, r)
	}

	if cfgApp, ok := a.DefaultAppForEntry(ent); ok {
		add(fileops.RecommendedApp{
			Name: cfgApp.DisplayName(),
			ID:   cfgApp.ID,
			Path: cfgApp.Path,
		})
	}
	for _, r := range raw {
		add(r)
	}
	return out
}

func (a *App) menuIconForAppPath(appPath string) ui.MenuIcon {
	appPath = strings.TrimSpace(appPath)
	if appPath == "" {
		return nil
	}
	if a.menuAppIconFn != nil {
		return a.menuAppIconFn(appPath)
	}
	if a.win == nil {
		return nil
	}
	if a.appMenuIconCache == nil {
		a.appMenuIconCache = make(map[string]ui.MenuIcon, 32)
	}
	if cached, ok := a.appMenuIconCache[appPath]; ok {
		return cached
	}
	var icon ui.MenuIcon
	if pngBytes, err := mygo.Shell.FileIcon(appPath, 32); err == nil && len(pngBytes) > 0 {
		if ic, err := mygo.NewMenuIcon(pngBytes, false); err == nil {
			icon = ic
		}
	}
	if len(a.appMenuIconCache) >= 256 {
		clear(a.appMenuIconCache)
	}
	a.appMenuIconCache[appPath] = icon
	return icon
}

func (a *App) openEntry(t *Tab, ent provider.Entry) {
	t.clearPendingAutoPreview()
	a.markWindowInteracted()
	a.focusPaneForTab(t)
	if t != nil && t.trashView() {
		return
	}
	if t != nil && t.appResourceView() && t.appResourceUnsupported(ent.Path) {
		a.statusNote = a.t("app_resources.unsupported_preview")
		return
	}
	if t != nil && t.appResourceView() {
		if fullPath := a.appResourceDecodedFullPath(ent.SourcePath); fullPath != "" && !ent.IsDir {
			ent = appResourceWithContent(ent, fullPath, strings.TrimPrefix(strings.ToLower(filepath.Ext(fullPath)), "."))
		}
	}
	if a.isLocalMacApp(ent) {
		a.launchLocalPath(ent.Path)
		return
	}
	if ent.IsDir {
		if t != nil && a.isGitProjectMode(t) {
			a.restoreDevModeFolderExpansion(t, ent.Path)
			a.openFolderPreviewTab(t, ent)
			return
		}
		if t != nil && t.spaceView() && a.openWindowFn != nil {
			a.openWindowFn(NewDirectoryWindowTarget(ent.HostID, ent.Path))
			return
		}
		a.navigateTo(t, ent.HostID, ent.Path, "")
		return
	}
	if !ent.IsDir && ent.HostID == provider.LocalHostID && a.entryCloudState(ent) != provider.CloudNone {
		a.downloadICloudEntry(t, ent, true)
		return
	}
	if isS3Host(ent.HostID) {
		a.openFileInNewPreviewTab(ent)
		return
	}
	a.openLocalEntryWithOS(ent)
}

func (a *App) openPackageContents(t *Tab, ent provider.Entry) {
	if !ent.IsDir {
		return
	}
	a.markWindowInteracted()
	a.navigateTo(t, ent.HostID, ent.Path, "")
}

func (a *App) openInNewTab(ent provider.Entry) {
	a.openEntryInNewTabInPane(a.activeDirPaneID, ent)
}

func (a *App) openInTerminal(path string, isDir bool) {
	a.markWindowInteracted()
	dir := path
	if !isDir {
		dir = filepath.Dir(path)
	}
	termCfg := a.DefaultAppForCategory(config.DefaultAppCategoryTerminal)
	if err := fileops.OpenInTerminalWithApp(dir, a.eng.Config.TerminalCmd, termCfg); err != nil {
		a.statusNote = err.Error()
	}
}

func (a *App) terminalDisplayNameAndIcon() (string, ui.MenuIcon) {
	termCfg := a.DefaultAppForCategory(config.DefaultAppCategoryTerminal)
	if termCfg.IsConfigured() {
		return termCfg.DisplayName(), a.menuIconForAppPath(termCfg.Path)
	}
	return a.t("terminal.system_name"), a.menuIconForAppPath(fileops.SystemTerminalAppPath())
}

func (a *App) terminalMenuLabelAndIcon() (string, ui.MenuIcon) {
	name, icon := a.terminalDisplayNameAndIcon()
	return a.tf("pane.open_in_app", name), icon
}

func (a *App) editorDisplayNameAndIcon(mode string) (string, ui.MenuIcon) {
	name := fileops.EditorDisplayName(mode)
	return name, a.menuIconForAppPath(fileops.EditorAppPath(mode))
}
