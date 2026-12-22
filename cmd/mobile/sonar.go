// Package mobile provides a gomobile-compatible facade (primitive types only)
// for building the Android (AAR) and iOS (xcframework) client libraries on top
// of Sonar's pure-Go core.
package mobile

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

// Client is the top-level mobile handle exported to Kotlin / Java and Swift
// via `gomobile bind`.
type Client struct {
	eng         *engine.Engine
	stagingDir  string
	identityDir string
	hostMu      sync.Mutex

	lanMu        sync.RWMutex
	lanAddresses []string
}

// NewClient initializes a lightweight mobile Sonar core rooted inside appDataDir.
func NewClient(appDataDir string) (*Client, error) {
	if err := os.MkdirAll(appDataDir, 0o700); err != nil {
		return nil, err
	}
	staging := filepath.Join(appDataDir, "staging")
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return nil, err
	}
	previous, err := os.ReadDir(staging)
	if err != nil {
		return nil, err
	}
	for _, entry := range previous {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "sonar-share-") {
			_ = os.Remove(filepath.Join(staging, entry.Name()))
		}
	}
	cfg := config.Default()
	cfg.IndexRoots = nil

	eng, err := engine.New(cfg, engine.Options{
		DBPath:             filepath.Join(appDataDir, "sonar-mobile.db"),
		UserPluginsDir:     filepath.Join(appDataDir, "plugins"),
		IdentityDir:        filepath.Join(appDataDir, "identity"),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		return nil, err
	}
	c := &Client{
		eng:         eng,
		stagingDir:  staging,
		identityDir: filepath.Join(appDataDir, "identity"),
	}
	eng.SetConnectLANAddresses(c.lanAddressSnapshot)
	c.purgeLegacyOutboundHosts()
	return c, nil
}

func (c *Client) Close() error {
	if c.eng != nil {
		return c.eng.Close()
	}
	return nil
}

// DeviceFingerprint returns this mobile device's Ed25519 TLS fingerprint.
func (c *Client) DeviceFingerprint() string {
	if c.eng == nil || c.eng.Identity == nil {
		return ""
	}
	return c.eng.Identity.Fingerprint
}

// purgeLegacyOutboundHosts removes credentials created when Android could act
// as a Sonar Connect client. Remote host loading is already disabled, so a
// transient cleanup failure cannot make these records reachable.
func (c *Client) purgeLegacyOutboundHosts() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hosts, err := c.eng.Store.ListHosts(ctx)
	if err == nil {
		for _, host := range hosts {
			_ = c.eng.RemoveHost(ctx, provider.HostID(host.ID))
		}
	}
	_ = connectivity.RemoveAllClientTokens(c.identityDir)
}
