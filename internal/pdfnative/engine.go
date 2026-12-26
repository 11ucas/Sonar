package pdfnative

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfium_errors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	wazeroapi "github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// Config controls an Engine.
type Config struct {
	// FontDirs lists extra host directories containing fonts to expose to
	// PDFium. Common system font directories for the current platform are
	// always included automatically; FontDirs are added to them. This can be
	// used to point at a bundled font directory later.
	FontDirs []string

	// MaxWorkers is the number of independent PDFium WebAssembly instances.
	// Defaults to 1. Documents are assigned to a worker; operations on the
	// same worker are serialized.
	MaxWorkers int

	// RangeBlockSize is the block size in bytes used by the HTTP Range cache.
	// Defaults to 256 KiB.
	RangeBlockSize int

	// CacheDir enables wazero's persistent compilation cache for the PDFium
	// module. The first run compiles the module and writes ~21 MB; later runs
	// load it in ~150 ms with ~12x fewer allocations instead of recompiling
	// for ~2 s. Empty disables caching.
	CacheDir string
}

// DocumentSource describes where to open a PDF from. When LocalPath is
// non-empty the local file is opened directly. Otherwise StreamURL is used as
// an HTTP Range source and Size must be the total file size in bytes.
type DocumentSource struct {
	LocalPath string // when non-empty open local file directly (no network/cache)
	StreamURL string // authenticated loopback URL supporting HTTP Range, used when LocalPath empty
	Size      int64  // required for StreamURL
}

// Engine is a shared PDFium WebAssembly runtime. Create one Engine and reuse it
// across documents; close it when the application exits.
type Engine struct {
	pool           pdfium.Pool
	workers        []*worker
	next           atomic.Uint64
	stageRoot      string
	rangeBlockSize int

	httpClient       *http.Client
	transport        *http.Transport
	compilationCache wazero.CompilationCache

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	cond      *sync.Cond
	closed    bool
	active    int
	docs      map[*Document]struct{}
	closeOnce sync.Once
	closeErr  error
}

type worker struct {
	inst pdfium.Pdfium
	sem  chan struct{}
}

func (w *worker) acquire(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case w.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *worker) release() {
	<-w.sem
}

// New creates a new PDF engine with its own PDFium runtime and font staging
// tree. Without CacheDir, the first call in a process takes roughly 1-2 seconds
// to compile the embedded WebAssembly module; with a populated CacheDir later
// runs load the persisted compilation in about 150 ms.
func New(cfg Config) (e *Engine, err error) {
	defer func() {
		if r := recover(); r != nil {
			e = nil
			err = fmt.Errorf("pdfnative: panic creating engine: %v", r)
		}
	}()
	if cfg.MaxWorkers < 0 {
		return nil, errors.New("pdfnative: MaxWorkers must not be negative")
	}
	if cfg.RangeBlockSize < 0 {
		return nil, errors.New("pdfnative: RangeBlockSize must not be negative")
	}
	workers := cfg.MaxWorkers
	if workers == 0 {
		workers = 1
	}
	blockSize := cfg.RangeBlockSize
	if blockSize == 0 {
		blockSize = defaultRangeBlockSize
	}

	shareDir, cleanupFonts, err := prepareFontStage(cfg.FontDirs)
	if err != nil {
		return nil, err
	}
	stageRoot := strings.TrimSuffix(shareDir, string(os.PathSeparator)+"share")
	var compilationCache wazero.CompilationCache
	cleanupOnError := func() {
		if compilationCache != nil {
			_ = compilationCache.Close(context.Background())
			compilationCache = nil
		}
		if cleanupFonts != nil {
			cleanupFonts()
		}
	}

	// Use WithFSMount with os.DirFS rather than WithDirMount: the latter's
	// Windows directory enumeration path has proven unreliable for PDFium's
	// Linux folder-font scanner inside the Emscripten/WASI runtime.
	fsConfig := wazero.NewFSConfig().WithFSMount(os.DirFS(shareDir), "/usr/share")
	wasmModule, err := bundledPDFiumWASM()
	if err != nil {
		cleanupOnError()
		return nil, fmt.Errorf("pdfnative: load PDFium module: %w", err)
	}
	runtimeConfig := wazero.NewRuntimeConfig().WithCoreFeatures(
		wazeroapi.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if cacheDir := strings.TrimSpace(cfg.CacheDir); cacheDir != "" {
		if mkErr := os.MkdirAll(cacheDir, 0o700); mkErr == nil {
			if cache, cacheErr := wazero.NewCompilationCacheWithDir(cacheDir); cacheErr == nil {
				compilationCache = cache
				runtimeConfig = runtimeConfig.WithCompilationCache(cache)
			}
		}
	}
	pool, err := webassembly.InitWithWASM(webassembly.Config{
		WASM:          wasmModule,
		MinIdle:       workers,
		MaxIdle:       workers,
		MaxTotal:      workers,
		FSConfig:      fsConfig,
		RuntimeConfig: runtimeConfig,
		Stdout:        io.Discard,
		Stderr:        io.Discard,
	})
	if err != nil {
		cleanupOnError()
		return nil, fmt.Errorf("pdfnative: initialize PDFium runtime: %w", err)
	}

	// Wazero compaction/compilation allocates large temporary buffers. Return
	// free heap pages to the OS immediately so the cached-module path does not
	// keep hundreds of megabytes resident for the rest of the session.
	runtime.GC()
	debug.FreeOSMemory()

	instances := make([]*worker, 0, workers)
	cleanupInstances := func() {
		for _, w := range instances {
			_ = w.inst.Close()
		}
		_ = pool.Close()
		cleanupOnError()
	}
	for i := 0; i < workers; i++ {
		getCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		inst, instErr := pool.GetInstanceWithContext(getCtx)
		cancel()
		if instErr != nil {
			cleanupInstances()
			return nil, fmt.Errorf("pdfnative: get PDFium instance: %w", instErr)
		}
		instances = append(instances, &worker{inst: inst, sem: make(chan struct{}, 1)})
	}

	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.DisableCompression = true
	client := &http.Client{Transport: transport}

	ctx, cancel := context.WithCancel(context.Background())
	e = &Engine{
		pool:             pool,
		workers:          instances,
		stageRoot:        stageRoot,
		rangeBlockSize:   blockSize,
		httpClient:       client,
		transport:        transport,
		ctx:              ctx,
		cancel:           cancel,
		docs:             make(map[*Document]struct{}),
		compilationCache: compilationCache,
	}
	compilationCache = nil
	e.cond = sync.NewCond(&e.mu)
	return e, nil
}

// Close releases all documents, PDFium instances, the WebAssembly runtime and
// the temporary font staging tree. It is safe to call multiple times.
func (e *Engine) Close() (err error) {
	if e == nil {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pdfnative: panic closing engine: %v", r)
		}
	}()
	e.closeOnce.Do(func() {
		e.mu.Lock()
		e.closed = true
		e.cancel()
		for e.active > 0 {
			e.cond.Wait()
		}
		docs := make([]*Document, 0, len(e.docs))
		for d := range e.docs {
			docs = append(docs, d)
		}
		e.docs = make(map[*Document]struct{})
		e.mu.Unlock()

		var firstErr error
		for _, d := range docs {
			if derr := d.Close(); derr != nil && firstErr == nil {
				firstErr = derr
			}
		}
		for _, w := range e.workers {
			if ierr := w.inst.Close(); ierr != nil && firstErr == nil && !isAlreadyClosed(ierr) {
				firstErr = fmt.Errorf("pdfnative: close worker: %w", ierr)
			}
		}
		if e.pool != nil {
			if perr := e.pool.Close(); perr != nil && firstErr == nil && !isAlreadyClosed(perr) {
				firstErr = fmt.Errorf("pdfnative: close runtime: %w", perr)
			}
		}
		if e.compilationCache != nil {
			if cerr := e.compilationCache.Close(context.Background()); cerr != nil && firstErr == nil && !isAlreadyClosed(cerr) {
				firstErr = fmt.Errorf("pdfnative: close compilation cache: %w", cerr)
			}
			e.compilationCache = nil
		}
		if e.transport != nil {
			e.transport.CloseIdleConnections()
		}
		if e.stageRoot != "" {
			_ = os.RemoveAll(e.stageRoot)
		}
		e.closeErr = firstErr
	})
	return e.closeErr
}

func isAlreadyClosed(err error) bool {
	return err != nil && strings.Contains(err.Error(), "already closed")
}

func (e *Engine) beginOp() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errEngineClosed
	}
	e.active++
	return nil
}

func (e *Engine) endOp() {
	e.mu.Lock()
	e.active--
	if e.active == 0 {
		e.cond.Broadcast()
	}
	e.mu.Unlock()
}

func (e *Engine) registerDoc(d *Document) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errEngineClosed
	}
	e.docs[d] = struct{}{}
	return nil
}

func (e *Engine) unregisterDoc(d *Document) {
	e.mu.Lock()
	delete(e.docs, d)
	e.mu.Unlock()
}

func (e *Engine) pickWorker() *worker {
	idx := e.next.Add(1) % uint64(len(e.workers))
	return e.workers[idx]
}

func passwordError(password string) error {
	if password == "" {
		return ErrPasswordRequired
	}
	return ErrInvalidPassword
}

func pdfLastErrorDescription(code responses.FPDF_GetLastErrorError) string {
	switch code {
	case responses.FPDF_GetLastErrorErrorSuccess:
		return "success"
	case responses.FPDF_GetLastErrorErrorUnknown:
		return "unknown error"
	case responses.FPDF_GetLastErrorErrorFile:
		return "unable to read file"
	case responses.FPDF_GetLastErrorErrorFormat:
		return "incorrect format"
	case responses.FPDF_GetLastErrorErrorPassword:
		return "invalid password"
	case responses.FPDF_GetLastErrorErrorSecurity:
		return "unsupported security scheme"
	case responses.FPDF_GetLastErrorErrorInvalidLicense:
		return "invalid license"
	default:
		return fmt.Sprintf("error %d", int(code))
	}
}

// Open opens a PDF document from a local path or an HTTP Range URL. For an
// encrypted document with an empty password it returns ErrPasswordRequired;
// with a wrong non-empty password it returns ErrInvalidPassword. The supplied
// context cancels waiting for the worker, network fetches and availability
// polling.
func (e *Engine) Open(ctx context.Context, src DocumentSource, password string) (doc *Document, err error) {
	defer func() {
		if r := recover(); r != nil {
			doc = nil
			err = fmt.Errorf("pdfnative: panic opening document: %v", r)
		}
	}()
	if e == nil {
		return nil, errors.New("pdfnative: nil engine")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src.LocalPath == "" && src.StreamURL == "" {
		return nil, errors.New("pdfnative: document source has neither LocalPath nor StreamURL")
	}
	if src.LocalPath == "" && src.Size <= 0 {
		return nil, errors.New("pdfnative: stream document size must be positive")
	}
	if err := e.beginOp(); err != nil {
		return nil, err
	}
	defer e.endOp()

	w := e.pickWorker()
	if err := w.acquire(ctx); err != nil {
		return nil, err
	}
	defer w.release()

	var passwordPtr *string
	if password != "" {
		p := password
		passwordPtr = &p
	}

	d := &Document{
		engine:    e,
		worker:    w,
		pageSizes: make(map[int][2]float64),
	}
	if src.LocalPath != "" {
		if err := d.openLocalLocked(ctx, src.LocalPath, passwordPtr, password); err != nil {
			d.cleanupLocked()
			return nil, err
		}
	} else {
		if err := d.openStreamLocked(ctx, src.StreamURL, src.Size, passwordPtr, password); err != nil {
			d.cleanupLocked()
			return nil, err
		}
	}

	if err := d.fetchPageCountLocked(ctx); err != nil {
		d.cleanupLocked()
		return nil, err
	}
	if err := e.registerDoc(d); err != nil {
		d.cleanupLocked()
		return nil, err
	}
	return d, nil
}

func (d *Document) openLocalLocked(ctx context.Context, path string, passwordPtr *string, password string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("pdfnative: open local PDF: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("pdfnative: stat local PDF: %w", err)
	}
	if info.IsDir() {
		_ = f.Close()
		return errors.New("pdfnative: local PDF path is a directory")
	}
	if info.Size() <= 0 {
		_ = f.Close()
		return errors.New("pdfnative: local PDF is empty")
	}
	if err := ctx.Err(); err != nil {
		_ = f.Close()
		return err
	}
	resp, err := d.worker.inst.OpenDocument(&requests.OpenDocument{
		FileReader:     f,
		FileReaderSize: info.Size(),
		Password:       passwordPtr,
	})
	if err != nil {
		_ = f.Close()
		if errors.Is(err, pdfium_errors.ErrPassword) {
			return passwordError(password)
		}
		return fmt.Errorf("pdfnative: open local PDF: %w", err)
	}
	d.docRef = resp.Document
	d.localFile = f
	return nil
}

func (d *Document) openStreamLocked(ctx context.Context, streamURL string, size int64, passwordPtr *string, password string) error {
	reader := newRangeReader(d.engine.httpClient, d.engine.ctx, streamURL, size, d.engine.rangeBlockSize)
	d.reader = reader
	reader.beginOp(ctx)
	defer reader.endOp()

	availResp, err := d.worker.inst.FPDFAvail_Create(&requests.FPDFAvail_Create{
		Reader: reader,
		Size:   size,
		IsDataAvailableCallback: func(offset, size uint64) bool {
			return reader.IsAvailable(offset, size)
		},
		AddSegmentCallback: func(offset, size uint64) {
			reader.Prefetch(offset, size)
		},
	})
	if err != nil {
		return fmt.Errorf("pdfnative: create availability provider: %w", err)
	}
	d.avail = availResp.AvailabilityProvider

	if err := d.waitDocAvailLocked(ctx); err != nil {
		return err
	}

	getResp, err := d.worker.inst.FPDFAvail_GetDocument(&requests.FPDFAvail_GetDocument{
		AvailabilityProvider: d.avail,
		Password:             passwordPtr,
	})
	if err != nil {
		return fmt.Errorf("pdfnative: load streamed PDF: %w", err)
	}
	// FPDFAvail_GetDocument returns a zero document pointer on failure, but
	// go-pdfium still wraps it in a document reference. It also only sets the
	// PDFium last error on failure (not on success), so a stale password error
	// from an earlier attempt may still be present. Validate the returned
	// document with FPDF_GetFileVersion, which fails for a null document.
	lastErr, leErr := d.worker.inst.FPDF_GetLastError(&requests.FPDF_GetLastError{})
	verResp, verErr := d.worker.inst.FPDF_GetFileVersion(&requests.FPDF_GetFileVersion{Document: getResp.Document})
	if verErr == nil && verResp.FileVersion > 0 {
		d.docRef = getResp.Document
		return nil
	}
	_ = d.closeFailedDocumentLocked(getResp.Document)
	if leErr != nil {
		return fmt.Errorf("pdfnative: read PDFium last error: %w", leErr)
	}
	if lastErr.Error == responses.FPDF_GetLastErrorErrorPassword {
		return passwordError(password)
	}
	if lastErr.Error != responses.FPDF_GetLastErrorErrorSuccess {
		if rerr := reader.lastError(); rerr != nil && !errors.Is(rerr, context.Canceled) {
			return fmt.Errorf("pdfnative: open streamed PDF: %s: %w", pdfLastErrorDescription(lastErr.Error), rerr)
		}
		return fmt.Errorf("pdfnative: open streamed PDF: %s", pdfLastErrorDescription(lastErr.Error))
	}
	return errors.New("pdfnative: invalid or damaged PDF document")
}

func (d *Document) closeFailedDocumentLocked(docRef references.FPDF_DOCUMENT) error {
	if docRef == "" {
		return nil
	}
	_, err := d.worker.inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: docRef})
	return err
}

// waitDocAvailLocked drives PDFium's progressive loading until the document
// catalog and cross-reference data are available, or ctx is canceled.
func (d *Document) waitDocAvailLocked(ctx context.Context) error {
	reader := d.reader
	lastProgress := reader.progressCount()
	lastChange := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := d.worker.inst.FPDFAvail_IsDocAvail(&requests.FPDFAvail_IsDocAvail{
			AvailabilityProvider: d.avail,
		})
		if err != nil {
			if rerr := reader.opError(); rerr != nil {
				return rerr
			}
			if rerr := reader.lastError(); rerr != nil {
				return fmt.Errorf("pdfnative: check document availability: %w", rerr)
			}
			return fmt.Errorf("pdfnative: check document availability: %w", err)
		}
		if rerr := reader.opError(); rerr != nil {
			return rerr
		}
		switch resp.IsDocAvail {
		case enums.PDF_FILEAVAIL_DATA_AVAIL:
			return nil
		case enums.PDF_FILEAVAIL_DATA_ERROR:
			if rerr := reader.opError(); rerr != nil {
				return rerr
			}
			if rerr := reader.lastError(); rerr != nil {
				return rerr
			}
			return errors.New("pdfnative: invalid or damaged PDF document")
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
				return errors.New("pdfnative: timed out waiting for PDF data")
			}
		default:
			return fmt.Errorf("pdfnative: unexpected document availability status %d", int(resp.IsDocAvail))
		}
	}
}

func (d *Document) fetchPageCountLocked(ctx context.Context) error {
	if d.reader != nil {
		d.reader.beginOp(ctx)
		defer d.reader.endOp()
	}
	resp, err := d.worker.inst.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.docRef})
	if err != nil {
		if d.reader != nil {
			if rerr := d.reader.opError(); rerr != nil {
				return fmt.Errorf("pdfnative: get page count: %w", rerr)
			}
			if rerr := d.reader.lastError(); rerr != nil {
				return fmt.Errorf("pdfnative: get page count: %w", rerr)
			}
		}
		return fmt.Errorf("pdfnative: get page count: %w", err)
	}
	if d.reader != nil {
		if rerr := d.reader.opError(); rerr != nil {
			return fmt.Errorf("pdfnative: get page count: %w", rerr)
		}
	}
	if resp.PageCount < 0 {
		return errors.New("pdfnative: invalid page count")
	}
	d.pageCount = resp.PageCount
	return nil
}
