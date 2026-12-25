package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

type macVolumeKind uint8

const (
	macVolumeInternal macVolumeKind = iota
	macVolumeExternal
	macVolumeOptical
	macVolumeNetwork
)

type macVolumeInfo struct {
	Name       string
	Path       string
	Kind       macVolumeKind
	Ejectable  bool
	TotalBytes uint64
	FreeBytes  uint64
}

func (a *App) showLocationsSection(_ *Tab) bool {
	switch a.effectivePlatform() {
	case "darwin", "windows", "linux":
		return true
	default:
		return false
	}
}

func (a *App) trashDir() string {
	if strings.TrimSpace(a.homeDir) == "" {
		return ""
	}
	switch a.effectivePlatform() {
	case "darwin":
		return filepath.Join(filepath.Clean(a.homeDir), ".Trash")
	case "linux":
		return locations.ResolveLinuxTrashDir(os.Getenv("XDG_DATA_HOME"), a.homeDir)
	default:
		return ""
	}
}

func (a *App) isTrashDir(hostID provider.HostID, dir string) bool {
	td := a.trashDir()
	return td != "" && hostID == provider.LocalHostID && samePathForHost(hostID, dir, td)
}

func (a *App) isInTrash(hostID provider.HostID, p string) bool {
	td := a.trashDir()
	if td == "" || hostID != provider.LocalHostID || strings.TrimSpace(p) == "" {
		return false
	}
	cleanTarget := cleanPathForHost(hostID, p)
	cleanTrash := cleanPathForHost(hostID, td)
	if cleanTarget == cleanTrash {
		return false
	}
	rel, err := filepath.Rel(cleanTrash, cleanTarget)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (a *App) macVolumeForDir(hostID provider.HostID, dir string) (macVolumeInfo, bool) {
	if hostID != provider.LocalHostID || a.effectivePlatform() != "darwin" || strings.TrimSpace(dir) == "" {
		return macVolumeInfo{}, false
	}
	for _, vol := range a.macVolumes {
		if samePathForHost(hostID, dir, vol.Path) {
			return vol, true
		}
	}
	return macVolumeInfo{}, false
}

func (a *App) isMacVolumeRoot(hostID provider.HostID, dir string) bool {
	_, ok := a.macVolumeForDir(hostID, dir)
	return ok
}

func (a *App) tabSupportsPathEdit(t *Tab) bool {
	if t == nil || t.recentView() || t.spaceView() || t.trashView() || t.appResourceView() || t.workspaceView() {
		return false
	}
	dir := a.tabDisplayDir(t)
	if t.CategoryID == "" && (a.isTrashDir(t.HostID, dir) || a.isInTrash(t.HostID, dir) || a.isMacVolumeRoot(t.HostID, dir)) {
		return false
	}
	return true
}

func isTrashIgnoredEntryName(name string) bool {
	return name == ".DS_Store" || name == ".localized"
}

func detectTrashHasItems(trashDir string) bool {
	if trashDir == "" {
		return false
	}
	entries, err := os.ReadDir(trashDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !isTrashIgnoredEntryName(entry.Name()) {
			return true
		}
	}
	return false
}

func (a *App) detectMacVolumes(ctx context.Context) []macVolumeInfo {
	if a.macVolumesDetectFn != nil {
		return a.macVolumesDetectFn(ctx)
	}
	return detectMacVolumesDarwin(ctx)
}

func (a *App) refreshMacLocationsSync() {
	if a.effectivePlatform() != "darwin" {
		return
	}
	a.refreshAppResourceDiscovery()
	vols := a.detectMacVolumes(context.Background())
	hasTrash := detectTrashHasItems(a.trashDir())
	a.macVolumes = vols
	a.macTrashHasItems = hasTrash
}

func (a *App) refreshLocationsAsync() {
	a.refreshAppResourceDiscovery()
	if a.effectivePlatform() == "darwin" {
		a.refreshMacLocationsAsync()
		return
	}
	a.refreshPlatformLocationsAsync()
}

func (a *App) detectPlatformLocations(homeDir string) []locations.Item {
	if a.platformLocDetectFn != nil {
		return a.platformLocDetectFn(homeDir)
	}
	return locations.List(homeDir)
}

func (a *App) refreshPlatformLocationsSync() {
	plat := a.effectivePlatform()
	if plat != "windows" && plat != "linux" {
		return
	}
	a.refreshAppResourceDiscovery()
	a.platformLocations = a.detectPlatformLocations(a.homeDir)
}

func (a *App) refreshPlatformLocationsAsync() {
	plat := a.effectivePlatform()
	if plat != "windows" && plat != "linux" {
		return
	}
	a.platformLocMu.Lock()
	if a.platformLocRefreshing {
		a.platformLocPending = true
		a.platformLocMu.Unlock()
		return
	}
	a.platformLocRefreshing = true
	a.platformLocMu.Unlock()

	homeDir := a.homeDir
	win := a.win
	go func() {
		defer func() {
			a.platformLocMu.Lock()
			again := a.platformLocPending
			a.platformLocPending = false
			a.platformLocRefreshing = false
			a.platformLocMu.Unlock()
			if again {
				a.refreshPlatformLocationsAsync()
			}
		}()
		items := a.detectPlatformLocations(homeDir)
		if win != nil {
			win.Update(func() {
				a.platformLocations = items
			})
		} else {
			a.platformLocations = items
		}
	}()
}

func (a *App) openSystemTrash() {
	var err error
	if a.openSystemTrashFn != nil {
		err = a.openSystemTrashFn()
	} else {
		err = locations.OpenSystemTrash()
	}
	if err != nil {
		a.statusNote = err.Error()
	}
}

func (a *App) refreshMacLocationsAsync() {
	if a.effectivePlatform() != "darwin" {
		return
	}
	a.macLocMu.Lock()
	if a.macLocRefreshing {
		a.macLocPending = true
		a.macLocMu.Unlock()
		return
	}
	a.macLocRefreshing = true
	a.macLocMu.Unlock()

	trashDir := a.trashDir()
	win := a.win
	go func() {
		defer func() {
			a.macLocMu.Lock()
			again := a.macLocPending
			a.macLocPending = false
			a.macLocRefreshing = false
			a.macLocMu.Unlock()
			if again {
				a.refreshMacLocationsAsync()
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		vols := a.detectMacVolumes(ctx)
		cancel()
		hasTrash := detectTrashHasItems(trashDir)

		apply := func() {
			a.macVolumes = vols
			a.macTrashHasItems = hasTrash
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) startMacVolumesWatcher() {
	if a.effectivePlatform() != "darwin" || a.macVolumesWatchCancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.macVolumesWatchCancel = cancel
	go watchMacVolumesDarwin(ctx, func() {
		a.refreshMacLocationsAsync()
	})
}

func (a *App) stopMacVolumesWatcher() {
	if a.macVolumesWatchCancel != nil {
		a.macVolumesWatchCancel()
		a.macVolumesWatchCancel = nil
	}
}

func (a *App) ejectMacVolume(vol macVolumeInfo) {
	if !vol.Ejectable || vol.Path == "" {
		return
	}
	a.markWindowInteracted()
	ejectFn := a.macVolumeEjectFn
	if ejectFn == nil {
		if vol.Kind == macVolumeNetwork {
			ejectFn = ejectMacNetworkVolumeDarwin
		} else {
			ejectFn = ejectMacVolumeDarwin
		}
	}
	win := a.win
	fallbackDir := a.homeDir
	if fallbackDir == "" {
		fallbackDir = "/"
	}

	go func() {
		err := ejectFn(context.Background(), vol.Path)
		apply := func() {
			if err != nil {
				a.statusNote = a.tf("note.eject_failed", vol.Name, err)
				a.showNetworkAlert(a.t("locations.alert_title"), a.tf("note.eject_failed", vol.Name, err))
			} else {
				a.statusNote = a.tf("note.ejected", vol.Name)
				a.redirectTabsLeavingVolume(vol.Path, fallbackDir)
			}
			a.refreshMacLocationsAsync()
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func isPathAtOrInside(root, target string) bool {
	cleanRoot := filepath.Clean(root)
	cleanTarget := filepath.Clean(target)
	if cleanRoot == cleanTarget {
		return true
	}
	rel, err := filepath.Rel(cleanRoot, cleanTarget)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (a *App) redirectTabsLeavingVolume(mountPath, fallbackDir string) {
	if mountPath == "" || fallbackDir == "" {
		return
	}
	for _, tab := range a.allTabs() {
		if tab == nil || tab.HostID != provider.LocalHostID {
			continue
		}
		if isPathAtOrInside(mountPath, tab.Dir) {
			a.navigateTo(tab, provider.LocalHostID, fallbackDir, "")
		}
	}
	a.syncPreviewTabsOnTrash(provider.LocalHostID, []string{mountPath})
}

func (a *App) requestEmptyTrash() {
	if a.effectivePlatform() == "windows" {
		svc := a.trashService()
		if svc == nil {
			return
		}
		items, err := svc.List(context.Background())
		if err != nil || len(items) == 0 {
			return
		}
	} else {
		td := a.trashDir()
		if td == "" || (!a.macTrashHasItems && !a.trashHasItems()) {
			return
		}
	}
	a.markWindowInteracted()
	a.confirmThen(&confirmRequest{
		title:       a.emptyTrashConfirmTitle(),
		message:     a.emptyTrashConfirmDesc(),
		action:      a.emptyTrashConfirmBtn(),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			a.executeEmptyTrash()
		}
	})
}

func (a *App) executeEmptyTrash() {
	if a.effectivePlatform() == "windows" {
		svc := a.trashService()
		if svc == nil {
			return
		}
		if _, err := svc.Empty(context.Background()); err != nil {
			a.setTrashFeedback(a.tf("note.empty_trash_failed", err))
			return
		}
		a.clearTrashRecords()
		a.macTrashHasItems = false
		a.setTrashFeedback(a.t("note.emptied_trash"))
		a.reloadVisibleTabs()
		return
	}
	td := a.trashDir()
	if td == "" {
		return
	}
	if a.effectivePlatform() == "linux" {
		if err := emptyFreeDesktopTrashDir(td); err != nil {
			a.setTrashFeedback(a.tf("note.empty_trash_failed", err))
			return
		}
		a.clearTrashRecords()
	} else {
		emptyFn := a.macEmptyTrashFn
		if emptyFn == nil {
			emptyFn = emptyLocalTrashDir
		}
		if err := emptyFn(td); err != nil {
			a.setTrashFeedback(a.tf("note.empty_trash_failed", err))
			return
		}
		a.clearTrashRecords()
	}
	a.macTrashHasItems = false
	a.setTrashFeedback(a.t("note.emptied_trash"))
	for _, tab := range a.allTabs() {
		if tab != nil && a.isInTrash(tab.HostID, tab.Dir) {
			a.navigateTo(tab, provider.LocalHostID, td, "")
		}
	}
	a.reloadVisibleTabs()
}

func emptyFreeDesktopTrashDir(trashFilesDir string) error {
	if err := emptyLocalTrashDir(trashFilesDir); err != nil {
		return err
	}
	infoDir := filepath.Join(filepath.Dir(trashFilesDir), "info")
	entries, err := os.ReadDir(infoDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(infoDir, entry.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func emptyLocalTrashDir(trashDir string) error {
	entries, err := os.ReadDir(trashDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var firstErr error
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(trashDir, entry.Name())); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (a *App) requestDeleteImmediately(t *Tab, ents []provider.Entry) {
	if len(ents) == 0 {
		return
	}
	a.markWindowInteracted()
	var msg string
	if len(ents) == 1 {
		msg = a.tf(a.deleteConfirmDescSingle(), ents[0].Name)
	} else {
		msg = a.tf(a.deleteConfirmDescMulti(), len(ents))
	}
	a.confirmThen(&confirmRequest{
		title:       a.deleteConfirmTitle(),
		message:     msg,
		action:      a.deleteConfirmBtn(),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if confirmed {
			a.executeDeleteImmediately(t, ents)
		}
	})
}

func (a *App) executeDeleteImmediately(t *Tab, ents []provider.Entry) {
	if len(ents) == 0 {
		return
	}
	paths := make([]string, 0, len(ents))
	var firstErr error
	for _, ent := range ents {
		if err := os.RemoveAll(ent.Path); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if ent.TrashInfoPath != "" {
			_ = os.Remove(ent.TrashInfoPath)
		}
		paths = append(paths, ent.Path)
	}
	if len(paths) > 0 {
		a.deleteTrashRecords(paths)
		if t != nil {
			t.clearSelection()
		}
		a.syncPreviewTabsOnTrash(provider.LocalHostID, paths)
		a.macTrashHasItems = detectTrashHasItems(a.trashDir())
		a.reloadVisibleTabs()
	}
	if firstErr != nil {
		a.setTrashFeedback(a.tf("note.trash_failed", firstErr.Error()))
	} else if len(paths) == 1 {
		a.setTrashFeedback(a.tf("note.trash_deleted_one", ents[0].Name))
	} else if len(paths) > 1 {
		a.setTrashFeedback(a.tf("note.trash_deleted_many", len(paths)))
	}
}

func (a *App) trashDroppedPaths(t *Tab, paths []string) {
	if len(paths) == 0 {
		return
	}
	ents := make([]provider.Entry, 0, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(p)
		if clean == "" || a.isInTrash(provider.LocalHostID, clean) || a.isTrashDir(provider.LocalHostID, clean) {
			continue
		}
		info, err := os.Stat(clean)
		ents = append(ents, provider.Entry{
			HostID: provider.LocalHostID,
			Path:   clean,
			Name:   filepath.Base(clean),
			IsDir:  err == nil && info.IsDir(),
		})
	}
	if len(ents) == 0 {
		return
	}
	a.trashEntries(t, ents)
	a.macTrashHasItems = detectTrashHasItems(a.trashDir())
}

func (a *App) viewSidebarLocationsSection(c *ui.Context, t *Tab) {
	if a.showLocationsSection(t) {
		if a.effectivePlatform() != "darwin" {
			a.viewSidebarPlatformLocationsSection(c, t)
		} else {
			a.viewSidebarDarwinLocations(c, t)
		}
	} else {
		a.sidebarSectionLabel(c.Key("sidebar:locations-header"), a.t("sidebar.locations"))
	}
	a.viewSidebarRemoteLocations(c, t)
	a.viewSidebarSpaceRow(c, t)
}

func (a *App) viewSidebarDarwinLocations(c *ui.Context, t *Tab) {
	a.viewSidebarLocationsHeader(c)

	// 1. iCloud Drive
	a.viewSidebarICloudRow(c, t)

	// 2. Mounted Disks, Optical Drives & Network Volumes
	for _, vol := range a.macVolumes {
		icon := theme.IconHardDrive
		switch vol.Kind {
		case macVolumeOptical:
			icon = theme.IconDisc
		case macVolumeNetwork:
			icon = theme.IconNetworkDrive
		}
		a.viewSidebarVolumeRow(c, t, vol, icon)
	}

	// 3. WeChat download resources
	a.viewSidebarAppResourceRow(c, t)

	// 4. Trash (~/.Trash)
	if td := a.trashDir(); td != "" {
		a.viewSidebarTrashRow(c, t, td)
	}
}

func (a *App) viewSidebarLocationDirRow(c *ui.Context, t *Tab, item locations.Item, icon *ui.SVG, iconColor ui.Color, label string) {
	p := a.palette
	dirPath := item.Path
	cleanTarget := cleanPathForHost(provider.LocalHostID, dirPath)
	active := t.CategoryID == "" && t.HostID == provider.LocalHostID && !t.workspaceCtxValid() && cleanPathForHost(provider.LocalHostID, t.Dir) == cleanTarget
	isWindows := a.effectivePlatform() == "windows"
	canDisconnect := isWindows && item.Kind == locations.KindNetwork && item.VolumeTag != ""
	canEject := isWindows && (item.Kind == locations.KindRemovable || item.Kind == locations.KindOptical) && item.VolumeTag != ""

	rowH := float32(30)
	if item.HasCapacity() || item.Offline {
		rowH = 44
	}
	row := ui.Row(c.Key("sidebar:loc:" + item.ID)).FillWidth().Height(rowH).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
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
	if iconColor == (ui.Color{}) {
		iconColor = textCol
	}
	var actionClicked bool
	row.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		if item.HasCapacity() || item.Offline {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle()
				if item.Offline {
					offlineTxt := ui.Text(c, a.t("location.network_offline")).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
					a.glassTooltip(c, offlineTxt, a.t("location.network_offline_tip"))
				} else {
					capTxt := ui.Text(c, a.capacitySummaryText(item.TotalBytes, item.FreeBytes)).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
					a.glassTooltip(c, capTxt, a.capacityTooltipText(item.TotalBytes, item.FreeBytes))
				}
			})
		} else {
			ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}
		if canDisconnect || canEject {
			btnKey := "sidebar:loc:eject:" + item.ID
			if canDisconnect {
				btnKey = "sidebar:loc:disconnect:" + item.ID
			}
			actionBtn := ui.Box(c.Key(btnKey)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			tip := a.tf("sidebar.eject_drive_tip", label)
			if canDisconnect {
				tip = a.tf("sidebar.disconnect_drive_tip", label)
			}
			a.glassTooltip(c, actionBtn, tip)
			targetFg := p.TextMuted
			if actionBtn.Hovered() {
				actionBtn.Background(p.BgActive)
				targetFg = p.TextPrimary
			}
			actionBtn.Children(func() {
				ui.Icon(c, theme.IconEject).Size(12, 12).TextColor(targetFg)
			})
			if actionBtn.Clicked() {
				actionClicked = true
			}
		}
	})

	row.Drag(SidebarDragPayload{
		Kind:   SidebarDragFavorite,
		HostID: provider.LocalHostID,
		Path:   dirPath,
		Name:   label,
	})
	if payload, over := ui.DragOver[DragPayload](row); over && !(payload.CopyOnly && a.isTrashDir(provider.LocalHostID, dirPath)) {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok && !(payload.CopyOnly && a.isTrashDir(provider.LocalHostID, dirPath)) {
		a.handleDropToDir(payload, provider.LocalHostID, dirPath)
	}

	ent := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   dirPath,
		Name:   label,
		IsDir:  true,
	}
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildLocationDirContextMenu(m, ent, dirPath, nil)
		if canDisconnect || canEject {
			m.Separator()
			if canDisconnect {
				if m.Item(a.t("menu.disconnect")).Chosen() {
					a.disconnectPlatformDrive(item)
				}
			} else if m.Item(a.t("menu.eject_drive")).Chosen() {
				a.ejectPlatformVolume(item)
			}
		}
	}, a.contextMenuOptions())
	if actionClicked {
		if canDisconnect {
			a.disconnectPlatformDrive(item)
		} else {
			a.ejectPlatformVolume(item)
		}
	} else if row.Clicked() {
		a.navigateSidebarLocation(t, provider.LocalHostID, dirPath)
	}
}

func (a *App) viewSidebarVolumeRow(c *ui.Context, t *Tab, vol macVolumeInfo, icon *ui.SVG) {
	p := a.palette
	cleanTarget := cleanPathForHost(provider.LocalHostID, vol.Path)
	active := t.CategoryID == "" && t.HostID == provider.LocalHostID && !t.workspaceCtxValid() && cleanPathForHost(provider.LocalHostID, t.Dir) == cleanTarget

	rowH := float32(30)
	if vol.TotalBytes > 0 {
		rowH = 44
	}
	var ejectClicked bool
	row := ui.Row(c.Key("sidebar:loc:vol:" + vol.Path)).FillWidth().Height(rowH).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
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
	row.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(textCol)
		if vol.TotalBytes > 0 {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, vol.Name).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle()
				capTxt := ui.Text(c, a.capacitySummaryText(vol.TotalBytes, vol.FreeBytes)).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				a.glassTooltip(c, capTxt, a.capacityTooltipText(vol.TotalBytes, vol.FreeBytes))
			})
		} else {
			ui.Text(c, vol.Name).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}
		if vol.Ejectable {
			ejectBtn := ui.Box(c.Key("sidebar:loc:eject:"+vol.Path)).Size(22, 22).Radius(5).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			a.glassTooltip(c, ejectBtn, a.tf("sidebar.eject_tip", vol.Name))
			targetEjectFg := p.TextMuted
			if ejectBtn.Hovered() {
				ejectBtn.Background(p.BgActive)
				targetEjectFg = p.TextPrimary
			}
			ejectBtn.Children(func() {
				ui.Icon(c, theme.IconEject).Size(12, 12).TextColor(targetEjectFg)
			})
			if ejectBtn.Clicked() {
				ejectClicked = true
			}
		}
	})

	row.Drag(SidebarDragPayload{
		Kind:   SidebarDragFavorite,
		HostID: provider.LocalHostID,
		Path:   vol.Path,
		Name:   vol.Name,
	})
	if _, over := ui.DragOver[DragPayload](row); over {
		row.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok {
		a.handleDropToDir(payload, provider.LocalHostID, vol.Path)
	}

	ent := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   vol.Path,
		Name:   vol.Name,
		IsDir:  true,
	}
	row.PopoverMenu(func(m *ui.Menu) {
		a.buildLocationDirContextMenu(m, ent, vol.Path, &vol)
	}, a.contextMenuOptions())

	if ejectClicked {
		a.ejectMacVolume(vol)
	} else if row.Clicked() {
		a.navigateSidebarLocation(t, provider.LocalHostID, vol.Path)
	}
}

func sidebarTrashRowActive(t *Tab, isTrashDir bool) bool {
	return t != nil && t.CategoryID == "" && !t.appResourceView() && isTrashDir
}

func (a *App) viewSidebarTrashRow(c *ui.Context, t *Tab, td string) {
	p := a.palette
	active := sidebarTrashRowActive(t, a.isTrashDir(t.HostID, t.Dir))
	label := a.t("sidebar.trash")

	row := a.sidebarRow(c.Key("sidebar:loc:trash"), theme.IconTrash, ui.Color{}, label, 0, false, active, ui.Color{}).
		Drag(SidebarDragPayload{
			Kind:   SidebarDragFavorite,
			HostID: provider.LocalHostID,
			Path:   td,
			Name:   label,
		})
	if payload, over := ui.DragOver[DragPayload](row); over && !payload.CopyOnly && payload.HostID == provider.LocalHostID && len(payload.Paths) > 0 {
		row.Border(1, p.AccentDanger).Background(p.BgHover)
	}
	if payload, ok := ui.Drop[DragPayload](row); ok && !payload.CopyOnly && payload.HostID == provider.LocalHostID {
		a.trashDroppedPaths(t, payload.Paths)
	}

	ent := provider.Entry{
		HostID: provider.LocalHostID,
		Path:   td,
		Name:   label,
		IsDir:  true,
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(a.t("menu.open_new_tab")).Chosen() {
			a.openInNewTab(ent)
		}
		a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(ent.HostID, ent.Path))
		canSplit := a.dirPaneCount() < maxDirPanes
		if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
			a.splitDirWithEntry(a.activeDirPaneID, ent, SplitHorizontal)
		}
		if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
			a.splitDirWithEntry(a.activeDirPaneID, ent, SplitVertical)
		}
		m.Separator()
		if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!a.trashHasItems()).Chosen() {
			a.requestEmptyTrash()
		}
	}, a.contextMenuOptions())

	if row.Clicked() {
		a.navigateSidebarLocation(t, provider.LocalHostID, td)
	}
}

func (a *App) buildLocationDirContextMenu(m *ui.Menu, ent provider.Entry, dirPath string, vol *macVolumeInfo) {
	if m.Item(a.t("menu.open_new_tab")).Chosen() {
		a.openInNewTab(ent)
	}
	a.appendOpenInNewWindowItem(m, NewDirectoryWindowTarget(ent.HostID, ent.Path))
	canSplit := a.dirPaneCount() < maxDirPanes
	if m.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, ent, SplitHorizontal)
	}
	if m.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
		a.splitDirWithEntry(a.activeDirPaneID, ent, SplitVertical)
	}
	termLabel, termIcon := a.terminalMenuLabelAndIcon()
	if m.Item(termLabel).Icon(termIcon).Chosen() {
		a.openInTerminal(dirPath, true)
	}
	if a.isTrashDir(ent.HostID, dirPath) {
		m.Separator()
		if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!a.trashHasItems()).Chosen() {
			a.requestEmptyTrash()
		}
		return
	}
	if vol != nil && vol.Ejectable {
		m.Separator()
		if m.Item(a.t("menu.eject")).Chosen() {
			a.ejectMacVolume(*vol)
		}
	}
}

func (a *App) viewTrashDirectoryFooter(c *ui.Context, t *Tab) {
	if t == nil || !a.isTrashDir(t.HostID, t.Dir) {
		return
	}
	hasItems := a.macTrashHasItems || len(t.Entries) > 0
	hint := a.trashHintLabel()
	if !hasItems {
		hint = a.trashEmptyLabel()
	}
	a.viewTrashFooterBar(c, t, hasItems, hint, "trash-footer")
}

func (a *App) viewSidebarPlatformLocationsSection(c *ui.Context, t *Tab) {
	a.viewSidebarLocationsHeader(c)
	insertedAppResources := false
	for _, item := range a.platformLocations {
		loc := item
		if loc.Kind == locations.KindTrash && !insertedAppResources {
			a.viewSidebarAppResourceRow(c, t)
			insertedAppResources = true
		}
		icon, iconColor := a.locationIconAndColor(loc.Kind)
		label := a.locationDisplayLabel(loc)
		if loc.Kind == locations.KindTrash && a.effectivePlatform() == "windows" {
			a.viewSidebarInAppTrashRow(c, t, icon, iconColor, label)
			continue
		}
		if loc.ExternalApp {
			a.viewSidebarExternalTrashRow(c, icon, iconColor, label)
			continue
		}
		if loc.Path == "" {
			continue
		}
		a.viewSidebarLocationDirRow(c, t, loc, icon, iconColor, label)
	}
	if !insertedAppResources {
		a.viewSidebarAppResourceRow(c, t)
	}
}

func (a *App) viewSidebarExternalTrashRow(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label string) {
	row := a.sidebarRow(c.Key("sidebar:loc:external-trash"), icon, iconColor, label, 0, false, false, ui.Color{})
	if row.Clicked() {
		a.openSystemTrash()
	}
}

func (a *App) locationIconAndColor(kind locations.Kind) (*ui.SVG, ui.Color) {
	p := a.palette
	switch kind {
	case locations.KindRemovable:
		return theme.IconUsb, p.IconCyan
	case locations.KindOptical:
		return theme.IconDisc, p.TextSecondary
	case locations.KindNetwork:
		return theme.IconNetworkDrive, p.AccentInfo
	case locations.KindCloud:
		return theme.IconCloud, p.IconCyan
	case locations.KindTrash:
		return theme.IconTrash, p.TextSecondary
	case locations.KindRoot, locations.KindDisk:
		fallthrough
	default:
		return theme.IconHardDrive, p.TextSecondary
	}
}

func (a *App) locationDisplayLabel(item locations.Item) string {
	switch item.Kind {
	case locations.KindRoot:
		if item.Label != "" {
			return item.Label
		}
		return a.t("location.root_fs")
	case locations.KindTrash:
		if item.ExternalApp || a.effectivePlatform() == "windows" {
			return a.t("location.recycle_bin")
		}
		return a.t("sidebar.trash")
	case locations.KindDisk, locations.KindRemovable, locations.KindOptical, locations.KindNetwork:
		if item.VolumeTag != "" {
			if item.Label != "" {
				return item.Label + " (" + item.VolumeTag + ")"
			}
			switch item.Kind {
			case locations.KindRemovable:
				return a.tf("location.removable_disk", item.VolumeTag)
			case locations.KindOptical:
				return a.tf("location.optical_drive", item.VolumeTag)
			case locations.KindNetwork:
				return a.tf("location.network_drive", item.VolumeTag)
			default:
				return a.tf("location.local_disk", item.VolumeTag)
			}
		}
	}
	if item.Label != "" {
		return item.Label
	}
	return item.Path
}
