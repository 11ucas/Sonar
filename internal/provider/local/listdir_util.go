package local

import (
	"bytes"
	"math"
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
// name, sharing full's backing storage instead of retaining a second string.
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
// same backing string.
func joinChildPathBytes(dir string, rawName []byte) (full, name string) {
	if runtime.GOOS == "windows" && strings.HasSuffix(dir, ".") {
		n := string(rawName)
		joined := joinChildPath(dir, n)
		return joined, pathNameSuffix(joined, n)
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
	_, _ = b.Write(rawName)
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

// childPathBlob stores all child paths of a generic ListDir call in one backing
// string. Each Entry.Path and Entry.Name slices that same allocation, so an
// ordinary directory needs one path allocation instead of two strings per
// entry and does not retain the separate names read from the directory.
type childPathBlob struct {
	clean   string
	prefix  string
	blob    string
	starts  []uint32
	direct  bool
	special bool
}

func buildChildPathBlob(clean string, count int, nameAt func(int) string) childPathBlob {
	if count == 0 {
		return childPathBlob{}
	}
	if clean == "." {
		return childPathBlob{direct: true}
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(clean, ".") {
		return childPathBlob{clean: clean, special: true}
	}
	prefix := clean
	if len(clean) == 0 || !os.IsPathSeparator(clean[len(clean)-1]) {
		prefix += string(os.PathSeparator)
	}
	total := int64(len(prefix)) * int64(count)
	for i := 0; i < count; i++ {
		total += int64(len(nameAt(i)))
		if total < 0 || total > math.MaxInt32 {
			return childPathBlob{clean: clean, special: true}
		}
	}
	starts := make([]uint32, count)
	var b strings.Builder
	b.Grow(int(total))
	for i := 0; i < count; i++ {
		starts[i] = uint32(b.Len())
		b.WriteString(prefix)
		b.WriteString(nameAt(i))
	}
	return childPathBlob{
		clean:  clean,
		prefix: prefix,
		blob:   b.String(),
		starts: starts,
	}
}

func (b childPathBlob) path(i int, name string) (full, sharedName string) {
	if b.direct {
		return name, name
	}
	if b.special {
		full = joinChildPath(b.clean, name)
		return full, pathNameSuffix(full, name)
	}
	start := int(b.starts[i])
	end := start + len(b.prefix) + len(name)
	full = b.blob[start:end]
	return full, full[len(b.prefix):]
}

// pendingEntry is the compact staging record used by the streaming fast paths
// (getattrlistbulk on macOS and FindFirstFileExW on Windows). Enumeration does
// not reveal the final count up front, so compact records are staged in bounded
// chunks and materialized once into an exact-size []provider.Entry. This avoids
// holding two full-size Entry slices at the same time while preserving the
// exact-capacity result of the old slab flattening.
type pendingEntry struct {
	path       string
	name       string
	symlink    string
	modTime    time.Time
	addedTime  time.Time
	size       int64
	mode       uint32
	cloudState provider.CloudState
	isDir      bool
}

func (p pendingEntry) providerEntry() provider.Entry {
	ext := ""
	mimeType := "inode/directory"
	if !p.isDir {
		ext = lowerExt(p.name)
		mimeType = detectMimeByExt(ext)
	}
	return provider.Entry{
		HostID:   provider.LocalHostID,
		Path:     p.path,
		Name:     p.name,
		Ext:      ext,
		IsDir:    p.isDir,
		Size:     p.size,
		Mode:     p.mode,
		ModTime:  p.modTime,
		MimeType: mimeType,
		IsHidden: strings.HasPrefix(p.name, "."),
		Symlink:  p.symlink,
		Extras: provider.NewEntryExtras(provider.EntryExtras{
			AddedTime:  p.addedTime,
			CloudState: p.cloudState,
		}),
	}
}

const (
	pendingInitialCap = 64
	pendingMaxCap     = 2048
)

// pendingEntries collects compact pendingEntry records in bounded chunks and
// materializes them exactly once into a contiguous slice with no spare
// capacity.
type pendingEntries struct {
	chunks [][]pendingEntry
	cur    []pendingEntry
	next   int
	count  int
}

func (s *pendingEntries) append(e pendingEntry) {
	if len(s.cur) == cap(s.cur) {
		if len(s.cur) > 0 {
			s.chunks = append(s.chunks, s.cur)
		}
		size := s.next
		switch {
		case size == 0:
			size = pendingInitialCap
		case size < pendingMaxCap:
			size *= 2
		}
		if size > pendingMaxCap {
			size = pendingMaxCap
		}
		s.next = size
		s.cur = make([]pendingEntry, 0, size)
	}
	s.cur = append(s.cur, e)
	s.count++
}

func (s *pendingEntries) len() int { return s.count }

func (s *pendingEntries) entries() []provider.Entry {
	if s.count == 0 {
		return nil
	}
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
