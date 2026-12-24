package transfer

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

type pendingAction uint8

const (
	actionNone pendingAction = iota
	actionPause
	actionCancel
)

type managedTask struct {
	rec       store.TransferRecord
	srcPaths  []string
	cp        TaskCheckpoint
	items     []store.TransferItemRecord
	runCancel context.CancelFunc
	action    pendingAction
	onDone    []func(TaskView)

	// per-task bandwidth limiter override (nil = inherit global)
	limiter *bandwidthLimiter

	// live speed tracking (in-memory only)
	speedBytesPerSec int64
	lastSampleTime   time.Time
	lastSampleBytes  int64
}

// Manager orchestrates unified, resumable, persistent file transfers across all providers.
type Manager struct {
	reg   *provider.Registry
	store *store.Store
	opts  Options

	mu             sync.Mutex
	tasks          map[string]*managedTask
	order          []string // newest first
	activeCount    int
	listeners      map[uint64]func()
	nextListenerID uint64
	lastNotify     time.Time
	notifyPending  bool
	notifyTimer    *time.Timer

	// transfer hardening live configuration
	bandwidthLimit int64
	globalLimiter  *bandwidthLimiter
	verifyChecksum bool

	opRecorder OperationRecorder

	wakeCh chan struct{}
	stopCh chan struct{}
	wg     sync.WaitGroup
	closed bool
}

// NewManager creates a transfer Manager, restores persisted records from SQLite
// (marking any interrupted tasks as paused), and starts the background scheduler.
func NewManager(reg *provider.Registry, st *store.Store, opts Options) *Manager {
	if opts.MaxConcurrentTasks <= 0 {
		opts.MaxConcurrentTasks = DefaultMaxConcurrentTasks
	}
	if opts.MaxSubFileWorkers <= 0 {
		opts.MaxSubFileWorkers = DefaultMaxSubFileWorkers
	}
	if opts.MaxS3PartWorkers <= 0 {
		opts.MaxS3PartWorkers = DefaultMaxS3PartWorkers
	}
	if opts.ArchiveThreshold <= 0 {
		opts.ArchiveThreshold = DefaultArchiveThreshold
	}
	if opts.MaxTerminalHistory <= 0 {
		opts.MaxTerminalHistory = DefaultMaxTerminalHistory
	}
	if opts.OrphanTTL <= 0 {
		opts.OrphanTTL = DefaultOrphanTTL
	}
	if opts.RetryBaseDelay <= 0 {
		opts.RetryBaseDelay = time.Second
	}
	if opts.BandwidthLimitBytesPerSec < 0 {
		opts.BandwidthLimitBytesPerSec = 0
	}
	if opts.CacheDir == "" {
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			opts.CacheDir = filepath.Join(base, "sonar", "transfers")
		} else {
			opts.CacheDir = filepath.Join(os.TempDir(), "sonar-transfers")
		}
	}

	m := &Manager{
		reg:            reg,
		store:          st,
		opts:           opts,
		tasks:          make(map[string]*managedTask),
		listeners:      make(map[uint64]func()),
		bandwidthLimit: opts.BandwidthLimitBytesPerSec,
		globalLimiter:  newBandwidthLimiter(opts.BandwidthLimitBytesPerSec),
		verifyChecksum: opts.VerifyChecksum,
		wakeCh:         make(chan struct{}, 1),
		stopCh:         make(chan struct{}),
	}

	m.restoreFromStore()

	m.wg.Add(1)
	go m.schedulerLoop()

	go m.cleanupOrphans()

	return m
}

// Close stops all active transfer goroutines cleanly (marking them paused for next launch).
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	if m.notifyTimer != nil {
		m.notifyTimer.Stop()
	}
	for _, mt := range m.tasks {
		if mt.runCancel != nil {
			mt.action = actionPause
			mt.runCancel()
		}
	}
	close(m.stopCh)
	m.mu.Unlock()

	m.wg.Wait()
}

// Subscribe registers a callback invoked when transfer tasks change state or progress.
func (m *Manager) Subscribe(fn func()) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	m.nextListenerID++
	id := m.nextListenerID
	m.listeners[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.listeners, id)
		m.mu.Unlock()
	}
}

func (m *Manager) notify(immediate bool) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if !immediate && time.Since(m.lastNotify) < 120*time.Millisecond {
		if !m.notifyPending {
			m.notifyPending = true
			delay := 120*time.Millisecond - time.Since(m.lastNotify)
			m.notifyTimer = time.AfterFunc(delay, func() {
				m.notify(true)
			})
		}
		m.mu.Unlock()
		return
	}
	m.lastNotify = time.Now()
	m.notifyPending = false
	cbs := make([]func(), 0, len(m.listeners))
	for _, fn := range m.listeners {
		cbs = append(cbs, fn)
	}
	m.mu.Unlock()
	for _, cb := range cbs {
		cb()
	}
}

func (m *Manager) restoreFromStore() {
	if m.store == nil {
		return
	}
	ctx := context.Background()
	_ = m.store.PauseInterruptedTransfers(ctx)
	_ = m.store.PruneTerminalTransfers(ctx, m.opts.MaxTerminalHistory)

	recs, err := m.store.ListTransfers(ctx, "", m.opts.MaxTerminalHistory+100)
	if err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range recs {
		mt := &managedTask{rec: r}
		_ = json.Unmarshal([]byte(r.SourcePathsJSON), &mt.srcPaths)
		_ = json.Unmarshal([]byte(r.CheckpointJSON), &mt.cp)
		if mt.cp.BandwidthLimitBytesPerSec > 0 {
			mt.limiter = newBandwidthLimiter(mt.cp.BandwidthLimitBytesPerSec)
		}
		if items, err := m.store.ListTransferItems(ctx, r.ID); err == nil {
			mt.items = items
		}
		m.tasks[r.ID] = mt
		m.order = append(m.order, r.ID)
	}
}

func (m *Manager) cleanupOrphans() {
	cutoff := time.Now().Add(-m.opts.OrphanTTL)
	// 1. Clean old files in local transfer cache dir.
	if entries, err := os.ReadDir(m.opts.CacheDir); err == nil {
		for _, ent := range entries {
			info, err := ent.Info()
			if err != nil {
				continue
			}
			if info.ModTime().Before(cutoff) {
				_ = os.RemoveAll(filepath.Join(m.opts.CacheDir, ent.Name()))
			}
		}
	}
	// 2. Abort stale S3 multipart uploads and remove stale local .part checkpoints recorded in SQLite.
	if m.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stale, err := m.store.ListStaleTransferItems(ctx, cutoff.UnixMilli())
	if err != nil {
		return
	}
	for _, row := range stale {
		var cp ItemCheckpoint
		if err := json.Unmarshal([]byte(row.Item.CheckpointJSON), &cp); err != nil {
			continue
		}
		changed := false
		if cp.LocalPartPath != "" {
			_ = os.Remove(cp.LocalPartPath)
			cp.LocalPartPath = ""
			changed = true
		}
		if cp.S3UploadID != "" {
			if prov, ok := m.reg.Get(provider.HostID(row.Task.DestHostID)); ok {
				if mp, ok := prov.(provider.MultipartUploadProvider); ok {
					_ = mp.AbortMultipartUpload(ctx, row.Item.DestPath, cp.S3UploadID)
				}
			}
			cp.S3UploadID = ""
			cp.S3Parts = nil
			changed = true
		}
		if changed {
			b, _ := json.Marshal(cp)
			row.Item.CheckpointJSON = string(b)
			_ = m.store.UpdateTransferItem(ctx, row.Item)
		}
	}
}

// ScanConflicts inspects top-level destination collisions before enqueueing a transfer.
func (m *Manager) ScanConflicts(ctx context.Context, srcHost, dstHost provider.HostID, srcPaths []string, dstDir string) ([]ConflictItem, error) {
	sp, ok := m.reg.Get(srcHost)
	if !ok {
		return nil, fmt.Errorf("source host not found: %s", srcHost)
	}
	dp, ok := m.reg.Get(dstHost)
	if !ok {
		return nil, fmt.Errorf("destination host not found: %s", dstHost)
	}
	var conflicts []ConflictItem
	for _, rawSrc := range srcPaths {
		srcEnt, err := sp.Stat(ctx, rawSrc)
		if err != nil {
			continue
		}
		name := srcEnt.Name
		if name == "" {
			name = baseNameForProvider(sp, rawSrc)
		}
		if name == "" || IsJunkName(name) {
			continue
		}
		dstPath, err := joinChildForProvider(dp, dstDir, name, srcEnt.IsDir)
		if err != nil {
			continue
		}
		dstEnt, err := dp.Stat(ctx, dstPath)
		if err == nil {
			// Directory-to-directory merges by default (only inner files trigger conflict policy),
			// unless a file collides with an existing file or mismatched kind.
			if srcEnt.IsDir && dstEnt.IsDir {
				continue
			}
			conflicts = append(conflicts, ConflictItem{
				SourcePath: rawSrc,
				DestPath:   dstPath,
				Name:       name,
				SrcIsDir:   srcEnt.IsDir,
				DstIsDir:   dstEnt.IsDir,
			})
		} else if !srcEnt.IsDir {
			// Also check if a directory with the same name exists (especially on S3 where d-/f- differ).
			if dirPath, err := joinChildForProvider(dp, dstDir, name, true); err == nil && dirPath != dstPath {
				if dirEnt, err := dp.Stat(ctx, dirPath); err == nil && dirEnt.IsDir {
					conflicts = append(conflicts, ConflictItem{
						SourcePath: rawSrc,
						DestPath:   dirPath,
						Name:       name,
						SrcIsDir:   false,
						DstIsDir:   true,
					})
				}
			}
		}
	}
	return conflicts, nil
}

// Enqueue validates and enqueues a new transfer task, returning its TaskView immediately.
func (m *Manager) Enqueue(req EnqueueRequest) (TaskView, error) {
	if len(req.SourcePaths) == 0 {
		return TaskView{}, errors.New("no source paths provided")
	}
	if req.DestDir == "" {
		return TaskView{}, errors.New("destination directory is required")
	}
	sp, ok := m.reg.Get(req.SourceHostID)
	if !ok {
		return TaskView{}, fmt.Errorf("source host not found: %s", req.SourceHostID)
	}
	dp, ok := m.reg.Get(req.DestHostID)
	if !ok {
		return TaskView{}, fmt.Errorf("destination host not found: %s", req.DestHostID)
	}
	if !dp.Capabilities().Writable {
		return TaskView{}, fmt.Errorf("destination host %q is read-only", dp.DisplayName())
	}

	dir := DirectionRemoteCopy
	if req.SourceHostID == provider.LocalHostID && req.DestHostID != provider.LocalHostID {
		dir = DirectionUpload
	} else if req.SourceHostID != provider.LocalHostID && req.DestHostID == provider.LocalHostID {
		dir = DirectionDownload
	}

	policy := req.ConflictPolicy
	if policy == "" {
		policy = ConflictOverwrite
	}

	cleanPaths := make([]string, 0, len(req.SourcePaths))
	seen := make(map[string]bool, len(req.SourcePaths))
	for _, p := range req.SourcePaths {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		cleanPaths = append(cleanPaths, p)
	}
	if len(cleanPaths) == 0 {
		return TaskView{}, errors.New("no valid source paths")
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		first := baseNameForProvider(sp, cleanPaths[0])
		if len(cleanPaths) == 1 {
			displayName = first
		} else {
			displayName = fmt.Sprintf("%s (+%d)", first, len(cleanPaths)-1)
		}
	}

	now := time.Now().UnixMilli()
	id := newTaskID()
	pathsJSON, _ := json.Marshal(cleanPaths)
	cp := TaskCheckpoint{
		PerSourcePolicy:           req.PerSourcePolicy,
		RootNameOverrides:         req.RootNameOverrides,
		BandwidthLimitBytesPerSec: req.BandwidthLimitBytesPerSec,
	}
	if cp.BandwidthLimitBytesPerSec < 0 {
		cp.BandwidthLimitBytesPerSec = 0
	}
	if req.VerifyChecksum != nil {
		v := *req.VerifyChecksum
		cp.VerifyChecksum = &v
	}
	cpJSON, _ := json.Marshal(cp)

	rec := store.TransferRecord{
		ID:              id,
		Direction:       string(dir),
		SourceHostID:    string(req.SourceHostID),
		DestHostID:      string(req.DestHostID),
		SourceHostName:  sp.DisplayName(),
		DestHostName:    dp.DisplayName(),
		DisplayName:     displayName,
		SourcePathsJSON: string(pathsJSON),
		DestDir:         req.DestDir,
		Status:          string(StatusQueued),
		Phase:           string(PhaseScanning),
		ConflictPolicy:  string(policy),
		CheckpointJSON:  string(cpJSON),
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	if m.store != nil {
		if err := m.store.UpsertTransfer(context.Background(), rec); err != nil {
			return TaskView{}, err
		}
	}

	mt := &managedTask{
		rec:      rec,
		srcPaths: cleanPaths,
		cp:       cp,
	}
	if cp.BandwidthLimitBytesPerSec > 0 {
		mt.limiter = newBandwidthLimiter(cp.BandwidthLimitBytesPerSec)
	}
	if req.OnComplete != nil {
		mt.onDone = append(mt.onDone, req.OnComplete)
	}

	m.mu.Lock()
	m.tasks[id] = mt
	m.order = append([]string{id}, m.order...)
	view := m.taskViewLocked(mt)
	m.mu.Unlock()

	m.wakeScheduler()
	m.notify(true)
	return view, nil
}

// Pause pauses a queued or active transfer, preserving all checkpoints.
func (m *Manager) Pause(taskID string) error {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	st := Status(mt.rec.Status)
	if st == StatusPaused || st.IsTerminal() {
		m.mu.Unlock()
		return nil
	}
	if st == StatusQueued {
		mt.rec.Status = string(StatusPaused)
		mt.rec.UpdatedAt = time.Now().UnixMilli()
		mt.speedBytesPerSec = 0
		recCopy := mt.rec
		m.mu.Unlock()
		m.persistTask(recCopy)
		m.notify(true)
		return nil
	}
	mt.action = actionPause
	if mt.runCancel != nil {
		mt.runCancel()
	}
	m.mu.Unlock()
	return nil
}

// Resume resumes a paused, failed, or canceled task from its durable checkpoint.
func (m *Manager) Resume(taskID string) error {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	st := Status(mt.rec.Status)
	if st.IsActive() || st == StatusCompleted {
		m.mu.Unlock()
		return nil
	}
	mt.action = actionNone
	mt.rec.Status = string(StatusQueued)
	mt.rec.ErrorMsg = ""
	mt.rec.CompletedAt = 0
	mt.rec.UpdatedAt = time.Now().UnixMilli()
	mt.cp.ChecksumVerified = false
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	for i := range mt.items {
		if mt.items[i].Status == string(ItemFailed) || mt.items[i].Status == string(ItemRunning) {
			mt.items[i].Status = string(ItemPending)
			mt.items[i].ErrorMsg = ""
		}
	}
	recCopy := mt.rec
	itemsCopy := append([]store.TransferItemRecord(nil), mt.items...)
	m.mu.Unlock()

	m.persistTask(recCopy)
	if m.store != nil && len(itemsCopy) > 0 {
		for _, it := range itemsCopy {
			if it.Status == string(ItemPending) {
				_ = m.store.UpdateTransferItem(context.Background(), it)
			}
		}
	}
	m.wakeScheduler()
	m.notify(true)
	return nil
}

// Retry is an alias for Resume on failed or canceled tasks.
func (m *Manager) Retry(taskID string) error {
	return m.Resume(taskID)
}

// Cancel aborts a transfer and removes temporary .part/archive/multipart artifacts.
func (m *Manager) Cancel(taskID string) error {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	st := Status(mt.rec.Status)
	if st == StatusCompleted || st == StatusCanceled {
		m.mu.Unlock()
		return nil
	}
	if mt.runCancel != nil {
		mt.action = actionCancel
		mt.runCancel()
		m.mu.Unlock()
		return nil
	}
	// Task is queued/paused/failed and not currently executing.
	mt.rec.Status = string(StatusCanceled)
	mt.rec.ErrorMsg = ""
	mt.rec.UpdatedAt = time.Now().UnixMilli()
	mt.rec.CompletedAt = mt.rec.UpdatedAt
	mt.speedBytesPerSec = 0
	recCopy := mt.rec
	cpCopy := mt.cp
	itemsCopy := append([]store.TransferItemRecord(nil), mt.items...)
	onDone := mt.onDone
	mt.onDone = nil
	view := m.taskViewLocked(mt)
	m.mu.Unlock()

	m.cleanupTaskArtifacts(recCopy, cpCopy, itemsCopy)
	m.persistTask(recCopy)
	m.recordTransferOperation(recCopy, itemsCopy)
	m.pruneHistory()
	m.notify(true)
	for _, fn := range onDone {
		fn(view)
	}
	return nil
}

// DeleteRecord removes a transfer record from memory and SQLite.
// Active or paused tasks are canceled and their temporary artifacts cleaned up first.
// Completed destination files are NEVER deleted.
func (m *Manager) DeleteRecord(taskID string) error {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	isRunning := mt.runCancel != nil
	if isRunning {
		mt.action = actionCancel
		mt.runCancel()
	}
	recCopy := mt.rec
	cpCopy := mt.cp
	itemsCopy := append([]store.TransferItemRecord(nil), mt.items...)
	delete(m.tasks, taskID)
	filtered := m.order[:0]
	for _, id := range m.order {
		if id != taskID {
			filtered = append(filtered, id)
		}
	}
	m.order = filtered
	m.mu.Unlock()

	if !Status(recCopy.Status).IsTerminal() || Status(recCopy.Status) == StatusFailed {
		go m.cleanupTaskArtifacts(recCopy, cpCopy, itemsCopy)
	}
	if m.store != nil {
		_ = m.store.DeleteTransfer(context.Background(), taskID)
	}
	m.notify(true)
	return nil
}

// ClearCompleted removes all completed and canceled records (optionally filtered to hostID).
func (m *Manager) ClearCompleted(hostID provider.HostID) error {
	m.mu.Lock()
	filtered := m.order[:0]
	for _, id := range m.order {
		mt := m.tasks[id]
		if mt == nil {
			continue
		}
		st := Status(mt.rec.Status)
		matchesHost := hostID == "" || mt.rec.SourceHostID == string(hostID) || mt.rec.DestHostID == string(hostID)
		if matchesHost && (st == StatusCompleted || st == StatusCanceled) {
			delete(m.tasks, id)
			continue
		}
		filtered = append(filtered, id)
	}
	m.order = filtered
	m.mu.Unlock()

	if m.store != nil {
		_ = m.store.ClearCompletedTransfers(context.Background(), string(hostID))
	}
	m.notify(true)
	return nil
}

// ClearHistory removes all terminal records (completed, failed, canceled)
// from memory and SQLite. Active/paused tasks are preserved.
func (m *Manager) ClearHistory(hostID provider.HostID) error {
	m.mu.Lock()
	filtered := m.order[:0]
	for _, id := range m.order {
		mt := m.tasks[id]
		if mt == nil {
			continue
		}
		st := Status(mt.rec.Status)
		matchesHost := hostID == "" || mt.rec.SourceHostID == string(hostID) || mt.rec.DestHostID == string(hostID)
		if matchesHost && st.IsTerminal() {
			delete(m.tasks, id)
			continue
		}
		filtered = append(filtered, id)
	}
	m.order = filtered
	m.mu.Unlock()

	if m.store != nil {
		_ = m.store.ClearTerminalTransfers(context.Background(), string(hostID))
	}
	m.notify(true)
	return nil
}

// History returns recent transfer queue history newest-first. Unlike List,
// it exposes the persisted history fields (duration, checksum result, times).
func (m *Manager) History(hostID provider.HostID, limit int) []HistoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 100
	}
	out := make([]HistoryEntry, 0, min(limit, len(m.order)))
	for _, id := range m.order {
		if len(out) >= limit {
			break
		}
		mt := m.tasks[id]
		if mt == nil {
			continue
		}
		if hostID != "" && mt.rec.SourceHostID != string(hostID) && mt.rec.DestHostID != string(hostID) {
			continue
		}
		out = append(out, m.historyEntryLocked(mt))
	}
	return out
}

func (m *Manager) historyEntryLocked(mt *managedTask) HistoryEntry {
	r := mt.rec
	v := m.taskViewLocked(mt)
	return HistoryEntry{
		ID:               r.ID,
		Direction:        Direction(r.Direction),
		SourceHostID:     provider.HostID(r.SourceHostID),
		DestHostID:       provider.HostID(r.DestHostID),
		SourceHostName:   r.SourceHostName,
		DestHostName:     r.DestHostName,
		DisplayName:      r.DisplayName,
		SourcePaths:      append([]string(nil), mt.srcPaths...),
		DestDir:          r.DestDir,
		Status:           Status(r.Status),
		ArchiveMode:      r.ArchiveMode,
		TotalFiles:       r.TotalFiles,
		CompletedFiles:   r.CompletedFiles,
		TotalBytes:       r.TotalBytes,
		TransferredBytes: r.TransferredBytes,
		ErrorMsg:         r.ErrorMsg,
		ChecksumVerified: mt.cp.ChecksumVerified,
		CreatedAt:        v.CreatedAt,
		UpdatedAt:        v.UpdatedAt,
		CompletedAt:      v.CompletedAt,
		Duration:         v.Duration,
	}
}

// SetBandwidthLimitBytesPerSec updates the live global transfer throughput cap.
// Zero disables throttling. Existing paused/active checkpoints are unaffected.
func (m *Manager) SetBandwidthLimitBytesPerSec(bytesPerSec int64) {
	if bytesPerSec < 0 {
		bytesPerSec = 0
	}
	m.mu.Lock()
	if m.bandwidthLimit == bytesPerSec {
		m.mu.Unlock()
		return
	}
	m.bandwidthLimit = bytesPerSec
	m.globalLimiter = newBandwidthLimiter(bytesPerSec)
	m.mu.Unlock()
	m.notify(true)
}

// BandwidthLimitBytesPerSec returns the live global transfer throughput cap.
func (m *Manager) BandwidthLimitBytesPerSec() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bandwidthLimit
}

// SetVerifyChecksum toggles the default post-transfer SHA-256 verification.
func (m *Manager) SetVerifyChecksum(enabled bool) {
	m.mu.Lock()
	changed := m.verifyChecksum != enabled
	m.verifyChecksum = enabled
	m.mu.Unlock()
	if changed {
		m.notify(true)
	}
}

// VerifyChecksum reports the default post-transfer SHA-256 verification setting.
func (m *Manager) VerifyChecksum() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.verifyChecksum
}

// SetTaskBandwidthLimitBytesPerSec overrides the bandwidth limit for one task.
// Zero removes the override and inherits the global limit.
func (m *Manager) SetTaskBandwidthLimitBytesPerSec(taskID string, bytesPerSec int64) error {
	if bytesPerSec < 0 {
		bytesPerSec = 0
	}
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	mt.cp.BandwidthLimitBytesPerSec = bytesPerSec
	if bytesPerSec > 0 {
		mt.limiter = newBandwidthLimiter(bytesPerSec)
	} else {
		mt.limiter = nil
	}
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	recCopy := mt.rec
	m.mu.Unlock()
	m.persistTask(recCopy)
	return nil
}

// SetTaskVerifyChecksum overrides checksum verification for one task.
// Nil removes the override and inherits the global setting.
func (m *Manager) SetTaskVerifyChecksum(taskID string, enabled *bool) error {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	if enabled == nil {
		mt.cp.VerifyChecksum = nil
	} else {
		v := *enabled
		mt.cp.VerifyChecksum = &v
	}
	mt.cp.ChecksumVerified = false
	cpBytes, _ := json.Marshal(mt.cp)
	mt.rec.CheckpointJSON = string(cpBytes)
	recCopy := mt.rec
	m.mu.Unlock()
	m.persistTask(recCopy)
	return nil
}

// List returns transfer views newest-first. If hostID != "", only tasks involving that host are returned.
func (m *Manager) List(hostID provider.HostID) []TaskView {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]TaskView, 0, len(m.order))
	for _, id := range m.order {
		mt := m.tasks[id]
		if mt == nil {
			continue
		}
		if hostID != "" && mt.rec.SourceHostID != string(hostID) && mt.rec.DestHostID != string(hostID) {
			continue
		}
		out = append(out, m.taskViewLocked(mt))
	}
	return out
}

// Get returns a single TaskView by ID.
func (m *Manager) Get(taskID string) (TaskView, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mt, ok := m.tasks[taskID]
	if !ok {
		return TaskView{}, false
	}
	return m.taskViewLocked(mt), true
}

// Items returns the file-level breakdown for a task.
func (m *Manager) Items(taskID string) []ItemView {
	m.mu.Lock()
	mt, ok := m.tasks[taskID]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	items := append([]store.TransferItemRecord(nil), mt.items...)
	m.mu.Unlock()

	out := make([]ItemView, 0, len(items))
	for _, it := range items {
		out = append(out, ItemView{
			RelPath:          it.RelPath,
			SourcePath:       it.SourcePath,
			DestPath:         it.DestPath,
			IsDir:            it.IsDir,
			Size:             it.Size,
			TransferredBytes: it.TransferredBytes,
			Status:           ItemStatus(it.Status),
			ErrorMsg:         it.ErrorMsg,
		})
	}
	return out
}

// Summary aggregates live transfer activity (optionally scoped to hostID).
func (m *Manager) Summary(hostID provider.HostID) Summary {
	m.mu.Lock()
	defer m.mu.Unlock()
	var s Summary
	for _, id := range m.order {
		mt := m.tasks[id]
		if mt == nil {
			continue
		}
		if hostID != "" && mt.rec.SourceHostID != string(hostID) && mt.rec.DestHostID != string(hostID) {
			continue
		}
		switch Status(mt.rec.Status) {
		case StatusQueued, StatusScanning, StatusPacking, StatusRunning, StatusExtracting:
			s.ActiveCount++
			s.TotalBytes += mt.rec.TotalBytes
			s.TransferredBytes += mt.rec.TransferredBytes
			s.SpeedBytesPerSec += mt.speedBytesPerSec
		case StatusPaused:
			s.PausedCount++
		case StatusFailed:
			s.FailedCount++
		}
	}
	return s
}

// LastLocalDownloadDir returns the remembered local download directory, or "".
func (m *Manager) LastLocalDownloadDir() string {
	if m.store == nil {
		return ""
	}
	v, ok, _ := m.store.GetMetaValue(context.Background(), "transfer.last_local_download_dir")
	if !ok {
		return ""
	}
	return v
}

// SetLastLocalDownloadDir remembers the last chosen local download directory.
func (m *Manager) SetLastLocalDownloadDir(dir string) {
	if m.store == nil || dir == "" {
		return
	}
	_ = m.store.SetMetaValue(context.Background(), "transfer.last_local_download_dir", dir)
}

// LastRemoteUploadDir returns the remembered upload directory for a remote host, or "".
func (m *Manager) LastRemoteUploadDir(hostID provider.HostID) string {
	if m.store == nil || hostID == "" {
		return ""
	}
	v, ok, _ := m.store.GetMetaValue(context.Background(), "transfer.last_upload_dir."+string(hostID))
	if !ok {
		return ""
	}
	return v
}

// SetLastRemoteUploadDir remembers the last upload directory for a remote host.
func (m *Manager) SetLastRemoteUploadDir(hostID provider.HostID, dir string) {
	if m.store == nil || hostID == "" || dir == "" {
		return
	}
	_ = m.store.SetMetaValue(context.Background(), "transfer.last_upload_dir."+string(hostID), dir)
}

func (m *Manager) taskViewLocked(mt *managedTask) TaskView {
	r := mt.rec
	v := TaskView{
		ID:               r.ID,
		Direction:        Direction(r.Direction),
		SourceHostID:     provider.HostID(r.SourceHostID),
		DestHostID:       provider.HostID(r.DestHostID),
		SourceHostName:   r.SourceHostName,
		DestHostName:     r.DestHostName,
		DisplayName:      r.DisplayName,
		SourcePaths:      append([]string(nil), mt.srcPaths...),
		DestDir:          r.DestDir,
		Status:           Status(r.Status),
		Phase:            Phase(r.Phase),
		ArchiveMode:      r.ArchiveMode,
		TotalFiles:       r.TotalFiles,
		CompletedFiles:   r.CompletedFiles,
		SkippedSymlinks:  r.SkippedSymlinks,
		TotalBytes:       r.TotalBytes,
		TransferredBytes: r.TransferredBytes,
		SpeedBytesPerSec: mt.speedBytesPerSec,
		ConflictPolicy:   ConflictPolicy(r.ConflictPolicy),
		ErrorMsg:         r.ErrorMsg,
		ChecksumVerified: mt.cp.ChecksumVerified,
		CreatedAt:        time.UnixMilli(r.CreatedAt),
		UpdatedAt:        time.UnixMilli(r.UpdatedAt),
	}
	if r.CompletedAt > 0 {
		v.CompletedAt = time.UnixMilli(r.CompletedAt)
	}
	endMs := r.CompletedAt
	if endMs == 0 {
		endMs = r.UpdatedAt
	}
	if r.CreatedAt > 0 && endMs > r.CreatedAt {
		v.Duration = time.Duration(endMs-r.CreatedAt) * time.Millisecond
	}
	return v
}

func (m *Manager) wakeScheduler() {
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

func (m *Manager) schedulerLoop() {
	defer m.wg.Done()
	for {
		m.dispatchQueued()
		select {
		case <-m.stopCh:
			return
		case <-m.wakeCh:
		}
	}
}

func (m *Manager) dispatchQueued() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	var toStart []*managedTask
	// Pick oldest queued tasks first (m.order is newest first, so scan backwards).
	for i := len(m.order) - 1; i >= 0 && m.activeCount+len(toStart) < m.opts.MaxConcurrentTasks; i-- {
		mt := m.tasks[m.order[i]]
		if mt == nil || Status(mt.rec.Status) != StatusQueued || mt.runCancel != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		mt.runCancel = cancel
		mt.action = actionNone
		mt.rec.Status = string(StatusScanning)
		mt.rec.Phase = string(PhaseScanning)
		mt.rec.UpdatedAt = time.Now().UnixMilli()
		mt.lastSampleTime = time.Now()
		mt.lastSampleBytes = mt.rec.TransferredBytes
		mt.speedBytesPerSec = 0
		toStart = append(toStart, mt)

		m.wg.Add(1)
		go func(task *managedTask, runCtx context.Context) {
			defer m.wg.Done()
			m.runTask(runCtx, task)
		}(mt, ctx)
	}
	m.activeCount += len(toStart)
	m.mu.Unlock()

	if len(toStart) > 0 {
		for _, mt := range toStart {
			m.mu.Lock()
			rec := mt.rec
			m.mu.Unlock()
			m.persistTask(rec)
		}
		m.notify(true)
	}
}

func (m *Manager) persistTask(rec store.TransferRecord) {
	if m.store == nil {
		return
	}
	_ = m.store.UpsertTransfer(context.Background(), rec)
}

func (m *Manager) pruneHistory() {
	if m.store == nil {
		return
	}
	_ = m.store.PruneTerminalTransfers(context.Background(), m.opts.MaxTerminalHistory)
}

func (m *Manager) cleanupTaskArtifacts(rec store.TransferRecord, cp TaskCheckpoint, items []store.TransferItemRecord) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Remove task-level archive temps.
	if cp.ArchiveLocalPath != "" {
		_ = os.Remove(cp.ArchiveLocalPath)
		_ = os.Remove(cp.ArchiveLocalPath + ".tmp")
		_ = os.Remove(cp.ArchiveLocalPath + ".sonar.part")
	}
	if cp.ArchiveRemotePath != "" {
		remoteHost := provider.HostID(rec.DestHostID)
		if Direction(rec.Direction) == DirectionDownload {
			remoteHost = provider.HostID(rec.SourceHostID)
		}
		if prov, ok := m.reg.Get(remoteHost); ok {
			if ap, ok := prov.(provider.ArchiveTransferProvider); ok {
				_ = ap.RemoveArchive(ctx, cp.ArchiveRemotePath)
			} else {
				_ = prov.DeletePermanent(ctx, cp.ArchiveRemotePath)
			}
			if cp.ArchiveSessionID != "" {
				if rp, ok := prov.(provider.ResumableUploadProvider); ok {
					_ = rp.AbortUpload(ctx, cp.ArchiveSessionID, cp.ArchiveRemotePath)
				}
			}
		}
	}

	// Remove item-level .part / upload sessions / S3 multipart uploads.
	dstProv, _ := m.reg.Get(provider.HostID(rec.DestHostID))
	for _, it := range items {
		if it.Status == string(ItemCompleted) || it.CheckpointJSON == "" || it.CheckpointJSON == "{}" {
			continue
		}
		var icp ItemCheckpoint
		if err := json.Unmarshal([]byte(it.CheckpointJSON), &icp); err != nil {
			continue
		}
		if icp.LocalPartPath != "" {
			_ = os.Remove(icp.LocalPartPath)
		}
		if icp.UploadSessionID != "" && dstProv != nil {
			if rp, ok := dstProv.(provider.ResumableUploadProvider); ok {
				_ = rp.AbortUpload(ctx, icp.UploadSessionID, it.DestPath)
			}
		}
		if icp.S3UploadID != "" && dstProv != nil {
			if mp, ok := dstProv.(provider.MultipartUploadProvider); ok {
				_ = mp.AbortMultipartUpload(ctx, it.DestPath, icp.S3UploadID)
			}
		}
	}
}

func newTaskID() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isWindowsPath(p provider.FileProvider, raw string) bool {
	if fp, ok := p.(provider.HostFavoritesProvider); ok && strings.EqualFold(fp.HostOS(), "windows") {
		return true
	}
	return strings.Contains(raw, `\`)
}

func parentDirForProvider(p provider.FileProvider, rawPath string) string {
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Dir(rawPath)
	}
	if isWindowsPath(p, rawPath) {
		trimmed := strings.TrimRight(rawPath, `\/`)
		idx := strings.LastIndexAny(trimmed, `\/`)
		if idx <= 0 {
			return trimmed
		}
		parent := trimmed[:idx]
		if len(parent) == 2 && parent[1] == ':' {
			parent += `\`
		}
		return parent
	}
	return path.Dir(strings.TrimSuffix(rawPath, "/"))
}

func baseNameForProvider(p provider.FileProvider, rawPath string) string {
	if pr, ok := p.(provider.PathResolver); ok {
		return pr.BaseName(rawPath)
	}
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Base(rawPath)
	}
	if isWindowsPath(p, rawPath) {
		trimmed := strings.TrimRight(rawPath, `\/`)
		if trimmed == "" {
			return ""
		}
		idx := strings.LastIndexAny(trimmed, `\/`)
		if idx >= 0 {
			return trimmed[idx+1:]
		}
		return trimmed
	}
	return path.Base(strings.TrimSuffix(rawPath, "/"))
}

func joinChildForProvider(p provider.FileProvider, dir, name string, isDir bool) (string, error) {
	if pr, ok := p.(provider.PathResolver); ok {
		return pr.JoinChild(dir, name, isDir)
	}
	if p != nil && p.HostID() == provider.LocalHostID {
		return filepath.Join(dir, name), nil
	}
	if isWindowsPath(p, dir) {
		trimmed := strings.TrimRight(dir, `\/`)
		if trimmed == "" {
			return name, nil
		}
		return trimmed + `\` + name, nil
	}
	return path.Join(dir, name), nil
}

func joinRelForProvider(p provider.FileProvider, baseDir, rel string, isDir bool) (string, error) {
	rel = CleanArchiveRelPath(rel)
	if rel == "" {
		return baseDir, nil
	}
	segs := strings.Split(rel, "/")
	cur := baseDir
	for i, seg := range segs {
		segIsDir := true
		if i == len(segs)-1 {
			segIsDir = isDir
		}
		var err error
		cur, err = joinChildForProvider(p, cur, seg, segIsDir)
		if err != nil {
			return "", err
		}
	}
	return cur, nil
}

func uniqueRemotePath(ctx context.Context, p provider.FileProvider, dir, name string, isDir bool) (string, string, error) {
	ext := ""
	stem := name
	if !isDir {
		ext = path.Ext(name)
		if ext == name {
			ext = ""
		}
		stem = strings.TrimSuffix(name, ext)
	}
	for i := 1; i < 10000; i++ {
		candName := stem + " copy" + ext
		if i > 1 {
			candName = fmt.Sprintf("%s copy %d%s", stem, i, ext)
		}
		candPath, err := joinChildForProvider(p, dir, candName, isDir)
		if err != nil {
			return "", "", err
		}
		if _, err := p.Stat(ctx, candPath); err != nil {
			return candPath, candName, nil
		}
	}
	candName := fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext)
	candPath, err := joinChildForProvider(p, dir, candName, isDir)
	return candPath, candName, err
}

func sortItemsForCreation(items []store.TransferItemRecord) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		di := strings.Count(items[i].RelPath, "/")
		dj := strings.Count(items[j].RelPath, "/")
		if di != dj {
			return di < dj
		}
		return items[i].RelPath < items[j].RelPath
	})
}
