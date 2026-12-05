package preview

import (
	"errors"
	"fmt"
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

// ExcelMetaResponse is returned by /api/excel/meta.
type ExcelMetaResponse struct {
	Sheets []ExcelSheetMeta `json:"sheets"`
	Format string           `json:"format"` // "xlsx" | "xls"
}

// ExcelSheetPageResponse is returned by /api/excel/sheet.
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

type parsedExcelSheet struct {
	meta   ExcelSheetMeta
	rows   [][]string
	merges []ExcelMergeSpan
}

type parsedExcelBook struct {
	key        string
	format     string
	sheets     []*parsedExcelSheet
	byName     map[string]*parsedExcelSheet
	lastAccess uint64
}

type excelCache struct {
	mu    sync.Mutex
	books map[string]*parsedExcelBook
	clock uint64
}

func newExcelCache() *excelCache {
	return &excelCache{books: make(map[string]*parsedExcelBook)}
}

func (c *excelCache) getOrParse(cacheID, localPath string) (*parsedExcelBook, error) {
	c.mu.Lock()
	c.clock++
	if b, ok := c.books[cacheID]; ok {
		b.lastAccess = c.clock
		c.mu.Unlock()
		return b, nil
	}
	c.mu.Unlock()

	book, err := parseExcelFile(localPath)
	if err != nil {
		return nil, err
	}
	book.key = cacheID

	c.mu.Lock()
	c.clock++
	book.lastAccess = c.clock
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
	c.mu.Unlock()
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

func (b *parsedExcelBook) querySheet(sheetName string, offset, limit int, query string, sortCol int, sortAsc bool, freezeHeader bool) (ExcelSheetPageResponse, error) {
	var sh *parsedExcelSheet
	if sheetName == "" && len(b.sheets) > 0 {
		sh = b.sheets[0]
	} else {
		sh = b.byName[sheetName]
	}
	if sh == nil {
		return ExcelSheetPageResponse{}, errors.New("worksheet not found")
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 2000 {
		limit = excelDefaultPageSize
	}

	needle := strings.ToLower(strings.TrimSpace(query))
	hasTransform := needle != "" || sortCol >= 0

	colLabels := make([]string, sh.meta.ColCount)
	for i := 0; i < sh.meta.ColCount; i++ {
		colLabels[i] = excelColName(i)
	}

	if !hasTransform {
		total := len(sh.rows)
		end := offset + limit
		if end > total {
			end = total
		}
		var pageRows [][]string
		var indices []int
		if offset < total {
			pageRows = sh.rows[offset:end]
			indices = make([]int, end-offset)
			for i := offset; i < end; i++ {
				indices[i-offset] = i
			}
		} else {
			pageRows = [][]string{}
			indices = []int{}
		}
		// Include merges that intersect the returned row window.
		var merges []ExcelMergeSpan
		for _, m := range sh.merges {
			if m.EndRow >= offset && m.StartRow < end {
				merges = append(merges, m)
			}
		}
		if merges == nil {
			merges = []ExcelMergeSpan{}
		}
		return ExcelSheetPageResponse{
			Sheet:      sh.meta.Name,
			Offset:     offset,
			Limit:      limit,
			TotalRows:  total,
			RawRows:    total,
			ColCount:   sh.meta.ColCount,
			ColLabels:  colLabels,
			Rows:       pageRows,
			RowIndices: indices,
			Merges:     merges,
			Truncated:  sh.meta.Truncated,
			HasMore:    end < total,
		}, nil
	}

	// Filtered and/or sorted view. Keep row 0 pinned if freezeHeader is active.
	type indexedRow struct {
		idx int
		row []string
	}
	startIdx := 0
	var headerItem *indexedRow
	if freezeHeader && len(sh.rows) > 0 {
		headerItem = &indexedRow{idx: 0, row: sh.rows[0]}
		startIdx = 1
	}

	matched := make([]indexedRow, 0, len(sh.rows))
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
		matched = append(matched, indexedRow{idx: i, row: r})
	}

	if sortCol >= 0 {
		sort.SliceStable(matched, func(i, j int) bool {
			var av, bv string
			if sortCol < len(matched[i].row) {
				av = matched[i].row[sortCol]
			}
			if sortCol < len(matched[j].row) {
				bv = matched[j].row[sortCol]
			}
			cmp := compareSmartCell(av, bv)
			if sortAsc {
				return cmp < 0
			}
			return cmp > 0
		})
	}

	combined := matched
	if headerItem != nil {
		combined = make([]indexedRow, 0, len(matched)+1)
		combined = append(combined, *headerItem)
		combined = append(combined, matched...)
	}

	total := len(combined)
	end := offset + limit
	if end > total {
		end = total
	}
	pageRows := make([][]string, 0, max(0, end-offset))
	indices := make([]int, 0, max(0, end-offset))
	for i := offset; i < end; i++ {
		pageRows = append(pageRows, combined[i].row)
		indices = append(indices, combined[i].idx)
	}

	return ExcelSheetPageResponse{
		Sheet:      sh.meta.Name,
		Offset:     offset,
		Limit:      limit,
		TotalRows:  total,
		RawRows:    len(sh.rows),
		ColCount:   sh.meta.ColCount,
		ColLabels:  colLabels,
		Rows:       pageRows,
		RowIndices: indices,
		Merges:     []ExcelMergeSpan{}, // merges disabled during filtered/sorted view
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

func parseModernXLSX(localPath string) (*parsedExcelBook, error) {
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
