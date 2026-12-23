//go:build darwin

package updater

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	cfStringEncodingUTF8 uint32 = 0x08000100 // kCFStringEncodingUTF8
	cfNumberLongLongType int64  = 11         // kCFNumberLongLongType

	pacFetchTimeout  = 5 * time.Second
	pacScriptMaxSize = 1 << 20
	pacCacheTTL      = 30 * time.Second
)

// CFNetwork / CoreFoundation entry points, resolved lazily via purego.
// All CF types are pointers (uintptr here); borrowed references obtained
// from dictionaries/arrays must not be released.
var (
	cfOnce      sync.Once
	cfAvailable bool

	cfStringCreateWithCString         func(uintptr, unsafe.Pointer, uint32) uintptr
	cfStringGetLength                 func(uintptr) int64
	cfStringGetMaximumSizeForEncoding func(int64, uint32) int64
	cfStringGetCString                func(uintptr, unsafe.Pointer, int64, uint32) bool
	cfURLCreateWithString             func(uintptr, uintptr, uintptr) uintptr
	cfURLGetString                    func(uintptr) uintptr
	cfRelease                         func(uintptr)
	cfGetTypeID                       func(uintptr) uintptr
	cfStringGetTypeID                 func() uintptr
	cfNumberGetTypeID                 func() uintptr
	cfBooleanGetTypeID                func() uintptr
	cfURLGetTypeID                    func() uintptr
	cfNumberGetValue                  func(uintptr, int64, unsafe.Pointer) bool
	cfBooleanGetValue                 func(uintptr) bool
	cfDictionaryGetValue              func(uintptr, uintptr) uintptr
	cfArrayGetCount                   func(uintptr) int64
	cfArrayGetValueAtIndex            func(uintptr, int64) uintptr

	cfNetworkCopySystemProxySettings               func() uintptr
	cfNetworkCopyProxiesForURL                     func(uintptr, uintptr) uintptr
	cfNetworkCopyProxiesForAutoConfigurationScript func(uintptr, uintptr, unsafe.Pointer) uintptr

	cfStringTypeID  uintptr
	cfNumberTypeID  uintptr
	cfBooleanTypeID uintptr
	cfURLTypeID     uintptr

	// cfKeys holds process-lifetime CFStringRef dictionary keys; they are
	// intentionally never released.
	cfKeys = make(map[string]uintptr)

	// cfProxyTypes holds the canonical CFProxyType string values exported by
	// CFNetwork.framework.
	cfProxyTypeNone   string
	cfProxyTypeHTTP   string
	cfProxyTypeHTTPS  string
	cfProxyTypeSOCKS  string
	cfProxyTypePACURL string
	cfProxyTypePACJS  string

	pacCacheMu    sync.Mutex
	pacCacheURL   string
	pacCacheBody  string
	pacCacheUntil time.Time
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
		loadCFStringConst := func(lib uintptr, symbol string) uintptr {
			addr, err := purego.Dlsym(lib, symbol)
			if err != nil || addr == 0 {
				return 0
			}
			return *(*uintptr)(unsafe.Pointer(addr))
		}

		ok := true
		ok = register(coreFoundation, "CFStringCreateWithCString", &cfStringCreateWithCString) && ok
		ok = register(coreFoundation, "CFStringGetLength", &cfStringGetLength) && ok
		ok = register(coreFoundation, "CFStringGetMaximumSizeForEncoding", &cfStringGetMaximumSizeForEncoding) && ok
		ok = register(coreFoundation, "CFStringGetCString", &cfStringGetCString) && ok
		ok = register(coreFoundation, "CFURLCreateWithString", &cfURLCreateWithString) && ok
		ok = register(coreFoundation, "CFURLGetString", &cfURLGetString) && ok
		ok = register(coreFoundation, "CFRelease", &cfRelease) && ok
		ok = register(coreFoundation, "CFGetTypeID", &cfGetTypeID) && ok
		ok = register(coreFoundation, "CFStringGetTypeID", &cfStringGetTypeID) && ok
		ok = register(coreFoundation, "CFNumberGetTypeID", &cfNumberGetTypeID) && ok
		ok = register(coreFoundation, "CFBooleanGetTypeID", &cfBooleanGetTypeID) && ok
		ok = register(coreFoundation, "CFURLGetTypeID", &cfURLGetTypeID) && ok
		ok = register(coreFoundation, "CFNumberGetValue", &cfNumberGetValue) && ok
		ok = register(coreFoundation, "CFBooleanGetValue", &cfBooleanGetValue) && ok
		ok = register(coreFoundation, "CFDictionaryGetValue", &cfDictionaryGetValue) && ok
		ok = register(coreFoundation, "CFArrayGetCount", &cfArrayGetCount) && ok
		ok = register(coreFoundation, "CFArrayGetValueAtIndex", &cfArrayGetValueAtIndex) && ok
		ok = register(cfNetwork, "CFNetworkCopySystemProxySettings", &cfNetworkCopySystemProxySettings) && ok
		ok = register(cfNetwork, "CFNetworkCopyProxiesForURL", &cfNetworkCopyProxiesForURL) && ok
		ok = register(cfNetwork, "CFNetworkCopyProxiesForAutoConfigurationScript", &cfNetworkCopyProxiesForAutoConfigurationScript) && ok
		if !ok {
			return
		}
		cfStringTypeID = cfStringGetTypeID()
		cfNumberTypeID = cfNumberGetTypeID()
		cfBooleanTypeID = cfBooleanGetTypeID()
		cfURLTypeID = cfURLGetTypeID()

		// Load Apple's exported CFStringRef dictionary keys directly from CFNetwork
		// so key names cannot drift from the OS framework.
		for _, sym := range []string{
			"kCFProxyTypeKey",
			"kCFProxyHostNameKey",
			"kCFProxyPortNumberKey",
			"kCFProxyAutoConfigurationURLKey",
			"kCFProxyAutoConfigurationJavaScriptKey",
			"kCFProxyUsernameKey",
			"kCFProxyPasswordKey",
		} {
			key := loadCFStringConst(cfNetwork, sym)
			if key == 0 {
				return
			}
			cfKeys[sym] = key
		}
		for _, name := range []string{
			"HTTPEnable", "HTTPSEnable", "SOCKSEnable",
			"ProxyAutoConfigEnable", "ProxyAutoConfigURLString", "ExceptionsList",
		} {
			key := cfMakeString(name)
			if key == 0 {
				return
			}
			cfKeys[name] = key
		}

		cfProxyTypeNone = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeNone"))
		cfProxyTypeHTTP = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeHTTP"))
		cfProxyTypeHTTPS = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeHTTPS"))
		cfProxyTypeSOCKS = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeSOCKS"))
		cfProxyTypePACURL = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeAutoConfigurationURL"))
		cfProxyTypePACJS = cfStringValue(loadCFStringConst(cfNetwork, "kCFProxyTypeAutoConfigurationJavaScript"))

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
	return cfURLCreateWithString(0, str, 0)
}

func cfStringValue(v uintptr) string {
	if v == 0 || cfGetTypeID(v) != cfStringTypeID {
		return ""
	}
	n := cfStringGetLength(v)
	if n <= 0 {
		return ""
	}
	maxSize := cfStringGetMaximumSizeForEncoding(n, cfStringEncodingUTF8) + 1
	if maxSize <= 1 {
		return ""
	}
	buf := make([]byte, maxSize)
	if !cfStringGetCString(v, unsafe.Pointer(&buf[0]), maxSize, cfStringEncodingUTF8) {
		return ""
	}
	if idx := bytes.IndexByte(buf, 0); idx >= 0 {
		return string(buf[:idx])
	}
	return string(buf)
}

func cfURLOrStringValue(v uintptr) string {
	if v == 0 {
		return ""
	}
	switch cfGetTypeID(v) {
	case cfStringTypeID:
		return cfStringValue(v)
	case cfURLTypeID:
		return cfStringValue(cfURLGetString(v))
	default:
		return ""
	}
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

// cfDictBool reads a boolean flag from a CFNetwork/SystemConfiguration
// dictionary. macOS stores flags such as HTTPEnable and ProxyAutoConfigEnable
// as CFNumber (0/1) rather than CFBoolean, so both types are accepted.
func cfDictBool(dict uintptr, keyName string) bool {
	v := cfDictValue(dict, keyName)
	if v == 0 {
		return false
	}
	switch cfGetTypeID(v) {
	case cfBooleanTypeID:
		return cfBooleanGetValue(v)
	case cfNumberTypeID:
		var n int64
		return cfNumberGetValue(v, cfNumberLongLongType, unsafe.Pointer(&n)) && n != 0
	default:
		return false
	}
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
	settings := cfNetworkCopySystemProxySettings()
	if settings == 0 {
		return nil, nil
	}
	defer cfRelease(settings)

	return resolveSystemProxyFromSettings(req.URL, settings), nil
}

func resolveSystemProxyFromSettings(targetURL *url.URL, settings uintptr) *url.URL {
	if targetURL == nil || settings == 0 {
		return nil
	}
	if hostBypassed(targetURL.Hostname(), cfArrayStrings(cfDictValue(settings, "ExceptionsList"))) {
		return nil
	}
	target := cfMakeURL(targetURL.String())
	if target == 0 {
		return nil
	}
	defer cfRelease(target)

	proxies := cfNetworkCopyProxiesForURL(target, settings)
	if proxies != 0 {
		defer cfRelease(proxies)
		if proxyURL, decided := resolveProxyArray(proxies, target, true); decided {
			return proxyURL
		}
	}

	// Fallback if PAC is enabled in settings but was not returned by
	// CFNetworkCopyProxiesForURL (for example in custom synthetic dicts).
	if cfDictBool(settings, "ProxyAutoConfigEnable") {
		if pacURL := cfDictString(settings, "ProxyAutoConfigURLString"); pacURL != "" {
			if proxyURL, decided := evaluatePACURL(pacURL, target); decided {
				return proxyURL
			}
		}
	}
	return nil
}

// resolveProxyArray inspects an ordered CFArray of proxy dictionaries and
// returns the first actionable proxy decision (either a proxy URL or an
// explicit DIRECT / kCFProxyTypeNone).
func resolveProxyArray(proxies, target uintptr, allowPAC bool) (*url.URL, bool) {
	if proxies == 0 {
		return nil, false
	}
	count := cfArrayGetCount(proxies)
	for i := int64(0); i < count; i++ {
		entry := cfArrayGetValueAtIndex(proxies, i)
		if entry == 0 {
			continue
		}
		proxyType := cfDictString(entry, "kCFProxyTypeKey")
		switch proxyType {
		case cfProxyTypeNone, "kCFProxyTypeNone":
			return nil, true
		case cfProxyTypePACURL, "kCFProxyTypeAutoConfigurationURL":
			if !allowPAC {
				continue
			}
			pacURL := cfURLOrStringValue(cfDictValue(entry, "kCFProxyAutoConfigurationURLKey"))
			if pacURL == "" {
				continue
			}
			if proxyURL, decided := evaluatePACURL(pacURL, target); decided {
				return proxyURL, true
			}
		case cfProxyTypePACJS, "kCFProxyTypeAutoConfigurationJavaScript":
			if !allowPAC {
				continue
			}
			script := cfDictString(entry, "kCFProxyAutoConfigurationJavaScriptKey")
			if script == "" {
				continue
			}
			if proxyURL, decided := evaluatePACScript(script, target); decided {
				return proxyURL, true
			}
		default:
			if proxyURL := proxyURLFromCFDict(entry); proxyURL != nil {
				return proxyURL, true
			}
		}
	}
	return nil, false
}

func evaluatePACURL(rawURL string, target uintptr) (*url.URL, bool) {
	script, ok := fetchPACScript(rawURL)
	if !ok || strings.TrimSpace(script) == "" {
		return nil, false
	}
	return evaluatePACScript(script, target)
}

func evaluatePACScript(script string, target uintptr) (*url.URL, bool) {
	cfScript := cfMakeString(script)
	if cfScript == 0 {
		return nil, false
	}
	defer cfRelease(cfScript)

	var cfErr uintptr
	proxies := cfNetworkCopyProxiesForAutoConfigurationScript(cfScript, target, unsafe.Pointer(&cfErr))
	if cfErr != 0 {
		cfRelease(cfErr)
	}
	if proxies == 0 {
		return nil, false
	}
	defer cfRelease(proxies)
	return resolveProxyArray(proxies, target, false)
}

func fetchPACScript(rawURL string) (string, bool) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return "", false
	}
	now := time.Now()
	pacCacheMu.Lock()
	if pacCacheURL == rawURL && now.Before(pacCacheUntil) {
		body := pacCacheBody
		pacCacheMu.Unlock()
		return body, true
	}
	pacCacheMu.Unlock()

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", false
	}

	var data []byte
	switch strings.ToLower(parsed.Scheme) {
	case "file":
		if parsed.Path == "" {
			return "", false
		}
		data, err = os.ReadFile(parsed.Path)
		if err != nil {
			return "", false
		}
		if len(data) > pacScriptMaxSize {
			data = data[:pacScriptMaxSize]
		}
	case "http", "https":
		// Fetch the PAC file directly without recursively invoking proxy resolution.
		client := &http.Client{
			Transport: &http.Transport{
				Proxy:               nil,
				DialContext:         (&net.Dialer{Timeout: pacFetchTimeout}).DialContext,
				TLSHandshakeTimeout: pacFetchTimeout,
			},
			Timeout: pacFetchTimeout,
		}
		ctx, cancel := context.WithTimeout(context.Background(), pacFetchTimeout)
		defer cancel()
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if reqErr != nil {
			return "", false
		}
		resp, doErr := client.Do(req)
		if doErr != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", false
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, pacScriptMaxSize))
		if err != nil {
			return "", false
		}
	default:
		return "", false
	}

	body := string(data)
	pacCacheMu.Lock()
	pacCacheURL = rawURL
	pacCacheBody = body
	pacCacheUntil = time.Now().Add(pacCacheTTL)
	pacCacheMu.Unlock()
	return body, true
}

func proxyURLFromCFDict(dict uintptr) *url.URL {
	var scheme string
	switch cfDictString(dict, "kCFProxyTypeKey") {
	case cfProxyTypeHTTP, "kCFProxyTypeHTTP", cfProxyTypeHTTPS, "kCFProxyTypeHTTPS":
		// macOS's kCFProxyTypeHTTPS denotes an HTTP CONNECT tunneling proxy for
		// HTTPS requests (e.g. Clash/Surge/Squid), not TLS-to-proxy. Go's
		// http.Transport uses Scheme "http" for HTTP CONNECT proxies.
		scheme = "http"
	case cfProxyTypeSOCKS, "kCFProxyTypeSOCKS":
		scheme = "socks5"
	default:
		return nil
	}
	host := cfDictString(dict, "kCFProxyHostNameKey")
	if host == "" {
		return nil
	}
	port := cfDictInt(dict, "kCFProxyPortNumberKey")
	hostPort := host
	if port > 0 {
		hostPort = net.JoinHostPort(host, strconv.Itoa(port))
	}
	u := &url.URL{Scheme: scheme, Host: hostPort}
	if user := cfDictString(dict, "kCFProxyUsernameKey"); user != "" {
		if pass := cfDictString(dict, "kCFProxyPasswordKey"); pass != "" {
			u.User = url.UserPassword(user, pass)
		} else {
			u.User = url.User(user)
		}
	}
	return u
}
