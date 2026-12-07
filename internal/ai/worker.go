package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/icloud"
	"github.com/11ucas/sonar/internal/index"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// WorkerStatus reports live background AI queue and classification progress.
type WorkerStatus struct {
	Running   bool
	Queue     store.AIQueueStats
	LastNote  string
	LastRunAt time.Time
}

// Service coordinates rule pre-classification, content extraction, privacy-checked LLM classification,
// and smart folder organization.
type Service struct {
	store  *store.Store
	client *Client

	mu              sync.RWMutex
	cfg             config.AIConfig
	excludePrefixes []string
	onChanged       func()
	running         bool
	lastNote        string
	lastRunAt       time.Time
	wakeCh          chan struct{}
}

func NewService(st *store.Store, cfg config.AIConfig, onChanged func()) *Service {
	return &Service{
		store:     st,
		client:    NewClient(),
		cfg:       cfg,
		onChanged: onChanged,
		wakeCh:    make(chan struct{}, 1),
	}
}

func (s *Service) Config() config.AIConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Service) UpdateConfig(cfg config.AIConfig) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	s.Wake()
}

func (s *Service) SetOnChanged(fn func()) {
	s.mu.Lock()
	s.onChanged = fn
	s.mu.Unlock()
}

// SetExcludePrefixes configures absolute local directory prefixes skipped by AI scans and classifiers.
func (s *Service) SetExcludePrefixes(prefixes ...string) {
	cleaned := make([]string, 0, len(prefixes))
	for _, p := range prefixes {
		if p = strings.TrimSpace(p); p != "" {
			cleaned = append(cleaned, filepath.Clean(p))
		}
	}
	s.mu.Lock()
	s.excludePrefixes = cleaned
	s.mu.Unlock()
}

func (s *Service) isExcludedPath(target string) bool {
	if strings.TrimSpace(target) == "" {
		return false
	}
	s.mu.RLock()
	prefixes := s.excludePrefixes
	s.mu.RUnlock()
	if len(prefixes) == 0 {
		return false
	}
	clean := filepath.Clean(target)
	for _, pref := range prefixes {
		if icloud.IsUnderMobileDocs(pref, clean) {
			return true
		}
	}
	return false
}

func (s *Service) filterRoots(roots []string) []string {
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		if strings.TrimSpace(r) == "" || s.isExcludedPath(r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func (s *Service) Wake() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

func (s *Service) Status(ctx context.Context) WorkerStatus {
	s.mu.RLock()
	running := s.running
	note := s.lastNote
	lastRun := s.lastRunAt
	s.mu.RUnlock()
	return WorkerStatus{
		Running:   running,
		Queue:     s.store.AIQueueStats(ctx),
		LastNote:  note,
		LastRunAt: lastRun,
	}
}

// Run starts the low-priority background worker loop.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
			s.ProcessBatch(ctx, 8)
		case <-ticker.C:
			s.ProcessBatch(ctx, 4)
		}
	}
}

// ScanContentAndEnqueue extracts text from configured ContentRoots into FTS5 and enqueues AI jobs.
func (s *Service) ScanContentAndEnqueue(ctx context.Context, roots []string) index.ContentScanStats {
	cfg := s.Config()
	if len(roots) == 0 {
		roots = cfg.ContentRoots
	}
	roots = s.filterRoots(roots)
	if len(roots) == 0 {
		return index.ContentScanStats{}
	}
	stats := index.ScanContentRoots(ctx, s.store, roots, cfg.MaxContentBytes, cfg.Enabled)
	s.mu.Lock()
	s.lastRunAt = time.Now()
	s.lastNote = ""
	s.mu.Unlock()
	if stats.Enqueued > 0 {
		s.Wake()
	}
	if stats.Extracted > 0 {
		s.notify()
	}
	return stats
}

// ProcessBatch claims up to limit pending AI jobs and classifies them with rule pre-filtering + privacy fence.
func (s *Service) ProcessBatch(ctx context.Context, limit int) int {
	cfg := s.Config()
	if !cfg.Enabled {
		return 0
	}

	jobs, err := s.store.ClaimPendingAIJobs(ctx, limit)
	if err != nil || len(jobs) == 0 {
		return 0
	}

	processed := 0
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.lastRunAt = time.Now()
		s.mu.Unlock()
		if processed > 0 {
			s.notify()
		}
	}()

	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return 0
	}

	for _, jb := range jobs {
		if ctx.Err() != nil {
			_ = s.store.CompleteAIJob(context.Background(), jb.JobID, "pending", "")
			break
		}
		if jb.IsLocked {
			_ = s.store.CompleteAIJob(ctx, jb.JobID, "skipped", "locked by user")
			continue
		}

		status, note := s.classifyOne(ctx, cfg, cats, jb.FileID, jb.HostID, jb.Path, jb.Name, jb.Ext)
		_ = s.store.CompleteAIJob(ctx, jb.JobID, status, note)
		if note != "" {
			s.mu.Lock()
			s.lastNote = note
			s.mu.Unlock()
		}
		processed++
	}
	return processed
}

// ClassifyPath runs immediate rule + (optional) LLM classification for a single local file.
func (s *Service) ClassifyPath(ctx context.Context, hostID provider.HostID, fullPath string) (store.AIMeta, error) {
	if hostID == provider.LocalHostID && (s.isExcludedPath(fullPath) || icloud.IsCloudOnlyPath(fullPath)) {
		return store.AIMeta{}, nil
	}
	rec, ok, err := s.store.GetFileByPath(ctx, string(hostID), fullPath)
	if err != nil {
		return store.AIMeta{}, err
	}
	if !ok {
		info, statErr := os.Stat(fullPath)
		if statErr != nil {
			return store.AIMeta{}, statErr
		}
		id, err := s.store.EnsureFile(ctx, store.FileRecord{
			HostID:     string(hostID),
			Path:       fullPath,
			ParentPath: filepath.Dir(fullPath),
			Name:       filepath.Base(fullPath),
			Ext:        strings.ToLower(filepath.Ext(fullPath)),
			IsDir:      info.IsDir(),
			Size:       info.Size(),
			ModTimeNs:  info.ModTime().UnixNano(),
			IndexedAt:  time.Now().Unix(),
		})
		if err != nil {
			return store.AIMeta{}, err
		}
		rec = store.FileRecord{
			ID:     id,
			HostID: string(hostID),
			Path:   fullPath,
			Name:   filepath.Base(fullPath),
			Ext:    strings.ToLower(filepath.Ext(fullPath)),
		}
	}
	if rec.IsLocked {
		meta, _, err := s.store.GetFileAIMeta(ctx, string(hostID), fullPath)
		return meta, err
	}
	cats, err := s.store.ListCategories(ctx)
	if err != nil {
		return store.AIMeta{}, err
	}
	s.classifyOne(ctx, s.Config(), cats, rec.ID, rec.HostID, rec.Path, rec.Name, rec.Ext)
	s.notify()
	meta, _, err := s.store.GetFileAIMeta(ctx, string(hostID), fullPath)
	return meta, err
}

func (s *Service) classifyOne(ctx context.Context, cfg config.AIConfig, cats []store.Category, fileID int64, hostID, fullPath, name, ext string) (string, string) {
	// Never read or classify excluded or undownloaded iCloud files.
	if hostID == string(provider.LocalHostID) && s.isExcludedPath(fullPath) {
		return "skipped", "path excluded"
	}
	if hostID == string(provider.LocalHostID) && icloud.IsCloudOnlyPath(fullPath) {
		return "skipped", "iCloud file not downloaded"
	}

	// Stage 1: Deterministic rule pre-classifier (zero tokens)
	rule := ClassifyByRule(fullPath, name, ext)
	if rule.CategoryID != "" && !rule.NeedsLLM {
		_ = s.store.UpsertAIMeta(ctx, store.AIMeta{
			FileID:     fileID,
			CategoryID: rule.CategoryID,
			Summary:    rule.Summary,
			Source:     "rule",
			Confidence: rule.Confidence,
			Tags:       rule.Tags,
		}, false)
		return "done", ""
	}

	// Stage 2: Privacy fence before touching any LLM
	allowed, sourceLabel, denyReason := AllowLLMCall(cfg, fullPath)
	if !allowed {
		if rule.CategoryID != "" {
			_ = s.store.UpsertAIMeta(ctx, store.AIMeta{
				FileID:     fileID,
				CategoryID: rule.CategoryID,
				Summary:    rule.Summary,
				Source:     "rule",
				Confidence: rule.Confidence,
				Tags:       rule.Tags,
			}, false)
		}
		return "skipped", denyReason
	}

	// Stage 3: Extract short excerpt and call OpenAI-compatible LLM
	var excerpt string
	if index.IsExtractableExt(ext) {
		excerpt, _ = index.ExtractText(fullPath, 4096)
	}

	home, _ := os.UserHomeDir()
	relPath := fullPath
	if home != "" && strings.HasPrefix(relPath, home) {
		relPath = "~" + relPath[len(home):]
	}

	res, err := s.client.Classify(ctx, cfg, ClassifyRequest{
		Filename:   name,
		RelPath:    relPath,
		Ext:        ext,
		Excerpt:    excerpt,
		Categories: cats,
	})
	if err != nil {
		// Graceful fallback to rule baseline if local Ollama isn't running or network failed.
		if rule.CategoryID != "" {
			_ = s.store.UpsertAIMeta(ctx, store.AIMeta{
				FileID:     fileID,
				CategoryID: rule.CategoryID,
				Summary:    rule.Summary,
				Source:     "rule",
				Confidence: rule.Confidence,
				Tags:       rule.Tags,
			}, false)
		}
		return "failed", err.Error()
	}

	_ = s.store.UpsertAIMeta(ctx, store.AIMeta{
		FileID:     fileID,
		CategoryID: res.CategoryID,
		Summary:    res.Summary,
		Source:     sourceLabel,
		Confidence: res.Confidence,
		Tags:       res.Tags,
	}, false)

	return "done", ""
}

func (s *Service) notify() {
	s.mu.RLock()
	fn := s.onChanged
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}
