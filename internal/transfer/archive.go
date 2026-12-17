package transfer

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// IsJunkName reports whether a file/directory basename should be skipped during transfer
// (OS metadata clutter and Sonar's own temporary transfer files).
func IsJunkName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return true
	}
	switch name {
	case ".DS_Store", "Thumbs.db", "desktop.ini":
		return true
	}
	if strings.HasPrefix(name, "._") {
		return true
	}
	if strings.HasPrefix(name, ".sonar-pkg-") ||
		strings.HasPrefix(name, ".sonar-download-") ||
		strings.HasPrefix(name, ".sonar-part-") ||
		strings.HasPrefix(name, ".sonar-compress-") ||
		strings.HasSuffix(name, ".sonar.part") {
		return true
	}
	return false
}

// PackEntry describes one local file or empty directory to include in a .tar.gz archive.
type PackEntry struct {
	SourcePath string
	ArchiveRel string // slash-separated relative path inside archive
	IsDir      bool
	Size       int64
	Mode       uint32
	ModTime    time.Time
}

// PackTarGz creates a gzip (BestSpeed) tar archive at outPath from entries.
// Regular files are streamed directly; symlinks and junk files are skipped.
func PackTarGz(ctx context.Context, entries []PackEntry, outPath string, onProgress func(packedFiles int)) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return 0, err
	}
	tmpPath := outPath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	gz, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		return 0, err
	}
	tw := tar.NewWriter(gz)

	packed := 0
	buf := make([]byte, 256*1024)
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		rel := CleanArchiveRelPath(e.ArchiveRel)
		if rel == "" {
			continue
		}
		if IsJunkName(path.Base(rel)) {
			continue
		}
		if e.IsDir {
			mode := int64(e.Mode & 0o777)
			if mode == 0 {
				mode = 0o755
			}
			modTime := e.ModTime
			if modTime.IsZero() {
				modTime = time.Now()
			}
			hdr := &tar.Header{
				Typeflag: tar.TypeDir,
				Name:     rel + "/",
				Mode:     mode,
				ModTime:  modTime,
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return 0, err
			}
			continue
		}

		info, err := os.Lstat(e.SourcePath)
		if err != nil {
			return 0, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		mode := int64(info.Mode().Perm())
		if mode == 0 {
			mode = 0o644
		}
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     rel,
			Size:     info.Size(),
			Mode:     mode,
			ModTime:  info.ModTime(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return 0, err
		}
		src, err := os.Open(e.SourcePath)
		if err != nil {
			return 0, err
		}
		_, copyErr := copyWithContext(ctx, tw, src, buf)
		_ = src.Close()
		if copyErr != nil {
			return 0, copyErr
		}
		packed++
		if onProgress != nil {
			onProgress(packed)
		}
	}

	if err := tw.Close(); err != nil {
		return 0, err
	}
	if err := gz.Close(); err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return 0, err
	}
	cleanup = false
	return info.Size(), nil
}

// ExtractResult summarizes what ExtractTarGz extracted.
type ExtractResult struct {
	ExtractedFiles  int
	SkippedSymlinks int
	SkippedFiles    int
}

// ExtractTarGz safely extracts a .tar.gz archive into destDir with zip-slip protection,
// symlink skipping, junk filtering, conflict handling, and mtime/mode restoration.
func ExtractTarGz(
	ctx context.Context,
	archivePath, destDir string,
	defaultPolicy ConflictPolicy,
	policyForTopLevel func(topName string) ConflictPolicy,
	onProgress func(extractedFiles int),
) (ExtractResult, error) {
	var res ExtractResult
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return res, err
	}
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return res, err
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return res, err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return res, fmt.Errorf("open gzip stream: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	buf := make([]byte, 256*1024)
	type dirMod struct {
		path    string
		modTime time.Time
		mode    os.FileMode
	}
	var dirMods []dirMod

	for {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return res, fmt.Errorf("read tar header: %w", err)
		}
		rel := CleanArchiveRelPath(hdr.Name)
		if rel == "" {
			continue
		}
		if IsJunkName(path.Base(rel)) {
			continue
		}
		if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
			res.SkippedSymlinks++
			continue
		}

		targetPath, err := SafeJoinLocal(absDest, rel)
		if err != nil {
			return res, err
		}

		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return res, err
			}
			mode := os.FileMode(hdr.Mode & 0o777)
			if mode == 0 {
				mode = 0o755
			}
			dirMods = append(dirMods, dirMod{path: targetPath, modTime: hdr.ModTime, mode: mode})

		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
				return res, err
			}
			policy := defaultPolicy
			if policyForTopLevel != nil {
				top := rel
				if idx := strings.IndexByte(rel, '/'); idx >= 0 {
					top = rel[:idx]
				}
				if p := policyForTopLevel(top); p != "" {
					policy = p
				}
			}
			finalPath, skip, err := resolveLocalExtractConflict(targetPath, policy)
			if err != nil {
				return res, err
			}
			if skip {
				res.SkippedFiles++
				continue
			}
			mode := os.FileMode(hdr.Mode & 0o777)
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(finalPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return res, err
			}
			_, copyErr := copyWithContext(ctx, out, tr, buf)
			closeErr := out.Close()
			if copyErr != nil {
				_ = os.Remove(finalPath)
				return res, copyErr
			}
			if closeErr != nil {
				return res, closeErr
			}
			_ = os.Chmod(finalPath, mode)
			if !hdr.ModTime.IsZero() {
				_ = os.Chtimes(finalPath, hdr.ModTime, hdr.ModTime)
			}
			res.ExtractedFiles++
			if onProgress != nil {
				onProgress(res.ExtractedFiles)
			}
		}
	}

	// Restore directory mtimes in reverse order (deepest first).
	for i := len(dirMods) - 1; i >= 0; i-- {
		dm := dirMods[i]
		if !dm.modTime.IsZero() {
			_ = os.Chtimes(dm.path, dm.modTime, dm.modTime)
		}
	}
	return res, nil
}

// CleanArchiveRelPath normalizes a tar member path and rejects absolute or escaping paths.
func CleanArchiveRelPath(raw string) string {
	s := strings.ReplaceAll(raw, "\\", "/")
	s = strings.TrimLeft(s, "/")
	s = path.Clean(s)
	if s == "." || s == "" || s == ".." || strings.HasPrefix(s, "../") {
		return ""
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == ".." {
			return ""
		}
	}
	return s
}

// SafeJoinLocal joins absDest with a slash-separated relative archive path,
// rejecting any path that escapes absDest (zip-slip defense).
func SafeJoinLocal(absDest, rel string) (string, error) {
	cleaned := CleanArchiveRelPath(rel)
	if cleaned == "" {
		return "", fmt.Errorf("invalid archive path %q", rel)
	}
	target := filepath.Join(absDest, filepath.FromSlash(cleaned))
	relCheck, err := filepath.Rel(absDest, target)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return "", fmt.Errorf("archive path escapes destination: %q", rel)
	}
	return target, nil
}

func resolveLocalExtractConflict(targetPath string, policy ConflictPolicy) (string, bool, error) {
	info, err := os.Lstat(targetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return targetPath, false, nil
		}
		return "", false, err
	}
	if info.IsDir() {
		// Never overwrite an existing directory with a regular file silently; rename instead.
		return uniqueLocalPath(targetPath), false, nil
	}
	switch policy {
	case ConflictSkip:
		return "", true, nil
	case ConflictRename:
		return uniqueLocalPath(targetPath), false, nil
	default:
		return targetPath, false, nil
	}
}

// UniqueLocalPath allocates a non-colliding sibling path ("name copy", "name copy 2", ...).
func UniqueLocalPath(targetPath string) string {
	return uniqueLocalPath(targetPath)
}

func uniqueLocalPath(targetPath string) string {
	dir := filepath.Dir(targetPath)
	base := filepath.Base(targetPath)
	ext := filepath.Ext(base)
	if ext == base {
		ext = ""
	}
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		var cand string
		if i == 1 {
			cand = filepath.Join(dir, stem+" copy"+ext)
		} else {
			cand = filepath.Join(dir, fmt.Sprintf("%s copy %d%s", stem, i, ext))
		}
		if _, err := os.Lstat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return fmt.Sprintf("%s.%d", targetPath, time.Now().UnixNano())
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader, buf []byte) (int64, error) {
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
			}
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				return written, nil
			}
			return written, er
		}
	}
}
