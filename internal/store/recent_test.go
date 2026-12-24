package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentOpensCRUDAndOrdering(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	ctx := context.Background()
	base := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

	workDir := filepath.Join(t.TempDir(), "work")
	pOld := filepath.Join(workDir, "old.txt")
	pMid := filepath.Join(workDir, "mid.txt")
	pNew := filepath.Join(workDir, "new.txt")

	if err := st.RecordFileOpen(ctx, "local", pOld, base.Add(-10*24*time.Hour)); err != nil {
		t.Fatalf("RecordFileOpen old: %v", err)
	}
	if err := st.RecordFileOpen(ctx, "local", pMid, base.Add(-2*time.Hour)); err != nil {
		t.Fatalf("RecordFileOpen mid: %v", err)
	}
	if err := st.RecordFileOpen(ctx, "local", pNew, base.Add(-2*time.Minute)); err != nil {
		t.Fatalf("RecordFileOpen new: %v", err)
	}
	// Recording an older timestamp must not regress a newer opened_at.
	if err := st.RecordFileOpen(ctx, "local", pNew, base.Add(-3*time.Hour)); err != nil {
		t.Fatalf("RecordFileOpen older overwrite: %v", err)
	}

	since := base.Add(-7 * 24 * time.Hour)
	recs, err := st.ListRecentOpens(ctx, "local", since, 10)
	if err != nil {
		t.Fatalf("ListRecentOpens: %v", err)
	}
	if len(recs) != 2 {
		t.Fatalf("expected 2 records within 7 days, got %d: %+v", len(recs), recs)
	}
	if recs[0].Path != pNew || !recs[0].OpenedAt.Equal(base.Add(-2*time.Minute)) {
		t.Fatalf("unexpected first record: %+v", recs[0])
	}
	if recs[1].Path != pMid {
		t.Fatalf("unexpected second record: %+v", recs[1])
	}

	// Rename moves timestamp to the destination path.
	pRenamed := filepath.Join(workDir, "renamed.txt")
	if err := st.RenameRecentOpen(ctx, "local", pMid, pRenamed); err != nil {
		t.Fatalf("RenameRecentOpen: %v", err)
	}
	recs, err = st.ListRecentOpens(ctx, "local", since, 10)
	if err != nil {
		t.Fatalf("ListRecentOpens after rename: %v", err)
	}
	if len(recs) != 2 || recs[1].Path != pRenamed {
		t.Fatalf("expected renamed path in results, got %+v", recs)
	}

	// DeletePath removes subtree entries from recent_opens too.
	if err := st.DeletePath(ctx, "local", workDir); err != nil {
		t.Fatalf("DeletePath: %v", err)
	}
	recs, err = st.ListRecentOpens(ctx, "local", time.Time{}, 10)
	if err != nil {
		t.Fatalf("ListRecentOpens after delete: %v", err)
	}
	if len(recs) != 0 {
		t.Fatalf("expected 0 records after subtree delete, got %d", len(recs))
	}

	// PruneRecentOpens drops entries older than cutoff.
	_ = st.RecordFileOpen(ctx, "local", pOld, base.Add(-30*24*time.Hour))
	_ = st.RecordFileOpen(ctx, "local", pNew, base.Add(-1*time.Minute))
	if err := st.PruneRecentOpens(ctx, base.Add(-7*24*time.Hour)); err != nil {
		t.Fatalf("PruneRecentOpens: %v", err)
	}
	recs, err = st.ListRecentOpens(ctx, "local", time.Time{}, 10)
	if err != nil {
		t.Fatalf("ListRecentOpens after prune: %v", err)
	}
	if len(recs) != 1 || recs[0].Path != pNew {
		t.Fatalf("expected only pNew after prune, got %+v", recs)
	}
}
