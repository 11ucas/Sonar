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

type thumbKey struct {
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

// ThumbCache is a bounded, thread-safe async LRU cache for native MyGo image thumbnails and previews.
type ThumbCache struct {
	mu       sync.Mutex
	capacity int
	items    map[thumbKey]*list.Element
	order    *list.List
	inflight map[thumbKey]bool
	jobs     chan decodeJob
	onReady  func()
}

func NewThumbCache(capacity int, onReady func()) *ThumbCache {
	if capacity <= 0 {
		capacity = 200
	}
	tc := &ThumbCache{
		capacity: capacity,
		items:    make(map[thumbKey]*list.Element, capacity),
		order:    list.New(),
		inflight: make(map[thumbKey]bool),
		jobs:     make(chan decodeJob, 128),
		onReady:  onReady,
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
	key := thumbKey{path: path, modNs: modNs, maxSide: maxSide}

	tc.mu.Lock()
	if el, ok := tc.items[key]; ok {
		tc.order.MoveToFront(el)
		asset := el.Value.(*thumbLRUItem).asset
		tc.mu.Unlock()
		return asset
	}
	if syncLoad {
		tc.mu.Unlock()
		asset := decodeImageFile(path, maxSide)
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
		asset := decodeImageFile(jb.key.path, jb.key.maxSide)
		tc.put(jb.key, asset)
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
