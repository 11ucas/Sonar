// Package mountfs implements the OS-agnostic virtual filesystem core used
// by Sonar's native disk mounts.
package mountfs

import "time"

// Config bounds metadata caching, chunk caching, request concurrency and
// provider retry behavior for one mounted filesystem.
//
// Use DefaultConfig and override individual fields; a completely zero Config
// also falls back to DefaultConfig in New.
type Config struct {
	// MetaTTL controls how long directory listings and stat results are reused.
	// A non-positive TTL disables metadata caching.
	MetaTTL time.Duration
	// MaxMetaEntries and MaxMetaBytes bound the combined metadata/directory
	// cache. A non-positive value disables metadata caching.
	MaxMetaEntries int
	MaxMetaBytes   int64

	// ChunkSize is the read-cache block size. MaxChunkBytes bounds the shared
	// chunk cache; a non-positive value disables caching chunks in memory.
	ChunkSize     int64
	MaxChunkBytes int64

	// ReadAheadChunks triggers asynchronous sequential read-ahead after a
	// contiguous read. Zero disables read-ahead.
	ReadAheadChunks int
	// MaxConcurrent caps simultaneous provider operations (including prefetch).
	MaxConcurrent int
	// OpTimeout bounds one provider operation attempt; zero disables timeouts.
	OpTimeout time.Duration
	// MaxRetries is the number of retries after the first transient failure.
	MaxRetries int
	// RetryBackoff is the delay before each retry.
	RetryBackoff time.Duration

	// StagingQuotaBytes bounds the local write staging cache. Zero or negative
	// means unlimited; DefaultConfig sets 1 GiB.
	StagingQuotaBytes int64
}

// DefaultConfig returns conservative defaults sized to keep one mount under
// roughly 64 MiB of cache memory.
func DefaultConfig() Config {
	return Config{
		MetaTTL:           5 * time.Second,
		MaxMetaEntries:    4096,
		MaxMetaBytes:      16 << 20,
		ChunkSize:         2 << 20,
		MaxChunkBytes:     48 << 20,
		ReadAheadChunks:   2,
		MaxConcurrent:     4,
		OpTimeout:         30 * time.Second,
		MaxRetries:        2,
		RetryBackoff:      150 * time.Millisecond,
		StagingQuotaBytes: 1 << 30,
	}
}

func normalizeConfig(cfg Config) Config {
	if cfg == (Config{}) {
		return DefaultConfig()
	}
	if cfg.ChunkSize <= 0 {
		cfg.ChunkSize = DefaultConfig().ChunkSize
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = DefaultConfig().MaxConcurrent
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.ReadAheadChunks < 0 {
		cfg.ReadAheadChunks = 0
	}
	if cfg.RetryBackoff < 0 {
		cfg.RetryBackoff = 0
	}
	if cfg.StagingQuotaBytes < 0 {
		cfg.StagingQuotaBytes = 0
	}
	return cfg
}
