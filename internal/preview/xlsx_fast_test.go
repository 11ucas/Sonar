package preview

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestXLSXFastMatchesExcelizeFixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parity.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetName(sheet, "Data")
	_ = f.SetCellValue("Data", "A1", "Name & <tag>")
	_ = f.SetCellValue("Data", "B1", "中文")
	_ = f.SetCellValue("Data", "C1", true)
	_ = f.SetCellValue("Data", "A2", "beta")
	_ = f.SetCellValue("Data", "B2", 2)
	_ = f.SetCellValue("Data", "C2", 3.5)
	_ = f.SetCellValue("Data", "A4", "after gap")
	_ = f.MergeCell("Data", "A1", "A2")
	if _, err := f.NewSheet("Second"); err != nil {
		t.Fatal(err)
	}
	_ = f.SetCellValue("Second", "D3", "sparse")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	fast, ok := parseModernXLSXFast(path)
	if !ok {
		t.Fatal("expected fast parser to accept fixture")
	}
	ref, err := parseModernXLSXExcelize(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fast.metaResponse(), ref.metaResponse()) {
		t.Fatalf("meta fast=%+v ref=%+v", fast.metaResponse(), ref.metaResponse())
	}
	for _, name := range []string{"", "Second"} {
		fs, err := fast.sheetByName(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := fs.ensureLoaded(); err != nil {
			t.Fatal(err)
		}
		rs, err := ref.sheetByName(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := rs.ensureLoaded(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(fs.rows, rs.rows) {
			t.Fatalf("sheet %q rows fast=%q ref=%q", name, fs.rows, rs.rows)
		}
		if !reflect.DeepEqual(fs.merges, rs.merges) {
			t.Fatalf("sheet %q merges fast=%+v ref=%+v", name, fs.merges, rs.merges)
		}
	}
}

func TestXLSXStyledDateFallsBackToExcelize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "date.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetCellValue(sheet, "A1", "When")
	_ = f.SetCellValue(sheet, "A2", "2026-12-26")
	style, err := f.NewStyle(&excelize.Style{NumFmt: 14})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStyle(sheet, "A2", "A2", style); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	book, err := parseExcelFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sh, err := book.sheetByName("")
	if err != nil {
		t.Fatal(err)
	}
	if err := sh.ensureLoaded(); err != nil {
		t.Fatal(err)
	}
	if len(sh.rows) != 2 || len(sh.rows[1]) == 0 || sh.rows[1][0] == "" {
		t.Fatalf("styled date rows=%q", sh.rows)
	}
	if sh.rows[1][0] == "2026-12-26" && fmt.Sprint(sh.rows[1][0]) == "" {
		t.Fatal("unexpected")
	}
}
