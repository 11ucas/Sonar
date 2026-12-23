package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/egoist/mygo/ui"
)

func newSpaceTestApp(t *testing.T, lang string) (*App, *engine.Engine, string, time.Time) {
	t.Helper()
	home := t.TempDir()
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{home}
	cfg.FavoritesInitialized = true
	cfg.Favorites = nil
	eng, err := engine.New(cfg, engine.Options{
		DBPath:             ":memory:",
		IdentityDir:        t.TempDir(),
		UserPluginsDir:     t.TempDir(),
		DisableWatcher:     true,
		DisableConnect:     true,
		DisableRemoteHosts: true,
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	eng.Space.SetClock(func() time.Time { return now })
	app := NewApp(eng, home)
	t.Cleanup(func() { app.Close() })
	return app, eng, home, now
}

func TestSidebarSpaceRowOpensWindowAndSpaceViewGroupsByAdjacentGaps(t *testing.T) {
	app, eng, home, now := newSpaceTestApp(t, "zh-CN")
	aPath := filepath.Join(home, "a.txt")
	bPath := filepath.Join(home, "b.txt")
	cPath := filepath.Join(home, "c.txt")
	for _, p := range []string{aPath, bPath, cPath} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if _, err := eng.Space.AddRefs(ctx, []spacepkg.Ref{{HostID: provider.LocalHostID, Path: aPath, Name: "a.txt"}}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(4 * time.Minute)
	eng.Space.SetClock(func() time.Time { return now })
	if _, err := eng.Space.AddRefs(ctx, []spacepkg.Ref{{HostID: provider.LocalHostID, Path: bPath, Name: "b.txt"}}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Minute)
	eng.Space.SetClock(func() time.Time { return now })
	if _, err := eng.Space.AddRefs(ctx, []spacepkg.Ref{{HostID: provider.LocalHostID, Path: cPath, Name: "c.txt"}}); err != nil {
		t.Fatal(err)
	}

	opened := 0
	app.SetOpenSpaceWindowHandler(func() { opened++ })
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("暂存空间") {
		t.Fatal("sidebar should show Sonar Space row")
	}
	if err := tt.Click("暂存空间"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if opened != 1 {
		t.Fatalf("sidebar click opened %d, want 1", opened)
	}

	// Fallback path (no window handler) loads Space into the current tab.
	app.SetOpenSpaceWindowHandler(nil)
	app.requestOpenSpaceWindow()
	tt.Frame()
	tab := app.curTab()
	if !tab.spaceView() {
		t.Fatal("expected Space view")
	}
	if len(tab.SpaceGroups) != 2 {
		t.Fatalf("groups = %d, want 2", len(tab.SpaceGroups))
	}
	if len(tab.SpaceGroups[0].Items) != 1 || len(tab.SpaceGroups[1].Items) != 2 {
		t.Fatalf("group sizes = %d,%d, want 1,2", len(tab.SpaceGroups[0].Items), len(tab.SpaceGroups[1].Items))
	}
	if !tt.HasText("c.txt") || !tt.HasText("a.txt") || !tt.HasText("1 项") || !tt.HasText("2 项") {
		t.Fatal("expected grouped Space entries and counts in view")
	}
}

func TestSpaceToggleAndCrossWindowSharedClipboard(t *testing.T) {
	app1, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	src := filepath.Join(home, "note.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent := provider.Entry{HostID: provider.LocalHostID, Path: src, Name: "note.txt"}
	app1.toggleSpaceForEntries([]provider.Entry{ent})
	items, _ := eng.Space.List(context.Background())
	if len(items) != 1 {
		t.Fatalf("staged items = %d, want 1", len(items))
	}
	app1.toggleSpaceForEntries([]provider.Entry{ent})
	items, _ = eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("staged items after remove = %d, want 0", len(items))
	}

	// Add again, then cut from the Space view and paste in a second window.
	app1.toggleSpaceForEntries([]provider.Entry{ent})
	app1.loadSpaceInternal(app1.curTab())
	items, _ = eng.Space.List(context.Background())
	if len(items) != 1 {
		t.Fatalf("staged items = %d, want 1", len(items))
	}
	app1.copySpaceItemsToClipboard(items, true)

	dstDir := t.TempDir()
	app2 := NewApp(eng, dstDir)
	t.Cleanup(func() { app2.Close() })
	app2.pasteClipboardInDir(app2.curTab(), dstDir)
	waitLocalJobsForTest(t, app2)
	got, err := os.ReadFile(filepath.Join(dstDir, "note.txt"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("pasted file = %q, %v", string(got), err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("cut should remove source, err=%v", err)
	}
	items, _ = eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("cut from Space should remove staged item, got %d", len(items))
	}
	if !app2.clipboardEmpty() {
		t.Fatal("clipboard should be empty after successful cut paste")
	}
}

func TestSpaceMenuOffersRemoveFromSpace(t *testing.T) {
	app, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	src := filepath.Join(home, "menu.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent := provider.Entry{HostID: provider.LocalHostID, Path: src, Name: "menu.txt"}
	app.toggleSpaceForEntries([]provider.Entry{ent})
	app.loadSpaceInternal(app.curTab())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	// Open context menu on the Space row and verify actions are present.
	if err := tt.RightClick("menu.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"打开", "复制", "剪切", "移动到…", "发送到…", "压缩到暂存空间", "从暂存区移出", "删除"} {
		if !tt.HasText(want) {
			t.Fatalf("Space context menu missing %q", want)
		}
	}
	items, _ := eng.Space.List(context.Background())
	app.removeSpaceItems(items)
	items, _ = eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("remove left %d items", len(items))
	}
}

func TestDecodeSonarDragRefsAndAlreadyStagedHandler(t *testing.T) {
	raw := encodeSonarDragPayload(DragPayload{
		HostID: "ssh-dev",
		Paths:  []string{"/home/dev/report.pdf", " "},
		IsDir:  false,
	})
	refs, ok := DecodeSonarDragRefs(raw)
	if !ok || len(refs) != 1 {
		t.Fatalf("DecodeSonarDragRefs = %+v, %v", refs, ok)
	}
	if refs[0].HostID != "ssh-dev" || refs[0].Path != "/home/dev/report.pdf" || refs[0].Name != "report.pdf" {
		t.Fatalf("unexpected decoded ref: %+v", refs[0])
	}
	if _, ok := DecodeSonarDragRefs([]byte("invalid")); ok {
		t.Fatal("expected invalid payload to fail decode")
	}

	app, _, home, _ := newSpaceTestApp(t, "zh-CN")
	notified := make(chan struct{}, 2)
	app.SetSpaceAlreadyStagedHandler(func() { notified <- struct{}{} })
	src := filepath.Join(home, "dup.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ref := spacepkg.Ref{HostID: provider.LocalHostID, Path: src, Name: "dup.txt"}
	app.addSpaceRefs([]spacepkg.Ref{ref})
	app.addSpaceRefs([]spacepkg.Ref{ref})
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("expected already-staged callback on duplicate add")
	}
}
