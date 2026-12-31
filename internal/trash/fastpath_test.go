package trash

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

type fastPathFixture struct {
	vol    string
	sid    string
	sidDir string
	now    time.Time
	deps   fastPathDeps
}

func newFastPathFixture(t *testing.T) *fastPathFixture {
	t.Helper()
	vol := t.TempDir()
	sid := "S-1-5-21-1000"
	sidDir := filepath.Join(vol, "$Recycle.Bin", sid)
	if err := os.MkdirAll(sidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 8, 9, 10, 123456700, time.UTC)
	deps := fastPathDeps{
		volumeRoot:     func(string) (string, bool) { return vol, true },
		isNTFS:         func(string) bool { return true },
		noRecycleFiles: func() bool { return false },
		userSID:        func() string { return sid },
		moveFile:       os.Rename,
		writeInfo: func(p string, data []byte) error {
			return os.WriteFile(p, data, 0o600)
		},
		randID: func() string { return "ABC123" },
		exists: func(p string) bool {
			_, err := os.Lstat(p)
			return err == nil
		},
		now: func() time.Time { return now },
	}
	return &fastPathFixture{vol: vol, sid: sid, sidDir: sidDir, now: now, deps: deps}
}

func makeSourceDir(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "子目录"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "子目录", "报告 1.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestFormatRecycleBinIRoundTripV2(t *testing.T) {
	origin := `C:\用户\文档\报告 2026`
	deleted := time.Date(2026, 12, 31, 8, 9, 10, 123456700, time.UTC)
	size := int64(9876543210)
	raw := FormatRecycleBinI(origin, size, deleted)

	if got := binary.LittleEndian.Uint64(raw[0:8]); got != 2 {
		t.Fatalf("version = %d, want 2", got)
	}
	units := utf16.Encode([]rune(origin))
	if got := binary.LittleEndian.Uint32(raw[24:28]); got != uint32(len(units)) {
		t.Fatalf("path length = %d, want %d", got, len(units))
	}
	if raw[len(raw)-2] != 0 || raw[len(raw)-1] != 0 {
		t.Fatalf("expected NUL terminator at end of $I payload")
	}
	parsed, err := ParseRecycleBinI(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Version != 2 || parsed.Size != size || parsed.OriginalPath != origin || !parsed.DeletedAt.Equal(deleted) {
		t.Fatalf("roundtrip mismatch: %+v", parsed)
	}
}

func TestTrashItemFastPathFolderAndFile(t *testing.T) {
	ctx := context.Background()
	f := newFastPathFixture(t)
	src := makeSourceDir(t, f.vol, "项目 文件夹")

	dst, err := trashItemFastPath(src, f.deps)
	if err != nil {
		t.Fatalf("folder fast path failed: %v", err)
	}
	wantDst := filepath.Join(f.sidDir, "$RABC123")
	if dst != wantDst {
		t.Fatalf("dst = %q, want %q", dst, wantDst)
	}
	if _, err := os.Lstat(src); !os.IsNotExist(err) {
		t.Fatalf("source folder should be moved away, err=%v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "子目录", "报告 1.txt")); err != nil || string(data) != "hello" {
		t.Fatalf("moved folder content missing: %v %q", err, string(data))
	}
	infoPath := filepath.Join(f.sidDir, "$IABC123")
	raw, err := os.ReadFile(infoPath)
	if err != nil {
		t.Fatalf("read $I: %v", err)
	}
	parsed, err := ParseRecycleBinI(raw)
	if err != nil {
		t.Fatalf("parse $I: %v", err)
	}
	if parsed.Version != 2 || parsed.OriginalPath != src || parsed.Size != 0 || !parsed.DeletedAt.Equal(f.now) {
		t.Fatalf("unexpected $I metadata: %+v", parsed)
	}
	if RecycleBinDataPath(infoPath) != dst {
		t.Fatalf("RecycleBinDataPath(%q) = %q, want %q", infoPath, RecycleBinDataPath(infoPath), dst)
	}

	// Listing through the Windows backend must expose the fast-pathed folder
	// as a restorable item keyed by the returned $R path.
	store := newMemRecordStore()
	svc := NewService(&WindowsBackend{Volumes: []string{f.vol}, SID: f.sid}, store)
	svc.RecordTrashed(ctx, src, dst)
	items, err := svc.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("list err=%v items=%+v", err, items)
	}
	if items[0].TrashPath != dst || items[0].OriginalPath != src || !items[0].IsDir || !items[0].Restorable {
		t.Fatalf("unexpected listed item: %+v", items[0])
	}
	recs, _ := store.ListTrashRecords(ctx)
	if len(recs) != 1 || recs[0].TrashPath != dst || recs[0].OriginalPath != src || !recs[0].IsDir {
		t.Fatalf("unexpected persisted record: %+v", recs)
	}

	// Regular files keep their byte size in $I.
	fileDeps := f.deps
	fileDeps.randID = func() string { return "FILE01" }
	fileSrc := filepath.Join(f.vol, "报告 1.txt")
	if err := os.WriteFile(fileSrc, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileDst, err := trashItemFastPath(fileSrc, fileDeps)
	if err != nil {
		t.Fatalf("file fast path failed: %v", err)
	}
	if fileDst != filepath.Join(f.sidDir, "$RFILE01") {
		t.Fatalf("file dst = %q", fileDst)
	}
	fileRaw, err := os.ReadFile(filepath.Join(f.sidDir, "$IFILE01"))
	if err != nil {
		t.Fatal(err)
	}
	fileParsed, err := ParseRecycleBinI(fileRaw)
	if err != nil {
		t.Fatal(err)
	}
	if fileParsed.OriginalPath != fileSrc || fileParsed.Size != 5 {
		t.Fatalf("unexpected file $I metadata: %+v", fileParsed)
	}
}

func TestTrashItemFastPathCollisionRetry(t *testing.T) {
	f := newFastPathFixture(t)
	if err := os.WriteFile(filepath.Join(f.sidDir, "$RAAAAAA"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.sidDir, "$IBBBBBB"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	ids := []string{"AAAAAA", "BBBBBB", "CCCCCC"}
	calls := 0
	f.deps.randID = func() string {
		id := ids[calls]
		calls++
		return id
	}
	src := makeSourceDir(t, f.vol, "retry")
	dst, err := trashItemFastPath(src, f.deps)
	if err != nil {
		t.Fatalf("fast path should retry colliding names: %v", err)
	}
	if calls != 3 {
		t.Fatalf("randID calls = %d, want 3", calls)
	}
	if dst != filepath.Join(f.sidDir, "$RCCCCCC") {
		t.Fatalf("dst = %q", dst)
	}
	if _, err := os.Stat(filepath.Join(f.sidDir, "$ICCCCCC")); err != nil {
		t.Fatalf("expected $ICCCCCC: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(f.sidDir, "$RAAAAAA")); string(data) != "existing" {
		t.Fatalf("colliding $R was overwritten: %q", string(data))
	}
}

func TestTrashItemFastPathExhaustsNames(t *testing.T) {
	f := newFastPathFixture(t)
	if err := os.WriteFile(filepath.Join(f.sidDir, "$RZZZZZZ"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	calls := 0
	f.deps.randID = func() string {
		calls++
		return "ZZZZZZ"
	}
	src := makeSourceDir(t, f.vol, "exhausted")
	if _, err := trashItemFastPath(src, f.deps); err == nil {
		t.Fatal("expected allocation failure when every id collides")
	}
	if calls != fastPathNameAttempts {
		t.Fatalf("randID calls = %d, want %d", calls, fastPathNameAttempts)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("source should remain after failed fast path: %v", err)
	}
}

func TestTrashItemFastPathFallbackConditions(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, f *fastPathFixture, src string) string
	}{
		{
			name: "non-NTFS volume",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.isNTFS = func(string) bool { return false }
				return src
			},
		},
		{
			name: "UNC path",
			setup: func(_ *testing.T, f *fastPathFixture, _ string) string {
				return `\\server\share\folder`
			},
		},
		{
			name: "unsupported volume root",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.volumeRoot = func(string) (string, bool) { return "", false }
				return src
			},
		},
		{
			name: "NoRecycleFiles policy",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.noRecycleFiles = func() bool { return true }
				return src
			},
		},
		{
			name: "missing per-user recycle bin directory",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.userSID = func() string { return "S-1-5-21-9999" }
				return src
			},
		},
		{
			name: "invalid SID",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.userSID = func() string { return "" }
				return src
			},
		},
		{
			name: "source missing",
			setup: func(_ *testing.T, f *fastPathFixture, _ string) string {
				return filepath.Join(f.vol, "missing")
			},
		},
		{
			name: "write $I fails",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.writeInfo = func(p string, data []byte) error {
					_ = os.WriteFile(p, data, 0o600)
					return errors.New("disk full")
				}
				return src
			},
		},
		{
			name: "move fails",
			setup: func(_ *testing.T, f *fastPathFixture, src string) string {
				f.deps.moveFile = func(string, string) error { return errors.New("cross-device or sharing violation") }
				return src
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFastPathFixture(t)
			src := makeSourceDir(t, f.vol, "source")
			path := tc.setup(t, f, src)
			if _, err := trashItemFastPath(path, f.deps); err == nil {
				t.Fatal("expected fast path to decline and allow fallback")
			}
			if path == src {
				if _, err := os.Stat(src); err != nil {
					t.Fatalf("source must remain intact after fallback condition: %v", err)
				}
			}
			entries, err := os.ReadDir(f.sidDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "$I") || strings.HasPrefix(e.Name(), "$R") {
					t.Fatalf("leftover recycle entry %q after failed fast path", e.Name())
				}
			}
		})
	}
}

func TestRandomRecycleIDFormat(t *testing.T) {
	for i := 0; i < 200; i++ {
		id := randomRecycleID()
		if len(id) != recycleIDLength || !validRecycleID(id) {
			t.Fatalf("invalid generated id %q", id)
		}
	}
	for _, bad := range []string{"", "ABC", "ABC12", "ABC12!", "ABC12 ", "abcdefg", "ABC1234"} {
		if validRecycleID(bad) {
			t.Fatalf("validRecycleID(%q) = true, want false", bad)
		}
	}
}
