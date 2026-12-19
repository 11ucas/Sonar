package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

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
		Platform    string `json:"platform,omitempty"`
		Fingerprint string `json:"fingerprint"`
	}
	out := make([]peer, 0)
	for _, record := range c.eng.ListConnectPeers() {
		out = append(out, peer{Name: record.Name, Platform: record.Platform, Fingerprint: record.Fingerprint})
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

func encodeJSON(value any) (string, error) {
	raw, err := json.Marshal(value)
	return string(raw), err
}
