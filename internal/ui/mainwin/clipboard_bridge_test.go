package mainwin

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	spacepkg "github.com/11ucas/sonar/internal/space"
	"github.com/11ucas/sonar/internal/systemclipboard"
	"github.com/egoist/mygo/ui"
)

type fakeSystemClipboard struct {
	mu        sync.Mutex
	snapshot  systemclipboard.Snapshot
	serial    int64
	writes    int
	clears    int
	lastWrite systemclipboard.Snapshot
}

func (f *fakeSystemClipboard) Supported() bool { return true }

func (f *fakeSystemClipboard) Read() (systemclipboard.Observation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return systemclipboard.Observation{Snapshot: systemclipboard.Snapshot{Paths: append([]string(nil), f.snapshot.Paths...), Cut: f.snapshot.Cut}, Serial: f.serial}, nil
}

func (f *fakeSystemClipboard) Serial() (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.serial, nil
}

func (f *fakeSystemClipboard) Write(paths []string, cut bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serial++
	f.writes++
	f.snapshot = systemclipboard.Snapshot{Paths: append([]string(nil), paths...), Cut: cut}
	f.lastWrite = systemclipboard.Snapshot{Paths: append([]string(nil), paths...), Cut: cut}
	return nil
}

func (f *fakeSystemClipboard) Clear() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serial++
	f.clears++
	f.snapshot = systemclipboard.Snapshot{}
	return nil
}

func (f *fakeSystemClipboard) SetExternal(paths []string, cut bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serial++
	f.snapshot = systemclipboard.Snapshot{Paths: append([]string(nil), paths...), Cut: cut}
}

func (f *fakeSystemClipboard) Snapshot() systemclipboard.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return systemclipboard.Snapshot{Paths: append([]string(nil), f.snapshot.Paths...), Cut: f.snapshot.Cut}
}

func (f *fakeSystemClipboard) WriteCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.writes
}

func (f *fakeSystemClipboard) ClearCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clears
}

func newSystemClipboardTestApp(t *testing.T, lang, startDir string) (*App, *engine.Engine, *fakeSystemClipboard, *systemclipboard.Bridge) {
	t.Helper()
	cfg := config.Default()
	cfg.Language = lang
	cfg.IndexRoots = []string{startDir}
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
	fake := &fakeSystemClipboard{}
	bridge := systemclipboard.NewBridge(fake, eng.Clipboard)
	eng.SystemClipboard = bridge
	unsub := bridge.Subscribe(nil)
	app := NewApp(eng, startDir)
	t.Cleanup(func() {
		app.Close()
		unsub()
		bridge.Close()
		_ = eng.Close()
	})
	return app, eng, fake, bridge
}

func TestSystemClipboardCopyWritesLocalOnly(t *testing.T) {
	root := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, root)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "alpha.txt")
	if err := os.WriteFile(src, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	ent := provider.Entry{HostID: provider.LocalHostID, Path: src, Name: "alpha.txt"}

	app.copyEntriesToClipboard(app.curTab(), []provider.Entry{ent}, false)
	snap := fake.Snapshot()
	if fake.WriteCount() != 1 || len(snap.Paths) != 1 || snap.Paths[0] != src || snap.Cut {
		t.Fatalf("copy system snapshot = %+v writes=%d", snap, fake.WriteCount())
	}

	app.copyEntriesToClipboard(app.curTab(), []provider.Entry{ent}, true)
	snap = fake.Snapshot()
	if fake.WriteCount() != 2 || len(snap.Paths) != 1 || snap.Paths[0] != src || !snap.Cut {
		t.Fatalf("cut system snapshot = %+v writes=%d", snap, fake.WriteCount())
	}
	if items, cut := app.ensureClipboard().Snapshot(); len(items) != 1 || items[0].Path != src || !cut {
		t.Fatalf("internal clipboard = %+v cut=%v", items, cut)
	}

	// A remote entry stays in the in-app clipboard and must not touch the OS clipboard.
	remote := provider.Entry{HostID: provider.HostID("ssh-demo"), Path: "/srv/remote.txt", Name: "remote.txt"}
	app.copyEntriesToClipboard(app.curTab(), []provider.Entry{remote}, false)
	if fake.WriteCount() != 2 {
		t.Fatalf("remote copy wrote OS clipboard, writes=%d", fake.WriteCount())
	}
	if got := fake.Snapshot(); len(got.Paths) != 1 || got.Paths[0] != src || !got.Cut {
		t.Fatalf("remote copy disturbed OS clipboard: %+v", got)
	}
	items, cut := app.ensureClipboard().Snapshot()
	if len(items) != 1 || items[0].HostID != remote.HostID || items[0].Path != remote.Path || cut {
		t.Fatalf("internal remote clipboard = %+v cut=%v", items, cut)
	}
}

func TestSystemClipboardPasteExternalFilesCopyAndCut(t *testing.T) {
	target := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, target)
	srcDir := t.TempDir()
	file := filepath.Join(srcDir, "from-finder.txt")
	if err := os.WriteFile(file, []byte("from finder"), 0o644); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(srcDir, "资料")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "child.txt"), []byte("child"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.SetExternal([]string{file, folder}, false)
	app.pasteClipboardInDir(app.curTab(), target)
	waitLocalJobsForTest(t, app)

	if data, err := os.ReadFile(filepath.Join(target, "from-finder.txt")); err != nil || string(data) != "from finder" {
		t.Fatalf("copied file = %q, %v", string(data), err)
	}
	if data, err := os.ReadFile(filepath.Join(target, "资料", "child.txt")); err != nil || string(data) != "child" {
		t.Fatalf("copied folder child = %q, %v", string(data), err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("source file should remain after copy: %v", err)
	}
	if app.statusNote != app.tf("note.pasted_items", 2) {
		t.Fatalf("statusNote = %q", app.statusNote)
	}
	if app.clipboardEmpty() {
		t.Fatal("paste should remain available after copying from the system clipboard")
	}

	// Cut from Finder / Explorer moves the file and clears the OS clipboard.
	cutSrc := filepath.Join(srcDir, "move-me.txt")
	if err := os.WriteFile(cutSrc, []byte("move"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.SetExternal([]string{cutSrc}, true)
	app.pasteClipboardInDir(app.curTab(), target)
	waitLocalJobsForTest(t, app)
	if data, err := os.ReadFile(filepath.Join(target, "move-me.txt")); err != nil || string(data) != "move" {
		t.Fatalf("moved file = %q, %v", string(data), err)
	}
	if _, err := os.Stat(cutSrc); !os.IsNotExist(err) {
		t.Fatalf("cut source should be moved, stat err=%v", err)
	}
	if app.statusNote != app.tf("note.moved_items", 1) {
		t.Fatalf("cut statusNote = %q", app.statusNote)
	}
	if snap := fake.Snapshot(); len(snap.Paths) != 0 || snap.Cut {
		t.Fatalf("cut paste should clear system clipboard, got %+v", snap)
	}
	if fake.ClearCount() != 1 {
		t.Fatalf("clears = %d, want 1", fake.ClearCount())
	}
	if !app.clipboardEmpty() {
		t.Fatal("clipboard should be empty after cut paste")
	}
}

func TestSystemClipboardExternalChangeSupersedesInternal(t *testing.T) {
	target := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangZH, target)
	srcDir := t.TempDir()
	local := filepath.Join(srcDir, "sonar.txt")
	external := filepath.Join(srcDir, "finder.txt")
	if err := os.WriteFile(local, []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(external, []byte("external"), 0o644); err != nil {
		t.Fatal(err)
	}

	app.copyEntriesToClipboard(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: local, Name: "sonar.txt"}}, false)
	fake.SetExternal([]string{external}, false)
	app.pasteClipboardInDir(app.curTab(), target)
	waitLocalJobsForTest(t, app)

	if data, err := os.ReadFile(filepath.Join(target, "finder.txt")); err != nil || string(data) != "external" {
		t.Fatalf("expected external file pasted, got %q, %v", string(data), err)
	}
	if _, err := os.Stat(filepath.Join(target, "sonar.txt")); !os.IsNotExist(err) {
		t.Fatalf("stale internal file should not be pasted, stat err=%v", err)
	}
	if !app.ensureClipboard().Empty() {
		t.Fatal("external change should clear stale internal clipboard")
	}

	// External non-file clipboard clears paste availability.
	fake.SetExternal(nil, false)
	if !app.clipboardEmpty() {
		t.Fatal("paste should be disabled when system clipboard has no files")
	}
}

func TestSystemClipboardInternalCutPasteClearsOwnedSystemClipboard(t *testing.T) {
	target := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, target)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "cut-src.txt")
	if err := os.WriteFile(src, []byte("cut"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.copyEntriesToClipboard(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: src, Name: "cut-src.txt"}}, true)
	if snap := fake.Snapshot(); len(snap.Paths) != 1 || !snap.Cut {
		t.Fatalf("system snapshot = %+v", snap)
	}
	app.pasteClipboardInDir(app.curTab(), target)
	waitLocalJobsForTest(t, app)
	if _, err := os.Stat(filepath.Join(target, "cut-src.txt")); err != nil {
		t.Fatalf("cut paste failed: %v", err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("cut source still exists, err=%v", err)
	}
	if snap := fake.Snapshot(); len(snap.Paths) != 0 || snap.Cut {
		t.Fatalf("OS clipboard should be cleared after internal cut paste, got %+v", snap)
	}
	if fake.ClearCount() != 1 {
		t.Fatalf("clears = %d, want 1", fake.ClearCount())
	}
	if !app.clipboardEmpty() {
		t.Fatal("clipboard should be empty after cut paste")
	}
}

func TestSystemClipboardLocalFilesDegradeOnRemoteAndS3Views(t *testing.T) {
	root := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangZH, root)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "local.txt")
	if err := os.WriteFile(src, []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.SetExternal([]string{src}, false)
	wantMsg := app.t("note.system_clipboard_local_only")
	wantTitle := app.t("dialog.paste_local_only_title")

	for _, tab := range []*Tab{
		{HostID: provider.HostID("ssh-demo"), Dir: "/srv"},
		{HostID: provider.HostID("s3-demo"), Dir: "bucket"},
	} {
		app.pasteClipboardInDir(tab, tab.Dir)
		if app.statusNote != wantMsg {
			t.Fatalf("host %s statusNote = %q, want %q", tab.HostID, app.statusNote, wantMsg)
		}
		req := app.currentConfirm()
		if req == nil || req.title != wantTitle || req.message != wantMsg || req.cancel != "" {
			t.Fatalf("host %s notice = %+v", tab.HostID, req)
		}
		app.resolveConfirm(req, true)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("degraded paste must not touch source: %v", err)
	}
	if fake.ClearCount() != 0 {
		t.Fatalf("degraded paste cleared clipboard, clears=%d", fake.ClearCount())
	}
}

func TestSystemClipboardSpaceLocalCopyMirrorsToOS(t *testing.T) {
	root := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, root)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "staged.txt")
	if err := os.WriteFile(src, []byte("staged"), 0o644); err != nil {
		t.Fatal(err)
	}
	item := spacepkg.Item{ID: "local-staged", HostID: provider.LocalHostID, Path: src, Name: "staged.txt", Kind: spacepkg.KindRef}
	app.copySpaceItemsToClipboard([]spacepkg.Item{item}, false)
	snap := fake.Snapshot()
	if len(snap.Paths) != 1 || snap.Paths[0] != src || snap.Cut {
		t.Fatalf("space local copy system snapshot = %+v", snap)
	}
	remote := spacepkg.Item{ID: "remote-item", HostID: provider.HostID("ssh-demo"), Path: "/srv/r", Name: "r", Kind: spacepkg.KindRef}
	app.copySpaceItemsToClipboard([]spacepkg.Item{remote}, false)
	if fake.WriteCount() != 1 {
		t.Fatalf("remote space copy wrote OS clipboard, writes=%d", fake.WriteCount())
	}
}

func TestSystemClipboardNoticeModalRendersAndDismisses(t *testing.T) {
	root := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, root)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "local.txt")
	if err := os.WriteFile(src, []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake.SetExternal([]string{src}, false)
	target := &Tab{HostID: provider.HostID("s3-demo"), Dir: "bucket"}
	app.pasteClipboardInDir(target, target.Dir)

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.t("dialog.paste_local_only_title")) || !tt.HasText(app.t("note.system_clipboard_local_only")) {
		t.Fatal("notice modal title/message not rendered")
	}
	if tt.HasText(app.t("dialog.cancel")) {
		t.Fatal("notice modal must not render a cancel button")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if req := app.currentConfirm(); req != nil {
		t.Fatalf("notice not dismissed: %+v", req)
	}
}

func TestSystemClipboardDirectoryMenuPasteEnabled(t *testing.T) {
	target := t.TempDir()
	app, _, fake, _ := newSystemClipboardTestApp(t, i18n.LangEN, target)
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "menu-paste.txt")
	if err := os.WriteFile(src, []byte("menu"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !app.clipboardEmpty() {
		t.Fatal("clipboard should start empty")
	}
	fake.SetExternal([]string{src}, false)
	if app.clipboardEmpty() {
		t.Fatal("system clipboard files should enable paste")
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tt.RightClickAt(700, 560)
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.paste")); err != nil {
		t.Fatalf("choose Paste from directory menu: %v", err)
	}
	tt.Frame()
	waitLocalJobsForTest(t, app)
	if data, err := os.ReadFile(filepath.Join(target, "menu-paste.txt")); err != nil || string(data) != "menu" {
		t.Fatalf("pasted via menu = %q, %v", string(data), err)
	}
}
