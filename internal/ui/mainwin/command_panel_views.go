package mainwin

import (
	"fmt"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewQuickCommandBody(c *ui.Context, pendingAction *func()) {
	p := a.palette
	prefs := c.Preferences()
	host, dir, ok, reason := a.quickCommandScope()
	if !ok {
		ui.Box(c.Key("quick:command-unavailable")).FillWidth().Padding(22, 16).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Icon(c, theme.IconTerminal).Size(16, 16).TextColor(p.TextMuted)
					ui.Text(c, a.t("quick.pill_command")).FontSize(12.5).FontWeight(600).TextColor(p.TextSecondary)
				})
				ui.Box(c).FillWidth().Padding(10, 12).Radius(10).
					Background(p.AccentWarning.Alpha(0.10)).Border(1, p.AccentWarning.Alpha(0.30)).Children(func() {
					ui.Text(c, reason).FontSize(12.5).TextColor(p.TextSecondary)
				})
			})
		})
		return
	}

	candidates := a.quickCommandCandidates()
	if len(candidates) == 0 {
		ui.Box(c.Key("quick:command-empty")).FillWidth().Padding(26, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("quick.command_empty")).FontSize(13).TextColor(p.TextMuted)
		})
		return
	}
	a.quickCommandSel = clampInt(a.quickCommandSel, 0, len(candidates)-1)

	ui.Scroll(c.Key("quick:command-scroll")).
		TrackScroll(&a.quickBodyScroll).
		FillWidth().
		MaxHeight(quickModalBodyMaxHeight).
		Children(func() {
			ui.Column(c.Key("quick:command-list")).FillWidth().Padding(4, 10, 10, 10).Gap(2).Children(func() {
				for i, cand := range candidates {
					idx := i
					qc := cand
					sel := idx == a.quickCommandSel
					row := ui.Row(c.Key(fmt.Sprintf("quick:command:%d:%s", idx, qc.Label))).
						FillWidth().Height(46).PaddingX(10).Gap(10).
						AlignItems(ui.Center).Radius(10).
						Cursor(ui.CursorPointer).KeepFocus()
					hovered := row.Hovered()
					if prefs.ReduceTransparency {
						if sel {
							row.Background(p.BgActive).Border(1, p.BorderStrong)
						} else if hovered {
							row.Background(p.BgHover).Border(1, ui.Transparent)
						} else {
							row.Border(1, ui.Transparent)
						}
					} else {
						switch {
						case sel:
							border := ui.RGBA(15, 23, 42, 0.14)
							if p.Dark {
								border = ui.RGBA(255, 255, 255, 0.18)
							}
							dark := p.Dark
							row.Background(popupSelectedBackground(p)).
								Border(1, border).
								Draw(func(painter *ui.Painter, r ui.Rect) {
									paintGlassSpecularRim(painter, r, 10, dark, 0.55)
								})
						case hovered:
							row.Background(popupHoverBackground(p)).Border(1, ui.Transparent)
						default:
							row.Border(1, ui.Transparent)
						}
					}
					row.Children(func() {
						iconBox := ui.Box(c).Size(28, 28).Radius(8).AlignItems(ui.Center).Justify(ui.Center)
						if prefs.ReduceTransparency {
							iconBox.Background(p.BgKbd)
						} else if p.Dark {
							iconBox.Background(ui.RGBA(255, 255, 255, 0.08))
						} else {
							iconBox.Background(ui.RGBA(15, 23, 42, 0.06))
						}
						iconBox.Children(func() {
							ui.Icon(c, theme.IconTerminal).Size(14, 14).TextColor(p.TextSecondary)
						})
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							titleColor := p.TextPrimary
							if !sel && !hovered {
								titleColor = p.TextSecondary
							}
							if qc.IsAction {
								ui.Text(c, qc.Label).FontSize(13).FontWeight(500).TextColor(titleColor).SingleLine().TruncateMiddle()
							} else {
								ui.Text(c, "$ "+qc.Command).Font("DejaVu Sans Mono").FontSize(12.5).FontWeight(500).TextColor(titleColor).SingleLine().TruncateMiddle()
							}
							sub := qc.Command
							if qc.IsAction {
								sub = "$ " + qc.Command
								if len(qc.Aliases) > 0 {
									sub = a.tf("quick.command_aliases", strings.Join(qc.Aliases, ", ")) + " · " + sub
								}
							}
							ui.Text(c, sub).Font("DejaVu Sans Mono").FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
						})
						badgeLabel := a.t("quick.command_hint_raw")
						if qc.IsAction {
							badgeLabel = a.t("quick.command_hint_action")
						}
						badgeBg := p.BgKbd
						if !prefs.ReduceTransparency {
							if p.Dark {
								badgeBg = ui.RGBA(255, 255, 255, 0.08)
							} else {
								badgeBg = ui.RGBA(15, 23, 42, 0.06)
							}
						}
						ui.Box(c).Padding(2, 7).Radius(99).Background(badgeBg).Shrink(0).Children(func() {
							ui.Text(c, badgeLabel).FontSize(10.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
						})
					})
					if row.Clicked() {
						a.quickCommandSel = idx
						hostCopy, dirCopy, candCopy := host, dir, qc
						*pendingAction = func() { a.runQuickCommandCandidate(hostCopy, dirCopy, candCopy) }
					}
				}
			})
		})
}

func (a *App) viewCommandOutputTab(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil || pt.command == nil {
		return
	}
	snap := pt.command.snapshot()
	p := a.palette
	prefs := c.Preferences()
	surface := p.BgInput
	if p.Dark {
		surface = ui.RGBA(12, 14, 19, 0.92)
	}
	if prefs.ReduceTransparency {
		surface = p.BgSidebar
	}

	ui.Column(c.Key("command-output")).Fill().Background(surface).Children(func() {
		// Command header: prompt, device/directory context, status, actions.
		header := ui.Row(c.Key("command-output:header")).FillWidth().
			Height(56).PaddingX(12).Gap(8).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle)
		header.Children(func() {
			ui.Box(c).Size(28, 28).Radius(8).Background(p.AccentInfo.Alpha(0.12)).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, theme.IconTerminal).Size(15, 15).TextColor(p.AccentInfo)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "$ "+snap.Command).Font("DejaVu Sans Mono").FontSize(12.5).FontWeight(500).
					TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				contextLine := a.commandDeviceLabel(snap.HostID) + " · " + snap.Dir
				if snap.Duration > 0 {
					contextLine += " · " + formatCommandDuration(snap.Duration)
				}
				ui.Text(c, contextLine).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
			})
			a.viewCommandStatusBadge(c, snap)
		})

		// Action row floats directly under the header so it stays available while scrolled.
		actionRow := ui.Row(c.Key("command-output:actions")).FillWidth().
			Padding(8, 12, 8, 12).Gap(8).AlignItems(ui.Center)
		actionRow.Children(func() {
			if snap.Running {
				cancelLabel := a.t("command.cancel")
				if snap.Canceling {
					cancelLabel = a.t("command.canceling")
				}
				cancelBtn := a.glassButton(c, "command:cancel", cancelLabel, glassControlDanger, theme.IconClose, true)
				if cancelBtn.Clicked() {
					a.cancelCommandTab(pt)
				}
			}
			copyBtn := a.glassButton(c, "command:copy", a.t("command.copy_output"), glassControlNeutral, theme.IconCopy, true)
			if copyBtn.Clicked() {
				c.WriteClipboard(snap.OutputText())
				a.statusNote = a.t("command.copied_output")
			}
			saveBtn := a.glassButton(c, "command:save", a.t("command.save_action"), glassControlNeutral, theme.IconSave, true)
			if saveBtn.Clicked() {
				a.openCommandSaveModal(pt)
			}
		})

		// Status reason banner (blocked/error/needs-confirmation/short reason).
		detail := strings.TrimSpace(snap.Reason)
		if strings.TrimSpace(snap.Error) != "" {
			detail = strings.TrimSpace(snap.Error)
		}
		if snap.Outcome == "success" && detail == "ok" {
			detail = ""
		}
		if !snap.Running && detail != "" {
			detailColor := p.TextSecondary
			if snap.Outcome == "blocked" || snap.Outcome == "error" || snap.Outcome == "exit_error" || snap.Outcome == "unsupported" {
				detailColor = p.AccentDanger
			} else if snap.Outcome == "needs_confirmation" || snap.Outcome == "timeout" {
				detailColor = p.AccentWarning
			}
			ui.Row(c.Key("command-output:detail")).FillWidth().Padding(8, 14, 6, 14).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, theme.IconWarning).Size(13, 13).TextColor(detailColor).Shrink(0)
				ui.Text(c, detail).FontSize(11.5).TextColor(detailColor).Grow(1)
			})
		}

		ui.Scroll(c.Key("command-output:scroll")).TrackScroll(&a.commandOutputScroll).Fill().Children(func() {
			ui.Column(c.Key("command-output:lines")).FillWidth().Padding(12, 14, 20, 14).Gap(1).Children(func() {
				if len(snap.Chunks) == 0 {
					label := a.t("command.output_empty")
					if snap.Running {
						label = a.t("command.running")
					}
					ui.Text(c, label).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextMuted)
					return
				}
				for _, chunk := range snap.Chunks {
					color := p.TextPrimary
					if chunk.Stream == provider.ExecStderr {
						color = p.AccentDanger
					}
					lines := strings.Split(strings.ReplaceAll(chunk.Text, "\r\n", "\n"), "\n")
					if len(lines) > 0 && lines[len(lines)-1] == "" {
						lines = lines[:len(lines)-1]
					}
					for _, line := range lines {
						line = strings.ReplaceAll(strings.TrimSuffix(line, "\r"), "\t", "    ")
						if line == "" {
							line = " "
						}
						ui.Text(c, line).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(color).Selectable()
					}
				}
				if snap.Truncated {
					ui.Text(c, a.t("command.output_truncated")).FontSize(10.5).TextColor(p.AccentWarning)
				}
			})
		})
	})
}

func (a *App) viewCommandStatusBadge(c *ui.Context, snap commandTabSnapshot) {
	p := a.palette
	label := a.t("command.error")
	color := p.AccentDanger
	switch {
	case snap.Running:
		label = a.t("command.running")
		color = p.AccentInfo
		if snap.Canceling {
			label = a.t("command.canceling")
		}
	case snap.Outcome == "success":
		label = a.tf("command.exit_code", snap.ExitCode)
		color = p.AccentSuccess
	case snap.Outcome == "exit_error":
		label = a.tf("command.exit_code", snap.ExitCode)
		color = p.AccentDanger
	case snap.Outcome == "canceled":
		label = a.t("command.canceled")
		color = p.TextMuted
	case snap.Outcome == "timeout":
		label = a.t("command.timed_out")
		color = p.AccentWarning
	case snap.Outcome == "blocked":
		label = a.t("command.blocked")
		color = p.AccentDanger
	case snap.Outcome == "needs_confirmation":
		label = a.t("command.needs_confirm")
		color = p.AccentWarning
	case snap.Outcome == "unsupported":
		label = a.t("command.unsupported")
		color = p.TextMuted
	}
	ui.Box(c.Key("command-output:status")).Padding(2, 8).Radius(99).
		Background(color.Alpha(0.14)).Border(1, color.Alpha(0.32)).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(color).SingleLine()
	})
}

func formatCommandDuration(d time.Duration) string {
	if d <= 0 {
		return "0ms"
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

func (a *App) viewCommandSaveModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(460).Padding(20).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(34, 34).Radius(9).Background(p.AccentInfo.Alpha(0.14)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconSave).Size(16, 16).TextColor(p.AccentInfo)
			})
			ui.Text(c, a.t("command.save_title")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
		})
		ui.Text(c, a.t("command.save_risk_note")).FontSize(11.5).TextColor(p.TextMuted)
		if a.commandSaveDir != "" {
			ui.Text(c, a.commandDeviceLabel(a.commandSaveHost)+" · "+a.commandSaveDir).Font("DejaVu Sans Mono").
				FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}

		a.viewCommandSaveField(c, "name", a.t("command.save_name"), a.t("command.save_name_placeholder"), &a.commandSaveName, true)
		a.viewCommandSaveField(c, "aliases", a.t("command.save_aliases"), a.t("command.save_aliases_placeholder"), &a.commandSaveAliases, false)
		a.viewCommandSaveField(c, "command", a.t("command.save_command"), "$ command", &a.commandSaveCommand, false)

		if a.commandSaveErr != "" {
			ui.Text(c, a.commandSaveErr).FontSize(11.5).TextColor(p.AccentDanger)
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			if a.glassActionButton(c, "command-save:cancel", a.t("dialog.cancel"), glassControlNeutral).Clicked() {
				a.commandSaveOpen = false
			}
			if a.glassActionButton(c, "command-save:confirm", a.t("command.save_confirm"), glassControlAccent).Clicked() {
				a.submitCommandSave()
			}
		})
	})
}

func (a *App) viewCommandSaveField(c *ui.Context, key, label, placeholder string, value *string, autoFocus bool) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(p.TextSecondary)
		frame := ui.Row(c).FillWidth().Height(36).PaddingX(10).AlignItems(ui.Center).
			Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
		frame.Children(func() {
			inp := a.styledTextInput(c, value).Placeholder(placeholder)
			if autoFocus {
				inp.AutoFocus()
			}
		})
		a.highlightFocusedInputFrame(frame)
	})
}

func (a *App) viewQuickCommandStatus(c *ui.Context) {
	p := a.palette
	host, dir, ok, reason := a.quickCommandScope()
	ui.Row(c.Key("quick:command-status")).FillWidth().Padding(8, 16, 4, 16).AlignItems(ui.Center).Gap(8).Children(func() {
		if ok {
			ui.Text(c, a.tf("quick.command_scope", string(host), dir)).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
		} else {
			ui.Text(c, reason).FontSize(11).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1)
		}
		if !a.commandRiskAcked {
			ui.Text(c, a.t("quick.command_risk_hint")).FontSize(10.5).TextColor(p.TextMuted).Shrink(0)
		}
	})
}
