//go:build !linux && !darwin && !windows

package recent

import (
	"os"
	"time"
)

func fileAddedOrBirthTime(_ string, info os.FileInfo) time.Time {
	return info.ModTime()
}
