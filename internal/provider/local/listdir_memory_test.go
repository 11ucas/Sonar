package local

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

func assertNameSharesPath(t *testing.T, entry provider.Entry) {
	t.Helper()
	if entry.Name == "" || len(entry.Path) < len(entry.Name) ||
		entry.Path[len(entry.Path)-len(entry.Name):] != entry.Name {
		t.Fatalf("entry path %q does not end with non-empty name %q", entry.Path, entry.Name)
	}
	pathData := unsafe.StringData(entry.Path)
	nameData := unsafe.StringData(entry.Name)
	if pathData == nil || nameData == nil {
		t.Fatalf("unexpected nil string data for path=%q name=%q", entry.Path, entry.Name)
	}
	want := unsafe.Add(unsafe.Pointer(pathData), len(entry.Path)-len(entry.Name))
	if unsafe.Pointer(nameData) != want {
		t.Fatalf("entry name %q does not share path %q backing storage", entry.Name, entry.Path)
	}
}

func assertEntryFieldsEqual(t *testing.T, got, want provider.Entry) {
	t.Helper()
	if got.HostID != want.HostID ||
		got.Path != want.Path ||
		got.SourcePath != want.SourcePath ||
		got.Name != want.Name ||
		got.Ext != want.Ext ||
		got.IsDir != want.IsDir ||
		got.Size != want.Size ||
		got.Mode != want.Mode ||
		!got.ModTime.Equal(want.ModTime) ||
		!got.AddedTime().Equal(want.AddedTime()) ||
		got.MimeType != want.MimeType ||
		got.IsHidden != want.IsHidden ||
		got.Symlink != want.Symlink ||
		!slices.Equal(got.NativeTags, want.NativeTags) ||
		got.NativeTagsKnown != want.NativeTagsKnown ||
		got.CloudState() != want.CloudState() ||
		got.CloudStub() != want.CloudStub() ||
		got.CloudAppDir() != want.CloudAppDir() ||
		got.TrashManaged() != want.TrashManaged() ||
		got.TrashOriginalPath() != want.TrashOriginalPath() ||
		!got.TrashDeletedAt().Equal(want.TrashDeletedAt()) ||
		got.TrashRestorable() != want.TrashRestorable() ||
		got.TrashBlockReason() != want.TrashBlockReason() ||
		got.TrashInfoPath() != want.TrashInfoPath() {
		t.Fatalf("entry mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestJoinChildPathBytesSharesPathAndHandlesEdges(t *testing.T) {
	root := filepath.Clean(string(os.PathSeparator))
	abs := filepath.Clean(t.TempDir())
	rel := filepath.Clean(filepath.Join("some", "relative", "dir"))
	trailing := abs + string(os.PathSeparator)
	cases := []struct {
		dir  string
		name string
	}{
		{".", "child.txt"},
		{abs, "child.txt"},
		{abs, ".Env.TXT"},
		{rel, "éclair.txt"},
		{root, "日本語.txt"},
		{trailing, "child.txt"},
		{abs, ""},
	}
	for _, tc := range cases {
		full, name := joinChildPathBytes(tc.dir, []byte(tc.name))
		if want := joinChildPath(tc.dir, tc.name); full != want || name != tc.name {
			t.Fatalf("joinChildPathBytes(%q,%q)=(%q,%q) want (%q,%q)",
				tc.dir, tc.name, full, name, want, tc.name)
		}
		if tc.name != "" {
			pathData := unsafe.StringData(full)
			nameData := unsafe.StringData(name)
			want := unsafe.Add(unsafe.Pointer(pathData), len(full)-len(name))
			if unsafe.Pointer(nameData) != want {
				t.Fatalf("joinChildPathBytes(%q,%q) name does not share path backing", tc.dir, tc.name)
			}
		}
	}
}

func TestJoinChildPathUTF16SharesPathAndHandlesEdges(t *testing.T) {
	root := filepath.Clean(string(os.PathSeparator))
	abs := filepath.Clean(t.TempDir())
	rel := filepath.Clean(filepath.Join("some", "relative", "dir"))
	names := [][]uint16{
		utf16.Encode([]rune("child.txt")),
		utf16.Encode([]rune("réport😀.TXT")),
		utf16.Encode([]rune("日本語")),
		{'.', 'E', 'n', 'v', '.', 'T', 'X', 'T'},
		{'a', 0xD800, 'b'},
		{0xD83D, 0xDE00},
		{0xD83D},
		{0, 'x', 'y'},
		{},
	}
	for _, dir := range []string{".", abs, rel, root} {
		for _, rawBase := range names {
			raw := append(append([]uint16(nil), rawBase...), 0, 'x', 'y')
			wantName := winUTF16ToString(raw)
			full, name := joinChildPathUTF16(dir, raw)
			wantFull := joinChildPath(dir, wantName)
			if full != wantFull || name != wantName {
				t.Fatalf("joinChildPathUTF16(%q,%v)=(%q,%q) want (%q,%q)",
					dir, rawBase, full, name, wantFull, wantName)
			}
			if wantName != "" {
				pathData := unsafe.StringData(full)
				nameData := unsafe.StringData(name)
				want := unsafe.Add(unsafe.Pointer(pathData), len(full)-len(name))
				if unsafe.Pointer(nameData) != want {
					t.Fatalf("joinChildPathUTF16(%q,%q) name does not share path backing",
						dir, wantName)
				}
			}
		}
	}
}

func TestPendingEntriesMaterializesExactEntries(t *testing.T) {
	var pending pendingEntries
	const n = 5000
	const baseDir = "/tmp/sonar-pending"
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("File_%05d.TXT", i)
		full := joinChildPath(baseDir, name)
		pending.append(pendingEntry{
			path:       full,
			name:       pathNameSuffix(full, name),
			symlink:    fmt.Sprintf("target-%d", i),
			modTime:    time.Unix(int64(i), int64(i*1000)),
			addedTime:  time.Unix(int64(i)+1, int64(i*2000)),
			size:       int64(i * 7),
			mode:       0o640,
			cloudState: provider.CloudState(i % 2),
			isDir:      i%5 == 0,
		})
	}
	if pending.len() != n {
		t.Fatalf("pending.len()=%d want %d", pending.len(), n)
	}
	entries := pending.entries()
	if len(entries) != n || cap(entries) != n {
		t.Fatalf("entries len=%d cap=%d want %d/%d", len(entries), cap(entries), n, n)
	}
	for i, got := range entries {
		name := fmt.Sprintf("File_%05d.TXT", i)
		full := joinChildPath(baseDir, name)
		isDir := i%5 == 0
		ext := ".txt"
		mimeType := "text/plain"
		if isDir {
			ext = ""
			mimeType = "inode/directory"
		}
		want := provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     full,
			Name:     pathNameSuffix(full, name),
			Ext:      ext,
			IsDir:    isDir,
			Size:     int64(i * 7),
			Mode:     0o640,
			ModTime:  time.Unix(int64(i), int64(i*1000)),
			MimeType: mimeType,
			IsHidden: false,
			Symlink:  fmt.Sprintf("target-%d", i),
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:  time.Unix(int64(i)+1, int64(i*2000)),
				CloudState: provider.CloudState(i % 2),
			}),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("entries[%d]\n got: %+v\nwant: %+v", i, got, want)
		}
		assertNameSharesPath(t, got)
	}

	var empty pendingEntries
	if got := empty.entries(); len(got) != 0 || cap(got) != 0 {
		t.Fatalf("empty pending entries len=%d cap=%d want 0/0", len(got), cap(got))
	}
}

func TestChildPathBlobSharesPathAndNameBacking(t *testing.T) {
	clean := filepath.Clean(t.TempDir())
	names := []string{"alpha.txt", "Beta.md", ".hidden", "日本語.txt"}
	blob := buildChildPathBlob(clean, len(names), func(i int) string { return names[i] })
	for i, name := range names {
		full, sharedName := blob.path(i, name)
		if want := joinChildPath(clean, name); full != want || sharedName != name {
			t.Fatalf("blob.path(%d)=(%q,%q) want (%q,%q)",
				i, full, sharedName, want, name)
		}
		pathData := unsafe.StringData(full)
		nameData := unsafe.StringData(sharedName)
		want := unsafe.Add(unsafe.Pointer(pathData), len(full)-len(sharedName))
		if unsafe.Pointer(nameData) != want {
			t.Fatalf("blob.path(%d) name does not share path backing", i)
		}
	}

	direct := buildChildPathBlob(".", len(names), func(i int) string { return names[i] })
	for i, name := range names {
		full, sharedName := direct.path(i, name)
		if full != name || sharedName != name {
			t.Fatalf("direct blob.path(%d)=(%q,%q) want (%q,%q)", i, full, sharedName, name, name)
		}
		pathData := unsafe.StringData(full)
		nameData := unsafe.StringData(sharedName)
		if unsafe.Pointer(pathData) != unsafe.Pointer(nameData) {
			t.Fatalf("direct blob.path(%d) name does not share path backing", i)
		}
	}

	special := childPathBlob{clean: clean, special: true}
	full, sharedName := special.path(0, "special.txt")
	if want := joinChildPath(clean, "special.txt"); full != want || sharedName != "special.txt" {
		t.Fatalf("special blob.path=(%q,%q) want (%q,%q)", full, sharedName, want, "special.txt")
	}
}

func TestWinBulkPendingEntryMatchesWinBulkEntry(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	modNano := time.Date(2027, 1, 1, 8, 30, 0, 123000000, time.UTC).UnixNano()
	raw := utf16.Encode([]rune(".Env.TXT"))
	full, name := joinChildPathUTF16(dir, raw)
	pending, ok := winBulkPendingEntry(full, name, winAttrReadonly, 123, modNano)
	if !ok {
		t.Fatal("expected regular file to be accepted")
	}
	entry := pending.providerEntry()
	want := provider.Entry{
		HostID:   provider.LocalHostID,
		Path:     joinChildPath(dir, ".Env.TXT"),
		Name:     ".Env.TXT",
		Ext:      ".txt",
		IsDir:    false,
		Size:     123,
		Mode:     0o444,
		ModTime:  time.Unix(0, modNano),
		MimeType: "text/plain",
		IsHidden: true,
	}
	assertEntryFieldsEqual(t, entry, want)
	assertNameSharesPath(t, entry)
}

func TestListDirMatchesReferenceFieldsSortingAndCapacity(t *testing.T) {
	dir := t.TempDir()
	files := []struct {
		name string
		mode os.FileMode
	}{
		{"Hello.TXT", 0o640},
		{"photo.PNG", 0o644},
		{".hidden.md", 0o644},
		{"readonly.dat", 0o444},
	}
	for _, f := range files {
		path := filepath.Join(dir, f.name)
		if err := os.WriteFile(path, []byte("x"), f.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, f.mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"zeta-dir", "Alpha-Dir"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Keep the directory under bulkNativeTagsMaxEntries so the Darwin fast
	// path synchronously hydrates tags and can be compared field-for-field.
	for i := 0; i < 30; i++ {
		name := fmt.Sprintf("file_%03d.txt", i)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Symlink coverage exercises fast-path resolution and, where a platform
	// declines reparse entries, the generic fallback.
	_ = os.Symlink("Hello.TXT", filepath.Join(dir, "link-file"))
	_ = os.Symlink("zeta-dir", filepath.Join(dir, "link-dir"))

	p := New(nil)
	ctx := context.Background()
	clean := filepath.Clean(dir)
	got, err := p.ListDir(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	want := referenceListDirEntries(t, clean)
	if len(got) != len(want) {
		t.Fatalf("entries=%d want %d", len(got), len(want))
	}
	if cap(got) != len(got) {
		t.Fatalf("ListDir cap=%d want len=%d", cap(got), len(got))
	}
	for i := range want {
		assertEntryFieldsEqual(t, got[i], want[i])
		assertNameSharesPath(t, got[i])
	}

	generic, err := p.listDirGeneric(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	if cap(generic) != len(generic) {
		t.Fatalf("generic cap=%d want len=%d", cap(generic), len(generic))
	}
	for i := range want {
		assertEntryFieldsEqual(t, generic[i], want[i])
		assertNameSharesPath(t, generic[i])
	}

	fallback, err := p.listDirGenericReadDir(ctx, clean)
	if err != nil {
		t.Fatal(err)
	}
	if cap(fallback) != len(fallback) {
		t.Fatalf("fallback cap=%d want len=%d", cap(fallback), len(fallback))
	}
	for i := range want {
		assertEntryFieldsEqual(t, fallback[i], want[i])
		assertNameSharesPath(t, fallback[i])
	}
}

func TestListDirDotMatchesNameAndPath(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.txt", "A.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	entries, err := New(nil).ListDir(context.Background(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || cap(entries) != 2 {
		t.Fatalf("entries len=%d cap=%d want 2/2", len(entries), cap(entries))
	}
	if entries[0].Name != "A.txt" || entries[1].Name != "b.txt" {
		t.Fatalf("unexpected order: %v", entryNames(entries))
	}
	for _, entry := range entries {
		if entry.Path != entry.Name {
			t.Fatalf("entry path=%q name=%q want equal", entry.Path, entry.Name)
		}
		assertNameSharesPath(t, entry)
	}
}

func referenceListDirEntries(t *testing.T, clean string) []provider.Entry {
	t.Helper()
	des, err := os.ReadDir(clean)
	if err != nil {
		t.Fatal(err)
	}
	entries := make([]provider.Entry, 0, len(des))
	for _, de := range des {
		name := de.Name()
		full := filepath.Join(clean, name)
		info, err := de.Info()
		if err != nil {
			continue
		}
		isDir := de.IsDir()
		var symlink string
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Readlink(full); err == nil {
				symlink = target
			}
			if st, err := os.Stat(full); err == nil {
				isDir = st.IsDir()
				info = st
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
		tags, known := readNativeTagsBestEffort(full)
		entries = append(entries, provider.Entry{
			HostID:          provider.LocalHostID,
			Path:            full,
			Name:            name,
			Ext:             ext,
			IsDir:           isDir,
			Size:            info.Size(),
			Mode:            uint32(info.Mode().Perm()),
			ModTime:         info.ModTime(),
			MimeType:        mimeType,
			IsHidden:        strings.HasPrefix(name, "."),
			Symlink:         symlink,
			NativeTags:      tags,
			NativeTagsKnown: known,
			Extras: provider.NewEntryExtras(provider.EntryExtras{
				AddedTime:  directoryAddedTime(full),
				CloudState: cloudState,
			}),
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
