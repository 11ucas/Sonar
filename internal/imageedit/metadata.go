package imageedit

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"io"
)

// PNGChunk stores a raw ancillary text chunk to preserve across PNG saves.
type PNGChunk struct {
	Type string
	Data []byte
}

// Metadata holds format-neutral image metadata captured while inspecting a file.
type Metadata struct {
	Orientation int
	// EXIF is the TIFF payload (without the JPEG "Exif\0\0" prefix).
	EXIF []byte
	// ICC is the raw ICC color profile.
	ICC []byte
	// XMP is the raw XML packet.
	XMP []byte
	// IPTC is the raw JPEG APP13 Photoshop payload.
	IPTC []byte
	// PNGText holds ancillary PNG text chunks preserved for PNG -> PNG saves.
	PNGText []PNGChunk
}

// ParseMetadata extracts EXIF, ICC, XMP and IPTC metadata from image bytes.
func ParseMetadata(format string, data []byte) (Metadata, int, error) {
	meta := Metadata{Orientation: 1}
	switch format {
	case FormatJPEG:
		parseJPEGMetadata(data, &meta)
	case FormatPNG:
		parsePNGMetadata(data, &meta)
	case FormatWebP:
		parseWebPMetadata(data, &meta)
	default:
		return meta, 0, nil
	}
	if o := exifOrientation(meta.EXIF); o >= 1 && o <= 8 {
		meta.Orientation = o
	}
	return meta, meta.Orientation, nil
}

func parseJPEGMetadata(data []byte, meta *Metadata) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return
	}
	iccParts := map[int][]byte{}
	iccCount := 0
	pos := 2
	for pos+4 <= len(data) {
		if data[pos] != 0xFF {
			pos++
			continue
		}
		for pos < len(data) && data[pos] == 0xFF {
			pos++
		}
		if pos >= len(data) {
			return
		}
		marker := data[pos]
		pos++
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(data) {
			break
		}
		n := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if n < 2 || pos+n > len(data) {
			break
		}
		payload := data[pos+2 : pos+n]
		pos += n
		if marker == 0xE1 {
			if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
				if meta.EXIF == nil {
					meta.EXIF = append([]byte(nil), payload[6:]...)
				}
			} else if bytes.HasPrefix(payload, []byte("http://ns.adobe.com/xap/1.0/\x00")) {
				meta.XMP = append([]byte(nil), payload[len("http://ns.adobe.com/xap/1.0/\x00"):]...)
			}
		} else if marker == 0xE2 {
			if bytes.HasPrefix(payload, []byte("ICC_PROFILE\x00")) && len(payload) >= 14 {
				seq := int(payload[12])
				total := int(payload[13])
				if seq > 0 && total > 0 {
					iccCount = total
					iccParts[seq] = append([]byte(nil), payload[14:]...)
				}
			}
		} else if marker == 0xED {
			if bytes.HasPrefix(payload, []byte("Photoshop 3.0\x00")) {
				meta.IPTC = append([]byte(nil), payload...)
			}
		}
	}
	if iccCount > 0 && len(iccParts) == iccCount {
		var out bytes.Buffer
		for i := 1; i <= iccCount; i++ {
			out.Write(iccParts[i])
		}
		meta.ICC = out.Bytes()
	}
}

func parsePNGMetadata(data []byte, meta *Metadata) {
	if len(data) < 8 {
		return
	}
	pos := 8
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		start := pos + 8
		end := start + n
		if end+4 > len(data) || n < 0 {
			return
		}
		chunk := data[start:end]
		switch typ {
		case "iCCP":
			if idx := bytes.IndexByte(chunk, 0); idx > 0 && idx+2 <= len(chunk) && chunk[idx+1] == 0 {
				zr, err := zlib.NewReader(bytes.NewReader(chunk[idx+2:]))
				if err == nil {
					if raw, rerr := io.ReadAll(zr); rerr == nil {
						meta.ICC = raw
					}
					_ = zr.Close()
				}
			}
		case "eXIf":
			if meta.EXIF == nil {
				meta.EXIF = append([]byte(nil), chunk...)
			}
		case "iTXt":
			if xml, ok := extractXMPFromiTXt(chunk); ok {
				meta.XMP = xml
				break
			}
			meta.PNGText = append(meta.PNGText, PNGChunk{Type: typ, Data: append([]byte(nil), chunk...)})
		case "tEXt", "zTXt":
			meta.PNGText = append(meta.PNGText, PNGChunk{Type: typ, Data: append([]byte(nil), chunk...)})
		}
		pos = end + 4
		if typ == "IEND" {
			break
		}
	}
}

func extractXMPFromiTXt(chunk []byte) ([]byte, bool) {
	idx := bytes.IndexByte(chunk, 0)
	if idx <= 0 {
		return nil, false
	}
	keyword := string(chunk[:idx])
	if keyword != "XML:com.adobe.xmp" {
		return nil, false
	}
	rest := chunk[idx+1:]
	if len(rest) < 2 {
		return nil, false
	}
	compressed := rest[0]
	pos := 2
	langEnd := bytes.IndexByte(rest[pos:], 0)
	if langEnd < 0 {
		return nil, false
	}
	pos += langEnd + 1
	translatedEnd := bytes.IndexByte(rest[pos:], 0)
	if translatedEnd < 0 {
		return nil, false
	}
	pos += translatedEnd + 1
	text := rest[pos:]
	if compressed == 0 {
		return append([]byte(nil), text...), true
	}
	zr, err := zlib.NewReader(bytes.NewReader(text))
	if err != nil {
		return nil, false
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, false
	}
	return raw, true
}

func parseWebPMetadata(data []byte, meta *Metadata) {
	if len(data) < 12 {
		return
	}
	pos := 12
	for pos+8 <= len(data) {
		fourcc := string(data[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		start := pos + 8
		end := start + n
		if end > len(data) || n < 0 {
			return
		}
		chunk := data[start:end]
		switch fourcc {
		case "ICCP":
			meta.ICC = append([]byte(nil), chunk...)
		case "EXIF":
			raw := chunk
			if bytes.HasPrefix(raw, []byte("Exif\x00\x00")) {
				raw = raw[6:]
			}
			if meta.EXIF == nil {
				meta.EXIF = append([]byte(nil), raw...)
			}
		case "XMP ":
			meta.XMP = append([]byte(nil), chunk...)
		}
		pos = start + n
		if n%2 == 1 {
			pos++
		}
	}
}

// exifOrientation reads tag 0x0112 from an EXIF TIFF payload.
func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	off := int(bo.Uint32(tiff[4:8]))
	if off <= 0 || off+2 > len(tiff) {
		return 1
	}
	count := int(bo.Uint16(tiff[off : off+2]))
	entries := off + 2
	for i := 0; i < count; i++ {
		e := entries + i*12
		if e+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[e : e+2])
		if tag == 0x0112 {
			val := bo.Uint16(tiff[e+8 : e+10])
			if val >= 1 && val <= 8 {
				return int(val)
			}
			return 1
		}
	}
	return 1
}

// NormalizeEXIF returns a copy of tiff with Orientation reset to 1, pixel
// dimensions updated when present and the stale thumbnail IFD removed.
func NormalizeEXIF(tiff []byte, width, height int) []byte {
	out := append([]byte(nil), tiff...)
	if len(out) < 8 {
		return out
	}
	var bo binary.ByteOrder
	switch string(out[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return out
	}
	if bo.Uint16(out[2:4]) != 42 {
		return out
	}
	ifd0 := int(bo.Uint32(out[4:8]))
	if ifd0 <= 0 || ifd0+2 > len(out) {
		return out
	}
	count := int(bo.Uint16(out[ifd0 : ifd0+2]))
	entries := ifd0 + 2
	exifIFD := 0
	dimW := width
	dimH := height
	for i := 0; i < count; i++ {
		e := entries + i*12
		if e+12 > len(out) {
			return out
		}
		tag := bo.Uint16(out[e : e+2])
		typ := bo.Uint16(out[e+2 : e+4])
		cnt := bo.Uint32(out[e+4 : e+8])
		switch tag {
		case 0x0112:
			if typ == 3 && cnt >= 1 {
				bo.PutUint16(out[e+8:e+10], 1)
				out[e+10], out[e+11] = 0, 0
			} else if typ == 4 && cnt >= 1 {
				bo.PutUint32(out[e+8:e+12], 1)
			}
		case 0x8769:
			if typ == 4 && cnt >= 1 {
				exifIFD = int(bo.Uint32(out[e+8 : e+12]))
			}
		}
	}
	// Drop the IFD1 chain (thumbnail) referenced by IFD0's next pointer.
	nextPtr := entries + count*12
	if nextPtr+4 <= len(out) {
		bo.PutUint32(out[nextPtr:nextPtr+4], 0)
	}
	if exifIFD > 0 && exifIFD+2 <= len(out) {
		ecount := int(bo.Uint16(out[exifIFD : exifIFD+2]))
		efStart := exifIFD + 2
		for i := 0; i < ecount; i++ {
			e := efStart + i*12
			if e+12 > len(out) {
				break
			}
			tag := bo.Uint16(out[e : e+2])
			typ := bo.Uint16(out[e+2 : e+4])
			if tag != 0xA002 && tag != 0xA003 {
				continue
			}
			val := dimW
			if tag == 0xA003 {
				val = dimH
			}
			if val <= 0 {
				continue
			}
			switch typ {
			case 3:
				if val <= 0xFFFF {
					bo.PutUint16(out[e+8:e+10], uint16(val))
					out[e+10], out[e+11] = 0, 0
				}
			case 4:
				bo.PutUint32(out[e+8:e+12], uint32(val))
			}
		}
	}
	return out
}

// JPEG metadata segments.

const jpegXMPPrefix = "http://ns.adobe.com/xap/1.0/\x00"

func jpegExifSegment(tiff []byte) []byte {
	if len(tiff) == 0 {
		return nil
	}
	payload := append([]byte("Exif\x00\x00"), tiff...)
	return makeJPEGSegment(0xE1, payload)
}

func jpegXMPSegment(xmp []byte) []byte {
	if len(xmp) == 0 {
		return nil
	}
	payload := append([]byte(jpegXMPPrefix), xmp...)
	return makeJPEGSegment(0xE1, payload)
}

func jpegIPTCSegment(iptc []byte) []byte {
	if len(iptc) == 0 {
		return nil
	}
	return makeJPEGSegment(0xED, iptc)
}

func jpegICCSegments(profile []byte) []byte {
	if len(profile) == 0 {
		return nil
	}
	const maxChunk = 65519
	total := (len(profile) + maxChunk - 1) / maxChunk
	if total > 255 {
		return nil
	}
	var out bytes.Buffer
	for i := 0; i < total; i++ {
		end := (i + 1) * maxChunk
		if end > len(profile) {
			end = len(profile)
		}
		payload := make([]byte, 14, 14+(end-i*maxChunk))
		copy(payload, "ICC_PROFILE\x00")
		payload[12] = byte(i + 1)
		payload[13] = byte(total)
		payload = append(payload, profile[i*maxChunk:end]...)
		out.Write(makeJPEGSegment(0xE2, payload))
	}
	return out.Bytes()
}

func makeJPEGSegment(marker byte, payload []byte) []byte {
	if len(payload)+2 > 0xFFFF {
		return nil
	}
	seg := make([]byte, 4+len(payload))
	seg[0], seg[1] = 0xFF, marker
	binary.BigEndian.PutUint16(seg[2:4], uint16(len(payload)+2))
	copy(seg[4:], payload)
	return seg
}

// PNG chunk helpers.

func makePNGChunk(typ string, data []byte) []byte {
	out := make([]byte, 8+len(data)+4)
	binary.BigEndian.PutUint32(out[0:4], uint32(len(data)))
	copy(out[4:8], typ)
	copy(out[8:8+len(data)], data)
	crc := crc32IEEE(out[4 : 8+len(data)])
	binary.BigEndian.PutUint32(out[8+len(data):], crc)
	return out
}

func makePNGiCCP(profile []byte) []byte {
	if len(profile) == 0 {
		return nil
	}
	var buf bytes.Buffer
	buf.WriteString("ICC Profile")
	buf.WriteByte(0)
	buf.WriteByte(0) // zlib compression method
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(profile)
	_ = zw.Close()
	return makePNGChunk("iCCP", buf.Bytes())
}

func crc32IEEE(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

// PNG metadata chunks for output.
func pngMetadataChunks(meta Metadata, keep bool, width, height int) [][]byte {
	var chunks [][]byte
	if icc := makePNGiCCP(meta.ICC); icc != nil {
		chunks = append(chunks, icc)
	}
	if !keep {
		return chunks
	}
	if len(meta.EXIF) > 0 {
		tiff := NormalizeEXIF(meta.EXIF, width, height)
		chunks = append(chunks, makePNGChunk("eXIf", tiff))
	}
	if len(meta.PNGText) > 0 {
		for _, c := range meta.PNGText {
			if c.Type == "tEXt" || c.Type == "zTXt" || c.Type == "iTXt" {
				chunks = append(chunks, makePNGChunk(c.Type, c.Data))
			}
		}
	}
	if len(meta.XMP) > 0 {
		var buf bytes.Buffer
		buf.WriteString("XML:com.adobe.xmp")
		buf.WriteByte(0)
		buf.WriteByte(0) // uncompressed
		buf.WriteByte(0) // compression method
		buf.WriteByte(0) // empty language tag
		buf.WriteByte(0) // empty translated keyword
		buf.Write(meta.XMP)
		chunks = append(chunks, makePNGChunk("iTXt", buf.Bytes()))
	}
	return chunks
}

// WebP container metadata rebuild.

func webpMetadataFlags(meta Metadata, keep bool, alpha bool) byte {
	var flags byte
	if alpha {
		flags |= 0x10
	}
	if len(meta.ICC) > 0 {
		flags |= 0x20
	}
	if keep {
		if len(meta.EXIF) > 0 {
			flags |= 0x08
		}
		if len(meta.XMP) > 0 {
			flags |= 0x04
		}
	}
	return flags
}

func makeRIFFChunk(fourcc string, data []byte) []byte {
	out := make([]byte, 8+len(data)+len(data)%2)
	copy(out[0:4], fourcc)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(data)))
	copy(out[8:], data)
	return out
}

// webpWithMetadata wraps a simple WebP bitstream with an extended VP8X header
// and ICC/EXIF/XMP chunks. It streams the payload chunks without buffering the
// entire bitstream.
func webpWithMetadata(w io.Writer, data []byte, meta Metadata, keep bool, width, height int, alpha bool) error {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return ErrInvalidImage
	}
	type riffChunk struct {
		fourcc string
		data   []byte
	}
	var imageChunks []riffChunk
	pos := 12
	for pos+8 <= len(data) {
		fourcc := string(data[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		start := pos + 8
		end := start + n
		if end > len(data) {
			break
		}
		switch fourcc {
		case "VP8X", "ICCP", "EXIF", "XMP ", "ANIM", "ANMF":
			// dropped and rebuilt below
		default:
			imageChunks = append(imageChunks, riffChunk{fourcc: fourcc, data: data[start:end]})
		}
		pos = start + n
		if n%2 == 1 {
			pos++
		}
	}
	flags := webpMetadataFlags(meta, keep, alpha)
	var ext bytes.Buffer
	vp8x := make([]byte, 10)
	vp8x[0] = flags
	if width > 0 {
		vp8x[4] = byte(width - 1)
		vp8x[5] = byte((width - 1) >> 8)
		vp8x[6] = byte((width - 1) >> 16)
	}
	if height > 0 {
		vp8x[7] = byte(height - 1)
		vp8x[8] = byte((height - 1) >> 8)
		vp8x[9] = byte((height - 1) >> 16)
	}
	parts := [][]byte{makeRIFFChunk("VP8X", vp8x)}
	for _, c := range imageChunks {
		if c.fourcc == "VP8 " || c.fourcc == "VP8L" || c.fourcc == "ALPH" {
			parts = append(parts, makeRIFFChunk(c.fourcc, c.data))
		}
	}
	if len(meta.ICC) > 0 {
		parts = append(parts, makeRIFFChunk("ICCP", meta.ICC))
	}
	if keep {
		if len(meta.EXIF) > 0 {
			tiff := NormalizeEXIF(meta.EXIF, width, height)
			payload := append([]byte("Exif\x00\x00"), tiff...)
			parts = append(parts, makeRIFFChunk("EXIF", payload))
		}
		if len(meta.XMP) > 0 {
			parts = append(parts, makeRIFFChunk("XMP ", meta.XMP))
		}
	}
	for _, p := range parts {
		ext.Write(p)
	}
	total := 4 + ext.Len()
	header := make([]byte, 12)
	copy(header[0:4], "RIFF")
	binary.LittleEndian.PutUint32(header[4:8], uint32(total))
	copy(header[8:12], "WEBP")
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(ext.Bytes())
	return err
}
