//go:build darwin && !ios

package systemclipboard

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	darwinCutPasteboardType    = "io.github.sonarapp.clipboard.cut"
	darwinNSUTF8StringEncoding = 4
)

type darwinBackend struct{}

func defaultBackend() Backend { return darwinBackend{} }

func (darwinBackend) Supported() bool { return true }

type darwinClipboardRuntime struct {
	poolPush uintptr
	poolPop  uintptr
}

var loadDarwinClipboardRuntime = sync.OnceValues(func() (darwinClipboardRuntime, error) {
	libObjC, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
	if err != nil {
		return darwinClipboardRuntime{}, err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return darwinClipboardRuntime{}, err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return darwinClipboardRuntime{}, err
	}
	pushFn, err := purego.Dlsym(libObjC, "objc_autoreleasePoolPush")
	if err != nil {
		return darwinClipboardRuntime{}, err
	}
	popFn, err := purego.Dlsym(libObjC, "objc_autoreleasePoolPop")
	if err != nil {
		return darwinClipboardRuntime{}, err
	}
	return darwinClipboardRuntime{poolPush: pushFn, poolPop: popFn}, nil
})

func darwinWithPool(fn func()) error {
	rt, err := loadDarwinClipboardRuntime()
	if err != nil {
		return err
	}
	// Autorelease pools are thread-local.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(rt.poolPush)
	defer purego.SyscallN(rt.poolPop, pool)
	fn()
	return nil
}

func darwinNSString(s string) objc.ID {
	var ptr uintptr
	if len(s) > 0 {
		ptr = uintptr(unsafe.Pointer(unsafe.StringData(s)))
	}
	alloc := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("alloc"))
	str := alloc.Send(objc.RegisterName("initWithBytes:length:encoding:"), ptr, uintptr(len(s)), uintptr(darwinNSUTF8StringEncoding))
	runtime.KeepAlive(s)
	if str == 0 {
		return 0
	}
	return str.Send(objc.RegisterName("autorelease"))
}

func darwinGoString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	ptr := uintptr(id.Send(objc.RegisterName("UTF8String")))
	if ptr == 0 {
		return ""
	}
	n := int(id.Send(objc.RegisterName("lengthOfBytesUsingEncoding:"), uintptr(darwinNSUTF8StringEncoding)))
	if n <= 0 {
		return ""
	}
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&ptr)), n))
}

func darwinPasteboard() objc.ID {
	return objc.ID(objc.GetClass("NSPasteboard")).Send(objc.RegisterName("generalPasteboard"))
}

func darwinChangeCount(board objc.ID) int64 {
	return int64(int(board.Send(objc.RegisterName("changeCount"))))
}

func darwinPasteboardHasType(board objc.ID, typ string) bool {
	types := board.Send(objc.RegisterName("types"))
	if types == 0 {
		return false
	}
	count := int(types.Send(objc.RegisterName("count")))
	at := objc.RegisterName("objectAtIndex:")
	for i := 0; i < count; i++ {
		if darwinGoString(types.Send(at, uintptr(i))) == typ {
			return true
		}
	}
	return false
}

func darwinMutableArray(ids ...objc.ID) objc.ID {
	arr := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
	add := objc.RegisterName("addObject:")
	for _, id := range ids {
		arr.Send(add, id)
	}
	return arr
}

func darwinFileURLPath(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" {
		return "", false
	}
	if u.Host != "" && u.Host != "localhost" {
		return "", false
	}
	if u.Path == "" || strings.ContainsRune(u.Path, 0) {
		return "", false
	}
	p := filepath.FromSlash(u.Path)
	if !filepath.IsAbs(p) {
		return "", false
	}
	return p, true
}

func darwinReadFilePaths(board objc.ID) []string {
	paths := make([]string, 0, 4)

	// NSURL file reading resolves Finder's .file/id reference URLs and covers
	// both single-item and multi-item pasteboards.
	urlClass := objc.ID(objc.GetClass("NSURL"))
	if urlClass != 0 {
		classes := darwinMutableArray(urlClass)
		trueNum := objc.ID(objc.GetClass("NSNumber")).Send(objc.RegisterName("numberWithBool:"), uintptr(1))
		opts := objc.ID(objc.GetClass("NSDictionary")).Send(
			objc.RegisterName("dictionaryWithObject:forKey:"),
			trueNum,
			darwinNSString("NSPasteboardURLReadingFileURLsOnlyKey"),
		)
		if urls := board.Send(objc.RegisterName("readObjectsForClasses:options:"), classes, opts); urls != 0 {
			count := int(urls.Send(objc.RegisterName("count")))
			at := objc.RegisterName("objectAtIndex:")
			for i := 0; i < count; i++ {
				u := urls.Send(at, uintptr(i))
				if u == 0 || byte(u.Send(objc.RegisterName("isFileURL"))) == 0 {
					continue
				}
				p := ""
				if fileURL := u.Send(objc.RegisterName("filePathURL")); fileURL != 0 {
					p = darwinGoString(fileURL.Send(objc.RegisterName("path")))
				}
				if p == "" {
					p = darwinGoString(u.Send(objc.RegisterName("path")))
				}
				if p != "" {
					paths = append(paths, p)
				}
			}
		}
	}

	// Fallback: parse public.file-url strings directly from pasteboard items.
	if len(paths) == 0 {
		if items := board.Send(objc.RegisterName("pasteboardItems")); items != 0 {
			count := int(items.Send(objc.RegisterName("count")))
			at := objc.RegisterName("objectAtIndex:")
			fileURLType := darwinNSString("public.file-url")
			stringForType := objc.RegisterName("stringForType:")
			for i := 0; i < count; i++ {
				item := items.Send(at, uintptr(i))
				if item == 0 {
					continue
				}
				if p, ok := darwinFileURLPath(darwinGoString(item.Send(stringForType, fileURLType))); ok {
					paths = append(paths, p)
				}
			}
		}
	}
	return normalizeSystemPaths(paths)
}

func (darwinBackend) Read() (Observation, error) {
	var obs Observation
	var readErr error
	if err := darwinWithPool(func() {
		board := darwinPasteboard()
		if board == 0 {
			readErr = errors.New("system clipboard: NSPasteboard unavailable")
			return
		}
		obs.Serial = darwinChangeCount(board)
		obs.Snapshot.Cut = darwinPasteboardHasType(board, darwinCutPasteboardType)
		obs.Snapshot.Paths = darwinReadFilePaths(board)
		if len(obs.Snapshot.Paths) == 0 {
			obs.Snapshot.Cut = false
		}
	}); err != nil {
		return Observation{}, err
	}
	return obs, readErr
}

func (darwinBackend) Serial() (int64, error) {
	var serial int64
	var serialErr error
	if err := darwinWithPool(func() {
		board := darwinPasteboard()
		if board == 0 {
			serialErr = errors.New("system clipboard: NSPasteboard unavailable")
			return
		}
		serial = darwinChangeCount(board)
	}); err != nil {
		return 0, err
	}
	return serial, serialErr
}

func (darwinBackend) Write(paths []string, cut bool) error {
	clean := normalizeSystemPaths(paths)
	if len(clean) == 0 {
		return errors.New("system clipboard: no paths")
	}
	for _, p := range clean {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("system clipboard: path must be absolute: %q", p)
		}
	}
	var writeErr error
	if err := darwinWithPool(func() {
		board := darwinPasteboard()
		if board == 0 {
			writeErr = errors.New("system clipboard: NSPasteboard unavailable")
			return
		}
		board.Send(objc.RegisterName("clearContents"))
		arr := objc.ID(objc.GetClass("NSMutableArray")).Send(objc.RegisterName("array"))
		for _, p := range clean {
			nsPath := darwinNSString(p)
			if nsPath == 0 {
				writeErr = fmt.Errorf("system clipboard: cannot encode path %q", p)
				return
			}
			u := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), nsPath)
			if u == 0 {
				writeErr = fmt.Errorf("system clipboard: cannot create file URL for %q", p)
				return
			}
			arr.Send(objc.RegisterName("addObject:"), u)
		}
		if byte(board.Send(objc.RegisterName("writeObjects:"), arr)) == 0 {
			writeErr = errors.New("system clipboard: Finder pasteboard write failed")
			return
		}
		if cut {
			empty := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("data"))
			if byte(board.Send(objc.RegisterName("setData:forType:"), empty, darwinNSString(darwinCutPasteboardType))) == 0 {
				writeErr = errors.New("system clipboard: cannot mark cut")
			}
		}
	}); err != nil {
		return err
	}
	return writeErr
}

func (darwinBackend) Clear() error {
	var clearErr error
	if err := darwinWithPool(func() {
		board := darwinPasteboard()
		if board == 0 {
			clearErr = errors.New("system clipboard: NSPasteboard unavailable")
			return
		}
		board.Send(objc.RegisterName("clearContents"))
	}); err != nil {
		return err
	}
	return clearErr
}
