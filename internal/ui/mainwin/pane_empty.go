package mainwin

import (
	"strings"

	"github.com/11ucas/sonar/internal/appresources"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// paneEmptySpec describes the icon + copy fallback shown when a file pane has
// nothing to list. Each virtual view gets its own icon and wording so the empty
// state explains what the user can do next.
type paneEmptySpec struct {
	icon  *ui.SVG
	title string
	hint  string
}

func (a *App) paneEmptySpecFor(t *Tab) paneEmptySpec {
	filtered := t != nil && strings.TrimSpace(t.FilterText) != ""
	switch {
	case t != nil && t.recentView():
		if filtered {
			return paneEmptySpec{icon: theme.IconSearch, title: a.t("recent.no_matches"), hint: a.t("pane.filter_empty_hint")}
		}
		return paneEmptySpec{icon: theme.IconClock, title: a.t("recent.empty"), hint: a.t("recent.empty_hint")}
	case t != nil && t.appResourceView():
		if filtered {
			return paneEmptySpec{icon: theme.IconSearch, title: a.t("app_resources.no_matches"), hint: a.t("pane.filter_empty_hint")}
		}
		if len(t.AppResourceItems) > 0 {
			switch normalizeAppResourceFilter(t.AppResourceFilter) {
			case appresources.FilterFiles:
				return paneEmptySpec{icon: theme.IconDoc, title: a.t("app_resources.empty_files"), hint: a.t("app_resources.empty_filter_hint")}
			case appresources.FilterImages:
				return paneEmptySpec{icon: theme.IconImage, title: a.t("app_resources.empty_images"), hint: a.t("app_resources.empty_filter_hint")}
			case appresources.FilterVideos:
				return paneEmptySpec{icon: theme.IconPlay, title: a.t("app_resources.empty_videos"), hint: a.t("app_resources.empty_filter_hint")}
			}
		}
		return paneEmptySpec{icon: theme.IconChat, title: a.t("app_resources.empty"), hint: a.t("app_resources.empty_hint")}
	case t != nil && t.spaceView():
		if filtered {
			return paneEmptySpec{icon: theme.IconSearch, title: a.t("space.no_matches"), hint: a.t("pane.filter_empty_hint")}
		}
		return paneEmptySpec{icon: theme.IconSpace, title: a.t("space.empty"), hint: a.t("space.empty_hint")}
	case t != nil && t.nativeTagView():
		if filtered {
			return paneEmptySpec{icon: theme.IconSearch, title: a.t("native_tags.no_matches"), hint: a.t("pane.filter_empty_hint")}
		}
		return paneEmptySpec{icon: theme.IconTag, title: a.t("native_tags.empty"), hint: a.t("native_tags.empty_hint")}
	case t != nil && t.directorySearching():
		return paneEmptySpec{icon: theme.IconSearch, title: a.t("pane.no_directory_matches"), hint: a.t("pane.filter_empty_hint")}
	default:
		return paneEmptySpec{icon: theme.IconFolder, title: a.t("pane.empty"), hint: a.t("pane.empty_hint")}
	}
}

func (a *App) viewPaneEmptyState(c *ui.Context, spec paneEmptySpec) {
	p := a.palette
	ui.Column(c.Key("pane-empty-state")).FillWidth().MaxWidth(360).PaddingX(12).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Box(c).Size(56, 56).Radius(16).Background(p.BgSidebar).Border(1, p.BorderSubtle).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, spec.icon).Size(26, 26).TextColor(p.TextMuted)
		})
		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, spec.title).FontSize(14).FontWeight(500).TextColor(p.TextSecondary).TextAlign(ui.Center)
			if spec.hint != "" {
				ui.Text(c, spec.hint).FontSize(12).TextColor(p.TextMuted).TextAlign(ui.Center)
			}
		})
	})
}
