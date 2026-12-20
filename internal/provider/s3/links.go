package s3

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"
)

// NormalizeExternalURL validates and normalizes an optional public base URL
// used to build copied object links. Empty input means links are disabled.
func NormalizeExternalURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, "?# \t\r\n") {
		return "", fmt.Errorf("enter a valid HTTP or HTTPS external link base URL without query or fragment")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Opaque != "" || (strings.ToLower(u.Scheme) != "http" && strings.ToLower(u.Scheme) != "https") {
		return "", fmt.Errorf("enter a valid HTTP or HTTPS external link base URL without query or fragment")
	}
	return strings.TrimRight(raw, "/"), nil
}

// JoinExternalURL appends an object key to a normalized base URL, escaping
// each key segment while preserving the key's slash structure.
func JoinExternalURL(base, key string) string {
	base = strings.TrimRight(base, "/")
	if key == "" {
		return base
	}
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return base + "/" + strings.Join(parts, "/")
}

// ExternalLink returns the configured public link for an object, if any.
func (p *Provider) ExternalLink(target string) (string, bool) {
	if p.cfg.ExternalURL == "" {
		return "", false
	}
	key, dir, err := parsePath(target)
	if err != nil || dir || key == "" {
		return "", false
	}
	return JoinExternalURL(p.cfg.ExternalURL, p.cfg.Prefix+key), true
}

// PresignedURL generates a temporary GET URL for an object using the
// connection's S3 endpoint, path style, and credentials.
func (p *Provider) PresignedURL(ctx context.Context, target string, expires time.Duration) (string, error) {
	key, dir, err := parsePath(target)
	if err != nil || dir || key == "" {
		return "", fmt.Errorf("invalid S3 object")
	}
	client := awss3.NewPresignClient(p.client)
	request, err := client.PresignGetObject(ctx, &awss3.GetObjectInput{
		Bucket: aws.String(p.cfg.Bucket),
		Key:    aws.String(p.cfg.Prefix + key),
	}, awss3.WithPresignExpires(expires))
	if err != nil {
		return "", err
	}
	return request.URL, nil
}
