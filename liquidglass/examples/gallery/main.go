// Gallery tours every component of the liquid glass library in one
// window: surfaces, groups, highlights, buttons, switches, sliders,
// segmented controls, toolbars, tab bars, menus, context menus, dialogs
// and popovers, over colorful backdrops that show their refraction.
//
//	go run ./examples/gallery
package main

import (
	"log"

	"github.com/11ucas/mygo-liquid-glass"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

var (
	iconLayers = icon(`<path d="M8 2 2 5.5 8 9l6-3.5z"/><path d="m2 8.5 6 3.5 6-3.5"/><path d="m2 11.5 6 3.5 6-3.5"/>`)
	iconHome   = icon(`<path d="M2.5 7.5 8 2.5l5.5 5"/><path d="M4 6.5v7h8v-7"/>`)
	iconSearch = icon(`<circle cx="7" cy="7" r="4.2"/><path d="m10.2 10.2 3.3 3.3"/>`)
	iconFolder = icon(`<path d="M2 4.5h4l1.5 1.7H14v6.3H2z"/>`)
	iconStar   = icon(`<path d="m8 2 1.8 3.8 4.2.5-3 2.9.8 4.1L8 11.3 4.2 13.3 5 9.2 2 6.3l4.2-.5z"/>`)
	iconGear   = icon(`<circle cx="8" cy="8" r="2.2"/><path d="M8 1.8v2M8 12.2v2M1.8 8h2M12.2 8h2M3.6 3.6l1.4 1.4M11 11l1.4 1.4M12.4 3.6 11 5M5 11l-1.4 1.4"/>`)
	iconPlus   = icon(`<path d="M8 3v10M3 8h10"/>`)
	iconShare  = icon(`<path d="M8 10V2.5M5.2 5.2 8 2.5l2.8 2.7"/><path d="M3 8.5v4.5h10V8.5"/>`)
	iconLeaf   = icon(`<path d="M13 3c-5.5 0-9 2.8-9 7.8 3.8 0 8-1.2 9-7.8z"/><path d="M4 13c2.2-3 5-5 8-7"/>`)
	iconApple  = icon(`<circle cx="8" cy="9.3" r="4.3"/><path d="M8 5c0-1.5.8-2.3 2-2.5"/>`)
	iconBanana = icon(`<path d="M4 4c1 5 4.5 8 9.5 8-1 2-3 2.6-5 2.6C5 14.6 2.5 11 3 4z"/>`)
	iconBerry  = icon(`<circle cx="8" cy="9.5" r="4"/><path d="M8 5.5V3"/>`)
	iconTrash  = icon(`<path d="M3 4.5h10M6.2 4.5V3h3.6v1.5M4.5 4.5l.6 8.5h5.8l.6-8.5"/>`)
)

var pages = []struct {
	id, title string
}{
	{"overview", "Overview"},
	{"surfaces", "Surfaces"},
	{"buttons", "Buttons"},
	{"controls", "Controls"},
	{"morph", "Morph"},
	{"pager", "Page Control"},
	{"bars", "Bars"},
	{"menus", "Menus"},
	{"select", "Select"},
	{"fields", "Fields"},
	{"color", "Color Picker"},
	{"overlays", "Overlays"},
}

type app struct {
	win  *mygo.Window
	page string

	appearance   int
	appliedTheme int

	simulateReduceMotion       bool
	simulateReduceTransparency bool

	// component state
	switchOn      bool
	switchOn2     bool
	slider        float64
	steppedSlider float64
	segment       int
	tab           int
	lastAction    string
	menuOpen      bool
	sortBy        string
	selectValue   string
	checked       bool
	dialogOpen    bool
	popoverOpen   bool
	morphExpanded bool
	pageIndex     int
	pageIndexLong int
	searchQuery   string
	textValue     string
	noticeHidden  bool
	composerText  string
	lastSent      string
	colorValue    string
	sheetOpen     bool
	calloutOpen   bool
}

func main() {
	a := &app{page: "overview", appearance: 0, appliedTheme: -1, slider: 62, steppedSlider: 40, sortBy: "Name", selectValue: "Carrot", colorValue: "#34c759"}
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Liquid Glass Gallery",
			Width:     1120,
			Height:    760,
			MinWidth:  820,
			MinHeight: 540,
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *app) scope(c *ui.Context) liquidglass.GlassScope {
	s := liquidglass.DefaultScope(c)
	if a.simulateReduceMotion {
		s.ReduceMotion = true
	}
	if a.simulateReduceTransparency {
		s.ReduceTransparency = true
	}
	return s
}

func (a *app) syncTheme() {
	if a.appliedTheme == a.appearance {
		return
	}
	a.appliedTheme = a.appearance
	if !mygo.App.IsReady() {
		return
	}
	switch a.appearance {
	case 1:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case 2:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *app) view(c *ui.Context) {
	a.syncTheme()
	t := c.Theme()
	c.Root().Background(t.Background)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		a.sidebar(c)
		ui.Box(c).Width(1).Background(t.Border)
		ui.Scroll(c).Grow(1).MinWidth(0).Padding(28, 32).Children(func() {
			ui.Column(c).FillWidth().Gap(20).Children(func() {
				ui.Text(c, a.pageTitle()).FontSize(24).Bold().TextColor(t.Text)
				switch a.page {
				case "surfaces":
					a.surfacesPage(c)
				case "buttons":
					a.buttonsPage(c)
				case "controls":
					a.controlsPage(c)
				case "morph":
					a.morphPage(c)
				case "pager":
					a.pagerPage(c)
				case "bars":
					a.barsPage(c)
				case "menus":
					a.menusPage(c)
				case "select":
					a.selectPage(c)
				case "fields":
					a.fieldsPage(c)
				case "color":
					a.colorPage(c)
				case "overlays":
					a.overlaysPage(c)
				default:
					a.overviewPage(c)
				}
			})
		})
	})
}

func (a *app) pageTitle() string {
	for _, p := range pages {
		if p.id == a.page {
			return p.title
		}
	}
	return "Overview"
}

func (a *app) sidebar(c *ui.Context) {
	t := c.Theme()
	scope := a.scope(c)
	side := ui.Column(c).Width(226).Shrink(0).Padding(18, 14).Gap(2).Background(t.Surface)
	side.Children(func() {
		ui.Text(c, "Liquid Glass").FontSize(15).Bold().Padding(4, 8, 14, 8).TextColor(t.Text)
		for _, p := range pages {
			item := p
			b := ui.ButtonBase(c).Label(item.title).Padding(8, 10).Radius(10).
				AlignItems(ui.Center).Justify(ui.Start).Gap(8)
			if a.page == item.id {
				b.Background(t.Accent.Alpha(0.18))
			} else if b.Hovered() {
				b.Background(t.Accent.Alpha(0.08))
			}
			b.Children(func() {
				txt := ui.Text(c, item.title).FontSize(13).TextColor(t.Text)
				if a.page == item.id {
					txt.Bold()
				}
			})
			if b.Clicked() {
				a.page = item.id
			}
		}
		ui.Box(c).Grow(1)
		ui.Text(c, "Appearance").FontSize(11).TextColor(t.TextMuted).Padding(4, 6, 4, 4)
		liquidglass.Segmented(c, &a.appearance, []string{"System", "Light", "Dark"}, liquidglass.SegmentedOptions{
			Scope: &scope, Label: "Appearance",
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(8, 6).Children(func() {
			txt := ui.Text(c, "Reduce motion").FontSize(12).TextColor(t.Text)
			txt.Grow(1)
			liquidglass.Switch(c, &a.simulateReduceMotion, liquidglass.SwitchOptions{Scope: &scope}).Label("Reduce motion")
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(8, 6).Children(func() {
			ui.Text(c, "Reduce transparency").FontSize(12).TextColor(t.Text).Grow(1)
			liquidglass.Switch(c, &a.simulateReduceTransparency, liquidglass.SwitchOptions{Scope: &scope}).Label("Reduce transparency")
		})
	})
	_ = side
}

func demoBackdrop(c *ui.Context, title, subtitle string, fn func()) {
	box := ui.Box(c).FillWidth().Radius(18).Gradient(ui.Hex("#12213f"), ui.Hex("#6d28d9"), 135)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// Bright circles and translucent bands behind the glass give
		// refraction edges and detail to bend.
		p.Fill(ui.Rect{X: r.X + r.W - 198, Y: r.Y + 12, W: 150, H: 150}, ui.RGBA(249, 115, 22, 0.88), 75)
		p.Fill(ui.Rect{X: r.X + r.W - 168, Y: r.Y + 44, W: 92, H: 92}, ui.RGBA(236, 72, 153, 0.85), 46)
		p.Fill(ui.Rect{X: r.X + 36, Y: r.Y + 92, W: 112, H: 112}, ui.RGBA(34, 211, 238, 0.72), 56)
		p.Fill(ui.Rect{X: r.X + 72, Y: r.Y + 128, W: 88, H: 88}, ui.RGBA(16, 185, 129, 0.72), 44)
		for i := range 5 {
			y := r.Y + 40 + float32(i)*34
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 10}, ui.RGBA(255, 255, 255, 0.06), 0)
		}
	})
	box.Children(func() {
		ui.Column(c).FillWidth().Padding(20).Gap(14).Children(func() {
			ui.Text(c, title).FontSize(20).Bold().TextColor(ui.RGBA(255, 255, 255, 0.95))
			ui.Text(c, subtitle).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.68))
			fn()
		})
	})
}

func card(c *ui.Context, fn func()) ui.Element {
	t := c.Theme()
	return ui.Column(c).FillWidth().Padding(16).Gap(10).Radius(14).
		Background(t.Surface).Border(1, t.Border.Alpha(0.6)).Children(fn)
}

func (a *app) overviewPage(c *ui.Context) {
	t := c.Theme()
	ui.Text(c, "Liquid Glass for MyGo: glass materials with real backdrop refraction, springy lenses, and accessible controls built only on MyGo's public API.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Liquid Glass", "Drag the tab lens, the sliders and the switches to watch the backdrop bend.", func() {
		rows := []struct{ id, title, body string }{
			{"surfaces", "Surfaces", "Regular and clear glass, merged panes and pointer highlights."},
			{"buttons", "Buttons", "Default, prominent, danger and icon buttons."},
			{"controls", "Controls", "Switches, sliders and segmented controls with lenses."},
			{"morph", "Morph", "A glass group that springs from one piece into many."},
			{"pager", "Page Control", "A glass capsule of page dots with a scrubbing lens."},
			{"fields", "Fields", "Glass search fields, notice banners and composer."},
			{"color", "Color Picker", "A hue/saturation wheel whose knob lifts into a glass lens."},
			{"bars", "Bars", "Floating toolbars and draggable tab bars."},
			{"menus", "Menus", "Popup menus and context menus drawn in the window."},
			{"select", "Select", "A glass pill whose grouped options expand in place."},
			{"overlays", "Overlays", "Dialogs and popovers over dimmed backdrops."},
		}
		ui.Row(c).Wrap().Gap(12).AlignItems(ui.Stretch).Children(func() {
			for _, row := range rows {
				it := row
				liquidglass.Surface(c, liquidglass.SurfaceOptions{Interactive: true}).Width(230).Padding(14).Gap(5).Children(func() {
					ui.Text(c, it.title).FontSize(14).Bold().TextColor(ui.RGBA(255, 255, 255, 0.95))
					ui.Text(c, it.body).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.70))
					ui.Box(c).Height(4)
					if liquidglass.Button(c, "Open", liquidglass.ButtonOptions{Compact: true}).Clicked() {
						a.page = it.id
					}
				})
			}
		})
	})
}

func (a *app) surfacesPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Glass surfaces frost and refract what is behind them. Clear glass stays sharper; interactive surfaces swell slightly when pressed and light their rim under the pointer.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Surfaces", "Cards below are made of glass over this colorful backdrop.", func() {
		ui.Row(c).Wrap().Gap(16).AlignItems(ui.Stretch).Children(func() {
			liquidglass.Surface(c, liquidglass.SurfaceOptions{Scope: &scope}).Width(220).Padding(16).Gap(4).Children(func() {
				ui.Text(c, "Regular glass").Bold().TextColor(ui.RGBA(255, 255, 255, 0.95))
				ui.Text(c, "Frosted and toned, for bars, cards and buttons.").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.72))
			})
			liquidglass.Surface(c, liquidglass.SurfaceOptions{Scope: &scope, Style: liquidglass.Style{Material: liquidglass.Clear}}).Width(220).Padding(16).Gap(4).Children(func() {
				ui.Text(c, "Clear glass").Bold().TextColor(ui.RGB(255, 255, 255))
				ui.Text(c, "Nearly transparent, for lenses over photos.").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.86))
			})
			liquidglass.Surface(c, liquidglass.SurfaceOptions{Scope: &scope, Interactive: true}).Width(220).Padding(16).Gap(4).Children(func() {
				ui.Text(c, "Interactive").Bold().TextColor(ui.RGBA(255, 255, 255, 0.95))
				ui.Text(c, "Press and hover me. Grows while pressed.").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.72))
			})
		})
		// Merged group.
		g := liquidglass.Group(c, liquidglass.GroupOptions{Scope: &scope, Radius: 18})
		ui.Row(c).Gap(6).Children(func() {
			for _, label := range []string{"Cut", "Copy", "Paste"} {
				lbl := label
				// Group panes draw the shared glass behind their content, so
				// the panes themselves carry no material.
				pane := ui.ButtonBase(c).Label(lbl).Padding(8, 16).Radius(16).
					AlignItems(ui.Center).Justify(ui.Center)
				pane.Children(func() { ui.Text(c, lbl).FontSize(13).TextColor(ui.RGB(255, 255, 255)) })
				g.Pane(pane.Grow(1))
			}
		})
		// Pointer highlight.
		liquidglass.Surface(c, liquidglass.SurfaceOptions{Scope: &scope}).FillWidth().Height(82).Padding(18, 20).Children(func() {
			ui.Text(c, "Move the pointer over this glass highlight").Bold().TextColor(ui.RGB(255, 255, 255))
			liquidglass.Highlight(c, liquidglass.HighlightOptions{Scope: &scope}).Radius(18)
		})
	})
	ui.Text(c, "GlassGroup merges nearby panes into one surface. GlassHighlight follows the pointer with a soft specular glow.").
		FontSize(12).TextColor(t.TextMuted)
}

func (a *app) buttonsPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Buttons are built on MyGo's ButtonBase, so keyboard activation, focus and assistive technology work as expected.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Buttons", "Press them. Each reports Clicked for pointer, Enter and Space.", func() {
		ui.Row(c).Wrap().Gap(12).AlignItems(ui.Center).Children(func() {
			if liquidglass.Button(c, "Default", liquidglass.ButtonOptions{Scope: &scope}).Clicked() {
				a.lastAction = "Default pressed"
			}
			if liquidglass.Button(c, "Prominent", liquidglass.ButtonOptions{Scope: &scope, Prominent: true}).Clicked() {
				a.lastAction = "Prominent pressed"
			}
			if liquidglass.Button(c, "Delete", liquidglass.ButtonOptions{Scope: &scope, Danger: true, Icon: iconTrash}).Clicked() {
				a.lastAction = "Delete pressed"
			}
			if liquidglass.Button(c, "Share", liquidglass.ButtonOptions{Scope: &scope, Icon: iconShare}).Clicked() {
				a.lastAction = "Share pressed"
			}
			if liquidglass.Button(c, "", liquidglass.ButtonOptions{Scope: &scope, Icon: iconPlus, Label: "Add"}).Clicked() {
				a.lastAction = "Add pressed"
			}
			liquidglass.Button(c, "Disabled", liquidglass.ButtonOptions{Scope: &scope}).Disabled(true)
		})
		if a.lastAction != "" {
			ui.Text(c, "Last action: "+a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
	})
}

func (a *app) controlsPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Switches and sliders have lens thumbs that refract what is behind them; segmented controls slide a lens under the selected segment.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Controls", "Drag the slider and the switch knobs.", func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "Notifications").TextColor(ui.RGBA(255, 255, 255, 0.92)).Grow(1)
			liquidglass.Switch(c, &a.switchOn, liquidglass.SwitchOptions{Scope: &scope}).Label("Notifications")
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "Auto save").TextColor(ui.RGBA(255, 255, 255, 0.92)).Grow(1)
			liquidglass.Switch(c, &a.switchOn2, liquidglass.SwitchOptions{Scope: &scope}).Label("Auto save")
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "Volume").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78)).Width(80)
			liquidglass.Slider(c, &a.slider, 0, 100, liquidglass.SliderOptions{Scope: &scope, Label: "Volume"}).Grow(1)
			ui.Textf(c, "%.0f", a.slider).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78)).Width(36)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "Step 20").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78)).Width(80)
			liquidglass.Slider(c, &a.steppedSlider, 0, 100, liquidglass.SliderOptions{Scope: &scope, Step: 20, Label: "Step slider"}).Grow(1)
			ui.Textf(c, "%.0f", a.steppedSlider).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78)).Width(36)
		})
		liquidglass.Segmented(c, &a.segment, []string{"Day", "Week", "Month", "Year"}, liquidglass.SegmentedOptions{Scope: &scope}).Label("View")
	})
	ui.Text(c, "Segmented can also be seen in the sidebar for the appearance switcher.").FontSize(12).TextColor(t.TextMuted)
}

func (a *app) morphPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Morph keeps a stable glass footprint: collapsed it shows the first piece centered, expanded it springs the other pieces out into a row or column with scale and fade.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Morph", "Click Actions to expand or collapse the glass group.", func() {
		pieces := []liquidglass.MorphPiece{
			{Label: "Actions", Icon: iconLayers, OnClick: func() { a.morphExpanded = !a.morphExpanded }},
			{Label: "Share", Icon: iconShare, OnClick: func() { a.lastAction = "Morph: Share" }},
			{Label: "Favorite", Icon: iconStar, OnClick: func() { a.lastAction = "Morph: Favorite" }},
			{Label: "Delete", Icon: iconTrash, OnClick: func() { a.lastAction = "Morph: Delete" }},
		}
		ui.Row(c).Justify(ui.Center).FillWidth().Children(func() {
			ui.Box(c).Width(484).Height(56).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				liquidglass.Morph(c, a.morphExpanded, pieces, liquidglass.MorphOptions{Scope: &scope, Gap: 10, Radius: 22})
			})
		})
		if a.lastAction != "" {
			ui.Text(c, a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
	})
}

func (a *app) pagerPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Page Control is a glass pill of small page dots with a brighter, larger dot on the current page; edge dots shrink when more pages lie past them. Click, drag across the dots to scrub, or use the arrow keys once focused.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Page Control", "Click, drag across the dots, or use the arrow keys.", func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			liquidglass.PageControl(c, &a.pageIndex, 5, liquidglass.PageControlOptions{Scope: &scope, Label: "Page"})
			ui.Textf(c, "Page %d of 5", a.pageIndex+1).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		})
		ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
			liquidglass.PageControl(c, &a.pageIndexLong, 12, liquidglass.PageControlOptions{Scope: &scope, Label: "Long pages", MaxVisible: 5})
			ui.Textf(c, "Page %d of 12 (window of 5)", a.pageIndexLong+1).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		})
	})
}

func (a *app) barsPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Toolbars group compact glass buttons. Tab bars carry a refracting lens that follows the selected tab and can be dragged across the bar.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Bars", "Drag the selected tab's lens across the others, or pull past either end.", func() {
		items := []liquidglass.ToolbarItem{
			{Label: "Back", Icon: iconHome, OnClick: func() { a.lastAction = "Toolbar: Back" }},
			{Label: "Search", Icon: iconSearch, OnClick: func() { a.lastAction = "Toolbar: Search" }},
			{Separator: true},
			{Label: "New", Icon: iconPlus, OnClick: func() { a.lastAction = "Toolbar: New" }},
			{Spacer: true},
			{Label: "Settings", Icon: iconGear, OnClick: func() { a.lastAction = "Toolbar: Settings" }},
		}
		liquidglass.Toolbar(c, items, liquidglass.ToolbarOptions{Scope: &scope, Label: "Demo toolbar"})
		tabs := []liquidglass.Tab{
			{Label: "Home", Icon: iconHome},
			{Label: "Search", Icon: iconSearch},
			{Label: "Files", Icon: iconFolder},
			{Label: "Favorites", Icon: iconStar},
		}
		liquidglass.TabBar(c, &a.tab, tabs, liquidglass.TabBarOptions{Scope: &scope, Label: "Demo tabs"})
		names := []string{"Home page", "Search results", "Files", "Favorites"}
		ui.Box(c).FillWidth().Padding(14).Radius(14).Background(ui.RGBA(255, 255, 255, 0.10)).Children(func() {
			ui.Text(c, names[a.tab]).FontSize(13).TextColor(ui.RGB(255, 255, 255))
		})
		if a.lastAction != "" {
			ui.Text(c, a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
	})
	_ = t
}

func (a *app) menusPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Menus are drawn in the window on every platform with a glass panel. They keep keyboard navigation, type-ahead, shortcuts, check and radio items and submenus.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Menus", "Open the menu or right-click the file row.", func() {
		items := []liquidglass.MenuItem{
			{Label: "Options", Heading: true},
			{Label: "Rename", Icon: iconFolder, Shortcut: "⌘R", OnChoose: func() { a.lastAction = "Rename" }},
			{Label: "Share", Icon: iconShare, Subtitle: "Send to a contact", OnChoose: func() { a.lastAction = "Share" }},
			{Label: "Duplicate", Icon: iconLayers, OnChoose: func() { a.lastAction = "Duplicate" }},
			{Label: "Pinned", Icon: iconStar, Checkable: true, Checked: a.checked, OnChoose: func() { a.checked = !a.checked; a.lastAction = "Toggled pinned" }},
			{Separator: true},
			{Label: "Sort by", Icon: iconSearch, Submenu: []liquidglass.MenuItem{
				{Label: "Name", Radio: true, Checked: a.sortBy == "Name", OnChoose: func() { a.sortBy = "Name"; a.lastAction = "Sort by Name" }},
				{Label: "Date", Radio: true, Checked: a.sortBy == "Date", OnChoose: func() { a.sortBy = "Date"; a.lastAction = "Sort by Date" }},
				{Label: "Size", Radio: true, Checked: a.sortBy == "Size", OnChoose: func() { a.sortBy = "Size"; a.lastAction = "Sort by Size" }},
			}},
			{Separator: true},
			{Label: "Move to Trash", Icon: iconTrash, Danger: true, OnChoose: func() { a.lastAction = "Moved to Trash" }},
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			liquidglass.Menu(c, "Options", items, liquidglass.MenuOptions{Scope: &scope, Icon: iconGear})
			ui.Text(c, "Current sort: "+a.sortBy).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		})
		row := ui.Box(c).FillWidth().Padding(10, 14).Radius(12).Background(ui.RGBA(255, 255, 255, 0.10)).Gap(4).Children(func() {
			ui.Text(c, "Report-2026.pdf").FontSize(13).Bold().TextColor(ui.RGB(255, 255, 255))
			ui.Text(c, "Right-click this row for its context menu").FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.62))
		})
		liquidglass.ContextMenu(c, row, []liquidglass.MenuItem{
			{Label: "Open", OnChoose: func() { a.lastAction = "Open" }},
			{Label: "Get Info", OnChoose: func() { a.lastAction = "Get Info" }},
			{Label: "Archive", Disabled: true, OnChoose: func() {}},
			{Separator: true},
			{Label: "Delete", Danger: true, OnChoose: func() { a.lastAction = "Delete" }},
		}, liquidglass.ContextMenuOptions{Scope: &scope})
		if a.lastAction != "" {
			ui.Text(c, "Last action: "+a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
	})
	_ = t
}

func (a *app) selectPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Select is a glass pill showing the chosen option. Tapping it stretches its pill frame open in place around the chosen option into the grouped list, which folds back into the trigger when closed.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Select", "Tap the pill: the list grows out of the trigger in place.", func() {
		groups := []liquidglass.SelectGroup{
			{Label: "Fruits", Options: []liquidglass.SelectOption{
				{Value: "Apple", Label: "Apple", Icon: iconApple},
				{Value: "Banana", Label: "Banana", Icon: iconBanana},
				{Value: "Blueberry", Label: "Blueberry", Icon: iconBerry, Disabled: true},
				{Value: "Grapes", Label: "Grapes", Icon: iconBerry},
			}},
			{Label: "Vegetables", Options: []liquidglass.SelectOption{
				{Value: "Carrot", Label: "Carrot", Icon: iconLeaf},
				{Value: "Broccoli", Label: "Broccoli", Icon: iconLeaf},
				{Value: "Spinach", Label: "Spinach", Icon: iconLeaf},
			}},
		}
		// Leave room above and below the trigger so the list can expand
		// around the chosen option, which stays at the trigger's position.
		ui.Box(c).Height(130)
		ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
			liquidglass.Select(c, &a.selectValue, groups, liquidglass.SelectOptions{
				Scope: &scope, Label: "Produce", Width: 280,
				OnChange: func(v string) { a.lastAction = "Selected " + v },
			})
			ui.Text(c, "Selected: "+a.selectValue).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		})
		if a.lastAction != "" {
			ui.Text(c, a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.62))
		}
		ui.Box(c).Height(300)
	})
}

func (a *app) fieldsPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Search Field, Text Field and Composer are glass pills with a glowing blue focus ring; Search clears, Composer sends. Notice is a glass banner with an optional action and dismiss button.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Fields", "Type to search, fill a field, send a message, or act on the notice.", func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			liquidglass.SearchField(c, &a.searchQuery, liquidglass.SearchFieldOptions{
				Scope: &scope, Label: "Search library", Placeholder: "Search library", Width: 300,
			})
			if a.searchQuery != "" {
				ui.Textf(c, "Searching for %q", a.searchQuery).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			liquidglass.TextField(c, &a.textValue, liquidglass.TextFieldOptions{
				Scope: &scope, Label: "Display name", Placeholder: "Display name", Width: 300,
			})
			if a.textValue != "" {
				ui.Textf(c, "Hello, %s", a.textValue).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			liquidglass.Composer(c, &a.composerText, liquidglass.ComposerOptions{
				Scope: &scope, Label: "Composer message", Placeholder: "Write a message", Width: 300,
				OnSend: func(message string) { a.lastSent = message; a.lastAction = "Composer: sent" },
			})
			if a.lastSent != "" {
				ui.Text(c, "Sent: "+a.lastSent).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
			}
		})
		if !a.noticeHidden {
			liquidglass.Notice(c, liquidglass.NoticeOptions{
				Scope: &scope, Icon: iconShare, Accent: ui.Hex("#7CA4FF"),
				Title: "Update available", Message: "A new version of Liquid Glass is ready to install.",
				ActionLabel: "Install", OnAction: func() { a.lastAction = "Notice: Install" },
				OnDismiss: func() { a.noticeHidden = true },
			})
		} else {
			if liquidglass.Button(c, "Restore notice", liquidglass.ButtonOptions{Scope: &scope, Compact: true}).Clicked() {
				a.noticeHidden = false
			}
		}
		if a.lastAction != "" {
			ui.Text(c, a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
	})
}

func (a *app) colorPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Color Picker is a hue and saturation wheel. Pressing it lifts the knob into a clear glass lens that follows the pointer, holding the exact color at its centre; arrow keys turn hue and change saturation.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Color Picker", "Press or drag on the wheel, or use the arrow keys once focused.", func() {
		ui.Row(c).Gap(24).AlignItems(ui.Center).Children(func() {
			liquidglass.ColorPicker(c, &a.colorValue, liquidglass.ColorPickerOptions{
				Scope: &scope, Label: "Color", Size: 200,
			})
			ui.Column(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(72, 72).Radius(20).Background(ui.Hex(a.colorValue)).
					Border(1, ui.RGBA(255, 255, 255, 0.35))
				ui.Textf(c, "Color %s", a.colorValue).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.82)).SingleLine()
			})
		})
	})
}

func (a *app) overlaysPage(c *ui.Context) {
	scope := a.scope(c)
	t := c.Theme()
	ui.Text(c, "Dialogs and action sheets spring in over a dimmed backdrop; popovers and callouts anchor to the control that opened them and close on Escape or a click outside.").
		FontSize(13).TextColor(t.TextMuted)
	demoBackdrop(c, "Overlays", "Open the dialog, action sheet, popover or callout below.", func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			if liquidglass.Button(c, "Open dialog", liquidglass.ButtonOptions{Scope: &scope, Prominent: true}).Clicked() {
				a.dialogOpen = true
			}
			if liquidglass.Button(c, "Open action sheet", liquidglass.ButtonOptions{Scope: &scope, Icon: iconFolder}).Clicked() {
				a.sheetOpen = true
			}
			anchor := liquidglass.Button(c, "Show popover", liquidglass.ButtonOptions{Scope: &scope, Icon: iconLayers})
			if anchor.Clicked() {
				a.popoverOpen = !a.popoverOpen
			}
			liquidglass.Popover(c, anchor, &a.popoverOpen, liquidglass.PopoverOptions{
				Scope: &scope,
				Title: "Popover",
				Content: func() {
					ui.Text(c, "Anchored glass panel").FontSize(13).TextColor(t.Text)
					ui.Text(c, "Click outside or press Escape to close.").FontSize(12).TextColor(t.TextMuted)
				},
			})
			tipAnchor := liquidglass.Button(c, "Show callout", liquidglass.ButtonOptions{Scope: &scope, Icon: iconStar})
			if tipAnchor.Clicked() {
				a.calloutOpen = !a.calloutOpen
			}
			liquidglass.Callout(c, tipAnchor, &a.calloutOpen, liquidglass.CalloutOptions{
				Scope: &scope, Title: "Callout", Width: 240,
				Content: func() {
					ui.Text(c, "A glass bubble with a tip pointing at its anchor.").FontSize(12.5).TextColor(t.TextMuted)
				},
			})
		})
		if a.lastAction != "" {
			ui.Text(c, "Last action: "+a.lastAction).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.78))
		}
		liquidglass.Dialog(c, &a.dialogOpen, liquidglass.DialogOptions{
			Scope:       &scope,
			Title:       "Delete report?",
			Description: "This removes report.pdf from all synced devices. This cannot be undone.",
			Actions: []liquidglass.DialogAction{
				{Label: "Cancel"},
				{Label: "Delete", Danger: true, OnClick: func() { a.lastAction = "Dialog: deleted" }},
			},
		})
		liquidglass.ActionSheet(c, &a.sheetOpen, liquidglass.ActionSheetOptions{
			Scope: &scope, Title: "File options", Description: "Choose what to do with report.pdf.",
			Actions: []liquidglass.ActionSheetAction{
				{Label: "Keep both", Primary: true, Icon: iconLayers, OnClick: func() { a.lastAction = "Sheet: keep both" }},
				{Label: "Replace", Danger: true, Icon: iconTrash, OnClick: func() { a.lastAction = "Sheet: replace" }},
			},
			CancelLabel: "Cancel",
		})
	})
}
