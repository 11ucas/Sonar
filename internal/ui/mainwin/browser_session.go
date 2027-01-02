package mainwin

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
)

type browserSessionFile struct {
	Tabs   []browserSessionTab `json:"tabs"`
	Active int                 `json:"active"`
}

type browserSessionTab struct {
	Onboarding     bool   `json:"onboarding,omitempty"`
	HostID         string `json:"host_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	CategoryID     string `json:"category_id,omitempty"`
	CategoryLbl    string `json:"category_label,omitempty"`
	TrashView      bool   `json:"trash_view,omitempty"`
	RecentTab      int    `json:"recent_tab,omitempty"`
	NativeTagKey   string `json:"native_tag_key,omitempty"`
	NativeTagName  string `json:"native_tag_name,omitempty"`
	NativeTagColor uint8  `json:"native_tag_color,omitempty"`
	NativeTagMixed bool   `json:"native_tag_mixed,omitempty"`
	WorkspaceID    string `json:"workspace_id,omitempty"`
	WorkspaceName  string `json:"workspace_name,omitempty"`
	WorkspaceIcon  string `json:"workspace_icon,omitempty"`
	WorkspaceColor string `json:"workspace_color,omitempty"`
	ViewMode       int    `json:"view_mode,omitempty"`
}

func browserSessionPath() string {
	return filepath.Join(config.ConfigDir(), "browser-session.json")
}

// saveBrowserSession persists the current window's browser tabs for the next launch.
func (a *App) saveBrowserSession() {
	if a == nil || !a.persistCfg || a.dirRoot == nil {
		return
	}
	tabs := a.allTabs()
	if len(tabs) == 0 {
		return
	}
	cur := a.curTab()
	file := browserSessionFile{}
	for _, t := range tabs {
		if t == nil {
			continue
		}
		if t == cur {
			file.Active = len(file.Tabs)
		}
		file.Tabs = append(file.Tabs, browserSessionTab{
			Onboarding:     t.Onboarding,
			HostID:         string(t.HostID),
			Dir:            t.Dir,
			CategoryID:     t.CategoryID,
			CategoryLbl:    t.CategoryLbl,
			TrashView:      t.TrashView,
			RecentTab:      int(t.RecentTab),
			NativeTagKey:   t.NativeTagKey,
			NativeTagName:  t.NativeTagName,
			NativeTagColor: t.NativeTagColor,
			NativeTagMixed: t.NativeTagMixed,
			WorkspaceID:    t.WorkspaceID,
			WorkspaceName:  t.WorkspaceName,
			WorkspaceIcon:  t.WorkspaceIcon,
			WorkspaceColor: t.WorkspaceColor,
			ViewMode:       int(t.ViewMode),
		})
	}
	if len(file.Tabs) > 30 {
		file.Tabs = file.Tabs[len(file.Tabs)-30:]
		file.Active -= len(file.Tabs)
	}
	if file.Active < 0 || file.Active >= len(file.Tabs) {
		file.Active = 0
	}
	data, err := json.Marshal(file)
	if err != nil {
		return
	}
	path := browserSessionPath()
	go func() {
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, data, 0o600)
	}()
}

// RestoreBrowserSession replaces the initial default tab with the previously
// saved browser tabs. It is intended for the initial normal launch of the app.
func (a *App) RestoreBrowserSession() bool {
	if a == nil || !a.persistCfg {
		return false
	}
	data, err := os.ReadFile(browserSessionPath())
	if err != nil {
		return false
	}
	var file browserSessionFile
	if err := json.Unmarshal(data, &file); err != nil || len(file.Tabs) == 0 {
		return false
	}
	a.ensureDirTree()
	a.favorites = resolveFavorites(a.homeDir, a.snapshotFavoritesConfig())
	a.rebuildWorkspacesFromConfig()
	var restored []*Tab
	activeIdx := file.Active
	for i, s := range file.Tabs {
		if i >= 20 {
			break
		}
		if s.Onboarding {
			restored = append(restored, a.newOnboardingTab())
			continue
		}
		hostID := provider.HostID(s.HostID)
		if hostID == "" {
			hostID = provider.LocalHostID
		}
		if hostID != provider.LocalHostID {
			if _, ok := a.eng.Registry.Get(hostID); !ok {
				continue
			}
		}
		if s.Dir == "" {
			continue
		}
		t := a.newWorkspaceTab(hostID, s.Dir)
		t.CategoryID = s.CategoryID
		t.CategoryLbl = s.CategoryLbl
		t.TrashView = s.TrashView
		t.RecentTab = recent.TabKind(s.RecentTab)
		t.NativeTagKey = s.NativeTagKey
		t.NativeTagName = s.NativeTagName
		t.NativeTagColor = s.NativeTagColor
		t.NativeTagMixed = s.NativeTagMixed
		t.WorkspaceID = s.WorkspaceID
		t.WorkspaceName = s.WorkspaceName
		t.WorkspaceIcon = s.WorkspaceIcon
		t.WorkspaceColor = s.WorkspaceColor
		t.ViewMode = ViewMode(s.ViewMode)
		if i != activeIdx {
			t.restorePending = true
		}
		restored = append(restored, t)
	}
	if len(restored) == 0 {
		return false
	}
	if activeIdx < 0 || activeIdx >= len(restored) {
		activeIdx = 0
	}
	active := restored[activeIdx]
	if active.Onboarding {
		a.clearDirLoadingForRestore()
	}
	pane := &DirPane{ID: a.allocDirID(), Tabs: restored, ActiveIdx: activeIdx}
	a.dirRoot = &DirSplitNode{ID: a.allocDirID(), Pane: pane}
	a.activeDirPaneID = pane.ID
	a.showPreview = false
	if active.Onboarding {
		// Deferred init will not run a directory load for Onboarding; keep the
		// onboarding tab ready and load the remaining tabs lazily on switch.
		active.DirLoading = false
	}
	a.updateWindowTitle()
	return true
}

func (a *App) clearDirLoadingForRestore() {}

// loadRestoredTab triggers the appropriate loader after a restored inactive
// browser tab becomes active for the first time.
func (a *App) loadRestoredTab(t *Tab) {
	if t == nil || !t.restorePending {
		return
	}
	t.restorePending = false
	if t.Onboarding {
		return
	}
	switch {
	case t.WorkspaceID != "":
		a.navigateWorkspace(t, t.WorkspaceID, false)
	case t.TrashView:
		a.loadTrashInternal(t)
	case t.CategoryID == recentCategoryID:
		a.loadRecentInternal(t, t.RecentTab)
	case t.CategoryID == appResourceCategoryID:
		a.loadAppResourceInternal(t)
	case t.nativeTagView():
		a.loadCategoryPage(t, true, true)
	default:
		t.CategoryID = ""
		a.loadDirInternal(t, t.HostID, t.Dir, "")
	}
}
