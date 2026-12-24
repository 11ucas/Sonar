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

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/shortcut"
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
	if pt == nil || !pt.isMediaImage() {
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
