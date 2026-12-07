//go:build darwin && !ios

package mainwin

import (
	"encoding/hex"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

type promiseSession struct {
	app        *App
	srcHost    provider.HostID
	entries    []promisedDragEntry
	byProvider map[objc.ID]promisedDragEntry

	mu          sync.Mutex
	destDir     string
	started     bool
	completions []uintptr // Block_copy'd ObjC completionHandler pointers
	timer       *time.Timer
}

var (
	macPromiseOnce     sync.Once
	macPromiseReady    bool
	macPromiseMu       sync.Mutex
	macPromiseSessions = map[objc.ID]*promiseSession{}
	macPromiseByProv   = map[objc.ID]*promiseSession{}
	macPromiseQueue    objc.ID
	macPromiseSource   objc.Class
	macPromiseDelegate objc.Class
	macPromiseProvider objc.Class
	macPromiseActive   bool
	macSetDragFrame    func(objc.ID, objc.SEL, macNSRect, objc.ID)
)

type macNSPoint struct{ X, Y float64 }
type macNSSize struct{ W, H float64 }
type macNSRect struct {
	Origin macNSPoint
	Size   macNSSize
}

func macPromiseInit() {
	macPromiseOnce.Do(func() {
		appKit, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil || appKit == 0 {
			return
		}
		objcLib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil || objcLib == 0 {
			return
		}
		msgSendAddr, err := purego.Dlsym(objcLib, "objc_msgSend")
		if err != nil || msgSendAddr == 0 {
			return
		}
		purego.RegisterFunc(&macSetDragFrame, msgSendAddr)
		if objc.GetClass("NSFilePromiseProvider") == 0 {
			return
		}

		// Create dedicated NSOperationQueue for async promise callbacks so AppKit never blocks UI.
		qCls := objc.GetClass("NSOperationQueue")
		if qCls != 0 {
			macPromiseQueue = objc.ID(qCls).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))
		}

		// Register NSDraggingSource class.
		srcCls, err := objc.RegisterClass(
			"SonarFilePromiseDragSource",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{objc.GetProtocol("NSDraggingSource")},
			nil,
			[]objc.MethodDef{
				{
					Cmd: objc.RegisterName("draggingSession:sourceOperationMaskForDraggingContext:"),
					Fn: func(self objc.ID, _ objc.SEL, session objc.ID, context int) uint {
						return 1 // NSDragOperationCopy
					},
				},
				{
					Cmd: objc.RegisterName("draggingSession:endedAtPoint:operation:"),
					Fn: func(self objc.ID, _ objc.SEL, session objc.ID, x, y float64, op uint) {
						macPromiseMu.Lock()
						macPromiseActive = false
						delete(macPromiseSessions, self)
						macPromiseMu.Unlock()
					},
				},
			},
		)
		if err != nil {
			return
		}
		macPromiseSource = srcCls

		// Register NSFilePromiseProviderDelegate class.
		delCls, err := objc.RegisterClass(
			"SonarFilePromiseDelegate",
			objc.GetClass("NSObject"),
			[]*objc.Protocol{objc.GetProtocol("NSFilePromiseProviderDelegate")},
			nil,
			[]objc.MethodDef{
				{
					Cmd: objc.RegisterName("filePromiseProvider:fileNameForType:"),
					Fn: func(self objc.ID, _ objc.SEL, prov objc.ID, fileType objc.ID) objc.ID {
						macPromiseMu.Lock()
						sess := macPromiseByProv[prov]
						macPromiseMu.Unlock()
						if sess == nil {
							return macNSString("file")
						}
						if ent, ok := sess.byProvider[prov]; ok && ent.Name != "" {
							return macNSString(ent.Name)
						}
						return macNSString("file")
					},
				},
				{
					Cmd: objc.RegisterName("operationQueueForFilePromiseProvider:"),
					Fn: func(self objc.ID, _ objc.SEL, prov objc.ID) objc.ID {
						return macPromiseQueue
					},
				},
				{
					Cmd: objc.RegisterName("filePromiseProvider:writePromiseToURL:completionHandler:"),
					Fn: func(self objc.ID, _ objc.SEL, prov objc.ID, urlID objc.ID, handler uintptr) {
						copiedHandler := uintptr(objc.ID(handler).Send(objc.RegisterName("copy")))
						macPromiseMu.Lock()
						sess := macPromiseByProv[prov]
						macPromiseMu.Unlock()
						if sess == nil || urlID == 0 {
							macCallCompletionBlock(copiedHandler, 0)
							return
						}
						pathNS := urlID.Send(objc.RegisterName("path"))
						targetPath := macGoString(pathNS)
						destDir := filepath.Dir(targetPath)
						sess.enqueuePromiseCallback(destDir, copiedHandler)
					},
				},
			},
		)
		if err != nil {
			return
		}
		macPromiseDelegate = delCls
		macPromiseProvider = objc.GetClass("NSFilePromiseProvider")
		macPromiseReady = true
	})
}

func (s *promiseSession) enqueuePromiseCallback(destDir string, copiedHandler uintptr) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.destDir == "" {
		s.destDir = destDir
	}
	s.completions = append(s.completions, copiedHandler)

	// Coalesce multi-selection promises in the same Finder drop into a single unified transfer
	// (allowing >50 files to trigger .tar.gz archive optimization automatically).
	if len(s.completions) >= len(s.entries) {
		if s.timer != nil {
			s.timer.Stop()
			s.timer = nil
		}
		s.flushLocked()
		return
	}
	if s.timer == nil {
		s.timer = time.AfterFunc(80*time.Millisecond, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.flushLocked()
		})
	}
}

func (s *promiseSession) flushLocked() {
	if s.started {
		return
	}
	s.started = true
	destDir := s.destDir
	handlers := append([]uintptr(nil), s.completions...)
	s.completions = nil
	paths := make([]string, 0, len(s.entries))
	for _, e := range s.entries {
		paths = append(paths, e.Path)
	}
	app := s.app
	srcHost := s.srcHost

	go app.handlePromiseSessionDrop(srcHost, paths, destDir, func(err error) {
		var nsErr uintptr
		if err != nil {
			nsErr = uintptr(macNSError(err.Error()))
		}
		for _, h := range handlers {
			macCallCompletionBlock(h, nsErr)
		}
	})
}

func (a *App) maybeStartMacOSPromiseDrag(payload DragPayload, entries []promisedDragEntry) bool {
	if len(entries) == 0 || a.win == nil {
		return false
	}
	macPromiseInit()
	if !macPromiseReady {
		return false
	}
	macPromiseMu.Lock()
	if macPromiseActive {
		macPromiseMu.Unlock()
		return true
	}
	macPromiseMu.Unlock()

	// Only trigger AppKit NSFilePromiseProvider handoff when cursor has moved outside this Sonar window.
	appCls := objc.GetClass("NSApplication")
	if appCls == 0 {
		return false
	}
	nsApp := objc.ID(appCls).Send(objc.RegisterName("sharedApplication"))
	if nsApp == 0 {
		return false
	}
	keyWin := nsApp.Send(objc.RegisterName("keyWindow"))
	ev := nsApp.Send(objc.RegisterName("currentEvent"))
	if keyWin == 0 || ev == 0 {
		return false
	}
	contentView := keyWin.Send(objc.RegisterName("contentView"))
	if contentView == 0 {
		return false
	}

	// Check cursor position relative to window bounds using purego NSEvent mouseLocation vs window frame.
	if !macCursorOutsideKeyWindow(a) {
		return false
	}

	macPromiseMu.Lock()
	if macPromiseActive {
		macPromiseMu.Unlock()
		return true
	}
	macPromiseActive = true
	macPromiseMu.Unlock()

	srcObj := objc.ID(macPromiseSource).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))
	delObj := objc.ID(macPromiseDelegate).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))

	sess := &promiseSession{
		app:        a,
		srcHost:    payload.HostID,
		entries:    entries,
		byProvider: make(map[objc.ID]promisedDragEntry, len(entries)),
	}

	arrCls := objc.GetClass("NSMutableArray")
	dragItems := objc.ID(arrCls).Send(objc.RegisterName("array"))
	img := objc.ID(objc.GetClass("NSImage")).Send(objc.RegisterName("imageNamed:"), macNSString("NSMultipleDocuments"))

	for n, ent := range entries {
		utType := "public.data"
		if ent.IsDir {
			utType = "public.folder"
		}
		prov := objc.ID(macPromiseProvider).
			Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithFileType:delegate:"), macNSString(utType), delObj)
		if prov == 0 {
			continue
		}
		sess.byProvider[prov] = ent
		macPromiseMu.Lock()
		macPromiseByProv[prov] = sess
		macPromiseMu.Unlock()

		di := objc.ID(objc.GetClass("NSDraggingItem")).
			Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithPasteboardWriter:"), prov)
		if di != 0 {
			frame := macNSRect{
				Origin: macNSPoint{X: float64(n * 3), Y: float64(n * 3)},
				Size:   macNSSize{W: 32, H: 32},
			}
			macSetDragFrame(di, objc.RegisterName("setDraggingFrame:contents:"), frame, img)
			dragItems.Send(objc.RegisterName("addObject:"), di)
		}
	}

	// Also attach a pasteboard item with Sonar's custom cross-window format so dropping on another Sonar window works!
	pbItem := objc.ID(objc.GetClass("NSPasteboardItem")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("init"))
	if pbItem != 0 {
		raw := encodeSonarDragPayload(payload)
		nsData := objc.ID(objc.GetClass("NSData")).Send(objc.RegisterName("dataWithBytes:length:"), unsafe.Pointer(&raw[0]), len(raw))
		customType := "dev.mygo.mime." + hex.EncodeToString([]byte(sonarDragFormat))
		pbItem.Send(objc.RegisterName("setData:forType:"), nsData, macNSString(customType))
		di := objc.ID(objc.GetClass("NSDraggingItem")).Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithPasteboardWriter:"), pbItem)
		if di != 0 {
			frame := macNSRect{Origin: macNSPoint{}, Size: macNSSize{W: 32, H: 32}}
			macSetDragFrame(di, objc.RegisterName("setDraggingFrame:contents:"), frame, img)
			dragItems.Send(objc.RegisterName("addObject:"), di)
		}
	}

	macPromiseMu.Lock()
	macPromiseSessions[srcObj] = sess
	macPromiseMu.Unlock()

	session := contentView.Send(objc.RegisterName("beginDraggingSessionWithItems:event:source:"), dragItems, ev, srcObj)
	if session == 0 {
		macPromiseMu.Lock()
		macPromiseActive = false
		delete(macPromiseSessions, srcObj)
		macPromiseMu.Unlock()
		return false
	}
	return true
}

func macCursorOutsideKeyWindow(a *App) bool {
	if a.win == nil {
		return false
	}
	pt := mygo.Screen.CursorScreenPoint()
	return !a.pointInsideWindow(pt.X, pt.Y)
}

func macNSString(s string) objc.ID {
	b := append([]byte(s), 0)
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), &b[0])
}

func macGoString(id objc.ID) string {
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

func macNSError(msg string) objc.ID {
	dict := objc.ID(objc.GetClass("NSDictionary")).Send(
		objc.RegisterName("dictionaryWithObject:forKey:"),
		macNSString(msg),
		macNSString("NSLocalizedDescription"),
	)
	return objc.ID(objc.GetClass("NSError")).Send(
		objc.RegisterName("errorWithDomain:code:userInfo:"),
		macNSString("io.github.sonarapp.transfer"),
		int(1),
		dict,
	)
}

func macCallCompletionBlock(block uintptr, errPtr uintptr) {
	if block == 0 {
		return
	}
	lit := *(**[3]uintptr)(unsafe.Pointer(&block))
	purego.SyscallN(lit[2], block, errPtr)
	objc.ID(block).Send(objc.RegisterName("release"))
}
