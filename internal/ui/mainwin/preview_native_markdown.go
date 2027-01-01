package mainwin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/preview"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/ui/theme"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/richtext"
)

type nativeMarkdownMode uint8

const (
	nativeMarkdownPreview nativeMarkdownMode = iota
	nativeMarkdownWYSIWYG
	nativeMarkdownSource
)

// nativeMarkdownDoc is the in-memory state behind one native Markdown preview
// tab. text is always the current LF-normalized Markdown buffer; savedText is
// the last version loaded from or written to disk.
type nativeMarkdownDoc struct {
	hostID provider.HostID
	path   string
	name   string
	mode   nativeMarkdownMode

	loading bool
	loaded  bool
	loadErr string
	saving  bool
	saveErr string

	meta          preview.TextFileMeta
	editable      bool
	blockedReason string
	diskMod       time.Time

	text      string
	savedText string
	wrap      bool

	// savedCanonical caches the canonical rich-text Markdown serialization of
	// savedText so undoing a rich edit back to the saved state clears dirty.
	savedCanonical      string
	savedCanonicalKnown bool

	// Native source editor (editor.Buffer / editor.State), reused while no
	// other mode has changed text.
	srcBuf           *editor.Buffer
	srcSt            *editor.State
	srcBase          string
	sourceSyncQueued bool

	// Native rich-text editor (ui/richtext), rebuilt when another mode has
	// changed text since it was last synchronized.
	richDoc   *richtext.Document
	richBase  string
	richClean richtext.Text
	wyReason  string
	// wyAsSource enters WYSIWYG mode but edits the document with the native
	// source editor because unsupported syntax prevents lossless rich editing.
	wyAsSource       bool
	wyAsSourceReason string
	rawBlocks        int

	// Relative images share a single read/decode per document between the
	// preview and the rich-text editor.
	imageMu        sync.Mutex
	images         map[string]*nativeMarkdownImageEntry
	imageRequested map[string]bool
	imageVersion   uint64

	// Preview presentation and outline.
	mdOpts           markdown.Options
	mdOptsInit       bool
	toc              []nativeMarkdownHeading
	tocOpen          bool
	previewAnchor    string
	previewAnchorVer uint64

	// WYSIWYG controls and transient UI.
	linkOpen   bool
	linkDraft  string
	linkAnchor string
	linkFocus  bool
	focusRich  bool
	focusSrc   bool
	spansVer   int
}

// resetNativeMarkdown drops all native Markdown state, canceling in-flight
// work indirectly through the old document pointer checks on completion.
func (pt *PreviewTab) resetNativeMarkdown() {
	if pt == nil {
		return
	}
	pt.nativeMarkdown = nil
}

// startNativeMarkdownLoad begins reading a Markdown document asynchronously
// and installs it on the UI thread.
func (a *App) startNativeMarkdownLoad(pt *PreviewTab, ent provider.Entry, gen uint64) {
	if pt == nil {
		return
	}
	pt.resetNativeMarkdown()
	name := ent.Name
	if name == "" {
		name = filepath.Base(pt.Path)
	}
	doc := &nativeMarkdownDoc{
		hostID:  ent.HostID,
		path:    pt.Path,
		name:    name,
		mode:    nativeMarkdownPreview,
		loading: true,
		wrap:    pt.NativeWrap,
		images:  map[string]*nativeMarkdownImageEntry{},
	}
	pt.nativeMarkdown = doc
	if a.win == nil {
		a.installNativeMarkdown(pt, ent, gen, doc, a.readNativeCode(ent.HostID, pt.Path, ent))
		return
	}
	hostID, path, entry := ent.HostID, pt.Path, ent
	go func() {
		res := a.readNativeCode(hostID, path, entry)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if pt.LoadGen != gen || pt.nativeMarkdown != doc {
				return
			}
			a.installNativeMarkdown(pt, entry, gen, doc, res)
		})
	}()
}

// applyNativeMarkdownContent decodes raw bytes into doc and resets editors and
// derived state. It does not choose or install a mode.
func (a *App) applyNativeMarkdownContent(pt *PreviewTab, doc *nativeMarkdownDoc, ent provider.Entry, res nativeCodeRead) {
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
	if !pt.Plan.Editable || pt.ReadOnly {
		editable = false
		if reason == "" {
			reason = "readonly"
		}
	}
	if reason != "" {
		editable = false
	}
	text := strings.ReplaceAll(strings.ReplaceAll(decoded.Text, "\r\n", "\n"), "\r", "\n")
	name := ent.Name
	if name == "" {
		name = filepath.Base(pt.Path)
	}
	doc.name = name
	doc.meta = preview.TextFileMeta{
		Encoding: decoded.Encoding,
		BOM:      decoded.Encoding == "UTF-8 BOM",
		EOL:      eol,
		Editable: editable,
	}
	doc.editable = editable
	doc.blockedReason = reason
	doc.text = text
	doc.savedText = text
	doc.savedCanonical = ""
	doc.savedCanonicalKnown = false
	doc.diskMod = res.entry.ModTime
	doc.loaded = true
	doc.loading = false
	doc.loadErr = ""
	doc.saving = false
	doc.saveErr = ""
	doc.srcBuf = nil
	doc.srcSt = nil
	doc.srcBase = ""
	doc.sourceSyncQueued = false
	doc.richDoc = nil
	doc.richBase = ""
	doc.richClean = richtext.Text{}
	doc.wyReason = ""
	doc.wyAsSource = false
	doc.wyAsSourceReason = ""
	doc.rawBlocks = 0
	doc.imageMu.Lock()
	doc.images = map[string]*nativeMarkdownImageEntry{}
	doc.imageRequested = map[string]bool{}
	doc.imageVersion++
	doc.imageMu.Unlock()
	doc.linkOpen = false
	doc.linkDraft = ""
	doc.linkAnchor = ""
	doc.linkFocus = false
	doc.focusRich = false
	doc.focusSrc = false
	doc.toc = nativeMarkdownHeadings(text)
	doc.previewAnchor = ""
	doc.previewAnchorVer++
	if editable {
		doc.wyReason = nativeMarkdownWYSIWYGReason(text, name)
	}
	if res.entry.Path != "" {
		pt.Plan.Entry = res.entry
	}
	pt.EditBlockReason = reason
	pt.NativeTextBody = nativeTextSnippet(text, 64<<10)
	pt.Dirty = false
}

func (a *App) installNativeMarkdown(pt *PreviewTab, ent provider.Entry, gen uint64, doc *nativeMarkdownDoc, res nativeCodeRead) {
	if pt == nil || pt.nativeMarkdown != doc || pt.LoadGen != gen {
		return
	}
	if res.err != nil {
		doc.loading = false
		doc.loadErr = res.err.Error()
		a.syncNativeMarkdownToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	a.applyNativeMarkdownContent(pt, doc, ent, res)
	mode := nativeMarkdownPreview
	if pt.EditMode && doc.editable {
		// Dev Mode enters editing as soon as an editable Markdown file opens.
		// Unsupported syntax falls back to source editing inside WYSIWYG mode
		// instead of disabling WYSIWYG.
		if doc.wyReason == "" && a.ensureNativeMarkdownRich(pt, doc) {
			mode = nativeMarkdownWYSIWYG
			doc.focusRich = true
		} else if a.ensureNativeMarkdownSource(pt, doc) {
			mode = nativeMarkdownWYSIWYG
			doc.wyAsSource = true
			doc.wyAsSourceReason = doc.wyReason
			doc.focusSrc = true
		}
	}
	doc.mode = mode
	pt.EditMode = mode != nativeMarkdownPreview
	if !doc.editable && pt.EditMode {
		pt.EditMode = false
		a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, false)
	}
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// nativeMarkdownUsesSourceEditor reports whether the native source editor is
// currently the editing surface, either in explicit source mode or inside
// WYSIWYG mode's source fallback.
func nativeMarkdownUsesSourceEditor(doc *nativeMarkdownDoc) bool {
	if doc == nil {
		return false
	}
	return doc.mode == nativeMarkdownSource || (doc.mode == nativeMarkdownWYSIWYG && doc.wyAsSource)
}

func (a *App) nativeMarkdownUnavailableReason(doc *nativeMarkdownDoc) string {
	if doc == nil {
		return "readonly"
	}
	if doc.blockedReason != "" {
		return doc.blockedReason
	}
	if doc.wyReason != "" {
		return doc.wyReason
	}
	return ""
}

// setNativeMarkdownMode switches between preview, native WYSIWYG and native
// source. It synchronizes the current editor's text first and reports whether
// the requested mode was entered.
func (a *App) setNativeMarkdownMode(pt *PreviewTab, mode nativeMarkdownMode, user bool) bool {
	if pt == nil || pt.Plan.Kind != preview.KindNativeMarkdown || pt.nativeMarkdown == nil {
		return false
	}
	doc := pt.nativeMarkdown
	if !doc.loaded || doc.loading {
		return false
	}
	if mode == doc.mode {
		return true
	}
	// Flush the active editor into the shared buffer before leaving it.
	a.syncNativeMarkdownActive(pt, doc)
	if mode != nativeMarkdownPreview && !doc.editable {
		a.statusNote = a.previewEditBlockReasonLabel(a.nativeMarkdownUnavailableReason(doc))
		a.refreshNativeMarkdownPresentation(pt, doc)
		return false
	}
	switch mode {
	case nativeMarkdownPreview:
		doc.mode = nativeMarkdownPreview
		doc.wyAsSource = false
		doc.wyAsSourceReason = ""
		doc.linkOpen = false
		doc.focusRich = false
		doc.focusSrc = false
	case nativeMarkdownWYSIWYG:
		reason := nativeMarkdownWYSIWYGReason(doc.text, doc.name)
		doc.wyReason = reason
		doc.linkOpen = false
		if reason != "" {
			// The mode stays WYSIWYG; unsupported syntax edits the native source
			// editor in place instead of disabling or leaving the mode.
			if !a.ensureNativeMarkdownSource(pt, doc) {
				return false
			}
			doc.mode = nativeMarkdownWYSIWYG
			doc.wyAsSource = true
			doc.wyAsSourceReason = reason
			doc.focusSrc = true
			doc.focusRich = false
		} else {
			if !a.ensureNativeMarkdownRich(pt, doc) {
				return false
			}
			doc.mode = nativeMarkdownWYSIWYG
			doc.wyAsSource = false
			doc.wyAsSourceReason = ""
			doc.focusRich = true
			doc.focusSrc = false
		}
		pt.EditMode = true
		if user {
			pt.Pinned = true
			a.markWindowInteracted()
		}
		a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, true)
	case nativeMarkdownSource:
		if !a.ensureNativeMarkdownSource(pt, doc) {
			return false
		}
		doc.mode = nativeMarkdownSource
		doc.wyAsSource = false
		doc.wyAsSourceReason = ""
		doc.linkOpen = false
		doc.focusSrc = true
		doc.focusRich = false
		pt.EditMode = true
		if user {
			pt.Pinned = true
			a.markWindowInteracted()
		}
		a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, true)
	}
	if doc.mode == nativeMarkdownPreview {
		pt.EditMode = false
		a.eng.Preview.SetEditEnabledForToken(pt.Plan.Token, false)
	}
	a.refreshNativeMarkdownPresentation(pt, doc)
	return true
}

func (a *App) refreshNativeMarkdownPresentation(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if pt == nil || doc == nil || pt.nativeMarkdown != doc {
		return
	}
	a.updateNativeMarkdownDirty(pt, doc)
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

func (a *App) updateNativeMarkdownDirty(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if pt == nil || doc == nil {
		return
	}
	dirty := doc.text != doc.savedText
	pt.Dirty = dirty
	if dirty && pt.EditMode && !pt.Pinned {
		pt.Pinned = true
	}
	if doc.editable {
		// Keep the outline and quick eligibility reason in sync with the buffer.
		doc.toc = nativeMarkdownHeadings(doc.text)
	}
}

func (a *App) refreshNativeMarkdownEligibility(doc *nativeMarkdownDoc) {
	if doc == nil {
		return
	}
	if !doc.editable {
		doc.wyReason = ""
		return
	}
	if q := nativeMarkdownQuickReason(doc.text, doc.name); q != "" {
		doc.wyReason = q
	} else if doc.wyReason != "" {
		// The document may have become eligible in source mode; the full
		// round-trip check runs when entering WYSIWYG.
		doc.wyReason = ""
	}
}

func (a *App) syncNativeMarkdownFromSourceState(pt *PreviewTab, doc *nativeMarkdownDoc) bool {
	if doc == nil || doc.srcBuf == nil {
		return false
	}
	text := doc.srcBuf.String()
	if text == doc.text {
		doc.srcBase = text
		return false
	}
	doc.text = text
	doc.srcBase = text
	doc.toc = nativeMarkdownHeadings(text)
	a.refreshNativeMarkdownEligibility(doc)
	a.updateNativeMarkdownDirty(pt, doc)
	a.syncNativeMarkdownToolbar(pt)
	return true
}

func (a *App) ensureNativeMarkdownSource(pt *PreviewTab, doc *nativeMarkdownDoc) bool {
	if doc == nil || !doc.editable {
		return false
	}
	if doc.srcBuf != nil && doc.srcBase == doc.text && doc.srcSt != nil {
		doc.srcSt.ReadOnly = false
		return true
	}
	buf := editor.NewBuffer(doc.text)
	if lang := editor.LanguageForText(doc.name, doc.text); lang != nil {
		buf.SetLanguage(lang)
	}
	buf.MarkSaved()
	st := &editor.State{
		Buffer:       buf,
		Label:        doc.name,
		ReadOnly:     false,
		SoftWrap:     doc.wrap,
		LineNumbers:  editor.LineNumbersOn,
		GutterDigits: 3,
		Indent:       editor.IndentDetect,
		TabSize:      0,
	}
	st.OnInput = func(ev ui.InputEvent) bool {
		return a.nativeMarkdownSourceInput(pt, doc, ev)
	}
	doc.srcBuf = buf
	doc.srcSt = st
	doc.srcBase = doc.text
	return true
}

func (a *App) nativeMarkdownSourceInput(pt *PreviewTab, doc *nativeMarkdownDoc, ev ui.InputEvent) bool {
	if pt == nil || doc == nil || pt.nativeMarkdown != doc || !doc.loaded || !nativeMarkdownUsesSourceEditor(doc) {
		return false
	}
	if ev.Kind == ui.InputKeyDown && ev.Mods&(ui.Cmd|ui.Ctrl) != 0 && ev.Key == ui.KeyS {
		a.saveNativeMarkdown(pt, false)
		return true
	}
	switch ev.Kind {
	case ui.InputKeyDown, ui.InputText, ui.InputCompose, ui.InputCommand, ui.InputPointerUp:
		a.queueNativeMarkdownSourceSync(pt, doc)
	}
	return false
}

func (a *App) queueNativeMarkdownSourceSync(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if a.win == nil {
		a.syncNativeMarkdownFromSourceState(pt, doc)
		return
	}
	if doc.sourceSyncQueued {
		return
	}
	doc.sourceSyncQueued = true
	a.win.Update(func() {
		doc.sourceSyncQueued = false
		if pt.nativeMarkdown != doc || !nativeMarkdownUsesSourceEditor(doc) {
			return
		}
		if a.syncNativeMarkdownFromSourceState(pt, doc) {
			a.win.Invalidate()
		}
	})
}

func (a *App) nativeMarkdownToolbarSpec(pt *PreviewTab) preview.ToolbarSpec {
	doc := pt.nativeMarkdown
	spec := preview.ToolbarSpec{}
	if doc == nil || !doc.loaded {
		return spec
	}
	switch {
	case doc.mode == nativeMarkdownPreview:
		spec.Primary = append(spec.Primary, preview.ToolbarItem{ID: "outline", Kind: "toggle", Icon: "outline", Tooltip: a.t("preview.md_toc"), Active: doc.tocOpen})
	case nativeMarkdownUsesSourceEditor(doc):
		spec.Primary = append(spec.Primary,
			preview.ToolbarItem{ID: "save", Kind: "button", Icon: "save", Tooltip: a.t("preview.native_save"), Disabled: doc.saving || !pt.Dirty},
			preview.ToolbarItem{ID: "wrap", Kind: "toggle", Icon: "wrap", Tooltip: a.t("preview.native_wrap"), Active: doc.wrap},
			preview.ToolbarItem{ID: "find", Kind: "button", Icon: "search", Tooltip: a.t("preview.native_find"), Disabled: doc.srcSt == nil},
		)
	case doc.mode == nativeMarkdownWYSIWYG:
		spec.Primary = append(spec.Primary, preview.ToolbarItem{ID: "save", Kind: "button", Icon: "save", Tooltip: a.t("preview.native_save"), Disabled: doc.saving || !pt.Dirty})
	}
	if doc.saving {
		spec.Meta = append(spec.Meta, a.t("preview.native_saving"))
	} else if pt.Dirty {
		spec.Meta = append(spec.Meta, a.t("preview.unsaved"))
	}
	if doc.saveErr != "" {
		spec.Meta = append(spec.Meta, doc.saveErr)
	}
	return spec
}

func (a *App) syncNativeMarkdownToolbar(pt *PreviewTab) {
	if pt == nil || pt.Plan.Token == "" || pt.Plan.Kind != preview.KindNativeMarkdown {
		return
	}
	_ = a.eng.Preview.SetToolbar(pt.Plan.Token, a.nativeMarkdownToolbarSpec(pt))
}

func (a *App) dispatchNativeMarkdownToolbarAction(pt *PreviewTab, id string) {
	if pt == nil || pt.nativeMarkdown == nil {
		return
	}
	doc := pt.nativeMarkdown
	switch id {
	case "outline":
		doc.tocOpen = !doc.tocOpen
		a.syncNativeMarkdownToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
	case "save":
		a.saveNativeMarkdown(pt, false)
	case "wrap":
		doc.wrap = !doc.wrap
		pt.NativeWrap = doc.wrap
		if doc.srcSt != nil {
			doc.srcSt.SoftWrap = doc.wrap
		}
		a.syncNativeMarkdownToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
	case "find":
		if doc.srcSt != nil && nativeMarkdownUsesSourceEditor(doc) {
			doc.srcSt.Run(editor.Find)
			if a.win != nil {
				a.win.Invalidate()
			}
		}
	}
}

// syncNativeMarkdownActive flushes the active editor into doc.text. It is
// used before saving and when leaving an editing mode.
func (a *App) syncNativeMarkdownActive(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if doc == nil {
		return
	}
	if nativeMarkdownUsesSourceEditor(doc) {
		a.syncNativeMarkdownFromSourceState(pt, doc)
	} else if doc.mode == nativeMarkdownWYSIWYG {
		a.syncNativeMarkdownFromRichState(pt, doc)
	}
}

func (a *App) saveNativeMarkdown(pt *PreviewTab, force bool) {
	if pt == nil || pt.nativeMarkdown == nil {
		return
	}
	doc := pt.nativeMarkdown
	if !doc.loaded || !doc.editable || doc.saving {
		return
	}
	a.syncNativeMarkdownActive(pt, doc)
	if !force && doc.text == doc.savedText {
		a.syncNativeMarkdownToolbar(pt)
		return
	}
	sent := doc.text
	data := preview.NormalizeTextForSave(sent, doc.meta)
	expected := doc.diskMod
	if force {
		expected = time.Time{}
	}
	hostID, path := doc.hostID, doc.path
	doc.saving = true
	doc.saveErr = ""
	a.syncNativeMarkdownToolbar(pt)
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
		a.finishNativeMarkdownSave(pt, doc, sent, st, err)
		return
	}
	go func() {
		st, err := write()
		a.win.Update(func() {
			a.finishNativeMarkdownSave(pt, doc, sent, st, err)
		})
	}()
}

func (a *App) finishNativeMarkdownSave(pt *PreviewTab, doc *nativeMarkdownDoc, sent string, st provider.Entry, err error) {
	if pt == nil || pt.nativeMarkdown != doc {
		return
	}
	doc.saving = false
	if err != nil {
		if errors.Is(err, provider.ErrConflict) {
			a.syncNativeMarkdownToolbar(pt)
			if a.win != nil {
				a.win.Invalidate()
			}
			a.confirmThen(&confirmRequest{
				title:       a.t("preview.native_conflict_title"),
				message:     a.t("preview.md_conflict_message"),
				middle:      a.t("preview.md_conflict_reload"),
				action:      a.t("preview.md_conflict_overwrite"),
				cancel:      a.t("dialog.cancel"),
				destructive: true,
				onMiddle: func() {
					a.reloadNativeMarkdown(pt, doc)
				},
			}, func(ok bool) {
				if ok {
					a.saveNativeMarkdown(pt, true)
				}
			})
			return
		}
		doc.saveErr = err.Error()
		a.statusNote = a.tf("preview.native_save_failed", err.Error())
		a.syncNativeMarkdownToolbar(pt)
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
	doc.savedText = sent
	doc.savedCanonical = ""
	doc.savedCanonicalKnown = false
	if doc.srcBuf != nil && doc.srcBuf.String() == sent {
		doc.srcBuf.MarkSaved()
	}
	a.updateNativeMarkdownDirty(pt, doc)
	a.statusNote = a.tf("note.saved", filepath.Base(pt.Path))
	a.reloadVisibleTabs()
	a.refreshDevTabsAfterSave(doc.hostID, doc.path)
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// reloadNativeMarkdown re-reads the file after a save conflict, discarding
// unsaved edits in the tab while preserving its current editing mode where
// the new content still supports it.
func (a *App) reloadNativeMarkdown(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if pt == nil || doc == nil || pt.nativeMarkdown != doc {
		return
	}
	hostID, path, entry := doc.hostID, doc.path, pt.Plan.Entry
	if a.win == nil {
		a.applyNativeMarkdownReload(pt, doc, entry, a.readNativeCode(hostID, path, entry))
		return
	}
	go func() {
		res := a.readNativeCode(hostID, path, entry)
		a.win.Update(func() {
			if pt.nativeMarkdown != doc {
				return
			}
			a.applyNativeMarkdownReload(pt, doc, entry, res)
		})
	}()
}

func (a *App) applyNativeMarkdownReload(pt *PreviewTab, doc *nativeMarkdownDoc, ent provider.Entry, res nativeCodeRead) {
	if res.err != nil {
		doc.saveErr = res.err.Error()
		a.statusNote = a.tf("preview.native_load_failed", res.err.Error())
		a.syncNativeMarkdownToolbar(pt)
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	oldMode := doc.mode
	a.applyNativeMarkdownContent(pt, doc, ent, res)
	mode := oldMode
	if !doc.editable {
		mode = nativeMarkdownPreview
	}
	switch mode {
	case nativeMarkdownWYSIWYG:
		if doc.wyReason != "" {
			if !a.ensureNativeMarkdownSource(pt, doc) {
				mode = nativeMarkdownPreview
				break
			}
			doc.wyAsSource = true
			doc.wyAsSourceReason = doc.wyReason
			doc.focusSrc = true
			doc.focusRich = false
		} else if a.ensureNativeMarkdownRich(pt, doc) {
			doc.wyAsSource = false
			doc.wyAsSourceReason = ""
			doc.focusRich = true
			doc.focusSrc = false
		} else if a.ensureNativeMarkdownSource(pt, doc) {
			doc.wyReason = "unstable"
			doc.wyAsSource = true
			doc.wyAsSourceReason = doc.wyReason
			doc.focusSrc = true
		} else {
			mode = nativeMarkdownPreview
		}
	case nativeMarkdownSource:
		if !a.ensureNativeMarkdownSource(pt, doc) {
			mode = nativeMarkdownPreview
		} else {
			doc.focusSrc = true
		}
	}
	doc.mode = mode
	pt.EditMode = mode != nativeMarkdownPreview
	if mode != nativeMarkdownWYSIWYG {
		doc.wyAsSource = false
		doc.wyAsSourceReason = ""
	}
	a.syncNativeMarkdownToolbar(pt)
	if a.win != nil {
		a.win.Invalidate()
	}
}

// handleNativeMarkdownLink opens a link clicked in the native preview or in
// the rich-text editor (after the editor checks Cmd/Ctrl).
func (a *App) handleNativeMarkdownLink(pt *PreviewTab, doc *nativeMarkdownDoc, rawURL string) {
	if pt == nil || doc == nil || pt.nativeMarkdown != doc {
		return
	}
	url := strings.TrimSpace(rawURL)
	if url == "" {
		return
	}
	if strings.HasPrefix(url, "#") {
		doc.previewAnchor = strings.TrimPrefix(url, "#")
		doc.previewAnchorVer++
		if a.win != nil {
			a.win.Invalidate()
		}
		return
	}
	low := strings.ToLower(url)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "mailto:") {
		a.openExternalURL(url)
		return
	}
	if strings.Contains(url, "://") || strings.HasPrefix(low, "mailto:") || strings.HasPrefix(url, "//") || strings.HasPrefix(url, "/") {
		return
	}
	target, err := a.eng.Preview.ResolveRelativeTarget(doc.hostID, doc.path, url)
	if err != nil {
		return
	}
	ent, ok := a.statEntryForPreview(doc.hostID, target)
	if !ok {
		ent = provider.Entry{HostID: doc.hostID, Path: target, Name: filepath.Base(target), Ext: filepath.Ext(target)}
	}
	a.openFileInNewPreviewTab(ent)
}

func (a *App) ensureNativeMarkdownOptions(pt *PreviewTab, doc *nativeMarkdownDoc) {
	if doc.mdOptsInit {
		return
	}
	doc.mdOptsInit = true
	doc.mdOpts.Extensions = parser.GFM | parser.ExtFootnotes | parser.ExtMath | parser.ExtDollarMath | parser.ExtAlerts
	doc.mdOpts.EnableFrontmatter()
	doc.mdOpts.LoadImage = func(url string) (ui.ImageSource, error) {
		return a.getNativeMarkdownImage(doc, url)
	}
	doc.mdOpts.OnLink = func(url string) {
		a.handleNativeMarkdownLink(pt, doc, url)
	}
}

func (a *App) nativeMarkdownTheme() *markdown.Theme {
	base := markdown.DefaultTheme(a.uiTheme)
	p := a.palette
	th := *base
	th.FontSize = 14
	th.LineHeight = 1.72
	th.CodeLineHeight = 1.55
	th.CodeSize = 12.5 / 14.0
	th.BlockSpacing = 0.7
	th.ItemSpacing = 0.22
	th.ListIndent = 1.55
	th.Text = p.TextPrimary
	th.Muted = p.TextMuted
	th.Link = p.AccentInfo
	th.Strong = p.TextPrimary
	th.StrongWeight = 650
	th.Code = p.TextPrimary
	th.CodeBackground = p.BgActive
	th.CodeBlockBackground = p.BgSidebar
	th.CodeBlockBorder = p.BorderSubtle
	th.CodeBlockRadius = 8
	th.CodeBlockPadding = 0.9
	th.QuoteBar = p.BorderStrong
	th.QuoteText = p.TextSecondary
	th.Rule = p.BorderSubtle
	th.TableBorder = p.BorderDefault
	th.TableHeader = p.BgSidebar
	th.TableStripe = ui.Transparent
	th.TableMaxColumn = 24
	th.Mark = p.AccentInfo.Alpha(0.22)
	th.Checkbox = p.TextPrimary
	sizes := [6]float32{22.0 / 14.0, 17.0 / 14.0, 14.5 / 14.0, 13.5 / 14.0, 13.5 / 14.0, 13.5 / 14.0}
	weights := [6]int{650, 600, 600, 600, 600, 600}
	tops := [6]float32{0, 1.5, 1.2, 0.95, 0.85, 0.85}
	bottoms := [6]float32{0.6, 0.45, 0.35, 0.3, 0.25, 0.25}
	for i := range th.Headings {
		col := p.TextPrimary
		if i >= 3 {
			col = p.TextSecondary
		}
		th.Headings[i] = markdown.HeadingStyle{Size: sizes[i], Weight: weights[i], Color: col, Top: tops[i], Bottom: bottoms[i], Rule: i == 0 || i == 1}
	}
	return &th
}

func (a *App) viewPreviewNativeMarkdown(c *ui.Context, pt *PreviewTab) {
	if pt == nil {
		return
	}
	p := a.palette
	doc := pt.nativeMarkdown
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
	switch {
	case doc.mode == nativeMarkdownWYSIWYG && doc.wyAsSource:
		if doc.srcSt == nil {
			a.ensureNativeMarkdownSource(pt, doc)
		}
		a.viewNativeMarkdownSourceEditor(c, pt, doc, true)
	case doc.mode == nativeMarkdownWYSIWYG:
		a.viewNativeMarkdownWYSIWYG(c, pt, doc)
	case doc.mode == nativeMarkdownSource:
		a.viewNativeMarkdownSourceEditor(c, pt, doc, false)
	default:
		a.viewNativeMarkdownPreview(c, pt, doc)
	}
}

func (a *App) viewNativeMarkdownPreview(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) {
	a.ensureNativeMarkdownOptions(pt, doc)
	doc.mdOpts.Anchor = doc.previewAnchor
	doc.mdOpts.AnchorVersion = doc.previewAnchorVer
	doc.mdOpts.Theme = a.nativeMarkdownTheme()

	ui.Row(c.Key(fmt.Sprintf("native-md-preview:%d", pt.ID))).Fill().Children(func() {
		if doc.tocOpen {
			a.viewNativeMarkdownTOC(c, pt, doc)
		}
		ui.Scroll(c.Key(fmt.Sprintf("native-md-scroll:%d", pt.ID))).Fill().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c.Key(fmt.Sprintf("native-md-column:%d", pt.ID))).Width(860).MaxWidthPercent(100).Padding(22, 28, 84, 28).AlignItems(ui.Stretch).Children(func() {
					markdown.View(c, doc.text, &doc.mdOpts)
				})
			})
		})
	})
}

func (a *App) viewNativeMarkdownTOC(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc) {
	p := a.palette
	panel := ui.Column(c.Key(fmt.Sprintf("native-md-toc:%d", pt.ID))).Width(210).FillHeight().Shrink(0).
		Background(p.BgSidebar).BorderWidth(0, 0, 0, 1).BorderColor(p.BorderSubtle)
	panel.Children(func() {
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Padding(12, 10, 70, 10).Gap(2).Children(func() {
				ui.Text(c, a.t("preview.md_toc")).FontSize(11).FontWeight(600).TextColor(p.TextMuted).Padding(0, 6, 6, 6)
				if len(doc.toc) == 0 {
					ui.Text(c, a.t("preview.md_toc_empty")).FontSize(12).TextColor(p.TextMuted).Padding(6)
					return
				}
				for _, h := range doc.toc {
					indent := float32(6 + (h.Level-1)*10)
					it := ui.ButtonBase(c).FillWidth().Height(26).Padding(0, 6).Radius(5).AlignItems(ui.Center).Justify(ui.Start)
					if it.Hovered() {
						it.Background(p.BgHover)
					}
					it.Children(func() {
						ui.Text(c, h.Text).FontSize(12).TextColor(p.TextSecondary).SingleLine().PaddingLeft(indent).Grow(1).MinWidth(0)
					})
					if it.Clicked() {
						doc.previewAnchor = h.Slug
						doc.previewAnchorVer++
						if a.win != nil {
							a.win.Invalidate()
						}
					}
				}
			})
		})
	})
}

func (a *App) viewNativeMarkdownSourceEditor(c *ui.Context, pt *PreviewTab, doc *nativeMarkdownDoc, fallback bool) {
	if doc.srcSt == nil {
		return
	}
	doc.srcSt.ReadOnly = false
	doc.srcSt.SoftWrap = doc.wrap
	p := a.palette
	ui.Column(c.Key(fmt.Sprintf("native-md-src:%d", pt.ID))).Fill().Children(func() {
		if fallback {
			reason := doc.wyAsSourceReason
			if reason == "" {
				reason = doc.wyReason
			}
			ui.Row(c).FillWidth().Height(30).PaddingX(12).Gap(6).AlignItems(ui.Center).
				Background(p.BgSidebar).BorderWidth(0, 0, 1, 0).BorderColor(p.BorderSubtle).Children(func() {
				ui.Icon(c, theme.IconInfo).Size(13, 13).TextColor(p.TextMuted)
				ui.Text(c, a.tf("preview.md_wy_fallback_banner", a.nativeMarkdownWYSIWYGReasonLabel(reason))).
					FontSize(11.5).TextColor(p.TextSecondary).SingleLine().Grow(1).MinWidth(0)
			})
		}
		body := ui.Column(c.Key(fmt.Sprintf("native-md-src-body:%d", pt.ID))).Fill()
		body.Children(func() {
			ed := editor.View(c, doc.srcSt).Fill()
			if doc.focusSrc {
				doc.focusSrc = false
				ed.Focus()
			}
		})
	})
}

func (a *App) nativeMarkdownWYSIWYGReasonLabel(reason string) string {
	switch reason {
	case "mdx":
		return a.t("preview.md_wy_mdx")
	case "too_large":
		return a.t("preview.md_wy_too_large")
	case "frontmatter":
		return a.t("preview.md_wy_frontmatter")
	case "footnotes":
		return a.t("preview.md_wy_footnotes")
	case "reference_links":
		return a.t("preview.md_wy_reference_links")
	case "inline_html", "html_block":
		return a.t("preview.md_wy_html")
	case "callout":
		return a.t("preview.md_wy_callout")
	case "math":
		return a.t("preview.md_wy_math")
	case "mermaid":
		return a.t("preview.md_wy_mermaid")
	case "code_info":
		return a.t("preview.md_wy_code_info")
	case "ordered_start":
		return a.t("preview.md_wy_ordered_start")
	case "binary":
		return a.t("preview.edit_blocked_binary")
	case "encoding":
		return a.t("preview.edit_blocked_encoding")
	case "readonly":
		return a.t("preview.fab_edit_readonly")
	default:
		return a.t("preview.md_wy_unstable")
	}
}

// viewNativeMarkdownModeControl renders the Markdown-only three-state segment:
// preview, native rich-text editing (WYSIWYG), and native source editing.
func (a *App) viewNativeMarkdownModeControl(c *ui.Context, dirTab *Tab, pane *PreviewPane, pt *PreviewTab) {
	if pt == nil || !a.previewHasModeControl(pt) {
		return
	}
	p := a.palette
	doc := pt.nativeMarkdown
	loaded := doc != nil && doc.loaded
	editable := loaded && doc.editable
	blockReason := a.nativeMarkdownUnavailableReason(doc)
	srcDisabled := !editable
	// WYSIWYG is only disabled when the file cannot be edited at all;
	// unsupported syntax edits the native source inside WYSIWYG mode.
	wyDisabled := !editable
	previewTip := a.t("preview.tab_preview")
	wyTip := a.t("preview.md_wysiwyg")
	srcTip := a.t("preview.tab_source")
	if !loaded {
		loading := a.t("preview.native_loading")
		wyTip, srcTip = loading, loading
	} else if !editable {
		reason := a.previewEditBlockReasonLabel(blockReason)
		wyTip, srcTip = reason, reason
	}
	previewActive := true
	wyActive := false
	srcActive := false
	if loaded {
		switch doc.mode {
		case nativeMarkdownWYSIWYG:
			previewActive, wyActive = false, true
		case nativeMarkdownSource:
			previewActive, srcActive = false, true
		}
	}
	grp := fmt.Sprintf("native-md-mode:%d", pt.ID)
	box := ui.Row(c).Height(28).Padding(1).Radius(6).Gap(1).
		Background(p.BgCanvas).Border(1, p.BorderSubtle).AlignItems(ui.Center)
	box.Children(func() {
		if a.previewToolbarSegIcon(c, grp, "preview", theme.IconPreview, previewTip, previewActive, false).Clicked() {
			if loaded {
				a.focusPaneForTab(dirTab)
				dirTab.ActivePreviewPaneID = pane.ID
				a.setNativeMarkdownMode(pt, nativeMarkdownPreview, true)
			}
		}
		if a.previewToolbarSegIcon(c, grp, "wysiwyg", theme.IconEdit, wyTip, wyActive, wyDisabled).Clicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			a.setNativeMarkdownMode(pt, nativeMarkdownWYSIWYG, true)
		}
		if a.previewToolbarSegIcon(c, grp, "source", theme.IconCode, srcTip, srcActive, srcDisabled).Clicked() {
			a.focusPaneForTab(dirTab)
			dirTab.ActivePreviewPaneID = pane.ID
			a.setNativeMarkdownMode(pt, nativeMarkdownSource, true)
		}
	})
}
