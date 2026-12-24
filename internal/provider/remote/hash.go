package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

const daemonHashTimeout = 5 * time.Minute

var _ provider.Hasher = (*DaemonProvider)(nil)

// Hash asks a Sonar daemon/Connect host for a content hash when it advertises
// the capability. Older daemons or hosts that cannot hash fall back to a weak
// size+mtime comparison with the reason recorded on the result.
func (p *DaemonProvider) Hash(ctx context.Context, filePath string) (provider.HashResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return provider.HashResult{}, err
	}
	if !p.Capabilities().Hash {
		return p.weakHash(ctx, filePath, "daemon/connect host does not advertise content hash capability")
	}
	hashCtx := ctx
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		hashCtx, cancel = context.WithTimeout(ctx, daemonHashTimeout)
		defer cancel()
	}
	res, fallbackReason, err := p.remoteHash(hashCtx, filePath)
	if err != nil {
		return provider.HashResult{}, err
	}
	if fallbackReason != "" {
		return p.weakHash(hashCtx, filePath, fallbackReason)
	}
	if res.Confidence == provider.HashConfidenceStrong && strings.TrimSpace(res.Digest) != "" {
		return res, nil
	}
	if res.Confidence == provider.HashConfidenceWeak {
		if strings.TrimSpace(res.Reason) == "" {
			res.Reason = "daemon returned weak size+mtime comparison"
		}
		return res, nil
	}
	return p.weakHash(hashCtx, filePath, "daemon returned an incomplete content hash result")
}

func (p *DaemonProvider) remoteHash(ctx context.Context, filePath string) (provider.HashResult, string, error) {
	if strings.TrimSpace(filePath) == "" {
		return provider.HashResult{}, "", errors.New("hash path is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL()+"/v1/fs/hash?path="+url.QueryEscape(filePath), nil)
	if err != nil {
		return provider.HashResult{}, "", err
	}
	client := p.streamClient()
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return provider.HashResult{}, "", p.transportError(ctx, err)
	}
	defer resp.Body.Close()
	p.online.Store(true)
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotImplemented:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return provider.HashResult{}, fmt.Sprintf("daemon content hash endpoint unavailable (HTTP %d)", resp.StatusCode), nil
	}
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		statusErr := remoteHTTPStatusError(resp.StatusCode, "remote hash (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
		markTransportFailure(p, statusErr)
		return provider.HashResult{}, "", statusErr
	}
	var res provider.HashResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res); err != nil {
		return provider.HashResult{}, fmt.Sprintf("invalid daemon hash response: %v", err), nil
	}
	return res, "", nil
}

func (p *DaemonProvider) weakHash(ctx context.Context, filePath, reason string) (provider.HashResult, error) {
	entry, err := p.Stat(ctx, filePath)
	if err != nil {
		return provider.HashResult{}, err
	}
	return provider.WeakHash(entry, reason), nil
}
