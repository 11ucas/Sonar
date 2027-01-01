package mainwin

import (
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/egoist/mygo/ui"
)

func TestNativeWordZoomAndPageGeometry(t *testing.T) {
	if got := nativeWordClampZoom(0.1); got != 0.35 {
		t.Fatalf("clamp low = %v", got)
	}
	if got := nativeWordClampZoom(5); got != 3 {
		t.Fatalf("clamp high = %v", got)
	}
	if got := nativeWordStepZoom(1, 1); got != 1.1 {
		t.Fatalf("step up = %v", got)
	}
	if got := nativeWordStepZoom(0.35, -1); got != 0.35 {
		t.Fatalf("step low clamp = %v", got)
	}
	if got := nativeWordFitZoom(397, 794); got != 0.5 {
		t.Fatalf("fit half = %v", got)
	}
	if got := nativeWordFitZoom(0, 794); got != 1 {
		t.Fatalf("fit unmeasured = %v", got)
	}
	page := nativeWordNormalizePage(preview.WordPageSetup{})
	if page.Width != 816 || page.Height != 1056 {
		t.Fatalf("default page = %+v", page)
	}
	page = nativeWordNormalizePage(preview.WordPageSetup{Width: 794, Height: 1123, MarginLeft: 120, MarginRight: 120, MarginTop: 96, MarginBottom: 96})
	if got := nativeWordContentWidth(page, 1); got != 554 {
		t.Fatalf("content width = %v, want 554", got)
	}
	if got := nativeWordContentWidth(page, 2); got != 1108 {
		t.Fatalf("scaled content width = %v, want 1108", got)
	}
	top, bottom := nativeWordParagraphSpacing(&preview.WordParagraph{}, 1)
	if top != 0 || bottom != 5 {
		t.Fatalf("default spacing = %v/%v", top, bottom)
	}
	top, bottom = nativeWordParagraphSpacing(&preview.WordParagraph{Heading: 1, MarginTop: 0, MarginBottom: 11}, 1)
	if top != 8 || bottom != 11 {
		t.Fatalf("heading spacing = %v/%v", top, bottom)
	}
}

func TestNativeWordRunStyleHelpers(t *testing.T) {
	zoom := float32(1.5)
	run := preview.WordRun{Text: "Hello", Bold: true, Italic: true, Underline: true, Strike: true, FontSize: 14, Color: "#FF0000", Background: "#FFFF00"}
	if got := nativeWordFontSizePx(run, zoom); got < 27.99 || got > 28.01 {
		t.Fatalf("font size = %v, want 28", got)
	}
	if got := nativeWordFontSizePx(preview.WordRun{}, 1); got < 14.66 || got > 14.67 {
		t.Fatalf("default font size = %v", got)
	}
	if got := nativeWordApplyCaps("hello", true); got != "HELLO" {
		t.Fatal("caps not applied")
	}
	if got := nativeWordApplyCaps("hello", false); got != "hello" {
		t.Fatal("caps applied unexpectedly")
	}
	sup := preview.WordRun{FontSize: 12, Superscript: true}
	sub := preview.WordRun{FontSize: 12, Subscript: true}
	if nativeWordBaselineShift(sup, 1) <= 0 || nativeWordBaselineShift(sub, 1) >= 0 || nativeWordBaselineShift(run, 1) != 0 {
		t.Fatal("baseline shifts wrong")
	}
	span := nativeWordBuildRunSpan(run, nativeWordFontSegment{Text: "Hello", Font: nativeWordDefaultFont}, zoom, false, false, false)
	if span.Weight != 700 || !span.Italic || !span.Underline || !span.Strikethrough || span.Color != ui.Hex("#FF0000") || span.Background != ui.Hex("#FFFF00") || span.Size < 27.99 || span.Size > 28.01 {
		t.Fatalf("run span = %+v", span)
	}
	headerSpan := nativeWordBuildRunSpan(preview.WordRun{Text: "H"}, nativeWordFontSegment{Text: "H", Font: nativeWordDefaultFont}, 1, false, true, false)
	if headerSpan.Weight != 600 {
		t.Fatalf("header weight = %d", headerSpan.Weight)
	}
	linkSpan := nativeWordBuildRunSpan(preview.WordRun{Text: "L", Link: "https://example.com"}, nativeWordFontSegment{Text: "L", Font: nativeWordDefaultFont}, 1, false, false, true)
	if linkSpan.Color != nativeWordLinkColor || !linkSpan.Underline {
		t.Fatalf("link span = %+v", linkSpan)
	}
	hl := nativeWordBuildRunSpan(run, nativeWordFontSegment{Text: "Hello", Font: nativeWordDefaultFont}, 1, true, false, false)
	if hl.Background != nativeWordHighlightColor {
		t.Fatalf("highlight did not override background: %+v", hl)
	}
	if got := nativeWordColor("#12abcd", ui.Transparent); got != ui.Hex("#12ABCD") {
		t.Fatalf("valid color = %v", got)
	}
	if got := nativeWordColor("bad", ui.Hex("#010203")); got != ui.Hex("#010203") {
		t.Fatalf("invalid color fallback = %v", got)
	}
}

func TestNativeWordFontSegmentation(t *testing.T) {
	onlyLatin := preview.WordRun{FontFamily: "Calibri", FontEastAsia: "Microsoft YaHei"}
	segs := nativeWordFontSegments("Hello 世界!", onlyLatin)
	want := []string{"Hello ", "世界", "!"}
	if len(segs) != len(want) {
		t.Fatalf("segments = %+v", segs)
	}
	for i, w := range want {
		if segs[i].Text != w {
			t.Fatalf("segment %d text = %q, want %q", i, segs[i].Text, w)
		}
	}
	if !strings.Contains(segs[0].Font, "Calibri") || !strings.Contains(segs[1].Font, "Microsoft YaHei") {
		t.Fatalf("font families = %+v", segs)
	}
	if got := nativeWordFontSegments("plain", preview.WordRun{}); len(got) != 1 || got[0].Font != nativeWordDefaultFont {
		t.Fatalf("default font = %+v", got)
	}
	if got := nativeWordFontSegments("plain", preview.WordRun{FontFamily: "Arial", FontEastAsia: "Arial"}); len(got) != 1 {
		t.Fatalf("same fonts should not split: %+v", got)
	}
	if got := nativeWordFontSegments("中文", preview.WordRun{FontEastAsia: "SimSun"}); len(got) != 1 || !strings.Contains(got[0].Font, "SimSun") {
		t.Fatalf("eastAsia only = %+v", got)
	}
}

func TestNativeWordImageDisplaySize(t *testing.T) {
	w, h := nativeWordImageDisplaySize(preview.WordImage{Width: 200, Height: 100}, nil, 1, 600)
	if w != 200 || h != 100 {
		t.Fatalf("explicit size = %vx%v", w, h)
	}
	w, h = nativeWordImageDisplaySize(preview.WordImage{Width: 200, Height: 100}, nil, 2, 300)
	if w != 300 || h != 150 {
		t.Fatalf("clamped scaled size = %vx%v", w, h)
	}
	w, h = nativeWordImageDisplaySize(preview.WordImage{}, nil, 1, 600)
	if w != 160 || h != 72 {
		t.Fatalf("placeholder size = %vx%v", w, h)
	}
	w, h = nativeWordImageDisplaySize(preview.WordImage{Height: 50}, nil, 1, 600)
	if w != 75 || h != 50 {
		t.Fatalf("height only size = %vx%v", w, h)
	}
}

func TestNativeWordTableLayoutMergesAndWidths(t *testing.T) {
	tbl := preview.WordTable{
		ColWidths: []int{160, 160, 160},
		Rows: []preview.WordTableRow{
			{Header: true, Cells: []preview.WordTableCell{
				{ColSpan: 2, Background: "#D9EAF7"},
				{RowSpan: 2, VAlign: "middle"},
			}},
			{Cells: []preview.WordTableCell{
				{WidthPx: 100},
				{WidthPx: 200},
			}},
		},
	}
	layout := nativeWordLayoutTable(tbl, 480, 1)
	if layout.Cols != 3 || layout.Rows != 2 {
		t.Fatalf("grid dims = %dx%d", layout.Cols, layout.Rows)
	}
	if layout.TableWidth != 480 || len(layout.Widths) != 3 {
		t.Fatalf("layout width = %v widths=%v", layout.TableWidth, layout.Widths)
	}
	var sum float32
	for _, w := range layout.Widths {
		sum += w
	}
	if sum < 479 || sum > 481 {
		t.Fatalf("normalized widths sum = %v", sum)
	}
	if len(layout.Placements) != 4 {
		t.Fatalf("placements = %+v", layout.Placements)
	}
	p0, p1, p2, p3 := layout.Placements[0], layout.Placements[1], layout.Placements[2], layout.Placements[3]
	if p0.Row != 0 || p0.Col != 0 || p0.ColSpan != 2 || p0.RowSpan != 1 {
		t.Fatalf("header merged placement = %+v", p0)
	}
	if p1.Row != 0 || p1.Col != 2 || p1.RowSpan != 2 {
		t.Fatalf("tall placement = %+v", p1)
	}
	// Row 1's two cells must skip the column occupied by the RowSpan above.
	if p2.Row != 1 || p2.Col != 0 || p3.Row != 1 || p3.Col != 1 {
		t.Fatalf("row 1 placement = %+v, %+v", p2, p3)
	}
	// Without grid widths, WidthPx columns are used as relative weights.
	tbl2 := preview.WordTable{Rows: []preview.WordTableRow{{Cells: []preview.WordTableCell{{WidthPx: 100}, {WidthPx: 300}}}}}
	layout2 := nativeWordLayoutTable(tbl2, 400, 1)
	if layout2.Widths[0] != 100 || layout2.Widths[1] != 300 {
		t.Fatalf("cell width fallback = %v", layout2.Widths)
	}
	// WidthPct fallback.
	tbl3 := preview.WordTable{Rows: []preview.WordTableRow{{Cells: []preview.WordTableCell{{WidthPct: 25}, {WidthPx: 300}}}}}
	layout3 := nativeWordLayoutTable(tbl3, 400, 1)
	if layout3.Widths[0] != 100 || layout3.Widths[1] != 300 {
		t.Fatalf("width pct fallback = %v", layout3.Widths)
	}
	// Wide tables keep a minimum column width and overflow horizontally.
	wide := preview.WordTable{ColWidths: make([]int, 20)}
	for i := range wide.ColWidths {
		wide.ColWidths[i] = 100
	}
	layoutWide := nativeWordLayoutTable(wide, 300, 1)
	if layoutWide.TableWidth != 20*nativeWordTableMinCol {
		t.Fatalf("wide table width = %v, want %v", layoutWide.TableWidth, 20*nativeWordTableMinCol)
	}
}

func TestNativeWordSearchAndHighlights(t *testing.T) {
	p1 := &preview.WordParagraph{Runs: []preview.WordRun{{Text: "Alpha "}, {Text: "Beta"}}}
	p2 := &preview.WordParagraph{Runs: []preview.WordRun{{Text: "beta beta"}}}
	nested := &preview.WordParagraph{Runs: []preview.WordRun{{Text: "Nested BETA"}}}
	blocks := []preview.WordBlock{
		{Type: "paragraph", Paragraph: p1},
		{Type: "paragraph", Paragraph: p2},
		{Type: "table", Table: &preview.WordTable{Rows: []preview.WordTableRow{{Cells: []preview.WordTableCell{{Blocks: []preview.WordBlock{{Type: "paragraph", Paragraph: nested}}}}}}}},
	}
	matches := nativeWordSearchBlocks(blocks, "  beta ", 10)
	if len(matches) != 4 {
		t.Fatalf("matches = %+v", matches)
	}
	if matches[0].block != 0 || matches[0].para != p1 || matches[0].start != 6 || matches[0].length != 4 {
		t.Fatalf("first match = %+v", matches[0])
	}
	if matches[1].para != p2 || matches[2].para != p2 || matches[2].start != 5 {
		t.Fatalf("p2 matches = %+v", matches[1:3])
	}
	if matches[3].block != 2 || matches[3].para != nested {
		t.Fatalf("table match block = %+v", matches[3])
	}
	if limited := nativeWordSearchBlocks(blocks, "beta", 2); len(limited) != 2 {
		t.Fatalf("limit not enforced: %d", len(limited))
	}
	if got := nativeWordSearchBlocks(blocks, "   ", 10); len(got) != 0 {
		t.Fatalf("blank query matched: %+v", got)
	}
	// Overlapping / adjacent matches are non-overlapping and unicode rune offsets are kept.
	textRunes := "x AaAa ü"
	if got := nativeWordFindTextMatches(textRunes, "Aa", 10); len(got) != 2 || got[0].start != 2 || got[1].start != 4 {
		t.Fatalf("adjacent matches = %+v", got)
	}
	// Highlight splitting within one run and across run boundaries.
	p := &preview.WordParagraph{Runs: []preview.WordRun{{Text: "One "}, {Text: "two ONE"}}}
	ms := nativeWordSearchBlocks([]preview.WordBlock{{Type: "paragraph", Paragraph: p}}, "one", 10)
	if len(ms) != 2 {
		t.Fatalf("highlight fixture matches = %+v", ms)
	}
	run0 := nativeWordSplitRunSegments("One ", 0, ms)
	if len(run0) != 2 || !run0[0].Highlight || run0[0].Text != "One" || run0[1].Highlight || run0[1].Text != " " || run0[0].Match != 0 {
		t.Fatalf("run0 segments = %+v", run0)
	}
	run1 := nativeWordSplitRunSegments("two ONE", 4, ms)
	if len(run1) != 2 || run1[0].Text != "two " || run1[0].Highlight || !run1[1].Highlight || run1[1].Text != "ONE" || run1[1].Match != 1 {
		t.Fatalf("run1 segments = %+v", run1)
	}
	if segs := nativeWordSplitRunSegments("plain", 0, nil); len(segs) != 1 || segs[0].Highlight {
		t.Fatalf("no-match segments = %+v", segs)
	}
}
