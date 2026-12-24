package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type Config struct {
	ID, Name, Bucket, Prefix, Endpoint, Region, Profile string
	Provider                                            string `json:",omitempty"`
	ExternalURL                                         string `json:",omitempty"`
	Manual, PathStyle, ReadOnly, ConditionalWrites      bool
}

type Credentials struct {
	AccessKey, SecretKey, SessionToken string
}

type Provider struct {
	SessionOnly bool
	cfg         Config
	client      *awss3.Client
	online      atomic.Bool
}

var _ provider.FileProvider = (*Provider)(nil)

func New(ctx context.Context, cfg Config, creds *Credentials) (*Provider, error) {
	cfg.Provider = ResolveProvider(cfg.Provider, cfg.Endpoint)
	cfg.Region = NormalizeRegion(cfg.Provider, cfg.Region)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	externalURL, err := NormalizeExternalURL(cfg.ExternalURL)
	if err != nil {
		return nil, err
	}
	cfg.ExternalURL = externalURL
	if cfg.Bucket == "" || strings.ContainsAny(cfg.Bucket, "/\\") || cfg.Region == "" {
		return nil, fmt.Errorf("bucket and region are required")
	}
	effectiveEndpoint := EffectiveEndpoint(cfg)
	if preset, ok := PresetByID(cfg.Provider); ok && preset.AutoEndpoint && cfg.Endpoint == "" && effectiveEndpoint == "" {
		return nil, fmt.Errorf("enter a valid region")
	}
	if effectiveEndpoint != "" {
		u, err := url.Parse(effectiveEndpoint)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("enter a valid HTTP or HTTPS S3 endpoint")
		}
	}
	if cfg.Prefix != "" && !strings.HasSuffix(cfg.Prefix, "/") {
		cfg.Prefix += "/"
	}
	options := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.Region)}
	if cfg.Manual {
		if creds == nil || creds.AccessKey == "" || creds.SecretKey == "" {
			return nil, fmt.Errorf("S3 access key and secret key are required")
		}
		options = append(options, awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(creds.AccessKey, creds.SecretKey, creds.SessionToken)))
	} else if cfg.Profile != "" {
		options = append(options, awsconfig.WithSharedConfigProfile(cfg.Profile))
	}
	loaded, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, err
	}
	return &Provider{cfg: cfg, client: awss3.NewFromConfig(loaded, func(o *awss3.Options) {
		o.UsePathStyle = cfg.PathStyle
		o.BaseEndpoint = nil
		if effectiveEndpoint != "" {
			o.BaseEndpoint = aws.String(effectiveEndpoint)
		}
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		o.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
	})}, nil
}

func (p *Provider) HostID() provider.HostID        { return provider.HostID(p.cfg.ID) }
func (p *Provider) DisplayName() string            { return p.cfg.Name }
func (p *Provider) Kind() string                   { return "s3" }
func (p *Provider) Badge() string                  { return BadgeLabel(p.cfg.Provider, p.cfg.Endpoint) }
func (p *Provider) Config() Config                 { return p.cfg }
func (p *Provider) EffectiveEndpoint() string      { return EffectiveEndpoint(p.cfg) }
func (p *Provider) HasStoredCredentials() bool     { return p.cfg.Manual && !p.SessionOnly }
func (p *Provider) DisplayPath(path string) string { return DisplayPath(path) }
func (p *Provider) HomeDir() string                { return "/" }
func (p *Provider) Online() bool                   { return p.online.Load() }
func (p *Provider) Bucket() string                 { return p.cfg.Bucket }
func (p *Provider) Prefix() string                 { return p.cfg.Prefix }
func (p *Provider) ConditionalWrites() bool        { return p.cfg.ConditionalWrites && !p.cfg.ReadOnly }
func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: !p.cfg.ReadOnly, ResumableUpload: !p.cfg.ReadOnly}
}
func (p *Provider) Connect(ctx context.Context) error {
	_, err := p.list(ctx, p.cfg.Prefix, "/", "", 1)
	return err
}

func (p *Provider) ListPage(ctx context.Context, dir, token string) ([]provider.Entry, string, error) {
	prefix, isDir, err := parsePath(dir)
	if err != nil || !isDir {
		return nil, "", fmt.Errorf("invalid S3 directory")
	}
	out, err := p.list(ctx, p.cfg.Prefix+prefix, "/", token, 1000)
	if err != nil {
		return nil, "", err
	}
	entries := make([]provider.Entry, 0, len(out.CommonPrefixes)+len(out.Contents))
	for _, group := range out.CommonPrefixes {
		key := aws.ToString(group.Prefix)
		if key != p.cfg.Prefix+prefix && strings.HasPrefix(key, p.cfg.Prefix+prefix) {
			entries = append(entries, p.entry(key, true, 0, time.Time{}, ""))
		}
	}
	for _, item := range out.Contents {
		key := aws.ToString(item.Key)
		if !strings.HasPrefix(key, p.cfg.Prefix+prefix) || key == p.cfg.Prefix || (key == p.cfg.Prefix+prefix && aws.ToInt64(item.Size) == 0) {
			continue
		}
		entries = append(entries, p.entry(key, false, aws.ToInt64(item.Size), aws.ToTime(item.LastModified), ""))
	}
	next := aws.ToString(out.NextContinuationToken)
	if aws.ToBool(out.IsTruncated) && (next == "" || next == token) {
		return nil, "", fmt.Errorf("S3 returned an invalid pagination token")
	}
	if !aws.ToBool(out.IsTruncated) {
		next = ""
	}
	return entries, next, nil
}

func (p *Provider) list(ctx context.Context, prefix, delim, token string, limit int32) (*awss3.ListObjectsV2Output, error) {
	req := &awss3.ListObjectsV2Input{Bucket: aws.String(p.cfg.Bucket), Prefix: aws.String(prefix), MaxKeys: aws.Int32(limit), EncodingType: types.EncodingTypeUrl}
	if delim != "" {
		req.Delimiter = aws.String(delim)
	}
	if token != "" {
		req.ContinuationToken = aws.String(token)
	}
	out, err := p.client.ListObjectsV2(ctx, req)
	if err != nil {
		return nil, err
	}
	p.online.Store(true)
	if out.EncodingType == types.EncodingTypeUrl {
		for i := range out.Contents {
			if err := decodeKey(&out.Contents[i].Key); err != nil {
				return nil, err
			}
		}
		for i := range out.CommonPrefixes {
			if err := decodeKey(&out.CommonPrefixes[i].Prefix); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func decodeKey(field **string) error {
	decoded, err := url.PathUnescape(aws.ToString(*field))
	if err == nil {
		*field = &decoded
	}
	return err
}

func (p *Provider) ListDir(ctx context.Context, dir string) ([]provider.Entry, error) {
	var all []provider.Entry
	for token := ""; ; {
		page, next, err := p.ListPage(ctx, dir, token)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if next == "" {
			return all, nil
		}
		token = next
	}
}

func (p *Provider) entry(key string, dir bool, size int64, mod time.Time, mimeType string) provider.Entry {
	relative := strings.TrimPrefix(key, p.cfg.Prefix)
	name := relative
	if dir {
		name = strings.TrimSuffix(name, "/")
	}
	if index := strings.LastIndexByte(name, '/'); index >= 0 {
		name = name[index+1:]
	}
	if name == "" && relative != "" {
		name = "/"
	}
	ext := ""
	if !dir {
		ext = strings.ToLower(path.Ext(name))
		if mimeType == "" {
			mimeType = mime.TypeByExtension(ext)
		}
	}
	return provider.Entry{HostID: p.HostID(), Path: objectPath(relative, dir), Name: name, IsDir: dir,
		Ext: strings.TrimPrefix(ext, "."), Size: size, ModTime: mod, MimeType: mimeType, IsHidden: strings.HasPrefix(name, ".") && name != "." && name != ".."}
}

func (p *Provider) Stat(ctx context.Context, target string) (provider.Entry, error) {
	key, dir, err := parsePath(target)
	if err != nil {
		return provider.Entry{}, err
	}
	if !dir {
		head, err := p.head(ctx, target)
		if err != nil {
			return provider.Entry{}, err
		}
		return p.entry(p.cfg.Prefix+key, false, aws.ToInt64(head.ContentLength), aws.ToTime(head.LastModified), aws.ToString(head.ContentType)), nil
	}
	if key != "" {
		out, err := p.list(ctx, p.cfg.Prefix+key, "", "", 1)
		if err != nil {
			return provider.Entry{}, err
		}
		if len(out.Contents) == 0 {
			return provider.Entry{}, os.ErrNotExist
		}
	}
	return p.entry(p.cfg.Prefix+key, true, 0, time.Time{}, ""), nil
}

func (p *Provider) head(ctx context.Context, target string) (*awss3.HeadObjectOutput, error) {
	return p.headObject(ctx, target, false)
}

func (p *Provider) headObject(ctx context.Context, target string, withChecksums bool) (*awss3.HeadObjectOutput, error) {
	key, dir, err := parsePath(target)
	if err != nil || dir || key == "" {
		return nil, fmt.Errorf("invalid S3 object")
	}
	req := &awss3.HeadObjectInput{Bucket: aws.String(p.cfg.Bucket), Key: aws.String(p.cfg.Prefix + key)}
	if withChecksums {
		req.ChecksumMode = types.ChecksumModeEnabled
	}
	out, err := p.client.HeadObject(ctx, req)
	if isCode(err, "NotFound", "NoSuchKey", "404") {
		return nil, os.ErrNotExist
	}
	return out, err
}

// ObjectETag returns the current version token for a conditional upload.
func (p *Provider) ObjectETag(ctx context.Context, target string) (string, error) {
	out, err := p.head(ctx, target)
	if err != nil {
		return "", err
	}
	return aws.ToString(out.ETag), nil
}

func isCode(err error, codes ...string) bool {
	var api smithy.APIError
	if !errors.As(err, &api) {
		return false
	}
	for _, code := range codes {
		if api.ErrorCode() == code {
			return true
		}
	}
	return false
}

const fullPreviewLimit = 16 << 20

func (p *Provider) OpenRead(ctx context.Context, target string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	key, dir, err := parsePath(target)
	if err != nil || dir || key == "" {
		return nil, 0, fmt.Errorf("invalid S3 object")
	}
	req := &awss3.GetObjectInput{Bucket: aws.String(p.cfg.Bucket), Key: aws.String(p.cfg.Prefix + key)}
	var size int64
	if r.Offset > 0 || r.Length > 0 {
		head, err := p.head(ctx, target)
		if err != nil {
			return nil, 0, err
		}
		size = aws.ToInt64(head.ContentLength)
		if r.Offset >= size {
			return io.NopCloser(strings.NewReader("")), size, nil
		}
		if r.Length > 0 {
			req.Range = aws.String(fmt.Sprintf("bytes=%d-%d", r.Offset, r.Offset+min(r.Length, size-r.Offset)-1))
		} else {
			req.Range = aws.String(fmt.Sprintf("bytes=%d-", r.Offset))
		}
		req.IfMatch = head.ETag
	}
	out, err := p.client.GetObject(ctx, req)
	if req.Range != nil && isCode(err, "NotImplemented", "InvalidRange", "InvalidRequest", "501", "416") && size <= fullPreviewLimit {
		req.Range = nil
		out, err = p.client.GetObject(ctx, req)
		if err == nil {
			return limitedRead(out.Body, r, size)
		}
	}
	if err != nil {
		return nil, 0, err
	}
	if req.Range == nil {
		return out.Body, aws.ToInt64(out.ContentLength), nil
	}
	if out.ContentRange == nil {
		if size <= fullPreviewLimit {
			return limitedRead(out.Body, r, size)
		}
		out.Body.Close()
		return nil, 0, fmt.Errorf("S3 endpoint does not support ranged preview for this object")
	}
	return out.Body, size, nil
}

type limitedBody struct {
	io.Reader
	io.Closer
}

func limitedRead(body io.ReadCloser, r provider.ReadRange, size int64) (io.ReadCloser, int64, error) {
	if _, err := io.CopyN(io.Discard, body, r.Offset); err != nil {
		body.Close()
		return nil, 0, err
	}
	length := size - r.Offset
	if r.Length > 0 {
		length = min(length, r.Length)
	}
	return limitedBody{Reader: io.LimitReader(body, length), Closer: body}, size, nil
}
