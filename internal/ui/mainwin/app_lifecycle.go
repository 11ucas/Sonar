package mainwin

import (
	"path/filepath"
	"runtime"

	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/egoist/mygo"
)

// AttachWindow binds the live MyGo Window and initializes watchers and preview WebViews.
func (a *App) AttachWindow(win *mygo.Window) {
	a.win = win
	if win == nil {
		return
	}
	if a.editorActive {
		a.attachImageEditorWindow(win)
		return
	}
	a.thumbs.SetOnReady(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.thumbs.SetFileIconLoader(mygo.Shell.FileIcon)
	a.thumbs.SetRemoteFileIconLoader(a.loadRemoteFileIcon)
	if a.eng != nil && runtime.GOOS != "darwin" {
		a.eng.SetConnectFileIcon(func(path string, size int) ([]byte, error) {
			return mygo.Shell.FileIcon(path, size)
		})
	}
	if a.appNames != nil {
		a.appNames.SetOnReady(func() {
			if a.win != nil {
				a.win.Update(func() {
					if t := a.curTab(); t != nil && t.CategoryID == "" {
						a.applyFilterAndSort(t)
					}
				})
			}
		})
	}
	if dw, err := index.NewDirWatcher(func(dirs []string) {
		if a.win != nil {
			a.win.Update(func() {
				a.refreshDirsIfVisible(dirs)
				a.scheduleDevModeWatcherRefresh()
			})
		}
	}); err == nil {
		a.dirWatcher = dw
		a.syncActiveDirWatches()
	}
	if a.unsubIndexSync != nil {
		a.unsubIndexSync()
	}
	a.unsubIndexSync = a.eng.AddOnIndexSync(func() {
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.refreshLiveLocalTabs()
			a.refreshNativeTagsFromIndex()
			if a.quickOpen && !a.quickSearching && a.quickScanDir == "" {
				a.runQuickSearch()
			}
		})
	})
	if a.unsubIndexStatus != nil {
		a.unsubIndexStatus()
	}
	a.unsubIndexStatus = a.eng.AddOnIndexStatus(func() {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
	}
	if a.unsubPreviewToolbar != nil {
		a.unsubPreviewToolbar()
	}
	if a.unsubPreviewState != nil {
		a.unsubPreviewState()
	}
	a.unsubPreviewToolbar = a.eng.Preview.AddOnToolbarChanged(func(string) {
		if a.win != nil {
			a.win.Invalidate()
		}
	})
	a.unsubPreviewState = a.eng.Preview.AddOnStateChanged(func(state preview.PreviewState) {
		apply := func() { a.applyPreviewState(state) }
		if a.win != nil {
			a.win.Update(apply)
			return
		}
		apply()
	})
	a.unsubPreviewSaved = a.eng.Preview.AddOnSaved(func(hostID provider.HostID, path string) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.saved", filepath.Base(path))
				a.applyPreviewSaved(hostID, path)
				a.reloadVisibleTabs()
				a.refreshPreviewTabsForSavedFile(hostID, path)
				a.refreshDevTabsAfterSave(hostID, path)
			})
		} else {
			a.applyPreviewSaved(hostID, path)
			a.reloadVisibleTabs()
			a.refreshDevTabsAfterSave(hostID, path)
		}
	})
	a.eng.Preview.SetOnOpenExternal(a.openExternalURL)
	a.eng.Preview.SetOnOpenRelative(func(hostID provider.HostID, absPath string) {
		if a.win == nil {
			return
		}
		if ent, ok := a.statEntryForPreview(hostID, absPath); ok {
			a.win.Update(func() {
				a.openFileInNewPreviewTab(ent)
			})
		}
	})
	a.eng.Preview.SetOnPickExtractDir(func(defaultDir, name string) (string, bool) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             a.tf("preview.extract_pick_title", name),
			DefaultPath:       defaultDir,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return "", false
		}
		return paths[0], true
	})
	a.eng.Preview.SetOnExtracted(func(destDir string, count int) {
		if a.win != nil {
			a.win.Update(func() {
				a.statusNote = a.tf("note.extracted", count, filepath.Base(destDir))
				a.reloadVisibleTabs()
			})
		}
	})
	if a.unsubTheme != nil {
		a.unsubTheme()
	}
	mygo.Theme.SetSource(ThemeSourceForMode(a.themeMode))
	a.applyResolvedTheme()
	a.unsubTheme = mygo.Theme.OnUpdated(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.RefreshSystemTheme()
			})
		}
	})
	if a.unsubUpdater != nil {
		a.unsubUpdater()
		a.unsubUpdater = nil
	}
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.eng != nil && a.eng.Updater != nil {
		a.unsubUpdater = a.eng.Updater.Subscribe(func(updater.State) {
			if a.win != nil {
				a.win.Invalidate()
			}
		})
	}
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.unsubSystemClipboard != nil {
		a.unsubSystemClipboard()
		a.unsubSystemClipboard = nil
	}
	if bridge := a.systemClipboardBridge(); bridge != nil {
		a.unsubSystemClipboard = bridge.Subscribe(func() {
			if win := a.win; win != nil {
				win.Update(func() {
					if a.win == nil {
						return
					}
					a.syncSystemClipboard()
					win.Invalidate()
				})
			}
		})
	}
	a.unsubFocus = win.OnFocus(func() {
		if a.win != nil {
			a.win.Update(func() {
				a.syncSystemClipboard()
				a.refreshVisibleRecentTabsOnFocus()
				a.refreshVisibleAppResourceTabsOnFocus()
				a.refreshVisibleSpaceTabsOnFocus()
				a.retryVisibleDirPermissionTabs()
				a.refreshLocationsAsync()
				a.refreshDevTabsOnFocus()
				a.notifyMenuStateIfChanged()
				win.Invalidate()
			})
		}
	})
	a.updateWindowTitle()
	if cur := a.curTab(); cur != nil && cur.HostID != provider.LocalHostID {
		a.refreshRemoteHostMetadataAsync(cur.HostID)
	}
	if a.deferredInit {
		a.deferredInit = false
		a.startDeferredInit()
		return
	}
	a.syncPreview()
}

// Close releases background UI resources such as the active-directory watcher.
func (a *App) Close() {
	a.stopMacVolumesWatcher()
	a.cancelAllConfirmRequests()
	a.favoritesLoading = false
	a.favoritesSkeleton.reset()
	a.cancelQuickSearch()
	if a.dirSizes != nil {
		a.dirSizes.Close()
		a.dirSizes = nil
	}
	if a.gridCounts != nil {
		a.gridCounts.Close()
		a.gridCounts = nil
	}
	if a.s3Task != nil {
		a.s3Task.cancel()
	}
	if a.unsubIndexSync != nil {
		a.unsubIndexSync()
		a.unsubIndexSync = nil
	}
	if a.unsubIndexStatus != nil {
		a.unsubIndexStatus()
		a.unsubIndexStatus = nil
	}
	if a.unsubHostChange != nil {
		a.unsubHostChange()
		a.unsubHostChange = nil
	}
	if a.unsubConnect != nil {
		a.unsubConnect()
		a.unsubConnect = nil
	}
	if a.unsubTransfers != nil {
		a.unsubTransfers()
		a.unsubTransfers = nil
	}
	if a.unsubFileOps != nil {
		a.unsubFileOps()
		a.unsubFileOps = nil
	}
	if a.unsubSync != nil {
		a.unsubSync()
		a.unsubSync = nil
	}
	if a.unsubSpace != nil {
		a.unsubSpace()
		a.unsubSpace = nil
	}
	a.cancelQuickSearch()
	for _, tab := range a.allTabs() {
		if tab != nil {
			tab.resetDirLoading()
			tab.resetCategoryLoading()
			tab.resetTreeState()
		}
	}
	if a.unsubPreviewSaved != nil {
		a.unsubPreviewSaved()
		a.unsubPreviewSaved = nil
	}
	if a.unsubPreviewState != nil {
		a.unsubPreviewState()
		a.unsubPreviewState = nil
	}
	if a.unsubTheme != nil {
		a.unsubTheme()
		a.unsubTheme = nil
	}
	if a.unsubUpdater != nil {
		a.unsubUpdater()
		a.unsubUpdater = nil
	}
	if a.unsubFocus != nil {
		a.unsubFocus()
		a.unsubFocus = nil
	}
	if a.unsubSystemClipboard != nil {
		a.unsubSystemClipboard()
		a.unsubSystemClipboard = nil
	}
	if a.dirWatcher != nil {
		_ = a.dirWatcher.Close()
		a.dirWatcher = nil
	}
	if a.devChangesTimer != nil {
		a.devChangesTimer.Stop()
		a.devChangesTimer = nil
	}
	if a.thumbs != nil {
		a.thumbs.SetFileIconLoader(nil)
		a.thumbs.SetRemoteFileIconLoader(nil)
		a.thumbs.SetOnReady(nil)
		a.thumbs.Close()
	}
	if a.appNames != nil {
		a.appNames.Close()
	}
	a.destroyAllPreviewWebViews()
	if a.editorActive {
		if a.editorNoticeTimer != nil {
			a.editorNoticeTimer.Stop()
			a.editorNoticeTimer = nil
		}
		if a.editorWV != nil {
			a.editorWV = nil
		}
		if a.eng != nil && a.eng.Preview != nil && a.editorSessionID != "" {
			a.eng.Preview.CloseImageEditor(a.editorSessionID)
			a.editorSessionID = ""
		}
	}
	a.win = nil
}

func (a *App) curTab() *Tab {
	pane := a.activeDirPane()
	if pane == nil {
		return nil
	}
	return pane.activeTab()
}
