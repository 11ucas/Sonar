package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestListDirSkipsLegacyStubWhenMaterializedSiblingExists(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Doc.pdf"), []byte("pdf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".Doc.pdf.icloud"), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "Doc.pdf" {
		t.Fatalf("expected only materialized Doc.pdf, got %+v", entries)
	}
}
