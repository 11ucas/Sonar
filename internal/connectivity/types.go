package connectivity

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	TransportDirect = "direct"
	TransportRelay  = "relay"

	InviteTTL = 10 * time.Minute
	TicketTTL = 30 * time.Second
)

// Invite is the non-secret room metadata plus the one-time pairing secret.
type Invite struct {
	RelayURL    string
	RoomID      string
	Secret      string
	Fingerprint string
	ExpiresAt   time.Time
}

// ParseInvite parses https://relay/c/<room>#invite=<secret>&fp=<fingerprint>.
func ParseInvite(raw string) (Invite, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return Invite{}, fmt.Errorf("parse Sonar Connect URL: %w", err)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(u.Hostname())) {
		return Invite{}, errors.New("Sonar Connect URL must use HTTPS")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 2 || parts[0] != "c" || !validRoomID(parts[1]) {
		return Invite{}, errors.New("Sonar Connect URL is missing its room")
	}
	fragment, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return Invite{}, errors.New("Sonar Connect URL has an invalid fragment")
	}
	secret := strings.TrimSpace(fragment.Get("invite"))
	fingerprint := strings.ToLower(strings.TrimSpace(fragment.Get("fp")))
	if secret == "" || fingerprint == "" {
		return Invite{}, errors.New("Sonar Connect URL is missing its invitation or fingerprint")
	}
	if len(fingerprint) != 64 || strings.Trim(fingerprint, "0123456789abcdef") != "" {
		return Invite{}, errors.New("Sonar Connect host fingerprint is invalid")
	}
	u.Path = ""
	u.RawQuery = ""
	u.Fragment = ""
	return Invite{
		RelayURL:    strings.TrimRight(u.String(), "/"),
		RoomID:      parts[1],
		Secret:      secret,
		Fingerprint: fingerprint,
	}, nil
}

// BuildInvite renders the invitation without placing secrets in the request path.
func BuildInvite(relayURL, roomID, secret, fingerprint string, expiresAt time.Time) (string, error) {
	base, err := normalizeRelayURL(relayURL)
	if err != nil {
		return "", err
	}
	roomID = strings.TrimSpace(roomID)
	if !validRoomID(roomID) || strings.TrimSpace(secret) == "" {
		return "", errors.New("room and invitation secret are required")
	}
	fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
	if len(fingerprint) != 64 || strings.Trim(fingerprint, "0123456789abcdef") != "" {
		return "", errors.New("host fingerprint is invalid")
	}
	fragment := url.Values{}
	fragment.Set("invite", secret)
	fragment.Set("fp", fingerprint)
	return strings.TrimRight(base, "/") + "/c/" + url.PathEscape(roomID) + "#" + fragment.Encode(), nil
}

func normalizeRelayURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("relay URL is required")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse relay URL: %w", err)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(u.Hostname())) {
		return "", errors.New("relay URL must use HTTPS")
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", errors.New("relay URL is missing its host")
	}
	if u.User != nil {
		return "", errors.New("relay URL must not contain credentials")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

func validRoomID(roomID string) bool {
	if len(roomID) < 16 || len(roomID) > 64 {
		return false
	}
	for _, r := range roomID {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func isLoopbackHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost")
}

func randomToken(bytes int) (string, error) {
	if bytes <= 0 {
		bytes = 32
	}
	raw := make([]byte, bytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// NewInviteSecret returns a 256-bit URL-safe invitation secret.
func NewInviteSecret() (string, error) {
	return randomToken(32)
}
