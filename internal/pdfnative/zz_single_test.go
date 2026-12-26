package pdfnative

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
)

func TestZZSingleFontScan(t *testing.T) {
	candidates := []string{"/System/Library/Fonts/Supplemental/Arial Unicode.ttf"}
	if runtime.GOOS == "windows" {
		candidates = []string{"C:\\Windows\\Fonts\\msyh.ttc", "C:\\Windows\\Fonts\\simsun.ttc"}
	}
	var fontPath string
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			fontPath = c
			break
		}
	}
	if fontPath == "" {
		t.Skip("no single test font on host")
	}
	for _, mode := range []string{"copy", "hardlink"} {
		t.Run(mode, func(t *testing.T) {
			stage := t.TempDir()
			fonts := filepath.Join(stage, "share", "fonts")
			if err := os.MkdirAll(fonts, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(fonts, "000-font"+filepath.Ext(fontPath))
			if mode == "copy" {
				data, err := os.ReadFile(fontPath)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, data, 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Link(fontPath, target); err != nil {
					t.Fatal(err)
				}
			}
			fs := wazero.NewFSConfig().WithDirMount(filepath.Join(stage, "share"), "/usr/share")
			pool, err := webassembly.Init(webassembly.Config{MinIdle: 1, MaxIdle: 1, MaxTotal: 1, FSConfig: fs, Stdout: io.Discard, Stderr: os.Stderr})
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			inst, err := pool.GetInstance(30 * time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer inst.Close()
			pdf := testChinesePDF()
			doc, err := inst.OpenDocument(&requests.OpenDocument{File: &pdf})
			if err != nil {
				t.Fatal(err)
			}
			defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
			p := requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 0}}
			resp, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{Page: p, Width: 600})
			if err != nil {
				t.Fatal(err)
			}
			nw, dk := countInk(resp.Result.Image)
			t.Logf("single font %s mode=%s: nonWhite=%d dark=%d", fontPath, mode, nw, dk)
			if dk == 0 {
				t.Errorf("no ink for %s mode=%s", fontPath, mode)
			}
		})
	}
}
