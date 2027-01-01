package mainwin

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/richtext"
)

func TestNativeMarkdownWYSIWYGReasonSupportedCore(t *testing.T) {
	doc := "# Title\n\n" +
		"Paragraph with **bold**, *italic*, ~~strike~~, `code` and [link](https://example.com).\n\n" +
		"- one\n- [x] done\n- [ ] todo\n\n" +
		"1. first\n2. second\n\n" +
		"> quoted\n\n" +
		"```go\nfmt.Println(\"hi\")\n```\n\n" +
		"| Name | Value |\n|:-----|------:|\n| a | **1** |\n\n" +
		"![alt](images/pic.png)\n"
	if got := nativeMarkdownQuickReason(doc, "notes.md"); got != "" {
		t.Fatalf("quick reason = %q, want empty", got)
	}
	if got := nativeMarkdownWYSIWYGReason(doc, "notes.md"); got != "" {
		t.Fatalf("full reason = %q, want empty", got)
	}
	rich, err := nativeMarkdownParseRich(doc)
	if err != nil {
		t.Fatal(err)
	}
	out := nativeMarkdownFromRich(rich)
	if !strings.Contains(out, "```go\n") {
		t.Fatalf("code fence language lost:\n%s", out)
	}
	if !strings.Contains(out, "| a | **1** |") || !strings.Contains(out, "![alt](images/pic.png)") {
		t.Fatalf("rich markdown missing table or image:\n%s", out)
	}
	again, err := nativeMarkdownParseRich(out)
	if err != nil {
		t.Fatal(err)
	}
	fp1, _ := nativeMarkdownFingerprint(rich)
	fp2, _ := nativeMarkdownFingerprint(again)
	if fp1 != fp2 {
		t.Fatalf("round trip changed semantics:\n%s\n---\n%s", out, nativeMarkdownFromRich(again))
	}
}

func TestNativeMarkdownWYSIWYGReasonWholeDocFallback(t *testing.T) {
	cases := []struct {
		name string
		src  string
		file string
		want string
	}{
		{"mdx", "# hi\n", "a.mdx", "mdx"},
		{"too_large", strings.Repeat("a", nativeMarkdownWYSIWYGMaxBytes+1), "a.md", "too_large"},
		{"reference", "See [docs][d].\n\n[d]: https://example.com\n", "a.md", "reference_links"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeMarkdownWYSIWYGReason(tc.src, tc.file); got != tc.want {
				t.Fatalf("reason = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNativeMarkdownRawBlocksRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantRaw int
		snippet string
	}{
		{"frontmatter", "---\ntitle: x\n---\n\n# hi\n", 1, "---\ntitle: x\n---"},
		{"footnote", "Text[^1]\n\n[^1]: note\n", 2, "[^1]: note"},
		{"inline_html", "Text <span class=\"x\">raw</span>\n", 1, "<span class=\"x\">"},
		{"html_block", "<div>\nraw\n</div>\n", 1, "<div>\nraw\n</div>"},
		{"callout", "> [!NOTE]\n> note\n\nAfter\n", 1, "> [!NOTE]\n> note"},
		{"math", "$$\nx^2\n$$\n\nInline $y$ math\n\nTail\n", 2, "$$\nx^2\n$$"},
		{"mermaid", "```mermaid\ngraph TD; A-->B\n```\n\nTail\n", 1, "```mermaid\ngraph TD; A-->B\n```"},
		{"code_info", "```go title=main.go\npackage main\n```\n", 1, "```go title=main.go"},
		{"ordered_start", "3. three\n4. four\n", 1, "3. three\n4. four"},
		{"thematic_break", "A\n\n---\n\nB\n", 1, "---"},
		{"titled_link", "See [docs](https://example.com \"Title\").\n", 1, "\"Title\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := nativeMarkdownQuickReason(tc.src, "a.md"); got != "" {
				t.Fatalf("quick reason = %q, want empty", got)
			}
			if got := nativeMarkdownWYSIWYGReason(tc.src, "a.md"); got != "" {
				t.Fatalf("whole-doc reason = %q, want empty (raw blocks should allow WYSIWYG)", got)
			}
			txt, err := nativeMarkdownParseRich(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := nativeMarkdownRawBlockCount(txt); got != tc.wantRaw {
				t.Fatalf("raw blocks = %d, want %d (text=%q)", got, tc.wantRaw, txt.String())
			}
			out := nativeMarkdownFromRich(txt)
			if !strings.Contains(out, tc.snippet) {
				t.Fatalf("raw snippet %q not preserved in output:\n%s", tc.snippet, out)
			}
			txt2, err := nativeMarkdownParseRich(out)
			if err != nil {
				t.Fatal(err)
			}
			fp1, _ := nativeMarkdownFingerprint(txt)
			fp2, _ := nativeMarkdownFingerprint(txt2)
			if fp1 != fp2 {
				t.Fatalf("raw block round trip changed semantics:\n%s\n---\n%s", out, nativeMarkdownFromRich(txt2))
			}
			if again := nativeMarkdownFromRich(txt2); again != out {
				t.Fatalf("raw block serialization not idempotent:\n%s\n---\n%s", out, again)
			}
		})
	}
}

func TestNativeMarkdownMixedRichAndRawBlocks(t *testing.T) {
	src := "# Title\n\nParagraph with **bold**.\n\n$$\nx^2\n$$\n\n\x60\x60\x60mermaid\ngraph TD; A-->B\n\x60\x60\x60\n\n| A | B |\n| --- | --- |\n| 1 | 2 |\n\n- [x] task\n"
	txt, err := nativeMarkdownParseRich(src)
	if err != nil {
		t.Fatal(err)
	}
	if got := nativeMarkdownRawBlockCount(txt); got != 2 {
		t.Fatalf("raw blocks = %d, want 2", got)
	}
	out := nativeMarkdownFromRich(txt)
	for _, want := range []string{"# Title", "**bold**", "$$\nx^2\n$$", "```mermaid\ngraph TD; A-->B\n```", "| A | B |", "| 1 | 2 |", "- [x] task"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if reason := nativeMarkdownWYSIWYGReason(out, "a.md"); reason != "" {
		t.Fatalf("mixed doc should stay WYSIWYG eligible, got %q", reason)
	}
}

func TestNativeMarkdownQuickReasonIgnoresFencedExamples(t *testing.T) {
	src := "```md\n[d]: https://example.com\n$x$\n<div>x</div>\n```\n"
	if got := nativeMarkdownQuickReason(src, "a.md"); got != "" {
		t.Fatalf("fenced example should not trigger fallback, got %q", got)
	}
}

func TestNativeMarkdownSetCodeLanguage(t *testing.T) {
	rich, err := nativeMarkdownParseRich("text\n\n```go\nfmt.Println(1)\n```\n")
	if err != nil {
		t.Fatal(err)
	}
	doc := richtext.NewDocument(rich)
	for i := 0; i < doc.Text().ParagraphCount(); i++ {
		s, e := doc.Text().ParagraphRange(i)
		if strings.Contains(doc.Text().String()[s:e], "fmt") {
			doc.SetSelection(s, e)
			break
		}
	}
	nativeMarkdownSetCodeLanguage(doc, "markdown")
	out := nativeMarkdownFromRich(doc.Text())
	if !strings.Contains(out, "```markdown\n") {
		t.Fatalf("updated language not serialized: %q", out)
	}
	if got := nativeMarkdownCodeLanguage(doc.Formatting().Paragraph); got != "markdown" {
		t.Fatalf("selected code paragraph language = %q, want markdown", got)
	}
}

func TestNativeMarkdownHeadings(t *testing.T) {
	hs := nativeMarkdownHeadings("# One\n\n### Three *em*\n\n## Two\n\n#nope\n")
	if len(hs) != 3 || hs[0].Text != "One" || hs[0].Level != 1 || hs[1].Level != 3 || hs[2].Text != "Two" {
		t.Fatalf("headings = %+v", hs)
	}
	if hs[0].Slug == "" || hs[1].Slug != "three-em" {
		t.Fatalf("slugs = %+v", hs)
	}
}

func TestNativeMarkdownRawBlockSpacerSkippedAndTyped(t *testing.T) {
	src := "$$\nx^2\n$$\n\n\x60\x60\x60mermaid\ngraph TD; A-->B\n\x60\x60\x60\n"
	txt, err := nativeMarkdownParseRich(src)
	if err != nil {
		t.Fatal(err)
	}
	doc := &nativeMarkdownDoc{richDoc: richtext.NewDocument(txt)}
	if got := nativeMarkdownFromRich(doc.richDoc.Text()); got != strings.TrimSpace(src) {
		t.Fatalf("spacer should be skipped on save, got %q want %q", got, strings.TrimSpace(src))
	}
	spacerStart := -1
	for start, p := range doc.richDoc.Text().Paragraphs() {
		if strings.HasPrefix(p.Style.ID, nativeMarkdownSpacerID) {
			spacerStart = start
			break
		}
	}
	if spacerStart < 0 {
		t.Fatalf("no spacer paragraph inserted between adjacent raw blocks:\n%s", txt.String())
	}
	doc.richDoc.SetSelection(spacerStart, spacerStart)
	doc.richDoc.InsertText("Between")
	out := nativeMarkdownFromRich(doc.richDoc.Text())
	want := "$$\nx^2\n$$\n\nBetween\n\n\x60\x60\x60mermaid\ngraph TD; A-->B\n\x60\x60\x60"
	if out != want {
		t.Fatalf("typed spacer paragraph not serialized:\n%s\nwant:\n%s", out, want)
	}
}
