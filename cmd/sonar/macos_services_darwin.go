//go:build darwin && !ios

package main

import (
	"net/url"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	macServicesOnce sync.Once
	macServicesMu   sync.Mutex
	macServicesCb   func([]string)
	macServicesObj  objc.ID
)

// registerMacOSServices installs an AppKit NSServices provider so Finder's
// "Services / Quick Actions -> Send to Sonar" invokes Sonar directly.
func registerMacOSServices(onSend func(paths []string)) {
	macServicesMu.Lock()
	macServicesCb = onSend
	macServicesMu.Unlock()

	macServicesOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			return
		}
		cls, err := objc.RegisterClass(
			"SonarServicesProvider",
			objc.GetClass("NSObject"),
			nil,
			nil,
			[]objc.MethodDef{
				{
					Cmd: objc.RegisterName("sendToSonar:userData:error:"),
					Fn: func(self objc.ID, _ objc.SEL, pboard objc.ID, userData objc.ID, errOut uintptr) {
						paths := extractPasteboardFilePaths(pboard)
						if len(paths) == 0 {
							return
						}
						macServicesMu.Lock()
						cb := macServicesCb
						macServicesMu.Unlock()
						if cb != nil {
							cb(paths)
						}
					},
				},
			},
		)
		if err != nil {
			return
		}
		macServicesObj = objc.ID(cls).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))
		nsApp := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
		if nsApp != 0 && macServicesObj != 0 {
			nsApp.Send(objc.RegisterName("setServicesProvider:"), macServicesObj)
		}
	})
}

func extractPasteboardFilePaths(pboard objc.ID) []string {
	if pboard == 0 {
		return nil
	}
	var out []string
	items := pboard.Send(objc.RegisterName("pasteboardItems"))
	if items == 0 {
		return nil
	}
	count := int(items.Send(objc.RegisterName("count")))
	selObjAt := objc.RegisterName("objectAtIndex:")
	selStrForType := objc.RegisterName("stringForType:")
	fileURLType := nsStr("public.file-url")

	for i := 0; i < count; i++ {
		item := items.Send(selObjAt, i)
		if item == 0 {
			continue
		}
		rawURL := goStr(item.Send(selStrForType, fileURLType))
		if rawURL == "" {
			continue
		}
		u, err := url.Parse(strings.TrimSpace(rawURL))
		if err != nil || u.Scheme != "file" || u.Path == "" {
			continue
		}
		out = append(out, u.Path)
	}
	return out
}

func nsStr(s string) objc.ID {
	b := append([]byte(s), 0)
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), &b[0])
}

func goStr(id objc.ID) string {
	if id == 0 {
		return ""
	}
	ptr := id.Send(objc.RegisterName("UTF8String"))
	if ptr == 0 {
		return ""
	}
	p := (*byte)(unsafe.Pointer(ptr))
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}
