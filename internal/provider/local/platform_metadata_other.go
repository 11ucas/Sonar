//go:build !windows

package local

type platformMetadataSnapshot struct{}

func capturePlatformMetadata(string) (platformMetadataSnapshot, error) {
	return platformMetadataSnapshot{}, nil
}

func restorePlatformMetadata(string, platformMetadataSnapshot) error { return nil }

func copyPlatformMetadata(string, string) error { return nil }
