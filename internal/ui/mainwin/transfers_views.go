package mainwin

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewLocalJobRow(c *ui.Context, jv fileops.JobView) {
	p := a.palette
	kindLabel := a.t("localops.kind_copy")
	kindIcon := theme.IconArrowUpDown
	if jv.Kind == fileops.JobMove {
		kindLabel = a.t("localops.kind_move")
		kindIcon = theme.IconArrowUpDown
	}
	statusLabel := a.localJobStatusLabel(jv.Status)
	statusCol := p.TextSecondary
	if jv.Status == fileops.JobFailed {
		statusCol = p.AccentDanger
	} else if jv.Status == fileops.JobRunning || jv.Status == fileops.JobQueued {
		statusCol = p.TechBlue
	}
	ui.Column(c.Key("localjob-row:"+jv.ID)).FillWidth().Padding(10, 12).Gap(7).
		Radius(9).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, kindIcon).Size(15, 15).TextColor(statusCol)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, jv.Label).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
				targetDir := ""
				if len(jv.Items) > 0 {
					targetDir = filepath.Dir(jv.Items[0].Dst)
				}
				ui.Text(c, fmt.Sprintf("%s · %s", kindLabel, a.compactDisplayPath(jv.HostID, targetDir))).FontSize(11).TextColor(p.TextMuted).SingleLine()
			})
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				switch {
				case jv.Status == fileops.JobQueued || jv.Status == fileops.JobRunning:
					if a.transferMiniIconBtn(c, "ljob:pause:"+jv.ID, theme.IconPause, a.t("transfer.btn_pause")).Clicked() {
						_ = a.eng.FileOps.PauseJob(jv.ID)
					}
					if a.transferMiniIconBtn(c, "ljob:cancel:"+jv.ID, theme.IconClose, a.t("transfer.btn_cancel")).Clicked() {
						_ = a.eng.FileOps.CancelJob(jv.ID)
					}
				case jv.Status == fileops.JobPaused:
					if a.transferMiniIconBtn(c, "ljob:resume:"+jv.ID, theme.IconPlay, a.t("transfer.btn_resume")).Clicked() {
						_ = a.eng.FileOps.ResumeJob(jv.ID)
					}
					if a.transferMiniIconBtn(c, "ljob:cancel:"+jv.ID, theme.IconClose, a.t("transfer.btn_cancel")).Clicked() {
						_ = a.eng.FileOps.CancelJob(jv.ID)
					}
				case jv.Status == fileops.JobFailed || jv.Status == fileops.JobCanceled:
					if a.transferMiniIconBtn(c, "ljob:retry:"+jv.ID, theme.IconRefresh, a.t("transfer.btn_retry")).Clicked() {
						_ = a.eng.FileOps.RetryJob(jv.ID)
					}
				}
			})
		})
		if jv.Status != fileops.JobCompleted && jv.Status != fileops.JobCanceled {
			prog := float32(jv.Progress())
			barCol := p.TechBlue
			if jv.Status == fileops.JobPaused {
				barCol = p.TextMuted
			} else if jv.Status == fileops.JobFailed {
				barCol = p.AccentDanger
			}
			ui.Row(c).FillWidth().Height(5).Radius(99).Background(p.BgActive).Children(func() {
				if prog > 0 {
					ui.Box(c).Grow(prog).FillHeight().Radius(99).Background(barCol)
				}
				if prog < 1 {
					ui.Box(c).Grow(1 - prog).FillHeight()
				}
			})
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, statusLabel).FontSize(11).TextColor(statusCol).SingleLine()
			if jv.TotalBytes > 0 {
				ui.Text(c, fmt.Sprintf("· %s / %s", formatSize(jv.CopiedBytes), formatSize(jv.TotalBytes))).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
			if jv.TotalItems > 0 {
				ui.Text(c, "· "+a.tf("localops.items", jv.DoneItems, jv.TotalItems)).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
		})
		if jv.ErrorMsg != "" {
			ui.Text(c, jv.ErrorMsg).FontSize(11).TextColor(p.AccentDanger)
		}
	})
}

func (a *App) localJobStatusLabel(st fileops.JobStatus) string {
	switch st {
	case fileops.JobQueued:
		return a.t("localops.status_queued")
	case fileops.JobRunning:
		return a.t("localops.status_running")
	case fileops.JobPaused:
		return a.t("localops.status_paused")
	case fileops.JobCompleted:
		return a.t("localops.status_completed")
	case fileops.JobFailed:
		return a.t("localops.status_failed")
	case fileops.JobCanceled:
		return a.t("localops.status_canceled")
	default:
		return string(st)
	}
}

func (a *App) viewTransferRow(c *ui.Context, tv transfer.TaskView) {
	p := a.palette
	expanded := a.transferExpanded[tv.ID]

	dirIcon := theme.IconArrowUpDown
	dirCol := p.TechBlue
	switch tv.Direction {
	case transfer.DirectionUpload:
		dirIcon = theme.IconUpload
	case transfer.DirectionDownload:
		dirIcon = theme.IconDownload
	}
	if tv.Status == transfer.StatusFailed {
		dirCol = p.AccentDanger
	} else if tv.Status == transfer.StatusCompleted {
		dirCol = p.TextSecondary
	}

	ui.Column(c.Key("transfer-row:"+tv.ID)).FillWidth().Padding(10, 12).Gap(7).
		Radius(9).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		// Row 1: icon + display name + badges + action buttons
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Icon(c, dirIcon).Size(15, 15).TextColor(dirCol)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, tv.DisplayName).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary).SingleLine()
					if tv.ArchiveMode {
						ui.Box(c).Padding(1, 6).Radius(4).Background(p.BgActive).Children(func() {
							ui.Text(c, a.t("transfer.badge_archive")).FontSize(10).TextColor(p.TechBlue).SingleLine()
						})
					}
				})
				route := fmt.Sprintf("%s → %s · %s", tv.SourceHostName, tv.DestHostName, a.compactDisplayPath(tv.DestHostID, tv.DestDir))
				ui.Text(c, route).FontSize(11).TextColor(p.TextMuted).SingleLine()
			})

			// Action buttons
			ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
				if tv.TotalFiles > 1 && !tv.ArchiveMode {
					chevron := theme.IconChevronRight
					if expanded {
						chevron = theme.IconChevronDown
					}
					detBtn := a.transferMiniIconBtn(c, "tdet:"+tv.ID, chevron, a.t("transfer.btn_details"))
					if detBtn.Clicked() {
						a.transferExpanded[tv.ID] = !expanded
					}
				}
				switch {
				case tv.Status.IsActive():
					if a.transferMiniIconBtn(c, "tpause:"+tv.ID, theme.IconPause, a.t("transfer.btn_pause")).Clicked() {
						_ = a.eng.Transfers.Pause(tv.ID)
					}
					if a.transferMiniIconBtn(c, "tcancel:"+tv.ID, theme.IconClose, a.t("transfer.btn_cancel")).Clicked() {
						_ = a.eng.Transfers.Cancel(tv.ID)
					}
				case tv.Status == transfer.StatusPaused:
					if a.transferMiniIconBtn(c, "tresume:"+tv.ID, theme.IconPlay, a.t("transfer.btn_resume")).Clicked() {
						_ = a.eng.Transfers.Resume(tv.ID)
					}
					if a.transferMiniIconBtn(c, "tcancel:"+tv.ID, theme.IconClose, a.t("transfer.btn_cancel")).Clicked() {
						_ = a.eng.Transfers.Cancel(tv.ID)
					}
					if a.transferMiniIconBtn(c, "tdel:"+tv.ID, theme.IconTrash, a.t("transfer.btn_delete")).Clicked() {
						_ = a.eng.Transfers.DeleteRecord(tv.ID)
					}
				case tv.Status == transfer.StatusFailed || tv.Status == transfer.StatusCanceled:
					if a.transferMiniIconBtn(c, "tretry:"+tv.ID, theme.IconRefresh, a.t("transfer.btn_retry")).Clicked() {
						_ = a.eng.Transfers.Retry(tv.ID)
					}
					if a.transferMiniIconBtn(c, "tdel:"+tv.ID, theme.IconTrash, a.t("transfer.btn_delete")).Clicked() {
						_ = a.eng.Transfers.DeleteRecord(tv.ID)
					}
				case tv.Status == transfer.StatusCompleted:
					if a.transferMiniIconBtn(c, "treveal:"+tv.ID, theme.IconExternal, a.t("transfer.btn_reveal")).Clicked() {
						a.revealTransferDestination(tv)
					}
					if a.transferMiniIconBtn(c, "tdel:"+tv.ID, theme.IconTrash, a.t("transfer.btn_delete")).Clicked() {
						_ = a.eng.Transfers.DeleteRecord(tv.ID)
					}
				}
			})
		})

		// Row 2: Progress bar (shown for active, paused, failed)
		if tv.Status != transfer.StatusCompleted && tv.Status != transfer.StatusCanceled {
			prog := float32(tv.Progress())
			barCol := p.TechBlue
			if tv.Status == transfer.StatusPaused {
				barCol = p.TextMuted
			} else if tv.Status == transfer.StatusFailed {
				barCol = p.AccentDanger
			}
			ui.Row(c).FillWidth().Height(5).Radius(99).Background(p.BgActive).Children(func() {
				if prog > 0 {
					ui.Box(c).Grow(prog).FillHeight().Radius(99).Background(barCol)
				}
				if prog < 1 {
					ui.Box(c).Grow(1 - prog).FillHeight()
				}
			})
		}

		// Row 3: Status label + byte/file counters + speed + symlink/error note
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			statusText := a.transferStatusLabel(tv)
			statusCol := p.TextSecondary
			if tv.Status == transfer.StatusFailed {
				statusCol = p.AccentDanger
			} else if tv.Status.IsActive() {
				statusCol = p.TechBlue
			}
			ui.Text(c, statusText).FontSize(11).TextColor(statusCol).SingleLine()

			if tv.TotalBytes > 0 {
				bytesTxt := fmt.Sprintf("%s / %s", formatSize(tv.TransferredBytes), formatSize(tv.TotalBytes))
				ui.Text(c, "· "+bytesTxt).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
			if tv.TotalFiles > 1 {
				ui.Text(c, fmt.Sprintf("· %d/%d", tv.CompletedFiles, tv.TotalFiles)).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
			if tv.Status == transfer.StatusRunning && tv.SpeedBytesPerSec > 0 {
				ui.Text(c, fmt.Sprintf("· %s/s", formatSize(tv.SpeedBytesPerSec))).FontSize(11).TextColor(p.TextSecondary).SingleLine()
			}
			if tv.SkippedSymlinks > 0 {
				ui.Text(c, "· "+a.tf("transfer.skipped_symlinks", tv.SkippedSymlinks)).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
		})

		// Persisted history metadata: creation time, elapsed duration and checksum result.
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if !tv.CreatedAt.IsZero() {
				ui.Text(c, a.tf("transfer.history_created", tv.CreatedAt.Local().Format("2006-01-02 15:04"))).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
			}
			if tv.Duration > 0 {
				ui.Text(c, "· "+a.tf("transfer.history_duration", formatTransferDuration(tv.Duration))).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
			}
			if tv.ChecksumVerified {
				ui.Text(c, "· "+a.t("transfer.checksum_verified")).FontSize(10.5).TextColor(p.AccentSuccess).SingleLine()
			}
		})

		if tv.ErrorMsg != "" {
			ui.Text(c, tv.ErrorMsg).FontSize(11).TextColor(p.AccentDanger)
		}

		// Expandable per-file item breakdown for multi-file non-archive tasks
		if expanded && a.eng != nil && a.eng.Transfers != nil {
			items := a.eng.Transfers.Items(tv.ID)
			if len(items) > 0 {
				ui.Column(c).FillWidth().Padding(6, 8).Gap(4).Radius(6).Background(p.BgSidebar).Children(func() {
					shown := 0
					for _, it := range items {
						if it.IsDir {
							continue
						}
						if shown >= 50 {
							ui.Text(c, fmt.Sprintf("… +%d more", len(items)-shown)).FontSize(10.5).TextColor(p.TextMuted)
							break
						}
						shown++
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, it.RelPath).FontSize(11).TextColor(p.TextSecondary).SingleLine().Grow(1)
							ui.Text(c, formatSize(it.Size)).FontSize(10.5).TextColor(p.TextMuted).SingleLine()
							stCol := p.TextMuted
							if it.Status == transfer.ItemFailed {
								stCol = p.AccentDanger
							} else if it.Status == transfer.ItemCompleted {
								stCol = p.TechBlue
							}
							ui.Text(c, string(it.Status)).FontSize(10.5).TextColor(stCol).SingleLine()
						})
					}
				})
			}
		}
	})
}

func (a *App) transferMiniIconBtn(c *ui.Context, key string, icon *ui.SVG, tip string) ui.Element {
	b := a.glassIconButton(c, key, tip, icon, 26)
	a.glassTooltip(c, b, tip)
	return b
}

func (a *App) transferStatusLabel(tv transfer.TaskView) string {
	switch tv.Status {
	case transfer.StatusQueued:
		return a.t("transfer.status_queued")
	case transfer.StatusScanning:
		return a.t("transfer.status_scanning")
	case transfer.StatusPacking:
		return a.t("transfer.status_packing")
	case transfer.StatusRunning:
		return a.t("transfer.status_running")
	case transfer.StatusExtracting:
		if tv.Phase == transfer.PhaseCleaning {
			return a.t("transfer.status_cleaning")
		}
		return a.t("transfer.status_extracting")
	case transfer.StatusPaused:
		return a.t("transfer.status_paused")
	case transfer.StatusCompleted:
		return a.t("transfer.status_completed")
	case transfer.StatusFailed:
		return a.t("transfer.status_failed")
	case transfer.StatusCanceled:
		return a.t("transfer.status_canceled")
	default:
		return string(tv.Status)
	}
}

func (a *App) revealTransferDestination(tv transfer.TaskView) {
	a.CloseSettingsModal()
	if tv.DestHostID == provider.LocalHostID {
		if t := a.curTab(); t != nil && t.HostID == provider.LocalHostID {
			a.navigateTo(t, provider.LocalHostID, tv.DestDir, "")
			return
		}
		if a.openWindowFn != nil {
			a.openWindowFn(NewDirectoryWindowTarget(provider.LocalHostID, tv.DestDir))
			return
		}
		_ = mygo.Shell.OpenPath(tv.DestDir)
		return
	}
	if t := a.curTab(); t != nil && t.HostID == tv.DestHostID {
		a.navigateTo(t, tv.DestHostID, tv.DestDir, "")
		return
	}
	if a.openWindowFn != nil {
		a.openWindowFn(NewDirectoryWindowTarget(tv.DestHostID, tv.DestDir))
	}
}

func formatRemoteParentDir(host provider.FileProvider, curDir string) string {
	if host != nil && host.Kind() == "local" {
		clean := filepath.Clean(curDir)
		parent := filepath.Dir(clean)
		if parent == clean {
			return clean
		}
		return parent
	}
	if host != nil && host.Kind() == "s3" {
		if curDir == "/" || curDir == "" {
			return "/"
		}
		parent := path.Dir(strings.TrimSuffix(curDir, "/"))
		if parent == "." || parent == "" {
			return "/"
		}
		return parent
	}
	clean := path.Clean(curDir)
	if clean == "/" || clean == "." {
		return "/"
	}
	return path.Dir(clean)
}
