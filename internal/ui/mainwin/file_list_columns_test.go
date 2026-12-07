package mainwin

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func fileListWidthForName(t *testing.T, nameWidth, leading float32, widths ...float32) float32 {
	t.Helper()
	total := leading + fileListTagColumnWidth + nameWidth
	total += float32(len(widths)+1) * fileListColumnGap
	for _, width := range widths {
		total += width
	}
	return total
}

func TestFileListColumnsCollapseOrder(t *testing.T) {
	leading := fileListLeadingWidth(false)
	allWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth, fileListModifiedColumnWidth, fileListAddedColumnWidth)
	modifiedAddedWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListModifiedColumnWidth, fileListAddedColumnWidth)
	addedWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListAddedColumnWidth)

	tests := []struct {
		name  string
		width float32
		want  fileListColumns
	}{
		{
			name:  "all columns",
			width: allWidth,
			want:  fileListColumns{Tag: true, Size: true, Modified: true, Added: true},
		},
		{
			name:  "drop size",
			width: allWidth - 0.1,
			want:  fileListColumns{Tag: true, Modified: true, Added: true},
		},
		{
			name:  "drop size and modified",
			width: modifiedAddedWidth - 0.1,
			want:  fileListColumns{Tag: true, Added: true},
		},
		{
			name:  "drop all metadata",
			width: addedWidth - 0.1,
			want:  fileListColumns{Tag: true},
		},
		{
			name:  "very narrow",
			width: 100,
			want:  fileListColumns{Tag: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileListColumnsForWidth(tt.width, leading, true, true); got != tt.want {
				t.Fatalf("columns at width %.1f = %+v, want %+v", tt.width, got, tt.want)
			}
		})
	}
}

func TestFileListColumnsCategoryOmitsAdded(t *testing.T) {
	leading := fileListLeadingWidth(false)
	allWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth, fileListModifiedColumnWidth)
	modifiedWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListModifiedColumnWidth)

	if got := fileListColumnsForWidth(allWidth, leading, false, true); got != (fileListColumns{Tag: true, Size: true, Modified: true}) {
		t.Fatalf("wide category columns = %+v", got)
	}
	if got := fileListColumnsForWidth(allWidth-0.1, leading, false, true); got != (fileListColumns{Tag: true, Modified: true}) {
		t.Fatalf("narrow category columns = %+v", got)
	}
	if got := fileListColumnsForWidth(modifiedWidth-0.1, leading, false, true); got != (fileListColumns{Tag: true}) {
		t.Fatalf("very narrow category columns = %+v", got)
	}
}

func TestFileListTagColumnHiddenWithoutNativeTagSupport(t *testing.T) {
	leading := fileListLeadingWidth(false)
	width := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth, fileListModifiedColumnWidth, fileListAddedColumnWidth)
	for _, allowAdded := range []bool{true, false} {
		got := fileListColumnsForWidth(width, leading, allowAdded, false)
		if got.Tag {
			t.Fatalf("tag column must be hidden when the host lacks Finder tags: %+v", got)
		}
	}
}

func TestFileListTreeLeadingWidth(t *testing.T) {
	listLeading := fileListLeadingWidth(false)
	treeLeading := fileListLeadingWidth(true)
	if got := treeLeading - listLeading; got != 20 {
		t.Fatalf("tree leading is %.1f wider than list, want 20", got)
	}
	if got := fileListRowInnerWidth(10); got != 0 {
		t.Fatalf("negative row inner width clamped to %.1f, want 0", got)
	}
}

func TestFileListColumnsFollowPaneWidth(t *testing.T) {
	app, _, cleanup := newTestAppForPreview(t)
	defer cleanup()

	app.setPreviewOpen(false)
	app.showSidebar = true
	app.sidebarWidth = 320
	app.SetViewMode(ViewList)

	tt := ui.NewTester(app.View, 1320, 760)
	settle := func() {
		t.Helper()
		tt.Frame()
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
	settle()
	if !tt.HasText("12 B") {
		t.Fatal("expected file size column at 1320 DIP")
	}
	if !tt.HasText("Date Added") {
		t.Fatal("expected added-time column at 1320 DIP")
	}

	tt.SetSize(840, 760)
	settle()
	if tt.HasText("12 B") {
		t.Fatal("expected size column to collapse at 840 DIP with a 320 DIP sidebar")
	}
	if !tt.HasText("Date Added") {
		t.Fatal("expected added-time column to remain until the name column needs its width")
	}

	app.setPreviewOpen(true)
	settle()
	if tt.HasText("Date Added") {
		t.Fatal("expected added-time column to collapse when preview leaves too little file-pane width")
	}

	app.setPreviewOpen(false)
	tt.SetSize(1320, 760)
	settle()
	if !tt.HasText("12 B") || !tt.HasText("Date Added") {
		t.Fatal("expected collapsed columns to return after widening the pane")
	}
}
