package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewGalleryPreviewContent(c *ui.Context, t *Tab) {
	if len(t.Filtered) == 0 {
		if t.browsingResultsPending() {
			a.viewGalleryPreviewLoading(c)
			return
		}
		a.viewGalleryEmptyPreview(c, t)
		return
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
		a.viewPreviewEmptyPlaceholder(c)
		return
	}
	pt := t.GalleryPreview
	if pt == nil || t.galleryPreviewLoading || pt.Path == "" || pt.HostID != ent.HostID ||
		!samePathForHost(ent.HostID, pt.Path, ent.Path) {
		a.viewGalleryPreviewLoading(c)
		return
	}

	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		a.viewICloudPlaceholderPreview(c, t, pt)
		return
	}
	if pt.Plan.Kind == preview.KindIncompatible {
		a.viewPreviewIncompatiblePlugin(c, pt)
		return
	}
	if ent.IsDir || a.previewTabIsMetadataOnly(pt) {
		a.viewGalleryArtworkPlaceholder(c, ent)
		return
	}
	if pt.Plan.Kind == preview.KindNativeCode || pt.Plan.Kind == preview.KindNativeMarkdown {
		if pt.NativeTextBody != "" {
			a.viewGalleryNativeText(c, pt)
		} else {
			a.viewGalleryPreviewLoading(c)
		}
		return
	}
	if pt.Plan.Kind == preview.KindNativeExcel {
		a.viewPreviewNativeExcel(c, pt)
		return
	}
	if pt.Plan.Kind == preview.KindNativeWord {
		if pt.nativeWord == nil || pt.nativeWord.loading || (pt.nativeWord.loaded && len(pt.nativeWord.blocks) == 0 && pt.nativeWord.meta.BlockCount == 0) {
			a.viewGalleryPreviewLoading(c)
		} else {
			if doc := pt.nativeWord; doc != nil {
				doc.outlineOpen = false
			}
			a.viewPreviewNativeWord(c, pt)
		}
		return
	}
	if pt.Plan.Kind == preview.KindNativeImage {
		a.viewPreviewNativeImage(c, pt, true)
		return
	}
	if pt.Plan.Kind == preview.KindNativeVideo {
		a.viewPreviewNativeVideo(c, t, pt)
		return
	}
	if pt.Plan.Kind == preview.KindNativePDF {
		a.viewPreviewNativePDF(c, t, pt)
		return
	}
	if pt.Plan.Kind == preview.KindNativeAudio {
		a.viewPreviewNativeAudio(c, pt)
		return
	}
	if pt.Plan.Kind == preview.KindNativeTable {
		a.viewPreviewNativeTable(c, nil, pt)
		return
	}
	if pt.needsWebView() {
		if a.win != nil || a.testPreviewWebView != nil {
			var wv ui.NativeWebView
			if a.win != nil {
				a.ensureTabWebView(pt)
				if pt.WV != nil && !pt.WV.IsDestroyed() {
					wv = pt.WV
				}
			} else {
				wv = a.testPreviewWebView
			}
			if wv != nil {
				ui.WebView(c, wv).Fill()
				if pt.WVSkeleton {
					a.viewPreviewWebViewSkeleton(c, pt.Plan.PluginID)
				}
				return
			}
		}
		if pt.NativeTextBody != "" {
			a.viewGalleryNativeText(c, pt)
			return
		}
		a.viewGalleryArtworkPlaceholder(c, ent)
		return
	}
	if pt.NativeTextBody != "" {
		a.viewGalleryNativeText(c, pt)
		return
	}
	a.viewGalleryArtworkPlaceholder(c, ent)
}

func (a *App) viewGalleryPreviewLoading(c *ui.Context) {
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
		a.skeletonBar(c, 12).Size(112, 88)
		a.skeletonBar(c, 5).Width(140).Height(11)
	})
}

func (a *App) viewGalleryEmptyPreview(c *ui.Context, t *Tab) {
	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.viewPaneEmptyState(c, a.paneEmptySpecFor(t))
	})
}

func (a *App) viewGalleryArtworkPlaceholder(c *ui.Context, ent provider.Entry) {
	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		a.viewGalleryFileIcon(c, ent, 120, 100, 256, a.win == nil)
	})
}

func (a *App) viewGalleryNativeText(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	p := a.palette
	lines := strings.Split(pt.NativeTextBody, "\n")
	if len(lines) > 80 {
		lines = lines[:80]
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(14, 16, 16, 16).Gap(2).Children(func() {
			for idx, line := range lines {
				ui.Row(c).FillWidth().Gap(12).Children(func() {
					ui.Text(c, fmt.Sprintf("%3d", idx+1)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).Width(28).TextAlign(ui.End)
					ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
				})
			}
		})
	})
}

func (a *App) viewGalleryMetaArea(c *ui.Context, t *Tab) {
	if t == nil {
		return
	}
	p := a.palette
	prefs := c.Preferences()
	outer := ui.Column(c.Key(fmt.Sprintf("gallery-meta-area:%d", t.ID))).Fill().
		Padding(dirPaneTabsHeaderHeight+previewCardInset, previewCardInset, previewCardInset, previewCardInset).Background(p.BgCanvas)
	outer.Children(func() {
		border := p.BorderDefault
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		card := ui.Column(c.Key(fmt.Sprintf("gallery-meta-card:%d", t.ID))).Fill().
			Radius(previewCardRadius).Clip().
			Material(previewCardMaterial(p)).Border(1, border)
		card.Children(func() {
			a.viewGalleryMetaContent(c, t)
		})
	})
}

func (a *App) viewGalleryMetaContent(c *ui.Context, t *Tab) {
	if len(t.Filtered) == 0 {
		if !t.browsingResultsPending() {
			a.viewGalleryMetaEmpty(c)
		}
		return
	}
	if len(t.SelectedSet) > 1 {
		ents := a.selectedEntries(t)
		if len(ents) > 1 {
			a.viewGalleryAggregateMeta(c, ents)
			return
		}
	}
	ent, ok := a.selectedEntry(t)
	if !ok {
		a.viewGalleryMetaEmpty(c)
		return
	}
	pt := t.GalleryPreview
	if pt == nil || pt.Path == "" || pt.HostID != ent.HostID ||
		!samePathForHost(ent.HostID, pt.Path, ent.Path) {
		a.viewGalleryMetaLoading(c)
		return
	}
	if pt.isRasterImage() {
		a.viewNativeImageInspector(c, t, pt)
		return
	}
	a.viewNativeFileInspector(c, t, pt)
}

func (a *App) viewGalleryMetaLoading(c *ui.Context) {
	ui.Column(c).Fill().Padding(18, 16).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			a.skeletonBar(c, 8).Size(44, 44)
			ui.Column(c).Grow(1).Gap(7).Children(func() {
				a.skeletonBar(c, 4).WidthPercent(60).Height(13)
				a.skeletonBar(c, 4).WidthPercent(38).Height(10)
			})
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for i := 0; i < 4; i++ {
				a.skeletonBar(c, 4).FillWidth().Height(11)
			}
		})
	})
}

func (a *App) viewGalleryMetaEmpty(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Padding(24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Padding(12).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconInfo).Size(24, 24).TextColor(p.TextMuted)
		})
		ui.Text(c, a.t("gallery.no_selection")).FontSize(13.5).FontWeight(500).TextColor(p.TextSecondary)
		ui.Text(c, a.t("gallery.no_selection_hint")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
	})
}

func (a *App) viewGalleryAggregateMeta(c *ui.Context, ents []provider.Entry) {
	p := a.palette
	count := len(ents)
	sizeText := "--"
	if total, ok := a.selectedTotalSize(ents); ok {
		sizeText = formatSize(total)
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(18, 16, 22, 16).Gap(14).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Box(c).Padding(10).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					ui.Icon(c, theme.IconGallery).Size(24, 24).TextColor(p.TextSecondary)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, a.tf("gallery.selected_count", count)).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
					ui.Text(c, sizeText).FontSize(12).TextColor(p.TextSecondary).SingleLine()
				})
			})
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			a.inspectorKV(c, a.t("gallery.total_size"), sizeText)
		})
	})
}
