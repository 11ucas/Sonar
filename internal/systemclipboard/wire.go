package systemclipboard

import (
	"encoding/binary"
	"errors"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf16"
)

const (
	dropFilesHeaderSize = 20
	dropEffectCopy      = 1
	dropEffectMove      = 2
)

// encodeURIList encodes local paths as an RFC 2483 text/uri-list payload.
func encodeURIList(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, errors.New("system clipboard: no paths")
	}
	var sb strings.Builder
	for i, p := range paths {
		raw, err := fileURLString(p)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			sb.WriteString("\r\n")
		}
		sb.WriteString(raw)
	}
	sb.WriteString("\r\n")
	return []byte(sb.String()), nil
}

func fileURLString(p string) (string, error) {
	if p == "" || strings.ContainsRune(p, 0) {
		return "", errors.New("system clipboard: invalid path")
	}
	slash := p
	if runtime.GOOS == "windows" || looksLikeWindowsPath(p) {
		slash = strings.ReplaceAll(p, `\`, "/")
		if strings.HasPrefix(slash, "//") {
			// UNC path: file://server/share/path.
			rest := strings.TrimPrefix(slash, "//")
			host, pathPart, ok := strings.Cut(rest, "/")
			if ok {
				u := &url.URL{Scheme: "file", Host: host, Path: "/" + pathPart}
				return u.String(), nil
			}
		} else if !strings.HasPrefix(slash, "/") {
			slash = "/" + slash
		}
	}
	u := &url.URL{Scheme: "file", Path: slash}
	return u.String(), nil
}

func looksLikeWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' {
		c := p[0]
		return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	return strings.HasPrefix(p, `\\`)
}

// decodeURIList extracts local file paths from a text/uri-list payload.
func decodeURIList(data []byte) []string {
	var out []string
	seen := make(map[string]bool)
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p, ok := filePathFromURL(line)
		if !ok || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func filePathFromURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || strings.ContainsRune(u.Path, 0) {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		// UNC file URLs: file://server/share/path -> \\server\share\path.
		if !looksLikeWindowsPath(`\\` + u.Host) {
			return "", false
		}
		return `\\` + u.Host + filepath.FromSlash(u.Path), true
	}
	p := u.Path
	if len(p) > 3 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	if looksLikeWindowsPath(p) {
		return strings.ReplaceAll(p, "/", `\`), true
	}
	p = filepath.FromSlash(p)
	if !filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

// encodeHDrop builds the Windows CF_HDROP DROPFILES block (UTF-16 paths).
func encodeHDrop(paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return nil, errors.New("system clipboard: no paths")
	}
	for _, p := range paths {
		if p == "" || strings.ContainsRune(p, 0) {
			return nil, errors.New("system clipboard: invalid path")
		}
	}
	units := make([]uint16, 0, 64)
	for _, p := range paths {
		units = append(units, utf16.Encode([]rune(p))...)
		units = append(units, 0)
	}
	units = append(units, 0)
	buf := make([]byte, dropFilesHeaderSize+len(units)*2)
	binary.LittleEndian.PutUint32(buf[0:4], dropFilesHeaderSize)
	// pt.x=0, pt.y=0, fNC=0 at bytes 4..15.
	binary.LittleEndian.PutUint32(buf[16:20], 1) // fWide = TRUE
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[dropFilesHeaderSize+i*2:], u)
	}
	return buf, nil
}

// decodeHDrop parses a Windows CF_HDROP DROPFILES block.
func decodeHDrop(data []byte) []string {
	if len(data) < dropFilesHeaderSize {
		return nil
	}
	offset := int(binary.LittleEndian.Uint32(data[0:4]))
	if offset < dropFilesHeaderSize || offset > len(data) {
		offset = dropFilesHeaderSize
	}
	wide := binary.LittleEndian.Uint32(data[16:20]) != 0
	if wide {
		var out []string
		var units []uint16
		for i := offset; i+1 < len(data); i += 2 {
			u := binary.LittleEndian.Uint16(data[i : i+2])
			if u == 0 {
				if len(units) == 0 {
					break
				}
				out = append(out, string(utf16.Decode(units)))
				units = units[:0]
				continue
			}
			units = append(units, u)
		}
		if len(units) > 0 {
			out = append(out, string(utf16.Decode(units)))
		}
		return out
	}
	var out []string
	rest := data[offset:]
	for {
		idx := -1
		for i, b := range rest {
			if b == 0 {
				idx = i
				break
			}
		}
		if idx < 0 {
			if len(rest) > 0 {
				out = append(out, string(rest))
			}
			break
		}
		if idx == 0 {
			break
		}
		out = append(out, string(rest[:idx]))
		rest = rest[idx+1:]
	}
	return out
}

// encodeDropEffect builds the Windows Preferred DropEffect DWORD.
func encodeDropEffect(cut bool) []byte {
	effect := uint32(dropEffectCopy)
	if cut {
		effect = dropEffectMove
	}
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, effect)
	return buf
}

// decodeDropEffect parses the Windows Preferred DropEffect DWORD. Cut is
// reported only when MOVE is selected without COPY.
func decodeDropEffect(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	effect := binary.LittleEndian.Uint32(data[:4])
	return effect&dropEffectMove != 0 && effect&dropEffectCopy == 0
}
