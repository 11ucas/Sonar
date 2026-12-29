# MyGo Liquid Glass

Liquid Glass components for [MyGo](https://github.com/egoist/mygo) desktop
user interfaces: glass surfaces with real backdrop refraction, springy
lenses that follow the pointer, and accessible controls built only on MyGo's
public API (`ui`, `ui/shader` and `plugins/glass`).

The module lives independently of any application. It can be imported by any
MyGo project:

```sh
go get github.com/11ucas/mygo-liquid-glass
```

Requires Go 1.27+ and MyGo v0.11.1 or later.

## Quick start

```go
package main

import (
	"log"

	liquidglass "github.com/11ucas/mygo-liquid-glass"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type app struct {
	view     int
	notify   bool
	volume   float64
}

func (a *app) viewTree(c *ui.Context) {
	scope := liquidglass.DefaultScope(c)
	ui.Column(c).Padding(24).Gap(14).Children(func() {
		// A segmented control with a traveling refracting lens.
		liquidglass.Segmented(c, &a.view, []string{"Day", "Week", "Month"},
			liquidglass.SegmentedOptions{Scope: &scope, Label: "View"})

		// A switch whose knob is a refracting lens.
		liquidglass.Switch(c, &a.notify,
			liquidglass.SwitchOptions{Scope: &scope}).Label("Notifications")

		// A slider with a lens thumb.
		liquidglass.Slider(c, &a.volume, 0, 100,
			liquidglass.SliderOptions{Scope: &scope, Label: "Volume"})

		// A button that reports Clicked for pointer, Enter and Space.
		if liquidglass.Button(c, "Save",
			liquidglass.ButtonOptions{Scope: &scope, Prominent: true}).Clicked() {
			// save
		}
	})
}

func main() {
	a := &app{volume: 60}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Liquid Glass",
			Width:   520,
			Height:  360,
			Content: ui.View(a.viewTree),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

## Gallery

The repository includes a gallery window that demonstrates every component
over colorful backdrops where refraction is visible:

```sh
cd liquidglass
go run ./examples/gallery
```

## How it works

- Regular glass surfaces use MyGo's `plugins/glass` (`glass.Glass`,
  `glass.Group`, `glass.Blur`), which draws the same pixels with Metal, HLSL
  and GLSL shaders and a CPU renderer on every platform.
- Traveling lenses and pointer highlights are written in `ui/shader`'s Go
  shader language and sample the backdrop (`backdropSample`) to magnify and
  bend what is behind the control, with a slight chromatic split and a
  specular rim. On the CPU renderer, or with Reduce Transparency, lenses fall
  back to the glass plugin's Clear material.
- Controls share a unified 32 DIP default height (28 DIP compact) so buttons,
  select triggers, menu triggers, text/search fields, segmented controls, tab
  bars, sliders, toolbars, page controls and morph pieces line up side by side;
  toggles use a proportional 40×22 track with a 24×16 thumb.
- Switch: a white 24×16 pill thumb on a green/gray capsule track. Holding or
  tapping it lifts the thumb into a clear refracting glass lens (about 44×30
  at full lift, with spring overshoot) that grows past the track and
  pinches/minifies the track and content it covers so they look shrunken
  through the glass; a quick tap stays lifted briefly so the swell is
  visible before it falls back;
  dragging moves it across
  with rubber-band resistance and previews the landing side, committing on
  release, while a tap (or Space/Enter) toggles it.
- Slider thumbs rest as restrained solid capsules, slightly wider than tall,
  then swell and open into transparent, refracting liquid glass lenses that
  pinch and minify the content beneath them while pressed or dragged. Highlights and rim light are kept subtle so content
  stays the focus.
- Tab bar lenses spring between items, stretch while traveling, and swell while
pressed or after a tap (about 24% wider and 60% taller, with a brief hold so
the swell is visible) before settling back. The taller lifted lens turns
into clearer glass that pinches/minifies the covered label, bar and page
content around its rim so they look shrunken through the glass. Segmented
lenses spring between segments and stretch while traveling.

Menus melt into a liquid drop: the trigger shrinks away while a rounded
  glass drop grows from it to the final panel, content settling from slightly
  enlarged and faded, and the drop shrinks back into the trigger on close.
  Context menus grow out of the click point.
- Selects unfold from their trigger's own pill frame: the frame's rounded
  rectangle stretches taller (with a slight liquid width bulge) around the
  chosen row into the full list panel, keeping the chosen option at the
  trigger's absolute position while the list content fades in clipped to the
  frame; closing folds the panel back into the trigger pill (while folding close after
a new choice, the old choice's placement and highlight stay frozen so the
panel does not jump to the new row).
- Motion uses MyGo springs (`ui.AnimateTo`). When a scope has
  `ReduceMotion` set, or MyGo's Reduce Motion preference is on, positions
  jump directly while drags still follow the pointer.
- Controls are built on MyGo's headless bases (`ButtonBase`,
  `SwitchBase`, `SliderBase`, `SegmentedBase`, `TabsBase`,
  `PopoverBase`, `DialogBase` and drawn menus), so keyboard operation,
  focus, screen readers and system preferences behave like native MyGo
  widgets.

## Scope and current version

The API mirrors the 23 top-level components of the
[unzoid/liquid-glass](https://github.com/unzoid/liquid-glass) reference
library. The module now ships **all 23** top-level components across v0.1–v0.3,
plus a MyGo `TextField` companion to `SearchField` for plain glass text inputs.

| Reference component | This package | Status |
|---|---|---|
| GlassScene | `GlassScope` / `DefaultScope` | v0.1 |
| GlassSurface | `Surface` | v0.1 |
| GlassGroup | `Group` / `GroupBuilder` | v0.1 |
| GlassHighlight | `Highlight` | v0.1 |
| GlassButton | `Button` | v0.1 |
| GlassSwitch | `Switch` | v0.1 |
| GlassSlider | `Slider` | v0.1 |
| GlassSegmented | `Segmented` | v0.1 |
| GlassToolbar | `Toolbar` | v0.1 |
| GlassTabBar | `TabBar` / `Tab` | v0.1 |
| GlassMenu | `Menu` / `MenuItem` | v0.1 |
| GlassContextMenu | `ContextMenu` | v0.1 |
| GlassDialog | `Dialog` / `DialogAction` | v0.1 |
| GlassPopover | `Popover` | v0.1 |
| GlassMorph | `Morph` / `MorphPiece` | v0.2 |
| GlassPageControl | `PageControl` | v0.2 |
| GlassSelect | `Select` / `SelectGroup` / `SelectOption` | v0.1 |
| GlassActionSheet | `ActionSheet` / `ActionSheetAction` | v0.2 |
| GlassCallout | `Callout` | v0.2 |
| GlassSearchField | `SearchField` | v0.2 |
| — (MyGo extension) | `TextField` | v0.3 |
| GlassNotice | `Notice` | v0.2 |
| GlassComposer | `Composer` | v0.3 |
| GlassColorPicker | `ColorPicker` | v0.3 |

Sub-components from the React library (Trigger, Popup, Item, Separator,
Spacer, Close and so on) are expressed as Go option structs, data slices and
callbacks instead of separate exports. React hooks and the WebGL worker
runtime are specific to the web library and are not needed on MyGo, whose
window renderer supplies the backdrop directly.

## Theming

Every component takes an optional `Scope`. `DefaultScope(c)` reads the
host window's `ui.Theme` and accessibility preferences; pass a shared scope
to keep components consistent:

```go
theme := liquidglass.DefaultTheme(true) // dark
theme.Accent = ui.Hex("#1E88FF")
scope := liquidglass.NewScope(theme)
```

`Theme` carries surface and clear tints, accent and danger colors, text
colors, borders, dialog overlay and `LensOptions` (magnification,
refraction, dispersion, rim strength and tint).

`Style{Material: liquidglass.Clear}` selects clear glass for a single
surface. `GlassScope.ReduceTransparency` paints opaque, lens-free controls
and is filled from MyGo's Reduce Transparency preference by
`DefaultScope`.

## Limitations

- Backdrop effects can only sample content painted by MyGo's own window
  renderer. Native child views such as `ui.WebView` are not sampled; on
  macOS 26 the glass plugin's native material may still apply.
- Large lenses on a CPU-rendered window fall back to the glass plugin's
  Clear material for speed.
- Lenses are intended for interactive indicators and thumbs; avoid dozens
  of simultaneous backdrop-sampling surfaces in one frame.
- Keyboards, pointer actions and accessibility are covered by
  `ui.NewTester` tests, but visual tuning on high-DPI displays and 120 Hz
  screens should be verified in a real window.

## Development

```sh
cd liquidglass
go test ./...
go vet ./...
go test -bench . ./...
```

## License

Apache-2.0. See `LICENSE` and `NOTICE`.
