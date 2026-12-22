package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestButtonClickedAndProminent(t *testing.T) {
	clicks := 0
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Gap(8).Children(func() {
			if Button(c, "Save", ButtonOptions{Scope: &scope, Prominent: true}).Clicked() {
				clicks++
			}
			Button(c, "Cancel", ButtonOptions{Scope: &scope})
		})
	}
	tt := ui.NewTester(view, 240, 160)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if clicks != 1 {
		t.Fatalf("clicks = %d, want 1", clicks)
	}
}

func TestSwitchTogglesAndAnimates(t *testing.T) {
	on := false
	scope := NewScope(DefaultTheme(false))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Enable glass")
		})
	}
	tt := ui.NewTester(view, 200, 100)
	if err := tt.Click("Enable glass"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if !on {
		t.Fatalf("switch did not turn on")
	}
	if err := tt.Click("Enable glass"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	if on {
		t.Fatalf("switch did not turn off")
	}
}

func TestSwitchReducedMotion(t *testing.T) {
	on := false
	scope := NewScope(DefaultTheme(false))
	scope.ReduceMotion = true
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Motion")
		})
	}
	tt := ui.NewTester(view, 200, 100)
	if err := tt.Click("Motion"); err != nil {
		t.Fatal(err)
	}
	if !on {
		t.Fatal("switch did not toggle under reduced motion")
	}
	if tt.FramePending() {
		t.Fatal("switch kept animating under reduced motion")
	}
}

func TestSliderClickAndKeyboard(t *testing.T) {
	v := 40.0
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(300).Children(func() {
			Slider(c, &v, 0, 100, SliderOptions{Scope: &scope, Label: "Volume"})
		})
	}
	tt := ui.NewTester(view, 340, 100)
	rect, ok := tt.Find("Volume")
	if !ok {
		t.Fatal("slider not found")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	if v < 40 || v > 60 {
		t.Fatalf("value after center click = %v, want near 50", v)
	}
	if err := tt.Click("Volume"); err != nil {
		t.Fatal(err)
	}
	before := v
	tt.Key(0, ui.KeyRight)
	if v <= before {
		t.Fatalf("arrow right did not increase value: %v -> %v", before, v)
	}
}

func TestSegmentedChoosesAndMovesLens(t *testing.T) {
	sel := 0
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(320).Children(func() {
			Segmented(c, &sel, []string{"Day", "Week", "Month"}, SegmentedOptions{Scope: &scope, Label: "Period"})
		})
	}
	tt := ui.NewTester(view, 380, 120)
	if err := tt.Click("Week"); err != nil {
		t.Fatal(err)
	}
	if sel != 1 {
		t.Fatalf("selected = %d, want 1", sel)
	}
	tt.Advance(400 * time.Millisecond)
	if err := tt.Click("Month"); err != nil {
		t.Fatal(err)
	}
	if sel != 2 {
		t.Fatalf("selected = %d, want 2", sel)
	}
}

func TestTabBarClickAndDrag(t *testing.T) {
	sel := 0
	scope := NewScope(DefaultTheme(true))
	tabs := []Tab{{Label: "Home"}, {Label: "Search"}, {Label: "Library"}}
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(360).Children(func() {
			TabBar(c, &sel, tabs, TabBarOptions{Scope: &scope, Label: "Tabs"})
		})
	}
	tt := ui.NewTester(view, 420, 140)
	rect, ok := tt.Find("Tabs")
	if !ok {
		t.Fatal("tab bar not found")
	}
	// Click a tab normally.
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err)
	}
	if sel != 1 {
		t.Fatalf("selected after click = %d, want 1", sel)
	}
	tt.Advance(500 * time.Millisecond)

	// Drag the lens from the selected tab to the last tab.
	innerW := rect.W - 6
	segW := innerW / 3
	startX := rect.X + 3 + segW*(float32(sel)+0.5)
	endX := rect.X + 3 + segW*(2+0.5)
	cy := rect.Y + rect.H/2
	tt.Press(startX, cy)
	tt.Move(startX+segW*0.5, cy)
	tt.Move(endX, cy)
	tt.Release(endX, cy)
	tt.Advance(500 * time.Millisecond)
	if sel != 2 {
		t.Fatalf("selected after drag = %d, want 2", sel)
	}
}

func TestTabBarDragPastEndStretchesAndSpringsBack(t *testing.T) {
	sel := 0
	scope := NewScope(DefaultTheme(false))
	tabs := []Tab{{Label: "One"}, {Label: "Two"}}
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(260).Children(func() {
			TabBar(c, &sel, tabs, TabBarOptions{Scope: &scope, Label: "Bar"})
		})
	}
	tt := ui.NewTester(view, 320, 120)
	rect, _ := tt.Find("Bar")
	innerW := rect.W - 6
	segW := innerW / 2
	startX := rect.X + 3 + segW*0.5
	cy := rect.Y + rect.H/2
	tt.Press(startX, cy)
	tt.Move(rect.X+rect.W+30, cy)
	if sel != 0 {
		t.Fatalf("selection changed while dragging: %d", sel)
	}
	tt.Release(rect.X+rect.W+30, cy)
	tt.Advance(600 * time.Millisecond)
	if sel != 1 {
		t.Fatalf("selected after overscroll drag = %d, want 1", sel)
	}
}

func TestToolbarButtonsAndSeparator(t *testing.T) {
	clicked := ""
	scope := NewScope(DefaultTheme(true))
	items := []ToolbarItem{
		{Label: "Back", OnClick: func() { clicked = "back" }},
		{Separator: true},
		{Spacer: true},
		{Label: "More", OnClick: func() { clicked = "more" }},
	}
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Width(360).Children(func() {
			Toolbar(c, items, ToolbarOptions{Scope: &scope, Label: "Actions"})
		})
	}
	tt := ui.NewTester(view, 420, 120)
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	if clicked != "back" {
		t.Fatalf("clicked = %q, want back", clicked)
	}
	if err := tt.Click("More"); err != nil {
		t.Fatal(err)
	}
	if clicked != "more" {
		t.Fatalf("clicked = %q, want more", clicked)
	}
}

func TestMenuChoosesItemAndSubmenu(t *testing.T) {
	chosen := ""
	scope := NewScope(DefaultTheme(true))
	items := []MenuItem{
		{Label: "Rename", OnChoose: func() { chosen = "rename" }},
		{Label: "Sort", Submenu: []MenuItem{
			{Label: "Name", OnChoose: func() { chosen = "name" }},
			{Label: "Size", OnChoose: func() { chosen = "size" }},
		}},
		{Separator: true},
		{Label: "Delete", Danger: true, OnChoose: func() { chosen = "delete" }},
	}
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Children(func() {
			Menu(c, "Options", items, MenuOptions{Scope: &scope})
		})
	}
	tt := ui.NewTester(view, 320, 240)
	if err := tt.Click("Options"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("menu did not animate opening")
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Rename") {
		t.Fatalf("menu did not open, texts = %v", tt.Texts())
	}
	if err := tt.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	if chosen != "rename" {
		t.Fatalf("chosen = %q, want rename", chosen)
	}
	tt.Advance(600 * time.Millisecond)
	// Open again and pick a submenu item.
	if err := tt.Click("Options"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if err := tt.Click("Sort"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Size"); err != nil {
		t.Fatal(err)
	}
	if chosen != "size" {
		t.Fatalf("chosen = %q, want size", chosen)
	}
}

func TestContextMenuOpensOnRightClick(t *testing.T) {
	chosen := ""
	scope := NewScope(DefaultTheme(false))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Children(func() {
			row := ui.Box(c).Padding(8, 12).Radius(8).Background(ui.Hex("#1c4e80")).Children(func() {
				ui.Text(c, "Report.txt")
			})
			ContextMenu(c, row, []MenuItem{
				{Label: "Open", OnChoose: func() { chosen = "open" }},
				{Label: "Archive", OnChoose: func() { chosen = "archive" }},
			}, ContextMenuOptions{Scope: &scope})
		})
	}
	tt := ui.NewTester(view, 320, 240)
	if err := tt.RightClick("Report.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Archive") {
		t.Fatalf("context menu did not open, texts = %v", tt.Texts())
	}
	if err := tt.Click("Archive"); err != nil {
		t.Fatal(err)
	}
	if chosen != "archive" {
		t.Fatalf("chosen = %q, want archive", chosen)
	}
}

func TestDialogActionsClose(t *testing.T) {
	open := true
	clicked := false
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			Dialog(c, &open, DialogOptions{
				Scope:       &scope,
				Title:       "Delete file?",
				Description: "This cannot be undone.",
				Body: func() {
					ui.Text(c, "report.txt").FontSize(13)
				},
				Actions: []DialogAction{
					{Label: "Cancel"},
					{Label: "Delete", Danger: true, OnClick: func() { clicked = true }},
				},
			})
		})
	}
	tt := ui.NewTester(view, 480, 320)
	if !tt.HasText("Delete file?") {
		t.Fatalf("dialog not shown, texts = %v", tt.Texts())
	}
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	if clicked != true || open {
		t.Fatalf("clicked=%v open=%v, want clicked=true open=false", clicked, open)
	}
}

func TestPopoverOpensAndCloses(t *testing.T) {
	open := false
	scope := NewScope(DefaultTheme(false))
	view := func(c *ui.Context) {
		ui.Box(c).Padding(24).Children(func() {
			btn := Button(c, "Info", ButtonOptions{Scope: &scope})
			if btn.Clicked() {
				open = !open
			}
			Popover(c, btn, &open, PopoverOptions{
				Scope: &scope,
				Title: "Details",
				Content: func() {
					ui.Text(c, "Popover body")
				},
			})
		})
	}
	tt := ui.NewTester(view, 420, 260)
	if tt.HasText("Popover body") {
		t.Fatal("popover shown before opening")
	}
	if err := tt.Click("Info"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Popover body") {
		t.Fatalf("popover did not open, texts = %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if open {
		t.Fatal("Escape did not close popover")
	}
}

func TestGroupAndHighlightRender(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(24).Children(func() {
			g := Group(c, GroupOptions{Scope: &scope})
			ui.Row(c).Gap(6).Children(func() {
				g.Pane(Surface(c, SurfaceOptions{Scope: &scope}).Padding(8, 16).Children(func() { ui.Text(c, "Cut") }))
				g.Pane(Surface(c, SurfaceOptions{Scope: &scope}).Padding(8, 16).Children(func() { ui.Text(c, "Copy") }))
			})
			ui.Box(c).Size(160, 48).Radius(24).Children(func() {
				ui.Text(c, "Hover me").Padding(12)
				Highlight(c, HighlightOptions{Scope: &scope})
			})
		})
	}
	tt := ui.NewTester(view, 360, 200)
	if !tt.HasText("Cut") || !tt.HasText("Copy") {
		t.Fatalf("group panes missing: %v", tt.Texts())
	}
}

func TestTabBarPressSwellsAndHolds(t *testing.T) {
	sel := 0
	scope := NewScope(DefaultTheme(true))
	tabs := []Tab{{Label: "Home"}, {Label: "Search"}, {Label: "Files"}}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(24).Width(360).Children(func() {
			TabBar(c, &sel, tabs, TabBarOptions{Scope: &scope, Label: "Tabs"})
		})
	}
	tt := ui.NewTester(view, 420, 140)
	rect, ok := tt.Find("Tabs")
	if !ok {
		t.Fatal("tab bar not found")
	}
	innerW := rect.W - 6
	segW := innerW / 3
	cx := rect.X + 3 + segW*0.5
	cy := rect.Y + rect.H/2
	tt.Press(cx, cy)
	if !tt.FramePending() {
		t.Fatal("tab bar press did not animate")
	}
	tt.Advance(250 * time.Millisecond)
	tt.Release(cx, cy)
	if sel != 0 {
		t.Fatalf("tap on selected tab changed selection to %d", sel)
	}
	// A quick tap keeps the lens swollen briefly before settling.
	if !tt.FramePending() {
		t.Fatal("tab bar lens did not hold its swell after tap")
	}
	tt.Advance(900 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("tab bar press animation did not settle")
	}
}
