package mainwin

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) isAndroidShare(id provider.HostID) bool {
	if a.eng == nil || a.eng.Registry == nil {
		return false
	}
	p, ok := a.eng.Registry.Get(id)
	return ok && p.Capabilities().AndroidShare
}

func (a *App) androidEntryMenu(m *ui.Menu, t *Tab, ent provider.Entry, selected []provider.Entry) {
	if len(selected) == 0 {
		selected = []provider.Entry{ent}
	}
	selPaths := make([]string, 0, len(selected))
	for _, e := range selected {
		selPaths = append(selPaths, e.Path)
	}
	singleFile := !ent.IsDir && len(selected) == 1
	readOnly := a.isReadOnlyPathForHost(ent.HostID, path.Dir(ent.Path))
	if ent.IsDir && len(selected) == 1 && m.Item(a.t("menu.open")).Chosen() {
		a.openEntry(t, ent)
	}
	dlLbl := a.t("transfer.menu_download_local")
	if len(selected) > 1 {
		dlLbl = a.tf("transfer.menu_download_local_n", len(selected))
	}
	if m.Item(dlLbl).Chosen() {
		a.startDownloadToLocal(ent.HostID, selPaths)
	}
	if len(selected) > 0 {
		allIn, _ := a.spaceRefPresence(selected)
		stageLbl := a.t("menu.add_to_space")
		if allIn {
			stageLbl = a.t("menu.remove_from_space")
		}
		if m.Item(stageLbl).Chosen() {
			a.toggleSpaceForEntries(selected)
		}
	}
	if singleFile {
		if a.menuShortcut(m.Item(a.t("menu.copy")), shortcut.ActionCopy).Chosen() {
			a.copyEntriesToClipboard(t, selected, false)
		}
		if !readOnly && a.menuShortcut(m.Item(a.t("android.delete")), shortcut.ActionTrash).Danger().Chosen() {
			a.deleteAndroidFile(t, ent)
		}
	}
	if !readOnly && len(selected) == 1 && filepath.Dir(ent.Path) != "/" {
		if a.menuShortcut(m.Item(a.t("menu.rename")), shortcut.ActionRename).Chosen() {
			a.openRenameDialog(t, ent)
		}
	}
	if ent.IsDir && len(selected) <= 1 {
		m.Submenu(a.t("menu.open_to"), func(sub *ui.Menu) {
			if sub.Item(a.t("menu.open_new_tab")).Chosen() {
				a.openEntryInNewTabInPane(a.paneIDForTab(t), ent)
			}
			a.appendOpenInNewWindowItem(sub, NewDirectoryWindowTarget(ent.HostID, ent.Path))
			canSplit := a.dirPaneCount() < maxDirPanes
			if sub.Item(a.t("menu.split_view_vertical")).Icon(menuIconSplitVertical()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitHorizontal)
			}
			if sub.Item(a.t("menu.split_view_horizontal")).Icon(menuIconSplitHorizontal()).Disabled(!canSplit).Chosen() {
				a.splitDirWithEntry(a.paneIDForTab(t), ent, SplitVertical)
			}
		})
	}
}

func (a *App) androidDirectoryMenu(m *ui.Menu, t *Tab, dir string) {
	if dir == "/" || a.isReadOnlyPathForHost(t.HostID, dir) {
		return
	}
	if m.Item(a.t("android.upload")).Chosen() {
		a.pickAndroidUpload(t.HostID, dir)
	}
	if a.menuShortcut(m.Item(a.t("menu.new_folder")), shortcut.ActionNewFolder).Chosen() {
		a.openNewFolderDialogInDir(t, dir)
	}
	if a.menuShortcut(m.Item(a.t("menu.paste")), shortcut.ActionPaste).Disabled(a.clipboardEmpty()).Chosen() {
		a.pasteClipboardInDir(t, dir)
	}
}

func (a *App) pickAndroidUpload(host provider.HostID, dir string) {
	if a.win == nil {
		return
	}
	if a.isReadOnlyPathForHost(host, dir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	win, title := a.win, a.t("android.upload")
	go func() {
		names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Multiple: true})
		win.Update(func() {
			if err != nil {
				a.statusNote = err.Error()
			} else if len(names) > 0 {
				a.initiateTransfer(provider.LocalHostID, host, names, dir, nil)
			}
		})
	}()
}

func (a *App) pickAndroidDownload(ent provider.Entry) {
	if a.win == nil || a.s3Task != nil {
		return
	}
	win, title, home := a.win, a.t("android.download"), a.homeDir
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: title, DefaultPath: filepath.Join(home, ent.Name)})
		win.Update(func() {
			if err != nil {
				a.statusNote = err.Error()
			} else if dest != "" {
				a.startAndroidTransfer(ent.HostID, ent.Path, provider.LocalHostID, dest)
			}
		})
	}()
}

func (a *App) startAndroidTransfer(srcHost provider.HostID, src string, dstHost provider.HostID, dst string) {
	tr := a.tr
	a.startS3Task(filepath.Base(src), func(ctx context.Context, progress func(string)) (string, error) {
		var lastUpdate time.Time
		err := a.eng.FileOps.TransferSharedFile(ctx, srcHost, src, dstHost, dst, func(done, size int64) {
			if time.Since(lastUpdate) >= 200*time.Millisecond || done == size {
				lastUpdate = time.Now()
				text := formatSize(done)
				if size >= 0 {
					text += " / " + formatSize(size)
				}
				progress(text)
			}
		})
		if errors.Is(err, provider.ErrConflict) {
			err = errors.New(tr.T("android.conflict"))
		} else if ctx.Err() != nil {
			err = ctx.Err()
		}
		return tr.Tf("note.transferred_host", 1, dstHost), err
	}, func() { a.reloadAffectedTabs(dstHost, map[string]bool{filepath.Dir(dst): true}) })
}

func (a *App) deleteAndroidFile(t *Tab, ent provider.Entry) {
	if ent.IsDir || a.win == nil || a.s3Task != nil {
		return
	}
	if a.isReadOnlyPathForHost(ent.HostID, path.Dir(ent.Path)) {
		a.statusNote = a.t("android.read_only")
		return
	}
	p, _ := a.eng.Registry.Get(ent.HostID)
	fs, ok := p.(provider.SafeFileProvider)
	if !ok {
		return
	}
	tr := a.tr
	label := tr.T("android.delete")
	a.confirmThen(&confirmRequest{
		title:       label,
		message:     tr.Tf("android.delete_confirm", ent.Name),
		action:      label,
		cancel:      tr.T("dialog.cancel"),
		destructive: true,
	}, func(confirmed bool) {
		if !confirmed {
			return
		}
		var removed bool
		a.startS3Task(label, func(ctx context.Context, _ func(string)) (string, error) {
			if err := fs.RemoveSingle(ctx, ent.Path); err != nil {
				return "", fmt.Errorf("%s: %w", label, err)
			}
			removed = true
			return tr.Tf("android.deleted", ent.Name), nil
		}, func() {
			if removed {
				t.clearSelection()
				a.syncPreviewTabsOnTrash(ent.HostID, []string{ent.Path})
			}
			a.reloadVisibleTabs()
		})
	})
}
