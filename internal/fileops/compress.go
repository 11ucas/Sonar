package fileops

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// ArchiveFormat identifies a supported output archive format.
type ArchiveFormat string

const (
	ArchiveFormatZip    ArchiveFormat = "zip"
	ArchiveFormatTar    ArchiveFormat = "tar"
	ArchiveFormatTarGz  ArchiveFormat = "tar.gz"
	ArchiveFormatTarXz  ArchiveFormat = "tar.xz"
	ArchiveFormatTarZst ArchiveFormat = "tar.zst"
)

// ArchiveFormatInfo describes a selectable compression format in the UI.
type ArchiveFormatInfo struct {
	Format ArchiveFormat
	Ext    string
	Label  string
}

// SupportedArchiveFormats returns the ordered list of formats offered by "Compress to".
func SupportedArchiveFormats() []ArchiveFormatInfo {
	return []ArchiveFormatInfo{
		{Format: ArchiveFormatZip, Ext: ".zip", Label: "ZIP (.zip)"},
		{Format: ArchiveFormatTar, Ext: ".tar", Label: "TAR (.tar)"},
		{Format: ArchiveFormatTarGz, Ext: ".tar.gz", Label: "TAR.GZ (.tar.gz)"},
		{Format: ArchiveFormatTarXz, Ext: ".tar.xz", Label: "TAR.XZ (.tar.xz)"},
		{Format: ArchiveFormatTarZst, Ext: ".tar.zst", Label: "TAR.ZST (.tar.zst)"},
	}
}

// ArchiveFormatSpec looks up metadata for format.
func ArchiveFormatSpec(format ArchiveFormat) (ArchiveFormatInfo, bool) {
	for _, info := range SupportedArchiveFormats() {
		if info.Format == format {
			return info, true
		}
	}
	return ArchiveFormatInfo{}, false
}

// ArchiveStemForEntries chooses a clean base filename (without extension) for compressing entries.
func ArchiveStemForEntries(entries []provider.Entry, multiFallback string) string {
	if multiFallback == "" {
		multiFallback = "Archive"
	}
	if len(entries) != 1 {
		return multiFallback
	}
	name := entries[0].Name
	if name == "" {
		name = filepath.Base(entries[0].Path)
	}
	if !entries[0].IsDir {
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if stem != "" && ext != "" {
			return stem
		}
	}
	if name == "" || name == "." || name == "/" {
		return multiFallback
	}
	return name
}

// UniqueArchivePath returns a non-colliding archive path in dir for stem+ext (e.g. "docs (1).zip").
func (m *Manager) UniqueArchivePath(ctx context.Context, hostID provider.HostID, dir, stem, ext string) (string, error) {
	return m.reserveUniqueArchivePath(ctx, hostID, dir, stem, ext, false)
}

func (m *Manager) reserveUniqueArchivePath(ctx context.Context, hostID provider.HostID, dir, stem, ext string, reserve bool) (string, error) {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return "", fmt.Errorf("unknown host: %s", hostID)
	}
	if stem == "" {
		stem = "Archive"
	}
	existsOnHost := func(candidate string) bool {
		if hostID == provider.LocalHostID {
			_, err := os.Lstat(candidate)
			return err == nil
		}
		_, err := p.Stat(ctx, candidate)
		return err == nil
	}
	join := func(name string) string {
		if hostID == provider.LocalHostID {
			return filepath.Join(dir, name)
		}
		return joinRemotePath(dir, name)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.compressInFlight == nil {
		m.compressInFlight = make(map[string]bool)
	}
	inUse := func(cand string) bool {
		key := string(hostID) + "\x00" + cand
		if m.compressInFlight[key] {
			return true
		}
		return existsOnHost(cand)
	}

	chosen := ""
	cand := join(stem + ext)
	if !inUse(cand) {
		chosen = cand
	} else {
		for i := 1; i < 1000; i++ {
			c := join(fmt.Sprintf("%s (%d)%s", stem, i, ext))
			if !inUse(c) {
				chosen = c
				break
			}
		}
		if chosen == "" {
			chosen = join(fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
		}
	}
	if reserve {
		m.compressInFlight[string(hostID)+"\x00"+chosen] = true
	}
	return chosen, nil
}

func (m *Manager) releaseReservedArchivePath(hostID provider.HostID, outPath string) {
	m.mu.Lock()
	delete(m.compressInFlight, string(hostID)+"\x00"+outPath)
	m.mu.Unlock()
}

// CompressToDir resolves a unique non-colliding archive filename in destDir, packs srcPaths
// into that archive, and returns the final created archive path.
func (m *Manager) CompressToDir(ctx context.Context, hostID provider.HostID, srcPaths []string, destDir, stem string, format ArchiveFormat) (string, error) {
	spec, ok := ArchiveFormatSpec(format)
	if !ok {
		return "", fmt.Errorf("unsupported archive format: %s", format)
	}
	if destDir == "" {
		return "", errors.New("destination directory is required")
	}
	outPath, err := m.reserveUniqueArchivePath(ctx, hostID, destDir, stem, spec.Ext, true)
	if err != nil {
		return "", err
	}
	defer m.releaseReservedArchivePath(hostID, outPath)
	if err := m.Compress(ctx, hostID, srcPaths, outPath, format); err != nil {
		return "", err
	}
	return outPath, nil
}

// Compress packs srcPaths on hostID into an archive of the requested format at outPath,
// and pushes an undo entry so ⌘Z deletes the created archive.
func (m *Manager) Compress(ctx context.Context, hostID provider.HostID, srcPaths []string, outPath string, format ArchiveFormat) error {
	if len(srcPaths) == 0 {
		return errors.New("no source paths specified")
	}
	if outPath == "" {
		return errors.New("output archive path is required")
	}
	if _, ok := ArchiveFormatSpec(format); !ok {
		return fmt.Errorf("unsupported archive format: %s", format)
	}
	p, ok := m.reg.Get(hostID)
	if !ok {
		return fmt.Errorf("unknown host: %s", hostID)
	}
	if !p.Capabilities().Writable {
		return fmt.Errorf("host %s is read-only", hostID)
	}

	if hostID == provider.LocalHostID {
		if err := compressLocal(ctx, srcPaths, outPath, format); err != nil {
			return err
		}
	} else {
		if err := compressRemote(ctx, p, srcPaths, outPath, format); err != nil {
			return err
		}
	}

	m.pushUndo(undoItem{
		kind:   opCopy,
		hostID: hostID,
		dst:    outPath,
		label:  "Compress " + baseNameForPath(hostID, outPath),
	})
	return nil
}

// ArchiveSink accepts entries while building an archive.
type ArchiveSink = archiveSink

// NewArchiveSink creates an archive writer for format.
func NewArchiveSink(out io.Writer, format ArchiveFormat) (ArchiveSink, error) {
	return newArchiveSink(out, format)
}

// NewContextReader wraps r so reads stop when ctx is cancelled.
func NewContextReader(ctx context.Context, r io.Reader) io.Reader {
	return contextReader{ctx: ctx, r: r}
}

type archiveSink interface {
	AddDir(rel string, mode fs.FileMode, modTime time.Time) error
	AddFile(rel string, size int64, mode fs.FileMode, modTime time.Time, r io.Reader) error
	AddSymlink(rel, target string, mode fs.FileMode, modTime time.Time) error
	Close() error
}

func newArchiveSink(out io.Writer, format ArchiveFormat) (archiveSink, error) {
	switch format {
	case ArchiveFormatZip:
		return &zipSink{zw: zip.NewWriter(out), buf: make([]byte, 256*1024)}, nil
	case ArchiveFormatTar:
		return &tarSink{tw: tar.NewWriter(out), buf: make([]byte, 256*1024)}, nil
	case ArchiveFormatTarGz:
		gz := gzip.NewWriter(out)
		return &tarSink{tw: tar.NewWriter(gz), comp: gz, buf: make([]byte, 256*1024)}, nil
	case ArchiveFormatTarXz:
		xzw, err := xz.NewWriter(out)
		if err != nil {
			return nil, err
		}
		return &tarSink{tw: tar.NewWriter(xzw), comp: xzw, buf: make([]byte, 256*1024)}, nil
	case ArchiveFormatTarZst:
		zstw, err := zstd.NewWriter(out)
		if err != nil {
			return nil, err
		}
		return &tarSink{tw: tar.NewWriter(zstw), comp: zstw, buf: make([]byte, 256*1024)}, nil
	default:
		return nil, fmt.Errorf("unsupported archive format: %s", format)
	}
}

type zipSink struct {
	zw  *zip.Writer
	buf []byte
}

func (z *zipSink) AddDir(rel string, mode fs.FileMode, modTime time.Time) error {
	rel = strings.TrimSuffix(rel, "/") + "/"
	hdr := &zip.FileHeader{
		Name:     rel,
		Method:   zip.Store,
		Modified: modTime,
	}
	if mode == 0 {
		mode = 0o755
	}
	hdr.SetMode(mode | fs.ModeDir)
	_, err := z.zw.CreateHeader(hdr)
	return err
}

func (z *zipSink) AddFile(rel string, _ int64, mode fs.FileMode, modTime time.Time, r io.Reader) error {
	hdr := &zip.FileHeader{
		Name:     rel,
		Method:   zip.Deflate,
		Modified: modTime,
	}
	if mode == 0 {
		mode = 0o644
	}
	hdr.SetMode(mode.Perm())
	w, err := z.zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(w, r, z.buf)
	return err
}

func (z *zipSink) AddSymlink(rel, target string, mode fs.FileMode, modTime time.Time) error {
	hdr := &zip.FileHeader{
		Name:     rel,
		Method:   zip.Store,
		Modified: modTime,
	}
	if mode == 0 {
		mode = 0o777
	}
	hdr.SetMode(mode | fs.ModeSymlink)
	w, err := z.zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, target)
	return err
}

func (z *zipSink) Close() error {
	return z.zw.Close()
}

type tarSink struct {
	tw   *tar.Writer
	comp io.Closer
	buf  []byte
}

func (t *tarSink) AddDir(rel string, mode fs.FileMode, modTime time.Time) error {
	perm := int64(mode.Perm())
	if perm == 0 {
		perm = 0o755
	}
	return t.tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeDir,
		Name:     strings.TrimSuffix(rel, "/") + "/",
		Mode:     perm,
		ModTime:  modTime,
	})
}

func (t *tarSink) AddFile(rel string, size int64, mode fs.FileMode, modTime time.Time, r io.Reader) error {
	perm := int64(mode.Perm())
	if perm == 0 {
		perm = 0o644
	}
	if err := t.tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg,
		Name:     rel,
		Size:     size,
		Mode:     perm,
		ModTime:  modTime,
	}); err != nil {
		return err
	}
	_, err := io.CopyBuffer(t.tw, io.LimitReader(r, size), t.buf)
	return err
}

func (t *tarSink) AddSymlink(rel, target string, mode fs.FileMode, modTime time.Time) error {
	perm := int64(mode.Perm())
	if perm == 0 {
		perm = 0o777
	}
	return t.tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeSymlink,
		Name:     rel,
		Linkname: target,
		Mode:     perm,
		ModTime:  modTime,
	})
}

func (t *tarSink) Close() error {
	err := t.tw.Close()
	if t.comp != nil {
		if cerr := t.comp.Close(); err == nil {
			err = cerr
		}
	}
	return err
}

type rootTarget struct {
	srcPath    string
	archiveRel string
}

func buildLocalRoots(srcPaths []string, destDir string) []rootTarget {
	cleaned := make([]string, 0, len(srcPaths))
	seen := make(map[string]bool, len(srcPaths))
	for _, s := range srcPaths {
		if s == "" {
			continue
		}
		c := filepath.Clean(s)
		if !seen[c] {
			seen[c] = true
			cleaned = append(cleaned, c)
		}
	}
	// Drop any path that is a descendant of another selected path (e.g. Tree view multi-select).
	sort.Slice(cleaned, func(i, j int) bool {
		return len(cleaned[i]) < len(cleaned[j])
	})
	var roots []string
	for _, c := range cleaned {
		nested := false
		for _, parent := range roots {
			if c == parent || strings.HasPrefix(c, parent+string(filepath.Separator)) {
				nested = true
				break
			}
		}
		if !nested {
			roots = append(roots, c)
		}
	}

	absDest := filepath.Clean(destDir)
	usedTop := make(map[string]bool, len(roots))
	out := make([]rootTarget, 0, len(roots))
	for _, r := range roots {
		rel := ""
		if relCandidate, err := filepath.Rel(absDest, r); err == nil && relCandidate != "." && relCandidate != ".." && !strings.HasPrefix(relCandidate, ".."+string(filepath.Separator)) {
			rel = filepath.ToSlash(relCandidate)
		} else {
			rel = filepath.Base(r)
		}
		if usedTop[rel] {
			ext := filepath.Ext(rel)
			stem := strings.TrimSuffix(rel, ext)
			for i := 1; i < 1000; i++ {
				cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
				if !usedTop[cand] {
					rel = cand
					break
				}
			}
		}
		usedTop[rel] = true
		out = append(out, rootTarget{srcPath: r, archiveRel: rel})
	}
	return out
}

func compressLocal(ctx context.Context, srcPaths []string, outPath string, format ArchiveFormat) error {
	destDir := filepath.Dir(outPath)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	tmpFile, err := os.CreateTemp(destDir, ".sonar-compress-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmpFile.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	sink, err := newArchiveSink(tmpFile, format)
	if err != nil {
		return err
	}

	absOut := filepath.Clean(outPath)
	absTmp := filepath.Clean(tmpPath)
	roots := buildLocalRoots(srcPaths, destDir)

	for _, root := range roots {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := os.Lstat(root.srcPath)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			if err := writeLocalEntry(ctx, sink, root.srcPath, root.archiveRel, info); err != nil {
				return err
			}
			continue
		}
		err = filepath.WalkDir(root.srcPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			cleanP := filepath.Clean(p)
			if cleanP == absOut || cleanP == absTmp || strings.HasPrefix(d.Name(), ".sonar-compress-") {
				return nil
			}
			subRel, err := filepath.Rel(root.srcPath, p)
			if err != nil {
				return err
			}
			archiveRel := root.archiveRel
			if subRel != "." {
				archiveRel = path.Join(root.archiveRel, filepath.ToSlash(subRel))
			}
			entryInfo, err := os.Lstat(p)
			if err != nil {
				return err
			}
			return writeLocalEntry(ctx, sink, p, archiveRel, entryInfo)
		})
		if err != nil {
			return err
		}
	}

	if err := sink.Close(); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func writeLocalEntry(ctx context.Context, sink archiveSink, srcPath, archiveRel string, info os.FileInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		target, err := os.Readlink(srcPath)
		if err != nil {
			return err
		}
		return sink.AddSymlink(archiveRel, target, mode, info.ModTime())
	}
	if info.IsDir() {
		return sink.AddDir(archiveRel, mode, info.ModTime())
	}
	if !mode.IsRegular() {
		return nil
	}
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return sink.AddFile(archiveRel, info.Size(), mode, info.ModTime(), contextReader{ctx: ctx, r: f})
}

func compressRemote(ctx context.Context, p provider.FileProvider, srcPaths []string, outPath string, format ArchiveFormat) error {
	tmpFile, err := os.CreateTemp("", "sonar-compress-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	sink, err := newArchiveSink(tmpFile, format)
	if err != nil {
		return err
	}

	roots := buildRemoteRoots(srcPaths, dirNameForRemote(outPath))
	for _, root := range roots {
		if err := walkRemoteCompress(ctx, p, sink, root.srcPath, root.archiveRel, outPath); err != nil {
			return err
		}
	}
	if err := sink.Close(); err != nil {
		return err
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return p.WriteFile(ctx, outPath, tmpFile, time.Time{})
}

func walkRemoteCompress(ctx context.Context, p provider.FileProvider, sink archiveSink, srcPath, archiveRel, outPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if srcPath == outPath {
		return nil
	}
	ent, err := p.Stat(ctx, srcPath)
	if err != nil {
		return err
	}
	modTime := ent.ModTime
	if modTime.IsZero() {
		modTime = time.Now()
	}
	if ent.Symlink != "" {
		return sink.AddSymlink(archiveRel, ent.Symlink, fs.FileMode(ent.Mode), modTime)
	}
	if !ent.IsDir {
		rc, size, err := p.OpenRead(ctx, srcPath, provider.ReadRange{})
		if err != nil {
			return err
		}
		defer rc.Close()
		if size <= 0 {
			size = ent.Size
		}
		if size < 0 {
			size = 0
		}
		return sink.AddFile(archiveRel, size, fs.FileMode(ent.Mode), modTime, contextReader{ctx: ctx, r: rc})
	}
	if err := sink.AddDir(archiveRel, fs.FileMode(ent.Mode), modTime); err != nil {
		return err
	}
	children, err := p.ListDir(ctx, srcPath)
	if err != nil {
		return err
	}
	for _, ch := range children {
		if ch.Name == "." || ch.Name == ".." {
			continue
		}
		childRel := path.Join(archiveRel, ch.Name)
		if err := walkRemoteCompress(ctx, p, sink, ch.Path, childRel, outPath); err != nil {
			return err
		}
	}
	return nil
}

func buildRemoteRoots(srcPaths []string, destDir string) []rootTarget {
	seen := make(map[string]bool, len(srcPaths))
	cleaned := make([]string, 0, len(srcPaths))
	for _, s := range srcPaths {
		if s == "" {
			continue
		}
		if !seen[s] {
			seen[s] = true
			cleaned = append(cleaned, s)
		}
	}
	sort.Slice(cleaned, func(i, j int) bool {
		return len(cleaned[i]) < len(cleaned[j])
	})
	var roots []string
	for _, c := range cleaned {
		nested := false
		for _, parent := range roots {
			normP := strings.ReplaceAll(parent, "\\", "/")
			normC := strings.ReplaceAll(c, "\\", "/")
			if normC == normP || strings.HasPrefix(normC, strings.TrimSuffix(normP, "/")+"/") {
				nested = true
				break
			}
		}
		if !nested {
			roots = append(roots, c)
		}
	}
	normDest := strings.TrimSuffix(strings.ReplaceAll(destDir, "\\", "/"), "/")
	usedTop := make(map[string]bool, len(roots))
	out := make([]rootTarget, 0, len(roots))
	for _, r := range roots {
		normR := strings.ReplaceAll(r, "\\", "/")
		rel := path.Base(normR)
		if normDest != "" && strings.HasPrefix(normR, normDest+"/") {
			rel = strings.TrimPrefix(normR, normDest+"/")
		}
		if usedTop[rel] {
			ext := path.Ext(rel)
			stem := strings.TrimSuffix(rel, ext)
			for i := 1; i < 1000; i++ {
				cand := fmt.Sprintf("%s (%d)%s", stem, i, ext)
				if !usedTop[cand] {
					rel = cand
					break
				}
			}
		}
		usedTop[rel] = true
		out = append(out, rootTarget{srcPath: r, archiveRel: rel})
	}
	return out
}

func joinRemotePath(dir, name string) string {
	if strings.Contains(dir, "\\") && !strings.Contains(dir, "/") {
		return strings.TrimRight(dir, "\\") + "\\" + name
	}
	return path.Join(dir, name)
}

func dirNameForRemote(p string) string {
	if strings.Contains(p, "\\") && !strings.Contains(p, "/") {
		idx := strings.LastIndex(p, "\\")
		if idx <= 0 {
			return p
		}
		return p[:idx]
	}
	return path.Dir(p)
}

func baseNameForPath(hostID provider.HostID, p string) string {
	if hostID == provider.LocalHostID {
		return filepath.Base(p)
	}
	norm := strings.ReplaceAll(p, "\\", "/")
	return path.Base(norm)
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (c contextReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
