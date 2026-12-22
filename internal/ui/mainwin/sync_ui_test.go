package mainwin

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	sonarsync "github.com/11ucas/sonar/internal/sync"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	"github.com/zalando/go-keyring"
)

type syncUITarget struct {
	provider.FileProvider
	id       provider.HostID
	name     string
	online   atomic.Bool
	blocking atomic.Bool
	release  chan struct{}
}

func newSyncUITarget(id, name string) *syncUITarget {
	t := &syncUITarget{FileProvider: local.New(nil), id: provider.HostID(id), name: name, release: make(chan struct{})}
	t.online.Store(true)
	return t
}

type syncUIConnectTarget struct {
	*syncUITarget
	connects atomic.Int32
}

func (t *syncUIConnectTarget) Connect(ctx context.Context) error {
	t.connects.Add(1)
	t.online.Store(true)
	return nil
}

func (t *syncUITarget) HostID() provider.HostID { return t.id }
func (t *syncUITarget) DisplayName() string     { return t.name }
func (t *syncUITarget) Kind() string            { return "daemon" }
func (t *syncUITarget) Online() bool            { return t.online.Load() }
func (t *syncUITarget) WriteFile(ctx context.Context, p string, r io.Reader, expected time.Time) error {
	if t.blocking.Load() {
		select {
		case <-t.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return t.FileProvider.WriteFile(ctx, p, r, expected)
}

func newSyncUITestApp(t *testing.T, startDir string, target provider.FileProvider) (*App, *engine.Engine) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{startDir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		UserPluginsDir: t.TempDir(),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	if target != nil {
		eng.Registry.Register(target)
	}
	app := NewApp(eng, startDir)
	t.Cleanup(func() { app.Close() })
	return app, eng
}

func waitSyncCondition(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func writeSyncTestFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func roleButtonsNamed(tt *ui.Tester, name string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == name {
			out = append(out, info)
		}
	}
	return out
}

func clickNamedControl(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, info := range tt.AccessAll() {
		if info.Name == name && info.Role != ui.RoleText && info.Role != ui.RoleDialog && info.Bounds.W > 0 {
			b := info.Bounds
			tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			tt.Frame()
			return
		}
	}
	t.Fatalf("accessible control %q not found: %v", name, tt.Texts())
}

func hoverSyncRow(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	rect, ok := tt.Find(text)
	if !ok {
		t.Fatalf("row text %q not found for hover: %v", text, tt.Texts())
	}
	tt.Move(rect.X+rect.W/2, rect.Y+rect.H/2)
	tt.Frame()
}

func clickNthRoleButton(t *testing.T, tt *ui.Tester, name string, idx int) {
	t.Helper()
	items := roleButtonsNamed(tt, name)
	if idx < 0 || idx >= len(items) {
		t.Fatalf("expected role button %q #%d, found %d: %v", name, idx, len(items), tt.Texts())
	}
	b := items[idx].Bounds
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
}

func TestSettingsSyncCreateFlowMenusHistoryAndDelete(t *testing.T) {
	src := t.TempDir()
	writeSyncTestFile(t, filepath.Join(src, "a.txt"), "hello sync")
	writeSyncTestFile(t, filepath.Join(src, "ignored.log"), "ignore me")
	tgt := t.TempDir()
	target := newSyncUITarget("t1", "NAS")
	app, eng := newSyncUITestApp(t, src, target)

	app.OpenSettingsModal(SettingsTabGeneral)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Sync navigation sits below Sonar Connect.
	connectRect, ok1 := tt.Find(app.t("settings.cat_connect"))
	syncRect, ok2 := tt.Find("Sync")
	if !ok1 || !ok2 || syncRect.Y <= connectRect.Y {
		t.Fatalf("expected Sync category below Sonar Connect, connect=%+v sync=%+v ok=%v/%v", connectRect, syncRect, ok1, ok2)
	}
	if err := tt.Click("Sync"); err != nil {
		t.Fatalf("click Sync nav: %v", err)
	}
	tt.Frame()
	if app.settingsTab != SettingsTabSync {
		t.Fatalf("expected sync tab, got %q", app.settingsTab)
	}
	if !tt.HasText(app.t("sync.empty_title")) || !tt.HasText(app.t("sync.empty_desc")) {
		t.Fatalf("expected empty state copy: %v", tt.Texts())
	}
	if got := len(roleButtonsNamed(tt, app.t("sync.new"))); got < 1 {
		t.Fatalf("expected New Sync button in empty state")
	}

	clickNthRoleButton(t, tt, app.t("sync.new"), 0)
	if !app.syncEditOpen || app.syncEditID != "" {
		t.Fatalf("expected new sync modal open")
	}
	for _, label := range []string{app.t("sync.field_source"), app.t("sync.field_target_device"), app.t("sync.field_target_folder"), app.t("sync.field_match"), app.t("sync.field_ignore"), app.t("sync.field_timing")} {
		if !tt.HasText(label) {
			t.Fatalf("missing modal label %q; texts=%v", label, tt.Texts())
		}
	}

	// Pick source through the native-dialog test hook.
	app.pickSyncSourceDirFn = func(string) (string, bool) { return src, true }
	clickNthRoleButton(t, tt, app.t("sync.choose_folder"), 0)
	if filepath.Clean(app.syncDraft.SourcePath) != filepath.Clean(src) {
		t.Fatalf("source not applied: %q", app.syncDraft.SourcePath)
	}

	// Target device picker.
	if err := tt.Click(app.t("sync.target_device_placeholder")); err != nil {
		t.Fatalf("open target device select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("NAS"); err != nil {
		t.Fatalf("select NAS target: %v", err)
	}
	tt.Frame()
	if app.syncDraft.TargetHostID != "t1" {
		t.Fatalf("target host not selected: %q", app.syncDraft.TargetHostID)
	}

	// Target folder picker.
	clickNthRoleButton(t, tt, app.t("sync.choose_folder"), 0)
	if !app.syncFolderPickerOpen || app.syncFolderPicker == nil {
		t.Fatalf("expected target folder picker open")
	}
	app.loadSyncPickerDir(tgt)
	waitSyncCondition(t, 3*time.Second, "picker entries loaded", func() bool {
		return app.syncFolderPicker != nil && !app.syncFolderPicker.Loading && app.syncFolderPicker.Err == ""
	})
	tt.Frame()
	clickRoleButton(t, tt, app.t("sync.picker_confirm"))
	if app.syncFolderPickerOpen {
		t.Fatal("picker should close after confirm")
	}
	if filepath.Clean(app.syncDraft.TargetPath) != filepath.Clean(tgt) {
		t.Fatalf("target folder not applied: %q want %q", app.syncDraft.TargetPath, tgt)
	}

	// Add match rule: choose type first, then edit inline.
	clickNthRoleButton(t, tt, app.t("sync.add_rule"), 0)
	clickRoleButton(t, tt, app.t("sync.rule_type_suffix"))
	if len(app.syncDraft.Match) != 1 || app.syncDraft.Match[0].Type != sonarsync.RuleSuffix {
		t.Fatalf("match rule not added: %+v", app.syncDraft.Match)
	}
	app.syncDraft.Match[0].Suffix = "txt"
	// Add a size rule (renders comparator/value/unit controls), then remove it.
	clickNthRoleButton(t, tt, app.t("sync.add_rule"), 0)
	clickRoleButton(t, tt, app.t("sync.rule_type_size"))
	if len(app.syncDraft.Match) != 2 || app.syncDraft.Match[1].Type != sonarsync.RuleSize || app.syncDraft.Match[1].Unit != "MB" {
		t.Fatalf("size rule not added: %+v", app.syncDraft.Match)
	}
	tt.Frame()
	if !tt.HasText("MB") {
		t.Fatalf("expected size unit control: %v", tt.Texts())
	}
	clickNthRoleButton(t, tt, app.t("sync.rule_remove"), 1)
	if len(app.syncDraft.Match) != 1 {
		t.Fatalf("size rule not removed: %+v", app.syncDraft.Match)
	}
	// Add a glob rule, then remove it.
	clickNthRoleButton(t, tt, app.t("sync.add_rule"), 0)
	clickRoleButton(t, tt, app.t("sync.rule_type_glob"))
	if len(app.syncDraft.Match) != 2 || app.syncDraft.Match[1].Type != sonarsync.RuleGlob {
		t.Fatalf("glob rule not added: %+v", app.syncDraft.Match)
	}
	clickNthRoleButton(t, tt, app.t("sync.rule_remove"), 1)
	if len(app.syncDraft.Match) != 1 {
		t.Fatalf("glob rule not removed: %+v", app.syncDraft.Match)
	}
	// Add ignore rule.
	clickNthRoleButton(t, tt, app.t("sync.add_rule"), 1)
	clickRoleButton(t, tt, app.t("sync.rule_type_suffix"))
	if len(app.syncDraft.Ignore) != 1 {
		t.Fatalf("ignore rule not added: %+v", app.syncDraft.Ignore)
	}
	app.syncDraft.Ignore[0].Suffix = "log"
	tt.Frame()

	// Scheduled timing card reveals time input.
	clickRoleButton(t, tt, app.t("sync.timing_scheduled"))
	tt.Frame()
	if app.syncDraft.Mode != sonarsync.ModeScheduled || !tt.HasText(app.t("sync.daily_at")) {
		t.Fatalf("scheduled mode not selected: %+v", app.syncDraft)
	}
	if app.syncDraft.DailyTime != "02:00" {
		t.Fatalf("expected default 02:00 time, got %q", app.syncDraft.DailyTime)
	}

	// Invalid schedule must surface localized validation and keep modal open.
	app.syncDraft.DailyTime = "25:99"
	clickRoleButton(t, tt, app.t("sync.save"))
	tt.Frame()
	if !app.syncEditOpen || app.syncDraftErr == "" || !tt.HasText(app.syncDraftErr) {
		t.Fatalf("expected inline validation error for invalid schedule, err=%q", app.syncDraftErr)
	}
	app.syncDraft.DailyTime = "03:30"
	tt.Frame()
	clickRoleButton(t, tt, app.t("sync.save"))
	tt.Frame()
	if app.syncEditOpen {
		t.Fatalf("modal should close after successful save, err=%q", app.syncDraftErr)
	}
	views := eng.Sync.Configs()
	if len(views) != 1 {
		t.Fatalf("expected 1 config, got %d", len(views))
	}
	cfg := views[0]
	if cfg.Mode != sonarsync.ModeScheduled || cfg.DailyTime != "03:30" || len(cfg.Match) != 1 || len(cfg.Ignore) != 1 {
		t.Fatalf("unexpected saved config: %+v", cfg)
	}
	waitSyncCondition(t, 5*time.Second, "initial scheduled-created sync", func() bool {
		b, err := os.ReadFile(filepath.Join(tgt, "a.txt"))
		return err == nil && string(b) == "hello sync"
	})
	if _, err := os.Stat(filepath.Join(tgt, "ignored.log")); !os.IsNotExist(err) {
		t.Fatalf("ignored log should not sync, err=%v", err)
	}
	// New configs trigger an immediate first run even in scheduled mode.
	waitSyncCondition(t, 3*time.Second, "initial history row", func() bool {
		return len(eng.Sync.History(cfg.ID, "", false)) > 0
	})
	tt.Frame()
	if !tt.HasText(filepath.Base(src)) || !tt.HasText("Daily at 03:30") {
		t.Fatalf("expected list row with source, target and timing: %v", tt.Texts())
	}

	// More menu: disable/enable retains config and target file.
	hoverSyncRow(t, tt, filepath.Base(src))
	clickNamedControl(t, tt, app.t("sync.more"))
	if err := tt.ChooseMenuItem(app.t("sync.menu_disable")); err != nil {
		t.Fatalf("disable menu: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if eng.Sync.Configs()[0].Enabled {
		t.Fatal("config should be disabled")
	}
	if !tt.HasText(app.t("sync.status_disabled")) {
		t.Fatalf("expected disabled row status: %v", tt.Texts())
	}
	hoverSyncRow(t, tt, filepath.Base(src))
	clickNamedControl(t, tt, app.t("sync.more"))
	if err := tt.ChooseMenuItem(app.t("sync.menu_enable")); err != nil {
		t.Fatalf("enable menu: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !eng.Sync.Configs()[0].Enabled {
		t.Fatal("config should be re-enabled")
	}

	// History subpage and back navigation.
	hoverSyncRow(t, tt, filepath.Base(src))
	clickNamedControl(t, tt, app.t("sync.more"))
	if err := tt.ChooseMenuItem(app.t("sync.menu_history")); err != nil {
		t.Fatalf("history menu: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !app.settingsSyncHistoryOpen || !tt.HasText("Sync History") || !tt.HasText("a.txt") || !tt.HasText(app.t("sync.history_success")) {
		t.Fatalf("expected config history page with success row: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("sync.history_back"))
	tt.Frame()
	if app.settingsSyncHistoryOpen || !tt.HasText(filepath.Base(src)) {
		t.Fatalf("expected back on sync list")
	}

	// Edit opens the same modal prefilled.
	hoverSyncRow(t, tt, filepath.Base(src))
	clickRoleButton(t, tt, app.t("sync.edit"))
	tt.Frame()
	if !app.syncEditOpen || app.syncEditID != cfg.ID || app.syncDraft.SourcePath == "" || app.syncDraft.TargetPath == "" {
		t.Fatalf("edit modal not prefilled: open=%v id=%q draft=%+v", app.syncEditOpen, app.syncEditID, app.syncDraft)
	}
	if !tt.HasText("Edit Sync") {
		t.Fatalf("expected edit modal title: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("dialog.cancel"))
	tt.Frame()
	if app.syncEditOpen {
		t.Fatal("cancel should close edit modal")
	}

	// Delete requires confirmation; target files remain.
	hoverSyncRow(t, tt, filepath.Base(src))
	clickNamedControl(t, tt, app.t("sync.more"))
	if err := tt.ChooseMenuItem(app.t("sync.menu_delete")); err != nil {
		t.Fatalf("delete menu: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !tt.HasText(app.t("sync.delete_title")) {
		t.Fatalf("expected delete confirmation: %v", tt.Texts())
	}
	clickRoleButton(t, tt, app.t("sync.delete_action"))
	tt.Frame()
	if len(eng.Sync.Configs()) != 0 {
		t.Fatal("config should be deleted")
	}
	if _, err := os.Stat(filepath.Join(tgt, "a.txt")); err != nil {
		t.Fatalf("target file must remain after delete: %v", err)
	}
	if !tt.HasText(app.t("sync.empty_title")) {
		t.Fatalf("expected empty state after delete: %v", tt.Texts())
	}
}

func TestSyncEditAutoConnectsOfflineTargetWhenSelected(t *testing.T) {
	src := t.TempDir()
	writeSyncTestFile(t, filepath.Join(src, "a.txt"), "hello")
	target := &syncUIConnectTarget{syncUITarget: newSyncUITarget("t1", "NAS")}
	target.online.Store(false)
	app, _ := newSyncUITestApp(t, src, target)
	app.OpenSettingsModal(SettingsTabSync)
	app.openSyncNewModal()
	app.syncDraft.SourcePath = src
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	if err := tt.Click(app.t("sync.target_device_placeholder")); err != nil {
		t.Fatalf("open target device select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("NAS"); err != nil {
		t.Fatalf("select offline NAS target: %v", err)
	}
	tt.Frame()
	waitSyncCondition(t, 3*time.Second, "auto-connect selected target", func() bool {
		return target.Online() && target.connects.Load() > 0 && !app.syncTargetConnectingFor("t1")
	})
	tt.Frame()
	if tt.HasText(app.t("sync.target_connecting_hint")) {
		t.Fatalf("connecting hint should clear after auto-connect: %v", tt.Texts())
	}
	// The target folder button becomes usable after the automatic connection.
	clickRoleButton(t, tt, app.t("sync.choose_folder"))
	if !app.syncFolderPickerOpen || app.syncFolderPicker == nil {
		t.Fatalf("expected target folder picker to open after auto-connect")
	}
}

func TestSyncFailureBadgesHistoryAndInspectorMetadata(t *testing.T) {
	parent := t.TempDir()
	src := filepath.Join(parent, "docs")
	writeSyncTestFile(t, filepath.Join(src, "doc.txt"), "v1")
	tgt := t.TempDir()
	// Conflict: target path is a directory.
	if err := os.MkdirAll(filepath.Join(tgt, "doc.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := newSyncUITarget("t1", "NAS")
	app, eng := newSyncUITestApp(t, parent, target)
	v, err := eng.Sync.CreateConfig(context.Background(), sonarsync.ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: sonarsync.ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSyncCondition(t, 5*time.Second, "failure badge", func() bool {
		b := eng.Sync.GlobalBadge()
		return b.Kind == sonarsync.BadgeFailed && b.Count == 1
	})
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	folderBadges := roleButtonsNamed(tt, "1 files failed to sync")
	if len(folderBadges) < 2 {
		t.Fatalf("expected sidebar + folder failure badges, got %d (%v)", len(folderBadges), tt.Texts())
	}
	// Click the content folder badge (not the sidebar bottom one).
	clickedContent := false
	for _, info := range folderBadges {
		b := info.Bounds
		if b.X > float32(app.sidebarWidth)+10 {
			tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			tt.Frame()
			clickedContent = true
			break
		}
	}
	if !clickedContent {
		t.Fatal("folder failure badge in content area not found")
	}
	if !app.settingsOpen || app.settingsTab != SettingsTabSync || !app.settingsSyncHistoryOpen {
		t.Fatalf("folder badge should open path-scoped sync history")
	}
	if app.settingsSyncHistoryConfigID != "" || filepath.Clean(app.settingsSyncHistoryPath) != filepath.Clean(src) || !app.settingsSyncHistoryIsDir {
		t.Fatalf("unexpected history scope: cfg=%q path=%q dir=%v", app.settingsSyncHistoryConfigID, app.settingsSyncHistoryPath, app.settingsSyncHistoryIsDir)
	}
	if !tt.HasText("doc.txt") || !tt.HasText(app.t("sync.history_failure")) || !tt.HasText("NAS · "+filepath.ToSlash(tgt)) {
		t.Fatalf("expected failed history row with path/target/reason: %v", tt.Texts())
	}
	if eng.Sync.GlobalBadge().Kind == sonarsync.BadgeFailed {
		t.Fatal("opening history must clear unread failures in scope")
	}
	app.CloseSettingsModal()
	tt.Frame()
	if got := len(roleButtonsNamed(tt, "1 files failed to sync")); got != 0 {
		t.Fatalf("unread badges should disappear after viewing history, got %d", got)
	}
	// Reset target conflict so auto retry succeeds; new failure then tests file-level badge and metadata.
	if err := os.RemoveAll(filepath.Join(tgt, "doc.txt")); err != nil {
		t.Fatal(err)
	}
	eng.Sync.SyncNow(v.ID)
	waitSyncCondition(t, 5*time.Second, "file success after conflict removed", func() bool {
		b, err := os.ReadFile(filepath.Join(tgt, "doc.txt"))
		return err == nil && string(b) == "v1"
	})
	// New failure after success starts a fresh unread incident.
	if err := os.Remove(filepath.Join(tgt, "doc.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tgt, "doc.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSyncTestFile(t, filepath.Join(src, "doc.txt"), "v2")
	eng.Sync.SyncNow(v.ID)
	waitSyncCondition(t, 5*time.Second, "second unread failure", func() bool {
		b := eng.Sync.GlobalBadge()
		return b.Kind == sonarsync.BadgeFailed && b.Count == 1
	})

	// Open a second window rooted directly at the source folder to verify file badges, grid badges and metadata.
	app2 := NewApp(eng, src)
	t.Cleanup(func() { app2.Close() })
	tt2 := ui.NewTester(app2.View, 1280, 800)
	tt2.Frame()
	if got := len(roleButtonsNamed(tt2, "File sync failed")); got != 1 {
		t.Fatalf("expected file-level failure badge in list view, got %d (%v)", got, tt2.Texts())
	}
	// Grid view also shows file-level status icon.
	app2.SetViewMode(ViewGrid)
	tt2.Frame()
	if got := len(roleButtonsNamed(tt2, "File sync failed")); got < 1 {
		t.Fatalf("expected file-level failure badge in grid view, got %d", got)
	}
	app2.SetViewMode(ViewList)
	tt2.Frame()

	// Inspector metadata block shows per-config target + failed status.
	docPath := filepath.Join(src, "doc.txt")
	ent, ok := app2.statEntryForPreview(provider.LocalHostID, docPath)
	if !ok {
		t.Fatalf("failed to stat %s", docPath)
	}
	app2.openFileInNewPreviewTab(ent)
	pt := app2.activePreviewTab()
	if pt == nil {
		t.Fatal("expected preview tab")
	}
	pt.ShowInspector = true
	tt2.Frame()
	if !tt2.HasText(app2.t("sync.meta_title")) || !tt2.HasText(app2.t("sync.meta_failed")) || !tt2.HasText("NAS · "+filepath.ToSlash(tgt)) {
		t.Fatalf("expected inspector sync block with failed state; texts=%v", tt2.Texts())
	}

	// File badge click clears unread in the file scope and opens history.
	clickRoleButton(t, tt2, "File sync failed")
	tt2.Frame()
	if !app2.settingsOpen || !app2.settingsSyncHistoryOpen {
		t.Fatal("file badge should open sync history")
	}
	if app2.settingsSyncHistoryConfigID != "" || filepath.Clean(app2.settingsSyncHistoryPath) != filepath.Clean(docPath) || app2.settingsSyncHistoryIsDir {
		t.Fatalf("unexpected file history scope: cfg=%q path=%q dir=%v", app2.settingsSyncHistoryConfigID, app2.settingsSyncHistoryPath, app2.settingsSyncHistoryIsDir)
	}
	if eng.Sync.GlobalBadge().Kind == sonarsync.BadgeFailed {
		t.Fatal("file-scoped read should clear unread failure")
	}
	// Closing history keeps real failed status in the inspector.
	app2.CloseSettingsModal()
	tt2.Frame()
	if !tt2.HasText(app2.t("sync.meta_failed")) {
		t.Fatalf("true failed state must persist after reading history; texts=%v", tt2.Texts())
	}
	if got := len(roleButtonsNamed(tt2, "File sync failed")); got != 0 {
		t.Fatalf("file badge should be cleared after read, got %d", got)
	}
}

func TestSyncFeatureIconUsesUpDownArrows(t *testing.T) {
	if got := syncFeatureIcon(); got != theme.IconArrowUpDown {
		t.Fatalf("sync feature icon = %p, want IconArrowUpDown %p", got, theme.IconArrowUpDown)
	}
	if syncFeatureIcon() == theme.IconRefresh {
		t.Fatal("sync feature icon must not reuse the refresh glyph")
	}
}

func TestSyncSyncingBadgeClickOpensHistory(t *testing.T) {
	parent := t.TempDir()
	src := filepath.Join(parent, "project")
	writeSyncTestFile(t, filepath.Join(src, "one.txt"), "one")
	writeSyncTestFile(t, filepath.Join(src, "two.txt"), "two")
	tgt := t.TempDir()
	target := newSyncUITarget("t1", "NAS")
	target.blocking.Store(true)
	app, eng := newSyncUITestApp(t, parent, target)
	v, err := eng.Sync.CreateConfig(context.Background(), sonarsync.ConfigInput{
		SourcePath: src, TargetHostID: "t1", TargetPath: tgt, Mode: sonarsync.ModeRealtime,
	})
	if err != nil {
		t.Fatal(err)
	}
	waitSyncCondition(t, 5*time.Second, "syncing badge with 2 queued files", func() bool {
		b := eng.Sync.GlobalBadge()
		return b.Kind == sonarsync.BadgeSyncing && b.Count == 2
	})
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	syncingBadges := roleButtonsNamed(tt, "2 files syncing")
	if len(syncingBadges) < 2 {
		t.Fatalf("expected sidebar + folder syncing badges, got %d", len(syncingBadges))
	}
	// Unread failures take priority; while syncing only the breathing icon is shown.
	if got := len(roleButtonsNamed(tt, "2 files failed to sync")); got != 0 {
		t.Fatalf("unexpected failure badge while syncing: %d", got)
	}
	// Settings-row badge click enters Settings > Sync list without clearing state.
	var sidebarBadge ui.AccessInfo
	for _, info := range syncingBadges {
		if sidebarBadge.Bounds.H == 0 || info.Bounds.Y > sidebarBadge.Bounds.Y {
			sidebarBadge = info
		}
	}
	b := sidebarBadge.Bounds
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if !app.settingsOpen || app.settingsTab != SettingsTabSync || app.settingsSyncHistoryOpen {
		t.Fatalf("settings badge should open Sync list, open=%v tab=%q history=%v", app.settingsOpen, app.settingsTab, app.settingsSyncHistoryOpen)
	}
	app.CloseSettingsModal()
	tt.Frame()
	syncingBadges = roleButtonsNamed(tt, "2 files syncing")
	// Content folder badge click opens path-scoped history.
	for _, info := range syncingBadges {
		b := info.Bounds
		if b.X > float32(app.sidebarWidth)+10 {
			tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			tt.Frame()
			break
		}
	}
	if !app.settingsOpen || !app.settingsSyncHistoryOpen || filepath.Clean(app.settingsSyncHistoryPath) != filepath.Clean(src) {
		t.Fatalf("syncing badge should open path-scoped history; open=%v history=%v path=%q", app.settingsOpen, app.settingsSyncHistoryOpen, app.settingsSyncHistoryPath)
	}
	if !tt.HasText(app.t("sync.history_empty_title")) {
		t.Fatalf("expected empty history while first transfers are still active: %v", tt.Texts())
	}
	// Release transfers: count remains 2 until both complete, then badges disappear.
	close(target.release)
	waitSyncCondition(t, 5*time.Second, "both files synced", func() bool {
		eng.Sync.SyncNow(v.ID)
		_, e1 := os.Stat(filepath.Join(tgt, "one.txt"))
		_, e2 := os.Stat(filepath.Join(tgt, "two.txt"))
		return e1 == nil && e2 == nil && eng.Sync.GlobalBadge().Kind == sonarsync.BadgeNone
	})
}
