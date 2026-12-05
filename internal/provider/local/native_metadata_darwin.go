//go:build darwin

package local

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

const (
	finderTagsXAttr = "com.apple.metadata:_kMDItemUserTags"
	finderInfoXAttr = "com.apple.FinderInfo"
)

type nativeMetadataSnapshot struct {
	tags       []byte
	tagsSet    bool
	finderInfo []byte
	infoSet    bool
}

func nativeTagsSupported() bool { return true }

func readNativeTagsBestEffort(path string) ([]provider.NativeTag, bool) {
	tags, err := readFinderTags(path)
	if err != nil {
		return nil, false
	}
	return tags, true
}

func (p *Provider) ReadNativeTags(ctx context.Context, path string) ([]provider.NativeTag, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return readFinderTags(path)
}

func (p *Provider) WriteNativeTags(ctx context.Context, path string, tags []provider.NativeTag) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := nativetag.Validate(tags); err != nil {
		return err
	}
	raw, err := nativetag.Encode(tags)
	if err != nil {
		return err
	}
	if err := unix.Setxattr(path, finderTagsXAttr, raw, 0); err != nil {
		return fmt.Errorf("write Finder tags: %w", err)
	}
	return nil
}

func readFinderTags(path string) ([]provider.NativeTag, error) {
	raw, ok, err := readXAttr(path, finderTagsXAttr)
	if err != nil {
		return nil, fmt.Errorf("read Finder tags: %w", err)
	}
	if !ok {
		return nil, nil
	}
	tags, err := nativetag.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("decode Finder tags: %w", err)
	}
	return tags, nil
}

func captureNativeMetadata(path string) (nativeMetadataSnapshot, error) {
	var snap nativeMetadataSnapshot
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return snap, nil
		}
		return snap, err
	}
	tags, ok, err := readXAttr(path, finderTagsXAttr)
	if err != nil && !errors.Is(err, unix.ENOATTR) && !errors.Is(err, unix.ENOTSUP) {
		return snap, fmt.Errorf("read Finder tags: %w", err)
	}
	if err == nil && ok {
		snap.tags = tags
		snap.tagsSet = true
	}
	info, ok, err := readXAttr(path, finderInfoXAttr)
	if err != nil && !errors.Is(err, unix.ENOATTR) && !errors.Is(err, unix.ENOTSUP) {
		return snap, fmt.Errorf("read FinderInfo: %w", err)
	}
	if err == nil && ok {
		snap.finderInfo = info
		snap.infoSet = true
	}
	return snap, nil
}

func restoreNativeMetadata(path string, snap nativeMetadataSnapshot) error {
	if snap.tagsSet {
		if err := unix.Setxattr(path, finderTagsXAttr, snap.tags, 0); err != nil {
			return fmt.Errorf("restore Finder tags: %w", err)
		}
	}
	if snap.infoSet {
		if err := unix.Setxattr(path, finderInfoXAttr, snap.finderInfo, 0); err != nil {
			return fmt.Errorf("restore FinderInfo: %w", err)
		}
	}
	return nil
}

func copyNativeMetadata(src, dst string) error {
	snap, err := captureNativeMetadata(src)
	if err != nil {
		return fmt.Errorf("capture Finder metadata: %w", err)
	}
	return restoreNativeMetadata(dst, snap)
}

func readXAttr(path, name string) ([]byte, bool, error) {
	size, err := unix.Getxattr(path, name, nil)
	if err != nil {
		if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOENT) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if size <= 0 {
		return []byte{}, true, nil
	}
	buf := make([]byte, size)
	n, err := unix.Getxattr(path, name, buf)
	if err != nil {
		if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOENT) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return buf[:n], true, nil
}
