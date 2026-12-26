package pdfnative

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// defaultFontDirs returns the platform's common system font directories.
// Missing directories are ignored when the font staging tree is built.
func defaultFontDirs() []string {
	home, _ := os.UserHomeDir()
	addHome := func(parts ...string) string {
		if home == "" {
			return ""
		}
		return filepath.Join(append([]string{home}, parts...)...)
	}

	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/System/Library/Fonts",
			"/System/Library/Fonts/Supplemental",
			"/Library/Fonts",
			addHome("Library", "Fonts"),
		}
	case "windows":
		var dirs []string
		if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
			dirs = append(dirs, filepath.Join(sysRoot, "Fonts"))
		} else {
			dirs = append(dirs, "C:\\Windows\\Fonts")
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "Microsoft", "Windows", "Fonts"))
		}
		return dirs
	default:
		return []string{
			"/usr/share/fonts",
			"/usr/local/share/fonts",
			addHome(".local", "share", "fonts"),
			addHome(".fonts"),
		}
	}
}

func expandFontDir(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				path = home
			} else {
				path = filepath.Join(home, path[2:])
			}
		}
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return filepath.Clean(path)
}

// prepareFontStage builds a temporary host directory tree that exposes all
// usable font directories under the guest path /usr/share/fonts.
//
// PDFium's Linux font loader scans /usr/share/fonts,
// /usr/share/X11/fonts/{TTF,Type1} and /usr/local/share/fonts. Mounting a host
// directory directly on one of those exact guest paths does not work with the
// Emscripten/WASI filesystem layer used by the WebAssembly build: Emscripten
// resolves the mount root to a relative "." and PDFium's folder scan then
// finds nothing. Mounting a parent (/usr/share) and placing the fonts in its
// "fonts" subdirectory gives Emscripten a non-empty relative path and scanning
// works. Extra font directories are therefore symlinked (with a hard-link/copy
// fallback on platforms where symlinks are unavailable) into
// <stage>/share/fonts/<n>.
//
// The returned shareDir must be mounted at /usr/share and the returned
// cleanup function removes the staging tree.
func prepareFontStage(extraDirs []string) (shareDir string, cleanup func(), err error) {
	type fontRoot struct {
		dir   string
		extra bool
	}
	seen := make(map[string]int)
	var roots []fontRoot
	addRoot := func(raw string, extra bool) {
		dir := expandFontDir(raw)
		if dir == "" {
			return
		}
		if idx, ok := seen[dir]; ok {
			if extra {
				roots[idx].extra = true
			}
			return
		}
		info, statErr := os.Stat(dir)
		if statErr != nil || !info.IsDir() {
			return
		}
		seen[dir] = len(roots)
		roots = append(roots, fontRoot{dir: dir, extra: extra})
	}
	for _, raw := range defaultFontDirs() {
		addRoot(raw, false)
	}
	for _, raw := range extraDirs {
		addRoot(raw, true)
	}

	// On Windows prefer the user cache directory for the staging tree: it is
	// normally on the same volume as C:\Windows\Fonts, which lets font
	// files be hard-linked instead of copied.
	stageBase := ""
	if runtime.GOOS == "windows" {
		if cache, cacheErr := os.UserCacheDir(); cacheErr == nil && cache != "" {
			base := filepath.Join(cache, "sonar")
			if mkErr := os.MkdirAll(base, 0o755); mkErr == nil {
				stageBase = base
			}
		}
	}
	stageRoot, err := os.MkdirTemp(stageBase, "sonar-pdf-fonts-*")
	if err != nil {
		return "", nil, fmt.Errorf("pdfnative: create font staging dir: %w", err)
	}
	cleanup = func() { _ = os.RemoveAll(stageRoot) }

	shareDir = filepath.Join(stageRoot, "share")
	fontsDir := filepath.Join(shareDir, "fonts")
	if err := os.MkdirAll(fontsDir, 0o755); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("pdfnative: create font staging tree: %w", err)
	}

	// Collect every font file and stage them flat directly under fonts/.
	// CJK-capable fonts are sorted first so they are always found even if a
	// host filesystem/directory enumeration limits how many entries PDFium
	// scans; the staged layout stays flat to avoid recursive directory
	// traversal or directory symlinks inside the wazero/Emscripten layer.
	type fontCandidate struct {
		path     string
		name     string
		priority int
	}
	var candidates []fontCandidate
	for _, root := range roots {
		_ = filepath.WalkDir(root.dir, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil || entry == nil || entry.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(entry.Name())) {
			case ".ttf", ".ttc", ".otf":
			default:
				return nil
			}
			priority := fontPriority(entry.Name())
			// On Windows, PDFium's Emscripten folder scan fails when the
			// staged directory holds the full system font set. Limit default
			// system directories to the Simplified-Chinese fonts needed for
			// CJK fallback; explicit Config.FontDirs entries are always staged.
			if runtime.GOOS == "windows" && !root.extra && priority != 0 {
				return nil
			}
			candidates = append(candidates, fontCandidate{
				path:     path,
				name:     strings.ToLower(entry.Name()),
				priority: priority,
			})
			return nil
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].priority != candidates[j].priority {
			return candidates[i].priority < candidates[j].priority
		}
		if candidates[i].name != candidates[j].name {
			return candidates[i].name < candidates[j].name
		}
		return candidates[i].path < candidates[j].path
	})
	for i, c := range candidates {
		target := filepath.Join(fontsDir, fmt.Sprintf("%03d-%s", i, c.name))
		if runtime.GOOS != "windows" {
			if err := os.Symlink(c.path, target); err == nil {
				continue
			}
		}
		if err := os.Link(c.path, target); err == nil {
			continue
		}
		if data, err := os.ReadFile(c.path); err == nil {
			_ = os.WriteFile(target, data, 0o644)
		}
	}
	return shareDir, cleanup, nil
}

// fontPriority puts Simplified-Chinese-capable fonts first in the staged
// directory, then other CJK fonts, then everything else.
func fontPriority(name string) int {
	lower := strings.ToLower(name)
	for _, key := range []string{
		"msyh", "yahei", "simsun", "simhei", "simkai", "simfang", "deng",
		"songti", "pingfang", "stheit", "hiragino", "arial unicode",
		"source han", "sourcehan", "noto sans sc", "noto sans cjk",
		"noto serif cjk", "wenquanyi", "wqy", "uming", "ukai", "heiti",
	} {
		if strings.Contains(lower, key) {
			return 0
		}
	}
	for _, key := range []string{
		"unicode", "noto", "cjk", "mingliu", "msjh", "msgothic", "gothic",
		"mincho", "malgun", "gulim", "batang",
	} {
		if strings.Contains(lower, key) {
			return 1
		}
	}
	return 2
}
