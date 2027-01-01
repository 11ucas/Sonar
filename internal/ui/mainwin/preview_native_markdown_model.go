package mainwin

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

const (
	// nativeMarkdownWYSIWYGMaxBytes keeps interactive rich-text editing
	// responsive. Larger documents stay available in preview and source modes.
	nativeMarkdownWYSIWYGMaxBytes = 256 << 10
	nativeMarkdownCodeIDPrefix    = "mdcode:"
	// nativeMarkdownRawIDPrefix marks paragraphs that hold an unsupported
	// block's verbatim Markdown source inside the rich editor. They render as
	// code-style source boxes and are serialized back unchanged.
	nativeMarkdownRawIDPrefix = "mdraw:"
	// nativeMarkdownSpacerID marks empty normal paragraphs inserted between two
	// adjacent raw source blocks so they render as separate boxes and give the
	// caret a place to type between them. Empty spacers are skipped on save.
	nativeMarkdownSpacerID = "mdspacer"
)

var nativeMarkdownReferenceDef = regexp.MustCompile(`^[ \t]{0,3}\[[^\]]+\]:[ \t]*\S+`)

// nativeMarkdownHeading is one entry in the native preview's outline.
type nativeMarkdownHeading struct {
	Level int
	Text  string
	Slug  string
}

func nativeMarkdownExtensions() parser.Extensions {
	return parser.GFM | parser.ExtFootnotes | parser.ExtMath | parser.ExtDollarMath | parser.ExtAlerts | parser.ExtFrontmatter
}

func nativeMarkdownParser() *parser.Document {
	return parser.New(nativeMarkdownExtensions())
}

// nativeMarkdownHeadings extracts h1-h4 headings from src in document order.
func nativeMarkdownHeadings(src string) []nativeMarkdownHeading {
	d := nativeMarkdownParser()
	d.Set(src)
	var out []nativeMarkdownHeading
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind != parser.Heading || b.Level < 1 || b.Level > 4 {
			continue
		}
		text := strings.TrimSpace(parser.PlainText(d.Inlines(i)))
		if text == "" {
			continue
		}
		out = append(out, nativeMarkdownHeading{Level: b.Level, Text: text, Slug: markdown.Slug(text)})
	}
	return out
}

// nativeMarkdownWYSIWYGReason returns why src cannot enter native rich-text
// editing, or "" when the document round-trips losslessly. Callers must still
// pass the result through preview labels; the codes are stable.
func nativeMarkdownWYSIWYGReason(src, filename string) string {
	if reason := nativeMarkdownQuickReason(src, filename); reason != "" {
		return reason
	}
	txt1, err := nativeMarkdownParseRich(src)
	if err != nil {
		return "unstable"
	}
	out1 := nativeMarkdownFromRich(txt1)
	txt2, err := nativeMarkdownParseRich(out1)
	if err != nil {
		return "unstable"
	}
	fp1, err1 := nativeMarkdownFingerprint(txt1)
	fp2, err2 := nativeMarkdownFingerprint(txt2)
	if err1 != nil || err2 != nil || fp1 != fp2 {
		return "unstable"
	}
	if nativeMarkdownFromRich(txt2) != out1 {
		return "unstable"
	}
	return ""
}

// nativeMarkdownCanonical returns the canonical rich-text Markdown for src when
// it is eligible for WYSIWYG, for saved-state comparisons after undo.
func nativeMarkdownCanonical(src, filename string) (string, bool) {
	if nativeMarkdownWYSIWYGReason(src, filename) != "" {
		return "", false
	}
	txt, err := nativeMarkdownParseRich(src)
	if err != nil {
		return "", false
	}
	return nativeMarkdownFromRich(txt), true
}

// nativeMarkdownQuickReason checks the cheap, syntax-only conditions that make
// a document unavailable to the native rich-text editor. It deliberately does
// not run the round-trip check.
func nativeMarkdownQuickReason(src, filename string) string {
	if strings.EqualFold(fileExt(filename), ".mdx") {
		return "mdx"
	}
	if len(src) > nativeMarkdownWYSIWYGMaxBytes {
		return "too_large"
	}
	if nativeMarkdownHasReferenceDef(src) {
		return "reference_links"
	}
	return ""
}

func nativeMarkdownLineBreakTag(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "<")
	s = strings.TrimSuffix(s, ">")
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "/")
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "/")
	return s == "br"
}

func nativeMarkdownValidCodeInfo(info string) bool {
	if info == "" || len(info) > 48 {
		return false
	}
	for _, r := range info {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			continue
		}
		switch r {
		case '_', '+', '-', '.', '#':
			continue
		default:
			return false
		}
	}
	return true
}

// nativeMarkdownHasReferenceDef reports whether prose has a link reference
// definition outside fenced code blocks. Footnote definitions are matched too
// and rejected separately as footnotes by the parser scan.
func nativeMarkdownHasReferenceDef(src string) bool {
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if indent <= 3 {
			if !inFence {
				if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
					ch := trimmed[0]
					n := 0
					for n < len(trimmed) && trimmed[n] == ch {
						n++
					}
					if n >= 3 {
						inFence = true
						fenceChar, fenceLen = ch, n
						continue
					}
				}
			} else {
				n := 0
				for n < len(trimmed) && trimmed[n] == fenceChar {
					n++
				}
				if n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
					inFence = false
					continue
				}
			}
		}
		if inFence {
			continue
		}
		if nativeMarkdownReferenceDef.MatchString(line) {
			// Footnote definitions are footnotes, not reference links; the
			// parser scan gives the more specific reason. Avoid rejecting them
			// here so the reported reason stays footnotes.
			if strings.HasPrefix(strings.TrimSpace(line), "[^") {
				continue
			}
			return true
		}
	}
	return false
}

// nativeMarkdownParseRich parses Markdown into rich text for editing. Normal
// blocks use ui/richtext's Markdown model; blocks or inline syntax that model
// cannot represent losslessly become raw source paragraphs marked with
// nativeMarkdownRawIDPrefix, so the rest of the document stays editable as
// rich text while the unsupported block keeps an editable source box.
func nativeMarkdownParseRich(src string) (richtext.Text, error) {
	d := nativeMarkdownParser()
	d.Set(src)
	var paras []richtext.Paragraph
	rawIndex, spacerIndex := 0, 0
	prevLastCode := false
	for child := range d.Children(0) {
		b := d.Block(child)
		start, end := b.Start, b.End
		if start < 0 || end > len(src) || end < start {
			return richtext.Text{}, errors.New("invalid block range")
		}
		var next []richtext.Paragraph
		if ok, kind := nativeMarkdownBlockFitsRich(d, child); !ok {
			rawID := fmt.Sprintf("%s%d:%s", nativeMarkdownRawIDPrefix, rawIndex, kind)
			rawIndex++
			for _, line := range strings.Split(src[start:end], "\n") {
				p := richtext.Paragraph{Style: richtext.ParagraphStyle{CodeBlock: true, ID: rawID}}
				if line != "" {
					p.Runs = []richtext.Run{{Text: line}}
				}
				next = append(next, p)
			}
		} else {
			seg, err := nativeMarkdownParseRichSegment(src[start:end])
			if err != nil {
				return richtext.Text{}, err
			}
			next = seg
		}
		if len(next) == 0 {
			continue
		}
		// Adjacent code-like blocks (normal fences, raw source boxes) would
		// render as one continuous code block; separate them with an empty
		// normal paragraph that is skipped on save until the user types in it.
		if prevLastCode && next[0].Style.CodeBlock {
			paras = append(paras, richtext.Paragraph{Style: richtext.ParagraphStyle{ID: fmt.Sprintf("%s:%d", nativeMarkdownSpacerID, spacerIndex)}})
			spacerIndex++
		}
		paras = append(paras, next...)
		prevLastCode = next[len(next)-1].Style.CodeBlock
	}
	if len(paras) == 0 {
		return richtext.TextOf(), nil
	}
	return richtext.TextOf(paras...), nil
}

// nativeMarkdownBlockFitsRich reports whether one block (and its descendants)
// can be represented by the rich-text model. When false, kind names the
// unsupported syntax for the raw source box ID.
func nativeMarkdownBlockFitsRich(d *parser.Document, i int) (bool, string) {
	b := d.Block(i)
	switch b.Kind {
	case parser.Frontmatter:
		return false, "frontmatter"
	case parser.MathBlock:
		return false, "math"
	case parser.HTMLBlock:
		return false, "html"
	case parser.FootnoteDefinition:
		return false, "footnote"
	case parser.ThematicBreak:
		return false, "rule"
	case parser.CodeBlock:
		info := strings.TrimSpace(b.Info())
		if info == "" {
			return true, ""
		}
		first, _, _ := strings.Cut(info, " ")
		if strings.EqualFold(first, "mermaid") {
			return false, "mermaid"
		}
		if !nativeMarkdownValidCodeInfo(info) {
			return false, "code"
		}
	case parser.List:
		if b.Ordered && b.Number != 1 {
			return false, "list"
		}
	case parser.Quote:
		if b.Alert != parser.NoAlert {
			return false, "callout"
		}
	}
	in := d.Inlines(i)
	for k := range in {
		switch in[k].Kind {
		case parser.Math:
			return false, "math"
		case parser.FootnoteRef:
			return false, "footnote"
		case parser.HTML:
			if !nativeMarkdownLineBreakTag(in[k].Text) {
				return false, "html"
			}
		case parser.Link, parser.Image:
			if strings.TrimSpace(in[k].Title) != "" {
				return false, "syntax"
			}
		}
	}
	for child := range d.Children(i) {
		if ok, kind := nativeMarkdownBlockFitsRich(d, child); !ok {
			return false, kind
		}
	}
	return true, ""
}

// nativeMarkdownParseRichSegment converts one supported top-level block. Code
// fence info is stored in paragraph IDs because MyGo v0.11.1 richtext does not
// model it; every parsed code paragraph gets a marker ID, even plain fences,
// so newly typed or split raw/code lines can be attributed to their block.
func nativeMarkdownParseRichSegment(segment string) ([]richtext.Paragraph, error) {
	raw := richtext.ParseMarkdown(segment)
	d := parser.New(parser.GFM | parser.ExtFootnotes)
	d.Set(segment)
	var infos []string
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind == parser.CodeBlock {
			infos = append(infos, strings.TrimSpace(d.Block(i).Info()))
		}
	}
	paras := make([]richtext.Paragraph, 0, raw.ParagraphCount())
	group, prevCode := -1, false
	for _, p := range raw.Paragraphs() {
		if p.Style.CodeBlock {
			if !prevCode {
				group++
			}
			if group >= len(infos) {
				return nil, errors.New("code block count mismatch")
			}
			p.Style.ID = nativeMarkdownCodeIDPrefix + infos[group]
			prevCode = true
		} else {
			prevCode = false
		}
		paras = append(paras, p)
	}
	if group+1 != len(infos) {
		return nil, errors.New("code block count mismatch")
	}
	return paras, nil
}

// nativeMarkdownCollectParas returns all paragraphs of txt in order.
func nativeMarkdownCollectParas(txt richtext.Text) []richtext.Paragraph {
	paras := make([]richtext.Paragraph, 0, txt.ParagraphCount())
	for _, p := range txt.Paragraphs() {
		paras = append(paras, p)
	}
	return paras
}

// nativeMarkdownParaRawKeys returns, per paragraph, the raw-block ID it
// belongs to, or "" for normal rich paragraphs. Paragraphs explicitly marked
// with a marker ID use it; unmarked code paragraphs that appeared from editing
// (for example pressing Enter in a code/source block) inherit the nearest
// marked block in the same contiguous code run.
func nativeMarkdownParaRawKeys(paras []richtext.Paragraph) []string {
	keys := make([]string, len(paras))
	for i := range paras {
		if strings.HasPrefix(paras[i].Style.ID, nativeMarkdownRawIDPrefix) {
			keys[i] = paras[i].Style.ID
		}
	}
	for start := 0; start < len(paras); {
		if !paras[start].Style.CodeBlock {
			start++
			continue
		}
		end := start
		for end < len(paras) && paras[end].Style.CodeBlock {
			end++
		}
		// Forward: unmarked lines inherit a preceding raw block unless a
		// normal code marker resets the run.
		lastRaw := ""
		for i := start; i < end; i++ {
			id := paras[i].Style.ID
			switch {
			case strings.HasPrefix(id, nativeMarkdownRawIDPrefix):
				lastRaw = id
			case strings.HasPrefix(id, nativeMarkdownCodeIDPrefix):
				lastRaw = ""
			default:
				if lastRaw != "" {
					keys[i] = lastRaw
				}
			}
		}
		// Backward: unmarked leading lines before the first raw marker belong
		// to that raw block unless a normal code marker separates them.
		nextRaw := ""
		for i := end - 1; i >= start; i-- {
			id := paras[i].Style.ID
			switch {
			case strings.HasPrefix(id, nativeMarkdownRawIDPrefix):
				nextRaw = id
			case strings.HasPrefix(id, nativeMarkdownCodeIDPrefix):
				nextRaw = ""
			default:
				if keys[i] == "" && nextRaw != "" {
					keys[i] = nextRaw
				}
			}
		}
		start = end
	}
	return keys
}

func nativeMarkdownIsRawStyle(style richtext.ParagraphStyle) bool {
	return strings.HasPrefix(style.ID, nativeMarkdownRawIDPrefix)
}

func nativeMarkdownIsEmptySpacer(p richtext.Paragraph) bool {
	if !strings.HasPrefix(p.Style.ID, nativeMarkdownSpacerID) {
		return false
	}
	for _, r := range p.Runs {
		if r.Text != "" {
			return false
		}
	}
	return true
}

// nativeMarkdownRawBlockCount counts distinct raw source blocks currently in
// the rich document (used for the WYSIWYG hint banner).
func nativeMarkdownRawBlockCount(txt richtext.Text) int {
	paras := nativeMarkdownCollectParas(txt)
	keys := nativeMarkdownParaRawKeys(paras)
	seen := map[string]bool{}
	for _, k := range keys {
		if k != "" {
			seen[k] = true
		}
	}
	return len(seen)
}

// nativeMarkdownFromRich serializes rich text back to Markdown. Normal
// paragraphs use ui/richtext's Markdown writer (with fence languages restored
// from paragraph IDs); raw paragraphs are emitted verbatim as their original
// blocks, separated from neighboring blocks by blank lines.
func nativeMarkdownFromRich(txt richtext.Text) string {
	paras := nativeMarkdownCollectParas(txt)
	if len(paras) == 0 {
		return ""
	}
	rawKeys := nativeMarkdownParaRawKeys(paras)
	hasRaw := false
	for _, k := range rawKeys {
		if k != "" {
			hasRaw = true
			break
		}
	}
	if !hasRaw {
		return nativeMarkdownSerializeNormal(paras)
	}
	var blocks []string
	var normal []richtext.Paragraph
	flushNormal := func() {
		if len(normal) == 0 {
			return
		}
		if md := nativeMarkdownSerializeNormal(normal); md != "" {
			blocks = append(blocks, md)
		}
		normal = nil
	}
	for i := 0; i < len(paras); {
		if rawKeys[i] == "" {
			if !nativeMarkdownIsEmptySpacer(paras[i]) {
				normal = append(normal, paras[i])
			}
			i++
			continue
		}
		flushNormal()
		key := rawKeys[i]
		var lines []string
		for i < len(paras) && rawKeys[i] == key {
			lines = append(lines, nativeMarkdownRunsText(paras[i].Runs))
			i++
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	flushNormal()
	return strings.Join(blocks, "\n\n")
}

// nativeMarkdownSerializeNormal serializes a run of non-raw paragraphs and
// restores fenced code languages from mdcode: paragraph IDs, which
// Text.Markdown leaves out in MyGo v0.11.1.
func nativeMarkdownSerializeNormal(paras []richtext.Paragraph) string {
	if len(paras) == 0 {
		return ""
	}
	md := richtext.TextOf(paras...).Markdown()
	var langs []string
	for i := 0; i < len(paras); {
		if !paras[i].Style.CodeBlock || nativeMarkdownIsRawStyle(paras[i].Style) {
			i++
			continue
		}
		lang := ""
		j := i
		for ; j < len(paras) && paras[j].Style.CodeBlock && !nativeMarkdownIsRawStyle(paras[j].Style); j++ {
			if lang == "" && strings.HasPrefix(paras[j].Style.ID, nativeMarkdownCodeIDPrefix) {
				lang = strings.TrimPrefix(paras[j].Style.ID, nativeMarkdownCodeIDPrefix)
			}
		}
		langs = append(langs, lang)
		i = j
	}
	hasLang := false
	for _, l := range langs {
		if l != "" {
			hasLang = true
			break
		}
	}
	if !hasLang {
		return md
	}
	d := parser.New(parser.GFM)
	d.Set(md)
	var blocks []int
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind == parser.CodeBlock {
			blocks = append(blocks, i)
		}
	}
	if len(blocks) != len(langs) {
		return md
	}
	type ins struct {
		at   int
		text string
	}
	var list []ins
	for k, bi := range blocks {
		lang := langs[k]
		if lang == "" {
			continue
		}
		b := d.Block(bi)
		at := b.Start
		// Block.Start points at the opening fence for fenced blocks. Be
		// tolerant of surrounding quote prefixes if parser offsets differ.
		if at < 0 || at >= len(md) || md[at] != '`' {
			lineStart := strings.LastIndexByte(md[:min(max(at, 0), len(md))], '\n') + 1
			lineEnd := strings.IndexByte(md[lineStart:], '\n')
			if lineEnd < 0 {
				lineEnd = len(md)
			} else {
				lineEnd += lineStart
			}
			p := strings.IndexByte(md[lineStart:lineEnd], '`')
			if p < 0 {
				return md
			}
			at = lineStart + p
		}
		for at < len(md) && md[at] == '`' {
			at++
		}
		if at > len(md) {
			return md
		}
		list = append(list, ins{at: at, text: lang})
	}
	if len(list) == 0 {
		return md
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at < list[j].at })
	var b strings.Builder
	prev := 0
	for _, x := range list {
		if x.at < prev || x.at > len(md) {
			return md
		}
		b.WriteString(md[prev:x.at])
		b.WriteString(x.text)
		prev = x.at
	}
	b.WriteString(md[prev:])
	return b.String()
}

func nativeMarkdownFingerprint(txt richtext.Text) (string, error) {
	b, err := json.Marshal(txt)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// nativeMarkdownCodeLanguage returns the language token carried by a
// rich-text code paragraph, or "".
func nativeMarkdownCodeLanguage(style richtext.ParagraphStyle) string {
	if !style.CodeBlock || !strings.HasPrefix(style.ID, nativeMarkdownCodeIDPrefix) {
		return ""
	}
	return strings.TrimPrefix(style.ID, nativeMarkdownCodeIDPrefix)
}

// nativeMarkdownSetCodeLanguage updates every selected rich-text code
// paragraph to lang. Other paragraphs keep their IDs.
func nativeMarkdownSetCodeLanguage(doc *richtext.Document, lang string) {
	if doc == nil {
		return
	}
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	start, end := anchor, caret
	changed := false
	doc.Edit(func(e *richtext.Edit) {
		e.FormatParagraphs(start, end, func(p *richtext.ParagraphStyle) {
			if !p.CodeBlock || nativeMarkdownIsRawStyle(*p) {
				return
			}
			next := nativeMarkdownCodeIDPrefix + lang
			if p.ID != next {
				p.ID = next
				changed = true
			}
		})
	})
	_ = changed
}

func fileExt(name string) string {
	name = strings.TrimSpace(name)
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return ""
	}
	return strings.ToLower(name[i:])
}
