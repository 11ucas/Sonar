//go:build darwin && !ios

package spacehud

import (
	"encoding/hex"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

var darwinHUDOnce sync.Once

var hudSetFrame func(objc.ID, objc.SEL, hudNSRect, uintptr)
var objectSetClass func(uintptr, uintptr)
var hudWindowClassOnce sync.Once
var hudWindowClass objc.Class

type hudNSPoint struct{ X, Y float64 }
type hudNSSize struct{ W, H float64 }
type hudNSRect struct {
	Origin hudNSPoint
	Size   hudNSSize
}

func ensureDarwinHUD() {
	darwinHUDOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		_, _ = purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err == nil {
			if addr, err := purego.Dlsym(lib, "objc_msgSend"); err == nil {
				purego.RegisterFunc(&hudSetFrame, addr)
			}
			if addr, err := purego.Dlsym(lib, "object_setClass"); err == nil {
				purego.RegisterFunc(&objectSetClass, addr)
			}
		}
	})
}

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), unsafe.Pointer(&b[0]))
}

func goString(id objc.ID) string {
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

// kvcFloats reads a struct property through KVC, which boxes structs in NSValue
// and avoids architecture-specific objc_msgSend struct-return conventions.
func kvcFloats(o objc.ID, key string, count int) ([]float64, bool) {
	if o == 0 {
		return nil, false
	}
	val := o.Send(objc.RegisterName("valueForKey:"), nsString(key))
	if val == 0 {
		return nil, false
	}
	buf := make([]float64, count)
	size := uintptr(count * 8)
	// getValue:size: returns void and copies the boxed struct into buf.
	val.Send(objc.RegisterName("getValue:size:"), unsafe.Pointer(&buf[0]), size)
	return buf, true
}

func hudSupported() bool { return true }

func readScreenMetrics() screenMetrics {
	var out screenMetrics
	mygo.RunOnMain(func() {
		out = readScreenMetricsRaw()
	})
	return out
}

// readScreenMetricsRaw scans all connected NSScreens and returns metrics for
// the display that has a physical camera notch. Returns HasNotch=false when
// no notched display is active (e.g. non-notch Mac or clamshell external setup).
func readScreenMetricsRaw() screenMetrics {
	ensureDarwinHUD()
	var out screenMetrics
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	if screens == 0 {
		return out
	}
	n := int(screens.Send(objc.RegisterName("count")))
	for i := 0; i < n; i++ {
		scr := screens.Send(objc.RegisterName("objectAtIndex:"), uintptr(i))
		if scr == 0 {
			continue
		}
		frame, okF := kvcFloats(scr, "frame", 4)
		if !okF || frame[2] <= 0 || frame[3] <= 0 {
			continue
		}
		insets, hasInsets := kvcFloats(scr, "safeAreaInsets", 4)
		left, okL := kvcFloats(scr, "auxiliaryTopLeftArea", 4)
		right, okR := kvcFloats(scr, "auxiliaryTopRightArea", 4)
		if !hasInsets || !okL || !okR || insets[0] <= 0 || left[2] <= 0 || right[2] <= 0 {
			continue
		}
		// The auxiliary top areas cover the usable menu bar left and right of
		// the physical notch; what remains in the middle is the notch.
		gap := frame[2] - (left[2] + right[2])
		if gap <= 40 || gap >= 400 {
			continue
		}
		barH := float32(insets[0])
		if barH < 28 {
			barH = 28
		}
		out.HasNotch = true
		out.NotchWidth = float32(gap)
		out.BarHeight = barH
		out.AppKitX = float32(frame[0])
		out.AppKitY = float32(frame[1])
		out.ScreenW = float32(frame[2])
		out.ScreenH = float32(frame[3])
		if vis, okV := kvcFloats(scr, "visibleFrame", 4); okV {
			mb := float32((frame[1] + frame[3]) - (vis[1] + vis[3]))
			if mb > 0 {
				out.MenuBarHeight = mb
			}
		}
		return out
	}
	return out
}

func pollFileDragState(sonarDragFormat string, isStagedDrag func([]byte) bool) dragPollState {
	var out dragPollState
	mygo.RunOnMain(func() {
		out = pollFileDragStateRaw(sonarDragFormat, isStagedDrag)
	})
	return out
}

func pollFileDragStateRaw(sonarDragFormat string, isStagedDrag func([]byte) bool) dragPollState {
	ensureDarwinHUD()
	var out dragPollState
	evCls := objc.GetClass("NSEvent")
	if evCls != 0 {
		mask := uint(objc.ID(evCls).Send(objc.RegisterName("pressedMouseButtons")))
		out.MouseDown = (mask & 1) != 0
	}
	pbCls := objc.GetClass("NSPasteboard")
	if pbCls == 0 {
		return out
	}
	pb := objc.ID(pbCls).Send(objc.RegisterName("pasteboardWithName:"), nsString("Apple CFPasteboard drag"))
	if pb == 0 {
		return out
	}
	out.ChangeCount = int64(pb.Send(objc.RegisterName("changeCount")))
	if !out.MouseDown {
		return out
	}
	types := pb.Send(objc.RegisterName("types"))
	if types == 0 {
		return out
	}
	var sonarMime string
	if sonarDragFormat != "" {
		sonarMime = "dev.mygo.mime." + hex.EncodeToString([]byte(sonarDragFormat))
	}
	count := int(types.Send(objc.RegisterName("count")))
	var sonarData []byte
	for i := 0; i < count; i++ {
		tObj := types.Send(objc.RegisterName("objectAtIndex:"), uintptr(i))
		if tObj == 0 {
			continue
		}
		s := goString(tObj)
		if sonarMime != "" && s == sonarMime {
			out.HasFiles = true
			if data := pb.Send(objc.RegisterName("dataForType:"), tObj); data != 0 {
				ptr := data.Send(objc.RegisterName("bytes"))
				length := int(data.Send(objc.RegisterName("length")))
				if ptr != 0 && length > 0 {
					sonarData = append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(ptr)), length)...)
				}
			}
			continue
		}
		if s == "public.file-url" ||
			s == "NSFilenamesPboardType" ||
			s == "com.apple.NSFilePromiseItemMetaData" {
			out.HasFiles = true
		}
	}
	if out.HasFiles && len(sonarData) > 0 && isStagedDrag != nil && isStagedDrag(sonarData) {
		out.FromStaging = true
	}
	return out
}

func performHaptic(kind hapticKind) {
	ensureDarwinHUD()
	mygo.RunOnMain(func() {
		cls := objc.GetClass("NSHapticFeedbackManager")
		if cls == 0 {
			return
		}
		perf := objc.ID(cls).Send(objc.RegisterName("defaultPerformer"))
		if perf == 0 {
			return
		}
		pattern := int(0) // NSHapticFeedbackPatternGeneric
		if kind == hapticAlignment {
			pattern = 1 // NSHapticFeedbackPatternAlignment
		}
		perf.Send(objc.RegisterName("performFeedbackPattern:performanceTime:"), pattern, int(0))
	})
}

func reduceMotionEnabled() bool {
	var out bool
	ensureDarwinHUD()
	mygo.RunOnMain(func() {
		wsCls := objc.GetClass("NSWorkspace")
		if wsCls == 0 {
			return
		}
		ws := objc.ID(wsCls).Send(objc.RegisterName("sharedWorkspace"))
		if ws == 0 {
			return
		}
		out = ws.Send(objc.RegisterName("accessibilityDisplayShouldReduceMotion")) != 0
	})
	return out
}

func hudSubclass(ns objc.ID) objc.Class {
	hudWindowClassOnce.Do(func() {
		base := objc.Class(ns.Send(objc.RegisterName("class")))
		cls, err := objc.RegisterClass("SonarNotchHUDWindow", base, nil, nil, []objc.MethodDef{
			{
				Cmd: objc.RegisterName("constrainFrameRect:toScreen:"),
				Fn: func(self objc.ID, _ objc.SEL, frame hudNSRect, screen objc.ID) hudNSRect {
					return frame
				},
			},
		})
		if err == nil {
			hudWindowClass = cls
		}
	})
	return hudWindowClass
}

func configureHUDWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	ensureDarwinHUD()
	mygo.RunOnMain(func() {
		h := win.NativeHandle()
		if h == 0 {
			return
		}
		ns := objc.ID(h)
		if cls := hudSubclass(ns); cls != 0 && objectSetClass != nil {
			objectSetClass(uintptr(ns), uintptr(cls))
		}
		// Above the menu bar (24), below alerts; stays on every Space/full-screen app.
		ns.Send(objc.RegisterName("setLevel:"), 27)
		ns.Send(objc.RegisterName("setCollectionBehavior:"), 1|16|64|256)
		ns.Send(objc.RegisterName("setHidesOnDeactivate:"), 0)
		ns.Send(objc.RegisterName("setMovable:"), 0)
		ns.Send(objc.RegisterName("setHasShadow:"), 0)
		ns.Send(objc.RegisterName("setOpaque:"), 0)
		if clear := objc.ID(objc.GetClass("NSColor")).Send(objc.RegisterName("clearColor")); clear != 0 {
			ns.Send(objc.RegisterName("setBackgroundColor:"), clear)
		}
		ns.Send(objc.RegisterName("setIgnoresMouseEvents:"), 0)
		ns.Send(objc.RegisterName("invalidateShadow"))
	})
}

// setHUDFrame places the panel directly in AppKit coordinates on the notched
// screen, bypassing MyGo's work-area clamping so the top edge stays flush with
// the physical notch bezel.
func setHUDFrame(win *mygo.Window, r hudFrame) {
	if win == nil {
		return
	}
	ensureDarwinHUD()
	mygo.RunOnMain(func() {
		h := win.NativeHandle()
		if h == 0 || hudSetFrame == nil {
			return
		}
		hudSetFrame(objc.ID(h), objc.RegisterName("setFrame:display:"), hudNSRect{
			Origin: hudNSPoint{X: float64(r.X), Y: float64(r.Y)},
			Size:   hudNSSize{W: float64(r.W), H: float64(r.H)},
		}, 1)
	})
}
