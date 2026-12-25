package mainwin

import (
	"container/list"
	"context"
	"errors"
	"io"
	"math"
	"strings"
	"sync"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

const (
	// nativeImageFitMaxSide caps the longest side of the first bitmap decoded
	// to fit the pane.
	nativeImageFitMaxSide = 4096
	// nativeImageFitDefaultSide is the fit-stage target when the viewport size
	// is not known yet (first open in a fresh pane).
	nativeImageFitDefaultSide = 2048
	// nativeImageHighMaxSide and nativeImageHighMaxPixels bound the highest
	// resolution bitmap decoded on demand for zooming / 1:1. Images inside the
	// hard limits (imageedit.MaxPixels / imageedit.MaxSide) but beyond this
	// budget remain previewable, capped at this resolution.
	nativeImageHighMaxSide   = 8192
	nativeImageHighMaxPixels = 50_000_000
	// nativeImageReadCap bounds how many bytes are read for one preview.
	nativeImageReadCap = 512 << 20
	// nativeImageProbeBytes is the prefix read first to sniff the format and
	// dimensions before the whole file is fetched.
	nativeImageProbeBytes = 256 << 10
	// nativeImageCacheBudget bounds the bitmaps kept in the recent-images LRU.
	nativeImageCacheBudget = 192 << 20
)

var errNativeImageTooLarge = errors.New("native image: exceeds read limit")

// isImagePreviewEntry reports whether ent is an image owned by the built-in
// native image preview (previously rendered by the sonar.media WebView).
func isImagePreviewEntry(ent provider.Entry) bool {
	if ent.Path == "" || ent.IsDir || ent.IsCloudOnly() {
		return false
	}
	mime := strings.ToLower(ent.MimeType)
	if strings.HasPrefix(mime, "video/") || strings.HasPrefix(mime, "audio/") {
		return false
	}
	if strings.HasPrefix(mime, "image/") {
		return true
	}
	switch strings.ToLower(ent.Ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
}

// nativeImagePlanForEntry upgrades built-in image previews to the native MyGo
// image viewer. Images that previously matched the built-in sonar.media
// plugin, or that match no plugin at all, are claimed; explicit third-party
// plugins and CLI adapters keep priority.
func nativeImagePlanForEntry(ent provider.Entry, plan preview.Plan) (preview.Plan, bool) {
	if !isImagePreviewEntry(ent) {
		return plan, false
	}
	switch {
	case plan.Kind == preview.KindNative:
	case plan.Kind == preview.KindWebView && plan.PluginID == "sonar.media":
	default:
		return plan, false
	}
	return preview.Plan{
		Kind:  preview.KindNativeImage,
		Entry: ent,
	}, true
}

func nativeImageFormatLabel(format, ext string) string {
	switch strings.ToLower(format) {
	case imageedit.FormatJPEG:
		return "JPEG"
	case imageedit.FormatPNG:
		return "PNG"
	case imageedit.FormatWebP:
		return "WebP"
	case imageedit.FormatBMP:
		return "BMP"
	case imageedit.FormatGIF:
		return "GIF"
	case "svg":
		return "SVG"
	case "ico":
		return "ICO"
	case "heic":
		return "HEIC"
	case "avif":
		return "AVIF"
	case "tiff":
		return "TIFF"
	case "isobmff":
		return "HEIF"
	}
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext != "" {
		return strings.ToUpper(ext)
	}
	return "—"
}

func nativeImageUnsupportedLabel(info imageedit.Info, ext string) (label string, animated bool) {
	label = nativeImageFormatLabel(info.Format, ext)
	if info.Animated {
		animated = true
		if strings.EqualFold(info.Format, imageedit.FormatPNG) {
			label = "APNG"
		}
	}
	return label, animated
}

func nativeImageExceedsLimits(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	return int64(w)*int64(h) > imageedit.MaxPixels || w > imageedit.MaxSide || h > imageedit.MaxSide
}

// classifyNativeImage turns a full-file inspection into the native preview
// decision. PNG / JPEG / static WebP / BMP within the hard limits are the only
// natively rendered formats; GIF (even static), SVG, ICO, HEIC, AVIF, TIFF,
// APNG and animated WebP are unsupported.
func classifyNativeImage(info imageedit.Info, ext string) (status nativeImageStatus, label string, animated bool) {
	label, animated = nativeImageUnsupportedLabel(info, ext)
	format := strings.ToLower(info.Format)
	switch format {
	case imageedit.FormatPNG, imageedit.FormatJPEG, imageedit.FormatWebP, imageedit.FormatBMP:
	default:
		if format == "" {
			return nativeImageDecodeFailed, "", false
		}
		return nativeImageUnsupported, label, animated
	}
	if info.Animated || info.Reason == imageedit.ReasonAnimated {
		return nativeImageUnsupported, label, true
	}
	if info.Reason == imageedit.ReasonTooLarge || nativeImageExceedsLimits(info.Width, info.Height) {
		return nativeImageTooLarge, "", false
	}
	if info.Width <= 0 || info.Height <= 0 {
		return nativeImageDecodeFailed, "", false
	}
	switch info.Reason {
	case imageedit.ReasonUnsupported:
		return nativeImageUnsupported, label, false
	case imageedit.ReasonUnreadable:
		return nativeImageDecodeFailed, "", false
	}
	return nativeImageReady, "", false
}

// earlyNativeImageDecision classifies a prefix of the file so unsupported or
// oversized images never need the whole file downloaded. It returns decided
// false when the full bytes are needed for a final decision.
func earlyNativeImageDecision(probe []byte, ext string) (res nativeImageLoadResult, decided bool) {
	format := imageedit.DetectFormat(probe)
	if format == "" {
		return nativeImageLoadResult{status: nativeImageDecodeFailed}, true
	}
	info := imageedit.Inspect(probe)
	switch strings.ToLower(format) {
	case imageedit.FormatJPEG, imageedit.FormatPNG, imageedit.FormatWebP, imageedit.FormatBMP:
	default:
		label, animated := nativeImageUnsupportedLabel(info, ext)
		if info.Format == "" {
			label = nativeImageFormatLabel(format, ext)
		}
		return nativeImageLoadResult{status: nativeImageUnsupported, format: format, label: label, animated: animated}, true
	}
	label, _ := nativeImageUnsupportedLabel(info, ext)
	if info.Animated {
		return nativeImageLoadResult{status: nativeImageUnsupported, format: format, label: label, animated: true}, true
	}
	if info.Reason == imageedit.ReasonTooLarge || nativeImageExceedsLimits(info.Width, info.Height) {
		return nativeImageLoadResult{status: nativeImageTooLarge, format: format, width: info.Width, height: info.Height}, true
	}
	return nativeImageLoadResult{}, false
}

// nativeImageStageTarget picks the longest side of the fit-stage bitmap: the
// image's displayed size in DIP at fit multiplied by the device pixel ratio,
// capped at nativeImageFitMaxSide.
func nativeImageStageTarget(viewW, viewH, dpr float32, width, height int) int {
	origMax := max(width, height)
	if origMax <= 0 {
		return nativeImageFitDefaultSide
	}
	if viewW <= 0 || viewH <= 0 || dpr <= 0 || width <= 0 || height <= 0 {
		return min(origMax, nativeImageFitDefaultSide)
	}
	fit := min(min(viewW/float32(width), viewH/float32(height)), 1)
	need := int(math.Ceil(float64(origMax) * float64(fit) * float64(dpr)))
	need = max(need, 128)
	need = min(need, nativeImageFitMaxSide)
	need = min(need, origMax)
	return need
}

// nativeImageHighTarget picks the longest side of the highest-resolution
// bitmap the preview will decode: the original resolution inside the safe
// budget (nativeImageHighMaxSide / nativeImageHighMaxPixels), or the largest
// size inside the budget otherwise.
func nativeImageHighTarget(width, height int) int {
	origMax := max(width, height)
	if origMax <= 0 {
		return 0
	}
	target := origMax
	if target > nativeImageHighMaxSide {
		target = nativeImageHighMaxSide
	}
	pixels := int64(width) * int64(height)
	if pixels > nativeImageHighMaxPixels {
		scale := math.Sqrt(float64(nativeImageHighMaxPixels) / float64(pixels))
		if capSide := int(math.Floor(float64(origMax) * scale)); capSide < target {
			target = capSide
		}
	}
	return max(target, 1)
}

// nativeImageLoadResult is produced off the UI thread and installed on it.
type nativeImageLoadResult struct {
	status   nativeImageStatus
	label    string
	animated bool
	format   string
	width    int
	height   int

	data       []byte
	fitBitmap  *ui.Bitmap
	fitMaxSide int
	full       bool // fitBitmap already holds the original resolution
	cancelled  bool
}

// nativeImageCacheKey identifies a decoded bitmap of one file version/stage.
type nativeImageCacheKey struct {
	hostID provider.HostID
	path   string
	modNs  int64
	size   int64
	stage  string // "fit" | "high"
}

type nativeImageCacheValue struct {
	key     nativeImageCacheKey
	bitmap  *ui.Bitmap
	maxSide int
	width   int
	height  int
	format  string
	full    bool
	bytes   int64
}

// nativeImageCache is a small thread-safe LRU of decoded bitmaps shared by
// preview tabs so navigating back to a recent image is instant.
type nativeImageCache struct {
	mu      sync.Mutex
	budget  int64
	entries map[nativeImageCacheKey]*list.Element
	order   *list.List
	bytes   int64
}

func newNativeImageCache(budget int64) *nativeImageCache {
	return &nativeImageCache{
		budget:  budget,
		entries: make(map[nativeImageCacheKey]*list.Element),
		order:   list.New(),
	}
}

func bitmapByteSize(bm *ui.Bitmap) int64 {
	if bm == nil {
		return 0
	}
	w, h := bm.Size()
	return int64(w) * int64(h) * 4
}

func (c *nativeImageCache) get(key nativeImageCacheKey) *nativeImageCacheValue {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.entries[key]
	if !ok {
		return nil
	}
	c.order.MoveToFront(el)
	return el.Value.(*nativeImageCacheValue)
}

func (c *nativeImageCache) put(v *nativeImageCacheValue) {
	if c == nil || v == nil || v.bitmap == nil || v.bytes <= 0 || v.bytes > c.budget {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[v.key]; ok {
		old := el.Value.(*nativeImageCacheValue)
		c.bytes -= old.bytes
		el.Value = v
		c.bytes += v.bytes
		c.order.MoveToFront(el)
	} else {
		el := c.order.PushFront(v)
		c.entries[v.key] = el
		c.bytes += v.bytes
	}
	for c.bytes > c.budget {
		back := c.order.Back()
		if back == nil {
			break
		}
		ev := back.Value.(*nativeImageCacheValue)
		delete(c.entries, ev.key)
		c.order.Remove(back)
		c.bytes -= ev.bytes
	}
}

func (c *nativeImageCache) len() int {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

func nativeImageCacheKeyFor(ent provider.Entry, stage string) nativeImageCacheKey {
	return nativeImageCacheKey{
		hostID: ent.HostID,
		path:   ent.Path,
		modNs:  ent.ModTime.UnixNano(),
		size:   ent.Size,
		stage:  stage,
	}
}

// readNativeImageFull reads the whole image through the provider, refusing
// files larger than the preview read cap.
func readNativeImageFull(ctx context.Context, p provider.FileProvider, path string, expectedSize int64) ([]byte, error) {
	if expectedSize > nativeImageReadCap {
		return nil, errNativeImageTooLarge
	}
	rc, total, err := p.OpenRead(ctx, path, provider.ReadRange{})
	if err != nil {
		return nil, err
	}
	if total > nativeImageReadCap {
		_ = rc.Close()
		return nil, errNativeImageTooLarge
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, nativeImageReadCap+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > nativeImageReadCap {
		return nil, errNativeImageTooLarge
	}
	return data, nil
}

// readNativeImageProbe reads at most nativeImageProbeBytes from the start.
func readNativeImageProbe(ctx context.Context, p provider.FileProvider, path string) ([]byte, error) {
	rc, _, err := p.OpenRead(ctx, path, provider.ReadRange{Length: nativeImageProbeBytes})
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, nativeImageProbeBytes))
}

// readAndClassifyNativeImage probes, reads and classifies ent's bytes. When
// the image is natively previewable the result carries the full bytes and
// oriented dimensions.
func (a *App) readAndClassifyNativeImage(ctx context.Context, ent provider.Entry) nativeImageLoadResult {
	p, ok := a.eng.Registry.Get(ent.HostID)
	if !ok || p == nil {
		return nativeImageLoadResult{status: nativeImageReadFailed}
	}
	if err := ctx.Err(); err != nil {
		return nativeImageLoadResult{status: nativeImageLoading, cancelled: true}
	}
	if ent.Size > nativeImageReadCap {
		return nativeImageLoadResult{status: nativeImageTooLarge}
	}
	if ent.Size > nativeImageProbeBytes {
		probe, err := readNativeImageProbe(ctx, p, ent.Path)
		if err != nil {
			if ctx.Err() != nil {
				return nativeImageLoadResult{status: nativeImageLoading, cancelled: true}
			}
			return nativeImageLoadResult{status: nativeImageReadFailed}
		}
		if len(probe) > 0 {
			if res, decided := earlyNativeImageDecision(probe, ent.Ext); decided {
				return res
			}
		}
	}
	data, err := readNativeImageFull(ctx, p, ent.Path, ent.Size)
	if errors.Is(err, errNativeImageTooLarge) {
		return nativeImageLoadResult{status: nativeImageTooLarge}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nativeImageLoadResult{status: nativeImageLoading, cancelled: true}
		}
		return nativeImageLoadResult{status: nativeImageReadFailed}
	}
	info := imageedit.Inspect(data)
	status, label, animated := classifyNativeImage(info, ent.Ext)
	res := nativeImageLoadResult{
		status:   status,
		label:    label,
		animated: animated,
		format:   info.Format,
		width:    info.Width,
		height:   info.Height,
	}
	if status == nativeImageReady {
		res.data = data
	}
	return res
}

// decodeNativeImageBitmap decodes data into a bitmap whose longest side is at
// most target pixels, upright per EXIF orientation. full reports that the
// bitmap already holds the original resolution.
func decodeNativeImageBitmap(ctx context.Context, data []byte, width, height, target int) (bm *ui.Bitmap, side int, full bool, err error) {
	if err = ctx.Err(); err != nil {
		return nil, 0, false, err
	}
	origMax := max(width, height)
	if origMax <= 0 {
		return nil, 0, false, imageedit.ErrInvalidImage
	}
	if target <= 0 || target > origMax {
		target = origMax
	}
	if target < origMax {
		if fast, ok := decodeNativeImageDownscaled(data, target); ok && fast != nil {
			w, h := fast.Size()
			side = max(w, h)
			return fast, side, side >= origMax, nil
		}
	}
	doc, err := imageedit.Decode(data)
	if err != nil {
		return nil, 0, false, err
	}
	if err = ctx.Err(); err != nil {
		return nil, 0, false, err
	}
	img := doc.Base
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w > target || h > target {
		scale := math.Min(float64(target)/float64(w), float64(target)/float64(h))
		nw := max(1, int(math.Round(float64(w)*scale)))
		nh := max(1, int(math.Round(float64(h)*scale)))
		resized, rerr := imageedit.Resize(img, nw, nh)
		if rerr != nil {
			return nil, 0, false, rerr
		}
		img = resized
		w, h = nw, nh
	}
	bm = ui.NewBitmap(img)
	side = max(w, h)
	return bm, side, side >= origMax, nil
}

// buildNativeImageFit decodes the fit-stage bitmap for a ready inspection and
// stores it in cache. Called from the decode worker.
func (a *App) buildNativeImageFit(ctx context.Context, ent provider.Entry, res nativeImageLoadResult, cache *nativeImageCache, viewW, viewH, dpr float32) nativeImageLoadResult {
	target := nativeImageStageTarget(viewW, viewH, dpr, res.width, res.height)
	bm, side, full, err := decodeNativeImageBitmap(ctx, res.data, res.width, res.height, target)
	if err != nil {
		if ctx.Err() != nil {
			res.status = nativeImageLoading
			res.cancelled = true
			res.data = nil
			return res
		}
		return nativeImageLoadResult{status: nativeImageDecodeFailed, format: res.format, width: res.width, height: res.height}
	}
	res.fitBitmap = bm
	res.fitMaxSide = side
	res.full = full
	cache.put(&nativeImageCacheValue{
		key:     nativeImageCacheKeyFor(ent, "fit"),
		bitmap:  bm,
		maxSide: side,
		width:   res.width,
		height:  res.height,
		format:  res.format,
		full:    full,
		bytes:   bitmapByteSize(bm),
	})
	return res
}

// decodeNativeImageHigh decodes the highest-resolution bitmap inside the
// safe budget, reading the source bytes again when the fit-stage load came
// from the cache. All inputs are values copied before the worker starts.
func (a *App) decodeNativeImageHigh(ctx context.Context, data []byte, hostID provider.HostID, path string, ent provider.Entry, width, height, target int) (*ui.Bitmap, int, bool, error) {
	if len(data) == 0 {
		p, ok := a.eng.Registry.Get(hostID)
		if !ok || p == nil {
			return nil, 0, false, errors.New("provider unavailable")
		}
		var err error
		data, err = readNativeImageFull(ctx, p, path, ent.Size)
		if err != nil {
			return nil, 0, false, err
		}
	}
	return decodeNativeImageBitmap(ctx, data, width, height, target)
}
