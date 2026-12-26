package mainwin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/mountcli"
	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// MountSettingsStatus returns the cached native dependency status, detecting it
// on first use.
func (a *App) MountSettingsStatus() mountdep.Status {
	if !a.mountSettingsChecked {
		a.refreshMountSettings()
	}
	return a.mountSettingsStatus
}

// SetMountDetectProvider overrides platform dependency detection (tests).
func (a *App) SetMountDetectProvider(fn func(context.Context) mountdep.Status) {
	a.mountDetectFn = fn
	a.mountSettingsChecked = false
}

// SetMountInstallHandler overrides the official dependency install launcher (tests).
func (a *App) SetMountInstallHandler(fn func(context.Context) error) {
	a.mountInstallFn = fn
}

// SetMountUnmountAllHandler overrides unmounting active mounts (tests).
func (a *App) SetMountUnmountAllHandler(fn func(context.Context) error) {
	a.mountUnmountAllFn = fn
}

func (a *App) detectMountSettings() mountdep.Status {
	if a.mountDetectFn != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		return a.mountDetectFn(ctx)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return mountdep.Detect(ctx)
}

func (a *App) refreshMountSettings() {
	a.mountSettingsStatus = a.detectMountSettings()
	a.mountSettingsChecked = true
}

func (a *App) unmountAllMounts(ctx context.Context) error {
	if a.mountUnmountAllFn != nil {
		return a.mountUnmountAllFn(ctx)
	}
	return mountcli.UnmountAll(ctx, mountcli.DefaultDeps())
}

// SetMountEnabled applies the user's master switch. Enabling with a missing
// Windows dependency opens the official WinFsp guide instead of enabling;
// disabling unmounts all active Sonar mounts before turning the switch off.
func (a *App) SetMountEnabled(enabled bool) error {
	if a.eng == nil || a.eng.Config == nil {
		return errors.New("engine is unavailable")
	}
	status := a.MountSettingsStatus()
	if enabled && !status.Ready {
		if status.Platform == "windows" {
			a.mountGuideOpen = true
			a.mountSettingsFeedback = ""
			a.mountSettingsFeedbackErr = false
			return nil
		}
		msg := strings.TrimSpace(status.Action)
		if msg == "" {
			msg = strings.TrimSpace(status.Detail)
		}
		if msg == "" {
			msg = a.t("settings.mount_install_before_enable")
		}
		a.mountSettingsFeedback = msg
		a.mountSettingsFeedbackErr = true
		return errors.New(msg)
	}
	if !enabled {
		if err := a.unmountAllMounts(context.Background()); err != nil {
			msg := a.tf("settings.mount_unmount_failed", err.Error())
			a.mountSettingsFeedback = msg
			a.mountSettingsFeedbackErr = true
			return err
		}
	}
	a.eng.Config.Mount.Enabled = enabled
	a.mountGuideOpen = false
	a.saveConfigAsync()
	a.notifyPrefsChanged()
	a.mountSettingsFeedback = a.t("settings.mount_saved")
	a.mountSettingsFeedbackErr = false
	return nil
}

func (a *App) startMountDependencyInstall() {
	if a.mountInstallFn != nil {
		if err := a.mountInstallFn(context.Background()); err != nil {
			a.mountSettingsFeedback = a.tf("settings.mount_install_failed", err.Error())
			a.mountSettingsFeedbackErr = true
			return
		}
		a.mountSettingsFeedback = a.t("settings.mount_install_started")
		a.mountSettingsFeedbackErr = false
		return
	}
	status := a.MountSettingsStatus()
	switch status.Platform {
	case "windows":
		a.openExternalURL(mountdep.WinFspDownloadURL)
		a.mountSettingsFeedback = a.t("settings.mount_install_started")
		a.mountSettingsFeedbackErr = false
	default:
		a.mountSettingsFeedback = a.t("settings.mount_install_before_enable")
		a.mountSettingsFeedbackErr = true
	}
}

func (a *App) recheckMountDependency() {
	a.refreshMountSettings()
	if a.mountGuideOpen && a.mountSettingsStatus.Ready {
		_ = a.SetMountEnabled(true)
		return
	}
	if !a.mountSettingsStatus.Ready {
		msg := strings.TrimSpace(a.mountSettingsStatus.Detail)
		if msg == "" {
			msg = a.t("settings.mount_install_before_enable")
		}
		a.mountSettingsFeedback = msg
		a.mountSettingsFeedbackErr = true
	}
}

func (a *App) viewSettingsMount(c *ui.Context) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	status := a.MountSettingsStatus()
	cfg := a.eng.Config
	p := a.palette

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(6, 28, 22, 28).Gap(14).Children(func() {
			// Master switch card.
			a.settingsCard(c).Children(func() {
				ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, a.t("settings.mount_title")).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
						label := a.t("settings.mount_status_disabled")
						fg, bg := p.TextMuted, p.BgKbd
						if cfg.Mount.Enabled {
							label = a.t("settings.mount_status_enabled")
							fg, bg = p.AccentSuccess, p.AccentSuccess.Alpha(0.12)
						}
						ui.Row(c).Padding(3, 8).Radius(99).Background(bg).AlignItems(ui.Center).Gap(5).Children(func() {
							ui.Box(c).Size(5, 5).Radius(99).Background(fg)
							ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
						})
					})
					ui.Text(c, a.t("settings.mount_desc")).FontSize(11.5).TextColor(p.TextMuted)
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, a.t("settings.mount_enable")).FontSize(13).FontWeight(500).TextColor(p.TextPrimary)
							ui.Text(c, a.t("settings.mount_enable_desc")).FontSize(11.5).TextColor(p.TextMuted)
						})
						if next, changed := a.viewSwitch(c, "switch:mount-enabled", a.t("settings.mount_enable"), cfg.Mount.Enabled); changed {
							_ = a.SetMountEnabled(next)
						}
					})
					if strings.TrimSpace(a.mountSettingsFeedback) != "" {
						color := p.AccentSuccess
						if a.mountSettingsFeedbackErr {
							color = p.AccentDanger
						}
						ui.Text(c, a.mountSettingsFeedback).FontSize(11.5).TextColor(color)
					}
				})
				a.settingsCardDivider(c)
				ui.Row(c).FillWidth().Padding(11, 16).Gap(8).Children(func() {
					ui.Text(c, a.t("settings.mount_scope_note")).FontSize(11).TextColor(p.TextMuted)
				})
			})

			// Native dependency status card.
			a.settingsCard(c.Key("mount-dependency-card")).Children(func() {
				ui.Column(c).FillWidth().Padding(14, 16).Gap(10).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Text(c, a.t("settings.mount_dependency_title")).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
						badge := a.t("settings.mount_not_ready")
						fg, bg := p.AccentDanger, p.AccentDanger.Alpha(0.12)
						switch {
						case !status.Supported:
							badge = a.t("settings.mount_unsupported")
							fg, bg = p.TextMuted, p.BgKbd
						case status.Ready:
							badge = a.t("settings.mount_ready")
							fg, bg = p.AccentSuccess, p.AccentSuccess.Alpha(0.12)
						}
						ui.Row(c).Padding(3, 8).Radius(99).Background(bg).AlignItems(ui.Center).Gap(5).Children(func() {
							ui.Box(c).Size(5, 5).Radius(99).Background(fg)
							ui.Text(c, badge).FontSize(10).FontWeight(500).TextColor(fg).SingleLine()
						})
					})
					meta := status.Component
					if status.Version != "" {
						meta += " " + status.Version
					}
					if status.Platform != "" {
						meta = status.Platform + " · " + meta
					}
					ui.Text(c, meta).FontSize(11.5).TextColor(p.TextSecondary)
					if status.Detail != "" {
						ui.Text(c, status.Detail).FontSize(11.5).TextColor(p.TextPrimary)
					}
					if status.Action != "" && !status.Ready {
						ui.Text(c, status.Action).FontSize(11).TextColor(p.TextMuted)
					}
					ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(8).Children(func() {
						if !status.Ready && status.Platform == "windows" {
							install := a.glassButton(c, "mount-install-winfsp", a.t("settings.mount_install_winfsp"), glassControlAccent, theme.IconExternal, false)
							if install.Clicked() {
								a.mountGuideOpen = true
							}
						}
						if !status.Ready {
							recheck := a.glassButton(c, "mount-recheck", a.t("settings.mount_recheck"), glassControlNeutral, theme.IconRefresh, false)
							if recheck.Clicked() {
								a.recheckMountDependency()
							}
						}
					})
				})
			})
		})
	})
}

func (a *App) viewMountWinFspGuideModal(c *ui.Context) {
	p := a.palette
	ui.Box(c.Key("mount-guide")).Width(460).Background(p.BgElevated).Children(func() {
		ui.Column(c).FillWidth().Padding(28, 26, 22, 26).Gap(14).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Icon(c, theme.IconHardDrive).Size(18, 18).TextColor(p.TextSecondary)
				ui.Text(c, a.t("settings.mount_guide_title")).FontSize(16).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
			})
			ui.Text(c, a.t("settings.mount_guide_desc")).FontSize(12).TextColor(p.TextSecondary)
			ui.Text(c, a.t("settings.mount_guide_license")).FontSize(10.5).TextColor(p.TextMuted)
			if strings.TrimSpace(a.mountSettingsFeedback) != "" {
				color := p.AccentSuccess
				if a.mountSettingsFeedbackErr {
					color = p.AccentDanger
				}
				ui.Text(c, a.mountSettingsFeedback).FontSize(11.5).TextColor(color)
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(10).Children(func() {
				install := a.glassButton(c, "mount-guide-install", a.t("settings.mount_guide_install"), glassControlAccent, theme.IconExternal, false)
				if install.Clicked() {
					a.startMountDependencyInstall()
				}
				recheck := a.glassButton(c, "mount-guide-recheck", a.t("settings.mount_guide_recheck"), glassControlNeutral, theme.IconRefresh, false)
				if recheck.Clicked() {
					a.recheckMountDependency()
				}
				cancel := a.glassButton(c, "mount-guide-cancel", a.t("settings.mount_guide_cancel"), glassControlNeutral, nil, false)
				if cancel.Clicked() {
					a.mountGuideOpen = false
				}
			})
		})
	})
}
