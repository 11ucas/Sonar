package dirsize

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestScanIncludesHiddenAndAppBundles(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "Demo.app", "Contents")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "binary"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("1234"), 0o644); err != nil {
		t.Fatal(err)
	}

	result := Scan(context.Background(), root, Budget{MaxEntries: 100, MaxDuration: time.Second})
	if !result.Complete {
		t.Fatalf("scan incomplete: %v", result.Err)
	}
	if result.Bytes != 9 {
		t.Fatalf("bytes = %d, want 9", result.Bytes)
	}
	if result.Sizes[app] != 5 {
		t.Fatalf("app subtree = %d, want 5", result.Sizes[app])
	}
}

func TestScanDoesNotFollowSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation is not portable on Windows")
	}
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "large"), make([]byte, 4096), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}

	result := Scan(context.Background(), root, Budget{MaxEntries: 100, MaxDuration: time.Second})
	if !result.Complete {
		t.Fatalf("scan incomplete: %v", result.Err)
	}
	if result.Bytes >= 4096 {
		t.Fatalf("scan followed symlink; bytes = %d", result.Bytes)
	}
}

func TestScanCountsHardlinkOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlink identity is Unix-specific")
	}
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	if err := os.WriteFile(first, []byte("1234567"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}

	result := Scan(context.Background(), root, Budget{MaxEntries: 100, MaxDuration: time.Second})
	if !result.Complete {
		t.Fatalf("scan incomplete: %v", result.Err)
	}
	if result.Bytes != 7 {
		t.Fatalf("bytes = %d, want 7 (hardlink counted once)", result.Bytes)
	}
}

func TestScanStopsAtEntryBudget(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result := Scan(context.Background(), root, Budget{MaxEntries: 1, MaxDuration: time.Second})
	if result.Complete {
		t.Fatal("expected an incomplete scan at the entry budget")
	}
	if result.Sizes != nil {
		t.Fatalf("incomplete scan published subtree sizes: %#v", result.Sizes)
	}
}

func TestScanUsesICloudPlaceholderLogicalSize(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, ".Report.pdf.icloud")
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>NSURLNameKey</key><string>Report.pdf</string>
<key>NSURLFileSizeKey</key><integer>2048</integer>
</dict></plist>`
	if err := os.WriteFile(stub, []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	result := Scan(context.Background(), root, Budget{MaxEntries: 10, MaxDuration: time.Second})
	if !result.Complete {
		t.Fatalf("scan incomplete: %v", result.Err)
	}
	if result.Bytes != 2048 {
		t.Fatalf("iCloud placeholder size = %d, want 2048", result.Bytes)
	}
}

func TestScanRejectsUnsafeRoots(t *testing.T) {
	for _, root := range []string{"/", "/proc", "/sys", "/dev"} {
		result := Scan(context.Background(), root, Budget{MaxEntries: 10, MaxDuration: time.Second})
		if result.Complete {
			t.Fatalf("unsafe root %q was accepted", root)
		}
	}
}

func TestScanHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := Scan(ctx, t.TempDir(), Budget{MaxEntries: 10, MaxDuration: time.Second})
	if result.Complete {
		t.Fatal("canceled scan was reported complete")
	}
}
