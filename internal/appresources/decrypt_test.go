package appresources

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var (
	testJPEG = append(append([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}, []byte("JFIF\x00\x01\x01\x00")...), append(bytes.Repeat([]byte{0xAB}, 120), 0xFF, 0xD9)...)
	testPNG  = append(append([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}, bytes.Repeat([]byte{0x11}, 64)...), []byte{0x00, 0x00, 0x00, 0x00, 'I', 'E', 'N', 'D', 0xAE, 0x42, 0x60, 0x82}...)
)

func testWXGFPayload() []byte {
	// Minimal WXGF header + 4-byte big-endian partition size + HEVC VPS start code.
	stream := append([]byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01}, bytes.Repeat([]byte{0x22}, 80)...)
	payload := make([]byte, 23)
	copy(payload, []byte("wxgf"))
	payload[4] = 19
	binary.BigEndian.PutUint32(payload[19:23], uint32(len(stream)))
	return append(payload, stream...)
}

func testV2AESKey(code uint64, account string) []byte {
	sum := md5.Sum([]byte(formatUint(code) + account))
	return []byte(hex.EncodeToString(sum[:])[:16])
}

func formatUint(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func makeTestAESContainer(magic []byte, aesKey []byte, payload []byte, prefixLen int, xorKey byte) []byte {
	if prefixLen >= len(payload) {
		prefixLen = len(payload) - 1
	}
	if prefixLen < 1 {
		prefixLen = 1
	}
	prefix := append([]byte(nil), payload[:prefixLen]...)
	tail := payload[prefixLen:]
	padLen := 16 - len(prefix)%16
	if padLen == 0 {
		padLen = 16
	}
	padded := append(prefix, bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		panic(err)
	}
	cipherText := make([]byte, len(padded))
	for i := 0; i < len(padded); i += 16 {
		block.Encrypt(cipherText[i:i+16], padded[i:i+16])
	}
	header := make([]byte, 15)
	copy(header[:6], magic)
	binary.LittleEndian.PutUint32(header[6:10], uint32(prefixLen))
	binary.LittleEndian.PutUint32(header[10:14], uint32(len(tail)))
	header[14] = 1
	out := append(header, cipherText...)
	for _, b := range tail {
		out = append(out, b^xorKey)
	}
	return out
}

func writeKVCommStatistic(t *testing.T, dir string, code uint64) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "key_"+formatUint(code)+"_999_ready.statistic")
	if err := os.WriteFile(name, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDecryptV2FromKVCommWithThumbnailAndHD(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	container := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
	writeKVCommStatistic(t, filepath.Join(container, "Documents", "app_data", "net", "kvcomm"), 123456)
	writeKVCommStatistic(t, filepath.Join(container, "Documents", "app_data", "net", "kvcomm"), 0) // ignored
	writeKVCommStatistic(t, filepath.Join(container, "Documents", "app_data", "net", "kvcomm"), 999999)

	root := filepath.Join(container, "Documents", "xwechat_files")
	acct := filepath.Join(root, "wxid_demo_abcd")
	imgDir := filepath.Join(acct, "msg", "attach", "chat1", "2026-12", "Img")
	key := testV2AESKey(123456, "wxid_demo")
	xorKey := byte(123456 & 0xff)
	fullPath := filepath.Join(imgDir, "full.dat")
	thumbPath := filepath.Join(imgDir, "full_t.dat")
	writeTestFile(t, fullPath, now, string(makeTestAESContainer(wechatV2Magic, key, testWXGFPayload(), 64, xorKey)))
	writeTestFile(t, thumbPath, now, string(makeTestAESContainer(wechatV2Magic, key, testPNG, 64, xorKey)))

	hdPath := filepath.Join(imgDir, "withhd.dat")
	writeTestFile(t, hdPath, now, string(makeTestAESContainer(wechatV2Magic, key, testWXGFPayload(), 64, xorKey)))
	writeTestFile(t, filepath.Join(imgDir, "withhd_h.dat"), now, string(makeTestAESContainer(wechatV2Magic, key, testJPEG, 64, xorKey)))
	writeTestFile(t, filepath.Join(imgDir, "withhd_t.dat"), now, string(makeTestAESContainer(wechatV2Magic, key, testPNG, 64, xorKey)))

	directPath := filepath.Join(imgDir, "direct.dat")
	writeTestFile(t, directPath, now, string(makeTestAESContainer(wechatV2Magic, key, testJPEG, 64, xorKey)))

	opts := Options{Platform: "darwin", HomeDir: home, CacheDir: t.TempDir()}
	disc := Detect(opts)
	res := Scan(context.Background(), opts, disc)
	if res.Fatal || res.Partial {
		t.Fatalf("unexpected scan flags: %+v", res)
	}
	bySource := map[string]Item{}
	for _, it := range res.Items {
		bySource[it.Path] = it
	}
	if len(bySource) != 3 {
		t.Fatalf("items=%d sources=%v", len(res.Items), bySource)
	}
	// WXGF without HD falls back to its _t thumbnail and is not listed twice.
	full, ok := bySource[fullPath]
	if !ok || !full.Decoded || !full.ThumbnailOnly || full.Ext != "png" || full.Name != "full.png" {
		t.Fatalf("full item = %+v", full)
	}
	if got, err := os.ReadFile(full.ContentPath); err != nil || !bytes.Equal(got, testPNG) {
		t.Fatalf("cached thumb = %v err=%v", len(got), err)
	}
	if _, ok := bySource[thumbPath]; ok {
		t.Fatal("thumbnail dat must not be listed as a separate resource")
	}
	// WXGF with _h prefers the HD image over the thumbnail.
	withHD := bySource[hdPath]
	if !withHD.Decoded || withHD.ThumbnailOnly || withHD.Ext != "jpg" || withHD.Name != "withhd.jpg" {
		t.Fatalf("withhd item = %+v", withHD)
	}
	if got, err := os.ReadFile(withHD.ContentPath); err != nil || !bytes.Equal(got, testJPEG) {
		t.Fatalf("cached hd = %v err=%v", len(got), err)
	}
	// Direct JPEG V2 decrypts to a full-size preview.
	direct := bySource[directPath]
	if !direct.Decoded || direct.ThumbnailOnly || direct.Ext != "jpg" || direct.Name != "direct.jpg" {
		t.Fatalf("direct item = %+v", direct)
	}
	if got, err := os.ReadFile(direct.ContentPath); err != nil || !bytes.Equal(got, testJPEG) {
		t.Fatalf("cached direct = %v err=%v", len(got), err)
	}
	if _, err := os.Stat(thumbPath); err != nil {
		t.Fatalf("original dat must stay untouched: %v", err)
	}

	// Second scan reuses cache files without changing decoded content.
	res2 := Scan(context.Background(), opts, disc)
	if len(res2.Items) != 3 {
		t.Fatalf("second scan items = %d", len(res2.Items))
	}
	for _, it := range res2.Items {
		if it.Path == fullPath && (it.ContentPath != full.ContentPath || !it.ThumbnailOnly) {
			t.Fatalf("second scan full item = %+v", it)
		}
	}
}

func TestDecryptV2WithoutKVCommFallsBackToEncrypted(t *testing.T) {
	home := t.TempDir()
	now := time.Now()
	root := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files")
	acct := filepath.Join(root, "wxid_nokey_1234")
	imgDir := filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img")
	key := testV2AESKey(777, "wxid_nokey")
	datPath := filepath.Join(imgDir, "nokey.dat")
	writeTestFile(t, datPath, now, string(makeTestAESContainer(wechatV2Magic, key, testJPEG, 64, byte(777&0xff))))

	opts := Options{Platform: "darwin", HomeDir: home, CacheDir: t.TempDir()}
	res := Scan(context.Background(), opts, Detect(opts))
	if len(res.Items) != 1 {
		t.Fatalf("items = %+v", res.Items)
	}
	it := res.Items[0]
	if !it.Encrypted || it.Decoded || it.Path != datPath || it.Ext != "dat" {
		t.Fatalf("expected undecoded encrypted fallback, got %+v", it)
	}
}

func TestDecryptV1AndLegacyXOR(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)

	// WeChat 3.x Windows FileStorage/Image/*.dat using legacy single-byte XOR.
	legacyDir := filepath.Join(home, "Documents", "WeChat Files", "wxid_old", "FileStorage", "Image", "2026-12")
	legacyData := make([]byte, len(testJPEG))
	for i, b := range testJPEG {
		legacyData[i] = b ^ 0x5A
	}
	legacyPath := filepath.Join(legacyDir, "legacy.dat")
	writeTestFile(t, legacyPath, now, string(legacyData))

	// WeChat 4.x transitional V1 container (fixed AES key + inferred tail XOR).
	root4 := filepath.Join(home, "Documents", "xwechat_files")
	v1Dir := filepath.Join(root4, "wxid_v1_abcd", "msg", "attach", "chat", "2026-12", "Img")
	v1Path := filepath.Join(v1Dir, "v1.dat")
	v1Data := makeTestAESContainer(wechatV1Magic, wechatV1AESKey, testJPEG, 128, 0x5A)
	writeTestFile(t, v1Path, now, string(v1Data))

	opts := Options{Platform: "windows", HomeDir: home, CacheDir: t.TempDir(), Env: func(string) string { return "" }}
	res := Scan(context.Background(), opts, Detect(opts))
	if res.Fatal || res.Partial {
		t.Fatalf("flags: %+v", res)
	}
	byPath := map[string]Item{}
	for _, it := range res.Items {
		byPath[it.Path] = it
	}
	for _, src := range []string{legacyPath, v1Path} {
		it, ok := byPath[src]
		if !ok || !it.Decoded || it.Encrypted || it.Ext != "jpg" || it.ThumbnailOnly {
			t.Fatalf("%s item = %+v", filepath.Base(src), it)
		}
		got, err := os.ReadFile(it.ContentPath)
		if err != nil || !bytes.Equal(got, testJPEG) {
			t.Fatalf("%s decoded mismatch: len=%d err=%v", filepath.Base(src), len(got), err)
		}
	}
}

func TestDecryptV2WindowsKVCommDiscovery(t *testing.T) {
	home := t.TempDir()
	appData := t.TempDir()
	now := time.Now()
	writeKVCommStatistic(t, filepath.Join(appData, "Tencent", "xwechat", "net_1", "kvcomm"), 424242)
	root := filepath.Join(home, "Documents", "xwechat_files")
	acct := filepath.Join(root, "wxid_win_5678")
	imgDir := filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img")
	key := testV2AESKey(424242, "wxid_win")
	datPath := filepath.Join(imgDir, "win.dat")
	writeTestFile(t, datPath, now, string(makeTestAESContainer(wechatV2Magic, key, testPNG, 64, byte(424242&0xff))))
	opts := Options{
		Platform: "windows",
		HomeDir:  home,
		Env: func(k string) string {
			if k == "APPDATA" {
				return appData
			}
			return ""
		},
		CacheDir: t.TempDir(),
	}
	res := Scan(context.Background(), opts, Detect(opts))
	if len(res.Items) != 1 || !res.Items[0].Decoded || res.Items[0].Ext != "png" {
		t.Fatalf("windows V2 decode = %+v", res.Items)
	}
}
