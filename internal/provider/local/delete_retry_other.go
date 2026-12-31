//go:build !windows

package local

// isRetryableDeleteError reports transient delete failures worth a short
// retry. Non-Windows Unix errors are generally deterministic after permission
// clearing, so no extra retries are performed there.
func isRetryableDeleteError(error) bool { return false }
