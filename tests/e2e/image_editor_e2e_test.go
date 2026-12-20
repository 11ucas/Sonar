//go:build e2e

package e2e_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

// TestE2EImageEditorPipeline exercises the real local provider, preview bridge
// and image-edit session across overwrite, save-as, conflict and proxy paths.
func TestE2EImageEditorPipeline(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pictures")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sample.png")
	img := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			a := uint8(255)
			if x < 20 && y < 20 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 2), G: uint8(y * 3), B: 160, A: a})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.IndexRoots = []string{dir}
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         filepath.Join(root, "sonar.db"),
		IdentityDir:    filepath.Join(root, "identity"),
		DisableWatcher: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	info, err := eng.Preview.OpenImageEditor(provider.LocalHostID, path)
	if err != nil {
		t.Fatalf("open editor: %v", err)
	}
	if info.Width != 120 || info.Height != 80 || info.Format != "png" {
		t.Fatalf("unexpected editor info: %+v", info)
	}
	// Editor page and proxy endpoints require the session token and nonce.
	resp, err := http.Get(info.URL)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Contains(page, []byte("__sonarEditor")) {
		t.Fatalf("editor page status=%d", resp.StatusCode)
	}
	q := "?nonce=" + tokenFromURL(info.URL, "nonce") + "&session=" + info.SessionID + "&token=" + info.Token
	resp, err = http.Get(eng.Preview.BaseURL() + "/api/editor/source" + q)
	if err != nil {
		t.Fatal(err)
	}
	proxy, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("source status=%d type=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	pcfg, err := png.DecodeConfig(bytes.NewReader(proxy))
	if err != nil || pcfg.Width != 120 || pcfg.Height != 80 {
		t.Fatalf("proxy config %+v err=%v", pcfg, err)
	}
	// Push state and estimate.
	state := preview.ImageEditorState{
		Ops:     []imageedit.Op{{Type: "rotate", Degrees: 90}, {Type: "crop", X: 0, Y: 0, W: 40, H: 50}},
		CanUndo: true,
		Dirty:   true,
		Width:   40,
		Height:  50,
	}
	raw, _ := json.Marshal(state)
	resp, err = http.Post(eng.Preview.BaseURL()+"/api/editor/state"+q, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("state status=%d", resp.StatusCode)
	}
	est, err := eng.Preview.EstimateEditor(info.SessionID, state.Ops, imageedit.ExportOptions{Format: "png", Quality: 92, KeepMetadata: true})
	if err != nil || est <= 0 {
		t.Fatalf("estimate=%d err=%v", est, err)
	}

	// Overwrite original with rotated + cropped pixels.
	res, err := eng.Preview.SaveEditorImage(info.SessionID, state.Ops, imageedit.ExportOptions{Format: "png", Quality: 92, KeepMetadata: true}, preview.ImageEditorSaveOptions{Overwrite: true})
	if err != nil {
		t.Fatalf("overwrite save: %v", err)
	}
	if res.SavedAs || res.Format != "png" {
		t.Fatalf("unexpected save result: %+v", res)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfgOut, err := png.DecodeConfig(bytes.NewReader(saved))
	if err != nil || cfgOut.Width != 40 || cfgOut.Height != 50 {
		t.Fatalf("overwritten image config %+v err=%v", cfgOut, err)
	}
	// Save As new WebP file; original session switches to the new file.
	target := filepath.Join(dir, "export.webp")
	res, err = eng.Preview.SaveEditorImage(info.SessionID, state.Ops, imageedit.ExportOptions{Format: "webp", Quality: 80, KeepMetadata: true}, preview.ImageEditorSaveOptions{TargetPath: target})
	if err != nil {
		t.Fatalf("save as webp: %v", err)
	}
	if !res.SavedAs || res.Path != target {
		t.Fatalf("unexpected save-as result: %+v", res)
	}
	webpBytes, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if imageedit.DetectFormat(webpBytes) != imageedit.FormatWebP {
		t.Fatal("expected webp output")
	}
	if winfo := imageedit.Inspect(webpBytes); !winfo.Editable || winfo.Width != 40 || winfo.Height != 50 {
		t.Fatalf("unexpected webp info: %+v", winfo)
	}
	// External modification triggers conflict.
	time.Sleep(20 * time.Millisecond)
	if err := os.WriteFile(target, append(webpBytes, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Preview.SaveEditorImage(info.SessionID, nil, imageedit.ExportOptions{Format: "webp", Quality: 80}, preview.ImageEditorSaveOptions{Overwrite: true}); err != preview.ErrEditorConflict {
		t.Fatalf("expected conflict, got %v", err)
	}
	// Save As JPEG target check.
	jpgTarget := filepath.Join(dir, "export.jpg")
	if _, err := eng.Preview.SaveEditorImage(info.SessionID, state.Ops, imageedit.ExportOptions{Format: "jpeg", Quality: 85}, preview.ImageEditorSaveOptions{TargetPath: jpgTarget}); err != nil {
		t.Fatalf("save jpeg: %v", err)
	}
	jpgBytes, _ := os.ReadFile(jpgTarget)
	if _, err := jpeg.DecodeConfig(bytes.NewReader(jpgBytes)); err != nil {
		t.Fatalf("jpeg invalid: %v", err)
	}
	// Animated GIFs must be rejected instead of being flattened.
	gifPath := filepath.Join(dir, "anim.gif")
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	var gbuf bytes.Buffer
	if err := gif.EncodeAll(&gbuf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gifPath, gbuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Preview.OpenImageEditor(provider.LocalHostID, gifPath); err == nil {
		t.Fatal("expected animated gif rejection")
	} else {
		var oe *preview.EditorOpenError
		if !errors.As(err, &oe) || oe.Reason != imageedit.ReasonAnimated {
			t.Fatalf("expected animated reason, got %v", err)
		}
	}
	eng.Preview.CloseImageEditor(info.SessionID)
}

func tokenFromURL(raw, key string) string {
	idx := strings.Index(raw, key+"=")
	if idx < 0 {
		return ""
	}
	rest := raw[idx+len(key)+1:]
	if end := strings.IndexAny(rest, "&"); end >= 0 {
		rest = rest[:end]
	}
	return rest
}
