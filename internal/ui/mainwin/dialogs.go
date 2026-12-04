package mainwin

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/ui/theme"
)

func (a *App) openRenameDialog(t *Tab, ent provider.Entry) {
	a.dialogKind = DialogRename
	a.dialogTarget = t
	a.dialogEntry = ent
	a.dialogInput = ent.Name
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFolderDialog(t *Tab) {
	if t == nil || t.CategoryID != "" {
		return
	}
	a.dialogKind = DialogNewFolder
	a.dialogTarget = t
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) openNewFileDialog(t *Tab) {
	if t == nil || t.CategoryID != "" {
		return
	}
	a.dialogKind = DialogNewFile
	a.dialogTarget = t
	a.dialogEntry = provider.Entry{}
	a.dialogInput = ""
	a.dialogErr = ""
	a.dialogOpen = true
}

func (a *App) submitDialog() {
	name := strings.TrimSpace(a.dialogInput)
	if name == "" || strings.ContainsAny(name, `/\`) {
		a.dialogErr = "Please enter a valid name without path separators"
		return
	}
	t := a.dialogTarget
	if t == nil {
		a.dialogOpen = false
		return
	}
	ctx := context.Background()
	var err error
	switch a.dialogKind {
	case DialogRename:
		newPath := filepath.Join(filepath.Dir(a.dialogEntry.Path), name)
		if newPath == a.dialogEntry.Path {
			a.dialogOpen = false
			return
		}
		err = a.eng.FileOps.Rename(ctx, a.dialogEntry.HostID, a.dialogEntry.Path, newPath)
		if err == nil {
			a.statusNote = "Renamed to " + name
		}
	case DialogNewFolder:
		dirPath := filepath.Join(t.Dir, name)
		err = a.eng.FileOps.Mkdir(ctx, t.HostID, dirPath)
		if err == nil {
			a.statusNote = "Created folder " + name
		}
	case DialogNewFile:
		filePath := filepath.Join(t.Dir, name)
		err = a.eng.FileOps.CreateFile(ctx, t.HostID, filePath)
		if err == nil {
			a.statusNote = "Created file " + name
		}
	}
	if err != nil {
		a.dialogErr = err.Error()
		return
	}
	a.dialogOpen = false
	a.dialogKind = DialogNone
	a.reloadVisibleTabs()
}

func (a *App) viewActionDialog(c *ui.Context) {
	p := a.palette
	title := "Action"
	placeholder := "Enter name..."
	confirmLabel := "Confirm"
	switch a.dialogKind {
	case DialogRename:
		title = "Rename"
		placeholder = "New name"
		confirmLabel = "Rename"
	case DialogNewFolder:
		title = "New Folder"
		placeholder = "Folder name"
		confirmLabel = "Create"
	case DialogNewFile:
		title = "New File"
		placeholder = "File name (e.g. notes.md)"
		confirmLabel = "Create"
	}

	ui.Column(c).Width(420).Background(p.BgElevated).Padding(18).Gap(12).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		if a.dialogKind == DialogRename {
			ui.Text(c, a.dialogEntry.Path).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		} else if a.dialogTarget != nil {
			ui.Text(c, a.dialogTarget.Dir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderStrong).Radius(7).Children(func() {
			inp := ui.TextInput(c, &a.dialogInput).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder(placeholder)
			if inp.Submitted() {
				a.submitDialog()
			}
		})

		if a.dialogErr != "" {
			ui.Text(c, a.dialogErr).FontSize(11.5).TextColor(p.AccentDanger)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.Box(c).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, "Cancel").FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.dialogOpen = false
			}
			okBtn := ui.Box(c).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, confirmLabel).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if okBtn.Clicked() {
				a.submitDialog()
			}
		})
	})
}

func (a *App) buildEntryContextMenu(c *ui.Context, m *ui.Menu, t *Tab, ent provider.Entry) {
	selCount := len(a.selectedEntries(t))
	multi := selCount > 1

	if !multi {
		if m.Item("Open").Shortcut(0, ui.KeyEnter).Chosen() {
			a.openEntry(t, ent)
		}
		if m.Item("Open in New Tab").Chosen() {
			a.openInNewTab(ent)
		}
		if m.Item("Open in Terminal").Chosen() {
			a.openInTerminal(ent.Path, ent.IsDir)
		}
		m.Separator()
	}

	copyLbl, cutLbl, trashLbl := "Copy", "Cut", "Move to Trash"
	if multi {
		copyLbl = fmt.Sprintf("Copy %d Items", selCount)
		cutLbl = fmt.Sprintf("Cut %d Items", selCount)
		trashLbl = fmt.Sprintf("Move %d Items to Trash", selCount)
	}
	if m.Item(copyLbl).Shortcut(ui.Cmd, ui.KeyC).Chosen() {
		a.copySelectedToClipboard(t, false)
	}
	if m.Item(cutLbl).Shortcut(ui.Cmd, ui.KeyX).Chosen() {
		a.copySelectedToClipboard(t, true)
	}
	if m.Item("Paste").Shortcut(ui.Cmd, ui.KeyV).Disabled(a.clipboard == nil || len(a.clipboard.Paths) == 0 || t.CategoryID != "").Chosen() {
		a.pasteClipboard(t)
	}
	if !multi {
		if m.Item("Copy Full Path").Shortcut(ui.Cmd|ui.Shift, ui.KeyC).Chosen() {
			c.WriteClipboard(ent.Path)
			a.statusNote = "Copied path"
		}
	}
	m.Separator()
	if !multi {
		if m.Item("Rename...").Shortcut(0, ui.KeyF2).Chosen() {
			a.openRenameDialog(t, ent)
		}
	}
	if t.CategoryID == "" {
		if m.Item("New Folder...").Shortcut(ui.Cmd|ui.Shift, ui.KeyN).Chosen() {
			a.openNewFolderDialog(t)
		}
		if m.Item("New File...").Shortcut(ui.Cmd, ui.KeyN).Chosen() {
			a.openNewFileDialog(t)
		}
	}
	m.Separator()
	if multi {
		m.Submenu(fmt.Sprintf("AI Category (%d Items)", selCount), func(sub *ui.Menu) {
			for _, cat := range a.cats {
				catID := cat.ID
				if sub.Item(cat.Name).Chosen() {
					for _, e := range a.selectedEntries(t) {
						if !e.IsDir {
							a.setManualCategory(t, e, catID)
						}
					}
				}
			}
		})
	} else if !ent.IsDir {
		curCat := a.currentEntryCategoryID(ent)
		locked := a.isCurrentEntryLocked(ent)
		m.Submenu("AI Category", func(sub *ui.Menu) {
			for _, cat := range a.cats {
				catID := cat.ID
				if sub.Item(cat.Name).Checked(curCat == catID).Chosen() {
					a.setManualCategory(t, ent, catID)
				}
			}
			sub.Separator()
			if sub.Item("Re-classify Now").Chosen() {
				a.reclassifyFileNow(ent)
			}
			if sub.Item("Unlock Manual Lock").Disabled(!locked).Chosen() {
				a.unlockFileCategory(ent)
			}
		})
	} else {
		if m.Item("Organize Folder...").Chosen() {
			subTab := &Tab{HostID: ent.HostID, Dir: ent.Path}
			a.openOrganizeModal(subTab)
		}
	}
	m.Separator()
	if m.Item(trashLbl).Shortcut(ui.Cmd, ui.KeyBackspace).Danger().Chosen() {
		a.trashSelected(t)
	}
}

func (a *App) buildDirContextMenu(m *ui.Menu, t *Tab) {
	if m.Item("New Folder...").Shortcut(ui.Cmd|ui.Shift, ui.KeyN).Disabled(t.CategoryID != "").Chosen() {
		a.openNewFolderDialog(t)
	}
	if m.Item("New File...").Shortcut(ui.Cmd, ui.KeyN).Disabled(t.CategoryID != "").Chosen() {
		a.openNewFileDialog(t)
	}
	if m.Item("Paste").Shortcut(ui.Cmd, ui.KeyV).Disabled(a.clipboard == nil || t.CategoryID != "").Chosen() {
		a.pasteClipboard(t)
	}
	m.Separator()
	if m.Item("Organize Folder...").Disabled(t.CategoryID != "").Chosen() {
		a.openOrganizeModal(t)
	}
	if m.Item("Open in Terminal").Disabled(t.CategoryID != "").Chosen() {
		a.openInTerminal(t.Dir, true)
	}
}

func (a *App) viewQuickJumpModal(c *ui.Context) {
	p := a.palette
	pq := search.ParseQuery(a.quickQuery)

	ui.Column(c).Width(640).MaxHeight(450).Background(p.BgElevated).Children(func() {
		// Top Search Input + Mode Pills
		ui.Row(c).FillWidth().Height(48).PaddingX(14).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Icon(c, theme.IconSearch).Size(16, 16).TextColor(p.TextSecondary)
			inp := ui.TextInput(c, &a.quickQuery).Grow(1).
				Background(ui.Color{}).Border(0, ui.Color{}).FocusRing(false).
				Placeholder("Fuzzy jump path (e.g. snr/int/pv)...")
			if a.quickQuery != a.quickLastQ {
				a.quickSelected = 0
				a.runQuickSearch()
			}
			_ = inp
			a.modePill(c, "/ Dirs", pq.Mode == search.ModeDirsOnly, "/")
			a.modePill(c, "# AI", pq.Mode == search.ModeCategory, "#")
			a.modePill(c, "? Content", pq.Mode == search.ModeContent, "?")
			a.modePill(c, "@ Host", pq.Mode == search.ModeHost, "@")
		})

		// Section header
		ui.Row(c).FillWidth().Padding(8, 14, 4, 14).Children(func() {
			ui.Text(c, "BEST MATCHES · FRECENCY").FontSize(10.5).FontWeight(500).TextColor(p.TextMuted)
			ui.Spacer(c)
			ui.Text(c, fmt.Sprintf("%d hits", len(a.quickHits))).FontSize(10.5).TextColor(p.TextMuted)
		})

		// Results list with character-level fuzzy match highlighting
		if len(a.quickHits) == 0 {
			ui.Box(c).FillWidth().Padding(24).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "No matching paths in index").FontSize(13).TextColor(p.TextMuted)
			})
		} else {
			ui.List(c, &a.quickList, len(a.quickHits), func(i int) {
				hit := a.quickHits[i]
				sel := i == a.quickSelected
				row := ui.Row(c).FillWidth().Height(36).PaddingX(10).Gap(8).
					AlignItems(ui.Center).Radius(7).Cursor(ui.CursorPointer)
				if sel {
					row.Background(p.BgActive)
				}
				row.Children(func() {
					ic := theme.IconFile
					if hit.IsDir {
						ic = theme.IconFolder
					}
					icCol := p.TextSecondary
					if sel {
						icCol = p.TextPrimary
					}
					ui.Icon(c, ic).Size(15, 15).TextColor(icCol)
					spans := buildMatchSpans(hit.DisplayPath, hit.MatchIndices, p)
					ui.RichText(c, spans...).FontSize(13).SingleLine().TruncateStart().Grow(1)
					if len(hit.Tags) > 0 {
						ui.Box(c).Padding(1, 6).Radius(4).Border(1, p.BorderDefault).Children(func() {
							ui.Text(c, "#"+hit.Tags[0]).FontSize(10.5).TextColor(p.TextSecondary)
						})
					}
					ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgKbd).Children(func() {
						ui.Text(c, "@"+string(hit.HostID)).FontSize(10.5).TextColor(p.TextMuted)
					})
				})
				if row.Clicked() {
					a.activateQuickHit(hit)
				}
			}).Height(296).FillWidth().PaddingX(8).PaddingY(4)
		}

		// Footer shortcut hints
		ui.Row(c).FillWidth().Height(34).PaddingX(14).AlignItems(ui.Center).Gap(14).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			a.kbdHint(c, "↵", "Jump to Folder")
			a.kbdHint(c, "⌘↵", "Open")
			a.kbdHint(c, "⌥↵", "Terminal")
			ui.Spacer(c)
			a.kbdHint(c, "Esc", "Close")
		})
	})
}

func buildMatchSpans(displayPath string, matchIndices []int, p theme.Palette) []ui.Span {
	if len(matchIndices) == 0 {
		return []ui.Span{{Text: displayPath, Color: p.TextPrimary}}
	}
	hitSet := make(map[int]bool, len(matchIndices))
	for _, idx := range matchIndices {
		hitSet[idx] = true
	}
	runes := []rune(displayPath)
	var spans []ui.Span
	var buf strings.Builder
	curHit := hitSet[0]

	flush := func() {
		if buf.Len() == 0 {
			return
		}
		if curHit {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextMatch, Weight: 600})
		} else {
			spans = append(spans, ui.Span{Text: buf.String(), Color: p.TextSecondary})
		}
		buf.Reset()
	}

	for i, r := range runes {
		isHit := hitSet[i]
		if i > 0 && isHit != curHit {
			flush()
			curHit = isHit
		}
		buf.WriteRune(r)
	}
	flush()
	return spans
}

func (a *App) modePill(c *ui.Context, label string, active bool, prefix string) {
	p := a.palette
	bg := p.BgInput
	fg := p.TextMuted
	if active {
		bg = p.BgActive
		fg = p.TextPrimary
	}
	b := ui.Box(c).Padding(2, 6).Radius(5).Background(bg).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(fg)
	})
	if b.Clicked() {
		a.quickQuery = prefix
		a.runQuickSearch()
	}
}

func (a *App) kbdHint(c *ui.Context, key, label string) {
	p := a.palette
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
			ui.Text(c, key).FontSize(10.5).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(11).TextColor(p.TextMuted)
	})
}
