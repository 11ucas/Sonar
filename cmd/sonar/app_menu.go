package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type macMenuActions struct {
	About                func(win *mygo.Window)
	CheckUpdates         func(win *mygo.Window)
	Settings             func(win *mygo.Window)
	NewWindow            func()
	NewTab               func(win *mygo.Window)
	NewFolder            func(win *mygo.Window)
	NewFile              func(win *mygo.Window)
	OpenSelected         func(win *mygo.Window)
	OpenInNewTab         func(win *mygo.Window)
	OpenInNewWindow      func(win *mygo.Window)
	Rename               func(win *mygo.Window)
	ToggleSpace          func(win *mygo.Window)
	MoveToTrash          func(win *mygo.Window)
	EmptyTrash           func(win *mygo.Window)
	CloseTab             func(win *mygo.Window)
	ClosePreviewTab      func(win *mygo.Window)
	CloseWindow          func(win *mygo.Window)
	CopyPath             func(win *mygo.Window)
	FindInFolder         func(win *mygo.Window)
	QuickJump            func(win *mygo.Window)
	SetViewMode          func(win *mygo.Window, mode mainwin.ViewMode)
	SetSortField         func(win *mygo.Window, field mainwin.SortField)
	SetSortDesc          func(win *mygo.Window, desc bool)
	ToggleSidebar        func(win *mygo.Window)
	TogglePreview        func(win *mygo.Window)
	ToggleHiddenFiles    func(win *mygo.Window)
	SplitPreviewRight    func(win *mygo.Window)
	SplitPreviewDown     func(win *mygo.Window)
	SplitDirVertical     func(win *mygo.Window)
	SplitDirHorizontal   func(win *mygo.Window)
	Refresh              func(win *mygo.Window)
	GoBack               func(win *mygo.Window)
	GoForward            func(win *mygo.Window)
	GoParent             func(win *mygo.Window)
	GoRecent             func(win *mygo.Window)
	GoLocalDir           func(win *mygo.Window, dir string)
	GoICloudDrive        func(win *mygo.Window)
	GoTrash              func(win *mygo.Window)
	OpenSpace            func()
	GoToFolder           func(win *mygo.Window)
	ConnectServer        func(win *mygo.Window)
	ShowShortcuts        func(win *mygo.Window)
	ShowMacOSPermissions func(win *mygo.Window)
	OpenReleaseNotes     func(win *mygo.Window)
	OpenReportIssue      func(win *mygo.Window)
}

func invokeMenu(fn func()) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) {
		if fn != nil {
			fn()
		}
	}
}

func invokeMenuWin(fn func(*mygo.Window)) func(*mygo.MenuItem, *mygo.Window) {
	return func(_ *mygo.MenuItem, win *mygo.Window) {
		if fn != nil {
			fn(win)
		}
	}
}

// safeMenuAccelerator returns a portable accelerator string suitable for a
// native macOS NSMenuItem, or "" when binding the chord at the menu bar level
// would intercept keys inside text inputs or collide with standard edit roles.
func safeMenuAccelerator(km *shortcut.Keymap, actionID string) string {
	if km == nil {
		return ""
	}
	b, ok := km.Primary(actionID)
	if !ok || b.IsZero() {
		return ""
	}
	hasPrimaryMod := b.Mods&(shortcut.ModCmdOrCtrl|shortcut.ModCmd|shortcut.ModCtrl) != 0
	if !hasPrimaryMod {
		return ""
	}
	onlyPrimary := b.Mods & ^(shortcut.ModCmdOrCtrl | shortcut.ModCmd) == 0
	if onlyPrimary {
		switch b.Key {
		case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeySpace, ui.KeyEscape,
			ui.KeyC, ui.KeyX, ui.KeyV, ui.KeyA, ui.KeyZ:
			return ""
		}
	}
	if b.Mods == (shortcut.ModCmdOrCtrl|shortcut.ModShift) && b.Key == ui.KeyZ {
		return ""
	}
	return b.String()
}

func macMenuKey(norm string, km *shortcut.Keymap, state mainwin.MenuState, suspended bool) string {
	return fmt.Sprintf(
		"%s|%t|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s",
		norm, suspended,
		safeMenuAccelerator(km, shortcut.ActionOpenSettings),
		safeMenuAccelerator(km, shortcut.ActionNewTab),
		safeMenuAccelerator(km, shortcut.ActionNewFolder),
		safeMenuAccelerator(km, shortcut.ActionNewFile),
		safeMenuAccelerator(km, shortcut.ActionRename),
		safeMenuAccelerator(km, shortcut.ActionClosePreviewTab),
		safeMenuAccelerator(km, shortcut.ActionCloseTabOrWindow),
		safeMenuAccelerator(km, shortcut.ActionCloseWindow),
		safeMenuAccelerator(km, shortcut.ActionCopyPath),
		safeMenuAccelerator(km, shortcut.ActionFind),
		safeMenuAccelerator(km, shortcut.ActionQuickJump),
		safeMenuAccelerator(km, shortcut.ActionViewList),
		safeMenuAccelerator(km, shortcut.ActionViewGrid),
		safeMenuAccelerator(km, shortcut.ActionViewTree),
		safeMenuAccelerator(km, shortcut.ActionViewGallery),
		safeMenuAccelerator(km, shortcut.ActionToggleSidebar),
		safeMenuAccelerator(km, shortcut.ActionTogglePreview),
		safeMenuAccelerator(km, shortcut.ActionHiddenFiles),
		safeMenuAccelerator(km, shortcut.ActionSplitPreviewRight),
		safeMenuAccelerator(km, shortcut.ActionSplitPreviewDown),
		safeMenuAccelerator(km, shortcut.ActionSplitDirVertical),
		state.Key()+"|"+
			safeMenuAccelerator(km, shortcut.ActionSplitDirHorizontal)+"|"+
			safeMenuAccelerator(km, shortcut.ActionHistoryBack)+"|"+
			safeMenuAccelerator(km, shortcut.ActionHistoryForward)+"|"+
			safeMenuAccelerator(km, shortcut.ActionEditPath)+"|"+
			safeMenuAccelerator(km, shortcut.ActionShowShortcuts),
	)
}

func buildMacMenuTemplate(norm string, km *shortcut.Keymap, state mainwin.MenuState, suspended bool, acts macMenuActions) []*mygo.MenuItem {
	if suspended {
		return []*mygo.MenuItem{{Role: mygo.RoleAppMenu}}
	}
	tr := i18n.New(norm)
	homeDir, _ := os.UserHomeDir()
	goDir := func(sub string) func(*mygo.MenuItem, *mygo.Window) {
		var target string
		if sub == "/Applications" {
			target = sub
		} else if homeDir != "" {
			target = filepath.Join(homeDir, sub)
		}
		return func(_ *mygo.MenuItem, win *mygo.Window) {
			if acts.GoLocalDir != nil && target != "" {
				acts.GoLocalDir(win, target)
			}
		}
	}

	spaceLabel := tr.T("appmenu.add_to_space")
	if state.SelectedInSpace {
		spaceLabel = tr.T("appmenu.remove_from_space")
	}
	sidebarLabel := tr.T("appmenu.toggle_sidebar_show")
	if state.ShowSidebar {
		sidebarLabel = tr.T("appmenu.toggle_sidebar_hide")
	}
	previewLabel := tr.T("appmenu.toggle_preview_show")
	if state.ShowPreview {
		previewLabel = tr.T("appmenu.toggle_preview_hide")
	}

	fileWin := state.HasWindow && !state.IsImageEditor
	viewEnabled := fileWin && !state.IsGitProject

	return []*mygo.MenuItem{
		{
			Role:  mygo.RoleAppMenu,
			Label: "Sonar",
			Submenu: []*mygo.MenuItem{
				{
					Label: tr.T("appmenu.about"),
					Click: invokeMenuWin(acts.About),
				},
				{
					Label: tr.T("appmenu.check_updates"),
					Click: invokeMenuWin(acts.CheckUpdates),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.settings"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionOpenSettings),
					Click:       invokeMenuWin(acts.Settings),
				},
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: tr.T("appmenu.file"),
			Submenu: []*mygo.MenuItem{
				{
					Label: tr.T("appmenu.new_window"),
					Click: invokeMenu(acts.NewWindow),
				},
				{
					Label:       tr.T("appmenu.new_tab"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionNewTab),
					Click:       invokeMenuWin(acts.NewTab),
				},
				{
					Label:       tr.T("appmenu.new_folder"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionNewFolder),
					Disabled:    !state.CanCreateInDir,
					Click:       invokeMenuWin(acts.NewFolder),
				},
				{
					Label:       tr.T("appmenu.new_file"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionNewFile),
					Disabled:    !state.CanCreateInDir,
					Click:       invokeMenuWin(acts.NewFile),
				},
				mygo.Separator(),
				{
					Label:    tr.T("appmenu.open"),
					Disabled: !state.HasSelection,
					Click:    invokeMenuWin(acts.OpenSelected),
				},
				{
					Label:    tr.T("appmenu.open_new_tab"),
					Disabled: !state.CanOpenNewTab,
					Click:    invokeMenuWin(acts.OpenInNewTab),
				},
				{
					Label:    tr.T("appmenu.open_new_window"),
					Disabled: !state.CanOpenNewWindow,
					Click:    invokeMenuWin(acts.OpenInNewWindow),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.rename"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionRename),
					Disabled:    !state.CanRename,
					Click:       invokeMenuWin(acts.Rename),
				},
				{
					Label:    spaceLabel,
					Disabled: !state.HasSelection,
					Click:    invokeMenuWin(acts.ToggleSpace),
				},
				mygo.Separator(),
				{
					Label:    tr.T("appmenu.move_to_trash"),
					Disabled: !state.CanTrash,
					Click:    invokeMenuWin(acts.MoveToTrash),
				},
				{
					Label:    tr.T("appmenu.empty_trash"),
					Disabled: !state.TrashHasItems,
					Click:    invokeMenuWin(acts.EmptyTrash),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.close_tab"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionCloseTabOrWindow),
					Disabled:    !state.HasWindow,
					Click:       invokeMenuWin(acts.CloseTab),
				},
				{
					Label:       tr.T("appmenu.close_preview_tab"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionClosePreviewTab),
					Disabled:    !state.HasPreviewTab,
					Click:       invokeMenuWin(acts.ClosePreviewTab),
				},
				{
					Label:       tr.T("appmenu.close_window"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionCloseWindow),
					Disabled:    !state.HasWindow,
					Click:       invokeMenuWin(acts.CloseWindow),
				},
			},
		},
		{
			Label: tr.T("appmenu.edit"),
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleUndo},
				{Role: mygo.RoleRedo},
				mygo.Separator(),
				{Role: mygo.RoleCut},
				{Role: mygo.RoleCopy},
				{Role: mygo.RolePaste},
				{Role: mygo.RoleDelete},
				{Role: mygo.RoleSelectAll},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.copy_path"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionCopyPath),
					Disabled:    !state.HasSelection,
					Click:       invokeMenuWin(acts.CopyPath),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.find_in_folder"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionFind),
					Disabled:    !state.CanFind,
					Click:       invokeMenuWin(acts.FindInFolder),
				},
				{
					Label:       tr.T("appmenu.quick_jump"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionQuickJump),
					Click:       invokeMenuWin(acts.QuickJump),
				},
			},
		},
		{
			Label: tr.T("appmenu.view"),
			Submenu: []*mygo.MenuItem{
				{
					Label:       tr.T("appmenu.view_list"),
					Type:        mygo.MenuItemRadio,
					Checked:     viewEnabled && state.ViewMode == mainwin.ViewList,
					Disabled:    !viewEnabled,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionViewList),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						if acts.SetViewMode != nil {
							acts.SetViewMode(win, mainwin.ViewList)
						}
					},
				},
				{
					Label:       tr.T("appmenu.view_grid"),
					Type:        mygo.MenuItemRadio,
					Checked:     viewEnabled && state.ViewMode == mainwin.ViewGrid,
					Disabled:    !viewEnabled,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionViewGrid),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						if acts.SetViewMode != nil {
							acts.SetViewMode(win, mainwin.ViewGrid)
						}
					},
				},
				{
					Label:       tr.T("appmenu.view_tree"),
					Type:        mygo.MenuItemRadio,
					Checked:     viewEnabled && state.ViewMode == mainwin.ViewTree,
					Disabled:    !viewEnabled,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionViewTree),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						if acts.SetViewMode != nil {
							acts.SetViewMode(win, mainwin.ViewTree)
						}
					},
				},
				{
					Label:       tr.T("appmenu.view_gallery"),
					Type:        mygo.MenuItemRadio,
					Checked:     viewEnabled && state.ViewMode == mainwin.ViewGallery,
					Disabled:    !viewEnabled,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionViewGallery),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						if acts.SetViewMode != nil {
							acts.SetViewMode(win, mainwin.ViewGallery)
						}
					},
				},
				mygo.Separator(),
				{
					Label:    tr.T("appmenu.sort_by"),
					Disabled: !fileWin,
					Submenu: []*mygo.MenuItem{
						{
							Label:    tr.T("appmenu.sort_name"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && state.SortField == mainwin.SortName,
							Disabled: !fileWin,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortField != nil {
									acts.SetSortField(win, mainwin.SortName)
								}
							},
						},
						{
							Label:    tr.T("appmenu.sort_size"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && state.SortField == mainwin.SortSize,
							Disabled: !fileWin,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortField != nil {
									acts.SetSortField(win, mainwin.SortSize)
								}
							},
						},
						{
							Label:    tr.T("appmenu.sort_modified"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && state.SortField == mainwin.SortModified,
							Disabled: !fileWin,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortField != nil {
									acts.SetSortField(win, mainwin.SortModified)
								}
							},
						},
						{
							Label:    tr.T("appmenu.sort_added"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && state.SortField == mainwin.SortAdded,
							Disabled: !fileWin || state.IsCategoryView,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortField != nil {
									acts.SetSortField(win, mainwin.SortAdded)
								}
							},
						},
						mygo.Separator(),
						{
							Label:    tr.T("appmenu.sort_asc"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && !state.SortDesc,
							Disabled: !fileWin,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortDesc != nil {
									acts.SetSortDesc(win, false)
								}
							},
						},
						{
							Label:    tr.T("appmenu.sort_desc"),
							Type:     mygo.MenuItemRadio,
							Checked:  fileWin && state.SortDesc,
							Disabled: !fileWin,
							Click: func(_ *mygo.MenuItem, win *mygo.Window) {
								if acts.SetSortDesc != nil {
									acts.SetSortDesc(win, true)
								}
							},
						},
					},
				},
				mygo.Separator(),
				{
					Label:       sidebarLabel,
					Disabled:    !fileWin,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionToggleSidebar),
					Click:       invokeMenuWin(acts.ToggleSidebar),
				},
				{
					Label:       previewLabel,
					Disabled:    !fileWin || state.IsGallery || state.IsGitProject,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionTogglePreview),
					Click:       invokeMenuWin(acts.TogglePreview),
				},
				{
					Label:       tr.T("appmenu.show_hidden"),
					Type:        mygo.MenuItemCheckbox,
					Checked:     fileWin && state.ShowHidden,
					Disabled:    !fileWin,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionHiddenFiles),
					Click:       invokeMenuWin(acts.ToggleHiddenFiles),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.split_preview_right"),
					Disabled:    !fileWin,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionSplitPreviewRight),
					Click:       invokeMenuWin(acts.SplitPreviewRight),
				},
				{
					Label:       tr.T("appmenu.split_preview_down"),
					Disabled:    !fileWin,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionSplitPreviewDown),
					Click:       invokeMenuWin(acts.SplitPreviewDown),
				},
				{
					Label:       tr.T("appmenu.split_dir_vertical"),
					Disabled:    !fileWin || !state.CanSplitDir,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionSplitDirVertical),
					Click:       invokeMenuWin(acts.SplitDirVertical),
				},
				{
					Label:       tr.T("appmenu.split_dir_horizontal"),
					Disabled:    !fileWin || !state.CanSplitDir,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionSplitDirHorizontal),
					Click:       invokeMenuWin(acts.SplitDirHorizontal),
				},
				mygo.Separator(),
				{
					Label:    tr.T("appmenu.refresh"),
					Disabled: !fileWin,
					Click:    invokeMenuWin(acts.Refresh),
				},
				mygo.Separator(),
				{
					Role:  mygo.RoleToggleFullScreen,
					Label: tr.T("appmenu.toggle_fullscreen"),
				},
			},
		},
		{
			Label: tr.T("appmenu.go"),
			Submenu: []*mygo.MenuItem{
				{
					Label:       tr.T("appmenu.back"),
					Disabled:    !state.CanGoBack,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionHistoryBack),
					Click:       invokeMenuWin(acts.GoBack),
				},
				{
					Label:       tr.T("appmenu.forward"),
					Disabled:    !state.CanGoForward,
					Accelerator: safeMenuAccelerator(km, shortcut.ActionHistoryForward),
					Click:       invokeMenuWin(acts.GoForward),
				},
				{
					Label:    tr.T("appmenu.enclosing_folder"),
					Disabled: !state.CanGoParent,
					Click:    invokeMenuWin(acts.GoParent),
				},
				mygo.Separator(),
				{
					Label: tr.T("appmenu.recents"),
					Click: invokeMenuWin(acts.GoRecent),
				},
				{
					Label:    tr.T("appmenu.desktop"),
					Disabled: !state.HasDesktop && homeDir == "",
					Click:    goDir("Desktop"),
				},
				{
					Label:    tr.T("appmenu.documents"),
					Disabled: !state.HasDocuments && homeDir == "",
					Click:    goDir("Documents"),
				},
				{
					Label:    tr.T("appmenu.downloads"),
					Disabled: !state.HasDownloads && homeDir == "",
					Click:    goDir("Downloads"),
				},
				{
					Label: tr.T("appmenu.home"),
					Click: func(_ *mygo.MenuItem, win *mygo.Window) {
						if acts.GoLocalDir != nil && homeDir != "" {
							acts.GoLocalDir(win, homeDir)
						}
					},
				},
				{
					Label:    tr.T("appmenu.applications"),
					Disabled: !state.HasApplications,
					Click:    goDir("/Applications"),
				},
				{
					Label: tr.T("appmenu.icloud_drive"),
					Click: invokeMenuWin(acts.GoICloudDrive),
				},
				{
					Label: tr.T("appmenu.trash"),
					Click: invokeMenuWin(acts.GoTrash),
				},
				{
					Label: tr.T("appmenu.space"),
					Click: invokeMenu(acts.OpenSpace),
				},
				mygo.Separator(),
				{
					Label:       tr.T("appmenu.go_to_folder"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionEditPath),
					Click:       invokeMenuWin(acts.GoToFolder),
				},
				{
					Label: tr.T("appmenu.connect_server"),
					Click: invokeMenuWin(acts.ConnectServer),
				},
			},
		},
		{
			Role:  mygo.RoleWindowMenu,
			Label: tr.T("appmenu.window"),
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleMinimize},
				{Role: mygo.RoleZoom},
				mygo.Separator(),
				{
					Label: tr.T("appmenu.sonar_space"),
					Click: invokeMenu(acts.OpenSpace),
				},
				mygo.Separator(),
				{Role: mygo.RoleFront},
			},
		},
		{
			Role:  mygo.RoleHelp,
			Label: tr.T("appmenu.help"),
			Submenu: []*mygo.MenuItem{
				{
					Label:       tr.T("appmenu.shortcuts"),
					Accelerator: safeMenuAccelerator(km, shortcut.ActionShowShortcuts),
					Click:       invokeMenuWin(acts.ShowShortcuts),
				},
				{
					Label: tr.T("appmenu.macos_permissions"),
					Click: invokeMenuWin(acts.ShowMacOSPermissions),
				},
				mygo.Separator(),
				{
					Label: tr.T("appmenu.check_updates"),
					Click: invokeMenuWin(acts.CheckUpdates),
				},
				{
					Label: tr.T("appmenu.release_notes"),
					Click: invokeMenuWin(acts.OpenReleaseNotes),
				},
				{
					Label: tr.T("appmenu.report_issue"),
					Click: invokeMenuWin(acts.OpenReportIssue),
				},
			},
		},
	}
}
