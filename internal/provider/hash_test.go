package provider_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

type stubProvider struct {
	provider.FileProvider
	kind     string
	entry    provider.Entry
	statErr  error
	statCall int
}

func (s *stubProvider) Kind() string { return s.kind }
func (s *stubProvider) Stat(_ context.Context, path string) (provider.Entry, error) {
	s.statCall++
	if s.statErr != nil {
		return provider.Entry{}, s.statErr
	}
	entry := s.entry
	if entry.Path == "" {
		entry.Path = path
	}
	return entry, nil
}

type hashStubProvider struct {
	stubProvider
	result    provider.HashResult
	hashErr   error
	hashCalls int
}

func (s *hashStubProvider) Hash(_ context.Context, _ string) (provider.HashResult, error) {
	s.hashCalls++
	return s.result, s.hashErr
}

func TestStreamHashMatchesSHA256(t *testing.T) {
	content := strings.Repeat("sonar-hash-stream-", 10000)
	digest, size, err := provider.StreamHash(context.Background(), strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(content))
	if digest != hex.EncodeToString(want[:]) || size != int64(len(content)) {
		t.Fatalf("StreamHash = %s size=%d, want %x size=%d", digest, size, want, len(content))
	}
}

func TestStreamHashRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := provider.StreamHash(ctx, strings.NewReader("data")); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestHashFileFallsBackToWeakSizeMtime(t *testing.T) {
	mod := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	p := &stubProvider{kind: "custom", entry: provider.Entry{Size: 42, ModTime: mod}}
	res, err := provider.HashFile(context.Background(), p, "/a")
	if err != nil {
		t.Fatal(err)
	}
	if res.Confidence != provider.HashConfidenceWeak || res.Algorithm != provider.HashAlgorithmSizeMtime ||
		res.Size != 42 || !res.ModTime.Equal(mod) || !strings.Contains(res.Reason, "does not support content hashing") {
		t.Fatalf("unexpected weak result: %+v", res)
	}
	if p.statCall != 1 {
		t.Fatalf("expected Stat fallback once, got %d", p.statCall)
	}
}

func TestHashFileFallsBackOnUnsupportedHasher(t *testing.T) {
	mod := time.Unix(1700000000, 0)
	p := &hashStubProvider{
		stubProvider: stubProvider{kind: "custom", entry: provider.Entry{Size: 7, ModTime: mod}},
		hashErr:      provider.ErrUnsupported,
	}
	res, err := provider.HashFile(context.Background(), p, "/a")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Weak() || res.Algorithm != provider.HashAlgorithmSizeMtime || res.Size != 7 || res.Reason == "" {
		t.Fatalf("unexpected fallback result: %+v", res)
	}
	if p.hashCalls != 1 || p.statCall != 1 {
		t.Fatalf("calls hash=%d stat=%d", p.hashCalls, p.statCall)
	}
}

func TestHashFilePreservesStrongResult(t *testing.T) {
	p := &hashStubProvider{
		stubProvider: stubProvider{kind: "custom", statErr: errors.New("stat should not be called")},
		result: provider.HashResult{
			Algorithm:  "SHA256",
			Digest:     strings.Repeat("a", 64),
			Size:       3,
			Confidence: provider.HashConfidenceStrong,
		},
	}
	res, err := provider.HashFile(context.Background(), p, "/a")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmSHA256 || res.Digest != strings.Repeat("a", 64) {
		t.Fatalf("unexpected strong result: %+v", res)
	}
	if p.statCall != 0 {
		t.Fatal("strong result must not trigger weak fallback Stat")
	}
}

func TestHashFilePropagatesContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := provider.HashFile(ctx, &stubProvider{kind: "custom"}, "/a")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestCompareHashResults(t *testing.T) {
	shaA := provider.HashResult{Algorithm: provider.HashAlgorithmSHA256, Digest: strings.Repeat("a", 64), Size: 5, Confidence: provider.HashConfidenceStrong}
	shaB := provider.HashResult{Algorithm: provider.HashAlgorithmSHA256, Digest: strings.Repeat("A", 64), Size: 5, Confidence: provider.HashConfidenceStrong}
	if got := provider.CompareHashResults(shaA, shaB); !got.Equal || got.Confidence != provider.HashConfidenceStrong {
		t.Fatalf("strong equal comparison = %+v", got)
	}
	shaC := provider.HashResult{Algorithm: provider.HashAlgorithmSHA256, Digest: strings.Repeat("b", 64), Size: 5, Confidence: provider.HashConfidenceStrong}
	if got := provider.CompareHashResults(shaA, shaC); got.Equal || got.Confidence != provider.HashConfidenceStrong {
		t.Fatalf("strong different comparison = %+v", got)
	}

	mod := time.Unix(1700000000, 0)
	weakA := provider.WeakHash(provider.Entry{Size: 9, ModTime: mod}, "multipart etag")
	weakB := provider.WeakHash(provider.Entry{Size: 9, ModTime: mod}, "multipart etag")
	got := provider.CompareHashResults(weakA, weakB)
	if !got.Equal || got.Confidence != provider.HashConfidenceWeak || !strings.Contains(got.Reason, "multipart etag") {
		t.Fatalf("weak equal comparison = %+v", got)
	}
	weakC := provider.WeakHash(provider.Entry{Size: 9, ModTime: mod.Add(time.Second)}, "multipart etag")
	got = provider.CompareHashResults(weakA, weakC)
	if got.Equal || got.Confidence != provider.HashConfidenceWeak {
		t.Fatalf("weak different comparison = %+v", got)
	}

	md5 := provider.HashResult{Algorithm: provider.HashAlgorithmMD5, Digest: strings.Repeat("c", 32), Size: 5, ModTime: mod, Confidence: provider.HashConfidenceStrong}
	got = provider.CompareHashResults(shaA, md5)
	if got.Confidence != provider.HashConfidenceWeak || !strings.Contains(got.Reason, "algorithms differ") {
		t.Fatalf("algorithm mismatch comparison = %+v", got)
	}
}
