package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestNativeTableRoutingAndTypedCSVLoad(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	gbk, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("姓名;城市;备注\n张三;北京;测试\n李四;上海;数据\n"))
	if err != nil {
		t.Fatal(err)
	}
	csvPath := filepath.Join(tmp, "people.csv")
	if err := os.WriteFile(csvPath, gbk, 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, csvPath)
	if pt.Plan.Kind != preview.KindNativeTable || pt.Plan.PluginID != "sonar.table" || pt.Plan.URL != "" || pt.Plan.Token == "" || pt.Plan.Editable {
		t.Fatalf("unexpected native table plan: %+v", pt.Plan)
	}
	if pt.needsWebView() || pt.WV != nil {
		t.Fatal("native table must not mount a WebView")
	}
	doc := pt.nativeTable
	if doc == nil || !doc.loaded || doc.err != "" || doc.data.Encoding != "GB18030" || doc.data.Delimiter != ";" {
		t.Fatalf("unexpected native table doc: %+v", doc)
	}
	if len(doc.data.Headers) != 3 || doc.data.Headers[0] != "姓名" || len(doc.viewRows) != 2 || doc.data.Rows[1][1] != "上海" {
		t.Fatalf("unexpected parsed CSV data: %+v", doc.data)
	}
	if !app.previewUsesFloatingActions(pt) || !app.previewFloatingActionsVisible(nil, pt) {
		t.Fatal("native table must keep the readonly data floating action group")
	}

	// TSV auto-detection defaults to tab.
	tsvPath := filepath.Join(tmp, "items.tsv")
	if err := os.WriteFile(tsvPath, []byte("name\tqty\napple\t3\npear\t5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tsvTab := openPreviewForTestFile(t, app, tsvPath)
	if tsvTab.Plan.Kind != preview.KindNativeTable || tsvTab.nativeTable == nil || !tsvTab.nativeTable.loaded {
		t.Fatalf("expected native TSV table, got %+v", tsvTab.Plan)
	}
	if tsvTab.nativeTable.data.Delimiter != "\t" || tsvTab.nativeTable.data.Rows[0][1] != "3" {
		t.Fatalf("unexpected TSV parse: %+v", tsvTab.nativeTable.data)
	}

	// Third-party plugins and CLI plans are not hijacked by the built-in upgrade.
	ent, ok := app.statEntryForPreview(provider.LocalHostID, csvPath)
	if !ok {
		t.Fatal("failed to stat CSV")
	}
	third := preview.Plan{Kind: preview.KindWebView, PluginID: "third.party", Token: "tok", URL: "http://x", Editable: true, Entry: ent}
	if got := app.previewPlanForEntry(ent, third); got.Kind != preview.KindWebView || got.PluginID != "third.party" || got.URL != "http://x" {
		t.Fatalf("third-party plan was hijacked: %+v", got)
	}
	cli := preview.Plan{Kind: preview.KindCLI, PluginID: "cli.psql", Token: "tok", URL: "http://cli", Entry: ent}
	if got := app.previewPlanForEntry(ent, cli); got.Kind != preview.KindCLI || got.PluginID != "cli.psql" {
		t.Fatalf("CLI plan was hijacked: %+v", got)
	}
	upgrade := preview.Plan{Kind: preview.KindWebView, PluginID: "sonar.table", Token: "tbl", URL: "http://plugin", Editable: false, Entry: ent}
	got := app.previewPlanForEntry(ent, upgrade)
	if got.Kind != preview.KindNativeTable || got.PluginID != "sonar.table" || got.Token != "tbl" || got.URL != "" || got.Editable {
		t.Fatalf("unexpected upgraded plan: %+v", got)
	}

	// Remote SSH, daemon and S3 previews share the same native route and typed load.
	ssh := newNativeCodeStubProvider("ssh-table", "ssh", map[string][]byte{
		"/srv/table.csv": []byte("name,value\nalpha,1\nbeta,2\n"),
	})
	daemon := newNativeCodeStubProvider("daemon-table", "daemon", map[string][]byte{
		"/work/tab.tsv": []byte("name\tvalue\ngamma\t3\n"),
	})
	s3 := newNativeCodeStubProvider("s3-table", "s3", map[string][]byte{
		"/bucket/data.csv": []byte("name,value\ndelta,4\n"),
	})
	app.eng.Registry.Register(ssh)
	app.eng.Registry.Register(daemon)
	app.eng.Registry.Register(s3)

	for _, tc := range []struct {
		host provider.HostID
		path string
	}{{ssh.id, "/srv/table.csv"}, {daemon.id, "/work/tab.tsv"}, {s3.id, "/bucket/data.csv"}} {
		remoteTab := openStubPreview(t, app, tc.host, tc.path)
		if remoteTab.Plan.Kind != preview.KindNativeTable || remoteTab.Plan.PluginID != "sonar.table" || remoteTab.Plan.URL != "" || remoteTab.Plan.Editable {
			t.Fatalf("unexpected remote plan for %s: %+v", tc.host, remoteTab.Plan)
		}
		if remoteTab.needsWebView() || remoteTab.WV != nil || remoteTab.nativeTable == nil || !remoteTab.nativeTable.loaded {
			t.Fatalf("remote native table did not load for %s: doc=%+v", tc.host, remoteTab.nativeTable)
		}
		if len(remoteTab.nativeTable.data.Rows) == 0 {
			t.Fatalf("remote table %s has no rows", tc.host)
		}
	}
}

func TestNativeTableViewFilterSortDelimiterAndLoadMore(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	csvPath := filepath.Join(tmp, "sales.csv")
	body := "name,amount,city\nAlice,100,Beijing\nBob,20,Shanghai\nAlice2,9,Beijing\nCara,1000,Shenzhen\n"
	if err := os.WriteFile(csvPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, csvPath)
	doc := pt.nativeTable
	if doc == nil || !doc.loaded || len(doc.viewRows) != 4 {
		t.Fatalf("unexpected native table doc: %+v", doc)
	}

	spec, ok := app.eng.Preview.Toolbar(pt.Plan.Token)
	if !ok || len(spec.Primary) != 2 || spec.Primary[0].ID != "filter" || spec.Primary[0].Kind != "search" || spec.Primary[1].ID != "delimiter" || spec.Primary[1].Kind != "menu" {
		t.Fatalf("unexpected native table toolbar spec: %+v ok=%v", spec, ok)
	}
	if len(spec.Primary[1].Items) != 4 {
		t.Fatalf("delimiter menu items = %+v", spec.Primary[1].Items)
	}
	foundMeta := map[string]bool{}
	for _, m := range spec.Meta {
		foundMeta[m] = true
	}
	if !foundMeta["UTF-8"] || !foundMeta[app.tf("preview.native_table_rows", 4)] || !foundMeta[app.tf("preview.native_table_cols", 3)] {
		t.Fatalf("unexpected toolbar meta: %+v", spec.Meta)
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText("Alice") || !tt.HasText("Shanghai") || !tt.HasText("1000") {
		t.Fatalf("native table did not render CSV cells: %v", tt.Texts())
	}

	// Clicking a sortable header sorts in Go with numeric-aware comparison.
	if err := tt.Click("amount"); err != nil {
		t.Fatalf("click amount header: %v", err)
	}
	tt.Frame()
	if doc.sortCol != 1 || !doc.sortAsc {
		t.Fatalf("after ascending header click sortCol=%d asc=%v", doc.sortCol, doc.sortAsc)
	}
	wantAsc := []int{2, 1, 0, 3}
	if len(doc.viewRows) != len(wantAsc) {
		t.Fatalf("viewRows=%v", doc.viewRows)
	}
	for i, want := range wantAsc {
		if doc.viewRows[i] != want {
			t.Fatalf("ascending numeric order = %v, want %v", doc.viewRows, wantAsc)
		}
	}
	if err := tt.Click("amount"); err != nil {
		t.Fatalf("click amount header again: %v", err)
	}
	tt.Frame()
	if doc.sortCol != 1 || doc.sortAsc {
		t.Fatalf("after descending header click sortCol=%d asc=%v", doc.sortCol, doc.sortAsc)
	}
	wantDesc := []int{3, 0, 1, 2}
	for i, want := range wantDesc {
		if doc.viewRows[i] != want {
			t.Fatalf("descending numeric order = %v, want %v", doc.viewRows, wantDesc)
		}
	}

	// Case-insensitive Go-side filtering resets scroll/selection and updates meta.
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "query", "query": "alice"})
	if doc.filterQuery != "alice" || len(doc.viewRows) != 2 {
		t.Fatalf("filter did not apply: query=%q rows=%v", doc.filterQuery, doc.viewRows)
	}
	spec, _ = app.eng.Preview.Toolbar(pt.Plan.Token)
	foundFilteredMeta := false
	for _, m := range spec.Meta {
		if m == app.tf("preview.native_table_rows_filtered", 2, 4) {
			foundFilteredMeta = true
		}
	}
	if !foundFilteredMeta {
		t.Fatalf("filtered meta missing: %+v", spec.Meta)
	}
	tt.Frame()
	if tt.HasText("Bob") || !tt.HasText("Alice2") {
		t.Fatalf("filtered view rendered wrong cells: %v", tt.Texts())
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "query", "query": "alice"})
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "next"})
	if len(doc.selectedRowIndices()) != 1 || !doc.detailOpen {
		t.Fatalf("filter next did not select a matching row: rows=%v detail=%v", doc.selectedRowIndices(), doc.detailOpen)
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "prev"})
	tt.Frame()
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "query", "query": "nobody-here"})
	tt.Frame()
	if !tt.HasText(app.t("preview.native_table_no_match_title")) {
		t.Fatalf("missing no-match state: %v", tt.Texts())
	}
	app.dispatchPreviewToolbarAction(pt, "filter", map[string]any{"type": "close"})
	if doc.filterQuery != "" || len(doc.viewRows) != 4 {
		t.Fatalf("filter close mismatch: query=%q rows=%v", doc.filterQuery, doc.viewRows)
	}
	tt.Frame()

	// Delimiter override reloads through the typed manager API.
	semiPath := filepath.Join(tmp, "semi.csv")
	if err := os.WriteFile(semiPath, []byte("name;value\nA;1\nB;2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	semiTab := openPreviewForTestFile(t, app, semiPath)
	semiDoc := semiTab.nativeTable
	if semiDoc.data.Delimiter != ";" || len(semiDoc.data.Headers) != 2 {
		t.Fatalf("semicolon auto-detect failed: %+v", semiDoc.data)
	}
	app.dispatchPreviewToolbarAction(semiTab, "delimiter", map[string]any{"type": "menu", "option": ","})
	if semiDoc.data.Delimiter != "," || len(semiDoc.data.Headers) != 1 {
		t.Fatalf("forced comma failed: %+v", semiDoc.data)
	}
	app.dispatchPreviewToolbarAction(semiTab, "delimiter", map[string]any{"type": "menu", "option": "auto"})
	if semiDoc.data.Delimiter != ";" || len(semiDoc.data.Headers) != 2 {
		t.Fatalf("auto delimiter restore failed: %+v", semiDoc.data)
	}

	// Large CSV starts truncated at 512 KB, exposes load-more, then grows x4.
	bigPath := filepath.Join(tmp, "big.csv")
	var b strings.Builder
	b.WriteString("id,payload\n")
	for i := 0; i < 12000; i++ {
		b.WriteString("row-")
		b.WriteString(strings.Repeat("x", 40))
		b.WriteString(",")
		b.WriteString(strings.Repeat("y", 24))
		b.WriteString("\n")
	}
	if err := os.WriteFile(bigPath, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bigTab := openPreviewForTestFile(t, app, bigPath)
	bigDoc := bigTab.nativeTable
	if !bigDoc.loaded || !bigDoc.data.Truncated || bigDoc.maxBytes != int64(preview.DefaultCSVMaxBytes) {
		t.Fatalf("expected truncated initial load: %+v maxBytes=%d", bigDoc.data, bigDoc.maxBytes)
	}
	bigSpec := app.nativeTableToolbarSpec(bigTab)
	if len(bigSpec.Secondary) != 1 || bigSpec.Secondary[0].ID != "load-more" || bigSpec.Secondary[0].Kind != "button" {
		t.Fatalf("missing load-more secondary action: %+v", bigSpec.Secondary)
	}
	foundTruncMeta := false
	for _, m := range bigSpec.Meta {
		if strings.Contains(m, "Truncated") || strings.Contains(m, app.t("preview.native_table_truncated_meta")) {
			foundTruncMeta = true
		}
	}
	if !foundTruncMeta {
		t.Fatalf("truncation meta missing: %+v", bigSpec.Meta)
	}
	ttBig := ui.NewTester(app.View, 1320, 820)
	ttBig.Frame()
	if !ttBig.HasText(app.tf("preview.native_table_truncated_hint", formatSize(bigDoc.data.LoadedBytes), formatSize(bigDoc.data.TotalSize))) {
		t.Fatalf("truncation hint missing: %v", ttBig.Texts())
	}
	app.dispatchPreviewToolbarAction(bigTab, "load-more", map[string]any{"type": "click"})
	if bigDoc.maxBytes != 2*1024*1024 {
		t.Fatalf("load-more maxBytes = %d, want 2 MB", bigDoc.maxBytes)
	}
	if bigDoc.data.Truncated {
		t.Fatalf("expected whole 600 KB file after load-more: %+v", bigDoc.data)
	}
	if spec := app.nativeTableToolbarSpec(bigTab); len(spec.Secondary) != 0 {
		t.Fatalf("load-more should disappear once fully loaded: %+v", spec.Secondary)
	}

	// Empty file renders the native empty state card.
	emptyPath := filepath.Join(tmp, "empty.csv")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	emptyTab := openPreviewForTestFile(t, app, emptyPath)
	ttEmpty := ui.NewTester(app.View, 1320, 820)
	ttEmpty.Frame()
	if !ttEmpty.HasText(app.t("preview.native_table_empty_title")) {
		t.Fatalf("empty table card missing: %v", ttEmpty.Texts())
	}

	// Provider/read errors render the native error card.
	emptyTab.nativeTable.err = "boom"
	ttErr := ui.NewTester(app.View, 1320, 820)
	ttErr.Frame()
	if !ttErr.HasText(app.t("preview.native_table_error_title")) || !ttErr.HasText(app.tf("preview.native_load_failed", "boom")) {
		t.Fatalf("error card missing: %v", ttErr.Texts())
	}
	emptyTab.nativeTable.err = ""
	_ = pt
}

func TestNativeTableSelectionDetailAndTSVCopy(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	csvPath := filepath.Join(tmp, "grid.csv")
	body := "name,city,note\nAlpha,Beijing,first\nBeta,Shanghai,second\nGamma,Beijing,third\n"
	if err := os.WriteFile(csvPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, csvPath)
	doc := pt.nativeTable
	if doc == nil || !doc.loaded {
		t.Fatal("native table did not load")
	}
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText("Shanghai") {
		t.Fatalf("table did not render: %v", tt.Texts())
	}
	if err := tt.Click("Shanghai"); err != nil {
		t.Fatalf("click cell: %v", err)
	}
	tt.Frame()
	if !doc.detailOpen || doc.detailRow != 2 || doc.detailColName != "city" || doc.detailValue != "Shanghai" {
		t.Fatalf("unexpected detail state after click: %+v", doc)
	}
	if !tt.HasText(app.tf("preview.native_table_cell_pos", 2, "city")) || !tt.HasText("Shanghai") {
		t.Fatalf("detail bar content missing: %v", tt.Texts())
	}
	if err := tt.Click(app.t("preview.native_table_copy_cell")); err != nil {
		t.Fatalf("click copy cell: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "Shanghai" {
		t.Fatalf("clipboard = %q, want Shanghai", got)
	}

	// Shift-click selects a cell block; copy emits TSV rows/columns.
	if err := tt.Click("Alpha"); err != nil {
		t.Fatalf("click Alpha: %v", err)
	}
	tt.Frame()
	if err := tt.ClickWith(ui.Shift, "second"); err != nil {
		t.Fatalf("shift-click second: %v", err)
	}
	tt.Frame()
	wantTSV := "Alpha\tBeijing\tfirst\nBeta\tShanghai\tsecond"
	if got := doc.selectionTSV(); got != wantTSV {
		t.Fatalf("selection TSV = %q, want %q", got, wantTSV)
	}
	if len(doc.selectedColumnIndices()) != 3 {
		t.Fatalf("selected columns = %v", doc.selectedColumnIndices())
	}
	if err := tt.Click(app.t("preview.native_table_copy_selection")); err != nil {
		t.Fatalf("click copy selection: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != wantTSV {
		t.Fatalf("multi-cell clipboard = %q, want %q", got, wantTSV)
	}

	// Cmd+C copies the current selection on the focused table.
	if err := tt.Click("third"); err != nil {
		t.Fatalf("click third: %v", err)
	}
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Frame()
	if got := tt.Clipboard(); got != "third" {
		t.Fatalf("keyboard copy clipboard = %q, want third", got)
	}

	// Close clears the selection and hides the detail bar.
	if err := tt.Click(app.t("preview.native_table_close")); err != nil {
		t.Fatalf("click detail close: %v", err)
	}
	tt.Frame()
	if doc.detailOpen || doc.selection.Len() != 0 {
		t.Fatalf("detail close did not clear selection: open=%v len=%d", doc.detailOpen, doc.selection.Len())
	}
}

func TestNativeTableGalleryPreviewUsesNativeView(t *testing.T) {
	root := t.TempDir()
	writeGalleryFile(t, filepath.Join(root, "sales.csv"), "name,amount\nAlpha,10\nBeta,20\n")
	app, _ := newGalleryTestApp(t, root, nil)
	tab := app.curTab()
	app.SetViewMode(ViewGallery)
	pt := tab.GalleryPreview
	if pt == nil || pt.Plan.Kind != preview.KindNativeTable || pt.Plan.PluginID != "sonar.table" {
		t.Fatalf("expected native table gallery preview, got %+v", pt)
	}
	if pt.needsWebView() || pt.WV != nil || pt.nativeTable == nil || !pt.nativeTable.loaded {
		t.Fatalf("gallery native table did not load natively: %+v", pt.nativeTable)
	}
	tt := ui.NewTester(app.View, 1000, 760)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("Alpha") || !tt.HasText("Beta") {
		t.Fatalf("gallery native table did not render rows: %v", tt.Texts())
	}
}

func TestNativeTableToolbarAndMetadataToggle(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	csvPath := filepath.Join(tmp, "meta.csv")
	if err := os.WriteFile(csvPath, []byte("name,value\nAlpha,1\nBeta,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, csvPath)
	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	if !tt.HasText(app.t("preview.native_table_filter")) {
		t.Fatalf("native table filter toolbar missing: %v", tt.Texts())
	}
	if !tt.HasText(app.t("preview.native_table_delimiter")) {
		t.Fatalf("native table delimiter toolbar missing: %v", tt.Texts())
	}
	if err := tt.Click(app.t("preview.native_table_delimiter")); err != nil {
		t.Fatalf("open delimiter menu: %v", err)
	}
	tt.Frame()
	if menu := tt.Menu(); len(menu) != 4 || menu[0] != app.t("preview.native_table_auto") || menu[2] != app.t("preview.native_table_semicolon") {
		t.Fatalf("unexpected delimiter menu: %v", menu)
	}
	tt.CloseMenu()
	if err := tt.Click(app.t("preview.native_table_filter")); err != nil {
		t.Fatalf("open filter search: %v", err)
	}
	tt.Frame()
	if !pt.ToolbarSearchOpen || pt.ToolbarSearchID != "filter" {
		t.Fatalf("filter search did not open: open=%v id=%q", pt.ToolbarSearchOpen, pt.ToolbarSearchID)
	}
	if err := tt.Click(app.t("preview.find_close")); err != nil {
		t.Fatalf("close filter search: %v", err)
	}
	tt.Frame()
	if pt.ToolbarSearchOpen || pt.ToolbarSearchQuery != "" {
		t.Fatalf("filter search did not close: open=%v query=%q", pt.ToolbarSearchOpen, pt.ToolbarSearchQuery)
	}
	if _, ok := tt.Find(app.t("preview.tab_preview")); !ok {
		t.Fatal("expected Preview button in the floating group")
	}
	if _, ok := tt.Find(app.t("preview.fab_metadata")); !ok {
		t.Fatal("expected Metadata button in the floating group")
	}
	if err := tt.Click(app.t("preview.fab_metadata")); err != nil {
		t.Fatalf("click Metadata: %v", err)
	}
	tt.Frame()
	if !pt.ShowInspector {
		t.Fatal("Metadata should switch to native inspector")
	}
	if _, ok := tt.Find(app.t("inspector.general")); !ok {
		t.Fatalf("inspector content missing: %v", tt.Texts())
	}
	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("click Preview: %v", err)
	}
	tt.Frame()
	if pt.ShowInspector {
		t.Fatal("Preview should leave the inspector")
	}
	if !tt.HasText("Alpha") || !tt.HasText("Beta") {
		t.Fatalf("native table not restored after leaving inspector: %v", tt.Texts())
	}
	if pt.nativeTable == nil || !pt.nativeTable.loaded || pt.needsWebView() {
		t.Fatalf("unexpected tab state after metadata toggle: %+v", pt.nativeTable)
	}
}
