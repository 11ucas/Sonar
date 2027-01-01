package memtrim

import (
	"math"
	"testing"
)

func mapLookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func testGCAppliers(percents *[]int, limits *[]int64) gcAppliers {
	return gcAppliers{
		setPercent: func(percent int) int {
			*percents = append(*percents, percent)
			return 100
		},
		setMemoryLimit: func(limit int64) int64 {
			*limits = append(*limits, limit)
			return math.MaxInt64
		},
	}
}

func TestConfigureGCDefaultsTo75(t *testing.T) {
	var percents []int
	var limits []int64
	cfg := configureGC(mapLookup(nil), testGCAppliers(&percents, &limits))

	if cfg.Percent != DefaultGOGC || !cfg.PercentApplied || cfg.Source != "default" {
		t.Fatalf("unexpected default GC config: %+v", cfg)
	}
	if len(percents) != 1 || percents[0] != DefaultGOGC {
		t.Fatalf("SetGCPercent calls = %v, want [%d]", percents, DefaultGOGC)
	}
	if len(limits) != 0 {
		t.Fatalf("unexpected SetMemoryLimit calls: %v", limits)
	}
}

func TestConfigureGCHonorsStandardGOGC(t *testing.T) {
	var percents []int
	var limits []int64
	cfg := configureGC(mapLookup(map[string]string{"GOGC": "120"}), testGCAppliers(&percents, &limits))

	if cfg.Percent != 120 || cfg.PercentApplied || cfg.Source != "GOGC" {
		t.Fatalf("unexpected GOGC config: %+v", cfg)
	}
	if len(percents) != 0 {
		t.Fatalf("GOGC should be left to the Go runtime, got SetGCPercent calls %v", percents)
	}
}

func TestConfigureGCSonarOverrideWins(t *testing.T) {
	var percents []int
	var limits []int64
	cfg := configureGC(mapLookup(map[string]string{
		"GOGC":  "120",
		EnvGOGC: "90",
	}), testGCAppliers(&percents, &limits))

	if cfg.Percent != 90 || !cfg.PercentApplied || cfg.Source != EnvGOGC {
		t.Fatalf("unexpected override config: %+v", cfg)
	}
	if len(percents) != 1 || percents[0] != 90 {
		t.Fatalf("SetGCPercent calls = %v, want [90]", percents)
	}
}

func TestConfigureGCOffAndInvalidOverride(t *testing.T) {
	var percents []int
	var limits []int64
	off := configureGC(mapLookup(map[string]string{EnvGOGC: "off"}), testGCAppliers(&percents, &limits))
	if off.Percent != -1 || !off.PercentApplied {
		t.Fatalf("off override = %+v, want percent -1 applied", off)
	}
	if len(percents) != 1 || percents[0] != -1 {
		t.Fatalf("SetGCPercent calls = %v, want [-1]", percents)
	}

	percents = nil
	fallback := configureGC(mapLookup(map[string]string{
		EnvGOGC: "not-a-number",
		"GOGC":  "130",
	}), testGCAppliers(&percents, &limits))
	if fallback.Percent != 130 || fallback.PercentApplied || fallback.Source != "GOGC" {
		t.Fatalf("invalid override should fall back to GOGC: %+v", fallback)
	}
	if len(percents) != 0 {
		t.Fatalf("invalid override should not call SetGCPercent, got %v", percents)
	}
}

func TestConfigureGCMemoryLimitOverride(t *testing.T) {
	var percents []int
	var limits []int64
	cfg := configureGC(mapLookup(map[string]string{EnvGOMEMLIMIT: "256MiB"}), testGCAppliers(&percents, &limits))

	if !cfg.MemoryLimitApplied || cfg.MemoryLimitBytes != 256<<20 {
		t.Fatalf("unexpected memory limit config: %+v", cfg)
	}
	if cfg.Source != "default+"+EnvGOMEMLIMIT {
		t.Fatalf("source = %q", cfg.Source)
	}
	if len(limits) != 1 || limits[0] != 256<<20 {
		t.Fatalf("SetMemoryLimit calls = %v, want [%d]", limits, 256<<20)
	}
}

func TestParseByteSize(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		ok   bool
	}{
		{"64MiB", 64 << 20, true},
		{"1.5GiB", 1610612736, true},
		{"512MB", 512_000_000, true},
		{"4096", 4096, true},
		{"off", math.MaxInt64, true},
		{"", 0, false},
		{"abc", 0, false},
		{"-1MiB", 0, false},
		{"1XB", 0, false},
	}
	for _, tc := range tests {
		got, err := parseByteSize(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("parseByteSize(%q) = %d, %v; want %d", tc.in, got, err, tc.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("parseByteSize(%q) = %d, nil; want error", tc.in, got)
		}
	}
}
