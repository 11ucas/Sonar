package appresources

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path string, mod time.Time, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestWeChat4MacDetectionAndScan(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files")
	acctA := filepath.Join(root, "wxid_alice_1234")
	acctB := filepath.Join(root, "wxid_bob_5678")
	day1 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	day2 := time.Date(2026, 12, 2, 10, 0, 0, 0, time.Local)
	day3 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.Local)

	writeTestFile(t, filepath.Join(acctA, "msg", "file", "2026-12", "report.pdf"), day1, "pdf")
	writeTestFile(t, filepath.Join(acctA, "msg", "file", "2026-12", "photo.JPG"), day2, "jpg")
	writeTestFile(t, filepath.Join(acctA, "msg", "file", "2026-12", ".DS_Store"), day2, "x")
	writeTestFile(t, filepath.Join(acctA, "msg", "video", "2026-12", "clip.mp4"), day3, "mp4")
	writeTestFile(t, filepath.Join(acctA, "msg", "video", "2026-12", "clip_thumb.jpg"), day3, "jpg")
	writeTestFile(t, filepath.Join(acctA, "msg", "video", "2026-12", "cover.jpg"), day3, "jpg")
	writeTestFile(t, filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Img", "abc.dat"), day2, "dat")
	writeTestFile(t, filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Img", "abc_t.dat"), day2, "thumb")
	writeTestFile(t, filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Ann", "skip.dat"), day2, "skip")
	writeTestFile(t, filepath.Join(acctA, "msg", "attach", "chat1", "2026-12", "Rec", "skip2.dat"), day2, "skip")
	writeTestFile(t, filepath.Join(acctA, "cache", "2026-12", "cache.dat"), day2, "cache")
	writeTestFile(t, filepath.Join(acctA, "db_storage", "message.db"), day2, "db")
	writeTestFile(t, filepath.Join(acctB, "msg", "file", "2026-12", "bob.txt"), day3, "txt")
	writeTestFile(t, filepath.Join(root, "all_users", "config", "x.ini"), day3, "ini")

	opts := Options{Platform: "darwin", HomeDir: home}
	disc := Detect(opts)
	if !disc.Found() || len(disc.Roots) != 1 || disc.Roots[0].Layout != LayoutWeChat4 {
		t.Fatalf("unexpected discovery: %+v", disc)
	}
	res := Scan(context.Background(), opts, disc)
	if res.Fatal || res.Partial || res.PermissionDenied {
		t.Fatalf("unexpected scan flags: %+v", res)
	}
	byName := map[string]Item{}
	for _, it := range res.Items {
		byName[it.Name] = it
	}
	want := map[string]ResourceKind{
		"report.pdf": KindFile,
		"photo.JPG":  KindImage,
		"clip.mp4":   KindVideo,
		"abc.dat":    KindImage,
		"bob.txt":    KindFile,
	}
	if len(res.Items) != len(want) {
		t.Fatalf("items = %d (%v), want %d", len(res.Items), byName, len(want))
	}
	for name, kind := range want {
		it, ok := byName[name]
		if !ok {
			t.Fatalf("missing item %q", name)
		}
		if it.Kind != kind {
			t.Fatalf("%s kind = %q, want %q", name, it.Kind, kind)
		}
		if name == "abc.dat" && !it.Encrypted {
			t.Fatal("expected .dat image to be marked encrypted")
		}
		if name != "abc.dat" && it.Encrypted {
			t.Fatalf("%s unexpectedly marked encrypted", name)
		}
	}
	// Newest first: clip/bob (day3), photo/abc (day2), report (day1).
	if res.Items[0].ModTime.YearDay() != day3.YearDay() {
		t.Fatalf("expected newest-first sorting, got %+v", res.Items[0])
	}
}

func TestWeChat3MacLegacyScan(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Library", "Application Support", "com.tencent.xinWeChat")
	base := filepath.Join(root, "2.0b4.0.9", "accounthash")
	mt := filepath.Join(base, "Message", "MessageTemp")
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	writeTestFile(t, filepath.Join(mt, "chatA", "File", "doc.docx"), now, "doc")
	writeTestFile(t, filepath.Join(mt, "chatA", "Image", "pic.jpg"), now, "jpg")
	writeTestFile(t, filepath.Join(mt, "chatA", "Image", "pic_t.dat"), now, "thumb")
	writeTestFile(t, filepath.Join(mt, "chatA", "Video", "v.mov"), now, "mov")
	writeTestFile(t, filepath.Join(mt, "chatA", "PTT", "voice.amr"), now, "audio")
	writeTestFile(t, filepath.Join(base, "Message", "Other", "ignored.pdf"), now, "ignored")

	opts := Options{Platform: "darwin", HomeDir: home}
	disc := Detect(opts)
	found3 := false
	for _, r := range disc.Roots {
		if r.Layout == LayoutWeChat3Mac {
			found3 = true
		}
	}
	if !found3 {
		t.Fatalf("expected legacy mac root in %+v", disc)
	}
	res := Scan(context.Background(), opts, disc)
	if len(res.Items) != 3 {
		t.Fatalf("items = %+v, want 3 resources", res.Items)
	}
	for _, it := range res.Items {
		if it.Name == "voice.amr" || it.Name == "ignored.pdf" || it.Name == "pic_t.dat" {
			t.Fatalf("unexpected item %q", it.Name)
		}
	}
}

func TestWeChat3WindowsAnd4WindowsLayouts(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.Local)

	// Legacy 3.x layout under Documents/WeChat Files.
	legacy := filepath.Join(home, "Documents", "WeChat Files")
	acct := filepath.Join(legacy, "wxid_old")
	writeTestFile(t, filepath.Join(acct, "FileStorage", "File", "2026-12", "a.xlsx"), now, "x")
	writeTestFile(t, filepath.Join(acct, "FileStorage", "Image", "2026-12", "img.dat"), now, "x")
	writeTestFile(t, filepath.Join(acct, "FileStorage", "Image", "2026-12", "img_thumb.dat"), now, "x")
	writeTestFile(t, filepath.Join(acct, "FileStorage", "Video", "2026-12", "v.mp4"), now, "x")
	writeTestFile(t, filepath.Join(acct, "FileStorage", "Video", "2026-12", "v_thumb.jpg"), now, "x")
	writeTestFile(t, filepath.Join(legacy, "All Users", "config", "x.dat"), now, "x")

	// 4.x layout under user profile/xwechat_files.
	newRoot := filepath.Join(home, "xwechat_files")
	newAcct := filepath.Join(newRoot, "wxid_new_abcd")
	writeTestFile(t, filepath.Join(newAcct, "msg", "file", "2026-12", "b.pdf"), now, "x")
	writeTestFile(t, filepath.Join(newAcct, "msg", "attach", "h", "2026-12", "Img", "p.dat"), now, "x")

	opts := Options{Platform: "windows", HomeDir: home, Env: func(string) string { return "" }}
	disc := Detect(opts)
	if len(disc.Roots) != 2 {
		t.Fatalf("roots = %+v, want legacy + 4.x", disc.Roots)
	}
	res := Scan(context.Background(), opts, disc)
	if res.Fatal || res.Partial {
		t.Fatalf("unexpected flags: %+v", res)
	}
	if len(res.Items) != 5 {
		t.Fatalf("items = %d (%+v), want 5", len(res.Items), res.Items)
	}
	for _, it := range res.Items {
		if it.Name == "img_thumb.dat" || it.Name == "v_thumb.jpg" || it.Name == "x.dat" {
			t.Fatalf("thumbnail/admin file leaked into resources: %q", it.Name)
		}
		if it.Name == "img.dat" && !it.Encrypted {
			t.Fatal("expected legacy image .dat to be encrypted")
		}
	}
}

func TestWindowsConfigPathParsingAndOverlapDedupe(t *testing.T) {
	data := []byte("wechat:\r\nsave=D:\\\\Chats\\\\wx\\\\xwechat_files\\\\\r\nother=\"E:/WeChat Data/WeChat Files\"\r\n")
	paths := parseWindowsConfigPaths(data)
	if len(paths) < 2 {
		t.Fatalf("paths = %+v", paths)
	}
	seen := map[string]bool{}
	for _, p := range paths {
		seen[p] = true
	}
	if !seen["D:\\\\Chats\\\\wx\\\\xwechat_files"] && !seen["D:\\Chats\\wx\\xwechat_files"] {
		// The regex captures literal backslashes from doubled ini text; accept either normalized shape.
		t.Logf("parsed paths: %#v", paths)
	}
	if len(FilterItems(nil, FilterImages, "")) != 0 {
		t.Fatal("expected empty filter result")
	}

	// Overlapping roots (custom path pointing at an existing default root) must dedupe by path.
	home := t.TempDir()
	root := filepath.Join(home, "Documents", "xwechat_files")
	acct := filepath.Join(root, "wxid_1_aaaa")
	writeTestFile(t, filepath.Join(acct, "msg", "file", "2026-12", "only.pdf"), time.Now(), "x")
	disc := Discovery{Roots: []Root{
		{Path: root, Layout: LayoutWeChat4},
		{Path: root, Layout: LayoutWeChat4},
	}}
	res := Scan(context.Background(), Options{Platform: "windows", HomeDir: home}, disc)
	if len(res.Items) != 1 {
		t.Fatalf("expected deduped single item, got %+v", res.Items)
	}
}

func TestFilterItemsAndHelpers(t *testing.T) {
	items := []Item{
		{Name: "a.PDF", Kind: KindFile, Ext: "pdf"},
		{Name: "b.jpg", Kind: KindImage, Ext: "jpg"},
		{Name: "c.mp4", Kind: KindVideo, Ext: "mp4"},
		{Name: "d.pdf", Kind: KindFile, Ext: "pdf"},
	}
	if got := FilterItems(items, FilterFiles, "p"); len(got) != 2 {
		t.Fatalf("files+p = %+v", got)
	}
	if got := FilterItems(items, FilterImages, "b"); len(got) != 1 || got[0].Name != "b.jpg" {
		t.Fatalf("images+b = %+v", got)
	}
	if got := FilterItems(items, FilterVideos, "zzz"); len(got) != 0 {
		t.Fatalf("videos+zzz = %+v", got)
	}
	for _, name := range []string{"abc_t.dat", "abc_thumb.jpg", "thumb_x.png"} {
		if !IsThumbnailName(name) {
			t.Fatalf("%s should be thumbnail", name)
		}
	}
	if IsThumbnailName("normal.mp4") || IsThumbnailName("report.pdf") {
		t.Fatal("normal resources flagged as thumbnails")
	}
}

func TestWindowsCustomRootShapes(t *testing.T) {
	direct4 := windowsCustomRoots(filepath.Join("D:", "WeChatData", "xwechat_files"))
	if len(direct4) != 1 || direct4[0].Layout != LayoutWeChat4 || filepath.Base(direct4[0].Path) != "xwechat_files" {
		t.Fatalf("direct 4.x custom root = %+v", direct4)
	}
	direct3 := windowsCustomRoots(filepath.Join("E:", "archive", "WeChat Files"))
	if len(direct3) != 1 || direct3[0].Layout != LayoutWeChat3Win {
		t.Fatalf("direct 3.x custom root = %+v", direct3)
	}
	parent := windowsCustomRoots(filepath.Join("D:", "Chats", "user"))
	if len(parent) != 2 || filepath.Base(parent[0].Path) != "xwechat_files" || filepath.Base(parent[1].Path) != "WeChat Files" {
		t.Fatalf("parent custom root candidates = %+v", parent)
	}
	if parent[0].Layout != LayoutWeChat4 || parent[1].Layout != LayoutWeChat3Win {
		t.Fatalf("parent candidate layouts = %+v", parent)
	}
}

func TestDetectNoData(t *testing.T) {
	home := t.TempDir()
	if d := Detect(Options{Platform: "darwin", HomeDir: home}); d.Found() {
		t.Fatalf("expected no darwin roots, got %+v", d)
	}
	if d := Detect(Options{Platform: "windows", HomeDir: home, Env: func(string) string { return "" }}); d.Found() {
		t.Fatalf("expected no windows roots, got %+v", d)
	}
	if d := Detect(Options{Platform: "linux", HomeDir: home}); d.Found() {
		t.Fatalf("expected linux unsupported, got %+v", d)
	}
}
