package mainwin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func onboardingSurface(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.Hex("#16171B")
	}
	return ui.Hex("#F3F4F6")
}

func onboardingTile(p theme.Palette) ui.Color {
	if p.Dark {
		return ui.Hex("#1D1F24")
	}
	return ui.Hex("#E9ECF1")
}

func (a *App) viewOnboarding(c *ui.Context, pane *DirPane, t *Tab) {
	p := a.palette
	if t.OnboardingFocusReq {
		// focus is applied when building the search input
	}
	a.ensureOnboardingRecentLoaded()
	if a.eng != nil && a.eng.NativeTagIndexSupported(provider.LocalHostID) {
		a.ensureNativeTagsLoaded(provider.LocalHostID)
	}
	col := ui.Column(c.Key(fmt.Sprintf("onboarding:%d", t.ID))).Fill().Background(p.BgCanvas).Padding(dirPaneTabsHeaderHeight, 0, 0, 0)
	col.Children(func() {
		ui.Scroll(c.Key(fmt.Sprintf("onboarding-scroll:%d", t.ID))).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(24, 32, 24, 32).Gap(0).Children(func() {
				a.viewOnboardingSearchBox(c, t)
				if strings.TrimSpace(t.OnboardingQuery) != "" {
					a.viewOnboardingSearchResults(c, t)
				} else {
					a.viewOnboardingSections(c, t)
				}
			})
		})
	})
}

func (a *App) viewOnboardingSearchBox(c *ui.Context, t *Tab) {
	p := a.palette
	row := ui.Row(c.Key(fmt.Sprintf("onboarding-search:%d", t.ID))).FillWidth().Height(50).Radius(12).
		Background(onboardingSurface(p)).Padding(0, 14, 0, 16).Gap(11).AlignItems(ui.Center)
	var submitted bool
	row.Children(func() {
		ui.Icon(c, theme.IconSearch).Size(18, 18).TextColor(p.TextMuted)
		inp := a.styledTextInput(c, &t.OnboardingQuery).
			Placeholder(a.t("onboarding.search_placeholder")).
			FontSize(14).Grow(1).MinWidth(0)
		if t.OnboardingFocusReq {
			inp.Focus(ui.FocusOptions{PreventScroll: true})
			t.OnboardingFocusReq = false
		}
		inp.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == 0 && k.Key == ui.KeyEscape {
				t.OnboardingQuery = ""
				t.OnboardingPendingQ = ""
				t.OnboardingHits = nil
				t.OnboardingSearching = false
				t.OnboardingSearchGen++
				return true
			}
			return false
		})
		if inp.Submitted() {
			submitted = true
		}
		if t.OnboardingQuery != t.OnboardingPendingQ {
			a.scheduleOnboardingSearch(t)
		}
		kbd := ui.Row(c.Key("onboarding-search-kbd")).Height(22).PaddingX(7).Radius(5).Background(onboardingTile(p)).AlignItems(ui.Center)
		kbd.Children(func() {
			ui.Text(c, "⌘K").FontSize(11).TextColor(p.TextMuted).SingleLine()
		})
	})
	if submitted {
		a.submitOnboardingQuery(t)
	}
	hint := ui.Row(c.Key(fmt.Sprintf("onboarding-search-hint:%d", t.ID))).FillWidth().Margin(9, 0, 0, 2).Children(func() {
		ui.Text(c, a.t("onboarding.search_hint")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
	})
	_ = hint
}

func (a *App) scheduleOnboardingSearch(t *Tab) {
	if t == nil {
		return
	}
	a.onboardingSearchSched++
	sched := a.onboardingSearchSched
	if a.onboardingSearchTimer != nil {
		a.onboardingSearchTimer.Stop()
		a.onboardingSearchTimer = nil
	}
	t.OnboardingPendingQ = t.OnboardingQuery
	q := strings.TrimSpace(t.OnboardingQuery)
	if q == "" {
		t.OnboardingSearchGen++
		t.OnboardingHits = nil
		t.OnboardingSearching = false
		return
	}
	run := func() {
		if sched != a.onboardingSearchSched || !t.Onboarding || t.OnboardingQuery != q {
			return
		}
		a.runOnboardingSearch(t, q)
	}
	delay := 120 * time.Millisecond
	if a.win == nil {
		run()
		return
	}
	a.onboardingSearchTimer = time.AfterFunc(delay, func() {
		if a.win != nil {
			a.win.Update(run)
		}
	})
}

func (a *App) runOnboardingSearch(t *Tab, q string) {
	if t == nil {
		return
	}
	t.OnboardingSearchGen++
	gen := t.OnboardingSearchGen
	t.OnboardingSearching = true
	var (
		hits     []search.Hit
		searchFn = func() []search.Hit {
			if a.eng == nil || a.eng.Search == nil {
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			return a.eng.Search.Search(ctx, q, 40)
		}
		apply = func(res []search.Hit) {
			if t.OnboardingSearchGen != gen || !t.Onboarding || strings.TrimSpace(t.OnboardingQuery) != q {
				return
			}
			t.OnboardingHits = res
			t.OnboardingSearching = false
		}
	)
	if a.win != nil {
		go func() {
			res := searchFn()
			a.win.Update(func() { apply(res) })
		}()
		return
	}
	hits = searchFn()
	apply(hits)
}

func (a *App) submitOnboardingQuery(t *Tab) {
	if t == nil {
		return
	}
	q := strings.TrimSpace(t.OnboardingQuery)
	if q == "" {
		return
	}
	if t.OnboardingQuery != t.OnboardingPendingQ || (len(t.OnboardingHits) == 0 && !t.OnboardingSearching) {
		a.onboardingSearchSched++
		t.OnboardingPendingQ = q
		a.runOnboardingSearch(t, q)
	}
	// Path-like queries navigate directly.
	if strings.HasPrefix(q, "~") || strings.HasPrefix(q, "/") || (len(q) > 2 && q[1] == ':') {
		t.PathInput = q
		t.PathEditing = true
		t.PathFocusReq = true
		a.submitPathInput(t)
		return
	}
	for _, hit := range t.OnboardingHits {
		a.openOnboardingHit(t, hit)
		return
	}
}

func (a *App) openOnboardingHit(t *Tab, hit search.Hit) {
	host := hit.HostID
	if host == "" {
		host = provider.LocalHostID
	}
	if hit.IsDir {
		a.navigateTo(t, host, hit.Path, "")
		return
	}
	a.navigateTo(t, host, dirPathForHost(host, hit.Path), hit.Path)
}

func (a *App) onboardingSectionHead(c *ui.Context, key, title, action string, onAction func()) ui.Element {
	p := a.palette
	row := ui.Row(c.Key(key)).FillWidth().Margin(26, 0, 10, 0).AlignItems(ui.Center)
	row.Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine().Grow(1)
		if action != "" {
			btn := ui.Row(c).Padding(3, 2).Radius(5).AlignItems(ui.Center).Gap(4).Cursor(ui.CursorPointer).
				Role(ui.RoleButton).Label(action)
			if btn.Hovered() {
				btn.Background(p.BgHover)
			}
			btn.Children(func() {
				ui.Text(c, action).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			})
			if onAction != nil && btn.Clicked() {
				onAction()
			}
		}
	})
	return row
}

type onboardingFavorite struct {
	hostID provider.HostID
	item   favoriteItem
	idx    int
	total  int
	label  string
	sub    string
	online bool
	remote bool
	host   provider.HostInfo
}

func (a *App) onboardingFavorites() []onboardingFavorite {
	var out []onboardingFavorite
	favs, _ := a.favoritesForHost(provider.LocalHostID)
	totalLocal := len(favs)
	for idx, item := range favs {
		out = append(out, onboardingFavorite{
			hostID: provider.LocalHostID,
			item:   item,
			idx:    idx,
			total:  totalLocal,
			label:  a.favoriteDisplayLabelForHost(provider.LocalHostID, item),
			sub:    compactMenuPath(item.Path, a.homeDir),
		})
	}
	for _, e := range a.sidebarRemoteFavoriteEntries() {
		hostName := a.hostDisplayName(e.Host)
		sub := hostName
		if e.Host.Online {
			sub += " · " + a.t("device.online")
		} else {
			sub += " · " + a.t("settings.devices_offline")
		}
		out = append(out, onboardingFavorite{
			hostID: e.Host.ID,
			item:   e.Item,
			idx:    e.Index,
			total:  e.Total,
			label:  a.favoriteDisplayLabelForHost(e.Host.ID, e.Item),
			sub:    sub,
			online: e.Host.Online,
			remote: true,
			host:   e.Host,
		})
	}
	return out
}

func (a *App) viewOnboardingSections(c *ui.Context, t *Tab) {
	favHead := a.onboardingSectionHead(c, "onboarding:fav-head", a.t("sidebar.favorites"), "", nil)
	if a.canEditFavoritesForHost(provider.LocalHostID) {
		favHead.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("menu.reset_favorites")).Chosen() {
				a.resetDefaultFavoritesForHost(provider.LocalHostID)
			}
		}, a.contextMenuOptions())
	}
	a.viewOnboardingFavorites(c, t, "")
	a.onboardingSectionHead(c, "onboarding:recent-head", a.t("onboarding.recent_added"), a.t("onboarding.view_all"), func() {
		a.navigateRecent(t, recent.TabAdded, true)
	})
	a.viewOnboardingRecent(c, t)
	a.onboardingSectionHead(c, "onboarding:loc-head", a.t("sidebar.locations"), a.t("onboarding.add_device"), func() {
		a.openNetworkLocationModal()
	})
	a.viewOnboardingLocations(c, t)
	a.viewOnboardingMini(c, t)
}

func (a *App) viewOnboardingFavorites(c *ui.Context, t *Tab, query string) {
	p := a.palette
	all := a.onboardingFavorites()
	q := strings.ToLower(strings.TrimSpace(query))
	filtered := make([]onboardingFavorite, 0, len(all))
	for _, f := range all {
		if q != "" && !strings.Contains(strings.ToLower(f.label+" "+f.sub+" "+f.item.Path), q) {
			continue
		}
		filtered = append(filtered, f)
	}
	if len(filtered) == 0 {
		if query == "" {
			box := ui.Row(c.Key("onboarding:fav-empty")).FillWidth().Height(52).Radius(10).Background(onboardingSurface(p)).AlignItems(ui.Center).PaddingX(12)
			box.Children(func() {
				ui.Text(c, a.t("sidebar.favorites_empty")).FontSize(12).TextColor(p.TextMuted).SingleLine()
			})
		}
		return
	}
	for i := 0; i < len(filtered); i += 3 {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			for j := 0; j < 3; j++ {
				if i+j >= len(filtered) {
					ui.Box(c).Grow(1).MinWidth(0)
					continue
				}
				fav := filtered[i+j]
				a.viewOnboardingFavoriteCard(c, t, fav)
			}
		})
	}
}

func (a *App) viewOnboardingFavoriteCard(c *ui.Context, t *Tab, fav onboardingFavorite) {
	p := a.palette
	card := ui.Row(c.Key(fmt.Sprintf("onboarding:fav:%s:%s", fav.hostID, fav.item.Path))).
		Grow(1).MinWidth(0).Height(56).Radius(10).Background(onboardingSurface(p)).
		Padding(0, 10, 0, 10).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if _, over := ui.DragOver[DragPayload](card); over {
		card.Background(p.AccentInfoBg)
	}
	if payload, ok := ui.Drop[DragPayload](card); ok {
		a.handleDropToDir(payload, fav.hostID, fav.item.Path)
	}
	card.Drag(SidebarDragPayload{
		Kind:   SidebarDragFavorite,
		HostID: fav.hostID,
		Path:   fav.item.Path,
		Name:   fav.label,
	})
	if src, ok := ui.Drop[SidebarDragPayload](card); ok && src.Kind == SidebarDragFavorite && src.HostID == fav.hostID && src.Path != fav.item.Path {
		a.moveFavoriteToIndexForHost(fav.hostID, src.Path, fav.idx)
	}
	if src, over := ui.DragOver[SidebarDragPayload](card); over && src.Kind == SidebarDragFavorite && src.HostID == fav.hostID && src.Path != fav.item.Path {
		card.Background(p.BgActive)
	}
	card.Children(func() {
		tile := ui.Box(c).Size(32, 32).Radius(8).Background(onboardingTile(p)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		tile.Children(func() {
			ic := fav.item.Icon
			if ic == nil {
				ic = theme.IconFolder
			}
			ui.Icon(c, ic).Size(16, 16).TextColor(favoriteIconColorForKind(p, fav.item.Kind))
		})
		col := ui.Column(c).Grow(1).MinWidth(0).Gap(2)
		col.Children(func() {
			ui.Text(c, fav.label).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
			sub := ui.Row(c).AlignItems(ui.Center).Gap(4)
			sub.Children(func() {
				if fav.online {
					ui.Box(c).Size(5, 5).Radius(99).Background(p.AccentSuccess).Shrink(0)
				}
				ui.Text(c, fav.sub).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
			})
		})
	})
	card.PopoverMenu(func(m *ui.Menu) {
		a.buildFavoriteContextMenu(m, fav.item, fav.hostID, fav.idx, fav.total)
	}, a.contextMenuOptions())
	if card.Clicked() {
		a.navigateSidebarLocation(t, fav.hostID, fav.item.Path)
	}
}

func (a *App) viewOnboardingRecent(c *ui.Context, t *Tab) {
	p := a.palette
	items := a.onboardingRecent
	if len(items) > 4 {
		items = items[:4]
	}
	if len(items) == 0 {
		box := ui.Row(c.Key("onboarding:recent-empty")).FillWidth().Height(72).Radius(10).Background(onboardingSurface(p)).AlignItems(ui.Center).Justify(ui.Center)
		box.Children(func() {
			ui.Text(c, a.t("onboarding.recent_empty")).FontSize(12).TextColor(p.TextMuted).SingleLine()
		})
		return
	}
	for i := 0; i < len(items); i += 4 {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
			for j := 0; j < 4; j++ {
				if i+j >= len(items) {
					ui.Box(c).Grow(1).MinWidth(0)
					continue
				}
				it := items[i+j]
				a.viewOnboardingRecentCard(c, t, it)
			}
		})
		if i+4 < len(items) {
			ui.Box(c).Height(10)
		}
	}
}

func onboardingRecentTint(p theme.Palette, ent provider.Entry) ui.Color {
	ext := strings.ToLower(filepath.Ext(ent.Name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".bmp":
		return p.IconBlue.Alpha(0.20)
	case ".xls", ".xlsx", ".csv", ".numbers":
		return p.IconTeal.Alpha(0.20)
	case ".go", ".js", ".ts", ".py", ".rs", ".json", ".yaml", ".yml", ".toml":
		return p.IconViolet.Alpha(0.20)
	case ".pdf":
		return p.IconRose.Alpha(0.20)
	default:
		return onboardingTile(p)
	}
}

func (a *App) viewOnboardingRecentCard(c *ui.Context, t *Tab, it recent.Item) {
	p := a.palette
	ent := it.Entry
	card := ui.Column(c.Key(fmt.Sprintf("onboarding:recent:%s", ent.Path))).Grow(1).MinWidth(0).Cursor(ui.CursorPointer)
	card.Children(func() {
		thumb := ui.Row(c).FillWidth().Height(74).Radius(9).Background(onboardingRecentTint(p, ent)).AlignItems(ui.Center).Justify(ui.Center)
		thumb.Children(func() {
			a.viewFileIcon(c, ent, 30, 64)
		})
		info := ui.Column(c).FillWidth().Margin(8, 2, 0, 2).Gap(2)
		info.Children(func() {
			ui.Text(c, ent.Name).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().FillWidth()
			meta := a.tr.CalendarTime(it.EventTime, a.recentNow())
			if ent.Size > 0 && !ent.IsDir {
				meta += " · " + formatSize(ent.Size)
			}
			ui.Text(c, meta).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().FillWidth()
		})
	})
	if card.Clicked() {
		host := ent.HostID
		if host == "" {
			host = provider.LocalHostID
		}
		if ent.IsDir {
			a.navigateTo(t, host, ent.Path, "")
		} else {
			a.navigateTo(t, host, dirPathForHost(host, ent.Path), ent.Path)
		}
	}
}

func (a *App) onboardingLocationSpec(e sidebarLocationEntry) (label, sub string, ic *ui.SVG, col ui.Color, status string, online bool, showStatus bool) {
	p := a.palette
	switch e.Kind {
	case sidebarLocationICloud:
		label = a.icloudDriveLabel()
		sub = a.t("sidebar.icloud")
		ic = theme.IconCloud
		col = p.IconCyan
	case sidebarLocationVolume:
		label = e.Volume.Name
		ic = theme.IconHardDrive
		switch e.Volume.Kind {
		case macVolumeOptical:
			ic = theme.IconDisc
		case macVolumeNetwork:
			ic = theme.IconNetworkDrive
		}
		col = p.TextSecondary
		if e.Volume.TotalBytes > 0 {
			sub = a.capacitySummaryText(e.Volume.TotalBytes, e.Volume.FreeBytes)
		}
	case sidebarLocationPlatform:
		ic, col = a.locationIconAndColor(e.Location.Kind)
		label = a.locationDisplayLabel(e.Location)
		sub = compactMenuPath(a.LocationPath(e.Location), a.homeDir)
		if e.Location.HasCapacity() {
			sub = a.capacitySummaryText(e.Location.TotalBytes, e.Location.FreeBytes)
		}
		if e.Location.Offline {
			showStatus = true
			online = false
			status = a.t("location.network_offline")
		}
	case sidebarLocationAppResource:
		label = a.appResourceLabel()
		ic = theme.IconChat
		col = p.IconTeal
		if a.appResourceDisc.PermissionDenied {
			showStatus = true
			online = false
			status = a.t("app_resources.permission_hint")
		}
	case sidebarLocationTrash:
		label = a.t("sidebar.trash")
		ic = theme.IconTrash
		col = p.TextSecondary
	case sidebarLocationInAppTrash:
		ic, col = a.locationIconAndColor(e.Location.Kind)
		label = a.locationDisplayLabel(e.Location)
	case sidebarLocationExternalTrash:
		ic, col = a.locationIconAndColor(e.Location.Kind)
		label = a.locationDisplayLabel(e.Location)
	case sidebarLocationRemote:
		label = a.hostDisplayName(e.Host)
		sub = a.deviceKindLabel(e.Host.Kind, e.Host.Badge)
		if e.Host.Path.Address != "" {
			sub += " · " + e.Host.Path.Address
		}
		ic = theme.IconDevice
		col = p.IconCyan
		showStatus = true
		online = e.Host.Online
		if e.Host.Online {
			status = a.t("device.online")
		} else {
			status = a.t("settings.devices_offline")
		}
	}
	if ic == nil {
		ic = theme.IconFolder
	}
	if col == (ui.Color{}) {
		col = p.TextSecondary
	}
	return
}

// LocationPath returns the browse path for a platform location.
func (a *App) LocationPath(item locations.Item) string {
	return item.Path
}

func (a *App) openOnboardingLocation(t *Tab, e sidebarLocationEntry) {
	switch e.Kind {
	case sidebarLocationICloud:
		a.openICloudSidebarEntry(t)
	case sidebarLocationVolume:
		a.navigateSidebarLocation(t, provider.LocalHostID, e.Volume.Path)
	case sidebarLocationPlatform:
		a.navigateSidebarLocation(t, provider.LocalHostID, e.Location.Path)
	case sidebarLocationAppResource:
		a.navigateAppResource(t, true)
		if a.appResourceDisc.PermissionDenied && a.effectivePlatform() == "darwin" {
			a.requestAppResourcePermission()
		}
	case sidebarLocationTrash:
		if td := a.trashDir(); td != "" {
			a.navigateSidebarLocation(t, provider.LocalHostID, td)
		}
	case sidebarLocationInAppTrash:
		a.navigateTrashView(t)
	case sidebarLocationExternalTrash:
		a.openSystemTrash()
	case sidebarLocationRemote:
		a.openSidebarRemoteLocation(t, e.Host.ID, a.hostHomeDir(e.Host.ID))
	}
}

func (a *App) viewOnboardingLocations(c *ui.Context, t *Tab) {
	p := a.palette
	entries := a.orderedSidebarLocationEntries(a.sidebarLocationEntries())
	if len(entries) == 0 {
		box := ui.Row(c.Key("onboarding:loc-empty")).FillWidth().Height(52).Radius(10).Background(onboardingSurface(p)).AlignItems(ui.Center).PaddingX(12)
		box.Children(func() {
			ui.Text(c, a.t("sidebar.favorites_empty")).FontSize(12).TextColor(p.TextMuted).SingleLine()
		})
		return
	}
	for i := 0; i < len(entries); i += 2 {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			for j := 0; j < 2; j++ {
				if i+j >= len(entries) {
					ui.Box(c).Grow(1).MinWidth(0)
					continue
				}
				e := entries[i+j]
				a.viewOnboardingLocationCard(c, t, e)
			}
		})
		if i+2 < len(entries) {
			ui.Box(c).Height(8)
		}
	}
}

func (a *App) viewOnboardingLocationCard(c *ui.Context, t *Tab, e sidebarLocationEntry) {
	p := a.palette
	label, sub, ic, col, status, online, showStatus := a.onboardingLocationSpec(e)
	card := ui.Row(c.Key("onboarding:loc:"+e.ID)).Grow(1).MinWidth(0).Height(52).Radius(10).
		Background(onboardingSurface(p)).Padding(0, 10, 0, 10).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	card.Drag(SidebarDragPayload{Kind: SidebarDragLocation, LocationID: e.ID})
	a.attachSidebarLocationReorder(card, e.ID)
	a.appendSidebarPinnedMarker(c, card, e.ID)
	if dropDir, ok := a.onboardingLocationDropDir(e); ok {
		if _, over := ui.DragOver[DragPayload](card); over {
			card.Border(1, p.AccentInfo).Background(p.AccentInfoBg)
		}
		if payload, ok := ui.Drop[DragPayload](card); ok {
			a.handleDropToDir(payload, provider.LocalHostID, dropDir)
		}
	}
	card.Children(func() {
		tile := ui.Box(c).Size(30, 30).Radius(8).Background(onboardingTile(p)).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		tile.Children(func() {
			ui.Icon(c, ic).Size(15, 15).TextColor(col)
		})
		info := ui.Column(c).Grow(1).MinWidth(0).Gap(2)
		info.Children(func() {
			top := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5)
			top.Children(func() {
				ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				if showStatus {
					dot := p.TextMuted
					if online {
						dot = p.AccentSuccess
					}
					ui.Box(c).Size(5, 5).Radius(99).Background(dot).Shrink(0)
					ui.Text(c, status).FontSize(10.5).TextColor(p.TextMuted).SingleLine().Shrink(0)
				}
			})
			if sub != "" {
				ui.Text(c, sub).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			}
		})
	})
	switch e.Kind {
	case sidebarLocationRemote:
		host := e.Host
		homeDir := cleanPathForHost(host.ID, a.hostHomeDir(host.ID))
		card.PopoverMenu(func(m *ui.Menu) {
			ent := provider.Entry{HostID: host.ID, Path: homeDir, Name: a.hostDisplayName(host), IsDir: true}
			a.buildSidebarRemoteHostContextMenu(m, host, homeDir, ent)
			m.Separator()
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
		open := card.Hovered()
		ui.PopoverBase(c, card, &open, func(panel ui.Element) {
			panel.AttachTo(card, ui.AnchorEnd, ui.AnchorStart).MarginStart(6).
				Width(238).Padding(10).Radius(10).PassThrough().Transition(dropdownTransition)
			a.styleGlassPanel(panel)
			a.viewSidebarRemoteConnectionCard(c, panel, host)
		})
	case sidebarLocationPlatform:
		ent := provider.Entry{HostID: provider.LocalHostID, Path: e.Location.Path, Name: label, IsDir: true}
		card.PopoverMenu(func(m *ui.Menu) {
			a.buildLocationDirContextMenu(m, ent, e.Location.Path, nil)
			m.Separator()
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	case sidebarLocationVolume:
		ent := provider.Entry{HostID: provider.LocalHostID, Path: e.Volume.Path, Name: e.Volume.Name, IsDir: true}
		card.PopoverMenu(func(m *ui.Menu) {
			a.buildLocationDirContextMenu(m, ent, e.Volume.Path, &e.Volume)
			m.Separator()
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	case sidebarLocationICloud:
		card.PopoverMenu(func(m *ui.Menu) {
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	case sidebarLocationAppResource:
		card.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openAppResourceInNewTab(a.activeDirPaneID)
			}
			m.Separator()
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	case sidebarLocationTrash:
		card.PopoverMenu(func(m *ui.Menu) {
			if m.Item(a.emptyTrashMenuLabel()).Danger().Disabled(!a.trashHasItems()).Chosen() {
				a.requestEmptyTrash()
			}
			m.Separator()
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	default:
		card.PopoverMenu(func(m *ui.Menu) {
			a.appendSidebarLocationPinMenuItem(m, e.ID)
		}, a.contextMenuOptions())
	}
	if card.Clicked() {
		a.openOnboardingLocation(t, e)
	}
}

func (a *App) viewOnboardingMiniCard(c *ui.Context, key, title string, onAdd func(), body func()) {
	p := a.palette
	card := ui.Column(c.Key(key)).Grow(1).MinWidth(0).Background(onboardingSurface(p)).Radius(10).Padding(10, 12, 12, 12).Gap(8)
	card.Children(func() {
		head := ui.Row(c).FillWidth().AlignItems(ui.Center)
		head.Children(func() {
			ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine().Grow(1)
			if onAdd != nil {
				btn := ui.Box(c).Size(18, 18).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("sidebar.workspaces_add"))
				if btn.Hovered() {
					btn.Background(p.BgHover)
				}
				btn.Children(func() {
					ui.Icon(c, theme.IconPlus).Size(12, 12).TextColor(p.TextMuted)
				})
				if btn.Clicked() {
					onAdd()
				}
			}
		})
		body()
	})
}

func (a *App) viewOnboardingMini(c *ui.Context, t *Tab) {
	p := a.palette
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Stretch).Margin(26, 0, 0, 0).Children(func() {
		a.viewOnboardingMiniCard(c, "onboarding:ws-card", a.t("sidebar.workspaces"), func() {
			a.openWorkspaceEditor("")
		}, func() {
			items := a.workspacesSnapshot()
			if len(items) == 0 {
				ui.Text(c, a.t("sidebar.workspaces_empty")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
				return
			}
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, ws := range items {
					wsCopy := ws
					chip := ui.Row(c).Height(24).PaddingX(7).Radius(6).Background(onboardingTile(p)).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					chip.Children(func() {
						if wsCopy.Icon != "" {
							a.viewWorkspaceIcon(c, wsCopy.Icon, 12)
						} else {
							ui.Icon(c, theme.IconFolder).Size(12, 12).TextColor(p.TextSecondary)
						}
						ui.Text(c, wsCopy.Name).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
					})
					chip.PopoverMenu(func(m *ui.Menu) {
						a.buildWorkspaceContextMenu(m, wsCopy, 0, len(items))
					}, a.contextMenuOptions())
					if chip.Clicked() {
						a.navigateWorkspace(t, wsCopy.ID, true)
					}
				}
			})
		})
		a.viewOnboardingMiniCard(c, "onboarding:tags-card", a.t("onboarding.tags"), nil, func() {
			if len(a.nativeTags) == 0 {
				ui.Text(c, "—").FontSize(11.5).TextColor(p.TextMuted).SingleLine()
				return
			}
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				for _, tag := range a.nativeTags {
					tagCopy := tag
					if tagCopy.Count <= 0 {
						continue
					}
					chip := ui.Row(c).Height(24).PaddingX(7).Radius(6).Background(onboardingTile(p)).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					chip.Children(func() {
						ui.Box(c).Size(6, 6).Radius(99).Background(finderTagColor(tagCopy.Color, tagCopy.Mixed, p)).Shrink(0)
						ui.Text(c, "#"+tagCopy.Name).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
					})
					if chip.Clicked() {
						a.navigateSidebarNativeTag(t, tagCopy)
					}
				}
			})
		})
		a.viewOnboardingMiniCard(c, "onboarding:appres-card", a.t("onboarding.app_resources"), nil, func() {
			if !a.appResourcesSectionVisible() {
				chip := ui.Row(c).Height(24).PaddingX(7).Radius(6).Background(onboardingTile(p)).Gap(5).AlignItems(ui.Center)
				chip.Children(func() {
					ui.Text(c, a.appResourceLabel()).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
					ui.Text(c, a.t("onboarding.disabled")).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
				})
				return
			}
			label := a.appResourceLabel()
			ui.Row(c).FillWidth().Wrap().Gap(6).Children(func() {
				chip := ui.Row(c).Height(24).PaddingX(7).Radius(6).Background(onboardingTile(p)).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				chip.Children(func() {
					ui.Box(c).Size(6, 6).Radius(99).Background(p.AccentSuccess).Shrink(0)
					ui.Text(c, label).FontSize(11.5).TextColor(p.TextSecondary).SingleLine()
				})
				if chip.Clicked() {
					a.navigateAppResource(t, true)
				}
				stateChip := ui.Row(c).Height(24).PaddingX(8).Radius(6).Background(onboardingTile(p)).AlignItems(ui.Center)
				stateChip.Children(func() {
					ui.Text(c, a.t("onboarding.enabled")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
				})
			})
		})
	})
}

func (a *App) viewOnboardingSearchResults(c *ui.Context, t *Tab) {
	p := a.palette
	q := strings.TrimSpace(t.OnboardingQuery)
	// Matching locations & favorites.
	favs := a.onboardingFavorites()
	var matched []onboardingFavorite
	ql := strings.ToLower(q)
	for _, f := range favs {
		if strings.Contains(strings.ToLower(f.label+" "+f.sub+" "+f.item.Path), ql) {
			matched = append(matched, f)
		}
	}
	if len(matched) > 0 {
		a.onboardingSectionHead(c, "onboarding:search-locations", a.t("sidebar.locations"), "", nil)
		for i := 0; i < len(matched); i += 3 {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				for j := 0; j < 3; j++ {
					if i+j >= len(matched) {
						ui.Box(c).Grow(1).MinWidth(0)
						continue
					}
					a.viewOnboardingFavoriteCard(c, t, matched[i+j])
				}
			})
		}
	}
	if t.OnboardingSearching && len(t.OnboardingHits) == 0 {
		box := ui.Row(c).FillWidth().Margin(26, 0, 0, 0).Height(40).AlignItems(ui.Center).Justify(ui.Center)
		box.Children(func() {
			ui.Text(c, a.t("onboarding.searching")).FontSize(12).TextColor(p.TextMuted).SingleLine()
		})
		return
	}
	var dirs, files []search.Hit
	for _, h := range t.OnboardingHits {
		if h.IsDir {
			dirs = append(dirs, h)
		} else {
			files = append(files, h)
		}
	}
	if len(dirs) == 0 && len(files) == 0 && len(matched) == 0 {
		box := ui.Row(c).FillWidth().Margin(26, 0, 0, 0).Height(48).Radius(10).Background(onboardingSurface(p)).AlignItems(ui.Center).Justify(ui.Center)
		box.Children(func() {
			ui.Text(c, a.t("onboarding.no_results")).FontSize(12).TextColor(p.TextMuted).SingleLine()
		})
		return
	}
	renderHits := func(sectionTitle string, hits []search.Hit) {
		if len(hits) == 0 {
			return
		}
		a.onboardingSectionHead(c, "onboarding:search:"+sectionTitle, sectionTitle, "", nil)
		for _, hRaw := range hits {
			h := hRaw
			row := ui.Row(c.Key(fmt.Sprintf("onboarding:hit:%s:%s", h.HostID, h.Path))).FillWidth().Height(42).PaddingX(10).Gap(10).
				Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(p.BgHover)
			}
			row.Children(func() {
				if h.IsDir {
					ui.Icon(c, theme.IconFolder).Size(16, 16).TextColor(p.IconFolderT)
				} else {
					ent := provider.Entry{HostID: h.HostID, Path: h.Path, Name: h.Name, Size: h.Size, ModTime: time.Unix(0, h.ModTime)}
					a.viewFileIcon(c, ent, 18, 64)
				}
				col := ui.Column(c).Grow(1).MinWidth(0).Gap(1)
				col.Children(func() {
					name := h.Name
					if name == "" {
						name = filepath.Base(h.Path)
					}
					ui.Text(c, name).FontSize(13).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
					path := h.DisplayPath
					if path == "" {
						path = h.Path
					}
					ui.Text(c, path).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
				})
			})
			if row.Clicked() {
				a.openOnboardingHit(t, h)
			}
		}
	}
	renderHits(a.t("onboarding.results_dirs"), dirs)
	renderHits(a.t("onboarding.results_files"), files)
}

func (a *App) onboardingLocationDropDir(e sidebarLocationEntry) (string, bool) {
	switch e.Kind {
	case sidebarLocationVolume:
		return e.Volume.Path, true
	case sidebarLocationPlatform:
		if e.Location.Kind == locations.KindTrash {
			return "", false
		}
		return e.Location.Path, true
	case sidebarLocationICloud:
		if a.icloudActive() {
			return a.icloudRootDir(), true
		}
	case sidebarLocationRemote:
		return a.hostHomeDir(e.Host.ID), true
	case sidebarLocationAppResource:
		return "", false
	}
	return "", false
}
