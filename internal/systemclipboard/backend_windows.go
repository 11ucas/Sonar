//go:build windows

package systemclipboard

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	cfHDrop      = 15
	gMemMoveable = 0x0002
	gMemZeroInit = 0x0040
)

var (
	winUser32   = windows.NewLazySystemDLL("user32.dll")
	winKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procOpenClipboard              = winUser32.NewProc("OpenClipboard")
	procCloseClipboard             = winUser32.NewProc("CloseClipboard")
	procEmptyClipboard             = winUser32.NewProc("EmptyClipboard")
	procSetClipboardData           = winUser32.NewProc("SetClipboardData")
	procGetClipboardData           = winUser32.NewProc("GetClipboardData")
	procRegisterClipboardFormatW   = winUser32.NewProc("RegisterClipboardFormatW")
	procGetClipboardSequenceNumber = winUser32.NewProc("GetClipboardSequenceNumber")

	procGlobalAlloc  = winKernel32.NewProc("GlobalAlloc")
	procGlobalFree   = winKernel32.NewProc("GlobalFree")
	procGlobalLock   = winKernel32.NewProc("GlobalLock")
	procGlobalUnlock = winKernel32.NewProc("GlobalUnlock")
	procGlobalSize   = winKernel32.NewProc("GlobalSize")

	preferredDropEffectFormat = sync.OnceValue(func() uintptr {
		name, err := windows.UTF16PtrFromString("Preferred DropEffect")
		if err != nil {
			return 0
		}
		id, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(name)))
		return id
	})
)

type windowsBackend struct{}

func defaultBackend() Backend { return windowsBackend{} }

func (windowsBackend) Supported() bool { return true }

func openWindowsClipboard() (func(), error) {
	// OpenClipboard and CloseClipboard must run on the same OS thread.
	runtime.LockOSThread()
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			return func() {
				procCloseClipboard.Call()
				runtime.UnlockOSThread()
			}, nil
		}
		if time.Now().After(deadline) {
			runtime.UnlockOSThread()
			return nil, errors.New("system clipboard: cannot open clipboard")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func winAllocBytes(data []byte) (uintptr, error) {
	if len(data) == 0 {
		data = []byte{0}
	}
	h, _, _ := procGlobalAlloc.Call(gMemMoveable|gMemZeroInit, uintptr(len(data)))
	if h == 0 {
		return 0, errors.New("system clipboard: GlobalAlloc failed")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return 0, errors.New("system clipboard: GlobalLock failed")
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(data)), data)
	procGlobalUnlock.Call(h)
	return h, nil
}

func winReadBytes(h uintptr) ([]byte, error) {
	size, _, _ := procGlobalSize.Call(h)
	if size == 0 {
		return nil, nil
	}
	if size > 64<<20 {
		return nil, errors.New("system clipboard: clipboard data too large")
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return nil, errors.New("system clipboard: GlobalLock failed")
	}
	defer procGlobalUnlock.Call(h)
	return append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(p)), int(size))...), nil
}

func (windowsBackend) Serial() (int64, error) {
	r, _, _ := procGetClipboardSequenceNumber.Call()
	return int64(uint32(r)), nil
}

func (windowsBackend) Read() (Observation, error) {
	var obs Observation
	unlock, err := openWindowsClipboard()
	if err != nil {
		return obs, err
	}
	defer unlock()

	if h, _, _ := procGetClipboardData.Call(cfHDrop); h != 0 {
		b, err := winReadBytes(h)
		if err != nil {
			return obs, err
		}
		obs.Snapshot.Paths = normalizeSystemPaths(decodeHDrop(b))
	}
	if format := preferredDropEffectFormat(); format != 0 {
		if h, _, _ := procGetClipboardData.Call(format); h != 0 {
			if b, err := winReadBytes(h); err == nil {
				obs.Snapshot.Cut = decodeDropEffect(b)
			}
		}
	}
	if len(obs.Snapshot.Paths) == 0 {
		obs.Snapshot.Cut = false
	}
	if serial, err := (windowsBackend{}).Serial(); err == nil {
		obs.Serial = serial
	}
	return obs, nil
}

func (windowsBackend) Write(paths []string, cut bool) error {
	clean := normalizeSystemPaths(paths)
	if len(clean) == 0 {
		return errors.New("system clipboard: no paths")
	}
	for _, p := range clean {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("system clipboard: path must be absolute: %q", p)
		}
	}
	dropData, err := encodeHDrop(clean)
	if err != nil {
		return err
	}
	dropHandle, err := winAllocBytes(dropData)
	if err != nil {
		return err
	}
	effectHandle, err := winAllocBytes(encodeDropEffect(cut))
	if err != nil {
		procGlobalFree.Call(dropHandle)
		return err
	}
	format := preferredDropEffectFormat()
	if format == 0 {
		procGlobalFree.Call(dropHandle)
		procGlobalFree.Call(effectHandle)
		return errors.New("system clipboard: cannot register Preferred DropEffect")
	}
	unlock, err := openWindowsClipboard()
	if err != nil {
		procGlobalFree.Call(dropHandle)
		procGlobalFree.Call(effectHandle)
		return err
	}
	defer unlock()
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		procGlobalFree.Call(dropHandle)
		procGlobalFree.Call(effectHandle)
		return errors.New("system clipboard: EmptyClipboard failed")
	}
	if r, _, _ := procSetClipboardData.Call(cfHDrop, dropHandle); r == 0 {
		procGlobalFree.Call(dropHandle)
		procGlobalFree.Call(effectHandle)
		return errors.New("system clipboard: SetClipboardData(CF_HDROP) failed")
	}
	if r, _, _ := procSetClipboardData.Call(format, effectHandle); r == 0 {
		procGlobalFree.Call(effectHandle)
		return errors.New("system clipboard: SetClipboardData(Preferred DropEffect) failed")
	}
	return nil
}

func (windowsBackend) Clear() error {
	unlock, err := openWindowsClipboard()
	if err != nil {
		return err
	}
	defer unlock()
	if r, _, _ := procEmptyClipboard.Call(); r == 0 {
		return errors.New("system clipboard: EmptyClipboard failed")
	}
	return nil
}
