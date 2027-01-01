//go:build unix

package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

func listenLocalIPC(dataDir string) (network, addr string, listener net.Listener, err error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", "", nil, err
	}
	socketPath := filepath.Join(dataDir, "mcp.sock")
	if st, statErr := os.Lstat(socketPath); statErr == nil {
		if st.Mode()&os.ModeSocket != 0 {
			if err := os.Remove(socketPath); err != nil {
				return "", "", nil, err
			}
		} else {
			return "", "", nil, fmt.Errorf("mcp: refusing to replace non-socket %s", socketPath)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", "", nil, statErr
	}
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return "", "", nil, err
	}
	if err := os.Chmod(socketPath, 0o600); err != nil {
		_ = ln.Close()
		return "", "", nil, err
	}
	return IPCNetworkUnix, socketPath, ln, nil
}

func dialLocalIPC(ctx context.Context, network, addr string) (net.Conn, error) {
	d := net.Dialer{}
	return d.DialContext(ctx, "unix", addr)
}
