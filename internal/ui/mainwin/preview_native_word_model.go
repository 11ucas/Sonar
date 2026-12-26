package mainwin

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/egoist/mygo/ui"
)

// Native Word preview layout constants. Word page geometry and run font
// sizes are parsed in CSS pixels at 96 DPI / points; everything scales with
// the document zoom.
const (
	nativeWordMinZoom             = float32(0.35)
	nativeWordMaxZoom             = float32(3.0)
	nativeWordDefaultZoom         = float32(1.0)
	nativeWordBaseFontPt          = 11.0
	nativeWordBaseLineHeight      = float32(1.45)
	nativeWordDefaultFont         = "Calibri, Segoe UI, PingFang SC, Microsoft YaHei, sans-serif"
	nativeWordFullRenderMaxBlocks = 250
	nativeWordMaxMatches          = 5000
	nativeWordViewportPadX        = float32(24)
	nativeWordViewportPadTop      = float32(22)
	nativeWordViewportPadBottom   = float32(84)
	nativeWordViewportScrollbar   = float32(8)
	nativeWordTableMinCol         = float32(28)
	nativeWordTablePadX           = float32(7)
	nativeWordTablePadY           = float32(4)
	nativeWordListMarkerWidth     = float32(26)
	nativeWordListMarkerGap       = float32(8)
)

var (
	nativeWordPaperColor       = ui.Hex("#FFFFFF")
	nativeWordTextColor        = ui.Hex("#1F2328")
	nativeWordMutedTextColor   = ui.Hex("#6B7280")
	nativeWordLinkColor        = ui.Hex("#1A66D6")
	nativeWordHighlightColor   = ui.Hex("#FFE58F")
	nativeWordTableBorderColor = ui.Hex("#C7CED8")
	nativeWordTableHeaderColor = ui.Hex("#EEF2F7")
	nativeWordTableHeadText    = ui.Hex("#1F2328")
	nativeWordImagePlaceholder = ui.Hex("#E9ECEF")
	nativeWordImageBorderColor = ui.Hex("#B6BEC9")
	nativeWordPageBreakColor   = ui.Hex("#D5DAE1")
)

// nativeWordParagraphSpacing returns the scaled top/bottom margins used for
// a paragraph. Word documents inherit spacing through styles; when a style
// carries none we keep the retired plugin's small default rhythm.
func nativeWordParagraphSpacing(p *preview.WordParagraph, zoom float32) (top, bottom float32) {
	if p == nil {
		return 0, 5 * zoom
	}
	top = float32(p.MarginTop) * zoom
	bottom = float32(p.MarginBottom) * zoom
	if p.MarginTop == 0 && p.Heading > 0 {
		top = 8 * zoom
	}
	if p.MarginBottom == 0 {
		bottom = 5 * zoom
	}
	return top, bottom
}

func nativeWordNormalizePage(page preview.WordPageSetup) preview.WordPageSetup {
	if page.Width <= 0 {
		page.Width = 816
	}
	if page.Height <= 0 {
		page.Height = 1056
	}
	if page.MarginTop < 0 {
		page.MarginTop = 0
	}
	if page.MarginRight < 0 {
		page.MarginRight = 0
	}
	if page.MarginBottom < 0 {
		page.MarginBottom = 0
	}
	if page.MarginLeft < 0 {
		page.MarginLeft = 0
	}
	return page
}

func nativeWordContentWidth(page preview.WordPageSetup, zoom float32) float32 {
	page = nativeWordNormalizePage(page)
	w := float32(page.Width-page.MarginLeft-page.MarginRight) * zoom
	if w < 60*zoom {
		w = 60 * zoom
	}
	if w < 1 {
		w = 1
	}
	return w
}

func nativeWordClampZoom(z float32) float32 {
	if z < nativeWordMinZoom {
		z = nativeWordMinZoom
	}
	if z > nativeWordMaxZoom {
		z = nativeWordMaxZoom
	}
	return float32(math.Round(float64(z)*100)) / 100
}

func nativeWordFitZoom(availWidth float32, pageWidth int) float32 {
	if pageWidth < 200 {
		pageWidth = 200
	}
	if availWidth <= 0 {
		return 1
	}
	return nativeWordClampZoom(availWidth / float32(pageWidth))
}

func nativeWordStepZoom(z float32, dir int) float32 {
	return nativeWordClampZoom(z + float32(dir)*0.1)
}

func nativeWordColor(raw string, fallback ui.Color) ui.Color {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return fallback
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return fallback
		}
	}
	return ui.Hex(s)
}

func nativeWordFontSizePx(run preview.WordRun, zoom float32) float32 {
	pt := run.FontSize
	if pt <= 0 {
		pt = nativeWordBaseFontPt
	}
	size := float32(pt) * (4.0 / 3.0) * zoom
	if size < 1 {
		size = 1
	}
	return size
}

func nativeWordBaseFontPx(zoom float32) float32 {
	return nativeWordFontSizePx(preview.WordRun{}, zoom)
}

func nativeWordApplyCaps(text string, caps bool) string {
	if !caps || text == "" {
		return text
	}
	return strings.ToUpper(text)
}

func nativeWordBaselineShift(run preview.WordRun, zoom float32) float32 {
	size := nativeWordFontSizePx(run, zoom)
	if run.Superscript && !run.Subscript {
		return size * 0.4
	}
	if run.Subscript && !run.Superscript {
		return -size * 0.2
	}
	return 0
}

func nativeWordFontStack(family string) string {
	f := strings.TrimSpace(family)
	if f == "" {
		return nativeWordDefaultFont
	}
	return f + ", " + nativeWordDefaultFont
}

func nativeWordIsCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
}

// nativeWordFontSegment is one contiguous piece of a run rendered with a
// single font stack.
type nativeWordFontSegment struct {
	Text string
	Font string
}

// nativeWordFontSegments splits a run by FontFamily/FontEastAsia when both
// are present and differ, assigning CJK characters to the East Asian font
// and everything else to the Latin font. Otherwise one font is used.
func nativeWordFontSegments(text string, run preview.WordRun) []nativeWordFontSegment {
	if text == "" {
		return nil
	}
	latin := strings.TrimSpace(run.FontFamily)
	east := strings.TrimSpace(run.FontEastAsia)
	switch {
	case latin == "" && east == "":
		return []nativeWordFontSegment{{Text: text, Font: nativeWordDefaultFont}}
	case east == "":
		return []nativeWordFontSegment{{Text: text, Font: nativeWordFontStack(latin)}}
	case latin == "":
		return []nativeWordFontSegment{{Text: text, Font: nativeWordFontStack(east)}}
	case strings.EqualFold(latin, east):
		return []nativeWordFontSegment{{Text: text, Font: nativeWordFontStack(latin)}}
	}
	var out []nativeWordFontSegment
	var b strings.Builder
	curCJK := false
	have := false
	flush := func() {
		if b.Len() == 0 {
			return
		}
		family := latin
		if curCJK {
			family = east
		}
		out = append(out, nativeWordFontSegment{Text: b.String(), Font: nativeWordFontStack(family)})
		b.Reset()
	}
	for _, r := range text {
		cjk := nativeWordIsCJK(r)
		if have && cjk != curCJK {
			flush()
		}
		curCJK = cjk
		have = true
		b.WriteRune(r)
	}
	flush()
	return out
}

// nativeWordImageDisplaySize computes the inline image box size in DIPs from
// the parsed Word dimensions, falling back to the decoded bitmap's intrinsic
// aspect ratio (or a placeholder box while loading). The result is scaled by
// zoom and clamped to the available content width, mirroring the retired CSS
// max-width:100% rule.
func nativeWordImageDisplaySize(img preview.WordImage, entry *nativeWordImageEntry, zoom, availWidth float32) (w, h float32) {
	if zoom <= 0 {
		zoom = 1
	}
	var iw, ih float32
	if entry != nil && entry.bmp != nil {
		iw, ih = ui.ImageSize(entry.bmp)
	}
	baseW, baseH := float32(img.Width), float32(img.Height)
	switch {
	case baseW > 0 && baseH > 0:
	case baseW > 0 && iw > 0 && ih > 0:
		baseH = baseW * ih / iw
	case baseH > 0 && iw > 0 && ih > 0:
		baseW = baseH * iw / ih
	case iw > 0 && ih > 0:
		baseW, baseH = iw, ih
	case baseW > 0:
		baseH = baseW * 0.66
	case baseH > 0:
		baseW = baseH * 1.5
	default:
		baseW, baseH = 160, 72
	}
	w, h = baseW*zoom, baseH*zoom
	if availWidth > 0 && w > availWidth {
		scale := availWidth / w
		w = availWidth
		h *= scale
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// Table layout ---------------------------------------------------------------

// nativeWordCellPlacement assigns a parsed table cell to its explicit grid
// row/column. The parser removes vMerge continuation cells into RowSpan and
// folds horizontal merges into ColSpan, so cell columns must skip cells
// occupied by spans from earlier rows.
type nativeWordCellPlacement struct {
	Row     int
	Col     int
	RowSpan int
	ColSpan int
	Cell    preview.WordTableCell
}

type nativeWordTableLayout struct {
	Cols       int
	Rows       int
	Widths     []float32
	TableWidth float32
	Placements []nativeWordCellPlacement
}

// nativeWordLayoutTable resolves cell positions, merges, and scaled column
// widths for one Word table. ColWidths are normalized to the available
// content width; cells' WidthPx/WidthPct fill missing columns when needed.
// Tables with too many columns for the available width keep a minimum column
// width and are rendered inside a horizontal scroll container.
func nativeWordLayoutTable(tbl preview.WordTable, availWidth, zoom float32) nativeWordTableLayout {
	if zoom <= 0 {
		zoom = 1
	}
	if availWidth <= 0 {
		availWidth = 600
	}
	var placements []nativeWordCellPlacement
	occupied := make(map[int]int) // col -> first row that is free again
	maxCols := len(tbl.ColWidths)
	maxRow := len(tbl.Rows)
	for r := range tbl.Rows {
		row := &tbl.Rows[r]
		col := 0
		for _, cell := range row.Cells {
			for occupied[col] > r {
				col++
			}
			cs := cell.ColSpan
			if cs < 1 {
				cs = 1
			}
			if cs > 64 {
				cs = 64
			}
			rs := cell.RowSpan
			if rs < 1 {
				rs = 1
			}
			placements = append(placements, nativeWordCellPlacement{
				Row: r, Col: col, RowSpan: rs, ColSpan: cs, Cell: cell,
			})
			for c := col; c < col+cs; c++ {
				if end := r + rs; occupied[c] < end {
					occupied[c] = end
				}
			}
			col += cs
			if col > maxCols {
				maxCols = col
			}
			if end := r + rs; end > maxRow {
				maxRow = end
			}
		}
	}
	if maxCols < 1 {
		maxCols = 1
	}
	if maxRow < 1 {
		maxRow = 1
	}

	widths := make([]float32, maxCols)
	for i, w := range tbl.ColWidths {
		if i >= maxCols {
			break
		}
		if w > 0 {
			widths[i] = float32(w)
		}
	}
	// Cells with explicit width fill columns lacking a grid width.
	for _, pl := range placements {
		if pl.Col >= maxCols || widths[pl.Col] > 0 || pl.ColSpan != 1 {
			continue
		}
		if pl.Cell.WidthPx > 0 {
			widths[pl.Col] = float32(pl.Cell.WidthPx)
		} else if pl.Cell.WidthPct > 0 {
			widths[pl.Col] = availWidth * float32(pl.Cell.WidthPct) / 100
		}
	}
	var sum float32
	known := 0
	for _, w := range widths {
		if w > 0 {
			sum += w
			known++
		}
	}
	fill := float32(1)
	switch {
	case known > 0:
		fill = sum / float32(known)
	case maxCols > 0:
		fill = availWidth / float32(maxCols)
	}
	var total float32
	for i := range widths {
		if widths[i] <= 0 {
			widths[i] = fill
		}
		total += widths[i]
	}
	if total <= 0 {
		total = float32(maxCols)
		for i := range widths {
			widths[i] = 1
		}
	}
	tableWidth := availWidth
	if minWidth := float32(maxCols) * nativeWordTableMinCol * zoom; tableWidth < minWidth {
		tableWidth = minWidth
	}
	for i := range widths {
		widths[i] = widths[i] / total * tableWidth
	}
	return nativeWordTableLayout{
		Cols:       maxCols,
		Rows:       maxRow,
		Widths:     widths,
		TableWidth: tableWidth,
		Placements: placements,
	}
}

// Search ---------------------------------------------------------------------

// nativeWordSearchMatch identifies one case-insensitive text match inside a
// paragraph. start and length are rune offsets into the paragraph's
// concatenated run text. block is the top-level block index to scroll to.
type nativeWordSearchMatch struct {
	block  int
	para   *preview.WordParagraph
	start  int
	length int
}

type nativeWordMatchSpan struct {
	start  int
	length int
}

func nativeWordParagraphSearchText(p *preview.WordParagraph) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	for _, r := range p.Runs {
		if r.Text != "" {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// nativeWordFindTextMatches finds non-overlapping case-insensitive matches of
// query in text using rune offsets, capped at limit.
func nativeWordFindTextMatches(text, query string, limit int) []nativeWordMatchSpan {
	if text == "" || query == "" || limit <= 0 {
		return nil
	}
	tr := []rune(text)
	qr := []rune(query)
	if len(qr) == 0 || len(qr) > len(tr) {
		return nil
	}
	lower := make([]rune, len(tr))
	for i, r := range tr {
		lower[i] = unicode.ToLower(r)
	}
	ql := make([]rune, len(qr))
	for i, r := range qr {
		ql[i] = unicode.ToLower(r)
	}
	var out []nativeWordMatchSpan
	for i := 0; i+len(ql) <= len(lower) && len(out) < limit; {
		matched := true
		for j := range ql {
			if lower[i+j] != ql[j] {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, nativeWordMatchSpan{start: i, length: len(ql)})
			i += len(ql)
		} else {
			i++
		}
	}
	return out
}

func nativeWordWalkParagraphsInBlock(block int, blocks []preview.WordBlock, fn func(int, *preview.WordParagraph)) {
	for i := range blocks {
		b := &blocks[i]
		switch b.Type {
		case "paragraph":
			if b.Paragraph != nil {
				fn(block, b.Paragraph)
			}
		case "table":
			if b.Table == nil {
				continue
			}
			for ri := range b.Table.Rows {
				for ci := range b.Table.Rows[ri].Cells {
					nativeWordWalkParagraphsInBlock(block, b.Table.Rows[ri].Cells[ci].Blocks, fn)
				}
			}
		}
	}
}

// nativeWordWalkParagraphs visits every paragraph in document order, including
// nested table cells, passing the top-level block index it belongs to.
func nativeWordWalkParagraphs(blocks []preview.WordBlock, fn func(int, *preview.WordParagraph)) {
	for i := range blocks {
		nativeWordWalkParagraphsInBlock(i, blocks[i:i+1], fn)
	}
}

func nativeWordSearchBlocks(blocks []preview.WordBlock, query string, limit int) []nativeWordSearchMatch {
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil
	}
	var out []nativeWordSearchMatch
	nativeWordWalkParagraphs(blocks, func(block int, p *preview.WordParagraph) {
		if len(out) >= limit {
			return
		}
		text := nativeWordParagraphSearchText(p)
		for _, sp := range nativeWordFindTextMatches(text, query, limit-len(out)) {
			out = append(out, nativeWordSearchMatch{block: block, para: p, start: sp.start, length: sp.length})
		}
	})
	return out
}

// nativeWordTextSegment is a slice of one run's text with highlight state.
type nativeWordTextSegment struct {
	Text      string
	Highlight bool
	Match     int // index in the paragraph's match slice, or -1
}

// nativeWordSplitRunSegments splits one run's text at the paragraph-level
// match boundaries intersecting [runStart, runStart+runeLen(text)).
func nativeWordSplitRunSegments(text string, runStart int, matches []nativeWordSearchMatch) []nativeWordTextSegment {
	if text == "" {
		return nil
	}
	runes := []rune(text)
	n := len(runes)
	if n == 0 {
		return nil
	}
	runEnd := runStart + n
	bounds := map[int]struct{}{0: {}, n: {}}
	has := false
	for i := range matches {
		m := matches[i]
		s, e := m.start, m.start+m.length
		if s < runStart {
			s = runStart
		}
		if e > runEnd {
			e = runEnd
		}
		if s >= e {
			continue
		}
		has = true
		bounds[s-runStart] = struct{}{}
		bounds[e-runStart] = struct{}{}
	}
	if !has {
		return []nativeWordTextSegment{{Text: text, Match: -1}}
	}
	positions := make([]int, 0, len(bounds))
	for p := range bounds {
		positions = append(positions, p)
	}
	sort.Ints(positions)
	out := make([]nativeWordTextSegment, 0, len(positions)-1)
	for k := 0; k+1 < len(positions); k++ {
		a, b := positions[k], positions[k+1]
		if a < 0 || b > n || a >= b {
			continue
		}
		matchIdx := -1
		for i := range matches {
			m := matches[i]
			ms := m.start - runStart
			me := ms + m.length
			if a >= ms && b <= me {
				matchIdx = i
				break
			}
		}
		out = append(out, nativeWordTextSegment{
			Text:      string(runes[a:b]),
			Highlight: matchIdx >= 0,
			Match:     matchIdx,
		})
	}
	return out
}
