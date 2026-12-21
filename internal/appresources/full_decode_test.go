package appresources

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWXGFHEVCStreamPartitionExtraction(t *testing.T) {
	payload := make([]byte, 64)
	copy(payload, []byte("wxgf"))
	payload[4] = 8
	// First (smaller) partition.
	stream1 := []byte{0x00, 0x00, 0x00, 0x01, 0x40, 0x01, 0x11, 0x22}
	payload[8], payload[9], payload[10], payload[11] = 0, 0, 0, byte(len(stream1))
	copy(payload[12:], stream1)
	// Second (larger) partition; must be selected.
	off := 24
	stream2 := bytes.Repeat([]byte{0x33}, 20)
	stream2[0], stream2[1], stream2[2], stream2[3] = 0, 0, 0, 1
	stream2[4], stream2[5] = 0x40, 0x01
	payload[off-4], payload[off-3], payload[off-2], payload[off-1] = 0, 0, 0, byte(len(stream2))
	copy(payload[off:], stream2)
	stream, _, _, err := wxgfHEVCStream(payload)
	if err != nil {
		t.Fatalf("wxgfHEVCStream: %v", err)
	}
	if !bytes.Equal(stream, stream2) {
		t.Fatalf("selected partition = %x, want %x", stream, stream2)
	}
	if _, _, _, err := wxgfHEVCStream([]byte("not-wxgf-data")); err == nil {
		t.Fatal("expected invalid wxgf error")
	}
	if _, err := transmuxHEVCToMP4([]byte{0, 0, 0, 1, 0x40, 0x01}); err == nil {
		t.Fatal("expected missing parameter sets error")
	}
}

func TestDecodeWXGFFullImageLazyCacheAndUpgrade(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	container := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
	writeKVCommStatistic(t, filepath.Join(container, "Documents", "app_data", "net", "kvcomm"), 123456)
	root := filepath.Join(container, "Documents", "xwechat_files")
	acct := filepath.Join(root, "wxid_lazy_abcd")
	imgDir := filepath.Join(acct, "msg", "attach", "chat1", "2026-12", "Img")
	key := testV2AESKey(123456, "wxid_lazy")
	xorKey := byte(123456 & 0xff)
	fullPath := filepath.Join(imgDir, "lazy.dat")
	writeTestFile(t, fullPath, now, string(makeTestAESContainer(wechatV2Magic, key, testWXGFPayload(), 64, xorKey)))
	writeTestFile(t, filepath.Join(imgDir, "lazy_t.dat"), now, string(makeTestAESContainer(wechatV2Magic, key, testPNG, 64, xorKey)))

	opts := Options{Platform: "darwin", HomeDir: home, CacheDir: t.TempDir()}
	res := Scan(context.Background(), opts, Detect(opts))
	if len(res.Items) != 1 || !res.Items[0].ThumbnailOnly {
		t.Fatalf("initial scan = %+v", res.Items)
	}
	item := res.Items[0]
	if item.AccountID != "wxid_lazy_abcd" {
		t.Fatalf("item AccountID = %q", item.AccountID)
	}

	origDecoder := decodeWXGFFullStreamFn
	t.Cleanup(func() { decodeWXGFFullStreamFn = origDecoder })
	calls := 0
	decodeWXGFFullStreamFn = func(ctx context.Context, opts Options, stream []byte, width, height int) ([]byte, string, error) {
		calls++
		if len(stream) == 0 {
			t.Fatal("empty HEVC stream passed to decoder")
		}
		return testPNG, "png", nil
	}
	fullContent, ext, err := DecodeWXGFFullImage(context.Background(), opts, item.Path, item.AccountID, item.Size, item.ModTime)
	if err != nil {
		t.Fatalf("DecodeWXGFFullImage: %v", err)
	}
	if ext != "png" || calls != 1 {
		t.Fatalf("ext=%q calls=%d", ext, calls)
	}
	got, err := os.ReadFile(fullContent)
	if err != nil || !bytes.Equal(got, testPNG) {
		t.Fatalf("full cache bytes mismatch: len=%d err=%v", len(got), err)
	}
	if item, ok := itemRecover(t, res, item.Path); !ok || !item.ThumbnailOnly {
		t.Fatalf("original scan item mutated: %+v", item)
	}
	// Cached decode does not invoke the decoder again.
	if cached, cachedExt, ok := CachedFullImagePath(opts, item.Path, item.Size, item.ModTime); !ok || cached != fullContent || cachedExt != "png" {
		t.Fatalf("cached full lookup = %q %q %v", cached, cachedExt, ok)
	}
	if fullContent2, _, err := DecodeWXGFFullImage(context.Background(), opts, item.Path, item.AccountID, item.Size, item.ModTime); err != nil || fullContent2 != fullContent || calls != 1 {
		t.Fatalf("second decode = %q err=%v calls=%d", fullContent2, err, calls)
	}
	// A subsequent scan picks up the full cache entry over the thumbnail fallback.
	res2 := Scan(context.Background(), opts, Detect(opts))
	if len(res2.Items) != 1 {
		t.Fatalf("rescan items = %+v", res2.Items)
	}
	up := res2.Items[0]
	if up.ThumbnailOnly || !up.Decoded || up.Ext != "png" || up.ContentPath != fullContent {
		t.Fatalf("rescan did not upgrade to full cache: %+v", up)
	}

	// Decoder failure leaves the thumbnail fallback and writes no full cache.
	otherHome := t.TempDir()
	writeKVCommStatistic(t, filepath.Join(otherHome, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "app_data", "net", "kvcomm"), 123456)
	otherRoot := filepath.Join(otherHome, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files")
	otherAcct := filepath.Join(otherRoot, "wxid_lazy_abcd")
	otherImg := filepath.Join(otherAcct, "msg", "attach", "chat1", "2026-12", "Img")
	otherFull := filepath.Join(otherImg, "lazy.dat")
	writeTestFile(t, otherFull, now, string(makeTestAESContainer(wechatV2Magic, key, testWXGFPayload(), 64, xorKey)))
	writeTestFile(t, filepath.Join(otherImg, "lazy_t.dat"), now, string(makeTestAESContainer(wechatV2Magic, key, testPNG, 64, xorKey)))
	opts2 := Options{Platform: "darwin", HomeDir: otherHome, CacheDir: t.TempDir()}
	res3 := Scan(context.Background(), opts2, Detect(opts2))
	decodeWXGFFullStreamFn = func(context.Context, Options, []byte, int, int) ([]byte, string, error) {
		return nil, "", os.ErrInvalid
	}
	if _, _, err := DecodeWXGFFullImage(context.Background(), opts2, res3.Items[0].Path, res3.Items[0].AccountID, res3.Items[0].Size, res3.Items[0].ModTime); err == nil {
		t.Fatal("expected decode failure")
	}
	if _, _, ok := CachedFullImagePath(opts2, res3.Items[0].Path, res3.Items[0].Size, res3.Items[0].ModTime); ok {
		t.Fatal("failed decode must not write full cache")
	}
}

func itemRecover(t *testing.T, res ScanResult, path string) (Item, bool) {
	t.Helper()
	for _, it := range res.Items {
		if it.Path == path {
			return it, true
		}
	}
	return Item{}, false
}
