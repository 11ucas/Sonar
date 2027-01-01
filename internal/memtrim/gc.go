package memtrim

import (
	"fmt"
	"log"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

const (
	// DefaultGOGC keeps the live heap target tighter than the Go default while
	// avoiding the CPU overhead of an aggressive collection cadence.
	DefaultGOGC = 75

	EnvGOGC       = "SONAR_GOGC"
	EnvGOMEMLIMIT = "SONAR_GOMEMLIMIT"
)

// GCConfig reports the runtime GC settings resolved at startup.
type GCConfig struct {
	Percent            int
	PercentApplied     bool
	MemoryLimitBytes   int64
	MemoryLimitApplied bool
	Source             string
}

type gcAppliers struct {
	setPercent     func(int) int
	setMemoryLimit func(int64) int64
}

// ConfigureGC applies Sonar's default GC target unless the standard GOGC
// environment variable is set. SONAR_GOGC and SONAR_GOMEMLIMIT take precedence
// and allow explicit per-process overrides.
func ConfigureGC() GCConfig {
	return configureGC(os.LookupEnv, gcAppliers{
		setPercent:     debug.SetGCPercent,
		setMemoryLimit: debug.SetMemoryLimit,
	})
}

func configureGC(lookup func(string) (string, bool), appliers gcAppliers) GCConfig {
	cfg := GCConfig{Percent: DefaultGOGC, Source: "default"}
	appliedPercent := false

	if raw, ok := lookup(EnvGOGC); ok && strings.TrimSpace(raw) != "" {
		if percent, err := parseGCPercent(raw); err == nil {
			appliers.setPercent(percent)
			cfg.Percent = percent
			cfg.PercentApplied = true
			cfg.Source = EnvGOGC
			appliedPercent = true
		} else {
			log.Printf("runtime gc: ignoring invalid %s=%q: %v", EnvGOGC, raw, err)
		}
	}

	if !appliedPercent {
		if raw, ok := lookup("GOGC"); ok && strings.TrimSpace(raw) != "" {
			// The Go runtime already applied GOGC during process initialization.
			cfg.Source = "GOGC"
			if percent, err := parseGCPercent(raw); err == nil {
				cfg.Percent = percent
			} else {
				log.Printf("runtime gc: leaving invalid GOGC=%q to the Go runtime", raw)
			}
		} else {
			appliers.setPercent(DefaultGOGC)
			cfg.Percent = DefaultGOGC
			cfg.PercentApplied = true
		}
	}

	if raw, ok := lookup(EnvGOMEMLIMIT); ok && strings.TrimSpace(raw) != "" {
		if limit, err := parseByteSize(raw); err == nil {
			appliers.setMemoryLimit(limit)
			cfg.MemoryLimitBytes = limit
			cfg.MemoryLimitApplied = true
			cfg.Source += "+" + EnvGOMEMLIMIT
		} else {
			log.Printf("runtime gc: ignoring invalid %s=%q: %v", EnvGOMEMLIMIT, raw, err)
		}
	}

	return cfg
}

func parseGCPercent(raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if strings.EqualFold(value, "off") {
		return -1, nil
	}
	percent, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("must be an integer or off")
	}
	if percent < -1 {
		return 0, fmt.Errorf("must be -1 or greater")
	}
	return percent, nil
}

func parseByteSize(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, fmt.Errorf("size is empty")
	}
	if strings.EqualFold(value, "off") {
		return math.MaxInt64, nil
	}

	upper := strings.ToUpper(value)
	type unit struct {
		suffix string
		scale  float64
	}
	units := []unit{
		{"TIB", 1 << 40},
		{"GIB", 1 << 30},
		{"MIB", 1 << 20},
		{"KIB", 1 << 10},
		{"TB", 1e12},
		{"GB", 1e9},
		{"MB", 1e6},
		{"KB", 1e3},
		{"B", 1},
	}

	scale := float64(1)
	number := upper
	for _, candidate := range units {
		if strings.HasSuffix(upper, candidate.suffix) {
			scale = candidate.scale
			number = strings.TrimSpace(strings.TrimSuffix(upper, candidate.suffix))
			break
		}
	}
	if number == "" {
		return 0, fmt.Errorf("size has no numeric value")
	}
	n, err := strconv.ParseFloat(number, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 {
		return 0, fmt.Errorf("invalid size %q", raw)
	}
	bytes := n * scale
	if math.IsInf(bytes, 0) || bytes >= float64(math.MaxInt64) {
		return 0, fmt.Errorf("size %q exceeds int64", raw)
	}
	return int64(bytes), nil
}
