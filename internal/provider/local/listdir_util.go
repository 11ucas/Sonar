package local

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// joinChildPath appends a directory entry name to a clean directory path
// without filepath.Join's extra Clean pass. The caller must pass a path that
// has already been cleaned.
func joinChildPath(dir, name string) string {
	if dir == "." {
		return name
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(dir, ".") {
		return filepath.Join(dir, name)
	}
	if n := len(dir); n > 0 && os.IsPathSeparator(dir[n-1]) {
		return dir + name
	}
	return dir + string(os.PathSeparator) + name
}

// pathNameSuffix returns the trailing name bytes of full when full ends with
// name, sharing full's backing storage instead of keeping a second string
// alive. It falls back to name for unusual paths that do not preserve the
// literal suffix.
func pathNameSuffix(full, name string) string {
	if name == "" {
		return ""
	}
	if len(full) >= len(name) && full[len(full)-len(name):] == name {
		return full[len(full)-len(name):]
	}
	return name
}

// joinChildPathBytes appends a raw directory entry name (UTF-8 bytes) to a
// clean directory path, returning the full path and the name sliced out of the
// same backing string. Building both in one builder avoids allocating a
// separate name string for every entry.
func joinChildPathBytes(dir string, rawName []byte) (full, name string) {
	if runtime.GOOS == "windows" && strings.HasSuffix(dir, ".") {
		joined := joinChildPath(dir, string(rawName))
		return joined, pathNameSuffix(joined, string(rawName))
	}
	var b strings.Builder
	if dir != "." {
		b.Grow(len(dir) + 1 + len(rawName))
		b.WriteString(dir)
		if n := len(dir); n == 0 || !os.IsPathSeparator(dir[n-1]) {
			b.WriteByte(os.PathSeparator)
		}
	} else {
		b.Grow(len(rawName))
	}
	start := b.Len()
	b.Write(rawName)
	full = b.String()
	return full, full[start:]
}

// commonLowerExts interns lowercased versions of frequently seen extensions so
// uppercase extensions do not allocate a fresh string for every entry.
var commonLowerExts = map[string]string{
	".md": ".md", ".markdown": ".markdown", ".go": ".go", ".rs": ".rs",
	".py": ".py", ".ts": ".ts", ".tsx": ".tsx", ".js": ".js", ".jsx": ".jsx",
	".c": ".c", ".h": ".h", ".cpp": ".cpp", ".hpp": ".hpp", ".java": ".java",
	".rb": ".rb", ".sh": ".sh", ".zsh": ".zsh", ".bash": ".bash", ".sql": ".sql",
	".yaml": ".yaml", ".yml": ".yml", ".toml": ".toml", ".ini": ".ini",
	".conf": ".conf", ".env": ".env", ".txt": ".txt", ".log": ".log",
	".css": ".css", ".scss": ".scss", ".html": ".html", ".xml": ".xml",
	".json": ".json", ".csv": ".csv", ".tsv": ".tsv", ".pdf": ".pdf",
	".zip": ".zip", ".tar": ".tar", ".gz": ".gz", ".tgz": ".tgz",
	".png": ".png", ".jpg": ".jpg", ".jpeg": ".jpeg", ".gif": ".gif",
	".webp": ".webp", ".svg": ".svg", ".bmp": ".bmp", ".ico": ".ico",
	".mp3": ".mp3", ".mp4": ".mp4", ".mov": ".mov", ".wav": ".wav",
	".heic": ".heic",
}

// lowerExt returns the lowercased extension of name, matching
// strings.ToLower(filepath.Ext(name)) while avoiding allocations for common
// ASCII extensions.
func lowerExt(name string) string {
	ext := filepath.Ext(name)
	if ext == "" {
		return ""
	}
	hasUpper := false
	for i := 0; i < len(ext); i++ {
		c := ext[i]
		if c >= 0x80 {
			return strings.ToLower(ext)
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !hasUpper {
		return ext
	}
	var buf [24]byte
	if len(ext) <= len(buf) {
		for i := 0; i < len(ext); i++ {
			c := ext[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf[i] = c
		}
		if interned, ok := commonLowerExts[string(buf[:len(ext)])]; ok {
			return interned
		}
		return string(buf[:len(ext)])
	}
	return strings.ToLower(ext)
}

type foldRange struct {
	start int32
	end   int32
}

// foldedNameKeys holds case-insensitive sort keys for a batch of entries. All
// keys live in one byte arena so sorting allocates a constant number of slices
// regardless of directory size. Non-ASCII names are lowercased with
// strings.ToLower to keep Unicode ordering identical to the previous behavior.
type foldedNameKeys struct {
	buf    []byte
	ranges []foldRange
}

func buildFoldedNameKeys(entries []provider.Entry) foldedNameKeys {
	n := len(entries)
	var special map[int]string
	total := 0
	for i := range entries {
		name := entries[i].Name
		ascii := true
		for j := 0; j < len(name); j++ {
			if name[j] >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			total += len(name)
			continue
		}
		if special == nil {
			special = make(map[int]string)
		}
		lower := strings.ToLower(name)
		special[i] = lower
		total += len(lower)
	}
	buf := make([]byte, total)
	ranges := make([]foldRange, n)
	off := 0
	for i := range entries {
		start := off
		if lower, ok := special[i]; ok {
			off += copy(buf[off:], lower)
		} else {
			name := entries[i].Name
			for j := 0; j < len(name); j++ {
				c := name[j]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				buf[off+j] = c
			}
			off += len(name)
		}
		ranges[i] = foldRange{start: int32(start), end: int32(off)}
	}
	return foldedNameKeys{buf: buf, ranges: ranges}
}

func (k foldedNameKeys) compare(a, b int) int {
	ra, rb := k.ranges[a], k.ranges[b]
	return bytes.Compare(k.buf[ra.start:ra.end], k.buf[rb.start:rb.end])
}

const (
	entrySlabInitialCap = 64
	entrySlabMaxCap     = 2048
)

// entrySlab collects entries in bounded chunks and flattens them once into an
// exact-capacity slice. Large directories avoid the repeated O(n) slice growth
// copies of append on a single slice while small directories still allocate a
// single 64-entry chunk.
type entrySlab struct {
	chunks [][]provider.Entry
	cur    []provider.Entry
	next   int
}

func (s *entrySlab) append(e provider.Entry) {
	if len(s.cur) == cap(s.cur) {
		if len(s.cur) > 0 {
			s.chunks = append(s.chunks, s.cur)
		}
		size := s.next
		switch {
		case size == 0:
			size = entrySlabInitialCap
		case size < entrySlabMaxCap:
			size *= 2
		}
		if size > entrySlabMaxCap {
			size = entrySlabMaxCap
		}
		s.next = size
		s.cur = make([]provider.Entry, 0, size)
	}
	s.cur = append(s.cur, e)
}

func (s *entrySlab) entries() []provider.Entry {
	if len(s.chunks) == 0 {
		return s.cur
	}
	total := len(s.cur)
	for _, chunk := range s.chunks {
		total += len(chunk)
	}
	out := make([]provider.Entry, 0, total)
	for _, chunk := range s.chunks {
		out = append(out, chunk...)
	}
	out = append(out, s.cur...)
	return out
}

// pendingEntry is the compact staging record used by the streaming fast paths
// (getattrlistbulk on macOS and FindFirstFileExW on Windows). Enumerating a
// directory does not reveal its entry count up front, so entries are buffered
// in these smaller records and materialized once into the final exact-size
// []provider.Entry. This avoids holding two full-size Entry slices (chunks plus
// flattened result) at once while keeping the enumeration single-pass.
type pendingEntry struct {
	path       string
	name       string
	ext        string
	mimeType   string
	symlink    string
	modTime    time.Time
	addedTime  time.Time
	size       int64
	mode       uint32
	cloudState provider.CloudState
	isDir      bool
	isHidden   bool
}

func (p pendingEntry) providerEntry() provider.Entry {
	return provider.Entry{
		HostID:   provider.LocalHostID,
		Path:     p.path,
		Name:     p.name,
		Ext:      p.ext,
		IsDir:    p.isDir,
		Size:     p.size,
		Mode:     p.mode,
		ModTime:  p.modTime,
		MimeType: p.mimeType,
		IsHidden: p.isHidden,
		Symlink:  p.symlink,
		Extras: provider.NewEntryExtras(provider.EntryExtras{
			AddedTime:  p.addedTime,
			CloudState: p.cloudState,
		}),
	}
}

const (
	pendingSlabInitialCap = 64
	pendingSlabMaxCap     = 2048
)

// pendingSlab collects compact pendingEntry records in bounded chunks and
// materializes them exactly once into a contiguous slice with no spare
// capacity.
type pendingSlab struct {
	chunks [][]pendingEntry
	cur    []pendingEntry
	next   int
	count  int
}

func (s *pendingSlab) append(e pendingEntry) {
	if len(s.cur) == cap(s.cur) {
		if len(s.cur) > 0 {
			s.chunks = append(s.chunks, s.cur)
		}
		size := s.next
		switch {
		case size == 0:
			size = pendingSlabInitialCap
		case size < pendingSlabMaxCap:
			size *= 2
		}
		if size > pendingSlabMaxCap {
			size = pendingSlabMaxCap
		}
		s.next = size
		s.cur = make([]pendingEntry, 0, size)
	}
	s.cur = append(s.cur, e)
	s.count++
}

func (s *pendingSlab) len() int { return s.count }

func (s *pendingSlab) entries() []provider.Entry {
	out := make([]provider.Entry, s.count)
	n := 0
	for _, chunk := range s.chunks {
		for i := range chunk {
			out[n] = chunk[i].providerEntry()
			n++
		}
	}
	for i := range s.cur {
		out[n] = s.cur[i].providerEntry()
		n++
	}
	return out
}
