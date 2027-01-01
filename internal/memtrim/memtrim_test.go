package memtrim

import (
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

func newTestController(cfg Config, clock *fakeClock, sample *HeapSample, trims *int) *Controller {
	return newController(cfg, clock.Now, func() HeapSample {
		return *sample
	}, func() {
		*trims++
	})
}

func testMemtrimConfig() Config {
	cfg := DefaultConfig()
	cfg.IdleDelay = 2 * time.Second
	cfg.MinInterval = 60 * time.Second
	cfg.MinEntries = 1000
	cfg.MinHeapBytes = 100
	cfg.IdleAllocBytesPerSec = 1024
	return cfg
}

func TestControllerTriggersAfterIdleWindow(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	sample := HeapSample{Live: 50, Held: 200}
	trims := 0
	controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)

	if !controller.notifyAt(clock.now, 1000) {
		t.Fatal("large directory load was not accepted")
	}
	controller.observeAt(clock.now, sample)

	clock.Advance(1999 * time.Millisecond)
	if controller.maybeTrimAt(clock.now) {
		t.Fatal("trimmed before the idle window elapsed")
	}
	clock.Advance(time.Millisecond)
	controller.observeAt(clock.now, sample)
	if !controller.maybeTrimAt(clock.now) {
		t.Fatal("expected trim after the idle window")
	}
	if trims != 1 {
		t.Fatalf("trim calls = %d, want 1", trims)
	}
	stats := controller.Stats()
	if stats.TrimCount != 1 || stats.Pending || stats.PeakHeld != 0 {
		t.Fatalf("unexpected stats after trim: %+v", stats)
	}
}

func TestControllerSkipsWhenTriggerConditionsAreNotMet(t *testing.T) {
	clock := &fakeClock{now: time.Unix(2000, 0)}

	t.Run("small load", func(t *testing.T) {
		sample := HeapSample{Live: 50, Held: 200}
		trims := 0
		controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)
		if controller.notifyAt(clock.now, 999) {
			t.Fatal("small directory should not arm memtrim")
		}
		controller.observeAt(clock.now, sample)
		clock.Advance(2 * time.Second)
		if controller.maybeTrimAt(clock.now) {
			t.Fatal("small directory should not trim")
		}
	})

	t.Run("idle window", func(t *testing.T) {
		clock := &fakeClock{now: time.Unix(2001, 0)}
		sample := HeapSample{Live: 50, Held: 200}
		trims := 0
		controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)
		controller.notifyAt(clock.now, 1000)
		controller.observeAt(clock.now, sample)
		clock.Advance(time.Second)
		if controller.maybeTrimAt(clock.now) {
			t.Fatal("trimmed inside idle window")
		}
	})

	t.Run("peak below threshold", func(t *testing.T) {
		clock := &fakeClock{now: time.Unix(2002, 0)}
		cfg := testMemtrimConfig()
		cfg.MinHeapBytes = 300
		sample := HeapSample{Live: 50, Held: 200}
		trims := 0
		controller := newTestController(cfg, clock, &sample, &trims)
		controller.notifyAt(clock.now, 1000)
		controller.observeAt(clock.now, sample)
		clock.Advance(2 * time.Second)
		if controller.maybeTrimAt(clock.now) {
			t.Fatal("trimmed when peak heap was below threshold")
		}
	})

	t.Run("allocations still active", func(t *testing.T) {
		clock := &fakeClock{now: time.Unix(2003, 0)}
		sample := HeapSample{Live: 50, Held: 200}
		trims := 0
		controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)
		controller.notifyAt(clock.now, 1000)
		controller.observeAt(clock.now, sample)
		clock.Advance(2 * time.Second)
		sample.AllocBytes = 10 << 20
		controller.observeAt(clock.now, sample)
		if controller.maybeTrimAt(clock.now) {
			t.Fatal("trimmed while heap allocations were still active")
		}
	})

	t.Run("allocations settled with uncollected garbage", func(t *testing.T) {
		clock := &fakeClock{now: time.Unix(2004, 0)}
		sample := HeapSample{Live: 190, Held: 200}
		trims := 0
		controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)
		controller.notifyAt(clock.now, 1000)
		controller.observeAt(clock.now, sample)
		clock.Advance(2 * time.Second)
		sample.AllocBytes = 10 << 20
		controller.observeAt(clock.now, sample)
		if controller.maybeTrimAt(clock.now) {
			t.Fatal("trimmed during active allocation")
		}
		clock.Advance(2 * time.Second)
		controller.observeAt(clock.now, sample)
		if !controller.maybeTrimAt(clock.now) {
			t.Fatal("expected trim after allocations settled, even before GC updates live heap")
		}
	})

	t.Run("disabled", func(t *testing.T) {
		cfg := testMemtrimConfig()
		cfg.Enabled = false
		sample := HeapSample{Live: 50, Held: 200}
		trims := 0
		controller := newTestController(cfg, clock, &sample, &trims)
		if controller.notifyAt(clock.now, 1000) {
			t.Fatal("disabled controller should ignore loads")
		}
	})
}

func TestControllerDebouncesRepeatedLoads(t *testing.T) {
	clock := &fakeClock{now: time.Unix(3000, 0)}
	sample := HeapSample{Live: 50, Held: 200}
	trims := 0
	controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)

	controller.notifyAt(clock.now, 1000)
	controller.observeAt(clock.now, sample)
	clock.Advance(1500 * time.Millisecond)
	controller.notifyAt(clock.now, 2000)
	clock.Advance(500 * time.Millisecond)
	controller.observeAt(clock.now, sample)
	if controller.maybeTrimAt(clock.now) {
		t.Fatal("repeated load should debounce the idle window")
	}
	clock.Advance(1500 * time.Millisecond)
	controller.observeAt(clock.now, sample)
	if !controller.maybeTrimAt(clock.now) {
		t.Fatal("expected trim after the debounced idle window")
	}
	if trims != 1 {
		t.Fatalf("trim calls = %d, want 1", trims)
	}
}

func TestControllerCapsTrimFrequency(t *testing.T) {
	clock := &fakeClock{now: time.Unix(4000, 0)}
	sample := HeapSample{Live: 50, Held: 200}
	trims := 0
	controller := newTestController(testMemtrimConfig(), clock, &sample, &trims)

	controller.notifyAt(clock.now, 1000)
	controller.observeAt(clock.now, sample)
	clock.Advance(2 * time.Second)
	if !controller.maybeTrimAt(clock.now) {
		t.Fatal("expected first trim")
	}
	firstTrim := clock.now

	clock.Advance(time.Second)
	controller.notifyAt(clock.now, 1000)
	controller.observeAt(clock.now, sample)
	clock.Advance(8 * time.Second)
	if controller.maybeTrimAt(clock.now) {
		t.Fatal("trimmed before the frequency cap elapsed")
	}
	if !controller.Stats().Pending {
		t.Fatal("cooldown skip should keep the trim pending")
	}

	clock.now = firstTrim.Add(60*time.Second - time.Millisecond)
	if controller.maybeTrimAt(clock.now) {
		t.Fatal("trimmed just before the frequency cap elapsed")
	}
	clock.Advance(time.Millisecond)
	if !controller.maybeTrimAt(clock.now) {
		t.Fatal("expected trim when the frequency cap elapsed")
	}
	if trims != 2 {
		t.Fatalf("trim calls = %d, want 2", trims)
	}
}

func TestControllerCoalescesNotificationsWithoutBlocking(t *testing.T) {
	cfg := testMemtrimConfig()
	cfg.PollInterval = time.Hour
	clock := &fakeClock{now: time.Unix(5000, 0)}
	sample := HeapSample{Live: 50, Held: 200}
	trims := 0
	controller := newTestController(cfg, clock, &sample, &trims)
	defer controller.Close()

	start := time.Now()
	for i := 0; i < 10_000; i++ {
		controller.NotifyLargeDirectory(1000)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("notification burst blocked for %v", elapsed)
	}
	stats := controller.Stats()
	if !stats.Pending || stats.TrimCount != 0 {
		t.Fatalf("unexpected stats after notification burst: %+v", stats)
	}
}

func TestControllerBackgroundTrimIsAsync(t *testing.T) {
	cfg := DefaultConfig()
	cfg.IdleDelay = 0
	cfg.MinInterval = 0
	cfg.PollInterval = 5 * time.Millisecond
	cfg.MinEntries = 1
	cfg.MinHeapBytes = 1
	cfg.IdleAllocBytesPerSec = 1

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	var releaseOnce sync.Once
	releaseTrim := func() {
		releaseOnce.Do(func() { close(release) })
	}

	controller := newController(cfg, time.Now, func() HeapSample {
		return HeapSample{Live: 10, Held: 100}
	}, func() {
		close(entered)
		<-release
		close(done)
	})
	controller.Start()
	defer func() {
		releaseTrim()
		controller.Close()
	}()

	start := time.Now()
	controller.NotifyLargeDirectory(100)
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("NotifyLargeDirectory blocked for %v", elapsed)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("background trimmer did not invoke trim")
	}
	releaseTrim()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("background trim did not complete")
	}
}

func TestParseConfigDefaultsAndOverrides(t *testing.T) {
	defaults := ParseConfig(nil)
	if defaults != DefaultConfig() {
		t.Fatalf("nil lookup = %+v, want defaults %+v", defaults, DefaultConfig())
	}

	overridden := ParseConfig(mapLookup(map[string]string{
		EnvEnabled:           "off",
		EnvIdleDelay:         "1500ms",
		EnvMinInterval:       "45s",
		EnvPollInterval:      "3s",
		EnvMinEntries:        "50000",
		EnvMinHeapMiB:        "128",
		EnvIdleAllocKBPerSec: "2048",
	}))
	if overridden.Enabled {
		t.Fatal("expected memtrim to be disabled")
	}
	if overridden.IdleDelay != 1500*time.Millisecond ||
		overridden.MinInterval != 45*time.Second ||
		overridden.PollInterval != 3*time.Second ||
		overridden.MinEntries != 50000 ||
		overridden.MinHeapBytes != 128<<20 ||
		overridden.IdleAllocBytesPerSec != 2048*1024 {
		t.Fatalf("unexpected overrides: %+v", overridden)
	}

	invalid := ParseConfig(mapLookup(map[string]string{
		EnvEnabled:           "maybe",
		EnvIdleDelay:         "soon",
		EnvMinInterval:       "-1s",
		EnvPollInterval:      "0s",
		EnvMinEntries:        "-5",
		EnvMinHeapMiB:        "0",
		EnvIdleAllocKBPerSec: "nope",
	}))
	if invalid != DefaultConfig() {
		t.Fatalf("invalid values = %+v, want defaults %+v", invalid, DefaultConfig())
	}
}

func TestHeapSamplerReadsRuntimeMetrics(t *testing.T) {
	sample := newHeapSampler().Read()
	if sample.Held < sample.Live {
		t.Fatalf("held heap %d is smaller than live heap %d", sample.Held, sample.Live)
	}
	if sample.AllocBytes == 0 {
		t.Fatal("expected cumulative allocation metric to be non-zero")
	}
}
