package pdfnative

import (
	"container/list"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultRangeBlockSize   = 256 << 10
	defaultRangeCacheBytes  = 32 << 20
	rangeFetchTimeout       = 30 * time.Second
	rangePrefetchWorkers    = 4
	rangeMaxPrefetchJobSize = 2 << 20
	rangeMaxPrefetchBlocks  = 8
)

// rangeReader is an io.ReadSeeker over an HTTP Range URL. It caches fixed-size
// blocks in a bounded LRU cache so PDFium's many small reads do not turn into
// many small HTTP requests, while evicted blocks are transparently re-fetched.
//
// PDFium callbacks (IsDataAvailableCallback / AddSegmentCallback) run inside a
// go-pdfium wasm call. AddSegment hints are turned into asynchronous prefetch
// jobs served by a small worker pool; IsAvailable serves cached data or
// fetches the requested blocks on demand so PDFium never mistakes a streamed
// document for a damaged one.
type rangeReader struct {
	url       string
	total     int64
	blockSize int64
	client    *http.Client

	ctx    context.Context
	cancel context.CancelFunc

	maxCacheBytes int64

	mu         sync.Mutex
	blocks     map[int64]*rangeBlock
	lru        *list.List
	cacheBytes int64
	inflight   map[int64]bool
	queue      []prefetchJob
	notify     chan struct{}
	wake       chan struct{}
	closed     bool

	opCtx    context.Context
	opGen    uint64
	opErr    error
	lastErr  error
	progress uint64

	wg sync.WaitGroup

	pos          atomic.Int64
	bytesFetched atomic.Int64
	requestCount atomic.Int64
}

type rangeBlock struct {
	idx  int64
	data []byte
	elem *list.Element
}

type prefetchJob struct {
	startBlock int64
	endBlock   int64
	ctx        context.Context
	gen        uint64
}

func newRangeReader(client *http.Client, parent context.Context, url string, total int64, blockSize int) *rangeReader {
	if client == nil {
		client = http.DefaultClient
	}
	if parent == nil {
		parent = context.Background()
	}
	bs := int64(blockSize)
	if bs <= 0 {
		bs = defaultRangeBlockSize
	}
	maxCache := int64(defaultRangeCacheBytes)
	if minCache := bs * 8; maxCache < minCache {
		maxCache = minCache
	}

	ctx, cancel := context.WithCancel(parent)
	r := &rangeReader{
		url:           url,
		total:         total,
		blockSize:     bs,
		client:        client,
		ctx:           ctx,
		cancel:        cancel,
		maxCacheBytes: maxCache,
		blocks:        make(map[int64]*rangeBlock),
		lru:           list.New(),
		inflight:      make(map[int64]bool),
		notify:        make(chan struct{}),
		wake:          make(chan struct{}, 1),
	}
	for i := 0; i < rangePrefetchWorkers; i++ {
		r.wg.Add(1)
		go r.prefetchLoop()
	}
	return r
}

func clampRange(offset, size uint64, total int64) (int64, int64) {
	if total <= 0 || size == 0 {
		return 0, 0
	}
	if offset >= uint64(total) {
		return total, 0
	}
	start := int64(offset)
	remaining := total - start
	if size > uint64(total) || size > uint64(remaining) {
		return start, remaining
	}
	return start, int64(size)
}

func (r *rangeReader) signalLocked() {
	close(r.notify)
	r.notify = make(chan struct{})
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// beginOp records the context of the operation currently calling into
// PDFium. The context is used for synchronous reads and captured by prefetch
// jobs started during the call. It also starts a new error generation so a
// late prefetch failure from an older operation cannot fail a newer one.
func (r *rangeReader) beginOp(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	r.mu.Lock()
	r.opGen++
	r.opCtx = ctx
	r.opErr = nil
	r.lastErr = nil
	r.mu.Unlock()
}

func (r *rangeReader) endOp() {
	r.mu.Lock()
	r.opCtx = nil
	r.mu.Unlock()
}

func (r *rangeReader) opError() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.opErr
}

func (r *rangeReader) lastError() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastErr
}

func (r *rangeReader) progressCount() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.progress
}

// Cancel aborts all in-flight network requests and unblocks readers without
// waiting for prefetch goroutines to exit. Document.Close calls it before
// acquiring the PDFium worker so an in-flight read cannot hold the lock.
func (r *rangeReader) Cancel() {
	r.mu.Lock()
	r.cancel()
	r.signalLocked()
	r.mu.Unlock()
}

// Close cancels outstanding work and waits for the prefetch workers to exit.
func (r *rangeReader) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.cancel()
	r.queue = nil
	r.inflight = make(map[int64]bool)
	r.signalLocked()
	r.mu.Unlock()
	r.wg.Wait()
	return nil
}

// IsAvailable reports whether [offset, offset+size) is available, fetching
// the missing blocks synchronously when necessary.
//
// PDFium calls this from CPDF_ReadValidator while holding its internal
// execution lock. Returning false schedules a download hint for the async
// prefetch pool, but for non-linearized PDFs FPDFAvail's document/page checks
// can fall back to "load all file" if an individual read reports unavailable
// data (for example when the page tree object is not in the already-fetched
// header/trailer blocks). Fetching the requested block synchronously keeps
// progressive loading incremental; AddSegment hints are still handled
// asynchronously by Prefetch.
func (r *rangeReader) IsAvailable(offset, size uint64) bool {
	start, length := clampRange(offset, size, r.total)
	if length <= 0 {
		return true
	}
	r.mu.Lock()
	ok := r.hasRangeLocked(start, length)
	ctx := r.opCtx
	gen := r.opGen
	r.mu.Unlock()
	if ok {
		return true
	}
	if ctx == nil {
		ctx = r.ctx
	}
	first := start / r.blockSize
	last := (start + length - 1) / r.blockSize
	for b := first; b <= last; b++ {
		if _, err := r.getBlockData(ctx, b); err != nil {
			r.mu.Lock()
			if gen == r.opGen && r.opErr == nil {
				r.opErr = err
			}
			r.mu.Unlock()
			return false
		}
	}
	r.mu.Lock()
	ok = r.hasRangeLocked(start, length)
	r.mu.Unlock()
	if !ok {
		// The requested range is larger than the cache budget; let the async
		// path try instead of blocking a single callback indefinitely.
		r.Prefetch(offset, size)
	}
	return ok
}

func (r *rangeReader) hasRangeLocked(start, length int64) bool {
	if length <= 0 {
		return true
	}
	if start < 0 || start >= r.total {
		return false
	}
	end := start + length
	if end < start || end > r.total {
		end = r.total
	}
	first := start / r.blockSize
	last := (end - 1) / r.blockSize
	for b := first; b <= last; b++ {
		blk, ok := r.blocks[b]
		if !ok {
			return false
		}
		// The last block may be shorter, but every block that exists in the
		// cache covers its full expected byte range.
		blockStart := b * r.blockSize
		want := r.blockSize
		if blockStart+want > r.total {
			want = r.total - blockStart
		}
		if int64(len(blk.data)) != want {
			return false
		}
	}
	return true
}

// Prefetch schedules asynchronous downloads for the blocks covering
// [offset, offset+size). Overlapping or already-cached ranges are skipped and
// never block the calling PDFium callback.
func (r *rangeReader) Prefetch(offset, size uint64) {
	start, length := clampRange(offset, size, r.total)
	if length <= 0 {
		return
	}
	end := start + length
	first := start / r.blockSize
	last := (end - 1) / r.blockSize

	maxJobBlocks := int64(rangeMaxPrefetchJobSize) / r.blockSize
	if maxJobBlocks < 1 {
		maxJobBlocks = 1
	}
	if maxJobBlocks > rangeMaxPrefetchBlocks {
		maxJobBlocks = rangeMaxPrefetchBlocks
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	baseCtx := r.opCtx
	if baseCtx == nil {
		baseCtx = r.ctx
	}
	gen := r.opGen
	queued := false
	b := first
	for b <= last {
		if _, ok := r.blocks[b]; ok {
			b++
			continue
		}
		if r.inflight[b] {
			b++
			continue
		}
		runStart := b
		for b <= last && b-runStart < maxJobBlocks {
			if _, ok := r.blocks[b]; ok {
				break
			}
			if r.inflight[b] {
				break
			}
			b++
		}
		runEnd := b - 1
		if runEnd < runStart {
			b = runStart + 1
			continue
		}
		for i := runStart; i <= runEnd; i++ {
			r.inflight[i] = true
		}
		r.queue = append(r.queue, prefetchJob{
			startBlock: runStart,
			endBlock:   runEnd,
			ctx:        baseCtx,
			gen:        gen,
		})
		queued = true
	}
	if queued {
		r.signalLocked()
	}
}

// waitPrefetch waits until all outstanding prefetch blocks have finished, the
// operation context is canceled, the reader is closed, or a prefetch failed.
func (r *rangeReader) waitPrefetch(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		r.mu.Lock()
		if r.opErr != nil {
			err := r.opErr
			r.mu.Unlock()
			return err
		}
		if len(r.inflight) == 0 {
			r.mu.Unlock()
			return nil
		}
		if r.closed {
			r.mu.Unlock()
			return r.ctx.Err()
		}
		ch := r.notify
		r.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		case <-r.ctx.Done():
			return r.ctx.Err()
		}
	}
}

func (r *rangeReader) prefetchLoop() {
	defer r.wg.Done()
	for {
		r.mu.Lock()
		if r.closed || r.ctx.Err() != nil {
			r.mu.Unlock()
			return
		}
		if len(r.queue) == 0 {
			r.mu.Unlock()
			select {
			case <-r.wake:
				continue
			case <-r.ctx.Done():
				return
			}
		}
		job := r.queue[0]
		r.queue = r.queue[1:]
		r.mu.Unlock()
		r.runPrefetchJob(job)
	}
}

func (r *rangeReader) runPrefetchJob(job prefetchJob) {
	start := job.startBlock * r.blockSize
	end := (job.endBlock + 1) * r.blockSize
	if end > r.total {
		end = r.total
	}
	data, err := r.fetchRange(job.ctx, start, end-start)

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if err != nil {
		if job.gen == r.opGen {
			if r.opErr == nil {
				r.opErr = err
			}
			r.lastErr = err
		}
	} else {
		for b := job.startBlock; b <= job.endBlock; b++ {
			off := (b - job.startBlock) * r.blockSize
			if off >= int64(len(data)) {
				break
			}
			n := r.blockSize
			if off+n > int64(len(data)) {
				n = int64(len(data)) - off
			}
			blockData := make([]byte, n)
			copy(blockData, data[off:off+n])
			r.insertBlockLocked(b, blockData)
		}
		r.progress++
	}
	for b := job.startBlock; b <= job.endBlock; b++ {
		delete(r.inflight, b)
	}
	r.signalLocked()
	r.mu.Unlock()
}

func (r *rangeReader) insertBlockLocked(idx int64, data []byte) {
	if old, ok := r.blocks[idx]; ok {
		r.lru.Remove(old.elem)
		r.cacheBytes -= int64(len(old.data))
		delete(r.blocks, idx)
	}
	blk := &rangeBlock{idx: idx, data: data}
	blk.elem = r.lru.PushFront(blk)
	r.blocks[idx] = blk
	r.cacheBytes += int64(len(data))
	for r.cacheBytes > r.maxCacheBytes && r.lru.Len() > 0 {
		back := r.lru.Back()
		ev := back.Value.(*rangeBlock)
		r.lru.Remove(back)
		delete(r.blocks, ev.idx)
		r.cacheBytes -= int64(len(ev.data))
	}
	r.progress++
}

func (r *rangeReader) getBlockData(ctx context.Context, idx int64) ([]byte, error) {
	if ctx == nil {
		ctx = r.ctx
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return nil, errDocumentClosed
		}
		if blk, ok := r.blocks[idx]; ok {
			r.lru.MoveToFront(blk.elem)
			data := blk.data
			r.mu.Unlock()
			return data, nil
		}
		if r.inflight[idx] {
			ch := r.notify
			r.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-r.ctx.Done():
				return nil, r.ctx.Err()
			}
		}
		r.inflight[idx] = true
		r.mu.Unlock()

		start := idx * r.blockSize
		end := start + r.blockSize
		if end > r.total {
			end = r.total
		}
		data, err := r.fetchRange(ctx, start, end-start)

		r.mu.Lock()
		delete(r.inflight, idx)
		if err != nil {
			r.lastErr = err
			if r.opErr == nil {
				r.opErr = err
			}
		} else if !r.closed {
			r.insertBlockLocked(idx, data)
		}
		r.signalLocked()
		r.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
}

// Seek implements io.Seeker.
func (r *rangeReader) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
		base = 0
	case io.SeekCurrent:
		base = r.pos.Load()
	case io.SeekEnd:
		base = r.total
	default:
		return 0, errors.New("pdfnative: invalid seek whence")
	}
	pos := base + offset
	if pos < 0 {
		return 0, errors.New("pdfnative: negative seek position")
	}
	r.pos.Store(pos)
	return pos, nil
}

// Read implements io.Reader.
func (r *rangeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	pos := r.pos.Load()
	if pos < 0 {
		return 0, errors.New("pdfnative: invalid read position")
	}
	if pos >= r.total {
		return 0, io.EOF
	}
	r.mu.Lock()
	ctx := r.opCtx
	r.mu.Unlock()
	if ctx == nil {
		ctx = r.ctx
	}
	totalRead := 0
	for len(p) > 0 && pos < r.total {
		if err := ctx.Err(); err != nil {
			r.pos.Store(pos)
			if totalRead > 0 {
				return totalRead, nil
			}
			return 0, err
		}
		idx := pos / r.blockSize
		off := pos - idx*r.blockSize
		data, err := r.getBlockData(ctx, idx)
		if err != nil {
			r.pos.Store(pos)
			if totalRead > 0 {
				return totalRead, nil
			}
			return 0, err
		}
		if off >= int64(len(data)) {
			r.pos.Store(pos)
			if totalRead > 0 {
				return totalRead, nil
			}
			return 0, io.ErrUnexpectedEOF
		}
		n := copy(p, data[off:])
		if n == 0 {
			break
		}
		p = p[n:]
		pos += int64(n)
		totalRead += n
	}
	r.pos.Store(pos)
	if totalRead == 0 {
		return 0, io.EOF
	}
	return totalRead, nil
}

func (r *rangeReader) fetchRange(ctx context.Context, start, length int64) ([]byte, error) {
	if length <= 0 {
		return nil, nil
	}
	if start < 0 || start >= r.total {
		return nil, fmt.Errorf("pdfnative: range start %d outside file of size %d", start, r.total)
	}
	end := start + length
	if end > r.total {
		length = r.total - start
		end = r.total
	}
	if ctx == nil {
		ctx = r.ctx
	}
	fetchCtx, cancel := context.WithTimeout(ctx, rangeFetchTimeout)
	defer cancel()
	// Closing the reader (document close) must abort requests even when the
	// operation context itself is still alive.
	stop := context.AfterFunc(r.ctx, cancel)
	defer stop()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, fmt.Errorf("pdfnative: build range request: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, start+length-1))
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pdfnative: range request bytes=%d-%d: %w", start, start+length-1, err)
	}
	defer resp.Body.Close()
	r.requestCount.Add(1)

	switch resp.StatusCode {
	case http.StatusPartialContent:
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			if err := validateContentRange(cr, start, start+length-1, r.total); err != nil {
				return nil, err
			}
		}
	case http.StatusOK:
		// Only accept a non-range response when we asked for the entire file.
		if start != 0 || length != r.total {
			return nil, fmt.Errorf("pdfnative: server ignored Range request (status 200 for bytes=%d-%d)", start, start+length-1)
		}
	default:
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		msg := strings.TrimSpace(string(snippet))
		if msg != "" {
			return nil, fmt.Errorf("pdfnative: range request bytes=%d-%d failed: HTTP %s: %s", start, start+length-1, resp.Status, msg)
		}
		return nil, fmt.Errorf("pdfnative: range request bytes=%d-%d failed: HTTP %s", start, start+length-1, resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, length+1))
	if err != nil {
		return nil, fmt.Errorf("pdfnative: read range response bytes=%d-%d: %w", start, start+length-1, err)
	}
	if int64(len(data)) != length {
		return nil, fmt.Errorf("pdfnative: short range response bytes=%d-%d: got %d of %d bytes", start, start+length-1, len(data), length)
	}
	r.bytesFetched.Add(int64(len(data)))
	return data, nil
}

func validateContentRange(header string, wantStart, wantEnd, wantTotal int64) error {
	// Expected form: "bytes <start>-<end>/<total>" where total may be "*".
	h := strings.TrimSpace(header)
	if !strings.HasPrefix(h, "bytes ") {
		return fmt.Errorf("pdfnative: unexpected Content-Range %q", header)
	}
	h = strings.TrimSpace(strings.TrimPrefix(h, "bytes "))
	rangePart, totalPart, ok := strings.Cut(h, "/")
	if !ok {
		return fmt.Errorf("pdfnative: unexpected Content-Range %q", header)
	}
	startStr, endStr, ok := strings.Cut(rangePart, "-")
	if !ok {
		return fmt.Errorf("pdfnative: unexpected Content-Range %q", header)
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("pdfnative: unexpected Content-Range %q", header)
	}
	if start != wantStart || end != wantEnd {
		return fmt.Errorf("pdfnative: Content-Range %q does not match requested bytes %d-%d", header, wantStart, wantEnd)
	}
	totalPart = strings.TrimSpace(totalPart)
	if totalPart != "*" {
		total, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil {
			return fmt.Errorf("pdfnative: unexpected Content-Range %q", header)
		}
		if total != wantTotal {
			return fmt.Errorf("pdfnative: server reported size %d, expected %d", total, wantTotal)
		}
	}
	return nil
}

func (r *rangeReader) bytesFetchedCount() int64 { return r.bytesFetched.Load() }
func (r *rangeReader) requestCountValue() int64 { return r.requestCount.Load() }
