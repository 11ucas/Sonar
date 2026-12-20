//go:build e2e

package e2e_test

import (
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

// TestE2EAppResourcesWeChatReadOnlyView drives the real App Resources → WeChat
// virtual view on macOS and Windows with a realistic on-disk WeChat layout.
func TestE2EAppResourcesWeChatReadOnlyView(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("App Resources currently targets macOS and Windows")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	now := time.Now()
	root := filepath.Join(home, "Library", "Containers", "com.tencent.xinWeChat", "Data", "Documents", "xwechat_files")
	if runtime.GOOS == "windows" {
		root = filepath.Join(home, "Documents", "xwechat_files")
	}
	acct := filepath.Join(root, "wxid_e2e_1234")
	reportPath := filepath.Join(acct, "msg", "file", "2026-12", "report.pdf")
	encryptedPath := filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img", "secret.dat")
	writeE2EAppResourceFile(t, reportPath, now.Add(-time.Hour), "pdf")
	writeE2EAppResourceFile(t, encryptedPath, now.Add(-2*time.Hour), "dat")
	writeE2EAppResourceFile(t, filepath.Join(acct, "msg", "attach", "chat", "2026-12", "Img", "secret_t.dat"), now, "thumb")
	writeE2EAppResourceFile(t, filepath.Join(acct, "db_storage", "message.db"), now, "db")

	cfg := config.Default()
	cfg.Language = i18n.LangZH
	cfg.IndexRoots = []string{home}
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

	for _, want := range []string{"应用资源", "微信", "report.pdf", "secret.dat", "暂不支持预览", "全部", "文件", "图片", "视频"} {
		if !tt.HasText(want) {
			t.Fatalf("expected %q in App Resources → WeChat view, got texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("secret_t.dat") || tt.HasText("message.db") {
		t.Fatalf("excluded WeChat internals leaked into view: %q", tt.Texts())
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

	// Type filter switches to the encrypted image and keeps the unsupported badge.
	if err := tt.Click("文件"); err != nil {
		t.Fatalf("click 文件 filter: %v", err)
	}
	tt.Frame()
	if tt.HasText("secret.dat") {
		t.Fatalf("files filter should hide encrypted image: %q", tt.Texts())
	}
	if err := tt.Click("图片"); err != nil {
		t.Fatalf("click 图片 filter: %v", err)
	}
	tt.Frame()
	if !tt.HasText("secret.dat") || tt.HasText("report.pdf") {
		t.Fatalf("images filter should show only encrypted image: %q", tt.Texts())
	}
}
