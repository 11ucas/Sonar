package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
)

// SetLANAddresses updates the LAN candidates advertised by the mobile host.
// Android apps pass addresses obtained through ConnectivityManager /
// NetworkInterface because direct netlink enumeration is restricted there.
func (c *Client) SetLANAddresses(addressesJSON string) error {
	var addresses []string
	if strings.TrimSpace(addressesJSON) != "" {
		if err := json.Unmarshal([]byte(addressesJSON), &addresses); err != nil {
			return err
		}
	}
	clean := make([]string, 0, len(addresses))
	for _, raw := range addresses {
		addr := strings.TrimSpace(raw)
		if net.ParseIP(addr) != nil {
			clean = append(clean, addr)
		}
	}
	c.lanMu.Lock()
	c.lanAddresses = clean
	c.lanMu.Unlock()
	return nil
}

func (c *Client) lanAddressSnapshot() []string {
	c.lanMu.RLock()
	defer c.lanMu.RUnlock()
	return append([]string(nil), c.lanAddresses...)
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
		Path        string `json:"path,omitempty"`
		Address     string `json:"address,omitempty"`
	}
	activityByFingerprint := make(map[string]daemon.PeerActivity)
	for _, activity := range c.eng.ConnectPeerActivities() {
		activityByFingerprint[activity.Fingerprint] = activity
	}
	now := time.Now()
	out := make([]peer, 0)
	for _, record := range c.eng.ListConnectPeers() {
		item := peer{
			Name:        record.Name,
			Platform:    record.Platform,
			Fingerprint: record.Fingerprint,
			PairedAt:    record.PairedAt,
			LastSeenAt:  record.LastSeenAt,
		}
		if activity, ok := activityByFingerprint[record.Fingerprint]; ok && now.Sub(activity.LastSeenAt) <= 30*time.Second {
			if activity.Listener == daemon.ListenerLAN {
				item.Path = "lan"
				if host, _, err := net.SplitHostPort(activity.RemoteAddr); err == nil {
					item.Address = host
				}
			} else {
				item.Path = "relay"
			}
		}
		out = append(out, item)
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
