package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

func (a *App) peekNativeMarkdownImage(doc *nativeMarkdownDoc, rawURL string) ui.ImageSource {
	if doc == nil {
		return nil
	}
	key := strings.TrimSpace(rawURL)
	doc.imageMu.Lock()
	defer doc.imageMu.Unlock()
	e := doc.images[key]
	if e == nil {
		return nil
	}
	select {
	case <-e.done:
		return e.src
	default:
		return nil
	}
}

// attachNativeMarkdownImages fills already-decoded attachments and starts
// background loads for the rest. Text stays immutable; modified paragraphs
// get a copied run slice.
func (a *App) attachNativeMarkdownImages(pt *PreviewTab, doc *nativeMarkdownDoc, txt richtext.Text) richtext.Text {
	any := false
	paras := make([]richtext.Paragraph, 0, txt.ParagraphCount())
	for _, p := range txt.Paragraphs() {
		var runs []richtext.Run
		copied := false
		for i, r := range p.Runs {
			att := r.Attributes.Attachment
			if att == nil || strings.TrimSpace(att.URL) == "" {
				continue
			}
			raw := strings.TrimSpace(att.URL)
			a.requestNativeMarkdownImage(pt, doc, raw)
			src := a.peekNativeMarkdownImage(doc, raw)
			if src == nil {
				continue
			}
			if !copied {
				runs = append([]richtext.Run(nil), p.Runs...)
				copied = true
			}
			next := *att
			next.Image = src
			runs[i].Attributes.Attachment = &next
			any = true
		}
		if copied {
			p.Runs = runs
		}
		paras = append(paras, p)
	}
	if !any {
		return txt
	}
	return richtext.TextOf(paras...)
}

// ensureNativeMarkdownRich builds the rich-text document from the shared
// Markdown buffer when it is absent or stale.
func (a *App) ensureNativeMarkdownRich(pt *PreviewTab, doc *nativeMarkdownDoc) bool {
	if doc == nil {
		return false
	}
	if doc.richDoc != nil && doc.richBase == doc.text {
		return true
	}
	txt, err := nativeMarkdownParseRich(doc.text)
	if err != nil {
		doc.wyReason = "unstable"
		return false
	}
	txt = a.attachNativeMarkdownImages(pt, doc, txt)
	doc.richDoc = richtext.NewDocument(txt)
	doc.richBase = doc.text
	doc.richClean = txt
	doc.rawBlocks = nativeMarkdownRawBlockCount(txt)
	doc.linkOpen = false
	doc.linkDraft = ""
	doc.linkAnchor = ""
	return true
}

// syncNativeMarkdownFromRichState flushes semantic user edits from the rich
// document back into the shared Markdown buffer. Returning to the exact
// pre-edit rich text does not rewrite Markdown.
func (a *App) syncNativeMarkdownFromRichState(pt *PreviewTab, doc *nativeMarkdownDoc) bool {
	if doc == nil || doc.richDoc == nil {
		return false
	}
	cur := doc.richDoc.Text()
	if cur.Equal(doc.richClean) {
		return false
	}
	text := nativeMarkdownFromRich(cur)
	if !doc.savedCanonicalKnown {
		doc.savedCanonicalKnown = true
		if canonical, ok := nativeMarkdownCanonical(doc.savedText, doc.name); ok {
			doc.savedCanonical = canonical
		} else {
			doc.savedCanonical = "\x00"
		}
	}
	// Undoing a rich edit back to the saved semantics keeps the saved
	// source bytes untouched and clears dirty even if serialization would
	// normalize trailing whitespace or newlines.
	if doc.savedCanonical != "" && doc.savedCanonical != "\x00" && text == doc.savedCanonical {
		doc.text = doc.savedText
	} else {
		doc.text = text
	}
	doc.richBase = doc.text
	doc.richClean = cur
	doc.wyReason = ""
	doc.rawBlocks = nativeMarkdownRawBlockCount(cur)
	doc.toc = nativeMarkdownHeadings(doc.text)
	a.updateNativeMarkdownDirty(pt, doc)
	a.syncNativeMarkdownToolbar(pt)
	return true
}

func (a *App) buildNativeMarkdownRichEditor(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) ui.Element {
	opts := richtext.EditorOptions{
		Label:       doc.name,
		Placeholder: a.t("preview.md_placeholder"),
		Font:        ui.Font{Size: 14, LineHeight: 1.72},
		Theme:       a.nativeMarkdownRichTheme(),
		OnLink: func(url string) {
			if c.Modifiers()&(ui.Cmd|ui.Ctrl) == 0 {
				return
			}
			a.handleNativeMarkdownLink(pt, doc, url)
		},
		OnLinkCommand: func() {
			a.openNativeMarkdownLinkPopover(pt, doc)
			if a.win != nil {
				a.win.Invalidate()
			}
		},
		OnKey: func(key ui.Key, mods ui.Modifiers) bool {
			if mods&(ui.Cmd|ui.Ctrl) != 0 && key == ui.KeyS {
				a.saveNativeMarkdown(pt, false)
				return true
			}
			return false
		},
		Spans: func(p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
			return a.highlightNativeMarkdownCodeSpans(doc, p, style, spans)
		},
		SpansVersion: doc.spansVer,
	}
	ed := richtext.EditorBase(c, doc.richDoc, opts).Fill()
	if doc.focusRich {
		doc.focusRich = false
		ed = ed.Focus()
	}
	if ed.Changed() {
		if a.syncNativeMarkdownFromRichState(pt, doc) {
			a.syncNativeMarkdownToolbar(pt)
		}
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	return ed
}

// highlightNativeMarkdownCodeSpans colors fenced code inside the rich-text
// editor with the same MyGo tokenizer and colors as source/preview code.
func (a *App) highlightNativeMarkdownCodeSpans(doc *nativeMarkdownDoc, p int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
	if doc == nil || doc.richDoc == nil || !style.CodeBlock || nativeMarkdownIsRawStyle(style) {
		return spans
	}
	lang := nativeMarkdownCodeLanguage(style)
	if lang == "" {
		// A newly split code line may not carry the paragraph ID yet; take
		// the language of the contiguous code block it belongs to.
		var paras []richtext.Paragraph
		for _, pad := range doc.richDoc.Text().Paragraphs() {
			paras = append(paras, pad)
		}
		for k := p - 1; k >= 0 && k < len(paras) && paras[k].Style.CodeBlock; k-- {
			if l := nativeMarkdownCodeLanguage(paras[k].Style); l != "" {
				lang = l
				break
			}
		}
	}
	if lang == "" {
		return spans
	}
	style.ID = nativeMarkdownCodeIDPrefix + lang
	l := editor.LanguageNamed(lang)
	if l == nil || l.Tokenizer == nil || len(spans) == 0 {
		return spans
	}
	var plain strings.Builder
	for _, sp := range spans {
		plain.WriteString(sp.Text)
	}
	line := plain.String()
	if line == "" {
		return spans
	}
	// Reconstruct the tokenizer state from earlier lines of the same fenced
	// block so multi-line comments and strings keep their colors.
	state := uint64(0)
	var paras []richtext.Paragraph
	for _, pad := range doc.richDoc.Text().Paragraphs() {
		paras = append(paras, pad)
	}
	if p >= 0 && p < len(paras) {
		start := p
		for start > 0 && paras[start-1].Style.CodeBlock && paras[start-1].Style.ID == style.ID {
			start--
		}
		for k := start; k < p; k++ {
			var b strings.Builder
			for _, r := range paras[k].Runs {
				b.WriteString(r.Text)
			}
			_, state = l.Tokenizer.Tokenize(b.String(), state, nil)
		}
	}
	toks, _ := l.Tokenizer.Tokenize(line, state, nil)
	if len(toks) == 0 {
		return spans
	}
	theme := editor.DefaultTheme(a.uiTheme)
	out := make([]ui.Span, 0, len(toks)+1)
	start := 0
	for _, t := range toks {
		end := t.End
		if end <= start || start >= len(line) {
			continue
		}
		if end > len(line) {
			end = len(line)
		}
		out = append(out, ui.Span{Text: line[start:end], Color: theme.TokenColor(t.Kind)})
		start = end
	}
	if start < len(line) {
		out = append(out, ui.Span{Text: line[start:], Color: theme.TokenColor(editor.TokenText)})
	}
	if len(out) == 0 {
		return spans
	}
	return out
}

func (a *App) nativeMarkdownRichTheme() *richtext.Theme {
	base := richtext.DefaultTheme(a.uiTheme)
	p := a.palette
	th := *base
	th.Text = p.TextPrimary
	th.Muted = p.TextMuted
	th.Link = p.AccentInfo
	th.Caret = p.AccentInfo
	th.Code = p.TextPrimary
	th.CodeSize = 12.5 / 14.0
	th.CodeBackground = p.BgActive
	th.CodeBlockBackground = p.BgSidebar
	th.CodeBlockRadius = 0.55
	th.CodeBlockPadding = [2]float32{0.95, 0.75}
	th.ParagraphSpacing = 0.7
	th.Indent = 1.55
	th.Marker = p.TextMuted
	th.Checkbox = p.AccentInfo
	th.TableBorder = p.BorderDefault
	th.TableHeaderBackground = p.BgSidebar
	th.TableCellPadding = [2]float32{0.6, 0.4}
	th.TableSpacing = 0.85
	th.QuoteBar = p.BorderStrong
	th.QuoteText = p.TextSecondary
	th.QuoteBarWidth = 3
	sizes := [6]float32{22.0 / 14.0, 17.0 / 14.0, 14.5 / 14.0, 13.5 / 14.0, 13.5 / 14.0, 13.5 / 14.0}
	weights := [6]int{650, 600, 600, 600, 600, 600}
	for i := range th.Headings {
		col := p.TextPrimary
		if i >= 3 {
			col = p.TextSecondary
		}
		th.Headings[i] = richtext.HeadingStyle{Size: sizes[i], Weight: weights[i], Color: col, Top: 0.7, Bottom: 0.3, LineHeight: 1.3}
	}
	return &th
}

func (a *App) viewNativeMarkdownWYSIWYG(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) {
	if doc.richDoc == nil && !a.ensureNativeMarkdownRich(pt, doc) {
		ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, a.tf("preview.md_wy_unavailable_toast", a.nativeMarkdownWYSIWYGReasonLabel(doc.wyReason))).FontSize(12.5).TextColor(a.palette.TextMuted)
		})
		return
	}
	ui.Column(c.Key(fmt.Sprintf("native-md-wysiwyg:%d", pt.ID))).Fill().Children(func() {
		a.viewNativeMarkdownFormatBar(c, pt, doc)
		if doc.rawBlocks > 0 {
			p := a.palette
			ui.Row(c).FillWidth().Height(28).PaddingX(12).Gap(6).AlignItems(ui.Center).
				Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				ui.Icon(c, theme.IconInfo).Size(12, 12).TextColor(p.TextMuted)
				ui.Text(c, a.t("preview.md_raw_blocks_hint")).FontSize(11.5).TextColor(p.TextSecondary).SingleLine().Grow(1).MinWidth(0)
			})
		}
		ui.Column(c).Fill().AlignItems(ui.Center).Children(func() {
			ui.Column(c.Key(fmt.Sprintf("native-md-wy-column:%d", pt.ID))).Width(860).MaxWidthPercent(100).FillHeight().Padding(8, 14, 52, 14).Children(func() {
				a.buildNativeMarkdownRichEditor(c, pt, doc)
			})
		})
	})
}

// applyNativeMarkdownRich runs a formatting command and flushes the result
// back into the shared Markdown buffer in the same frame.
func (a *App) applyNativeMarkdownRich(pt *PreviewTab, doc *nativeMarkdownDoc, fn func(*richtext.Document)) {
	if pt == nil || doc == nil || doc.richDoc == nil || fn == nil {
		return
	}
	fn(doc.richDoc)
	a.syncNativeMarkdownFromRichState(pt, doc)
	doc.focusRich = true
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) openNativeMarkdownLinkPopover(pt *PreviewTab, doc *nativeMarkdownDoc) {
	link := ""
	if doc.richDoc != nil {
		link = doc.richDoc.Formatting().Link
	}
	doc.linkOpen = true
	doc.linkDraft = link
	doc.linkAnchor = link
	doc.linkFocus = true
}

func (a *App) applyNativeMarkdownLink(pt *PreviewTab, doc *nativeMarkdownDoc, url string, close bool) {
	if doc == nil || doc.richDoc == nil {
		return
	}
	url = strings.TrimSpace(url)
	if close {
		doc.linkOpen = false
	}
	a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) {
		d.SetLink(url)
	})
}
