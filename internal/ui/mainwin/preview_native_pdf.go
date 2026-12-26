package mainwin

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/11ucas/sonar/internal/pdfnative"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

var (
	nativePDFEngineOnce sync.Once
	nativePDFEngine     *pdfnative.Engine
	nativePDFEngineErr  error
)

func sharedNativePDFEngine() (*pdfnative.Engine, error) {
	nativePDFEngineOnce.Do(func() {
		cacheDir := nativePDFCacheDir()
		if cacheDir != "" && !nativePDFCacheReady(cacheDir) {
			_ = warmNativePDFCache(cacheDir)
		}
		nativePDFEngine, nativePDFEngineErr = pdfnative.New(pdfnative.Config{CacheDir: cacheDir})
	})
	return nativePDFEngine, nativePDFEngineErr
}

type nativePDFStatus uint8

const (
	nativePDFLoading nativePDFStatus = iota
	nativePDFReady
	nativePDFNeedPassword
	nativePDFError
)

type nativePDFFitMode uint8

const (
	nativePDFFitWidth nativePDFFitMode = iota
	nativePDFFitPage
	nativePDFFitActual
	nativePDFFitCustom
)

type nativePDFSideTab uint8

const (
	nativePDFSideThumbs nativePDFSideTab = iota
	nativePDFSideOutline
)

const (
	nativePDFSideWidth         = float32(196)
	nativePDFPagePadX          = float32(12)
	nativePDFPagePadTop        = float32(16)
	nativePDFPageGap           = float32(14)
	nativePDFPagePadBottom     = float32(36)
	nativePDFRenderBudgetBytes = int64(160 << 20)
	nativePDFThumbBudget       = 240
	nativePDFThumbRowHeight    = float32(132)
)

type nativePDFPageState struct {
	w, h float64 // display page size in PDF points

	bmp       *ui.Bitmap
	bmpScale  float32
	bmpDPR    float32
	bmpInvert bool
	loading   bool
	loadGen   uint64
	failed    bool
	failKey   string
	lastUsed  uint64

	thumb        *ui.Bitmap
	thumbLoading bool
	thumbFailed  bool
}

type nativePDFPageText struct {
	chars []pdfnative.TextChar
}

type nativePDFSearchMatch struct {
	page  int
	start int
	count int
	rects []pdfnative.Rect
}

type nativePDFState struct {
	app    *App
	entry  provider.Entry
	hostID provider.HostID
	path   string
	gen    uint64
	ctx    context.Context
	cancel context.CancelFunc

	status        nativePDFStatus
	loading       bool
	errMsg        string
	passwordInput string
	passwordError string
	passwordFocus bool
	passwordBusy  bool

	doc       *pdfnative.Document
	pageCount int
	pages     []nativePDFPageState

	outline        []pdfnative.OutlineItem
	outlineLoaded  bool
	outlineLoading bool
	outlineErr     string
	sidebarOpen    bool
	sideTab        nativePDFSideTab
	sideScroll     ui.ScrollState

	viewW, viewH, viewDPR float32
	layoutW, layoutH      float32
	scale                 float32
	fitMode               nativePDFFitMode
	zoom                  float32
	pageX, pageY          []float32
	pageW, pageH          []float32
	totalH                float32
	layoutValid           bool

	scroll       ui.ScrollState
	currentPage  int
	focusRequest bool
	invert       bool
	lruClock     uint64
	lruBudget    int64
	pendingPage  int // page to reveal once layout is valid, -1 none

	textCache   map[int]*nativePDFPageText
	textLoading map[int]bool
	textFailed  map[int]bool

	hasSelection  bool
	selAnchorPage int
	selAnchorIdx  int
	selFocusPage  int
	selFocusIdx   int
	selecting     bool
	selPending    bool
	selPendPage   int
	selPendX      float64
	selPendY      float64

	searchQuery   string
	searchGen     uint64
	searchCancel  context.CancelFunc
	searching     bool
	searchMatches []nativePDFSearchMatch
	searchIdx     int
	searchByPage  map[int][]int
}

// resetNativePDF cancels in-flight work and releases the native PDF state.
func (pt *PreviewTab) resetNativePDF() {
	if pt == nil || pt.nativePDF == nil {
		return
	}
	st := pt.nativePDF
	pt.nativePDF = nil
	st.close()
}

func (st *nativePDFState) close() {
	if st == nil {
		return
	}
	if st.searchCancel != nil {
		st.searchCancel()
		st.searchCancel = nil
	}
	if st.cancel != nil {
		st.cancel()
		st.cancel = nil
	}
	if st.doc != nil {
		doc := st.doc
		st.doc = nil
		go func() { _ = doc.Close() }()
	}
	for i := range st.pages {
		if st.pages[i].bmp != nil {
			st.pages[i].bmp.ReleasePixels()
			st.pages[i].bmp = nil
		}
		if st.pages[i].thumb != nil {
			st.pages[i].thumb.ReleasePixels()
			st.pages[i].thumb = nil
		}
	}
}

func nativePDFStateValid(pt *PreviewTab, st *nativePDFState, gen uint64) bool {
	return pt != nil && st != nil && pt.nativePDF == st && pt.LoadGen == gen
}

func (a *App) nativePDFDocumentSource(pt *PreviewTab, ent provider.Entry) (pdfnative.DocumentSource, error) {
	if ent.Path == "" {
		return pdfnative.DocumentSource{}, errors.New("empty PDF path")
	}
	if ent.HostID == "" || ent.HostID == provider.LocalHostID {
		return pdfnative.DocumentSource{LocalPath: ent.Path}, nil
	}
	if pt == nil || pt.Plan.Token == "" {
		return pdfnative.DocumentSource{}, errors.New("missing preview token")
	}
	size := ent.Size
	if size <= 0 {
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if full, err := p.Stat(ctx, ent.Path); err == nil {
				size = full.Size
			}
			cancel()
		}
	}
	if size <= 0 {
		return pdfnative.DocumentSource{}, errors.New("missing file size")
	}
	streamURL := a.eng.Preview.StreamURL(pt.Plan.Token)
	if streamURL == "" {
		return pdfnative.DocumentSource{}, errors.New("missing preview stream")
	}
	return pdfnative.DocumentSource{StreamURL: streamURL, Size: size}, nil
}

// startNativePDFLoad begins opening a PDF document asynchronously and installs it on the UI thread.
func (a *App) startNativePDFLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.resetNativePDF()
	ctx, cancel := context.WithCancel(context.Background())
	st := &nativePDFState{
		app:          a,
		entry:        ent,
		hostID:       ent.HostID,
		path:         pt.Path,
		gen:          gen,
		ctx:          ctx,
		cancel:       cancel,
		status:       nativePDFLoading,
		loading:      true,
		fitMode:      nativePDFFitWidth,
		scale:        1,
		pendingPage:  -1,
		searchIdx:    -1,
		selPendPage:  -1,
		textCache:    map[int]*nativePDFPageText{},
		textLoading:  map[int]bool{},
		textFailed:   map[int]bool{},
		searchByPage: map[int][]int{},
		viewW:        400,
		viewH:        600,
		viewDPR:      1,
	}
	pt.nativePDF = st
	a.syncNativePDFToolbar(pt)

	src, err := a.nativePDFDocumentSource(pt, ent)
	if err != nil {
		st.loading = false
		st.status = nativePDFError
		st.errMsg = a.tf("preview.pdf_load_failed", err.Error())
		a.syncNativePDFToolbar(pt)
		return
	}
	a.openNativePDFDocument(pt, st, src, "")
}

func (a *App) openNativePDFDocument(pt *PreviewTab, st *nativePDFState, src pdfnative.DocumentSource, password string) {
	if st == nil || st.ctx == nil {
		return
	}
	st.loading = true
	st.passwordBusy = password != ""
	gen := st.gen
	openFn := func() (*pdfnative.Document, error) {
		eng, err := sharedNativePDFEngine()
		if err != nil {
			return nil, err
		}
		return eng.Open(st.ctx, src, password)
	}
	if a.win == nil {
		doc, err := openFn()
		a.finishNativePDFOpen(pt, st, gen, doc, err, password)
		return
	}
	go func() {
		doc, err := openFn()
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, gen) {
				if doc != nil {
					go func() { _ = doc.Close() }()
				}
				return
			}
			a.finishNativePDFOpen(pt, st, gen, doc, err, password)
		})
	}()
}

func (a *App) finishNativePDFOpen(pt *PreviewTab, st *nativePDFState, gen uint64, doc *pdfnative.Document, err error, password string) {
	if !nativePDFStateValid(pt, st, gen) {
		if doc != nil {
			go func() { _ = doc.Close() }()
		}
		return
	}
	st.loading = false
	st.passwordBusy = false
	if err != nil {
		if errors.Is(err, pdfnative.ErrPasswordRequired) || errors.Is(err, pdfnative.ErrInvalidPassword) {
			st.status = nativePDFNeedPassword
			st.passwordFocus = true
			if password != "" || errors.Is(err, pdfnative.ErrInvalidPassword) {
				st.passwordError = a.t("preview.pdf_password_wrong")
			} else {
				st.passwordError = ""
			}
			a.syncNativePDFToolbar(pt)
			return
		}
		st.status = nativePDFError
		st.errMsg = a.tf("preview.pdf_load_failed", err.Error())
		a.syncNativePDFToolbar(pt)
		return
	}
	if doc == nil {
		st.status = nativePDFError
		st.errMsg = a.tf("preview.pdf_load_failed", "empty document")
		a.syncNativePDFToolbar(pt)
		return
	}
	if st.doc != nil {
		old := st.doc
		go func() { _ = old.Close() }()
	}
	st.doc = doc
	st.status = nativePDFReady
	st.errMsg = ""
	st.passwordError = ""
	st.passwordInput = ""
	st.pageCount = doc.PageCount()
	if st.pageCount < 1 {
		st.pageCount = 1
	}
	st.pages = make([]nativePDFPageState, st.pageCount)
	for i := 0; i < st.pageCount; i++ {
		w, h := doc.PageSize(i)
		if w <= 0 || h <= 0 {
			w, h = 595, 842
		}
		st.pages[i].w = w
		st.pages[i].h = h
	}
	st.layoutValid = false
	st.textCache = map[int]*nativePDFPageText{}
	st.textLoading = map[int]bool{}
	st.textFailed = map[int]bool{}
	st.hasSelection = false
	st.selecting = false
	st.selPending = false
	st.searchQuery = ""
	st.searchMatches = nil
	st.searchIdx = -1
	st.searchByPage = map[int][]int{}
	st.searching = false
	if st.searchCancel != nil {
		st.searchCancel()
		st.searchCancel = nil
	}
	st.currentPage = 0
	st.pendingPage = -1
	st.scroll.X, st.scroll.Y = 0, 0
	a.syncNativePDFToolbar(pt)
	a.loadNativePDFOutline(pt, st)
}

func (a *App) retryNativePDFLoad(pt *PreviewTab) {
	st := pt.nativePDF
	if st == nil {
		return
	}
	src, err := a.nativePDFDocumentSource(pt, st.entry)
	if err != nil {
		st.status = nativePDFError
		st.errMsg = a.tf("preview.pdf_load_failed", err.Error())
		return
	}
	st.status = nativePDFLoading
	st.errMsg = ""
	st.passwordError = ""
	a.syncNativePDFToolbar(pt)
	a.openNativePDFDocument(pt, st, src, st.passwordInput)
}

func (a *App) submitNativePDFPassword(pt *PreviewTab) {
	st := pt.nativePDF
	if st == nil || st.status != nativePDFNeedPassword || st.loading || st.passwordBusy {
		return
	}
	src, err := a.nativePDFDocumentSource(pt, st.entry)
	if err != nil {
		st.errMsg = a.tf("preview.pdf_load_failed", err.Error())
		st.status = nativePDFError
		return
	}
	st.passwordError = ""
	st.status = nativePDFLoading
	a.syncNativePDFToolbar(pt)
	a.openNativePDFDocument(pt, st, src, st.passwordInput)
}

func (a *App) loadNativePDFOutline(pt *PreviewTab, st *nativePDFState) {
	if st == nil || st.doc == nil || st.outlineLoaded || st.outlineLoading {
		return
	}
	st.outlineLoading = true
	doc := st.doc
	gen := st.gen
	ctx, cancel := context.WithTimeout(st.ctx, 15*time.Second)
	if a.win == nil {
		items, err := doc.Outline(ctx)
		cancel()
		st.outlineLoading = false
		st.outlineLoaded = true
		if err != nil {
			st.outlineErr = err.Error()
		} else {
			st.outline = items
		}
		return
	}
	go func() {
		items, err := doc.Outline(ctx)
		cancel()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, gen) {
				return
			}
			st.outlineLoading = false
			st.outlineLoaded = true
			if err != nil {
				st.outlineErr = err.Error()
			} else {
				st.outlineErr = ""
				st.outline = items
			}
		})
	}()
}

func nativePDFClamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// recomputeLayout lays out pages for the viewer width and current fit mode.
// It reports whether the layout changed enough to require a redraw.
func (st *nativePDFState) recomputeLayout(availW, availH float32) bool {
	if st == nil || st.pageCount <= 0 || availW < 40 || availH < 40 {
		return false
	}
	if len(st.pages) == 0 {
		return false
	}
	p0w, p0h := st.pages[0].w, st.pages[0].h
	if p0w <= 0 || p0h <= 0 {
		p0w, p0h = 595, 842
	}
	availPageW := availW - 2*nativePDFPagePadX
	if availPageW < 80 {
		availPageW = 80
	}
	availPageH := availH - nativePDFPagePadTop - nativePDFPagePadBottom
	if availPageH < 80 {
		availPageH = 80
	}
	var scale float32
	switch st.fitMode {
	case nativePDFFitWidth:
		scale = availPageW / float32(p0w)
		scale = nativePDFClamp(scale, 0.4, 3.0)
	case nativePDFFitPage:
		sw := availPageW / float32(p0w)
		sh := availPageH / float32(p0h)
		scale = sw
		if sh < scale {
			scale = sh
		}
		scale = nativePDFClamp(scale, 0.4, 3.0)
	case nativePDFFitActual:
		scale = 1
	default:
		scale = st.zoom
		if scale <= 0 {
			scale = 1
		}
		scale = nativePDFClamp(scale, 0.25, 6.0)
	}
	st.zoom = scale
	changed := !st.layoutValid || st.layoutW != availW || st.layoutH != availH || st.scale != scale
	st.viewW, st.viewH = availW, availH
	st.layoutW, st.layoutH = availW, availH
	st.scale = scale

	anchorPage := -1
	anchorFrac := float32(0)
	if st.layoutValid && st.viewH > 0 && len(st.pageY) == st.pageCount {
		anchorPage = st.pageAtContentY(st.scroll.Y)
		if anchorPage >= 0 && anchorPage < len(st.pageY) && st.pageH[anchorPage] > 0 {
			anchorFrac = (st.scroll.Y - st.pageY[anchorPage]) / st.pageH[anchorPage]
			anchorFrac = nativePDFClamp(anchorFrac, 0, 1)
		}
	}

	if len(st.pageX) != st.pageCount {
		st.pageX = make([]float32, st.pageCount)
		st.pageY = make([]float32, st.pageCount)
		st.pageW = make([]float32, st.pageCount)
		st.pageH = make([]float32, st.pageCount)
	}
	y := nativePDFPagePadTop
	for i := 0; i < st.pageCount; i++ {
		pg := &st.pages[i]
		w := float32(pg.w) * scale
		h := float32(pg.h) * scale
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
		st.pageW[i] = w
		st.pageH[i] = h
		st.pageX[i] = (availW - w) / 2
		st.pageY[i] = y
		y += h
		if i < st.pageCount-1 {
			y += nativePDFPageGap
		}
	}
	st.totalH = y + nativePDFPagePadBottom
	st.layoutValid = true
	if changed && anchorPage >= 0 && anchorPage < st.pageCount {
		st.scroll.Y = st.pageY[anchorPage] + anchorFrac*st.pageH[anchorPage]
	}
	if st.pendingPage >= 0 && st.pendingPage < st.pageCount {
		st.scroll.Y = st.pageY[st.pendingPage] - nativePDFPagePadTop
		if st.scroll.Y < 0 {
			st.scroll.Y = 0
		}
		st.currentPage = st.pendingPage
		st.pendingPage = -1
	} else if st.currentPage >= st.pageCount {
		st.currentPage = st.pageCount - 1
	}
	return changed
}

func (st *nativePDFState) pageAtContentY(y float32) int {
	if st == nil || st.pageCount <= 0 || !st.layoutValid {
		return 0
	}
	if y <= st.pageY[0] {
		return 0
	}
	lo, hi := 0, st.pageCount-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if st.pageY[mid] <= y {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// updateCurrentPageFromScroll refreshes the reading page and reports whether it changed.
func (st *nativePDFState) updateCurrentPageFromScroll() (int, bool) {
	if st == nil || !st.layoutValid || st.pageCount == 0 {
		return 0, false
	}
	probe := st.scroll.Y + st.viewH*0.35
	page := st.pageAtContentY(probe)
	if page < 0 {
		page = 0
	}
	if page >= st.pageCount {
		page = st.pageCount - 1
	}
	if page != st.currentPage {
		st.currentPage = page
		return page, true
	}
	return page, false
}

func (a *App) nativePDFInvalidate() {
	if a != nil && a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativePDFJumpToPage(pt *PreviewTab, st *nativePDFState, page int) {
	if st == nil || st.pageCount <= 0 {
		return
	}
	if page < 0 {
		page = 0
	}
	if page >= st.pageCount {
		page = st.pageCount - 1
	}
	st.currentPage = page
	if st.layoutValid && page < len(st.pageY) {
		st.scroll.Y = st.pageY[page] - nativePDFPagePadTop
		if st.scroll.Y < 0 {
			st.scroll.Y = 0
		}
		st.pendingPage = -1
	} else {
		st.pendingPage = page
	}
	a.syncNativePDFToolbar(pt)
	a.nativePDFInvalidate()
}

func (a *App) nativePDFSetFitMode(pt *PreviewTab, st *nativePDFState, mode nativePDFFitMode) {
	if st == nil {
		return
	}
	if mode == nativePDFFitActual {
		st.fitMode = nativePDFFitCustom
		st.zoom = 1
	} else {
		st.fitMode = mode
	}
	st.recomputeLayout(st.viewW, st.viewH)
	a.syncNativePDFToolbar(pt)
	a.nativePDFInvalidate()
}

func (a *App) nativePDFSetCustomScale(pt *PreviewTab, st *nativePDFState, scale float32) {
	if st == nil {
		return
	}
	scale = nativePDFClamp(scale, 0.25, 6.0)
	st.fitMode = nativePDFFitCustom
	st.zoom = scale
	st.recomputeLayout(st.viewW, st.viewH)
	a.syncNativePDFToolbar(pt)
	a.nativePDFInvalidate()
}

func (a *App) syncNativePDFToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativePDF {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativePDFToolbarSpec(pt))
}

func (a *App) nativePDFToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	spec := preview.ToolbarSpec{Meta: []string{"PDF"}}
	var st *nativePDFState
	if pt != nil {
		st = pt.nativePDF
	}
	if st == nil || st.doc == nil || st.status != nativePDFReady {
		return spec
	}
	pageValue := st.currentPage + 1
	if pageValue < 1 {
		pageValue = 1
	}
	if pageValue > st.pageCount {
		pageValue = st.pageCount
	}
	fitSelected := "fit-width"
	switch st.fitMode {
	case nativePDFFitPage:
		fitSelected = "fit-page"
	case nativePDFFitActual:
		fitSelected = "actual-size"
	case nativePDFFitCustom:
		if st.scale == 1 {
			fitSelected = "actual-size"
		} else {
			fitSelected = ""
		}
	}
	searchTotal := len(st.searchMatches)
	searchValue := 0
	if st.searchIdx >= 0 && st.searchIdx < searchTotal {
		searchValue = st.searchIdx + 1
	}
	spec.Primary = []preview.ToolbarItem{
		{ID: "sidebar", Kind: "toggle", Icon: "sidebar", Tooltip: a.t("preview.pdf_sidebar"), Active: st.sidebarOpen},
		{ID: "page", Kind: "stepper", Icon: "outline", Tooltip: a.t("preview.pdf_page_nav"), Value: pageValue, Total: st.pageCount, Min: 1, Max: st.pageCount},
		{ID: "zoom-out", Kind: "button", Icon: "zoom-out", Tooltip: a.t("preview.pdf_zoom_out"), Disabled: st.scale <= 0.25},
		{ID: "fit", Kind: "menu", Icon: "fit", Tooltip: a.t("preview.pdf_view_mode"), Selected: fitSelected, Items: []preview.ToolbarMenuItem{
			{ID: "fit-width", Label: a.t("preview.pdf_fit_width")},
			{ID: "fit-page", Label: a.t("preview.pdf_fit_page")},
			{ID: "actual-size", Label: a.t("preview.pdf_actual_size")},
		}},
		{ID: "zoom-in", Kind: "button", Icon: "zoom-in", Tooltip: a.t("preview.pdf_zoom_in"), Disabled: st.scale >= 6.0},
		{ID: "find", Kind: "search", Icon: "search", Tooltip: a.t("preview.pdf_find"), Placeholder: a.t("preview.pdf_find"), Value: searchValue, Total: searchTotal},
	}
	spec.Secondary = []preview.ToolbarItem{
		{ID: "invert", Kind: "toggle", Icon: "invert", Tooltip: a.t("preview.pdf_dark_invert"), Active: st.invert},
	}
	return spec
}

func (a *App) dispatchNativePDFToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	st := pt.nativePDF
	if st == nil || st.status != nativePDFReady {
		return
	}
	switch id {
	case "sidebar":
		st.sidebarOpen = !st.sidebarOpen
		a.syncNativePDFToolbar(pt)
		a.nativePDFInvalidate()
	case "page":
		evType, _ := event["type"].(string)
		switch evType {
		case "prev":
			a.nativePDFJumpToPage(pt, st, st.currentPage-1)
		case "next":
			a.nativePDFJumpToPage(pt, st, st.currentPage+1)
		case "set":
			if v, ok := nativePDFEventInt(event["value"]); ok {
				a.nativePDFJumpToPage(pt, st, v-1)
			}
		}
	case "zoom-in":
		a.nativePDFSetCustomScale(pt, st, st.scale*1.2)
	case "zoom-out":
		a.nativePDFSetCustomScale(pt, st, st.scale/1.2)
	case "fit":
		evType, _ := event["type"].(string)
		if evType == "menu" {
			opt, _ := event["option"].(string)
			switch opt {
			case "fit-width":
				a.nativePDFSetFitMode(pt, st, nativePDFFitWidth)
			case "fit-page":
				a.nativePDFSetFitMode(pt, st, nativePDFFitPage)
			case "actual-size":
				a.nativePDFSetFitMode(pt, st, nativePDFFitActual)
			}
		}
	case "find":
		evType, _ := event["type"].(string)
		switch evType {
		case "open":
			a.syncNativePDFToolbar(pt)
		case "query":
			q, _ := event["query"].(string)
			a.startNativePDFSearch(pt, st, q)
		case "next":
			a.nativePDFStepSearch(pt, st, 1)
		case "prev":
			a.nativePDFStepSearch(pt, st, -1)
		case "close":
			a.cancelNativePDFSearch(st)
			st.searchQuery = ""
			st.searchMatches = nil
			st.searchIdx = -1
			st.searching = false
			st.searchByPage = map[int][]int{}
			a.syncNativePDFToolbar(pt)
			a.nativePDFInvalidate()
		}
	case "invert":
		st.invert = !st.invert
		a.syncNativePDFToolbar(pt)
		a.nativePDFInvalidate()
	}
}

func nativePDFEventInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func (st *nativePDFState) nextLRU() uint64 {
	st.lruClock++
	return st.lruClock
}

func nativePDFEffectiveDPR(wPt, hPt float64, scale, dpr float32) float32 {
	if wPt <= 0 || hPt <= 0 {
		return 1
	}
	eff := dpr
	if eff <= 0 {
		eff = 1
	}
	const maxPixels = float64(16_000_000)
	const maxSide = float64(8192)
	pxW := wPt * float64(scale) * float64(eff)
	pxH := hPt * float64(scale) * float64(eff)
	if pxW*pxH > maxPixels && pxW > 0 && pxH > 0 {
		eff = float32(float64(eff) * math.Sqrt(maxPixels/(pxW*pxH)))
		pxW = wPt * float64(scale) * float64(eff)
		pxH = hPt * float64(scale) * float64(eff)
	}
	if pxW > maxSide && pxW > 0 {
		eff = float32(float64(eff) * maxSide / pxW)
		pxW = wPt * float64(scale) * float64(eff)
		pxH = hPt * float64(scale) * float64(eff)
	}
	if pxH > maxSide && pxH > 0 {
		eff = float32(float64(eff) * maxSide / pxH)
	}
	if eff < 0.05 {
		eff = 0.05
	}
	return eff
}

func (st *nativePDFState) pageBitmapMatches(i int) bool {
	if st == nil || i < 0 || i >= len(st.pages) {
		return false
	}
	pg := &st.pages[i]
	if pg.bmp == nil {
		return false
	}
	eff := nativePDFEffectiveDPR(pg.w, pg.h, st.scale, st.viewDPR)
	return pg.bmpScale == st.scale && math.Abs(float64(pg.bmpDPR-eff)) < 0.005 && pg.bmpInvert == st.invert
}

func (a *App) nativePDFRequestPageRender(pt *PreviewTab, st *nativePDFState, page int) {
	if st == nil || st.doc == nil || page < 0 || page >= len(st.pages) {
		return
	}
	pg := &st.pages[page]
	if pg.loading || st.pageBitmapMatches(page) || st.scale <= 0 {
		return
	}
	eff := nativePDFEffectiveDPR(pg.w, pg.h, st.scale, st.viewDPR)
	key := fmt.Sprintf("%.4f/%.4f/%v", st.scale, eff, st.invert)
	if pg.failed && pg.failKey == key {
		return
	}
	pg.loading = true
	pg.loadGen++
	lgen := pg.loadGen
	scale := st.scale
	invert := st.invert
	doc := st.doc
	gen := st.gen
	ctx := st.ctx
	dpi := 72 * float64(scale) * float64(eff)
	if a.win == nil {
		img, err := doc.RenderPage(ctx, page, pdfnative.RenderOptions{DPI: dpi})
		pg.loading = false
		if err != nil || img == nil {
			pg.failed = true
			pg.failKey = key
			return
		}
		if invert {
			nativePDFInvertImage(img)
		}
		pg.bmp = ui.NewBitmap(img)
		pg.bmpScale = scale
		pg.bmpDPR = eff
		pg.bmpInvert = invert
		pg.failed = false
		pg.failKey = ""
		pg.lastUsed = st.nextLRU()
		a.nativePDFEvictBitmaps(st)
		return
	}
	go func() {
		img, err := doc.RenderPage(ctx, page, pdfnative.RenderOptions{DPI: dpi})
		if err == nil && img != nil && invert {
			nativePDFInvertImage(img)
		}
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, gen) || pg.loadGen != lgen {
				return
			}
			pg.loading = false
			if err != nil {
				if ctx.Err() == nil {
					pg.failed = true
					pg.failKey = key
				}
				return
			}
			if img == nil {
				pg.failed = true
				pg.failKey = key
				return
			}
			pg.bmp = ui.NewBitmap(img)
			pg.bmpScale = scale
			pg.bmpDPR = eff
			pg.bmpInvert = invert
			pg.failed = false
			pg.failKey = ""
			pg.lastUsed = st.nextLRU()
			a.nativePDFEvictBitmaps(st)
			a.nativePDFInvalidate()
		})
	}()
}

func (a *App) nativePDFEvictBitmaps(st *nativePDFState) {
	if st == nil {
		return
	}
	var total int64
	for i := range st.pages {
		bm := st.pages[i].bmp
		if bm == nil {
			continue
		}
		w, h := bm.Size()
		total += int64(w) * int64(h) * 4
	}
	if st.lruBudget <= 0 {
		st.lruBudget = nativePDFRenderBudgetBytes
	}
	if total <= st.lruBudget {
		return
	}
	top := st.scroll.Y - 200
	bottom := st.scroll.Y + st.viewH + 400
	for total > st.lruBudget {
		victim := -1
		var oldest uint64
		for i := range st.pages {
			pg := &st.pages[i]
			if pg.bmp == nil || pg.loading {
				continue
			}
			if st.layoutValid && i < len(st.pageY) {
				py := st.pageY[i]
				if py+st.pageH[i] >= top && py <= bottom {
					continue
				}
			}
			if victim == -1 || pg.lastUsed < oldest {
				victim = i
				oldest = pg.lastUsed
			}
		}
		if victim == -1 {
			break
		}
		pg := &st.pages[victim]
		w, h := pg.bmp.Size()
		total -= int64(w) * int64(h) * 4
		pg.bmp.ReleasePixels()
		pg.bmp = nil
	}
}

// nativePDFEnsureVisible schedules renders and text extraction for pages near the viewport.
func (a *App) nativePDFEnsureVisible(pt *PreviewTab, st *nativePDFState) {
	if st == nil || st.doc == nil || st.status != nativePDFReady || !st.layoutValid || st.viewH <= 0 {
		return
	}
	top := st.scroll.Y - 240
	bottom := st.scroll.Y + st.viewH + 420
	for i := 0; i < st.pageCount; i++ {
		py := st.pageY[i]
		ph := st.pageH[i]
		if py+ph < top || py > bottom {
			continue
		}
		st.pages[i].lastUsed = st.nextLRU()
		a.nativePDFRequestPageRender(pt, st, i)
		// PageChars does one WebAssembly call per character; only load it on
		// demand when a pointer selection actually lands on the page instead
		// of holding the PDF worker on every scroll for pages never selected.
	}
	a.nativePDFEvictBitmaps(st)
}

func (a *App) nativePDFEnsurePageText(pt *PreviewTab, st *nativePDFState, page int) {
	if st == nil || st.doc == nil || page < 0 || page >= st.pageCount {
		return
	}
	if st.textCache[page] != nil || st.textLoading[page] || st.textFailed[page] {
		return
	}
	st.textLoading[page] = true
	doc := st.doc
	ctx := st.ctx
	gen := st.gen
	if a.win == nil {
		chars, err := doc.PageChars(ctx, page)
		delete(st.textLoading, page)
		if err != nil {
			st.textFailed[page] = true
			return
		}
		st.textCache[page] = &nativePDFPageText{chars: chars}
		if st.selPending && st.selPendPage == page {
			st.selPending = false
			if idx := nativePDFCharAt(chars, st.selPendX, st.selPendY); idx >= 0 {
				if st.hasSelection {
					st.selFocusPage = page
					st.selFocusIdx = idx
				} else {
					st.selAnchorPage, st.selAnchorIdx = page, idx
					st.selFocusPage, st.selFocusIdx = page, idx
					st.hasSelection = true
				}
			}
		}
		return
	}
	go func() {
		chars, err := doc.PageChars(ctx, page)
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, gen) {
				return
			}
			delete(st.textLoading, page)
			if err != nil {
				st.textFailed[page] = true
				return
			}
			st.textCache[page] = &nativePDFPageText{chars: chars}
			if st.selPending && st.selPendPage == page {
				st.selPending = false
				idx := nativePDFCharAt(chars, st.selPendX, st.selPendY)
				if idx >= 0 {
					if st.hasSelection {
						st.selFocusPage = page
						st.selFocusIdx = idx
					} else {
						st.selAnchorPage, st.selAnchorIdx = page, idx
						st.selFocusPage, st.selFocusIdx = page, idx
						st.hasSelection = true
					}
				}
			}
			a.nativePDFInvalidate()
		})
	}()
}

func (a *App) nativePDFRequestThumb(pt *PreviewTab, st *nativePDFState, page int) {
	if st == nil || st.doc == nil || page < 0 || page >= len(st.pages) {
		return
	}
	pg := &st.pages[page]
	if pg.thumb != nil || pg.thumbLoading || pg.thumbFailed {
		return
	}
	pg.thumbLoading = true
	doc := st.doc
	ctx := st.ctx
	gen := st.gen
	w := pg.w
	if w <= 0 {
		w = 595
	}
	dpi := 72 * 88 / w
	if dpi < 12 {
		dpi = 12
	}
	if dpi > 144 {
		dpi = 144
	}
	if a.win == nil {
		img, err := doc.RenderPage(ctx, page, pdfnative.RenderOptions{DPI: dpi})
		pg.thumbLoading = false
		if err != nil || img == nil {
			pg.thumbFailed = true
			return
		}
		pg.thumb = ui.NewBitmap(img)
		a.nativePDFEvictThumbs(st)
		return
	}
	go func() {
		img, err := doc.RenderPage(ctx, page, pdfnative.RenderOptions{DPI: dpi})
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, gen) {
				return
			}
			pg.thumbLoading = false
			if err != nil || img == nil {
				pg.thumbFailed = true
				return
			}
			pg.thumb = ui.NewBitmap(img)
			a.nativePDFEvictThumbs(st)
		})
	}()
}

func (a *App) nativePDFEvictThumbs(st *nativePDFState) {
	if st == nil {
		return
	}
	count := 0
	for i := range st.pages {
		if st.pages[i].thumb != nil {
			count++
		}
	}
	for count > nativePDFThumbBudget {
		victim := -1
		minUse := ^uint64(0)
		for i := range st.pages {
			pg := &st.pages[i]
			if pg.thumb == nil || pg.thumbLoading {
				continue
			}
			if pg.lastUsed < minUse {
				minUse = pg.lastUsed
				victim = i
			}
		}
		if victim == -1 {
			break
		}
		pg := &st.pages[victim]
		pg.thumb.ReleasePixels()
		pg.thumb = nil
		count--
	}
}

func nativePDFCharAt(chars []pdfnative.TextChar, x, y float64) int {
	best := -1
	bestScore := math.MaxFloat64
	for i := range chars {
		ch := chars[i]
		if ch.W <= 0 || ch.H <= 0 {
			continue
		}
		x0, x1 := ch.X, ch.X+ch.W
		y0, y1 := ch.Y, ch.Y+ch.H
		dx, dy := 0.0, 0.0
		if x < x0 {
			dx = x0 - x
		} else if x > x1 {
			dx = x - x1
		}
		if y < y0 {
			dy = y0 - y
		} else if y > y1 {
			dy = y - y1
		}
		score := dy*4 + dx
		if score == 0 {
			return i
		}
		if score < bestScore {
			best, bestScore = i, score
		}
	}
	return best
}

func nativePDFIsCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

func nativePDFSelectionText(chars []pdfnative.TextChar, lo, hi int) string {
	if chars == nil || lo < 0 || hi >= len(chars) || lo > hi {
		return ""
	}
	var b strings.Builder
	var prev *pdfnative.TextChar
	for i := lo; i <= hi; i++ {
		ch := chars[i]
		if ch.R == 0 || ch.R == '\n' || ch.R == '\r' {
			continue
		}
		if prev != nil {
			lineTol := math.Max(prev.H, ch.H) * 0.5
			if lineTol < 1.5 {
				lineTol = 1.5
			}
			if math.Abs(ch.Y-prev.Y) > lineTol {
				b.WriteByte('\n')
			} else {
				gap := ch.X - (prev.X + prev.W)
				if gap > math.Max(prev.H, ch.H)*0.2 && gap > 0.8 && !unicode.IsSpace(ch.R) && !unicode.IsSpace(prev.R) {
					if !nativePDFIsCJK(prev.R) && !nativePDFIsCJK(ch.R) {
						b.WriteByte(' ')
					}
				}
			}
		}
		b.WriteRune(ch.R)
		cc := ch
		prev = &cc
	}
	return b.String()
}

func nativePDFMergeRects(chars []pdfnative.TextChar, lo, hi int) []pdfnative.Rect {
	if chars == nil || lo < 0 || hi >= len(chars) || lo > hi {
		return nil
	}
	var out []pdfnative.Rect
	for i := lo; i <= hi; i++ {
		ch := chars[i]
		if ch.W <= 0 || ch.H <= 0 {
			continue
		}
		r := pdfnative.Rect{X: ch.X, Y: ch.Y, W: ch.W, H: ch.H}
		if n := len(out); n > 0 {
			prev := &out[n-1]
			sameLine := math.Abs(prev.Y-r.Y) <= math.Max(1.5, r.H*0.25)
			overlapOrAdjacent := r.X <= prev.X+prev.W+1.5 && r.X+r.W >= prev.X-1.5
			if sameLine && overlapOrAdjacent {
				right := math.Max(prev.X+prev.W, r.X+r.W)
				left := math.Min(prev.X, r.X)
				top := math.Min(prev.Y, r.Y)
				bottom := math.Max(prev.Y+prev.H, r.Y+r.H)
				prev.X, prev.Y, prev.W, prev.H = left, top, right-left, bottom-top
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

func nativePDFWordRange(chars []pdfnative.TextChar, idx int) (int, int) {
	if idx < 0 || idx >= len(chars) {
		return idx, idx
	}
	wordClass := func(r rune) uint8 {
		switch {
		case nativePDFIsCJK(r):
			return 2
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			return 1
		default:
			return 0
		}
	}
	class := wordClass(chars[idx].R)
	if class == 0 {
		return idx, idx
	}
	lo, hi := idx, idx
	for lo > 0 && wordClass(chars[lo-1].R) == class {
		lo--
	}
	for hi+1 < len(chars) && wordClass(chars[hi+1].R) == class {
		hi++
	}
	return lo, hi
}

func (st *nativePDFState) clearSelection() {
	if st == nil {
		return
	}
	st.hasSelection = false
	st.selecting = false
	st.selPending = false
	st.selPendPage = -1
}

func (st *nativePDFState) selectionRangeForPage(page int) (int, int, bool) {
	if st == nil || !st.hasSelection {
		return 0, 0, false
	}
	cache := st.textCache[page]
	if cache == nil || len(cache.chars) == 0 {
		return 0, 0, false
	}
	ap, ai := st.selAnchorPage, st.selAnchorIdx
	fp, fi := st.selFocusPage, st.selFocusIdx
	if ap > fp || (ap == fp && ai > fi) {
		ap, fp = fp, ap
		ai, fi = fi, ai
	}
	if page < ap || page > fp {
		return 0, 0, false
	}
	lo, hi := 0, len(cache.chars)-1
	if page == ap {
		lo = ai
	}
	if page == fp {
		hi = fi
	}
	if lo < 0 {
		lo = 0
	}
	if hi >= len(cache.chars) {
		hi = len(cache.chars) - 1
	}
	if lo > hi {
		return 0, 0, false
	}
	return lo, hi, true
}

func (st *nativePDFState) selectionText() string {
	if st == nil || !st.hasSelection {
		return ""
	}
	ap, ai := st.selAnchorPage, st.selAnchorIdx
	fp, fi := st.selFocusPage, st.selFocusIdx
	if ap > fp || (ap == fp && ai > fi) {
		ap, fp = fp, ap
		ai, fi = fi, ai
	}
	var parts []string
	for page := ap; page <= fp; page++ {
		cache := st.textCache[page]
		if cache == nil || len(cache.chars) == 0 {
			continue
		}
		lo, hi := 0, len(cache.chars)-1
		if page == ap {
			lo = ai
		}
		if page == fp {
			hi = fi
		}
		if lo < 0 {
			lo = 0
		}
		if hi >= len(cache.chars) {
			hi = len(cache.chars) - 1
		}
		if lo > hi {
			continue
		}
		if s := nativePDFSelectionText(cache.chars, lo, hi); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func (st *nativePDFState) selectionRectsForPage(page int) []pdfnative.Rect {
	lo, hi, ok := st.selectionRangeForPage(page)
	if !ok {
		return nil
	}
	return nativePDFMergeRects(st.textCache[page].chars, lo, hi)
}

func (st *nativePDFState) pageLocalPoint(contentX, contentY float32) (page int, px, py float64, inside bool) {
	if st == nil || !st.layoutValid || st.pageCount == 0 {
		return 0, 0, 0, false
	}
	page = st.pageAtContentY(contentY)
	if page < 0 {
		page = 0
	}
	if page >= st.pageCount {
		page = st.pageCount - 1
	}
	px = float64(contentX - st.pageX[page])
	py = float64(contentY - st.pageY[page])
	inside = px >= 0 && px <= float64(st.pageW[page]) && py >= 0 && py <= float64(st.pageH[page])
	if st.scale > 0 {
		px /= float64(st.scale)
		py /= float64(st.scale)
	}
	return page, px, py, inside
}

func (a *App) nativePDFInput(pt *PreviewTab, st *nativePDFState, c *ui.Context, ev ui.InputEvent) bool {
	if st == nil || st.status != nativePDFReady {
		return false
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		st.focusRequest = true
		if !st.layoutValid {
			return true
		}
		page, px, py, inside := st.pageLocalPoint(ev.X, ev.Y)
		if !inside {
			st.clearSelection()
			a.nativePDFInvalidate()
			return true
		}
		cache := st.textCache[page]
		if cache == nil || len(cache.chars) == 0 {
			st.selecting = true
			st.selPending = true
			st.selPendPage = page
			st.selPendX, st.selPendY = px, py
			st.hasSelection = false
			a.nativePDFEnsurePageText(pt, st, page)
			return true
		}
		idx := nativePDFCharAt(cache.chars, px, py)
		if idx < 0 {
			st.clearSelection()
			a.nativePDFInvalidate()
			return true
		}
		if ev.Clicks >= 2 {
			lo, hi := nativePDFWordRange(cache.chars, idx)
			st.selAnchorPage, st.selAnchorIdx = page, lo
			st.selFocusPage, st.selFocusIdx = page, hi
		} else {
			st.selAnchorPage, st.selAnchorIdx = page, idx
			st.selFocusPage, st.selFocusIdx = page, idx
		}
		st.hasSelection = true
		st.selecting = true
		st.selPending = false
		a.nativePDFInvalidate()
		return true
	case ui.InputPointerMove:
		if !st.selecting {
			return false
		}
		page, px, py, _ := st.pageLocalPoint(ev.X, ev.Y)
		if px < 0 {
			px = 0
		}
		if py < 0 {
			py = 0
		}
		if w := st.pages[page].w; px > w {
			px = w
		}
		if h := st.pages[page].h; py > h {
			py = h
		}
		cache := st.textCache[page]
		if cache == nil || len(cache.chars) == 0 {
			st.selPending = true
			st.selPendPage = page
			st.selPendX, st.selPendY = px, py
			a.nativePDFEnsurePageText(pt, st, page)
			return true
		}
		idx := nativePDFCharAt(cache.chars, px, py)
		if idx >= 0 {
			st.selFocusPage, st.selFocusIdx = page, idx
			a.nativePDFInvalidate()
		}
		return true
	case ui.InputPointerUp:
		if !st.selecting {
			return false
		}
		st.selecting = false
		st.selPending = false
		a.nativePDFInvalidate()
		return true
	case ui.InputScroll:
		if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
			if ev.DY == 0 {
				return true
			}
			factor := float32(math.Exp(float64(-ev.DY) * 0.01))
			a.nativePDFSetCustomScale(pt, st, st.scale*factor)
			return true
		}
		return false
	case ui.InputZoom:
		if ev.Scale > 0 && ev.Scale != 1 {
			a.nativePDFSetCustomScale(pt, st, st.scale*ev.Scale)
			return true
		}
		return false
	case ui.InputKeyDown:
		mods := ev.Mods &^ ui.Shift
		if mods&(ui.Cmd|ui.Ctrl) != 0 {
			switch ev.Key {
			case ui.KeyC:
				if ev.Mods&ui.Alt == 0 {
					if txt := st.selectionText(); txt != "" && c != nil {
						c.WriteClipboard(txt)
					}
					return true
				}
			case ui.KeyA:
				if cache := st.textCache[st.currentPage]; cache != nil && len(cache.chars) > 0 {
					st.selAnchorPage, st.selAnchorIdx = st.currentPage, 0
					st.selFocusPage, st.selFocusIdx = st.currentPage, len(cache.chars)-1
					st.hasSelection = true
					a.nativePDFInvalidate()
					return true
				}
			case ui.KeyEqual:
				a.nativePDFSetCustomScale(pt, st, st.scale*1.2)
				return true
			case ui.KeyMinus:
				a.nativePDFSetCustomScale(pt, st, st.scale/1.2)
				return true
			case ui.Key0:
				a.nativePDFSetFitMode(pt, st, nativePDFFitWidth)
				return true
			}
			return false
		}
		switch ev.Key {
		case ui.KeyEscape:
			if st.hasSelection {
				st.clearSelection()
				a.nativePDFInvalidate()
				return true
			}
		case ui.KeyPageDown:
			a.nativePDFScrollBy(st, st.viewH*0.9)
			return true
		case ui.KeyPageUp:
			a.nativePDFScrollBy(st, -st.viewH*0.9)
			return true
		case ui.KeyDown:
			a.nativePDFScrollBy(st, 48)
			return true
		case ui.KeyUp:
			a.nativePDFScrollBy(st, -48)
			return true
		case ui.KeyHome:
			st.scroll.Y = 0
			a.nativePDFInvalidate()
			return true
		case ui.KeyEnd:
			if st.layoutValid {
				st.scroll.Y = st.totalH
			}
			a.nativePDFInvalidate()
			return true
		}
	}
	return false
}

func (a *App) nativePDFScrollBy(st *nativePDFState, dy float32) {
	if st == nil {
		return
	}
	st.scroll.Y += dy
	if st.scroll.Y < 0 {
		st.scroll.Y = 0
	}
	maxY := st.totalH - st.viewH
	if maxY < 0 {
		maxY = 0
	}
	if st.scroll.Y > maxY {
		st.scroll.Y = maxY
	}
	a.nativePDFInvalidate()
}

func (a *App) cancelNativePDFSearch(st *nativePDFState) {
	if st == nil {
		return
	}
	st.searchGen++
	if st.searchCancel != nil {
		st.searchCancel()
		st.searchCancel = nil
	}
	st.searching = false
}

func (a *App) startNativePDFSearch(pt *PreviewTab, st *nativePDFState, rawQuery string) {
	if st == nil || st.doc == nil {
		return
	}
	a.cancelNativePDFSearch(st)
	query := strings.TrimSpace(rawQuery)
	st.searchQuery = rawQuery
	st.searchMatches = nil
	st.searchIdx = -1
	st.searchByPage = map[int][]int{}
	if query == "" {
		a.syncNativePDFToolbar(pt)
		a.nativePDFInvalidate()
		return
	}
	gen := st.searchGen
	doc := st.doc
	ctx, cancel := context.WithCancel(st.ctx)
	st.searchCancel = cancel
	st.searching = true
	pageCount := st.pageCount
	a.syncNativePDFToolbar(pt)
	a.nativePDFInvalidate()
	if a.win == nil {
		for page := 0; page < pageCount; page++ {
			if ctx.Err() != nil {
				break
			}
			matches, err := doc.FindText(ctx, page, query)
			if err != nil {
				continue
			}
			for _, m := range matches {
				idx := len(st.searchMatches)
				st.searchMatches = append(st.searchMatches, nativePDFSearchMatch{page: page, start: m.Start, count: m.Count, rects: m.Rects})
				st.searchByPage[page] = append(st.searchByPage[page], idx)
			}
		}
		cancel()
		st.searchCancel = nil
		st.searching = false
		if len(st.searchMatches) > 0 && st.searchIdx < 0 {
			st.searchIdx = 0
			a.nativePDFJumpToPage(pt, st, st.searchMatches[0].page)
		}
		a.syncNativePDFToolbar(pt)
		a.nativePDFInvalidate()
		return
	}
	go func() {
		for page := 0; page < pageCount; page++ {
			if ctx.Err() != nil {
				return
			}
			matches, err := doc.FindText(ctx, page, query)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			if len(matches) == 0 {
				continue
			}
			converted := make([]nativePDFSearchMatch, 0, len(matches))
			for _, m := range matches {
				converted = append(converted, nativePDFSearchMatch{
					page:  page,
					start: m.Start,
					count: m.Count,
					rects: m.Rects,
				})
			}
			a.win.Update(func() {
				if !nativePDFStateValid(pt, st, st.gen) || st.searchGen != gen {
					return
				}
				base := len(st.searchMatches)
				st.searchMatches = append(st.searchMatches, converted...)
				for i := range converted {
					idx := base + i
					st.searchByPage[converted[i].page] = append(st.searchByPage[converted[i].page], idx)
				}
				if st.searchIdx < 0 {
					st.searchIdx = 0
					a.nativePDFJumpToPage(pt, st, st.searchMatches[0].page)
				}
				a.syncNativePDFToolbar(pt)
				a.nativePDFInvalidate()
			})
		}
		a.win.Update(func() {
			if !nativePDFStateValid(pt, st, st.gen) || st.searchGen != gen {
				return
			}
			st.searching = false
			a.syncNativePDFToolbar(pt)
			a.nativePDFInvalidate()
		})
	}()
}

func (a *App) nativePDFStepSearch(pt *PreviewTab, st *nativePDFState, delta int) {
	if st == nil || len(st.searchMatches) == 0 {
		return
	}
	n := len(st.searchMatches)
	idx := st.searchIdx
	if idx < 0 {
		idx = 0
	} else {
		idx = (idx + delta + n) % n
	}
	st.searchIdx = idx
	a.nativePDFJumpToPage(pt, st, st.searchMatches[idx].page)
}

// nativePDFInvertImage applies the CSS-equivalent filter pair used by the old
// PDF WebView: invert(0.88) hue-rotate(180deg), in place.
func nativePDFInvertImage(img *image.RGBA) {
	if img == nil {
		return
	}
	const invA = 0.88
	const k = 1 - 2*invA
	const off = 255 * invA
	const (
		m00, m01, m02 = -0.574, 1.430, 0.144
		m10, m11, m12 = 0.426, 0.430, 0.144
		m20, m21, m22 = 0.426, 1.430, -0.856
	)
	clamp := func(v float64) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v + 0.5)
	}
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		r, g, b := float64(pix[i]), float64(pix[i+1]), float64(pix[i+2])
		pix[i] = clamp(k*(m00*r+m01*g+m02*b) + off)
		pix[i+1] = clamp(k*(m10*r+m11*g+m12*b) + off)
		pix[i+2] = clamp(k*(m20*r+m21*g+m22*b) + off)
	}
}
