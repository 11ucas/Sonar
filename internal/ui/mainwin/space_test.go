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
	mygotransfer "github.com/egoist/mygo/transfer"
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

func TestSpacePanelHiddenWhenEmptyThenShowsAndPutBack(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	aPath := filepath.Join(srcDir, "a.txt")
	bPath := filepath.Join(srcDir, "b.txt")
	for _, p := range []string{aPath, bPath} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if tt.HasText("暂存区") {
		t.Fatal("empty staging area must not render the bottom panel")
	}

	if _, err := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{
		{HostID: provider.LocalHostID, Path: aPath, Name: "a.txt"},
		{HostID: provider.LocalHostID, Path: bPath, Name: "b.txt"},
	}); err != nil {
		t.Fatal(err)
	}
	app.reloadSpaceItems()
	tt.Frame()
	for _, want := range []string{"暂存区", "a.txt", "b.txt", "全选", "归位", "全部归位"} {
		if !tt.HasText(want) {
			t.Fatalf("staging panel missing %q", want)
		}
	}

	// Select all then put selected items back: references disappear, files stay.
	if err := tt.Click("全选"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(app.spaceSelected) != 2 {
		t.Fatalf("selected after select-all = %d, want 2", len(app.spaceSelected))
	}
	if !tt.HasText("取消全选") {
		t.Fatal("select-all button should flip to deselect-all")
	}
	if err := tt.Click("归位"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	items, _ := eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("staged after put back = %d, want 0", len(items))
	}
	for _, p := range []string{aPath, bPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("put back must not touch source file %s: %v", p, err)
		}
	}
	if tt.HasText("暂存区") {
		t.Fatal("panel must hide after last staged item is put back")
	}
}

func TestSpacePanelSelectTileAndPutAllBack(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	paths := []string{filepath.Join(srcDir, "one.txt"), filepath.Join(srcDir, "two.txt"), filepath.Join(srcDir, "three.txt")}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	refs := make([]spacepkg.Ref, 0, len(paths))
	for _, p := range paths {
		refs = append(refs, spacepkg.Ref{HostID: provider.LocalHostID, Path: p, Name: filepath.Base(p)})
	}
	_, _ = eng.Space.AddRefs(context.Background(), refs)
	app.reloadSpaceItems()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if err := tt.Click("one.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(app.spaceSelected) != 1 {
		t.Fatalf("selected after tile click = %+v", app.spaceSelected)
	}
	// Cmd-click adds another tile to selection.
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("three.txt"); err != nil {
		tt.HoldModifiers(0)
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	if len(app.spaceSelected) != 2 {
		t.Fatalf("selected after cmd-click = %+v", app.spaceSelected)
	}
	if err := tt.Click("全部归位"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	items, _ := eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("staged after put-all-back = %d, want 0", len(items))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("put all back must not touch source %s: %v", p, err)
		}
	}
}

func TestSpaceDropStripShowsWhenEmptyDuringDrag(t *testing.T) {
	app, _, home, _ := newSpaceTestApp(t, "zh-CN")
	src := filepath.Join(home, "drag-source.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.reloadVisibleTabs()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	rect, ok := tt.Find("drag-source.txt")
	if !ok {
		t.Fatal("source file row not found")
	}
	cx, cy := rect.X+rect.W/2, rect.Y+rect.H/2
	tt.Press(cx, cy)
	tt.Move(cx+20, cy+10)
	tt.Frame()
	if !tt.HasText("拖到此处暂存") {
		t.Fatal("empty staging area should show transient drop target while dragging")
	}
	tt.Release(cx+20, cy+10)
}

func TestStagedDropMovesFileAndRemovesStage(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	_ = os.MkdirAll(srcDir, 0o755)
	_ = os.MkdirAll(dstDir, 0o755)
	src := filepath.Join(srcDir, "move-me.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: src, Name: "move-me.txt"}})
	if err != nil || len(items.Added) != 1 {
		t.Fatalf("add ref: %+v %v", items, err)
	}
	app.reloadSpaceItems()
	app.handleDropToDir(DragPayload{Staged: []StagedDragItem{{
		ID: items.Added[0].ID, HostID: provider.LocalHostID, Path: src, Name: "move-me.txt",
	}}}, provider.LocalHostID, dstDir)
	waitFor(t, func() bool {
		if _, err := os.Stat(filepath.Join(dstDir, "move-me.txt")); err != nil {
			return false
		}
		still, _ := eng.Space.List(context.Background())
		return len(still) == 0
	})
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source should be moved away, err=%v", err)
	}
	got, _ := os.ReadFile(filepath.Join(dstDir, "move-me.txt"))
	if string(got) != "payload" {
		t.Fatalf("moved content = %q", string(got))
	}
}

func TestStagedDropBackToOriginUnstagesOnly(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	_ = os.MkdirAll(srcDir, 0o755)
	src := filepath.Join(srcDir, "here.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, _ := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: src, Name: "here.txt"}})
	app.reloadSpaceItems()
	app.moveStagedDragToDir([]StagedDragItem{{ID: added.Added[0].ID, HostID: provider.LocalHostID, Path: src, Name: "here.txt"}}, provider.LocalHostID, srcDir)
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("same-folder drop must keep file: %v", err)
	}
	still, _ := eng.Space.List(context.Background())
	if len(still) != 0 {
		t.Fatalf("same-folder drop should unstage, left %d", len(still))
	}
}

func TestStagedDropMissingSourceStaysStaged(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	dstDir := t.TempDir()
	missing := filepath.Join(t.TempDir(), "gone.txt")
	added, _ := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: missing, Name: "gone.txt"}})
	app.reloadSpaceItems()
	app.handleDropToDir(DragPayload{Staged: []StagedDragItem{{
		ID: added.Added[0].ID, HostID: provider.LocalHostID, Path: missing, Name: "gone.txt",
	}}}, provider.LocalHostID, dstDir)
	waitFor(t, func() bool { return app.spaceResultOpen || app.statusNote != "" })
	// Give the async operation a moment to settle.
	time.Sleep(50 * time.Millisecond)
	still, _ := eng.Space.List(context.Background())
	if len(still) != 1 {
		t.Fatalf("failed move must keep item staged, got %d", len(still))
	}
}

func TestSpaceToggleFromContextMenuHelpers(t *testing.T) {
	app, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	src := filepath.Join(home, "menu.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent := provider.Entry{HostID: provider.LocalHostID, Path: src, Name: "menu.txt"}
	app.toggleSpaceForEntries([]provider.Entry{ent})
	items, _ := eng.Space.List(context.Background())
	if len(items) != 1 {
		t.Fatalf("staged items = %d, want 1", len(items))
	}
	app.toggleSpaceForEntries([]provider.Entry{ent})
	items, _ = eng.Space.List(context.Background())
	if len(items) != 0 {
		t.Fatalf("staged items after put back = %d, want 0", len(items))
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
	stagedRaw := encodeSonarDragPayload(DragPayload{Staged: []StagedDragItem{{ID: "1", HostID: "ssh-dev", Path: "/a", Name: "a"}}})
	if _, ok := DecodeSonarDragRefs(stagedRaw); ok {
		t.Fatal("staged drag payload must not be decoded as new staging refs")
	}
	d := mygotransfer.New(mygotransfer.NewItem(mygotransfer.Bytes(sonarDragFormat, stagedRaw)))
	if p, ok := decodeSonarDragData(d); !ok || len(p.Staged) != 1 {
		t.Fatalf("decodeSonarDragData staged = %+v, %v", p, ok)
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

func TestSpacePanelMarqueeSelection(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	names := []string{"alpha.txt", "beta.txt", "gamma.txt"}
	refs := make([]spacepkg.Ref, 0, len(names))
	for _, name := range names {
		p := filepath.Join(srcDir, name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, spacepkg.Ref{HostID: provider.LocalHostID, Path: p, Name: name})
	}
	_, _ = eng.Space.AddRefs(context.Background(), refs)
	app.reloadSpaceItems()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	alpha, ok := tt.Find("alpha.txt")
	if !ok {
		t.Fatal("alpha tile not found")
	}
	y := alpha.Y + alpha.H/2
	// Start in blank area to the right of all tiles and drag left across the row.
	tt.Press(1240, y)
	tt.Frame()
	tt.Move(1200, y)
	tt.Frame()
	tt.Move(230, y)
	tt.Frame()
	if len(app.spaceSelected) != 3 {
		t.Fatalf("marquee selected %d, want 3 (%+v)", len(app.spaceSelected), app.spaceSelected)
	}
	tt.Frame()
	if !tt.HasText("取消全选") {
		t.Fatal("marquee selecting all tiles should flip header to deselect-all")
	}
	tt.Release(230, y)
	tt.Frame()
	if len(app.spaceSelected) != 3 {
		t.Fatalf("marquee selection lost on release: %+v", app.spaceSelected)
	}
}

func TestDropFileListRowOntoSpacePanelStages(t *testing.T) {
	app, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	existingDir := t.TempDir()
	existing := filepath.Join(existingDir, "already.txt")
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: existing, Name: "already.txt"}})
	src := filepath.Join(home, "drag-to-panel.txt")
	if err := os.WriteFile(src, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.reloadVisibleTabs()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	rowRect, ok := tt.Find("drag-to-panel.txt")
	if !ok {
		t.Fatal("source row not found")
	}
	// Drag the file row down into the staging panel.
	x, y := rowRect.X+rowRect.W/2, rowRect.Y+rowRect.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x+20, y+10)
	tt.Frame()
	tt.Move(700, 760)
	tt.Frame()
	tt.Release(700, 760)
	tt.Frame()
	waitFor(t, func() bool {
		items, _ := eng.Space.List(context.Background())
		return len(items) == 2
	})
	found := false
	items, _ := eng.Space.List(context.Background())
	for _, it := range items {
		if it.Path == src {
			found = true
		}
	}
	if !found {
		t.Fatalf("dropped file was not staged: %+v", items)
	}
}

func TestDragStagedTileOntoFolderMovesFile(t *testing.T) {
	app, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	srcDir := t.TempDir()
	staged := filepath.Join(srcDir, "tile-move.txt")
	if err := os.WriteFile(staged, []byte("tile payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, _ := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: staged, Name: "tile-move.txt"}})
	destDir := filepath.Join(home, "dest")
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		t.Fatal(err)
	}
	app.reloadSpaceItems()
	app.reloadVisibleTabs()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	tileRect, ok := tt.Find("tile-move.txt")
	if !ok {
		t.Fatal("staged tile not found")
	}
	folderRect, ok := tt.Find("dest")
	if !ok {
		t.Fatal("destination folder row not found")
	}
	tx, ty := tileRect.X+tileRect.W/2, tileRect.Y+tileRect.H/2
	fx, fy := folderRect.X+folderRect.W/2, folderRect.Y+folderRect.H/2
	tt.Press(tx, ty)
	tt.Frame()
	tt.Move(tx-10, ty-10)
	tt.Frame()
	tt.Move(fx, fy)
	tt.Frame()
	tt.Release(fx, fy)
	tt.Frame()
	waitFor(t, func() bool {
		_, err := os.Stat(filepath.Join(destDir, "tile-move.txt"))
		return err == nil
	})
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatalf("source should be moved away, err=%v", err)
	}
	still, _ := eng.Space.List(context.Background())
	if len(still) != 0 || (len(still) == 1 && still[0].ID != added.Added[0].ID) {
		t.Fatalf("staged after drag-out move = %+v", still)
	}
}

func TestExternalFilesDroppedOnSpacePanelStage(t *testing.T) {
	app, eng, _, _ := newSpaceTestApp(t, "zh-CN")
	existingDir := t.TempDir()
	existing := filepath.Join(existingDir, "existing.txt")
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Space.AddRefs(context.Background(), []spacepkg.Ref{{HostID: provider.LocalHostID, Path: existing, Name: "existing.txt"}}); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(t.TempDir(), "from-os.txt")
	if err := os.WriteFile(external, []byte("os payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.Frame()
	if !tt.DropFiles(700, 760, external) {
		t.Fatal("drop onto staging panel was not accepted")
	}
	tt.Frame()
	waitFor(t, func() bool {
		items, _ := eng.Space.List(context.Background())
		return len(items) == 2
	})
	found := false
	items, _ := eng.Space.List(context.Background())
	for _, it := range items {
		if it.Path == external && it.Name == "from-os.txt" && it.HostID == provider.LocalHostID {
			found = true
		}
	}
	if !found {
		t.Fatalf("OS-dropped file not staged: %+v", items)
	}
}

func TestIsStagedDragPayload(t *testing.T) {
	if IsStagedDragPayload(nil) || IsStagedDragPayload([]byte("not-json")) {
		t.Fatal("empty or invalid payload must not count as staged drag")
	}
	normal := encodeSonarDragPayload(DragPayload{HostID: "ssh-dev", Paths: []string{"/a/b.txt"}})
	if IsStagedDragPayload(normal) {
		t.Fatal("normal file drag must not be treated as staged drag")
	}
	staged := encodeSonarDragPayload(DragPayload{Staged: []StagedDragItem{{ID: "1", HostID: "local", Path: "/a/b.txt", Name: "b.txt"}}})
	if !IsStagedDragPayload(staged) {
		t.Fatal("staged drag payload should be detected")
	}
}

func TestDropOnTransientStripStagesFile(t *testing.T) {
	app, eng, home, _ := newSpaceTestApp(t, "zh-CN")
	src := filepath.Join(home, "drag-onto-strip.txt")
	if err := os.WriteFile(src, []byte("strip payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.reloadVisibleTabs()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	rowRect, ok := tt.Find("drag-onto-strip.txt")
	if !ok {
		t.Fatal("source row not found")
	}
	x, y := rowRect.X+rowRect.W/2, rowRect.Y+rowRect.H/2
	tt.Press(x, y)
	tt.Frame()
	tt.Move(x+20, y+10)
	tt.Frame()
	// Drop inside the transient bottom-right staging target (190x38 at right/bottom 14/12).
	tt.Move(1180, 770)
	tt.Frame()
	if !tt.HasText("拖到此处暂存") {
		t.Fatal("transient drop target should be visible while dragging")
	}
	tt.Release(1180, 770)
	tt.Frame()
	waitFor(t, func() bool {
		items, _ := eng.Space.List(context.Background())
		return len(items) == 1 && items[0].Path == src
	})
	tt.Frame()
	if !tt.HasText("暂存区") {
		t.Fatal("staging panel should appear after dropping onto transient target")
	}
}
