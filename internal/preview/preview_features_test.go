package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/creatorKoo/zipcrypt"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestStaticSharedAssetsAndCookieAuth(t *testing.T) {
	tmp := t.TempDir()
	mdPath := filepath.Join(tmp, "data.xlsx")
	_ = os.WriteFile(mdPath, []byte("PK\x03\x04dummy"), 0o644)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	// Static shared SDK, theme CSS, and vendored JS must load with 200 without query nonce.
	for _, p := range []string{
		"/shared/sdk.js",
		"/shared/vendor/marked.min.js",
		"/shared/vendor/hljs/highlight.min.js",
		"/shared/vendor/pdfjs/pdf.min.js",
		"/shared/vendor/codemirror/sonar-codemirror.js",
		"/shared/vendor/codemirror/sonar-edit.js",
	} {
		resp, err := http.Get(mgr.BaseURL() + p)
		if err != nil {
			t.Fatalf("GET %s failed: %v", p, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d", p, resp.StatusCode)
		}
	}
	resp, err := http.Get(mgr.BaseURL() + "/shared/theme.css?theme=dark")
	if err != nil {
		t.Fatal(err)
	}
	themeCSS, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(themeCSS, []byte(".sonar-input, textarea.editor { caret-color: var(--accent-info); }")) {
		t.Fatalf("shared theme CSS does not style input carets")
	}

	// Removed Markdown WYSIWYG assets must no longer be bundled or served.
	for _, p := range []string{
		"/shared/vendor/wysiwyg/sonar-wysiwyg.js",
		"/shared/vendor/katex/katex.min.js",
	} {
		resp, err := http.Get(mgr.BaseURL() + p)
		if err != nil {
			t.Fatalf("GET %s failed: %v", p, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404 for removed WebView asset", p, resp.StatusCode)
		}
	}
	// The Markdown manifest remains for plugin resolution, but its old HTML
	// entry no longer exists: unauthenticated requests still hit the nonce gate.
	resp, err = http.Get(mgr.BaseURL() + "/plugins/sonar.markdown/index.html")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("removed markdown entry = %d, want 403 or 404", resp.StatusCode)
	}

	// The CSV table manifest remains for format matching, but its old HTML entry
	// no longer exists; unauthenticated requests still hit the nonce gate.
	resp, err = http.Get(mgr.BaseURL() + "/plugins/sonar.table/index.html")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("removed table entry = %d, want 403 or 404", resp.StatusCode)
	}

	// Plugin entry without nonce must be rejected; with nonce must return 200 + sonar_nonce cookie.
	resp, err = http.Get(mgr.BaseURL() + "/plugins/sonar.excel/index.html")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for plugin HTML without nonce, got %d", resp.StatusCode)
	}

	ent, _ := reg.Local().Stat(context.Background(), mdPath)
	plan := mgr.Resolve(ent)
	resp, err = http.Get(plan.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for authorized plugin URL, got %d", resp.StatusCode)
	}
	foundCookie := false
	for _, ck := range resp.Cookies() {
		if ck.Name == "sonar_nonce" && ck.Value == mgr.sessionNonce && ck.HttpOnly {
			foundCookie = true
		}
	}
	if !foundCookie {
		t.Fatalf("expected HttpOnly sonar_nonce cookie on authorized plugin entry")
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "worker-src 'self' blob:") || !strings.Contains(csp, "font-src 'self' data:") {
		t.Fatalf("unexpected CSP header: %q", csp)
	}
}

func TestPluginRoutingAndUnsupportedFallback(t *testing.T) {
	tmp := t.TempDir()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	cases := []struct {
		name     string
		content  []byte
		wantKind Kind
		wantID   string
		editable bool
	}{
		{"readme.md", []byte("# hi"), KindWebView, "sonar.markdown", true},
		{"main.go", []byte("package main\n"), KindWebView, "sonar.code", true},
		{"Dockerfile", []byte("FROM scratch\n"), KindWebView, "sonar.code", true},
		{"config.json", []byte(`{"a":1}`), KindWebView, "sonar.json", true},
		{"data.csv", []byte("a,b\n1,2\n"), KindWebView, "sonar.table", false},
		{"sheet.xlsx", []byte("PK\x03\x04dummy"), KindWebView, "sonar.excel", false},
		{"legacy.xls", []byte{0xD0, 0xCF, 0x11, 0xE0}, KindWebView, "sonar.excel", false},
		{"report.pdf", []byte("%PDF-1.4\n"), KindWebView, "sonar.pdf", false},
		{"bundle.zip", []byte("PK\x03\x04dummy"), KindWebView, "sonar.archive", false},
		{"backup.tar.zst", []byte{0x28, 0xB5, 0x2F, 0xFD}, KindWebView, "sonar.archive", false},
		{"pack.7z", []byte("7z\xBC\xAF\x27\x1C"), KindWebView, "sonar.archive", false},
		{"pack.rar", []byte("Rar!\x1A\x07\x00"), KindWebView, "sonar.archive", false},
		{"photo.png", []byte{0x89, 'P', 'N', 'G'}, KindNative, "", false},
		{"clip.mp4", []byte("\x00\x00\x00\x18ftypmp42"), KindNativeVideo, "native.video", false},
		{"song.mp3", []byte("ID3"), KindNativeAudio, "native.audio", false},
		{"anim.gif", []byte("GIF89a"), KindNative, "", false},
		{"logo.svg", []byte("<svg></svg>"), KindNative, "", false},
		// Unsupported files must fall back to KindNative (default file metadata view)
		{"installer.dmg", []byte{0x00, 0x01, 0x02, 0x03, 0x04}, KindNative, "", false},
		{"document.docx", []byte("PK\x03\x04not-a-zip-archive"), KindWebView, "sonar.word", false},
		{"macro.docm", []byte("PK\x03\x04not-a-zip-archive"), KindWebView, "sonar.word", false},
		{"template.dotx", []byte("PK\x03\x04not-a-zip-archive"), KindWebView, "sonar.word", false},
		{"legacy.doc", []byte{0xD0, 0xCF, 0x11, 0xE0}, KindNative, "", false},
		{"blob.bin", []byte{0x00, 0xFF, 0xFE, 0x00}, KindNative, "", false},
	}

	for _, tc := range cases {
		fp := filepath.Join(tmp, tc.name)
		if err := os.WriteFile(fp, tc.content, 0o644); err != nil {
			t.Fatal(err)
		}
		ent, err := reg.Local().Stat(context.Background(), fp)
		if err != nil {
			t.Fatal(err)
		}
		plan := mgr.Resolve(ent)
		if plan.Kind != tc.wantKind || plan.PluginID != tc.wantID || plan.Editable != tc.editable {
			t.Errorf("%s: got kind=%v id=%q editable=%v, want kind=%v id=%q editable=%v",
				tc.name, plan.Kind, plan.PluginID, plan.Editable, tc.wantKind, tc.wantID, tc.editable)
		}
	}
}

func TestEncodingDetectionAndChunkedFileText(t *testing.T) {
	// 1. GB18030 Chinese decoding
	gbkBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("你好，世界！第一列,第二列"))
	if err != nil {
		t.Fatal(err)
	}
	dec := DecodeTextBytes(gbkBytes, false)
	if dec.Encoding != "GB18030" || dec.Text != "你好，世界！第一列,第二列" || dec.IsBinary {
		t.Fatalf("unexpected GB18030 decode: %+v", dec)
	}

	// 2. Truncated multi-byte UTF-8 boundary must not emit broken trailing bytes
	utf8Str := "中文测试ABC你好"
	cut := []byte(utf8Str)[:5] // mid-character inside '文'
	decCut := DecodeTextBytes(cut, true)
	if decCut.Encoding != "UTF-8" || decCut.Text != "中" {
		t.Fatalf("expected clean UTF-8 boundary trim to '中', got %+v", decCut)
	}

	// 3. Binary detection
	decBin := DecodeTextBytes([]byte{0x89, 0x50, 0x4E, 0x47, 0x00, 0x00, 0x01}, false)
	if !decBin.IsBinary || !strings.Contains(decBin.Text, "89 50 4e 47") {
		t.Fatalf("expected binary hex dump, got %+v", decBin)
	}

	// 4. HTTP /api/file/text endpoint
	tmp := t.TempDir()
	fp := filepath.Join(tmp, "gbk.txt")
	_ = os.WriteFile(fp, gbkBytes, 0o644)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, _ := NewManager(reg, "", nil, "dark")
	defer mgr.Close()

	ent, _ := reg.Local().Stat(context.Background(), fp)
	plan := mgr.Resolve(ent)
	resp, err := http.Get(mgr.BaseURL() + "/api/file/text?nonce=" + mgr.sessionNonce + "&file=" + plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body struct {
		Text     string `json:"text"`
		Encoding string `json:"encoding"`
		IsBinary bool   `json:"isBinary"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Encoding != "GB18030" || body.Text != "你好，世界！第一列,第二列" || body.IsBinary {
		t.Fatalf("unexpected /api/file/text response: %+v", body)
	}
}

func TestCSVParseRFC4180DelimiterAndGBK(t *testing.T) {
	// Quoted commas, escaped quotes, embedded newline
	raw := "Name,Note,Amount\n\"Alice, Jr.\",\"Line1\nLine2 with \"\"quotes\"\"\",100\nBob,Simple,200\n"
	res := ParseCSVBytes([]byte(raw), int64(len(raw)), 0, false)
	if res.Delimiter != "," || len(res.Headers) != 3 || res.TotalRows != 2 {
		t.Fatalf("unexpected CSV result: %+v", res)
	}
	if res.Rows[0][0] != "Alice, Jr." || res.Rows[0][1] != "Line1\nLine2 with \"quotes\"" {
		t.Fatalf("RFC 4180 parsing mismatch: %#v", res.Rows[0])
	}

	// Semicolon auto-detection + GBK Chinese
	semi := "姓名;城市;备注\n张三;北京;测试\n李四;上海;数据\n"
	gbkSemi, _ := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(semi))
	resSemi := ParseCSVBytes(gbkSemi, int64(len(gbkSemi)), 0, false)
	if resSemi.Delimiter != ";" || resSemi.Encoding != "GB18030" || resSemi.Headers[0] != "姓名" || resSemi.Rows[1][1] != "上海" {
		t.Fatalf("unexpected semicolon GBK CSV: %+v", resSemi)
	}
}

func TestExcelMultiSheetMergedCellsPagingSortAndFilter(t *testing.T) {
	tmp := t.TempDir()
	xlsxPath := filepath.Join(tmp, "sales.xlsx")

	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Summary")
	_ = f.SetCellValue("Summary", "A1", "Title")
	_ = f.MergeCell("Summary", "A1", "C1")
	_ = f.SetCellValue("Summary", "A2", "Item")
	_ = f.SetCellValue("Summary", "B2", "Qty")
	_ = f.SetCellValue("Summary", "C2", "Price")
	_ = f.SetCellValue("Summary", "A3", "Apple")
	_ = f.SetCellValue("Summary", "B3", 20)
	_ = f.SetCellValue("Summary", "C3", 3.5)
	_ = f.SetCellValue("Summary", "A4", "Banana")
	_ = f.SetCellValue("Summary", "B4", 5)
	_ = f.SetCellValue("Summary", "C4", 1.2)
	_, _ = f.NewSheet("Details")
	_ = f.SetCellValue("Details", "A1", "Note")
	_ = f.SetCellValue("Details", "A2", "中文工作表内容")
	if err := f.SaveAs(xlsxPath); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, _ := NewManager(reg, "", nil, "dark")
	defer mgr.Close()

	ent, _ := reg.Local().Stat(context.Background(), xlsxPath)
	plan := mgr.Resolve(ent)

	// 1. Meta endpoint
	resp, err := http.Get(mgr.BaseURL() + "/api/excel/meta?nonce=" + mgr.sessionNonce + "&file=" + plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	var meta ExcelMetaResponse
	_ = json.NewDecoder(resp.Body).Decode(&meta)
	resp.Body.Close()
	if meta.Format != "xlsx" || len(meta.Sheets) != 2 || meta.Sheets[0].Name != "Summary" || meta.Sheets[1].Name != "Details" {
		t.Fatalf("unexpected excel meta: %+v", meta)
	}

	// 2. Sheet page with merges
	resp, err = http.Get(mgr.BaseURL() + "/api/excel/sheet?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&sheet=Summary&offset=0&limit=10")
	if err != nil {
		t.Fatal(err)
	}
	var page ExcelSheetPageResponse
	_ = json.NewDecoder(resp.Body).Decode(&page)
	resp.Body.Close()
	if page.TotalRows != 4 || page.ColCount != 3 || len(page.Merges) != 1 {
		t.Fatalf("unexpected excel page: %+v", page)
	}
	if page.Merges[0] != (ExcelMergeSpan{StartRow: 0, StartCol: 0, EndRow: 0, EndCol: 2}) {
		t.Fatalf("unexpected merge span: %+v", page.Merges[0])
	}

	// 3. Filter & sort on Summary
	resp, err = http.Get(mgr.BaseURL() + "/api/excel/sheet?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&sheet=Summary&q=banana&freezeHeader=1")
	if err != nil {
		t.Fatal(err)
	}
	var filtered ExcelSheetPageResponse
	_ = json.NewDecoder(resp.Body).Decode(&filtered)
	resp.Body.Close()
	if filtered.TotalRows != 2 || filtered.Rows[1][0] != "Banana" {
		t.Fatalf("unexpected filtered excel page: %+v", filtered)
	}

	// 4. Second sheet UTF-8 content
	resp, err = http.Get(mgr.BaseURL() + "/api/excel/sheet?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&sheet=Details")
	if err != nil {
		t.Fatal(err)
	}
	var det ExcelSheetPageResponse
	_ = json.NewDecoder(resp.Body).Decode(&det)
	resp.Body.Close()
	if det.TotalRows != 2 || det.Rows[1][0] != "中文工作表内容" {
		t.Fatalf("unexpected Details sheet: %+v", det)
	}
}

func TestArchiveMultiFormatExtractAndZipSlipGuard(t *testing.T) {
	tmp := t.TempDir()

	// 1. Single .gz file support
	gzPath := filepath.Join(tmp, "app.log.gz")
	{
		f, _ := os.Create(gzPath)
		gw := gzip.NewWriter(f)
		_, _ = gw.Write([]byte("line1\nline2\n"))
		_ = gw.Close()
		_ = f.Close()
	}
	gzRes, err := InspectArchive(gzPath, "app.log.gz")
	if err != nil || gzRes.Format != "gz" || len(gzRes.Entries) != 1 || gzRes.Entries[0].Path != "app.log" {
		t.Fatalf("unexpected .gz inspect: %+v err=%v", gzRes, err)
	}
	gzPrev, err := PreviewArchiveEntry(gzPath, "app.log.gz", "app.log")
	if err != nil || gzPrev.Text != "line1\nline2\n" {
		t.Fatalf("unexpected .gz preview: %+v err=%v", gzPrev, err)
	}

	// 2. .tar.zst and .tar.xz support
	makeTar := func() []byte {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		data := []byte("# Readme inside tar\n")
		_ = tw.WriteHeader(&tar.Header{Name: "docs/README.md", Mode: 0o644, Size: int64(len(data))})
		_, _ = tw.Write(data)
		_ = tw.Close()
		return buf.Bytes()
	}
	tarBytes := makeTar()

	zstPath := filepath.Join(tmp, "pkg.tar.zst")
	{
		f, _ := os.Create(zstPath)
		zw, _ := zstd.NewWriter(f)
		_, _ = zw.Write(tarBytes)
		_ = zw.Close()
		_ = f.Close()
	}
	zstRes, err := InspectArchive(zstPath, "pkg.tar.zst")
	if err != nil || zstRes.Format != "tar.zst" || zstRes.TotalFiles != 1 {
		t.Fatalf("unexpected .tar.zst inspect: %+v err=%v", zstRes, err)
	}
	zstPrev, err := PreviewArchiveEntry(zstPath, "pkg.tar.zst", "docs/README.md")
	if err != nil || zstPrev.Kind != "markdown" || !strings.Contains(zstPrev.Text, "Readme inside tar") {
		t.Fatalf("unexpected .tar.zst preview: %+v err=%v", zstPrev, err)
	}

	xzPath := filepath.Join(tmp, "pkg.tar.xz")
	{
		f, _ := os.Create(xzPath)
		xw, _ := xz.NewWriter(f)
		_, _ = xw.Write(tarBytes)
		_ = xw.Close()
		_ = f.Close()
	}
	xzRes, err := InspectArchive(xzPath, "pkg.tar.xz")
	if err != nil || xzRes.Format != "tar.xz" || xzRes.TotalFiles != 1 {
		t.Fatalf("unexpected .tar.xz inspect: %+v err=%v", xzRes, err)
	}

	// 3. Extract + sibling collision numbering
	extractDir1 := ResolveSiblingExtractDir(zstPath)
	exRes, err := ExtractArchive(zstPath, "pkg.tar.zst", "", extractDir1)
	if err != nil || exRes.ExtractedFiles != 1 {
		t.Fatalf("extract failed: %+v err=%v", exRes, err)
	}
	if got, err := os.ReadFile(filepath.Join(extractDir1, "docs", "README.md")); err != nil || string(got) != "# Readme inside tar\n" {
		t.Fatalf("extracted content mismatch: %q err=%v", string(got), err)
	}
	extractDir2 := ResolveSiblingExtractDir(zstPath)
	if filepath.Base(extractDir2) != "pkg (1)" {
		t.Fatalf("expected auto-numbered sibling dir 'pkg (1)', got %q", extractDir2)
	}

	// 4. Zip-Slip attack MUST be rejected
	evilZip := filepath.Join(tmp, "evil.zip")
	{
		f, _ := os.Create(evilZip)
		zw := zip.NewWriter(f)
		w, _ := zw.Create("../../escaped.txt")
		_, _ = w.Write([]byte("pwned"))
		_ = zw.Close()
		_ = f.Close()
	}
	if _, err := ExtractArchive(evilZip, "evil.zip", "", filepath.Join(tmp, "safe-out")); err == nil {
		t.Fatalf("expected Zip-Slip traversal extraction to fail")
	}
}

func TestEncryptedZipExtractionRequiresCorrectPassword(t *testing.T) {
	for _, method := range []zipcrypt.Method{zipcrypt.ZipCrypto, zipcrypt.AES256} {
		t.Run(method.String(), func(t *testing.T) {
			var archive bytes.Buffer
			writer := zipcrypt.NewWriter(&archive)
			for name, content := range map[string]string{
				"docs/readme.txt": "encrypted archive",
				"docs/other.txt":  "other file",
			} {
				entry, err := writer.CreateWith(
					&zip.FileHeader{Name: name, Method: zip.Deflate},
					zipcrypt.Options{Method: method, Password: "correct"},
				)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := io.WriteString(entry, content); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}

			archivePath := filepath.Join(t.TempDir(), "encrypted.zip")
			if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}

			stage := t.TempDir()
			if _, err := extractArchive(archivePath, "encrypted.zip", "", stage, nil); !errors.Is(err, ErrArchiveEncrypted) {
				t.Fatalf("missing password: got %v", err)
			}
			stage = t.TempDir()
			wrong := "wrong"
			if _, err := extractArchive(archivePath, "encrypted.zip", "", stage, &wrong); !errors.Is(err, errArchivePasswordInvalid) {
				t.Fatalf("wrong password: got %v", err)
			}
			if entries, err := os.ReadDir(stage); err != nil || len(entries) != 0 {
				t.Fatalf("wrong password wrote staged files: entries=%v err=%v", entries, err)
			}

			stage = t.TempDir()
			correct := "correct"
			result, err := extractArchive(archivePath, "encrypted.zip", "docs/readme.txt", stage, &correct)
			if err != nil || result.ExtractedFiles != 1 {
				t.Fatalf("correct password: result=%+v err=%v", result, err)
			}
			got, err := os.ReadFile(filepath.Join(stage, "readme.txt"))
			if err != nil || string(got) != "encrypted archive" {
				t.Fatalf("extracted content=%q err=%v", got, err)
			}
			if _, err := os.Stat(filepath.Join(stage, "other.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("single-file extraction emitted another file: %v", err)
			}
		})
	}
}

func TestEncryptedSevenZipAndRarExtraction(t *testing.T) {
	decodeFixture := func(t *testing.T, encoded string) []byte {
		t.Helper()
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	fixtures := []struct {
		name     string
		filename string
		password string
		archive  string
		files    int
	}{
		{
			name:     "7z encrypted header",
			filename: "encrypted.7z",
			password: "password",
			archive:  "N3q8ryccAAQJpVtxoAAAAAAAAAA1AAAAAAAAAGpdD2lo3+LBgWt+bICrwItLQ2+0Yl25JIP5KXxEvF+SbXkFvgbvgY77KmEkWULbPMid6c3kpJbZ9/JcSviwYtB9a7gjF6m35rkQUcfKq1rfXNe053l16pwTb8/+NKO2/an/A2CngTqTXmEE7C4n+Ee7PFechsuO2VOYxhy2wb3kuRo5EERA2rn0pSXOkDBPIRJa/LBfHXszpQg0FADyreGj4hQvFwYgAQmAgAAHCwEAAiQG8QcBClMHY6InleDO1I0jAwEBBV0AEAAAAQAMeICWCgFMZsenAAA=",
			files:    2,
		},
		{
			name:     "RAR5 encrypted header",
			filename: "encrypted.rar",
			password: "hello",
			archive:  "UmFyIRoHAQAzkrXlCgEFBgAFAQGAgABXoMDVVgIDPKAABJcAIBl0LymAAAAJaGVsbG8udHh0MAEAAw8+js9RiKDOrjLMD9/Jq5mAgllSQRRFuGEMy+az6wW4FZEXnjUkWhFcN4EWgwoDAr8rIP8eE9IBmA5ZpIC8BCwOVo6C8KU5xm177LJKQQZfKQm3PN7CzhAdd1ZRAwUEAA==",
			files:    1,
		},
	}

	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			archivePath := filepath.Join(t.TempDir(), fixture.filename)
			if err := os.WriteFile(archivePath, decodeFixture(t, fixture.archive), 0o600); err != nil {
				t.Fatal(err)
			}

			stage := t.TempDir()
			if _, err := extractArchive(archivePath, fixture.filename, "", stage, nil); !errors.Is(err, ErrArchiveEncrypted) {
				t.Fatalf("missing password: got %v", err)
			}
			stage = t.TempDir()
			wrong := "wrong"
			if _, err := extractArchive(archivePath, fixture.filename, "", stage, &wrong); !errors.Is(err, errArchivePasswordInvalid) {
				t.Fatalf("wrong password: got %v", err)
			}
			if entries, err := os.ReadDir(stage); err != nil || len(entries) != 0 {
				t.Fatalf("wrong password wrote staged files: entries=%v err=%v", entries, err)
			}

			stage = t.TempDir()
			correct := fixture.password
			result, err := extractArchive(archivePath, fixture.filename, "", stage, &correct)
			if err != nil || result.ExtractedFiles != fixture.files {
				t.Fatalf("correct password: result=%+v err=%v", result, err)
			}
		})
	}
}

func TestArchiveExtractAPIPasswordErrors(t *testing.T) {
	var archive bytes.Buffer
	writer := zipcrypt.NewWriter(&archive)
	entry, err := writer.CreateWith(
		&zip.FileHeader{Name: "secret.txt", Method: zip.Deflate},
		zipcrypt.Options{Method: zipcrypt.AES256, Password: "correct"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(entry, "protected content"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	archivePath := filepath.Join(tmp, "secret.zip")
	if err := os.WriteFile(archivePath, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	entryMeta, err := reg.Local().Stat(context.Background(), archivePath)
	if err != nil {
		t.Fatal(err)
	}
	plan := mgr.Resolve(entryMeta)
	endpoint := mgr.BaseURL() + "/api/archive/extract?nonce=" + mgr.sessionNonce + "&file=" + plan.Token
	destination := filepath.Join(tmp, "output")

	request := func(t *testing.T, password *string) (int, map[string]any) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"inner": "", "dest": destination, "password": password})
		resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var result map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, result
	}

	status, result := request(t, nil)
	if status != http.StatusUnprocessableEntity || result["code"] != "password_required" {
		t.Fatalf("missing password: status=%d result=%v", status, result)
	}
	wrong := "wrong"
	status, result = request(t, &wrong)
	if status != http.StatusUnprocessableEntity || result["code"] != "password_invalid" {
		t.Fatalf("wrong password: status=%d result=%v", status, result)
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("password failures created destination: %v", err)
	}

	correct := "correct"
	status, result = request(t, &correct)
	if status != http.StatusOK || result["destDir"] != destination {
		t.Fatalf("correct password: status=%d result=%v", status, result)
	}
	got, err := os.ReadFile(filepath.Join(destination, "secret.txt"))
	if err != nil || string(got) != "protected content" {
		t.Fatalf("extracted content=%q err=%v", got, err)
	}
}

func TestMarkdownRelativeImageAndActionsSecurity(t *testing.T) {
	tmp := t.TempDir()
	imgDir := filepath.Join(tmp, "assets")
	docDir := filepath.Join(tmp, "docs")
	_ = os.MkdirAll(imgDir, 0o755)
	_ = os.MkdirAll(docDir, 0o755)
	mdPath := filepath.Join(docDir, "guide.md")
	_ = os.WriteFile(mdPath, []byte("# Guide\n"), 0o644)
	_ = os.WriteFile(filepath.Join(imgDir, "logo.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o644)
	_ = os.WriteFile(filepath.Join(docDir, "secret.txt"), []byte("top-secret"), 0o644)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, _ := NewManager(reg, "", nil, "dark")
	defer mgr.Close()

	var openedExt atomic.Value
	mgr.SetOnOpenExternal(func(rawURL string) { openedExt.Store(rawURL) })

	ent, _ := reg.Local().Stat(context.Background(), mdPath)
	plan := mgr.Resolve(ent)

	// Allowed relative image with ../
	resp, err := http.Get(mgr.BaseURL() + "/api/file/relative?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&rel=../assets/logo.png")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for ../assets/logo.png, got %d", resp.StatusCode)
	}

	// Non-image relative file must be blocked (403)
	resp, _ = http.Get(mgr.BaseURL() + "/api/file/relative?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&rel=secret.txt")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-image relative file, got %d", resp.StatusCode)
	}

	// Excessive ../ traversal must be blocked (403)
	resp, _ = http.Get(mgr.BaseURL() + "/api/file/relative?nonce=" + mgr.sessionNonce + "&file=" + plan.Token + "&rel=../../../../../../etc/passwd.png")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for excessive traversal, got %d", resp.StatusCode)
	}

	// External action rejects javascript: scheme, accepts https://
	resp, _ = http.Post(mgr.BaseURL()+"/api/action/open-external?nonce="+mgr.sessionNonce+"&file="+plan.Token, "application/json", strings.NewReader(`{"url":"javascript:alert(1)"}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for javascript: scheme, got %d", resp.StatusCode)
	}

	resp, _ = http.Post(mgr.BaseURL()+"/api/action/open-external?nonce="+mgr.sessionNonce+"&file="+plan.Token, "application/json", strings.NewReader(`{"url":"https://example.com"}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for https://, got %d", resp.StatusCode)
	}
}

type mockRemoteProvider struct {
	hostID provider.HostID
	files  map[string][]byte
	sizes  map[string]int64
}

func (m *mockRemoteProvider) HostID() provider.HostID { return m.hostID }
func (m *mockRemoteProvider) DisplayName() string     { return "MockRemote" }
func (m *mockRemoteProvider) Kind() string            { return "ssh" }
func (m *mockRemoteProvider) HomeDir() string         { return "/srv" }
func (m *mockRemoteProvider) Online() bool            { return true }
func (m *mockRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (m *mockRemoteProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return nil, nil
}
func (m *mockRemoteProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	sz := m.sizes[p]
	if sz == 0 {
		sz = int64(len(m.files[p]))
	}
	return provider.Entry{
		HostID:  m.hostID,
		Path:    p,
		Name:    filepath.Base(p),
		Ext:     filepath.Ext(p),
		Size:    sz,
		ModTime: time.Unix(1700000000, 0),
	}, nil
}
func (m *mockRemoteProvider) OpenRead(_ context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	data, ok := m.files[p]
	if !ok {
		return nil, 0, os.ErrNotExist
	}
	sz := int64(len(data))
	start := r.Offset
	if start > sz {
		start = sz
	}
	end := sz
	if r.Length > 0 && start+r.Length < end {
		end = start + r.Length
	}
	return io.NopCloser(bytes.NewReader(data[start:end])), sz, nil
}
func (m *mockRemoteProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return nil
}
func (m *mockRemoteProvider) Mkdir(context.Context, string) error                 { return nil }
func (m *mockRemoteProvider) Rename(context.Context, string, string) error        { return nil }
func (m *mockRemoteProvider) Copy(context.Context, string, string) error          { return nil }
func (m *mockRemoteProvider) MoveToTrash(context.Context, string) (string, error) { return "", nil }
func (m *mockRemoteProvider) DeletePermanent(context.Context, string) error       { return nil }

func TestRemoteArchiveAutoCacheAndLargeConfirmGate(t *testing.T) {
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	w, _ := zw.Create("remote/hello.txt")
	_, _ = w.Write([]byte("from ssh host"))
	_ = zw.Close()

	rem := &mockRemoteProvider{
		hostID: "ssh-demo",
		files: map[string][]byte{
			"/srv/small.zip": zipBuf.Bytes(),
			"/srv/huge.zip":  zipBuf.Bytes(),
		},
		sizes: map[string]int64{
			"/srv/small.zip": int64(zipBuf.Len()),
			"/srv/huge.zip":  RemoteAutoCacheLimit + 1024, // exceeds 50MB auto-cache limit
		},
	}
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	reg.Register(rem)

	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	// 1. Small remote archive auto-caches transparently
	smallEnt, _ := rem.Stat(context.Background(), "/srv/small.zip")
	smallPlan := mgr.Resolve(smallEnt)
	resp, err := http.Get(mgr.BaseURL() + "/api/archive/list?nonce=" + mgr.sessionNonce + "&file=" + smallPlan.Token)
	if err != nil {
		t.Fatal(err)
	}
	var listRes ArchiveListResult
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	resp.Body.Close()
	if listRes.TotalFiles != 1 || listRes.Entries[0].Path != "remote/hello.txt" {
		t.Fatalf("expected small remote archive to auto-cache and list, got %+v", listRes)
	}

	// 2. Large (>50MB) remote archive returns needsConfirm=true until ?confirm=1
	hugeEnt, _ := rem.Stat(context.Background(), "/srv/huge.zip")
	hugePlan := mgr.Resolve(hugeEnt)
	resp, err = http.Get(mgr.BaseURL() + "/api/archive/list?nonce=" + mgr.sessionNonce + "&file=" + hugePlan.Token)
	if err != nil {
		t.Fatal(err)
	}
	var gate map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&gate)
	resp.Body.Close()
	if gate["needsConfirm"] != true {
		t.Fatalf("expected needsConfirm=true for >50MB remote archive, got %+v", gate)
	}

	// Confirming proceeds with download and returns archive listing
	resp, err = http.Get(mgr.BaseURL() + "/api/archive/list?nonce=" + mgr.sessionNonce + "&file=" + hugePlan.Token + "&confirm=1")
	if err != nil {
		t.Fatal(err)
	}
	var hugeRes ArchiveListResult
	_ = json.NewDecoder(resp.Body).Decode(&hugeRes)
	resp.Body.Close()
	if hugeRes.TotalFiles != 1 {
		t.Fatalf("expected confirmed remote archive list to succeed, got %+v", hugeRes)
	}
}

func TestPreviewLineNumbersAreNotSelectable(t *testing.T) {
	tmp := t.TempDir()
	codePath := filepath.Join(tmp, "sample.go")
	xlsxPath := filepath.Join(tmp, "sheet.xlsx")
	jsonPath := filepath.Join(tmp, "config.json")
	_ = os.WriteFile(codePath, []byte("package main\n"), 0o644)
	_ = os.WriteFile(xlsxPath, []byte("PK\x03\x04dummy"), 0o644)
	_ = os.WriteFile(jsonPath, []byte(`{"a":1}`), 0o644)

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "light")
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()

	fetchHTML := func(filePath string) string {
		t.Helper()
		ent, err := reg.Local().Stat(context.Background(), filePath)
		if err != nil {
			t.Fatal(err)
		}
		plan := mgr.Resolve(ent)
		resp, err := http.Get(plan.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d", plan.URL, resp.StatusCode)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}

	codeHTML := fetchHTML(codePath)
	for _, want := range []string{
		"-webkit-user-select: none; user-select: none;",
		"pointer-events: none;",
		".ln::before { content: attr(data-line); }",
		"ln.dataset.line = String(i + 1);",
		`ln.setAttribute("aria-hidden", "true");`,
	} {
		if !strings.Contains(codeHTML, want) {
			t.Fatalf("sonar.code HTML missing %q", want)
		}
	}
	if strings.Contains(codeHTML, "ln.textContent") {
		t.Fatalf("sonar.code HTML should not render line numbers as selectable DOM text nodes")
	}

	excelHTML := fetchHTML(xlsxPath)
	for _, want := range []string{
		"-webkit-user-select: none; user-select: none;",
		"td.rn::before { content: attr(data-rn); }",
		"td0.dataset.rn = String(origRow + 1);",
	} {
		if !strings.Contains(excelHTML, want) {
			t.Fatalf("sonar.excel HTML missing %q", want)
		}
	}

	jsonHTML := fetchHTML(jsonPath)
	if !strings.Contains(jsonHTML, "-webkit-user-select: none; user-select: none;") {
		t.Fatalf("sonar.json HTML missing WebKit user-select: none for .twisty")
	}
}
