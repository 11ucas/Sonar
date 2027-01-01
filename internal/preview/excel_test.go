package preview

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/xuri/excelize/v2"
)

func writeTypedExcelFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "typed.xlsx")
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetName(sheet, "Data")
	_ = f.SetCellValue("Data", "A1", "Name")
	_ = f.SetCellValue("Data", "B1", "Score")
	_ = f.SetCellValue("Data", "A2", "beta")
	_ = f.SetCellValue("Data", "B2", 2)
	_ = f.SetCellValue("Data", "A3", "Alpha")
	_ = f.SetCellValue("Data", "B3", 10)
	_ = f.SetCellValue("Data", "A4", "gamma")
	_ = f.SetCellValue("Data", "B4", 3)
	_ = f.MergeCell("Data", "A1", "B1")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return path
}

func TestTypedExcelWorkbookViewOrderingAndSnapshots(t *testing.T) {
	path := writeTypedExcelFixture(t)
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	ent, err := reg.Local().Stat(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	wb, err := mgr.OpenExcelWorkbook(context.Background(), ent, false)
	if err != nil {
		t.Fatal(err)
	}
	meta := wb.Meta()
	if meta.Format != "xlsx" || len(meta.Sheets) != 1 || meta.Sheets[0].Name != "Data" || meta.Sheets[0].RowCount != 4 || meta.Sheets[0].ColCount != 2 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	// Mutating returned metadata copies must not affect the workbook snapshot.
	meta.Sheets[0].Name = "mutated"
	if got := wb.Sheets()[0].Name; got != "Data" {
		t.Fatalf("workbook metadata was mutated: %q", got)
	}

	view, err := wb.SheetView("Data", "", -1, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if view.TotalRows != 4 || view.ColCount != 2 || !view.FreezeHeader || view.HasTransform || len(view.Merges) != 1 {
		t.Fatalf("unexpected base view: %+v", view)
	}
	// Mutating returned merge slice must not affect later views.
	view.Merges[0].EndCol = 99
	view2, _ := wb.SheetView("Data", "", -1, true, true)
	if view2.Merges[0] != (ExcelMergeSpan{StartRow: 0, StartCol: 0, EndRow: 0, EndCol: 1}) {
		t.Fatalf("merge slice mutation leaked: %+v", view2.Merges[0])
	}

	filtered, err := wb.SheetView("Data", "ALPHA", -1, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.TotalRows != 2 || filtered.OriginalRow(0) != 0 || filtered.RowAt(0)[0] != "Name" ||
		filtered.OriginalRow(1) != 2 || filtered.RowAt(1)[0] != "Alpha" || len(filtered.Merges) != 0 {
		t.Fatalf("unexpected filtered view: rows=%d header=%v row=%v merges=%v", filtered.TotalRows, filtered.RowAt(0), filtered.RowAt(1), filtered.Merges)
	}
	unfrozen, err := wb.SheetView("Data", "ALPHA", -1, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if unfrozen.TotalRows != 1 || unfrozen.OriginalRow(0) != 2 || unfrozen.RowAt(0)[0] != "Alpha" {
		t.Fatalf("unexpected unfrozen filter view: rows=%d row=%v", unfrozen.TotalRows, unfrozen.RowAt(0))
	}

	sorted, err := wb.SheetView("Data", "", 1, false, true)
	if err != nil {
		t.Fatal(err)
	}
	// freezeHeader pins Name row 0; remaining rows sort by Score descending: 10, 3, 2.
	if sorted.TotalRows != 4 || sorted.RowAt(0)[0] != "Name" ||
		sorted.RowAt(1)[0] != "Alpha" || sorted.RowAt(2)[0] != "gamma" || sorted.RowAt(3)[0] != "beta" {
		t.Fatalf("unexpected sorted view order: %v %v %v %v", sorted.RowAt(0), sorted.RowAt(1), sorted.RowAt(2), sorted.RowAt(3))
	}
	if _, err := wb.SheetView("Missing", "", -1, true, true); err == nil {
		t.Fatal("expected missing worksheet error")
	}
}

func TestTypedExcelWorkbookConcurrentAccess(t *testing.T) {
	path := writeTypedExcelFixture(t)
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	ent, err := reg.Local().Stat(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wb, err := mgr.OpenExcelWorkbook(context.Background(), ent, false)
			if err != nil {
				errs <- err
				return
			}
			for j := 0; j < 8; j++ {
				view, err := wb.SheetView("Data", "", 1, j%2 == 0, true)
				if err != nil {
					errs <- err
					return
				}
				if view.TotalRows != 4 || view.RowAt(0)[0] != "Name" {
					errs <- context.Canceled
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent typed excel access failed: %v", err)
	}
}
