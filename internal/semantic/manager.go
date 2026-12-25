package semantic

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	defaultRescanInterval = 10 * time.Minute
	initialFailureBackoff = 5 * time.Second
	maxFailureBackoff     = 5 * time.Minute
	defaultMaxFileBytes   = int64(4 << 20)
	snippetMaxRunes       = 240
)

// Options configures local roots and filtering for a Manager.
type Options struct {
	Roots           []string
	IgnoreNames     []string
	ExcludePrefixes []string
	RescanInterval  time.Duration
	// MaxFileBytes caps single-file extraction size (defaults to 4 MiB).
	MaxFileBytes int64
	// EmbedderFactory overrides HTTP client construction (tests).
	EmbedderFactory func(config.SemanticConfig) (Embedder, error)
}

// Status is a snapshot for settings UI and diagnostics.
type Status struct {
	Enabled         bool      `json:"enabled"`
	Available       bool      `json:"available"`
	Running         bool      `json:"running"`
	IndexedFiles    int       `json:"indexed_files"`
	IndexedChunks   int       `json:"indexed_chunks"`
	LastError       string    `json:"last_error,omitempty"`
	LastRun         time.Time `json:"last_run,omitempty"`
	Model           string    `json:"model,omitempty"`
	Provider        string    `json:"provider,omitempty"`
	BudgetExhausted bool      `json:"budget_exhausted,omitempty"`
}

// Match is one semantic recall result before hybrid ranking.
type Match struct {
	HostID  string
	Path    string
	Snippet string
	Score   float64
}

// Manager incrementally indexes local text files into SQLite and answers
// vector queries. Background failures degrade to status reporting so callers
// can silently fall back to keyword search.
type Manager struct {
	store *store.Store

	opMu   sync.Mutex // serializes lifecycle/config changes
	runMu  sync.Mutex // serializes index passes
	mu     sync.RWMutex
	closed bool

	cfg          config.SemanticConfig
	embedder     Embedder
	roots        []string
	ignore       map[string]struct{}
	exclude      []string
	rescan       time.Duration
	maxFile      int64
	factory      func(config.SemanticConfig) (Embedder, error)
	workerCancel context.CancelFunc
	workerWG     sync.WaitGroup

	running         bool
	available       bool
	lastError       string
	lastRun         time.Time
	budgetExhausted bool
	backoff         time.Duration
}

var semanticSensitiveNames = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".password-store",
	"Keychains", "Credentials", "keychains",
}

// NewManager creates a manager. Call Start to launch background indexing.
// Configuration is normalized and disabled by default; no network request is
// made until Start/Configure with Enabled=true and an indexing pass or search.
func NewManager(st *store.Store, cfg config.SemanticConfig, opts Options) *Manager {
	cfg = config.NormalizeSemanticConfig(cfg)
	ignore := make(map[string]struct{})
	for _, name := range opts.IgnoreNames {
		if name = strings.TrimSpace(name); name != "" {
			ignore[name] = struct{}{}
		}
	}
	for _, name := range semanticSensitiveNames {
		ignore[name] = struct{}{}
	}
	roots := cleanRoots(opts.Roots)
	exclude := make([]string, 0, len(opts.ExcludePrefixes)+2)
	for _, p := range opts.ExcludePrefixes {
		if p = strings.TrimSpace(p); p != "" {
			exclude = append(exclude, filepath.Clean(p))
		}
	}
	for _, p := range []string{config.ConfigDir(), config.DataDir()} {
		if p != "" {
			exclude = append(exclude, filepath.Clean(p))
		}
	}
	rescan := opts.RescanInterval
	if rescan <= 0 {
		rescan = defaultRescanInterval
	}
	maxFile := opts.MaxFileBytes
	if maxFile <= 0 {
		maxFile = defaultMaxFileBytes
	}
	m := &Manager{
		store:   st,
		cfg:     cfg,
		roots:   roots,
		ignore:  ignore,
		exclude: exclude,
		rescan:  rescan,
		maxFile: maxFile,
		factory: opts.EmbedderFactory,
	}
	m.rebuildEmbedderLocked(cfg)
	return m
}

func cleanRoots(roots []string) []string {
	seen := make(map[string]struct{}, len(roots))
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		clean := filepath.Clean(root)
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func (m *Manager) buildEmbedder(cfg config.SemanticConfig) (Embedder, error) {
	if !cfg.Enabled {
		return nil, ErrDisabled
	}
	if m.factory != nil {
		return m.factory(cfg)
	}
	return NewEmbedder(cfg)
}

func (m *Manager) rebuildEmbedderLocked(cfg config.SemanticConfig) {
	emb, err := m.buildEmbedder(cfg)
	if err != nil {
		m.embedder = nil
		if !errors.Is(err, ErrDisabled) {
			m.lastError = err.Error()
			m.available = false
		}
		return
	}
	m.embedder = emb
}

// Start launches background indexing when semantic search is enabled. It never
// blocks startup and is a no-op when disabled or already running.
func (m *Manager) Start() {
	if m == nil {
		return
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	if m.closed {
		return
	}
	m.mu.RLock()
	enabled := m.cfg.Enabled
	emb := m.embedder
	m.mu.RUnlock()
	if !enabled || emb == nil || m.workerCancel != nil {
		return
	}
	m.startWorkerLocked()
}

// Stop stops background indexing and waits for the worker to exit.
func (m *Manager) Stop() {
	if m == nil {
		return
	}
	m.opMu.Lock()
	m.stopWorkerLocked()
	m.opMu.Unlock()
}

// Close stops background indexing permanently (idempotent).
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.opMu.Lock()
	m.closed = true
	m.stopWorkerLocked()
	m.opMu.Unlock()
}

func (m *Manager) startWorkerLocked() {
	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.workerCancel = cancel
	m.mu.Unlock()
	m.workerWG.Add(1)
	go m.runWorker(ctx)
}

func (m *Manager) stopWorkerLocked() {
	m.mu.Lock()
	cancel := m.workerCancel
	m.workerCancel = nil
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		m.workerWG.Wait()
	}
}

// Configure applies new normalized settings safely. Disabling cancels the
// worker; enabling (re)starts background indexing without blocking the caller.
func (m *Manager) Configure(cfg config.SemanticConfig) {
	if m == nil {
		return
	}
	cfg = config.NormalizeSemanticConfig(cfg)
	m.opMu.Lock()
	defer m.opMu.Unlock()
	if m.closed {
		return
	}
	m.stopWorkerLocked()
	m.mu.Lock()
	m.cfg = cfg
	m.embedder = nil
	m.lastError = ""
	m.available = false
	m.lastRun = time.Time{}
	m.budgetExhausted = false
	m.backoff = 0
	m.rebuildEmbedderLocked(cfg)
	enabled := m.cfg.Enabled && m.embedder != nil
	m.mu.Unlock()
	if enabled {
		m.startWorkerLocked()
	}
}

func (m *Manager) runWorker(ctx context.Context) {
	defer m.workerWG.Done()
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.runAndRecord(ctx)
		if ctx.Err() != nil {
			return
		}
		delay := m.rescan
		if err != nil {
			m.mu.Lock()
			m.backoff = nextBackoff(m.backoff)
			delay = m.backoff
			m.mu.Unlock()
		} else {
			m.mu.Lock()
			m.backoff = 0
			m.mu.Unlock()
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func nextBackoff(current time.Duration) time.Duration {
	if current <= 0 {
		return initialFailureBackoff
	}
	next := current * 2
	if next > maxFailureBackoff {
		next = maxFailureBackoff
	}
	return next
}

func (m *Manager) runAndRecord(ctx context.Context) error {
	m.runMu.Lock()
	defer m.runMu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	m.mu.Lock()
	m.running = true
	m.budgetExhausted = false
	m.mu.Unlock()
	err := m.runIndexPass(ctx)
	m.mu.Lock()
	m.running = false
	if ctx.Err() == nil {
		m.lastRun = time.Now()
		if err != nil {
			m.lastError = err.Error()
			m.available = false
		} else {
			m.lastError = ""
			m.available = true
		}
	}
	m.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// IndexNow runs one incremental indexing pass synchronously. It is useful for
// tests and explicit rebuild flows; background workers call the same pass.
func (m *Manager) IndexNow(ctx context.Context) error {
	if m == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.RLock()
	enabled := m.cfg.Enabled
	emb := m.embedder
	m.mu.RUnlock()
	if !enabled || emb == nil {
		return ErrDisabled
	}
	return m.runAndRecord(ctx)
}

type stopBudgetError struct{}

func (stopBudgetError) Error() string { return "semantic index budget exhausted" }

type passState struct {
	cfg        config.SemanticConfig
	embedder   Embedder
	workFiles  int
	chunksUsed int
	bytesUsed  int64
	throttle   time.Duration
	budgetStop bool
}

func (m *Manager) runIndexPass(ctx context.Context) error {
	if m.store == nil || ctx == nil {
		return nil
	}
	m.mu.RLock()
	cfg := m.cfg
	emb := m.embedder
	roots := append([]string(nil), m.roots...)
	ignore := make(map[string]struct{}, len(m.ignore))
	for k := range m.ignore {
		ignore[k] = struct{}{}
	}
	exclude := append([]string(nil), m.exclude...)
	maxFile := m.maxFile
	m.mu.RUnlock()
	if !cfg.Enabled || emb == nil {
		return nil
	}
	if len(roots) == 0 {
		return nil
	}
	ps := &passState{cfg: cfg, embedder: emb, throttle: cfg.EffectiveThrottle()}
	localHost := string(provider.LocalHostID)
	for _, root := range roots {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ps.budgetStop {
			break
		}
		if err := m.indexRoot(ctx, root, localHost, ps, ignore, exclude, maxFile); err != nil {
			if errors.Is(err, errBudget) {
				ps.budgetStop = true
				m.mu.Lock()
				m.budgetExhausted = true
				m.mu.Unlock()
				break
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
	}
	return nil
}

var errBudget = errors.New("budget exhausted")

func (m *Manager) indexRoot(ctx context.Context, root, hostID string, ps *passState, ignore map[string]struct{}, exclude []string, maxFile int64) error {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil
	}
	pending, err := m.store.ListSemanticFileStatesUnder(ctx, hostID, root)
	if err != nil {
		return err
	}
	excluded := func(path string) bool {
		for _, pref := range exclude {
			if pathEqualOrUnder(path, pref) {
				return true
			}
		}
		return false
	}
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if d != nil && d.IsDir() && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if path != root {
			if _, skip := ignore[name]; skip {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() && excluded(path) {
				return filepath.SkipDir
			}
		}
		if d.IsDir() {
			return nil
		}
		if excluded(path) || !d.Type().IsRegular() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if !index.IsExtractableExt(ext) && !isKnownTextName(name) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		state, hasState := pending[path]
		modTimeNs := info.ModTime().UnixNano()
		size := info.Size()

		if hasState && state.Model == ps.cfg.Model && state.ModTimeNs == modTimeNs && state.Size == size {
			delete(pending, path)
			return nil
		}

		// Skip obviously huge files but remove any stale semantic rows.
		if size <= 0 || size > maxFile {
			if hasState {
				_ = m.store.DeleteSemanticFile(ctx, hostID, path)
				delete(pending, path)
			}
			return nil
		}
		if ps.workFiles >= ps.cfg.MaxFilesPerRun {
			return errBudget
		}

		text, err := index.ExtractText(path, maxFile)
		if err != nil {
			return nil
		}
		text = strings.TrimSpace(text)
		if text == "" {
			if hasState {
				_ = m.store.DeleteSemanticFile(ctx, hostID, path)
			}
			delete(pending, path)
			ps.workFiles++
			return nil
		}
		contentHash := HashText(text)
		if hasState && state.Model == ps.cfg.Model && state.ContentHash == contentHash {
			_ = m.store.UpdateSemanticFileMetadata(ctx, hostID, path, modTimeNs, size, time.Now().Unix())
			delete(pending, path)
			return nil
		}
		if int64(len(text)) > ps.cfg.MaxBytesPerRun-ps.bytesUsed {
			return errBudget
		}
		chunks := ChunkText(text, ps.cfg.ChunkSize, ps.cfg.ChunkOverlap)
		if len(chunks) == 0 {
			if hasState {
				_ = m.store.DeleteSemanticFile(ctx, hostID, path)
			}
			delete(pending, path)
			ps.workFiles++
			return nil
		}
		if len(chunks) > ps.cfg.MaxChunksPerRun-ps.chunksUsed {
			return errBudget
		}
		ps.workFiles++
		if hasState {
			// Remove stale chunks before replacing so a failed embedding never
			// leaves outdated content searchable.
			_ = m.store.DeleteSemanticFile(ctx, hostID, path)
			delete(pending, path)
		}
		if ps.throttle > 0 && ps.workFiles > 1 {
			if err := waitContext(ctx, ps.throttle); err != nil {
				return err
			}
		}
		vectors, err := ps.embedder.Embed(ctx, chunks)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("embed %s: %w", path, err)
		}
		if len(vectors) != len(chunks) {
			return fmt.Errorf("embed %s: got %d vectors for %d chunks", path, len(vectors), len(chunks))
		}
		records := make([]store.SemanticChunkRecord, len(chunks))
		dim := 0
		for i, chunk := range chunks {
			if len(vectors[i]) == 0 {
				return fmt.Errorf("embed %s: empty vector for chunk %d", path, i)
			}
			if dim == 0 {
				dim = len(vectors[i])
			} else if len(vectors[i]) != dim {
				return fmt.Errorf("embed %s: inconsistent embedding dimensions", path)
			}
			records[i] = store.SemanticChunkRecord{
				ChunkIndex: i,
				Text:       chunk,
				TextHash:   HashText(chunk),
				Embedding:  vectors[i],
			}
		}
		state = store.SemanticFileState{
			HostID:      hostID,
			Path:        path,
			ModTimeNs:   modTimeNs,
			Size:        size,
			ContentHash: contentHash,
			Model:       ps.cfg.Model,
			Dim:         dim,
			IndexedAt:   time.Now().Unix(),
		}
		if err := m.store.ReplaceSemanticFile(ctx, state, records); err != nil {
			return err
		}
		delete(pending, path)
		ps.chunksUsed += len(chunks)
		ps.bytesUsed += int64(len(text))
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errBudget) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Fatal callback errors (embedding/database) propagate; unreadable
		// subtrees are already swallowed inside the callback. Cleanup stale
		// rows only after a clean full walk.
		return walkErr
	}
	if errors.Is(walkErr, errBudget) {
		return errBudget
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Cleanup semantic rows for files that no longer exist or are now ignored.
	for path := range pending {
		if err := m.store.DeleteSemanticFile(ctx, hostID, path); err != nil {
			return err
		}
	}
	return nil
}

func isKnownTextName(name string) bool {
	switch strings.ToLower(name) {
	case "makefile", "dockerfile", "readme", "license", "changelog":
		return true
	}
	return false
}

func pathEqualOrUnder(path, root string) bool {
	cleanPath := filepath.Clean(path)
	cleanRoot := filepath.Clean(root)
	if runtime.GOOS == "windows" {
		cleanPath = strings.ToLower(cleanPath)
		cleanRoot = strings.ToLower(cleanRoot)
	}
	if cleanPath == cleanRoot {
		return true
	}
	prefix := cleanRoot + string(os.PathSeparator)
	return strings.HasPrefix(cleanPath, prefix)
}

func waitContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Clear stops indexing and removes all semantic chunks/state.
func (m *Manager) Clear(ctx context.Context) error {
	if m == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	m.stopWorkerLocked()
	m.opMu.Unlock()
	if m.store == nil {
		return nil
	}
	if err := m.store.ClearSemanticIndex(ctx); err != nil {
		return err
	}
	m.mu.Lock()
	m.lastError = ""
	m.available = false
	m.lastRun = time.Time{}
	m.budgetExhausted = false
	m.backoff = 0
	m.mu.Unlock()
	return nil
}

// Rebuild clears the semantic index and restarts background indexing if enabled.
func (m *Manager) Rebuild(ctx context.Context) error {
	if err := m.Clear(ctx); err != nil {
		return err
	}
	m.Start()
	return nil
}

// Search embeds the query and ranks stored chunks with pure-Go cosine
// similarity. It never touches the network when disabled.
func (m *Manager) Search(ctx context.Context, query string, limit int) ([]Match, error) {
	if m == nil {
		return nil, ErrDisabled
	}
	query = strings.TrimSpace(query)
	if query == "" || limit <= 0 {
		return nil, nil
	}
	m.mu.RLock()
	enabled := m.cfg.Enabled
	emb := m.embedder
	model := m.cfg.Model
	m.mu.RUnlock()
	if !enabled || emb == nil {
		return nil, ErrDisabled
	}
	if ctx == nil {
		ctx = context.Background()
	}
	vectors, err := emb.Embed(ctx, []string{query})
	if err == nil && (len(vectors) != 1 || len(vectors[0]) == 0) {
		err = errors.New("query embedding returned no vector")
	}
	if err != nil {
		m.mu.Lock()
		if ctx.Err() == nil {
			m.lastError = err.Error()
			m.available = false
		}
		m.mu.Unlock()
		return nil, err
	}
	qvec := vectors[0]
	if m.store == nil {
		return nil, nil
	}
	records, err := m.store.ListSemanticVectors(ctx, string(provider.LocalHostID), model, len(qvec))
	if err != nil {
		if ctx.Err() == nil {
			m.mu.Lock()
			m.lastError = err.Error()
			m.available = false
			m.mu.Unlock()
		}
		return nil, err
	}
	var matches []Match
	best := make(map[string]Match)
	for _, rec := range records {
		score := CosineSimilarity(qvec, rec.Embedding)
		if math.IsNaN(score) || math.IsInf(score, 0) {
			continue
		}
		if prev, ok := best[rec.Path]; ok && prev.Score >= score {
			continue
		}
		best[rec.Path] = Match{
			HostID:  string(provider.LocalHostID),
			Path:    rec.Path,
			Snippet: makeSnippet(rec.Text),
			Score:   score,
		}
	}
	for _, match := range best {
		matches = append(matches, match)
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Score != matches[j].Score {
			return matches[i].Score > matches[j].Score
		}
		return matches[i].Path < matches[j].Path
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	m.mu.Lock()
	if ctx.Err() == nil {
		m.lastError = ""
		m.available = true
	}
	m.mu.Unlock()
	return matches, nil
}

// CosineSimilarity computes cosine similarity in pure Go.
func CosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		x := float64(a[i])
		y := float64(b[i])
		dot += x * y
		na += x * x
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func makeSnippet(text string) string {
	compact := strings.Join(strings.Fields(text), " ")
	if compact == "" {
		return ""
	}
	runes := []rune(compact)
	if len(runes) <= snippetMaxRunes {
		return compact
	}
	return string(runes[:snippetMaxRunes]) + "…"
}

// Status returns the current status snapshot including persisted chunk counts.
func (m *Manager) Status() Status {
	if m == nil {
		return Status{}
	}
	m.mu.RLock()
	st := Status{
		Enabled:         m.cfg.Enabled,
		Available:       m.cfg.Enabled && m.available,
		Running:         m.running,
		LastError:       m.lastError,
		LastRun:         m.lastRun,
		Model:           m.cfg.Model,
		Provider:        m.cfg.Provider,
		BudgetExhausted: m.budgetExhausted,
	}
	m.mu.RUnlock()
	if m.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		files, chunks, err := m.store.SemanticIndexCounts(ctx)
		cancel()
		if err == nil {
			st.IndexedFiles = files
			st.IndexedChunks = chunks
		}
	}
	return st
}
