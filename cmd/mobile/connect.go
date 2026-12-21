package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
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

// RetrySharing nudges the mobile host to reconnect to the relay immediately.
func (c *Client) RetrySharing() error {
	return c.eng.RetryConnectHost()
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
		PairedAt    int64  `json:"pairedAt,omitempty"`
		LastSeenAt  int64  `json:"lastSeenAt,omitempty"`
	}
	out := make([]peer, 0)
	for _, record := range c.eng.ListConnectPeers() {
		out = append(out, peer{
			Name:        record.Name,
			Platform:    record.Platform,
			Fingerprint: record.Fingerprint,
			PairedAt:    record.PairedAt,
			LastSeenAt:  record.LastSeenAt,
		})
	}
	return encodeJSON(out)
}

// ParsePairingQR validates a desktop phone-pairing QR code scanned by the
// device and returns its fields as JSON for the UI confirmation sheet.
func (c *Client) ParsePairingQR(raw string) (string, error) {
	qr, err := connectivity.ParsePairingQR(raw)
	if err != nil {
		return "", err
	}
	return encodeJSON(qr)
}

// ClaimPairing encrypts the mobile host's invitation URL to the desktop's
// ephemeral public key and submits it to the one-time relay pairing session.
func (c *Client) ClaimPairing(raw, inviteURL string) error {
	qr, err := connectivity.ParsePairingQR(raw)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return connectivity.ClaimPairingSession(ctx, qr, inviteURL)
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
