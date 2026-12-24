package docparse

import (
	"context"
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

// readExcel ensures the workbook is available locally, inspects it, and
// renders a Markdown table slice for the requested sheet.
func (r *Reader) readExcel(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	localPath, err := r.ensureLocal(ctx, p, entry)
	if err != nil {
		return ReadResult{}, err
	}
	book, err := preview.InspectExcelWorkbook(localPath)
	if err != nil {
		return ReadResult{}, err
	}
	sheets := make([]string, 0, len(book.Sheets))
	for _, sh := range book.Sheets {
		sheets = append(sheets, sh.Name)
	}
	meta["format"] = book.Format
	meta["sheets"] = sheets

	page, err := preview.ExtractExcelSlice(localPath, opts.Sheet, opts.RowOffset, opts.MaxRows, opts.MaxCols)
	if err != nil {
		return ReadResult{}, err
	}
	meta["sheet"] = page.Sheet
	meta["total_rows"] = page.TotalRows
	meta["total_cols"] = page.ColCount
	meta["raw_rows"] = page.RawRows
	meta["col_labels"] = page.ColLabels
	meta["row_offset"] = page.Offset
	meta["has_more"] = page.HasMore
	if len(page.Merges) > 0 {
		meta["merge_count"] = len(page.Merges)
	}

	md, tableMeta := renderTableMarkdown(page.ColLabels, page.Rows, 0, len(page.Rows), opts.MaxCols)
	meta["returned_rows"] = tableMeta["returned_rows"]
	return ReadResult{
		Kind:       "table",
		Text:       md,
		MimeType:   mimeForEntry(entry),
		Truncated:  page.HasMore || page.Truncated,
		TotalBytes: entry.Size,
		TotalLines: page.TotalRows,
		Metadata:   meta,
	}, nil
}

// readWord extracts Word metadata (outline) or Markdown blocks.
func (r *Reader) readWord(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	localPath, err := r.ensureLocal(ctx, p, entry)
	if err != nil {
		return ReadResult{}, err
	}
	if opts.Format == "outline" {
		wordMeta, err := preview.ExtractWordOutline(localPath)
		if err != nil {
			return ReadResult{}, err
		}
		outline := make([]map[string]any, 0, len(wordMeta.Outline))
		for _, o := range wordMeta.Outline {
			outline = append(outline, map[string]any{
				"level": o.Level,
				"text":  o.Text,
				"block": o.Block,
			})
		}
		meta["format"] = wordMeta.Format
		meta["title"] = wordMeta.Title
		meta["author"] = wordMeta.Author
		meta["outline"] = outline
		meta["block_count"] = wordMeta.BlockCount
		meta["paragraph_count"] = wordMeta.ParagraphCount
		meta["char_count"] = wordMeta.CharCount

		var sb strings.Builder
		for _, o := range wordMeta.Outline {
			level := o.Level
			if level < 1 {
				level = 1
			}
			if level > 6 {
				level = 6
			}
			sb.WriteString(strings.Repeat("#", level))
			sb.WriteString(" ")
			sb.WriteString(o.Text)
			sb.WriteString("\n")
		}
		return ReadResult{
			Kind:       "text",
			Text:       strings.TrimRight(sb.String(), "\n"),
			MimeType:   mimeForEntry(entry),
			TotalBytes: entry.Size,
			TotalLines: wordMeta.BlockCount,
			Metadata:   meta,
		}, nil
	}

	startBlock := opts.StartLine - 1
	// The Word block model does not map 1:1 to text lines; we page by blocks
	// since it is the natural unit for Markdown rendering.
	mdRes, err := preview.ExtractWordMarkdown(localPath, startBlock, opts.MaxLines)
	if err != nil {
		return ReadResult{}, err
	}
	text, byteTruncated := truncateUTF8(mdRes.Markdown, opts.MaxBytes)
	meta["format"] = mdRes.Meta.Format
	meta["title"] = mdRes.Meta.Title
	meta["author"] = mdRes.Meta.Author
	meta["block_count"] = mdRes.Meta.BlockCount
	meta["paragraph_count"] = mdRes.Meta.ParagraphCount
	meta["char_count"] = mdRes.Meta.CharCount
	meta["start_block"] = mdRes.StartBlock
	meta["returned_blocks"] = mdRes.ReturnedBlocks
	meta["total_blocks"] = mdRes.TotalBlocks
	meta["has_more"] = mdRes.HasMore || byteTruncated

	res := ReadResult{
		Kind:              "markdown",
		Text:              text,
		MimeType:          mimeForEntry(entry),
		Truncated:         mdRes.HasMore || byteTruncated,
		TotalBytes:        entry.Size,
		TotalLines:        mdRes.TotalBlocks,
		ReturnedStartLine: mdRes.StartBlock + 1,
		Metadata:          meta,
	}
	if mdRes.ReturnedBlocks > 0 {
		res.ReturnedEndLine = mdRes.StartBlock + mdRes.ReturnedBlocks
	}
	if mdRes.HasMore && !byteTruncated {
		res.NextStartLine = mdRes.StartBlock + mdRes.ReturnedBlocks + 1
	}
	return res, nil
}

// readArchiveSummary lists archive entries (no member requested). To read a
// member, callers must set ReadOptions.ArchiveMember.
func (r *Reader) readArchiveSummary(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	localPath, err := r.ensureLocal(ctx, p, entry)
	if err != nil {
		return ReadResult{}, err
	}
	list, err := preview.ListArchivePath(localPath)
	if err != nil {
		return ReadResult{}, err
	}
	meta["format"] = list.Format
	meta["total_files"] = list.TotalFiles
	meta["total_dirs"] = list.TotalDirs
	meta["total_size"] = list.TotalSize
	meta["encrypted"] = list.Encrypted

	entriesMeta := make([]map[string]any, 0, len(list.Entries))
	var sb strings.Builder
	for i, ent := range list.Entries {
		if i >= 500 {
			break
		}
		entriesMeta = append(entriesMeta, map[string]any{
			"path": ent.Path,
			"size": ent.Size,
			"dir":  ent.IsDir,
		})
		if ent.IsDir {
			sb.WriteString(ent.Path)
			sb.WriteString("/\n")
		} else {
			fmt.Fprintf(&sb, "%s (%d bytes)\n", ent.Path, ent.Size)
		}
	}
	meta["entries"] = entriesMeta
	text, _ := truncateUTF8(sb.String(), opts.MaxBytes)
	return ReadResult{
		Kind:       "text",
		Text:       strings.TrimRight(text, "\n"),
		MimeType:   mimeForEntry(entry),
		Truncated:  list.Truncated || len(list.Entries) > len(entriesMeta),
		TotalBytes: entry.Size,
		Metadata:   meta,
	}, nil
}

// readArchiveMember reads a member inside an archive (local via ensureLocal).
func (r *Reader) readArchiveMember(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	localPath, err := r.ensureLocal(ctx, p, entry)
	if err != nil {
		return ReadResult{}, err
	}
	inner, err := preview.ReadArchiveMemberPath(localPath, opts.ArchiveMember)
	if err != nil {
		return ReadResult{}, err
	}
	meta["archive_member"] = opts.ArchiveMember
	meta["member_ext"] = inner.Ext
	meta["member_kind"] = inner.Kind
	meta["member_size"] = inner.Size

	switch inner.Kind {
	case "image":
		// ArchiveInnerPreview does not carry image bytes; read + downscale.
		raw, _, err := preview.ReadArchiveEntryWithLimit(localPath, "", opts.ArchiveMember, maxImageSourceBytes)
		if err != nil {
			return ReadResult{}, err
		}
		res, err := r.imageResult(raw, int64(len(raw)), opts, meta)
		if err != nil {
			return ReadResult{}, err
		}
		return res, nil
	case "binary", "encrypted":
		return ReadResult{
			Kind:       "binary",
			MimeType:   inner.MimeType,
			Encoding:   inner.Encoding,
			TotalBytes: inner.Size,
			Truncated:  inner.Truncated,
			Metadata:   meta,
		}, nil
	default:
		startLine := opts.StartLine
		lines := strings.Split(normalizeNewlines(inner.Text), "\n")
		total := len(lines)
		if startLine > total {
			startLine = total
		}
		if startLine < 1 {
			startLine = 1
		}
		from := startLine - 1
		to := from + opts.MaxLines
		if to > total {
			to = total
		}
		text, byteTruncated, completeLines := joinLinesBounded(lines[from:to], opts.MaxBytes)
		kind := "text"
		if inner.Kind == "markdown" {
			kind = "markdown"
		}
		res := ReadResult{
			Kind:              kind,
			Text:              text,
			Encoding:          inner.Encoding,
			MimeType:          inner.MimeType,
			Truncated:         inner.Truncated || to < total || byteTruncated,
			TotalBytes:        inner.Size,
			TotalLines:        total,
			ReturnedStartLine: startLine,
			Metadata:          meta,
		}
		if completeLines > 0 {
			res.ReturnedEndLine = startLine + completeLines - 1
		}
		switch {
		case byteTruncated:
			res.NextStartLine = startLine + completeLines
		case to < total:
			res.NextStartLine = to + 1
		}
		return res, nil
	}
}
