package memtrim

import (
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultGCPercent is the default GC target percentage applied to the
	// desktop process when GOGC is not set. A lower value than Go's default
	// 100 keeps the heap closer to live data, reducing peak and idle RSS.
	DefaultGCPercent = 75

	// MinPeakBytes is the heap peak required before a trim is considered.
	MinPeakBytes uint64 = 32 << 20

	// TrimRatio is the fraction of the tracked heap peak below which the heap
	// must fall before idle pages are returned to the OS.
	TrimRatio = 0.70

	// PeakResetRatio is multiplied by the current heap after a trim to seed the
	// new peak baseline, preventing repeated trims while the heap is stable.
	PeakResetRatio = 1.1

	// MinTrimInterval rate-limits how often debug.FreeOSMemory may run.
	MinTrimInterval = 5 * time.Second

	// DefaultInterval is the background sampling interval.
	DefaultInterval = time.Second
)

// Snapshot captures the heap measurements used to decide whether to trim.
type Snapshot struct {
	HeapAlloc uint64
	HeapInuse uint64
	HeapSys   uint64
	At        time.Time
}

// State tracks the running heap peak and the last trim time.
type State struct {
	Peak     uint64
	LastTrim time.Time
}

// ConfigureGC applies GC tuning for the desktop process when the user has not
// explicitly configured GOGC or a Sonar override. Invalid override values are
// ignored.
func ConfigureGC() {
	gogc, gogcSet := os.LookupEnv("GOGC")
	if percent, ok := gcPercent(gogc, gogcSet, os.Getenv("SONAR_GC_PERCENT")); ok {
		debug.SetGCPercent(percent)
	}
	if limit, ok := parseMemoryLimitBytes(os.Getenv("SONAR_MEMORY_LIMIT_MB")); ok {
		debug.SetMemoryLimit(limit)
	}
}

// gcPercent resolves the GC percent to apply. It returns ok=false when GOGC is
// already set and therefore takes precedence.
func gcPercent(gogcValue string, gogcSet bool, override string) (int, bool) {
	if gogcSet {
		return 0, false
	}
	if percent, ok := parseGCPercent(override); ok {
		return percent, true
	}
	return DefaultGCPercent, true
}

func parseGCPercent(value string) (int, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > 10000 {
		return 0, false
	}
	return n, true
}

func parseMemoryLimitBytes(value string) (int64, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return 0, false
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb <= 0 {
		return 0, false
	}
	if mb > math.MaxInt64/(1<<20) {
		return 0, false
	}
	return mb << 20, true
}

// shouldTrim updates state with the latest snapshot and reports whether the
// heap has fallen far enough from its peak to justify returning idle pages.
// On a positive decision it records the trim time and resets the peak baseline
// to 1.1x the current heap.
func shouldTrim(snapshot Snapshot, state *State) bool {
	peak := state.Peak
	if snapshot.HeapAlloc > peak {
		peak = snapshot.HeapAlloc
	}
	ready := peak >= MinPeakBytes &&
		float64(snapshot.HeapAlloc) <= float64(peak)*TrimRatio &&
		(state.LastTrim.IsZero() || snapshot.At.Sub(state.LastTrim) >= MinTrimInterval)
	if ready {
		state.LastTrim = snapshot.At
		state.Peak = uint64(float64(snapshot.HeapAlloc) * PeakResetRatio)
		return true
	}
	state.Peak = peak
	return false
}

// Trimmer samples the Go heap periodically and asks the runtime to return idle
// pages after a large load subsides.
type Trimmer struct {
	interval time.Duration
	state    State

	mu    sync.Mutex
	read  func() Snapshot
	free  func()
	now   func() time.Time
	stop  chan struct{}
	done  chan struct{}
	start bool
}

// NewTrimmer returns a trimmer configured with production defaults. Call Start
// to begin background sampling.
func NewTrimmer() *Trimmer {
	return &Trimmer{
		interval: DefaultInterval,
		read:     readHeapSnapshot,
		free:     debug.FreeOSMemory,
		now:      time.Now,
	}
}

// Start creates and starts a default trimmer. The returned trimmer can be
// stopped with Stop.
func Start() *Trimmer {
	t := NewTrimmer()
	t.Start()
	return t
}

// Start launches the background sampling goroutine. It is a no-op if already
// started or stopped.
func (t *Trimmer) Start() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.start || t.stop != nil {
		return
	}
	if t.interval <= 0 {
		t.interval = DefaultInterval
	}
	if t.read == nil {
		t.read = readHeapSnapshot
	}
	if t.free == nil {
		t.free = debug.FreeOSMemory
	}
	if t.now == nil {
		t.now = time.Now
	}
	t.stop = make(chan struct{})
	t.done = make(chan struct{})
	t.start = true
	stop := t.stop
	done := t.done
	interval := t.interval
	go t.loop(interval, stop, done)
}

// Stop halts the background goroutine and waits for it to exit. Calling Stop
// more than once, or before Start, is safe.
func (t *Trimmer) Stop() {
	t.mu.Lock()
	if !t.start {
		t.mu.Unlock()
		return
	}
	stop := t.stop
	done := t.done
	t.start = false
	t.stop = nil
	t.done = nil
	t.mu.Unlock()
	close(stop)
	<-done
}

func (t *Trimmer) loop(interval time.Duration, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			t.sample()
		}
	}
}

func (t *Trimmer) sample() {
	snapshot := t.read()
	if snapshot.At.IsZero() {
		snapshot.At = t.now()
	}
	t.mu.Lock()
	trim := shouldTrim(snapshot, &t.state)
	free := t.free
	t.mu.Unlock()
	if trim && free != nil {
		free()
	}
}

func readHeapSnapshot() Snapshot {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return Snapshot{
		HeapAlloc: ms.HeapAlloc,
		HeapInuse: ms.HeapInuse,
		HeapSys:   ms.HeapSys,
		At:        time.Now(),
	}
}
