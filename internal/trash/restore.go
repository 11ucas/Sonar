package trash

import (
	"io"
	"os"
	"path/filepath"
)

func pathExists(p string) bool {
	if p == "" {
		return false
	}
	_, err := os.Lstat(p)
	return err == nil
}

// UniqueRestorePath resolves a non-conflicting destination for a restored item.
// The original path is used when free; otherwise a localized-neutral " (restored)"
// suffix is appended before the extension. Existing files are never overwritten.
func UniqueRestorePath(original string, isDir bool) (string, bool) {
	if original == "" {
		return "", false
	}
	if !pathExists(original) {
		return original, false
	}
	dir := filepath.Dir(original)
	base := filepath.Base(original)
	stem, ext := base, ""
	if !isDir {
		ext = filepath.Ext(base)
		if ext != "" && ext != base {
			stem = base[:len(base)-len(ext)]
		}
	}
	for n := 1; ; n++ {
		suffix := " (restored)"
		if n > 1 {
			suffix = " (restored " + itoa(n) + ")"
		}
		cand := filepath.Join(dir, stem+suffix+ext)
		if !pathExists(cand) {
			return cand, true
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// movePath renames src to dst, falling back to copy+delete when the paths are
// on different volumes.
func movePath(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !isCrossDeviceError(err) {
		return err
	}
	if err := copyEntry(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyEntry(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if info.IsDir() {
		if err := os.MkdirAll(dst, mode.Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if err := copyEntry(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		}
		_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}
