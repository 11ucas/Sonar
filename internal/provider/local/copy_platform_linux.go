//go:build linux

package local

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func cloneTree(src, dst string) bool {
	return false
}

// platformCopyFile copies a regular file with reflink (FICLONE) when supported,
// otherwise copy_file_range. Any failure cleans up dst and reports handled=false
// so the caller falls back to the portable read/write path.
func platformCopyFile(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) (bool, bool, error) {
	in, err := os.Open(src)
	if err != nil {
		return false, false, nil
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false, false, nil
	}
	cleanup := func() {
		_ = out.Close()
		_ = os.Remove(dst)
	}
	if info.Size() > 0 {
		if err := unix.IoctlFileClone(int(out.Fd()), int(in.Fd())); err == nil {
			if err := out.Close(); err != nil {
				_ = os.Remove(dst)
				return false, false, nil
			}
			st.add(info.Size())
			if err := ctx.Err(); err != nil {
				_ = os.Remove(dst)
				return false, false, err
			}
			return true, false, nil
		}
	}
	var copied int64
	for {
		if err := ctx.Err(); err != nil {
			st.rollback(copied)
			cleanup()
			return false, false, err
		}
		n, err := unix.CopyFileRange(int(in.Fd()), nil, int(out.Fd()), nil, copyBufferSize, 0)
		if n > 0 {
			copied += int64(n)
			st.add(int64(n))
		}
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			st.rollback(copied)
			cleanup()
			return false, false, nil
		}
		if n == 0 {
			break
		}
	}
	if err := out.Close(); err != nil {
		st.rollback(copied)
		_ = os.Remove(dst)
		return false, false, nil
	}
	return true, false, nil
}
