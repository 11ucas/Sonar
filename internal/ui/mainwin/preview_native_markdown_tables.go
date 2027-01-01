package mainwin

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/richtext"
)

type nativeMarkdownTableContext struct {
	inTable       bool
	rowIsHeader   bool
	tableStartIdx int
	tableEndIdx   int
	rowIdx        int
	row           int
	col           int
	cols          int
}

type nativeMarkdownRichPara struct {
	start int
	p     richtext.Paragraph
}

func nativeMarkdownRichParas(txt richtext.Text) []nativeMarkdownRichPara {
	var out []nativeMarkdownRichPara
	for start, p := range txt.Paragraphs() {
		out = append(out, nativeMarkdownRichPara{start: start, p: p})
	}
	return out
}

func nativeMarkdownRunsText(runs []richtext.Run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

func nativeMarkdownRichParaLen(rp nativeMarkdownRichPara) int {
	return utf8.RuneCountInString(nativeMarkdownRunsText(rp.p.Runs))
}

func nativeMarkdownRichParaIndex(paras []nativeMarkdownRichPara, pos int) int {
	for i, rp := range paras {
		n := nativeMarkdownRichParaLen(rp)
		if pos >= rp.start && pos <= rp.start+n {
			return i
		}
	}
	if len(paras) > 0 {
		return len(paras) - 1
	}
	return -1
}

func nativeMarkdownCellBounds(text string) [][2]int {
	bounds := make([][2]int, 0, 4)
	start := 0
	for i, r := range text {
		if r == '	' {
			bounds = append(bounds, [2]int{start, i})
			start = i + 1
		}
	}
	bounds = append(bounds, [2]int{start, len([]rune(text))})
	return bounds
}

func nativeMarkdownColumnAlign(cols string, n int) string {
	rs := []rune(cols)
	if len(rs) != n {
		return strings.Repeat("-", n)
	}
	for i := range rs {
		if rs[i] != 'l' && rs[i] != 'c' && rs[i] != 'r' && rs[i] != '-' {
			rs[i] = '-'
		}
	}
	return string(rs)
}

func nativeMarkdownInsertRune(s, ins string, at int) string {
	rs := []rune(s)
	if at < 0 {
		at = 0
	}
	if at > len(rs) {
		at = len(rs)
	}
	return string(rs[:at]) + ins + string(rs[at:])
}

func nativeMarkdownColumnsInsert(cols string, at, n int) string {
	a := []rune(nativeMarkdownColumnAlign(cols, n))
	if at < 0 {
		at = 0
	}
	if at > len(a) {
		at = len(a)
	}
	out := make([]rune, 0, len(a)+1)
	out = append(out, a[:at]...)
	out = append(out, 'l')
	out = append(out, a[at:]...)
	return string(out)
}

func nativeMarkdownColumnsDelete(cols string, at, n int) string {
	a := []rune(nativeMarkdownColumnAlign(cols, n))
	if at < 0 || at >= len(a) {
		return string(a)
	}
	return string(append(a[:at], a[at+1:]...))
}

// nativeMarkdownTableContextFor inspects the caret's paragraph and reports
// its table coordinate. Caret placement (not the whole selection) decides the
// row and column, matching the table editor's own navigation.
func nativeMarkdownTableContextFor(doc *richtext.Document) nativeMarkdownTableContext {
	var ctx nativeMarkdownTableContext
	if doc == nil {
		return ctx
	}
	txt := doc.Text()
	paras := nativeMarkdownRichParas(txt)
	_, caret := doc.Selection()
	idx := nativeMarkdownRichParaIndex(paras, caret)
	if idx < 0 || paras[idx].p.Style.Row == richtext.NoRow {
		return ctx
	}
	startIdx, endIdx := idx, idx
	for startIdx > 0 && paras[startIdx-1].p.Style.Row != richtext.NoRow {
		startIdx--
	}
	for endIdx+1 < len(paras) && paras[endIdx+1].p.Style.Row != richtext.NoRow {
		endIdx++
	}
	firstCols := []rune(paras[startIdx].p.Style.Columns)
	cols := len(firstCols)
	if cols == 0 {
		cols = len(nativeMarkdownCellBounds(nativeMarkdownRunsText(paras[startIdx].p.Runs)))
	}
	if cols < 1 {
		cols = 1
	}
	row := paras[idx]
	rowText := nativeMarkdownRunsText(row.p.Runs)
	inRow := caret - row.start
	if inRow < 0 {
		inRow = 0
	}
	col := 0
	seen := 0
	for _, r := range rowText {
		if seen >= inRow {
			break
		}
		if r == '	' {
			col++
		}
		seen++
	}
	if col >= cols {
		col = cols - 1
	}
	if col < 0 {
		col = 0
	}
	ctx.inTable = true
	ctx.rowIsHeader = row.p.Style.Row == richtext.HeaderRow
	ctx.tableStartIdx, ctx.tableEndIdx = startIdx, endIdx
	ctx.rowIdx = idx
	ctx.row = idx - startIdx
	ctx.col = col
	ctx.cols = cols
	return ctx
}

func (a *App) applyNativeMarkdownTableAction(pt *PreviewTab, doc *nativeMarkdownDoc, action string) {
	if pt == nil || doc == nil || doc.richDoc == nil {
		return
	}
	changed := false
	if action == "insert" {
		changed = a.nativeMarkdownInsertTable(doc)
	} else {
		ctx := nativeMarkdownTableContextFor(doc.richDoc)
		if !ctx.inTable {
			return
		}
		switch action {
		case "row_above":
			if !ctx.rowIsHeader {
				changed = nativeMarkdownTableInsertRow(doc, ctx, false)
			}
		case "row_below":
			changed = nativeMarkdownTableInsertRow(doc, ctx, true)
		case "col_left":
			changed = nativeMarkdownTableInsertColumn(doc, ctx, false)
		case "col_right":
			changed = nativeMarkdownTableInsertColumn(doc, ctx, true)
		case "delete_row":
			changed = nativeMarkdownTableDeleteRow(doc, ctx)
		case "delete_col":
			changed = nativeMarkdownTableDeleteColumn(doc, ctx)
		case "delete_table":
			changed = nativeMarkdownTableDelete(doc, ctx)
		}
	}
	if !changed {
		return
	}
	a.syncNativeMarkdownFromRichState(pt, doc)
	doc.focusRich = true
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeMarkdownInsertTable(doc *nativeMarkdownDoc) bool {
	if doc == nil || doc.richDoc == nil {
		return false
	}
	const cols = 3
	names := make([]string, cols)
	for i := range names {
		names[i] = a.tf("preview.md_format_table_col_n", i+1)
	}
	md := "| " + strings.Join(names, " | ") + " |\n" +
		"| " + strings.Repeat("--- | ", cols-1) + "--- |\n" +
		"| " + strings.Repeat(" | ", cols-1) + " |\n" +
		"| " + strings.Repeat(" | ", cols-1) + " |\n"
	parsed, err := nativeMarkdownParseRich(md)
	if err != nil || parsed.Len() == 0 {
		return false
	}
	anchor, caret := doc.richDoc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	textRunes := []rune(doc.richDoc.Text().String())
	if anchor > len(textRunes) {
		anchor = len(textRunes)
	}
	if caret > len(textRunes) {
		caret = len(textRunes)
	}
	needBefore := anchor > 0 && textRunes[anchor-1] != '\n'
	needAfter := caret < len(textRunes) && textRunes[caret] != '\n'
	col1Len := utf8.RuneCountInString(names[0])
	doc.richDoc.Edit(func(e *richtext.Edit) {
		if caret > anchor {
			e.Replace(anchor, caret, richtext.NewText(""))
		}
		seps := ""
		if needBefore {
			seps += "\n"
		}
		if needAfter {
			seps += "\n"
		}
		if seps != "" {
			e.ReplaceString(anchor, anchor, seps, richtext.Attributes{})
		}
		tableStart := anchor
		if needBefore {
			tableStart++
		}
		e.Replace(tableStart, tableStart, parsed)
		e.Select(tableStart, tableStart+col1Len)
	})
	return true
}

func nativeMarkdownTableInsertRow(doc *nativeMarkdownDoc, ctx nativeMarkdownTableContext, below bool) bool {
	docParas := nativeMarkdownRichParas(doc.richDoc.Text())
	if ctx.rowIdx < 0 || ctx.rowIdx >= len(docParas) {
		return false
	}
	row := docParas[ctx.rowIdx]
	cols := ctx.cols
	if cols < 1 {
		cols = 1
	}
	firstCols := nativeMarkdownColumnAlign(docParas[ctx.tableStartIdx].p.Style.Columns, cols)
	newRow := strings.Repeat("\t", cols-1)
	rowLen := nativeMarkdownRichParaLen(row)
	if below {
		at := row.start + rowLen
		newStart := at + 1
		doc.richDoc.Edit(func(e *richtext.Edit) {
			e.ReplaceString(at, at, "\n"+newRow, richtext.Attributes{})
			e.FormatParagraphs(newStart, newStart+utf8.RuneCountInString(newRow), func(p *richtext.ParagraphStyle) {
				p.Row = richtext.BodyRow
				p.Columns = firstCols
				p.Heading = 0
				p.List = richtext.NoList
				p.Quote = false
				p.CodeBlock = false
			})
			e.Select(newStart, newStart)
		})
		return true
	}
	at := row.start
	doc.richDoc.Edit(func(e *richtext.Edit) {
		e.ReplaceString(at, at, newRow+"\n", richtext.Attributes{})
		e.FormatParagraphs(at, at+utf8.RuneCountInString(newRow), func(p *richtext.ParagraphStyle) {
			p.Row = richtext.BodyRow
			p.Columns = firstCols
			p.Heading = 0
			p.List = richtext.NoList
			p.Quote = false
			p.CodeBlock = false
		})
		e.Select(at, at)
	})
	return true
}

func nativeMarkdownTableInsertColumn(doc *nativeMarkdownDoc, ctx nativeMarkdownTableContext, right bool) bool {
	docParas := nativeMarkdownRichParas(doc.richDoc.Text())
	if ctx.tableStartIdx < 0 || ctx.tableEndIdx >= len(docParas) {
		return false
	}
	cols := ctx.cols
	insertAt := ctx.col
	if right {
		insertAt = ctx.col + 1
	}
	newCols := nativeMarkdownColumnsInsert(docParas[ctx.tableStartIdx].p.Style.Columns, insertAt, cols)
	tableStart := docParas[ctx.tableStartIdx].start
	oldTableEnd := docParas[ctx.tableEndIdx].start + nativeMarkdownRichParaLen(docParas[ctx.tableEndIdx])
	rows := ctx.tableEndIdx - ctx.tableStartIdx + 1
	targetRowIdx := ctx.rowIdx
	targetRank := ctx.rowIdx - ctx.tableStartIdx
	var targetRowText, targetRowNewText string
	targetRelPos := 0
	type insertion struct {
		at int
	}
	insertions := make([]insertion, 0, rows)
	for rowIdx := ctx.tableEndIdx; rowIdx >= ctx.tableStartIdx; rowIdx-- {
		rp := docParas[rowIdx]
		text := nativeMarkdownRunsText(rp.p.Runs)
		bounds := nativeMarkdownCellBounds(text)
		col := ctx.col
		if col >= len(bounds) {
			col = len(bounds) - 1
		}
		if col < 0 {
			col = 0
		}
		pos := 0
		if right {
			if col < len(bounds)-1 {
				pos = bounds[col][1] + 1
			} else {
				pos = utf8.RuneCountInString(text)
			}
		} else {
			pos = bounds[col][0]
		}
		insertions = append(insertions, insertion{at: rp.start + pos})
		if rowIdx == targetRowIdx {
			targetRelPos = pos
			targetRowText = text
			targetRowNewText = nativeMarkdownInsertRune(text, "\t", pos)
		}
	}
	if targetRowText == "" && targetRowNewText == "" {
		return false
	}
	newTableEnd := oldTableEnd + rows
	// Target selection computed in the final coordinates: one rune was added
	// to every row before it in the table, plus its own inserted tab.
	newTargetRowStart := docParas[targetRowIdx].start + targetRank
	newBounds := nativeMarkdownCellBounds(targetRowNewText)
	selCol := insertAt
	if selCol >= len(newBounds) {
		selCol = len(newBounds) - 1
	}
	sel := newTargetRowStart + newBounds[selCol][0]
	_ = targetRelPos
	doc.richDoc.Edit(func(e *richtext.Edit) {
		for _, ins := range insertions {
			e.ReplaceString(ins.at, ins.at, "\t", richtext.Attributes{})
		}
		e.FormatParagraphs(tableStart, newTableEnd, func(p *richtext.ParagraphStyle) {
			if p.Row != richtext.NoRow {
				p.Columns = newCols
			}
		})
		e.Select(sel, sel)
	})
	return true
}

func nativeMarkdownTableDeleteRow(doc *nativeMarkdownDoc, ctx nativeMarkdownTableContext) bool {
	docParas := nativeMarkdownRichParas(doc.richDoc.Text())
	if ctx.rowIdx < 0 || ctx.rowIdx >= len(docParas) {
		return false
	}
	if ctx.tableStartIdx == ctx.tableEndIdx {
		return nativeMarkdownTableDelete(doc, ctx)
	}
	row := docParas[ctx.rowIdx]
	rowLen := nativeMarkdownRichParaLen(row)
	hasNext := ctx.rowIdx+1 < len(docParas)
	delStart, delEnd, sel := row.start, row.start+rowLen, row.start
	if hasNext {
		delStart = row.start
		delEnd = docParas[ctx.rowIdx+1].start
		sel = delStart
	} else {
		if row.start > 0 {
			delStart = row.start - 1
			delEnd = row.start + rowLen
			sel = delStart
		} else {
			delStart, delEnd, sel = 0, rowLen, 0
		}
	}
	nextBecameHeader := ctx.rowIsHeader && ctx.rowIdx+1 <= ctx.tableEndIdx && hasNext
	nextLen := 0
	if nextBecameHeader {
		nextLen = nativeMarkdownRichParaLen(docParas[ctx.rowIdx+1])
	}
	doc.richDoc.Edit(func(e *richtext.Edit) {
		e.Replace(delStart, delEnd, richtext.NewText(""))
		if nextBecameHeader {
			e.FormatParagraphs(sel, sel+nextLen, func(p *richtext.ParagraphStyle) {
				p.Row = richtext.HeaderRow
			})
		}
		curLen := e.Text().Len()
		if sel > curLen {
			sel = curLen
		}
		e.Select(sel, sel)
	})
	return true
}

func nativeMarkdownTableDeleteColumn(doc *nativeMarkdownDoc, ctx nativeMarkdownTableContext) bool {
	if ctx.cols <= 1 {
		return nativeMarkdownTableDelete(doc, ctx)
	}
	docParas := nativeMarkdownRichParas(doc.richDoc.Text())
	if ctx.tableStartIdx < 0 || ctx.tableEndIdx >= len(docParas) {
		return false
	}
	cols := ctx.cols
	newColsStr := nativeMarkdownColumnsDelete(docParas[ctx.tableStartIdx].p.Style.Columns, ctx.col, cols)
	type deletion struct{ start, end int }
	var deletions []deletion
	totalRemoved := 0
	targetRowStart := 0
	targetRowTextAfter := ""
	targetRemovedBefore := 0
	for rowIdx := ctx.tableEndIdx; rowIdx >= ctx.tableStartIdx; rowIdx-- {
		rp := docParas[rowIdx]
		text := nativeMarkdownRunsText(rp.p.Runs)
		bounds := nativeMarkdownCellBounds(text)
		if ctx.col >= len(bounds) {
			continue
		}
		var s, z int
		if len(bounds) == 1 {
			s, z = 0, utf8.RuneCountInString(text)
		} else if ctx.col < len(bounds)-1 {
			s, z = bounds[ctx.col][0], bounds[ctx.col+1][0]
		} else {
			s, z = bounds[ctx.col][0]-1, bounds[ctx.col][1]
		}
		deletions = append(deletions, deletion{start: rp.start + s, end: rp.start + z})
		totalRemoved += z - s
		if rowIdx == ctx.rowIdx {
			rs := []rune(text)
			after := string(rs[:s]) + string(rs[z:])
			targetRowTextAfter = after
			// Start of this row in the final coordinates excludes deletions in
			// preceding rows, which are removed below the target's index.
			targetRowStart = rp.start
			for k := ctx.tableStartIdx; k < ctx.rowIdx; k++ {
				pr := docParas[k]
				ptext := nativeMarkdownRunsText(pr.p.Runs)
				pb := nativeMarkdownCellBounds(ptext)
				if ctx.col < len(pb) {
					var ps, pz int
					if len(pb) == 1 {
						ps, pz = 0, utf8.RuneCountInString(ptext)
					} else if ctx.col < len(pb)-1 {
						ps, pz = pb[ctx.col][0], pb[ctx.col+1][0]
					} else {
						ps, pz = pb[ctx.col][0]-1, pb[ctx.col][1]
					}
					targetRemovedBefore += pz - ps
				}
			}
		}
	}
	if len(deletions) == 0 {
		return false
	}
	newTableEnd := docParas[ctx.tableEndIdx].start + nativeMarkdownRichParaLen(docParas[ctx.tableEndIdx]) - totalRemoved
	tableStart := docParas[ctx.tableStartIdx].start
	// Compute selection from the final target row text and start.
	targetStartFinal := targetRowStart - targetRemovedBefore
	tb := nativeMarkdownCellBounds(targetRowTextAfter)
	selCol := ctx.col
	if selCol >= len(tb) {
		selCol = len(tb) - 1
	}
	if selCol < 0 {
		selCol = 0
	}
	sel := targetStartFinal + tb[selCol][0]
	doc.richDoc.Edit(func(e *richtext.Edit) {
		for _, d := range deletions {
			e.Replace(d.start, d.end, richtext.NewText(""))
		}
		e.FormatParagraphs(tableStart, newTableEnd, func(p *richtext.ParagraphStyle) {
			if p.Row != richtext.NoRow {
				p.Columns = newColsStr
			}
		})
		curLen := e.Text().Len()
		if sel > curLen {
			sel = curLen
		}
		e.Select(sel, sel)
	})
	return true
}

func nativeMarkdownTableDelete(doc *nativeMarkdownDoc, ctx nativeMarkdownTableContext) bool {
	docParas := nativeMarkdownRichParas(doc.richDoc.Text())
	if ctx.tableStartIdx < 0 || ctx.tableEndIdx >= len(docParas) {
		return false
	}
	first := docParas[ctx.tableStartIdx]
	last := docParas[ctx.tableEndIdx]
	lastEnd := last.start + nativeMarkdownRichParaLen(last)
	start, end, sel := first.start, lastEnd, first.start
	switch {
	case ctx.tableEndIdx+1 < len(docParas):
		end = docParas[ctx.tableEndIdx+1].start
		sel = start
	case first.start > 0:
		start = first.start - 1
		sel = start
	default:
		sel = 0
	}
	if start == end {
		return false
	}
	doc.richDoc.Edit(func(e *richtext.Edit) {
		e.Replace(start, end, richtext.NewText(""))
		curLen := e.Text().Len()
		if sel > curLen {
			sel = curLen
		}
		e.Select(sel, sel)
	})
	return true
}
