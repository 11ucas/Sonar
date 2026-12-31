package local

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

func TestJoinEntryPathMatchesFilepathJoin(t *testing.T) {
	root := filepath.Clean(string(os.PathSeparator))
	abs := filepath.Clean(t.TempDir())
	rel := filepath.Clean(filepath.Join("some", "relative", "dir"))
	cases := []struct {
		dir  string
		name string
	}{
		{".", "child.txt"},
		{abs, "child.txt"},
		{rel, "child.txt"},
		{root, "child.txt"},
	}
	for _, tc := range cases {
		got := joinEntryPath(tc.dir, tc.name)
		want := filepath.Join(tc.dir, tc.name)
		if got != want {
			t.Fatalf("joinEntryPath(%q,%q)=%q want %q", tc.dir, tc.name, got, want)
		}
	}
}

func TestExtensionMimeNormalizesExtension(t *testing.T) {
	names := []string{
		"", "README", "file.TXT", "file.Md", "archive.Tar.GZ", "photo.JPEG",
		"weird.UNKNOWNNEXT", "unicode.ÉCLAIR", "long." + strings.Repeat("Ab", 15),
		"dot.", ".hidden", ".ENV",
	}
	for _, name := range names {
		want := strings.ToLower(filepath.Ext(name))
		got, mimeType := extensionMime(name)
		if got != want {
			t.Fatalf("extensionMime(%q) ext=%q want %q", name, got, want)
		}
		if wantMime := detectMimeByExt(want); mimeType != wantMime {
			t.Fatalf("extensionMime(%q) mime=%q want %q", name, mimeType, wantMime)
		}
	}
}

func TestSortWinBulkItemsMatchesOSReadDirOrder(t *testing.T) {
	raw := []winBulkItem{
		{Name: "beta"},
		{Name: "Alpha", Attributes: winAttrDirectory},
		{Name: "alpha"},
		{Name: "ALPHA"},
		{Name: "Éclair", Attributes: winAttrDirectory},
		{Name: "éclair"},
		{Name: "zeta", Attributes: winAttrDirectory},
		{Name: "FILE_001.TXT"},
		{Name: "File_001.txt"},
		{Name: "file_002.txt"},
	}

	// Fallback order is os.ReadDir's bytewise name sort followed by the shared
	// stable directories-first case-insensitive sort.
	want := append([]winBulkItem(nil), raw...)
	slices.SortFunc(want, func(a, b winBulkItem) int {
		return strings.Compare(a.Name, b.Name)
	})
	sort.SliceStable(want, func(i, j int) bool {
		di := want[i].Attributes&winAttrDirectory != 0
		dj := want[j].Attributes&winAttrDirectory != 0
		if di != dj {
			return di
		}
		return strings.ToLower(want[i].Name) < strings.ToLower(want[j].Name)
	})

	sortWinBulkItems(raw)
	for i := range want {
		if raw[i].Name != want[i].Name || raw[i].Attributes != want[i].Attributes {
			t.Fatalf("raw[%d]=(%q,%#x) want (%q,%#x)",
				i, raw[i].Name, raw[i].Attributes, want[i].Name, want[i].Attributes)
		}
	}
}

func TestParseWinBulkItemDecodesNameAndMetadata(t *testing.T) {
	raw := append(utf16.Encode([]rune("réport😀.TXT")), 0, 'x', 'y')
	item := parseWinBulkItem(winAttrReadonly, raw, 0x00000001, 0x00000002, 1234567890)
	if item.Name != "réport😀.TXT" {
		t.Fatalf("name=%q", item.Name)
	}
	if item.Attributes != winAttrReadonly {
		t.Fatalf("attrs=%#x", item.Attributes)
	}
	if want := int64(1<<32 + 2); item.Size != want {
		t.Fatalf("size=%d want %d", item.Size, want)
	}
	if item.ModTimeNano != 1234567890 {
		t.Fatalf("modtime=%d", item.ModTimeNano)
	}

	ascii := parseWinBulkItem(0, utf16.Encode([]rune("plain.bin")), 0, 7, 42)
	if ascii.Name != "plain.bin" || ascii.Size != 7 || ascii.ModTimeNano != 42 {
		t.Fatalf("unexpected ascii item: %+v", ascii)
	}
	empty := parseWinBulkItem(0, []uint16{0, 'a'}, 0, 0, 0)
	if empty.Name != "" {
		t.Fatalf("expected empty NUL-terminated name, got %q", empty.Name)
	}
}

func TestWinBulkEntryConstructsProviderEntryLikeGenericPath(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	modNano := time.Date(2026, 12, 31, 12, 34, 56, 789000000, time.UTC).UnixNano()

	file, ok := winBulkEntry(dir, winBulkItem{
		Name:        ".Env.TXT",
		Attributes:  winAttrReadonly,
		Size:        123,
		ModTimeNano: modNano,
	})
	if !ok {
		t.Fatal("expected regular file to be accepted")
	}
	wantFile := provider.Entry{
		HostID:     provider.LocalHostID,
		Path:       joinEntryPath(dir, ".Env.TXT"),
		Name:       ".Env.TXT",
		Ext:        ".txt",
		IsDir:      false,
		Size:       123,
		Mode:       0o444,
		ModTime:    time.Unix(0, modNano),
		MimeType:   "text/plain",
		IsHidden:   true,
		CloudState: provider.CloudNone,
	}
	if !reflect.DeepEqual(file, wantFile) {
		t.Fatalf("file entry=%+v want %+v", file, wantFile)
	}

	sub, ok := winBulkEntry(dir, winBulkItem{
		Name:        "Folder",
		Attributes:  winAttrDirectory,
		Size:        4096,
		ModTimeNano: modNano,
	})
	if !ok {
		t.Fatal("expected directory to be accepted")
	}
	if sub.Path != joinEntryPath(dir, "Folder") || sub.Name != "Folder" || !sub.IsDir ||
		sub.Ext != "" || sub.MimeType != "inode/directory" || sub.Mode != 0o777 ||
		sub.Size != 4096 || !sub.ModTime.Equal(time.Unix(0, modNano)) || sub.IsHidden ||
		sub.Symlink != "" || sub.CloudStub != "" || sub.NativeTagsKnown || sub.AddedTime != (time.Time{}) {
		t.Fatalf("unexpected directory entry: %+v", sub)
	}

	roDir, ok := winBulkEntry(dir, winBulkItem{Name: "ReadOnlyDir", Attributes: winAttrDirectory | winAttrReadonly})
	if !ok || roDir.Mode != 0o555 {
		t.Fatalf("readonly dir mode=%o ok=%v", roDir.Mode, ok)
	}
}

func TestWinBulkEntryModeMatchesAttributeMapping(t *testing.T) {
	cases := []struct {
		attrs uint32
		isDir bool
		want  uint32
	}{
		{0, false, 0o666},
		{winAttrReadonly, false, 0o444},
		{winAttrDirectory, true, 0o777},
		{winAttrDirectory | winAttrReadonly, true, 0o555},
	}
	for _, tc := range cases {
		if got := winBulkMode(tc.attrs, tc.isDir); got != tc.want {
			t.Fatalf("winBulkMode(%#x,%v)=%o want %o", tc.attrs, tc.isDir, got, tc.want)
		}
	}
}

func TestWinBulkEntryFallsBackForSpecialEntries(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	if _, ok := winBulkEntry(dir, winBulkItem{Name: "link", Attributes: winAttrReparsePoint}); ok {
		t.Fatal("reparse point should fall back")
	}
	if _, ok := winBulkEntry(dir, winBulkItem{Name: "reparse-dir", Attributes: winAttrDirectory | winAttrReparsePoint}); ok {
		t.Fatal("reparse directory should fall back")
	}
	if _, ok := winBulkEntry(dir, winBulkItem{Name: ".DesignSpec.pdf.icloud"}); ok {
		t.Fatal("legacy icloud placeholder should fall back")
	}
	for _, name := range []string{"", ".", ".."} {
		if _, ok := winBulkEntry(dir, winBulkItem{Name: name}); ok {
			t.Fatalf("entry %q should be rejected", name)
		}
	}
}

func TestWinBulkEntryRespectsDatalessTestHook(t *testing.T) {
	dir := filepath.Clean(t.TempDir())
	path := joinEntryPath(dir, "Photo.png")
	restore := icloud.SetDatalessTestHook(func(p string) bool {
		return filepath.Clean(p) == filepath.Clean(path)
	})
	defer restore()
	entry, ok := winBulkEntry(dir, winBulkItem{Name: "Photo.png"})
	if !ok || entry.CloudState != provider.CloudOnly || entry.MimeType != "image/png" {
		t.Fatalf("unexpected dataless entry: %+v ok=%v", entry, ok)
	}
}
