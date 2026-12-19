package fileops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

type testTagProvider struct {
	*local.Provider
	host provider.HostID
	mu   sync.Mutex
	tags map[string][]provider.NativeTag
}

func newTestTagProvider(host provider.HostID, tags map[string][]provider.NativeTag) *testTagProvider {
	copied := make(map[string][]provider.NativeTag, len(tags))
	for path, value := range tags {
		copied[path] = append([]provider.NativeTag(nil), value...)
	}
	return &testTagProvider{Provider: local.New(nil), host: host, tags: copied}
}

func (p *testTagProvider) HostID() provider.HostID { return p.host }
func (p *testTagProvider) Capabilities() provider.Capabilities {
	caps := p.Provider.Capabilities()
	caps.NativeTags = true
	return caps
}
func (p *testTagProvider) attach(ent provider.Entry) provider.Entry {
	p.mu.Lock()
	tags := append([]provider.NativeTag(nil), p.tags[ent.Path]...)
	p.mu.Unlock()
	ent.HostID = p.host
	ent.NativeTags = tags
	ent.NativeTagsKnown = true
	return ent
}
func (p *testTagProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	entries, err := p.Provider.ListDir(ctx, path)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i] = p.attach(entries[i])
	}
	return entries, nil
}
func (p *testTagProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	ent, err := p.Provider.Stat(ctx, path)
	if err != nil {
		return provider.Entry{}, err
	}
	return p.attach(ent), nil
}
func (p *testTagProvider) ReadNativeTags(_ context.Context, path string) ([]provider.NativeTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...), nil
}
func (p *testTagProvider) WriteNativeTags(_ context.Context, path string, tags []provider.NativeTag) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tags[path] = append([]provider.NativeTag(nil), tags...)
	return nil
}
func (p *testTagProvider) snapshot(path string) []provider.NativeTag {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...)
}

func TestFileOpsAndUndoStack(t *testing.T) {
	tmp := t.TempDir()
	trashDir := filepath.Join(tmp, ".trash-test")

	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		dst := filepath.Join(trashDir, filepath.Base(path))
		return dst, os.Rename(path, dst)
	}))

	mgr := New(reg)
	ctx := context.Background()

	// 1. Create file & undo
	f1 := filepath.Join(tmp, "draft.txt")
	if err := mgr.CreateFile(ctx, provider.LocalHostID, f1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f1); err != nil {
		t.Fatalf("expected file to exist: %v", err)
	}
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f1); !os.IsNotExist(err) {
		t.Fatalf("expected CreateFile undo to remove file")
	}

	// 2. Mkdir + Copy + Rename + Trash + Undo sequence
	dirA := filepath.Join(tmp, "folderA")
	if err := mgr.Mkdir(ctx, provider.LocalHostID, dirA); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(tmp, "note.md")
	if err := os.WriteFile(src, []byte("# hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(dirA, "note.md")
	if err := mgr.Copy(ctx, provider.LocalHostID, src, copied); err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(dirA, "readme.md")
	if err := mgr.Rename(ctx, provider.LocalHostID, copied, renamed); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Trash(ctx, provider.LocalHostID, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Fatalf("expected trashed file to be removed from original path")
	}

	// Undo Trash -> file returns to renamed path
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("expected undo trash to restore %s: %v", renamed, err)
	}

	// Undo Rename -> file returns to copied path
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copied); err != nil {
		t.Fatalf("expected undo rename to restore %s: %v", copied, err)
	}

	// 3. BatchTrash + single-step compound Undo
	b1 := filepath.Join(tmp, "b1.txt")
	b2 := filepath.Join(tmp, "b2.txt")
	_ = os.WriteFile(b1, []byte("1"), 0o644)
	_ = os.WriteFile(b2, []byte("2"), 0o644)
	n, err := mgr.BatchTrash(ctx, provider.LocalHostID, []string{b1, b2})
	if err != nil || n != 2 {
		t.Fatalf("expected BatchTrash 2 items, got %d err=%v", n, err)
	}
	if _, err := os.Stat(b1); !os.IsNotExist(err) {
		t.Fatalf("expected b1 trashed")
	}
	if _, err := os.Stat(b2); !os.IsNotExist(err) {
		t.Fatalf("expected b2 trashed")
	}
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(b1); err != nil {
		t.Fatalf("expected b1 restored on single undo: %v", err)
	}
	if _, err := os.Stat(b2); err != nil {
		t.Fatalf("expected b2 restored on single undo: %v", err)
	}
}

func TestBatchMoveSafeOverwriteAndUndo(t *testing.T) {
	tmp := t.TempDir()
	trashDir := filepath.Join(tmp, ".trash-test")
	srcDir := filepath.Join(tmp, "src")
	dstDir := filepath.Join(tmp, "dst")
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)

	trashSeq := 0
	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		trashSeq++
		dst := filepath.Join(trashDir, filepath.Base(path))
		if _, err := os.Stat(dst); err == nil {
			dst = filepath.Join(trashDir, filepath.Base(path)+"_dup")
		}
		return dst, os.Rename(path, dst)
	}))

	mgr := New(reg)
	ctx := context.Background()

	// Conflicting file + conflicting folder
	srcFile := filepath.Join(srcDir, "readme.txt")
	dstFile := filepath.Join(dstDir, "readme.txt")
	_ = os.WriteFile(srcFile, []byte("new-file"), 0o644)
	_ = os.WriteFile(dstFile, []byte("old-file"), 0o644)

	srcSub := filepath.Join(srcDir, "docs")
	dstSub := filepath.Join(dstDir, "docs")
	_ = os.MkdirAll(srcSub, 0o755)
	_ = os.MkdirAll(dstSub, 0o755)
	_ = os.WriteFile(filepath.Join(srcSub, "new.md"), []byte("new-dir"), 0o644)
	_ = os.WriteFile(filepath.Join(dstSub, "old.md"), []byte("old-dir"), 0o644)

	moved, err := mgr.BatchMove(ctx, provider.LocalHostID, []MovePair{
		{Src: srcFile, Dst: dstFile, Overwrite: true},
		{Src: srcSub, Dst: dstSub, Overwrite: true},
	}, "Move 2 items")
	if err != nil || moved != 2 {
		t.Fatalf("BatchMove overwrite failed: moved=%d err=%v", moved, err)
	}

	gotFile, err := os.ReadFile(dstFile)
	if err != nil || string(gotFile) != "new-file" {
		t.Fatalf("expected overwritten file to have new content, got %q err=%v", string(gotFile), err)
	}
	if _, err := os.Stat(filepath.Join(dstSub, "new.md")); err != nil {
		t.Fatalf("expected overwritten folder to contain new.md: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstSub, "old.md")); !os.IsNotExist(err) {
		t.Fatalf("expected overwritten folder to replace old folder wholesale")
	}

	// Single Undo restores both moved items to srcDir AND restores replaced items from Trash to dstDir
	if _, err := mgr.Undo(ctx); err != nil {
		t.Fatalf("Undo failed: %v", err)
	}
	gotSrc, err := os.ReadFile(srcFile)
	if err != nil || string(gotSrc) != "new-file" {
		t.Fatalf("expected srcFile restored on undo, got %q err=%v", string(gotSrc), err)
	}
	gotOldDst, err := os.ReadFile(dstFile)
	if err != nil || string(gotOldDst) != "old-file" {
		t.Fatalf("expected old dstFile restored from trash on undo, got %q err=%v", string(gotOldDst), err)
	}
	if _, err := os.Stat(filepath.Join(srcSub, "new.md")); err != nil {
		t.Fatalf("expected srcSub restored on undo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dstSub, "old.md")); err != nil {
		t.Fatalf("expected old dstSub restored from trash on undo: %v", err)
	}

	// Error rollback restores trashed target too
	badMoved, err := mgr.BatchMove(ctx, provider.LocalHostID, []MovePair{
		{Src: srcFile, Dst: dstFile, Overwrite: true},
		{Src: filepath.Join(srcDir, "missing.txt"), Dst: filepath.Join(dstDir, "missing.txt"), Overwrite: false},
	}, "Should rollback")
	if err == nil || badMoved != 0 {
		t.Fatalf("expected BatchMove error and 0 moved, got moved=%d err=%v", badMoved, err)
	}
	gotSrc, _ = os.ReadFile(srcFile)
	gotOldDst, _ = os.ReadFile(dstFile)
	if string(gotSrc) != "new-file" || string(gotOldDst) != "old-file" {
		t.Fatalf("expected rollback to preserve both src (%q) and original dst (%q)", string(gotSrc), string(gotOldDst))
	}
}

func TestCrossHostCopyPreservesNativeTagsForFilesAndDirectories(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	dstDir := filepath.Join(root, "dst")
	if err := os.MkdirAll(filepath.Join(srcDir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "folder", "note.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "top.txt"), []byte("top"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := newTestTagProvider("src-mac", map[string][]provider.NativeTag{
		filepath.Join(srcDir, "folder"):             {{Name: "客户 发票", Color: 4}},
		filepath.Join(srcDir, "folder", "note.txt"): {{Name: "Review", Color: 5}},
		filepath.Join(srcDir, "top.txt"):            {{Name: "Top", Color: 1}},
	})
	dst := newTestTagProvider("dst-mac", nil)
	reg := provider.NewRegistry()
	reg.Register(src)
	reg.Register(dst)
	mgr := New(reg)

	if err := mgr.CrossHostCopy(context.Background(), src.HostID(), filepath.Join(srcDir, "folder"), dst.HostID(), filepath.Join(dstDir, "folder")); err != nil {
		t.Fatal(err)
	}
	if err := mgr.CrossHostCopy(context.Background(), src.HostID(), filepath.Join(srcDir, "top.txt"), dst.HostID(), filepath.Join(dstDir, "top.txt")); err != nil {
		t.Fatal(err)
	}
	if got := dst.snapshot(filepath.Join(dstDir, "folder")); len(got) != 1 || got[0] != (provider.NativeTag{Name: "客户 发票", Color: 4}) {
		t.Fatalf("directory tags = %+v", got)
	}
	if got := dst.snapshot(filepath.Join(dstDir, "folder", "note.txt")); len(got) != 1 || got[0] != (provider.NativeTag{Name: "Review", Color: 5}) {
		t.Fatalf("child tags = %+v", got)
	}
	if got := dst.snapshot(filepath.Join(dstDir, "top.txt")); len(got) != 1 || got[0] != (provider.NativeTag{Name: "Top", Color: 1}) {
		t.Fatalf("file tags = %+v", got)
	}
}

func TestCrossHostCopyIgnoresTagsWhenDestinationUnsupported(t *testing.T) {
	root := t.TempDir()
	srcPath := filepath.Join(root, "unsupported-src.txt")
	dstPath := filepath.Join(root, "unsupported-dst.txt")
	if err := os.WriteFile(srcPath, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := newTestTagProvider("src-support", map[string][]provider.NativeTag{
		srcPath: {{Name: "Work", Color: 4}},
	})
	dst := local.New(nil)
	reg := provider.NewRegistry()
	reg.Register(src)
	reg.Register(dst)
	mgr := New(reg)
	if err := mgr.CrossHostCopy(context.Background(), src.HostID(), srcPath, dst.HostID(), dstPath); err != nil {
		t.Fatalf("unsupported tag destination should not fail the copy: %v", err)
	}
	data, err := os.ReadFile(dstPath)
	if err != nil || string(data) != "payload" {
		t.Fatalf("copied content = %q err=%v", data, err)
	}
}

func TestTrashRecorderAndForgetter(t *testing.T) {
	tmp := t.TempDir()
	trashDir := filepath.Join(tmp, "trash")
	reg := provider.NewRegistry()
	reg.Register(local.New(func(path string) (string, error) {
		if err := os.MkdirAll(trashDir, 0o755); err != nil {
			return "", err
		}
		dst := filepath.Join(trashDir, filepath.Base(path))
		return dst, os.Rename(path, dst)
	}))
	mgr := New(reg)
	var recorded, forgotten []string
	mgr.SetTrashRecorder(func(_ context.Context, original, trashed string) {
		recorded = append(recorded, original+" -> "+trashed)
	})
	mgr.SetTrashForgetter(func(_ context.Context, paths []string) {
		forgotten = append(forgotten, paths...)
	})
	src := filepath.Join(tmp, "report.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Trash(context.Background(), provider.LocalHostID, src); err != nil {
		t.Fatal(err)
	}
	if len(recorded) != 1 || !strings.Contains(recorded[0], src) {
		t.Fatalf("expected trash recorder invoked, got %v", recorded)
	}
	if _, err := mgr.Undo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(forgotten) != 1 || !strings.HasSuffix(forgotten[0], "report.txt") {
		t.Fatalf("expected forgetter invoked on undo, got %v", forgotten)
	}
	// BatchTrash compound undo forgets every trashed path and restores metadata tracking.
	forgotten = nil
	a := filepath.Join(tmp, "a.txt")
	b := filepath.Join(tmp, "b.txt")
	_ = os.WriteFile(a, []byte("a"), 0o644)
	_ = os.WriteFile(b, []byte("b"), 0o644)
	if n, err := mgr.BatchTrash(context.Background(), provider.LocalHostID, []string{a, b}); err != nil || n != 2 {
		t.Fatalf("BatchTrash n=%d err=%v", n, err)
	}
	if _, err := mgr.Undo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(forgotten) != 2 {
		t.Fatalf("expected forgetter called for both batch items, got %v", forgotten)
	}
	if _, err := os.Stat(a); err != nil {
		t.Fatalf("expected batch undo to restore a: %v", err)
	}
	if _, err := os.Stat(b); err != nil {
		t.Fatalf("expected batch undo to restore b: %v", err)
	}
}
