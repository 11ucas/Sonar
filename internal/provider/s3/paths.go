package s3

import (
	"fmt"
	"net/url"
	"strings"
)

// Each path segment records its kind and escapes characters that a file path
// might interpret. Directory paths represent exact prefixes relative to HomeDir.
func objectPath(key string, dir bool) string {
	if key == "" && dir {
		return "/"
	}
	if dir {
		key = strings.TrimSuffix(key, "/")
	}
	parts := strings.Split(key, "/")
	for i, part := range parts {
		kind := "d-"
		if i == len(parts)-1 && !dir {
			kind = "f-"
		}
		parts[i] = kind + url.PathEscape(part)
	}
	return "/" + strings.Join(parts, "/")
}

func parsePath(p string) (key string, dir bool, err error) {
	if p == "/" {
		return "", true, nil
	}
	if !strings.HasPrefix(p, "/") {
		return "", false, fmt.Errorf("invalid object path")
	}
	parts := strings.Split(p[1:], "/")
	for i, part := range parts {
		dir = strings.HasPrefix(part, "d-")
		if !dir && (i != len(parts)-1 || !strings.HasPrefix(part, "f-")) {
			return "", false, fmt.Errorf("invalid object path")
		}
		name, err := url.PathUnescape(part[2:])
		if err != nil || strings.Contains(name, "/") || url.PathEscape(name) != part[2:] {
			return "", false, fmt.Errorf("invalid object path")
		}
		parts[i] = name
	}
	key = strings.Join(parts, "/")
	if dir {
		key += "/"
	}
	return key, dir, nil
}

func DisplayPath(p string) string {
	key, _, err := parsePath(p)
	if err != nil {
		return p
	}
	return "/" + key
}

func Child(dir, name string, folder bool) (string, error) {
	key, isDir, err := parsePath(dir)
	if err != nil || !isDir || name == "" || strings.Contains(name, "/") {
		return "", fmt.Errorf("invalid object name or folder path")
	}
	return objectPath(key+name, folder), nil
}

func DirectoryPath(display string) string {
	if display == "/" || display == "" {
		return "/"
	}
	return objectPath(strings.TrimPrefix(display, "/"), true)
}
