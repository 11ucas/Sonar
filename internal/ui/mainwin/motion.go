package mainwin

import (
	"math"
	"time"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// Centralized desktop motion language: crisp, restrained, no overshoot,
// exits slightly snappier than enters. MyGo automatically honors OS
// ReduceMotion preferences across all Transition / AnimateTo / AnimateColor calls.
const (
	modalEnterDuration      = 180 * time.Millisecond
	modalExitDuration       = 120 * time.Millisecond
	quickModalEnterDuration = 130 * time.Millisecond
	quickModalExitDuration  = 90 * time.Millisecond

	dropdownEnterDuration = 150 * time.Millisecond
	dropdownExitDuration  = 100 * time.Millisecond

	switchDuration       = 160 * time.Millisecond
	switchPressDuration  = 100 * time.Millisecond
	segIndicatorDuration = 160 * time.Millisecond
	settingsTabDuration  = 120 * time.Millisecond
	contentRevealDur     = 120 * time.Millisecond
	hoverColorDuration   = 100 * time.Millisecond
	chevronDuration      = 150 * time.Millisecond

	panelExpandDuration   = 220 * time.Millisecond
	panelCollapseDuration = 180 * time.Millisecond
	previewWidthDuration  = 160 * time.Millisecond

	settingsPageEnterDuration = 280 * time.Millisecond
	settingsPageExitDuration  = 240 * time.Millisecond
	settingsPageParallaxPct   = float32(25)
)

var (
	modalBackdropTransition = ui.ElementTransition{
		Duration:     modalEnterDuration,
		Ease:         ui.EaseOut,
		ExitDuration: modalExitDuration,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	}

	modalPanelTransition = ui.ElementTransition{
		Duration:     modalEnterDuration,
		Ease:         ui.EaseOut,
		ExitDuration: modalExitDuration,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: 8, Scale: 0.96, Opacity: 0},
		Exit:         &ui.Motion{Y: 6, Scale: 0.96, Opacity: 0},
	}

	quickModalBackdropTransition = ui.ElementTransition{
		Duration:     quickModalEnterDuration,
		Ease:         ui.EaseOut,
		ExitDuration: quickModalExitDuration,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Opacity: 0},
		Exit:         &ui.Motion{Opacity: 0},
	}

	quickModalPanelTransition = ui.ElementTransition{
		Duration:     quickModalEnterDuration,
		Ease:         ui.EaseOut,
		ExitDuration: quickModalExitDuration,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: -8, Scale: 0.98, Opacity: 0},
		Exit:         &ui.Motion{Y: -6, Scale: 0.98, Opacity: 0},
	}

	dropdownTransition = ui.ElementTransition{
		Duration:     dropdownEnterDuration,
		Ease:         ui.EaseOut,
		ExitDuration: dropdownExitDuration,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Y: -6, Scale: 0.97, Opacity: 0, Flip: true},
		Exit:         &ui.Motion{Y: -4, Scale: 0.97, Opacity: 0, Flip: true},
	}

	settingsTabTransition = ui.ElementTransition{
		Duration: settingsTabDuration,
		Ease:     ui.EaseOut,
		Enter:    &ui.Motion{Y: 4, Opacity: 0},
	}

	contentRevealTransition = ui.ElementTransition{
		Duration: contentRevealDur,
		Ease:     ui.EaseOut,
		Colors:   true,
		Enter:    &ui.Motion{Opacity: 0},
	}

	hoverColorTransition = ui.ElementTransition{
		Duration: hoverColorDuration,
		Ease:     ui.EaseOut,
		Colors:   true,
	}

	hoverColorAnim = ui.Animation{
		Duration:  hoverColorDuration,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}

	switchKnobAnim = ui.Animation{
		Spring: ui.SpringOptions{
			Duration:  140 * time.Millisecond,
			Bounce:    0.16,
			Precision: 0.008,
		},
	}

	glassLensSpringAnim = ui.Animation{
		Spring: ui.SpringOptions{
			Duration:  145 * time.Millisecond,
			Bounce:    0.14,
			Precision: 0.008,
		},
	}

	switchPressAnim = ui.Animation{
		Duration: switchPressDuration,
		Ease:     ui.EaseOut,
	}

	switchTrackAnim = ui.Animation{
		Duration:  switchDuration,
		Ease:      ui.EaseOut,
		Oklab:     true,
		NonMotion: true,
	}

	chevronAnim = ui.Animation{
		Duration: chevronDuration,
		Ease:     ui.EaseOut,
	}

	panelExpandAnim = ui.Animation{
		Duration: panelExpandDuration,
		Ease:     ui.EaseOut,
	}

	panelCollapseAnim = ui.Animation{
		Duration: panelCollapseDuration,
		Ease:     ui.EaseOut,
	}

	millerColumnTransition = ui.ElementTransition{
		Duration:     panelExpandDuration,
		Ease:         ui.EaseOut,
		ExitDuration: panelCollapseDuration,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Enter:        &ui.Motion{Collapse: true, X: -10, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, X: -10, Opacity: 0},
	}

	previewWidthAnim = ui.Animation{
		Duration: previewWidthDuration,
		Ease:     ui.EaseOut,
	}

	settingsPageEase = ui.CubicBezier(0.22, 1, 0.36, 1)

	settingsPageEnterAnim = ui.Animation{
		Duration: settingsPageEnterDuration,
		Ease:     settingsPageEase,
	}

	settingsPageExitAnim = ui.Animation{
		Duration: settingsPageExitDuration,
		Ease:     settingsPageEase,
	}

	favDragLiftAnim = ui.Animation{
		Duration: 120 * time.Millisecond,
		Ease:     ui.EaseOut,
	}

	favDragSettleAnim = ui.Animation{
		Spring: ui.SpringOptions{
			Duration:  220 * time.Millisecond,
			Bounce:    0.14,
			Precision: 0.004,
		},
	}
)

const (
	reorderSpringStiff = 420.0
	reorderSpringDamp  = 34.0
)

type slotSpringAnim struct {
	pos    float32
	vel    float32
	target float32
}

func advanceSlotSprings[K comparable](slots map[K]*slotSpringAnim, lastTick *time.Time, now time.Time) {
	if !lastTick.IsZero() && now.After(*lastTick) && len(slots) > 0 {
		elapsed := now.Sub(*lastTick)
		if elapsed > 2*time.Second {
			elapsed = 2 * time.Second
		}
		const maxStep = 8 * time.Millisecond
		for elapsed > 0 {
			dt := elapsed
			if dt > maxStep {
				dt = maxStep
			}
			elapsed -= dt
			dtSec := dt.Seconds()
			for _, st := range slots {
				if st.pos == st.target && st.vel == 0 {
					continue
				}
				disp := float64(st.target - st.pos)
				acc := reorderSpringStiff*disp - reorderSpringDamp*float64(st.vel)
				st.vel += float32(acc * dtSec)
				st.pos += st.vel * float32(dtSec)
				if math.Abs(float64(st.target-st.pos)) < 0.25 && math.Abs(float64(st.vel)) < 1.0 {
					st.pos = st.target
					st.vel = 0
				}
			}
		}
	}
	*lastTick = now
}

func stepSlotSpring[K comparable](c *ui.Context, slots *map[K]*slotSpringAnim, key K, target float32) float32 {
	if *slots == nil {
		*slots = make(map[K]*slotSpringAnim)
	}
	st := (*slots)[key]
	if st == nil {
		st = &slotSpringAnim{pos: 0, target: target}
		(*slots)[key] = st
	}
	st.target = target
	if math.Abs(float64(st.target-st.pos)) > 0.25 || math.Abs(float64(st.vel)) > 1.0 {
		c.AnimationFrame()
	} else {
		st.pos = st.target
		st.vel = 0
	}
	return st.pos
}

func rubberbandAxis(v, lo, hi float32) float32 {
	if v < lo {
		over := lo - v
		return lo - over*0.35/(1+over/120)
	}
	if v > hi {
		over := v - hi
		return hi + over*0.35/(1+over/120)
	}
	return v
}

type segIndicatorMatch struct {
	group string
}

type settingsNavMatch struct{}

func segIndicatorTransition(group string) ui.ElementTransition {
	return ui.ElementTransition{
		Animation: &glassLensSpringAnim,
		Position:  true,
		Size:      true,
		Match:     segIndicatorMatch{group: group},
	}
}

var settingsNavIndicatorTransition = ui.ElementTransition{
	Animation: &glassLensSpringAnim,
	Position:  true,
	Size:      true,
	Match:     settingsNavMatch{},
}

func boolToFloat32(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// transparentOf returns col with alpha set to 0 so color interpolation fades
// cleanly in both dark and light themes without passing through muddy black.
func transparentOf(col ui.Color) ui.Color {
	col.A = 0
	return col
}

type modalOptions struct {
	dismissOnBackdrop bool
	radius            float32
	liquidGlassShell  bool
}

// viewModal renders the standard opaque dialog modal. Callers that need a
// Liquid Glass shell (such as Quick-Jump) opt in via viewModalWithOptions
// with liquidGlassShell: true.
func (a *App) viewModal(c *ui.Context, key string, open *bool, quick bool, content func()) bool {
	return a.viewModalWithOptions(c, key, open, quick, modalOptions{dismissOnBackdrop: true}, content)
}

// viewModalWithOptions renders a centered dialog overlay with separate backdrop
// fade and panel scale/slide transitions on both enter and exit. Keeping
// backdrop and stage as direct siblings under ui.Overlay ensures both exit
// transitions run independently when *open flips to false.
func (a *App) viewModalWithOptions(c *ui.Context, key string, open *bool, quick bool, options modalOptions, content func()) bool {
	if !*open {
		return false
	}
	p := a.palette
	backdropTr := modalBackdropTransition
	panelTr := modalPanelTransition
	if quick {
		backdropTr = quickModalBackdropTransition
		panelTr = quickModalPanelTransition
	}

	dismissed := false
	ui.Overlay(c, func() {
		ui.Box(c.Key(key + ":backdrop")).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.30)).
			PassThrough().
			Transition(backdropTr)

		stage := ui.Box(c.Key(key + ":stage")).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Center().Modal().
			Transition(panelTr)
		if (options.dismissOnBackdrop && stage.Clicked()) || stage.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
			dismissed = true
		}
		stage.Children(func() {
			rad := options.radius
			if rad <= 0 {
				rad = 12
			}
			panel := ui.Box(c.Key(key + ":panel")).
				Role(ui.RoleDialog).
				Padding(0).Radius(rad).
				Clip()
			if options.liquidGlassShell {
				a.styleLiquidGlassModalPanel(c, panel, rad)
			} else {
				panel.Background(p.BgElevated).
					Border(1, p.BorderDefault).
					Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.32))
			}
			// Absorb pointer clicks inside the panel so they don't dismiss via stage.
			_ = panel.Clicked()
			panel.Children(content)
		})
	})
	return dismissed
}

// viewSwitch renders a custom sliding-knob toggle switch with smooth track
// color interpolation, 160ms knob travel, and subtle press micro-stretch.
func (a *App) viewSwitch(c *ui.Context, key string, label string, on bool) (bool, bool) {
	p := a.palette
	val := on
	sw := ui.SwitchBase(c.Key(key), &val).
		Size(36, 20).Radius(10).
		Cursor(ui.CursorPointer).
		Label(label)

	pos := sw.AnimateTo("knob", boolToFloat32(val), switchKnobAnim)
	press := sw.AnimateTo("press", boolToFloat32(sw.Pressed()), switchPressAnim)

	targetTrack := p.BorderStrong
	if val {
		targetTrack = p.AccentSuccess
	} else if sw.Hovered() {
		targetTrack = p.TextMuted
	}
	trackCol := sw.AnimateColor("track", targetTrack, switchTrackAnim)
	sw.Background(trackCol)

	sw.Draw(func(painter *ui.Painter, r ui.Rect) {
		paintLiquidGlassSwitchKnob(painter, r, pos, press, p.Dark)
	})

	return val, sw.Changed()
}

// viewAnimatedChevron renders a downward chevron that smoothly rotates 180deg
// when its attached dropdown or select popup opens.
func (a *App) viewAnimatedChevron(c *ui.Context, key string, open bool, size float32, color ui.Color) {
	ic := ui.Icon(c.Key(key), theme.IconChevronDown).Size(size, size).TextColor(color)
	deg := ic.AnimateTo("rot", boolToFloat32(open)*180, chevronAnim)
	if deg != 0 {
		ic.Rotate(deg)
	}
}

// contextMenuOptions returns PopoverMenu styling hooks so right-click menus
// and their submenus share Sonar's dropdown enter/exit and hover transitions.
func (a *App) contextMenuOptions() ui.PopoverMenuOptions {
	return ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			a.styleGlassPanel(panel)
			panel.Transition(dropdownTransition)
		},
		Item: a.stylePopupMenuItem,
	}
}

type collapsibleSplitState struct {
	Progress   float32
	Span       float32
	TargetSpan float32
	Animating  bool
	Anim       ui.Animation
}

type collapsibleSplitConfig struct {
	key            string
	open           bool
	splitSecond    bool // false: collapsible pane on left (sidebar); true: collapsible pane on right (preview)
	size           *float32
	overshoot      *float32
	sideMin        float32
	sideMax        float32
	mainMin        float32
	resetSize      float32
	hideDivider    bool
	subtleDivider  bool
	handleTopInset float32
	syncAdaptive   func(total float32, settledOpen bool) bool
	onWidthSettled func()
	onManualResize func()
	onReset        func(total float32) float32
	onProgress     func(collapsibleSplitState)
}

func fitCollapsibleSplitSize(size, total, gap, sideMin, sideMax, mainMin float32) float32 {
	const minPane = float32(40)
	if sideMin < minPane {
		sideMin = minPane
	}
	if mainMin < minPane {
		mainMin = minPane
	}
	v := size
	if sideMax > 0 {
		v = min(v, max(sideMax, sideMin))
	}
	if total > 0 {
		room := total - gap
		v = min(v, room-mainMin)
	}
	return max(v, sideMin)
}

// viewCollapsibleSplit renders a resizable horizontal split whose collapsible
// side pane (left when !splitSecond, right when splitSecond) smoothly slides
// open and closed without reflowing its inner content or remounting the main pane.
func (a *App) viewCollapsibleSplit(c *ui.Context, cfg collapsibleSplitConfig, mainFn, sideFn func()) {
	const (
		grip    = float32(6)
		keyStep = float32(10)
	)
	gap := float32(1)
	if cfg.hideDivider {
		gap = 0
	}
	p := a.palette
	root := ui.Row(c.Key(cfg.key)).Fill().AlignItems(ui.Stretch)

	anim := panelCollapseAnim
	target := float32(0)
	if cfg.open {
		anim = panelExpandAnim
		target = 1
	}
	progress := root.AnimateTo("open", target, anim)
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	settledOpen := cfg.open && root.Settled("open") && progress >= 0.999
	visible := cfg.open || !root.Settled("open") || progress > 0

	total := root.Bounds().W
	animateWidth := false
	if cfg.syncAdaptive != nil {
		animateWidth = cfg.syncAdaptive(total, settledOpen)
	}
	shownW := fitCollapsibleSplitSize(*cfg.size, total, gap, cfg.sideMin, cfg.sideMax, cfg.mainMin)
	displayW := shownW
	widthAnimating := false
	if cfg.syncAdaptive != nil {
		if animateWidth && settledOpen {
			displayW = root.AnimateTo("width", shownW, previewWidthAnim)
			widthAnimating = !root.Settled("width")
			if root.Settled("width") && cfg.onWidthSettled != nil {
				cfg.onWidthSettled()
			}
		} else {
			displayW = root.Jump("width", shownW)
		}
	}
	curW := float32(0)
	divW := float32(0)
	if visible {
		curW = displayW * progress
		divW = gap
	}
	if cfg.onProgress != nil {
		targetSpan := float32(0)
		if cfg.open {
			targetSpan = shownW + gap
		}
		activeAnim := anim
		animating := !root.Settled("open")
		if !animating && widthAnimating {
			animating = true
			activeAnim = previewWidthAnim
		}
		cfg.onProgress(collapsibleSplitState{
			Progress:   progress,
			Span:       curW + divW,
			TargetSpan: targetSpan,
			Animating:  animating,
			Anim:       activeAnim,
		})
	}

	toward := float32(1)
	if cfg.splitSecond {
		toward = -1
	}
	applyWidth := func(want float32, manual bool) {
		clamped := fitCollapsibleSplitSize(want, total, gap, cfg.sideMin, cfg.sideMax, cfg.mainMin)
		if cfg.overshoot != nil {
			*cfg.overshoot = want - clamped
		}
		if manual && cfg.onManualResize != nil {
			cfg.onManualResize()
		}
		*cfg.size = clamped
	}

	root.Children(func() {
		dividerActive := false

		renderSide := func() {
			slot := ui.Row(c.Key("side")).Width(curW).FillHeight().Shrink(0).Clip()
			if cfg.splitSecond {
				slot.Justify(ui.Start)
			} else {
				// Anchor left sidebar content to the right edge of its clipping slot
				// so it glides smoothly off to the left without squishing text.
				slot.Justify(ui.End)
			}
			if !visible {
				return
			}
			slot.Children(func() {
				ui.Box(c.Key("inner")).Width(displayW).FillHeight().Shrink(0).Children(sideFn)
			})
		}

		renderDivider := func() {
			div := ui.Box(c.Key("div")).Width(divW).FillHeight().Shrink(0)
			if settledOpen {
				div.Focusable().Role(ui.RoleSplitter)
				if div.Shortcut(0, ui.KeyLeft) {
					if cfg.overshoot != nil {
						*cfg.overshoot = 0
					}
					applyWidth(displayW-toward*keyStep, true)
				}
				if div.Shortcut(0, ui.KeyRight) {
					if cfg.overshoot != nil {
						*cfg.overshoot = 0
					}
					applyWidth(displayW+toward*keyStep, true)
				}
			}
			if visible && !cfg.hideDivider {
				div.Draw(func(painter *ui.Painter, r ui.Rect) {
					if r.W <= 0 || r.H <= 0 {
						return
					}
					col := p.BorderDefault
					if cfg.subtleDivider {
						col = p.BorderSubtle
					}
					if dividerActive {
						col = p.BorderStrong
					}
					if progress < 1 {
						col = col.Alpha(progress)
					}
					painter.Fill(r, col, 0)
				})
			}
		}

		renderMain := func() {
			ui.Box(c.Key("main")).Grow(1).MinWidth(0).FillHeight().Shrink(1).Clip().Children(mainFn)
		}

		if cfg.splitSecond {
			renderMain()
			renderDivider()
			renderSide()
		} else {
			renderSide()
			renderDivider()
			renderMain()
		}

		if settledOpen {
			handle := ui.Box(c.Key("handle")).Absolute().Top(cfg.handleTopInset).Bottom(0).Width(grip).Cursor(ui.CursorResizeEW)
			if cfg.splitSecond {
				handle.Right(curW - (grip-gap)/2)
			} else {
				handle.Left(curW - (grip-gap)/2)
			}
			dx, _, held := handle.Dragged()
			dividerActive = held || handle.Hovered()
			if cfg.hideDivider {
				targetAlpha := float32(0)
				if dividerActive {
					targetAlpha = 1
				}
				indicatorAlpha := handle.AnimateTo("indicator", targetAlpha, hoverColorAnim)
				if indicatorAlpha > 0.005 {
					handle.Draw(func(painter *ui.Painter, r ui.Rect) {
						paintCollapsibleDragHandleLine(painter, r, p, indicatorAlpha, held)
					})
				}
			}
			if handle.DoubleClicked() && (cfg.resetSize > 0 || cfg.onReset != nil) {
				if cfg.overshoot != nil {
					*cfg.overshoot = 0
				}
				if cfg.onReset != nil {
					resetW := cfg.onReset(total)
					*cfg.size = fitCollapsibleSplitSize(resetW, total, gap, cfg.sideMin, cfg.sideMax, cfg.mainMin)
				} else {
					*cfg.size = fitCollapsibleSplitSize(cfg.resetSize, 0, gap, cfg.sideMin, cfg.sideMax, cfg.mainMin)
				}
			} else if !held {
				if cfg.overshoot != nil {
					*cfg.overshoot = 0
				}
			} else if dx != 0 {
				over := float32(0)
				if cfg.overshoot != nil {
					over = *cfg.overshoot
				}
				applyWidth(displayW+dx*toward+over, true)
			}
		} else if cfg.overshoot != nil {
			*cfg.overshoot = 0
		}
	})
}

// paintCollapsibleDragHandleLine paints a vertical resize-anchor hint centered
// in a hidden-divider split handle, fading from 0 to 1 opacity at both ends.
func paintCollapsibleDragHandleLine(painter *ui.Painter, r ui.Rect, p theme.Palette, alpha float32, held bool) {
	if r.W <= 0 || r.H <= 0 || alpha <= 0 {
		return
	}
	const (
		lineW   = float32(2)
		maxFade = float32(48)
	)
	inset := min(previewCardInset, r.H*0.1)
	lineH := r.H - 2*inset
	if lineH <= 2 {
		return
	}
	fade := min(maxFade, lineH*0.25)
	stop := fade / lineH

	col := p.TextMuted.Alpha(0.55 * alpha)
	if held {
		col = p.TextMuted.Alpha(0.85 * alpha)
	}
	transparent := col.Alpha(0)
	painter.FillGradient(ui.Rect{
		X: r.X + (r.W-lineW)/2,
		Y: r.Y + inset,
		W: lineW,
		H: lineH,
	}, ui.LinearGradient{
		Angle: 180,
		Stops: []ui.GradientStop{
			{Color: transparent, At: 0},
			{Color: col, At: stop},
			{Color: col, At: 1 - stop},
			{Color: transparent, At: 1},
		},
	}, lineW/2)
}
