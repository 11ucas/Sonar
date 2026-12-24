package mainwin

import (
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewMacTrafficLights(c *ui.Context) {
	// When running inside a real macOS window with native AppKit traffic lights,
	// reserve their exact inset width so no UI element overlaps them.
	if a.win != nil {
		tb := c.TitleBar()
		if tb.Left > 0 {
			ui.Box(c).Width(tb.Left + 4).FillHeight().DragWindow()
			return
		}
		if a.win.IsFullScreen() {
			ui.Box(c).Width(12).FillHeight().DragWindow()
			return
		}
	}

	// Render macOS 3-color traffic lights vertically centered inside the top bar.
	var grpHovered bool
	grp := ui.Row(c).FillHeight().Padding(0, 6, 0, 14).AlignItems(ui.Center).Gap(8)
	grpHovered = grp.Hovered()
	grp.Children(func() {
		lights := []struct {
			fill    ui.Color
			border  ui.Color
			glyph   string
			glyphFg ui.Color
			tip     string
			onClick func()
		}{
			{
				fill:    ui.Hex("#FF5F57"),
				border:  ui.Hex("#E0443E"),
				glyph:   "×",
				glyphFg: ui.Hex("#4D0000"),
				tip:     a.t("window.close"),
				onClick: a.closeWindow,
			},
			{
				fill:    ui.Hex("#FEBC2E"),
				border:  ui.Hex("#DEA123"),
				glyph:   "−",
				glyphFg: ui.Hex("#995700"),
				tip:     a.t("window.minimize"),
				onClick: a.minimizeWindow,
			},
			{
				fill:    ui.Hex("#28C840"),
				border:  ui.Hex("#1AAB29"),
				glyph:   "+",
				glyphFg: ui.Hex("#006500"),
				tip:     a.t("window.maximize"),
				onClick: a.toggleFullScreenWindow,
			},
		}
		for i, l := range lights {
			light := l
			dot := ui.Box(c).Size(12, 12).Radius(99).Background(light.fill).Border(1, light.border).
				AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
			if i == 0 {
				a.trafficLightsBounds = dot.Bounds()
			}
			a.glassTooltip(c, dot, light.tip)
			dot.Children(func() {
				if grpHovered {
					ui.Text(c, light.glyph).FontSize(9).FontWeight(700).TextColor(light.glyphFg)
				}
			})
			if dot.Clicked() {
				light.onClick()
			}
		}
	})
}

func (a *App) viewWinLinuxControls(c *ui.Context) {
	p := a.palette
	ui.Row(c).FillHeight().AlignItems(ui.Center).Gap(2).Children(func() {
		// Subtle vertical divider separating toolbar/badge from window controls
		ui.Box(c).Width(1).Height(16).Margin(0, 6, 0, 2).Background(p.BorderSubtle)

		// Minimize button
		minBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer)
		a.glassTooltip(c, minBtn, a.t("window.minimize"))
		minCol := p.TextSecondary
		if minBtn.Hovered() {
			minBtn.Background(p.BgHover)
			minCol = p.TextPrimary
		}
		minBtn.Children(func() {
			ui.Icon(c, theme.IconWinMinimize).Size(13, 13).TextColor(minCol)
		})
		if minBtn.Clicked() {
			a.minimizeWindow()
		}

		// Maximize / Restore button (supports Windows 11 Snap Layouts via MaximizeButton)
		maxIcon := theme.IconWinMaximize
		maxTip := a.t("window.maximize")
		if a.isWindowMaximized() {
			maxIcon = theme.IconWinRestore
			maxTip = a.t("window.restore")
		}
		maxBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).MaximizeButton()
		a.glassTooltip(c, maxBtn, maxTip)
		maxCol := p.TextSecondary
		if maxBtn.Hovered() {
			maxBtn.Background(p.BgHover)
			maxCol = p.TextPrimary
		}
		maxBtn.Children(func() {
			ui.Icon(c, maxIcon).Size(12, 12).TextColor(maxCol)
		})
		if maxBtn.Clicked() {
			a.toggleMaximizeWindow()
		}

		// Close button
		closeBtn := ui.Box(c).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer)
		a.glassTooltip(c, closeBtn, a.t("window.close"))
		closeCol := p.TextSecondary
		if closeBtn.Hovered() {
			closeBtn.Background(p.AccentDanger)
			closeCol = ui.Hex("#FFFFFF")
		}
		closeBtn.Children(func() {
			ui.Icon(c, theme.IconWinClose).Size(13, 13).TextColor(closeCol)
		})
		if closeBtn.Clicked() {
			a.closeWindow()
		}
	})
}

func (a *App) viewDeviceSelector(c *ui.Context) {
	p := a.palette
	curHost := a.currentHostInfo()

	selectorBtn := ui.Row(c.Key("device-selector-trigger")).FillWidth().Height(32).PaddingX(9).Gap(7).
		AlignItems(ui.Center).Radius(7).
		Cursor(ui.CursorPointer)
	a.glassTooltip(c, selectorBtn, a.t("device.selector_tip"))

	targetBg := p.BgHover
	targetBorder := p.BorderSubtle
	if a.deviceMenuOpen {
		targetBg = p.BgActive
		targetBorder = p.BorderStrong
	} else if selectorBtn.Hovered() {
		targetBg = p.BgActive
		targetBorder = p.BorderDefault
	}
	triggerBg := selectorBtn.AnimateColor("bg", targetBg, hoverColorAnim)
	triggerBorder := selectorBtn.AnimateColor("border", targetBorder, hoverColorAnim)

	selectorBtn.Background(triggerBg).Border(1, triggerBorder).Children(func() {
		ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
		ui.Text(c, a.hostDisplayName(curHost)).FontSize(12.5).FontWeight(600).
			TextColor(p.TextPrimary).SingleLine().TruncateMiddle().Grow(1)
		if curHost.Kind == "daemon" {
			a.viewConnectionPathBadge(c, curHost.Path)
		}
		a.viewAnimatedChevron(c, "device-selector-chevron", a.deviceMenuOpen, 12, p.TextMuted)
	})
	if selectorBtn.Clicked() {
		a.deviceMenuOpen = !a.deviceMenuOpen
	}

	ui.PopoverBase(c, selectorBtn, &a.deviceMenuOpen, func(panel ui.Element) {
		panel.MinWidth(max(selectorBtn.Bounds().W, 220)).MaxWidth(280).
			Margin(4, 0, 0, 0).Padding(5).Radius(8).
			Transition(dropdownTransition)
		a.styleGlassPanel(panel)

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for _, h := range a.eng.Registry.Hosts() {
				host := h
				isActive := host.ID == curHost.ID
				dotColor := p.TextMuted
				if host.Online {
					dotColor = p.AccentSuccess
				}
				row := ui.Row(c.Key("device-row:" + host.ID)).FillWidth().Height(32).PaddingX(6).Gap(4).AlignItems(ui.Center).Radius(6)
				targetRowBg := transparentOf(p.BgHover)
				targetTextCol := p.TextSecondary
				weight := 400
				if isActive {
					targetRowBg = popupSelectedBackground(p)
					targetTextCol = p.TextPrimary
					weight = 500
				} else if row.Hovered() {
					targetRowBg = popupHoverBackground(p)
					targetTextCol = p.TextPrimary
				}
				rowBg := row.AnimateColor("bg", targetRowBg, hoverColorAnim)
				textCol := row.AnimateColor("fg", targetTextCol, hoverColorAnim)
				if rowBg.A > 0 {
					row.Background(rowBg)
				}
				row.Children(func() {
					itemBtn := ui.Row(c).Grow(1).MinWidth(0).FillHeight().Gap(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
						ui.Box(c).Size(6, 6).Radius(99).Background(dotColor)
						ui.Icon(c, theme.IconDevice).Size(14, 14).TextColor(p.IconCyan)
						ui.Text(c, a.hostDisplayName(host)).FontSize(12.5).FontWeight(weight).
							TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
						a.viewDeviceKindBadge(c, host.Kind, host.Badge)
						if host.Kind == "daemon" {
							a.viewConnectionPathBadge(c, host.Path)
						}
						if isActive {
							ui.Text(c, "✓").FontSize(11.5).FontWeight(600).TextColor(p.TextPrimary)
						}
					})
					if itemBtn.Clicked() {
						a.SelectDevice(host.ID, host.HomeDir)
					}

					if host.ID != provider.LocalHostID {
						rmBtn := ui.Box(c).Padding(3).Radius(4).Cursor(ui.CursorPointer).
							Role(ui.RoleButton).Label(a.t("device.remove_host"))
						a.glassTooltip(c, rmBtn, a.t("device.remove_host"))
						rmBtn.Children(func() {
							ui.Icon(c, theme.IconClose).Size(11, 11).TextColor(p.TextMuted)
						})
						if rmBtn.Clicked() {
							a.confirmRemoveRemoteHost(host.ID, a.hostDisplayName(host))
						}
					}
				})
			}

			// Divider
			ui.Box(c).FillWidth().Height(1).Margin(3, 4).Background(p.BorderSubtle)

			// Bottom option: Add Device
			addRow := ui.Row(c.Key("device-add-row")).FillWidth().Height(30).PaddingX(8).Gap(8).
				AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
			targetAddBg := transparentOf(p.BgHover)
			if addRow.Hovered() {
				targetAddBg = popupHoverBackground(p)
			}
			addBg := addRow.AnimateColor("bg", targetAddBg, hoverColorAnim)
			if addBg.A > 0 {
				addRow.Background(addBg)
			}
			addRow.Children(func() {
				ui.Icon(c, theme.IconPlus).Size(14, 14).TextColor(p.TextSecondary)
				ui.Text(c, a.t("device.add_device")).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().Grow(1)
			})
			if addRow.Clicked() {
				a.deviceMenuOpen = false
				a.openAddHostModal()
			}
		})
	})
}

func (a *App) sidebarSectionLabel(c *ui.Context, title string) ui.Element {
	return ui.Box(c).FillWidth().Padding(12, 8, 4, 8).Radius(6).Children(func() {
		ui.Text(c, title).FontSize(11).FontWeight(500).TextColor(a.palette.TextMuted)
	})
}

func (a *App) sidebarRow(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
	return a.sidebarRowWithBadge(c, icon, iconColor, label, "", count, countLoading, active, statusDot)
}

func (a *App) sidebarRowWithBadge(c *ui.Context, icon *ui.SVG, iconColor ui.Color, label, badge string, count int, countLoading bool, active bool, statusDot ui.Color) ui.Element {
	p := a.palette
	row := ui.Row(c).FillWidth().Height(30).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).Cursor(ui.CursorPointer)
	targetBg := transparentOf(p.BgHover)
	targetText := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetText = p.TextPrimary
	} else if row.Hovered() {
		targetBg = p.BgHover
		targetText = p.TextPrimary
	}
	bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
	textCol := row.AnimateColor("fg", targetText, hoverColorAnim)
	if bg.A > 0 {
		row.Background(bg)
	}
	if iconColor == (ui.Color{}) {
		iconColor = textCol
	}
	return row.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(15, 15).TextColor(iconColor)
		}
		if badge != "" {
			ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().Shrink(0)
				ui.Box(c).Padding(1, 7).Radius(99).Background(p.TechBlueBg).MinWidth(0).Shrink(1).Children(func() {
					ui.Text(c, badge).FontSize(11).FontWeight(500).TextColor(p.TechBlueText).SingleLine().TruncateMiddle()
				})
			})
		} else {
			ui.Text(c, label).FontSize(13).TextColor(textCol).SingleLine().TruncateMiddle().Grow(1)
		}
		if countLoading {
			a.viewSidebarCountPillSkeleton(c)
		} else if count > 0 {
			pill := ui.Box(c).Padding(1, 6).Radius(4).Background(p.AccentInfoBg)
			if count >= 1000 {
				a.glassTooltip(c, pill, formatCommas(int64(count)))
			}
			pill.Children(func() {
				ui.Text(c, formatCompactCount(count)).FontSize(11).FontWeight(500).TextColor(p.AccentInfo).SingleLine()
			})
		}
		if statusDot != (ui.Color{}) {
			ui.Box(c).Size(6, 6).Radius(99).Background(statusDot)
		}
	})
}

func (a *App) macTrafficLightInset(c *ui.Context) float32 {
	if a.win != nil {
		tb := c.TitleBar()
		if tb.Left > 0 {
			return tb.Left + 4
		}
		if a.win.IsFullScreen() {
			return 12
		}
	}
	// Simulated macOS traffic lights width: 14 left pad + 3*12 dots + 2*8 gaps + 6 right pad = 72.
	return 72
}

func (a *App) viewCollapsedSidebarControls(c *ui.Context, wsPadLeft float32) {
	const (
		btnW = topbarControlSize
		gap  = float32(6)
	)
	if a.isMacChrome() {
		macInset := a.macTrafficLightInset(c)
		fullW := macInset + gap + btnW + gap
		slotW := fullW - a.sidebarRenderedSpan - wsPadLeft
		if slotW <= 0.5 {
			return
		}
		if slotW > fullW {
			slotW = fullW
		}
		alpha := slotW / fullW
		if alpha > 1 {
			alpha = 1
		}
		slot := ui.Row(c.Key("ws:collapsed-lead")).Width(slotW).FillHeight().
			AlignItems(ui.Center).Justify(ui.End).Shrink(0).Clip()
		if alpha < 1 {
			slot.Opacity(alpha)
		}
		slot.Children(func() {
			ui.Row(c.Key("inner")).Width(fullW).FillHeight().
				Padding(0, gap, 0, 0).AlignItems(ui.Center).Gap(gap).Shrink(0).Children(func() {
				a.viewMacTrafficLights(c)
				toggleBtn := a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show"))
				a.sidebarToggleBounds = toggleBtn.Bounds()
				if toggleBtn.Clicked() {
					a.setSidebarOpen(true)
				}
			})
		})
		return
	}

	rev := 1 - a.sidebarOpenProgress
	if rev <= 0.001 {
		return
	}
	fullW := btnW + gap
	slotW := fullW * rev
	slot := ui.Row(c.Key("ws:collapsed-lead")).Width(slotW).FillHeight().
		AlignItems(ui.Center).Justify(ui.Start).Shrink(0).Clip()
	if rev < 1 {
		slot.Opacity(rev)
	}
	slot.Children(func() {
		ui.Row(c.Key("inner")).Width(fullW).FillHeight().
			Padding(0, gap, 0, 0).AlignItems(ui.Center).Shrink(0).Children(func() {
			if a.iconBtn(c, theme.IconSidebar, a.t("sidebar.toggle_show")).Clicked() {
				a.setSidebarOpen(true)
			}
		})
	})
}
