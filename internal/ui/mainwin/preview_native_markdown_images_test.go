package mainwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for x := 0; x < 3; x++ {
		for y := 0; y < 2; y++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 80, G: 160, B: 240, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNativeMarkdownRelativeImageLoadsPerProvider(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	docs := filepath.Join(tmp, "docs")
	if err := os.MkdirAll(filepath.Join(docs, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docs, "images", "pic.png"), tinyPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	md := "# Pic\n\n![sample](images/pic.png)\n\n![remote](https://example.com/a.png)\n\n![local](file:///etc/passwd)\n"
	path := filepath.Join(docs, "note.md")
	if err := os.WriteFile(path, []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	src, err := app.getNativeMarkdownImage(doc, "images/pic.png")
	if err != nil || src == nil {
		t.Fatalf("relative image load: src=%v err=%v", src, err)
	}
	if bm, ok := src.(*ui.Bitmap); !ok || bm == nil {
		t.Fatalf("expected decoded bitmap, got %T", src)
	}
	for _, blocked := range []string{"https://example.com/a.png", "file:///etc/passwd", "//example.com/a.png", "../../../etc/passwd.png", "data:image/png;base64,AAAA"} {
		if _, err := app.getNativeMarkdownImage(doc, blocked); err == nil {
			t.Fatalf("blocked image %q should not load", blocked)
		}
	}

	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	// Alt/description labels remain readable while the async image resolves.
	if !tt.HasText("Pic") {
		t.Fatalf("preview missing heading: %v", tt.Texts())
	}
}

func TestNativeMarkdownRelativeImageViaRemoteProvider(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()
	ssh := newNativeCodeStubProvider("ssh-md-img", "ssh", map[string][]byte{
		"/home/ops/docs/note.md":     []byte("# Note\n\n![x](img/pic.png)\n"),
		"/home/ops/docs/img/pic.png": tinyPNG(t),
	})
	app.eng.Registry.Register(ssh)
	pt := openStubPreview(t, app, ssh.id, "/home/ops/docs/note.md")
	doc := pt.nativeMarkdown
	if doc == nil || !doc.loaded || !doc.editable {
		t.Fatalf("expected loaded ssh markdown, got %+v", doc)
	}
	src, err := app.getNativeMarkdownImage(doc, "img/pic.png")
	if err != nil || src == nil {
		t.Fatalf("remote relative image load failed: src=%v err=%v", src, err)
	}
	// Preloaded bitmap must attach to the rich-text model when entering WYSIWYG.
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("enter WYSIWYG: %q", doc.wyReason)
	}
	found := false
	for _, p := range doc.richDoc.Text().Paragraphs() {
		for _, r := range p.Runs {
			if r.Attributes.Attachment != nil && strings.TrimSpace(r.Attributes.Attachment.URL) == "img/pic.png" {
				if r.Attributes.Attachment.Image == nil {
					t.Fatal("attachment has no loaded image")
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("image attachment missing in rich text")
	}
}

func TestNativeMarkdownAsyncImagePatchesWYSIWYG(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()
	path := filepath.Join(tmp, "pic.md")
	if err := os.WriteFile(filepath.Join(tmp, "p.png"), tinyPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Before\n\n![photo](p.png)\n\nAfter\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pt := openPreviewForTestFile(t, app, path)
	doc := pt.nativeMarkdown
	tt := ui.NewTester(app.View, 1280, 760)
	tt.Frame()
	if !app.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true) {
		t.Fatalf("enter WYSIWYG: %q", doc.wyReason)
	}
	tt.Frame()
	before := doc.text
	deadline := time.Now().Add(2 * time.Second)
	for {
		ok := false
		for _, p := range doc.richDoc.Text().Paragraphs() {
			for _, r := range p.Runs {
				if r.Attributes.Attachment != nil && r.Attributes.Attachment.Image != nil {
					ok = true
				}
			}
		}
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("async image did not patch into WYSIWYG attachment")
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if doc.text != before {
		t.Fatalf("image patch should not change Markdown, got %q want %q", doc.text, before)
	}
	if pt.Dirty {
		t.Fatal("image load must not mark document dirty")
	}
}
