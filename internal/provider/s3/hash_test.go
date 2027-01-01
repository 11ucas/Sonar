package s3

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestS3HashSinglePartETagIsStrongMD5(t *testing.T) {
	content := []byte("hello")
	md5Sum := md5.Sum(content)
	md5Hex := hex.EncodeToString(md5Sum[:])
	mod := time.Date(2026, 12, 25, 8, 30, 0, 0, time.UTC)
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.URL.Path != "/test-bucket/base/file.txt" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-amz-checksum-mode") != "ENABLED" {
			t.Errorf("hash HEAD must request checksum mode, got %q", r.Header.Get("x-amz-checksum-mode"))
		}
		w.Header().Set("ETag", `"`+md5Hex+`"`)
		w.Header().Set("Content-Length", "5")
		w.Header().Set("Last-Modified", mod.Format(http.TimeFormat))
	}, false, false)

	res, err := p.Hash(context.Background(), objectPath("file.txt", false))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmMD5 || res.Digest != md5Hex ||
		res.Size != 5 || !res.ModTime.Equal(mod) || res.Confidence != provider.HashConfidenceStrong {
		t.Fatalf("unexpected single-part ETag hash: %+v", res)
	}
}

func TestS3HashMultipartETagFallsBackWeak(t *testing.T) {
	md5Hex := strings.Repeat("a", 32)
	mod := time.Date(2026, 12, 25, 8, 30, 0, 0, time.UTC)
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"`+md5Hex+`-3"`)
		w.Header().Set("Content-Length", "123456")
		w.Header().Set("Last-Modified", mod.Format(http.TimeFormat))
	}, false, false)

	res, err := p.Hash(context.Background(), objectPath("big.bin", false))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Weak() || res.Confidence != provider.HashConfidenceWeak || res.Algorithm != provider.HashAlgorithmSizeMtime ||
		res.Size != 123456 || !res.ModTime.Equal(mod) || !strings.Contains(strings.ToLower(res.Reason), "multipart") {
		t.Fatalf("unexpected multipart ETag hash: %+v", res)
	}
}

func TestS3HashPrefersChecksumOverMultipartETag(t *testing.T) {
	content := []byte("checksum-content")
	sum := sha256.Sum256(content)
	checksumB64 := base64.StdEncoding.EncodeToString(sum[:])
	md5Hex := strings.Repeat("b", 32)
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-amz-checksum-mode") != "ENABLED" {
			t.Errorf("missing checksum mode header")
		}
		w.Header().Set("ETag", `"`+md5Hex+`-2"`)
		w.Header().Set("x-amz-checksum-sha256", checksumB64)
		w.Header().Set("x-amz-checksum-type", "FULL_OBJECT")
		w.Header().Set("Content-Length", "16")
	}, false, false)

	res, err := p.Hash(context.Background(), objectPath("file.txt", false))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmSHA256 ||
		res.Digest != hex.EncodeToString(sum[:]) || !strings.Contains(res.Reason, "SHA256") {
		t.Fatalf("expected checksum SHA256 to win, got %+v", res)
	}
}

func TestS3HashCompositeChecksumAndOpaqueETagAreWeak(t *testing.T) {
	sum := sha256.Sum256([]byte("composite"))
	checksumB64 := base64.StdEncoding.EncodeToString(sum[:])
	mod := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/test-bucket/base/composite.bin":
			w.Header().Set("ETag", `"`+strings.Repeat("c", 32)+`-4"`)
			w.Header().Set("x-amz-checksum-sha256", checksumB64)
			w.Header().Set("x-amz-checksum-type", "COMPOSITE")
			w.Header().Set("Content-Length", "10")
			w.Header().Set("Last-Modified", mod.Format(http.TimeFormat))
		case "/test-bucket/base/opaque.bin":
			w.Header().Set("ETag", `"opaque-value"`)
			w.Header().Set("Content-Length", "20")
			w.Header().Set("Last-Modified", mod.Format(http.TimeFormat))
		default:
			http.NotFound(w, r)
		}
	}, false, false)

	composite, err := p.Hash(context.Background(), objectPath("composite.bin", false))
	if err != nil {
		t.Fatal(err)
	}
	if !composite.Weak() || composite.Algorithm != provider.HashAlgorithmSizeMtime ||
		!strings.Contains(strings.ToLower(composite.Reason), "composite") {
		t.Fatalf("composite checksum result = %+v", composite)
	}

	opaque, err := p.Hash(context.Background(), objectPath("opaque.bin", false))
	if err != nil {
		t.Fatal(err)
	}
	if !opaque.Weak() || opaque.Size != 20 || !strings.Contains(strings.ToLower(opaque.Reason), "opaque") {
		t.Fatalf("opaque ETag result = %+v", opaque)
	}
}

func TestS3HashRetriesWithoutChecksumMode(t *testing.T) {
	md5Hex := strings.Repeat("d", 32)
	requests := 0
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("x-amz-checksum-mode") == "ENABLED" {
			w.Header().Set("x-amzn-errortype", "InvalidArgument")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("ETag", `"`+md5Hex+`"`)
		w.Header().Set("Content-Length", "7")
	}, false, false)
	res, err := p.Hash(context.Background(), objectPath("file.txt", false))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Strong() || res.Digest != md5Hex || requests != 2 {
		t.Fatalf("expected retry without checksum mode, got %+v requests=%d", res, requests)
	}
}

func TestS3HashMissingObjectReturnsNotExist(t *testing.T) {
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}, false, false)
	if _, err := p.Hash(context.Background(), objectPath("missing.txt", false)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}
}
