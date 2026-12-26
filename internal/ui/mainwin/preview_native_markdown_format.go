package mainwin

import (
	"fmt"
	"sort"
	"strings"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/richtext"
)

var (
	mdFmtOrderedListIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><line x1="10" y1="6" x2="20" y2="6"/><line x1="10" y1="12" x2="20" y2="12"/><line x1="10" y1="18" x2="20" y2="18"/><path d="M4 5h1v4M3.5 9h2M3.5 13.4c.4-.8 1.9-.8 1.9.1 0 .7-1.9 1.4-1.9 2.5h2"/></svg>`))
	mdFmtTaskListIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><polyline points="7 12 10.5 15.5 17 8.5"/></svg>`))
	mdFmtQuoteIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 7h5v5H7.2c0 2.2-.7 3.8-2.7 4.8M14 7h5v5h-2.8c0 2.2-.7 3.8-2.7 4.8"/></svg>`))
	mdFmtTableIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 10h18M9 10v10M15 10v10"/></svg>`))
	mdFmtLinkIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.1 0l2-2a5 5 0 0 0-7.1-7.1l-1.1 1.1"/><path d="M14 11a5 5 0 0 0-7.1 0l-2 2a5 5 0 0 0 7.1 7.1l1.1-1.1"/></svg>`))
	mdFmtCodeBlockIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="3"/><polyline points="9 9 6 12 9 15"/><polyline points="15 9 18 12 15 15"/></svg>`))
)

func (a *App) mdFormatBarButton(c *ui.Context, key, tip string, active, disabled bool, build func()) ui.Element {
	p := a.palette
	b := ui.ButtonBase(c.Key(key)).KeepFocus().Size(26, 26).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Label(tip).Disabled(disabled)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	a.glassTooltip(c, b, tip)
	bg := ui.Transparent
	switch {
	case active:
		bg = p.BgActive
	case !disabled && b.Hovered():
		bg = p.BgHover
	}
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(build)
	return b
}

func (a *App) mdFormatTextButton(c *ui.Context, key, tip, label string, size float32, weight int, italic, strike, active, disabled bool, onClick func()) ui.Element {
	p := a.palette
	b := a.mdFormatBarButton(c, key, tip, active, disabled, func() {
		col := p.TextPrimary
		if disabled {
			col = p.TextMuted.Alpha(0.45)
		}
		t := ui.Text(c, label).FontSize(size).FontWeight(weight).TextColor(col)
		if italic {
			t.Italic()
		}
		if strike {
			t.Strikethrough()
		}
	})
	if !disabled && b.Clicked() && onClick != nil {
		onClick()
	}
	return b
}

func (a *App) mdFormatIconButton(c *ui.Context, key, tip string, icon *ui.SVG, active, disabled bool, onClick func()) ui.Element {
	p := a.palette
	b := a.mdFormatBarButton(c, key, tip, active, disabled, func() {
		col := p.TextPrimary
		if disabled {
			col = p.TextMuted.Alpha(0.45)
		}
		ui.Icon(c, icon).Size(15, 15).TextColor(col)
	})
	if !disabled && b.Clicked() && onClick != nil {
		onClick()
	}
	return b
}

func (a *App) mdFormatSeparator(c *ui.Context) {
	ui.Box(c).Width(1).Height(17).Shrink(0).Margin(0, 4, 0, 4).Background(a.palette.BorderDefault.Alpha(0.65))
}

func (a *App) mdFormatMenuButton(c *ui.Context, key, tip, label string, minW, maxW float32, disabled bool, build func(*ui.Menu)) ui.Element {
	p := a.palette
	b := ui.ButtonBase(c.Key(key)).Height(26).PaddingX(7).Radius(5).Gap(4).AlignItems(ui.Center).Label(tip).Disabled(disabled)
	a.glassTooltip(c, b, tip)
	if minW > 0 {
		b.MinWidth(minW)
	}
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	if !disabled && b.Hovered() {
		b.Background(p.BgHover)
	}
	col := p.TextPrimary
	if disabled {
		col = p.TextMuted.Alpha(0.45)
	}
	b.Children(func() {
		t := ui.Text(c, label).FontSize(12).TextColor(col).SingleLine()
		if maxW > 0 {
			t.MaxWidth(maxW).Shrink(1).MinWidth(0)
		}
		ui.Icon(c, theme.IconChevronDown).Size(10, 10).TextColor(p.TextMuted.Alpha(0.8))
	})
	if !disabled {
		b.PopoverMenuButton(build)
	}
	return b
}

func (a *App) mdFormatIconMenuButton(c *ui.Context, key, tip string, icon *ui.SVG, active, disabled bool, build func(*ui.Menu)) ui.Element {
	p := a.palette
	b := ui.ButtonBase(c.Key(key)).KeepFocus().Size(26, 26).Radius(5).AlignItems(ui.Center).Justify(ui.Center).Label(tip).Disabled(disabled)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	a.glassTooltip(c, b, tip)
	bg := ui.Transparent
	switch {
	case active:
		bg = p.BgActive
	case !disabled && b.Hovered():
		bg = p.BgHover
	}
	if bg.A > 0 {
		b.Background(bg)
	}
	col := p.TextPrimary
	if disabled {
		col = p.TextMuted.Alpha(0.45)
	}
	b.Children(func() { ui.Icon(c, icon).Size(15, 15).TextColor(col) })
	if !disabled {
		b.PopoverMenuButton(build)
	}
	return b
}

func nativeMarkdownHeadingLabel(a *App, f richtext.Formatting) string {
	if f.ParagraphsMixed || f.Paragraph.Row != richtext.NoRow {
		return a.t("preview.md_format_body")
	}
	if f.Paragraph.Heading >= 1 && f.Paragraph.Heading <= 6 {
		return a.tf("preview.md_format_heading_n", f.Paragraph.Heading)
	}
	return a.t("preview.md_format_body")
}

func (a *App) viewNativeMarkdownFormatBar(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) {
	if doc.richDoc == nil {
		return
	}
	p := a.palette
	fs := doc.richDoc.Formatting()
	tableCtx := nativeMarkdownTableContextFor(doc.richDoc)
	bar := ui.Column(c.Key(fmt.Sprintf("native-md-fmtbar:%d", pt.ID))).FillWidth().Background(p.BgSidebar).
		BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)

	var linkAnchor ui.Element
	bar.Children(func() {
		ui.ScrollHorizontal(c).FillWidth().Height(38).PaddingX(10).Scrollbars(false).AlignItems(ui.Center).Gap(2).Children(func() {
			// Block style.
			headingLabel := nativeMarkdownHeadingLabel(a, fs)
			a.mdFormatMenuButton(c, fmt.Sprintf("md-fmt:%d:heading", pt.ID), a.t("preview.md_format_style"), headingLabel, 62, 96, false, func(m *ui.Menu) {
				for lvl := 0; lvl <= 6; lvl++ {
					label := a.t("preview.md_format_body")
					if lvl > 0 {
						label = a.tf("preview.md_format_heading_n", lvl)
					}
					active := !fs.ParagraphsMixed && fs.Paragraph.Heading == lvl && fs.Paragraph.Row == richtext.NoRow
					if m.Item(label).Checked(active).Chosen() {
						a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.SetHeading(lvl) })
					}
				}
			})
			a.mdFormatSeparator(c)
			// Inline formats.
			a.mdFormatTextButton(c, fmt.Sprintf("md-fmt:%d:bold", pt.ID), a.t("preview.md_format_bold"), "B", 13, 750, false, false, fs.Bold == richtext.FormatOn, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleBold() })
			})
			a.mdFormatTextButton(c, fmt.Sprintf("md-fmt:%d:italic", pt.ID), a.t("preview.md_format_italic"), "I", 13, 500, true, false, fs.Italic == richtext.FormatOn, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleItalic() })
			})
			a.mdFormatTextButton(c, fmt.Sprintf("md-fmt:%d:strike", pt.ID), a.t("preview.md_format_strike"), "S", 13, 550, false, true, fs.Strikethrough == richtext.FormatOn, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleStrikethrough() })
			})
			a.mdFormatTextButton(c, fmt.Sprintf("md-fmt:%d:code", pt.ID), a.t("preview.md_format_code"), "</>", 11, 600, false, false, fs.Code == richtext.FormatOn, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleCode() })
			})
			linkActive := fs.Link != ""
			linkAnchor = a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:link", pt.ID), a.t("preview.md_format_link"), mdFmtLinkIcon, linkActive, false, func() {
				if doc.linkOpen {
					doc.linkOpen = false
				} else {
					a.openNativeMarkdownLinkPopover(pt, doc)
				}
				if a.win != nil {
					a.win.Invalidate()
				}
			})
			a.mdFormatSeparator(c)
			// Lists.
			a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:ul", pt.ID), a.t("preview.md_format_bullets"), theme.IconList, !fs.ParagraphsMixed && fs.Paragraph.List == richtext.Bullets, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleList(richtext.Bullets) })
			})
			a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:ol", pt.ID), a.t("preview.md_format_numbers"), mdFmtOrderedListIcon, !fs.ParagraphsMixed && fs.Paragraph.List == richtext.Numbers, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleList(richtext.Numbers) })
			})
			a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:task", pt.ID), a.t("preview.md_format_tasks"), mdFmtTaskListIcon, !fs.ParagraphsMixed && fs.Paragraph.List == richtext.Tasks, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleList(richtext.Tasks) })
			})
			a.mdFormatSeparator(c)
			// Quote, code block, language.
			a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:quote", pt.ID), a.t("preview.md_format_quote"), mdFmtQuoteIcon, !fs.ParagraphsMixed && fs.Paragraph.Quote, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleQuote() })
			})
			a.mdFormatIconButton(c, fmt.Sprintf("md-fmt:%d:codeblock", pt.ID), a.t("preview.md_format_codeblock"), mdFmtCodeBlockIcon, !fs.ParagraphsMixed && fs.Paragraph.CodeBlock, false, func() {
				a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { d.ToggleCodeBlock() })
			})
			if fs.Paragraph.CodeBlock && !fs.ParagraphsMixed && !nativeMarkdownIsRawStyle(fs.Paragraph) {
				lang := nativeMarkdownCodeLanguage(fs.Paragraph)
				langLabel := a.t("preview.md_format_plain")
				if lang != "" {
					langLabel = lang
				}
				langs := editor.Languages()
				sort.Slice(langs, func(i, j int) bool { return langs[i].Name < langs[j].Name })
				a.mdFormatMenuButton(c, fmt.Sprintf("md-fmt:%d:lang", pt.ID), a.t("preview.md_format_language_tip"), langLabel, 0, 70, false, func(m *ui.Menu) {
					if m.Item(a.t("preview.md_format_plain")).Checked(lang == "").Chosen() {
						a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { nativeMarkdownSetCodeLanguage(d, "") })
					}
					m.Separator()
					for _, l := range langs {
						name := strings.ToLower(l.Name)
						if m.Item(l.Name).Checked(lang == name).Chosen() {
							a.applyNativeMarkdownRich(pt, doc, func(d *richtext.Document) { nativeMarkdownSetCodeLanguage(d, name) })
						}
					}
				})
			}
			a.mdFormatSeparator(c)
			// Table: one menu holds inserting a table and contextual row/column actions.
			a.mdFormatIconMenuButton(c, fmt.Sprintf("md-fmt:%d:table", pt.ID), a.t("preview.md_format_table"), mdFmtTableIcon, tableCtx.inTable, false, func(m *ui.Menu) {
				if m.Item(a.t("preview.md_format_table_insert")).Chosen() {
					a.applyNativeMarkdownTableAction(pt, doc, "insert")
				}
				if tableCtx.inTable {
					m.Separator()
					if m.Item(a.t("preview.md_format_table_row_above")).Disabled(tableCtx.rowIsHeader).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "row_above")
					}
					if m.Item(a.t("preview.md_format_table_row_below")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "row_below")
					}
					if m.Item(a.t("preview.md_format_table_col_left")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "col_left")
					}
					if m.Item(a.t("preview.md_format_table_col_right")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "col_right")
					}
					m.Separator()
					if m.Item(a.t("preview.md_format_table_del_row")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "delete_row")
					}
					if m.Item(a.t("preview.md_format_table_del_col")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "delete_col")
					}
					if m.Item(a.t("preview.md_format_table_del")).Chosen() {
						a.applyNativeMarkdownTableAction(pt, doc, "delete_table")
					}
				}
			})
		})
	})
	if linkAnchor.ID() != 0 {
		ui.Popover(c, linkAnchor, &doc.linkOpen, func() {
			a.viewNativeMarkdownLinkPopover(c, pt, doc)
		})
	}
}

func (a *App) mdPopoverButton(c *ui.Context, key, label string, primary bool, onClick func()) ui.Element {
	p := a.palette
	b := ui.ButtonBase(c.Key(key)).Height(26).PaddingX(10).Radius(6).AlignItems(ui.Center).Justify(ui.Center).Label(label)
	col := p.TextPrimary
	if primary {
		b.Background(p.AccentInfo)
		col = ui.RGB(255, 255, 255)
	} else if b.Hovered() {
		b.Background(p.BgHover)
	}
	b.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(col) })
	if b.Clicked() && onClick != nil {
		onClick()
	}
	return b
}

func (a *App) viewNativeMarkdownLinkPopover(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) {
	p := a.palette
	apply := ""
	submitted := false
	ui.Column(c.Key(fmt.Sprintf("md-link-pop:%d", pt.ID))).Width(330).Padding(10).Gap(8).Children(func() {
		inp := ui.TextInput(c, &doc.linkDraft).Grow(1).Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).CaretColor(p.AccentInfo).CaretWidth(inputCaretWidth).
			Placeholder(a.t("preview.md_link_placeholder"))
		field := ui.Row(c).Height(32).PaddingX(8).Gap(6).AlignItems(ui.Center).Background(p.BgInput).Border(1, p.BorderDefault).Radius(6)
		field.Children(func() {
			if doc.linkFocus {
				doc.linkFocus = false
				inp = inp.AutoFocus()
			}
			if inp.Submitted() {
				submitted = true
				apply = strings.TrimSpace(doc.linkDraft)
			}
		})
		if field.FocusWithin() {
			field.BorderColor(p.AccentInfo)
		}
		ui.Row(c).Justify(ui.End).Gap(6).Children(func() {
			if doc.linkAnchor != "" {
				a.mdPopoverButton(c, fmt.Sprintf("md-link-pop:%d:open", pt.ID), a.t("preview.md_link_open"), false, func() {
					url := doc.linkAnchor
					doc.linkOpen = false
					a.handleNativeMarkdownLink(pt, doc, url)
				})
				a.mdPopoverButton(c, fmt.Sprintf("md-link-pop:%d:remove", pt.ID), a.t("preview.md_link_remove"), false, func() {
					doc.linkAnchor = ""
					doc.linkDraft = ""
					a.applyNativeMarkdownLink(pt, doc, "", true)
				})
			}
			a.mdPopoverButton(c, fmt.Sprintf("md-link-pop:%d:apply", pt.ID), a.t("preview.md_link_apply"), true, func() {
				doc.linkOpen = false
				a.applyNativeMarkdownLink(pt, doc, strings.TrimSpace(doc.linkDraft), true)
			})
		})
	})
	if submitted {
		doc.linkOpen = false
		a.applyNativeMarkdownLink(pt, doc, apply, true)
	}
}
