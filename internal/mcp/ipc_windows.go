//go:build windows

package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"path/filepath"

	winio "github.com/Microsoft/go-winio"
)

func listenLocalIPC(dataDir string) (network, addr string, listener net.Listener, err error) {
	abs := filepath.Clean(dataDir)
	sum := sha256.Sum256([]byte(abs))
	pipePath := "\\\\.\\pipe\\sonar-mcp-" + hex.EncodeToString(sum[:8])
	cfg := &winio.PipeConfig{
		SecurityDescriptor: "D:P(A;;GA;;;OW)",
		InputBufferSize:    65536,
		OutputBufferSize:   65536,
	}
	ln, err := winio.ListenPipe(pipePath, cfg)
	if err != nil {
		return "", "", nil, err
	}
	return IPCNetworkPipe, pipePath, ln, nil
}

func dialLocalIPC(ctx context.Context, network, addr string) (net.Conn, error) {
	if network == IPCNetworkPipe {
		return winio.DialPipeContext(ctx, addr)
	}
	d := net.Dialer{}
	return d.DialContext(ctx, "tcp", addr)
}
