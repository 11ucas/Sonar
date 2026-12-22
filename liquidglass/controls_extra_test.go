package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTextFieldTypesSubmitsAndMasksPassword(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	text := ""
	changes := 0
	var submits []string
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			TextField(c, &text, TextFieldOptions{
				Scope: &scope, Label: "Name", Placeholder: "Your name", Width: 300,
				OnChange: func(string) { changes++ },
				OnSubmit: func(v string) { submits = append(submits, v) },
			})
		})
	}
	tt := ui.NewTester(view, 440, 140)
	if err := tt.Click("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Alice")
	if text != "Alice" || changes == 0 {
		t.Fatalf("text = %q changes = %d, want Alice and at least one change", text, changes)
	}
	tt.Key(0, ui.KeyEnter)
	if len(submits) != 1 || submits[0] != "Alice" {
		t.Fatalf("submits = %v, want [Alice]", submits)
	}

	password := ""
	viewPass := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			TextField(c, &password, TextFieldOptions{
				Scope: &scope, Label: "Password", Placeholder: "Secret", Width: 300, Password: true,
			})
		})
	}
	ttPass := ui.NewTester(viewPass, 440, 140)
	info, ok := ttPass.AccessByRole(ui.RoleTextField, "Password")
	if !ok || !info.Password {
		t.Fatalf("password field = (%+v, %v), want Password=true", info, ok)
	}
	if err := ttPass.Click("Password"); err != nil {
		t.Fatal(err)
	}
	ttPass.Type("s3cret")
	if password != "s3cret" {
		t.Fatalf("password = %q, want s3cret", password)
	}

	disabled := "read only"
	viewDisabled := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			TextField(c, &disabled, TextFieldOptions{
				Scope: &scope, Label: "Locked", Width: 300, Disabled: true,
			})
		})
	}
	ttDisabled := ui.NewTester(viewDisabled, 440, 140)
	_ = ttDisabled.Click("Locked")
	ttDisabled.Type("changed")
	if disabled != "read only" {
		t.Fatalf("disabled text field changed to %q", disabled)
	}
}

func TestSearchFieldAutoFocusAndDisabled(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	value := ""
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			SearchField(c, &value, SearchFieldOptions{
				Scope: &scope, Label: "Find", Width: 300, AutoFocus: true,
			})
		})
	}
	tt := ui.NewTester(view, 440, 140)
	tt.Frame()
	info, ok := tt.AccessByRole(ui.RoleTextField, "Find")
	if !ok || !info.Focused {
		t.Fatalf("autofocus search field = (%+v, %v), want Focused=true", info, ok)
	}

	locked := "keep"
	viewLocked := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			SearchField(c, &locked, SearchFieldOptions{
				Scope: &scope, Label: "Locked search", Width: 300, Disabled: true,
			})
		})
	}
	ttLocked := ui.NewTester(viewLocked, 440, 140)
	lockedInfo, ok := ttLocked.AccessByRole(ui.RoleTextField, "Locked search")
	if !ok || !lockedInfo.Disabled {
		t.Fatalf("disabled search field = (%+v, %v), want Disabled=true", lockedInfo, ok)
	}
	_ = ttLocked.Click("Locked search")
	ttLocked.Type("changed")
	if locked != "keep" {
		t.Fatalf("disabled search field changed to %q", locked)
	}
}

func TestSelectLeadingContentHeightAndOpenState(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	value := "apple"
	var openStates []bool
	groups := []SelectGroup{{Options: []SelectOption{
		{Value: "apple", Label: "Apple"},
		{Value: "banana", Label: "Banana"},
	}}}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(420).Children(func() {
			Select(c, &value, groups, SelectOptions{
				Scope: &scope, Label: "Fruit", Width: 300,
				OnOpenChange: func(open bool) { openStates = append(openStates, open) },
				TriggerLeading: func(c *ui.Context, value string) {
					ui.Text(c, "★").TextColor(ui.Hex("#ffcc00"))
				},
			})
		})
	}
	tt := ui.NewTester(view, 480, 260)
	info, ok := tt.AccessByRole(ui.RolePopUpButton, "Fruit")
	if !ok {
		t.Fatal("select trigger not found")
	}
	if info.Bounds.H < 31 || info.Bounds.H > 33 {
		t.Fatalf("default select trigger height = %.1f, want 32", info.Bounds.H)
	}
	if !tt.HasText("★") {
		t.Fatalf("trigger leading content not rendered: %v", tt.Texts())
	}
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(450 * time.Millisecond)
	if len(openStates) == 0 || !openStates[len(openStates)-1] {
		t.Fatalf("open states after opening = %v, want last true", openStates)
	}
	if err := tt.Click("Banana"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if value != "banana" {
		t.Fatalf("value = %q, want banana", value)
	}
	if len(openStates) < 2 || openStates[len(openStates)-1] {
		t.Fatalf("open states after choosing = %v, want ending false", openStates)
	}
}

func TestSelectDisabledStaysClosed(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	value := "apple"
	opens := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(420).Children(func() {
			Select(c, &value, []SelectGroup{{Options: []SelectOption{
				{Value: "apple", Label: "Apple"},
				{Value: "banana", Label: "Banana"},
			}}}, SelectOptions{
				Scope: &scope, Label: "Fruit", Width: 300, Disabled: true,
				OnOpenChange: func(open bool) {
					if open {
						opens++
					}
				},
			})
		})
	}
	tt := ui.NewTester(view, 480, 260)
	_ = tt.Click("Fruit")
	tt.Frame()
	if opens != 0 || tt.HasText("Banana") {
		t.Fatalf("disabled select opened: opens=%d texts=%v", opens, tt.Texts())
	}
}

func TestMenuIconOnlyAndOpenState(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	chosen := ""
	var openStates []bool
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(300).Children(func() {
			Menu(c, "More actions", []MenuItem{
				{Label: "Disable", OnChoose: func() { chosen = "disable" }},
				{Label: "Delete", Danger: true, OnChoose: func() { chosen = "delete" }},
			}, MenuOptions{
				Scope: &scope, Icon: fieldCrossIcon, IconOnly: true, Compact: true,
				OnOpenChange: func(open bool) { openStates = append(openStates, open) },
			})
		})
	}
	tt := ui.NewTester(view, 360, 300)
	if err := tt.Click("More actions"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("menu did not animate opening")
	}
	tt.Advance(450 * time.Millisecond)
	if !tt.HasText("Disable") || !tt.HasText("Delete") {
		t.Fatalf("menu items missing: %v", tt.Texts())
	}
	if len(openStates) == 0 || !openStates[len(openStates)-1] {
		t.Fatalf("open states after opening = %v, want last true", openStates)
	}
	if err := tt.Click("Disable"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if chosen != "disable" {
		t.Fatalf("chosen = %q, want disable", chosen)
	}
	if len(openStates) < 2 || openStates[len(openStates)-1] {
		t.Fatalf("open states after choosing = %v, want ending false", openStates)
	}
}

func TestSwitchAcceptsLocalBindingCopy(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	applied := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			on := applied
			sw := Switch(c, &on, SwitchOptions{Scope: &scope})
			if on != applied {
				applied = on
			}
			sw.Label("Auto")
		})
	}
	tt := ui.NewTester(view, 220, 110)
	info, ok := tt.AccessByRole(ui.RoleSwitch, "Auto")
	if !ok {
		t.Fatal("switch not found")
	}
	b := info.Bounds
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if !applied {
		t.Fatal("clicking switch did not update the local binding copy")
	}
	tt.Advance(300 * time.Millisecond)
	info, ok = tt.AccessByRole(ui.RoleSwitch, "Auto")
	if !ok || !info.Checked {
		t.Fatalf("switch not checked after toggle: %+v", info)
	}
	b = info.Bounds
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if applied {
		t.Fatal("second click did not toggle local binding back off")
	}
}

func TestDefaultControlHeightsAreUnified(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	sel, tab, page := 0, 0, 1
	on := false
	sliderVal := 50.0
	fruit := "apple"
	view := func(c *ui.Context) {
		ui.Box(c).Padding(12).Gap(6).Children(func() {
			Button(c, "Save", ButtonOptions{Scope: &scope})
			Button(c, "Small", ButtonOptions{Scope: &scope, Compact: true})
			Segmented(c, &sel, []string{"Day", "Week"}, SegmentedOptions{Scope: &scope, Label: "Period"})
			TabBar(c, &tab, []Tab{{Label: "One"}, {Label: "Two"}}, TabBarOptions{Scope: &scope, Label: "Tabs"})
			Select(c, &fruit, []SelectGroup{{Options: []SelectOption{{Value: "apple", Label: "Apple"}}}}, SelectOptions{Scope: &scope, Label: "Fruit", Width: 180})
			Menu(c, "Options", []MenuItem{{Label: "One"}}, MenuOptions{Scope: &scope})
			Menu(c, "Compact options", []MenuItem{{Label: "One"}}, MenuOptions{Scope: &scope, Compact: true})
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Toggle")
			Slider(c, &sliderVal, 0, 100, SliderOptions{Scope: &scope, Label: "Level"})
			PageControl(c, &page, 5, PageControlOptions{Scope: &scope, Label: "Pages"})
		})
	}
	tt := ui.NewTester(view, 420, 540)
	check := func(role ui.Role, name string, wantH float32) {
		t.Helper()
		info, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("role=%v name=%q not found", role, name)
		}
		if info.Bounds.H < wantH-0.5 || info.Bounds.H > wantH+0.5 {
			t.Fatalf("role=%v name=%q height = %.1f, want %.0f", role, name, info.Bounds.H, wantH)
		}
	}
	check(ui.RoleButton, "Save", 32)
	check(ui.RoleButton, "Small", 28)
	check(ui.RoleRadioGroup, "Period", 32)
	check(ui.RoleTabList, "Tabs", 32)
	check(ui.RolePopUpButton, "Fruit", 32)
	check(ui.RoleMenuButton, "Options", 32)
	check(ui.RoleMenuButton, "Compact options", 28)
	check(ui.RoleSlider, "Level", 32)
	check(ui.RoleSlider, "Pages", 32)
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "Toggle")
	if !ok || sw.Bounds.W != 40 || sw.Bounds.H != 22 {
		t.Fatalf("switch bounds = (%+v, %v), want 40x22", sw.Bounds, ok)
	}
}

func TestSelectNarrowListKeepsSelectedLabelVisible(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	value := "KB"
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(260).Children(func() {
			Select(c, &value, []SelectGroup{{Options: []SelectOption{
				{Value: "KB", Label: "KB"},
				{Value: "MB", Label: "MB"},
				{Value: "GB", Label: "GB"},
			}}}, SelectOptions{Scope: &scope, Label: "Unit", Width: 84})
		})
	}
	tt := ui.NewTester(view, 320, 260)
	tt.Click("Unit")
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	for _, label := range []string{"KB", "MB", "GB"} {
		info, ok := tt.AccessByRole(ui.RoleOption, label)
		if !ok {
			t.Fatalf("missing option %q: %v", label, tt.Texts())
		}
		if info.Bounds.W < 40 {
			t.Fatalf("option %q bounds = %+v, want readable width", label, info.Bounds)
		}
	}
}
