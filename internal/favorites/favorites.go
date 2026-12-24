package favorites

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	KindHome         = "home"
	KindDesktop      = "desktop"
	KindDownloads    = "downloads"
	KindDocuments    = "documents"
	KindPictures     = "pictures"
	KindPhotos       = "photos"
	KindVideos       = "videos"
	KindAudio        = "audio"
	KindApplications = "applications"
	KindProjects     = "projects"
	KindCustom       = "custom"
)

// Candidate describes an unverified favorite directory candidate.
type Candidate struct {
	Kind  string
	Label string
	Path  string
}

// Snapshot is an immutable view of persisted favorites settings.
type Snapshot struct {
	Initialized bool
	Items       []config.FavoriteConfig
}

// SnapshotFromConfig copies favorite settings from cfg.
func SnapshotFromConfig(cfg *config.Config) Snapshot {
	if cfg == nil {
		return Snapshot{}
	}
	return Snapshot{
		Initialized: cfg.FavoritesInitialized,
		Items:       slices.Clone(cfg.Favorites),
	}
}

// NormalizeKind maps arbitrary kind strings to one of the known built-in kinds or KindCustom.
func NormalizeKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindHome:
		return KindHome
	case KindDesktop:
		return KindDesktop
	case KindDownloads:
		return KindDownloads
	case KindDocuments:
		return KindDocuments
	case KindPictures:
		return KindPictures
	case KindPhotos:
		return KindPhotos
	case KindVideos:
		return KindVideos
	case KindAudio:
		return KindAudio
	case KindApplications:
		return KindApplications
	case KindProjects:
		return KindProjects
	default:
		return KindCustom
	}
}

// DisplayFallback returns label when non-empty or the basename of p on the current OS.
func DisplayFallback(p, label string) string {
	return DisplayFallbackForOS(p, label, runtime.GOOS)
}

// DisplayFallbackForOS returns label when non-empty or the basename of p according to targetOS.
func DisplayFallbackForOS(p, label, targetOS string) string {
	if s := strings.TrimSpace(label); s != "" {
		return s
	}
	raw := strings.TrimSpace(p)
	if raw == "" {
		return ""
	}
	if strings.EqualFold(targetOS, "windows") || LooksLikeWindowsPath(raw) {
		norm := CleanWindowsPath(raw)
		trimmed := strings.TrimRight(norm, `\`)
		// Drive root like "C:" -> return "C:\"
		if len(trimmed) == 2 && trimmed[1] == ':' {
			return trimmed + `\`
		}
		if idx := strings.LastIndexByte(trimmed, '\\'); idx >= 0 {
			base := trimmed[idx+1:]
			if base != "" {
				return base
			}
		}
		return norm
	}
	clean := path.Clean(strings.ReplaceAll(raw, `\`, "/"))
	base := path.Base(clean)
	if base == "" || base == "." || base == "/" {
		return clean
	}
	return base
}

// LooksLikeWindowsPath reports whether p resembles a Windows drive or UNC path.
func LooksLikeWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.HasPrefix(p, `\\`)
}

// CleanWindowsPath normalizes a Windows path on any host OS using backslashes.
func CleanWindowsPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	isUNC := strings.HasPrefix(raw, `\\`) || strings.HasPrefix(raw, `//`)
	slash := strings.ReplaceAll(raw, `\`, "/")
	if isUNC {
		trimmed := strings.TrimLeft(slash, "/")
		cleaned := path.Clean("/" + trimmed)
		if cleaned == "/" {
			return `\\`
		}
		return `\` + strings.ReplaceAll(cleaned, "/", `\`)
	}
	if len(slash) >= 2 && slash[1] == ':' && ((slash[0] >= 'a' && slash[0] <= 'z') || (slash[0] >= 'A' && slash[0] <= 'Z')) {
		vol := strings.ToUpper(slash[:1]) + ":"
		rest := slash[2:]
		if rest == "" || rest == "/" {
			return vol + `\`
		}
		cleaned := path.Clean("/" + strings.TrimLeft(rest, "/"))
		if cleaned == "/" {
			return vol + `\`
		}
		return vol + strings.ReplaceAll(cleaned, "/", `\`)
	}
	cleaned := path.Clean(slash)
	return strings.ReplaceAll(cleaned, "/", `\`)
}

// Materialize filters candidates to existing directories and deduplicates entries
// pointing to the same physical directory via os.SameFile (handling
// case-insensitive filesystems on macOS/Windows and symlinks).
func Materialize(candidates []Candidate, allowMissingHome bool) []provider.Favorite {
	items := make([]provider.Favorite, 0, len(candidates))
	seenPaths := make(map[string]bool, len(candidates))
	seenInfos := make([]os.FileInfo, 0, len(candidates))

	for _, cand := range candidates {
		raw := strings.TrimSpace(cand.Path)
		if raw == "" {
			continue
		}
		clean := filepath.Clean(raw)
		if seenPaths[clean] {
			continue
		}
		kind := NormalizeKind(cand.Kind)

		st, err := os.Stat(clean)
		if err != nil {
			if !(allowMissingHome && kind == KindHome) {
				continue
			}
		} else {
			if !st.IsDir() {
				continue
			}
			dup := false
			for _, prev := range seenInfos {
				if os.SameFile(prev, st) {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			seenInfos = append(seenInfos, st)
		}

		seenPaths[clean] = true
		items = append(items, provider.Favorite{
			Kind:  kind,
			Label: DisplayFallback(clean, cand.Label),
			Path:  clean,
		})
	}
	return items
}

// Resolve computes the materialized sidebar favorites for the current host.
func Resolve(home string, snap Snapshot) []provider.Favorite {
	if snap.Initialized {
		cands := make([]Candidate, 0, len(snap.Items))
		for _, fc := range snap.Items {
			cands = append(cands, Candidate{
				Kind:  NormalizeKind(fc.Kind),
				Label: fc.Label,
				Path:  fc.Path,
			})
		}
		return Materialize(cands, false)
	}
	return Materialize(PlatformDefaultCandidates(home), true)
}

// ParseXDGUserDirs parses ~/.config/user-dirs.dirs into a map of XDG_*_DIR keys
// to cleaned absolute directory paths.
func ParseXDGUserDirs(content, home string) map[string]string {
	out := make(map[string]string)
	cleanHome := ""
	if home != "" {
		cleanHome = filepath.Clean(home)
	}

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)

		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" || val == "" {
			continue
		}

		val = unquoteXDGValue(val)
		if val == "" {
			continue
		}

		if cleanHome != "" {
			if val == "$HOME" || val == "${HOME}" {
				// XDG convention: pointing a user dir to $HOME disables that folder.
				continue
			}
			if strings.HasPrefix(val, "$HOME/") {
				val = filepath.Join(cleanHome, val[len("$HOME/"):])
			} else if strings.HasPrefix(val, "${HOME}/") {
				val = filepath.Join(cleanHome, val[len("${HOME}/"):])
			} else if !filepath.IsAbs(val) {
				val = filepath.Join(cleanHome, val)
			}
		}

		cleanVal := filepath.Clean(val)
		if cleanHome != "" && cleanVal == cleanHome {
			continue
		}
		out[key] = cleanVal
	}
	return out
}

// ParsePOSIXXDGUserDirs parses user-dirs.dirs for a POSIX remote host using
// forward-slash paths regardless of the client operating system.
func ParsePOSIXXDGUserDirs(content, home string) map[string]string {
	out := make(map[string]string)
	cleanHome := ""
	if home != "" {
		cleanHome = path.Clean(home)
	}
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" || val == "" {
			continue
		}
		val = unquoteXDGValue(val)
		if val == "" {
			continue
		}
		if cleanHome != "" {
			if val == "$HOME" || val == "${HOME}" {
				continue
			}
			if strings.HasPrefix(val, "$HOME/") {
				val = path.Join(cleanHome, val[len("$HOME/"):])
			} else if strings.HasPrefix(val, "${HOME}/") {
				val = path.Join(cleanHome, val[len("${HOME}/"):])
			} else if !path.IsAbs(val) {
				val = path.Join(cleanHome, val)
			}
		}
		cleanVal := path.Clean(val)
		if cleanHome != "" && cleanVal == cleanHome {
			continue
		}
		out[key] = cleanVal
	}
	return out
}

func unquoteXDGValue(val string) string {
	if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
		inner := val[1 : len(val)-1]
		var b strings.Builder
		b.Grow(len(inner))
		for i := 0; i < len(inner); i++ {
			if inner[i] == '\\' && i+1 < len(inner) {
				i++
			}
			b.WriteByte(inner[i])
		}
		return b.String()
	}
	if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
		return val[1 : len(val)-1]
	}
	return val
}

// SameDirPath reports whether a and b refer to the same local directory.
func SameDirPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if ca == cb {
		return true
	}
	if runtime.GOOS == "windows" && LooksLikeWindowsPath(ca) && LooksLikeWindowsPath(cb) {
		return strings.EqualFold(CleanWindowsPath(ca), CleanWindowsPath(cb))
	}
	fa, errA := os.Stat(ca)
	if errA != nil {
		return false
	}
	fb, errB := os.Stat(cb)
	if errB != nil {
		return false
	}
	return os.SameFile(fa, fb)
}

// InferKind returns the built-in favorite kind matching dirPath on this OS, or KindCustom.
func InferKind(home, dirPath string) string {
	candidates := PlatformDefaultCandidates(home)
	if home != "" && dirPath != "" {
		// Windows KnownFolderPath points at the real profile folders, which can
		// differ from the app's configured home in tests and portable setups.
		for _, cand := range []Candidate{
			{Kind: KindHome, Path: home},
			{Kind: KindDesktop, Path: filepath.Join(home, "Desktop")},
			{Kind: KindDownloads, Path: filepath.Join(home, "Downloads")},
			{Kind: KindDocuments, Path: filepath.Join(home, "Documents")},
			{Kind: KindPictures, Path: filepath.Join(home, "Pictures")},
		} {
			candidates = append(candidates, cand)
		}
	}
	for _, cand := range candidates {
		if SameDirPath(cand.Path, dirPath) {
			return NormalizeKind(cand.Kind)
		}
	}
	return KindCustom
}

// WrapOptional returns a pointer to a non-nil slice copy so JSON marshals [] rather than null.
func WrapOptional(items []provider.Favorite) *[]provider.Favorite {
	copied := make([]provider.Favorite, len(items))
	copy(copied, items)
	return &copied
}

// CloneOptional deep-copies an optional favorites pointer, preserving nil vs empty.
func CloneOptional(src *[]provider.Favorite) *[]provider.Favorite {
	if src == nil {
		return nil
	}
	return WrapOptional(*src)
}

// OptionalEqual reports whether two optional favorite lists are identical (including nil vs empty).
func OptionalEqual(a, b *[]provider.Favorite) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return slices.Equal(*a, *b)
}
