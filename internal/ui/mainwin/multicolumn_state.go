package mainwin

import (
	"context"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

const (
	defaultMillerColWidth float32 = 220
	// minMillerColWidth keeps the existing default column width as the floor
	// when columns split the available space evenly.
	minMillerColWidth float32 = defaultMillerColWidth
	maxMillerColWidth float32 = 520
)

// ColumnKind identifies whether a preview column lists a filesystem directory or archive contents.
type ColumnKind uint8

const (
	ColumnDir ColumnKind = iota
	ColumnArchive
)

// ColumnItem represents one row inside a multi-column preview pane (Column 1..N).
type ColumnItem struct {
	Entry provider.Entry

	IsArchiveMember bool
	ArchiveHostID   provider.HostID
	ArchivePath     string
	ArchiveName     string
	ArchiveLocal    string
	ArchiveModUnix  int64
	ArchiveFileSize int64
	InnerPath       string
	IsDir           bool
	Name            string
	Size            int64
	CompressedSize  int64
	ModTimeUnix     int64
	Encrypted       bool
}

// PreviewColumn holds state for a single expanded Miller column (Column 1..N).
type PreviewColumn struct {
	ID            uint64
	Kind          ColumnKind
	HostID        provider.HostID
	SourcePath    string
	ArchiveName   string
	ArchiveLocal  string
	ArchivePrefix string
	ArchiveEntry  provider.Entry

	Width       float32
	WidthManual bool
	Items       []ColumnItem
	RawEntries  []provider.Entry
	ArchiveRes  *preview.ArchiveListResult
	SelectedIdx int
	ListState   ui.ListState
	ScrollState ui.ScrollState

	Loading       bool
	Skeleton      delayedSkeleton
	LoadGen       uint64
	Cancel        context.CancelFunc
	ErrMsg        string
	Unavailable   string
	DirAccess     *dirAccessIssue
	Encrypted     bool
	ICloudOnly    bool
	NeedsConfirm  bool
	Downloading   bool
	DownloadDone  int64
	DownloadTotal int64
	S3Next        string
	S3LoadingMore bool
}

// MultiColumnState stores per-Tab Miller-column folder/archive preview state.
type MultiColumnState struct {
	Active             bool
	Closing            bool
	RootWidth          float32
	RootWidthManual    bool
	Columns            []*PreviewColumn
	ClosingColumns     []*PreviewColumn
	FocusedCol         int // 0 = Column 0 (root list), 1..N = Columns[FocusedCol-1]
	ScrollState        ui.ScrollState
	ScrollTargetCol    int // -1 = none; 0..N = column index to keep scrolled into view
	ScrollTargetSmooth bool
	ScrollTargetStart  time.Time
	LastShellWidth     float32
	LastPreviewOpen    bool
	LastPreviewTabID   uint64
	innerLoadGen       uint64
	innerLoadToken     string
}

// ArchivePasswordModalState stores state for the native encrypted-archive extraction modal.
type ArchivePasswordModalState struct {
	Open      bool
	Tab       *Tab
	Entry     provider.Entry
	InnerPath string
	PickDest  bool
	Password  string
	ErrMsg    string
	Busy      bool
	FocusReq  bool
}

func (a *App) allocMultiColID() uint64 {
	a.nextPreviewID++
	return a.nextPreviewID
}

func (a *App) canMultiColumnInTab(t *Tab) bool {
	if t == nil || t.appResourceView() {
		return false
	}
	return a.effectiveViewMode(t) == ViewList && !a.isGitProjectMode(t)
}

// tabDisplayDir returns the directory address represented by a directory tab.
// While Miller-column browsing is active, it follows the deepest open directory
// column so the tab title, breadcrumbs, and path editor stay in sync with the
// selected item's containing directory. Archive columns leave the filesystem
// address unchanged.
func (a *App) tabDisplayDir(t *Tab) string {
	if t == nil {
		return ""
	}
	if t.MultiCol.Active && t.CategoryID == "" && !t.recentView() && !t.spaceView() {
		for i := len(t.MultiCol.Columns) - 1; i >= 0; i-- {
			col := t.MultiCol.Columns[i]
			if col != nil && col.Kind == ColumnDir && col.HostID == t.HostID && col.SourcePath != "" {
				return col.SourcePath
			}
		}
	}
	return t.Dir
}

func (a *App) colItemCanExpand(item ColumnItem) bool {
	if item.IsArchiveMember {
		// Inside an archive, directories can expand further, but nested archives
		// (zip inside zip) are treated as leaf items.
		return item.IsDir
	}
	return a.isColumnPreviewContainer(item.Entry)
}

// layoutWidths computes the rendered column widths (root first, then each child
// column). Columns that have not been resized by dragging share the available
// shell width equally; manual widths stay fixed and the remaining automatic
// columns split what is left. Every column is at least minMillerColWidth wide,
// letting the horizontal scroller handle overflow when columns do not fit.
func (mc *MultiColumnState) layoutWidths(cols []*PreviewColumn, shellWidth float32) []float32 {
	widths := make([]float32, len(cols)+1)

	autoCount := 0
	fixedSlots := float32(0)
	if mc.RootWidthManual {
		if mc.RootWidth < minMillerColWidth {
			mc.RootWidth = minMillerColWidth
		}
		fixedSlots += mc.RootWidth + 1
	} else {
		autoCount++
	}
	for _, col := range cols {
		if col.WidthManual {
			if col.Width < minMillerColWidth {
				col.Width = minMillerColWidth
			}
			fixedSlots += col.Width + 1
		} else {
			autoCount++
		}
	}

	autoWidth := float32(defaultMillerColWidth)
	if autoCount > 0 && shellWidth > 0 {
		avail := shellWidth - fixedSlots
		if avail > 0 {
			autoWidth = avail/float32(autoCount) - 1
		}
		if autoWidth < minMillerColWidth {
			autoWidth = minMillerColWidth
		}
	}

	if !mc.RootWidthManual {
		mc.RootWidth = autoWidth
	}
	widths[0] = mc.RootWidth
	for i, col := range cols {
		if !col.WidthManual {
			col.Width = autoWidth
		}
		widths[i+1] = col.Width
	}
	return widths
}

func (col *PreviewColumn) cancelLoad() {
	if col == nil {
		return
	}
	col.LoadGen++
	if col.Cancel != nil {
		col.Cancel()
		col.Cancel = nil
	}
	col.Skeleton.reset()
	col.Loading = false
	col.Downloading = false
}

func colItemKey(it ColumnItem) string {
	if it.IsArchiveMember {
		return "arch:" + it.ArchivePath + "::" + it.InnerPath
	}
	return "dir:" + string(it.Entry.HostID) + ":" + it.Entry.Path
}

func computeColumnScrollX(curX, viewportW, totalW, colLeft, colRight float32) float32 {
	if viewportW <= 0 {
		return curX
	}
	maxX := totalW - viewportW
	if maxX < 0 {
		maxX = 0
	}
	x := curX
	if colRight > x+viewportW {
		x = colRight - viewportW
	}
	if colLeft < x {
		x = colLeft
	}
	if x < 0 {
		x = 0
	}
	if x > maxX {
		x = maxX
	}
	return x
}
