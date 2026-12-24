//go:build e2e

package e2e_test

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func writeE2EAppResourceFile(t *testing.T, path string, mod time.Time, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func e2eWeChatPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: 40, G: uint8(80 + 20*x), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func e2eWeChatV2Dat(t *testing.T, aesKey, payload []byte, prefixLen int, xorKey byte) []byte {
	t.Helper()
	if prefixLen >= len(payload) {
		prefixLen = len(payload) - 1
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
		t.Fatal(err)
	}
	cipherText := make([]byte, len(padded))
	for i := 0; i < len(padded); i += 16 {
		block.Encrypt(cipherText[i:i+16], padded[i:i+16])
	}
	header := make([]byte, 15)
	copy(header[:6], []byte{0x07, 0x08, 0x56, 0x32, 0x08, 0x07})
	binary.LittleEndian.PutUint32(header[6:10], uint32(prefixLen))
	binary.LittleEndian.PutUint32(header[10:14], uint32(len(tail)))
	header[14] = 1
	out := append(header, cipherText...)
	for _, b := range tail {
		out = append(out, b^xorKey)
	}
	return out
}

// TestE2EAppResourcesWeChatReadOnlyView drives the real sidebar WeChat virtual
// view on macOS and Windows with a realistic on-disk WeChat layout,
// including V2 .dat decryption via local kvcomm key derivation.
func TestE2EAppResourcesWeChatReadOnlyView(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("App Resources currently targets macOS and Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))

	now := time.Now()
	container := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data")
	root := filepath.Join(container, "Documents", "xwechat_files")
	var kvDir string
	if runtime.GOOS == "windows" {
		root = filepath.Join(home, "Documents", "xwechat_files")
		kvDir = filepath.Join(home, "AppData", "Roaming", "Tencent", "xwechat", "net", "kvcomm")
	} else {
		kvDir = filepath.Join(container, "Documents", "app_data", "net", "kvcomm")
	}
	if err := os.MkdirAll(kvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kvDir, "key_123456_999_ready.statistic"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	acct := filepath.Join(root, "wxid_e2e_1234")
	reportPath := filepath.Join(acct, "msg", "file", "2026-12", "report.pdf")
	encryptedPath := filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img", "secret.dat")
	decodablePath := filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img", "photo.dat")
	writeE2EAppResourceFile(t, reportPath, now.Add(-time.Hour), "pdf")
	writeE2EAppResourceFile(t, encryptedPath, now.Add(-2*time.Hour), "not-a-valid-dat")
	writeE2EAppResourceFile(t, filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img", "secret_t.dat"), now, "thumb")
	writeE2EAppResourceFile(t, filepath.Join(acct, "db_storage", "message.db"), now, "db")
	sum := md5.Sum([]byte("123456wxid_e2e"))
	aesKey := []byte(hex.EncodeToString(sum[:])[:16])
	writeE2EAppResourceFile(t, decodablePath, now.Add(-90*time.Minute), string(e2eWeChatV2Dat(t, aesKey, e2eWeChatPNG(t), 64, byte(123456&0xff))))

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{home}
	cfg.FavoritesInitialized = true
	cfg.AppResourcesEnabled = map[string]bool{"wechat": true}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             filepath.Join(t.TempDir(), "e2e.db"),
		IdentityDir:        t.TempDir(),
		DisableWatcher:     true,
		DeferIndexing:      true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	defer eng.Close()

	app := mainwin.NewAppForWindowTarget(eng, mainwin.NewAppResourceWindowTarget())
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, want := range []string{"微信", "report.pdf", "secret.dat", "photo.png", "暂不支持预览", "全部"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in WeChat resources view, got texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("应用资源") {
		t.Fatalf("sidebar should show WeChat directly without an App Resources level: %q", tt.Texts())
	}
	if tt.HasText("secret_t.dat") || tt.HasText("message.db") || tt.HasText("photo.dat") {
		t.Fatalf("excluded/decoded WeChat internals leaked into view: %q", tt.Texts())
	}

	// Read-only context menu: copy available, edit/destructive actions absent.
	if err := tt.RightClick("report.pdf"); err != nil {
		t.Fatalf("right click resource: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	joined := strings.Join(menu, "\n")
	for _, unwanted := range []string{"剪切", "重命名", "压缩至", "移至废纸篓"} {
		if strings.Contains(joined, unwanted) {
			t.Fatalf("read-only resource menu must not expose %q: %v", unwanted, menu)
		}
	}
	if !strings.Contains(joined, "复制") {
		t.Fatalf("expected copy action in resource menu, got %v", menu)
	}
	tt.CloseMenu()
	tt.Frame()

	// Type filter dropdown: open the compact capsule, then choose 文件 / 图片.
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("open filter dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click("文件"); err != nil {
		t.Fatalf("choose 文件 filter: %v", err)
	}
	tt.Frame()
	if tt.HasText("photo.png") || tt.HasText("secret.dat") {
		t.Fatalf("files filter should hide images: %q", tt.Texts())
	}
	if err := tt.Click("文件"); err != nil {
		t.Fatalf("reopen filter dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click("图片"); err != nil {
		t.Fatalf("choose 图片 filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("photo.png") || !tt.HasText("secret.dat") || tt.HasText("report.pdf") {
		t.Fatalf("images filter should show decoded and encrypted images: %q", tt.Texts())
	}
}
