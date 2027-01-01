//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

func TestE2EOpenLocalPathRoutesFolderAndFile(t *testing.T) {
	root := t.TempDir()
	start := filepath.Join(root, "start")
	folder := filepath.Join(root, "项目 目录")
	file := filepath.Join(folder, "说明 文档.txt")
	for _, dir := range []string{start, folder} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, []byte("hello sonar open routing"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	app := mainwin.NewApp(eng, start)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	app.OpenLocalPath(folder)
	tt.Frame()
	if !tt.HasText("说明 文档.txt") {
		t.Fatalf("opening folder did not render its contents: %v", tt.Texts())
	}

	app.OpenLocalPath(file)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("说明 文档.txt") {
		t.Fatalf("opening file did not show parent directory entry: %v", tt.Texts())
	}
	if !tt.HasText("Edit") || !tt.HasText("Wrap lines") {
		t.Fatalf("opening file did not mount the native code preview toolbar: %v", tt.Texts())
	}
}
