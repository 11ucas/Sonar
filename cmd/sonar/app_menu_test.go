package main

import (
	"runtime"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo"
)

func topMenuLabels(items []*mygo.MenuItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Label)
	}
	return out
}

func findMenuByLabel(items []*mygo.MenuItem, label string) *mygo.MenuItem {
	for _, it := range items {
		if it.Label == label {
			return it
		}
		if len(it.Submenu) > 0 {
			if found := findMenuByLabel(it.Submenu, label); found != nil {
				return found
			}
		}
	}
	return nil
}

func collectAllItems(items []*mygo.MenuItem) []*mygo.MenuItem {
	var out []*mygo.MenuItem
	for _, it := range items {
		out = append(out, it)
		if len(it.Submenu) > 0 {
			out = append(out, collectAllItems(it.Submenu)...)
		}
	}
	return out
}

func TestBuildMacMenuTemplateLocalizationAndStructure(t *testing.T) {
	km := shortcut.NewKeymap(nil, "")
	state := mainwin.MenuState{
		HasWindow:       true,
		CanCreateInDir:  true,
		CanGoParent:     true,
		CanFind:         true,
		CanSplitDir:     true,
		ShowSidebar:     true,
		HasDesktop:      true,
		HasDocuments:    true,
		HasDownloads:    true,
		HasApplications: true,
	}

	cases := []struct {
		lang string
		want []string
	}{
		{
			lang: i18n.LangZH,
			want: []string{"Sonar", "文件", "编辑", "显示", "前往", "窗口", "帮助"},
		},
		{
			lang: i18n.LangEN,
			want: []string{"Sonar", "File", "Edit", "View", "Go", "Window", "Help"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			items := buildMacMenuTemplate(tc.lang, km, state, false, macMenuActions{})
			got := topMenuLabels(items)
			if len(got) != len(tc.want) {
				t.Fatalf("top menu count = %d (%v), want %d (%v)", len(got), got, len(tc.want), tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Fatalf("top menu[%d] = %q, want %q (all=%v)", i, got[i], tc.want[i], got)
				}
			}
			if items[0].Role != mygo.RoleAppMenu {
				t.Fatalf("first menu role = %q, want %q", items[0].Role, mygo.RoleAppMenu)
			}
			if items[5].Role != mygo.RoleWindowMenu {
				t.Fatalf("window menu role = %q, want %q", items[5].Role, mygo.RoleWindowMenu)
			}
			if items[6].Role != mygo.RoleHelp {
				t.Fatalf("help menu role = %q, want %q", items[6].Role, mygo.RoleHelp)
			}

			// Ensure no dead web-view roles exist anywhere in the menu tree.
			forbiddenRoles := map[mygo.MenuRole]bool{
				mygo.RoleViewMenu:       true,
				mygo.RoleReload:         true,
				mygo.RoleForceReload:    true,
				mygo.RoleToggleDevTools: true,
				mygo.RoleResetZoom:      true,
				mygo.RoleZoomIn:         true,
				mygo.RoleZoomOut:        true,
			}
			for _, it := range collectAllItems(items) {
				if forbiddenRoles[it.Role] {
					t.Fatalf("found forbidden web-view role %q on item %q", it.Role, it.Label)
				}
			}
		})
	}
}

func TestBuildMacMenuTemplateSuspended(t *testing.T) {
	km := shortcut.NewKeymap(nil, "")
	items := buildMacMenuTemplate(i18n.LangZH, km, mainwin.MenuState{HasWindow: true}, true, macMenuActions{})
	if len(items) != 1 || items[0].Role != mygo.RoleAppMenu {
		t.Fatalf("expected suspended menu to keep only RoleAppMenu, got %+v", items)
	}
}

func TestSafeMenuAcceleratorProtectsTextInputs(t *testing.T) {
	km := shortcut.NewKeymap(nil, "")
	for _, id := range []string{
		shortcut.ActionGoParent,     // Backspace
		shortcut.ActionOpenSelected, // Enter
		shortcut.ActionTrash,        // CmdOrCtrl+Backspace
		shortcut.ActionRename,       // F2 (default primary)
		shortcut.ActionCopy,         // CmdOrCtrl+C
		shortcut.ActionCut,          // CmdOrCtrl+X
		shortcut.ActionPaste,        // CmdOrCtrl+V
		shortcut.ActionSelectAll,    // CmdOrCtrl+A
		shortcut.ActionUndo,         // CmdOrCtrl+Z
	} {
		if got := safeMenuAccelerator(km, id); got != "" {
			t.Fatalf("expected %s to omit menu accelerator to avoid input conflicts, got %q", id, got)
		}
	}

	for _, id := range []string{
		shortcut.ActionOpenSettings,
		shortcut.ActionNewTab,
		shortcut.ActionNewFolder,
		shortcut.ActionNewFile,
		shortcut.ActionCloseTabOrWindow,
		shortcut.ActionViewList,
		shortcut.ActionViewGrid,
		shortcut.ActionViewTree,
		shortcut.ActionViewGallery,
		shortcut.ActionToggleSidebar,
		shortcut.ActionTogglePreview,
		shortcut.ActionHiddenFiles,
		shortcut.ActionHistoryBack,
		shortcut.ActionHistoryForward,
		shortcut.ActionEditPath,
		shortcut.ActionFind,
		shortcut.ActionQuickJump,
		shortcut.ActionShowShortcuts,
	} {
		if got := safeMenuAccelerator(km, id); got == "" {
			t.Fatalf("expected safe accelerator for %s, got empty string", id)
		}
	}

	// ActionCloseWindow only defines a default shortcut on darwin.
	if runtime.GOOS == "darwin" {
		if got := safeMenuAccelerator(km, shortcut.ActionCloseWindow); got == "" {
			t.Fatalf("expected safe accelerator for %s on darwin, got empty string", shortcut.ActionCloseWindow)
		}
	}
	darwinKM := shortcut.NewKeymap(map[string][]string{
		shortcut.ActionCloseWindow: {"Alt+CmdOrCtrl+W"},
	}, "")
	if got := safeMenuAccelerator(darwinKM, shortcut.ActionCloseWindow); got == "" {
		t.Fatalf("expected safe accelerator for explicit %s binding, got empty string", shortcut.ActionCloseWindow)
	}
}

func TestBuildMacMenuTemplateDynamicState(t *testing.T) {
	km := shortcut.NewKeymap(nil, "")
	state := mainwin.MenuState{
		HasWindow:      true,
		ViewMode:       mainwin.ViewTree,
		SortField:      mainwin.SortModified,
		SortDesc:       true,
		ShowSidebar:    false,
		ShowPreview:    true,
		ShowHidden:     true,
		CanGoBack:      true,
		CanGoForward:   false,
		CanGoParent:    false,
		CanCreateInDir: true,
		HasSelection:   false,
		TrashHasItems:  false,
	}
	items := buildMacMenuTemplate(i18n.LangZH, km, state, false, macMenuActions{})

	assertChecked := func(label string, want bool) {
		t.Helper()
		it := findMenuByLabel(items, label)
		if it == nil {
			t.Fatalf("missing menu item %q", label)
		}
		if it.Checked != want {
			t.Fatalf("item %q checked=%v, want %v", label, it.Checked, want)
		}
	}
	assertDisabled := func(label string, want bool) {
		t.Helper()
		it := findMenuByLabel(items, label)
		if it == nil {
			t.Fatalf("missing menu item %q", label)
		}
		if it.Disabled != want {
			t.Fatalf("item %q disabled=%v, want %v", label, it.Disabled, want)
		}
	}

	assertChecked("为树状", true)
	assertChecked("为列表", false)
	assertChecked("修改日期", true)
	assertChecked("名称", false)
	assertChecked("降序", true)
	assertChecked("升序", false)
	assertChecked("显示隐藏文件", true)

	assertDisabled("返回", false)
	assertDisabled("前进", true)
	assertDisabled("上一级文件夹", true)
	assertDisabled("打开", true)
	assertDisabled("重命名…", true)
	assertDisabled("移至废纸篓", true)
	assertDisabled("清倒废纸篓…", true)

	if findMenuByLabel(items, "显示侧边栏") == nil {
		t.Fatalf("expected '显示侧边栏' when sidebar is hidden")
	}
	if findMenuByLabel(items, "隐藏预览面板") == nil {
		t.Fatalf("expected '隐藏预览面板' when preview is visible")
	}

	if macMenuKey(i18n.LangZH, km, state, false) == macMenuKey(i18n.LangZH, km, mainwin.MenuState{HasWindow: true}, false) {
		t.Fatalf("expected macMenuKey to change when menu state changes")
	}
}
