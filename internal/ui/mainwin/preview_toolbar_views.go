package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/preview"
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
