//go:build !windows

package locations

// MapWindowsNetworkDrive is only available on Windows.
func MapWindowsNetworkDrive(WindowsMapRequest) error {
	return &NetworkError{Kind: NetworkErrUnsupportedPlatform, Detail: "Windows only"}
}

// DisconnectWindowsNetworkDrive is only available on Windows.
func DisconnectWindowsNetworkDrive(string) error {
	return &NetworkError{Kind: NetworkErrUnsupportedPlatform, Detail: "Windows only"}
}

// EjectWindowsVolume is only available on Windows.
func EjectWindowsVolume(string) error {
	return &NetworkError{Kind: NetworkErrUnsupportedPlatform, Detail: "Windows only"}
}
