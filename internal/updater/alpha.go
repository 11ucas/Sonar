package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	alphaMarker         = "-alpha."
	alphaIndexSchema    = 1
	alphaIndexTimeout   = 10 * time.Second
	maxReleasePages     = 20
	releasesPerPage     = 100
	releasePageMaxBytes = 8 << 20
)

type alphaIndexManifest struct {
	SchemaVersion int         `json:"schema_version"`
	GeneratedAt   time.Time   `json:"generated_at"`
	Releases      []ghRelease `json:"releases"`
}

// RefreshAlphas loads the latest installable alpha of each feature branch.
// A list failure leaves the stable-update state untouched.
func (m *Manager) RefreshAlphas() {
	if m == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = m.LoadAlphas(ctx)
	}()
}

// LoadAlphas fetches published GitHub prereleases and keeps the newest
// installable alpha for each feature slug.
func (m *Manager) LoadAlphas(ctx context.Context) ([]ReleaseInfo, error) {
	m.mu.Lock()
	if m.state.AlphasLoading {
		cur := append([]ReleaseInfo(nil), m.state.Alphas...)
		m.mu.Unlock()
		return cur, nil
	}
	m.state.AlphasLoading = true
	m.state.AlphasErr = ""
	snap, cbs := m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)

	rels, err := m.fetchAlphaReleases(ctx)

	m.mu.Lock()
	m.state.AlphasLoading = false
	m.state.AlphasLoaded = true
	if err != nil {
		m.state.AlphasErr = err.Error()
	} else {
		m.state.Alphas = rels
		m.state.AlphasErr = ""
	}
	out := append([]ReleaseInfo(nil), m.state.Alphas...)
	snap, cbs = m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)
	return out, err
}

func (m *Manager) fetchAlphaReleases(ctx context.Context) ([]ReleaseInfo, error) {
	var indexErr error
	if indexURL := strings.TrimSpace(m.opts.AlphaIndexURL); indexURL != "" {
		indexCtx, cancel := context.WithTimeout(ctx, alphaIndexTimeout)
		all, err := m.fetchAlphaIndex(indexCtx, indexURL)
		cancel()
		if err == nil {
			return selectLatestAlphas(all, m.opts.GOOS, m.opts.GOARCH), nil
		}
		indexErr = err
	}

	all, apiErr := m.fetchAlphaReleasesFromAPI(ctx)
	if apiErr == nil {
		return selectLatestAlphas(all, m.opts.GOOS, m.opts.GOARCH), nil
	}
	if indexErr != nil {
		return nil, fmt.Errorf("alpha index unavailable: %v; GitHub API fallback: %w", indexErr, apiErr)
	}
	return nil, apiErr
}

func (m *Manager) fetchAlphaIndex(ctx context.Context, indexURL string) ([]ghRelease, error) {
	req, err := m.newRequest(ctx, indexURL)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Alpha index returned HTTP %d", resp.StatusCode)
	}

	var manifest alphaIndexManifest
	if err := json.NewDecoder(io.LimitReader(resp.Body, releasePageMaxBytes)).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decode alpha index: %w", err)
	}
	if manifest.SchemaVersion != alphaIndexSchema {
		return nil, fmt.Errorf("unsupported alpha index schema %d", manifest.SchemaVersion)
	}
	return manifest.Releases, nil
}

func (m *Manager) fetchAlphaReleasesFromAPI(ctx context.Context) ([]ghRelease, error) {
	listURL := releasesCollectionURL(m.opts.APIURL)
	var all []ghRelease
	for page := 1; page <= maxReleasePages; page++ {
		batch, err := m.fetchReleasePage(ctx, listURL, page)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < releasesPerPage {
			break
		}
	}
	return all, nil
}

func releasesCollectionURL(apiURL string) string {
	u := strings.TrimRight(strings.TrimSpace(apiURL), "/")
	if strings.HasSuffix(u, "/releases/latest") {
		return strings.TrimSuffix(u, "/latest")
	}
	if u == "" {
		return "https://api.github.com/repos/" + DefaultRepo + "/releases"
	}
	return u
}

func (m *Manager) fetchReleasePage(ctx context.Context, listURL string, page int) ([]ghRelease, error) {
	u, err := url.Parse(listURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("per_page", fmt.Sprintf("%d", releasesPerPage))
	q.Set("page", fmt.Sprintf("%d", page))
	u.RawQuery = q.Encode()

	req, err := m.newRequest(ctx, u.String())
	if err != nil {
		return nil, err
	}
	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, alphaAPIStatusError(resp)
	}
	var batch []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, releasePageMaxBytes)).Decode(&batch); err != nil {
		return nil, fmt.Errorf("decode release list: %w", err)
	}
	return batch, nil
}

func alphaAPIStatusError(resp *http.Response) error {
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests {
		return fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	resetAt := ""
	if raw := strings.TrimSpace(resp.Header.Get("X-RateLimit-Reset")); raw != "" {
		if sec, err := strconv.ParseInt(raw, 10, 64); err == nil {
			resetAt = time.Unix(sec, 0).UTC().Format(time.RFC3339)
		}
	}
	if resp.Header.Get("X-RateLimit-Remaining") == "0" || resetAt != "" {
		if resetAt != "" {
			return fmt.Errorf("GitHub API rate limit exceeded; resets at %s", resetAt)
		}
		return errors.New("GitHub API rate limit exceeded")
	}
	return fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
}

func selectLatestAlphas(releases []ghRelease, goos, goarch string) []ReleaseInfo {
	best := make(map[string]ReleaseInfo)
	for _, gh := range releases {
		slug, info, ok := alphaReleaseInfo(gh, goos, goarch)
		if !ok {
			continue
		}
		prev, exists := best[slug]
		if !exists || info.PublishedAt.After(prev.PublishedAt) {
			best[slug] = info
		}
	}
	out := make([]ReleaseInfo, 0, len(best))
	for _, rel := range best {
		out = append(out, rel)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].PublishedAt.Equal(out[j].PublishedAt) {
			return out[i].PublishedAt.After(out[j].PublishedAt)
		}
		return out[i].Version > out[j].Version
	})
	return out
}

func alphaReleaseInfo(gh ghRelease, goos, goarch string) (string, ReleaseInfo, bool) {
	if gh.Draft || !gh.Prerelease {
		return "", ReleaseInfo{}, false
	}
	slug, version, ok := parseAlphaTag(gh.TagName)
	if !ok {
		return "", ReleaseInfo{}, false
	}
	want, err := ExpectedAssetName(version, goos, goarch)
	if err != nil {
		return "", ReleaseInfo{}, false
	}
	var asset *ghAsset
	var checksumURL string
	for i := range gh.Assets {
		item := &gh.Assets[i]
		if item.Name == want {
			asset = item
		} else if item.Name == "SHA256SUMS.txt" {
			checksumURL = item.BrowserDownloadURL
		}
	}
	if asset == nil || asset.BrowserDownloadURL == "" || checksumURL == "" {
		return "", ReleaseInfo{}, false
	}
	tag := strings.TrimSpace(gh.TagName)
	return slug, ReleaseInfo{
		Version:     version,
		Tag:         tag,
		ReleaseURL:  gh.HTMLURL,
		PublishedAt: gh.PublishedAt,
		AssetName:   asset.Name,
		AssetURL:    asset.BrowserDownloadURL,
		AssetSize:   asset.Size,
		ChecksumURL: checksumURL,
	}, true
}

// parseAlphaTag accepts vX.Y.Z-alpha.<slug>.<sha>. Slug matches the release
// script: lowercase letters, digits, and hyphens. The sha is the last dot segment.
func parseAlphaTag(tag string) (slug, version string, ok bool) {
	version = strings.TrimSpace(tag)
	version = strings.TrimPrefix(version, "v")
	version = strings.TrimPrefix(version, "V")
	lower := strings.ToLower(version)
	idx := strings.Index(lower, alphaMarker)
	if idx <= 0 {
		return "", "", false
	}
	base := lower[:idx]
	if strings.Contains(base, "-") {
		return "", "", false
	}
	if _, parsed := parseSemver(base); !parsed {
		return "", "", false
	}
	rest := lower[idx+len(alphaMarker):]
	dot := strings.LastIndex(rest, ".")
	if dot <= 0 || dot >= len(rest)-1 {
		return "", "", false
	}
	slug = rest[:dot]
	sha := rest[dot+1:]
	if !validAlphaSlug(slug) || !validAlphaSHA(sha) {
		return "", "", false
	}
	return slug, lower, true
}

func validAlphaSlug(slug string) bool {
	if slug == "" {
		return false
	}
	for _, r := range slug {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

func validAlphaSHA(sha string) bool {
	if sha == "" {
		return false
	}
	for _, r := range sha {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
