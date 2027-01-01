package mainwin

import (
	"path"
	"strings"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewGitQuickOpenButton(c *ui.Context, t *Tab) {
	mode := a.GitQuickOpenApp()
	if mode == config.GitQuickOpenOff || t == nil || t.Dir == "" {
		return
	}
	p := a.palette
	icon := theme.IconVSCode
	if mode == config.GitQuickOpenZed {
		icon = theme.IconZed
	}
	label := fileops.EditorDisplayName(mode)
	tip := a.tf("pane.open_git_editor_tip", label)

	btn := ui.Row(c.Key("directory:git-open")).Height(25).PaddingX(8).Gap(5).Radius(6).
		AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).
		Label(tip).Role(ui.RoleButton)
	a.glassTooltip(c, btn, tip)
	targetBg := p.BgSidebar
	targetBorder := p.BorderSubtle
	targetFg := p.TextSecondary
	if btn.Hovered() {
		targetBg = p.BgHover
		targetBorder = p.BorderDefault
		targetFg = p.TextPrimary
	}
	bg := btn.AnimateColor("bg", targetBg, hoverColorAnim)
	border := btn.AnimateColor("border", targetBorder, hoverColorAnim)
	fg := btn.AnimateColor("fg", targetFg, hoverColorAnim)
	btn.Background(bg).Border(1, border).Children(func() {
		ui.Icon(c, icon).Size(13, 13).TextColor(fg)
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
	})
	if btn.Clicked() {
		a.focusPaneForTab(t)
		a.openGitDirInEditor(t.Dir)
	}
}

func (a *App) styleIconButton(c *ui.Context, b ui.Element, icon *ui.SVG, tip string) ui.Element {
	return a.styleToggleIconButton(c, b, icon, tip, false)
}

func (a *App) styleToggleIconButton(c *ui.Context, b ui.Element, icon *ui.SVG, tip string, active bool) ui.Element {
	p := a.palette
	b.Padding(5).Radius(6).Cursor(ui.CursorPointer)
	a.glassTooltip(c, b, tip)
	targetBg := transparentOf(p.BgHover)
	targetCol := p.TextSecondary
	if active {
		targetBg = p.BgActive
		targetCol = p.AccentInfo
	} else if b.Hovered() {
		targetBg = p.BgHover
		targetCol = p.TextPrimary
	}
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(col)
	})
}

func (a *App) navArrowBtn(c *ui.Context, icon *ui.SVG, tip string, enabled bool) ui.Element {
	p := a.palette
	b := ui.Box(c).Padding(3).Radius(5)
	a.glassTooltip(c, b, tip)
	targetBg := transparentOf(p.BgHover)
	targetCol := p.BorderStrong
	if enabled {
		b.Cursor(ui.CursorPointer)
		targetCol = p.TextSecondary
		if b.Hovered() {
			targetBg = p.BgHover
			targetCol = p.TextPrimary
		}
	}
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
	})
}

func (a *App) segBtn(c *ui.Context, group, itemKey, label string, active bool) ui.Element {
	p := a.palette
	b := ui.Box(c.Key("seg:"+group+":"+itemKey)).Padding(2, 9).Radius(5).Cursor(ui.CursorPointer)
	targetFg := p.TextMuted
	targetBg := transparentOf(p.BgHover)
	if active {
		targetFg = p.TextPrimary
	} else if b.Hovered() {
		targetFg = p.TextPrimary
		targetBg = p.BgHover
	}
	fg := b.AnimateColor("fg", targetFg, hoverColorAnim)
	bg := b.AnimateColor("bg", targetBg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	return b.Children(func() {
		if active {
			a.glassLensIndicator(c, group, 5)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg)
	})
}

type crumb struct {
	label string
	path  string
}

func breadcrumbSegments(dir, home string) []crumb {
	if favorites.LooksLikeWindowsPath(dir) || favorites.LooksLikeWindowsPath(home) {
		return windowsBreadcrumbSegments(dir, home)
	}
	clean := path.Clean(strings.ReplaceAll(dir, `\`, "/"))
	cleanHome := ""
	if home != "" {
		cleanHome = path.Clean(strings.ReplaceAll(home, `\`, "/"))
	}
	var out []crumb
	if cleanHome != "" && (clean == cleanHome || strings.HasPrefix(clean, cleanHome+"/")) {
		out = append(out, crumb{label: "~", path: cleanHome})
		rest := strings.TrimPrefix(clean[len(cleanHome):], "/")
		cur := cleanHome
		if rest != "" {
			for _, part := range strings.Split(rest, "/") {
				if part == "" {
					continue
				}
				cur = path.Join(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
		}
		return out
	}
	parts := strings.Split(strings.TrimPrefix(clean, "/"), "/")
	cur := "/"
	out = append(out, crumb{label: "/", path: "/"})
	for _, part := range parts {
		if part == "" {
			continue
		}
		cur = path.Join(cur, part)
		out = append(out, crumb{label: part, path: cur})
	}
	return out
}

func windowsBreadcrumbSegments(dir, home string) []crumb {
	clean := favorites.CleanWindowsPath(dir)
	cleanHome := ""
	if home != "" {
		cleanHome = favorites.CleanWindowsPath(home)
	}
	var out []crumb
	if cleanHome != "" {
		homePrefix := cleanHome
		if !strings.HasSuffix(homePrefix, `\`) {
			homePrefix += `\`
		}
		if strings.EqualFold(clean, cleanHome) {
			return []crumb{{label: "~", path: cleanHome}}
		}
		if len(clean) >= len(homePrefix) && strings.EqualFold(clean[:len(homePrefix)], homePrefix) {
			out = append(out, crumb{label: "~", path: cleanHome})
			rest := clean[len(homePrefix):]
			cur := cleanHome
			for _, part := range strings.Split(rest, `\`) {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
			return out
		}
	}
	if strings.HasPrefix(clean, `\\`) {
		parts := strings.Split(strings.TrimPrefix(clean, `\\`), `\`)
		if len(parts) >= 2 {
			root := `\\` + parts[0] + `\` + parts[1]
			out = append(out, crumb{label: root, path: root})
			cur := root
			for _, part := range parts[2:] {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
			return out
		}
	}
	if len(clean) >= 2 && clean[1] == ':' {
		root := clean[:2] + `\`
		out = append(out, crumb{label: root, path: root})
		rest := strings.TrimPrefix(clean[2:], `\`)
		cur := root
		if rest != "" {
			for _, part := range strings.Split(rest, `\`) {
				if part == "" {
					continue
				}
				cur = joinWindowsPath(cur, part)
				out = append(out, crumb{label: part, path: cur})
			}
		}
		return out
	}
	if clean == "" {
		return nil
	}
	return []crumb{{label: clean, path: clean}}
}
