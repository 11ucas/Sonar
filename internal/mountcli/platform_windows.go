//go:build windows

package mountcli

func platformForOS() Platform { return unsupportedPlatform{} }
