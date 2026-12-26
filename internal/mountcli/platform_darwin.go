//go:build darwin

package mountcli

func platformForOS() Platform { return unsupportedPlatform{} }
