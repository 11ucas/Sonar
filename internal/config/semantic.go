package config

import (
	"net/url"
	"strings"
	"time"
)

// Semantic embedding provider names.
const (
	SemanticProviderOllama           = "ollama"
	SemanticProviderOpenAICompatible = "openai_compatible"
)

// Semantic default endpoints/models. Sonar never bundles model weights; the
// configured external service performs all embedding work.
const (
	DefaultSemanticOllamaEndpoint   = "http://127.0.0.1:11434"
	DefaultSemanticOllamaModel      = "nomic-embed-text"
	DefaultSemanticOpenAIEndpoint   = "https://api.openai.com"
	DefaultSemanticOpenAIModel      = "text-embedding-3-small"
	DefaultSemanticTimeoutMs        = 30000
	DefaultSemanticChunkSize        = 1200
	DefaultSemanticChunkOverlap     = 200
	DefaultSemanticMaxFilesPerRun   = 200
	DefaultSemanticMaxChunksPerRun  = 512
	DefaultSemanticMaxBytesPerRun   = int64(32 << 20)
	DefaultSemanticThrottleMs       = 100
)

// SemanticConfig configures optional semantic content search. It is disabled by
// default and never talks to the network until explicitly enabled.
type SemanticConfig struct {
	Enabled         bool   `toml:"enabled" json:"enabled"`
	Provider        string `toml:"provider,omitempty" json:"provider"`
	Endpoint        string `toml:"endpoint,omitempty" json:"endpoint"`
	Model           string `toml:"model,omitempty" json:"model"`
	APIKey          string `toml:"api_key,omitempty" json:"api_key,omitempty"`
	TimeoutMs       int    `toml:"timeout_ms,omitempty" json:"timeout_ms"`
	ChunkSize       int    `toml:"chunk_size,omitempty" json:"chunk_size"`
	ChunkOverlap    int    `toml:"chunk_overlap,omitempty" json:"chunk_overlap"`
	MaxFilesPerRun  int    `toml:"max_files_per_run,omitempty" json:"max_files_per_run"`
	MaxChunksPerRun int    `toml:"max_chunks_per_run,omitempty" json:"max_chunks_per_run"`
	MaxBytesPerRun  int64  `toml:"max_bytes_per_run,omitempty" json:"max_bytes_per_run"`
	ThrottleMs      int    `toml:"throttle_ms,omitempty" json:"throttle_ms"`
}

// DefaultSemanticConfig returns safe defaults: disabled, local Ollama, no API key.
func DefaultSemanticConfig() SemanticConfig {
	return SemanticConfig{
		Enabled:         false,
		Provider:        SemanticProviderOllama,
		Endpoint:        DefaultSemanticOllamaEndpoint,
		Model:           DefaultSemanticOllamaModel,
		TimeoutMs:       DefaultSemanticTimeoutMs,
		ChunkSize:       DefaultSemanticChunkSize,
		ChunkOverlap:    DefaultSemanticChunkOverlap,
		MaxFilesPerRun:  DefaultSemanticMaxFilesPerRun,
		MaxChunksPerRun: DefaultSemanticMaxChunksPerRun,
		MaxBytesPerRun:  DefaultSemanticMaxBytesPerRun,
		ThrottleMs:      DefaultSemanticThrottleMs,
	}
}

// NormalizeSemanticProvider canonicalizes provider names and falls back to Ollama.
func NormalizeSemanticProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case SemanticProviderOpenAICompatible, "openai-compatible", "openai":
		return SemanticProviderOpenAICompatible
	default:
		return SemanticProviderOllama
	}
}

func defaultSemanticEndpoint(provider string) string {
	if provider == SemanticProviderOpenAICompatible {
		return DefaultSemanticOpenAIEndpoint
	}
	return DefaultSemanticOllamaEndpoint
}

func defaultSemanticModel(provider string) string {
	if provider == SemanticProviderOpenAICompatible {
		return DefaultSemanticOpenAIModel
	}
	return DefaultSemanticOllamaModel
}

// NormalizeSemanticEndpoint trims whitespace/trailing slashes and accepts only
// absolute http(s) endpoints. Invalid input falls back to the provider default.
func NormalizeSemanticEndpoint(raw, provider string) string {
	candidate := strings.TrimRight(strings.TrimSpace(raw), "/")
	if candidate == "" {
		return defaultSemanticEndpoint(provider)
	}
	u, err := url.Parse(candidate)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return defaultSemanticEndpoint(provider)
	}
	return candidate
}

// NormalizeSemanticConfig returns a canonical, bounded copy of cfg. It never
// enables semantic search implicitly and never contacts a network service.
func NormalizeSemanticConfig(cfg SemanticConfig) SemanticConfig {
	out := cfg
	out.Provider = NormalizeSemanticProvider(cfg.Provider)
	out.Endpoint = NormalizeSemanticEndpoint(cfg.Endpoint, out.Provider)
	out.Model = strings.TrimSpace(cfg.Model)
	if out.Model == "" {
		out.Model = defaultSemanticModel(out.Provider)
	}
	out.APIKey = strings.TrimSpace(cfg.APIKey)

	if out.TimeoutMs <= 0 {
		out.TimeoutMs = DefaultSemanticTimeoutMs
	} else if out.TimeoutMs > 300000 {
		out.TimeoutMs = 300000
	}

	if cfg.ChunkSize <= 0 {
		out.ChunkSize = DefaultSemanticChunkSize
		if cfg.ChunkOverlap <= 0 {
			out.ChunkOverlap = DefaultSemanticChunkOverlap
		}
	}
	if out.ChunkSize > 32000 {
		out.ChunkSize = 32000
	}
	if out.ChunkOverlap < 0 {
		out.ChunkOverlap = 0
	}
	if out.ChunkOverlap >= out.ChunkSize {
		out.ChunkOverlap = out.ChunkSize / 4
	}

	if out.MaxFilesPerRun <= 0 {
		out.MaxFilesPerRun = DefaultSemanticMaxFilesPerRun
	} else if out.MaxFilesPerRun > 100000 {
		out.MaxFilesPerRun = 100000
	}
	if out.MaxChunksPerRun <= 0 {
		out.MaxChunksPerRun = DefaultSemanticMaxChunksPerRun
	} else if out.MaxChunksPerRun > 100000 {
		out.MaxChunksPerRun = 100000
	}
	if out.MaxBytesPerRun <= 0 {
		out.MaxBytesPerRun = DefaultSemanticMaxBytesPerRun
	} else if out.MaxBytesPerRun > 1<<40 {
		out.MaxBytesPerRun = 1 << 40
	}
	if out.ThrottleMs < 0 {
		out.ThrottleMs = 0
	} else if out.ThrottleMs > 60000 {
		out.ThrottleMs = 60000
	}
	return out
}

// EffectiveTimeout returns the configured embedding request timeout.
func (c SemanticConfig) EffectiveTimeout() time.Duration {
	ms := NormalizeSemanticConfig(c).TimeoutMs
	return time.Duration(ms) * time.Millisecond
}

// EffectiveThrottle returns the delay inserted between embedding requests.
func (c SemanticConfig) EffectiveThrottle() time.Duration {
	ms := NormalizeSemanticConfig(c).ThrottleMs
	return time.Duration(ms) * time.Millisecond
}
