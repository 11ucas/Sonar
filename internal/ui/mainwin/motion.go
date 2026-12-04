package mainwin

import (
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
		Duration: switchDuration,
		Ease:     ui.EaseOut,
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
)

type segIndicatorMatch struct {
	group string
}

type settingsNavMatch struct{}

func segIndicatorTransition(group string) ui.ElementTransition {
	return ui.ElementTransition{
		Duration: segIndicatorDuration,
		Ease:     ui.EaseOut,
		Position: true,
		Size:     true,
		Match:    segIndicatorMatch{group: group},
	}
}

var settingsNavIndicatorTransition = ui.ElementTransition{
	Duration: segIndicatorDuration,
	Ease:     ui.EaseOut,
	Position: true,
	Size:     true,
	Match:    settingsNavMatch{},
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

// viewModal renders a centered dialog overlay with separate backdrop fade and
// panel scale/slide transitions on both enter and exit. Keeping backdrop and
// stage as direct siblings under ui.Overlay ensures both exit transitions run
// independently when *open flips to false.
func (a *App) viewModal(c *ui.Context, key string, open *bool, quick bool, content func()) bool {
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
		ui.Box(c.Key(key+":backdrop")).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Background(ui.RGBA(0, 0, 0, 0.42)).
			PassThrough().
			Transition(backdropTr)

		stage := ui.Box(c.Key(key+":stage")).
			Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Center().Modal().
			Transition(panelTr)
		if stage.Clicked() || stage.OverlayShortcut(0, ui.KeyEscape) {
			*open = false
			dismissed = true
		}
		stage.Children(func() {
			panel := ui.Box(c.Key(key+":panel")).
				Role(ui.RoleDialog).
				Padding(0).Radius(12).
				Background(p.BgElevated).
				Border(1, p.BorderDefault).
				Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, 0.32)).
				Clip()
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
		const inset = float32(2)
		d := r.H - 2*inset
		if d <= 0 {
			return
		}
		stretch := press * 3.0
		kw := d + stretch
		travel := r.W - 2*inset - kw
		knob := ui.Rect{
			X: r.X + inset + pos*travel,
			Y: r.Y + inset,
			W: kw,
			H: d,
		}
		painter.Shadow(knob, d/2, 0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.28))
		painter.Fill(knob, ui.RGB(255, 255, 255), d/2)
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
			panel.Transition(dropdownTransition)
		},
		Item: func(item ui.Element) {
			item.Transition(hoverColorTransition)
		},
	}
}
