package trash

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
)

type memRecordStore struct {
	mu      sync.Mutex
	records map[string]Record
}

func newMemRecordStore() *memRecordStore {
	return &memRecordStore{records: map[string]Record{}}
}

func (m *memRecordStore) UpsertTrashRecord(_ context.Context, rec Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[rec.TrashPath] = rec
	return nil
}

func (m *memRecordStore) ListTrashRecords(context.Context) ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Record, 0, len(m.records))
	for _, rec := range m.records {
		out = append(out, rec)
	}
	return out, nil
}

func (m *memRecordStore) DeleteTrashRecords(_ context.Context, paths []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range paths {
		delete(m.records, p)
	}
	return nil
}

func (m *memRecordStore) ClearTrashRecords(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = map[string]Record{}
	return nil
}

func encodeUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	buf := make([]byte, (len(units)+1)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[i*2:], u)
	}
	return buf
}

func encodeRecycleI(version uint64, original string, size int64, deletedAt time.Time) []byte {
	const diff = 11644473600
	ft := uint64(deletedAt.Unix()+diff)*10_000_000 + uint64(deletedAt.Nanosecond()/100)
	path := encodeUTF16LE(original)
	off := 24
	if version >= 2 {
		off = 28
	}
	buf := make([]byte, off+len(path))
	binary.LittleEndian.PutUint64(buf[0:8], version)
	binary.LittleEndian.PutUint64(buf[8:16], uint64(size))
	binary.LittleEndian.PutUint64(buf[16:24], ft)
	if version >= 2 {
		binary.LittleEndian.PutUint32(buf[24:28], uint32(len(path)/2))
	}
	copy(buf[off:], path)
	return buf
}

func TestParseRecycleBinIVersionsUnicodeAndLongPath(t *testing.T) {
	deleted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	origin := "C:\\用户\\文档\\报告 2026.txt"
	for _, version := range []uint64{1, 2} {
		raw := encodeRecycleI(version, origin, 12345, deleted)
		got, err := ParseRecycleBinI(raw)
		if err != nil {
			t.Fatalf("v%d parse: %v", version, err)
		}
		if got.OriginalPath != origin {
			t.Fatalf("v%d original = %q, want %q", version, got.OriginalPath, origin)
		}
		if got.Size != 12345 {
			t.Fatalf("v%d size = %d, want 12345", version, got.Size)
		}
		if !got.DeletedAt.Equal(deleted) {
			t.Fatalf("v%d deletedAt = %v, want %v", version, got.DeletedAt, deleted)
		}
	}

	// \?\ prefix normalization.
	raw := encodeRecycleI(2, "\\\\?\\C:\\Temp\\file.txt", 1, deleted)
	got, err := ParseRecycleBinI(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.OriginalPath != "C:\\Temp\\file.txt" {
		t.Fatalf("prefix normalization = %q", got.OriginalPath)
	}
	rawUNC := encodeRecycleI(2, "\\\\?\\UNC\\server\\share\\a.txt", 1, deleted)
	gotUNC, err := ParseRecycleBinI(rawUNC)
	if err != nil {
		t.Fatal(err)
	}
	if gotUNC.OriginalPath != "\\\\server\\share\\a.txt" {
		t.Fatalf("UNC normalization = %q", gotUNC.OriginalPath)
	}
	if _, err := ParseRecycleBinI([]byte("short")); err == nil {
		t.Fatal("expected error for short $I data")
	}
	if _, err := ParseRecycleBinI(make([]byte, 24)); err == nil {
		t.Fatal("expected error for empty original path")
	}
}

func TestWindowsBackendListRestoreAndEmpty(t *testing.T) {
	ctx := context.Background()
	vol := t.TempDir()
	sid := "S-1-5-21-1000"
	sidDir := filepath.Join(vol, "$Recycle.Bin", sid)
	if err := os.MkdirAll(sidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	originDir := filepath.Join(t.TempDir(), "语文", "目录")
	originFile := filepath.Join(originDir, "报告 1.txt")
	deleted := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

	// One regular file, one directory, one missing-data entry.
	if err := os.WriteFile(filepath.Join(sidDir, "$RAAA"), []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$IAAA"), encodeRecycleI(2, originFile, 11, deleted), 0o644); err != nil {
		t.Fatal(err)
	}
	dirOrigin := filepath.Join(t.TempDir(), "folder")
	dirData := filepath.Join(sidDir, "$RBBB")
	if err := os.MkdirAll(filepath.Join(dirData, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirData, "sub", "inner.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$IBBB"), encodeRecycleI(1, dirOrigin, 0, deleted.Add(-time.Hour)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$IMISS"), encodeRecycleI(2, filepath.Join(t.TempDir(), "missing.txt"), 5, deleted.Add(-2*time.Hour)), 0o644); err != nil {
		t.Fatal(err)
	}
	// Other SID must be ignored when SID is configured.
	if err := os.MkdirAll(filepath.Join(vol, "$Recycle.Bin", "OTHER"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vol, "$Recycle.Bin", "OTHER", "$IOTHER"), encodeRecycleI(2, filepath.Join(t.TempDir(), "other.txt"), 1, deleted), 0o644); err != nil {
		t.Fatal(err)
	}

	store := newMemRecordStore()
	svc := NewService(&WindowsBackend{Volumes: []string{vol}, SID: sid}, store)
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 recycle items (missing data included), got %d: %+v", len(items), items)
	}
	// Newest first.
	if items[0].Name != "报告 1.txt" || items[0].OriginalPath != originFile || !items[0].Restorable || items[0].Size != 11 || !items[0].DeletedAt.Equal(deleted) {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[0].IsDir {
		t.Fatalf("file item should not be directory")
	}
	// Find directory item.
	var dirItem, missingItem Item
	for _, it := range items {
		if it.Name == "folder" {
			dirItem = it
		}
		if it.Name == "missing.txt" {
			missingItem = it
		}
	}
	if dirItem.Name != "folder" || !dirItem.IsDir || dirItem.OriginalPath != dirOrigin {
		t.Fatalf("unexpected dir item: %+v", dirItem)
	}
	if missingItem.Restorable || missingItem.Reason != ReasonMissingData {
		t.Fatalf("missing data item should not be restorable: %+v", missingItem)
	}

	// Conflict: original file now exists -> restored copy uses unique name, never overwrites.
	if err := os.MkdirAll(filepath.Dir(originFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(originFile, []byte("new content"), 0o644); err != nil {
		t.Fatal(err)
	}
	results := svc.RestoreItems(ctx, []Item{items[0]})
	if len(results) != 1 || results[0].Err != nil || !results[0].Renamed {
		t.Fatalf("unexpected restore result: %+v", results)
	}
	if results[0].DestPath != filepath.Join(filepath.Dir(originFile), "报告 1 (restored).txt") {
		t.Fatalf("restored dest = %q", results[0].DestPath)
	}
	if data, _ := os.ReadFile(originFile); string(data) != "new content" {
		t.Fatalf("original file was overwritten: %q", string(data))
	}
	if data, _ := os.ReadFile(results[0].DestPath); string(data) != "hello world" {
		t.Fatalf("restored content = %q", string(data))
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$IAAA")); !os.IsNotExist(err) {
		t.Fatalf("expected $I metadata removed after restore, err=%v", err)
	}

	// Directory restore also recreates missing parent and removes sidecar.
	dirResults := svc.RestoreItems(ctx, []Item{dirItem})
	if len(dirResults) != 1 || dirResults[0].Err != nil {
		t.Fatalf("dir restore failed: %+v", dirResults)
	}
	if _, err := os.Stat(filepath.Join(dirOrigin, "sub", "inner.txt")); err != nil {
		t.Fatalf("expected restored directory content: %v", err)
	}

	// Restoring missing data returns ErrMissingData.
	missResults := svc.RestoreItems(ctx, []Item{missingItem})
	if len(missResults) != 1 || !errors.Is(missResults[0].Err, ErrMissingData) {
		t.Fatalf("expected ErrMissingData, got %+v", missResults)
	}

	// Record store is populated for record-based lookup as well.
	recOrigin := filepath.Join(t.TempDir(), "record.txt")
	svc.RecordTrashed(ctx, recOrigin, filepath.Join(vol, "$Recycle.Bin", sid, "$RCCC"))
	if recs, _ := store.ListTrashRecords(ctx); len(recs) != 1 || recs[0].OriginalPath != recOrigin {
		t.Fatalf("unexpected stored records: %+v", recs)
	}

	// Empty removes remaining recycle entries ($I/$R) and clears records.
	// Clean up restored item and keep one orphan $I? Add another real pair first.
	if err := os.WriteFile(filepath.Join(sidDir, "$RDDD"), []byte("bye"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$IDDD"), encodeRecycleI(2, filepath.Join(t.TempDir(), "bye.txt"), 3, deleted), 0o644); err != nil {
		t.Fatal(err)
	}
	count, err := svc.Empty(ctx)
	if err != nil || count != 2 { // missing data $I still counted as an item
		t.Fatalf("empty count=%d err=%v", count, err)
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$RDDD")); !os.IsNotExist(err) {
		t.Fatalf("expected $R data removed by empty")
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$IDDD")); !os.IsNotExist(err) {
		t.Fatalf("expected $I metadata removed by empty")
	}
	if recs, _ := store.ListTrashRecords(ctx); len(recs) != 0 {
		t.Fatalf("expected records cleared after empty, got %+v", recs)
	}
}

func TestWindowsBackendBatchRestoreMultipleChineseAndDirs(t *testing.T) {
	ctx := context.Background()
	vol := t.TempDir()
	sid := "S-1-5-21-7777"
	sidDir := filepath.Join(vol, "$Recycle.Bin", sid)
	if err := os.MkdirAll(sidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	deleted := time.Date(2026, 4, 5, 6, 7, 8, 0, time.UTC)
	type fixture struct {
		suffix string
		origin string
		isDir  bool
	}
	baseDest := t.TempDir()
	fixtures := []fixture{
		{"FILE1", filepath.Join(baseDest, "文档", "第一个.txt"), false},
		{"FILE2", filepath.Join(baseDest, "文档", "第二个.txt"), false},
		{"DIR1", filepath.Join(baseDest, "相册", "旅行"), true},
	}
	for _, fx := range fixtures {
		if err := os.WriteFile(filepath.Join(sidDir, "$I"+fx.suffix), encodeRecycleI(2, fx.origin, 5, deleted), 0o644); err != nil {
			t.Fatal(err)
		}
		if fx.isDir {
			if err := os.MkdirAll(filepath.Join(sidDir, "$R"+fx.suffix), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sidDir, "$R"+fx.suffix, "photo.txt"), []byte("photo"), 0o644); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := os.WriteFile(filepath.Join(sidDir, "$R"+fx.suffix), []byte(fx.suffix), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	svc := NewService(&WindowsBackend{Volumes: []string{vol}, SID: sid}, newMemRecordStore())
	items, err := svc.List(ctx)
	if err != nil || len(items) != 3 {
		t.Fatalf("list err=%v items=%+v", err, items)
	}
	results := svc.RestoreItems(ctx, items)
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %+v", results)
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("batch restore failed for %q: %v", r.Item.Name, r.Err)
		}
	}
	if data, err := os.ReadFile(fixtures[0].origin); err != nil || string(data) != "FILE1" {
		t.Fatalf("first Chinese file not restored: %v %q", err, string(data))
	}
	if data, err := os.ReadFile(fixtures[1].origin); err != nil || string(data) != "FILE2" {
		t.Fatalf("second Chinese file not restored: %v %q", err, string(data))
	}
	if data, err := os.ReadFile(filepath.Join(fixtures[2].origin, "photo.txt")); err != nil || string(data) != "photo" {
		t.Fatalf("Chinese directory not restored: %v %q", err, string(data))
	}
	entries, _ := os.ReadDir(sidDir)
	for _, e := range entries {
		t.Fatalf("expected recycle bin metadata/data cleaned after restore, found %s", e.Name())
	}
}

func TestParseAndFormatFreeDesktopTrashInfo(t *testing.T) {
	at := time.Date(2026, 5, 6, 7, 8, 9, 0, time.Local)
	origin := "/home/alice/文 档/100%.txt"
	body := FormatTrashInfo(origin, at)
	parsed, err := ParseTrashInfo(body)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Path != origin {
		t.Fatalf("path roundtrip = %q, want %q (body=%s)", parsed.Path, origin, string(body))
	}
	if !parsed.DeletionDate.Equal(at) {
		t.Fatalf("deletion date = %v, want %v", parsed.DeletionDate, at)
	}
	if !strings.Contains(string(body), "%20") || !strings.Contains(string(body), "%E6%96%87") {
		t.Fatalf("expected URL-escaped path in %q", string(body))
	}
	if _, err := ParseTrashInfo([]byte("[Trash Info]\nDeletionDate=2026-01-01T00:00:00\n")); err == nil {
		t.Fatal("expected error for missing Path")
	}
	// CRLF and extra sections.
	info, err := ParseTrashInfo([]byte("[Other]\r\nPath=/wrong\r\n[Trash Info]\r\nPath=/tmp/a%20b.txt\r\nDeletionDate=2026-02-03T04:05:06\r\n"))
	if err != nil || info.Path != "/tmp/a b.txt" {
		t.Fatalf("CRLF parse failed: %+v %v", info, err)
	}
}

func TestFreeDesktopBackendListRestoreDeleteAndRelativePath(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	root := FreeDesktopTrashRoot(home)
	if err := os.MkdirAll(filepath.Join(root, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(home, "docs", "文 件.txt")
	dataPath := filepath.Join(root, "files", "文 件.txt.2")
	if err := os.WriteFile(dataPath, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.WriteFile(filepath.Join(root, "info", "文 件.txt.2.trashinfo"), FormatTrashInfo(origin, at), 0o644); err != nil {
		t.Fatal(err)
	}
	// Broken/orphan info file without data should still be listed as missing data.
	if err := os.WriteFile(filepath.Join(root, "info", "gone.trashinfo"), FormatTrashInfo(filepath.Join(t.TempDir(), "gone"), at), 0o644); err != nil {
		t.Fatal(err)
	}

	store := newMemRecordStore()
	svc := NewService(NewFreeDesktopBackendForHome(home), store)
	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(items), items)
	}
	var main, gone Item
	for _, it := range items {
		if it.Name == "文 件.txt" {
			main = it
		} else if it.Name == "gone" {
			gone = it
		}
	}
	if main.TrashPath != dataPath || main.OriginalPath != origin || main.Size != 7 || main.IsDir || !main.Restorable || main.InfoPath == "" {
		t.Fatalf("unexpected main item: %+v", main)
	}
	if gone.Restorable || gone.Reason != ReasonMissingData {
		t.Fatalf("expected missing-data item, got %+v", gone)
	}

	// Remove original dir so restore must recreate it.
	if err := os.RemoveAll(filepath.Join(home, "docs")); err != nil {
		t.Fatal(err)
	}
	res := svc.RestoreItems(ctx, []Item{main})
	if len(res) != 1 || res[0].Err != nil || res[0].Renamed || res[0].DestPath != origin {
		t.Fatalf("restore failed: %+v", res)
	}
	if data, err := os.ReadFile(origin); err != nil || string(data) != "payload" {
		t.Fatalf("restored file missing: %v %q", err, string(data))
	}
	if _, err := os.Stat(main.InfoPath); !os.IsNotExist(err) {
		t.Fatalf("expected .trashinfo removed after restore")
	}
	if _, err := os.Stat(gone.TrashPath); !os.IsNotExist(err) {
		t.Fatalf("missing-data trash path should not exist")
	}

	// DeleteItems removes sidecar info too.
	orphanInfo := filepath.Join(root, "info", "gone.trashinfo")
	if err := svc.DeleteItems(ctx, []Item{gone}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphanInfo); !os.IsNotExist(err) {
		t.Fatalf("expected orphan info removed")
	}

	// Relative Path resolution against TopDir.
	relRoot := filepath.Join(t.TempDir(), ".Trash-1000")
	if err := os.MkdirAll(filepath.Join(relRoot, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(relRoot, "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relRoot, "files", "rel.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relRoot, "info", "rel.txt.trashinfo"), FormatTrashInfo(filepath.Join("docs", "rel.txt"), at), 0o644); err != nil {
		t.Fatal(err)
	}
	top := "/media/usb"
	relSvc := NewService(&FreeDesktopBackend{TrashRoot: relRoot, TopDir: top}, newMemRecordStore())
	relItems, err := relSvc.List(ctx)
	if err != nil || len(relItems) != 1 {
		t.Fatalf("rel list err=%v items=%+v", err, relItems)
	}
	if relItems[0].OriginalPath != filepath.Join(top, "docs", "rel.txt") {
		t.Fatalf("relative original path = %q", relItems[0].OriginalPath)
	}
}

func TestMacBackendLifecycleWithPersistedRecords(t *testing.T) {
	ctx := context.Background()
	home := t.TempDir()
	trashDir := filepath.Join(home, ".Trash")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	originDir := filepath.Join(home, "项目", "文档")
	if err := os.MkdirAll(originDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(originDir, "笔记.txt")
	if err := os.WriteFile(origin, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	trashed1 := filepath.Join(trashDir, "笔记.txt")
	if err := os.Rename(origin, trashed1); err != nil {
		t.Fatal(err)
	}
	// Unrecorded external trash item.
	external := filepath.Join(trashDir, "外部删除.bin")
	if err := os.WriteFile(external, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Ignored Finder metadata.
	if err := os.WriteFile(filepath.Join(trashDir, ".DS_Store"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Directory trash item.
	dirOrigin := filepath.Join(home, "olddir")
	trashedDir := filepath.Join(trashDir, "olddir")
	if err := os.MkdirAll(filepath.Join(trashedDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trashedDir, "nested", "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}

	store := newMemRecordStore()
	svc := NewService(&MacBackend{TrashDir: trashDir}, store)
	svc.RecordTrashed(ctx, origin, trashed1)
	svc.RecordTrashed(ctx, dirOrigin, trashedDir)

	items, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected 3 trash items (ignoring .DS_Store), got %d: %+v", len(items), items)
	}
	var note, externalItem, dirItem Item
	for _, it := range items {
		switch it.Name {
		case "笔记.txt":
			note = it
		case "外部删除.bin":
			externalItem = it
		case "olddir":
			dirItem = it
		}
	}
	if note.OriginalPath != origin || !note.Restorable || note.Size != 5 {
		t.Fatalf("unexpected recorded item: %+v", note)
	}
	if externalItem.OriginalPath != "" || externalItem.Restorable || externalItem.Reason != ReasonUnknownOrigin {
		t.Fatalf("unexpected unrecorded item: %+v", externalItem)
	}
	if !dirItem.IsDir || !dirItem.Restorable || dirItem.OriginalPath != dirOrigin {
		t.Fatalf("unexpected dir item: %+v", dirItem)
	}

	// Unrecorded item gives explicit ErrNoOriginalPath and is not deleted.
	res := svc.RestoreItems(ctx, []Item{externalItem})
	if len(res) != 1 || !errors.Is(res[0].Err, ErrNoOriginalPath) {
		t.Fatalf("expected ErrNoOriginalPath, got %+v", res)
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("unrecorded item should remain in trash: %v", err)
	}

	// Conflict: recreate original file; restored copy is renamed, original preserved.
	if err := os.WriteFile(origin, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	noteRes := svc.RestoreItems(ctx, []Item{note})
	if len(noteRes) != 1 || noteRes[0].Err != nil || !noteRes[0].Renamed {
		t.Fatalf("conflict restore failed: %+v", noteRes)
	}
	if data, _ := os.ReadFile(origin); string(data) != "new" {
		t.Fatalf("original overwritten: %q", data)
	}
	if data, err := os.ReadFile(noteRes[0].DestPath); err != nil || string(data) != "hello" {
		t.Fatalf("restored data missing: %v %q", err, data)
	}
	if _, err := os.Stat(noteRes[0].DestPath); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}

	// Missing original directory recreated for directory restore.
	if err := os.RemoveAll(dirOrigin); err != nil {
		t.Fatal(err)
	}
	dirRes := svc.RestoreItems(ctx, []Item{dirItem})
	if len(dirRes) != 1 || dirRes[0].Err != nil {
		t.Fatalf("dir restore failed: %+v", dirRes)
	}
	if _, err := os.Stat(filepath.Join(dirOrigin, "nested", "a.txt")); err != nil {
		t.Fatalf("restored dir content missing: %v", err)
	}

	// Empty deletes remaining unrecorded item and clears records.
	if err := os.WriteFile(filepath.Join(trashDir, "left.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc.RecordTrashed(ctx, filepath.Join(home, "left.txt"), filepath.Join(trashDir, "left.txt"))
	count, err := svc.Empty(ctx)
	if err != nil || count != 2 {
		t.Fatalf("empty count=%d err=%v", count, err)
	}
	entries, _ := os.ReadDir(trashDir)
	for _, e := range entries {
		if e.Name() == ".DS_Store" {
			continue
		}
		t.Fatalf("expected trash dir emptied, found %s", e.Name())
	}
	if recs, _ := store.ListTrashRecords(ctx); len(recs) != 0 {
		t.Fatalf("expected records cleared, got %+v", recs)
	}
}

func TestUniqueRestorePathAndCopyFallback(t *testing.T) {
	dir := t.TempDir()
	orig := filepath.Join(dir, "report.tar.gz")
	if got, renamed := UniqueRestorePath(orig, false); renamed || got != orig {
		t.Fatalf("free path should be used as-is, got %q renamed=%v", got, renamed)
	}
	if err := os.WriteFile(orig, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	first, renamed := UniqueRestorePath(orig, false)
	if !renamed || first != filepath.Join(dir, "report.tar (restored).gz") {
		t.Fatalf("unexpected first conflict path %q renamed=%v", first, renamed)
	}
	if err := os.WriteFile(first, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, renamed := UniqueRestorePath(orig, false)
	if !renamed || second != filepath.Join(dir, "report.tar (restored 2).gz") {
		t.Fatalf("unexpected second conflict path %q renamed=%v", second, renamed)
	}
	dirOrig := filepath.Join(dir, "folder.with.dots")
	if err := os.MkdirAll(dirOrig, 0o755); err != nil {
		t.Fatal(err)
	}
	dirCand, renamed := UniqueRestorePath(dirOrig, true)
	if !renamed || dirCand != filepath.Join(dir, "folder.with.dots (restored)") {
		t.Fatalf("unexpected dir conflict path %q renamed=%v", dirCand, renamed)
	}

	// copyEntry copies directories recursively and movePath moves them.
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "f.txt"), []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "dst")
	if err := copyEntry(src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dst, "sub", "f.txt")); err != nil || string(got) != "data" {
		t.Fatalf("copied data mismatch: %v %q", err, got)
	}
	moved := filepath.Join(dir, "moved")
	if err := movePath(dst, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("movePath should remove source")
	}
	if _, err := os.Stat(filepath.Join(moved, "sub", "f.txt")); err != nil {
		t.Fatalf("moved content missing: %v", err)
	}
}

func TestDeleteTrashMetadata(t *testing.T) {
	dir := t.TempDir()
	// Windows $R/$I pair.
	winDir := filepath.Join(dir, "$Recycle.Bin", "SID")
	if err := os.MkdirAll(winDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dataPath := filepath.Join(winDir, "$RABC.txt")
	infoPath := filepath.Join(winDir, "$IABC.txt")
	_ = os.WriteFile(dataPath, []byte("data"), 0o644)
	_ = os.WriteFile(infoPath, []byte("info"), 0o644)
	DeleteTrashMetadata(dataPath)
	if _, err := os.Stat(infoPath); !os.IsNotExist(err) {
		t.Fatalf("expected Windows $I metadata removed")
	}
	if _, err := os.Stat(dataPath); err != nil {
		t.Fatalf("DeleteTrashMetadata must keep data: %v", err)
	}
	// FreeDesktop files/info pair.
	root := filepath.Join(dir, "Trash")
	_ = os.MkdirAll(filepath.Join(root, "files"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "info"), 0o755)
	fdData := filepath.Join(root, "files", "报告.txt")
	fdInfo := filepath.Join(root, "info", "报告.txt.trashinfo")
	_ = os.WriteFile(fdData, []byte("data"), 0o644)
	_ = os.WriteFile(fdInfo, []byte("info"), 0o644)
	DeleteTrashMetadata(fdData)
	if _, err := os.Stat(fdInfo); !os.IsNotExist(err) {
		t.Fatalf("expected .trashinfo removed")
	}
	if _, err := os.Stat(fdData); err != nil {
		t.Fatalf("DeleteTrashMetadata must keep FreeDesktop data: %v", err)
	}
	// Ordinary file path is a no-op.
	normal := filepath.Join(dir, "normal.txt")
	_ = os.WriteFile(normal, []byte("x"), 0o644)
	DeleteTrashMetadata(normal)
	if _, err := os.Stat(normal); err != nil {
		t.Fatalf("normal file must stay untouched: %v", err)
	}
}

func TestRestoreUnavailableOriginReturnsTypedError(t *testing.T) {
	ctx := context.Background()
	trashDir := t.TempDir()
	trashPath := filepath.Join(trashDir, "x.txt")
	if err := os.WriteFile(trashPath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Parent is a regular file, so MkdirAll for the original directory must fail.
	blockingFile := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blockingFile, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService(&MacBackend{TrashDir: trashDir}, newMemRecordStore())
	res := svc.RestoreItems(ctx, []Item{{
		TrashPath:    trashPath,
		OriginalPath: filepath.Join(blockingFile, "sub", "x.txt"),
	}})
	if len(res) != 1 || !errors.Is(res[0].Err, ErrOriginalUnavailable) {
		t.Fatalf("expected ErrOriginalUnavailable, got %+v", res)
	}
	if _, err := os.Stat(trashPath); err != nil {
		t.Fatalf("failed restore must keep trash data: %v", err)
	}
}
