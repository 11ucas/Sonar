package mainwin

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func encodeUTF16Test(s string, order binary.ByteOrder, withBOM bool) []byte {
	u16 := utf16.Encode([]rune(s))
	var buf bytes.Buffer
	if withBOM {
		if order == binary.BigEndian {
			buf.Write([]byte{0xFE, 0xFF})
		} else {
			buf.Write([]byte{0xFF, 0xFE})
		}
	}
	var pair [2]byte
	for _, v := range u16 {
		order.PutUint16(pair[:], v)
		buf.Write(pair[:])
	}
	return buf.Bytes()
}

// buildTestBinaryPlist encodes a minimal bplist00 containing ASCII/UTF-16BE strings and nested map[string]any dicts.
func buildTestBinaryPlist(tb testing.TB, root any) []byte {
	tb.Helper()
	var objs [][]byte
	var addObj func(v any) int
	addObj = func(v any) int {
		switch val := v.(type) {
		case string:
			isASCII := true
			for i := 0; i < len(val); i++ {
				if val[i] >= 0x80 {
					isASCII = false
					break
				}
			}
			var b bytes.Buffer
			if isASCII {
				writeBPCount(&b, 0x50, len(val))
				b.WriteString(val)
			} else {
				u16 := utf16.Encode([]rune(val))
				writeBPCount(&b, 0x60, len(u16))
				var pair [2]byte
				for _, u := range u16 {
					binary.BigEndian.PutUint16(pair[:], u)
					b.Write(pair[:])
				}
			}
			idx := len(objs)
			objs = append(objs, b.Bytes())
			return idx
		case map[string]any:
			// Reserve slot for dict itself first so topObject == 0.
			idx := len(objs)
			objs = append(objs, nil)
			var keys []int
			var vals []int
			for k, sub := range val {
				keys = append(keys, addObj(k))
				vals = append(vals, addObj(sub))
			}
			var b bytes.Buffer
			writeBPCount(&b, 0xD0, len(keys))
			var ref [2]byte
			for _, kr := range keys {
				binary.BigEndian.PutUint16(ref[:], uint16(kr))
				b.Write(ref[:])
			}
			for _, vr := range vals {
				binary.BigEndian.PutUint16(ref[:], uint16(vr))
				b.Write(ref[:])
			}
			objs[idx] = b.Bytes()
			return idx
		default:
			tb.Fatalf("unsupported test bplist type %T", v)
			return 0
		}
	}

	top := addObj(root)
	var out bytes.Buffer
	out.WriteString("bplist00")
	offsets := make([]uint32, len(objs))
	for i, raw := range objs {
		offsets[i] = uint32(out.Len())
		out.Write(raw)
	}
	offsetTableOffset := uint64(out.Len())
	for _, off := range offsets {
		var p [4]byte
		binary.BigEndian.PutUint32(p[:], off)
		out.Write(p[:])
	}
	var trailer [32]byte
	trailer[6] = 4 // offsetIntSize
	trailer[7] = 2 // objectRefSize
	binary.BigEndian.PutUint64(trailer[8:16], uint64(len(objs)))
	binary.BigEndian.PutUint64(trailer[16:24], uint64(top))
	binary.BigEndian.PutUint64(trailer[24:32], offsetTableOffset)
	out.Write(trailer[:])
	return out.Bytes()
}

func writeBPCount(b *bytes.Buffer, tag byte, count int) {
	if count < 15 {
		b.WriteByte(tag | byte(count))
		return
	}
	b.WriteByte(tag | 0x0F)
	b.WriteByte(0x10) // 1-byte int
	b.WriteByte(byte(count))
}

func TestParseOpenStepStringsFormats(t *testing.T) {
	// 1. UTF-8 with comments, \UXXXX escapes, and unquoted key
	utf8Src := `
/* Localized InfoPlist.strings */
// App display name
"CFBundleDisplayName" = "\U98de\U4e66";
CFBundleName = "Lark";
`
	m := parseInfoPlistStrings([]byte(utf8Src))
	if m["CFBundleDisplayName"] != "飞书" || m["CFBundleName"] != "Lark" {
		t.Fatalf("unexpected UTF-8 strings parse: %+v", m)
	}

	// 2. UTF-16BE with BOM
	u16be := encodeUTF16Test(`"CFBundleDisplayName" = "微信";`, binary.BigEndian, true)
	m = parseInfoPlistStrings(u16be)
	if m["CFBundleDisplayName"] != "微信" {
		t.Fatalf("unexpected UTF-16BE strings parse: %+v", m)
	}

	// 3. UTF-16LE with BOM
	u16le := encodeUTF16Test(`"CFBundleDisplayName" = "豆包";`, binary.LittleEndian, true)
	m = parseInfoPlistStrings(u16le)
	if m["CFBundleDisplayName"] != "豆包" {
		t.Fatalf("unexpected UTF-16LE strings parse: %+v", m)
	}

	// 4. BOM-less UTF-16LE
	u16NoBOM := encodeUTF16Test(`"CFBundleDisplayName" = "钉钉";`, binary.LittleEndian, false)
	m = parseInfoPlistStrings(u16NoBOM)
	if m["CFBundleDisplayName"] != "钉钉" {
		t.Fatalf("unexpected BOM-less UTF-16LE parse: %+v", m)
	}

	// 5. XML plist InfoPlist.strings
	xmlPlist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
  <key>CFBundleDisplayName</key><string>腾讯会议</string>
</dict></plist>`
	m = parseInfoPlistStrings([]byte(xmlPlist))
	if m["CFBundleDisplayName"] != "腾讯会议" {
		t.Fatalf("unexpected XML plist parse: %+v", m)
	}
}

func TestParseBinaryPlistStringsAndLoctable(t *testing.T) {
	// Flat binary InfoPlist.strings
	flat := buildTestBinaryPlist(t, map[string]any{
		"CFBundleDisplayName": "飞书",
		"CFBundleName":        "Lark",
	})
	m := parseInfoPlistStrings(flat)
	if m["CFBundleDisplayName"] != "飞书" || m["CFBundleName"] != "Lark" {
		t.Fatalf("unexpected binary InfoPlist.strings parse: %+v", m)
	}

	// Nested binary InfoPlist.loctable (macOS Ventura+)
	loctable := buildTestBinaryPlist(t, map[string]any{
		"zh_CN": map[string]any{
			"CFBundleDisplayName": "Safari 浏览器",
		},
		"en": map[string]any{
			"CFBundleDisplayName": "Safari",
		},
	})
	if got := extractNameFromLoctable(loctable, []string{"zh_CN", "zh-Hans"}); got != "Safari 浏览器" {
		t.Fatalf("expected 'Safari 浏览器' from loctable, got %q", got)
	}
	if got := extractNameFromLoctable(loctable, []string{"en", "en_US"}); got != "Safari" {
		t.Fatalf("expected 'Safari' from loctable, got %q", got)
	}
}

func TestMacAppLocalizedDisplayNameUIAndFilter(t *testing.T) {
	tmp := t.TempDir()

	// 1. Lark.app with zh-Hans.lproj and en.lproj InfoPlist.strings
	larkApp := filepath.Join(tmp, "Lark.app")
	for rel, content := range map[string][]byte{
		"Contents/Resources/zh-Hans.lproj/InfoPlist.strings": []byte(`"CFBundleDisplayName" = "\U98de\U4e66";`),
		"Contents/Resources/en.lproj/InfoPlist.strings":      []byte(`"CFBundleDisplayName" = "Lark";`),
	} {
		full := filepath.Join(larkApp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 2. Safari.app with InfoPlist.loctable (binary plist)
	safariApp := filepath.Join(tmp, "Safari.app")
	loctablePath := filepath.Join(safariApp, "Contents", "Resources", "InfoPlist.loctable")
	if err := os.MkdirAll(filepath.Dir(loctablePath), 0o755); err != nil {
		t.Fatal(err)
	}
	loctableBytes := buildTestBinaryPlist(t, map[string]any{
		"zh_CN": map[string]any{"CFBundleDisplayName": "Safari 浏览器"},
		"en":    map[string]any{"CFBundleDisplayName": "Safari"},
	})
	if err := os.WriteFile(loctablePath, loctableBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Docker.app with no localization -> falls back to "Docker"
	dockerApp := filepath.Join(tmp, "Docker.app")
	if err := os.MkdirAll(filepath.Join(dockerApp, "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{tmp}
	cfg.Language = i18n.LangZH
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    filepath.Join(t.TempDir(), "id"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := NewApp(eng, tmp)
	defer app.Close()
	app.SetChromePlatform("darwin")
	app.showSidebar = false
	app.setPreviewOpen(false)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)

	// Chinese UI displays localized names without .app suffix across List, Grid, and Tree views.
	for _, mode := range []ViewMode{ViewList, ViewGrid, ViewTree} {
		app.SetViewMode(mode)
		tt.Frame()
		if !tt.HasText("飞书") || !tt.HasText("Safari 浏览器") || !tt.HasText("Docker") {
			t.Fatalf("mode %v: expected localized macOS app names in ZH view (飞书, Safari 浏览器, Docker)", mode)
		}
		if tt.HasText("Docker.app") || tt.HasText("Lark.app") || tt.HasText("Safari.app") {
			t.Fatalf("mode %v: expected .app suffix hidden in macOS file pane", mode)
		}
	}
	app.SetViewMode(ViewList)

	// Preview pane keeps full .app path in metadata while using clean display name in titles.
	app.curTab().SelectedIdx = 0
	app.setPreviewOpen(true)
	app.syncPreview()
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Docker.app") && !tt.HasText("Lark.app") && !tt.HasText("Safari.app") {
		t.Fatalf("expected preview metadata path to preserve full .app filesystem path")
	}
	app.setPreviewOpen(false)

	// Filter matches both localized name ("飞书") and raw filename ("lark").
	tab := app.curTab()
	tab.FilterText = "飞书"
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "Lark.app" {
		t.Fatalf("expected filter '飞书' to match Lark.app, got %+v", tab.Filtered)
	}
	tab.FilterText = "lark"
	app.applyFilterAndSort(tab)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "Lark.app" {
		t.Fatalf("expected filter 'lark' to match Lark.app, got %+v", tab.Filtered)
	}
	tab.FilterText = ""
	app.applyFilterAndSort(tab)

	// Hot-switching language to English updates display names immediately.
	app.SetLanguage(i18n.LangEN)
	tt.Frame()
	if !tt.HasText("Lark") || !tt.HasText("Safari") || !tt.HasText("Docker") {
		t.Fatalf("expected EN macOS app names after SetLanguage(en)")
	}
	if tt.HasText("飞书") || tt.HasText("Safari 浏览器") {
		t.Fatalf("did not expect ZH app names after switching to EN")
	}
}

func TestLinuxDesktopLocalizedDisplayName(t *testing.T) {
	raw := []byte(`
[Desktop Entry]
Type=Application
Name=Files
Name[zh_CN]=文件管理器
Exec=nautilus

[Desktop Action new-window]
Name=New Window
`)
	if got := parseDesktopEntryName(raw, i18n.LangZH); got != "文件管理器" {
		t.Fatalf("expected ZH desktop name '文件管理器', got %q", got)
	}
	if got := parseDesktopEntryName(raw, i18n.LangEN); got != "Files" {
		t.Fatalf("expected EN desktop name 'Files', got %q", got)
	}
}

func TestAppNameCacheWorkerPoolEvictionAndClose(t *testing.T) {
	var notified atomic.Int32
	done := make(chan struct{}, 4)
	cache := newAppNameCache(8, func() {
		notified.Add(1)
		select {
		case done <- struct{}{}:
		default:
		}
	})
	defer cache.Close()

	// Async miss returns fallback immediately, then resolves in worker pool and notifies once.
	k1 := appNameKey{path: "/Applications/Lark.app", modNs: 1, lang: i18n.LangZH, kind: "macapp"}
	if got := cache.Get(k1, "Lark", false, func() string { return "飞书" }); got != "Lark" {
		t.Fatalf("expected instant fallback 'Lark', got %q", got)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for coalesced onReady notification")
	}
	if got := cache.Get(k1, "Lark", false, func() string { return "should-not-run" }); got != "飞书" {
		t.Fatalf("expected cached '飞书', got %q", got)
	}

	// Partial FIFO eviction retains recent entries instead of wiping the entire cache.
	for i := 0; i < 10; i++ {
		k := appNameKey{path: fmt.Sprintf("/Applications/App%d.app", i), modNs: int64(i), lang: i18n.LangZH, kind: "macapp"}
		want := fmt.Sprintf("应用%d", i)
		if got := cache.Get(k, "fallback", true, func() string { return want }); got != want {
			t.Fatalf("unexpected sync resolved value: %q", got)
		}
	}
	// The most recent entry (App9) must remain cached without re-invoking resolveFn.
	lastKey := appNameKey{path: "/Applications/App9.app", modNs: 9, lang: i18n.LangZH, kind: "macapp"}
	called := false
	if got := cache.Get(lastKey, "fallback", true, func() string { called = true; return "recomputed" }); got != "应用9" || called {
		t.Fatalf("expected App9 to stay cached after partial eviction; got=%q called=%v", got, called)
	}

	// Closing cache must be safe and subsequent async Get must return fallback without panicking.
	cache.Close()
	kAfter := appNameKey{path: "/Applications/AfterClose.app", modNs: 99, lang: i18n.LangZH, kind: "macapp"}
	if got := cache.Get(kAfter, "AfterClose", false, func() string { return "ShouldNotRun" }); got != "AfterClose" {
		t.Fatalf("expected fallback after Close, got %q", got)
	}
}

func TestReadFileLimitedSkipsOversizedFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.strings")
	if err := os.WriteFile(p, bytes.Repeat([]byte("a"), 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileLimited(p, 512); err == nil {
		t.Fatalf("expected oversized file to be rejected")
	}
	data, err := readFileLimited(p, 2048)
	if err != nil || len(data) != 1024 {
		t.Fatalf("expected file within limit to succeed, err=%v len=%d", err, len(data))
	}
}

func BenchmarkExtractNameFromLoctable40Locales(b *testing.B) {
	root := make(map[string]any, 42)
	for i := 0; i < 40; i++ {
		loc := fmt.Sprintf("loc_%02d", i)
		root[loc] = map[string]any{
			"CFBundleDisplayName":      fmt.Sprintf("Localized App %d", i),
			"CFBundleName":             fmt.Sprintf("App%d", i),
			"NSHumanReadableCopyright": "Copyright © 2026 Example Corp. All rights reserved.",
		}
	}
	root["zh_CN"] = map[string]any{
		"CFBundleDisplayName":      "Safari 浏览器",
		"CFBundleName":             "Safari",
		"NSHumanReadableCopyright": "版权所有 © 2026 Apple Inc.",
	}
	data := buildTestBinaryPlist(b, root)
	locales := []string{"zh_CN", "zh-Hans", "zh"}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if got := extractNameFromLoctable(data, locales); got != "Safari 浏览器" {
			b.Fatalf("unexpected loctable result: %q", got)
		}
	}
}

func BenchmarkSortEntries1000(b *testing.B) {
	app := &App{
		chromePlatform: "darwin",
		tr:             i18n.New(i18n.LangZH),
		appNames:       newAppNameCache(defaultAppNameCacheCap, nil),
	}
	defer app.appNames.Close()

	base := make([]provider.Entry, 1000)
	for i := range base {
		base[i] = provider.Entry{
			HostID: provider.LocalHostID,
			Path:   fmt.Sprintf("/tmp/file_%04d.txt", 1000-i),
			Name:   fmt.Sprintf("File_%04d.txt", 1000-i),
		}
	}
	buf := make([]provider.Entry, len(base))

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(buf, base)
		app.sortEntries(buf, SortName, false)
	}
}
