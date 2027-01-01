package mainwin

import (
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

func TestPreviewRoutingPredicatesAndWidthMatrix(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	for plugin, want := range map[string]bool{
		"sonar.code":     true,
		"sonar.json":     true,
		"sonar.markdown": true,
		"sonar.table":    false,
		"":               false,
		"sonar.code2":    false,
	} {
		if got := devModeDefaultEditPlugin(plugin); got != want {
			t.Errorf("devModeDefaultEditPlugin(%q) = %v, want %v", plugin, got, want)
		}
	}

	webCases := []struct {
		name string
		pt   *PreviewTab
		want bool
	}{
		{"nil", nil, false},
		{"cloud-only", &PreviewTab{Plan: preview.Plan{Kind: preview.KindWebView, Entry: provider.Entry{Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly})}}}, false},
		{"inspector", &PreviewTab{ShowInspector: true, Plan: preview.Plan{Kind: preview.KindWebView, Entry: provider.Entry{Path: "/x"}}}, false},
		{"webview", &PreviewTab{Plan: preview.Plan{Kind: preview.KindWebView, Entry: provider.Entry{Path: "/x"}}}, true},
		{"cli", &PreviewTab{Plan: preview.Plan{Kind: preview.KindCLI, Entry: provider.Entry{Path: "/x"}}}, true},
		{"native", &PreviewTab{Plan: preview.Plan{Kind: preview.KindNative, Entry: provider.Entry{Path: "/x"}}}, false},
		{"native-table", &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativeTable, PluginID: "sonar.table", Entry: provider.Entry{Path: "/x.csv"}}}, false},
		{"incompatible", &PreviewTab{Plan: preview.Plan{Kind: preview.KindIncompatible, Entry: provider.Entry{Path: "/x"}}}, false},
	}
	for _, tc := range webCases {
		if got := tc.pt.needsWebView(); got != tc.want {
			t.Errorf("needsWebView(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	if got := (&PreviewTab{}).Title(); got != "" {
		t.Errorf("empty PreviewTab.Title() = %q", got)
	}
	if got := (&PreviewTab{DisplayTitle: "Pretty", Path: "/a/b.txt", Plan: preview.Plan{Entry: provider.Entry{Name: "b.txt"}}}).Title(); got != "Pretty" {
		t.Errorf("DisplayTitle = %q, want Pretty", got)
	}
	if got := (&PreviewTab{Path: "/a/b.txt", Plan: preview.Plan{Entry: provider.Entry{Name: "b.txt"}}}).Title(); got != "b.txt" {
		t.Errorf("entry name title = %q, want b.txt", got)
	}
	if got := (&PreviewTab{Path: "/a/b.txt"}).Title(); got != "b.txt" {
		t.Errorf("path base title = %q, want b.txt", got)
	}
	media := &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativeImage, Entry: provider.Entry{
		HostID: provider.LocalHostID, Path: filepath.Join(tmp, "pic.png"), Ext: ".png",
	}}}
	if !media.isRasterImage() || !media.isNativeImage() || media.needsWebView() {
		t.Fatal("local png native image tab should be a raster/native image without WebView")
	}
	video := &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativeVideo, PluginID: "native.video", Entry: provider.Entry{
		HostID: provider.LocalHostID, Path: filepath.Join(tmp, "clip.mp4"), Ext: ".mp4",
	}}}
	if video.isRasterImage() || video.isNativeImage() || video.needsWebView() {
		t.Fatal("video should be a native video preview, not an image or WebView")
	}
	pdfTab := &PreviewTab{Plan: preview.Plan{Kind: preview.KindNativePDF, PluginID: "sonar.pdf", Entry: provider.Entry{
		HostID: provider.LocalHostID, Path: filepath.Join(tmp, "doc.pdf"), Ext: ".pdf",
	}}}
	if pdfTab.isRasterImage() || pdfTab.isNativeImage() || pdfTab.needsWebView() {
		t.Fatal("pdf should be a native PDF preview without a WebView")
	}
	if !(&PreviewTab{Plan: preview.Plan{PluginID: "sonar.archive"}}).isArchive() {
		t.Fatal("sonar.archive tab should report isArchive")
	}

	metadataCases := []struct {
		name string
		pt   *PreviewTab
		want bool
	}{
		{"nil", nil, false},
		{"empty-path", &PreviewTab{Plan: preview.Plan{Entry: provider.Entry{IsDir: true}}}, false},
		{"cloud", &PreviewTab{Plan: preview.Plan{Entry: provider.Entry{Path: "/x", IsDir: true, Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly})}}}, false},
		{"directory", &PreviewTab{Plan: preview.Plan{Entry: provider.Entry{Path: filepath.Join(tmp, "folder1"), IsDir: true}}}, true},
		{"archive", &PreviewTab{Plan: preview.Plan{Entry: provider.Entry{Path: filepath.Join(tmp, "bundle.zip"), Name: "bundle.zip"}}}, true},
		{"regular", &PreviewTab{Plan: preview.Plan{Entry: provider.Entry{Path: filepath.Join(tmp, "a.go"), Name: "a.go"}}}, false},
	}
	for _, tc := range metadataCases {
		if got := app.previewTabIsMetadataOnly(tc.pt); got != tc.want {
			t.Errorf("previewTabIsMetadataOnly(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}

	// Width tier routing covers every branch used by the adaptive preview split.
	baseEntry := func(name string) provider.Entry {
		return provider.Entry{Path: filepath.Join(tmp, name), Name: name}
	}
	dirTabErr := &Tab{Dir: tmp, ErrMsg: "denied"}
	dirTabAccess := &Tab{Dir: tmp, DirAccess: &dirAccessIssue{}}
	tierCases := []struct {
		name   string
		dirTab *Tab
		pt     *PreviewTab
		want   PreviewWidthTier
	}{
		{"nil", nil, nil, PreviewTierNarrow},
		{"empty-path", nil, &PreviewTab{}, PreviewTierNarrow},
		{"changes", nil, &PreviewTab{Path: filepath.Join(tmp, "change.diff"), IsChanges: true}, PreviewTierWide},
		{"follows-dir-error", dirTabErr, &PreviewTab{Path: baseEntry("a.go").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: baseEntry("a.go")}}, PreviewTierNarrow},
		{"follows-dir-access", dirTabAccess, &PreviewTab{Path: baseEntry("a.go").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: baseEntry("a.go")}}, PreviewTierNarrow},
		{"pinned-ignores-dir-error", dirTabErr, &PreviewTab{Pinned: true, Path: baseEntry("a.go").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: baseEntry("a.go")}}, PreviewTierWide},
		{"cloud", nil, &PreviewTab{Path: baseEntry("x").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: provider.Entry{Path: baseEntry("x").Path, Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly})}}}, PreviewTierNarrow},
		{"incompatible", nil, &PreviewTab{Path: baseEntry("x.custom").Path, Plan: preview.Plan{Kind: preview.KindIncompatible, Entry: baseEntry("x.custom")}}, PreviewTierNarrow},
		{"directory", nil, &PreviewTab{Path: filepath.Join(tmp, "folder1"), Plan: preview.Plan{Kind: preview.KindNative, Entry: provider.Entry{Path: filepath.Join(tmp, "folder1"), IsDir: true}}}, PreviewTierNarrow},
		{"archive-metadata", nil, &PreviewTab{Path: baseEntry("bundle.zip").Path, Plan: preview.Plan{Kind: preview.KindNative, Entry: baseEntry("bundle.zip")}}, PreviewTierNarrow},
		{"inspector", nil, &PreviewTab{Path: baseEntry("a.go").Path, ShowInspector: true, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: baseEntry("a.go")}}, PreviewTierNarrow},
		{"native-text", nil, &PreviewTab{Path: baseEntry("c.txt").Path, NativeTextBody: "text", Plan: preview.Plan{Kind: preview.KindNative, Entry: baseEntry("c.txt")}}, PreviewTierWide},
		{"cli", nil, &PreviewTab{Path: baseEntry("tool").Path, Plan: preview.Plan{Kind: preview.KindCLI, Entry: baseEntry("tool")}}, PreviewTierWide},
		{"webview-code", nil, &PreviewTab{Path: baseEntry("a.go").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.code", Entry: baseEntry("a.go")}}, PreviewTierWide},
		{"webview-json", nil, &PreviewTab{Path: baseEntry("a.json").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.json", Entry: baseEntry("a.json")}}, PreviewTierWide},
		{"webview-markdown", nil, &PreviewTab{Path: baseEntry("a.md").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.markdown", Entry: baseEntry("a.md")}}, PreviewTierWide},
		{"webview-pdf", nil, &PreviewTab{Path: baseEntry("a.pdf").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.pdf", Entry: baseEntry("a.pdf")}}, PreviewTierWide},
		{"webview-table", nil, &PreviewTab{Path: baseEntry("a.csv").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.table", Entry: baseEntry("a.csv")}}, PreviewTierWide},
		{"native-table", nil, &PreviewTab{Path: baseEntry("a.csv").Path, Plan: preview.Plan{Kind: preview.KindNativeTable, PluginID: "sonar.table", Entry: baseEntry("a.csv")}}, PreviewTierWide},
		{"webview-excel", nil, &PreviewTab{Path: baseEntry("a.xlsx").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.excel", Entry: baseEntry("a.xlsx")}}, PreviewTierWide},
		{"webview-word", nil, &PreviewTab{Path: baseEntry("a.docx").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.word", Entry: baseEntry("a.docx")}}, PreviewTierWide},
		{"native-pdf", nil, &PreviewTab{Path: baseEntry("a.pdf").Path, Plan: preview.Plan{Kind: preview.KindNativePDF, PluginID: "sonar.pdf", Entry: baseEntry("a.pdf")}}, PreviewTierWide},
		{"native-image", nil, &PreviewTab{Path: baseEntry("a.png").Path, Plan: preview.Plan{Kind: preview.KindNativeImage, Entry: baseEntry("a.png")}}, PreviewTierStandard},
		{"native-video", nil, &PreviewTab{Path: baseEntry("clip.mp4").Path, Plan: preview.Plan{Kind: preview.KindNativeVideo, PluginID: "native.video", Entry: baseEntry("clip.mp4")}}, PreviewTierStandard},
		{"native-audio", nil, &PreviewTab{Path: baseEntry("song.mp3").Path, Plan: preview.Plan{Kind: preview.KindNativeAudio, PluginID: "native.audio", Entry: baseEntry("song.mp3")}}, PreviewTierStandard},
		{"webview-archive-metadata", nil, &PreviewTab{Path: baseEntry("a.zip").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.archive", Entry: baseEntry("a.zip")}}, PreviewTierNarrow},
		{"webview-archive-inner", nil, &PreviewTab{Path: baseEntry("inner.txt").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.archive", Entry: baseEntry("inner.txt")}}, PreviewTierStandard},
		{"webview-other", nil, &PreviewTab{Path: baseEntry("a.bin").Path, Plan: preview.Plan{Kind: preview.KindWebView, PluginID: "third.party", Entry: baseEntry("a.bin")}}, PreviewTierStandard},
		{"native", nil, &PreviewTab{Path: baseEntry("a.bin").Path, Plan: preview.Plan{Kind: preview.KindNative, Entry: baseEntry("a.bin")}}, PreviewTierNarrow},
	}
	for _, tc := range tierCases {
		if got := app.previewTabWidthTier(tc.dirTab, tc.pt); got != tc.want {
			t.Errorf("previewTabWidthTier(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestReplaceURLQueryParamGolden(t *testing.T) {
	cases := []struct {
		raw, key, val, want string
	}{
		{"", "theme", "dark", ""},
		{"https://preview.local/index.html", "theme", "dark", "https://preview.local/index.html?theme=dark"},
		{"https://preview.local/index.html?token=a", "theme", "dark", "https://preview.local/index.html?token=a&theme=dark"},
		{"https://preview.local/index.html?theme=light&lang=en", "theme", "dark", "https://preview.local/index.html?theme=dark&lang=en"},
		{"https://preview.local/index.html?lang=en&theme=light", "theme", "dark", "https://preview.local/index.html?lang=en&theme=dark"},
		{"https://preview.local/index.html?theme=light", "theme", "dark", "https://preview.local/index.html?theme=dark"},
		{"https://preview.local/index.html?lang=en", "lang", "zh-CN", "https://preview.local/index.html?lang=zh-CN"},
		{"https://preview.local/index.html?theme=&lang=en", "theme", "light", "https://preview.local/index.html?theme=light&lang=en"},
	}
	for _, tc := range cases {
		if got := replaceURLQueryParam(tc.raw, tc.key, tc.val); got != tc.want {
			t.Errorf("replaceURLQueryParam(%q,%q,%q) = %q, want %q", tc.raw, tc.key, tc.val, got, tc.want)
		}
	}
}

func TestPreviewPaneTabLookupHelpers(t *testing.T) {
	pinned := &PreviewTab{ID: 1, HostID: provider.LocalHostID, Path: "/tmp/a.go", Pinned: true}
	ephemeral := &PreviewTab{ID: 2, HostID: provider.LocalHostID, Path: "/tmp/b.md", Pinned: false}
	pane := &PreviewPane{ID: 7, Tabs: []*PreviewTab{pinned, ephemeral}, ActiveIdx: 1}
	if pane.activeTab() != ephemeral {
		t.Fatal("activeTab did not return ActiveIdx tab")
	}
	if idx, tab := pane.findTabByID(2); idx != 1 || tab != ephemeral {
		t.Fatalf("findTabByID(2) = %d/%p", idx, tab)
	}
	if idx, tab := pane.findTabByPath(provider.LocalHostID, "/tmp/./a.go"); idx != 0 || tab != pinned {
		t.Fatalf("findTabByPath cleaned lookup = %d/%p, want 0/pinned", idx, tab)
	}
	if idx, tab := pane.findTabByPath(provider.LocalHostID, "/tmp/missing"); idx != -1 || tab != nil {
		t.Fatalf("findTabByPath missing = %d/%p", idx, tab)
	}
	if idx, tab := pane.findEphemeralTab(); idx != 1 || tab != ephemeral {
		t.Fatalf("findEphemeralTab = %d/%p", idx, tab)
	}
	pane.ActiveIdx = -5
	if pane.activeTab() != pinned {
		t.Fatal("negative ActiveIdx should clamp to 0")
	}
	pane.ActiveIdx = 99
	if pane.activeTab() != ephemeral {
		t.Fatal("oversized ActiveIdx should clamp to last tab")
	}
	var nilPane *PreviewPane
	if nilPane.activeTab() != nil {
		t.Fatal("nil pane activeTab should be nil")
	}
	if idx, tab := nilPane.findTabByID(1); idx != -1 || tab != nil {
		t.Fatal("nil pane lookups should be empty")
	}
}

func TestPreviewDirtyConfirmSavedAndApplyState(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	entA, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("stat a.go failed")
	}
	entB, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "b.md"))
	if !ok {
		t.Fatal("stat b.md failed")
	}
	app.openFileInNewPreviewTab(entA)
	pt1 := app.activePreviewTab()
	app.openFileInNewPreviewTab(entB)
	pt2 := app.activePreviewTab()
	if pt1 == nil || pt2 == nil || pt1 == pt2 {
		t.Fatalf("expected two preview tabs, got %p/%p", pt1, pt2)
	}
	if pt1.Plan.Token == "" || pt2.Plan.Token == "" {
		t.Fatalf("preview tokens missing: %q/%q", pt1.Plan.Token, pt2.Plan.Token)
	}

	pt1.Dirty = true
	pt2.Dirty = true
	if got := app.dirtyPreviewTabCount([]*PreviewTab{nil, pt1, pt2}); got != 2 {
		t.Fatalf("dirtyPreviewTabCount = %d, want 2", got)
	}
	if dirty := app.dirtyPreviewTabsInDirTab(app.curTab()); len(dirty) != 2 {
		t.Fatalf("dirtyPreviewTabsInDirTab = %d, want 2", len(dirty))
	}
	if dirty := app.allDirtyPreviewTabs(); len(dirty) != 2 {
		t.Fatalf("allDirtyPreviewTabs = %d, want 2", len(dirty))
	}

	discarded := 0
	app.confirmDiscardDirtyPreviewTabs([]*PreviewTab{pt1, pt2}, func() { discarded++ })
	if !app.hasConfirmRequests() {
		t.Fatal("expected discard confirmation for multiple dirty tabs")
	}
	req := app.currentConfirm()
	if req.title != app.t("preview.dirty_close_title") ||
		req.message != app.tf("preview.dirty_close_message_many", 2) ||
		req.action != app.t("preview.discard_changes") ||
		req.cancel != app.t("dialog.cancel") || !req.destructive {
		t.Fatalf("unexpected dirty confirmation request: %+v", req)
	}
	if discarded != 0 {
		t.Fatal("discard callback ran before confirmation")
	}
	app.resolveConfirm(req, false)
	if discarded != 0 || app.hasConfirmRequests() {
		t.Fatalf("cancel dirty discard: discarded=%d pending=%v", discarded, app.hasConfirmRequests())
	}

	app.confirmDiscardDirtyPreviewTabs([]*PreviewTab{pt1}, func() { discarded++ })
	req = app.currentConfirm()
	if req == nil || req.message != app.t("preview.dirty_close_message") {
		t.Fatalf("single dirty tab confirmation = %+v", req)
	}
	app.resolveConfirm(req, true)
	if discarded != 1 {
		t.Fatalf("confirmed dirty discard callback count = %d, want 1", discarded)
	}

	// No dirty tabs runs the callback synchronously without a dialog.
	app.confirmDiscardDirtyPreviewTabs([]*PreviewTab{nil}, func() { discarded++ })
	if discarded != 2 || app.hasConfirmRequests() {
		t.Fatalf("clean discard path: discarded=%d pending=%v", discarded, app.hasConfirmRequests())
	}

	// applyPreviewSaved clears only the matching host/path and leaves others dirty.
	pt1.Dirty, pt2.Dirty = true, true
	app.applyPreviewSaved(provider.LocalHostID, pt1.Path)
	if pt1.Dirty || !pt2.Dirty {
		t.Fatalf("applyPreviewSaved wrong state: pt1=%v pt2=%v", pt1.Dirty, pt2.Dirty)
	}
	app.applyPreviewSaved(provider.LocalHostID, filepath.Join(tmp, "other.txt"))
	if !pt2.Dirty {
		t.Fatal("saving unrelated path cleared pt2 dirty flag")
	}

	// Runtime state update can pin an auto-entered edit tab once it becomes dirty,
	// and clears edit mode when the runtime reports a block reason.
	pt2.Dirty = false
	pt2.EditMode = true
	pt2.Pinned = false
	pt2.EditBlockReason = ""
	app.applyPreviewState(preview.PreviewState{Token: pt2.Plan.Token, Dirty: true, EditAvailable: true})
	if !pt2.Dirty || !pt2.Pinned || !pt2.EditMode {
		t.Fatalf("dirty edit state = dirty:%v pinned:%v edit:%v", pt2.Dirty, pt2.Pinned, pt2.EditMode)
	}
	app.applyPreviewState(preview.PreviewState{Token: pt2.Plan.Token, Dirty: false, EditAvailable: false, EditBlockReason: "too_large"})
	if pt2.EditMode || pt2.Dirty || pt2.EditBlockReason != "too_large" {
		t.Fatalf("blocked edit state = edit:%v dirty:%v reason:%q", pt2.EditMode, pt2.Dirty, pt2.EditBlockReason)
	}
	// Unknown tokens are ignored.
	beforeDirty := pt2.Dirty
	app.applyPreviewState(preview.PreviewState{Token: "missing-token", Dirty: true})
	if pt2.Dirty != beforeDirty {
		t.Fatal("unknown token changed preview state")
	}
}
