//go:build linux

package local

import (
	"context"
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

const (
	linuxCloneMinSize    = 1 << 20
	copyFileRangeMaxSize = 4 << 20
)

var (
	cloneTreeFn      func(src, dst string) (bool, error)
	ioctlFileCloneFn = unix.IoctlFileClone
	copyFileRangeFn  = unix.CopyFileRange
)

func platformCopyFileToNew(context.Context, string, string, os.FileInfo, *copyState, bool) (bool, error) {
	return false, nil
}

// copyFileContentPlatform prefers kernel-side copy/reflink operations and
// reports partial progress so the buffered path can safely resume on fallback.
func copyFileContentPlatform(ctx context.Context, in, out *os.File, size int64, st *copyState) (bool, int64, error) {
	inFD := int(in.Fd())
	outFD := int(out.Fd())
	if size >= linuxCloneMinSize {
		if err := ioctlFileCloneFn(outFD, inFD); err == nil {
			st.add(size)
			return true, size, ctx.Err()
		}
	}
	var copied int64
	for {
		if err := ctx.Err(); err != nil {
			return true, copied, err
		}
		want := int64(copyFileRangeMaxSize)
		if size > 0 && size < want {
			want = size
		}
		n, err := copyFileRangeFn(inFD, nil, outFD, nil, int(want), 0)
		if n > 0 {
			copied += int64(n)
			st.add(int64(n))
		}
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			if isCopyFileRangeUnsupported(err) {
				return false, copied, nil
			}
			return true, copied, err
		}
		if n == 0 {
			return true, copied, nil
		}
	}
}

func isCopyFileRangeUnsupported(err error) bool {
	return errors.Is(err, unix.EXDEV) ||
		errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.ENOSYS) ||
		errors.Is(err, unix.EOPNOTSUPP) ||
		errors.Is(err, unix.EBADF) ||
		errors.Is(err, unix.EPERM)
}
