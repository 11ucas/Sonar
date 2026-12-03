package mainwin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

// FileInspectInfo holds OS-level details for the right-pane General & Permissions inspector.
type FileInspectInfo struct {
	Path      string
	ParentDir string
	Ext       string
	Mode      os.FileMode
	HasMode   bool
	Owner     string
	Group     string
}

func (a *App) loadFileInspectInfo(ent provider.Entry) {
	if ent.Path == "" {
		a.inspectInfo = FileInspectInfo{}
		return
	}
	fi := FileInspectInfo{
		Path:      ent.Path,
		ParentDir: filepath.Dir(ent.Path),
		Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
	}
	if ent.HostID == provider.LocalHostID {
		if st, err := os.Stat(ent.Path); err == nil {
			fi.Mode = st.Mode().Perm()
			fi.HasMode = true
			fi.Owner, fi.Group = lookupFileOwnerGroup(st)
		}
	}
	a.inspectInfo = fi
}

func (a *App) togglePermissionBit(bit os.FileMode) {
	if !a.inspectInfo.HasMode || a.inspectInfo.Path == "" {
		return
	}
	newMode := a.inspectInfo.Mode ^ bit
	if err := os.Chmod(a.inspectInfo.Path, newMode); err != nil {
		a.statusNote = "chmod failed: " + err.Error()
		return
	}
	a.inspectInfo.Mode = newMode
	a.statusNote = fmt.Sprintf("Permissions updated to %03o", uint32(newMode))
}

func (a *App) viewNativeImageInspector(c *ui.Context, ent provider.Entry) {
	p := a.palette
	syncLoad := a.win == nil
	var asset *ImageAsset
	if ent.HostID == provider.LocalHostID && IsRasterImageExt(ent.Ext) {
		asset = a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 1024, syncLoad)
	}

	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(14, 16, 20, 16).Gap(14).Children(func() {
			// 1. Hero Rounded Native Image Preview
			hero := ui.Box(c).FillWidth().Height(228).Radius(10).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Clip()
			if a.wv != nil {
				hero.Cursor(ui.CursorPointer).Tooltip("Click to open interactive Zoom / Pan view")
			}
			hero.Children(func() {
				if asset != nil && asset.Bitmap != nil {
					ui.Image(c, asset.Bitmap).Fill().Fit(ui.Contain).Radius(9)
				} else {
					ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Icon(c, entryIcon(ent)).Size(32, 32).TextColor(p.TextMuted)
						ui.Text(c, "Loading preview...").FontSize(11.5).TextColor(p.TextMuted)
					})
				}
			})
			if hero.Clicked() && a.wv != nil {
				a.imageZoomWebView = true
			}

			// 2. Title & Format/Resolution Subtitle
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Text(c, ent.Name).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				sub := imageSubtitle(ent, asset)
				ui.Text(c, sub).FontSize(12).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
			})

			// 3. Collapsible General Section
			a.inspectorSectionHeader(c, "General", &a.inspectGeneralOpen)
			if a.inspectGeneralOpen {
				ui.Column(c).FillWidth().Gap(7).Children(func() {
					dispParent := a.inspectInfo.ParentDir
					if a.homeDir != "" && strings.HasPrefix(dispParent, a.homeDir) {
						dispParent = "~" + dispParent[len(a.homeDir):]
					}
					a.inspectorKV(c, "Path", dispParent)
					if asset != nil && asset.OrigWidth > 0 && asset.OrigHeight > 0 {
						mp := float64(asset.OrigWidth*asset.OrigHeight) / 1_000_000.0
						dim := fmt.Sprintf("%d × %d px", asset.OrigWidth, asset.OrigHeight)
						if mp >= 0.1 {
							dim = fmt.Sprintf("%d × %d px (%.1f MP)", asset.OrigWidth, asset.OrigHeight, mp)
						}
						a.inspectorKV(c, "Dimensions", dim)
					}
					a.inspectorKV(c, "Size", fmt.Sprintf("%s (%s bytes)", formatSize(ent.Size), formatCommas(ent.Size)))
					a.inspectorKV(c, "Modified", ent.ModTime.Format("2006-01-02, 15:04"))
					if a.inspectInfo.Ext != "" {
						a.inspectorKV(c, "Extension", a.inspectInfo.Ext)
					}
					a.inspectorKV(c, "Type", ent.MimeType)
				})
			}

			// Divider
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			// 4. Collapsible Permissions Section (Owner/Group/Others R/W/X + Octal)
			if a.inspectInfo.HasMode {
				a.inspectorSectionHeader(c, "Permissions", &a.inspectPermsOpen)
				if a.inspectPermsOpen {
					a.viewPermissionsMatrix(c)
				}
			}
		})
	})
}

func (a *App) inspectorSectionHeader(c *ui.Context, title string, open *bool) {
	p := a.palette
	chevron := "▾"
	if !*open {
		chevron = "▸"
	}
	hdr := ui.Row(c).FillWidth().PaddingY(2).AlignItems(ui.Center).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).Grow(1)
		ui.Text(c, chevron).FontSize(12).TextColor(p.TextMuted)
	})
	if hdr.Clicked() {
		*open = !*open
	}
}

func (a *App) inspectorKV(c *ui.Context, label, value string) {
	p := a.palette
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(p.TextMuted).Width(78)
		ui.Text(c, value).FontSize(12).TextColor(p.TextPrimary).SingleLine().TruncateStart().TextAlign(ui.End).Grow(1)
	})
}

func (a *App) viewPermissionsMatrix(c *ui.Context) {
	p := a.palette
	mode := a.inspectInfo.Mode

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		// R / W / X column labels
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			ui.Text(c, "R").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
			ui.Text(c, "W").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
			ui.Text(c, "X").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
		})

		rows := []struct {
			label string
			r, w, x os.FileMode
		}{
			{"Owner", 0o400, 0o200, 0o100},
			{"Group", 0o040, 0o020, 0o010},
			{"Others", 0o004, 0o002, 0o001},
		}
		for _, row := range rows {
			rBit, wBit, xBit := row.r, row.w, row.x
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, row.label).FontSize(12).TextColor(p.TextSecondary).Grow(1)
				a.permCheckCell(c, mode&rBit != 0, func() { a.togglePermissionBit(rBit) })
				a.permCheckCell(c, mode&wBit != 0, func() { a.togglePermissionBit(wBit) })
				a.permCheckCell(c, mode&xBit != 0, func() { a.togglePermissionBit(xBit) })
			})
		}

		// Octal + symbolic row
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).PaddingTop(4).Children(func() {
			ui.Text(c, "Octal").FontSize(12).TextColor(p.TextMuted).Grow(1)
			ui.Text(c, formatPermSymbolic(mode)).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextSecondary)
			ui.Box(c).Padding(2, 7).Radius(5).Background(p.BgActive).Border(1, p.BorderDefault).Children(func() {
				ui.Text(c, fmt.Sprintf("%03o", uint32(mode&0o777))).Font("DejaVu Sans Mono").FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary)
			})
		})

		if a.inspectInfo.Owner != "" {
			a.inspectorKV(c, "Owner", a.inspectInfo.Owner)
		}
		if a.inspectInfo.Group != "" {
			a.inspectorKV(c, "Group", a.inspectInfo.Group)
		}
	})
}

func (a *App) permCheckCell(c *ui.Context, checked bool, onToggle func()) {
	p := a.palette
	ui.Box(c).Width(24).AlignItems(ui.Center).Children(func() {
		chk := ui.Box(c).Size(16, 16).Radius(4).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
		if checked {
			chk.Background(p.TextPrimary).Children(func() {
				ui.Text(c, "✓").FontSize(11).FontWeight(700).TextColor(p.BgCanvas)
			})
		} else {
			chk.Background(p.BgInput).Border(1, p.BorderDefault)
		}
		if chk.Clicked() {
			onToggle()
		}
	})
}

func imageSubtitle(ent provider.Entry, asset *ImageAsset) string {
	kind := "Image"
	if asset != nil && asset.Format != "" {
		kind = asset.Format + " image"
	} else if ext := strings.ToUpper(strings.TrimPrefix(ent.Ext, ".")); ext != "" {
		kind = ext + " image"
	}
	parts := []string{kind}
	if asset != nil && asset.OrigWidth > 0 && asset.OrigHeight > 0 {
		parts = append(parts, fmt.Sprintf("%d × %d", asset.OrigWidth, asset.OrigHeight))
	}
	parts = append(parts, formatSize(ent.Size))
	return strings.Join(parts, " · ")
}

func formatPermSymbolic(m os.FileMode) string {
	chars := [9]byte{'-', '-', '-', '-', '-', '-', '-', '-', '-'}
	bits := [9]os.FileMode{0o400, 0o200, 0o100, 0o040, 0o020, 0o010, 0o004, 0o002, 0o001}
	sym := [9]byte{'r', 'w', 'x', 'r', 'w', 'x', 'r', 'w', 'x'}
	for i, b := range bits {
		if m&b != 0 {
			chars[i] = sym[i]
		}
	}
	return string(chars[:])
}

func formatCommas(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		out.WriteString(s[:rem])
		if len(s) > rem {
			out.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			out.WriteByte(',')
		}
		out.WriteString(s[i : i+3])
	}
	return out.String()
}
