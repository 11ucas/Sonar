package local

import (
	"os"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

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

// scanUTF16Name returns the number of UTF-16 code units before the NUL
// terminator, the UTF-8 byte length of the decoded name, and whether the name
// is pure ASCII.
func scanUTF16Name(raw []uint16) (units, byteLen int, ascii bool) {
	ascii = true
	for units < len(raw) && raw[units] != 0 {
		r := rune(raw[units])
		if r >= 0x80 {
			ascii = false
		}
		if utf16.IsSurrogate(r) && units+1 < len(raw) && raw[units+1] != 0 {
			r2 := rune(raw[units+1])
			if dec := utf16.DecodeRune(r, r2); dec != unicode.ReplacementChar {
				byteLen += utf8.RuneLen(dec)
				units += 2
				continue
			}
		}
		if utf16.IsSurrogate(r) {
			byteLen += utf8.RuneLen(unicode.ReplacementChar)
		} else {
			byteLen += utf8.RuneLen(r)
		}
		units++
	}
	return units, byteLen, ascii
}

func writeUTF16Name(b *strings.Builder, units int, ascii bool, raw []uint16) {
	if ascii {
		for i := 0; i < units; i++ {
			b.WriteByte(byte(raw[i]))
		}
		return
	}
	for i := 0; i < units; i++ {
		r := rune(raw[i])
		if utf16.IsSurrogate(r) && i+1 < units {
			r2 := rune(raw[i+1])
			if dec := utf16.DecodeRune(r, r2); dec != unicode.ReplacementChar {
				b.WriteRune(dec)
				i++
				continue
			}
		}
		if utf16.IsSurrogate(r) {
			b.WriteRune(unicode.ReplacementChar)
		} else {
			b.WriteRune(r)
		}
	}
}

// joinChildPathUTF16 builds the full child path directly from a raw UTF-16
// file name and slices the decoded name out of the same backing string, so the
// Windows bulk path allocates one path string per entry instead of a name
// string plus a path string.
func joinChildPathUTF16(dir string, rawName []uint16) (full, name string) {
	units, byteLen, ascii := scanUTF16Name(rawName)
	if units == 0 {
		return joinChildPath(dir, ""), ""
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(dir, ".") {
		joined := joinChildPath(dir, winUTF16ToString(rawName))
		return joined, pathNameSuffix(joined, winUTF16ToString(rawName))
	}
	prefixLen := 0
	if dir != "." {
		prefixLen = len(dir)
		if n := len(dir); n == 0 || !os.IsPathSeparator(dir[n-1]) {
			prefixLen++
		}
	}
	var b strings.Builder
	b.Grow(prefixLen + byteLen)
	if dir != "." {
		b.WriteString(dir)
		if n := len(dir); n == 0 || !os.IsPathSeparator(dir[n-1]) {
			b.WriteByte(os.PathSeparator)
		}
	}
	start := b.Len()
	writeUTF16Name(&b, units, ascii, rawName)
	full = b.String()
	return full, full[start:]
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

// winBulkPendingEntry converts one enumerated Windows entry into a compact
// pendingEntry. full and name must refer to the same entry, with name usually
// sliced out of full to share its backing storage. It returns ok=false for
// reparse points (symlinks/junctions) and legacy iCloud placeholder stubs so
// the caller falls back to the generic os.ReadDir path, which resolves those
// entries with exact semantics.
func winBulkPendingEntry(full, name string, attrs uint32, size int64, modTimeNano int64) (pendingEntry, bool) {
	if name == "" || name == "." || name == ".." {
		return pendingEntry{}, false
	}
	if attrs&winAttrReparsePoint != 0 {
		return pendingEntry{}, false
	}
	if icloud.IsPlaceholderName(name) {
		return pendingEntry{}, false
	}
	isDir := attrs&winAttrDirectory != 0
	ext := ""
	mimeType := "inode/directory"
	cloudState := provider.CloudNone
	if !isDir {
		ext = lowerExt(name)
		mimeType = detectMimeByExt(ext)
		if icloud.IsDataless(full, nil) {
			cloudState = provider.CloudOnly
		}
	}
	return pendingEntry{
		path:       full,
		name:       name,
		ext:        ext,
		mimeType:   mimeType,
		modTime:    time.Unix(0, modTimeNano),
		size:       size,
		mode:       winBulkMode(attrs, isDir),
		cloudState: cloudState,
		isDir:      isDir,
		isHidden:   strings.HasPrefix(name, "."),
	}, true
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
	full := joinChildPath(clean, item.Name)
	name := pathNameSuffix(full, item.Name)
	entry, ok := winBulkPendingEntry(full, name, item.Attributes, item.Size, item.ModTimeNano)
	if !ok {
		return provider.Entry{}, false
	}
	return entry.providerEntry(), true
}
