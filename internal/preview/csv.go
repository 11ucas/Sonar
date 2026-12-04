package preview

import (
	"encoding/csv"
	"io"
	"strings"
)

// CSVResponse is the structured response returned by /api/csv/parse.
type CSVResponse struct {
	Headers     []string   `json:"headers"`
	Rows        [][]string `json:"rows"`
	TotalRows   int        `json:"totalRows"`
	ColCount    int        `json:"colCount"`
	Delimiter   string     `json:"delimiter"`
	Encoding    string     `json:"encoding"`
	Truncated   bool       `json:"truncated"`
	TotalSize   int64      `json:"totalSize"`
	LoadedBytes int64      `json:"loadedBytes"`
}

const (
	defaultCSVMaxBytes = 512 * 1024
	hardCSVMaxBytes    = 20 * 1024 * 1024
	maxCSVRows         = 50000
	maxCSVCols         = 256
)

// ParseCSVBytes decodes text bytes with encoding detection and parses RFC 4180 CSV/TSV.
// If forcedSep is non-zero, it is used directly; otherwise ',' ';' '\t' are auto-detected.
func ParseCSVBytes(raw []byte, totalSize int64, forcedSep rune, truncated bool) CSVResponse {
	dec := DecodeTextBytes(raw, truncated)
	text := dec.Text
	if truncated {
		// Drop potentially partial last line when byte-truncated so we don't emit a broken trailing row.
		if idx := strings.LastIndexByte(text, '\n'); idx > 0 {
			text = text[:idx]
		}
	}

	sep := forcedSep
	if sep == 0 {
		sep = detectCSVDelimiter(text)
	}

	r := csv.NewReader(strings.NewReader(text))
	r.Comma = sep
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	var all [][]string
	maxCols := 0
	hitRowCap := false
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Skip malformed record and continue if possible.
			if len(rec) == 0 {
				continue
			}
		}
		if len(rec) > maxCSVCols {
			rec = rec[:maxCSVCols]
		}
		if len(rec) > maxCols {
			maxCols = len(rec)
		}
		all = append(all, rec)
		if len(all) > maxCSVRows {
			hitRowCap = true
			break
		}
	}

	resp := CSVResponse{
		Delimiter:   string(sep),
		Encoding:    dec.Encoding,
		Truncated:   truncated || hitRowCap,
		TotalSize:   totalSize,
		LoadedBytes: int64(len(raw)),
		ColCount:    maxCols,
	}
	if len(all) == 0 {
		resp.Headers = []string{}
		resp.Rows = [][]string{}
		return resp
	}

	headers := make([]string, maxCols)
	for i := 0; i < maxCols; i++ {
		if i < len(all[0]) && strings.TrimSpace(all[0][i]) != "" {
			headers[i] = all[0][i]
		} else {
			headers[i] = excelColName(i)
		}
	}
	rows := all[1:]
	if hitRowCap && len(rows) > maxCSVRows {
		rows = rows[:maxCSVRows]
	}
	resp.Headers = headers
	resp.Rows = rows
	resp.TotalRows = len(rows)
	return resp
}

// detectCSVDelimiter scores ',' ';' '\t' across up to the first 20 logical lines respecting quotes.
func detectCSVDelimiter(text string) rune {
	candidates := []rune{',', '\t', ';'}
	sampleLines := extractSampleLines(text, 20)
	if len(sampleLines) == 0 {
		return ','
	}

	bestSep := ','
	bestScore := -1.0
	for _, cand := range candidates {
		counts := make([]int, 0, len(sampleLines))
		total := 0
		for _, line := range sampleLines {
			c := countUnquotedRune(line, cand)
			counts = append(counts, c)
			total += c
		}
		if total == 0 {
			continue
		}
		// Prefer delimiters with consistent positive count across lines.
		first := counts[0]
		consistent := 0
		for _, c := range counts {
			if c == first && c > 0 {
				consistent++
			}
		}
		score := float64(consistent)/float64(len(counts))*100.0 + float64(first)*0.5
		if cand == ',' {
			score += 0.25 // gentle tie-breaker for comma
		}
		if score > bestScore {
			bestScore = score
			bestSep = cand
		}
	}
	return bestSep
}

func extractSampleLines(text string, limit int) []string {
	var lines []string
	var cur strings.Builder
	inQuotes := false
	for i := 0; i < len(text) && len(lines) < limit; i++ {
		ch := text[i]
		if ch == '"' {
			inQuotes = !inQuotes
			cur.WriteByte(ch)
			continue
		}
		if ch == '\n' && !inQuotes {
			s := strings.TrimSpace(cur.String())
			if s != "" {
				lines = append(lines, s)
			}
			cur.Reset()
			continue
		}
		if ch != '\r' {
			cur.WriteByte(ch)
		}
	}
	if len(lines) < limit {
		if s := strings.TrimSpace(cur.String()); s != "" {
			lines = append(lines, s)
		}
	}
	return lines
}

func countUnquotedRune(line string, target rune) int {
	inQuotes := false
	n := 0
	for _, r := range line {
		if r == '"' {
			inQuotes = !inQuotes
			continue
		}
		if !inQuotes && r == target {
			n++
		}
	}
	return n
}

func excelColName(idx int) string {
	var out []byte
	for n := idx + 1; n > 0; {
		n--
		out = append([]byte{byte('A' + (n % 26))}, out...)
		n /= 26
	}
	return string(out)
}
