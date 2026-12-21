package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestComposerSendsTrimsAndClears(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	msg := ""
	sent := []string{}
	changes := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(420).Children(func() {
			Composer(c, &msg, ComposerOptions{
				Scope: &scope, Label: "Message", Placeholder: "Write a message", Width: 360,
				OnChange: func(string) { changes++ },
				OnSend:   func(v string) { sent = append(sent, v) },
			})
		})
	}
	tt := ui.NewTester(view, 480, 140)
	_ = tt.Click("Send")
	if len(sent) != 0 || msg != "" {
		t.Fatalf("empty composer sent: sent=%v msg=%q", sent, msg)
	}
	if err := tt.Click("Message"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  hello world  ")
	if msg != "  hello world  " {
		t.Fatalf("message = %q", msg)
	}
	tt.Key(0, ui.KeyEnter)
	if len(sent) != 1 || sent[0] != "hello world" {
		t.Fatalf("sent = %v, want [hello world]", sent)
	}
	if msg != "" {
		t.Fatalf("message not cleared: %q", msg)
	}
	if changes == 0 {
		t.Fatal("OnChange did not run")
	}
	if err := tt.Click("Message"); err != nil {
		t.Fatal(err)
	}
	tt.Type("second")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 2 || sent[1] != "second" || msg != "" {
		t.Fatalf("sent = %v msg = %q", sent, msg)
	}
}

func TestComposerDisabled(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	msg := "draft"
	sent := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			Composer(c, &msg, ComposerOptions{
				Scope: &scope, Label: "Message", Width: 320, Disabled: true,
				OnSend: func(string) { sent++ },
			})
		})
	}
	tt := ui.NewTester(view, 420, 120)
	_ = tt.Click("Send")
	if sent != 0 || msg != "draft" {
		t.Fatalf("disabled composer changed: sent=%d msg=%q", sent, msg)
	}
}

func TestColorPickerWheelPointerAndCommit(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	value := "#007aff"
	changes := []string{}
	commits := []string{}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(30).Children(func() {
			ColorPicker(c, &value, ColorPickerOptions{
				Scope: &scope, Label: "Color", Size: 240,
				OnChange: func(v string) { changes = append(changes, v) },
				OnCommit: func(v string) { commits = append(commits, v) },
			})
		})
	}
	tt := ui.NewTester(view, 320, 320)
	rect, ok := tt.Find("Color")
	if !ok {
		t.Fatal("color picker not found")
	}
	cx, cy := rect.X+120, rect.Y+120
	// Clicking the centre picks zero saturation at full value: white.
	tt.ClickAt(cx, cy)
	if value != "#ffffff" {
		t.Fatalf("center color = %q, want #ffffff", value)
	}
	if len(commits) != 1 || commits[0] != "#ffffff" {
		t.Fatalf("commits = %v, want [#ffffff]", commits)
	}
	// Clicking at 90% saturation on the right gives a red hue.
	tt.ClickAt(cx+108, cy)
	want := cpHsvToHex(0, 0.9, 1)
	if value != want {
		t.Fatalf("right color = %q, want %q", value, want)
	}
	// Drag from the centre up to the top at 90% saturation: a blue-ish hue,
	// lift animation running while pressed, and a commit on release.
	tt.Press(cx, cy)
	tt.Move(cx, cy-108)
	tt.Advance(300 * time.Millisecond)
	pressed := value
	wantTop := cpHsvToHex(270, 0.9, 1)
	if pressed != wantTop {
		t.Fatalf("drag color = %q, want %q", pressed, wantTop)
	}
	tt.Release(cx, cy-108)
	tt.Advance(400 * time.Millisecond)
	if len(commits) == 0 || commits[len(commits)-1] != wantTop {
		t.Fatalf("commits = %v, last want %q", commits, wantTop)
	}
	if len(changes) < 3 {
		t.Fatalf("OnChange calls = %d, want several", len(changes))
	}
}

func TestColorPickerKeyboardAndDisabled(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	value := "#007aff"
	commits := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(30).Children(func() {
			ColorPicker(c, &value, ColorPickerOptions{
				Scope: &scope, Label: "Color", Size: 180,
				OnCommit: func(string) { commits++ },
			})
		})
	}
	tt := ui.NewTester(view, 260, 260)
	rect, _ := tt.Find("Color")
	cx, cy := rect.X+90, rect.Y+90
	// Pick at hue 210 degrees, 80% saturation (away from the eased primary
	// hues so a one degree arrow step changes the rounded hex value).
	tt.ClickAt(cx-62.35, cy-36)
	before := value
	tt.Key(0, ui.KeyRight)
	if value == before {
		t.Fatalf("arrow right did not change color from %q", before)
	}
	if commits == 0 {
		t.Fatal("keyboard change did not commit on key up")
	}
	prev := value
	tt.Key(ui.Shift, ui.KeyRight)
	if value == prev {
		t.Fatalf("shift+right did not change color from %q", prev)
	}

	disabledValue := "#123456"
	view2 := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(30).Children(func() {
			ColorPicker(c, &disabledValue, ColorPickerOptions{Scope: &scope, Label: "Disabled color", Size: 120, Disabled: true})
		})
	}
	tt2 := ui.NewTester(view2, 200, 200)
	r2, _ := tt2.Find("Disabled color")
	tt2.ClickAt(r2.X+60, r2.Y+60)
	if disabledValue != "#123456" {
		t.Fatalf("disabled picker changed color to %q", disabledValue)
	}
}
