//go:build !darwin

package mainwin

func newMacOSPermissionProvider() *macOSPermissionProvider {
	return nil
}
