package preview

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"

	"github.com/creatorKoo/zipcrypt"
)

func archiveTestWriteZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func archiveTestNoStagingLeftovers(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".sonar-extract-") || strings.HasPrefix(entry.Name(), "sonar-extract-") {
			t.Fatalf("staging leftover in %s: %s", dir, entry.Name())
		}
	}
}

func TestExtractArchiveWithPasswordFreshDestination(t *testing.T) {
	zipPath := archiveTestWriteZip(t, map[string]string{
		"a.txt":      "alpha",
		"dir/b.txt":  "beta",
		"dir/c/d.md": "deep",
	})
	tmp := t.TempDir()
	parent := filepath.Join(tmp, "new-parent")
	dest := filepath.Join(parent, "extracted")

	res, err := ExtractArchiveWithPassword(zipPath, "test.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	absDest, err := filepath.Abs(dest)
	if err != nil {
		t.Fatal(err)
	}
	if res.DestDir != absDest {
		t.Fatalf("DestDir = %q, want %q", res.DestDir, absDest)
	}
	if res.ExtractedFiles != 3 || res.TotalBytes != int64(len("alpha")+len("beta")+len("deep")) {
		t.Fatalf("unexpected result: %+v", res)
	}
	for rel, want := range map[string]string{
		"a.txt":      "alpha",
		"dir/b.txt":  "beta",
		"dir/c/d.md": "deep",
	} {
		got, err := os.ReadFile(filepath.Join(dest, rel))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, err=%v; want %q", rel, got, err, want)
		}
	}
	archiveTestNoStagingLeftovers(t, parent)
}

func TestExtractArchiveWithPasswordMergePreservesExistingPermissions(t *testing.T) {
	zipPath := archiveTestWriteZip(t, map[string]string{
		"keep.txt":       "replacement",
		"nested/new.txt": "fresh",
	})
	dest := t.TempDir()
	existingPath := filepath.Join(dest, "keep.txt")
	if err := os.WriteFile(existingPath, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(existingPath, 0o600); err != nil {
		t.Fatal(err)
	}
	untouchedPath := filepath.Join(dest, "untouched.txt")
	if err := os.WriteFile(untouchedPath, []byte("stay"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExtractArchiveWithPassword(zipPath, "test.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if res.ExtractedFiles != 2 || res.TotalBytes != int64(len("replacement")+len("fresh")) {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, err := os.ReadFile(existingPath)
	if err != nil || string(got) != "replacement" {
		t.Fatalf("keep.txt = %q err=%v", got, err)
	}
	if runtime.GOOS != "windows" {
		st, err := os.Stat(existingPath)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != 0o600 {
			t.Fatalf("keep.txt mode = %o, want 600", st.Mode().Perm())
		}
	}
	got, err = os.ReadFile(filepath.Join(dest, "nested", "new.txt"))
	if err != nil || string(got) != "fresh" {
		t.Fatalf("nested/new.txt = %q err=%v", got, err)
	}
	got, err = os.ReadFile(untouchedPath)
	if err != nil || string(got) != "stay" {
		t.Fatalf("untouched.txt = %q err=%v", got, err)
	}
	archiveTestNoStagingLeftovers(t, dest)
	archiveTestNoStagingLeftovers(t, filepath.Dir(dest))
}

func TestExtractArchiveWithPasswordSingleInnerEntry(t *testing.T) {
	zipPath := archiveTestWriteZip(t, map[string]string{
		"docs/a.txt": "chosen",
		"docs/b.txt": "other",
	})
	dest := filepath.Join(t.TempDir(), "single")
	res, err := ExtractArchiveWithPassword(zipPath, "test.zip", "docs/a.txt", dest, nil)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if res.ExtractedFiles != 1 || res.TotalBytes != int64(len("chosen")) {
		t.Fatalf("unexpected result: %+v", res)
	}
	got, err := os.ReadFile(filepath.Join(dest, "a.txt"))
	if err != nil || string(got) != "chosen" {
		t.Fatalf("a.txt = %q err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "b.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected second file: %v", err)
	}
}

func archiveTestWriteEncryptedZip(t *testing.T, password string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := zipcrypt.NewWriter(&buf)
	entry, err := writer.CreateWith(
		&zip.FileHeader{Name: "secret.txt", Method: zip.Deflate},
		zipcrypt.Options{Method: zipcrypt.AES256, Password: password},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, "protected"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "secret.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractArchiveWithPasswordFailureCleansStagingAndTarget(t *testing.T) {
	zipPath := archiveTestWriteEncryptedZip(t, "correct")
	wrong := "wrong"

	t.Run("new destination", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "created-parent")
		dest := filepath.Join(parent, "dest")
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &wrong); !IsArchivePasswordInvalid(err) {
			t.Fatalf("wrong password: got %v", err)
		}
		if _, err := os.Stat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("destination should not exist: %v", err)
		}
		if _, err := os.Stat(parent); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("created parent should be cleaned up: %v", err)
		}
	})

	t.Run("existing destination", func(t *testing.T) {
		parent := t.TempDir()
		dest := filepath.Join(parent, "dest")
		if err := os.MkdirAll(dest, 0o755); err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(dest, "sentinel.txt")
		if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &wrong); !IsArchivePasswordInvalid(err) {
			t.Fatalf("wrong password: got %v", err)
		}
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, nil); !errors.Is(err, ErrArchiveEncrypted) {
			t.Fatalf("missing password: got %v", err)
		}
		entries, err := os.ReadDir(dest)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Name() != "sentinel.txt" {
			t.Fatalf("destination polluted: %v", entries)
		}
		got, err := os.ReadFile(sentinel)
		if err != nil || string(got) != "keep" {
			t.Fatalf("sentinel = %q err=%v", got, err)
		}
		archiveTestNoStagingLeftovers(t, parent)
		archiveTestNoStagingLeftovers(t, dest)
	})

	t.Run("corrupt archive", func(t *testing.T) {
		badPath := filepath.Join(t.TempDir(), "bad.zip")
		if err := os.WriteFile(badPath, []byte("not a zip"), 0o600); err != nil {
			t.Fatal(err)
		}
		parent := t.TempDir()
		dest := filepath.Join(parent, "dest")
		if _, err := ExtractArchiveWithPassword(badPath, "bad.zip", "", dest, nil); err == nil {
			t.Fatal("expected corrupt archive error")
		}
		if _, err := os.Stat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("destination should not exist: %v", err)
		}
		archiveTestNoStagingLeftovers(t, parent)
	})
}

func TestExtractArchiveWithPasswordZipSlipLeavesNoResidue(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("../../escaped.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "pwned"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	dest := filepath.Join(parent, "dest")
	if _, err := ExtractArchiveWithPassword(zipPath, "evil.zip", "", dest, nil); err == nil {
		t.Fatal("expected zip-slip rejection")
	}
	if _, err := os.Stat(dest); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(parent), "escaped.txt")); err == nil {
		t.Fatal("escaped file was written")
	}
	archiveTestNoStagingLeftovers(t, parent)
}

func TestPublishArchiveCrossDeviceFallback(t *testing.T) {
	orig := renameArchivePath
	t.Cleanup(func() { renameArchivePath = orig })
	renameArchivePath = func(oldpath, newpath string) error {
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
	}

	t.Run("fresh destination", func(t *testing.T) {
		stage := t.TempDir()
		if err := os.MkdirAll(filepath.Join(stage, "dir"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(stage, "dir", "a.txt"), []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "out")
		gotDest, err := publishArchive(stage, dest)
		if err != nil {
			t.Fatalf("publish failed: %v", err)
		}
		if gotDest != dest {
			t.Fatalf("DestDir = %q, want %q", gotDest, dest)
		}
		got, err := os.ReadFile(filepath.Join(dest, "dir", "a.txt"))
		if err != nil || string(got) != "hello" {
			t.Fatalf("content = %q err=%v", got, err)
		}
	})

	t.Run("existing destination preserves mode", func(t *testing.T) {
		stage := t.TempDir()
		if err := os.WriteFile(filepath.Join(stage, "keep.txt"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		dest := t.TempDir()
		existing := filepath.Join(dest, "keep.txt")
		if err := os.WriteFile(existing, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(existing, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := publishArchive(stage, dest); err != nil {
			t.Fatalf("publish failed: %v", err)
		}
		got, err := os.ReadFile(existing)
		if err != nil || string(got) != "new" {
			t.Fatalf("content = %q err=%v", got, err)
		}
		if runtime.GOOS != "windows" {
			st, err := os.Stat(existing)
			if err != nil {
				t.Fatal(err)
			}
			if st.Mode().Perm() != 0o600 {
				t.Fatalf("mode = %o, want 600", st.Mode().Perm())
			}
		}
		archiveTestNoStagingLeftovers(t, dest)
	})
}

func TestPublishArchiveConcurrentDestinationCreation(t *testing.T) {
	orig := renameArchivePath
	t.Cleanup(func() { renameArchivePath = orig })
	dest := filepath.Join(t.TempDir(), "out")
	stage := t.TempDir()
	if err := os.WriteFile(filepath.Join(stage, "a.txt"), []byte("from stage"), 0o644); err != nil {
		t.Fatal(err)
	}
	renameArchivePath = func(oldpath, newpath string) error {
		if oldpath == stage && newpath == dest {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dest, "existing.txt"), []byte("keep"), 0o644); err != nil {
				return err
			}
			return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: fs.ErrExist}
		}
		return os.Rename(oldpath, newpath)
	}
	if _, err := publishArchive(stage, dest); err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "a.txt"))
	if err != nil || string(got) != "from stage" {
		t.Fatalf("a.txt = %q err=%v", got, err)
	}
	got, err = os.ReadFile(filepath.Join(dest, "existing.txt"))
	if err != nil || string(got) != "keep" {
		t.Fatalf("existing.txt = %q err=%v", got, err)
	}
	archiveTestNoStagingLeftovers(t, dest)
}
