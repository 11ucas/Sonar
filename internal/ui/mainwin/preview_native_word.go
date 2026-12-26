package mainwin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

// nativeWordImageEntry caches one embedded image, loaded asynchronously from
// the parsed document's media part.
type nativeWordImageEntry struct {
	loading bool
	missing bool
	bmp     *ui.Bitmap
}

// nativeWordDoc is the read-only state behind one native Word preview tab.
type nativeWordDoc struct {
	token  string
	hostID provider.HostID
	path   string
	entry  provider.Entry

	loading         bool
	loaded          bool
	confirmPending  bool
	confirmSize     int64
	remoteConfirmed bool
	errCode         string
	errMsg          string

	meta   preview.WordMetaResponse
	blocks []preview.WordBlock
	page   preview.WordPageSetup

	// Presentation and outline.
	zoom               float32
	fitMode            bool
	viewportW          float32
	viewportDirty      bool
	outlineOpen        bool
	outlineAutoDone    bool
	pendingScrollBlock int
	useList            bool
	list               ui.ListState

	// In-document search.
	searchQuery   string
	searchMatches []nativeWordSearchMatch
	searchByPara  map[*preview.WordParagraph][]nativeWordSearchMatch
	searchIndex   int

	images map[string]*nativeWordImageEntry
}

// resetNativeWord drops all native Word state. In-flight typed API calls check
// the document pointer before installing their result.
func (pt *PreviewTab) resetNativeWord() {
	if pt == nil {
		return
	}
	pt.nativeWord = nil
}

// startNativeWordLoad begins loading a Word document through the preview
// manager's typed API (never HTTP) and installs it on the UI thread.
func (a *App) startNativeWordLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.resetNativeWord()
	doc := &nativeWordDoc{
		token:              pt.Plan.Token,
		hostID:             ent.HostID,
		path:               pt.Path,
		entry:              ent,
		loading:            true,
		zoom:               nativeWordDefaultZoom,
		fitMode:            true,
		pendingScrollBlock: -1,
		searchIndex:        -1,
		images:             make(map[string]*nativeWordImageEntry),
	}
	pt.nativeWord = doc
	a.requestNativeWordOpen(pt, doc, gen, false)
}

func (a *App) requestNativeWordOpen(pt *PreviewTab, doc *nativeWordDoc, gen uint64, confirm bool) {
	if pt == nil || doc == nil {
		return
	}
	doc.loading = true
	doc.confirmPending = false
	doc.errCode = ""
	doc.errMsg = ""
	a.syncNativeWordToolbar(pt)
	if a.win == nil {
		res, err := a.eng.Preview.OpenWord(doc.token, confirm)
		a.applyNativeWordOpen(pt, doc, gen, res, err, confirm)
		return
	}
	a.win.Invalidate()
	token := doc.token
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		res, err := a.eng.Preview.OpenWordContext(ctx, token, confirm)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen || pt.nativeWord != doc {
				return
			}
			a.applyNativeWordOpen(pt, doc, gen, res, err, confirm)
		})
	}()
}

func (a *App) applyNativeWordOpen(pt *PreviewTab, doc *nativeWordDoc, gen uint64, res preview.WordOpenResult, err error, confirm bool) {
	if pt == nil || pt.nativeWord != doc || pt.LoadGen != gen {
		return
	}
	doc.loading = false
	if err != nil {
		if errors.Is(err, preview.ErrRemoteConfirmRequired) {
			doc.loaded = false
			doc.confirmPending = true
			doc.confirmSize = pt.Plan.Entry.Size
			if doc.confirmSize <= 0 {
				doc.confirmSize = doc.entry.Size
			}
			doc.errCode = ""
			doc.errMsg = ""
		} else {
			doc.loaded = false
			doc.confirmPending = false
			doc.errCode = preview.WordErrorCode(err)
			doc.errMsg = err.Error()
		}
		a.syncNativeWordToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	if res.Meta.BlockCount > 0 && len(res.Blocks) == 0 {
		doc.loaded = false
		doc.confirmPending = false
		doc.errCode = "corrupt"
		doc.errMsg = ""
		doc.meta = res.Meta
		doc.blocks = nil
		a.syncNativeWordToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	doc.loaded = true
	doc.confirmPending = false
	doc.confirmSize = 0
	doc.remoteConfirmed = doc.remoteConfirmed || confirm
	doc.errCode = ""
	doc.errMsg = ""
	doc.meta = res.Meta
	doc.blocks = res.Blocks
	doc.page = nativeWordNormalizePage(res.Meta.Page)
	doc.useList = len(doc.blocks) > nativeWordFullRenderMaxBlocks
	doc.images = make(map[string]*nativeWordImageEntry)
	doc.searchQuery = ""
	doc.searchMatches = nil
	doc.searchByPara = nil
	doc.searchIndex = -1
	doc.pendingScrollBlock = -1
	if doc.zoom <= 0 {
		doc.zoom = nativeWordDefaultZoom
	}
	a.syncNativeWordToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// confirmNativeWordRemote downloads a large remote Word document after the
// user accepts the confirmation card.
func (a *App) confirmNativeWordRemote(pt *PreviewTab, doc *nativeWordDoc) {
	if pt == nil || doc == nil || pt.nativeWord != doc || !doc.confirmPending || doc.loading {
		return
	}
	doc.remoteConfirmed = true
	a.requestNativeWordOpen(pt, doc, pt.LoadGen, true)
}

func (a *App) nativeWordToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	spec := preview.ToolbarSpec{}
	if pt == nil || pt.nativeWord == nil {
		return spec
	}
	doc := pt.nativeWord
	if !doc.loaded {
		return spec
	}
	meta := doc.meta
	find := preview.ToolbarItem{
		ID:          "find",
		Kind:        "search",
		Icon:        "search",
		Tooltip:     a.t("preview.word_find"),
		Placeholder: a.t("preview.word_find"),
		Total:       len(doc.searchMatches),
	}
	if doc.searchQuery != "" && doc.searchIndex >= 0 && doc.searchIndex < len(doc.searchMatches) {
		find.Value = doc.searchIndex + 1
	}
	spec.Primary = []preview.ToolbarItem{
		find,
		{
			ID:       "outline",
			Kind:     "toggle",
			Icon:     "outline",
			Tooltip:  a.t("preview.word_outline"),
			Active:   doc.outlineOpen,
			Disabled: len(meta.Outline) == 0,
		},
		{ID: "zoomOut", Kind: "button", Icon: "zoom-out", Tooltip: a.t("preview.word_zoom_out")},
		{ID: "zoomIn", Kind: "button", Icon: "zoom-in", Tooltip: a.t("preview.word_zoom_in")},
		{ID: "fit", Kind: "button", Icon: "fit", Tooltip: a.t("preview.word_fit"), Active: doc.fitMode},
	}
	if meta.Format != "" {
		spec.Meta = append(spec.Meta, meta.Format)
	}
	spec.Meta = append(spec.Meta,
		a.tf("preview.word_para_count", meta.ParagraphCount),
		a.tf("preview.word_char_count", meta.CharCount),
		fmt.Sprintf("%d%%", int(math.Round(float64(doc.zoom*100)))),
	)
	if doc.searchQuery != "" {
		if len(doc.searchMatches) > 0 && doc.searchIndex >= 0 {
			spec.Meta = append(spec.Meta, fmt.Sprintf("%d/%d", doc.searchIndex+1, len(doc.searchMatches)))
		} else {
			spec.Meta = append(spec.Meta, "0/0")
		}
	}
	if meta.Truncated {
		spec.Meta = append(spec.Meta, a.t("preview.word_truncated_meta"))
	}
	return spec
}

func (a *App) syncNativeWordToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativeWord {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeWordToolbarSpec(pt))
}

func nativeWordEventText(event map[string]any, key string) string {
	if event == nil {
		return ""
	}
	if v, ok := event[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func (a *App) dispatchNativeWordToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil || pt.nativeWord == nil {
		return
	}
	doc := pt.nativeWord
	switch id {
	case "find":
		switch nativeWordEventText(event, "type") {
		case "query":
			a.runNativeWordSearch(pt, doc, nativeWordEventText(event, "query"))
		case "next":
			a.stepNativeWordSearch(pt, doc, 1)
		case "prev":
			a.stepNativeWordSearch(pt, doc, -1)
		case "close":
			a.clearNativeWordSearch(pt, doc)
		case "open":
			a.syncNativeWordToolbar(pt)
		}
	case "outline":
		if doc.loaded && len(doc.meta.Outline) > 0 {
			doc.outlineOpen = !doc.outlineOpen
			doc.outlineAutoDone = true
			doc.viewportDirty = true
			a.syncNativeWordToolbar(pt)
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	case "zoomIn":
		a.setNativeWordZoom(pt, doc, nativeWordStepZoom(doc.zoom, 1), false)
	case "zoomOut":
		a.setNativeWordZoom(pt, doc, nativeWordStepZoom(doc.zoom, -1), false)
	case "fit":
		a.setNativeWordZoom(pt, doc, doc.zoom, true)
	}
}

func (a *App) setNativeWordZoom(pt *PreviewTab, doc *nativeWordDoc, zoom float32, fit bool) {
	if pt == nil || doc == nil {
		return
	}
	doc.fitMode = fit
	if fit && doc.viewportW > 0 {
		avail := doc.viewportW - 2*nativeWordViewportPadX - nativeWordViewportScrollbar
		doc.zoom = nativeWordFitZoom(avail, nativeWordNormalizePage(doc.meta.Page).Width)
	} else {
		doc.zoom = nativeWordClampZoom(zoom)
	}
	a.syncNativeWordToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// updateNativeWordFit tracks the measured viewport width and keeps fit-width
// zoom in sync with pane resizes, like the retired plugin's resize listener.
func (a *App) updateNativeWordFit(pt *PreviewTab, doc *nativeWordDoc, viewportW float32) {
	if doc == nil || viewportW <= 0 {
		return
	}
	widthChanged := doc.viewportW != viewportW
	doc.viewportW = viewportW
	zoomChanged := false
	if doc.fitMode {
		avail := viewportW - 2*nativeWordViewportPadX - nativeWordViewportScrollbar
		if avail > 0 {
			next := nativeWordFitZoom(avail, nativeWordNormalizePage(doc.meta.Page).Width)
			if math.Abs(float64(next-doc.zoom)) > 0.004 {
				doc.zoom = next
				zoomChanged = true
			}
		}
	}
	if zoomChanged && pt != nil && pt.Plan.Token != "" {
		_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeWordToolbarSpec(pt))
	} else if widthChanged && a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) runNativeWordSearch(pt *PreviewTab, doc *nativeWordDoc, rawQuery string) {
	if pt == nil || doc == nil || pt.nativeWord != doc {
		return
	}
	q := strings.TrimSpace(rawQuery)
	doc.searchQuery = q
	doc.searchMatches = nil
	doc.searchByPara = nil
	doc.searchIndex = -1
	if q != "" && doc.loaded {
		doc.searchMatches = nativeWordSearchBlocks(doc.blocks, q, nativeWordMaxMatches)
		if len(doc.searchMatches) > 0 {
			doc.searchByPara = make(map[*preview.WordParagraph][]nativeWordSearchMatch, len(doc.searchMatches))
			for _, m := range doc.searchMatches {
				doc.searchByPara[m.para] = append(doc.searchByPara[m.para], m)
			}
			doc.searchIndex = 0
			doc.pendingScrollBlock = doc.searchMatches[0].block
		}
	}
	a.syncNativeWordToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) stepNativeWordSearch(pt *PreviewTab, doc *nativeWordDoc, dir int) {
	if pt == nil || doc == nil || len(doc.searchMatches) == 0 || doc.searchIndex < 0 {
		return
	}
	n := len(doc.searchMatches)
	doc.searchIndex = ((doc.searchIndex+dir)%n + n) % n
	doc.pendingScrollBlock = doc.searchMatches[doc.searchIndex].block
	a.syncNativeWordToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) clearNativeWordSearch(pt *PreviewTab, doc *nativeWordDoc) {
	if pt == nil || doc == nil {
		return
	}
	doc.searchQuery = ""
	doc.searchMatches = nil
	doc.searchByPara = nil
	doc.searchIndex = -1
	a.syncNativeWordToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) jumpNativeWordToBlock(pt *PreviewTab, doc *nativeWordDoc, block int) {
	if pt == nil || doc == nil || doc.loaded == false || block < 0 || block >= len(doc.blocks) {
		return
	}
	doc.pendingScrollBlock = block
	if a.win != nil {
		a.win.Invalidate()
	}
}

// handleNativeWordLink opens safe external links or scrolls to #bookmark
// anchors inside the document.
func (a *App) handleNativeWordLink(pt *PreviewTab, doc *nativeWordDoc, rawLink, kind string) {
	if pt == nil || doc == nil || pt.nativeWord != doc {
		return
	}
	rawLink = strings.TrimSpace(rawLink)
	if rawLink == "" {
		return
	}
	if kind == "anchor" || strings.HasPrefix(rawLink, "#") {
		name := strings.TrimPrefix(rawLink, "#")
		if idx, ok := doc.meta.Bookmarks[name]; ok {
			a.jumpNativeWordToBlock(pt, doc, idx)
		}
		return
	}
	low := strings.ToLower(rawLink)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") {
		a.openExternalURL(rawLink)
	}
}

// ensureNativeWordImage starts loading an embedded image once per document and
// returns its cache entry. In headless tests (no window) the read and decode
// complete synchronously; live windows patch the entry on the UI thread.
func (a *App) ensureNativeWordImage(pt *PreviewTab, doc *nativeWordDoc, img *preview.WordImage) *nativeWordImageEntry {
	if img == nil || doc == nil {
		return nil
	}
	id := strings.TrimSpace(img.RelationID)
	if id == "" {
		return nil
	}
	if doc.images == nil {
		doc.images = make(map[string]*nativeWordImageEntry)
	}
	if e, ok := doc.images[id]; ok && e != nil {
		return e
	}
	e := &nativeWordImageEntry{loading: true}
	doc.images[id] = e
	token := doc.token
	confirmed := doc.remoteConfirmed
	load := func() (*ui.Bitmap, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		data, err := a.eng.Preview.ReadWordImageContext(ctx, token, id, confirmed)
		if err != nil {
			return nil, err
		}
		return decodeNativeWordImage(ctx, data.Data)
	}
	if a.win == nil {
		bmp, err := load()
		e.loading = false
		if err != nil || bmp == nil {
			e.missing = true
		} else {
			e.bmp = bmp
		}
		return e
	}
	go func() {
		bmp, err := load()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt == nil || pt.nativeWord != doc {
				return
			}
			e.loading = false
			if err != nil || bmp == nil {
				e.missing = true
			} else {
				e.bmp = bmp
			}
			a.win.Invalidate()
		})
	}()
	return e
}

func decodeNativeWordImage(ctx context.Context, data []byte) (*ui.Bitmap, error) {
	if len(data) == 0 {
		return nil, errors.New("empty word image")
	}
	info := imageedit.Inspect(data)
	if info.Width > 0 && info.Height > 0 {
		if int64(info.Width)*int64(info.Height) > imageedit.MaxPixels || info.Width > imageedit.MaxSide || info.Height > imageedit.MaxSide {
			return nil, errors.New("word image too large")
		}
		if bm, _, _, err := decodeNativeImageBitmap(ctx, data, info.Width, info.Height, 1600); err == nil && bm != nil {
			return bm, nil
		}
	}
	return ui.DecodeBitmap(data)
}
