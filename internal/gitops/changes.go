package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ChangeStatus describes how a file changed relative to HEAD.
type ChangeStatus string

const (
	ChangeModified  ChangeStatus = "modified"
	ChangeAdded     ChangeStatus = "added"
	ChangeDeleted   ChangeStatus = "deleted"
	ChangeRenamed   ChangeStatus = "renamed"
	ChangeCopied    ChangeStatus = "copied"
	ChangeConflict  ChangeStatus = "conflict"
	ChangeUntracked ChangeStatus = "untracked"
)

// DiffLineKind identifies a unified diff line type.
type DiffLineKind uint8

const (
	DiffContext DiffLineKind = iota
	DiffAdd
	DiffDel
)

// DiffLine is one line of a unified diff hunk.
type DiffLine struct {
	Kind  DiffLineKind
	OldNo int
	NewNo int
	Text  string
}

// DiffHunk is a parsed unified diff hunk.
type DiffHunk struct {
	OldStart  int
	OldCount  int
	NewStart  int
	NewCount  int
	Lines     []DiffLine
	BeforeGap int // unchanged lines between this hunk and the previous one/file start
}

// ChangeFile describes a single changed file relative to HEAD.
type ChangeFile struct {
	Path        string
	OldPath     string
	Status      ChangeStatus
	Added       int
	Deleted     int
	Binary      bool
	Truncated   bool
	Untracked   bool
	Hunks       []DiffHunk
	TrailingGap int
}

// ChangesOptions controls diff loading.
type ChangesOptions struct {
	// FullFiles requests full-file context for the given repo-relative paths
	// (used when the user expands collapsed unchanged ranges).
	FullFiles map[string]bool
}

const (
	maxChangeDiffBytes = 2 << 20
	maxChangeDiffLines = 3000
	maxFullDiffLines   = 8000
	maxUntrackedRead   = 4 << 20
)

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *limitedBuffer) Write(p []byte) (int, error) {
	if w.limit <= 0 {
		return len(p), nil
	}
	rem := w.limit - w.buf.Len()
	if rem <= 0 {
		w.truncated = true
		return len(p), nil
	}
	if len(p) > rem {
		_, _ = w.buf.Write(p[:rem])
		w.truncated = true
		return len(p), nil
	}
	_, _ = w.buf.Write(p)
	return len(p), nil
}

func runGitLimited(ctx context.Context, dir string, maxBytes int, args ...string) (string, bool, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	lb := &limitedBuffer{limit: maxBytes}
	var stderr bytes.Buffer
	cmd.Stdout = lb
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", lb.truncated, fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return lb.buf.String(), lb.truncated, nil
}

func repoTopLevel(ctx context.Context, dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("empty directory")
	}
	out, err := runGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	top := strings.TrimSpace(out)
	if top == "" {
		return "", errors.New("not a git repository")
	}
	return top, nil
}

// InspectChanges lists uncommitted working-tree changes relative to HEAD
// (staged + unstaged + untracked) with line counts but without diff hunks.
func InspectChanges(ctx context.Context, dir string) ([]ChangeFile, error) {
	top, err := repoTopLevel(ctx, dir)
	if err != nil {
		return nil, err
	}
	statusOut, err := runGit(ctx, top, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	files := parsePorcelainStatusZ(statusOut)
	if len(files) == 0 {
		return nil, nil
	}

	// Line stats for tracked files (combined staged+unstaged against HEAD).
	if numOut, err := runGit(ctx, top, "diff", "HEAD", "--numstat", "-z", "--find-renames", "--no-ext-diff"); err == nil {
		applyNumstat(files, numOut)
	}

	for i := range files {
		f := &files[i]
		if !f.Untracked {
			continue
		}
		added, binary, truncated := untrackedFileStats(filepath.Join(top, filepath.FromSlash(f.Path)))
		f.Added = added
		f.Binary = binary
		f.Truncated = truncated
	}

	sort.SliceStable(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})
	return files, nil
}

func parsePorcelainStatusZ(out string) []ChangeFile {
	if out == "" {
		return nil
	}
	records := strings.Split(out, "\x00")
	var files []ChangeFile
	for i := 0; i < len(records); i++ {
		rec := records[i]
		if rec == "" {
			continue
		}
		if len(rec) < 3 {
			continue
		}
		xy := rec[:2]
		path := rec[3:]
		var oldPath string
		if xy[0] == 'R' || xy[0] == 'C' || xy[1] == 'R' || xy[1] == 'C' {
			if i+1 < len(records) {
				oldPath = records[i+1]
				i++
			}
		}
		f := ChangeFile{Path: filepath.ToSlash(path), OldPath: filepath.ToSlash(oldPath)}
		switch {
		case xy == "??":
			f.Untracked = true
			f.Status = ChangeUntracked
		case strings.ContainsRune(xy, 'U') || xy == "AA" || xy == "DD":
			f.Status = ChangeConflict
		case xy[0] == 'R' || xy[1] == 'R':
			f.Status = ChangeRenamed
		case xy[0] == 'C' || xy[1] == 'C':
			f.Status = ChangeCopied
		case xy[0] == 'A':
			f.Status = ChangeAdded
		case xy[0] == 'D' || xy[1] == 'D':
			f.Status = ChangeDeleted
		default:
			f.Status = ChangeModified
		}
		files = append(files, f)
	}
	return files
}

func applyNumstat(files []ChangeFile, out string) {
	if out == "" {
		return
	}
	index := make(map[string]int, len(files))
	for i, f := range files {
		index[f.Path] = i
	}
	tokens := strings.Split(out, "\x00")
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if tok == "" {
			continue
		}
		parts := strings.SplitN(tok, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		addS, delS, path := parts[0], parts[1], parts[2]
		if path == "" {
			// Rename/copy record: <add>\t<del>\t\0<old>\0<new>\0
			if i+2 < len(tokens) {
				path = tokens[i+2]
				i += 2
			}
		}
		idx, ok := index[filepath.ToSlash(path)]
		if !ok {
			continue
		}
		if addS == "-" || delS == "-" {
			files[idx].Binary = true
			continue
		}
		if n, err := strconv.Atoi(addS); err == nil {
			files[idx].Added = n
		}
		if n, err := strconv.Atoi(delS); err == nil {
			files[idx].Deleted = n
		}
	}
}

func untrackedFileStats(abs string) (added int, binary, truncated bool) {
	f, err := os.Open(abs)
	if err != nil {
		return 0, false, false
	}
	defer f.Close()
	buf := make([]byte, maxUntrackedRead)
	n, _ := f.Read(buf)
	if n <= 0 {
		return 0, false, false
	}
	data := buf[:n]
	if bytes.IndexByte(data[:minInt(n, 8000)], 0) >= 0 || !isLikelyUTF8Text(data) {
		return 0, true, false
	}
	if int64(n) >= maxUntrackedRead {
		if st, err := f.Stat(); err == nil && st.Size() > int64(n) {
			truncated = true
		}
	}
	added = bytes.Count(data, []byte("\n"))
	if data[len(data)-1] != '\n' {
		added++
	}
	return added, false, truncated
}

func isLikelyUTF8Text(data []byte) bool {
	// Reject NUL/control-heavy binary chunks; keep valid UTF-8 text and slight BOM.
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return true
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// LoadChangeDiffs fills unified diff hunks for the given change files.
func LoadChangeDiffs(ctx context.Context, dir string, files []ChangeFile, opts ChangesOptions) ([]ChangeFile, error) {
	top, err := repoTopLevel(ctx, dir)
	if err != nil {
		return files, err
	}
	out := make([]ChangeFile, len(files))
	copy(out, files)
	for i := range out {
		f := &out[i]
		f.Hunks = nil
		f.TrailingGap = 0
		if f.Binary {
			continue
		}
		full := opts.FullFiles != nil && opts.FullFiles[f.Path]
		if f.Untracked {
			loadUntrackedDiff(top, f, full)
			continue
		}
		unified := 3
		if full {
			unified = 999999
		}
		args := []string{"diff", "HEAD", "--no-color", "--no-ext-diff", "--find-renames", "--find-copies", fmt.Sprintf("--unified=%d", unified), "--"}
		if f.OldPath != "" && filepath.ToSlash(f.OldPath) != filepath.ToSlash(f.Path) {
			args = append(args, f.OldPath, f.Path)
		} else {
			args = append(args, f.Path)
		}
		patch, cmdTruncated, err := runGitLimited(ctx, top, maxChangeDiffBytes, args...)
		if err != nil {
			return out, err
		}
		maxLines := maxChangeDiffLines
		if full {
			maxLines = maxFullDiffLines
		}
		hunks, parseTruncated := parseUnifiedDiffHunks(patch, maxLines)
		f.Hunks = hunks
		f.Truncated = f.Truncated || cmdTruncated || parseTruncated
		if !full {
			computeGaps(f, top)
		}
	}
	return out, nil
}

func loadUntrackedDiff(top string, f *ChangeFile, full bool) {
	abs := filepath.Join(top, filepath.FromSlash(f.Path))
	file, err := os.Open(abs)
	if err != nil {
		return
	}
	defer file.Close()
	limit := int64(maxChangeDiffBytes)
	buf := make([]byte, limit)
	n, _ := file.Read(buf)
	if n <= 0 {
		return
	}
	data := buf[:n]
	if bytes.IndexByte(data[:minInt(n, 8000)], 0) >= 0 {
		f.Binary = true
		return
	}
	if int64(n) >= limit {
		if st, err := file.Stat(); err == nil && st.Size() > int64(n) {
			f.Truncated = true
		}
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}
	maxLines := maxChangeDiffLines
	if full {
		maxLines = maxFullDiffLines
	}
	if len(rawLines) > maxLines {
		rawLines = rawLines[:maxLines]
		f.Truncated = true
	}
	hunk := DiffHunk{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: len(rawLines)}
	for idx, line := range rawLines {
		hunk.Lines = append(hunk.Lines, DiffLine{Kind: DiffAdd, NewNo: idx + 1, Text: line})
	}
	if len(rawLines) > 0 {
		f.Hunks = []DiffHunk{hunk}
	}
}

func parseUnifiedDiffHunks(patch string, maxLines int) ([]DiffHunk, bool) {
	var hunks []DiffHunk
	var cur *DiffHunk
	oldLine, newLine := 0, 0
	lineCount := 0
	truncated := false
	for _, raw := range strings.Split(patch, "\n") {
		if strings.HasPrefix(raw, "@@ ") {
			os, oc, ns, nc, ok := parseHunkHeader(raw)
			if !ok {
				cur = nil
				continue
			}
			hunks = append(hunks, DiffHunk{OldStart: os, OldCount: oc, NewStart: ns, NewCount: nc})
			cur = &hunks[len(hunks)-1]
			oldLine, newLine = os, ns
			continue
		}
		if cur == nil {
			continue
		}
		if strings.HasPrefix(raw, "\\") {
			continue
		}
		if raw == "" {
			// Trailing split artifact; ignore.
			continue
		}
		if lineCount >= maxLines {
			truncated = true
			break
		}
		prefix := raw[0]
		text := raw[1:]
		switch prefix {
		case ' ':
			cur.Lines = append(cur.Lines, DiffLine{Kind: DiffContext, OldNo: oldLine, NewNo: newLine, Text: text})
			oldLine++
			newLine++
			lineCount++
		case '-':
			cur.Lines = append(cur.Lines, DiffLine{Kind: DiffDel, OldNo: oldLine, Text: text})
			oldLine++
			lineCount++
		case '+':
			cur.Lines = append(cur.Lines, DiffLine{Kind: DiffAdd, NewNo: newLine, Text: text})
			newLine++
			lineCount++
		default:
			// Unexpected line outside hunk content; stop current hunk.
			cur = nil
		}
	}
	return hunks, truncated
}

func parseHunkHeader(line string) (oldStart, oldCount, newStart, newCount int, ok bool) {
	// @@ -a,b +c,d @@ optional section
	rest := strings.TrimPrefix(line, "@@ ")
	end := strings.Index(rest, " @@")
	if end < 0 {
		return 0, 0, 0, 0, false
	}
	fields := strings.Fields(rest[:end])
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "-") || !strings.HasPrefix(fields[1], "+") {
		return 0, 0, 0, 0, false
	}
	parseRange := func(s string) (start, count int, ok bool) {
		s = s[1:]
		if idx := strings.IndexByte(s, ','); idx >= 0 {
			a, err1 := strconv.Atoi(s[:idx])
			b, err2 := strconv.Atoi(s[idx+1:])
			if err1 != nil || err2 != nil {
				return 0, 0, false
			}
			return a, b, true
		}
		a, err := strconv.Atoi(s)
		if err != nil {
			return 0, 0, false
		}
		return a, 1, true
	}
	os, oc, ok1 := parseRange(fields[0])
	ns, nc, ok2 := parseRange(fields[1])
	if !ok1 || !ok2 {
		return 0, 0, 0, 0, false
	}
	return os, oc, ns, nc, true
}

func computeGaps(f *ChangeFile, top string) {
	if len(f.Hunks) == 0 {
		return
	}
	for i := range f.Hunks {
		h := &f.Hunks[i]
		if i == 0 {
			if h.OldStart > 1 {
				h.BeforeGap = h.OldStart - 1
			} else {
				h.BeforeGap = 0
			}
			continue
		}
		prev := f.Hunks[i-1]
		prevEnd := prev.OldStart + prev.OldCount
		if prev.OldCount == 0 {
			prevEnd++
		}
		gap := h.OldStart - prevEnd
		if gap < 0 {
			gap = 0
		}
		h.BeforeGap = gap
	}
	// Trailing unchanged lines in the new file.
	totalNew := countWorkingFileLines(top, f)
	if totalNew > 0 {
		last := f.Hunks[len(f.Hunks)-1]
		end := last.NewStart + last.NewCount - 1
		if end >= 0 && totalNew > end {
			f.TrailingGap = totalNew - end
		}
	}
}

func countWorkingFileLines(top string, f *ChangeFile) int {
	if f.Status == ChangeDeleted {
		return 0
	}
	abs := filepath.Join(top, filepath.FromSlash(f.Path))
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() || info.Size() > maxUntrackedRead {
		return 0
	}
	data, err := os.ReadFile(abs)
	if err != nil || len(data) == 0 {
		return 0
	}
	if bytes.IndexByte(data[:minInt(len(data), 8000)], 0) >= 0 {
		return 0
	}
	n := bytes.Count(data, []byte("\n"))
	if data[len(data)-1] != '\n' {
		n++
	}
	return n
}
