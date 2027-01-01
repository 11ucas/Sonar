package mainwin

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/rcloneconf"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *App) openRcloneImportModal() {
	a.closeHostModal()
	a.resetRcloneImportModal()
	defaultPath := rcloneconf.DefaultConfigPath()
	if defaultPath != "" {
		if _, err := os.Stat(rcloneconf.ExpandPath(defaultPath)); err == nil {
			a.rcloneImportPath = defaultPath
		}
	}
	a.rcloneImportOpen = true
}

func (a *App) closeRcloneImportModal() {
	a.rcloneImportOpen = false
	a.rcloneImportBusy = false
	a.rcloneImportPath = ""
	a.rcloneImportPreview = nil
	a.rcloneImportErr = ""
	a.rcloneImportResult = nil
	a.rcloneImportApplied = false
}

func (a *App) resetRcloneImportModal() {
	a.rcloneImportBusy = false
	a.rcloneImportPath = ""
	a.rcloneImportPreview = nil
	a.rcloneImportErr = ""
	a.rcloneImportResult = nil
	a.rcloneImportApplied = false
}

func (a *App) loadRcloneImportPreview() {
	if a.rcloneImportBusy {
		return
	}
	path := strings.TrimSpace(a.rcloneImportPath)
	a.rcloneImportErr = ""
	a.rcloneImportResult = nil
	a.rcloneImportApplied = false
	if path == "" {
		a.rcloneImportPreview = nil
		a.rcloneImportErr = a.t("rclone.path_required")
		return
	}
	if a.eng == nil {
		a.rcloneImportPreview = nil
		a.rcloneImportErr = "engine is not available"
		return
	}
	preview, err := a.eng.PreviewRcloneImport(path)
	if err != nil {
		a.rcloneImportPreview = nil
		a.rcloneImportErr = err.Error()
		return
	}
	a.rcloneImportPath = path
	a.rcloneImportPreview = &preview
}

func (a *App) browseRcloneConfig() {
	if a.rcloneImportBusy {
		return
	}
	defaultPath := strings.TrimSpace(a.rcloneImportPath)
	if defaultPath == "" {
		defaultPath = rcloneconf.DefaultConfigPath()
	}
	defaultPath = rcloneconf.ExpandPath(defaultPath)
	apply := func(selected string, err error) {
		if err != nil {
			a.rcloneImportErr = err.Error()
			return
		}
		if selected != "" {
			a.rcloneImportPath = selected
			a.loadRcloneImportPreview()
		}
	}
	if a.rclonePickFileFn != nil {
		selected, err := a.rclonePickFileFn(defaultPath)
		apply(selected, err)
		return
	}
	if a.win == nil {
		return
	}
	win := a.win
	title := a.t("rclone.browse_title")
	go func() {
		names, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:          win,
			Title:           title,
			DefaultPath:     defaultPath,
			ShowHiddenFiles: true,
		})
		selected := ""
		if err == nil && len(names) > 0 {
			selected = names[0]
		}
		win.Update(func() {
			apply(selected, err)
		})
	}()
}

func (a *App) submitRcloneImport() {
	if a.rcloneImportBusy || a.rcloneImportApplied || a.rcloneImportPreview == nil || a.rcloneImportPreview.Supported == 0 {
		return
	}
	path := strings.TrimSpace(a.rcloneImportPath)
	if path == "" || path != strings.TrimSpace(a.rcloneImportPreview.Path) {
		a.rcloneImportErr = a.t("rclone.path_required")
		return
	}
	a.rcloneImportErr = ""
	applyFn := a.rcloneApplyFn
	if applyFn == nil {
		if a.eng == nil {
			a.rcloneImportErr = "engine is not available"
			return
		}
		applyFn = a.eng.ApplyRcloneImport
	}
	if a.rcloneApplyFn != nil {
		// Deterministic hook used by UI logic tests runs on the UI thread.
		result, err := applyFn(context.Background(), path, nil)
		a.finishRcloneImport(result, err)
		return
	}
	a.rcloneImportBusy = true
	win := a.win
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		result, err := applyFn(ctx, path, nil)
		finish := func() {
			a.finishRcloneImport(result, err)
		}
		if win != nil {
			win.Update(finish)
		} else {
			finish()
		}
	}()
}

func (a *App) finishRcloneImport(result engine.RcloneImportResult, err error) {
	a.rcloneImportBusy = false
	if err != nil {
		a.rcloneImportErr = err.Error()
		return
	}
	a.rcloneImportResult = &result
	a.rcloneImportApplied = true
	if result.Imported > 0 {
		a.refreshSettingsDevices()
		a.statusNote = a.tf("rclone.imported_note", result.Imported)
		a.notifyPrefsChanged()
	}
}

func (a *App) viewRcloneImportModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(680).Children(func() {
		ui.Row(c).FillWidth().Padding(14, 20).AlignItems(ui.Center).Gap(10).
			BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
			ui.Box(c).Size(28, 28).Radius(7).Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, theme.IconUpload).Size(14, 14).TextColor(p.IconCyan)
			})
			ui.Text(c, a.t("rclone.title")).FontSize(14.5).FontWeight(600).TextColor(p.TextPrimary)
			ui.Spacer(c)
			a.viewModalCloseButton(c, "rclone-close-top", a.rcloneImportBusy, a.closeRcloneImportModal)
		})

		ui.Scroll(c).FillWidth().MaxHeight(620).Children(func() {
			ui.Column(c).FillWidth().Padding(12, 20, 12, 20).Gap(10).Children(func() {
				ui.Text(c, a.t("rclone.desc")).FontSize(11.5).TextColor(p.TextMuted)

				ui.Column(c).FillWidth().Gap(5).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, a.t("rclone.path")).FontSize(12).FontWeight(500).TextColor(p.TextSecondary).SingleLine()
						a.viewInfoTip(c, "rclone-path-tip", a.t("rclone.path"), a.t("rclone.path_tip"))
					})
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						inputRow := ui.Row(c).Grow(1).MinWidth(0).Height(36).PaddingX(10).AlignItems(ui.Center).
							Background(p.BgInput).Border(1, p.BorderDefault).Radius(7)
						inputRow.Children(func() {
							a.styledTextInput(c.Key("rclone-path-input"), &a.rcloneImportPath).
								Placeholder(a.t("rclone.path_ph")).Disabled(a.rcloneImportBusy)
						})
						a.highlightFocusedInputFrame(inputRow)
						browseBtn := a.glassButton(c, "rclone-browse", a.t("rclone.browse"), glassControlNeutral, theme.IconFolder, true).
							Disabled(a.rcloneImportBusy)
						if browseBtn.Clicked() && !a.rcloneImportBusy {
							a.browseRcloneConfig()
						}
					})
				})

				if a.rcloneImportErr != "" {
					ui.Box(c).FillWidth().Padding(9, 12).Radius(7).
						Background(p.BgSidebar).Border(1, p.AccentDanger).Children(func() {
						ui.Text(c, a.rcloneImportErr).FontSize(11.5).TextColor(p.AccentDanger)
					})
				}

				if a.rcloneImportResult != nil {
					a.viewRcloneImportResults(c, *a.rcloneImportResult)
				} else if a.rcloneImportPreview != nil {
					a.viewRcloneImportPreview(c, *a.rcloneImportPreview)
				}
			})
		})

		ui.Row(c).FillWidth().Padding(12, 20).AlignItems(ui.Center).Justify(ui.End).Gap(8).
			BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Children(func() {
			closeLabel := a.t("dialog.cancel")
			if a.rcloneImportResult != nil {
				closeLabel = a.t("rclone.close")
			}
			closeBtn := a.glassButton(c, "rclone-cancel", closeLabel, glassControlNeutral, nil, true).
				Disabled(a.rcloneImportBusy)
			if closeBtn.Clicked() && !a.rcloneImportBusy {
				a.closeRcloneImportModal()
			}

			previewDisabled := a.rcloneImportBusy || a.rcloneImportResult != nil
			previewBtn := a.glassButton(c, "rclone-preview", a.t("rclone.preview"), glassControlNeutral, theme.IconRefresh, true).
				Disabled(previewDisabled)
			if previewBtn.Clicked() && !previewDisabled {
				a.loadRcloneImportPreview()
			}

			importLabel := a.t("rclone.import")
			if a.rcloneImportBusy {
				importLabel = a.t("rclone.importing")
			}
			previewStale := a.rcloneImportPreview != nil &&
				strings.TrimSpace(a.rcloneImportPreview.Path) != strings.TrimSpace(a.rcloneImportPath)
			importDisabled := a.rcloneImportBusy || a.rcloneImportApplied || a.rcloneImportPreview == nil ||
				a.rcloneImportPreview.Supported == 0 || previewStale
			importBtn := a.glassPrimaryButton(c, "rclone-apply", importLabel, theme.IconDownload, true).
				Disabled(importDisabled)
			if importBtn.Clicked() && !importDisabled {
				a.submitRcloneImport()
			}
		})
	})
}

func (a *App) viewRcloneImportPreview(c *ui.Context, preview engine.RcloneImportPreview) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, a.tf("rclone.summary", preview.Supported, preview.Skipped)).
			FontSize(12).FontWeight(500).TextColor(p.TextSecondary)
		if len(preview.Items) == 0 {
			ui.Text(c, a.t("rclone.no_remotes")).FontSize(11.5).TextColor(p.TextMuted)
			return
		}
		ui.Scroll(c).FillWidth().MaxHeight(270).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, item := range preview.Items {
					a.viewRclonePreviewRow(c, item)
				}
			})
		})
	})
}

func (a *App) viewRclonePreviewRow(c *ui.Context, item engine.RcloneImportItem) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(3).Padding(8, 10).Radius(8).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, item.Name).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
			a.viewRcloneBackendBadge(c, item.Backend, item.Protocol)
			ui.Spacer(c)
			status := a.t("rclone.ready")
			color := p.AccentSuccess
			if !item.Supported {
				status = a.t("rclone.skipped_badge")
				color = p.TextMuted
			}
			ui.Text(c, status).FontSize(10.5).FontWeight(500).TextColor(color).SingleLine()
		})
		if item.Address != "" {
			ui.Text(c, item.Address).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}
		if !item.Supported && item.Reason != "" {
			ui.Text(c, a.rcloneReasonText(item.Reason, item.Detail)).
				FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		}
	})
}

func (a *App) viewRcloneImportResults(c *ui.Context, result engine.RcloneImportResult) {
	p := a.palette
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, a.t("rclone.result_title")).FontSize(12).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.tf("rclone.import_summary", result.Imported, result.Failed, result.Skipped)).
			FontSize(11.5).TextColor(p.TextMuted)
		ui.Scroll(c).FillWidth().MaxHeight(270).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, item := range result.Items {
					row := ui.Column(c).FillWidth().Gap(3).Padding(8, 10).Radius(8).
						Background(p.BgCanvas).Border(1, p.BorderSubtle)
					row.Children(func() {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
							ui.Text(c, item.Name).FontSize(12).FontWeight(500).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
							a.viewRcloneBackendBadge(c, item.Backend, item.Protocol)
							if item.SessionOnly {
								ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
									ui.Text(c, a.t("rclone.session_only")).FontSize(9.5).TextColor(p.TextMuted).SingleLine()
								})
							}
							ui.Spacer(c)
							label := a.t("rclone.status_skipped")
							color := p.TextMuted
							switch item.Status {
							case "imported":
								label = a.t("rclone.status_imported")
								color = p.AccentSuccess
							case "failed":
								label = a.t("rclone.status_failed")
								color = p.AccentDanger
							}
							ui.Text(c, label).FontSize(10.5).FontWeight(500).TextColor(color).SingleLine()
						})
						if item.Address != "" {
							ui.Text(c, item.Address).FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
						}
						switch item.Status {
						case "failed":
							if item.Error != "" {
								ui.Text(c, item.Error).FontSize(10.5).TextColor(p.AccentDanger).SingleLine().TruncateMiddle()
							}
						case "skipped":
							if item.Reason != "" {
								ui.Text(c, a.rcloneReasonText(item.Reason, item.Detail)).
									FontSize(10.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
							}
						}
					})
				}
			})
		})
	})
}

func (a *App) viewRcloneBackendBadge(c *ui.Context, backend, protocol string) {
	p := a.palette
	label := strings.ToUpper(strings.TrimSpace(protocol))
	switch strings.ToLower(strings.TrimSpace(backend)) {
	case "s3":
		label = "S3"
	case "sftp":
		label = "SFTP"
	case "smb":
		label = "SMB"
	case "webdav":
		label = "WebDAV"
	default:
		if label == "" {
			label = strings.ToUpper(strings.TrimSpace(backend))
		}
	}
	if label == "" {
		return
	}
	ui.Box(c).Padding(1, 5).Radius(4).Background(p.BgKbd).Children(func() {
		ui.Text(c, label).FontSize(9.5).TextColor(p.TextMuted).SingleLine()
	})
}

func (a *App) rcloneReasonText(reason, detail string) string {
	switch reason {
	case rcloneconf.ReasonUnsupportedType:
		return a.tf("rclone.reason_unsupported_type", detail)
	case rcloneconf.ReasonUnsupportedProvider:
		return a.tf("rclone.reason_unsupported_provider", detail)
	case rcloneconf.ReasonMissingType:
		return a.t("rclone.reason_missing_type")
	case rcloneconf.ReasonMissingField:
		return a.tf("rclone.reason_missing_field", detail)
	case rcloneconf.ReasonInvalidValue:
		return a.tf("rclone.reason_invalid_value", detail)
	case rcloneconf.ReasonDuplicate:
		return a.tf("rclone.reason_duplicate", detail)
	default:
		if detail != "" {
			return a.tf("rclone.reason_unknown", detail)
		}
		return a.t("rclone.skipped_badge")
	}
}
