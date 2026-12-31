package preview

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bodgit/sevenzip"
	"github.com/creatorKoo/zipcrypt"
	"github.com/klauspost/compress/zstd"
	"github.com/nwaples/rardecode/v2"
	"github.com/ulikunitz/xz"
)

// ArchiveEntry describes a single entry inside an archive.
type ArchiveEntry struct {
	Path           string `json:"path"`
	IsDir          bool   `json:"isDir"`
	Size           int64  `json:"size"`
	CompressedSize int64  `json:"compressedSize"`
	ModTimeUnix    int64  `json:"modTimeUnix,omitempty"`
	Encrypted      bool   `json:"encrypted,omitempty"`
}

// ArchiveListResult summarizes an archive listing.
type ArchiveListResult struct {
	Format          string         `json:"format"`
	Entries         []ArchiveEntry `json:"entries"`
	TotalFiles      int            `json:"totalFiles"`
	TotalDirs       int            `json:"totalDirs"`
	TotalSize       int64          `json:"totalSize"`
	ArchiveFileSize int64          `json:"archiveFileSize"`
	Truncated       bool           `json:"truncated"`
	Encrypted       bool           `json:"encrypted,omitempty"`
}

// ArchiveInnerPreview holds decoded content & type hint for an archive member.
type ArchiveInnerPreview struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"` // "code" | "markdown" | "csv" | "image" | "binary" | "encrypted"
	Ext       string `json:"ext"`
	MimeType  string `json:"mimeType"`
	Encoding  string `json:"encoding"`
	Text      string `json:"text,omitempty"`
	Truncated bool   `json:"truncated"`
	Size      int64  `json:"size"`
}

// ArchiveExtractResult summarizes an extraction operation.
type ArchiveExtractResult struct {
	DestDir        string `json:"destDir"`
	ExtractedFiles int    `json:"extractedFiles"`
	TotalBytes     int64  `json:"totalBytes"`
}

const (
	maxArchiveEntries    = 10000
	maxInnerReadBytes    = 512 * 1024
	maxInnerRawBytes     = 8 * 1024 * 1024
	maxExtractTotalBytes = 2 * 1024 * 1024 * 1024 // 2 GB zip-bomb guard
	maxExtractFileCount  = 50000
)

// ErrArchiveEncrypted signals that the archive (or entry) is password-protected.
var ErrArchiveEncrypted = errors.New("archive is password-protected (encrypted)")

var errArchivePasswordInvalid = errors.New("incorrect password or damaged archive")

// IsArchivePasswordInvalid reports whether err indicates an invalid archive password.
func IsArchivePasswordInvalid(err error) bool {
	return errors.Is(err, errArchivePasswordInvalid)
}

// IsArchiveName reports whether a filename or path has a supported archive extension.
func IsArchiveName(name string) bool {
	return detectArchiveFormat(name) != ""
}

type archiveFormat string

const (
	fmtZip    archiveFormat = "zip"
	fmtTar    archiveFormat = "tar"
	fmtTarGz  archiveFormat = "tar.gz"
	fmtGz     archiveFormat = "gz"
	fmtTarBz2 archiveFormat = "tar.bz2"
	fmtBz2    archiveFormat = "bz2"
	fmtTarXz  archiveFormat = "tar.xz"
	fmtXz     archiveFormat = "xz"
	fmtTarZst archiveFormat = "tar.zst"
	fmtZst    archiveFormat = "zst"
	fmt7z     archiveFormat = "7z"
	fmtRar    archiveFormat = "rar"
)

func detectArchiveFormat(name string) archiveFormat {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return fmtZip
	case strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz"):
		return fmtTarGz
	case strings.HasSuffix(lower, ".tar.bz2") || strings.HasSuffix(lower, ".tbz2") || strings.HasSuffix(lower, ".tbz"):
		return fmtTarBz2
	case strings.HasSuffix(lower, ".tar.xz") || strings.HasSuffix(lower, ".txz"):
		return fmtTarXz
	case strings.HasSuffix(lower, ".tar.zst") || strings.HasSuffix(lower, ".tzst"):
		return fmtTarZst
	case strings.HasSuffix(lower, ".tar"):
		return fmtTar
	case strings.HasSuffix(lower, ".gz"):
		return fmtGz
	case strings.HasSuffix(lower, ".bz2"):
		return fmtBz2
	case strings.HasSuffix(lower, ".xz"):
		return fmtXz
	case strings.HasSuffix(lower, ".zst"):
		return fmtZst
	case strings.HasSuffix(lower, ".7z"):
		return fmt7z
	case strings.HasSuffix(lower, ".rar"):
		return fmtRar
	default:
		return ""
	}
}

func singleStreamInnerName(filePath, origName string) string {
	base := origName
	if base == "" {
		base = filepath.Base(filePath)
	}
	lower := strings.ToLower(base)
	for _, suf := range []string{".gz", ".bz2", ".xz", ".zst"} {
		if strings.HasSuffix(lower, suf) && len(base) > len(suf) {
			return base[:len(base)-len(suf)]
		}
	}
	return base + ".out"
}

// ListArchive lists entries inside any supported archive format (kept backwards-compatible for existing callers).
func ListArchive(filePath string) ([]ArchiveEntry, error) {
	res, err := InspectArchive(filePath, filepath.Base(filePath))
	if err != nil {
		return nil, err
	}
	return res.Entries, nil
}

// InspectArchive returns full metadata and entry list for a local archive file.
func InspectArchive(filePath, origName string) (ArchiveListResult, error) {
	if origName == "" {
		origName = filepath.Base(filePath)
	}
	afmt := detectArchiveFormat(origName)
	if afmt == "" {
		afmt = detectArchiveFormat(filePath)
	}
	if afmt == "" {
		return ArchiveListResult{}, errors.New("unsupported archive format")
	}

	var fileSize int64
	if st, err := os.Stat(filePath); err == nil {
		fileSize = st.Size()
	}

	var entries []ArchiveEntry
	var truncated bool
	var encrypted bool
	var err error

	switch afmt {
	case fmtZip:
		entries, truncated, encrypted, err = listZip(filePath)
	case fmtTar:
		entries, truncated, err = listTarStream(filePath, "")
	case fmtTarGz:
		entries, truncated, err = listTarStream(filePath, "gz")
	case fmtTarBz2:
		entries, truncated, err = listTarStream(filePath, "bz2")
	case fmtTarXz:
		entries, truncated, err = listTarStream(filePath, "xz")
	case fmtTarZst:
		entries, truncated, err = listTarStream(filePath, "zst")
	case fmtGz, fmtBz2, fmtXz, fmtZst:
		inner := singleStreamInnerName(filePath, origName)
		entries = []ArchiveEntry{{
			Path:           inner,
			IsDir:          false,
			Size:           fileSize,
			CompressedSize: fileSize,
		}}
	case fmt7z:
		entries, truncated, encrypted, err = list7z(filePath)
	case fmtRar:
		entries, truncated, encrypted, err = listRar(filePath)
	}
	if err != nil {
		if errors.Is(err, ErrArchiveEncrypted) {
			return ArchiveListResult{
				Format:          string(afmt),
				Entries:         []ArchiveEntry{},
				ArchiveFileSize: fileSize,
				Encrypted:       true,
			}, nil
		}
		return ArchiveListResult{}, err
	}

	res := ArchiveListResult{
		Format:          string(afmt),
		Entries:         entries,
		ArchiveFileSize: fileSize,
		Truncated:       truncated,
		Encrypted:       encrypted,
	}
	for _, e := range entries {
		if e.IsDir {
			res.TotalDirs++
		} else {
			res.TotalFiles++
			res.TotalSize += e.Size
		}
	}
	return res, nil
}

// ReadArchiveEntry reads up to maxInnerReadBytes of a single file inside an archive.
func ReadArchiveEntry(filePath, innerPath string) ([]byte, bool, error) {
	return ReadArchiveEntryWithLimit(filePath, filepath.Base(filePath), innerPath, maxInnerReadBytes)
}

// ReadArchiveEntryWithLimit reads up to maxBytes of a single file inside any supported archive.
func ReadArchiveEntryWithLimit(filePath, origName, innerPath string, maxBytes int64) ([]byte, bool, error) {
	if origName == "" {
		origName = filepath.Base(filePath)
	}
	if maxBytes <= 0 {
		maxBytes = maxInnerReadBytes
	}
	afmt := detectArchiveFormat(origName)
	if afmt == "" {
		afmt = detectArchiveFormat(filePath)
	}
	switch afmt {
	case fmtZip:
		return readZipEntry(filePath, innerPath, maxBytes)
	case fmtTar:
		return readTarEntryStream(filePath, innerPath, "", maxBytes)
	case fmtTarGz:
		return readTarEntryStream(filePath, innerPath, "gz", maxBytes)
	case fmtTarBz2:
		return readTarEntryStream(filePath, innerPath, "bz2", maxBytes)
	case fmtTarXz:
		return readTarEntryStream(filePath, innerPath, "xz", maxBytes)
	case fmtTarZst:
		return readTarEntryStream(filePath, innerPath, "zst", maxBytes)
	case fmtGz:
		return readSingleCompressed(filePath, "gz", maxBytes)
	case fmtBz2:
		return readSingleCompressed(filePath, "bz2", maxBytes)
	case fmtXz:
		return readSingleCompressed(filePath, "xz", maxBytes)
	case fmtZst:
		return readSingleCompressed(filePath, "zst", maxBytes)
	case fmt7z:
		return read7zEntry(filePath, innerPath, maxBytes)
	case fmtRar:
		return readRarEntry(filePath, innerPath, maxBytes)
	default:
		return nil, false, errors.New("unsupported archive format")
	}
}

// PreviewArchiveEntry classifies and decodes an inner archive file for rich preview.
func PreviewArchiveEntry(filePath, origName, innerPath string) (ArchiveInnerPreview, error) {
	ext := strings.ToLower(filepath.Ext(innerPath))
	ct := mime.TypeByExtension(ext)
	if isArchiveImageExt(ext) {
		return ArchiveInnerPreview{
			Path:     innerPath,
			Kind:     "image",
			Ext:      ext,
			MimeType: ct,
		}, nil
	}

	data, truncated, err := ReadArchiveEntryWithLimit(filePath, origName, innerPath, maxInnerReadBytes)
	if err != nil {
		if errors.Is(err, ErrArchiveEncrypted) {
			return ArchiveInnerPreview{
				Path: innerPath,
				Kind: "encrypted",
				Ext:  ext,
			}, nil
		}
		return ArchiveInnerPreview{}, err
	}

	dec := DecodeTextBytes(data, truncated)
	kind := "code"
	if dec.IsBinary {
		kind = "binary"
	} else if ext == ".md" || ext == ".markdown" || ext == ".mdx" {
		kind = "markdown"
	} else if ext == ".csv" || ext == ".tsv" {
		kind = "csv"
	}

	return ArchiveInnerPreview{
		Path:      innerPath,
		Kind:      kind,
		Ext:       ext,
		MimeType:  ct,
		Encoding:  dec.Encoding,
		Text:      dec.Text,
		Truncated: truncated,
		Size:      int64(len(data)),
	}, nil
}

func isArchiveImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
}

// ExtractArchive extracts either a single inner entry (if innerPath != "") or the entire archive into destDir.
// All destination paths are strictly validated against Zip-Slip path traversal.
func ExtractArchive(filePath, origName, innerPath, destDir string) (ArchiveExtractResult, error) {
	if destDir == "" {
		return ArchiveExtractResult{}, errors.New("destination directory is required")
	}
	return extractArchive(filePath, origName, innerPath, destDir, nil)
}

// ExtractArchiveWithPassword extracts an archive (or a single inner entry) using an optional password.
// For password-capable formats (zip/7z/rar), extraction is staged in a temporary directory next to
// destDir first so password failures leave destDir untouched and publishing can use rename.
func ExtractArchiveWithPassword(filePath, origName, innerPath, destDir string, password *string) (ArchiveExtractResult, error) {
	if destDir == "" {
		return ArchiveExtractResult{}, errors.New("destination directory is required")
	}
	if origName == "" {
		origName = filepath.Base(filePath)
	}
	switch extractionFormat(filePath, origName) {
	case fmtZip, fmt7z, fmtRar:
		stage, err := newArchiveExtractionStage(destDir)
		if err != nil {
			return ArchiveExtractResult{}, err
		}
		defer stage.cleanup()
		res, err := extractArchive(filePath, origName, innerPath, stage.dir, password)
		if err != nil {
			return ArchiveExtractResult{}, err
		}
		res.DestDir, err = publishArchive(stage.dir, destDir)
		if err != nil {
			return ArchiveExtractResult{}, err
		}
		return res, nil
	default:
		return extractArchive(filePath, origName, innerPath, destDir, password)
	}
}

type archiveExtractionStage struct {
	dir         string
	createdDirs []string
}

// newArchiveExtractionStage creates a staging directory. When destDir is known,
// the stage is placed next to it on the same filesystem so publishArchive can
// publish with a rename instead of copying every extracted file.
func newArchiveExtractionStage(destDir string) (*archiveExtractionStage, error) {
	if destDir == "" {
		dir, err := os.MkdirTemp("", "sonar-extract-")
		if err != nil {
			return nil, err
		}
		return &archiveExtractionStage{dir: dir}, nil
	}
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(absDest)
	createdDirs, err := ensureStageParent(parent)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(parent, ".sonar-extract-")
	if err != nil {
		removeEmptyDirs(createdDirs)
		return nil, err
	}
	return &archiveExtractionStage{dir: dir, createdDirs: createdDirs}, nil
}

// ensureStageParent creates the staging parent if needed and returns the
// directories it created so cleanup can remove them if extraction fails.
func ensureStageParent(dir string) ([]string, error) {
	var missing []string
	for current := dir; ; current = filepath.Dir(current) {
		info, err := os.Stat(current)
		if err == nil {
			if !info.IsDir() {
				return nil, fmt.Errorf("destination parent is not a directory: %s", current)
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		missing = append(missing, current)
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		removeEmptyDirs(missing)
		return nil, err
	}
	return missing, nil
}

func removeEmptyDirs(dirs []string) {
	for _, dir := range dirs {
		_ = os.Remove(dir)
	}
}

func (s *archiveExtractionStage) cleanup() {
	if s == nil || s.dir == "" {
		return
	}
	_ = os.RemoveAll(s.dir)
	removeEmptyDirs(s.createdDirs)
}

func extractionFormat(filePath, origName string) archiveFormat {
	if format := detectArchiveFormat(origName); format != "" {
		return format
	}
	return detectArchiveFormat(filePath)
}

func extractArchive(filePath, origName, innerPath, destDir string, password *string) (ArchiveExtractResult, error) {
	if origName == "" {
		origName = filepath.Base(filePath)
	}
	afmt := extractionFormat(filePath, origName)
	if afmt == "" {
		return ArchiveExtractResult{}, errors.New("unsupported archive format")
	}

	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return ArchiveExtractResult{}, err
	}
	if err := os.MkdirAll(absDest, 0o755); err != nil {
		return ArchiveExtractResult{}, err
	}

	cleanInner := normalizeArchivePath(innerPath)
	res := ArchiveExtractResult{DestDir: absDest}
	createdDirs := map[string]struct{}{absDest: {}}
	ensureDir := func(dir string) error {
		if _, ok := createdDirs[dir]; ok {
			return nil
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		createdDirs[dir] = struct{}{}
		return nil
	}
	var copyBuf []byte

	writeOne := func(entryPath string, isDir bool, r io.Reader, verify func(int64, error) error) error {
		norm := normalizeArchivePath(entryPath)
		if norm == "" {
			return nil
		}
		var target string
		if cleanInner != "" {
			if norm != cleanInner {
				return nil
			}
			// Single-file extraction lands directly in destDir using its base name.
			if _, err := safeExtractTarget(absDest, norm); err != nil {
				return err
			}
			target, err = safeExtractTarget(absDest, filepath.Base(norm))
		} else {
			target, err = safeExtractTarget(absDest, norm)
		}
		if err != nil {
			return err
		}
		if isDir {
			return ensureDir(target)
		}
		if res.ExtractedFiles >= maxExtractFileCount {
			return fmt.Errorf("extraction aborted: exceeded %d file limit", maxExtractFileCount)
		}
		if err := ensureDir(filepath.Dir(target)); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		rem := maxExtractTotalBytes - res.TotalBytes
		if rem <= 0 {
			out.Close()
			return errors.New("extraction aborted: exceeded safety size limit")
		}
		if copyBuf == nil {
			copyBuf = make([]byte, 256*1024)
		}
		n, copyErr := io.CopyBuffer(archiveWriterOnly{out}, io.LimitReader(r, rem+1), copyBuf)
		closeErr := out.Close()
		if verify != nil && n <= rem {
			copyErr = verify(n, copyErr)
		}
		if copyErr != nil {
			_ = os.Remove(target)
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if n > rem {
			_ = os.Remove(target)
			return errors.New("extraction aborted: exceeded safety size limit")
		}
		res.ExtractedFiles++
		res.TotalBytes += n
		return nil
	}

	switch afmt {
	case fmtZip:
		archive, err := openZipParallelArchive(filePath)
		if err != nil {
			return res, err
		}
		defer archive.close()
		if cleanInner == "" && password == nil {
			if fileCount, totalBytes, handled, perr := tryExtractZipParallel(archive, absDest, defaultArchiveExtractLimits); handled {
				res.ExtractedFiles = fileCount
				res.TotalBytes = totalBytes
				if perr != nil {
					return res, perr
				}
				return res, nil
			}
		}
		zr := archive.reader
		for _, f := range zr.File {
			if cleanInner != "" && normalizeArchivePath(f.Name) != cleanInner {
				continue
			}
			if f.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if f.FileInfo().IsDir() {
				if err := writeOne(f.Name, true, nil, nil); err != nil {
					return res, err
				}
				continue
			}
			var rc io.ReadCloser
			var verify func(int64, error) error
			if f.Flags&1 == 0 {
				rc, err = f.Open()
			} else {
				if password == nil {
					return res, ErrArchiveEncrypted
				}
				rc, err = zipcrypt.Open(f, *password)
				if errors.Is(err, zipcrypt.ErrPassword) {
					return res, errArchivePasswordInvalid
				}
				verify = func(size int64, err error) error {
					if err != nil {
						return archivePasswordError(password, err)
					}
					if uint64(size) != f.UncompressedSize64 {
						return errArchivePasswordInvalid
					}
					if f.Method == zipWinZipAES {
						return verifyZipAES(f, *password)
					}
					return nil
				}
			}
			if err != nil {
				return res, err
			}
			werr := writeOne(f.Name, false, rc, verify)
			rc.Close()
			if werr != nil {
				return res, werr
			}
		}

	case fmtTar, fmtTarGz, fmtTarBz2, fmtTarXz, fmtTarZst:
		comp := ""
		switch afmt {
		case fmtTarGz:
			comp = "gz"
		case fmtTarBz2:
			comp = "bz2"
		case fmtTarXz:
			comp = "xz"
		case fmtTarZst:
			comp = "zst"
		}
		rd, closer, err := openDecompressed(filePath, comp)
		if err != nil {
			return res, err
		}
		defer closer()
		tr := tar.NewReader(rd)
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return res, err
			}
			if hdr.Typeflag == tar.TypeSymlink || hdr.Typeflag == tar.TypeLink {
				continue
			}
			if err := writeOne(hdr.Name, hdr.Typeflag == tar.TypeDir, tr, nil); err != nil {
				return res, err
			}
		}

	case fmtGz, fmtBz2, fmtXz, fmtZst:
		rd, closer, err := openDecompressed(filePath, string(afmt))
		if err != nil {
			return res, err
		}
		defer closer()
		inner := singleStreamInnerName(filePath, origName)
		if err := writeOne(inner, false, rd, nil); err != nil {
			return res, err
		}

	case fmt7z:
		var pass string
		if password != nil {
			pass = *password
		}
		zr, err := sevenzip.OpenReaderWithPassword(filePath, pass)
		if err != nil {
			return res, sevenZipPasswordError(password, err)
		}
		defer zr.Close()
		for _, f := range zr.File {
			if cleanInner != "" && normalizeArchivePath(f.Name) != cleanInner {
				continue
			}
			fi := f.FileInfo()
			if fi.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if fi.IsDir() {
				if err := writeOne(f.Name, true, nil, nil); err != nil {
					return res, err
				}
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return res, sevenZipPasswordError(password, err)
			}
			checksum := crc32.NewIEEE()
			werr := writeOne(f.Name, false, io.TeeReader(rc, checksum), func(size int64, err error) error {
				if err != nil {
					return sevenZipPasswordError(password, err)
				}
				// The reader does not expose whether a checksum was defined.
				if uint64(size) != f.UncompressedSize || (f.CRC32 != 0 && checksum.Sum32() != f.CRC32) {
					return archivePasswordError(password, errArchivePasswordInvalid)
				}
				return nil
			})
			closeErr := rc.Close()
			if werr != nil {
				return res, werr
			}
			if closeErr != nil {
				return res, sevenZipPasswordError(password, closeErr)
			}
		}

	case fmtRar:
		var opts []rardecode.Option
		if password != nil {
			opts = append(opts, rardecode.Password(*password))
		}
		rr, err := rardecode.OpenReader(filePath, opts...)
		if err != nil {
			return res, rarPasswordError(password, err)
		}
		defer rr.Close()
		for {
			hdr, err := rr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return res, rarPasswordError(password, err)
			}
			if hdr.LinkType != 0 || (cleanInner != "" && normalizeArchivePath(hdr.Name) != cleanInner) {
				continue
			}
			if hdr.Encrypted && password == nil {
				return res, ErrArchiveEncrypted
			}
			var verify func(int64, error) error
			if hdr.Encrypted {
				verify = func(_ int64, err error) error {
					return archivePasswordError(password, err)
				}
			}
			if err := writeOne(hdr.Name, hdr.IsDir, rr, verify); err != nil {
				return res, err
			}
			if cleanInner != "" && res.ExtractedFiles > 0 {
				break
			}
		}
	}

	if cleanInner != "" && res.ExtractedFiles == 0 {
		return res, os.ErrNotExist
	}
	return res, nil
}

type archiveWriterOnly struct {
	io.Writer
}

// archivePasswordError leaves filesystem errors from the extraction writer intact.
func archivePasswordError(password *string, err error) error {
	var pathErr *os.PathError
	if err == nil || errors.As(err, &pathErr) {
		return err
	}
	if password == nil {
		return ErrArchiveEncrypted
	}
	return errArchivePasswordInvalid
}

func sevenZipPasswordError(password *string, err error) error {
	var readErr *sevenzip.ReadError
	if errors.As(err, &readErr) && readErr.Encrypted {
		return archivePasswordError(password, err)
	}
	return err
}

func rarPasswordError(password *string, err error) error {
	if errors.Is(err, rardecode.ErrArchiveEncrypted) ||
		errors.Is(err, rardecode.ErrArchivedFileEncrypted) ||
		errors.Is(err, rardecode.ErrBadPassword) ||
		(password != nil && (errors.Is(err, rardecode.ErrBadHeaderCRC) ||
			errors.Is(err, rardecode.ErrCorruptBlockHeader) ||
			errors.Is(err, rardecode.ErrCorruptFileHeader) ||
			errors.Is(err, io.ErrUnexpectedEOF))) {
		return archivePasswordError(password, err)
	}
	return err
}

const zipWinZipAES = 99

// zipcrypt v0.1.1 checks the authentication code on ciphertext EOF. A
// deflate stream can finish without reading that EOF, so verify the tag
// directly from the raw ZIP entry before publishing the staged data.
func verifyZipAES(file *zip.File, password string) error {
	const aesExtraID = 0x9901
	const tagSize = 10
	extra := file.Extra
	for len(extra) >= 4 {
		id := binary.LittleEndian.Uint16(extra)
		size := int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if size > len(extra) {
			break
		}
		if id != aesExtraID || size < 7 {
			extra = extra[size:]
			continue
		}
		strength := int(extra[4])
		if strength < 1 || strength > 3 {
			break
		}
		keySize := 8 + 8*strength
		saltSize := keySize / 2
		prefix := make([]byte, saltSize+2) // salt and password verifier
		if file.CompressedSize64 < uint64(len(prefix)+tagSize) {
			break
		}
		raw, err := file.OpenRaw()
		if err != nil {
			return err
		}
		if _, err := io.ReadFull(raw, prefix); err != nil {
			return errArchivePasswordInvalid
		}
		key, err := pbkdf2.Key(sha1.New, password, prefix[:saltSize], 1000, 2*keySize+2)
		if err != nil {
			return err
		}
		mac := hmac.New(sha1.New, key[keySize:2*keySize])
		ciphertextSize := int64(file.CompressedSize64) - int64(len(prefix)+tagSize)
		if _, err := io.CopyN(mac, raw, ciphertextSize); err != nil {
			return archivePasswordError(&password, err)
		}
		var tag [tagSize]byte
		if _, err := io.ReadFull(raw, tag[:]); err != nil || !hmac.Equal(tag[:], mac.Sum(nil)[:tagSize]) {
			return errArchivePasswordInvalid
		}
		return nil
	}
	return zip.ErrFormat
}

type archivePublishOps struct {
	rename        func(oldpath, newpath string) error
	isCrossDevice func(error) bool
}

// publishArchive moves verified files into the chosen destination. When the
// stage is on the same filesystem as destDir, a new destination is published
// with one rename and an existing destination is merged with per-entry
// renames. Cross-filesystem renames fall back to copying through an os.Root so
// writes remain confined even if the destination contains symlinks.
func publishArchive(stage, destDir string) (string, error) {
	return publishArchiveWithOps(stage, destDir, archivePublishOps{
		rename:        os.Rename,
		isCrossDevice: isCrossDeviceError,
	})
}

func publishArchiveWithOps(stage, destDir string, ops archivePublishOps) (string, error) {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}
	absStage, err := filepath.Abs(stage)
	if err != nil {
		return "", err
	}
	exists, err := destinationExists(absDest)
	if err != nil {
		return "", err
	}
	if !exists {
		return absDest, publishNewArchive(absStage, absDest, ops)
	}
	return absDest, mergeArchiveInto(absStage, absDest, ops, false)
}

func destinationExists(absDest string) (bool, error) {
	info, err := os.Stat(absDest)
	if err == nil {
		if !info.IsDir() {
			return false, fmt.Errorf("destination is not a directory: %s", absDest)
		}
		return true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if _, lerr := os.Lstat(absDest); lerr == nil {
		return false, fmt.Errorf("destination is not a directory: %s", absDest)
	} else if !errors.Is(lerr, os.ErrNotExist) {
		return false, lerr
	}
	return false, nil
}

func publishNewArchive(stage, absDest string, ops archivePublishOps) error {
	if err := os.MkdirAll(filepath.Dir(absDest), 0o755); err != nil {
		return err
	}
	// MkdirTemp creates a 0700 directory; use the historical 0755 mode before
	// atomically renaming the stage into place.
	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	err := ops.rename(stage, absDest)
	if err == nil {
		return nil
	}
	if !ops.isCrossDevice(err) {
		// The destination may have appeared after destinationExists checked it.
		if exists, checkErr := destinationExists(absDest); checkErr == nil && exists {
			return mergeArchiveInto(stage, absDest, ops, false)
		}
		return err
	}
	if mkErr := os.Mkdir(absDest, 0o755); mkErr != nil {
		if errors.Is(mkErr, os.ErrExist) {
			if exists, checkErr := destinationExists(absDest); checkErr == nil && exists {
				return mergeArchiveInto(stage, absDest, ops, true)
			}
		}
		return errors.Join(err, mkErr)
	}
	cleanupDest := true
	defer func() {
		if cleanupDest {
			_ = os.RemoveAll(absDest)
		}
	}()
	if err := mergeArchiveInto(stage, absDest, ops, true); err != nil {
		return err
	}
	cleanupDest = false
	return nil
}

func mergeArchiveInto(stage, absDest string, ops archivePublishOps, forceCopy bool) error {
	root, err := os.OpenRoot(absDest)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := os.ReadDir(stage)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(stage, entry.Name())
		if err := moveArchiveEntry(srcPath, absDest, root, entry.Name(), ops, forceCopy); err != nil {
			return err
		}
	}
	return nil
}

func moveArchiveEntry(srcPath, absDest string, root *os.Root, rel string, ops archivePublishOps, forceCopy bool) error {
	info, err := os.Lstat(srcPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return moveArchiveDir(srcPath, absDest, root, rel, ops, forceCopy)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("unsupported staged entry: %s", srcPath)
	}
	return moveArchiveFile(srcPath, info.Mode().Perm(), absDest, root, rel, ops, forceCopy)
}

func moveArchiveDir(srcDir, absDest string, root *os.Root, rel string, ops archivePublishOps, forceCopy bool) error {
	target, err := root.Lstat(rel)
	if err == nil {
		if target.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to extract through symlink: %s", rel)
		}
		if !target.IsDir() {
			return fmt.Errorf("cannot replace non-directory with directory: %s", rel)
		}
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			childRel := filepath.Join(rel, entry.Name())
			if err := moveArchiveEntry(filepath.Join(srcDir, entry.Name()), absDest, root, childRel, ops, forceCopy); err != nil {
				return err
			}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !forceCopy {
		if err := ops.rename(srcDir, filepath.Join(absDest, rel)); err == nil {
			return nil
		} else if !ops.isCrossDevice(err) {
			return err
		}
	}
	if err := root.Mkdir(rel, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		childRel := filepath.Join(rel, entry.Name())
		if err := moveArchiveEntry(filepath.Join(srcDir, entry.Name()), absDest, root, childRel, ops, true); err != nil {
			return err
		}
	}
	return nil
}

func moveArchiveFile(srcFile string, srcMode os.FileMode, absDest string, root *os.Root, rel string, ops archivePublishOps, forceCopy bool) error {
	mode := srcMode
	needChmod := false
	if existing, err := root.Lstat(rel); err == nil {
		if existing.IsDir() {
			return fmt.Errorf("cannot replace directory with file: %s", rel)
		}
		if existing.Mode().IsRegular() && existing.Mode().Perm() != mode {
			mode = existing.Mode().Perm()
			needChmod = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !forceCopy {
		if needChmod {
			if err := os.Chmod(srcFile, mode); err != nil {
				return err
			}
		}
		if err := ops.rename(srcFile, filepath.Join(absDest, rel)); err == nil {
			return nil
		} else if !ops.isCrossDevice(err) {
			return err
		}
	}
	return copyArchiveFile(srcFile, root, rel, mode)
}

func copyArchiveFile(srcFile string, root *os.Root, rel string, mode os.FileMode) error {
	in, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer in.Close()
	tempRel := filepath.Join(filepath.Dir(rel), ".sonar-extract-"+rand.Text())
	out, err := root.OpenFile(tempRel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	if err := errors.Join(copyErr, out.Close()); err != nil {
		_ = root.Remove(tempRel)
		return err
	}
	if err := root.Rename(tempRel, rel); err != nil {
		_ = root.Remove(tempRel)
		return err
	}
	return nil
}

// ResolveSiblingExtractDir returns a non-colliding sibling folder name for extracting an archive
// (e.g., "/dir/bundle" -> "/dir/bundle (1)" if "/dir/bundle" already exists).
func ResolveSiblingExtractDir(archivePath string) string {
	parent := filepath.Dir(archivePath)
	base := stripArchiveExts(filepath.Base(archivePath))
	if base == "" {
		base = "extracted"
	}
	candidate := filepath.Join(parent, base)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	for i := 1; i < 1000; i++ {
		c := filepath.Join(parent, fmt.Sprintf("%s (%d)", base, i))
		if _, err := os.Stat(c); os.IsNotExist(err) {
			return c
		}
	}
	return filepath.Join(parent, base+"-extracted")
}

func stripArchiveExts(name string) string {
	lower := strings.ToLower(name)
	for _, suf := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst", ".tgz", ".tbz2", ".tbz", ".txz", ".tzst", ".zip", ".tar", ".gz", ".bz2", ".xz", ".zst", ".7z", ".rar"} {
		if strings.HasSuffix(lower, suf) && len(name) > len(suf) {
			return name[:len(name)-len(suf)]
		}
	}
	return name
}

func normalizeArchivePath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	p = strings.TrimSuffix(p, "/")
	return p
}

// safeExtractTarget validates that joining rel under absDest cannot escape absDest (Zip-Slip guard).
func safeExtractTarget(absDest, rel string) (string, error) {
	norm := strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(norm, "/") || strings.Contains(norm, "\x00") {
		return "", fmt.Errorf("unsafe archive path: %q", rel)
	}
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", fmt.Errorf("unsafe archive path traversal: %q", rel)
		}
	}
	clean := filepath.Clean(filepath.FromSlash(norm))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe archive path: %q", rel)
	}
	target := filepath.Join(absDest, clean)
	relCheck, err := filepath.Rel(absDest, target)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("archive path escapes destination: %q", rel)
	}
	return target, nil
}

func openDecompressed(filePath, comp string) (io.Reader, func(), error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, func() {}, err
	}
	switch comp {
	case "":
		return f, func() { _ = f.Close() }, nil
	case "gz":
		gr, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, func() {}, err
		}
		return gr, func() { _ = gr.Close(); _ = f.Close() }, nil
	case "bz2":
		return bzip2.NewReader(f), func() { _ = f.Close() }, nil
	case "xz":
		xr, err := xz.NewReader(f)
		if err != nil {
			f.Close()
			return nil, func() {}, err
		}
		return xr, func() { _ = f.Close() }, nil
	case "zst":
		zr, err := zstd.NewReader(f)
		if err != nil {
			f.Close()
			return nil, func() {}, err
		}
		return zr, func() { zr.Close(); _ = f.Close() }, nil
	default:
		f.Close()
		return nil, func() {}, errors.New("unsupported compression")
	}
}

func readLimited(r io.Reader, maxBytes int64) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, false, err
	}
	truncated := int64(len(data)) > maxBytes
	if truncated {
		data = data[:maxBytes]
	}
	return data, truncated, nil
}

func listZip(filePath string) ([]ArchiveEntry, bool, bool, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, false, false, err
	}
	defer r.Close()

	truncated := len(r.File) > maxArchiveEntries
	entries := make([]ArchiveEntry, 0, min(len(r.File), maxArchiveEntries))
	encrypted := false
	for _, f := range r.File {
		if len(entries) >= maxArchiveEntries {
			break
		}
		p := normalizeArchivePath(f.Name)
		if p == "" {
			continue
		}
		enc := f.Flags&0x1 != 0
		if enc {
			encrypted = true
		}
		entries = append(entries, ArchiveEntry{
			Path:           p,
			IsDir:          f.FileInfo().IsDir(),
			Size:           int64(f.UncompressedSize64),
			CompressedSize: int64(f.CompressedSize64),
			ModTimeUnix:    f.Modified.UnixMilli(),
			Encrypted:      enc,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, truncated, encrypted, nil
}

func readZipEntry(filePath, innerPath string, maxBytes int64) ([]byte, bool, error) {
	r, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, false, err
	}
	defer r.Close()

	cleanInner := normalizeArchivePath(innerPath)
	for _, f := range r.File {
		if normalizeArchivePath(f.Name) == cleanInner {
			if f.Flags&0x1 != 0 {
				return nil, false, ErrArchiveEncrypted
			}
			rc, err := f.Open()
			if err != nil {
				return nil, false, err
			}
			defer rc.Close()
			return readLimited(rc, maxBytes)
		}
	}
	return nil, false, os.ErrNotExist
}

func listTarStream(filePath, comp string) ([]ArchiveEntry, bool, error) {
	rd, closer, err := openDecompressed(filePath, comp)
	if err != nil {
		return nil, false, err
	}
	defer closer()

	tr := tar.NewReader(rd)
	entries := make([]ArchiveEntry, 0, 128)
	truncated := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		p := normalizeArchivePath(hdr.Name)
		if p == "" {
			continue
		}
		if len(entries) >= maxArchiveEntries {
			truncated = true
			break
		}
		entries = append(entries, ArchiveEntry{
			Path:        p,
			IsDir:       hdr.Typeflag == tar.TypeDir,
			Size:        hdr.Size,
			ModTimeUnix: hdr.ModTime.UnixMilli(),
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, truncated, nil
}

func readTarEntryStream(filePath, innerPath, comp string, maxBytes int64) ([]byte, bool, error) {
	rd, closer, err := openDecompressed(filePath, comp)
	if err != nil {
		return nil, false, err
	}
	defer closer()

	cleanInner := normalizeArchivePath(innerPath)
	tr := tar.NewReader(rd)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}
		if normalizeArchivePath(hdr.Name) == cleanInner {
			return readLimited(tr, maxBytes)
		}
	}
	return nil, false, os.ErrNotExist
}

func readSingleCompressed(filePath, comp string, maxBytes int64) ([]byte, bool, error) {
	rd, closer, err := openDecompressed(filePath, comp)
	if err != nil {
		return nil, false, err
	}
	defer closer()
	return readLimited(rd, maxBytes)
}

func list7z(filePath string) ([]ArchiveEntry, bool, bool, error) {
	zr, err := sevenzip.OpenReader(filePath)
	if err != nil {
		if errors.Is(sevenZipPasswordError(nil, err), ErrArchiveEncrypted) || isLikelyEncryptedErr(err) {
			return nil, false, true, ErrArchiveEncrypted
		}
		return nil, false, false, err
	}
	defer zr.Close()

	truncated := len(zr.File) > maxArchiveEntries
	entries := make([]ArchiveEntry, 0, min(len(zr.File), maxArchiveEntries))
	for _, f := range zr.File {
		if len(entries) >= maxArchiveEntries {
			break
		}
		p := normalizeArchivePath(f.Name)
		if p == "" {
			continue
		}
		fi := f.FileInfo()
		entries = append(entries, ArchiveEntry{
			Path:        p,
			IsDir:       fi.IsDir(),
			Size:        int64(f.UncompressedSize),
			ModTimeUnix: fi.ModTime().UnixMilli(),
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, truncated, false, nil
}

func read7zEntry(filePath, innerPath string, maxBytes int64) ([]byte, bool, error) {
	zr, err := sevenzip.OpenReader(filePath)
	if err != nil {
		if isLikelyEncryptedErr(err) {
			return nil, false, ErrArchiveEncrypted
		}
		return nil, false, err
	}
	defer zr.Close()

	cleanInner := normalizeArchivePath(innerPath)
	for _, f := range zr.File {
		if normalizeArchivePath(f.Name) == cleanInner {
			rc, err := f.Open()
			if err != nil {
				if isLikelyEncryptedErr(err) {
					return nil, false, ErrArchiveEncrypted
				}
				return nil, false, err
			}
			defer rc.Close()
			return readLimited(rc, maxBytes)
		}
	}
	return nil, false, os.ErrNotExist
}

func listRar(filePath string) ([]ArchiveEntry, bool, bool, error) {
	rr, err := rardecode.OpenReader(filePath)
	if err != nil {
		if isLikelyEncryptedErr(err) {
			return nil, false, true, ErrArchiveEncrypted
		}
		return nil, false, false, err
	}
	defer rr.Close()

	entries := make([]ArchiveEntry, 0, 128)
	truncated := false
	encrypted := false
	for {
		hdr, err := rr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if isLikelyEncryptedErr(err) {
				return entries, truncated, true, ErrArchiveEncrypted
			}
			return nil, false, false, err
		}
		p := normalizeArchivePath(hdr.Name)
		if p == "" {
			continue
		}
		if hdr.Encrypted || hdr.HeaderEncrypted {
			encrypted = true
		}
		if len(entries) >= maxArchiveEntries {
			truncated = true
			break
		}
		entries = append(entries, ArchiveEntry{
			Path:           p,
			IsDir:          hdr.IsDir,
			Size:           hdr.UnPackedSize,
			CompressedSize: hdr.PackedSize,
			ModTimeUnix:    hdr.ModificationTime.UnixMilli(),
			Encrypted:      hdr.Encrypted || hdr.HeaderEncrypted,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, truncated, encrypted, nil
}

func readRarEntry(filePath, innerPath string, maxBytes int64) ([]byte, bool, error) {
	rr, err := rardecode.OpenReader(filePath)
	if err != nil {
		if isLikelyEncryptedErr(err) {
			return nil, false, ErrArchiveEncrypted
		}
		return nil, false, err
	}
	defer rr.Close()

	cleanInner := normalizeArchivePath(innerPath)
	for {
		hdr, err := rr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if isLikelyEncryptedErr(err) {
				return nil, false, ErrArchiveEncrypted
			}
			return nil, false, err
		}
		if normalizeArchivePath(hdr.Name) == cleanInner {
			if hdr.Encrypted {
				return nil, false, ErrArchiveEncrypted
			}
			return readLimited(rr, maxBytes)
		}
	}
	return nil, false, os.ErrNotExist
}

func isLikelyEncryptedErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "password") || strings.Contains(s, "encrypt") || strings.Contains(s, "aes")
}
