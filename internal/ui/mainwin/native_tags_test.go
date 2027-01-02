package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/nativetag"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/store"
	"github.com/egoist/mygo/ui"
)

type fakeNativeProvider struct {
	*local.Provider
	mu   sync.Mutex
	tags map[string][]provider.NativeTag
}

func newFakeNativeProvider(tags map[string][]provider.NativeTag) *fakeNativeProvider {
	copied := make(map[string][]provider.NativeTag, len(tags))
	for path, tags := range tags {
		copied[path] = append([]provider.NativeTag(nil), tags...)
	}
	return &fakeNativeProvider{Provider: local.New(nil), tags: copied}
}

func (p *fakeNativeProvider) Capabilities() provider.Capabilities {
	caps := p.Provider.Capabilities()
	caps.NativeTags = true
	caps.Indexed = true
	return caps
}

func (p *fakeNativeProvider) attach(ent provider.Entry) provider.Entry {
	p.mu.Lock()
	tags, ok := p.tags[ent.Path]
	p.mu.Unlock()
	ent.NativeTags = append([]provider.NativeTag(nil), tags...)
	ent.NativeTagsKnown = ok
	return ent
}

func (p *fakeNativeProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	entries, err := p.Provider.ListDir(ctx, path)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i] = p.attach(entries[i])
	}
	return entries, nil
}

func (p *fakeNativeProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	ent, err := p.Provider.Stat(ctx, path)
	if err != nil {
		return provider.Entry{}, err
	}
	return p.attach(ent), nil
}

func (p *fakeNativeProvider) ReadNativeTags(_ context.Context, path string) ([]provider.NativeTag, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	tags, ok := p.tags[path]
	if !ok {
		return nil, nil
	}
	return append([]provider.NativeTag(nil), tags...), nil
}

func (p *fakeNativeProvider) WriteNativeTags(_ context.Context, path string, tags []provider.NativeTag) error {
	if err := nativetag.Validate(tags); err != nil {
		return err
	}
	p.mu.Lock()
	p.tags[path] = append([]provider.NativeTag(nil), tags...)
	p.mu.Unlock()
	return nil
}

func (p *fakeNativeProvider) snapshot(path string) []provider.NativeTag {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]provider.NativeTag(nil), p.tags[path]...)
}

func newNativeTagUIApp(t *testing.T) (*App, *engine.Engine, string, *fakeNativeProvider) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	alpha := filepath.Join(root, "alpha.txt")
	beta := filepath.Join(root, "beta.txt")
	gamma := filepath.Join(root, "gamma.txt")
	fake := newFakeNativeProvider(map[string][]provider.NativeTag{
		alpha: {{Name: "Work", Color: 2}},
		beta:  {{Name: "Work", Color: 6}},
		gamma: {},
	})

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		DisableWatcher: true,
		DeferIndexing:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Close() })
	eng.Registry.Register(fake)
	now := time.Now().Unix()
	if err := eng.Store.UpsertFiles(context.Background(), []store.FileRecord{
		{HostID: "local", Path: alpha, ParentPath: root, Name: "alpha.txt", Ext: ".txt", Size: 9, ModTimeNs: 100, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work", Color: 2}}},
		{HostID: "local", Path: beta, ParentPath: root, Name: "beta.txt", Ext: ".txt", Size: 8, ModTimeNs: 200, IndexedAt: now,
			NativeTagsKnown: true, NativeTags: []provider.NativeTag{{Name: "Work", Color: 6}}},
		{HostID: "local", Path: gamma, ParentPath: root, Name: "gamma.txt", Ext: ".txt", Size: 9, ModTimeNs: 300, IndexedAt: now,
			NativeTagsKnown: true},
	}); err != nil {
		t.Fatal(err)
	}
	app := NewAppForHost(eng, provider.LocalHostID, root)
	return app, eng, root, fake
}

func TestNativeTagSidebarColumnAndCollectionPage(t *testing.T) {
	app, _, _, _ := newNativeTagUIApp(t)
	if !app.eng.NativeTagIndexSupported(provider.LocalHostID) {
		t.Fatal("fake provider should expose an indexed native tag host")
	}
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if len(app.nativeTags) != 1 || app.nativeTags[0].Name != "Work" || app.nativeTags[0].Count != 2 {
		t.Fatalf("unexpected onboarding tags: %+v", app.nativeTags)
	}
	if !tt.HasText(app.t("onboarding.tags")) || !tt.HasText("#Work") {
		t.Fatalf("expected Tags card and tag chip to render on Onboarding")
	}

	native, extra, color, ok := app.entryNativeTagDisplay(provider.Entry{
		HostID: provider.LocalHostID, NativeTags: []provider.NativeTag{{Name: "Work", Color: 2}}, NativeTagsKnown: true,
	})
	if !ok || native != "Work" || extra != 0 || color != 2 {
		t.Fatalf("native display = %q +%d color=%d ok=%v", native, extra, color, ok)
	}
	if tag, _, _, _ := app.entryNativeTagDisplay(provider.Entry{
		HostID: provider.LocalHostID, NativeTagsKnown: true,
	}); tag != "" {
		t.Fatalf("native-capable host without tags must render no tag, got %q", tag)
	}
	if tag, _, _, _ := app.entryNativeTagDisplay(provider.Entry{
		HostID: provider.HostID("ssh-mac"),
	}); tag != "" {
		t.Fatalf("host without native tag support must render no tag, got %q", tag)
	}
	if tag, extra, _, ok := app.entryNativeTagDisplay(provider.Entry{
		HostID: provider.LocalHostID, NativeTagsKnown: true,
		NativeTags: []provider.NativeTag{{Name: "One"}, {Name: "Two"}, {Name: "Three"}},
	}); tag != "One" || extra != 2 || !ok {
		t.Fatalf("expected first native tag +2, got %q +%d ok=%v", tag, extra, ok)
	}

	tab := app.curTab()
	app.navigateNativeTag(tab, app.nativeTags[0])
	if !tab.nativeTagView() || tab.NativeTagKey != "work" || tab.CategoryID == "" {
		t.Fatalf("expected native tag collection tab, got category=%q key=%q", tab.CategoryID, tab.NativeTagKey)
	}
	if len(tab.Filtered) != 2 {
		t.Fatalf("expected 2 tagged files, got %+v", tab.Filtered)
	}
	tab.FilterText = "alpha"
	app.loadCategoryPage(tab, false, true)
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "alpha.txt" {
		t.Fatalf("unexpected filtered tag page: %+v", tab.Filtered)
	}
	tt.Frame()
	if !tt.HasText("#Work") {
		t.Fatalf("expected collection breadcrumb to show native tag")
	}
}

func TestNativeTagInlineRendersWithoutTagColumn(t *testing.T) {
	app, _, _, _ := newNativeTagUIApp(t)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("#Work") {
		t.Fatalf("expected inline Finder tag text; texts=%v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if text == "Tag" || strings.HasPrefix(text, "Tag ") {
			t.Fatalf("independent Tag column header still rendered; texts=%v", tt.Texts())
		}
	}
}

func TestQuickJumpUsesNativeTagDisplayRules(t *testing.T) {
	app, _, root, _ := newNativeTagUIApp(t)
	app.quickOpen = true
	app.quickQuery = "doc"
	app.quickResultsQ = "doc"
	app.quickPendingQ = "doc"
	app.quickResultsValid = true
	app.quickHits = []search.Hit{
		{
			HostID:     provider.LocalHostID,
			Path:       filepath.Join(root, "alpha.txt"),
			Name:       "alpha.txt",
			NativeTags: []provider.NativeTag{{Name: "NativeOnly", Color: 4}},
		},
		{
			HostID: provider.HostID("legacy-mac"),
			Path:   filepath.Join(root, "beta.txt"),
			Name:   "beta.txt",
		},
	}

	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText("#NativeOnly") {
		t.Fatal("expected the Finder tag in Quick Jump")
	}
	if tt.HasText("#docsonly") || tt.HasText("#legacy-ai") {
		t.Fatal("retired AI tags must not render in Quick Jump")
	}
}

func TestCrossHostTransferNoteWarnsWhenNativeTagsAreSkipped(t *testing.T) {
	app, _, _, _ := newNativeTagUIApp(t)
	note := app.crossHostTransferNote(provider.LocalHostID, provider.HostID("legacy-mac"), "Transferred 1 item")
	if !strings.Contains(note, "Transferred 1 item") ||
		!strings.Contains(note, "Finder tags were not copied") ||
		!strings.Contains(note, "@legacy-mac") {
		t.Fatalf("unexpected transfer note: %q", note)
	}
	if got := app.crossHostTransferNote(provider.LocalHostID, provider.LocalHostID, "same host"); got != "same host" {
		t.Fatalf("same-host note should be unchanged, got %q", got)
	}
}

func TestNativeTagCollectionRefreshesAfterIndexSync(t *testing.T) {
	app, eng, root, fake := newNativeTagUIApp(t)
	app.ensureNativeTagsLoaded(provider.LocalHostID)
	tab := app.curTab()
	app.navigateNativeTag(tab, app.nativeTags[0])
	if len(tab.Filtered) != 2 {
		t.Fatalf("expected two Work-tagged files, got %+v", tab.Filtered)
	}

	gamma := filepath.Join(root, "gamma.txt")
	fake.mu.Lock()
	fake.tags[gamma] = []provider.NativeTag{{Name: "Work", Color: 4}}
	fake.mu.Unlock()
	if _, err := eng.SyncNativeTagsForEntries(context.Background(), provider.LocalHostID, []provider.Entry{{
		HostID: provider.LocalHostID, Path: gamma, NativeTagsKnown: true,
		NativeTags: []provider.NativeTag{{Name: "Work", Color: 4}},
	}}); err != nil {
		t.Fatal(err)
	}

	app.refreshNativeTagsFromIndex()
	if got := app.nativeTagCount("work"); got != 3 {
		t.Fatalf("sidebar count after index sync = %d, want 3", got)
	}
	if len(tab.Filtered) != 3 {
		t.Fatalf("native tag collection did not refresh after index sync: %+v", tab.Filtered)
	}
}

func TestNativeTagPickerTriStateApplyUndoAndCancel(t *testing.T) {
	app, eng, root, fake := newNativeTagUIApp(t)
	tab := app.curTab()
	tab.SelectedSet = map[string]bool{
		filepath.Join(root, "alpha.txt"): true,
		filepath.Join(root, "beta.txt"):  true,
		filepath.Join(root, "gamma.txt"): true,
	}
	app.openNativeTagPicker(tab, tab.Entries[0])
	if !app.nativeTagPickerOpen || len(app.nativeTagPickerPaths) != 3 {
		t.Fatalf("picker not opened for three files: open=%v paths=%v", app.nativeTagPickerOpen, app.nativeTagPickerPaths)
	}
	workIdx := -1
	for i, tag := range app.nativeTagPickerTags {
		if tag.Key == "work" {
			workIdx = i
			break
		}
	}
	if workIdx < 0 || app.nativeTagPickerTags[workIdx].State != 2 {
		t.Fatalf("expected mixed tri-state for Work, got %+v", app.nativeTagPickerTags)
	}
	app.toggleNativeTagPickerTag(workIdx) // mixed -> checked
	app.nativeTagPickerNewName = "New Tag"
	app.nativeTagPickerNewColor = 5
	app.addNativeTagFromPicker()
	app.applyNativeTagPicker()

	for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
		tags := fake.snapshot(filepath.Join(root, name))
		got := make(map[string]uint8, len(tags))
		for _, tag := range tags {
			got[tag.Name] = tag.Color
		}
		if len(tags) != 2 || got["Work"] != 2 || got["New Tag"] != 5 {
			t.Fatalf("%s tags after apply = %+v", name, tags)
		}
	}

	label, err := eng.FileOps.Undo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if label == "" {
		t.Fatal("expected a compound native tag undo label")
	}
	if got := fake.snapshot(filepath.Join(root, "alpha.txt")); len(got) != 1 || got[0] != (provider.NativeTag{Name: "Work", Color: 2}) {
		t.Fatalf("alpha not restored by one undo: %+v", got)
	}
	if got := fake.snapshot(filepath.Join(root, "beta.txt")); len(got) != 1 || got[0] != (provider.NativeTag{Name: "Work", Color: 6}) {
		t.Fatalf("beta not restored by one undo: %+v", got)
	}
	if got := fake.snapshot(filepath.Join(root, "gamma.txt")); len(got) != 0 {
		t.Fatalf("gamma not restored by one undo: %+v", got)
	}
	app.refreshNativeTagSummaries(provider.LocalHostID)

	// Reopening and dismissing the picker must never write.
	tab = app.curTab()
	tab.SelectedSet = map[string]bool{filepath.Join(root, "alpha.txt"): true}
	app.openNativeTagPicker(tab, tab.Entries[0])
	for i, tag := range app.nativeTagPickerTags {
		if tag.Key == "work" {
			app.toggleNativeTagPickerTag(i)
			break
		}
	}
	app.nativeTagPickerOpen = false
	if got := fake.snapshot(filepath.Join(root, "alpha.txt")); len(got) != 1 || got[0].Name != "Work" {
		t.Fatalf("cancel wrote tags: %+v", got)
	}

	// Inspector may open the picker from a synthetic tab whose Entries are not
	// loaded; the selected entry's own tags must still seed the candidate list.
	app.openNativeTagPicker(&Tab{HostID: provider.LocalHostID, Dir: root}, tab.Entries[0])
	if len(app.nativeTagPickerPaths) != 1 || len(app.nativeTagPickerTags) == 0 {
		t.Fatalf("inspector picker did not seed from the entry: paths=%v tags=%+v", app.nativeTagPickerPaths, app.nativeTagPickerTags)
	}
	workState := -1
	for _, tag := range app.nativeTagPickerTags {
		if tag.Key == "work" {
			workState = tag.State
			break
		}
	}
	if workState != 1 {
		t.Fatalf("inspector picker tags = %+v", app.nativeTagPickerTags)
	}
	app.nativeTagPickerOpen = false

	// Same-host sidebar drop adds the host's dominant tag color as one undo step.
	gamma := filepath.Join(root, "gamma.txt")
	var work store.NativeTagSummary
	for _, summary := range app.nativeTags {
		if summary.Key == "work" {
			work = summary
			break
		}
	}
	if work.Key == "" {
		t.Fatalf("Work tag summary missing after undo: %+v", app.nativeTags)
	}
	app.applyNativeTagToPaths(provider.LocalHostID, []string{gamma}, work)
	if got := fake.snapshot(gamma); len(got) != 1 || got[0] != (provider.NativeTag{Name: "Work", Color: 2}) {
		t.Fatalf("drop tag = %+v, want dominant color 2", got)
	}
}

func TestNativeTagTopbarInlineSearch(t *testing.T) {
	app, _, _, _ := newNativeTagUIApp(t)
	app.setPreviewOpen(false)
	app.setSidebarOpen(false)
	app.ensureNativeTagsLoaded(provider.LocalHostID)

	var workTag store.NativeTagSummary
	for _, summary := range app.nativeTags {
		if summary.Key == "work" {
			workTag = summary
			break
		}
	}
	if workTag.Key == "" {
		t.Fatal("expected Work native tag summary")
	}

	tab := app.curTab()
	app.navigateNativeTag(tab, workTag)
	if len(tab.Filtered) != 2 {
		t.Fatalf("expected 2 Work-tagged files, got %+v", tab.Filtered)
	}

	tt := ui.NewTester(app.View, 800, 650)
	tt.Frame()

	// Standalone full-width filter bar below the topbar must not be rendered.
	if tt.HasText(app.t("pane.filter_placeholder")) {
		t.Fatal("native tag view must not render the standalone filter bar below the topbar")
	}

	searchTip := app.tf("native_tags.find_tip", app.ShortcutDisplay(shortcut.ActionFind))
	searchBtn, ok := tt.AccessByRole(ui.RoleButton, searchTip)
	if !ok {
		t.Fatalf("expected topbar search button %q in native tag view", searchTip)
	}
	if searchBtn.Bounds.Y >= dirPaneTabsHeaderHeight {
		t.Fatalf("native tag search button should sit in the feature bar: %+v", searchBtn.Bounds)
	}
	if tab.SearchOpen {
		t.Fatal("native tag inline search should start collapsed")
	}

	// Click search button to expand capsule and focus input.
	if err := tt.Click(searchTip); err != nil {
		t.Fatal(err)
	}
	if !tab.SearchOpen || !tt.Focused(app.t("native_tags.find")) {
		t.Fatal("clicking native tag search button should open and focus the topbar search input")
	}

	// Typing filters tagged files in real time.
	tt.Type("beta")
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "beta.txt" {
		t.Fatalf("expected beta.txt after typing query, got %+v", tab.Filtered)
	}

	// Non-matching query displays native_tags.no_matches.
	tt.Type("zzz")
	tt.Frame()
	if len(tab.Filtered) != 0 || !tt.HasText(app.t("native_tags.no_matches")) {
		t.Fatalf("expected %q for empty search results, filtered=%d", app.t("native_tags.no_matches"), len(tab.Filtered))
	}

	// Escape closes search, clears query, and restores all tagged items.
	tt.Key(0, ui.KeyEscape)
	if tab.SearchOpen || tab.FilterText != "" || len(tab.Filtered) != 2 {
		t.Fatalf("Escape did not close and restore tag items: open=%v query=%q filtered=%d", tab.SearchOpen, tab.FilterText, len(tab.Filtered))
	}

	// Cmd+F opens search again, and close button closes and clears it.
	tt.Key(ui.Cmd, ui.KeyF)
	if !tab.SearchOpen || !tt.Focused(app.t("native_tags.find")) {
		t.Fatal("Cmd+F should open and focus native tag search input")
	}
	tt.Type("alpha")
	if len(tab.Filtered) != 1 || tab.Filtered[0].Name != "alpha.txt" {
		t.Fatalf("expected alpha.txt after Cmd+F + Type, got %+v", tab.Filtered)
	}
	if err := tt.Click(app.t("native_tags.close_search")); err != nil {
		t.Fatal(err)
	}
	if tab.SearchOpen || tab.FilterText != "" || len(tab.Filtered) != 2 {
		t.Fatalf("close button did not close and clear tag search: open=%v query=%q filtered=%d", tab.SearchOpen, tab.FilterText, len(tab.Filtered))
	}

	// Clicking outside while query is empty collapses the search capsule without reloading.
	genBefore := tab.CategoryGen
	tt.Key(ui.Cmd, ui.KeyF)
	if !tab.SearchOpen {
		t.Fatal("Cmd+F should open native tag search")
	}
	tt.ClickAt(40, 200)
	tt.Frame()
	if tab.SearchOpen {
		t.Fatal("clicking outside empty native tag search should collapse it")
	}
	if tab.CategoryGen != genBefore {
		t.Fatalf("closing empty native tag search should not reload category: gen before=%d after=%d", genBefore, tab.CategoryGen)
	}
}

func TestNativeTagSidebarStaysLocalOnRemoteHost(t *testing.T) {
	app, eng, _, _ := newNativeTagUIApp(t)
	host := &stubRemoteProvider{
		id: "ssh-remote", name: "remote-box", kind: "ssh",
		homeDir: "/home/remote", online: true,
		entries: []provider.Entry{{HostID: "ssh-remote", Path: "/home/remote/a.txt", Name: "a.txt"}},
	}
	eng.Registry.Register(host)
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)
	if !tt.HasText(app.t("onboarding.tags")) || !tt.HasText("#Work") {
		t.Fatal("expected local native tag chips on Onboarding")
	}

	app.SelectDevice(host.id, host.homeDir)
	tt.Frame()
	if app.curTab().HostID != host.id {
		t.Fatalf("expected remote tab, got %s", app.curTab().HostID)
	}
	openOnboardingForTest(t, app, tt)
	if !tt.HasText("#Work") {
		t.Fatal("local native tag chips should stay visible on remote host")
	}
	if err := tt.Click("#Work"); err != nil {
		t.Fatalf("click local tag from remote host: %v", err)
	}
	tt.Frame()
	tab := app.curTab()
	if tab.HostID != provider.LocalHostID || !tab.nativeTagView() || tab.NativeTagKey != "work" {
		t.Fatalf("expected local native tag collection, got host=%s tag=%q view=%v", tab.HostID, tab.NativeTagKey, tab.nativeTagView())
	}
}
