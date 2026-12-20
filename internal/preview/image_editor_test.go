package preview

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
)

func newEditorTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	dir := t.TempDir()
	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	mgr, err := NewManager(reg, "", nil, "dark")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	return mgr, dir
}

func writeTestPNG(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 30), G: uint8(y * 30), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func editorGET(t *testing.T, u string) (*http.Response, []byte) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, body
}

func TestImageEditorSessionOpenStateEstimateAndSource(t *testing.T) {
	mgr, dir := newEditorTestManager(t)
	path := filepath.Join(dir, "sample.png")
	writeTestPNG(t, path, 20, 10)
	info, err := mgr.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 20 || info.Height != 10 || info.Format != "png" || info.URL == "" {
		t.Fatalf("unexpected editor info: %+v", info)
	}
	// Page loads with nonce+session+token.
	resp, body := editorGET(t, info.URL)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("100000000")) && !bytes.Contains(body, []byte("__sonarEditor")) {
		t.Fatalf("editor page status=%d body=%s", resp.StatusCode, body)
	}
	// Without token rejected.
	badURL := strings.Replace(info.URL, "token="+info.Token, "token=wrong", 1)
	if resp, _ := editorGET(t, badURL); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong token, got %d", resp.StatusCode)
	}
	q := "?nonce=" + mgr.sessionNonce + "&session=" + info.SessionID + "&token=" + info.Token
	// Info endpoint
	resp, body = editorGET(t, mgr.BaseURL()+"/api/editor/info"+q)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("info status %d", resp.StatusCode)
	}
	var gotInfo ImageEditorInfo
	if err := json.Unmarshal(body, &gotInfo); err != nil || gotInfo.Width != 20 || gotInfo.Height != 10 {
		t.Fatalf("info decode %v %+v", err, gotInfo)
	}
	// Proxy source is a valid PNG.
	resp, body = editorGET(t, mgr.BaseURL()+"/api/editor/source"+q)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("source status %d type %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(body)); err != nil || cfg.Width != 20 || cfg.Height != 10 {
		t.Fatalf("proxy decode %v %+v", err, cfg)
	}
	// State push updates cached state and callback.
	var gotState ImageEditorState
	mgr.SetEditorOnState(info.SessionID, func(st ImageEditorState) { gotState = st })
	st := ImageEditorState{
		Ops:     []imageedit.Op{{Type: "rotate", Degrees: 90}},
		CanUndo: true,
		Dirty:   true,
		Width:   10,
		Height:  20,
	}
	raw, _ := json.Marshal(st)
	postURL := mgr.BaseURL() + "/api/editor/state" + q
	resp, err = http.Post(postURL, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("state post status %d", resp.StatusCode)
	}
	cached, ok := mgr.EditorState(info.SessionID)
	if !ok || len(cached.Ops) != 1 || !cached.Dirty || gotState.Width != 10 {
		t.Fatalf("state not stored: %+v cb=%+v", cached, gotState)
	}
	// Estimate.
	est, err := mgr.EstimateEditor(info.SessionID, st.Ops, imageedit.ExportOptions{Format: "png"})
	if err != nil || est <= 0 {
		t.Fatalf("estimate=%d err=%v", est, err)
	}
}

func TestImageEditorSaveOverwriteConflictAndSaveAs(t *testing.T) {
	mgr, dir := newEditorTestManager(t)
	path := filepath.Join(dir, "photo.png")
	writeTestPNG(t, path, 12, 8)
	info, err := mgr.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		t.Fatal(err)
	}
	savedHooks := 0
	mgr.AddOnSaved(func(hostID provider.HostID, path string) { savedHooks++ })

	ops := []imageedit.Op{{Type: "rotate", Degrees: 90}, {Type: "crop", X: 0, Y: 0, W: 6, H: 8}}
	res, err := mgr.SaveEditorImage(info.SessionID, ops, imageedit.ExportOptions{Format: "png"}, ImageEditorSaveOptions{Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 6 || cfg.Height != 8 {
		t.Fatalf("saved overwrite dims %+v err=%v", cfg, err)
	}
	if savedHooks != 1 {
		t.Fatalf("expected saved hook once, got %d", savedHooks)
	}
	// Format mismatch overwrite rejected.
	if _, err := mgr.SaveEditorImage(info.SessionID, ops, imageedit.ExportOptions{Format: "jpeg"}, ImageEditorSaveOptions{Overwrite: true}); !errors.Is(err, ErrEditorFormatMismatch) {
		t.Fatalf("expected format mismatch, got %v", err)
	}
	// External modification triggers conflict unless forced.
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(path, append(data, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "png"}, ImageEditorSaveOptions{Overwrite: true}); !errors.Is(err, ErrEditorConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "png"}, ImageEditorSaveOptions{Overwrite: true, Force: true}); err != nil {
		t.Fatalf("forced overwrite: %v", err)
	}
	// Save as new file in jpeg format.
	target := filepath.Join(dir, "copy.jpg")
	res, err = mgr.SaveEditorImage(info.SessionID, ops, imageedit.ExportOptions{Format: "jpeg", Quality: 85}, ImageEditorSaveOptions{TargetPath: target})
	if err != nil {
		t.Fatal(err)
	}
	if !res.SavedAs || res.Path != target || res.Format != "jpeg" {
		t.Fatalf("unexpected save-as result: %+v", res)
	}
	jpgData, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	jcfg, err := jpeg.DecodeConfig(bytes.NewReader(jpgData))
	if err != nil || jcfg.Width != 6 || jcfg.Height != 8 {
		t.Fatalf("save-as dims %+v err=%v", jcfg, err)
	}
	// Session now points to the new file.
	newInfo, ok := mgr.EditorInfo(info.SessionID)
	if !ok || newInfo.Path != target || newInfo.Format != "jpeg" {
		t.Fatalf("session did not switch: %+v", newInfo)
	}
	// Save as another existing target without force fails, with force overwrites.
	otherTarget := filepath.Join(dir, "existing.jpg")
	if err := os.WriteFile(otherTarget, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "jpeg"}, ImageEditorSaveOptions{TargetPath: otherTarget}); !errors.Is(err, ErrEditorTargetExists) {
		t.Fatalf("expected target exists, got %v", err)
	}
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "jpeg"}, ImageEditorSaveOptions{TargetPath: target, Force: true}); err != nil {
		t.Fatalf("force save-as: %v", err)
	}
	// Existing original file remains valid.
	if _, err := png.DecodeConfig(bytes.NewReader(mustRead(t, path))); err != nil {
		t.Fatalf("original corrupted: %v", err)
	}
	// Overwriting the session now uses jpeg.
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "jpeg"}, ImageEditorSaveOptions{Overwrite: true}); err != nil {
		t.Fatalf("overwrite new file: %v", err)
	}
	// Bad extension rejected.
	if _, err := mgr.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "png"}, ImageEditorSaveOptions{TargetPath: filepath.Join(dir, "wrong.jpg")}); !errors.Is(err, ErrEditorBadTarget) {
		t.Fatalf("expected bad target, got %v", err)
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImageEditorOpenRejections(t *testing.T) {
	mgr, dir := newEditorTestManager(t)
	// Remote host rejected.
	if _, err := mgr.OpenImageEditor(provider.HostID("ssh:remote"), filepath.Join(dir, "x.png")); err == nil {
		t.Fatal("expected remote rejection")
	}
	// Unsupported format file.
	svg := filepath.Join(dir, "icon.svg")
	if err := os.WriteFile(svg, []byte("<svg></svg>"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := mgr.OpenImageEditor(provider.LocalHostID, svg)
	var oe *EditorOpenError
	if !errors.As(err, &oe) || oe.Reason != imageedit.ReasonUnsupported {
		t.Fatalf("expected unsupported error, got %#v", err)
	}
	// Read-only file rejected on unix permission semantics.
	if runtime.GOOS != "windows" {
		ro := filepath.Join(dir, "ro.png")
		writeTestPNG(t, ro, 4, 4)
		if err := os.Chmod(ro, 0o444); err != nil {
			t.Fatal(err)
		}
		_, err = mgr.OpenImageEditor(provider.LocalHostID, ro)
		if !errors.As(err, &oe) || oe.Reason != imageedit.ReasonReadOnly {
			t.Fatalf("expected read-only error, got %#v", err)
		}
	}
	// InspectLocalImage reports reasons and caches.
	info, _ := mgr.InspectLocalImage(provider.LocalHostID, svg)
	if info.Editable || info.Reason != imageedit.ReasonUnsupported {
		t.Fatalf("inspect svg: %+v", info)
	}
	info, _ = mgr.InspectLocalImage(provider.HostID("ssh:remote"), svg)
	if info.Reason != imageedit.ReasonLocalOnly {
		t.Fatalf("inspect remote: %+v", info)
	}
}

func TestImageEditorHTTPInfoRequiresNonce(t *testing.T) {
	mgr, dir := newEditorTestManager(t)
	p := filepath.Join(dir, "a.png")
	writeTestPNG(t, p, 5, 5)
	info, err := mgr.OpenImageEditor(provider.LocalHostID, p)
	if err != nil {
		t.Fatal(err)
	}
	u := mgr.BaseURL() + "/api/editor/info?session=" + url.QueryEscape(info.SessionID) + "&token=" + url.QueryEscape(info.Token)
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 without nonce, got %d", resp.StatusCode)
	}
	// Close releases session.
	mgr.CloseImageEditor(info.SessionID)
	if _, ok := mgr.EditorState(info.SessionID); ok {
		t.Fatal("session should be closed")
	}
	ctx := context.Background()
	_ = ctx
}

var _ = local.New
