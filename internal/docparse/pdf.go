package docparse

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
)

// The PDF reader intentionally has zero external dependencies: it parses the
// object graph, follows the cross-reference chain (tables and streams),
// decompresses FlateDecode streams, and decodes text operators (Tj/TJ/'/")
// through per-font ToUnicode CMaps so CJK PDFs come out readable.

type pdfKind uint8

const (
	pdfNull pdfKind = iota
	pdfBool
	pdfNumber
	pdfName
	pdfString
	pdfArray
	pdfDict
	pdfRef
	pdfOp
)

type pdfObj struct {
	kind   pdfKind
	num    float64
	isInt  bool
	ival   int64
	boolv  bool
	name   string
	str    []byte
	arr    []*pdfObj
	dict   map[string]*pdfObj
	refNum int
	refGen int
	op     string
}

func (o *pdfObj) asInt() (int64, bool) {
	if o == nil {
		return 0, false
	}
	switch o.kind {
	case pdfNumber:
		if o.isInt {
			return o.ival, true
		}
		return int64(o.num), true
	}
	return 0, false
}

func (o *pdfObj) asFloat() (float64, bool) {
	if o == nil {
		return 0, false
	}
	switch o.kind {
	case pdfNumber:
		if o.isInt {
			return float64(o.ival), true
		}
		return o.num, true
	}
	return 0, false
}

type pdfXrefEntry struct {
	kind      uint8 // 0 free, 1 uncompressed, 2 compressed
	offset    int64
	gen       int
	streamObj int
	index     int
}

type pdfDocument struct {
	data []byte

	xref      map[int]pdfXrefEntry
	xrefReady bool

	found     map[int]int64 // fallback full-scan offsets (object header offset)
	objCache  map[int]*pdfObj
	streamRaw map[int][]byte
	strCache  map[int][]byte
	objStms   map[int]*pdfObjStream

	rootRef *pdfObj

	maxObjectReads int
	objectReads    int
}

type pdfObjStream struct {
	offsets map[int]int
	data    []byte
}

func newPDFDocument(data []byte) *pdfDocument {
	return &pdfDocument{
		data:           data,
		xref:           map[int]pdfXrefEntry{},
		found:          map[int]int64{},
		objCache:       map[int]*pdfObj{},
		streamRaw:      map[int][]byte{},
		strCache:       map[int][]byte{},
		objStms:        map[int]*pdfObjStream{},
		maxObjectReads: 200000,
	}
}

// ---------------------------------------------------------------------------
// Lexer / object parser
// ---------------------------------------------------------------------------

type pdfLexer struct {
	data  []byte
	pos   int
	depth int
}

func newPDFLexer(data []byte, pos int) *pdfLexer {
	return &pdfLexer{data: data, pos: pos}
}

func isPDFWhitespace(c byte) bool {
	switch c {
	case 0, '\t', '\n', '\f', '\r', ' ':
		return true
	}
	return false
}

func isPDFDelim(c byte) bool {
	switch c {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (l *pdfLexer) skipSpace() {
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if isPDFWhitespace(c) {
			l.pos++
			continue
		}
		if c == '%' {
			for l.pos < len(l.data) && l.data[l.pos] != '\n' && l.data[l.pos] != '\r' {
				l.pos++
			}
			continue
		}
		break
	}
}

func (l *pdfLexer) peek() byte {
	if l.pos >= len(l.data) {
		return 0
	}
	return l.data[l.pos]
}

func (l *pdfLexer) hasPrefix(s string) bool {
	return bytes.HasPrefix(l.data[l.pos:], []byte(s))
}

// parseObj parses the next complete object, returning an operator token for
// bare keywords so content-stream processing can drive the same lexer.
func (l *pdfLexer) parseObj() (*pdfObj, error) {
	l.skipSpace()
	if l.pos >= len(l.data) {
		return nil, io.EOF
	}
	if l.depth > 64 {
		return nil, errors.New("pdf: object nesting too deep")
	}
	c := l.data[l.pos]
	switch c {
	case '<':
		if l.pos+1 < len(l.data) && l.data[l.pos+1] == '<' {
			return l.parseDict()
		}
		return l.parseHexString()
	case '(':
		return l.parseLiteralString()
	case '[':
		return l.parseArray()
	case '/':
		return l.parseName()
	case ']', '>', ')', '}':
		// Stray delimiter: emit an op so callers can stop safely.
		l.pos++
		return &pdfObj{kind: pdfOp, op: string(c)}, nil
	}
	if c == '+' || c == '-' || c == '.' || (c >= '0' && c <= '9') {
		return l.parseNumberOrRef()
	}
	return l.parseKeyword()
}

func (l *pdfLexer) parseKeyword() (*pdfObj, error) {
	start := l.pos
	for l.pos < len(l.data) && !isPDFWhitespace(l.data[l.pos]) && !isPDFDelim(l.data[l.pos]) {
		l.pos++
	}
	word := string(l.data[start:l.pos])
	switch word {
	case "":
		return nil, errors.New("pdf: empty keyword")
	case "true":
		return &pdfObj{kind: pdfBool, boolv: true}, nil
	case "false":
		return &pdfObj{kind: pdfBool, boolv: false}, nil
	case "null":
		return &pdfObj{kind: pdfNull}, nil
	}
	return &pdfObj{kind: pdfOp, op: word}, nil
}

func (l *pdfLexer) parseNumberOrRef() (*pdfObj, error) {
	start := l.pos
	if l.data[l.pos] == '+' || l.data[l.pos] == '-' {
		l.pos++
	}
	seenDot := false
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if c >= '0' && c <= '9' {
			l.pos++
			continue
		}
		if c == '.' && !seenDot {
			seenDot = true
			l.pos++
			continue
		}
		break
	}
	text := string(l.data[start:l.pos])
	if text == "" || text == "-" || text == "+" || text == "." {
		return &pdfObj{kind: pdfOp, op: text}, nil
	}
	if !seenDot {
		if i, err := strconv.ParseInt(text, 10, 64); err == nil {
			// Look ahead for "G R" to detect an indirect reference.
			save := l.pos
			l.skipSpace()
			genStart := l.pos
			for l.pos < len(l.data) && l.data[l.pos] >= '0' && l.data[l.pos] <= '9' {
				l.pos++
			}
			genText := string(l.data[genStart:l.pos])
			if genText != "" && i >= 0 {
				l.skipSpace()
				if l.pos < len(l.data) && l.data[l.pos] == 'R' &&
					(l.pos+1 >= len(l.data) || isPDFWhitespace(l.data[l.pos+1]) || isPDFDelim(l.data[l.pos+1])) {
					gen, _ := strconv.Atoi(genText)
					l.pos++
					return &pdfObj{kind: pdfRef, refNum: int(i), refGen: gen}, nil
				}
			}
			l.pos = save
			return &pdfObj{kind: pdfNumber, num: float64(i), isInt: true, ival: i}, nil
		}
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return &pdfObj{kind: pdfOp, op: text}, nil
	}
	return &pdfObj{kind: pdfNumber, num: f}, nil
}

func (l *pdfLexer) parseName() (*pdfObj, error) {
	l.pos++ // '/'
	var sb strings.Builder
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		if isPDFWhitespace(c) || isPDFDelim(c) {
			break
		}
		if c == '#' && l.pos+2 < len(l.data) {
			if v, err := strconv.ParseUint(string(l.data[l.pos+1:l.pos+3]), 16, 8); err == nil {
				sb.WriteByte(byte(v))
				l.pos += 3
				continue
			}
		}
		sb.WriteByte(c)
		l.pos++
	}
	return &pdfObj{kind: pdfName, name: sb.String()}, nil
}

func (l *pdfLexer) parseLiteralString() (*pdfObj, error) {
	l.pos++ // '('
	var buf []byte
	depth := 1
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		switch c {
		case '\\':
			l.pos++
			if l.pos >= len(l.data) {
				return &pdfObj{kind: pdfString, str: buf}, nil
			}
			esc := l.data[l.pos]
			switch esc {
			case 'n':
				buf = append(buf, '\n')
				l.pos++
			case 'r':
				buf = append(buf, '\r')
				l.pos++
			case 't':
				buf = append(buf, '\t')
				l.pos++
			case 'b':
				buf = append(buf, '\b')
				l.pos++
			case 'f':
				buf = append(buf, '\f')
				l.pos++
			case '(', ')', '\\':
				buf = append(buf, esc)
				l.pos++
			case '\r':
				l.pos++
				if l.pos < len(l.data) && l.data[l.pos] == '\n' {
					l.pos++
				}
			case '\n':
				l.pos++
			default:
				if esc >= '0' && esc <= '7' {
					val := 0
					for i := 0; i < 3 && l.pos < len(l.data); i++ {
						ch := l.data[l.pos]
						if ch < '0' || ch > '7' {
							break
						}
						val = val*8 + int(ch-'0')
						l.pos++
					}
					buf = append(buf, byte(val))
				} else {
					buf = append(buf, esc)
					l.pos++
				}
			}
		case '(':
			depth++
			buf = append(buf, c)
			l.pos++
		case ')':
			depth--
			l.pos++
			if depth == 0 {
				return &pdfObj{kind: pdfString, str: buf}, nil
			}
			buf = append(buf, c)
		case '\r':
			// Normalize bare CR / CRLF inside strings to LF.
			buf = append(buf, '\n')
			l.pos++
			if l.pos < len(l.data) && l.data[l.pos] == '\n' {
				l.pos++
			}
		default:
			buf = append(buf, c)
			l.pos++
		}
	}
	return &pdfObj{kind: pdfString, str: buf}, nil
}

func (l *pdfLexer) parseHexString() (*pdfObj, error) {
	l.pos++ // '<'
	var out []byte
	var hi byte
	haveHi := false
	for l.pos < len(l.data) {
		c := l.data[l.pos]
		l.pos++
		if c == '>' {
			break
		}
		if isPDFWhitespace(c) {
			continue
		}
		v, ok := hexVal(c)
		if !ok {
			continue
		}
		if !haveHi {
			hi = v
			haveHi = true
		} else {
			out = append(out, hi<<4|v)
			haveHi = false
		}
	}
	if haveHi {
		out = append(out, hi<<4)
	}
	return &pdfObj{kind: pdfString, str: out}, nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func (l *pdfLexer) parseArray() (*pdfObj, error) {
	l.pos++ // '['
	l.depth++
	defer func() { l.depth-- }()
	arr := make([]*pdfObj, 0, 8)
	for {
		l.skipSpace()
		if l.pos >= len(l.data) {
			return &pdfObj{kind: pdfArray, arr: arr}, nil
		}
		if l.data[l.pos] == ']' {
			l.pos++
			return &pdfObj{kind: pdfArray, arr: arr}, nil
		}
		v, err := l.parseObj()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return &pdfObj{kind: pdfArray, arr: arr}, nil
			}
			return nil, err
		}
		arr = append(arr, v)
	}
}

func (l *pdfLexer) parseDict() (*pdfObj, error) {
	l.pos += 2 // '<<'
	l.depth++
	defer func() { l.depth-- }()
	dict := make(map[string]*pdfObj, 8)
	for {
		l.skipSpace()
		if l.pos >= len(l.data) {
			return &pdfObj{kind: pdfDict, dict: dict}, nil
		}
		if l.hasPrefix(">>") {
			l.pos += 2
			return &pdfObj{kind: pdfDict, dict: dict}, nil
		}
		key, err := l.parseObj()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return &pdfObj{kind: pdfDict, dict: dict}, nil
			}
			return nil, err
		}
		if key.kind != pdfName {
			// Skip malformed key and continue.
			continue
		}
		l.skipSpace()
		if l.pos >= len(l.data) || l.hasPrefix(">>") {
			dict[key.name] = &pdfObj{kind: pdfNull}
			continue
		}
		val, err := l.parseObj()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return &pdfObj{kind: pdfDict, dict: dict}, nil
			}
			return nil, err
		}
		dict[key.name] = val
	}
}

// ---------------------------------------------------------------------------
// Cross-reference & object lookup
// ---------------------------------------------------------------------------

func (f *pdfDocument) prepare() {
	if f.xrefReady {
		return
	}
	f.xrefReady = true
	f.parseXrefChain()
	f.scanObjectHeaders()
}

// scanObjectHeaders records the offset of every "N G obj" header as a fallback
// and to fill gaps the xref chain could not resolve (e.g. damaged xref).
func (f *pdfDocument) scanObjectHeaders() {
	data := f.data
	for i := 0; i < len(data); {
		idx := bytes.Index(data[i:], []byte("obj"))
		if idx < 0 {
			return
		}
		end := i + idx + 3
		// Walk backwards over "N G " then whitespace.
		j := i + idx
		for j > 0 && isPDFWhitespace(data[j-1]) {
			j--
		}
		genEnd := j
		for j > 0 && data[j-1] >= '0' && data[j-1] <= '9' {
			j--
		}
		genStart := j
		for j > 0 && isPDFWhitespace(data[j-1]) {
			j--
		}
		numEnd := j
		for j > 0 && data[j-1] >= '0' && data[j-1] <= '9' {
			j--
		}
		numStart := j
		if numStart < numEnd && genStart < genEnd {
			if num, err := strconv.Atoi(string(data[numStart:numEnd])); err == nil {
				if _, err := strconv.Atoi(string(data[genStart:genEnd])); err == nil {
					if _, exists := f.found[num]; !exists || f.found[num] < int64(numStart) {
						f.found[num] = int64(numStart)
					}
				}
			}
		}
		i = end
	}
}

func (f *pdfDocument) parseXrefChain() {
	idx := bytes.LastIndex(f.data, []byte("startxref"))
	if idx < 0 {
		return
	}
	lex := newPDFLexer(f.data, idx+len("startxref"))
	obj, err := lex.parseObj()
	if err != nil {
		return
	}
	offset, ok := obj.asInt()
	if !ok {
		return
	}
	seen := map[int64]bool{}
	rootFound := false
	for i := 0; i < 64 && offset > 0; i++ {
		if seen[offset] {
			break
		}
		seen[offset] = true
		if offset >= int64(len(f.data)) {
			break
		}
		pos := int(offset)
		lex := newPDFLexer(f.data, pos)
		lex.skipSpace()
		if lex.hasPrefix("xref") {
			next, root := f.parseXrefTable(pos)
			if !rootFound && root != nil {
				f.rootRef = root
				rootFound = true
			}
			offset = next
			continue
		}
		entry, trailer, err := f.parseXrefStreamAt(pos)
		if err != nil || entry == nil {
			break
		}
		// The xref stream object itself is an ordinary uncompressed object.
		if _, exists := f.xref[entry.objNum]; !exists {
			f.xref[entry.objNum] = pdfXrefEntry{kind: 1, offset: int64(pos)}
		}
		if !rootFound {
			if root := trailer["Root"]; root != nil && root.kind == pdfRef {
				f.rootRef = root
				rootFound = true
			}
		}
		if prev, ok := trailer["Prev"].asInt(); ok && prev != int64(pos) {
			offset = prev
		} else {
			break
		}
	}
}

// parseXrefTable parses a traditional xref table at pos, storing entries and
// returning the /Prev offset (if any).
func (f *pdfDocument) parseXrefTable(pos int) (int64, *pdfObj) {
	lex := newPDFLexer(f.data, pos+len("xref"))
	// Subsection header: <start> <count>; then 20-byte entries.
	for {
		lex.skipSpace()
		if lex.hasPrefix("trailer") {
			lex.pos += len("trailer")
			trailer, err := lex.parseObj()
			if err != nil || trailer == nil || trailer.kind != pdfDict {
				return 0, nil
			}
			var prev int64
			if p, ok := trailer.dict["Prev"].asInt(); ok {
				prev = p
			}
			return prev, trailer
		}
		startObj, err := lex.parseObj()
		if err != nil || startObj == nil || startObj.kind != pdfNumber || !startObj.isInt {
			return 0, nil
		}
		countObj, err := lex.parseObj()
		if err != nil || countObj == nil || countObj.kind != pdfNumber || !countObj.isInt {
			return 0, nil
		}
		start := int(startObj.ival)
		count := int(countObj.ival)
		if count < 0 || count > 5_000_000 {
			return 0, nil
		}
		for n := 0; n < count; n++ {
			lex.skipSpace()
			offObj, err := lex.parseObj()
			if err != nil || offObj == nil {
				return 0, nil
			}
			genObj, err := lex.parseObj()
			if err != nil || genObj == nil {
				return 0, nil
			}
			kindObj, err := lex.parseObj()
			if err != nil || kindObj == nil || kindObj.kind != pdfOp {
				return 0, nil
			}
			objNum := start + n
			offset, _ := offObj.asInt()
			gen, _ := genObj.asInt()
			if kindObj.op == "n" && offset > 0 {
				if _, exists := f.xref[objNum]; !exists {
					f.xref[objNum] = pdfXrefEntry{kind: 1, offset: offset, gen: int(gen)}
				}
			}
		}
	}
}

type xrefStreamHeader struct {
	objNum int
}

// parseXrefStreamAt parses an xref stream object at pos.
func (f *pdfDocument) parseXrefStreamAt(pos int) (*xrefStreamHeader, map[string]*pdfObj, error) {
	lex := newPDFLexer(f.data, pos)
	numObj, err := lex.parseObj()
	if err != nil || numObj == nil || numObj.kind != pdfNumber {
		return nil, nil, errors.New("pdf: xref stream header missing")
	}
	genObj, err := lex.parseObj()
	if err != nil || genObj == nil || genObj.kind != pdfNumber {
		return nil, nil, errors.New("pdf: xref stream gen missing")
	}
	header, err := lex.parseObj()
	if err != nil || header == nil || header.kind != pdfOp || header.op != "obj" {
		return nil, nil, errors.New("pdf: xref stream obj keyword missing")
	}
	dict, err := lex.parseObj()
	if err != nil || dict == nil || dict.kind != pdfDict {
		return nil, nil, errors.New("pdf: xref stream dict missing")
	}
	objNum := int(numObj.ival)
	data, err := f.decodeStreamAt(pos, dict)
	if err != nil {
		return nil, nil, err
	}
	f.strCache[objNum] = data

	wArr := dict.dict["W"]
	if wArr == nil || wArr.kind != pdfArray || len(wArr.arr) != 3 {
		return nil, nil, errors.New("pdf: xref stream W invalid")
	}
	var w [3]int
	for i := 0; i < 3; i++ {
		v, ok := wArr.arr[i].asInt()
		if !ok || v < 0 || v > 8 {
			return nil, nil, errors.New("pdf: xref stream W width invalid")
		}
		w[i] = int(v)
	}
	size, _ := dict.dict["Size"].asInt()
	var indices [][2]int
	if idxArr := dict.dict["Index"]; idxArr != nil && idxArr.kind == pdfArray {
		for i := 0; i+1 < len(idxArr.arr); i += 2 {
			start, _ := idxArr.arr[i].asInt()
			count, _ := idxArr.arr[i+1].asInt()
			indices = append(indices, [2]int{int(start), int(count)})
		}
	} else {
		indices = append(indices, [2]int{0, int(size)})
	}
	rowLen := w[0] + w[1] + w[2]
	if rowLen <= 0 {
		return nil, nil, errors.New("pdf: xref stream row length invalid")
	}
	readField := func(row []byte, off, width int) int64 {
		var v int64
		for i := 0; i < width; i++ {
			v = v<<8 | int64(row[off+i])
		}
		return v
	}
	cur := 0
	for _, span := range indices {
		start, count := span[0], span[1]
		if count < 0 {
			continue
		}
		for n := 0; n < count; n++ {
			if cur+rowLen > len(data) {
				break
			}
			row := data[cur : cur+rowLen]
			cur += rowLen
			typ := int64(1)
			if w[0] > 0 {
				typ = readField(row, 0, w[0])
			}
			f2 := readField(row, w[0], w[1])
			f3 := readField(row, w[0]+w[1], w[2])
			objNum := start + n
			entry := pdfXrefEntry{}
			switch typ {
			case 0:
				continue
			case 1:
				entry.kind = 1
				entry.offset = f2
				entry.gen = int(f3)
			case 2:
				entry.kind = 2
				entry.streamObj = int(f2)
				entry.index = int(f3)
			default:
				continue
			}
			if _, exists := f.xref[objNum]; !exists {
				f.xref[objNum] = entry
			}
		}
	}
	return &xrefStreamHeader{objNum: objNum}, dict.dict, nil
}

// objectAtOffset parses a "N G obj ... endobj" object starting at header
// offset. Pass expectNum >= 0 to reject an offset that points at a different
// object (e.g. a stale xref entry); pass -1 to accept any object number. It
// returns the value and the parsed object number; stream contents are decoded
// on demand.
func (f *pdfDocument) objectAtOffset(offset int64, expectNum int) (*pdfObj, int, error) {
	if offset < 0 || offset >= int64(len(f.data)) {
		return nil, 0, errors.New("pdf: object offset out of range")
	}
	lex := newPDFLexer(f.data, int(offset))
	numObj, err := lex.parseObj()
	if err != nil || numObj == nil || numObj.kind != pdfNumber || !numObj.isInt {
		return nil, 0, errors.New("pdf: invalid object header")
	}
	// A stale xref offset that lands on a different object must not populate
	// the wrong cache slot.
	if expectNum >= 0 && int(numObj.ival) != expectNum {
		return nil, 0, fmt.Errorf("pdf: object %d header mismatch (found %d)", expectNum, int(numObj.ival))
	}
	if _, err := lex.parseObj(); err != nil { // generation
		return nil, 0, err
	}
	kw, err := lex.parseObj()
	if err != nil || kw == nil || kw.kind != pdfOp || kw.op != "obj" {
		return nil, 0, errors.New("pdf: missing obj keyword")
	}
	val, err := lex.parseObj()
	if err != nil {
		if errors.Is(err, io.EOF) {
			val = &pdfObj{kind: pdfNull}
		} else {
			return nil, 0, err
		}
	}
	return val, int(numObj.ival), nil
}

// resolve follows indirect references until a direct object is reached.
func (f *pdfDocument) resolve(o *pdfObj) *pdfObj {
	for depth := 0; o != nil && o.kind == pdfRef && depth < 32; depth++ {
		o = f.object(o.refNum)
	}
	return o
}

func (f *pdfDocument) dictGet(d *pdfObj, key string) *pdfObj {
	d = f.resolve(d)
	if d == nil || d.kind != pdfDict {
		return nil
	}
	return d.dict[key]
}

func (f *pdfDocument) dictGetResolved(d *pdfObj, key string) *pdfObj {
	return f.resolve(f.dictGet(d, key))
}

// object returns a parsed object by number.
func (f *pdfDocument) object(num int) *pdfObj {
	f.prepare()
	if o, ok := f.objCache[num]; ok {
		return o
	}
	f.objectReads++
	if f.objectReads > f.maxObjectReads {
		return nil
	}
	// Sentinel to stop recursion on cycles.
	f.objCache[num] = nil

	if entry, ok := f.xref[num]; ok {
		switch entry.kind {
		case 1:
			if v, _, err := f.objectAtOffset(entry.offset, num); err == nil {
				f.objCache[num] = v
				return v
			}
		case 2:
			if v := f.compressedObject(entry.streamObj, entry.index); v != nil {
				f.objCache[num] = v
				return v
			}
		}
	}
	if off, ok := f.found[num]; ok {
		if v, _, err := f.objectAtOffset(off, num); err == nil {
			f.objCache[num] = v
			return v
		}
	}
	return nil
}

// compressedObject extracts object index from an object stream.
func (f *pdfDocument) compressedObject(streamObj, index int) *pdfObj {
	stm := f.loadObjectStream(streamObj)
	if stm == nil {
		return nil
	}
	// Find the object number at position index.
	ordered := make([]int, 0, len(stm.offsets))
	for num := range stm.offsets {
		ordered = append(ordered, num)
	}
	sort.Ints(ordered)
	if index < 0 || index >= len(ordered) {
		return nil
	}
	off, ok := stm.offsets[ordered[index]]
	if !ok || off < 0 || off >= len(stm.data) {
		return nil
	}
	lex := newPDFLexer(stm.data, off)
	v, err := lex.parseObj()
	if err != nil {
		return nil
	}
	return v
}

func (f *pdfDocument) loadObjectStream(streamObj int) *pdfObjStream {
	if s, ok := f.objStms[streamObj]; ok {
		return s
	}
	f.objStms[streamObj] = nil
	dict := f.object(streamObj)
	dict = f.resolve(dict)
	if dict == nil || dict.kind != pdfDict {
		return nil
	}
	data, err := f.streamData(streamObj, dict)
	if err != nil {
		return nil
	}
	nVal, _ := f.dictGet(dict, "N").asInt()
	firstVal, _ := f.dictGet(dict, "First").asInt()
	if nVal <= 0 || firstVal < 0 || firstVal > int64(len(data)) {
		return nil
	}
	lex := newPDFLexer(data, 0)
	offsets := make(map[int]int, nVal)
	for i := int64(0); i < nVal; i++ {
		numObj, err := lex.parseObj()
		if err != nil || numObj == nil || numObj.kind != pdfNumber {
			break
		}
		offObj, err := lex.parseObj()
		if err != nil || offObj == nil || offObj.kind != pdfNumber {
			break
		}
		offsets[int(numObj.ival)] = int(firstVal) + int(offObj.ival)
	}
	if len(offsets) == 0 {
		return nil
	}
	stm := &pdfObjStream{offsets: offsets, data: data}
	f.objStms[streamObj] = stm
	return stm
}

// streamData decodes the stream belonging to object num whose parsed dict is
// provided.
func (f *pdfDocument) streamData(num int, dict *pdfObj) ([]byte, error) {
	if data, ok := f.strCache[num]; ok {
		return data, nil
	}
	if raw, ok := f.streamRaw[num]; ok {
		return raw, nil
	}
	// Locate the object body and its "stream" keyword.
	var offset int64 = -1
	if entry, ok := f.xref[num]; ok && entry.kind == 1 {
		offset = entry.offset
	} else if off, ok := f.found[num]; ok {
		offset = off
	}
	if offset < 0 {
		return nil, errors.New("pdf: stream object not found")
	}
	data, err := f.decodeStreamAt(int(offset), dict)
	if err != nil {
		return nil, err
	}
	f.strCache[num] = data
	return data, nil
}

// decodeStreamAt reads the raw stream bytes at the object offset and applies
// FlateDecode (and PNG predictors for xref streams).
func (f *pdfDocument) decodeStreamAt(offset int, dict *pdfObj) ([]byte, error) {
	if dict == nil || dict.kind != pdfDict {
		return nil, errors.New("pdf: stream dict missing")
	}
	lex := newPDFLexer(f.data, offset)
	// Skip "N G obj" + value.
	if _, err := lex.parseObj(); err != nil {
		return nil, err
	}
	if _, err := lex.parseObj(); err != nil {
		return nil, err
	}
	if kw, err := lex.parseObj(); err != nil || kw == nil || kw.op != "obj" {
		return nil, errors.New("pdf: object header invalid")
	}
	if _, err := lex.parseObj(); err != nil {
		return nil, err
	}
	lex.skipSpace()
	if !lex.hasPrefix("stream") {
		return nil, errors.New("pdf: missing stream keyword")
	}
	lex.pos += len("stream")
	if lex.pos < len(f.data) && f.data[lex.pos] == '\r' {
		lex.pos++
	}
	if lex.pos < len(f.data) && f.data[lex.pos] == '\n' {
		lex.pos++
	}
	start := lex.pos

	var raw []byte
	if length, ok := f.streamLength(dict, start); ok && length >= 0 && start+int(length) <= len(f.data) {
		raw = f.data[start : start+int(length)]
		// Trim a trailing EOL preceding endstream.
		raw = bytes.TrimSuffix(raw, []byte("\r\n"))
		raw = bytes.TrimSuffix(raw, []byte("\n"))
	} else {
		end := bytes.Index(f.data[start:], []byte("endstream"))
		if end < 0 {
			raw = f.data[start:]
		} else {
			raw = f.data[start : start+end]
			raw = bytes.TrimSuffix(raw, []byte("\r\n"))
			raw = bytes.TrimSuffix(raw, []byte("\n"))
		}
	}

	decoded, err := f.applyFilters(raw, dict)
	if err != nil {
		return nil, err
	}
	return decoded, nil
}

func (f *pdfDocument) streamLength(dict *pdfObj, streamStart int) (int64, bool) {
	lenObj := dict.dict["Length"]
	if lenObj == nil {
		return 0, false
	}
	if lenObj.kind == pdfRef {
		lenObj = f.object(lenObj.refNum)
	}
	if lenObj == nil || lenObj.kind != pdfNumber {
		return 0, false
	}
	v, ok := lenObj.asInt()
	if !ok || v < 0 {
		return 0, false
	}
	return v, true
}

func (f *pdfDocument) applyFilters(raw []byte, dict *pdfObj) ([]byte, error) {
	filter := f.resolve(dict.dict["Filter"])
	if filter == nil || filter.kind == pdfNull {
		return raw, nil
	}
	var names []string
	switch filter.kind {
	case pdfName:
		names = []string{filter.name}
	case pdfArray:
		for _, item := range filter.arr {
			item = f.resolve(item)
			if item != nil && item.kind == pdfName {
				names = append(names, item.name)
			}
		}
	}
	out := raw
	parms := f.resolve(dict.dict["DecodeParms"])
	for i, name := range names {
		switch name {
		case "FlateDecode", "Fl":
			var err error
			out, err = inflateBytes(out)
			if err != nil {
				return nil, err
			}
			var parm *pdfObj
			if parms != nil {
				if parms.kind == pdfArray {
					if i < len(parms.arr) {
						parm = f.resolve(parms.arr[i])
					}
				} else {
					parm = parms
				}
			}
			if parm != nil && parm.kind == pdfDict {
				pred, _ := f.dictGet(parm, "Predictor").asInt()
				columns, _ := f.dictGet(parm, "Columns").asInt()
				if pred >= 10 && columns > 0 {
					out = decodePNGPredictor(out, int(columns))
				}
			}
		default:
			// Unknown filter: return the raw stream rather than failing hard.
			return raw, nil
		}
	}
	return out, nil
}

func inflateBytes(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
		defer zr.Close()
		if out, err := io.ReadAll(io.LimitReader(zr, maxPDFFileBytes)); err == nil {
			return out, nil
		}
	}
	fr := flate.NewReader(bytes.NewReader(raw))
	defer fr.Close()
	out, err := io.ReadAll(io.LimitReader(fr, maxPDFFileBytes))
	if err != nil {
		return nil, fmt.Errorf("pdf: flate decode failed: %w", err)
	}
	return out, nil
}

// decodePNGPredictor reverses PNG row predictors (as used by xref streams).
func decodePNGPredictor(data []byte, columns int) []byte {
	rowLen := columns + 1
	if columns <= 0 || rowLen <= 1 {
		return data
	}
	out := make([]byte, 0, len(data))
	prev := make([]byte, columns)
	for off := 0; off+1 <= len(data); off += rowLen {
		end := off + rowLen
		if end > len(data) {
			end = len(data)
		}
		predType := data[off]
		row := make([]byte, columns)
		copy(row, data[off+1:end])
		switch predType {
		case 1: // Sub
			for i := 1; i < columns; i++ {
				row[i] += row[i-1]
			}
		case 2: // Up
			for i := 0; i < columns; i++ {
				row[i] += prev[i]
			}
		case 3: // Average
			for i := 0; i < columns; i++ {
				var left byte
				if i > 0 {
					left = row[i-1]
				}
				row[i] += byte((int(left) + int(prev[i])) / 2)
			}
		case 4: // Paeth
			for i := 0; i < columns; i++ {
				var a, c byte
				if i > 0 {
					a = row[i-1]
					c = prev[i-1]
				}
				b := prev[i]
				row[i] += paeth(a, b, c)
			}
		}
		out = append(out, row...)
		prev = row
	}
	return out
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := absInt(p-int(a)), absInt(p-int(b)), absInt(p-int(c))
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---------------------------------------------------------------------------
// Page enumeration
// ---------------------------------------------------------------------------

type pdfPage struct {
	dict      *pdfObj
	resources *pdfObj
}

func (f *pdfDocument) catalog() *pdfObj {
	f.prepare()
	if f.rootRef != nil {
		if root := f.resolve(f.rootRef); root != nil && root.kind == pdfDict {
			return root
		}
	}
	// Fallback: find a /Type /Catalog object.
	for _, num := range sortedKeys(f.found) {
		obj := f.object(num)
		obj = f.resolve(obj)
		if obj == nil || obj.kind != pdfDict {
			continue
		}
		if t := f.dictGet(obj, "Type"); t != nil && t.kind == pdfName && t.name == "Catalog" {
			return obj
		}
	}
	return nil
}

func sortedKeys(m map[int]int64) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}

// pages walks the page tree in document order.
func (f *pdfDocument) pages() []pdfPage {
	f.prepare()
	cat := f.catalog()
	var out []pdfPage
	if cat != nil {
		root := f.dictGet(cat, "Pages")
		visited := map[int]bool{}
		f.walkPages(root, nil, &out, visited, 0)
	}
	if len(out) == 0 {
		// Fallback: scan every object for /Type /Page.
		for _, num := range sortedKeys(f.found) {
			obj := f.resolve(f.object(num))
			if obj == nil || obj.kind != pdfDict {
				continue
			}
			if t := f.dictGet(obj, "Type"); t != nil && t.kind == pdfName && t.name == "Page" {
				out = append(out, pdfPage{dict: obj, resources: f.dictGetResolved(obj, "Resources")})
			}
		}
	}
	return out
}

func (f *pdfDocument) walkPages(node *pdfObj, inheritedRes *pdfObj, out *[]pdfPage, visited map[int]bool, depth int) {
	if node == nil || depth > 64 {
		return
	}
	if node.kind == pdfRef {
		if visited[node.refNum] {
			return
		}
		visited[node.refNum] = true
		node = f.object(node.refNum)
	}
	node = f.resolve(node)
	if node == nil || node.kind != pdfDict {
		return
	}
	res := f.dictGetResolved(node, "Resources")
	if res == nil {
		res = inheritedRes
	}
	typ := f.dictGetResolved(node, "Type")
	if typ != nil && typ.kind == pdfName && typ.name == "Page" {
		*out = append(*out, pdfPage{dict: node, resources: res})
		return
	}
	kids := f.dictGetResolved(node, "Kids")
	if kids == nil || kids.kind != pdfArray {
		return
	}
	for _, kid := range kids.arr {
		f.walkPages(kid, res, out, visited, depth+1)
	}
}

// ---------------------------------------------------------------------------
// Fonts & ToUnicode CMaps
// ---------------------------------------------------------------------------

type pdfFont struct {
	subtype string
	cmap    *pdfCMap
	simple  bool
}

type pdfCMap struct {
	entries  map[string]string
	lengths  []int
	lengthOK map[int]bool
}

func (c *pdfCMap) add(code []byte, dst string) {
	if c.entries == nil {
		c.entries = map[string]string{}
		c.lengthOK = map[int]bool{}
	}
	key := string(code)
	c.entries[key] = dst
	if !c.lengthOK[len(code)] {
		c.lengthOK[len(code)] = true
		c.lengths = append(c.lengths, len(code))
		sort.Sort(sort.Reverse(sort.IntSlice(c.lengths)))
	}
}

func (c *pdfCMap) lookup(data []byte, pos int) (string, int, bool) {
	if c == nil || pos >= len(data) {
		return "", 0, false
	}
	for _, n := range c.lengths {
		if pos+n > len(data) {
			continue
		}
		if dst, ok := c.entries[string(data[pos:pos+n])]; ok {
			return dst, n, true
		}
	}
	return "", 0, false
}

func (f *pdfDocument) pageFonts(page pdfPage) map[string]*pdfFont {
	out := map[string]*pdfFont{}
	res := page.resources
	if res == nil {
		return out
	}
	fontsDict := f.dictGetResolved(res, "Font")
	if fontsDict == nil || fontsDict.kind != pdfDict {
		return out
	}
	for name, ref := range fontsDict.dict {
		fontDict := f.resolve(ref)
		if fontDict == nil || fontDict.kind != pdfDict {
			continue
		}
		font := &pdfFont{}
		if subtype := f.dictGetResolved(fontDict, "Subtype"); subtype != nil && subtype.kind == pdfName {
			font.subtype = subtype.name
		}
		font.simple = font.subtype != "Type0"
		if tu := f.dictGetResolved(fontDict, "ToUnicode"); tu != nil && tu.kind == pdfDict {
			if data, err := f.streamFromDict(tu); err == nil {
				font.cmap = parseToUnicodeCMap(data)
			}
		}
		out[name] = font
	}
	return out
}

// streamFromDict decodes a stream dictionary that may be embedded in an object
// whose number we do not know (rare); we locate it by searching the file for
// its object header.
func (f *pdfDocument) streamFromDict(dict *pdfObj) ([]byte, error) {
	// Find an object whose parsed dict pointer equals dict.
	for num := range f.objCache {
		if f.objCache[num] == dict {
			return f.streamData(num, dict)
		}
	}
	// Fallback: search every known object for a matching stream dict.
	for _, num := range sortedKeys(f.found) {
		obj := f.object(num)
		obj = f.resolve(obj)
		if obj == dict {
			return f.streamData(num, dict)
		}
	}
	return nil, errors.New("pdf: stream dict not located")
}

func parseToUnicodeCMap(data []byte) *pdfCMap {
	cmap := &pdfCMap{}
	lex := newPDFLexer(data, 0)
	var pending []*pdfObj
	for {
		tok, err := lex.parseObj()
		if err != nil {
			break
		}
		if tok == nil {
			break
		}
		if tok.kind != pdfOp {
			pending = append(pending, tok)
			if len(pending) > 4096 {
				pending = pending[len(pending)-64:]
			}
			continue
		}
		switch tok.op {
		case "beginbfchar":
			pending = pending[:0]
		case "endbfchar":
			for i := 0; i+1 < len(pending); i += 2 {
				src, dst := pending[i], pending[i+1]
				if src.kind != pdfString || dst.kind != pdfString {
					continue
				}
				cmap.add(src.str, decodeCMapDest(dst.str))
			}
			pending = pending[:0]
		case "beginbfrange":
			pending = pending[:0]
		case "endbfrange":
			for i := 0; i+2 < len(pending); {
				lo, hi := pending[i], pending[i+1]
				if lo.kind != pdfString || hi.kind != pdfString {
					i++
					continue
				}
				third := pending[i+2]
				switch third.kind {
				case pdfString:
					addCMapRangeScalar(cmap, lo.str, hi.str, third.str)
					i += 3
				case pdfArray:
					addCMapRangeArray(cmap, lo.str, hi.str, third.arr)
					i += 3
				default:
					i++
				}
			}
			pending = pending[:0]
		default:
			// Ignore unrelated operators but keep recent operands (not needed
			// outside bfchar/bfrange blocks).
			pending = pending[:0]
		}
	}
	return cmap
}

func decodeCMapDest(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	if len(b)%2 == 0 {
		units := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			units = append(units, binary.BigEndian.Uint16(b[i:i+2]))
		}
		runes := utf16.Decode(units)
		if len(runes) > 0 {
			return string(runes)
		}
	}
	return string(b)
}

func codeToInt(code []byte) int64 {
	var v int64
	for _, c := range code {
		v = v<<8 | int64(c)
	}
	return v
}

func intToCode(v int64, width int) []byte {
	out := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		out[i] = byte(v & 0xFF)
		v >>= 8
	}
	return out
}

func addCMapRangeScalar(cmap *pdfCMap, lo, hi, dst []byte) {
	loV, hiV := codeToInt(lo), codeToInt(hi)
	if hiV < loV || hiV-loV > 65535 {
		return
	}
	base := codeToInt(dst)
	for v := loV; v <= hiV; v++ {
		code := intToCode(v, len(lo))
		delta := v - loV
		var dest []byte
		if len(dst) == 0 {
			dest = nil
		} else {
			dest = intToCode(base+delta, len(dst))
		}
		cmap.add(code, decodeCMapDest(dest))
	}
}

func addCMapRangeArray(cmap *pdfCMap, lo, hi []byte, dst []*pdfObj) {
	loV, hiV := codeToInt(lo), codeToInt(hi)
	if hiV < loV {
		return
	}
	for i := 0; loV+int64(i) <= hiV && i < len(dst); i++ {
		target := dst[i]
		if target == nil || target.kind != pdfString {
			continue
		}
		cmap.add(intToCode(loV+int64(i), len(lo)), decodeCMapDest(target.str))
	}
}

// ---------------------------------------------------------------------------
// Text extraction
// ---------------------------------------------------------------------------

type pdfTextState struct {
	font    *pdfFont
	lastX   float64
	lastY   float64
	hasPos  bool
	leading float64
	inText  bool
}

func (f *pdfDocument) pageContent(page pdfPage) ([]byte, error) {
	contents := f.dictGet(page.dict, "Contents")
	contents = f.resolve(contents)
	if contents == nil {
		return nil, nil
	}
	var chunks [][]byte
	switch contents.kind {
	case pdfArray:
		for _, item := range contents.arr {
			itemRef := item
			var num int = -1
			if itemRef != nil && itemRef.kind == pdfRef {
				num = itemRef.refNum
			}
			dict := f.resolve(itemRef)
			if dict == nil || dict.kind != pdfDict {
				continue
			}
			data, err := f.streamFor(dict, num)
			if err != nil {
				continue
			}
			chunks = append(chunks, data)
		}
	case pdfDict:
		num := -1
		if found := f.findObjectNumber(contents); found >= 0 {
			num = found
		}
		data, err := f.streamFor(contents, num)
		if err != nil {
			return nil, err
		}
		chunks = append(chunks, data)
	}
	return bytes.Join(chunks, []byte("\n")), nil
}

func (f *pdfDocument) findObjectNumber(dict *pdfObj) int {
	for num, obj := range f.objCache {
		if obj == dict {
			return num
		}
	}
	return -1
}

func (f *pdfDocument) streamFor(dict *pdfObj, num int) ([]byte, error) {
	if num >= 0 {
		return f.streamData(num, dict)
	}
	return f.streamFromDict(dict)
}

// extractPageText decodes a page's content stream into plain text.
func (f *pdfDocument) extractPageText(page pdfPage) string {
	data, err := f.pageContent(page)
	if err != nil || len(data) == 0 {
		return ""
	}
	fonts := f.pageFonts(page)
	var sb strings.Builder
	state := &pdfTextState{}
	lex := newPDFLexer(data, 0)
	var operands []*pdfObj
	for {
		tok, err := lex.parseObj()
		if err != nil {
			break
		}
		if tok == nil {
			break
		}
		if tok.kind != pdfOp {
			operands = append(operands, tok)
			if len(operands) > 4096 {
				operands = operands[len(operands)-64:]
			}
			continue
		}
		switch tok.op {
		case "BT":
			state.inText = true
			state.hasPos = false
		case "ET":
			state.inText = false
			state.hasPos = false
			appendNewline(&sb)
		case "Tf":
			if len(operands) >= 2 {
				nameObj := operands[len(operands)-2]
				if nameObj.kind == pdfName {
					state.font = fonts[nameObj.name]
				}
			}
		case "TL":
			if n := lastFloat(operands); n != nil {
				state.leading = *n
			}
		case "Td", "TD":
			if len(operands) >= 2 {
				tx, _ := operands[len(operands)-2].asFloat()
				ty, _ := operands[len(operands)-1].asFloat()
				if tok.op == "TD" {
					state.leading = -ty
				}
				state.lastX += tx
				state.lastY += ty
				state.hasPos = true
				if ty <= -0.5 {
					appendNewline(&sb)
				} else if ty > 0.5 {
					appendNewline(&sb)
				} else if tx > 1 {
					appendSpace(&sb)
				}
			}
		case "Tm":
			if len(operands) >= 6 {
				x, _ := operands[len(operands)-2].asFloat()
				y, _ := operands[len(operands)-1].asFloat()
				if state.hasPos {
					if absFloat(y-state.lastY) > 0.5 {
						appendNewline(&sb)
					} else if x-state.lastX > 1 {
						appendSpace(&sb)
					}
				}
				state.lastX, state.lastY = x, y
				state.hasPos = true
			}
		case "T*":
			state.lastY -= state.leading
			appendNewline(&sb)
		case "Tj":
			if len(operands) >= 1 {
				f.showText(&sb, state, operands[len(operands)-1])
			}
		case "TJ":
			if len(operands) >= 1 && operands[len(operands)-1].kind == pdfArray {
				state.hasPos = true
				for _, item := range operands[len(operands)-1].arr {
					switch item.kind {
					case pdfString:
						f.showText(&sb, state, item)
					case pdfNumber:
						if item.num < -150 {
							appendSpace(&sb)
						}
					}
				}
			}
		case "'":
			appendNewline(&sb)
			if len(operands) >= 1 {
				f.showText(&sb, state, operands[len(operands)-1])
			}
		case "\"":
			appendNewline(&sb)
			if len(operands) >= 1 {
				f.showText(&sb, state, operands[len(operands)-1])
			}
		}
		operands = operands[:0]
	}
	return normalizePDFText(sb.String())
}

func lastFloat(operands []*pdfObj) *float64 {
	if len(operands) == 0 {
		return nil
	}
	if v, ok := operands[len(operands)-1].asFloat(); ok {
		return &v
	}
	return nil
}

func appendNewline(sb *strings.Builder) {
	s := sb.String()
	if s == "" {
		return
	}
	if !strings.HasSuffix(s, "\n") {
		sb.WriteByte('\n')
	}
}

func appendSpace(sb *strings.Builder) {
	s := sb.String()
	if s == "" {
		return
	}
	last := s[len(s)-1]
	if last == ' ' || last == '\n' || last == '\t' {
		return
	}
	sb.WriteByte(' ')
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// showText decodes one PDF string through the active font and appends it.
func (f *pdfDocument) showText(sb *strings.Builder, state *pdfTextState, obj *pdfObj) {
	if obj == nil || obj.kind != pdfString || len(obj.str) == 0 {
		return
	}
	text := decodePDFShowString(obj.str, state.font)
	if text == "" {
		return
	}
	sb.WriteString(text)
}

// decodePDFShowString converts raw PDF string bytes to Unicode text using the
// font's ToUnicode CMap, a UTF-16BE BOM, or a Windows-1252 fallback.
func decodePDFShowString(raw []byte, font *pdfFont) string {
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		return decodeUTF16BE(raw[2:])
	}
	if font != nil && font.cmap != nil {
		var sb strings.Builder
		pos := 0
		for pos < len(raw) {
			if dst, n, ok := font.cmap.lookup(raw, pos); ok {
				sb.WriteString(dst)
				pos += n
				continue
			}
			// Fallback single byte via Windows-1252 when the CMap has no entry.
			if pos+1 <= len(raw) {
				sb.WriteString(decodeWinAnsi(raw[pos : pos+1]))
			}
			pos++
		}
		return sb.String()
	}
	if font != nil && font.subtype == "Type0" && len(raw)%2 == 0 {
		return decodeUTF16BE(raw)
	}
	return decodeWinAnsi(raw)
}

func decodeUTF16BE(b []byte) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, binary.BigEndian.Uint16(b[i:i+2]))
	}
	runes := utf16.Decode(units)
	// Replace unpaired surrogates with U+FFFD to keep output valid UTF-8.
	out := make([]rune, 0, len(runes))
	for _, r := range runes {
		if r == 0xFFFD || utf8.ValidRune(r) {
			out = append(out, r)
		}
	}
	return string(out)
}

// winAnsiHigh maps Windows-1252 bytes 0x80-0x9F to their Unicode code points;
// the range is a superset of Latin-1 with typographic punctuation and symbols.
var winAnsiHigh = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

// decodeWinAnsi decodes Windows-1252 / Latin-1 bytes without external deps.
func decodeWinAnsi(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		switch {
		case c < 0x80:
			sb.WriteByte(c)
		case c < 0xA0:
			sb.WriteRune(winAnsiHigh[c-0x80])
		default:
			sb.WriteRune(rune(c))
		}
	}
	return sb.String()
}

// normalizePDFText trims trailing whitespace per line and collapses long blank
// runs produced by layout operators.
func normalizePDFText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		line = strings.TrimLeft(line, " \t")
		if line == "" {
			blank++
			if blank > 1 {
				continue
			}
			out = append(out, "")
			continue
		}
		blank = 0
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return strings.Join(out, "\n")
}

// ---------------------------------------------------------------------------
// Reader entry point
// ---------------------------------------------------------------------------

// readPDF extracts paginated text from a PDF.
func (r *Reader) readPDF(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	var localPath string
	var cleanup func()
	if entry.HostID == "" || entry.HostID == provider.LocalHostID {
		localPath = entry.Path
	} else {
		path, err := r.ensureLocal(ctx, p, entry)
		if err != nil {
			return ReadResult{}, err
		}
		localPath = path
	}
	if cleanup != nil {
		defer cleanup()
	}
	if entry.Size > maxPDFFileBytes {
		return ReadResult{}, fmt.Errorf("pdf: file exceeds %d MB parse limit", maxPDFFileBytes/(1024*1024))
	}
	data, truncated, err := readLocalFileCapped(localPath, maxPDFFileBytes)
	if err != nil {
		return ReadResult{}, err
	}
	if truncated {
		return ReadResult{}, fmt.Errorf("pdf: file exceeds %d MB parse limit", maxPDFFileBytes/(1024*1024))
	}
	doc := newPDFDocument(data)
	pages := doc.pages()
	pageCount := len(pages)
	meta["page_count"] = pageCount
	meta["page_start"] = opts.PageStart
	end := opts.PageEnd
	if end > pageCount {
		end = pageCount
	}
	meta["page_end"] = end

	if pageCount == 0 {
		meta["note"] = "PDF contains no pages or the page tree could not be parsed"
		return ReadResult{
			Kind:       "pdf",
			MimeType:   "application/pdf",
			TotalBytes: entry.Size,
			Metadata:   meta,
		}, nil
	}

	var pageTexts []string
	returned := 0
	for pageNo := opts.PageStart; pageNo <= end; pageNo++ {
		if pageNo < 1 || pageNo > pageCount {
			continue
		}
		text := doc.extractPageText(pages[pageNo-1])
		if text != "" {
			pageTexts = append(pageTexts, text)
		} else {
			pageTexts = append(pageTexts, "")
		}
		returned++
	}

	combined := strings.Join(pageTexts, "\n\n")
	out, byteTruncated := truncateUTF8(combined, opts.MaxBytes)
	hasText := strings.TrimSpace(combined) != ""
	if !hasText {
		meta["note"] = "No extractable text found (the PDF may contain only scanned images)"
	}
	meta["returned_pages"] = returned
	meta["has_more_pages"] = end < pageCount
	meta["text_extracted"] = hasText
	return ReadResult{
		Kind:       "pdf",
		Text:       out,
		MimeType:   "application/pdf",
		Truncated:  byteTruncated || end < pageCount,
		TotalBytes: entry.Size,
		TotalLines: countPDFLines(combined),
		Metadata:   meta,
	}, nil
}

func countPDFLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
