package preview

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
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

func TestImageEditorSessionOpenStateEstimateAndSource(t *testing.T) {
	mgr, dir := newEditorTestManager(t)
	path := filepath.Join(dir, "sample.png")
	writeTestPNG(t, path, 20, 10)
	info, err := mgr.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 20 || info.Height != 10 || info.Format != "png" || info.SessionID == "" {
		t.Fatalf("unexpected editor info: %+v", info)
	}
	img, scale, err := mgr.EditorPreviewImage(info.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	if img == nil || img.Rect.Dx() != 20 || img.Rect.Dy() != 10 || scale != 1 {
		t.Fatalf("unexpected preview: %+v scale=%v", img, scale)
	}
	if _, _, err := mgr.EditorPreviewImage("missing"); !errors.Is(err, ErrEditorNotFound) {
		t.Fatalf("expected ErrEditorNotFound, got %v", err)
	}
	ops := []imageedit.Op{{Type: "rotate", Degrees: 90}, {Type: "crop", X: 0, Y: 0, W: 10, H: 10}}
	est, err := mgr.EstimateEditor(info.SessionID, ops, imageedit.ExportOptions{Format: "png"})
	if err != nil || est <= 0 {
		t.Fatalf("estimate=%d err=%v", est, err)
	}
	mgr.CloseImageEditor(info.SessionID)
	if _, _, err := mgr.EditorPreviewImage(info.SessionID); !errors.Is(err, ErrEditorNotFound) {
		t.Fatalf("expected closed session error, got %v", err)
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

var _ = local.New
