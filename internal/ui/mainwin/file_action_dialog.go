package mainwin

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/egoist/mygo/ui"
)

func (a *App) openRenameDialog(t *Tab, ent provider.Entry) {
	if t != nil && t.readOnlyVirtualView() {
		return
	}
	if t != nil && t.workspaceView() {
		if rm, ok := a.workspaceMemberForEntry(t, ent); ok && rm.unavailable() {
			a.statusNote = a.workspaceUnavailableBadge(rm)
			return
		}
	}
	if isS3Host(ent.HostID) || (a.isAndroidShare(ent.HostID) && filepath.Dir(ent.Path) == "/") {
		return
	}
	if a.isReadOnlyPathForHost(ent.HostID, path.Dir(ent.Path)) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if a.isProtectedICloudAppContainer(ent) {
		a.statusNote = a.t("icloud.note_container_protected")
		return
	}
	if a.isLegacyICloudStubEntry(ent) {
		a.openICloudStubGuardModal(t, ent, "rename")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogRename
	a.dialogTarget = t
	a.dialogEntry = ent
	a.dialogInput = ent.Name
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFolderDialog(t *Tab) {
	if t == nil {
		return
	}
	a.openNewFolderDialogInDir(t, t.Dir)
}

func (a *App) openNewFolderDialogInDir(t *Tab, targetDir string) {
	if t != nil && t.workspaceView() {
		a.statusNote = a.t("workspace.root_new_hint")
		return
	}
	if t == nil || t.CategoryID != "" {
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if p, ok := a.s3Provider(t.HostID); ok && !p.ConditionalWrites() {
		a.statusNote = a.t("s3.write_unavailable")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogNewFolder
	a.dialogTarget = t
	a.dialogDir = targetDir
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFileDialog(t *Tab) {
	if t == nil {
		return
	}
	a.openNewFileDialogInDir(t, t.Dir)
}

func (a *App) openNewFileDialogInDir(t *Tab, targetDir string) {
	if t != nil && t.workspaceView() {
		a.statusNote = a.t("workspace.root_new_hint")
		return
	}
	if t == nil || t.CategoryID != "" {
		return
	}
	if targetDir == "" {
		targetDir = t.Dir
	}
	if a.isReadOnlyPathForHost(t.HostID, targetDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	if p, ok := a.s3Provider(t.HostID); ok && !p.Capabilities().Writable {
		a.statusNote = a.t("s3.write_unavailable")
		return
	}
	a.markWindowInteracted()
	a.dialogKind = DialogNewFile
	a.dialogTarget = t
	a.dialogDir = targetDir
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) submitDialog() {
	name := strings.TrimSpace(a.dialogInput)
	if name == "" || strings.ContainsAny(name, `/\`) {
		a.dialogErr = a.t("dialog.err_invalid_name")
		return
	}
	t := a.dialogTarget
	if t == nil {
		a.dialogOpen = false
		return
	}
	targetDir := a.dialogDir
	if targetDir == "" {
		targetDir = t.Dir
	}
	if p, ok := a.s3Provider(t.HostID); ok {
		if a.s3Task != nil {
			a.dialogErr = a.t("s3.busy")
			return
		}
		folder := a.dialogKind == DialogNewFolder
		target, err := s3prov.Child(targetDir, name, folder)
		if err != nil {
			a.dialogErr = err.Error()
			return
		}
		a.dialogOpen = false
		a.dialogKind = DialogNone
		a.dialogDir = ""
		a.startS3Create(p, target, folder)
		return
	}
	ctx := context.Background()
	var err error
	var renamedPath string
	switch a.dialogKind {
	case DialogRename:
		oldEntry := a.dialogEntry
		newPath := joinPathForHost(oldEntry.HostID, dirPathForHost(oldEntry.HostID, oldEntry.Path), name)
		if newPath == oldEntry.Path {
			a.dialogOpen = false
			return
		}
		if exists, dstIsDir := a.pathExistsForHost(ctx, oldEntry.HostID, newPath); exists {
			a.dialogOpen = false
			a.dialogKind = DialogNone
			a.dialogDir = ""
			a.resolveRenameConflict(t, oldEntry, name, newPath, dstIsDir)
			return
		}
		err = a.eng.FileOps.Rename(ctx, oldEntry.HostID, oldEntry.Path, newPath)
		if errors.Is(err, provider.ErrConflict) {
			a.dialogOpen = false
			a.dialogKind = DialogNone
			a.dialogDir = ""
			_, dstIsDir := a.pathExistsForHost(ctx, oldEntry.HostID, newPath)
			a.resolveRenameConflict(t, oldEntry, name, newPath, dstIsDir)
			return
		}
		if err == nil {
			a.applyRenameSuccess(t, oldEntry, newPath)
			renamedPath = newPath
		}
	case DialogNewFolder:
		dirPath := joinPathForHost(t.HostID, targetDir, name)
		err = a.eng.FileOps.Mkdir(ctx, t.HostID, dirPath)
		if err == nil {
			a.statusNote = a.tf("note.created_folder", name)
		}
	case DialogNewFile:
		filePath := joinPathForHost(t.HostID, targetDir, name)
		err = a.eng.FileOps.CreateFile(ctx, t.HostID, filePath)
		if err == nil {
			a.statusNote = a.tf("note.created_file", name)
		}
	}
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	if (a.dialogKind == DialogNewFolder || a.dialogKind == DialogNewFile) &&
		a.effectiveViewMode(t) == ViewTree &&
		cleanPathForHost(t.HostID, targetDir) != cleanPathForHost(t.HostID, t.Dir) {
		t.ensureTreeMaps()
		t.TreeExpanded[cleanPathForHost(t.HostID, targetDir)] = true
	}
	a.dialogOpen = false
	a.dialogKind = DialogNone
	a.dialogDir = ""
	a.reloadVisibleTabs()
	if renamedPath != "" && a.isGalleryActive(t) && a.selectPathInTab(t, renamedPath) {
		a.ensureGallerySelectionVisible(t, false)
		a.syncPreviewForTab(t)
	}
	a.refreshMultiColumnDirs(t)
}

func (a *App) applyRenameSuccess(t *Tab, ent provider.Entry, newPath string) {
	ctx := context.Background()
	if ent.IsDir && t != nil {
		oldClean := cleanPathForHost(ent.HostID, ent.Path)
		newClean := cleanPathForHost(ent.HostID, newPath)
		if t.TreeExpanded[oldClean] {
			delete(t.TreeExpanded, oldClean)
			t.TreeExpanded[newClean] = true
		}
		delete(t.TreeChildren, oldClean)
	}
	if ent.HostID == provider.LocalHostID && a.eng.Store != nil {
		_ = a.eng.Store.RenameRecentOpen(ctx, string(ent.HostID), ent.Path, newPath)
	}
	a.syncPreviewTabsOnRename(ent.HostID, ent.Path, newPath)
	a.statusNote = a.tf("note.renamed", filepath.Base(newPath))
	a.rewriteWorkspaceMemberPaths(ent.HostID, ent.Path, newPath)
}

// resolveRenameConflict opens the unified conflict dialog when an inline rename
// targets an existing file or directory. The source item is never overwritten

func (a *App) viewActionDialog(c *ui.Context) {
	p := a.palette
	title := a.t("dialog.action")
	placeholder := a.t("dialog.enter_name")
	confirmLabel := a.t("dialog.confirm")
	switch a.dialogKind {
	case DialogRename:
		title = a.t("dialog.rename_title")
		placeholder = a.t("dialog.rename_placeholder")
		confirmLabel = a.t("dialog.rename_confirm")
	case DialogNewFolder:
		title = a.t("dialog.new_folder_title")
		placeholder = a.t("dialog.new_folder_placeholder")
		confirmLabel = a.t("dialog.create")
	case DialogNewFile:
		title = a.t("dialog.new_file_title")
		placeholder = a.t("dialog.new_file_placeholder")
		confirmLabel = a.t("dialog.create")
	}

	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		if a.dialogKind == DialogRename {
			ui.Text(c, a.dialogEntry.Path).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		} else if a.dialogDir != "" {
			ui.Text(c, a.dialogDir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		} else if a.dialogTarget != nil {
			ui.Text(c, a.dialogTarget.Dir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		dialogField := ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderStrong).Radius(7)
		dialogField.Children(func() {
			inp := a.styledTextInput(c, &a.dialogInput).Placeholder(placeholder)
			if inp.Submitted() {
				a.submitDialog()
			}
		})
		a.highlightFocusedInputFrame(dialogField)

		if a.dialogErr != "" {
			ui.Text(c, a.dialogErr).FontSize(11.5).TextColor(p.AccentDanger)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := a.glassActionButton(c, "dialog:cancel", a.t("dialog.cancel"), glassControlNeutral)
			if cancelBtn.Clicked() {
				a.dialogOpen = false
			}
			okBtn := a.glassActionButton(c, "dialog:confirm", confirmLabel, glassControlAccent)
			if okBtn.Clicked() {
				a.submitDialog()
			}
		})
	})
}
