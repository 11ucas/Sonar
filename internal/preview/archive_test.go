package preview

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/creatorKoo/zipcrypt"
)

type archiveTestFile struct {
	name string
	data string
}

func archiveTestWriteFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func archiveTestStat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows resolves the file ID lazily from the original path. Force that
	// lookup before a rename moves the path so os.SameFile can still compare it.
	os.SameFile(info, info)
	return info
}

func writeTestZip(t *testing.T, path string, method uint16, files []archiveTestFile) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, file := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: file.name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(file.data)); err != nil {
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

func writeEncryptedTestZip(t *testing.T, path, password string, files []archiveTestFile) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zipcrypt.NewWriter(f)
	for _, file := range files {
		w, err := zw.CreateWith(
			&zip.FileHeader{Name: file.name, Method: zip.Deflate},
			zipcrypt.Options{Method: zipcrypt.AES256, Password: password},
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(file.data)); err != nil {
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

func assertNoArchiveTempEntries(t *testing.T, root string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".sonar-extract-") {
			return fmt.Errorf("leftover extraction temp entry: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPublishArchiveNewDestinationRenamesStage(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "out")
	stage, err := newArchiveExtractionStage(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.cleanup()
	if got, want := filepath.Dir(stage.dir), filepath.Dir(dest); got != want {
		t.Fatalf("stage parent = %q, want %q", got, want)
	}
	archiveTestWriteFile(t, filepath.Join(stage.dir, "docs", "readme.md"), "# doc\n")
	archiveTestWriteFile(t, filepath.Join(stage.dir, "top.txt"), "top")
	stageInfo := archiveTestStat(t, stage.dir)

	published, err := publishArchive(stage.dir, dest)
	if err != nil {
		t.Fatal(err)
	}
	if published != dest {
		t.Fatalf("published = %q, want %q", published, dest)
	}
	destInfo, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(stageInfo, destInfo) {
		t.Fatal("expected new destination to be published by renaming the staging directory")
	}
	if got, err := os.ReadFile(filepath.Join(dest, "docs", "readme.md")); err != nil || string(got) != "# doc\n" {
		t.Fatalf("extracted readme = %q err=%v", got, err)
	}
	if _, err := os.Stat(stage.dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stage path still exists after publish: %v", err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestExtractArchiveWithPasswordPublishesNextToDestination(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "pack.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "docs/readme.md", data: "# doc\n"},
		{name: "top.txt", data: "top"},
	})
	dest := filepath.Join(tmp, "pack")
	res, err := ExtractArchiveWithPassword(zipPath, "pack.zip", "", dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.DestDir != dest || res.ExtractedFiles != 2 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "docs", "readme.md")); err != nil || string(got) != "# doc\n" {
		t.Fatalf("extracted readme = %q err=%v", got, err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestPublishArchiveMergesIntoExistingDestination(t *testing.T) {
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "out")
	archiveTestWriteFile(t, filepath.Join(dest, "keep.txt"), "keep")
	archiveTestWriteFile(t, filepath.Join(dest, "overwrite.txt"), "old")
	archiveTestWriteFile(t, filepath.Join(dest, "nested", "keep.txt"), "nested-keep")
	destInfoBefore := archiveTestStat(t, dest)

	stage, err := newArchiveExtractionStage(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.cleanup()
	archiveTestWriteFile(t, filepath.Join(stage.dir, "overwrite.txt"), "new")
	archiveTestWriteFile(t, filepath.Join(stage.dir, "nested", "new.txt"), "nested-new")
	archiveTestWriteFile(t, filepath.Join(stage.dir, "fresh", "child.txt"), "fresh")
	archiveTestWriteFile(t, filepath.Join(stage.dir, "top.txt"), "top")

	stageTopInfo := archiveTestStat(t, filepath.Join(stage.dir, "top.txt"))
	stageFreshInfo := archiveTestStat(t, filepath.Join(stage.dir, "fresh"))
	stageFreshChildInfo := archiveTestStat(t, filepath.Join(stage.dir, "fresh", "child.txt"))

	published, err := publishArchive(stage.dir, dest)
	if err != nil {
		t.Fatal(err)
	}
	if published != dest {
		t.Fatalf("published = %q, want %q", published, dest)
	}
	destInfoAfter := archiveTestStat(t, dest)
	if !os.SameFile(destInfoBefore, destInfoAfter) {
		t.Fatal("merge replaced the existing destination directory")
	}
	for path, want := range map[string]string{
		"keep.txt":        "keep",
		"overwrite.txt":   "new",
		"nested/keep.txt": "nested-keep",
		"nested/new.txt":  "nested-new",
		"fresh/child.txt": "fresh",
		"top.txt":         "top",
	} {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(path)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q err=%v, want %q", path, got, err, want)
		}
	}
	for _, moved := range []struct {
		name   string
		before os.FileInfo
		after  string
	}{
		{name: "file", before: stageTopInfo, after: filepath.Join(dest, "top.txt")},
		{name: "directory", before: stageFreshInfo, after: filepath.Join(dest, "fresh")},
		{name: "nested file", before: stageFreshChildInfo, after: filepath.Join(dest, "fresh", "child.txt")},
	} {
		info, err := os.Stat(moved.after)
		if err != nil {
			t.Fatalf("%s missing after merge: %v", moved.name, err)
		}
		if !os.SameFile(moved.before, info) {
			t.Fatalf("%s was copied instead of renamed during merge", moved.name)
		}
	}
}

var errTestCrossDevice = errors.New("cross-device link")

func crossDeviceTestPublishOps() archivePublishOps {
	return archivePublishOps{
		rename: func(oldpath, newpath string) error {
			return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: errTestCrossDevice}
		},
		isCrossDevice: func(err error) bool {
			return errors.Is(err, errTestCrossDevice)
		},
	}
}

func TestPublishArchiveCrossDeviceFallback(t *testing.T) {
	t.Run("new destination", func(t *testing.T) {
		tmp := t.TempDir()
		stage := filepath.Join(tmp, "stage")
		archiveTestWriteFile(t, filepath.Join(stage, "docs", "readme.md"), "# doc\n")
		archiveTestWriteFile(t, filepath.Join(stage, "top.txt"), "top")
		stageInfo, err := os.Stat(filepath.Join(stage, "top.txt"))
		if err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(tmp, "out")
		published, err := publishArchiveWithOps(stage, dest, crossDeviceTestPublishOps())
		if err != nil {
			t.Fatal(err)
		}
		if published != dest {
			t.Fatalf("published = %q, want %q", published, dest)
		}
		destInfo, err := os.Stat(filepath.Join(dest, "top.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(stageInfo, destInfo) {
			t.Fatal("cross-device fallback renamed the file instead of copying it")
		}
		if got, err := os.ReadFile(filepath.Join(dest, "docs", "readme.md")); err != nil || string(got) != "# doc\n" {
			t.Fatalf("extracted readme = %q err=%v", got, err)
		}
		if _, err := os.Stat(filepath.Join(stage, "top.txt")); err != nil {
			t.Fatalf("source file should remain after copy fallback: %v", err)
		}
		assertNoArchiveTempEntries(t, dest)
	})

	t.Run("existing destination", func(t *testing.T) {
		tmp := t.TempDir()
		dest := filepath.Join(tmp, "out")
		archiveTestWriteFile(t, filepath.Join(dest, "keep.txt"), "keep")
		archiveTestWriteFile(t, filepath.Join(dest, "overwrite.txt"), "old")
		archiveTestWriteFile(t, filepath.Join(dest, "nested", "keep.txt"), "nested-keep")
		stage := filepath.Join(tmp, "stage")
		archiveTestWriteFile(t, filepath.Join(stage, "overwrite.txt"), "new")
		archiveTestWriteFile(t, filepath.Join(stage, "nested", "new.txt"), "nested-new")
		archiveTestWriteFile(t, filepath.Join(stage, "fresh", "child.txt"), "fresh")
		stageTopInfo, err := os.Stat(filepath.Join(stage, "overwrite.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := publishArchiveWithOps(stage, dest, crossDeviceTestPublishOps()); err != nil {
			t.Fatal(err)
		}
		destTopInfo, err := os.Stat(filepath.Join(dest, "overwrite.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if os.SameFile(stageTopInfo, destTopInfo) {
			t.Fatal("cross-device merge renamed the file instead of copying it")
		}
		for path, want := range map[string]string{
			"keep.txt":        "keep",
			"overwrite.txt":   "new",
			"nested/keep.txt": "nested-keep",
			"nested/new.txt":  "nested-new",
			"fresh/child.txt": "fresh",
		} {
			got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(path)))
			if err != nil || string(got) != want {
				t.Fatalf("%s = %q err=%v, want %q", path, got, err, want)
			}
		}
		assertNoArchiveTempEntries(t, dest)
	})
}

func TestExtractArchiveWithPasswordWrongPasswordDoesNotPolluteDestination(t *testing.T) {
	files := []archiveTestFile{
		{name: "secret.txt", data: "protected content"},
		{name: "docs/readme.txt", data: "readme"},
	}

	t.Run("new destination", func(t *testing.T) {
		tmp := t.TempDir()
		zipPath := filepath.Join(tmp, "secret.zip")
		writeEncryptedTestZip(t, zipPath, "correct", files)
		dest := filepath.Join(tmp, "missing", "nested", "out")
		wrong := "wrong"
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &wrong); !IsArchivePasswordInvalid(err) {
			t.Fatalf("wrong password error = %v", err)
		}
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("wrong password created destination: %v", err)
		}
		if _, err := os.Stat(filepath.Join(tmp, "missing")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("wrong password left staging parent behind: %v", err)
		}
		assertNoArchiveTempEntries(t, tmp)
	})

	t.Run("existing destination", func(t *testing.T) {
		tmp := t.TempDir()
		zipPath := filepath.Join(tmp, "secret.zip")
		writeEncryptedTestZip(t, zipPath, "correct", files)
		dest := filepath.Join(tmp, "existing")
		archiveTestWriteFile(t, filepath.Join(dest, "keep.txt"), "keep")
		wrong := "wrong"
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &wrong); !IsArchivePasswordInvalid(err) {
			t.Fatalf("wrong password error = %v", err)
		}
		entries, err := os.ReadDir(dest)
		if err != nil || len(entries) != 1 || entries[0].Name() != "keep.txt" {
			t.Fatalf("wrong password modified destination: entries=%v err=%v", entries, err)
		}
		if got, err := os.ReadFile(filepath.Join(dest, "keep.txt")); err != nil || string(got) != "keep" {
			t.Fatalf("destination marker = %q err=%v", got, err)
		}
		assertNoArchiveTempEntries(t, tmp)
	})

	t.Run("missing password", func(t *testing.T) {
		tmp := t.TempDir()
		zipPath := filepath.Join(tmp, "secret.zip")
		writeEncryptedTestZip(t, zipPath, "correct", files)
		dest := filepath.Join(tmp, "out")
		if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, nil); !errors.Is(err, ErrArchiveEncrypted) {
			t.Fatalf("missing password error = %v", err)
		}
		if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("missing password created destination: %v", err)
		}
		assertNoArchiveTempEntries(t, tmp)
	})

	t.Run("correct password", func(t *testing.T) {
		tmp := t.TempDir()
		zipPath := filepath.Join(tmp, "secret.zip")
		writeEncryptedTestZip(t, zipPath, "correct", files)
		dest := filepath.Join(tmp, "out")
		correct := "correct"
		res, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &correct)
		if err != nil {
			t.Fatal(err)
		}
		if res.DestDir != dest || res.ExtractedFiles != 2 {
			t.Fatalf("unexpected result: %+v", res)
		}
		if got, err := os.ReadFile(filepath.Join(dest, "secret.txt")); err != nil || string(got) != "protected content" {
			t.Fatalf("decrypted content = %q err=%v", got, err)
		}
		assertNoArchiveTempEntries(t, tmp)
	})
}

func TestExtractArchiveFailureDoesNotPolluteDestination(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "corrupt.zip")
	writeTestZip(t, zipPath, zip.Store, []archiveTestFile{
		{name: "first.txt", data: "first"},
		{name: "second.txt", data: "second-payload-marker"},
	})
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	idx := bytes.Index(raw, []byte("second-payload-marker"))
	if idx < 0 {
		t.Fatal("stored zip payload marker not found")
	}
	raw[idx] ^= 0x01
	if err := os.WriteFile(zipPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(tmp, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "corrupt.zip", "", dest, nil); err == nil {
		t.Fatal("expected corrupt archive extraction to fail")
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed extraction created destination: %v", err)
	}
	assertNoArchiveTempEntries(t, tmp)

	destExisting := filepath.Join(tmp, "existing")
	archiveTestWriteFile(t, filepath.Join(destExisting, "keep.txt"), "keep")
	if _, err := ExtractArchiveWithPassword(zipPath, "corrupt.zip", "", destExisting, nil); err == nil {
		t.Fatal("expected corrupt archive extraction to fail")
	}
	entries, err := os.ReadDir(destExisting)
	if err != nil || len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Fatalf("failed extraction modified destination: entries=%v err=%v", entries, err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestPublishArchiveRefusesSymlinkDestinationDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require elevated privileges on Windows")
	}
	tmp := t.TempDir()
	outside := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(tmp, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "escape")); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(tmp, "stage")
	archiveTestWriteFile(t, filepath.Join(stage, "escape", "pwn.txt"), "escaped")
	if _, err := publishArchive(stage, dest); err == nil {
		t.Fatal("expected publish through symlink destination directory to fail")
	}
	if _, err := os.Stat(filepath.Join(outside, "pwn.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("publish escaped destination through symlink: %v", err)
	}
}

func writeArchiveBenchZip(b *testing.B, dir string, files int) string {
	b.Helper()
	path := filepath.Join(dir, "bench-10k.zip")
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	zw := zip.NewWriter(f)
	payload := []byte("sonar archive extraction benchmark payload 0123456789\n")
	for i := 0; i < files; i++ {
		w, err := zw.CreateHeader(&zip.FileHeader{
			Name:   fmt.Sprintf("dir-%02d/file-%05d.txt", i/100, i),
			Method: zip.Deflate,
		})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := w.Write(payload); err != nil {
			b.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
	return path
}

func BenchmarkExtractArchive10kZip(b *testing.B) {
	root := b.TempDir()
	zipPath := writeArchiveBenchZip(b, root, 10000)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		b.StartTimer()
		res, err := ExtractArchiveWithPassword(zipPath, "bench-10k.zip", "", dest, nil)
		if err != nil {
			b.Fatal(err)
		}
		if res.ExtractedFiles != 10000 {
			b.Fatalf("extracted %d files, want 10000", res.ExtractedFiles)
		}
		b.StopTimer()
		if err := os.RemoveAll(dest); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}
