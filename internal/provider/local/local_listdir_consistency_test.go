package local

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

func TestListDirMatchesOSMetadataAndOrder(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Hello.TXT"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "photo.PNG"), []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.md"), []byte("secret"), 0o640); err != nil {
		t.Fatal(err)
	}
	readonlyPath := filepath.Join(dir, "readonly.dat")
	if err := os.WriteFile(readonlyPath, []byte("r"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readonlyPath, 0o444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(readonlyPath, 0o644)
	for _, name := range []string{"zeta-dir", "Alpha-Dir"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	got, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := referenceListDir(t, dir)
	assertEntriesEqual(t, got, want)
	assertListDirSorted(t, got)
}

func TestListDirMatchesReferenceWithSymlinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "target.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "target-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", filepath.Join(dir, "link-file")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Symlink("target-dir", filepath.Join(dir, "link-dir")); err != nil {
		t.Fatal(err)
	}

	got, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	assertEntriesEqual(t, got, referenceListDir(t, dir))
}

func TestExtensionMimeReusesCommonStrings(t *testing.T) {
	cases := []struct {
		name string
		ext  string
		mime string
	}{
		{"notes.txt", ".txt", "text/plain"},
		{"README.MD", ".md", "text/markdown"},
		{"photo.png", ".png", "image/png"},
		{"PHOTO.PNG", ".png", "image/png"},
		{"clip.MP4", ".mp4", "video/mp4"},
		{"report.PDF", ".pdf", "application/pdf"},
		{"archive.tar.gz", ".gz", "application/gzip"},
		{"notes.MARKDOWN", ".markdown", "text/markdown"},
		{"no-extension", "", "application/octet-stream"},
	}
	for _, tc := range cases {
		ext, mimeType := extensionMime(tc.name)
		if ext != tc.ext || mimeType != tc.mime {
			t.Fatalf("extensionMime(%q) = (%q, %q), want (%q, %q)",
				tc.name, ext, mimeType, tc.ext, tc.mime)
		}
	}

	for _, name := range []string{"FILE.UNKNOWN", "file.unknown", "FILE.ÉCLAIR", "sheet.XLSX", "icon.ICO"} {
		ext, mimeType := extensionMime(name)
		wantExt := strings.ToLower(filepath.Ext(name))
		if ext != wantExt {
			t.Fatalf("extensionMime(%q) ext = %q, want %q", name, ext, wantExt)
		}
		if wantMime := detectMimeByExt(wantExt); mimeType != wantMime {
			t.Fatalf("extensionMime(%q) mime = %q, want %q", name, mimeType, wantMime)
		}
	}

	for _, name := range []string{"notes.txt", "README.MD", "photo.PNG", "clip.MP4", "report.PDF"} {
		allocs := testing.AllocsPerRun(100, func() {
			_, _ = extensionMime(name)
		})
		if allocs != 0 {
			t.Fatalf("extensionMime(%q) allocs=%.0f want 0", name, allocs)
		}
	}

	for ext, want := range commonExtensionByExt {
		wantMime := commonExtensionMime(want)
		for _, name := range []string{"file" + ext, "FILE" + strings.ToUpper(ext)} {
			gotExt, gotMime := extensionMime(name)
			if gotExt != want.ext || gotMime != wantMime {
				t.Fatalf("extensionMime(%q) = (%q, %q), want (%q, %q)",
					name, gotExt, gotMime, want.ext, wantMime)
			}
		}
	}
}

func TestListDirSkipsStaleICloudStub(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notes, []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".notes.txt.icloud"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	orphanStub := filepath.Join(dir, ".orphan.pdf.icloud")
	if err := os.WriteFile(orphanStub, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := New(nil).ListDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries=%d want 2: %+v", len(entries), entries)
	}
	byName := make(map[string]provider.Entry, len(entries))
	for _, ent := range entries {
		byName[ent.Name] = ent
	}
	if _, dup := byName["notes.txt.icloud"]; dup {
		t.Fatal("stale placeholder must not appear as a regular entry")
	}
	orphan, ok := byName["orphan.pdf"]
	if !ok {
		t.Fatalf("expected logical orphan.pdf entry, got %+v", entries)
	}
	if orphan.CloudState != provider.CloudOnly || orphan.CloudStub != orphanStub ||
		orphan.Ext != ".pdf" || orphan.MimeType != "application/pdf" {
		t.Fatalf("unexpected orphan stub entry: %+v", orphan)
	}
	local, ok := byName["notes.txt"]
	if !ok || local.CloudState != provider.CloudNone || local.CloudStub != "" {
		t.Fatalf("unexpected local sibling entry: %+v", local)
	}
}

func TestListDirICloudAppAggregationOnFastPath(t *testing.T) {
	home := t.TempDir()
	md := icloud.MobileDocsDir(home)
	driveRoot := icloud.DriveRoot(home)
	pagesDocs := filepath.Join(md, "com~apple~Pages", "Documents")
	for _, d := range []string{driveRoot, pagesDocs} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	p := New(nil)
	p.SetICloudMobileDocs(md)
	entries, err := p.ListDir(context.Background(), driveRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries=%d want 1: %+v", len(entries), entries)
	}
	ent := entries[0]
	if ent.Path != pagesDocs || ent.Name != "Pages" || !ent.IsDir || !ent.CloudAppDir {
		t.Fatalf("unexpected aggregated app container: %+v", ent)
	}
}

func referenceListDir(t *testing.T, dir string) []provider.Entry {
	t.Helper()
	des, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]provider.Entry, 0, len(des))
	for _, de := range des {
		name := de.Name()
		full := filepath.Join(dir, name)
		info, err := de.Info()
		if err != nil {
			continue
		}
		isDir := de.IsDir()
		var symlink string
		if info.Mode()&os.ModeSymlink != 0 {
			symlink, _ = os.Readlink(full)
			if target, statErr := os.Stat(full); statErr == nil {
				isDir = target.IsDir()
				info = target
			}
		}
		ext := ""
		mimeType := "inode/directory"
		cloudState := provider.CloudNone
		if !isDir {
			ext = strings.ToLower(filepath.Ext(name))
			mimeType = detectMimeByExt(ext)
			if icloud.IsDataless(full, info) {
				cloudState = provider.CloudOnly
			}
		}
		nativeTags, nativeKnown := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            name,
			Ext:             ext,
			IsDir:           isDir,
			Size:            info.Size(),
			Mode:            uint32(info.Mode().Perm()),
			ModTime:         info.ModTime(),
			AddedTime:       directoryAddedTime(full),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(name, "."),
			Symlink:         symlink,
			CloudState:      cloudState,
			NativeTags:      nativeTags,
			NativeTagsKnown: nativeKnown,
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})
	return entries
}

func assertEntriesEqual(t *testing.T, got, want []provider.Entry) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("entries=%d want %d\ngot:  %v\nwant: %v", len(got), len(want), got, want)
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.HostID != w.HostID ||
			g.Path != w.Path ||
			g.Name != w.Name ||
			g.Ext != w.Ext ||
			g.IsDir != w.IsDir ||
			g.Size != w.Size ||
			g.Mode != w.Mode ||
			!g.ModTime.Equal(w.ModTime) ||
			!g.AddedTime.Equal(w.AddedTime) ||
			g.MimeType != w.MimeType ||
			g.IsHidden != w.IsHidden ||
			g.Symlink != w.Symlink ||
			g.CloudState != w.CloudState ||
			g.CloudStub != w.CloudStub ||
			g.CloudAppDir != w.CloudAppDir ||
			g.NativeTagsKnown != w.NativeTagsKnown ||
			!slices.Equal(g.NativeTags, w.NativeTags) {
			t.Fatalf("entry[%d] mismatch\n got: %+v\nwant: %+v", i, g, w)
		}
	}
}

func assertListDirSorted(t *testing.T, entries []provider.Entry) {
	t.Helper()
	if !sort.SliceIsSorted(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	}) {
		t.Fatalf("entries are not sorted directories-first case-insensitively: %v", entryNames(entries))
	}
}
