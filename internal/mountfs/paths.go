package mountfs

import (
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
)

var (
	// ErrInvalidPath reports a malformed or traversal virtual path.
	ErrInvalidPath = errors.New("mountfs: invalid path")
	// ErrNotDir reports a directory-only operation targeting a file.
	ErrNotDir = errors.New("mountfs: not a directory")
	// ErrIsDir reports a file-only operation targeting a directory.
	ErrIsDir = errors.New("mountfs: is a directory")
)

// normalizeVirtualPath canonicalizes an absolute POSIX-like virtual path and
// rejects traversal components.
func normalizeVirtualPath(raw string) (string, error) {
	if raw == "" {
		return "/", nil
	}
	if !strings.HasPrefix(raw, "/") {
		return "", ErrInvalidPath
	}
	if strings.ContainsRune(raw, 0) {
		return "", ErrInvalidPath
	}
	parts := strings.Split(raw[1:], "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			return "", ErrInvalidPath
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return "/", nil
	}
	return "/" + strings.Join(out, "/"), nil
}

func splitVirtualPath(p string) []string {
	if p == "" || p == "/" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(p, "/"), "/")
}

// pathMapper translates virtual POSIX paths to provider paths. Most providers
// use ordinary POSIX paths; S3 encodes each component with d-/f- prefixes so
// object and prefix namespaces stay unambiguous.
type pathMapper struct {
	kind     string
	rootPath string
}

func newPathMapper(p provider.FileProvider, root string) (pathMapper, error) {
	cleanRoot, err := normalizeVirtualPath(root)
	if err != nil {
		return pathMapper{}, err
	}
	return pathMapper{kind: p.Kind(), rootPath: cleanRoot}, nil
}

func (m pathMapper) providerPath(virtual string, isDir bool) (string, error) {
	v, err := normalizeVirtualPath(virtual)
	if err != nil {
		return "", err
	}
	parts := append(splitVirtualPath(m.rootPath), splitVirtualPath(v)...)
	if m.kind == "s3" {
		if len(parts) == 0 {
			return "/", nil
		}
		encoded := make([]string, len(parts))
		for i, part := range parts {
			prefix := "d-"
			if i == len(parts)-1 && !isDir {
				prefix = "f-"
			}
			encoded[i] = prefix + url.PathEscape(part)
		}
		return "/" + strings.Join(encoded, "/"), nil
	}
	if len(parts) == 0 {
		return "/", nil
	}
	return path.Join(append([]string{"/"}, parts...)...), nil
}
