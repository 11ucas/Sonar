package mainwin

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func fileListWidthForName(t *testing.T, nameWidth, leading float32, widths ...float32) float32 {
	t.Helper()
	total := leading + nameWidth
	total += float32(len(widths)+1) * fileListColumnGap
	for _, width := range widths {
		total += width
	}
	return total
}

func TestFileListColumnsCollapseOrder(t *testing.T) {
	leading := fileListLeadingWidth(false)
	allWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth, fileListAddedColumnWidth)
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
			want:  fileListColumns{Size: true, Added: true},
		},
		{
			name:  "drop size",
			width: allWidth - 0.1,
			want:  fileListColumns{Added: true},
		},
		{
			name:  "drop all metadata",
			width: addedWidth - 0.1,
			want:  fileListColumns{},
		},
		{
			name:  "very narrow",
			width: 100,
			want:  fileListColumns{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileListColumnsForWidth(tt.width, leading, true, false); got != tt.want {
				t.Fatalf("columns at width %.1f = %+v, want %+v", tt.width, got, tt.want)
			}
		})
	}
}

func TestFileListColumnsCategoryOmitsAdded(t *testing.T) {
	leading := fileListLeadingWidth(false)
	allWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth)

	if got := fileListColumnsForWidth(allWidth, leading, false, false); got != (fileListColumns{Size: true}) {
		t.Fatalf("wide category columns = %+v", got)
	}
	if got := fileListColumnsForWidth(allWidth-0.1, leading, false, false); got != (fileListColumns{}) {
		t.Fatalf("very narrow category columns = %+v", got)
	}
}

func TestRecentFileListColumnsKeepEventTime(t *testing.T) {
	leading := fileListLeadingWidth(false)
	allWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListSizeColumnWidth, fileListTimeColumnWidth)
	timeWidth := fileListWidthForName(t, fileListNameMinWidth, leading,
		fileListTimeColumnWidth)

	if got := fileListColumnsForWidth(allWidth, leading, false, true); got != (fileListColumns{Size: true, Time: true}) {
		t.Fatalf("wide recent columns = %+v", got)
	}
	if got := fileListColumnsForWidth(allWidth-0.1, leading, false, true); got != (fileListColumns{Time: true}) {
		t.Fatalf("narrow recent columns = %+v", got)
	}
	if got := fileListColumnsForWidth(timeWidth-0.1, leading, false, true); got != (fileListColumns{}) {
		t.Fatalf("very narrow recent columns = %+v", got)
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
	if !tt.HasText("12 B") || !tt.HasText("Date Added") {
		t.Fatal("expected size and added-time columns to fit at 840 DIP after removing modified time")
	}

	app.setPreviewOpen(true)
	settle()
	if tt.HasText("12 B") || tt.HasText("Date Added") {
		t.Fatal("expected size and added-time columns to collapse when preview leaves too little file-pane width")
	}

	app.setPreviewOpen(false)
	tt.SetSize(1320, 760)
	settle()
	if !tt.HasText("12 B") || !tt.HasText("Date Added") {
		t.Fatal("expected collapsed columns to return after widening the pane")
	}
}
