package recent

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

func TestSectionForAgeBoundaries(t *testing.T) {
	cases := []struct {
		name string
		age  time.Duration
		want SectionKind
		ok   bool
	}{
		{"future skew", -30 * time.Second, SectionJustNow, true},
		{"zero", 0, SectionJustNow, true},
		{"4m59s", 4*time.Minute + 59*time.Second, SectionJustNow, true},
		{"exact 5m", 5 * time.Minute, SectionToday, true},
		{"23h59m", 23*time.Hour + 59*time.Minute, SectionToday, true},
		{"exact 24h", 24 * time.Hour, SectionThisWeek, true},
		{"exact 7d", 7 * 24 * time.Hour, SectionThisWeek, true},
		{"over 7d", 7*24*time.Hour + time.Nanosecond, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := SectionForAge(tc.age)
			if ok != tc.ok || (ok && got != tc.want) {
				t.Fatalf("SectionForAge(%v) = (%v, %v), want (%v, %v)", tc.age, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestGroupItemsSortsAndHidesEmptySections(t *testing.T) {
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	items := []Item{
		{Entry: provider.Entry{Path: "/a/older-week.txt", Name: "older-week.txt"}, EventTime: now.Add(-6 * 24 * time.Hour)},
		{Entry: provider.Entry{Path: "/a/expired.txt", Name: "expired.txt"}, EventTime: now.Add(-7*24*time.Hour - time.Second)},
		{Entry: provider.Entry{Path: "/a/just-1.txt", Name: "just-1.txt"}, EventTime: now.Add(-3 * time.Minute)},
		{Entry: provider.Entry{Path: "/a/just-2.txt", Name: "just-2.txt"}, EventTime: now.Add(-1 * time.Minute)},
		{Entry: provider.Entry{Path: "/a/newer-week.txt", Name: "newer-week.txt"}, EventTime: now.Add(-48 * time.Hour)},
	}

	sections := GroupItems(items, now)
	if len(sections) != 2 {
		t.Fatalf("expected 2 non-empty sections (JustNow & ThisWeek, hiding empty Today), got %d", len(sections))
	}
	if sections[0].Kind != SectionJustNow || len(sections[0].Items) != 2 {
		t.Fatalf("unexpected first section: %+v", sections[0])
	}
	if sections[0].Items[0].Entry.Name != "just-2.txt" || sections[0].Items[1].Entry.Name != "just-1.txt" {
		t.Fatalf("JustNow section not sorted newest-first: %+v", sections[0].Items)
	}
	if sections[1].Kind != SectionThisWeek || len(sections[1].Items) != 2 {
		t.Fatalf("unexpected second section: %+v", sections[1])
	}
	if sections[1].Items[0].Entry.Name != "newer-week.txt" || sections[1].Items[1].Entry.Name != "older-week.txt" {
		t.Fatalf("ThisWeek section not sorted newest-first: %+v", sections[1].Items)
	}
}

func TestFilterItems(t *testing.T) {
	items := []Item{
		{Entry: provider.Entry{Name: "Q4_Report.pdf", Path: "/Users/alice/Documents/finance/Q4_Report.pdf"}},
		{Entry: provider.Entry{Name: "notes.md", Path: "/Users/alice/Desktop/notes.md"}},
	}
	got := FilterItems(items, "finance report")
	if len(got) != 1 || got[0].Entry.Name != "Q4_Report.pdf" {
		t.Fatalf("unexpected filtered items: %+v", got)
	}
	if len(FilterItems(items, "   ")) != 2 {
		t.Fatalf("blank filter should return all items")
	}
}

func TestAllowedPathFiltering(t *testing.T) {
	ignore := make(map[string]struct{})
	for _, n := range config.DefaultIgnoreNames() {
		ignore[n] = struct{}{}
	}
	home := filepath.Clean("/Users/alice")
	icloudRoot := filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs")
	roots := []string{home, icloudRoot}

	if !AllowedPath(filepath.Join(home, "Documents", "design.fig"), roots, ignore, true) {
		t.Fatal("expected normal home file to be allowed")
	}
	if !AllowedPath(filepath.Join(icloudRoot, "Deck.key"), roots, ignore, true) {
		t.Fatal("expected explicit iCloud Drive file under ~/Library/Mobile Documents to be allowed")
	}
	if AllowedPath(filepath.Join(home, "Library", "Caches", "foo.db"), roots, ignore, true) {
		t.Fatal("expected ~/Library/Caches file to be rejected")
	}
	if AllowedPath(filepath.Join(home, "proj", "node_modules", "pkg", "index.js"), roots, ignore, true) {
		t.Fatal("expected node_modules file to be rejected")
	}
	if AllowedPath(filepath.Join(home, ".zshrc"), roots, ignore, true) {
		t.Fatal("expected hidden file to be rejected")
	}
	if AllowedPath(filepath.Join(home, "Applications", "Sonar.app", "Contents", "Info.plist"), roots, ignore, true) {
		t.Fatal("expected macOS .app bundle content to be rejected")
	}
	if AllowedPath("/etc/hosts", roots, ignore, true) {
		t.Fatal("expected path outside roots to be rejected")
	}
}

func TestParseXBEL(t *testing.T) {
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	xmlData := `<?xml version="1.0" encoding="UTF-8"?>
<xbel version="1.0">
  <bookmark href="file:///home/alice/Docs/Hello%20World.pdf" added="2026-12-07T10:00:00Z" modified="2026-12-08T10:00:00Z" visited="2026-12-08T14:58:00Z"/>
  <bookmark href="file:///home/alice/Docs/old.txt" added="2026-11-01T10:00:00Z" visited="2026-11-01T10:00:00Z"/>
  <bookmark href="https://example.com/ignored" visited="2026-12-08T14:59:00Z"/>
</xbel>`

	cands, err := ParseXBEL(strings.NewReader(xmlData), now.Add(-WeekWindow))
	if err != nil {
		t.Fatalf("ParseXBEL: %v", err)
	}
	if len(cands) != 1 {
		t.Fatalf("expected 1 valid recent file bookmark, got %d: %+v", len(cands), cands)
	}
	if cands[0].Path != filepath.Clean("/home/alice/Docs/Hello World.pdf") {
		t.Fatalf("unexpected decoded path: %q", cands[0].Path)
	}
	if !cands[0].Timestamp.Equal(time.Date(2026, 12, 8, 14, 58, 0, 0, time.UTC)) {
		t.Fatalf("unexpected timestamp: %v", cands[0].Timestamp)
	}
}

func TestParseLNKTargetUnicodeAndASCII(t *testing.T) {
	// Build a minimal valid MS-SHLLINK payload with Unicode LinkInfo.
	buildLNK := func(unicode bool, base, suffix string) []byte {
		buf := make([]byte, 76)
		binary.LittleEndian.PutUint32(buf[0:4], 0x4C)
		copy(buf[4:20], lnkCLSID[:])
		binary.LittleEndian.PutUint32(buf[20:24], lnkFlagHasLinkInfo)

		var info []byte
		if unicode {
			headerSize := uint32(0x24)
			baseUTF16 := encodeUTF16Null(base)
			suffixUTF16 := encodeUTF16Null(suffix)
			baseOff := headerSize
			suffixOff := baseOff + uint32(len(baseUTF16))
			total := suffixOff + uint32(len(suffixUTF16))
			info = make([]byte, total)
			binary.LittleEndian.PutUint32(info[0:4], total)
			binary.LittleEndian.PutUint32(info[4:8], headerSize)
			binary.LittleEndian.PutUint32(info[8:12], lnkInfoVolumeIDAndLocalBasePath)
			binary.LittleEndian.PutUint32(info[28:32], baseOff)
			binary.LittleEndian.PutUint32(info[32:36], suffixOff)
			copy(info[baseOff:], baseUTF16)
			copy(info[suffixOff:], suffixUTF16)
		} else {
			headerSize := uint32(0x1C)
			baseBytes := append([]byte(base), 0)
			suffixBytes := append([]byte(suffix), 0)
			baseOff := headerSize
			suffixOff := baseOff + uint32(len(baseBytes))
			total := suffixOff + uint32(len(suffixBytes))
			info = make([]byte, total)
			binary.LittleEndian.PutUint32(info[0:4], total)
			binary.LittleEndian.PutUint32(info[4:8], headerSize)
			binary.LittleEndian.PutUint32(info[8:12], lnkInfoVolumeIDAndLocalBasePath)
			binary.LittleEndian.PutUint32(info[16:20], baseOff)
			binary.LittleEndian.PutUint32(info[24:28], suffixOff)
			copy(info[baseOff:], baseBytes)
			copy(info[suffixOff:], suffixBytes)
		}
		return append(buf, info...)
	}

	gotUni := ParseLNKTarget(buildLNK(true, `C:\Users\Alice\文档`, `报告.pdf`))
	if gotUni != `C:\Users\Alice\文档\报告.pdf` {
		t.Fatalf("unicode LNK parse = %q", gotUni)
	}
	gotASCII := ParseLNKTarget(buildLNK(false, `C:\Users\Alice\Downloads\`, `spec.docx`))
	if gotASCII != `C:\Users\Alice\Downloads\spec.docx` {
		t.Fatalf("ascii LNK parse = %q", gotASCII)
	}
	if ParseLNKTarget([]byte("invalid")) != "" {
		t.Fatal("expected empty string for invalid LNK payload")
	}
}

func encodeUTF16Null(s string) []byte {
	u := utf16.Encode([]rune(s))
	u = append(u, 0)
	out := make([]byte, len(u)*2)
	for i, code := range u {
		binary.LittleEndian.PutUint16(out[i*2:i*2+2], code)
	}
	return out
}

func TestServiceCollectMergesOpensFiltersAndCapsLimit(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)

	f1 := filepath.Join(dir, "report.md")
	f2 := filepath.Join(dir, "budget.xlsx")
	fHidden := filepath.Join(dir, ".secret")
	fIgnoredDir := filepath.Join(dir, "node_modules")
	fIgnored := filepath.Join(fIgnoredDir, "dep.js")
	subDir := filepath.Join(dir, "folder")

	for _, d := range []string{fIgnoredDir, subDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{f1, f2, fHidden, fIgnored} {
		if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// Sonar recorded f1 1 minute ago (newer than platform's 2h ago) and a missing file.
	_ = st.RecordFileOpen(context.Background(), string(provider.LocalHostID), f1, now.Add(-1*time.Minute))
	_ = st.RecordFileOpen(context.Background(), string(provider.LocalHostID), filepath.Join(dir, "deleted.txt"), now.Add(-30*time.Second))

	svc := New(Options{
		Store:   st,
		RootsFn: func() []string { return []string{dir} },
		NowFn:   func() time.Time { return now },
	})
	svc.platformCollect = func(_ context.Context, _ TabKind, _ []string, _ time.Time, _ map[string]struct{}, _ int) ([]candidate, error) {
		return []candidate{
			{Path: f1, Timestamp: now.Add(-2 * time.Hour)},    // older than Sonar record
			{Path: f2, Timestamp: now.Add(-30 * time.Minute)}, // Today
			{Path: fHidden, Timestamp: now.Add(-10 * time.Second)},
			{Path: fIgnored, Timestamp: now.Add(-10 * time.Second)},
			{Path: subDir, Timestamp: now.Add(-10 * time.Second)}, // directory must be excluded
		}, nil
	}

	items, err := svc.Collect(context.Background(), TabOpened, 10)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 merged valid files, got %d: %+v", len(items), items)
	}
	if items[0].Entry.Path != f1 || !items[0].EventTime.Equal(now.Add(-1*time.Minute)) {
		t.Fatalf("expected f1 with newer Sonar timestamp first, got %+v", items[0])
	}
	if items[1].Entry.Path != f2 || !items[1].EventTime.Equal(now.Add(-30*time.Minute)) {
		t.Fatalf("expected f2 second, got %+v", items[1])
	}

	// Verify limit is respected.
	limited, err := svc.Collect(context.Background(), TabOpened, 1)
	if err != nil {
		t.Fatalf("Collect limit=1: %v", err)
	}
	if len(limited) != 1 || limited[0].Entry.Path != f1 {
		t.Fatalf("expected only f1 with limit=1, got %+v", limited)
	}
}

func TestServiceCollectCachesAddedAndModified(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	file := filepath.Join(dir, "recent.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	modTime := now.Add(-time.Minute)
	if err := os.Chtimes(file, modTime, modTime); err != nil {
		t.Fatal(err)
	}

	calls := map[TabKind]int{}
	svc := New(Options{
		RootsFn: func() []string { return []string{dir} },
		NowFn:   func() time.Time { return now },
	})
	svc.platformCollect = func(_ context.Context, kind TabKind, _ []string, _ time.Time, _ map[string]struct{}, _ int) ([]candidate, error) {
		calls[kind]++
		return []candidate{{Path: file, Timestamp: now.Add(-time.Minute)}}, nil
	}

	ctx := context.Background()
	items, err := svc.Collect(ctx, TabModified, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("first Collect(Modified) = %d items, err=%v", len(items), err)
	}
	if calls[TabModified] != 1 {
		t.Fatalf("expected 1 platform collect, got %d", calls[TabModified])
	}

	// Second call within TTL reuses the cached result.
	items, err = svc.Collect(ctx, TabModified, 10)
	if err != nil || len(items) != 1 || calls[TabModified] != 1 {
		t.Fatalf("cached Collect(Modified) = %d items, calls=%d, err=%v", len(items), calls[TabModified], err)
	}

	// A smaller limit is served from the same cache entry.
	items, err = svc.Collect(ctx, TabModified, 1)
	if err != nil || len(items) != 1 || calls[TabModified] != 1 {
		t.Fatalf("limited cached Collect(Modified) = %d items, calls=%d, err=%v", len(items), calls[TabModified], err)
	}

	// A larger limit than cached requires a fresh platform scan.
	if _, err = svc.Collect(ctx, TabModified, 20); err != nil {
		t.Fatal(err)
	}
	if calls[TabModified] != 2 {
		t.Fatalf("expected larger limit to recollect, calls=%d", calls[TabModified])
	}

	// Added and Modified use separate cache entries.
	if _, err = svc.Collect(ctx, TabAdded, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabAdded] != 1 {
		t.Fatalf("expected separate Added collect, calls=%d", calls[TabAdded])
	}
	if _, err = svc.Collect(ctx, TabAdded, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabAdded] != 1 {
		t.Fatalf("expected cached Added collect, calls=%d", calls[TabAdded])
	}

	// Expiry forces a new scan.
	now = now.Add(recentCacheTTL + time.Second)
	if _, err = svc.Collect(ctx, TabModified, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabModified] != 3 {
		t.Fatalf("expected expiry to recollect, calls=%d", calls[TabModified])
	}

	// Explicit refresh bypasses and replaces the cache.
	if _, err = svc.CollectFresh(ctx, TabModified, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabModified] != 4 {
		t.Fatalf("expected CollectFresh to recollect, calls=%d", calls[TabModified])
	}
	if _, err = svc.Collect(ctx, TabModified, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabModified] != 4 {
		t.Fatalf("expected CollectFresh result to be cached, calls=%d", calls[TabModified])
	}

	// Recently Opened is never cached so newly recorded opens show immediately.
	if _, err = svc.Collect(ctx, TabOpened, 10); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Collect(ctx, TabOpened, 10); err != nil {
		t.Fatal(err)
	}
	if calls[TabOpened] != 2 {
		t.Fatalf("expected Opened to bypass cache, calls=%d", calls[TabOpened])
	}
}

func TestCollectDirectRootCandidatesFiltersIgnoredAndHidden(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	rootFile := filepath.Join(dir, "root.txt")
	oldFile := filepath.Join(dir, "old.txt")
	ignoredFile := filepath.Join(dir, "node_modules")
	hiddenFile := filepath.Join(dir, ".hidden")
	subDir := filepath.Join(dir, "docs")
	for _, path := range []string{rootFile, oldFile, ignoredFile, hiddenFile} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-10 * 24 * time.Hour)
	if err := os.Chtimes(oldFile, old, old); err != nil {
		t.Fatal(err)
	}
	ignore := map[string]struct{}{"node_modules": {}}
	cands := collectDirectRootCandidates(TabModified, []string{dir}, now.Add(-WeekWindow), ignore, false)
	if len(cands) != 1 || cands[0].Path != rootFile {
		t.Fatalf("expected only rootFile, got %+v", cands)
	}
}

func TestWalkRecentFilesRespectsSinceAndIgnore(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	recentFile := filepath.Join(dir, "recent.txt")
	oldFile := filepath.Join(dir, "old.txt")
	ignoredDir := filepath.Join(dir, "node_modules")
	ignoredFile := filepath.Join(ignoredDir, "pkg.js")
	hiddenFile := filepath.Join(dir, ".hidden")

	_ = os.MkdirAll(ignoredDir, 0o755)
	for _, f := range []string{recentFile, oldFile, ignoredFile, hiddenFile} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tenDaysAgo := now.Add(-10 * 24 * time.Hour)
	if err := os.Chtimes(oldFile, tenDaysAgo, tenDaysAgo); err != nil {
		t.Fatal(err)
	}

	ignore := map[string]struct{}{"node_modules": {}}
	cands, err := walkRecentFiles(context.Background(), TabModified, []string{dir}, now.Add(-WeekWindow), ignore, 50)
	if err != nil {
		t.Fatalf("walkRecentFiles: %v", err)
	}
	if len(cands) != 1 || cands[0].Path != recentFile {
		t.Fatalf("expected only recentFile, got %+v", cands)
	}
}
