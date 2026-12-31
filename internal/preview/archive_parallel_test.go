package preview

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/creatorKoo/zipcrypt"
)

func archiveTestWriteStoredZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stored.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		w, err := zw.CreateHeader(header)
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

func TestExtractZipParallelMatchesSerialResult(t *testing.T) {
	files := make(map[string]string, 64)
	var total int64
	for i := 0; i < 64; i++ {
		name := fmt.Sprintf("dir_%02d/sub/file_%03d.txt", i%5, i)
		body := fmt.Sprintf("content-%03d-%s", i, strings.Repeat("x", i%17))
		files[name] = body
		total += int64(len(body))
	}
	zipPath := archiveTestWriteZip(t, files)
	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	res, err := ExtractArchiveWithPassword(zipPath, "many.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	if res.ExtractedFiles != len(files) || res.TotalBytes != total {
		t.Fatalf("unexpected result: %+v", res)
	}
	for name, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(name)))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q (err=%v), want %q", name, got, err, want)
		}
	}
	archiveTestNoStagingLeftovers(t, parent)
}

func TestPlanZipExtractWorkers(t *testing.T) {
	files := make(map[string]string, 64)
	for i := 0; i < 64; i++ {
		files[fmt.Sprintf("f_%03d.txt", i)] = "x"
	}
	zipPath := archiveTestWriteZip(t, files)
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	dest := t.TempDir()

	plan, ok, err := planZipExtract(zr.File, dest, nil, 10)
	if err != nil || !ok {
		t.Fatalf("plan ok=%v err=%v", ok, err)
	}
	if plan.workers != zipParallelMaxWorkers || len(plan.tasks) != 64 {
		t.Fatalf("workers=%d tasks=%d", plan.workers, len(plan.tasks))
	}
	plan, ok, err = planZipExtract(zr.File, dest, nil, 3)
	if err != nil || !ok || plan.workers != 3 {
		t.Fatalf("numCPU=3: ok=%v workers=%d err=%v", ok, plan.workers, err)
	}

	small := make(map[string]string, 8)
	for i := 0; i < 8; i++ {
		small[fmt.Sprintf("s_%02d.txt", i)] = "x"
	}
	smallPath := archiveTestWriteZip(t, small)
	szr, err := zip.OpenReader(smallPath)
	if err != nil {
		t.Fatal(err)
	}
	defer szr.Close()
	if _, ok, err := planZipExtract(szr.File, dest, nil, 10); err != nil || ok {
		t.Fatalf("8 files should fall back: ok=%v err=%v", ok, err)
	}
	pw := "secret"
	if _, ok, err := planZipExtract(zr.File, dest, &pw, 10); err != nil || ok {
		t.Fatalf("password should fall back: ok=%v err=%v", ok, err)
	}
}

func TestHasZipPathConflicts(t *testing.T) {
	tests := []struct {
		name  string
		items []zipPathItem
		want  bool
	}{
		{
			name: "clean tree",
			items: []zipPathItem{
				{Path: "a.txt"},
				{Path: "dir/b.txt"},
				{Path: "dir", IsDir: true},
				{Path: "dir/sub/c.txt"},
			},
			want: false,
		},
		{
			name:  "exact duplicate",
			items: []zipPathItem{{Path: "a.txt"}, {Path: "a.txt"}},
			want:  true,
		},
		{
			name:  "case-insensitive duplicate",
			items: []zipPathItem{{Path: "Data/File.txt"}, {Path: "data/file.TXT"}},
			want:  true,
		},
		{
			name:  "8.3 short name",
			items: []zipPathItem{{Path: "PROGRA~1/readme.txt"}, {Path: "program files/readme.txt"}},
			want:  true,
		},
		{
			name:  "8.3 short file name",
			items: []zipPathItem{{Path: "LONGFI~1.TXT"}, {Path: "LongFileName.txt"}},
			want:  true,
		},
		{
			name:  "file used as parent directory",
			items: []zipPathItem{{Path: "a"}, {Path: "a/b.txt"}},
			want:  true,
		},
		{
			name:  "file and dir same name",
			items: []zipPathItem{{Path: "a", IsDir: false}, {Path: "a/", IsDir: true}},
			want:  true,
		},
		{
			name:  "trailing dot",
			items: []zipPathItem{{Path: "dir./a.txt"}},
			want:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasZipPathConflicts(tc.items); got != tc.want {
				t.Fatalf("hasZipPathConflicts(%+v) = %v, want %v", tc.items, got, tc.want)
			}
		})
	}
}

func TestExtractZipConflictFallsBackToSerial(t *testing.T) {
	files := map[string]string{
		"Data.txt": "upper",
		"data.txt": "lower",
	}
	for i := 0; i < 14; i++ {
		files[fmt.Sprintf("ok_%02d.txt", i)] = fmt.Sprintf("v%d", i)
	}
	zipPath := archiveTestWriteZip(t, files)
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if _, ok, err := planZipExtract(zr.File, t.TempDir(), nil, 10); err != nil || ok {
		t.Fatalf("conflicting archive should fall back: ok=%v err=%v", ok, err)
	}

	dest := filepath.Join(t.TempDir(), "out")
	res, err := ExtractArchiveWithPassword(zipPath, "conflict.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("fallback extraction failed: %v", err)
	}
	if res.ExtractedFiles != len(files) {
		t.Fatalf("ExtractedFiles = %d, want %d", res.ExtractedFiles, len(files))
	}
	for i := 0; i < 14; i++ {
		name := fmt.Sprintf("ok_%02d.txt", i)
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(got) != files[name] {
			t.Fatalf("%s = %q err=%v", name, got, err)
		}
	}
}

func archiveTestWriteMultiEncryptedZip(t *testing.T, password string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := zipcrypt.NewWriter(&buf)
	for i := 0; i < 12; i++ {
		entry, err := writer.CreateWith(
			&zip.FileHeader{Name: fmt.Sprintf("secret_%02d.txt", i), Method: zip.Deflate},
			zipcrypt.Options{Method: zipcrypt.AES256, Password: password},
		)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, fmt.Sprintf("protected-%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "secret-many.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractZipEncryptedFallsBackAndKeepsSemantics(t *testing.T) {
	zipPath := archiveTestWriteMultiEncryptedZip(t, "correct")
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := planZipExtract(zr.File, t.TempDir(), nil, 10); err != nil || ok {
		zr.Close()
		t.Fatalf("encrypted archive should fall back: ok=%v err=%v", ok, err)
	}
	zr.Close()

	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "secret-many.zip", "", dest, nil); !errors.Is(err, ErrArchiveEncrypted) {
		t.Fatalf("missing password: got %v", err)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	wrong := "wrong"
	if _, err := ExtractArchiveWithPassword(zipPath, "secret-many.zip", "", dest, &wrong); !IsArchivePasswordInvalid(err) {
		t.Fatalf("wrong password: got %v", err)
	}
	archiveTestNoStagingLeftovers(t, parent)

	correct := "correct"
	res, err := ExtractArchiveWithPassword(zipPath, "secret-many.zip", "", dest, &correct)
	if err != nil {
		t.Fatalf("correct password failed: %v", err)
	}
	if res.ExtractedFiles != 12 {
		t.Fatalf("ExtractedFiles = %d, want 12", res.ExtractedFiles)
	}
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("secret_%02d.txt", i)
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(got) != fmt.Sprintf("protected-%02d", i) {
			t.Fatalf("%s = %q err=%v", name, got, err)
		}
	}
}

func TestExtractZipParallelZipSlipLeavesNoResidue(t *testing.T) {
	files := map[string]string{
		"../../escaped.txt": "pwned",
	}
	for i := 0; i < 16; i++ {
		files[fmt.Sprintf("ok_%02d.txt", i)] = "safe"
	}
	zipPath := archiveTestWriteZip(t, files)
	parent := t.TempDir()
	dest := filepath.Join(parent, "dest")
	if _, err := ExtractArchiveWithPassword(zipPath, "evil.zip", "", dest, nil); err == nil {
		t.Fatal("expected zip-slip rejection")
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(parent), "escaped.txt")); err == nil {
		t.Fatal("escaped file was written")
	}
	archiveTestNoStagingLeftovers(t, parent)
}

func TestExtractZipParallelSizeLimitCleansUp(t *testing.T) {
	orig := zipExtractMaxBytes
	t.Cleanup(func() { zipExtractMaxBytes = orig })

	files := make(map[string]string, 32)
	var total int64
	for i := 0; i < 32; i++ {
		body := strings.Repeat("a", 100)
		files[fmt.Sprintf("f_%02d.txt", i)] = body
		total += int64(len(body))
	}
	zipPath := archiveTestWriteZip(t, files)

	zipExtractMaxBytes = total - 1
	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "big.zip", "", dest, nil); err == nil || !strings.Contains(err.Error(), "safety size limit") {
		t.Fatalf("expected size limit error, got %v", err)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	archiveTestNoStagingLeftovers(t, parent)

	zipExtractMaxBytes = total
	res, err := ExtractArchiveWithPassword(zipPath, "big.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("exact limit should succeed: %v", err)
	}
	if res.ExtractedFiles != len(files) || res.TotalBytes != total {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestExtractZipParallelFileCountLimitCleansUp(t *testing.T) {
	orig := zipExtractMaxFiles
	t.Cleanup(func() { zipExtractMaxFiles = orig })

	files := make(map[string]string, 24)
	for i := 0; i < 24; i++ {
		files[fmt.Sprintf("f_%02d.txt", i)] = "x"
	}
	zipPath := archiveTestWriteZip(t, files)

	zipExtractMaxFiles = 20
	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "many.zip", "", dest, nil); err == nil || !strings.Contains(err.Error(), "file limit") {
		t.Fatalf("expected file limit error, got %v", err)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	archiveTestNoStagingLeftovers(t, parent)

	zipExtractMaxFiles = len(files)
	if _, err := ExtractArchiveWithPassword(zipPath, "many.zip", "", dest, nil); err != nil {
		t.Fatalf("exact file limit should succeed: %v", err)
	}
}

func TestExtractZipParallelCorruptEntryCleansUp(t *testing.T) {
	files := make(map[string]string, 64)
	for i := 0; i < 64; i++ {
		files[fmt.Sprintf("dir_%02d/file_%03d.txt", i%4, i)] = fmt.Sprintf("CONTENT-%05d-%s", i, strings.Repeat("z", 64))
	}
	zipPath := archiveTestWriteStoredZip(t, files)
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	marker := []byte("CONTENT-00032-")
	idx := bytes.Index(raw, marker)
	if idx < 0 {
		t.Fatal("marker not found in stored zip")
	}
	raw[idx] ^= 0xff
	if err := os.WriteFile(zipPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	parent := t.TempDir()
	dest := filepath.Join(parent, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "bad.zip", "", dest, nil); err == nil {
		t.Fatal("expected corrupt entry error")
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist: %v", err)
	}
	archiveTestNoStagingLeftovers(t, parent)

	direct := filepath.Join(t.TempDir(), "direct")
	if _, err := extractArchive(zipPath, "bad.zip", "", direct, nil); err == nil {
		t.Fatal("expected corrupt entry error on direct extraction")
	}
	var leftovers []string
	_ = filepath.WalkDir(direct, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			leftovers = append(leftovers, path)
		}
		return nil
	})
	if len(leftovers) != 0 {
		t.Fatalf("direct extraction left files after error: %v", leftovers)
	}
}

func TestCopyZipEntryCanceledAndBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	budget := newExtractByteBudget(100)
	if _, err := copyZipEntry(ctx, &out, strings.NewReader("hello"), make([]byte, 4), budget); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ctx: got %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("wrote %d bytes after cancel", out.Len())
	}
	if !budget.take(100) {
		t.Fatal("budget should be untouched after immediate cancel")
	}

	budget = newExtractByteBudget(4)
	out.Reset()
	if _, err := copyZipEntry(context.Background(), &out, strings.NewReader("hello"), make([]byte, 2), budget); !errors.Is(err, errExtractSizeLimit) {
		t.Fatalf("budget exceeded: got %v", err)
	}
}
