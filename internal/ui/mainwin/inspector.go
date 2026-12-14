package mainwin

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"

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

func (a *App) buildFileInspectInfo(ent provider.Entry) FileInspectInfo {
	if ent.Path == "" {
		return FileInspectInfo{}
	}
	fi := FileInspectInfo{
		Path:      ent.Path,
		ParentDir: dirPathForHost(ent.HostID, ent.Path),
		Ext:       strings.TrimPrefix(strings.ToLower(ent.Ext), "."),
	}
	if ent.HostID == provider.LocalHostID {
		if st, err := os.Stat(ent.Path); err == nil {
			fi.Mode = st.Mode().Perm()
			fi.HasMode = true
			fi.Owner, fi.Group = lookupFileOwnerGroup(st)
		}
	}
	return fi
}

func (a *App) toggleTabPermissionBit(pt *PreviewTab, bit os.FileMode) {
	if pt == nil || !pt.InspectInfo.HasMode || pt.InspectInfo.Path == "" {
		return
	}
	a.markWindowInteracted()
	newMode := pt.InspectInfo.Mode ^ bit
	if err := os.Chmod(pt.InspectInfo.Path, newMode); err != nil {
		a.statusNote = a.tf("note.chmod_failed", err.Error())
		return
	}
	pt.InspectInfo.Mode = newMode
	a.statusNote = a.tf("note.perms_updated", uint32(newMode))
}

// viewNativeImagePreview renders the raster image full-area in preview
// mode (sonar.media). The floating bottom group and top icon group are
// painted by the host over this content.
func (a *App) viewNativeImagePreview(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	ent := pt.Plan.Entry
	syncLoad := a.win == nil
	var asset *ImageAsset
	if ent.HostID == provider.LocalHostID && IsRasterImageExt(ent.Ext) {
		asset = a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 4096, syncLoad)
	}
	box := ui.Box(c.Key(fmt.Sprintf("native-img-stage:%d:%s", pt.ID, ent.Path))).
		Fill().AlignItems(ui.Center).Justify(ui.Center).Clip()
	if bounds := box.LayoutBounds(); bounds.W > 0 && bounds.H > 0 {
		pt.imageContainerW = bounds.W
		pt.imageContainerH = bounds.H
	}
	if asset != nil && asset.Bitmap != nil {
		pt.imageBitmapW, pt.imageBitmapH = asset.Bitmap.Size()
	}
	if pt.isMediaImage() {
		if pt.effectiveImageZoom() > 1.01 {
			if pt.imageDragging {
				box.Cursor(ui.CursorGrabbing)
			} else {
				box.Cursor(ui.CursorGrab)
			}
		}
		box.HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputZoom:
				if ev.Scale <= 0 || ev.Scale == 1 {
					return false
				}
				a.markWindowInteracted()
				a.dispatchPreviewImageTopAction(pt, "zoom-pinch", map[string]any{"type": "pinch", "scale": ev.Scale})
				return true
			case ui.InputScroll:
				if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
					if ev.DY == 0 {
						return false
					}
					scale := float32(math.Exp(float64(-ev.DY) * 0.01))
					a.markWindowInteracted()
					a.dispatchPreviewImageTopAction(pt, "zoom-pinch", map[string]any{"type": "pinch", "scale": scale})
					return true
				}
				if pt.effectiveImageZoom() > 1.01 && (ev.DX != 0 || ev.DY != 0) {
					a.markWindowInteracted()
					pt.ImagePanX -= ev.DX
					pt.ImagePanY -= ev.DY
					pt.imageAnimate = false
					return true
				}
				return false
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				a.markWindowInteracted()
				if ev.Clicks == 2 {
					if pt.effectiveImageZoom() > 1.01 {
						a.dispatchPreviewImageTopAction(pt, "fit", map[string]any{"type": "menu", "option": "fit"})
					} else {
						pt.ImageZoom = 2
						pt.ImageFitMode = "custom"
						pt.imageAnimate = true
					}
					return true
				}
				if pt.effectiveImageZoom() > 1.01 {
					pt.imageDragging = true
					pt.imageDragStartX = ev.X
					pt.imageDragStartY = ev.Y
					pt.imageDragBaseX = pt.ImagePanX
					pt.imageDragBaseY = pt.ImagePanY
					pt.imageAnimate = false
					return true
				}
				return false
			case ui.InputPointerMove:
				if !pt.imageDragging {
					return false
				}
				pt.ImagePanX = pt.imageDragBaseX + (ev.X - pt.imageDragStartX)
				pt.ImagePanY = pt.imageDragBaseY + (ev.Y - pt.imageDragStartY)
				return true
			case ui.InputPointerUp:
				if !pt.imageDragging {
					return false
				}
				pt.imageDragging = false
				return true
			default:
				return false
			}
		})
	}
	box.Children(func() {
		if asset != nil && asset.Bitmap != nil {
			panBox := ui.Box(c.Key(fmt.Sprintf("native-img-pan:%d:%s", pt.ID, ent.Path))).
				Fill().AlignItems(ui.Center).Justify(ui.Center)
			var zoomDur, rotDur time.Duration
			if pt.imageAnimate && !pt.imageDragging {
				zoomDur = 100 * time.Millisecond
				rotDur = 140 * time.Millisecond
			}
			zoom := panBox.Animate("img-zoom", pt.effectiveImageZoom(), zoomDur)
			rot := panBox.Animate("img-rot", float32(pt.ImageRotate), rotDur)
			panX := panBox.Animate("img-pan-x", pt.ImagePanX, zoomDur)
			panY := panBox.Animate("img-pan-y", pt.ImagePanY, zoomDur)
			panBox.Translate(panX, panY)
			panBox.Children(func() {
				ui.Image(c, asset.Bitmap).Fill().Fit(ui.Contain).Radius(9).
					Transition(contentRevealTransition).
					TransformOrigin(0.5, 0.5).Rotate(rot).Scale(zoom, zoom)
			})
		} else {
			a.viewPreviewImageHeroSkeleton(c)
		}
	})
}

func (a *App) viewNativeImageInspector(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	ent := pt.Plan.Entry
	p := a.palette
	syncLoad := a.win == nil
	var asset *ImageAsset
	if ent.HostID == provider.LocalHostID && IsRasterImageExt(ent.Ext) {
		asset = a.thumbs.Get(ent.Path, ent.ModTime.UnixNano(), 1024, syncLoad)
	}

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(14, 16, 20, 16).Gap(14).Children(func() {
			// 1. Hero Rounded Native Image Preview
			hero := ui.Box(c).FillWidth().Height(228).Radius(10).
				Background(p.BgSidebar).Border(1, p.BorderSubtle).
				AlignItems(ui.Center).Justify(ui.Center).Clip()
			if a.win != nil {
				hero.Cursor(ui.CursorPointer)
				a.glassTooltip(c, hero, a.t("inspector.zoom_tip"))
			}
			hero.Children(func() {
				if asset != nil && asset.Bitmap != nil {
					ui.Image(c, asset.Bitmap).Fill().Fit(ui.Contain).Radius(9).Transition(contentRevealTransition)
				} else {
					a.viewPreviewImageHeroSkeleton(c)
				}
			})
			if hero.Clicked() && a.win != nil {
				a.markWindowInteracted()
				pt.FABMetaInfo = false
				pt.ShowInspector = false
				a.syncTabAdaptivePreviewWidth(dirTab, 0)
			}

			// 2. Title & Format/Resolution Subtitle
			ui.Column(c).FillWidth().Gap(3).Children(func() {
				ui.Text(c, a.entryDisplayName(ent)).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
				sub := a.imageSubtitle(ent, asset)
				ui.Text(c, sub).FontSize(12).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
			})

			// 3. Collapsible General Section
			a.inspectorSectionHeader(c, a.t("inspector.general"), &pt.InspectGeneralOpen)
			if pt.InspectGeneralOpen {
				ui.Column(c).FillWidth().Gap(7).Children(func() {
					dispParent := pt.InspectInfo.ParentDir
					if isS3Host(ent.HostID) {
						dispParent = a.compactDisplayPath(ent.HostID, dispParent)
					} else if a.homeDir != "" && strings.HasPrefix(dispParent, a.homeDir) {
						dispParent = "~" + dispParent[len(a.homeDir):]
					}
					a.inspectorKV(c, a.t("inspector.path"), dispParent)
					if asset != nil && asset.OrigWidth > 0 && asset.OrigHeight > 0 {
						mp := float64(asset.OrigWidth*asset.OrigHeight) / 1_000_000.0
						dim := fmt.Sprintf("%d × %d px", asset.OrigWidth, asset.OrigHeight)
						if mp >= 0.1 {
							dim = fmt.Sprintf("%d × %d px (%.1f MP)", asset.OrigWidth, asset.OrigHeight, mp)
						}
						a.inspectorKV(c, a.t("inspector.dimensions"), dim)
					} else if asset == nil {
						ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Text(c, a.t("inspector.dimensions")).FontSize(12).TextColor(p.TextMuted).Width(78)
							ui.Box(c).Grow(1).AlignItems(ui.End).Children(func() {
								a.skeletonBar(c, 4).Width(104).Height(11)
							})
						})
					}
					a.inspectorKV(c, a.t("inspector.size"), a.tf("inspector.size_bytes", formatSize(ent.Size), formatCommas(ent.Size)))
					a.inspectorKV(c, a.t("inspector.modified"), a.tr.AbsTime(ent.ModTime, "2006-01-02, 15:04"))
					if pt.InspectInfo.Ext != "" {
						a.inspectorKV(c, a.t("inspector.extension"), pt.InspectInfo.Ext)
					}
					a.inspectorKV(c, a.t("inspector.type"), ent.MimeType)
				})
			}

			// Divider
			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			if a.viewInspectorNativeTags(c, pt) {
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			}

			// 4. Collapsible Permissions Section (Owner/Group/Others R/W/X + Octal)
			if pt.InspectInfo.HasMode {
				a.inspectorSectionHeader(c, a.t("inspector.permissions"), &pt.InspectPermsOpen)
				if pt.InspectPermsOpen {
					a.viewPermissionsMatrix(c, pt)
				}
			} else if pt.MetaSkeleton {
				a.inspectorSectionHeader(c, a.t("inspector.permissions"), &pt.InspectPermsOpen)
				if pt.InspectPermsOpen {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for _, w := range []float32{64, 56, 60} {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								a.skeletonBar(c, 4).Width(w).Height(10)
								ui.Spacer(c)
								a.skeletonBar(c, 4).Size(16, 16)
								a.skeletonBar(c, 4).Size(16, 16)
								a.skeletonBar(c, 4).Size(16, 16)
							})
						}
					})
				}
			}
		})
	})
}

// viewNativeFileInspector renders the unified General metadata & OS permissions inspector
// used both for unsupported file types (default fallback) and the Info toggle on supported files.
func (a *App) viewNativeFileInspector(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	ent := pt.Plan.Entry
	p := a.palette

	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Padding(16, 18, 24, 18).Gap(14).Children(func() {
			// 1. Header Icon + File Name & Quick Summary
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				if a.isLocalMacApp(ent) {
					ui.Box(c).Padding(8).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
						a.viewFileIcon(c, ent, 40, 128)
					})
				} else {
					ui.Box(c).Padding(12).Radius(10).Background(p.BgSidebar).Border(1, p.BorderSubtle).Children(func() {
						a.viewFileIcon(c, ent, 28, 64)
					})
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, a.entryDisplayName(ent)).FontSize(15).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
					var subParts []string
					if ext := strings.ToUpper(strings.TrimPrefix(ent.Ext, ".")); ext != "" {
						subParts = append(subParts, ext)
					}
					subParts = append(subParts, a.entryDisplaySizeText(ent))
					if ent.MimeType != "" {
						subParts = append(subParts, ent.MimeType)
					}
					ui.Text(c, strings.Join(subParts, " · ")).FontSize(12).TextColor(p.TextSecondary).SingleLine().TruncateMiddle()
				})
			})

			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			// 2. Collapsible General Metadata Section
			a.inspectorSectionHeader(c, a.t("inspector.general"), &pt.InspectGeneralOpen)
			if pt.InspectGeneralOpen {
				ui.Column(c).FillWidth().Gap(7).Children(func() {
					dispParent := pt.InspectInfo.ParentDir
					if dispParent == "" && ent.Path != "" {
						dispParent = dirPathForHost(ent.HostID, ent.Path)
					}
					if isS3Host(ent.HostID) {
						dispParent = a.compactDisplayPath(ent.HostID, dispParent)
					} else if a.homeDir != "" && strings.HasPrefix(dispParent, a.homeDir) {
						dispParent = "~" + dispParent[len(a.homeDir):]
					}
					a.inspectorKV(c, a.t("inspector.path"), dispParent)
					if size, ok := a.entryDisplaySize(ent); ok {
						a.inspectorKV(c, a.t("inspector.size"), a.tf("inspector.size_bytes", formatSize(size), formatCommas(size)))
					} else {
						a.inspectorKV(c, a.t("inspector.size"), "--")
					}
					a.inspectorKV(c, a.t("inspector.modified"), a.tr.AbsTime(ent.ModTime, "2006-01-02, 15:04"))
					if ext := pt.InspectInfo.Ext; ext != "" {
						a.inspectorKV(c, a.t("inspector.extension"), ext)
					}
					if ent.MimeType != "" {
						a.inspectorKV(c, a.t("inspector.type"), ent.MimeType)
					}
				})
			}

			ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)

			if a.viewInspectorNativeTags(c, pt) {
				ui.Box(c).FillWidth().Height(1).Background(p.BorderSubtle)
			}

			// 3. Collapsible Permissions Section (Owner/Group/Others R/W/X + Octal)
			if pt.InspectInfo.HasMode {
				a.inspectorSectionHeader(c, a.t("inspector.permissions"), &pt.InspectPermsOpen)
				if pt.InspectPermsOpen {
					a.viewPermissionsMatrix(c, pt)
				}
			} else if pt.MetaSkeleton {
				a.inspectorSectionHeader(c, a.t("inspector.permissions"), &pt.InspectPermsOpen)
				if pt.InspectPermsOpen {
					ui.Column(c).FillWidth().Gap(8).Children(func() {
						for _, w := range []float32{64, 56, 60} {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
								a.skeletonBar(c, 4).Width(w).Height(10)
								ui.Spacer(c)
								a.skeletonBar(c, 4).Size(16, 16)
								a.skeletonBar(c, 4).Size(16, 16)
								a.skeletonBar(c, 4).Size(16, 16)
							})
						}
					})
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
		a.markWindowInteracted()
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

func (a *App) viewPermissionsMatrix(c *ui.Context, pt *PreviewTab) {
	p := a.palette
	mode := pt.InspectInfo.Mode

	ui.Column(c).FillWidth().Gap(8).Children(func() {
		// R / W / X column labels
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			ui.Text(c, "R").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
			ui.Text(c, "W").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
			ui.Text(c, "X").FontSize(11).FontWeight(500).TextColor(p.TextMuted).Width(24).TextAlign(ui.Center)
		})

		rows := []struct {
			label   string
			r, w, x os.FileMode
		}{
			{a.t("inspector.owner"), 0o400, 0o200, 0o100},
			{a.t("inspector.group"), 0o040, 0o020, 0o010},
			{a.t("inspector.others"), 0o004, 0o002, 0o001},
		}
		for _, row := range rows {
			rBit, wBit, xBit := row.r, row.w, row.x
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, row.label).FontSize(12).TextColor(p.TextSecondary).Grow(1)
				a.permCheckCell(c, mode&rBit != 0, func() { a.toggleTabPermissionBit(pt, rBit) })
				a.permCheckCell(c, mode&wBit != 0, func() { a.toggleTabPermissionBit(pt, wBit) })
				a.permCheckCell(c, mode&xBit != 0, func() { a.toggleTabPermissionBit(pt, xBit) })
			})
		}

		// Octal + symbolic row
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).PaddingTop(4).Children(func() {
			ui.Text(c, a.t("inspector.octal")).FontSize(12).TextColor(p.TextMuted).Grow(1)
			ui.Text(c, formatPermSymbolic(mode)).Font("DejaVu Sans Mono").FontSize(11.5).TextColor(p.TextSecondary)
			ui.Box(c).Padding(2, 7).Radius(5).Background(p.BgActive).Border(1, p.BorderDefault).Children(func() {
				ui.Text(c, fmt.Sprintf("%03o", uint32(mode&0o777))).Font("DejaVu Sans Mono").FontSize(11.5).FontWeight(500).TextColor(p.TextPrimary)
			})
		})

		if pt.InspectInfo.Owner != "" {
			a.inspectorKV(c, a.t("inspector.owner"), pt.InspectInfo.Owner)
		}
		if pt.InspectInfo.Group != "" {
			a.inspectorKV(c, a.t("inspector.group"), pt.InspectInfo.Group)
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

func (a *App) imageSubtitle(ent provider.Entry, asset *ImageAsset) string {
	kind := a.t("inspector.image_kind")
	if asset != nil && asset.Format != "" {
		kind = a.tf("inspector.image_kind_fmt", asset.Format)
	} else if ext := strings.ToUpper(strings.TrimPrefix(ent.Ext, ".")); ext != "" {
		kind = a.tf("inspector.image_kind_fmt", ext)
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
