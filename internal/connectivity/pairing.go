package connectivity

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	PairingSessionTTL = 120 * time.Second
	pairingPollPeriod = 400 * time.Millisecond
	pairingEphemeral  = 32
	pairingNonceSize  = 12
	pairingPlainInfo  = "sonar-pair-v1"
)

// ErrPairingExpired reports that the desktop's one-time pairing session is no
// longer claimable. The desktop needs to generate a fresh QR code.
var ErrPairingExpired = errors.New("pairing session expired")

// PairingQR is the decoded content of the QR code shown by the desktop while
// adding a phone. The claim token and desktop name travel in the URL fragment
// so the relay never receives them in a request line or log.
type PairingQR struct {
	RelayURL   string `json:"relayUrl"`
	SessionID  string `json:"sessionId"`
	ClaimToken string `json:"claimToken"`
	PublicKey  string `json:"publicKey"`
	DeviceName string `json:"deviceName"`
	Platform   string `json:"platform"`
}

// PairingResult is returned to the desktop once the phone has submitted its
// encrypted Sonar Connect invitation URL.
type PairingResult struct {
	InviteURL string
}

// PairingSession is the desktop side of a phone-scan pairing.
type PairingSession struct {
	RelayURL   string
	SessionID  string
	ClaimToken string
	PublicKey  string
	DeviceName string
	Platform   string
	ExpiresAt  time.Time

	qrURL      string
	privateKey *ecdh.PrivateKey
}

// CreatePairingSession registers a short-lived pairing session on the relay and
// builds the QR URL that a phone will scan.
func CreatePairingSession(ctx context.Context, relayURL, hostSecret, deviceName, platform string) (*PairingSession, error) {
	base, err := normalizeRelayURL(relayURL)
	if err != nil {
		return nil, err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	publicKey := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	raw, err := json.Marshal(map[string]string{"publicKey": publicKey})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/pair-sessions", bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if secret := strings.TrimSpace(hostSecret); secret != "" {
		req.Header.Set("X-Sonar-Host-Secret", secret)
	}
	resp, err := pairingHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, pairingHTTPError(resp)
	}
	var created struct {
		SessionID  string `json:"sessionId"`
		ClaimToken string `json:"claimToken"`
		ExpiresAt  int64  `json:"expiresAt"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&created); err != nil {
		return nil, err
	}
	if !validRoomID(created.SessionID) || strings.TrimSpace(created.ClaimToken) == "" {
		return nil, errors.New("relay returned an invalid pairing session")
	}
	expiresAt := time.Now().Add(PairingSessionTTL)
	if created.ExpiresAt > 0 {
		expiresAt = time.UnixMilli(created.ExpiresAt)
	}
	session := &PairingSession{
		RelayURL:   base,
		SessionID:  created.SessionID,
		ClaimToken: created.ClaimToken,
		PublicKey:  publicKey,
		DeviceName: strings.TrimSpace(deviceName),
		Platform:   strings.TrimSpace(platform),
		ExpiresAt:  expiresAt,
		privateKey: key,
	}
	fragment := url.Values{}
	fragment.Set("claim", session.ClaimToken)
	fragment.Set("pk", session.PublicKey)
	if session.DeviceName != "" {
		fragment.Set("n", session.DeviceName)
	}
	if session.Platform != "" {
		fragment.Set("p", session.Platform)
	}
	session.qrURL = base + "/p/" + url.PathEscape(session.SessionID) + "#" + fragment.Encode()
	return session, nil
}

// QRURL returns the URL encoded in the desktop's pairing QR code.
func (s *PairingSession) QRURL() string {
	if s == nil {
		return ""
	}
	return s.qrURL
}

// Wait polls the relay until the phone claims this session, then decrypts the
// phone's invitation URL with the desktop's ephemeral key.
func (s *PairingSession) Wait(ctx context.Context) (PairingResult, error) {
	if s == nil || s.privateKey == nil {
		return PairingResult{}, errors.New("pairing session is not initialized")
	}
	client := pairingHTTPClient()
	for {
		if !s.ExpiresAt.IsZero() && !time.Now().Before(s.ExpiresAt) {
			return PairingResult{}, ErrPairingExpired
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.RelayURL+"/v1/pair-sessions/"+url.PathEscape(s.SessionID), nil)
		if err != nil {
			return PairingResult{}, err
		}
		req.Header.Set("Authorization", "Bearer "+s.ClaimToken)
		resp, err := client.Do(req)
		if err != nil {
			return PairingResult{}, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body.Close()
		if readErr != nil {
			return PairingResult{}, readErr
		}
		if resp.StatusCode == http.StatusGone {
			return PairingResult{}, ErrPairingExpired
		}
		if resp.StatusCode >= 400 {
			return PairingResult{}, &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(body))}
		}
		var status struct {
			State      string `json:"state"`
			Ciphertext string `json:"ciphertext"`
		}
		if err := json.Unmarshal(body, &status); err != nil {
			return PairingResult{}, err
		}
		if status.State == "claimed" {
			inviteURL, err := s.decrypt(status.Ciphertext)
			if err != nil {
				return PairingResult{}, err
			}
			return PairingResult{InviteURL: inviteURL}, nil
		}
		timer := time.NewTimer(pairingPollPeriod)
		select {
		case <-ctx.Done():
			timer.Stop()
			return PairingResult{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *PairingSession) decrypt(encoded string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", errors.New("pairing response is not valid base64")
	}
	if len(raw) < pairingEphemeral+pairingNonceSize+16 {
		return "", errors.New("pairing response is too short")
	}
	phonePublic, err := ecdh.X25519().NewPublicKey(raw[:pairingEphemeral])
	if err != nil {
		return "", errors.New("pairing response has an invalid public key")
	}
	shared, err := s.privateKey.ECDH(phonePublic)
	if err != nil {
		return "", err
	}
	key, err := hkdf.Key(sha256.New, shared, []byte(s.SessionID), pairingPlainInfo, 32)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := raw[pairingEphemeral : pairingEphemeral+pairingNonceSize]
	plain, err := gcm.Open(nil, nonce, raw[pairingEphemeral+pairingNonceSize:], nil)
	if err != nil {
		return "", errors.New("pairing response could not be decrypted")
	}
	inviteURL := strings.TrimSpace(string(plain))
	invite, err := ParseInvite(inviteURL)
	if err != nil {
		return "", fmt.Errorf("phone returned an invalid invitation: %w", err)
	}
	if invite.RelayURL != s.RelayURL {
		return "", errors.New("phone invitation uses a different relay")
	}
	return inviteURL, nil
}

// ParsePairingQR validates and decodes a desktop pairing QR code.
func ParsePairingQR(raw string) (PairingQR, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return PairingQR{}, errors.New("not a Sonar pairing QR code")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopbackHost(u.Hostname())) {
		return PairingQR{}, errors.New("pairing QR code must use HTTPS")
	}
	if strings.TrimSpace(u.Host) == "" || u.User != nil || u.RawQuery != "" {
		return PairingQR{}, errors.New("not a Sonar pairing QR code")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[len(parts)-2] != "p" || !validRoomID(parts[len(parts)-1]) {
		return PairingQR{}, errors.New("not a Sonar pairing QR code")
	}
	prefix := strings.Join(parts[:len(parts)-2], "/")
	relayURL := u.Scheme + "://" + u.Host
	if prefix != "" {
		relayURL += "/" + prefix
	}
	fragment, err := url.ParseQuery(u.Fragment)
	if err != nil {
		return PairingQR{}, errors.New("pairing QR code has an invalid fragment")
	}
	claim := strings.TrimSpace(fragment.Get("claim"))
	pub := strings.TrimSpace(fragment.Get("pk"))
	if claim == "" || len(claim) > 256 || len(pub) != 43 {
		return PairingQR{}, errors.New("pairing QR code is incomplete")
	}
	if decoded, err := base64.RawURLEncoding.DecodeString(pub); err != nil || len(decoded) != pairingEphemeral {
		return PairingQR{}, errors.New("pairing QR code has an invalid public key")
	}
	return PairingQR{
		RelayURL:   relayURL,
		SessionID:  parts[len(parts)-1],
		ClaimToken: claim,
		PublicKey:  pub,
		DeviceName: strings.TrimSpace(fragment.Get("n")),
		Platform:   strings.TrimSpace(fragment.Get("p")),
	}, nil
}

// ClaimPairingSession encrypts the phone's Sonar Connect invitation URL to the
// desktop's ephemeral public key and submits it to the relay.
func ClaimPairingSession(ctx context.Context, qr PairingQR, inviteURL string) error {
	base, err := normalizeRelayURL(qr.RelayURL)
	if err != nil {
		return err
	}
	if !validRoomID(qr.SessionID) || strings.TrimSpace(qr.ClaimToken) == "" {
		return errors.New("pairing QR code is incomplete")
	}
	invite, err := ParseInvite(inviteURL)
	if err != nil {
		return err
	}
	if invite.RelayURL != base {
		return errors.New("phone invitation must use the scanned relay")
	}
	desktopRaw, err := base64.RawURLEncoding.DecodeString(qr.PublicKey)
	if err != nil || len(desktopRaw) != pairingEphemeral {
		return errors.New("pairing QR code has an invalid public key")
	}
	desktopPublic, err := ecdh.X25519().NewPublicKey(desktopRaw)
	if err != nil {
		return err
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	shared, err := ephemeral.ECDH(desktopPublic)
	if err != nil {
		return err
	}
	key, err := hkdf.Key(sha256.New, shared, []byte(qr.SessionID), pairingPlainInfo, 32)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, pairingNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	payload := make([]byte, 0, pairingEphemeral+pairingNonceSize+len(inviteURL)+gcm.Overhead())
	payload = append(payload, ephemeral.PublicKey().Bytes()...)
	payload = append(payload, nonce...)
	payload = gcm.Seal(payload, nonce, []byte(strings.TrimSpace(inviteURL)), nil)
	body, err := json.Marshal(map[string]string{
		"ciphertext": base64.RawURLEncoding.EncodeToString(payload),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, base+"/v1/pair-sessions/"+url.PathEscape(qr.SessionID)+"/claim", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+qr.ClaimToken)
	resp, err := pairingHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusGone {
		return ErrPairingExpired
	}
	if resp.StatusCode >= 400 {
		return pairingHTTPError(resp)
	}
	return nil
}

func pairingHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

func pairingHTTPError(resp *http.Response) error {
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(msg))}
}
