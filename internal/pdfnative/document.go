package pdfnative

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
)

// Document is an open PDF document. It is safe to keep open across preview
// panes; call Close when the preview no longer needs it.
type Document struct {
	engine *Engine
	worker *worker

	docRef    references.FPDF_DOCUMENT
	avail     references.FPDF_AVAIL
	reader    *rangeReader
	localFile *os.File
	pageCount int

	sizesMu   sync.Mutex
	pageSizes map[int][2]float64

	closed    atomic.Bool
	closeOnce sync.Once
	closeErr  error
}

// PageCount returns the number of pages in the document.
func (d *Document) PageCount() int {
	if d == nil {
		return 0
	}
	return d.pageCount
}

// acquire takes the document's worker slot, respecting ctx while waiting, and
// re-checks that the document has not been closed in the meantime.
func (d *Document) acquire(ctx context.Context) error {
	if d == nil || d.closed.Load() {
		return errDocumentClosed
	}
	if err := d.worker.acquire(ctx); err != nil {
		return err
	}
	if d.closed.Load() {
		d.worker.release()
		return errDocumentClosed
	}
	return nil
}

// beginStreamOp installs ctx as the network operation context for streaming
// documents. The returned function clears it.
func (d *Document) beginStreamOp(ctx context.Context) func() {
	if d.reader == nil {
		return func() {}
	}
	d.reader.beginOp(ctx)
	return d.reader.endOp
}

// streamError returns the first network/cache error recorded by the currently
// active streaming operation, if any. PDFium may silently treat a failed
// custom-stream read as empty page data, so exported operations check this
// before returning success.
func (d *Document) streamError() error {
	if d.reader == nil {
		return nil
	}
	if err := d.reader.opError(); err != nil {
		return fmt.Errorf("pdfnative: stream read failed: %w", err)
	}
	return nil
}

func (d *Document) checkPageIndex(index int) error {
	if index < 0 || index >= d.pageCount {
		return fmt.Errorf("pdfnative: page index %d out of range [0,%d)", index, d.pageCount)
	}
	return nil
}

// Close releases the document and its stream downloader. It is idempotent and
// safe to call concurrently with other Document methods.
func (d *Document) Close() (err error) {
	if d == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pdfnative: panic closing document: %v", r)
		}
	}()
	d.closeOnce.Do(func() {
		d.closed.Store(true)
		if d.reader != nil {
			// Abort any in-flight HTTP fetch so the worker lock can be
			// acquired promptly.
			d.reader.Cancel()
		}
		if d.worker != nil {
			if aerr := d.worker.acquire(context.Background()); aerr == nil {
				d.cleanupLocked()
				d.worker.release()
			}
		}
		if d.engine != nil {
			d.engine.unregisterDoc(d)
		}
	})
	return d.closeErr
}

// cleanupLocked closes all PDFium resources. The caller must hold the worker.
func (d *Document) cleanupLocked() {
	if d.worker != nil && d.worker.inst != nil {
		if d.docRef != "" {
			_, _ = d.worker.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.docRef})
			d.docRef = ""
		}
		if d.avail != "" {
			_, _ = d.worker.inst.FPDFAvail_Destroy(&requests.FPDFAvail_Destroy{AvailabilityProvider: d.avail})
			d.avail = ""
		}
	}
	if d.localFile != nil {
		_ = d.localFile.Close()
		d.localFile = nil
	}
	if d.reader != nil {
		d.reader.Cancel()
		_ = d.reader.Close()
		d.reader = nil
	}
}

// pageGeometry contains the display size and rotation of a page. The unrotated
// user-space dimensions are the page's PDF coordinate space before /Rotate is
// applied; displayed coordinates are top-left origin with y growing down.
type pageGeometry struct {
	displayW float64
	displayH float64
	userW    float64
	userH    float64
	rotation int
}

func makePageGeometry(displayW, displayH float64, rotation int) (pageGeometry, error) {
	rotation %= 4
	if rotation < 0 {
		rotation += 4
	}
	if !isFinite(displayW) || !isFinite(displayH) || displayW <= 0 || displayH <= 0 {
		return pageGeometry{}, fmt.Errorf("pdfnative: invalid page size %gx%g", displayW, displayH)
	}
	userW, userH := displayW, displayH
	if rotation%2 == 1 {
		userW, userH = displayH, displayW
	}
	return pageGeometry{
		displayW: displayW,
		displayH: displayH,
		userW:    userW,
		userH:    userH,
		rotation: rotation,
	}, nil
}

// boxToDisplay converts a PDF user-space box (left/right x, bottom/top y, y up,
// origin at the bottom-left of the unrotated page) to displayed page points
// (origin top-left, y down, after the page's /Rotate clockwise rotation).
func (g pageGeometry) boxToDisplay(left, right, bottom, top float64) Rect {
	if right < left {
		left, right = right, left
	}
	if top < bottom {
		bottom, top = top, bottom
	}
	var x0, x1, y0, y1 float64
	switch g.rotation {
	case 1: // 90 degrees clockwise: display X = y, display Y = x
		x0, x1 = bottom, top
		y0, y1 = left, right
	case 2: // 180 degrees: display X = w - x, display Y = y
		x0, x1 = g.userW-right, g.userW-left
		y0, y1 = bottom, top
	case 3: // 270 degrees clockwise (90 ccw): X = h - y, Y = w - x
		x0, x1 = g.userH-top, g.userH-bottom
		y0, y1 = g.userW-right, g.userW-left
	default: // 0 degrees: X = x, Y = h - y
		x0, x1 = left, right
		y0, y1 = g.userH-top, g.userH-bottom
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

func (d *Document) loadGeometryLocked(ctx context.Context, index int) (pageGeometry, error) {
	if err := d.checkPageIndex(index); err != nil {
		return pageGeometry{}, err
	}
	if d.reader != nil {
		if err := d.ensurePageAvailableLocked(ctx, index); err != nil {
			return pageGeometry{}, err
		}
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: d.docRef, Index: index}}
	sizeResp, err := d.worker.inst.GetPageSize(&requests.GetPageSize{Page: page})
	if err != nil {
		if serr := d.streamError(); serr != nil {
			return pageGeometry{}, serr
		}
		return pageGeometry{}, fmt.Errorf("pdfnative: get page %d size: %w", index, err)
	}
	rotResp, err := d.worker.inst.FPDFPage_GetRotation(&requests.FPDFPage_GetRotation{Page: page})
	if err != nil {
		if serr := d.streamError(); serr != nil {
			return pageGeometry{}, serr
		}
		return pageGeometry{}, fmt.Errorf("pdfnative: get page %d rotation: %w", index, err)
	}
	if serr := d.streamError(); serr != nil {
		return pageGeometry{}, serr
	}
	geom, err := makePageGeometry(sizeResp.Width, sizeResp.Height, int(rotResp.PageRotation))
	if err != nil {
		return pageGeometry{}, err
	}
	return geom, nil
}

func (d *Document) ensurePageAvailableLocked(ctx context.Context, index int) error {
	if d.avail == "" || d.reader == nil {
		return nil
	}
	reader := d.reader
	lastProgress := reader.progressCount()
	lastChange := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := d.worker.inst.FPDFAvail_IsPageAvail(&requests.FPDFAvail_IsPageAvail{
			AvailabilityProvider: d.avail,
			PageIndex:            index,
		})
		if err != nil {
			if rerr := reader.lastError(); rerr != nil {
				return fmt.Errorf("pdfnative: check page %d availability: %w", index, rerr)
			}
			return fmt.Errorf("pdfnative: check page %d availability: %w", index, err)
		}
		switch resp.IsPageAvail {
		case enums.PDF_FILEAVAIL_DATA_AVAIL:
			return nil
		case enums.PDF_FILEAVAIL_DATA_ERROR:
			if rerr := reader.opError(); rerr != nil {
				return rerr
			}
			if rerr := reader.lastError(); rerr != nil {
				return rerr
			}
			return fmt.Errorf("pdfnative: page %d is not available", index)
		case enums.PDF_FILEAVAIL_DATA_NOTAVAIL:
			if err := reader.waitPrefetch(ctx); err != nil {
				return err
			}
			if prog := reader.progressCount(); prog != lastProgress {
				lastProgress = prog
				lastChange = time.Now()
				continue
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(5 * time.Millisecond):
			}
			if time.Since(lastChange) > 30*time.Second {
				return fmt.Errorf("pdfnative: timed out waiting for page %d data", index)
			}
		default:
			return fmt.Errorf("pdfnative: unexpected page availability status %d", int(resp.IsPageAvail))
		}
	}
}

// PageSize returns the displayed page size in PDF points with the page's
// /Rotate rotation applied (a 90 or 270 degree rotation swaps width and
// height). It returns 0,0 for an invalid index or if the size cannot be read.
func (d *Document) PageSize(index int) (width, height float64) {
	if d == nil {
		return 0, 0
	}
	defer func() {
		if recover() != nil {
			width, height = 0, 0
		}
	}()
	if d.closed.Load() || index < 0 || index >= d.pageCount {
		return 0, 0
	}
	d.sizesMu.Lock()
	if sz, ok := d.pageSizes[index]; ok {
		d.sizesMu.Unlock()
		return sz[0], sz[1]
	}
	d.sizesMu.Unlock()

	ctx := context.Background()
	if err := d.acquire(ctx); err != nil {
		return 0, 0
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	// FPDF_GetPageSizeByIndexF only reads the page dictionary and already
	// applies /Rotate, so unlike a full page load it does not force page
	// resources or content streams to be fetched while laying out a streamed
	// document.
	sizeResp, err := d.worker.inst.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{
		Document: d.docRef,
		Index:    index,
	})
	if err != nil || d.streamError() != nil {
		return 0, 0
	}
	width, height = float64(sizeResp.Size.Width), float64(sizeResp.Size.Height)
	if !isFinite(width) || !isFinite(height) || width <= 0 || height <= 0 {
		return 0, 0
	}
	d.sizesMu.Lock()
	if d.pageSizes == nil {
		d.pageSizes = make(map[int][2]float64)
	}
	d.pageSizes[index] = [2]float64{width, height}
	d.sizesMu.Unlock()
	return width, height
}

// Rect is a rectangle in displayed-page PDF points (top-left origin, y down).
type Rect struct {
	X, Y, W, H float64
}

// RenderOptions controls page rasterization.
type RenderOptions struct {
	// DPI is the output resolution. Output pixels are points * DPI / 72.
	// Typical values are 96 to 192.
	DPI float64
	// Crop, when non-nil, renders only this region of the displayed page.
	// The crop is applied before scaling. Full-page output dimensions are
	// ceil(points * DPI / 72); crop pixel edges are rounded on that same
	// full-page pixel grid (matching go-pdfium) so adjacent tiles meet without
	// seams.
	Crop *Rect
}

// RenderPage renders a page to an opaque RGBA image with a white background.
// The image is in displayed page orientation (rotation applied) and matches
// PageSize and PageChars coordinates.
func (d *Document) RenderPage(ctx context.Context, index int, opts RenderOptions) (img *image.RGBA, err error) {
	defer func() {
		if r := recover(); r != nil {
			img = nil
			err = fmt.Errorf("pdfnative: panic rendering page: %v", r)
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
	if !isFinite(opts.DPI) || opts.DPI <= 0 {
		return nil, fmt.Errorf("pdfnative: invalid DPI %g", opts.DPI)
	}
	scale := opts.DPI / 72.0
	if !isFinite(scale) || scale <= 0 {
		return nil, fmt.Errorf("pdfnative: invalid render scale %g", scale)
	}

	if err := d.acquire(ctx); err != nil {
		return nil, err
	}
	defer d.worker.release()
	endOp := d.beginStreamOp(ctx)
	defer endOp()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	geom, err := d.loadGeometryLocked(ctx, index)
	if err != nil {
		return nil, err
	}
	outW, outH, startX, startY, sizeX, sizeY, err := computeRenderRegion(geom, scale, opts.Crop)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	inst := d.worker.inst
	bmpResp, err := inst.FPDFBitmap_Create(&requests.FPDFBitmap_Create{
		Width:  outW,
		Height: outH,
		Alpha:  1,
	})
	if err != nil {
		return nil, fmt.Errorf("pdfnative: create render bitmap: %w", err)
	}
	defer func() {
		_, _ = inst.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bmpResp.Bitmap})
	}()
	if _, err := inst.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{
		Bitmap: bmpResp.Bitmap,
		Left:   0,
		Top:    0,
		Width:  outW,
		Height: outH,
		Color:  0xFFFFFFFF,
	}); err != nil {
		return nil, fmt.Errorf("pdfnative: fill render bitmap: %w", err)
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: d.docRef, Index: index}}
	if _, err := inst.FPDF_RenderPageBitmap(&requests.FPDF_RenderPageBitmap{
		Bitmap: bmpResp.Bitmap,
		Page:   page,
		StartX: startX,
		StartY: startY,
		SizeX:  sizeX,
		SizeY:  sizeY,
		// PDFium already applies the page's /Rotate when rotate is 0; passing
		// a rotation here would rotate a second time.
		Rotate: 0,
		Flags:  enums.FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER,
	}); err != nil {
		return nil, fmt.Errorf("pdfnative: render page %d: %w", index, err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	strideResp, err := inst.FPDFBitmap_GetStride(&requests.FPDFBitmap_GetStride{Bitmap: bmpResp.Bitmap})
	if err != nil {
		return nil, fmt.Errorf("pdfnative: get render stride: %w", err)
	}
	bufResp, err := inst.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bmpResp.Bitmap})
	if err != nil {
		return nil, fmt.Errorf("pdfnative: get render pixels: %w", err)
	}
	stride := strideResp.Stride
	if stride < outW*4 || len(bufResp.Buffer) < stride*outH {
		return nil, errors.New("pdfnative: render bitmap buffer is smaller than expected")
	}
	out := image.NewRGBA(image.Rect(0, 0, outW, outH))
	rowBytes := outW * 4
	for y := 0; y < outH; y++ {
		copy(out.Pix[y*out.Stride:y*out.Stride+rowBytes], bufResp.Buffer[y*stride:y*stride+rowBytes])
	}
	if serr := d.streamError(); serr != nil {
		return nil, serr
	}
	// The bitmap was filled white before rendering, but PDFium may leave
	// non-opaque pixels for transparent pages; guarantee an opaque result.
	compositeOnWhite(out)
	return out, nil
}

func computeRenderRegion(geom pageGeometry, scale float64, crop *Rect) (outW, outH, startX, startY, sizeX, sizeY int, err error) {
	fullWf := math.Ceil(geom.displayW * scale)
	fullHf := math.Ceil(geom.displayH * scale)
	if !isFinite(fullWf) || !isFinite(fullHf) || fullWf < 1 || fullHf < 1 || fullWf > math.MaxInt32 || fullHf > math.MaxInt32 {
		return 0, 0, 0, 0, 0, 0, errors.New("pdfnative: page render size is out of range")
	}
	fullW, fullH := int(fullWf), int(fullHf)
	outW, outH = fullW, fullH
	startX, startY = 0, 0
	sizeX, sizeY = fullW, fullH

	if crop != nil {
		if !isFinite(crop.X) || !isFinite(crop.Y) || !isFinite(crop.W) || !isFinite(crop.H) || crop.W <= 0 || crop.H <= 0 {
			return 0, 0, 0, 0, 0, 0, errors.New("pdfnative: invalid crop rectangle")
		}
		leftf := math.Round(crop.X * scale)
		topf := math.Round(crop.Y * scale)
		rightf := math.Round((crop.X + crop.W) * scale)
		bottomf := math.Round((crop.Y + crop.H) * scale)
		if !isFinite(leftf) || !isFinite(topf) || !isFinite(rightf) || !isFinite(bottomf) ||
			math.Abs(leftf) > math.MaxInt32 || math.Abs(topf) > math.MaxInt32 ||
			math.Abs(rightf) > math.MaxInt32 || math.Abs(bottomf) > math.MaxInt32 {
			return 0, 0, 0, 0, 0, 0, errors.New("pdfnative: crop rectangle is out of range")
		}
		left, top, right, bottom := int(leftf), int(topf), int(rightf), int(bottomf)
		outW = right - left
		outH = bottom - top
		if outW < 1 || outH < 1 {
			return 0, 0, 0, 0, 0, 0, errors.New("pdfnative: crop rectangle is too small to render")
		}
		startX = -left
		startY = -top
		sizeX = fullW
		sizeY = fullH
	}

	if int64(outW)*int64(outH)*4 > math.MaxInt32 {
		return 0, 0, 0, 0, 0, 0, errors.New("pdfnative: render area is too large for the WebAssembly backend; use Crop")
	}
	return outW, outH, startX, startY, sizeX, sizeY, nil
}

func compositeOnWhite(img *image.RGBA) {
	pix := img.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		a := pix[i+3]
		if a == 0xff {
			continue
		}
		if a == 0 {
			pix[i], pix[i+1], pix[i+2], pix[i+3] = 0xff, 0xff, 0xff, 0xff
			continue
		}
		af := uint32(a)
		inv := uint32(0xff - a)
		pix[i] = uint8((uint32(pix[i])*af + 0xff*inv + 127) / 255)
		pix[i+1] = uint8((uint32(pix[i+1])*af + 0xff*inv + 127) / 255)
		pix[i+2] = uint8((uint32(pix[i+2])*af + 0xff*inv + 127) / 255)
		pix[i+3] = 0xff
	}
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
