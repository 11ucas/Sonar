package local_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func TestLocalHashStreamsSHA256(t *testing.T) {
	p := local.New(nil)
	content := []byte(strings.Repeat("local-streaming-content-", 100000))
	path := filepath.Join(t.TempDir(), "large.bin")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := p.Hash(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	if !res.Strong() || res.Algorithm != provider.HashAlgorithmSHA256 || res.Digest != hex.EncodeToString(sum[:]) ||
		res.Size != int64(len(content)) || res.Confidence != provider.HashConfidenceStrong {
		t.Fatalf("unexpected local hash result: %+v", res)
	}
	viaHelper, err := provider.HashFile(context.Background(), p, path)
	if err != nil || viaHelper.Digest != res.Digest || !viaHelper.Strong() {
		t.Fatalf("provider.HashFile local = %+v err=%v", viaHelper, err)
	}
}

func TestLocalHashErrorsAndCancellation(t *testing.T) {
	p := local.New(nil)
	dir := t.TempDir()
	if _, err := p.Hash(context.Background(), dir); err == nil {
		t.Fatal("expected error hashing directory")
	}
	if _, err := p.Hash(context.Background(), filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}
	path := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Hash(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
