package mainwin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func isS3Host(id provider.HostID) bool {
	return strings.HasPrefix(string(id), "s3-")
}

func (a *App) s3Provider(id provider.HostID) (*s3prov.Provider, bool) {
	p, _ := a.eng.Registry.Get(id)
	s3, ok := p.(*s3prov.Provider)
	return s3, ok
}

func listDirectoryPage(ctx context.Context, p provider.FileProvider, dir, token string) ([]provider.Entry, string, error) {
	if p, ok := p.(*s3prov.Provider); ok {
		return p.ListPage(ctx, dir, token)
	}
	entries, err := p.ListDir(ctx, dir)
	return entries, "", err
}

func appendNewEntries(entries, page []provider.Entry) []provider.Entry {
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		seen[e.Path] = true
	}
	for _, e := range page {
		if !seen[e.Path] {
			entries = append(entries, e)
			seen[e.Path] = true
		}
	}
	return entries
}

func (t *Tab) stopS3SearchPage() {
	if !t.s3AutoPage {
		return
	}
	t.s3PageRequest++
	t.s3AutoPage = false
	t.s3LoadingMore = false
	t.s3PageSkeleton.reset()
	if t.dirCancel != nil {
		t.dirCancel()
		t.dirCancel = nil
	}
}

func (a *App) continueS3Search(t *Tab) {
	if t.directorySearching() && t.s3PageErr == "" && t.s3Next != "" {
		a.loadMoreS3(t)
	}
}

func (a *App) loadMoreS3(t *Tab) {
	p, ok := a.s3Provider(t.HostID)
	if !ok || t.DirLoading || t.s3Next == "" || t.s3LoadingMore || (a.win == nil && a.dirLoadAsyncFn == nil) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.dirCancel = cancel
	t.s3LoadingMore = true
	t.s3AutoPage = t.directorySearching()
	t.s3PageErr = ""
	t.s3PageRequest++
	dir, token, gen, request, win := t.Dir, t.s3Next, t.DirGen, t.s3PageRequest, a.win
	a.delaySkeleton(&t.s3PageSkeleton, nil)
	load := func() {
		defer cancel()
		page, next, err := p.ListPage(ctx, dir, token)
		apply := func() {
			if t.DirGen != gen || t.s3PageRequest != request || t.CategoryID != "" {
				return
			}
			t.s3LoadingMore = false
			t.s3PageSkeleton.reset()
			t.s3AutoPage = false
			t.dirCancel = nil
			if err != nil {
				if t.directorySearching() {
					t.s3PageErr = err.Error()
				} else {
					a.statusNote = err.Error()
				}
				return
			}
			selected, _ := a.selectedEntry(t)
			t.Entries = appendNewEntries(t.Entries, page)
			a.noteLargeDirectoryLoad(len(t.Entries))
			t.s3Next = next
			a.applyFilterAndSort(t)
			if selected.Path != "" {
				a.selectPathInTab(t, selected.Path)
			}
			if t == a.curTab() {
				a.syncPreview()
				a.continueS3Search(t)
			}
		}
		if win == nil {
			apply()
		} else {
			win.Update(apply)
		}
	}
	if a.dirLoadAsyncFn != nil {
		a.dirLoadAsyncFn(load)
	} else {
		go load()
	}
}

func (a *App) submitS3DirectoryPath(t *Tab, p *s3prov.Provider, display string) {
	resolved := s3prov.DirectoryPath(display)
	a.navigateTo(t, p.HostID(), resolved, "")
}

func (a *App) externalEntryPath(ent provider.Entry) string {
	if p, ok := a.s3Provider(ent.HostID); ok {
		return "s3://" + p.Bucket() + "/" + p.Prefix() + strings.TrimPrefix(s3prov.DisplayPath(ent.Path), "/")
	}
	return entryDisplaySourcePath(ent)
}

func s3Breadcrumbs(dir, label string) []crumb {
	out := []crumb{{label: label, path: "/"}}
	if dir == "/" {
		return out
	}
	cur := "/"
	for _, part := range strings.Split(strings.TrimPrefix(dir, "/"), "/") {
		cur = path.Join(cur, part)
		name := strings.TrimPrefix(s3prov.DisplayPath("/"+part), "/")
		if name == "/" {
			name = "( / )"
		} else {
			name = strings.TrimSuffix(name, "/")
		}
		out = append(out, crumb{label: name, path: cur})
	}
	return out
}

type s3Task struct {
	cancel    context.CancelFunc
	label     string
	progress  string
	canceling bool
}

func (a *App) startS3Task(label string, work func(context.Context, func(string)) (string, error), finish func()) {
	if a.s3Task != nil || a.win == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &s3Task{cancel: cancel, label: label}
	a.s3Task = task
	win := a.win
	go func() {
		defer cancel()
		note, err := work(ctx, func(text string) {
			win.Update(func() {
				if a.s3Task == task {
					task.progress = text
				}
			})
		})
		win.Update(func() {
			if a.s3Task != task {
				return
			}
			a.s3Task = nil
			switch {
			case err == context.Canceled:
				a.statusNote = a.t("s3.canceled")
			case err != nil:
				a.statusNote = err.Error()
			default:
				a.statusNote = note
			}
			if finish != nil {
				finish()
			}
		})
	}()
}

func (a *App) refreshS3Tabs(id provider.HostID) {
	for _, t := range a.allTabs() {
		if t.HostID == id && t.CategoryID == "" {
			a.refreshTabPreserveSelection(t)
		}
	}
}

func (a *App) s3Button(c *ui.Context, id, text string) ui.Element {
	return ui.Box(c.Key(id)).Padding(3, 7).Radius(5).Background(a.palette.BgActive).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, text).FontSize(11).TextColor(a.palette.TextPrimary)
	})
}

func (a *App) s3DirectoryActionDefs(t *Tab, p *s3prov.Provider) []urlBarActionDef {
	actions := []urlBarActionDef{{
		key:  "s3-refresh",
		icon: theme.IconRefresh,
		tip:  a.t("s3.refresh"),
		onClick: func() {
			a.refreshTabPreserveSelection(t)
		},
	}}
	if !p.Capabilities().Writable {
		return actions
	}
	actions = append(actions,
		urlBarActionDef{
			key:  "s3-upload",
			icon: theme.IconUpload,
			tip:  a.t("s3.upload"),
			onClick: func() {
				a.pickS3Upload(p, t.Dir, "")
			},
		},
		urlBarActionDef{
			key:  "s3-new-file",
			icon: theme.IconFilePlus,
			tip:  a.t("menu.new_file"),
			onClick: func() {
				a.openNewFileDialog(t)
			},
		},
		urlBarActionDef{
			key:  "s3-new-folder",
			icon: theme.IconFolderPlus,
			tip:  a.t("menu.new_folder"),
			onClick: func() {
				a.openNewFolderDialog(t)
			},
		},
	)
	return actions
}

func (a *App) viewS3DirectoryFooter(c *ui.Context, t *Tab) {
	provider, ok := a.s3Provider(t.HostID)
	if !ok {
		return
	}
	readOnly := !provider.Capabilities().Writable
	if !readOnly && t.s3Next == "" {
		return
	}
	palette := a.palette
	ui.Row(c.Key("s3-directory-footer")).FillWidth().PaddingRight(filePaneEdgeInset).AlignItems(ui.Center).Gap(5).Children(func() {
		if readOnly {
			ui.Text(c, a.t("s3.read_only")).FontSize(11).TextColor(palette.TextMuted)
		}
		ui.Spacer(c)
		switch {
		case t.directorySearching() && t.s3PageErr != "":
			a.glassTooltip(c, ui.Text(c, a.t("s3.search_incomplete")).FontSize(11).TextColor(palette.TextMuted), t.s3PageErr)
			if a.directoryIconButton(c, "s3-retry", theme.IconRefresh, a.t("s3.search_retry")).Clicked() {
				t.searchInput.FocusWith(ui.FocusOptions{PreventScroll: true}, c)
				a.loadMoreS3(t)
			}
		case t.s3LoadingMore && t.s3PageSkeleton.visible:
			a.skeletonBar(c, 4).Size(64, 12)
		case t.directorySearching() && t.s3Next != "":
			ui.Text(c, a.t("s3.searching_directory")).FontSize(11).TextColor(palette.TextMuted)
		case t.s3LoadingMore:
			ui.Text(c, a.t("pane.loading")).FontSize(11).TextColor(palette.TextMuted)
		case t.s3Next != "":
			if a.directoryIconButton(c, "s3-more", theme.IconChevronDown, a.t("s3.more")).Clicked() {
				a.loadMoreS3(t)
			}
		}
	})
}

func (a *App) pickS3Upload(p *s3prov.Provider, dir, replace string) {
	if !p.Capabilities().Writable || (replace != "" && a.s3Task != nil) || a.win == nil {
		return
	}
	win, label := a.win, a.t("s3.upload")
	go func() {
		names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: label, Multiple: replace == ""})
		win.Update(func() {
			if err != nil {
				a.statusNote = err.Error()
				return
			}
			if len(names) > 0 {
				a.startS3Upload(p, dir, names, replace)
			}
		})
	}()
}

func (a *App) startS3Upload(p *s3prov.Provider, dir string, names []string, replace string) {
	if !p.Capabilities().Writable {
		a.statusNote = a.t("s3.write_unavailable")
		return
	}
	if replace == "" && a.eng != nil && a.eng.Transfers != nil {
		a.initiateTransfer(provider.LocalHostID, p.HostID(), names, dir, nil)
		return
	}
	tr := a.tr
	label := tr.T("s3.upload")
	a.startS3Task(label, func(ctx context.Context, progress func(string)) (string, error) {
		var uploaded []string
		var failures []error
		for _, local := range names {
			if ctx.Err() != nil {
				if len(failures) == 0 {
					return "", ctx.Err()
				}
				return "", errors.Join(append(failures, ctx.Err())...)
			}
			name := filepath.Base(local)
			target, err := s3prov.Child(dir, name, false)
			if replace != "" {
				target, err = replace, nil
			}
			if err == nil {
				target, err = p.NewObjectPath(target)
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
				continue
			}
			var etag string
			etag, err = p.ObjectETag(ctx, target)
			switch {
			case errors.Is(err, os.ErrNotExist) && replace == "":
				err = nil
			case err == nil && etag == "" && p.ConditionalWrites():
				err = s3prov.ErrUnsupported
			case err == nil:
				if etag == "" {
					etag = "*"
				}
				message := tr.Tf("s3.confirm_replace", s3prov.DisplayPath(target))
				if !a.confirmWaitContext(ctx, &confirmRequest{
					title:       label,
					message:     message,
					action:      tr.T("s3.replace"),
					cancel:      tr.T("dialog.cancel"),
					destructive: true,
				}) {
					continue
				}
			}
			if err == nil {
				err = uploadS3File(ctx, p, target, local, etag, func(done, total int64) {
					progress(fmt.Sprintf("%s · %s / %s", name, formatSize(done), formatSize(total)))
				})
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", name, err))
				if errors.Is(err, s3prov.ErrCommitUnknown) || ctx.Err() != nil {
					break
				}
			} else {
				uploaded = append(uploaded, s3prov.DisplayPath(target))
			}
		}
		if len(failures) > 0 {
			return "", errors.Join(failures...)
		}
		if len(uploaded) == 1 {
			return tr.Tf("s3.uploaded_path", uploaded[0]), nil
		}
		return tr.Tf("s3.uploaded", len(uploaded)), nil
	}, func() { a.refreshS3Tabs(p.HostID()) })
}

func uploadS3File(ctx context.Context, p *s3prov.Provider, target, local, etag string, progress func(int64, int64)) error {
	in, err := os.Open(local)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("choose a regular file")
	}
	progress(0, info.Size())
	return p.Upload(ctx, target, in, info.Size(), etag, func(n int64) { progress(n, info.Size()) })
}

func (a *App) startS3Create(p *s3prov.Provider, target string, folder bool) {
	if a.s3Task != nil {
		return
	}
	label := a.t("menu.new_file")
	if folder {
		label = a.t("menu.new_folder")
	}
	a.startS3Task(label, func(ctx context.Context, _ func(string)) (string, error) {
		if folder {
			return s3prov.DisplayPath(target), p.Mkdir(ctx, target)
		}
		target, err := p.NewObjectPath(target)
		if err != nil {
			return "", err
		}
		return s3prov.DisplayPath(target), p.Upload(ctx, target, bytes.NewReader(nil), 0, "", nil)
	}, func() { a.refreshS3Tabs(p.HostID()) })
}

func (a *App) startS3Download(p *s3prov.Provider, ent provider.Entry) {
	if a.s3Task != nil || a.win == nil || ent.IsDir {
		return
	}
	win, tr, home := a.win, a.tr, a.homeDir
	label := tr.T("s3.download")
	a.startS3Task(label, func(ctx context.Context, progress func(string)) (string, error) {
		name := ent.Name
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
			name = "download"
		}
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent: win, Title: label, DefaultPath: filepath.Join(home, name),
		})
		if err != nil || dest == "" {
			return "", err
		}
		_, err = os.Lstat(dest)
		replace := err == nil
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if replace && !a.confirmWaitContext(ctx, &confirmRequest{
			title:       label,
			message:     tr.Tf("s3.confirm_replace", dest),
			action:      tr.T("s3.replace"),
			cancel:      tr.T("dialog.cancel"),
			destructive: true,
		}) {
			return "", ctx.Err()
		}
		return tr.Tf("s3.downloaded", filepath.Base(dest)), downloadS3File(ctx, p, ent.Path, dest, replace, progress)
	}, nil)
}

func downloadS3File(ctx context.Context, p provider.FileProvider, source, dest string, replace bool, progress func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	body, size, err := p.OpenRead(ctx, source, provider.ReadRange{})
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := os.CreateTemp(filepath.Dir(dest), ".sonar-download-*")
	if err != nil {
		return err
	}
	tmp := out.Name()
	defer os.Remove(tmp)
	n, copyErr := io.Copy(out, body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		return errors.Join(copyErr, closeErr)
	}
	if n != size {
		return fmt.Errorf("downloaded %d bytes, expected %d", n, size)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	progress(formatSize(n))
	if replace {
		return os.Rename(tmp, dest)
	}
	return os.Link(tmp, dest)
}

func (a *App) startS3Delete(p *s3prov.Provider, entries []provider.Entry) {
	if !p.Capabilities().Writable || a.s3Task != nil || a.win == nil {
		return
	}
	tr := a.tr
	label := tr.T("s3.delete")
	paths := make([]string, len(entries))
	for i, entry := range entries {
		paths[i] = a.externalEntryPath(entry)
	}
	var deleted []string
	a.startS3Task(label, func(ctx context.Context, progress func(string)) (string, error) {
		if !a.confirmWaitContext(ctx, &confirmRequest{
			title:       label,
			message:     tr.Tf("s3.confirm_delete", len(entries), p.Bucket()),
			detail:      strings.Join(paths, "\n"),
			action:      label,
			cancel:      tr.T("dialog.cancel"),
			destructive: true,
		}) {
			return "", nil
		}
		pending := entries
		for len(pending) > 0 {
			removed, failed, issues, err := deleteS3Entries(ctx, p, pending, progress)
			deleted = append(deleted, removed...)
			if err != nil {
				return "", err
			}
			if len(failed) == 0 {
				break
			}
			detail := strings.Join(issues, "\n")
			message := tr.Tf("s3.delete_partial", len(deleted), len(failed))
			if !a.confirmWaitContext(ctx, &confirmRequest{
				title:   label,
				message: message,
				detail:  detail,
				action:  tr.T("s3.retry_failed"),
				cancel:  tr.T("dialog.cancel"),
			}) {
				return message, nil
			}
			pending = failed
		}
		return tr.Tf("s3.deleted", len(deleted)), nil
	}, func() {
		a.syncPreviewTabsOnTrash(p.HostID(), deleted)
		a.refreshS3Tabs(p.HostID())
	})
}

// deleteS3Entries returns the exact selection that can be retried.
func deleteS3Entries(ctx context.Context, p *s3prov.Provider, entries []provider.Entry, progress func(string)) (deleted []string, failed []provider.Entry, issues []string, err error) {
	for i, entry := range entries {
		if err := ctx.Err(); err != nil {
			return deleted, failed, issues, err
		}
		progress(fmt.Sprintf("%d / %d", i+1, len(entries)))
		if err := p.DeletePermanent(ctx, entry.Path); err != nil {
			failed = append(failed, entry)
			issues = append(issues, fmt.Sprintf("%s: %v", s3prov.DisplayPath(entry.Path), err))
		} else {
			deleted = append(deleted, entry.Path)
		}
	}
	return
}

func (a *App) buildS3DirMenu(m *ui.Menu, t *Tab, p *s3prov.Provider, dir string) {
	if m.Item(a.t("s3.refresh")).Chosen() && t.Dir == dir {
		a.refreshTabPreserveSelection(t)
	}
	a.appendFavoriteToggleMenuItem(m, t.HostID, dir)
	if !p.Capabilities().Writable {
		return
	}
	if m.Item(a.t("s3.upload")).Chosen() {
		a.pickS3Upload(p, dir, "")
	}
	if m.Item(a.t("menu.new_file")).Chosen() {
		a.openNewFileDialogInDir(t, dir)
	}
	if m.Item(a.t("menu.new_folder")).Chosen() {
		a.openNewFolderDialogInDir(t, dir)
	}
}

func (a *App) buildS3EntryMenu(c *ui.Context, m *ui.Menu, t *Tab, p *s3prov.Provider, ent provider.Entry, entries []provider.Entry) {
	if len(entries) == 0 {
		entries = []provider.Entry{ent}
	}
	selPaths := make([]string, 0, len(entries))
	for _, e := range entries {
		selPaths = append(selPaths, e.Path)
	}
	if len(entries) <= 1 {
		if m.Item(a.t("menu.open")).Chosen() {
			a.openEntry(t, ent)
		}
		if ent.IsDir {
			if a.effectiveViewMode(t) == ViewTree && m.Item(a.t("menu.expand_folder")).Chosen() {
				a.toggleTreeDir(t, ent.Path)
			}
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
			m.Submenu(a.t("menu.more"), func(sub *ui.Menu) {
				a.appendFavoriteToggleMenuItem(sub, ent.HostID, ent.Path)
			})
		} else if p.Capabilities().Writable && m.Item(a.t("s3.replace")).Chosen() {
			a.pickS3Upload(p, path.Dir(ent.Path), ent.Path)
		}
	}
	dlLbl := a.t("transfer.menu_download_local")
	if len(entries) > 1 {
		dlLbl = a.tf("transfer.menu_download_local_n", len(entries))
	}
	if m.Item(dlLbl).Chosen() {
		a.startDownloadToLocal(p.HostID(), selPaths)
	}
	if len(entries) > 0 {
		allIn, _ := a.spaceRefPresence(entries)
		stageLbl := a.t("menu.add_to_space")
		if allIn {
			stageLbl = a.t("menu.remove_from_space")
		}
		if m.Item(stageLbl).Chosen() {
			a.toggleSpaceForEntries(entries)
		}
	}
	if len(entries) <= 1 {
		if !ent.IsDir {
			if link, ok := p.ExternalLink(ent.Path); ok {
				if m.Item(a.t("menu.copy_access_link")).Chosen() {
					c.WriteClipboard(link)
					a.statusNote = a.t("note.copied_access_link")
				}
			}
			if m.Item(a.t("menu.copy_temp_link")).Chosen() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				var link string
				var err error
				if a.s3PresignFn != nil {
					link, err = a.s3PresignFn(ctx, p, ent.Path, time.Hour)
				} else {
					link, err = p.PresignedURL(ctx, ent.Path, time.Hour)
				}
				cancel()
				if err != nil {
					a.statusNote = a.tf("s3.presign_failed", err.Error())
				} else {
					c.WriteClipboard(link)
					a.statusNote = a.t("note.copied_temp_link")
				}
			}
		}
		if m.Item(a.t("menu.copy_path")).Chosen() {
			c.WriteClipboard(a.externalEntryPath(ent))
		}
	}
	if p.Capabilities().Writable {
		m.Separator()
		if m.Item(a.t("s3.delete")).Danger().Chosen() {
			a.startS3Delete(p, entries)
		}
	}
}
