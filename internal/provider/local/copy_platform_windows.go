//go:build windows

package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	copyFileFailIfExists        = 0x00000001
	maxWindowsCopyFileFastSize  = 64 << 20
	copyFile2UnknownOrNotImpl   = 0x80004001
	callNotImplementedWin32Code = 120
)

var (
	cloneTreeFn    func(src, dst string) (bool, error)
	copyFileFastFn = copyFileWindowsExclusive

	errCopyFile2Unavailable = errors.New("CopyFile2 unavailable")
	kernel32Module          = windows.NewLazySystemDLL("kernel32.dll")
	procCopyFile2           = kernel32Module.NewProc("CopyFile2")
	procCopyFileExW         = kernel32Module.NewProc("CopyFileExW")
	copyFile2LookupOnce     sync.Once
	copyFile2LookupErr      error
)

type copyFile2ExtendedParams struct {
	size            uint32
	flags           uint32
	cancel          *int32
	progressRoutine uintptr
	callbackContext uintptr
}

func platformCopyFileToNew(ctx context.Context, src, dst string, info os.FileInfo, st *copyState, syncData bool) (bool, error) {
	// CopyFile2 has no context-aware callback here, so large files stay on the
	// buffered path where cancellation is checked every 256 KiB.
	if info.Size() > maxWindowsCopyFileFastSize || (syncData && info.Mode().Perm()&0o222 == 0) {
		return false, nil
	}
	if err := copyFileFastFn(src, dst); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return true, ctxErr
		}
		if errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return false, nil
		}
		_ = os.Remove(dst)
		return false, nil
	}
	st.add(info.Size())
	if err := ctx.Err(); err != nil {
		return true, err
	}
	return true, nil
}

func copyFileContentPlatform(context.Context, *os.File, *os.File, int64, *copyState) (bool, int64, error) {
	return false, 0, nil
}

func copyFileWindowsExclusive(src, dst string) error {
	err := copyFile2Exclusive(src, dst)
	if errors.Is(err, errCopyFile2Unavailable) {
		return copyFileExclusive(src, dst)
	}
	return err
}

func copyFile2Exclusive(src, dst string) error {
	copyFile2LookupOnce.Do(func() {
		copyFile2LookupErr = procCopyFile2.Find()
	})
	if copyFile2LookupErr != nil {
		return errCopyFile2Unavailable
	}
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	params := copyFile2ExtendedParams{
		size:  uint32(unsafe.Sizeof(copyFile2ExtendedParams{})),
		flags: copyFileFailIfExists,
	}
	r1, _, _ := procCopyFile2.Call(
		uintptr(unsafe.Pointer(srcPtr)),
		uintptr(unsafe.Pointer(dstPtr)),
		uintptr(unsafe.Pointer(&params)),
	)
	runtime.KeepAlive(srcPtr)
	runtime.KeepAlive(dstPtr)
	runtime.KeepAlive(params)
	hr := int32(r1)
	if hr >= 0 {
		return nil
	}
	code := uint32(hr)
	if code == copyFile2UnknownOrNotImpl {
		return errCopyFile2Unavailable
	}
	if code&0xffff0000 == 0x80070000 {
		win32 := code & 0xffff
		if win32 == callNotImplementedWin32Code {
			return errCopyFile2Unavailable
		}
		return fmt.Errorf("CopyFile2: %w", syscall.Errno(win32))
	}
	return fmt.Errorf("CopyFile2 failed with HRESULT 0x%08X", code)
}

func copyFileExclusive(src, dst string) error {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	r1, _, lastErr := procCopyFileExW.Call(
		uintptr(unsafe.Pointer(srcPtr)),
		uintptr(unsafe.Pointer(dstPtr)),
		0,
		0,
		0,
		uintptr(copyFileFailIfExists),
	)
	runtime.KeepAlive(srcPtr)
	runtime.KeepAlive(dstPtr)
	if r1 != 0 {
		return nil
	}
	if lastErr == nil || errors.Is(lastErr, windows.ERROR_SUCCESS) {
		return fmt.Errorf("CopyFileExW failed")
	}
	return lastErr
}
