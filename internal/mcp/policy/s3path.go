package policy

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
)

// FormatDisplayPath renders an internal provider path for humans. Providers
// with a custom encoding (S3's d-/f- segments) implement PathResolver and
// convert e.g. "/d-invoices/f-a.pdf" into "/invoices/a.pdf".
func FormatDisplayPath(p provider.FileProvider, internalPath string) string {
	if p == nil {
		return internalPath
	}
	if resolver, ok := p.(provider.PathResolver); ok {
		return resolver.DisplayPath(internalPath)
	}
	return internalPath
}

// ResolveS3Path accepts a friendly POSIX path ("/invoices/a.pdf") or an
// already-encoded internal path ("/d-invoices/f-a.pdf") and returns the
// canonical internal path plus whether it names a directory.
func ResolveS3Path(ctx context.Context, p *s3prov.Provider, userPath string) (internalPath string, isDir bool, err error) {
	if p == nil {
		return "", false, fmt.Errorf("mcp: s3 provider is required")
	}
	if strings.ContainsRune(userPath, 0) {
		return "", false, ErrInvalidPath
	}
	userPath = strings.TrimSpace(userPath)
	if userPath == "" {
		userPath = "/"
	}
	if !strings.HasPrefix(userPath, "/") {
		userPath = "/" + userPath
	}
	clean := path.Clean(userPath)
	if clean == "." {
		clean = "/"
	}
	if !isFriendlyPath(clean) {
		// Already typed: trust the encoding but still stat it so callers get a
		// consistent isDir and existence check.
		entry, statErr := p.Stat(ctx, clean)
		if statErr != nil {
			return "", false, statErr
		}
		return clean, entry.IsDir, nil
	}
	return resolveFriendlyS3Path(ctx, p, clean)
}

// isFriendlyPath reports whether every segment lacks the d-/f- type prefix
// that the S3 provider uses internally.
func isFriendlyPath(p string) bool {
	if p == "/" {
		return true
	}
	for _, segment := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if strings.HasPrefix(segment, "d-") || strings.HasPrefix(segment, "f-") {
			return false
		}
	}
	return true
}

func resolveFriendlyS3Path(ctx context.Context, p *s3prov.Provider, friendly string) (string, bool, error) {
	if friendly == "/" {
		return "/", true, nil
	}
	dirInternal := s3prov.DirectoryPath(friendly)
	// Probe the directory first: a "folder" exists in S3 only as a common
	// prefix, so Stat on the object path would report NotFound.
	if _, err := p.Stat(ctx, dirInternal); err == nil {
		return dirInternal, true, nil
	}
	objectInternal, err := s3prov.Child(s3prov.DirectoryPath(path.Dir(friendly)), path.Base(friendly), false)
	if err != nil {
		return "", false, ErrInvalidPath
	}
	entry, statErr := p.Stat(ctx, objectInternal)
	if statErr != nil {
		return "", false, statErr
	}
	if entry.IsDir {
		return dirInternal, true, nil
	}
	return objectInternal, false, nil
}
