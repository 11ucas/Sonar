package mainwin

import (
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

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

		// Top controls: scope switch (remote windows) + status filters + Clear Completed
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
