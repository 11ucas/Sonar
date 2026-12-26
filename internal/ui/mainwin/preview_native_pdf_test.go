package mainwin

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/pdfnative"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func nativePDFTestDoc(pageCount int) *nativePDFState {
	pages := make([]nativePDFPageState, pageCount)
	for i := range pages {
		pages[i].w = 600
		pages[i].h = 800
	}
	return &nativePDFState{
		status:       nativePDFReady,
		doc:          &pdfnative.Document{},
		pageCount:    pageCount,
		pages:        pages,
		fitMode:      nativePDFFitWidth,
		scale:        1,
		viewW:        424,
		viewH:        700,
		viewDPR:      1,
		lruBudget:    nativePDFRenderBudgetBytes,
		textCache:    map[int]*nativePDFPageText{},
		textLoading:  map[int]bool{},
		textFailed:   map[int]bool{},
		searchByPage: map[int][]int{},
		pendingPage:  -1,
		selPendPage:  -1,
		searchIdx:    -1,
	}
}

func TestNativePDFLayoutFitModesAndAnchor(t *testing.T) {
	st := nativePDFTestDoc(2)
	st.pages[1].w, st.pages[1].h = 400, 400
	if !st.recomputeLayout(424, 700) {
		t.Fatal("first layout should report change")
	}
	// Fit width: available page width = 424 - 24 = 400; scale = 400/600.
	wantScale := float32(400.0 / 600.0)
	if math.Abs(float64(st.scale-wantScale)) > 1e-4 {
		t.Fatalf("fit-width scale = %v, want %v", st.scale, wantScale)
	}
	wantPageH := float32(800) * wantScale
	if math.Abs(float64(st.pageH[0]-wantPageH)) > 1e-3 {
		t.Fatalf("page height = %v, want %v", st.pageH[0], wantPageH)
	}
	if st.pageX[0] < 0 || math.Abs(float64(st.pageX[0]-(424-st.pageW[0])/2)) > 1e-3 {
		t.Fatalf("page not centered: x=%v w=%v", st.pageX[0], st.pageW[0])
	}
	if st.totalH <= st.pageY[1] {
		t.Fatalf("total height %v must include second page at %v", st.totalH, st.pageY[1])
	}

	// Pending page navigation applies once layout is valid.
	st.pendingPage = 1
	st.recomputeLayout(424, 700)
	if st.pendingPage != -1 || st.currentPage != 1 {
		t.Fatalf("pending page not applied: pending=%d current=%d", st.pendingPage, st.currentPage)
	}
	if st.scroll.Y != st.pageY[1]-nativePDFPagePadTop {
		t.Fatalf("scroll Y = %v, want page top %v", st.scroll.Y, st.pageY[1]-nativePDFPagePadTop)
	}

	// Switching fit modes keeps the reading anchor visible.
	st.scroll.Y = st.pageY[1] + st.pageH[1]*0.2
	st.fitMode = nativePDFFitPage
	anchorBefore := st.pageAtContentY(st.scroll.Y + st.viewH*0.35)
	st.recomputeLayout(424, 500)
	if st.scale <= 0 || st.scale >= wantScale {
		t.Fatalf("fit-page scale = %v should be smaller than fit-width scale %v", st.scale, wantScale)
	}
	if page := st.pageAtContentY(st.scroll.Y + st.viewH*0.35); page != anchorBefore {
		t.Fatalf("reading anchor drifted from page %d to %d", anchorBefore, page)
	}
}

func TestNativePDFToolbarSpecAndActions(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	st := nativePDFTestDoc(5)
	st.currentPage = 2
	st.fitMode = nativePDFFitPage
	st.sidebarOpen = true
	st.searchMatches = make([]nativePDFSearchMatch, 3)
	st.searchIdx = 1
	pt := &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativePDF}, nativePDF: st}
	st.recomputeLayout(424, 700)

	spec := app.nativePDFToolbarSpec(pt)
	if len(spec.Meta) != 1 || spec.Meta[0] != "PDF" {
		t.Fatalf("meta = %v, want PDF", spec.Meta)
	}
	ids := map[string]preview.ToolbarItem{}
	for _, it := range spec.Primary {
		ids[it.ID] = it
	}
	for _, id := range []string{"sidebar", "page", "zoom-out", "fit", "zoom-in", "find"} {
		if _, ok := ids[id]; !ok {
			t.Fatalf("primary toolbar missing %q: %+v", id, spec.Primary)
		}
	}
	if !ids["sidebar"].Active {
		t.Fatal("sidebar toggle should be active")
	}
	if ids["page"].Value != 3 || ids["page"].Total != 5 {
		t.Fatalf("page stepper = %d/%d, want 3/5", ids["page"].Value, ids["page"].Total)
	}
	if ids["fit"].Selected != "fit-page" {
		t.Fatalf("fit selected = %q, want fit-page", ids["fit"].Selected)
	}
	if ids["find"].Kind != "search" || ids["find"].Value != 2 || ids["find"].Total != 3 {
		t.Fatalf("find item = %+v", ids["find"])
	}
	if len(spec.Secondary) != 1 || spec.Secondary[0].ID != "invert" {
		t.Fatalf("secondary = %+v", spec.Secondary)
	}

	// Stepper navigation.
	app.dispatchNativePDFToolbarAction(pt, "page", map[string]any{"type": "next"})
	if st.currentPage != 3 {
		t.Fatalf("page next = %d, want 3", st.currentPage)
	}
	app.dispatchNativePDFToolbarAction(pt, "page", map[string]any{"type": "prev"})
	if st.currentPage != 2 {
		t.Fatalf("page prev = %d, want 2", st.currentPage)
	}
	app.dispatchNativePDFToolbarAction(pt, "page", map[string]any{"type": "set", "value": 5})
	if st.currentPage != 4 {
		t.Fatalf("page set = %d, want 4", st.currentPage)
	}

	// Zoom switches to custom scale and fit resets to requested mode.
	scaleBefore := st.scale
	app.dispatchNativePDFToolbarAction(pt, "zoom-in", nil)
	if st.fitMode != nativePDFFitCustom || st.zoom <= scaleBefore {
		t.Fatalf("zoom-in: fit=%v zoom=%v (before %v)", st.fitMode, st.zoom, scaleBefore)
	}
	app.dispatchNativePDFToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "fit-width"})
	if st.fitMode != nativePDFFitWidth {
		t.Fatalf("fit-width left mode %v", st.fitMode)
	}
	app.dispatchNativePDFToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "actual-size"})
	if st.zoom != 1 || st.fitMode != nativePDFFitCustom {
		t.Fatalf("actual size: zoom=%v fit=%v", st.zoom, st.fitMode)
	}

	app.dispatchNativePDFToolbarAction(pt, "sidebar", nil)
	if st.sidebarOpen {
		t.Fatal("sidebar should toggle off")
	}
	app.dispatchNativePDFToolbarAction(pt, "invert", nil)
	if !st.invert {
		t.Fatal("invert should toggle on")
	}
}

func TestNativePDFSelectionHelpers(t *testing.T) {
	chars := []pdfnative.TextChar{
		{R: '你', X: 0, Y: 0, W: 10, H: 10},
		{R: '好', X: 10, Y: 0, W: 10, H: 10},
		{R: 'A', X: 0, Y: 14, W: 6, H: 10},
		{R: 'B', X: 6, Y: 14, W: 6, H: 10},
		{R: ' ', X: 12, Y: 14, W: 3, H: 10},
		{R: 'C', X: 20, Y: 14, W: 6, H: 10},
	}
	if got := nativePDFCharAt(chars, 11, 5); got != 1 {
		t.Fatalf("char at (11,5) = %d, want 1", got)
	}
	if got := nativePDFCharAt(chars, 300, 300); got != 5 {
		t.Fatalf("nearest char = %d, want last char", got)
	}
	lo, hi := nativePDFWordRange(chars, 0)
	if lo != 0 || hi != 1 {
		t.Fatalf("CJK word range = %d..%d, want 0..1", lo, hi)
	}
	lo, hi = nativePDFWordRange(chars, 3)
	if lo != 2 || hi != 3 {
		t.Fatalf("latin word range = %d..%d, want 2..3", lo, hi)
	}
	if got := nativePDFSelectionText(chars, 0, 5); got != "你好\nAB C" {
		t.Fatalf("selection text = %q, want %q", got, "你好\nAB C")
	}
	rects := nativePDFMergeRects(chars, 0, 1)
	if len(rects) != 1 || math.Abs(rects[0].W-20) > 1e-6 {
		t.Fatalf("merged CJK rects = %+v, want one 20pt wide rect", rects)
	}

	st := nativePDFTestDoc(2)
	st.textCache[0] = &nativePDFPageText{chars: chars}
	st.textCache[1] = &nativePDFPageText{chars: []pdfnative.TextChar{{R: 'Z', X: 0, Y: 0, W: 8, H: 10}}}
	st.hasSelection = true
	st.selAnchorPage, st.selAnchorIdx = 0, 3
	st.selFocusPage, st.selFocusIdx = 1, 0
	if got := st.selectionText(); got != "B C\nZ" {
		t.Fatalf("multi-page selection = %q, want %q", got, "B C\nZ")
	}
	if _, _, ok := st.selectionRangeForPage(1); !ok {
		t.Fatal("page 1 should have a selection range")
	}
	if len(st.selectionRectsForPage(0)) == 0 {
		t.Fatal("page 0 selection rects should not be empty")
	}

	// Page point conversion uses the display scale.
	st = nativePDFTestDoc(2)
	st.recomputeLayout(424, 700)
	st.scroll.Y = 0
	page, px, py, inside := st.pageLocalPoint(st.pageX[0]+5, st.pageY[0]+10)
	if page != 0 || !inside || math.Abs(px-5/float64(st.scale)) > 1e-3 || math.Abs(py-10/float64(st.scale)) > 1e-3 {
		t.Fatalf("pageLocalPoint = page %d (%v,%v) inside=%v", page, px, py, inside)
	}
	if _, _, _, inside := st.pageLocalPoint(st.pageX[0]-50, st.pageY[0]+10); inside {
		t.Fatal("point left of page must be outside")
	}
}

func TestNativePDFInvertFilter(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.Pix = []uint8{255, 255, 255, 255, 0, 0, 0, 255}
	nativePDFInvertImage(img)
	// invert(0.88): white -> 255*(1-2*0.88)+255*0.88 ≈ 31; black -> 224.
	if img.Pix[0] != 31 || img.Pix[1] != 31 || img.Pix[2] != 31 {
		t.Fatalf("white inverted = %v, want 31", img.Pix[:3])
	}
	if img.Pix[4] != 224 || img.Pix[5] != 224 || img.Pix[6] != 224 {
		t.Fatalf("black inverted = %v, want 224", img.Pix[4:7])
	}
	// Colored input uses the full hue-rotate matrix.
	color := image.NewRGBA(image.Rect(0, 0, 1, 1))
	color.Pix = []uint8{255, 0, 0, 255}
	nativePDFInvertImage(color)
	if color.Pix[0] <= color.Pix[1] || color.Pix[1] != color.Pix[2] {
		t.Fatalf("red should map to (255,142,142)-like warm tone, got %v", color.Pix[:3])
	}
}

func TestPreviewPlanUpgradesBuiltinPDF(t *testing.T) {
	app := &App{}
	ent := provider.Entry{Name: "report.pdf", Ext: ".pdf", Path: "/tmp/report.pdf", HostID: provider.LocalHostID}
	plan := preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.pdf", Token: "tok-1", URL: "http://127.0.0.1/plugins/sonar.pdf/index.html", Entry: ent}
	got := app.previewPlanForEntry(ent, plan)
	if got.Kind != preview.KindNativePDF {
		t.Fatalf("kind = %v, want KindNativePDF", got.Kind)
	}
	if got.Token != "tok-1" {
		t.Fatalf("token = %q, want preserved", got.Token)
	}
	if got.URL != "" {
		t.Fatalf("URL = %q, want cleared", got.URL)
	}
	// Non-built-in PDF plugins keep their WebView plan.
	thirdParty := preview.Plan{Kind: preview.KindWebView, PluginID: "third.party.pdf", Token: "tok-2", URL: "http://x", Entry: ent}
	if got := app.previewPlanForEntry(ent, thirdParty); got.Kind != preview.KindWebView {
		t.Fatalf("third-party plugin kind = %v, want WebView", got.Kind)
	}
}

func testNativePDFDocument(contents ...string) []byte {
	kids := ""
	for i := range contents {
		if i > 0 {
			kids += " "
		}
		kids += fmt.Sprintf("%d 0 R", 4+i*2)
	}
	objs := [][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
		[]byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, len(contents))),
		[]byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
	}
	for i, content := range contents {
		objs = append(objs, []byte(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+i*2)))
		stream := append([]byte(fmt.Sprintf("<< /Length %d >>\nstream\n", len(content))), content...)
		stream = append(stream, []byte("\nendstream")...)
		objs = append(objs, stream)
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objs)+1)
	for i, o := range objs {
		offsets[i+1] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		b.Write(o)
		b.WriteString("\nendobj\n")
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objs)+1)
	b.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

func TestNativePDFOpenPagesToolbarAndSearch(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "sample.pdf")
	data := testNativePDFDocument(
		"BT /F1 24 Tf 72 720 Td (Hello Sonar PDF) Tj ET",
		"BT /F1 24 Tf 72 720 Td (Second Page) Tj ET",
	)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativePDF || pt.needsWebView() {
		t.Fatalf("plan = %+v, want native PDF without WebView", pt.Plan)
	}
	st := pt.nativePDF
	if st == nil || st.status != nativePDFReady || st.doc == nil {
		status := nativePDFLoading
		var msg string
		if st != nil {
			status, msg = st.status, st.errMsg
		}
		t.Fatalf("native PDF not ready: status=%v err=%q", status, msg)
	}
	if st.pageCount != 2 {
		t.Fatalf("page count = %d, want 2", st.pageCount)
	}
	if !st.recomputeLayout(424, 700) || !st.layoutValid {
		t.Fatal("layout should be valid")
	}
	spec := app.nativePDFToolbarSpec(pt)
	if len(spec.Primary) < 6 || spec.Primary[1].ID != "page" || spec.Primary[1].Total != 2 {
		t.Fatalf("unexpected toolbar spec: %+v", spec.Primary)
	}

	app.startNativePDFSearch(pt, st, "Hello")
	if len(st.searchMatches) == 0 || st.searchMatches[0].page != 0 {
		t.Fatalf("search matches = %+v, want a match on page 0", st.searchMatches)
	}
	if st.searchIdx != 0 || st.currentPage != 0 {
		t.Fatalf("search jump: idx=%d current=%d", st.searchIdx, st.currentPage)
	}
	app.startNativePDFSearch(pt, st, "")
	if len(st.searchMatches) != 0 || st.searching {
		t.Fatal("empty search should clear matches")
	}

	if got, err := st.doc.PageChars(st.ctx, 0); err != nil || len(got) == 0 {
		t.Fatalf("PageChars = %d chars, err=%v", len(got), err)
	}
}

func TestNativePDFPointerSelectionFlow(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	st := nativePDFTestDoc(1)
	st.fitMode = nativePDFFitWidth
	st.recomputeLayout(424, 700)
	chars := []pdfnative.TextChar{
		{R: 'H', X: 10, Y: 20, W: 8, H: 10},
		{R: 'i', X: 18, Y: 20, W: 4, H: 10},
		{R: ' ', X: 22, Y: 20, W: 4, H: 10},
		{R: 'P', X: 26, Y: 20, W: 8, H: 10},
		{R: 'D', X: 34, Y: 20, W: 8, H: 10},
		{R: 'F', X: 42, Y: 20, W: 8, H: 10},
	}
	st.textCache[0] = &nativePDFPageText{chars: chars}
	pt := &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativePDF}, nativePDF: st}
	pageX := func(ptX float64) float32 { return st.pageX[0] + float32(ptX)*st.scale }
	pageY := func(ptY float64) float32 { return st.pageY[0] + float32(ptY)*st.scale }

	if !app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: pageX(12), Y: pageY(25)}) {
		t.Fatal("pointer down should be consumed")
	}
	if st.selAnchorIdx != 0 || !st.hasSelection {
		t.Fatalf("pointer down selection anchor = %d has=%v", st.selAnchorIdx, st.hasSelection)
	}
	if !app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputPointerMove, X: pageX(36), Y: pageY(25)}) {
		t.Fatal("pointer move should be consumed")
	}
	if st.selFocusIdx != 4 {
		t.Fatalf("pointer move focus = %d, want 4", st.selFocusIdx)
	}
	app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputPointerUp})
	if st.selecting {
		t.Fatal("pointer up should finish selection")
	}
	if got := st.selectionText(); got != "Hi PD" {
		t.Fatalf("selection text = %q, want %q", got, "Hi PD")
	}

	// Double click selects the word under the pointer.
	app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 2, X: pageX(36), Y: pageY(25)})
	app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputPointerUp})
	if got := st.selectionText(); got != "PDF" {
		t.Fatalf("double-click selection = %q, want PDF", got)
	}

	// Escape without modifiers clears the selection.
	app.nativePDFInput(pt, st, nil, ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyEscape})
	if st.hasSelection {
		t.Fatal("Escape should clear text selection")
	}
}
