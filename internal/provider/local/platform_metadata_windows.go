//go:build windows

package local

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

type platformMetadataSnapshot struct {
	attrs    uint32
	hasAttrs bool
}

const preservedWindowsAttrs = windows.FILE_ATTRIBUTE_READONLY |
	windows.FILE_ATTRIBUTE_HIDDEN |
	windows.FILE_ATTRIBUTE_SYSTEM |
	windows.FILE_ATTRIBUTE_ARCHIVE |
	windows.FILE_ATTRIBUTE_NOT_CONTENT_INDEXED |
	windows.FILE_ATTRIBUTE_TEMPORARY

func capturePlatformMetadata(path string) (platformMetadataSnapshot, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return platformMetadataSnapshot{}, err
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return platformMetadataSnapshot{}, nil
		}
		return platformMetadataSnapshot{}, err
	}
	return platformMetadataSnapshot{attrs: attrs & preservedWindowsAttrs, hasAttrs: true}, nil
}

func restorePlatformMetadata(path string, snap platformMetadataSnapshot) error {
	if !snap.hasAttrs {
		return nil
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	cur, err := windows.GetFileAttributes(p)
	if err != nil {
		return err
	}
	next := (cur &^ preservedWindowsAttrs) | snap.attrs
	// Keep the directory attribute as reported by the filesystem, never copy it
	// from a source of a different kind.
	next = (next &^ windows.FILE_ATTRIBUTE_DIRECTORY) | (cur & windows.FILE_ATTRIBUTE_DIRECTORY)
	if next == cur {
		return nil
	}
	return windows.SetFileAttributes(p, next)
}

func copyPlatformMetadata(src, dst string, info os.FileInfo) error {
	if info != nil {
		if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
			snap := platformMetadataSnapshot{
				attrs:    data.FileAttributes & preservedWindowsAttrs,
				hasAttrs: true,
			}
			return restorePlatformMetadata(dst, snap)
		}
	}
	snap, err := capturePlatformMetadata(src)
	if err != nil {
		return err
	}
	return restorePlatformMetadata(dst, snap)
}

// Windows permissions are represented by the read-only file attribute, which
// copyPlatformMetadata restores together with the other attributes.
func applyEntryMode(string, os.FileInfo) error { return nil }
