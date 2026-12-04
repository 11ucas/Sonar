package preview

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/plugins"
)

// Kind determines how the right preview pane renders the current selection.
type Kind int

const (
	KindNative  Kind = iota // Directory summary, metadata, or unsupported binary
	KindWebView             // Embedded ui.WebView running a built-in or user plugin
	KindCLI                 // Local CLI adapter output rendered in universal shell
)

// Manifest defines a VSCode-style WebView preview plugin.
type Manifest struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	Entry        string `json:"entry"`
	Priority     int    `json:"priority"`
	Match        struct {
		Extensions   []string `json:"extensions"`
		MimePrefixes []string `json:"mimePrefixes"`
		Filenames    []string `json:"filenames"`
	} `json:"match"`
	Capabilities struct {
		Editable  bool `json:"editable"`
		Streaming bool `json:"streaming"`
	} `json:"capabilities"`
	Permissions []string `json:"permissions"`
}

func (m *Manifest) HasPermission(perm string) bool {
	for _, p := range m.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

type loadedPlugin struct {
	manifest Manifest
	fsys     fs.FS // root of this plugin's files
	builtin  bool
}

// Plan is the resolved preview decision for a given file entry.
type Plan struct {
	Kind       Kind
	PluginID   string
	PluginName string
	Editable   bool
	Token      string
	URL        string
	Entry      provider.Entry
	CLIAdapter *config.CLIAdapterConfig
}

// ActiveTarget stores the currently authorized file for the sandboxed WebView plugin.
type ActiveTarget struct {
	Token       string
	HostID      provider.HostID
	Path        string
	Entry       provider.Entry
	PluginID    string
	EditEnabled bool
	CLIAdapter  *config.CLIAdapterConfig
}

// Manager resolves preview plugins and hosts the authenticated Loopback Bridge HTTP server.
type Manager struct {
	reg         *provider.Registry
	plugins     []*loadedPlugin
	byID        map[string]*loadedPlugin
	cliAdapters []config.CLIAdapterConfig

	sessionNonce string
	addr         string
	server       *http.Server

	mu           sync.RWMutex
	theme        string // "dark" | "light"
	active       ActiveTarget
	targets      map[string]ActiveTarget
	targetOrder  []string
	onSaved      func(hostID provider.HostID, path string)
	nextSavedID  uint64
	onSavedHooks map[uint64]func(hostID provider.HostID, path string)
}

func NewManager(reg *provider.Registry, userPluginsDir string, cliAdapters []config.CLIAdapterConfig, initialTheme string) (*Manager, error) {
	nonceBytes := make([]byte, 24)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	if initialTheme != "light" {
		initialTheme = "dark"
	}
	m := &Manager{
		reg:          reg,
		byID:         make(map[string]*loadedPlugin),
		cliAdapters:  cliAdapters,
		sessionNonce: hex.EncodeToString(nonceBytes),
		theme:        initialTheme,
		targets:      make(map[string]ActiveTarget),
		onSavedHooks: make(map[uint64]func(hostID provider.HostID, path string)),
	}
	m.loadBuiltinPlugins()
	if userPluginsDir != "" {
		m.loadUserPlugins(userPluginsDir)
	}
	sort.SliceStable(m.plugins, func(i, j int) bool {
		return m.plugins[i].manifest.Priority > m.plugins[j].manifest.Priority
	})
	if err := m.startServer(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) SetOnSaved(fn func(hostID provider.HostID, path string)) {
	m.mu.Lock()
	m.onSaved = fn
	m.mu.Unlock()
}

// AddOnSaved registers a save notification listener for a window and returns an unsubscribe function.
func (m *Manager) AddOnSaved(fn func(hostID provider.HostID, path string)) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	if m.onSavedHooks == nil {
		m.onSavedHooks = make(map[uint64]func(hostID provider.HostID, path string))
	}
	m.nextSavedID++
	id := m.nextSavedID
	m.onSavedHooks[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.onSavedHooks, id)
		m.mu.Unlock()
	}
}

func (m *Manager) SetTheme(theme string) {
	if theme != "light" {
		theme = "dark"
	}
	m.mu.Lock()
	m.theme = theme
	m.mu.Unlock()
}

func (m *Manager) Theme() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.theme
}

func (m *Manager) SetEditEnabled(enabled bool) {
	m.mu.Lock()
	m.active.EditEnabled = enabled
	if m.active.Token != "" && m.targets != nil {
		if t, ok := m.targets[m.active.Token]; ok {
			t.EditEnabled = enabled
			m.targets[m.active.Token] = t
		}
	}
	m.mu.Unlock()
}

// SetEditEnabledForToken toggles edit mode for a specific window's active preview token.
func (m *Manager) SetEditEnabledForToken(token string, enabled bool) {
	if token == "" {
		m.SetEditEnabled(enabled)
		return
	}
	m.mu.Lock()
	if m.active.Token == token {
		m.active.EditEnabled = enabled
	}
	if m.targets != nil {
		if t, ok := m.targets[token]; ok {
			t.EditEnabled = enabled
			m.targets[token] = t
		}
	}
	m.mu.Unlock()
}

func (m *Manager) registerTargetLocked(at ActiveTarget) {
	m.active = at
	if m.targets == nil {
		m.targets = make(map[string]ActiveTarget)
	}
	m.targets[at.Token] = at
	m.targetOrder = append(m.targetOrder, at.Token)
	const maxTargets = 128
	if len(m.targetOrder) > maxTargets {
		evict := m.targetOrder[0]
		m.targetOrder = m.targetOrder[1:]
		if evict != at.Token {
			delete(m.targets, evict)
		}
	}
}

func (m *Manager) EditEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.active.EditEnabled
}

func (m *Manager) BaseURL() string {
	return "http://" + m.addr
}

func (m *Manager) Close() error {
	if m.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return m.server.Shutdown(ctx)
	}
	return nil
}

func (m *Manager) loadBuiltinPlugins() {
	entries, err := fs.ReadDir(plugins.BuiltinFS, ".")
	if err != nil {
		return
	}
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		sub, err := fs.Sub(plugins.BuiltinFS, de.Name())
		if err != nil {
			continue
		}
		m.registerPluginFS(sub, true)
	}
}

func (m *Manager) loadUserPlugins(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		m.registerPluginFS(os.DirFS(filepath.Join(dir, de.Name())), false)
	}
}

func (m *Manager) registerPluginFS(fsys fs.FS, builtin bool) {
	data, err := fs.ReadFile(fsys, "manifest.json")
	if err != nil {
		return
	}
	var man Manifest
	if err := json.Unmarshal(data, &man); err != nil || man.ID == "" || man.Entry == "" {
		return
	}
	lp := &loadedPlugin{manifest: man, fsys: fsys, builtin: builtin}
	if _, exists := m.byID[man.ID]; exists {
		// User plugin with same ID overrides built-in.
		for i, p := range m.plugins {
			if p.manifest.ID == man.ID {
				m.plugins[i] = lp
				break
			}
		}
	} else {
		m.plugins = append(m.plugins, lp)
	}
	m.byID[man.ID] = lp
}

// Resolve selects the best preview renderer for entry and authorizes it as the active WebView target.
func (m *Manager) Resolve(entry provider.Entry) Plan {
	if entry.IsDir || entry.Path == "" {
		return Plan{Kind: KindNative, Entry: entry}
	}

	ext := strings.ToLower(entry.Ext)
	nameLower := strings.ToLower(entry.Name)
	mimeLower := strings.ToLower(entry.MimeType)

	// 1. Check WebView plugins by priority.
	for _, lp := range m.plugins {
		if matchesPlugin(&lp.manifest, nameLower, ext, mimeLower) {
			fileToken := randomHex(12)
			m.mu.Lock()
			m.registerTargetLocked(ActiveTarget{
				Token:       fileToken,
				HostID:      entry.HostID,
				Path:        entry.Path,
				Entry:       entry,
				PluginID:    lp.manifest.ID,
				EditEnabled: false,
			})
			theme := m.theme
			m.mu.Unlock()

			u := fmt.Sprintf("http://%s/plugins/%s/%s?nonce=%s&file=%s&theme=%s",
				m.addr,
				url.PathEscape(lp.manifest.ID),
				strings.TrimPrefix(lp.manifest.Entry, "/"),
				m.sessionNonce,
				fileToken,
				theme,
			)
			return Plan{
				Kind:       KindWebView,
				PluginID:   lp.manifest.ID,
				PluginName: lp.manifest.Name,
				Editable:   lp.manifest.Capabilities.Editable && lp.manifest.HasPermission("fs:write-current"),
				Token:      fileToken,
				URL:        u,
				Entry:      entry,
			}
		}
	}

	// 2. Check configured CLI adapters.
	for i := range m.cliAdapters {
		adapter := &m.cliAdapters[i]
		for _, aext := range adapter.Extensions {
			if strings.ToLower(aext) == ext {
				fileToken := randomHex(12)
				m.mu.Lock()
				m.registerTargetLocked(ActiveTarget{
					Token:      fileToken,
					HostID:     entry.HostID,
					Path:       entry.Path,
					Entry:      entry,
					CLIAdapter: adapter,
				})
				theme := m.theme
				m.mu.Unlock()

				u := fmt.Sprintf("http://%s/cli/view?nonce=%s&file=%s&theme=%s",
					m.addr, m.sessionNonce, fileToken, theme)
				return Plan{
					Kind:       KindCLI,
					PluginID:   "cli." + adapter.Name,
					PluginName: "CLI: " + adapter.Name,
					Token:      fileToken,
					URL:        u,
					Entry:      entry,
					CLIAdapter: adapter,
				}
			}
		}
	}

	return Plan{Kind: KindNative, Entry: entry}
}

func matchesPlugin(man *Manifest, nameLower, ext, mimeLower string) bool {
	for _, fn := range man.Match.Filenames {
		if strings.ToLower(fn) == nameLower {
			return true
		}
	}
	for _, pe := range man.Match.Extensions {
		if strings.ToLower(pe) == ext && ext != "" {
			return true
		}
	}
	for _, mp := range man.Match.MimePrefixes {
		if strings.HasPrefix(mimeLower, strings.ToLower(mp)) {
			return true
		}
	}
	return false
}

func (m *Manager) startServer() error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	m.addr = ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/shared/theme.css", m.handleThemeCSS)
	mux.HandleFunc("/shared/sdk.js", m.handleSDKJS)
	mux.HandleFunc("/plugins/", m.handlePluginAsset)
	mux.HandleFunc("/api/file/meta", m.handleFileMeta)
	mux.HandleFunc("/api/file/stream", m.handleFileStream)
	mux.HandleFunc("/api/file/save", m.handleFileSave)
	mux.HandleFunc("/api/archive/list", m.handleArchiveList)
	mux.HandleFunc("/api/archive/read", m.handleArchiveRead)
	mux.HandleFunc("/cli/view", m.handleCLIView)

	m.server = &http.Server{
		Handler:           m.withSecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = m.server.Serve(ln)
	}()
	return nil
}

func (m *Manager) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Authenticate every request using the per-session loopback nonce.
		nonce := r.URL.Query().Get("nonce")
		if nonce == "" {
			nonce = r.Header.Get("X-Sonar-Nonce")
		}
		if nonce != m.sessionNonce {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		// Strict CSP: zero external network access from preview plugins.
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self' blob:; object-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self';")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) checkFileToken(r *http.Request) (ActiveTarget, bool) {
	tok := r.URL.Query().Get("file")
	if tok == "" {
		tok = r.Header.Get("X-Sonar-File")
	}
	if tok == "" {
		return ActiveTarget{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.targets != nil {
		if at, ok := m.targets[tok]; ok {
			return at, true
		}
	}
	if tok == m.active.Token {
		return m.active, true
	}
	return ActiveTarget{}, false
}

func (m *Manager) handleThemeCSS(w http.ResponseWriter, r *http.Request) {
	theme := r.URL.Query().Get("theme")
	if theme == "" {
		theme = m.Theme()
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if theme == "light" {
		_, _ = io.WriteString(w, lightThemeCSS)
		return
	}
	_, _ = io.WriteString(w, darkThemeCSS)
}

func (m *Manager) handleSDKJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, previewSDKJS)
}

func (m *Manager) handlePluginAsset(w http.ResponseWriter, r *http.Request) {
	// Path: /plugins/<plugin-id>/<asset...>
	trimmed := strings.TrimPrefix(r.URL.Path, "/plugins/")
	slash := strings.IndexByte(trimmed, '/')
	if slash <= 0 {
		http.NotFound(w, r)
		return
	}
	pluginID, _ := url.PathUnescape(trimmed[:slash])
	relPath := filepath.ToSlash(filepath.Clean("/" + trimmed[slash+1:]))
	relPath = strings.TrimPrefix(relPath, "/")

	lp, ok := m.byID[pluginID]
	if !ok {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(lp.fsys, relPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if ct := mime.TypeByExtension(filepath.Ext(relPath)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (m *Manager) handleFileMeta(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	resp := map[string]any{
		"hostId":      active.HostID,
		"path":        active.Path,
		"name":        active.Entry.Name,
		"ext":         active.Entry.Ext,
		"size":        active.Entry.Size,
		"mimeType":    active.Entry.MimeType,
		"modTimeUnix": active.Entry.ModTime.UnixMilli(),
		"editEnabled": active.EditEnabled,
		"theme":       m.Theme(),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func (m *Manager) handleFileStream(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	p, ok := m.reg.Get(active.HostID)
	if !ok {
		http.Error(w, "provider unavailable", http.StatusServiceUnavailable)
		return
	}

	// Parse optional HTTP Range header ("bytes=start-end") for streaming large media/logs/PDF.
	var rng provider.ReadRange
	rangeHdr := r.Header.Get("Range")
	hasRange := false
	var start, end int64
	if strings.HasPrefix(rangeHdr, "bytes=") {
		spec := strings.TrimPrefix(rangeHdr, "bytes=")
		parts := strings.SplitN(spec, "-", 2)
		if len(parts) == 2 {
			if s, err := strconv.ParseInt(parts[0], 10, 64); err == nil && s >= 0 {
				start = s
				hasRange = true
				rng.Offset = start
				if parts[1] != "" {
					if e, err := strconv.ParseInt(parts[1], 10, 64); err == nil && e >= start {
						end = e
						rng.Length = end - start + 1
					}
				}
			}
		}
	}
	// Also allow ?maxBytes= for text previews so multi-GB logs don't OOM the WebView.
	if maxQ := r.URL.Query().Get("maxBytes"); maxQ != "" && rng.Length == 0 {
		if n, err := strconv.ParseInt(maxQ, 10, 64); err == nil && n > 0 {
			rng.Length = n
		}
	}

	rc, totalSize, err := p.OpenRead(r.Context(), active.Path, rng)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	ct := active.Entry.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("X-Sonar-Total-Size", strconv.FormatInt(totalSize, 10))

	if hasRange && totalSize > 0 {
		if start >= totalSize {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if end == 0 || end >= totalSize {
			end = totalSize - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.CopyN(w, rc, end-start+1)
		return
	}
	_, _ = io.Copy(w, rc)
}

func (m *Manager) handleFileSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	lp, exists := m.byID[active.PluginID]
	if !exists || !lp.manifest.HasPermission("fs:write-current") {
		http.Error(w, "plugin lacks fs:write-current permission", http.StatusForbidden)
		return
	}
	if !active.EditEnabled {
		http.Error(w, "edit mode is disabled", http.StatusForbidden)
		return
	}
	p, ok := m.reg.Get(active.HostID)
	if !ok {
		http.Error(w, "provider unavailable", http.StatusServiceUnavailable)
		return
	}

	var expectedMod time.Time
	if msStr := r.Header.Get("X-Sonar-Expected-Mtime"); msStr != "" {
		if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil && ms > 0 {
			expectedMod = time.UnixMilli(ms)
		}
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := p.WriteFile(r.Context(), active.Path, bytes.NewReader(body), expectedMod); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			http.Error(w, "file was modified externally", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Refresh cached Entry mtime after save.
	if st, err := p.Stat(r.Context(), active.Path); err == nil {
		m.mu.Lock()
		if m.active.Token == active.Token {
			m.active.Entry = st
		}
		if m.targets != nil {
			if t, ok := m.targets[active.Token]; ok {
				t.Entry = st
				m.targets[active.Token] = t
			}
		}
		cbs := make([]func(provider.HostID, string), 0, 1+len(m.onSavedHooks))
		if m.onSaved != nil {
			cbs = append(cbs, m.onSaved)
		}
		for _, fn := range m.onSavedHooks {
			if fn != nil {
				cbs = append(cbs, fn)
			}
		}
		m.mu.Unlock()
		for _, cb := range cbs {
			cb(active.HostID, active.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"modTimeUnix": st.ModTime.UnixMilli(),
			"size":        st.Size,
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func (m *Manager) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	if active.HostID != provider.LocalHostID {
		http.Error(w, "remote archive inspection not yet implemented", http.StatusNotImplemented)
		return
	}
	entries, err := ListArchive(active.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entries)
}

func (m *Manager) handleArchiveRead(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	inner := r.URL.Query().Get("inner")
	data, truncated, err := ReadArchiveEntry(active.Path, inner)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"text":      string(data),
		"truncated": truncated,
	})
}

func (m *Manager) handleCLIView(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok || active.CLIAdapter == nil {
		http.Error(w, "invalid cli preview target", http.StatusForbidden)
		return
	}
	adapter := active.CLIAdapter
	if len(adapter.Command) == 0 {
		http.Error(w, "empty cli adapter command", http.StatusInternalServerError)
		return
	}
	timeout := 2500 * time.Millisecond
	if adapter.TimeoutMs > 0 {
		timeout = time.Duration(adapter.TimeoutMs) * time.Millisecond
	}
	maxBytes := int64(2 * 1024 * 1024)
	if adapter.MaxOutputBytes > 0 {
		maxBytes = adapter.MaxOutputBytes
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	args := make([]string, 0, len(adapter.Command)-1)
	for _, a := range adapter.Command[1:] {
		args = append(args, strings.ReplaceAll(a, "{path}", active.Path))
	}
	cmd := exec.CommandContext(ctx, adapter.Command[0], args...)
	out, err := cmd.Output()
	if err != nil {
		http.Error(w, "cli adapter failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if int64(len(out)) > maxBytes {
		out = out[:maxBytes]
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if adapter.OutputType == "html" {
		_, _ = w.Write(out)
		return
	}
	escaped := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(string(out))
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/shared/theme.css?nonce=%s&theme=%s"></head><body><pre class="sonar-cli-out">%s</pre></body></html>`,
		m.sessionNonce, m.Theme(), escaped)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

const darkThemeCSS = `:root {
  --bg-canvas: #0D0E10;
  --bg-sidebar: #141517;
  --bg-elevated: #1A1B1E;
  --bg-hover: #1F2125;
  --bg-active: #26282D;
  --bg-input: #121316;
  --border-subtle: #1F2125;
  --border-default: #2A2C32;
  --border-strong: #3B3E46;
  --text-primary: #ECEEF1;
  --text-secondary: #9A9EA8;
  --text-muted: #666A73;
  --accent-info: #4C7BF0;
  --accent-success: #3FB978;
  --accent-warning: #D4A72C;
  --accent-danger: #E04F5F;
  --code-kw: #93B4E8;
  --code-str: #C8BFA8;
  --code-num: #B8C4D4;
  --code-com: #5E636E;
  --skel-base: #1C1E23;
  --skel-hi: #2C303A;
}
* { box-sizing: border-box; }
html, body {
  margin: 0; padding: 0; height: 100%; width: 100%;
  background: var(--bg-canvas); color: var(--text-primary);
  font-family: -apple-system, BlinkMacSystemFont, "Inter", "SF Pro Text", "PingFang SC", sans-serif;
  font-size: 13px; line-height: 1.55;
  -webkit-font-smoothing: antialiased;
}
code, pre, .mono { font-family: "JetBrains Mono", "SF Mono", ui-monospace, monospace; }
::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: transparent; }
::-webkit-scrollbar-thumb { background: rgba(255,255,255,0.14); border-radius: 999px; }
::-webkit-scrollbar-thumb:hover { background: rgba(255,255,255,0.24); }
.sonar-cli-out { margin: 0; padding: 16px; white-space: pre-wrap; word-break: break-word; font-size: 12.5px; }
@keyframes sonar-shimmer {
  0% { background-position: 200% 0; }
  100% { background-position: -200% 0; }
}
.sonar-skel {
  display: block; border-radius: 4px;
  background: linear-gradient(90deg, var(--skel-base) 25%, var(--skel-hi) 50%, var(--skel-base) 75%);
  background-size: 220% 100%;
  animation: sonar-shimmer 1.5s linear infinite;
}
.sonar-skel-stack { display: flex; flex-direction: column; gap: 10px; padding: 16px 18px; }
.sonar-skel-row { display: flex; align-items: center; gap: 12px; }
@media (prefers-reduced-motion: reduce) {
  .sonar-skel { animation: none; background: var(--skel-base); }
}
`

const lightThemeCSS = `:root {
  --bg-canvas: #FFFFFF;
  --bg-sidebar: #F6F7F8;
  --bg-elevated: #FFFFFF;
  --bg-hover: #F0F1F3;
  --bg-active: #E6E8EC;
  --bg-input: #F3F4F6;
  --border-subtle: #EBECEF;
  --border-default: #DCDFE4;
  --border-strong: #C2C6CE;
  --text-primary: #141518;
  --text-secondary: #5A5E68;
  --text-muted: #8C919C;
  --accent-info: #3A66D6;
  --accent-success: #2C9760;
  --accent-warning: #B58916;
  --accent-danger: #C93A4B;
  --code-kw: #345C9C;
  --code-str: #6D5D43;
  --code-num: #445368;
  --code-com: #959AA6;
  --skel-base: #E9ECEF;
  --skel-hi: #F7F8FA;
}
* { box-sizing: border-box; }
html, body {
  margin: 0; padding: 0; height: 100%; width: 100%;
  background: var(--bg-canvas); color: var(--text-primary);
  font-family: -apple-system, BlinkMacSystemFont, "Inter", "SF Pro Text", "PingFang SC", sans-serif;
  font-size: 13px; line-height: 1.55;
  -webkit-font-smoothing: antialiased;
}
code, pre, .mono { font-family: "JetBrains Mono", "SF Mono", ui-monospace, monospace; }
::-webkit-scrollbar { width: 6px; height: 6px; }
::-webkit-scrollbar-track { background: transparent; }
::-webkit-scrollbar-thumb { background: rgba(0,0,0,0.16); border-radius: 999px; }
.sonar-cli-out { margin: 0; padding: 16px; white-space: pre-wrap; word-break: break-word; font-size: 12.5px; }
@keyframes sonar-shimmer {
  0% { background-position: 200% 0; }
  100% { background-position: -200% 0; }
}
.sonar-skel {
  display: block; border-radius: 4px;
  background: linear-gradient(90deg, var(--skel-base) 25%, var(--skel-hi) 50%, var(--skel-base) 75%);
  background-size: 220% 100%;
  animation: sonar-shimmer 1.5s linear infinite;
}
.sonar-skel-stack { display: flex; flex-direction: column; gap: 10px; padding: 16px 18px; }
.sonar-skel-row { display: flex; align-items: center; gap: 12px; }
@media (prefers-reduced-motion: reduce) {
  .sonar-skel { animation: none; background: var(--skel-base); }
}
`

const previewSDKJS = `(function() {
  const params = new URLSearchParams(window.location.search);
  const nonce = params.get("nonce") || "";
  const fileToken = params.get("file") || "";
  const theme = params.get("theme") || "dark";

  // Inject shared theme stylesheet seamlessly.
  const link = document.createElement("link");
  link.rel = "stylesheet";
  link.href = "/shared/theme.css?nonce=" + encodeURIComponent(nonce) + "&theme=" + encodeURIComponent(theme);
  document.head.appendChild(link);

  function authURL(path, extra) {
    const q = new URLSearchParams(extra || {});
    q.set("nonce", nonce);
    q.set("file", fileToken);
    return path + "?" + q.toString();
  }

  window.sonar = {
    theme,
    streamURL(extra) {
      return authURL("/api/file/stream", extra);
    },
    async getMeta() {
      const res = await fetch(authURL("/api/file/meta"));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async readText(maxBytes = 512 * 1024) {
      const res = await fetch(authURL("/api/file/stream", { maxBytes: String(maxBytes) }));
      if (!res.ok) throw new Error(await res.text());
      const total = Number(res.headers.get("X-Sonar-Total-Size") || "0");
      const text = await res.text();
      return { text, totalSize: total, truncated: total > maxBytes };
    },
    async saveText(text, expectedModTimeUnix) {
      const res = await fetch(authURL("/api/file/save"), {
        method: "POST",
        headers: {
          "Content-Type": "text/plain; charset=utf-8",
          "X-Sonar-Expected-Mtime": String(expectedModTimeUnix || 0),
        },
        body: text,
      });
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async listArchive() {
      const res = await fetch(authURL("/api/archive/list"));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async readArchiveEntry(inner) {
      const res = await fetch(authURL("/api/archive/read", { inner }));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
  };
})();
`
