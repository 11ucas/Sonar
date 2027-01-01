//go:build e2e

package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo/ui"
)

// TestE2ENativeMarkdownPreviewModesAndFallback exercises the native Markdown
// stack end to end: preview, three-state mode controls, native rich-text
// format bar, native source editor and unsupported-document fallback, with no
// Markdown WebView involved.
func TestE2ENativeMarkdownPreviewModesAndFallback(t *testing.T) {
	root := t.TempDir()
	simplePath := filepath.Join(root, "simple.md")
	mathPath := filepath.Join(root, "math.md")
	picPath := filepath.Join(root, "pic.png")
	if err := os.WriteFile(picPath, e2eNativePNG(t, 48, 32), 0o644); err != nil {
		t.Fatal(err)
	}
	simple := "# Native Title\n\nHello **native** markdown.\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n" +
		"| A | B |\n| --- | --- |\n| 1 | 2 |\n\n" +
		"- [ ] task\n\n![pic](pic.png)\n"
	if err := os.WriteFile(simplePath, []byte(simple), 0o644); err != nil {
		t.Fatal(err)
	}
	math := "# Math\n\n$$x^2$$\n\n```mermaid\ngraph TD; A-->B\n```\n"
	if err := os.WriteFile(mathPath, []byte(math), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Language = i18n.LangEN
	cfg.IndexRoots = []string{root}
	eng, err := engine.New(cfg, engine.Options{DBPath: ":memory:", DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()
	app := mainwin.NewApp(eng, root)
	defer app.Close()
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	// Preview renders natively and shows the three mode buttons.
	app.OpenLocalPath(simplePath)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	if !tt.HasText("Native Title") || !tt.HasText("Hello") {
		t.Fatalf("native Markdown preview missing content: %v", tt.Texts())
	}

	// WYSIWYG: native format bar appears.
	if err := tt.Click("WYSIWYG"); err != nil {
		t.Fatalf("click WYSIWYG: %v", err)
	}
	tt.Frame()
	for _, label := range []string{"Bold", "Italic", "Link", "Table"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("WYSIWYG format bar missing %q: %v", label, tt.Texts())
		}
	}

	// Source: reuse of the native Code editor controls.
	if err := tt.Click("Source"); err != nil {
		t.Fatalf("click Source: %v", err)
	}
	tt.Frame()
	for _, label := range []string{"Save", "Wrap lines", "Find"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("native Markdown source toolbar missing %q: %v", label, tt.Texts())
		}
	}
	if _, ok := tt.Find("Bold"); ok {
		t.Fatal("format bar should not be visible in source mode")
	}

	// Math/Mermaid document: rich WYSIWYG stays enabled and shows unsupported
	// blocks as editable source boxes instead of disabling WYSIWYG.
	app.OpenLocalPath(mathPath)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	if err := tt.Click("WYSIWYG"); err != nil {
		t.Fatalf("click WYSIWYG on math doc: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Bold"); !ok {
		t.Fatalf("math doc should open in rich WYSIWYG with format bar: %v", tt.Texts())
	}
	if _, ok := tt.Find("Wrap lines"); ok {
		t.Fatal("math doc with raw blocks should use rich WYSIWYG, not whole-document source fallback")
	}
	if tt.HasText("Editing source instead") {
		t.Fatal("math doc should not show the whole-document fallback banner")
	}
	if !tt.HasText("shown as editable source boxes") {
		t.Fatalf("math doc should show the raw source-block hint: %v", tt.Texts())
	}

	// Document-wide fallback (reference links): WYSIWYG stays selectable and
	// shows the native source editor inside WYSIWYG with a reason banner.
	refsPath := filepath.Join(root, "refs.md")
	if err := os.WriteFile(refsPath, []byte("See [docs][d].\n\n[d]: https://example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.OpenLocalPath(refsPath)
	tt.Frame()
	tt.Advance(350 * time.Millisecond)
	if err := tt.Click("WYSIWYG"); err != nil {
		t.Fatalf("click WYSIWYG on reference-links doc: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Editing source instead") {
		t.Fatalf("reference-links doc should show the WYSIWYG source-fallback banner: %v", tt.Texts())
	}
	for _, label := range []string{"Save", "Wrap lines", "Find"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("fallback WYSIWYG missing source toolbar %q: %v", label, tt.Texts())
		}
	}
	if _, ok := tt.Find("Bold"); ok {
		t.Fatal("fallback doc must not show the rich-text format bar")
	}
	if err := tt.Click("Source"); err != nil {
		t.Fatalf("click explicit Source on reference-links doc: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Wrap lines"); !ok {
		t.Fatalf("explicit source mode missing native source toolbar: %v", tt.Texts())
	}
	if tt.HasText("Editing source instead") {
		t.Fatal("explicit source mode should not show the WYSIWYG fallback banner")
	}
}
