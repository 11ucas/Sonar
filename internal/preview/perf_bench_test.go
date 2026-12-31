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
	p := filepath.Join(b.TempDir(), "archive.zip")
	f, err := os.Create(p)
	if err != nil {
		b.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i := 0; i < 10000; i++ {
		w, err := zw.Create(fmt.Sprintf("dir_%02d/file_%05d.txt", i%10, i))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write([]byte("hello")); err != nil {
			b.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return p
}

// BenchmarkExtractZip10k guards archive extraction overhead for 10,000 entries.
func BenchmarkExtractZip10k(b *testing.B) {
	if testing.Short() {
		b.Skip("extracts 10k entries")
	}
	archivePath := perfWriteZip10k(b)
	dest := filepath.Join(b.TempDir(), "out")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := ExtractArchive(archivePath, "archive.zip", "", dest); err != nil {
			b.Fatal(err)
		}
		if err := os.RemoveAll(dest); err != nil {
			b.Fatal(err)
		}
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
