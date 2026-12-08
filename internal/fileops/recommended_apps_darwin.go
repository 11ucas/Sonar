//go:build darwin && !ios

package fileops

import (
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadDarwinWorkspace = sync.OnceValues(func() (bool, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return false, err
	}
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return false, err
	}
	return true, nil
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

func darwinNSString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

func darwinGoString(nsStr objc.ID) string {
	if nsStr == 0 {
		return ""
	}
	ptr := uintptr(nsStr.Send(objc.RegisterName("UTF8String")))
	if ptr == 0 {
		return ""
	}
	// Read NUL-terminated C string safely.
	var buf []byte
	for i := uintptr(0); i < 4096; i++ {
		b := *(*byte)(unsafe.Pointer(ptr + i))
		if b == 0 {
			break
		}
		buf = append(buf, b)
	}
	return string(buf)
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
	ok, err := loadDarwinWorkspace()
	if err != nil || !ok {
		return nil
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))

	nsPath := darwinNSString(path)
	if nsPath == 0 {
		return nil
	}
	fileURL := objc.ID(objc.GetClass("NSURL")).Send(objc.RegisterName("fileURLWithPath:"), nsPath)
	if fileURL == 0 {
		return nil
	}
	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if ws == 0 {
		return nil
	}
	fm := objc.ID(objc.GetClass("NSFileManager")).Send(objc.RegisterName("defaultManager"))
	bundleCls := objc.ID(objc.GetClass("NSBundle"))

	seen := make(map[string]bool)
	var out []RecommendedApp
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
	if ws.Send(objc.RegisterName("respondsToSelector:"), selURLs) != 0 {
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
			addURL(arr.Send(objc.RegisterName("objectAtIndex:"), i))
		}
	}
	return out
}
