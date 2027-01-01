package mainwin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

const (
	previewToolbarHeight   = float32(36)
	previewToolbarMoreH    = float32(34)
	previewToolbarIconSize = float32(26)
	previewToolbarIconGap  = float32(2)
	previewToolbarMainGap  = float32(3)
	previewToolbarModeW    = float32(52)

	previewToolbarHostInfo     = "__host_info"
	previewToolbarHostExternal = "__host_external"
	previewToolbarHostSplitR   = "__host_split_right"
	previewToolbarHostSplitD   = "__host_split_down"
	previewToolbarHostTerminal = "__host_terminal"
)

const (
	previewToolbarGroupPlugin = iota
	previewToolbarGroupFile
	previewToolbarGroupInfo
)

type previewToolbarLayout struct {
	width        float32
	primary      []preview.ToolbarItem
	secondary    []preview.ToolbarItem
	meta         []string
	showInfo     bool
	showExternal bool
	showMeta     bool
}

type previewToolbarEntry struct {
	label string
	group int
	host  string
	item  preview.ToolbarItem
}

func (a *App) viewPreviewUnifiedToolbar(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt == nil || pt.Plan.Entry.Path == "" {
		return
	}
	spec, _ := a.eng.Preview.Toolbar(pt.Plan.Token)
	layout := a.previewToolbarLayoutForPane(dirTab, pane, pt, spec)
	searchItem := findPluginToolbarItem(spec, pt.ToolbarSearchID)
	if pt.ToolbarSearchOpen && searchItem == nil {
		a.closePreviewToolbarSearch(pt)
	}

	p := a.palette
	main := ui.Row(c).FillWidth().Height(previewToolbarHeight).PaddingX(8).
		AlignItems(ui.Center).Gap(previewToolbarMainGap).Background(previewChromeBackground(c, p)).
		BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Clip()

	main.Children(func() {
		if pt.ToolbarSearchOpen && searchItem != nil {
			if layout.width >= 320 {
				a.viewPreviewModeControl(c, dirTab, pane, pt)
				a.viewPreviewToolbarDivider(c)
			}
			a.viewPreviewToolbarSearch(c, pt, *searchItem, layout)
			ui.Spacer(c)
			a.viewPreviewExpandButton(c)
			return
		}

		hasMode := a.previewHasModeControl(pt)
		if hasMode {
			a.viewPreviewModeControl(c, dirTab, pane, pt)
		}
		if len(layout.primary) > 0 {
			if hasMode {
				a.viewPreviewToolbarDivider(c)
			}
			for _, item := range layout.primary {
				a.viewPreviewPluginToolbarItem(c, pt, item)
			}
		}

		ui.Spacer(c)

		hasInfoActions := layout.showInfo || layout.showExternal
		if hasInfoActions && (hasMode || len(layout.primary) > 0) {
			a.viewPreviewToolbarDivider(c)
		}
		if layout.showInfo {
			a.viewPreviewInfoButton(c, dirTab, pane, pt)
		}
		if layout.showExternal {
			a.viewPreviewOpenExternalButton(c, dirTab, pane, pt)
		}
		a.viewPreviewExpandButton(c)
	})

	if !a.previewToolbarExpanded {
		return
	}

	secondary := ui.Row(c).FillWidth().Height(previewToolbarMoreH).PaddingX(8).
		AlignItems(ui.Center).Gap(previewToolbarIconGap).Background(previewChromeBackground(c, p)).
		BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Clip().
		Transition(ui.ElementTransition{
			Duration: 120 * time.Millisecond,
			Enter:    &ui.Motion{Collapse: true, Opacity: 1},
			Exit:     &ui.Motion{Collapse: true, Opacity: 0},
		})

	secondary.Children(func() {
		entries := a.previewSecondaryActions(dirTab, pane, pt, layout)
		visible, overflow, showMeta, metaWidth := previewSecondaryFit(layout, entries)
		lastGroup := -1
		for _, entry := range visible {
			if lastGroup >= 0 && entry.group != lastGroup {
				a.viewPreviewToolbarDivider(c)
			}
			a.viewPreviewToolbarEntry(c, dirTab, pane, pt, entry)
			lastGroup = entry.group
		}
		if showMeta {
			if lastGroup >= 0 {
				a.viewPreviewToolbarDivider(c)
			}
			a.viewPreviewToolbarMeta(c, layout.meta, metaWidth)
			lastGroup = previewToolbarGroupInfo
		}
		if len(overflow) > 0 {
			ui.Spacer(c)
			a.viewPreviewMoreActionsButton(c, dirTab, pane, pt, overflow)
		}
	})
}

func (a *App) previewToolbarLayoutForPane(dirTab *Tab, pane *PreviewPane, pt *PreviewTab, spec preview.ToolbarSpec) previewToolbarLayout {
	width := float32(defaultPreviewWidth)
	if dirTab != nil && dirTab.PreviewWidth > 0 {
		width = float32(dirTab.PreviewWidth)
	}
	if pane != nil && dirTab != nil {
		if paneWidth := previewPaneAllocatedWidth(dirTab.PreviewRoot, pane.ID, width); paneWidth > 0 {
			width = paneWidth
		}
	}
	if width > 2*previewCardInset {
		width -= 2 * previewCardInset
	}
	if width < 180 {
		width = 180
	}
	cloudOnly := pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone
	layout := previewToolbarLayout{
		width:        width,
		showInfo:     !cloudOnly && !pt.Plan.Entry.IsDir && width >= 240,
		showExternal: !cloudOnly && pt.Plan.Entry.HostID == provider.LocalHostID && width >= 320,
	}
	if len(spec.Meta) > 0 && width >= 360 {
		layout.meta = append([]string(nil), spec.Meta...)
		layout.showMeta = true
	}

	showPluginActions := !pt.ShowInspector &&
		(pt.Plan.Kind == preview.KindWebView || pt.Plan.Kind == preview.KindCLI || pt.Plan.Kind == preview.KindNativeCode || pt.Plan.Kind == preview.KindNativeMarkdown || pt.Plan.Kind == preview.KindNativePDF || pt.Plan.Kind == preview.KindNativeTable || pt.Plan.Kind == preview.KindNativeExcel || pt.Plan.Kind == preview.KindNativeWord)
	if !showPluginActions {
		return layout
	}

	hasMode := a.previewHasModeControl(pt)
	modeW := previewToolbarModeWidth(pt)
	fit := previewPrimaryActionFit(width, spec.Primary, hasMode, modeW, layout.showInfo, layout.showExternal)

	var demoted []preview.ToolbarItem
	if fit == 0 && len(spec.Primary) > 0 && layout.showExternal {
		layout.showExternal = false
		demoted = append(demoted, preview.ToolbarItem{
			ID:      previewToolbarHostExternal,
			Kind:    "button",
			Icon:    "external",
			Tooltip: a.previewOpenExternalLabel(pt.Plan.Entry),
		})
		fit = previewPrimaryActionFit(width, spec.Primary, hasMode, modeW, layout.showInfo, layout.showExternal)
	}
	if fit == 0 && len(spec.Primary) > 0 && layout.showInfo {
		layout.showInfo = false
		demoted = append(demoted, preview.ToolbarItem{
			ID:      previewToolbarHostInfo,
			Kind:    "button",
			Icon:    "info",
			Tooltip: a.t("preview.toggle_inspector"),
		})
		fit = previewPrimaryActionFit(width, spec.Primary, hasMode, modeW, layout.showInfo, layout.showExternal)
	}
	layout.primary = append([]preview.ToolbarItem(nil), spec.Primary[:fit]...)
	overflowPrimary := append([]preview.ToolbarItem(nil), spec.Primary[fit:]...)
	layout.secondary = append(demoted, overflowPrimary...)
	layout.secondary = append(layout.secondary, spec.Secondary...)
	return layout
}

func previewPaneAllocatedWidth(node *PreviewSplitNode, paneID uint64, width float32) float32 {
	if node == nil {
		return 0
	}
	if node.isLeaf() {
		if node.Pane.ID == paneID {
			return width
		}
		return 0
	}
	ratio := node.Ratio
	if ratio <= 0 || ratio >= 100 {
		ratio = 50
	}
	if node.Axis == SplitHorizontal {
		firstWidth := width * ratio / 100
		if got := previewPaneAllocatedWidth(node.First, paneID, firstWidth); got > 0 {
			return got
		}
		return previewPaneAllocatedWidth(node.Second, paneID, width-firstWidth)
	}
	if got := previewPaneAllocatedWidth(node.First, paneID, width); got > 0 {
		return got
	}
	return previewPaneAllocatedWidth(node.Second, paneID, width)
}

func previewPrimaryActionFit(width float32, items []preview.ToolbarItem, hasMode bool, modeW float32, showInfo, showExternal bool) int {
	if len(items) == 0 {
		return 0
	}
	fit := 0
	for n := 1; n <= len(items); n++ {
		if previewToolbarMainWidthFor(items[:n], hasMode, modeW, showInfo, showExternal) > width-2 {
			break
		}
		fit = n
	}
	return fit
}

func previewToolbarModeWidth(pt *PreviewTab) float32 {
	if pt != nil && pt.Plan.Kind == preview.KindNativeMarkdown {
		// Three 24px segments, two 1px gaps, 1px padding on each side.
		return 76
	}
	return previewToolbarModeW
}

func previewToolbarMainWidth(items []preview.ToolbarItem, hasMode, showInfo, showExternal bool) float32 {
	return previewToolbarMainWidthFor(items, hasMode, previewToolbarModeW, showInfo, showExternal)
}

func previewToolbarMainWidthFor(items []preview.ToolbarItem, hasMode bool, modeW float32, showInfo, showExternal bool) float32 {
	total := float32(16)
	children := 0
	add := func(width float32) {
		if children > 0 {
			total += previewToolbarMainGap
		}
		total += width
		children++
	}
	if hasMode {
		add(modeW)
	}
	if len(items) > 0 {
		if hasMode {
			add(1)
		}
		for _, item := range items {
			add(previewToolbarItemWidth(item))
		}
	}
	add(0)
	hasInfoActions := showInfo || showExternal
	if hasInfoActions && (hasMode || len(items) > 0) {
		add(1)
	}
	if showInfo {
		add(previewToolbarIconSize)
	}
	if showExternal {
		add(previewToolbarIconSize)
	}
	add(previewToolbarIconSize)
	return total
}

func previewToolbarItemWidth(item preview.ToolbarItem) float32 {
	switch item.Kind {
	case "segmented":
		n := len(item.Items)
		if n <= 0 {
			return previewToolbarIconSize
		}
		return float32(24*n+(n-1)) + 4
	case "stepper":
		value := item.Value
		if value < 1 {
			value = 1
		}
		readout := float32(10 + len(strconv.Itoa(value))*7)
		if readout < 26 {
			readout = 26
		}
		width := previewToolbarIconSize*2 + readout + previewToolbarMainGap*2
		if item.Total > 0 {
			width += float32(6+len(strconv.Itoa(item.Total))*7) + previewToolbarMainGap
		}
		return width
	default:
		return previewToolbarIconSize
	}
}

func (a *App) previewHasModeControl(pt *PreviewTab) bool {
	return pt != nil && pt.Plan.Editable
}

func (a *App) viewPreviewModeControl(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if !a.previewHasModeControl(pt) {
		return
	}
	if pt.Plan.Kind == preview.KindNativeMarkdown {
		a.viewNativeMarkdownModeControl(c, dirTab, pane, pt)
		return
	}
	p := a.palette
	grp := fmt.Sprintf("unified-preview-mode:%d", pane.ID)
	editBlocked := pt.EditBlockReason != ""
	editTip := a.t("preview.tab_edit")
	if editBlocked {
		editTip = a.previewEditBlockReasonLabel(pt.EditBlockReason)
	}
	box := ui.Row(c).Height(28).Padding(1).Radius(6).Gap(1).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).AlignItems(ui.Center)
	box.Children(func() {
		if a.previewToolbarSegIcon(c, grp, "preview", theme.IconPreview, a.t("preview.tab_preview"), !pt.EditMode, false).Clicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			a.setPreviewTabEditMode(pt, false)
		}
		if a.previewToolbarSegIcon(c, grp, "edit", theme.IconEdit, editTip, pt.EditMode, editBlocked).Clicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			a.setPreviewTabEditMode(pt, true)
		}
	})
}

func (a *App) previewEditBlockReasonLabel(reason string) string {
	switch reason {
	case "binary":
		return a.t("preview.edit_blocked_binary")
	case "encoding":
		return a.t("preview.edit_blocked_encoding")
	case "too_large":
		return a.t("preview.edit_blocked_too_large")
	case "readonly":
		return a.t("preview.fab_edit_readonly")
	case "":
		return a.t("preview.tab_edit")
	default:
		return a.tf("preview.edit_blocked_generic", reason)
	}
}

func (a *App) previewToolbarSegIcon(c *ui.Context, group, itemKey string, icon *ui.SVG, tip string, active, disabled bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Box(c.Key("preview-toolbar-seg:"+group+":"+itemKey)).Size(24, 24).Radius(4).
		AlignItems(ui.Center).Justify(ui.Center).
		Label(tip).Role(ui.RoleButton)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetCol := p.TextMuted
	if active {
		targetCol = p.TextPrimary
	} else if disabled {
		targetCol = p.TextMuted.Alpha(0.45)
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetCol = p.TextPrimary
	}
	bg := b.AnimateColor("preview-seg-bg", targetBg, hoverColorAnim)
	col := b.AnimateColor("preview-seg-fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		if active {
			a.glassLensIndicator(c, group, 4)
		}
		ui.Icon(c, icon).Size(13, 13).TextColor(col)
	})
}

func (a *App) viewPreviewExpandButton(c *ui.Context) {
	icon := theme.IconChevronDown
	tip := a.t("preview.more_actions")
	if a.previewToolbarExpanded {
		icon = theme.IconChevronRight
		tip = a.t("preview.less_actions")
	}
	if a.previewToolIconButton(c, "preview-expand", icon, tip, a.previewToolbarExpanded, false).Clicked() {
		a.previewToolbarExpanded = !a.previewToolbarExpanded
	}
}

func (a *App) viewPreviewInfoButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt.Plan.Entry.IsDir {
		return
	}
	if a.previewToolIconButton(c, fmt.Sprintf("preview-info:%d", pt.ID), theme.IconInfo, a.t("preview.toggle_inspector"), pt.ShowInspector, false).Clicked() {
		a.togglePreviewInspector(dirTab, pane, pt)
	}
}

func (a *App) togglePreviewInspector(dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt == nil || pt.Plan.Entry.IsDir {
		return
	}
	a.markWindowInteracted()
	if dirTab != nil && pane != nil {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
	}
	pt.ShowInspector = !pt.ShowInspector
	if pt.ShowInspector {
		pt.destroyNativeVideo()
	}
	if !pt.ShowInspector && pt.needsWebView() {
		a.ensureTabWebView(pt)
	}
	a.syncTabAdaptivePreviewWidth(dirTab, 0)
}

func (a *App) previewOpenExternalLabel(ent provider.Entry) string {
	if app, ok := a.DefaultAppForEntry(ent); ok {
		if name := app.DisplayName(); name != "" {
			return a.tf("preview.open_with_app", name)
		}
	}
	return a.t("preview.open_default_app")
}

func (a *App) viewPreviewOpenExternalButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt.Plan.Entry.HostID != provider.LocalHostID {
		return
	}
	tip := a.previewOpenExternalLabel(pt.Plan.Entry)
	if a.previewToolIconButton(c, fmt.Sprintf("preview-external:%d", pt.ID), theme.IconExternal, tip, false, false).Clicked() {
		a.openPreviewExternal(dirTab, pane, pt)
	}
}

func (a *App) openPreviewExternal(dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt == nil || pt.Plan.Entry.HostID != provider.LocalHostID {
		return
	}
	a.markWindowInteracted()
	if dirTab != nil && pane != nil {
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
	}
	a.openLocalEntryWithOS(pt.Plan.Entry)
}

func (a *App) previewToolIconButton(c *ui.Context, key string, icon *ui.SVG, tip string, active, disabled bool) ui.Element {
	p := a.palette
	b := ui.Box(c.Key(key)).Size(previewToolbarIconSize, previewToolbarIconSize).Radius(5).
		AlignItems(ui.Center).Justify(ui.Center).Label(tip).Role(ui.RoleButton).
		Disabled(disabled)
	a.glassTooltip(c, b, tip)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	if active {
		b.Background(p.BgActive)
	} else if !disabled && b.Hovered() {
		b.Background(p.BgHover)
	}
	col := p.TextSecondary
	if active {
		col = p.AccentInfo
	} else if disabled {
		col = p.TextMuted
	} else if b.Hovered() {
		col = p.TextPrimary
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
}

func (a *App) viewPreviewToolbarDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(16).Shrink(0).Background(a.palette.BorderDefault)
}

func (a *App) viewPreviewPluginToolbarItem(c *ui.Context, pt *PreviewTab, item preview.ToolbarItem) {
	switch item.Kind {
	case "search":
		if a.previewToolIconButton(c, fmt.Sprintf("preview-toolbar-search:%d:%s", pt.ID, item.ID), toolbarIcon(item.Icon), previewToolbarTip(a, item), false, item.Disabled).Clicked() {
			a.openPreviewToolbarSearch(pt, item)
		}
	case "stepper":
		a.viewPreviewToolbarStepper(c, pt, item)
	case "segmented":
		a.viewPreviewToolbarSegmented(c, pt, item)
	case "menu":
		a.viewPreviewToolbarMenu(c, pt, item)
	default:
		if a.previewToolIconButton(c, fmt.Sprintf("preview-toolbar:%d:%s", pt.ID, item.ID), toolbarIcon(item.Icon), previewToolbarTip(a, item), item.Active, item.Disabled).Clicked() {
			a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "click"})
		}
	}
}

func (a *App) openPreviewToolbarSearch(pt *PreviewTab, item preview.ToolbarItem) {
	if pt == nil || item.Disabled {
		return
	}
	pt.ToolbarSearchOpen = true
	pt.ToolbarSearchID = item.ID
	pt.ToolbarFocusSearch = true
	a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "open"})
}

func (a *App) focusedPreviewTab(c *ui.Context, _ *Tab) *PreviewTab {
	var focused *PreviewTab
	for _, dirTab := range a.visibleDirTabs() {
		if dirTab == nil || !dirTab.ShowPreview || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkPanes(func(pane *PreviewPane) {
			if pane.focusRegion.FocusWithin(c) {
				focused = pane.activeTab()
			}
		})
	}
	return focused
}

func (a *App) openFocusedPreviewFind(pt *PreviewTab) bool {
	spec, _ := a.eng.Preview.Toolbar(pt.Plan.Token)
	item := firstPluginToolbarSearch(spec)
	if item == nil {
		return false
	}
	a.markWindowInteracted()
	if pt.ToolbarSearchOpen && pt.ToolbarSearchID == item.ID {
		pt.ToolbarFocusSearch = true
	} else {
		a.openPreviewToolbarSearch(pt, *item)
	}
	if pt.needsWebView() && (pt.WV == nil || pt.WV.IsDestroyed()) {
		a.ensureTabWebView(pt)
	}
	return true
}

func firstPluginToolbarSearch(spec preview.ToolbarSpec) *preview.ToolbarItem {
	for _, list := range [][]preview.ToolbarItem{spec.Primary, spec.Secondary} {
		for i := range list {
			if list[i].Kind == "search" && !list[i].Disabled {
				item := list[i]
				return &item
			}
		}
	}
	return nil
}

func previewToolbarTip(a *App, item preview.ToolbarItem) string {
	tip := strings.TrimSpace(item.Tooltip)
	if tip == "" {
		tip = item.ID
	}
	if item.Shortcut != "" {
		tip += " (" + item.Shortcut + ")"
	}
	return tip
}

func (a *App) viewPreviewToolbarMenu(c *ui.Context, pt *PreviewTab, item preview.ToolbarItem) {
	p := a.palette
	btn := ui.Box(c.Key(fmt.Sprintf("preview-toolbar-menu:%d:%s", pt.ID, item.ID))).
		Size(previewToolbarIconSize, previewToolbarIconSize).Radius(5).
		AlignItems(ui.Center).Justify(ui.Center).
		Label(previewToolbarTip(a, item)).Role(ui.RoleButton).Disabled(item.Disabled)
	a.glassTooltip(c, btn, previewToolbarTip(a, item))
	if !item.Disabled {
		btn.Cursor(ui.CursorPointer)
	}
	if btn.Hovered() || toolbarItemActive(item) {
		btn.Background(p.BgHover)
	}
	col := p.TextSecondary
	if item.Disabled {
		col = p.TextMuted
	} else if btn.Hovered() {
		col = p.TextPrimary
	}
	btn.Children(func() {
		ui.Icon(c, toolbarIcon(item.Icon)).Size(14, 14).TextColor(col)
	})
	if item.Disabled {
		return
	}
	btn.PopoverMenuButton(func(m *ui.Menu) {
		for _, opt := range item.Items {
			label := opt.Label
			if opt.Label == "" {
				label = opt.ID
			}
			active := opt.Active || opt.ID == item.Selected
			if m.Item(label).Radio(active).Disabled(opt.Disabled).Chosen() {
				a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "menu", "option": opt.ID})
			}
		}
	}, a.previewToolbarMenuButtonOptions())
}

func (a *App) viewPreviewToolbarSegmented(c *ui.Context, pt *PreviewTab, item preview.ToolbarItem) {
	p := a.palette
	box := ui.Row(c.Key(fmt.Sprintf("preview-toolbar-seg:%d:%s", pt.ID, item.ID))).
		Height(28).Padding(1).Radius(6).Gap(1).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).AlignItems(ui.Center)
	box.Children(func() {
		for _, opt := range item.Items {
			active := opt.Active || opt.ID == item.Selected
			tip := opt.Label
			if tip == "" {
				tip = opt.ID
			}
			b := ui.Box(c.Key(fmt.Sprintf("preview-toolbar-seg-opt:%d:%s:%s", pt.ID, item.ID, opt.ID))).
				Size(24, 24).Radius(4).AlignItems(ui.Center).Justify(ui.Center).
				Label(tip).Role(ui.RoleButton).Disabled(opt.Disabled)
			a.glassTooltip(c, b, tip)
			if !opt.Disabled {
				b.Cursor(ui.CursorPointer)
			}
			if active {
				b.Background(p.BgActive)
			} else if !opt.Disabled && b.Hovered() {
				b.Background(p.BgHover)
			}
			b.Children(func() {
				col := p.TextMuted
				if active {
					col = p.TextPrimary
				} else if b.Hovered() && !opt.Disabled {
					col = p.TextPrimary
				}
				ui.Icon(c, toolbarIcon(opt.Icon)).Size(13, 13).TextColor(col)
			})
			if !opt.Disabled && b.Clicked() {
				a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "segment", "option": opt.ID})
			}
		}
	})
}

func (a *App) viewPreviewToolbarStepper(c *ui.Context, pt *PreviewTab, item preview.ToolbarItem) {
	p := a.palette
	prevDisabled := item.Disabled || (item.Min > 0 && item.Value <= item.Min)
	nextDisabled := item.Disabled || (item.Max > 0 && item.Value >= item.Max) ||
		(item.Total > 0 && item.Value >= item.Total)
	if a.previewToolIconButton(c, fmt.Sprintf("preview-toolbar-step-prev:%d:%s", pt.ID, item.ID), theme.IconBack, item.Tooltip+" · "+a.t("preview.previous"), false, prevDisabled).Clicked() {
		a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "prev"})
	}
	value := "-"
	if item.Value > 0 {
		value = strconv.Itoa(item.Value)
	}
	readout := ui.Box(c).Height(24).MinWidth(26).PaddingX(5).Radius(5).
		AlignItems(ui.Center).Justify(ui.Center).Background(p.BgCanvas).
		Border(1, p.BorderSubtle)
	a.glassTooltip(c, readout, item.Tooltip)
	readout.Children(func() {
		ui.Text(c, value).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextPrimary).SingleLine()
	})
	if item.Total > 0 {
		ui.Text(c, fmt.Sprintf("/ %d", item.Total)).Font("DejaVu Sans Mono").FontSize(10).
			TextColor(p.TextMuted).SingleLine()
	}
	if a.previewToolIconButton(c, fmt.Sprintf("preview-toolbar-step-next:%d:%s", pt.ID, item.ID), theme.IconForward, item.Tooltip+" · "+a.t("preview.next"), false, nextDisabled).Clicked() {
		a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "next"})
	}
}

func (a *App) viewPreviewToolbarSearch(c *ui.Context, pt *PreviewTab, item preview.ToolbarItem, layout previewToolbarLayout) {
	p := a.palette
	placeholder := item.Placeholder
	if placeholder == "" {
		placeholder = a.t("preview.find_placeholder")
	}
	showCount := layout.width >= 260
	showNav := layout.width >= 260 && item.Total > 0 && item.Value > 0
	showClose := true
	navDisabled := item.Disabled || item.Total <= 0 || item.Value <= 0

	row := ui.Row(c.Key("preview-toolbar-search-box")).Grow(1).MinWidth(80).MaxWidth(520).
		Height(28).Padding(1, 4).Radius(6).Gap(2).
		Background(p.BgCanvas).Border(1, p.BorderDefault).AlignItems(ui.Center)
	row.Children(func() {
		ui.Icon(c, theme.IconSearch).Size(12, 12).TextColor(p.TextMuted)
		in := a.styledTextInput(c, &pt.ToolbarSearchQuery).
			Placeholder(placeholder).Label(placeholder).FontSize(11.5).MinWidth(32)
		if pt.ToolbarFocusSearch {
			in.AutoFocus()
			pt.ToolbarFocusSearch = false
		}
		in.OnChange(func() {
			a.dispatchPreviewToolbarAction(pt, pt.ToolbarSearchID, map[string]any{"type": "query", "query": pt.ToolbarSearchQuery})
		})
		in.OnSubmit(func() {
			a.dispatchPreviewToolbarAction(pt, pt.ToolbarSearchID, map[string]any{"type": "next"})
		})
		if showCount {
			countText := ""
			if item.Total > 0 {
				if item.Value > 0 {
					countText = fmt.Sprintf("%d/%d", item.Value, item.Total)
				} else {
					countText = fmt.Sprintf("%d", item.Total)
				}
			} else if pt.ToolbarSearchQuery != "" {
				countText = "0/0"
			}
			if countText != "" {
				ui.Text(c, countText).Font("DejaVu Sans Mono").FontSize(10.5).
					TextColor(p.TextMuted).SingleLine()
			}
		}
		if showNav {
			if a.previewToolIconButton(c, "preview-search-prev", theme.IconBack, a.t("preview.find_prev"), false, navDisabled).Clicked() {
				a.dispatchPreviewToolbarAction(pt, pt.ToolbarSearchID, map[string]any{"type": "prev"})
			}
			if a.previewToolIconButton(c, "preview-search-next", theme.IconForward, a.t("preview.find_next"), false, navDisabled).Clicked() {
				a.dispatchPreviewToolbarAction(pt, pt.ToolbarSearchID, map[string]any{"type": "next"})
			}
		}
		if showClose && a.previewToolIconButton(c, "preview-search-close", theme.IconClose, a.t("preview.find_close"), false, false).Clicked() {
			a.closePreviewToolbarSearch(pt)
		}
	})
}

func findPluginToolbarItem(spec preview.ToolbarSpec, id string) *preview.ToolbarItem {
	if id == "" {
		return nil
	}
	for _, list := range [][]preview.ToolbarItem{spec.Primary, spec.Secondary} {
		for i := range list {
			if list[i].ID == id {
				item := list[i]
				return &item
			}
		}
	}
	return nil
}

func (a *App) closePreviewToolbarSearch(pt *PreviewTab) {
	if pt == nil || !pt.ToolbarSearchOpen {
		return
	}
	if pt.ToolbarSearchID != "" {
		a.dispatchPreviewToolbarAction(pt, pt.ToolbarSearchID, map[string]any{"type": "close"})
	}
	pt.ToolbarSearchOpen = false
	pt.ToolbarSearchQuery = ""
	pt.ToolbarSearchID = ""
	pt.ToolbarFocusSearch = false
}

func (a *App) previewSecondaryActions(dirTab *Tab, pane *PreviewPane, pt *PreviewTab, layout previewToolbarLayout) []previewToolbarEntry {
	entries := make([]previewToolbarEntry, 0, len(layout.secondary)+3)
	for _, item := range layout.secondary {
		item := item
		group := previewToolbarGroupPlugin
		if item.ID == previewToolbarHostInfo || item.ID == previewToolbarHostExternal {
			group = previewToolbarGroupFile
		}
		entries = append(entries, previewToolbarEntry{
			label: previewToolbarEntryLabel(a, pt, item),
			group: group,
			host:  hostToolbarID(item.ID),
			item:  item,
		})
	}
	if pt.Plan.Entry.Path != "" && dirTab != nil && dirTab.PreviewRoot != nil && dirTab.PreviewRoot.leafCount() < maxPreviewPanes {
		entries = append(entries,
			previewToolbarEntry{
				label: a.t("preview.split_right_tip"),
				group: previewToolbarGroupFile,
				host:  previewToolbarHostSplitR,
			},
			previewToolbarEntry{
				label: a.t("preview.split_down_tip"),
				group: previewToolbarGroupFile,
				host:  previewToolbarHostSplitD,
			},
		)
	}
	entries = append(entries, previewToolbarEntry{
		label: func() string { l, _ := a.terminalMenuLabelAndIcon(); return l }(),
		group: previewToolbarGroupFile,
		host:  previewToolbarHostTerminal,
	})
	return entries
}

func hostToolbarID(id string) string {
	switch id {
	case previewToolbarHostInfo, previewToolbarHostExternal:
		return id
	default:
		return ""
	}
}

func previewToolbarEntryLabel(a *App, pt *PreviewTab, item preview.ToolbarItem) string {
	switch item.ID {
	case previewToolbarHostInfo:
		return a.t("preview.toggle_inspector")
	case previewToolbarHostExternal:
		if pt != nil {
			return a.previewOpenExternalLabel(pt.Plan.Entry)
		}
		return a.t("preview.open_default_app")
	}
	return previewToolbarTip(a, item)
}

func previewSecondaryFit(layout previewToolbarLayout, entries []previewToolbarEntry) (
	visible, overflow []previewToolbarEntry,
	showMeta bool,
	metaWidth float32,
) {
	avail := layout.width - 2
	showMeta = layout.showMeta && len(layout.meta) > 0
	if showMeta {
		metaWidth = previewClamp(layout.width*0.22, 84, 180)
	}

	if previewSecondaryRowWidth(entries, showMeta, metaWidth, false) <= avail {
		return append(visible, entries...), nil, showMeta, metaWidth
	}
	if showMeta {
		showMeta = false
		metaWidth = 0
		if previewSecondaryRowWidth(entries, false, 0, false) <= avail {
			return append(visible, entries...), nil, false, 0
		}
	}

	if len(entries) == 0 {
		return nil, nil, false, 0
	}

	for n := len(entries) - 1; n >= 0; n-- {
		if previewSecondaryRowWidth(entries[:n], false, 0, true) <= avail {
			return append(visible, entries[:n]...), append(overflow, entries[n:]...), false, 0
		}
	}
	overflow = append(overflow, entries...)
	return nil, overflow, false, 0
}

func previewSecondaryRowWidth(entries []previewToolbarEntry, showMeta bool, metaWidth float32, more bool) float32 {
	total := float32(16)
	children := 0
	add := func(width float32) {
		if children > 0 {
			total += previewToolbarIconGap
		}
		total += width
		children++
	}
	lastGroup := -1
	for _, entry := range entries {
		if lastGroup >= 0 && entry.group != lastGroup {
			add(1)
		}
		add(previewToolbarEntryWidth(entry))
		lastGroup = entry.group
	}
	if showMeta {
		if lastGroup >= 0 {
			add(1)
		}
		add(metaWidth)
		lastGroup = previewToolbarGroupInfo
	}
	if more {
		add(0)
		add(previewToolbarIconSize)
	}
	return total
}

func previewToolbarEntryWidth(entry previewToolbarEntry) float32 {
	if entry.host != "" {
		return previewToolbarIconSize
	}
	return previewToolbarItemWidth(entry.item)
}

func previewClamp(v, minV, maxV float32) float32 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func (a *App) viewPreviewToolbarEntry(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, entry previewToolbarEntry) {
	switch entry.host {
	case previewToolbarHostInfo:
		a.viewPreviewInfoButton(c, dirTab, pane, pt)
	case previewToolbarHostExternal:
		a.viewPreviewOpenExternalButton(c, dirTab, pane, pt)
	case previewToolbarHostSplitR:
		if a.previewToolIconButton(c, fmt.Sprintf("preview-split-right:%d", pt.ID), theme.IconSplit, entry.label, false, false).Clicked() {
			a.splitPreviewTab(pane.ID, pt.ID, SplitHorizontal)
		}
	case previewToolbarHostSplitD:
		if a.previewToolIconButton(c, fmt.Sprintf("preview-split-down:%d", pt.ID), theme.IconSplitVertical, entry.label, false, false).Clicked() {
			a.splitPreviewTab(pane.ID, pt.ID, SplitVertical)
		}
	case previewToolbarHostTerminal:
		if a.previewToolIconButton(c, fmt.Sprintf("preview-terminal:%d", pt.ID), theme.IconTerminal, entry.label, false, false).Clicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			a.openInTerminal(pt.Plan.Entry.Path, pt.Plan.Entry.IsDir)
		}
	default:
		a.viewPreviewPluginToolbarItem(c, pt, entry.item)
	}
}

func (a *App) viewPreviewToolbarMeta(c *ui.Context, meta []string, maxWidth float32) {
	text := strings.Join(meta, " · ")
	if text == "" {
		return
	}
	p := a.palette
	box := ui.Box(c).PaddingX(3).MaxWidth(maxWidth).Children(func() {
		ui.Text(c, text).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).
			SingleLine().TruncateMiddle()
	})
	a.glassTooltip(c, box, text)
}

func (a *App) viewPreviewMoreActionsButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, entries []previewToolbarEntry) {
	p := a.palette
	btn := ui.Box(c.Key("preview-toolbar-more")).Size(previewToolbarIconSize, previewToolbarIconSize).Radius(5).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
		Label(a.t("preview.more_actions")).Role(ui.RoleButton)
	a.glassTooltip(c, btn, a.t("preview.more_actions"))
	if btn.Hovered() {
		btn.Background(p.BgHover)
	}
	col := p.TextSecondary
	if btn.Hovered() {
		col = p.TextPrimary
	}
	btn.Children(func() {
		ui.Icon(c, theme.IconMore).Size(14, 14).TextColor(col)
	})
	btn.PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(300)
		lastGroup := -1
		for _, entry := range entries {
			if lastGroup >= 0 && entry.group != lastGroup {
				m.Separator()
			}
			lastGroup = entry.group
			a.previewToolbarMoreItem(m, dirTab, pane, pt, entry)
		}
	}, a.previewToolbarMenuButtonOptions())
}

func (a *App) previewToolbarMenuButtonOptions() ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			a.styleGlassPanel(panel)
			panel.Transition(dropdownTransition)
		},
		Item: a.stylePopupMenuItem,
	}
}

func (a *App) previewToolbarMoreItem(m *ui.Menu, dirTab *Tab, pane *PreviewPane, pt *PreviewTab, entry previewToolbarEntry) {
	switch entry.host {
	case previewToolbarHostInfo, previewToolbarHostExternal, previewToolbarHostSplitR, previewToolbarHostSplitD, previewToolbarHostTerminal:
		if m.Item(entry.label).Chosen() {
			a.executePreviewToolbarHostAction(dirTab, pane, pt, entry.host)
		}
		return
	}

	item := entry.item
	label := entry.label
	switch item.Kind {
	case "menu":
		sub := m.Submenu(label, func(sm *ui.Menu) {
			for _, opt := range item.Items {
				optLabel := opt.Label
				if optLabel == "" {
					optLabel = opt.ID
				}
				active := opt.Active || opt.ID == item.Selected
				if sm.Item(optLabel).Radio(active).Disabled(opt.Disabled).Chosen() {
					a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "menu", "option": opt.ID})
				}
			}
		})
		sub.Disabled(item.Disabled)
	case "segmented":
		sub := m.Submenu(label, func(sm *ui.Menu) {
			for _, opt := range item.Items {
				optLabel := opt.Label
				if optLabel == "" {
					optLabel = opt.ID
				}
				active := opt.Active || opt.ID == item.Selected
				if sm.Item(optLabel).Radio(active).Disabled(opt.Disabled).Chosen() {
					a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "segment", "option": opt.ID})
				}
			}
		})
		sub.Disabled(item.Disabled)
	case "stepper":
		sub := m.Submenu(label, func(sm *ui.Menu) {
			if sm.Item(a.t("preview.previous")).Disabled(item.Disabled || (item.Min > 0 && item.Value <= item.Min)).Chosen() {
				a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "prev"})
			}
			if sm.Item(a.t("preview.next")).Disabled(item.Disabled || (item.Max > 0 && item.Value >= item.Max)).Chosen() {
				a.dispatchPreviewToolbarAction(pt, item.ID, map[string]any{"type": "next"})
			}
		})
		sub.Disabled(item.Disabled)
	default:
		mi := m.Item(label).Disabled(item.Disabled)
		if item.Kind == "toggle" {
			mi.Checked(item.Active)
		}
		if mi.Chosen() {
			a.executePreviewToolbarEntry(pt, entry)
		}
	}
}

func (a *App) executePreviewToolbarHostAction(dirTab *Tab, pane *PreviewPane, pt *PreviewTab, host string) {
	switch host {
	case previewToolbarHostInfo:
		a.togglePreviewInspector(dirTab, pane, pt)
	case previewToolbarHostExternal:
		a.openPreviewExternal(dirTab, pane, pt)
	case previewToolbarHostSplitR:
		a.splitPreviewTab(pane.ID, pt.ID, SplitHorizontal)
	case previewToolbarHostSplitD:
		a.splitPreviewTab(pane.ID, pt.ID, SplitVertical)
	case previewToolbarHostTerminal:
		a.focusPaneForTab(dirTab)
		dirTab.ActivePreviewPaneID = pane.ID
		a.openInTerminal(pt.Plan.Entry.Path, pt.Plan.Entry.IsDir)
	}
}

func (a *App) executePreviewToolbarEntry(pt *PreviewTab, entry previewToolbarEntry) {
	if entry.host != "" {
		return
	}
	switch entry.item.Kind {
	case "search":
		a.openPreviewToolbarSearch(pt, entry.item)
	default:
		a.dispatchPreviewToolbarAction(pt, entry.item.ID, map[string]any{"type": "click"})
	}
}

func (a *App) dispatchPreviewToolbarAction(pt *PreviewTab, id string, event map[string]any) {
	if pt == nil || id == "" {
		return
	}
	if pt.Plan.Kind == preview.KindNativeCode {
		a.dispatchNativeCodeToolbarAction(pt, id)
		return
	}
	if pt.Plan.Kind == preview.KindNativeMarkdown {
		a.dispatchNativeMarkdownToolbarAction(pt, id)
		return
	}
	if pt.Plan.Kind == preview.KindNativeWord {
		a.dispatchNativeWordToolbarAction(pt, id, event)
		return
	}
	if pt.Plan.Kind == preview.KindNativeImage {
		a.dispatchNativeImageToolbarAction(pt, id, event)
		return
	}
	if pt.Plan.Kind == preview.KindNativePDF {
		a.dispatchNativePDFToolbarAction(pt, id, event)
		return
	}
	if pt.Plan.Kind == preview.KindNativeTable {
		a.dispatchNativeTableToolbarAction(pt, id, event)
		return
	}
	if pt.Plan.Kind == preview.KindNativeExcel {
		a.dispatchNativeExcelToolbarAction(pt, id, event)
		return
	}
	payload := map[string]any{"id": id}
	for k, v := range event {
		payload[k] = v
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	if pt.WV != nil && !pt.WV.IsDestroyed() && pt.WVLoading {
		pt.pendingToolbarActions = append(pt.pendingToolbarActions, string(raw))
		return
	}
	if pt.WV == nil || pt.WV.IsDestroyed() {
		return
	}
	_, _ = pt.WV.Page().Eval("window.__sonarToolbarDispatch && window.__sonarToolbarDispatch(" + string(raw) + ")")
}

func (a *App) flushPendingToolbarActions(pt *PreviewTab) {
	if pt == nil || pt.WV == nil || pt.WV.IsDestroyed() || pt.WVLoading || len(pt.pendingToolbarActions) == 0 {
		return
	}
	actions := pt.pendingToolbarActions
	pt.pendingToolbarActions = nil
	for _, raw := range actions {
		_, _ = pt.WV.Page().Eval("window.__sonarToolbarDispatch && window.__sonarToolbarDispatch(" + raw + ")")
	}
}

func toolbarItemActive(item preview.ToolbarItem) bool {
	if item.Active {
		return true
	}
	for _, opt := range item.Items {
		if opt.Active || opt.ID == item.Selected {
			return true
		}
	}
	return false
}

func toolbarIcon(name string) *ui.SVG {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "search", "find":
		return theme.IconSearch
	case "wrap":
		return theme.IconWrap
	case "copy":
		return theme.IconCopy
	case "save":
		return theme.IconSave
	case "outline", "toc":
		return theme.IconOutline
	case "filter":
		return theme.IconFilter
	case "delimiter", "menu", "sliders":
		return theme.IconSliders
	case "prev", "previous", "back":
		return theme.IconBack
	case "next", "forward":
		return theme.IconForward
	case "zoom-in":
		return theme.IconZoomIn
	case "zoom-out":
		return theme.IconZoomOut
	case "fit":
		return theme.IconFit
	case "rotate":
		return theme.IconRotate
	case "grid", "transparency":
		return theme.IconGridDots
	case "freeze":
		return theme.IconFreeze
	case "expand-all":
		return theme.IconExpandAll
	case "collapse-all":
		return theme.IconCollapseAll
	case "format":
		return theme.IconFormat
	case "minify":
		return theme.IconMinify
	case "invert":
		return theme.IconInvert
	case "extract", "download":
		return theme.IconExtract
	case "tree":
		return theme.IconTree
	case "code", "raw":
		return theme.IconCode
	case "sidebar":
		return theme.IconSidebar
	case "split", "split-right":
		return theme.IconSplit
	case "split-down":
		return theme.IconSplitVertical
	case "terminal":
		return theme.IconTerminal
	case "external":
		return theme.IconExternal
	case "info":
		return theme.IconInfo
	case "sparkles":
		return theme.IconSparkles
	case "close":
		return theme.IconClose
	case "more":
		return theme.IconMore
	case "plus", "load-more":
		return theme.IconPlus
	default:
		return theme.IconCommand
	}
}
