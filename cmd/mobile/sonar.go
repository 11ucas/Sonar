// Package mobile provides a gomobile-compatible facade (primitive types only)
// for building the Android client library (AAR) on top of Sonar's pure-Go core.
package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

// Client is the top-level mobile handle exported to Kotlin / Java via `gomobile bind`.
type Client struct {
	eng        *engine.Engine
	stagingDir string
	hostMu     sync.Mutex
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
	cfg.AI.Enabled = false

	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(appDataDir, "sonar-mobile.db"),
		UserPluginsDir: filepath.Join(appDataDir, "plugins"),
		IdentityDir:    filepath.Join(appDataDir, "identity"),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		return nil, err
	}
	return &Client{eng: eng, stagingDir: staging}, nil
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

// PairDaemon pairs with a remote Sonar daemon using a 6-digit code and returns its HostID.
func (c *Client) PairDaemon(name, endpoint, pairingCode string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dp, err := c.eng.PairAndAddDaemon(ctx, name, endpoint, pairingCode)
	if err != nil {
		return "", err
	}
	return string(dp.HostID()), nil
}

// ListHostsJSON returns a JSON array of all registered local and remote hosts.
func (c *Client) ListHostsJSON() (string, error) {
	data, err := json.Marshal(c.eng.Registry.Hosts())
	return string(data), err
}

// ListDirJSON lists directory entries on any paired host as JSON.
func (c *Client) ListDirJSON(hostID, dirPath string) (string, error) {
	p, ok := c.eng.Registry.Get(provider.HostID(hostID))
	if !ok {
		return "", errors.New("unknown host: " + hostID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	entries, err := p.ListDir(ctx, dirPath)
	if err != nil {
		return "", err
	}
	if entries == nil {
		entries = []provider.Entry{}
	}
	return encodeJSON(entries)
}

// SearchJSON runs a federated search query (e.g. "@all invoice") and returns ranked hits as JSON.
func (c *Client) SearchJSON(query string, limit int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hits := c.eng.Search.Search(ctx, query, limit)
	data, err := json.Marshal(hits)
	return string(data), err
}

// ReadFileSlice reads a byte slice from a remote file (useful for previewing or chunked downloads on Android).
func (c *Client) ReadFileSlice(hostID, filePath string, offset, length int64) ([]byte, error) {
	p, ok := c.eng.Registry.Get(provider.HostID(hostID))
	if !ok {
		return nil, errors.New("unknown host: " + hostID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rc, _, err := p.OpenRead(ctx, filePath, provider.ReadRange{Offset: offset, Length: length})
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// SyncSnapshot pulls an offline metadata snapshot for a paired remote host and returns the entry count.
func (c *Client) SyncSnapshot(hostID string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return c.eng.SyncHostSnapshot(ctx, provider.HostID(hostID))
}
