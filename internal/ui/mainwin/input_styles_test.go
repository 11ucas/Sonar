package mainwin

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func TestFocusedInputCaretAndFrame(t *testing.T) {
	for _, palette := range []theme.Palette{theme.Dark, theme.Light} {
		t.Run(palette.Name, func(t *testing.T) {
			app := &App{palette: palette}
			var value string
			tt := ui.NewTester(func(c *ui.Context) {
				frame := ui.Row(c).Width(220).Height(36).PaddingX(10).AlignItems(ui.Center).
					Background(palette.BgInput).Border(1, palette.BorderDefault).Radius(6)
				frame.Children(func() {
					app.styledTextInput(c, &value).Label("input probe")
				})
				app.highlightFocusedInputFrame(frame)
			}, 260, 80)

			want := color.RGBA{R: palette.AccentInfo.R, G: palette.AccentInfo.G, B: palette.AccentInfo.B, A: palette.AccentInfo.A}
			caretArea := image.Rect(6, 6, 214, 30)
			if got := countInputColor(tt.Image(), want, caretArea); got != 0 {
				t.Fatalf("unfocused input shows %d accent pixels", got)
			}

			if err := tt.Click("input probe"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.Focused("input probe") {
				t.Fatal("input did not receive focus")
			}
			if got := maxHorizontalRun(tt.Image(), want, caretArea); got != int(inputCaretWidth) {
				t.Fatalf("caret width = %dpx, want %dpx", got, int(inputCaretWidth))
			}

			tt.Advance(529 * time.Millisecond)
			if got := countInputColor(tt.Image(), want, caretArea); got == 0 {
				t.Fatal("caret disappeared before the blink interval")
			}
			tt.Advance(time.Millisecond)
			if got := countInputColor(tt.Image(), want, caretArea); got != 0 {
				t.Fatalf("caret still shows %d pixels after blinking off", got)
			}
			if got := countInputColor(tt.Image(), want, image.Rect(0, 0, 220, 36)); got == 0 {
				t.Fatal("focused input border disappeared with the blinking caret")
			}
		})
	}
}

func countInputColor(img *image.RGBA, want color.RGBA, area image.Rectangle) int {
	n := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				n++
			}
		}
	}
	return n
}

func maxHorizontalRun(img *image.RGBA, want color.RGBA, area image.Rectangle) int {
	longest := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		run := 0
		for x := area.Min.X; x < area.Max.X; x++ {
			if img.RGBAAt(x, y) == want {
				run++
				longest = max(longest, run)
			} else {
				run = 0
			}
		}
	}
	return longest
}
