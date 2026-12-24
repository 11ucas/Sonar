package mainwin

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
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
	if !a.quickHasAnyHits() || delta == 0 {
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
