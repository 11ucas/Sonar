package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func testApp() *app {
	return &app{
		page: "overview", appearance: 0, appliedTheme: 0,
		slider: 62, steppedSlider: 40, sortBy: "Name", selectValue: "Carrot", colorValue: "#34c759",
	}
}

func TestGalleryPagesRender(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("Liquid Glass for MyGo") {
		t.Fatalf("overview did not render, texts = %v", tt.Texts())
	}
	checks := []struct{ nav, want string }{
		{"Surfaces", "Regular glass"},
		{"Buttons", "Default"},
		{"Controls", "Notifications"},
		{"Bars", "Demo toolbar"},
		{"Menus", "Current sort: Name"},
		{"Overlays", "Open dialog"},
		{"Overview", "Liquid Glass for MyGo"},
	}
	for _, c := range checks {
		if err := tt.Click(c.nav); err != nil {
			t.Fatalf("click %q: %v", c.nav, err)
		}
		if !tt.HasText(c.want) {
			t.Fatalf("page %q missing %q, texts = %v", c.nav, c.want, tt.Texts())
		}
	}
}

func TestGallerySidebarSwitches(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1100, 760)
	clickSwitch := func(label string) {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("label %q not found", label)
		}
		tt.ClickAt(176, rect.Y+rect.H/2)
	}
	clickSwitch("Reduce transparency")
	if !a.simulateReduceTransparency {
		t.Fatal("reduce transparency switch did not toggle")
	}
	clickSwitch("Reduce motion")
	if !a.simulateReduceMotion {
		t.Fatal("reduce motion switch did not toggle")
	}
}

func TestGalleryMenuPage(t *testing.T) {
	a := testApp()
	a.page = "menus"
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Options"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Move to Trash") {
		t.Fatalf("menu did not open: %v", tt.Texts())
	}
	if err := tt.Click("Move to Trash"); err != nil {
		t.Fatal(err)
	}
	if a.lastAction != "Moved to Trash" {
		t.Fatalf("lastAction = %q", a.lastAction)
	}
	tt.Advance(600 * time.Millisecond)
	if tt.HasText("Move to Trash") {
		t.Fatalf("menu did not close: %v", tt.Texts())
	}
}

func TestGallerySelectPage(t *testing.T) {
	a := testApp()
	a.page = "select"
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("Carrot") {
		t.Fatalf("select trigger missing: %v", tt.Texts())
	}
	if err := tt.Click("Produce"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Broccoli") {
		t.Fatalf("select did not open: %v", tt.Texts())
	}
	if err := tt.Click("Spinach"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if a.selectValue != "Spinach" {
		t.Fatalf("selectValue = %q, want Spinach", a.selectValue)
	}
	if !tt.HasText("Selected: Spinach") {
		t.Fatalf("selected label not updated: %v", tt.Texts())
	}
}

func TestGalleryMorphPage(t *testing.T) {
	a := testApp()
	a.page = "morph"
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Actions"); err != nil {
		t.Fatal(err)
	}
	if !a.morphExpanded {
		t.Fatal("morph did not expand")
	}
	tt.Advance(700 * time.Millisecond)
	if err := tt.Click("Share"); err != nil {
		t.Fatal(err)
	}
	if a.lastAction != "Morph: Share" {
		t.Fatalf("lastAction = %q", a.lastAction)
	}
}

func TestGalleryPagerPage(t *testing.T) {
	a := testApp()
	a.page = "pager"
	tt := ui.NewTester(a.view, 1100, 760)
	if !tt.HasText("Page 1 of 5") {
		t.Fatalf("pager content missing: %v", tt.Texts())
	}
	rect, ok := tt.Find("Long pages")
	if !ok {
		t.Fatalf("long page control not found")
	}
	tt.ClickAt(rect.X+12+8+2*16, rect.Y+rect.H/2)
	if a.pageIndexLong != 2 {
		t.Fatalf("pageIndexLong = %d, want 2", a.pageIndexLong)
	}
	if !tt.HasText("Page 3 of 12 (window of 5)") {
		t.Fatalf("pager label did not update: %v", tt.Texts())
	}
}

func TestGalleryFieldsPage(t *testing.T) {
	a := testApp()
	a.page = "fields"
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Search library"); err != nil {
		t.Fatal(err)
	}
	tt.Type("carrot")
	if a.searchQuery != "carrot" || !tt.HasText(`Searching for "carrot"`) {
		t.Fatalf("query=%q texts=%v", a.searchQuery, tt.Texts())
	}
	if err := tt.Click("Clear search"); err != nil {
		t.Fatal(err)
	}
	if a.searchQuery != "" {
		t.Fatalf("query after clear = %q", a.searchQuery)
	}
	if err := tt.Click("Install"); err != nil {
		t.Fatal(err)
	}
	if a.lastAction != "Notice: Install" {
		t.Fatalf("lastAction = %q", a.lastAction)
	}
	if err := tt.Click("Dismiss"); err != nil {
		t.Fatal(err)
	}
	if !a.noticeHidden || tt.HasText("Update available") {
		t.Fatal("notice did not hide")
	}
	if err := tt.Click("Restore notice"); err != nil {
		t.Fatal(err)
	}
	if a.noticeHidden || !tt.HasText("Update available") {
		t.Fatal("notice did not restore")
	}
	if err := tt.Click("Composer message"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello there")
	if a.composerText != "hello there" {
		t.Fatalf("composer text = %q", a.composerText)
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if a.lastSent != "hello there" || a.composerText != "" {
		t.Fatalf("lastSent=%q composerText=%q", a.lastSent, a.composerText)
	}
	if !tt.HasText("Sent: hello there") {
		t.Fatalf("sent label missing: %v", tt.Texts())
	}
}

func TestGalleryColorPage(t *testing.T) {
	a := testApp()
	a.page = "color"
	tt := ui.NewTesterWith(a.view, 1100, 760, ui.TesterOptions{Dark: true})
	if !tt.HasText("Color #34c759") {
		t.Fatalf("initial color label missing: %v", tt.Texts())
	}
	rect, ok := tt.Find("Color")
	if !ok {
		t.Fatal("color picker not found")
	}
	tt.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
	if a.colorValue != "#ffffff" {
		t.Fatalf("color after center click = %q, want #ffffff", a.colorValue)
	}
	if !tt.HasText("Color #ffffff") {
		t.Fatalf("color label did not update: %v", tt.Texts())
	}
}

func TestGalleryOverlaysPage(t *testing.T) {
	a := testApp()
	a.page = "overlays"
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Open dialog"); err != nil {
		t.Fatal(err)
	}
	if !a.dialogOpen || !tt.HasText("Delete report?") {
		t.Fatalf("dialog did not open: %v", tt.Texts())
	}
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	if a.dialogOpen || a.lastAction != "Dialog: deleted" {
		t.Fatalf("dialog open=%v lastAction=%q", a.dialogOpen, a.lastAction)
	}
	if err := tt.Click("Show popover"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Anchored glass panel") {
		t.Fatalf("popover did not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a.popoverOpen {
		t.Fatal("popover did not close on Escape")
	}
	// Action sheet opens, chooses and closes.
	if err := tt.Click("Open action sheet"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("File options") {
		t.Fatalf("action sheet did not open: %v", tt.Texts())
	}
	if err := tt.Click("Keep both"); err != nil {
		t.Fatal(err)
	}
	if a.lastAction != "Sheet: keep both" {
		t.Fatalf("lastAction = %q", a.lastAction)
	}
	tt.Advance(700 * time.Millisecond)
	if tt.HasText("File options") {
		t.Fatalf("action sheet did not close: %v", tt.Texts())
	}
	// Callout opens from its anchor and closes on Escape.
	if err := tt.Click("Show callout"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("A glass bubble with a tip pointing at its anchor.") {
		t.Fatalf("callout did not open: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a.calloutOpen {
		t.Fatal("callout did not close on Escape")
	}
}

func TestGalleryBarsPage(t *testing.T) {
	a := testApp()
	a.page = "bars"
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Files"); err != nil {
		t.Fatal(err)
	}
	if a.tab != 2 {
		t.Fatalf("tab = %d, want 2", a.tab)
	}
	if !tt.HasText("Files") {
		t.Fatalf("tab content missing: %v", tt.Texts())
	}
}
