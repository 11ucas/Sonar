package sonarsync

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	UnavailableSourceMissing    = "source_missing"
	UnavailableSourceUnreadable = "source_unreadable"
	UnavailableTargetRemoved    = "target_removed"
	UnavailableTargetOffline    = "target_offline"
	UnavailableTargetReadOnly   = "target_readonly"
	UnavailableTargetRoot       = "target_root_missing"
	UnavailableTargetError      = "target_error"
	UnavailableScheduleError    = "schedule_error"
)

// Options tunes retry/reconcile timing and is also used by tests.
type Options struct {
	RetryDelays      []time.Duration
	UnavailableRetry time.Duration
	RealtimeVerify   time.Duration
	WatchDebounce    time.Duration
	DisableWatchers  bool
	Now              func() time.Time
}

func (o Options) withDefaults() Options {
	if len(o.RetryDelays) == 0 {
		o.RetryDelays = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 24 * time.Hour}
	}
	if o.UnavailableRetry <= 0 {
		o.UnavailableRetry = 20 * time.Second
	}
	if o.RealtimeVerify <= 0 {
		o.RealtimeVerify = 24 * time.Hour
	}
	if o.WatchDebounce <= 0 {
		o.WatchDebounce = 600 * time.Millisecond
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

type unreadKey struct {
	cfgID string
	abs   string
}

// Manager owns Sonar Sync configs, persistent summaries/history, watcher runners
// and the in-memory badge aggregation used by the UI.
type Manager struct {
	reg  *provider.Registry
	st   *store.Store
	opts Options
	now  func() time.Time

	// applyOverride replaces apply.Apply in tests; nil uses the real engine.
	applyOverride applyFunc

	opMu sync.Mutex // serializes config mutations and runner replacement

	mu      sync.Mutex
	runners map[string]*runner
	order   []string

	statusMu        sync.Mutex
	activeByConfig  map[string]map[string]string // config -> rel -> abs source
	unreadByConfig  map[string]map[string]string // config -> rel -> abs source
	activeFileRefs  map[string]int
	unreadFileRefs  map[string]int
	activeDirCounts map[string]int
	unreadDirCounts map[string]int

	subMu       sync.Mutex
	nextSubID   uint64
	subscribers map[uint64]func()

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	closed bool
}

// NewManager creates a manager. Call Start to load configs and launch runners.
func NewManager(reg *provider.Registry, st *store.Store, opts Options) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	o := opts.withDefaults()
	return &Manager{
		reg: reg, st: st, opts: o, now: o.Now,
		runners:         map[string]*runner{},
		activeByConfig:  map[string]map[string]string{},
		unreadByConfig:  map[string]map[string]string{},
		activeFileRefs:  map[string]int{},
		unreadFileRefs:  map[string]int{},
		activeDirCounts: map[string]int{},
		unreadDirCounts: map[string]int{},
		subscribers:     map[uint64]func(){},
		ctx:             ctx,
		cancel:          cancel,
	}
}

// Start loads persisted configs and starts enabled runners.
func (m *Manager) Start() error {
	if m == nil || m.st == nil {
		return nil
	}
	recs, err := m.st.ListSyncConfigs(m.ctx)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		cfg, err := configFromRecord(rec)
		if err != nil {
			continue
		}
		states, _ := m.st.ListSyncStates(m.ctx, cfg.ID)
		for _, st := range states {
			if st.FailureUnread {
				m.addUnread(cfg.ID, st.RelPath, st.SourcePath)
			}
		}
		m.pruneUncoveredForConfig(cfg)
		r := newRunner(m, cfg)
		m.mu.Lock()
		m.runners[cfg.ID] = r
		m.order = append(m.order, cfg.ID)
		m.mu.Unlock()
		if cfg.Enabled {
			m.startRunner(r, true)
		}
	}
	return nil
}

// Close stops all runners and watchers.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.opMu.Lock()
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		m.opMu.Unlock()
		return
	}
	m.closed = true
	runners := make([]*runner, 0, len(m.runners))
	for _, r := range m.runners {
		runners = append(runners, r)
	}
	m.mu.Unlock()
	m.cancel()
	for _, r := range runners {
		r.stop()
	}
	m.opMu.Unlock()
	m.wg.Wait()
}

// Subscribe registers a change callback and returns an unsubscribe function.
func (m *Manager) Subscribe(fn func()) func() {
	if m == nil || fn == nil {
		return func() {}
	}
	m.subMu.Lock()
	m.nextSubID++
	id := m.nextSubID
	m.subscribers[id] = fn
	m.subMu.Unlock()
	return func() {
		m.subMu.Lock()
		delete(m.subscribers, id)
		m.subMu.Unlock()
	}
}

func (m *Manager) notify() {
	if m == nil {
		return
	}
	m.subMu.Lock()
	cbs := make([]func(), 0, len(m.subscribers))
	for _, fn := range m.subscribers {
		cbs = append(cbs, fn)
	}
	m.subMu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

// SetNowForTest overrides the clock; tests only.
func (m *Manager) SetNowForTest(fn func() time.Time) {
	if fn != nil {
		m.now = fn
	}
}

// ---- In-memory status aggregation ----

func (m *Manager) adjustDirCounts(counts map[string]int, abs string, delta int) {
	dir := filepath.Dir(filepath.Clean(abs))
	for {
		n := counts[dir] + delta
		if n <= 0 {
			delete(counts, dir)
		} else {
			counts[dir] = n
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
}

func (m *Manager) addActive(cfg Config, rel string) {
	abs := filepath.Clean(joinRel(cfg.SourcePath, rel))
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	byCfg := m.activeByConfig[cfg.ID]
	if byCfg == nil {
		byCfg = map[string]string{}
		m.activeByConfig[cfg.ID] = byCfg
	}
	if _, exists := byCfg[rel]; exists {
		return
	}
	byCfg[rel] = abs
	if m.activeFileRefs[abs] == 0 {
		m.adjustDirCounts(m.activeDirCounts, abs, 1)
	}
	m.activeFileRefs[abs]++
}

func (m *Manager) removeActive(cfgID, rel string) {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	byCfg := m.activeByConfig[cfgID]
	if byCfg == nil {
		return
	}
	abs, ok := byCfg[rel]
	if !ok {
		return
	}
	delete(byCfg, rel)
	if len(byCfg) == 0 {
		delete(m.activeByConfig, cfgID)
	}
	m.activeFileRefs[abs]--
	if m.activeFileRefs[abs] <= 0 {
		delete(m.activeFileRefs, abs)
		m.adjustDirCounts(m.activeDirCounts, abs, -1)
	}
}

func (m *Manager) addUnread(cfgID, rel, abs string) {
	abs = filepath.Clean(abs)
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	byCfg := m.unreadByConfig[cfgID]
	if byCfg == nil {
		byCfg = map[string]string{}
		m.unreadByConfig[cfgID] = byCfg
	}
	if _, exists := byCfg[rel]; exists {
		return
	}
	byCfg[rel] = abs
	if m.unreadFileRefs[abs] == 0 {
		m.adjustDirCounts(m.unreadDirCounts, abs, 1)
	}
	m.unreadFileRefs[abs]++
}

func (m *Manager) removeUnread(cfgID, rel string) {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	byCfg := m.unreadByConfig[cfgID]
	if byCfg == nil {
		return
	}
	abs, ok := byCfg[rel]
	if !ok {
		return
	}
	delete(byCfg, rel)
	if len(byCfg) == 0 {
		delete(m.unreadByConfig, cfgID)
	}
	m.unreadFileRefs[abs]--
	if m.unreadFileRefs[abs] <= 0 {
		delete(m.unreadFileRefs, abs)
		m.adjustDirCounts(m.unreadDirCounts, abs, -1)
	}
}

func (m *Manager) removeUnreadBySource(cfgID, abs string) {
	abs = filepath.Clean(abs)
	m.statusMu.Lock()
	var rels []string
	for rel, p := range m.unreadByConfig[cfgID] {
		if p == abs {
			rels = append(rels, rel)
		}
	}
	m.statusMu.Unlock()
	for _, rel := range rels {
		m.removeUnread(cfgID, rel)
	}
}

func (m *Manager) clearActiveForConfig(cfgID string) {
	m.statusMu.Lock()
	var rels []string
	for rel := range m.activeByConfig[cfgID] {
		rels = append(rels, rel)
	}
	m.statusMu.Unlock()
	for _, rel := range rels {
		m.removeActive(cfgID, rel)
	}
}

func (m *Manager) clearUnreadForConfig(cfgID string) {
	m.statusMu.Lock()
	var rels []string
	for rel := range m.unreadByConfig[cfgID] {
		rels = append(rels, rel)
	}
	m.statusMu.Unlock()
	for _, rel := range rels {
		m.removeUnread(cfgID, rel)
	}
}

// GlobalBadge returns the settings-row badge state.
func (m *Manager) GlobalBadge() Badge {
	if m == nil {
		return Badge{}
	}
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	if n := len(m.unreadFileRefs); n > 0 {
		return Badge{Kind: BadgeFailed, Count: n}
	}
	if n := len(m.activeFileRefs); n > 0 {
		return Badge{Kind: BadgeSyncing, Count: n}
	}
	return Badge{}
}

// PathBadge returns the badge for a local file or folder. Folder counts aggregate
// all covered files underneath, including ancestors and intermediate directories.
func (m *Manager) PathBadge(localPath string, isDir bool) Badge {
	if m == nil || localPath == "" {
		return Badge{}
	}
	m.statusMu.Lock()
	idle := len(m.activeFileRefs) == 0 && len(m.unreadFileRefs) == 0
	m.statusMu.Unlock()
	if idle {
		return Badge{}
	}
	clean := filepath.Clean(localPath)
	resolved := resolveLocalPath(clean)
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	lookup := func(p string) (int, int) {
		if isDir {
			return m.activeDirCounts[p], m.unreadDirCounts[p]
		}
		return m.activeFileRefs[p], m.unreadFileRefs[p]
	}
	active, unread := lookup(clean)
	if active == 0 && unread == 0 && resolved != clean {
		active, unread = lookup(resolved)
	}
	if unread > 0 {
		return Badge{Kind: BadgeFailed, Count: unread}
	}
	if active > 0 {
		return Badge{Kind: BadgeSyncing, Count: active}
	}
	return Badge{}
}

func resolveLocalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}
	return clean
}

// ---- Config views & lookup ----

// Configs returns UI-ready views in creation order.
func (m *Manager) Configs() []ConfigView {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ConfigView, 0, len(m.order))
	for _, id := range m.order {
		r, ok := m.runners[id]
		if !ok {
			continue
		}
		v := ConfigView{Config: r.cfg}
		if r.isScanning() {
			v.Checking = true
		}
		if code, detail, unavailable := r.unavailableState(); unavailable {
			v.UnavailableCode = code
			v.UnavailableDetail = detail
		}
		if p, ok := m.reg.Get(r.cfg.TargetHostID); ok {
			v.TargetHostName = p.DisplayName()
			v.TargetKind = p.Kind()
			if pr, ok := p.(provider.PathResolver); ok {
				v.TargetDisplayPath = pr.DisplayPath(r.cfg.TargetPath)
			}
		}
		out = append(out, v)
	}
	return out
}

func (m *Manager) configByID(id string) (Config, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.runners[id]
	if !ok {
		return Config{}, false
	}
	return r.cfg, true
}

// History returns immutable history rows for a config or local path scope.
func (m *Manager) History(configID, pathScope string, isDir bool) []store.SyncHistoryRecord {
	if m == nil || m.st == nil {
		return nil
	}
	if pathScope != "" {
		pathScope = resolveLocalPath(pathScope)
	}
	rows, err := m.st.ListSyncHistory(context.Background(), configID, pathScope, isDir, store.SyncHistoryMax)
	if err != nil {
		return nil
	}
	return rows
}

// MarkRead clears unread failure badges for a config or a local file/folder scope.
func (m *Manager) MarkRead(configID, scopePath string, isDir bool) {
	if m == nil || m.st == nil {
		return
	}
	var (
		affected []store.SyncReadScope
		err      error
	)
	if configID != "" {
		affected, err = m.st.MarkSyncReadByConfig(context.Background(), configID)
	} else if scopePath != "" {
		affected, err = m.st.MarkSyncReadByPath(context.Background(), resolveLocalPath(scopePath), isDir)
	}
	if err != nil {
		return
	}
	for _, sc := range affected {
		m.removeUnreadBySource(sc.ConfigID, sc.SourcePath)
	}
	if len(affected) > 0 {
		m.notify()
	}
}

// FileStates returns per-config durable latest sync results for a local file.
func (m *Manager) FileStates(sourcePath string) []FileStateView {
	if m == nil || m.st == nil || sourcePath == "" {
		return nil
	}
	clean := resolveLocalPath(sourcePath)
	info, err := os.Lstat(clean)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	configs := m.Configs()
	var out []FileStateView
	for _, cv := range configs {
		cfg := cv.Config
		rel, ok := absToRel(cfg.SourcePath, clean)
		if !ok {
			continue
		}
		if !cfg.Matches(rel, filepath.Base(clean), info.Size()) {
			continue
		}
		st, ok, err := m.st.GetSyncState(context.Background(), cfg.ID, rel)
		if err != nil {
			continue
		}
		row := FileStateView{
			ConfigID:          cfg.ID,
			TargetHostName:    cv.TargetHostName,
			TargetDisplayPath: cfg.TargetDisplayPath,
			TargetKind:        cv.TargetKind,
			Enabled:           cfg.Enabled,
		}
		if row.TargetHostName == "" {
			row.TargetHostName = cfg.TargetHostName
		}
		if pr := m.pathResolver(cfg.TargetHostID); pr != nil {
			row.TargetDisplayPath = pr.DisplayPath(cfg.TargetPath)
		}
		row.Enabled = cfg.Enabled
		if ok {
			row.Status = st.LastStatus
			row.LastAttemptAt = st.LastAttemptAt
			row.LastError = st.LastError
		}
		if m.isActive(cfg.ID, rel) {
			row.Status = "syncing"
		}
		out = append(out, row)
	}
	return out
}

func (m *Manager) isActive(cfgID, rel string) bool {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	_, ok := m.activeByConfig[cfgID][rel]
	return ok
}

func (m *Manager) pathResolver(hostID provider.HostID) provider.PathResolver {
	if m == nil || m.reg == nil {
		return nil
	}
	p, ok := m.reg.Get(hostID)
	if !ok {
		return nil
	}
	pr, _ := p.(provider.PathResolver)
	return pr
}

// ---- Validation / helpers ----

func canonicalSourcePath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", validationErr("source_missing", "")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", validationErr("source_missing", raw)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", validationErr("source_missing", raw)
	}
	resolved = filepath.Clean(resolved)
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", validationErr("source_not_dir", raw)
	}
	return resolved, nil
}

func targetDisplayPath(p provider.FileProvider, targetPath string) string {
	if pr, ok := p.(provider.PathResolver); ok {
		return pr.DisplayPath(targetPath)
	}
	return targetPath
}

func normalizeTargetPath(p provider.FileProvider, targetPath string) string {
	targetPath = strings.TrimSpace(targetPath)
	if targetPath == "" {
		return ""
	}
	if p != nil && p.Kind() == "s3" {
		return path.Clean(strings.ReplaceAll(targetPath, "\\", "/"))
	}
	return path.Clean(strings.ReplaceAll(targetPath, "\\", "/"))
}

func (m *Manager) validateTargetDirectory(ctx context.Context, p provider.FileProvider, targetPath string, requireExists bool) error {
	if p == nil {
		return validationErr("target_removed", "")
	}
	if !ensureTargetOnline(ctx, p) {
		return validationErr("target_offline", p.DisplayName())
	}
	if !p.Capabilities().Writable {
		return validationErr("target_readonly", p.DisplayName())
	}
	if targetPath == "" {
		return validationErr("target_root_missing", "")
	}
	if p.Kind() == "s3" && !requireExists {
		return nil
	}
	stat := func() (provider.Entry, error) {
		checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		return p.Stat(checkCtx, targetPath)
	}
	st, err := stat()
	if err != nil && !p.Online() && ensureTargetOnline(ctx, p) {
		st, err = stat()
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || strings.Contains(strings.ToLower(err.Error()), "not exist") || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return validationErr("target_root_missing", targetDisplayPath(p, targetPath))
		}
		if !p.Online() {
			return validationErr("target_offline", p.DisplayName())
		}
		return validationErr("target_root_missing", err.Error())
	}
	if !st.IsDir {
		return validationErr("target_root_missing", targetDisplayPath(p, targetPath))
	}
	return nil
}

func newConfigID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "sync-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("sync-%d", time.Now().UnixNano())
}

func configToRecord(cfg Config) (store.SyncConfigRecord, error) {
	inc, err := json.Marshal(cfg.Match)
	if err != nil {
		return store.SyncConfigRecord{}, err
	}
	ign, err := json.Marshal(cfg.Ignore)
	if err != nil {
		return store.SyncConfigRecord{}, err
	}
	if len(cfg.Match) == 0 {
		inc = []byte("[]")
	}
	if len(cfg.Ignore) == 0 {
		ign = []byte("[]")
	}
	return store.SyncConfigRecord{
		ID: cfg.ID, SourcePath: cfg.SourcePath, TargetHostID: string(cfg.TargetHostID),
		TargetHostName: cfg.TargetHostName, TargetKind: cfg.TargetKind, TargetPath: cfg.TargetPath,
		TargetDisplayPath: cfg.TargetDisplayPath, Mode: cfg.Mode, DailyTime: cfg.DailyTime,
		IncludeRulesJSON: string(inc), IgnoreRulesJSON: string(ign), Enabled: cfg.Enabled,
		CreatedAt: cfg.CreatedAt, UpdatedAt: cfg.UpdatedAt,
	}, nil
}

func (m *Manager) checkSourceDuplicate(sourcePath, excludeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := sourceKey(sourcePath)
	for id, r := range m.runners {
		if id == excludeID {
			continue
		}
		if sourceKey(r.cfg.SourcePath) == key {
			return validationErr("source_duplicate", r.cfg.SourcePath)
		}
	}
	return nil
}

func (m *Manager) checkTargetOverlap(hostID provider.HostID, targetPath, excludeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.runners {
		if id == excludeID || r.cfg.TargetHostID != hostID {
			continue
		}
		if targetPathsOverlap(r.cfg.TargetPath, targetPath) {
			return validationErr("target_overlap", r.cfg.SourcePath)
		}
	}
	return nil
}

// ---- Config mutations ----

// CreateConfig validates, persists and starts a new enabled config.
func (m *Manager) CreateConfig(ctx context.Context, in ConfigInput) (ConfigView, error) {
	if m == nil || m.st == nil {
		return ConfigView{}, errors.New("sync manager unavailable")
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	now := m.now()
	in, err := NormalizeConfigInput(in)
	if err != nil {
		return ConfigView{}, err
	}
	source, err := canonicalSourcePath(in.SourcePath)
	if err != nil {
		return ConfigView{}, err
	}
	if err := m.checkSourceDuplicate(source, ""); err != nil {
		return ConfigView{}, err
	}
	if in.TargetHostID == "" || in.TargetHostID == provider.LocalHostID {
		return ConfigView{}, validationErr("target_removed", "")
	}
	dp, ok := m.reg.Get(in.TargetHostID)
	if !ok {
		return ConfigView{}, validationErr("target_removed", "")
	}
	tpath := normalizeTargetPath(dp, in.TargetPath)
	if err := m.validateTargetDirectory(ctx, dp, tpath, true); err != nil {
		return ConfigView{}, err
	}
	if err := m.checkTargetOverlap(in.TargetHostID, tpath, ""); err != nil {
		return ConfigView{}, err
	}
	cfg := Config{
		ID: newConfigID(), SourcePath: source, TargetHostID: in.TargetHostID,
		TargetHostName: dp.DisplayName(), TargetKind: dp.Kind(), TargetPath: tpath,
		TargetDisplayPath: targetDisplayPath(dp, tpath), Mode: in.Mode, DailyTime: in.DailyTime,
		Match: in.Match, Ignore: in.Ignore, Enabled: true, CreatedAt: now.UnixMilli(), UpdatedAt: now.UnixMilli(),
	}
	if err := cfg.prepare(); err != nil {
		return ConfigView{}, validationErr("invalid_rule", err.Error())
	}
	rec, err := configToRecord(cfg)
	if err != nil {
		return ConfigView{}, err
	}
	if err := m.st.UpsertSyncConfig(context.Background(), rec, false); err != nil {
		return ConfigView{}, err
	}
	r := newRunner(m, cfg)
	m.mu.Lock()
	m.runners[cfg.ID] = r
	m.order = append(m.order, cfg.ID)
	m.mu.Unlock()
	m.startRunner(r, true)
	m.notify()
	views := m.Configs()
	for _, v := range views {
		if v.ID == cfg.ID {
			return v, nil
		}
	}
	return ConfigView{Config: cfg}, nil
}

// UpdateConfig validates and persists edits. Source/target changes reset history,
// states and unread badges; rule/time-only edits keep them.
func (m *Manager) UpdateConfig(ctx context.Context, id string, in ConfigInput) (ConfigView, error) {
	if m == nil || m.st == nil {
		return ConfigView{}, errors.New("sync manager unavailable")
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	oldCfg, ok := m.configByID(id)
	if !ok {
		return ConfigView{}, validationErr("not_found", "")
	}
	now := m.now()
	in, err := NormalizeConfigInput(in)
	if err != nil {
		return ConfigView{}, err
	}
	source := ""
	if raw := strings.TrimSpace(in.SourcePath); raw != "" {
		if abs, absErr := filepath.Abs(raw); absErr == nil && sourceKey(abs) == sourceKey(oldCfg.SourcePath) {
			// Editing an unavailable source folder is allowed as long as its path is unchanged.
			source = oldCfg.SourcePath
		}
	}
	if source == "" {
		var err error
		source, err = canonicalSourcePath(in.SourcePath)
		if err != nil {
			return ConfigView{}, err
		}
	}
	if err := m.checkSourceDuplicate(source, id); err != nil {
		return ConfigView{}, err
	}
	sourceChanged := sourceKey(source) != sourceKey(oldCfg.SourcePath)
	targetInputPath := strings.TrimSpace(in.TargetPath)
	// Normalize target path using provider when available; fall back to slash clean.
	var dp provider.FileProvider
	if p, ok := m.reg.Get(in.TargetHostID); ok {
		dp = p
		targetInputPath = normalizeTargetPath(p, targetInputPath)
	} else {
		targetInputPath = pathKey(targetInputPath)
	}
	targetChanged := in.TargetHostID != oldCfg.TargetHostID || targetInputPath != oldCfg.TargetPath
	targetName := oldCfg.TargetHostName
	targetKind := oldCfg.TargetKind
	targetDisp := oldCfg.TargetDisplayPath
	if targetChanged {
		if in.TargetHostID == "" || in.TargetHostID == provider.LocalHostID {
			return ConfigView{}, validationErr("target_removed", "")
		}
		if dp == nil {
			return ConfigView{}, validationErr("target_removed", "")
		}
		if err := m.validateTargetDirectory(ctx, dp, targetInputPath, true); err != nil {
			return ConfigView{}, err
		}
		if err := m.checkTargetOverlap(in.TargetHostID, targetInputPath, id); err != nil {
			return ConfigView{}, err
		}
		targetName = dp.DisplayName()
		targetKind = dp.Kind()
		targetDisp = targetDisplayPath(dp, targetInputPath)
	} else if dp != nil {
		targetName = dp.DisplayName()
		targetKind = dp.Kind()
		targetDisp = targetDisplayPath(dp, targetInputPath)
	}
	scopeChanged := sourceChanged || targetChanged || !sameRules(oldCfg.Match, in.Match) || !sameRules(oldCfg.Ignore, in.Ignore)
	resetData := sourceChanged || targetChanged
	modeChangedToRealtime := oldCfg.Mode != ModeRealtime && in.Mode == ModeRealtime
	newCfg := Config{
		ID: id, SourcePath: source, TargetHostID: in.TargetHostID, TargetHostName: targetName,
		TargetKind: targetKind, TargetPath: targetInputPath, TargetDisplayPath: targetDisp,
		Mode: in.Mode, DailyTime: in.DailyTime, Match: in.Match, Ignore: in.Ignore,
		Enabled: oldCfg.Enabled, CreatedAt: oldCfg.CreatedAt, UpdatedAt: now.UnixMilli(),
	}
	if err := newCfg.prepare(); err != nil {
		return ConfigView{}, validationErr("invalid_rule", err.Error())
	}
	// Stop the old runner before mutating persisted state.
	oldRunner := m.runnerByID(id)
	if oldRunner != nil {
		oldRunner.stop()
	}
	m.clearActiveForConfig(id)
	if resetData {
		m.clearUnreadForConfig(id)
	}
	rec, err := configToRecord(newCfg)
	if err != nil {
		return ConfigView{}, err
	}
	if err := m.st.UpsertSyncConfig(context.Background(), rec, resetData); err != nil {
		return ConfigView{}, err
	}
	if !resetData {
		m.pruneUncoveredForConfig(newCfg)
	}
	r := newRunner(m, newCfg)
	m.mu.Lock()
	m.runners[id] = r
	m.mu.Unlock()
	if newCfg.Enabled {
		immediate := scopeChanged || modeChangedToRealtime || newCfg.Mode == ModeRealtime
		m.startRunner(r, immediate)
	}
	m.notify()
	for _, v := range m.Configs() {
		if v.ID == id {
			return v, nil
		}
	}
	return ConfigView{Config: newCfg}, nil
}

func sameRules(a, b []Rule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if ruleKey(a[i]) != ruleKey(b[i]) {
			return false
		}
	}
	return true
}

func (m *Manager) runnerByID(id string) *runner {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runners[id]
}

// SetEnabled toggles a config on or off.
func (m *Manager) SetEnabled(id string, enabled bool) error {
	if m == nil || m.st == nil {
		return errors.New("sync manager unavailable")
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	oldCfg, ok := m.configByID(id)
	if !ok {
		return validationErr("not_found", "")
	}
	if oldCfg.Enabled == enabled {
		return nil
	}
	oldRunner := m.runnerByID(id)
	if oldRunner != nil {
		oldRunner.stop()
	}
	m.clearActiveForConfig(id)
	newCfg := oldCfg
	newCfg.Enabled = enabled
	newCfg.UpdatedAt = m.now().UnixMilli()
	rec, err := configToRecord(newCfg)
	if err != nil {
		return err
	}
	if err := m.st.UpsertSyncConfig(context.Background(), rec, false); err != nil {
		return err
	}
	r := newRunner(m, newCfg)
	m.mu.Lock()
	m.runners[id] = r
	m.mu.Unlock()
	if enabled {
		m.startRunner(r, true)
	}
	m.notify()
	return nil
}

// DeleteConfig removes the config, its history/states and stops its runner.
// Target files are never touched.
func (m *Manager) DeleteConfig(id string) error {
	if m == nil || m.st == nil {
		return errors.New("sync manager unavailable")
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	if _, ok := m.configByID(id); !ok {
		return validationErr("not_found", "")
	}
	if r := m.runnerByID(id); r != nil {
		r.stop()
	}
	m.clearActiveForConfig(id)
	m.clearUnreadForConfig(id)
	if err := m.st.DeleteSyncConfig(context.Background(), id); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.runners, id)
	filtered := m.order[:0]
	for _, oid := range m.order {
		if oid != id {
			filtered = append(filtered, oid)
		}
	}
	m.order = filtered
	m.mu.Unlock()
	m.notify()
	return nil
}

// SyncNow asks the runner to perform a full reconciliation immediately.
func (m *Manager) SyncNow(id string) {
	r := m.runnerByID(id)
	if r == nil || !r.cfg.Enabled {
		return
	}
	r.trigger(trigger{full: true})
}

// ListTargets returns writable non-local hosts for target selection.
func (m *Manager) ListTargets() []provider.HostInfo {
	if m == nil || m.reg == nil {
		return nil
	}
	var out []provider.HostInfo
	for _, h := range m.reg.Hosts() {
		if h.ID == provider.LocalHostID {
			continue
		}
		if !h.Capabilities.Writable {
			continue
		}
		out = append(out, h)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (m *Manager) startRunner(r *runner, immediate bool) {
	if r == nil {
		return
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		r.run(immediate)
	}()
}

// pruneUncoveredForConfig clears failure incidents/unread flags for files that
// no longer exist or no longer match the config's rules. History and summaries
// remain intact. It is a no-op while the source root itself is unavailable.
func (m *Manager) pruneUncoveredForConfig(cfg Config) {
	if m == nil || m.st == nil || cfg.SourcePath == "" {
		return
	}
	info, err := os.Stat(cfg.SourcePath)
	if err != nil || !info.IsDir() {
		return
	}
	states, err := m.st.ListSyncStates(context.Background(), cfg.ID)
	if err != nil {
		return
	}
	var clear []string
	for _, st := range states {
		if !st.FailureEvent && !st.FailureUnread {
			continue
		}
		abs := filepath.Clean(joinRel(cfg.SourcePath, st.RelPath))
		fi, statErr := os.Stat(abs)
		if statErr == nil && fi.Mode().IsRegular() && cfg.Matches(st.RelPath, filepath.Base(abs), fi.Size()) {
			continue
		}
		clear = append(clear, st.RelPath)
		m.removeUnreadBySource(cfg.ID, st.SourcePath)
	}
	if len(clear) > 0 {
		_ = m.st.ClearSyncStateIncidents(context.Background(), cfg.ID, clear)
	}
}

func (m *Manager) configPath(cfg Config, rel string) (string, bool) {
	if rel == "" {
		return "", false
	}
	return filepath.Clean(joinRel(cfg.SourcePath, rel)), true
}
