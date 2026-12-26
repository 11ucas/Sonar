package mainwin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestNativeMarkdownPreviewAndModeSwitch(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "notes.md")
	body := "# Title\n\nHello **native** Markdown.\n\n- one\n- [ ] task\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeMarkdown || pt.Plan.PluginID != "sonar.markdown" || !pt.Plan.Editable {
		t.Fatalf("plan = %+v", pt.Plan)
	}
	if pt.needsWebView() || pt.WV != nil {
		t.Fatal("native markdown must not create a WebView")
	}
	doc := pt.nativeMarkdown
	if doc == nil || !doc.loaded || !doc.editable || doc.wyReason != "" || doc.mode != nativeMarkdownPreview {
		t.Fatalf("doc = %+v", doc)
	}
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if !tt.HasText("Title") || !tt.HasText("native") {
		t.Fatalf("preview did not render markdown text: %v", tt.Texts())
	}

	// Preview -> WYSIWYG.
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("could not enter WYSIWYG: %q", doc.wyReason)
	}
	if doc.mode != nativeMarkdownWYSIWYG || !pt.EditMode || !pt.Pinned || doc.richDoc == nil {
		t.Fatalf("expected editable WYSIWYG, mode=%v doc=%+v", doc.mode, doc)
	}
	tt.Frame()
	if len(doc.richDoc.VisibleParagraphs()) == 0 {
		t.Fatal("WYSIWYG editor did not lay out any paragraphs")
	}
	for _, key := range []string{"preview.md_format_bold", "preview.md_format_link", "preview.md_format_table"} {
		if _, ok := tt.Find(app.t(key)); !ok {
			t.Fatalf("format bar missing %q (%s)", key, app.t(key))
		}
	}

	// Formatting via the native document + sync marks dirty and serializes Markdown.
	doc.richDoc.SetSelection(0, doc.richDoc.Text().Len())
	app.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleBold() })
	if !pt.Dirty {
		t.Fatal("expected dirty after WYSIWYG formatting")
	}
	if !strings.Contains(doc.text, "# **Title**") || !strings.Contains(doc.text, "**Hello native Markdown.**") {
		t.Fatalf("serialized markdown = %q", doc.text)
	}

	// WYSIWYG -> Source reuses native editor, then WYSIWYG again preserves text.
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("could not enter source")
	}
	if doc.mode != nativeMarkdownSource || doc.srcBuf == nil || doc.srcSt == nil {
		t.Fatalf("expected native source editor, %+v", doc)
	}
	if doc.srcBuf.String() != doc.text {
		t.Fatalf("source buffer mismatch")
	}
	tt.Frame()
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("could not re-enter WYSIWYG: %q", doc.wyReason)
	}
	if !pt.Dirty {
		t.Fatal("dirty flag should survive mode switches")
	}
}

func TestNativeMarkdownUnsupportedUsesSourceInsideWYSIWYG(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	// Reference links are document-wide fallback: WYSIWYG stays selectable and
	// shows the native source editor with a reason banner.
	path := filepath.Join(tmp, "refs.md")
	body := "# Notes\n\nSee [docs][d].\n\n[d]: https://example.com\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if doc == nil || doc.wyReason != "reference_links" {
		t.Fatalf("expected reference-links fallback reason, got %+v", doc)
	}
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if !tt.HasText("Notes") {
		t.Fatalf("native preview missing Notes: %v", tt.Texts())
	}
	if !app.previewHasModeControl(pt) {
		t.Fatal("editable fallback document must still offer edit modes")
	}
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatal("fallback document must still enter WYSIWYG mode")
	}
	if doc.mode != nativeMarkdownWYSIWYG || !doc.wyAsSource || doc.wyAsSourceReason != "reference_links" || !pt.EditMode || !doc.editable {
		t.Fatalf("expected WYSIWYG source fallback, mode=%v wyAsSource=%v reason=%q edit=%v", doc.mode, doc.wyAsSource, doc.wyAsSourceReason, pt.EditMode)
	}
	if doc.richDoc != nil || doc.srcSt == nil {
		t.Fatalf("expected source editor without rich document, rich=%v src=%v", doc.richDoc != nil, doc.srcSt != nil)
	}
	banner := app.tf("preview.md_wy_fallback_banner", app.nativeMarkdownWYSIWYGReasonLabel("reference_links"))
	tt.Frame()
	if !tt.HasText(banner) {
		t.Fatalf("fallback banner missing %q: %v", banner, tt.Texts())
	}
	spec := app.nativeMarkdownToolbarSpec(pt)
	ids := map[string]bool{}
	for _, it := range spec.Primary {
		ids[it.ID] = true
	}
	if !ids["save"] || !ids["wrap"] || !ids["find"] {
		t.Fatalf("fallback WYSIWYG should expose source toolbar actions, got %+v", spec.Primary)
	}
	stBefore := doc.srcSt
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("could not switch to explicit source mode")
	}
	if doc.mode != nativeMarkdownSource || doc.wyAsSource || doc.srcSt != stBefore {
		t.Fatalf("explicit source mismatch: mode=%v wyAsSource=%v", doc.mode, doc.wyAsSource)
	}
}

func TestNativeMarkdownRawBlocksOpenAndEditInWYSIWYG(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "mixed.md")
	body := "# Notes\n\n$$\nx^2\n$$\n\n> [!NOTE]\n> callout\n\n```mermaid\ngraph TD; A-->B\n```\n\nNormal tail.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if doc == nil || doc.wyReason != "" {
		t.Fatalf("block-level unsupported syntax should not trigger whole-doc fallback: %+v", doc)
	}
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if err := tt.Click(app.t("preview.md_wysiwyg")); err != nil {
		t.Fatalf("WYSIWYG must stay clickable: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownWYSIWYG || doc.wyAsSource || doc.richDoc == nil {
		t.Fatalf("expected rich WYSIWYG with raw blocks, mode=%v asSource=%v rich=%v", doc.mode, doc.wyAsSource, doc.richDoc != nil)
	}
	if doc.rawBlocks != 3 {
		t.Fatalf("raw block count = %d, want 3 (math, callout, mermaid)", doc.rawBlocks)
	}
	if !tt.HasText(app.t("preview.md_raw_blocks_hint")) {
		t.Fatalf("raw-block hint missing: %v", tt.Texts())
	}
	if _, ok := tt.Find(app.t("preview.md_format_bold")); !ok {
		t.Fatalf("rich format bar missing in WYSIWYG with raw blocks: %v", tt.Texts())
	}
	for _, snippet := range []string{"$$\nx^2\n$$", "> [!NOTE]\n> callout", "```mermaid\ngraph TD; A-->B\n```"} {
		if !strings.Contains(doc.text, snippet) {
			t.Fatalf("WYSIWYG serialization lost raw block %q:\n%s", snippet, doc.text)
		}
	}

	// Editing the source line of the formula block keeps it raw and updates
	// only that block, leaving surrounding rich text intact.
	txt := doc.richDoc.Text()
	rawStart, rawLen := -1, 0
	for start, p := range txt.Paragraphs() {
		if nativeMarkdownIsRawStyle(p.Style) && nativeMarkdownRunsText(p.Runs) == "x^2" {
			rawStart = start
			rawLen = len([]rune("x^2"))
			break
		}
	}
	if rawStart < 0 {
		t.Fatalf("formula raw paragraph not found in rich text:\n%s", txt.String())
	}
	doc.richDoc.SetSelection(rawStart, rawStart+rawLen)
	app.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.InsertText("y^2") })
	if strings.Contains(doc.text, "x^2") || !strings.Contains(doc.text, "$$\ny^2\n$$") {
		t.Fatalf("raw block edit not serialized as source:\n%s", doc.text)
	}
	if !strings.Contains(doc.text, "# Notes") || !strings.Contains(doc.text, "Normal tail.") {
		t.Fatalf("surrounding rich content lost:\n%s", doc.text)
	}
	if doc.rawBlocks != 3 || !pt.Dirty {
		t.Fatalf("rawBlocks=%d dirty=%v", doc.rawBlocks, pt.Dirty)
	}
}

func TestNativeMarkdownSavePreservesBOMAndCRLF(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "save.md")
	original := []byte("\xEF\xBB\xBF# Title\r\n\r\nBody\r\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if doc == nil || !doc.meta.BOM || doc.meta.EOL != "crlf" {
		t.Fatalf("meta = %+v", doc.meta)
	}
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("could not enter source")
	}
	doc.srcSt.Select(0, 0)
	doc.srcSt.Insert("Edited heading\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	if !pt.Dirty {
		t.Fatal("expected dirty after source edit")
	}
	app.saveNativeMarkdown(pt, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\xEF\xBB\xBFEdited heading\r\n# Title\r\n\r\nBody\r\n")
	if !bytes.Equal(got, want) {
		t.Fatalf("saved bytes = %q, want %q", got, want)
	}
	if pt.Dirty {
		t.Fatal("expected clean after save")
	}
}

func TestNativeMarkdownConflictReloadAndOverwrite(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "conflict.md")
	if err := os.WriteFile(path, []byte("# One\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("could not enter source")
	}
	doc.srcSt.Select(0, 0)
	doc.srcSt.Insert("Local\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte("# External\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.saveNativeMarkdown(pt, false)
	if !app.hasConfirmRequests() {
		t.Fatal("expected conflict confirmation")
	}
	req := app.currentConfirm()
	if req.middle != app.t("preview.md_conflict_reload") {
		t.Fatalf("middle action = %q", req.middle)
	}
	app.resolveConfirm(req, false)
	req.onMiddle()
	got, _ := os.ReadFile(path)
	if string(got) != "# External\n" {
		t.Fatalf("disk changed during reload test: %q", got)
	}
	if doc.text != "# External\n" || pt.Dirty {
		t.Fatalf("reload did not install external content: text=%q dirty=%v", doc.text, pt.Dirty)
	}
	if doc.mode != nativeMarkdownSource {
		t.Fatalf("reload should keep source mode, got %v", doc.mode)
	}
}

func TestNativeMarkdownReadOnlyS3PreviewOnly(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	s3 := newNativeCodeStubProvider("s3-md", "s3", map[string][]byte{
		"/bucket/readme.md": []byte("# Read Only\n\nBody\n"),
	})
	app.eng.Registry.Register(s3)
	pt := openStubPreview(t, app, s3.id, "/bucket/readme.md")
	if pt.Plan.Kind != preview.KindNativeMarkdown || pt.Plan.Editable || pt.needsWebView() {
		t.Fatalf("expected readonly native markdown plan, got %+v", pt.Plan)
	}
	doc := pt.nativeMarkdown
	if doc == nil || !doc.loaded || doc.editable || doc.blockedReason != "readonly" {
		t.Fatalf("expected readonly doc, got %+v", doc)
	}
	if app.previewHasModeControl(pt) {
		t.Fatal("readonly S3 markdown must not show edit mode controls")
	}
	if app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("readonly S3 markdown must not enter source mode")
	}
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if !tt.HasText("Read Only") {
		t.Fatalf("native preview missing S3 markdown text: %v", tt.Texts())
	}
}

func TestNativeMarkdownLargeFileSourceAndNoEditCap(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "large.md")
	body := strings.Repeat("line of markdown text\n", 250_000) // ~6.25 MB
	if int64(len(body)) <= preview.TextEditMaxBytes {
		t.Fatalf("fixture is only %d bytes", len(body))
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if doc == nil || !doc.loaded || !doc.editable {
		t.Fatalf("large markdown should load editable: %+v", doc)
	}
	if doc.wyReason != "too_large" {
		t.Fatalf("large doc WYSIWYG reason = %q, want too_large", doc.wyReason)
	}
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("large markdown should open source mode")
	}
	if got := doc.srcBuf.Len(); got != len(body) {
		t.Fatalf("source buffer bytes = %d, want %d", got, len(body))
	}
	doc.srcSt.Select(0, 0)
	doc.srcSt.Insert("preface\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	app.saveNativeMarkdown(pt, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte("preface\n")) || len(got) != len(body)+len("preface\n") {
		t.Fatalf("large saved markdown prefix/length mismatch: len=%d", len(got))
	}
}
