package preview

import (
	"archive/zip"
	"fmt"
	"os"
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

func perfWriteZip10k(b *testing.B) string {
	b.Helper()
	path := filepath.Join(b.TempDir(), "archive-10k.zip")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	zw := zip.NewWriter(f)
	payload := make([]byte, 256)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	for i := 0; i < 10_000; i++ {
		w, err := zw.Create(fmt.Sprintf("dir_%02d/file_%05d.txt", i%10, i))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write(payload); err != nil {
			b.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return path
}

// BenchmarkExtractZip10k guards extraction overhead for a 10,000-entry ZIP
// through the desktop staging and publish path.
func BenchmarkExtractZip10k(b *testing.B) {
	if testing.Short() {
		b.Skip("extracts 10k entries")
	}
	zipPath := perfWriteZip10k(b)
	root := b.TempDir()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		res, err := ExtractArchiveWithPassword(zipPath, "archive-10k.zip", "", dest, nil)
		if err != nil {
			b.Fatal(err)
		}
		if res.ExtractedFiles != 10_000 {
			b.Fatalf("extracted=%d want 10000", res.ExtractedFiles)
		}
		b.StopTimer()
		if err := os.RemoveAll(dest); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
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
