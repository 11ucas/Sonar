package mainwin

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// viewPreviewNativeWord renders the full native Word preview, including its
// loading skeleton, error/confirmation cards, empty state and document view.
func (a *App) viewPreviewNativeWord(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	doc := pt.nativeWord
	if doc == nil || doc.loading {
		a.viewNativeWordSkeleton(c)
		return
	}
	if doc.confirmPending {
		a.viewNativeWordRemoteConfirm(c, pt, doc)
		return
	}
	if !doc.loaded {
		a.viewNativeWordError(c, pt, doc)
		return
	}
	if doc.meta.BlockCount == 0 || len(doc.blocks) == 0 {
		a.viewNativeWordEmpty(c)
		return
	}
	a.viewNativeWordDocument(c, pt, doc)
}

func (a *App) viewNativeWordSkeleton(c *ui.Context) {
	p := a.palette
	ui.Row(c.Key("native-word-skeleton")).Fill().AlignItems(ui.Start).Justify(ui.Center).
		Padding(nativeWordViewportPadTop, nativeWordViewportPadX, nativeWordViewportPadBottom, nativeWordViewportPadX).Children(func() {
		ui.Column(c).Width(640).MaxWidthPercent(100).Gap(12).Padding(28, 30).Radius(8).
			Background(p.BgElevated).Border(1, p.BorderSubtle).Children(func() {
			a.skeletonBar(c, 6).WidthPercent(52).Height(18)
			for _, pct := range []float32{84, 94, 72, 88} {
				a.skeletonBar(c, 4).WidthPercent(pct).Height(11)
			}
			for i := 0; i < 3; i++ {
				ui.Row(c).FillWidth().Height(24).AlignItems(ui.Center).Gap(10).PaddingX(8).
					BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
					a.skeletonBar(c, 4).WidthPercent(28).Height(10)
					a.skeletonBar(c, 4).WidthPercent(36).Height(10)
					a.skeletonBar(c, 4).WidthPercent(22).Height(10)
				})
			}
			a.skeletonBar(c, 4).WidthPercent(88).Height(11)
			a.skeletonBar(c, 4).WidthPercent(64).Height(11)
		})
	})
}

func (a *App) viewNativeWordStateCard(c *ui.Context, icon *ui.SVG, iconColor ui.Color, title, desc, hint, detail, buttonLabel, buttonKey string, onButton func()) {
	p := a.palette
	ui.Column(c.Key("native-word-state")).Fill().
		Padding(24, 24, previewFABBottomClearance, 24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		card := ui.Column(c).Width(460).MaxWidthPercent(100).Padding(20, 22).Gap(10).Radius(10).
			Background(p.BgSidebar).Border(1, p.BorderDefault).AlignItems(ui.Center)
		card.Children(func() {
			if icon != nil {
				ui.Box(c).Size(34, 34).Radius(9).Background(p.BgActive).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, icon).Size(17, 17).TextColor(iconColor)
				})
			}
			if title != "" {
				ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.TextPrimary).TextAlign(ui.Center)
			}
			if desc != "" {
				ui.Text(c, desc).FontSize(12.5).TextColor(p.TextSecondary).TextAlign(ui.Center)
			}
			if hint != "" {
				ui.Text(c, hint).FontSize(11.5).TextColor(p.TextMuted).TextAlign(ui.Center)
			}
			if detail != "" {
				ui.Text(c, detail).FontSize(11).TextColor(p.TextMuted).TextAlign(ui.Center)
			}
			if buttonLabel != "" && onButton != nil {
				btn := ui.Box(c.Key(buttonKey)).Padding(6, 12).Radius(7).Background(p.TechBlue).
					Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(buttonLabel).Children(func() {
					ui.Text(c, buttonLabel).FontSize(12).FontWeight(500).TextColor(ui.Hex("#FFFFFF"))
				})
				if btn.Clicked() {
					onButton()
				}
			}
		})
	})
}

func (a *App) viewNativeWordError(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc) {
	desc := a.t("preview.word_corrupt")
	switch doc.errCode {
	case "encrypted":
		desc = a.t("preview.word_encrypted")
	case "too_large":
		desc = a.t("preview.word_too_large")
	}
	detail := ""
	switch doc.errCode {
	case "", "encrypted", "corrupt", "too_large":
		if doc.errCode == "" {
			detail = doc.errMsg
		}
	default:
		detail = doc.errMsg
	}
	a.viewNativeWordStateCard(c, theme.IconInfo, a.palette.AccentWarning,
		a.t("preview.word_preview_error"), desc, a.t("preview.word_open_hint"), detail, "", "", nil)
}

func (a *App) viewNativeWordEmpty(c *ui.Context) {
	a.viewNativeWordStateCard(c, theme.IconPreview, a.palette.TextMuted,
		"", a.t("preview.word_empty"), "", "", "", "", nil)
}

func (a *App) viewNativeWordRemoteConfirm(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc) {
	desc := a.tf("preview.word_remote_desc", formatSize(doc.confirmSize))
	buttonLabel := a.t("preview.word_remote_download")
	a.viewNativeWordStateCard(c, theme.IconCloud, a.palette.AccentInfo,
		a.t("preview.word_remote_title"), desc, "", "", buttonLabel,
		fmt.Sprintf("native-word-remote-download:%d", pt.ID), func() {
			a.confirmNativeWordRemote(pt, doc)
		})
}

func (a *App) viewNativeWordTruncated(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	ui.Column(c).FillWidth().Padding(0, nativeWordViewportPadX, 12, nativeWordViewportPadX).AlignItems(ui.Center).Children(func() {
		ui.Box(c).MaxWidth(600).Padding(8, 12).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Text(c, a.t("preview.word_truncated")).FontSize(12).TextColor(p.TextSecondary).TextAlign(ui.Center)
		})
	})
}

func (a *App) viewNativeWordDocument(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc) {
	page := nativeWordNormalizePage(doc.page)
	if !doc.outlineAutoDone {
		if len(doc.meta.Outline) > 0 && a.lastWindowWidth >= 860 {
			doc.outlineOpen = true
		}
		doc.outlineAutoDone = true
	}
	row := ui.Row(c.Key(fmt.Sprintf("native-word-doc:%d", pt.ID))).Fill()
	row.Children(func() {
		if doc.outlineOpen {
			a.viewNativeWordOutline(c, pt, doc)
		}
		body := ui.Column(c.Key(fmt.Sprintf("native-word-body:%d", pt.ID))).Grow(1).MinWidth(0).FillHeight()
		bodyW := body.Bounds().W
		if doc.viewportDirty {
			// The pane width changed (for example outline toggled): one extra
			// frame measures the new layout before recomputing fit-width zoom.
			doc.viewportDirty = false
			if a.win != nil {
				a.win.Invalidate()
			}
		} else if bodyW > 0 {
			a.updateNativeWordFit(pt, doc, bodyW)
		} else if a.win != nil {
			// First layout pass: measure the content body on the next frame.
			a.win.Invalidate()
		}
		body.Children(func() {
			if doc.useList {
				a.viewNativeWordList(c, pt, doc, page)
			} else {
				a.viewNativeWordScroll(c, pt, doc, page)
			}
			if doc.meta.Truncated {
				a.viewNativeWordTruncated(c, pt)
			}
		})
	})
}

func (a *App) viewNativeWordOutline(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc) {
	p := a.palette
	panel := ui.Column(c.Key(fmt.Sprintf("native-word-outline:%d", pt.ID))).Width(210).FillHeight().Shrink(0).
		Background(p.BgSidebar).BorderWidth(0, 0, 0, 1).BorderColor(p.BorderSubtle)
	panel.Children(func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 10, 70, 10).Gap(2).Children(func() {
				ui.Text(c, a.t("preview.word_outline")).FontSize(11).FontWeight(600).TextColor(p.TextMuted).Padding(0, 6, 6, 6)
				if len(doc.meta.Outline) == 0 {
					ui.Text(c, a.t("preview.word_outline_empty")).FontSize(12).TextColor(p.TextMuted).Padding(6)
					return
				}
				for oi := range doc.meta.Outline {
					item := doc.meta.Outline[oi]
					level := item.Level
					if level < 1 {
						level = 1
					}
					if level > 6 {
						level = 6
					}
					indent := float32(6 + (level-1)*10)
					it := ui.ButtonBase(c.Key(fmt.Sprintf("native-word-outline-item:%d:%d", pt.ID, oi))).
						FillWidth().Height(26).Padding(0, 6).Radius(5).AlignItems(ui.Center).Justify(ui.Start)
					if it.Hovered() {
						it.Background(p.BgHover)
					}
					it.Children(func() {
						ui.Text(c, item.Text).FontSize(12).TextColor(p.TextSecondary).SingleLine().
							PaddingLeft(indent).Grow(1).MinWidth(0)
					})
					if it.Clicked() {
						a.jumpNativeWordToBlock(pt, doc, item.Block)
					}
				}
			})
		})
	})
}

func (a *App) viewNativeWordScroll(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, page preview.WordPageSetup) {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	paperW := float32(page.Width) * zoom
	contentW := nativeWordContentWidth(page, zoom)
	padX := nativeWordViewportPadX
	canvasW := doc.viewportW
	if canvasW < paperW+2*padX {
		canvasW = paperW + 2*padX
	}
	scroll := ui.ScrollBoth(c.Key(fmt.Sprintf("native-word-scroll:%d", pt.ID))).Grow(1).FillWidth()
	scroll.Children(func() {
		row := ui.Row(c.Key(fmt.Sprintf("native-word-scroll-row:%d", pt.ID))).
			Width(canvasW).Shrink(0).
			Padding(nativeWordViewportPadTop, padX, nativeWordViewportPadBottom, padX).
			AlignItems(ui.Start).Justify(ui.Center)
		row.Children(func() {
			paper := ui.Column(c.Key(fmt.Sprintf("native-word-paper:%d", pt.ID))).
				Width(paperW).Shrink(0).MinHeight(float32(page.Height)*zoom).
				Padding(float32(page.MarginTop)*zoom, float32(page.MarginRight)*zoom,
					float32(page.MarginBottom)*zoom, float32(page.MarginLeft)*zoom).
				Background(nativeWordPaperColor).
				Shadow(0, 2, 14, 0, ui.RGBA(0, 0, 0, 0.22)).
				Selectable()
			paper.Children(func() {
				for i := range doc.blocks {
					el := a.viewNativeWordBlock(c, pt, doc, &doc.blocks[i], i, contentW,
						fmt.Sprintf("native-word-block:%d:%d", pt.ID, i))
					if doc.pendingScrollBlock == i {
						el.ScrollIntoView()
					}
				}
			})
		})
	})
	doc.pendingScrollBlock = -1
}

func (a *App) viewNativeWordList(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, page preview.WordPageSetup) {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	paperW := float32(page.Width) * zoom
	contentW := nativeWordContentWidth(page, zoom)
	padX := nativeWordViewportPadX
	canvasW := doc.viewportW
	if canvasW < paperW+2*padX {
		canvasW = paperW + 2*padX
	}
	if doc.pendingScrollBlock >= 0 {
		if idx := doc.pendingScrollBlock; idx < len(doc.blocks) {
			doc.list.ScrollTo(idx, ui.Start)
		}
		doc.pendingScrollBlock = -1
	}
	scrollX := ui.ScrollHorizontal(c.Key(fmt.Sprintf("native-word-hscroll:%d", pt.ID))).Grow(1).FillWidth()
	scrollX.Children(func() {
		ui.List(c.Key(fmt.Sprintf("native-word-list:%d", pt.ID)), &doc.list, len(doc.blocks), func(i int) {
			if i < 0 || i >= len(doc.blocks) {
				return
			}
			blk := &doc.blocks[i]
			rowTop := float32(0)
			rowBottom := float32(0)
			paperTop := float32(0)
			paperBottom := float32(0)
			if i == 0 {
				rowTop = nativeWordViewportPadTop
				paperTop = float32(page.MarginTop) * zoom
			}
			if i == len(doc.blocks)-1 {
				rowBottom = nativeWordViewportPadBottom
				paperBottom = float32(page.MarginBottom) * zoom
			}
			ui.Row(c.Key(fmt.Sprintf("native-word-listrow:%d:%d", pt.ID, i))).
				FillWidth().Shrink(0).Padding(rowTop, padX, rowBottom, padX).
				AlignItems(ui.Start).Justify(ui.Center).Children(func() {
				paperCol := ui.Column(c.Key(fmt.Sprintf("native-word-listpaper:%d:%d", pt.ID, i))).
					Width(paperW).Shrink(0).
					Padding(paperTop, float32(page.MarginRight)*zoom, paperBottom, float32(page.MarginLeft)*zoom).
					Background(nativeWordPaperColor)
				paperCol.Children(func() {
					a.viewNativeWordBlock(c, pt, doc, blk, i, contentW,
						fmt.Sprintf("native-word-lblock:%d:%d", pt.ID, i))
				})
			})
		}).Width(canvasW).Shrink(0).FillHeight().Selectable()
	})
}

func nativeWordAlign(align string) ui.Align {
	switch strings.ToLower(strings.TrimSpace(align)) {
	case "center":
		return ui.Center
	case "right", "end":
		return ui.End
	default:
		return ui.Start
	}
}

func nativeWordVerticalAlign(valign string) ui.Align {
	switch strings.ToLower(strings.TrimSpace(valign)) {
	case "middle", "center":
		return ui.Center
	case "bottom":
		return ui.End
	default:
		return ui.Start
	}
}

func nativeWordLineHeightValue(p *preview.WordParagraph) float32 {
	if p == nil {
		return 0
	}
	if p.LineHeight > 0 {
		return float32(p.LineHeight)
	}
	return 0
}

func (a *App) viewNativeWordBlock(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, block *preview.WordBlock, blockIndex int, availWidth float32, key string) ui.Element {
	if block == nil {
		return ui.Box(c.Key(key)).Height(0)
	}
	switch block.Type {
	case "paragraph":
		if block.Paragraph != nil {
			return a.viewNativeWordParagraph(c, pt, doc, block.Paragraph, availWidth, false, key+":p")
		}
	case "table":
		if block.Table != nil {
			return a.viewNativeWordTable(c, pt, doc, block.Table, availWidth, key+":t")
		}
	case "pageBreak":
		return a.viewNativeWordPageBreak(c, doc, key+":pb")
	}
	return ui.Box(c.Key(key)).Height(0)
}

func (a *App) viewNativeWordPageBreak(c *ui.Context, doc *nativeWordDoc, key string) ui.Element {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	sep := ui.Column(c.Key(key)).FillWidth().Padding(18*zoom, 0, 18*zoom, 0).Unselectable()
	sep.Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(nativeWordPageBreakColor)
	})
	return sep
}

func (a *App) viewNativeWordParagraph(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, p *preview.WordParagraph, availWidth float32, header bool, key string) ui.Element {
	if p == nil {
		return ui.Box(c.Key(key)).Height(0)
	}
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	top, bottom := nativeWordParagraphSpacing(p, zoom)
	pbg := nativeWordColor(p.Background, ui.Transparent)
	borderCol := nativeWordColor(p.BorderBottomColor, nativeWordTableBorderColor)
	align := nativeWordAlign(p.Align)
	if p.List != nil {
		return a.viewNativeWordListParagraph(c, pt, doc, p, top, bottom, pbg, borderCol, align, availWidth, header, key)
	}
	padLeft := float32(p.MarginLeft) * zoom
	padRight := float32(p.MarginRight) * zoom
	if availWidth > 0 {
		maxSide := availWidth * 0.45
		if padLeft > maxSide {
			padLeft = maxSide
		}
		if padRight > maxSide {
			padRight = maxSide
		}
	}
	col := ui.Column(c.Key(key)).FillWidth().MarginTop(top).MarginBottom(bottom).
		PaddingLeft(padLeft).PaddingRight(padRight)
	if p.Background != "" && pbg.A > 0 {
		col.Background(pbg)
	}
	if p.BorderBottom {
		col.BorderWidth(0, 0, 1, 0).BorderColor(borderCol).PaddingBottom(2 * zoom)
	}
	col.Children(func() {
		a.viewNativeWordRichText(c, pt, doc, p, key+":rt", availWidth-padLeft-padRight, align, header, p.TextIndent)
	})
	return col
}

func (a *App) viewNativeWordListParagraph(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, p *preview.WordParagraph, top, bottom float32, pbg ui.Color, borderCol ui.Color, align ui.Align, availWidth float32, header bool, key string) ui.Element {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	level := p.List.Level
	if level < 0 {
		level = 0
	}
	if level > 8 {
		level = 8
	}
	baseIndent := p.MarginLeft
	if baseIndent == 0 {
		baseIndent = (level + 1) * 24
	}
	markerW := nativeWordListMarkerWidth * zoom
	if marker := p.List.Marker; marker != "" {
		if extra := float32(utf8.RuneCountInString(marker)) * nativeWordBaseFontPx(zoom) * 0.55; extra > markerW {
			markerW = extra
		}
	}
	padLeft := float32(baseIndent)*zoom - markerW
	if padLeft < 0 {
		padLeft = 0
	}
	padRight := float32(p.MarginRight) * zoom
	host := ui.Row(c.Key(key)).FillWidth().MarginTop(top).MarginBottom(bottom).
		PaddingLeft(padLeft).PaddingRight(padRight).AlignItems(ui.Start)
	if p.Background != "" && pbg.A > 0 {
		host.Background(pbg)
	}
	host.Children(func() {
		marker := ui.Text(c, p.List.Marker).Font(nativeWordDefaultFont).FontSize(nativeWordBaseFontPx(zoom)).
			TextColor(nativeWordTextColor).Width(markerW).Shrink(0).TextAlign(ui.End).
			PaddingRight(nativeWordListMarkerGap * zoom).Unselectable()
		if lh := nativeWordLineHeightValue(p); lh > 0 {
			marker.LineHeight(lh)
		} else if p.LineHeightPx > 0 {
			marker.FixedLineHeight(float32(p.LineHeightPx) * zoom)
		} else {
			marker.LineHeight(nativeWordBaseLineHeight)
		}
		content := ui.Column(c.Key(key + ":c")).Grow(1).MinWidth(0)
		if p.BorderBottom {
			content.BorderWidth(0, 0, 1, 0).BorderColor(borderCol).PaddingBottom(2 * zoom)
		}
		content.Children(func() {
			avail := availWidth - padLeft - markerW - padRight
			if avail < 30*zoom {
				avail = 30 * zoom
			}
			a.viewNativeWordRichText(c, pt, doc, p, key+":rt", avail, align, header, 0)
		})
	})
	return host
}

func nativeWordRunHasLink(run preview.WordRun) bool {
	return strings.TrimSpace(run.Link) != ""
}

func nativeWordBuildRunSpan(run preview.WordRun, fontSeg nativeWordFontSegment, zoom float32, highlight bool, header bool, link bool) ui.Span {
	color := nativeWordColor(run.Color, nativeWordTextColor)
	if link {
		linkColor := nativeWordLinkColor
		if run.Color != "" {
			linkColor = nativeWordColor(run.Color, linkColor)
		}
		color = linkColor
	}
	weight := 0
	if header {
		weight = 600
	}
	if run.Bold {
		weight = 700
	}
	span := ui.Span{
		Text:          fontSeg.Text,
		Font:          fontSeg.Font,
		Size:          nativeWordFontSizePx(run, zoom),
		Weight:        weight,
		Italic:        run.Italic,
		Color:         color,
		Underline:     run.Underline || link,
		Strikethrough: run.Strike,
		BaselineShift: nativeWordBaselineShift(run, zoom),
	}
	if run.Background != "" {
		if bg := nativeWordColor(run.Background, ui.Transparent); bg.A > 0 {
			span.Background = bg
		}
	}
	if highlight {
		span.Background = nativeWordHighlightColor
		span.Radius = 2 * zoom
	}
	return span
}

type nativeWordImageObject struct {
	img   preview.WordImage
	entry *nativeWordImageEntry
}

func (a *App) viewNativeWordRichText(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, p *preview.WordParagraph, key string, availWidth float32, align ui.Align, header bool, textIndent int) {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	if availWidth < 20*zoom {
		availWidth = 20 * zoom
	}
	baseSize := nativeWordBaseFontPx(zoom)
	rich := ui.RichText(c.Key(key)).FillWidth().
		Font(nativeWordDefaultFont).FontSize(baseSize).TextColor(nativeWordTextColor).TextAlign(align)
	if header {
		rich.FontWeight(600)
	}
	if lh := nativeWordLineHeightValue(p); lh > 0 {
		rich.LineHeight(lh)
	} else if p.LineHeightPx > 0 {
		rich.FixedLineHeight(float32(p.LineHeightPx) * zoom)
	} else {
		rich.LineHeight(nativeWordBaseLineHeight)
	}

	objects := map[int]nativeWordImageObject{}
	emittedRunes := 0
	indent := float32(0)
	if textIndent > 0 && len(p.Runs) > 0 {
		indent = float32(textIndent) * zoom
		if maxIndent := availWidth - 20*zoom; maxIndent > 0 && indent > maxIndent {
			indent = maxIndent
		}
		if indent > 0 {
			objects[0] = nativeWordImageObject{}
			emittedRunes = 1
		}
	}
	matches := doc.searchByPara[p]
	rawOffset := 0
	rich.Children(func() {
		if indent > 0 {
			ui.RichText(c, ui.Span{Text: "\uFFFC", ObjectWidth: indent, ObjectHeight: 0}).Unselectable()
		}
		if len(p.Runs) == 0 {
			ui.RichText(c, ui.Span{Text: "\u00A0", Font: nativeWordDefaultFont, Size: baseSize, Color: nativeWordTextColor})
			return
		}
		for ri := range p.Runs {
			run := p.Runs[ri]
			runRunes := utf8.RuneCountInString(run.Text)
			if run.Image != nil {
				img := *run.Image
				entry := a.ensureNativeWordImage(pt, doc, &img)
				if entry != nil && entry.missing {
					missing := a.t("preview.word_image_unavailable")
					span := ui.Span{
						Text:       missing,
						Font:       nativeWordDefaultFont,
						Size:       baseSize * 0.9,
						Color:      nativeWordMutedTextColor,
						Background: nativeWordTableHeaderColor,
						PaddingX:   3 * zoom,
						PaddingY:   1 * zoom,
						Radius:     4 * zoom,
					}
					ui.RichText(c, span)
					emittedRunes += utf8.RuneCountInString(missing)
				} else {
					w, h := nativeWordImageDisplaySize(img, entry, zoom, availWidth)
					objIdx := emittedRunes
					objects[objIdx] = nativeWordImageObject{img: img, entry: entry}
					emittedRunes++
					objSpan := ui.Span{Text: "\uFFFC", ObjectWidth: w, ObjectHeight: h}
					if nativeWordRunHasLink(run) {
						linkEl := ui.Link(c, "", "")
						linkEl.Cursor(ui.CursorPointer)
						linkEl.Children(func() {
							ui.RichText(c, objSpan).Unselectable()
						})
						if linkEl.Clicked() {
							a.handleNativeWordLink(pt, doc, run.Link, run.LinkKind)
						}
					} else {
						ui.RichText(c, objSpan).Unselectable()
					}
				}
				rawOffset += runRunes
				continue
			}
			if run.Text == "" {
				rawOffset += runRunes
				continue
			}
			segs := nativeWordSplitRunSegments(run.Text, rawOffset, matches)
			for _, seg := range segs {
				segText := nativeWordApplyCaps(seg.Text, run.Caps)
				if segText == "" {
					continue
				}
				fontSegs := nativeWordFontSegments(segText, run)
				for _, fs := range fontSegs {
					if fs.Text == "" {
						continue
					}
					link := nativeWordRunHasLink(run)
					span := nativeWordBuildRunSpan(run, fs, zoom, seg.Highlight, header, link)
					if link {
						linkEl := ui.Link(c, "", "")
						linkEl.Cursor(ui.CursorPointer)
						linkEl.Children(func() {
							ui.RichText(c, span)
						})
						if linkEl.Clicked() {
							a.handleNativeWordLink(pt, doc, run.Link, run.LinkKind)
						}
					} else {
						ui.RichText(c, span)
					}
					emittedRunes += utf8.RuneCountInString(fs.Text)
				}
			}
			rawOffset += runRunes
		}
	})
	if len(objects) > 0 {
		rich.DrawObjects(func(painter *ui.Painter, at int, r ui.Rect) {
			obj, ok := objects[at]
			if !ok {
				return
			}
			if obj.entry == nil {
				return // text-indent placeholder
			}
			if obj.entry.bmp != nil {
				painter.Image(obj.entry.bmp, r, ui.Contain)
				return
			}
			// Still loading: paint a quiet placeholder box.
			radius := 4 * zoom
			painter.Fill(r, nativeWordImagePlaceholder, radius)
			painter.StrokeDashed(r, nativeWordImageBorderColor, radius, zoom)
		})
	}
}

func (a *App) viewNativeWordTable(c *ui.Context, pt *PreviewTab, doc *nativeWordDoc, tbl *preview.WordTable, availWidth float32, key string) ui.Element {
	zoom := doc.zoom
	if zoom <= 0 {
		zoom = 1
	}
	layout := nativeWordLayoutTable(*tbl, availWidth, zoom)
	padX := nativeWordTablePadX * zoom
	padY := nativeWordTablePadY * zoom
	wrap := ui.Column(c.Key(key + ":wrap")).FillWidth().MarginTop(6 * zoom).MarginBottom(8 * zoom)

	buildGrid := func() {
		tracks := make([]ui.Track, layout.Cols)
		for i := range tracks {
			w := float32(30 * zoom)
			if i < len(layout.Widths) {
				w = layout.Widths[i]
			}
			tracks[i] = ui.Fixed(w)
		}
		grid := ui.Grid(c.Key(key+":grid")).Gap(0).ColumnTracks(tracks...).
			Width(layout.TableWidth).Shrink(0).
			BorderWidth(1, 0, 0, 1).BorderColor(nativeWordTableBorderColor)
		grid.Children(func() {
			for pi := range layout.Placements {
				pl := layout.Placements[pi]
				headerRow := pl.Row >= 0 && pl.Row < len(tbl.Rows) && tbl.Rows[pl.Row].Header
				bg := nativeWordPaperColor
				if pl.Cell.Background != "" {
					if c := nativeWordColor(pl.Cell.Background, ui.Transparent); c.A > 0 {
						bg = c
					}
				} else if headerRow {
					bg = nativeWordTableHeaderColor
				}
				cellW := float32(0)
				for c := pl.Col; c < pl.Col+pl.ColSpan && c < len(layout.Widths); c++ {
					cellW += layout.Widths[c]
				}
				innerW := cellW - 2*padX
				if innerW < 20*zoom {
					innerW = 20 * zoom
				}
				cellKey := fmt.Sprintf("%s:cell:%d:%d", key, pl.Row, pl.Col)
				cellCol := ui.Column(c.Key(cellKey)).
					RowStart(pl.Row+1).ColumnStart(pl.Col+1).
					ColumnSpan(pl.ColSpan).RowSpan(pl.RowSpan).
					FillWidth().MinHeight(22*zoom).
					Padding(padY, padX).Background(bg).
					BorderWidth(0, 1, 1, 0).BorderColor(nativeWordTableBorderColor).
					AlignItems(ui.Stretch).Justify(nativeWordVerticalAlign(pl.Cell.VAlign))
				cellCol.Children(func() {
					if len(pl.Cell.Blocks) == 0 {
						ui.Box(c).Height(10 * zoom)
						return
					}
					for bi := range pl.Cell.Blocks {
						blk := &pl.Cell.Blocks[bi]
						cellBlockKey := fmt.Sprintf("%s:b%d", cellKey, bi)
						switch blk.Type {
						case "paragraph":
							if blk.Paragraph != nil {
								a.viewNativeWordParagraph(c, pt, doc, blk.Paragraph, innerW, headerRow, cellBlockKey)
							}
						case "table":
							if blk.Table != nil {
								a.viewNativeWordTable(c, pt, doc, blk.Table, innerW, cellBlockKey+":t")
							}
						}
					}
				})
			}
		})
	}

	if layout.TableWidth > availWidth+0.5 {
		wrap.Children(func() {
			ui.ScrollHorizontal(c.Key(key + ":scroll")).FillWidth().Children(func() {
				buildGrid()
			})
		})
	} else {
		wrap.Children(func() {
			buildGrid()
		})
	}
	return wrap
}
