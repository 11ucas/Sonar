# Changelog

## v0.3.0

- `TextField`: glass text input pill sharing the SearchField focus ring, with
  placeholder, width, disabled, password masking, submit and change callbacks.
- `SearchField`: added `Disabled` and `AutoFocus` options.
- `Select`: added `Height` for compact triggers, `Disabled`, a generic
  `TriggerLeading` builder for custom leading content, and `OnOpenChange`;
  narrow lists hide the empty icon gutter when no option has an icon so short
  labels and the selected check mark stay readable.
- `Menu`: added icon-only triggers (`IconOnly`) and `OnOpenChange`; `Switch`
  now applies pointer and keyboard changes to the caller's binding during the
  next build even when the binding is a local copy.
- `Segmented`: reserves room for the widest label so equal-width segments do
  not ellipsize the active bold label.
- Unified default control sizing: buttons, fields, selects, menus, segmented
  controls, tab bars, sliders, toolbars, page controls and morph pieces align
  on a 32 DIP height (28 DIP compact); `Switch` uses a proportional 40×22
  track with a 24×16 thumb instead of 54×24.
- `Button`: added `IconSize` for custom icon-only sizes and a pointer cursor.
- `Composer`: glass message pill with input, tinted round send button, Enter
  to send, trimming and clearing, disabled state and the glowing focus ring.
- `ColorPicker`: eased HSV color wheel drawn from a cached bitmap, a colored
  knob that lifts into a clear refracting glass lens while pressed, pointer
  dragging, keyboard hue/saturation with Shift steps, disabled state and
  OnChange/OnCommit callbacks. Together with v0.1 and v0.2 this completes all
  23 top-level components of the reference library.

## v0.2.0

- `Morph`: stable-footprint glass group that spreads its pieces from the first
  piece on expand and gathers them back on collapse, with pose springs.
- `PageControl`: glass capsule of page dots with a brighter, larger dot on the
  current page and smaller edge dots when more pages lie past an edge; click and
  drag scrubbing, arrow keys, Home/End/PageUp/PageDown and a sliding window for
  long page counts.
- `ActionSheet`: bottom-aligned glass sheet with title, description, stacked
  action rows and a separate cancel pill, with spring slide-up and dismissal.
- `Dialog`: bouncy scale/shift/fade entrance with a fading scrim, and a faster
  exit animation that also plays for Escape and backdrop dismissal.
- `Callout`: anchored glass bubble with a tip pointing at its anchor, closing
  on Escape or an outside press.
- `SearchField`: glass search pill with magnifier, input, clear button,
  Escape-to-clear, submit handling and a glowing blue focus ring around the
  capsule while the input is focused.
- `Notice`: glass banner with icon, title, message, action button and dismiss
  button.

## v0.1.0

- Initial independent module `github.com/11ucas/mygo-liquid-glass`.
- Glass materials: `Surface`, `Group`, `Highlight`, `GlassScope`/`DefaultScope`.
- Controls: `Button`, `Switch` (40×22 track: white pill thumb on a green/gray track; holding or tapping lifts it into a larger clear glass lens with a bouncy 420 ms rise; quick taps stay lifted briefly before falling back; the lens minifies and pinches the track and content beneath it, dragging across previews the landing side with rubber-band resistance and commits on release, tap/Space/Enter toggle), `Slider`, `Segmented`.
- Bars: `Toolbar`, `TabBar` with a draggable, overscroll-stretching lens that swells about 24% wider and 60% taller while pressed, pinches/minifies the content it covers so it looks shrunken, and holds briefly after a quick tap.
- Overlays: `Menu`, `ContextMenu`, `Select` (its pill frame stretches open into the list in place around the chosen row; closing after a new choice keeps the previous placement and highlight frozen until folded back), `Dialog`, `Popover`.
- Backdrop-refracting lens and pointer-highlight shaders using `ui/shader`.
- Gallery window in `examples/gallery`.
- Headless tester coverage for every component.
