//go:build darwin && !ios

package nativeicon

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type id = objc.ID

type nsPoint struct{ X, Y float64 }
type nsSize struct{ Width, Height float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

var (
	loadOnce sync.Once

	libObjC       uintptr
	msgSendAddr   uintptr
	msgDrawImage  func(obj id, sel objc.SEL, dst, src nsRect, op uint, fraction float64)
	msgInitBitmap func(obj id, sel objc.SEL, planes uintptr, width, height, bitsPerSample, samplesPerPixel int, alpha, planar bool, colorSpace id, bytesPerRow, bitsPerPixel int) id
	poolPushFn    uintptr
	poolPopFn     uintptr

	selMu    sync.RWMutex
	selCache = map[string]objc.SEL{}
)

func mustDlopen(path string) uintptr {
	h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		panic(fmt.Sprintf("nativeicon: cannot load %s: %v", path, err))
	}
	return h
}

func mustDlsym(lib uintptr, name string) uintptr {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		panic(fmt.Sprintf("nativeicon: %v", err))
	}
	return p
}

func load() {
	loadOnce.Do(func() {
		libObjC = mustDlopen("/usr/lib/libobjc.A.dylib")
		mustDlopen("/System/Library/Frameworks/Foundation.framework/Foundation")
		mustDlopen("/System/Library/Frameworks/AppKit.framework/AppKit")
		msgSendAddr = mustDlsym(libObjC, "objc_msgSend")
		purego.RegisterFunc(&msgDrawImage, msgSendAddr)
		purego.RegisterFunc(&msgInitBitmap, msgSendAddr)
		poolPushFn = mustDlsym(libObjC, "objc_autoreleasePoolPush")
		poolPopFn = mustDlsym(libObjC, "objc_autoreleasePoolPop")
	})
}

func sel(name string) objc.SEL {
	selMu.RLock()
	s, ok := selCache[name]
	selMu.RUnlock()
	if ok {
		return s
	}
	s = objc.RegisterName(name)
	selMu.Lock()
	selCache[name] = s
	selMu.Unlock()
	return s
}

func class(name string) id {
	c := objc.GetClass(name)
	if c == 0 {
		panic("nativeicon: missing Objective-C class " + name)
	}
	return id(c)
}

//go:uintptrescapes
func send(obj id, selector string, args ...uintptr) id {
	var a [12]uintptr
	a[0], a[1] = uintptr(obj), uintptr(sel(selector))
	n := copy(a[2:], args)
	r, _, _ := purego.SyscallN(msgSendAddr, a[:n+2]...)
	return id(r)
}

func autorelease(obj id) id {
	if obj == 0 {
		return 0
	}
	return send(obj, "autorelease")
}

func nsString(s string) id {
	b := unsafe.StringData(s)
	str := send(send(class("NSString"), "alloc"), "initWithBytes:length:encoding:",
		uintptr(unsafe.Pointer(b)), uintptr(len(s)), 4)
	runtime.KeepAlive(s)
	return autorelease(str)
}

func goBytes(data id) []byte {
	if data == 0 {
		return nil
	}
	n := int(send(data, "length"))
	if n <= 0 {
		return []byte{}
	}
	p := send(data, "bytes")
	if p == 0 {
		return nil
	}
	return append([]byte(nil), unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n)...)
}

func withPool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(poolPushFn)
	defer purego.SyscallN(poolPopFn, pool)
	fn()
}

// FileIcon returns the icon Finder shows for path as PNG bytes at size×size pixels.
// It calls NSWorkspace directly so it works from background daemon processes too.
func FileIcon(path string, size int) ([]byte, error) {
	if size <= 0 {
		return nil, fmt.Errorf("nativeicon: invalid size %d", size)
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	load()
	var png []byte
	withPool(func() {
		workspace := send(class("NSWorkspace"), "sharedWorkspace")
		if img := send(workspace, "iconForFile:", uintptr(nsString(real))); img != 0 {
			png = pngOfImage(img, size)
		}
	})
	if len(png) == 0 {
		return nil, fmt.Errorf("nativeicon: no icon for %q", path)
	}
	return png, nil
}

func pngOfImage(img id, size int) []byte {
	rep := autorelease(msgInitBitmap(
		send(class("NSBitmapImageRep"), "alloc"),
		sel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:"),
		0, size, size, 8, 4, true, false, nsString("NSCalibratedRGBColorSpace"), 0, 0))
	if rep == 0 {
		return nil
	}
	rep = send(rep, "bitmapImageRepByRetaggingWithColorSpace:", uintptr(send(class("NSColorSpace"), "sRGBColorSpace")))
	ctx := send(class("NSGraphicsContext"), "graphicsContextWithBitmapImageRep:", uintptr(rep))
	if ctx == 0 {
		return nil
	}
	gc := class("NSGraphicsContext")
	send(gc, "saveGraphicsState")
	send(gc, "setCurrentContext:", uintptr(ctx))
	send(ctx, "setImageInterpolation:", 3)
	const sourceOver = 2
	dst := nsRect{Size: nsSize{float64(size), float64(size)}}
	msgDrawImage(img, sel("drawInRect:fromRect:operation:fraction:"), dst, nsRect{}, sourceOver, 1)
	send(gc, "restoreGraphicsState")
	return goBytes(send(rep, "representationUsingType:properties:", 4, uintptr(send(class("NSDictionary"), "dictionary"))))
}
