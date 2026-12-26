package mainwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func nativeMarkdownTableTestDoc(t *testing.T, md string, row, col int) *nativeMarkdownDoc {
	t.Helper()
	txt, err := nativeMarkdownParseRich(md)
	if err != nil {
		t.Fatal(err)
	}
	doc := &nativeMarkdownDoc{richDoc: richtext.NewDocument(txt)}
	paras := nativeMarkdownRichParas(txt)
	idx := -1
	seen := 0
	for i, rp := range paras {
		if rp.p.Style.Row == richtext.NoRow {
			continue
		}
		if seen == row {
			idx = i
			break
		}
		seen++
	}
	if idx < 0 {
		t.Fatalf("table row %d not found in %q", row, md)
	}
	texts := nativeMarkdownRunsText(paras[idx].p.Runs)
	bounds := nativeMarkdownCellBounds(texts)
	if col >= len(bounds) {
		col = len(bounds) - 1
	}
	pos := paras[idx].start + bounds[col][0]
	doc.richDoc.SetSelection(pos, pos)
	return doc
}

func nativeMarkdownTableParagraphs(doc *nativeMarkdownDoc) []nativeMarkdownRichPara {
	var out []nativeMarkdownRichPara
	for _, rp := range nativeMarkdownRichParas(doc.richDoc.Text()) {
		if rp.p.Style.Row != richtext.NoRow {
			out = append(out, rp)
		}
	}
	return out
}

func TestNativeMarkdownTableInsertAndRowOperations(t *testing.T) {
	base := "| A | B |\n| --- | --- |\n| 1 | 2 |\n| 3 | 4 |\n"
	// Caret in first body row, second cell.
	doc := nativeMarkdownTableTestDoc(t, base, 1, 1)
	ctx := nativeMarkdownTableContextFor(doc.richDoc)
	if !ctx.inTable || ctx.row != 1 || ctx.col != 1 || ctx.cols != 2 {
		t.Fatalf("context = %+v", ctx)
	}
	if !nativeMarkdownTableInsertRow(doc, ctx, true) {
		t.Fatal("insert row below failed")
	}
	paras := nativeMarkdownTableParagraphs(doc)
	if len(paras) != 4 {
		t.Fatalf("rows after insert below = %d, want 4", len(paras))
	}
	if got := nativeMarkdownRunsText(paras[2].p.Runs); got != "\t" || paras[2].p.Style.Row != richtext.BodyRow {
		t.Fatalf("inserted row = %q style=%+v", got, paras[2].p.Style)
	}
	md := nativeMarkdownFromRich(doc.richDoc.Text())
	if !strings.Contains(md, "| 1 | 2 |\n|  |  |\n| 3 | 4 |") {
		t.Fatalf("markdown after insert below:\n%s", md)
	}

	// Insert above second body row.
	doc = nativeMarkdownTableTestDoc(t, base, 2, 0)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableInsertRow(doc, ctx, false) {
		t.Fatal("insert row above failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if !strings.Contains(md, "| 1 | 2 |\n|  |  |\n| 3 | 4 |") {
		t.Fatalf("markdown after insert above:\n%s", md)
	}

	// Delete current body row.
	doc = nativeMarkdownTableTestDoc(t, base, 1, 0)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableDeleteRow(doc, ctx) {
		t.Fatal("delete row failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if strings.Contains(md, "| 1 | 2 |") || !strings.Contains(md, "| A | B |") || !strings.Contains(md, "| 3 | 4 |") {
		t.Fatalf("markdown after delete row:\n%s", md)
	}
}

func TestNativeMarkdownTableColumnOperations(t *testing.T) {
	base := "| A | B | C |\n| :-- | :-: | --: |\n| 1 | 2 | 3 |\n| 4 | 5 | 6 |\n"
	doc := nativeMarkdownTableTestDoc(t, base, 1, 1)
	ctx := nativeMarkdownTableContextFor(doc.richDoc)
	if ctx.cols != 3 || ctx.col != 1 {
		t.Fatalf("context = %+v", ctx)
	}
	if !nativeMarkdownTableInsertColumn(doc, ctx, true) {
		t.Fatal("insert column right failed")
	}
	paras := nativeMarkdownTableParagraphs(doc)
	if got := paras[1].p.Style.Columns; len([]rune(got)) != 4 {
		t.Fatalf("columns after insert = %q", got)
	}
	md := nativeMarkdownFromRich(doc.richDoc.Text())
	if !strings.Contains(md, "| A | B |  | C |") || !strings.Contains(md, "| 1 | 2 |  | 3 |") {
		t.Fatalf("markdown after insert column right:\n%s", md)
	}

	// Insert left of first column.
	doc = nativeMarkdownTableTestDoc(t, base, 1, 0)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableInsertColumn(doc, ctx, false) {
		t.Fatal("insert column left failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if !strings.Contains(md, "|  | A | B | C |") || !strings.Contains(md, "|  | 1 | 2 | 3 |") {
		t.Fatalf("markdown after insert column left:\n%s", md)
	}

	// Delete middle column.
	doc = nativeMarkdownTableTestDoc(t, base, 1, 1)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableDeleteColumn(doc, ctx) {
		t.Fatal("delete column failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if strings.Contains(md, "| 2 |") || !strings.Contains(md, "| A | C |") || !strings.Contains(md, "| 1 | 3 |") {
		t.Fatalf("markdown after delete middle column:\n%s", md)
	}
	paras = nativeMarkdownTableParagraphs(doc)
	if got := []rune(paras[0].p.Style.Columns); len(got) != 2 || string(got) != "lr" {
		t.Fatalf("columns after delete = %q", string(got))
	}

	// Delete last column.
	doc = nativeMarkdownTableTestDoc(t, base, 2, 2)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableDeleteColumn(doc, ctx) {
		t.Fatal("delete last column failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if strings.Contains(md, "| 3 |") || !strings.Contains(md, "| A | B |") || !strings.Contains(md, "| 4 | 5 |") {
		t.Fatalf("markdown after delete last column:\n%s", md)
	}

	// Delete table.
	doc = nativeMarkdownTableTestDoc(t, "before\n\n"+base+"\nafter\n", 0, 0)
	ctx = nativeMarkdownTableContextFor(doc.richDoc)
	if !nativeMarkdownTableDelete(doc, ctx) {
		t.Fatal("delete table failed")
	}
	md = nativeMarkdownFromRich(doc.richDoc.Text())
	if md != "before\n\nafter" {
		t.Fatalf("markdown after delete table = %q", md)
	}
}

func TestNativeMarkdownTableInsertPreservesFencedLanguage(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "table.md")
	body := "```go\nfmt.Println(1)\n```\n\nText here.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("could not enter WYSIWYG: %q", doc.wyReason)
	}
	// Put caret at the end of "Text here."
	doc.richDoc.SetSelection(doc.richDoc.Text().Len(), doc.richDoc.Text().Len())
	if !app.nativeMarkdownInsertTable(doc) {
		t.Fatal("insert table failed")
	}
	app.syncNativeMarkdownFromRichState(pt, doc)
	if !strings.Contains(doc.text, "```go\n") {
		t.Fatalf("fenced language lost after table insert:\n%s", doc.text)
	}
	if !strings.Contains(doc.text, "| Column 1 | Column 2 | Column 3 |") && !strings.Contains(doc.text, "| 列 1 | 列 2 | 列 3 |") {
		t.Fatalf("table missing after insert:\n%s", doc.text)
	}
	// Saving remains stable and round-trips through the rich editor.
	if reason := nativeMarkdownWYSIWYGReason(doc.text, doc.name); reason != "" {
		t.Fatalf("document after table insert should remain WYSIWYG eligible, got %q:\n%s", reason, doc.text)
	}
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
}

func TestNativeMarkdownInsertTableAtContexts(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	cases := []struct {
		name string
		src  string
		pos  int
	}{
		{"end no newline", "Text", 4},
		{"middle of paragraph", "abcd", 2},
		{"after newline empty paragraph", "Text\n", 5},
		{"empty document", "", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			txt, err := nativeMarkdownParseRich(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			doc := &nativeMarkdownDoc{richDoc: richtext.NewDocument(txt)}
			doc.richDoc.SetSelection(tc.pos, tc.pos)
			if !app.nativeMarkdownInsertTable(doc) {
				t.Fatal("insert table returned false")
			}
			md := nativeMarkdownFromRich(doc.richDoc.Text())
			if !strings.Contains(md, "| Column 1 | Column 2 | Column 3 |") && !strings.Contains(md, "| 列 1 | 列 2 | 列 3 |") {
				t.Fatalf("inserted markdown missing table:\n%s", md)
			}
			switch tc.name {
			case "end no newline":
				if !strings.HasPrefix(md, "Text\n\n|") {
					t.Fatalf("text before/following table lost:\n%s", md)
				}
			case "middle of paragraph":
				if !strings.HasPrefix(md, "ab\n\n|") || !strings.Contains(md, "\n\ncd") {
					t.Fatalf("paragraph split lost surrounding text:\n%s", md)
				}
			}
			if reason := nativeMarkdownWYSIWYGReason(md, "a.md"); reason != "" {
				t.Fatalf("inserted table document not stable: %q\n%s", reason, md)
			}
		})
	}
}
