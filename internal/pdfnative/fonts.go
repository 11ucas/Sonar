package pdfnative

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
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
	all := append(defaultFontDirs(), extraDirs...)
	seen := make(map[string]struct{})
	var dirs []string
	for _, raw := range all {
		dir := expandFontDir(raw)
		if dir == "" {
			continue
		}
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		info, statErr := os.Stat(dir)
		if statErr != nil || !info.IsDir() {
			continue
		}
		dirs = append(dirs, dir)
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

	for i, dir := range dirs {
		name := fmt.Sprintf("%03d-%s", i, sanitizeFontDirName(filepath.Base(dir)))
		dst := filepath.Join(fontsDir, name)
		if err := linkFontDir(dst, dir); err != nil {
			// A single unreadable font directory should not prevent the engine
			// from starting with the remaining directories.
			continue
		}
	}
	return shareDir, cleanup, nil
}

func sanitizeFontDirName(name string) string {
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "fonts"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "fonts"
	}
	return b.String()
}

func linkFontDir(dst, src string) error {
	if runtime.GOOS != "windows" {
		if err := os.Symlink(src, dst); err == nil {
			return nil
		}
	}
	// Windows symlinks (and directory symlinks in general) are not reliably
	// readable through the wazero WASI filesystem layer, so stage real
	// directories and regular files there. Hard links avoid copying large
	// fonts on the same volume; copying is the last resort, for example for
	// bundled fonts on another drive.
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			target := filepath.Join(dst, rel)
			if rel == "." {
				return os.MkdirAll(dst, 0o755)
			}
			return os.MkdirAll(target, 0o755)
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".ttf", ".ttc", ".otf":
		default:
			return nil
		}
		// Stage with lowercase names: PDFium's Linux folder scanner checks
		// extensions case-sensitively, while Windows font directories are
		// case-insensitive and may carry mixed-case file names.
		target := filepath.Join(filepath.Dir(filepath.Join(dst, rel)), strings.ToLower(entry.Name()))
		if runtime.GOOS != "windows" {
			if err := os.Symlink(path, target); err == nil {
				return nil
			}
		}
		if err := os.Link(path, target); err == nil {
			return nil
		}
		if data, err := os.ReadFile(path); err == nil {
			if err := os.WriteFile(target, data, 0o644); err != nil {
				return nil
			}
		}
		return nil
	})
}
