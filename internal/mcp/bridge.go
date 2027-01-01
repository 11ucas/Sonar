package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// BridgeOptions configures the thin stdio-to-gateway bridge.
type BridgeOptions struct {
	Info       DiscoveryInfo
	ClientName string
}

// HTTPClientForDiscovery returns an HTTP client that reaches the gateway over
// its Unix socket or loopback TCP address.
func HTTPClientForDiscovery(info DiscoveryInfo) *http.Client {
	transport := &http.Transport{}
	if strings.EqualFold(info.IPCNetwork, IPCNetworkUnix) || strings.EqualFold(info.IPCNetwork, IPCNetworkPipe) {
		network, addr := info.IPCNetwork, info.IPCAddr
		transport.DisableCompression = true
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialLocalIPC(ctx, network, addr)
		}
	}
	return &http.Client{Transport: transport, Timeout: 0}
}

type staticBearerTransport struct {
	base  http.RoundTripper
	token string
}

func (t staticBearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(clone)
}

// MCPHTTPClientForDiscovery returns an HTTP client that authenticates every
// request with the discovery token. It works with the official MCP SDK client,
// which otherwise sends no Authorization header for a static bearer token.
func MCPHTTPClientForDiscovery(info DiscoveryInfo) *http.Client {
	client := HTTPClientForDiscovery(info)
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = staticBearerTransport{base: base, token: info.Token}
	return client
}

func bridgeEndpoint(info DiscoveryInfo) string {
	if strings.EqualFold(info.IPCNetwork, IPCNetworkTCP) {
		return "http://" + info.IPCAddr + "/mcp"
	}
	if strings.EqualFold(info.IPCNetwork, IPCNetworkPipe) {
		return "http://pipe/mcp"
	}
	return "http://unix/mcp"
}

// RunBridge forwards newline-delimited JSON-RPC frames from in to the gateway
// and writes each response as a single newline-delimited frame to out. It
// preserves Mcp-Session-Id and handles JSON and SSE responses.
func RunBridge(ctx context.Context, in io.Reader, out io.Writer, opts BridgeOptions) error {
	if opts.Info.Token == "" || opts.Info.IPCAddr == "" {
		return errors.New("mcp: gateway discovery information is incomplete")
	}
	client := HTTPClientForDiscovery(opts.Info)
	endpoint := bridgeEndpoint(opts.Info)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	writer := bufio.NewWriter(out)
	defer writer.Flush()

	var (
		sessionID string
		writeMu   sync.Mutex
		wg        sync.WaitGroup
	)
	writeFrame := func(data []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		if _, err := writer.Write(bytes.TrimSpace(data)); err != nil {
			return err
		}
		if err := writer.WriteByte('\n'); err != nil {
			return err
		}
		return writer.Flush()
	}

	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var envelope struct {
			ID json.RawMessage `json:"id"`
		}
		if err := json.Unmarshal(line, &envelope); err != nil {
			if err := writeFrame(jsonRPCParseError()); err != nil {
				return err
			}
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(line))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+opts.Info.Token)
		if opts.ClientName != "" {
			req.Header.Set("X-Sonar-MCP-Client", opts.ClientName)
		}
		if sessionID != "" {
			req.Header.Set("Mcp-Session-Id", sessionID)
		}
		resp, err := client.Do(req)
		if err != nil {
			if err := writeFrame(jsonRPCError(envelope.ID, -32000, err.Error())); err != nil {
				return err
			}
			continue
		}
		if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
			sessionID = sid
		}
		contentType := resp.Header.Get("Content-Type")
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			_ = resp.Body.Close()
			if err := writeFrame(jsonRPCError(envelope.ID, -32000, fmt.Sprintf("gateway HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))); err != nil {
				return err
			}
			continue
		}
		if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
			wg.Add(1)
			go func(body io.ReadCloser, id json.RawMessage) {
				defer wg.Done()
				defer body.Close()
				_ = consumeSSE(body, writeFrame)
			}(resp.Body, envelope.ID)
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
		_ = resp.Body.Close()
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(body)) > 0 {
			if err := writeFrame(body); err != nil {
				return err
			}
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		wg.Wait()
		return err
	}
	wg.Wait()
	return nil
}

func consumeSSE(body io.Reader, writeFrame func([]byte) error) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var data bytes.Buffer
	flush := func() error {
		if data.Len() == 0 {
			return nil
		}
		payload := append([]byte(nil), data.Bytes()...)
		data.Reset()
		return writeFrame(payload)
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			data.WriteString(strings.TrimPrefix(line, "data:"))
			data.WriteByte('\n')
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return scanner.Err()
}

func jsonRPCParseError() []byte {
	return jsonRPCError(nil, -32700, "parse error")
}

func jsonRPCError(id json.RawMessage, code int, message string) []byte {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	data, _ := json.Marshal(payload)
	return data
}

// WaitForGateway polls DiscoverGateway until the deadline and returns the
// live discovery document.
func WaitForGateway(dataDir string, timeout time.Duration) (DiscoveryInfo, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if info, ok := DiscoverGateway(dataDir); ok {
			return info, true
		}
		if time.Now().After(deadline) {
			return DiscoveryInfo{}, false
		}
		time.Sleep(200 * time.Millisecond)
	}
}
