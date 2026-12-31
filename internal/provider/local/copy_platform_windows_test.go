//go:build windows

package local

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func platformCrossDeviceError() error { return windows.ERROR_NOT_SAME_DEVICE }

func TestWindowsCopyFallsBackWhenFastCopyFails(t *testing.T) {
	orig := copyFileFastFn
	defer func() { copyFileFastFn = orig }()
	var called atomic.Bool
	copyFileFastFn = func(src, dst string) error {
		called.Store(true)
		return windows.ERROR_ACCESS_DENIED
	}

	root := t.TempDir()
	src := filepath.Join(root, "src.bin")
	payload := make([]byte, 2<<20)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := os.Chtimes(src, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst.bin")
	if err := New(nil).Copy(context.Background(), src, dst); err != nil {
		t.Fatalf("copy fallback: %v", err)
	}
	if !called.Load() {
		t.Fatal("Windows fast copy path was not attempted")
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(payload) {
		t.Fatalf("fallback content length = %d, want %d", len(got), len(payload))
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("fallback mtime = %v, want %v", info.ModTime(), oldTime)
	}
}
