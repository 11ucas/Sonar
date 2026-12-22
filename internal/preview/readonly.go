package preview

import "github.com/11ucas/sonar/internal/provider"

// providerPathReadOnly reports whether the provider marks path as read-only.
// Providers without per-path read-only support stay writable.
func providerPathReadOnly(p provider.FileProvider, path string) bool {
	if p == nil {
		return false
	}
	if ro, ok := p.(provider.ReadOnlyPathProvider); ok {
		return ro.IsReadOnlyPath(path)
	}
	return false
}
