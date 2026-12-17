//go:build darwin && !ios

package spacehud

import (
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

func readScreenMetricsRaw() screenMetrics {
	ensureDarwinHUD()
	var out screenMetrics
	out.BarHeight = 36
	func() {
		screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
		if screens == 0 {
			return
		}
		n := int(screens.Send(objc.RegisterName("count")))
		if n <= 0 {
			return
		}
		scr := screens.Send(objc.RegisterName("objectAtIndex:"), uintptr(0))
		if scr == 0 {
			return
		}
		var frameH, frameY, frameW, visibleH, visibleY float64
		if f, ok := kvcFloats(scr, "frame", 4); ok {
			// NSRect: origin.x, origin.y, size.width, size.height (bottom-left origin)
			frameY, frameH, frameW = f[1], f[3], f[2]
		}
		if f, ok := kvcFloats(scr, "visibleFrame", 4); ok {
			visibleY, visibleH = f[1], f[3]
		}
		if frameH > 0 {
			out.MenuBarHeight = float32(frameH + frameY - (visibleH + visibleY))
			if out.MenuBarHeight < 0 {
				out.MenuBarHeight = 0
			}
		}
		insets, hasInsets := kvcFloats(scr, "safeAreaInsets", 4)
		left, okL := kvcFloats(scr, "auxiliaryTopLeftArea", 4)
		right, okR := kvcFloats(scr, "auxiliaryTopRightArea", 4)
		if hasInsets && okL && okR && insets[0] > 0 && left[2] > 0 && right[2] > 0 {
			// The auxiliary top areas cover the usable menu bar left and right of
			// the physical notch; what remains in the middle is the notch.
			gap := frameW - (left[2] + right[2])
			if gap > 40 && gap < 400 {
				out.HasNotch = true
				out.NotchWidth = float32(gap)
				out.BarHeight = float32(insets[0])
			}
		}
	}()
	if out.BarHeight < 28 {
		out.BarHeight = 28
	}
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
	})
}

// setHUDFrame places the panel using AppKit coordinates, bypassing MyGo's
// work-area clamping so the HUD can merge with the physical notch at y=0.
func setHUDFrame(win *mygo.Window, r mygo.Rectangle, screenY, screenH float32) {
	if win == nil {
		return
	}
	ensureDarwinHUD()
	mygo.RunOnMain(func() {
		h := win.NativeHandle()
		if h == 0 || hudSetFrame == nil {
			win.SetBounds(r)
			return
		}
		top := float64(r.Y) - float64(screenY)
		fy := float64(screenH) - top - float64(r.Height)
		hudSetFrame(objc.ID(h), objc.RegisterName("setFrame:display:"), hudNSRect{
			Origin: hudNSPoint{X: float64(r.X), Y: fy},
			Size:   hudNSSize{W: float64(r.Width), H: float64(r.Height)},
		}, 1)
	})
}
