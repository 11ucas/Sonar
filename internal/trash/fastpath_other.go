//go:build !windows

package trash

// TrashItemWithFallback moves path to the platform trash. Non-Windows builds
// always delegate to fallback without changing existing behavior.
func TrashItemWithFallback(path string, fallback func(string) (string, error)) (string, error) {
	if fallback == nil {
		return "", errTrashFallbackNil
	}
	return fallback(path)
}
