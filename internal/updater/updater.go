package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/version"
)

const (
	DefaultRepo          = "11ucas/Sonar"
	DefaultAPIURL        = "https://api.github.com/repos/" + DefaultRepo + "/releases/latest"
	DefaultReleasesURL   = "https://github.com/" + DefaultRepo + "/releases/latest"
	DefaultAlphaIndexURL = "https://raw.githubusercontent.com/" + DefaultRepo + "/alpha-builds/alphas.json"
	DefaultInitialDelay  = 4 * time.Second
	DefaultCheckInterval = 6 * time.Hour
	DefaultReloadDelay   = 450 * time.Millisecond

	// Download resilience defaults. Steady slow downloads are allowed up to an
	// hour overall, while stalled connections trip the idle timeout and resume
	// automatically via HTTP Range requests.
	defaultDownloadMaxDuration      = 60 * time.Minute
	defaultDownloadIdleTimeout      = 45 * time.Second
	defaultDownloadMaxRetries       = 4
	defaultDownloadMaxTotalAttempts = 20
	defaultDownloadRetryBaseDelay   = 1 * time.Second
	defaultDownloadRetryMaxDelay    = 10 * time.Second
)

// Status represents the lifecycle stage of the in-app updater.
type Status int

const (
	StatusIdle Status = iota
	StatusChecking
	StatusUpToDate
	StatusAvailable
	StatusDownloading
	StatusInstalling
	StatusRestarting
	StatusError
)

// ReleaseInfo describes a remote release asset matching this platform.
type ReleaseInfo struct {
	Version     string
	Tag         string
	ReleaseURL  string
	PublishedAt time.Time
	AssetName   string
	AssetURL    string
	AssetSize   int64
	ChecksumURL string
}

// State is an immutable snapshot of the updater's current state for UI rendering.
type State struct {
	Status          Status
	CurrentVersion  string
	Latest          *ReleaseInfo
	Progress        float64 // 0.0 to 1.0 during StatusDownloading
	DownloadedBytes int64
	TotalBytes      int64
	LastCheckedAt   time.Time
	Err             string
	ManualError     bool
	// Upgrade is set only when Latest is a newer stable release. Chosen alpha
	// installs and a manual switch back to an older stable leave it false, so
	// the sidebar badge stays off.
	Upgrade bool
	// StableOffer is the latest stable release after a manual check, when the
	// running build is a different version and that stable is not newer.
	// It does not light the sidebar badge.
	StableOffer *ReleaseInfo
	// Alphas is the latest installable alpha per feature slug.
	Alphas        []ReleaseInfo
	AlphasLoading bool
	AlphasLoaded  bool
	AlphasErr     string
}

// HasUpdate reports whether a newer stable release is waiting or being installed.
func (s State) HasUpdate() bool {
	if s.Latest == nil || !s.Upgrade {
		return false
	}
	switch s.Status {
	case StatusAvailable, StatusDownloading, StatusInstalling, StatusRestarting, StatusError:
		return true
	default:
		return false
	}
}

// IsBusy reports whether an update check, download, install, or restart is actively running.
func (s State) IsBusy() bool {
	switch s.Status {
	case StatusChecking, StatusDownloading, StatusInstalling, StatusRestarting:
		return true
	default:
		return false
	}
}

// Options configures a Manager instance. Zero values use production defaults.
type Options struct {
	CurrentVersion string
	APIURL         string
	ReleasesURL    string
	AlphaIndexURL  string
	GOOS           string
	GOARCH         string
	HTTPClient     *http.Client
	InitialDelay   time.Duration
	CheckInterval  time.Duration
	ReloadDelay    time.Duration
	ExecPathFn     func() (string, error)
	RelaunchFn     func()
	InstallFn      func(ctx context.Context, archivePath, execPath string) error
}

// Manager coordinates background/manual release checks, verified downloads, atomic replacement, and reload.
type Manager struct {
	opts Options

	mu       sync.RWMutex
	state    State
	envProxy func(*http.Request) (*url.URL, error)
	// defaultClient marks the HTTP client New created itself; its transport
	// gets proxyForURL wired in New so GUI launches honour the system proxy.
	defaultClient bool
	nextSubID     uint64
	subs          map[uint64]func(State)

	// Tunable download retry/timeout settings; production defaults are set in
	// New and tests may override them directly.
	downloadMaxDuration      time.Duration
	downloadIdleTimeout      time.Duration
	downloadMaxRetries       int
	downloadMaxTotalAttempts int
	downloadRetryBaseDelay   time.Duration
	downloadRetryMaxDelay    time.Duration

	bgMu     sync.Mutex
	bgCancel context.CancelFunc
}

// New creates a new updater Manager. Call Start() to begin background periodic checks.
func New(opts Options) *Manager {
	if strings.TrimSpace(opts.CurrentVersion) == "" {
		opts.CurrentVersion = version.Version
	}
	opts.APIURL = strings.TrimSpace(opts.APIURL)
	opts.ReleasesURL = strings.TrimSpace(opts.ReleasesURL)
	opts.AlphaIndexURL = strings.TrimSpace(opts.AlphaIndexURL)
	if opts.APIURL == "" {
		if envURL := strings.TrimSpace(os.Getenv("SONAR_UPDATE_API_URL")); envURL != "" {
			opts.APIURL = envURL
		}
	}
	if opts.ReleasesURL == "" {
		if envURL := strings.TrimSpace(os.Getenv("SONAR_UPDATE_RELEASES_URL")); envURL != "" {
			opts.ReleasesURL = envURL
		}
	}
	if opts.AlphaIndexURL == "" {
		if envURL := strings.TrimSpace(os.Getenv("SONAR_ALPHA_INDEX_URL")); envURL != "" {
			opts.AlphaIndexURL = envURL
		}
	}
	// Production default: resolve the latest release via GitHub's web redirect
	// (no REST API 60 req/hr IP rate limit) and fall back to the REST API only if needed.
	if opts.APIURL == "" && opts.ReleasesURL == "" {
		opts.ReleasesURL = DefaultReleasesURL
		opts.APIURL = DefaultAPIURL
	}
	if opts.APIURL == DefaultAPIURL && opts.AlphaIndexURL == "" {
		opts.AlphaIndexURL = DefaultAlphaIndexURL
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	ownClient := false
	if opts.HTTPClient == nil {
		ownClient = true
		transport := defaultHTTPTransport()
		// A GUI launch inherits no shell env, so honour the OS system proxy
		// (macOS: Settings → Network) instead of always dialling directly.
		// proxyForURL is wired after the Manager exists (below).
		opts.HTTPClient = &http.Client{Transport: transport, Timeout: 0} // per-request context controls timeout
	}
	if opts.InitialDelay == 0 {
		opts.InitialDelay = DefaultInitialDelay
	}
	if opts.CheckInterval == 0 {
		opts.CheckInterval = DefaultCheckInterval
	}
	if opts.ReloadDelay == 0 {
		opts.ReloadDelay = DefaultReloadDelay
	}
	if opts.ExecPathFn == nil {
		opts.ExecPathFn = resolvedExecutablePath
	}

	m := &Manager{
		opts:     opts,
		envProxy: http.ProxyFromEnvironment,
		state: State{
			Status:         StatusIdle,
			CurrentVersion: opts.CurrentVersion,
		},
		subs:                     make(map[uint64]func(State)),
		downloadMaxDuration:      defaultDownloadMaxDuration,
		downloadIdleTimeout:      defaultDownloadIdleTimeout,
		downloadMaxRetries:       defaultDownloadMaxRetries,
		downloadMaxTotalAttempts: defaultDownloadMaxTotalAttempts,
		downloadRetryBaseDelay:   defaultDownloadRetryBaseDelay,
		downloadRetryMaxDelay:    defaultDownloadRetryMaxDelay,
	}
	if ownClient {
		m.defaultClient = true
		if transport, ok := m.opts.HTTPClient.Transport.(*http.Transport); ok {
			transport.Proxy = m.proxyForURL
		}
	}
	return m
}

// SetRelaunchHandler sets the callback invoked to restart the application after an update installs.
func (m *Manager) SetRelaunchHandler(fn func()) {
	m.mu.Lock()
	m.opts.RelaunchFn = fn
	m.mu.Unlock()
}

// State returns a snapshot copy of the current updater state.
func (m *Manager) State() State {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneState(m.state)
}

// SetStateForTesting overwrites the updater state and notifies subscribers (intended for UI tests).
func (m *Manager) SetStateForTesting(st State) {
	m.mu.Lock()
	if st.CurrentVersion == "" {
		st.CurrentVersion = m.opts.CurrentVersion
	}
	m.state = cloneState(st)
	snap := cloneState(m.state)
	cbs := m.collectSubsLocked()
	m.mu.Unlock()
	for _, cb := range cbs {
		cb(snap)
	}
}

// Subscribe registers a listener invoked whenever updater state changes.
func (m *Manager) Subscribe(fn func(State)) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	m.nextSubID++
	id := m.nextSubID
	m.subs[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.subs, id)
		m.mu.Unlock()
	}
}

// Start launches the delayed initial silent check and periodic background checks.
// Safe to call once; subsequent calls are no-ops until Stop is called.
func (m *Manager) Start(parent context.Context) {
	m.bgMu.Lock()
	if m.bgCancel != nil {
		m.bgMu.Unlock()
		return
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	m.bgCancel = cancel
	m.bgMu.Unlock()

	go func() {
		if m.opts.InitialDelay > 0 {
			timer := time.NewTimer(m.opts.InitialDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		_, _ = m.Check(ctx, false)

		if m.opts.CheckInterval <= 0 {
			return
		}
		ticker := time.NewTicker(m.opts.CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = m.Check(ctx, false)
			}
		}
	}()
}

// Stop halts any active background polling loop.
func (m *Manager) Stop() {
	m.bgMu.Lock()
	cancel := m.bgCancel
	m.bgCancel = nil
	m.bgMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CheckNow asynchronously triggers a user-initiated check for updates.
func (m *Manager) CheckNow() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = m.Check(ctx, true)
	}()
}

// Check queries GitHub Releases for the latest stable release.
// A newer stable lights the sidebar badge. A manual check that finds some other
// stable release, when that release is not newer, stores it on State.StableOffer
// and leaves the badge off.
// When manual is false, errors do not overwrite an existing known update or surface error banners.
func (m *Manager) Check(ctx context.Context, manual bool) (*ReleaseInfo, error) {
	m.mu.Lock()
	if m.state.Status == StatusDownloading || m.state.Status == StatusInstalling || m.state.Status == StatusRestarting || m.state.Status == StatusChecking {
		m.mu.Unlock()
		return nil, nil
	}
	prevStatus := m.state.Status
	prevLatest := cloneRelease(m.state.Latest)
	if manual {
		m.state.Status = StatusChecking
		m.state.Err = ""
		m.state.ManualError = false
		snap, cbs := m.snapshotForNotifyLocked()
		m.mu.Unlock()
		dispatchNotify(snap, cbs)
	} else {
		m.mu.Unlock()
	}

	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	rel, err := m.fetchLatestRelease(reqCtx)
	now := time.Now()
	if err != nil {
		m.mu.Lock()
		if manual {
			m.state.Status = StatusError
			m.state.Err = err.Error()
			m.state.ManualError = true
			m.state.LastCheckedAt = now
			snap, cbs := m.snapshotForNotifyLocked()
			m.mu.Unlock()
			dispatchNotify(snap, cbs)
		} else {
			// Restore previous state silently on background failure.
			m.state.Status = prevStatus
			m.state.Latest = prevLatest
			m.mu.Unlock()
		}
		return nil, err
	}

	if IsNewerVersion(m.opts.CurrentVersion, rel.Version) {
		m.mu.Lock()
		m.state.Status = StatusAvailable
		m.state.Latest = cloneRelease(rel)
		m.state.Upgrade = true
		m.state.StableOffer = nil
		m.state.LastCheckedAt = now
		m.state.Err = ""
		m.state.ManualError = false
		m.state.Progress = 0
		m.state.DownloadedBytes = 0
		m.state.TotalBytes = rel.AssetSize
		snap, cbs := m.snapshotForNotifyLocked()
		m.mu.Unlock()
		dispatchNotify(snap, cbs)
		return rel, nil
	}

	m.mu.Lock()
	m.state.Status = StatusUpToDate
	m.state.Latest = nil
	m.state.Upgrade = false
	m.state.LastCheckedAt = now
	m.state.Err = ""
	m.state.ManualError = false
	m.state.Progress = 0
	m.state.DownloadedBytes = 0
	m.state.TotalBytes = 0
	if manual {
		if SameReleaseVersion(m.opts.CurrentVersion, rel.Version) {
			m.state.StableOffer = nil
		} else {
			m.state.StableOffer = cloneRelease(rel)
		}
	}
	snap, cbs := m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)
	return nil, nil
}

// StartUpdate asynchronously downloads, verifies, installs, and reloads into the latest available release.
func (m *Manager) StartUpdate() {
	go func() {
		_ = m.ApplyUpdate(context.Background())
	}()
}

// SwitchTo installs rel even when it is not a newer version.
// The sidebar badge stays off for this install.
func (m *Manager) SwitchTo(rel *ReleaseInfo) {
	if m == nil || rel == nil {
		return
	}
	cp := *rel
	go func() {
		_ = m.applyUpdate(context.Background(), &cp)
	}()
}

// ApplyUpdate synchronously downloads, SHA256-verifies, atomically installs, and triggers relaunch.
func (m *Manager) ApplyUpdate(ctx context.Context) error {
	return m.applyUpdate(ctx, nil)
}

func (m *Manager) applyUpdate(ctx context.Context, override *ReleaseInfo) error {
	m.mu.Lock()
	if m.state.Status == StatusDownloading || m.state.Status == StatusInstalling || m.state.Status == StatusRestarting {
		m.mu.Unlock()
		return nil
	}
	rel := cloneRelease(override)
	if rel == nil {
		rel = cloneRelease(m.state.Latest)
	}
	if rel == nil {
		m.mu.Unlock()
		return errors.New("no update available")
	}
	m.state.Latest = cloneRelease(rel)
	if override != nil {
		m.state.Upgrade = false
	}
	m.state.Status = StatusDownloading
	m.state.Progress = 0
	m.state.DownloadedBytes = 0
	m.state.TotalBytes = rel.AssetSize
	m.state.Err = ""
	m.state.ManualError = false
	snap, cbs := m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)

	fail := func(err error) error {
		m.mu.Lock()
		m.state.Status = StatusError
		m.state.Err = err.Error()
		m.state.ManualError = true
		snap, cbs := m.snapshotForNotifyLocked()
		m.mu.Unlock()
		dispatchNotify(snap, cbs)
		return err
	}

	if rel.ChecksumURL == "" {
		return fail(errors.New("release is missing SHA256SUMS.txt"))
	}

	// 1. Fetch expected SHA256 digest from SHA256SUMS.txt.
	// GitHub is frequently only reachable through a proxy or after a slow
	// connection attempt, so retry once on a fresh deadline instead of
	// failing the whole update on the first timeout.
	expectedHash, err := m.fetchExpectedChecksum(ctx, rel.ChecksumURL, rel.AssetName)
	if err != nil {
		return fail(fmt.Errorf("fetch checksum: %w", err))
	}

	// 2. Download release asset to a temporary directory while computing SHA256
	tmpDir, err := os.MkdirTemp("", "sonar-update-*")
	if err != nil {
		return fail(fmt.Errorf("create temp dir: %w", err))
	}
	defer os.RemoveAll(tmpDir)

	archivePath := filepath.Join(tmpDir, rel.AssetName)
	dlCtx := ctx
	var dlCancel context.CancelFunc = func() {}
	if m.downloadMaxDuration > 0 {
		dlCtx, dlCancel = context.WithTimeout(ctx, m.downloadMaxDuration)
	}
	actualHash, err := m.downloadWithProgress(dlCtx, rel.AssetURL, archivePath, rel.AssetSize)
	dlCancel()
	if err != nil {
		return fail(fmt.Errorf("download update: %w", err))
	}

	if !strings.EqualFold(actualHash, expectedHash) {
		return fail(fmt.Errorf("checksum mismatch for %s", rel.AssetName))
	}

	// 3. Transition to Installing & perform atomic replacement
	m.mu.Lock()
	m.state.Status = StatusInstalling
	m.state.Progress = 1
	snap, cbs = m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)

	execPath, err := m.opts.ExecPathFn()
	if err != nil {
		return fail(fmt.Errorf("locate executable: %w", err))
	}

	if m.opts.InstallFn != nil {
		err = m.opts.InstallFn(ctx, archivePath, execPath)
	} else {
		switch m.opts.GOOS {
		case "darwin":
			err = installDarwinZip(archivePath, execPath, tmpDir)
		case "linux":
			err = installLinuxTarGz(archivePath, execPath)
		default:
			err = fmt.Errorf("automatic self-update is not supported on %s", m.opts.GOOS)
		}
	}
	if err != nil {
		return fail(fmt.Errorf("install update: %w", err))
	}

	// 4. Mark complete and reload
	m.mu.Lock()
	m.state.Status = StatusRestarting
	m.state.Progress = 1
	relaunch := m.opts.RelaunchFn
	reloadDelay := m.opts.ReloadDelay
	snap, cbs = m.snapshotForNotifyLocked()
	m.mu.Unlock()
	dispatchNotify(snap, cbs)

	if reloadDelay > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(reloadDelay):
		}
	}
	if relaunch != nil {
		relaunch()
	}
	return nil
}

// --- GitHub Releases & Download Helpers ---

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func (m *Manager) newRequest(ctx context.Context, url string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Sonar/"+strings.TrimSpace(m.opts.CurrentVersion))
	req.Header.Set("Accept", "application/vnd.github+json")
	return req, nil
}

func (m *Manager) fetchLatestRelease(ctx context.Context) (*ReleaseInfo, error) {
	return m.fetchLatestReleaseFromGitHub(ctx)
}

func (m *Manager) fetchLatestReleaseFromGitHub(ctx context.Context) (*ReleaseInfo, error) {
	// Prefer the rate-limit-free GitHub Releases redirect when configured as default (or solely configured).
	if m.opts.ReleasesURL != "" && (m.opts.APIURL == "" || m.opts.APIURL == DefaultAPIURL) {
		rel, redirectErr := m.fetchLatestReleaseViaRedirect(ctx, m.opts.ReleasesURL)
		if redirectErr == nil {
			return rel, nil
		}
		if m.opts.APIURL != "" {
			if apiRel, apiErr := m.fetchLatestReleaseFromAPI(ctx, m.opts.APIURL); apiErr == nil {
				return apiRel, nil
			}
		}
		return nil, redirectErr
	}

	rel, apiErr := m.fetchLatestReleaseFromAPI(ctx, m.opts.APIURL)
	if apiErr == nil {
		return rel, nil
	}
	if m.opts.ReleasesURL != "" {
		if redirectRel, redirectErr := m.fetchLatestReleaseViaRedirect(ctx, m.opts.ReleasesURL); redirectErr == nil {
			return redirectRel, nil
		}
	}
	return nil, apiErr
}

func (m *Manager) fetchLatestReleaseViaRedirect(ctx context.Context, latestURL string) (*ReleaseInfo, error) {
	req, err := m.newRequest(ctx, latestURL)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	noRedirectClient := *m.opts.HTTPClient
	noRedirectClient.Transport = transportWithProxy(m.opts.HTTPClient, m.proxyForURL)
	noRedirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))

	var targetURL *url.URL
	switch {
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		loc, err := resp.Location()
		if err != nil {
			return nil, fmt.Errorf("resolve release redirect: %w", err)
		}
		targetURL = loc
	case resp.StatusCode == http.StatusOK && resp.Request != nil && resp.Request.URL != nil:
		targetURL = resp.Request.URL
	default:
		return nil, fmt.Errorf("GitHub Releases returned HTTP %d", resp.StatusCode)
	}

	const tagMarker = "/releases/tag/"
	idx := strings.Index(targetURL.Path, tagMarker)
	if idx < 0 {
		return nil, fmt.Errorf("no stable release found at %s", targetURL.String())
	}
	rawTag := strings.Trim(targetURL.Path[idx+len(tagMarker):], "/")
	if slash := strings.IndexByte(rawTag, '/'); slash >= 0 {
		rawTag = rawTag[:slash]
	}
	tag, err := url.PathUnescape(rawTag)
	if err != nil {
		tag = rawTag
	}
	tag = strings.TrimSpace(tag)
	ver := strings.TrimPrefix(tag, "v")
	if ver == "" {
		return nil, errors.New("empty release tag")
	}

	wantAsset, err := ExpectedAssetName(ver, m.opts.GOOS, m.opts.GOARCH)
	if err != nil {
		return nil, err
	}

	releasesBase := fmt.Sprintf("%s://%s%s/releases", targetURL.Scheme, targetURL.Host, targetURL.Path[:idx])
	escapedTag := url.PathEscape(tag)
	releaseURL := releasesBase + "/tag/" + escapedTag
	checksumURL := releasesBase + "/download/" + escapedTag + "/SHA256SUMS.txt"
	assetURL := releasesBase + "/download/" + escapedTag + "/" + url.PathEscape(wantAsset)

	// Verify the checksum manifest actually includes this platform's asset before advertising an update,
	// so partially uploaded releases are never offered. Skip the extra fetch when already up to date.
	if IsNewerVersion(m.opts.CurrentVersion, ver) {
		if _, err := m.fetchExpectedChecksum(ctx, checksumURL, wantAsset); err != nil {
			return nil, fmt.Errorf("verify release %s assets: %w", tag, err)
		}
	}

	return &ReleaseInfo{
		Version:     ver,
		Tag:         tag,
		ReleaseURL:  releaseURL,
		AssetName:   wantAsset,
		AssetURL:    assetURL,
		ChecksumURL: checksumURL,
	}, nil
}

func (m *Manager) fetchLatestReleaseFromAPI(ctx context.Context, apiURL string) (*ReleaseInfo, error) {
	req, err := m.newRequest(ctx, apiURL)
	if err != nil {
		return nil, err
	}
	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}

	var gh ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&gh); err != nil {
		return nil, fmt.Errorf("decode release metadata: %w", err)
	}
	if gh.Draft || gh.Prerelease {
		return nil, errors.New("latest release is not a stable release")
	}
	ver := strings.TrimPrefix(strings.TrimSpace(gh.TagName), "v")
	if ver == "" {
		return nil, errors.New("empty release tag")
	}

	wantAsset, err := ExpectedAssetName(ver, m.opts.GOOS, m.opts.GOARCH)
	if err != nil {
		return nil, err
	}

	var asset *ghAsset
	var checksumURL string
	for i := range gh.Assets {
		a := &gh.Assets[i]
		if a.Name == wantAsset {
			asset = a
		} else if a.Name == "SHA256SUMS.txt" {
			checksumURL = a.BrowserDownloadURL
		}
	}
	if asset == nil {
		return nil, fmt.Errorf("release %s does not include asset %s", gh.TagName, wantAsset)
	}
	if checksumURL == "" {
		return nil, fmt.Errorf("release %s is missing SHA256SUMS.txt", gh.TagName)
	}

	return &ReleaseInfo{
		Version:     ver,
		Tag:         gh.TagName,
		ReleaseURL:  gh.HTMLURL,
		PublishedAt: gh.PublishedAt,
		AssetName:   asset.Name,
		AssetURL:    asset.BrowserDownloadURL,
		AssetSize:   asset.Size,
		ChecksumURL: checksumURL,
	}, nil
}

// ExpectedAssetName returns the platform-specific release archive filename matching release.yml.
func ExpectedAssetName(ver, goos, goarch string) (string, error) {
	v := strings.TrimPrefix(strings.TrimSpace(ver), "v")
	switch goos {
	case "darwin":
		if goarch != "arm64" && goarch != "amd64" {
			return "", fmt.Errorf("unsupported macOS arch: %s", goarch)
		}
		return fmt.Sprintf("Sonar-%s-darwin-%s.zip", v, goarch), nil
	case "linux":
		if goarch != "amd64" && goarch != "arm64" {
			return "", fmt.Errorf("unsupported Linux arch: %s", goarch)
		}
		return fmt.Sprintf("sonar-%s-linux-%s.tar.gz", v, goarch), nil
	default:
		return "", fmt.Errorf("unsupported platform %s/%s", goos, goarch)
	}
}

func (m *Manager) fetchExpectedChecksum(ctx context.Context, url, assetName string) (string, error) {
	const checksumAttempts = 2
	var lastErr error
	for attempt := 0; attempt < checksumAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		reqCtx, cancel := context.WithTimeout(ctx, checksumTimeout)
		hash, err := m.fetchExpectedChecksumOnce(reqCtx, url, assetName)
		cancel()
		if err == nil {
			return hash, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return "", lastErr
		}
		// A definitive answer (HTTP status, parse error) will not improve on
		// a retry; only transport-level failures (timeout, refused, reset)
		// are worth trying again.
		var httpErr *checksumHTTPError
		if errors.As(err, &httpErr) || errors.Is(err, errChecksumNotFound) {
			break
		}
	}
	return "", lastErr
}

// checksumTimeout bounds a single SHA256SUMS.txt attempt. The overall
// update allows two attempts, so a slow connection has up to ~2 minutes.
const checksumTimeout = 60 * time.Second

// checksumHTTPError marks a definitive HTTP status answer from the checksum
// endpoint, which must not be retried.
type checksumHTTPError struct{ status int }

func (e *checksumHTTPError) Error() string {
	return fmt.Sprintf("checksum HTTP %d", e.status)
}

var errChecksumNotFound = errors.New("checksum entry not found")

func (m *Manager) fetchExpectedChecksumOnce(ctx context.Context, url, assetName string) (string, error) {
	req, err := m.newRequest(ctx, url)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", &checksumHTTPError{status: resp.StatusCode}
	}
	return ParseChecksumForAsset(io.LimitReader(resp.Body, 1<<20), assetName)
}

// ParseChecksumForAsset parses a shasum/sha256sum manifest and returns the hex digest for assetName.
func ParseChecksumForAsset(r io.Reader, assetName string) (string, error) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.TrimSpace(fields[0])
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		name = filepath.Base(name)
		if name == assetName {
			if len(hash) != 64 {
				return "", fmt.Errorf("invalid sha256 digest length for %s", assetName)
			}
			if _, err := hex.DecodeString(hash); err != nil {
				return "", fmt.Errorf("invalid sha256 hex for %s", assetName)
			}
			return strings.ToLower(hash), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("%w for %s in SHA256SUMS.txt", errChecksumNotFound, assetName)
}

type downloadHTTPError struct {
	status int
}

func (e *downloadHTTPError) Error() string {
	return fmt.Sprintf("download HTTP %d", e.status)
}

func isRetryableDownloadStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// parseContentRange parses an HTTP Content-Range header with unit "bytes".
// It supports both satisfied ranges ("bytes <start>-<end>/<total|*>") and
// unsatisfied ranges ("bytes */<total>") returned on HTTP 416.
func parseContentRange(header string) (start, end, total int64, unsatisfied bool, ok bool) {
	s := strings.TrimSpace(header)
	if len(s) < 6 || !strings.EqualFold(s[:6], "bytes ") {
		return 0, 0, 0, false, false
	}
	rest := strings.TrimSpace(s[6:])
	rangePart, totalPart, found := strings.Cut(rest, "/")
	if !found {
		return 0, 0, 0, false, false
	}
	rangePart = strings.TrimSpace(rangePart)
	totalPart = strings.TrimSpace(totalPart)

	if totalPart == "*" {
		total = -1
	} else {
		n, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || n < 0 {
			return 0, 0, 0, false, false
		}
		total = n
	}

	if rangePart == "*" {
		if total < 0 {
			return 0, 0, 0, false, false
		}
		return 0, 0, total, true, true
	}

	startStr, endStr, dashFound := strings.Cut(rangePart, "-")
	if !dashFound {
		return 0, 0, 0, false, false
	}
	st, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	en, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	if err1 != nil || err2 != nil || st < 0 || en < st {
		return 0, 0, 0, false, false
	}
	if total >= 0 && en >= total {
		return 0, 0, 0, false, false
	}
	return st, en, total, false, true
}

func extractIfRangeValidator(h http.Header) string {
	if etag := strings.TrimSpace(h.Get("ETag")); etag != "" && !strings.HasPrefix(etag, "W/") && !strings.HasPrefix(etag, "w/") {
		return etag
	}
	if lm := strings.TrimSpace(h.Get("Last-Modified")); lm != "" {
		return lm
	}
	return ""
}

type downloadProgressState struct {
	out        *os.File
	downloaded int64
	total      int64
	validator  string
	emit       func(force bool)
}

func (ps *downloadProgressState) resetToZero() error {
	if err := ps.out.Truncate(0); err != nil {
		return err
	}
	if _, err := ps.out.Seek(0, io.SeekStart); err != nil {
		return err
	}
	ps.downloaded = 0
	ps.validator = ""
	ps.emit(true)
	return nil
}

func (m *Manager) downloadWithProgress(ctx context.Context, rawURL, dstPath string, expectedSize int64) (string, error) {
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer out.Close()

	maxRetries := m.downloadMaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	maxTotalAttempts := m.downloadMaxTotalAttempts
	if maxTotalAttempts < maxRetries+1 {
		maxTotalAttempts = maxRetries + 1
	}
	idleTimeout := m.downloadIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = defaultDownloadIdleTimeout
	}
	baseDelay := m.downloadRetryBaseDelay
	if baseDelay <= 0 {
		baseDelay = defaultDownloadRetryBaseDelay
	}
	maxDelay := m.downloadRetryMaxDelay
	if maxDelay < baseDelay {
		maxDelay = baseDelay
	}

	ps := &downloadProgressState{
		out:   out,
		total: expectedSize,
	}

	lastEmit := time.Now()
	lastPct := -1.0
	ps.emit = func(force bool) {
		var pct float64
		if ps.total > 0 {
			pct = float64(ps.downloaded) / float64(ps.total)
			if pct > 1 {
				pct = 1
			}
		}
		if !force && time.Since(lastEmit) < 40*time.Millisecond && pct-lastPct < 0.01 {
			return
		}
		lastEmit = time.Now()
		lastPct = pct

		m.mu.Lock()
		m.state.DownloadedBytes = ps.downloaded
		m.state.TotalBytes = ps.total
		m.state.Progress = pct
		snap, cbs := m.snapshotForNotifyLocked()
		m.mu.Unlock()
		dispatchNotify(snap, cbs)
	}

	ps.emit(true)

	buf := make([]byte, 32*1024)
	consecutiveNoProgress := 0
	var lastErr error

	for attempt := 0; attempt < maxTotalAttempts; attempt++ {
		prevDownloaded := ps.downloaded
		done, retryable, attemptErr := m.downloadAttempt(ctx, rawURL, expectedSize, idleTimeout, ps, buf)
		if done {
			if err := out.Sync(); err != nil {
				return "", err
			}
			ps.emit(true)
			if _, err := out.Seek(0, io.SeekStart); err != nil {
				return "", err
			}
			hasher := sha256.New()
			if _, err := io.Copy(hasher, out); err != nil {
				return "", err
			}
			return hex.EncodeToString(hasher.Sum(nil)), nil
		}

		// Clean partial slice (e.g. server capped a 206 window): immediately
		// request the next byte range without counting as a failure.
		if attemptErr == nil {
			if ps.downloaded > prevDownloaded {
				consecutiveNoProgress = 0
			} else {
				consecutiveNoProgress++
				lastErr = io.ErrUnexpectedEOF
				if consecutiveNoProgress > maxRetries {
					break
				}
			}
			continue
		}

		lastErr = attemptErr
		if !retryable || ctx.Err() != nil {
			return "", lastErr
		}

		madeProgress := ps.downloaded > prevDownloaded
		if madeProgress {
			consecutiveNoProgress = 0
		} else {
			consecutiveNoProgress++
			if consecutiveNoProgress > maxRetries {
				break
			}
		}

		if attempt+1 >= maxTotalAttempts {
			break
		}

		var delay time.Duration
		if madeProgress {
			delay = baseDelay / 2
			if delay > 250*time.Millisecond {
				delay = 250 * time.Millisecond
			}
		} else {
			delay = baseDelay
			for i := 1; i < consecutiveNoProgress; i++ {
				if delay >= maxDelay/2 {
					delay = maxDelay
					break
				}
				delay *= 2
			}
			if delay > maxDelay {
				delay = maxDelay
			}
		}

		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}

	if lastErr == nil {
		lastErr = io.ErrUnexpectedEOF
	}
	return "", lastErr
}

// downloadAttempt executes one HTTP GET (with Range when resuming) bounded by
// an idle watchdog that resets whenever new body bytes arrive.
//
// Return values:
//   - done=true: full file has been written to ps.out.
//   - done=false, err==nil: a valid partial 206 window finished cleanly and the
//     caller should immediately request the next range.
//   - done=false, err!=nil: attempt failed; retryable indicates whether another
//     attempt may succeed.
func (m *Manager) downloadAttempt(
	ctx context.Context,
	rawURL string,
	expectedSize int64,
	idleTimeout time.Duration,
	ps *downloadProgressState,
	buf []byte,
) (done bool, retryable bool, err error) {
	attemptCtx, attemptCancel := context.WithCancel(ctx)
	var stalled atomic.Bool
	watchdog := time.AfterFunc(idleTimeout, func() {
		stalled.Store(true)
		attemptCancel()
	})
	defer func() {
		watchdog.Stop()
		attemptCancel()
	}()

	req, err := m.newRequest(attemptCtx, rawURL)
	if err != nil {
		return false, false, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	requestedRange := ps.downloaded > 0
	if requestedRange {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", ps.downloaded))
		if ps.validator != "" {
			req.Header.Set("If-Range", ps.validator)
		}
	}

	resp, err := m.opts.HTTPClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return false, false, ctx.Err()
		}
		if stalled.Load() {
			return false, true, fmt.Errorf("download stalled for %s waiting for response", idleTimeout)
		}
		return false, true, err
	}
	defer resp.Body.Close()

	var chunkExpected int64 = -1

	switch resp.StatusCode {
	case http.StatusOK:
		if requestedRange {
			// Server does not support Range (or If-Range changed); restart cleanly from byte 0.
			if err := ps.resetToZero(); err != nil {
				return false, false, err
			}
		}
		if resp.ContentLength > 0 {
			ps.total = resp.ContentLength
		} else if ps.total <= 0 {
			ps.total = expectedSize
		}
		if v := extractIfRangeValidator(resp.Header); v != "" {
			ps.validator = v
		}
		chunkExpected = resp.ContentLength

	case http.StatusPartialContent:
		if !requestedRange {
			return false, false, &downloadHTTPError{status: resp.StatusCode}
		}
		start, end, total, unsatisfied, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || unsatisfied || start != ps.downloaded {
			// Malformed or mismatched range: discard partial file and retry from byte 0.
			wantOffset := ps.downloaded
			if err := ps.resetToZero(); err != nil {
				return false, false, err
			}
			return false, true, fmt.Errorf("unexpected Content-Range %q for offset %d", resp.Header.Get("Content-Range"), wantOffset)
		}
		if total > 0 {
			if ps.total > 0 && total != ps.total {
				// Remote asset size changed between chunks; restart from byte 0.
				oldTotal := ps.total
				if err := ps.resetToZero(); err != nil {
					return false, false, err
				}
				ps.total = total
				return false, true, fmt.Errorf("remote asset size changed from %d to %d", oldTotal, total)
			}
			ps.total = total
		}
		chunkExpected = end - start + 1
		if resp.ContentLength >= 0 && resp.ContentLength != chunkExpected {
			if err := ps.resetToZero(); err != nil {
				return false, false, err
			}
			return false, true, fmt.Errorf("inconsistent partial Content-Length %d vs Content-Range length %d", resp.ContentLength, chunkExpected)
		}
		if v := extractIfRangeValidator(resp.Header); v != "" {
			ps.validator = v
		}

	case http.StatusRequestedRangeNotSatisfiable:
		if requestedRange {
			_, _, total, unsatisfied, ok := parseContentRange(resp.Header.Get("Content-Range"))
			if ok && unsatisfied && total > 0 && ps.downloaded == total {
				ps.total = total
				return true, false, nil
			}
			if err := ps.resetToZero(); err != nil {
				return false, false, err
			}
			return false, true, &downloadHTTPError{status: resp.StatusCode}
		}
		return false, false, &downloadHTTPError{status: resp.StatusCode}

	default:
		return false, isRetryableDownloadStatus(resp.StatusCode), &downloadHTTPError{status: resp.StatusCode}
	}

	// Headers arrived; reset the idle watchdog before streaming the body.
	watchdog.Reset(idleTimeout)

	var attemptRead int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			watchdog.Reset(idleTimeout)
			if _, wErr := ps.out.Write(buf[:n]); wErr != nil {
				return false, false, wErr
			}
			attemptRead += int64(n)
			ps.downloaded += int64(n)
			ps.emit(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return false, false, ctx.Err()
			}
			if stalled.Load() {
				return false, true, fmt.Errorf("download stalled for %s without data", idleTimeout)
			}
			return false, true, readErr
		}
	}

	if chunkExpected >= 0 && attemptRead < chunkExpected {
		return false, true, io.ErrUnexpectedEOF
	}
	if ps.total > 0 && ps.downloaded < ps.total {
		if resp.StatusCode == http.StatusPartialContent && chunkExpected >= 0 && attemptRead == chunkExpected {
			// Clean bounded 206 window; caller will fetch the remaining range.
			return false, true, nil
		}
		return false, true, io.ErrUnexpectedEOF
	}
	return true, false, nil
}

// --- Platform Installation & Atomic Replacement ---

func resolvedExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil && resolved != "" {
		return resolved, nil
	}
	return exe, nil
}

// findAppBundle returns the enclosing *.app directory if execPath is inside "<Name>.app/Contents/MacOS/<bin>".
func findAppBundle(execPath string) string {
	clean := filepath.Clean(execPath)
	macOSDir := filepath.Dir(clean)
	if filepath.Base(macOSDir) != "MacOS" {
		return ""
	}
	contentsDir := filepath.Dir(macOSDir)
	if filepath.Base(contentsDir) != "Contents" {
		return ""
	}
	appDir := filepath.Dir(contentsDir)
	if strings.HasSuffix(appDir, ".app") {
		return appDir
	}
	return ""
}

func installDarwinZip(zipPath, execPath, workDir string) error {
	extractDir := filepath.Join(workDir, "extracted")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}

	// Prefer native ditto on macOS to preserve signatures and resource forks cleanly.
	usedDitto := false
	if runtime.GOOS == "darwin" {
		if dittoPath, err := exec.LookPath("ditto"); err == nil {
			cmd := exec.Command(dittoPath, "-x", "-k", zipPath, extractDir)
			if out, err := cmd.CombinedOutput(); err != nil {
				return fmt.Errorf("ditto extract failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
			usedDitto = true
		}
	}
	if !usedDitto {
		if err := extractZipSafe(zipPath, extractDir); err != nil {
			return err
		}
	}

	newApp := filepath.Join(extractDir, "Sonar.app")
	newBin := filepath.Join(newApp, "Contents", "MacOS", "sonar")
	if st, err := os.Stat(newBin); err != nil || st.IsDir() {
		return errors.New("Sonar.app/Contents/MacOS/sonar not found in release archive")
	}

	if runtime.GOOS == "darwin" {
		if xattrPath, err := exec.LookPath("xattr"); err == nil {
			_ = exec.Command(xattrPath, "-cr", newApp).Run()
		}
	}

	targetApp := findAppBundle(execPath)
	if targetApp == "" {
		// Standalone macOS binary outside an .app bundle: atomically replace the executable.
		return atomicReplaceBinary(newBin, execPath)
	}

	return atomicReplaceAppBundle(newApp, targetApp)
}

func atomicReplaceAppBundle(newApp, targetApp string) error {
	parent := filepath.Dir(targetApp)
	base := filepath.Base(targetApp)

	stageDir, err := os.MkdirTemp(parent, "."+base+".new-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", parent, err)
	}
	stagedApp := filepath.Join(stageDir, base)
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()

	// Stage the extracted bundle onto the same filesystem as targetApp.
	if err := copyBundle(newApp, stagedApp); err != nil {
		return fmt.Errorf("stage app bundle: %w", err)
	}
	if runtime.GOOS == "darwin" {
		if xattrPath, err := exec.LookPath("xattr"); err == nil {
			_ = exec.Command(xattrPath, "-cr", stagedApp).Run()
		}
	}

	backupPath := filepath.Join(parent, fmt.Sprintf(".%s.old-%d", base, time.Now().UnixNano()))
	if err := os.Rename(targetApp, backupPath); err != nil {
		return fmt.Errorf("backup existing %s: %w", targetApp, err)
	}
	if err := os.Rename(stagedApp, targetApp); err != nil {
		// Roll back to previous working app bundle.
		_ = os.Rename(backupPath, targetApp)
		return fmt.Errorf("activate new %s: %w", targetApp, err)
	}

	_ = os.RemoveAll(backupPath)
	_ = os.RemoveAll(stageDir)
	cleanupStage = false
	return nil
}

func copyBundle(src, dst string) error {
	if runtime.GOOS == "darwin" {
		if dittoPath, err := exec.LookPath("ditto"); err == nil {
			if out, err := exec.Command(dittoPath, src, dst).CombinedOutput(); err != nil {
				return fmt.Errorf("ditto copy failed: %v (%s)", err, strings.TrimSpace(string(out)))
			}
			return nil
		}
	}
	return copyDirRecursive(src, dst)
}

func copyDirRecursive(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		if info.Mode()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(linkTarget, target)
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		return copyFileWithMode(path, target, info.Mode().Perm())
	})
}

func copyFileWithMode(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func extractZipSafe(zipPath, dstDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	cleanDst := filepath.Clean(dstDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		target := filepath.Join(dstDir, filepath.FromSlash(f.Name))
		cleanTarget := filepath.Clean(target)
		if cleanTarget != filepath.Clean(dstDir) && !strings.HasPrefix(cleanTarget, cleanDst) {
			return fmt.Errorf("illegal path in zip archive: %s", f.Name)
		}

		mode := f.Mode()
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(cleanTarget, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(cleanTarget), 0o755); err != nil {
			return err
		}

		if mode&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			linkBytes, err := io.ReadAll(io.LimitReader(rc, 4096))
			rc.Close()
			if err != nil {
				return err
			}
			if err := os.Symlink(string(linkBytes), cleanTarget); err != nil {
				return err
			}
			continue
		}

		perm := mode.Perm()
		if perm == 0 {
			perm = 0o644
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(cleanTarget, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		rc.Close()
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func installLinuxTarGz(archivePath, execPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("open gzip archive: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar archive: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(hdr.Name))
		if strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return fmt.Errorf("illegal path in tar archive: %s", hdr.Name)
		}
		if clean == "bin/sonar" || strings.HasSuffix(clean, "/bin/sonar") {
			return atomicWriteBinaryFromReader(tr, execPath)
		}
	}
	return errors.New("bin/sonar not found in Linux release archive")
}

func atomicReplaceBinary(srcBin, execPath string) error {
	f, err := os.Open(srcBin)
	if err != nil {
		return err
	}
	defer f.Close()
	return atomicWriteBinaryFromReader(f, execPath)
}

func atomicWriteBinaryFromReader(r io.Reader, execPath string) error {
	dir := filepath.Dir(execPath)
	tmp, err := os.CreateTemp(dir, ".sonar-update-*")
	if err != nil {
		return fmt.Errorf("cannot write to %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, execPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// --- SemVer Parsing & Comparison ---

type semver struct {
	major  int
	minor  int
	patch  int
	pre    string
	hasPre bool
}

func parseSemver(raw string) (semver, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	var hasPre bool
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		hasPre = true
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return semver{}, false
	}
	return semver{
		major:  maj,
		minor:  min,
		patch:  pat,
		pre:    pre,
		hasPre: hasPre,
	}, true
}

// IsNewerVersion returns true when candidate represents a strictly newer SemVer than current.
func IsNewerVersion(current, candidate string) bool {
	c, okC := parseSemver(current)
	n, okN := parseSemver(candidate)
	if !okN {
		return false
	}
	if !okC {
		return true
	}
	if n.major != c.major {
		return n.major > c.major
	}
	if n.minor != c.minor {
		return n.minor > c.minor
	}
	if n.patch != c.patch {
		return n.patch > c.patch
	}
	// Equal numeric triple: a stable release is newer than a prerelease/dev build.
	if c.hasPre && !n.hasPre {
		return true
	}
	return false
}

// --- Internal helpers ---

func (m *Manager) collectSubsLocked() []func(State) {
	cbs := make([]func(State), 0, len(m.subs))
	for _, cb := range m.subs {
		cbs = append(cbs, cb)
	}
	return cbs
}

func (m *Manager) snapshotForNotifyLocked() (State, []func(State)) {
	return cloneState(m.state), m.collectSubsLocked()
}

func dispatchNotify(snap State, cbs []func(State)) {
	for _, cb := range cbs {
		cb(snap)
	}
}

func cloneState(s State) State {
	cp := s
	cp.Latest = cloneRelease(s.Latest)
	cp.StableOffer = cloneRelease(s.StableOffer)
	if s.Alphas != nil {
		cp.Alphas = append([]ReleaseInfo(nil), s.Alphas...)
	}
	return cp
}

// SameReleaseVersion reports whether current and candidate name the same release,
// ignoring a leading v.
func SameReleaseVersion(current, candidate string) bool {
	c := normalizeReleaseVersion(current)
	n := normalizeReleaseVersion(candidate)
	return c != "" && c == n
}

func normalizeReleaseVersion(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

func cloneRelease(r *ReleaseInfo) *ReleaseInfo {
	if r == nil {
		return nil
	}
	cp := *r
	return &cp
}
