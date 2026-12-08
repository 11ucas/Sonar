//go:build darwin && !ios

package fileops

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const darwinNSUTF8StringEncoding = 4

type darwinRuntimeAPI struct {
	poolPush uintptr
	poolPop  uintptr
}

var loadDarwinRuntime = sync.OnceValues(func() (darwinRuntimeAPI, error) {
	libObjC, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return darwinRuntimeAPI{}, err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return darwinRuntimeAPI{}, err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return darwinRuntimeAPI{}, err
	}
	pushFn, err := purego.Dlsym(libObjC, "objc_autoreleasePoolPush")
	if err != nil {
		return darwinRuntimeAPI{}, err
	}
	popFn, err := purego.Dlsym(libObjC, "objc_autoreleasePoolPop")
	if err != nil {
		return darwinRuntimeAPI{}, err
	}
	return darwinRuntimeAPI{poolPush: pushFn, poolPop: popFn}, nil
})

var loadDarwinLS = sync.OnceValues(func() (func(cfURL uintptr, roleMask uint32) uintptr, error) {
	cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	addr, err := purego.Dlsym(cs, "LSCopyApplicationURLsForURL")
	if err != nil {
		return nil, err
	}
	var fn func(cfURL uintptr, roleMask uint32) uintptr
	purego.RegisterFunc(&fn, addr)
	return fn, nil
})

func darwinWithPool(fn func()) {
	rt, err := loadDarwinRuntime()
	if err != nil {
		return
	}
	// Autorelease pools are thread-local; lock the OS thread until popped.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool, _, _ := purego.SyscallN(rt.poolPush)
	defer purego.SyscallN(rt.poolPop, pool)
	fn()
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

func darwinGoString(nsStr objc.ID) string {
	if nsStr == 0 {
		return ""
	}
	ptr := uintptr(nsStr.Send(objc.RegisterName("UTF8String")))
	if ptr == 0 {
		return ""
	}
	n := int(nsStr.Send(objc.RegisterName("lengthOfBytesUsingEncoding:"), uintptr(darwinNSUTF8StringEncoding)))
	if n <= 0 {
		return ""
	}
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&ptr)), n))
}

func darwinAppFromPath(path string, fm, bundleCls objc.ID) (RecommendedApp, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return RecommendedApp{}, false
	}
	nsPath := darwinNSString(path)
	if nsPath == 0 {
		return RecommendedApp{}, false
	}
	display := darwinGoString(fm.Send(objc.RegisterName("displayNameAtPath:"), nsPath))
	name := strings.TrimSuffix(display, ".app")
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".app")
	}
	var id string
	if bundle := bundleCls.Send(objc.RegisterName("bundleWithPath:"), nsPath); bundle != 0 {
		id = darwinGoString(bundle.Send(objc.RegisterName("bundleIdentifier")))
	}
	if id == "" {
		id = path
	}
	return RecommendedApp{Name: name, ID: id, Path: path}, true
}

func recommendedAppsForFile(path string) []RecommendedApp {
	var out []RecommendedApp
	darwinWithPool(func() {
		nsPath := darwinNSString(path)
		if nsPath == 0 {
			return
		}
		fileURL := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), nsPath)
		if fileURL == 0 {
			return
		}
		ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
		if ws == 0 {
			return
		}
		fm := objc.ID(objc.GetClass("NSFileManager")).Send(objc.RegisterName("defaultManager"))
		bundleCls := objc.ID(objc.GetClass("NSBundle"))

		seen := make(map[string]bool)
		addURL := func(u objc.ID) {
			if u == 0 {
				return
			}
			appPath := darwinGoString(u.Send(objc.RegisterName("path")))
			if appPath == "" {
				return
			}
			realPath := appPath
			if r, err := filepath.EvalSymlinks(appPath); err == nil {
				realPath = r
			}
			if seen[realPath] {
				return
			}
			app, ok := darwinAppFromPath(appPath, fm, bundleCls)
			if !ok {
				return
			}
			seen[realPath] = true
			out = append(out, app)
		}

		// Put the OS default application first when available.
		if defURL := ws.Send(objc.RegisterName("URLForApplicationToOpenURL:"), fileURL); defURL != 0 {
			addURL(defURL)
		}

		selURLs := objc.RegisterName("URLsForApplicationsToOpenURL:")
		var arr objc.ID
		if byte(ws.Send(objc.RegisterName("respondsToSelector:"), selURLs)) != 0 {
			arr = ws.Send(selURLs, fileURL)
		} else if lsCopy, err := loadDarwinLS(); err == nil && lsCopy != nil {
			const kLSRolesAll = 0xFFFFFFFF
			cfArr := lsCopy(uintptr(fileURL), kLSRolesAll)
			if cfArr != 0 {
				arr = objc.ID(cfArr).Send(objc.RegisterName("autorelease"))
			}
		}
		if arr != 0 {
			count := int(arr.Send(objc.RegisterName("count")))
			for i := 0; i < count; i++ {
				addURL(arr.Send(objc.RegisterName("objectAtIndex:"), uintptr(i)))
			}
		}
	})
	return out
}
