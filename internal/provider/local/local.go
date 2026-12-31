package local

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
		Exec:          true,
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
	if entries, ok := p.listDirFast(ctx, clean); ok {
		return entries, nil
	}
	return p.listDirGeneric(ctx, clean)
}

// listDirGeneric is the portable ListDir path used when a platform fast path
// is unavailable or declines the directory (symlinks, legacy iCloud stubs,
// unsupported filesystems, errors).
func (p *Provider) listDirGeneric(ctx context.Context, clean string) ([]provider.Entry, error) {
	// File.Readdir collects FileInfo relative to the directory handle, so on
	// Unix it avoids per-entry full-path lstat allocations and DirEntry
	// wrappers while preserving the exact metadata returned by de.Info().
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	infos, err := f.Readdir(-1)
	_ = f.Close()
	if err != nil {
		// A single entry's lstat failure aborts File.Readdir, whereas the
		// portable ReadDir loop below skips that entry and keeps the rest.
		return p.listDirGenericReadDir(ctx, clean)
	}
	return p.listDirFromInfos(ctx, clean, infos)
}

func (p *Provider) listDirFromInfos(ctx context.Context, clean string, infos []os.FileInfo) ([]provider.Entry, error) {
	md := p.iCloudMobileDocsDir()
	aggregateApps := md != "" && icloud.IsDriveRoot(md, clean)
	hasPlaceholder := false
	for _, info := range infos {
		if icloud.IsPlaceholderName(info.Name()) {
			hasPlaceholder = true
			break
		}
	}
	// Legacy placeholder dedup only needs its map in that uncommon case.
	var regularNames map[string]struct{}
	if hasPlaceholder {
		regularNames = make(map[string]struct{}, len(infos))
		for _, info := range infos {
			n := info.Name()
			if !icloud.IsPlaceholderName(n) {
				regularNames[n] = struct{}{}
			}
		}
	}

	// Path and Name share one backing string for every ordinary entry.
	paths := buildChildPathBlob(clean, len(infos), func(i int) string {
		return infos[i].Name()
	})
	entries := make([]provider.Entry, 0, len(infos))
	for i, info := range infos {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := info.Name()
		full, sharedName := paths.path(i, name)
		isDir := info.IsDir()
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
			ext := lowerExt(logicalName)
			entries = append(entries, provider.Entry{
				HostID:   provider.LocalHostID,
				Path:     full,
				Name:     logicalName,
				Ext:      ext,
				IsDir:    false,
				Size:     stubInfo.LogicalSize,
				ModTime:  info.ModTime(),
				MimeType: detectMimeByExt(ext),
				IsHidden: strings.HasPrefix(logicalName, "."),
				Extras: provider.NewEntryExtras(provider.EntryExtras{
					AddedTime:  directoryAddedTime(full),
					CloudState: provider.CloudOnly,
					CloudStub:  full,
				}),
			})
			continue
		}

		entryName := sharedName
		ext := ""
		mimeType := "inode/directory"
		cloudState := provider.CloudNone
		if !isDir {
			ext = lowerExt(entryName)
			mimeType = detectMimeByExt(ext)
			if icloud.IsDataless(full, info) {
				cloudState = provider.CloudOnly
			}
		}
		nativeTags, nativeKnown := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            entryName,
			Ext:             ext,
			IsDir:           isDir,
			Size:            info.Size(),
			Mode:            uint32(info.Mode().Perm()),
			ModTime:         info.ModTime(),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(entryName, "."),
			Symlink:         symlink,
			NativeTags:      nativeTags,
			NativeTagsKnown: nativeKnown,
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:  directoryAddedTime(full),
				CloudState: cloudState,
			}),
		})
	}
	// Entries retain only the strings they need, so the per-entry FileInfo
	// wrappers can be released before aggregation and sorting allocate.
	infos = nil

	if aggregateApps {
		entries = p.appendICloudAppContainers(clean, entries)
	}
	// Default order: directories first, then case-insensitive alphabetical.
	sortEntriesByDirAndName(entries)
	return entries, nil
}

// listDirGenericReadDir preserves the portable fallback semantics when
// File.Readdir cannot collect metadata for every entry: entries whose lstat
// fails are skipped while the remaining entries are still returned.
func (p *Provider) listDirGenericReadDir(ctx context.Context, clean string) ([]provider.Entry, error) {
	// File.ReadDir returns entries in directory order without the extra
	// lexicographic sort os.ReadDir performs; ListDir sorts them itself.
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	des, err := f.ReadDir(-1)
	_ = f.Close()
	if err != nil {
		return nil, err
	}

	md := p.iCloudMobileDocsDir()
	aggregateApps := md != "" && icloud.IsDriveRoot(md, clean)
	hasPlaceholder := false
	for _, de := range des {
		if icloud.IsPlaceholderName(de.Name()) {
			hasPlaceholder = true
			break
		}
	}
	// Legacy placeholder dedup only needs its map in that uncommon case.
	var regularNames map[string]struct{}
	if hasPlaceholder {
		regularNames = make(map[string]struct{}, len(des))
		for _, de := range des {
			n := de.Name()
			if !icloud.IsPlaceholderName(n) {
				regularNames[n] = struct{}{}
			}
		}
	}

	entries := make([]provider.Entry, 0, len(des))
	for _, de := range des {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		name := de.Name()
		full := joinChildPath(clean, name)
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
			ext := lowerExt(logicalName)
			entries = append(entries, provider.Entry{
				HostID:   provider.LocalHostID,
				Path:     full,
				Name:     logicalName,
				Ext:      ext,
				IsDir:    false,
				Size:     stubInfo.LogicalSize,
				ModTime:  info.ModTime(),
				MimeType: detectMimeByExt(ext),
				IsHidden: strings.HasPrefix(logicalName, "."),
				Extras: provider.NewEntryExtras(provider.EntryExtras{
					AddedTime:  directoryAddedTime(full),
					CloudState: provider.CloudOnly,
					CloudStub:  full,
				}),
			})
			continue
		}

		entryName := pathNameSuffix(full, name)
		ext := ""
		mimeType := "inode/directory"
		cloudState := provider.CloudNone
		if !isDir {
			ext = lowerExt(entryName)
			mimeType = detectMimeByExt(ext)
			if icloud.IsDataless(full, info) {
				cloudState = provider.CloudOnly
			}
		}
		nativeTags, nativeKnown := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            entryName,
			Ext:             ext,
			IsDir:           isDir,
			Size:            info.Size(),
			Mode:            uint32(info.Mode().Perm()),
			ModTime:         info.ModTime(),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(entryName, "."),
			Symlink:         symlink,
			NativeTags:      nativeTags,
			NativeTagsKnown: nativeKnown,
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:  directoryAddedTime(full),
				CloudState: cloudState,
			}),
		})
	}

	if aggregateApps {
		entries = p.appendICloudAppContainers(clean, entries)
	}

	// Default order: directories first, then case-insensitive alphabetical.
	sortEntriesByDirAndName(entries)

	return entries, nil
}

// appendICloudAppContainers merges sibling App container Documents directories
// into the Finder-like iCloud Drive root. The deduplication set is only
// allocated for that specific directory, keeping ordinary ListDir calls free
// of O(n) maps.
func (p *Provider) appendICloudAppContainers(clean string, entries []provider.Entry) []provider.Entry {
	md := p.iCloudMobileDocsDir()
	if md == "" || !icloud.IsDriveRoot(md, clean) {
		return entries
	}
	seen := make(map[string]struct{}, len(entries)+8)
	for i := range entries {
		seen[entries[i].Path] = struct{}{}
	}
	for _, app := range icloud.DiscoverAppContainers(md, i18n.LangEN) {
		if _, dup := seen[app.DocumentsDir]; dup {
			continue
		}
		st, err := os.Stat(app.DocumentsDir)
		if err != nil || !st.IsDir() {
			continue
		}
		entries = append(entries, provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     app.DocumentsDir,
			Name:     app.DisplayName,
			IsDir:    true,
			Size:     st.Size(),
			ModTime:  st.ModTime(),
			MimeType: "inode/directory",
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:   directoryAddedTime(app.DocumentsDir),
				CloudAppDir: true,
			}),
		})
		seen[app.DocumentsDir] = struct{}{}
	}
	return entries
}

// sortEntriesByDirAndName orders directories first, then case-insensitive
// alphabetical by name, preserving the input order for equal keys.
//
// Lowercased names are packed once into a single byte arena (ASCII names are
// folded without per-name allocations; non-ASCII names use strings.ToLower so
// Unicode semantics stay identical), and entries are reordered through an
// index permutation to avoid repeated swaps of the large Entry values.
func sortEntriesByDirAndName(entries []provider.Entry) {
	n := len(entries)
	if n < 2 {
		return
	}
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	keys := buildFoldedNameKeys(entries)
	slices.SortStableFunc(order, func(a, b int) int {
		da, db := entries[a].IsDir, entries[b].IsDir
		if da != db {
			if da {
				return -1
			}
			return 1
		}
		return keys.compare(a, b)
	})
	applyEntryOrder(entries, order)
}

// applyEntryOrder permutes entries in place so entries[i] becomes the old
// entries[order[i]]. Each position in order is marked visited by negation as
// its cycle is walked, avoiding an extra visited slice allocation.
func applyEntryOrder(entries []provider.Entry, order []int) {
	for start := range order {
		if order[start] < 0 {
			continue
		}
		first := entries[start]
		cur := start
		for {
			src := order[cur]
			order[cur] = -cur - 1
			if src == start {
				entries[cur] = first
				break
			}
			entries[cur] = entries[src]
			cur = src
		}
	}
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
			HostID:   provider.LocalHostID,
			Path:     clean,
			Name:     logicalName,
			Ext:      ext,
			IsDir:    false,
			Size:     stubInfo.LogicalSize,
			ModTime:  linfo.ModTime(),
			MimeType: detectMimeByExt(ext),
			IsHidden: strings.HasPrefix(logicalName, "."),
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				CloudState: provider.CloudOnly,
				CloudStub:  clean,
			}),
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
		MimeType:        mimeType,
		Symlink:         symlink,
		IsHidden:        strings.HasPrefix(name, "."),
		NativeTags:      nativeTags,
		NativeTagsKnown: nativeKnown,
		Extras: provider.NewEntryExtras(provider.EntryExtras{
			AddedTime:   directoryAddedTime(clean),
			CloudState:  cloudState,
			CloudAppDir: cloudAppDir,
		}),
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

func (p *Provider) MoveToTrash(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean := filepath.Clean(path)
	if p.trashFn != nil {
		trashed, err := p.trashFn(clean)
		if err == nil {
			return trashed, nil
		}
		if !errors.Is(err, provider.ErrUnsupported) {
			return "", err
		}
	}
	return fallbackTrash(clean)
}

func (p *Provider) DeletePermanent(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return deleteTreeParallel(ctx, filepath.Clean(path))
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
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".mp3":
		return "audio/mpeg"
	case ".mp4":
		return "video/mp4"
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
