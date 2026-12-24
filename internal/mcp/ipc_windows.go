//go:build windows

package mcp

import (
	"net"
)

func listenLocalIPC(string) (network, addr string, listener net.Listener, err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", nil, err
	}
	return IPCNetworkTCP, ln.Addr().String(), ln, nil
}
