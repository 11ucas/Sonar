//go:build !darwin

package mainwin

func newDirPermissionRequester() func(string) (dirPermissionRequestOutcome, error) {
	return nil
}

func dirPermissionVolumeScope(string) bool {
	return false
}
