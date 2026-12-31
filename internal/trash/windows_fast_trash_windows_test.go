//go:build windows

package trash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewTrashFuncFallsBackForFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	called := false
	fn := NewTrashFunc(func(path string) (string, error) {
		called = true
		return "fallback:" + path, nil
	})
	got, err := fn(file)
	if err != nil {
		t.Fatalf("fallback trash: %v", err)
	}
	if !called || got != "fallback:"+file {
		t.Fatalf("fallback called=%v result=%q", called, got)
	}
}

func TestFastTrashWindowsDirectoryRecycleBinLifecycle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fast-trash-folder")
	if err := os.MkdirAll(filepath.Join(dir, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested", "file.txt"), []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	originalPath := normalizeWindowsOriginalPath(filepath.Clean(abs))
	sourceInfo, err := inspectWindowsPath(originalPath)
	if err != nil {
		t.Fatalf("inspect temp directory: %v", err)
	}
	if !strings.EqualFold(sourceInfo.fileSystem, "NTFS") {
		t.Skipf("temporary directory is on %s, not NTFS", sourceInfo.fileSystem)
	}
	volumeRoot, ok := windowsVolumeRootForPath(originalPath)
	if !ok {
		t.Fatalf("cannot resolve volume root for %q", originalPath)
	}
	disabled, ok := windowsRecycleBinDisabled(volumeRoot)
	if !ok || disabled {
		t.Skipf("recycle bin is disabled or unreadable for %q", volumeRoot)
	}
	sid := currentWindowsUserSID()
	if !validWindowsRecycleBinSID(sid) {
		t.Skipf("cannot resolve current user SID: %q", sid)
	}
	recycleDir := windowsRecycleBinSIDDir(volumeRoot, sid)
	if fi, err := os.Stat(recycleDir); err != nil || !fi.IsDir() {
		t.Skipf("recycle bin SID directory is not initialized: %s (%v)", recycleDir, err)
	}
	recycleInfo, err := inspectWindowsPath(recycleDir)
	if err != nil || !recycleInfo.isDir || recycleInfo.isReparse || recycleInfo.volumeID != sourceInfo.volumeID {
		t.Skipf("recycle bin directory is not on the source volume: %+v err=%v", recycleInfo, err)
	}

	dataPath, ok := fastTrashWindowsDirectory(originalPath)
	if !ok {
		t.Fatalf("fast path declined eligible NTFS directory %q", originalPath)
	}
	base := filepath.Base(dataPath)
	if !strings.HasPrefix(base, "$R") {
		t.Fatalf("fast trash result = %q, want $R entry", dataPath)
	}
	infoPath := filepath.Join(filepath.Dir(dataPath), "$I"+strings.TrimPrefix(base, "$R"))
	t.Cleanup(func() {
		removeWindowsRecycleInfoFile(infoPath)
		_ = os.RemoveAll(dataPath)
	})

	raw, err := os.ReadFile(infoPath)
	if err != nil {
		t.Fatalf("read $I metadata: %v", err)
	}
	parsed, err := ParseRecycleBinI(raw)
	if err != nil {
		t.Fatalf("parse $I metadata: %v", err)
	}
	if parsed.Version != 2 {
		t.Fatalf("$I version = %d, want 2", parsed.Version)
	}
	if !strings.EqualFold(parsed.OriginalPath, originalPath) {
		t.Fatalf("$I original path = %q, want %q", parsed.OriginalPath, originalPath)
	}
	if parsed.Size != 0 {
		t.Fatalf("folder $I size = %d, want 0", parsed.Size)
	}
	if _, err := os.Stat(filepath.Join(dataPath, "nested", "file.txt")); err != nil {
		t.Fatalf("moved directory content is missing: %v", err)
	}
	if _, err := os.Lstat(originalPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source directory still exists after fast trash: %v", err)
	}

	items, err := NewService(NewWindowsBackend([]string{volumeRoot}, sid), nil).List(context.Background())
	if err != nil {
		t.Fatalf("list recycle bin: %v", err)
	}
	found := false
	for _, item := range items {
		if strings.EqualFold(item.TrashPath, dataPath) {
			found = true
			if !item.Restorable || !item.IsDir || !strings.EqualFold(item.OriginalPath, originalPath) {
				t.Fatalf("recycle bin item mismatch: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("fast-trashed directory %q not found in recycle bin listing", dataPath)
	}
}
