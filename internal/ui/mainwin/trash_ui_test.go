package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/locations"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/trash"
	"github.com/egoist/mygo/ui"
)

func TestSidebarWindowsRecycleBinOpensInAppView(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangZH)
	driveC := filepath.Join(t.TempDir(), "driveC")
	if err := os.MkdirAll(driveC, 0o755); err != nil {
		t.Fatal(err)
	}

	app.SetChromePlatform("windows")
	app.platformLocDetectFn = func(string) []locations.Item {
		return []locations.Item{
			{Kind: locations.KindDisk, ID: "win:C:", Label: "System", VolumeTag: "C:", Path: driveC},
			{Kind: locations.KindTrash, ID: "trash", ExternalApp: true},
		}
	}
	app.trashSvcFn = func() *trash.Service {
		return trash.NewService(&trash.WindowsBackend{}, app.eng.Store)
	}
	app.refreshPlatformLocationsSync()

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	for _, want := range []string{"位置与设备", "System (C:)", "回收站"} {
		if !tt.HasText(want) {
			t.Fatalf("expected Windows Locations to contain %q", want)
		}
	}
	if err := tt.Click("回收站"); err != nil {
		t.Fatalf("click 回收站: %v", err)
	}
	tt.Frame()
	if !app.curTab().trashView() {
		t.Fatalf("expected clicking Recycle Bin to open in-app trash view")
	}
	if !tt.HasText("回收站为空") {
		t.Fatalf("expected empty recycle bin view text, got %v", tt.Texts())
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, homeDir, "")
	if app.curTab().trashView() {
		t.Fatalf("expected navigating to directory to exit trash view")
	}
}

func TestMacTrashPutBackLifecycleAndConflict(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangEN)
	origDir := filepath.Join(homeDir, "docs")
	if err := os.MkdirAll(origDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(origDir, "note.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Trash records persist the original path mapping.
	app.trashEntries(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: src, Name: "note.txt"}})
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected source removed, err=%v", err)
	}
	trashed := filepath.Join(trashDir, "note.txt")
	recs, err := app.eng.Store.ListTrashRecords(context.Background())
	if err != nil || len(recs) != 1 || recs[0].OriginalPath != src || recs[0].TrashPath != trashed {
		t.Fatalf("expected persisted trash record for %q, got %+v err=%v", src, recs, err)
	}

	// Open ~/.Trash: entry carries original path and deletion time and shows Put Back menu.
	app.navigateTo(app.curTab(), provider.LocalHostID, trashDir, "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("note.txt") || !tt.HasText(app.tf("trash.origin_prefix", src)) {
		t.Fatalf("expected trash view to show name and original path, texts=%v", tt.Texts())
	}
	if err := tt.RightClick("note.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.put_back")) {
		t.Fatalf("trash context menu missing Put Back: %v", tt.Menu())
	}
	if menuHasLabel(tt.Menu(), app.t("menu.compress_to")) {
		t.Fatalf("trash context menu must not expose Compress to: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.put_back")); err != nil {
		t.Fatalf("choose Put Back: %v", err)
	}
	tt.Frame()
	if data, err := os.ReadFile(src); err != nil || string(data) != "hello" {
		t.Fatalf("expected restored file at %q: %v %q", src, err, string(data))
	}
	if _, err := os.Stat(trashed); !os.IsNotExist(err) {
		t.Fatalf("expected trashed copy removed, err=%v", err)
	}
	if !strings.Contains(app.statusNote, "Put back") || !tt.HasText(app.statusNote) {
		t.Fatalf("expected visible restore feedback, status=%q texts=%v", app.statusNote, tt.Texts())
	}
	if recs, _ := app.eng.Store.ListTrashRecords(context.Background()); len(recs) != 0 {
		t.Fatalf("expected record cleaned after restore, got %+v", recs)
	}

	// Conflict: original name reappears, Put Back renames and never overwrites.
	if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.trashEntries(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: src, Name: "note.txt"}})
	_ = os.WriteFile(src, []byte("occupied"), 0o644)
	app.navigateTo(app.curTab(), provider.LocalHostID, trashDir, "")
	tt.Frame()
	// Reload path since previous list changed; ensure entry selected through UI.
	app.restoreAllTrash(app.curTab())
	tt.Frame()
	if data, _ := os.ReadFile(src); string(data) != "occupied" {
		t.Fatalf("original conflict file was overwritten: %q", string(data))
	}
	restored := filepath.Join(origDir, "note (restored).txt")
	if data, err := os.ReadFile(restored); err != nil || string(data) != "new" {
		t.Fatalf("expected conflict copy at %q: %v %q", restored, err, string(data))
	}
	if !strings.Contains(app.statusNote, "original name was in use") {
		t.Fatalf("expected renamed feedback, got %q", app.statusNote)
	}
}

func TestMacTrashMissingOriginalDirAndUnknownOrigin(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangEN)
	nestedDir := filepath.Join(homeDir, "parent", "child")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(nestedDir, "deep.txt")
	if err := os.WriteFile(src, []byte("deep"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.trashEntries(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: src, Name: "deep.txt"}})
	if err := os.RemoveAll(filepath.Join(homeDir, "parent")); err != nil {
		t.Fatal(err)
	}
	// Unrecorded external item.
	external := filepath.Join(trashDir, "external.txt")
	if err := os.WriteFile(external, []byte("ext"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, trashDir, "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Restore all: recorded item recreates missing parent; external item fails with clear feedback.
	app.restoreAllTrash(app.curTab())
	tt.Frame()
	if data, err := os.ReadFile(src); err != nil || string(data) != "deep" {
		t.Fatalf("expected missing parent recreated and item restored: %v %q", err, string(data))
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("unknown-origin item should remain in trash: %v", err)
	}
	if !strings.Contains(app.statusNote, "failed") || !strings.Contains(app.statusNote, app.t("trash.origin_unknown")) {
		t.Fatalf("expected partial failure feedback, got %q", app.statusNote)
	}
	// Single unknown-origin restore gives explicit message.
	ent := provider.Entry{HostID: provider.LocalHostID, Path: external, Name: "external.txt", Extras: provider.NewEntryExtras(provider.EntryExtras{TrashManaged: true})}
	app.restoreTrashEntries(app.curTab(), []provider.Entry{ent})
	if !strings.Contains(app.statusNote, "original location is unknown") {
		t.Fatalf("expected unknown-origin message, got %q", app.statusNote)
	}
	if _, err := os.Stat(external); err != nil {
		t.Fatalf("unknown-origin item must not be deleted: %v", err)
	}
}

func TestMacTrashBatchRestorePermanentDeleteAndEmpty(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangZH)
	origDir := filepath.Join(homeDir, "batch")
	if err := os.MkdirAll(origDir, 0o755); err != nil {
		t.Fatal(err)
	}
	p1 := filepath.Join(origDir, "一.txt")
	p2 := filepath.Join(origDir, "二.txt")
	if err := os.WriteFile(p1, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2, []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.trashEntries(app.curTab(), []provider.Entry{
		{HostID: provider.LocalHostID, Path: p1, Name: "一.txt"},
		{HostID: provider.LocalHostID, Path: p2, Name: "二.txt"},
	})
	app.navigateTo(app.curTab(), provider.LocalHostID, trashDir, "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	tab := app.curTab()
	if len(tab.Filtered) != 2 {
		t.Fatalf("expected 2 trash entries, got %+v", tab.Filtered)
	}
	// Multi-select via UI metadata then Put Back %d Items.
	tab.SelectedSet = map[string]bool{tab.Filtered[0].Path: true, tab.Filtered[1].Path: true}
	tt.Frame()
	if err := tt.RightClick("一.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.tf("menu.put_back_n", 2)) {
		t.Fatalf("multi-select menu missing batch Put Back: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.tf("menu.put_back_n", 2)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, err := os.Stat(p1); err != nil {
		t.Fatalf("p1 not restored: %v", err)
	}
	if _, err := os.Stat(p2); err != nil {
		t.Fatalf("p2 not restored: %v", err)
	}
	if rel := app.t("trash.origin_unknown"); rel == "" {
		t.Fatal("missing i18n")
	}

	// Trash items again and delete one permanently; confirmation + feedback.
	app.trashEntries(tab, []provider.Entry{
		{HostID: provider.LocalHostID, Path: p1, Name: "一.txt"},
		{HostID: provider.LocalHostID, Path: p2, Name: "二.txt"},
	})
	app.navigateTo(tab, provider.LocalHostID, trashDir, "")
	tt.Frame()
	if err := tt.RightClick("二.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.delete_permanently")) {
		t.Fatalf("trash menu missing Delete Permanently: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.delete_permanently")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	req := app.currentConfirm()
	if req == nil || req.title != app.t("trash.delete_confirm_title") {
		t.Fatalf("expected permanent delete confirm, got %+v", req)
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(trashDir, "二.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected second item permanently deleted, err=%v", err)
	}
	if !strings.Contains(app.statusNote, "已永久删除") {
		t.Fatalf("expected permanent delete feedback, got %q", app.statusNote)
	}
	// Empty remaining trash via footer button confirmation.
	if !tt.HasText(app.t("trash.restore_all_btn")) {
		t.Fatalf("expected Restore All button in footer")
	}
	app.requestEmptyTrash()
	emptyReq := app.currentConfirm()
	if emptyReq == nil || emptyReq.title != app.t("trash.empty_confirm_title") {
		t.Fatalf("expected empty confirm, got %+v", emptyReq)
	}
	app.resolveConfirm(emptyReq, true)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(trashDir, "一.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected trash emptied, err=%v", err)
	}
	if recs, _ := app.eng.Store.ListTrashRecords(context.Background()); len(recs) != 0 {
		t.Fatalf("expected records cleared after empty, got %+v", recs)
	}
}

func TestWindowsTrashViewLifecycle(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("windows")
	fakeVol := t.TempDir()
	sid := "S-1-5-21-9999"
	sidDir := filepath.Join(fakeVol, "$Recycle.Bin", sid)
	if err := os.MkdirAll(sidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	deletedAt := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	originDir := filepath.Join(homeDir, "项目")
	originFile := filepath.Join(originDir, "报告.txt")
	if err := os.WriteFile(filepath.Join(sidDir, "$R1"), []byte("recycled content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$I1"), trash.FormatRecycleBinI(originFile, 16, deletedAt), 0o644); err != nil {
		t.Fatal(err)
	}
	originDir2File := filepath.Join(homeDir, "folder", "other.txt")
	if err := os.MkdirAll(filepath.Join(sidDir, "$R2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$R2", "inside.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$I2"), trash.FormatRecycleBinI(originDir2File, 6, deletedAt.Add(-time.Hour)), 0o644); err != nil {
		t.Fatal(err)
	}
	backend := trash.NewWindowsBackend([]string{fakeVol}, sid)
	app.trashSvcFn = func() *trash.Service { return trash.NewService(backend, app.eng.Store) }
	app.platformLocDetectFn = func(string) []locations.Item {
		return []locations.Item{{Kind: locations.KindTrash, ID: "trash", ExternalApp: true}}
	}
	app.refreshPlatformLocationsSync()
	app.navigateTrashView(app.curTab())

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("Recycle Bin") || !tt.HasText("报告.txt") || !tt.HasText(app.tf("trash.origin_prefix", originFile)) || !tt.HasText("16 B") || !tt.HasText("Date Deleted") {
		t.Fatalf("expected in-app recycle bin metadata, texts=%v", tt.Texts())
	}
	if !tt.HasText("folder") {
		t.Fatalf("expected directory entry in recycle bin")
	}

	// Right-click single file and put back.
	if err := tt.RightClick("报告.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.put_back")) || !menuHasLabel(tt.Menu(), app.t("menu.delete_permanently")) {
		t.Fatalf("unexpected recycle bin entry menu: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.put_back")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if data, err := os.ReadFile(originFile); err != nil || string(data) != "recycled content" {
		t.Fatalf("recycle item not restored: %v %q", err, string(data))
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$I1")); !os.IsNotExist(err) {
		t.Fatalf("expected $I1 removed after restore")
	}
	if !strings.Contains(app.statusNote, "Put back") || !tt.HasText(app.statusNote) {
		t.Fatalf("expected visible feedback, status=%q texts=%v", app.statusNote, tt.Texts())
	}

	// Conflict: restore directory by double click? Use restore all after recreating conflict.
	if err := os.MkdirAll(originDir2File, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(originDir2File, "keep.txt"), []byte("occupied"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Restore All button in footer.
	if err := tt.Click("Restore All"); err != nil {
		t.Fatalf("click Restore All: %v", err)
	}
	tt.Frame()
	if data, _ := os.ReadFile(filepath.Join(originDir2File, "keep.txt")); string(data) != "occupied" {
		t.Fatalf("original conflict marker overwritten: %q", data)
	}
	// Verify conflict directory was restored under a non-conflicting name with data.
	restoredDir := filepath.Join(homeDir, "folder", "other.txt (restored)")
	if data, err := os.ReadFile(filepath.Join(restoredDir, "inside.txt")); err != nil || string(data) != "inside" {
		entries, _ := os.ReadDir(filepath.Join(homeDir, "folder"))
		t.Fatalf("expected conflict-restored directory at %q, err=%v entries=%v", restoredDir, err, entries)
	}

	// Empty Recycle Bin confirmation and feedback.
	if err := os.WriteFile(filepath.Join(sidDir, "$R3"), []byte("bye"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sidDir, "$I3"), trash.FormatRecycleBinI(filepath.Join(homeDir, "bye.txt"), 3, deletedAt), 0o644); err != nil {
		t.Fatal(err)
	}
	app.navigateTrashView(app.curTab())
	tt.Frame()
	if !tt.HasText("bye.txt") {
		t.Fatalf("expected new item in recycle bin view, texts=%v", tt.Texts())
	}
	if err := tt.Click("Empty Recycle Bin"); err != nil {
		t.Fatalf("click Empty Recycle Bin: %v", err)
	}
	tt.Frame()
	req := app.currentConfirm()
	if req == nil || req.title != app.t("recyclebin.empty_confirm_title") {
		t.Fatalf("expected empty recycle bin confirm, got %+v", req)
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(sidDir, "$R3")); !os.IsNotExist(err) {
		t.Fatalf("expected $R3 removed by empty")
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$I3")); !os.IsNotExist(err) {
		t.Fatalf("expected $I3 removed by empty")
	}
	if !tt.HasText("Recycle Bin emptied") && !tt.HasText(app.t("note.emptied_trash")) {
		t.Fatalf("expected empty feedback, texts=%v", tt.Texts())
	}
}

func TestTrashUndoRestoresAndClearsRecord(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
	src := filepath.Join(homeDir, "undo.txt")
	if err := os.WriteFile(src, []byte("undo me"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.trashEntries(app.curTab(), []provider.Entry{{HostID: provider.LocalHostID, Path: src, Name: "undo.txt"}})
	if recs, _ := app.eng.Store.ListTrashRecords(context.Background()); len(recs) != 1 {
		t.Fatalf("expected trash record before undo, got %+v", recs)
	}
	if _, err := app.eng.FileOps.Undo(context.Background()); err != nil {
		t.Fatalf("undo trash failed: %v", err)
	}
	if data, err := os.ReadFile(src); err != nil || string(data) != "undo me" {
		t.Fatalf("expected undo to restore file: %v %q", err, string(data))
	}
	if recs, _ := app.eng.Store.ListTrashRecords(context.Background()); len(recs) != 0 {
		t.Fatalf("expected stale trash record removed after undo, got %+v", recs)
	}
}

func TestTrashSidebarDropWhileInTrashViewDoesNotDeletePermanently(t *testing.T) {
	app, homeDir, trashDir := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("windows")
	fakeVol := t.TempDir()
	sid := "S-1-5-21-1001"
	if err := os.MkdirAll(filepath.Join(fakeVol, "$Recycle.Bin", sid), 0o755); err != nil {
		t.Fatal(err)
	}
	backend := trash.NewWindowsBackend([]string{fakeVol}, sid)
	app.trashSvcFn = func() *trash.Service { return trash.NewService(backend, app.eng.Store) }
	app.navigateTrashView(app.curTab())
	src := filepath.Join(homeDir, "dropped.txt")
	if err := os.WriteFile(src, []byte("drop"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.trashDroppedPaths(app.curTab(), []string{src})
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected dropped file moved out of source, err=%v", err)
	}
	// It must have been moved through the fileops Trash flow (recorded), not permanently deleted.
	recs, _ := app.eng.Store.ListTrashRecords(context.Background())
	if len(recs) != 1 || recs[0].OriginalPath != src {
		t.Fatalf("expected dropped file tracked as trashed, got %+v (trashDir=%q)", recs, trashDir)
	}
	var found bool
	entries, _ := os.ReadDir(filepath.Join(fakeVol, "$Recycle.Bin", sid))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "$R") {
			found = true
		}
	}
	if !found {
		// On non-Windows test hosts the fallback trash provider handled the move instead.
		if _, err := os.Stat(recs[0].TrashPath); err != nil {
			t.Fatalf("expected trashed data to exist at %q: %v", recs[0].TrashPath, err)
		}
	}
}

func TestWindowsTrashViewPermanentDeleteConfirmAndMultiRestore(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangZH)
	app.SetChromePlatform("windows")
	fakeVol := t.TempDir()
	sid := "S-1-5-21-2002"
	sidDir := filepath.Join(fakeVol, "$Recycle.Bin", sid)
	if err := os.MkdirAll(sidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, pair := range []struct {
		id  string
		src string
	}{
		{"$I10", filepath.Join(homeDir, "a.txt")},
		{"$I11", filepath.Join(homeDir, "b.txt")},
	} {
		if err := os.WriteFile(filepath.Join(sidDir, "$R"+pair.id[2:]), []byte(pair.id), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sidDir, pair.id), trash.FormatRecycleBinI(pair.src, 3, now), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	backend := trash.NewWindowsBackend([]string{fakeVol}, sid)
	app.trashSvcFn = func() *trash.Service { return trash.NewService(backend, app.eng.Store) }
	app.navigateTrashView(app.curTab())
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Delete a.txt permanently through menu + confirmation.
	if err := tt.RightClick("a.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("menu.delete_permanently")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	req := app.currentConfirm()
	if req == nil || req.title != app.t("recyclebin.delete_confirm_title") || req.action != app.t("recyclebin.delete_confirm_btn") {
		t.Fatalf("unexpected Windows permanent delete confirm: %+v", req)
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(sidDir, "$R10")); !os.IsNotExist(err) {
		t.Fatalf("expected $R10 permanently deleted")
	}
	if _, err := os.Stat(filepath.Join(sidDir, "$I10")); !os.IsNotExist(err) {
		t.Fatalf("expected $I10 metadata removed")
	}
	if !strings.Contains(app.statusNote, "已永久删除") {
		t.Fatalf("unexpected permanent delete feedback: %q", app.statusNote)
	}

	// Multi-select b.txt and restore with batch menu label.
	tab := app.curTab()
	if len(tab.Filtered) != 1 {
		t.Fatalf("expected 1 remaining item, got %+v", tab.Filtered)
	}
	tab.SelectedSet = map[string]bool{tab.Filtered[0].Path: true}
	tt.Frame()
	if err := tt.RightClick("b.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// single selected entry still uses singular Put Back label even when selection set exists.
	if !menuHasLabel(tt.Menu(), app.t("menu.put_back")) {
		t.Fatalf("missing Put Back menu on selected entry: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.put_back")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if data, err := os.ReadFile(filepath.Join(homeDir, "b.txt")); err != nil || string(data) != "$I11" {
		t.Fatalf("expected b.txt restored: %v %q", err, string(data))
	}
}

func TestLinuxFreeDesktopTrashPutBackAndEmpty(t *testing.T) {
	app, homeDir, _ := newLocationsTestApp(t, i18n.LangEN)
	app.SetChromePlatform("linux")
	t.Setenv("XDG_DATA_HOME", "")
	trashRoot := filepath.Join(homeDir, ".local", "share", "Trash")
	filesDir := filepath.Join(trashRoot, "files")
	infoDir := filepath.Join(trashRoot, "info")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(infoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	origin := filepath.Join(homeDir, "docs", "报告 1.txt")
	deletedAt := time.Now().Add(-time.Minute)
	if err := os.WriteFile(filepath.Join(filesDir, "报告 1.txt"), []byte("linux trash"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(infoDir, "报告 1.txt.trashinfo"), trash.FormatTrashInfo(origin, deletedAt), 0o644); err != nil {
		t.Fatal(err)
	}
	app.navigateTo(app.curTab(), provider.LocalHostID, filesDir, "")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("报告 1.txt") || !tt.HasText(app.tf("trash.origin_prefix", origin)) {
		t.Fatalf("expected freeDesktop trash metadata, texts=%v", tt.Texts())
	}
	if err := tt.RightClick("报告 1.txt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !menuHasLabel(tt.Menu(), app.t("menu.put_back")) {
		t.Fatalf("freeDesktop trash menu missing Put Back: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem(app.t("menu.put_back")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if data, err := os.ReadFile(origin); err != nil || string(data) != "linux trash" {
		t.Fatalf("expected freeDesktop restore: %v %q", err, string(data))
	}
	if _, err := os.Stat(filepath.Join(infoDir, "报告 1.txt.trashinfo")); !os.IsNotExist(err) {
		t.Fatalf("expected trashinfo removed after restore")
	}

	// Add another item and empty via footer.
	if err := os.WriteFile(filepath.Join(filesDir, "again.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(infoDir, "again.txt.trashinfo"), trash.FormatTrashInfo(filepath.Join(homeDir, "again.txt"), deletedAt), 0o644); err != nil {
		t.Fatal(err)
	}
	app.reloadVisibleTabs()
	tt.Frame()
	if err := tt.Click("Empty Trash"); err != nil {
		t.Fatalf("click Empty Trash: %v", err)
	}
	tt.Frame()
	req := app.currentConfirm()
	if req == nil || req.title != app.t("trash.empty_confirm_title") {
		t.Fatalf("expected empty trash confirm, got %+v", req)
	}
	app.resolveConfirm(req, true)
	tt.Frame()
	if _, err := os.Stat(filepath.Join(filesDir, "again.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected file removed by empty")
	}
	if _, err := os.Stat(filepath.Join(infoDir, "again.txt.trashinfo")); !os.IsNotExist(err) {
		t.Fatalf("expected trashinfo removed by empty")
	}
}
