package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func buildMatchSpans(displayPath string, matchIndices []int, p theme.Palette) []ui.Span {
	if len(matchIndices) == 0 {
		return []ui.Span{{Text: displayPath, Color: p.TextPrimary}}
	}
	hitSet := make(map[int]bool, len(matchIndices))
	for _, idx := range matchIndices {
		hitSet[idx] = true
	}
	runes := []rune(displayPath)
	var spans []ui.Span
	var buf strings.Builder
	curHit := hitSet[0]

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		if curHit {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextMatch, Weight: 600})
		} else {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextSecondary})
		}
		buf.Reset()
	}

	for i, r := range runes {
		isHit := hitSet[i]
		if i > 0 && isHit != curHit {
			flush()
			curHit = isHit
		}
		buf.WriteRune(r)
	}
	flush()
	return spans
}

func (a *App) kbdHint(c *ui.Context, key, label string) {
	p := a.palette
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
			ui.Text(c, key).FontSize(10.5).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted)
	})
}
