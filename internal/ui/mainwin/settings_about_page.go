package mainwin

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/11ucas/sonar/internal/updater"
	"github.com/11ucas/sonar/internal/version"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewSettingsAbout(c *ui.Context) {
	p := a.palette
	upd := a.updateState()
	verShort := formattedVersionShort()

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Card 1: App identity + moved Version row (with click-to-copy)
			ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
				// App Identity Header
				ui.Row(c).FillWidth().Padding(16, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					ui.Image(c, theme.AppLogo).Size(60, 60).Fit(ui.Contain)
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Image(c, theme.BrandLogo(p.Dark)).Size(106, 26).Fit(ui.Contain)
						ui.Text(c, a.t("about.tagline")).FontSize(12).TextColor(p.TextMuted)
					})
				})

				ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)

				// Version row (moved from General, click to copy full version info)
				verRow := ui.Row(c).FillWidth().Padding(13, 16).AlignItems(ui.Center).Gap(10).
					Cursor(ui.CursorPointer)
				a.glassTooltip(c, verRow, a.t("settings.version_copy_tip"))
				if verRow.Hovered() {
					verRow.Background(p.BgHover)
				}
				verRow.Children(func() {
					ui.Text(c, a.t("settings.version")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
					ui.Spacer(c)
					if !a.versionCopiedAt.IsZero() && time.Since(a.versionCopiedAt) < 2*time.Second {
						ui.Box(c).Padding(1, 7).Radius(4).Background(p.BgActive).Children(func() {
							ui.Text(c, a.t("settings.version_copied")).FontSize(10.5).FontWeight(500).TextColor(p.AccentSuccess)
						})
					}
					ui.Text(c, verShort).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextMuted).SingleLine()
				})
				if verRow.Clicked() {
					c.WriteClipboard(version.String())
					a.versionCopiedAt = time.Now()
					a.statusNote = a.t("note.copied_version")
				}
			})

			// Card 2: Software Update status, Update button, and Circular Progress Ring
			ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
				ui.Row(c).FillWidth().Padding(15, 16).AlignItems(ui.Center).Gap(14).Children(func() {
					if version.IsLocalSigned() {
						ui.Box(c).Size(32, 32).Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, theme.IconLock).Size(15, 15).TextColor(p.TextMuted)
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Text(c, a.t("about.local_signing_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("about.local_signing_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
					} else {
						switch upd.Status {
						case updater.StatusAvailable:
							latestTag := formatReleaseTag(upd.Latest)
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
									ui.Text(c, a.tf("about.new_version_title", latestTag)).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
									ui.Box(c).Padding(1, 6).Radius(99).Background(p.TechBlueBg).Children(func() {
										ui.Text(c, a.t("sidebar.new_version")).FontSize(10).FontWeight(600).TextColor(p.TechBlueText).SingleLine()
									})
								})
								ui.Text(c, a.t("about.new_version_desc")).FontSize(11.5).TextColor(p.TextMuted)
							})
							updateBtn := a.glassButton(c, "about-update", a.t("about.update_btn"), glassControlAccent, theme.IconDownload, false)
							if updateBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
								a.eng.Updater.StartUpdate()
							}

						case updater.StatusDownloading:
							latestTag := formatReleaseTag(upd.Latest)
							sub := a.t("about.downloading_unknown")
							if upd.TotalBytes > 0 {
								sub = fmt.Sprintf("%s / %s", formatUpdateBytes(upd.DownloadedBytes), formatUpdateBytes(upd.TotalBytes))
							} else if upd.DownloadedBytes > 0 {
								sub = formatUpdateBytes(upd.DownloadedBytes)
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.tf("about.downloading_title", latestTag)).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, sub).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, upd.Progress, upd.TotalBytes <= 0, false)

						case updater.StatusInstalling:
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.installing_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, a.t("about.installing_desc")).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, 1.0, true, false)

						case updater.StatusRestarting:
							latestTag := formatReleaseTag(upd.Latest)
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.restarting_title")).FontSize(13).FontWeight(600).TextColor(p.AccentSuccess)
								ui.Text(c, a.tf("about.restarting_desc", latestTag)).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 42, 3.2, 1.0, false, true)

						case updater.StatusChecking:
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.update_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, a.t("about.checking")).FontSize(11.5).TextColor(p.TextMuted)
							})
							a.viewCircularProgressRing(c, 26, 2.5, 0, true, false)

						case updater.StatusError:
							errText := upd.Err
							if errText == "" {
								errText = a.t("about.error_title")
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.error_title")).FontSize(13).FontWeight(500).TextColor(p.AccentDanger)
								ui.Text(c, errText).FontSize(11.5).TextColor(p.TextMuted)
							})
							if upd.Latest != nil {
								retryBtn := a.glassButton(c, "about-retry-update", a.t("about.retry_update"), glassControlAccent, nil, true)
								if retryBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
									a.eng.Updater.StartUpdate()
								}
							} else {
								retryBtn := a.glassButton(c, "about-retry-check", a.t("about.retry_check"), glassControlNeutral, nil, true)
								if retryBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
									a.eng.Updater.CheckNow()
								}
							}

						default: // StatusIdle or StatusUpToDate
							if upd.Status == updater.StatusUpToDate && upd.StableOffer != nil {
								stableTag := formatReleaseTag(upd.StableOffer)
								ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
									ui.Text(c, a.tf("about.stable_switch_title", stableTag)).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
									ui.Text(c, a.t("about.stable_switch_desc")).FontSize(11.5).TextColor(p.TextMuted)
								})
								switchBtn := a.glassButton(c, "about-stable-switch", a.t("about.stable_switch_btn"), glassControlAccent, theme.IconDownload, false)
								if switchBtn.Clicked() && a.eng != nil && a.eng.Updater != nil && !upd.IsBusy() {
									a.eng.Updater.SwitchTo(upd.StableOffer)
								}
								break
							}
							desc := a.t("about.update_idle_desc")
							if upd.Status == updater.StatusUpToDate {
								desc = a.t("about.up_to_date")
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
								ui.Text(c, a.t("about.update_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
								ui.Text(c, desc).FontSize(11.5).TextColor(p.TextMuted)
							})
							checkBtn := a.glassButton(c, "about-check", a.t("about.check_btn"), glassControlNeutral, theme.IconRefresh, true)
							if checkBtn.Clicked() && a.eng != nil && a.eng.Updater != nil {
								a.eng.Updater.CheckNow()
							}
						}
					}
				})
			})

			if version.IsAlpha() && !version.IsLocalSigned() {
				a.viewSettingsAlphaCard(c, upd)
			}
		})
	})
}

func (a *App) refreshAboutAlphas() {
	if !version.IsAlpha() || version.IsLocalSigned() {
		return
	}
	if a.eng == nil || a.eng.Updater == nil {
		return
	}
	a.eng.Updater.RefreshAlphas()
}

func (a *App) viewSettingsAlphaCard(c *ui.Context, upd updater.State) {
	p := a.palette
	ui.Column(c).FillWidth().Radius(12).Background(p.SettingsCard).Border(1, p.SettingsCardBorder).Children(func() {
		ui.Row(c).FillWidth().Padding(15, 16).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, a.t("about.alpha_title")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("about.alpha_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			refreshBtn := a.glassButton(c, "about-alpha-refresh", a.t("about.alpha_refresh"), glassControlNeutral, theme.IconRefresh, true)
			if refreshBtn.Clicked() {
				a.refreshAboutAlphas()
			}
		})

		if upd.AlphasErr != "" {
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Column(c).FillWidth().Padding(12, 16).Gap(2).Children(func() {
				ui.Text(c, a.t("about.alpha_error")).FontSize(12).FontWeight(500).TextColor(p.AccentDanger)
				ui.Text(c, upd.AlphasErr).FontSize(11.5).TextColor(p.TextMuted)
			})
		}

		switch {
		case len(upd.Alphas) == 0 && upd.AlphasErr == "" && (!upd.AlphasLoaded || upd.AlphasLoading):
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Row(c).FillWidth().Padding(12, 16).Children(func() {
				ui.Text(c, a.t("about.alpha_loading")).FontSize(11.5).TextColor(p.TextMuted)
			})
		case len(upd.Alphas) == 0 && upd.AlphasLoaded && upd.AlphasErr == "":
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Row(c).FillWidth().Padding(12, 16).Children(func() {
				ui.Text(c, a.t("about.alpha_empty")).FontSize(11.5).TextColor(p.TextMuted)
			})
		}

		busy := upd.IsBusy()
		for _, rel := range upd.Alphas {
			item := rel
			ui.Box(c).FillWidth().Height(1).Background(p.SettingsDivider)
			ui.Row(c).FillWidth().Padding(12, 16).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, formatReleaseTag(&item)).Font("DejaVu Sans Mono").FontSize(12).TextColor(p.TextPrimary).SingleLine()
					if date := formatAlphaDate(item.PublishedAt); date != "" {
						ui.Text(c, date).FontSize(11).TextColor(p.TextMuted).SingleLine()
					}
				})
				if updater.SameReleaseVersion(version.Version, item.Version) {
					ui.Box(c).Padding(1, 7).Radius(4).Background(p.BgActive).Children(func() {
						ui.Text(c, a.t("about.alpha_current")).FontSize(10.5).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
					})
					return
				}
				btn := a.glassButton(c, "about-alpha-switch:"+formatReleaseTag(&item), a.t("about.alpha_switch"), glassControlNeutral, nil, true).Disabled(busy)
				if btn.Clicked() && !busy && a.eng != nil && a.eng.Updater != nil {
					a.eng.Updater.SwitchTo(&item)
				}
			})
		}
	})
}

func formatAlphaDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02")
}

// viewCircularProgressRing renders a GPU-stroked circular progress ring with centered percentage or completion check.
func (a *App) viewCircularProgressRing(c *ui.Context, size, strokeWidth float32, progress float64, indeterminate, done bool) {
	p := a.palette
	clamped := math.Max(0, math.Min(1, progress))
	trackColor := p.BorderDefault
	arcColor := p.TechBlue
	if done {
		arcColor = p.AccentSuccess
	}

	ring := ui.Box(c).Size(size, size).AlignItems(ui.Center).Justify(ui.Center).Draw(func(painter *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		rad := r.W / 2
		if r.H/2 < rad {
			rad = r.H / 2
		}
		rad = rad - strokeWidth/2 - 1
		if rad <= 1 {
			return
		}

		// Background track ring
		track := (&ui.Path{}).Circle(cx, cy, rad)
		painter.StrokePath(track, strokeWidth, trackColor)

		if done || (!indeterminate && clamped >= 0.999) {
			full := (&ui.Path{}).Circle(cx, cy, rad)
			painter.StrokePath(full, strokeWidth, arcColor)
			return
		}

		var startAngle, sweep float64
		if indeterminate {
			painter.AnimationFrame()
			sec := float64(painter.Now().UnixNano()) / float64(time.Second)
			startAngle = -math.Pi/2 + math.Mod(sec*4.2, 2*math.Pi)
			sweep = 0.28 * 2 * math.Pi
		} else {
			if clamped <= 0.001 {
				return
			}
			startAngle = -math.Pi / 2
			sweep = clamped * 2 * math.Pi
		}

		steps := int(math.Ceil(sweep * 20))
		if steps < 12 {
			steps = 12
		}
		arc := (&ui.Path{}).Cap(ui.RoundCap)
		for i := 0; i <= steps; i++ {
			ang := startAngle + sweep*(float64(i)/float64(steps))
			x := cx + rad*float32(math.Cos(ang))
			y := cy + rad*float32(math.Sin(ang))
			if i == 0 {
				arc.MoveTo(x, y)
			} else {
				arc.LineTo(x, y)
			}
		}
		painter.StrokePath(arc, strokeWidth, arcColor)
	})

	ring.Children(func() {
		if done {
			ui.Text(c, "✓").FontSize(13).FontWeight(700).TextColor(p.AccentSuccess)
		} else if !indeterminate && size >= 34 {
			pct := int(math.Round(clamped * 100))
			ui.Text(c, fmt.Sprintf("%d%%", pct)).Font("DejaVu Sans Mono").FontSize(9.5).FontWeight(600).TextColor(p.TextPrimary).SingleLine()
		}
	})
}

func formatReleaseTag(rel *updater.ReleaseInfo) string {
	if rel == nil {
		return ""
	}
	if strings.TrimSpace(rel.Tag) != "" {
		return rel.Tag
	}
	v := strings.TrimSpace(rel.Version)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		return "v" + v
	}
	return v
}

func formatUpdateBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1024.0
		mb = 1024.0 * 1024.0
	)
	switch {
	case float64(n) >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/mb)
	case float64(n) >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}
