package preview

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func perfWriteLargeXLSX(b *testing.B, rows, cols int) string {
	b.Helper()
	path := filepath.Join(b.TempDir(), "large.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for r := 1; r <= rows; r++ {
		for c := 0; c < cols; c++ {
			cell, _ := excelize.CoordinatesToCellName(c+1, r)
			_ = f.SetCellValue(sheet, cell, fmt.Sprintf("r%d-c%d", r, c))
		}
	}
	if err := f.SaveAs(path); err != nil {
		b.Fatal(err)
	}
	_ = f.Close()
	return path
}

func BenchmarkParseExcelMeta10k(b *testing.B) {
	path := perfWriteLargeXLSX(b, 10000, 8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseExcelFile(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseExcel10kRows(b *testing.B) {
	path := perfWriteLargeXLSX(b, 10000, 8)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		book, err := parseExcelFile(path)
		if err != nil {
			b.Fatal(err)
		}
		sh, err := book.sheetByName("")
		if err != nil {
			b.Fatal(err)
		}
		if err := sh.ensureLoaded(); err != nil {
			b.Fatal(err)
		}
		if view := buildExcelSheetView(sh, "", -1, true, true); view.TotalRows != 10000 {
			b.Fatalf("rows=%d", view.TotalRows)
		}
	}
}
