package mainwin

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func writeSamplePNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 64, G: 128, B: 220, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewWidthTierClassification(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	tab := app.curTab()
	if got := app.previewTabWidthTier(tab, nil); got != PreviewTierNarrow {
		t.Fatalf("nil PreviewTab tier = %v, want Narrow", got)
	}

	cases := []struct {
		name string
		pt   *PreviewTab
		want PreviewWidthTier
	}{
		{
			name: "directory",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "folder1"),
				Plan: preview.Plan{
					Kind:  preview.KindNative,
					Entry: provider.Entry{Path: filepath.Join(tmp, "folder1"), IsDir: true},
				},
			},
			want: PreviewTierNarrow,
		},
		{
			name: "native binary inspector",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "app.bin"),
				Plan: preview.Plan{
					Kind:  preview.KindNative,
					Entry: provider.Entry{Path: filepath.Join(tmp, "app.bin")},
				},
			},
			want: PreviewTierNarrow,
		},
		{
			name: "cloud only",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "remote.go"),
				Plan: preview.Plan{
					Kind: preview.KindWebView,
					Entry: provider.Entry{
						Path:   filepath.Join(tmp, "remote.go"),
						Extras: provider.NewEntryExtras(provider.EntryExtras{CloudState: provider.CloudOnly}),
					},
				},
			},
			want: PreviewTierNarrow,
		},
		{
			name: "incompatible plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "x.custom"),
				Plan: preview.Plan{
					Kind:  preview.KindIncompatible,
					Entry: provider.Entry{Path: filepath.Join(tmp, "x.custom")},
				},
			},
			want: PreviewTierNarrow,
		},
		{
			name: "code inspector toggled",
			pt: &PreviewTab{
				Path:          filepath.Join(tmp, "a.go"),
				ShowInspector: true,
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.code",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "a.go")},
				},
			},
			want: PreviewTierNarrow,
		},
		{
			name: "native image",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "pic.png"),
				Plan: preview.Plan{
					Kind:  preview.KindNativeImage,
					Entry: provider.Entry{Path: filepath.Join(tmp, "pic.png"), Ext: ".png"},
				},
			},
			want: PreviewTierStandard,
		},
		{
			name: "native audio",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "song.mp3"),
				Plan: preview.Plan{
					Kind:     preview.KindNativeAudio,
					PluginID: "native.audio",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "song.mp3"), Ext: ".mp3"},
				},
			},
			want: PreviewTierStandard,
		},
		{
			name: "native video",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "clip.mp4"),
				Plan: preview.Plan{
					Kind:     preview.KindNativeVideo,
					PluginID: "native.video",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "clip.mp4"), Ext: ".mp4"},
				},
			},
			want: PreviewTierStandard,
		},
		{
			name: "archive",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "bundle.zip"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.archive",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "bundle.zip"), Ext: ".zip"},
				},
			},
			want: PreviewTierStandard,
		},
		{
			name: "unknown third party plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "scene.3d"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "community.gltf",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "scene.3d"), Ext: ".3d"},
				},
			},
			want: PreviewTierStandard,
		},
		{
			name: "code plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "a.go"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.code",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "a.go"), Ext: ".go"},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "markdown plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "b.md"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.markdown",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "b.md"), Ext: ".md"},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "pdf plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "doc.pdf"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.pdf",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "doc.pdf"), Ext: ".pdf"},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "table and excel plugins",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "sheet.xlsx"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.excel",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "sheet.xlsx"), Ext: ".xlsx"},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "word plugin",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "report.docx"),
				Plan: preview.Plan{
					Kind:     preview.KindWebView,
					PluginID: "sonar.word",
					Entry:    provider.Entry{Path: filepath.Join(tmp, "report.docx"), Ext: ".docx"},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "cli adapter",
			pt: &PreviewTab{
				Path: filepath.Join(tmp, "out.log"),
				Plan: preview.Plan{
					Kind:  preview.KindCLI,
					Entry: provider.Entry{Path: filepath.Join(tmp, "out.log")},
				},
			},
			want: PreviewTierWide,
		},
		{
			name: "native text fallback",
			pt: &PreviewTab{
				Path:           filepath.Join(tmp, "c.txt"),
				NativeTextBody: "hello",
				Plan: preview.Plan{
					Kind:  preview.KindNative,
					Entry: provider.Entry{Path: filepath.Join(tmp, "c.txt")},
				},
			},
			want: PreviewTierWide,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.previewTabWidthTier(tab, tc.pt); got != tc.want {
				t.Fatalf("%s: got tier %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestPreviewWidthAdaptsByTypeAndContainerSize(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	writeSamplePNG(t, filepath.Join(tmp, "photo.png"))
	_ = os.WriteFile(filepath.Join(tmp, "blob.bin"), []byte{0x00, 0x01, 0x02, 0x03}, 0o644)
	app.refreshTabPreserveSelection(app.curTab())

	findIdx := func(name string) int {
		for i, ent := range app.curTab().Filtered {
			if ent.Name == name {
				return i
			}
		}
		t.Fatalf("entry %q not found in listing", name)
		return -1
	}

	// Standard desktop width (1280px, sidebar 224px => dir pane ~1055px).
	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// 1. Metadata-only binary -> Narrow tier (~295px).
	app.handleRowClick(app.curTab(), findIdx("blob.bin"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	narrowW := app.curTab().PreviewWidth
	if narrowW < 260 || narrowW > 360 {
		t.Fatalf("expected binary inspector Narrow width in [260,360], got %v", narrowW)
	}

	// 2. Raster image -> Standard tier (~422px), wider than Narrow.
	app.handleRowClick(app.curTab(), findIdx("photo.png"), 0)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected switching Narrow -> Standard while open to animate preview width")
	}
	tt.Advance(250 * time.Millisecond)
	if tt.FramePending() {
		t.Fatalf("expected preview width transition to settle within 250ms")
	}
	stdW := app.curTab().PreviewWidth
	if stdW <= narrowW+40 || stdW < 340 || stdW > 560 {
		t.Fatalf("expected image Standard width > narrow (%v) and in [340,560], got %v", narrowW, stdW)
	}

	// 3. Code file -> Wide tier (~549px), wider than Standard.
	app.handleRowClick(app.curTab(), findIdx("a.go"), 0)
	tt.Frame()
	if !tt.FramePending() {
		t.Fatalf("expected switching Standard -> Wide while open to animate preview width")
	}
	tt.Advance(250 * time.Millisecond)
	wideW := app.curTab().PreviewWidth
	if wideW <= stdW+40 || wideW < 460 || wideW > 820 {
		t.Fatalf("expected code Wide width > standard (%v) and in [460,820], got %v", stdW, wideW)
	}

	// 4. Toggling Inspector on code file narrows preview back to Narrow tier, and toggling back restores Wide.
	app.togglePreviewInspector(app.curTab(), app.activePreviewPane(), app.activePreviewTab())
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != narrowW {
		t.Fatalf("expected ShowInspector=true to narrow width to %v, got %v", narrowW, app.curTab().PreviewWidth)
	}
	app.togglePreviewInspector(app.curTab(), app.activePreviewPane(), app.activePreviewTab())
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != wideW {
		t.Fatalf("expected ShowInspector=false to restore Wide width %v, got %v", wideW, app.curTab().PreviewWidth)
	}

	// 5. Large window (1920px) widens Wide tier up to its cap (820px) and Narrow stays capped (360px).
	tt.SetSize(1920, 900)
	tt.Frame()
	if app.curTab().PreviewWidth <= wideW || app.curTab().PreviewWidth > 820 {
		t.Fatalf("expected 1920px window to scale Wide width into (%v, 820], got %v", wideW, app.curTab().PreviewWidth)
	}
	app.handleRowClick(app.curTab(), findIdx("folder1"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != 360 {
		t.Fatalf("expected 1920px window Narrow tier to cap at 360, got %v", app.curTab().PreviewWidth)
	}

	// 6. Small window (760px, sidebar 224px => dir pane 535px) preserves file list mainMin=280 (preview <= 255px).
	tt.SetSize(760, 700)
	tt.Frame()
	app.handleRowClick(app.curTab(), findIdx("a.go"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth > 535-280+1 {
		t.Fatalf("expected small window to preserve file list mainMin=280, got PreviewWidth=%v", app.curTab().PreviewWidth)
	}
}

func TestPreviewWidthManualOverrideSurvivesCollapseAndResetsOnDoubleClick(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	_ = os.WriteFile(filepath.Join(tmp, "blob.bin"), []byte{0x00, 0x01}, 0o644)
	app.refreshTabPreserveSelection(app.curTab())

	findIdx := func(name string) int {
		for i, ent := range app.curTab().Filtered {
			if ent.Name == name {
				return i
			}
		}
		t.Fatalf("entry %q not found", name)
		return -1
	}

	tt := ui.NewTester(app.View, 1280, 820)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Create a binary file (Narrow tier) alongside a.go (Wide tier).
	_ = os.WriteFile(filepath.Join(app.curTab().Dir, "narrow.bin"), []byte{0x00, 0x01, 0x02}, 0o644)
	app.refreshTabPreserveSelection(app.curTab())
	tt.Frame()

	// Select code file (Wide) and settle.
	app.handleRowClick(app.curTab(), findIdx("a.go"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	adaptiveWide := app.curTab().PreviewWidth

	// Manually drag preview divider right (making it narrower by 80px).
	// Content panel frame (5px padding + 1px border) insets the workspace from the window edge.
	const contentInset = 6
	divX := 1280 - contentInset - adaptiveWide - 0.5
	tt.Press(divX, 300)
	tt.Move(divX+80, 300)
	tt.Release(divX+80, 300)
	tt.Frame()

	if !app.curTab().PreviewWidthManual {
		t.Fatalf("expected manual drag to set PreviewWidthManual=true")
	}
	manualW := app.curTab().PreviewWidth
	if manualW > adaptiveWide-60 {
		t.Fatalf("expected dragging right to narrow manual width from %v, got %v", adaptiveWide, manualW)
	}

	// Switching to a Narrow binary file keeps manual width.
	app.handleRowClick(app.curTab(), findIdx("narrow.bin"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != manualW || !app.curTab().PreviewWidthManual {
		t.Fatalf("expected narrow file selection to keep manual width %v, got %v (manual=%v)", manualW, app.curTab().PreviewWidth, app.curTab().PreviewWidthManual)
	}

	// Collapsing and reopening preview preserves manual width.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != manualW || !app.curTab().PreviewWidthManual {
		t.Fatalf("expected collapse/reopen to keep manual width %v, got %v (manual=%v)", manualW, app.curTab().PreviewWidth, app.curTab().PreviewWidthManual)
	}

	// Double-clicking divider clears manual override and adapts to current Narrow file.
	resetX := 1280 - contentInset - app.curTab().PreviewWidth - 0.5
	tt.ClickAt(resetX, 300)
	tt.ClickAt(resetX, 300)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidthManual {
		t.Fatalf("expected double-click to clear PreviewWidthManual")
	}
	if app.curTab().PreviewWidth >= manualW-40 {
		t.Fatalf("expected double-click on narrow file to adapt down to Narrow tier (<%v), got %v", manualW-40, app.curTab().PreviewWidth)
	}
}

func TestPreviewWidthMultiPaneSplitUsesWidestTierAndHorizontalFloor(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	_ = os.WriteFile(filepath.Join(tmp, "blob.bin"), []byte{0x00, 0x01}, 0o644)
	app.refreshTabPreserveSelection(app.curTab())

	findIdx := func(name string) int {
		for i, ent := range app.curTab().Filtered {
			if ent.Name == name {
				return i
			}
		}
		t.Fatalf("entry %q not found", name)
		return -1
	}

	tt := ui.NewTester(app.View, 1320, 820)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)

	// Open blob.bin (Narrow).
	app.handleRowClick(app.curTab(), findIdx("blob.bin"), 0)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	narrowW := app.curTab().PreviewWidth

	// Vertical split with a.go (Wide) widens to Wide tier even if focus moves back to Narrow pane.
	aEnt, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "a.go"))
	if !ok {
		t.Fatal("failed to stat a.go")
	}
	pane1 := app.activePreviewPane()
	app.splitPaneWithEntries(app.curTab(), pane1.ID, DropZoneBottom, []provider.Entry{aEnt})
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	wideW := app.curTab().PreviewWidth
	if wideW <= narrowW+100 {
		t.Fatalf("expected vertical split with Wide tab to widen from %v, got %v", narrowW, wideW)
	}
	app.curTab().ActivePreviewPaneID = pane1.ID
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != wideW {
		t.Fatalf("expected focusing Narrow pane in vertical split to retain widest active tier %v, got %v", wideW, app.curTab().PreviewWidth)
	}

	// Adding a horizontal split enforces >= 640px floor, and collapsing back returns to single-pane width.
	bEnt, ok := app.statEntryForPreview(provider.LocalHostID, filepath.Join(tmp, "b.md"))
	if !ok {
		t.Fatal("failed to stat b.md")
	}
	app.splitPaneWithEntries(app.curTab(), pane1.ID, DropZoneRight, []provider.Entry{bEnt})
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth < 640 {
		t.Fatalf("expected horizontal split floor >= 640, got %v", app.curTab().PreviewWidth)
	}

	// Close all panes except pane1 (blob.bin only) -> returns to Narrow tier.
	for app.curPreviewRoot().leafCount() > 1 {
		var victim uint64
		app.curPreviewRoot().walkPanes(func(pp *PreviewPane) {
			if pp.ID != pane1.ID && victim == 0 {
				victim = pp.ID
			}
		})
		app.closeAllPreviewTabsInPane(victim)
	}
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	if app.curTab().PreviewWidth != narrowW {
		t.Fatalf("expected collapsing back to single Narrow pane to restore %v, got %v", narrowW, app.curTab().PreviewWidth)
	}
}

func TestPreviewWidthReduceMotionSettlesImmediately(t *testing.T) {
	app, tmp, cleanup := newTestAppForPreview(t)
	defer cleanup()

	_ = os.WriteFile(filepath.Join(tmp, "narrow.bin"), []byte{0x00, 0x01, 0x02}, 0o644)
	app.refreshTabPreserveSelection(app.curTab())

	tt := ui.NewTester(app.View, 1280, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	var narrowIdx, goIdx int
	for i, ent := range app.curTab().Filtered {
		if ent.Name == "narrow.bin" {
			narrowIdx = i
		} else if ent.Name == "a.go" {
			goIdx = i
		}
	}

	app.handleRowClick(app.curTab(), narrowIdx, 0)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("expected initial open under ReduceMotion to settle immediately")
	}
	narrowW := app.curTab().PreviewWidth

	app.handleRowClick(app.curTab(), goIdx, 0)
	tt.Frame()
	if tt.FramePending() {
		t.Fatalf("expected Narrow -> Wide transition under ReduceMotion to settle in one frame")
	}
	if app.curTab().PreviewWidth <= narrowW {
		t.Fatalf("expected Wide width > Narrow width (%v), got %v", narrowW, app.curTab().PreviewWidth)
	}
}
