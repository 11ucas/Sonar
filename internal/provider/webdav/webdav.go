// Package webdav implements a pure-Go WebDAV FileProvider.
package webdav

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// Config holds the persisted connection settings for a WebDAV host.
type Config struct {
	HostID      string        `json:"hostId"`
	Name        string        `json:"name"`
	URL         string        `json:"url"`
	Username    string        `json:"username,omitempty"`
	Password    string        `json:"password,omitempty"`
	BearerToken string        `json:"bearerToken,omitempty"`
	Root        string        `json:"root,omitempty"`
	Timeout     time.Duration `json:"timeout,omitempty"`

	// TLSConfig is a runtime override for tests and embedding. It is never persisted.
	TLSConfig *tls.Config `json:"-"`
}

// Provider implements provider.FileProvider over HTTP/HTTPS WebDAV.
type Provider struct {
	cfg       Config
	baseURL   *url.URL
	basePath  string
	configErr error
	client    *http.Client
	online    atomic.Bool
}

var (
	_ provider.FileProvider  = (*Provider)(nil)
	_ provider.Connector     = (*Provider)(nil)
	_ provider.BadgeProvider = (*Provider)(nil)
)

const defaultTimeout = 30 * time.Second

// New creates a WebDAV provider. Invalid configuration is reported by operations
// rather than panicking, because Config may be constructed from user input.
func New(cfg Config) *Provider {
	if cfg.HostID == "" {
		cfg.HostID = defaultHostID(cfg.Name, cfg.URL)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	p := &Provider{cfg: cfg, baseURL: &url.URL{}, basePath: "/"}
	base, basePath, err := parseBaseURL(cfg.URL, cfg.Root)
	if err != nil {
		p.configErr = err
	} else {
		p.baseURL = base
		p.basePath = basePath
	}
	p.client = newHTTPClient(cfg)
	return p
}

func (p *Provider) HostID() provider.HostID { return provider.HostID(p.cfg.HostID) }
func (p *Provider) DisplayName() string     { return p.cfg.Name }
func (p *Provider) Kind() string            { return "webdav" }
func (p *Provider) Badge() string           { return "WebDAV" }
func (p *Provider) HomeDir() string         { return "/" }
func (p *Provider) Online() bool            { return p.online.Load() }
func (p *Provider) Config() Config          { return p.cfg }

func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:   true,
		Writable:   true,
		Indexed:    false,
		Watchable:  false,
		NativeTags: false,
	}
}

// Connect verifies that the configured WebDAV root is reachable.
func (p *Provider) Connect(ctx context.Context) error {
	if err := p.checkConfig(); err != nil {
		p.online.Store(false)
		return err
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	if _, err := p.propfind(ctx, "/", "0"); err != nil {
		p.online.Store(false)
		return err
	}
	p.online.Store(true)
	return nil
}

func (p *Provider) checkConfig() error {
	if p.configErr != nil {
		return p.configErr
	}
	return nil
}

func (p *Provider) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if p.cfg.Timeout > 0 {
		return context.WithTimeout(ctx, p.cfg.Timeout)
	}
	return context.WithCancel(ctx)
}

// cleanPath converts a local-provider-style logical path into a normalized
// slash-separated path relative to the configured WebDAV root. Any path that
// would walk above the root is rejected.
func (p *Provider) cleanPath(raw string) (string, error) {
	if err := p.checkConfig(); err != nil {
		return "", err
	}
	if strings.ContainsRune(raw, '\x00') {
		return "", fmt.Errorf("%w: path contains NUL", ErrPathEscape)
	}
	slash := strings.ReplaceAll(raw, "\\", "/")
	depth := 0
	for _, seg := range strings.Split(slash, "/") {
		switch seg {
		case "", ".":
		case "..":
			if depth == 0 {
				return "", fmt.Errorf("%w: %q", ErrPathEscape, raw)
			}
			depth--
		default:
			depth++
		}
	}
	clean := path.Clean("/" + strings.TrimLeft(slash, "/"))
	if clean == "." || clean == "" {
		clean = "/"
	}
	return clean, nil
}

func (p *Provider) urlFor(logical string, trailingSlash bool) *url.URL {
	u := *p.baseURL
	joined := path.Join(p.basePath, strings.TrimPrefix(logical, "/"))
	if trailingSlash && !strings.HasSuffix(joined, "/") {
		joined += "/"
	}
	u.Path = joined
	u.RawPath = ""
	return &u
}

func (p *Provider) ListDir(ctx context.Context, dirPath string) ([]provider.Entry, error) {
	logical, err := p.cleanPath(dirPath)
	if err != nil {
		return nil, err
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	result, err := p.propfind(ctx, logical, "1")
	if err != nil {
		return nil, err
	}
	responses := result.responses
	entries := make([]provider.Entry, 0, len(responses))
	seen := make(map[string]struct{}, len(responses))
	for _, res := range responses {
		lp, ok := p.logicalFromHref(res.Href, result.url, logical)
		if !ok {
			continue
		}
		if lp == logical {
			self := p.entryFromResponse(lp, res, strings.HasSuffix(strings.TrimSpace(res.Href), "/"))
			if !self.IsDir {
				return nil, fmt.Errorf("webdav: %s is not a directory", logical)
			}
			continue
		}
		if path.Dir(lp) != logical {
			continue
		}
		if _, dup := seen[lp]; dup {
			continue
		}
		seen[lp] = struct{}{}
		entries = append(entries, p.entryFromResponse(lp, res, strings.HasSuffix(strings.TrimSpace(res.Href), "/")))
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if a == b {
			return entries[i].Name < entries[j].Name
		}
		return a < b
	})
	return entries, nil
}

func (p *Provider) Stat(ctx context.Context, filePath string) (provider.Entry, error) {
	logical, err := p.cleanPath(filePath)
	if err != nil {
		return provider.Entry{}, err
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	result, err := p.propfind(ctx, logical, "0")
	if err != nil {
		return provider.Entry{}, err
	}
	responses := result.responses
	if len(responses) == 0 {
		return provider.Entry{}, fmt.Errorf("%w: %s (empty PROPFIND response)", os.ErrNotExist, logical)
	}
	var fallback *provider.Entry
	for _, res := range responses {
		lp, ok := p.logicalFromHref(res.Href, result.url, logical)
		if !ok {
			continue
		}
		entry := p.entryFromResponse(logical, res, strings.HasSuffix(strings.TrimSpace(res.Href), "/"))
		if lp == logical {
			return entry, nil
		}
		if fallback == nil {
			entry.Path = logical
			fallback = &entry
		}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return provider.Entry{}, fmt.Errorf("webdav: server returned a resource outside configured root %q", p.basePath)
}

func (p *Provider) OpenRead(ctx context.Context, filePath string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	logical, err := p.cleanPath(filePath)
	if err != nil {
		return nil, 0, err
	}
	if r.Offset < 0 {
		r.Offset = 0
	}
	headers := http.Header{"Accept-Encoding": {"identity"}}
	hasRange := r.Offset > 0 || r.Length > 0
	if hasRange {
		switch {
		case r.Offset > 0 && r.Length > 0:
			headers.Set("Range", fmt.Sprintf("bytes=%d-%d", r.Offset, r.Offset+r.Length-1))
		case r.Offset > 0:
			headers.Set("Range", fmt.Sprintf("bytes=%d-", r.Offset))
		default:
			headers.Set("Range", fmt.Sprintf("bytes=0-%d", r.Length-1))
		}
	}
	resp, err := p.do(ctx, requestSpec{
		method:  http.MethodGet,
		u:       p.urlFor(logical, false),
		headers: headers,
	})
	if err != nil {
		return nil, 0, err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		total := resp.ContentLength
		if total < 0 {
			total = 0
		}
		if !hasRange {
			return resp.Body, total, nil
		}
		// Some servers ignore Range and return the full body; enforce it client-side.
		if r.Offset > 0 {
			if total > 0 && r.Offset >= total {
				closeResponse(resp)
				return io.NopCloser(strings.NewReader("")), total, nil
			}
			if _, err := io.CopyN(io.Discard, resp.Body, r.Offset); err != nil {
				resp.Body.Close()
				if errors.Is(err, io.EOF) {
					return io.NopCloser(strings.NewReader("")), total, nil
				}
				return nil, 0, fmt.Errorf("webdav: skip range offset: %w", err)
			}
		}
		if r.Length > 0 {
			return &limitedReadCloser{r: io.LimitReader(resp.Body, r.Length), c: resp.Body}, total, nil
		}
		return resp.Body, total, nil
	case http.StatusPartialContent:
		total := int64(-1)
		if n, ok := parseContentRangeTotal(resp.Header.Get("Content-Range")); ok {
			total = n
		}
		if total < 0 {
			if resp.ContentLength >= 0 {
				total = r.Offset + resp.ContentLength
			} else {
				total = 0
			}
		}
		if r.Length > 0 {
			return &limitedReadCloser{r: io.LimitReader(resp.Body, r.Length), c: resp.Body}, total, nil
		}
		return resp.Body, total, nil
	case http.StatusRequestedRangeNotSatisfiable:
		total, ok := parseContentRangeTotal(resp.Header.Get("Content-Range"))
		resp.Body.Close()
		if ok && r.Offset >= total {
			return io.NopCloser(strings.NewReader("")), total, nil
		}
		return nil, 0, fmt.Errorf("webdav: range not satisfiable for %s (HTTP 416)", logical)
	default:
		return nil, 0, p.statusError(http.MethodGet, logical, resp)
	}
}

func (p *Provider) WriteFile(ctx context.Context, filePath string, r io.Reader, expectedModTime time.Time) error {
	logical, err := p.cleanPath(filePath)
	if err != nil {
		return err
	}
	if logical == "/" {
		return fmt.Errorf("webdav: cannot write to the connection root")
	}
	if r == nil {
		return fmt.Errorf("webdav: nil reader")
	}
	var ifUnmodifiedSince string
	if !expectedModTime.IsZero() {
		// Many WebDAV servers (including x/net/webdav) do not evaluate
		// If-Unmodified-Since themselves, so verify the metadata first and also
		// send the header for servers that do enforce it.
		statCtx, cancel := p.withTimeout(ctx)
		entry, statErr := p.Stat(statCtx, logical)
		cancel()
		if statErr == nil {
			if !entry.ModTime.Truncate(time.Second).Equal(expectedModTime.Truncate(time.Second)) {
				return provider.ErrConflict
			}
			ifUnmodifiedSince = expectedModTime.UTC().Format(http.TimeFormat)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
	}
	headers := http.Header{"Content-Type": {"application/octet-stream"}}
	if ifUnmodifiedSince != "" {
		headers.Set("If-Unmodified-Since", ifUnmodifiedSince)
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	resp, err := p.do(ctx, requestSpec{
		method:  http.MethodPut,
		u:       p.urlFor(logical, false),
		headers: headers,
		stream:  r,
		size:    streamSize(r),
	})
	if err != nil {
		return err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		closeResponse(resp)
		return nil
	}
	return p.statusError(http.MethodPut, logical, resp)
}

func (p *Provider) Mkdir(ctx context.Context, dirPath string) error {
	logical, err := p.cleanPath(dirPath)
	if err != nil {
		return err
	}
	if logical == "/" {
		return nil
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	current := "/"
	for _, part := range strings.Split(strings.TrimPrefix(logical, "/"), "/") {
		current = path.Join(current, part)
		if err := p.mkcol(ctx, current); err != nil {
			return err
		}
	}
	return nil
}

func (p *Provider) mkcol(ctx context.Context, logical string) error {
	resp, err := p.do(ctx, requestSpec{method: "MKCOL", u: p.urlFor(logical, false)})
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case http.StatusCreated, http.StatusOK, http.StatusNoContent:
		closeResponse(resp)
		return nil
	case http.StatusMethodNotAllowed:
		resp.Body.Close()
		entry, statErr := p.Stat(ctx, logical)
		if statErr != nil {
			return statErr
		}
		if entry.IsDir {
			return nil
		}
		return fmt.Errorf("%w: %s exists and is not a directory", provider.ErrConflict, logical)
	default:
		return p.statusError("MKCOL", logical, resp)
	}
}

func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	return p.transfer(ctx, "MOVE", oldPath, newPath)
}

func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	return p.transfer(ctx, "COPY", srcPath, dstPath)
}

func (p *Provider) transfer(ctx context.Context, method, srcPath, dstPath string) error {
	src, err := p.cleanPath(srcPath)
	if err != nil {
		return err
	}
	dst, err := p.cleanPath(dstPath)
	if err != nil {
		return err
	}
	if src == "/" || dst == "/" {
		return fmt.Errorf("webdav: cannot %s the connection root", transferVerb(method))
	}
	if src == dst {
		return fmt.Errorf("webdav: source and destination are the same path: %s", src)
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	headers := http.Header{
		"Destination": {p.urlFor(dst, false).String()},
		"Overwrite":   {"F"},
	}
	resp, err := p.do(ctx, requestSpec{
		method:  method,
		u:       p.urlFor(src, false),
		headers: headers,
	})
	if err != nil {
		return err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		closeResponse(resp)
		return nil
	}
	return p.statusError(method, src, resp)
}

func transferVerb(method string) string {
	if method == "COPY" {
		return "copy"
	}
	return "move"
}

// MoveToTrash reports ErrTrashUnavailable because WebDAV has no standard trash.
func (p *Provider) MoveToTrash(ctx context.Context, filePath string) (string, error) {
	return "", fmt.Errorf("%w: WebDAV has no server-side trash", provider.ErrTrashUnavailable)
}

func (p *Provider) DeletePermanent(ctx context.Context, filePath string) error {
	logical, err := p.cleanPath(filePath)
	if err != nil {
		return err
	}
	if logical == "/" {
		return fmt.Errorf("webdav: cannot delete the connection root")
	}
	ctx, cancel := p.withTimeout(ctx)
	defer cancel()
	resp, err := p.do(ctx, requestSpec{method: http.MethodDelete, u: p.urlFor(logical, false)})
	if err != nil {
		return err
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 && resp.StatusCode != http.StatusMultiStatus {
		closeResponse(resp)
		return nil
	}
	if resp.StatusCode == http.StatusMultiStatus {
		resp.Body.Close()
		return fmt.Errorf("webdav: partial delete response for %s", logical)
	}
	return p.statusError(http.MethodDelete, logical, resp)
}

func (p *Provider) entryFromResponse(logical string, res davResponse, hrefDir bool) provider.Entry {
	var props []davProp
	for _, ps := range res.Propstat {
		if ps.Status == "" || strings.Contains(ps.Status, " 200 ") || strings.HasSuffix(strings.TrimSpace(ps.Status), "200 OK") {
			props = append(props, ps.Prop)
		}
	}
	if len(props) == 0 {
		for _, ps := range res.Propstat {
			props = append(props, ps.Prop)
		}
	}
	var merged davProp
	for _, prop := range props {
		if prop.ResourceType.Collection != nil {
			merged.ResourceType.Collection = prop.ResourceType.Collection
		}
		if merged.ContentLength == "" {
			merged.ContentLength = prop.ContentLength
		}
		if merged.LastModified == "" {
			merged.LastModified = prop.LastModified
		}
		if merged.ContentType == "" {
			merged.ContentType = prop.ContentType
		}
		if merged.ETag == "" {
			merged.ETag = prop.ETag
		}
	}
	isDir := merged.ResourceType.Collection != nil || (hrefDir && strings.TrimSpace(merged.ContentLength) == "")
	name := "/"
	if logical != "/" {
		name = path.Base(logical)
	}
	ext := ""
	mimeType := "inode/directory"
	if !isDir {
		ext = strings.ToLower(path.Ext(name))
		mimeType = strings.TrimSpace(merged.ContentType)
		if mimeType == "" {
			mimeType = mime.TypeByExtension(ext)
		}
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}
	var size int64
	if !isDir {
		size, _ = strconv.ParseInt(strings.TrimSpace(merged.ContentLength), 10, 64)
		if size < 0 {
			size = 0
		}
	}
	modTime := parseHTTPDate(merged.LastModified)
	hidden := name != "." && name != ".." && strings.HasPrefix(name, ".")
	return provider.Entry{
		HostID:   p.HostID(),
		Path:     logical,
		Name:     name,
		Ext:      ext,
		IsDir:    isDir,
		Size:     size,
		ModTime:  modTime,
		MimeType: mimeType,
		IsHidden: hidden,
	}
}

func parseHTTPDate(v string) time.Time {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}
	}
	if t, err := http.ParseTime(v); err == nil {
		return t
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z0700"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

func defaultHostID(name, rawURL string) string {
	base := strings.TrimSpace(name)
	if base == "" {
		if u, err := url.Parse(strings.TrimSpace(rawURL)); err == nil {
			base = u.Hostname()
		}
	}
	base = strings.ToLower(base)
	var b strings.Builder
	lastDash := false
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "host"
	}
	return "webdav-" + slug
}
