//go:build darwin && !ios

package netproxy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

var (
	cfTestOnce sync.Once
	cfTestOK   bool

	cfDictCreateMutable  func(uintptr, int64, uintptr, uintptr) uintptr
	cfDictSetValue       func(uintptr, uintptr, uintptr)
	cfArrayCreateMutable func(uintptr, int64, uintptr) uintptr
	cfArrayAppendValue   func(uintptr, uintptr)
	cfNumberCreate       func(uintptr, int64, unsafe.Pointer) uintptr

	cfTypeDictKeyCallbacks   uintptr
	cfTypeDictValueCallbacks uintptr
	cfTypeArrayCallbacks     uintptr
	cfBoolTrue               uintptr
	cfBoolFalse              uintptr
)

func initCFTestHelpers(t *testing.T) {
	t.Helper()
	if !initCFNetwork() {
		t.Fatal("initCFNetwork() returned false on macOS")
	}
	cfTestOnce.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil || cf == 0 {
			return
		}
		reg := func(name string, fn any) bool {
			addr, err := purego.Dlsym(cf, name)
			if err != nil || addr == 0 {
				return false
			}
			purego.RegisterFunc(fn, addr)
			return true
		}
		sym := func(name string) uintptr {
			addr, err := purego.Dlsym(cf, name)
			if err != nil {
				return 0
			}
			return addr
		}
		ok := true
		ok = reg("CFDictionaryCreateMutable", &cfDictCreateMutable) && ok
		ok = reg("CFDictionarySetValue", &cfDictSetValue) && ok
		ok = reg("CFArrayCreateMutable", &cfArrayCreateMutable) && ok
		ok = reg("CFArrayAppendValue", &cfArrayAppendValue) && ok
		ok = reg("CFNumberCreate", &cfNumberCreate) && ok
		cfTypeDictKeyCallbacks = sym("kCFTypeDictionaryKeyCallBacks")
		cfTypeDictValueCallbacks = sym("kCFTypeDictionaryValueCallBacks")
		cfTypeArrayCallbacks = sym("kCFTypeArrayCallBacks")
		boolTrueAddr := sym("kCFBooleanTrue")
		boolFalseAddr := sym("kCFBooleanFalse")
		if !ok || cfTypeDictKeyCallbacks == 0 || cfTypeDictValueCallbacks == 0 || cfTypeArrayCallbacks == 0 || boolTrueAddr == 0 || boolFalseAddr == 0 {
			return
		}
		cfBoolTrue = *(*uintptr)(unsafe.Pointer(boolTrueAddr))
		cfBoolFalse = *(*uintptr)(unsafe.Pointer(boolFalseAddr))
		cfTestOK = true
	})
	if !cfTestOK {
		t.Fatal("failed to initialize CoreFoundation test helpers")
	}
}

func cfTestMakeNumber(n int64) uintptr {
	return cfNumberCreate(0, cfNumberLongLongType, unsafe.Pointer(&n))
}

func cfTestNewDict() uintptr {
	return cfDictCreateMutable(0, 0, cfTypeDictKeyCallbacks, cfTypeDictValueCallbacks)
}

func cfTestSetString(dict uintptr, key, val string) {
	k := cfMakeString(key)
	v := cfMakeString(val)
	defer cfRelease(k)
	defer cfRelease(v)
	cfDictSetValue(dict, k, v)
}

func cfTestSetNumber(dict uintptr, key string, val int64) {
	k := cfMakeString(key)
	v := cfTestMakeNumber(val)
	defer cfRelease(k)
	defer cfRelease(v)
	cfDictSetValue(dict, k, v)
}

func cfTestSetRef(dict uintptr, key string, val uintptr) {
	k := cfMakeString(key)
	defer cfRelease(k)
	cfDictSetValue(dict, k, val)
}

func TestCFStringValueHandlesASCIIAndUnicode(t *testing.T) {
	initCFTestHelpers(t)

	for _, want := range []string{
		"127.0.0.1",
		"http://127.0.0.1:7897/proxy.pac",
		"代理服务器.local/路径",
	} {
		cfStr := cfMakeString(want)
		if cfStr == 0 {
			t.Fatalf("cfMakeString(%q) returned 0", want)
		}
		got := cfStringValue(cfStr)
		cfRelease(cfStr)
		if got != want {
			t.Errorf("cfStringValue(%q) = %q, want %q", want, got, want)
		}
	}
}

func TestCFDictBoolHandlesCFBooleanAndCFNumber(t *testing.T) {
	initCFTestHelpers(t)

	dict := cfTestNewDict()
	defer cfRelease(dict)

	cfTestSetNumber(dict, "HTTPEnable", 1)
	cfTestSetNumber(dict, "HTTPSEnable", 0)
	cfTestSetRef(dict, "ProxyAutoConfigEnable", cfBoolTrue)
	cfTestSetRef(dict, "SOCKSEnable", cfBoolFalse)

	if !cfDictBool(dict, "HTTPEnable") {
		t.Fatalf("expected CFNumber(1) to be true")
	}
	if cfDictBool(dict, "HTTPSEnable") {
		t.Fatalf("expected CFNumber(0) to be false")
	}
	if !cfDictBool(dict, "ProxyAutoConfigEnable") {
		t.Fatalf("expected kCFBooleanTrue to be true")
	}
	if cfDictBool(dict, "SOCKSEnable") {
		t.Fatalf("expected kCFBooleanFalse to be false")
	}
}

func TestDarwinSystemProxyResolution(t *testing.T) {
	initCFTestHelpers(t)

	mustURL := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}

	t.Run("HTTPS proxy uses http CONNECT scheme and real CF keys", func(t *testing.T) {
		settings := cfTestNewDict()
		defer cfRelease(settings)
		cfTestSetNumber(settings, "HTTPSEnable", 1)
		cfTestSetString(settings, "HTTPSProxy", "127.0.0.1")
		cfTestSetNumber(settings, "HTTPSPort", 7897)

		got := resolveSystemProxyFromSettings(mustURL("https://github.com/11ucas/Sonar/releases/latest"), settings)
		if got == nil {
			t.Fatalf("expected HTTPS system proxy, got nil")
		}
		if got.String() != "http://127.0.0.1:7897" {
			t.Fatalf("proxy URL = %q, want %q", got.String(), "http://127.0.0.1:7897")
		}
	})

	t.Run("SOCKS proxy resolves to socks5 scheme", func(t *testing.T) {
		settings := cfTestNewDict()
		defer cfRelease(settings)
		cfTestSetNumber(settings, "SOCKSEnable", 1)
		cfTestSetString(settings, "SOCKSProxy", "127.0.0.1")
		cfTestSetNumber(settings, "SOCKSPort", 7898)

		got := resolveSystemProxyFromSettings(mustURL("https://github.com/11ucas/Sonar/releases/latest"), settings)
		if got == nil {
			t.Fatalf("expected SOCKS system proxy, got nil")
		}
		if got.String() != "socks5://127.0.0.1:7898" {
			t.Fatalf("proxy URL = %q, want %q", got.String(), "socks5://127.0.0.1:7898")
		}
	})

	t.Run("ExceptionsList bypasses proxy", func(t *testing.T) {
		settings := cfTestNewDict()
		defer cfRelease(settings)
		cfTestSetNumber(settings, "HTTPSEnable", 1)
		cfTestSetString(settings, "HTTPSProxy", "127.0.0.1")
		cfTestSetNumber(settings, "HTTPSPort", 7897)

		arr := cfArrayCreateMutable(0, 0, cfTypeArrayCallbacks)
		defer cfRelease(arr)
		ex := cfMakeString("*.internal.test")
		defer cfRelease(ex)
		cfArrayAppendValue(arr, ex)
		cfTestSetRef(settings, "ExceptionsList", arr)

		if got := resolveSystemProxyFromSettings(mustURL("https://api.internal.test/v1"), settings); got != nil {
			t.Fatalf("expected bypassed host to return nil, got %v", got)
		}
	})

	t.Run("PAC URL with CFNumber ProxyAutoConfigEnable resolves synchronously", func(t *testing.T) {
		pacSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
			fmt.Fprint(w, `function FindProxyForURL(url, host) {
				if (host == "github.com") {
					return "PROXY 127.0.0.1:7897";
				}
				return "DIRECT";
			}`)
		}))
		defer pacSrv.Close()

		settings := cfTestNewDict()
		defer cfRelease(settings)
		cfTestSetNumber(settings, "ProxyAutoConfigEnable", 1)
		cfTestSetString(settings, "ProxyAutoConfigURLString", pacSrv.URL+"/proxy.pac")

		got := resolveSystemProxyFromSettings(mustURL("https://github.com/11ucas/Sonar/releases/download/v0.4.9/Sonar.zip"), settings)
		if got == nil || got.String() != "http://127.0.0.1:7897" {
			t.Fatalf("expected PAC proxy http://127.0.0.1:7897 for github.com, got %v", got)
		}

		direct := resolveSystemProxyFromSettings(mustURL("https://example.com/"), settings)
		if direct != nil {
			t.Fatalf("expected DIRECT (nil) for example.com, got %v", direct)
		}
	})
}
