package preview

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/provider"
)

const (
	wordCacheCapacity       = 4
	maxWordFileBytes        = 128 << 20
	maxWordDocumentXMLBytes = 32 << 20
	maxWordStylesXMLBytes   = 4 << 20
	maxWordNumberingBytes   = 4 << 20
	maxWordRelsXMLBytes     = 2 << 20
	maxWordCoreXMLBytes     = 1 << 20
	maxWordBlocks           = 20000
	maxWordRuns             = 200000
	maxWordRunsPerParagraph = 2000
	maxWordTableDepth       = 6
	maxWordImageBytes       = 20 << 20
	maxWordOutlineItems     = 500
	maxWordBlocksPage       = 300
)

var (
	defaultWordPageWidth  = 816
	defaultWordPageHeight = 1056
	defaultWordMargin     = 96
)

// WordMetaResponse describes a parsed Word document's metadata, outline,
// bookmarks, page geometry and document statistics.
type WordMetaResponse struct {
	Title          string            `json:"title,omitempty"`
	Author         string            `json:"author,omitempty"`
	Format         string            `json:"format"`
	BlockCount     int               `json:"blockCount"`
	ParagraphCount int               `json:"paragraphCount"`
	CharCount      int               `json:"charCount"`
	Outline        []WordOutlineItem `json:"outline"`
	Bookmarks      map[string]int    `json:"bookmarks,omitempty"`
	Page           WordPageSetup     `json:"page"`
	Truncated      bool              `json:"truncated,omitempty"`
}

// WordOutlineItem is one heading entry in the document outline.
type WordOutlineItem struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Block int    `json:"block"`
}

// WordPageSetup describes page geometry in CSS pixels (96 DPI).
type WordPageSetup struct {
	Width        int `json:"width"`
	Height       int `json:"height"`
	MarginTop    int `json:"marginTop"`
	MarginRight  int `json:"marginRight"`
	MarginBottom int `json:"marginBottom"`
	MarginLeft   int `json:"marginLeft"`
}

// WordBlock is one top-level or nested document block.
type WordBlock struct {
	Type      string         `json:"type"`
	Paragraph *WordParagraph `json:"paragraph,omitempty"`
	Table     *WordTable     `json:"table,omitempty"`
}

// WordParagraph is a styled paragraph.
type WordParagraph struct {
	Heading           int           `json:"heading,omitempty"`
	Align             string        `json:"align,omitempty"`
	MarginLeft        int           `json:"marginLeft,omitempty"`
	MarginRight       int           `json:"marginRight,omitempty"`
	TextIndent        int           `json:"textIndent,omitempty"`
	MarginTop         int           `json:"marginTop,omitempty"`
	MarginBottom      int           `json:"marginBottom,omitempty"`
	LineHeight        float64       `json:"lineHeight,omitempty"`
	LineHeightPx      int           `json:"lineHeightPx,omitempty"`
	Background        string        `json:"background,omitempty"`
	BorderBottom      bool          `json:"borderBottom,omitempty"`
	BorderBottomColor string        `json:"borderBottomColor,omitempty"`
	List              *WordListInfo `json:"list,omitempty"`
	Bookmarks         []string      `json:"bookmarks,omitempty"`
	Runs              []WordRun     `json:"runs"`
}

// WordListInfo describes a numbered or bulleted list marker.
type WordListInfo struct {
	Level   int    `json:"level"`
	Marker  string `json:"marker"`
	Ordered bool   `json:"ordered,omitempty"`
}

// WordRun is a styled inline text or image run.
type WordRun struct {
	Text         string     `json:"text,omitempty"`
	Bold         bool       `json:"bold,omitempty"`
	Italic       bool       `json:"italic,omitempty"`
	Underline    bool       `json:"underline,omitempty"`
	Strike       bool       `json:"strike,omitempty"`
	Superscript  bool       `json:"superscript,omitempty"`
	Subscript    bool       `json:"subscript,omitempty"`
	Caps         bool       `json:"caps,omitempty"`
	Color        string     `json:"color,omitempty"`
	Background   string     `json:"background,omitempty"`
	FontSize     float64    `json:"fontSize,omitempty"`
	FontFamily   string     `json:"fontFamily,omitempty"`
	FontEastAsia string     `json:"fontEastAsia,omitempty"`
	Link         string     `json:"link,omitempty"`
	LinkKind     string     `json:"linkKind,omitempty"`
	Image        *WordImage `json:"image,omitempty"`
}

// WordImage references an embedded image part inside the Word document.
type WordImage struct {
	RelationID string `json:"relationId"`
	Alt        string `json:"alt,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

// WordTable is a table with optional column widths in CSS pixels.
type WordTable struct {
	ColWidths []int          `json:"colWidths,omitempty"`
	Rows      []WordTableRow `json:"rows"`
}

// WordTableRow is one table row.
type WordTableRow struct {
	Header bool            `json:"header,omitempty"`
	Cells  []WordTableCell `json:"cells"`
}

// WordTableCell holds cell styling, merge spans and nested blocks.
type WordTableCell struct {
	ColSpan    int         `json:"colSpan,omitempty"`
	RowSpan    int         `json:"rowSpan,omitempty"`
	WidthPx    int         `json:"widthPx,omitempty"`
	WidthPct   float64     `json:"widthPct,omitempty"`
	Background string      `json:"background,omitempty"`
	VAlign     string      `json:"vAlign,omitempty"`
	Blocks     []WordBlock `json:"blocks"`
}

// WordError carries a stable error code for a Word preview failure. Codes
// include "encrypted", "corrupt", "too_large" and "invalid".
type WordError struct {
	Code    string
	Message string
}

func (e *WordError) Error() string { return e.Message }

// Unwrap lets errors.Is distinguish the common Word failure classes.
func (e *WordError) Unwrap() error {
	switch e.Code {
	case "encrypted":
		return ErrWordEncrypted
	case "corrupt":
		return ErrWordCorrupt
	case "too_large":
		return ErrWordTooLarge
	}
	return nil
}

var (
	// ErrWordEncrypted reports an encrypted Word document or unsupported OLE legacy .doc.
	ErrWordEncrypted = errors.New("word document is encrypted or uses an unsupported legacy format")
	// ErrWordCorrupt reports a damaged or unrecognizable Word document.
	ErrWordCorrupt = errors.New("word document is damaged")
	// ErrWordTooLarge reports a Word document above the parser size limits.
	ErrWordTooLarge = errors.New("word document is too large")
)

func newWordError(code, message string) error {
	return &WordError{Code: code, Message: message}
}

type wordImageAsset struct {
	RelationID string
	ZipPath    string
	Mime       string
	Size       int64
}

type parsedWordDocument struct {
	key        string
	meta       WordMetaResponse
	blocks     []WordBlock
	images     map[string]wordImageAsset
	lastAccess uint64
}

type wordCache struct {
	mu    sync.Mutex
	docs  map[string]*parsedWordDocument
	clock uint64
}

func newWordCache() *wordCache {
	return &wordCache{docs: make(map[string]*parsedWordDocument)}
}

func (c *wordCache) getOrParse(cacheID, localPath string) (*parsedWordDocument, error) {
	c.mu.Lock()
	c.clock++
	if d, ok := c.docs[cacheID]; ok {
		d.lastAccess = c.clock
		c.mu.Unlock()
		return d, nil
	}
	c.mu.Unlock()

	doc, err := parseWordFile(localPath)
	if err != nil {
		return nil, err
	}
	doc.key = cacheID

	c.mu.Lock()
	c.clock++
	doc.lastAccess = c.clock
	c.docs[cacheID] = doc
	for len(c.docs) > wordCacheCapacity {
		var victim *parsedWordDocument
		for _, d := range c.docs {
			if d.key == cacheID {
				continue
			}
			if victim == nil || d.lastAccess < victim.lastAccess {
				victim = d
			}
		}
		if victim == nil {
			break
		}
		delete(c.docs, victim.key)
	}
	c.mu.Unlock()
	return doc, nil
}

func (c *wordCache) dropHosts(hosts map[provider.HostID]struct{}) {
	if c == nil || len(hosts) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.docs {
		host, _, ok := strings.Cut(id, "|")
		if !ok {
			continue
		}
		if _, drop := hosts[provider.HostID(host)]; drop {
			delete(c.docs, id)
		}
	}
}

func (d *parsedWordDocument) metaResponse() WordMetaResponse {
	return d.meta
}

// XML building blocks shared by styles, numbering and document parsing.
type wOnOff struct {
	Val string `xml:"val,attr"`
}

func (o *wOnOff) on(def bool) bool {
	if o == nil {
		return def
	}
	v := strings.ToLower(strings.TrimSpace(o.Val))
	if v == "" {
		return true
	}
	switch v {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

type wVal struct {
	Val string `xml:"val,attr"`
}

type wNumPr struct {
	Ilvl  *wVal `xml:"ilvl"`
	NumID *wVal `xml:"numId"`
}

type wSpacing struct {
	Before   string `xml:"before,attr"`
	After    string `xml:"after,attr"`
	Line     string `xml:"line,attr"`
	LineRule string `xml:"lineRule,attr"`
}

type wInd struct {
	Left      string `xml:"left,attr"`
	Right     string `xml:"right,attr"`
	Start     string `xml:"start,attr"`
	End       string `xml:"end,attr"`
	FirstLine string `xml:"firstLine,attr"`
	Hanging   string `xml:"hanging,attr"`
}

type wShd struct {
	Fill string `xml:"fill,attr"`
	Val  string `xml:"val,attr"`
}

type wBorder struct {
	Val   string `xml:"val,attr"`
	Color string `xml:"color,attr"`
	Sz    string `xml:"sz,attr"`
}

type wPBdr struct {
	Bottom *wBorder `xml:"bottom"`
}

type wPPr struct {
	PStyle          *wVal     `xml:"pStyle"`
	PageBreakBefore *wOnOff   `xml:"pageBreakBefore"`
	NumPr           *wNumPr   `xml:"numPr"`
	Spacing         *wSpacing `xml:"spacing"`
	Ind             *wInd     `xml:"ind"`
	Jc              *wVal     `xml:"jc"`
	OutlineLvl      *wVal     `xml:"outlineLvl"`
	Shd             *wShd     `xml:"shd"`
	PBdr            *wPBdr    `xml:"pBdr"`
	RPr             *wRPr     `xml:"rPr"`
}

type wRFonts struct {
	Ascii    string `xml:"ascii,attr"`
	HAnsi    string `xml:"hAnsi,attr"`
	EastAsia string `xml:"eastAsia,attr"`
	CS       string `xml:"cs,attr"`
}

type wRPr struct {
	RStyle    *wVal    `xml:"rStyle"`
	B         *wOnOff  `xml:"b"`
	I         *wOnOff  `xml:"i"`
	U         *wVal    `xml:"u"`
	Strike    *wOnOff  `xml:"strike"`
	DStrike   *wOnOff  `xml:"dstrike"`
	Caps      *wOnOff  `xml:"caps"`
	Color     *wVal    `xml:"color"`
	Highlight *wVal    `xml:"highlight"`
	Shd       *wShd    `xml:"shd"`
	Sz        *wVal    `xml:"sz"`
	RFonts    *wRFonts `xml:"rFonts"`
	VertAlign *wVal    `xml:"vertAlign"`
	Vanish    *wOnOff  `xml:"vanish"`
}

type wStylesXML struct {
	DocDefaults struct {
		RPrDefault struct {
			RPr *wRPr `xml:"rPr"`
		} `xml:"rPrDefault"`
		PPrDefault struct {
			PPr *wPPr `xml:"pPr"`
		} `xml:"pPrDefault"`
	} `xml:"docDefaults"`
	Styles []wStyleDef `xml:"style"`
}

type wStyleDef struct {
	Type    string `xml:"type,attr"`
	StyleID string `xml:"styleId,attr"`
	Default string `xml:"default,attr"`
	Name    *wVal  `xml:"name"`
	BasedOn *wVal  `xml:"basedOn"`
	PPr     *wPPr  `xml:"pPr"`
	RPr     *wRPr  `xml:"rPr"`
}

type wNumberingXML struct {
	AbstractNums []wAbstractNum `xml:"abstractNum"`
	Nums         []wNum         `xml:"num"`
}

type wAbstractNum struct {
	ID     string `xml:"abstractNumId,attr"`
	Levels []wLvl `xml:"lvl"`
}

type wLvl struct {
	ILvl    string `xml:"ilvl,attr"`
	Start   *wVal  `xml:"start"`
	NumFmt  *wVal  `xml:"numFmt"`
	LvlText *wVal  `xml:"lvlText"`
	Suff    *wVal  `xml:"suff"`
	PPr     *wPPr  `xml:"pPr"`
}

type wNum struct {
	ID         string         `xml:"numId,attr"`
	AbstractID *wVal          `xml:"abstractNumId"`
	Overrides  []wLvlOverride `xml:"lvlOverride"`
}

type wLvlOverride struct {
	ILvl          string `xml:"ilvl,attr"`
	StartOverride *wVal  `xml:"startOverride"`
	Lvl           *wLvl  `xml:"lvl"`
}

type wRelsXML struct {
	Rels []wRelDef `xml:"Relationship"`
}

type wRelDef struct {
	ID         string `xml:"Id,attr"`
	Type       string `xml:"Type,attr"`
	Target     string `xml:"Target,attr"`
	TargetMode string `xml:"TargetMode,attr"`
}

type wCoreXML struct {
	Title   string `xml:"title"`
	Creator string `xml:"creator"`
}

type wSectPr struct {
	PgSz *struct {
		W string `xml:"w,attr"`
		H string `xml:"h,attr"`
	} `xml:"pgSz"`
	PgMar *struct {
		Top    string `xml:"top,attr"`
		Right  string `xml:"right,attr"`
		Bottom string `xml:"bottom,attr"`
		Left   string `xml:"left,attr"`
	} `xml:"pgMar"`
}

type wTcPr struct {
	GridSpan *wVal `xml:"gridSpan"`
	VMerge   *wVal `xml:"vMerge"`
	Shd      *wShd `xml:"shd"`
	TcW      *struct {
		W    string `xml:"w,attr"`
		Type string `xml:"type,attr"`
	} `xml:"tcW"`
	VAlign *wVal `xml:"vAlign"`
}

type wTrPr struct {
	Header *wOnOff `xml:"tblHeader"`
	Del    *wOnOff `xml:"del"`
}

// Style resolution -----------------------------------------------------------

type runFmt struct {
	Bold         bool
	Italic       bool
	Underline    bool
	Strike       bool
	Caps         bool
	Superscript  bool
	Subscript    bool
	Color        string
	Background   string
	FontFamily   string
	FontEastAsia string
	FontSize     float64
}

type paraFmt struct {
	Align             string
	IndentLeft        int
	IndentRight       int
	FirstLine         int
	SpaceBefore       int
	SpaceAfter        int
	Line              int
	LineRule          string
	Background        string
	BorderBottom      bool
	BorderBottomColor string
	PageBreakBefore   bool
	NumID             string
	NumLevel          int
	OutlineLvl        int
	outlineSet        bool
	RunBase           runFmt
	Heading           int
}

type wordStyleBook struct {
	byID        map[string]*wStyleDef
	defaultPara *wStyleDef
	defaultsP   *wPPr
	defaultsR   *wRPr
}

func newWordStyleBook(x *wStylesXML) *wordStyleBook {
	b := &wordStyleBook{byID: make(map[string]*wStyleDef)}
	if x == nil {
		return b
	}
	b.defaultsP = x.DocDefaults.PPrDefault.PPr
	b.defaultsR = x.DocDefaults.RPrDefault.RPr
	for i := range x.Styles {
		st := &x.Styles[i]
		if st.StyleID == "" {
			continue
		}
		b.byID[st.StyleID] = st
		if strings.EqualFold(st.Type, "paragraph") && st.Default != "" {
			v := strings.ToLower(strings.TrimSpace(st.Default))
			if v == "1" || v == "true" || v == "on" {
				b.defaultPara = st
			}
		}
	}
	return b
}

func (b *wordStyleBook) chain(styleID string) []*wStyleDef {
	if b == nil || styleID == "" {
		return nil
	}
	var rev []*wStyleDef
	seen := make(map[string]bool)
	for id := styleID; id != "" && len(rev) < 24; {
		if seen[id] {
			break
		}
		seen[id] = true
		st := b.byID[id]
		if st == nil {
			break
		}
		rev = append(rev, st)
		if st.BasedOn == nil {
			break
		}
		id = strings.TrimSpace(st.BasedOn.Val)
	}
	out := make([]*wStyleDef, 0, len(rev))
	for i := len(rev) - 1; i >= 0; i-- {
		out = append(out, rev[i])
	}
	return out
}

func normalizeWordColor(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "auto") {
		return ""
	}
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return ""
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return ""
		}
	}
	return "#" + strings.ToUpper(s)
}

var wordHighlightColors = map[string]string{
	"yellow":      "#FFFF00",
	"green":       "#00FF00",
	"cyan":        "#00FFFF",
	"magenta":     "#FF00FF",
	"blue":        "#0000FF",
	"red":         "#FF0000",
	"darkblue":    "#000080",
	"darkcyan":    "#008080",
	"darkgreen":   "#008000",
	"darkmagenta": "#800080",
	"darkred":     "#800000",
	"darkyellow":  "#808000",
	"darkgray":    "#808080",
	"lightgray":   "#C0C0C0",
	"black":       "#000000",
	"white":       "#FFFFFF",
}

func normalizeWordHighlight(s string) string {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" || v == "none" {
		return ""
	}
	if c, ok := wordHighlightColors[v]; ok {
		return c
	}
	return normalizeWordColor(s)
}

func applyWordRPr(f *runFmt, r *wRPr) {
	if r == nil {
		return
	}
	if r.B != nil {
		f.Bold = r.B.on(true)
	}
	if r.I != nil {
		f.Italic = r.I.on(true)
	}
	if r.U != nil {
		v := strings.ToLower(strings.TrimSpace(r.U.Val))
		f.Underline = v == "" || (v != "none" && v != "0" && v != "false" && v != "nil")
	}
	if r.Strike != nil {
		f.Strike = r.Strike.on(true)
	} else if r.DStrike != nil {
		f.Strike = r.DStrike.on(true)
	}
	if r.Caps != nil {
		f.Caps = r.Caps.on(true)
	}
	if r.Shd != nil {
		if c := normalizeWordColor(r.Shd.Fill); c != "" {
			f.Background = c
		}
	}
	if r.Highlight != nil {
		if c := normalizeWordHighlight(r.Highlight.Val); c != "" {
			f.Background = c
		} else if strings.EqualFold(strings.TrimSpace(r.Highlight.Val), "none") {
			f.Background = ""
		}
	}
	if r.Color != nil {
		val := strings.TrimSpace(r.Color.Val)
		if strings.EqualFold(val, "auto") {
			f.Color = ""
		} else if c := normalizeWordColor(val); c != "" {
			f.Color = c
		}
	}
	if r.Sz != nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(r.Sz.Val), 64); err == nil && v > 0 {
			f.FontSize = v / 2
		}
	}
	if r.RFonts != nil {
		family := firstNonEmptyWord(r.RFonts.Ascii, r.RFonts.HAnsi, r.RFonts.EastAsia, r.RFonts.CS)
		if family != "" {
			f.FontFamily = family
		}
		if east := strings.TrimSpace(r.RFonts.EastAsia); east != "" {
			f.FontEastAsia = east
		}
	}
	if r.VertAlign != nil {
		switch strings.ToLower(strings.TrimSpace(r.VertAlign.Val)) {
		case "superscript":
			f.Superscript = true
			f.Subscript = false
		case "subscript":
			f.Subscript = true
			f.Superscript = false
		case "baseline", "":
			f.Superscript = false
			f.Subscript = false
		}
	}
}

func firstNonEmptyWord(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func parseWordTwips(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return int(math.Round(f)), true
}

func applyWordPPr(p *paraFmt, ppr *wPPr) {
	if ppr == nil {
		return
	}
	if ppr.Jc != nil {
		switch strings.ToLower(strings.TrimSpace(ppr.Jc.Val)) {
		case "center":
			p.Align = "center"
		case "right", "end":
			p.Align = "right"
		case "both", "distribute", "justify":
			p.Align = "justify"
		case "left", "start":
			p.Align = "left"
		}
	}
	if ppr.Ind != nil {
		left := firstNonEmptyWord(ppr.Ind.Left, ppr.Ind.Start)
		if v, ok := parseWordTwips(left); ok {
			p.IndentLeft = v
		}
		right := firstNonEmptyWord(ppr.Ind.Right, ppr.Ind.End)
		if v, ok := parseWordTwips(right); ok {
			p.IndentRight = v
		}
		if v, ok := parseWordTwips(ppr.Ind.Hanging); ok {
			p.FirstLine = -absInt(v)
		}
		if v, ok := parseWordTwips(ppr.Ind.FirstLine); ok {
			p.FirstLine = v
		}
	}
	if ppr.Spacing != nil {
		if v, ok := parseWordTwips(ppr.Spacing.Before); ok {
			p.SpaceBefore = v
		}
		if v, ok := parseWordTwips(ppr.Spacing.After); ok {
			p.SpaceAfter = v
		}
		if v, ok := parseWordTwips(ppr.Spacing.Line); ok {
			p.Line = v
		}
		if s := strings.ToLower(strings.TrimSpace(ppr.Spacing.LineRule)); s != "" {
			p.LineRule = s
		}
	}
	if ppr.OutlineLvl != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(ppr.OutlineLvl.Val)); err == nil {
			p.outlineSet = true
			if v >= 0 && v <= 8 {
				p.OutlineLvl = v
			} else {
				p.OutlineLvl = -1
			}
		}
	}
	if ppr.Shd != nil {
		if c := normalizeWordColor(ppr.Shd.Fill); c != "" {
			p.Background = c
		} else if strings.EqualFold(strings.TrimSpace(ppr.Shd.Val), "clear") && strings.TrimSpace(ppr.Shd.Fill) == "" {
			p.Background = ""
		}
	}
	if ppr.PBdr != nil && ppr.PBdr.Bottom != nil {
		v := strings.ToLower(strings.TrimSpace(ppr.PBdr.Bottom.Val))
		if v != "" && v != "nil" && v != "none" {
			p.BorderBottom = true
			p.BorderBottomColor = normalizeWordColor(ppr.PBdr.Bottom.Color)
		} else {
			p.BorderBottom = false
		}
	}
	if ppr.PageBreakBefore != nil {
		p.PageBreakBefore = ppr.PageBreakBefore.on(true)
	}
	if ppr.NumPr != nil {
		if ppr.NumPr.NumID != nil {
			id := strings.TrimSpace(ppr.NumPr.NumID.Val)
			if id == "0" {
				p.NumID = ""
			} else {
				p.NumID = id
			}
		}
		if ppr.NumPr.Ilvl != nil {
			if v, err := strconv.Atoi(strings.TrimSpace(ppr.NumPr.Ilvl.Val)); err == nil {
				if v < 0 {
					v = 0
				}
				if v > 8 {
					v = 8
				}
				p.NumLevel = v
			}
		}
	}
}

func styleHeadingLevel(st *wStyleDef) int {
	if st == nil {
		return 0
	}
	name := strings.ToLower(strings.TrimSpace(st.Name.Val))
	id := strings.ToLower(strings.TrimSpace(st.StyleID))
	if name == "title" || id == "title" {
		return 1
	}
	for _, candidate := range []string{name, id} {
		if candidate == "" {
			continue
		}
		trimmed := ""
		if strings.HasPrefix(candidate, "heading") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(candidate, "heading"))
		} else if strings.HasPrefix(candidate, "标题") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(candidate, "标题"))
		}
		if trimmed == "" {
			continue
		}
		if n, err := strconv.Atoi(trimmed); err == nil && n >= 1 && n <= 9 {
			return n
		}
	}
	return 0
}

func (b *wordStyleBook) resolveParagraph(pPr *wPPr) paraFmt {
	p := paraFmt{OutlineLvl: -1, RunBase: runFmt{FontSize: 11}}
	if b == nil {
		applyWordPPr(&p, pPr)
		return p
	}
	if b.defaultsR != nil {
		applyWordRPr(&p.RunBase, b.defaultsR)
	}
	if b.defaultsP != nil {
		applyWordPPr(&p, b.defaultsP)
	}
	styleID := ""
	if pPr != nil && pPr.PStyle != nil {
		styleID = strings.TrimSpace(pPr.PStyle.Val)
	}
	st := b.byID[styleID]
	if st == nil {
		st = b.defaultPara
	}
	heading := 0
	if st != nil {
		for _, layer := range b.chain(st.StyleID) {
			if layer.RPr != nil {
				applyWordRPr(&p.RunBase, layer.RPr)
			}
			if layer.PPr != nil {
				applyWordPPr(&p, layer.PPr)
			}
			if lv := styleHeadingLevel(layer); lv > 0 {
				heading = lv
			}
		}
		if lv := styleHeadingLevel(st); lv > 0 {
			heading = lv
		}
	}
	if pPr != nil {
		applyWordPPr(&p, pPr)
	}
	if p.outlineSet {
		if p.OutlineLvl >= 0 {
			p.Heading = p.OutlineLvl + 1
		} else {
			p.Heading = 0
		}
	} else {
		p.Heading = heading
	}
	return p
}

func (b *wordStyleBook) resolveRun(base runFmt, rPr *wRPr) runFmt {
	f := base
	if rPr == nil {
		return f
	}
	if rPr.RStyle != nil && strings.TrimSpace(rPr.RStyle.Val) != "" && b != nil {
		for _, layer := range b.chain(strings.TrimSpace(rPr.RStyle.Val)) {
			if layer.RPr != nil {
				applyWordRPr(&f, layer.RPr)
			}
		}
	}
	applyWordRPr(&f, rPr)
	return f
}

// Numbering resolution -------------------------------------------------------

type wordNumberingBook struct {
	byNum      map[string]*wNum
	byAbstract map[string]*wAbstractNum
	states     map[string]*wordListState
}

type wordListState struct {
	counts [9]int
	inited [9]bool
}

func newWordNumberingBook(x *wNumberingXML) *wordNumberingBook {
	nb := &wordNumberingBook{
		byNum:      make(map[string]*wNum),
		byAbstract: make(map[string]*wAbstractNum),
		states:     make(map[string]*wordListState),
	}
	if x == nil {
		return nb
	}
	for i := range x.AbstractNums {
		abs := &x.AbstractNums[i]
		if abs.ID != "" {
			nb.byAbstract[abs.ID] = abs
		}
	}
	for i := range x.Nums {
		num := &x.Nums[i]
		if num.ID != "" {
			nb.byNum[num.ID] = num
		}
	}
	return nb
}

func parseWordLvlAttr(s string) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 0 {
		return 0
	}
	if v > 8 {
		return 8
	}
	return v
}

func (nb *wordNumberingBook) level(numID string, ilvl int) *wLvl {
	if nb == nil {
		return nil
	}
	num := nb.byNum[numID]
	if num == nil {
		return nil
	}
	for i := range num.Overrides {
		ov := &num.Overrides[i]
		if ov.Lvl != nil && parseWordLvlAttr(ov.ILvl) == ilvl {
			return ov.Lvl
		}
	}
	if num.AbstractID == nil {
		return nil
	}
	abs := nb.byAbstract[strings.TrimSpace(num.AbstractID.Val)]
	if abs == nil {
		return nil
	}
	for i := range abs.Levels {
		lv := &abs.Levels[i]
		if parseWordLvlAttr(lv.ILvl) == ilvl {
			return lv
		}
	}
	return nil
}

func (nb *wordNumberingBook) levelStart(numID string, ilvl int) int {
	if nb == nil {
		return 1
	}
	if num := nb.byNum[numID]; num != nil {
		for _, ov := range num.Overrides {
			if parseWordLvlAttr(ov.ILvl) == ilvl && ov.StartOverride != nil {
				if v, err := strconv.Atoi(strings.TrimSpace(ov.StartOverride.Val)); err == nil && v >= 0 {
					return v
				}
			}
		}
	}
	if lv := nb.level(numID, ilvl); lv != nil && lv.Start != nil {
		if v, err := strconv.Atoi(strings.TrimSpace(lv.Start.Val)); err == nil && v >= 0 {
			return v
		}
	}
	return 1
}

func (nb *wordNumberingBook) levelFormat(numID string, ilvl int) string {
	if lv := nb.level(numID, ilvl); lv != nil && lv.NumFmt != nil {
		return strings.ToLower(strings.TrimSpace(lv.NumFmt.Val))
	}
	return "decimal"
}

func formatWordListNumber(n int, format string) string {
	switch format {
	case "lowerletter":
		return wordAlphaNum(n, false)
	case "upperletter":
		return wordAlphaNum(n, true)
	case "lowerroman":
		return strings.ToLower(wordRomanNum(n))
	case "upperroman":
		return wordRomanNum(n)
	case "decimalzero":
		if n < 10 {
			return fmt.Sprintf("%02d", n)
		}
		return strconv.Itoa(n)
	case "chinesecounting", "chinesecountingthousand", "chineselegalsimplified":
		return wordChineseNum(n)
	case "none":
		return ""
	default:
		return strconv.Itoa(n)
	}
}

func wordAlphaNum(n int, upper bool) string {
	if n <= 0 {
		n = 1
	}
	base := byte('a')
	if upper {
		base = 'A'
	}
	var out []byte
	for n > 0 {
		n--
		out = append([]byte{base + byte(n%26)}, out...)
		n /= 26
	}
	return string(out)
}

func wordRomanNum(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

func wordChineseNum(n int) string {
	if n <= 0 || n >= 10000 {
		return strconv.Itoa(n)
	}
	digits := []string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	if n < 10 {
		return digits[n]
	}
	if n < 20 {
		if n == 10 {
			return "十"
		}
		return "十" + digits[n-10]
	}
	if n < 100 {
		tens, ones := n/10, n%10
		s := digits[tens] + "十"
		if ones > 0 {
			s += digits[ones]
		}
		return s
	}
	thousands := n / 1000
	hundreds := (n / 100) % 10
	tens := (n / 10) % 10
	ones := n % 10
	var sb strings.Builder
	if thousands > 0 {
		sb.WriteString(digits[thousands] + "千")
	}
	if hundreds > 0 {
		sb.WriteString(digits[hundreds] + "百")
	} else if thousands > 0 && (tens > 0 || ones > 0) {
		sb.WriteString("零")
	}
	if tens > 0 {
		sb.WriteString(digits[tens] + "十")
	} else if hundreds > 0 && ones > 0 {
		sb.WriteString("零")
	}
	if ones > 0 {
		sb.WriteString(digits[ones])
	}
	return sb.String()
}

func (nb *wordNumberingBook) marker(numID string, ilvl int) (marker string, ordered bool) {
	if nb == nil {
		return "", false
	}
	lv := nb.level(numID, ilvl)
	if lv == nil {
		return "", false
	}
	format := "decimal"
	if lv.NumFmt != nil {
		format = strings.ToLower(strings.TrimSpace(lv.NumFmt.Val))
	}
	if format == "none" {
		return "", false
	}
	st := nb.states[numID]
	if st == nil {
		st = &wordListState{}
		nb.states[numID] = st
	}
	if !st.inited[ilvl] {
		st.counts[ilvl] = nb.levelStart(numID, ilvl)
		st.inited[ilvl] = true
	} else {
		st.counts[ilvl]++
	}
	for i := ilvl + 1; i < 9; i++ {
		st.inited[i] = false
		st.counts[i] = 0
	}
	if format == "bullet" {
		bullets := []string{"•", "◦", "▪"}
		return bullets[ilvl%len(bullets)], false
	}
	template := "%1."
	if lv.LvlText != nil && strings.TrimSpace(lv.LvlText.Val) != "" {
		template = lv.LvlText.Val
	}
	var sb strings.Builder
	for i := 0; i < len(template); i++ {
		if template[i] == '%' && i+1 < len(template) && template[i+1] >= '1' && template[i+1] <= '9' {
			idx := int(template[i+1] - '1')
			if idx > 8 {
				idx = 8
			}
			val := nb.levelStart(numID, idx)
			if idx == ilvl {
				val = st.counts[ilvl]
			} else if st.inited[idx] {
				val = st.counts[idx]
			}
			sb.WriteString(formatWordListNumber(val, nb.levelFormat(numID, idx)))
			i++
		} else {
			sb.WriteByte(template[i])
		}
	}
	return sb.String(), true
}

// Document parser ------------------------------------------------------------

type wordRel struct {
	Target   string
	Type     string
	External bool
}

type wordParser struct {
	styles     *wordStyleBook
	numbering  *wordNumberingBook
	rels       map[string]wordRel
	images     map[string]wordImageAsset
	truncated  bool
	emitted    int
	totalRuns  int
	paragraphs int
	charCount  int
	page       WordPageSetup
	outline    []WordOutlineItem
	bookmarks  map[string]int
	topBlocks  []WordBlock
}

func defaultWordPageSetup() WordPageSetup {
	return WordPageSetup{
		Width:        defaultWordPageWidth,
		Height:       defaultWordPageHeight,
		MarginTop:    defaultWordMargin,
		MarginRight:  defaultWordMargin,
		MarginBottom: defaultWordMargin,
		MarginLeft:   defaultWordMargin,
	}
}

func parseWordFile(localPath string) (*parsedWordDocument, error) {
	st, err := os.Stat(localPath)
	if err != nil {
		return nil, newWordError("invalid", "Word document is not accessible")
	}
	if st.Size() > maxWordFileBytes {
		return nil, newWordError("too_large", "Word document is too large to preview")
	}
	if magic, err := readFileHead(localPath, 8); err == nil && isOLECompoundMagic(magic) {
		return nil, newWordError("encrypted", "This Word document is encrypted or uses an unsupported legacy format")
	}
	zr, err := zip.OpenReader(localPath)
	if err != nil {
		return nil, newWordError("corrupt", "This Word document is damaged or not a valid DOCX file")
	}
	defer zr.Close()

	entries := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, exists := entries[f.Name]; !exists {
			entries[f.Name] = f
		}
	}
	if _, ok := entries["EncryptionInfo"]; ok {
		return nil, newWordError("encrypted", "This Word document is encrypted")
	}
	docEntry := entries["word/document.xml"]
	if docEntry == nil {
		return nil, newWordError("corrupt", "This Word document is missing its main document part")
	}
	docXML, err := readWordZipEntry(docEntry, maxWordDocumentXMLBytes)
	if err != nil {
		if errors.Is(err, errWordZipEntryTooLarge) {
			return nil, newWordError("too_large", "Word document content is too large to preview")
		}
		return nil, newWordError("corrupt", "This Word document is damaged")
	}

	var stylesXML *wStylesXML
	if f := entries["word/styles.xml"]; f != nil {
		if data, err := readWordZipEntry(f, maxWordStylesXMLBytes); err == nil {
			var x wStylesXML
			if xml.Unmarshal(data, &x) == nil {
				stylesXML = &x
			}
		}
	}
	var numberingXML *wNumberingXML
	if f := entries["word/numbering.xml"]; f != nil {
		if data, err := readWordZipEntry(f, maxWordNumberingBytes); err == nil {
			var x wNumberingXML
			if xml.Unmarshal(data, &x) == nil {
				numberingXML = &x
			}
		}
	}
	rels := make(map[string]wordRel)
	if f := entries["word/_rels/document.xml.rels"]; f != nil {
		if data, err := readWordZipEntry(f, maxWordRelsXMLBytes); err == nil {
			var x wRelsXML
			if xml.Unmarshal(data, &x) == nil {
				for _, rd := range x.Rels {
					if rd.ID == "" {
						continue
					}
					rels[rd.ID] = wordRel{
						Target:   rd.Target,
						Type:     rd.Type,
						External: strings.EqualFold(rd.TargetMode, "External"),
					}
				}
			}
		}
	}
	var core wCoreXML
	if f := entries["docProps/core.xml"]; f != nil {
		if data, err := readWordZipEntry(f, maxWordCoreXMLBytes); err == nil {
			_ = xml.Unmarshal(data, &core)
		}
	}

	images := make(map[string]wordImageAsset)
	for id, rel := range rels {
		if rel.External || !strings.HasSuffix(strings.ToLower(rel.Type), "/image") {
			continue
		}
		zipPath, ok := resolveWordMediaTarget(rel.Target)
		if !ok {
			continue
		}
		zf := entries[zipPath]
		if zf == nil {
			continue
		}
		images[id] = wordImageAsset{
			RelationID: id,
			ZipPath:    zipPath,
			Mime:       wordImageMime(zipPath),
			Size:       int64(zf.UncompressedSize64),
		}
	}

	p := &wordParser{
		styles:    newWordStyleBook(stylesXML),
		numbering: newWordNumberingBook(numberingXML),
		rels:      rels,
		images:    images,
		page:      defaultWordPageSetup(),
		bookmarks: make(map[string]int),
	}
	if err := p.parseDocumentXML(bytes.NewReader(docXML)); err != nil {
		return nil, err
	}
	p.finalize()
	format := strings.ToUpper(strings.TrimPrefix(filepath.Ext(localPath), "."))
	if format == "" {
		format = "DOCX"
	}
	meta := WordMetaResponse{
		Title:          strings.TrimSpace(core.Title),
		Author:         strings.TrimSpace(core.Creator),
		Format:         format,
		BlockCount:     len(p.topBlocks),
		ParagraphCount: p.paragraphs,
		CharCount:      p.charCount,
		Outline:        p.outline,
		Bookmarks:      p.bookmarks,
		Page:           p.page,
		Truncated:      p.truncated,
	}
	if meta.Bookmarks == nil {
		meta.Bookmarks = map[string]int{}
	}
	if len(meta.Bookmarks) == 0 {
		meta.Bookmarks = nil
	}
	return &parsedWordDocument{
		meta:   meta,
		blocks: p.topBlocks,
		images: p.images,
	}, nil
}

var errWordZipEntryTooLarge = errors.New("word zip entry too large")

func readWordZipEntry(f *zip.File, limit int64) ([]byte, error) {
	if f == nil {
		return nil, errWordZipEntryTooLarge
	}
	if f.UncompressedSize64 > uint64(limit) {
		return nil, errWordZipEntryTooLarge
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errWordZipEntryTooLarge
	}
	return data, nil
}

func readFileHead(p string, n int) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	k, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:k], nil
}

func isOLECompoundMagic(b []byte) bool {
	return len(b) >= 8 && b[0] == 0xD0 && b[1] == 0xCF && b[2] == 0x11 && b[3] == 0xE0 &&
		b[4] == 0xA1 && b[5] == 0xB1 && b[6] == 0x1A && b[7] == 0xE1
}

func resolveWordMediaTarget(target string) (string, bool) {
	t := strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")
	if t == "" || strings.Contains(t, "\x00") {
		return "", false
	}
	if strings.HasPrefix(t, "/") {
		t = strings.TrimPrefix(t, "/")
	} else {
		t = path.Join("word", t)
	}
	t = path.Clean(t)
	if strings.Contains(t, "..") || !strings.HasPrefix(t, "word/media/") {
		return "", false
	}
	return t, true
}

func wordImageMime(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".bmp":
		return "image/bmp"
	case ".webp":
		return "image/webp"
	default:
		return ""
	}
}

func (p *wordParser) parseDocumentXML(r io.Reader) error {
	dec := xml.NewDecoder(r)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return newWordError("corrupt", "This Word document has invalid XML")
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "body" {
			blocks, err := p.parseBlocksUntil(dec, "body", 0, false, nil)
			if err != nil {
				return newWordError("corrupt", "This Word document has invalid XML")
			}
			p.topBlocks = blocks
			return nil
		}
	}
	return newWordError("corrupt", "This Word document is missing its document body")
}

func attrWord(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, local) {
			return a.Value
		}
	}
	return ""
}

func skipWordElement(dec *xml.Decoder, local string) error {
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return nil
}

func readWordTextElement(dec *xml.Decoder) (string, error) {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			sb.Write([]byte(t))
		}
	}
	return sb.String(), nil
}

func collectWordMathText(dec *xml.Decoder) string {
	var sb strings.Builder
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			sb.Write([]byte(t))
		}
	}
	return strings.TrimSpace(sb.String())
}

func (p *wordParser) acceptBlock() bool {
	if p.emitted >= maxWordBlocks {
		p.truncated = true
		return false
	}
	p.emitted++
	return true
}

func (p *wordParser) parseBlocksUntil(dec *xml.Decoder, stopLocal string, depth int, inTable bool, cellProps **wTcPr) ([]WordBlock, error) {
	var blocks []WordBlock
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return blocks, nil
			}
			return blocks, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if p.truncated {
				return blocks, nil
			}
			switch t.Name.Local {
			case "p":
				bs, err := p.parseParagraph(dec, depth, inTable)
				if err != nil {
					return blocks, err
				}
				blocks = append(blocks, bs...)
				if p.truncated {
					return blocks, nil
				}
			case "tbl":
				if depth >= maxWordTableDepth {
					if err := skipWordElement(dec, "tbl"); err != nil {
						return blocks, err
					}
					continue
				}
				if !p.acceptBlock() {
					return blocks, nil
				}
				tbl, err := p.parseTable(dec, depth)
				if err != nil {
					return blocks, err
				}
				if tbl != nil {
					blocks = append(blocks, WordBlock{Type: "table", Table: tbl})
				}
				if p.truncated {
					return blocks, nil
				}
			case "sectPr":
				if !inTable {
					var sp wSectPr
					if err := dec.DecodeElement(&sp, &t); err == nil {
						p.applySectPr(&sp)
					}
				} else if err := skipWordElement(dec, "sectPr"); err != nil {
					return blocks, err
				}
			case "tcPr":
				if cellProps != nil && *cellProps == nil {
					var cp wTcPr
					if err := dec.DecodeElement(&cp, &t); err == nil {
						*cellProps = &cp
					}
				} else if err := skipWordElement(dec, "tcPr"); err != nil {
					return blocks, err
				}
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent", "AlternateContent", "Choice":
				// transparent containers
			case "del", "moveFrom", "Fallback":
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return blocks, err
				}
			default:
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return blocks, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == stopLocal {
				return blocks, nil
			}
		}
	}
}

func (p *wordParser) applySectPr(sp *wSectPr) {
	if sp == nil {
		return
	}
	if sp.PgSz != nil {
		if v, ok := parseWordTwips(sp.PgSz.W); ok && v > 0 {
			px := twipsToPx(v)
			if px >= 200 && px <= 4000 {
				p.page.Width = px
			}
		}
		if v, ok := parseWordTwips(sp.PgSz.H); ok && v > 0 {
			px := twipsToPx(v)
			if px >= 200 && px <= 5000 {
				p.page.Height = px
			}
		}
	}
	if sp.PgMar != nil {
		setMargin := func(raw string, dst *int, max int) {
			if v, ok := parseWordTwips(raw); ok && v >= 0 {
				px := twipsToPx(v)
				if px > max {
					px = max
				}
				*dst = px
			}
		}
		setMargin(sp.PgMar.Top, &p.page.MarginTop, p.page.Height/2)
		setMargin(sp.PgMar.Right, &p.page.MarginRight, p.page.Width/2)
		setMargin(sp.PgMar.Bottom, &p.page.MarginBottom, p.page.Height/2)
		setMargin(sp.PgMar.Left, &p.page.MarginLeft, p.page.Width/2)
	}
}

func twipsToPx(tw int) int {
	return int(math.Round(float64(tw) / 15.0))
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func roundWordFloat(v float64) float64 {
	return math.Round(v*100) / 100
}

func (p *wordParser) parseParagraph(dec *xml.Decoder, depth int, inTable bool) ([]WordBlock, error) {
	pf := p.styles.resolveParagraph(nil)
	var blocks []WordBlock
	var runs []WordRun
	var bookmarks []string
	var link, linkKind string
	type linkFrame struct {
		local string
		link  string
		kind  string
	}
	var linkStack []linkFrame
	splitByBreak := false
	pageBreakBeforeDone := false
	listMarkerDone := false

	flush := func(force bool) {
		if p.truncated {
			return
		}
		if len(runs) == 0 && !force && len(bookmarks) == 0 {
			return
		}
		if pf.PageBreakBefore && !pageBreakBeforeDone && !inTable {
			if !p.acceptBlock() {
				return
			}
			blocks = append(blocks, WordBlock{Type: "pageBreak"})
			pageBreakBeforeDone = true
		}
		if !p.acceptBlock() {
			return
		}
		usePF := pf
		if listMarkerDone {
			usePF.NumID = ""
		}
		blk := p.buildParagraphBlock(usePF, runs, bookmarks)
		if pf.NumID != "" {
			listMarkerDone = true
		}
		blocks = append(blocks, blk)
		runs = nil
		bookmarks = nil
	}

	addBreak := func(count int) {
		if inTable {
			return
		}
		for i := 0; i < count; i++ {
			if !p.acceptBlock() {
				return
			}
			blocks = append(blocks, WordBlock{Type: "pageBreak"})
			splitByBreak = true
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			return blocks, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if p.truncated {
				return blocks, nil
			}
			switch t.Name.Local {
			case "pPr":
				var raw wPPr
				if err := dec.DecodeElement(&raw, &t); err != nil {
					return blocks, err
				}
				pf = p.styles.resolveParagraph(&raw)
			case "r":
				rr, breaks, err := p.parseRunElement(dec, pf, link, linkKind)
				if err != nil {
					return blocks, err
				}
				for _, r := range rr {
					p.appendRun(&runs, r)
				}
				if breaks > 0 {
					if len(runs) > 0 || len(bookmarks) > 0 {
						flush(false)
					}
					addBreak(breaks)
					if len(runs) == 0 && pf.NumID != "" {
						listMarkerDone = true
					}
				}
			case "hyperlink":
				id := attrWord(t.Attr, "id")
				anchor := attrWord(t.Attr, "anchor")
				l, k := p.resolveHyperlink(id, anchor)
				linkStack = append(linkStack, linkFrame{local: "hyperlink", link: link, kind: linkKind})
				link, linkKind = l, k
			case "fldSimple":
				instr := attrWord(t.Attr, "instr")
				l, k := hyperlinkFromField(instr)
				linkStack = append(linkStack, linkFrame{local: "fldSimple", link: link, kind: linkKind})
				if l != "" {
					link, linkKind = l, k
				}
			case "bookmarkStart":
				if name := strings.TrimSpace(attrWord(t.Attr, "name")); name != "" {
					bookmarks = append(bookmarks, name)
				}
			case "drawing":
				img, ok, err := p.parseDrawing(dec)
				if err != nil {
					return blocks, err
				}
				if ok {
					p.appendImageRun(&runs, img, pf, link, linkKind)
				}
			case "pict":
				img, ok, err := p.parsePict(dec)
				if err != nil {
					return blocks, err
				}
				if ok {
					p.appendImageRun(&runs, img, pf, link, linkKind)
				}
			case "oMath", "oMathPara":
				txt := collectWordMathText(dec)
				if txt != "" {
					p.appendRun(&runs, makeWordTextRun(pf.RunBase, txt, link, linkKind))
				}
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent", "AlternateContent", "Choice":
				// transparent wrappers
			case "del", "moveFrom", "Fallback", "object":
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return blocks, err
				}
			default:
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return blocks, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "p" {
				if len(runs) > 0 || len(bookmarks) > 0 || !splitByBreak {
					flush(true)
				}
				return blocks, nil
			}
			if n := len(linkStack); n > 0 && linkStack[n-1].local == t.Name.Local {
				link, linkKind = linkStack[n-1].link, linkStack[n-1].kind
				linkStack = linkStack[:n-1]
			}
		}
	}
}

func (p *wordParser) appendRun(runs *[]WordRun, r WordRun) {
	if p.truncated {
		return
	}
	if r.Text == "" && r.Image == nil {
		return
	}
	if p.totalRuns >= maxWordRuns || len(*runs) >= maxWordRunsPerParagraph {
		p.truncated = true
		return
	}
	p.totalRuns++
	if r.Image == nil && len(*runs) > 0 {
		last := &(*runs)[len(*runs)-1]
		if last.Image == nil && sameWordRunStyle(*last, r) {
			last.Text += r.Text
			return
		}
	}
	*runs = append(*runs, r)
}

func sameWordRunStyle(a, b WordRun) bool {
	a.Text = ""
	b.Text = ""
	a.Image = nil
	b.Image = nil
	return a == b
}

func (p *wordParser) appendImageRun(runs *[]WordRun, img WordImage, pf paraFmt, link, linkKind string) {
	if p.totalRuns >= maxWordRuns || len(*runs) >= maxWordRunsPerParagraph {
		p.truncated = true
		return
	}
	p.totalRuns++
	*runs = append(*runs, WordRun{Image: &img, Link: link, LinkKind: linkKind})
}

func makeWordTextRun(rf runFmt, text, link, linkKind string) WordRun {
	return WordRun{
		Text:         text,
		Bold:         rf.Bold,
		Italic:       rf.Italic,
		Underline:    rf.Underline,
		Strike:       rf.Strike,
		Superscript:  rf.Superscript,
		Subscript:    rf.Subscript,
		Caps:         rf.Caps,
		Color:        rf.Color,
		Background:   rf.Background,
		FontSize:     rf.FontSize,
		FontFamily:   rf.FontFamily,
		FontEastAsia: rf.FontEastAsia,
		Link:         link,
		LinkKind:     linkKind,
	}
}

func (p *wordParser) parseRunElement(dec *xml.Decoder, pf paraFmt, link, linkKind string) ([]WordRun, int, error) {
	rf := pf.RunBase
	var runs []WordRun
	breaks := 0
	addText := func(text string) {
		if text == "" {
			return
		}
		p.appendRun(&runs, makeWordTextRun(rf, text, link, linkKind))
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return runs, breaks, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if p.truncated {
				return runs, breaks, nil
			}
			switch t.Name.Local {
			case "rPr":
				var rp wRPr
				if err := dec.DecodeElement(&rp, &t); err != nil {
					return runs, breaks, err
				}
				rf = p.styles.resolveRun(pf.RunBase, &rp)
			case "t":
				txt, err := readWordTextElement(dec)
				if err != nil {
					return runs, breaks, err
				}
				addText(txt)
			case "tab":
				addText("\t")
				if err := skipWordElement(dec, "tab"); err != nil {
					return runs, breaks, err
				}
			case "br":
				typ := strings.ToLower(strings.TrimSpace(attrWord(t.Attr, "type")))
				if typ == "page" {
					breaks++
				} else if typ == "column" {
					addText("\t")
				} else {
					addText("\n")
				}
				if err := skipWordElement(dec, "br"); err != nil {
					return runs, breaks, err
				}
			case "cr":
				addText("\n")
				if err := skipWordElement(dec, "cr"); err != nil {
					return runs, breaks, err
				}
			case "noBreakHyphen":
				addText("\u2011")
				if err := skipWordElement(dec, "noBreakHyphen"); err != nil {
					return runs, breaks, err
				}
			case "softHyphen":
				addText("\u00AD")
				if err := skipWordElement(dec, "softHyphen"); err != nil {
					return runs, breaks, err
				}
			case "drawing":
				img, ok, err := p.parseDrawing(dec)
				if err != nil {
					return runs, breaks, err
				}
				if ok {
					p.appendImageRun(&runs, img, pf, link, linkKind)
				}
			case "pict":
				img, ok, err := p.parsePict(dec)
				if err != nil {
					return runs, breaks, err
				}
				if ok {
					p.appendImageRun(&runs, img, pf, link, linkKind)
				}
			case "instrText", "delInstrText", "delText", "lastRenderedPageBreak", "fldChar", "commentReference", "footnoteReference", "endnoteReference", "sym", "ruby":
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return runs, breaks, err
				}
			case "AlternateContent", "Choice":
				// transparent
			case "Fallback":
				if err := skipWordElement(dec, "Fallback"); err != nil {
					return runs, breaks, err
				}
			default:
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return runs, breaks, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "r" {
				return runs, breaks, nil
			}
		}
	}
}

func (p *wordParser) parseDrawing(dec *xml.Decoder) (WordImage, bool, error) {
	var img WordImage
	imgID := ""
	svgID := ""
	cx, cy := int64(0), int64(0)
	alt := ""
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return img, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "extent":
				if v, err := strconv.ParseInt(attrWord(t.Attr, "cx"), 10, 64); err == nil {
					cx = v
				}
				if v, err := strconv.ParseInt(attrWord(t.Attr, "cy"), 10, 64); err == nil {
					cy = v
				}
			case "docPr":
				if v := strings.TrimSpace(attrWord(t.Attr, "descr")); v != "" {
					alt = v
				} else if v := strings.TrimSpace(attrWord(t.Attr, "title")); v != "" {
					alt = v
				} else if v := strings.TrimSpace(attrWord(t.Attr, "name")); v != "" {
					alt = v
				}
			case "blip":
				if id := strings.TrimSpace(attrWord(t.Attr, "embed")); id != "" && imgID == "" {
					imgID = id
				}
			case "svgBlip":
				if id := strings.TrimSpace(attrWord(t.Attr, "embed")); id != "" && svgID == "" {
					svgID = id
				}
			case "imagedata":
				if id := strings.TrimSpace(attrWord(t.Attr, "id")); id != "" && imgID == "" {
					imgID = id
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if imgID == "" {
		imgID = svgID
	}
	if imgID == "" {
		return img, false, nil
	}
	if _, ok := p.rels[imgID]; !ok {
		return img, false, nil
	}
	img.RelationID = imgID
	img.Alt = alt
	if cx > 0 {
		img.Width = int(math.Round(float64(cx) / 9525.0))
	}
	if cy > 0 {
		img.Height = int(math.Round(float64(cy) / 9525.0))
	}
	return img, true, nil
}

func (p *wordParser) parsePict(dec *xml.Decoder) (WordImage, bool, error) {
	var img WordImage
	imgID := ""
	alt := ""
	widthPx, heightPx := 0, 0
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return img, false, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch t.Name.Local {
			case "imagedata":
				if id := strings.TrimSpace(attrWord(t.Attr, "id")); id != "" && imgID == "" {
					imgID = id
				}
				if v := strings.TrimSpace(attrWord(t.Attr, "title")); v != "" {
					alt = v
				}
			case "shape":
				if v := strings.TrimSpace(attrWord(t.Attr, "alt")); v != "" && alt == "" {
					alt = v
				}
				if style := attrWord(t.Attr, "style"); style != "" {
					w, h := parseVMLStyleSize(style)
					if w > 0 {
						widthPx = w
					}
					if h > 0 {
						heightPx = h
					}
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if imgID == "" {
		return img, false, nil
	}
	if _, ok := p.rels[imgID]; !ok {
		return img, false, nil
	}
	img.RelationID = imgID
	img.Alt = alt
	img.Width = widthPx
	img.Height = heightPx
	return img, true, nil
}

func parseVMLStyleSize(style string) (int, int) {
	w, h := 0, 0
	for _, part := range strings.Split(style, ";") {
		kv := strings.SplitN(part, ":", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(kv[0]))
		val := strings.ToLower(strings.TrimSpace(kv[1]))
		px := 0
		switch {
		case strings.HasSuffix(val, "pt"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(val, "pt"), 64); err == nil {
				px = int(math.Round(f * 96 / 72))
			}
		case strings.HasSuffix(val, "in"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(val, "in"), 64); err == nil {
				px = int(math.Round(f * 96))
			}
		case strings.HasSuffix(val, "px"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(val, "px"), 64); err == nil {
				px = int(math.Round(f))
			}
		case strings.HasSuffix(val, "cm"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(val, "cm"), 64); err == nil {
				px = int(math.Round(f * 96 / 2.54))
			}
		}
		if key == "width" && px > 0 {
			w = px
		}
		if key == "height" && px > 0 {
			h = px
		}
	}
	return w, h
}

func (p *wordParser) resolveHyperlink(id, anchor string) (string, string) {
	if a := strings.TrimSpace(anchor); a != "" {
		return "#" + a, "anchor"
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return "", ""
	}
	rel, ok := p.rels[id]
	if !ok {
		return "", ""
	}
	target := strings.TrimSpace(rel.Target)
	if isSafeExternalWordURL(target) {
		return target, "external"
	}
	return "", ""
}

func hyperlinkFromField(instr string) (string, string) {
	s := strings.TrimSpace(instr)
	upper := strings.ToUpper(s)
	if !strings.HasPrefix(upper, "HYPERLINK") {
		return "", ""
	}
	rest := strings.TrimSpace(s[len("HYPERLINK"):])
	if rest == "" {
		return "", ""
	}
	var target string
	if rest[0] == '"' {
		if end := strings.Index(rest[1:], "\""); end >= 0 {
			target = rest[1 : 1+end]
		}
	} else {
		if idx := strings.IndexAny(rest, " \t"); idx >= 0 {
			target = rest[:idx]
		} else {
			target = rest
		}
	}
	target = strings.TrimSpace(target)
	if isSafeExternalWordURL(target) {
		return target, "external"
	}
	return "", ""
}

func isSafeExternalWordURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return u.Opaque != "" || u.Path != ""
	}
	return false
}

func (p *wordParser) buildParagraphBlock(pf paraFmt, runs []WordRun, bookmarks []string) WordBlock {
	wp := &WordParagraph{
		Heading:           pf.Heading,
		Align:             pf.Align,
		MarginLeft:        twipsToPx(pf.IndentLeft),
		MarginRight:       twipsToPx(pf.IndentRight),
		TextIndent:        twipsToPx(pf.FirstLine),
		MarginTop:         twipsToPx(pf.SpaceBefore),
		MarginBottom:      twipsToPx(pf.SpaceAfter),
		Background:        pf.Background,
		BorderBottom:      pf.BorderBottom,
		BorderBottomColor: pf.BorderBottomColor,
		Bookmarks:         bookmarks,
	}
	if strings.EqualFold(pf.LineRule, "auto") {
		if pf.Line > 0 {
			wp.LineHeight = roundWordFloat(float64(pf.Line) / 240.0)
		}
	} else if pf.Line > 0 {
		wp.LineHeightPx = twipsToPx(pf.Line)
	}
	if pf.NumID != "" && p.numbering != nil {
		lv := p.numbering.level(pf.NumID, pf.NumLevel)
		if lv != nil {
			marker, ordered := p.numbering.marker(pf.NumID, pf.NumLevel)
			if marker != "" || ordered {
				wp.List = &WordListInfo{Level: pf.NumLevel, Marker: marker, Ordered: ordered}
			}
			if lv.PPr != nil && wp.MarginLeft == 0 && wp.TextIndent == 0 {
				tmp := pf
				applyWordPPr(&tmp, lv.PPr)
				wp.MarginLeft = twipsToPx(tmp.IndentLeft)
				wp.TextIndent = twipsToPx(tmp.FirstLine)
			}
		}
	}
	if runs == nil {
		runs = []WordRun{}
	}
	wp.Runs = runs
	p.paragraphs++
	for _, r := range runs {
		for _, ru := range r.Text {
			if ru != ' ' && ru != '\t' && ru != '\n' && ru != '\r' && ru != '\u00A0' {
				p.charCount++
			}
		}
	}
	return WordBlock{Type: "paragraph", Paragraph: wp}
}

// Table parsing --------------------------------------------------------------

type rawWordCell struct {
	cell     WordTableCell
	gridSpan int
	vMerge   string
}

type rawWordRow struct {
	header  bool
	deleted bool
	cells   []rawWordCell
}

func (p *wordParser) parseTable(dec *xml.Decoder, depth int) (*WordTable, error) {
	tbl := &WordTable{}
	var rawRows []rawWordRow
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return tbl, nil
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if p.truncated {
				return tbl, nil
			}
			switch t.Name.Local {
			case "tblGrid":
				var grid struct {
					Cols []struct {
						W string `xml:"w,attr"`
					} `xml:"gridCol"`
				}
				if err := dec.DecodeElement(&grid, &t); err == nil {
					for _, c := range grid.Cols {
						if v, ok := parseWordTwips(c.W); ok && v > 0 {
							tbl.ColWidths = append(tbl.ColWidths, twipsToPx(v))
						}
					}
				}
			case "tr":
				row, err := p.parseTableRow(dec, depth)
				if err != nil {
					return nil, err
				}
				if !row.deleted {
					rawRows = append(rawRows, row)
				}
			case "tblPr":
				if err := skipWordElement(dec, "tblPr"); err != nil {
					return nil, err
				}
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent", "AlternateContent", "Choice":
				// transparent wrappers
			case "del", "moveFrom", "Fallback":
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return nil, err
				}
			default:
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tbl" {
				tbl.Rows = resolveWordTableRows(rawRows)
				return tbl, nil
			}
		}
	}
}

func (p *wordParser) parseTableRow(dec *xml.Decoder, depth int) (rawWordRow, error) {
	row := rawWordRow{}
	for {
		tok, err := dec.Token()
		if err != nil {
			return row, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if p.truncated {
				return row, nil
			}
			switch t.Name.Local {
			case "trPr":
				var trp wTrPr
				if err := dec.DecodeElement(&trp, &t); err == nil {
					if trp.Header != nil && trp.Header.on(true) {
						row.header = true
					}
					if trp.Del != nil && trp.Del.on(true) {
						row.deleted = true
					}
				}
			case "tc":
				cell, err := p.parseTableCell(dec, depth)
				if err != nil {
					return row, err
				}
				row.cells = append(row.cells, cell)
			case "ins", "moveTo", "smartTag", "customXml", "sdt", "sdtContent", "AlternateContent", "Choice":
				// transparent
			case "del", "moveFrom", "Fallback":
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return row, err
				}
			default:
				if err := skipWordElement(dec, t.Name.Local); err != nil {
					return row, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "tr" {
				return row, nil
			}
		}
	}
}

func (p *wordParser) parseTableCell(dec *xml.Decoder, depth int) (rawWordCell, error) {
	var tcPr *wTcPr
	blocks, err := p.parseBlocksUntil(dec, "tc", depth+1, true, &tcPr)
	if err != nil {
		return rawWordCell{}, err
	}
	blocks = cleanNestedWordBlocks(blocks)
	cell := rawWordCell{gridSpan: 1}
	cell.cell.Blocks = blocks
	if tcPr != nil {
		if tcPr.GridSpan != nil {
			if v, err := strconv.Atoi(strings.TrimSpace(tcPr.GridSpan.Val)); err == nil && v > 1 {
				if v > 64 {
					v = 64
				}
				cell.gridSpan = v
			}
		}
		if tcPr.VMerge != nil {
			if strings.EqualFold(strings.TrimSpace(tcPr.VMerge.Val), "restart") {
				cell.vMerge = "restart"
			} else {
				cell.vMerge = "continue"
			}
		}
		if tcPr.Shd != nil {
			cell.cell.Background = normalizeWordColor(tcPr.Shd.Fill)
		}
		if tcPr.TcW != nil {
			typ := strings.ToLower(strings.TrimSpace(tcPr.TcW.Type))
			raw := strings.TrimSpace(tcPr.TcW.W)
			switch typ {
			case "pct":
				if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
					cell.cell.WidthPct = roundWordFloat(v / 50.0)
				}
			case "", "dxa":
				if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
					cell.cell.WidthPx = twipsToPx(int(math.Round(v)))
				}
			}
		}
		if tcPr.VAlign != nil {
			switch strings.ToLower(strings.TrimSpace(tcPr.VAlign.Val)) {
			case "top":
				cell.cell.VAlign = "top"
			case "center":
				cell.cell.VAlign = "middle"
			case "bottom":
				cell.cell.VAlign = "bottom"
			}
		}
	}
	return cell, nil
}

func resolveWordTableRows(rawRows []rawWordRow) []WordTableRow {
	type activeRef struct {
		rowIdx     int
		cellIdx    int
		span       int
		touchedNow bool
	}
	active := make(map[int]*activeRef)
	out := make([]WordTableRow, 0, len(rawRows))
	for _, rr := range rawRows {
		for _, ref := range active {
			ref.touchedNow = false
		}
		out = append(out, WordTableRow{Header: rr.header})
		rowIdx := len(out) - 1
		col := 0
		for _, rc := range rr.cells {
			span := rc.gridSpan
			if span < 1 {
				span = 1
			}
			if rc.vMerge == "continue" {
				if ref, ok := active[col]; ok && ref.span == span {
					out[ref.rowIdx].Cells[ref.cellIdx].RowSpan++
					ref.touchedNow = true
					col += span
					continue
				}
			}
			for c := col; c < col+span; c++ {
				delete(active, c)
			}
			cell := rc.cell
			if span > 1 {
				cell.ColSpan = span
			}
			if rc.vMerge == "restart" {
				cell.RowSpan = 1
			}
			out[rowIdx].Cells = append(out[rowIdx].Cells, cell)
			cellIdx := len(out[rowIdx].Cells) - 1
			if rc.vMerge == "restart" {
				ref := &activeRef{rowIdx: rowIdx, cellIdx: cellIdx, span: span, touchedNow: true}
				for c := col; c < col+span; c++ {
					active[c] = ref
				}
			}
			col += span
		}
		for c, ref := range active {
			if !ref.touchedNow {
				delete(active, c)
			}
		}
	}
	return out
}

// Finalization ---------------------------------------------------------------

func cleanNestedWordBlocks(blocks []WordBlock) []WordBlock {
	out := make([]WordBlock, 0, len(blocks))
	for _, b := range blocks {
		if b.Type == "table" && b.Table != nil {
			for i := range b.Table.Rows {
				for j := range b.Table.Rows[i].Cells {
					b.Table.Rows[i].Cells[j].Blocks = cleanNestedWordBlocks(b.Table.Rows[i].Cells[j].Blocks)
				}
			}
		}
		if b.Type == "pageBreak" {
			continue
		}
		out = append(out, b)
	}
	return out
}

func (p *wordParser) finalize() {
	cleaned := make([]WordBlock, 0, len(p.topBlocks))
	for _, b := range p.topBlocks {
		if b.Type == "table" && b.Table != nil {
			for i := range b.Table.Rows {
				for j := range b.Table.Rows[i].Cells {
					b.Table.Rows[i].Cells[j].Blocks = cleanNestedWordBlocks(b.Table.Rows[i].Cells[j].Blocks)
				}
			}
		}
		if b.Type == "pageBreak" {
			if len(cleaned) == 0 || cleaned[len(cleaned)-1].Type == "pageBreak" {
				continue
			}
		}
		cleaned = append(cleaned, b)
	}
	for len(cleaned) > 0 && cleaned[len(cleaned)-1].Type == "pageBreak" {
		cleaned = cleaned[:len(cleaned)-1]
	}
	p.topBlocks = cleaned
	for i, b := range cleaned {
		switch b.Type {
		case "paragraph":
			if b.Paragraph == nil {
				continue
			}
			for _, bm := range b.Paragraph.Bookmarks {
				if bm != "" {
					if _, exists := p.bookmarks[bm]; !exists {
						p.bookmarks[bm] = i
					}
				}
			}
			if b.Paragraph.Heading > 0 && len(p.outline) < maxWordOutlineItems {
				text := wordParagraphText(b.Paragraph)
				if text != "" {
					p.outline = append(p.outline, WordOutlineItem{
						Level: b.Paragraph.Heading,
						Text:  truncateWordRunes(text, 200),
						Block: i,
					})
				}
			}
		case "table":
			collectWordTableBookmarks(b.Table, i, p.bookmarks)
		}
	}
}

func wordParagraphText(p *WordParagraph) string {
	var sb strings.Builder
	for _, r := range p.Runs {
		if r.Text != "" {
			sb.WriteString(r.Text)
		}
	}
	return strings.TrimSpace(sb.String())
}

func collectWordTableBookmarks(t *WordTable, topIndex int, bookmarks map[string]int) {
	if t == nil {
		return
	}
	var walk func(blocks []WordBlock)
	walk = func(blocks []WordBlock) {
		for _, b := range blocks {
			switch b.Type {
			case "paragraph":
				if b.Paragraph != nil {
					for _, bm := range b.Paragraph.Bookmarks {
						if bm != "" {
							if _, exists := bookmarks[bm]; !exists {
								bookmarks[bm] = topIndex
							}
						}
					}
				}
			case "table":
				if b.Table != nil {
					for _, row := range b.Table.Rows {
						for _, cell := range row.Cells {
							walk(cell.Blocks)
						}
					}
				}
			}
		}
	}
	for _, row := range t.Rows {
		for _, cell := range row.Cells {
			walk(cell.Blocks)
		}
	}
}

func truncateWordRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "…"
}

// Typed API for native previews ---------------------------------------------

// WordOpenResult is the snapshot returned by OpenWord: document metadata plus
// every parsed top-level block (bounded by the parser's block/run limits).
type WordOpenResult struct {
	Meta   WordMetaResponse
	Blocks []WordBlock
}

// WordImageData holds the raw bytes and MIME type of an embedded Word image.
type WordImageData struct {
	Data []byte
	Mime string
}

var (
	// ErrWordInvalidToken reports an unknown or expired preview token.
	ErrWordInvalidToken = errors.New("word preview token is invalid")
	// ErrWordImageNotFound reports an image id missing from the document.
	ErrWordImageNotFound = errors.New("word image not found")
	// ErrWordImageUnsupported reports an embedded image format with no MIME
	// type (for example EMF/WMF) that the native preview cannot decode.
	ErrWordImageUnsupported = errors.New("word image format is not supported")
	// ErrWordImageTooLarge reports an embedded image above the 20 MB cap.
	ErrWordImageTooLarge = errors.New("word image is too large")
)

// WordErrorCode returns the stable code of a Word preview error, such as
// "encrypted", "corrupt", "too_large" or "invalid", or one of
// "confirm_required", "invalid_token", "image_not_found",
// "image_unsupported", "image_too_large". It returns "" for other errors.
func WordErrorCode(err error) string {
	if err == nil {
		return ""
	}
	var we *WordError
	if errors.As(err, &we) {
		return we.Code
	}
	switch {
	case errors.Is(err, ErrRemoteConfirmRequired):
		return "confirm_required"
	case errors.Is(err, ErrWordInvalidToken):
		return "invalid_token"
	case errors.Is(err, ErrWordImageNotFound):
		return "image_not_found"
	case errors.Is(err, ErrWordImageUnsupported):
		return "image_unsupported"
	case errors.Is(err, ErrWordImageTooLarge):
		return "image_too_large"
	}
	return ""
}

func (m *Manager) wordTargetByToken(token string) (ActiveTarget, bool) {
	if m == nil || strings.TrimSpace(token) == "" {
		return ActiveTarget{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.targets != nil {
		if at, ok := m.targets[token]; ok {
			return at, true
		}
	}
	if token == m.active.Token {
		return m.active, true
	}
	return ActiveTarget{}, false
}

func (m *Manager) wordConfirmedFor(token string) bool {
	if m == nil {
		return false
	}
	m.wordCacheMu.Lock()
	defer m.wordCacheMu.Unlock()
	return m.wordConfirmed[token]
}

func (m *Manager) markWordConfirmed(token string) {
	if m == nil || token == "" {
		return
	}
	m.wordCacheMu.Lock()
	if m.wordConfirmed == nil {
		m.wordConfirmed = make(map[string]bool)
	}
	m.wordConfirmed[token] = true
	m.wordCacheMu.Unlock()
}

func (m *Manager) ensureWordLocal(ctx context.Context, active ActiveTarget, confirm bool) (string, error) {
	if active.HostID == "" || active.HostID == provider.LocalHostID {
		if active.Path == "" {
			return "", newWordError("invalid", "Word document path is empty")
		}
		return active.Path, nil
	}
	if m.remoteCache == nil {
		return "", errors.New("remote cache unavailable")
	}
	return m.remoteCache.EnsureLocal(ctx, m.reg, active, confirm)
}

func wordCacheIDForTarget(active ActiveTarget) string {
	return fmt.Sprintf("%s|%s|%d|%d", active.HostID, active.Path, active.Entry.ModTime.UnixNano(), active.Entry.Size)
}

func cloneWordMeta(meta WordMetaResponse) WordMetaResponse {
	meta.Outline = append([]WordOutlineItem(nil), meta.Outline...)
	if meta.Bookmarks != nil {
		bookmarks := make(map[string]int, len(meta.Bookmarks))
		for k, v := range meta.Bookmarks {
			bookmarks[k] = v
		}
		meta.Bookmarks = bookmarks
	}
	return meta
}

// OpenWord resolves token, materializes remote files through the session cache
// (returning ErrRemoteConfirmRequired for files over RemoteAutoCacheLimit when
// confirm is false), parses the document and returns a block snapshot without
// going through HTTP.
func (m *Manager) OpenWord(token string, confirm bool) (WordOpenResult, error) {
	return m.OpenWordContext(context.Background(), token, confirm)
}

// OpenWordContext is OpenWord with a caller context for remote downloads.
func (m *Manager) OpenWordContext(ctx context.Context, token string, confirm bool) (WordOpenResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	active, ok := m.wordTargetByToken(token)
	if !ok {
		return WordOpenResult{}, ErrWordInvalidToken
	}
	effectiveConfirm := confirm || m.wordConfirmedFor(token)
	localPath, err := m.ensureWordLocal(ctx, active, effectiveConfirm)
	if err != nil {
		return WordOpenResult{}, err
	}
	doc, err := m.wordCache.getOrParse(wordCacheIDForTarget(active), localPath)
	if err != nil {
		return WordOpenResult{}, err
	}
	if effectiveConfirm && active.HostID != provider.LocalHostID {
		m.markWordConfirmed(token)
	}
	blocks := make([]WordBlock, len(doc.blocks))
	copy(blocks, doc.blocks)
	return WordOpenResult{Meta: cloneWordMeta(doc.metaResponse()), Blocks: blocks}, nil
}

// ReadWordImage reads one embedded image for an authorized preview token,
// returning its raw bytes and MIME type. Remote documents confirmed through
// OpenWord stay confirmed; confirm may also be passed explicitly.
func (m *Manager) ReadWordImage(token, id string, confirm ...bool) (WordImageData, error) {
	explicit := len(confirm) > 0 && confirm[0]
	return m.ReadWordImageContext(context.Background(), token, id, explicit)
}

// ReadWordImageContext is ReadWordImage with a caller context for remote
// downloads.
func (m *Manager) ReadWordImageContext(ctx context.Context, token, id string, confirm ...bool) (WordImageData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	active, ok := m.wordTargetByToken(token)
	if !ok {
		return WordImageData{}, ErrWordInvalidToken
	}
	effectiveConfirm := (len(confirm) > 0 && confirm[0]) || m.wordConfirmedFor(token)
	localPath, err := m.ensureWordLocal(ctx, active, effectiveConfirm)
	if err != nil {
		return WordImageData{}, err
	}
	doc, err := m.wordCache.getOrParse(wordCacheIDForTarget(active), localPath)
	if err != nil {
		return WordImageData{}, err
	}
	if effectiveConfirm && active.HostID != provider.LocalHostID {
		m.markWordConfirmed(token)
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return WordImageData{}, fmt.Errorf("%w: empty id", ErrWordImageNotFound)
	}
	asset, ok := doc.images[id]
	if !ok {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageNotFound, id)
	}
	if asset.Mime == "" {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageUnsupported, id)
	}
	if asset.Size > maxWordImageBytes {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageTooLarge, id)
	}
	zr, err := zip.OpenReader(localPath)
	if err != nil {
		return WordImageData{}, newWordError("corrupt", "unable to open document")
	}
	defer zr.Close()
	var zf *zip.File
	for _, f := range zr.File {
		if f.Name == asset.ZipPath {
			zf = f
			break
		}
	}
	if zf == nil {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageNotFound, id)
	}
	if zf.UncompressedSize64 > maxWordImageBytes {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageTooLarge, id)
	}
	rc, err := zf.Open()
	if err != nil {
		return WordImageData{}, fmt.Errorf("unable to read image: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(rc, maxWordImageBytes+1))
	_ = rc.Close()
	if readErr != nil {
		return WordImageData{}, fmt.Errorf("unable to read image: %w", readErr)
	}
	if len(data) > maxWordImageBytes {
		return WordImageData{}, fmt.Errorf("%w: %s", ErrWordImageTooLarge, id)
	}
	return WordImageData{Data: data, Mime: asset.Mime}, nil
}
