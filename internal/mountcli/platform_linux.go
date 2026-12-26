//go:build linux

package mountcli

func platformForOS() Platform { return unsupportedPlatform{} }
