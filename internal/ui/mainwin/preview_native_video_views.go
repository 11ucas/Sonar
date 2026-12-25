package mainwin

import (
	"fmt"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func nativeVideoWhite(alpha float32) ui.Color {
	return ui.RGBA(255, 255, 255, alpha)
}

func (a *App) viewPreviewNativeVideo(c *ui.Context, _ *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	a.ensureNativeVideoForView(pt)
	vs := pt.nativeVideo
	if vs == nil {
		a.viewNativeVideoLoading(c, pt, false)
		return
	}
	a.pollNativeVideo(pt, vs)
	a.viewNativeVideoPlayer(c, pt, vs, false)
}

func (a *App) viewNativeVideoFullscreen(c *ui.Context, pt *PreviewTab) {
	if pt == nil || pt.nativeVideo == nil {
		return
	}
	vs := pt.nativeVideo
	a.pollNativeVideo(pt, vs)
	ui.Box(c.Key("native-video-fullscreen")).Fill().Background(ui.RGBA(0, 0, 0, 1)).Children(func() {
		a.viewNativeVideoPlayer(c, pt, vs, true)
	})
}

func (a *App) viewNativeVideoPlayer(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, fullscreen bool) {
	keyPrefix := fmt.Sprintf("nv:%d", pt.ID)
	if fullscreen {
		keyPrefix = fmt.Sprintf("nv-fs:%d", pt.ID)
	}
	var focus *ui.Handle
	if fullscreen {
		focus = &vs.fullscreenFocus
	} else {
		focus = &vs.focusRegion
	}
	stage := ui.Box(c.Key(keyPrefix + ":stage")).Fill().Background(ui.RGBA(0, 0, 0, 1)).Clip().
		Focusable().Bind(focus).
		HandleInput(func(ev ui.InputEvent) bool {
			return a.nativeVideoInput(pt, vs, ev, fullscreen)
		})
	if fullscreen && vs.fullscreenFocusPending {
		vs.fullscreenFocusPending = false
		stage.Focus()
	}

	// Track pointer movement over the player to wake auto-hidden controls.
	px, py, over := stage.PointerPosition()
	if over && (px != vs.lastPX || py != vs.lastPY) {
		vs.lastPX, vs.lastPY = px, py
		a.pokeNativeVideoControls(vs, c.Now())
	}
	if b := stage.Bounds(); b.W > 0 {
		vs.stageWidth = b.W
	}
	stageW := vs.stageWidth
	compact := stageW > 0 && stageW < 430

	stage.Children(func() {
		if vs.phase == nvPhaseDownloading {
			a.viewNativeVideoDownloadOverlay(c, pt, vs, keyPrefix)
			return
		}
		if vs.phase == nvPhaseConfirming {
			a.viewNativeVideoLoadingMessage(c, a.t("preview.video_confirm_wait"))
			return
		}
		if vs.phase == nvPhaseError {
			a.viewNativeVideoErrorOverlay(c, pt, vs, keyPrefix)
			return
		}
		if vs.player == nil {
			a.viewNativeVideoLoading(c, pt, fullscreen)
			return
		}
		p := vs.player
		// Mount the player even before its first picture is ready: the system
		// engine pulls and publishes that first frame while Video builds it.
		if raw := p.Raw(); raw != nil {
			ui.Video(c, raw).Fill().Fit(ui.Contain)
		}
		// ui.Video advances the engine for this frame, which is where a new
		// error or the first ready frame becomes visible.
		a.pollNativeVideo(pt, vs)
		if vs.phase == nvPhaseError {
			a.viewNativeVideoErrorOverlay(c, pt, vs, keyPrefix)
			return
		}
		if vs.phase == nvPhaseDownloading {
			a.viewNativeVideoDownloadOverlay(c, pt, vs, keyPrefix)
			return
		}
		if vs.phase == nvPhaseConfirming {
			a.viewNativeVideoLoadingMessage(c, a.t("preview.video_confirm_wait"))
			return
		}
		p = vs.player
		if p == nil {
			a.viewNativeVideoLoading(c, pt, fullscreen)
			return
		}
		if !p.Ready() {
			a.viewNativeVideoLoading(c, pt, fullscreen)
			return
		}

		// Click / double-click backdrop above the video, below the controls.
		backdrop := ui.Box(c.Key(keyPrefix + ":backdrop")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Cursor(ui.CursorPointer)
		dbl := backdrop.DoubleClicked()
		clicked := backdrop.Clicked()
		if dbl || clicked {
			a.focusNativeVideo(vs, fullscreen)
		}
		if dbl {
			a.toggleNativeVideoFullscreen(pt)
		} else if clicked {
			a.toggleNativeVideoPlay(pt, vs)
		}

		if p.Buffering() {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Children(func() {
				ui.Spinner(c).FontSize(30).TextColor(nativeVideoWhite(0.95)).Label(a.t("preview.video_buffering"))
			})
		}

		// Center play / replay affordance when paused or ended.
		if !p.Playing() || p.Ended() {
			centerIcon := theme.IconPlay
			centerTip := a.t("preview.video_play")
			if p.Ended() {
				centerIcon = theme.IconReplay
				centerTip = a.t("preview.video_replay")
			}
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).AlignItems(ui.Center).Justify(ui.Center).PassThrough().Children(func() {
				btn := ui.Box(c.Key(keyPrefix+":center")).Size(60, 60).Radius(30).Background(ui.RGBA(12, 12, 14, 0.62)).
					AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).Label(centerTip).Cursor(ui.CursorPointer)
				if btn.Hovered() {
					btn.Background(ui.RGBA(12, 12, 14, 0.80))
				}
				btn.Children(func() {
					ui.Icon(c, centerIcon).Size(24, 24).TextColor(ui.RGBA(255, 255, 255, 1))
				})
				if btn.Clicked() {
					a.focusNativeVideo(vs, fullscreen)
					a.toggleNativeVideoPlay(pt, vs)
				}
			})
		}

		a.viewNativeVideoControls(c, pt, vs, keyPrefix, compact, fullscreen)
	})
}

func (a *App) viewNativeVideoLoading(c *ui.Context, pt *PreviewTab, fullscreen bool) {
	keyPrefix := fmt.Sprintf("nv:%d", pt.ID)
	if fullscreen {
		keyPrefix = fmt.Sprintf("nv-fs:%d", pt.ID)
	}
	ui.Box(c.Key(keyPrefix + ":loading")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		AlignItems(ui.Center).Justify(ui.Center).PassThrough().Children(func() {
		ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(14).Children(func() {
			a.skeletonBar(c, 10).Size(260, 150)
			ui.Spinner(c).FontSize(22).TextColor(nativeVideoWhite(0.9)).Label(a.t("preview.video_loading"))
			ui.Text(c, a.t("preview.video_loading")).FontSize(12).TextColor(nativeVideoWhite(0.65))
		})
	})
}

func (a *App) viewNativeVideoLoadingMessage(c *ui.Context, msg string) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(0, 0, 0, 1)).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
			ui.Spinner(c).FontSize(24).TextColor(nativeVideoWhite(0.9))
			ui.Text(c, msg).FontSize(12.5).TextColor(nativeVideoWhite(0.75)).TextAlign(ui.Center)
		})
	})
}

func (a *App) viewNativeVideoDownloadOverlay(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, keyPrefix string) {
	job := vs.download
	var done, total int64
	if job != nil {
		done = job.bytes.Load()
		total = job.total.Load()
	}
	if total <= 0 {
		total = vs.entry.Size
	}
	frac := -1.0
	pct := 0
	if total > 0 {
		frac = float64(done) / float64(total)
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		pct = int(frac * 100)
	}
	c.After(150 * time.Millisecond)
	ui.Box(c.Key(keyPrefix + ":download")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, 1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		card := ui.Column(c.Key(keyPrefix+":download-card")).Width(320).MaxWidthPercent(88).Padding(20).
			Radius(12).Background(ui.RGBA(24, 24, 27, 0.96)).Gap(10).AlignItems(ui.Center).
			Border(1, ui.RGBA(255, 255, 255, 0.12)).Children(func() {
			ui.Icon(c, theme.IconDownload).Size(26, 26).TextColor(nativeVideoWhite(0.95))
			ui.Text(c, a.t("preview.video_downloading_title")).FontSize(14).FontWeight(600).TextColor(ui.RGBA(255, 255, 255, 1)).TextAlign(ui.Center)
			if vs.entry.Name != "" {
				ui.Text(c, vs.entry.Name).FontSize(12).TextColor(nativeVideoWhite(0.7)).SingleLine().TruncateMiddle().MaxWidth(260)
			}
			ui.Progress(c, frac).Width(250).TextColor(ui.RGBA(255, 255, 255, 0.92)).Label(a.t("preview.video_progress"))
			detail := fmt.Sprintf("%s / %s", formatSize(done), formatSize(total))
			if total > 0 {
				detail = fmt.Sprintf("%s / %s · %d%%", formatSize(done), formatSize(total), pct)
			}
			ui.Text(c, detail).FontSize(11.5).TextColor(nativeVideoWhite(0.65))
			if a.nativeVideoOverlayButton(c, keyPrefix+":download-cancel", a.t("preview.video_download_cancel"), false).Clicked() {
				a.focusNativeVideo(vs, vs.fullscreen)
				a.cancelNativeVideoDownload(pt, vs)
			}
		})
		_ = card
	})
}

func (a *App) viewNativeVideoErrorOverlay(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, keyPrefix string) {
	title := a.t("preview.video_failed_title")
	desc := a.t("preview.video_failed_desc")
	switch {
	case vs.errFramework:
		title = a.t("preview.video_framework_title")
		if nativeVideoRuntimeHint() {
			desc = a.t("preview.video_framework_missing_linux")
		} else {
			desc = a.t("preview.video_framework_missing")
		}
	case vs.errUnsupported:
		title = a.t("preview.video_unsupported_title")
		desc = a.t("preview.video_unsupported_desc")
	}
	ui.Box(c.Key(keyPrefix + ":error")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, 1)).AlignItems(ui.Center).Justify(ui.Center).Padding(20).Children(func() {
		ui.Column(c.Key(keyPrefix + ":error-card")).MaxWidth(440).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, theme.IconVideo).Size(30, 30).TextColor(nativeVideoWhite(0.75))
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(ui.RGBA(255, 255, 255, 1)).TextAlign(ui.Center)
			ui.Text(c, desc).FontSize(12).TextColor(nativeVideoWhite(0.72)).TextAlign(ui.Center)
			if vs.entry.Name != "" {
				meta := vs.entry.Name
				if vs.entry.Size > 0 {
					meta += " · " + formatSize(vs.entry.Size)
				}
				ui.Text(c, meta).FontSize(11).TextColor(nativeVideoWhite(0.5)).TextAlign(ui.Center).MaxWidth(400)
			}
			if strings := nativeVideoErrorDetail(vs); strings != "" {
				ui.Text(c, strings).FontSize(10.5).TextColor(nativeVideoWhite(0.45)).TextAlign(ui.Center).MaxWidth(400)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				if a.nativeVideoOverlayButton(c, keyPrefix+":retry", a.t("preview.video_retry"), true).Clicked() {
					a.focusNativeVideo(vs, vs.fullscreen)
					a.retryNativeVideo(pt, vs)
				}
				if vs.hostID != provider.LocalHostID && !vs.usingFallback && !vs.errUnsupported {
					if a.nativeVideoOverlayButton(c, keyPrefix+":download", a.t("preview.video_download_play"), false).Clicked() {
						a.focusNativeVideo(vs, vs.fullscreen)
						a.downloadNativeVideoFromError(pt, vs)
					}
				}
				if vs.hostID == provider.LocalHostID && pt.Plan.Entry.Path != "" {
					label := a.previewOpenExternalLabel(pt.Plan.Entry)
					if a.nativeVideoOverlayButton(c, keyPrefix+":external", label, false).Clicked() {
						a.openLocalEntryWithOS(pt.Plan.Entry)
					}
				}
			})
		})
	})
}

func nativeVideoErrorDetail(vs *nativeVideoState) string {
	if vs == nil || vs.errMsg == "" || vs.errFramework {
		return ""
	}
	msg := vs.errMsg
	if len(msg) > 240 {
		msg = msg[:240] + "…"
	}
	return msg
}

func (a *App) nativeVideoOverlayButton(c *ui.Context, key, label string, primary bool) ui.Element {
	b := ui.Box(c.Key(key)).Height(32).Padding(0, 14).Radius(8).
		AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
	bg := ui.RGBA(255, 255, 255, 0.16)
	fg := ui.RGBA(255, 255, 255, 1)
	if primary {
		bg = ui.RGBA(255, 255, 255, 0.95)
		fg = ui.RGBA(17, 17, 19, 1)
	}
	if b.Hovered() {
		if primary {
			bg = ui.RGBA(255, 255, 255, 1)
		} else {
			bg = ui.RGBA(255, 255, 255, 0.24)
		}
	}
	b.Background(bg)
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(fg).SingleLine()
	})
	return b
}

func (a *App) viewNativeVideoControls(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, keyPrefix string, compact, fullscreen bool) {
	p := vs.player
	if p == nil {
		return
	}
	playing := p.Playing() && !p.Ended()
	now := c.Now()
	if playing && vs.controlsUntil.IsZero() {
		a.pokeNativeVideoControls(vs, now)
	}
	show := !playing || vs.scrubbing || vs.volumeDrag || now.Before(vs.controlsUntil)
	if playing && show && vs.controlsUntil.After(now) {
		c.After(vs.controlsUntil.Sub(now))
	}
	if !show {
		return
	}

	controls := ui.Column(c.Key(keyPrefix+":controls")).Absolute().Left(0).Right(0).Bottom(0).
		Padding(26, 12, 8, 12).
		Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.84), 180)
	controls.Children(func() {
		a.viewNativeVideoSeekBar(c, pt, vs, keyPrefix)
		ui.Spacer(c).Height(4)
		row := ui.Row(c.Key(keyPrefix + ":controls-row")).FillWidth().AlignItems(ui.Center).Gap(2)
		row.Children(func() {
			// Play / pause.
			playIcon := theme.IconPlay
			playTip := a.t("preview.video_play")
			if playing {
				playIcon = theme.IconPause
				playTip = a.t("preview.video_pause")
			} else if p.Ended() {
				playIcon = theme.IconReplay
				playTip = a.t("preview.video_replay")
			}
			if a.nativeVideoControlButton(c, keyPrefix+":play", playIcon, playTip).Clicked() {
				a.focusNativeVideo(vs, fullscreen)
				a.toggleNativeVideoPlay(pt, vs)
			}
			if !compact {
				if a.nativeVideoControlButton(c, keyPrefix+":back10", theme.IconStepBack, a.t("preview.video_back10")).Clicked() {
					a.focusNativeVideo(vs, fullscreen)
					a.nativeVideoSkip(pt, vs, -10*time.Second)
				}
				if a.nativeVideoControlButton(c, keyPrefix+":forward10", theme.IconStepForward, a.t("preview.video_forward10")).Clicked() {
					a.focusNativeVideo(vs, fullscreen)
					a.nativeVideoSkip(pt, vs, 10*time.Second)
				}
			}
			dur := p.Duration()
			pos := p.Position()
			if vs.scrubbing && dur > 0 {
				pos = time.Duration(float64(dur) * float64(vs.scrubRatio))
			}
			timeText := "--:-- / --:--"
			if dur > 0 {
				timeText = nativeVideoFormatTime(pos) + " / " + nativeVideoFormatTime(dur)
			}
			ui.Text(c, timeText).FontSize(11.5).TextColor(nativeVideoWhite(0.95)).SingleLine().Shrink(0).Padding(0, 4)

			ui.Spacer(c).Grow(1)

			// Playback speed popover.
			rate := a.nativeVideoRateValue()
			speed := ui.Box(c.Key(keyPrefix+":speed")).Height(30).Padding(0, 8).Radius(7).
				AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).
				Label(a.t("preview.video_speed")).Cursor(ui.CursorPointer)
			if speed.Hovered() {
				speed.Background(ui.RGBA(255, 255, 255, 0.14))
			}
			speed.Children(func() {
				ui.Text(c, nativeVideoRateLabel(rate)).FontSize(11.5).TextColor(nativeVideoWhite(0.95)).SingleLine()
			})
			speed.PopoverMenuButton(func(m *ui.Menu) {
				for _, r := range nativeVideoRates {
					if m.Item(nativeVideoRateLabel(r)).Radio(r == rate).Chosen() {
						a.focusNativeVideo(vs, fullscreen)
						a.setNativeVideoRate(pt, vs, r)
					}
				}
			}, a.previewToolbarMenuButtonOptions())

			// Volume mute + slider.
			muted := a.videoMuted || a.nativeVideoVolumeValue() <= 0
			volIcon := theme.IconVolume
			volTip := a.t("preview.video_mute")
			if muted {
				volIcon = theme.IconVolumeMute
				volTip = a.t("preview.video_unmute")
			}
			if a.nativeVideoControlButton(c, keyPrefix+":mute", volIcon, volTip).Clicked() {
				a.focusNativeVideo(vs, fullscreen)
				a.toggleNativeVideoMute(pt, vs)
			}
			if !compact {
				a.viewNativeVideoVolumeSlider(c, pt, vs, keyPrefix)
			}

			// Fullscreen toggle.
			fsIcon := theme.IconFullscreen
			fsTip := a.t("preview.video_fullscreen")
			if fullscreen {
				fsIcon = theme.IconExitFullscreen
				fsTip = a.t("preview.video_exit_fullscreen")
			}
			if a.nativeVideoControlButton(c, keyPrefix+":fullscreen", fsIcon, fsTip).Clicked() {
				a.focusNativeVideo(vs, fullscreen)
				a.toggleNativeVideoFullscreen(pt)
			}
		})
	})
}

func (a *App) viewNativeVideoSeekBar(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, keyPrefix string) {
	p := vs.player
	if p == nil {
		return
	}
	dur := p.Duration()
	enabled := dur > 0
	seek := ui.Box(c.Key(keyPrefix + ":seek")).FillWidth().Height(22).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if !enabled {
		seek.Cursor(ui.CursorDefault)
	}
	_, _, _ = seek.PointerPosition()
	var ratio float32
	if vs.scrubbing {
		ratio = vs.scrubRatio
	} else if enabled {
		ratio = float32(p.Position()) / float32(dur)
	} else {
		ratio = 0
	}
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	if enabled {
		px, _, _ := seek.PointerPosition()
		w := vs.seekWidth
		if b := seek.Bounds(); b.W > 0 {
			w = b.W
			vs.seekWidth = b.W
		}
		if w > 0 {
			raw := px / w
			if raw < 0 {
				raw = 0
			}
			if raw > 1 {
				raw = 1
			}
			if seek.Pressed() {
				vs.scrubbing = true
				vs.scrubRatio = raw
				ratio = raw
				a.focusNativeVideo(vs, vs.fullscreen)
				a.pokeNativeVideoControls(vs, c.Now())
			} else if vs.scrubbing {
				target := time.Duration(float64(dur) * float64(raw))
				p.Seek(target)
				vs.lastPos = target
				vs.scrubbing = false
				a.pokeNativeVideoControls(vs, c.Now())
				if a.win != nil {
					a.win.Invalidate()
				}
			} else if seek.Clicked() {
				target := time.Duration(float64(dur) * float64(raw))
				p.Seek(target)
				vs.lastPos = target
				a.pokeNativeVideoControls(vs, c.Now())
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		}
	}
	seek.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(9).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.24))
		ui.Box(c).Absolute().Left(0).Top(9).Height(4).Radius(2).WidthPercent(ratio * 100).Background(ui.RGBA(255, 255, 255, 0.96))
		ui.Box(c).Absolute().LeftPercent(ratio*100).Top(5).Size(12, 12).Radius(6).
			Background(ui.RGBA(255, 255, 255, 1)).TranslatePercent(-50, 0)
	})
	seek.Role(ui.RoleSlider).Label(a.t("preview.video_seek"))
	_ = pt
}

func (a *App) viewNativeVideoVolumeSlider(c *ui.Context, pt *PreviewTab, vs *nativeVideoState, keyPrefix string) {
	const sliderW float32 = 64
	vol := ui.Box(c.Key(keyPrefix + ":volume")).Width(sliderW).Height(22).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	vol.Role(ui.RoleSlider).Label(a.t("preview.video_volume")).MaxWidth(72)
	px, _, _ := vol.PointerPosition()
	value := float32(a.nativeVideoShownVolume())
	if vol.Pressed() {
		raw := px / sliderW
		if raw < 0 {
			raw = 0
		}
		if raw > 1 {
			raw = 1
		}
		vs.volumeDrag = true
		a.focusNativeVideo(vs, vs.fullscreen)
		a.setNativeVideoVolume(pt, vs, float64(raw))
		value = raw
	} else if vs.volumeDrag {
		vs.volumeDrag = false
	} else if vol.Clicked() {
		raw := px / sliderW
		if raw < 0 {
			raw = 0
		}
		if raw > 1 {
			raw = 1
		}
		a.focusNativeVideo(vs, vs.fullscreen)
		a.setNativeVideoVolume(pt, vs, float64(raw))
		value = raw
	}
	vol.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(9).Height(4).Radius(2).Background(ui.RGBA(255, 255, 255, 0.24))
		ui.Box(c).Absolute().Left(0).Top(9).Height(4).Radius(2).WidthPercent(value * 100).Background(ui.RGBA(255, 255, 255, 0.95))
		ui.Box(c).Absolute().LeftPercent(value*100).Top(6).Size(10, 10).Radius(5).
			Background(ui.RGBA(255, 255, 255, 1)).TranslatePercent(-50, 0)
	})
}

func (a *App) nativeVideoControlButton(c *ui.Context, key string, icon *ui.SVG, tip string) ui.Element {
	b := ui.Box(c.Key(key)).Size(32, 32).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(tip).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, 0.14))
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(ui.RGBA(255, 255, 255, 0.96))
	})
	return b
}
