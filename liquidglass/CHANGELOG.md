# Changelog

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
- Controls: `Button`, `Switch`, `Slider`, `Segmented`.
- Bars: `Toolbar`, `TabBar` with draggable, overscroll-stretching lens.
- Overlays: `Menu`, `ContextMenu`, `Select` (expands in place from its trigger), `Dialog`, `Popover`.
- Backdrop-refracting lens and pointer-highlight shaders using `ui/shader`.
- Gallery window in `examples/gallery`.
- Headless tester coverage for every component.
