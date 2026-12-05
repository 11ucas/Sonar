//go:build !darwin

package local

import (
	"context"
	"errors"

	"github.com/11ucas/sonar/internal/provider"
)

type nativeMetadataSnapshot struct{}

func nativeTagsSupported() bool { return false }

func readNativeTagsBestEffort(string) ([]provider.NativeTag, bool) { return nil, false }

func (p *Provider) ReadNativeTags(ctx context.Context, path string) ([]provider.NativeTag, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("Finder native tags are only available on macOS")
}

func (p *Provider) WriteNativeTags(ctx context.Context, path string, tags []provider.NativeTag) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errors.New("Finder native tags are only available on macOS")
}

func captureNativeMetadata(string) (nativeMetadataSnapshot, error) {
	return nativeMetadataSnapshot{}, nil
}

func restoreNativeMetadata(string, nativeMetadataSnapshot) error { return nil }

func copyNativeMetadata(string, string) error { return nil }
