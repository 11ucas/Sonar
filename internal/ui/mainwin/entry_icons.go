package mainwin

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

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
