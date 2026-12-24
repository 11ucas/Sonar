package mainwin

import (
	"fmt"
	"strings"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) previewUsesFloatingActions(pt *PreviewTab) bool {
	if pt == nil || pt.Plan.Entry.Path == "" || a.previewTabIsMetadataOnly(pt) {
		return false
	}
	if pt.Plan.Kind == preview.KindNative {
		return true
	}
	if pt.Plan.Entry.IsDir {
		return false
	}
	if pt.Plan.Kind != preview.KindWebView && pt.Plan.Kind != preview.KindCLI {
		return false
	}
	if preview.IsReadonlyDataPlugin(pt.Plan.PluginID) {
		return true
	}
	return pt.isArchive() || pt.isMediaImage()
}

// previewUsesTopImageControls reports whether pt shows the floating
// top-center icon group (zoom out / zoom in / rotate / view). It only
// applies in preview mode, never over the meta-info inspector.
func (a *App) previewUsesTopImageControls(pt *PreviewTab) bool {
	return pt != nil && pt.isMediaImage() && !pt.ShowInspector
}

// previewFloatingActionsVisible mirrors the content switch in
// viewPreviewContentWithDropZones: the group floats over real preview
// content, native inspector/directory fallbacks, and over the inspector
// (so Preview can switch back), but not over placeholders, skeletons, or
// incompatible-plugin cards.
func (a *App) previewFloatingActionsVisible(dirTab *Tab, pt *PreviewTab) bool {
	if pt == nil || pt.Path == "" || pt.Plan.Entry.Path == "" {
		return false
	}
	if dirTab != nil && !pt.Pinned && (dirTab.browsingSkeletonVisible() || (dirTab.browsingResultsPending() && len(dirTab.Filtered) == 0) || dirTab.ErrMsg != "" || dirTab.DirAccess != nil) {
		return false
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return false
	}
	if pt.Plan.Kind == preview.KindIncompatible {
		return false
	}
	return pt.needsWebView() || pt.ShowInspector || pt.Plan.Kind == preview.KindNative
}

func (a *App) isNativeOnlyFloatingPreview(pt *PreviewTab) bool {
	return pt != nil && pt.Plan.Kind == preview.KindNative && pt.NativeTextBody == ""
}

func (a *App) viewPreviewFloatingActions(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	isPreview := !pt.ShowInspector
	isMetadata := pt.ShowInspector

	host := ui.Box(c.Key(fmt.Sprintf("preview-fab-host:%d", pt.ID))).
		Absolute().Left(0).Right(0).Bottom(previewFABBottom).Height(previewFABHeight).PassThrough()
	host.Children(func() {
		col := ui.Column(c).FillWidth().FillHeight().AlignItems(ui.Center).Justify(ui.End)
		col.Children(func() {
			grp := ui.Row(c.Key(fmt.Sprintf("preview-fab:%d", pt.ID))).
				Height(previewFABHeight).Shrink(0).MaxWidthPercent(98).Padding(3).Radius(99).Gap(2).AlignItems(ui.Center)
			a.stylePreviewFABGroup(c, grp, a.previewFABUsesNativeGlass(pt))
			grp.Children(func() {
				if a.isNativeOnlyFloatingPreview(pt) {
					a.viewPreviewFABOpenExternalButton(c, dirTab, pane, pt)
					a.viewPreviewFABDivider(c)
					a.viewPreviewFABMoreButton(c, dirTab, pane, pt)
					return
				}
				if pt.isArchive() {
					a.viewPreviewFABExtractButton(c, dirTab, pane, pt)
				} else {
					a.viewPreviewFABButton(c, dirTab, pane, pt, "preview", a.t("preview.tab_preview"), theme.IconPreview, isPreview)
				}
				if pt.isMediaImage() {
					a.viewPreviewFABEditButton(c, dirTab, pane, pt)
				}
				a.viewPreviewFABDivider(c)
				metaLabel := a.t("preview.fab_metadata")
				isMetaView := isMetadata
				if pt.isArchive() || pt.isMediaImage() {
					metaLabel = a.t("preview.fab_meta_info")
				}
				a.viewPreviewFABButton(c, dirTab, pane, pt, "metadata", metaLabel, theme.IconInfo, isMetaView)
				a.viewPreviewFABDivider(c)
				a.viewPreviewFABMoreButton(c, dirTab, pane, pt)
			})
		})
	})
}

func (a *App) previewFABPillButton(c *ui.Context, key, animPrefix, label string, icon *ui.SVG, active, disabled bool, lensKey string, maxWidth float32) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Row(c.Key(key)).
		Height(28).PaddingX(7).Radius(99).Gap(5).AlignItems(ui.Center).Justify(ui.Center).
		Label(label).Role(ui.RoleButton).Disabled(disabled)
	if maxWidth > 0 {
		b.MaxWidth(maxWidth).Shrink(1).MinWidth(0)
	} else {
		b.Shrink(0)
	}
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetFg = p.TextPrimary
	} else if disabled {
		targetFg = p.TextMuted
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor(animPrefix+"-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor(animPrefix+"-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		if active && lensKey != "" {
			a.glassLensIndicator(c, lensKey, 99)
		}
		ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		txt := ui.Text(c, label).FontSize(12).TextColor(fg).SingleLine()
		if maxWidth > 0 {
			txt.TruncateMiddle().Shrink(1).MinWidth(0)
		}
	})
	return b
}

func (a *App) viewPreviewFABButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, id string, label string, icon *ui.SVG, active bool) ui.Element {
	b := a.previewFABPillButton(
		c,
		fmt.Sprintf("preview-fab-btn:%d:%s", pt.ID, id),
		"fab",
		label,
		icon,
		active,
		false,
		fmt.Sprintf("preview-fab-lens:%d", pt.ID),
		0,
	)
	if b.Clicked() {
		a.markWindowInteracted()
		a.focusPreviewPaneForFAB(dirTab, pane)
		switch id {
		case "preview":
			if pt.ShowInspector {
				pt.ShowInspector = false
			}
			if pt.needsWebView() {
				a.ensureTabWebView(pt)
			}
			a.syncTabAdaptivePreviewWidth(dirTab, 0)
		case "metadata":
			if pt.isArchive() || pt.isMediaImage() {
				a.toggleFABMetaInfo(pt)
			} else if !pt.ShowInspector && !pt.Plan.Entry.IsDir {
				pt.ShowInspector = true
			}
			a.syncTabAdaptivePreviewWidth(dirTab, 0)
		}
	}
	return b
}

func (a *App) viewPreviewFABOpenExternalButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	label := a.previewOpenExternalLabel(pt.Plan.Entry)
	isLocal := pt.Plan.Entry.HostID == provider.LocalHostID
	b := a.previewFABPillButton(
		c,
		fmt.Sprintf("preview-fab-btn:%d:external", pt.ID),
		"fab-ext",
		label,
		theme.IconExternal,
		false,
		!isLocal,
		"",
		180,
	)
	a.glassTooltip(c, b, label)
	if isLocal && b.Clicked() {
		a.openPreviewExternal(dirTab, pane, pt)
	}
}

func (a *App) viewPreviewFABDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(16).Shrink(0).Background(a.palette.BorderDefault.Alpha(0.7))
}

func (a *App) viewPreviewFABMoreButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	label := a.t("preview.fab_more")
	b := a.previewFABPillButton(
		c,
		fmt.Sprintf("preview-fab-btn:%d:more", pt.ID),
		"fab-more",
		label,
		theme.IconMore,
		false,
		false,
		"",
		0,
	)
	isLocal := pt.Plan.Entry.HostID == provider.LocalHostID
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		termLabel, termIcon := a.terminalMenuLabelAndIcon()
		if a.isNativeOnlyFloatingPreview(pt) {
			if m.Item(termLabel).Icon(termIcon).Disabled(!isLocal).Chosen() {
				a.focusPreviewPaneForFAB(dirTab, pane)
				a.openInTerminal(pt.Plan.Entry.Path, pt.Plan.Entry.IsDir)
			}
			if dirTab != nil && dirTab.PreviewRoot != nil && pane != nil {
				canSplit := dirTab.PreviewRoot.leafCount() < maxPreviewPanes
				m.Separator()
				if a.menuShortcut(m.Item(a.t("preview.menu_split_right")), shortcut.ActionSplitPreviewRight).Disabled(!canSplit).Chosen() {
					a.splitPreviewTab(pane.ID, pt.ID, SplitHorizontal)
				}
				if a.menuShortcut(m.Item(a.t("preview.menu_split_down")), shortcut.ActionSplitPreviewDown).Disabled(!canSplit).Chosen() {
					a.splitPreviewTab(pane.ID, pt.ID, SplitVertical)
				}
			}
			return
		}
		if m.Item(a.previewOpenExternalLabel(pt.Plan.Entry)).Disabled(!isLocal).Chosen() {
			a.openPreviewExternal(dirTab, pane, pt)
		}
		if !pt.isArchive() && !pt.isMediaImage() && m.Item(termLabel).Icon(termIcon).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.openInTerminal(pt.Plan.Entry.Path, pt.Plan.Entry.IsDir)
		}
	}, a.previewToolbarMenuButtonOptions())
}

// toggleFABMetaInfo switches archive/media previews between WebView content
// and the native meta-info inspector.
func (a *App) toggleFABMetaInfo(pt *PreviewTab) {
	if pt == nil || pt.Plan.Entry.IsDir {
		return
	}
	pt.ShowInspector = !pt.ShowInspector
	if !pt.ShowInspector && pt.needsWebView() {
		a.ensureTabWebView(pt)
	}
}

// viewPreviewFABExtractButton is the first bottom-group button for
// archives: a menu that asks the archive plugin page to extract.
func (a *App) viewPreviewFABExtractButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	label := a.t("preview.fab_extract_to")
	b := a.previewFABPillButton(
		c,
		fmt.Sprintf("preview-fab-btn:%d:extract", pt.ID),
		"fab-extract",
		label,
		theme.IconExtract,
		false,
		false,
		"",
		0,
	)
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		if m.Item(a.t("preview.fab_extract_here")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fab-extract", map[string]any{"type": "menu", "option": "sibling"})
		}
		if m.Item(a.t("preview.fab_extract_pick")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fab-extract", map[string]any{"type": "menu", "option": "pick"})
		}
	}, a.previewToolbarMenuButtonOptions())
}

func (a *App) focusPreviewPaneForFAB(dirTab *Tab, pane *PreviewPane) {
	if dirTab != nil && pane != nil {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
	}
}

// viewPreviewImageTopControls floats four icon buttons 20px below the
// content top, horizontally centered with 5px gaps: zoom out, zoom in,
// rotate 90°, and view mode. Clicks dispatch directly to the media WebView.
func (a *App) viewPreviewImageTopControls(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	host := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-host:%d", pt.ID))).
		Absolute().Left(0).Right(0).Top(previewFABBottom).Height(previewFABHeight).PassThrough()
	host.Children(func() {
		col := ui.Row(c).FillWidth().FillHeight().Justify(ui.Center).AlignItems(ui.Start)
		col.Children(func() {
			grp := ui.Row(c.Key(fmt.Sprintf("preview-fab-top:%d", pt.ID))).
				Height(previewFABHeight).Shrink(0).Padding(3).Radius(99).Gap(5).AlignItems(ui.Center)
			a.stylePreviewFABGroup(c, grp, a.previewFABUsesNativeGlass(pt))
			grp.Children(func() {
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "zoom-out", theme.IconZoomOut, a.t("preview.fab_zoom_out"), nil)
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "zoom-in", theme.IconZoomIn, a.t("preview.fab_zoom_in"), nil)
				a.viewPreviewTopIconButton(c, dirTab, pane, pt, "rotate", theme.IconRotate, a.t("preview.fab_rotate"), nil)
				a.viewPreviewTopViewButton(c, dirTab, pane, pt)
			})
		})
	})
}

func (a *App) viewPreviewTopIconButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, id string, icon *ui.SVG, tip string, _ any) {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-btn:%d:%s", pt.ID, id))).
		Size(28, 28).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
		Label(tip).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-top-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-top-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
	if b.Clicked() {
		a.markWindowInteracted()
		a.focusPreviewPaneForFAB(dirTab, pane)
		a.dispatchPreviewToolbarAction(pt, id, map[string]any{"type": "click"})
	}
}

func (a *App) viewPreviewTopViewButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	p := a.palette
	prefs := c.Preferences()
	tip := a.t("preview.fab_view_mode")
	b := ui.Box(c.Key(fmt.Sprintf("preview-fab-top-btn:%d:fit", pt.ID))).
		Size(28, 28).Radius(99).AlignItems(ui.Center).Justify(ui.Center).
		Label(tip).Role(ui.RoleButton).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("fab-top-view-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("fab-top-view-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, theme.IconFit).Size(15, 15).TextColor(fg)
	})
	b.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		if m.Item(a.t("preview.fab_fit_view")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "fit"})
		}
		if m.Item(a.t("preview.fab_actual_size")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "fit", map[string]any{"type": "menu", "option": "actual-size"})
		}
		if m.Item(a.t("preview.fab_rotate")).Chosen() {
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.dispatchPreviewToolbarAction(pt, "rotate", map[string]any{"type": "click"})
		}
	}, a.previewToolbarMenuButtonOptions())
}

func (a *App) viewPreviewIncompatiblePlugin(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	name := pt.Plan.PluginName
	if name == "" {
		name = pt.Plan.PluginID
	}
	ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		card := ui.Column(c).Width(520).MaxWidthPercent(90).Padding(18, 20).Gap(10).Radius(10).
			Background(p.BgSidebar).Border(1, p.BorderDefault)
		card.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Size(28, 28).Radius(7).Background(p.BgActive).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, theme.IconInfo).Size(15, 15).TextColor(p.AccentWarning)
				})
				ui.Text(c, a.t("preview.incompatible_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
			})
			ui.Text(c, a.tf("preview.incompatible_desc", name, preview.ToolbarProtocolVersion)).
				FontSize(12.5).TextColor(p.TextSecondary)
			if pt.Plan.PluginPath != "" {
				ui.Box(c).FillWidth().Padding(7, 9).Radius(6).Background(p.BgCanvas).
					Border(1, p.BorderSubtle).Children(func() {
					a.glassTooltip(c, ui.Text(c, pt.Plan.PluginPath).Font("DejaVu Sans Mono").FontSize(11).
						TextColor(p.TextMuted).SingleLine().TruncateMiddle(), pt.Plan.PluginPath)
				})
			}
			ui.Text(c, a.tf("preview.incompatible_protocol", preview.ToolbarProtocolVersion)).
				FontSize(11.5).TextColor(p.TextMuted)
		})
	})
}

func (a *App) viewPreviewDropOverlay(c *ui.Context, zone PreviewDropZone, isTabMove bool) {
	p := a.palette
	fill := p.AccentInfo.Alpha(0.16)
	border := p.AccentInfo

	ov := ui.Box(c).Absolute().Radius(8).Background(fill).Border(2, border).
		AlignItems(ui.Center).Justify(ui.Center).ZIndex(50)

	var labelKey string
	var arrow string
	switch zone {
	case DropZoneLeft:
		ov.Left(6).Top(6).Bottom(6).WidthPercent(48)
		labelKey = "preview.drop_split_left"
		arrow = "← "
	case DropZoneRight:
		ov.Right(6).Top(6).Bottom(6).WidthPercent(48)
		labelKey = "preview.drop_split_right"
		arrow = "→ "
	case DropZoneTop:
		ov.Left(6).Right(6).Top(6).HeightPercent(48)
		labelKey = "preview.drop_split_top"
		arrow = "↑ "
	case DropZoneBottom:
		ov.Left(6).Right(6).Bottom(6).HeightPercent(48)
		labelKey = "preview.drop_split_bottom"
		arrow = "↓ "
	default:
		ov.Left(6).Right(6).Top(6).Bottom(6)
		if isTabMove {
			labelKey = "preview.drop_move_tab"
		} else {
			labelKey = "preview.drop_new_tab"
		}
	}

	ov.Children(func() {
		ui.Box(c).Padding(6, 12).Radius(99).Background(p.BgElevated).Border(1, border).Children(func() {
			ui.Text(c, arrow+a.t(labelKey)).FontSize(12).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		})
	})
}

func (a *App) viewPreviewEmptyPlaceholder(c *ui.Context) {
	p := a.palette
	ui.Column(c).Fill().Padding(24).Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Box(c).Padding(12).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconPreview).Size(24, 24).TextColor(p.TextMuted)
		})
		ui.Text(c, a.t("preview.empty_title")).FontSize(13.5).FontWeight(500).TextColor(p.TextSecondary)
		ui.Text(c, a.t("preview.empty_hint")).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
	})
}

func (a *App) viewNativePreviewFallback(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	p := a.palette
	ent := pt.Plan.Entry
	if pt.NativeTextBody != "" {
		lines := strings.Split(pt.NativeTextBody, "\n")
		if len(lines) > 40 {
			lines = lines[:40]
		}
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 14, previewFABBottomClearance, 14).Gap(2).Children(func() {
				for idx, line := range lines {
					ui.Row(c).FillWidth().Gap(12).Children(func() {
						ui.Text(c, fmt.Sprintf("%3d", idx+1)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).Width(28).TextAlign(ui.End)
						ui.Text(c, strings.ReplaceAll(line, "\t", "    ")).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine().Grow(1)
					})
				}
			})
		})
		return
	}

	if ent.Path != "" {
		a.viewNativeFileInspector(c, dirTab, pt)
		return
	}

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(24, 24, previewFABBottomClearance, 24).Gap(12).AlignItems(ui.Start).Children(func() {
			if ent.Path == "" {
				ui.Text(c, a.t("preview.no_selection")).FontSize(13).TextColor(p.TextMuted)
				return
			}
			if a.isLocalMacApp(ent) {
				ui.Box(c).Padding(10).Radius(12).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					a.viewFileIcon(c, ent, 48, 128)
				})
			} else {
				ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
					a.viewFileIcon(c, ent, 28, 64)
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.entryDisplayName(ent)).FontSize(15).FontWeight(500).TextColor(p.TextPrimary).
					SingleLine().TruncateMiddle().Shrink(1).MinWidth(0)
				a.viewPreviewDirPermissionAction(c, dirTab, pt)
			})
			if ent.IsDir {
				if pt.DirSummary != "" {
					ui.Text(c, pt.DirSummary).FontSize(12.5).TextColor(p.TextSecondary)
				} else if pt.MetaSkeleton {
					a.skeletonBar(c, 4).Width(112).Height(12)
				}
			}
			a.kvRow(c, a.t("inspector.path"), entryDisplaySourcePath(ent))
			a.kvRow(c, a.t("inspector.size"), a.entryDisplaySizeText(ent))
			a.kvRow(c, a.t("inspector.type"), ent.MimeType)
			a.kvRow(c, a.t("inspector.modified"), a.tr.AbsTime(ent.ModTime, "2006-01-02 15:04:05"))
			a.viewSyncInspectorSection(c, ent)
		})
	})
}
