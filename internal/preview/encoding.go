package preview

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// DecodedText holds the decoded string along with detected encoding and binary flags.
type DecodedText struct {
	Text     string
	Encoding string
	IsBinary bool
}

// DecodeTextBytes detects UTF-8/BOM, UTF-16 LE/BE, or GB18030/GBK encoding and decodes raw bytes.
// When truncated is true, trailing incomplete multi-byte sequences are trimmed cleanly.
func DecodeTextBytes(raw []byte, truncated bool) DecodedText {
	if len(raw) == 0 {
		return DecodedText{Text: "", Encoding: "UTF-8", IsBinary: false}
	}

	// 1. UTF-8 BOM
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		body := trimIncompleteUTF8(raw[3:], truncated)
		return DecodedText{
			Text:     string(body),
			Encoding: "UTF-8 BOM",
			IsBinary: isLikelyBinaryUTF8(body),
		}
	}

	// 2. UTF-16 LE / BE BOM
	if bytes.HasPrefix(raw, []byte{0xFF, 0xFE}) {
		data := raw[2:]
		if truncated && len(data)%2 == 1 {
			data = data[:len(data)-1]
		}
		dec := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewDecoder()
		if out, _, err := transform.Bytes(dec, data); err == nil {
			return DecodedText{Text: string(out), Encoding: "UTF-16 LE", IsBinary: false}
		}
	}
	if bytes.HasPrefix(raw, []byte{0xFE, 0xFF}) {
		data := raw[2:]
		if truncated && len(data)%2 == 1 {
			data = data[:len(data)-1]
		}
		dec := unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM).NewDecoder()
		if out, _, err := transform.Bytes(dec, data); err == nil {
			return DecodedText{Text: string(out), Encoding: "UTF-16 BE", IsBinary: false}
		}
	}

	// 3. Binary check (NUL bytes or high ratio of non-text control characters)
	if isLikelyBinary(raw) {
		return DecodedText{
			Text:     FormatHexPreview(raw, 4096),
			Encoding: "Binary",
			IsBinary: true,
		}
	}

	// 4. Valid UTF-8 (trimming trailing incomplete sequence when chunked)
	trimmedUTF8 := trimIncompleteUTF8(raw, truncated)
	if utf8.Valid(trimmedUTF8) {
		return DecodedText{
			Text:     string(trimmedUTF8),
			Encoding: "UTF-8",
			IsBinary: false,
		}
	}

	// 5. Fallback to GB18030 (superset of GBK / GB2312)
	gbData := trimIncompleteGB(raw, truncated)
	dec := simplifiedchinese.GB18030.NewDecoder()
	if out, _, err := transform.Bytes(dec, gbData); err == nil && utf8.Valid(out) {
		return DecodedText{
			Text:     string(out),
			Encoding: "GB18030",
			IsBinary: false,
		}
	}

	// 6. Lossy UTF-8 fallback
	return DecodedText{
		Text:     strings.ToValidUTF8(string(raw), "\uFFFD"),
		Encoding: "UTF-8 (lossy)",
		IsBinary: false,
	}
}

func trimIncompleteUTF8(b []byte, truncated bool) []byte {
	if !truncated || len(b) == 0 {
		return b
	}
	// Walk back over trailing UTF-8 continuation bytes (10xxxxxx), at most 3 bytes,
	// to locate the leading byte of the final rune.
	start := len(b) - 1
	for start > 0 && (len(b)-1-start) < 3 && (b[start]&0xC0) == 0x80 {
		start--
	}
	if !utf8.FullRune(b[start:]) {
		return b[:start]
	}
	return b
}

func trimIncompleteGB(b []byte, truncated bool) []byte {
	if !truncated || len(b) == 0 {
		return b
	}
	// If the trailing high-bit byte count is odd, drop the final byte to avoid splitting a 2-byte GBK char.
	hi := 0
	for i := len(b) - 1; i >= 0 && b[i] >= 0x80; i-- {
		hi++
	}
	if hi%2 == 1 {
		return b[:len(b)-1]
	}
	return b
}

func isLikelyBinary(b []byte) bool {
	sample := b
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	ctrl := 0
	for _, c := range sample {
		if c == 0 {
			return true
		}
		if c < 0x09 || (c > 0x0D && c < 0x20 && c != 0x1B) {
			ctrl++
		}
	}
	return len(sample) > 0 && float64(ctrl)/float64(len(sample)) > 0.15
}

func isLikelyBinaryUTF8(b []byte) bool {
	sample := b
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	for _, c := range sample {
		if c == 0 {
			return true
		}
	}
	return false
}

// FormatHexPreview formats up to maxBytes of binary data as a classic 16-byte-per-row hex dump.
func FormatHexPreview(b []byte, maxBytes int) string {
	if maxBytes <= 0 {
		maxBytes = 4096
	}
	truncated := len(b) > maxBytes
	if truncated {
		b = b[:maxBytes]
	}
	var sb strings.Builder
	for off := 0; off < len(b); off += 16 {
		end := off + 16
		if end > len(b) {
			end = len(b)
		}
		row := b[off:end]
		fmt.Fprintf(&sb, "%08x  ", off)
		for i := 0; i < 16; i++ {
			if i < len(row) {
				fmt.Fprintf(&sb, "%02x ", row[i])
			} else {
				sb.WriteString("   ")
			}
			if i == 7 {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(" |")
		for _, c := range row {
			if c >= 0x20 && c <= 0x7E {
				sb.WriteByte(c)
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteString("|\n")
	}
	if truncated {
		fmt.Fprintf(&sb, "\n... (%d bytes shown)", maxBytes)
	}
	return sb.String()
}
