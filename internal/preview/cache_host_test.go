package preview

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func TestClearHostCachesDropsS3PreviewDataOnly(t *testing.T) {
	reg := provider.NewRegistry()
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })

	const s3Host provider.HostID = "s3-photos"
	const localHost provider.HostID = "local"

	mgr.mu.Lock()
	mgr.registerTargetLocked(ActiveTarget{Token: "s3tok", HostID: s3Host, Path: "/a.png"})
	mgr.registerTargetLocked(ActiveTarget{Token: "localtok", HostID: localHost, Path: "/b.png"})
	mgr.mu.Unlock()

	s3Path := filepath.Join(mgr.remoteCache.dir, "s3.png")
	localPath := filepath.Join(mgr.remoteCache.dir, "local.png")
	if err := os.WriteFile(s3Path, []byte("s3"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, []byte("local"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr.remoteCache.mu.Lock()
	mgr.remoteCache.entries["s3"] = &cachedFileEntry{key: "s3", hostID: s3Host, localPath: s3Path, state: "ready", size: 2}
	mgr.remoteCache.entries["local"] = &cachedFileEntry{key: "local", hostID: localHost, localPath: localPath, state: "ready", size: 5}
	mgr.remoteCache.mu.Unlock()

	s3Book := "s3-photos|/sheet.xlsx|1|2"
	localBook := "local|/sheet.xlsx|1|2"
	mgr.excelCache.mu.Lock()
	mgr.excelCache.books[s3Book] = &parsedExcelBook{key: s3Book}
	mgr.excelCache.books[localBook] = &parsedExcelBook{key: localBook}
	mgr.excelCache.mu.Unlock()

	mgr.ClearHostCaches([]provider.HostID{s3Host})

	mgr.mu.RLock()
	_, s3Target := mgr.targets["s3tok"]
	_, localTarget := mgr.targets["localtok"]
	mgr.mu.RUnlock()
	if s3Target {
		t.Fatal("S3 preview target was kept")
	}
	if !localTarget {
		t.Fatal("local preview target was dropped")
	}
	if _, err := os.Stat(s3Path); !os.IsNotExist(err) {
		t.Fatalf("S3 download remains: %v", err)
	}
	if _, err := os.Stat(localPath); err != nil {
		t.Fatalf("local download removed: %v", err)
	}
	mgr.excelCache.mu.Lock()
	_, s3Excel := mgr.excelCache.books[s3Book]
	_, localExcel := mgr.excelCache.books[localBook]
	mgr.excelCache.mu.Unlock()
	if s3Excel {
		t.Fatal("S3 workbook was kept")
	}
	if !localExcel {
		t.Fatal("local workbook was dropped")
	}
}
