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
)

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
