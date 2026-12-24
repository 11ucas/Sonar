package docparse

import (
	"context"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

// readLimited reads up to limit bytes from r.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	if limit <= 0 {
		limit = maxTextFileBytes
	}
	buf := make([]byte, 0, 64*1024)
	chunk := make([]byte, 64*1024)
	var total int64
	for {
		if total >= limit {
			break
		}
		want := int64(len(chunk))
		if remaining := limit - total; remaining < want {
			want = remaining
		}
		n, err := r.Read(chunk[:want])
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			total += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return buf, err
		}
		if n == 0 {
			break
		}
	}
	return buf, nil
}

// readLocalFileCapped reads at most limit bytes from a local file and reports
// whether the file was larger than the returned data.
func readLocalFileCapped(path string, limit int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if limit <= 0 {
		limit = maxTextFileBytes
	}
	data, err := readLimited(f, limit)
	if err != nil {
		return nil, false, err
	}
	return data, st.Size() > int64(len(data)), nil
}

// readTextFile decodes a plain text/code/markdown file and slices it into
// bounded lines + bytes.
func (r *Reader) readTextFile(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any, kind string) (ReadResult, error) {
	// Read enough raw bytes to reach StartLine plus the requested line window.
	// Decoding must stay whole-file, so the cap is the smaller of the file size
	// and the hard decode limit; callers that ask for a deep window on a large
	// file still get the window as long as the content fits.
	rawCap := int64(maxTextFileBytes)
	if entry.Size > 0 && entry.Size < rawCap {
		rawCap = entry.Size
	}
	if rawCap < 4096 {
		rawCap = 4096
	}

	raw, truncatedRead, err := readRawCapped(ctx, p, entry.Path, rawCap)
	if err != nil {
		return ReadResult{}, err
	}

	dec := preview.DecodeTextBytes(raw, truncatedRead)
	if dec.IsBinary {
		meta["reason"] = "binary content detected"
		return ReadResult{
			Kind:       "binary",
			MimeType:   mimeForEntry(entry),
			TotalBytes: entry.Size,
			Encoding:   dec.Encoding,
			Metadata:   meta,
		}, nil
	}

	text := normalizeNewlines(dec.Text)
	if text == "" {
		return ReadResult{
			Kind:       kind,
			Encoding:   dec.Encoding,
			MimeType:   mimeForEntry(entry),
			TotalBytes: entry.Size,
			Metadata:   meta,
		}, nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	totalLines := len(lines)

	start := opts.StartLine
	if start > totalLines {
		start = totalLines
	}
	if start < 1 {
		start = 1
	}
	startIdx := start - 1
	endIdx := startIdx + opts.MaxLines
	if endIdx > totalLines {
		endIdx = totalLines
	}
	selected := lines[startIdx:endIdx]

	out, byteTruncated, completeLines := joinLinesBounded(selected, opts.MaxBytes)
	truncated := truncatedRead || byteTruncated || endIdx < totalLines

	res := ReadResult{
		Kind:              kind,
		Text:              out,
		Encoding:          dec.Encoding,
		MimeType:          mimeForEntry(entry),
		Truncated:         truncated,
		TotalBytes:        entry.Size,
		TotalLines:        totalLines,
		ReturnedStartLine: start,
		Metadata:          meta,
	}
	if completeLines > 0 {
		res.ReturnedEndLine = start + completeLines - 1
	}
	switch {
	case byteTruncated:
		// Resume from the first line whose tail was cut off.
		res.NextStartLine = start + completeLines
	case endIdx < totalLines:
		res.NextStartLine = endIdx + 1
	}
	return res, nil
}

// joinLinesBounded joins lines with "\n" but stops before exceeding maxBytes,
// never splitting a UTF-8 rune. It reports whether content was dropped and how
// many lines were emitted completely (a partially written last line is not
// counted).
func joinLinesBounded(lines []string, maxBytes int) (string, bool, int) {
	var sb strings.Builder
	used := 0
	complete := 0
	for i, line := range lines {
		add := len(line)
		if i > 0 {
			add++ // newline
		}
		if used+add > maxBytes {
			// Try to fit a truncated version of this line.
			remaining := maxBytes - used
			if i > 0 {
				remaining-- // newline budget
				if remaining <= 0 {
					return sb.String(), true, complete
				}
				sb.WriteByte('\n')
				used++
			}
			piece, _ := truncateUTF8(line, remaining)
			sb.WriteString(piece)
			return sb.String(), true, complete
		}
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(line)
		used += add
		complete++
	}
	return sb.String(), false, complete
}

func truncateUTF8(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 {
		return "", true
	}
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return s
}

// readCSV decodes comma/tab/semicolon separated values and renders a compact
// Markdown table slice.
func (r *Reader) readCSV(ctx context.Context, p provider.FileProvider, entry provider.Entry, opts ReadOptions, meta map[string]any) (ReadResult, error) {
	raw, truncatedRead, err := readRawCapped(ctx, p, entry.Path, maxCSVFileBytes)
	if err != nil {
		return ReadResult{}, err
	}
	forcedSep := '\t'
	if !strings.EqualFold(entry.Ext, ".tsv") {
		forcedSep = 0
	}
	parsed := preview.ParseCSVBytes(raw, entry.Size, forcedSep, truncatedRead)

	meta["delimiter"] = parsed.Delimiter
	meta["encoded_as"] = parsed.Encoding
	meta["total_rows"] = parsed.TotalRows
	meta["total_cols"] = parsed.ColCount
	meta["sheet"] = ""

	md, tableMeta := renderTableMarkdown(parsed.Headers, parsed.Rows, opts.RowOffset, opts.MaxRows, opts.MaxCols)
	for k, v := range tableMeta {
		meta[k] = v
	}
	hasMore := opts.RowOffset+opts.MaxRows < len(parsed.Rows)
	return ReadResult{
		Kind:       "table",
		Text:       md,
		Encoding:   parsed.Encoding,
		MimeType:   mimeForEntry(entry),
		Truncated:  truncatedRead || parsed.Truncated || hasMore,
		TotalBytes: entry.Size,
		TotalLines: parsed.TotalRows,
		Metadata:   meta,
	}, nil
}

// renderTableMarkdown renders header + a row/col window of rows as a GitHub
// Markdown table. It returns the table text and small metadata (returned rows,
// total rows, whether more remain).
func renderTableMarkdown(headers []string, rows [][]string, rowOffset, maxRows, maxCols int) (string, map[string]any) {
	if rowOffset < 0 {
		rowOffset = 0
	}
	total := len(rows)
	if rowOffset > total {
		rowOffset = total
	}
	end := rowOffset + maxRows
	if end > total {
		end = total
	}
	window := rows[rowOffset:end]

	colCount := len(headers)
	for _, r := range window {
		if len(r) > colCount {
			colCount = len(r)
		}
	}
	if maxCols > 0 && colCount > maxCols {
		colCount = maxCols
	}
	if colCount == 0 {
		return "", map[string]any{
			"returned_rows": 0,
			"row_offset":    rowOffset,
			"total_rows":    total,
			"total_cols":    0,
			"has_more":      end < total,
		}
	}

	headerCells := make([]string, colCount)
	for i := 0; i < colCount; i++ {
		if i < len(headers) && strings.TrimSpace(headers[i]) != "" {
			headerCells[i] = escapeCell(headers[i])
		} else {
			headerCells[i] = excelColumnLabel(i)
		}
	}

	var sb strings.Builder
	writeRow := func(cells []string) {
		sb.WriteString("|")
		for i := 0; i < colCount; i++ {
			v := ""
			if i < len(cells) {
				v = escapeCell(cells[i])
			}
			sb.WriteString(" ")
			sb.WriteString(v)
			sb.WriteString(" |")
		}
		sb.WriteString("\n")
	}
	writeRow(headerCells)
	sb.WriteString("|")
	for i := 0; i < colCount; i++ {
		sb.WriteString(" --- |")
	}
	sb.WriteString("\n")
	for _, row := range window {
		writeRow(row)
	}

	return sb.String(), map[string]any{
		"returned_rows": len(window),
		"row_offset":    rowOffset,
		"total_rows":    total,
		"total_cols":    colCount,
		"has_more":      end < total,
	}
}

func excelColumnLabel(i int) string {
	name := ""
	i++
	for i > 0 {
		i--
		name = string(rune('A'+i%26)) + name
		i /= 26
	}
	return name
}

func escapeCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}
