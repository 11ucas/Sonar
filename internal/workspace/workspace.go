// Package workspace holds the pure definition logic for user workspaces:
// named flat collections of live (host, path) member references. All UI and
// provider access lives in internal/ui/mainwin; this package only manipulates
// config values so it stays trivially testable.
package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/provider"
)

// CurrentVersion is written to new/edited workspaces for future migrations.
const CurrentVersion = 1

// NewID generates a workspace ID without pulling in a new dependency.
func NewID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "ws-" + hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return "ws-" + hex.EncodeToString(b[:])
}

// MemberKey is the identity of a member inside one workspace: host + cleaned
// path. Comparison is lexical (no symlink resolution), matching Q12.
func MemberKey(hostID provider.HostID, p string) string {
	clean := CleanPathForHost(hostID, p)
	if favorites.LooksLikeWindowsPath(clean) {
		return string(hostID) + "\x00" + strings.ToLower(clean)
	}
	return string(hostID) + "\x00" + clean
}

// CleanPathForHost lexically cleans a path using the target host conventions:
// local paths use the OS, Windows-looking remote paths use backslashes, other
// remote paths use forward slashes.
func CleanPathForHost(hostID provider.HostID, p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if hostID == provider.LocalHostID {
		if favorites.LooksLikeWindowsPath(p) {
			return favorites.CleanWindowsPath(p)
		}
		return filepath.Clean(p)
	}
	if favorites.LooksLikeWindowsPath(p) {
		return favorites.CleanWindowsPath(p)
	}
	return path.Clean(p)
}

// usesWindowsPaths reports whether p on hostID follows Windows path syntax:
// any Windows-looking path (drive letter / UNC) or a path on a local Windows
// host, including rooted paths without a drive letter.
func usesWindowsPaths(hostID provider.HostID, p string) bool {
	if favorites.LooksLikeWindowsPath(p) {
		return true
	}
	return hostID == provider.LocalHostID && runtime.GOOS == "windows"
}

// BaseName returns the display base name of a path on its host conventions.
func BaseName(hostID provider.HostID, p string) string {
	clean := CleanPathForHost(hostID, p)
	if clean == "" {
		return ""
	}
	if usesWindowsPaths(hostID, clean) {
		trimmed := strings.TrimRight(clean, `\`)
		if len(trimmed) == 2 && trimmed[1] == ':' {
			return trimmed + `\`
		}
		if idx := strings.LastIndexByte(trimmed, '\\'); idx >= 0 {
			return trimmed[idx+1:]
		}
		return trimmed
	}
	base := path.Base(clean)
	if base == "." || base == "/" {
		return clean
	}
	return base
}

func ExtOf(hostID provider.HostID, p string) string {
	name := BaseName(hostID, p)
	ext := ""
	if favorites.LooksLikeWindowsPath(p) {
		if idx := strings.LastIndexByte(name, '.'); idx > 0 {
			ext = name[idx:]
		}
	} else if idx := strings.LastIndexByte(name, '.'); idx > 0 {
		ext = name[idx:]
	}
	return strings.ToLower(ext)
}

// MemberFromEntry snapshots a provider entry into a persisted member. The
// cached fields only back the offline/missing rendering; live stat wins.
func MemberFromEntry(ent provider.Entry) config.WorkspaceMemberConfig {
	display := ent.Name
	if display == "" {
		display = BaseName(ent.HostID, ent.Path)
	}
	ext := ent.Ext
	if ext == "" {
		ext = ExtOf(ent.HostID, ent.Path)
	}
	modTime := ""
	if !ent.ModTime.IsZero() {
		modTime = ent.ModTime.UTC().Format(time.RFC3339)
	}
	return config.WorkspaceMemberConfig{
		HostID:  string(ent.HostID),
		Path:    CleanPathForHost(ent.HostID, ent.Path),
		Name:    display,
		IsDir:   ent.IsDir,
		Ext:     strings.ToLower(ext),
		Size:    ent.Size,
		ModTime: modTime,
	}
}

// DisplayNameOf resolves the root-list label for a member (alias reserved, then
// cached name, then the real base name).
func DisplayNameOf(m config.WorkspaceMemberConfig) string {
	if s := strings.TrimSpace(m.Alias); s != "" {
		return s
	}
	if s := strings.TrimSpace(m.Name); s != "" {
		return s
	}
	return BaseName(provider.HostID(m.HostID), m.Path)
}

// CachedModTimeOf parses the persisted mod time, zero when unknown.
func CachedModTimeOf(m config.WorkspaceMemberConfig) time.Time {
	if strings.TrimSpace(m.ModTime) == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, m.ModTime)
	if err != nil {
		return time.Time{}
	}
	return t
}

// ContainsMember reports whether the workspace already references host+path.
func ContainsMember(ws config.WorkspaceConfig, hostID provider.HostID, p string) bool {
	key := MemberKey(hostID, p)
	for _, m := range ws.Members {
		if MemberKey(provider.HostID(m.HostID), m.Path) == key {
			return true
		}
	}
	return false
}

// NameTaken reports whether another workspace already uses name (trimmed,
// case-insensitive). excludeID skips the workspace currently being edited.
func NameTaken(items []config.WorkspaceConfig, name, excludeID string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, ws := range items {
		if excludeID != "" && ws.ID == excludeID {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(ws.Name), name) {
			return true
		}
	}
	return false
}

// Find returns a copy of the workspace with id, if present.
func Find(items []config.WorkspaceConfig, id string) (config.WorkspaceConfig, bool) {
	for _, ws := range items {
		if ws.ID == id {
			return ws, true
		}
	}
	return config.WorkspaceConfig{}, false
}

// IndexOf returns the position of the workspace with id, or -1.
func IndexOf(items []config.WorkspaceConfig, id string) int {
	for i, ws := range items {
		if ws.ID == id {
			return i
		}
	}
	return -1
}

// RewriteMemberPaths rewrites member paths after a rename/move on hostID from
// oldPath to newPath: an exact member moves with it, and members nested under
// a moved directory follow their parent. Returns how many members changed.
func RewriteMemberPaths(items []config.WorkspaceConfig, hostID provider.HostID, oldPath, newPath string) int {
	oldClean := CleanPathForHost(hostID, oldPath)
	newClean := CleanPathForHost(hostID, newPath)
	if oldClean == "" || newClean == "" || oldClean == newClean {
		return 0
	}
	changed := 0
	for i := range items {
		for j := range items[i].Members {
			m := &items[i].Members[j]
			if provider.HostID(m.HostID) != hostID {
				continue
			}
			cur := CleanPathForHost(hostID, m.Path)
			next, ok := rewritePrefix(cur, oldClean, newClean, hostID)
			if !ok {
				continue
			}
			m.Path = next
			if m.Name != "" {
				m.Name = BaseName(hostID, next)
			}
			if !m.IsDir {
				m.Ext = ExtOf(hostID, next)
			}
			changed++
		}
	}
	return changed
}

func rewritePrefix(cur, oldPath, newPath string, hostID provider.HostID) (string, bool) {
	win := usesWindowsPaths(hostID, oldPath)
	equal := func(a, b string) bool {
		if win {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	if equal(cur, oldPath) {
		return newPath, true
	}
	sep := "/"
	if win {
		sep = `\`
	} else if hostID == provider.LocalHostID {
		sep = string(filepath.Separator)
	}
	prefix := oldPath
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	if len(cur) > len(prefix) && equal(cur[:len(prefix)], prefix) {
		base := newPath
		if !strings.HasSuffix(base, sep) {
			base += sep
		}
		return base + cur[len(prefix):], true
	}
	return "", false
}
