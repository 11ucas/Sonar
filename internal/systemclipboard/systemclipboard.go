// Package systemclipboard bridges Sonar's in-app file clipboard with the
// operating system's file clipboard (macOS NSPasteboard, Windows CF_HDROP).
package systemclipboard

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
)

// ErrUnsupported is returned when the current platform has no native file
// clipboard bridge (for example Linux, which keeps the in-app behavior).
var ErrUnsupported = errors.New("system clipboard: unsupported platform")

const defaultPollInterval = 250 * time.Millisecond

// Snapshot is the file-list state read from or written to the OS clipboard.
type Snapshot struct {
	Paths []string
	Cut   bool
}

func (s Snapshot) clone() Snapshot {
	return Snapshot{Paths: append([]string(nil), s.Paths...), Cut: s.Cut}
}

// Observation is one native clipboard read: a file snapshot plus the platform
// change serial. A non-zero serial lets the bridge distinguish its own writes
// from changes made by other applications.
type Observation struct {
	Snapshot Snapshot
	Serial   int64
}

// Backend is the native clipboard implementation.
type Backend interface {
	Supported() bool
	Read() (Observation, error)
	Serial() (int64, error)
	Write(paths []string, cut bool) error
	Clear() error
}

// Bridge coordinates the process-wide in-app clipboard with the native OS
// file clipboard. It is safe for concurrent use and is shared by all windows
// through engine.Engine.SystemClipboard.
type Bridge struct {
	backend  Backend
	internal *fileops.Clipboard

	opMu sync.Mutex // serializes native reads/writes and clipboard mutations

	mu       sync.Mutex
	active   bool
	valid    bool
	system   Snapshot
	serial   int64
	hasSelf  bool
	selfFrom int64
	selfKey  string

	listeners    map[uint64]func()
	nextID       uint64
	polling      bool
	stopCh       chan struct{}
	doneCh       chan struct{}
	pollInterval time.Duration
}

// NewBridge creates a bridge over backend and the shared in-app clipboard.
// The bridge stays inactive until Subscribe is called.
func NewBridge(backend Backend, internal *fileops.Clipboard) *Bridge {
	return &Bridge{
		backend:      backend,
		internal:     internal,
		listeners:    map[uint64]func(){},
		pollInterval: defaultPollInterval,
	}
}

// DefaultBackend returns the native clipboard backend for this platform.
func DefaultBackend() Backend {
	return defaultBackend()
}

// Available reports whether this platform has a native file clipboard bridge.
func Available() bool {
	b := defaultBackend()
	return b != nil && b.Supported()
}

func (b *Bridge) backendSupported() bool {
	return b != nil && b.backend != nil && b.backend.Supported()
}

func (b *Bridge) operational() bool {
	if !b.backendSupported() {
		return false
	}
	b.mu.Lock()
	active := b.active
	b.mu.Unlock()
	return active
}

// Subscribe registers a change listener and activates OS clipboard tracking
// while at least one listener is registered. The listener is called without
// any bridge lock held; it may be called from a background goroutine.
func (b *Bridge) Subscribe(fn func()) func() {
	if b == nil {
		return func() {}
	}
	b.mu.Lock()
	if b.listeners == nil {
		b.listeners = map[uint64]func(){}
	}
	b.nextID++
	id := b.nextID
	b.listeners[id] = fn
	b.active = true
	b.mu.Unlock()

	if b.backendSupported() {
		// Seed the serial before polling starts so an immediate poll cannot
		// mistake pre-existing clipboard contents for a change.
		b.Refresh()
		b.mu.Lock()
		if b.active && !b.polling {
			b.startPollingLocked()
		}
		b.mu.Unlock()
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.listeners, id)
			if len(b.listeners) == 0 {
				b.active = false
				b.stopPollingLocked()
			}
			b.mu.Unlock()
		})
	}
}

func (b *Bridge) startPollingLocked() {
	if b.polling || !b.backendSupported() {
		return
	}
	b.polling = true
	stop := make(chan struct{})
	done := make(chan struct{})
	b.stopCh = stop
	b.doneCh = done
	interval := b.pollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}
	last := b.serial
	backend := b.backend
	if !b.valid {
		if s, err := backend.Serial(); err == nil {
			last = s
		}
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				cur, err := backend.Serial()
				if err != nil || cur == last {
					continue
				}
				last = cur
				if b.Refresh() {
					b.notifyListeners()
				}
			}
		}
	}()
}

func (b *Bridge) stopPollingLocked() {
	if !b.polling {
		return
	}
	b.polling = false
	if b.stopCh != nil {
		close(b.stopCh)
		b.stopCh = nil
	}
	b.doneCh = nil
}

// Close stops observation without touching the OS clipboard.
func (b *Bridge) Close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.active = false
	b.listeners = map[uint64]func(){}
	b.stopPollingLocked()
	b.mu.Unlock()
}

func (b *Bridge) notifyListeners() {
	if b == nil {
		return
	}
	b.mu.Lock()
	cbs := make([]func(), 0, len(b.listeners))
	for _, fn := range b.listeners {
		if fn != nil {
			cbs = append(cbs, fn)
		}
	}
	b.mu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

// Refresh reads the OS clipboard and reconciles it with the in-app clipboard.
// An external change supersedes the in-app clipboard (except for a separate
// internal-only copy made after an earlier OS write, which remains active
// until the OS clipboard changes again). It reports whether the system state
// changed relative to the previous observation.
func (b *Bridge) Refresh() bool {
	if !b.operational() {
		return false
	}
	b.opMu.Lock()
	defer b.opMu.Unlock()
	return b.refreshLocked()
}

func (b *Bridge) refreshLocked() bool {
	obs, err := b.backend.Read()
	if err != nil {
		return false
	}
	return b.applyObservation(obs)
}

func (b *Bridge) applyObservation(obs Observation) bool {
	obs.Snapshot.Paths = normalizeSystemPaths(obs.Snapshot.Paths)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.valid && observationSame(obs, b.system, b.serial) {
		return false
	}
	isSelf := b.hasSelf && observationIsSelf(obs, b.selfFrom, b.selfKey)
	if b.valid && !isSelf {
		if b.internal != nil {
			b.internal.Clear()
		}
		b.clearSelfLocked()
	}
	b.system = obs.Snapshot.clone()
	b.serial = obs.Serial
	b.valid = true
	return true
}

func observationSame(obs Observation, prev Snapshot, prevSerial int64) bool {
	if obs.Serial != 0 && prevSerial != 0 {
		return obs.Serial == prevSerial
	}
	return snapshotKey(obs.Snapshot) == snapshotKey(prev)
}

func observationIsSelf(obs Observation, selfSerial int64, selfKey string) bool {
	if obs.Serial != 0 && selfSerial != 0 {
		return obs.Serial == selfSerial
	}
	return snapshotKey(obs.Snapshot) == selfKey
}

func (b *Bridge) clearSelfLocked() {
	b.hasSelf = false
	b.selfFrom = 0
	b.selfKey = ""
}

// WriteLocal writes local file paths to the OS clipboard with copy or cut
// semantics. It returns false when the bridge is inactive, unsupported, or the
// native write failed.
func (b *Bridge) WriteLocal(paths []string, cut bool) bool {
	if !b.operational() {
		return false
	}
	clean := normalizeSystemPaths(paths)
	if len(clean) == 0 {
		return false
	}
	b.opMu.Lock()
	err := b.backend.Write(clean, cut)
	if err == nil {
		b.recordSelfWriteLocked(clean, cut)
	}
	b.opMu.Unlock()
	if err != nil {
		return false
	}
	b.notifyListeners()
	return true
}

func (b *Bridge) recordSelfWriteLocked(paths []string, cut bool) {
	obs, err := b.backend.Read()
	if err != nil {
		serial, _ := b.backend.Serial()
		obs = Observation{Snapshot: Snapshot{Paths: append([]string(nil), paths...), Cut: cut}, Serial: serial}
	}
	obs.Snapshot.Paths = normalizeSystemPaths(obs.Snapshot.Paths)
	b.mu.Lock()
	b.system = obs.Snapshot.clone()
	b.serial = obs.Serial
	b.valid = true
	b.hasSelf = true
	b.selfFrom = obs.Serial
	b.selfKey = snapshotKey(obs.Snapshot)
	b.mu.Unlock()
}

// SetInternal replaces the in-app clipboard and, when systemPaths is non-empty,
// also writes those local paths to the OS clipboard. It reconciles pending OS
// changes before setting the new contents so a later copy cannot be cleared by
// an older external clipboard event.
func (b *Bridge) SetInternal(cb *fileops.Clipboard, items []fileops.ClipboardItem, cut bool, systemPaths []string) {
	if cb == nil {
		if b == nil {
			return
		}
		cb = b.internal
	}
	if cb == nil {
		return
	}
	if b == nil {
		cb.Set(items, cut)
		return
	}
	b.mu.Lock()
	b.internal = cb
	active := b.active && b.backendSupported()
	b.mu.Unlock()
	if !active {
		cb.Set(items, cut)
		return
	}
	clean := normalizeSystemPaths(systemPaths)
	b.opMu.Lock()
	b.refreshLocked()
	cb.Set(items, cut)
	wrote := false
	if len(clean) > 0 {
		if err := b.backend.Write(clean, cut); err == nil {
			b.recordSelfWriteLocked(clean, cut)
			wrote = true
		}
	}
	b.opMu.Unlock()
	if wrote {
		b.notifyListeners()
	}
}

// Clear empties the OS clipboard. It is used after a cut paste succeeds.
func (b *Bridge) Clear() bool {
	if !b.operational() {
		return false
	}
	b.opMu.Lock()
	err := b.backend.Clear()
	if err == nil {
		b.recordClearedLocked()
	}
	b.opMu.Unlock()
	if err != nil {
		return false
	}
	b.notifyListeners()
	return true
}

// ClearIfOwned clears the OS clipboard only when it still holds the exact
// copy/cut listing Sonar last wrote. Cutting an internal entry that is no
// longer on the OS clipboard leaves the user's current clipboard untouched.
func (b *Bridge) ClearIfOwned(paths []string, cut bool) bool {
	if !b.operational() {
		return false
	}
	clean := normalizeSystemPaths(paths)
	if len(clean) == 0 {
		return false
	}
	key := snapshotKey(Snapshot{Paths: clean, Cut: cut})
	b.opMu.Lock()
	b.refreshLocked()
	b.mu.Lock()
	owned := b.hasSelf && b.selfKey == key
	b.mu.Unlock()
	if !owned {
		b.opMu.Unlock()
		return false
	}
	err := b.backend.Clear()
	if err == nil {
		b.recordClearedLocked()
	}
	b.opMu.Unlock()
	if err != nil {
		return false
	}
	b.notifyListeners()
	return true
}

func (b *Bridge) recordClearedLocked() {
	obs, err := b.backend.Read()
	b.mu.Lock()
	defer b.mu.Unlock()
	if err != nil {
		b.system = Snapshot{}
		b.serial = 0
		b.valid = false
	} else {
		obs.Snapshot.Paths = normalizeSystemPaths(obs.Snapshot.Paths)
		b.system = obs.Snapshot.clone()
		b.serial = obs.Serial
		b.valid = true
	}
	b.clearSelfLocked()
}

// System returns the last reconciled OS clipboard snapshot without reading it.
func (b *Bridge) System() Snapshot {
	if b == nil {
		return Snapshot{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.active || !b.valid {
		return Snapshot{}
	}
	return b.system.clone()
}

func normalizeSystemPaths(paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	out := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if p == "" || strings.ContainsRune(p, 0) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func snapshotKey(s Snapshot) string {
	var sb strings.Builder
	if s.Cut {
		sb.WriteByte('1')
	} else {
		sb.WriteByte('0')
	}
	for _, p := range s.Paths {
		sb.WriteByte(':')
		sb.WriteString(strconv.Itoa(len(p)))
		sb.WriteByte(':')
		sb.WriteString(p)
	}
	return sb.String()
}
