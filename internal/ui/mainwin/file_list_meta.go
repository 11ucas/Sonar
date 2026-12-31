package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewFileListMetaHeaders(c *ui.Context, t *Tab, cols fileListColumns) {
	if cols.Size && a.sortHeaderBtn(c, t, a.t("pane.col_size"), SortSize, ui.End).Width(fileListSizeColumnWidth).Shrink(0).Clicked() {
		a.toggleSortForTab(t, SortSize)
	}
	if cols.Added {
		addedLabel := a.t("pane.col_added")
		if a.isTrashDirListing(t) {
			addedLabel = a.t("pane.col_deleted")
		}
		if a.sortHeaderBtn(c, t, addedLabel, SortAdded, ui.End).Width(fileListAddedColumnWidth).Shrink(0).Clicked() {
			a.toggleSortForTab(t, SortAdded)
		}
	}
}

func (a *App) viewFileListMetaCells(c *ui.Context, ent provider.Entry, cols fileListColumns) {
	metaCol := a.entryMetaColor(ent)
	if cols.Size {
		sizeTxt := "--"
		if size, ok := a.entryDisplaySize(ent); ok {
			sizeTxt = formatSize(size)
		}
		ui.Text(c, sizeTxt).FontSize(12).TextColor(metaCol).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
	}
	if cols.Added {
		a.viewAddedTime(c, ent)
	}
}

func (a *App) viewAddedTime(c *ui.Context, ent provider.Entry) {
	ts := ent.AddedTime()
	if ent.TrashManaged() {
		if deleted := ent.TrashDeletedAt(); !deleted.IsZero() {
			ts = deleted
		}
	}
	ui.Text(c, a.tr.CalendarTime(ts, time.Now())).FontSize(12).TextColor(a.entryMetaColor(ent)).Width(fileListAddedColumnWidth).Shrink(0).TextAlign(ui.End)
}

func (a *App) sortHeaderBtn(c *ui.Context, t *Tab, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	targetCol := p.TextMuted
	sortField, sortDesc := a.folderSortForTab(t)
	if sortField == field {
		targetCol = p.TextSecondary
		if sortDesc {
			txt = label + " ↓"
		} else {
			txt = label + " ↑"
		}
	}
	b := ui.Box(c).Cursor(ui.CursorPointer)
	if b.Hovered() {
		targetCol = p.TextPrimary
	}
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	return b.Children(func() {
		ui.Text(c, txt).FontSize(11.5).TextColor(col).TextAlign(align).FillWidth()
	})
}

func (a *App) kvRow(c *ui.Context, k, v string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, k).FontSize(12).TextColor(a.palette.TextMuted).Width(68)
		ui.Text(c, v).FontSize(12).TextColor(a.palette.TextSecondary).Grow(1)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	b := a.glassCircleButton(c, nil, tip, icon, topbarControlSize, 15, false)
	a.glassTooltip(c, b, tip)
	return b
}
