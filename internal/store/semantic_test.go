package store

import (
	"context"
	"database/sql"
	"math"
	"path/filepath"
	"testing"
)

func TestSemanticStorageMigrationReplaceAndDelete(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "semantic.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var version int
	if err := st.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 14 || currentSchemaVersion != 14 {
		t.Fatalf("user_version = %d, want 14", version)
	}
	files, chunks, err := st.SemanticIndexCounts(ctx)
	if err != nil || files != 0 || chunks != 0 {
		t.Fatalf("initial counts = %d/%d err=%v", files, chunks, err)
	}

	state := SemanticFileState{
		HostID: "local", Path: "/root/notes.md", ModTimeNs: 1234, Size: 99,
		ContentHash: "filehash", Model: "test-model", Dim: 3, IndexedAt: 500,
	}
	err = st.ReplaceSemanticFile(ctx, state, []SemanticChunkRecord{
		{ChunkIndex: 0, Text: "alpha text", TextHash: "h0", Embedding: []float32{1, 0, 0}},
		{ChunkIndex: 1, Text: "beta text", TextHash: "h1", Embedding: []float32{0, 1, 0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.GetSemanticFileState(ctx, "local", "/root/notes.md")
	if err != nil || !ok {
		t.Fatalf("state ok=%v err=%v", ok, err)
	}
	if got != (SemanticFileState{
		HostID: "local", Path: "/root/notes.md", ModTimeNs: 1234, Size: 99,
		ContentHash: "filehash", Model: "test-model", Dim: 3, ChunkCount: 2, IndexedAt: 500,
	}) {
		t.Fatalf("state = %+v", got)
	}
	vectors, err := st.ListSemanticVectors(ctx, "local", "test-model", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 2 || vectors[0].Path != "/root/notes.md" || vectors[0].ChunkIndex != 0 ||
		vectors[1].Text != "beta text" || math.Abs(float64(vectors[1].Embedding[1])-1) > 1e-6 {
		t.Fatalf("vectors = %+v", vectors)
	}
	if none, err := st.ListSemanticVectors(ctx, "local", "other-model", 3); err != nil || len(none) != 0 {
		t.Fatalf("model filter: %+v err=%v", none, err)
	}
	if none, err := st.ListSemanticVectors(ctx, "local", "test-model", 4); err != nil || len(none) != 0 {
		t.Fatalf("dim filter: %+v err=%v", none, err)
	}

	// Reindexing replaces stale chunks instead of appending.
	state.ModTimeNs = 2222
	state.IndexedAt = 600
	if err := st.ReplaceSemanticFile(ctx, state, []SemanticChunkRecord{
		{ChunkIndex: 0, Text: "fresh", TextHash: "h2", Embedding: []float32{0, 0, 1}},
	}); err != nil {
		t.Fatal(err)
	}
	files, chunks, err = st.SemanticIndexCounts(ctx)
	if err != nil || files != 1 || chunks != 1 {
		t.Fatalf("reindex counts = %d/%d err=%v", files, chunks, err)
	}
	vectors, err = st.ListSemanticVectors(ctx, "local", "test-model", 3)
	if err != nil || len(vectors) != 1 || vectors[0].Text != "fresh" || vectors[0].ChunkIndex != 0 {
		t.Fatalf("stale chunk remained: %+v err=%v", vectors, err)
	}

	// Empty chunk list deletes the file state and chunks.
	if err := st.ReplaceSemanticFile(ctx, state, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := st.GetSemanticFileState(ctx, "local", "/root/notes.md"); err != nil || ok {
		t.Fatalf("empty replace left state: ok=%v err=%v", ok, err)
	}

	// DeletePath removes semantic data for the subtree only.
	for _, p := range []string{"/root/a/one.md", "/root/a/two.md", "/root/b/keep.md"} {
		if err := st.ReplaceSemanticFile(ctx, SemanticFileState{
			HostID: "local", Path: p, Model: "m", Dim: 2, IndexedAt: 1,
		}, []SemanticChunkRecord{{ChunkIndex: 0, Text: p, TextHash: "h", Embedding: []float32{1, 0}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.DeletePath(ctx, "local", "/root/a"); err != nil {
		t.Fatal(err)
	}
	states, err := st.ListSemanticFileStatesUnder(ctx, "local", "/root")
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 1 {
		t.Fatalf("subtree delete left states: %+v", states)
	}
	if _, ok := states["/root/b/keep.md"]; !ok {
		t.Fatalf("unrelated state deleted: %+v", states)
	}

	if err := st.DeleteSemanticFile(ctx, "local", "/root/b/keep.md"); err != nil {
		t.Fatal(err)
	}
	if files, chunks, err := st.SemanticIndexCounts(ctx); err != nil || files != 0 || chunks != 0 {
		t.Fatalf("final counts = %d/%d err=%v", files, chunks, err)
	}

	if err := st.ReplaceSemanticFile(ctx, SemanticFileState{
		HostID: "local", Path: "/x.md", Model: "m", Dim: 2, IndexedAt: 1,
	}, []SemanticChunkRecord{{ChunkIndex: 0, Text: "x", TextHash: "h", Embedding: []float32{1, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearSemanticIndex(ctx); err != nil {
		t.Fatal(err)
	}
	if files, chunks, err := st.SemanticIndexCounts(ctx); err != nil || files != 0 || chunks != 0 {
		t.Fatalf("clear counts = %d/%d err=%v", files, chunks, err)
	}
}

func TestSemanticMigrationFromV12(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "v12.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceSemanticFile(ctx, SemanticFileState{
		HostID: "local", Path: "/old.md", Model: "m", Dim: 2, IndexedAt: 1,
	}, []SemanticChunkRecord{{ChunkIndex: 0, Text: "old", TextHash: "h", Embedding: []float32{1, 0}}}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"DROP TABLE semantic_chunks",
		"DROP TABLE semantic_files",
		"PRAGMA user_version = 12",
	} {
		if _, err := raw.Exec(q); err != nil {
			raw.Close()
			t.Fatal(err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var version int
	if err := reopened.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 14 {
		t.Fatalf("user_version = %d, want 14", version)
	}
	if _, ok, err := reopened.GetSemanticFileState(ctx, "local", "/old.md"); err != nil || ok {
		t.Fatalf("dropped semantic data unexpectedly present: ok=%v err=%v", ok, err)
	}
	if err := reopened.ReplaceSemanticFile(ctx, SemanticFileState{
		HostID: "local", Path: "/new.md", Model: "m", Dim: 2, IndexedAt: 2,
	}, []SemanticChunkRecord{{ChunkIndex: 0, Text: "new", TextHash: "h", Embedding: []float32{1, 0}}}); err != nil {
		t.Fatalf("semantic tables not recreated: %v", err)
	}
}
