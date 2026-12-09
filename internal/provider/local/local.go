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
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/dirsize"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

// TrashFunc optionally delegates trashing to the desktop shell (e.g. mygo.Shell.TrashItemResult).
type TrashFunc func(path string) (string, error)

// Provider implements provider.FileProvider for the local OS filesystem.
type Provider struct {
	displayName      string
	trashFn          TrashFunc
	mu               sync.RWMutex
	icloudMobileDocs string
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

// SetICloudMobileDocs configures the Mobile Documents directory used for Finder-like
// iCloud Drive root App container aggregation. Pass "" to disable aggregation.
func (p *Provider) SetICloudMobileDocs(dir string) {
	p.mu.Lock()
	if strings.TrimSpace(dir) == "" {
		p.icloudMobileDocs = ""
	} else {
		p.icloudMobileDocs = filepath.Clean(dir)
	}
	p.mu.Unlock()
}

func (p *Provider) iCloudMobileDocsDir() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.icloudMobileDocs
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
		Readable:      true,
		Writable:      true,
		Indexed:       false,
		Watchable:     true,
		NativeTags:    nativeTagsSupported(),
		SafeMutations: runtime.GOOS == "darwin" || runtime.GOOS == "linux",
	}
}

// DirectorySize computes a recursive local directory size with the shared
// dirsize safety limits and metadata-only iCloud handling.
func (p *Provider) DirectorySize(ctx context.Context, path string, budget provider.DirectorySizeBudget) (provider.DirectorySizeResult, error) {
	result := dirsize.Scan(ctx, path, dirsize.Budget{
		MaxEntries:  budget.MaxEntries,
		MaxDuration: budget.MaxDuration,
	})
	return provider.DirectorySizeResult{
		Bytes:    result.Bytes,
		Complete: result.Complete,
		Sizes:    result.Sizes,
	}, nil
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

	regularNames := make(map[string]struct{}, len(des))
	for _, de := range des {
		n := de.Name()
		if !icloud.IsPlaceholderName(n) {
			regularNames[n] = struct{}{}
		}
	}

	entries := make([]provider.Entry, 0, len(des))
	seenPaths := make(map[string]struct{}, len(des))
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

		// Legacy macOS CloudDocs `.name.icloud` stub file.
		if !isDir && icloud.IsPlaceholderName(name) {
			stubInfo, _ := icloud.ParsePlaceholderPath(full)
			logicalName := stubInfo.LogicalName
			if logicalName == "" {
				logicalName = icloud.FallbackLogicalName(name)
			}
			// If the materialized sibling already exists in the same directory, skip the stale stub.
			if _, exists := regularNames[logicalName]; exists {
				continue
			}
			ext := strings.ToLower(filepath.Ext(logicalName))
			entries = append(entries, provider.Entry{
				HostID:     provider.LocalHostID,
				Path:       full,
				Name:       logicalName,
				Ext:        ext,
				IsDir:      false,
				Size:       stubInfo.LogicalSize,
				ModTime:    info.ModTime(),
				AddedTime:  directoryAddedTime(full),
				MimeType:   detectMimeByExt(ext),
				IsHidden:   strings.HasPrefix(logicalName, "."),
				CloudState: provider.CloudOnly,
				CloudStub:  full,
			})
			seenPaths[full] = struct{}{}
			continue
		}

		ext := ""
		mimeType := "inode/directory"
		cloudState := provider.CloudNone
		if !isDir {
			ext = strings.ToLower(filepath.Ext(name))
			mimeType = detectMimeByExt(ext)
			if icloud.IsDataless(full, info) {
				cloudState = provider.CloudOnly
			}
		}
		nativeTags, nativeKnown := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            name,
			Ext:             ext,
			IsDir:           isDir,
			Size:            info.Size(),
			Mode:            uint32(info.Mode().Perm()),
			ModTime:         info.ModTime(),
			AddedTime:       directoryAddedTime(full),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(name, "."),
			Symlink:         symlink,
			CloudState:      cloudState,
			NativeTags:      nativeTags,
			NativeTagsKnown: nativeKnown,
		})
		seenPaths[full] = struct{}{}
	}

	// Finder-like iCloud Drive root aggregation: merge sibling App container Documents directories.
	if md := p.iCloudMobileDocsDir(); md != "" && icloud.IsDriveRoot(md, clean) {
		for _, app := range icloud.DiscoverAppContainers(md, i18n.LangEN) {
			if _, dup := seenPaths[app.DocumentsDir]; dup {
				continue
			}
			st, err := os.Stat(app.DocumentsDir)
			if err != nil || !st.IsDir() {
				continue
			}
			entries = append(entries, provider.Entry{
				HostID:      provider.LocalHostID,
				Path:        app.DocumentsDir,
				Name:        app.DisplayName,
				IsDir:       true,
				Size:        st.Size(),
				ModTime:     st.ModTime(),
				AddedTime:   directoryAddedTime(app.DocumentsDir),
				MimeType:    "inode/directory",
				CloudAppDir: true,
			})
			seenPaths[app.DocumentsDir] = struct{}{}
		}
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
	linfo, err := os.Lstat(clean)
	if err != nil {
		return provider.Entry{}, err
	}
	name := filepath.Base(clean)

	// Legacy `.xxx.icloud` placeholder stub: parse plist metadata without sniffing content.
	if !linfo.IsDir() && icloud.IsPlaceholderName(name) {
		stubInfo, _ := icloud.ParsePlaceholderPath(clean)
		logicalName := stubInfo.LogicalName
		if logicalName == "" {
			logicalName = icloud.FallbackLogicalName(name)
		}
		ext := strings.ToLower(filepath.Ext(logicalName))
		return provider.Entry{
			HostID:     provider.LocalHostID,
			Path:       clean,
			Name:       logicalName,
			Ext:        ext,
			IsDir:      false,
			Size:       stubInfo.LogicalSize,
			ModTime:    linfo.ModTime(),
			MimeType:   detectMimeByExt(ext),
			IsHidden:   strings.HasPrefix(logicalName, "."),
			CloudState: provider.CloudOnly,
			CloudStub:  clean,
		}, nil
	}

	info := linfo
	var symlink string
	if linfo.Mode()&os.ModeSymlink != 0 {
		symlink, _ = os.Readlink(clean)
		if st, err := os.Stat(clean); err == nil {
			info = st
		}
	}

	ext := ""
	mimeType := "inode/directory"
	cloudState := provider.CloudNone
	cloudAppDir := false
	if !info.IsDir() {
		ext = strings.ToLower(filepath.Ext(name))
		if icloud.IsDataless(clean, info) {
			cloudState = provider.CloudOnly
			// Never call detectMimeWithSniff on a dataless file: opening/reading would trigger iCloud download!
			mimeType = detectMimeByExt(ext)
		} else if info.Mode().IsRegular() {
			mimeType = detectMimeWithSniff(clean, ext)
		}
	} else if md := p.iCloudMobileDocsDir(); md != "" {
		if app, ok := icloud.MatchAppContainerRoot(md, clean, i18n.LangEN); ok {
			name = app.DisplayName
			cloudAppDir = true
		}
	}
	nativeTags, nativeKnown := readNativeTagsBestEffort(clean)
	return provider.Entry{
		HostID:          provider.LocalHostID,
		Path:            clean,
		Name:            name,
		Ext:             ext,
		IsDir:           info.IsDir(),
		Size:            info.Size(),
		Mode:            uint32(info.Mode().Perm()),
		ModTime:         info.ModTime(),
		AddedTime:       directoryAddedTime(clean),
		MimeType:        mimeType,
		Symlink:         symlink,
		IsHidden:        strings.HasPrefix(name, "."),
		CloudState:      cloudState,
		CloudAppDir:     cloudAppDir,
		NativeTags:      nativeTags,
		NativeTagsKnown: nativeKnown,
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
	meta, err := captureNativeMetadata(clean)
	if err != nil {
		return err
	}
	if !expectedModTime.IsZero() {
		info, statErr := os.Stat(clean)
		if statErr == nil && !info.ModTime().Truncate(time.Millisecond).Equal(expectedModTime.Truncate(time.Millisecond)) {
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
	return restoreNativeMetadata(clean, meta)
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
	if err := out.Close(); err != nil {
		return err
	}
	return copyNativeMetadata(src, dst)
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
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			return copyNativeMetadata(path, target)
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
