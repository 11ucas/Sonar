//go:build (!windows && !darwin) || ios

package netproxy

import (
	"net/http"
	"net/url"
)

// SystemProxy has no system-wide proxy source on this platform yet:
// environment proxies still apply, everything else connects directly.
func SystemProxy(*http.Request) (*url.URL, error) {
	return nil, nil
}
