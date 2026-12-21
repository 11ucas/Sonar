package index

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestDirWatcherLiveChangeDetection(t *testing.T) {
	deepDir := filepath.Join(t.TempDir(), "a", "b", "c", "d", "deep")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	notified := make(chan string, 4)

	dw, err := NewDirWatcher(func(dirs []string) {
		mu.Lock()
		defer mu.Unlock()
		for _, d := range dirs {
			select {
			case notified <- d:
			default:
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer dw.Close()

	dw.SetDirs(deepDir)

	// Create a file externally inside the 5-level deep directory
	newFile := filepath.Join(deepDir, "created_externally.txt")
	if err := os.WriteFile(newFile, []byte("live"), 0o644); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-notified:
		if got != filepath.Clean(deepDir) {
			t.Fatalf("expected notification for %s, got %s", deepDir, got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for DirWatcher live notification")
	}
}

func TestDirWatcherIgnoresChmodOnly(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("data"), 0o644); err != nil {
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
	time.Sleep(150 * time.Millisecond)
	select {
	case dirs := <-notified:
		t.Fatalf("unexpected initial notification: %v", dirs)
	default:
	}
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case dirs := <-notified:
		t.Fatalf("chmod-only change must not notify, got %v", dirs)
	case <-time.After(400 * time.Millisecond):
	}
}
