package preview

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/provider"
)

//go:embed image_editor.html
var imageEditorHTML []byte

var (
	ErrEditorConflict       = errors.New("image editor: file was modified externally")
	ErrEditorTargetExists   = errors.New("image editor: target already exists")
	ErrEditorFormatMismatch = errors.New("image editor: format does not match the current file")
	ErrEditorBadTarget      = errors.New("image editor: invalid target path")
	ErrEditorNotFound       = errors.New("image editor: session not found")
	ErrEditorReadOnly       = errors.New("image editor: file is read-only")
	ErrEditorTooLarge       = imageedit.ErrTooLarge
	ErrEditorAnimated       = imageedit.ErrAnimated
	ErrEditorUnsupported    = imageedit.ErrUnsupportedFormat
)

// EditorOpenError explains why a local image cannot be opened in the editor.
type EditorOpenError struct {
	Reason string
	Err    error
}

func (e *EditorOpenError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return "image editor: cannot edit image (" + e.Reason + ")"
}

func (e *EditorOpenError) Unwrap() error { return e.Err }

// ImageEditorInfo is sent to the editor WebView and native window.
type ImageEditorInfo struct {
	SessionID     string `json:"sessionId"`
	Token         string `json:"token"`
	URL           string `json:"-"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Dir           string `json:"dir"`
	Format        string `json:"format"`
	Mime          string `json:"mime"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	HasAlpha      bool   `json:"hasAlpha"`
	Size          int64  `json:"size"`
	ModTimeUnixMs int64  `json:"modTimeUnixMs"`
	Theme         string `json:"theme"`
	Lang          string `json:"lang"`
	MaxPixels     int    `json:"maxPixels"`
	MaxSide       int    `json:"maxSide"`
}

// ImageEditorState is the state pushed by the editor page on every change.
type ImageEditorState struct {
	Ops        []imageedit.Op `json:"ops"`
	CanUndo    bool           `json:"canUndo"`
	CanRedo    bool           `json:"canRedo"`
	Dirty      bool           `json:"dirty"`
	Width      int            `json:"width"`
	Height     int            `json:"height"`
	CropActive bool           `json:"cropActive"`
	ActiveTool string         `json:"activeTool,omitempty"`
	ZoomPct    int            `json:"zoomPct,omitempty"`
}

// ImageEditorSaveOptions selects overwrite vs save-as behavior.
type ImageEditorSaveOptions struct {
	TargetPath string
	Overwrite  bool
	Force      bool
}

// ImageEditorSaveResult describes the file written by a save.
type ImageEditorSaveResult struct {
	Path          string `json:"path"`
	Name          string `json:"name"`
	Dir           string `json:"dir"`
	Format        string `json:"format"`
	Size          int64  `json:"size"`
	ModTimeUnixMs int64  `json:"modTimeUnixMs"`
	SavedAs       bool   `json:"savedAs"`
}

// ImageEditorSession holds one open editor document.
type ImageEditorSession struct {
	ID         string
	Token      string
	HostID     provider.HostID
	Path       string
	Dir        string
	Name       string
	ModTime    time.Time
	Size       int64
	Source     []byte
	Info       imageedit.Info
	Meta       imageedit.Metadata
	BaseFormat string

	mu      sync.Mutex
	closed  bool
	state   ImageEditorState
	onState func(ImageEditorState)

	proxyMu    sync.Mutex
	proxyImg   *image.NRGBA
	proxyPNG   []byte
	proxyScale float64
	proxyErr   error
	proxyDone  bool

	saveMu sync.Mutex
}

type imageInspectCacheEntry struct {
	Size int64
	Mod  int64
	Info imageedit.Info
	Err  string
}

type editorRegistry struct {
	mu       sync.Mutex
	sessions map[string]*ImageEditorSession
	inspect  map[string]imageInspectCacheEntry
}

func newEditorRegistry() *editorRegistry {
	return &editorRegistry{sessions: make(map[string]*ImageEditorSession), inspect: make(map[string]imageInspectCacheEntry)}
}

func randHexID(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// InspectLocalImage inspects a local image for editability, caching by size+mtime.
func (m *Manager) InspectLocalImage(hostID provider.HostID, path string) (imageedit.Info, error) {
	if hostID != "" && hostID != provider.LocalHostID {
		return imageedit.Info{Reason: imageedit.ReasonLocalOnly}, nil
	}
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return imageedit.Info{Reason: imageedit.ReasonUnreadable}, err
	}
	if st.IsDir() {
		return imageedit.Info{Reason: imageedit.ReasonUnsupported}, nil
	}
	reg := m.imageEditors
	if reg == nil {
		return imageedit.Info{Reason: imageedit.ReasonUnreadable}, ErrEditorNotFound
	}
	key := path
	reg.mu.Lock()
	if ent, ok := reg.inspect[key]; ok && ent.Size == st.Size() && ent.Mod == st.ModTime().UnixMilli() {
		reg.mu.Unlock()
		if ent.Err != "" {
			return ent.Info, errors.New(ent.Err)
		}
		return ent.Info, nil
	}
	reg.mu.Unlock()

	info := imageedit.Info{Size: st.Size()}
	var inspectErr error
	if isLocalReadOnly(st.Mode()) {
		info.Reason = imageedit.ReasonReadOnly
	} else {
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			info.Reason = imageedit.ReasonUnreadable
			inspectErr = rerr
		} else {
			info = imageedit.Inspect(data)
			info.Size = st.Size()
		}
	}
	reg.mu.Lock()
	if len(reg.inspect) > 256 {
		reg.inspect = make(map[string]imageInspectCacheEntry)
	}
	ent := imageInspectCacheEntry{Size: st.Size(), Mod: st.ModTime().UnixMilli(), Info: info}
	if inspectErr != nil {
		ent.Err = inspectErr.Error()
	}
	reg.inspect[key] = ent
	reg.mu.Unlock()
	return info, inspectErr
}

func isLocalReadOnly(mode os.FileMode) bool {
	if runtime.GOOS == "windows" {
		return mode.Perm()&0200 == 0
	}
	return mode.Perm()&0222 == 0
}

// OpenImageEditor validates a local image and creates an edit session.
func (m *Manager) OpenImageEditor(hostID provider.HostID, path string) (*ImageEditorInfo, error) {
	if hostID != "" && hostID != provider.LocalHostID {
		return nil, &EditorOpenError{Reason: imageedit.ReasonLocalOnly, Err: errors.New("image editor: only local files are supported")}
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return nil, &EditorOpenError{Reason: imageedit.ReasonUnreadable, Err: ErrEditorBadTarget}
	}
	st, err := os.Stat(clean)
	if err != nil {
		return nil, &EditorOpenError{Reason: imageedit.ReasonUnreadable, Err: err}
	}
	if st.IsDir() {
		return nil, &EditorOpenError{Reason: imageedit.ReasonUnsupported, Err: ErrEditorUnsupported}
	}
	if isLocalReadOnly(st.Mode()) {
		return nil, &EditorOpenError{Reason: imageedit.ReasonReadOnly, Err: ErrEditorReadOnly}
	}
	data, err := os.ReadFile(clean)
	if err != nil {
		return nil, &EditorOpenError{Reason: imageedit.ReasonUnreadable, Err: err}
	}
	info := imageedit.Inspect(data)
	info.Size = st.Size()
	if !info.Editable {
		reason := info.Reason
		if reason == "" {
			reason = imageedit.ReasonUnsupported
		}
		return nil, &EditorOpenError{Reason: reason, Err: imageedit.DescribeError(reason)}
	}
	meta, _, _ := imageedit.ParseMetadata(info.Format, data)
	baseFormat := ""
	if imageedit.IsExportFormat(info.Format) {
		baseFormat = info.Format
	}
	id := randHexID(16)
	tok := randHexID(16)
	sess := &ImageEditorSession{
		ID:         id,
		Token:      tok,
		HostID:     provider.LocalHostID,
		Path:       clean,
		Dir:        filepath.Dir(clean),
		Name:       filepath.Base(clean),
		ModTime:    st.ModTime(),
		Size:       st.Size(),
		Source:     data,
		Info:       info,
		Meta:       meta,
		BaseFormat: baseFormat,
	}
	sess.state = ImageEditorState{Width: info.Width, Height: info.Height}
	reg := m.imageEditors
	if reg == nil {
		return nil, ErrEditorNotFound
	}
	reg.mu.Lock()
	// Drop stale sessions only if an unreasonable amount pile up.
	if len(reg.sessions) >= 32 {
		for sid, old := range reg.sessions {
			old.mu.Lock()
			closed := old.closed
			if closed {
				delete(reg.sessions, sid)
			}
			old.mu.Unlock()
		}
	}
	reg.sessions[id] = sess
	reg.mu.Unlock()

	return m.editorInfoLocked(sess), nil
}

func (m *Manager) editorInfoLocked(s *ImageEditorSession) *ImageEditorInfo {
	theme := m.Theme()
	if theme == "" {
		theme = "dark"
	}
	lang := m.Lang()
	if lang == "" {
		lang = "en"
	}
	s.mu.Lock()
	path, name, dir, mod := s.Path, s.Name, s.Dir, s.ModTime
	info := s.Info
	size := s.Size
	s.mu.Unlock()
	url := fmt.Sprintf("%s/editor/?nonce=%s&session=%s&token=%s&theme=%s&lang=%s",
		m.BaseURL(), m.sessionNonce, s.ID, s.Token, theme, lang)
	return &ImageEditorInfo{
		SessionID:     s.ID,
		Token:         s.Token,
		URL:           url,
		Name:          name,
		Path:          path,
		Dir:           dir,
		Format:        info.Format,
		Mime:          info.Mime,
		Width:         info.Width,
		Height:        info.Height,
		HasAlpha:      info.HasAlpha,
		Size:          size,
		ModTimeUnixMs: mod.UnixMilli(),
		Theme:         theme,
		Lang:          lang,
		MaxPixels:     imageedit.MaxPixels,
		MaxSide:       imageedit.MaxSide,
	}
}

func (m *Manager) editorSession(id string) *ImageEditorSession {
	if m == nil || m.imageEditors == nil || id == "" {
		return nil
	}
	m.imageEditors.mu.Lock()
	defer m.imageEditors.mu.Unlock()
	return m.imageEditors.sessions[id]
}

// EditorInfo returns current session metadata (with refreshed path/modtime after saves).
func (m *Manager) EditorInfo(id string) (*ImageEditorInfo, bool) {
	s := m.editorSession(id)
	if s == nil {
		return nil, false
	}
	return m.editorInfoLocked(s), true
}

// SetEditorOnState registers a callback invoked whenever the editor page pushes state.
func (m *Manager) SetEditorOnState(id string, fn func(ImageEditorState)) bool {
	s := m.editorSession(id)
	if s == nil {
		return false
	}
	s.mu.Lock()
	s.onState = fn
	s.mu.Unlock()
	return true
}

// EditorState returns the last state pushed by the page.
func (m *Manager) EditorState(id string) (ImageEditorState, bool) {
	s := m.editorSession(id)
	if s == nil {
		return ImageEditorState{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.state
	out.Ops = append([]imageedit.Op(nil), s.state.Ops...)
	return out, true
}

// CloseImageEditor releases the session and its cached proxy image.
func (m *Manager) CloseImageEditor(id string) {
	reg := m.imageEditors
	if reg == nil || id == "" {
		return
	}
	reg.mu.Lock()
	s := reg.sessions[id]
	delete(reg.sessions, id)
	reg.mu.Unlock()
	if s != nil {
		s.mu.Lock()
		s.closed = true
		s.onState = nil
		s.mu.Unlock()
		s.proxyMu.Lock()
		s.proxyImg = nil
		s.proxyPNG = nil
		s.proxyDone = false
		s.proxyMu.Unlock()
	}
}

func (m *Manager) CloseAllImageEditors() {
	reg := m.imageEditors
	if reg == nil {
		return
	}
	reg.mu.Lock()
	ids := make([]string, 0, len(reg.sessions))
	for id := range reg.sessions {
		ids = append(ids, id)
	}
	reg.mu.Unlock()
	for _, id := range ids {
		m.CloseImageEditor(id)
	}
}

func (s *ImageEditorSession) proxy() (*image.NRGBA, []byte, float64, error) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if s.proxyDone {
		return s.proxyImg, s.proxyPNG, s.proxyScale, s.proxyErr
	}
	doc, err := imageedit.Decode(s.Source)
	if err != nil {
		s.proxyErr = err
		s.proxyDone = true
		return nil, nil, 0, err
	}
	proxyImg, err := imageedit.MakeProxy(doc, imageedit.ProxyMaxSide)
	if err != nil {
		s.proxyErr = err
		s.proxyDone = true
		return nil, nil, 0, err
	}
	scale := 1.0
	if doc.Info.Width > 0 {
		scale = float64(proxyImg.Rect.Dx()) / float64(doc.Info.Width)
	}
	pngBytes, err := imageedit.EncodeProxyPNG(proxyImg, doc.Meta.ICC)
	if err != nil {
		s.proxyErr = err
		s.proxyDone = true
		return nil, nil, 0, err
	}
	s.proxyImg = proxyImg
	s.proxyPNG = pngBytes
	s.proxyScale = scale
	s.proxyDone = true
	return s.proxyImg, s.proxyPNG, s.proxyScale, nil
}

func (m *Manager) handleEditorSession(r *http.Request) (*ImageEditorSession, bool) {
	sid := r.URL.Query().Get("session")
	tok := r.URL.Query().Get("token")
	if sid == "" || tok == "" {
		return nil, false
	}
	s := m.editorSession(sid)
	if s == nil || s.Token != tok {
		return nil, false
	}
	return s, true
}

func (m *Manager) handleEditorPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := m.handleEditorSession(r); !ok {
		http.Error(w, "invalid editor session", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(imageEditorHTML)
}

func (m *Manager) handleEditorInfo(w http.ResponseWriter, r *http.Request) {
	s, ok := m.handleEditorSession(r)
	if !ok {
		http.Error(w, "invalid editor session", http.StatusForbidden)
		return
	}
	info := m.editorInfoLocked(s)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(info)
}

func (m *Manager) handleEditorSource(w http.ResponseWriter, r *http.Request) {
	s, ok := m.handleEditorSession(r)
	if !ok {
		http.Error(w, "invalid editor session", http.StatusForbidden)
		return
	}
	_, pngBytes, _, err := s.proxy()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngBytes)
}

func (m *Manager) handleEditorState(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s, ok := m.handleEditorSession(r)
	if !ok {
		http.Error(w, "invalid editor session", http.StatusForbidden)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2*1024*1024))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var st ImageEditorState
	if err := json.Unmarshal(body, &st); err != nil {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}
	if len(st.Ops) > 500 {
		http.Error(w, "too many operations", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		http.Error(w, "session closed", http.StatusGone)
		return
	}
	st.Ops = append([]imageedit.Op(nil), st.Ops...)
	s.state = st
	cb := s.onState
	s.mu.Unlock()
	if cb != nil {
		cb(st)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, "{\"ok\":true}")
}

// EstimateEditor estimates the output byte size for the given operations and settings.
func (m *Manager) EstimateEditor(id string, ops []imageedit.Op, opts imageedit.ExportOptions) (int64, error) {
	s := m.editorSession(id)
	if s == nil {
		return 0, ErrEditorNotFound
	}
	proxy, _, scale, err := s.proxy()
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	info := s.Info
	meta := s.Meta
	s.mu.Unlock()
	doc := &imageedit.Document{Info: info, Meta: meta}
	return imageedit.EstimateDocumentBytes(proxy, scale, doc, ops, opts)
}

// SaveEditorImage renders the full-resolution image and writes it to disk.
func (m *Manager) SaveEditorImage(id string, ops []imageedit.Op, opts imageedit.ExportOptions, saveOpts ImageEditorSaveOptions) (ImageEditorSaveResult, error) {
	res := ImageEditorSaveResult{}
	s := m.editorSession(id)
	if s == nil {
		return res, ErrEditorNotFound
	}
	opts, err := imageedit.NormalizeExportOptions(opts)
	if err != nil {
		return res, err
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.Lock()
	sourceBytes := s.Source
	meta := s.Meta
	curPath := s.Path
	curDir := s.Dir
	curName := s.Name
	baseMod := s.ModTime
	baseFormat := s.BaseFormat
	s.mu.Unlock()

	target := curPath
	if !saveOpts.Overwrite {
		if strings.TrimSpace(saveOpts.TargetPath) == "" {
			return res, ErrEditorBadTarget
		}
		target = filepath.Clean(saveOpts.TargetPath)
		if !filepath.IsAbs(target) {
			return res, ErrEditorBadTarget
		}
		baseName := filepath.Base(target)
		if baseName == "" || baseName == "." || baseName == string(filepath.Separator) {
			return res, ErrEditorBadTarget
		}
		if ext := strings.ToLower(filepath.Ext(baseName)); ext != "."+imageedit.ExtForFormat(opts.Format) && !(opts.Format == imageedit.FormatJPEG && (ext == ".jpg" || ext == ".jpeg")) {
			return res, fmt.Errorf("%w: extension %q does not match format %s", ErrEditorBadTarget, ext, opts.Format)
		}
		dir := filepath.Dir(target)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			return res, ErrEditorBadTarget
		}
		if target == curPath {
			saveOpts.Overwrite = true
		}
	}

	targetExists := false
	var targetMod time.Time
	if st, err := os.Stat(target); err == nil {
		targetExists = true
		targetMod = st.ModTime()
	}
	expectedMod := time.Time{}
	if saveOpts.Overwrite {
		if baseFormat == "" || opts.Format != baseFormat {
			return res, ErrEditorFormatMismatch
		}
		if !saveOpts.Force {
			if !targetExists || !targetMod.Truncate(time.Millisecond).Equal(baseMod.Truncate(time.Millisecond)) {
				return res, ErrEditorConflict
			}
			expectedMod = baseMod
		}
	} else {
		if targetExists && !saveOpts.Force {
			return res, ErrEditorTargetExists
		}
		expectedMod = time.Time{}
	}

	// Render and encode into a temporary file so memory stays bounded and the
	// provider can atomically replace the target.
	tmp, err := os.CreateTemp("", "sonar-imageedit-*")
	if err != nil {
		return res, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	doc, err := imageedit.Decode(sourceBytes)
	if err != nil {
		return res, err
	}
	img, err := imageedit.ApplyOps(doc.Base, ops)
	if err != nil {
		return res, err
	}
	if err := imageedit.Encode(tmp, img, meta, opts); err != nil {
		return res, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return res, err
	}

	ctx := context.Background()
	p, ok := m.reg.Get(provider.LocalHostID)
	if !ok {
		return res, errors.New("image editor: local provider unavailable")
	}
	if err := p.WriteFile(ctx, target, tmp, expectedMod); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			return res, ErrEditorConflict
		}
		return res, err
	}
	if !targetExists && runtime.GOOS != "windows" {
		_ = os.Chmod(target, 0o644)
	}
	st, err := os.Stat(target)
	if err != nil {
		return res, err
	}
	format := opts.Format
	newDir := filepath.Dir(target)
	newName := filepath.Base(target)
	// Update the session to point at the saved file.
	s.mu.Lock()
	s.Path = target
	s.Dir = newDir
	s.Name = newName
	s.ModTime = st.ModTime()
	s.Size = st.Size()
	s.BaseFormat = format
	s.Info.Format = format
	s.Info.Mime = imageedit.MimeForFormat(format)
	s.mu.Unlock()

	// Notify listeners so main windows refresh lists and previews.
	m.mu.RLock()
	cbs := make([]func(provider.HostID, string), 0, 1+len(m.onSavedHooks))
	if m.onSaved != nil {
		cbs = append(cbs, m.onSaved)
	}
	for _, fn := range m.onSavedHooks {
		if fn != nil {
			cbs = append(cbs, fn)
		}
	}
	m.mu.RUnlock()
	for _, cb := range cbs {
		cb(provider.LocalHostID, target)
	}
	if !saveOpts.Overwrite && target != curPath {
		_ = curDir
		_ = curName
	}
	res = ImageEditorSaveResult{
		Path:          target,
		Name:          newName,
		Dir:           newDir,
		Format:        format,
		Size:          st.Size(),
		ModTimeUnixMs: st.ModTime().UnixMilli(),
		SavedAs:       !saveOpts.Overwrite,
	}
	return res, nil
}
