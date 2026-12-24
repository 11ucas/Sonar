package mainwin

import (
	"context"
	"errors"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
