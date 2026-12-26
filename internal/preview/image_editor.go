package preview

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/imageedit"
	"github.com/11ucas/sonar/internal/provider"
)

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

// ImageEditorInfo describes one image editor session to the native window.
type ImageEditorInfo struct {
	SessionID     string `json:"sessionId"`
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
	MaxPixels     int    `json:"maxPixels"`
	MaxSide       int    `json:"maxSide"`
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

	mu     sync.Mutex
	closed bool

	proxyMu    sync.Mutex
	proxyImg   *image.NRGBA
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
	sess := &ImageEditorSession{
		ID:         id,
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
	s.mu.Lock()
	path, name, dir, mod := s.Path, s.Name, s.Dir, s.ModTime
	info := s.Info
	size := s.Size
	s.mu.Unlock()
	return &ImageEditorInfo{
		SessionID:     s.ID,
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
		s.mu.Unlock()
		s.proxyMu.Lock()
		s.proxyImg = nil
		s.proxyScale = 0
		s.proxyErr = nil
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

func (s *ImageEditorSession) proxy() (*image.NRGBA, float64, error) {
	s.proxyMu.Lock()
	defer s.proxyMu.Unlock()
	if s.proxyDone {
		return s.proxyImg, s.proxyScale, s.proxyErr
	}
	doc, err := imageedit.Decode(s.Source)
	if err != nil {
		s.proxyErr = err
		s.proxyDone = true
		return nil, 0, err
	}
	proxyImg, err := imageedit.MakeProxy(doc, imageedit.ProxyMaxSide)
	if err != nil {
		s.proxyErr = err
		s.proxyDone = true
		return nil, 0, err
	}
	scale := 1.0
	if doc.Info.Width > 0 {
		scale = float64(proxyImg.Rect.Dx()) / float64(doc.Info.Width)
	}
	s.proxyImg = proxyImg
	s.proxyScale = scale
	s.proxyDone = true
	return s.proxyImg, s.proxyScale, nil
}

// EditorPreviewImage returns the cached interactive preview pixels and their
// scale relative to the full-resolution image for the native editor window.
// Callers must treat the returned image as read-only.
func (m *Manager) EditorPreviewImage(id string) (*image.NRGBA, float64, error) {
	s := m.editorSession(id)
	if s == nil {
		return nil, 0, ErrEditorNotFound
	}
	return s.proxy()
}

// EstimateEditor estimates the output byte size for the given operations and settings.
func (m *Manager) EstimateEditor(id string, ops []imageedit.Op, opts imageedit.ExportOptions) (int64, error) {
	s := m.editorSession(id)
	if s == nil {
		return 0, ErrEditorNotFound
	}
	proxy, scale, err := s.proxy()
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
