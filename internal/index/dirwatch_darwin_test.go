//go:build darwin

package index

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func countOpenFDs() int {
	ents, err := os.ReadDir("/dev/fd")
	if err != nil {
		return -1
	}
	return len(ents)
}

func TestDirWatcherLargeDirectoryUsesNoPerFileFDs(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 1000; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f_%04d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dw, err := NewDirWatcher(nil)
	if err != nil {
		t.Fatal(err)
	}
	before := countOpenFDs()
	dw.SetDirs(dir)
	after := countOpenFDs()
	dw.Close()
	if after-before > 32 {
		t.Fatalf("SetDirs opened %d fds for 1000 entries; want constant-cost directory-level watch", after-before)
	}
}

func TestDirWatcherDetectsFileModification(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	notified := make(chan []string, 4)
	dw, err := NewDirWatcher(func(dirs []string) {
		select {
		case notified <- dirs:
		default:
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer dw.Close()
	dw.SetDirs(dir)
	// Give the stream a moment so its initial replay is ignored, then modify.
	time.Sleep(200 * time.Millisecond)
	if err := os.WriteFile(file, []byte("after-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case dirs := <-notified:
		if len(dirs) != 1 || dirs[0] != filepath.Clean(dir) {
			t.Fatalf("unexpected dirs: %v", dirs)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for modification notification")
	}
}
