//go:build !windows

package trash

// NewTrashFunc preserves the platform shell trash behavior outside Windows.
func NewTrashFunc(fallback func(string) (string, error)) func(string) (string, error) {
	return fallback
}
