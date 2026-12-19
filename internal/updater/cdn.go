package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	releaseManifestSchema  = 1
	releaseManifestTimeout = 10 * time.Second
	releaseManifestMaxSize = 4 << 20
)

type releaseManifest struct {
	SchemaVersion int                    `json:"schema_version"`
	Channel       string                 `json:"channel"`
	Version       string                 `json:"version"`
	Tag           string                 `json:"tag"`
	ReleaseURL    string                 `json:"release_url"`
	PublishedAt   time.Time              `json:"published_at"`
	ChecksumsURL  string                 `json:"checksums_url"`
	Assets        []releaseManifestAsset `json:"assets"`
}

type releaseManifestAsset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	URL    string `json:"url"`
}

func (m *Manager) fetchLatestReleaseFromManifest(ctx context.Context, manifestURL string) (*ReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Sonar/"+strings.TrimSpace(m.opts.CurrentVersion))
	req.Header.Set("Accept", "application/json")

	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release manifest returned HTTP %d", resp.StatusCode)
	}

	var manifest releaseManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, releaseManifestMaxSize)).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decode release manifest: %w", err)
	}
	if manifest.SchemaVersion != releaseManifestSchema {
		return nil, fmt.Errorf("unsupported release manifest schema %d", manifest.SchemaVersion)
	}
	if manifest.Channel != "" && manifest.Channel != "stable" {
		return nil, fmt.Errorf("release manifest channel %q is not stable", manifest.Channel)
	}

	ver := strings.TrimSpace(manifest.Version)
	ver = strings.TrimPrefix(ver, "v")
	ver = strings.TrimPrefix(ver, "V")
	if ver == "" {
		return nil, fmt.Errorf("release manifest has empty version")
	}
	tag := strings.TrimSpace(manifest.Tag)
	if tag == "" {
		tag = "v" + ver
	}

	wantAsset, err := ExpectedAssetName(ver, m.opts.GOOS, m.opts.GOARCH)
	if err != nil {
		return nil, err
	}
	var asset *releaseManifestAsset
	for i := range manifest.Assets {
		if manifest.Assets[i].Name == wantAsset {
			asset = &manifest.Assets[i]
			break
		}
	}
	if asset == nil {
		return nil, fmt.Errorf("release manifest %s does not include asset %s", tag, wantAsset)
	}
	if strings.TrimSpace(asset.URL) == "" {
		return nil, fmt.Errorf("release manifest %s is missing the download URL for %s", tag, wantAsset)
	}
	if strings.TrimSpace(manifest.ChecksumsURL) == "" {
		return nil, fmt.Errorf("release manifest %s is missing checksums_url", tag)
	}

	base, err := url.Parse(manifestURL)
	if err != nil {
		return nil, err
	}
	assetURL, err := resolveManifestURL(base, asset.URL)
	if err != nil {
		return nil, fmt.Errorf("resolve asset URL: %w", err)
	}
	checksumURL, err := resolveManifestURL(base, manifest.ChecksumsURL)
	if err != nil {
		return nil, fmt.Errorf("resolve checksum URL: %w", err)
	}
	releaseURL := strings.TrimSpace(manifest.ReleaseURL)
	if releaseURL == "" {
		releaseURL = "https://github.com/" + DefaultRepo + "/releases/tag/" + url.PathEscape(tag)
	}

	return &ReleaseInfo{
		Version:     ver,
		Tag:         tag,
		ReleaseURL:  releaseURL,
		PublishedAt: manifest.PublishedAt,
		AssetName:   asset.Name,
		AssetURL:    assetURL,
		AssetSize:   asset.Size,
		ChecksumURL: checksumURL,
	}, nil
}

func resolveManifestURL(base *url.URL, raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	if parsed.IsAbs() {
		return parsed.String(), nil
	}
	if base == nil {
		return "", fmt.Errorf("missing base URL")
	}
	return base.ResolveReference(parsed).String(), nil
}
