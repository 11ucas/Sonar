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
