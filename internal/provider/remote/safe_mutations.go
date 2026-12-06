package remote

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/11ucas/sonar/internal/provider"
)

func (p *DaemonProvider) CreateFile(ctx context.Context, path string, src io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL()+"/v1/fs/create?path="+url.QueryEscape(path), src)
	if err != nil {
		return err
	}
	client := &http.Client{Transport: p.client.Transport}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusConflict {
		return provider.ErrConflict
	}
	if resp.StatusCode != http.StatusNoContent {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("remote upload (%d): %s", resp.StatusCode, msg)
	}
	return nil
}

func (p *DaemonProvider) MkdirSingle(ctx context.Context, path string) error {
	return p.postJSON(ctx, "/v1/fs/mkdir-single", map[string]string{"path": path}, nil)
}

func (p *DaemonProvider) RenameNoReplace(ctx context.Context, oldPath, newPath string) error {
	return p.postJSON(ctx, "/v1/fs/rename-exclusive", map[string]string{"oldPath": oldPath, "newPath": newPath}, nil)
}

func (p *DaemonProvider) RemoveSingle(ctx context.Context, path string) error {
	return p.postJSON(ctx, "/v1/fs/remove-single", map[string]string{"path": path}, nil)
}
