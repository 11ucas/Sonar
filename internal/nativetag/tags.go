package nativetag

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	// MaxTagNameRunes keeps names comfortably below Finder's UI limits.
	MaxTagNameRunes = 255
	// MaxXAttrBytes is the macOS extended-attribute value limit.
	MaxXAttrBytes = 64 * 1024
)

// Key returns the case-insensitive identity used for matching and grouping.
func Key(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// Validate checks the complete tag list before it is written to a filesystem.
func Validate(tags []provider.NativeTag) error {
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		name := strings.TrimSpace(tag.Name)
		if name == "" {
			return errors.New("tag name is empty")
		}
		if utf8.RuneCountInString(name) > MaxTagNameRunes {
			return fmt.Errorf("tag name exceeds %d characters", MaxTagNameRunes)
		}
		if strings.ContainsAny(name, "\x00\r\n") {
			return errors.New("tag name contains an unsupported control character")
		}
		if tag.Color > 7 {
			return fmt.Errorf("invalid Finder tag color %d", tag.Color)
		}
		key := Key(name)
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate tag %q", name)
		}
		seen[key] = struct{}{}
	}
	return nil
}

// Decode parses com.apple.metadata:_kMDItemUserTags.
func Decode(data []byte) ([]provider.NativeTag, error) {
	const trailerSize = 32
	if len(data) < 8+trailerSize || !bytes.HasPrefix(data, []byte("bplist00")) {
		return nil, errors.New("not a bplist00 value")
	}
	trailer := data[len(data)-trailerSize:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	numObjects := binary.BigEndian.Uint64(trailer[8:16])
	topObject := binary.BigEndian.Uint64(trailer[16:24])
	offsetTableOffset := binary.BigEndian.Uint64(trailer[24:32])
	if !validIntSize(offsetIntSize) || !validIntSize(objectRefSize) {
		return nil, errors.New("invalid bplist integer size")
	}
	if numObjects == 0 || numObjects > 1_000_000 || topObject >= numObjects {
		return nil, errors.New("invalid bplist object table")
	}
	bodyEnd := uint64(len(data) - trailerSize)
	if offsetTableOffset < 8 || offsetTableOffset >= bodyEnd {
		return nil, errors.New("invalid bplist offset table")
	}
	if numObjects > (bodyEnd-offsetTableOffset)/uint64(offsetIntSize) {
		return nil, errors.New("bplist offset table is truncated")
	}

	rootOffset, err := objectOffset(data, offsetTableOffset, offsetIntSize, topObject)
	if err != nil {
		return nil, err
	}
	if rootOffset >= offsetTableOffset || data[rootOffset]>>4 != 0xA {
		return nil, errors.New("Finder tag plist root is not an array")
	}
	count, pos, err := readCount(data, rootOffset+1, data[rootOffset]&0x0F, offsetTableOffset)
	if err != nil {
		return nil, err
	}
	if count > (offsetTableOffset-pos)/uint64(objectRefSize) {
		return nil, errors.New("Finder tag array is truncated")
	}
	tags := make([]provider.NativeTag, 0, count)
	for i := uint64(0); i < count; i++ {
		ref, ok := readBEUint(data, pos+i*uint64(objectRefSize), objectRefSize)
		if !ok {
			return nil, errors.New("invalid Finder tag reference")
		}
		if ref >= numObjects {
			return nil, errors.New("Finder tag reference is out of range")
		}
		off, err := objectOffset(data, offsetTableOffset, offsetIntSize, ref)
		if err != nil {
			return nil, err
		}
		raw, err := decodeString(data, off, offsetTableOffset)
		if err != nil {
			return nil, err
		}
		tag, err := parseTagString(raw)
		if err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// Encode serializes tags as a Finder-compatible bplist00 array.
func Encode(tags []provider.NativeTag) ([]byte, error) {
	if err := Validate(tags); err != nil {
		return nil, err
	}
	values := make([]string, len(tags))
	for i, tag := range tags {
		name := strings.TrimSpace(tag.Name)
		if tag.Color == 0 {
			values[i] = name
		} else {
			values[i] = name + "\n" + strconv.Itoa(int(tag.Color))
		}
	}

	numObjects := len(values) + 1
	objRefSize := 1
	if numObjects > math.MaxUint8+1 {
		objRefSize = 2
	}
	if numObjects > math.MaxUint16+1 {
		objRefSize = 4
	}
	offsetIntSize := 4

	var body bytes.Buffer
	body.WriteString("bplist00")
	offsets := make([]uint64, 0, numObjects)
	offsets = append(offsets, uint64(body.Len()))
	writeMarkerCount(&body, 0xA, uint64(len(values)))
	for i := range values {
		writeBEUint(&body, uint64(i+1), objRefSize)
	}
	for _, value := range values {
		offsets = append(offsets, uint64(body.Len()))
		writePlistString(&body, value)
	}
	offsetTableOffset := body.Len()
	for _, off := range offsets {
		writeBEUint(&body, off, offsetIntSize)
	}
	body.Write(make([]byte, 6))
	body.WriteByte(byte(offsetIntSize))
	body.WriteByte(byte(objRefSize))
	writeBEUint(&body, uint64(numObjects), 8)
	writeBEUint(&body, 0, 8)
	writeBEUint(&body, uint64(offsetTableOffset), 8)

	if body.Len() > MaxXAttrBytes {
		return nil, fmt.Errorf("Finder tag metadata exceeds %d bytes", MaxXAttrBytes)
	}
	return body.Bytes(), nil
}

func parseTagString(raw string) (provider.NativeTag, error) {
	name := raw
	var color uint8
	if idx := strings.LastIndexByte(raw, '\n'); idx >= 0 {
		name = raw[:idx]
		n, err := strconv.Atoi(raw[idx+1:])
		if err != nil || n < 0 || n > 7 {
			return provider.NativeTag{}, fmt.Errorf("invalid Finder tag color in %q", raw)
		}
		color = uint8(n)
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\x00\r\n") {
		return provider.NativeTag{}, errors.New("invalid Finder tag name")
	}
	return provider.NativeTag{Name: name, Color: color}, nil
}

func objectOffset(data []byte, tableOffset uint64, intSize int, ref uint64) (uint64, error) {
	off, ok := readBEUint(data, tableOffset+ref*uint64(intSize), intSize)
	if !ok || off < 8 || off >= tableOffset {
		return 0, errors.New("invalid bplist object offset")
	}
	return off, nil
}

func readCount(data []byte, pos uint64, lo byte, limit uint64) (uint64, uint64, error) {
	if lo != 0x0F {
		return uint64(lo), pos, nil
	}
	if pos >= limit {
		return 0, 0, errors.New("truncated bplist count")
	}
	marker := data[pos]
	if marker>>4 != 0x1 {
		return 0, 0, errors.New("invalid bplist count marker")
	}
	size := 1 << (marker & 0x0F)
	if size <= 0 || size > 8 {
		return 0, 0, errors.New("invalid bplist count size")
	}
	value, ok := readBEUint(data, pos+1, size)
	if !ok {
		return 0, 0, errors.New("truncated bplist count")
	}
	return value, pos + 1 + uint64(size), nil
}

func decodeString(data []byte, off uint64, limit uint64) (string, error) {
	marker := data[off]
	hi := marker >> 4
	count, pos, err := readCount(data, off+1, marker&0x0F, limit)
	if err != nil {
		return "", err
	}
	switch hi {
	case 0x5:
		if count > limit-pos {
			return "", errors.New("truncated bplist string")
		}
		return string(data[pos : pos+count]), nil
	case 0x6:
		if count > (limit-pos)/2 {
			return "", errors.New("truncated bplist UTF-16 string")
		}
		units := make([]uint16, count)
		for i := range units {
			units[i] = binary.BigEndian.Uint16(data[pos+uint64(i)*2:])
		}
		return string(utf16.Decode(units)), nil
	default:
		return "", fmt.Errorf("unsupported bplist string marker 0x%02x", marker)
	}
}

func writePlistString(dst *bytes.Buffer, value string) {
	ascii := true
	for _, r := range value {
		if r > 0x7F {
			ascii = false
			break
		}
	}
	if ascii {
		writeMarkerCount(dst, 0x5, uint64(len(value)))
		dst.WriteString(value)
		return
	}
	units := utf16.Encode([]rune(value))
	writeMarkerCount(dst, 0x6, uint64(len(units)))
	for _, unit := range units {
		_ = binary.Write(dst, binary.BigEndian, unit)
	}
}

func writeMarkerCount(dst *bytes.Buffer, marker byte, count uint64) {
	if count < 0x0F {
		dst.WriteByte(marker<<4 | byte(count))
		return
	}
	dst.WriteByte(marker<<4 | 0x0F)
	size := intSize(count)
	dst.WriteByte(0x10 | byte(math.Log2(float64(size))))
	writeBEUint(dst, count, size)
}

func intSize(value uint64) int {
	switch {
	case value <= math.MaxUint8:
		return 1
	case value <= math.MaxUint16:
		return 2
	case value <= math.MaxUint32:
		return 4
	default:
		return 8
	}
}

func writeBEUint(dst *bytes.Buffer, value uint64, size int) {
	for i := size - 1; i >= 0; i-- {
		dst.WriteByte(byte(value >> (8 * i)))
	}
}

func readBEUint(data []byte, pos uint64, size int) (uint64, bool) {
	if size <= 0 || pos+uint64(size) > uint64(len(data)) {
		return 0, false
	}
	var value uint64
	for i := 0; i < size; i++ {
		value = (value << 8) | uint64(data[pos+uint64(i)])
	}
	return value, true
}

func validIntSize(size int) bool {
	return size == 1 || size == 2 || size == 4 || size == 8
}
