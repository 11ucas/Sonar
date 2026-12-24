package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/ui/mainwin"
	"github.com/egoist/mygo"
)

func snapshotMenuItems(b *strings.Builder, items []*mygo.MenuItem, depth int) {
	for _, it := range items {
		indent := strings.Repeat("  ", depth)
		fmt.Fprintf(b, "%s%q role=%q type=%q checked=%t disabled=%t\n",
			indent, it.Label, string(it.Role), string(it.Type), it.Checked, it.Disabled)
		if len(it.Submenu) > 0 {
			snapshotMenuItems(b, it.Submenu, depth+1)
		}
	}
}

func TestBuildMacMenuTemplateGoldenStructureAndChecks(t *testing.T) {
	// Nil keymap keeps accelerator strings out of the structural golden: the
	// portable shortcut hook is covered separately by TestSafeMenuAccelerator*.
	state := mainwin.MenuState{
		HasWindow:        true,
		ViewMode:         mainwin.ViewGrid,
		SortField:        mainwin.SortSize,
		SortDesc:         true,
		ShowSidebar:      true,
		ShowPreview:      true,
		ShowHidden:       true,
		CanGoBack:        true,
		CanGoForward:     true,
		CanGoParent:      true,
		CanCreateInDir:   true,
		CanFind:          true,
		CanRename:        true,
		CanTrash:         true,
		CanOpenNewTab:    true,
		CanOpenNewWindow: true,
		CanSplitDir:      true,
		IsCategoryView:   true,
		HasSelection:     true,
		SelectedIsDir:    true,
		SelectedInSpace:  true,
		TrashHasItems:    true,
		HasPreviewTab:    true,
		HasDesktop:       true,
		HasDocuments:     true,
		HasDownloads:     true,
		HasApplications:  true,
	}
	items := buildMacMenuTemplate(i18n.LangEN, nil, state, false, macMenuActions{})
	var b strings.Builder
	snapshotMenuItems(&b, items, 0)
	got := b.String()

	goldenPath := filepath.Join("testdata", "mainwin-menu-en.golden")
	if os.Getenv("UPDATE_MAINWIN_MENU_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wantBytes, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read menu golden: %v", err)
	}
	// Git checkouts on Windows may materialize LF golden files with CRLF.
	want := strings.ReplaceAll(string(wantBytes), "\r\n", "\n")
	if got != want {
		t.Fatalf("macOS menu template drifted from %s (re-run with UPDATE_MAINWIN_MENU_GOLDEN=1 after an intentional change):\n%s", goldenPath, firstDiffLine(got, want))
	}
}

func firstDiffLine(got, want string) string {
	gotLines := strings.Split(got, "\n")
	wantLines := strings.Split(want, "\n")
	for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			return fmt.Sprintf("line %d:\n got: %s\nwant: %s", i+1, g, w)
		}
	}
	return "snapshots differ only by trailing newline"
}

func TestBuildMacMenuTemplateDynamicLabelsAndGalleryDisablesPreview(t *testing.T) {
	tr := i18n.New(i18n.LangEN)
	state := mainwin.MenuState{
		HasWindow:       true,
		ViewMode:        mainwin.ViewGallery,
		ShowSidebar:     false,
		ShowPreview:     false,
		IsGallery:       true,
		SelectedInSpace: false,
		TrashHasItems:   false,
		HasApplications: true,
	}
	items := buildMacMenuTemplate(i18n.LangEN, nil, state, false, macMenuActions{})
	find := func(key string) *mygo.MenuItem {
		t.Helper()
		label := tr.T(key)
		it := findMenuByLabel(items, label)
		if it == nil {
			t.Fatalf("missing menu item %q (%s)", label, key)
		}
		return it
	}
	if it := find("appmenu.toggle_sidebar_show"); it.Disabled || it.Checked {
		t.Fatalf("show-sidebar item = checked:%v disabled:%v, want enabled toggle", it.Checked, it.Disabled)
	}
	if findMenuByLabel(items, tr.T("appmenu.toggle_sidebar_hide")) != nil {
		t.Fatal("hide-sidebar label should not render while sidebar is hidden")
	}
	preview := find("appmenu.toggle_preview_show")
	if !preview.Disabled {
		t.Fatal("gallery mode should disable preview toggle menu item")
	}
	if find("appmenu.add_to_space") == nil {
		t.Fatal("add-to-space label should render when selection is not in Space")
	}
	if it := find("appmenu.empty_trash"); !it.Disabled {
		t.Fatal("empty-trash should be disabled without trash items")
	}
	if it := find("appmenu.view_gallery"); !it.Checked || it.Type != mygo.MenuItemRadio {
		t.Fatalf("gallery radio = checked:%v type:%q, want checked radio", it.Checked, it.Type)
	}

	// Git project mode disables every view/sort item and preview toggle.
	state.IsGitProject = true
	state.HasSelection = false
	state.SelectedInSpace = false
	items = buildMacMenuTemplate(i18n.LangEN, nil, state, false, macMenuActions{})
	for _, key := range []string{
		"appmenu.view_list", "appmenu.view_grid", "appmenu.view_tree", "appmenu.view_gallery",
		"appmenu.toggle_preview_show",
	} {
		if it := find(key); !it.Disabled || it.Checked {
			t.Errorf("git project item %s = checked:%v disabled:%v, want disabled unchecked", key, it.Checked, it.Disabled)
		}
	}
	if it := find("appmenu.open"); !it.Disabled {
		t.Fatal("open should be disabled without selection")
	}
}
