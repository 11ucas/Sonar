package mainwin

import (
	"fmt"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	mygoaudio "github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

func nativeAudioFormatLabel(ent provider.Entry) string {
	ext := strings.TrimPrefix(strings.ToLower(ent.Ext), ".")
	if ext == "" {
		if mime := strings.ToLower(ent.MimeType); strings.HasPrefix(mime, "audio/") {
			ext = strings.TrimPrefix(mime, "audio/")
		}
	}
	if ext == "" {
		return "AUDIO"
	}
	return strings.ToUpper(ext)
}

func (a *App) viewPreviewNativeAudio(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	a.ensureNativeAudioForView(pt)
	keyPrefix := fmt.Sprintf("na:%d", pt.ID)
	vs := pt.nativeAudio
	if vs == nil {
		a.viewNativeAudioLoading(c, keyPrefix)
		return
	}
	pal := a.palette
	stage := ui.Box(c.Key(keyPrefix + ":stage")).Fill().Background(pal.BgCanvas).Clip().
		Focusable().Bind(&vs.focusRegion).
		HandleInput(func(ev ui.InputEvent) bool {
			return a.nativeAudioInput(pt, vs, ev)
		})

	if b := stage.Bounds(); b.W > 0 {
		vs.stageWidth = b.W
	}
	stageW := vs.stageWidth
	compact := stageW > 0 && stageW < 340

	stage.Children(func() {
		if vs.phase == naPhaseReady && vs.player != nil {
			if err := vs.player.Err(); err != nil {
				a.handleNativeAudioError(pt, vs, err)
			}
		}
		if vs.phase == naPhaseError {
			a.viewNativeAudioError(c, pt, vs, keyPrefix)
			return
		}
		if vs.phase != naPhaseReady || vs.player == nil {
			a.viewNativeAudioLoading(c, keyPrefix)
			return
		}
		a.viewNativeAudioPlayer(c, pt, vs, keyPrefix, compact)
	})
}

func (a *App) viewNativeAudioLoading(c *ui.Context, keyPrefix string) {
	pal := a.palette
	ui.Box(c.Key(keyPrefix + ":loading")).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(20).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
			a.skeletonBar(c, 12).Width(340).MaxWidthPercent(82).Height(110)
			ui.Spinner(c).FontSize(22).TextColor(pal.AccentInfo).Label(a.t("preview.audio_loading"))
			ui.Text(c, a.t("preview.audio_loading")).FontSize(12).TextColor(pal.TextMuted)
		})
	})
}

func (a *App) viewNativeAudioError(c *ui.Context, pt *PreviewTab, vs *nativeAudioState, keyPrefix string) {
	pal := a.palette
	ui.Box(c.Key(keyPrefix + ":error")).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(20).Children(func() {
		ui.Column(c.Key(keyPrefix + ":error-card")).MaxWidth(440).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(52, 52).Radius(26).Background(pal.BgHover).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconAudio).Size(24, 24).TextColor(pal.TextSecondary)
			})
			ui.Text(c, a.t("preview.audio_failed_title")).FontSize(14.5).FontWeight(600).TextColor(pal.TextPrimary).TextAlign(ui.Center)
			ui.Text(c, a.t("preview.audio_failed_desc")).FontSize(12).TextColor(pal.TextSecondary).TextAlign(ui.Center)
			if vs.entry.Name != "" {
				meta := vs.entry.Name
				if vs.entry.Size > 0 {
					meta += " · " + formatSize(vs.entry.Size)
				}
				ui.Text(c, meta).FontSize(11).TextColor(pal.TextMuted).TextAlign(ui.Center).MaxWidth(380).SingleLine().TruncateMiddle()
			}
			if detail := nativeAudioErrorDetail(vs); detail != "" {
				ui.Text(c, detail).FontSize(10.5).TextColor(pal.TextMuted).TextAlign(ui.Center).MaxWidth(380)
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				if a.nativeAudioOverlayButton(c, pal, keyPrefix+":retry", a.t("preview.audio_retry"), true).Clicked() {
					a.focusNativeAudio(vs)
					a.retryNativeAudio(pt)
				}
				if vs.hostID == provider.LocalHostID && pt.Plan.Entry.Path != "" {
					label := a.previewOpenExternalLabel(pt.Plan.Entry)
					if a.nativeAudioOverlayButton(c, pal, keyPrefix+":external", label, false).Clicked() {
						a.openLocalEntryWithOS(pt.Plan.Entry)
					}
				}
			})
		})
	})
}

func nativeAudioErrorDetail(vs *nativeAudioState) string {
	if vs == nil || vs.errMsg == "" {
		return ""
	}
	msg := vs.errMsg
	if len(msg) > 240 {
		msg = msg[:240] + "…"
	}
	return msg
}

func (a *App) nativeAudioOverlayButton(c *ui.Context, pal theme.Palette, key, label string, primary bool) ui.Element {
	b := ui.Box(c.Key(key)).Height(32).Padding(0, 14).Radius(8).
		AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
	bg := pal.BgHover
	fg := pal.TextPrimary
	if primary {
		bg = pal.AccentInfo
		fg = ui.RGBA(255, 255, 255, 1)
	}
	if b.Hovered() {
		if primary {
			bg = pal.AccentInfo
		} else {
			bg = pal.BgActive
		}
	}
	b.Background(bg)
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(600).TextColor(fg).SingleLine()
	})
	return b
}

func (a *App) viewNativeAudioPlayer(c *ui.Context, pt *PreviewTab, vs *nativeAudioState, keyPrefix string, compact bool) {
	pl := vs.player
	if pl == nil {
		return
	}
	pal := a.palette
	if pl.Playing() && !pl.Ended() {
		c.After(120 * time.Millisecond)
	}

	ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(20).Children(func() {
		card := ui.Column(c.Key(keyPrefix+":card")).Width(520).MaxWidthPercent(92).Padding(16).Radius(14).
			Background(pal.BgElevated).Border(1, pal.BorderSubtle).Cursor(ui.CursorPointer)
		card.Children(func() {
			// Track header: icon, filename, format.
			header := ui.Row(c.Key(keyPrefix + ":header")).FillWidth().AlignItems(ui.Center).Gap(10)
			header.Children(func() {
				iconWrap := ui.Box(c).Size(42, 42).Radius(21).Background(pal.AccentInfoBg).AlignItems(ui.Center).Justify(ui.Center)
				iconWrap.Children(func() {
					ui.Icon(c, theme.IconAudio).Size(20, 20).TextColor(pal.AccentInfo)
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
					title := pt.Title()
					if title == "" {
						title = vs.entry.Name
					}
					ui.Text(c, title).FontSize(13.5).FontWeight(600).TextColor(pal.TextPrimary).SingleLine().TruncateMiddle()
					ui.Text(c, nativeAudioFormatLabel(vs.entry)).FontSize(10.5).TextColor(pal.TextMuted).SingleLine()
				})
			})

			ui.Spacer(c).Height(12)
			a.viewNativeAudioSeekBar(c, pt, vs, keyPrefix)
			ui.Spacer(c).Height(6)
			a.viewNativeAudioControls(c, pt, vs, keyPrefix, compact)

			if mygoaudio.Err() != nil {
				ui.Spacer(c).Height(6)
				ui.Text(c, a.t("preview.audio_no_output")).FontSize(10.5).TextColor(pal.TextMuted).SingleLine().TruncateMiddle()
			}
		})
		// Clicking any non-control surface of the card toggles playback, as the
		// old WebView player did.
		if card.Clicked() {
			a.focusNativeAudio(vs)
			a.toggleNativeAudioPlay(pt, vs)
		}
	})
}

func (a *App) viewNativeAudioControls(c *ui.Context, pt *PreviewTab, vs *nativeAudioState, keyPrefix string, compact bool) {
	pl := vs.player
	pal := a.palette
	playing := pl.Playing() && !pl.Ended()
	row := ui.Row(c.Key(keyPrefix + ":controls")).FillWidth().AlignItems(ui.Center).Gap(2)
	row.Children(func() {
		playIcon := theme.IconPlay
		playTip := a.t("preview.audio_play")
		if playing {
			playIcon = theme.IconPause
			playTip = a.t("preview.audio_pause")
		} else if pl.Ended() {
			playIcon = theme.IconReplay
			playTip = a.t("preview.audio_replay")
		}
		if a.nativeAudioControlButton(c, pal, keyPrefix+":play", playIcon, playTip).Clicked() {
			a.focusNativeAudio(vs)
			a.toggleNativeAudioPlay(pt, vs)
		}
		if !compact {
			if a.nativeAudioControlButton(c, pal, keyPrefix+":back10", theme.IconStepBack, a.t("preview.audio_back10")).Clicked() {
				a.focusNativeAudio(vs)
				a.nativeAudioSkip(vs, -10*time.Second)
			}
			if a.nativeAudioControlButton(c, pal, keyPrefix+":forward10", theme.IconStepForward, a.t("preview.audio_forward10")).Clicked() {
				a.focusNativeAudio(vs)
				a.nativeAudioSkip(vs, 10*time.Second)
			}
		}

		dur := pl.Duration()
		pos := pl.Position()
		if vs.scrubbing && dur > 0 {
			pos = time.Duration(float64(dur) * float64(vs.scrubRatio))
		}
		timeText := "--:-- / --:--"
		if dur > 0 {
			timeText = nativeVideoFormatTime(pos) + " / " + nativeVideoFormatTime(dur)
		}
		ui.Text(c, timeText).FontSize(11.5).TextColor(pal.TextSecondary).SingleLine().Shrink(0).Padding(0, 4)

		ui.Spacer(c).Grow(1)

		rate := a.nativeAudioRateValue()
		speed := ui.Box(c.Key(keyPrefix+":speed")).Height(30).Padding(0, 8).Radius(7).
			AlignItems(ui.Center).Justify(ui.Center).Role(ui.RoleButton).
			Label(a.t("preview.audio_speed")).Cursor(ui.CursorPointer)
		if speed.Hovered() {
			speed.Background(pal.BgHover)
		}
		speed.Children(func() {
			ui.Text(c, nativeVideoRateLabel(rate)).FontSize(11.5).TextColor(pal.TextPrimary).SingleLine()
		})
		speed.PopoverMenuButton(func(m *ui.Menu) {
			for _, r := range nativeAudioRates {
				if m.Item(nativeVideoRateLabel(r)).Radio(r == rate).Chosen() {
					a.focusNativeAudio(vs)
					a.setNativeAudioRate(vs, r)
				}
			}
		}, a.previewToolbarMenuButtonOptions())

		muted := a.audioMuted || a.nativeAudioVolumeValue() <= 0
		volIcon := theme.IconVolume
		volTip := a.t("preview.audio_mute")
		if muted {
			volIcon = theme.IconVolumeMute
			volTip = a.t("preview.audio_unmute")
		}
		if a.nativeAudioControlButton(c, pal, keyPrefix+":mute", volIcon, volTip).Clicked() {
			a.focusNativeAudio(vs)
			a.toggleNativeAudioMute(vs)
		}
		if !compact {
			a.viewNativeAudioVolumeSlider(c, pt, vs, keyPrefix)
		}
	})
}

func (a *App) viewNativeAudioSeekBar(c *ui.Context, pt *PreviewTab, vs *nativeAudioState, keyPrefix string) {
	pl := vs.player
	if pl == nil {
		return
	}
	pal := a.palette
	dur := pl.Duration()
	enabled := dur > 0
	seek := ui.Box(c.Key(keyPrefix + ":seek")).FillWidth().Height(22).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if !enabled {
		seek.Cursor(ui.CursorDefault)
	}
	var ratio float32
	if vs.scrubbing {
		ratio = vs.scrubRatio
	} else if enabled {
		ratio = float32(pl.Position()) / float32(dur)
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
				a.focusNativeAudio(vs)
			} else if vs.scrubbing {
				target := time.Duration(float64(dur) * float64(raw))
				pl.Seek(target)
				vs.scrubbing = false
				if a.win != nil {
					a.win.Invalidate()
				}
			} else if seek.Clicked() {
				target := time.Duration(float64(dur) * float64(raw))
				pl.Seek(target)
				a.focusNativeAudio(vs)
				if a.win != nil {
					a.win.Invalidate()
				}
			}
		}
	}
	buffered := pl.BufferedFraction()
	if buffered < 0 {
		buffered = 0
	}
	if buffered > 1 {
		buffered = 1
	}
	seek.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(9).Height(4).Radius(2).Background(pal.TextMuted.Alpha(0.25))
		if enabled {
			ui.Box(c).Absolute().Left(0).Top(9).Height(4).Radius(2).WidthPercent(buffered * 100).
				Background(pal.TextMuted.Alpha(0.45))
		}
		ui.Box(c).Absolute().Left(0).Top(9).Height(4).Radius(2).WidthPercent(ratio * 100).Background(pal.AccentInfo)
		ui.Box(c).Absolute().LeftPercent(ratio*100).Top(5).Size(12, 12).Radius(6).
			Background(pal.AccentInfo).TranslatePercent(-50, 0)
		if vs.scrubbing && enabled {
			posPct := ratio * 100
			if posPct < 6 {
				posPct = 6
			}
			if posPct > 94 {
				posPct = 94
			}
			bubble := ui.Box(c).Absolute().LeftPercent(posPct).Bottom(20).Padding(3, 8).Radius(6).
				Background(pal.BgCanvas).Border(1, pal.BorderDefault).TranslatePercent(-50, 0)
			bubble.Children(func() {
				ui.Text(c, nativeVideoFormatTime(time.Duration(float64(dur)*float64(ratio)))).FontSize(11.5).TextColor(pal.TextPrimary).SingleLine()
			})
		}
	})
	seek.Role(ui.RoleSlider).Label(a.t("preview.audio_seek"))
	_ = pt
}

func (a *App) viewNativeAudioVolumeSlider(c *ui.Context, pt *PreviewTab, vs *nativeAudioState, keyPrefix string) {
	const sliderW float32 = 64
	pal := a.palette
	vol := ui.Box(c.Key(keyPrefix + ":volume")).Width(sliderW).Height(22).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	vol.Role(ui.RoleSlider).Label(a.t("preview.audio_volume")).MaxWidth(72)
	px, _, _ := vol.PointerPosition()
	value := float32(a.nativeAudioShownVolume())
	if vol.Pressed() {
		raw := px / sliderW
		if raw < 0 {
			raw = 0
		}
		if raw > 1 {
			raw = 1
		}
		vs.volumeDrag = true
		a.focusNativeAudio(vs)
		a.setNativeAudioVolume(vs, float64(raw))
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
		a.focusNativeAudio(vs)
		a.setNativeAudioVolume(vs, float64(raw))
		value = raw
	}
	vol.Children(func() {
		ui.Box(c).Absolute().Left(0).Right(0).Top(9).Height(4).Radius(2).Background(pal.TextMuted.Alpha(0.25))
		ui.Box(c).Absolute().Left(0).Top(9).Height(4).Radius(2).WidthPercent(value * 100).Background(pal.AccentInfo)
		ui.Box(c).Absolute().LeftPercent(value*100).Top(6).Size(10, 10).Radius(5).
			Background(pal.AccentInfo).TranslatePercent(-50, 0)
	})
	_ = pt
}

func (a *App) nativeAudioControlButton(c *ui.Context, pal theme.Palette, key string, icon *ui.SVG, tip string) ui.Element {
	b := ui.Box(c.Key(key)).Size(32, 32).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(tip).Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(pal.BgHover)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(pal.TextPrimary)
	})
	return b
}
