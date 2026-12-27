package connectivity

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	maxTunnelMessage = 1 << 20
	writeChunkSize   = 64 << 10
)

// DialTunnel opens a relay WebSocket authenticated by a short-lived session ticket.
func DialTunnel(ctx context.Context, tunnelURL, ticket string) (*WSConn, error) {
	return dialTunnel(ctx, tunnelURL, ticket, newRelayHTTPClient(relayHTTPTimeout))
}

func dialTunnel(ctx context.Context, tunnelURL, ticket string, client *http.Client) (*WSConn, error) {
	ws, _, err := websocket.Dial(ctx, tunnelURL, &websocket.DialOptions{
		HTTPClient: client,
		HTTPHeader: http.Header{
			"Authorization": []string{"Bearer " + ticket},
		},
	})
	if err != nil {
		return nil, err
	}
	ws.SetReadLimit(maxTunnelMessage)
	return NewWSConn(ws), nil
}

// WSConn adapts a binary WebSocket into a net.Conn byte stream.
type WSConn struct {
	ws *websocket.Conn

	readMu sync.Mutex
	read   []byte

	writeMu sync.Mutex

	deadlineMu    sync.Mutex
	readDeadline  time.Time
	writeDeadline time.Time
}

func NewWSConn(ws *websocket.Conn) *WSConn {
	ws.SetReadLimit(maxTunnelMessage)
	return &WSConn{ws: ws}
}

func (c *WSConn) Read(p []byte) (int, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()
	for len(c.read) == 0 {
		ctx, cancel := c.contextFor(c.currentReadDeadline())
		_, data, err := c.ws.Read(ctx)
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return 0, timeoutError{}
			}
			return 0, err
		}
		c.read = data
	}
	n := copy(p, c.read)
	c.read = c.read[n:]
	return n, nil
}

func (c *WSConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	written := 0
	for len(p) > 0 {
		n := min(len(p), writeChunkSize)
		ctx, cancel := c.contextFor(c.currentWriteDeadline())
		err := c.ws.Write(ctx, websocket.MessageBinary, p[:n])
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return written, timeoutError{}
			}
			return written, err
		}
		written += n
		p = p[n:]
	}
	return written, nil
}

func (c *WSConn) Close() error {
	err := c.ws.Close(websocket.StatusNormalClosure, "")
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (c *WSConn) LocalAddr() net.Addr  { return tunnelAddr("sonar-connect-local") }
func (c *WSConn) RemoteAddr() net.Addr { return tunnelAddr("sonar-connect-relay") }
func (c *WSConn) SetReadDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	c.deadlineMu.Unlock()
	return nil
}
func (c *WSConn) SetWriteDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.writeDeadline = t
	c.deadlineMu.Unlock()
	return nil
}
func (c *WSConn) SetDeadline(t time.Time) error {
	_ = c.SetReadDeadline(t)
	return c.SetWriteDeadline(t)
}

func (c *WSConn) currentReadDeadline() time.Time {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	return c.readDeadline
}

func (c *WSConn) currentWriteDeadline() time.Time {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	return c.writeDeadline
}

func (c *WSConn) contextFor(deadline time.Time) (context.Context, context.CancelFunc) {
	if deadline.IsZero() {
		return context.WithCancel(context.Background())
	}
	return context.WithDeadline(context.Background(), deadline)
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

type tunnelAddr string

func (a tunnelAddr) Network() string { return "sonar-connect" }
func (a tunnelAddr) String() string  { return string(a) }

var _ net.Conn = (*WSConn)(nil)
var _ io.ReadWriteCloser = (*WSConn)(nil)
