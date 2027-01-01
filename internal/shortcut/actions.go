package shortcut

// Group identifies the settings/cheat-sheet section an action belongs to.
type Group string

const (
	GroupNavigation Group = "navigation"
	GroupGlobal     Group = "global"
	GroupFileOps    Group = "file_ops"
	GroupViews      Group = "views"
	GroupSystem     Group = "system"
)

// Stable action identifiers persisted in config.toml. Do not rename them
// without a migration.
const (
	ActionQuickJump          = "quick_jump"
	ActionGlobalQuickJump    = "quick_jump_global"
	ActionEditPath           = "edit_path"
	ActionFind               = "find"
	ActionHistoryBack        = "history_back"
	ActionHistoryForward     = "history_forward"
	ActionGoParent           = "go_parent"
	ActionToggleSidebar      = "toggle_sidebar"
	ActionTogglePreview      = "toggle_preview"
	ActionOpenSettings       = "open_settings"
	ActionShowShortcuts      = "show_shortcuts"
	ActionNewFolder          = "new_folder"
	ActionNewFile            = "new_file"
	ActionRename             = "rename"
	ActionCopyPath           = "copy_path"
	ActionTrash              = "trash"
	ActionHiddenFiles        = "hidden_files"
	ActionViewList           = "view_list"
	ActionViewGrid           = "view_grid"
	ActionViewTree           = "view_tree"
	ActionViewGallery        = "view_gallery"
	ActionSplitPreviewRight  = "split_preview_right"
	ActionSplitPreviewDown   = "split_preview_down"
	ActionSplitDirVertical   = "split_dir_vertical"
	ActionSplitDirHorizontal = "split_dir_horizontal"
	ActionClosePreviewTab    = "close_preview_tab"
	ActionNewTab             = "new_tab"
	ActionReopenTab          = "reopen_tab"
	ActionCloseTabOrWindow   = "close_tab_or_window"
	ActionCloseWindow        = "close_window"
	ActionCopy               = "copy"
	ActionCut                = "cut"
	ActionPaste              = "paste"
	ActionSelectAll          = "select_all"
	ActionUndo               = "undo"
	ActionOpenSelected       = "open_selected"
	ActionClearSelection     = "clear_selection"
	ActionMoveUp             = "move_up"
	ActionMoveDown           = "move_down"
	ActionMoveLeft           = "move_left"
	ActionMoveRight          = "move_right"
	ActionExtendSelection    = "extend_selection"
)

// Action describes one user-facing shortcut command and its default slots.
// Defaults are the portable config representations, resolved against the
// current platform by DefaultBindings.
type Action struct {
	ID               string
	Group            Group
	LabelKey         string
	Defaults         []string
	PlatformDefaults map[string][]string
	Customizable     bool
	ShowInSettings   bool
	ShowInCheatSheet bool
}

// DefaultBindings returns this platform's default slots for the action.
func (a Action) DefaultBindings(goos string) []string {
	if v, ok := a.PlatformDefaults[goos]; ok {
		return append([]string(nil), v...)
	}
	return append([]string(nil), a.Defaults...)
}

// Actions is the single source of truth for every keyboard command Sonar
// knows about. Keep the order intentional: it drives settings and the cheat
// sheet.
var Actions = []Action{
	{ID: ActionQuickJump, Group: GroupNavigation, LabelKey: "shortcuts.item.quick_jump", Defaults: []string{"CmdOrCtrl+K", "CmdOrCtrl+Shift+F"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionGlobalQuickJump, Group: GroupGlobal, LabelKey: "shortcuts.item.global_quick_jump", Defaults: []string{"Alt+Shift+Space"}, PlatformDefaults: map[string][]string{"darwin": {"CmdOrCtrl+Shift+F"}}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionFind, Group: GroupNavigation, LabelKey: "pane.find_directory", Defaults: []string{"CmdOrCtrl+F"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionEditPath, Group: GroupNavigation, LabelKey: "shortcuts.item.edit_path", Defaults: []string{"CmdOrCtrl+L"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionHistoryBack, Group: GroupNavigation, LabelKey: "shortcuts.item.history_back", Defaults: []string{"CmdOrCtrl+BracketLeft"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionHistoryForward, Group: GroupNavigation, LabelKey: "shortcuts.item.history_forward", Defaults: []string{"CmdOrCtrl+BracketRight"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionGoParent, Group: GroupNavigation, LabelKey: "shortcuts.item.parent_dir", Defaults: []string{"Backspace"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionToggleSidebar, Group: GroupNavigation, LabelKey: "shortcuts.item.toggle_sidebar", Defaults: []string{"CmdOrCtrl+B"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionTogglePreview, Group: GroupNavigation, LabelKey: "shortcuts.item.toggle_preview", Defaults: []string{"CmdOrCtrl+P", "Space"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionOpenSettings, Group: GroupNavigation, LabelKey: "shortcuts.item.open_settings", Defaults: []string{"CmdOrCtrl+,"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionShowShortcuts, Group: GroupNavigation, LabelKey: "shortcuts.item.cheat_sheet", Defaults: []string{"CmdOrCtrl+/", "Shift+/"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},

	{ID: ActionNewFolder, Group: GroupFileOps, LabelKey: "shortcuts.item.new_folder", Defaults: []string{"CmdOrCtrl+Shift+N"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionNewFile, Group: GroupFileOps, LabelKey: "shortcuts.item.new_file", Defaults: []string{"CmdOrCtrl+N"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionRename, Group: GroupFileOps, LabelKey: "shortcuts.item.rename", Defaults: []string{"F2", "CmdOrCtrl+R"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionCopyPath, Group: GroupFileOps, LabelKey: "shortcuts.item.copy_path", Defaults: []string{"CmdOrCtrl+Shift+C"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionTrash, Group: GroupFileOps, LabelKey: "shortcuts.item.trash", Defaults: []string{"CmdOrCtrl+Backspace", "Delete"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionHiddenFiles, Group: GroupFileOps, LabelKey: "shortcuts.item.hidden_files", Defaults: []string{"CmdOrCtrl+Shift+."}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},

	{ID: ActionViewList, Group: GroupViews, LabelKey: "shortcuts.item.view_list", Defaults: []string{"CmdOrCtrl+1"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionViewGrid, Group: GroupViews, LabelKey: "shortcuts.item.view_grid", Defaults: []string{"CmdOrCtrl+2"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionViewTree, Group: GroupViews, LabelKey: "shortcuts.item.view_tree", Defaults: []string{"CmdOrCtrl+3"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionViewGallery, Group: GroupViews, LabelKey: "shortcuts.item.view_gallery", Defaults: []string{"CmdOrCtrl+4"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionSplitPreviewRight, Group: GroupViews, LabelKey: "shortcuts.item.split_right", Defaults: []string{"CmdOrCtrl+Backslash"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionSplitPreviewDown, Group: GroupViews, LabelKey: "shortcuts.item.split_down", Defaults: []string{"CmdOrCtrl+Shift+Backslash"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionSplitDirVertical, Group: GroupViews, LabelKey: "shortcuts.item.split_dir_vertical", Defaults: []string{"Alt+CmdOrCtrl+Backslash"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionSplitDirHorizontal, Group: GroupViews, LabelKey: "shortcuts.item.split_dir_horizontal", Defaults: []string{"Alt+CmdOrCtrl+Shift+Backslash"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionClosePreviewTab, Group: GroupViews, LabelKey: "shortcuts.item.close_preview_tab", Defaults: []string{"CmdOrCtrl+Shift+W"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionNewTab, Group: GroupViews, LabelKey: "shortcuts.item.new_tab", Defaults: []string{"CmdOrCtrl+T"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionReopenTab, Group: GroupViews, LabelKey: "shortcuts.item.reopen_tab", Defaults: []string{"CmdOrCtrl+Shift+T"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionCloseTabOrWindow, Group: GroupViews, LabelKey: "shortcuts.item.close_tab_or_window", Defaults: []string{"CmdOrCtrl+W"}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionCloseWindow, Group: GroupViews, LabelKey: "shortcuts.item.close_window", Defaults: []string{""}, PlatformDefaults: map[string][]string{"darwin": {"Alt+CmdOrCtrl+W"}}, Customizable: true, ShowInSettings: true, ShowInCheatSheet: true},

	{ID: ActionCopy, Group: GroupSystem, LabelKey: "shortcuts.item.copy", Defaults: []string{"CmdOrCtrl+C"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionCut, Group: GroupSystem, LabelKey: "shortcuts.item.cut", Defaults: []string{"CmdOrCtrl+X"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionPaste, Group: GroupSystem, LabelKey: "shortcuts.item.paste", Defaults: []string{"CmdOrCtrl+V"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionSelectAll, Group: GroupSystem, LabelKey: "shortcuts.item.select_all", Defaults: []string{"CmdOrCtrl+A"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionUndo, Group: GroupSystem, LabelKey: "shortcuts.item.undo", Defaults: []string{"CmdOrCtrl+Z"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionOpenSelected, Group: GroupSystem, LabelKey: "shortcuts.item.open_selected", Defaults: []string{"Enter"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionClearSelection, Group: GroupSystem, LabelKey: "shortcuts.item.clear_selection", Defaults: []string{"Escape"}, ShowInSettings: true, ShowInCheatSheet: true},
	{ID: ActionMoveUp, Group: GroupSystem, LabelKey: "shortcuts.item.move_up", Defaults: []string{"Up"}, ShowInSettings: true, ShowInCheatSheet: false},
	{ID: ActionMoveDown, Group: GroupSystem, LabelKey: "shortcuts.item.move_down", Defaults: []string{"Down"}, ShowInSettings: true, ShowInCheatSheet: false},
	{ID: ActionMoveLeft, Group: GroupSystem, LabelKey: "shortcuts.item.move_left", Defaults: []string{"Left"}, ShowInSettings: true, ShowInCheatSheet: false},
	{ID: ActionMoveRight, Group: GroupSystem, LabelKey: "shortcuts.item.move_right", Defaults: []string{"Right"}, ShowInSettings: true, ShowInCheatSheet: false},
	{ID: ActionExtendSelection, Group: GroupSystem, LabelKey: "shortcuts.item.shift_arrows", Defaults: []string{"Shift+Up", "Shift+Down"}, ShowInSettings: true, ShowInCheatSheet: true},
}

// ActionByID finds an action by its stable identifier.
func ActionByID(id string) (Action, bool) {
	for _, a := range Actions {
		if a.ID == id {
			return a, true
		}
	}
	return Action{}, false
}

// ActionsInGroup returns actions in registry order for one section.
func ActionsInGroup(g Group) []Action {
	var out []Action
	for _, a := range Actions {
		if a.Group == g {
			out = append(out, a)
		}
	}
	return out
}
