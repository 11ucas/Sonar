//go:build !linux && !darwin && !windows

package mountcli

func platformForOS() Platform { return unsupportedPlatform{} }
