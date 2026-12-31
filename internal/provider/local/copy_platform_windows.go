//go:build windows

package local

import (
	"context"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const copyFileFailIfExists = 0x00000001

var procCopyFileExW = windows.NewLazySystemDLL("kernel32.dll").NewProc("CopyFileExW")

func cloneTree(src, dst string) bool {
	return false
}

// platformCopyFile uses CopyFileExW (kernel32), which copies data, attributes
// and timestamps in one call. On failure it removes any partial destination
// and reports handled=false so the caller falls back to the portable path.
func platformCopyFile(ctx context.Context, src, dst string, info os.FileInfo, st *copyState) (bool, bool, error) {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return false, false, nil
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return false, false, nil
	}
	r1, _, _ := procCopyFileExW.Call(
		uintptr(unsafe.Pointer(srcPtr)),
		uintptr(unsafe.Pointer(dstPtr)),
		0, 0, 0,
		copyFileFailIfExists,
	)
	if r1 == 0 {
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
