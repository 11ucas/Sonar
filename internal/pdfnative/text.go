package pdfnative

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// TextChar is a character on a page in displayed page coordinates (PDF points,
// top-left origin, y down), matching RenderPage at any DPI.
type TextChar struct {
	R          rune
	X, Y, W, H float64
	Index      int // page char index (PDFium character index, including generated chars)
}

// TextMatch is a search match on a page.
type TextMatch struct {
	Start int    // char index
	Count int    // number of characters
	Rects []Rect // highlight rectangles in displayed page points
}

const maxFindMatchesPerPage = 200

func isControlRune(r rune) bool {
	if r == 0 || r == 0x7f {
		return true
	}
	if r < 0x20 {
		return true
	}
	if r >= 0x80 && r <= 0x9f {
		return true
	}
	return false
}

// loadTextPageLocked loads the page's text page. The caller holds the worker
// and must close the returned text page.
func (d *Document) loadTextPageLocked(ctx context.Context, index int) (references.FPDF_TEXTPAGE, pageGeometry, error) {
	geom, err := d.loadGeometryLocked(ctx, index)
	if err != nil {
		return "", pageGeometry{}, err
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: d.docRef, Index: index}}
	resp, err := d.worker.inst.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: page})
	if err != nil {
		if d.reader != nil {
			if rerr := d.reader.lastError(); rerr != nil {
				return "", pageGeometry{}, fmt.Errorf("pdfnative: load text page %d: %w", index, rerr)
			}
		}
		return "", pageGeometry{}, fmt.Errorf("pdfnative: load text page %d: %w", index, err)
	}
	return resp.TextPage, geom, nil
}

// PageText returns the page's text, one character per PDFium character.
// Generated CR/LF pairs are normalized to a single newline; other control
// characters and unmapped zero code points are skipped.
func (d *Document) PageText(ctx context.Context, index int) (text string, err error) {
	defer func() {
		if r := recover(); r != nil {
			text = ""
			err = fmt.Errorf("pdfnative: panic extracting page text: %v", r)
		}
	}()
	if d == nil {
		return "", errDocumentClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := d.checkPageIndex(index); err != nil {
		return "", err
	}
	if err := d.acquire(ctx); err != nil {
		return "", err
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	textPage, _, err := d.loadTextPageLocked(ctx, index)
	if err != nil {
		return "", err
	}
	defer func() {
		_, _ = d.worker.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: textPage})
	}()

	countResp, err := d.worker.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: textPage})
	if err != nil {
		return "", fmt.Errorf("pdfnative: count page %d chars: %w", index, err)
	}
	count := countResp.Count
	if count <= 0 {
		return "", nil
	}
	// FPDFText_GetText fetches the whole page in one PDFium call instead of
	// crossing the WebAssembly boundary once per character. It ignores
	// characters without unicode info; normalize the same control characters
	// the previous per-character loop skipped.
	textResp, err := d.worker.inst.FPDFText_GetText(&requests.FPDFText_GetText{
		TextPage:   textPage,
		StartIndex: 0,
		Count:      count,
	})
	if err != nil {
		return "", fmt.Errorf("pdfnative: get page %d text: %w", index, err)
	}
	if serr := d.streamError(); serr != nil {
		return "", serr
	}
	return normalizePageText(textResp.Text), nil
}

func normalizePageText(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == 0 || r == '\r' || r == 0x7f || !utf8.ValidRune(r) {
			continue
		}
		if r < 0x20 && r != '\n' && r != '\t' {
			continue
		}
		if r >= 0x80 && r <= 0x9f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// PageChars returns the page's characters with positions in displayed page
// coordinates. Synthetic newline/control characters are skipped; Index holds
// the original PDFium character index so it stays meaningful for FindText
// results.
func (d *Document) PageChars(ctx context.Context, index int) (chars []TextChar, err error) {
	defer func() {
		if r := recover(); r != nil {
			chars = nil
			err = fmt.Errorf("pdfnative: panic extracting page chars: %v", r)
		}
	}()
	if d == nil {
		return nil, errDocumentClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := d.checkPageIndex(index); err != nil {
		return nil, err
	}
	if err := d.acquire(ctx); err != nil {
		return nil, err
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	textPage, geom, err := d.loadTextPageLocked(ctx, index)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = d.worker.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: textPage})
	}()

	countResp, err := d.worker.inst.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: textPage})
	if err != nil {
		return nil, fmt.Errorf("pdfnative: count page %d chars: %w", index, err)
	}
	count := countResp.Count
	if count < 0 {
		count = 0
	}
	chars = make([]TextChar, 0, min(count, 4096))
	for i := 0; i < count; i++ {
		if i&0x7f == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		uni, err := d.worker.inst.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: textPage, Index: i})
		if err != nil {
			return nil, fmt.Errorf("pdfnative: get page %d char %d unicode: %w", index, i, err)
		}
		r := rune(uni.Unicode)
		if r == 0 || isControlRune(r) || !utf8.ValidRune(r) {
			continue
		}
		box, err := d.worker.inst.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: textPage, Index: i})
		if err != nil {
			return nil, fmt.Errorf("pdfnative: get page %d char %d box: %w", index, i, err)
		}
		if !isFinite(box.Left) || !isFinite(box.Right) || !isFinite(box.Bottom) || !isFinite(box.Top) {
			continue
		}
		rect := geom.boxToDisplay(box.Left, box.Right, box.Bottom, box.Top)
		if rect.W < 0 {
			rect.W = 0
		}
		if rect.H < 0 {
			rect.H = 0
		}
		if rect.W == 0 && rect.H == 0 {
			continue
		}
		chars = append(chars, TextChar{
			R:     r,
			X:     rect.X,
			Y:     rect.Y,
			W:     rect.W,
			H:     rect.H,
			Index: i,
		})
	}
	if serr := d.streamError(); serr != nil {
		return nil, serr
	}
	return chars, nil
}

// FindText searches a page for query using PDFium's text search (case
// insensitive). It returns at most 200 matches per page. Start and Count are
// PDFium character indices/counts; Rects are highlight rectangles in displayed
// page points.
func (d *Document) FindText(ctx context.Context, index int, query string) (matches []TextMatch, err error) {
	defer func() {
		if r := recover(); r != nil {
			matches = nil
			err = fmt.Errorf("pdfnative: panic searching page text: %v", r)
		}
	}()
	if d == nil {
		return nil, errDocumentClosed
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := d.checkPageIndex(index); err != nil {
		return nil, err
	}
	if query == "" {
		return nil, nil
	}
	if err := d.acquire(ctx); err != nil {
		return nil, err
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	textPage, geom, err := d.loadTextPageLocked(ctx, index)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = d.worker.inst.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: textPage})
	}()

	inst := d.worker.inst
	startResp, err := inst.FPDFText_FindStart(&requests.FPDFText_FindStart{
		TextPage:   textPage,
		Find:       query,
		Flags:      0,
		StartIndex: 0,
	})
	if err != nil {
		return nil, fmt.Errorf("pdfnative: start text search on page %d: %w", index, err)
	}
	defer func() {
		_, _ = inst.FPDFText_FindClose(&requests.FPDFText_FindClose{Search: startResp.Search})
	}()

	prevStart, prevCount := -2, -2
	for len(matches) < maxFindMatchesPerPage {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		nextResp, err := inst.FPDFText_FindNext(&requests.FPDFText_FindNext{Search: startResp.Search})
		if err != nil {
			return nil, fmt.Errorf("pdfnative: find next text match on page %d: %w", index, err)
		}
		if !nextResp.GotMatch {
			break
		}
		idxResp, err := inst.FPDFText_GetSchResultIndex(&requests.FPDFText_GetSchResultIndex{Search: startResp.Search})
		if err != nil {
			return nil, fmt.Errorf("pdfnative: get search match index: %w", err)
		}
		cntResp, err := inst.FPDFText_GetSchCount(&requests.FPDFText_GetSchCount{Search: startResp.Search})
		if err != nil {
			return nil, fmt.Errorf("pdfnative: get search match count: %w", err)
		}
		start, count := idxResp.Index, cntResp.Count
		if start < 0 || count <= 0 {
			break
		}
		if start == prevStart && count == prevCount {
			// Safety against a misbehaving search handle that returns the same
			// match forever.
			break
		}
		prevStart, prevCount = start, count
		rects, err := d.highlightRectsLocked(ctx, textPage, start, count, geom)
		if err != nil {
			return nil, err
		}
		matches = append(matches, TextMatch{
			Start: start,
			Count: count,
			Rects: rects,
		})
	}
	if serr := d.streamError(); serr != nil {
		return nil, serr
	}
	return matches, nil
}

func (d *Document) highlightRectsLocked(ctx context.Context, textPage references.FPDF_TEXTPAGE, start, count int, geom pageGeometry) ([]Rect, error) {
	inst := d.worker.inst
	rectCountResp, err := inst.FPDFText_CountRects(&requests.FPDFText_CountRects{
		TextPage:   textPage,
		StartIndex: start,
		Count:      count,
	})
	if err == nil && rectCountResp.Count > 0 {
		rects := make([]Rect, 0, rectCountResp.Count)
		for i := 0; i < rectCountResp.Count; i++ {
			if i&0x7f == 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
			}
			r, err := inst.FPDFText_GetRect(&requests.FPDFText_GetRect{TextPage: textPage, Index: i})
			if err != nil {
				return nil, fmt.Errorf("pdfnative: get highlight rect: %w", err)
			}
			if !isFinite(r.Left) || !isFinite(r.Right) || !isFinite(r.Top) || !isFinite(r.Bottom) {
				continue
			}
			rect := geom.boxToDisplay(r.Left, r.Right, r.Bottom, r.Top)
			if rect.W > 0 && rect.H > 0 {
				rects = append(rects, rect)
			}
		}
		if len(rects) > 0 {
			return rects, nil
		}
	}

	// Fallback: merge character boxes per line.
	var rects []Rect
	for i := start; i < start+count; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		box, err := inst.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: textPage, Index: i})
		if err != nil {
			continue
		}
		if !isFinite(box.Left) || !isFinite(box.Right) || !isFinite(box.Bottom) || !isFinite(box.Top) {
			continue
		}
		rect := geom.boxToDisplay(box.Left, box.Right, box.Bottom, box.Top)
		if rect.W <= 0 || rect.H <= 0 {
			continue
		}
		merged := false
		for j := range rects {
			if rectsOverlapLine(rects[j], rect) {
				rects[j] = unionRect(rects[j], rect)
				merged = true
				break
			}
		}
		if !merged {
			rects = append(rects, rect)
		}
	}
	return rects, nil
}

func rectsOverlapLine(a, b Rect) bool {
	overlapY := mathMin(a.Y+a.H, b.Y+b.H) - mathMax(a.Y, b.Y)
	if overlapY <= 0 {
		return false
	}
	minH := mathMin(a.H, b.H)
	if minH <= 0 {
		return false
	}
	return overlapY >= minH*0.5
}

func unionRect(a, b Rect) Rect {
	x0 := mathMin(a.X, b.X)
	y0 := mathMin(a.Y, b.Y)
	x1 := mathMax(a.X+a.W, b.X+b.W)
	y1 := mathMax(a.Y+a.H, b.Y+b.H)
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func mathMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func mathMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
