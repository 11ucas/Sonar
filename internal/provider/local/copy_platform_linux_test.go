//go:build linux

package local

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"
)

func TestLinuxCopyFallsBackAfterPartialCopyFileRange(t *testing.T) {
	origClone := ioctlFileCloneFn
	origRange := copyFileRangeFn
	defer func() {
		ioctlFileCloneFn = origClone
		copyFileRangeFn = origRange
	}()

	var cloneCalls, rangeCalls atomic.Int32
	var firstRange atomic.Bool
	ioctlFileCloneFn = func(destFd, srcFd int) error {
		cloneCalls.Add(1)
		return unix.EOPNOTSUPP
	}
	copyFileRangeFn = func(rfd int, roff *int64, wfd int, woff *int64, n int, flags int) (int, error) {
		rangeCalls.Add(1)
		if firstRange.CompareAndSwap(false, true) {
			buf := make([]byte, n/2)
			nr, err := unix.Read(rfd, buf)
			if err != nil {
				return 0, err
			}
			nw, err := unix.Write(wfd, buf[:nr])
			if err != nil {
				return nw, err
			}
			return nw, nil
		}
		return 0, unix.EOPNOTSUPP
	}

	root := t.TempDir()
	src := filepath.Join(root, "src.bin")
	payload := bytes.Repeat([]byte("0123456789abcdef"), (1<<20)/16)
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(root, "dst.bin")
	p := New(nil)
	var copied, total int64
	if err := p.CopyWithProgress(context.Background(), src, dst, func(c, t int64) {
		copied, total = c, t
	}); err != nil {
		t.Fatalf("copy with kernel fallback: %v", err)
	}
	if cloneCalls.Load() != 1 {
		t.Fatalf("FICLONE attempts = %d, want 1", cloneCalls.Load())
	}
	if rangeCalls.Load() < 2 {
		t.Fatalf("copy_file_range calls = %d, want partial copy plus fallback", rangeCalls.Load())
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("fallback copy content mismatch: got %d bytes, want %d", len(got), len(payload))
	}
	if copied != int64(len(payload)) || total != int64(len(payload)) {
		t.Fatalf("progress = %d/%d, want %d", copied, total, len(payload))
	}
}
