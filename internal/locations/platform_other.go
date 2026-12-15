//go:build !darwin && !windows && !linux

package locations

func platformLocations(_ string) []Item {
	return nil
}

func openSystemTrash() error {
	return nil
}
