package mainwin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	lg "github.com/11ucas/mygo-liquid-glass"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
	"github.com/11ucas/sonar/internal/ui/glassui"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const editorTopBarHeight = float32(58)

// newImageEditorApp builds the minimal App instance backing an editor window.
func newImageEditorApp(eng *engine.Engine, target WindowTarget) *App {
	home, _ := os.UserHomeDir()
	themeMode := config.NormalizeThemeMode(eng.Config.Theme)
	p := theme.Resolve(themeMode, true)
	tr := i18n.New(eng.Config.Language)
	eng.Preview.SetTheme(p.Name)
	eng.Preview.SetLang(tr.Lang())
	a := &App{
		eng:              eng,
		themeMode:        themeMode,
		palette:          p,
		uiTheme:          theme.MyGoTheme(p),
		tr:               tr,
		homeDir:          home,
		chromePlatform:   runtime.GOOS,
		editorActive:     true,
		editorTargetPath: target.editorPath,
		editorSessionID:  target.editorID,
		editorFormat:     "jpeg",
		editorQuality:    92,
		editorKeepMeta:   true,
		editorBgHex:      "#ffffff",
		editorCustomBg:   "#ffffff",
		editorBaseFormat: "",
	}
	a.keymap = shortcut.NewKeymap(eng.Config.Shortcuts, eng.Config.GlobalShortcut)
	if info, ok := eng.Preview.EditorInfo(target.editorID); ok && info != nil {
		a.editorInfo = *info
		a.editorFormat = "png"
		if imageedit.IsExportFormat(info.Format) {
			a.editorFormat = info.Format
			a.editorBaseFormat = info.Format
		}
		a.editorState.Width = info.Width
		a.editorState.Height = info.Height
	} else {
		a.editorOpenErr = "image editor: session not found"
	}
	return a
}

// IsImageEditor reports whether this window is a standalone image editor window.
func (a *App) IsImageEditor() bool { return a != nil && a.editorActive }

// ImageEditorPath returns the local file path shown in this editor window.
func (a *App) ImageEditorPath() string { return a.editorTargetPath }

// ImageEditorSessionID returns the preview-manager session powering this window.
func (a *App) ImageEditorSessionID() string { return a.editorSessionID }

func (a *App) attachImageEditorWindow(win *mygo.Window) {
	if a.editorOpenErr != "" || a.editorSessionID == "" {
		return
	}
	wv, err := win.NewWebView(mygo.WebViewOptions{
		BackgroundColor: a.palette.CanvasHex,
		URL:             a.editorInfo.URL,
	})
	if err != nil {
		a.editorOpenErr = err.Error()
		return
	}
	a.editorWV = wv
	_ = wv.Page().OnDidFinishLoad(func() {
		win.Update(func() {
			if a.win != nil {
				win.Invalidate()
			}
		})
	})
	a.eng.Preview.SetEditorOnState(a.editorSessionID, func(st preview.ImageEditorState) {
		win.Update(func() {
			if a.win == nil {
				return
			}
			a.applyEditorState(st)
		})
	})
}

func (a *App) applyEditorState(st preview.ImageEditorState) {
	a.editorState = st
	a.editorState.Ops = append([]imageedit.Op(nil), st.Ops...)
	a.editorReady = true
	a.scheduleEditorEstimate()
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) syncImageEditorPreferences() {
	if a.win == nil {
		return
	}
	a.themeMode = config.NormalizeThemeMode(a.eng.Config.Theme)
	a.applyResolvedTheme()
	a.tr = i18n.New(a.eng.Config.Language)
	a.eng.Preview.SetLang(a.tr.Lang())
	if a.editorWV != nil && !a.editorWV.IsDestroyed() {
		themeName := a.palette.Name
		if themeName == "" {
			themeName = "dark"
		}
		_, _ = a.editorWV.Page().Eval("window.__sonarEditor && window.__sonarEditor.setTheme(" + jsString(themeName) + ")")
		_, _ = a.editorWV.Page().Eval("window.__sonarEditor && window.__sonarEditor.setLang(" + jsString(a.tr.Lang()) + ")")
	}
	a.win.SetTitle(a.WindowTitle())
	a.win.Invalidate()
}

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// HandleWindowClose intercepts closing an editor window with unsaved edits.
func (a *App) HandleWindowClose(e *mygo.CloseEvent) bool {
	if !a.editorActive || a.editorForceClose {
		return false
	}
	if a.editorSaving {
		if e != nil {
			e.PreventDefault()
		}
		return true
	}
	if a.editorState.Dirty {
		if e != nil {
			e.PreventDefault()
		}
		a.editorCloseConfirm = true
		if a.win != nil {
			a.win.Invalidate()
		}
		return true
	}
	return false
}

func (a *App) editorFormatLabel(format string) string {
	switch strings.ToLower(format) {
	case imageedit.FormatJPEG:
		return "JPEG"
	case imageedit.FormatPNG:
		return "PNG"
	case imageedit.FormatWebP:
		return "WebP"
	}
	return strings.ToUpper(format)
}

func (a *App) editorExportOptions() imageedit.ExportOptions {
	bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	if c, ok := imageedit.ParseHexColor(a.editorBgHex); ok {
		bg = c
	}
	q := int(math.Round(a.editorQuality))
	if q < 1 {
		q = 1
	}
	if q > 100 {
		q = 100
	}
	return imageedit.ExportOptions{
		Format:       a.editorFormat,
		Quality:      q,
		KeepMetadata: a.editorKeepMeta,
		Background:   bg,
	}
}

func (a *App) editorHasTransparency() bool {
	return a.editorInfo.HasAlpha
}

func (a *App) scheduleEditorEstimate() {
	if a.editorSessionID == "" || a.editorOpenErr != "" {
		return
	}
	a.editorEstimateGen++
	gen := a.editorEstimateGen
	ops := append([]imageedit.Op(nil), a.editorState.Ops...)
	opts := a.editorExportOptions()
	sid := a.editorSessionID
	win := a.win
	if win == nil {
		if est, err := a.eng.Preview.EstimateEditor(sid, ops, opts); err == nil {
			a.editorEstimate = est
			a.editorEstimateBusy = false
		}
		return
	}
	a.editorEstimateBusy = true
	time.AfterFunc(120*time.Millisecond, func() {
		est, err := a.eng.Preview.EstimateEditor(sid, ops, opts)
		curWin := a.win
		if curWin == nil {
			return
		}
		curWin.Update(func() {
			if a.win == nil || a.editorEstimateGen != gen {
				return
			}
			a.editorEstimateBusy = false
			if err == nil {
				a.editorEstimate = est
			}
			curWin.Invalidate()
		})
	})
}

func (a *App) dispatchEditorCommand(cmd string, payload any) {
	wv := a.editorWV
	if wv == nil || wv.IsDestroyed() {
		return
	}
	expr := "window.__sonarEditor && window.__sonarEditor.command(" + jsString(cmd)
	if payload != nil {
		b, _ := json.Marshal(payload)
		expr += "," + string(b)
	}
	expr += ")"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = wv.Page().EvalContext(ctx, expr)
	}()
}

func (a *App) fetchEditorOps(after func(ops []imageedit.Op, opsJSON string, err error)) {
	wv := a.editorWV
	if wv == nil || wv.IsDestroyed() {
		ops := append([]imageedit.Op(nil), a.editorState.Ops...)
		raw, _ := json.Marshal(ops)
		after(ops, string(raw), nil)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		raw, err := wv.Page().EvalContext(ctx, "window.__sonarEditor && window.__sonarEditor.opsJSON()")
		var opsJSON string
		if err == nil {
			if s, ok := raw.(string); ok {
				opsJSON = s
			} else {
				err = errors.New("image editor: unexpected state snapshot")
			}
		}
		var ops []imageedit.Op
		if err == nil {
			if uerr := json.Unmarshal([]byte(opsJSON), &ops); uerr != nil {
				err = uerr
			}
		}
		after(ops, opsJSON, err)
	}()
}

func (a *App) markEditorSavedInPage(opsJSON string) {
	wv := a.editorWV
	if wv == nil || wv.IsDestroyed() {
		return
	}
	expr := "window.__sonarEditor && window.__sonarEditor.markSaved(" + jsString(opsJSON) + ")"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = wv.Page().EvalContext(ctx, expr)
	}()
}

func (a *App) setEditorBusyInPage(busy bool) {
	wv := a.editorWV
	if wv == nil || wv.IsDestroyed() {
		return
	}
	expr := "window.__sonarEditor && window.__sonarEditor.command('set-busy', {busy: " + fmt.Sprintf("%v", busy) + "})"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = wv.Page().EvalContext(ctx, expr)
	}()
}

// startEditorSave snapshots the ops and writes the image. When format differs
// from the current file, it opens the Save As dialog instead.
func (a *App) startEditorSave(force bool) {
	if a.editorSaving || a.editorReady == false && a.editorWV != nil {
		return
	}
	opts := a.editorExportOptions()
	if a.editorBaseFormat == "" || opts.Format != a.editorBaseFormat {
		a.openEditorSaveAs()
		return
	}
	a.fetchEditorOps(func(ops []imageedit.Op, opsJSON string, err error) {
		if err != nil {
			a.showEditorError(err)
			return
		}
		a.beginEditorSave(ops, opsJSON, opts, preview.ImageEditorSaveOptions{Overwrite: true, Force: force}, false)
	})
}

func (a *App) beginEditorSave(ops []imageedit.Op, opsJSON string, opts imageedit.ExportOptions, saveOpts preview.ImageEditorSaveOptions, fromSaveAs bool) {
	if a.editorSaving || a.editorSessionID == "" {
		return
	}
	a.editorSaving = true
	a.editorSavingAs = fromSaveAs
	a.setEditorBusyInPage(true)
	win := a.win
	if win != nil {
		win.Invalidate()
	}
	sid := a.editorSessionID
	sessionID := sid
	go func() {
		res, err := a.eng.Preview.SaveEditorImage(sessionID, ops, opts, saveOpts)
		apply := func() {
			a.finishEditorSave(res, err, opts, opsJSON, fromSaveAs)
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) finishEditorSave(res preview.ImageEditorSaveResult, err error, opts imageedit.ExportOptions, opsJSON string, fromSaveAs bool) {
	a.editorSaving = false
	a.editorSavingAs = false
	a.setEditorBusyInPage(false)
	win := a.win
	if err != nil {
		a.editorCloseAfterSave = false
		switch {
		case errors.Is(err, preview.ErrEditorConflict):
			a.editorState.Dirty = true
			a.editorConflictOpen = true
			if fromSaveAs {
				a.editorSaveAsOpen = false
			}
		case errors.Is(err, preview.ErrEditorTargetExists):
			if fromSaveAs {
				a.editorSaveAsOpen = true
				a.editorSaveAsConfirm = true
				a.editorSaveAsErr = a.t("imageeditor.save_as.exists")
			} else {
				a.showEditorError(err)
			}
		case errors.Is(err, preview.ErrEditorFormatMismatch):
			a.openEditorSaveAs()
		default:
			if fromSaveAs {
				a.editorSaveAsErr = err.Error()
				a.editorSaveAsOpen = true
			} else {
				a.showEditorError(err)
			}
		}
		if win != nil {
			win.Invalidate()
		}
		return
	}
	a.editorBaseFormat = res.Format
	a.editorInfo.Path = res.Path
	a.editorInfo.Dir = res.Dir
	a.editorInfo.Name = res.Name
	a.editorInfo.Format = res.Format
	a.editorInfo.Size = res.Size
	a.editorInfo.ModTimeUnixMs = res.ModTimeUnixMs
	a.editorTargetPath = res.Path
	a.editorState.Dirty = false
	a.editorSaveAsOpen = false
	a.editorSaveAsConfirm = false
	a.editorSaveAsErr = ""
	if res.SavedAs {
		a.editorNotice = a.tf("imageeditor.saved_as", res.Name)
	} else {
		a.editorNotice = a.t("imageeditor.saved")
	}
	a.markEditorSavedInPage(opsJSON)
	if win != nil {
		win.SetTitle(a.WindowTitle())
	}
	if a.editorNoticeTimer != nil {
		a.editorNoticeTimer.Stop()
	}
	notice := a.editorNotice
	a.editorNoticeTimer = time.AfterFunc(2500*time.Millisecond, func() {
		curWin := a.win
		if curWin == nil {
			return
		}
		curWin.Update(func() {
			if a.win != nil && a.editorNotice == notice {
				a.editorNotice = ""
				curWin.Invalidate()
			}
		})
	})
	a.scheduleEditorEstimate()
	if a.editorCloseAfterSave {
		a.editorCloseAfterSave = false
		a.editorForceClose = true
		if win != nil {
			go win.Close()
		} else if a.closeWindowFn != nil {
			a.closeWindowFn()
		}
		return
	}
	if win != nil {
		win.Invalidate()
	}
}

func (a *App) showEditorError(err error) {
	if err == nil {
		return
	}
	a.editorErrorMsg = err.Error()
	if errors.Is(err, imageedit.ErrTooLarge) || errors.Is(err, imageedit.ErrAnimated) || errors.Is(err, imageedit.ErrUnsupportedFormat) {
		a.editorErrorMsg = a.editorReasonMessage("imageeditor.error.title", err.Error())
	}
	a.editorErrorOpen = true
}

func (a *App) editorReasonMessage(titleKey, detail string) string {
	return a.t(titleKey) + "\n\n" + detail
}

func (a *App) openEditorSaveAs() {
	if a.editorSaving {
		return
	}
	if a.editorBaseFormat == "" || a.editorFormat != a.editorBaseFormat {
		// keep chosen export format; extension will follow it
	}
	a.editorSaveAsDir = a.editorInfo.Dir
	a.editorSaveAsName = a.defaultEditorSaveAsName(a.editorSaveAsDir, a.editorInfo.Name, a.editorFormat)
	a.editorSaveAsErr = ""
	a.editorSaveAsConfirm = false
	a.editorSaveAsForce = false
	a.editorSaveAsOpen = true
	a.editorExportOpen = false
	a.scheduleEditorEstimate()
}

func (a *App) defaultEditorSaveAsName(dir, origName, format string) string {
	ext := "." + imageedit.ExtForFormat(format)
	base := filepath.Base(origName)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = base
	}
	suffix := a.t("imageeditor.save_as.suffix")
	name := fmt.Sprintf("%s-%s%s", stem, suffix, ext)
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		return name
	}
	for i := 2; i < 1000; i++ {
		cand := fmt.Sprintf("%s-%s %d%s", stem, suffix, i, ext)
		if _, err := os.Stat(filepath.Join(dir, cand)); err != nil {
			return cand
		}
	}
	return name
}

func (a *App) replaceEditorSaveAsExt(format string) {
	name := strings.TrimSpace(a.editorSaveAsName)
	if name == "" {
		name = a.editorInfo.Name
	}
	ext := "." + imageedit.ExtForFormat(format)
	curExt := strings.ToLower(filepath.Ext(name))
	switch curExt {
	case ".jpg", ".jpeg", ".png", ".webp", ".bmp", ".gif":
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ext
	default:
		name += ext
	}
	a.editorSaveAsName = name
}

func (a *App) submitEditorSaveAs() {
	name := strings.TrimSpace(a.editorSaveAsName)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		a.editorSaveAsErr = a.t("dialog.err_invalid_name")
		return
	}
	dir := a.editorSaveAsDir
	if dir == "" {
		dir = a.editorInfo.Dir
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		a.editorSaveAsErr = a.t("imageeditor.folder.title")
		return
	}
	format := a.editorFormat
	ext := "." + imageedit.ExtForFormat(format)
	if strings.ToLower(filepath.Ext(name)) != ext && !(format == imageedit.FormatJPEG && (strings.ToLower(filepath.Ext(name)) == ".jpg" || strings.ToLower(filepath.Ext(name)) == ".jpeg")) {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ext
		a.editorSaveAsName = name
	}
	target := filepath.Join(dir, name)
	force := false
	if _, err := os.Stat(target); err == nil {
		if !a.editorSaveAsConfirm {
			a.editorSaveAsConfirm = true
			a.editorSaveAsErr = a.t("imageeditor.save_as.exists")
			return
		}
		force = true
	}
	a.editorSaveAsErr = ""
	opts := a.editorExportOptions()
	a.fetchEditorOps(func(ops []imageedit.Op, opsJSON string, err error) {
		if err != nil {
			a.editorSaveAsErr = err.Error()
			return
		}
		a.beginEditorSave(ops, opsJSON, opts, preview.ImageEditorSaveOptions{TargetPath: target, Force: force}, true)
	})
}

func (a *App) openEditorFolderPicker() {
	a.editorFolderDir = a.editorSaveAsDir
	if a.editorFolderDir == "" {
		a.editorFolderDir = a.editorInfo.Dir
	}
	a.editorFolderErr = ""
	a.loadEditorFolderDirs()
	a.editorFolderOpen = true
}

func (a *App) loadEditorFolderDirs() {
	entries, err := os.ReadDir(a.editorFolderDir)
	if err != nil {
		a.editorFolderErr = err.Error()
		a.editorFolderDirs = nil
		return
	}
	dirs := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	a.editorFolderDirs = dirs
	a.editorFolderErr = ""
}

func (a *App) enterEditorFolder(name string) {
	next := filepath.Join(a.editorFolderDir, name)
	if st, err := os.Stat(next); err != nil || !st.IsDir() {
		return
	}
	a.editorFolderDir = next
	a.loadEditorFolderDirs()
}

func (a *App) editorFolderUp() {
	parent := filepath.Dir(a.editorFolderDir)
	if parent == a.editorFolderDir {
		return
	}
	a.editorFolderDir = parent
	a.loadEditorFolderDirs()
}

func (a *App) confirmEditorFolder() {
	if a.editorFolderDir != "" {
		a.editorSaveAsDir = a.editorFolderDir
	}
	a.editorSaveAsConfirm = false
	a.editorSaveAsErr = ""
	a.editorFolderOpen = false
}

// ---- Preview pane integration ----

func (a *App) previewImageEditInspectionKey(pt *PreviewTab) string {
	if pt == nil {
		return ""
	}
	ent := pt.Plan.Entry
	return fmt.Sprintf("%s|%d|%d", pt.Path, ent.ModTime.UnixMilli(), ent.Size)
}

func (a *App) schedulePreviewImageEditInspect(pt *PreviewTab) {
	if pt == nil || pt.HostID != provider.LocalHostID || pt.Plan.Entry.HostID != provider.LocalHostID {
		return
	}
	if pt.Plan.Entry.IsCloudOnly() || a.entryCloudState(pt.Plan.Entry) != provider.CloudNone {
		return
	}
	key := a.previewImageEditInspectionKey(pt)
	if key == "" || pt.ImageEditInspecting || (pt.ImageEditInspected && pt.ImageEditInspectKey == key) {
		return
	}
	pt.ImageEditInspecting = true
	pt.ImageEditInspectKey = key
	win := a.win
	path := pt.Path
	go func() {
		info, _ := a.eng.Preview.InspectLocalImage(provider.LocalHostID, path)
		apply := func() {
			pt.ImageEditInspecting = false
			if a.previewImageEditInspectionKey(pt) != key {
				return
			}
			pt.ImageEditInspected = true
			pt.ImageEditEditable = info.Editable
			pt.ImageEditReason = info.Reason
			if win != nil {
				win.Invalidate()
			}
		}
		if win != nil {
			win.Update(apply)
		} else {
			apply()
		}
	}()
}

func (a *App) previewImageEditAvailability(pt *PreviewTab) (bool, string) {
	if pt == nil || !pt.isNativeImage() {
		return false, imageedit.ReasonUnsupported
	}
	ent := pt.Plan.Entry
	if pt.HostID != provider.LocalHostID || ent.HostID != provider.LocalHostID || isS3Host(ent.HostID) {
		return false, imageedit.ReasonLocalOnly
	}
	if ent.IsCloudOnly() || a.entryCloudState(ent) != provider.CloudNone {
		return false, imageedit.ReasonLocalOnly
	}
	key := a.previewImageEditInspectionKey(pt)
	if pt.ImageEditInspected && pt.ImageEditInspectKey == key && !pt.ImageEditInspecting {
		if !pt.ImageEditEditable {
			reason := pt.ImageEditReason
			if reason == "" {
				reason = imageedit.ReasonUnsupported
			}
			return false, reason
		}
		return true, ""
	}
	switch strings.ToLower(ent.Ext) {
	case ".heic", ".heif", ".avif", ".svg", ".ico", ".tif", ".tiff":
		return false, imageedit.ReasonUnsupported
	}
	return true, ""
}

func (a *App) previewImageEditReasonLabel(reason string) string {
	switch reason {
	case imageedit.ReasonAnimated:
		return a.t("preview.fab_edit_animated")
	case imageedit.ReasonLocalOnly:
		return a.t("preview.fab_edit_local")
	case imageedit.ReasonReadOnly:
		return a.t("preview.fab_edit_readonly")
	case imageedit.ReasonTooLarge:
		return a.t("preview.fab_edit_too_large")
	case imageedit.ReasonUnreadable:
		return a.t("preview.fab_edit_unreadable")
	default:
		return a.t("preview.fab_edit_format")
	}
}

func (a *App) viewPreviewFABEditButton(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) ui.Element {
	a.schedulePreviewImageEditInspect(pt)
	enabled, reason := a.previewImageEditAvailability(pt)
	label := a.t("preview.fab_edit")
	b := a.previewFABPillButton(
		c,
		fmt.Sprintf("preview-fab-btn:%d:edit", pt.ID),
		"fab-edit",
		label,
		theme.IconEdit,
		false,
		!enabled,
		"",
		0,
	)
	if !enabled {
		tip := a.previewImageEditReasonLabel(reason)
		a.glassTooltip(c, b, tip)
	} else {
		if b.Clicked() {
			a.markWindowInteracted()
			a.focusPreviewPaneForFAB(dirTab, pane)
			a.openImageEditorForPreview(pt)
		}
	}
	return b
}

func (a *App) openImageEditorForPreview(pt *PreviewTab) {
	if pt == nil {
		return
	}
	info, err := a.eng.Preview.OpenImageEditor(provider.LocalHostID, pt.Path)
	if err != nil {
		reason := imageedit.ReasonUnreadable
		var oe *preview.EditorOpenError
		if errors.As(err, &oe) && oe.Reason != "" {
			reason = oe.Reason
		}
		pt.ImageEditInspectKey = a.previewImageEditInspectionKey(pt)
		pt.ImageEditInspected = true
		pt.ImageEditEditable = false
		pt.ImageEditReason = reason
		a.previewEditAlertMsg = a.previewImageEditReasonLabel(reason)
		a.previewEditAlertOpen = true
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	if a.openWindowFn == nil {
		a.eng.Preview.CloseImageEditor(info.SessionID)
		return
	}
	target := NewImageEditorWindowTarget(provider.LocalHostID, pt.Path, info.SessionID)
	if !a.canOpenWindowTarget(target) {
		a.eng.Preview.CloseImageEditor(info.SessionID)
		return
	}
	a.openWindowTarget(target)
}

// ---- Editor window views ----

func (a *App) WindowTitleForEditor() string {
	if a.editorActive {
		return a.tf("imageeditor.window_title", a.editorInfo.Name)
	}
	return a.WindowTitle()
}

func (a *App) handleEditorShortcuts(c *ui.Context) {
	if a.editorExportOpen || a.editorSaveAsOpen || a.editorFolderOpen || a.editorConflictOpen || a.editorCloseConfirm || a.editorErrorOpen {
		return
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) {
		a.dispatchEditorCommand("redo", nil)
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyZ) {
		a.dispatchEditorCommand("undo", nil)
		return
	}
	if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyS) {
		a.openEditorSaveAs()
		return
	}
	if c.Shortcut(ui.Cmd, ui.KeyS) {
		a.startEditorSave(false)
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		if a.editorState.CropActive || a.editorState.ActiveTool == "resize" {
			a.dispatchEditorCommand("cancel-tool", nil)
		}
	}
}

func (a *App) viewImageEditor(c *ui.Context) {
	a.handleEditorShortcuts(c)
	p := a.palette
	ui.Column(c.Key("image-editor-root")).Fill().Background(p.BgCanvas).Children(func() {
		a.viewImageEditorTopBar(c)
		a.viewImageEditorBody(c)
	})
	if a.viewModal(c, "modal:editor-export", &a.editorExportOpen, false, func() { a.viewEditorExportModal(c) }) {
		a.scheduleEditorEstimate()
	}
	if a.viewModal(c, "modal:editor-save-as", &a.editorSaveAsOpen, false, func() { a.viewEditorSaveAsModal(c) }) {
		a.editorSaveAsConfirm = false
		a.editorSaveAsErr = ""
		a.editorCloseAfterSave = false
	}
	if a.viewModal(c, "modal:editor-folder", &a.editorFolderOpen, false, func() { a.viewEditorFolderModal(c) }) {
		a.editorFolderOpen = false
	}
	if a.viewModalWithOptions(c, "modal:editor-conflict", &a.editorConflictOpen, false, modalOptions{dismissOnBackdrop: false}, func() {
		a.viewEditorConflictModal(c)
	}) {
		a.editorConflictOpen = false
	}
	if a.viewModalWithOptions(c, "modal:editor-close", &a.editorCloseConfirm, false, modalOptions{dismissOnBackdrop: false}, func() {
		a.viewEditorCloseConfirmModal(c)
	}) {
		a.editorCloseConfirm = false
		a.editorCloseAfterSave = false
	}
	if a.viewModal(c, "modal:editor-error", &a.editorErrorOpen, false, func() { a.viewEditorErrorModal(c) }) {
		a.editorErrorOpen = false
	}
}

func (a *App) viewImageEditorTopBar(c *ui.Context) {
	p := a.palette
	bar := ui.Row(c.Key("image-editor-topbar")).FillWidth().Height(editorTopBarHeight).AlignItems(ui.Center).Gap(3).PaddingX(8).
		Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).DragWindow()
	bar.Children(func() {
		if a.isMacChrome() {
			a.viewMacTrafficLights(c)
		}
		// Close / back button on the left.
		closeBtn := a.editorToolButton(c, "back", theme.IconChevronLeft, a.t("window.close"), false, false, true)
		if closeBtn.Clicked() {
			a.closeWindow()
		}
		// File name + dirty dot + transient notice.
		ui.Row(c.Key("editor-title")).MinWidth(0).MaxWidth(220).Shrink(1).AlignItems(ui.Center).Gap(6).Children(func() {
			name := a.editorInfo.Name
			if name == "" {
				name = filepath.Base(a.editorInfo.Path)
			}
			ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(p.TextPrimary).SingleLine().TruncateMiddle().MinWidth(0).Shrink(1)
			if a.editorState.Dirty {
				dot := ui.Box(c.Key("editor-dirty-dot")).Size(6, 6).Radius(99).Background(p.AccentInfo).Shrink(0)
				a.glassTooltip(c, dot, a.t("imageeditor.unsaved"))
			}
			if a.editorNotice != "" {
				ui.Text(c, a.editorNotice).FontSize(11).TextColor(p.AccentSuccess).SingleLine().Shrink(0)
			}
		})
		a.editorToolbarDivider(c)
		disabledTools := !a.editorReady || a.editorSaving
		if a.editorWV == nil && a.win == nil {
			// Headless testers treat the editor as ready once a session exists.
			disabledTools = a.editorOpenErr != "" || a.editorSaving
		}
		active := a.editorState.CropActive
		if b := a.editorToolButton(c, "rotate-left", theme.IconRotateLeft, a.t("imageeditor.rotate_left"), false, disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("rotate-left", nil)
		}
		if b := a.editorToolButton(c, "rotate-right", theme.IconRotateRight, a.t("imageeditor.rotate_right"), false, disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("rotate-right", nil)
		}
		if b := a.editorToolButton(c, "flip-h", theme.IconFlipH, a.t("imageeditor.flip_h"), false, disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("flip-h", nil)
		}
		if b := a.editorToolButton(c, "flip-v", theme.IconFlipV, a.t("imageeditor.flip_v"), false, disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("flip-v", nil)
		}
		if b := a.editorToolButton(c, "crop", theme.IconCrop, a.t("imageeditor.crop"), active, disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("crop", nil)
		}
		if b := a.editorToolButton(c, "resize", theme.IconResize, a.t("imageeditor.resize"), a.editorState.ActiveTool == "resize", disabledTools, false); b.Clicked() {
			a.dispatchEditorCommand("resize", nil)
		}
		if b := a.editorToolIconTextButton(c, "export-settings", theme.IconExport, a.t("imageeditor.export_settings"), a.editorExportOpen, disabledTools); b.Clicked() {
			a.editorExportOpen = !a.editorExportOpen
			if a.editorExportOpen {
				a.scheduleEditorEstimate()
			}
		}
		ui.Spacer(c)
		ui.Row(c.Key("editor-right-controls")).Shrink(0).AlignItems(ui.Center).Gap(dirPaneFeatureGap).Children(func() {
			a.viewEditorHistoryGroup(c, disabledTools)
			a.viewEditorSaveSplitButton(c, disabledTools)
		})
		if !a.isMacChrome() {
			a.viewWinLinuxControls(c)
		}
	})
}

func (a *App) editorToolbarDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(18).Margin(0, 4).Background(a.palette.BorderDefault.Alpha(0.7)).Shrink(0)
}

func (a *App) editorToolButton(c *ui.Context, id string, icon *ui.SVG, tip string, active, disabled, compact bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	size := float32(30)
	b := ui.Box(c.Key("editor-tool:"+id)).Size(size, size).Radius(7).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(tip).Disabled(disabled)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	a.glassTooltip(c, b, tip)
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetBg = p.AccentInfoBg
		targetFg = p.AccentInfo
	} else if disabled {
		targetFg = p.TextMuted.Alpha(0.55)
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("editor-tool-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("editor-tool-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
	})
	return b
}

func (a *App) editorToolIconTextButton(c *ui.Context, id string, icon *ui.SVG, label string, active, disabled bool) ui.Element {
	p := a.palette
	prefs := c.Preferences()
	b := ui.Row(c.Key("editor-tool:" + id)).Height(30).PaddingX(9).Radius(7).Gap(6).AlignItems(ui.Center).
		Role(ui.RoleButton).Label(label).Disabled(disabled)
	if !disabled {
		b.Cursor(ui.CursorPointer)
	}
	targetBg := ui.Transparent
	targetFg := p.TextSecondary
	if active {
		targetBg = p.AccentInfoBg
		targetFg = p.AccentInfo
	} else if disabled {
		targetFg = p.TextMuted.Alpha(0.55)
	} else if b.Hovered() {
		targetBg = topbarHoverFill(p, prefs)
		targetFg = p.TextPrimary
	}
	bg := b.AnimateColor("editor-tool-bg", targetBg, hoverColorAnim)
	fg := b.AnimateColor("editor-tool-fg", targetFg, hoverColorAnim)
	if bg.A > 0 {
		b.Background(bg)
	}
	b.Shrink(0).Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(fg)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	return b
}

// viewEditorHistoryGroup mirrors the main window's liquid glass back/forward
// navigation pill, using it for undo/redo in the editor top bar.
func (a *App) viewEditorHistoryGroup(c *ui.Context, disabled bool) {
	p := a.palette
	prefs := c.Preferences()
	group := ui.Row(c.Key("editor-history-group")).
		Shrink(0).Height(topbarControlSize).Padding(dirPaneFeatureGroupPad).Radius(99).
		AlignItems(ui.Center).Gap(0)
	group = a.styleTopbarGlassSurface(c, group,
		topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
		topbarControlGlassMaterialFor(p, topbarControlDefault, true),
		true,
	)
	group.Children(func() {
		if a.featureNavButton(c, "editor-history-undo", theme.IconUndo, a.t("imageeditor.undo"), !disabled && a.editorState.CanUndo).Clicked() {
			a.dispatchEditorCommand("undo", nil)
		}
		dividerColor := p.BorderDefault
		if prefs.HighContrast {
			dividerColor = p.BorderStrong
		}
		ui.Box(c.Key("editor-history-divider")).
			Width(1).Height(14).Shrink(0).MarginX(1).Background(dividerColor)
		if a.featureNavButton(c, "editor-history-redo", theme.IconRedo, a.t("imageeditor.redo"), !disabled && a.editorState.CanRedo).Clicked() {
			a.dispatchEditorCommand("redo", nil)
		}
	})
}

func (a *App) viewEditorSaveSplitButton(c *ui.Context, disabled bool) {
	p := a.palette
	prefs := c.Preferences()
	label := a.t("imageeditor.save")
	if a.editorSaving {
		label = a.t("imageeditor.saving")
	}
	mainDisabled := disabled || a.editorOpenErr != "" || a.editorSaving
	group := ui.Row(c.Key("editor-save-group")).
		Shrink(0).Height(topbarControlSize).Padding(dirPaneFeatureGroupPad).Radius(99).
		AlignItems(ui.Center).Gap(0)
	if mainDisabled {
		group = a.styleTopbarGlassSurface(c, group,
			topbarControlStyleFor(p, prefs, topbarControlDefault).surface,
			topbarControlGlassMaterialFor(p, topbarControlDefault, false),
			true,
		)
	} else if prefs.ReduceTransparency {
		bg := p.TechBlue
		border := p.TechBlue
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		group.Background(bg).Border(1, border)
	} else {
		mat := liquidGlassMaterialFor(p, glassControlAccent, true)
		border := p.TechBlue.Alpha(0.55)
		if prefs.HighContrast {
			border = p.BorderStrong
		}
		shadow := ui.RGBA(0, 0, 0, 0.24)
		if !p.Dark {
			shadow = ui.RGBA(15, 23, 42, 0.08)
		}
		group.Material(mat).Border(1, border).Shadow(0, 2, 8, 0, shadow)
	}

	saveFg := ui.Hex("#FFFFFF")
	if mainDisabled {
		saveFg = p.TextMuted
	}
	group.Children(func() {
		btn := ui.Row(c.Key("editor-save-main")).
			Height(dirPaneFeatureItemSize).PaddingX(9).Radius(99).Gap(5).AlignItems(ui.Center).
			Role(ui.RoleButton).Label(label).Disabled(mainDisabled)
		if !mainDisabled {
			btn.Cursor(ui.CursorPointer)
			if btn.Hovered() {
				if prefs.ReduceTransparency {
					btn.Background(p.TechBlueHover)
				} else {
					btn.Background(ui.RGBA(255, 255, 255, 0.16))
				}
			}
		}
		btn.Children(func() {
			ui.Icon(c, theme.IconSave).Size(14, 14).TextColor(saveFg)
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(saveFg).SingleLine()
		})
		if btn.Clicked() && !mainDisabled {
			a.startEditorSave(false)
		}

		dividerColor := ui.RGBA(255, 255, 255, 0.26)
		if mainDisabled {
			dividerColor = p.BorderDefault
		}
		ui.Box(c.Key("editor-save-divider")).
			Width(1).Height(14).Shrink(0).MarginX(1).Background(dividerColor)

		arrow := ui.Box(c.Key("editor-save-arrow")).
			Size(dirPaneFeatureItemSize, dirPaneFeatureItemSize).Radius(99).
			AlignItems(ui.Center).Justify(ui.Center).
			Role(ui.RoleButton).Label(a.t("imageeditor.save_as")).Disabled(mainDisabled)
		a.glassTooltip(c, arrow, a.t("imageeditor.save_as"))
		if !mainDisabled {
			arrow.Cursor(ui.CursorPointer)
			if arrow.Hovered() {
				if prefs.ReduceTransparency {
					arrow.Background(p.TechBlueHover)
				} else {
					arrow.Background(ui.RGBA(255, 255, 255, 0.16))
				}
			}
		}
		arrow.Children(func() {
			ui.Icon(c, theme.IconChevronDown).Size(12, 12).TextColor(saveFg)
		})
		arrow.PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(a.t("imageeditor.save_as")).Disabled(mainDisabled).Chosen() {
				a.openEditorSaveAs()
			}
		}, a.previewToolbarMenuButtonOptions())
	})
}

func (a *App) viewImageEditorBody(c *ui.Context) {
	p := a.palette
	body := ui.Box(c.Key("image-editor-body")).Grow(1).FillWidth().MinHeight(0)
	if a.editorOpenErr != "" {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
			ui.Text(c, a.t("preview.fab_edit")).FontSize(15).FontWeight(600).TextColor(p.TextPrimary)
			ui.Text(c, a.editorOpenErr).FontSize(12.5).TextColor(p.TextSecondary)
			b := a.glassActionButton(c, "editor-open-error-close", a.t("window.close"), glassControlAccent)
			if b.Clicked() {
				a.closeWindow()
			}
		})
		return
	}
	body.Children(func() {
		if a.editorWV != nil && !a.editorWV.IsDestroyed() {
			ui.WebView(c, a.editorWV).Fill()
		}
		// Bottom-left zoom controls (painted over the WebView).
		a.viewEditorZoomControls(c)
		// Bottom-right status pill.
		a.viewEditorStatus(c)
	})
}

func (a *App) viewEditorZoomControls(c *ui.Context) {
	p := a.palette
	grp := ui.Row(c.Key("editor-zoom-controls")).Absolute().Left(16).Bottom(14).Height(34).Padding(3).Radius(99).Gap(2).
		AlignItems(ui.Center).Background(p.BgElevated).Border(1, p.BorderDefault).Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.22))
	grp.Children(func() {
		btn := func(key string, icon *ui.SVG, label string, text string) {
			b := ui.Box(c.Key("editor-zoom:" + key)).Height(28).MinWidth(28).PaddingX(7).Radius(99).Gap(4).AlignItems(ui.Center).Justify(ui.Center).
				Role(ui.RoleButton).Label(label).Cursor(ui.CursorPointer)
			a.glassTooltip(c, b, label)
			if b.Hovered() {
				b.Background(p.BgHover)
			}
			b.Children(func() {
				if icon != nil {
					ui.Icon(c, icon).Size(14, 14).TextColor(p.TextSecondary)
				}
				if text != "" {
					ui.Text(c, text).FontSize(11.5).TextColor(p.TextSecondary).SingleLine()
				}
			})
			if b.Clicked() {
				a.dispatchEditorCommand(key, nil)
			}
		}
		btn("zoom-fit", theme.IconFit, a.t("imageeditor.toolbar.zoom_fit"), "")
		btn("zoom-actual", nil, a.t("imageeditor.toolbar.zoom_actual"), "1:1")
		btn("zoom-out", theme.IconZoomOut, a.t("imageeditor.toolbar.zoom_out"), "")
		btn("zoom-in", theme.IconZoomIn, a.t("imageeditor.toolbar.zoom_in"), "")
	})
}

func (a *App) viewEditorStatus(c *ui.Context) {
	p := a.palette
	w, h := a.editorState.Width, a.editorState.Height
	if w <= 0 || h <= 0 {
		w, h = a.editorInfo.Width, a.editorInfo.Height
	}
	sizeText := ""
	if a.editorEstimateBusy {
		sizeText = a.t("imageeditor.export.estimating")
	} else if a.editorEstimate > 0 {
		sizeText = "~" + formatSize(a.editorEstimate)
	} else {
		sizeText = "—"
	}
	text := a.tf("imageeditor.status", w, h, a.editorFormatLabel(a.editorFormat), sizeText)
	ui.Row(c.Key("editor-status")).Absolute().Right(16).Bottom(14).Height(28).PaddingX(11).Radius(99).
		AlignItems(ui.Center).Background(p.BgElevated).Border(1, p.BorderDefault).Children(func() {
		ui.Text(c, text).FontSize(11.5).TextColor(p.TextSecondary).SingleLine()
	})
}

// ---- Editor modals ----

func (a *App) viewEditorFormatSegmented(c *ui.Context, group string) {
	row := ui.Row(c).Height(32).Padding(2).Radius(7).Gap(1).AlignItems(ui.Center).Background(a.palette.BgCanvas).Border(1, a.palette.BorderSubtle)
	row.Children(func() {
		for _, f := range []string{imageedit.FormatJPEG, imageedit.FormatPNG, imageedit.FormatWebP} {
			label := a.editorFormatLabel(f)
			if a.segBtn(c, group, f, label, a.editorFormat == f).Clicked() {
				if a.editorFormat != f {
					a.editorFormat = f
					a.editorSaveAsConfirm = false
					a.editorSaveAsErr = ""
					if a.editorSaveAsOpen {
						a.replaceEditorSaveAsExt(f)
					}
					a.scheduleEditorEstimate()
				}
			}
		}
	})
}

func (a *App) viewEditorSwatches(c *ui.Context) {
	p := a.palette
	presets := []struct{ hex, key string }{
		{"#ffffff", "imageeditor.bg_white"},
		{"#000000", "imageeditor.bg_black"},
		{"#808080", "imageeditor.bg_gray"},
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, a.t("imageeditor.export.background")).FontSize(12).TextColor(p.TextSecondary).SingleLine()
		for _, preset := range presets {
			hex := preset.hex
			sw := ui.Box(c.Key("editor-bg:"+hex)).Size(22, 22).Radius(99).Background(ui.Hex(hex)).Border(1, p.BorderStrong).Cursor(ui.CursorPointer)
			if strings.EqualFold(a.editorBgHex, hex) {
				sw.Border(2, p.AccentInfo)
			}
			a.glassTooltip(c, sw, a.t(preset.key))
			if sw.Clicked() {
				a.editorBgHex = hex
				a.editorCustomBg = hex
				a.scheduleEditorEstimate()
			}
		}
		inputRow := ui.Row(c).Width(90).Height(28).PaddingX(8).AlignItems(ui.Center).Background(p.BgInput).Border(1, p.BorderStrong).Radius(6)
		inputRow.Children(func() {
			applyCustom := func() {
				if c, ok := imageedit.ParseHexColor(a.editorCustomBg); ok {
					a.editorBgHex = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
					a.scheduleEditorEstimate()
				}
			}
			inp := a.styledTextInput(c, &a.editorCustomBg).Placeholder("#RRGGBB").FontSize(12).
				OnChange(applyCustom)
			if inp.Submitted() {
				applyCustom()
			}
		})
		a.highlightFocusedInputFrame(inputRow)
	})
}

func (a *App) viewEditorExportSettingsFields(c *ui.Context) {
	p := a.palette
	ui.Column(c).Gap(4).Children(func() {
		ui.Text(c, a.t("imageeditor.export.format")).FontSize(12).FontWeight(500).TextColor(p.TextSecondary)
		a.viewEditorFormatSegmented(c, "editor-export-format")
	})
	ui.Column(c).Gap(4).Children(func() {
		label := a.t("imageeditor.export.quality")
		if a.editorFormat == imageedit.FormatPNG {
			label += " · " + a.t("imageeditor.export.lossless")
			ui.Row(c).Height(28).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.t("imageeditor.export.lossless")).FontSize(12.5).TextColor(p.TextPrimary)
			})
			return
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.TextSecondary).Shrink(0)
			scope := glassui.Scope(p, c.Preferences())
			lg.Slider(c, &a.editorQuality, 1, 100, lg.SliderOptions{Scope: &scope, Label: label}).Grow(1).OnChange(func() { a.scheduleEditorEstimate() })
			ui.Text(c, fmt.Sprintf("%d", int(math.Round(a.editorQuality)))).FontSize(12).TextColor(p.TextPrimary).Width(28).SingleLine()
		})
	})
	ui.Checkbox(c, &a.editorKeepMeta, a.t("imageeditor.export.keep_metadata")).OnChange(func() { a.scheduleEditorEstimate() })
	if a.editorFormat == imageedit.FormatJPEG && a.editorHasTransparency() {
		a.viewEditorSwatches(c)
	}
	estText := a.t("imageeditor.export.estimating")
	if !a.editorEstimateBusy && a.editorEstimate > 0 {
		estText = a.tf("imageeditor.export.estimated_size", formatSize(a.editorEstimate))
	}
	ui.Text(c, estText).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
}

func (a *App) viewEditorExportModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(430).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("imageeditor.export.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		a.viewEditorExportSettingsFields(c)
		canOverwrite := a.editorBaseFormat != "" && a.editorFormat == a.editorBaseFormat
		if !canOverwrite {
			ui.Text(c, a.t("imageeditor.export.format_differs")).FontSize(11.5).TextColor(p.TextMuted)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancel := a.glassActionButton(c, "editor-export-close", a.t("imageeditor.save_as.cancel"), glassControlNeutral)
			if cancel.Clicked() {
				a.editorExportOpen = false
			}
			overwrite := a.glassActionButton(c, "editor-export-overwrite", a.t("imageeditor.export.overwrite"), glassControlAccent).Disabled(!canOverwrite)
			if canOverwrite && overwrite.Clicked() && !a.editorSaving {
				a.editorExportOpen = false
				a.startEditorSave(false)
			}
			saveAs := a.glassActionButton(c, "editor-export-save-as", a.t("imageeditor.export.save_as"), glassControlNeutral)
			if saveAs.Clicked() && !a.editorSaving {
				a.editorExportOpen = false
				a.openEditorSaveAs()
			}
		})
	})
}

func (a *App) viewEditorSaveAsModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Key("editor-save-as-panel").Width(470).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("imageeditor.save_as.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, a.t("imageeditor.save_as.name")).FontSize(12).FontWeight(500).TextColor(p.TextSecondary)
			field := ui.Row(c).FillWidth().Height(34).PaddingX(10).AlignItems(ui.Center).Background(p.BgInput).Border(1, p.BorderStrong).Radius(7)
			field.Children(func() {
				inp := a.styledTextInput(c, &a.editorSaveAsName).OnChange(func() {
					a.editorSaveAsConfirm = false
					a.editorSaveAsErr = ""
				})
				if inp.Submitted() {
					a.submitEditorSaveAs()
				}
			})
			a.highlightFocusedInputFrame(field)
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, a.t("imageeditor.save_as.location")).FontSize(12).FontWeight(500).TextColor(p.TextSecondary)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.editorSaveAsDir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle().Grow(1).MinWidth(0)
				btn := a.glassActionButton(c, "editor-saveas-location", a.t("imageeditor.save_as.change_location"), glassControlNeutral)
				if btn.Clicked() {
					a.openEditorFolderPicker()
				}
			})
		})
		a.viewEditorExportSettingsFields(c)
		if a.editorSaveAsErr != "" {
			ui.Text(c, a.editorSaveAsErr).FontSize(11.5).TextColor(p.AccentDanger)
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancel := a.glassActionButton(c, "editor-saveas-cancel", a.t("imageeditor.save_as.cancel"), glassControlNeutral)
			if cancel.Clicked() && !a.editorSaving {
				a.editorSaveAsOpen = false
				a.editorCloseAfterSave = false
			}
			label := a.t("imageeditor.save_as.save")
			if a.editorSavingAs {
				label = a.t("imageeditor.saving")
			}
			if a.editorSaveAsConfirm {
				label = a.t("imageeditor.save_as.overwrite")
			}
			save := a.glassActionButton(c, "editor-saveas-save", label, glassControlAccent)
			if save.Clicked() && !a.editorSaving {
				a.submitEditorSaveAs()
			}
		})
	})
}

func (a *App) viewEditorFolderModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(420).Padding(18).Gap(10).Children(func() {
		ui.Text(c, a.t("imageeditor.folder.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.editorFolderDir).FontSize(11.5).TextColor(p.TextMuted).SingleLine().TruncateMiddle()
		if p := filepath.Dir(a.editorFolderDir); p != a.editorFolderDir {
			up := a.glassActionButton(c, "editor-folder-up", a.t("imageeditor.folder.up"), glassControlNeutral)
			if up.Clicked() {
				a.editorFolderUp()
			}
		}
		if a.editorFolderErr != "" {
			ui.Text(c, a.editorFolderErr).FontSize(11.5).TextColor(p.AccentDanger)
		}
		ui.Scroll(c).FillWidth().MaxHeight(240).Children(func() {
			list := ui.Column(c).FillWidth().Gap(2)
			list.Children(func() {
				if len(a.editorFolderDirs) == 0 && a.editorFolderErr == "" {
					ui.Text(c, a.t("imageeditor.folder.empty")).FontSize(12).TextColor(p.TextMuted).Padding(6, 4)
				}
				for _, name := range a.editorFolderDirs {
					dirName := name
					row := ui.Row(c.Key("editor-folder-row:" + dirName)).FillWidth().Height(30).PaddingX(8).Radius(6).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if row.Hovered() {
						row.Background(p.BgHover)
					}
					row.Children(func() {
						ui.Icon(c, theme.IconFolder).Size(14, 14).TextColor(p.TextSecondary)
						ui.Text(c, dirName).FontSize(12.5).TextColor(p.TextPrimary).SingleLine().TruncateMiddle()
					})
					if row.Clicked() {
						a.enterEditorFolder(dirName)
					}
				}
			})
		})
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancel := a.glassActionButton(c, "editor-folder-cancel", a.t("imageeditor.folder.cancel"), glassControlNeutral)
			if cancel.Clicked() {
				a.editorFolderOpen = false
			}
			choose := a.glassActionButton(c, "editor-folder-choose", a.t("imageeditor.folder.select"), glassControlAccent)
			if choose.Clicked() {
				a.confirmEditorFolder()
			}
		})
	})
}

func (a *App) viewEditorConflictModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("imageeditor.conflict.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.t("imageeditor.conflict.body")).FontSize(12.5).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancel := a.glassActionButton(c, "editor-conflict-cancel", a.t("imageeditor.conflict.cancel"), glassControlNeutral)
			if cancel.Clicked() {
				a.editorConflictOpen = false
			}
			overwrite := a.glassActionButton(c, "editor-conflict-overwrite", a.t("imageeditor.conflict.overwrite"), glassControlDanger)
			if overwrite.Clicked() {
				a.editorConflictOpen = false
				a.startEditorSave(true)
			}
			saveAs := a.glassActionButton(c, "editor-conflict-saveas", a.t("imageeditor.conflict.save_as"), glassControlAccent)
			if saveAs.Clicked() {
				a.editorConflictOpen = false
				if a.editorFormat != a.editorBaseFormat {
					// keep selected format when not overwriting; open save-as directly
				}
				a.openEditorSaveAs()
			}
		})
	})
}

func (a *App) viewEditorCloseConfirmModal(c *ui.Context) {
	p := a.palette
	name := a.editorInfo.Name
	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("imageeditor.close.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.tf("imageeditor.close.body", name)).FontSize(12.5).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			cancel := a.glassActionButton(c, "editor-close-cancel", a.t("imageeditor.close.cancel"), glassControlNeutral)
			if cancel.Clicked() {
				a.editorCloseConfirm = false
			}
			discard := a.glassActionButton(c, "editor-close-discard", a.t("imageeditor.close.discard"), glassControlDanger)
			if discard.Clicked() {
				a.editorCloseConfirm = false
				a.editorForceClose = true
				a.closeWindow()
			}
			save := a.glassActionButton(c, "editor-close-save", a.t("imageeditor.close.save"), glassControlAccent)
			if save.Clicked() {
				a.editorCloseConfirm = false
				a.editorCloseAfterSave = true
				a.startEditorSave(false)
			}
		})
	})
}

func (a *App) viewEditorErrorModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(420).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("imageeditor.error.title")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.editorErrorMsg).FontSize(12.5).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			ok := a.glassActionButton(c, "editor-error-ok", a.t("imageeditor.error.ok"), glassControlAccent)
			if ok.Clicked() {
				a.editorErrorOpen = false
			}
		})
	})
}

func (a *App) viewPreviewEditAlertModal(c *ui.Context) {
	p := a.palette
	ui.Column(c).Width(380).Padding(18).Gap(12).Children(func() {
		ui.Text(c, a.t("preview.fab_edit")).FontSize(14).FontWeight(600).TextColor(p.TextPrimary)
		ui.Text(c, a.previewEditAlertMsg).FontSize(12.5).TextColor(p.TextSecondary)
		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			ok := a.glassActionButton(c, "preview-edit-alert-ok", a.t("imageeditor.error.ok"), glassControlAccent)
			if ok.Clicked() {
				a.previewEditAlertOpen = false
			}
		})
	})
}

// refreshPreviewTabsForSavedFile reloads any open preview tab showing a file
// that was just written by the image editor.
func (a *App) refreshPreviewTabsForSavedFile(hostID provider.HostID, savedPath string) {
	clean := cleanPathForHost(hostID, savedPath)
	ent, ok := a.statEntryForPreview(hostID, savedPath)
	if !ok {
		return
	}
	reload := func(dirTab *Tab, pt *PreviewTab) {
		if pt == nil || pt.IsChanges || pt.HostID != hostID || cleanPathForHost(hostID, pt.Path) != clean {
			return
		}
		// Editable text previews update themselves on save; reloading them would
		// flash the skeleton and reset the editor cursor/undo history.
		if pt.Plan.Editable || devModeDefaultEditPlugin(pt.Plan.PluginID) {
			return
		}
		wasInspector := pt.ShowInspector
		a.loadPreviewTabEntry(dirTab, pt, ent)
		if wasInspector {
			pt.ShowInspector = true
		}
		if pt.needsWebView() && a.win != nil {
			a.ensureTabWebView(pt)
		}
	}
	for _, dirTab := range a.allTabs() {
		if dirTab == nil {
			continue
		}
		if dirTab.GalleryPreview != nil {
			reload(dirTab, dirTab.GalleryPreview)
		}
		if dirTab.PreviewRoot != nil {
			dirTab.PreviewRoot.walkTabs(func(_ *PreviewPane, pt *PreviewTab) {
				reload(dirTab, pt)
			})
		}
	}
}
