// Package spacehud renders the macOS Sonar Space notch HUD.
package spacehud

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	hudBarBaseH    float32 = 36
	hudConfirmHold         = 2 * time.Second
	hudHoverDelay          = 120 * time.Millisecond
	hudLeaveDelay          = 200 * time.Millisecond
	hudMaxRows             = 5
	hudRowH        float32 = 34
	hudBodyExtra   float32 = 46
	hudExpandedMin float32 = 420
	hudBottomR     float32 = 18
)

// Options configures the process-wide Sonar Space HUD.
type Options struct {
	Service   *spacepkg.Service
	Language  string
	OpenSpace func()
}

type screenMetrics struct {
	HasNotch      bool
	NotchWidth    float32
	BarHeight     float32
	MenuBarHeight float32
}

// Controller watches Sonar Space changes and renders the notch HUD.
type Controller struct {
	svc *spacepkg.Service
	tr  *i18n.Bundle

	mu           sync.Mutex
	nowFn        func() time.Time
	items        []spacepkg.Item
	active       []spacepkg.Item
	confirmCount int
	confirmUntil time.Time
	hovered      bool
	hoverSince   time.Time
	collapseAt   time.Time
	expanded     bool
	shown        bool
	started      bool
	metrics      screenMetrics
	screenX      float32
	screenY      float32
	screenW      float32
	screenH      float32
	animW        float32
	animH        float32
	lastBounds   mygo.Rectangle

	listScroll ui.ScrollState

	win      *mygo.Window
	unsub    func()
	stopOnce sync.Once
	stopCh   chan struct{}
	openFn   func()
}

// New creates a HUD controller. Start creates the native panel.
func New(opts Options) *Controller {
	lang := opts.Language
	if lang == "" {
		lang = "en"
	}
	return &Controller{
		svc:    opts.Service,
		tr:     i18n.New(lang),
		nowFn:  time.Now,
		stopCh: make(chan struct{}),
		openFn: opts.OpenSpace,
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

// Start creates the floating panel and begins watching for Space events.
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	items, _ := c.svc.List(ctx)
	cancel()
	c.mu.Lock()
	c.items = items
	c.mu.Unlock()

	c.unsub = c.svc.Subscribe(func(ev spacepkg.Event) {
		c.onEvent(ev)
	})

	metrics := readScreenMetrics()
	barH := metrics.BarHeight
	if barH < 24 {
		barH = hudBarBaseH
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:             "Sonar Space",
		Width:             int(metrics.NotchWidth + 2),
		Height:            int(barH),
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
	if win == nil {
		return
	}
	c.win = win
	configureHUDWindow(win)
	go c.loop()
}

// Close stops timers, event subscriptions and hides the HUD.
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

// SetLanguage switches HUD strings.
func (c *Controller) SetLanguage(lang string) {
	if c == nil || lang == "" {
		return
	}
	c.mu.Lock()
	c.tr = i18n.New(lang)
	c.mu.Unlock()
}

func (c *Controller) onEvent(ev spacepkg.Event) {
	if c == nil || c.svc == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	items, err := c.svc.List(ctx)
	cancel()
	if err != nil {
		return
	}
	now := c.now()
	c.mu.Lock()
	c.items = items
	if ev.Kind == spacepkg.EventAdded && ev.Added > 0 {
		c.confirmCount = ev.Added
		c.confirmUntil = now.Add(hudConfirmHold)
	}
	c.mu.Unlock()
	if c.win != nil {
		c.win.Invalidate()
	}
}

func (c *Controller) loop() {
	t := time.NewTicker(33 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-t.C:
			c.step()
		}
	}
}

func sameItems(a, b []spacepkg.Item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
	}
	return true
}

func (c *Controller) step() {
	if c == nil || c.win == nil {
		return
	}
	now := c.now()
	c.mu.Lock()
	wasShown := c.shown
	c.mu.Unlock()

	var (
		metrics screenMetrics
		disp    mygo.Display
	)
	if !wasShown {
		metrics = readScreenMetrics()
		disp = mygo.Screen.PrimaryDisplay()
	}

	var (
		show   bool
		hide   bool
		startR mygo.Rectangle
		newR   *mygo.Rectangle
		inval  bool
	)
	c.mu.Lock()
	group, ok := spacepkg.ActiveBurst(c.items, now, spacepkg.BurstGap, spacepkg.ActiveWindow)
	if !ok {
		if c.shown {
			c.shown = false
			c.expanded = false
			c.hovered = false
			c.hoverSince = time.Time{}
			c.collapseAt = time.Time{}
			c.active = nil
			c.confirmCount = 0
			c.confirmUntil = time.Time{}
			hide = true
		}
		c.mu.Unlock()
		if hide {
			c.win.Hide()
		}
		return
	}
	if !sameItems(c.active, group.Items) {
		c.active = group.Items
		// Newly added items during confirmation keep the confirmation label
		// tied to the add event; later removals fall back to pending count.
		if len(c.active) == 0 {
			c.confirmCount = 0
		}
	}

	if !c.shown {
		c.metrics = metrics
		if disp.Bounds.Width > 0 {
			c.screenX = float32(disp.Bounds.X)
			c.screenY = float32(disp.Bounds.Y)
			c.screenW = float32(disp.Bounds.Width)
			c.screenH = float32(disp.Bounds.Height)
		} else {
			c.screenX, c.screenY, c.screenW, c.screenH = 0, 0, 1440, 900
		}
		barH := c.barHeightLocked()
		if c.metrics.HasNotch {
			c.animW = c.metrics.NotchWidth
		} else {
			c.animW = 72
		}
		c.animH = barH
		c.expanded = false
		c.hovered = false
		c.hoverSince = time.Time{}
		c.collapseAt = time.Time{}
		c.shown = true
		c.lastBounds = mygo.Rectangle{}
		startR = c.frameForLocked(c.animW, c.animH)
		show = true
		c.animW = c.metrics.NotchWidth
		if !c.metrics.HasNotch {
			c.animW = 72
		}
		sy, sh := c.screenY, c.screenH
		c.mu.Unlock()
		setHUDFrame(c.win, startR, sy, sh)
		c.win.ShowInactive()
		setHUDFrame(c.win, startR, sy, sh)
		c.win.Invalidate()
		return
	}

	c.advanceHoverLocked(now)

	tw, th := c.targetSizeLocked(now)
	// Critical-damping-like exponential approach, stable at 30fps.
	aw := c.animW + (tw-c.animW)*0.24
	ah := c.animH + (th-c.animH)*0.24
	if math.Abs(float64(tw-aw)) < 0.35 {
		aw = tw
	}
	if math.Abs(float64(th-ah)) < 0.35 {
		ah = th
	}
	if aw < 1 {
		aw = 1
	}
	if ah < 1 {
		ah = 1
	}
	c.animW, c.animH = aw, ah
	r := c.frameForLocked(aw, ah)
	if r != c.lastBounds {
		c.lastBounds = r
		newR = &r
	}
	inval = true
	sy, sh := c.screenY, c.screenH
	c.mu.Unlock()

	if hide {
		c.win.Hide()
	}
	if show {
		setHUDFrame(c.win, startR, sy, sh)
		c.win.ShowInactive()
	}
	if newR != nil && !show {
		setHUDFrame(c.win, *newR, sy, sh)
	}
	if inval {
		c.win.Invalidate()
	}
}

// advanceHoverLocked applies the hover intent / leave-grace timers.
func (c *Controller) advanceHoverLocked(now time.Time) {
	if c.hovered {
		if c.hoverSince.IsZero() {
			c.hoverSince = now
			c.collapseAt = time.Time{}
		}
		if !c.expanded && now.Sub(c.hoverSince) >= hudHoverDelay {
			c.expanded = true
			c.collapseAt = time.Time{}
		}
		if c.expanded {
			c.collapseAt = time.Time{}
		}
		return
	}
	c.hoverSince = time.Time{}
	if !c.expanded {
		return
	}
	if c.collapseAt.IsZero() {
		c.collapseAt = now.Add(hudLeaveDelay)
	} else if !now.Before(c.collapseAt) {
		c.expanded = false
		c.collapseAt = time.Time{}
	}
}

func (c *Controller) barHeightLocked() float32 {
	h := c.metrics.BarHeight
	if h < 24 {
		h = hudBarBaseH
	}
	return h
}

func (c *Controller) frameForLocked(w, h float32) mygo.Rectangle {
	iw := int(math.Round(float64(w)))
	ih := int(math.Round(float64(h)))
	if iw < 1 {
		iw = 1
	}
	if ih < 1 {
		ih = 1
	}
	x := int(math.Round(float64(c.screenX+c.screenW/2) - float64(iw)/2))
	y := int(math.Round(float64(c.screenY)))
	if !c.metrics.HasNotch {
		top := c.metrics.MenuBarHeight + 6
		if top < 6 {
			top = 6
		}
		y += int(math.Round(float64(top)))
	}
	return mygo.Rectangle{X: x, Y: y, Width: iw, Height: ih}
}

func textWidth(s string, fontSize float32) float32 {
	var w float32
	for _, r := range s {
		switch {
		case r > 0x2E80: // CJK and full-width punctuation
			w += fontSize
		case r == ' ':
			w += fontSize * 0.32
		case r == 'i' || r == 'l' || r == '.' || r == ',' || r == '!' || r == '|':
			w += fontSize * 0.32
		case r >= 'A' && r <= 'Z':
			w += fontSize * 0.68
		default:
			w += fontSize * 0.56
		}
	}
	return w
}

func (c *Controller) rightLabelLocked(now time.Time) (string, bool) {
	if c.confirmCount > 0 && now.Before(c.confirmUntil) {
		if c.confirmCount == 1 {
			return c.tf("space.hud.added_one"), true
		}
		return c.tf("space.hud.added_many", c.confirmCount), true
	}
	if len(c.active) == 1 {
		return c.t("space.hud.pending_one"), false
	}
	return c.tf("space.hud.pending", len(c.active)), false
}

func (c *Controller) targetSizeLocked(now time.Time) (float32, float32) {
	label, _ := c.rightLabelLocked(now)
	leftW := float32(10+16+6+10) + textWidth("Sonar Space", 12.5)
	rightW := textWidth(label, 12.5) + 28
	barH := c.barHeightLocked()
	var baseW float32
	if c.metrics.HasNotch {
		side := leftW
		if rightW > side {
			side = rightW
		}
		baseW = c.metrics.NotchWidth + 2*side
		if baseW < c.metrics.NotchWidth+120 {
			baseW = c.metrics.NotchWidth + 120
		}
	} else {
		baseW = leftW + rightW + 10
		if baseW < 240 {
			baseW = 240
		}
	}
	if !c.expanded || len(c.active) == 0 {
		return baseW, barH
	}
	rows := len(c.active)
	if rows > hudMaxRows {
		rows = hudMaxRows
	}
	bodyH := float32(rows)*hudRowH + hudBodyExtra
	w := baseW
	if w < hudExpandedMin {
		w = hudExpandedMin
	}
	return w, barH + bodyH
}

// reportHover is called from View with the root hover state.
func (c *Controller) reportHover(hovered bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if hovered == c.hovered {
		return
	}
	now := c.now()
	c.hovered = hovered
	if hovered {
		c.hoverSince = now
		c.collapseAt = time.Time{}
	} else {
		c.hoverSince = time.Time{}
		if c.expanded {
			c.collapseAt = now.Add(hudLeaveDelay)
		}
	}
}

func (c *Controller) triggerOpen() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.expanded = false
	c.hovered = false
	c.hoverSince = time.Time{}
	c.collapseAt = time.Time{}
	c.confirmUntil = time.Time{}
	c.confirmCount = 0
	c.mu.Unlock()
	if c.openFn != nil {
		go c.openFn()
	}
	if c.win != nil {
		c.win.Invalidate()
	}
}

type hudViewSnapshot struct {
	w, h        float32
	barH        float32
	hasNotch    bool
	notchW      float32
	expanded    bool
	rightText   string
	openText    string
	items       []spacepkg.Item
	listHeight  float32
	rowsVisible int
}

func (c *Controller) snapshot() hudViewSnapshot {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	label, _ := c.rightLabelLocked(now)
	notch := c.metrics.HasNotch
	// A panel flush with the screen top is notch-attached even when KVC does
	// not expose the auxiliary areas; it must keep square top corners.
	if !notch && c.shown && c.lastBounds.Y <= int(c.screenY)+1 && c.metrics.BarHeight <= 48 {
		notch = true
	}
	snap := hudViewSnapshot{
		w:         c.animW,
		h:         c.animH,
		barH:      c.barHeightLocked(),
		hasNotch:  notch,
		notchW:    c.metrics.NotchWidth,
		expanded:  c.expanded && len(c.active) > 0,
		rightText: label,
		openText:  c.t("space.hud.open"),
	}
	if snap.expanded {
		snap.items = append([]spacepkg.Item(nil), c.active...)
		snap.rowsVisible = len(snap.items)
		if snap.rowsVisible > hudMaxRows {
			snap.rowsVisible = hudMaxRows
		}
		snap.listHeight = float32(snap.rowsVisible) * hudRowH
	}
	return snap
}

// hudRadii returns [top-left, top-right, bottom-right, bottom-left].
// A notch-attached HUD grows out of the physical notch: its top edge stays
// square and flush with the screen, while only the lower corners are rounded.
func hudRadii(hasNotch, expanded bool, bottom float32) [4]float32 {
	if hasNotch {
		return [4]float32{0, 0, bottom, bottom}
	}
	return [4]float32{bottom, bottom, bottom, bottom}
}

// View renders the HUD native UI frame.
func (c *Controller) View(ctx *ui.Context) {
	snap := c.snapshot()
	primary := ui.RGBA(255, 255, 255, 0.96)
	accent := ui.RGBA(125, 184, 255, 1)

	rootW := snap.w
	if rootW < 1 {
		rootW = 1
	}
	barH := snap.barH
	bottomRadius := hudBottomR
	if !snap.expanded {
		bottomRadius = 15
	}
	radii := hudRadii(snap.hasNotch, snap.expanded, bottomRadius)

	root := ui.Column(ctx.Key("spacehud:root")).FillWidth().FillHeight().Background(ui.Transparent)
	root = root.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.FillRadii(r, radii, ui.RGBA(0, 0, 0, 0.98))
	})

	root.Children(func() {
		ui.Row(ctx.Key("spacehud:bar")).FillWidth().Height(barH).AlignItems(ui.Center).ClipX().Children(func() {
			brand := func() {
				ui.Image(ctx, theme.AppLogo).Size(16, 16).Fit(ui.Contain)
				ui.Text(ctx, "Sonar Space").FontSize(12.5).FontWeight(600).TextColor(primary).SingleLine()
			}
			status := func() {
				ui.Text(ctx, snap.rightText).FontSize(12.5).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.9)).SingleLine().TruncateMiddle()
			}
			if snap.hasNotch {
				notchW := snap.notchW
				if notchW < 1 {
					notchW = 180
				}
				side := (rootW - notchW) / 2
				if side < 0 {
					side = 0
				}
				ui.Row(ctx.Key("spacehud:left-wing")).Width(side).Height(barH).Justify(ui.End).AlignItems(ui.Center).ClipX().Children(func() {
					ui.Row(ctx.Key("spacehud:left-inner")).Height(barH).Padding(0, 10).Gap(6).AlignItems(ui.Center).Children(brand)
				})
				ui.Box(ctx.Key("spacehud:notch-gap")).Width(notchW).Height(barH)
				ui.Row(ctx.Key("spacehud:right-wing")).Grow(1).Shrink(1).MinWidth(0).Height(barH).Justify(ui.Start).AlignItems(ui.Center).ClipX().Children(func() {
					ui.Row(ctx.Key("spacehud:right-inner")).Height(barH).Padding(0, 10).AlignItems(ui.Center).Children(status)
				})
			} else {
				ui.Row(ctx.Key("spacehud:left")).Height(barH).Padding(0, 14, 0, 10).Gap(6).AlignItems(ui.Center).Children(brand)
				ui.Box(ctx.Key("spacehud:spacer")).Grow(1).Height(barH)
				ui.Row(ctx.Key("spacehud:right")).Height(barH).Padding(0, 14, 0, 10).AlignItems(ui.Center).Children(status)
			}
		})

		if snap.expanded && len(snap.items) > 0 {
			ui.Column(ctx.Key("spacehud:body")).FillWidth().Padding(2, 10, 8, 10).Gap(2).Children(func() {
				ui.Scroll(ctx.Key("spacehud:list")).FillWidth().Height(snap.listHeight).Children(func() {
					ui.Column(ctx.Key("spacehud:list-col")).FillWidth().Gap(2).Children(func() {
						for i, it := range snap.items {
							icon := theme.IconFile
							if it.IsDir {
								icon = theme.IconFolder
							} else if it.Kind == spacepkg.KindManaged {
								icon = theme.IconArchive
							}
							ui.Row(ctx.Key(fmt.Sprintf("spacehud:row:%d:%s", i, it.ID))).FillWidth().Height(hudRowH - 2).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(8).Children(func() {
								ui.Icon(ctx, icon).Size(15, 15).TextColor(ui.RGBA(255, 255, 255, 0.78))
								ui.Text(ctx, it.Name).FontSize(12.5).TextColor(primary).SingleLine().TruncateMiddle().Grow(1).Shrink(1).MinWidth(0)
							})
						}
					})
				})
				ui.Row(ctx.Key("spacehud:footer")).FillWidth().Height(28).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					btn := ui.Row(ctx.Key("spacehud:open")).Height(26).PaddingX(12).Radius(99).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
						Role(ui.RoleButton).Label(snap.openText)
					if btn.Hovered() {
						btn.Background(ui.RGBA(255, 255, 255, 0.12))
					}
					btn.Children(func() {
						ui.Text(ctx, snap.openText).FontSize(12.5).FontWeight(600).TextColor(accent).SingleLine()
					})
					if btn.Clicked() {
						c.triggerOpen()
					}
				})
			})
		}
	})

	c.reportHover(root.Hovered())
}
