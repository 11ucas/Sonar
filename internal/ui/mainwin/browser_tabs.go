package mainwin

import (
	"context"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/recent"
)

const onboardingHistoryEntry = "\x00onboarding"

const onboardingCategoryID = "onboarding"

type closedTabSnapshot struct {
	Onboarding     bool
	HostID         provider.HostID
	Dir            string
	CategoryID     string
	CategoryLbl    string
	TrashView      bool
	RecentTab      recent.TabKind
	NativeTagKey   string
	NativeTagName  string
	NativeTagColor uint8
	NativeTagMixed bool
	WorkspaceID    string
	WorkspaceName  string
	WorkspaceIcon  string
	WorkspaceColor string
	BackStack      []string
	ForwardStack   []string
	ViewMode       ViewMode
	ShowHidden     bool
}

// newOnboardingTab creates a tab that renders the Onboarding start page.
func (a *App) newOnboardingTab() *Tab {
	t := a.newWorkspaceTab(provider.LocalHostID, a.homeDir)
	t.Onboarding = true
	t.CategoryID = onboardingCategoryID
	t.CategoryLbl = a.t("sidebar.new_tab")
	t.Dir = ""
	t.OnboardingFocusReq = true
	t.ShowPreview = false
	t.SelectedIdx = -1
	t.AnchorIdx = -1
	t.Entries = nil
	t.Filtered = nil
	return t
}

// openOnboardingTabInPane opens a new Onboarding browser tab in paneID.
func (a *App) openOnboardingTabInPane(paneID uint64) *Tab {
	if a.settingsOpen {
		a.CloseSettingsModal()
	}
	a.ensureDirTree()
	pane := a.dirRoot.findPane(paneID)
	if pane == nil {
		pane = a.activeDirPane()
	}
	if pane == nil {
		return nil
	}
	cur := pane.activeTab()
	a.markWindowInteracted()
	a.clearAllPendingAutoPreviews()
	if cur != nil {
		cur.stopS3SearchPage()
	}
	t := a.newOnboardingTab()
	pane.Tabs = append(pane.Tabs, t)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = t.ID
	a.activeDirPaneID = pane.ID
	a.showPreview = false
	a.updateWindowTitle()
	a.saveBrowserSession()
	a.ensureOnboardingRecentLoaded()
	return t
}

// clearOnboardingState turns an Onboarding tab into an ordinary browsing tab.
func (a *App) clearOnboardingState(t *Tab) {
	if t == nil || !t.Onboarding {
		return
	}
	t.Onboarding = false
	if t.CategoryID == onboardingCategoryID {
		t.CategoryID = ""
		t.CategoryLbl = ""
	}
	t.OnboardingQuery = ""
	t.OnboardingPendingQ = ""
	t.OnboardingSearching = false
	t.OnboardingHits = nil
	t.OnboardingSearchGen++
	t.OnboardingFocusReq = false
}

// resetTabToOnboarding resets an existing tab into the Onboarding state.
func (a *App) resetTabToOnboarding(t *Tab) {
	if t == nil {
		return
	}
	if !t.Onboarding {
		a.storeClosedTab(t)
	}
	a.destroyTabPreviewWebViews(t)
	t.clearPendingAutoPreview()
	t.resetDirLoading()
	t.resetCategoryLoading()
	t.resetTreeState()
	t.clearBrowsingResults()
	t.resetDirectorySearch()
	t.clearAppResourceState()
	t.RecentItems = nil
	t.RecentSections = nil
	t.RecentListRows = nil
	t.recentEntryToRow = nil
	a.clearGalleryPreview(t)
	a.closeMultiColumnImmediate(t)
	t.HostID = provider.LocalHostID
	t.Dir = ""
	t.CategoryID = onboardingCategoryID
	t.CategoryLbl = a.t("sidebar.new_tab")
	t.TrashView = false
	t.TrashItems = nil
	t.NativeTagKey = ""
	t.NativeTagName = ""
	t.NativeTagColor = 0
	t.NativeTagMixed = false
	t.WorkspaceID = ""
	t.WorkspaceName = ""
	t.WorkspaceIcon = ""
	t.WorkspaceColor = ""
	t.WorkspaceMembers = nil
	a.clearWorkspaceMemberContext(t)
	t.BackStack = nil
	t.ForwardStack = nil
	t.PathEditing = false
	t.PathErr = ""
	t.PathFocusReq = false
	t.Onboarding = true
	t.OnboardingQuery = ""
	t.OnboardingPendingQ = ""
	t.OnboardingSearching = false
	t.OnboardingHits = nil
	t.OnboardingSearchGen++
	t.OnboardingFocusReq = true
	t.SelectedIdx = -1
	t.AnchorIdx = -1
	t.SelectedSet = nil
	t.ShowPreview = false
	t.PreviewRoot = nil
	t.ActivePreviewPaneID = 0
	a.ensureTabPreviewTree(t)
	if t == a.curTab() {
		a.showPreview = false
	}
	a.ensureOnboardingRecentLoaded()
	a.updateWindowTitle()
	a.saveBrowserSession()
}

// enterOnboardingFromHistory restores the Onboarding page from back/forward history.
func (a *App) enterOnboardingFromHistory(t *Tab) {
	if t == nil {
		return
	}
	back := append([]string(nil), t.BackStack...)
	fwd := append([]string(nil), t.ForwardStack...)
	t.Onboarding = true
	a.resetTabToOnboarding(t)
	t.BackStack = back
	t.ForwardStack = fwd
}

func (a *App) snapshotClosedTab(t *Tab) closedTabSnapshot {
	s := closedTabSnapshot{
		Onboarding:     t.Onboarding,
		HostID:         t.HostID,
		Dir:            t.Dir,
		CategoryID:     t.CategoryID,
		CategoryLbl:    t.CategoryLbl,
		TrashView:      t.TrashView,
		RecentTab:      t.RecentTab,
		NativeTagKey:   t.NativeTagKey,
		NativeTagName:  t.NativeTagName,
		NativeTagColor: t.NativeTagColor,
		NativeTagMixed: t.NativeTagMixed,
		WorkspaceID:    t.WorkspaceID,
		WorkspaceName:  t.WorkspaceName,
		WorkspaceIcon:  t.WorkspaceIcon,
		WorkspaceColor: t.WorkspaceColor,
		ViewMode:       t.ViewMode,
		ShowHidden:     t.ShowHidden,
	}
	s.BackStack = append([]string(nil), t.BackStack...)
	s.ForwardStack = append([]string(nil), t.ForwardStack...)
	return s
}

func (a *App) storeClosedTab(t *Tab) {
	if t == nil {
		return
	}
	a.closedTabs = append(a.closedTabs, a.snapshotClosedTab(t))
	if len(a.closedTabs) > 30 {
		a.closedTabs = a.closedTabs[len(a.closedTabs)-30:]
	}
}

// reopenLastClosedTab reopens the most recently closed browser tab.
func (a *App) reopenLastClosedTab() {
	if len(a.closedTabs) == 0 {
		return
	}
	s := a.closedTabs[len(a.closedTabs)-1]
	a.closedTabs = a.closedTabs[:len(a.closedTabs)-1]
	a.ensureDirTree()
	pane := a.activeDirPane()
	if pane == nil {
		return
	}
	if s.Onboarding {
		a.openOnboardingTabInPane(pane.ID)
		return
	}
	t := a.newWorkspaceTab(provider.LocalHostID, a.homeDir)
	t.SortField = SortName
	t.ViewMode = s.ViewMode
	t.ShowHidden = s.ShowHidden
	t.BackStack = append([]string(nil), s.BackStack...)
	t.ForwardStack = append([]string(nil), s.ForwardStack...)
	pane.Tabs = append(pane.Tabs, t)
	pane.ActiveIdx = len(pane.Tabs) - 1
	pane.scrollReqTabID = t.ID
	a.activeDirPaneID = pane.ID
	switch {
	case s.WorkspaceID != "":
		a.navigateWorkspace(t, s.WorkspaceID, false)
	case s.TrashView:
		a.navigateTrashView(t)
	case s.CategoryID == recentCategoryID:
		a.loadRecentInternal(t, s.RecentTab)
	case s.CategoryID == appResourceCategoryID:
		a.loadAppResourceInternal(t)
	case strings.HasPrefix(s.CategoryID, nativeTagCategoryPrefix):
		t.NativeTagKey = s.NativeTagKey
		t.NativeTagName = s.NativeTagName
		t.NativeTagColor = s.NativeTagColor
		t.NativeTagMixed = s.NativeTagMixed
		t.CategoryID = s.CategoryID
		t.CategoryLbl = s.CategoryLbl
		a.loadCategoryPage(t, true, true)
	default:
		a.loadDirInternal(t, s.HostID, s.Dir, "")
	}
	a.updateWindowTitle()
}

// cycleBrowserTab switches to the next or previous tab in the active pane.
func (a *App) cycleBrowserTab(delta int) {
	pane := a.activeDirPane()
	if pane == nil || len(pane.Tabs) <= 1 {
		return
	}
	next := pane.ActiveIdx + delta
	if next < 0 {
		next = len(pane.Tabs) - 1
	} else if next >= len(pane.Tabs) {
		next = 0
	}
	a.switchDirTab(pane.ID, next)
}

// ensureOnboardingRecentLoaded loads the Recently Added list asynchronously.
func (a *App) ensureOnboardingRecentLoaded() {
	if a == nil || a.eng == nil || a.eng.Recent == nil {
		return
	}
	if !a.onboardingRecentAt.IsZero() && time.Since(a.onboardingRecentAt) < 30*time.Second {
		return
	}
	a.onboardingRecentAt = time.Now()
	a.onboardingRecentGen++
	gen := a.onboardingRecentGen
	load := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		items, err := a.eng.Recent.Collect(ctx, recent.TabAdded, 8)
		if err != nil {
			items = nil
		}
		if a.win != nil {
			a.win.Update(func() {
				if a.onboardingRecentGen != gen {
					return
				}
				a.onboardingRecent = items
			})
		} else {
			a.onboardingRecent = items
		}
	}
	if a.recentLoadAsyncFn != nil {
		a.recentLoadAsyncFn(load)
		return
	}
	if a.win != nil {
		go load()
		return
	}
	load()
}
