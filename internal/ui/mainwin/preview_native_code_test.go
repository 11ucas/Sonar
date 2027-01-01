package mainwin

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

func openPreviewForTestFile(t *testing.T, app *App, path string) *PreviewTab {
	t.Helper()
	ent, ok := app.statEntryForPreview(provider.LocalHostID, path)
	if !ok {
		t.Fatalf("failed to stat %s", path)
	}
	app.openFileInNewPreviewTab(ent)
	pt := app.activePreviewTab()
	if pt == nil {
		t.Fatalf("no active preview tab for %s", path)
	}
	return pt
}

func TestNativeCodePreviewLoadEditSavePreservesBOMAndCRLF(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "sample.go")
	original := []byte("\xEF\xBB\xBFpackage main\r\n\r\nfunc main() {}\r\n")
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeCode || pt.Plan.PluginID != "sonar.code" || !pt.Plan.Editable {
		t.Fatalf("expected native code plan, got %+v", pt.Plan)
	}
	doc := pt.nativeCode
	if doc == nil || !doc.loaded || doc.buf == nil || doc.st == nil {
		t.Fatalf("expected loaded native document, got %+v", doc)
	}
	if got := doc.buf.String(); got != "package main\n\nfunc main() {}\n" {
		t.Fatalf("unexpected buffer text %q", got)
	}
	if doc.blockedReason != "" || !doc.editable || !doc.meta.BOM || doc.meta.EOL != "crlf" {
		t.Fatalf("unexpected document metadata: reason=%q editable=%v meta=%+v", doc.blockedReason, doc.editable, doc.meta)
	}
	if pt.EditMode {
		t.Fatal("expected preview mode initially")
	}

	app.setPreviewTabEditMode(pt, true)
	if !pt.EditMode || !pt.Pinned || doc.st == nil {
		t.Fatalf("expected editable mode after toggle, edit=%v pinned=%v", pt.EditMode, pt.Pinned)
	}
	doc.st.Select(0, 0)
	doc.st.Insert("// note\n")
	app.syncNativeCodeState(pt, doc)
	if !pt.Dirty || !doc.buf.Modified() {
		t.Fatal("expected dirty document after edit")
	}

	app.saveNativeCode(pt, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\xEF\xBB\xBF// note\r\npackage main\r\n\r\nfunc main() {}\r\n")
	if !bytes.Equal(got, want) {
		t.Fatalf("saved bytes = %q, want %q", got, want)
	}
	if pt.Dirty || doc.buf.Modified() {
		t.Fatalf("expected clean document after save, dirty=%v modified=%v", pt.Dirty, doc.buf.Modified())
	}
}

func TestNativeCodePreviewBlocksNonUTF8Editing(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "legacy.go")
	if err := os.WriteFile(path, []byte{0xFF, 0xFE, 'h', 0, 'i', 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeCode {
		t.Fatalf("expected native code plan, got %+v", pt.Plan)
	}
	if pt.nativeCode == nil || pt.nativeCode.blockedReason != "encoding" || pt.nativeCode.editable {
		t.Fatalf("expected encoding block, got %+v", pt.nativeCode)
	}
	if pt.EditBlockReason != "encoding" {
		t.Fatalf("edit block reason = %q, want encoding", pt.EditBlockReason)
	}
	app.setPreviewTabEditMode(pt, true)
	if pt.EditMode {
		t.Fatal("blocked native document must not enter edit mode")
	}
	if !strings.Contains(pt.NativeTextBody, "hi") {
		t.Fatalf("expected decoded preview text, got %q", pt.NativeTextBody)
	}
}

func TestNativeCodePreviewConflictOverwrite(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "conflict.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeCode
	if doc == nil || !doc.loaded {
		t.Fatal("expected loaded native document")
	}
	app.setPreviewTabEditMode(pt, true)
	doc.st.Select(0, 0)
	doc.st.Insert("// local edit\n")
	app.syncNativeCodeState(pt, doc)

	// Modify the file externally after it was opened.
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(path, []byte("package main\n// external\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.saveNativeCode(pt, false)
	if !app.hasConfirmRequests() {
		t.Fatal("expected conflict confirmation")
	}
	req := app.currentConfirm()
	app.resolveConfirm(req, true)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "// local edit\npackage main\n" {
		t.Fatalf("overwritten content = %q", got)
	}
}

func TestNativeCodePreviewLoadsLargeFiles(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "large.go")
	body := strings.Repeat("// line\n", 700_000) + "package main\n"
	if int64(len(body)) <= preview.TextEditMaxBytes {
		t.Fatalf("large fixture is only %d bytes", len(body))
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeCode || pt.Plan.PluginID != "sonar.code" || !pt.Plan.Editable {
		t.Fatalf("large file should use native editor, got %+v", pt.Plan)
	}
	doc := pt.nativeCode
	if doc == nil || !doc.loaded || !doc.editable || doc.blockedReason != "" || pt.EditBlockReason != "" {
		t.Fatalf("large file should be editable, doc=%+v reason=%q", doc, pt.EditBlockReason)
	}
	if got := len(doc.buf.String()); got != len(body) {
		t.Fatalf("buffer length = %d, want %d", got, len(body))
	}
	app.setPreviewTabEditMode(pt, true)
	doc.st.Select(0, 0)
	doc.st.Insert("// top\n")
	app.syncNativeCodeState(pt, doc)
	app.saveNativeCode(pt, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(got, []byte("// top\n")) || len(got) != len(body)+len("// top\n") {
		t.Fatalf("large saved file prefix/length mismatch: len=%d", len(got))
	}
}

func TestNativeCodePreviewJSONFormatAndSave(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	path := filepath.Join(tmp, "config.json")
	if err := os.WriteFile(path, []byte("{\"b\":2,\"a\":1}"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	if pt.Plan.Kind != preview.KindNativeCode || pt.Plan.PluginID != "sonar.json" || !pt.Plan.Editable {
		t.Fatalf("json should use native editor, got %+v", pt.Plan)
	}
	doc := pt.nativeCode
	if doc == nil || !doc.loaded || !doc.editable || !doc.isJSON {
		t.Fatalf("expected editable native json document, got %+v", doc)
	}
	app.setPreviewTabEditMode(pt, true)
	app.dispatchNativeCodeToolbarAction(pt, "format")
	formatted := doc.buf.String()
	if formatted != "{\n  \"b\": 2,\n  \"a\": 1\n}" {
		t.Fatalf("formatted json = %q", formatted)
	}
	if !pt.Dirty {
		t.Fatal("expected dirty after format")
	}
	app.dispatchNativeCodeToolbarAction(pt, "minify")
	if got := doc.buf.String(); got != "{\"b\":2,\"a\":1}" {
		t.Fatalf("minified json = %q", got)
	}
	app.dispatchNativeCodeToolbarAction(pt, "format")
	app.saveNativeCode(pt, false)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != formatted {
		t.Fatalf("saved json = %q, want %q", got, formatted)
	}
}
