// Package compare implements a read-only, provider-agnostic comparison engine.
// It recursively aligns two roots identified by Side (host + path) and reports
// per-entry differences with hash confidence. It never writes to either side
// and does not depend on local filesystem paths or UI state.
package compare

import (
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// DefaultConcurrency is used when Options.Concurrency is not positive.
const DefaultConcurrency = 8

// Side identifies one comparison root on a provider host.
type Side struct {
	HostID provider.HostID `json:"hostId"`
	Path   string          `json:"path"`
}

// Resolver resolves a HostID to a FileProvider.
type Resolver interface {
	Resolve(provider.HostID) (provider.FileProvider, error)
}

// ResolverFunc adapts a function to Resolver.
type ResolverFunc func(provider.HostID) (provider.FileProvider, error)

// Resolve implements Resolver.
func (f ResolverFunc) Resolve(id provider.HostID) (provider.FileProvider, error) {
	if f == nil {
		return nil, fmt.Errorf("compare: no provider resolver for host %q", id)
	}
	return f(id)
}

// RegistryResolver adapts a provider.Registry to Resolver.
type RegistryResolver struct {
	Registry *provider.Registry
}

// Resolve implements Resolver.
func (r RegistryResolver) Resolve(id provider.HostID) (provider.FileProvider, error) {
	if r.Registry == nil {
		return nil, fmt.Errorf("compare: no provider registry to resolve host %q", id)
	}
	p, ok := r.Registry.Get(id)
	if !ok || p == nil {
		return nil, fmt.Errorf("compare: provider host %q not found", id)
	}
	return p, nil
}

// FromRegistry returns a Resolver backed by reg.
func FromRegistry(reg *provider.Registry) Resolver {
	return RegistryResolver{Registry: reg}
}

// BaselineEntry describes the previously agreed common state of one relative
// path. Hash carries the baseline digest when available; Entry supplies
// fallback size+mtime metadata for weak baseline comparisons.
type BaselineEntry struct {
	Hash  *provider.HashResult `json:"hash,omitempty"`
	Entry *provider.Entry      `json:"entry,omitempty"`
}

// Options configures a comparison. The zero value is valid but compares only
// direct children and skips content hashing; DefaultOptions returns the
// recommended configuration.
type Options struct {
	// Recursive descends into subdirectories when true.
	Recursive bool `json:"recursive"`
	// Concurrency bounds in-flight provider hash calls. Values <= 0 use
	// DefaultConcurrency.
	Concurrency int `json:"concurrency,omitempty"`
	// Include restricts files to those matching at least one rule. Directories
	// are still traversed so nested matching files can be found.
	Include []Rule `json:"include,omitempty"`
	// Exclude removes matching files and prunes matching directories.
	Exclude []Rule `json:"exclude,omitempty"`
	// Hash requests content hashing. When false, or when a provider cannot
	// hash, comparison degrades to weak size+mtime confidence with a reason.
	Hash bool `json:"hash"`
	// Timeout bounds the whole comparison. Zero means no extra timeout beyond
	// the caller's context.
	Timeout time.Duration `json:"timeout,omitempty"`
	// Baseline optionally maps slash-separated relative paths to their last
	// known common state. When both sides changed from the baseline and still
	// differ, the item is classified as Conflict.
	Baseline map[string]BaselineEntry `json:"baseline,omitempty"`
}

// DefaultOptions returns recursive comparison with content hashing and the
// default concurrency limit enabled.
func DefaultOptions() Options {
	return Options{
		Recursive:   true,
		Concurrency: DefaultConcurrency,
		Hash:        true,
	}
}

// Category classifies one aligned relative path.
type Category string

const (
	Identical      Category = "identical"
	IdenticalWeak  Category = "identical-weak"
	LeftOnly       Category = "left-only"
	RightOnly      Category = "right-only"
	TypeMismatch   Category = "type-mismatch"
	ModifiedStrong Category = "modified-strong"
	ModifiedWeak   Category = "modified-weak"
	Conflict       Category = "conflict"
)

// Item is one comparison result row. Structural items (left/right only and
// type mismatch) have a nil Hash; paired file items carry both hashes and the
// normalized comparison outcome.
type Item struct {
	RelPath      string                   `json:"relPath"`
	Category     Category                 `json:"category"`
	Confidence   provider.HashConfidence  `json:"confidence,omitempty"`
	Left         *provider.Entry          `json:"left,omitempty"`
	Right        *provider.Entry          `json:"right,omitempty"`
	LeftHash     *provider.HashResult     `json:"leftHash,omitempty"`
	RightHash    *provider.HashResult     `json:"rightHash,omitempty"`
	Hash         *provider.HashComparison `json:"hash,omitempty"`
	Reason       string                   `json:"reason,omitempty"`
	Baseline     *provider.HashResult     `json:"baseline,omitempty"`
	LeftChanged  bool                     `json:"leftChanged,omitempty"`
	RightChanged bool                     `json:"rightChanged,omitempty"`
}

// Issue records a non-fatal traversal error for one side. Root resolution and
// root read failures are returned as Compare errors instead; nested directory
// read failures are surfaced here so the rest of the comparison can complete.
type Issue struct {
	RelPath   string `json:"relPath"`
	Side      string `json:"side"`
	Operation string `json:"operation"`
	Path      string `json:"path"`
	Message   string `json:"message"`
}

// Summary counts items by category.
type Summary struct {
	Total          int `json:"total"`
	Identical      int `json:"identical"`
	IdenticalWeak  int `json:"identicalWeak"`
	LeftOnly       int `json:"leftOnly"`
	RightOnly      int `json:"rightOnly"`
	TypeMismatch   int `json:"typeMismatch"`
	ModifiedStrong int `json:"modifiedStrong"`
	ModifiedWeak   int `json:"modifiedWeak"`
	Conflict       int `json:"conflict"`
}

// Result is the complete output of one comparison.
type Result struct {
	Left    Side    `json:"left"`
	Right   Side    `json:"right"`
	Items   []Item  `json:"items"`
	Errors  []Issue `json:"errors,omitempty"`
	Summary Summary `json:"summary"`
}

func summarize(items []Item) Summary {
	var s Summary
	for _, item := range items {
		s.Total++
		switch item.Category {
		case Identical:
			s.Identical++
		case IdenticalWeak:
			s.IdenticalWeak++
		case LeftOnly:
			s.LeftOnly++
		case RightOnly:
			s.RightOnly++
		case TypeMismatch:
			s.TypeMismatch++
		case ModifiedStrong:
			s.ModifiedStrong++
		case ModifiedWeak:
			s.ModifiedWeak++
		case Conflict:
			s.Conflict++
		}
	}
	return s
}
