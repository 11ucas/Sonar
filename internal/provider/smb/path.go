package smb

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// ErrPathEscape reports a path that tries to escape the configured share/root.
	ErrPathEscape = errors.New("smb: path escapes configured root")
	// ErrSymlinkTraversal reports a path that would traverse an SMB reparse point/symlink.
	ErrSymlinkTraversal = errors.New("smb: symbolic link traversal is not allowed")
	// ErrInvalidPath reports a malformed provider path.
	ErrInvalidPath = errors.New("smb: invalid path")
)

// resolvedPath is a provider-visible POSIX-style path mapped into the SMB share.
type resolvedPath struct {
	display  string   // "/" or "/a/b"
	relParts []string // path components below the configured root
	allParts []string // root components followed by relParts
	remote   string   // SMB path using backslashes, relative to the share
}

// splitPath validates and splits a provider path into components. Both "/" and
// "\" are accepted as separators. Traversal components and UNC/drive paths are
// rejected so callers can never address data outside the configured root.
func splitPath(raw string) ([]string, error) {
	if strings.ContainsRune(raw, 0) {
		return nil, fmt.Errorf("%w: path contains NUL", ErrInvalidPath)
	}
	if raw == "" {
		return nil, nil
	}
	if strings.HasPrefix(raw, `\\`) || strings.HasPrefix(raw, "//") {
		return nil, fmt.Errorf("%w: UNC paths are not allowed", ErrPathEscape)
	}
	if hasDrivePrefix(raw) {
		return nil, fmt.Errorf("%w: absolute drive paths are not allowed", ErrPathEscape)
	}
	unified := strings.ReplaceAll(raw, `\`, "/")
	parts := strings.Split(unified, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		// Windows strips trailing dots and spaces from path components. Reject
		// variants such as ".. " or "..." that a Windows server may resolve to
		// a parent directory.
		if part == ".." || strings.TrimRight(part, " ") == ".." || strings.Trim(part, ". ") == "" {
			return nil, fmt.Errorf("%w: %q", ErrPathEscape, raw)
		}
		if strings.ContainsRune(part, 0) {
			return nil, fmt.Errorf("%w: path contains NUL", ErrInvalidPath)
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func hasDrivePrefix(p string) bool {
	return len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z'))
}

func displayForParts(parts []string) string {
	if len(parts) == 0 {
		return "/"
	}
	return "/" + strings.Join(parts, "/")
}

func displayJoin(dir, name string) string {
	if dir == "" || dir == "/" {
		return "/" + name
	}
	return strings.TrimRight(dir, "/") + "/" + name
}

func remoteForParts(parts []string) string {
	return strings.Join(parts, `\`)
}

func remoteJoin(base, name string) string {
	if base == "" {
		return name
	}
	return base + `\` + name
}

func (p *Provider) resolve(raw string) (resolvedPath, error) {
	if p.rootErr != nil {
		return resolvedPath{}, p.rootErr
	}
	rel, err := splitPath(raw)
	if err != nil {
		return resolvedPath{}, err
	}
	all := make([]string, 0, len(p.rootParts)+len(rel))
	all = append(all, p.rootParts...)
	all = append(all, rel...)
	return resolvedPath{
		display:  displayForParts(rel),
		relParts: rel,
		allParts: all,
		remote:   remoteForParts(all),
	}, nil
}

// validServerName rejects entry names that a malicious or broken server could
// use to inject path separators into our virtual path space.
func validServerName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\\`+"\x00") {
		return false
	}
	return true
}

// isPathInside reports whether child is lexically below parent. Comparison is
// case-insensitive because SMB shares are commonly served by case-insensitive
// filesystems.
func isPathInside(child, parent []string) bool {
	if len(child) <= len(parent) {
		return false
	}
	for i := range parent {
		if !strings.EqualFold(child[i], parent[i]) {
			return false
		}
	}
	return true
}

func samePath(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i], b[i]) {
			return false
		}
	}
	return true
}
