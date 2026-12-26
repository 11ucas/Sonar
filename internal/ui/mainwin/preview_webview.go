package mainwin

import (
	"context"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo"
)

func (pt *PreviewTab) stopMetaTimer() {
	if pt == nil {
		return
	}
	if pt.metaSkeletonTimer != nil {
		pt.metaSkeletonTimer.Stop()
		pt.metaSkeletonTimer = nil
	}
}

func (pt *PreviewTab) stopWVTimers() {
	if pt == nil {
		return
	}
	if pt.wvSkeletonTimer != nil {
		pt.wvSkeletonTimer.Stop()
		pt.wvSkeletonTimer = nil
	}
	if pt.wvFallbackTimer != nil {
		pt.wvFallbackTimer.Stop()
		pt.wvFallbackTimer = nil
	}
}

func (pt *PreviewTab) destroyWebView() {
	if pt == nil {
		return
	}
	pt.nativeCode = nil
	pt.nativeFocus = false
	pt.resetNativeImage()
	pt.destroyNativeVideo()
	pt.destroyNativeAudio()
	pt.resetNativeMarkdown()
	pt.resetNativePDF()
	pt.resetNativeTable()
	pt.resetNativeExcel()
	pt.resetNativeWord()
	if pt.command != nil {
		_ = pt.command.cancelRun()
	}
	pt.stopMetaTimer()
	pt.stopWVTimers()
	if pt.wvOffFinish != nil {
		pt.wvOffFinish()
		pt.wvOffFinish = nil
	}
	if pt.wvOffFail != nil {
		pt.wvOffFail()
		pt.wvOffFail = nil
	}
	pt.wvLoadBound = false
	pt.WVLoading = false
	pt.WVSkeleton = false
	if pt.Plan.Token != "" && pt.onWebViewGone != nil {
		pt.onWebViewGone(pt.Plan.Token)
	}
	if pt.WV == nil {
		return
	}
	if !pt.WV.IsDestroyed() {
		pt.WV.Destroy()
	}
	pt.WV = nil
	pt.LoadedURL = ""
}

// loadPreviewTabEntry resolves preview plan, metadata, inspector info, and fallback/WebView content for pt.
func (a *App) loadPreviewTabEntry(dirTab *Tab, pt *PreviewTab, ent provider.Entry) {
	if pt == nil {
		return
	}
	if dirTab != nil && dirTab.appResourceView() {
		var needDecode bool
		ent, needDecode = a.appResourceResolveFullPreview(dirTab, ent)
		if needDecode {
			defer a.appResourceScheduleFullPreview(dirTab, pt, ent)
		}
	}
	a.closePreviewToolbarSearch(pt)
	if pt.Plan.Token != "" {
		a.eng.Preview.ClearToolbar(pt.Plan.Token)
	}
	pt.ToolbarInputs = nil
	pt.LoadGen++
	gen := pt.LoadGen
	pt.nativeCode = nil
	pt.nativeFocus = false
	pt.resetNativeImage()
	pt.destroyNativeVideo()
	pt.destroyNativeAudio()
	pt.resetNativeMarkdown()
	pt.resetNativePDF()
	pt.resetNativeTable()
	pt.resetNativeExcel()
	pt.resetNativeWord()
	hadPrev := pt.Path != ""
	pt.stopMetaTimer()
	pt.MetaLoading = false
	pt.MetaSkeleton = false
	pt.HostID = ent.HostID
	pt.Path = cleanPathForHost(ent.HostID, ent.Path)
	pt.ReadOnly = false
	pt.DisplayTitle = ""
	pt.DisplayTooltip = ""
	pt.ArchiveSourcePath = ""
	pt.ArchiveInnerPath = ""
	pt.EditMode = false
	pt.ShowInspector = false
	pt.DirSummary = ""
	previousDirAccess := pt.DirAccess
	pt.NativeTextBody = ""
	pt.DirAccess = nil

	if ent.Path == "" {
		pt.Plan = preview.Plan{Kind: preview.KindNative}
		pt.InspectInfo = FileInspectInfo{}
		return
	}

	// Guardrail: never stat-sniff, open, thumbnail, or spawn a WebView for undownloaded iCloud files.
	if ent.IsCloudOnly() {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
			Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
		}
		pt.MetaLoading = false
		pt.MetaSkeleton = false
		return
	}

	if ent.IsDir {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		if a.win == nil {
			pt.InspectInfo = a.buildFileInspectInfo(ent)
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				cnt, trunc, err := a.countPreviewDirEntries(context.Background(), p, ent.HostID, ent.Path)
				if err == nil {
					pt.DirSummary = a.formatDirSummary(cnt, trunc)
				} else {
					pt.DirSummary = a.t("preview.dir_inspect_err")
				}
				a.applyPreviewDirCountResult(dirTab, pt, ent, previousDirAccess, err)
			}
			return
		}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
		}
		pt.MetaLoading = true
		if !hadPrev {
			pt.MetaSkeleton = true
		} else {
			pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if pt.LoadGen != gen || !pt.MetaLoading {
						return
					}
					pt.MetaSkeleton = true
				})
			})
		}
		p, _ := a.eng.Registry.Get(ent.HostID)
		go func() {
			info := a.buildFileInspectInfo(ent)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cnt, trunc, countErr := a.countPreviewDirEntries(ctx, p, ent.HostID, ent.Path)
			cancel()
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen {
					return
				}
				pt.stopMetaTimer()
				pt.MetaLoading = false
				pt.MetaSkeleton = false
				pt.InspectInfo = info
				if countErr == nil {
					pt.DirSummary = a.formatDirSummary(cnt, trunc)
				} else {
					pt.DirSummary = a.t("preview.dir_inspect_err")
				}
				a.applyPreviewDirCountResult(dirTab, pt, ent, previousDirAccess, countErr)
			})
		}()
		return
	}

	// Archives opened in a preview tab render metadata-only natively without mounting
	// the legacy sonar.archive WebView plugin.
	if a.isArchiveEntry(ent) {
		pt.destroyWebView()
		pt.Plan = preview.Plan{Kind: preview.KindNative, Entry: ent}
		if a.win == nil {
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				if full, err := p.Stat(context.Background(), ent.Path); err == nil {
					ent = full
					pt.Plan.Entry = ent
				}
			}
			pt.InspectInfo = a.buildFileInspectInfo(ent)
			return
		}
		pt.InspectInfo = FileInspectInfo{
			Path:      ent.Path,
			ParentDir: dirPathForHost(ent.HostID, ent.Path),
			Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
		}
		pt.MetaLoading = true
		if !hadPrev {
			pt.MetaSkeleton = true
		} else {
			pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if pt.LoadGen != gen || !pt.MetaLoading {
						return
					}
					pt.MetaSkeleton = true
				})
			})
		}
		p, hasProv := a.eng.Registry.Get(ent.HostID)
		needSniff := hasProv && (ent.MimeType == "" || ent.MimeType == "application/octet-stream")
		go func() {
			resolvedEnt := ent
			if needSniff {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				if full, err := p.Stat(ctx, ent.Path); err == nil {
					resolvedEnt = full
				}
				cancel()
			}
			info := a.buildFileInspectInfo(resolvedEnt)
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen {
					return
				}
				pt.stopMetaTimer()
				pt.MetaLoading = false
				pt.MetaSkeleton = false
				pt.InspectInfo = info
				pt.Plan.Entry = resolvedEnt
			})
		}()
		return
	}

	if a.win == nil {
		if p, ok := a.eng.Registry.Get(ent.HostID); ok {
			if full, err := p.Stat(context.Background(), ent.Path); err == nil {
				ent = full
			}
		}
		plan := a.previewPlanForEntry(ent, a.eng.Preview.Resolve(ent))
		pt.Plan = plan
		pt.InspectInfo = a.buildFileInspectInfo(ent)
		a.maybeEnterDevModeDefaultEdit(dirTab, pt)

		if plan.Kind == preview.KindNativeImage {
			a.startNativeImageLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeCode {
			a.startNativeCodeLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeVideo {
			a.startNativeVideoIfAvailable(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeAudio {
			a.startNativeAudioLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeMarkdown {
			a.startNativeMarkdownLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativePDF {
			a.startNativePDFLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeTable {
			a.startNativeTableLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeExcel {
			a.startNativeExcelLoad(pt, ent, gen)
		} else if plan.Kind == preview.KindNativeWord {
			a.startNativeWordLoad(pt, ent, gen)
		} else if strings.HasPrefix(ent.MimeType, "text/") || ent.MimeType == "application/json" {
			if p, ok := a.eng.Registry.Get(ent.HostID); ok {
				if rc, _, err := p.OpenRead(context.Background(), ent.Path, provider.ReadRange{Length: 8192}); err == nil {
					buf := make([]byte, 8192)
					n, _ := rc.Read(buf)
					rc.Close()
					pt.NativeTextBody = string(buf[:n])
				}
			}
		}
		return
	}

	// Live GUI path: resolve fast in-memory preview plan immediately, and load
	// OS permissions / MIME sniffing asynchronously off the UI thread.
	plan := a.previewPlanForEntry(ent, a.eng.Preview.Resolve(ent))
	pt.Plan = plan
	a.maybeEnterDevModeDefaultEdit(dirTab, pt)
	pt.InspectInfo = FileInspectInfo{
		Path:      ent.Path,
		ParentDir: dirPathForHost(ent.HostID, ent.Path),
		Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
	}
	pt.MetaLoading = true
	if !hadPrev {
		pt.MetaSkeleton = true
	} else {
		pt.metaSkeletonTimer = time.AfterFunc(skeletonRevealDelay, func() {
			if a.win == nil {
				return
			}
			a.win.Update(func() {
				if pt.LoadGen != gen || !pt.MetaLoading {
					return
				}
				pt.MetaSkeleton = true
			})
		})
	}
	if plan.Kind == preview.KindNativeImage {
		a.startNativeImageLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeCode {
		a.startNativeCodeLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeVideo {
		a.startNativeVideoIfAvailable(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeAudio {
		a.startNativeAudioLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeMarkdown {
		a.startNativeMarkdownLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativePDF {
		a.startNativePDFLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeTable {
		a.startNativeTableLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeExcel {
		a.startNativeExcelLoad(pt, ent, gen)
	} else if plan.Kind == preview.KindNativeWord {
		a.startNativeWordLoad(pt, ent, gen)
	} else if pt.needsWebView() {
		a.ensureTabWebView(pt)
	}

	p, hasProv := a.eng.Registry.Get(ent.HostID)
	needSniff := hasProv && (ent.MimeType == "" || ent.MimeType == "application/octet-stream")
	initialKind := plan.Kind
	initialPluginID := plan.PluginID
	go func() {
		resolvedEnt := ent
		if needSniff {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if full, err := p.Stat(ctx, ent.Path); err == nil {
				resolvedEnt = full
			}
			cancel()
		}
		info := a.buildFileInspectInfo(resolvedEnt)
		var upgradedPlan *preview.Plan
		if needSniff && resolvedEnt.MimeType != ent.MimeType {
			next := a.previewPlanForEntry(resolvedEnt, a.eng.Preview.Resolve(resolvedEnt))
			if next.Kind != initialKind || next.PluginID != initialPluginID {
				upgradedPlan = &next
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen {
				return
			}
			pt.stopMetaTimer()
			pt.MetaLoading = false
			pt.MetaSkeleton = false
			pt.InspectInfo = info
			if upgradedPlan != nil {
				if pt.Plan.Kind == preview.KindNativeVideo && upgradedPlan.Kind != preview.KindNativeVideo {
					pt.destroyNativeVideo()
				}
				if pt.Plan.Kind == preview.KindNativePDF && upgradedPlan.Kind != preview.KindNativePDF {
					pt.resetNativePDF()
				}
				if pt.Plan.Kind == preview.KindNativeTable && upgradedPlan.Kind != preview.KindNativeTable {
					pt.resetNativeTable()
				}
				if pt.Plan.Kind == preview.KindNativeExcel && upgradedPlan.Kind != preview.KindNativeExcel {
					pt.resetNativeExcel()
				}
				if pt.Plan.Kind == preview.KindNativeWord && upgradedPlan.Kind != preview.KindNativeWord {
					pt.resetNativeWord()
				}
				pt.Plan = *upgradedPlan
				a.maybeEnterDevModeDefaultEdit(dirTab, pt)
				if pt.Plan.Kind == preview.KindNativeImage {
					a.startNativeImageLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeCode {
					a.startNativeCodeLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeVideo {
					a.startNativeVideoIfAvailable(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeAudio {
					a.startNativeAudioLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeMarkdown {
					a.startNativeMarkdownLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativePDF {
					a.startNativePDFLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeTable {
					a.startNativeTableLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeExcel {
					a.startNativeExcelLoad(pt, resolvedEnt, gen)
				} else if pt.Plan.Kind == preview.KindNativeWord {
					a.startNativeWordLoad(pt, resolvedEnt, gen)
				} else if pt.needsWebView() {
					a.ensureTabWebView(pt)
				}
				a.syncTabAdaptivePreviewWidth(dirTab, 0)
			} else if needSniff {
				pt.Plan.Entry = resolvedEnt
			}
		})
	}()
}

func (a *App) ensureVisiblePreviewWebViewsForTab(t *Tab) {
	if t == nil || t.PreviewRoot == nil || a.win == nil {
		return
	}
	if a.isGalleryActive(t) {
		if pt := t.GalleryPreview; pt != nil && !t.galleryPreviewLoading && t.galleryPreviewDue.IsZero() && pt.needsWebView() {
			a.ensureTabWebView(pt)
		}
		return
	}
	if !t.ShowPreview {
		return
	}
	t.PreviewRoot.walkPanes(func(pp *PreviewPane) {
		if act := pp.activeTab(); act != nil && act.needsWebView() {
			a.ensureTabWebView(act)
		}
	})
}

func (a *App) ensureVisiblePreviewWebViews() {
	if a.win == nil {
		return
	}
	for _, t := range a.visibleDirTabs() {
		a.ensureVisiblePreviewWebViewsForTab(t)
	}
}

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

func (a *App) refreshAllPreviewThemes() {
	themeName := a.palette.Name
	if themeName != "light" {
		themeName = "dark"
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.Plan.URL != "" {
				pt.Plan.URL = replaceURLQueryParam(pt.Plan.URL, "theme", themeName)
			}
			if pt.WV != nil && !pt.WV.IsDestroyed() {
				_ = pt.WV.SetBackgroundColor(a.palette.CanvasHex)
				pt.LoadedURL = pt.Plan.URL
				_, _ = pt.WV.Page().Eval(`window.sonarSetTheme && window.sonarSetTheme("` + themeName + `")`)
			}
		})
	}
}

func (a *App) refreshAllPreviewLanguages() {
	lang := a.tr.Lang()
	for _, dirTab := range a.allTabs() {
		if dirTab == nil || dirTab.PreviewRoot == nil {
			continue
		}
		dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
			if pt.Plan.Entry.IsDir && pt.Path != "" {
				a.loadPreviewTabEntry(dirTab, pt, pt.Plan.Entry)
				return
			}
			if pt.Plan.Kind == preview.KindNativeWord {
				a.syncNativeWordToolbar(pt)
			}
			if pt.Plan.URL != "" {
				pt.Plan.URL = replaceURLQueryParam(pt.Plan.URL, "lang", lang)
			}
			if pt.WV != nil && !pt.WV.IsDestroyed() {
				pt.LoadedURL = pt.Plan.URL
				_, _ = pt.WV.Page().Eval(`window.sonarSetLang && window.sonarSetLang("` + lang + `")`)
			}
		})
	}
}
