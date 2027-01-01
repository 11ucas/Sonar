package pdfnative

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestBundledPDFiumWASM(t *testing.T) {
	wasm, err := bundledPDFiumWASM()
	if err != nil {
		t.Fatal(err)
	}
	if len(wasm) != 6000059 {
		t.Fatalf("wasm length = %d, want 6000059", len(wasm))
	}
	if len(wasm) < 4 || wasm[0] != 0 || wasm[1] != 'a' || wasm[2] != 's' || wasm[3] != 'm' {
		t.Fatalf("wasm magic = %q", wasm[:4])
	}
}

func TestEngineCompilationCache(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pdfium-cache")
	e, err := New(Config{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	found := false
	if err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Type().IsRegular() {
			info, ierr := d.Info()
			if ierr == nil && info.Size() > 0 {
				found = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("compilation cache directory %s was not populated", dir)
	}
	// A second engine must reuse the persisted cache without error.
	e2, err := New(Config{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := e2.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}
