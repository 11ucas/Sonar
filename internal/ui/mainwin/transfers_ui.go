package mainwin

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const SettingsTabTransfers = "transfers"

const (
	transferFilterAll       = "all"
	transferFilterActive    = "active"
	transferFilterCompleted = "completed"
	transferFilterFailed    = "failed"
)

type transferConflictState struct {
	SrcHost    provider.HostID
	DstHost    provider.HostID
	SrcPaths   []string
	DstDir     string
	Conflicts  []transfer.ConflictItem
	Cursor     int
	ApplyAll   bool
	Decisions  map[string]transfer.ConflictPolicy
	LastPolicy transfer.ConflictPolicy
	OnComplete func(transfer.TaskView)
}

func (a *App) handleTransferChange() {
	if a.eng == nil || a.eng.Transfers == nil {
		return
	}
	// Check if any task newly completed targeting our currently visible host so we can refresh.
	tasks := a.eng.Transfers.List("")
	needReload := false
	if a.transferSeenCompleted == nil {
		a.transferSeenCompleted = make(map[string]bool)
	}
	curHost := provider.LocalHostID
	if t := a.curTab(); t != nil {
		curHost = t.HostID
	}
	for _, tv := range tasks {
		if tv.Status == transfer.StatusCompleted && !a.transferSeenCompleted[tv.ID] {
			a.transferSeenCompleted[tv.ID] = true
			if tv.DestHostID == curHost {
				needReload = true
			}
		}
	}
	if a.win == nil {
		return
	}
	a.win.Update(func() {
		if needReload {
			a.reloadVisibleTabs()
		}
		a.win.Invalidate()
	})
}

func (a *App) openTransfersSettings() {
	curHost := provider.LocalHostID
	if t := a.curTab(); t != nil {
		curHost = t.HostID
	}
	if curHost != provider.LocalHostID {
		a.transferScopeAll = false
	} else {
		a.transferScopeAll = true
	}
	if a.transferFilter == "" {
		a.transferFilter = transferFilterAll
	}
	a.OpenSettingsModal(SettingsTabTransfers)
}

// initiateTransfer checks destination collisions off the UI thread, opens the unified
// conflict modal when needed, and submits the job to Engine.Transfers.
func (a *App) initiateTransfer(
	srcHost, dstHost provider.HostID,
	srcPaths []string,
	dstDir string,
	onComplete func(transfer.TaskView),
) {
	if a.eng == nil || a.eng.Transfers == nil || len(srcPaths) == 0 || dstDir == "" {
		return
	}
	if a.isReadOnlyPathForHost(dstHost, dstDir) {
		a.statusNote = a.t("android.read_only")
		return
	}
	pathsCopy := append([]string(nil), srcPaths...)
	a.markWindowInteracted()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		conflicts, _ := a.eng.Transfers.ScanConflicts(ctx, srcHost, dstHost, pathsCopy, dstDir)
		cancel()

		apply := func() {
			if len(conflicts) > 0 {
				a.transferConflict = &transferConflictState{
					SrcHost:    srcHost,
					DstHost:    dstHost,
					SrcPaths:   pathsCopy,
					DstDir:     dstDir,
					Conflicts:  conflicts,
					Decisions:  make(map[string]transfer.ConflictPolicy, len(conflicts)),
					LastPolicy: transfer.ConflictOverwrite,
					OnComplete: onComplete,
				}
				a.transferConflictOpen = true
				if a.win != nil {
					a.win.Invalidate()
				}
				return
			}
			a.enqueueTransferNow(srcHost, dstHost, pathsCopy, dstDir, transfer.ConflictOverwrite, nil, onComplete)
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) enqueueTransferNow(
	srcHost, dstHost provider.HostID,
	srcPaths []string,
	dstDir string,
	defaultPolicy transfer.ConflictPolicy,
	perSource map[string]transfer.ConflictPolicy,
	onComplete func(transfer.TaskView),
) {
	if a.eng == nil || a.eng.Transfers == nil {
		return
	}
	tv, err := a.eng.Transfers.Enqueue(transfer.EnqueueRequest{
		SourceHostID:    srcHost,
		DestHostID:      dstHost,
		SourcePaths:     srcPaths,
		DestDir:         dstDir,
		ConflictPolicy:  defaultPolicy,
		PerSourcePolicy: perSource,
		OnComplete:      onComplete,
	})
	if err != nil {
		a.statusNote = a.tf("transfer.note_failed_enqueue", err.Error())
		return
	}
	switch tv.Direction {
	case transfer.DirectionUpload:
		a.statusNote = a.tf("transfer.note_queued_upload", tv.DestHostName)
	case transfer.DirectionDownload:
		a.statusNote = a.tf("transfer.note_queued_download", filepath.Base(dstDir))
	default:
		a.statusNote = a.tf("transfer.note_queued_remote", tv.DestHostName)
	}
}

// startDownloadToLocal prompts the user for a destination folder (remembering the last choice)
// and enqueues a download from srcHost to the local filesystem.
func (a *App) startDownloadToLocal(srcHost provider.HostID, srcPaths []string) {
	if a.eng == nil || a.eng.Transfers == nil || len(srcPaths) == 0 {
		return
	}
	pathsCopy := append([]string(nil), srcPaths...)
	defaultDir := a.eng.Transfers.LastLocalDownloadDir()
	if defaultDir == "" {
		if a.homeDir != "" {
			dl := filepath.Join(a.homeDir, "Downloads")
			if st, err := os.Stat(dl); err == nil && st.IsDir() {
				defaultDir = dl
			} else {
				defaultDir = a.homeDir
			}
		}
	}
	win := a.win
	title := a.t("transfer.pick_download_dir")

	go func() {
		picked, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             title,
			DefaultPath:       defaultDir,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(picked) == 0 || strings.TrimSpace(picked[0]) == "" {
			return
		}
		destDir := filepath.Clean(picked[0])
		a.eng.Transfers.SetLastLocalDownloadDir(destDir)
		run := func() {
			a.initiateTransfer(srcHost, provider.LocalHostID, pathsCopy, destDir, nil)
		}
		if win != nil {
			win.Update(run)
		} else {
			run()
		}
	}()
}

func (a *App) cancelTransferConflict() {
	if a.transferConflict != nil && a.transferConflict.OnComplete != nil {
		a.transferConflict.OnComplete(transfer.TaskView{Status: transfer.StatusCanceled})
	}
	a.transferConflict = nil
	a.transferConflictOpen = false
}

func (a *App) applyTransferConflictChoice(policy transfer.ConflictPolicy) {
	st := a.transferConflict
	if st == nil || st.Cursor >= len(st.Conflicts) {
		a.transferConflictOpen = false
		return
	}
	st.LastPolicy = policy
	if st.ApplyAll {
		for i := st.Cursor; i < len(st.Conflicts); i++ {
			st.Decisions[st.Conflicts[i].SourcePath] = policy
		}
		st.Cursor = len(st.Conflicts)
	} else {
		st.Decisions[st.Conflicts[st.Cursor].SourcePath] = policy
		st.Cursor++
	}
	if st.Cursor < len(st.Conflicts) {
		return
	}
	a.transferConflict = nil
	a.transferConflictOpen = false
	a.enqueueTransferNow(st.SrcHost, st.DstHost, st.SrcPaths, st.DstDir, st.LastPolicy, st.Decisions, st.OnComplete)
}

func (a *App) viewTransferConflictDialog(c *ui.Context) {
	st := a.transferConflict
	if st == nil || st.Cursor >= len(st.Conflicts) {
		return
	}
	p := a.palette
	item := st.Conflicts[st.Cursor]
	total := len(st.Conflicts)
	remaining := total - st.Cursor
	dstDisplay := a.compactDisplayPath(st.DstHost, st.DstDir)

	ui.Column(c).Width(460).Padding(18).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.t("transfer.conflict_title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			if total > 1 {
				ui.Text(c, a.tf("transfer.conflict_counter", st.Cursor+1, total)).FontSize(11.5).TextColor(p.TextMuted)
			}
		})

		ui.Text(c, a.tf("transfer.conflict_msg", item.Name, dstDisplay)).FontSize(13).TextColor(p.TextPrimary)

		if remaining > 1 {
			chkRow := ui.Row(c.Key("tconflict:apply-all")).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
				box := ui.Box(c).Size(15, 15).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
				if st.ApplyAll {
					box.Background(p.TextPrimary).Children(func() {
						ui.Text(c, "✓").FontSize(10).FontWeight(700).TextColor(p.BgCanvas)
					})
				} else {
					box.Border(1, p.BorderStrong)
				}
				ui.Text(c, a.t("transfer.conflict_apply_all")).FontSize(12).TextColor(p.TextSecondary)
			})
			if chkRow.Clicked() {
				st.ApplyAll = !st.ApplyAll
			}
		}

		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancelBtn := ui.Box(c.Key("tconflict:cancel")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("dialog.cancel")).FontSize(12.5).TextColor(p.TextSecondary)
			})
			if cancelBtn.Clicked() {
				a.cancelTransferConflict()
			}

			skipBtn := ui.Box(c.Key("tconflict:skip")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderDefault).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("transfer.conflict_skip")).FontSize(12.5).TextColor(p.TextPrimary)
			})
			if skipBtn.Clicked() {
				a.applyTransferConflictChoice(transfer.ConflictSkip)
			}

			renameBtn := ui.Box(c.Key("tconflict:rename")).Padding(6, 12).Radius(6).Background(p.BgActive).Border(1, p.BorderStrong).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("transfer.conflict_rename")).FontSize(12.5).FontWeight(500).TextColor(p.TextPrimary)
			})
			if renameBtn.Clicked() {
				a.applyTransferConflictChoice(transfer.ConflictRename)
			}

			overwriteBtn := ui.Box(c.Key("tconflict:overwrite")).Padding(6, 14).Radius(6).Background(p.TextPrimary).Cursor(ui.CursorPointer).Children(func() {
				ui.Text(c, a.t("transfer.conflict_overwrite")).FontSize(12.5).FontWeight(500).TextColor(p.BgCanvas)
			})
			if overwriteBtn.Clicked() {
				a.applyTransferConflictChoice(transfer.ConflictOverwrite)
			}
		})
	})
}

// viewSettingsTransfers renders the Settings -> Transfers management page.
func (a *App) viewSettingsTransfers(c *ui.Context) {
	p := a.palette
	curHost := provider.LocalHostID
	if t := a.curTab(); t != nil {
		curHost = t.HostID
	}
	isRemoteWindow := curHost != provider.LocalHostID
	if !isRemoteWindow {
		a.transferScopeAll = true
	}
	if a.transferFilter == "" {
		a.transferFilter = transferFilterAll
	}
	if a.transferExpanded == nil {
		a.transferExpanded = make(map[string]bool)
	}

	scopeHost := provider.HostID("")
	if isRemoteWindow && !a.transferScopeAll {
		scopeHost = curHost
	}
	var localJobs []fileops.JobView
	if a.eng != nil && a.eng.FileOps != nil {
		localJobs = a.eng.FileOps.Jobs()
	}
	var allTasks []transfer.TaskView
	if a.eng != nil && a.eng.Transfers != nil {
		allTasks = a.eng.Transfers.List(scopeHost)
	}
	var filtered []transfer.TaskView
	for _, tv := range allTasks {
		switch a.transferFilter {
		case transferFilterActive:
			if tv.Status.IsActive() || tv.Status == transfer.StatusPaused {
				filtered = append(filtered, tv)
			}
		case transferFilterCompleted:
			if tv.Status == transfer.StatusCompleted {
				filtered = append(filtered, tv)
			}
		case transferFilterFailed:
			if tv.Status == transfer.StatusFailed || tv.Status == transfer.StatusCanceled {
				filtered = append(filtered, tv)
			}
		default:
			filtered = append(filtered, tv)
		}
	}

	ui.Column(c).Fill().Padding(4, 24, 18, 24).Gap(10).Children(func() {
		a.viewTransferSettingsCard(c)

		// Top controls: scope switch (remote windows) + status filters + Clear History
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			if isRemoteWindow {
				scopeIdx := 0
				if a.transferScopeAll {
					scopeIdx = 1
				}
				if a.glassSegmented(c, "transfer-scope", &scopeIdx, []string{
					a.t("transfer.scope_current"),
					a.t("transfer.scope_all"),
				}, "") {
					a.transferScopeAll = scopeIdx == 1
				}
				ui.Box(c).Width(1).Height(14).Background(p.BorderSubtle)
			}

			filterIDs := []string{transferFilterAll, transferFilterActive, transferFilterCompleted, transferFilterFailed}
			filterLabels := []string{
				a.t("transfer.filter_all"),
				a.t("transfer.filter_active"),
				a.t("transfer.filter_completed"),
				a.t("transfer.filter_failed"),
			}
			filterIdx := 0
			for i, id := range filterIDs {
				if a.transferFilter == id {
					filterIdx = i
					break
				}
			}
			if a.glassSegmented(c, "transfer-filter", &filterIdx, filterLabels, "") {
				a.transferFilter = filterIDs[filterIdx]
			}

			ui.Spacer(c)

			clearBtn := a.glassButton(c, "transfers:clear-done", a.t("transfer.clear_completed"), glassControlNeutral, nil, true)
			if clearBtn.Clicked() {
				if a.eng != nil && a.eng.Transfers != nil {
					_ = a.eng.Transfers.ClearHistory(scopeHost)
				}
				if a.eng != nil && a.eng.FileOps != nil {
					a.eng.FileOps.ClearCompletedJobs()
				}
			}
		})

		// Transfer list
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				if len(localJobs) > 0 {
					ui.Text(c, a.t("localops.title")).FontSize(12).FontWeight(600).TextColor(p.TextSecondary)
					for _, jv := range localJobs {
						a.viewLocalJobRow(c, jv)
					}
				}
				if len(filtered) == 0 {
					ui.Column(c).FillWidth().Padding(28, 16).Gap(6).AlignItems(ui.Center).
						Radius(9).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
						ui.Icon(c, theme.IconArrowUpDown).Size(22, 22).TextColor(p.TextMuted)
						ui.Text(c, a.t("transfer.empty")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
						ui.Text(c, a.t("transfer.empty_desc")).FontSize(11.5).TextColor(p.TextMuted)
					})
				} else {
					for _, tv := range filtered {
						a.viewTransferRow(c, tv)
					}
				}

				// Compact OS native menu integration strip at bottom of scroll
				a.viewOSMenuStatusCard(c)
			})
		})
	})
}

// viewTransferSettingsCard renders global transfer throttling and checksum behavior controls.
func (a *App) viewTransferSettingsCard(c *ui.Context) {
	p := a.palette
	ui.Column(c.Key("transfer-settings-card")).FillWidth().Radius(10).Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		// Global bandwidth limit row.
		ui.Row(c).FillWidth().Padding(12, 14).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("transfer.settings_bandwidth")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("transfer.settings_bandwidth_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			inputBox := ui.Row(c).Width(110).Height(30).Padding(0, 9).AlignItems(ui.Center).
				Radius(6).Background(p.BgActive).Border(1, p.BorderDefault)
			a.highlightFocusedInputFrame(inputBox)
			inputBox.Children(func() {
				inp := a.styledTextInput(c.Key("transfer-bandwidth-input"), &a.transferBandwidthInput).
					Placeholder(a.t("transfer.settings_bandwidth_ph")).
					Label(a.t("transfer.settings_bandwidth_lbl")).
					FontSize(12)
				inp.OnSubmit(func() {
					a.applyTransferBandwidthInput()
				})
			})
			ui.Text(c, a.t("transfer.settings_bandwidth_unit")).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			applyBtn := a.glassButton(c, "transfer:apply-bandwidth", a.t("transfer.settings_apply"), glassControlNeutral, nil, true)
			if applyBtn.Clicked() {
				a.applyTransferBandwidthInput()
			}
		})
		if a.transferBandwidthErr != "" {
			ui.Row(c).FillWidth().Padding(0, 14, 10, 14).Children(func() {
				ui.Text(c, a.transferBandwidthErr).FontSize(11).TextColor(p.AccentDanger)
			})
		}

		ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

		// Post-transfer checksum verification row.
		verify := a.TransferVerifyChecksum()
		ui.Row(c).FillWidth().Padding(12, 14).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, a.t("transfer.settings_verify")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
				ui.Text(c, a.t("transfer.settings_verify_desc")).FontSize(11.5).TextColor(p.TextMuted)
			})
			if next, changed := a.viewSwitch(c, "switch:transfer-verify-checksum", a.t("transfer.settings_verify"), verify); changed {
				a.SetTransferVerifyChecksum(next)
			}
		})
	})
}

func (a *App) viewOSMenuStatusCard(c *ui.Context) {
	st := osmenu.CurrentStatus()
	if !st.Supported {
		return
	}
	p := a.palette
	ui.Row(c.Key("transfers:os-menu-card")).FillWidth().Padding(10, 12).Gap(10).AlignItems(ui.Center).
		Radius(8).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
		ui.Icon(c, theme.IconSend).Size(14, 14).TextColor(p.TextSecondary)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, a.t("transfer.os_menu_title")).FontSize(12).FontWeight(500).TextColor(p.TextPrimary)
			ui.Text(c, a.t(osMenuDescriptionKey(runtime.GOOS, st))).FontSize(11).TextColor(p.TextMuted)
		})
		if st.Managed {
			lbl := a.t("transfer.os_menu_install")
			if st.Installed {
				lbl = a.t("transfer.os_menu_uninstall")
			}
			btn := a.glassButton(c, "transfers:os-menu-toggle", lbl, glassControlNeutral, nil, true)
			if btn.Clicked() {
				var err error
				if st.Installed {
					err = osmenu.Uninstall()
				} else {
					err = osmenu.Install()
				}
				if err != nil {
					a.statusNote = err.Error()
				}
			}
		} else {
			ui.Text(c, a.t("transfer.os_menu_installed")).FontSize(11).TextColor(p.TechBlue).SingleLine()
		}
	})
}

func osMenuDescriptionKey(goos string, st osmenu.Status) string {
	switch {
	case goos == "windows":
		return "transfer.os_menu_windows_desc"
	case st.Managed:
		return "transfer.os_menu_linux_desc"
	default:
		return "transfer.os_menu_macos_desc"
	}
}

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
