package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func TestNativeMarkdownUIModeClicksFormattingLinkAndTable(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "ui.md")
	if err := os.WriteFile(path, []byte("# Heading\n\nHello world\n\nSecond paragraph.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()

	// Three-state mode segment: click WYSIWYG.
	if err := tt.Click(app.t("preview.md_wysiwyg")); err != nil {
		t.Fatalf("click WYSIWYG mode: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownWYSIWYG {
		t.Fatalf("mode after WYSIWYG click = %v, want WYSIWYG", doc.mode)
	}

	// Select "Hello" and click Bold.
	plain := doc.richDoc.Text().String()
	offset := strings.Index(plain, "Hello")
	if offset < 0 {
		t.Fatalf("Hello not found in %q", plain)
	}
	start := len([]rune(plain[:offset]))
	doc.richDoc.SetSelection(start, start+5)
	tt.Frame()
	if err := tt.Click(app.t("preview.md_format_bold")); err != nil {
		t.Fatalf("click Bold: %v", err)
	}
	tt.Frame()
	if !strings.Contains(doc.text, "**Hello** world") {
		t.Fatalf("markdown after Bold click = %q", doc.text)
	}
	if !pt.Dirty {
		t.Fatal("format bar edit must mark dirty")
	}

	// Select "world" and apply a link through the popover.
	plain = doc.richDoc.Text().String()
	offset = strings.Index(plain, "world")
	start = len([]rune(plain[:offset]))
	doc.richDoc.SetSelection(start, start+5)
	tt.Frame()
	if err := tt.Click(app.t("preview.md_format_link")); err != nil {
		t.Fatalf("click Link: %v", err)
	}
	tt.Frame()
	if !doc.linkOpen {
		t.Fatalf("link popover did not open")
	}
	doc.linkDraft = "https://example.com/docs"
	tt.Frame()
	if err := tt.Click(app.t("preview.md_link_apply")); err != nil {
		t.Fatalf("click link Apply: %v", err)
	}
	tt.Frame()
	if !strings.Contains(doc.text, "[world](https://example.com/docs)") {
		t.Fatalf("markdown after link apply = %q", doc.text)
	}
	if doc.linkOpen {
		t.Fatal("link popover should close after apply")
	}

	// Insert a table through the table menu.
	doc.richDoc.SetSelection(doc.richDoc.Text().Len(), doc.richDoc.Text().Len())
	tt.Frame()
	if err := tt.Click(app.t("preview.md_format_table")); err != nil {
		t.Fatalf("click Table menu: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("preview.md_format_table_insert")); err != nil {
		t.Fatalf("choose Insert table: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !strings.Contains(doc.text, "| Column 1 | Column 2 | Column 3 |") && !strings.Contains(doc.text, "| 列 1 | 列 2 | 列 3 |") {
		t.Fatalf("markdown after table insert = %q", doc.text)
	}

	// Switch to Source and back to Preview through the top segmented control.
	if err := tt.Click(app.t("preview.tab_source")); err != nil {
		t.Fatalf("click Source mode: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownSource || doc.srcSt == nil {
		t.Fatalf("mode after Source click = %v srcSt=%v", doc.mode, doc.srcSt)
	}
	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("click Preview mode: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownPreview {
		t.Fatalf("mode after Preview click = %v", doc.mode)
	}

	// Preview outline toggle.
	if err := tt.Click(app.t("preview.md_toc")); err != nil {
		t.Fatalf("click outline: %v", err)
	}
	tt.Frame()
	if !doc.tocOpen {
		t.Fatal("outline toggle did not open TOC")
	}
	if !tt.HasText("Heading") {
		t.Fatalf("TOC/title missing: %v", tt.Texts())
	}
}

func TestNativeMarkdownUndoAcrossModes(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "undo.md")
	if err := os.WriteFile(path, []byte("Hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("enter WYSIWYG: %q", doc.wyReason)
	}
	doc.richDoc.SetSelection(0, 5)
	app.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleBold() })
	if doc.text != "**Hello** world" {
		t.Fatalf("after bold: %q", doc.text)
	}
	if !doc.richDoc.CanUndo() {
		t.Fatal("rich editor should have undo history")
	}
	richBefore := doc.richDoc
	// Switch to source and back without editing: undo stack preserved.
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("enter source")
	}
	srcBefore := doc.srcBuf
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatal("re-enter WYSIWYG")
	}
	if doc.richDoc != richBefore {
		t.Fatal("rich document should be reused when source did not edit")
	}
	if !doc.richDoc.CanUndo() {
		t.Fatal("undo should survive unchanged source visit")
	}
	doc.richDoc.Undo()
	app.syncNativeMarkdownFromRichState(pt, doc)
	if doc.text != "Hello world\n" || pt.Dirty {
		t.Fatalf("undo did not restore clean text: text=%q dirty=%v", doc.text, pt.Dirty)
	}
	// Source editing invalidates rich undo history on return.
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("enter source again")
	}
	if doc.srcBuf == srcBefore || doc.srcBuf.String() != "Hello world\n" {
		t.Fatalf("source buffer should rebuild from the undone text, got %q", doc.srcBuf.String())
	}
	doc.srcSt.Select(0, 0)
	doc.srcSt.Insert("A\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("enter WYSIWYG after source edit: %q", doc.wyReason)
	}
	if doc.richDoc == richBefore {
		t.Fatal("rich document must rebuild after source edits")
	}
	if doc.richDoc.CanUndo() {
		t.Fatal("fresh rich document should start with a new undo history")
	}
	if !strings.HasPrefix(doc.text, "A\n") {
		t.Fatalf("source edit lost: %q", doc.text)
	}
}

func TestNativeMarkdownCodeBlockLanguageMenu(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "code.md")
	body := "```\nfmt.Println(1)\n```\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if err := tt.Click(app.t("preview.md_wysiwyg")); err != nil {
		t.Fatalf("click WYSIWYG: %v", err)
	}
	tt.Frame()
	idx := strings.Index(doc.richDoc.Text().String(), "fmt.Println")
	if idx < 0 {
		t.Fatalf("code text missing: %q", doc.richDoc.Text().String())
	}
	pos := len([]rune(doc.richDoc.Text().String()[:idx]))
	doc.richDoc.SetSelection(pos, pos)
	tt.Frame()
	if err := tt.Click(app.t("preview.md_format_language_tip")); err != nil {
		t.Fatalf("open language menu: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Go"); err != nil {
		t.Fatalf("choose Go: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if !strings.Contains(doc.text, "```go\nfmt.Println(1)\n```") {
		t.Fatalf("language not serialized: %q", doc.text)
	}
	// Re-open and switch back to plain text.
	tt.Frame()
	if err := tt.Click(app.t("preview.md_format_language_tip")); err != nil {
		t.Fatalf("reopen language menu: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(app.t("preview.md_format_plain")); err != nil {
		t.Fatalf("choose plain: %v (menu=%v)", err, tt.Menu())
	}
	tt.Frame()
	if strings.Contains(doc.text, "```go") {
		t.Fatalf("plain language should remove fence info: %q", doc.text)
	}
}

func TestNativeMarkdownSourceEditChangesEligibility(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "eligible.md")
	body := "See [docs][d].\n\n[d]: https://example.com\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if doc.wyReason != "reference_links" {
		t.Fatalf("initial whole-doc reason = %q, want reference_links", doc.wyReason)
	}
	if !app.setNativeMarkdownMode(pt, nativeMarkdownSource, true) {
		t.Fatal("enter source")
	}
	doc.srcSt.Select(0, doc.srcSt.Buffer.Len())
	doc.srcSt.Insert("# Body\n\nText.\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	if doc.wyReason != "" {
		t.Fatalf("reason after removing reference links = %q, want empty", doc.wyReason)
	}
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("WYSIWYG should become available: %q", doc.wyReason)
	}
	if doc.richDoc == nil || doc.text != "# Body\n\nText.\n" || doc.wyAsSource {
		t.Fatalf("unexpected rich state text=%q asSource=%v rich=%v", doc.text, doc.wyAsSource, doc.richDoc != nil)
	}
}

func TestNativeMarkdownWholeDocFallbackUISession(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "refs.md")
	if err := os.WriteFile(path, []byte("See [docs][d].\n\n[d]: https://example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()

	if err := tt.Click(app.t("preview.md_wysiwyg")); err != nil {
		t.Fatalf("WYSIWYG must stay clickable for document-wide fallback: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownWYSIWYG || !doc.wyAsSource || doc.wyAsSourceReason != "reference_links" {
		t.Fatalf("expected WYSIWYG source fallback, mode=%v asSource=%v reason=%q", doc.mode, doc.wyAsSource, doc.wyAsSourceReason)
	}
	banner := app.tf("preview.md_wy_fallback_banner", app.nativeMarkdownWYSIWYGReasonLabel("reference_links"))
	if !tt.HasText(banner) {
		t.Fatalf("missing fallback banner %q: %v", banner, tt.Texts())
	}
	if _, ok := tt.Find(app.t("preview.md_format_bold")); ok {
		t.Fatal("fallback should not show the rich-text format bar")
	}
	if _, ok := tt.Find(app.t("preview.native_wrap")); !ok {
		t.Fatalf("fallback should show native source controls: %v", tt.Texts())
	}

	// Removing reference links inside fallback WYSIWYG does not yank the
	// editor into rich mode mid-edit; the banner stays for this session.
	doc.srcSt.Select(0, doc.srcSt.Buffer.Len())
	doc.srcSt.Insert("# Plain\n")
	app.syncNativeMarkdownFromSourceState(pt, doc)
	tt.Frame()
	if doc.wyReason != "" {
		t.Fatalf("eligibility should refresh after source edit, got %q", doc.wyReason)
	}
	if doc.mode != nativeMarkdownWYSIWYG || !doc.wyAsSource || !tt.HasText(banner) {
		t.Fatalf("fallback should remain active until leaving WYSIWYG: mode=%v asSource=%v", doc.mode, doc.wyAsSource)
	}

	// Leaving to preview and re-entering WYSIWYG now uses the rich editor.
	if err := tt.Click(app.t("preview.tab_preview")); err != nil {
		t.Fatalf("click Preview: %v", err)
	}
	tt.Frame()
	if err := tt.Click(app.t("preview.md_wysiwyg")); err != nil {
		t.Fatalf("re-enter WYSIWYG: %v", err)
	}
	tt.Frame()
	if doc.mode != nativeMarkdownWYSIWYG || doc.wyAsSource || doc.richDoc == nil {
		t.Fatalf("eligible doc should enter rich WYSIWYG, mode=%v asSource=%v rich=%v", doc.mode, doc.wyAsSource, doc.richDoc != nil)
	}
}
