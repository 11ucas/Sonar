package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
)

func (c *Client) PairConnect(invite, deviceName string) (string, error) {
	if _, err := connectivity.ParseInvite(invite); err != nil {
		return "", errors.New("invalid Sonar Connect invitation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := c.eng.AddConnectHostNamed(ctx, invite, deviceName, false)
	if err != nil {
		return "", err
	}
	return string(p.HostID()), nil
}

func (c *Client) RefreshHost(hostID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return c.eng.RefreshHostCapabilities(ctx, provider.HostID(hostID))
}

func (c *Client) ForgetHost(hostID string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return c.eng.RemoveHost(ctx, provider.HostID(hostID))
}

func (c *Client) StartSharing(relay, secret, deviceName string, documents SharedDocuments) error {
	if documents == nil {
		return errors.New("a shared document provider is required")
	}
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	return c.eng.StartConnectHostWithFS(context.Background(), relay, secret, "", deviceName, &sharedFS{
		docs: documents, stageDir: c.stagingDir,
	})
}

func (c *Client) StopSharing() {
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	c.eng.StopConnectHost()
}

func (c *Client) ShareStatusJSON() (string, error) {
	return encodeJSON(c.eng.ConnectStatus())
}

func (c *Client) CreateInvite() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := c.eng.CreateConnectInvite(ctx)
	return err
}

func (c *Client) ResetShareRoom() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return c.eng.ResetConnectHost(ctx)
}

func (c *Client) ListPeersJSON() (string, error) {
	type peer struct {
		Name        string `json:"name"`
		Fingerprint string `json:"fingerprint"`
	}
	out := make([]peer, 0)
	for _, record := range c.eng.ListConnectPeers() {
		out = append(out, peer{Name: record.Name, Fingerprint: record.Fingerprint})
	}
	return encodeJSON(out)
}

func (c *Client) RevokePeer(fingerprint string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c.hostMu.Lock()
	defer c.hostMu.Unlock()
	return c.eng.RevokeConnectPeer(ctx, fingerprint)
}

func (c *Client) ModifyRemote(hostID, action, path, newPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	p, err := c.remoteHost(hostID)
	if err != nil {
		return err
	}
	if err := requireMutations(ctx, p); err != nil {
		return err
	}
	switch action {
	case "mkdir":
		return p.MkdirSingle(ctx, path)
	case "rename":
		return p.RenameNoReplace(ctx, path, newPath)
	case "delete":
		return p.RemoveSingle(ctx, path)
	default:
		return errors.New("unknown file operation")
	}
}

func requireMutations(ctx context.Context, host *remote.DaemonProvider) error {
	info, err := host.Ping(ctx)
	if err != nil {
		return err
	}
	if !info.Capabilities.SafeMutations || !info.Capabilities.Writable {
		return errors.New("upgrade the desktop Sonar app to modify files")
	}
	return nil
}

func (c *Client) remoteHost(id string) (*remote.DaemonProvider, error) {
	p, _ := c.eng.Registry.Get(provider.HostID(id))
	if host, ok := p.(*remote.DaemonProvider); ok {
		return host, nil
	}
	return nil, errors.New("remote device not found")
}

func encodeJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	return string(raw), err
}
