//go:build darwin

package updater

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cfStringEncodingUTF8 uint32 = 0x08000100 // kCFStringEncodingUTF8
	cfNumberLongLongType int64  = 11         // kCFNumberLongLongType
)

// CFNetwork / CoreFoundation entry points, resolved lazily via purego.
// All CF types are pointers (uintptr here); borrowed references obtained
// from dictionaries/arrays must not be released.
var (
	cfOnce      sync.Once
	cfAvailable bool

	cfStringCreateWithCString func(uintptr, unsafe.Pointer, uint32) uintptr
	cfURLCreateFromString     func(uintptr, uintptr, uintptr) uintptr
	cfRelease                 func(uintptr)
	cfGetTypeID               func(uintptr) uintptr
	cfStringGetTypeID         func() uintptr
	cfNumberGetTypeID         func() uintptr
	cfBooleanGetTypeID        func() uintptr
	cfStringGetCStringPtr     func(uintptr, uint32) string
	cfNumberGetValue          func(uintptr, int64, unsafe.Pointer) bool
	cfBooleanGetValue         func(uintptr) bool
	cfDictionaryGetValue      func(uintptr, uintptr) uintptr
	cfArrayGetCount           func(uintptr) int64
	cfArrayGetValueAtIndex    func(uintptr, int64) uintptr

	cfNetworkCopySystemProxySettings          func() uintptr
	cfNetworkCopyProxiesForURL                func(uintptr, uintptr) uintptr
	cfNetworkExecuteProxyAutoConfigurationURL func(uintptr, uintptr, unsafe.Pointer) uintptr

	cfStringTypeID  uintptr
	cfNumberTypeID  uintptr
	cfBooleanTypeID uintptr

	// cfKeys holds process-lifetime CFStringRef dictionary keys; they are
	// intentionally never released.
	cfKeys = make(map[string]uintptr)
)

func initCFNetwork() bool {
	cfOnce.Do(func() {
		coreFoundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil || coreFoundation == 0 {
			return
		}
		cfNetwork, err := purego.Dlopen("/System/Library/Frameworks/CFNetwork.framework/CFNetwork", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil || cfNetwork == 0 {
			return
		}
		register := func(lib uintptr, name string, fn any) bool {
			addr, err := purego.Dlsym(lib, name)
			if err != nil || addr == 0 {
				return false
			}
			purego.RegisterFunc(fn, addr)
			return true
		}
		ok := true
		ok = register(coreFoundation, "CFStringCreateWithCString", &cfStringCreateWithCString) && ok
		ok = register(coreFoundation, "CFURLCreateFromString", &cfURLCreateFromString) && ok
		ok = register(coreFoundation, "CFRelease", &cfRelease) && ok
		ok = register(coreFoundation, "CFGetTypeID", &cfGetTypeID) && ok
		ok = register(coreFoundation, "CFStringGetTypeID", &cfStringGetTypeID) && ok
		ok = register(coreFoundation, "CFNumberGetTypeID", &cfNumberGetTypeID) && ok
		ok = register(coreFoundation, "CFBooleanGetTypeID", &cfBooleanGetTypeID) && ok
		ok = register(coreFoundation, "CFStringGetCStringPtr", &cfStringGetCStringPtr) && ok
		ok = register(coreFoundation, "CFNumberGetValue", &cfNumberGetValue) && ok
		ok = register(coreFoundation, "CFBooleanGetValue", &cfBooleanGetValue) && ok
		ok = register(coreFoundation, "CFDictionaryGetValue", &cfDictionaryGetValue) && ok
		ok = register(coreFoundation, "CFArrayGetCount", &cfArrayGetCount) && ok
		ok = register(coreFoundation, "CFArrayGetValueAtIndex", &cfArrayGetValueAtIndex) && ok
		ok = register(cfNetwork, "CFNetworkCopySystemProxySettings", &cfNetworkCopySystemProxySettings) && ok
		ok = register(cfNetwork, "CFNetworkCopyProxiesForURL", &cfNetworkCopyProxiesForURL) && ok
		ok = register(cfNetwork, "CFNetworkExecuteProxyAutoConfigurationURL", &cfNetworkExecuteProxyAutoConfigurationURL) && ok
		if !ok {
			return
		}
		cfStringTypeID = cfStringGetTypeID()
		cfNumberTypeID = cfNumberGetTypeID()
		cfBooleanTypeID = cfBooleanGetTypeID()
		for _, name := range []string{
			"HTTPEnable", "HTTPSEnable", "ProxyAutoConfigEnable",
			"ProxyAutoConfigURLString", "ExceptionsList",
			"kCFProxyTypeKey", "kCFProxyHostKey", "kCFProxyPortKey",
		} {
			key := cfMakeString(name)
			if key == 0 {
				return
			}
			cfKeys[name] = key
		}
		cfAvailable = true
	})
	return cfAvailable
}

func cfMakeString(s string) uintptr {
	buf := append([]byte(s), 0)
	return cfStringCreateWithCString(0, unsafe.Pointer(&buf[0]), cfStringEncodingUTF8)
}

func cfMakeURL(raw string) uintptr {
	if strings.TrimSpace(raw) == "" {
		return 0
	}
	str := cfMakeString(raw)
	if str == 0 {
		return 0
	}
	defer cfRelease(str)
	return cfURLCreateFromString(0, str, 0)
}

func cfStringValue(v uintptr) string {
	if v == 0 || cfGetTypeID(v) != cfStringTypeID {
		return ""
	}
	return cfStringGetCStringPtr(v, cfStringEncodingUTF8)
}

func cfDictValue(dict uintptr, keyName string) uintptr {
	key, ok := cfKeys[keyName]
	if dict == 0 || !ok || key == 0 {
		return 0
	}
	return cfDictionaryGetValue(dict, key)
}

func cfDictString(dict uintptr, keyName string) string {
	return cfStringValue(cfDictValue(dict, keyName))
}

func cfDictBool(dict uintptr, keyName string) bool {
	v := cfDictValue(dict, keyName)
	if v == 0 || cfGetTypeID(v) != cfBooleanTypeID {
		return false
	}
	return cfBooleanGetValue(v)
}

func cfDictInt(dict uintptr, keyName string) int {
	v := cfDictValue(dict, keyName)
	if v == 0 || cfGetTypeID(v) != cfNumberTypeID {
		return 0
	}
	var n int64
	if !cfNumberGetValue(v, cfNumberLongLongType, unsafe.Pointer(&n)) {
		return 0
	}
	return int(n)
}

func cfArrayStrings(arr uintptr) []string {
	if arr == 0 {
		return nil
	}
	count := cfArrayGetCount(arr)
	out := make([]string, 0, count)
	for i := int64(0); i < count; i++ {
		if s := cfStringValue(cfArrayGetValueAtIndex(arr, i)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// platformSystemProxy reads the macOS system proxy settings via CFNetwork,
// the same source browsers use. It returns (nil, nil) for a direct
// connection (no proxy configured, host in the exceptions list, or a PAC
// result of DIRECT) and never fails an update just because proxy discovery
// did not work.
func platformSystemProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil || !initCFNetwork() {
		return nil, nil
	}
	target := cfMakeURL(req.URL.String())
	if target == 0 {
		return nil, nil
	}
	defer cfRelease(target)

	settings := cfNetworkCopySystemProxySettings()
	if settings == 0 {
		return nil, nil
	}
	defer cfRelease(settings)

	if hostBypassed(req.URL.Hostname(), cfArrayStrings(cfDictValue(settings, "ExceptionsList"))) {
		return nil, nil
	}

	var proxies uintptr
	if cfDictBool(settings, "ProxyAutoConfigEnable") {
		if pac := cfMakeURL(cfDictString(settings, "ProxyAutoConfigURLString")); pac != 0 {
			proxies = cfNetworkExecuteProxyAutoConfigurationURL(pac, target, nil)
			cfRelease(pac)
		}
	}
	if proxies == 0 {
		proxies = cfNetworkCopyProxiesForURL(target, settings)
	}
	if proxies == 0 {
		return nil, nil
	}
	defer cfRelease(proxies)

	if cfArrayGetCount(proxies) == 0 {
		return nil, nil
	}
	first := cfArrayGetValueAtIndex(proxies, 0)
	if first == 0 {
		return nil, nil
	}
	return proxyURLFromCFDict(first)
}

func proxyURLFromCFDict(dict uintptr) (*url.URL, error) {
	var scheme string
	switch cfDictString(dict, "kCFProxyTypeKey") {
	case "kCFProxyTypeHTTP":
		scheme = "http"
	case "kCFProxyTypeHTTPS":
		scheme = "https"
	case "kCFProxyTypeSOCKS":
		scheme = "socks5"
	default:
		// DIRECT / kCFProxyTypeNone: connect directly.
		return nil, nil
	}
	host := cfDictString(dict, "kCFProxyHostKey")
	if host == "" {
		return nil, nil
	}
	port := cfDictInt(dict, "kCFProxyPortKey")
	return &url.URL{Scheme: scheme, Host: net.JoinHostPort(host, strconv.Itoa(port))}, nil
}
