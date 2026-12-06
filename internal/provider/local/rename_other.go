//go:build !linux && !darwin

package local

import "github.com/11ucas/sonar/internal/provider"

func renameExclusive(oldPath, newPath string) error {
	return provider.ErrUnsupported
}
