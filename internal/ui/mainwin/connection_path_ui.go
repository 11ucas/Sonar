package mainwin

import (
	"time"

	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

func (a *App) connectionPathReasonLabel(reason string) string {
	switch reason {
	case provider.ConnectionPathHostUnavailable:
		return a.t("settings.path_reason_host_unavailable")
	case provider.ConnectionPathLegacyHost:
		return a.t("settings.path_reason_legacy_host")
	case provider.ConnectionPathFallback:
		return a.t("settings.path_reason_fallback")
	case provider.ConnectionPathProbing:
		return a.t("settings.path_reason_probing")
	default:
		return a.t("settings.path_reason_not_same_lan")
	}
}

func (a *App) connectionPathTooltip(path provider.ConnectionPath) string {
	if path.Mode == provider.ConnectionPathLAN {
		address := path.Address
		if address == "" {
			address = "LAN"
		}
		return a.tf("settings.path_lan_tip", address)
	}
	return a.tf("settings.path_relay_tip", a.connectionPathReasonLabel(path.Reason))
}

// viewConnectionPathBadge renders the persistent LAN/relay transport pill for
// Sonar Connect hosts. Local, SSH and S3 hosts carry an empty Mode and render nothing.
func (a *App) viewConnectionPathBadge(c *ui.Context, path provider.ConnectionPath) {
	if path.Mode == "" {
		return
	}
	p := a.palette
	label := a.t("settings.path_relay")
	fg := p.AccentWarning
	bg := p.AccentWarning.Alpha(0.12)
	if path.Mode == provider.ConnectionPathLAN {
		label = a.t("settings.path_lan")
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	}
	badge := ui.Box(c).Padding(1, 5).Radius(4).Background(bg).Role(ui.RoleText).Children(func() {
		ui.Text(c, label).FontSize(9.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	a.glassTooltip(c, badge, a.connectionPathTooltip(path))
}

func (a *App) connectPeerActivity(fingerprint string) (daemon.PeerActivity, bool) {
	for _, activity := range a.connectPeerActivities {
		if activity.Fingerprint == fingerprint {
			return activity, true
		}
	}
	return daemon.PeerActivity{}, false
}

func connectPeerPath(activity daemon.PeerActivity, ok bool, now time.Time) provider.ConnectionPath {
	if !ok || now.Sub(activity.LastSeenAt) > 30*time.Second {
		return provider.ConnectionPath{}
	}
	if activity.Listener == daemon.ListenerLAN {
		return provider.ConnectionPath{Mode: provider.ConnectionPathLAN, Address: activity.RemoteAddr}
	}
	return provider.ConnectionPath{Mode: provider.ConnectionPathRelay}
}

func (a *App) viewConnectPeerPathBadge(c *ui.Context, fingerprint string) {
	p := a.palette
	activity, ok := a.connectPeerActivity(fingerprint)
	path := connectPeerPath(activity, ok, time.Now())
	label := a.t("settings.connect_peer_offline")
	fg := p.TextMuted
	bg := p.BgKbd
	switch path.Mode {
	case provider.ConnectionPathLAN:
		label = a.t("settings.connect_peer_lan")
		fg = p.AccentSuccess
		bg = p.AccentSuccess.Alpha(0.12)
	case provider.ConnectionPathRelay:
		label = a.t("settings.connect_peer_relay")
		fg = p.AccentWarning
		bg = p.AccentWarning.Alpha(0.12)
	}
	badge := ui.Box(c).Padding(1, 5).Radius(4).Background(bg).Role(ui.RoleText).Children(func() {
		ui.Text(c, label).FontSize(9.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	if path.Mode != "" {
		a.glassTooltip(c, badge, a.connectionPathTooltip(path))
	}
}
