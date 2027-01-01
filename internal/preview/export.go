package preview

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// WordMarkdownResult is a block-paginated Markdown rendering of a Word
// document produced for non-HTTP consumers (MCP readers, CLI tools).
type WordMarkdownResult struct {
	Markdown       string           `json:"markdown"`
	Meta           WordMetaResponse `json:"meta"`
	StartBlock     int              `json:"startBlock"`
	ReturnedBlocks int              `json:"returnedBlocks"`
	TotalBlocks    int              `json:"totalBlocks"`
	HasMore        bool             `json:"hasMore"`
}

const (
	exportWordDefaultBlocks = 100
	exportWordMaxBlocks     = maxWordBlocksPage

	exportExcelDefaultRows = 50
	exportExcelMaxRows     = 200
	exportExcelDefaultCols = 20
	exportExcelMaxCols     = 50
)

// ExtractWordOutline parses a local .docx file and returns its metadata,
// including the heading outline.
func ExtractWordOutline(localPath string) (WordMetaResponse, error) {
	doc, err := parseWordFile(localPath)
	if err != nil {
		return WordMetaResponse{}, err
	}
	return doc.metaResponse(), nil
}

// ExtractWordMarkdown renders up to maxBlocks document blocks starting at
// startBlock into GitHub-flavored Markdown (headings, paragraphs, lists and
// tables). It returns pagination metadata so callers can continue reading.
func ExtractWordMarkdown(localPath string, startBlock, maxBlocks int) (WordMarkdownResult, error) {
	doc, err := parseWordFile(localPath)
	if err != nil {
		return WordMarkdownResult{}, err
	}
	total := len(doc.blocks)
	if startBlock < 0 {
		startBlock = 0
	}
	if startBlock > total {
		startBlock = total
	}
	if maxBlocks <= 0 {
		maxBlocks = exportWordDefaultBlocks
	}
	if maxBlocks > exportWordMaxBlocks {
		maxBlocks = exportWordMaxBlocks
	}
	end := startBlock + maxBlocks
	if end > total {
		end = total
	}
	var sb strings.Builder
	for _, blk := range doc.blocks[startBlock:end] {
		writeWordBlockMarkdown(&sb, blk, 0)
	}
	return WordMarkdownResult{
		Markdown:       strings.TrimRight(sb.String(), "\n"),
		Meta:           doc.metaResponse(),
		StartBlock:     startBlock,
		ReturnedBlocks: end - startBlock,
		TotalBlocks:    total,
		HasMore:        end < total,
	}, nil
}

func writeWordBlockMarkdown(sb *strings.Builder, blk WordBlock, depth int) {
	switch blk.Type {
	case "pageBreak":
		if sb.Len() > 0 && !strings.HasSuffix(sb.String(), "\n\n") {
			if !strings.HasSuffix(sb.String(), "\n") {
				sb.WriteString("\n")
			}
			sb.WriteString("\n")
		}
		sb.WriteString("---\n\n")
	case "table":
		if blk.Table != nil {
			writeWordTableMarkdown(sb, blk.Table)
		}
	case "paragraph":
		if blk.Paragraph != nil {
			writeWordParagraphMarkdown(sb, blk.Paragraph, depth)
		}
	}
}

func writeWordParagraphMarkdown(sb *strings.Builder, p *WordParagraph, depth int) {
	text := wordParagraphText(p)
	if text == "" {
		return
	}
	if p.Heading > 0 {
		level := p.Heading
		if level > 6 {
			level = 6
		}
		sb.WriteString(strings.Repeat("#", level))
		sb.WriteString(" ")
		sb.WriteString(text)
		sb.WriteString("\n\n")
		return
	}
	if p.List != nil {
		indent := strings.Repeat("  ", p.List.Level+depth)
		marker := markdownListMarker(p.List)
		sb.WriteString(indent)
		sb.WriteString(marker)
		sb.WriteString(" ")
		sb.WriteString(text)
		sb.WriteString("\n")
		return
	}
	sb.WriteString(text)
	sb.WriteString("\n\n")
}

// markdownListMarker normalizes a Word list marker into Markdown: bullets
// become "-", ordered markers keep their numbering text.
func markdownListMarker(list *WordListInfo) string {
	if list.Ordered {
		marker := strings.TrimSpace(list.Marker)
		if marker == "" {
			return "1."
		}
		return marker
	}
	return "-"
}

func writeWordTableMarkdown(sb *strings.Builder, tbl *WordTable) {
	if tbl == nil || len(tbl.Rows) == 0 {
		return
	}
	cols := 0
	rows := make([][]string, 0, len(tbl.Rows))
	for _, row := range tbl.Rows {
		cells := make([]string, 0, len(row.Cells))
		for _, cell := range row.Cells {
			cells = append(cells, escapeMarkdownCell(wordTableCellText(cell)))
		}
		if len(cells) > cols {
			cols = len(cells)
		}
		rows = append(rows, cells)
	}
	if cols == 0 {
		return
	}
	if s := sb.String(); s != "" && !strings.HasSuffix(s, "\n\n") {
		if !strings.HasSuffix(s, "\n") {
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}
	writeMarkdownRow := func(cells []string) {
		sb.WriteString("|")
		for i := 0; i < cols; i++ {
			value := ""
			if i < len(cells) {
				value = cells[i]
			}
			sb.WriteString(" ")
			sb.WriteString(value)
			sb.WriteString(" |")
		}
		sb.WriteString("\n")
	}
	writeMarkdownRow(rows[0])
	sb.WriteString("|")
	for i := 0; i < cols; i++ {
		sb.WriteString(" --- |")
	}
	sb.WriteString("\n")
	for _, row := range rows[1:] {
		writeMarkdownRow(row)
	}
	sb.WriteString("\n")
}

func wordTableCellText(cell WordTableCell) string {
	var parts []string
	for _, blk := range cell.Blocks {
		switch blk.Type {
		case "paragraph":
			if blk.Paragraph != nil {
				if text := wordParagraphText(blk.Paragraph); text != "" {
					parts = append(parts, text)
				}
			}
		case "table":
			if blk.Table != nil {
				for _, row := range blk.Table.Rows {
					for _, inner := range row.Cells {
						if text := wordTableCellText(inner); text != "" {
							parts = append(parts, text)
						}
					}
				}
			}
		}
	}
	return strings.Join(parts, "<br>")
}

func escapeMarkdownCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}

// InspectExcelWorkbook parses a local .xlsx/.xls workbook and returns sheet
// metadata.
func InspectExcelWorkbook(localPath string) (ExcelMetaResponse, error) {
	return ParseExcelMeta(localPath)
}

// ExtractExcelSlice returns a paginated slice of one worksheet. An empty
// sheetName selects the first sheet. Row and column limits are clamped to
// sane bounds for agent consumption.
func ExtractExcelSlice(localPath, sheetName string, rowOffset, maxRows, maxCols int) (ExcelSheetPageResponse, error) {
	book, err := parseExcelFile(localPath)
	if err != nil {
		return ExcelSheetPageResponse{}, err
	}
	if rowOffset < 0 {
		rowOffset = 0
	}
	if maxRows <= 0 {
		maxRows = exportExcelDefaultRows
	}
	if maxRows > exportExcelMaxRows {
		maxRows = exportExcelMaxRows
	}
	if maxCols <= 0 {
		maxCols = exportExcelDefaultCols
	}
	if maxCols > exportExcelMaxCols {
		maxCols = exportExcelMaxCols
	}
	page, err := book.querySheet(strings.TrimSpace(sheetName), rowOffset, maxRows, "", -1, true, false)
	if err != nil {
		return ExcelSheetPageResponse{}, err
	}
	for i, row := range page.Rows {
		if len(row) > maxCols {
			page.Rows[i] = row[:maxCols]
		}
	}
	if len(page.ColLabels) > maxCols {
		page.ColLabels = page.ColLabels[:maxCols]
	}
	if page.ColCount > maxCols {
		page.ColCount = maxCols
	}
	return page, nil
}

// ListArchivePath inspects a local archive and returns its entry listing.
func ListArchivePath(localPath string) (ArchiveListResult, error) {
	return InspectArchive(localPath, filepath.Base(localPath))
}

// ReadArchiveMemberPath decodes a single member inside a local archive for
// non-HTTP consumers.
func ReadArchiveMemberPath(localPath, memberPath string) (ArchiveInnerPreview, error) {
	member := strings.TrimSpace(memberPath)
	if member == "" {
		return ArchiveInnerPreview{}, fmt.Errorf("archive member path is empty")
	}
	return PreviewArchiveEntry(localPath, filepath.Base(localPath), member)
}

// truncateMarkdownBytes trims s to at most maxBytes without splitting a UTF-8
// rune.
func truncateMarkdownBytes(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}
