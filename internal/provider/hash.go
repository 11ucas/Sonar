package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Hash algorithm identifiers used by HashResult.
const (
	HashAlgorithmSHA256    = "sha256"
	HashAlgorithmSHA1      = "sha1"
	HashAlgorithmMD5       = "md5"
	HashAlgorithmSHA512    = "sha512"
	HashAlgorithmCRC32     = "crc32"
	HashAlgorithmCRC32C    = "crc32c"
	HashAlgorithmCRC64NVME = "crc64nvme"

	// HashAlgorithmSizeMtime identifies a weak comparison result that only
	// carries file size and modification time instead of content bytes.
	HashAlgorithmSizeMtime = "size+mtime"
)

// HashConfidence describes how trustworthy a HashResult is for equality checks.
type HashConfidence string

const (
	// HashConfidenceStrong means the digest is derived from the file content.
	HashConfidenceStrong HashConfidence = "strong"
	// HashConfidenceWeak means only size+mtime metadata could be compared.
	HashConfidenceWeak HashConfidence = "weak"
)

// ErrHashUnavailable reports that a provider recognizes the hash request but
// cannot compute a content digest. Callers should fall back to weak comparison.
var ErrHashUnavailable = errors.New("provider: content hash unavailable")

// HashResult is the provider-neutral result consumed by Compare/Apply.
type HashResult struct {
	Algorithm  string         `json:"algorithm"`
	Digest     string         `json:"digest,omitempty"`
	Size       int64          `json:"size"`
	ModTime    time.Time      `json:"modTime,omitzero"`
	Confidence HashConfidence `json:"confidence"`
	Reason     string         `json:"reason,omitempty"`
}

// Strong reports whether the result carries a content-derived digest.
func (r HashResult) Strong() bool {
	return r.Confidence == HashConfidenceStrong && strings.TrimSpace(r.Digest) != ""
}

// Weak reports whether the result can only be used for size+mtime comparison.
func (r HashResult) Weak() bool { return !r.Strong() }

// Hasher is an optional FileProvider capability for computing a content digest.
// Implementations should return a weak HashResult (with Reason set) when the
// provider is known to lack content hashing, or ErrHashUnavailable when the
// caller should fall back to weak comparison via Stat.
type Hasher interface {
	Hash(ctx context.Context, path string) (HashResult, error)
}

// BatchHasher is optionally implemented by providers that can compute hashes
// for multiple paths in one remote round trip (for example SSH sha256sum).
type BatchHasher interface {
	HashMany(ctx context.Context, paths []string) (map[string]HashResult, error)
}

// HasherFor returns the optional Hasher implementation of p, if any.
func HasherFor(p FileProvider) (Hasher, bool) {
	if p == nil {
		return nil, false
	}
	h, ok := p.(Hasher)
	if !ok || h == nil {
		return nil, false
	}
	return h, true
}

// SupportsHash reports whether p implements the optional Hasher capability.
func SupportsHash(p FileProvider) bool {
	_, ok := HasherFor(p)
	return ok
}

// HashFile computes a content hash when the provider supports it and otherwise
// falls back to a weak size+mtime result with a descriptive reason. Context
// cancellation, missing files and transport failures are returned as errors;
// capability gaps such as a multipart ETag remain non-fatal weak results.
func HashFile(ctx context.Context, p FileProvider, path string) (HashResult, error) {
	if p == nil {
		return HashResult{}, errors.New("provider: nil file provider")
	}
	if err := ctx.Err(); err != nil {
		return HashResult{}, err
	}
	if h, ok := HasherFor(p); ok {
		res, err := h.Hash(ctx, path)
		if err == nil {
			return normalizeHashResult(res), nil
		}
		if !errors.Is(err, ErrHashUnavailable) && !errors.Is(err, ErrUnsupported) {
			return HashResult{}, err
		}
		reason := strings.TrimSpace(err.Error())
		if reason == "" {
			reason = "provider content hash unavailable"
		}
		return weakHashForPath(ctx, p, path, reason)
	}
	return weakHashForPath(ctx, p, path, fmt.Sprintf("%s provider does not support content hashing", providerKind(p)))
}

// HashFiles computes hashes for several paths, using BatchHasher when available
// and falling back to per-path HashFile otherwise.
func HashFiles(ctx context.Context, p FileProvider, paths []string) (map[string]HashResult, error) {
	if p == nil {
		return nil, errors.New("provider: nil file provider")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make(map[string]HashResult, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	if bh, ok := p.(BatchHasher); ok && bh != nil {
		results, err := bh.HashMany(ctx, paths)
		if err == nil {
			for path, res := range results {
				out[path] = normalizeHashResult(res)
			}
			return out, nil
		}
		if !errors.Is(err, ErrHashUnavailable) && !errors.Is(err, ErrUnsupported) {
			return nil, err
		}
	}
	for _, path := range paths {
		res, err := HashFile(ctx, p, path)
		if err != nil {
			return nil, err
		}
		out[path] = res
	}
	return out, nil
}

// WeakHash builds a size+mtime HashResult from an already-known Entry.
func WeakHash(entry Entry, reason string) HashResult {
	if strings.TrimSpace(reason) == "" {
		reason = "content hash unavailable; using size+mtime"
	}
	return HashResult{
		Algorithm:  HashAlgorithmSizeMtime,
		Size:       entry.Size,
		ModTime:    entry.ModTime,
		Confidence: HashConfidenceWeak,
		Reason:     reason,
	}
}

// StreamHash computes the SHA-256 digest of r with fixed-size buffering and
// periodic context cancellation checks. Memory usage does not grow with input.
func StreamHash(ctx context.Context, r io.Reader) (string, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	h := sha256.New()
	buf := make([]byte, 128*1024)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", total, err
		}
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := h.Write(buf[:n]); werr != nil {
				return "", total, werr
			}
			total += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", total, err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), total, nil
}

// HashComparison is the normalized result of comparing two HashResults.
type HashComparison struct {
	Equal      bool           `json:"equal"`
	Confidence HashConfidence `json:"confidence"`
	Reason     string         `json:"reason,omitempty"`
}

// CompareHashResults compares two hash results. Strong content digests win;
// when either side is weak (or algorithms are not comparable), it degrades to
// size+mtime comparison and reports weak confidence with an explanation.
func CompareHashResults(a, b HashResult) HashComparison {
	if a.Strong() && b.Strong() && strings.EqualFold(strings.TrimSpace(a.Algorithm), strings.TrimSpace(b.Algorithm)) {
		equal := strings.EqualFold(strings.TrimSpace(a.Digest), strings.TrimSpace(b.Digest))
		reason := "content digests match"
		if !equal {
			reason = "content digests differ"
		}
		return HashComparison{Equal: equal, Confidence: HashConfidenceStrong, Reason: reason}
	}
	var reasons []string
	switch {
	case !a.Strong() && strings.TrimSpace(a.Reason) != "":
		reasons = append(reasons, strings.TrimSpace(a.Reason))
	case !a.Strong():
		reasons = append(reasons, "left side has no strong content digest")
	}
	switch {
	case !b.Strong() && strings.TrimSpace(b.Reason) != "":
		reasons = append(reasons, strings.TrimSpace(b.Reason))
	case !b.Strong():
		reasons = append(reasons, "right side has no strong content digest")
	}
	if a.Strong() && b.Strong() && !strings.EqualFold(strings.TrimSpace(a.Algorithm), strings.TrimSpace(b.Algorithm)) {
		reasons = append(reasons, fmt.Sprintf("hash algorithms differ (%s vs %s)", a.Algorithm, b.Algorithm))
	}
	equal := a.Size == b.Size && a.ModTime.Unix() == b.ModTime.Unix()
	return HashComparison{
		Equal:      equal,
		Confidence: HashConfidenceWeak,
		Reason:     strings.Join(reasons, "; "),
	}
}

func weakHashForPath(ctx context.Context, p FileProvider, path, reason string) (HashResult, error) {
	entry, err := p.Stat(ctx, path)
	if err != nil {
		return HashResult{}, err
	}
	return WeakHash(entry, reason), nil
}

func providerKind(p FileProvider) string {
	kind := strings.TrimSpace(p.Kind())
	if kind == "" {
		return "unknown"
	}
	return kind
}

func normalizeHashResult(r HashResult) HashResult {
	r.Algorithm = strings.ToLower(strings.TrimSpace(r.Algorithm))
	r.Digest = strings.TrimSpace(r.Digest)
	switch r.Confidence {
	case HashConfidenceStrong, HashConfidenceWeak:
	default:
		if r.Digest != "" {
			r.Confidence = HashConfidenceStrong
		} else {
			r.Confidence = HashConfidenceWeak
		}
	}
	if r.Confidence == HashConfidenceWeak {
		if r.Algorithm == "" {
			r.Algorithm = HashAlgorithmSizeMtime
		}
		if strings.TrimSpace(r.Reason) == "" {
			r.Reason = "weak size+mtime comparison"
		}
		return r
	}
	if r.Digest == "" {
		r.Algorithm = HashAlgorithmSizeMtime
		r.Confidence = HashConfidenceWeak
		if strings.TrimSpace(r.Reason) == "" {
			r.Reason = "strong hash result missing content digest"
		}
		return r
	}
	if r.Algorithm == "" {
		r.Algorithm = "unknown"
	}
	return r
}
