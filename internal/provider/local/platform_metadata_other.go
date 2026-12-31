//go:build !windows

package local

import (
	"errors"
	"os"
)

type platformMetadataSnapshot struct{}

func capturePlatformMetadata(string) (platformMetadataSnapshot, error) {
	return platformMetadataSnapshot{}, nil
}

func restorePlatformMetadata(string, platformMetadataSnapshot) error { return nil }

func copyPlatformMetadata(string, string, os.FileInfo) error { return nil }

func applyEntryMode(dst string, info os.FileInfo) error {
	perm := info.Mode().Perm()
	if info.Mode()&os.ModeSetuid != 0 {
		perm |= os.ModeSetuid
	}
	if info.Mode()&os.ModeSetgid != 0 {
		perm |= os.ModeSetgid
	}
	if info.Mode()&os.ModeSticky != 0 {
		perm |= os.ModeSticky
	}
	if err := os.Chmod(dst, perm); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	return nil
}
