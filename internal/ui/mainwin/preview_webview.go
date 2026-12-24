package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
)

// s3PreviewSession is the in-memory WebKit store for every S3 preview.
// Local previews keep the default session. The store is released when its
// last page closes, which is the last S3 window's preview web view.
var s3PreviewSession = mygo.NewEphemeralSession()

func previewSessionFor(hostID provider.HostID) *mygo.Session {
	if isS3Host(hostID) {
		return s3PreviewSession
	}
	return nil
}

// ensureTabWebView lazily creates and loads the tab's WebView, enforcing the global LRU limit across all workspace tabs.
func (a *App) ensureTabWebView(pt *PreviewTab) {
	if pt == nil || a.win == nil || !pt.needsWebView() {
		return
	}
	a.wvClock++
	pt.LastUsed = a.wvClock

	freshWV := false
	if pt.WV == nil || pt.WV.IsDestroyed() {
		a.evictWebViewsIfNeeded(pt)
		wv, err := a.win.NewWebView(mygo.WebViewOptions{
			BackgroundColor: a.palette.CanvasHex,
			Page:            mygo.PageOptions{Session: previewSessionFor(pt.HostID)},
		})
		if err != nil {
			return
		}
		pt.WV = wv
		pt.LoadedURL = ""
		pt.wvLoadBound = false
		freshWV = true
	}
	if pt.WV != nil && !pt.wvLoadBound {
		pt.wvLoadBound = true
		finish := func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				pt.stopWVTimers()
				pt.WVLoading = false
				pt.WVSkeleton = false
				a.flushPendingToolbarActions(pt)
			})
		}
		pt.wvOffFinish = pt.WV.Page().OnDidFinishLoad(finish)
		pt.wvOffFail = pt.WV.Page().OnDidFailLoad(func(*mygo.LoadError) { finish() })
	}
	if pt.WV != nil && pt.Plan.URL != "" && pt.LoadedURL != pt.Plan.URL {
		pt.LoadedURL = pt.Plan.URL
		pt.pendingToolbarActions = nil
		pt.wvLoadGen++
		loadGen := pt.wvLoadGen
		pt.stopWVTimers()
		pt.WVLoading = true
		if freshWV {
			pt.WVSkeleton = true
		} else {
			pt.WVSkeleton = false
			pt.wvSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if pt.wvLoadGen != loadGen || !pt.WVLoading {
						return
					}
					pt.WVSkeleton = true
				})
			})
		}
		pt.wvFallbackTimer = time.AfterFunc(webViewLoadFallback, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.wvLoadGen != loadGen || !pt.WVLoading {
					return
				}
				pt.stopWVTimers()
				pt.WVLoading = false
				pt.WVSkeleton = false
			})
		})
		_ = pt.WV.Page().LoadURL(pt.Plan.URL)
	}
}

func (a *App) evictWebViewsIfNeeded(incoming *PreviewTab) {
	visible := make(map[uint64]bool)
	for _, cur := range a.visibleDirTabs() {
		if cur == nil {
			continue
		}
		if a.isGalleryActive(cur) {
			if cur.GalleryPreview != nil {
				visible[cur.GalleryPreview.ID] = true
			}
			continue
		}
		if !cur.ShowPreview || cur.PreviewRoot == nil {
			continue
		}
		cur.PreviewRoot.walkPanes(func(pp *PreviewPane) {
			if act := pp.activeTab(); act != nil {
				visible[act.ID] = true
			}
		})
	}

	var live []*PreviewTab
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if pt := dirTab.GalleryPreview; pt != nil && pt.WV != nil && !pt.WV.IsDestroyed() {
			live = append(live, pt)
		}
		if dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.WV != nil && !pt.WV.IsDestroyed() {
				live = append(live, pt)
			}
		})
	}
	if len(live) < maxLiveWebViews {
		return
	}

	// Evict least-recently-used hidden, non-editing WebViews until below the cap.
	for len(live) >= maxLiveWebViews {
		victimIdx := -1
		for i, t := range live {
			if t == incoming || visible[t.ID] || t.EditMode || t.Dirty {
				continue
			}
			if victimIdx < 0 || t.LastUsed < live[victimIdx].LastUsed {
				victimIdx = i
			}
		}
		if victimIdx < 0 {
			for i, t := range live {
				if t == incoming || visible[t.ID] {
					continue
				}
				if victimIdx < 0 || t.LastUsed < live[victimIdx].LastUsed {
					victimIdx = i
				}
			}
		}
		if victimIdx < 0 {
			break
		}
		live[victimIdx].destroyWebView()
		live = append(live[:victimIdx], live[victimIdx+1:]...)
	}
}

func (a *App) applyPreviewState(state preview.PreviewState) {
	if state.Token == "" {
		return
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt == nil || pt.Plan.Token != state.Token {
				return
			}
			pt.Dirty = state.Dirty
			pt.EditBlockReason = state.EditBlockReason
			if state.Dirty && pt.EditMode && !pt.Pinned {
				// Auto-entered Dev Mode edit tabs stay reusable until the user
				// actually modifies them; then pin them to protect unsaved work.
				pt.Pinned = true
			}
			if state.EditBlockReason != "" && pt.EditMode {
				pt.EditMode = false
				a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, false)
				if pt.WV != nil && !pt.WV.IsDestroyed() {
					_, _ = pt.WV.Page().Eval("window.sonarSetEditMode && window.sonarSetEditMode(false)")
				}
			}
		})
	}
}

func (a *App) applyPreviewSaved(hostID provider.HostID, path string) {
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt == nil || pt.HostID != hostID || pt.Path != path {
				return
			}
			if ent, ok := a.statEntryForPreview(hostID, path); ok {
				pt.Plan.Entry = ent
			}
			pt.Dirty = false
		})
	}
}

func (a *App) dirtyPreviewTabCount(tabs []*PreviewTab) int {
	n := 0
	for _, pt := range tabs {
		if pt != nil && pt.Dirty {
			n++
		}
	}
	return n
}

func (a *App) dirtyPreviewTabsInDirTab(t *Tab) []*PreviewTab {
	if t == nil || t.PreviewRoot == nil {
		return nil
	}
	var out []*PreviewTab
	t.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
		if pt != nil && pt.Dirty {
			out = append(out, pt)
		}
	})
	return out
}

func (a *App) allDirtyPreviewTabs() []*PreviewTab {
	var out []*PreviewTab
	for _, t := range a.allTabs() {
		out = append(out, a.dirtyPreviewTabsInDirTab(t)...)
	}
	return out
}

func (a *App) confirmDiscardDirtyPreviewTabs(tabs []*PreviewTab, onDiscard func()) {
	n := a.dirtyPreviewTabCount(tabs)
	if n == 0 {
		onDiscard()
		return
	}
	msg := a.t("preview.dirty_close_message")
	if n > 1 {
		msg = a.tf("preview.dirty_close_message_many", n)
	}
	a.confirmThen(&confirmRequest{
		title:       a.t("preview.dirty_close_title"),
		message:     msg,
		action:      a.t("preview.discard_changes"),
		cancel:      a.t("dialog.cancel"),
		destructive: true,
	}, func(ok bool) {
		if ok {
			onDiscard()
		}
	})
}

func (a *App) destroyTabPreviewWebViews(t *Tab) {
	if t == nil {
		return
	}
	a.closeMultiColumnImmediate(t)
	a.clearGalleryPreview(t)
	if t.PreviewRoot == nil {
		return
	}
	t.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
		pt.destroyWebView()
	})
}

func (a *App) destroyAllPreviewWebViews() {
	for _, t := range a.allTabs() {
		a.destroyTabPreviewWebViews(t)
	}
}
