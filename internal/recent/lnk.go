package recent

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

var lnkCLSID = [16]byte{
	0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00,
	0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46,
}

const (
	lnkFlagHasLinkTargetIDList = 1 << 0
	lnkFlagHasLinkInfo         = 1 << 1
	lnkFlagHasName             = 1 << 2
	lnkFlagHasRelativePath     = 1 << 3
	lnkFlagHasWorkingDir       = 1 << 4
	lnkFlagIsUnicode           = 1 << 7

	lnkInfoVolumeIDAndLocalBasePath           = 1 << 0
	lnkInfoCommonNetworkRelativeLinkAndSuffix = 1 << 1
)

// ParseLNKTarget extracts the target file path from a Windows Shell Link (.lnk) binary payload.
// Returns "" if the payload is invalid or does not contain a resolvable filesystem path.
func ParseLNKTarget(data []byte) string {
	if len(data) < 76 {
		return ""
	}
	if binary.LittleEndian.Uint32(data[0:4]) != 0x0000004C {
		return ""
	}
	if !bytes.Equal(data[4:20], lnkCLSID[:]) {
		return ""
	}
	flags := binary.LittleEndian.Uint32(data[20:24])
	pos := 76

	if flags&lnkFlagHasLinkTargetIDList != 0 {
		if pos+2 > len(data) {
			return ""
		}
		idListSize := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2 + idListSize
		if pos > len(data) {
			return ""
		}
	}

	if flags&lnkFlagHasLinkInfo != 0 {
		if pos+4 > len(data) {
			return ""
		}
		linkInfoSize := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		if linkInfoSize < 28 || pos+linkInfoSize > len(data) {
			return ""
		}
		if target := parseLNKLinkInfo(data[pos : pos+linkInfoSize]); target != "" {
			return target
		}
		pos += linkInfoSize
	}

	// Best-effort fallback to StringData (RelativePath + WorkingDir) when LinkInfo is omitted.
	isUnicode := flags&lnkFlagIsUnicode != 0
	readCounted := func() string {
		if pos+2 > len(data) {
			return ""
		}
		count := int(binary.LittleEndian.Uint16(data[pos : pos+2]))
		pos += 2
		if isUnicode {
			byteLen := count * 2
			if pos+byteLen > len(data) {
				pos = len(data)
				return ""
			}
			s := decodeUTF16LE(data[pos : pos+byteLen])
			pos += byteLen
			return s
		}
		if pos+count > len(data) {
			pos = len(data)
			return ""
		}
		s := string(data[pos : pos+count])
		pos += count
		return s
	}

	if flags&lnkFlagHasName != 0 {
		_ = readCounted()
	}
	var relPath, workDir string
	if flags&lnkFlagHasRelativePath != 0 {
		relPath = strings.TrimSpace(readCounted())
	}
	if flags&lnkFlagHasWorkingDir != 0 {
		workDir = strings.TrimSpace(readCounted())
	}
	if relPath != "" && looksLikeAbsoluteWindowsPath(relPath) {
		return relPath
	}
	if workDir != "" && relPath != "" && looksLikeAbsoluteWindowsPath(workDir) {
		return strings.TrimRight(workDir, `\`) + `\` + strings.TrimLeft(relPath, `.\`)
	}
	return ""
}

func parseLNKLinkInfo(buf []byte) string {
	headerSize := int(binary.LittleEndian.Uint32(buf[4:8]))
	infoFlags := binary.LittleEndian.Uint32(buf[8:12])
	localBasePathOff := int(binary.LittleEndian.Uint32(buf[16:20]))
	commonNetOff := int(binary.LittleEndian.Uint32(buf[20:24]))
	commonSuffixOff := int(binary.LittleEndian.Uint32(buf[24:28]))

	if infoFlags&lnkInfoVolumeIDAndLocalBasePath != 0 {
		if headerSize >= 0x24 && len(buf) >= 36 {
			localBasePathUnicodeOff := int(binary.LittleEndian.Uint32(buf[28:32]))
			commonSuffixUnicodeOff := int(binary.LittleEndian.Uint32(buf[32:36]))
			base := readNullUTF16LE(buf, localBasePathUnicodeOff)
			suffix := readNullUTF16LE(buf, commonSuffixUnicodeOff)
			if base != "" {
				return joinLNKBaseSuffix(base, suffix)
			}
		}
		base := readNullASCII(buf, localBasePathOff)
		suffix := readNullASCII(buf, commonSuffixOff)
		if base != "" {
			return joinLNKBaseSuffix(base, suffix)
		}
	}

	if infoFlags&lnkInfoCommonNetworkRelativeLinkAndSuffix != 0 && commonNetOff > 0 && commonNetOff+20 <= len(buf) {
		netBuf := buf[commonNetOff:]
		netNameOff := int(binary.LittleEndian.Uint32(netBuf[8:12]))
		netName := readNullASCII(netBuf, netNameOff)
		suffix := readNullASCII(buf, commonSuffixOff)
		if netName != "" {
			return joinLNKBaseSuffix(netName, suffix)
		}
	}
	return ""
}

func joinLNKBaseSuffix(base, suffix string) string {
	if suffix == "" {
		return base
	}
	if strings.HasSuffix(base, `\`) || strings.HasPrefix(suffix, `\`) {
		return base + suffix
	}
	return base + `\` + suffix
}

func readNullASCII(buf []byte, off int) string {
	if off <= 0 || off >= len(buf) {
		return ""
	}
	end := bytes.IndexByte(buf[off:], 0)
	if end < 0 {
		return string(buf[off:])
	}
	return string(buf[off : off+end])
}

func readNullUTF16LE(buf []byte, off int) string {
	if off <= 0 || off+2 > len(buf) {
		return ""
	}
	var units []uint16
	for i := off; i+1 < len(buf); i += 2 {
		u := binary.LittleEndian.Uint16(buf[i : i+2])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return string(utf16.Decode(units))
}

func decodeUTF16LE(b []byte) string {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(b[i:i+2]))
	}
	return string(utf16.Decode(units))
}

func looksLikeAbsoluteWindowsPath(p string) bool {
	if strings.HasPrefix(p, `\\`) {
		return true
	}
	return len(p) >= 3 && ((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) && p[1] == ':' && (p[2] == '\\' || p[2] == '/')
}
