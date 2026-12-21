package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMorphExpandsCollapsesAndClicks(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	expanded := false
	clicked := ""
	pieces := []MorphPiece{
		{Label: "Actions", OnClick: func() { expanded = !expanded }},
		{Label: "Share", OnClick: func() { clicked = "share" }},
		{Label: "Favorite", OnClick: func() { clicked = "favorite" }},
	}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(24).Children(func() {
			Morph(c, expanded, pieces, MorphOptions{Scope: &scope})
		})
	}
	tt := ui.NewTester(view, 460, 180)
	if err := tt.Click("Share"); err == nil {
		t.Fatal("collapsed piece could be clicked")
	}
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	if !expanded {
		t.Fatal("first piece did not toggle expansion")
	}
	tt.Advance(700 * time.Millisecond)
	if err := tt.Click("Share"); err != nil {
		t.Fatal(err)
	}
	if clicked != "share" {
		t.Fatalf("clicked = %q, want share", clicked)
	}
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(700 * time.Millisecond)
	if expanded {
		t.Fatal("first piece did not collapse the group")
	}
	if err := tt.Click("Share"); err == nil {
		t.Fatal("collapsed piece could still be clicked")
	}
}

func TestPageControlClickDragAndKeys(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	page := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(24).Children(func() {
			PageControl(c, &page, 5, PageControlOptions{Scope: &scope, Label: "Pages"})
		})
	}
	tt := ui.NewTester(view, 320, 120)
	rect, ok := tt.Find("Pages")
	if !ok {
		t.Fatal("page control not found")
	}
	dotX := func(i int) float32 { return rect.X + 12 + 8 + float32(i)*16 }
	cy := rect.Y + rect.H/2
	// Click the third dot.
	tt.ClickAt(dotX(2), cy)
	if page != 2 {
		t.Fatalf("page after click = %d, want 2", page)
	}
	// Drag from the second to the last dot.
	tt.Press(dotX(1), cy)
	tt.Move(dotX(3), cy)
	tt.Move(dotX(4), cy)
	tt.Release(dotX(4), cy)
	if page != 4 {
		t.Fatalf("page after drag = %d, want 4", page)
	}
	tt.Advance(500 * time.Millisecond)
	// Keyboard arrows after focusing by click.
	tt.Key(0, ui.KeyLeft)
	if page != 3 {
		t.Fatalf("page after left arrow = %d, want 3", page)
	}
	tt.Key(0, ui.KeyHome)
	if page != 0 {
		t.Fatalf("page after Home = %d, want 0", page)
	}
}

func TestPageControlWindowFollowsPage(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	page := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			PageControl(c, &page, 12, PageControlOptions{Scope: &scope, Label: "Pages", MaxVisible: 5})
		})
	}
	tt := ui.NewTester(view, 320, 120)
	rect, _ := tt.Find("Pages")
	dotX := func(i int) float32 { return rect.X + 12 + 8 + float32(i)*16 }
	cy := rect.Y + rect.H/2
	tt.ClickAt(dotX(2), cy)
	if page != 2 {
		t.Fatalf("page = %d, want 2", page)
	}
	tt.Key(0, ui.KeyEnd)
	if page != 11 {
		t.Fatalf("page after End = %d, want 11", page)
	}
	tt.Key(0, ui.KeyLeft)
	if page != 10 {
		t.Fatalf("page after Left = %d, want 10", page)
	}
}

func TestSearchFieldTypesClearsAndSubmits(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	text := ""
	submitted := ""
	changes := 0
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(380).Children(func() {
			SearchField(c, &text, SearchFieldOptions{
				Scope: &scope, Label: "Find files", Placeholder: "Search files", Width: 320,
				OnChange: func(string) { changes++ },
				OnSubmit: func(v string) { submitted = v },
			})
		})
	}
	tt := ui.NewTester(view, 420, 120)
	if err := tt.Click("Find files"); err != nil {
		t.Fatal(err)
	}
	tt.Type("report")
	if text != "report" {
		t.Fatalf("text = %q, want report", text)
	}
	if changes == 0 {
		t.Fatal("OnChange was not called")
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	if text != "" {
		t.Fatalf("text after clear = %q, want empty", text)
	}
	if err := tt.Click("Find files"); err != nil {
		t.Fatal(err)
	}
	tt.Type("notes")
	tt.Key(0, ui.KeyEnter)
	if submitted != "notes" {
		t.Fatalf("submitted = %q, want notes", submitted)
	}
	tt.Key(0, ui.KeyEscape)
	if text != "" {
		t.Fatalf("text after Escape = %q, want empty", text)
	}
}

func TestNoticeActionsAndDismiss(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	acted, dismissed := false, false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Width(440).Children(func() {
			Notice(c, NoticeOptions{
				Scope: &scope, Title: "Update available", Message: "A new version is ready to install.",
				ActionLabel: "Install", OnAction: func() { acted = true },
				OnDismiss: func() { dismissed = true },
			})
		})
	}
	tt := ui.NewTester(view, 520, 160)
	if !tt.HasText("Update available") || !tt.HasText("A new version is ready to install.") {
		t.Fatalf("notice content missing: %v", tt.Texts())
	}
	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	if !acted {
		t.Fatal("notice action did not run")
	}
	if err := tt.Click("Dismiss"); err != nil {
		t.Fatal(err)
	}
	if !dismissed {
		t.Fatal("notice dismiss did not run")
	}
}

func TestCalloutOpensAndCloses(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	open := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(60).Children(func() {
			anchor := Button(c, "Show tip", ButtonOptions{Scope: &scope})
			if anchor.Clicked() {
				open = !open
			}
			Callout(c, anchor, &open, CalloutOptions{
				Scope: &scope, Title: "Tip", Width: 220,
				Content: func() { ui.Text(c, "Anchored glass callout").FontSize(12.5) },
			})
		})
	}
	tt := ui.NewTester(view, 460, 320)
	if tt.HasText("Anchored glass callout") {
		t.Fatal("callout shown before opening")
	}
	if err := tt.Click("Show tip"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Anchored glass callout") {
		t.Fatalf("callout did not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if open {
		t.Fatal("Escape did not close the callout")
	}
}

func TestActionSheetActionsCancelAndClose(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	open := true
	clicked := ""
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			ActionSheet(c, &open, ActionSheetOptions{
				Scope: &scope, Title: "Choose action", Description: "What should happen to the file?",
				Actions: []ActionSheetAction{
					{Label: "Keep both", Primary: true, OnClick: func() { clicked = "keep" }},
					{Label: "Replace", Danger: true, OnClick: func() { clicked = "replace" }},
				},
				CancelLabel: "Cancel",
			})
		})
	}
	tt := ui.NewTester(view, 640, 480)
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Choose action") || !tt.HasText("Keep both") {
		t.Fatalf("action sheet content missing: %v", tt.Texts())
	}
	if err := tt.Click("Keep both"); err != nil {
		t.Fatal(err)
	}
	if clicked != "keep" || open {
		t.Fatalf("clicked=%q open=%v, want keep/false", clicked, open)
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Choose action") {
		t.Fatalf("action sheet did not close: %v", tt.Texts())
	}
	// Reopen and cancel.
	open = true
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Cancel") {
		t.Fatalf("action sheet did not reopen: %v", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if open {
		t.Fatal("Cancel did not close the action sheet")
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Choose action") {
		t.Fatal("action sheet did not close after Cancel")
	}
}

func TestPageControlEdgeAndSelectedDots(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	page := 5
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(255, 255, 255)).Children(func() {
			ui.Row(c).Center().Fill().Children(func() {
				PageControl(c, &page, 12, PageControlOptions{Scope: &scope, Label: "Pages", MaxVisible: 5})
			})
		})
	}
	tt := ui.NewTester(view, 320, 120)
	tt.Advance(400 * time.Millisecond)
	rect, _ := tt.Find("Pages")
	img := tt.Image()
	sample := func(x, y int) uint8 {
		o := img.PixOffset(x, y)
		return img.Pix[o]
	}
	cy := int(rect.Y + rect.H/2)
	activeX := int(rect.X + 12 + 8 + 2*16)
	if got := sample(activeX, cy); got > 120 {
		t.Fatalf("active dot pixel = %d, want dark", got)
	}
	edgeX := int(rect.X + 12 + 8)
	if got := sample(edgeX+3, cy); got < 240 {
		t.Fatalf("edge dot is not smaller: pixel at +3 = %d, want background", got)
	}
	normalX := int(rect.X + 12 + 8 + 16)
	if got := sample(normalX+3, cy); got > 230 {
		t.Fatalf("normal dot missing at +3: pixel = %d", got)
	}
}

func TestPageControlExtendedKeysAndDisabled(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	page := 4
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			PageControl(c, &page, 10, PageControlOptions{Scope: &scope, Label: "Pages", MaxVisible: 5})
		})
	}
	tt := ui.NewTester(view, 320, 120)
	rect, _ := tt.Find("Pages")
	tt.ClickAt(rect.X+12+8+2*16, rect.Y+rect.H/2)
	if page != 4 {
		t.Fatalf("page after click = %d, want 4", page)
	}
	tt.Key(0, ui.KeyPageUp)
	if page != 9 {
		t.Fatalf("page after PageUp = %d, want 9", page)
	}
	tt.Key(0, ui.KeyPageDown)
	if page != 4 {
		t.Fatalf("page after PageDown = %d, want 4", page)
	}
	tt.Key(0, ui.KeyUp)
	if page != 5 {
		t.Fatalf("page after Up = %d, want 5", page)
	}
	tt.Key(0, ui.KeyDown)
	if page != 4 {
		t.Fatalf("page after Down = %d, want 4", page)
	}

	page2 := 1
	view2 := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			PageControl(c, &page2, 5, PageControlOptions{Scope: &scope, Label: "Disabled pages", Disabled: true})
		})
	}
	tt2 := ui.NewTester(view2, 320, 120)
	r2, _ := tt2.Find("Disabled pages")
	tt2.ClickAt(r2.X+12+8+3*16, r2.Y+r2.H/2)
	if page2 != 1 {
		t.Fatalf("disabled page control changed to %d", page2)
	}
}

func TestSearchFieldFocusRing(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	text := ""
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.RGB(30, 40, 50)).Padding(24).Children(func() {
			SearchField(c, &text, SearchFieldOptions{Scope: &scope, Label: "Find", Placeholder: "Search", Width: 320})
		})
	}
	tt := ui.NewTester(view, 400, 100)
	sample := func() [3]uint8 {
		img := tt.Image()
		o := img.PixOffset(24+160, 24+2)
		return [3]uint8{img.Pix[o], img.Pix[o+1], img.Pix[o+2]}
	}
	before := sample()
	if int(before[2])-int(before[0]) > 30 {
		t.Fatalf("field already had a blue ring before focus: %v", before)
	}
	if err := tt.Click("Find"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	after := sample()
	if int(after[2])-int(after[0]) <= 40 || after[2] < 120 {
		t.Fatalf("focus ring not blue after focus: before=%v after=%v", before, after)
	}
	if tt.FramePending() {
		t.Fatal("focus ring animation did not settle")
	}
}

func TestDialogAnimatesOpenAndClose(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	open := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			if Button(c, "Open dialog", ButtonOptions{Scope: &scope}).Clicked() {
				open = true
			}
			Dialog(c, &open, DialogOptions{
				Scope: &scope, Title: "Animated dialog", Description: "Hello",
				Actions: []DialogAction{{Label: "Close"}},
			})
		})
	}
	tt := ui.NewTester(view, 520, 360)
	if err := tt.Click("Open dialog"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("dialog did not animate opening")
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Animated dialog") {
		t.Fatalf("dialog did not open: %v", tt.Texts())
	}
	if tt.FramePending() {
		t.Fatal("dialog opening did not settle")
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if open {
		t.Fatal("dialog action did not close")
	}
	if !tt.FramePending() {
		t.Fatal("dialog did not animate closing")
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Animated dialog") {
		t.Fatalf("dialog did not disappear: %v", tt.Texts())
	}
	// Escape closes through DialogBase and still plays the exit motion.
	if err := tt.Click("Open dialog"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	if open {
		t.Fatal("Escape did not close the dialog")
	}
	if !tt.FramePending() {
		t.Fatal("Escape dismissal did not animate closing")
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Animated dialog") || tt.FramePending() {
		t.Fatalf("dialog did not finish closing: %v", tt.Texts())
	}
}

func TestActionSheetEscapeClosesAndAnimates(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	open := true
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(24).Children(func() {
			ActionSheet(c, &open, ActionSheetOptions{
				Scope: &scope, Title: "Sheet title",
				Actions: []ActionSheetAction{{Label: "One"}},
			})
		})
	}
	tt := ui.NewTester(view, 640, 480)
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Sheet title") {
		t.Fatal("sheet not shown")
	}
	tt.Key(0, ui.KeyEscape)
	if open {
		t.Fatal("Escape did not close the sheet")
	}
	if !tt.FramePending() {
		t.Fatal("sheet did not animate closing")
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("Sheet title") || tt.FramePending() {
		t.Fatalf("sheet did not finish closing: %v", tt.Texts())
	}
}

func TestSwitchTapLiftToggleAndKeys(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	on := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(30).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Enable glass")
		})
	}
	tt := ui.NewTester(view, 220, 120)
	rect, ok := tt.Find("Enable glass")
	if !ok {
		t.Fatal("switch not found")
	}
	if rect.W != 54 || rect.H != 24 {
		t.Fatalf("switch size = %vx%v, want 54x24", rect.W, rect.H)
	}
	// Press and hold: lift starts, but the state toggles only on release.
	tt.Press(rect.X+rect.W/2, rect.Y+rect.H/2)
	if on {
		t.Fatal("switch toggled before release")
	}
	if !tt.FramePending() {
		t.Fatal("switch lift did not animate while pressed")
	}
	tt.Advance(250 * time.Millisecond)
	tt.Release(rect.X+rect.W/2, rect.Y+rect.H/2)
	if !on {
		t.Fatal("tap did not toggle the switch")
	}
	tt.Advance(800 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("switch did not settle after tap")
	}
	// Keyboard Space toggles it while focused.
	tt.Key(0, ui.KeySpace)
	if on {
		t.Fatal("Space did not toggle the switch back")
	}
	tt.Advance(800 * time.Millisecond)
	tt.Key(0, ui.KeyEnter)
	if !on {
		t.Fatal("Enter did not toggle the switch")
	}
	tt.Advance(800 * time.Millisecond)
}

func TestSwitchDragAcrossCommitsOnRelease(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	on := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(30).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Enable glass")
		})
	}
	tt := ui.NewTester(view, 220, 120)
	rect, _ := tt.Find("Enable glass")
	cy := rect.Y + rect.H/2
	// Drag from the off thumb across the middle; state changes only on release.
	tt.Press(rect.X+18, cy)
	tt.Move(rect.X+32, cy)
	tt.Move(rect.X+42, cy)
	if on {
		t.Fatal("drag changed state before release")
	}
	tt.Release(rect.X+46, cy)
	if !on {
		t.Fatal("drag right did not switch on")
	}
	tt.Advance(800 * time.Millisecond)
	// Drag back left past the middle commits off.
	tt.Press(rect.X+36, cy)
	tt.Move(rect.X+24, cy)
	tt.Move(rect.X+14, cy)
	if !on {
		t.Fatal("drag changed state before release")
	}
	tt.Release(rect.X+10, cy)
	if on {
		t.Fatal("drag left did not switch off")
	}
	tt.Advance(800 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("switch did not settle after drag")
	}
}

func TestSwitchDisabled(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	on := false
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(30).Children(func() {
			Switch(c, &on, SwitchOptions{Scope: &scope}).Label("Disabled switch").Disabled(true)
		})
	}
	tt := ui.NewTester(view, 220, 120)
	if err := tt.Click("Disabled switch"); err == nil && on {
		t.Fatal("disabled switch toggled")
	}
	if on {
		t.Fatal("disabled switch toggled")
	}
}
