//go:build !darwin

package updater

import (
	"net/http"
	"net/url"
)

// platformSystemProxy has no system-proxy source on this platform yet:
// environment proxies (see Manager.proxyForURL) still apply, everything
// else connects directly.
func platformSystemProxy(*http.Request) (*url.URL, error) {
	return nil, nil
}
