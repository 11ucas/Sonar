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
		ui.Box(c).Fill().Background(ui.Hex("#224466")).Padding(30).Children(func() {
			Select(c, &value, groups, SelectOptions{
				Scope: &scope, Label: "Produce", Width: 280,
				OnChange: func(v string) { changes = append(changes, v) },
			})
		})
	}
	tt := ui.NewTester(view, 420, 420)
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
	// The list grows in place over the trigger: its first row starts at the
	// trigger's top-left corner rather than below the trigger.
	if fruits.Y < trig.Y || fruits.Y > trig.Y+16 || fruits.X < trig.X || fruits.X > trig.X+24 {
		t.Fatalf("list not anchored in place: trigger=%v first row=%v", trig, fruits)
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
