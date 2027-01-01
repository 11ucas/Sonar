package preview

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func zipParallelTestEntries(count int) []archiveTestFile {
	entries := make([]archiveTestFile, 0, count)
	for i := 0; i < count; i++ {
		entries = append(entries, archiveTestFile{
			name: fmt.Sprintf("dir-%02d/file-%04d.txt", i/16, i),
			data: fmt.Sprintf("parallel payload %04d\n", i),
		})
	}
	return entries
}

func TestZipParallelWorkerCount(t *testing.T) {
	cases := []struct {
		files int
		cpus  int
		want  int
	}{
		{files: 0, cpus: 8, want: 1},
		{files: 7, cpus: 8, want: 1},
		{files: 8, cpus: 8, want: 1},
		{files: 15, cpus: 8, want: 1},
		{files: 16, cpus: 8, want: 2},
		{files: 64, cpus: 2, want: 2},
		{files: 64, cpus: 4, want: 4},
		{files: 64, cpus: 16, want: 8},
		{files: 10000, cpus: 32, want: 8},
		{files: 10000, cpus: 1, want: 1},
	}
	for _, tc := range cases {
		if got := zipParallelWorkerCount(tc.files, tc.cpus); got != tc.want {
			t.Errorf("zipParallelWorkerCount(%d, %d) = %d, want %d", tc.files, tc.cpus, got, tc.want)
		}
	}
}

func TestZipParallelExtractManySmallFiles(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "many.zip")
	entries := zipParallelTestEntries(256)
	writeTestZip(t, zipPath, zip.Deflate, entries)

	var wantTotal int64
	for _, entry := range entries {
		wantTotal += int64(len(entry.data))
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	internalOut := filepath.Join(tmp, "internal-out")
	if err := os.MkdirAll(internalOut, 0o755); err != nil {
		t.Fatal(err)
	}
	plan, ok := planZipParallelExtraction(&zr.Reader, internalOut, defaultArchiveExtractLimits)
	if !ok {
		t.Fatal("expected conflict-free archive to produce a parallel plan")
	}
	if plan.fileCount != len(entries) {
		t.Fatalf("planned files = %d, want %d", plan.fileCount, len(entries))
	}
	count, total, err := runZipParallelWorkers(&zr.Reader, plan, 4, defaultArchiveExtractLimits)
	if err != nil {
		t.Fatalf("parallel extraction failed: %v", err)
	}
	if err := zr.Close(); err != nil {
		t.Fatal(err)
	}
	if count != len(entries) || total != wantTotal {
		t.Fatalf("parallel result = (%d, %d), want (%d, %d)", count, total, len(entries), wantTotal)
	}
	for _, entry := range entries {
		got, err := os.ReadFile(filepath.Join(internalOut, filepath.FromSlash(entry.name)))
		if err != nil || string(got) != entry.data {
			t.Fatalf("%s = %q, err=%v; want %q", entry.name, got, err, entry.data)
		}
	}

	dest := filepath.Join(tmp, "public-out")
	res, err := ExtractArchiveWithPassword(zipPath, "many.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("public extraction failed: %v", err)
	}
	if res.ExtractedFiles != len(entries) || res.TotalBytes != wantTotal {
		t.Fatalf("public result = %+v, want files=%d bytes=%d", res, len(entries), wantTotal)
	}
	got, err := os.ReadFile(filepath.Join(dest, "dir-15", "file-0255.txt"))
	if err != nil || string(got) != entries[len(entries)-1].data {
		t.Fatalf("last file = %q, err=%v", got, err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestZipParallelFallsBackForPathConflicts(t *testing.T) {
	cases := []struct {
		name  string
		files []archiveTestFile
	}{
		{
			name: "case-insensitive duplicate",
			files: []archiveTestFile{
				{name: "A.txt", data: "same"},
				{name: "a.txt", data: "same"},
			},
		},
		{
			name: "duplicate file",
			files: []archiveTestFile{
				{name: "same.txt", data: "one"},
				{name: "same.txt", data: "two"},
			},
		},
		{
			name: "file and directory same name",
			files: []archiveTestFile{
				{name: "node", data: "file"},
				{name: "node/", data: ""},
			},
		},
		{
			name: "file used as parent directory",
			files: []archiveTestFile{
				{name: "parent", data: "file"},
				{name: "parent/child.txt", data: "child"},
			},
		},
		{
			name: "case-insensitive directory duplicate",
			files: []archiveTestFile{
				{name: "Docs/", data: ""},
				{name: "docs/", data: ""},
			},
		},
		{
			name: "empty directory duplicate",
			files: []archiveTestFile{
				{name: "empty/", data: ""},
				{name: "empty/", data: ""},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			zipPath := filepath.Join(tmp, "conflict.zip")
			writeTestZip(t, zipPath, zip.Deflate, tc.files)
			zr, err := zip.OpenReader(zipPath)
			if err != nil {
				t.Fatal(err)
			}
			defer zr.Close()
			if _, ok := planZipParallelExtraction(&zr.Reader, tmp, defaultArchiveExtractLimits); ok {
				t.Fatal("conflicting entries must fall back to serial extraction")
			}
		})
	}
}

func TestZipParallelConflictFallbackPreservesSerialResult(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "case.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "A.txt", data: "same"},
		{name: "a.txt", data: "same"},
	})

	dest := filepath.Join(tmp, "out")
	res, err := ExtractArchiveWithPassword(zipPath, "case.zip", "", dest, nil)
	if err != nil {
		t.Fatalf("serial fallback extraction failed: %v", err)
	}
	if res.ExtractedFiles != 2 || res.TotalBytes != 8 {
		t.Fatalf("unexpected result: %+v", res)
	}
	for _, name := range []string{"A.txt", "a.txt"} {
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(got) != "same" {
			t.Fatalf("%s = %q, err=%v", name, got, err)
		}
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestZipParallelPlanAllowsCaseVariantDifferentChildren(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "safe-case.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "Docs/a.txt", data: "a"},
		{name: "docs/b.txt", data: "b"},
	})
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if _, ok := planZipParallelExtraction(&zr.Reader, tmp, defaultArchiveExtractLimits); !ok {
		t.Fatal("distinct children under case-variant directories should still use the parallel plan")
	}
}

func TestZip83NamesConflict(t *testing.T) {
	set := func(names ...string) map[string]struct{} {
		out := make(map[string]struct{}, len(names))
		for _, name := range names {
			out[name] = struct{}{}
		}
		return out
	}
	cases := []struct {
		name  string
		names map[string]struct{}
		want  bool
	}{
		{name: "literal short name collides with long name", names: set("verylongname.txt", "verylo~1.txt"), want: true},
		{name: "literal alternate short suffix collides", names: set("verylongname.txt", "verylo~2.txt"), want: true},
		{name: "different prefix", names: set("verylongname.txt", "otherlo~1.txt"), want: false},
		{name: "literal short names stay distinct", names: set("verylo~1.txt", "verylo~2.txt"), want: false},
		{name: "long names get distinct suffixes", names: set("verylongname.txt", "otherlongname.txt"), want: false},
		{name: "spaces removed for alias", names: set("my long file name.txt", "mylong~1.txt"), want: true},
		{name: "extensionless alias", names: set("verylongname", "verylo~1"), want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := zip83NamesConflict(tc.names); got != tc.want {
				t.Fatalf("zip83NamesConflict(%v) = %v, want %v", tc.names, got, tc.want)
			}
		})
	}
}

func TestZipParallelPlanFallsBackFor8Dot3Conflict(t *testing.T) {
	cases := []struct {
		name  string
		files []archiveTestFile
	}{
		{
			name: "same directory literal alias",
			files: []archiveTestFile{
				{name: "verylongname.txt", data: "long"},
				{name: "VERYLO~1.TXT", data: "short"},
			},
		},
		{
			name: "parent directory literal alias",
			files: []archiveTestFile{
				{name: "verylongdirectory/a.txt", data: "a"},
				{name: "VERYLO~1/b.txt", data: "b"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			zipPath := filepath.Join(tmp, "short-name.zip")
			writeTestZip(t, zipPath, zip.Deflate, tc.files)
			zr, err := zip.OpenReader(zipPath)
			if err != nil {
				t.Fatal(err)
			}
			defer zr.Close()
			if _, ok := planZipParallelExtraction(&zr.Reader, tmp, defaultArchiveExtractLimits); ok {
				t.Fatal("8.3 short-name conflict must fall back to serial extraction")
			}
		})
	}
}

func TestZipParallelFallsBackForEncryptedArchive(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "secret.zip")
	entries := zipParallelTestEntries(16)
	writeEncryptedTestZip(t, zipPath, "correct", entries)

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := planZipParallelExtraction(&zr.Reader, tmp, defaultArchiveExtractLimits); ok {
		_ = zr.Close()
		t.Fatal("encrypted archive must fall back to serial extraction")
	}
	if err := zr.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", filepath.Join(tmp, "no-pass"), nil); !errors.Is(err, ErrArchiveEncrypted) {
		t.Fatalf("missing password error = %v", err)
	}
	correct := "correct"
	dest := filepath.Join(tmp, "with-pass")
	res, err := ExtractArchiveWithPassword(zipPath, "secret.zip", "", dest, &correct)
	if err != nil {
		t.Fatalf("encrypted fallback extraction failed: %v", err)
	}
	if res.ExtractedFiles != len(entries) {
		t.Fatalf("extracted files = %d, want %d", res.ExtractedFiles, len(entries))
	}
	got, err := os.ReadFile(filepath.Join(dest, "dir-00", "file-0000.txt"))
	if err != nil || string(got) != entries[0].data {
		t.Fatalf("decrypted file = %q, err=%v", got, err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestZipParallelPlanFallsBackForZipSlip(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "evil.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "ok.txt", data: "ok"},
		{name: "../escape.txt", data: "bad"},
	})
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := planZipParallelExtraction(&zr.Reader, tmp, defaultArchiveExtractLimits); ok {
		_ = zr.Close()
		t.Fatal("unsafe archive path must fall back to serial extraction")
	}
	if err := zr.Close(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(tmp, "out")
	if _, err := ExtractArchiveWithPassword(zipPath, "evil.zip", "", dest, nil); err == nil {
		t.Fatal("expected zip-slip rejection")
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed extraction created destination: %v", err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func zipParallelStoredEntries(count int) []archiveTestFile {
	entries := make([]archiveTestFile, 0, count)
	for i := 0; i < count; i++ {
		entries = append(entries, archiveTestFile{
			name: fmt.Sprintf("file-%02d.txt", i),
			data: fmt.Sprintf("payload-%02d-marker", i),
		})
	}
	return entries
}

func zipParallelEntryOffsets(t *testing.T, zipPath string, indices ...int) (map[int]int64, map[int]int64) {
	t.Helper()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	raw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	dataOffsets := make(map[int]int64, len(indices))
	headerOffsets := make(map[int]int64, len(indices))
	for _, index := range indices {
		f := zr.File[index]
		dataOffset, err := f.DataOffset()
		if err != nil {
			t.Fatal(err)
		}
		start := max(int64(0), dataOffset-1024)
		local := bytes.LastIndex(raw[start:dataOffset], []byte("PK\x03\x04"))
		if local < 0 {
			t.Fatalf("local header for %s not found", f.Name)
		}
		dataOffsets[index] = dataOffset
		headerOffsets[index] = start + int64(local)
	}
	return dataOffsets, headerOffsets
}

func TestZipParallelConcurrentErrorsPreferEarliestEntry(t *testing.T) {
	cases := []struct {
		name           string
		corruptHeader  []int
		corruptPayload []int
		wantErr        error
	}{
		{
			name:           "checksum before format",
			corruptHeader:  []int{3},
			corruptPayload: []int{1},
			wantErr:        zip.ErrChecksum,
		},
		{
			name:           "format before checksum",
			corruptHeader:  []int{1},
			corruptPayload: []int{3},
			wantErr:        zip.ErrFormat,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmp := t.TempDir()
			original := filepath.Join(tmp, "original.zip")
			entries := zipParallelStoredEntries(16)
			writeTestZip(t, original, zip.Store, entries)
			allIndices := append(append([]int{}, tc.corruptHeader...), tc.corruptPayload...)
			dataOffsets, headerOffsets := zipParallelEntryOffsets(t, original, allIndices...)
			raw, err := os.ReadFile(original)
			if err != nil {
				t.Fatal(err)
			}
			for _, index := range tc.corruptHeader {
				raw[headerOffsets[index]] ^= 0xff
			}
			for _, index := range tc.corruptPayload {
				raw[dataOffsets[index]] ^= 0xff
			}
			corruptPath := filepath.Join(tmp, "corrupt.zip")
			if err := os.WriteFile(corruptPath, raw, 0o600); err != nil {
				t.Fatal(err)
			}

			out := filepath.Join(tmp, "out")
			if err := os.MkdirAll(out, 0o755); err != nil {
				t.Fatal(err)
			}
			archive, err := openZipParallelArchive(corruptPath)
			if err != nil {
				t.Fatal(err)
			}
			plan, ok := planZipParallelExtraction(archive.reader, out, defaultArchiveExtractLimits)
			if !ok {
				archive.close()
				t.Fatal("expected corrupted payloads to still produce a parallel plan")
			}
			if err := archive.grow(4); err != nil {
				archive.close()
				t.Fatal(err)
			}
			started := make(chan struct{}, 2)
			release := make(chan struct{})
			origHook := zipParallelBeforeJob
			t.Cleanup(func() { zipParallelBeforeJob = origHook })
			zipParallelBeforeJob = func(job zipParallelJob) {
				if job.index != 1 && job.index != 3 {
					return
				}
				started <- struct{}{}
				<-release
			}
			type runResult struct {
				count int
				total int64
				err   error
			}
			done := make(chan runResult, 1)
			go func() {
				count, total, err := runZipParallelWorkers(archive.reader, plan, 4, defaultArchiveExtractLimits)
				done <- runResult{count: count, total: total, err: err}
			}()
			for i := 0; i < 2; i++ {
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					close(release)
					archive.close()
					t.Fatal("corrupt jobs did not start concurrently")
				}
			}
			close(release)
			result := <-done
			archive.close()
			if !errors.Is(result.err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", result.err, tc.wantErr)
			}
			if result.count != 1 || result.total != int64(len(entries[0].data)) {
				t.Fatalf("partial result = (%d, %d), want (1, %d)", result.count, result.total, len(entries[0].data))
			}
			for _, index := range allIndices {
				if index == 0 {
					continue
				}
				if _, statErr := os.Stat(filepath.Join(out, entries[index].name)); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("failed entry %s left a target behind: %v", entries[index].name, statErr)
				}
			}
		})
	}
}

func TestExtractArchiveParallelErrorCleansStaging(t *testing.T) {
	tmp := t.TempDir()
	original := filepath.Join(tmp, "original.zip")
	entries := zipParallelTestEntries(128)
	writeTestZip(t, original, zip.Store, entries)
	dataOffsets, _ := zipParallelEntryOffsets(t, original, 2)
	raw, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	raw[dataOffsets[2]] ^= 0xff
	corruptPath := filepath.Join(tmp, "corrupt.zip")
	if err := os.WriteFile(corruptPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(tmp, "out")
	if _, err := ExtractArchiveWithPassword(corruptPath, "corrupt.zip", "", dest, nil); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("parallel failure error = %v, want checksum error", err)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed extraction created destination: %v", err)
	}
	assertNoArchiveTempEntries(t, tmp)

	existing := filepath.Join(tmp, "existing")
	archiveTestWriteFile(t, filepath.Join(existing, "keep.txt"), "keep")
	if _, err := ExtractArchiveWithPassword(corruptPath, "corrupt.zip", "", existing, nil); !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("parallel failure into existing dir error = %v, want checksum error", err)
	}
	left, err := os.ReadDir(existing)
	if err != nil || len(left) != 1 || left[0].Name() != "keep.txt" {
		t.Fatalf("failed extraction modified destination: %v, err=%v", left, err)
	}
	assertNoArchiveTempEntries(t, tmp)
}

func TestZipParallelPlanHonorsLimits(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "limits.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "a.txt", data: "1234"},
		{name: "b.txt", data: "1234"},
		{name: "c.txt", data: "1234"},
	})
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	if _, ok := planZipParallelExtraction(&zr.Reader, tmp, archiveExtractLimits{maxFiles: 2, maxTotalBytes: 100}); ok {
		t.Fatal("plan should reject archives over the file count limit")
	}
	if _, ok := planZipParallelExtraction(&zr.Reader, tmp, archiveExtractLimits{maxFiles: 10, maxTotalBytes: 11}); ok {
		t.Fatal("plan should reject archives over the total byte limit")
	}
	plan, ok := planZipParallelExtraction(&zr.Reader, tmp, archiveExtractLimits{maxFiles: 3, maxTotalBytes: 12})
	if !ok || plan.fileCount != 3 {
		t.Fatalf("plan at exact limits = (%+v, %v), want 3 files and ok", plan, ok)
	}
}

func TestZipParallelWorkersHonorLimits(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "limits.zip")
	writeTestZip(t, zipPath, zip.Deflate, []archiveTestFile{
		{name: "a.txt", data: "1234"},
		{name: "b.txt", data: "1234"},
		{name: "c.txt", data: "1234"},
	})
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	t.Run("file count", func(t *testing.T) {
		out := filepath.Join(tmp, "file-limit")
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		plan, ok := planZipParallelExtraction(&zr.Reader, out, defaultArchiveExtractLimits)
		if !ok {
			t.Fatal("expected baseline plan")
		}
		if _, _, err := runZipParallelWorkers(&zr.Reader, plan, 2, archiveExtractLimits{maxFiles: 2, maxTotalBytes: 100}); err == nil || !strings.Contains(err.Error(), "exceeded 2 file limit") {
			t.Fatalf("file limit error = %v", err)
		}
		entries, err := os.ReadDir(out)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 0 {
			t.Fatalf("file limit wrote entries before failing: %v", entries)
		}
	})

	t.Run("total bytes", func(t *testing.T) {
		out := filepath.Join(tmp, "byte-limit")
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		plan, ok := planZipParallelExtraction(&zr.Reader, out, defaultArchiveExtractLimits)
		if !ok {
			t.Fatal("expected baseline plan")
		}
		_, total, err := runZipParallelWorkers(&zr.Reader, plan, 2, archiveExtractLimits{maxFiles: 10, maxTotalBytes: 6})
		if !errors.Is(err, errZipParallelSizeLimit) {
			t.Fatalf("byte limit error = %v", err)
		}
		if total > 6 {
			t.Fatalf("reported bytes = %d, want <= 6", total)
		}
		var diskBytes int64
		entries, err := os.ReadDir(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				t.Fatal(err)
			}
			diskBytes += info.Size()
		}
		if diskBytes > 6 {
			t.Fatalf("bytes written = %d, want <= 6", diskBytes)
		}
	})
}
