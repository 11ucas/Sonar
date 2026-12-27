//go:build windows

package netproxy

import (
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const internetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

const (
	winHTTPAccessTypeNamedProxy = 3
	winHTTPAutoProxyConfigURL   = 0x2
)

var (
	winHTTP                = windows.NewLazySystemDLL("winhttp.dll")
	procWinHTTPOpen        = winHTTP.NewProc("WinHttpOpen")
	procWinHTTPSetTimeouts = winHTTP.NewProc("WinHttpSetTimeouts")
	procWinHTTPGetProxyFor = winHTTP.NewProc("WinHttpGetProxyForUrl")
	procWinHTTPCloseHandle = winHTTP.NewProc("WinHttpCloseHandle")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalFree         = kernel32.NewProc("GlobalFree")
)

type winHTTPAutoProxyOptions struct {
	Flags                 uint32
	AutoDetectFlags       uint32
	AutoConfigURL         *uint16
	Reserved              uintptr
	Reserved2             uint32
	AutoLogonIfChallenged int32
}

type winHTTPProxyInfo struct {
	AccessType  uint32
	Proxy       *uint16
	ProxyBypass *uint16
}

const winHTTPAutoProxyCacheTTL = 30 * time.Second

type winHTTPAutoProxyCacheEntry struct {
	proxy   *url.URL
	expires time.Time
}

var winHTTPAutoProxyCache = struct {
	sync.Mutex
	entries map[string]winHTTPAutoProxyCacheEntry
}{entries: make(map[string]winHTTPAutoProxyCacheEntry)}

// SystemProxy reads the current user's Windows Internet Settings. Manual
// proxies apply first; a PAC script URL is resolved through WinHTTP.
func SystemProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	settings := readWindowsProxySettings()
	if settings.Enabled && strings.TrimSpace(settings.Server) != "" {
		return resolveWindowsProxy(req.URL, settings), nil
	}
	if strings.TrimSpace(settings.AutoConfigURL) != "" {
		if hostBypassed(req.URL.Hostname(), splitWindowsProxyOverride(settings.Override)) {
			return nil, nil
		}
		return cachedWinHTTPAutoProxy(req.URL, settings.AutoConfigURL), nil
	}
	return resolveWindowsProxy(req.URL, settings), nil
}

func readWindowsProxySettings() windowsProxySettings {
	var settings windowsProxySettings
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return settings
	}
	defer key.Close()
	if value, _, err := key.GetIntegerValue("ProxyEnable"); err == nil {
		settings.Enabled = value != 0
	}
	if value, _, err := key.GetStringValue("ProxyServer"); err == nil {
		settings.Server = value
	}
	if value, _, err := key.GetStringValue("ProxyOverride"); err == nil {
		settings.Override = value
	}
	if value, _, err := key.GetStringValue("AutoConfigURL"); err == nil {
		settings.AutoConfigURL = value
	}
	return settings
}

func cachedWinHTTPAutoProxy(target *url.URL, autoConfigURL string) *url.URL {
	key := autoConfigURL + "\x00" + target.String()
	now := time.Now()
	winHTTPAutoProxyCache.Lock()
	if entry, ok := winHTTPAutoProxyCache.entries[key]; ok && now.Before(entry.expires) {
		proxy := cloneURL(entry.proxy)
		winHTTPAutoProxyCache.Unlock()
		return proxy
	}
	winHTTPAutoProxyCache.Unlock()

	proxy := winHTTPAutoProxy(target, autoConfigURL)
	winHTTPAutoProxyCache.Lock()
	if len(winHTTPAutoProxyCache.entries) >= 64 {
		clear(winHTTPAutoProxyCache.entries)
	}
	winHTTPAutoProxyCache.entries[key] = winHTTPAutoProxyCacheEntry{proxy: cloneURL(proxy), expires: now.Add(winHTTPAutoProxyCacheTTL)}
	winHTTPAutoProxyCache.Unlock()
	return proxy
}

func cloneURL(u *url.URL) *url.URL {
	if u == nil {
		return nil
	}
	clone := *u
	return &clone
}

func winHTTPAutoProxy(target *url.URL, autoConfigURL string) *url.URL {
	agent, err := windows.UTF16PtrFromString("Sonar")
	if err != nil {
		return nil
	}
	session, _, _ := procWinHTTPOpen.Call(
		uintptr(unsafe.Pointer(agent)),
		1, // WINHTTP_ACCESS_TYPE_NO_PROXY
		0,
		0,
		0,
	)
	if session == 0 {
		return nil
	}
	defer procWinHTTPCloseHandle.Call(session)
	// Bound PAC resolution so an unreachable script host cannot stall pairing.
	procWinHTTPSetTimeouts.Call(session, 2000, 3000, 3000, 3000)

	targetURL, err := windows.UTF16PtrFromString(target.String())
	if err != nil {
		return nil
	}
	configURL, err := windows.UTF16PtrFromString(autoConfigURL)
	if err != nil {
		return nil
	}
	options := winHTTPAutoProxyOptions{
		Flags:                 winHTTPAutoProxyConfigURL,
		AutoConfigURL:         configURL,
		AutoLogonIfChallenged: 1,
	}
	var info winHTTPProxyInfo
	ok, _, _ := procWinHTTPGetProxyFor.Call(
		session,
		uintptr(unsafe.Pointer(targetURL)),
		uintptr(unsafe.Pointer(&options)),
		uintptr(unsafe.Pointer(&info)),
	)
	runtime.KeepAlive(targetURL)
	runtime.KeepAlive(configURL)
	runtime.KeepAlive(options)
	if ok == 0 {
		return nil
	}
	if info.Proxy != nil {
		defer procGlobalFree.Call(uintptr(unsafe.Pointer(info.Proxy)))
	}
	if info.ProxyBypass != nil {
		defer procGlobalFree.Call(uintptr(unsafe.Pointer(info.ProxyBypass)))
	}
	if info.AccessType != winHTTPAccessTypeNamedProxy || info.Proxy == nil {
		return nil
	}
	proxyList := windows.UTF16PtrToString(info.Proxy)
	return windowsProxyURL(proxyList, target.Scheme)
}
