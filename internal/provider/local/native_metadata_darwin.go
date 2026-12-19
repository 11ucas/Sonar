//go:build darwin

package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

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
	// xattrs preserves all readable extended attributes, including Finder tags,
	// FinderInfo, quarantine and arbitrary user attributes.
	xattrs map[string][]byte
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
	names, err := listXAttrs(path)
	if err != nil {
		// Filesystems without xattr support (or permission-restricted entries)
		// should not make copy/save fail.
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EPERM) {
			return snap, nil
		}
		return snap, fmt.Errorf("list xattrs: %w", err)
	}
	snap.xattrs = make(map[string][]byte, len(names))
	for _, name := range names {
		raw, ok, err := readXAttr(path, name)
		if err != nil {
			if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOATTR) {
				continue
			}
			return snap, fmt.Errorf("read xattr %s: %w", name, err)
		}
		if !ok {
			continue
		}
		snap.xattrs[name] = raw
	}
	if raw, ok := snap.xattrs[finderTagsXAttr]; ok {
		snap.tags = raw
		snap.tagsSet = true
	}
	if raw, ok := snap.xattrs[finderInfoXAttr]; ok {
		snap.finderInfo = raw
		snap.infoSet = true
	}
	return snap, nil
}

func restoreNativeMetadata(path string, snap nativeMetadataSnapshot) error {
	// Restore raw xattrs first so malformed Finder attributes are preserved
	// verbatim (never decoded/re-encoded during copy).
	for name, raw := range snap.xattrs {
		if err := unix.Setxattr(path, name, raw, 0); err != nil {
			if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EPERM) || errors.Is(err, unix.EINVAL) {
				continue
			}
			return fmt.Errorf("restore xattr %s: %w", name, err)
		}
	}
	if snap.tagsSet {
		if _, ok := snap.xattrs[finderTagsXAttr]; !ok {
			if err := unix.Setxattr(path, finderTagsXAttr, snap.tags, 0); err != nil {
				return fmt.Errorf("restore Finder tags: %w", err)
			}
		}
	}
	if snap.infoSet {
		if _, ok := snap.xattrs[finderInfoXAttr]; !ok {
			if err := unix.Setxattr(path, finderInfoXAttr, snap.finderInfo, 0); err != nil {
				return fmt.Errorf("restore FinderInfo: %w", err)
			}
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

func listXAttrs(path string) ([]string, error) {
	size, err := unix.Listxattr(path, nil)
	if err != nil {
		if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOENT) {
			return nil, nil
		}
		return nil, err
	}
	if size <= 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	n, err := unix.Listxattr(path, buf)
	if err != nil {
		if errors.Is(err, unix.ENOATTR) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.ENOENT) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, part := range strings.Split(string(buf[:n]), "\x00") {
		if part != "" {
			names = append(names, part)
		}
	}
	return names, nil
}
