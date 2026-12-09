//go:build !darwin && !linux && !windows

package dirsize

func isRemoteFilesystem(string) bool { return false }
