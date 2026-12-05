//go:build !darwin

package icloud

import "os"

func isDatalessFileInfo(os.FileInfo) bool {
	return false
}
