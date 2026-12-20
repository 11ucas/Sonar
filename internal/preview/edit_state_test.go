package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func newEditTestManager(t *testing.T) (*Manager, *provider.Registry, string) {
	t.Helper()
	tmp := t.TempDir()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr, reg, tmp
}

func resolveTestFile(t *testing.T, mgr *Manager, reg *provider.Registry, path string) Plan {
	t.Helper()
	ent, err := reg.Local().Stat(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return mgr.Resolve(ent)
}

func readTextAPI(t *testing.T, mgr *Manager, plan Plan, maxBytes int64) map[string]any {
	t.Helper()
	u := mgr.BaseURL() + "/api/file/text?nonce=" + mgr.sessionNonce + "&file=" + plan.Token
	if maxBytes > 0 {
		u += "&maxBytes=" + strconvFormatInt(maxBytes)
	}
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("read text status=%d body=%s", resp.StatusCode, body)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func strconvFormatInt(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func saveTextAPI(t *testing.T, mgr *Manager, plan Plan, body string, expectedModUnix int64) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, mgr.BaseURL()+"/api/file/save?nonce="+mgr.sessionNonce+"&file="+plan.Token, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	req.Header.Set("X-Sonar-Expected-Mtime", strconvFormatInt(expectedModUnix))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &parsed)
	return resp.StatusCode, parsed.Code
}

func getMetaAPI(t *testing.T, mgr *Manager, plan Plan) map[string]any {
	t.Helper()
	resp, err := http.Get(mgr.BaseURL() + "/api/file/meta?nonce=" + mgr.sessionNonce + "&file=" + plan.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func postStateAPI(t *testing.T, mgr *Manager, plan Plan, payload map[string]any) (int, string) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	resp, err := http.Post(mgr.BaseURL()+"/api/file/state?nonce="+mgr.sessionNonce+"&file="+plan.Token, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var parsed struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &parsed)
	return resp.StatusCode, parsed.Code
}

func TestTextEditSavePreservesBOMAndCRLF(t *testing.T) {
	mgr, reg, tmp := newEditTestManager(t)
	path := filepath.Join(tmp, "main.go")
	original := append([]byte{0xEF, 0xBB, 0xBF}, []byte("line1\r\nline2\r\n")...)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	plan := resolveTestFile(t, mgr, reg, path)
	if plan.PluginID != "sonar.code" || !plan.Editable {
		t.Fatalf("expected editable code plan, got %+v", plan)
	}
	meta := readTextAPI(t, mgr, plan, TextEditMaxBytes)
	if meta["encoding"] != "UTF-8 BOM" || meta["eol"] != "crlf" || meta["bom"] != true || meta["editable"] != true {
		t.Fatalf("unexpected text metadata: %+v", meta)
	}
	if meta["editMaxBytes"].(float64) != float64(TextEditMaxBytes) {
		t.Fatalf("unexpected editMaxBytes: %+v", meta["editMaxBytes"])
	}
	mgr.SetEditEnabledForToken(plan.Token, true)
	entry, _ := reg.Local().Stat(context.Background(), path)
	status, code := saveTextAPI(t, mgr, plan, "line1\nline2 changed\n", entry.ModTime.UnixMilli())
	if status != http.StatusOK {
		t.Fatalf("save failed status=%d code=%q", status, code)
	}
	saved, _ := os.ReadFile(path)
	want := append([]byte{0xEF, 0xBB, 0xBF}, []byte("line1\r\nline2 changed\r\n")...)
	if !bytes.Equal(saved, want) {
		t.Fatalf("saved bytes=%q want=%q", saved, want)
	}
	state, _ := mgr.TargetState(plan.Token)
	if state.Dirty {
		t.Fatalf("expected dirty cleared after save: %+v", state)
	}
}

func TestTextEditRejectsEncodingBinaryAndLarge(t *testing.T) {
	mgr, reg, tmp := newEditTestManager(t)

	gbPath := filepath.Join(tmp, "gbk.txt")
	gbBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("你好，世界\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gbPath, gbBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	gbPlan := resolveTestFile(t, mgr, reg, gbPath)
	gbMeta := readTextAPI(t, mgr, gbPlan, TextEditMaxBytes)
	if gbMeta["editable"] != false || gbMeta["editBlockReason"] != "encoding" {
		t.Fatalf("expected GB18030 read-only, got %+v", gbMeta)
	}
	mgr.SetEditEnabledForToken(gbPlan.Token, true)
	if status, code := saveTextAPI(t, mgr, gbPlan, "override\n", 0); status != http.StatusUnprocessableEntity || code != "encoding_not_editable" {
		t.Fatalf("expected encoding_not_editable 422, got %d %q", status, code)
	}

	binPath := filepath.Join(tmp, "bin.go")
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatal(err)
	}
	binPlan := resolveTestFile(t, mgr, reg, binPath)
	binMeta := readTextAPI(t, mgr, binPlan, TextEditMaxBytes)
	if binMeta["editable"] != false || binMeta["editBlockReason"] != "binary" {
		t.Fatalf("expected binary read-only, got %+v", binMeta)
	}

	bigPath := filepath.Join(tmp, "big.log")
	if err := os.WriteFile(bigPath, bytes.Repeat([]byte("a"), int(TextEditMaxBytes)+16), 0o644); err != nil {
		t.Fatal(err)
	}
	bigPlan := resolveTestFile(t, mgr, reg, bigPath)
	bigMeta := readTextAPI(t, mgr, bigPlan, TextEditMaxBytes)
	if bigMeta["editable"] != false || bigMeta["editBlockReason"] != "too_large" {
		t.Fatalf("expected oversized file read-only, got %+v", bigMeta)
	}
	mgr.SetEditEnabledForToken(bigPlan.Token, true)
	if status, code := saveTextAPI(t, mgr, bigPlan, "tiny\n", 0); status != http.StatusUnprocessableEntity || code != "encoding_not_editable" {
		t.Fatalf("expected oversized save rejected, got %d %q", status, code)
	}
}

func TestTextSaveConflictOverwriteAndSizeLimit(t *testing.T) {
	mgr, reg, tmp := newEditTestManager(t)
	path := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(path, []byte("{\"v\":1}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := resolveTestFile(t, mgr, reg, path)
	readTextAPI(t, mgr, plan, TextEditMaxBytes)
	mgr.SetEditEnabledForToken(plan.Token, true)
	entry, _ := reg.Local().Stat(context.Background(), path)
	expected := entry.ModTime.UnixMilli()

	if err := os.WriteFile(path, []byte("{\"v\":2}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	extTime := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, extTime, extTime); err != nil {
		t.Fatal(err)
	}
	status, code := saveTextAPI(t, mgr, plan, "{\"v\":10}\n", expected)
	if status != http.StatusConflict || code != "conflict" {
		t.Fatalf("expected conflict 409, got %d %q", status, code)
	}
	if saved, _ := os.ReadFile(path); string(saved) != "{\"v\":2}\n" {
		t.Fatalf("conflict must not modify file, got %q", string(saved))
	}

	// Reloading text refreshes the metadata mtime so a follow-up save succeeds.
	readTextAPI(t, mgr, plan, TextEditMaxBytes)
	meta := getMetaAPI(t, mgr, plan)
	refreshed := int64(meta["modTimeUnix"].(float64))
	st, _ := reg.Local().Stat(context.Background(), path)
	if refreshed != st.ModTime.UnixMilli() {
		t.Fatalf("meta mtime=%d want refreshed %d", refreshed, st.ModTime.UnixMilli())
	}
	status, code = saveTextAPI(t, mgr, plan, "{\"v\":10}\n", refreshed)
	if status != http.StatusOK {
		t.Fatalf("save after reload failed status=%d code=%q", status, code)
	}
	if saved, _ := os.ReadFile(path); string(saved) != "{\"v\":10}\n" {
		t.Fatalf("save after reload did not update file, got %q", string(saved))
	}

	// Explicit overwrite uses expected mtime 0 even when the file changed again.
	if err := os.WriteFile(path, []byte("{\"v\":3}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	extTime = time.Now().Add(3 * time.Second)
	if err := os.Chtimes(path, extTime, extTime); err != nil {
		t.Fatal(err)
	}
	status, code = saveTextAPI(t, mgr, plan, "{\"v\":11}\n", 0)
	if status != http.StatusOK {
		t.Fatalf("overwrite save failed status=%d code=%q", status, code)
	}
	if saved, _ := os.ReadFile(path); string(saved) != "{\"v\":11}\n" {
		t.Fatalf("overwrite did not update file, got %q", string(saved))
	}

	oversize := strings.Repeat("x", int(TextEditMaxBytes)+1)
	status, code = saveTextAPI(t, mgr, plan, oversize, 0)
	if status != http.StatusRequestEntityTooLarge || code != "too_large" {
		t.Fatalf("expected 413 too_large, got %d %q", status, code)
	}
	if saved, _ := os.ReadFile(path); string(saved) != "{\"v\":11}\n" {
		t.Fatalf("oversized save must not modify file, got %q", string(saved))
	}
}

func TestPreviewStateEndpointAndHooks(t *testing.T) {
	mgr, reg, tmp := newEditTestManager(t)
	codePath := filepath.Join(tmp, "note.md")
	if err := os.WriteFile(codePath, []byte("# Hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := resolveTestFile(t, mgr, reg, codePath)

	var events []PreviewState
	unsub := mgr.AddOnStateChanged(func(st PreviewState) { events = append(events, st) })
	defer unsub()

	if status, code := postStateAPI(t, mgr, plan, map[string]any{"dirty": true}); status != http.StatusOK {
		t.Fatalf("state dirty update failed: %d %q", status, code)
	}
	if st, ok := mgr.TargetState(plan.Token); !ok || !st.Dirty {
		t.Fatalf("expected dirty state stored, got %+v ok=%v", st, ok)
	}
	if status, code := postStateAPI(t, mgr, plan, map[string]any{"editable": false, "editBlockReason": "encoding"}); status != http.StatusOK {
		t.Fatalf("state editable update failed: %d %q", status, code)
	}
	if st, _ := mgr.TargetState(plan.Token); st.EditAvailable || st.EditBlockReason != "encoding" {
		t.Fatalf("expected blocked state stored, got %+v", st)
	}
	if len(events) < 2 {
		t.Fatalf("expected state hook events, got %+v", events)
	}
	if status, _ := postStateAPI(t, mgr, plan, map[string]any{"unknown": 1}); status != http.StatusBadRequest {
		t.Fatalf("expected 400 for unknown field, got %d", status)
	}

	csvPath := filepath.Join(tmp, "data.csv")
	if err := os.WriteFile(csvPath, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	csvPlan := resolveTestFile(t, mgr, reg, csvPath)
	if csvPlan.Editable {
		t.Fatalf("expected csv plugin read-only, got %+v", csvPlan)
	}
	if status, code := postStateAPI(t, mgr, csvPlan, map[string]any{"dirty": true}); status != http.StatusForbidden || code != "permission_denied" {
		t.Fatalf("expected state endpoint 403 for table plugin, got %d %q", status, code)
	}
	readTextAPI(t, mgr, csvPlan, TextEditMaxBytes)
	mgr.SetEditEnabledForToken(csvPlan.Token, true)
	if status, code := saveTextAPI(t, mgr, csvPlan, "a,b\n3,4\n", 0); status != http.StatusForbidden || code != "permission_denied" {
		t.Fatalf("expected readonly plugin save 403, got %d %q", status, code)
	}
	if saved, _ := os.ReadFile(csvPath); string(saved) != "a,b\n1,2\n" {
		t.Fatalf("readonly plugin modified file: %q", string(saved))
	}
}

func TestDetectEOLAndNormalizeTextForSave(t *testing.T) {
	cases := []struct {
		text  string
		eol   string
		mixed bool
	}{
		{"a\nb\n", "lf", false},
		{"a\r\nb\r\n", "crlf", false},
		{"a\r\nb\r\nc\n", "crlf", true},
		{"", "lf", false},
	}
	for _, tc := range cases {
		eol, mixed := DetectEOL(tc.text)
		if eol != tc.eol || mixed != tc.mixed {
			t.Fatalf("DetectEOL(%q)=%q,%v want %q,%v", tc.text, eol, mixed, tc.eol, tc.mixed)
		}
	}
	got := NormalizeTextForSave("a\nb\n", TextFileMeta{EOL: "crlf", BOM: true})
	want := append([]byte{0xEF, 0xBB, 0xBF}, []byte("a\r\nb\r\n")...)
	if !bytes.Equal(got, want) {
		t.Fatalf("NormalizeTextForSave=%q want=%q", got, want)
	}
}
