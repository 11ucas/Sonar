package mainwin

import (
	"bytes"
	"container/list"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// ImageAsset holds a decoded scaled GPU bitmap alongside original image dimensions and format.
type ImageAsset struct {
	Bitmap     *ui.Bitmap
	OrigWidth  int
	OrigHeight int
	Format     string // e.g. "JPEG", "PNG", "WebP", "GIF"
	Err        error
}

type thumbKind uint8

const (
	thumbKindImage thumbKind = iota
	thumbKindFileIcon
	thumbKindVideo
)

type thumbKey struct {
	kind    thumbKind
	path    string
	modNs   int64
	maxSide int
}

type thumbLRUItem struct {
	key   thumbKey
	asset *ImageAsset
}

type decodeJob struct {
	key thumbKey
}

// FileIconLoader loads a native OS application/file icon as PNG bytes at size×size pixels.
type FileIconLoader func(path string, size int) ([]byte, error)

// VideoThumbLoader extracts a video's first-frame thumbnail as PNG/JPEG bytes sized to maxSide.
type VideoThumbLoader func(path string, maxSide int) ([]byte, error)

// ThumbCache is a bounded, thread-safe async LRU cache for native MyGo image thumbnails,
// video thumbnails, previews, and native file icons.
type ThumbCache struct {
	mu          sync.Mutex
	capacity    int
	items       map[thumbKey]*list.Element
	order       *list.List
	inflight    map[thumbKey]bool
	jobs        chan decodeJob
	onReady     func()
	iconLoader  FileIconLoader
	videoLoader VideoThumbLoader
}

func NewThumbCache(capacity int, onReady func()) *ThumbCache {
	if capacity <= 0 {
		capacity = 200
	}
	tc := &ThumbCache{
		capacity:    capacity,
		items:       make(map[thumbKey]*list.Element, capacity),
		order:       list.New(),
		inflight:    make(map[thumbKey]bool),
		jobs:        make(chan decodeJob, 256),
		onReady:     onReady,
		videoLoader: defaultVideoThumbLoader(),
	}
	for range 4 {
		go tc.worker()
	}
	return tc
}

func (tc *ThumbCache) SetOnReady(fn func()) {
	tc.mu.Lock()
	tc.onReady = fn
	tc.mu.Unlock()
}

func (tc *ThumbCache) SetFileIconLoader(fn FileIconLoader) {
	tc.mu.Lock()
	tc.iconLoader = fn
	tc.mu.Unlock()
}

func (tc *ThumbCache) SetVideoThumbLoader(fn VideoThumbLoader) {
	tc.mu.Lock()
	tc.videoLoader = fn
	tc.mu.Unlock()
}

// IsRasterImageExt reports whether ext can be decoded natively into a GPU Bitmap.
func IsRasterImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

// Get returns a cached ImageAsset if ready; if not cached:
// - when syncLoad is true (e.g. headless snapshot rendering), decodes immediately;
// - otherwise schedules async background decoding and returns nil for this frame.
func (tc *ThumbCache) Get(path string, modNs int64, maxSide int, syncLoad bool) *ImageAsset {
	key := thumbKey{kind: thumbKindImage, path: path, modNs: modNs, maxSide: maxSide}
	return tc.getByKey(key, syncLoad)
}

// GetFileIcon returns a cached native OS icon for a local file or directory at size×size pixels.
// Returns nil while loading asynchronously or when no FileIconLoader is configured.
func (tc *ThumbCache) GetFileIcon(path string, modNs int64, size int, syncLoad bool) *ImageAsset {
	if path == "" || size <= 0 {
		return nil
	}
	tc.mu.Lock()
	hasLoader := tc.iconLoader != nil
	tc.mu.Unlock()
	if !hasLoader {
		return nil
	}
	key := thumbKey{kind: thumbKindFileIcon, path: path, modNs: modNs, maxSide: size}
	return tc.getByKey(key, syncLoad)
}

// GetVideoThumb returns a cached video first-frame thumbnail at maxSide pixels.
// Returns nil while loading asynchronously or when no VideoThumbLoader is configured.
func (tc *ThumbCache) GetVideoThumb(path string, modNs int64, maxSide int, syncLoad bool) *ImageAsset {
	if path == "" || maxSide <= 0 {
		return nil
	}
	tc.mu.Lock()
	hasLoader := tc.videoLoader != nil
	tc.mu.Unlock()
	if !hasLoader {
		return nil
	}
	key := thumbKey{kind: thumbKindVideo, path: path, modNs: modNs, maxSide: maxSide}
	return tc.getByKey(key, syncLoad)
}

func (tc *ThumbCache) getByKey(key thumbKey, syncLoad bool) *ImageAsset {
	tc.mu.Lock()
	if el, ok := tc.items[key]; ok {
		tc.order.MoveToFront(el)
		asset := el.Value.(*thumbLRUItem).asset
		tc.mu.Unlock()
		return asset
	}
	iconLoader := tc.iconLoader
	videoLoader := tc.videoLoader
	if syncLoad {
		tc.mu.Unlock()
		asset := decodeThumbJob(key, iconLoader, videoLoader)
		tc.put(key, asset)
		return asset
	}
	if !tc.inflight[key] {
		tc.inflight[key] = true
		select {
		case tc.jobs <- decodeJob{key: key}:
		default:
			delete(tc.inflight, key)
		}
	}
	tc.mu.Unlock()
	return nil
}

func (tc *ThumbCache) put(key thumbKey, asset *ImageAsset) {
	tc.mu.Lock()
	delete(tc.inflight, key)
	if el, ok := tc.items[key]; ok {
		el.Value.(*thumbLRUItem).asset = asset
		tc.order.MoveToFront(el)
	} else {
		el := tc.order.PushFront(&thumbLRUItem{key: key, asset: asset})
		tc.items[key] = el
		if tc.order.Len() > tc.capacity {
			back := tc.order.Back()
			if back != nil {
				old := tc.order.Remove(back).(*thumbLRUItem)
				delete(tc.items, old.key)
				if old.asset != nil && old.asset.Bitmap != nil {
					old.asset.Bitmap.ReleasePixels()
				}
			}
		}
	}
	cb := tc.onReady
	tc.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (tc *ThumbCache) worker() {
	for jb := range tc.jobs {
		tc.mu.Lock()
		iconLoader := tc.iconLoader
		videoLoader := tc.videoLoader
		tc.mu.Unlock()
		asset := decodeThumbJob(jb.key, iconLoader, videoLoader)
		tc.put(jb.key, asset)
	}
}

func decodeThumbJob(key thumbKey, iconLoader FileIconLoader, videoLoader VideoThumbLoader) *ImageAsset {
	switch key.kind {
	case thumbKindFileIcon:
		return decodeFileIcon(iconLoader, key.path, key.maxSide)
	case thumbKindVideo:
		return decodeVideoThumb(videoLoader, key.path, key.maxSide)
	default:
		return decodeImageFile(key.path, key.maxSide)
	}
}

func decodeVideoThumb(loader VideoThumbLoader, path string, maxSide int) *ImageAsset {
	if loader == nil {
		return &ImageAsset{Err: fmt.Errorf("video thumbnail loader unavailable")}
	}
	data, err := loader(path, maxSide)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	if len(data) == 0 {
		return &ImageAsset{Err: fmt.Errorf("empty video thumbnail data")}
	}
	bmp, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	origW, origH := bmp.Size()
	return &ImageAsset{
		Bitmap:     bmp,
		OrigWidth:  origW,
		OrigHeight: origH,
		Format:     "VIDEO",
	}
}

func decodeFileIcon(loader FileIconLoader, path string, size int) *ImageAsset {
	if loader == nil {
		return &ImageAsset{Err: fmt.Errorf("file icon loader unavailable")}
	}
	data, err := loader(path, size)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	if len(data) == 0 {
		return &ImageAsset{Err: fmt.Errorf("empty file icon data")}
	}
	bmp, err := ui.DecodeBitmapScaled(data, size)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	origW, origH := bmp.Size()
	return &ImageAsset{
		Bitmap:     bmp,
		OrigWidth:  origW,
		OrigHeight: origH,
		Format:     "PNG",
	}
}

func decodeImageFile(path string, maxSide int) *ImageAsset {
	info, err := os.Stat(path)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	// Safety cap: avoid reading giant raw files (> 40MB) into RAM for thumbnails.
	if info.Size() <= 0 || info.Size() > 40*1024*1024 {
		return &ImageAsset{Err: fmt.Errorf("image exceeds thumbnail size limit")}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return &ImageAsset{Err: err}
	}

	var origW, origH int
	var format string
	if cfg, fm, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		origW = cfg.Width
		origH = cfg.Height
		format = strings.ToUpper(fm)
	}

	bmp, err := ui.DecodeBitmapScaled(data, maxSide)
	if err != nil {
		return &ImageAsset{OrigWidth: origW, OrigHeight: origH, Format: format, Err: err}
	}
	if origW == 0 || origH == 0 {
		origW, origH = bmp.Size()
	}
	return &ImageAsset{
		Bitmap:     bmp,
		OrigWidth:  origW,
		OrigHeight: origH,
		Format:     format,
	}
}
