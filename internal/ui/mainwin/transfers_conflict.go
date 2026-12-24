package mainwin

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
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
