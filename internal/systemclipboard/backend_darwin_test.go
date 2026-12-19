//go:build darwin && !ios

package systemclipboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// TestDarwinPasteboardRoundTrip exercises the real NSPasteboard backend. It
// replaces the user's clipboard, so it only runs when explicitly enabled.
func TestDarwinPasteboardRoundTrip(t *testing.T) {
	if os.Getenv("SONAR_TEST_SYSTEM_CLIPBOARD") != "1" {
		t.Skip("set SONAR_TEST_SYSTEM_CLIPBOARD=1 to exercise the real system clipboard")
	}
	dir := t.TempDir()
	filePath := filepath.Join(dir, "hello world.txt")
	folderPath := filepath.Join(dir, "资料")
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	backend := darwinBackend{}
	t.Cleanup(func() { _ = backend.Clear() })

	before, err := backend.Serial()
	if err != nil {
		t.Fatalf("Serial: %v", err)
	}
	if err := backend.Write([]string{filePath, folderPath}, false); err != nil {
		t.Fatalf("Write copy: %v", err)
	}
	obs, err := backend.Read()
	if err != nil {
		t.Fatalf("Read copy: %v", err)
	}
	if obs.Serial == before {
		t.Fatalf("changeCount did not advance: %d", obs.Serial)
	}
	if obs.Snapshot.Cut {
		t.Fatal("copy must not report cut")
	}
	if len(obs.Snapshot.Paths) != 2 || obs.Snapshot.Paths[0] != filePath || obs.Snapshot.Paths[1] != folderPath {
		t.Fatalf("copy paths = %#v", obs.Snapshot.Paths)
	}
	var types []string
	if err := darwinWithPool(func() {
		board := darwinPasteboard()
		if arr := board.Send(objc.RegisterName("types")); arr != 0 {
			for i := 0; i < int(arr.Send(objc.RegisterName("count"))); i++ {
				types = append(types, darwinGoString(arr.Send(objc.RegisterName("objectAtIndex:"), uintptr(i))))
			}
		}
	}); err != nil {
		t.Fatalf("read pasteboard types: %v", err)
	}
	foundFileURL := false
	for _, typ := range types {
		if typ == "public.file-url" {
			foundFileURL = true
			break
		}
	}
	if !foundFileURL {
		t.Fatalf("pasteboard types missing public.file-url: %v", types)
	}

	if err := backend.Write([]string{filePath, folderPath}, true); err != nil {
		t.Fatalf("Write cut: %v", err)
	}
	obs, err = backend.Read()
	if err != nil {
		t.Fatalf("Read cut: %v", err)
	}
	if !obs.Snapshot.Cut || len(obs.Snapshot.Paths) != 2 || obs.Snapshot.Paths[0] != filePath || obs.Snapshot.Paths[1] != folderPath {
		t.Fatalf("cut snapshot = %+v", obs.Snapshot)
	}

	if err := backend.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	obs, err = backend.Read()
	if err != nil {
		t.Fatalf("Read cleared: %v", err)
	}
	if len(obs.Snapshot.Paths) != 0 || obs.Snapshot.Cut {
		t.Fatalf("cleared snapshot = %+v", obs.Snapshot)
	}
}
