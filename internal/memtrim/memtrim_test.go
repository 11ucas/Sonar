package memtrim

import (
	"math"
	"os"
	"runtime/debug"
	"sync/atomic"
	"testing"
	"time"
)

const mb = 1 << 20

func TestShouldTrimBelowThreshold(t *testing.T) {
	var state State
	if shouldTrim(Snapshot{HeapAlloc: 16 * mb, At: time.Unix(1, 0)}, &state) {
		t.Fatal("heap peak below MinPeakBytes must not trim")
	}
	if state.Peak != 16*mb {
		t.Fatalf("peak = %d, want %d", state.Peak, 16*mb)
	}
}

func TestShouldTrimRequiresEnoughDrop(t *testing.T) {
	var state State
	at := time.Unix(100, 0)
	if shouldTrim(Snapshot{HeapAlloc: 100 * mb, At: at}, &state) {
		t.Fatal("first sample at peak must not trim")
	}
	// 80% of peak: not enough drop yet.
	if shouldTrim(Snapshot{HeapAlloc: 80 * mb, At: at.Add(time.Second)}, &state) {
		t.Fatal("heap at 80% of peak must not trim")
	}
	// 75%: still above the 70% threshold.
	if shouldTrim(Snapshot{HeapAlloc: 75 * mb, At: at.Add(2 * time.Second)}, &state) {
		t.Fatal("heap at 75% of peak must not trim")
	}
	// Exactly 70%: triggers.
	if !shouldTrim(Snapshot{HeapAlloc: 70 * mb, At: at.Add(3 * time.Second)}, &state) {
		t.Fatal("heap at 70% of peak should trim")
	}
	if state.LastTrim != at.Add(3*time.Second) {
		t.Fatalf("LastTrim = %v", state.LastTrim)
	}
	wantPeak := uint64(float64(70*mb) * PeakResetRatio)
	if state.Peak != wantPeak {
		t.Fatalf("peak after trim = %d, want %d", state.Peak, wantPeak)
	}
}

func TestShouldTrimRateLimit(t *testing.T) {
	state := State{Peak: 100 * mb}
	at := time.Unix(200, 0)
	state.LastTrim = at

	if shouldTrim(Snapshot{HeapAlloc: 40 * mb, At: at.Add(2 * time.Second)}, &state) {
		t.Fatal("trim inside rate limit window must not trigger")
	}
	if !state.LastTrim.Equal(at) {
		t.Fatal("rate-limited sample must not update LastTrim")
	}
	// Peak stays tracked while rate limited.
	if state.Peak != 100*mb {
		t.Fatalf("peak = %d, want %d", state.Peak, 100*mb)
	}
	if !shouldTrim(Snapshot{HeapAlloc: 40 * mb, At: at.Add(MinTrimInterval)}, &state) {
		t.Fatal("trim at exactly MinTrimInterval should trigger")
	}
}

func TestShouldTrimStableAfterTrimDoesNotRepeat(t *testing.T) {
	var state State
	at := time.Unix(300, 0)
	if shouldTrim(Snapshot{HeapAlloc: 100 * mb, At: at}, &state) {
		t.Fatal("peak sample must not trim")
	}
	if !shouldTrim(Snapshot{HeapAlloc: 50 * mb, At: at.Add(time.Second)}, &state) {
		t.Fatal("drop to 50% should trim")
	}
	// Heap remains stable around the post-trim level: no repeated trims even
	// after the rate limit window elapses.
	for i := 1; i <= 30; i++ {
		when := at.Add(time.Duration(i) * MinTrimInterval)
		if shouldTrim(Snapshot{HeapAlloc: 50 * mb, At: when}, &state) {
			t.Fatalf("stable heap triggered repeat trim at step %d", i)
		}
	}
	// A further substantial drop (below 70% of the reset peak) trims again.
	if !shouldTrim(Snapshot{HeapAlloc: 20 * mb, At: at.Add(31 * MinTrimInterval)}, &state) {
		t.Fatal("substantial further drop should trim again")
	}
}

func TestShouldTrimTracksNewHigherPeak(t *testing.T) {
	state := State{Peak: 60 * mb, LastTrim: time.Unix(10, 0)}
	if shouldTrim(Snapshot{HeapAlloc: 100 * mb, At: time.Unix(20, 0)}, &state) {
		t.Fatal("new peak sample must not trim")
	}
	if state.Peak != 100*mb {
		t.Fatalf("peak = %d, want %d", state.Peak, 100*mb)
	}
}

func TestParseHelpers(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"", 0, false},
		{"  ", 0, false},
		{"50", 50, true},
		{" 75 ", 75, true},
		{"0", 0, false},
		{"-5", 0, false},
		{"abc", 0, false},
		{"12.5", 0, false},
		{"10001", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseGCPercent(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseGCPercent(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	limitCases := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"", 0, false},
		{"0", 0, false},
		{"-1", 0, false},
		{"512", 512 << 20, true},
		{" 1024 ", 1024 << 20, true},
		{"1.5", 0, false},
		{"abc", 0, false},
		{"99999999999999999999", 0, false},
	}
	for _, tc := range limitCases {
		got, ok := parseMemoryLimitBytes(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseMemoryLimitBytes(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestGCPercentResolution(t *testing.T) {
	if p, ok := gcPercent("", false, ""); !ok || p != DefaultGCPercent {
		t.Fatalf("default = (%d, %v), want (%d, true)", p, ok, DefaultGCPercent)
	}
	if p, ok := gcPercent("", false, "50"); !ok || p != 50 {
		t.Fatalf("override = (%d, %v), want (50, true)", p, ok)
	}
	if p, ok := gcPercent("", false, "bogus"); !ok || p != DefaultGCPercent {
		t.Fatalf("invalid override = (%d, %v), want default", p, ok)
	}
	if _, ok := gcPercent("200", true, "50"); ok {
		t.Fatal("GOGC takes precedence over Sonar override")
	}
}

func withEnv(t *testing.T, key, value string, set bool) {
	t.Helper()
	old, had := os.LookupEnv(key)
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
	if set {
		if err := os.Setenv(key, value); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func TestConfigureGCAppliesDefaultsAndRestores(t *testing.T) {
	oldPercent := debug.SetGCPercent(100)
	oldLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		debug.SetGCPercent(oldPercent)
		debug.SetMemoryLimit(oldLimit)
	})

	withEnv(t, "GOGC", "", false)
	withEnv(t, "SONAR_GC_PERCENT", "", false)
	withEnv(t, "SONAR_MEMORY_LIMIT_MB", "", false)

	debug.SetGCPercent(100)
	debug.SetMemoryLimit(math.MaxInt64)
	ConfigureGC()

	gotPercent := debug.SetGCPercent(100)
	debug.SetGCPercent(gotPercent)
	if gotPercent != DefaultGCPercent {
		t.Fatalf("GC percent = %d, want %d", gotPercent, DefaultGCPercent)
	}
	if gotLimit := debug.SetMemoryLimit(-1); gotLimit != math.MaxInt64 {
		t.Fatalf("memory limit changed unexpectedly: %d", gotLimit)
	}
}

func TestConfigureGCOverridesAndGOGCRespected(t *testing.T) {
	oldPercent := debug.SetGCPercent(100)
	oldLimit := debug.SetMemoryLimit(-1)
	t.Cleanup(func() {
		debug.SetGCPercent(oldPercent)
		debug.SetMemoryLimit(oldLimit)
	})

	withEnv(t, "GOGC", "", false)
	withEnv(t, "SONAR_GC_PERCENT", "abc", false)
	withEnv(t, "SONAR_MEMORY_LIMIT_MB", "0", false)
	debug.SetGCPercent(100)
	debug.SetMemoryLimit(math.MaxInt64)
	ConfigureGC()
	if got := debug.SetGCPercent(100); got != DefaultGCPercent {
		t.Fatalf("invalid overrides: GC percent = %d, want %d", got, DefaultGCPercent)
	}
	if got := debug.SetMemoryLimit(-1); got != math.MaxInt64 {
		t.Fatalf("invalid memory limit should be ignored, got %d", got)
	}

	withEnv(t, "SONAR_GC_PERCENT", "60", true)
	withEnv(t, "SONAR_MEMORY_LIMIT_MB", "256", true)
	debug.SetGCPercent(100)
	ConfigureGC()
	if got := debug.SetGCPercent(100); got != 60 {
		t.Fatalf("GC percent override = %d, want 60", got)
	}
	if got := debug.SetMemoryLimit(-1); got != 256<<20 {
		t.Fatalf("memory limit = %d, want %d", got, 256<<20)
	}

	withEnv(t, "GOGC", "120", true)
	withEnv(t, "SONAR_GC_PERCENT", "60", true)
	debug.SetGCPercent(90)
	ConfigureGC()
	if got := debug.SetGCPercent(90); got != 90 {
		t.Fatalf("GOGC set should prevent overriding GC percent, got %d", got)
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

func TestTrimmerCallsFreeAfterHeapDrop(t *testing.T) {
	var freed atomic.Int32
	var step atomic.Int32
	base := time.Unix(1000, 0)

	tm := &Trimmer{
		interval: time.Millisecond,
		free: func() {
			freed.Add(1)
		},
		now: time.Now,
		read: func() Snapshot {
			n := step.Add(1)
			switch {
			case n <= 2:
				return Snapshot{HeapAlloc: 100 * mb, At: base}
			default:
				// Stable heap well after the rate limit window; only the first
				// drop should trim.
				return Snapshot{HeapAlloc: 50 * mb, At: base.Add(time.Duration(n) * time.Second)}
			}
		},
	}
	// Keep the test from blocking if Stop misbehaves.
	t.Cleanup(tm.Stop)
	tm.Start()
	if !waitFor(t, 2*time.Second, func() bool { return freed.Load() >= 1 }) {
		t.Fatal("expected FreeOSMemory after heap drop")
	}
	time.Sleep(30 * time.Millisecond)
	if got := freed.Load(); got != 1 {
		t.Fatalf("FreeOSMemory called %d times, want 1", got)
	}
	tm.Stop()
	tm.Stop() // idempotent

	// Stop before Start is safe too.
	unused := NewTrimmer()
	unused.Stop()
}

func TestTrimmerNoTrimBeforeDrop(t *testing.T) {
	var freed atomic.Int32
	tm := &Trimmer{
		interval: time.Millisecond,
		free:     func() { freed.Add(1) },
		now:      time.Now,
		read: func() Snapshot {
			return Snapshot{HeapAlloc: 100 * mb, At: time.Unix(2000, 0)}
		},
	}
	t.Cleanup(tm.Stop)
	tm.Start()
	time.Sleep(30 * time.Millisecond)
	if got := freed.Load(); got != 0 {
		t.Fatalf("FreeOSMemory called %d times without a drop", got)
	}
}
