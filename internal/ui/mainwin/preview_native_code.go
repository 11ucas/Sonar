package mainwin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// nativeCodeDoc is the in-memory document backing one native Code preview tab.
type nativeCodeDoc struct {
	hostID provider.HostID
	path   string

	buf *editor.Buffer
	st  *editor.State

	meta          preview.TextFileMeta
	editable      bool
	blockedReason string
	isJSON        bool
	wrap          bool
	loaded        bool
	loading       bool
	loadErr       string
	saving        bool
	saveErr       string
	diskMod       time.Time
	loadGen       uint64
	syncQueued    bool
}

type nativeCodeRead struct {
	raw   []byte
	entry provider.Entry
	err   error
}

// previewPlanForEntry upgrades built-in image previews to the native MyGo
// image viewer, the built-in Code and JSON plugins to the native MyGo editor,
// Markdown to the native Markdown preview/editor, and CSV/TSV to the native
// table preview for every host, including read-only locations.
func (a *App) previewPlanForEntry(ent provider.Entry, plan preview.Plan) preview.Plan {
	if next, ok := nativeImagePlanForEntry(ent, plan); ok {
		return next
	}
	if plan.Kind != preview.KindWebView {
		return plan
	}
	switch plan.PluginID {
	case "sonar.code", "sonar.json":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativeCode
		plan.URL = ""
		return plan
	case "sonar.markdown":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativeMarkdown
		plan.URL = ""
		return plan
	case "sonar.pdf":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativePDF
		plan.URL = ""
		return plan
	case "sonar.table":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativeTable
		plan.URL = ""
		plan.Editable = false
		return plan
	case "sonar.excel":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativeExcel
		plan.URL = ""
		plan.Editable = false
		return plan
	case "sonar.word":
		if ent.IsDir || ent.Path == "" {
			return plan
		}
		plan.Kind = preview.KindNativeWord
		plan.URL = ""
		return plan
	default:
		return plan
	}
}

func (a *App) readNativeCode(hostID provider.HostID, path string, entry provider.Entry) nativeCodeRead {
	res := nativeCodeRead{entry: entry}
	p, ok := a.eng.Registry.Get(hostID)
	if !ok || p == nil {
		res.err = errors.New("provider unavailable")
		return res
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rc, _, err := p.OpenRead(ctx, path, provider.ReadRange{})
	if err != nil {
		res.err = err
		return res
	}
	raw, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		res.err = err
		return res
	}
	res.raw = raw
	if st, statErr := p.Stat(ctx, path); statErr == nil {
		res.entry = st
	}
	return res
}

// startNativeCodeLoad begins loading a native code preview asynchronously and
// installs the document on the UI thread.
func (a *App) startNativeCodeLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	doc := &nativeCodeDoc{
		hostID:  ent.HostID,
		path:    pt.Path,
		wrap:    pt.NativeWrap,
		loading: true,
		loadGen: gen,
	}
	pt.nativeCode = doc
	if a.win == nil {
		a.installNativeCode(pt, ent, gen, doc, a.readNativeCode(ent.HostID, pt.Path, ent))
		return
	}
	hostID, path, entry := ent.HostID, pt.Path, ent
	go func() {
		res := a.readNativeCode(hostID, path, entry)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen || pt.nativeCode != doc {
				return
			}
			a.installNativeCode(pt, entry, gen, doc, res)
		})
	}()
}

func (a *App) installNativeCode(pt *PreviewTab, ent provider.Entry, gen uint64, doc *nativeCodeDoc, res nativeCodeRead) {
	if pt == nil || pt.nativeCode != doc || pt.LoadGen != gen {
		return
	}
	doc.loading = false
	if res.err != nil {
		doc.loadErr = res.err.Error()
		a.syncNativeCodeToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}

	decoded := preview.DecodeTextBytes(res.raw, false)
	eol, _ := preview.DetectEOL(decoded.Text)
	editable := !decoded.IsBinary && preview.IsEditableTextEncoding(decoded.Encoding)
	reason := ""
	switch {
	case decoded.IsBinary:
		reason = "binary"
	case !editable:
		reason = "encoding"
	}
	if !pt.Plan.Editable {
		editable = false
		if reason == "" {
			reason = "readonly"
		}
	}
	if reason != "" {
		editable = false
	}

	text := strings.ReplaceAll(strings.ReplaceAll(decoded.Text, "\r\n", "\n"), "\r", "\n")
	buf := editor.NewBuffer(text)
	if lang := editor.LanguageForText(ent.Name, text); lang != nil {
		buf.SetLanguage(lang)
	}

	doc.buf = buf
	doc.meta = preview.TextFileMeta{
		Encoding: decoded.Encoding,
		BOM:      decoded.Encoding == "UTF-8 BOM",
		EOL:      eol,
		Editable: editable,
	}
	doc.editable = editable
	doc.blockedReason = reason
	doc.isJSON = pt.Plan.PluginID == "sonar.json"
	doc.loaded = true
	doc.diskMod = res.entry.ModTime
	if res.entry.Path != "" {
		pt.Plan.Entry = res.entry
	}

	st := &editor.State{
		Buffer:       buf,
		Label:        ent.Name,
		ReadOnly:     !pt.EditMode || !editable,
		SoftWrap:     doc.wrap,
		LineNumbers:  editor.LineNumbersOn,
		GutterDigits: 3,
		Indent:       editor.IndentDetect,
		TabSize:      4,
	}
	st.OnInput = func(ev ui.InputEvent) bool {
		return a.nativeCodeInput(pt, doc, ev)
	}
	doc.st = st

	pt.EditBlockReason = reason
	pt.Dirty = false
	pt.NativeTextBody = nativeTextSnippet(text, 64<<10)
	if reason != "" && pt.EditMode {
		pt.EditMode = false
		a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, false)
	}
	if pt.EditMode && editable && pt.Pinned {
		pt.nativeFocus = true
	}
	a.syncNativeCodeToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeCodeInput(pt *PreviewTab, doc *nativeCodeDoc, ev ui.InputEvent) bool {
	if pt == nil || pt.nativeCode != doc || !doc.loaded {
		return false
	}
	if ev.Kind == ui.InputKeyDown && pt.EditMode && doc.editable && ev.Mods&ui.Cmd != 0 && ev.Key == ui.KeyS {
		a.saveNativeCode(pt, false)
		return true
	}
	switch ev.Kind {
	case ui.InputKeyDown, ui.InputText, ui.InputCompose, ui.InputCommand, ui.InputPointerUp:
		a.queueNativeCodeSync(pt, doc)
	}
	return false
}

func (a *App) queueNativeCodeSync(pt *PreviewTab, doc *nativeCodeDoc) {
	if a.win == nil {
		a.syncNativeCodeState(pt, doc)
		return
	}
	if doc.syncQueued {
		return
	}
	doc.syncQueued = true
	a.win.Update(func() {
		doc.syncQueued = false
		if pt.nativeCode != doc {
			return
		}
		a.syncNativeCodeState(pt, doc)
	})
}

func (a *App) syncNativeCodeState(pt *PreviewTab, doc *nativeCodeDoc) {
	if pt == nil || pt.nativeCode != doc || !doc.loaded || doc.buf == nil {
		return
	}
	dirty := doc.buf.Modified()
	if dirty == pt.Dirty && doc.saveErr == "" {
		return
	}
	pt.Dirty = dirty
	if dirty && pt.EditMode && !pt.Pinned {
		pt.Pinned = true
	}
	a.syncNativeCodeToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) nativeCodeToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	doc := pt.nativeCode
	spec := preview.ToolbarSpec{}
	if pt.EditMode {
		saveDisabled := doc == nil || !doc.loaded || doc.saving || doc.buf == nil || !doc.buf.Modified()
		spec.Primary = append(spec.Primary, preview.ToolbarItem{
			ID: "save", Kind: "button", Icon: "save", Tooltip: a.t("preview.native_save"), Disabled: saveDisabled,
		})
		if doc != nil && doc.isJSON {
			jsonDisabled := doc == nil || !doc.loaded || doc.saving || doc.buf == nil
			spec.Primary = append(spec.Primary,
				preview.ToolbarItem{ID: "format", Kind: "button", Icon: "format", Tooltip: a.t("preview.native_format"), Disabled: jsonDisabled},
				preview.ToolbarItem{ID: "minify", Kind: "button", Icon: "minify", Tooltip: a.t("preview.native_minify"), Disabled: jsonDisabled},
			)
		}
	}
	spec.Primary = append(spec.Primary,
		preview.ToolbarItem{ID: "wrap", Kind: "toggle", Icon: "wrap", Tooltip: a.t("preview.native_wrap"), Active: pt.NativeWrap},
		preview.ToolbarItem{ID: "find", Kind: "button", Icon: "search", Tooltip: a.t("preview.native_find"), Disabled: doc == nil || !doc.loaded},
	)
	if doc != nil && doc.saving {
		spec.Meta = append(spec.Meta, a.t("preview.native_saving"))
	} else if pt.Dirty {
		spec.Meta = append(spec.Meta, a.t("preview.unsaved"))
	}
	if doc != nil && doc.saveErr != "" {
		spec.Meta = append(spec.Meta, doc.saveErr)
	}
	return spec
}

func (a *App) syncNativeCodeToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativeCode {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeCodeToolbarSpec(pt))
}

func (a *App) dispatchNativeCodeToolbarAction(pt *PreviewTab, id string) {
	if pt == nil || pt.nativeCode == nil {
		return
	}
	switch id {
	case "save":
		a.saveNativeCode(pt, false)
	case "wrap":
		pt.NativeWrap = !pt.NativeWrap
		if doc := pt.nativeCode; doc != nil {
			doc.wrap = pt.NativeWrap
			if doc.st != nil {
				doc.st.SoftWrap = doc.wrap
			}
		}
		a.syncNativeCodeToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
	case "find":
		if doc := pt.nativeCode; doc != nil && doc.st != nil {
			doc.st.Run(editor.Find)
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	case "format":
		a.formatNativeJSON(pt, false)
	case "minify":
		a.formatNativeJSON(pt, true)
	}
}

func nativeTextSnippet(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func (a *App) formatNativeJSON(pt *PreviewTab, minify bool) {
	if pt == nil || pt.nativeCode == nil {
		return
	}
	doc := pt.nativeCode
	if !doc.loaded || !doc.editable || doc.saving || doc.buf == nil {
		return
	}
	old := doc.buf.String()
	raw := strings.TrimSpace(old)
	if raw == "" {
		return
	}
	var out bytes.Buffer
	var err error
	if minify {
		err = json.Compact(&out, []byte(raw))
	} else {
		err = json.Indent(&out, []byte(raw), "", "  ")
	}
	if err != nil {
		a.statusNote = a.tf("preview.native_json_invalid", err.Error())
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	next := out.String()
	if strings.HasSuffix(old, "\n") {
		next += "\n"
	}
	if next == old {
		return
	}
	doc.buf.Set(next)
	a.syncNativeCodeState(pt, doc)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) saveNativeCode(pt *PreviewTab, force bool) {
	if pt == nil || pt.nativeCode == nil {
		return
	}
	doc := pt.nativeCode
	if !doc.loaded || !doc.editable || doc.saving || doc.buf == nil {
		return
	}
	if !force && !doc.buf.Modified() {
		return
	}
	version := doc.buf.Version()
	text := doc.buf.String()
	data := preview.NormalizeTextForSave(text, doc.meta)
	expected := doc.diskMod
	if force {
		expected = time.Time{}
	}
	hostID, path := doc.hostID, doc.path
	doc.saving = true
	doc.saveErr = ""
	a.syncNativeCodeToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
	write := func() (provider.Entry, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		p, ok := a.eng.Registry.Get(hostID)
		if !ok || p == nil {
			return provider.Entry{}, errors.New("provider unavailable")
		}
		if err := p.WriteFile(ctx, path, bytes.NewReader(data), expected); err != nil {
			return provider.Entry{}, err
		}
		st, _ := p.Stat(ctx, path)
		return st, nil
	}
	if a.win == nil {
		st, err := write()
		a.finishNativeCodeSave(pt, doc, version, st, err)
		return
	}
	go func() {
		st, err := write()
		a.win.Update(func() {
			a.finishNativeCodeSave(pt, doc, version, st, err)
		})
	}()
}

func (a *App) finishNativeCodeSave(pt *PreviewTab, doc *nativeCodeDoc, version uint64, st provider.Entry, err error) {
	if pt == nil || pt.nativeCode != doc {
		return
	}
	doc.saving = false
	if err != nil {
		if errors.Is(err, provider.ErrConflict) {
			a.syncNativeCodeToolbar(pt)
			if a.win != nil {
				a.win.Invalidate()
			}
			a.confirmThen(&confirmRequest{
				title:       a.t("preview.native_conflict_title"),
				message:     a.t("preview.native_conflict_message"),
				action:      a.t("preview.native_conflict_overwrite"),
				cancel:      a.t("dialog.cancel"),
				destructive: true,
			}, func(ok bool) {
				if ok {
					a.saveNativeCode(pt, true)
				}
			})
			return
		}
		doc.saveErr = err.Error()
		a.statusNote = a.tf("preview.native_save_failed", err.Error())
		a.syncNativeCodeToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	doc.saveErr = ""
	if st.Path != "" {
		pt.Plan.Entry = st
		doc.diskMod = st.ModTime
	} else if next, ok := a.statEntryForPreview(doc.hostID, doc.path); ok {
		pt.Plan.Entry = next
		doc.diskMod = next.ModTime
	}
	if doc.buf != nil {
		if doc.buf.Version() == version {
			doc.buf.MarkSaved()
		}
		pt.Dirty = doc.buf.Modified()
	}
	a.statusNote = a.tf("note.saved", filepath.Base(pt.Path))
	a.reloadVisibleTabs()
	a.refreshDevTabsAfterSave(doc.hostID, doc.path)
	a.syncNativeCodeToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) viewPreviewNativeCode(c *ui.Context, dirTab *Tab, pt *PreviewTab) {
	if pt == nil {
		return
	}
	p := a.palette
	doc := pt.nativeCode
	if doc == nil || !doc.loaded {
		msg := a.t("preview.native_loading")
		if doc != nil && doc.loadErr != "" {
			msg = a.tf("preview.native_load_failed", doc.loadErr)
		}
		ui.Column(c).Fill().Padding(24).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, msg).FontSize(12.5).TextColor(p.TextMuted).TextAlign(ui.Center)
		})
		return
	}
	if doc.st == nil {
		return
	}
	doc.st.ReadOnly = !pt.EditMode || !doc.editable
	doc.st.SoftWrap = doc.wrap

	ui.Column(c).Fill().Children(func() {
		if doc.blockedReason != "" {
			ui.Box(c).FillWidth().Height(26).PaddingX(12).AlignItems(ui.Center).Background(p.BgSidebar).
				BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				ui.Text(c, a.previewEditBlockReasonLabel(doc.blockedReason)).FontSize(11.5).TextColor(p.TextSecondary).SingleLine()
			})
		}
		ed := editor.View(c, doc.st).Fill()
		if pt.nativeFocus && doc.editable && pt.EditMode {
			pt.nativeFocus = false
			ed.Focus()
		}
	})
}
