package icloud

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/i18n"
)

// buildTestBplist constructs a minimal valid Apple bplist00 dictionary with string/int values.
func buildTestBplist(t *testing.T, name string, size int64) []byte {
	t.Helper()
	var objects [][]byte

	encodeString := func(s string) []byte {
		ascii := true
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				ascii = false
				break
			}
		}
		var b bytes.Buffer
		if ascii {
			if len(s) < 15 {
				b.WriteByte(0x50 | byte(len(s)))
			} else {
				b.WriteByte(0x5F)
				b.WriteByte(0x11)
				_ = binary.Write(&b, binary.BigEndian, uint16(len(s)))
			}
			b.WriteString(s)
			return b.Bytes()
		}
		u16 := utf16.Encode([]rune(s))
		if len(u16) < 15 {
			b.WriteByte(0x60 | byte(len(u16)))
		} else {
			b.WriteByte(0x6F)
			b.WriteByte(0x11)
			_ = binary.Write(&b, binary.BigEndian, uint16(len(u16)))
		}
		for _, v := range u16 {
			_ = binary.Write(&b, binary.BigEndian, v)
		}
		return b.Bytes()
	}

	encodeInt := func(n int64) []byte {
		var b bytes.Buffer
		switch {
		case n >= 0 && n <= 0xFF:
			b.WriteByte(0x10)
			b.WriteByte(byte(n))
		case n >= 0 && n <= 0xFFFF:
			b.WriteByte(0x11)
			_ = binary.Write(&b, binary.BigEndian, uint16(n))
		case n >= 0 && n <= 0xFFFFFFFF:
			b.WriteByte(0x12)
			_ = binary.Write(&b, binary.BigEndian, uint32(n))
		default:
			b.WriteByte(0x13)
			_ = binary.Write(&b, binary.BigEndian, uint64(n))
		}
		return b.Bytes()
	}

	// Object 0: dict with 2 entries: keys [1, 2], vals [3, 4]
	dictObj := []byte{0xD2, 1, 2, 3, 4}
	objects = append(objects,
		dictObj,
		encodeString("NSURLNameKey"),
		encodeString("NSURLFileSizeKey"),
		encodeString(name),
		encodeInt(size),
	)

	var out bytes.Buffer
	out.WriteString("bplist00")
	offsets := make([]uint16, len(objects))
	for i, obj := range objects {
		offsets[i] = uint16(out.Len())
		out.Write(obj)
	}
	offsetTableStart := uint64(out.Len())
	for _, off := range offsets {
		_ = binary.Write(&out, binary.BigEndian, off)
	}

	var trailer [32]byte
	trailer[6] = 2 // offsetIntSize = 2
	trailer[7] = 1 // objectRefSize = 1
	binary.BigEndian.PutUint64(trailer[8:16], uint64(len(objects)))
	binary.BigEndian.PutUint64(trailer[16:24], 0)
	binary.BigEndian.PutUint64(trailer[24:32], offsetTableStart)
	out.Write(trailer[:])
	return out.Bytes()
}

func TestParsePlaceholderPlistBinaryAndXML(t *testing.T) {
	// Binary plist with ASCII filename and large file size
	bin := buildTestBplist(t, "Quarterly Report 2026.pdf", 4_294_967_299)
	name, size, ok := ParsePlaceholderPlist(bin)
	if !ok {
		t.Fatal("expected binary plist to parse")
	}
	if name != "Quarterly Report 2026.pdf" || size != 4_294_967_299 {
		t.Fatalf("got (%q, %d), want (%q, %d)", name, size, "Quarterly Report 2026.pdf", int64(4_294_967_299))
	}

	// Binary plist with Unicode UTF-16BE filename
	binZH := buildTestBplist(t, "季度报告.pages", 128000)
	nameZH, sizeZH, ok := ParsePlaceholderPlist(binZH)
	if !ok || nameZH != "季度报告.pages" || sizeZH != 128000 {
		t.Fatalf("UTF-16BE parse got (%q, %d, %v)", nameZH, sizeZH, ok)
	}

	// XML plist
	xmlData := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>NSURLNameKey</key><string>Budget.xlsx</string>
  <key>NSURLFileSizeKey</key><integer>98765</integer>
</dict></plist>`)
	nameXML, sizeXML, ok := ParsePlaceholderPlist(xmlData)
	if !ok || nameXML != "Budget.xlsx" || sizeXML != 98765 {
		t.Fatalf("XML parse got (%q, %d, %v)", nameXML, sizeXML, ok)
	}

	// Fallback from filename when file contains garbage
	dir := t.TempDir()
	stub := filepath.Join(dir, ".Fallback Note.md.icloud")
	if err := os.WriteFile(stub, []byte("not-a-plist"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, ok := ParsePlaceholderPath(stub)
	if !ok {
		t.Fatal("expected placeholder recognition")
	}
	if info.LogicalName != "Fallback Note.md" || info.ParsedPlist {
		t.Fatalf("unexpected fallback info: %+v", info)
	}
	if got := LogicalPathForStub(stub, info.LogicalName); got != filepath.Join(dir, "Fallback Note.md") {
		t.Fatalf("unexpected logical path: %s", got)
	}
}

func TestDetectAndAppContainersAndNavigation(t *testing.T) {
	home := t.TempDir()
	driveRoot := DriveRoot(home)
	md := MobileDocsDir(home)

	// Missing directory => hidden even on darwin
	if st := Detect(home, "darwin"); st.Available {
		t.Fatalf("expected unavailable when CloudDocs does not exist: %+v", st)
	}

	// Create CloudDocs and App containers
	if err := os.MkdirAll(filepath.Join(driveRoot, "Reports", "Q1"), 0o755); err != nil {
		t.Fatal(err)
	}
	pagesDocs := filepath.Join(md, "com~apple~Pages", "Documents")
	obsidianDocs := filepath.Join(md, "iCloud~md~obsidian", "Documents")
	previewDocs := filepath.Join(md, "com~apple~Preview", "Documents")
	emptyContainer := filepath.Join(md, "com~example~NoDocs")
	for _, d := range []string{pagesDocs, obsidianDocs, previewDocs, emptyContainer} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// Non-darwin stays hidden
	if st := Detect(home, "linux"); st.Available {
		t.Fatalf("expected unavailable on linux: %+v", st)
	}
	if st := Detect(home, "windows"); st.Available {
		t.Fatalf("expected unavailable on windows: %+v", st)
	}

	// Darwin detects iCloud Drive
	st := Detect(home, "darwin")
	if !st.Available || st.PermissionDenied || st.RootDir != driveRoot || st.MobileDocsDir != md {
		t.Fatalf("unexpected darwin status: %+v", st)
	}

	// Discover App containers (excludes CloudDocs and containers without Documents)
	appsEN := DiscoverAppContainers(md, i18n.LangEN)
	if len(appsEN) != 3 {
		t.Fatalf("expected 3 app containers, got %d: %+v", len(appsEN), appsEN)
	}
	if got := ResolveAppContainerName("com~apple~Preview", i18n.LangZH); got != "预览" {
		t.Fatalf("expected localized Preview name '预览', got %q", got)
	}
	if got := ResolveAppContainerName("F3LWYJ7GM7~com~apple~Pages", i18n.LangEN); got != "Pages" {
		t.Fatalf("expected team-ID stripped Pages name, got %q", got)
	}
	if got := ResolveAppContainerName("iCloud~com~acme~customnotes", i18n.LangEN); got != "Customnotes" {
		t.Fatalf("unexpected fallback container name: %q", got)
	}

	// Breadcrumbs
	crumbs, ok := Breadcrumbs(md, filepath.Join(driveRoot, "Reports", "Q1"), "iCloud 云盘", i18n.LangZH)
	if !ok || len(crumbs) != 3 || crumbs[0].Label != "iCloud 云盘" || crumbs[1].Label != "Reports" || crumbs[2].Label != "Q1" {
		t.Fatalf("unexpected drive breadcrumbs: %+v (ok=%v)", crumbs, ok)
	}
	appSub := filepath.Join(pagesDocs, "Drafts")
	appCrumbs, ok := Breadcrumbs(md, appSub, "iCloud Drive", i18n.LangEN)
	if !ok || len(appCrumbs) != 3 || appCrumbs[0].Path != driveRoot || appCrumbs[1].Label != "Pages" || appCrumbs[1].Path != pagesDocs || appCrumbs[2].Label != "Drafts" {
		t.Fatalf("unexpected app container breadcrumbs: %+v (ok=%v)", appCrumbs, ok)
	}

	// ParentDir boundaries
	if parent, ok := ParentDir(md, driveRoot); !ok || parent != driveRoot {
		t.Fatalf("expected driveRoot parent to stop at driveRoot, got %q (ok=%v)", parent, ok)
	}
	if parent, ok := ParentDir(md, pagesDocs); !ok || parent != driveRoot {
		t.Fatalf("expected app container root parent to jump to driveRoot, got %q (ok=%v)", parent, ok)
	}
	if parent, ok := ParentDir(md, appSub); !ok || parent != pagesDocs {
		t.Fatalf("expected app subdir parent to be pagesDocs, got %q (ok=%v)", parent, ok)
	}

	// Synced Desktop/Documents detection via symlink
	cloudDesktop := filepath.Join(driveRoot, "Desktop")
	if err := os.MkdirAll(cloudDesktop, 0o755); err != nil {
		t.Fatal(err)
	}
	homeDesktop := filepath.Join(home, "Desktop")
	if err := os.Symlink(cloudDesktop, homeDesktop); err != nil {
		t.Fatal(err)
	}
	if !IsSyncedDesktopOrDocumentsPath(home, md, filepath.Join(homeDesktop, "note.txt")) {
		t.Fatal("expected symlinked ~/Desktop to be detected as synced with iCloud Drive")
	}
	if !IsICloudPath(home, md, filepath.Join(homeDesktop, "note.txt")) {
		t.Fatal("expected file in synced ~/Desktop to be recognized as iCloud path")
	}

	// Dataless test hook
	restore := SetDatalessTestHook(func(path string) bool {
		return filepath.Base(path) == "cloud-only.pdf"
	})
	defer restore()
	if !IsCloudOnlyPath(filepath.Join(driveRoot, "cloud-only.pdf")) {
		t.Fatal("expected dataless test hook to mark file as cloud-only")
	}
	if IsCloudOnlyPath(filepath.Join(driveRoot, "local.pdf")) {
		t.Fatal("expected normal file not to be cloud-only")
	}

	// Pure lexical Mobile Documents prefix check (never touches disk)
	if !IsUnderMobileDocs(md, md) || !IsUnderMobileDocs(md, driveRoot) || !IsUnderMobileDocs(md, appSub) {
		t.Fatal("expected Mobile Documents root and descendants to match IsUnderMobileDocs")
	}
	if IsUnderMobileDocs(md, md+" Extra") || IsUnderMobileDocs(md, home) {
		t.Fatal("expected sibling prefix and home dir not to match IsUnderMobileDocs")
	}
}
