package mainwin

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
)

// entrySortKeyPair stores byte offsets into the shared lowercase key arena for
// one entry's raw name and display name. Most entries have display name equal
// to raw name, in which case the disp range aliases the raw range.
type entrySortKeyPair struct {
	rawStart  int32
	rawEnd    int32
	dispStart int32
	dispEnd   int32
}

// entrySortKeys holds all lowercase sort keys for a batch of entries in one
// byte arena so sorting large directories allocates a constant number of
// slices instead of two lowercase strings per entry.
type entrySortKeys struct {
	buf   []byte
	pairs []entrySortKeyPair
}

func entryHasNonASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return true
		}
	}
	return false
}

// appendFoldedLower appends strings.ToLower(s) to buf. Pure-ASCII names are
// folded in place without allocating; non-ASCII names use strings.ToLower so
// Unicode ordering matches the previous behavior.
func appendFoldedLower(buf []byte, s string) ([]byte, int32, int32) {
	start := len(buf)
	if !entryHasNonASCII(s) {
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf = append(buf, c)
		}
		return buf, int32(start), int32(len(buf))
	}
	buf = append(buf, strings.ToLower(s)...)
	return buf, int32(start), int32(len(buf))
}

// entryDisplayNameForSort mirrors entryDisplayName without copying the Entry
// value for the common case where the display name equals Name. Passing Entry
// by value to entryDisplayName escapes on every call and allocates hundreds of
// bytes per entry, which matters for 100k-file directories.
func (a *App) entryDisplayNameForSort(ent *provider.Entry) string {
	if ent.Name == "" {
		return ""
	}
	if a.isAndroidShare(ent.HostID) {
		return a.entryDisplayName(*ent)
	}
	if ent.CloudAppDir() && ent.HostID == provider.LocalHostID && a.icloudStatus.Available {
		return a.entryDisplayName(*ent)
	}
	switch a.effectivePlatform() {
	case "darwin":
		if ent.HostID == provider.LocalHostID && ent.IsDir && isMacAppName(ent.Name) {
			return a.entryDisplayName(*ent)
		}
	case "windows":
		if ent.HostID == provider.LocalHostID && !ent.IsDir && isWindowsAppName(ent.Name) &&
			strings.EqualFold(filepath.Ext(ent.Name), ".lnk") {
			return a.entryDisplayName(*ent)
		}
	case "linux":
		if ent.HostID == provider.LocalHostID && !ent.IsDir && isLinuxDesktopName(ent.Name) {
			return a.entryDisplayName(*ent)
		}
	}
	return ent.Name
}

func buildEntrySortKeys(a *App, entries []provider.Entry) entrySortKeys {
	n := len(entries)
	total := 0
	for i := range entries {
		total += len(entries[i].Name)
	}
	keys := entrySortKeys{
		buf:   make([]byte, 0, total),
		pairs: make([]entrySortKeyPair, n),
	}
	for i := range entries {
		e := &entries[i]
		var pair entrySortKeyPair
		keys.buf, pair.rawStart, pair.rawEnd = appendFoldedLower(keys.buf, e.Name)
		pair.dispStart, pair.dispEnd = pair.rawStart, pair.rawEnd
		if disp := a.entryDisplayNameForSort(e); disp != e.Name {
			keys.buf, pair.dispStart, pair.dispEnd = appendFoldedLower(keys.buf, disp)
		}
		keys.pairs[i] = pair
	}
	return keys
}

func (k *entrySortKeys) slice(start, end int32) []byte {
	return k.buf[start:end]
}

func (k *entrySortKeys) compareDisplay(x, y int) int {
	px, py := &k.pairs[x], &k.pairs[y]
	return bytes.Compare(k.slice(px.dispStart, px.dispEnd), k.slice(py.dispStart, py.dispEnd))
}

func (k *entrySortKeys) compareName(x, y int) bool {
	if c := k.compareDisplay(x, y); c != 0 {
		return c < 0
	}
	px, py := &k.pairs[x], &k.pairs[y]
	return bytes.Compare(k.slice(px.rawStart, px.rawEnd), k.slice(py.rawStart, py.rawEnd)) < 0
}

// compareFoldedLower compares two strings the way strings.ToLower(a) compared
// to strings.ToLower(b) would, avoiding allocations for ASCII and identical
// strings.
func compareFoldedLower(a, b string) int {
	if a == b {
		return 0
	}
	if !entryHasNonASCII(a) && !entryHasNonASCII(b) {
		n := len(a)
		if len(b) < n {
			n = len(b)
		}
		for i := 0; i < n; i++ {
			ca, cb := a[i], b[i]
			if ca >= 'A' && ca <= 'Z' {
				ca += 'a' - 'A'
			}
			if cb >= 'A' && cb <= 'Z' {
				cb += 'a' - 'A'
			}
			if ca != cb {
				if ca < cb {
					return -1
				}
				return 1
			}
		}
		switch {
		case len(a) < len(b):
			return -1
		case len(a) > len(b):
			return 1
		default:
			return 0
		}
	}
	// Compare Unicode-lowercased strings rune by rune without allocating;
	// this matches strings.ToLower ordering (strings.ToLower maps runes with
	// unicode.ToLower) including invalid UTF-8 bytes decoded as RuneError.
	for len(a) > 0 && len(b) > 0 {
		ra, sa := utf8.DecodeRuneInString(a)
		rb, sb := utf8.DecodeRuneInString(b)
		ra = unicode.ToLower(ra)
		rb = unicode.ToLower(rb)
		if ra != rb {
			if ra < rb {
				return -1
			}
			return 1
		}
		a = a[sa:]
		b = b[sb:]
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

// entriesSortedDefaultName reports whether entries already satisfies the
// default SortName ascending order (directories first, then display name and
// raw name case-insensitively) with zero entries-slice allocation. Equality is
// accepted because a stable sort preserves the existing order of equal keys.
func (a *App) entriesSortedDefaultName(entries []provider.Entry) bool {
	n := len(entries)
	if n < 2 {
		return true
	}
	prev := &entries[0]
	prevDisp := a.entryDisplayNameForSort(prev)
	for i := 1; i < n; i++ {
		cur := &entries[i]
		curDisp := a.entryDisplayNameForSort(cur)
		if prev.IsDir != cur.IsDir {
			if cur.IsDir {
				return false
			}
		} else {
			if c := compareFoldedLower(prevDisp, curDisp); c > 0 {
				return false
			} else if c == 0 && compareFoldedLower(prev.Name, cur.Name) > 0 {
				return false
			}
		}
		prev = cur
		prevDisp = curDisp
	}
	return true
}
