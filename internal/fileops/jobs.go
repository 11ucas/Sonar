package fileops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// JobKind identifies an asynchronous local file operation.
type JobKind string

const (
	JobCopy JobKind = "copy"
	JobMove JobKind = "move"
)

// JobStatus describes the lifecycle state of an asynchronous local operation.
type JobStatus string

const (
	JobQueued    JobStatus = "queued"
	JobRunning   JobStatus = "running"
	JobPaused    JobStatus = "paused"
	JobCompleted JobStatus = "completed"
	JobFailed    JobStatus = "failed"
	JobCanceled  JobStatus = "canceled"
)

// IsTerminal reports whether the job will not make further progress on its own.
func (s JobStatus) IsTerminal() bool {
	return s == JobCompleted || s == JobFailed || s == JobCanceled
}

// JobItemStatus describes one item in a local job.
type JobItemStatus string

const (
	JobItemPending   JobItemStatus = "pending"
	JobItemRunning   JobItemStatus = "running"
	JobItemCompleted JobItemStatus = "completed"
	JobItemFailed    JobItemStatus = "failed"
	JobItemSkipped   JobItemStatus = "skipped"
	JobItemCanceled  JobItemStatus = "canceled"
)

// JobItem is the immutable snapshot of one source/destination pair in a job.
type JobItem struct {
	Src    string
	Dst    string
	IsDir  bool
	Size   int64
	Copied int64
	Status JobItemStatus
	Error  string
}

// JobView is an immutable UI-ready snapshot of a local copy/move job.
type JobView struct {
	ID           string
	Kind         JobKind
	HostID       provider.HostID
	Label        string
	Status       JobStatus
	Items        []JobItem
	TotalBytes   int64
	CopiedBytes  int64
	TotalItems   int
	DoneItems    int
	FailedItems  int
	SkippedItems int
	ErrorMsg     string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	CompletedAt  time.Time
}

// Progress returns a clamped [0,1] completion ratio.
func (j JobView) Progress() float64 {
	if j.Status == JobCompleted {
		return 1
	}
	if j.TotalBytes > 0 {
		p := float64(j.CopiedBytes) / float64(j.TotalBytes)
		if p < 0 {
			return 0
		}
		if p > 1 {
			return 1
		}
		return p
	}
	if j.TotalItems > 0 {
		done := 0
		for _, it := range j.Items {
			if it.Status == JobItemCompleted || it.Status == JobItemSkipped {
				done++
			}
		}
		p := float64(done) / float64(j.TotalItems)
		if p < 0 {
			return 0
		}
		if p > 1 {
			return 1
		}
		return p
	}
	return 0
}

type jobAction uint8

const (
	jobActionNone jobAction = iota
	jobActionPause
	jobActionCancel
)

type localJob struct {
	view    JobView
	pairs   []MovePair
	action  jobAction
	cancel  context.CancelFunc
	ctx     context.Context
	running bool
	onDone  func(JobView)
	doneCh  chan struct{}

	// replaced maps item index -> trashed original destination path.
	replaced map[int]string
	// undoRecorded marks completed item indices already pushed to the undo stack.
	undoRecorded map[int]bool
	createdDirs  []string
	createdSet   map[string]bool

	// durable operation log state
	opBatchID  string
	opAction   map[int]string
	opPrepared map[int]map[string]any
}

func (m *Manager) ensureJobMapsLocked() {
	if m.jobs == nil {
		m.jobs = make(map[string]*localJob)
	}
	if m.jobListeners == nil {
		m.jobListeners = make(map[uint64]func())
	}
}

// SubscribeJobs registers a listener for local job state or progress changes.
func (m *Manager) SubscribeJobs(fn func()) func() {
	if m == nil || fn == nil {
		return func() {}
	}
	m.jobMu.Lock()
	m.ensureJobMapsLocked()
	m.nextJobSubID++
	id := m.nextJobSubID
	m.jobListeners[id] = fn
	m.jobMu.Unlock()
	return func() {
		m.jobMu.Lock()
		delete(m.jobListeners, id)
		m.jobMu.Unlock()
	}
}

func (m *Manager) notifyJobs(immediate bool) {
	if m == nil {
		return
	}
	m.jobMu.Lock()
	if !immediate && time.Since(m.lastJobNote) < 80*time.Millisecond {
		m.jobMu.Unlock()
		return
	}
	m.lastJobNote = time.Now()
	cbs := make([]func(), 0, len(m.jobListeners))
	for _, fn := range m.jobListeners {
		cbs = append(cbs, fn)
	}
	m.jobMu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

// StartBatchCopy starts an asynchronous local batch copy. Each copy pair may
// request Overwrite, in which case the existing destination is moved to Trash
// first so Undo restores it.
func (m *Manager) StartBatchCopy(hostID provider.HostID, pairs []MovePair, label string) (string, error) {
	return m.startJob(JobCopy, hostID, pairs, label, nil)
}

// StartBatchCopyWithDone is StartBatchCopy plus a terminal-state callback. The
// callback runs before WaitJob returns.
func (m *Manager) StartBatchCopyWithDone(hostID provider.HostID, pairs []MovePair, label string, onDone func(JobView)) (string, error) {
	return m.startJob(JobCopy, hostID, pairs, label, onDone)
}

// StartBatchMove starts an asynchronous local batch move. Cross-volume moves
// use the provider's copy-verify-delete fallback. Completed items are recorded
// as a single undoable batch.
func (m *Manager) StartBatchMove(hostID provider.HostID, pairs []MovePair, label string) (string, error) {
	return m.startJob(JobMove, hostID, pairs, label, nil)
}

// StartBatchMoveWithDone is StartBatchMove plus a terminal-state callback.
func (m *Manager) StartBatchMoveWithDone(hostID provider.HostID, pairs []MovePair, label string, onDone func(JobView)) (string, error) {
	return m.startJob(JobMove, hostID, pairs, label, onDone)
}

func (m *Manager) startJob(kind JobKind, hostID provider.HostID, pairs []MovePair, label string, onDone func(JobView)) (string, error) {
	if m == nil || m.reg == nil {
		return "", errors.New("file operations unavailable")
	}
	if _, ok := m.reg.Get(hostID); !ok {
		return "", fmt.Errorf("unknown host: %s", hostID)
	}
	if len(pairs) == 0 {
		return "", errors.New("no items to process")
	}
	cleaned := make([]MovePair, 0, len(pairs))
	for _, pair := range pairs {
		if strings.TrimSpace(pair.Src) == "" || strings.TrimSpace(pair.Dst) == "" {
			return "", errors.New("invalid empty source or destination path")
		}
		cleaned = append(cleaned, MovePair{Src: pair.Src, Dst: pair.Dst, Overwrite: pair.Overwrite})
	}
	m.jobMu.Lock()
	m.ensureJobMapsLocked()
	m.jobNextID++
	id := fmt.Sprintf("local-%d", m.jobNextID)
	if label == "" {
		if kind == JobMove {
			label = fmt.Sprintf("Move %d items", len(cleaned))
		} else {
			label = fmt.Sprintf("Copy %d items", len(cleaned))
		}
	}
	now := time.Now()
	view := JobView{
		ID:         id,
		Kind:       kind,
		HostID:     hostID,
		Label:      label,
		Status:     JobQueued,
		TotalItems: len(cleaned),
		Items:      make([]JobItem, len(cleaned)),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	for i, pair := range cleaned {
		view.Items[i] = JobItem{Src: pair.Src, Dst: pair.Dst, Status: JobItemPending}
	}
	j := &localJob{
		view:         view,
		pairs:        cleaned,
		onDone:       onDone,
		doneCh:       make(chan struct{}),
		replaced:     make(map[int]string),
		undoRecorded: make(map[int]bool),
		createdSet:   make(map[string]bool),
		opBatchID:    newOperationBatchID(),
		opAction:     make(map[int]string),
		opPrepared:   make(map[int]map[string]any),
	}
	ctx, cancel := context.WithCancel(context.Background())
	j.ctx, j.cancel = ctx, cancel
	m.jobs[id] = j
	m.jobOrder = append(m.jobOrder, id)
	m.jobMu.Unlock()

	go m.runJob(id, j)
	m.notifyJobs(true)
	return id, nil
}

// Job returns the latest snapshot for a local job.
func (m *Manager) Job(id string) (JobView, bool) {
	if m == nil {
		return JobView{}, false
	}
	m.jobMu.Lock()
	defer m.jobMu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return JobView{}, false
	}
	return copyJobView(j.view), true
}

// Jobs returns snapshots of all local jobs, newest first.
func (m *Manager) Jobs() []JobView {
	if m == nil {
		return nil
	}
	m.jobMu.Lock()
	defer m.jobMu.Unlock()
	out := make([]JobView, 0, len(m.jobOrder))
	for i := len(m.jobOrder) - 1; i >= 0; i-- {
		if j, ok := m.jobs[m.jobOrder[i]]; ok {
			out = append(out, copyJobView(j.view))
		}
	}
	return out
}

func copyJobView(v JobView) JobView {
	out := v
	out.Items = append([]JobItem(nil), v.Items...)
	return out
}

// ClearCompletedJobs removes terminal jobs from the in-memory job history.
func (m *Manager) ClearCompletedJobs() {
	if m == nil {
		return
	}
	m.jobMu.Lock()
	kept := m.jobOrder[:0]
	for _, id := range m.jobOrder {
		j := m.jobs[id]
		if j == nil {
			continue
		}
		if j.view.Status.IsTerminal() {
			delete(m.jobs, id)
			continue
		}
		kept = append(kept, id)
	}
	m.jobOrder = kept
	m.jobMu.Unlock()
	m.notifyJobs(true)
}

// WaitJob blocks until the job reaches a terminal state or ctx is done.
func (m *Manager) WaitJob(ctx context.Context, id string) (JobView, error) {
	if m == nil {
		return JobView{}, os.ErrNotExist
	}
	for {
		m.jobMu.Lock()
		j, ok := m.jobs[id]
		if !ok {
			m.jobMu.Unlock()
			return JobView{}, os.ErrNotExist
		}
		view := copyJobView(j.view)
		done := j.doneCh
		m.jobMu.Unlock()
		if view.Status.IsTerminal() {
			// If the terminal state was published while a done callback is
			// still running, wait for doneCh to close first.
			if done != nil {
				select {
				case <-done:
				case <-ctx.Done():
					return view, ctx.Err()
				}
			}
			if final, ok := m.Job(id); ok {
				return final, nil
			}
			return view, nil
		}
		if done != nil {
			select {
			case <-ctx.Done():
				return view, ctx.Err()
			case <-done:
				continue
			}
		}
		select {
		case <-ctx.Done():
			return view, ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// CancelJob aborts an active or queued job, cleaning up temporary files.
func (m *Manager) CancelJob(id string) error {
	if m == nil {
		return os.ErrNotExist
	}
	m.jobMu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.jobMu.Unlock()
		return os.ErrNotExist
	}
	if j.view.Status.IsTerminal() || j.view.Status == JobCanceled {
		m.jobMu.Unlock()
		return nil
	}
	j.action = jobActionCancel
	cancel := j.cancel
	if j.running {
		m.jobMu.Unlock()
		if cancel != nil {
			cancel()
		}
		m.notifyJobs(true)
		return nil
	}
	// Paused/queued job with no active runner: finalize immediately.
	for i := range j.view.Items {
		if j.view.Items[i].Status == JobItemPending || j.view.Items[i].Status == JobItemRunning {
			j.view.Items[i].Status = JobItemCanceled
			j.view.Items[i].Copied = 0
		}
	}
	opEvents := m.recordJobUndoLocked(j)
	j.view.Status = JobCanceled
	j.view.ErrorMsg = ""
	now := time.Now()
	j.view.UpdatedAt = now
	j.view.CompletedAt = now
	viewSnapshot := copyJobView(j.view)
	doneCh := j.doneCh
	onDone := j.onDone
	j.onDone = nil
	m.jobMu.Unlock()
	m.emitOperationEvents(context.Background(), opEvents)
	if cancel != nil {
		cancel()
	}
	if onDone != nil {
		onDone(viewSnapshot)
	}
	if doneCh != nil {
		m.jobMu.Lock()
		if j.doneCh == doneCh {
			close(doneCh)
			j.doneCh = nil
		}
		m.jobMu.Unlock()
	}
	m.notifyJobs(true)
	return nil
}

// PauseJob pauses a running or queued job. The in-flight temporary file is
// cleaned up and the current item restarts from zero on ResumeJob.
func (m *Manager) PauseJob(id string) error {
	if m == nil {
		return os.ErrNotExist
	}
	m.jobMu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.jobMu.Unlock()
		return os.ErrNotExist
	}
	if j.view.Status.IsTerminal() || j.view.Status == JobPaused {
		m.jobMu.Unlock()
		return nil
	}
	j.action = jobActionPause
	cancel := j.cancel
	m.jobMu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.notifyJobs(true)
	return nil
}

// ResumeJob restarts a paused job, keeping completed items intact.
func (m *Manager) ResumeJob(id string) error {
	return m.restartJob(id, false)
}

// RetryJob retries failed or canceled items (and remaining paused items) of a
// job while keeping already completed items intact.
func (m *Manager) RetryJob(id string) error {
	return m.restartJob(id, true)
}

func (m *Manager) restartJob(id string, retryFailed bool) error {
	if m == nil {
		return os.ErrNotExist
	}
	m.jobMu.Lock()
	j, ok := m.jobs[id]
	if !ok {
		m.jobMu.Unlock()
		return os.ErrNotExist
	}
	if j.running {
		m.jobMu.Unlock()
		return nil
	}
	if j.view.Status == JobCompleted || (j.view.Status != JobPaused && j.view.Status != JobFailed && j.view.Status != JobCanceled) {
		m.jobMu.Unlock()
		return nil
	}
	for i := range j.view.Items {
		it := &j.view.Items[i]
		if it.Status == JobItemCompleted || it.Status == JobItemSkipped {
			continue
		}
		if !retryFailed && it.Status == JobItemFailed {
			continue
		}
		it.Status = JobItemPending
		it.Error = ""
		it.Copied = 0
	}
	j.view.ErrorMsg = ""
	j.view.Status = JobQueued
	j.view.UpdatedAt = time.Now()
	j.view.CompletedAt = time.Time{}
	j.action = jobActionNone
	j.doneCh = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	j.ctx, j.cancel = ctx, cancel
	m.recalculateJobLocked(j)
	m.jobMu.Unlock()
	go m.runJob(id, j)
	m.notifyJobs(true)
	return nil
}

func (m *Manager) runJob(id string, j *localJob) {
	p, ok := m.reg.Get(j.view.HostID)
	if !ok {
		m.finalizeJob(id, j, fmt.Errorf("unknown host: %s", j.view.HostID))
		return
	}
	m.jobMu.Lock()
	if j.running || j.view.Status.IsTerminal() {
		m.jobMu.Unlock()
		return
	}
	j.running = true
	if j.action == jobActionNone {
		j.view.Status = JobRunning
	}
	j.view.UpdatedAt = time.Now()
	ctx := j.ctx
	m.jobMu.Unlock()
	m.notifyJobs(true)

	// Scan sizes in background so Start never blocks the UI on large folders.
	m.jobMu.Lock()
	j.view.TotalBytes = 0
	m.jobMu.Unlock()
	var scannedTotal int64
	for i, pair := range j.pairs {
		if ctx.Err() != nil {
			break
		}
		size := int64(0)
		isDir := false
		if j.view.HostID == provider.LocalHostID {
			isDir, size = measureLocalSource(pair.Src)
		} else {
			isDir, size = m.measureProviderSource(ctx, p, pair.Src)
		}
		scannedTotal += size
		m.jobMu.Lock()
		if i < len(j.view.Items) {
			j.view.Items[i].IsDir = isDir
			j.view.Items[i].Size = size
		}
		m.jobMu.Unlock()
	}
	m.jobMu.Lock()
	j.view.TotalBytes = scannedTotal
	m.recalculateJobLocked(j)
	m.jobMu.Unlock()
	m.notifyJobs(false)

	var firstErr string
	for i, pair := range j.pairs {
		m.jobMu.Lock()
		action := j.action
		status := j.view.Items[i].Status
		m.jobMu.Unlock()
		if action != jobActionNone || ctx.Err() != nil {
			break
		}
		if status == JobItemCompleted || status == JobItemSkipped || status == JobItemFailed {
			continue
		}

		m.setJobItemRunning(id, i)
		err := m.executeJobItem(ctx, p, id, j, i, pair)
		if err != nil {
			m.jobMu.Lock()
			action = j.action
			m.jobMu.Unlock()
			if action != jobActionNone || errors.Is(err, context.Canceled) || ctx.Err() != nil {
				if action == jobActionPause {
					m.restoreReplacedTarget(p, j, i)
					m.abortPreparedOperation(j, i, "paused")
					m.jobMu.Lock()
					if i < len(j.view.Items) {
						j.view.Items[i].Status = JobItemPending
						j.view.Items[i].Error = ""
						j.view.Items[i].Copied = 0
					}
					m.jobMu.Unlock()
				} else {
					m.restoreReplacedTarget(p, j, i)
					m.abortPreparedOperation(j, i, "canceled")
					m.jobMu.Lock()
					if i < len(j.view.Items) {
						j.view.Items[i].Status = JobItemCanceled
						j.view.Items[i].Error = ""
						j.view.Items[i].Copied = 0
					}
					m.jobMu.Unlock()
				}
				break
			}
			m.restoreReplacedTarget(p, j, i)
			m.abortPreparedOperation(j, i, err.Error())
			m.jobMu.Lock()
			if i < len(j.view.Items) {
				j.view.Items[i].Status = JobItemFailed
				j.view.Items[i].Error = err.Error()
				j.view.Items[i].Copied = 0
			}
			m.jobMu.Unlock()
			if firstErr == "" {
				firstErr = err.Error()
			}
			m.notifyJobs(true)
			continue
		}
		m.jobMu.Lock()
		if i < len(j.view.Items) {
			j.view.Items[i].Status = JobItemCompleted
			j.view.Items[i].Error = ""
			if sz := j.view.Items[i].Size; j.view.Items[i].Copied < sz {
				j.view.Items[i].Copied = sz
			}
		}
		m.recalculateJobLocked(j)
		m.jobMu.Unlock()
		m.notifyJobs(true)
	}

	m.jobMu.Lock()
	action := j.action
	j.running = false
	if j.cancel != nil {
		j.cancel()
	}
	// Mark untouched pending items canceled on cancel.
	if action == jobActionCancel {
		for i := range j.view.Items {
			if j.view.Items[i].Status == JobItemPending || j.view.Items[i].Status == JobItemRunning {
				j.view.Items[i].Status = JobItemCanceled
				j.view.Items[i].Copied = 0
			}
		}
	}
	// Record undo for completed items that were not yet recorded.
	opEvents := m.recordJobUndoLocked(j)
	m.recalculateJobLocked(j)
	j.view.UpdatedAt = time.Now()
	switch {
	case action == jobActionPause:
		j.view.Status = JobPaused
		j.view.ErrorMsg = ""
	case action == jobActionCancel:
		j.view.Status = JobCanceled
		j.view.ErrorMsg = ""
		j.view.CompletedAt = j.view.UpdatedAt
	case j.view.FailedItems > 0:
		j.view.Status = JobFailed
		j.view.CompletedAt = j.view.UpdatedAt
		if j.view.CompletedItemsSummary() > 0 {
			j.view.ErrorMsg = fmt.Sprintf("%d of %d failed: %s", j.view.FailedItems, j.view.TotalItems, firstErr)
		} else {
			j.view.ErrorMsg = firstErr
		}
		if j.view.ErrorMsg == "" {
			j.view.ErrorMsg = fmt.Sprintf("%d item(s) failed", j.view.FailedItems)
		}
	default:
		j.view.Status = JobCompleted
		j.view.ErrorMsg = ""
		j.view.CompletedAt = j.view.UpdatedAt
	}
	terminal := j.view.Status.IsTerminal()
	viewSnapshot := copyJobView(j.view)
	doneCh := j.doneCh
	onDone := j.onDone
	if terminal {
		j.onDone = nil
	}
	m.jobMu.Unlock()
	m.emitOperationEvents(context.Background(), opEvents)
	if terminal {
		if onDone != nil {
			onDone(viewSnapshot)
		}
		if doneCh != nil {
			m.jobMu.Lock()
			if j.doneCh == doneCh {
				close(doneCh)
				j.doneCh = nil
			}
			m.jobMu.Unlock()
		}
	}
	m.notifyJobs(true)
}

func (m *Manager) finalizeJob(id string, j *localJob, err error) {
	m.jobMu.Lock()
	j.running = false
	j.view.Status = JobFailed
	if err != nil {
		j.view.ErrorMsg = err.Error()
	}
	j.view.UpdatedAt = time.Now()
	j.view.CompletedAt = j.view.UpdatedAt
	viewSnapshot := copyJobView(j.view)
	doneCh := j.doneCh
	onDone := j.onDone
	j.onDone = nil
	m.jobMu.Unlock()
	if onDone != nil {
		onDone(viewSnapshot)
	}
	if doneCh != nil {
		m.jobMu.Lock()
		if j.doneCh == doneCh {
			close(doneCh)
			j.doneCh = nil
		}
		m.jobMu.Unlock()
	}
	m.notifyJobs(true)
}

// CompletedItemsSummary returns how many items completed (used for partial result wording).
func (j JobView) CompletedItemsSummary() int {
	return j.DoneItems
}

func (m *Manager) setJobItemRunning(id string, idx int) {
	m.jobMu.Lock()
	j, ok := m.jobs[id]
	if ok && idx >= 0 && idx < len(j.view.Items) {
		j.view.Items[idx].Status = JobItemRunning
		j.view.Items[idx].Error = ""
		j.view.UpdatedAt = time.Now()
	}
	m.jobMu.Unlock()
	m.notifyJobs(true)
}

func (m *Manager) setJobItemProgress(id string, idx int, copied int64) {
	m.jobMu.Lock()
	j, ok := m.jobs[id]
	if ok && idx >= 0 && idx < len(j.view.Items) {
		it := &j.view.Items[idx]
		if it.Size > 0 && copied > it.Size {
			copied = it.Size
		}
		if copied < 0 {
			copied = 0
		}
		it.Copied = copied
		m.recalculateJobLocked(j)
		j.view.UpdatedAt = time.Now()
	}
	m.jobMu.Unlock()
	m.notifyJobs(false)
}

func (m *Manager) recalculateJobLocked(j *localJob) {
	var copied int64
	done, failed, skipped := 0, 0, 0
	for _, it := range j.view.Items {
		copied += it.Copied
		switch it.Status {
		case JobItemCompleted, JobItemSkipped:
			done++
		case JobItemFailed:
			failed++
		}
		if it.Status == JobItemSkipped {
			skipped++
		}
	}
	if copied > j.view.TotalBytes && j.view.TotalBytes > 0 {
		copied = j.view.TotalBytes
	}
	j.view.CopiedBytes = copied
	j.view.DoneItems = done
	j.view.FailedItems = failed
	j.view.SkippedItems = skipped
}

func (m *Manager) executeJobItem(ctx context.Context, p provider.FileProvider, id string, j *localJob, idx int, pair MovePair) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if filepath.Clean(pair.Src) == filepath.Clean(pair.Dst) {
		return fmt.Errorf("source and destination are the same path: %s", pair.Src)
	}
	// Ensure parent directory exists (mirrors BatchMove behavior).
	parent := filepath.Dir(pair.Dst)
	if _, err := p.Stat(ctx, parent); err != nil {
		if err := p.Mkdir(ctx, parent); err != nil {
			return err
		}
		m.jobMu.Lock()
		if !j.createdSet[parent] {
			j.createdSet[parent] = true
			j.createdDirs = append(j.createdDirs, parent)
		}
		m.jobMu.Unlock()
	}
	existedDest := false
	if _, statErr := p.Stat(ctx, pair.Dst); statErr == nil {
		existedDest = true
	}
	if existedDest && (j.view.Kind == JobCopy || pair.Overwrite) {
		action := OperationActionOverwrite
		overwriteOp := "copy"
		if j.view.Kind == JobMove {
			overwriteOp = "move"
		}
		ev := OperationEvent{
			Action:  action,
			HostID:  j.view.HostID,
			Path:    pair.Dst,
			SrcPath: pair.Src,
			DstPath: pair.Dst,
			BatchID: j.opBatchID,
			Label:   j.view.Label,
			Meta: map[string]any{
				"src_path":     pair.Src,
				"dst_path":     pair.Dst,
				"overwritten":  true,
				"overwrite_op": overwriteOp,
			},
		}
		if err := m.prepareOperation(ctx, &ev); err != nil {
			return err
		}
		m.jobMu.Lock()
		j.opAction[idx] = action
		j.opPrepared[idx] = ev.Meta
		m.jobMu.Unlock()
	}
	if pair.Overwrite {
		if existedDest {
			trashed, err := p.MoveToTrash(ctx, pair.Dst)
			if err != nil {
				return err
			}
			m.jobMu.Lock()
			if trashed != "" {
				j.replaced[idx] = trashed
			}
			m.jobMu.Unlock()
		}
	}
	progress := func(copied, total int64) {
		m.setJobItemProgress(id, idx, copied)
	}
	var err error
	if pc, ok := p.(provider.ProgressCopyMoveProvider); ok {
		if j.view.Kind == JobMove {
			err = pc.MoveWithProgress(ctx, pair.Src, pair.Dst, progress)
		} else {
			err = pc.CopyWithProgress(ctx, pair.Src, pair.Dst, progress)
		}
	} else {
		if j.view.Kind == JobMove {
			err = p.Rename(ctx, pair.Src, pair.Dst)
		} else {
			err = p.Copy(ctx, pair.Src, pair.Dst)
		}
		if err == nil {
			m.jobMu.Lock()
			size := int64(0)
			if idx < len(j.view.Items) {
				size = j.view.Items[idx].Size
			}
			m.jobMu.Unlock()
			progress(size, size)
		}
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// For overwrite, keep the trashed original recorded for undo. For non-overwrite
	// moves/copies that race with an existing destination, the provider reports
	// conflict and the item fails safely.
	return nil
}

// restoreReplacedTarget restores a trashed pre-existing destination after a
// failed or canceled item and removes any half-written replacement.
func (m *Manager) restoreReplacedTarget(p provider.FileProvider, j *localJob, idx int) {
	m.jobMu.Lock()
	trashed := j.replaced[idx]
	delete(j.replaced, idx)
	m.jobMu.Unlock()
	if trashed == "" {
		return
	}
	if p.HostID() == provider.LocalHostID {
		// Best-effort remove any partial destination before restoring old target.
		if _, err := os.Lstat(j.pairs[idx].Dst); err == nil {
			_ = os.RemoveAll(j.pairs[idx].Dst)
		}
	}
	_ = p.Rename(context.Background(), trashed, j.pairs[idx].Dst)
}

// recordJobUndoLocked pushes one undo item for newly completed items and
// returns durable operation events to emit after releasing m.jobMu.
// Caller holds m.jobMu.
func (m *Manager) recordJobUndoLocked(j *localJob) []OperationEvent {
	var moves []MovePair
	replaced := make([]MovePair, 0, len(j.replaced))
	itemToUndoIndex := map[int]int{}
	var newIdxs []int
	for idx, it := range j.view.Items {
		if it.Status != JobItemCompleted || j.undoRecorded[idx] {
			continue
		}
		pair := j.pairs[idx]
		itemToUndoIndex[idx] = len(moves)
		moves = append(moves, MovePair{Src: pair.Src, Dst: pair.Dst})
		j.undoRecorded[idx] = true
		newIdxs = append(newIdxs, idx)
	}
	if len(moves) == 0 {
		return nil
	}
	// Include replaced targets that correspond to recorded items (including ones
	// from fallback restore? any still-trash entries).
	trashedByIdx := make(map[int]string, len(j.replaced))
	for idx, trashed := range j.replaced {
		if j.view.Items[idx].Status == JobItemCompleted && trashed != "" {
			replaced = append(replaced, MovePair{Src: j.pairs[idx].Dst, Dst: trashed})
			trashedByIdx[idx] = trashed
			delete(j.replaced, idx)
		}
	}
	kind := opBatchMove
	defaultAction := OperationActionMove
	if j.view.Kind == JobCopy {
		kind = opBatchCopy
		defaultAction = OperationActionCopy
	}
	label := j.view.Label
	if label == "" {
		if j.view.Kind == JobMove {
			label = fmt.Sprintf("Move %d items", len(moves))
		} else {
			label = fmt.Sprintf("Copy %d items", len(moves))
		}
	}
	createdDirs := append([]string(nil), j.createdDirs...)
	m.pushUndo(undoItem{
		kind:        kind,
		hostID:      j.view.HostID,
		moves:       moves,
		replaced:    replaced,
		createdDirs: createdDirs,
		label:       label,
	})
	var events []OperationEvent
	for _, idx := range newIdxs {
		pair := j.pairs[idx]
		action := j.opAction[idx]
		if action == "" {
			action = defaultAction
		}
		meta := j.opPrepared[idx]
		delete(j.opAction, idx)
		delete(j.opPrepared, idx)
		if meta == nil {
			meta = make(map[string]any)
		}
		if _, ok := meta["src_path"]; !ok {
			meta["src_path"] = pair.Src
		}
		if _, ok := meta["dst_path"]; !ok {
			meta["dst_path"] = pair.Dst
		}
		if trashed := trashedByIdx[idx]; trashed != "" {
			meta["trashed_path"] = trashed
		}
		if len(createdDirs) > 0 {
			meta["created_dirs"] = append([]string(nil), createdDirs...)
		}
		events = append(events, OperationEvent{
			Action:  action,
			HostID:  j.view.HostID,
			Path:    pair.Dst,
			SrcPath: pair.Src,
			DstPath: pair.Dst,
			BatchID: j.opBatchID,
			Label:   label,
			Result:  "success",
			Meta:    meta,
		})
	}
	return events
}

func (m *Manager) emitOperationEvents(ctx context.Context, events []OperationEvent) {
	for _, ev := range events {
		m.recordOperation(ctx, ev)
	}
}

func (m *Manager) abortPreparedOperation(j *localJob, idx int, reason string) {
	m.jobMu.Lock()
	action := j.opAction[idx]
	meta := j.opPrepared[idx]
	delete(j.opAction, idx)
	delete(j.opPrepared, idx)
	var pair MovePair
	if idx >= 0 && idx < len(j.pairs) {
		pair = j.pairs[idx]
	}
	hostID := j.view.HostID
	label := j.view.Label
	batchID := j.opBatchID
	m.jobMu.Unlock()
	if action == "" {
		return
	}
	if meta == nil {
		meta = map[string]any{
			"src_path": pair.Src,
			"dst_path": pair.Dst,
		}
	}
	m.recordOperation(context.Background(), OperationEvent{
		Action:  action,
		HostID:  hostID,
		Path:    pair.Dst,
		SrcPath: pair.Src,
		DstPath: pair.Dst,
		BatchID: batchID,
		Label:   label,
		Result:  "failed",
		Reason:  reason,
		Meta:    meta,
	})
}

func measureLocalSource(path string) (bool, int64) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, 0
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, 0
	}
	if !info.IsDir() {
		if info.Mode().IsRegular() {
			return false, info.Size()
		}
		return false, 0
	}
	var total int64
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			if fi, ierr := d.Info(); ierr == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	return true, total
}

func (m *Manager) measureProviderSource(ctx context.Context, p provider.FileProvider, path string) (bool, int64) {
	ent, err := p.Stat(ctx, path)
	if err != nil {
		return false, 0
	}
	if ent.Symlink != "" {
		return false, 0
	}
	if !ent.IsDir {
		return false, ent.Size
	}
	var total int64
	var walk func(string)
	walk = func(dir string) {
		if ctx.Err() != nil {
			return
		}
		entries, err := p.ListDir(ctx, dir)
		if err != nil {
			return
		}
		for _, ch := range entries {
			if ch.Symlink != "" {
				continue
			}
			if ch.IsDir {
				walk(ch.Path)
			} else {
				total += ch.Size
			}
		}
	}
	walk(path)
	return true, total
}

// BatchCopy executes a synchronous batch copy with progress-free providers and
// pushes a single undo entry. It is provided for non-UI callers; the UI uses
// StartBatchCopy to stay responsive.
func (m *Manager) BatchCopy(ctx context.Context, hostID provider.HostID, pairs []MovePair, label string) (int, error) {
	p, ok := m.reg.Get(hostID)
	if !ok {
		return 0, fmt.Errorf("unknown host: %s", hostID)
	}
	batchID := newOperationBatchID()
	var copied []MovePair
	var replaced []MovePair
	for _, pair := range pairs {
		if err := ctx.Err(); err != nil {
			return len(copied), err
		}
		ev := OperationEvent{
			Action:  OperationActionCopy,
			HostID:  hostID,
			Path:    pair.Dst,
			SrcPath: pair.Src,
			DstPath: pair.Dst,
			BatchID: batchID,
			Label:   label,
			Meta: map[string]any{
				"src_path": pair.Src,
				"dst_path": pair.Dst,
			},
		}
		existed := false
		if _, statErr := p.Stat(ctx, pair.Dst); statErr == nil {
			existed = true
			ev.Action = OperationActionOverwrite
			ev.Meta["overwritten"] = true
			ev.Meta["overwrite_op"] = "copy"
			if err := m.prepareOperation(ctx, &ev); err != nil {
				ev.Result = "failed"
				ev.Reason = err.Error()
				m.recordOperation(ctx, ev)
				return len(copied), err
			}
		}
		if pair.Overwrite && existed {
			trashed, err := p.MoveToTrash(ctx, pair.Dst)
			if err != nil {
				ev.Result = "failed"
				ev.Reason = err.Error()
				m.recordOperation(ctx, ev)
				return len(copied), err
			}
			if trashed != "" {
				replaced = append(replaced, MovePair{Src: pair.Dst, Dst: trashed})
				ev.Meta["trashed_path"] = trashed
			}
		}
		if err := p.Copy(ctx, pair.Src, pair.Dst); err != nil {
			ev.Result = "failed"
			ev.Reason = err.Error()
			m.recordOperation(ctx, ev)
			return len(copied), err
		}
		ev.Result = "success"
		m.recordOperation(ctx, ev)
		copied = append(copied, MovePair{Src: pair.Src, Dst: pair.Dst})
	}
	if len(copied) > 0 {
		if label == "" {
			label = fmt.Sprintf("Copy %d items", len(copied))
		}
		m.pushUndo(undoItem{
			kind:     opBatchCopy,
			hostID:   hostID,
			moves:    copied,
			replaced: replaced,
			label:    label,
		})
	}
	return len(copied), nil
}
