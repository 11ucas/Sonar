package local

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// TrashFunc optionally delegates trashing to the desktop shell (e.g. mygo.Shell.TrashItemResult).
type TrashFunc func(path string) (string, error)

// Provider implements provider.FileProvider for the local OS filesystem.
type Provider struct {
	displayName string
	trashFn     TrashFunc
}

func New(trashFn TrashFunc) *Provider {
	name, err := os.Hostname()
	if err != nil || name == "" {
		name = "This Machine"
	}
	return &Provider{
		displayName: name,
		trashFn:     trashFn,
	}
}

func (p *Provider) HostID() provider.HostID {
	return provider.LocalHostID
}

func (p *Provider) DisplayName() string {
	return p.displayName
}

func (p *Provider) Kind() string {
	return "local"
}

func (p *Provider) HomeDir() string {
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Clean(h)
	}
	return "/"
}

func (p *Provider) Online() bool {
	return true
}

func (p *Provider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:  true,
		Writable:  true,
		Indexed:   true,
		AISearch:  true,
		Watchable: true,
	}
}

func (p *Provider) ListDir(ctx context.Context, dirPath string) ([]provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clean := filepath.Clean(dirPath)
	des, err := os.ReadDir(clean)
	if err != nil {
		return nil, err
	}

	entries := make([]provider.Entry, 0, len(des))
	for _, de := range des {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := de.Name()
		full := filepath.Join(clean, name)
		info, err := de.Info()
		if err != nil {
			continue
		}
		isDir := de.IsDir()
		var symlink string
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(full); err == nil {
				symlink = target
			}
			if st, err := os.Stat(full); err == nil {
				isDir = st.IsDir()
				info = st
			}
		}
		ext := ""
		mimeType := "inode/directory"
		if !isDir {
			ext = strings.ToLower(filepath.Ext(name))
			mimeType = detectMimeByExt(ext)
		}
		entries = append(entries, provider.Entry{
			HostID:    provider.LocalHostID,
			Path:      full,
			Name:      name,
			Ext:       ext,
			IsDir:     isDir,
			Size:      info.Size(),
			ModTime:   info.ModTime(),
			AddedTime: directoryAddedTime(full),
			MimeType:  mimeType,
			IsHidden:  strings.HasPrefix(name, "."),
			Symlink:   symlink,
		})
	}

	// Default order: directories first, then case-insensitive alphabetical.
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	return entries, nil
}

func (p *Provider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	if err := ctx.Err(); err != nil {
		return provider.Entry{}, err
	}
	clean := filepath.Clean(path)
	info, err := os.Stat(clean)
	if err != nil {
		return provider.Entry{}, err
	}
	name := filepath.Base(clean)
	ext := ""
	mimeType := "inode/directory"
	if !info.IsDir() {
		ext = strings.ToLower(filepath.Ext(name))
		mimeType = detectMimeWithSniff(clean, ext)
	}
	return provider.Entry{
		HostID:   provider.LocalHostID,
		Path:     clean,
		Name:     name,
		Ext:      ext,
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		ModTime:  info.ModTime(),
		MimeType: mimeType,
		IsHidden: strings.HasPrefix(name, "."),
	}, nil
}

type limitedReadCloser struct {
	io.Reader
	closer io.Closer
}

func (l *limitedReadCloser) Close() error { return l.closer.Close() }

func (p *Provider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	totalSize := info.Size()
	if r.Offset > 0 {
		if _, err := f.Seek(r.Offset, io.SeekStart); err != nil {
			f.Close()
			return nil, 0, err
		}
	}
	if r.Length > 0 {
		return &limitedReadCloser{Reader: io.LimitReader(f, r.Length), closer: f}, totalSize, nil
	}
	return f, totalSize, nil
}

func (p *Provider) WriteFile(ctx context.Context, path string, r io.Reader, expectedModTime time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	clean := filepath.Clean(path)
	if !expectedModTime.IsZero() {
		info, err := os.Stat(clean)
		if err == nil && !info.ModTime().Truncate(time.Millisecond).Equal(expectedModTime.Truncate(time.Millisecond)) {
			return provider.ErrConflict
		}
	}

	dir := filepath.Dir(clean)
	tmp, err := os.CreateTemp(dir, ".sonar-write-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	// Preserve existing permissions if the file already exists.
	if info, err := os.Stat(clean); err == nil {
		_ = os.Chmod(tmpPath, info.Mode().Perm())
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}

func (p *Provider) Mkdir(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.MkdirAll(filepath.Clean(path), 0o755)
}

func (p *Provider) Rename(ctx context.Context, oldPath, newPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(filepath.Clean(oldPath), filepath.Clean(newPath))
}

func (p *Provider) Copy(ctx context.Context, srcPath, dstPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	srcClean := filepath.Clean(srcPath)
	dstClean := filepath.Clean(dstPath)
	info, err := os.Stat(srcClean)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return copyDir(ctx, srcClean, dstClean)
	}
	return copyFile(ctx, srcClean, dstClean, info.Mode().Perm())
}

func copyFile(ctx context.Context, src, dst string, mode os.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func copyDir(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		return copyFile(ctx, path, target, info.Mode().Perm())
	})
}

func (p *Provider) MoveToTrash(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean := filepath.Clean(path)
	if p.trashFn != nil {
		if trashed, err := p.trashFn(clean); err == nil {
			return trashed, nil
		}
	}
	return fallbackTrash(clean)
}

func fallbackTrash(src string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	var filesDir, infoDir string
	if runtime.GOOS == "darwin" {
		filesDir = filepath.Join(home, ".Trash")
	} else {
		dataHome := os.Getenv("XDG_DATA_HOME")
		if dataHome == "" {
			dataHome = filepath.Join(home, ".local", "share")
		}
		filesDir = filepath.Join(dataHome, "Trash", "files")
		infoDir = filepath.Join(dataHome, "Trash", "info")
	}
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return "", err
	}
	base := filepath.Base(src)
	dst := filepath.Join(filesDir, base)
	if _, err := os.Stat(dst); err == nil {
		dst = filepath.Join(filesDir, fmt.Sprintf("%s_%d", base, time.Now().UnixNano()))
	}
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	if infoDir != "" {
		if err := os.MkdirAll(infoDir, 0o755); err == nil {
			infoPath := filepath.Join(infoDir, filepath.Base(dst)+".trashinfo")
			content := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", src, time.Now().Format("2006-01-02T15:04:05"))
			_ = os.WriteFile(infoPath, []byte(content), 0o644)
		}
	}
	return dst, nil
}

func (p *Provider) DeletePermanent(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.RemoveAll(filepath.Clean(path))
}

func detectMimeByExt(ext string) string {
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".go", ".rs", ".py", ".ts", ".tsx", ".js", ".jsx", ".c", ".h", ".cpp", ".hpp", ".java", ".rb", ".sh", ".zsh", ".bash", ".sql", ".yaml", ".yml", ".toml", ".ini", ".conf", ".env", ".txt", ".log", ".css", ".scss", ".html", ".xml":
		return "text/plain"
	case ".json":
		return "application/json"
	case ".csv":
		return "text/csv"
	case ".tsv":
		return "text/tab-separated-values"
	case ".pdf":
		return "application/pdf"
	case ".zip":
		return "application/zip"
	case ".tar":
		return "application/x-tar"
	case ".gz", ".tgz":
		return "application/gzip"
	}
	if ext != "" {
		if m := mime.TypeByExtension(ext); m != "" {
			if semi := strings.IndexByte(m, ';'); semi >= 0 {
				return strings.TrimSpace(m[:semi])
			}
			return m
		}
	}
	return "application/octet-stream"
}

func detectMimeWithSniff(path, ext string) string {
	if m := detectMimeByExt(ext); m != "application/octet-stream" {
		return m
	}
	f, err := os.Open(path)
	if err != nil {
		return "application/octet-stream"
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, err := f.Read(buf)
	if n == 0 || (err != nil && err != io.EOF) {
		return "application/octet-stream"
	}
	m := http.DetectContentType(buf[:n])
	if semi := strings.IndexByte(m, ';'); semi >= 0 {
		return strings.TrimSpace(m[:semi])
	}
	return m
}
