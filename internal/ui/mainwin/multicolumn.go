package mainwin

import (
	"context"
	"errors"
	"mime"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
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

// closeMultiColumn smoothly collapses open preview columns before restoring the regular List view.
func (a *App) closeMultiColumn(t *Tab) {
	if t == nil {
		return
	}
	if !t.MultiCol.Active {
		return
	}
	for _, col := range t.MultiCol.Columns {
		col.cancelLoad()
	}
	t.MultiCol.ClosingColumns = t.MultiCol.Columns
	t.MultiCol.Closing = len(t.MultiCol.ClosingColumns) > 0
	t.MultiCol.Active = false
	t.MultiCol.Columns = nil
	t.MultiCol.FocusedCol = 0
	t.MultiCol.ScrollTargetCol = -1
	t.MultiCol.ScrollTargetSmooth = false
	t.MultiCol.ScrollTargetStart = time.Time{}
	t.MultiCol.innerLoadGen++
}

// closeMultiColumnImmediate tears down multi-column state without playing a collapse animation
// (used on directory navigation, view-mode switches, and tab close).
func (a *App) closeMultiColumnImmediate(t *Tab) {
	if t == nil {
		return
	}
	for _, col := range t.MultiCol.Columns {
		col.cancelLoad()
	}
	for _, col := range t.MultiCol.ClosingColumns {
		col.cancelLoad()
	}
	t.MultiCol.Active = false
	t.MultiCol.Closing = false
	t.MultiCol.Columns = nil
	t.MultiCol.ClosingColumns = nil
	t.MultiCol.FocusedCol = 0
	t.MultiCol.ScrollTargetCol = -1
	t.MultiCol.ScrollTargetSmooth = false
	t.MultiCol.ScrollTargetStart = time.Time{}
	t.MultiCol.LastShellWidth = 0
	t.MultiCol.LastPreviewOpen = false
	t.MultiCol.LastPreviewTabID = 0
	t.MultiCol.innerLoadGen++
}

func (a *App) truncateMultiColumnsAfter(t *Tab, colIdx int) {
	if t == nil {
		return
	}
	keep := colIdx
	if keep < 0 {
		keep = 0
	}
	if keep >= len(t.MultiCol.Columns) {
		return
	}
	for _, col := range t.MultiCol.Columns[keep:] {
		col.cancelLoad()
	}
	t.MultiCol.Columns = t.MultiCol.Columns[:keep]
	if t.MultiCol.FocusedCol > len(t.MultiCol.Columns) {
		t.MultiCol.FocusedCol = len(t.MultiCol.Columns)
	}
}

// openMultiColumnForEntry opens Column 1 for a folder or archive selected in Column 0.
func (a *App) openMultiColumnForEntry(t *Tab, ent provider.Entry) {
	if t == nil || !a.canMultiColumnInTab(t) || !a.isColumnPreviewContainer(ent) {
		return
	}
	t.MultiCol.Closing = false
	t.MultiCol.ClosingColumns = nil
	t.MultiCol.Active = true
	t.MultiCol.FocusedCol = 0

	// Reuse Column 1 if it already points to the exact same folder/archive.
	if len(t.MultiCol.Columns) > 0 {
		c1 := t.MultiCol.Columns[0]
		sameKind := (ent.IsDir && c1.Kind == ColumnDir) || (!ent.IsDir && c1.Kind == ColumnArchive)
		if sameKind && c1.HostID == ent.HostID && samePathForHost(ent.HostID, c1.SourcePath, ent.Path) && c1.ArchivePrefix == "" {
			a.truncateMultiColumnsAfter(t, 1)
			c1.SelectedIdx = -1
			a.clearEphemeralPreviewForTab(t)
			return
		}
	}

	a.truncateMultiColumnsAfter(t, 0)
	a.clearEphemeralPreviewForTab(t)
	col := a.newColumnForEntry(ent)
	t.MultiCol.Columns = []*PreviewColumn{col}
	t.MultiCol.ScrollTargetCol = 1
	t.MultiCol.ScrollTargetSmooth = false
	t.MultiCol.ScrollTargetStart = time.Time{}
	a.startColumnLoad(t, col, false)
}

func (a *App) newColumnForEntry(ent provider.Entry) *PreviewColumn {
	kind := ColumnDir
	if !ent.IsDir {
		kind = ColumnArchive
	}
	col := &PreviewColumn{
		ID:          a.allocMultiColID(),
		Kind:        kind,
		HostID:      ent.HostID,
		SourcePath:  cleanPathForHost(ent.HostID, ent.Path),
		Width:       defaultMillerColWidth,
		SelectedIdx: -1,
	}
	if kind == ColumnArchive {
		col.ArchiveName = ent.Name
		col.ArchiveEntry = ent
	}
	return col
}

func (a *App) openMultiColumnChild(t *Tab, parentColIdx int, item ColumnItem) {
	if t == nil || !t.MultiCol.Active || !a.colItemCanExpand(item) {
		return
	}
	a.truncateMultiColumnsAfter(t, parentColIdx)
	a.clearEphemeralPreviewForTab(t)

	if item.IsArchiveMember {
		// Expanding a subdirectory inside an already-inspected archive.
		parentCol := t.MultiCol.Columns[parentColIdx-1]
		col := &PreviewColumn{
			ID:            a.allocMultiColID(),
			Kind:          ColumnArchive,
			HostID:        parentCol.HostID,
			SourcePath:    parentCol.SourcePath,
			ArchiveName:   parentCol.ArchiveName,
			ArchiveLocal:  parentCol.ArchiveLocal,
			ArchivePrefix: item.InnerPath,
			ArchiveEntry:  parentCol.ArchiveEntry,
			ArchiveRes:    parentCol.ArchiveRes,
			Width:         defaultMillerColWidth,
			SelectedIdx:   -1,
		}
		if col.ArchiveRes != nil {
			col.Items = a.buildArchiveColumnItems(t, col)
		}
		t.MultiCol.Columns = append(t.MultiCol.Columns, col)
		t.MultiCol.ScrollTargetCol = len(t.MultiCol.Columns)
		t.MultiCol.ScrollTargetSmooth = false
		t.MultiCol.ScrollTargetStart = time.Time{}
		return
	}

	col := a.newColumnForEntry(item.Entry)
	t.MultiCol.Columns = append(t.MultiCol.Columns, col)
	t.MultiCol.ScrollTargetCol = len(t.MultiCol.Columns)
	t.MultiCol.ScrollTargetSmooth = false
	t.MultiCol.ScrollTargetStart = time.Time{}
	a.startColumnLoad(t, col, false)
}

func (a *App) startColumnLoad(t *Tab, col *PreviewColumn, confirmRemote bool) {
	if t == nil || col == nil {
		return
	}
	col.cancelLoad()
	col.ErrMsg = ""
	col.Unavailable = ""
	col.DirAccess = nil
	col.Encrypted = false
	col.ICloudOnly = false
	col.NeedsConfirm = false
	col.S3Next = ""
	col.S3LoadingMore = false

	if col.Kind == ColumnDir {
		a.loadDirColumn(t, col)
		return
	}
	a.loadArchiveColumn(t, col, confirmRemote)
}

func (a *App) loadDirColumn(t *Tab, col *PreviewColumn) {
	p, ok := a.eng.Registry.Get(col.HostID)
	if !ok {
		col.ErrMsg = "provider unavailable"
		if col.HostID != provider.LocalHostID {
			col.Unavailable = remoteUnavailableOffline
		}
		return
	}
	gen := col.LoadGen
	col.Loading = true
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	col.Cancel = cancel

	apply := func(entries []provider.Entry, next string, err error) {
		if col.LoadGen != gen {
			return
		}
		col.Cancel = nil
		col.Skeleton.reset()
		col.Loading = false
		if err != nil {
			col.RawEntries = nil
			col.Items = nil
			if col.HostID == provider.LocalHostID && isDirPermissionError(err) {
				issue := &dirAccessIssue{
					Path:       col.SourcePath,
					Promptable: isTCCDirPermissionError(err),
				}
				col.DirAccess = issue
				t.setChildDirAccess(col.HostID, col.SourcePath, issue)
			} else {
				if col.HostID != provider.LocalHostID {
					col.Unavailable = a.remoteUnavailableKind(col.HostID, err)
				}
				col.ErrMsg = err.Error()
			}
			return
		}
		col.Unavailable = ""
		col.DirAccess = nil
		t.clearChildDirAccess(col.HostID, col.SourcePath)
		col.RawEntries = entries
		col.S3Next = next
		col.Items = a.buildDirColumnItems(t, entries)
	}

	if a.win == nil {
		entries, next, err := a.listDirectoryPage(ctx, p, col.SourcePath, "")
		cancel()
		apply(entries, next, err)
		return
	}

	a.delaySkeleton(&col.Skeleton, nil)
	go func() {
		entries, next, err := a.listDirectoryPage(ctx, p, col.SourcePath, "")
		cancel()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			apply(entries, next, err)
		})
	}()
}

func (a *App) loadMoreDirColumnS3(t *Tab, col *PreviewColumn) {
	if t == nil || col == nil || col.Kind != ColumnDir || col.S3Next == "" || col.S3LoadingMore {
		return
	}
	p, ok := a.eng.Registry.Get(col.HostID)
	if !ok {
		return
	}
	gen := col.LoadGen
	token := col.S3Next
	col.S3LoadingMore = true
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)

	apply := func(more []provider.Entry, next string, err error) {
		cancel()
		if col.LoadGen != gen {
			return
		}
		col.S3LoadingMore = false
		if err != nil {
			col.ErrMsg = err.Error()
			return
		}
		col.RawEntries = append(col.RawEntries, more...)
		a.noteLargeDirectoryLoad(len(col.RawEntries))
		col.S3Next = next
		col.Items = a.buildDirColumnItems(t, col.RawEntries)
	}

	if a.win == nil {
		more, next, err := listDirectoryPage(ctx, p, col.SourcePath, token)
		apply(more, next, err)
		return
	}
	go func() {
		more, next, err := listDirectoryPage(ctx, p, col.SourcePath, token)
		if a.win == nil {
			cancel()
			return
		}
		a.win.Update(func() {
			apply(more, next, err)
		})
	}()
}

func (a *App) loadArchiveColumn(t *Tab, col *PreviewColumn, confirmRemote bool) {
	ent := col.ArchiveEntry
	// Guardrail: never auto-download iCloud cloud-only stubs on click.
	if ent.HostID == provider.LocalHostID && (ent.IsCloudOnly() || a.entryCloudState(ent) != provider.CloudNone) {
		col.ICloudOnly = true
		col.Items = nil
		return
	}
	gen := col.LoadGen
	col.Loading = true
	if ent.HostID != provider.LocalHostID {
		col.Downloading = true
		col.DownloadTotal = ent.Size
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	col.Cancel = cancel

	apply := func(localPath string, res preview.ArchiveListResult, err error) {
		if col.LoadGen != gen {
			return
		}
		col.Cancel = nil
		col.Skeleton.reset()
		col.Loading = false
		col.Downloading = false
		if err != nil {
			if errors.Is(err, preview.ErrRemoteConfirmRequired) {
				col.NeedsConfirm = true
				return
			}
			if errors.Is(err, preview.ErrArchiveEncrypted) {
				col.Encrypted = true
				return
			}
			col.ErrMsg = err.Error()
			return
		}
		col.ArchiveLocal = localPath
		resCopy := res
		col.ArchiveRes = &resCopy
		if res.Encrypted && len(res.Entries) == 0 {
			col.Encrypted = true
			col.Items = nil
			return
		}
		col.Items = a.buildArchiveColumnItems(t, col)
	}

	run := func() (string, preview.ArchiveListResult, error) {
		localPath, err := a.eng.Preview.ResolveLocalArchive(ctx, ent, confirmRemote)
		if err != nil {
			return "", preview.ArchiveListResult{}, err
		}
		res, err := preview.InspectArchive(localPath, ent.Name)
		if err != nil {
			return localPath, preview.ArchiveListResult{}, err
		}
		return localPath, res, nil
	}

	if a.win == nil {
		localPath, res, err := run()
		cancel()
		apply(localPath, res, err)
		return
	}

	a.delaySkeleton(&col.Skeleton, nil)
	go func() {
		localPath, res, err := run()
		cancel()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			apply(localPath, res, err)
		})
	}()
}

func (a *App) buildDirColumnItems(t *Tab, raw []provider.Entry) []ColumnItem {
	filtered := make([]provider.Entry, 0, len(raw))
	for _, e := range raw {
		if !t.ShowHidden && e.IsHidden {
			continue
		}
		filtered = append(filtered, e)
	}
	a.sortEntries(filtered, t.SortField, t.SortDesc)
	items := make([]ColumnItem, len(filtered))
	for i, e := range filtered {
		items[i] = ColumnItem{
			Entry: e,
			IsDir: e.IsDir,
			Name:  a.entryDisplayName(e),
			Size:  e.Size,
		}
	}
	return items
}

func (a *App) buildArchiveColumnItems(t *Tab, col *PreviewColumn) []ColumnItem {
	if col == nil || col.ArchiveRes == nil {
		return nil
	}
	prefix := strings.Trim(strings.ReplaceAll(col.ArchivePrefix, "\\", "/"), "/")
	byName := make(map[string]ColumnItem)
	for _, ae := range col.ArchiveRes.Entries {
		norm := strings.Trim(strings.ReplaceAll(ae.Path, "\\", "/"), "/")
		if norm == "" || norm == "." {
			continue
		}
		rel := norm
		if prefix != "" {
			if !strings.HasPrefix(norm, prefix+"/") {
				continue
			}
			rel = norm[len(prefix)+1:]
		}
		if rel == "" {
			continue
		}
		if slash := strings.IndexByte(rel, '/'); slash >= 0 {
			dirName := rel[:slash]
			if dirName == "" || (!t.ShowHidden && strings.HasPrefix(dirName, ".")) {
				continue
			}
			innerDir := dirName
			if prefix != "" {
				innerDir = prefix + "/" + dirName
			}
			if existing, exists := byName[dirName]; !exists || !existing.IsDir {
				byName[dirName] = ColumnItem{
					IsArchiveMember: true,
					ArchiveHostID:   col.HostID,
					ArchivePath:     col.SourcePath,
					ArchiveName:     col.ArchiveName,
					ArchiveLocal:    col.ArchiveLocal,
					ArchiveModUnix:  col.ArchiveEntry.ModTime.UnixNano(),
					ArchiveFileSize: col.ArchiveEntry.Size,
					InnerPath:       innerDir,
					IsDir:           true,
					Name:            dirName,
					ModTimeUnix:     ae.ModTimeUnix,
				}
			}
			continue
		}

		name := rel
		if !t.ShowHidden && strings.HasPrefix(name, ".") {
			continue
		}
		innerPath := name
		if prefix != "" {
			innerPath = prefix + "/" + name
		}
		if existing, exists := byName[name]; exists && existing.IsDir && !ae.IsDir {
			continue
		}
		byName[name] = ColumnItem{
			IsArchiveMember: true,
			ArchiveHostID:   col.HostID,
			ArchivePath:     col.SourcePath,
			ArchiveName:     col.ArchiveName,
			ArchiveLocal:    col.ArchiveLocal,
			ArchiveModUnix:  col.ArchiveEntry.ModTime.UnixNano(),
			ArchiveFileSize: col.ArchiveEntry.Size,
			InnerPath:       innerPath,
			IsDir:           ae.IsDir,
			Name:            name,
			Size:            ae.Size,
			CompressedSize:  ae.CompressedSize,
			ModTimeUnix:     ae.ModTimeUnix,
			Encrypted:       ae.Encrypted,
		}
	}

	items := make([]ColumnItem, 0, len(byName))
	for _, it := range byName {
		items = append(items, it)
	}
	sortField := SortName
	sortDesc := false
	if t != nil {
		sortField = t.SortField
		sortDesc = t.SortDesc
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		var less bool
		switch sortField {
		case SortSize:
			less = items[i].Size < items[j].Size
		case SortModified, SortAdded:
			less = items[i].ModTimeUnix < items[j].ModTimeUnix
		default:
			less = strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		}
		if sortDesc {
			return !less
		}
		return less
	})
	return items
}

// syncMultiColumnSortAndHidden re-sorts and re-filters all open columns when tab sort or ShowHidden changes.
func (a *App) syncMultiColumnSortAndHidden(t *Tab) {
	if t == nil || !t.MultiCol.Active {
		return
	}
	for _, col := range t.MultiCol.Columns {
		var prevKey string
		if col.SelectedIdx >= 0 && col.SelectedIdx < len(col.Items) {
			prevKey = colItemKey(col.Items[col.SelectedIdx])
		}
		if col.Kind == ColumnDir {
			col.Items = a.buildDirColumnItems(t, col.RawEntries)
		} else if col.ArchiveRes != nil {
			col.Items = a.buildArchiveColumnItems(t, col)
		}
		col.SelectedIdx = -1
		if prevKey != "" {
			for idx, it := range col.Items {
				if colItemKey(it) == prevKey {
					col.SelectedIdx = idx
					break
				}
			}
		}
	}
}

func colItemKey(it ColumnItem) string {
	if it.IsArchiveMember {
		return "arch:" + it.ArchivePath + "::" + it.InnerPath
	}
	return "dir:" + string(it.Entry.HostID) + ":" + it.Entry.Path
}

// refreshMultiColumnDirs refreshes open directory columns after file mutations (rename, trash, create, paste, extract).
func (a *App) refreshMultiColumnDirs(t *Tab) {
	if t == nil || !t.MultiCol.Active {
		return
	}
	for i, col := range t.MultiCol.Columns {
		if col.Kind == ColumnDir {
			if col.HostID == provider.LocalHostID {
				if _, err := os.Stat(col.SourcePath); err != nil {
					a.truncateMultiColumnsAfter(t, i)
					if i == 0 {
						a.closeMultiColumn(t)
					}
					return
				}
			}
			a.loadDirColumn(t, col)
		}
	}
}

// selectMultiColumnItem handles clicking or keyboard-selecting itemIdx in Column colIdx (1-based).
func (a *App) selectMultiColumnItem(t *Tab, colIdx, itemIdx int) {
	if t == nil || !t.MultiCol.Active || colIdx < 1 || colIdx > len(t.MultiCol.Columns) {
		return
	}
	col := t.MultiCol.Columns[colIdx-1]
	if itemIdx < 0 || itemIdx >= len(col.Items) {
		return
	}
	a.markWindowInteracted()
	t.MultiCol.FocusedCol = colIdx
	col.SelectedIdx = itemIdx
	item := col.Items[itemIdx]

	if a.colItemCanExpand(item) {
		a.openMultiColumnChild(t, colIdx, item)
		return
	}

	a.truncateMultiColumnsAfter(t, colIdx)
	t.MultiCol.ScrollTargetCol = colIdx
	t.MultiCol.ScrollTargetSmooth = true
	if item.IsArchiveMember {
		a.previewArchiveInnerItem(t, item, false)
		return
	}
	a.previewColumnFileEntry(t, item.Entry)
}

// multiColumnIndexForPreviewTab returns the 0-based column index (0 = root list, 1..N = Columns[idx-1])
// that owns the entry currently shown in pt, or -1 if pt does not belong to any open column.
func (a *App) multiColumnIndexForPreviewTab(t *Tab, pt *PreviewTab) int {
	if t == nil || !t.MultiCol.Active || pt == nil || pt.Path == "" {
		return -1
	}
	// Check deeper columns first (right-to-left) for the most specific owner.
	for i := len(t.MultiCol.Columns) - 1; i >= 0; i-- {
		col := t.MultiCol.Columns[i]
		if pt.ArchiveSourcePath != "" && pt.ArchiveInnerPath != "" {
			if col.Kind == ColumnArchive && samePathForHost(col.HostID, col.SourcePath, pt.ArchiveSourcePath) {
				for _, it := range col.Items {
					if it.IsArchiveMember && it.InnerPath == pt.ArchiveInnerPath {
						return i + 1
					}
				}
			}
			continue
		}
		if col.Kind == ColumnDir && col.HostID == pt.HostID {
			for _, it := range col.Items {
				if !it.IsArchiveMember && samePathForHost(pt.HostID, it.Entry.Path, pt.Path) {
					return i + 1
				}
			}
			if samePathForHost(pt.HostID, col.SourcePath, dirPathForHost(pt.HostID, pt.Path)) {
				return i + 1
			}
		}
	}
	// Fall back to Column 0 (root list).
	if pt.ArchiveSourcePath == "" {
		for _, ent := range t.Filtered {
			if ent.HostID == pt.HostID && samePathForHost(pt.HostID, ent.Path, pt.Path) {
				return 0
			}
		}
	}
	return -1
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

// previewColumnFileEntry opens/updates the right-hand preview pane's ephemeral tab for a concrete file selected inside multi-column browsing.
func (a *App) previewColumnFileEntry(t *Tab, ent provider.Entry) {
	if t == nil || ent.Path == "" {
		return
	}
	a.ensureTabPreviewTree(t)
	t.ShowPreview = true
	if t == a.curTab() {
		a.showPreview = true
	}
	pane := a.activePreviewPaneFor(t)
	if pane == nil {
		return
	}
	if idx, existing := pane.findTabByPath(ent.HostID, ent.Path); existing != nil {
		pane.ActiveIdx = idx
		if existing.needsWebView() && a.win != nil {
			a.ensureTabWebView(existing)
		}
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	if idx, eph := pane.findEphemeralTab(); eph != nil {
		a.loadPreviewTabEntry(t, eph, ent)
		pane.ActiveIdx = idx
		a.syncTabAdaptivePreviewWidth(t, 0)
		return
	}
	pt := a.newPreviewTab(false)
	a.loadPreviewTabEntry(t, pt, ent)
	pane.Tabs = append(pane.Tabs, pt)
	pane.ActiveIdx = len(pane.Tabs) - 1
	a.syncTabAdaptivePreviewWidth(t, 0)
}

func (a *App) findArchiveInnerPreviewTab(pane *PreviewPane, archivePath, innerPath string) (int, *PreviewTab) {
	if pane == nil {
		return -1, nil
	}
	for i, pt := range pane.Tabs {
		if pt.ArchiveSourcePath == archivePath && pt.ArchiveInnerPath == innerPath && archivePath != "" && innerPath != "" {
			return i, pt
		}
	}
	return -1, nil
}

// previewArchiveInnerItem materializes a single file inside an archive to the managed temp cache
// and previews it read-only in Sonar's right-hand PreviewArea (ephemeral or pinned).
func (a *App) previewArchiveInnerItem(t *Tab, item ColumnItem, pinned bool) {
	if t == nil || !item.IsArchiveMember || item.IsDir || item.ArchiveLocal == "" {
		return
	}
	if item.Encrypted {
		a.statusNote = a.t("archive.inner_encrypted")
		return
	}

	a.ensureTabPreviewTree(t)
	pane := a.activePreviewPaneFor(t)
	if pane != nil {
		if idx, existing := a.findArchiveInnerPreviewTab(pane, item.ArchivePath, item.InnerPath); existing != nil {
			if pinned {
				existing.Pinned = true
			}
			t.ShowPreview = true
			if t == a.curTab() {
				a.showPreview = true
			}
			pane.ActiveIdx = idx
			if existing.needsWebView() && a.win != nil {
				a.ensureTabWebView(existing)
			}
			a.syncTabAdaptivePreviewWidth(t, 0)
			return
		}
	}

	t.MultiCol.innerLoadGen++
	gen := t.MultiCol.innerLoadGen

	apply := func(localFile string, err error) {
		if !pinned && t.MultiCol.innerLoadGen != gen {
			return
		}
		if err != nil {
			if errors.Is(err, preview.ErrArchiveEncrypted) {
				a.statusNote = a.t("archive.inner_encrypted")
			} else if errors.Is(err, preview.ErrArchiveInnerTooLarge) {
				a.statusNote = a.t("archive.inner_too_large")
			} else {
				a.statusNote = err.Error()
			}
			return
		}
		ext := strings.ToLower(filepath.Ext(item.Name))
		modTime := time.Unix(item.ModTimeUnix, 0)
		if item.ModTimeUnix == 0 {
			modTime = time.Now()
		}
		ent := provider.Entry{
			HostID:   provider.LocalHostID,
			Path:     localFile,
			Name:     item.Name,
			IsDir:    false,
			Size:     item.Size,
			ModTime:  modTime,
			Ext:      ext,
			MimeType: mime.TypeByExtension(ext),
		}
		if st, statErr := os.Stat(localFile); statErr == nil {
			ent.Size = st.Size()
		}
		a.ensureTabPreviewTree(t)
		t.ShowPreview = true
		if t == a.curTab() {
			a.showPreview = true
		}
		targetPane := a.activePreviewPaneFor(t)
		if targetPane == nil {
			return
		}
		var pt *PreviewTab
		if pinned {
			if idx, existing := a.findArchiveInnerPreviewTab(targetPane, item.ArchivePath, item.InnerPath); existing != nil {
				existing.Pinned = true
				targetPane.ActiveIdx = idx
				a.syncTabAdaptivePreviewWidth(t, 0)
				return
			}
			pt = a.newPreviewTab(true)
			targetPane.Tabs = append(targetPane.Tabs, pt)
			targetPane.ActiveIdx = len(targetPane.Tabs) - 1
		} else {
			if idx, eph := targetPane.findEphemeralTab(); eph != nil {
				pt = eph
				targetPane.ActiveIdx = idx
			} else {
				pt = a.newPreviewTab(false)
				targetPane.Tabs = append(targetPane.Tabs, pt)
				targetPane.ActiveIdx = len(targetPane.Tabs) - 1
			}
		}
		a.loadPreviewTabEntry(t, pt, ent)
		pt.ReadOnly = true
		pt.Plan.Editable = false
		pt.DisplayTitle = item.Name
		pt.DisplayTooltip = path.Join(item.ArchiveName, item.InnerPath)
		pt.ArchiveSourcePath = item.ArchivePath
		pt.ArchiveInnerPath = item.InnerPath
		a.syncTabAdaptivePreviewWidth(t, 0)
	}

	if a.win == nil {
		localFile, err := a.eng.Preview.MaterializeArchiveInnerFile(item.ArchiveLocal, item.ArchiveName, item.InnerPath, item.ArchiveModUnix, item.Size)
		apply(localFile, err)
		return
	}

	go func() {
		localFile, err := a.eng.Preview.MaterializeArchiveInnerFile(item.ArchiveLocal, item.ArchiveName, item.InnerPath, item.ArchiveModUnix, item.Size)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			apply(localFile, err)
		})
	}()
}

// multiColumnFocusedEntry returns the currently selected real filesystem entry in the active column (if any).
func (a *App) multiColumnFocusedEntry(t *Tab) (provider.Entry, bool) {
	if t == nil || !t.MultiCol.Active || t.MultiCol.FocusedCol <= 0 {
		return provider.Entry{}, false
	}
	idx := t.MultiCol.FocusedCol - 1
	if idx < 0 || idx >= len(t.MultiCol.Columns) {
		return provider.Entry{}, false
	}
	col := t.MultiCol.Columns[idx]
	if col.SelectedIdx < 0 || col.SelectedIdx >= len(col.Items) {
		return provider.Entry{}, false
	}
	it := col.Items[col.SelectedIdx]
	if it.IsArchiveMember {
		return provider.Entry{}, false
	}
	return it.Entry, true
}

// multiColumnKeyboardMove handles Up/Down/Left/Right/Enter/Escape while MultiCol.Active is true.
func (a *App) handleMultiColumnShortcuts(c *ui.Context, t *Tab) bool {
	if t == nil || !t.MultiCol.Active || !a.canMultiColumnInTab(t) {
		return false
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if len(t.SelectedSet) > 0 {
			t.clearSelection()
			return true
		}
		a.markWindowInteracted()
		// 1. If an ephemeral file preview is open on the right, dismiss it first.
		if t.ShowPreview {
			if pane := a.activePreviewPaneFor(t); pane != nil {
				if _, eph := pane.findEphemeralTab(); eph != nil {
					a.clearEphemeralPreviewForTab(t)
					if len(t.MultiCol.Columns) > 0 {
						last := t.MultiCol.Columns[len(t.MultiCol.Columns)-1]
						last.SelectedIdx = -1
						t.MultiCol.FocusedCol = len(t.MultiCol.Columns)
						t.MultiCol.ScrollTargetCol = t.MultiCol.FocusedCol
						t.MultiCol.ScrollTargetSmooth = true
					}
					return true
				}
			}
		}
		// 2. Otherwise collapse one column at a time from the rightmost end.
		if len(t.MultiCol.Columns) > 1 {
			keep := len(t.MultiCol.Columns) - 1
			a.truncateMultiColumnsAfter(t, keep)
			t.MultiCol.Columns[keep-1].SelectedIdx = -1
			t.MultiCol.FocusedCol = keep
			t.MultiCol.ScrollTargetCol = keep
			t.MultiCol.ScrollTargetSmooth = true
			return true
		}
		// 3. Only Column 1 remains: smoothly close multi-column and return to List view.
		a.closeMultiColumn(t)
		return true
	}

	fc := t.MultiCol.FocusedCol
	if fc < 0 || fc > len(t.MultiCol.Columns) {
		fc = 0
		t.MultiCol.FocusedCol = 0
	}

	if c.Shortcut(0, ui.KeyRight) {
		a.markWindowInteracted()
		if fc < len(t.MultiCol.Columns) {
			nextCol := t.MultiCol.Columns[fc]
			if len(nextCol.Items) > 0 {
				a.selectMultiColumnItem(t, fc+1, 0)
				nextCol.ListState.ScrollIntoView(0)
			} else {
				t.MultiCol.FocusedCol = fc + 1
				t.MultiCol.ScrollTargetCol = fc + 1
				t.MultiCol.ScrollTargetSmooth = true
			}
		}
		return true
	}

	if c.Shortcut(0, ui.KeyLeft) {
		a.markWindowInteracted()
		if fc > 0 {
			curCol := t.MultiCol.Columns[fc-1]
			curCol.SelectedIdx = -1
			a.truncateMultiColumnsAfter(t, fc)
			t.MultiCol.FocusedCol = fc - 1
			t.MultiCol.ScrollTargetCol = fc - 1
			t.MultiCol.ScrollTargetSmooth = true
			a.clearEphemeralPreviewForTab(t)
			return true
		}
		a.closeMultiColumn(t)
		return true
	}

	moveDown := c.Shortcut(0, ui.KeyDown)
	moveUp := c.Shortcut(0, ui.KeyUp)
	openSel := c.Shortcut(0, ui.KeyEnter)

	if fc == 0 {
		if moveDown && t.SelectedIdx+1 < len(t.Filtered) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			t.SelectedIdx++
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.openMultiColumnForEntry(t, ent)
			} else {
				a.closeMultiColumn(t)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreviewForTab(t)
			}
			return true
		}
		if moveUp && len(t.Filtered) > 0 && (t.SelectedIdx > 0 || t.SelectedIdx < 0) {
			t.clearPendingAutoPreview()
			a.markWindowInteracted()
			t.clearSelection()
			if t.SelectedIdx < 0 {
				t.SelectedIdx = len(t.Filtered) - 1
			} else {
				t.SelectedIdx--
			}
			t.AnchorIdx = t.SelectedIdx
			t.ListState.ScrollIntoView(a.recentListRowForEntry(t, t.SelectedIdx))
			ent := t.Filtered[t.SelectedIdx]
			if a.isColumnPreviewContainer(ent) {
				a.openMultiColumnForEntry(t, ent)
			} else {
				a.closeMultiColumn(t)
				a.maybeAutoExpandPreviewForSelection(t)
				a.syncPreviewForTab(t)
			}
			return true
		}
		if openSel {
			if ent, ok := a.selectedEntry(t); ok {
				a.openEntry(t, ent)
				return true
			}
		}
		return false
	}

	col := t.MultiCol.Columns[fc-1]
	if moveDown && len(col.Items) > 0 {
		next := col.SelectedIdx + 1
		if next < len(col.Items) {
			a.selectMultiColumnItem(t, fc, next)
			col.ListState.ScrollIntoView(next)
		}
		return true
	}
	if moveUp && len(col.Items) > 0 {
		prev := col.SelectedIdx - 1
		if col.SelectedIdx < 0 {
			prev = len(col.Items) - 1
		}
		if prev >= 0 {
			a.selectMultiColumnItem(t, fc, prev)
			col.ListState.ScrollIntoView(prev)
		}
		return true
	}
	if openSel && col.SelectedIdx >= 0 && col.SelectedIdx < len(col.Items) {
		a.activateMultiColumnItem(t, fc, col.Items[col.SelectedIdx])
		return true
	}
	return false
}

// activateMultiColumnItem handles double-click or Enter on an item inside Column colIdx (1-based).
func (a *App) activateMultiColumnItem(t *Tab, colIdx int, item ColumnItem) {
	if t == nil {
		return
	}
	if item.IsArchiveMember {
		if item.IsDir {
			a.openMultiColumnChild(t, colIdx, item)
			return
		}
		a.previewArchiveInnerItem(t, item, true)
		return
	}
	a.openEntry(t, item.Entry)
}

// pickExtractDestination opens the native OS folder picker (or test hook) to choose an extraction target.
func (a *App) pickExtractDestination(defaultDir, archiveName string) (string, bool) {
	if a.pickExtractDirFn != nil {
		return a.pickExtractDirFn(defaultDir, archiveName)
	}
	if a.win == nil {
		return "", false
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            a.win,
		Title:             a.tf("preview.extract_pick_title", archiveName),
		DefaultPath:       defaultDir,
		Directory:         true,
		CreateDirectories: true,
	})
	if err != nil || len(paths) == 0 || paths[0] == "" {
		return "", false
	}
	return paths[0], true
}

func (a *App) defaultArchiveExtractPickDir(ent provider.Entry) string {
	if ent.HostID == provider.LocalHostID && ent.Path != "" {
		return filepath.Dir(ent.Path)
	}
	if a.homeDir != "" {
		dl := filepath.Join(a.homeDir, "Downloads")
		if st, err := os.Stat(dl); err == nil && st.IsDir() {
			return dl
		}
		return a.homeDir
	}
	return ""
}

// extractArchiveEntry extracts an archive (or a single inner file when innerPath != "")
// either to its sibling folder (pickDest == false, local only) or to a user-selected directory.
func (a *App) extractArchiveEntry(t *Tab, ent provider.Entry, innerPath string, pickDest bool) {
	a.extractArchiveWithOptionalPassword(t, ent, innerPath, pickDest, nil)
}

func (a *App) openArchivePasswordModal(t *Tab, ent provider.Entry, innerPath string, pickDest bool, errMsg string) {
	a.markWindowInteracted()
	a.archivePwd = ArchivePasswordModalState{
		Open:      true,
		Tab:       t,
		Entry:     ent,
		InnerPath: innerPath,
		PickDest:  pickDest,
		ErrMsg:    errMsg,
		FocusReq:  true,
	}
}

func (a *App) closeArchivePasswordModal() {
	a.archivePwd = ArchivePasswordModalState{}
}

func (a *App) submitArchivePasswordModal() {
	if !a.archivePwd.Open || a.archivePwd.Busy {
		return
	}
	pwd := a.archivePwd.Password
	if pwd == "" {
		a.archivePwd.ErrMsg = a.t("archive.password_invalid")
		return
	}
	a.archivePwd.ErrMsg = ""
	a.archivePwd.Busy = true
	ent := a.archivePwd.Entry
	inner := a.archivePwd.InnerPath
	pickDest := a.archivePwd.PickDest
	tab := a.archivePwd.Tab
	a.extractArchiveWithOptionalPassword(tab, ent, inner, pickDest, &pwd)
}

func (a *App) extractArchiveWithOptionalPassword(t *Tab, ent provider.Entry, innerPath string, pickDest bool, password *string) {
	if ent.Path == "" {
		return
	}
	isRemote := ent.HostID != provider.LocalHostID
	var destDir string
	if pickDest || isRemote {
		picked, ok := a.pickExtractDestination(a.defaultArchiveExtractPickDir(ent), ent.Name)
		if !ok || picked == "" {
			if password != nil {
				a.archivePwd.Busy = false
			}
			return
		}
		if innerPath == "" {
			destDir = preview.ResolveSiblingExtractDir(filepath.Join(picked, ent.Name))
		} else {
			destDir = picked
		}
	} else {
		if innerPath == "" {
			destDir = preview.ResolveSiblingExtractDir(ent.Path)
		} else {
			destDir = filepath.Dir(ent.Path)
		}
	}

	a.markWindowInteracted()
	a.statusNote = a.t("archive.extracting")

	finish := func(res preview.ArchiveExtractResult, err error) {
		if err != nil {
			if errors.Is(err, preview.ErrArchiveEncrypted) {
				a.openArchivePasswordModal(t, ent, innerPath, pickDest, "")
				return
			}
			if preview.IsArchivePasswordInvalid(err) {
				if a.archivePwd.Open {
					a.archivePwd.Busy = false
					a.archivePwd.ErrMsg = a.t("archive.password_invalid")
				} else {
					a.openArchivePasswordModal(t, ent, innerPath, pickDest, a.t("archive.password_invalid"))
				}
				return
			}
			if a.archivePwd.Open {
				a.archivePwd.Busy = false
				a.archivePwd.ErrMsg = err.Error()
			}
			a.statusNote = a.tf("archive.extract_failed", err.Error())
			return
		}
		a.closeArchivePasswordModal()
		a.statusNote = a.tf("note.extracted", res.ExtractedFiles, filepath.Base(res.DestDir))
		a.reloadVisibleTabs()
		if t != nil {
			a.refreshMultiColumnDirs(t)
		}
	}

	run := func() (preview.ArchiveExtractResult, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		localPath, err := a.eng.Preview.ResolveLocalArchive(ctx, ent, true)
		if err != nil {
			return preview.ArchiveExtractResult{}, err
		}
		return preview.ExtractArchiveWithPassword(localPath, ent.Name, innerPath, destDir, password)
	}

	if a.win == nil {
		res, err := run()
		finish(res, err)
		return
	}

	go func() {
		res, err := run()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			finish(res, err)
		})
	}()
}
