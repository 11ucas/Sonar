package s3

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestNormalizeExternalURL(t *testing.T) {
	valid := map[string]string{
		"":                                     "",
		"   ":                                  "",
		"https://cdn.example.com":              "https://cdn.example.com",
		"https://cdn.example.com/":             "https://cdn.example.com",
		"  https://cdn.example.com/files///  ": "https://cdn.example.com/files",
		"http://localhost:9000/bucket/":        "http://localhost:9000/bucket",
		"https://cdn.example.com/a%20b/c/":     "https://cdn.example.com/a%20b/c",
	}
	for raw, want := range valid {
		got, err := NormalizeExternalURL(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeExternalURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"cdn.example.com",
		"ftp://cdn.example.com",
		"https://",
		"https://user:pass@cdn.example.com",
		"https://cdn.example.com/?v=1",
		"https://cdn.example.com/#fragment",
		"https://cdn.example.com/a b",
	} {
		if got, err := NormalizeExternalURL(raw); err == nil {
			t.Errorf("NormalizeExternalURL(%q) = %q, want error", raw, got)
		}
	}
}

func TestExternalLinkJoinsFullKeyAndEscapesSegments(t *testing.T) {
	p, err := New(t.Context(), Config{
		ID: "s3-links", Bucket: "test-bucket", Prefix: "base/", Region: "us-east-1",
		Endpoint: "https://s3.example.test", PathStyle: true, Manual: true,
		ExternalURL: "https://cdn.example.com/files/",
	}, &Credentials{AccessKey: "ak", SecretKey: "sk"})
	if err != nil {
		t.Fatal(err)
	}
	target := objectPath("docs/a b%+雪.txt", false)
	got, ok := p.ExternalLink(target)
	want := "https://cdn.example.com/files/base/docs/a%20b%25+%E9%9B%AA.txt"
	if !ok || got != want {
		t.Fatalf("ExternalLink = %q, %v; want %q", got, ok, want)
	}
	if _, ok := p.ExternalLink(objectPath("docs", true)); ok {
		t.Fatal("directories must not expose external object links")
	}

	plain, err := New(t.Context(), Config{
		ID: "s3-plain", Bucket: "test-bucket", Region: "us-east-1",
		Endpoint: "https://s3.example.test", Manual: true,
	}, &Credentials{AccessKey: "ak", SecretKey: "sk"})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := plain.ExternalLink(target); ok || got != "" {
		t.Fatalf("unconfigured provider returned link %q, %v", got, ok)
	}
}

func TestPresignedURLUsesConnectionEndpointAndCredentials(t *testing.T) {
	p, err := New(t.Context(), Config{
		ID: "s3-links", Bucket: "test-bucket", Prefix: "base/", Region: "us-east-1",
		Endpoint: "https://s3.example.test", PathStyle: true, Manual: true,
	}, &Credentials{AccessKey: "AKIA-TEST", SecretKey: "secret", SessionToken: "session"})
	if err != nil {
		t.Fatal(err)
	}
	target := objectPath("docs/a b%+雪.txt", false)
	raw, err := p.PresignedURL(context.Background(), target, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "https" || u.Host != "s3.example.test" {
		t.Fatalf("unexpected presigned origin: %s", u)
	}
	if u.Path != "/test-bucket/base/docs/a b%+雪.txt" {
		t.Fatalf("unexpected presigned path: %q", u.Path)
	}
	q := u.Query()
	if q.Get("X-Amz-Algorithm") != "AWS4-HMAC-SHA256" ||
		q.Get("X-Amz-Expires") != "3600" ||
		!strings.Contains(q.Get("X-Amz-Credential"), "AKIA-TEST/") ||
		q.Get("X-Amz-Security-Token") != "session" ||
		q.Get("X-Amz-SignedHeaders") != "host" ||
		len(q.Get("X-Amz-Signature")) != 64 ||
		q.Get("X-Amz-Date") == "" {
		t.Fatalf("unexpected presigned query: %v", q)
	}

	long, err := p.PresignedURL(context.Background(), target, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	longURL, err := url.Parse(long)
	if err != nil {
		t.Fatal(err)
	}
	if got := longURL.Query().Get("X-Amz-Expires"); got != "86400" {
		t.Fatalf("custom expiry = %q, want 86400", got)
	}

	if _, err := p.PresignedURL(context.Background(), objectPath("docs", true), time.Hour); err == nil {
		t.Fatal("expected directory presign to fail")
	}
}
