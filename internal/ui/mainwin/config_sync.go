package mainwin

import (
	"context"
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/provider"
)

// SyncFromConfig pulls updated shared preferences (theme, language) into this window.
func (a *App) SyncFromConfig() {
	if a.editorActive {
		if a.win != nil {
			a.win.Update(a.syncImageEditorPreferences)
		} else {
			a.syncImageEditorPreferences()
		}
		return
	}
	apply := func() {
		a.refreshShortcutKeymap()
		a.themeMode = config.NormalizeThemeMode(a.eng.Config.Theme)
		a.applyResolvedTheme()

		newTR := i18n.New(a.eng.Config.Language)
		if newTR.Lang() != a.tr.Lang() {
			a.tr = newTR
			a.eng.Preview.SetLang(newTR.Lang())
			a.cancelQuickSearch()
			for _, tab := range a.allTabs() {
				if tab.CategoryID != "" {
					if tab.nativeTagView() {
						tab.CategoryLbl = "#" + tab.NativeTagName
					} else if tab.recentView() {
						tab.CategoryLbl = a.t("sidebar.recent")
					} else if tab.appResourceView() {
						tab.CategoryLbl = a.appResourceLabel()
						a.applyAppResourceFilterAndSections(tab, false)
					}
				} else {
					a.applyFilterAndSort(tab)
				}
			}
			a.refreshAllPreviewLanguages()
		}
		a.applyGitAutoTreeToOpenTabs(a.eng.Config.GitAutoTree)
		a.applyImageAutoGridToOpenTabs(a.eng.Config.ImageAutoGrid)
		a.applyShowHiddenDefaultToOpenTabs(a.eng.Config.ShowHidden)
		a.rebuildFavoritesFromConfig()
		if a.effectivePlatform() == "darwin" {
			if !a.icloudEnabled() {
				a.icloudStatus = icloud.Status{}
				a.icloudSettingsErr = ""
				a.evictOpenICloudTabsAndPreviews()
			} else if !a.icloudStatus.Available {
				a.refreshICloudStatus()
			}
		}
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	if a.win != nil {
		a.win.Update(apply)
		return
	}
	apply()
}

func (a *App) saveConfigAsync() {
	if !a.persistCfg {
		return
	}
	a.eng.Config.Theme = a.ThemeMode()
	a.eng.Config.DeviceSwitchMode = a.DeviceSwitchMode()
	cfgCopy := a.eng.SnapshotConfig()
	go func() {
		_ = config.Save(&cfgCopy)
	}()
}

func (a *App) startDeferredInit() {
	first := a.curTab()
	if first == nil {
		return
	}
	win := a.win
	hostID := first.HostID
	dir := first.Dir
	gen := first.DirGen
	selectFile := first.initialSelectFile
	first.initialSelectFile = ""
	home := a.homeDir
	favSnap := a.snapshotFavoritesConfig()
	icloudEnabled := a.icloudEnabled()

	a.delaySkeleton(&a.favoritesSkeleton, nil)
	a.refreshLocationsAsync()
	a.startMacVolumesWatcher()
	go func() {
		favs := resolveFavorites(home, favSnap)
		win.Update(func() {
			if a.favoritesLoading {
				a.favorites = favs
				a.favoritesLoading = false
				a.favoritesSkeleton.reset()
			}
		})
	}()

	if first.CategoryID != "" {
		a.loadTab(first)
		return
	}

	a.delaySkeleton(&first.dirSkeleton, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	first.dirCancel = cancel
	go func() {
		defer cancel()
		t0 := time.Now()
		var icStatus icloud.Status
		if icloudEnabled {
			icStatus = a.detectICloudStatus()
		}
		var entries []provider.Entry
		var listErr error
		var next string
		if p, ok := a.eng.Registry.Get(hostID); ok {
			entries, next, listErr = listDirectoryPage(ctx, p, dir, "")
		} else {
			listErr = fmt.Errorf("%s", a.t("note.host_unavailable"))
		}
		if a.onStartupTiming != nil {
			a.onStartupTiming("initial_dir_load", time.Since(t0))
		}
		win.Update(func() {
			if a.win != win {
				return
			}
			if icloudEnabled {
				a.applyDetectedICloudStatus(icStatus)
			}
			if first.DirGen != gen {
				return
			}
			first.dirCancel = nil
			first.DirLoading = false
			first.dirSkeleton.reset()
			if listErr != nil {
				first.ErrMsg = listErr.Error()
				first.Entries = nil
				first.Filtered = nil
				first.TreeRows = nil
				a.clearDirTraits(first)
				a.applyAutoViewMode(first)
				return
			}
			first.ErrMsg = ""
			first.Entries = entries
			first.s3Next = next
			a.setDirTraits(first, entries)
			a.applyAutoViewMode(first)
			a.applyFilterAndSort(first)
			if a.isGalleryActive(first) {
				a.restoreGallerySelectionAfterLoad(first, selectFile)
			} else if selectFile != "" && a.selectPathInTab(first, selectFile) {
				a.maybeAutoExpandPreviewForSelection(first)
			}
			a.syncActiveDirWatches()
			if first == a.curTab() {
				a.syncPreview()
				a.continueS3Search(first)
			}
		})
	}()
}

func (a *App) toggleTheme() {
	if a.palette.Dark {
		a.SetThemeMode(config.ThemeLight)
	} else {
		a.SetThemeMode(config.ThemeDark)
	}
}
