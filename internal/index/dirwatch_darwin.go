//go:build darwin

package index

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// DirWatcher watches a small set of active UI directories (at any depth, even
// outside $HOME) and triggers a debounced callback whenever files are created,
// modified, renamed, or deleted.
//
// On macOS it uses FSEvents instead of fsnotify's kqueue backend. kqueue has no
// native directory watch: fsnotify opens and watches every file inside the
// directory, which is both slow (hundreds of milliseconds before the first
// frame for a 10k-file directory) and descriptor hungry (one fd per file).
// FSEvents watches directory trees without per-file descriptors and reports
// changes asynchronously, so registering a watch never blocks the UI thread.
type DirWatcher struct {
	onChange func(dirs []string)

	mu        sync.Mutex
	desired   []string
	watched   map[string]string // canonical dir -> caller's cleaned dir
	stream    uintptr
	startedAt time.Time
	closed    bool
	watcherID uintptr

	events   chan fseEvent
	overflow atomic.Bool
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopOnce sync.Once
}

type fseEvent struct {
	path  string
	flags uint32
	id    uint64
}

const (
	fseNoDefer    = 0x00000002 // kFSEventStreamCreateFlagNoDefer
	fseWatchRoot  = 0x00000004 // kFSEventStreamCreateFlagWatchRoot
	fseFileEvents = 0x00000010 // kFSEventStreamCreateFlagFileEvents

	fseMustScanSubDirs = 0x00000001
	fseUserDropped     = 0x00000002
	fseKernelDropped   = 0x00000004
	fseEventIDsWrapped = 0x00000008
	fseHistoryDone     = 0x00000010
	fseRootChanged     = 0x00000020
	fseMount           = 0x00000040
	fseUnmount         = 0x00000080
	fseItemCreated     = 0x00000100
	fseItemRemoved     = 0x00000200
	fseItemInodeMeta   = 0x00000400
	fseItemRenamed     = 0x00000800
	fseItemModified    = 0x00001000
	fseItemFinderInfo  = 0x00002000
	fseItemChangeOwner = 0x00004000
	fseItemXattr       = 0x00008000
	fseItemIsFile      = 0x00010000
	fseItemIsDir       = 0x00020000
	fseItemIsSymlink   = 0x00040000

	fseLatency = 0.01
	fseUTF8    = 0x08000100

	fseFramework = "/System/Library/Frameworks/CoreServices.framework/Frameworks/FSEvents.framework/FSEvents"
	cfFramework  = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
)

var (
	fseOnce    sync.Once
	fseInitErr error

	fseStreamCreate      func(alloc, callback uintptr, context *fseContext, paths uintptr, sinceWhen uint64, latency float64, flags uint32) uintptr
	fseStreamStart       func(stream uintptr) uint8
	fseStreamStop        func(stream uintptr)
	fseStreamInvalidate  func(stream uintptr)
	fseStreamRelease     func(stream uintptr)
	fseStreamSetQueue    func(stream, queue uintptr)
	fseGetCurrentEventID func() uint64

	cfStringCreateWithCString func(alloc uintptr, s *byte, encoding uint32) uintptr
	cfArrayCreate             func(alloc uintptr, values *uintptr, n int, callbacks uintptr) uintptr
	cfReleaseFn               func(ref uintptr)
	kCFTypeArrayCallBacks     uintptr

	fseQueueCreate   func(label *byte, attr uintptr) uintptr
	fseDispatchSyncF func(queue, context, work uintptr) voidCallback

	fseCallback, fseFlush uintptr
	fseQueue              uintptr

	nextWatcherID atomic.Uintptr

	watchersMu sync.RWMutex
	watchers   = map[uintptr]*DirWatcher{}
)

// voidCallback is a marker type used only to keep RegisterLibFunc signatures
// readable; dispatch_sync_f's work argument is a function pointer.
type voidCallback = uintptr

func initFSEvents() {
	fseOnce.Do(func() {
		var lib uintptr
		var err error
		if lib, err = purego.Dlopen(fseFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW); err != nil {
			cs, csErr := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if csErr != nil {
				fseInitErr = err
				return
			}
			lib = cs
		}
		cf, err := purego.Dlopen(cfFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			fseInitErr = err
			return
		}
		purego.RegisterLibFunc(&fseStreamCreate, lib, "FSEventStreamCreate")
		purego.RegisterLibFunc(&fseStreamStart, lib, "FSEventStreamStart")
		purego.RegisterLibFunc(&fseStreamStop, lib, "FSEventStreamStop")
		purego.RegisterLibFunc(&fseStreamInvalidate, lib, "FSEventStreamInvalidate")
		purego.RegisterLibFunc(&fseStreamRelease, lib, "FSEventStreamRelease")
		purego.RegisterLibFunc(&fseStreamSetQueue, lib, "FSEventStreamSetDispatchQueue")
		purego.RegisterLibFunc(&cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfArrayCreate, cf, "CFArrayCreate")
		purego.RegisterLibFunc(&cfReleaseFn, cf, "CFRelease")
		callbacks, err := purego.Dlsym(cf, "kCFTypeArrayCallBacks")
		if err != nil {
			fseInitErr = err
			return
		}
		kCFTypeArrayCallBacks = callbacks
		purego.RegisterLibFunc(&fseQueueCreate, purego.RTLD_DEFAULT, "dispatch_queue_create")
		purego.RegisterLibFunc(&fseDispatchSyncF, purego.RTLD_DEFAULT, "dispatch_sync_f")
		fseCallback = purego.NewCallback(fseEventsCallback)
		fseFlush = purego.NewCallback(func() {})
		label := []byte("sonar.dirwatch\x00")
		fseQueue = fseQueueCreate(&label[0], 0)
		if fseQueue == 0 {
			fseInitErr = errors.New("cannot create FSEvents dispatch queue")
		}
	})
}

type fseContext struct {
	version         uintptr
	info            uintptr
	retain          uintptr
	release         uintptr
	copyDescription uintptr
}

func ptrOf(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func cStringAt(p unsafe.Pointer) string {
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

func fseEventsCallback(stream, info, numEvents, paths, flags, ids uintptr) uintptr {
	watchersMu.RLock()
	dw := watchers[info]
	watchersMu.RUnlock()
	if dw == nil || numEvents == 0 || paths == 0 || flags == 0 {
		return 0
	}
	eventPaths := ptrOf(paths)
	eventFlags := ptrOf(flags)
	eventIDs := ptrOf(ids)
	for i := uintptr(0); i < numEvents; i++ {
		p := *(*uintptr)(unsafe.Add(eventPaths, i*unsafe.Sizeof(uintptr(0))))
		if p == 0 {
			continue
		}
		path := cStringAt(ptrOf(p))
		fl := *(*uint32)(unsafe.Add(eventFlags, i*4))
		var id uint64
		if ids != 0 {
			id = *(*uint64)(unsafe.Add(eventIDs, i*8))
		}
		select {
		case dw.events <- fseEvent{path: path, flags: fl, id: id}:
		default:
			dw.overflow.Store(true)
		}
	}
	return 0
}

// NewDirWatcher creates a platform directory watcher. On macOS, watches use
// FSEvents and cost no per-file descriptors.
func NewDirWatcher(onChange func(dirs []string)) (*DirWatcher, error) {
	initFSEvents()
	if fseInitErr != nil {
		return nil, fseInitErr
	}
	dw := &DirWatcher{
		onChange: onChange,
		watched:  make(map[string]string),
		events:   make(chan fseEvent, 4096),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
	dw.watcherID = nextWatcherID.Add(1)
	watchersMu.Lock()
	watchers[dw.watcherID] = dw
	watchersMu.Unlock()
	go dw.loop()
	return dw, nil
}

// SetDirs updates the exact set of local directories being actively watched.
// It only rebuilds the FSEvents stream; it never scans directory contents or
// opens files, so it is cheap enough for the UI thread.
func (dw *DirWatcher) SetDirs(dirs ...string) {
	if dw == nil {
		return
	}
	seen := make(map[string]struct{}, len(dirs))
	clean := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if d == "" {
			continue
		}
		c := filepath.Clean(d)
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		clean = append(clean, c)
	}
	sort.Strings(clean)

	dw.mu.Lock()
	defer dw.mu.Unlock()
	if dw.closed || slices.Equal(clean, dw.desired) {
		return
	}
	dw.desired = clean
	dw.rebuildLocked()
}

func (dw *DirWatcher) rebuildLocked() {
	dw.stopStreamLocked()
	dw.watched = make(map[string]string, len(dw.desired))
	paths := make([]uintptr, 0, len(dw.desired))
	for _, dir := range dw.desired {
		canonical := dir
		if resolved, err := filepath.EvalSymlinks(dir); err == nil && resolved != "" {
			canonical = resolved
		}
		if _, exists := dw.watched[canonical]; exists {
			continue
		}
		if st, err := os.Stat(canonical); err != nil || !st.IsDir() {
			continue
		}
		dw.watched[canonical] = dir
		pathBytes := append([]byte(canonical), 0)
		cfPath := cfStringCreateWithCString(0, &pathBytes[0], fseUTF8)
		runtime.KeepAlive(pathBytes)
		if cfPath == 0 {
			continue
		}
		paths = append(paths, cfPath)
	}
	if len(paths) == 0 {
		return
	}
	defer func() {
		for _, p := range paths {
			cfReleaseFn(p)
		}
	}()
	cfPaths := cfArrayCreate(0, &paths[0], len(paths), kCFTypeArrayCallBacks)
	if cfPaths == 0 {
		return
	}
	defer cfReleaseFn(cfPaths)
	ctx := fseContext{info: dw.watcherID}
	stream := fseStreamCreate(0, fseCallback, &ctx, cfPaths, ^uint64(0), fseLatency, fseNoDefer|fseFileEvents|fseWatchRoot)
	runtime.KeepAlive(&ctx)
	if stream == 0 {
		return
	}
	fseStreamSetQueue(stream, fseQueue)
	if fseStreamStart(stream) == 0 {
		fseStreamInvalidate(stream)
		fseStreamRelease(stream)
		return
	}
	dw.stream = stream
	dw.startedAt = time.Now()
}

func (dw *DirWatcher) stopStreamLocked() {
	if dw.stream == 0 {
		return
	}
	stream := dw.stream
	dw.stream = 0
	fseStreamStop(stream)
	fseStreamInvalidate(stream)
	// Wait for an in-flight callback on the serial queue before releasing.
	fseDispatchSyncF(fseQueue, 0, fseFlush)
	fseStreamRelease(stream)
}

// Close stops watching and releases the FSEvents stream.
func (dw *DirWatcher) Close() error {
	if dw == nil {
		return nil
	}
	dw.mu.Lock()
	if dw.closed {
		dw.mu.Unlock()
		return nil
	}
	dw.closed = true
	dw.stopStreamLocked()
	dw.mu.Unlock()

	watchersMu.Lock()
	delete(watchers, dw.watcherID)
	watchersMu.Unlock()
	dw.stopOnce.Do(func() { close(dw.stopCh) })
	<-dw.doneCh
	return nil
}

func (dw *DirWatcher) loop() {
	defer close(dw.doneCh)
	dirty := make(map[string]bool)
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case ev := <-dw.events:
			dw.mapEvent(ev, dirty)
		case <-ticker.C:
			dw.mu.Lock()
			if dw.overflow.Swap(false) {
				for _, orig := range dw.watched {
					dirty[orig] = true
				}
			}
			dw.mu.Unlock()
			if len(dirty) == 0 {
				continue
			}
			changed := make([]string, 0, len(dirty))
			for d := range dirty {
				changed = append(changed, d)
				delete(dirty, d)
			}
			if dw.onChange != nil {
				dw.onChange(changed)
			}
		case <-dw.stopCh:
			return
		}
	}
}

func (dw *DirWatcher) mapEvent(ev fseEvent, dirty map[string]bool) {
	if ev.flags&(fseMustScanSubDirs|fseUserDropped|fseKernelDropped|fseEventIDsWrapped) != 0 {
		dw.overflow.Store(true)
		return
	}
	if ev.flags&fseHistoryDone != 0 {
		return
	}
	// Permission/owner-only changes (chmod, chown) also set ItemModified on
	// APFS; treat them as metadata noise, matching the fsnotify backend.
	if ev.flags&fseItemChangeOwner != 0 && ev.flags&(fseItemRemoved|fseItemRenamed) == 0 {
		return
	}
	parent := filepath.Dir(ev.path)
	dw.mu.Lock()
	startedAt := dw.startedAt
	rootMatch := false
	var matched []string
	for canonical, original := range dw.watched {
		if ev.path == canonical {
			rootMatch = true
		} else if parent == canonical {
			matched = append(matched, original)
		}
	}
	dw.mu.Unlock()
	if rootMatch {
		// A watched directory itself was replaced, removed, or remounted.
		if ev.flags&fseRootChanged != 0 || ev.flags&(fseItemRemoved|fseItemRenamed|fseUnmount) != 0 {
			dw.mu.Lock()
			for canonical, original := range dw.watched {
				if ev.path == canonical {
					dirty[original] = true
				}
			}
			dw.mu.Unlock()
		}
		return
	}
	if len(matched) == 0 {
		return
	}
	relevant := ev.flags&(fseItemCreated|fseItemRemoved|fseItemRenamed) != 0
	if ev.flags&fseItemModified != 0 && ev.flags&fseItemIsDir == 0 {
		relevant = true
	}
	if !relevant {
		return
	}
	// FSEvents can replay events for entries that existed just before the
	// stream started. Ignore those stale creates/modifications so registering
	// a watch never immediately triggers an artificial refresh.
	if ev.flags&(fseItemRemoved|fseItemRenamed) == 0 && !startedAt.IsZero() {
		if info, err := os.Stat(ev.path); err == nil && info.ModTime().Before(startedAt) {
			return
		}
	}
	for _, original := range matched {
		dirty[original] = true
	}
}
