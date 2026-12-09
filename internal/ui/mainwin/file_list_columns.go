package mainwin

import "github.com/egoist/mygo/ui"

// File-list column widths. The name column grows into whatever room is left.
// Tag stays. Size, modified time, and added time collapse, in that order,
// once the name would otherwise fall below fileListNameMinWidth.
const (
	fileListTagColumnWidth      float32 = 74
	fileListSizeColumnWidth     float32 = 64
	fileListModifiedColumnWidth float32 = 120
	fileListAddedColumnWidth    float32 = 120
	fileListColumnGap           float32 = 8
	fileListRowPadX             float32 = 10
	fileListNameMinWidth        float32 = 200

	// fileListIconWidth is the wider row icon (image thumbnails). Regular
	// icons are 15 and share this slot, so reserving 20 favors the name.
	fileListIconWidth           float32 = 20
	fileListTreeDisclosureWidth float32 = 16
	fileListTreeNameGap         float32 = 6
)

// fileListColumns is which metadata columns fit beside the name.
type fileListColumns struct {
	Tag      bool
	Size     bool
	Modified bool
	Added    bool
}

type fileListMetaSpec struct {
	width float32
	apply func(*fileListColumns)
}

// fileListLeadingWidth is the width before the name text, excluding the gap
// that separates the name from the tag column. List rows put the icon in
// front of the name. Tree rows put the disclosure chevron and icon inside
// the name group.
func fileListLeadingWidth(tree bool) float32 {
	if tree {
		return fileListTreeDisclosureWidth + fileListTreeNameGap + fileListIconWidth + fileListTreeNameGap
	}
	return fileListIconWidth + fileListColumnGap
}

// fileListColumnsForWidth collapses metadata columns until the name text
// has fileListNameMinWidth, or nothing collapsible is left. allowAdded is
// false in category results, which have no added-time column.
func fileListColumnsForWidth(rowInner, leading float32, allowAdded, showTag bool) fileListColumns {
	specs := []fileListMetaSpec{
		{fileListSizeColumnWidth, func(c *fileListColumns) { c.Size = true }},
		{fileListModifiedColumnWidth, func(c *fileListColumns) { c.Modified = true }},
	}
	if allowAdded {
		specs = append(specs, fileListMetaSpec{
			width: fileListAddedColumnWidth,
			apply: func(c *fileListColumns) { c.Added = true },
		})
	}
	drop := 0
	for drop < len(specs) {
		if fileListNameTextWidth(rowInner, leading, specs[drop:], showTag) >= fileListNameMinWidth {
			break
		}
		drop++
	}
	cols := fileListColumns{Tag: showTag}
	for _, spec := range specs[drop:] {
		spec.apply(&cols)
	}
	return cols
}

// fileListNameTextWidth is the width left for the filename after leading
// chrome, the tag column, and the metadata columns in specs.
func fileListNameTextWidth(rowInner, leading float32, specs []fileListMetaSpec, showTag bool) float32 {
	meta := float32(0)
	for _, spec := range specs {
		meta += spec.width
	}
	tagWidth := float32(0)
	if showTag {
		tagWidth = fileListTagColumnWidth
	}
	trailingGaps := float32(1+len(specs)) * fileListColumnGap
	return rowInner - leading - tagWidth - meta - trailingGaps
}

// fileListRowInnerWidth is the width inside a list row's horizontal padding.
// The pane keeps filePaneEdgeInset on the left, and the list (or the header's
// margin) keeps the same inset on the right.
func fileListRowInnerWidth(paneWidth float32) float32 {
	inner := paneWidth - filePaneEdgeInset*2 - fileListRowPadX*2
	if inner < 0 {
		return 0
	}
	return inner
}

// estimateFilePaneWidth is the file pane's width from the settled sidebar
// and preview splits. The first frame has no measured header yet.
func (a *App) estimateFilePaneWidth() float32 {
	const splitGap float32 = 1
	w := a.lastWindowWidth
	if w <= 0 {
		w = 1280
	}
	workspace := w
	if a.showSidebar {
		side := a.sidebarWidth
		if side <= 0 {
			side = 224
		}
		// Sidebar split: side 180–320, main minimum left at the split's floor.
		side = fitCollapsibleSplitSize(side, w, splitGap, 180, 320, 0)
		workspace -= side + splitGap
	}
	if workspace < 0 {
		workspace = 0
	}
	t := a.curTab()
	showPreview := a.showPreview
	if t != nil {
		showPreview = t.ShowPreview
	}
	if !showPreview {
		return workspace
	}
	preview := float32(defaultPreviewWidth)
	if t != nil && t.PreviewWidth > 0 {
		preview = t.PreviewWidth
	}
	// Preview split: side at least 240, file pane at least 280.
	preview = fitCollapsibleSplitSize(preview, workspace, splitGap, 240, 0, 280)
	pane := workspace - preview - splitGap
	if pane < 0 {
		return 0
	}
	return pane
}

// fileListInnerWidth prefers the header's last laid-out width, which tracks
// resizing and the sidebar/preview animation. A header that has not been
// laid out yet falls back to the settled estimate.
func (a *App) fileListInnerWidth(header ui.Element) float32 {
	if w := header.Bounds().W - fileListRowPadX*2; w > 1 {
		return w
	}
	return fileListRowInnerWidth(a.estimateFilePaneWidth())
}

func (a *App) fileListColumns(header ui.Element, allowAdded, tree, showTag bool) fileListColumns {
	return fileListColumnsForWidth(a.fileListInnerWidth(header), fileListLeadingWidth(tree), allowAdded, showTag)
}
