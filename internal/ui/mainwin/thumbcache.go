package mainwin

import (
	"container/list"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"strings"
	"sync"

	"github.com/11ucas/sonar/internal/provider"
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
	thumbKindRemoteFileIcon
	thumbKindVideo
)

type thumbKey struct {
	kind    thumbKind
	hostID  provider.HostID
	path    string
	modNs   int64
	maxSide int
}

const (
	defaultThumbCacheCapacity = 360
	defaultThumbCacheMaxBytes = int64(48 << 20)
	thumbCacheWorkers         = 2
	thumbEntryOverheadBytes   = int64(256)
)

type thumbLRUItem struct {
	key   thumbKey
	asset *ImageAsset
	bytes int64
}

type decodeJob struct {
	key thumbKey
}

// FileIconLoader loads a native OS application/file icon as PNG bytes at size×size pixels.
type FileIconLoader func(path string, size int) ([]byte, error)

// RemoteFileIconLoader loads a native OS application/file icon from a remote host as PNG bytes.
type RemoteFileIconLoader func(hostID provider.HostID, path string, size int) ([]byte, error)

// VideoThumbLoader extracts a video's first-frame thumbnail as PNG/JPEG bytes sized to maxSide.
type VideoThumbLoader func(path string, maxSide int) ([]byte, error)

// ThumbCache is a bounded, thread-safe async LRU cache for native MyGo image thumbnails,
// video thumbnails, previews, and native file icons.
type ThumbCache struct {
	mu               sync.Mutex
	capacity         int
	maxBytes         int64
	usedBytes        int64
	closed           bool
	items            map[thumbKey]*list.Element
	order            *list.List
	inflight         map[thumbKey]bool
	jobs             chan decodeJob
	stopCh           chan struct{}
	onReady          func()
	iconLoader       FileIconLoader
	remoteIconLoader RemoteFileIconLoader
	videoLoader      VideoThumbLoader
}

func NewThumbCache(capacity int, onReady func()) *ThumbCache {
	return newThumbCache(capacity, defaultThumbCacheMaxBytes, thumbCacheWorkers, onReady)
}

func newThumbCache(capacity int, maxBytes int64, workers int, onReady func()) *ThumbCache {
	if capacity <= 0 {
		capacity = defaultThumbCacheCapacity
	}
	if maxBytes <= 0 {
		maxBytes = defaultThumbCacheMaxBytes
	}
	if workers <= 0 {
		workers = 1
	}
	tc := &ThumbCache{
		capacity:    capacity,
		maxBytes:    maxBytes,
		items:       make(map[thumbKey]*list.Element, capacity),
		order:       list.New(),
		inflight:    make(map[thumbKey]bool),
		jobs:        make(chan decodeJob, 256),
		stopCh:      make(chan struct{}),
		onReady:     onReady,
		videoLoader: defaultVideoThumbLoader(),
	}
	for range workers {
		go tc.worker()
	}
	return tc
}

// Close stops decode workers and releases all cached CPU pixels. It is safe to
// call more than once.
func (tc *ThumbCache) Close() {
	if tc == nil {
		return
	}
	tc.mu.Lock()
	if tc.closed {
		tc.mu.Unlock()
		return
	}
	tc.closed = true
	var assets []*ImageAsset
	for el := tc.order.Front(); el != nil; el = el.Next() {
		if item := el.Value.(*thumbLRUItem); item != nil && item.asset != nil {
			assets = append(assets, item.asset)
		}
	}
	tc.items = make(map[thumbKey]*list.Element)
	tc.order = list.New()
	tc.inflight = make(map[thumbKey]bool)
	tc.usedBytes = 0
	tc.onReady = nil
	tc.mu.Unlock()
	close(tc.stopCh)
	for _, asset := range assets {
		releaseThumbAsset(asset)
	}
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

func (tc *ThumbCache) SetRemoteFileIconLoader(fn RemoteFileIconLoader) {
	tc.mu.Lock()
	tc.remoteIconLoader = fn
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

// GetRemoteFileIcon returns a cached native OS icon fetched from a remote host.
// Returns nil while loading asynchronously or when no RemoteFileIconLoader is configured.
func (tc *ThumbCache) GetRemoteFileIcon(hostID provider.HostID, path string, modNs int64, size int, syncLoad bool) *ImageAsset {
	if hostID == "" || path == "" || size <= 0 {
		return nil
	}
	tc.mu.Lock()
	hasLoader := tc.remoteIconLoader != nil
	tc.mu.Unlock()
	if !hasLoader {
		return nil
	}
	key := thumbKey{kind: thumbKindRemoteFileIcon, hostID: hostID, path: path, modNs: modNs, maxSide: size}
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
	if tc == nil {
		return nil
	}
	tc.mu.Lock()
	if tc.closed {
		tc.mu.Unlock()
		return nil
	}
	if el, ok := tc.items[key]; ok {
		tc.order.MoveToFront(el)
		asset := el.Value.(*thumbLRUItem).asset
		tc.mu.Unlock()
		return asset
	}
	iconLoader := tc.iconLoader
	remoteIconLoader := tc.remoteIconLoader
	videoLoader := tc.videoLoader
	if syncLoad {
		tc.mu.Unlock()
		asset := decodeThumbJob(key, iconLoader, remoteIconLoader, videoLoader)
		tc.put(key, asset)
		tc.mu.Lock()
		closed := tc.closed
		tc.mu.Unlock()
		if closed {
			return nil
		}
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

// imageAssetBytes estimates the combined CPU pixels, GPU texture, and mip
// levels held by a decoded thumbnail.
func imageAssetBytes(asset *ImageAsset) int64 {
	if asset == nil {
		return 0
	}
	if asset.Bitmap == nil {
		return thumbEntryOverheadBytes
	}
	w, h := asset.Bitmap.Size()
	if w <= 0 || h <= 0 {
		return thumbEntryOverheadBytes
	}
	const bytesPerPixel = int64(12) // RGBA + GPU texture + mip levels
	return int64(w)*int64(h)*bytesPerPixel + thumbEntryOverheadBytes
}

func releaseThumbAsset(asset *ImageAsset) {
	if asset != nil && asset.Bitmap != nil {
		asset.Bitmap.ReleasePixels()
	}
}

func (tc *ThumbCache) put(key thumbKey, asset *ImageAsset) {
	tc.mu.Lock()
	delete(tc.inflight, key)
	if tc.closed {
		tc.mu.Unlock()
		releaseThumbAsset(asset)
		return
	}
	weight := imageAssetBytes(asset)
	var replaced *ImageAsset
	var evicted []*ImageAsset
	if el, ok := tc.items[key]; ok {
		item := el.Value.(*thumbLRUItem)
		if item.asset != asset {
			replaced = item.asset
		}
		tc.usedBytes -= item.bytes
		item.asset = asset
		item.bytes = weight
		tc.usedBytes += weight
		tc.order.MoveToFront(el)
	} else {
		el := tc.order.PushFront(&thumbLRUItem{key: key, asset: asset, bytes: weight})
		tc.items[key] = el
		tc.usedBytes += weight
	}
	for tc.order.Len() > 1 && (tc.order.Len() > tc.capacity || tc.usedBytes > tc.maxBytes) {
		back := tc.order.Back()
		if back == nil {
			break
		}
		old := tc.order.Remove(back).(*thumbLRUItem)
		delete(tc.items, old.key)
		tc.usedBytes -= old.bytes
		if tc.usedBytes < 0 {
			tc.usedBytes = 0
		}
		if old.asset != nil && old.asset != asset {
			evicted = append(evicted, old.asset)
		}
	}
	cb := tc.onReady
	tc.mu.Unlock()
	if replaced != nil {
		releaseThumbAsset(replaced)
	}
	for _, old := range evicted {
		releaseThumbAsset(old)
	}
	if cb != nil {
		cb()
	}
}

func (tc *ThumbCache) worker() {
	for {
		select {
		case <-tc.stopCh:
			return
		case jb := <-tc.jobs:
			tc.mu.Lock()
			if tc.closed {
				tc.mu.Unlock()
				return
			}
			iconLoader := tc.iconLoader
			remoteIconLoader := tc.remoteIconLoader
			videoLoader := tc.videoLoader
			tc.mu.Unlock()
			asset := decodeThumbJob(jb.key, iconLoader, remoteIconLoader, videoLoader)
			tc.put(jb.key, asset)
		}
	}
}

func decodeThumbJob(key thumbKey, iconLoader FileIconLoader, remoteIconLoader RemoteFileIconLoader, videoLoader VideoThumbLoader) *ImageAsset {
	switch key.kind {
	case thumbKindFileIcon:
		return decodeFileIcon(iconLoader, key.path, key.maxSide)
	case thumbKindRemoteFileIcon:
		return decodeRemoteFileIcon(remoteIconLoader, key.hostID, key.path, key.maxSide)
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

func decodeRemoteFileIcon(loader RemoteFileIconLoader, hostID provider.HostID, path string, size int) *ImageAsset {
	if loader == nil {
		return &ImageAsset{Err: fmt.Errorf("remote file icon loader unavailable")}
	}
	data, err := loader(hostID, path, size)
	if err != nil {
		return &ImageAsset{Err: err}
	}
	if len(data) == 0 {
		return &ImageAsset{Err: fmt.Errorf("empty remote file icon data")}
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

	var origW, origH int
	var format string
	if f, err := os.Open(path); err == nil {
		if cfg, fm, err := image.DecodeConfig(f); err == nil {
			origW = cfg.Width
			origH = cfg.Height
			format = strings.ToUpper(fm)
		}
		_ = f.Close()
	}

	bmp, err := decodeThumbnailFile(path, maxSide, origW, origH)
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
