package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestHighlightFollowsPointer(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#101820")).Padding(20).Children(func() {
			ui.Box(c).Size(200, 120).Radius(20).Background(ui.RGB(0, 0, 0)).Children(func() {
				Highlight(c, HighlightOptions{Scope: &scope})
			})
		})
	}
	tt := ui.NewTester(view, 240, 160)
	at := func(x, y int) uint8 {
		img := tt.Image()
		o := img.PixOffset(x, y)
		return img.Pix[o]
	}
	before := at(60, 50)
	tt.Move(60, 50)
	tt.Advance(400 * time.Millisecond)
	after := at(60, 50)
	if after <= before+8 {
		t.Fatalf("highlight did not brighten under pointer: before=%d after=%d", before, after)
	}
	// Moving away fades the highlight back out.
	tt.Move(235, 155)
	tt.Advance(600 * time.Millisecond)
	gone := at(60, 50)
	if gone > before+4 {
		t.Fatalf("highlight did not fade out: before=%d gone=%d", before, gone)
	}
}

func TestPressedThumbOpensIntoClearGlass(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	v := 50.0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(220, 40, 40)).Padding(30).Width(320).Children(func() {
			Slider(c, &v, 0, 100, SliderOptions{Scope: &scope, Label: "Level"})
		})
	}
	tt := ui.NewTester(view, 360, 120)
	rect, ok := tt.Find("Level")
	if !ok {
		t.Fatal("slider not found")
	}
	cx := rect.X + 24 + (rect.W-48)*0.5
	cy := rect.Y + rect.H/2
	at := func() [4]uint8 {
		img := tt.Image()
		o := img.PixOffset(int(cx), int(cy))
		return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
	}
	rest := at()
	tt.Move(cx, cy)
	tt.Advance(400 * time.Millisecond)
	tt.Press(cx, cy)
	tt.Advance(700 * time.Millisecond)
	pressed := at()
	// At rest the thumb is nearly solid white (green high); while pressed it
	// must open into transparent glass so the red backdrop reads through.
	if pressed[1] >= rest[1]-40 {
		t.Fatalf("pressed thumb did not become transparent: rest=%v pressed=%v", rest, pressed)
	}
}

func TestPressedThumbGrows(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	v := 50.0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(220, 40, 40)).Padding(30).Width(320).Children(func() {
			Slider(c, &v, 0, 100, SliderOptions{Scope: &scope, Label: "Level"})
		})
	}
	tt := ui.NewTester(view, 360, 120)
	rect, _ := tt.Find("Level")
	cx := rect.X + 24 + (rect.W-48)*0.5
	cy := rect.Y + rect.H/2
	px, py := int(cx)+18, int(cy)
	at := func() [4]uint8 {
		img := tt.Image()
		o := img.PixOffset(px, py)
		return [4]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3]}
	}
	restOut := at()
	tt.Move(cx, cy)
	tt.Advance(400 * time.Millisecond)
	tt.Press(cx, cy)
	tt.Advance(700 * time.Millisecond)
	pressedOut := at()
	if pressedOut == restOut {
		t.Fatalf("pressed thumb did not grow over the backdrop: rest=%v pressed=%v", restOut, pressedOut)
	}
}

func TestButtonPressSpringsAndSettles(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(30).Children(func() {
			Button(c, "Press me", ButtonOptions{Scope: &scope, Prominent: true})
		})
	}
	tt := ui.NewTester(view, 220, 120)
	rect, ok := tt.Find("Press me")
	if !ok {
		t.Fatal("button not found")
	}
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Move(cx, cy)
	tt.Advance(300 * time.Millisecond)
	idle := tt.Image()
	tt.Press(cx, cy)
	tt.Advance(80 * time.Millisecond)
	pressed := tt.Image()
	if !tt.FramePending() {
		t.Fatal("button press did not animate")
	}
	if string(idle.Pix) == string(pressed.Pix) {
		t.Fatal("button did not change shape or highlight while pressed")
	}
	tt.Release(cx, cy)
	tt.Advance(800 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("button animation did not settle")
	}
}

func TestControlsAnimatePressAndSettle(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	on := false
	value := 50.0
	sel := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(24).Gap(14).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Toggle")
			Slider(c, &value, 0, 100, SliderOptions{Scope: &scope, Label: "Level"})
			Segmented(c, &sel, []string{"One", "Two", "Three"}, SegmentedOptions{Scope: &scope})
		})
	}
	tt := ui.NewTester(view, 360, 220)
	if err := tt.Click("Toggle"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("switch did not animate after click")
	}
	tt.Advance(900 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("switch animation did not settle")
	}
	if err := tt.Click("Level"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("slider did not animate after click")
	}
	tt.Advance(900 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("slider animation did not settle")
	}
	if err := tt.Click("Two"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("segmented lens did not animate after click")
	}
	tt.Advance(900 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("segmented lens animation did not settle")
	}
}

func TestPressAnimationSkippedWithReducedMotion(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	scope.ReduceMotion = true
	on := false
	value := 30.0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Gap(14).Children(func() {
			Button(c, "Go", ButtonOptions{Scope: &scope})
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Toggle")
			Slider(c, &value, 0, 100, SliderOptions{Scope: &scope, Label: "Level"})
		})
	}
	tt := ui.NewTester(view, 320, 220)
	if err := tt.Click("Toggle"); err != nil {
		t.Fatal(err)
	}
	if tt.FramePending() {
		t.Fatal("switch animated under reduced motion")
	}
	if err := tt.Click("Level"); err != nil {
		t.Fatal(err)
	}
	if tt.FramePending() {
		t.Fatal("slider animated under reduced motion")
	}
}
