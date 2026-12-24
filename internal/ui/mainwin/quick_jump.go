package mainwin

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	wsdef "github.com/11ucas/sonar/internal/workspace"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

type quickJumpSection uint8

const (
	quickSectionMedia quickJumpSection = iota
	quickSectionApps
	quickSectionOther
)

const (
	quickModalWidth          float32 = 720
	quickModalMaxHeight      float32 = 560
	quickModalBodyMaxHeight  float32 = 466
	quickModalRadius         float32 = 18
	quickMediaCardWidth      float32 = 116
	quickMediaCardHeight     float32 = 108
	quickMediaThumbWidth     float32 = 104
	quickMediaThumbHeight    float32 = 68
	quickAppCardWidth        float32 = 96
	quickAppCardHeight       float32 = 96
	quickAppIconSize         float32 = 48
	quickHorizontalStepDelta float32 = 264
)

var quickHorizontalScrollAnim = ui.Animation{
	Duration: 220 * time.Millisecond,
	Ease:     ui.EaseOut,
}

// resolveSearchAppDisplayName provides localized macOS .app and Linux .desktop
// display names to the search engine's installed-app catalog.
func resolveSearchAppDisplayName(appPath, lang string) string {
	ext := strings.ToLower(filepath.Ext(strings.TrimRight(appPath, "/\\")))
	switch ext {
	case ".app":
		return resolveMacAppLocalizedName(appPath, lang)
	case ".desktop":
		data, err := readFileLimited(appPath, maxAppMetaFileBytes)
		if err != nil {
			return ""
		}
		return parseDesktopEntryName(data, lang)
	default:
		return ""
	}
}

// styleLiquidGlassModalPanel applies Sonar's Apple-native Liquid Glass shell
// with real GPU refraction, subtle clarity, dynamic specular rim highlight,
// and an automatic ReduceTransparency fallback.
func (a *App) styleLiquidGlassModalPanel(c *ui.Context, panel ui.Element, radius float32) {
	p := a.palette
	prefs := c.Preferences()
	if prefs.ReduceTransparency {
		border := p.BorderDefault
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		panel.Background(p.BgElevated).
			Border(1, border).
			Shadow(0, 14, 36, 0, ui.RGBA(0, 0, 0, 0.34))
		return
	}

	tint := ui.RGBA(248, 250, 254, 0.64)
	border := ui.RGBA(255, 255, 255, 0.56)
	shadow := ui.RGBA(15, 23, 42, 0.16)
	if p.Dark {
		tint = ui.RGBA(18, 20, 26, 0.58)
		border = ui.RGBA(255, 255, 255, 0.18)
		shadow = ui.RGBA(0, 0, 0, 0.44)
	}
	if prefs.HighContrast {
		border = p.BorderStrong
	}
	dark := p.Dark
	if a.hasVisiblePreviewWebView() {
		fill := ui.RGBA(248, 250, 254, 0.95)
		if p.Dark {
			fill = ui.RGBA(24, 26, 32, 0.94)
		}
		panel.Background(fill).
			Border(1, border).
			Shadow(0, 20, 48, 0, shadow).
			Draw(func(painter *ui.Painter, r ui.Rect) {
				paintGlassSpecularRim(painter, r, radius, dark, 0.55)
			})
		return
	}
	panel.Material(glass.Glass{
		Style:   glass.Regular,
		Clarity: 0.28,
		Tint:    tint,
	}).
		Border(1, border).
		Shadow(0, 20, 48, 0, shadow).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			paintGlassSpecularRim(painter, r, radius, dark, 0.55)
		})
}

func (a *App) quickGlassDividerColor(prefs ui.Preferences) ui.Color {
	p := a.palette
	if prefs.ReduceTransparency {
		return p.BorderSubtle
	}
	if p.Dark {
		return ui.RGBA(255, 255, 255, 0.10)
	}
	return ui.RGBA(15, 23, 42, 0.08)
}

func (a *App) quickHasAnyHits() bool {
	return len(a.quickMediaHits) > 0 || len(a.quickAppHits) > 0 || len(a.quickOtherHits) > 0
}

func (a *App) quickTotalHits() int {
	return len(a.quickMediaHits) + len(a.quickAppHits) + len(a.quickOtherHits)
}

func (a *App) resetQuickSelection() {
	a.quickSection = quickSectionMedia
	a.quickMediaSel = 0
	a.quickAppSel = 0
	a.quickOtherSel = 0
	a.quickInputEditing = false
	a.quickScrollPending = false
	a.quickMediaScroll.X = 0
	a.quickAppScroll.X = 0
	a.quickBodyScroll.Y = 0
	a.ensureQuickSelectionValid()
}

func (a *App) ensureQuickSelectionValid() {
	if len(a.quickMediaHits) > 0 {
		a.quickMediaSel = clampInt(a.quickMediaSel, 0, len(a.quickMediaHits)-1)
	} else {
		a.quickMediaSel = 0
	}
	if len(a.quickAppHits) > 0 {
		a.quickAppSel = clampInt(a.quickAppSel, 0, len(a.quickAppHits)-1)
	} else {
		a.quickAppSel = 0
	}
	if len(a.quickOtherHits) > 0 {
		a.quickOtherSel = clampInt(a.quickOtherSel, 0, len(a.quickOtherHits)-1)
	} else {
		a.quickOtherSel = 0
	}

	sectionValid := func(s quickJumpSection) bool {
		switch s {
		case quickSectionMedia:
			return len(a.quickMediaHits) > 0
		case quickSectionApps:
			return len(a.quickAppHits) > 0
		case quickSectionOther:
			return len(a.quickOtherHits) > 0
		default:
			return false
		}
	}
	if !sectionValid(a.quickSection) {
		switch {
		case len(a.quickMediaHits) > 0:
			a.quickSection = quickSectionMedia
		case len(a.quickAppHits) > 0:
			a.quickSection = quickSectionApps
		case len(a.quickOtherHits) > 0:
			a.quickSection = quickSectionOther
		default:
			a.quickSection = quickSectionOther
		}
	}
	a.syncQuickFlatSelection()
}

func (a *App) syncQuickFlatSelection() {
	switch a.quickSection {
	case quickSectionMedia:
		a.quickSelected = a.quickMediaSel
	case quickSectionApps:
		a.quickSelected = len(a.quickMediaHits) + a.quickAppSel
	case quickSectionOther:
		a.quickSelected = len(a.quickMediaHits) + len(a.quickAppHits) + a.quickOtherSel
	default:
		a.quickSelected = 0
	}
}

func (a *App) currentQuickHit() (search.Hit, quickJumpSection, bool) {
	a.ensureQuickSelectionValid()
	switch a.quickSection {
	case quickSectionMedia:
		if len(a.quickMediaHits) > 0 {
			return a.quickMediaHits[a.quickMediaSel], quickSectionMedia, true
		}
	case quickSectionApps:
		if len(a.quickAppHits) > 0 {
			return a.quickAppHits[a.quickAppSel], quickSectionApps, true
		}
	case quickSectionOther:
		if len(a.quickOtherHits) > 0 {
			return a.quickOtherHits[a.quickOtherSel], quickSectionOther, true
		}
	}
	return search.Hit{}, quickSectionOther, false
}

func (a *App) isQuickHorizontalSectionActive() bool {
	if !a.quickHasAnyHits() {
		return false
	}
	a.ensureQuickSelectionValid()
	return (a.quickSection == quickSectionMedia && len(a.quickMediaHits) > 0) ||
		(a.quickSection == quickSectionApps && len(a.quickAppHits) > 0)
}

// moveQuickSelection moves vertically across the three sections and list rows.
func (a *App) moveQuickSelection(delta int) {
	if delta == 0 {
		return
	}
	if search.ParseQuery(a.quickQuery).Mode == search.ModeCommand {
		a.moveQuickCommandSelection(delta)
		return
	}
	if !a.quickHasAnyHits() {
		return
	}
	a.quickInputEditing = false
	a.ensureQuickSelectionValid()

	if delta > 0 {
		switch a.quickSection {
		case quickSectionMedia:
			if len(a.quickAppHits) > 0 {
				a.quickSection = quickSectionApps
			} else if len(a.quickOtherHits) > 0 {
				a.quickSection = quickSectionOther
				a.quickOtherSel = 0
			}
		case quickSectionApps:
			if len(a.quickOtherHits) > 0 {
				a.quickSection = quickSectionOther
				a.quickOtherSel = 0
			}
		case quickSectionOther:
			if a.quickOtherSel < len(a.quickOtherHits)-1 {
				a.quickOtherSel++
			}
		}
	} else {
		switch a.quickSection {
		case quickSectionOther:
			if a.quickOtherSel > 0 {
				a.quickOtherSel--
			} else if len(a.quickAppHits) > 0 {
				a.quickSection = quickSectionApps
			} else if len(a.quickMediaHits) > 0 {
				a.quickSection = quickSectionMedia
			}
		case quickSectionApps:
			if len(a.quickMediaHits) > 0 {
				a.quickSection = quickSectionMedia
			}
		case quickSectionMedia:
			// Already at the top section.
		}
	}
	a.ensureQuickSelectionValid()
	a.quickScrollPending = true
}

// moveQuickHorizontal steps left or right within the active horizontal Grid row.
func (a *App) moveQuickHorizontal(delta int) bool {
	if !a.isQuickHorizontalSectionActive() || delta == 0 {
		return false
	}
	switch a.quickSection {
	case quickSectionMedia:
		next := clampInt(a.quickMediaSel+delta, 0, len(a.quickMediaHits)-1)
		if next != a.quickMediaSel {
			a.quickMediaSel = next
			a.quickScrollPending = true
		}
		a.syncQuickFlatSelection()
		return true
	case quickSectionApps:
		next := clampInt(a.quickAppSel+delta, 0, len(a.quickAppHits)-1)
		if next != a.quickAppSel {
			a.quickAppSel = next
			a.quickScrollPending = true
		}
		a.syncQuickFlatSelection()
		return true
	default:
		return false
	}
}

func (a *App) selectQuickItem(sec quickJumpSection, idx int) {
	a.quickSection = sec
	switch sec {
	case quickSectionMedia:
		a.quickMediaSel = idx
	case quickSectionApps:
		a.quickAppSel = idx
	case quickSectionOther:
		a.quickOtherSel = idx
	}
	a.ensureQuickSelectionValid()
}

func (a *App) removeQuickHit(host provider.HostID, hitPath string) {
	match := func(c search.Hit) bool {
		return c.HostID == host && c.Path == hitPath
	}
	a.quickMediaHits = removeMatchingHits(a.quickMediaHits, match)
	a.quickAppHits = removeMatchingHits(a.quickAppHits, match)
	a.quickOtherHits = removeMatchingHits(a.quickOtherHits, match)
	a.rebuildQuickCombinedHits()
	a.ensureQuickSelectionValid()
}

func removeMatchingHits(in []search.Hit, pred func(search.Hit) bool) []search.Hit {
	out := in[:0]
	for _, h := range in {
		if !pred(h) {
			out = append(out, h)
		}
	}
	return out
}

func (a *App) rebuildQuickCombinedHits() {
	total := len(a.quickMediaHits) + len(a.quickAppHits) + len(a.quickOtherHits)
	if total == 0 {
		a.quickHits = nil
		return
	}
	combined := make([]search.Hit, 0, total)
	combined = append(combined, a.quickMediaHits...)
	combined = append(combined, a.quickAppHits...)
	combined = append(combined, a.quickOtherHits...)
	a.quickHits = combined
}

func (a *App) applyCategorizedQuickHits(media, apps, others []search.Hit) {
	a.quickMediaHits = media
	a.quickAppHits = apps
	a.quickOtherHits = others
	a.rebuildQuickCombinedHits()
	a.ensureQuickSelectionValid()
}

func (a *App) quickHitDisplayName(hit search.Hit) string {
	if hit.DisplayName != "" {
		return hit.DisplayName
	}
	name := hit.Name
	if name == "" {
		name = filepath.Base(hit.Path)
	}
	ent := provider.Entry{
		HostID: hit.HostID,
		Path:   hit.Path,
		Name:   name,
		IsDir:  hit.IsDir,
	}
	if hit.ModTime != 0 {
		ent.ModTime = time.Unix(0, hit.ModTime)
	}
	if disp := a.entryDisplayName(ent); disp != "" {
		return disp
	}
	return name
}

func (a *App) isQuickAppHit(hit search.Hit) bool {
	if hit.Category == search.CategoryApp {
		return true
	}
	cat, _ := search.ClassifyHit(hit, a.effectivePlatform())
	return cat == search.CategoryApp
}

func (a *App) isQuickMediaHit(hit search.Hit) bool {
	if hit.Category == search.CategoryMedia {
		return true
	}
	cat, _ := search.ClassifyHit(hit, a.effectivePlatform())
	return cat == search.CategoryMedia
}

func (a *App) revealQuickHitInSonar(hit search.Hit, openPreview bool) {
	a.withCurrentQuickHit(hit, func(ent provider.Entry) {
		targetDir, selectPath := hit.Path, ""
		isApp := a.isQuickAppHit(hit)
		if !ent.IsDir || isApp {
			targetDir = dirPathForHost(hit.HostID, hit.Path)
			selectPath = hit.Path
		}
		if !ent.IsDir && !isApp {
			a.recordExplicitFileOpen(ent)
		}
		tab := a.curTab()
		if tab != nil && tab.workspaceView() {
			if rm, ok := a.workspaceMemberForHit(tab, hit.HostID, hit.Path); ok {
				root := rm.Entry.Path
				if !rm.Entry.IsDir {
					root = dirPathForHost(hit.HostID, root)
				}
				a.setWorkspaceMemberContext(tab, tab.WorkspaceID, tab.WorkspaceName, root, hit.HostID)
				tab.WorkspaceCtxLabel = wsdef.DisplayNameOf(rm.Member)
			}
		}
		a.navigateTo(tab, hit.HostID, targetDir, selectPath)
		if openPreview && tab != nil {
			a.setTabPreviewOpen(tab, true)
		}
		a.eng.Search.RecordVisitAsync(hit.HostID, hit.Path)
	})
}

func (a *App) launchQuickAppHit(hit search.Hit) {
	a.withCurrentQuickHit(hit, func(ent provider.Entry) {
		a.openLocalEntryWithOS(ent)
		a.eng.Search.RecordVisitAsync(hit.HostID, hit.Path)
	})
}

func (a *App) syncQuickBucketsIfUnpartitioned() {
	if len(a.quickHits) > 0 && len(a.quickMediaHits) == 0 && len(a.quickAppHits) == 0 && len(a.quickOtherHits) == 0 {
		media, apps, others := search.PartitionCategorized(
			nil, nil, a.quickHits, a.effectivePlatform(),
			search.DefaultMediaLimit, search.DefaultAppLimit, search.DefaultOtherLimit,
		)
		a.quickMediaHits = media
		a.quickAppHits = apps
		a.quickOtherHits = others
		a.ensureQuickSelectionValid()
	}
}

func (a *App) viewQuickJumpModal(c *ui.Context) {
	a.syncQuickBucketsIfUnpartitioned()
	p := a.palette
	prefs := c.Preferences()
	pq := search.ParseQuery(a.quickQuery)
	isCommandMode := pq.Mode == search.ModeCommand
	divider := a.quickGlassDividerColor(prefs)

	ui.Column(c).Width(quickModalWidth).MaxHeight(quickModalMaxHeight).Children(func() {
		var submitted bool
		var pendingAction func()

		// 1. Top Search Input + Scope Toggle + Liquid Glass Mode Pills
		quickField := ui.Row(c.Key("quick:header")).FillWidth().Height(54).PaddingX(16).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(divider)
		quickField.Children(func() {
			ui.Icon(c, theme.IconSearch).Size(16, 16).TextColor(p.TextSecondary)
			inp := a.styledTextInput(c, &a.quickQuery).
				FontSize(14).
				Placeholder(a.t("quick.placeholder")).
				AutoFocus().
				OnTextKey(func(k ui.TextKey) bool {
					switch {
					case k.Mods == ui.Ctrl && k.Key == ui.KeyN:
						a.moveQuickSelection(1)
						return true
					case k.Mods == ui.Ctrl && k.Key == ui.KeyP:
						a.moveQuickSelection(-1)
						return true
					case k.Mods == 0 && k.Key == ui.KeyLeft:
						if !a.quickInputEditing && a.isQuickHorizontalSectionActive() {
							return a.moveQuickHorizontal(-1)
						}
					case k.Mods == 0 && k.Key == ui.KeyRight:
						if !a.quickInputEditing && a.isQuickHorizontalSectionActive() {
							return a.moveQuickHorizontal(1)
						}
					case k.Mods == 0 && k.Key == ui.KeyTab:
						if _, ok := a.quickWorkspaceTarget(); ok {
							a.toggleQuickWorkspaceScope()
							return true
						}
						if _, ok := a.quickDirectoryTarget(); ok {
							a.toggleQuickScope()
							return true
						}
					}
					return false
				})
			if inp.Clicked() {
				a.quickInputEditing = true
			}
			if a.quickQuery != a.quickPendingQ {
				a.quickInputEditing = false
				a.quickCommandSel = 0
				a.scheduleQuickSearch()
			}
			a.quickScopeTab(c)
			submitted = inp.Submitted()
			ui.Row(c.Key("quick:mode-pills")).AlignItems(ui.Center).Gap(5).Shrink(0).Children(func() {
				a.modePill(c, a.t("quick.pill_dirs"), pq.Mode == search.ModeDirsOnly, "/")
				a.modePill(c, a.t("quick.pill_tag"), pq.Mode == search.ModeTag, "#")
				a.modePill(c, a.t("quick.pill_text"), pq.Mode == search.ModeContent, "?")
				a.modePill(c, a.t("quick.pill_host"), pq.Mode == search.ModeHost, "@")
				a.modePill(c, a.t("quick.pill_command"), isCommandMode, "$")
			})
		})

		// Register all Quick-Jump shortcuts unconditionally inside the modal scope
		// so every key stays registered across frames without short-circuiting.
		toggleClose := a.shortcut(c, shortcut.ActionQuickJump)
		moveDown := c.Shortcut(0, ui.KeyDown)
		moveDownCtrl := c.Shortcut(ui.Ctrl, ui.KeyN)
		moveUp := c.Shortcut(0, ui.KeyUp)
		moveUpCtrl := c.Shortcut(ui.Ctrl, ui.KeyP)
		moveLeft := c.Shortcut(0, ui.KeyLeft)
		moveRight := c.Shortcut(0, ui.KeyRight)
		enterKey := c.Shortcut(0, ui.KeyEnter)
		cmdEnter := c.Shortcut(ui.Cmd, ui.KeyEnter)
		altEnter := c.Shortcut(ui.Alt, ui.KeyEnter)

		var keyAction func()
		switch {
		case toggleClose:
			keyAction = func() { a.closeQuickJump() }
		case (submitted || enterKey) && isCommandMode:
			keyAction = a.quickCommandSubmit
		case (submitted || enterKey) && a.quickSearchTimer != nil:
			keyAction = a.runQuickSearch
		case moveDown || moveDownCtrl:
			a.moveQuickSelection(1)
		case moveUp || moveUpCtrl:
			a.moveQuickSelection(-1)
		case moveLeft && !a.quickInputEditing && a.isQuickHorizontalSectionActive():
			a.moveQuickHorizontal(-1)
		case moveRight && !a.quickInputEditing && a.isQuickHorizontalSectionActive():
			a.moveQuickHorizontal(1)
		}

		if keyAction == nil && !isCommandMode && a.quickQuery == a.quickResultsQ && a.quickHasAnyHits() {
			if hit, sec, ok := a.currentQuickHit(); ok {
				switch {
				case submitted || enterKey:
					keyAction = func() { a.activateQuickHit(hit) }
				case cmdEnter:
					if sec == quickSectionApps || a.isQuickAppHit(hit) {
						keyAction = func() { a.revealQuickHitInSonar(hit, false) }
					} else if hit.HostID == provider.LocalHostID {
						keyAction = func() { a.withCurrentQuickHit(hit, a.openLocalEntryWithOS) }
					}
				case altEnter && hit.HostID == provider.LocalHostID:
					keyAction = func() {
						a.withCurrentQuickHit(hit, func(entry provider.Entry) { a.openInTerminal(entry.Path, entry.IsDir) })
					}
				}
			}
		}

		// 2. Scope & Hit Count Subheader
		if isCommandMode {
			a.viewQuickCommandStatus(c)
		} else {
			ui.Row(c.Key("quick:status-bar")).FillWidth().Padding(8, 16, 4, 16).AlignItems(ui.Center).Gap(8).Children(func() {
				if a.quickWorkspaceID != "" {
					name := a.quickWorkspaceID
					if ws, ok := a.workspaceByID(a.quickWorkspaceID); ok {
						name = ws.Name
					}
					ui.Text(c, a.tf("quick.workspace_scope", name)).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
				} else if a.quickScanDir != "" {
					ui.Text(c, a.tf("quick.scan_scope", a.quickScanDir)).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
				} else if pq.Mode == search.ModeTag {
					ui.Text(c, a.t("quick.known_scope")).FontSize(11).TextColor(p.TextMuted).SingleLine().Grow(1)
				} else {
					ui.Spacer(c)
				}
				ui.Text(c, a.tf("quick.hits", a.quickTotalHits())).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).Shrink(0)
			})
		}

		// 3. Structured 3-Section Body:
		//    Row 1: Photos & Videos (horizontal single-row Grid)
		//    Row 2: Applications (horizontal single-row Grid)
		//    Section 3: Files & Folders (vertical list excluding media & apps)
		if isCommandMode {
			a.viewQuickCommandBody(c, &pendingAction)
		} else if !a.quickHasAnyHits() {
			label := a.t("quick.empty")
			switch {
			case a.quickSearching:
				label = a.t("quick.searching")
			case a.quickStatus == search.Unavailable:
				if pq.Mode == search.ModeContent && a.quickScanDir == "" && a.eng != nil && a.eng.Search != nil && a.eng.Search.HasPathIndex() {
					label = a.t("quick.content_needs_tab")
				} else {
					label = a.t("quick.unavailable")
				}
			case a.quickStatus == search.Canceled:
				label = a.t("quick.canceled")
			}
			ui.Box(c.Key("quick:empty-box")).FillWidth().Padding(28, 16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			scrollThisFrame := a.quickScrollPending
			a.quickScrollPending = false

			ui.Scroll(c.Key("quick:body-scroll")).
				TrackScroll(&a.quickBodyScroll).
				FillWidth().
				MaxHeight(quickModalBodyMaxHeight).
				Children(func() {
					ui.Column(c.Key("quick:body-col")).FillWidth().Padding(2, 0, 10, 0).Gap(8).Children(func() {
						if len(a.quickMediaHits) > 0 {
							a.viewQuickMediaSection(c, scrollThisFrame, &pendingAction)
						}
						if len(a.quickAppHits) > 0 {
							a.viewQuickAppsSection(c, scrollThisFrame, &pendingAction)
						}
						if len(a.quickOtherHits) > 0 {
							a.viewQuickOtherSection(c, scrollThisFrame, &pendingAction)
						}
					})
				})
		}

		// 4. Dynamic Liquid Glass Footer Shortcut Hints
		a.viewQuickFooter(c, divider)

		if keyAction != nil {
			keyAction()
		} else if pendingAction != nil {
			pendingAction()
		}
	})
}

func (a *App) viewQuickSectionHeader(c *ui.Context, key string, icon *ui.SVG, title string, count int) {
	p := a.palette
	prefs := c.Preferences()
	ui.Row(c.Key(key)).FillWidth().Padding(4, 16, 2, 16).AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Icon(c, icon).Size(12.5, 12.5).TextColor(p.TextMuted)
		ui.Text(c, title).FontSize(11).FontWeight(600).TextColor(p.TextMuted).SingleLine()
		pillBg := ui.RGBA(15, 23, 42, 0.06)
		if p.Dark {
			pillBg = ui.RGBA(255, 255, 255, 0.08)
		}
		if prefs.ReduceTransparency {
			pillBg = p.BgKbd
		}
		ui.Box(c).Padding(1, 6).Radius(99).Background(pillBg).Children(func() {
			ui.Text(c, fmt.Sprintf("%d", count)).FontSize(10).FontWeight(600).TextColor(p.TextMuted).SingleLine()
		})
	})
}

func (a *App) viewQuickMediaSection(c *ui.Context, scrollIntoView bool, pendingAction *func()) {
	a.viewQuickSectionHeader(c, "quick:hdr-media", theme.IconImage, a.t("quick.section_media"), len(a.quickMediaHits))
	a.viewQuickHorizontalRow(c, "quick:media-row", &a.quickMediaScroll, quickMediaCardHeight+6, func() {
		syncLoad := a.win == nil
		for i, hit := range a.quickMediaHits {
			idx := i
			h := hit
			selected := a.quickSection == quickSectionMedia && a.quickMediaSel == idx
			a.viewQuickMediaCard(c, h, idx, selected, scrollIntoView, syncLoad, pendingAction)
		}
	})
}

func (a *App) viewQuickAppsSection(c *ui.Context, scrollIntoView bool, pendingAction *func()) {
	a.viewQuickSectionHeader(c, "quick:hdr-apps", theme.IconApps, a.t("quick.section_apps"), len(a.quickAppHits))
	a.viewQuickHorizontalRow(c, "quick:apps-row", &a.quickAppScroll, quickAppCardHeight+6, func() {
		syncLoad := a.win == nil
		for i, hit := range a.quickAppHits {
			idx := i
			h := hit
			selected := a.quickSection == quickSectionApps && a.quickAppSel == idx
			a.viewQuickAppCard(c, h, idx, selected, scrollIntoView, syncLoad, pendingAction)
		}
	})
}

func (a *App) viewQuickHorizontalRow(c *ui.Context, key string, state *ui.ScrollState, rowHeight float32, content func()) {
	p := a.palette
	prefs := c.Preferences()
	wrap := ui.Box(c.Key(key + ":wrap")).FillWidth().Height(rowHeight)
	wrapHovered := wrap.Hovered()

	canScrollLeft := state.X > 2
	canScrollRight := state.MaxX > 2 && state.X < state.MaxX-2

	wrap.Children(func() {
		ui.ScrollHorizontal(c.Key(key + ":scroll")).
			TrackScroll(state).
			Scrollbars(false).
			Fill().
			Children(func() {
				ui.Row(c.Key(key+":items")).
					Height(rowHeight).
					Padding(2, 16, 4, 16).
					Gap(10).
					AlignItems(ui.Center).
					Children(content)
			})

		// Subtle horizontal edge fade indicators when content overflows.
		fadeCol := ui.RGBA(246, 248, 252, 0.80)
		if p.Dark {
			fadeCol = ui.RGBA(18, 20, 26, 0.78)
		}
		if prefs.ReduceTransparency {
			fadeCol = p.BgElevated
		}
		if canScrollLeft {
			fadeColL := fadeCol
			ui.Box(c.Key(key + ":fade-left")).
				Absolute().Left(0).Top(0).Bottom(0).Width(26).
				PassThrough().
				Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.FillGradient(r, ui.LinearGradient{
						From:  fadeColL,
						To:    transparentOf(fadeColL),
						Angle: 90,
					}, 0)
				})
		}
		if canScrollRight {
			fadeColR := fadeCol
			ui.Box(c.Key(key + ":fade-right")).
				Absolute().Right(0).Top(0).Bottom(0).Width(26).
				PassThrough().
				Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.FillGradient(r, ui.LinearGradient{
						From:  transparentOf(fadeColR),
						To:    fadeColR,
						Angle: 90,
					}, 0)
				})
		}

		// Hover Liquid Glass left/right scroll micro-buttons for mouse users.
		if wrapHovered && canScrollLeft {
			if a.quickGlassScrollButton(c, key+":btn-left", theme.IconChevronLeft, a.t("quick.scroll_left"), true).Clicked() {
				target := max(float32(0), state.X-quickHorizontalStepDelta)
				state.ScrollTo(target, 0, quickHorizontalScrollAnim)
			}
		}
		if wrapHovered && canScrollRight {
			if a.quickGlassScrollButton(c, key+":btn-right", theme.IconChevronRight, a.t("quick.scroll_right"), false).Clicked() {
				target := min(state.MaxX, state.X+quickHorizontalStepDelta)
				state.ScrollTo(target, 0, quickHorizontalScrollAnim)
			}
		}
	})
}

func (a *App) quickGlassScrollButton(c *ui.Context, key string, icon *ui.SVG, label string, leftSide bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(key)).
		Absolute().Top(0).Bottom(0).
		Size(26, 26).Radius(99).
		AlignSelf(ui.Center).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).
		KeepFocus().
		Label(label).
		Role(ui.RoleButton)
	if leftSide {
		b.Left(8)
	} else {
		b.Right(8)
	}
	state := topbarControlElevatedState(b.Hovered())
	style := topbarControlStyleFor(p, prefs, state)
	b = a.styleTopbarGlassSurface(c, b, style.surface, topbarControlGlassMaterialFor(p, state, true), true)
	if !prefs.ReduceTransparency {
		dark := p.Dark
		b.Draw(func(painter *ui.Painter, r ui.Rect) {
			paintGlassSpecularRim(painter, r, r.H/2, dark, 0.9)
		})
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(p.TextPrimary)
	})
}

func topbarControlElevatedState(hovered bool) topbarControlState {
	if hovered {
		return topbarControlHover
	}
	return topbarControlNeutralActive
}

func (a *App) styleQuickGlassCard(c *ui.Context, card ui.Element, radius float32, selected bool) {
	p := a.palette
	prefs := c.Preferences()
	hovered := card.Hovered()

	if prefs.ReduceTransparency {
		bg := p.BgInput
		border := p.BorderSubtle
		if selected {
			bg = p.BgActive
			border = p.BorderStrong
		} else if hovered {
			bg = p.BgHover
			border = p.BorderDefault
		}
		if prefs.HighContrast && (selected || hovered) {
			border = p.BorderStrong
		}
		card.Background(bg).Border(1, border)
		return
	}

	var mat glass.Glass
	var border ui.Color
	var rimIntensity float32
	switch {
	case selected:
		tint := ui.RGBA(255, 255, 255, 0.72)
		border = p.TechBlue.Alpha(0.70)
		shadow := ui.RGBA(15, 23, 42, 0.14)
		if p.Dark {
			tint = ui.RGBA(76, 123, 240, 0.22)
			border = ui.RGBA(147, 197, 253, 0.52)
			shadow = ui.RGBA(0, 0, 0, 0.34)
		}
		mat = glass.Glass{Style: glass.Regular, Tint: tint, Interactive: true}
		card.Shadow(0, 4, 14, 0, shadow)
		rimIntensity = 1.0
	case hovered:
		mat = liquidGlassMaterialFor(p, glassControlHover, true)
		border = ui.RGBA(15, 23, 42, 0.14)
		if p.Dark {
			border = ui.RGBA(255, 255, 255, 0.20)
		}
		rimIntensity = 0.72
	default:
		mat = liquidGlassMaterialFor(p, glassControlNeutral, true)
		border = ui.RGBA(15, 23, 42, 0.08)
		if p.Dark {
			border = ui.RGBA(255, 255, 255, 0.10)
		}
		rimIntensity = 0.40
	}
	if prefs.HighContrast {
		border = p.BorderStrong
	}
	dark := p.Dark
	card.Material(mat).
		Border(1, border).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			paintGlassSpecularRim(painter, r, radius, dark, rimIntensity)
		})
}

func (a *App) viewQuickMediaCard(c *ui.Context, hit search.Hit, idx int, selected, scrollIntoView, syncLoad bool, pendingAction *func()) {
	p := a.palette
	name := hit.Name
	if name == "" {
		name = filepath.Base(hit.Path)
	}
	isVideo := hit.MediaKind == search.MediaVideo || search.ClassifyMediaKind(name, hit.IsDir) == search.MediaVideo

	card := ui.Column(c.Key(fmt.Sprintf("quick:media:%d:%s", idx, hit.Path))).
		Size(quickMediaCardWidth, quickMediaCardHeight).
		Shrink(0).
		Padding(6, 6, 5, 6).
		Gap(5).
		Radius(12).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		KeepFocus().
		Label(name)
	a.styleQuickGlassCard(c, card, 12, selected)
	a.glassTooltip(c, card, hit.DisplayPath)
	a.attachQuickHitContextMenu(c, card, hit, quickSectionMedia, pendingAction)
	if selected && scrollIntoView {
		card.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest, Inline: ui.ScrollNearest})
	}

	card.Children(func() {
		thumbBg := ui.RGBA(15, 23, 42, 0.06)
		if p.Dark {
			thumbBg = ui.RGBA(0, 0, 0, 0.26)
		}
		frame := ui.Box(c.Key("thumb")).
			Size(quickMediaThumbWidth, quickMediaThumbHeight).
			Radius(8).
			Background(thumbBg).
			AlignItems(ui.Center).
			Justify(ui.Center).
			Clip()
		frame.Children(func() {
			renderedThumb := false
			if hit.HostID == provider.LocalHostID && hit.Path != "" {
				if isVideo {
					if asset := a.thumbs.GetVideoThumb(hit.Path, hit.ModTime, 320, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Size(quickMediaThumbWidth, quickMediaThumbHeight).Fit(ui.Cover)
						renderedThumb = true
					}
				} else if IsRasterImageExt(filepath.Ext(name)) {
					if asset := a.thumbs.Get(hit.Path, hit.ModTime, 320, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Size(quickMediaThumbWidth, quickMediaThumbHeight).Fit(ui.Cover)
						renderedThumb = true
					}
				}
			}
			if !renderedThumb {
				svg := theme.FileImage
				if isVideo {
					svg = theme.FileVideo
				}
				ui.Image(c, svg).Size(32, 32)
			}
			if isVideo {
				// Translucent dark-glass play badge in bottom-right corner.
				ui.Box(c.Key("play-badge")).
					Absolute().Right(5).Bottom(5).
					Size(20, 20).Radius(99).
					Background(ui.RGBA(14, 16, 22, 0.72)).
					Border(1, ui.RGBA(255, 255, 255, 0.34)).
					AlignItems(ui.Center).Justify(ui.Center).
					PassThrough().
					Children(func() {
						ui.Icon(c, theme.IconPlay).Size(9, 9).TextColor(ui.Hex("#FFFFFF"))
					})
			}
		})

		lblColor := p.TextPrimary
		if !selected && !card.Hovered() {
			lblColor = p.TextSecondary
		}
		ui.Text(c, name).
			FontSize(11.5).FontWeight(500).
			TextColor(lblColor).
			TextAlign(ui.Center).
			SingleLine().TruncateMiddle().
			FillWidth()
	})

	if card.Clicked() {
		a.selectQuickItem(quickSectionMedia, idx)
		h := hit
		*pendingAction = func() { a.activateQuickHit(h) }
	}
}

func (a *App) viewQuickAppCard(c *ui.Context, hit search.Hit, idx int, selected, scrollIntoView, syncLoad bool, pendingAction *func()) {
	p := a.palette
	dispName := a.quickHitDisplayName(hit)

	card := ui.Column(c.Key(fmt.Sprintf("quick:app:%d:%s", idx, hit.Path))).
		Size(quickAppCardWidth, quickAppCardHeight).
		Shrink(0).
		Padding(8, 6, 6, 6).
		Gap(6).
		Radius(14).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		KeepFocus().
		Label(dispName)
	a.styleQuickGlassCard(c, card, 14, selected)
	a.glassTooltip(c, card, hit.DisplayPath)
	a.attachQuickHitContextMenu(c, card, hit, quickSectionApps, pendingAction)
	if selected && scrollIntoView {
		card.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest, Inline: ui.ScrollNearest})
	}

	card.Children(func() {
		ui.Box(c.Key("icon-slot")).
			Size(quickAppIconSize, quickAppIconSize).
			AlignItems(ui.Center).Justify(ui.Center).
			Children(func() {
				ent := provider.Entry{
					HostID: hit.HostID,
					Path:   hit.Path,
					Name:   hit.Name,
					IsDir:  hit.IsDir,
				}
				if hit.ModTime != 0 {
					ent.ModTime = time.Unix(0, hit.ModTime)
				}
				if a.usesNativeFileIcon(ent) {
					if asset := a.thumbs.GetFileIcon(ent.Path, hit.ModTime, 128, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Size(quickAppIconSize, quickAppIconSize).Fit(ui.Contain)
						return
					}
				}
				if a.usesRemoteAppIcon(ent) {
					if asset := a.thumbs.GetRemoteFileIcon(ent.HostID, ent.Path, hit.ModTime, 128, syncLoad); asset != nil && asset.Bitmap != nil {
						ui.Image(c, asset.Bitmap).Size(quickAppIconSize, quickAppIconSize).Fit(ui.Contain)
						return
					}
				}
				ui.Image(c, theme.FileApp).Size(42, 42)
			})

		lblColor := p.TextPrimary
		if !selected && !card.Hovered() {
			lblColor = p.TextSecondary
		}
		ui.Text(c, dispName).
			FontSize(11.5).FontWeight(500).
			TextColor(lblColor).
			TextAlign(ui.Center).
			SingleLine().
			FillWidth()
	})

	if card.Clicked() {
		a.selectQuickItem(quickSectionApps, idx)
		h := hit
		*pendingAction = func() { a.activateQuickHit(h) }
	}
}

func (a *App) viewQuickOtherSection(c *ui.Context, scrollIntoView bool, pendingAction *func()) {
	p := a.palette
	prefs := c.Preferences()
	a.viewQuickSectionHeader(c, "quick:hdr-other", theme.IconFile, a.t("quick.section_other"), len(a.quickOtherHits))

	ui.Column(c.Key("quick:other-list")).FillWidth().Padding(2, 10, 2, 10).Gap(2).Children(func() {
		for i, hit := range a.quickOtherHits {
			idx := i
			h := hit
			sel := a.quickSection == quickSectionOther && a.quickOtherSel == idx
			row := ui.Row(c.Key(fmt.Sprintf("quick:other:%d:%s", idx, h.Path))).
				FillWidth().Height(38).PaddingX(10).Gap(8).
				AlignItems(ui.Center).Radius(9).
				Cursor(ui.CursorPointer).KeepFocus()
			hovered := row.Hovered()

			if prefs.ReduceTransparency {
				if sel {
					row.Background(p.BgActive).Border(1, p.BorderStrong)
				} else if hovered {
					row.Background(p.BgHover).Border(1, ui.Transparent)
				} else {
					row.Border(1, ui.Transparent)
				}
			} else {
				if sel {
					border := ui.RGBA(15, 23, 42, 0.14)
					if p.Dark {
						border = ui.RGBA(255, 255, 255, 0.18)
					}
					dark := p.Dark
					row.Background(popupSelectedBackground(p)).
						Border(1, border).
						Draw(func(painter *ui.Painter, r ui.Rect) {
							paintGlassSpecularRim(painter, r, 9, dark, 0.55)
						})
				} else if hovered {
					row.Background(popupHoverBackground(p)).Border(1, ui.Transparent)
				} else {
					row.Border(1, ui.Transparent)
				}
			}

			a.glassTooltip(c, row, h.DisplayPath)
			a.attachQuickHitContextMenu(c, row, h, quickSectionOther, pendingAction)
			if sel && scrollIntoView {
				row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollNearest, Inline: ui.ScrollNearest})
			}

			row.Children(func() {
				ent := provider.Entry{
					HostID: h.HostID,
					Path:   h.Path,
					Name:   h.Name,
					IsDir:  h.IsDir,
				}
				if ent.Name == "" {
					ent.Name = filepath.Base(h.Path)
				}
				if h.ModTime != 0 {
					ent.ModTime = time.Unix(0, h.ModTime)
				}
				a.viewFileIcon(c, ent, 16, 64)
				spans := buildMatchSpans(h.DisplayPath, h.MatchIndices, p)
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					ui.RichText(c, spans...).FontSize(13).SingleLine().TruncateStart()
					if h.Line > 0 {
						ui.Text(c, a.tf("quick.line", h.Line, h.Snippet)).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
					}
				})
				tagName, _, tagColor, native := a.entryNativeTagDisplay(provider.Entry{
					HostID:     h.HostID,
					NativeTags: h.NativeTags,
				})
				if tagName != "" {
					tagBorder := p.BorderDefault
					if !prefs.ReduceTransparency {
						tagBorder = popupGlassBorder(p)
					}
					ui.Box(c).Padding(1, 6).Radius(5).Border(1, tagBorder).Shrink(0).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
							if native {
								ui.Box(c).Size(6, 6).Radius(99).Background(finderTagColor(tagColor, false, p))
							}
							ui.Text(c, "#"+tagName).FontSize(10.5).TextColor(p.TextSecondary)
						})
					})
				}
				hostBg := p.BgKbd
				if !prefs.ReduceTransparency {
					if p.Dark {
						hostBg = ui.RGBA(255, 255, 255, 0.08)
					} else {
						hostBg = ui.RGBA(15, 23, 42, 0.06)
					}
				}
				ui.Box(c).Padding(1, 6).Radius(5).Background(hostBg).Shrink(0).Children(func() {
					ui.Text(c, "@"+string(h.HostID)).FontSize(10.5).TextColor(p.TextMuted)
				})
			})

			if row.Clicked() {
				a.selectQuickItem(quickSectionOther, idx)
				clickedHit := h
				*pendingAction = func() { a.activateQuickHit(clickedHit) }
			}
		}
	})
}

func (a *App) attachQuickHitContextMenu(c *ui.Context, el ui.Element, hit search.Hit, sec quickJumpSection, pendingAction *func()) {
	h := hit
	el.PopoverMenu(func(m *ui.Menu) {
		switch sec {
		case quickSectionApps:
			if m.Item(a.t("quick.menu_launch")).Chosen() {
				*pendingAction = func() { a.launchQuickAppHit(h) }
			}
			if m.Item(a.t("quick.menu_reveal")).Chosen() {
				*pendingAction = func() { a.revealQuickHitInSonar(h, false) }
			}
		case quickSectionMedia:
			if m.Item(a.t("quick.hint_preview")).Chosen() {
				*pendingAction = func() { a.revealQuickHitInSonar(h, true) }
			}
			if h.HostID == provider.LocalHostID {
				if m.Item(a.t("quick.menu_open")).Chosen() {
					*pendingAction = func() { a.withCurrentQuickHit(h, a.openLocalEntryWithOS) }
				}
			}
		default:
			if m.Item(a.t("quick.hint_jump")).Chosen() {
				*pendingAction = func() { a.revealQuickHitInSonar(h, false) }
			}
			if h.HostID == provider.LocalHostID {
				if m.Item(a.t("quick.menu_open")).Chosen() {
					*pendingAction = func() { a.withCurrentQuickHit(h, a.openLocalEntryWithOS) }
				}
			}
		}
		m.Separator()
		if m.Item(a.t("quick.menu_copy_path")).Chosen() {
			c.WriteClipboard(h.Path)
			a.statusNote = a.t("note.copied_path")
		}
	}, a.contextMenuOptions())
}

func (a *App) viewQuickFooter(c *ui.Context, divider ui.Color) {
	p := a.palette
	prefs := c.Preferences()
	if search.ParseQuery(a.quickQuery).Mode == search.ModeCommand {
		footerBg := ui.RGBA(255, 255, 255, 0.22)
		if p.Dark {
			footerBg = ui.RGBA(0, 0, 0, 0.16)
		}
		if prefs.ReduceTransparency {
			footerBg = p.BgSidebar
		}
		ui.Row(c.Key("quick:footer")).FillWidth().Height(36).PaddingX(16).AlignItems(ui.Center).Gap(14).
			Background(footerBg).BorderWidth(1, 0, 0, 0).BorderColor(divider).Children(func() {
			if _, _, ok, _ := a.quickCommandScope(); ok {
				a.quickGlassKbdHint(c, "↑↓", a.t("quick.hint_nav"))
				a.quickGlassKbdHint(c, "↵", a.t("quick.hint_run"))
			}
			ui.Spacer(c)
			a.quickGlassKbdHint(c, "Esc", a.t("quick.hint_close"))
		})
		return
	}
	footerBg := ui.RGBA(255, 255, 255, 0.22)
	if p.Dark {
		footerBg = ui.RGBA(0, 0, 0, 0.16)
	}
	if prefs.ReduceTransparency {
		footerBg = p.BgSidebar
	}

	ui.Row(c.Key("quick:footer")).FillWidth().Height(36).PaddingX(16).AlignItems(ui.Center).Gap(14).
		Background(footerBg).BorderWidth(1, 0, 0, 0).BorderColor(divider).Children(func() {
		_, sec, hasHit := a.currentQuickHit()
		switch {
		case hasHit && sec == quickSectionApps:
			a.quickGlassKbdHint(c, "↑↓←→", a.t("quick.hint_nav_2d"))
			a.quickGlassKbdHint(c, "↵", a.t("quick.hint_launch"))
			a.quickGlassKbdHint(c, "⌘↵", a.t("quick.hint_reveal"))
		case hasHit && sec == quickSectionMedia:
			a.quickGlassKbdHint(c, "↑↓←→", a.t("quick.hint_nav_2d"))
			a.quickGlassKbdHint(c, "↵", a.t("quick.hint_preview"))
			a.quickGlassKbdHint(c, "⌘↵", a.t("quick.hint_open_os"))
		default:
			a.quickGlassKbdHint(c, "↑↓", a.t("quick.hint_nav"))
			a.quickGlassKbdHint(c, "↵", a.t("quick.hint_jump"))
			a.quickGlassKbdHint(c, "⌘↵", a.t("quick.hint_open"))
			a.quickGlassKbdHint(c, "⌥↵", a.t("quick.hint_term"))
		}
		ui.Spacer(c)
		a.quickGlassKbdHint(c, "Esc", a.t("quick.hint_close"))
	})
}

func (a *App) quickGlassKbdHint(c *ui.Context, key, label string) {
	p := a.palette
	prefs := c.Preferences()
	bg := p.BgKbd
	border := ui.Transparent
	if !prefs.ReduceTransparency {
		if p.Dark {
			bg = ui.RGBA(255, 255, 255, 0.09)
			border = ui.RGBA(255, 255, 255, 0.14)
		} else {
			bg = ui.RGBA(255, 255, 255, 0.62)
			border = ui.RGBA(15, 23, 42, 0.10)
		}
	}
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(5).Background(bg).Border(1, border).Children(func() {
			ui.Text(c, key).FontSize(10.5).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) quickScopeTab(c *ui.Context) {
	p := a.palette
	prefs := c.Preferences()
	if _, ok := a.quickWorkspaceTarget(); ok {
		label := a.t("quick.tab_scope_subdir")
		fg := p.TextMuted
		scoped := a.quickWorkspaceID != ""
		if scoped {
			label = a.t("quick.tab_scope_global")
			fg = p.AccentInfo
		}
		b := ui.Box(c.Key("quick:scope-tab")).Padding(3, 8).Radius(99).Cursor(ui.CursorPointer).KeepFocus().Shrink(0)
		if prefs.ReduceTransparency {
			if scoped {
				b.Background(p.AccentInfoBg).Border(1, p.AccentInfo.Alpha(0.35))
			} else if b.Hovered() {
				b.Background(p.BgHover)
			}
		} else if scoped {
			b.Material(topbarControlGlassMaterialFor(p, topbarControlAccent, true)).
				Border(1, p.AccentInfo.Alpha(0.45))
		} else if b.Hovered() {
			b.Material(liquidGlassMaterialFor(p, glassControlHover, true)).
				Border(1, popupGlassBorder(p))
		}
		b.Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
		})
		if b.Clicked() {
			a.toggleQuickWorkspaceScope()
		}
		return
	}
	if _, ok := a.quickDirectoryTarget(); !ok {
		return
	}
	label := a.t("quick.tab_scope_subdir")
	fg := p.TextMuted
	scoped := a.quickScanDir != ""
	if scoped {
		label = a.t("quick.tab_scope_global")
		fg = p.AccentInfo
	}
	b := ui.Box(c.Key("quick:scope-tab")).Padding(3, 8).Radius(99).Cursor(ui.CursorPointer).KeepFocus().Shrink(0)
	if prefs.ReduceTransparency {
		if scoped {
			b.Background(p.AccentInfoBg).Border(1, p.AccentInfo.Alpha(0.35))
		} else if b.Hovered() {
			b.Background(p.BgHover)
		}
	} else {
		if scoped {
			b.Material(topbarControlGlassMaterialFor(p, topbarControlAccent, true)).
				Border(1, p.AccentInfo.Alpha(0.45))
		} else if b.Hovered() {
			b.Material(liquidGlassMaterialFor(p, glassControlHover, true)).
				Border(1, popupGlassBorder(p))
		}
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		a.toggleQuickScope()
	}
}

func (a *App) modePill(c *ui.Context, label string, active bool, prefix string) {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key("quick:pill:"+prefix)).Padding(3, 8).Radius(99).Cursor(ui.CursorPointer).KeepFocus().Shrink(0)
	hovered := b.Hovered()

	targetFg := p.TextMuted
	if active || hovered {
		targetFg = p.TextPrimary
	}
	fg := b.AnimateColor("fg", targetFg, hoverColorAnim)

	if prefs.ReduceTransparency {
		targetBg := p.BgInput
		targetBorder := p.BorderDefault
		if active {
			targetBg = p.BgActive
			targetBorder = p.BorderStrong
		} else if hovered {
			targetBg = p.BgHover
			targetBorder = p.BorderStrong
		}
		b.Background(b.AnimateColor("bg", targetBg, hoverColorAnim)).
			Border(1, b.AnimateColor("border", targetBorder, hoverColorAnim))
	} else {
		var mat glass.Glass
		border := ui.RGBA(15, 23, 42, 0.10)
		if p.Dark {
			border = ui.RGBA(255, 255, 255, 0.12)
		}
		switch {
		case active:
			mat = liquidGlassMaterialFor(p, glassControlElevated, true)
			border = ui.RGBA(15, 23, 42, 0.18)
			if p.Dark {
				border = ui.RGBA(255, 255, 255, 0.28)
			}
		case hovered:
			mat = liquidGlassMaterialFor(p, glassControlHover, true)
			if p.Dark {
				border = ui.RGBA(255, 255, 255, 0.20)
			}
		default:
			mat = liquidGlassMaterialFor(p, glassControlNeutral, true)
		}
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		b.Material(mat).Border(1, border)
	}

	b.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		a.quickQuery = prefix
		a.resetQuickSelection()
		a.runQuickSearch()
	}
}

func (a *App) quickLangCode() string {
	if a.tr != nil {
		return a.tr.Lang()
	}
	return i18n.LangEN
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
