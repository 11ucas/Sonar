package memtrim

import (
	"fmt"
	"log"
	"math"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	EnvEnabled                  = "SONAR_MEMTRIM"
	EnvIdleDelay                = "SONAR_MEMTRIM_IDLE_DELAY"
	EnvMinInterval              = "SONAR_MEMTRIM_MIN_INTERVAL"
	EnvPollInterval             = "SONAR_MEMTRIM_POLL_INTERVAL"
	EnvMinEntries               = "SONAR_MEMTRIM_MIN_ENTRIES"
	EnvMinHeapMiB               = "SONAR_MEMTRIM_MIN_HEAP_MIB"
	EnvIdleAllocKBPerSec        = "SONAR_MEMTRIM_IDLE_ALLOC_KB_PER_SEC"
	DefaultIdleDelay            = 2 * time.Second
	DefaultMinInterval          = 60 * time.Second
	DefaultPollInterval         = 2 * time.Second
	DefaultMinEntries           = 20_000
	DefaultMinHeapBytes         = 64 << 20
	DefaultIdleAllocBytesPerSec = 1 << 20
)

// Config controls the background heap trimmer. Defaults are deliberately
// conservative: only large directory loads arm a trim, and FreeOSMemory is
// rate-limited so normal browsing never pays repeated GC pauses.
type Config struct {
	Enabled              bool
	IdleDelay            time.Duration
	MinInterval          time.Duration
	PollInterval         time.Duration
	MinEntries           int
	MinHeapBytes         uint64
	IdleAllocBytesPerSec uint64
}

// DefaultConfig returns the production-safe memtrim settings.
func DefaultConfig() Config {
	return Config{
		Enabled:              true,
		IdleDelay:            DefaultIdleDelay,
		MinInterval:          DefaultMinInterval,
		PollInterval:         DefaultPollInterval,
		MinEntries:           DefaultMinEntries,
		MinHeapBytes:         DefaultMinHeapBytes,
		IdleAllocBytesPerSec: DefaultIdleAllocBytesPerSec,
	}
}

// ConfigFromEnv parses the SONAR_MEMTRIM* environment overrides.
func ConfigFromEnv() Config {
	cfg, warnings := parseConfig(os.LookupEnv)
	for _, warning := range warnings {
		log.Printf("memtrim: %s", warning)
	}
	return cfg
}

// ParseConfig resolves memtrim settings from a lookup function.
func ParseConfig(lookup func(string) (string, bool)) Config {
	cfg, _ := parseConfig(lookup)
	return cfg
}

func parseConfig(lookup func(string) (string, bool)) (Config, []string) {
	cfg := DefaultConfig()
	var warnings []string

	if raw, ok := envValue(lookup, EnvEnabled); ok {
		if enabled, valid := parseBool(raw); valid {
			cfg.Enabled = enabled
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvEnabled, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvIdleDelay); ok {
		if delay, err := time.ParseDuration(raw); err == nil && delay >= 0 {
			cfg.IdleDelay = delay
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvIdleDelay, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvMinInterval); ok {
		if interval, err := time.ParseDuration(raw); err == nil && interval >= 0 {
			cfg.MinInterval = interval
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvMinInterval, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvPollInterval); ok {
		if interval, err := time.ParseDuration(raw); err == nil && interval > 0 {
			cfg.PollInterval = interval
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvPollInterval, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvMinEntries); ok {
		if entries, err := strconv.Atoi(raw); err == nil && entries > 0 {
			cfg.MinEntries = entries
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvMinEntries, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvMinHeapMiB); ok {
		mib, err := strconv.ParseFloat(raw, 64)
		bytes := mib * float64(1<<20)
		if err == nil && bytes > 0 && bytes < float64(math.MaxUint64) {
			cfg.MinHeapBytes = uint64(bytes)
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvMinHeapMiB, raw))
		}
	}
	if raw, ok := envValue(lookup, EnvIdleAllocKBPerSec); ok {
		kb, err := strconv.ParseFloat(raw, 64)
		bytes := kb * 1024
		if err == nil && bytes > 0 && bytes < float64(math.MaxUint64) {
			cfg.IdleAllocBytesPerSec = uint64(bytes)
		} else {
			warnings = append(warnings, fmt.Sprintf("ignoring invalid %s=%q", EnvIdleAllocKBPerSec, raw))
		}
	}

	return cfg.normalized(), warnings
}

func (c Config) normalized() Config {
	def := DefaultConfig()
	if c.IdleDelay < 0 {
		c.IdleDelay = def.IdleDelay
	}
	if c.MinInterval < 0 {
		c.MinInterval = def.MinInterval
	}
	if c.PollInterval <= 0 {
		c.PollInterval = def.PollInterval
	}
	if c.MinEntries <= 0 {
		c.MinEntries = def.MinEntries
	}
	if c.MinHeapBytes == 0 {
		c.MinHeapBytes = def.MinHeapBytes
	}
	if c.IdleAllocBytesPerSec == 0 {
		c.IdleAllocBytesPerSec = def.IdleAllocBytesPerSec
	}
	return c
}

func envValue(lookup func(string) (string, bool), key string) (string, bool) {
	if lookup == nil {
		return "", false
	}
	raw, ok := lookup(key)
	if !ok {
		return "", false
	}
	raw = strings.TrimSpace(raw)
	return raw, raw != ""
}

func parseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "on", "yes":
		return true, true
	case "0", "false", "off", "no":
		return false, true
	default:
		return false, false
	}
}

// HeapSample is the subset of runtime heap metrics used by the trimmer.
type HeapSample struct {
	Live       uint64
	Held       uint64
	Released   uint64
	AllocBytes uint64
}

func (s HeapSample) normalized() HeapSample {
	if s.Held < s.Live {
		s.Held = s.Live
	}
	return s
}

type heapSampler struct {
	samples []metrics.Sample
}

func newHeapSampler() *heapSampler {
	samples := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/gc/heap/allocs:bytes"},
	}
	return &heapSampler{samples: samples}
}

func (s *heapSampler) Read() HeapSample {
	if s == nil {
		return HeapSample{}
	}
	metrics.Read(s.samples)
	live := metricUint64(s.samples[0].Value)
	unused := metricUint64(s.samples[1].Value)
	free := metricUint64(s.samples[2].Value)
	released := metricUint64(s.samples[3].Value)
	allocBytes := metricUint64(s.samples[4].Value)
	return HeapSample{
		Live:       live,
		Held:       addUint64Checked(live, unused, free),
		Released:   released,
		AllocBytes: allocBytes,
	}
}

func metricUint64(value metrics.Value) uint64 {
	if value.Kind() != metrics.KindUint64 {
		return 0
	}
	return value.Uint64()
}

func addUint64Checked(values ...uint64) uint64 {
	var total uint64
	for _, value := range values {
		if value > math.MaxUint64-total {
			return math.MaxUint64
		}
		total += value
	}
	return total
}

// Stats exposes a snapshot for tests and diagnostics.
type Stats struct {
	Enabled   bool
	Pending   bool
	Trimming  bool
	TrimCount uint64
	PeakLive  uint64
	PeakHeld  uint64
	AllocRate float64
	LastTrim  time.Time
}

// Controller observes heap high-water marks and asynchronously returns idle
// pages after large directory loads.
type Controller struct {
	cfg      Config
	now      func() time.Time
	sampleFn func() HeapSample
	trimFn   func()

	mu             sync.Mutex
	started        bool
	closed         bool
	pending        bool
	trimming       bool
	lastLoad       time.Time
	lastTrim       time.Time
	lastSampleTime time.Time
	lastAllocBytes uint64
	allocRate      float64
	peakLive       uint64
	peakHeld       uint64
	trimCount      uint64

	wakeCh chan struct{}
	stopCh chan struct{}
	doneCh chan struct{}
}

// NewController creates a disabled-or-enabled controller using runtime metrics
// and debug.FreeOSMemory.
func NewController(cfg Config) *Controller {
	sampler := newHeapSampler()
	return newController(cfg, time.Now, sampler.Read, debug.FreeOSMemory)
}

func newController(cfg Config, now func() time.Time, sampleFn func() HeapSample, trimFn func()) *Controller {
	if now == nil {
		now = time.Now
	}
	if sampleFn == nil {
		sampler := newHeapSampler()
		sampleFn = sampler.Read
	}
	if trimFn == nil {
		trimFn = debug.FreeOSMemory
	}
	return &Controller{
		cfg:      cfg.normalized(),
		now:      now,
		sampleFn: sampleFn,
		trimFn:   trimFn,
		wakeCh:   make(chan struct{}, 1),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// Start begins low-frequency heap observation in the background.
func (c *Controller) Start() {
	if c == nil || !c.cfg.Enabled {
		return
	}
	c.mu.Lock()
	if c.started || c.closed {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()
	go c.loop()
}

// Close stops background observation and waits for the worker to exit.
func (c *Controller) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	started := c.started
	c.mu.Unlock()
	close(c.stopCh)
	if started {
		<-c.doneCh
	}
}

// NotifyLargeDirectory arms the idle trim window after a large directory load.
// It never blocks the caller and coalesces bursts into one pending trim.
func (c *Controller) NotifyLargeDirectory(entries int) {
	if c == nil || !c.cfg.Enabled || entries < c.cfg.MinEntries {
		return
	}
	if c.notifyAt(c.now(), entries) {
		select {
		case c.wakeCh <- struct{}{}:
		default:
		}
	}
}

func (c *Controller) notifyAt(now time.Time, entries int) bool {
	if c == nil || !c.cfg.Enabled || entries < c.cfg.MinEntries {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return false
	}
	c.pending = true
	c.lastLoad = now
	return true
}

// Stats returns a consistent snapshot of controller state.
func (c *Controller) Stats() Stats {
	if c == nil {
		return Stats{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return Stats{
		Enabled:   c.cfg.Enabled,
		Pending:   c.pending,
		Trimming:  c.trimming,
		TrimCount: c.trimCount,
		PeakLive:  c.peakLive,
		PeakHeld:  c.peakHeld,
		AllocRate: c.allocRate,
		LastTrim:  c.lastTrim,
	}
}

func (c *Controller) loop() {
	defer close(c.doneCh)
	ticker := time.NewTicker(c.cfg.PollInterval)
	defer ticker.Stop()

	c.check()
	for {
		select {
		case <-c.stopCh:
			return
		case <-c.wakeCh:
			c.check()
		case <-ticker.C:
			c.check()
		}
	}
}

func (c *Controller) check() {
	now := c.now()
	c.observeAt(now, c.sampleFn())
	c.maybeTrimAt(now)
}

func (c *Controller) observeAt(now time.Time, sample HeapSample) {
	sample = sample.normalized()
	c.mu.Lock()
	if !c.lastSampleTime.IsZero() && now.After(c.lastSampleTime) {
		var allocated uint64
		if sample.AllocBytes >= c.lastAllocBytes {
			allocated = sample.AllocBytes - c.lastAllocBytes
		}
		c.allocRate = float64(allocated) / now.Sub(c.lastSampleTime).Seconds()
	}
	c.lastSampleTime = now
	c.lastAllocBytes = sample.AllocBytes
	if sample.Live > c.peakLive {
		c.peakLive = sample.Live
	}
	if sample.Held > c.peakHeld {
		c.peakHeld = sample.Held
	}
	c.mu.Unlock()
}

func (c *Controller) maybeTrimAt(now time.Time) bool {
	c.mu.Lock()
	if c.closed || !c.cfg.Enabled || !c.pending || c.trimming {
		c.mu.Unlock()
		return false
	}
	if now.Sub(c.lastLoad) < c.cfg.IdleDelay {
		c.mu.Unlock()
		return false
	}
	if !c.lastTrim.IsZero() && now.Sub(c.lastTrim) < c.cfg.MinInterval {
		c.mu.Unlock()
		return false
	}
	if c.peakHeld < c.cfg.MinHeapBytes {
		c.mu.Unlock()
		return false
	}
	if c.allocRate > float64(c.cfg.IdleAllocBytesPerSec) {
		c.mu.Unlock()
		return false
	}

	c.pending = false
	c.trimming = true
	c.lastTrim = now
	c.trimCount++
	c.mu.Unlock()

	c.trimFn()

	c.mu.Lock()
	c.trimming = false
	c.peakLive = 0
	c.peakHeld = 0
	c.mu.Unlock()
	return true
}
