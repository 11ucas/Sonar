package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/11ucas/sonar/internal/provider"
)

var _ provider.Hasher = (*Provider)(nil)

// Hash streams the local file through SHA-256 without buffering it in memory.
func (p *Provider) Hash(ctx context.Context, path string) (provider.HashResult, error) {
	if err := ctx.Err(); err != nil {
		return provider.HashResult{}, err
	}
	clean := filepath.Clean(path)
	f, err := os.Open(clean)
	if err != nil {
		return provider.HashResult{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return provider.HashResult{}, err
	}
	if info.IsDir() {
		return provider.HashResult{}, fmt.Errorf("cannot hash directory: %s", clean)
	}
	digest, size, err := provider.StreamHash(ctx, f)
	if err != nil {
		return provider.HashResult{}, err
	}
	return provider.HashResult{
		Algorithm:  provider.HashAlgorithmSHA256,
		Digest:     digest,
		Size:       size,
		ModTime:    info.ModTime(),
		Confidence: provider.HashConfidenceStrong,
		Reason:     "streamed local sha256",
	}, nil
}
