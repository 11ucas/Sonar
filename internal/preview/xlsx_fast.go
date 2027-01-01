package preview

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"path"
	"strings"
	"sync"

	"github.com/xuri/excelize/v2"
)

var errXLSXNeedsExcelize = errors.New("xlsx sheet needs excelize fallback")

type xlsxSheetPart struct {
	name string
	part string
}

type xlsxLazySheet struct {
	src  *xlsxLazySource
	name string
	part string
}

type xlsxLazySource struct {
	localPath string

	stylesOnce  sync.Once
	styles      []bool
	stylesKnown bool

	sharedOnce sync.Once
	shared     []string
	sharedErr  error
}

// parseModernXLSXFast opens a modern XLSX file lazily: workbook/sheet metadata
// is scanned cheaply, shared strings/styles and cell values are only parsed
// when a sheet is first viewed. Returns ok=false when anything malformed or
// unsupported is encountered so the caller can fall back to excelize.
func parseModernXLSXFast(localPath string) (*parsedExcelBook, bool) {
	zr, err := zip.OpenReader(localPath)
	if err != nil {
		return nil, false
	}
	defer zr.Close()
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
	parts, ok := xlsxWorkbookSheetParts(files)
	if !ok || len(parts) == 0 {
		return nil, false
	}
	src := &xlsxLazySource{localPath: localPath}
	book := &parsedExcelBook{
		format: "xlsx",
		src:    src,
		sheets: make([]*parsedExcelSheet, 0, len(parts)),
		byName: make(map[string]*parsedExcelSheet, len(parts)),
	}
	for _, sp := range parts {
		zf := files[sp.part]
		if zf == nil {
			return nil, false
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, false
		}
		meta, scanErr := scanXLSXSheetMeta(rc)
		rc.Close()
		if scanErr != nil {
			return nil, false
		}
		meta.Name = sp.name
		sh := &parsedExcelSheet{
			meta: meta,
			lazy: &xlsxLazySheet{src: src, name: sp.name, part: sp.part},
		}
		book.sheets = append(book.sheets, sh)
		book.byName[sp.name] = sh
	}
	return book, true
}

func xlsxWorkbookSheetParts(files map[string]*zip.File) ([]xlsxSheetPart, bool) {
	readEntry := func(name string) ([]byte, bool) {
		f := files[name]
		if f == nil {
			return nil, false
		}
		rc, err := f.Open()
		if err != nil {
			return nil, false
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		if err != nil {
			return nil, false
		}
		return data, true
	}
	wbData, ok := readEntry("xl/workbook.xml")
	if !ok {
		return nil, false
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbData, &wb); err != nil {
		return nil, false
	}
	relsData, ok := readEntry("xl/_rels/workbook.xml.rels")
	if !ok {
		return nil, false
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil, false
	}
	targets := make(map[string]string, len(rels.Items))
	for _, r := range rels.Items {
		t := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(t, "xl/") {
			t = path.Clean("xl/" + t)
		}
		targets[r.ID] = t
	}
	out := make([]xlsxSheetPart, 0, len(wb.Sheets))
	for _, sh := range wb.Sheets {
		if sh.Name == "" {
			return nil, false
		}
		part := targets[sh.RID]
		if part == "" || files[part] == nil {
			return nil, false
		}
		out = append(out, xlsxSheetPart{name: sh.Name, part: part})
	}
	return out, true
}

func splitXMLTags(data []byte, atEOF bool) (advance int, token []byte, err error) {
	i := bytes.IndexByte(data, '<')
	if i < 0 {
		if atEOF {
			return len(data), nil, nil
		}
		return 0, nil, nil
	}
	if bytes.HasPrefix(data[i:], []byte("<!--")) {
		if end := bytes.Index(data[i:], []byte("-->")); end >= 0 {
			return i + end + 3, nil, nil
		}
		if atEOF {
			return 0, nil, io.ErrUnexpectedEOF
		}
		return 0, nil, nil
	}
	j := bytes.IndexByte(data[i:], '>')
	if j < 0 {
		if atEOF {
			return 0, nil, io.ErrUnexpectedEOF
		}
		return 0, nil, nil
	}
	j += i
	tag := data[i : j+1]
	if len(tag) < 2 {
		return j + 1, nil, nil
	}
	return j + 1, tag, nil
}

func scanXLSXSheetMeta(r io.Reader) (ExcelSheetMeta, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	sc.Split(splitXMLTags)
	maxRow := 0
	rowSeen := 0
	maxCols := 0
	colSeq := 0
	truncated := false
	for sc.Scan() {
		tag := sc.Bytes()
		if len(tag) < 2 || tag[0] != '<' {
			continue
		}
		switch {
		case bytes.HasPrefix(tag, []byte("<row")) && (len(tag) == 4 || tag[4] == ' ' || tag[4] == '>' || tag[4] == '/'):
			colSeq = 0
			rowSeen++
			rowNum := rowSeen
			if rv, ok := tagAttr(tag, "r"); ok {
				if n := parseIntBytes(rv); n > 0 {
					rowNum = n
				}
			}
			if rowNum > maxRow {
				maxRow = rowNum
			}
			if maxRow > excelMaxRowsPerSheet {
				maxRow = excelMaxRowsPerSheet
				truncated = true
			}
		case bytes.HasPrefix(tag, []byte("<c")) && (len(tag) == 2 || tag[2] == ' ' || tag[2] == '>' || tag[2] == '/'):
			col := 0
			if ref, ok := tagAttr(tag, "r"); ok {
				col = parseColFromRef(ref)
			}
			if col <= 0 {
				colSeq++
				col = colSeq
			} else {
				colSeq = col
			}
			if col > excelMaxColsPerSheet {
				col = excelMaxColsPerSheet
				truncated = true
			}
			if col > maxCols {
				maxCols = col
			}
		case bytes.HasPrefix(tag, []byte("<mergeCell")) && (len(tag) == 10 || tag[10] == ' ' || tag[10] == '>' || tag[10] == '/'):
			if ref, ok := tagAttr(tag, "ref"); ok {
				if _, _, _, endCol, ok := parseCellRangeRef(ref); ok && endCol > maxCols {
					if endCol > excelMaxColsPerSheet {
						endCol = excelMaxColsPerSheet
						truncated = true
					}
					maxCols = endCol
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return ExcelSheetMeta{}, err
	}
	return ExcelSheetMeta{RowCount: maxRow, ColCount: maxCols, Truncated: truncated}, nil
}

func tagAttr(tag []byte, name string) ([]byte, bool) {
	for i := 1; i+len(name)+2 <= len(tag); i++ {
		prev := tag[i-1]
		if prev != ' ' && prev != 0x09 && prev != 0x0a && prev != 0x0d {
			continue
		}
		if !bytes.HasPrefix(tag[i:], []byte(name)) {
			continue
		}
		j := i + len(name)
		for j < len(tag) && (tag[j] == ' ' || tag[j] == 0x09) {
			j++
		}
		if j >= len(tag) || tag[j] != '=' {
			continue
		}
		j++
		for j < len(tag) && (tag[j] == ' ' || tag[j] == 0x09) {
			j++
		}
		if j >= len(tag) || (tag[j] != '"' && tag[j] != 0x27) {
			continue
		}
		q := tag[j]
		j++
		start := j
		for j < len(tag) && tag[j] != q {
			j++
		}
		if j <= len(tag) {
			return tag[start:j], true
		}
	}
	return nil, false
}

func parseColFromRef(ref []byte) int {
	col := 0
	n := 0
	for i := 0; i < len(ref); i++ {
		c := ref[i]
		switch {
		case c >= 'A' && c <= 'Z':
			col = col*26 + int(c-'A'+1)
			n++
		case c >= 'a' && c <= 'z':
			col = col*26 + int(c-'a'+1)
			n++
		default:
			if n == 0 {
				return 0
			}
			return col
		}
	}
	if n == 0 {
		return 0
	}
	return col
}

func parseCellRangeRef(ref []byte) (startCol, startRow, endCol, endRow int, ok bool) {
	colon := bytes.IndexByte(ref, ':')
	a := ref
	b := ref
	if colon >= 0 {
		a = ref[:colon]
		b = ref[colon+1:]
	}
	parseRow := func(s []byte) (int, bool) {
		i := 0
		for i < len(s) && ((s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z')) {
			i++
		}
		if i == 0 || i >= len(s) {
			return 0, false
		}
		row := 0
		for ; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, false
			}
			row = row*10 + int(s[i]-'0')
			if row > 10_000_000 {
				return 0, false
			}
		}
		return row, row > 0
	}
	startCol = parseColFromRef(a)
	endCol = startCol
	startRow, ok = parseRow(a)
	if !ok || startCol <= 0 {
		return 0, 0, 0, 0, false
	}
	endRow = startRow
	if colon >= 0 {
		endCol = parseColFromRef(b)
		endRow, ok = parseRow(b)
		if !ok || endCol <= 0 || endRow < startRow || endCol < startCol {
			return 0, 0, 0, 0, false
		}
	}
	return startCol, startRow, endCol, endRow, true
}

func parseIntBytes(b []byte) int {
	if len(b) == 0 {
		return -1
	}
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
		if n > 10_000_000 {
			return -1
		}
	}
	return n
}

func (s *xlsxLazySource) ensureStyles() {
	s.stylesOnce.Do(func() {
		zr, err := zip.OpenReader(s.localPath)
		if err != nil {
			return
		}
		defer zr.Close()
		var sf *zip.File
		for _, f := range zr.File {
			if f.Name == "xl/styles.xml" {
				sf = f
				break
			}
		}
		if sf == nil {
			s.stylesKnown = true
			return
		}
		rc, err := sf.Open()
		if err != nil {
			return
		}
		defer rc.Close()
		var st struct {
			NumFmts []struct {
				ID   int    `xml:"numFmtId,attr"`
				Code string `xml:"formatCode,attr"`
			} `xml:"numFmts>numFmt"`
			CellXfs []struct {
				ID int `xml:"numFmtId,attr"`
			} `xml:"cellXfs>xf"`
		}
		if err := xml.NewDecoder(rc).Decode(&st); err != nil {
			return
		}
		generalFmt := make(map[int]bool, len(st.NumFmts))
		for _, nf := range st.NumFmts {
			code := strings.TrimSpace(nf.Code)
			if strings.EqualFold(code, "General") || code == "@" {
				generalFmt[nf.ID] = true
			}
		}
		s.styles = make([]bool, len(st.CellXfs))
		for i, xf := range st.CellXfs {
			if xf.ID == 0 || xf.ID == 49 || generalFmt[xf.ID] {
				s.styles[i] = false
			} else {
				s.styles[i] = true
			}
		}
		s.stylesKnown = true
	})
}

func (s *xlsxLazySource) ensureShared() error {
	s.sharedOnce.Do(func() {
		zr, err := zip.OpenReader(s.localPath)
		if err != nil {
			s.sharedErr = err
			return
		}
		defer zr.Close()
		var sf *zip.File
		for _, f := range zr.File {
			if f.Name == "xl/sharedStrings.xml" {
				sf = f
				break
			}
		}
		if sf == nil {
			return
		}
		rc, err := sf.Open()
		if err != nil {
			s.sharedErr = err
			return
		}
		defer rc.Close()
		shared, err := parseSharedStringsXML(rc)
		if err != nil {
			s.sharedErr = err
			return
		}
		s.shared = shared
	})
	return s.sharedErr
}

func splitXMLSegments(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if len(data) == 0 {
		return 0, nil, nil
	}
	if data[0] == '<' {
		i := bytes.IndexByte(data, '>')
		if i < 0 {
			if atEOF {
				return 0, nil, io.ErrUnexpectedEOF
			}
			return 0, nil, nil
		}
		return i + 1, data[:i+1], nil
	}
	i := bytes.IndexByte(data, '<')
	if i < 0 {
		if atEOF {
			return len(data), data, nil
		}
		return 0, nil, nil
	}
	return i, data[:i], nil
}

func xmlTextString(b []byte) string {
	if !bytes.ContainsRune(b, '&') {
		return string(b)
	}
	return html.UnescapeString(string(b))
}

func isStartTag(tag []byte, name string) bool {
	if len(tag) < len(name)+1 || tag[0] != '<' {
		return false
	}
	if !bytes.HasPrefix(tag[1:], []byte(name)) {
		return false
	}
	if len(tag) == len(name)+1 {
		return false
	}
	c := tag[1+len(name)]
	return c == ' ' || c == '>' || c == '/' || c == 0x09 || c == 0x0a || c == 0x0d
}

func isEndTag(tag []byte, name string) bool {
	return len(tag) == len(name)+3 && tag[0] == '<' && tag[1] == '/' &&
		bytes.Equal(tag[2:2+len(name)], []byte(name)) && tag[len(tag)-1] == '>'
}

func isSelfClosingTag(tag []byte) bool {
	return len(tag) >= 2 && tag[len(tag)-2] == '/'
}

func parseSharedStringsXML(r io.Reader) ([]string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	sc.Split(splitXMLSegments)
	var out []string
	var buf []byte
	inSI, inT, inPhonetic := false, false, false
	for sc.Scan() {
		seg := sc.Bytes()
		if len(seg) == 0 {
			continue
		}
		if seg[0] != '<' {
			if inSI && inT && !inPhonetic {
				buf = append(buf, seg...)
			}
			continue
		}
		tag := seg
		switch {
		case isStartTag(tag, "si"):
			if isSelfClosingTag(tag) {
				out = append(out, "")
			} else {
				inSI = true
				buf = buf[:0]
			}
		case isEndTag(tag, "si"):
			if inSI {
				out = append(out, xmlTextString(buf))
			}
			inSI, inT, inPhonetic = false, false, false
		case isStartTag(tag, "rPh"):
			inPhonetic = true
		case isEndTag(tag, "rPh"):
			inPhonetic = false
		case isStartTag(tag, "t"):
			if inSI && !inPhonetic && !isSelfClosingTag(tag) {
				inT = true
			}
		case isEndTag(tag, "t"):
			inT = false
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *xlsxLazySource) loadSheet(name, part string) ([][]string, []ExcelMergeSpan, bool, error) {
	s.ensureStyles()
	if err := s.ensureShared(); err != nil {
		return nil, nil, false, errXLSXNeedsExcelize
	}
	zr, err := zip.OpenReader(s.localPath)
	if err != nil {
		return nil, nil, false, errXLSXNeedsExcelize
	}
	defer zr.Close()
	var sf *zip.File
	for _, f := range zr.File {
		if f.Name == part {
			sf = f
			break
		}
	}
	if sf == nil {
		return nil, nil, false, errXLSXNeedsExcelize
	}
	rc, err := sf.Open()
	if err != nil {
		return nil, nil, false, errXLSXNeedsExcelize
	}
	defer rc.Close()
	rows, merges, truncated, perr := parseXLSXSheetFast(rc, s.shared, s.styles, s.stylesKnown)
	if perr != nil {
		if errors.Is(perr, errXLSXNeedsExcelize) {
			return loadXLSXSheetWithExcelize(s.localPath, name)
		}
		return nil, nil, false, errXLSXNeedsExcelize
	}
	return rows, merges, truncated, nil
}

func parseXLSXSheetFast(r io.Reader, shared []string, styleNeedsFormat []bool, stylesKnown bool) ([][]string, []ExcelMergeSpan, bool, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	sc.Split(splitXMLSegments)
	var rows [][]string
	var merges []ExcelMergeSpan
	var row []string
	maxCols := 0
	truncated := false
	var vBuf, tBuf []byte
	inV, inIs, inT, inPhonetic, inCell := false, false, false, false, false
	skipSheet := false
	cellType := ""
	cellStyle := 0
	cellHasColumn := false
	cellCol := 0
	colSeq := 0
	for sc.Scan() {
		seg := sc.Bytes()
		if len(seg) == 0 {
			continue
		}
		if seg[0] != '<' {
			if inV {
				vBuf = append(vBuf, seg...)
			} else if inIs && inT && !inPhonetic {
				tBuf = append(tBuf, seg...)
			}
			continue
		}
		tag := seg
		if skipSheet {
			continue
		}
		switch {
		case isStartTag(tag, "row"):
			if len(rows) >= excelMaxRowsPerSheet {
				truncated = true
				skipSheet = true
				continue
			}
			rowNum := 0
			if rv, ok := tagAttr(tag, "r"); ok {
				rowNum = parseIntBytes(rv)
			}
			if rowNum > 0 {
				for len(rows) < rowNum-1 && len(rows) < excelMaxRowsPerSheet {
					rows = append(rows, nil)
				}
				if len(rows) >= excelMaxRowsPerSheet {
					truncated = true
					skipSheet = true
					continue
				}
			}
			row = nil
			colSeq = 0
			if isSelfClosingTag(tag) {
				rows = append(rows, nil)
			}
		case isEndTag(tag, "row"):
			for len(row) > 0 && row[len(row)-1] == "" {
				row = row[:len(row)-1]
			}
			rows = append(rows, row)
			row = nil
		case isStartTag(tag, "c"):
			cellType = ""
			if tv, ok := tagAttr(tag, "t"); ok {
				cellType = string(tv)
			}
			cellStyle = 0
			cellHasColumn = false
			if sv, ok := tagAttr(tag, "s"); ok {
				cellStyle = parseIntBytes(sv)
				cellHasColumn = cellStyle >= 0
			}
			cellCol = 0
			if rv, ok := tagAttr(tag, "r"); ok {
				cellCol = parseColFromRef(rv)
			}
			if cellCol <= 0 {
				colSeq++
				cellCol = colSeq
			} else {
				colSeq = cellCol
			}
			vBuf = vBuf[:0]
			tBuf = tBuf[:0]
			inV, inIs, inT, inPhonetic = false, false, false, false
			inCell = !isSelfClosingTag(tag)
			if !inCell {
				if cellCol > excelMaxColsPerSheet {
					cellCol = excelMaxColsPerSheet
					truncated = true
				}
				if cellCol > maxCols {
					maxCols = cellCol
				}
				for len(row) < cellCol {
					row = append(row, "")
				}
			}
		case isEndTag(tag, "c"):
			if !inCell {
				continue
			}
			inCell = false
			var val string
			switch cellType {
			case "s":
				idx := parseIntBytes(vBuf)
				if idx < 0 || idx >= len(shared) {
					return nil, nil, false, errXLSXNeedsExcelize
				}
				val = shared[idx]
			case "inlineStr":
				val = xmlTextString(tBuf)
			case "str", "e":
				val = xmlTextString(vBuf)
			case "b":
				if bytes.Equal(vBuf, []byte("1")) || bytes.EqualFold(vBuf, []byte("true")) {
					val = "TRUE"
				} else {
					val = "FALSE"
				}
			case "n", "":
				if cellHasColumn && (cellType == "" || cellType == "n") {
					if !stylesKnown || cellStyle >= len(styleNeedsFormat) {
						return nil, nil, false, errXLSXNeedsExcelize
					}
					if styleNeedsFormat[cellStyle] {
						return nil, nil, false, errXLSXNeedsExcelize
					}
				}
				val = string(vBuf)
			default:
				return nil, nil, false, errXLSXNeedsExcelize
			}
			if cellCol > excelMaxColsPerSheet {
				cellCol = excelMaxColsPerSheet
				truncated = true
			}
			if cellCol > maxCols {
				maxCols = cellCol
			}
			for len(row) < cellCol {
				row = append(row, "")
			}
			row[cellCol-1] = val
		case isStartTag(tag, "v"):
			inV = !isSelfClosingTag(tag)
		case isEndTag(tag, "v"):
			inV = false
		case isStartTag(tag, "is"):
			inIs = !isSelfClosingTag(tag)
		case isEndTag(tag, "is"):
			inIs = false
		case isStartTag(tag, "rPh"):
			inPhonetic = true
		case isEndTag(tag, "rPh"):
			inPhonetic = false
		case isStartTag(tag, "t"):
			if inIs && !inPhonetic && !isSelfClosingTag(tag) {
				inT = true
			}
		case isEndTag(tag, "t"):
			inT = false
		case isStartTag(tag, "mergeCell"):
			if rv, ok := tagAttr(tag, "ref"); ok {
				if sCol, sRow, eCol, eRow, ok := parseCellRangeRef(rv); ok {
					if sRow >= 1 && sCol >= 1 && eRow >= sRow && eCol >= sCol {
						span := ExcelMergeSpan{StartRow: sRow - 1, StartCol: sCol - 1, EndRow: eRow - 1, EndCol: eCol - 1}
						if span.StartRow < excelMaxRowsPerSheet && span.StartCol < excelMaxColsPerSheet {
							merges = append(merges, span)
						}
					}
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, nil, false, errXLSXNeedsExcelize
	}
	if maxCols > excelMaxColsPerSheet {
		maxCols = excelMaxColsPerSheet
	}
	var effective []ExcelMergeSpan
	if len(merges) > 0 {
		effective = make([]ExcelMergeSpan, 0, len(merges))
	}
	maxCol := maxCols
	for _, span := range merges {
		if span.StartRow < excelMaxRowsPerSheet && span.StartCol < maxCol {
			if span.EndCol+1 > maxCol && span.EndCol < excelMaxColsPerSheet {
				maxCol = span.EndCol + 1
			}
			effective = append(effective, span)
		} else if span.StartCol < excelMaxColsPerSheet && span.StartRow < excelMaxRowsPerSheet && maxCols == 0 {
			effective = append(effective, span)
			if span.EndCol+1 > maxCol {
				maxCol = span.EndCol + 1
			}
		}
	}
	return rows, effective, truncated, nil
}

func xmlAttr(attrs []xml.Attr, local string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

func loadXLSXSheetWithExcelize(localPath, sheetName string) ([][]string, []ExcelMergeSpan, bool, error) {
	f, err := excelize.OpenFile(localPath)
	if err != nil {
		return nil, nil, false, fmt.Errorf("failed to open Excel file: %w", err)
	}
	defer f.Close()
	rowsIter, err := f.Rows(sheetName)
	if err != nil {
		return nil, nil, false, errors.New("worksheet not found")
	}
	rows := make([][]string, 0, 64)
	truncated := false
	for rowsIter.Next() {
		if len(rows) >= excelMaxRowsPerSheet {
			truncated = true
			break
		}
		cols, err := rowsIter.Columns()
		if err != nil {
			continue
		}
		if len(cols) > excelMaxColsPerSheet {
			cols = cols[:excelMaxColsPerSheet]
			truncated = true
		}
		rows = append(rows, cols)
	}
	_ = rowsIter.Close()
	var merges []ExcelMergeSpan
	if mergedCells, err := f.GetMergeCells(sheetName); err == nil {
		for _, mc := range mergedCells {
			sCol, sRow, err1 := excelize.CellNameToCoordinates(mc.GetStartAxis())
			eCol, eRow, err2 := excelize.CellNameToCoordinates(mc.GetEndAxis())
			if err1 == nil && err2 == nil && sRow >= 1 && sCol >= 1 && eRow >= sRow && eCol >= sCol {
				span := ExcelMergeSpan{StartRow: sRow - 1, StartCol: sCol - 1, EndRow: eRow - 1, EndCol: eCol - 1}
				if span.StartRow < excelMaxRowsPerSheet && span.StartCol < excelMaxColsPerSheet {
					merges = append(merges, span)
				}
			}
		}
	}
	return rows, merges, truncated, nil
}
