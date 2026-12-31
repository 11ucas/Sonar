package local

import (
	"mime"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
)

// joinEntryPath is filepath.Join for a cleaned directory and a single
// directory-entry name. Directory entries can never contain path separators
// or "."/".." components, so building the path directly avoids the generic
// variadic join overhead for every file in large directories.
func joinEntryPath(dir, name string) string {
	if dir == "" || dir == "." {
		return name
	}
	if os.IsPathSeparator(dir[len(dir)-1]) {
		if runtime.GOOS == "windows" && (dir == `\` || dir == `\\`) {
			return filepath.Join(dir, name)
		}
		return dir + name
	}
	if runtime.GOOS == "windows" && (strings.HasSuffix(dir, ":") || strings.HasSuffix(dir, ":.")) {
		return filepath.Join(dir, name)
	}
	return dir + string(filepath.Separator) + name
}

// sortEntriesByDirAndName orders directories first, then case-insensitive
// alphabetical by name, preserving the input order for equal keys.
//
// Names are compared case-insensitively without allocating lowercased copies,
// and entries are reordered through an index permutation, so large directories
// avoid both per-entry allocations and repeated swaps of the large Entry
// values during sorting.
func sortEntriesByDirAndName(entries []provider.Entry) {
	n := len(entries)
	if n < 2 {
		return
	}
	order := make([]int, n)
	for i := range entries {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		da, db := entries[a].IsDir, entries[b].IsDir
		if da != db {
			if da {
				return -1
			}
			return 1
		}
		return compareLowerName(entries[a].Name, entries[b].Name)
	})
	applyEntryOrder(entries, order)
}

// sortEntriesMatchingOSReadDir orders entries exactly like os.ReadDir's
// bytewise name sort followed by sortEntriesByDirAndName. Because names within
// a directory are unique, the raw name tie-breaker yields a total order, so an
// unstable index sort is deterministic and faster than sorting twice.
func sortEntriesMatchingOSReadDir(entries []provider.Entry) {
	n := len(entries)
	if n < 2 {
		return
	}
	order := make([]int, n)
	for i := range entries {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		return compareDirAndName(entries[a].IsDir, entries[a].Name, entries[b].IsDir, entries[b].Name)
	})
	applyEntryOrder(entries, order)
}

func compareDirAndName(isDirA bool, nameA string, isDirB bool, nameB string) int {
	if isDirA != isDirB {
		if isDirA {
			return -1
		}
		return 1
	}
	if cmp := compareLowerName(nameA, nameB); cmp != 0 {
		return cmp
	}
	return strings.Compare(nameA, nameB)
}

// compareLowerName compares strings.ToLower(a) and strings.ToLower(b) without
// allocating. For valid UTF-8, byte order matches code point order, so
// comparing lowercased runes yields the same result as comparing the
// lowercased strings bytewise.
func compareLowerName(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		ca, cb := a[0], b[0]
		if ca >= utf8.RuneSelf || cb >= utf8.RuneSelf {
			return compareLowerNameUnicode(a, b)
		}
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
		a = a[1:]
		b = b[1:]
	}
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return -1
	default:
		return 1
	}
}

func compareLowerNameUnicode(a, b string) int {
	for {
		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		la, lb := unicode.ToLower(ra), unicode.ToLower(rb)
		if la != lb {
			if la < lb {
				return -1
			}
			return 1
		}
		a = a[sa:]
		b = b[sb:]
		switch {
		case len(a) == 0 && len(b) == 0:
			return 0
		case len(a) == 0:
			return -1
		case len(b) == 0:
			return 1
		}
	}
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

func detectMimeByExt(ext string) string {
	if info, ok := commonExtensionByExt[ext]; ok && info.mimeType != "" {
		return info.mimeType
	}
	return detectMimeByExtSlow(ext)
}

func detectMimeByExtSlow(ext string) string {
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

type commonExtension struct {
	ext      string
	mimeType string // explicit override from the original switch; empty resolves via mime.TypeByExtension
}

// commonExtensionByExt interns lowercased extensions for common file types so
// mixed-case names reuse shared strings instead of allocating per entry.
// Entries hardcoded by the original switch keep their exact values on every
// platform; entries with an empty mimeType resolve through mime.TypeByExtension
// so platform-specific mappings (for example Windows' image/x-icon for .ico)
// stay unchanged while still reusing the strings owned by the mime package.
var commonExtensionByExt = map[string]commonExtension{
	".md":       {".md", "text/markdown"},
	".markdown": {".markdown", "text/markdown"},
	".go":       {".go", "text/plain"},
	".rs":       {".rs", "text/plain"},
	".py":       {".py", "text/plain"},
	".ts":       {".ts", "text/plain"},
	".tsx":      {".tsx", "text/plain"},
	".js":       {".js", "text/plain"},
	".jsx":      {".jsx", "text/plain"},
	".c":        {".c", "text/plain"},
	".h":        {".h", "text/plain"},
	".cpp":      {".cpp", "text/plain"},
	".hpp":      {".hpp", "text/plain"},
	".java":     {".java", "text/plain"},
	".rb":       {".rb", "text/plain"},
	".sh":       {".sh", "text/plain"},
	".zsh":      {".zsh", "text/plain"},
	".bash":     {".bash", "text/plain"},
	".sql":      {".sql", "text/plain"},
	".yaml":     {".yaml", "text/plain"},
	".yml":      {".yml", "text/plain"},
	".toml":     {".toml", "text/plain"},
	".ini":      {".ini", "text/plain"},
	".conf":     {".conf", "text/plain"},
	".env":      {".env", "text/plain"},
	".txt":      {".txt", "text/plain"},
	".log":      {".log", "text/plain"},
	".css":      {".css", "text/plain"},
	".scss":     {".scss", "text/plain"},
	".html":     {".html", "text/plain"},
	".xml":      {".xml", "text/plain"},
	".json":     {".json", "application/json"},
	".csv":      {".csv", "text/csv"},
	".tsv":      {".tsv", "text/tab-separated-values"},
	".pdf":      {".pdf", "application/pdf"},
	".zip":      {".zip", "application/zip"},
	".tar":      {".tar", "application/x-tar"},
	".gz":       {".gz", "application/gzip"},
	".tgz":      {".tgz", "application/gzip"},
	".png":      {".png", "image/png"},
	".jpg":      {".jpg", "image/jpeg"},
	".jpeg":     {".jpeg", "image/jpeg"},
	".gif":      {".gif", "image/gif"},
	".webp":     {".webp", "image/webp"},
	".svg":      {".svg", "image/svg+xml"},
	".bmp":      {".bmp", ""},
	".ico":      {".ico", ""},
	".tif":      {".tif", ""},
	".tiff":     {".tiff", ""},
	".avif":     {".avif", ""},
	".apng":     {".apng", ""},
	".mp3":      {".mp3", "audio/mpeg"},
	".wav":      {".wav", ""},
	".ogg":      {".ogg", ""},
	".oga":      {".oga", ""},
	".opus":     {".opus", ""},
	".flac":     {".flac", ""},
	".m4a":      {".m4a", ""},
	".mp4":      {".mp4", "video/mp4"},
	".mov":      {".mov", ""},
	".webm":     {".webm", ""},
	".heic":     {".heic", ""},
	".doc":      {".doc", ""},
	".docx":     {".docx", ""},
	".xls":      {".xls", ""},
	".xlsx":     {".xlsx", ""},
	".ppt":      {".ppt", ""},
	".pptx":     {".pptx", ""},
	".wasm":     {".wasm", ""},
	".apk":      {".apk", ""},
}

// extensionMime normalizes a filename extension and resolves its MIME type.
// Common extensions reuse shared lowercased strings, and original hardcoded
// MIME mappings are returned as shared constants; other MIME types come from
// mime.TypeByExtension's shared table without allocating per entry.
func extensionMime(name string) (string, string) {
	raw := filepath.Ext(name)
	if raw == "" {
		return "", "application/octet-stream"
	}
	if info, ok := commonExtensionByExt[raw]; ok {
		return info.ext, commonExtensionMime(info)
	}
	var lowerBuf [16]byte
	if len(raw) <= len(lowerBuf) {
		ascii := true
		changed := false
		for i := 0; i < len(raw); i++ {
			c := raw[i]
			if c >= 0x80 {
				ascii = false
				break
			}
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
				changed = true
			}
			lowerBuf[i] = c
		}
		if ascii {
			if !changed {
				// The table lookup above already missed, so go straight to the
				// mime package slow path.
				return raw, detectMimeByExtSlow(raw)
			}
			if info, ok := commonExtensionByExt[string(lowerBuf[:len(raw)])]; ok {
				return info.ext, commonExtensionMime(info)
			}
			lower := string(lowerBuf[:len(raw)])
			return lower, detectMimeByExtSlow(lower)
		}
	}
	ext := strings.ToLower(raw)
	return ext, detectMimeByExtSlow(ext)
}

func commonExtensionMime(info commonExtension) string {
	if info.mimeType != "" {
		return info.mimeType
	}
	return detectMimeByExtSlow(info.ext)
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
