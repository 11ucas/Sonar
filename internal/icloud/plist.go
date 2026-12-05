package icloud

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

const maxPlaceholderBytes = 64 * 1024

// PlaceholderInfo describes metadata parsed from a legacy `.name.icloud` stub file.
type PlaceholderInfo struct {
	StubPath    string
	LogicalName string
	LogicalSize int64
	ParsedPlist bool
}

// IsPlaceholderName reports whether baseName is a legacy macOS CloudDocs `.xxx.icloud` stub filename.
func IsPlaceholderName(baseName string) bool {
	return len(baseName) > len("..icloud") &&
		strings.HasPrefix(baseName, ".") &&
		strings.HasSuffix(baseName, ".icloud")
}

// FallbackLogicalName strips the leading `.` and trailing `.icloud` from a legacy stub filename.
func FallbackLogicalName(baseName string) string {
	if !IsPlaceholderName(baseName) {
		return baseName
	}
	return baseName[1 : len(baseName)-len(".icloud")]
}

// LogicalPathForStub returns the materialized sibling path for a `.xxx.icloud` stub.
func LogicalPathForStub(stubPath, logicalName string) string {
	if logicalName == "" {
		logicalName = FallbackLogicalName(filepath.Base(stubPath))
	}
	return filepath.Join(filepath.Dir(stubPath), logicalName)
}

// PlaceholderPathForLogical returns the legacy `.xxx.icloud` sibling path for a logical file path.
func PlaceholderPathForLogical(logicalPath string) string {
	clean := filepath.Clean(logicalPath)
	return filepath.Join(filepath.Dir(clean), "."+filepath.Base(clean)+".icloud")
}

// ParsePlaceholderPath reads a legacy `.xxx.icloud` stub plist and extracts its logical name and size.
// Reading the stub file itself is a normal local small-file read and never triggers an iCloud download.
func ParsePlaceholderPath(stubPath string) (PlaceholderInfo, bool) {
	clean := filepath.Clean(stubPath)
	base := filepath.Base(clean)
	if !IsPlaceholderName(base) {
		return PlaceholderInfo{}, false
	}
	info := PlaceholderInfo{
		StubPath:    clean,
		LogicalName: FallbackLogicalName(base),
	}

	f, err := os.Open(clean)
	if err != nil {
		return info, true
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxPlaceholderBytes))
	if err != nil || len(data) == 0 {
		return info, true
	}
	if name, size, ok := ParsePlaceholderPlist(data); ok {
		if name != "" {
			info.LogicalName = name
		}
		if size >= 0 {
			info.LogicalSize = size
		}
		info.ParsedPlist = true
	}
	return info, true
}

// ParsePlaceholderPlist parses Apple binary (`bplist00`) or XML plist bytes from a `.icloud` stub
// and returns NSURLNameKey and NSURLFileSizeKey.
func ParsePlaceholderPlist(data []byte) (name string, size int64, ok bool) {
	if bytes.HasPrefix(data, []byte("bplist00")) {
		return parseBinaryPlaceholderPlist(data)
	}
	if bytes.Contains(data, []byte("<plist")) {
		return parseXMLPlaceholderPlist(data)
	}
	return "", 0, false
}

func parseBinaryPlaceholderPlist(data []byte) (string, int64, bool) {
	r, err := newBplistReader(data)
	if err != nil {
		return "", 0, false
	}
	refs := r.lookupDictRefs(r.topObject, []string{"NSURLNameKey", "NSURLFileSizeKey"})
	if len(refs) == 0 {
		return "", 0, false
	}
	var name string
	var size int64
	var gotAny bool
	if ref, exists := refs["NSURLNameKey"]; exists {
		if s, ok := r.decodeString(ref); ok && strings.TrimSpace(s) != "" {
			name = s
			gotAny = true
		}
	}
	if ref, exists := refs["NSURLFileSizeKey"]; exists {
		if n, ok := r.decodeInt(ref); ok && n >= 0 {
			size = n
			gotAny = true
		}
	}
	return name, size, gotAny
}

func parseXMLPlaceholderPlist(data []byte) (string, int64, bool) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var curKey string
	var name string
	var size int64
	var gotAny bool
	dictDepth := 0

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict":
				dictDepth++
			case "key":
				if dictDepth == 1 {
					var k string
					if err := dec.DecodeElement(&k, &t); err == nil {
						curKey = strings.TrimSpace(k)
					}
				}
			case "string":
				if dictDepth == 1 && curKey != "" {
					var v string
					if err := dec.DecodeElement(&v, &t); err == nil && curKey == "NSURLNameKey" && strings.TrimSpace(v) != "" {
						name = v
						gotAny = true
					}
					curKey = ""
				}
			case "integer":
				if dictDepth == 1 && curKey != "" {
					var v string
					if err := dec.DecodeElement(&v, &t); err == nil && curKey == "NSURLFileSizeKey" {
						if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n >= 0 {
							size = n
							gotAny = true
						}
					}
					curKey = ""
				}
			default:
				if dictDepth == 1 && curKey != "" {
					curKey = ""
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" && dictDepth > 0 {
				dictDepth--
			}
		}
	}
	return name, size, gotAny
}

type bplistReader struct {
	data              []byte
	offsetIntSize     int
	objectRefSize     int
	numObjects        uint64
	topObject         uint64
	offsetTableOffset uint64
}

func newBplistReader(data []byte) (*bplistReader, error) {
	const trailerSize = 32
	if len(data) < 8+trailerSize || !bytes.HasPrefix(data, []byte("bplist00")) {
		return nil, errors.New("not a bplist00 file")
	}
	trailer := data[len(data)-trailerSize:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	numObjects := binary.BigEndian.Uint64(trailer[8:16])
	topObject := binary.BigEndian.Uint64(trailer[16:24])
	offsetTableOffset := binary.BigEndian.Uint64(trailer[24:32])

	validIntSize := func(sz int) bool {
		return sz == 1 || sz == 2 || sz == 4 || sz == 8
	}
	if !validIntSize(offsetIntSize) || !validIntSize(objectRefSize) {
		return nil, errors.New("invalid bplist int size")
	}
	if numObjects == 0 || numObjects > 1_000_000 || topObject >= numObjects {
		return nil, errors.New("invalid bplist object count")
	}
	bodyEnd := uint64(len(data) - trailerSize)
	if offsetTableOffset < 8 || offsetTableOffset >= bodyEnd {
		return nil, errors.New("invalid bplist offset table")
	}
	if numObjects > (bodyEnd-offsetTableOffset)/uint64(offsetIntSize) {
		return nil, errors.New("bplist offset table out of bounds")
	}
	return &bplistReader{
		data:              data,
		offsetIntSize:     offsetIntSize,
		objectRefSize:     objectRefSize,
		numObjects:        numObjects,
		topObject:         topObject,
		offsetTableOffset: offsetTableOffset,
	}, nil
}

func (r *bplistReader) readBEUint(pos uint64, sz int) (uint64, bool) {
	if pos+uint64(sz) > uint64(len(r.data)) {
		return 0, false
	}
	var v uint64
	for i := 0; i < sz; i++ {
		v = (v << 8) | uint64(r.data[pos+uint64(i)])
	}
	return v, true
}

func (r *bplistReader) objectOffset(idx uint64) (uint64, bool) {
	if idx >= r.numObjects {
		return 0, false
	}
	off, ok := r.readBEUint(r.offsetTableOffset+idx*uint64(r.offsetIntSize), r.offsetIntSize)
	if !ok || off < 8 || off >= r.offsetTableOffset {
		return 0, false
	}
	return off, true
}

func (r *bplistReader) readCount(pos uint64, lo byte) (uint64, uint64, bool) {
	if lo != 0x0F {
		return uint64(lo), pos, true
	}
	if pos >= r.offsetTableOffset {
		return 0, 0, false
	}
	intMarker := r.data[pos]
	if (intMarker >> 4) != 0x1 {
		return 0, 0, false
	}
	sz := 1 << (intMarker & 0x0F)
	if sz <= 0 || sz > 8 {
		return 0, 0, false
	}
	val, ok := r.readBEUint(pos+1, sz)
	if !ok {
		return 0, 0, false
	}
	return val, pos + 1 + uint64(sz), true
}

func (r *bplistReader) decodeString(idx uint64) (string, bool) {
	off, ok := r.objectOffset(idx)
	if !ok {
		return "", false
	}
	marker := r.data[off]
	hi := marker >> 4
	lo := marker & 0x0F
	pos := off + 1
	switch hi {
	case 0x5: // ASCII
		cnt, nextPos, ok := r.readCount(pos, lo)
		if !ok || nextPos+cnt > r.offsetTableOffset {
			return "", false
		}
		return string(r.data[nextPos : nextPos+cnt]), true
	case 0x6: // UTF-16BE
		cnt, nextPos, ok := r.readCount(pos, lo)
		if !ok || cnt > (r.offsetTableOffset-nextPos)/2 {
			return "", false
		}
		b := r.data[nextPos : nextPos+cnt*2]
		u16 := make([]uint16, cnt)
		for i := uint64(0); i < cnt; i++ {
			u16[i] = binary.BigEndian.Uint16(b[i*2 : i*2+2])
		}
		return string(utf16.Decode(u16)), true
	default:
		return "", false
	}
}

func (r *bplistReader) decodeInt(idx uint64) (int64, bool) {
	off, ok := r.objectOffset(idx)
	if !ok {
		return 0, false
	}
	marker := r.data[off]
	if (marker >> 4) != 0x1 {
		return 0, false
	}
	exp := marker & 0x0F
	if exp > 4 {
		return 0, false
	}
	sz := 1 << exp
	pos := off + 1
	if pos+uint64(sz) > r.offsetTableOffset {
		return 0, false
	}
	if sz == 16 {
		// 128-bit signed integer in bplist00; low 64 bits hold file size.
		val, ok := r.readBEUint(pos+8, 8)
		if !ok {
			return 0, false
		}
		return int64(val), true
	}
	val, ok := r.readBEUint(pos, sz)
	if !ok {
		return 0, false
	}
	if sz == 8 {
		return int64(val), true
	}
	return int64(val), true
}

func (r *bplistReader) lookupDictRefs(dictIdx uint64, wanted []string) map[string]uint64 {
	off, ok := r.objectOffset(dictIdx)
	if !ok {
		return nil
	}
	marker := r.data[off]
	if (marker >> 4) != 0xD {
		return nil
	}
	cnt, nextPos, ok := r.readCount(off+1, marker&0x0F)
	if !ok {
		return nil
	}
	refBytes := uint64(r.objectRefSize)
	if cnt > (r.offsetTableOffset-nextPos)/(2*refBytes) {
		return nil
	}
	wantSet := make(map[string]struct{}, len(wanted))
	for _, w := range wanted {
		wantSet[w] = struct{}{}
	}
	found := make(map[string]uint64, len(wanted))
	valBase := nextPos + cnt*refBytes
	for i := uint64(0); i < cnt; i++ {
		kRef, ok1 := r.readBEUint(nextPos+i*refBytes, r.objectRefSize)
		if !ok1 {
			break
		}
		kStr, ok := r.decodeString(kRef)
		if !ok {
			continue
		}
		if _, match := wantSet[kStr]; !match {
			continue
		}
		if vRef, ok2 := r.readBEUint(valBase+i*refBytes, r.objectRefSize); ok2 {
			found[kStr] = vRef
			if len(found) == len(wantSet) {
				break
			}
		}
	}
	return found
}
