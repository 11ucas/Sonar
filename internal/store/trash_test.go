package store

import (
	"context"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/trash"
)

func TestTrashRecordsPersistAndClear(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Now().Truncate(time.Nanosecond)
	rec := trash.Record{
		TrashPath:    "/home/a/.Trash/report.txt",
		OriginalPath: "/home/a/Documents/report.txt",
		DeletedAt:    at,
		Size:         42,
		IsDir:        false,
	}
	if err := st.UpsertTrashRecord(ctx, rec); err != nil {
		t.Fatal(err)
	}
	// Update the same trash path.
	rec.OriginalPath = "/home/a/Desktop/report.txt"
	if err := st.UpsertTrashRecord(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertTrashRecord(ctx, trash.Record{TrashPath: "/home/a/.Trash/folder", OriginalPath: "/home/a/folder", IsDir: true}); err != nil {
		t.Fatal(err)
	}
	recs, err := st.ListTrashRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 records, got %d: %+v", len(recs), recs)
	}
	var found bool
	for _, r := range recs {
		if r.TrashPath == rec.TrashPath {
			found = true
			if r.OriginalPath != rec.OriginalPath || r.Size != 42 || r.IsDir || !r.DeletedAt.Equal(at) {
				t.Fatalf("unexpected record: %+v", r)
			}
		}
		if r.TrashPath == "/home/a/.Trash/folder" && !r.IsDir {
			t.Fatalf("folder record should keep IsDir")
		}
	}
	if !found {
		t.Fatalf("missing upserted record")
	}
	if err := st.DeleteTrashRecords(ctx, []string{rec.TrashPath}); err != nil {
		t.Fatal(err)
	}
	recs, _ = st.ListTrashRecords(ctx)
	if len(recs) != 1 {
		t.Fatalf("expected 1 record after delete, got %+v", recs)
	}
	if err := st.ClearTrashRecords(ctx); err != nil {
		t.Fatal(err)
	}
	recs, _ = st.ListTrashRecords(ctx)
	if len(recs) != 0 {
		t.Fatalf("expected records cleared, got %+v", recs)
	}
}
