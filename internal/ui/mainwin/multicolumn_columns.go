package mainwin

import (
	"context"
	"errors"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
)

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
		entries, next, err := listDirectoryPage(ctx, p, col.SourcePath, "")
		cancel()
		apply(entries, next, err)
		return
	}

	a.delaySkeleton(&col.Skeleton, nil)
	go func() {
		entries, next, err := listDirectoryPage(ctx, p, col.SourcePath, "")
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
