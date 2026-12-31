package local

import (
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

// Windows file attribute bits mirrored here so the pure conversion logic can
// be unit tested on every platform.
const (
	winAttrReadonly     uint32 = 0x00000001
	winAttrDirectory    uint32 = 0x00000010
	winAttrReparsePoint uint32 = 0x00000400
)

// winBulkItem is the platform-neutral subset of WIN32_FIND_DATAW needed to
// construct a provider.Entry.
type winBulkItem struct {
	Name        string
	Attributes  uint32
	Size        int64
	ModTimeNano int64
}

// parseWinBulkItem decodes a UTF-16 file name and the scalar metadata fields
// from a FindFirstFileExW/FindNextFileW result.
func parseWinBulkItem(attrs uint32, rawName []uint16, sizeHigh, sizeLow uint32, modTimeNano int64) winBulkItem {
	return winBulkItem{
		Name:        winUTF16ToString(rawName),
		Attributes:  attrs,
		Size:        winBulkSize(sizeHigh, sizeLow),
		ModTimeNano: modTimeNano,
	}
}

func winBulkSize(high, low uint32) int64 {
	return int64(uint64(high)<<32 | uint64(low))
}

// winUTF16ToString decodes a NUL-terminated UTF-16 file name with an ASCII
// fast path that allocates only the final string.
func winUTF16ToString(raw []uint16) string {
	n := 0
	for n < len(raw) && raw[n] != 0 {
		n++
	}
	if n == 0 {
		return ""
	}
	ascii := true
	for _, c := range raw[:n] {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		var b strings.Builder
		b.Grow(n)
		for _, c := range raw[:n] {
			b.WriteByte(byte(c))
		}
		return b.String()
	}
	return string(utf16.Decode(raw[:n]))
}

// winBulkMode matches os.FileInfo.Mode().Perm() for non-reparse Windows
// entries as returned by os.Stat/os.ReadDir.
func winBulkMode(attrs uint32, isDir bool) uint32 {
	var mode uint32 = 0o666
	if attrs&winAttrReadonly != 0 {
		mode = 0o444
	}
	if isDir {
		mode |= 0o111
	}
	return mode
}

// winBulkEntry converts one enumerated Windows entry into a provider.Entry.
// It returns ok=false for reparse points (symlinks/junctions) and legacy
// iCloud placeholder stubs so the caller falls back to the generic os.ReadDir
// path, which resolves those entries with exact semantics.
func winBulkEntry(clean string, item winBulkItem) (provider.Entry, bool) {
	if item.Name == "" || item.Name == "." || item.Name == ".." {
		return provider.Entry{}, false
	}
	if item.Attributes&winAttrReparsePoint != 0 {
		return provider.Entry{}, false
	}
	if icloud.IsPlaceholderName(item.Name) {
		return provider.Entry{}, false
	}
	isDir := item.Attributes&winAttrDirectory != 0
	full := joinEntryPath(clean, item.Name)
	ext := ""
	mimeType := "inode/directory"
	cloudState := provider.CloudNone
	if !isDir {
		ext, mimeType = extensionMime(item.Name)
		if icloud.IsDataless(full, nil) {
			cloudState = provider.CloudOnly
		}
	}
	return provider.Entry{
		HostID:     provider.LocalHostID,
		Path:       full,
		Name:       item.Name,
		Ext:        ext,
		IsDir:      isDir,
		Size:       item.Size,
		Mode:       winBulkMode(item.Attributes, isDir),
		ModTime:    time.Unix(0, item.ModTimeNano),
		MimeType:   mimeType,
		IsHidden:   strings.HasPrefix(item.Name, "."),
		CloudState: cloudState,
	}, true
}

// sortWinBulkItems orders raw FindFirstFileExW results exactly like
// os.ReadDir's bytewise name order followed by the shared stable
// directories-first case-insensitive sort.
func sortWinBulkItems(items []winBulkItem) {
	slices.SortFunc(items, func(a, b winBulkItem) int {
		return compareDirAndName(
			a.Attributes&winAttrDirectory != 0, a.Name,
			b.Attributes&winAttrDirectory != 0, b.Name,
		)
	})
}
