//go:build darwin && !ios

package fileops

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	cfStringEncodingUTF8 uint32 = 0x08000100
	kLSRolesAll          uint32 = 0xFFFFFFFF
)

type darwinDefaultFolderLSAPI struct {
	copyDefaultRoleHandler func(contentType uintptr, rolesMask uint32) uintptr
	setDefaultRoleHandler  func(contentType uintptr, rolesMask uint32, handlerBundleID uintptr) int32
	stringCreate           func(allocator uintptr, s string, encoding uint32) uintptr
	stringGetCString       func(str uintptr, buffer *byte, bufferSize int, encoding uint32) bool
	release                func(ref uintptr)
}

var loadDarwinDefaultFolderLS = sync.OnceValues(func() (darwinDefaultFolderLSAPI, error) {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return darwinDefaultFolderLSAPI{}, err
	}
	cs, err := purego.Dlopen("/System/Library/Frameworks/CoreServices.framework/CoreServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return darwinDefaultFolderLSAPI{}, err
	}
	var api darwinDefaultFolderLSAPI
	for _, symbol := range []struct {
		lib  uintptr
		name string
		dst  any
	}{
		{cf, "CFStringCreateWithCString", &api.stringCreate},
		{cf, "CFStringGetCString", &api.stringGetCString},
		{cf, "CFRelease", &api.release},
		{cs, "LSCopyDefaultRoleHandlerForContentType", &api.copyDefaultRoleHandler},
		{cs, "LSSetDefaultRoleHandlerForContentType", &api.setDefaultRoleHandler},
	} {
		address, err := purego.Dlsym(symbol.lib, symbol.name)
		if err != nil {
			return darwinDefaultFolderLSAPI{}, err
		}
		purego.RegisterFunc(symbol.dst, address)
	}
	return api, nil
})

func darwinCFString(api darwinDefaultFolderLSAPI, s string) uintptr {
	if api.stringCreate == nil {
		return 0
	}
	return api.stringCreate(0, s, cfStringEncodingUTF8)
}

func darwinCFStringValue(api darwinDefaultFolderLSAPI, ref uintptr) string {
	if ref == 0 || api.stringGetCString == nil {
		return ""
	}
	buf := make([]byte, 4096)
	if !api.stringGetCString(ref, &buf[0], len(buf), cfStringEncodingUTF8) {
		return ""
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

func currentDefaultFolderStatusDarwin() DefaultFolderStatus {
	st := DefaultFolderStatus{Supported: true, Settable: true}
	api, err := loadDarwinDefaultFolderLS()
	if err != nil {
		st.Settable = false
		return st
	}
	uti := darwinCFString(api, SonarFolderUTI)
	if uti == 0 {
		st.Settable = false
		return st
	}
	defer api.release(uti)
	handler := api.copyDefaultRoleHandler(uti, kLSRolesAll)
	if handler == 0 {
		return st
	}
	defer api.release(handler)
	bundleID := strings.TrimSpace(darwinCFStringValue(api, handler))
	if bundleID == "" {
		return st
	}
	st.IsDefault = strings.EqualFold(bundleID, SonarBundleID)
	st.CurrentHandler = darwinDefaultFolderHandlerName(bundleID)
	return st
}

func setSonarAsDefaultFolderHandlerDarwin() error {
	api, err := loadDarwinDefaultFolderLS()
	if err != nil {
		return fmt.Errorf("load LaunchServices: %w", err)
	}
	uti := darwinCFString(api, SonarFolderUTI)
	bundle := darwinCFString(api, SonarBundleID)
	if uti == 0 || bundle == 0 {
		if uti != 0 {
			api.release(uti)
		}
		if bundle != 0 {
			api.release(bundle)
		}
		return errors.New("allocate LaunchServices strings")
	}
	defer api.release(uti)
	defer api.release(bundle)
	if status := api.setDefaultRoleHandler(uti, kLSRolesAll, bundle); status != 0 {
		return fmt.Errorf("LaunchServices could not set default folder handler (status %d); make sure Sonar.app is installed in Applications", status)
	}
	if !currentDefaultFolderStatusDarwin().IsDefault {
		return errors.New("LaunchServices did not switch the default folder handler to Sonar; install Sonar.app in Applications and try again")
	}
	return nil
}

func darwinDefaultFolderHandlerName(bundleID string) string {
	if strings.EqualFold(bundleID, SonarBundleID) {
		return "Sonar"
	}
	if strings.EqualFold(bundleID, "com.apple.finder") {
		return "Finder"
	}
	name := ""
	darwinWithPool(func() {
		nsID := darwinNSString(bundleID)
		if nsID == 0 {
			return
		}
		ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
		if ws == 0 {
			return
		}
		sel := objc.RegisterName("URLForApplicationWithBundleIdentifier:")
		if byte(ws.Send(objc.RegisterName("respondsToSelector:"), sel)) == 0 {
			return
		}
		appURL := ws.Send(sel, nsID)
		if appURL == 0 {
			return
		}
		nsPath := appURL.Send(objc.RegisterName("path"))
		if darwinGoString(nsPath) == "" {
			return
		}
		fm := objc.ID(objc.GetClass("NSFileManager")).Send(objc.RegisterName("defaultManager"))
		display := darwinGoString(fm.Send(objc.RegisterName("displayNameAtPath:"), nsPath))
		name = strings.TrimSuffix(display, ".app")
	})
	if name != "" {
		return name
	}
	return bundleID
}

func platformCurrentDefaultFolderStatus() DefaultFolderStatus {
	return currentDefaultFolderStatusDarwin()
}
func platformSetSonarAsDefaultFolderHandler() error { return setSonarAsDefaultFolderHandlerDarwin() }
func platformOpenDefaultFolderSettings() error      { return ErrDefaultFolderUnsupported }
func platformEnsureOpenWithRegistered() error       { return nil }
