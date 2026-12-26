package preview

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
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
	"path"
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
	KindNative         Kind = iota // Directory summary, metadata, or unsupported binary
	KindWebView                    // Embedded ui.WebView running a built-in or user plugin
	KindCLI                        // Local CLI adapter output rendered in universal shell
	KindIncompatible               // Matched plugin cannot run with the current toolbar protocol
	KindNativeCode                 // Built-in native MyGo code editor replacing the code/JSON WebView plugins
	KindNativeImage                // Built-in native MyGo image preview replacing the legacy media image WebView
	KindNativeVideo                // Built-in native MyGo video player replacing the legacy media video branch
	KindNativeAudio                // Built-in native MyGo audio player replacing the legacy media audio WebView
	KindNativeMarkdown             // Built-in native MyGo Markdown preview, rich-text editor and source editor
)

// ReadonlyDataPluginIDs are the built-in data-display plugins that are
// preview-only: the host hides the top toolbar for them and shows a
// floating bottom action group instead. Their content keeps its own
// in-page controls, but they never offer editing.
var ReadonlyDataPluginIDs = map[string]bool{
	"sonar.table": true,
	"sonar.excel": true,
	"sonar.word":  true,
}

// IsReadonlyDataPlugin reports whether pluginID uses the floating
// bottom action group instead of the top preview toolbar.
func IsReadonlyDataPlugin(pluginID string) bool {
	return ReadonlyDataPluginIDs[pluginID]
}

// Manifest defines a VSCode-style WebView preview plugin.
type Manifest struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Entry    string `json:"entry"`
	Priority int    `json:"priority"`
	Match    struct {
		Extensions   []string `json:"extensions"`
		MimePrefixes []string `json:"mimePrefixes"`
		Filenames    []string `json:"filenames"`
	} `json:"match"`
	Capabilities struct {
		Editable  bool `json:"editable"`
		Streaming bool `json:"streaming"`
		Toolbar   int  `json:"toolbar,omitempty"`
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
	dir      string
}

// Plan is the resolved preview decision for a given file entry.
type Plan struct {
	Kind       Kind
	PluginID   string
	PluginName string
	Editable   bool
	Token      string
	URL        string
	StreamURL  string // authenticated loopback stream URL for KindNativeVideo
	Entry      provider.Entry
	CLIAdapter *config.CLIAdapterConfig
	PluginPath string
}

// ActiveTarget stores the currently authorized file for the sandboxed WebView plugin.
type ActiveTarget struct {
	Token           string
	HostID          provider.HostID
	Path            string
	Entry           provider.Entry
	PluginID        string
	EditEnabled     bool
	Dirty           bool
	EditAvailable   bool
	EditBlockReason string
	TextMeta        TextFileMeta
	HasTextMeta     bool
	CLIAdapter      *config.CLIAdapterConfig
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
	remoteCache  *RemoteCache
	excelCache   *excelCache
	wordCache    *wordCache
	safeHomeDir  string

	innerCacheMu    sync.Mutex
	innerCacheDir   string
	innerCacheFiles map[string]string
	innerCacheOrder []string
	innerCacheBytes int64

	mu               sync.RWMutex
	theme            string // "dark" | "light"
	lang             string // "en" | "zh-CN"
	active           ActiveTarget
	targets          map[string]ActiveTarget
	targetOrder      []string
	onSaved          func(hostID provider.HostID, path string)
	nextSavedID      uint64
	onSavedHooks     map[uint64]func(hostID provider.HostID, path string)
	onOpenExternal   func(rawURL string)
	onOpenRelative   func(hostID provider.HostID, absPath string)
	onPickExtractDir func(defaultDir, title string) (string, bool)
	onExtracted      func(destDir string, count int)
	extracting       sync.Map // active preview token -> in-flight extraction

	toolbars       map[string]ToolbarSpec
	onToolbarHooks map[uint64]func(token string)
	nextToolbarID  uint64

	onStateHooks map[uint64]func(PreviewState)
	nextStateID  uint64

	imageEditors *editorRegistry
}

func NewManager(reg *provider.Registry, userPluginsDir string, cliAdapters []config.CLIAdapterConfig, initialTheme string) (*Manager, error) {
	nonceBytes := make([]byte, 24)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}
	if initialTheme != "light" {
		initialTheme = "dark"
	}
	nonceHex := hex.EncodeToString(nonceBytes)
	rc, _ := NewRemoteCache(nonceHex)
	homeDir, _ := os.UserHomeDir()

	m := &Manager{
		reg:            reg,
		byID:           make(map[string]*loadedPlugin),
		cliAdapters:    cliAdapters,
		sessionNonce:   nonceHex,
		remoteCache:    rc,
		excelCache:     newExcelCache(),
		wordCache:      newWordCache(),
		safeHomeDir:    filepath.Clean(homeDir),
		theme:          initialTheme,
		lang:           "en",
		targets:        make(map[string]ActiveTarget),
		onSavedHooks:   make(map[uint64]func(hostID provider.HostID, path string)),
		toolbars:       make(map[string]ToolbarSpec),
		onToolbarHooks: make(map[uint64]func(token string)),
		onStateHooks:   make(map[uint64]func(PreviewState)),
		imageEditors:   newEditorRegistry(),
	}
	m.loadBuiltinPlugins()
	if userPluginsDir != "" {
		m.loadUserPlugins(userPluginsDir)
	}
	sort.SliceStable(m.plugins, func(i, j int) bool {
		return m.plugins[i].manifest.Priority > m.plugins[j].manifest.Priority
	})
	if err := m.startServer(); err != nil {
		if rc != nil {
			_ = rc.Close()
		}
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

func (m *Manager) SetOnOpenExternal(fn func(rawURL string)) {
	m.mu.Lock()
	m.onOpenExternal = fn
	m.mu.Unlock()
}

func (m *Manager) SetOnOpenRelative(fn func(hostID provider.HostID, absPath string)) {
	m.mu.Lock()
	m.onOpenRelative = fn
	m.mu.Unlock()
}

func (m *Manager) SetOnPickExtractDir(fn func(defaultDir, title string) (string, bool)) {
	m.mu.Lock()
	m.onPickExtractDir = fn
	m.mu.Unlock()
}

func (m *Manager) SetOnExtracted(fn func(destDir string, count int)) {
	m.mu.Lock()
	m.onExtracted = fn
	m.mu.Unlock()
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

func (m *Manager) SetLang(lang string) {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(lang)), "zh") {
		lang = "zh-CN"
	} else {
		lang = "en"
	}
	m.mu.Lock()
	m.lang = lang
	m.mu.Unlock()
}

func (m *Manager) Lang() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.lang == "" {
		return "en"
	}
	return m.lang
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
			delete(m.toolbars, evict)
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

// ClearHostCaches drops preview authorizations and downloaded/parsed files for
// hosts that no window is showing anymore. WebKit's S3 session store closes
// on its own once the last S3 preview page is destroyed.
func (m *Manager) ClearHostCaches(hostIDs []provider.HostID) {
	if m == nil || len(hostIDs) == 0 {
		return
	}
	drop := make(map[provider.HostID]struct{}, len(hostIDs))
	for _, id := range hostIDs {
		if id != "" {
			drop[id] = struct{}{}
		}
	}
	if len(drop) == 0 {
		return
	}

	m.mu.Lock()
	if m.targets != nil {
		kept := m.targetOrder[:0]
		for _, token := range m.targetOrder {
			at, ok := m.targets[token]
			if !ok {
				continue
			}
			if _, yes := drop[at.HostID]; yes {
				delete(m.targets, token)
				delete(m.toolbars, token)
				if m.active.Token == token {
					m.active = ActiveTarget{}
				}
				continue
			}
			kept = append(kept, token)
		}
		m.targetOrder = kept
	}
	m.mu.Unlock()

	if m.remoteCache != nil {
		m.remoteCache.DropHosts(drop)
	}
	if m.excelCache != nil {
		m.excelCache.dropHosts(drop)
	}
	if m.wordCache != nil {
		m.wordCache.dropHosts(drop)
	}
}

func (m *Manager) Close() error {
	m.CloseAllImageEditors()
	m.innerCacheMu.Lock()
	innerDir := m.innerCacheDir
	m.innerCacheDir = ""
	m.innerCacheFiles = nil
	m.innerCacheOrder = nil
	m.innerCacheBytes = 0
	m.innerCacheMu.Unlock()
	if innerDir != "" {
		_ = os.RemoveAll(innerDir)
	}
	if m.remoteCache != nil {
		_ = m.remoteCache.Close()
	}
	if m.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return m.server.Shutdown(ctx)
	}
	return nil
}

// ResolveLocalArchive ensures entry's archive file is available on the local filesystem.
// For local files it returns entry.Path directly; for remote hosts it uses RemoteCache
// (returning ErrRemoteConfirmRequired when the file exceeds RemoteAutoCacheLimit and confirm is false).
func (m *Manager) ResolveLocalArchive(ctx context.Context, entry provider.Entry, confirm bool) (string, error) {
	if entry.Path == "" {
		return "", errors.New("archive path is empty")
	}
	if entry.HostID == "" || entry.HostID == provider.LocalHostID {
		return entry.Path, nil
	}
	if m.remoteCache == nil {
		return "", errors.New("remote cache unavailable")
	}
	return m.remoteCache.EnsureLocal(ctx, m.reg, ActiveTarget{
		HostID: entry.HostID,
		Path:   entry.Path,
		Entry:  entry,
	}, confirm)
}

// RemoteCacheProgress reports download progress for a remote file being cached locally.
func (m *Manager) RemoteCacheProgress(entry provider.Entry) CacheProgress {
	if m == nil || m.remoteCache == nil || entry.HostID == "" || entry.HostID == provider.LocalHostID {
		return CacheProgress{State: "ready", BytesDone: entry.Size, BytesTotal: entry.Size}
	}
	return m.remoteCache.Progress(ActiveTarget{
		HostID: entry.HostID,
		Path:   entry.Path,
		Entry:  entry,
	})
}

const (
	maxInnerMaterializeBytes = 64 * 1024 * 1024  // 64 MB per single archive member preview
	maxInnerCacheTotalBytes  = 256 * 1024 * 1024 // 256 MB total materialized archive member cache
)

// ErrArchiveInnerTooLarge signals that an archive member exceeds the preview materialization limit.
var ErrArchiveInnerTooLarge = errors.New("archive entry is too large to preview directly")

// MaterializeArchiveInnerFile extracts a single inner archive file into a managed temporary cache
// directory so Sonar's full preview plugin pipeline can render it read-only.
func (m *Manager) MaterializeArchiveInnerFile(localArchivePath, origName, innerPath string, modTimeUnix, size int64) (string, error) {
	if localArchivePath == "" || innerPath == "" {
		return "", errors.New("archive path and inner path are required")
	}
	if size > maxInnerMaterializeBytes {
		return "", ErrArchiveInnerTooLarge
	}
	if origName == "" {
		origName = filepath.Base(localArchivePath)
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%s", localArchivePath, modTimeUnix, size, innerPath)))
	key := hex.EncodeToString(h[:12])

	m.innerCacheMu.Lock()
	if existing, ok := m.innerCacheFiles[key]; ok {
		if st, err := os.Stat(existing); err == nil && !st.IsDir() {
			m.innerCacheMu.Unlock()
			return existing, nil
		}
		delete(m.innerCacheFiles, key)
	}
	if m.innerCacheDir == "" {
		tag := m.sessionNonce
		if len(tag) > 12 {
			tag = tag[:12]
		}
		dir := filepath.Join(os.TempDir(), "sonar-archive-preview-"+tag)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			m.innerCacheMu.Unlock()
			return "", err
		}
		m.innerCacheDir = dir
		m.innerCacheFiles = make(map[string]string)
	}
	baseDir := m.innerCacheDir
	m.innerCacheMu.Unlock()

	data, truncated, err := ReadArchiveEntryWithLimit(localArchivePath, origName, innerPath, maxInnerMaterializeBytes)
	if err != nil {
		return "", err
	}
	if truncated {
		return "", ErrArchiveInnerTooLarge
	}

	baseName := filepath.Base(strings.ReplaceAll(innerPath, "\\", "/"))
	if baseName == "" || baseName == "." || baseName == "/" {
		baseName = "entry"
	}
	itemDir := filepath.Join(baseDir, key)
	if err := os.MkdirAll(itemDir, 0o700); err != nil {
		return "", err
	}
	outPath := filepath.Join(itemDir, baseName)
	if err := os.WriteFile(outPath, data, 0o400); err != nil {
		_ = os.RemoveAll(itemDir)
		return "", err
	}

	m.innerCacheMu.Lock()
	defer m.innerCacheMu.Unlock()
	if m.innerCacheFiles == nil {
		// Manager was closed concurrently.
		_ = os.RemoveAll(itemDir)
		return "", errors.New("preview manager closed")
	}
	m.innerCacheFiles[key] = outPath
	m.innerCacheOrder = append(m.innerCacheOrder, key)
	m.innerCacheBytes += int64(len(data))
	for m.innerCacheBytes > maxInnerCacheTotalBytes && len(m.innerCacheOrder) > 1 {
		evictKey := m.innerCacheOrder[0]
		m.innerCacheOrder = m.innerCacheOrder[1:]
		if p, ok := m.innerCacheFiles[evictKey]; ok {
			if st, err := os.Stat(p); err == nil {
				m.innerCacheBytes -= st.Size()
			}
			_ = os.RemoveAll(filepath.Dir(p))
			delete(m.innerCacheFiles, evictKey)
		}
	}
	return outPath, nil
}

func (m *Manager) loadBuiltinPlugins() {
	entries, err := fs.ReadDir(plugins.BuiltinFS, ".")
	if err != nil {
		return
	}
	for _, de := range entries {
		if !de.IsDir() || de.Name() == "vendor" {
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
		pluginDir := filepath.Join(dir, de.Name())
		m.registerPluginFS(os.DirFS(pluginDir), false, pluginDir)
	}
}

func (m *Manager) registerPluginFS(fsys fs.FS, builtin bool, dirs ...string) {
	data, err := fs.ReadFile(fsys, "manifest.json")
	if err != nil {
		return
	}
	var man Manifest
	if err := json.Unmarshal(data, &man); err != nil || man.ID == "" || man.Entry == "" {
		return
	}
	dir := ""
	if len(dirs) > 0 {
		dir = dirs[0]
	}
	lp := &loadedPlugin{manifest: man, fsys: fsys, builtin: builtin, dir: dir}
	if _, exists := m.byID[man.ID]; exists {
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

	// 0. Built-in native video preview replaces the media WebView player for
	// every host (local files open directly; remote hosts stream over loopback).
	if IsVideoEntry(entry) {
		fileToken := randomHex(12)
		m.mu.Lock()
		m.registerTargetLocked(ActiveTarget{
			Token:         fileToken,
			HostID:        entry.HostID,
			Path:          entry.Path,
			Entry:         entry,
			PluginID:      "native.video",
			EditAvailable: false,
		})
		m.mu.Unlock()
		return Plan{
			Kind:      KindNativeVideo,
			PluginID:  "native.video",
			Token:     fileToken,
			StreamURL: m.StreamURL(fileToken),
			Entry:     entry,
		}
	}

	// 0b. Built-in native audio preview replaces the retired media WebView
	// audio plugin for every host. The playback stack decodes in Go from the
	// provider directly (local files open as-is; remote hosts read ranged
	// blocks on demand).
	if IsAudioEntry(entry) {
		return Plan{
			Kind:     KindNativeAudio,
			PluginID: "native.audio",
			Entry:    entry,
		}
	}

	// 1. Check WebView plugins by priority.
	for _, lp := range m.plugins {
		if matchesPlugin(&lp.manifest, nameLower, ext, mimeLower) {
			if lp.manifest.Capabilities.Toolbar < ToolbarProtocolVersion {
				return Plan{
					Kind:       KindIncompatible,
					PluginID:   lp.manifest.ID,
					PluginName: lp.manifest.Name,
					PluginPath: lp.dir,
					Entry:      entry,
				}
			}
			fileToken := randomHex(12)
			m.mu.Lock()
			m.registerTargetLocked(ActiveTarget{
				Token:         fileToken,
				HostID:        entry.HostID,
				Path:          entry.Path,
				Entry:         entry,
				PluginID:      lp.manifest.ID,
				EditEnabled:   false,
				EditAvailable: true,
			})
			theme := m.theme
			lang := m.lang
			if lang == "" {
				lang = "en"
			}
			m.mu.Unlock()

			u := fmt.Sprintf("http://%s/plugins/%s/%s?nonce=%s&file=%s&theme=%s&lang=%s",
				m.addr,
				url.PathEscape(lp.manifest.ID),
				strings.TrimPrefix(lp.manifest.Entry, "/"),
				m.sessionNonce,
				fileToken,
				theme,
				url.QueryEscape(lang),
			)
			p, _ := m.reg.Get(entry.HostID)
			return Plan{
				Kind:       KindWebView,
				PluginID:   lp.manifest.ID,
				PluginName: lp.manifest.Name,
				PluginPath: lp.dir,
				Editable:   lp.manifest.Capabilities.Editable && lp.manifest.HasPermission("fs:write-current") && (p == nil || (p.Kind() != "s3" && !providerPathReadOnly(p, entry.Path))),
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
				lang := m.lang
				if lang == "" {
					lang = "en"
				}
				m.mu.Unlock()

				u := fmt.Sprintf("http://%s/cli/view?nonce=%s&file=%s&theme=%s&lang=%s",
					m.addr, m.sessionNonce, fileToken, theme, url.QueryEscape(lang))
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

// IsVideoEntry reports whether entry is a video preview handled by the
// built-in native player. Extensions mirror the retired media WebView video
// list; MIME sniffing still routes any video/* file natively.
func IsVideoEntry(entry provider.Entry) bool {
	if entry.IsDir || entry.Path == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(entry.MimeType), "video/") {
		return true
	}
	switch strings.ToLower(entry.Ext) {
	case ".mp4", ".webm", ".mov", ".m4v":
		return true
	}
	return false
}

// IsAudioEntry reports whether entry is an audio preview handled by the
// built-in native player. Extensions mirror the retired media WebView audio
// list; MIME sniffing still routes any audio/* file natively.
func IsAudioEntry(entry provider.Entry) bool {
	if entry.IsDir || entry.Path == "" {
		return false
	}
	if strings.HasPrefix(strings.ToLower(entry.MimeType), "audio/") {
		return true
	}
	switch strings.ToLower(entry.Ext) {
	case ".mp3", ".wav", ".ogg", ".flac", ".m4a", ".aac":
		return true
	}
	return false
}

// StreamURL returns the authenticated loopback stream URL for a preview target token.
func (m *Manager) StreamURL(token string) string {
	return fmt.Sprintf("http://%s/api/file/stream?nonce=%s&file=%s", m.addr, url.QueryEscape(m.sessionNonce), url.QueryEscape(token))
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
	mux.HandleFunc("/shared/vendor/", m.handleVendorAsset)
	mux.HandleFunc("/plugins/", m.handlePluginAsset)
	mux.HandleFunc("/api/file/meta", m.handleFileMeta)
	mux.HandleFunc("/api/file/stream", m.handleFileStream)
	mux.HandleFunc("/api/file/text", m.handleFileText)
	mux.HandleFunc("/api/file/save", m.handleFileSave)
	mux.HandleFunc("/api/file/state", m.handleFileState)
	mux.HandleFunc("/api/file/relative", m.handleFileRelative)
	mux.HandleFunc("/api/cache/progress", m.handleCacheProgress)
	mux.HandleFunc("/api/csv/parse", m.handleCSVParse)
	mux.HandleFunc("/api/excel/meta", m.handleExcelMeta)
	mux.HandleFunc("/api/excel/sheet", m.handleExcelSheet)
	mux.HandleFunc("/api/word/meta", m.handleWordMeta)
	mux.HandleFunc("/api/word/blocks", m.handleWordBlocks)
	mux.HandleFunc("/api/word/image", m.handleWordImage)
	mux.HandleFunc("/api/archive/list", m.handleArchiveList)
	mux.HandleFunc("/api/archive/read", m.handleArchiveRead)
	mux.HandleFunc("/api/archive/raw", m.handleArchiveRaw)
	mux.HandleFunc("/api/archive/extract", m.handleArchiveExtract)
	mux.HandleFunc("/api/action/open-external", m.handleOpenExternal)
	mux.HandleFunc("/api/action/open-relative", m.handleOpenRelative)
	mux.HandleFunc("/api/toolbar/register", m.handleToolbarRegister)
	mux.HandleFunc("/api/toolbar/state", m.handleToolbarState)
	mux.HandleFunc("/cli/view", m.handleCLIView)
	mux.HandleFunc("/editor/", m.handleEditorPage)
	mux.HandleFunc("/api/editor/info", m.handleEditorInfo)
	mux.HandleFunc("/api/editor/source", m.handleEditorSource)
	mux.HandleFunc("/api/editor/state", m.handleEditorState)

	m.server = &http.Server{
		Handler:           m.withSecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = m.server.Serve(ln)
	}()
	return nil
}

func isPublicStaticShared(urlPath string) bool {
	return urlPath == "/shared/sdk.js" || urlPath == "/shared/theme.css" || strings.HasPrefix(urlPath, "/shared/vendor/")
}

func (m *Manager) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Strict offline CSP: zero external network access from preview plugins.
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self' blob:; object-src 'self' blob:; font-src 'self' data:; worker-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self';")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		// Embedded read-only static shared libraries/CSS contain zero user data and are served without query nonce.
		if isPublicStaticShared(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Authenticate every plugin/API request using the per-session loopback nonce
		// (query param, header, or HttpOnly cookie established when loading the plugin entry URL).
		nonce := r.URL.Query().Get("nonce")
		if nonce == "" {
			nonce = r.Header.Get("X-Sonar-Nonce")
		}
		if nonce == "" {
			if ck, err := r.Cookie("sonar_nonce"); err == nil {
				nonce = ck.Value
			}
		}
		if nonce != m.sessionNonce {
			http.Error(w, "unauthorized", http.StatusForbidden)
			return
		}
		// Establish HttpOnly session cookie when authenticated via query param on plugin entry page.
		if r.URL.Query().Get("nonce") == m.sessionNonce && strings.HasPrefix(r.URL.Path, "/plugins/") {
			http.SetCookie(w, &http.Cookie{
				Name:     "sonar_nonce",
				Value:    m.sessionNonce,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			})
		}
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

func (m *Manager) handleVendorAsset(w http.ResponseWriter, r *http.Request) {
	rel := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/shared/vendor/"))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || strings.HasPrefix(rel, "..") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(plugins.BuiltinFS, "vendor/"+rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".js", ".mjs":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".woff2":
		w.Header().Set("Content-Type", "font/woff2")
	case ".bcmap":
		w.Header().Set("Content-Type", "application/octet-stream")
	default:
		if ct := mime.TypeByExtension(path.Ext(rel)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

func (m *Manager) handlePluginAsset(w http.ResponseWriter, r *http.Request) {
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
		"hostId":               active.HostID,
		"isRemote":             active.HostID != provider.LocalHostID,
		"path":                 active.Path,
		"name":                 active.Entry.Name,
		"ext":                  active.Entry.Ext,
		"size":                 active.Entry.Size,
		"mimeType":             active.Entry.MimeType,
		"modTimeUnix":          active.Entry.ModTime.UnixMilli(),
		"editEnabled":          active.EditEnabled,
		"editMaxBytes":         TextEditMaxBytes,
		"theme":                m.Theme(),
		"lang":                 m.Lang(),
		"remoteAutoCacheLimit": RemoteAutoCacheLimit,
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

	var rng provider.ReadRange
	rangeHdr := r.Header.Get("Range")
	hasRange := false
	hasEnd := false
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
						hasEnd = true
						rng.Length = end - start + 1
					}
				}
			}
		}
	}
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

	if hasRange && totalSize >= 0 {
		if start >= totalSize {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", totalSize))
			http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		if !hasEnd || end >= totalSize {
			end = totalSize - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, totalSize))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.CopyN(w, rc, end-start+1)
		return
	}
	if totalSize > 0 && rng.Length == 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(totalSize, 10))
	}
	_, _ = io.Copy(w, rc)
}

func (m *Manager) handleFileText(w http.ResponseWriter, r *http.Request) {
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

	maxBytes := int64(512 * 1024)
	if v, err := strconv.ParseInt(r.URL.Query().Get("maxBytes"), 10, 64); err == nil && v > 0 {
		maxBytes = v
	}
	const hardTextCap = 16 * 1024 * 1024
	if maxBytes > hardTextCap {
		maxBytes = hardTextCap
	}

	rc, totalSize, err := p.OpenRead(r.Context(), active.Path, provider.ReadRange{Offset: 0, Length: maxBytes + 1})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	raw, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	truncated := int64(len(raw)) > maxBytes || (totalSize > 0 && int64(len(raw)) < totalSize)
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
	}
	if totalSize <= 0 {
		totalSize = int64(len(raw))
	}

	dec := DecodeTextBytes(raw, truncated)
	eol, mixedEOL := DetectEOL(dec.Text)
	editable, editBlockReason := TextEditability(dec, totalSize)
	if providerPathReadOnly(p, active.Path) {
		editable = false
		editBlockReason = "readonly"
	}
	bom := dec.Encoding == "UTF-8 BOM"

	// Cache complete-read text metadata so saves can preserve EOL/BOM and reject
	// unsupported encodings even without trusting client-provided headers.
	if !truncated {
		meta := TextFileMeta{Encoding: dec.Encoding, BOM: bom, EOL: eol, Editable: editable}
		st, stErr := p.Stat(r.Context(), active.Path)
		m.mu.Lock()
		if t, ok := m.targets[active.Token]; ok {
			t.TextMeta = meta
			t.HasTextMeta = true
			if stErr == nil {
				t.Entry = st
			}
			m.targets[active.Token] = t
		}
		if m.active.Token == active.Token {
			m.active.TextMeta = meta
			m.active.HasTextMeta = true
			if stErr == nil {
				m.active.Entry = st
			}
		}
		m.mu.Unlock()
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"text":            dec.Text,
		"encoding":        dec.Encoding,
		"isBinary":        dec.IsBinary,
		"totalSize":       totalSize,
		"loadedBytes":     int64(len(raw)),
		"truncated":       truncated,
		"canLoadMore":     truncated && int64(len(raw)) < hardTextCap,
		"eol":             eol,
		"mixedEol":        mixedEOL,
		"bom":             bom,
		"editable":        editable,
		"editBlockReason": editBlockReason,
		"editMaxBytes":    TextEditMaxBytes,
	})
}

func (m *Manager) handleFileSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		writeJSONError(w, http.StatusForbidden, "invalid_token", "invalid file token")
		return
	}
	lp, exists := m.byID[active.PluginID]
	if !exists || !lp.manifest.Capabilities.Editable || !lp.manifest.HasPermission("fs:write-current") {
		writeJSONError(w, http.StatusForbidden, "permission_denied", "plugin lacks fs:write-current permission")
		return
	}
	if !active.EditEnabled {
		writeJSONError(w, http.StatusForbidden, "edit_disabled", "edit mode is disabled")
		return
	}
	p, ok := m.reg.Get(active.HostID)
	if !ok {
		writeJSONError(w, http.StatusServiceUnavailable, "provider_unavailable", "provider unavailable")
		return
	}
	if p.Kind() == "s3" || providerPathReadOnly(p, active.Path) {
		writeJSONError(w, http.StatusForbidden, "readonly", "location is read-only")
		return
	}
	if !active.HasTextMeta || !active.TextMeta.Editable {
		writeJSONError(w, http.StatusUnprocessableEntity, "encoding_not_editable", "file encoding or size is not editable")
		return
	}

	var expectedMod time.Time
	if msStr := r.Header.Get("X-Sonar-Expected-Mtime"); msStr != "" {
		if ms, err := strconv.ParseInt(msStr, 10, 64); err == nil && ms > 0 {
			expectedMod = time.UnixMilli(ms)
		}
	}

	r.Body = http.MaxBytesReader(w, r.Body, TextEditMaxBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "too_large", "file exceeds text edit size limit")
			return
		}
		writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	normalized := NormalizeTextForSave(string(body), active.TextMeta)
	if err := p.WriteFile(r.Context(), active.Path, bytes.NewReader(normalized), expectedMod); err != nil {
		if errors.Is(err, provider.ErrConflict) {
			writeJSONError(w, http.StatusConflict, "conflict", "file was modified externally")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "write_failed", err.Error())
		return
	}

	if st, err := p.Stat(r.Context(), active.Path); err == nil {
		state, _ := m.mutateTargetState(active.Token, func(at *ActiveTarget) {
			at.Entry = st
			at.Dirty = false
		})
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
			cb(active.HostID, active.Path)
		}
		m.notifyState(state)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"modTimeUnix": st.ModTime.UnixMilli(),
			"size":        st.Size,
		})
		return
	}
	state, _ := m.mutateTargetState(active.Token, func(at *ActiveTarget) { at.Dirty = false })
	m.notifyState(state)
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true}`)
}

// resolveSafeRelativePath resolves a Markdown relative reference (./ or ../) against activeFilePath
// while ensuring it does not traverse into sensitive system directories or outside the safe root.
func (m *Manager) resolveSafeRelativePath(hostID provider.HostID, activeFilePath, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", errors.New("empty relative path")
	}
	if u, err := url.Parse(rel); err == nil {
		if u.Scheme != "" {
			return "", errors.New("external scheme not allowed")
		}
		rel = u.Path
	}
	if unesc, err := url.PathUnescape(rel); err == nil {
		rel = unesc
	}
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) {
		return "", errors.New("absolute paths not allowed")
	}
	// Limit upward traversal depth to at most 4 parent levels.
	upCount := 0
	for _, seg := range strings.Split(strings.ReplaceAll(rel, "\\", "/"), "/") {
		if seg == ".." {
			upCount++
		}
	}
	if upCount > 4 {
		return "", errors.New("relative path traverses too many parent directories")
	}

	var target string
	if hostID == provider.LocalHostID {
		baseDir := filepath.Dir(activeFilePath)
		target = filepath.Clean(filepath.Join(baseDir, filepath.FromSlash(rel)))
		// If the active file lives inside homeDir or tempDir, keep resolved path inside that root.
		if m.safeHomeDir != "" && isSubpath(m.safeHomeDir, baseDir) && !isSubpath(m.safeHomeDir, target) {
			return "", errors.New("relative path escapes user home directory")
		}
		tmpRoot := filepath.Clean(os.TempDir())
		if tmpRoot != "" && isSubpath(tmpRoot, baseDir) && !isSubpath(tmpRoot, target) {
			return "", errors.New("relative path escapes temp directory")
		}
		if isSensitiveSystemPath(target) {
			return "", errors.New("access to sensitive path denied")
		}
	} else {
		baseDir := path.Dir(activeFilePath)
		target = path.Clean(path.Join(baseDir, rel))
		if isSensitiveSystemPath(target) {
			return "", errors.New("access to sensitive path denied")
		}
	}
	return target, nil
}

func isSubpath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func isSensitiveSystemPath(p string) bool {
	slash := filepath.ToSlash(filepath.Clean(p))
	for _, blocked := range []string{"/etc/", "/proc/", "/sys/", "/dev/", "/var/run/"} {
		if strings.HasPrefix(slash, blocked) || slash == strings.TrimSuffix(blocked, "/") {
			return true
		}
	}
	for _, seg := range strings.Split(slash, "/") {
		if seg == ".ssh" || seg == ".gnupg" || seg == ".aws" {
			return true
		}
	}
	return false
}

// ResolveRelativeTarget resolves a relative Markdown link against the active
// file using the same path and sensitive-directory guards as the preview
// bridge. Native previews use it before opening relative files.
func (m *Manager) ResolveRelativeTarget(hostID provider.HostID, activeFilePath, rel string) (string, error) {
	return m.resolveSafeRelativePath(hostID, activeFilePath, rel)
}

// ResolveRelativeImage resolves a relative Markdown image reference and
// checks its extension against the image allow-list shared by the WebView
// image bridge and native Markdown previews.
func (m *Manager) ResolveRelativeImage(hostID provider.HostID, activeFilePath, rel string) (string, error) {
	target, err := m.resolveSafeRelativePath(hostID, activeFilePath, rel)
	if err != nil {
		return "", err
	}
	if !isAllowedRelativeImageExt(filepath.Ext(target)) {
		return "", errors.New("only image assets may be loaded")
	}
	return target, nil
}

func isAllowedRelativeImageExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".avif":
		return true
	}
	return false
}

func (m *Manager) handleFileRelative(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	rel := r.URL.Query().Get("rel")
	target, err := m.resolveSafeRelativePath(active.HostID, active.Path, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	ext := strings.ToLower(filepath.Ext(target))
	if !isAllowedRelativeImageExt(ext) {
		http.Error(w, "only image assets may be loaded via relative endpoint", http.StatusForbidden)
		return
	}
	p, ok := m.reg.Get(active.HostID)
	if !ok {
		http.Error(w, "provider unavailable", http.StatusServiceUnavailable)
		return
	}
	rc, _, err := p.OpenRead(r.Context(), target, provider.ReadRange{Length: 16 * 1024 * 1024})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = io.Copy(w, io.LimitReader(rc, 16*1024*1024))
}

func (m *Manager) handleCacheProgress(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(m.remoteCache.Progress(active))
}

func (m *Manager) ensureLocalOrConfirm(w http.ResponseWriter, r *http.Request, active ActiveTarget) (string, bool) {
	confirm := r.URL.Query().Get("confirm") == "1" || r.URL.Query().Get("confirm") == "true"
	localPath, err := m.remoteCache.EnsureLocal(r.Context(), m.reg, active, confirm)
	if err != nil {
		if errors.Is(err, ErrRemoteConfirmRequired) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"needsConfirm": true,
				"size":         active.Entry.Size,
				"limitBytes":   RemoteAutoCacheLimit,
			})
			return "", false
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return "", false
	}
	return localPath, true
}

func (m *Manager) handleCSVParse(w http.ResponseWriter, r *http.Request) {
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

	maxBytes := int64(defaultCSVMaxBytes)
	if v, err := strconv.ParseInt(r.URL.Query().Get("maxBytes"), 10, 64); err == nil && v > 0 {
		maxBytes = v
	}
	if maxBytes > hardCSVMaxBytes {
		maxBytes = hardCSVMaxBytes
	}

	var forcedSep rune
	switch r.URL.Query().Get("delimiter") {
	case ",":
		forcedSep = ','
	case ";":
		forcedSep = ';'
	case "\t", "tab":
		forcedSep = '\t'
	default:
		if strings.EqualFold(active.Entry.Ext, ".tsv") {
			forcedSep = '\t'
		}
	}

	rc, totalSize, err := p.OpenRead(r.Context(), active.Path, provider.ReadRange{Offset: 0, Length: maxBytes + 1})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rc.Close()

	raw, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	truncated := int64(len(raw)) > maxBytes || (totalSize > 0 && int64(len(raw)) < totalSize)
	if int64(len(raw)) > maxBytes {
		raw = raw[:maxBytes]
	}
	if totalSize <= 0 {
		totalSize = int64(len(raw))
	}

	resp := ParseCSVBytes(raw, totalSize, forcedSep, truncated)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func (m *Manager) handleExcelMeta(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}
	cacheID := fmt.Sprintf("%s|%s|%d|%d", active.HostID, active.Path, active.Entry.ModTime.UnixNano(), active.Entry.Size)
	book, err := m.excelCache.getOrParse(cacheID, localPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(book.metaResponse())
}

func (m *Manager) handleExcelSheet(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}
	cacheID := fmt.Sprintf("%s|%s|%d|%d", active.HostID, active.Path, active.Entry.ModTime.UnixNano(), active.Entry.Size)
	book, err := m.excelCache.getOrParse(cacheID, localPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	q := r.URL.Query()
	sheet := q.Get("sheet")
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	filter := q.Get("q")
	sortCol := -1
	if sc := q.Get("sortCol"); sc != "" {
		if v, err := strconv.Atoi(sc); err == nil {
			sortCol = v
		}
	}
	sortAsc := q.Get("sortAsc") != "false" && q.Get("sortAsc") != "0"
	freezeHeader := q.Get("freezeHeader") == "1" || q.Get("freezeHeader") == "true"

	page, err := book.querySheet(sheet, offset, limit, filter, sortCol, sortAsc, freezeHeader)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(page)
}

func (m *Manager) handleArchiveList(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}
	res, err := InspectArchive(localPath, active.Entry.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (m *Manager) handleArchiveRead(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}
	inner := r.URL.Query().Get("inner")
	prev, err := PreviewArchiveEntry(localPath, active.Entry.Name, inner)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(prev)
}

func (m *Manager) handleArchiveRaw(w http.ResponseWriter, r *http.Request) {
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}
	inner := r.URL.Query().Get("inner")
	data, _, err := ReadArchiveEntryWithLimit(localPath, active.Entry.Name, inner, maxInnerRawBytes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(inner)))
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (m *Manager) handleArchiveExtract(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	if _, busy := m.extracting.LoadOrStore(active.Token, struct{}{}); busy {
		http.Error(w, "extraction already in progress", http.StatusConflict)
		return
	}
	defer m.extracting.Delete(active.Token)
	localPath, ready := m.ensureLocalOrConfirm(w, r, active)
	if !ready {
		return
	}

	var req struct {
		Inner    string  `json:"inner"`
		Mode     string  `json:"mode"` // "sibling" | "pick"
		Dest     string  `json:"dest"` // optional explicit destination (mainly for tests)
		Password *string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var res ArchiveExtractResult
	var err error
	var stage string
	switch extractionFormat(localPath, active.Entry.Name) {
	case fmtZip, fmt7z, fmtRar:
		stage, err = os.MkdirTemp("", "sonar-extract-")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer os.RemoveAll(stage)
		res, err = extractArchive(localPath, active.Entry.Name, req.Inner, stage, req.Password)
		if err != nil {
			var code string
			switch {
			case errors.Is(err, ErrArchiveEncrypted):
				code = "password_required"
			case errors.Is(err, errArchivePasswordInvalid):
				code = "password_invalid"
			default:
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusUnprocessableEntity)
			_ = json.NewEncoder(w).Encode(map[string]string{"code": code})
			return
		}
	}
	if r.Context().Err() != nil {
		return
	}

	isRemote := active.HostID != provider.LocalHostID
	destDir := req.Dest
	if destDir == "" {
		if req.Mode == "pick" || isRemote {
			m.mu.RLock()
			picker := m.onPickExtractDir
			m.mu.RUnlock()
			if picker == nil {
				http.Error(w, "directory picker unavailable", http.StatusNotImplemented)
				return
			}
			defaultDir := filepath.Dir(active.Path)
			if isRemote {
				if m.safeHomeDir != "" {
					dl := filepath.Join(m.safeHomeDir, "Downloads")
					if st, err := os.Stat(dl); err == nil && st.IsDir() {
						defaultDir = dl
					} else {
						defaultDir = m.safeHomeDir
					}
				}
			}
			picked, chosen := picker(defaultDir, active.Entry.Name)
			if !chosen || picked == "" {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_ = json.NewEncoder(w).Encode(map[string]any{"cancelled": true})
				return
			}
			if req.Inner == "" {
				destDir = ResolveSiblingExtractDir(filepath.Join(picked, active.Entry.Name))
			} else {
				destDir = picked
			}
		} else {
			if req.Inner == "" {
				destDir = ResolveSiblingExtractDir(active.Path)
			} else {
				destDir = filepath.Dir(active.Path)
			}
		}
	}

	if r.Context().Err() != nil {
		return
	}
	if stage == "" {
		res, err = ExtractArchive(localPath, active.Entry.Name, req.Inner, destDir)
	} else {
		createdDest := false
		if req.Dest == "" && req.Inner == "" {
			// Reserve the chosen name before publishing so another extraction
			// cannot populate the same new sibling directory.
			if err := os.Mkdir(destDir, 0o755); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			createdDest = true
		}
		res.DestDir, err = publishArchive(stage, destDir)
		if err != nil && createdDest {
			_ = os.Remove(destDir)
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	m.mu.RLock()
	cb := m.onExtracted
	m.mu.RUnlock()
	if cb != nil {
		go cb(res.DestDir, res.ExtractedFiles)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(res)
}

func (m *Manager) handleToolbarRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var spec ToolbarSpec
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		http.Error(w, "invalid toolbar spec: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := m.SetToolbar(active.Token, spec); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (m *Manager) handleToolbarState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var patch ToolbarStatePatch
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&patch); err != nil {
		http.Error(w, "invalid toolbar state: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := m.UpdateToolbarState(active.Token, patch); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (m *Manager) handleOpenExternal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if _, ok := m.checkFileToken(r); !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		http.Error(w, "unsupported external URL scheme", http.StatusBadRequest)
		return
	}
	m.mu.RLock()
	cb := m.onOpenExternal
	m.mu.RUnlock()
	if cb != nil {
		go cb(u.String())
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func (m *Manager) handleOpenRelative(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	active, ok := m.checkFileToken(r)
	if !ok {
		http.Error(w, "invalid file token", http.StatusForbidden)
		return
	}
	var req struct {
		Rel string `json:"rel"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8*1024)).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	target, err := m.resolveSafeRelativePath(active.HostID, active.Path, req.Rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	m.mu.RLock()
	cb := m.onOpenRelative
	m.mu.RUnlock()
	if cb != nil {
		go cb(active.HostID, target)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "path": target})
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
	fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><link rel="stylesheet" href="/shared/theme.css?theme=%s"></head><body><pre class="sonar-cli-out">%s</pre></body></html>`,
		m.Theme(), escaped)
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

const sharedBaseCSS = `
* { box-sizing: border-box; }
html, body {
  margin: 0; padding: 0; height: 100%; width: 100%;
  background: var(--bg-canvas); color: var(--text-primary);
  font-family: -apple-system, BlinkMacSystemFont, "Inter", "SF Pro Text", "PingFang SC", "Noto Sans CJK SC", sans-serif;
  font-size: 13px; line-height: 1.55;
  -webkit-font-smoothing: antialiased;
}
code, pre, .mono { font-family: "JetBrains Mono", "SF Mono", "DejaVu Sans Mono", ui-monospace, monospace; }
::-webkit-scrollbar { width: 7px; height: 7px; }
::-webkit-scrollbar-track { background: transparent; }
::-webkit-scrollbar-thumb { background: var(--scroll-thumb); border-radius: 999px; }
::-webkit-scrollbar-thumb:hover { background: var(--scroll-thumb-hover); }
.sonar-cli-out { margin: 0; padding: 16px; white-space: pre-wrap; word-break: break-word; font-size: 12.5px; }

/* Unified highlight.js token palette synced with Sonar Dark/Light theme */
.hljs { color: var(--text-primary); background: transparent; }
.hljs-comment, .hljs-quote { color: var(--code-com); font-style: italic; }
.hljs-keyword, .hljs-selector-tag, .hljs-meta .hljs-keyword { color: var(--code-kw); font-weight: 500; }
.hljs-string, .hljs-regexp, .hljs-addition, .hljs-attribute, .hljs-meta .hljs-string { color: var(--code-str); }
.hljs-number, .hljs-literal, .hljs-symbol, .hljs-bullet { color: var(--code-num); }
.hljs-title, .hljs-section, .hljs-title\.function_, .hljs-function .hljs-title { color: var(--code-fn); }
.hljs-type, .hljs-built_in, .hljs-class .hljs-title, .hljs-title\.class_ { color: var(--code-type); }
.hljs-attr, .hljs-variable, .hljs-template-variable, .hljs-property { color: var(--code-var); }
.hljs-tag, .hljs-name { color: var(--code-tag); }
.hljs-deletion { color: var(--accent-danger); }
.hljs-meta, .hljs-doctag { color: var(--code-meta); }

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
.sonar-card {
  max-width: 420px; margin: 48px auto; padding: 20px 22px; border-radius: 10px;
  background: var(--bg-sidebar); border: 1px solid var(--border-default);
  display: flex; flex-direction: column; gap: 12px;
}
.sonar-card-title { font-size: 14px; font-weight: 600; color: var(--text-primary); }
.sonar-card-desc { font-size: 12.5px; color: var(--text-secondary); line-height: 1.5; }
.sonar-progress { height: 6px; border-radius: 99px; background: var(--bg-active); overflow: hidden; }
.sonar-progress-bar { height: 100%; background: var(--accent-info); width: 0%; transition: width 0.15s ease; }
.sonar-btn {
  background: var(--bg-active); color: var(--text-primary); border: 1px solid var(--border-default);
  border-radius: 6px; padding: 4px 10px; font-size: 12px; cursor: pointer; display: inline-flex;
  align-items: center; gap: 5px; white-space: nowrap;
}
.sonar-btn:hover { border-color: var(--border-strong); background: var(--bg-hover); }
.sonar-btn.primary { background: var(--text-primary); color: var(--bg-canvas); border-color: transparent; font-weight: 500; }
.sonar-btn.primary:hover { opacity: 0.9; }
.sonar-btn.active { background: var(--accent-info); color: #fff; border-color: transparent; }
.sonar-btn:disabled { opacity: 0.45; cursor: default; }
.sonar-icon-btn {
  width: 26px; height: 26px; padding: 0; flex: 0 0 26px;
  display: inline-flex; align-items: center; justify-content: center;
  background: transparent; color: var(--text-secondary); cursor: pointer;
  border: 1px solid transparent; border-radius: 5px;
}
.sonar-icon-btn:hover { background: var(--bg-hover); color: var(--text-primary); }
.sonar-icon-btn:focus-visible { outline: 1.5px solid var(--accent-info); outline-offset: -1px; }
.sonar-icon-btn:disabled { opacity: 0.45; cursor: default; }
.sonar-icon-btn svg { width: 14px; height: 14px; display: block; }
.sonar-icon-btn.compact { width: 22px; height: 22px; flex-basis: 22px; border-radius: 4px; }
.sonar-icon-btn.compact svg { width: 12px; height: 12px; }
.sonar-icon-btn.active { background: var(--bg-active); color: var(--accent-info); }
.sonar-input {
  background: var(--bg-input); border: 1px solid var(--border-default); color: var(--text-primary);
  border-radius: 6px; padding: 4px 9px; font-size: 12px; outline: none;
}
.sonar-input:focus { border-color: var(--accent-info); }
.sonar-input, textarea.editor { caret-color: var(--accent-info); }
.sonar-badge {
  display: inline-flex; align-items: center; padding: 1px 7px; border-radius: 999px;
  font-size: 11px; background: var(--bg-active); color: var(--text-secondary); border: 1px solid var(--border-subtle);
}
@media (prefers-reduced-motion: reduce) {
  .sonar-skel { animation: none; background: var(--skel-base); }
}
`

const darkThemeCSS = `:root {
  color-scheme: dark;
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
  --code-kw: #C792EA;
  --code-str: #A5D6A7;
  --code-num: #F78C6C;
  --code-fn: #82AAFF;
  --code-type: #FFCB6B;
  --code-var: #89DDFF;
  --code-tag: #F07178;
  --code-meta: #7C8599;
  --code-com: #636B7B;
  --scroll-thumb: rgba(255,255,255,0.14);
  --scroll-thumb-hover: rgba(255,255,255,0.26);
  --skel-base: #1C1E23;
  --skel-hi: #2C303A;
}` + sharedBaseCSS

const lightThemeCSS = `:root {
  color-scheme: light;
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
  --code-kw: #8250DF;
  --code-str: #116329;
  --code-num: #C2410C;
  --code-fn: #0550AE;
  --code-type: #953800;
  --code-var: #0969DA;
  --code-tag: #CF222E;
  --code-meta: #57606A;
  --code-com: #8B949E;
  --scroll-thumb: rgba(0,0,0,0.16);
  --scroll-thumb-hover: rgba(0,0,0,0.28);
  --skel-base: #E9ECEF;
  --skel-hi: #F7F8FA;
}` + sharedBaseCSS

const previewSDKJS = `(function() {
  const params = new URLSearchParams(window.location.search);
  const nonce = params.get("nonce") || "";
  const fileToken = params.get("file") || "";
  let currentTheme = params.get("theme") === "light" ? "light" : "dark";
  let currentLang = (params.get("lang") || "en").toLowerCase().startsWith("zh") ? "zh-CN" : "en";

  const themeListeners = [];
  const langListeners = [];
  const editModeListeners = [];
  let editMode = false;
  let lastDirtyState = null;
  let lastEditableState = null;
  let toolbarHandler = null;
  const ICONS = {
    copy: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/></svg>',
    check: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>',
    close: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/></svg>',
    extract: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg>',
    grid: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1"/><rect x="14" y="3" width="7" height="7" rx="1"/><rect x="14" y="14" width="7" height="7" rx="1"/><rect x="3" y="14" width="7" height="7" rx="1"/></svg>',
    outline: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><line x1="4" y1="6" x2="20" y2="6"/><line x1="9" y1="12" x2="20" y2="12"/><line x1="14" y1="18" x2="20" y2="18"/><line x1="4" y1="12" x2="5" y2="12"/><line x1="9" y1="18" x2="10" y2="18"/></svg>',
    plus: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>',
    back: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="15 18 9 12 15 6"/></svg>',
    forward: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"/></svg>',
    command: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 6 3 12 9 18"/><polyline points="15 6 21 12 15 18"/></svg>'
  };

  let pendingToolbarEvents = [];
  window.__sonarToolbarDispatch = function (event) {
    if (!event) return false;
    if (!toolbarHandler) {
      pendingToolbarEvents.push(event);
      return true;
    }
    try {
      toolbarHandler(String(event.id || ""), event);
      return true;
    } catch (_) {
      return false;
    }
  };

  const themeLink = document.createElement("link");
  themeLink.id = "sonar-theme-css";
  themeLink.rel = "stylesheet";
  themeLink.href = "/shared/theme.css?theme=" + encodeURIComponent(currentTheme);
  document.head.appendChild(themeLink);
  document.documentElement.dataset.theme = currentTheme;
  document.documentElement.lang = currentLang;

  function authURL(p, extra) {
    const q = new URLSearchParams(extra || {});
    q.set("nonce", nonce);
    q.set("file", fileToken);
    return p + "?" + q.toString();
  }

  async function wordAPIError(res) {
    let text = "";
    let code = "";
    try {
      text = await res.text();
      const parsed = JSON.parse(text);
      if (parsed && typeof parsed === "object") {
        code = parsed.code || "";
        text = parsed.message || text;
      }
    } catch (_) {}
    const err = new Error(text || ("HTTP " + res.status));
    err.code = code;
    return err;
  }

  function applyTheme(nextTheme) {
    currentTheme = nextTheme === "light" ? "light" : "dark";
    themeLink.href = "/shared/theme.css?theme=" + encodeURIComponent(currentTheme) + "&t=" + Date.now();
    document.documentElement.dataset.theme = currentTheme;
    window.sonar.theme = currentTheme;
    for (const fn of themeListeners) {
      try { fn(currentTheme); } catch (_) {}
    }
  }

  function applyLang(nextLang) {
    currentLang = (nextLang || "").toLowerCase().startsWith("zh") ? "zh-CN" : "en";
    document.documentElement.lang = currentLang;
    window.sonar.lang = currentLang;
    for (const fn of langListeners) {
      try { fn(currentLang); } catch (_) {}
    }
  }

  function applyEditMode(next) {
    editMode = !!next;
    for (const fn of editModeListeners) {
      try { fn(editMode); } catch (_) {}
    }
  }

  window.sonarSetTheme = applyTheme;
  window.sonarSetLang = applyLang;
  window.sonarSetEditMode = applyEditMode;

  const I18N = {
    en: {
      save: "Save", saving: "Saving...", saved: "Saved", copy: "Copy", copied: "Copied",
      find: "Find in file...", wrap: "Wrap", toc: "Outline", lines: "lines",
      loadMore: "Load more", truncated: "Truncated", loading: "Loading...",
      error: "Error", filterRows: "Filter rows...", rows: "rows", cols: "cols",
      delimiter: "Delimiter", encoding: "Encoding", freezeHeader: "Freeze 1st row",
      auto: "Auto", comma: "Comma (,)", semicolon: "Semicolon (;)", tabDelimiter: "Tab (\\t)",
      prev: "Prev", next: "Next", page: "Page", of: "of",
      fitWidth: "Fit Width", fitPage: "Fit Page", darkInvert: "Dark Invert",
      thumbnails: "Pages", outline: "Outline", noOutline: "No outline",
      treeView: "Tree", rawView: "Raw", expandAll: "Expand All", collapseAll: "Collapse All",
      copyPath: "Copy Path", copyVal: "Copy Value", format: "Format", minify: "Minify",
      searchTree: "Search files...", files: "files", dirs: "folders",
      uncompressed: "uncompressed", ratio: "ratio",
      extractHere: "Extract to Folder", extractTo: "Extract to...",
      extractFile: "Extract File", extractedTo: "Extracted to",
      archivePassword: "Archive password", archivePasswordDesc: "Enter the password to extract this archive.",
      archivePasswordInvalid: "Incorrect password or damaged archive.",
      extractAll: "Extract All", extractSubmit: "Extract", extractCancel: "Cancel",
      encryptedArchive: "This archive is password-protected and cannot be previewed.",
      binaryFile: "Binary file preview (hex dump)",
      remoteConfirmTitle: "Large Remote File",
      remoteConfirmDesc: "This remote file is {size} (exceeds {limit} auto-cache limit). Download to temporary cache for preview?",
      downloadPreview: "Download & Preview",
      downloading: "Downloading remote file...",
      cellDetail: "Cell Content", close: "Close", copyCell: "Copy cell",
      rowNum: "Row", colNum: "Col",
      sheetTruncated: "Sheet capped at 50,000 rows",
      noMatch: "No matches",
      allLoaded: "All loaded",
      viewMode: "View", sidebar: "Sidebar", pageNav: "Page",
      zoomIn: "Zoom in", zoomOut: "Zoom out", actualSize: "Actual size", fitView: "Fit",
      rotate: "Rotate 90°", transparency: "Transparency grid",
      findPrev: "Previous match", findNext: "Next match", closeFind: "Close find",
      copyContent: "Copy", saveFile: "Save", openFind: "Find",
      unsaved: "Unsaved changes", saveFailed: "Save failed", savingFailed: "Save failed",
      conflictTitle: "File changed on disk", conflictDesc: "This file was modified by another app since it was loaded.",
      reloadFromDisk: "Reload", overwriteSave: "Overwrite", cancel: "Cancel",
      editUnavailable: "Editing unavailable", editBlockedBinary: "Binary files cannot be edited",
      editBlockedEncoding: "Only UTF-8 files can be edited", editBlockedTooLarge: "File is too large to edit (max 4 MB)",
      reloadedFromDisk: "Reloaded from disk", overwriteConfirm: "Overwrite external changes?",
      sourceMode: "Source editor", wysiwygLoadFailed: "Could not load the WYSIWYG editor; switched to source",
      wysiwygFallbackMdx: "MDX files use the source editor",
      wysiwygFallbackFrontmatter: "Frontmatter detected - using source editor",
      wysiwygFallbackTooLarge: "Large file - using source editor",
      wysiwygFallbackReferenceLinks: "Reference links - using source editor",
      wysiwygFallbackFootnotes: "Footnotes - using source editor",
      wysiwygFallbackInlineHtml: "Inline HTML - using source editor",
      wysiwygFallbackUnstable: "Unsupported syntax - using source editor",
      jsonInvalid: "Invalid JSON", jsonInvalidStatus: "Invalid JSON: {msg}", lineCount: "lines",
      savedToDisk: "Saved",
      findWord: "Find in document...", wordParagraphs: "paragraphs", wordChars: "characters",
      wordEmpty: "This document is empty",
      wordPreviewError: "Word Preview Unavailable",
      wordEncrypted: "This Word document is encrypted or uses an unsupported legacy format.",
      wordCorrupt: "This Word document is damaged and cannot be previewed.",
      wordTooLarge: "This Word document is too large to preview.",
      wordTruncated: "This document is long; only the first part is shown.",
      wordImageUnavailable: "Image unavailable",
      wordOpenHint: "Open this file in your default word processor to view the full content."
    },
    "zh-CN": {
      save: "保存", saving: "正在保存...", saved: "已保存", copy: "复制", copied: "已复制",
      find: "页内查找...", wrap: "自动换行", toc: "目录大纲", lines: "行",
      loadMore: "加载更多", truncated: "已截断", loading: "加载中...",
      error: "错误", filterRows: "筛选行...", rows: "行", cols: "列",
      delimiter: "分隔符", encoding: "编码", freezeHeader: "冻结首行",
      auto: "自动", comma: "逗号 (,)", semicolon: "分号 (;)", tabDelimiter: "制表符 (\\t)",
      prev: "上一页", next: "下一页", page: "页", of: "/",
      fitWidth: "适应宽度", fitPage: "适应整页", darkInvert: "深色反色",
      thumbnails: "缩略图", outline: "目录", noOutline: "无目录大纲",
      treeView: "树形视图", rawView: "高亮源码", expandAll: "全部展开", collapseAll: "全部折叠",
      copyPath: "复制路径", copyVal: "复制值", format: "格式化", minify: "压缩",
      searchTree: "搜索包内文件...", files: "个文件", dirs: "个目录",
      uncompressed: "解压后", ratio: "压缩率",
      extractHere: "解压到同名目录", extractTo: "解压到...",
      extractFile: "解压此文件", extractedTo: "已解压至",
      archivePassword: "压缩包密码", archivePasswordDesc: "请输入密码以解压此压缩包。",
      archivePasswordInvalid: "密码错误或压缩包已损坏。",
      extractAll: "解压全部", extractSubmit: "解压", extractCancel: "取消",
      encryptedArchive: "该压缩包已加密（受密码保护），暂不支持预览。",
      binaryFile: "二进制文件（十六进制摘要）",
      remoteConfirmTitle: "远程大文件确认",
      remoteConfirmDesc: "该远程文件大小为 {size}（超过 {limit} 自动缓存阈值），是否下载到本地临时缓存进行预览？",
      downloadPreview: "下载并预览",
      downloading: "正在拉取远程文件...",
      cellDetail: "单元格详情", close: "关闭", copyCell: "复制单元格",
      rowNum: "行", colNum: "列",
      sheetTruncated: "工作表已限制最多显示 50,000 行",
      noMatch: "无匹配结果",
      allLoaded: "已全部加载",
      viewMode: "视图", sidebar: "侧栏", pageNav: "页码",
      zoomIn: "放大", zoomOut: "缩小", actualSize: "实际大小", fitView: "适应窗口",
      rotate: "旋转 90°", transparency: "透明网格",
      findPrev: "上一个匹配", findNext: "下一个匹配", closeFind: "关闭查找",
      copyContent: "复制", saveFile: "保存", openFind: "查找",
      unsaved: "有未保存的修改", saveFailed: "保存失败", savingFailed: "保存失败",
      conflictTitle: "文件已被外部修改", conflictDesc: "该文件在加载后已被其他应用修改。",
      reloadFromDisk: "重新加载", overwriteSave: "覆盖保存", cancel: "取消",
      editUnavailable: "暂不可编辑", editBlockedBinary: "二进制文件不可编辑",
      editBlockedEncoding: "仅支持编辑 UTF-8 编码文件", editBlockedTooLarge: "文件过大，暂不支持编辑（上限 4 MB）",
      reloadedFromDisk: "已从磁盘重新加载", overwriteConfirm: "确定覆盖外部修改吗？",
      sourceMode: "源码编辑", wysiwygLoadFailed: "无法加载所见即所得编辑器，已切换到源码编辑",
      wysiwygFallbackMdx: "MDX 文件使用源码编辑",
      wysiwygFallbackFrontmatter: "含 frontmatter，使用源码编辑",
      wysiwygFallbackTooLarge: "文件较大，使用源码编辑",
      wysiwygFallbackReferenceLinks: "引用式链接使用源码编辑",
      wysiwygFallbackFootnotes: "脚注使用源码编辑",
      wysiwygFallbackInlineHtml: "行内 HTML 使用源码编辑",
      wysiwygFallbackUnstable: "特殊语法使用源码编辑",
      jsonInvalid: "JSON 语法错误", jsonInvalidStatus: "JSON 语法错误：{msg}", lineCount: "行",
      savedToDisk: "已保存",
      findWord: "文档内查找...", wordParagraphs: "段", wordChars: "字",
      wordEmpty: "该文档为空",
      wordPreviewError: "无法预览 Word 文档",
      wordEncrypted: "该 Word 文档已加密，或使用了暂不支持的旧版格式。",
      wordCorrupt: "该 Word 文档已损坏，无法预览。",
      wordTooLarge: "该 Word 文档体积过大，暂无法预览。",
      wordTruncated: "文档较长，仅展示前面的内容。",
      wordImageUnavailable: "图片无法显示",
      wordOpenHint: "可使用系统默认的 Word 编辑器打开此文件查看完整内容。"
    }
  };

  function fmtSize(n) {
    if (n == null || isNaN(n)) return "0 B";
    if (n < 1024) return n + " B";
    if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
    if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + " MB";
    return (n / (1024 * 1024 * 1024)).toFixed(2) + " GB";
  }

  window.sonar = {
    theme: currentTheme,
    lang: currentLang,
    t(key, vars) {
      const dict = I18N[currentLang] || I18N.en;
      let s = dict[key] || I18N.en[key] || key;
      if (vars) {
        for (const [k, v] of Object.entries(vars)) {
          s = s.replace("{" + k + "}", String(v));
        }
      }
      return s;
    },
    fmtSize,
    icon(name) { return ICONS[name] || ICONS.command; },
    shortcut(key) {
      const mac = /Mac|iPhone|iPad/i.test(navigator.platform || "");
      return mac ? ("⌘" + key) : ("Ctrl+" + key);
    },
    onThemeChange(fn) { themeListeners.push(fn); },
    onLangChange(fn) { langListeners.push(fn); },
    onEditModeChange(fn) { editModeListeners.push(fn); if (editMode) { try { fn(editMode); } catch (_) {} } },
    isEditMode() { return editMode; },
    async setState(payload) {
      const res = await fetch(authURL("/api/file/state"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload || {}),
      });
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    setDirty(dirty) {
      const v = !!dirty;
      if (lastDirtyState === v) return Promise.resolve();
      lastDirtyState = v;
      return this.setState({ dirty: v }).catch(() => { lastDirtyState = null; });
    },
    setEditable(editable, reason) {
      const v = !!editable;
      const r = v ? "" : String(reason || "");
      if (lastEditableState && lastEditableState.editable === v && lastEditableState.reason === r) return Promise.resolve();
      lastEditableState = { editable: v, reason: r };
      return this.setState({ editable: v, editBlockReason: r }).catch(() => { lastEditableState = null; });
    },
    authURL,
    streamURL(extra) {
      return authURL("/api/file/stream", extra);
    },
    relativeURL(rel) {
      return authURL("/api/file/relative", { rel });
    },
    archiveRawURL(inner) {
      return authURL("/api/archive/raw", { inner });
    },
    async getMeta() {
      const res = await fetch(authURL("/api/file/meta"));
      if (!res.ok) throw new Error(await res.text());
      const m = await res.json();
      if (m.lang) applyLang(m.lang);
      if (m.theme && m.theme !== currentTheme) applyTheme(m.theme);
      if (typeof m.editEnabled === "boolean") applyEditMode(m.editEnabled);
      return m;
    },
    async readText(maxBytes = 512 * 1024) {
      const res = await fetch(authURL("/api/file/text", { maxBytes: String(maxBytes) }));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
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
      if (!res.ok) {
        let code = "save_failed";
        let message = await res.text();
        try {
          const data = JSON.parse(message);
          if (data && data.code) code = data.code;
          if (data && data.message) message = data.message;
        } catch (_) {}
        const err = new Error(message || code);
        err.code = code;
        err.status = res.status;
        throw err;
      }
      return res.json();
    },
    async parseCSV(opts = {}) {
      const q = {};
      if (opts.maxBytes) q.maxBytes = String(opts.maxBytes);
      if (opts.delimiter) q.delimiter = opts.delimiter;
      const res = await fetch(authURL("/api/csv/parse", q));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async getExcelMeta(confirm = false) {
      const res = await fetch(authURL("/api/excel/meta", confirm ? { confirm: "1" } : {}));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async getExcelSheet(opts = {}) {
      const q = {};
      if (opts.sheet) q.sheet = opts.sheet;
      if (opts.offset != null) q.offset = String(opts.offset);
      if (opts.limit != null) q.limit = String(opts.limit);
      if (opts.q) q.q = opts.q;
      if (opts.sortCol != null && opts.sortCol >= 0) q.sortCol = String(opts.sortCol);
      if (opts.sortAsc != null) q.sortAsc = opts.sortAsc ? "1" : "0";
      if (opts.freezeHeader) q.freezeHeader = "1";
      if (opts.confirm) q.confirm = "1";
      const res = await fetch(authURL("/api/excel/sheet", q));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async getWordMeta(confirm = false) {
      const res = await fetch(authURL("/api/word/meta", confirm ? { confirm: "1" } : {}));
      if (!res.ok) throw await wordAPIError(res);
      return res.json();
    },
    async getWordBlocks(opts = {}) {
      const q = {};
      if (opts.offset != null) q.offset = String(opts.offset);
      if (opts.limit != null) q.limit = String(opts.limit);
      if (opts.confirm) q.confirm = "1";
      const res = await fetch(authURL("/api/word/blocks", q));
      if (!res.ok) throw await wordAPIError(res);
      return res.json();
    },
    wordImageURL(id) {
      return authURL("/api/word/image", { id: String(id || "") });
    },
    async listArchive(confirm = false) {
      const res = await fetch(authURL("/api/archive/list", confirm ? { confirm: "1" } : {}));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async readArchiveEntry(inner) {
      const res = await fetch(authURL("/api/archive/read", { inner }));
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async extractArchive(opts, confirm) {
      const res = await fetch(authURL("/api/archive/extract", confirm ? { confirm: "1" } : {}), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(opts || {}),
      });
      if (res.status === 422) {
        const { code } = await res.json();
        if (code === "password_required" || code === "password_invalid") {
          return { passwordError: code };
        }
        throw new Error(code);
      }
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async cacheProgress() {
      const res = await fetch(authURL("/api/cache/progress"));
      if (!res.ok) return { state: "idle", bytesDone: 0, bytesTotal: 0 };
      return res.json();
    },
    async openExternal(url) {
      await fetch(authURL("/api/action/open-external"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ url }),
      });
    },
    async openRelative(rel) {
      await fetch(authURL("/api/action/open-relative"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ rel }),
      });
    },
    async copyText(text) {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch (_) {
        const ta = document.createElement("textarea");
        ta.value = text;
        ta.style.position = "fixed";
        ta.style.opacity = "0";
        document.body.appendChild(ta);
        ta.select();
        const ok = document.execCommand("copy");
        ta.remove();
        return ok;
      }
    },
    async setToolbar(spec) {
      const res = await fetch(authURL("/api/toolbar/register"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(spec || {}),
      });
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    async setToolbarState(patch) {
      const res = await fetch(authURL("/api/toolbar/state"), {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(patch || {}),
      });
      if (!res.ok) throw new Error(await res.text());
      return res.json();
    },
    onToolbarAction(fn) {
      toolbarHandler = typeof fn === "function" ? fn : null;
      if (toolbarHandler && pendingToolbarEvents.length) {
        const queued = pendingToolbarEvents.splice(0);
        for (const ev of queued) {
          try {
            toolbarHandler(String(ev.id || ""), ev);
          } catch (_) {}
        }
      }
    },
    renderRemoteConfirm(container, size, limitBytes, onConfirm) {
      container.innerHTML = "";
      const card = document.createElement("div");
      card.className = "sonar-card";
      card.innerHTML =
        '<div class="sonar-card-title">' + window.sonar.t("remoteConfirmTitle") + '</div>' +
        '<div class="sonar-card-desc">' + window.sonar.t("remoteConfirmDesc", { size: fmtSize(size), limit: fmtSize(limitBytes) }) + '</div>' +
        '<div class="sonar-progress" style="display:none"><div class="sonar-progress-bar"></div></div>' +
        '<div style="display:flex;align-items:center;gap:10px">' +
          '<button class="sonar-btn primary" id="sonarConfirmBtn">' + window.sonar.t("downloadPreview") + '</button>' +
          '<span id="sonarProgText" class="mono" style="font-size:11.5px;color:var(--text-muted)"></span>' +
        '</div>';
      container.appendChild(card);
      const btn = card.querySelector("#sonarConfirmBtn");
      const progWrap = card.querySelector(".sonar-progress");
      const progBar = card.querySelector(".sonar-progress-bar");
      const progText = card.querySelector("#sonarProgText");
      btn.onclick = async () => {
        btn.disabled = true;
        progWrap.style.display = "block";
        progText.textContent = window.sonar.t("downloading");
        const timer = setInterval(async () => {
          const p = await window.sonar.cacheProgress();
          if (p.bytesTotal > 0) {
            const pct = Math.min(100, Math.round((p.bytesDone / p.bytesTotal) * 100));
            progBar.style.width = pct + "%";
            progText.textContent = fmtSize(p.bytesDone) + " / " + fmtSize(p.bytesTotal) + " (" + pct + "%)";
          }
        }, 250);
        try {
          await onConfirm();
        } finally {
          clearInterval(timer);
        }
      };
    }
  };
})();
`
