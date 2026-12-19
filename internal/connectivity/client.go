package connectivity

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
)

// RelayEndpoint is the synthetic inner HTTP origin used for every relayed request.
// The relay WebSocket transport carries the bytes; this hostname must never be resolved.
const RelayEndpoint = "https://sonar-connect.invalid"

// RelayConfig contains the persisted fields needed to reconnect to a relay host.
type RelayConfig struct {
	RelayURL    string
	RoomID      string
	Fingerprint string
	ClientToken string
}

// PairResult contains the information needed to persist a relay host.
type PairResult struct {
	HostID       string
	Name         string
	HomeDir      string
	OS           string
	Favorites    *[]provider.Favorite
	Fingerprint  string
	RelayURL     string
	RoomID       string
	ClientToken  string
	Capabilities *provider.Capabilities
}

// NewTransport returns an HTTP/1.1 mTLS transport carried over relay WebSockets.
func NewTransport(cfg RelayConfig, localID *daemon.Identity) (*http.Transport, error) {
	if localID == nil {
		return nil, errors.New("local identity is required")
	}
	worker, err := NewWorkerClient(cfg.RelayURL, "")
	if err != nil {
		return nil, err
	}
	dialer := &relayDialer{
		worker:      worker,
		roomID:      cfg.RoomID,
		clientToken: strings.TrimSpace(cfg.ClientToken),
	}
	return &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion:            tls.VersionTLS13,
			Certificates:          []tls.Certificate{localID.TLSCert},
			InsecureSkipVerify:    true,
			VerifyPeerCertificate: daemon.VerifyPinnedCert(cfg.Fingerprint),
			NextProtos:            []string{"http/1.1"},
		},
	}, nil
}

// PairWithInvite performs a zero-config relay pairing. The invitation secret is
// only submitted after the pinned inner TLS connection is established.
func PairWithInvite(ctx context.Context, inviteURL, clientName string, localID *daemon.Identity) (PairResult, error) {
	invite, err := ParseInvite(inviteURL)
	if err != nil {
		return PairResult{}, err
	}
	transport, err := NewTransport(RelayConfig{
		RelayURL:    invite.RelayURL,
		RoomID:      invite.RoomID,
		Fingerprint: invite.Fingerprint,
	}, localID)
	if err != nil {
		return PairResult{}, err
	}
	client := &http.Client{Transport: transport, Timeout: 20 * time.Second}
	defer transport.CloseIdleConnections()

	payload, err := json.Marshal(daemon.PairRequest{
		Code:       invite.Secret,
		ClientName: clientName,
		CertPEM:    string(localID.CertPEM),
		Platform:   runtime.GOOS,
	})
	if err != nil {
		return PairResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, RelayEndpoint+"/v1/pair", bytes.NewReader(payload))
	if err != nil {
		return PairResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return PairResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return PairResult{}, fmt.Errorf("pair failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var pr daemon.PairResponse
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		return PairResult{}, err
	}
	if !strings.EqualFold(strings.TrimSpace(pr.Fingerprint), invite.Fingerprint) {
		return PairResult{}, errors.New("host certificate fingerprint does not match invitation")
	}
	if strings.TrimSpace(pr.RelayClientToken) == "" {
		return PairResult{}, errors.New("relay host did not issue a reconnect token")
	}
	return PairResult{
		HostID:       pr.HostID,
		Name:         pr.Name,
		HomeDir:      pr.HomeDir,
		OS:           pr.OS,
		Favorites:    favorites.CloneOptional(pr.Favorites),
		Fingerprint:  invite.Fingerprint,
		RelayURL:     invite.RelayURL,
		RoomID:       invite.RoomID,
		ClientToken:  pr.RelayClientToken,
		Capabilities: pr.Capabilities,
	}, nil
}

type relayDialer struct {
	worker      *WorkerClient
	roomID      string
	clientToken string
}

func (d *relayDialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	var (
		ticket SessionTicket
		err    error
	)
	if d.clientToken != "" {
		ticket, err = d.worker.CreateReconnectSession(ctx, d.roomID, d.clientToken)
	} else {
		ticket, err = d.worker.CreateClientSession(ctx, d.roomID, "")
	}
	if err != nil {
		return nil, err
	}
	return d.worker.DialTunnel(ctx, d.roomID, ticket.Ticket)
}
