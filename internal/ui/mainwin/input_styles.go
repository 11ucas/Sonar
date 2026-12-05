package mainwin

import (
	"github.com/egoist/mygo/ui"
)

const inputCaretWidth float32 = 2

func (a *App) styledTextInput(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value).Grow(1).
		Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
		CaretColor(a.palette.AccentInfo).CaretWidth(inputCaretWidth)
}

func (a *App) highlightFocusedInputFrame(frame ui.Element) {
	if frame.FocusWithin() {
		frame.Border(1, a.palette.AccentInfo)
	}
}

func (a *App) highlightFocusedInputUnderline(frame ui.Element) {
	if frame.FocusWithin() {
		frame.BorderColor(a.palette.AccentInfo)
	}
}
