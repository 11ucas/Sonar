package connectivity

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// WorkerClient talks to a self-hosted Sonar Connect Cloudflare relay.
type WorkerClient struct {
	baseURL    string
	hostSecret string
	http       *http.Client
}

// HTTPError is a non-success response from the relay.
type HTTPError struct {
	StatusCode int
	Message    string
}

func (e *HTTPError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("relay HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("relay HTTP %d: %s", e.StatusCode, e.Message)
}

// IsRelayAuthError reports a deterministic authentication rejection. Retrying
// with the same room credentials cannot recover from this class of error.
func IsRelayAuthError(err error) bool {
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		return false
	}
	return httpErr.StatusCode == http.StatusUnauthorized || httpErr.StatusCode == http.StatusForbidden
}

type RoomCredentials struct {
	RoomID    string `json:"roomId"`
	HostToken string `json:"hostToken"`
}

type SessionTicket struct {
	Ticket    string `json:"ticket"`
	RoomID    string `json:"roomId"`
	ExpiresAt int64  `json:"expiresAt"`
	Role      string `json:"role"`
}

type sessionRequest struct {
	Role      string `json:"role"`
	SessionID string `json:"sessionId,omitempty"`
}

func NewWorkerClient(relayURL, hostSecret string) (*WorkerClient, error) {
	base, err := normalizeRelayURL(relayURL)
	if err != nil {
		return nil, err
	}
	return &WorkerClient{
		baseURL:    base,
		hostSecret: strings.TrimSpace(hostSecret),
		http:       newRelayHTTPClient(relayHTTPTimeout),
	}, nil
}

func (c *WorkerClient) BaseURL() string { return c.baseURL }

func (c *WorkerClient) CreateRoom(ctx context.Context) (RoomCredentials, error) {
	var out RoomCredentials
	req, err := c.newJSONRequest(ctx, http.MethodPost, "/v1/rooms", map[string]any{})
	if err != nil {
		return out, err
	}
	if c.hostSecret != "" {
		req.Header.Set("X-Sonar-Host-Secret", c.hostSecret)
	}
	return out, c.doJSON(req, &out)
}

// SetGuestWindow opens or closes admission for new relay pairings. A
// non-positive ttl opens the window until it is explicitly closed or the host
// goes offline; a positive ttl opens a time-limited window instead.
func (c *WorkerClient) SetGuestWindow(ctx context.Context, roomID, hostToken string, open bool, ttl time.Duration) error {
	method := http.MethodPut
	var body any = map[string]any{}
	if !open {
		method = http.MethodDelete
		body = nil
	} else if ttl > 0 {
		body = map[string]any{"ttlSeconds": int(ttl / time.Second)}
	}
	req, err := c.newJSONRequest(ctx, method, "/v1/rooms/"+url.PathEscape(roomID)+"/guest", body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+hostToken)
	return c.doJSON(req, nil)
}

func (c *WorkerClient) CreateClientSession(ctx context.Context, roomID, clientToken string) (SessionTicket, error) {
	return c.createSession(ctx, roomID, "", sessionRequest{Role: "client"})
}

func (c *WorkerClient) CreateHostSession(ctx context.Context, roomID, hostToken, sessionID string) (SessionTicket, error) {
	return c.createSession(ctx, roomID, hostToken, sessionRequest{Role: "host", SessionID: sessionID})
}

func (c *WorkerClient) CreateReconnectSession(ctx context.Context, roomID, clientToken string) (SessionTicket, error) {
	var out SessionTicket
	req, err := c.newJSONRequest(ctx, http.MethodPost, "/v1/rooms/"+url.PathEscape(roomID)+"/sessions", sessionRequest{Role: "client"})
	if err != nil {
		return out, err
	}
	req.Header.Set("Authorization", "Bearer "+clientToken)
	return out, c.doJSON(req, &out)
}

func (c *WorkerClient) createSession(ctx context.Context, roomID, bearer string, body sessionRequest) (SessionTicket, error) {
	var out SessionTicket
	req, err := c.newJSONRequest(ctx, http.MethodPost, "/v1/rooms/"+url.PathEscape(roomID)+"/sessions", body)
	if err != nil {
		return out, err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	return out, c.doJSON(req, &out)
}

func (c *WorkerClient) RegisterPeer(ctx context.Context, roomID, hostToken, fingerprint, name, peerTokenHash string) error {
	req, err := c.newJSONRequest(ctx, http.MethodPost, "/v1/rooms/"+url.PathEscape(roomID)+"/peers", map[string]string{
		"fingerprint": fingerprint,
		"name":        name,
		"tokenHash":   peerTokenHash,
	})
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+hostToken)
	return c.doJSON(req, nil)
}

func (c *WorkerClient) RevokePeer(ctx context.Context, roomID, hostToken, fingerprint string) error {
	req, err := c.newJSONRequest(ctx, http.MethodDelete, "/v1/rooms/"+url.PathEscape(roomID)+"/peers/"+url.PathEscape(fingerprint), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+hostToken)
	return c.doJSON(req, nil)
}

func (c *WorkerClient) OpenHostControl(ctx context.Context, roomID, hostToken string) (*websocket.Conn, error) {
	wsBase, err := websocketURL(c.baseURL)
	if err != nil {
		return nil, err
	}
	ws, resp, err := websocket.Dial(ctx, wsBase+"/v1/rooms/"+url.PathEscape(roomID)+"/control", &websocket.DialOptions{
		HTTPClient: c.http,
		HTTPHeader: http.Header{"Authorization": []string{"Bearer " + hostToken}},
	})
	if err != nil {
		if resp != nil && resp.StatusCode >= 400 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(body))}
		}
		return nil, err
	}
	ws.SetReadLimit(maxTunnelMessage)
	return ws, nil
}

func (c *WorkerClient) DialTunnel(ctx context.Context, roomID, ticket string) (*WSConn, error) {
	wsBase, err := websocketURL(c.baseURL)
	if err != nil {
		return nil, err
	}
	return dialTunnel(ctx, wsBase+"/v1/rooms/"+url.PathEscape(roomID)+"/tunnel", ticket, c.http)
}

func (c *WorkerClient) newJSONRequest(ctx context.Context, method, path string, body any) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func (c *WorkerClient) doJSON(req *http.Request, dst any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &HTTPError{StatusCode: resp.StatusCode, Message: strings.TrimSpace(string(msg))}
	}
	if dst == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("decode relay response: %w", err)
	}
	return nil
}

func websocketURL(base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", errors.New("unsupported relay URL scheme")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
