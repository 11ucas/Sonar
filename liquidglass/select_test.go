package liquidglass

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSelectExpandsInPlaceAndChooses(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	value := "Carrot"
	changes := []string{}
	groups := []SelectGroup{
		{Label: "Fruits", Options: []SelectOption{
			{Value: "Apple", Label: "Apple"},
			{Value: "Banana", Label: "Banana"},
			{Value: "Blueberry", Label: "Blueberry", Disabled: true},
		}},
		{Label: "Vegetables", Options: []SelectOption{
			{Value: "Carrot", Label: "Carrot"},
			{Value: "Broccoli", Label: "Broccoli"},
		}},
	}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Background(ui.Hex("#224466")).PaddingLeft(30).Children(func() {
			// Leave room above the trigger so a list that adapts around a lower
			// chosen option stays inside the window.
			ui.Box(c).Height(240)
			Select(c, &value, groups, SelectOptions{
				Scope: &scope, Label: "Produce", Width: 280,
				OnChange: func(v string) { changes = append(changes, v) },
			})
		})
	}
	tt := ui.NewTester(view, 420, 720)
	trig, ok := tt.Find("Produce")
	if !ok {
		t.Fatal("select trigger not found")
	}
	if err := tt.Click("Produce"); err != nil {
		t.Fatal(err)
	}
	if !tt.FramePending() {
		t.Fatal("select did not animate opening")
	}
	tt.Advance(600 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("select opening did not settle")
	}
	fruits, ok := tt.Find("Fruits")
	if !ok {
		t.Fatalf("group label not shown, texts = %v", tt.Texts())
	}
	// The chosen option (Carrot) stays at the trigger's absolute position:
	// the panel adapts by growing upward around it. Broccoli is the next
	// row, 40 DIPs below the chosen row.
	broccoli, ok := tt.Find("Broccoli")
	if !ok {
		t.Fatalf("Broccoli not shown: %v", tt.Texts())
	}
	trigCenterY := trig.Y + trig.H/2
	rowCenterY := broccoli.Y + broccoli.H/2 - 32
	if d := rowCenterY - trigCenterY; d < -4 || d > 4 {
		t.Fatalf("chosen row moved from trigger center by %.1f: trigger=%v broccoli=%v", d, trig, broccoli)
	}
	if fruits.Y >= trig.Y {
		t.Fatalf("list did not adapt upward for a lower choice: trigger=%v fruits=%v", trig, fruits)
	}
	if !tt.HasText("Broccoli") || !tt.HasText("Blueberry") {
		t.Fatalf("options missing: %v", tt.Texts())
	}
	if err := tt.Click("Banana"); err != nil {
		t.Fatal(err)
	}
	if value != "Banana" {
		t.Fatalf("value = %q, want Banana", value)
	}
	// While folding closed after choosing another option, the panel keeps the
	// old choice's placement and highlight (no jump to the new option).
	if b, ok := tt.Find("Broccoli"); ok {
		if d := (b.Y + b.H/2 - 32) - trigCenterY; d < -4 || d > 4 {
			t.Fatalf("panel jumped on closing: old chosen row moved by %.1f", d)
		}
	} else {
		t.Fatalf("panel missing while closing: %v", tt.Texts())
	}
	tt.Advance(600 * time.Millisecond)
	if tt.FramePending() {
		t.Fatal("select closing did not settle")
	}
	if tt.HasText("Fruits") {
		t.Fatalf("list did not shrink away: %v", tt.Texts())
	}
	if len(changes) != 1 || changes[0] != "Banana" {
		t.Fatalf("changes = %v, want [Banana]", changes)
	}
	if !tt.HasText("Banana") {
		t.Fatalf("trigger did not show the new choice: %v", tt.Texts())
	}
	if err := tt.Click("Blueberry"); err == nil {
		t.Fatal("disabled option could be clicked")
	}

	// Reopen with Banana chosen: the panel placement adapts again so that
	// Banana stays at the trigger's position and the rows below it move up
	// accordingly (Broccoli is now 125 DIPs below the chosen row).
	if err := tt.Click("Produce"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	broccoli, ok = tt.Find("Broccoli")
	if !ok {
		t.Fatalf("Broccoli not shown after reopening: %v", tt.Texts())
	}
	rowCenterY = broccoli.Y + broccoli.H/2 - 125
	if d := rowCenterY - trigCenterY; d < -4 || d > 4 {
		t.Fatalf("placement did not adapt to new choice: off by %.1f", d)
	}
}

func TestSelectKeyboardAndEscape(t *testing.T) {
	scope := NewScope(DefaultTheme(false))
	value := "Apple"
	groups := []SelectGroup{{
		Label: "Fruits",
		Options: []SelectOption{
			{Value: "Apple", Label: "Apple"},
			{Value: "Banana", Label: "Banana"},
		},
	}}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(30).Children(func() {
			Select(c, &value, groups, SelectOptions{Scope: &scope, Label: "Fruit"})
		})
	}
	tt := ui.NewTester(view, 380, 340)
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("Banana") {
		t.Fatalf("list did not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(600 * time.Millisecond)
	if tt.HasText("Banana") {
		t.Fatalf("Escape did not close the list: %v", tt.Texts())
	}
	// Reopen and choose with the keyboard.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Advance(600 * time.Millisecond)
	if value != "Banana" {
		t.Fatalf("value after keyboard choice = %q, want Banana", value)
	}
}

func TestSelectReducedMotion(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	scope.ReduceMotion = true
	value := "Apple"
	groups := []SelectGroup{{Label: "Fruits", Options: []SelectOption{
		{Value: "Apple", Label: "Apple"},
		{Value: "Banana", Label: "Banana"},
	}}}
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Padding(30).Children(func() {
			Select(c, &value, groups, SelectOptions{Scope: &scope, Label: "Fruit"})
		})
	}
	tt := ui.NewTester(view, 380, 340)
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	if tt.FramePending() {
		t.Fatal("select animated under reduced motion")
	}
	if !tt.HasText("Banana") {
		t.Fatalf("list did not open instantly: %v", tt.Texts())
	}
}

func TestSelectReducedMotionDismissAndSelectReleaseFocus(t *testing.T) {
	value := "Apple"
	outsideClicks := 0
	openStates := []bool{}
	groups := []SelectGroup{{Label: "Fruits", Options: []SelectOption{
		{Value: "Apple", Label: "Apple"},
		{Value: "Banana", Label: "Banana"},
		{Value: "Cherry", Label: "Cherry"},
	}}}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Gap(20).Children(func() {
			Select(c, &value, groups, SelectOptions{
				Label: "Fruit",
				OnOpenChange: func(open bool) {
					openStates = append(openStates, open)
				},
			})
			ui.Box(c).Height(180)
			if ui.Button(c, "Other Action").Clicked() {
				outsideClicks++
			}
		})
	}
	tt := ui.NewTesterWith(view, 420, 420, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})

	// 1. Open -> click outside -> popup closes and does NOT reopen on subsequent pointer moves/clicks.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Cherry") {
		t.Fatalf("popup did not open under reduced motion: %v", tt.Texts())
	}
	tt.ClickAt(380, 380)
	if tt.HasText("Cherry") {
		t.Fatalf("popup stayed open after outside click under reduced motion: %v", tt.Texts())
	}
	// Moving pointer or clicking elsewhere must not reopen the popup or keep a modal backdrop stuck.
	tt.Move(10, 10)
	if tt.HasText("Cherry") {
		t.Fatalf("popup reopened on pointer move after outside click: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatalf("click other action after outside dismiss: %v", err)
	}
	if outsideClicks != 1 {
		t.Fatalf("outsideClicks = %d, want 1 (focus/backdrop still locked)", outsideClicks)
	}
	if tt.HasText("Cherry") {
		t.Fatalf("popup reopened after clicking other button: %v", tt.Texts())
	}

	// 2. Open -> click option -> selects value, closes popup, releases backdrop/focus.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Cherry") {
		t.Fatalf("popup did not reopen: %v", tt.Texts())
	}
	if err := tt.Click("Banana"); err != nil {
		t.Fatalf("click Banana option: %v", err)
	}
	if value != "Banana" {
		t.Fatalf("value = %q, want Banana", value)
	}
	if tt.HasText("Cherry") {
		t.Fatalf("popup stayed open after selecting option under reduced motion: %v", tt.Texts())
	}
	tt.Move(15, 15)
	if tt.HasText("Cherry") {
		t.Fatalf("popup reopened on pointer move after selecting option: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatalf("click other action after option select: %v", err)
	}
	if outsideClicks != 2 {
		t.Fatalf("outsideClicks = %d, want 2", outsideClicks)
	}

	// 3. Open -> Escape -> closes popup and releases backdrop/focus.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Cherry") {
		t.Fatalf("popup did not open before Escape: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("Cherry") {
		t.Fatalf("popup stayed open after Escape under reduced motion: %v", tt.Texts())
	}
	tt.Move(20, 20)
	if tt.HasText("Cherry") {
		t.Fatalf("popup reopened on pointer move after Escape: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatalf("click other action after Escape: %v", err)
	}
	if outsideClicks != 3 {
		t.Fatalf("outsideClicks = %d, want 3", outsideClicks)
	}
	if len(openStates) == 0 || openStates[len(openStates)-1] {
		t.Fatalf("openStates = %v, want final state false", openStates)
	}
}

func TestSelectClickOutsideDismissesAndReleasesFocus(t *testing.T) {
	scope := NewScope(DefaultTheme(true))
	value := "Apple"
	outsideClicks := 0
	openStates := []bool{}
	groups := []SelectGroup{{Label: "Fruits", Options: []SelectOption{
		{Value: "Apple", Label: "Apple"},
		{Value: "Banana", Label: "Banana"},
		{Value: "Cherry", Label: "Cherry"},
	}}}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Gap(20).Children(func() {
			Select(c, &value, groups, SelectOptions{
				Scope: &scope,
				Label: "Fruit",
				OnOpenChange: func(open bool) {
					openStates = append(openStates, open)
				},
			})
			ui.Box(c).Height(180)
			if ui.Button(c, "Other Action").Clicked() {
				outsideClicks++
			}
		})
	}
	tt := ui.NewTester(view, 420, 420)
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Cherry") {
		t.Fatalf("popup did not open: %v", tt.Texts())
	}
	tt.ClickAt(380, 380)
	tt.Advance(600 * time.Millisecond)
	if tt.HasText("Cherry") {
		t.Fatalf("popup did not close on outside click: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatalf("click other action after outside dismiss: %v", err)
	}
	if outsideClicks != 1 {
		t.Fatalf("outsideClicks = %d, want 1", outsideClicks)
	}
	if len(openStates) == 0 || openStates[len(openStates)-1] {
		t.Fatalf("openStates = %v, want final state false", openStates)
	}
}

func TestMenuReducedMotionDismissAndChoose(t *testing.T) {
	chosen := ""
	outsideClicks := 0
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Gap(20).Children(func() {
			Menu(c, "Actions", []MenuItem{
				{Label: "Rename", OnChoose: func() { chosen = "rename" }},
				{Label: "Delete", OnChoose: func() { chosen = "delete" }},
			})
			ui.Box(c).Height(180)
			if ui.Button(c, "Other Action").Clicked() {
				outsideClicks++
			}
		})
	}
	tt := ui.NewTesterWith(view, 420, 420, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Rename") {
		t.Fatalf("menu did not open under reduced motion: %v", tt.Texts())
	}
	tt.ClickAt(380, 380)
	if tt.HasText("Rename") {
		t.Fatalf("menu stayed open after outside click under reduced motion: %v", tt.Texts())
	}
	tt.Move(10, 10)
	if tt.HasText("Rename") {
		t.Fatalf("menu reopened on pointer move: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatal(err)
	}
	if outsideClicks != 1 {
		t.Fatalf("outsideClicks = %d, want 1", outsideClicks)
	}

	// Open again and choose an item.
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Rename"); err != nil {
		t.Fatal(err)
	}
	if chosen != "rename" {
		t.Fatalf("chosen = %q, want rename", chosen)
	}
	if tt.HasText("Rename") {
		t.Fatalf("menu stayed open after choosing item under reduced motion: %v", tt.Texts())
	}
	tt.Move(15, 15)
	if tt.HasText("Rename") {
		t.Fatalf("menu reopened after choosing item: %v", tt.Texts())
	}
}

func TestSelectEdgeCasesOpeningClickMidCloseReduceMotionAndDisable(t *testing.T) {
	value := "Apple"
	disabled := false
	outsideClicks := 0
	groups := []SelectGroup{{Label: "Fruits", Options: []SelectOption{
		{Value: "Apple", Label: "Apple"},
		{Value: "Banana", Label: "Banana"},
		{Value: "Cherry", Label: "Cherry"},
	}}}
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Gap(20).Children(func() {
			Select(c, &value, groups, SelectOptions{
				Label:    "Fruit",
				Disabled: disabled,
			})
			ui.Box(c).Height(180)
			if ui.Button(c, "Other Action").Clicked() {
				outsideClicks++
			}
		})
	}
	tt := ui.NewTester(view, 420, 420)

	// 1. Clicking an option while opening animation is still running (h < 0.9) must select it,
	// not fall through to the modal backdrop.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(80 * time.Millisecond)
	if err := tt.Click("Banana"); err != nil {
		t.Fatalf("click option mid-open: %v", err)
	}
	if value != "Banana" {
		t.Fatalf("value after mid-open click = %q, want Banana", value)
	}
	tt.Advance(600 * time.Millisecond)
	if tt.HasText("Cherry") {
		t.Fatalf("popup did not close after mid-open selection: %v", tt.Texts())
	}

	// 2. Enabling ReduceMotion mid-close must finish closing immediately instead of sticking open.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.ClickAt(380, 380) // starts closing animation
	tt.Advance(60 * time.Millisecond)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if tt.HasText("Cherry") {
		t.Fatalf("popup stayed open after ReduceMotion enabled mid-close: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatal(err)
	}
	if outsideClicks != 1 {
		t.Fatalf("outsideClicks = %d, want 1", outsideClicks)
	}

	// 3. Disabling an open Select closes its popup and releases the backdrop.
	if err := tt.Click("Fruit"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Cherry") {
		t.Fatalf("popup did not open: %v", tt.Texts())
	}
	disabled = true
	tt.Frame()
	if tt.HasText("Cherry") {
		t.Fatalf("popup stayed open after select became disabled: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatal(err)
	}
	if outsideClicks != 2 {
		t.Fatalf("outsideClicks = %d, want 2", outsideClicks)
	}
}

func TestContextMenuReducedMotionDismissAndChoose(t *testing.T) {
	chosen := ""
	outsideClicks := 0
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Padding(24).Gap(20).Children(func() {
			row := ui.Box(c).Padding(8, 12).Radius(8).Background(ui.Hex("#1c4e80")).Children(func() {
				ui.Text(c, "Report.txt")
			})
			ContextMenu(c, row, []MenuItem{
				{Label: "Open", OnChoose: func() { chosen = "open" }},
				{Label: "Archive", OnChoose: func() { chosen = "archive" }},
			})
			ui.Box(c).Height(180)
			if ui.Button(c, "Other Action").Clicked() {
				outsideClicks++
			}
		})
	}
	tt := ui.NewTesterWith(view, 420, 420, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	if err := tt.RightClick("Report.txt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Archive") {
		t.Fatalf("context menu did not open under reduced motion: %v", tt.Texts())
	}
	tt.ClickAt(380, 380)
	if tt.HasText("Archive") {
		t.Fatalf("context menu stayed open after outside click under reduced motion: %v", tt.Texts())
	}
	if err := tt.Click("Other Action"); err != nil {
		t.Fatal(err)
	}
	if outsideClicks != 1 {
		t.Fatalf("outsideClicks = %d, want 1", outsideClicks)
	}
	if err := tt.RightClick("Report.txt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Archive"); err != nil {
		t.Fatal(err)
	}
	if chosen != "archive" || tt.HasText("Archive") {
		t.Fatalf("chosen=%q open=%v", chosen, tt.HasText("Archive"))
	}
}
