package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
)

// BeginOrResumeUpload starts or resumes a chunked upload session on the remote daemon.
func (p *DaemonProvider) BeginOrResumeUpload(ctx context.Context, sessionID, targetPath string, totalSize int64, mode uint32, modTime time.Time) (provider.UploadSessionInfo, error) {
	if !p.Capabilities().ResumableUpload {
		return provider.UploadSessionInfo{}, provider.ErrUnsupported
	}
	var modNs int64
	if !modTime.IsZero() && modTime.Unix() > 0 {
		modNs = modTime.UnixNano()
	}
	var resp daemon.UploadInitResponse
	err := p.postJSONWithClient(p.streamClient(), ctx, "/v1/fs/upload/init", daemon.UploadInitRequest{
		SessionID:  sessionID,
		TargetPath: targetPath,
		TotalSize:  totalSize,
		Mode:       mode,
		ModTimeNs:  modNs,
	}, &resp)
	if err != nil {
		return provider.UploadSessionInfo{}, err
	}
	return provider.UploadSessionInfo{
		SessionID: resp.SessionID,
		Offset:    resp.Offset,
	}, nil
}

// WriteUploadChunk streams one chunk at offset to the remote daemon staging file.
func (p *DaemonProvider) WriteUploadChunk(ctx context.Context, sessionID, targetPath string, offset int64, data io.Reader, length int64) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, p.baseURL()+"/v1/fs/upload/chunk?sessionId="+url.QueryEscape(sessionID), data)
	if err != nil {
		return offset, err
	}
	req.Header.Set("X-Sonar-Offset", strconv.FormatInt(offset, 10))
	if length >= 0 {
		req.ContentLength = length
	}
	resp, err := p.streamClient().Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return offset, err
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented {
		return offset, provider.ErrUnsupported
	}
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return offset, fmt.Errorf("remote upload chunk (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	var out struct {
		Offset int64 `json:"offset"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return offset, err
	}
	return out.Offset, nil
}

// CommitUpload atomically finalizes a staged upload session on the remote daemon.
func (p *DaemonProvider) CommitUpload(ctx context.Context, sessionID, targetPath string, overwrite bool, mode uint32, modTime time.Time) error {
	var modNs int64
	if !modTime.IsZero() && modTime.Unix() > 0 {
		modNs = modTime.UnixNano()
	}
	return p.postJSONWithClient(p.streamClient(), ctx, "/v1/fs/upload/commit", daemon.UploadCommitRequest{
		SessionID:  sessionID,
		TargetPath: targetPath,
		Overwrite:  overwrite,
		Mode:       mode,
		ModTimeNs:  modNs,
	}, nil)
}

// AbortUpload deletes staged data for a canceled upload session.
func (p *DaemonProvider) AbortUpload(ctx context.Context, sessionID, targetPath string) error {
	if sessionID == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, p.baseURL()+"/v1/fs/upload/abort?sessionId="+url.QueryEscape(sessionID), nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// SupportsArchiveTransfer reports whether the remote daemon supports native .tar.gz pack/extract.
func (p *DaemonProvider) SupportsArchiveTransfer(ctx context.Context) bool {
	return p.Capabilities().ArchiveTransfer
}

// ArchiveTempPath returns the hidden temporary archive path on the remote daemon.
func (p *DaemonProvider) ArchiveTempPath(destDir, taskID string) string {
	name := ".sonar-pkg-" + taskID + ".tar.gz"
	if strings.EqualFold(p.HostOS(), "windows") || strings.Contains(destDir, `\`) {
		trimmed := strings.TrimRight(destDir, `\/`)
		if trimmed == "" {
			return name
		}
		return trimmed + `\` + name
	}
	return path.Join(path.Clean(destDir), name)
}

// PackArchive instructs the remote daemon to pack relPaths inside baseDir into archivePath.
func (p *DaemonProvider) PackArchive(ctx context.Context, baseDir string, relPaths []string, archivePath string) (int64, error) {
	if !p.Capabilities().ArchiveTransfer {
		return 0, provider.ErrUnsupported
	}
	var resp daemon.ArchivePackResponse
	err := p.postJSONWithClient(p.streamClient(), ctx, "/v1/fs/archive/pack", daemon.ArchivePackRequest{
		BaseDir:     baseDir,
		RelPaths:    relPaths,
		ArchivePath: archivePath,
	}, &resp)
	if err != nil {
		return 0, err
	}
	return resp.Size, nil
}

// ExtractArchive instructs the remote daemon to safely extract archivePath into destDir.
func (p *DaemonProvider) ExtractArchive(ctx context.Context, archivePath, destDir string) error {
	if !p.Capabilities().ArchiveTransfer {
		return provider.ErrUnsupported
	}
	return p.postJSONWithClient(p.streamClient(), ctx, "/v1/fs/archive/extract", daemon.ArchiveExtractRequest{
		ArchivePath: archivePath,
		DestDir:     destDir,
	}, nil)
}

// RemoveArchive removes a temporary .sonar-pkg-* archive file on the remote daemon.
func (p *DaemonProvider) RemoveArchive(ctx context.Context, archivePath string) error {
	if !p.Capabilities().ArchiveTransfer {
		return p.DeletePermanent(ctx, archivePath)
	}
	return p.postJSONWithClient(p.client, ctx, "/v1/fs/archive/remove", daemon.ArchiveRemoveRequest{
		ArchivePath: archivePath,
	}, nil)
}

func (p *DaemonProvider) postJSONWithClient(client *http.Client, ctx context.Context, endpoint string, body any, dst any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			p.online.Store(false)
		}
		return err
	}
	defer resp.Body.Close()
	p.online.Store(true)
	if resp.StatusCode == http.StatusConflict {
		return provider.ErrConflict
	}
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented {
		return provider.ErrUnsupported
	}
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	if dst != nil {
		return json.NewDecoder(resp.Body).Decode(dst)
	}
	return nil
}
