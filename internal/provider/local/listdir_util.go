package local

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"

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
