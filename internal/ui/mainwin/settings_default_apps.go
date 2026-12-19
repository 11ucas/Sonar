package mainwin

import (
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	defaultAppOptSystem  = "__system__"
	defaultAppOptCurrent = "__current__"
	defaultAppOptChoose  = "__choose__"
)

func defaultAppCategoryLabelKey(cat string) string {
	switch cat {
	case config.DefaultAppCategoryImage:
		return "settings.default_app_cat_image"
	case config.DefaultAppCategoryWord:
		return "settings.default_app_cat_word"
	case config.DefaultAppCategoryPPT:
		return "settings.default_app_cat_ppt"
	case config.DefaultAppCategoryExcel:
		return "settings.default_app_cat_excel"
	case config.DefaultAppCategoryCode:
		return "settings.default_app_cat_code"
	case config.DefaultAppCategoryAudio:
		return "settings.default_app_cat_audio"
	case config.DefaultAppCategoryVideo:
		return "settings.default_app_cat_video"
	case config.DefaultAppCategoryWeb:
		return "settings.default_app_cat_web"
	case config.DefaultAppCategoryTerminal:
		return "settings.default_app_cat_terminal"
	default:
		return "settings.default_apps_title"
	}
}

func defaultAppCategoryDescKey(cat string) string {
	switch cat {
	case config.DefaultAppCategoryImage:
		return "settings.default_app_cat_image_desc"
	case config.DefaultAppCategoryWord:
		return "settings.default_app_cat_word_desc"
	case config.DefaultAppCategoryPPT:
		return "settings.default_app_cat_ppt_desc"
	case config.DefaultAppCategoryExcel:
		return "settings.default_app_cat_excel_desc"
	case config.DefaultAppCategoryCode:
		return "settings.default_app_cat_code_desc"
	case config.DefaultAppCategoryAudio:
		return "settings.default_app_cat_audio_desc"
	case config.DefaultAppCategoryVideo:
		return "settings.default_app_cat_video_desc"
	case config.DefaultAppCategoryWeb:
		return "settings.default_app_cat_web_desc"
	case config.DefaultAppCategoryTerminal:
		return "settings.default_app_cat_terminal_desc"
	default:
		return ""
	}
}

func (a *App) viewSettingsDefaultApps(c *ui.Context) {
	p := a.palette

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			a.viewDefaultFolderHandlerSettings(c)

			// Card 1: Git project quick-open editor button
			gitMode := a.GitQuickOpenApp()
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, a.t("settings.git_open_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("settings.git_open_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
					ui.Row(c).Shrink(0).Padding(2).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).Gap(2).Children(func() {
						if a.segBtn(c, "git-quick-open", "vscode", a.t("settings.git_open_vscode"), gitMode == config.GitQuickOpenVSCode).Clicked() {
							a.SetGitQuickOpenApp(config.GitQuickOpenVSCode)
						}
						if a.segBtn(c, "git-quick-open", "zed", a.t("settings.git_open_zed"), gitMode == config.GitQuickOpenZed).Clicked() {
							a.SetGitQuickOpenApp(config.GitQuickOpenZed)
						}
						if a.segBtn(c, "git-quick-open", "off", a.t("settings.git_open_off"), gitMode == config.GitQuickOpenOff).Clicked() {
							a.SetGitQuickOpenApp(config.GitQuickOpenOff)
						}
					})
				})
			})

			// Card 2: Default applications by file category
			ui.Column(c).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
				ui.Column(c).FillWidth().Padding(12, 16).Gap(2).Children(func() {
					ui.Text(c, a.t("settings.default_apps_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Text(c, a.t("settings.default_apps_desc")).FontSize(11.5).TextColor(p.TextMuted)
				})

				cats := config.DefaultAppCategories()
				for idx, cat := range cats {
					cat := cat
					ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
					ui.Row(c.Key("default-app-row:"+cat)).FillWidth().Padding(11, 16).AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, a.t(defaultAppCategoryLabelKey(cat))).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							if descKey := defaultAppCategoryDescKey(cat); descKey != "" {
								ui.Text(c, a.t(descKey)).FontSize(11).TextColor(p.TextMuted).SingleLine()
							}
						})

						a.viewDefaultAppSelect(c, idx, cat)
					})
				}
			})
		})
	})
}

func (a *App) viewDefaultAppSelect(c *ui.Context, idx int, cat string) {
	p := a.palette
	configured := a.DefaultAppForCategory(cat)
	hasCustom := configured.IsConfigured()

	curVal := defaultAppOptSystem
	displayName := a.t("settings.default_app_system")
	if hasCustom {
		curVal = defaultAppOptCurrent
		displayName = configured.DisplayName()
	}

	selVal := curVal
	openFlag := &a.settingsDefaultAppOpen[idx]
	sel := ui.SelectBaseOpen(c.Key("default-app-select:"+cat), &selVal, openFlag)

	targetTriggerBg := p.BgHover
	targetTriggerBorder := p.BorderDefault
	if *openFlag {
		targetTriggerBg = p.BgActive
		targetTriggerBorder = p.BorderStrong
	} else if sel.Trigger.Hovered() {
		targetTriggerBorder = p.BorderStrong
	}
	triggerBg := sel.Trigger.AnimateColor("bg", targetTriggerBg, hoverColorAnim)
	triggerBorder := sel.Trigger.AnimateColor("border", targetTriggerBorder, hoverColorAnim)

	sel.Trigger.Width(182).Height(30).PaddingX(10).Radius(7).
		Background(triggerBg).Border(1, triggerBorder).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
			if hasCustom {
				a.viewAppIcon(c, configured.Path, 14, 32)
			}
			ui.Text(c, displayName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
		})
		a.viewAnimatedChevron(c, "default-app-chevron:"+cat, *openFlag, 12, p.TextMuted)
	})

	sel.Popup(func(panel ui.Element) {
		panel.Width(196).Margin(4, 0, 0, 0).Padding(4).Radius(8).
			Transition(dropdownTransition)
		a.styleGlassPanel(panel)

		type selectOpt struct {
			id       string
			label    string
			selected bool
			appPath  string
			hasIcon  bool
		}
		opts := []selectOpt{
			{id: defaultAppOptSystem, label: a.t("settings.default_app_system"), selected: !hasCustom},
		}
		if hasCustom {
			opts = append(opts, selectOpt{
				id:       defaultAppOptCurrent,
				label:    configured.DisplayName(),
				selected: true,
				appPath:  configured.Path,
				hasIcon:  true,
			})
		}
		opts = append(opts, selectOpt{
			id:    defaultAppOptChoose,
			label: a.t("settings.default_app_choose"),
		})

		for _, opt := range opts {
			item := sel.Item(opt.id).FillWidth().Height(28).PaddingX(9).Radius(6).
				AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Cursor(ui.CursorPointer)
			targetBg := transparentOf(p.BgHover)
			targetFg := p.TextSecondary
			weight := 400
			if opt.selected {
				targetBg = popupSelectedBackground(p)
				targetFg = p.TextPrimary
				weight = 500
			} else if item.Highlighted() || item.Hovered() {
				targetBg = popupHoverBackground(p)
				targetFg = p.TextPrimary
			}
			bg := item.AnimateColor("bg", targetBg, hoverColorAnim)
			fg := item.AnimateColor("fg", targetFg, hoverColorAnim)
			if bg.A > 0 {
				item.Background(bg)
			}
			item.Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(6).Children(func() {
					if opt.hasIcon {
						a.viewAppIcon(c, opt.appPath, 14, 32)
					}
					ui.Text(c, opt.label).FontSize(12.5).FontWeight(weight).TextColor(fg).SingleLine()
				})
				if opt.selected {
					ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
				}
			})
		}
	})

	if sel.Trigger.Changed() || selVal != curVal {
		switch selVal {
		case defaultAppOptSystem:
			a.SetDefaultAppForCategory(cat, config.DefaultAppConfig{})
		case defaultAppOptChoose:
			*openFlag = false
			a.openAppPickerModal(cat)
		}
	}
}

func (a *App) viewAppIcon(c *ui.Context, appPath string, displaySize float32, pixelSize int) {
	p := a.palette
	if appPath != "" && a.thumbs != nil && (a.effectivePlatform() == "darwin" || a.effectivePlatform() == "linux" || a.effectivePlatform() == "windows") {
		if asset := a.thumbs.GetFileIcon(appPath, 0, pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain)
			return
		}
	}
	ui.Icon(c, theme.IconApps).Size(displaySize, displaySize).TextColor(p.TextMuted)
}

func (a *App) openAppPickerModal(cat string) {
	a.appPickerTargetEntry = nil
	a.appPickerAlwaysOpen = false
	a.appPickerCategory = cat
	a.appPickerQuery = ""
	a.appPickerErr = ""
	a.appPickerFocusReq = true
	a.appPickerList.ScrollIntoView(0)
	a.appPickerOpen = true
	a.loadInstalledAppsForPicker()
}

func (a *App) openAppPickerForEntry(ent provider.Entry) {
	entryCopy := ent
	cat := config.DefaultAppCategoryForPath(ent.Name)
	if cat == "" {
		cat = config.DefaultAppCategoryForPath(ent.Path)
	}
	a.appPickerTargetEntry = &entryCopy
	a.appPickerAlwaysOpen = false
	a.appPickerCategory = cat
	a.appPickerQuery = ""
	a.appPickerErr = ""
	a.appPickerFocusReq = true
	a.appPickerList.ScrollIntoView(0)
	a.appPickerOpen = true
	a.loadInstalledAppsForPicker()
}

func (a *App) closeAppPickerModal() {
	a.appPickerOpen = false
	a.appPickerTargetEntry = nil
	a.appPickerAlwaysOpen = false
	a.appPickerQuery = ""
	a.appPickerErr = ""
	a.appPickerFocusReq = false
}

func (a *App) confirmAppPickerSelection(selected config.DefaultAppConfig) {
	if a.appPickerTargetEntry != nil {
		ent := *a.appPickerTargetEntry
		if a.appPickerAlwaysOpen && a.appPickerCategory != "" {
			a.SetDefaultAppForCategory(a.appPickerCategory, selected)
		}
		a.closeAppPickerModal()
		a.openEntryWithSpecificApp(ent, selected)
		return
	}
	a.SetDefaultAppForCategory(a.appPickerCategory, selected)
	a.closeAppPickerModal()
}

func (a *App) loadInstalledAppsForPicker() {
	if a.appPickerLoaded {
		return
	}
	if a.installedAppsFn != nil {
		apps, err := a.installedAppsFn()
		a.appPickerLoading = false
		a.appPickerLoaded = true
		if err != nil {
			a.appPickerErr = err.Error()
			return
		}
		a.appPickerApps = apps
		return
	}
	if a.appPickerLoading || a.win == nil {
		return
	}
	a.appPickerLoading = true
	go func() {
		apps, err := mygo.Shell.InstalledApps()
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.appPickerLoading = false
			if err != nil {
				a.appPickerErr = err.Error()
				return
			}
			a.appPickerLoaded = true
			a.appPickerApps = apps
		})
	}()
}

func (a *App) filteredPickerApps() []mygo.InstalledApp {
	needle := strings.ToLower(strings.TrimSpace(a.appPickerQuery))
	if needle == "" {
		return a.appPickerApps
	}
	out := make([]mygo.InstalledApp, 0, len(a.appPickerApps))
	for _, app := range a.appPickerApps {
		if strings.Contains(strings.ToLower(app.Name), needle) ||
			strings.Contains(strings.ToLower(app.ID), needle) ||
			strings.Contains(strings.ToLower(app.Path), needle) {
			out = append(out, app)
		}
	}
	return out
}

func (a *App) browseCustomAppForCategory() {
	cat := a.appPickerCategory
	if cat == "" && a.appPickerTargetEntry == nil {
		return
	}
	var picked string
	var err error
	if a.pickAppFileFn != nil {
		picked, err = a.pickAppFileFn()
	} else if a.win != nil {
		opts := mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  a.t("settings.app_picker_browse_title"),
		}
		if a.effectivePlatform() == "darwin" {
			opts.DefaultPath = "/Applications"
			opts.Filters = []mygo.FileFilter{{Name: "Applications", Extensions: []string{"app"}}}
		}
		paths, derr := mygo.Dialog.Open(opts)
		err = derr
		if len(paths) > 0 {
			picked = paths[0]
		}
	}
	if err != nil {
		a.appPickerErr = err.Error()
		return
	}
	picked = strings.TrimSpace(picked)
	if picked == "" {
		return
	}
	cfgApp := config.DefaultAppConfig{
		Path: picked,
	}
	cfgApp.Name = cfgApp.DisplayName()
	if cfgApp.Name == "" {
		cfgApp.Name = filepath.Base(picked)
	}
	a.confirmAppPickerSelection(cfgApp)
}

func (a *App) viewAppPickerModal(c *ui.Context) {
	p := a.palette
	cur := a.DefaultAppForCategory(a.appPickerCategory)
	filtered := a.filteredPickerApps()
	showAlwaysCheck := a.appPickerTargetEntry != nil && a.appPickerCategory != ""
	subtitle := a.tf("settings.app_picker_subtitle", a.t(defaultAppCategoryLabelKey(a.appPickerCategory)))
	if a.appPickerTargetEntry != nil {
		subtitle = a.tf("settings.app_picker_subtitle_file", a.appPickerTargetEntry.Name)
	}
	listH := float32(310)
	if showAlwaysCheck {
		listH = 278
	}

	ui.Column(c).Width(440).Height(480).Children(func() {
		// Header
		ui.Row(c).FillWidth().Padding(16, 18, 10, 18).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("settings.app_picker_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
				ui.Text(c, subtitle).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			})
			a.viewModalCloseButton(c, "app-picker-close", false, a.closeAppPickerModal)
		})

		// Search input
		ui.Box(c).FillWidth().Padding(0, 18, 10, 18).Children(func() {
			searchBox := ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).Gap(8).
				Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
			searchBox.Children(func() {
				ui.Icon(c, theme.IconSearch).Size(14, 14).TextColor(p.TextMuted)
				inp := a.styledTextInput(c, &a.appPickerQuery).Placeholder(a.t("settings.app_picker_search"))
				if a.appPickerFocusReq {
					inp.Focus(ui.FocusOptions{PreventScroll: true})
					a.appPickerFocusReq = false
				}
			})
			a.highlightFocusedInputFrame(searchBox)
		})

		// List body
		ui.Box(c).Height(listH).FillWidth().Children(func() {
			switch {
			case a.appPickerLoading && !a.appPickerLoaded:
				ui.Box(c).Fill().Center().Children(func() {
					ui.Text(c, a.t("settings.app_picker_loading")).FontSize(12.5).TextColor(p.TextMuted)
				})
			case a.appPickerErr != "":
				ui.Box(c).Fill().Padding(20).Center().Children(func() {
					ui.Text(c, a.appPickerErr).FontSize(12).TextColor(p.AccentDanger)
				})
			case len(filtered) == 0:
				ui.Box(c).Fill().Center().Children(func() {
					ui.Text(c, a.t("settings.app_picker_empty")).FontSize(12.5).TextColor(p.TextMuted)
				})
			default:
				var pickedApp *mygo.InstalledApp
				ui.List(c, &a.appPickerList, len(filtered), func(i int) {
					app := filtered[i]
					isCurrent := cur.IsConfigured() && ((cur.Path != "" && cur.Path == app.Path) || (cur.ID != "" && cur.ID == app.ID))
					row := ui.Row(c.Key("app-picker-row:" + app.Path)).FillWidth().Height(36).PaddingX(10).Gap(10).
						AlignItems(ui.Center).Radius(7).Cursor(ui.CursorPointer)
					if isCurrent {
						row.Background(p.BgActive)
					} else if row.Hovered() {
						row.Background(p.BgHover)
					}
					row.Children(func() {
						a.viewAppIcon(c, app.Path, 18, 40)
						ui.Text(c, app.Name).FontSize(13).FontWeight(500).TextColor(p.TextPrimary).SingleLine().Grow(1)
						if isCurrent {
							ui.Text(c, "✓").FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
						}
					})
					if row.Clicked() {
						selected := app
						pickedApp = &selected
					}
				}).Fill().PaddingX(10).PaddingY(4)
				if pickedApp != nil {
					a.confirmAppPickerSelection(config.DefaultAppConfig{
						Name: pickedApp.Name,
						ID:   pickedApp.ID,
						Path: pickedApp.Path,
					})
				}
			}
		})

		if showAlwaysCheck {
			ui.Row(c).FillWidth().Height(32).Padding(2, 18, 6, 18).AlignItems(ui.Center).Children(func() {
				a.viewModalCheckbox(c, "app-picker-always", a.t("settings.app_picker_always_open"), "", &a.appPickerAlwaysOpen)
			})
		}

		// Footer
		ui.Row(c).FillWidth().Padding(12, 18).AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Background(p.BgSidebar).BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			browseBtn := ui.Row(c.Key("app-picker-browse")).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
				Radius(6).Background(p.BgCanvas).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
			if browseBtn.Hovered() {
				browseBtn.Background(p.BgHover).Border(1, p.BorderStrong)
			}
			browseBtn.Children(func() {
				ui.Text(c, a.t("settings.app_picker_browse")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
			})
			if browseBtn.Clicked() {
				a.browseCustomAppForCategory()
			}

			cancelBtn := ui.Row(c.Key("app-picker-cancel")).Height(30).PaddingX(12).AlignItems(ui.Center).Justify(ui.Center).
				Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer)
			if cancelBtn.Hovered() {
				cancelBtn.Background(p.BgHover).Border(1, p.BorderStrong)
			}
			cancelBtn.Children(func() {
				ui.Text(c, a.t("settings.app_picker_cancel")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
			})
			if cancelBtn.Clicked() {
				a.closeAppPickerModal()
			}
		})
	})
}
