//go:build e2e

package e2e_test

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
)

func createArchiveExtractZip(t *testing.T, path string, entries int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for i := 0; i < entries; i++ {
		name := fmt.Sprintf("dir-%02d/file-%04d.txt", i/32, i)
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintf(w, "sonar archive extraction e2e %04d\n", i); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func assertNoArchiveExtractStaging(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".sonar-extract-") {
			return fmt.Errorf("leftover extraction staging entry: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestE2EArchiveExtractPublishesAndMerges(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "bundle.zip")
	createArchiveExtractZip(t, archivePath, 512)

	newDest := filepath.Join(root, "bundle")
	res, err := preview.ExtractArchiveWithPassword(archivePath, "bundle.zip", "", newDest, nil)
	if err != nil {
		t.Fatalf("extract new destination: %v", err)
	}
	if res.DestDir != newDest || res.ExtractedFiles != 512 {
		t.Fatalf("unexpected extraction result: %+v", res)
	}
	if got, err := os.ReadFile(filepath.Join(newDest, "dir-00", "file-0000.txt")); err != nil || string(got) != "sonar archive extraction e2e 0000\n" {
		t.Fatalf("extracted file-0000 = %q err=%v", got, err)
	}
	assertNoArchiveExtractStaging(t, root)

	mergeDest := filepath.Join(root, "merged")
	if err := os.MkdirAll(filepath.Join(mergeDest, "dir-00"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mergeDest, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mergeDest, "dir-00", "keep.txt"), []byte("nested-keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mergeDest, "dir-00", "file-0000.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err = preview.ExtractArchiveWithPassword(archivePath, "bundle.zip", "", mergeDest, nil)
	if err != nil {
		t.Fatalf("extract into existing destination: %v", err)
	}
	if res.ExtractedFiles != 512 {
		t.Fatalf("merged extracted files = %d, want 512", res.ExtractedFiles)
	}
	for path, want := range map[string]string{
		"keep.txt":             "keep",
		"dir-00/keep.txt":      "nested-keep",
		"dir-00/file-0000.txt": "sonar archive extraction e2e 0000\n",
		"dir-15/file-0511.txt": "sonar archive extraction e2e 0511\n",
	} {
		got, err := os.ReadFile(filepath.Join(mergeDest, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Fatalf("merged %s = %q err=%v, want %q", path, got, err, want)
		}
	}
	assertNoArchiveExtractStaging(t, root)
}
