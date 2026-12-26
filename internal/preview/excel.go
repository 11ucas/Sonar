package preview

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/shakinm/xlsReader/xls"
	"github.com/xuri/excelize/v2"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	excelDefaultPageSize = 500
	excelMaxRowsPerSheet = 50000
	excelMaxColsPerSheet = 200
	excelCacheCapacity   = 4
)

// ExcelMergeSpan describes a merged rectangular cell range (0-based inclusive).
type ExcelMergeSpan struct {
	StartRow int `json:"startRow"`
	StartCol int `json:"startCol"`
	EndRow   int `json:"endRow"`
	EndCol   int `json:"endCol"`
}

// ExcelSheetMeta summarizes a single worksheet in a workbook.
type ExcelSheetMeta struct {
	Name      string `json:"name"`
	RowCount  int    `json:"rowCount"`
	ColCount  int    `json:"colCount"`
	Truncated bool   `json:"truncated"`
}

// ExcelMetaResponse describes a workbook's sheets and format.
type ExcelMetaResponse struct {
	Sheets []ExcelSheetMeta `json:"sheets"`
	Format string           `json:"format"` // "xlsx" | "xls"
}

// ExcelSheetPageResponse is a page of a worksheet view. It remains the
// response type for agent/export slices and preserves the former paged API.
type ExcelSheetPageResponse struct {
	Sheet      string           `json:"sheet"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
	TotalRows  int              `json:"totalRows"`
	RawRows    int              `json:"rawRows"`
	ColCount   int              `json:"colCount"`
	ColLabels  []string         `json:"colLabels"`
	Rows       [][]string       `json:"rows"`
	RowIndices []int            `json:"rowIndices"` // 0-based original sheet row index for each returned row
	Merges     []ExcelMergeSpan `json:"merges"`
	Truncated  bool             `json:"truncated"`
	HasMore    bool             `json:"hasMore"`
}

// ExcelSheetView is an immutable, full-sheet view snapshot for the native
// grid preview. Row order and filtering are resolved once per view; callers
// must treat RowAt's slice as read-only and never mutate it.
type ExcelSheetView struct {
	Sheet     string
	ColCount  int
	ColLabels []string
	TotalRows int
	RawRows   int
	Merges    []ExcelMergeSpan
	Truncated bool
	// FreezeHeader reports that view row 0 is the pinned header row when the
	// sheet has rows. With an active filter/sort, original row 0 is excluded
	// from matching/sorting and prepended to the view; without one it is
	// simply the first row and the grid pins it visually.
	FreezeHeader bool
	// HasTransform reports whether a query and/or sort produced this view.
	HasTransform bool

	rows       [][]string
	rowIndices []int // view row -> 0-based original row index
}

// RowAt returns the read-only cell slice at view row index, or nil when out of range.
func (v *ExcelSheetView) RowAt(row int) []string {
	if v == nil || row < 0 || row >= len(v.rowIndices) {
		return nil
	}
	orig := v.rowIndices[row]
	if orig < 0 || orig >= len(v.rows) {
		return nil
	}
	return v.rows[orig]
}

// OriginalRow returns the 0-based original sheet row index for view row, or -1.
func (v *ExcelSheetView) OriginalRow(row int) int {
	if v == nil || row < 0 || row >= len(v.rowIndices) {
		return -1
	}
	return v.rowIndices[row]
}

// ExcelWorkbook is an immutable parsed workbook snapshot backed by the
// preview manager's parse cache. It is safe for concurrent reads.
type ExcelWorkbook struct {
	meta ExcelMetaResponse
	book *parsedExcelBook
}

// Format returns the workbook format ("xlsx" or "xls").
func (w *ExcelWorkbook) Format() string {
	if w == nil {
		return ""
	}
	return w.meta.Format
}

// Sheets returns a copy of the workbook's sheet metadata.
func (w *ExcelWorkbook) Sheets() []ExcelSheetMeta {
	if w == nil {
		return nil
	}
	out := make([]ExcelSheetMeta, len(w.meta.Sheets))
	copy(out, w.meta.Sheets)
	return out
}

// Meta returns a copy of the workbook metadata response.
func (w *ExcelWorkbook) Meta() ExcelMetaResponse {
	if w == nil {
		return ExcelMetaResponse{}
	}
	return ExcelMetaResponse{Sheets: w.Sheets(), Format: w.meta.Format}
}

// SheetView builds a full-sheet view applying the query filter, optional
// sort and freezeHeader row-0 semantics. It never mutates the cached workbook.
func (w *ExcelWorkbook) SheetView(sheetName, query string, sortCol int, sortAsc, freezeHeader bool) (*ExcelSheetView, error) {
	if w == nil || w.book == nil {
		return nil, errors.New("workbook unavailable")
	}
	sh, err := w.book.sheetByName(sheetName)
	if err != nil {
		return nil, err
	}
	if err := sh.ensureLoaded(); err != nil {
		return nil, err
	}
	return buildExcelSheetView(sh, query, sortCol, sortAsc, freezeHeader), nil
}

// OpenExcelWorkbook resolves entry locally (using RemoteCache for remote
// hosts, returning ErrRemoteConfirmRequired when confirmation is needed) and
// parses or reuses the cached workbook snapshot.
func (m *Manager) OpenExcelWorkbook(ctx context.Context, entry provider.Entry, confirm bool) (*ExcelWorkbook, error) {
	if m == nil {
		return nil, errors.New("preview manager unavailable")
	}
	if entry.Path == "" {
		return nil, errors.New("excel path is empty")
	}
	localPath, err := m.ResolveLocalArchive(ctx, entry, confirm)
	if err != nil {
		return nil, err
	}
	cacheID := fmt.Sprintf("%s|%s|%d|%d", entry.HostID, entry.Path, entry.ModTime.UnixNano(), entry.Size)
	book, err := m.excelCache.getOrParse(cacheID, localPath)
	if err != nil {
		return nil, err
	}
	return &ExcelWorkbook{meta: book.metaResponse(), book: book}, nil
}

type parsedExcelSheet struct {
	meta   ExcelSheetMeta
	rows   [][]string
	merges []ExcelMergeSpan

	loadMu  sync.Mutex
	loaded  bool
	loadErr error
	lazy    *xlsxLazySheet
}

func (s *parsedExcelSheet) ensureLoaded() error {
	if s == nil {
		return errors.New("worksheet not found")
	}
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	if s.loaded {
		return s.loadErr
	}
	if s.lazy == nil {
		s.loaded = true
		return nil
	}
	rows, merges, truncated, err := s.lazy.src.loadSheet(s.lazy.name, s.lazy.part)
	if err != nil {
		s.loadErr = err
		s.loaded = true
		return err
	}
	s.rows = rows
	s.merges = merges
	if truncated {
		s.meta.Truncated = true
	}
	s.loaded = true
	return nil
}

type parsedExcelBook struct {
	key        string
	format     string
	sheets     []*parsedExcelSheet
	byName     map[string]*parsedExcelSheet
	lastAccess uint64
	src        *xlsxLazySource
}

type excelLoad struct {
	done    chan struct{}
	book    *parsedExcelBook
	err     error
	dropped bool
}

type excelCache struct {
	mu      sync.Mutex
	books   map[string]*parsedExcelBook
	loading map[string]*excelLoad
	clock   uint64
}

func newExcelCache() *excelCache {
	return &excelCache{
		books:   make(map[string]*parsedExcelBook),
		loading: make(map[string]*excelLoad),
	}
}

func (c *excelCache) getOrParse(cacheID, localPath string) (*parsedExcelBook, error) {
	c.mu.Lock()
	c.clock++
	if b, ok := c.books[cacheID]; ok {
		b.lastAccess = c.clock
		c.mu.Unlock()
		return b, nil
	}
	if ld, waiting := c.loading[cacheID]; waiting {
		c.mu.Unlock()
		<-ld.done
		if ld.err != nil {
			return nil, ld.err
		}
		return ld.book, nil
	}
	if c.loading == nil {
		c.loading = make(map[string]*excelLoad)
	}
	ld := &excelLoad{done: make(chan struct{})}
	c.loading[cacheID] = ld
	c.mu.Unlock()

	book, err := parseExcelFile(localPath)
	if err != nil {
		c.mu.Lock()
		delete(c.loading, cacheID)
		ld.err = err
		c.mu.Unlock()
		close(ld.done)
		return nil, err
	}
	book.key = cacheID

	c.mu.Lock()
	delete(c.loading, cacheID)
	c.clock++
	book.lastAccess = c.clock
	if !ld.dropped {
		c.books[cacheID] = book
		for len(c.books) > excelCacheCapacity {
			var victim *parsedExcelBook
			for _, b := range c.books {
				if b.key == cacheID {
					continue
				}
				if victim == nil || b.lastAccess < victim.lastAccess {
					victim = b
				}
			}
			if victim == nil {
				break
			}
			delete(c.books, victim.key)
		}
	}
	ld.book = book
	c.mu.Unlock()
	close(ld.done)
	return book, nil
}

func (c *excelCache) dropHosts(hosts map[provider.HostID]struct{}) {
	if c == nil || len(hosts) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.books {
		host, _, ok := strings.Cut(id, "|")
		if !ok {
			continue
		}
		if _, drop := hosts[provider.HostID(host)]; drop {
			delete(c.books, id)
		}
	}
	for id, ld := range c.loading {
		host, _, ok := strings.Cut(id, "|")
		if !ok {
			continue
		}
		if _, drop := hosts[provider.HostID(host)]; drop {
			ld.dropped = true
			delete(c.loading, id)
		}
	}
}

// ParseExcelMeta parses an Excel file and returns workbook sheet metadata.
func ParseExcelMeta(localPath string) (ExcelMetaResponse, error) {
	book, err := parseExcelFile(localPath)
	if err != nil {
		return ExcelMetaResponse{}, err
	}
	return book.metaResponse(), nil
}

func (b *parsedExcelBook) metaResponse() ExcelMetaResponse {
	metas := make([]ExcelSheetMeta, 0, len(b.sheets))
	for _, s := range b.sheets {
		metas = append(metas, s.meta)
	}
	return ExcelMetaResponse{
		Sheets: metas,
		Format: b.format,
	}
}

func (b *parsedExcelBook) sheetByName(sheetName string) (*parsedExcelSheet, error) {
	var sh *parsedExcelSheet
	if sheetName == "" && len(b.sheets) > 0 {
		sh = b.sheets[0]
	} else {
		sh = b.byName[sheetName]
	}
	if sh == nil {
		return nil, errors.New("worksheet not found")
	}
	return sh, nil
}

func buildExcelSheetView(sh *parsedExcelSheet, query string, sortCol int, sortAsc, freezeHeader bool) *ExcelSheetView {
	colLabels := make([]string, sh.meta.ColCount)
	for i := 0; i < sh.meta.ColCount; i++ {
		colLabels[i] = excelColName(i)
	}
	needle := strings.ToLower(strings.TrimSpace(query))
	hasTransform := needle != "" || sortCol >= 0
	view := &ExcelSheetView{
		Sheet:        sh.meta.Name,
		ColCount:     sh.meta.ColCount,
		ColLabels:    colLabels,
		RawRows:      len(sh.rows),
		Truncated:    sh.meta.Truncated,
		FreezeHeader: freezeHeader,
		HasTransform: hasTransform,
		rows:         sh.rows,
	}
	if !hasTransform {
		indices := make([]int, len(sh.rows))
		for i := range sh.rows {
			indices[i] = i
		}
		view.rowIndices = indices
		view.TotalRows = len(indices)
		if sh.merges != nil {
			view.Merges = append([]ExcelMergeSpan(nil), sh.merges...)
		} else {
			view.Merges = []ExcelMergeSpan{}
		}
		return view
	}

	// Filtered and/or sorted view. Keep original row 0 pinned and excluded
	// from matching/sorting when freezeHeader is active.
	startIdx := 0
	headerIdx := -1
	if freezeHeader && len(sh.rows) > 0 {
		headerIdx = 0
		startIdx = 1
	}
	matched := make([]int, 0, len(sh.rows))
	for i := startIdx; i < len(sh.rows); i++ {
		r := sh.rows[i]
		if needle != "" {
			found := false
			for _, cell := range r {
				if strings.Contains(strings.ToLower(cell), needle) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		matched = append(matched, i)
	}
	if sortCol >= 0 {
		sort.SliceStable(matched, func(i, j int) bool {
			ri, rj := sh.rows[matched[i]], sh.rows[matched[j]]
			var av, bv string
			if sortCol < len(ri) {
				av = ri[sortCol]
			}
			if sortCol < len(rj) {
				bv = rj[sortCol]
			}
			cmp := compareSmartCell(av, bv)
			if sortAsc {
				return cmp < 0
			}
			return cmp > 0
		})
	}
	if headerIdx >= 0 {
		combined := make([]int, 0, len(matched)+1)
		combined = append(combined, headerIdx)
		combined = append(combined, matched...)
		view.rowIndices = combined
	} else {
		view.rowIndices = matched
	}
	view.TotalRows = len(view.rowIndices)
	view.Merges = []ExcelMergeSpan{} // merges disabled during filtered/sorted view
	return view
}

func (b *parsedExcelBook) querySheet(sheetName string, offset, limit int, query string, sortCol int, sortAsc bool, freezeHeader bool) (ExcelSheetPageResponse, error) {
	sh, err := b.sheetByName(sheetName)
	if err != nil {
		return ExcelSheetPageResponse{}, err
	}
	if err := sh.ensureLoaded(); err != nil {
		return ExcelSheetPageResponse{}, err
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 2000 {
		limit = excelDefaultPageSize
	}
	view := buildExcelSheetView(sh, query, sortCol, sortAsc, freezeHeader)
	total := view.TotalRows
	end := offset + limit
	if end > total {
		end = total
	}
	pageRows := make([][]string, 0, max(0, end-offset))
	indices := make([]int, 0, max(0, end-offset))
	if offset < total {
		for i := offset; i < end; i++ {
			pageRows = append(pageRows, view.RowAt(i))
			indices = append(indices, view.OriginalRow(i))
		}
	}
	merges := []ExcelMergeSpan{}
	if !view.HasTransform {
		for _, m := range sh.merges {
			if m.EndRow >= offset && m.StartRow < end {
				merges = append(merges, m)
			}
		}
	}
	return ExcelSheetPageResponse{
		Sheet:      sh.meta.Name,
		Offset:     offset,
		Limit:      limit,
		TotalRows:  total,
		RawRows:    view.RawRows,
		ColCount:   sh.meta.ColCount,
		ColLabels:  view.ColLabels,
		Rows:       pageRows,
		RowIndices: indices,
		Merges:     merges,
		Truncated:  sh.meta.Truncated,
		HasMore:    end < total,
	}, nil
}

func compareSmartCell(a, b string) int {
	fa, ea := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(a), ",", ""), 64)
	fb, eb := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(b), ",", ""), 64)
	if ea == nil && eb == nil {
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func parseExcelFile(localPath string) (*parsedExcelBook, error) {
	ext := strings.ToLower(filepath.Ext(localPath))
	if ext == ".xls" {
		return parseLegacyXLS(localPath)
	}
	return parseModernXLSX(localPath)
}

// xlsxSheetsWithMerges cheaply reports which worksheet XML parts contain a
// <mergeCells> element. excelize.GetMergeCells scans the entire sheet XML even
// when a sheet has no merges (~140 ms and 100 MB of allocations for a 10k-row
// sheet); skipping it for merge-free sheets cuts large-sheet parsing roughly
// in half. A nil map means detection failed and callers should fall back to
// excelize for every sheet.
func xlsxSheetsWithMerges(localPath string) map[string]bool {
	zr, err := zip.OpenReader(localPath)
	if err != nil {
		return nil
	}
	defer zr.Close()
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}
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
		return nil
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			RID  string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(wbData, &wb); err != nil {
		return nil
	}
	relsData, ok := readEntry("xl/_rels/workbook.xml.rels")
	if !ok {
		return nil
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil
	}
	targets := make(map[string]string, len(rels.Items))
	for _, r := range rels.Items {
		t := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(t, "xl/") {
			t = path.Clean("xl/" + t)
		}
		targets[r.ID] = t
	}
	out := make(map[string]bool, len(wb.Sheets))
	for _, sh := range wb.Sheets {
		target := targets[sh.RID]
		f := files[target]
		if f == nil {
			return nil
		}
		rc, err := f.Open()
		if err != nil {
			return nil
		}
		has, scanErr := streamContains(rc, []byte("<mergeCells"))
		rc.Close()
		if scanErr != nil {
			return nil
		}
		out[sh.Name] = has
	}
	return out
}

func streamContains(r io.Reader, needle []byte) (bool, error) {
	if len(needle) == 0 {
		return true, nil
	}
	keep := len(needle) - 1
	buf := make([]byte, 64*1024+keep)
	overlap := 0
	for {
		n, err := r.Read(buf[overlap:])
		if n > 0 {
			window := buf[:overlap+n]
			if bytes.Contains(window, needle) {
				return true, nil
			}
			if keep > 0 {
				if len(window) >= keep {
					copy(buf[:keep], window[len(window)-keep:])
					overlap = keep
				} else {
					copy(buf[:len(window)], window)
					overlap = len(window)
				}
			}
		}
		if err == io.EOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
}

func parseModernXLSX(localPath string) (*parsedExcelBook, error) {
	if book, ok := parseModernXLSXFast(localPath); ok {
		return book, nil
	}
	return parseModernXLSXExcelize(localPath)
}

func parseModernXLSXExcelize(localPath string) (*parsedExcelBook, error) {
	f, err := excelize.OpenFile(localPath)
	if err != nil {
		// Fallback to legacy BIFF8 reader in case an .xls file was misnamed.
		if book, xlsErr := parseLegacyXLS(localPath); xlsErr == nil {
			return book, nil
		}
		return nil, fmt.Errorf("failed to open Excel file: %w", err)
	}
	defer f.Close()

	sheetList := f.GetSheetList()
	book := &parsedExcelBook{
		format: "xlsx",
		sheets: make([]*parsedExcelSheet, 0, len(sheetList)),
		byName: make(map[string]*parsedExcelSheet, len(sheetList)),
	}

	mergeMap := xlsxSheetsWithMerges(localPath)
	for _, name := range sheetList {
		rowsIter, err := f.Rows(name)
		if err != nil {
			continue
		}
		var rows [][]string
		maxCols := 0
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
			if len(cols) > maxCols {
				maxCols = len(cols)
			}
			rows = append(rows, cols)
		}
		_ = rowsIter.Close()

		var merges []ExcelMergeSpan
		hasMerges, mergeKnown := false, false
		if mergeMap != nil {
			hasMerges, mergeKnown = mergeMap[name]
		}
		if !mergeKnown || hasMerges {
			if mergedCells, err := f.GetMergeCells(name); err == nil {
				for _, mc := range mergedCells {
					sCol, sRow, err1 := excelize.CellNameToCoordinates(mc.GetStartAxis())
					eCol, eRow, err2 := excelize.CellNameToCoordinates(mc.GetEndAxis())
					if err1 == nil && err2 == nil && sRow >= 1 && sCol >= 1 && eRow >= sRow && eCol >= sCol {
						span := ExcelMergeSpan{
							StartRow: sRow - 1,
							StartCol: sCol - 1,
							EndRow:   eRow - 1,
							EndCol:   eCol - 1,
						}
						if span.StartRow < excelMaxRowsPerSheet && span.StartCol < excelMaxColsPerSheet {
							if span.EndCol+1 > maxCols && span.EndCol < excelMaxColsPerSheet {
								maxCols = span.EndCol + 1
							}
							merges = append(merges, span)
						}
					}
				}
			}
		}

		sh := &parsedExcelSheet{
			meta: ExcelSheetMeta{
				Name:      name,
				RowCount:  len(rows),
				ColCount:  maxCols,
				Truncated: truncated,
			},
			rows:   rows,
			merges: merges,
		}
		book.sheets = append(book.sheets, sh)
		book.byName[name] = sh
	}
	return book, nil
}

func parseLegacyXLS(localPath string) (*parsedExcelBook, error) {
	wb, err := xls.OpenFile(localPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open legacy .xls file: %w", err)
	}
	nSheets := wb.GetNumberSheets()
	book := &parsedExcelBook{
		format: "xls",
		sheets: make([]*parsedExcelSheet, 0, nSheets),
		byName: make(map[string]*parsedExcelSheet, nSheets),
	}

	for i := 0; i < nSheets; i++ {
		sh, err := wb.GetSheet(i)
		if err != nil || sh == nil {
			continue
		}
		name := sh.GetName()
		if name == "" {
			name = fmt.Sprintf("Sheet%d", i+1)
		}
		numRows := sh.GetNumberRows()
		truncated := false
		if numRows > excelMaxRowsPerSheet {
			numRows = excelMaxRowsPerSheet
			truncated = true
		}
		rows := make([][]string, 0, numRows)
		maxCols := 0
		for r := 0; r < numRows; r++ {
			rowObj, rerr := sh.GetRow(r)
			if rerr != nil || rowObj == nil {
				rows = append(rows, []string{})
				continue
			}
			cols := rowObj.GetCols()
			limitCols := len(cols)
			if limitCols > excelMaxColsPerSheet {
				limitCols = excelMaxColsPerSheet
				truncated = true
			}
			vals := make([]string, limitCols)
			for c := 0; c < limitCols; c++ {
				if cols[c] != nil {
					vals[c] = cols[c].GetString()
				}
			}
			// Trim trailing empty cells to keep memory tight.
			for len(vals) > 0 && vals[len(vals)-1] == "" {
				vals = vals[:len(vals)-1]
			}
			if len(vals) > maxCols {
				maxCols = len(vals)
			}
			rows = append(rows, vals)
		}

		parsed := &parsedExcelSheet{
			meta: ExcelSheetMeta{
				Name:      name,
				RowCount:  len(rows),
				ColCount:  maxCols,
				Truncated: truncated,
			},
			rows: rows,
		}
		book.sheets = append(book.sheets, parsed)
		book.byName[name] = parsed
	}
	return book, nil
}
