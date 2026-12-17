package fileops

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func TestCompressFormatsRoundTripAndUndo(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "work")
	docsDir := filepath.Join(srcDir, "docs")
	emptyDir := filepath.Join(docsDir, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fileA := filepath.Join(srcDir, "notes.txt")
	fileB := filepath.Join(docsDir, "readme.md")
	if err := os.WriteFile(fileA, []byte("hello sonar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("# docs\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr := New(reg)
	ctx := context.Background()

	for _, fmtInfo := range SupportedArchiveFormats() {
		t.Run(string(fmtInfo.Format), func(t *testing.T) {
			outPath, err := mgr.CompressToDir(ctx, provider.LocalHostID, []string{fileA, docsDir}, srcDir, "bundle", fmtInfo.Format)
			if err != nil {
				t.Fatalf("CompressToDir(%s) failed: %v", fmtInfo.Format, err)
			}
			wantPath := filepath.Join(srcDir, "bundle"+fmtInfo.Ext)
			if outPath != wantPath {
				t.Fatalf("outPath = %q, want %q", outPath, wantPath)
			}
			if _, err := os.Stat(outPath); err != nil {
				t.Fatalf("expected created archive %q: %v", outPath, err)
			}

			listed, err := preview.InspectArchive(outPath, filepath.Base(outPath))
			if err != nil {
				t.Fatalf("InspectArchive(%s) failed: %v", outPath, err)
			}
			if listed.TotalFiles != 2 {
				t.Fatalf("expected 2 files in %s archive, got %d (entries=%+v)", fmtInfo.Format, listed.TotalFiles, listed.Entries)
			}

			extractDir := filepath.Join(tmp, "out-"+string(fmtInfo.Format))
			if _, err := preview.ExtractArchive(outPath, filepath.Base(outPath), "", extractDir); err != nil {
				t.Fatalf("ExtractArchive(%s) failed: %v", outPath, err)
			}
			gotA, err := os.ReadFile(filepath.Join(extractDir, "notes.txt"))
			if err != nil || string(gotA) != "hello sonar\n" {
				t.Fatalf("extracted notes.txt mismatch: data=%q err=%v", gotA, err)
			}
			gotB, err := os.ReadFile(filepath.Join(extractDir, "docs", "readme.md"))
			if err != nil || string(gotB) != "# docs\n" {
				t.Fatalf("extracted docs/readme.md mismatch: data=%q err=%v", gotB, err)
			}

			// Undo should delete the newly created archive
			if _, err := mgr.Undo(ctx); err != nil {
				t.Fatalf("Undo failed: %v", err)
			}
			if _, err := os.Stat(outPath); !os.IsNotExist(err) {
				t.Fatalf("expected archive %q removed after Undo, stat err=%v", outPath, err)
			}
		})
	}
}

func TestCompressCollisionDedupeAndNestedSelection(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "project")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	topFile := filepath.Join(tmp, "report.txt")
	subFile := filepath.Join(sub, "item.txt")
	if err := os.WriteFile(topFile, []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(subFile, []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr := New(reg)
	ctx := context.Background()

	stem := ArchiveStemForEntries([]provider.Entry{{Name: "report.txt", Path: topFile}}, "Archive")
	if stem != "report" {
		t.Fatalf("ArchiveStemForEntries(file) = %q, want report", stem)
	}
	dirStem := ArchiveStemForEntries([]provider.Entry{{Name: "project", Path: dir, IsDir: true}}, "Archive")
	if dirStem != "project" {
		t.Fatalf("ArchiveStemForEntries(dir) = %q, want project", dirStem)
	}
	multiStem := ArchiveStemForEntries([]provider.Entry{{Name: "a"}, {Name: "b"}}, "归档")
	if multiStem != "归档" {
		t.Fatalf("ArchiveStemForEntries(multi) = %q, want 归档", multiStem)
	}

	// First archive -> report.zip
	first, err := mgr.CompressToDir(ctx, provider.LocalHostID, []string{topFile}, tmp, stem, ArchiveFormatZip)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first) != "report.zip" {
		t.Fatalf("first archive = %q, want report.zip", first)
	}
	// Second archive -> report (1).zip
	second, err := mgr.CompressToDir(ctx, provider.LocalHostID, []string{topFile}, tmp, stem, ArchiveFormatZip)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(second) != "report (1).zip" {
		t.Fatalf("second archive = %q, want report (1).zip", second)
	}

	// Nested selection (dir + sub + subFile) must not duplicate files inside archive
	nestedOut, err := mgr.CompressToDir(ctx, provider.LocalHostID, []string{subFile, dir, sub}, tmp, "project", ArchiveFormatTarGz)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := preview.InspectArchive(nestedOut, filepath.Base(nestedOut))
	if err != nil {
		t.Fatal(err)
	}
	if listed.TotalFiles != 1 {
		t.Fatalf("expected 1 deduplicated file in nested archive, got %d (%+v)", listed.TotalFiles, listed.Entries)
	}
}

func TestCompressSymlinkDoesNotLoop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink test requires unix permissions")
	}
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "loop")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "self")); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr := New(reg)
	out, err := mgr.CompressToDir(context.Background(), provider.LocalHostID, []string{dir}, tmp, "loop", ArchiveFormatTarGz)
	if err != nil {
		t.Fatalf("CompressToDir with symlink loop failed: %v", err)
	}
	extractDir := filepath.Join(tmp, "extracted")
	exRes, err := preview.ExtractArchive(out, filepath.Base(out), "", extractDir)
	if err != nil {
		t.Fatalf("ExtractArchive failed: %v", err)
	}
	if exRes.ExtractedFiles != 1 {
		t.Fatalf("expected 1 extracted regular file, got %d", exRes.ExtractedFiles)
	}
}

func TestCompressRemoteProvider(t *testing.T) {
	// Wrap local.Provider under a non-local hostID to exercise the remote FileProvider path.
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "srv")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcFile := filepath.Join(srcDir, "data.txt")
	if err := os.WriteFile(srcFile, []byte("remote payload"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	remoteHost := provider.HostID("remote-ssh")
	reg.Register(newTestTagProvider(remoteHost, nil))
	mgr := New(reg)

	out, err := mgr.CompressToDir(context.Background(), remoteHost, []string{srcFile}, srcDir, "data", ArchiveFormatZip)
	if err != nil {
		t.Fatalf("remote CompressToDir failed: %v", err)
	}
	listed, err := preview.InspectArchive(out, filepath.Base(out))
	if err != nil {
		t.Fatal(err)
	}
	if listed.TotalFiles != 1 || listed.Entries[0].Path != "data.txt" {
		t.Fatalf("unexpected remote archive contents: %+v", listed)
	}
}
