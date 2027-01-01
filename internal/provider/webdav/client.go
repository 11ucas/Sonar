package webdav

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

var (
	// ErrInvalidURL reports a malformed or unsupported WebDAV endpoint.
	ErrInvalidURL = errors.New("webdav: invalid URL")
	// ErrPathEscape reports a path that would escape the configured WebDAV root.
	ErrPathEscape = errors.New("webdav: path escapes configured root")
	// ErrTLSCertificate reports that the HTTPS certificate could not be verified.
	ErrTLSCertificate = errors.New("webdav: TLS certificate verification failed")
)

const (
	maxRedirects     = 10
	maxPropfindBytes = 32 << 20
	propfindBody     = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:">
 <d:prop>
  <d:resourcetype/>
  <d:getcontentlength/>
  <d:getlastmodified/>
  <d:getcontenttype/>
  <d:getetag/>
 </d:prop>
</d:propfind>`
)

type davMultistatus struct {
	Responses []davResponse `xml:"DAV: response"`
}

type davResponse struct {
	Href     string        `xml:"DAV: href"`
	Propstat []davPropstat `xml:"DAV: propstat"`
}

type davPropstat struct {
	Prop   davProp `xml:"DAV: prop"`
	Status string  `xml:"DAV: status"`
}

type davProp struct {
	ResourceType  davResourceType `xml:"DAV: resourcetype"`
	ContentLength string          `xml:"DAV: getcontentlength"`
	LastModified  string          `xml:"DAV: getlastmodified"`
	ContentType   string          `xml:"DAV: getcontenttype"`
	ETag          string          `xml:"DAV: getetag"`
}

type davResourceType struct {
	Collection *davCollection `xml:"DAV: collection"`
}

type davCollection struct{}

type requestSpec struct {
	method  string
	u       *url.URL
	headers http.Header
	body    []byte
	stream  io.Reader
	size    int64
}

type noCloseReader struct {
	r io.Reader
}

func (n *noCloseReader) Read(p []byte) (int, error) { return n.r.Read(p) }
func (n *noCloseReader) Close() error               { return nil }

func parseBaseURL(rawURL, root string) (*url.URL, string, error) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return nil, "", fmt.Errorf("%w: URL is required", ErrInvalidURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, "", fmt.Errorf("%w: scheme must be http or https", ErrInvalidURL)
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, "", fmt.Errorf("%w: host is required", ErrInvalidURL)
	}
	if u.User != nil {
		return nil, "", fmt.Errorf("%w: put credentials in Username/Password instead of the URL", ErrInvalidURL)
	}
	if strings.ContainsRune(root, '\x00') {
		return nil, "", fmt.Errorf("%w: root contains NUL", ErrInvalidURL)
	}
	rootSlash := strings.ReplaceAll(strings.TrimSpace(root), "\\", "/")
	for _, seg := range strings.Split(rootSlash, "/") {
		if seg == ".." {
			return nil, "", fmt.Errorf("%w: root must not contain '..'", ErrPathEscape)
		}
	}
	basePath := path.Clean("/" + strings.TrimRight(u.Path, "/") + "/" + strings.Trim(rootSlash, "/"))
	u.Path = basePath
	u.RawPath = ""
	u.Fragment = ""
	return u, basePath, nil
}

func newHTTPClient(cfg Config) *http.Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	dialTimeout := 10 * time.Second
	if timeout < dialTimeout {
		dialTimeout = timeout
	}
	var transport *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.Proxy = http.ProxyFromEnvironment
	transport.DialContext = (&net.Dialer{Timeout: dialTimeout, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = dialTimeout
	transport.ResponseHeaderTimeout = timeout
	if cfg.TLSConfig != nil {
		transport.TLSClientConfig = cfg.TLSConfig.Clone()
	}
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			// WebDAV methods (PROPFIND, MKCOL, MOVE, COPY) must not be rewritten to GET.
			return http.ErrUseLastResponse
		},
	}
}

func (p *Provider) applyAuth(req *http.Request) {
	if p.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.BearerToken)
		return
	}
	if p.cfg.Username != "" || p.cfg.Password != "" {
		req.SetBasicAuth(p.cfg.Username, p.cfg.Password)
	}
}

func (p *Provider) canSendAuth(u *url.URL) bool {
	if !strings.EqualFold(u.Host, p.baseURL.Host) {
		return false
	}
	if strings.EqualFold(p.baseURL.Scheme, "https") && !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	return true
}

func (p *Provider) do(ctx context.Context, spec requestSpec) (*http.Response, error) {
	if err := p.checkConfig(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, ctxError(ctx, err)
	}
	var (
		seeker      io.Seeker
		startOffset int64
		readerAt    io.ReaderAt
		sectionSize int64
		useSection  bool
	)
	if spec.stream != nil {
		if s, ok := spec.stream.(io.Seeker); ok {
			if off, err := s.Seek(0, io.SeekCurrent); err == nil {
				seeker = s
				startOffset = off
				if ra, ok := spec.stream.(io.ReaderAt); ok {
					if end, err := s.Seek(0, io.SeekEnd); err == nil {
						_, _ = s.Seek(startOffset, io.SeekStart)
						if end >= startOffset {
							readerAt = ra
							sectionSize = end - startOffset
							useSection = true
						}
					}
				}
			}
		}
	}
	currentURL := cloneURL(spec.u)
	for attempt := 0; attempt <= maxRedirects; attempt++ {
		var (
			body          io.Reader
			contentLength int64
		)
		switch {
		case spec.body != nil:
			body = bytes.NewReader(spec.body)
			contentLength = int64(len(spec.body))
		case spec.stream != nil:
			if useSection {
				body = io.NewSectionReader(readerAt, startOffset, sectionSize)
				contentLength = sectionSize
			} else if attempt == 0 {
				body = spec.stream
				contentLength = spec.size
				if contentLength < 0 {
					contentLength = -1
				}
			} else {
				if seeker == nil {
					return nil, fmt.Errorf("webdav: %s %s: cannot replay request body after redirect", spec.method, currentURL.Path)
				}
				if _, err := seeker.Seek(startOffset, io.SeekStart); err != nil {
					return nil, fmt.Errorf("webdav: replay request body after redirect: %w", err)
				}
				body = spec.stream
				contentLength = spec.size
				if contentLength < 0 {
					contentLength = -1
				}
			}
		}

		var reqBody io.Reader
		if body != nil {
			reqBody = &noCloseReader{r: body}
		}
		req, err := http.NewRequestWithContext(ctx, spec.method, currentURL.String(), reqBody)
		if err != nil {
			return nil, fmt.Errorf("webdav: build request: %w", err)
		}
		if body != nil {
			req.ContentLength = contentLength
		} else {
			req.ContentLength = 0
		}
		for k, values := range spec.headers {
			for _, v := range values {
				req.Header.Add(k, v)
			}
		}
		if p.canSendAuth(currentURL) {
			p.applyAuth(req)
		}

		resp, err := p.client.Do(req)
		if err != nil {
			p.online.Store(false)
			return nil, mapTransportError(ctx, err)
		}
		if isRedirectStatus(resp.StatusCode) && resp.Header.Get("Location") != "" {
			nextURL, perr := resolveRedirect(currentURL, resp.Header.Get("Location"))
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			resp.Body.Close()
			if perr != nil {
				return nil, perr
			}
			if attempt == maxRedirects {
				return nil, fmt.Errorf("webdav: stopped after %d redirects", maxRedirects)
			}
			currentURL = nextURL
			continue
		}
		p.online.Store(true)
		return resp, nil
	}
	return nil, fmt.Errorf("webdav: stopped after %d redirects", maxRedirects)
}

func cloneURL(u *url.URL) *url.URL {
	if u == nil {
		return &url.URL{}
	}
	c := *u
	return &c
}

func isRedirectStatus(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func resolveRedirect(base *url.URL, location string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(location))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid redirect location: %v", ErrInvalidURL, err)
	}
	next := base.ResolveReference(ref)
	if next.Scheme != "http" && next.Scheme != "https" {
		return nil, fmt.Errorf("%w: redirect to unsupported scheme %q", ErrInvalidURL, next.Scheme)
	}
	if next.Host == "" || next.Hostname() == "" {
		return nil, fmt.Errorf("%w: redirect has no host", ErrInvalidURL)
	}
	next.Fragment = ""
	return next, nil
}

type timeoutError struct {
	err error
}

func (e *timeoutError) Error() string   { return "WebDAV request timed out: " + e.err.Error() }
func (e *timeoutError) Unwrap() error   { return e.err }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return true }
func (e *timeoutError) Is(target error) bool {
	return target == context.DeadlineExceeded
}

func ctxError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %w", provider.ErrHostOffline, &timeoutError{err: err})
	}
	return fmt.Errorf("webdav: request canceled: %w", ctx.Err())
}

func mapTransportError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return fmt.Errorf("%w: %w", provider.ErrHostOffline, &timeoutError{err: err})
		}
		return fmt.Errorf("webdav: request canceled: %w", ctxErr)
	}
	if isTLSCertError(err) {
		return fmt.Errorf("%w: %w: %v", provider.ErrHostOffline, ErrTLSCertificate, err)
	}
	if isTimeoutError(err) {
		return fmt.Errorf("%w: %w", provider.ErrHostOffline, &timeoutError{err: err})
	}
	return fmt.Errorf("%w: %w", provider.ErrHostOffline, err)
}

func isTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	var te interface{ Timeout() bool }
	return errors.As(err, &te) && te.Timeout()
}

func isTLSCertError(err error) bool {
	var (
		unknown   x509.UnknownAuthorityError
		hostname  x509.HostnameError
		invalid   x509.CertificateInvalidError
		sysRoots  x509.SystemRootsError
		verifyErr *tls.CertificateVerificationError
		recordErr tls.RecordHeaderError
	)
	return errors.As(err, &unknown) ||
		errors.As(err, &hostname) ||
		errors.As(err, &invalid) ||
		errors.As(err, &sysRoots) ||
		errors.As(err, &verifyErr) ||
		errors.As(err, &recordErr)
}

func (p *Provider) statusError(method, target string, resp *http.Response) error {
	defer resp.Body.Close()
	_, _ = io.CopyN(io.Discard, resp.Body, 4096)
	status := resp.StatusCode
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: WebDAV authentication failed (HTTP 401)", provider.ErrHostAccessDenied)
	case http.StatusForbidden:
		return fmt.Errorf("%w: WebDAV access forbidden (HTTP 403)", provider.ErrHostAccessDenied)
	case http.StatusNotFound:
		return fmt.Errorf("%w: %s (HTTP 404)", os.ErrNotExist, target)
	case http.StatusConflict:
		return fmt.Errorf("%w: WebDAV conflict (HTTP 409)", provider.ErrConflict)
	case http.StatusPreconditionFailed:
		return fmt.Errorf("%w: WebDAV precondition failed (HTTP 412)", provider.ErrConflict)
	case http.StatusLocked:
		return fmt.Errorf("%w: WebDAV resource is locked (HTTP 423)", provider.ErrConflict)
	case http.StatusMethodNotAllowed, http.StatusNotImplemented:
		return fmt.Errorf("%w: WebDAV method %s is not supported (HTTP %d)", provider.ErrUnsupported, method, status)
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return fmt.Errorf("%w: WebDAV server unavailable (HTTP %d)", provider.ErrHostOffline, status)
	case http.StatusInsufficientStorage:
		return fmt.Errorf("webdav: insufficient storage (HTTP 507)")
	default:
		text := http.StatusText(status)
		if text == "" {
			text = "error"
		}
		return fmt.Errorf("webdav: %s %s failed: HTTP %d %s", method, target, status, text)
	}
}

type propfindResult struct {
	responses []davResponse
	url       *url.URL
}

func (p *Provider) propfind(ctx context.Context, logical, depth string) (*propfindResult, error) {
	dir := depth == "1" || logical == "/"
	requestURL := p.urlFor(logical, dir)
	resp, err := p.do(ctx, requestSpec{
		method: "PROPFIND",
		u:      requestURL,
		body:   []byte(propfindBody),
		headers: http.Header{
			"Depth":        {depth},
			"Content-Type": {"application/xml; charset=utf-8"},
		},
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return nil, p.statusError("PROPFIND", logical, resp)
	}
	defer resp.Body.Close()
	finalURL := requestURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPropfindBytes+1))
	if err != nil {
		return nil, fmt.Errorf("webdav: read PROPFIND response: %w", err)
	}
	if len(data) > maxPropfindBytes {
		return nil, fmt.Errorf("webdav: PROPFIND response for %s is too large", logical)
	}
	var ms davMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("webdav: invalid PROPFIND response for %s: %w", logical, err)
	}
	return &propfindResult{responses: ms.Responses, url: finalURL}, nil
}

func (p *Provider) logicalFromHref(href string, requestURL *url.URL, requestedLogical string) (string, bool) {
	href = strings.TrimSpace(href)
	if href == "" {
		return "", false
	}
	u, err := url.Parse(href)
	if err != nil {
		decoded, derr := url.PathUnescape(href)
		if derr != nil {
			return "", false
		}
		u = &url.URL{Path: decoded}
	}
	if u.Host != "" && !strings.EqualFold(u.Host, p.baseURL.Host) &&
		(requestURL == nil || !strings.EqualFold(u.Host, requestURL.Host)) {
		return "", false
	}
	upath := u.Path
	if upath == "" {
		upath = u.Opaque
	}
	if upath == "" {
		return "", false
	}
	hrefPath := path.Clean("/" + strings.TrimLeft(upath, "/"))
	requestPath := p.basePath
	if requestURL != nil && requestURL.Path != "" {
		requestPath = requestURL.Path
	}
	requestPath = path.Clean("/" + strings.TrimLeft(requestPath, "/"))
	if hrefPath == requestPath {
		return requestedLogical, true
	}
	prefix := strings.TrimSuffix(requestPath, "/") + "/"
	if !strings.HasPrefix(hrefPath, prefix) {
		return "", false
	}
	relative := strings.TrimPrefix(hrefPath, prefix)
	if relative == "" {
		return requestedLogical, true
	}
	return path.Clean("/" + path.Join(requestedLogical, relative)), true
}

func parseContentRangeTotal(v string) (int64, bool) {
	v = strings.TrimSpace(v)
	if len(v) < len("bytes ") || !strings.EqualFold(v[:len("bytes ")], "bytes ") {
		return 0, false
	}
	rest := strings.TrimSpace(v[len("bytes "):])
	slash := strings.LastIndexByte(rest, '/')
	if slash < 0 {
		return 0, false
	}
	totalPart := strings.TrimSpace(rest[slash+1:])
	if totalPart == "" || totalPart == "*" {
		return 0, false
	}
	n, err := strconv.ParseInt(totalPart, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func streamSize(r io.Reader) int64 {
	if l, ok := r.(interface{ Len() int }); ok {
		return int64(l.Len())
	}
	if s, ok := r.(interface{ Size() int64 }); ok {
		return s.Size()
	}
	if s, ok := r.(io.Seeker); ok {
		start, err := s.Seek(0, io.SeekCurrent)
		if err != nil {
			return -1
		}
		end, err := s.Seek(0, io.SeekEnd)
		if err != nil {
			_, _ = s.Seek(start, io.SeekStart)
			return -1
		}
		if _, err := s.Seek(start, io.SeekStart); err != nil {
			return -1
		}
		if end >= start {
			return end - start
		}
	}
	return -1
}

type limitedReadCloser struct {
	r io.Reader
	c io.Closer
}

func (l *limitedReadCloser) Read(p []byte) (int, error) { return l.r.Read(p) }
func (l *limitedReadCloser) Close() error               { return l.c.Close() }

func closeResponse(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	_, _ = io.CopyN(io.Discard, resp.Body, 64<<10)
	_ = resp.Body.Close()
}
