package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultSemanticConfigIsDisabledAndSafe(t *testing.T) {
	cfg := Default()
	if cfg.Semantic.Enabled {
		t.Fatal("semantic search must default to disabled")
	}
	if cfg.Semantic.Provider != SemanticProviderOllama {
		t.Fatalf("provider = %q, want ollama", cfg.Semantic.Provider)
	}
	if cfg.Semantic.Endpoint != DefaultSemanticOllamaEndpoint {
		t.Fatalf("endpoint = %q", cfg.Semantic.Endpoint)
	}
	if cfg.Semantic.Model == "" || cfg.Semantic.APIKey != "" {
		t.Fatalf("unexpected defaults: %+v", cfg.Semantic)
	}
	if cfg.Semantic.TimeoutMs <= 0 || cfg.Semantic.ChunkSize <= 0 || cfg.Semantic.ChunkOverlap < 0 ||
		cfg.Semantic.MaxChunksPerRun <= 0 || cfg.Semantic.MaxBytesPerRun <= 0 || cfg.Semantic.MaxFilesPerRun <= 0 {
		t.Fatalf("budgets must have positive defaults: %+v", cfg.Semantic)
	}
}

func TestNormalizeSemanticConfig(t *testing.T) {
	got := NormalizeSemanticConfig(SemanticConfig{
		Enabled:         true,
		Provider:        " OpenAI-Compatible ",
		Endpoint:        " https://embed.example.com/v1/// ",
		Model:           "  my-model  ",
		APIKey:          "  secret  ",
		TimeoutMs:       9999999,
		ChunkSize:       100,
		ChunkOverlap:    200,
		MaxFilesPerRun:  -1,
		MaxChunksPerRun: 2,
		MaxBytesPerRun:  128,
		ThrottleMs:      -5,
	})
	if got.Provider != SemanticProviderOpenAICompatible {
		t.Fatalf("provider = %q", got.Provider)
	}
	if got.Endpoint != "https://embed.example.com/v1" {
		t.Fatalf("endpoint = %q", got.Endpoint)
	}
	if got.Model != "my-model" || got.APIKey != "secret" {
		t.Fatalf("model/key = %q/%q", got.Model, got.APIKey)
	}
	if got.TimeoutMs != 300000 || got.MaxFilesPerRun != DefaultSemanticMaxFilesPerRun {
		t.Fatalf("bounds not applied: %+v", got)
	}
	if got.ChunkOverlap >= got.ChunkSize || got.ChunkOverlap != 25 {
		t.Fatalf("overlap = %d, chunk = %d", got.ChunkOverlap, got.ChunkSize)
	}
	if got.MaxChunksPerRun != 2 || got.MaxBytesPerRun != 128 || got.ThrottleMs != 0 {
		t.Fatalf("small budgets should be preserved and negative throttle clamped: %+v", got)
	}

	bad := NormalizeSemanticConfig(SemanticConfig{
		Provider: "unknown",
		Endpoint: "file:///etc/passwd",
		Model:    " ",
	})
	if bad.Provider != SemanticProviderOllama || bad.Endpoint != DefaultSemanticOllamaEndpoint || bad.Model != DefaultSemanticOllamaModel {
		t.Fatalf("invalid endpoint/provider not reset: %+v", bad)
	}
	if bad.Enabled {
		t.Fatal("normalization must not enable semantic search")
	}
	badURL := NormalizeSemanticConfig(SemanticConfig{Provider: SemanticProviderOpenAICompatible, Endpoint: "not a url"})
	if badURL.Endpoint != DefaultSemanticOpenAIEndpoint || badURL.Model != DefaultSemanticOpenAIModel {
		t.Fatalf("bad openai endpoint not reset: %+v", badURL)
	}
	if d := badURL.EffectiveTimeout(); d <= 0 {
		t.Fatalf("effective timeout = %v", d)
	}
}

func TestSemanticConfigTOMLRoundTripAndJSON(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Semantic = SemanticConfig{
		Enabled:         true,
		Provider:        SemanticProviderOpenAICompatible,
		Endpoint:        "http://127.0.0.1:8080/v1",
		Model:           "bge-m3",
		APIKey:          "sk-test",
		TimeoutMs:       1500,
		ChunkSize:       600,
		ChunkOverlap:    80,
		MaxFilesPerRun:  10,
		MaxChunksPerRun: 20,
		MaxBytesPerRun:  4096,
		ThrottleMs:      5,
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(ConfigDir(), "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[semantic]") {
		t.Fatalf("semantic section missing:\n%s", raw)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Semantic != cfg.Semantic {
		t.Fatalf("roundtrip mismatch:\n got %+v\nwant %+v", loaded.Semantic, cfg.Semantic)
	}

	withoutKey := loaded.Semantic
	withoutKey.APIKey = ""
	data, err := json.Marshal(withoutKey)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "api_key") {
		t.Fatalf("empty api_key should be omitted from JSON: %s", data)
	}
	data, err = json.Marshal(loaded.Semantic)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "openai_compatible") || !strings.Contains(string(data), "max_chunks_per_run") {
		t.Fatalf("unexpected JSON tags: %s", data)
	}
}

func TestLoadSemanticConfigDisabledByDefaultAndNormalized(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := []byte(`[semantic]
provider = "openai-compatible"
endpoint = "ftp://bad"
chunk_size = 40
chunk_overlap = 40
timeout_ms = -3
`)
	if err := os.WriteFile(filepath.Join(ConfigDir(), "config.toml"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Semantic.Enabled {
		t.Fatal("omitted enabled must stay false")
	}
	if cfg.Semantic.Provider != SemanticProviderOpenAICompatible || cfg.Semantic.Endpoint != DefaultSemanticOpenAIEndpoint {
		t.Fatalf("unexpected normalized semantic config: %+v", cfg.Semantic)
	}
	if cfg.Semantic.ChunkOverlap >= cfg.Semantic.ChunkSize || cfg.Semantic.TimeoutMs != DefaultSemanticTimeoutMs {
		t.Fatalf("chunk/timeout not normalized: %+v", cfg.Semantic)
	}
}
