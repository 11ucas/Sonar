package mainwin

import (
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// Tab add/close motion: a tab capsule unfolds from and folds back into its
// slot. Width is animated by a low-bounce spring; label content fades in
// after the shell has started opening and fades out early while closing.
// Closing tabs are rendered as inert snapshots in the strip so following
// tabs and the new-tab button keep flowing continuously.
var (
	dirTabOpenSpring = ui.SpringOptions{
		Duration:  320 * time.Millisecond,
		Bounce:    0.12,
		Precision: 0.004,
	}
	dirTabCloseSpring = ui.SpringOptions{
		Duration:  240 * time.Millisecond,
		Bounce:    0.0,
		Precision: 0.004,
	}
	dirTabWidthAnim = ui.Animation{Spring: dirTabOpenSpring}
	dirTabCloseAnim = ui.Animation{Spring: dirTabCloseSpring}

	dirTabContentAnim = ui.Animation{
		Duration:  190 * time.Millisecond,
		Ease:      ui.EaseOut,
		Delay:     35 * time.Millisecond,
		NonMotion: true,
	}
	dirTabContentReduceAnim = ui.Animation{
		Duration:  90 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
	dirTabActiveInAnim = ui.Animation{
		Duration:  160 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
	dirTabActiveOutAnim = ui.Animation{
		Duration:  120 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
	dirTabActiveHandoffAnim = ui.Animation{
		Duration:  160 * time.Millisecond,
		Ease:      ui.EaseOut,
		Delay:     50 * time.Millisecond,
		NonMotion: true,
	}
	dirTabActiveHandoffReduceAnim = ui.Animation{
		Duration:  100 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
	dirTabHoverAnim = ui.Animation{
		Duration:  110 * time.Millisecond,
		Ease:      ui.EaseOut,
		NonMotion: true,
	}
)

const (
	dirTabCloseStagger    = 12 * time.Millisecond
	dirTabCloseStaggerMax = 60 * time.Millisecond
	dirTabFadeShift       = float32(4)
)

type dirTabSlot struct {
	id    uint64
	ghost *dirTabExitGhost
}

// dirTabVisualSnap is the last painted state of a live tab. It lets a tab
// that disappears become a self-contained closing snapshot even after its
// logical Tab and its resources are gone.
type dirTabVisualSnap struct {
	title    string
	icon     *ui.SVG
	fg       ui.Color
	width    float32
	targetW  float32
	active   bool
	activeP  float32
	hoverP   float32
	contentP float32
	canClose bool
}

type dirTabExitGhost struct {
	id         uint64
	snap       dirTabVisualSnap
	startWidth float32
	targetW    float32
	delay      time.Duration
	started    bool
	done       bool
	lastP      float32
}

type dirTabMotionState struct {
	primed     bool
	slots      []dirTabSlot
	snaps      map[uint64]dirTabVisualSnap
	frameAt    time.Time
	frameOrder []uint64
	frame      dirTabMotionFrame
}

type dirTabMotionFrame struct {
	slots     []dirTabSlot
	fresh     map[uint64]bool
	hasGhosts bool
}

func sameDirTabOrder(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// beginFrame diffs the current logical tabs against the previously rendered
// strip. Added tabs become unfolding slots, removed tabs become collapsing
// snapshots at their old place, and surviving tabs are ordered by the current
// tab slice. Drag reordering keeps the same ids and needs no ghost.
//
// MyGo may build the view more than once in a frame (for example while a
// scroll container measures); the diff is therefore cached per frame time and
// logical order, so a fresh tab stays fresh across every build of that frame.
func (s *dirTabMotionState) beginFrame(tabs []*Tab, now time.Time) dirTabMotionFrame {
	live := make(map[uint64]*Tab, len(tabs))
	order := make([]uint64, 0, len(tabs))
	for _, tab := range tabs {
		if tab == nil {
			continue
		}
		live[tab.ID] = tab
		order = append(order, tab.ID)
	}
	frame := dirTabMotionFrame{fresh: make(map[uint64]bool)}
	if !s.primed {
		s.primed = true
		s.slots = s.slots[:0]
		for _, id := range order {
			s.slots = append(s.slots, dirTabSlot{id: id})
		}
		frame.slots = s.slots
		s.rememberFrame(now, order, frame)
		return frame
	}
	if s.frameAt.Equal(now) && sameDirTabOrder(s.frameOrder, order) {
		if s.frame.hasGhosts {
			anyDone := false
			for _, slot := range s.frame.slots {
				if slot.ghost != nil && slot.ghost.done {
					anyDone = true
					break
				}
			}
			if anyDone {
				slots := make([]dirTabSlot, 0, len(s.frame.slots))
				hasGhosts := false
				for _, slot := range s.frame.slots {
					if slot.ghost != nil && slot.ghost.done {
						continue
					}
					slots = append(slots, slot)
					if slot.ghost != nil {
						hasGhosts = true
					}
				}
				s.frame.slots = slots
				s.frame.hasGhosts = hasGhosts
				s.slots = slots
			}
		}
		return s.frame
	}

	prevLive := make(map[uint64]bool, len(s.slots))
	for _, slot := range s.slots {
		if slot.ghost == nil {
			prevLive[slot.id] = true
		}
	}
	for _, id := range order {
		if !prevLive[id] {
			frame.fresh[id] = true
		}
	}

	type seqEntry struct {
		id    uint64
		ghost *dirTabExitGhost
	}
	seq := make([]seqEntry, 0, len(s.slots))
	var newGhosts []*dirTabExitGhost
	for _, slot := range s.slots {
		if slot.ghost != nil {
			if slot.ghost.done {
				continue
			}
			seq = append(seq, seqEntry{ghost: slot.ghost})
			continue
		}
		if _, ok := live[slot.id]; ok {
			seq = append(seq, seqEntry{id: slot.id})
			continue
		}
		snap, ok := s.snaps[slot.id]
		if !ok || snap.width <= 0.5 || snap.targetW <= 0 {
			continue
		}
		ghost := &dirTabExitGhost{
			id:         slot.id,
			snap:       snap,
			startWidth: snap.width,
			targetW:    snap.targetW,
		}
		newGhosts = append(newGhosts, ghost)
		seq = append(seq, seqEntry{ghost: ghost})
	}
	if len(newGhosts) > 1 {
		for i, ghost := range newGhosts {
			delay := time.Duration(i) * dirTabCloseStagger
			if delay > dirTabCloseStaggerMax {
				delay = dirTabCloseStaggerMax
			}
			ghost.delay = delay
		}
	}

	// Ghosts keep their old relative position before the next surviving tab.
	// Ghosts after the last live tab stay at the end, ahead of newly added
	// tabs so a new capsule unfolds to their right rather than jumping over
	// a collapsing one.
	before := make(map[uint64][]*dirTabExitGhost)
	var pending []*dirTabExitGhost
	for _, ent := range seq {
		if ent.ghost != nil {
			pending = append(pending, ent.ghost)
			continue
		}
		if len(pending) > 0 {
			before[ent.id] = append(before[ent.id], pending...)
			pending = nil
		}
	}
	endGhosts := pending

	slots := make([]dirTabSlot, 0, len(order)+len(seq))
	placedEnd := false
	for _, id := range order {
		if frame.fresh[id] && !placedEnd {
			for _, ghost := range endGhosts {
				slots = append(slots, dirTabSlot{id: ghost.id, ghost: ghost})
			}
			placedEnd = true
		}
		for _, ghost := range before[id] {
			slots = append(slots, dirTabSlot{id: ghost.id, ghost: ghost})
		}
		slots = append(slots, dirTabSlot{id: id})
	}
	if !placedEnd {
		for _, ghost := range endGhosts {
			slots = append(slots, dirTabSlot{id: ghost.id, ghost: ghost})
		}
	}
	s.slots = slots
	frame.slots = slots
	for _, slot := range slots {
		if slot.ghost != nil {
			frame.hasGhosts = true
			break
		}
	}
	s.rememberFrame(now, order, frame)
	return frame
}

func (s *dirTabMotionState) rememberFrame(now time.Time, order []uint64, frame dirTabMotionFrame) {
	s.frameAt = now
	s.frameOrder = append(s.frameOrder[:0], order...)
	s.frame = frame
}

func (s *dirTabMotionState) endFrame(snaps map[uint64]dirTabVisualSnap) {
	if s.snaps == nil {
		s.snaps = make(map[uint64]dirTabVisualSnap, len(snaps))
	} else {
		clear(s.snaps)
	}
	for id, snap := range snaps {
		s.snaps[id] = snap
	}
}

func dirTabTargetWidth(c *ui.Context, title string, canClose bool) float32 {
	textW, _ := c.MeasureText(0, ui.Span{Text: title, Size: 12.5})
	w := float32(20+13+6) + textW // horizontal padding + icon + first gap + title
	if canClose {
		w += 6 + topbarTabCloseSize // second gap + close button
	}
	if w < dirTabMinWidth {
		w = dirTabMinWidth
	}
	if w > dirTabMaxWidth {
		w = dirTabMaxWidth
	}
	return w
}

func dirTabSmoothstep(edge0, edge1, x float32) float32 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func dirTabCloseAnimation(delay time.Duration) ui.Animation {
	a := dirTabCloseAnim
	a.Delay = delay
	return a
}

type dirTabCapsuleStyle struct {
	useGlass      bool
	fill          ui.Color
	border        ui.Color
	shadow        ui.Color
	activeOpacity float32
	hoverOpacity  float32
}

func dirTabBlendColor(a, b ui.Color, wa, wb float32) ui.Color {
	total := wa + wb
	if total <= 0.0001 {
		return ui.Transparent
	}
	c := a.Mix(b, wb/total)
	return c.Alpha(total)
}

func (a *App) dirTabCapsuleStyle(c *ui.Context, activeP, hoverP, shellFade, coverage float32) dirTabCapsuleStyle {
	p := a.palette
	prefs := c.Preferences()
	activeW := clamp01(activeP)
	hoverW := clamp01(hoverP) * (1 - activeW)
	shellFade = clamp01(shellFade)
	coverage = clamp01(coverage)

	activeSurf := topbarTabSurfaceFor(p, prefs, true, false)
	hoverSurf := topbarTabSurfaceFor(p, prefs, false, true)
	fill := dirTabBlendColor(activeSurf.fill, hoverSurf.fill, activeW, hoverW)
	border := dirTabBlendColor(activeSurf.border, hoverSurf.border, activeW, hoverW)
	shadow := dirTabBlendColor(activeSurf.shadow, hoverSurf.shadow, activeW, hoverW)

	style := dirTabCapsuleStyle{
		useGlass: !prefs.ReduceTransparency,
		fill:     fill.Alpha(shellFade),
		border:   border.Alpha(shellFade * coverage),
		shadow:   shadow.Alpha(shellFade * coverage),
	}
	if style.useGlass {
		style.fill = ui.Transparent
		style.activeOpacity = activeW * shellFade
		style.hoverOpacity = hoverW * shellFade
	}
	return style
}

func applyDirTabCapsule(el ui.Element, style dirTabCapsuleStyle) {
	if !style.useGlass && style.fill.A > 0 {
		el.Background(style.fill)
	}
	if style.border.A > 0 {
		el.Border(1, style.border)
	}
	if style.shadow.A > 0 {
		el.Shadow(0, topbarShadowOffsetY, topbarShadowBlur, 0, style.shadow)
	}
}

func (a *App) dirTabCapsuleLayers(c *ui.Context, style dirTabCapsuleStyle) {
	if !style.useGlass || c.Preferences().ReduceTransparency {
		return
	}
	p := a.palette
	if style.activeOpacity > 0.001 {
		if mat, ok := topbarTabGlassMaterialFor(p, true, false); ok {
			ui.Box(c.Key("tab-pill-active")).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(99).
				Material(mat).Opacity(style.activeOpacity).PassThrough()
		}
	}
	if style.hoverOpacity > 0.001 {
		if mat, ok := topbarTabGlassMaterialFor(p, false, true); ok {
			ui.Box(c.Key("tab-pill-hover")).
				Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(99).
				Material(mat).Opacity(style.hoverOpacity).PassThrough()
		}
	}
}

func dirTabIconElement(c *ui.Context, icon *ui.SVG, fg ui.Color, size float32) {
	if icon == nil {
		icon = theme.IconFolder
	}
	ui.Icon(c, icon).Size(size, size).Shrink(0).TextColor(fg)
}

// viewDirTabExitGhost paints an inert closing snapshot. Width and leading
// gap share one collapse spring so the following tabs and the plus button
// never snap when the ghost finally leaves the strip.
func (a *App) viewDirTabExitGhost(c *ui.Context, paneID uint64, ghost *dirTabExitGhost, first bool) float32 {
	snap := ghost.snap
	el := ui.Row(c.Key(fmt.Sprintf("dir-tab-exit:%d:%d", paneID, ghost.id))).
		Height(topbarTabHeight).Shrink(0).MinWidth(0).AlignItems(ui.Center).Radius(99).Clip().
		PassThrough().IgnoreInput(true)

	if !ghost.started {
		ghost.started = true
		el.Jump("tab-close", 1)
	}
	closeP := clamp01(el.AnimateTo("tab-close", 0, dirTabCloseAnimation(ghost.delay)))
	if el.Settled("tab-close") && closeP <= 0.001 {
		ghost.done = true
	}
	closed := 1 - closeP
	contentFade := 1 - dirTabSmoothstep(0, 0.62, closed)
	shellFade := 1 - dirTabSmoothstep(0.68, 1, closed)
	width := ghost.startWidth * closeP
	ghost.lastP = closeP
	gapBefore := float32(0)
	if !first {
		gapBefore = dirPaneFeatureGap * closeP
	}
	el.Width(width).MarginLeft(gapBefore)
	if width <= 0.01 {
		return closeP
	}

	style := a.dirTabCapsuleStyle(c,
		snap.activeP,
		snap.hoverP,
		shellFade,
		clamp01(width/14),
	)
	applyDirTabCapsule(el, style)

	contentX := -dirTabFadeShift * dirTabSmoothstep(0, 0.62, closed)
	contentAlpha := clamp01(snap.contentP) * contentFade
	fg := snap.fg
	el.Children(func() {
		a.dirTabCapsuleLayers(c, style)
		content := ui.Row(c.Key("tab-content")).
			Width(ghost.targetW).Height(topbarTabHeight).
			Padding(0, 9, 0, 11).Gap(6).Shrink(0).AlignItems(ui.Center).
			ZIndex(1).Opacity(contentAlpha).Translate(contentX, 0)
		content.Children(func() {
			dirTabIconElement(c, snap.icon, fg, 13)
			ui.Text(c, snap.title).FontSize(12.5).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
			if snap.canClose {
				ui.Box(c.Key("ghost-close")).
					Size(topbarTabCloseSize, topbarTabCloseSize).Shrink(0).
					AlignItems(ui.Center).Justify(ui.Center).
					Children(func() {
						ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(fg)
					})
			}
		})
	})
	return closeP
}
