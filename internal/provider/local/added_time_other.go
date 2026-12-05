//go:build !darwin

package local

import "time"

func directoryAddedTime(string) time.Time {
	return time.Time{}
}
