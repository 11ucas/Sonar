// Package spacehud renders the notch-only macOS Staging Area drop HUD.
package spacehud

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	hudEarRadius     float32 = 14
	hudBarBaseH      float32 = 34
	hudDragW         float32 = 264
	hudDragH         float32 = 94
	hudHoverW        float32 = 278
	hudHoverH        float32 = 100
	hudConfirmW      float32 = 260
	hudConfirmH      float32 = 90
	hudAlreadyW      float32 = 248
	hudAlreadyH      float32 = 88
	hudIdleRadius    float32 = 12
	hudDragRadius    float32 = 20
	hudHoverRadius   float32 = 22
	hudConfirmRadius float32 = 20

	hudIdlePollInterval    = 50 * time.Millisecond
	hudActiveTickInterval  = 16 * time.Millisecond
	hudConfirmAddedHold    = 1150 * time.Millisecond
	hudConfirmAlreadyHold  = 1000 * time.Millisecond
	hudBounceDuration      = 520 * time.Millisecond
	hudCheckCircleDuration = 340 * time.Millisecond
	hudCheckMarkDelay      = 140 * time.Millisecond
	hudCheckMarkDuration   = 280 * time.Millisecond
	hudEventDedupWindow    = 700 * time.Millisecond
	hudDropGraceWindow     = 350 * time.Millisecond

	// Cubic Bézier quarter-circle approximation constant: 4*(sqrt(2)-1)/3.
	quarterCircleKappa float32 = 0.55228475
)

type hudState int

const (
	stateHidden hudState = iota
	stateDragging
	stateHovering
	stateConfirming
	stateCollapsing
)

type confirmKind int

const (
	confirmNone confirmKind = iota
	confirmAdded
	confirmAlready
)

type hapticKind int

const (
	hapticSuccess hapticKind = iota
	hapticAlignment
)

type screenMetrics struct {
	HasNotch      bool
	NotchWidth    float32
	BarHeight     float32
	MenuBarHeight float32
	AppKitX       float32
	AppKitY       float32
	ScreenW       float32
	ScreenH       float32
}

type hudFrame struct {
	X, Y, W, H int
}

type dragPollState struct {
	MouseDown   bool
	ChangeCount int64
	HasFiles    bool
	FromStaging bool
}

type springVal struct {
	pos float32
	vel float32
}

func (s *springVal) set(v float32) {
	s.pos = v
	s.vel = 0
}

func (s *springVal) step(target, dt, stiffness, damping float32) bool {
	if dt <= 0 {
		return math.Abs(float64(target-s.pos)) > 0.25
	}
	if dt > 0.032 {
		dt = 0.032
	}
	force := (target - s.pos) * stiffness
	damp := s.vel * damping
	s.vel += (force - damp) * dt
	s.pos += s.vel * dt
	if math.Abs(float64(target-s.pos)) < 0.2 && math.Abs(float64(s.vel)) < 0.5 {
		s.pos = target
		s.vel = 0
		return false
	}
	return true
}

// Options configures the process-wide notch-only Staging Area HUD.
type Options struct {
	Service         *spacepkg.Service
	Language        string
	Tray            *mygo.Tray
	SonarDragFormat string
	DecodeSonarDrag func([]byte) ([]spacepkg.Ref, bool)
	IsStagedDrag    func([]byte) bool
}

// Controller manages the notch-only macOS drag-to-stage HUD.
type Controller struct {
	svc             *spacepkg.Service
	tr              *i18n.Bundle
	tray            *mygo.Tray
	sonarDragFormat string
	decodeSonarDrag func([]byte) ([]spacepkg.Ref, bool)
	isStagedDrag    func([]byte) bool

	mu            sync.Mutex
	nowFn         func() time.Time
	metricsFn     func() screenMetrics
	pollDragFn    func(string, func([]byte) bool) dragPollState
	hapticFn      func(hapticKind)
	reduceMotionF func() bool

	state         hudState
	confirmKind   confirmKind
	confirmCount  int
	confirmStart  time.Time
	confirmUntil  time.Time
	pendingDrop   bool
	lastOwnDropAt time.Time
	lastDropGuard time.Time

	metrics      screenMetrics
	enabled      bool
	shown        bool
	started      bool
	reduceMotion bool

	dragBaselineReady bool
	dragBaselineCC    int64
	activeDragCC      int64
	dragSessionActive bool
	dragSessionShown  bool
	hovering          bool

	animW      springVal
	animH      springVal
	animRadius springVal
	lastStepAt time.Time
	lastFrame  hudFrame

	win      *mygo.Window
	unsub    func()
	stopOnce sync.Once
	stopCh   chan struct{}
	wakeCh   chan struct{}
}

// New creates a notch-only HUD controller. Start creates the native panel.
func New(opts Options) *Controller {
	lang := opts.Language
	if lang == "" {
		lang = "en"
	}
	return &Controller{
		svc:             opts.Service,
		tr:              i18n.New(lang),
		tray:            opts.Tray,
		sonarDragFormat: opts.SonarDragFormat,
		decodeSonarDrag: opts.DecodeSonarDrag,
		isStagedDrag:    opts.IsStagedDrag,
		enabled:         true,
		nowFn:           time.Now,
		metricsFn:       readScreenMetrics,
		pollDragFn:      pollFileDragState,
		hapticFn:        performHaptic,
		reduceMotionF:   reduceMotionEnabled,
		stopCh:          make(chan struct{}),
		wakeCh:          make(chan struct{}, 1),
	}
}

func (c *Controller) now() time.Time {
	if c != nil && c.nowFn != nil {
		return c.nowFn()
	}
	return time.Now()
}

func (c *Controller) t(key string) string {
	return c.tr.T(key)
}

func (c *Controller) tf(key string, args ...any) string {
	return c.tr.Tf(key, args...)
}

func (c *Controller) wake() {
	if c == nil || c.wakeCh == nil {
		return
	}
	select {
	case c.wakeCh <- struct{}{}:
	default:
	}
}

func (c *Controller) readMetrics() screenMetrics {
	if c != nil && c.metricsFn != nil {
		return c.metricsFn()
	}
	return screenMetrics{}
}

func (c *Controller) pollDrag() dragPollState {
	if c != nil && c.pollDragFn != nil {
		return c.pollDragFn(c.sonarDragFormat, c.isStagedDrag)
	}
	return dragPollState{}
}

func (c *Controller) fireHaptic(kind hapticKind) {
	if c != nil && c.hapticFn != nil {
		c.hapticFn(kind)
	}
}

func (c *Controller) isReduceMotion() bool {
	if c != nil && c.reduceMotionF != nil {
		return c.reduceMotionF()
	}
	return false
}

// Start creates the hidden native panel and starts monitoring drag and Space events.
func (c *Controller) Start() {
	if c == nil || c.svc == nil || !hudSupported() {
		return
	}
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()

	c.unsub = c.svc.Subscribe(func(ev spacepkg.Event) {
		c.onEvent(ev)
	})

	metrics := c.readMetrics()
	initW := int(hudDragW + 2*hudEarRadius)
	initH := int(hudDragH)
	if metrics.HasNotch {
		initW = int(metrics.NotchWidth + 2*hudEarRadius)
		initH = int(metrics.BarHeight)
	}
	var win *mygo.Window
	if c.tray != nil {
		// On macOS, NewFlyout creates a pure borderless NSPanel (no NSWindowStyleMaskTitled
		// and no NSTitlebarView), avoiding the macOS 26/27 rounded gray bezel behind
		// the transparent outer ear gutters.
		win = mygo.NewFlyout(mygo.FlyoutOptions{
			Tray:         c.tray,
			Width:        initW,
			Height:       initH,
			Hidden:       true,
			Focusable:    false,
			Shadow:       false,
			CornerRadius: 0,
			Content:      ui.View(c.View),
		})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:             "Staging Area",
			Width:             initW,
			Height:            initH,
			UseContentSize:    true,
			BackgroundColor:   "rgba(0, 0, 0, 0)",
			Hidden:            true,
			Frameless:         true,
			Transparent:       true,
			DisableResize:     true,
			DisableMove:       true,
			DisableMinimize:   true,
			DisableMaximize:   true,
			DisableClose:      true,
			DisableFullScreen: true,
			DisableShadow:     true,
			AlwaysOnTop:       true,
			SkipTaskbar:       true,
			Panel:             true,
			CornerRadius:      0,
			Content:           ui.View(c.View),
		})
	}
	if win == nil {
		return
	}
	c.win = win
	configureHUDWindow(win)
	go c.loop()
}

// Close stops timers, event subscriptions, and hides the HUD.
func (c *Controller) Close() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() { close(c.stopCh) })
	if c.unsub != nil {
		c.unsub()
		c.unsub = nil
	}
	if c.win != nil {
		c.win.Hide()
	}
}

// SetLanguage updates localized HUD copy.
func (c *Controller) SetLanguage(lang string) {
	if c == nil || lang == "" {
		return
	}
	c.mu.Lock()
	c.tr = i18n.New(lang)
	c.mu.Unlock()
}

// SetEnabled enables or disables the notch drag-to-stage animation at runtime.
// Disabling immediately hides the panel and ignores drag/Space events.
func (c *Controller) SetEnabled(enabled bool) {
	if c == nil {
		return
	}
	var hide bool
	c.mu.Lock()
	if c.enabled == enabled {
		c.mu.Unlock()
		return
	}
	c.enabled = enabled
	if !enabled {
		c.state = stateHidden
		c.confirmKind = confirmNone
		c.confirmCount = 0
		c.confirmStart = time.Time{}
		c.confirmUntil = time.Time{}
		c.pendingDrop = false
		c.hovering = false
		c.dragSessionActive = false
		c.dragSessionShown = false
		c.lastFrame = hudFrame{}
		if c.shown {
			c.shown = false
			hide = true
		}
	}
	c.mu.Unlock()
	if hide && c.win != nil {
		c.win.Hide()
	}
	c.wake()
}

// NotifyAlreadyStaged triggers the compact "Already in Space" confirmation on
// notched Macs when another Sonar entry point tries to stage duplicate items.
func (c *Controller) NotifyAlreadyStaged() {
	if c == nil {
		return
	}
	c.mu.Lock()
	enabled := c.enabled
	c.mu.Unlock()
	if !enabled {
		return
	}
	metrics := c.readMetrics()
	if !metrics.HasNotch {
		return
	}
	reduce := c.isReduceMotion()
	now := c.now()
	c.mu.Lock()
	c.metrics = metrics
	c.reduceMotion = reduce
	c.enterConfirmLocked(confirmAlready, 0, now)
	c.mu.Unlock()
	c.fireHaptic(hapticSuccess)
	c.wake()
}

func (c *Controller) onEvent(ev spacepkg.Event) {
	if c == nil || ev.Kind != spacepkg.EventAdded || ev.Added <= 0 {
		return
	}
	now := c.now()
	c.mu.Lock()
	skip := !c.enabled || c.pendingDrop || (!c.lastOwnDropAt.IsZero() && now.Sub(c.lastOwnDropAt) <= hudEventDedupWindow)
	c.mu.Unlock()
	if skip {
		return
	}
	metrics := c.readMetrics()
	if !metrics.HasNotch {
		return
	}
	reduce := c.isReduceMotion()
	c.mu.Lock()
	c.metrics = metrics
	c.reduceMotion = reduce
	c.enterConfirmLocked(confirmAdded, ev.Added, now)
	c.mu.Unlock()
	c.fireHaptic(hapticSuccess)
	c.wake()
}

func (c *Controller) loop() {
	timer := time.NewTimer(hudIdlePollInterval)
	defer timer.Stop()
	for {
		active := c.step()
		delay := hudIdlePollInterval
		if active {
			delay = hudActiveTickInterval
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(delay)
		select {
		case <-c.stopCh:
			return
		case <-c.wakeCh:
		case <-timer.C:
		}
	}
}

func (c *Controller) step() bool {
	if c == nil || c.win == nil {
		return false
	}
	c.mu.Lock()
	enabled := c.enabled
	c.mu.Unlock()
	if !enabled {
		return false
	}
	now := c.now()
	drag := c.pollDrag()

	c.mu.Lock()
	prevState := c.state
	wasShown := c.shown
	c.mu.Unlock()

	var (
		metrics screenMetrics
		reduce  bool
	)
	if !wasShown && (prevState == stateConfirming || drag.MouseDown) {
		metrics = c.readMetrics()
		reduce = c.isReduceMotion()
	}

	var (
		show    bool
		hide    bool
		newF    *hudFrame
		inval   bool
		haptic  *hapticKind
		active  bool
		refresh bool
	)

	c.mu.Lock()
	if metrics.HasNotch {
		c.metrics = metrics
		c.reduceMotion = reduce
	}
	haptic, show, hide, newF, inval, active, refresh = c.advanceLocked(now, drag, metrics)
	c.mu.Unlock()

	if refresh {
		// We may have entered stateDragging from stateHidden when metrics hadn't
		// been read yet (no-op safeguard; normally read above).
		m := c.readMetrics()
		if m.HasNotch {
			c.mu.Lock()
			c.metrics = m
			c.mu.Unlock()
		}
	}
	if haptic != nil {
		c.fireHaptic(*haptic)
	}
	if hide {
		c.win.Hide()
	}
	if show && newF != nil {
		setHUDFrame(c.win, *newF)
		c.win.ShowInactive()
		setHUDFrame(c.win, *newF)
		c.win.Invalidate()
		return active
	}
	if newF != nil {
		setHUDFrame(c.win, *newF)
	}
	if inval {
		c.win.Invalidate()
	}
	return active
}

func (c *Controller) advanceLocked(now time.Time, drag dragPollState, freshMetrics screenMetrics) (
	haptic *hapticKind, show, hide bool, newF *hudFrame, inval, active, needRefresh bool,
) {
	// 0. Disabled controller stays dormant and hidden.
	if !c.enabled {
		if c.shown {
			c.shown = false
			c.state = stateHidden
			c.lastFrame = hudFrame{}
			return nil, false, true, nil, false, false, false
		}
		c.state = stateHidden
		return nil, false, false, nil, false, false, false
	}

	// 1. Track system-wide file drag pasteboard transitions.
	if !c.dragBaselineReady {
		c.dragBaselineReady = true
		c.dragBaselineCC = drag.ChangeCount
	}
	if !drag.MouseDown {
		c.dragBaselineCC = drag.ChangeCount
		c.dragSessionActive = false
		c.dragSessionShown = false
		c.hovering = false
		if (c.state == stateDragging || c.state == stateHovering) && !c.pendingDrop && (c.lastDropGuard.IsZero() || now.Sub(c.lastDropGuard) > hudDropGraceWindow) {
			c.state = stateCollapsing
		}
	} else {
		// A new drag begins when changeCount moves past the idle baseline while left button is held.
		if !c.dragSessionActive && drag.ChangeCount != c.dragBaselineCC {
			c.dragSessionActive = true
			c.activeDragCC = drag.ChangeCount
			c.dragSessionShown = false
		}
		if c.dragSessionActive && !c.dragSessionShown && drag.HasFiles {
			if drag.FromStaging {
				// Dragging a tile out of the staging area is not a drop target:
				// suppress the HUD for the whole drag session and collapse any
				// lingering confirmation.
				c.dragSessionShown = true
				c.pendingDrop = false
				c.hovering = false
				if c.state != stateHidden && c.state != stateCollapsing {
					c.state = stateCollapsing
				}
			} else {
				hasNotch := c.metrics.HasNotch
				if !c.shown {
					hasNotch = freshMetrics.HasNotch
					if hasNotch {
						c.metrics = freshMetrics
					}
				}
				if hasNotch {
					c.dragSessionShown = true
					c.pendingDrop = false
					c.state = stateDragging
					c.hovering = false
				}
			}
		}
	}

	// 2. If hidden and nothing wants to display, stay completely dormant.
	if !c.shown && c.state == stateHidden {
		return nil, false, false, nil, false, false, false
	}
	if !c.metrics.HasNotch {
		if c.shown {
			c.shown = false
			c.state = stateHidden
			c.lastFrame = hudFrame{}
			return nil, false, true, nil, false, false, false
		}
		c.state = stateHidden
		return nil, false, false, nil, false, false, false
	}

	// 3. Confirmation hold expiry transitions cleanly to collapse.
	if c.state == stateConfirming && !c.pendingDrop && !c.confirmUntil.IsZero() && !now.Before(c.confirmUntil) {
		c.state = stateCollapsing
	}

	// 4. First visible frame setup.
	if !c.shown {
		if c.state == stateHidden || c.state == stateCollapsing {
			c.state = stateHidden
			return nil, false, false, nil, false, false, false
		}
		c.shown = true
		c.lastStepAt = now
		c.lastFrame = hudFrame{}
		if c.reduceMotion {
			tw, th, tr := c.targetDimsLocked()
			c.animW.set(tw)
			c.animH.set(th)
			c.animRadius.set(tr)
		} else {
			c.animW.set(c.idleBodyWidthLocked())
			c.animH.set(c.barHeightLocked())
			c.animRadius.set(hudIdleRadius)
		}
		f := c.frameForLocked(c.animW.pos, c.animH.pos)
		c.lastFrame = f
		return nil, true, false, &f, true, true, false
	}

	// 5. Advance spring physics toward current state's target size.
	dt := float32(now.Sub(c.lastStepAt).Seconds())
	if dt <= 0 {
		dt = float32(hudActiveTickInterval.Seconds())
	}
	c.lastStepAt = now

	tw, th, tr := c.targetDimsLocked()
	var moving bool
	if c.reduceMotion {
		c.animW.set(tw)
		c.animH.set(th)
		c.animRadius.set(tr)
		moving = false
	} else {
		stiffness, damping := float32(280), float32(22)
		switch c.state {
		case stateCollapsing:
			stiffness, damping = 380, 38
		case stateConfirming:
			stiffness, damping = 240, 19
		}
		m1 := c.animW.step(tw, dt, stiffness, damping)
		m2 := c.animH.step(th, dt, stiffness, damping)
		m3 := c.animRadius.step(tr, dt, stiffness, damping)
		moving = m1 || m2 || m3
	}

	// Add subtle visual bounce expansion on confirmation (skipped under Reduce Motion).
	drawW, drawH := c.animW.pos, c.animH.pos
	if c.state == stateConfirming && !c.reduceMotion {
		scaleX, scaleY := confirmationBounceScale(now.Sub(c.confirmStart))
		drawW *= scaleX
		drawH *= scaleY
		if scaleX != 1 || scaleY != 1 || now.Sub(c.confirmStart) < hudBounceDuration {
			moving = true
		}
	}

	if c.state == stateCollapsing && !moving {
		c.shown = false
		c.state = stateHidden
		c.confirmKind = confirmNone
		c.confirmCount = 0
		c.confirmStart = time.Time{}
		c.confirmUntil = time.Time{}
		c.lastFrame = hudFrame{}
		return nil, false, true, nil, false, false, false
	}

	f := c.frameForLocked(drawW, drawH)
	if f != c.lastFrame {
		c.lastFrame = f
		newF = &f
	}
	return nil, false, false, newF, true, true, false
}

func (c *Controller) enterConfirmLocked(kind confirmKind, count int, now time.Time) {
	c.state = stateConfirming
	c.confirmKind = kind
	c.confirmCount = count
	c.confirmStart = now
	c.hovering = false
	hold := hudConfirmAddedHold
	if kind == confirmAlready {
		hold = hudConfirmAlreadyHold
	}
	c.confirmUntil = now.Add(hold)
}

func (c *Controller) idleBodyWidthLocked() float32 {
	if c.metrics.NotchWidth > 40 {
		return c.metrics.NotchWidth
	}
	return 184
}

func (c *Controller) barHeightLocked() float32 {
	if c.metrics.BarHeight >= 28 {
		return c.metrics.BarHeight
	}
	return hudBarBaseH
}

func (c *Controller) targetDimsLocked() (w, h, r float32) {
	switch c.state {
	case stateDragging:
		w, h, r = hudDragW, hudDragH, hudDragRadius
	case stateHovering:
		w, h, r = hudHoverW, hudHoverH, hudHoverRadius
	case stateConfirming:
		if c.confirmKind == confirmAlready {
			w, h, r = hudAlreadyW, hudAlreadyH, hudConfirmRadius
		} else {
			w, h, r = hudConfirmW, hudConfirmH, hudConfirmRadius
		}
	default:
		w, h, r = c.idleBodyWidthLocked(), c.barHeightLocked(), hudIdleRadius
	}
	if w < c.idleBodyWidthLocked() && c.state != stateHidden && c.state != stateCollapsing {
		w = c.idleBodyWidthLocked()
	}
	return w, h, r
}

func (c *Controller) frameForLocked(bodyW, bodyH float32) hudFrame {
	panelW := int(math.Round(float64(bodyW + 2*hudEarRadius)))
	panelH := int(math.Round(float64(bodyH)))
	if panelW < 1 {
		panelW = 1
	}
	if panelH < 1 {
		panelH = 1
	}
	x := int(math.Round(float64(c.metrics.AppKitX + (c.metrics.ScreenW-float32(panelW))/2)))
	topY := c.metrics.AppKitY + c.metrics.ScreenH
	y := int(math.Round(float64(topY - float32(panelH))))
	return hudFrame{X: x, Y: y, W: panelW, H: panelH}
}

func (c *Controller) reportDropHover(over bool) {
	if c == nil {
		return
	}
	var triggerHaptic bool
	c.mu.Lock()
	if c.state == stateDragging || c.state == stateHovering {
		if over && !c.hovering {
			c.hovering = true
			c.state = stateHovering
			triggerHaptic = true
		} else if !over && c.hovering {
			c.hovering = false
			c.state = stateDragging
		}
	}
	c.mu.Unlock()
	if triggerHaptic {
		c.fireHaptic(hapticAlignment)
		c.wake()
	}
}

func (c *Controller) handleLocalFileDrop(paths []string) {
	if len(paths) == 0 {
		return
	}
	refs := make([]spacepkg.Ref, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		isDir := false
		if fi, err := os.Stat(p); err == nil {
			isDir = fi.IsDir()
		}
		refs = append(refs, spacepkg.Ref{
			HostID: provider.LocalHostID,
			Path:   p,
			Name:   filepath.Base(p),
			IsDir:  isDir,
		})
	}
	c.submitDroppedRefs(refs)
}

func (c *Controller) submitDroppedRefs(refs []spacepkg.Ref) {
	if c == nil || c.svc == nil || len(refs) == 0 {
		return
	}
	now := c.now()
	c.mu.Lock()
	c.pendingDrop = true
	c.lastOwnDropAt = now
	c.lastDropGuard = now
	c.hovering = false
	// Enter confirming right away so the visual bounce starts immediately on release.
	c.enterConfirmLocked(confirmAdded, len(refs), now)
	c.mu.Unlock()
	c.fireHaptic(hapticSuccess)
	c.wake()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		res, err := c.svc.AddRefs(ctx, refs)
		cancel()
		doneAt := c.now()
		c.mu.Lock()
		c.pendingDrop = false
		c.lastOwnDropAt = doneAt
		if err != nil {
			c.state = stateCollapsing
			c.mu.Unlock()
			c.wake()
			return
		}
		if len(res.Added) == 0 {
			c.confirmKind = confirmAlready
			c.confirmCount = 0
			c.confirmUntil = c.confirmStart.Add(hudConfirmAlreadyHold)
		} else {
			c.confirmKind = confirmAdded
			c.confirmCount = len(res.Added)
			c.confirmUntil = c.confirmStart.Add(hudConfirmAddedHold)
		}
		c.mu.Unlock()
		c.wake()
	}()
}

// confirmationBounceScale returns subtle overshoot scale factors (scaleX, scaleY)
// for the drop confirmation rebound: 1.0 -> 1.045 -> 0.975 -> 1.012 -> 1.0.
func confirmationBounceScale(elapsed time.Duration) (float32, float32) {
	if elapsed <= 0 || elapsed >= hudBounceDuration {
		return 1, 1
	}
	t := float64(elapsed) / float64(hudBounceDuration)
	env := math.Exp(-5.5 * t)
	osc := math.Sin(2.2 * math.Pi * t)
	sx := float32(1.0 + 0.045*env*osc)
	sy := float32(1.0 + 0.070*env*osc)
	return sx, sy
}

func easeOutCubic(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	inv := 1 - t
	return 1 - inv*inv*inv
}

func checkDrawProgress(elapsed time.Duration, reduceMotion bool) (circle, mark float32) {
	if reduceMotion {
		return 1, 1
	}
	if elapsed <= 0 {
		return 0, 0
	}
	cT := float32(elapsed) / float32(hudCheckCircleDuration)
	circle = easeOutCubic(cT)
	if elapsed > hudCheckMarkDelay {
		mT := float32(elapsed-hudCheckMarkDelay) / float32(hudCheckMarkDuration)
		mark = easeOutCubic(mT)
	}
	return circle, mark
}

func (c *Controller) confirmLabelLocked() string {
	if c.confirmKind == confirmAlready {
		return c.t("space.hud.already_staged")
	}
	if c.confirmCount > 1 {
		return c.tf("space.hud.added_count", c.confirmCount)
	}
	return c.t("space.hud.added_compact")
}

type hudSnapshot struct {
	state          hudState
	barH           float32
	bottomRadius   float32
	confirmKind    confirmKind
	confirmLabel   string
	dropLabel      string
	circleProgress float32
	markProgress   float32
	reduceMotion   bool
}

func (c *Controller) snapshot() hudSnapshot {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	dropLabel := c.t("space.hud.drop_prompt")
	if c.state == stateHovering {
		dropLabel = c.t("space.hud.drop_release")
	}
	var cp, mp float32
	if c.state == stateConfirming && c.confirmKind == confirmAdded {
		cp, mp = checkDrawProgress(now.Sub(c.confirmStart), c.reduceMotion)
	}
	return hudSnapshot{
		state:          c.state,
		barH:           c.barHeightLocked(),
		bottomRadius:   c.animRadius.pos,
		confirmKind:    c.confirmKind,
		confirmLabel:   c.confirmLabelLocked(),
		dropLabel:      dropLabel,
		circleProgress: cp,
		markProgress:   mp,
		reduceMotion:   c.reduceMotion,
	}
}

func drawNotchShell(painter *ui.Painter, r ui.Rect, bottomR float32) {
	if r.W <= 2*hudEarRadius || r.H <= 0 {
		return
	}
	black := ui.RGBA(0, 0, 0, 1)
	body := ui.Rect{
		X: r.X + hudEarRadius,
		Y: r.Y,
		W: r.W - 2*hudEarRadius,
		H: r.H,
	}
	if bottomR < 0 {
		bottomR = 0
	}
	if bottomR > body.H {
		bottomR = body.H
	}
	painter.FillRadii(body, [4]float32{0, 0, bottomR, bottomR}, black)

	earR := hudEarRadius
	if earR > body.H {
		earR = body.H
	}
	k := quarterCircleKappa
	// Left concave shoulder ear connecting screen top bezel to notch left edge.
	leftEar := new(ui.Path).
		MoveTo(body.X, r.Y+earR).
		CubeTo(body.X, r.Y+earR*(1-k), body.X-earR+earR*k, r.Y, body.X-earR, r.Y).
		LineTo(body.X, r.Y).
		Close()
	painter.FillPath(leftEar, black)

	// Right concave shoulder ear connecting notch right edge to screen top bezel.
	rightX := body.X + body.W
	rightEar := new(ui.Path).
		MoveTo(rightX, r.Y+earR).
		CubeTo(rightX, r.Y+earR*(1-k), rightX+earR-earR*k, r.Y, rightX+earR, r.Y).
		LineTo(rightX, r.Y).
		Close()
	painter.FillPath(rightEar, black)
}

func roundedRectPath(r ui.Rect, rad float32) *ui.Path {
	if rad < 0 {
		rad = 0
	}
	maxR := min(r.W, r.H) / 2
	if rad > maxR {
		rad = maxR
	}
	k := quarterCircleKappa * rad
	x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
	return new(ui.Path).
		MoveTo(x0+rad, y0).
		LineTo(x1-rad, y0).
		CubeTo(x1-rad+k, y0, x1, y0+rad-k, x1, y0+rad).
		LineTo(x1, y1-rad).
		CubeTo(x1, y1-rad+k, x1-rad+k, y1, x1-rad, y1).
		LineTo(x0+rad, y1).
		CubeTo(x0+rad-k, y1, x0, y1-rad+k, x0, y1-rad).
		LineTo(x0, y0+rad).
		CubeTo(x0, y0+rad-k, x0+rad-k, y0, x0+rad, y0).
		Close()
}

func drawCheckGlyph(painter *ui.Painter, r ui.Rect, circleProgress, markProgress float32) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	scale := min(r.W, r.H) / 24
	green := ui.RGBA(52, 211, 153, 1)

	if circleProgress > 0 {
		circle := new(ui.Path).Circle(cx, cy, 10*scale).Cap(ui.RoundCap)
		if circleProgress < 1 {
			circle.Trim(0, circleProgress)
		}
		painter.StrokePath(circle, 2.2*scale, green)
	}
	if markProgress > 0 {
		mark := new(ui.Path).
			MoveTo(cx+(7.8-12)*scale, cy+(12.2-12)*scale).
			LineTo(cx+(10.7-12)*scale, cy+(15.1-12)*scale).
			LineTo(cx+(16.5-12)*scale, cy+(9.3-12)*scale).
			Cap(ui.RoundCap).
			Join(ui.RoundJoin)
		if markProgress < 1 {
			mark.Trim(0, markProgress)
		}
		painter.StrokePath(mark, 2.3*scale, green)
	}
}

func drawInfoGlyph(painter *ui.Painter, r ui.Rect) {
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	scale := min(r.W, r.H) / 24
	blue := ui.RGBA(96, 165, 250, 1)
	ring := new(ui.Path).Circle(cx, cy, 9.5*scale).Cap(ui.RoundCap)
	painter.StrokePath(ring, 2.0*scale, blue.Alpha(0.85))
	dot := new(ui.Path).Circle(cx, cy-3.8*scale, 1.3*scale)
	painter.FillPath(dot, blue)
	stem := new(ui.Path).MoveTo(cx, cy-0.5*scale).LineTo(cx, cy+4.8*scale).Cap(ui.RoundCap)
	painter.StrokePath(stem, 2.1*scale, blue)
}

// View renders the notch-only HUD frame.
func (c *Controller) View(ctx *ui.Context) {
	// mygo's hidden window root defaults its fill to ctx.Theme().Background
	// (dark gray in dark mode, white in light mode), which would paint behind
	// the transparent outer ear gutters. Force it transparent every frame.
	if t := ctx.Theme(); t != nil {
		tr := *t
		tr.Background = ui.Transparent
		ctx.SetTheme(&tr)
	}
	snap := c.snapshot()
	primary := ui.RGBA(255, 255, 255, 0.96)

	root := ui.Column(ctx.Key("spacehud:root")).
		FillWidth().
		FillHeight().
		Padding(0, hudEarRadius, 0, hudEarRadius).
		Background(ui.Transparent).
		Draw(func(painter *ui.Painter, r ui.Rect) {
			drawNotchShell(painter, r, snap.bottomRadius)
		})

	// Register drop targets for both OS local files and remote Sonar DragPayloads.
	fileOver := root.FileDragOver()
	if droppedFiles := root.DroppedFiles(); len(droppedFiles) > 0 {
		c.handleLocalFileDrop(droppedFiles)
	}
	dataOver := false
	if c.sonarDragFormat != "" && c.decodeSonarDrag != nil {
		dropOpts := mygotransfer.DropOptions{
			Formats:    []mygotransfer.Format{mygotransfer.Format(c.sonarDragFormat)},
			Operations: mygotransfer.Copy,
		}
		_, dataOver = ui.DataDragOver(root, dropOpts)
		if drop, ok := ui.DropData(root, dropOpts); ok {
			if raw, err := drop.Data.Read(mygotransfer.Format(c.sonarDragFormat)); err == nil {
				if refs, ok := c.decodeSonarDrag(raw); ok {
					c.submitDroppedRefs(refs)
				}
			}
		}
	}
	c.reportDropHover(fileOver || dataOver)

	root.Children(func() {
		// Reserve the physical camera notch area at the top so content always appears below it.
		ui.Box(ctx.Key("spacehud:notch-spacer")).FillWidth().Height(snap.barH)

		switch snap.state {
		case stateDragging, stateHovering:
			isHover := snap.state == stateHovering
			ringFill := ui.RGBA(255, 255, 255, 0.05)
			ringBorder := ui.RGBA(255, 255, 255, 0.28)
			if isHover {
				ringFill = ui.RGBA(56, 189, 248, 0.14)
				ringBorder = ui.RGBA(56, 189, 248, 0.88)
			}
			ui.Column(ctx.Key("spacehud:drop-pad")).Grow(1).FillWidth().Padding(4, 12, 11, 12).Children(func() {
				ui.Row(ctx.Key("spacehud:drop-ring")).
					Grow(1).
					FillWidth().
					Gap(9).
					PaddingX(14).
					AlignItems(ui.Center).
					Justify(ui.Center).
					Draw(func(painter *ui.Painter, r ui.Rect) {
						path := roundedRectPath(r, 14)
						painter.FillPath(path, ringFill)
						border := roundedRectPath(r, 14).Dash(0, 5, 4)
						strokeW := float32(1.15)
						if isHover {
							strokeW = 1.6
							// Soft outer glow accent on hover.
							painter.StrokePath(roundedRectPath(r, 14), 3.2, ui.RGBA(56, 189, 248, 0.22))
						}
						painter.StrokePath(border, strokeW, ringBorder)
					}).
					Children(func() {
						ui.Image(ctx, theme.AppLogo).Size(22, 22).Fit(ui.Contain).Shrink(0)
						ui.Text(ctx, snap.dropLabel).FontSize(13).FontWeight(600).TextColor(primary).SingleLine()
					})
			})

		case stateConfirming:
			ui.Row(ctx.Key("spacehud:confirm")).
				Grow(1).
				FillWidth().
				Padding(4, 14, 11, 14).
				Gap(10).
				AlignItems(ui.Center).
				Justify(ui.Center).
				Children(func() {
					ui.Box(ctx.Key("spacehud:confirm-icon")).Size(24, 24).Shrink(0).Draw(func(painter *ui.Painter, r ui.Rect) {
						if snap.confirmKind == confirmAlready {
							drawInfoGlyph(painter, r)
						} else {
							drawCheckGlyph(painter, r, snap.circleProgress, snap.markProgress)
						}
					})
					ui.Text(ctx, snap.confirmLabel).FontSize(13).FontWeight(600).TextColor(primary).SingleLine()
				})
		}
	})
}
