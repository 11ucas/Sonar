package mainwin

import (
	"math"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

var (
	connectHeroGlowDark  = ui.Hex("#04140C")
	connectHeroTextDark  = ui.Hex("#D6E4DC")
	connectHeroDotGrey   = ui.Hex("#9AA7A0")
	connectHeroDotGreen  = ui.Hex("#5CF2A5")
	connectHeroDotBright = ui.Hex("#DCE8E1")
	connectHeroButton    = ui.Hex("#5CF2A5")
	connectHeroButtonHi  = ui.Hex("#7DFFC0")
	connectHeroInkDark   = ui.Hex("#06170F")

	connectHeroGlowLight  = ui.Hex("#DDF4E8")
	connectHeroDotGreyL   = ui.Hex("#7B8A83")
	connectHeroDotGreenL  = ui.Hex("#1EAE73")
	connectHeroDotBrightL = ui.Hex("#5B6F66")
	connectHeroButtonL    = ui.Hex("#0E9E68")
	connectHeroButtonHiL  = ui.Hex("#12B377")
	connectHeroInkLight   = ui.Hex("#FFFFFF")
)

type connectButtonKind int

const (
	connectButtonNeutral connectButtonKind = iota
	connectButtonPrimary
	connectButtonDanger
)

type connectBannerInfo struct {
	message  string
	detail   string
	action   string
	danger   bool
	onAction func()
}

func (a *App) viewSettingsConnect(c *ui.Context) {
	a.refreshSettingsConnect()
	status := a.connectStatus
	if !status.Enabled {
		a.viewConnectOnboarding(c)
		return
	}
	tab := a.normalizeConnectTab()
	ui.Column(c).Fill().Children(func() {
		a.viewConnectTabs(c, tab)
		if banner, ok := a.connectBanner(status); ok {
			ui.Box(c).FillWidth().Padding(12, 24, 0, 24).Children(func() {
				a.viewConnectBanner(c, banner)
			})
		}
		ui.Box(c).Grow(1).FillWidth().Children(func() {
			if tab == connectTabPaired {
				a.viewConnectPairedTab(c)
			} else {
				a.viewConnectLinkTab(c, status)
			}
		})
	})
}

func (a *App) viewConnectOnboarding(c *ui.Context) {
	palette := a.palette
	reduceMotion := c.Preferences().ReduceMotion
	sloganColor := palette.TextSecondary
	buttonColor, buttonHover, ink := connectHeroButtonL, connectHeroButtonHiL, connectHeroInkLight
	if palette.Dark {
		sloganColor = connectHeroTextDark
		buttonColor, buttonHover, ink = connectHeroButton, connectHeroButtonHi, connectHeroInkDark
	}
	ui.Column(c).Fill().Clip().Background(palette.BgElevated).
		Draw(func(p *ui.Painter, r ui.Rect) {
			paintConnectHeroBackground(p, r, palette.BgElevated, palette.Dark, reduceMotion)
		}).
		AlignItems(ui.Center).Justify(ui.Center).Padding(24).Gap(12).Children(func() {
		ui.Box(c).Width(270).Height(66).Children(func() {
			ui.Image(c, theme.ConnectLogo(palette.Dark)).Fill().Fit(ui.Contain)
		})
		ui.Text(c, a.t("settings.connect_slogan")).FontSize(12.5).FontWeight(500).
			TextColor(sloganColor).TextAlign(ui.Center)
		ui.Box(c).Height(4)

		enable := ui.Row(c.Key("connect-enable")).Height(38).PaddingX(30).Radius(9).
			AlignItems(ui.Center).Justify(ui.Center).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(a.t("settings.connect_enable"))
		target := buttonColor
		if enable.Hovered() {
			target = buttonHover
		}
		bg := enable.AnimateColor("bg", target, hoverColorAnim)
		enable.Background(bg)
		if enable.Clicked() {
			a.requestEnableConnect()
		}
		enable.Children(func() {
			ui.Text(c, a.t("settings.connect_enable")).FontSize(13).FontWeight(600).
				TextColor(ink).SingleLine()
		})
	})
}

func paintConnectHeroBackground(p *ui.Painter, r ui.Rect, base ui.Color, dark bool, reduceMotion bool) {
	p.Fill(r, base, 0)
	if r.W <= 0 || r.H <= 0 {
		return
	}
	minDim := r.W
	if r.H < minDim {
		minDim = r.H
	}
	glow := connectHeroGlowDark
	if !dark {
		glow = connectHeroGlowLight
	}
	p.FillRadialGradient(r, ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: glow.Alpha(0.92), At: 0},
			{Color: glow.Alpha(0.55), At: 0.42},
			{Color: glow.Alpha(0), At: 0.75},
		},
		Center: ui.Point{X: 0.5, Y: 0.5},
		Radius: minDim * 0.68,
	}, 0)

	const cell = float32(7)
	cols := int(math.Ceil(float64(r.W/cell))) + 1
	rows := int(math.Ceil(float64(r.H/cell))) + 1
	if cols < 2 || rows < 2 {
		return
	}
	phase := 0.85
	if !reduceMotion {
		p.AnimationFrameRate(12)
		phase = float64(p.Now().UnixNano()) / float64(time.Second) * 0.32
	}
	dotGrey, dotGreen, dotBright := connectHeroDotGrey, connectHeroDotGreen, connectHeroDotBright
	strength := float32(1)
	if !dark {
		dotGrey, dotGreen, dotBright = connectHeroDotGreyL, connectHeroDotGreenL, connectHeroDotBrightL
		strength = 0.82
	}
	for col := 0; col < cols; col++ {
		fx := float64(col) / float64(cols-1)
		bandTop := 0.34 + 0.11*math.Sin(fx*6.4+phase) + 0.035*math.Sin(fx*15.0-phase*1.4)
		bandLow := 0.74 + 0.075*math.Sin(fx*5.1-phase*0.8+1.8) + 0.025*math.Sin(fx*13.0+phase)
		for row := 0; row < rows; row++ {
			fy := float64(row) / float64(rows-1)
			fade := connectHeroEdgeFade(fx, fy)
			if fade <= 0 {
				continue
			}
			edge := 0.0
			if d := math.Abs(fy - bandTop); d < 0.19 {
				edge = 1 - d/0.19
			}
			if d := math.Abs(fy - bandLow); d < 0.15 {
				if e := 1 - d/0.15; e > edge {
					edge = e
				}
			}
			if edge <= 0 {
				continue
			}
			h := float64(connectPixelHash(col, row)) / 4294967295.0
			threshold := 0.08 + 0.52*edge*edge
			if h > threshold {
				continue
			}
			size := cell - 3.2
			if h > threshold*0.72 {
				size = cell - 4.4
			}
			alpha := float32(0.16 + 0.58*edge*edge)
			dotColor := dotGrey
			accent := float64(connectPixelHash(col+91, row+17)) / 4294967295.0
			switch {
			case accent > 0.90:
				dotColor = dotGreen
				alpha = float32(0.30 + 0.60*edge)
			case accent > 0.84:
				dotColor = dotBright
				alpha = float32(0.22 + 0.50*edge)
			default:
				alpha *= float32(0.55 + 0.45*h/math.Max(threshold, 0.001))
			}
			alpha *= strength * float32(fade)
			if alpha <= 0.002 {
				continue
			}
			x := r.X + float32(col)*cell + cell/2 - size/2
			y := r.Y + float32(row)*cell + cell/2 - size/2
			p.Fill(ui.Rect{X: x, Y: y, W: size, H: size}, dotColor.Alpha(alpha), 0.9)
		}
	}
}

func connectHeroEdgeFade(fx, fy float64) float64 {
	d := math.Min(math.Min(fx, 1-fx), math.Min(fy, 1-fy)) / 0.18
	if d <= 0 {
		return 0
	}
	if d >= 1 {
		return 1
	}
	return d * d * (3 - 2*d)
}

func connectPixelHash(col, row int) uint32 {
	n := uint32(col+1)*374761393 + uint32(row+1)*668265263 + 0x9e3779b9
	n = (n ^ (n >> 13)) * 1274126177
	return n ^ (n >> 16)
}

func (a *App) viewConnectTabs(c *ui.Context, active string) {
	p := a.palette
	ui.Row(c).FillWidth().Padding(14, 24, 0, 24).Children(func() {
		ui.Row(c).Grow(1).Padding(3).Radius(9).Background(p.BgSidebar).
			Border(1, p.BorderSubtle).Gap(3).Children(func() {
			a.viewConnectTabButton(c, connectTabLink, a.t("settings.connect_tab_link"), active == connectTabLink)
			a.viewConnectTabButton(c, connectTabPaired, a.t("settings.connect_tab_paired"), active == connectTabPaired)
		})
	})
}

func (a *App) viewConnectTabButton(c *ui.Context, id, label string, active bool) {
	p := a.palette
	btn := ui.Row(c.Key("connect-tab:" + id)).Grow(1).Height(30).
		AlignItems(ui.Center).Justify(ui.Center).Radius(7).Clip().
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(label)
	targetBg := transparentOf(p.BgCanvas)
	targetBorder := ui.RGBA(0, 0, 0, 0)
	targetFg := p.TextSecondary
	if active {
		targetBg = p.BgCanvas
		targetBorder = p.BorderSubtle
		targetFg = p.TextPrimary
	} else if btn.Hovered() {
		targetBg = transparentOf(p.BgHover)
		targetFg = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	border := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	btn.Background(bg).Border(1, border)
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	if btn.Clicked() {
		a.connectTab = id
	}
}

func connectAccent(p theme.Palette) ui.Color {
	if p.Dark {
		return connectHeroButton
	}
	return connectHeroButtonL
}

func (a *App) viewConnectEncryptedDiagram(c *ui.Context) {
	p := a.palette
	accent := connectAccent(p)
	ui.Column(c).FillWidth().Padding(10, 12).Radius(10).Background(p.BgCanvas).
		Border(1, p.BorderSubtle).Gap(6).Children(func() {
		ui.Row(c).Key("connect-confirm-diagram").FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			a.connectDiagramNode(c, theme.IconDevice, a.t("settings.connect_diagram_device_a"))
			a.connectDiagramPipe(c)
			a.connectDiagramService(c, accent)
			a.connectDiagramPipe(c)
			a.connectDiagramNode(c, theme.IconDevice, a.t("settings.connect_diagram_device_b"))
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(5).Children(func() {
			ui.Icon(c, theme.IconLock).Size(11, 11).TextColor(accent)
			ui.Text(c, a.t("settings.connect_diagram_encrypted")).FontSize(10.5).
				FontWeight(500).TextColor(accent).SingleLine()
		})
	})
}

func (a *App) connectDiagramNode(c *ui.Context, icon *ui.SVG, label string) {
	p := a.palette
	ui.Column(c).Width(64).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Size(36, 36).Radius(10).Background(p.BgSidebar).
			Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(17, 17).TextColor(p.TextSecondary)
		})
		ui.Text(c, label).FontSize(10).TextColor(p.TextSecondary).SingleLine()
	})
}

func (a *App) connectDiagramService(c *ui.Context, accent ui.Color) {
	p := a.palette
	ui.Column(c).Width(104).AlignItems(ui.Center).Gap(5).Children(func() {
		ui.Box(c).Size(40, 40).Radius(12).Background(accent.Alpha(0.12)).
			Border(1, accent.Alpha(0.35)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, theme.IconConnect).Size(18, 18).TextColor(accent)
		})
		ui.Text(c, a.t("settings.connect_diagram_service")).FontSize(10).FontWeight(500).
			TextColor(p.TextPrimary).SingleLine()
	})
}

func (a *App) connectDiagramPipe(c *ui.Context) {
	accent := connectAccent(a.palette)
	ui.Box(c).Grow(1).Height(36).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 {
			return
		}
		y := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y - 1.25, W: r.W, H: 2.5}, accent.Alpha(0.28), 1.25)
		for x := r.X + 4; x+7 <= r.X+r.W-2; x += 18 {
			p.Fill(ui.Rect{X: x, Y: y - 2.25, W: 7, H: 4.5}, accent.Alpha(0.92), 2)
		}
	})
}

func (a *App) connectBanner(status engine.ConnectStatus) (connectBannerInfo, bool) {
	switch {
	case status.NeedsReset:
		return connectBannerInfo{
			message:  a.t("settings.connect_reset_needed"),
			detail:   a.t("settings.connect_reset_detail"),
			action:   a.t("settings.connect_reset_action"),
			danger:   true,
			onAction: a.requestResetConnect,
		}, true
	case status.State == connectivity.HostError:
		message := a.t("settings.connect_status_error")
		if status.Error == connectivity.ErrHostAlreadyRunning.Error() {
			message = a.t("settings.connect_already_running")
		}
		return connectBannerInfo{
			message:  message,
			action:   a.t("settings.connect_retry"),
			danger:   true,
			onAction: a.retryConnect,
		}, true
	case status.State != connectivity.HostOnline:
		return connectBannerInfo{
			message:  a.t("settings.connect_reconnecting"),
			action:   a.t("settings.connect_retry"),
			onAction: a.retryConnect,
		}, true
	case a.connectErr != "":
		return connectBannerInfo{
			message:  a.connectErr,
			action:   a.t("settings.connect_retry"),
			danger:   true,
			onAction: a.retryConnect,
		}, true
	default:
		return connectBannerInfo{}, false
	}
}

func (a *App) viewConnectBanner(c *ui.Context, banner connectBannerInfo) {
	p := a.palette
	dot := p.AccentWarning
	kind := connectButtonNeutral
	if banner.danger {
		dot = p.AccentDanger
		kind = connectButtonDanger
	}
	ui.Row(c).FillWidth().Padding(9, 12).Radius(10).Background(p.BgCanvas).
		Border(1, p.BorderSubtle).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(7, 7).Radius(99).Background(dot)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, banner.message).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
			if banner.detail != "" {
				ui.Text(c, banner.detail).FontSize(10.5).TextColor(p.TextMuted)
			}
		})
		if banner.action != "" && banner.onAction != nil {
			if a.connectButton(c, "connect-banner-action", banner.action, nil, kind, a.connectBusy) {
				banner.onAction()
			}
		}
	})
}

func (a *App) viewConnectLinkTab(c *ui.Context, status engine.ConnectStatus) {
	p := a.palette
	online := status.State == connectivity.HostOnline
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(12, 24, 18, 24).Gap(12).
			AlignItems(ui.Center).Children(func() {
			if online && status.InviteURL != "" {
				qrBox := ui.Column(c).Key("connect-qr").Size(178, 178).Radius(14).
					Background(ui.RGBA(255, 255, 255, 255)).Padding(12).
					AlignItems(ui.Center).Justify(ui.Center)
				qrBox.Children(func() {
					if a.connectQR != nil {
						ui.Image(c, a.connectQR).Fill().Fit(ui.Contain)
					}
				})

				ui.Row(c).FillWidth().Padding(8, 10).Radius(10).Background(p.BgCanvas).
					Border(1, p.BorderSubtle).AlignItems(ui.Center).Gap(8).Children(func() {
					urlText := ui.Text(c, status.InviteURL).Font("DejaVu Sans Mono").FontSize(10).
						TextColor(p.TextSecondary).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
					a.glassTooltip(c, urlText, status.InviteURL)
					if a.connectButton(c, "connect-copy", a.t("settings.connect_copy_url"), theme.IconCopy, connectButtonNeutral, false) {
						c.WriteClipboard(status.InviteURL)
						a.statusNote = a.t("settings.connect_copied")
					}
				})
				ui.Text(c, a.t("settings.connect_link_hint")).FontSize(10.5).
					TextColor(p.TextMuted).TextAlign(ui.Center)
				ui.Row(c).FillWidth().Padding(7, 10).Radius(9).Background(p.BgCanvas).
					Border(1, p.BorderSubtle).AlignItems(ui.Center).Gap(7).Children(func() {
					dot := p.TextMuted
					label := a.t("settings.connect_lan_unavailable")
					if status.LANAvailable {
						dot = p.AccentSuccess
						label = a.tf("settings.connect_lan_ready", status.LANAddr)
					}
					ui.Box(c).Size(6, 6).Radius(99).Background(dot)
					text := ui.Text(c, label).FontSize(10.5).TextColor(p.TextSecondary).Grow(1).SingleLine()
					if status.LANError != "" {
						a.glassTooltip(c, text, status.LANError)
					}
				})
			} else if online {
				ui.Column(c).Padding(20, 0, 8, 0).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, a.t("settings.connect_generating")).FontSize(11.5).
						TextColor(p.TextMuted).TextAlign(ui.Center)
				})
			} else {
				ui.Column(c).Padding(16, 0, 4, 0).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Box(c).Size(46, 46).Radius(13).Background(p.BgCanvas).
						Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, theme.IconConnect).Size(21, 21).TextColor(p.TextMuted)
					})
					ui.Text(c, a.t("settings.connect_offline_caption")).FontSize(11).
						TextColor(p.TextMuted).TextAlign(ui.Center)
				})
			}

			ui.Row(c).Gap(10).Children(func() {
				if online && status.InviteURL != "" {
					if a.connectButton(c, "connect-regenerate", a.t("settings.connect_new_invite"), theme.IconRefresh, connectButtonNeutral, a.connectBusy) {
						a.createConnectInvite()
					}
				}
				if a.connectButton(c, "connect-close", a.t("settings.connect_close"), nil, connectButtonDanger, a.connectBusy) {
					a.applyConnectSettings(false)
				}
			})
		})
	})
}

func (a *App) viewConnectPairedTab(c *ui.Context) {
	p := a.palette
	if len(a.connectPeers) == 0 {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(24).Gap(8).Children(func() {
			ui.Box(c).Size(48, 48).Radius(14).Background(p.BgCanvas).
				Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconConnect).Size(22, 22).TextColor(p.TextMuted)
			})
			ui.Text(c, a.t("settings.connect_no_peers_title")).FontSize(13).FontWeight(500).
				TextColor(p.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, a.t("settings.connect_no_peers_desc")).FontSize(11).
				TextColor(p.TextMuted).TextAlign(ui.Center)
		})
		return
	}

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(12, 24, 18, 24).Gap(8).Children(func() {
			for _, record := range a.connectPeers {
				peer := record
				row := ui.Row(c.Key("connect-peer:"+peer.Fingerprint)).FillWidth().
					Padding(10, 12).Radius(10).Border(1, p.BorderSubtle).
					AlignItems(ui.Center).Gap(12).Clip()
				hovered := row.Hovered()
				targetBg := p.BgCanvas
				targetBorder := p.BorderSubtle
				if hovered {
					targetBg = p.BgHover
					targetBorder = p.BorderDefault
				}
				bg := row.AnimateColor("bg", targetBg, hoverColorAnim)
				borderColor := row.AnimateColor("border", targetBorder, hoverColorAnim)
				row.Background(bg).Border(1, borderColor)
				row.Children(func() {
					icon, platformKey := connectPlatformPresentation(peer.Platform)
					ui.Box(c).Size(34, 34).Radius(9).Background(p.BgSidebar).
						Border(1, p.BorderSubtle).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, icon).Size(16, 16).TextColor(p.IconCyan)
					})
					name := strings.TrimSpace(peer.Name)
					if name == "" {
						name = a.t("settings.connect_device_fallback")
					}
					var meta []string
					meta = append(meta, a.t(platformKey))
					if peer.PairedAt > 0 {
						meta = append(meta, a.tf("settings.connect_paired_at",
							time.Unix(peer.PairedAt, 0).Format("2006-01-02 15:04")))
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, name).FontSize(12.5).FontWeight(500).
								TextColor(p.TextPrimary).SingleLine()
							a.viewConnectPeerPathBadge(c, peer.Fingerprint)
						})
						ui.Text(c, strings.Join(meta, " · ")).FontSize(10.5).
							TextColor(p.TextMuted).SingleLine()
						if fp := shortFingerprint(peer.Fingerprint); fp != "" {
							ui.Text(c, fp).Font("DejaVu Sans Mono").FontSize(9.5).
								TextColor(p.TextMuted).SingleLine()
						}
					})
					ui.Box(c).Width(96).AlignItems(ui.End).Justify(ui.Center).Children(func() {
						if hovered && a.connectButton(c, "connect-disconnect:"+peer.Fingerprint,
							a.t("settings.connect_disconnect"), nil, connectButtonDanger, a.connectBusy) {
							a.revokeConnectPeer(peer.Fingerprint, name)
						}
					})
				})
			}
		})
	})
}

func connectPlatformPresentation(platform string) (*ui.SVG, string) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "darwin", "macos", "mac":
		return theme.IconPlatformMac, "settings.connect_platform_macos"
	case "windows", "win32":
		return theme.IconPlatformWindows, "settings.connect_platform_windows"
	case "linux":
		return theme.IconPlatformLinux, "settings.connect_platform_linux"
	case "android":
		return theme.IconPlatformAndroid, "settings.connect_platform_android"
	default:
		return theme.IconDevice, "settings.connect_platform_device"
	}
}

func (a *App) connectButton(c *ui.Context, key, label string, icon *ui.SVG, kind connectButtonKind, disabled bool) bool {
	p := a.palette
	bg, fg, border := p.BgCanvas, p.TextSecondary, p.BorderDefault
	hoverBg, hoverFg, hoverBorder := p.BgHover, p.TextPrimary, p.BorderStrong
	switch kind {
	case connectButtonPrimary:
		bg, fg, border = p.TextPrimary, p.BgCanvas, p.TextPrimary
		hoverBg, hoverFg, hoverBorder = p.TextPrimary, p.BgCanvas, p.TextPrimary
	case connectButtonDanger:
		fg, border = p.AccentDanger, p.AccentDanger.Alpha(0.35)
		hoverBg, hoverFg, hoverBorder = p.AccentDanger.Alpha(0.10), p.AccentDanger, p.AccentDanger.Alpha(0.55)
	}
	if disabled {
		bg, fg, border = p.BgActive, p.TextMuted, p.BorderSubtle
		hoverBg, hoverFg, hoverBorder = bg, fg, border
	}
	btn := ui.Row(c.Key(key)).Height(30).PaddingX(12).Radius(8).
		AlignItems(ui.Center).Justify(ui.Center).Gap(6).
		Role(ui.RoleButton).Label(label)
	if !disabled {
		btn.Cursor(ui.CursorPointer)
	}
	h := btn.Hovered()
	targetBg, targetFg, targetBorder := bg, fg, border
	if h && !disabled {
		targetBg, targetFg, targetBorder = hoverBg, hoverFg, hoverBorder
	}
	bgCol := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	borderCol := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fgCol := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	btn.Background(bgCol).Border(1, borderCol)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(fgCol)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fgCol).SingleLine()
	})
	return !disabled && btn.Clicked()
}
