package docparse

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func newTestReader(t *testing.T) *Reader {
	t.Helper()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	appOpts := appresources.Options{
		Platform: "linux",
		HomeDir:  t.TempDir(),
		CacheDir: filepath.Join(t.TempDir(), "cache"),
	}
	reader := NewReader(reg, nil, appOpts)
	t.Cleanup(func() { _ = reader.Close() })
	return reader
}

func readLocalPath(t *testing.T, reader *Reader, path string, opts ReadOptions) ReadResult {
	t.Helper()
	res, err := reader.Read(context.Background(), provider.LocalHostID, path, opts)
	if err != nil {
		t.Fatalf("Read(%s): %v", filepath.Base(path), err)
	}
	if res.Metadata == nil {
		t.Fatalf("Read(%s): metadata is nil", filepath.Base(path))
	}
	if v, ok := res.Metadata["untrusted_content"]; !ok || v != true {
		t.Fatalf("Read(%s): untrusted_content = %v", filepath.Base(path), v)
	}
	if res.Metadata["source_host"] != string(provider.LocalHostID) {
		t.Fatalf("Read(%s): source_host = %v", filepath.Base(path), res.Metadata["source_host"])
	}
	return res
}

func TestReadTextLineSlicingAndByteBudget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	var sb strings.Builder
	for i := 1; i <= 100; i++ {
		sb.WriteString("line ")
		sb.WriteString(strconv.Itoa(i))
		sb.WriteString(" 中文内容\n")
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)

	res := readLocalPath(t, reader, path, ReadOptions{StartLine: 3, MaxLines: 2})
	if res.Kind != "text" {
		t.Fatalf("kind = %q, want text", res.Kind)
	}
	if res.ReturnedStartLine != 3 || res.ReturnedEndLine != 4 {
		t.Fatalf("line window = %d..%d, want 3..4", res.ReturnedStartLine, res.ReturnedEndLine)
	}
	if res.TotalLines != 100 {
		t.Fatalf("totalLines = %d, want 100", res.TotalLines)
	}
	if res.NextStartLine != 5 {
		t.Fatalf("nextStartLine = %d, want 5", res.NextStartLine)
	}
	if !res.Truncated {
		t.Fatal("expected Truncated=true when more lines remain")
	}
	lines := strings.Split(res.Text, "\n")
	if len(lines) != 2 {
		t.Fatalf("returned %d lines, want 2", len(lines))
	}
	if !strings.HasSuffix(lines[0], "中文内容") {
		t.Fatalf("line 1 = %q", lines[0])
	}

	// Byte budget must not split a multi-byte rune.
	byteRes := readLocalPath(t, reader, path, ReadOptions{StartLine: 1, MaxLines: 50, MaxBytes: 40})
	if strings.ToValidUTF8(byteRes.Text, "\uFFFD") != byteRes.Text {
		t.Fatalf("byte truncation produced invalid UTF-8: %q", byteRes.Text)
	}
	if len(byteRes.Text) > 40 {
		t.Fatalf("byte budget exceeded: %d > 40", len(byteRes.Text))
	}
	if !byteRes.Truncated {
		t.Fatal("expected Truncated=true after byte truncation")
	}
	if byteRes.NextStartLine < 2 {
		t.Fatalf("nextStartLine = %d, want > 1", byteRes.NextStartLine)
	}
}

func TestReadTextGBKDecoding(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gbk.txt")
	content := "第一行 中文测试\n第二行 你好世界\n"
	if err := os.WriteFile(path, writeGBK(t, content), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	if res.Kind != "text" {
		t.Fatalf("kind = %q", res.Kind)
	}
	if !strings.Contains(res.Text, "你好世界") {
		t.Fatalf("decoded text = %q, encoding=%s", res.Text, res.Encoding)
	}
	if res.Encoding != "GB18030" {
		t.Fatalf("encoding = %q, want GB18030", res.Encoding)
	}
}

func TestReadCSVMarkdownTableSlice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "people.csv")
	rows := []string{"Name,Role,City"}
	for i := 0; i < 30; i++ {
		rows = append(rows, "user"+strconv.Itoa(i)+",engineer,city"+strconv.Itoa(i))
	}
	if err := os.WriteFile(path, []byte(strings.Join(rows, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{RowOffset: 5, MaxRows: 3, MaxCols: 2})
	if res.Kind != "table" {
		t.Fatalf("kind = %q, want table", res.Kind)
	}
	if !strings.Contains(res.Text, "| Name | Role |") {
		t.Fatalf("missing header row:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "user5") {
		t.Fatalf("missing offset row user5:\n%s", res.Text)
	}
	if strings.Contains(res.Text, "City") {
		t.Fatalf("maxCols not honored:\n%s", res.Text)
	}
	if got := res.Metadata["returned_rows"]; got != 3 {
		t.Fatalf("returned_rows = %v, want 3", got)
	}
	if !res.Truncated {
		t.Fatal("expected Truncated=true for a partial window")
	}
}

func TestReadExcelSliceAndSheetMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sheet.xlsx")
	writeTestWorkbook(t, path)
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{MaxRows: 2, MaxCols: 2})
	if res.Kind != "table" {
		t.Fatalf("kind = %q, want table", res.Kind)
	}
	if !strings.Contains(res.Text, "| Region | Revenue |") {
		t.Fatalf("missing header:\n%s", res.Text)
	}
	if strings.Contains(res.Text, "Units") {
		t.Fatalf("maxCols=2 leaked a third column:\n%s", res.Text)
	}
	plain := strings.Join(toStrings(t, res.Metadata["sheets"]), ",")
	if plain != "Sales,Notes" {
		t.Fatalf("sheets metadata = %v (%T)", res.Metadata["sheets"], res.Metadata["sheets"])
	}
	if res.Metadata["sheet"] != "Sales" {
		t.Fatalf("selected sheet = %v", res.Metadata["sheet"])
	}
	if res.Metadata["total_rows"] == nil {
		t.Fatal("missing total_rows metadata")
	}

	res2 := readLocalPath(t, reader, path, ReadOptions{Sheet: "Notes", MaxRows: 5})
	if res2.Metadata["sheet"] != "Notes" {
		t.Fatalf("selected sheet = %v, want Notes", res2.Metadata["sheet"])
	}
	if !strings.Contains(res2.Text, "remark") {
		t.Fatalf("Notes sheet missing content:\n%s", res2.Text)
	}
}

func TestReadWordOutlineAndMarkdown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.docx")
	writeFixtureDocx(t, path)
	reader := newTestReader(t)

	outline := readLocalPath(t, reader, path, ReadOptions{Format: "outline"})
	if !strings.Contains(outline.Text, "# Introduction") || !strings.Contains(outline.Text, "## Details") {
		t.Fatalf("outline text:\n%s", outline.Text)
	}
	entries, ok := outline.Metadata["outline"].([]map[string]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("outline metadata = %v (%T)", outline.Metadata["outline"], outline.Metadata["outline"])
	}

	md := readLocalPath(t, reader, path, ReadOptions{})
	if md.Kind != "markdown" {
		t.Fatalf("kind = %q, want markdown", md.Kind)
	}
	for _, want := range []string{"# Introduction", "## Details", "- First bullet", "| Key | Value |"} {
		if !strings.Contains(md.Text, want) {
			t.Errorf("markdown missing %q:\n%s", want, md.Text)
		}
	}
}

func TestReadPDFFlateToUnicodeCJK(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cjk.pdf")
	pdf := buildFlateCJKPDF(t, []pdfFixturePage{
		{lines: []string{"Quarterly Report", "Revenue grew strongly."}, cjk: []rune("季度报告")},
		{lines: []string{"Appendix", "Second page body."}, cjk: []rune("附录内容")},
	})
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)

	res := readLocalPath(t, reader, path, ReadOptions{})
	if res.Kind != "pdf" {
		t.Fatalf("kind = %q, want pdf", res.Kind)
	}
	if res.Metadata["page_count"] != 2 {
		t.Fatalf("page_count = %v, want 2", res.Metadata["page_count"])
	}
	// Default page window spans PageStart..PageStart+9, so both pages render.
	for _, want := range []string{"Quarterly Report", "Revenue grew strongly.", "季度报告", "Appendix", "附录内容"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("PDF text missing %q:\n%s", want, res.Text)
		}
	}
	if res.Metadata["returned_pages"] != 2 {
		t.Fatalf("returned_pages = %v, want 2", res.Metadata["returned_pages"])
	}

	page2 := readLocalPath(t, reader, path, ReadOptions{PageStart: 2, PageEnd: 2})
	if !strings.Contains(page2.Text, "附录内容") {
		t.Fatalf("page 2 CJK text missing:\n%s", page2.Text)
	}
	if strings.Contains(page2.Text, "Quarterly Report") {
		t.Fatalf("page 1 text leaked into page 2:\n%s", page2.Text)
	}
	if page2.Metadata["returned_pages"] != 1 {
		t.Fatalf("returned_pages = %v", page2.Metadata["returned_pages"])
	}
}

func TestReadPDFTextOperators(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ops.pdf")
	raw := "BT\n/F1 12 Tf\n72 720 Td\n(Hello) Tj\n[(World) -400 (Again)] TJ\n0 -16 Td\n(Next line) '\n14 2 (Quoted) \"\nET\n"
	if err := os.WriteFile(path, buildRawContentPDF(t, raw), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	for _, want := range []string{"Hello", "World", "Again", "Next line", "Quoted"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("operator extraction missing %q:\n%s", want, res.Text)
		}
	}
	// A negative TJ kerning must not glue words together.
	if strings.Contains(res.Text, "WorldAgain") {
		t.Errorf("TJ kerning produced glued text:\n%s", res.Text)
	}
	if !strings.Contains(res.Text, "\n") {
		t.Errorf("expected newline between Td-separated lines:\n%q", res.Text)
	}
}

func TestReadPDFHexStringUTF16BOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bom.pdf")
	// FEFF 4E2D 6587 = "中文" as a UTF-16BE string with BOM.
	raw := "BT\n/F1 12 Tf\n72 720 Td\n<FEFF4E2D6587> Tj\nET\n"
	if err := os.WriteFile(path, buildRawContentPDF(t, raw), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	if !strings.Contains(res.Text, "中文") {
		t.Fatalf("UTF-16BE BOM string not decoded:\n%q", res.Text)
	}
}

func TestReadPDFXrefStreamCompressedText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stream.pdf")
	pdf := buildXrefStreamPDF(t, "Compressed xref stream page")
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	if res.Kind != "pdf" {
		t.Fatalf("kind = %q", res.Kind)
	}
	if res.Metadata["page_count"] != 1 {
		t.Fatalf("page_count = %v, want 1", res.Metadata["page_count"])
	}
	if !strings.Contains(res.Text, "Compressed xref stream page") {
		t.Fatalf("xref-stream PDF text missing:\n%s", res.Text)
	}
}

func TestReadPDFWithoutTextReportsGracefully(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scan.pdf")
	pdf := buildFlateCJKPDF(t, []pdfFixturePage{{lines: nil}})
	if err := os.WriteFile(path, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	if res.Kind != "pdf" {
		t.Fatalf("kind = %q", res.Kind)
	}
	if res.Text != "" {
		t.Fatalf("expected empty text, got %q", res.Text)
	}
	if note, _ := res.Metadata["note"].(string); !strings.Contains(note, "scanned") {
		t.Fatalf("missing scanned-image note: %v", res.Metadata["note"])
	}
}

func TestReadImageDownscalesUnderBudget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.jpg")
	writeLargeJPEG(t, path, 2400, 1600)
	reader := newTestReader(t)

	low := readLocalPath(t, reader, path, ReadOptions{})
	if low.Kind != "image" {
		t.Fatalf("kind = %q, want image", low.Kind)
	}
	if low.ImageMime != "image/jpeg" {
		t.Fatalf("imageMime = %q", low.ImageMime)
	}
	if len(low.ImageData) > imageLowMaxBytes {
		t.Fatalf("low budget exceeded: %d > %d", len(low.ImageData), imageLowMaxBytes)
	}
	if maxInt(low.Width, low.Height) > imageLowMaxSide {
		t.Fatalf("low long edge = %d > %d", maxInt(low.Width, low.Height), imageLowMaxSide)
	}
	if low.OrigWidth != 2400 || low.OrigHeight != 1600 {
		t.Fatalf("orig size = %dx%d", low.OrigWidth, low.OrigHeight)
	}
	if !low.Truncated {
		t.Fatal("expected Truncated=true when downscaled")
	}
	if _, _, err := decodeImageBytes(low.ImageData); err != nil {
		t.Fatalf("downscaled JPEG not decodable: %v", err)
	}

	high := readLocalPath(t, reader, path, ReadOptions{ImageDetail: "high"})
	if len(high.ImageData) > imageHighMaxBytes {
		t.Fatalf("high budget exceeded: %d > %d", len(high.ImageData), imageHighMaxBytes)
	}
	if maxInt(high.Width, high.Height) > imageHighMaxSide {
		t.Fatalf("high long edge = %d > %d", maxInt(high.Width, high.Height), imageHighMaxSide)
	}
	if high.Width <= low.Width {
		t.Fatalf("high detail width %d should exceed low detail width %d", high.Width, low.Width)
	}
}

func TestReadPNGImageDownscale(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "alpha.png")
	writePNG(t, path, 1200, 800)
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{ImageDetail: "low"})
	if res.Kind != "image" {
		t.Fatalf("kind = %q", res.Kind)
	}
	if res.Metadata["source_image_format"] != "png" {
		t.Fatalf("source format = %v", res.Metadata["source_image_format"])
	}
	if _, _, err := decodeImageBytes(res.ImageData); err != nil {
		t.Fatalf("encoded image invalid: %v", err)
	}
}

// countingProvider fails when OpenRead is called, proving cloud-only entries
// short-circuit.
type countingProvider struct {
	openCalls atomic.Int32
	cloudOnly map[string]bool
}

func (c *countingProvider) HostID() provider.HostID { return "fake-cloud" }
func (c *countingProvider) DisplayName() string     { return "Fake Cloud" }
func (c *countingProvider) Kind() string            { return "daemon" }
func (c *countingProvider) HomeDir() string         { return "/" }
func (c *countingProvider) Online() bool            { return true }
func (c *countingProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (c *countingProvider) ListDir(ctx context.Context, path string) ([]provider.Entry, error) {
	return nil, nil
}
func (c *countingProvider) Stat(ctx context.Context, path string) (provider.Entry, error) {
	state := provider.CloudNone
	if c.cloudOnly[path] {
		state = provider.CloudOnly
	}
	return provider.Entry{
		HostID:   c.HostID(),
		Path:     path,
		Name:     filepath.Base(path),
		Ext:      filepath.Ext(path),
		Size:     1234,
		ModTime:  time.Unix(1700000000, 0),
		MimeType: "application/octet-stream",
		Extras:   provider.NewEntryExtras(provider.EntryExtras{CloudState: state}),
	}, nil
}
func (c *countingProvider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	c.openCalls.Add(1)
	return io.NopCloser(strings.NewReader("should not be read")), 17, nil
}
func (c *countingProvider) WriteFile(ctx context.Context, path string, r io.Reader, mod time.Time) error {
	return provider.ErrUnsupported
}
func (c *countingProvider) Mkdir(ctx context.Context, path string) error {
	return provider.ErrUnsupported
}
func (c *countingProvider) Rename(ctx context.Context, oldPath, newPath string) error {
	return provider.ErrUnsupported
}
func (c *countingProvider) Copy(ctx context.Context, srcPath, dstPath string) error {
	return provider.ErrUnsupported
}
func (c *countingProvider) MoveToTrash(ctx context.Context, path string) (string, error) {
	return "", provider.ErrUnsupported
}
func (c *countingProvider) DeletePermanent(ctx context.Context, path string) error {
	return provider.ErrUnsupported
}

func TestReadCloudOnlyShortCircuitsWithoutOpenRead(t *testing.T) {
	fake := &countingProvider{cloudOnly: map[string]bool{"/cloud/doc.pdf": true}}
	reg := provider.NewRegistry()
	reg.Register(fake)
	reader := NewReader(reg, nil, appresources.Options{})
	defer reader.Close()

	res, err := reader.Read(context.Background(), fake.HostID(), "/cloud/doc.pdf", ReadOptions{})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if res.Kind != "cloud_only" {
		t.Fatalf("kind = %q, want cloud_only", res.Kind)
	}
	if res.TotalBytes != 1234 {
		t.Fatalf("totalBytes = %d", res.TotalBytes)
	}
	if got := fake.openCalls.Load(); got != 0 {
		t.Fatalf("OpenRead was called %d times for a cloud-only file", got)
	}
	if res.Metadata["untrusted_content"] != true {
		t.Fatalf("missing untrusted_content: %v", res.Metadata)
	}
}

func TestReadUnknownBinaryNeverDumpsBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "payload.txt")
	raw := append([]byte("header"), make([]byte, 256)...)
	for i := 8; i < len(raw); i++ {
		raw[i] = byte(i)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, path, ReadOptions{})
	if res.Kind != "binary" {
		t.Fatalf("kind = %q, want binary", res.Kind)
	}
	if res.Text != "" {
		t.Fatalf("binary result leaked text: %q", res.Text)
	}
	if res.TotalBytes != int64(len(raw)) {
		t.Fatalf("totalBytes = %d, want %d", res.TotalBytes, len(raw))
	}
}

func TestReadArchiveInnerMember(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bundle.zip")
	pngPath := filepath.Join(dir, "tmp.png")
	writePNG(t, pngPath, 40, 30)
	pngBytes, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("docs/readme.md")
	_, _ = w.Write([]byte("# Readme\n\nThis is inside the archive.\n"))
	wi, _ := zw.Create("img/pic.png")
	_, _ = wi.Write(pngBytes)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)

	md := readLocalPath(t, reader, zipPath, ReadOptions{ArchiveMember: "docs/readme.md"})
	if md.Kind != "markdown" {
		t.Fatalf("kind = %q, want markdown", md.Kind)
	}
	if !strings.Contains(md.Text, "inside the archive") {
		t.Fatalf("member text = %q", md.Text)
	}
	if md.Metadata["archive_member"] != "docs/readme.md" {
		t.Fatalf("archive_member metadata = %v", md.Metadata["archive_member"])
	}

	img := readLocalPath(t, reader, zipPath, ReadOptions{ArchiveMember: "img/pic.png"})
	if img.Kind != "image" {
		t.Fatalf("image member kind = %q", img.Kind)
	}
	if len(img.ImageData) == 0 {
		t.Fatal("image member returned no data")
	}
}

func TestReadArchiveSummaryListsEntries(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "summary.zip")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	_, _ = w.Write([]byte("hello"))
	w2, _ := zw.Create("b/c.txt")
	_, _ = w2.Write([]byte("world"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := newTestReader(t)
	res := readLocalPath(t, reader, zipPath, ReadOptions{})
	if !strings.Contains(res.Text, "a.txt") || !strings.Contains(res.Text, "b/c.txt") {
		t.Fatalf("archive summary text:\n%s", res.Text)
	}
	if res.Metadata["total_files"] != 2 {
		t.Fatalf("total_files = %v", res.Metadata["total_files"])
	}
}

func TestReadOptionsClamping(t *testing.T) {
	opts := ReadOptions{
		StartLine: -5,
		MaxLines:  99999,
		MaxBytes:  999999,
		MaxRows:   9999,
		MaxCols:   9999,
		PageStart: 5,
		PageEnd:   100,
	}.normalized()
	if opts.StartLine != 1 {
		t.Errorf("StartLine = %d", opts.StartLine)
	}
	if opts.MaxLines != hardMaxLines {
		t.Errorf("MaxLines = %d", opts.MaxLines)
	}
	if opts.MaxBytes != hardMaxBytes {
		t.Errorf("MaxBytes = %d", opts.MaxBytes)
	}
	if opts.MaxRows != hardMaxRows || opts.MaxCols != hardMaxCols {
		t.Errorf("rows/cols = %d/%d", opts.MaxRows, opts.MaxCols)
	}
	if opts.PageEnd-opts.PageStart+1 != hardPageSpan {
		t.Errorf("page span = %d..%d", opts.PageStart, opts.PageEnd)
	}
	if opts.ImageDetail != "low" {
		t.Errorf("ImageDetail = %q", opts.ImageDetail)
	}

	defaults := ReadOptions{}.normalized()
	if defaults.MaxLines != defaultMaxLines || defaults.MaxBytes != defaultMaxBytes ||
		defaults.MaxRows != defaultMaxRows || defaults.MaxCols != defaultMaxCols ||
		defaults.PageStart != 1 || defaults.PageEnd != defaultPageSpan {
		t.Errorf("defaults = %+v", defaults)
	}
}

func toStrings(t *testing.T, v any) []string {
	t.Helper()
	switch vv := v.(type) {
	case []string:
		return vv
	case []any:
		out := make([]string, 0, len(vv))
		for _, item := range vv {
			s, ok := item.(string)
			if !ok {
				t.Fatalf("non-string sheet entry: %T", item)
			}
			out = append(out, s)
		}
		return out
	default:
		t.Fatalf("unexpected sheet metadata type %T", v)
		return nil
	}
}

func TestReaderCloseWithoutCacheIsNoop(t *testing.T) {
	r := NewReader(provider.NewRegistry(), nil, appresources.Options{})
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close (second): %v", err)
	}
}

// writeTestWorkbook builds a two-sheet .xlsx by hand-writing the OOXML parts.
func writeTestWorkbook(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>
  <Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
  <Override PartName="/xl/worksheets/sheet2.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Sales" sheetId="1" r:id="rId1"/>
    <sheet name="Notes" sheetId="2" r:id="rId2"/>
  </sheets>
</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet2.xml"/>
</Relationships>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
  <row r="1"><c r="A1" t="inlineStr"><is><t>Region</t></is></c><c r="B1" t="inlineStr"><is><t>Revenue</t></is></c><c r="C1" t="inlineStr"><is><t>Units</t></is></c></row>
  <row r="2"><c r="A2" t="inlineStr"><is><t>North</t></is></c><c r="B2"><v>1200</v></c><c r="C2"><v>12</v></c></row>
  <row r="3"><c r="A3" t="inlineStr"><is><t>South</t></is></c><c r="B3"><v>900</v></c><c r="C3"><v>9</v></c></row>
  <row r="4"><c r="A4" t="inlineStr"><is><t>East</t></is></c><c r="B4"><v>1500</v></c><c r="C4"><v>15</v></c></row>
</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
  <row r="1"><c r="A1" t="inlineStr"><is><t>remark</t></is></c></row>
  <row r="2"><c r="A2" t="inlineStr"><is><t>all good</t></is></c></row>
</sheetData></worksheet>`,
	}
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}
