//go:build !windows

package appresources

func readWindowsRegistrySavePaths() []string { return nil }
