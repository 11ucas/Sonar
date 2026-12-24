package mainwin

import (
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/favorites"
	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

func (a *App) viewFileListMetaHeaders(c *ui.Context, t *Tab, cols fileListColumns) {
	if cols.Size && a.sortHeaderBtn(c, t, a.t("pane.col_size"), SortSize, ui.End).Width(fileListSizeColumnWidth).Shrink(0).Clicked() {
		a.toggleSortForTab(t, SortSize)
	}
	if cols.Added {
		addedLabel := a.t("pane.col_added")
		if a.isTrashDirListing(t) {
			addedLabel = a.t("pane.col_deleted")
		}
		if a.sortHeaderBtn(c, t, addedLabel, SortAdded, ui.End).Width(fileListAddedColumnWidth).Shrink(0).Clicked() {
			a.toggleSortForTab(t, SortAdded)
		}
	}
}

func (a *App) viewFileListMetaCells(c *ui.Context, ent provider.Entry, cols fileListColumns) {
	metaCol := a.entryMetaColor(ent)
	if cols.Size {
		sizeTxt := "--"
		if size, ok := a.entryDisplaySize(ent); ok {
			sizeTxt = formatSize(size)
		}
		ui.Text(c, sizeTxt).FontSize(12).TextColor(metaCol).Width(fileListSizeColumnWidth).Shrink(0).TextAlign(ui.End)
	}
	if cols.Added {
		a.viewAddedTime(c, ent)
	}
}

func (a *App) viewAddedTime(c *ui.Context, ent provider.Entry) {
	ts := ent.AddedTime
	if ent.TrashManaged && !ent.TrashDeletedAt.IsZero() {
		ts = ent.TrashDeletedAt
	}
	ui.Text(c, a.tr.CalendarTime(ts, time.Now())).FontSize(12).TextColor(a.entryMetaColor(ent)).Width(fileListAddedColumnWidth).Shrink(0).TextAlign(ui.End)
}

func (a *App) sortHeaderBtn(c *ui.Context, t *Tab, label string, field SortField, align ui.Align) ui.Element {
	p := a.palette
	txt := label
	targetCol := p.TextMuted
	sortField, sortDesc := a.folderSortForTab(t)
	if sortField == field {
		targetCol = p.TextSecondary
		if sortDesc {
			txt = label + " ↓"
		} else {
			txt = label + " ↑"
		}
	}
	b := ui.Box(c).Cursor(ui.CursorPointer)
	if b.Hovered() {
		targetCol = p.TextPrimary
	}
	col := b.AnimateColor("fg", targetCol, hoverColorAnim)
	return b.Children(func() {
		ui.Text(c, txt).FontSize(11.5).TextColor(col).TextAlign(align).FillWidth()
	})
}

func (a *App) kvRow(c *ui.Context, k, v string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, k).FontSize(12).TextColor(a.palette.TextMuted).Width(68)
		ui.Text(c, v).FontSize(12).TextColor(a.palette.TextSecondary).Grow(1)
	})
}

func (a *App) iconBtn(c *ui.Context, icon *ui.SVG, tip string) ui.Element {
	b := a.glassCircleButton(c, nil, tip, icon, topbarControlSize, 15, false)
	a.glassTooltip(c, b, tip)
	return b
}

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

func (a *App) viewFileIcon(c *ui.Context, ent provider.Entry, displaySize float32, pixelSize int) {
	if a.usesNativeFileIcon(ent) {
		if asset := a.thumbs.GetFileIcon(ent.Path, ent.ModTime.UnixNano(), pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	if a.usesRemoteAppIcon(ent) {
		if asset := a.thumbs.GetRemoteFileIcon(ent.HostID, ent.Path, ent.ModTime.UnixNano(), pixelSize, a.win == nil); asset != nil && asset.Bitmap != nil {
			ui.Image(c, asset.Bitmap).Size(displaySize, displaySize).Fit(ui.Contain).Shrink(0)
			return
		}
	}
	fallbackSize := min(displaySize, 30)
	ui.Box(c).Size(displaySize, displaySize).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Image(c, entryIcon(ent)).Size(fallbackSize, fallbackSize)
	})
}

const hiddenEntryIconOpacity float32 = 0.52

func (a *App) entryNameColor(ent provider.Entry) ui.Color {
	if ent.IsHidden {
		return a.palette.TextPrimary.Alpha(0.55)
	}
	return a.palette.TextPrimary
}

func (a *App) entryMetaColor(ent provider.Entry) ui.Color {
	if ent.IsHidden {
		return a.palette.TextMuted.Alpha(0.75)
	}
	return a.palette.TextMuted
}

func (a *App) viewEntryRowIcon(c *ui.Context, ent provider.Entry) {
	if ent.HostID == provider.LocalHostID && !ent.IsDir && !ent.IsCloudOnly() && IsRasterImageExt(entryIconExtension(ent)) {
		if asset := a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 96, a.win == nil); asset != nil && asset.Bitmap != nil {
			img := ui.Image(c, asset.Bitmap).Size(20, 20).Fit(ui.Cover).Radius(4).Shrink(0)
			if ent.IsHidden {
				img.Opacity(hiddenEntryIconOpacity)
			}
		} else {
			box := ui.Box(c).Size(20, 20).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
			if ent.IsHidden {
				box.Opacity(hiddenEntryIconOpacity)
			}
			box.Children(func() {
				a.viewFileIcon(c, ent, 15, 64)
			})
		}
		return
	}
	if ent.IsHidden {
		ui.Box(c).Shrink(0).Opacity(hiddenEntryIconOpacity).Children(func() {
			a.viewFileIcon(c, ent, 15, 64)
		})
		return
	}
	a.viewFileIcon(c, ent, 15, 64)
}

func entryIconExtension(ent provider.Entry) string {
	ext := ent.Ext
	if ext == "" {
		ext = filepath.Ext(ent.Name)
	}
	return strings.ToLower(ext)
}

func entryIcon(ent provider.Entry) *ui.SVG {
	if isMacAppBundle(ent) {
		return theme.FileApp
	}
	if ent.IsDir {
		return theme.FileFolder
	}
	switch entryIconExtension(ent) {
	case ".txt", ".md", ".markdown", ".rtf", ".doc", ".docx", ".odt", ".pages", ".log":
		return theme.FileText
	case ".pdf":
		return theme.FilePDF
	case ".csv", ".tsv", ".xls", ".xlsx", ".xlsm", ".ods", ".numbers":
		return theme.FileSheet
	case ".ppt", ".pptx", ".odp", ".key":
		return theme.FileSlides
	case ".go", ".rs", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".py", ".sh", ".bash", ".zsh", ".c", ".h", ".cpp", ".cs", ".java", ".kt", ".swift", ".rb", ".php", ".html", ".css", ".scss", ".sql", ".vue", ".svelte", ".lua":
		return theme.FileCode
	case ".json", ".jsonc", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".env", ".xml", ".plist":
		return theme.FileConfig
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".tif", ".tiff", ".heic", ".heif", ".avif", ".ico":
		return theme.FileImage
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".mpeg", ".mpg", ".wmv":
		return theme.FileVideo
	case ".mp3", ".wav", ".flac", ".aac", ".m4a", ".ogg", ".opus", ".aiff", ".wma":
		return theme.FileAudio
	case ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".bz2", ".xz", ".tbz", ".tbz2", ".txz", ".zst":
		return theme.FileArchive
	case ".app", ".exe", ".msi", ".lnk", ".desktop", ".appimage", ".dmg", ".pkg", ".deb", ".rpm":
		return theme.FileApp
	default:
		return theme.FileGeneric
	}
}

func formatCompactCount(n int) string {
	if n < 1000 {
		return fmt.Sprint(n)
	}
	units := []struct {
		div    float64
		suffix string
	}{
		{1_000, "K"},
		{1_000_000, "M"},
		{1_000_000_000, "B"},
	}
	v := float64(n)
	for i, u := range units {
		scaled := v / u.div
		if scaled >= 999.5 && i < len(units)-1 {
			continue
		}
		if scaled >= 100 {
			return fmt.Sprintf("%.0f%s", math.Round(scaled), u.suffix)
		}
		s := fmt.Sprintf("%.1f", math.Round(scaled*10)/10)
		s = strings.TrimSuffix(s, ".0")
		return s + u.suffix
	}
	return fmt.Sprintf("%.0fB", math.Round(v/1_000_000_000))
}

func formatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
	}
}
