package plans

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/store"
)

var (
	// ErrPlanNotFound reports an unknown saved plan id.
	ErrPlanNotFound = errors.New("plans: saved plan not found")
	// ErrPlanRunning reports a manual/scheduled run already in progress for the plan.
	ErrPlanRunning = errors.New("plans: saved plan is already running")
	// ErrManagerClosed reports use after Close.
	ErrManagerClosed = errors.New("plans: manager closed")
)

// Options tunes manager execution and clock injection for tests.
type Options struct {
	Now              func() time.Time
	BackupDir        string
	CacheDir         string
	DisableScheduler bool
}

// Manager owns persisted saved plans, their scheduler and concurrent run guard.
type Manager struct {
	st       *store.Store
	resolver compare.Resolver
	opts     Options

	nowMu sync.RWMutex
	now   func() time.Time

	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	plans   map[string]Plan
	order   []string
	nextRun map[string]time.Time
	running map[string]bool
	closed  bool
	started bool

	wakeCh chan struct{}
	loopWG sync.WaitGroup
	runWG  sync.WaitGroup

	subMu     sync.Mutex
	nextSubID uint64
	subs      map[uint64]func()
}

// NewManager creates a manager. Call Start to load persisted plans and launch
// the daily scheduler.
func NewManager(st *store.Store, resolver compare.Resolver, opts Options) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Manager{
		st: st, resolver: resolver, opts: opts, now: now,
		ctx: ctx, cancel: cancel,
		plans: map[string]Plan{}, nextRun: map[string]time.Time{},
		running: map[string]bool{}, wakeCh: make(chan struct{}, 1),
		subs: map[uint64]func(){},
	}
}

func (m *Manager) nowTime() time.Time {
	m.nowMu.RLock()
	fn := m.now
	m.nowMu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}

// SetNowForTest overrides the manager wall clock; tests only.
func (m *Manager) SetNowForTest(fn func() time.Time) {
	if fn == nil {
		return
	}
	m.nowMu.Lock()
	m.now = fn
	m.nowMu.Unlock()
}

// Start loads all persisted plans and starts the daily scheduler.
func (m *Manager) Start() error {
	if m == nil || m.st == nil {
		return nil
	}
	recs, err := m.st.ListSavedPlans(m.ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if m.started || m.closed {
		m.mu.Unlock()
		return nil
	}
	m.plans = make(map[string]Plan, len(recs))
	m.order = m.order[:0]
	m.nextRun = map[string]time.Time{}
	now := m.nowTime()
	for _, rec := range recs {
		p, err := planFromRecord(rec)
		if err != nil {
			continue
		}
		m.plans[p.ID] = p
		m.order = append(m.order, p.ID)
		if p.ScheduleMode == ScheduleDaily && p.Enabled {
			m.nextRun[p.ID] = NextDailyOccurrence(now, p.DailyTime)
		}
	}
	m.started = true
	disableScheduler := m.opts.DisableScheduler
	m.mu.Unlock()
	if !disableScheduler {
		m.loopWG.Add(1)
		go m.schedulerLoop()
	}
	return nil
}

// Close stops the scheduler, cancels active runs and waits for them to persist.
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.mu.Unlock()
	m.cancel()
	m.loopWG.Wait()
	m.runWG.Wait()
}

// Subscribe registers a change callback (run finished or plan list edited).
func (m *Manager) Subscribe(fn func()) func() {
	if m == nil || fn == nil {
		return func() {}
	}
	m.subMu.Lock()
	m.nextSubID++
	id := m.nextSubID
	m.subs[id] = fn
	m.subMu.Unlock()
	return func() {
		m.subMu.Lock()
		delete(m.subs, id)
		m.subMu.Unlock()
	}
}

func (m *Manager) notify() {
	if m == nil {
		return
	}
	m.subMu.Lock()
	cbs := make([]func(), 0, len(m.subs))
	for _, fn := range m.subs {
		cbs = append(cbs, fn)
	}
	m.subMu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

func (m *Manager) wake() {
	if m == nil {
		return
	}
	select {
	case m.wakeCh <- struct{}{}:
	default:
	}
}

// Kick wakes the scheduler loop so tests can advance an injected clock.
func (m *Manager) Kick() {
	m.wake()
}

func newPlanID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "plan-" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("plan-%d", time.Now().UnixNano())
}

// Plans returns a stable snapshot ordered by creation time.
func (m *Manager) Plans() []Plan {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Plan, 0, len(m.order))
	for _, id := range m.order {
		if p, ok := m.plans[id]; ok {
			out = append(out, clonePlan(p))
		}
	}
	return out
}

// Get returns one saved plan snapshot.
func (m *Manager) Get(id string) (Plan, bool) {
	if m == nil {
		return Plan{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.plans[id]
	if !ok {
		return Plan{}, false
	}
	return clonePlan(p), true
}

// IsRunning reports whether a run is currently active for id.
func (m *Manager) IsRunning(id string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running[id]
}

// Create validates, persists and schedules a new saved plan.
func (m *Manager) Create(ctx context.Context, in Input) (Plan, error) {
	if m == nil || m.st == nil {
		return Plan{}, errors.New("plans: manager unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	in, err := NormalizeInput(in)
	if err != nil {
		return Plan{}, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Plan{}, ErrManagerClosed
	}
	now := m.nowTime()
	p := Plan{Input: in, ID: newPlanID(), CreatedAt: now.UnixMilli(), UpdatedAt: now.UnixMilli()}
	rec, err := planToRecord(p)
	if err != nil {
		m.mu.Unlock()
		return Plan{}, err
	}
	if err := m.st.CreateSavedPlan(ctx, rec); err != nil {
		m.mu.Unlock()
		return Plan{}, err
	}
	m.plans[p.ID] = p
	m.order = append(m.order, p.ID)
	if p.ScheduleMode == ScheduleDaily && p.Enabled {
		m.nextRun[p.ID] = NextDailyOccurrence(now, p.DailyTime)
	}
	m.mu.Unlock()
	m.wake()
	m.notify()
	return clonePlan(p), nil
}

// Update validates and persists edits while preserving the last run result.
func (m *Manager) Update(ctx context.Context, id string, in Input) (Plan, error) {
	if m == nil || m.st == nil {
		return Plan{}, errors.New("plans: manager unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	in, err := NormalizeInput(in)
	if err != nil {
		return Plan{}, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Plan{}, ErrManagerClosed
	}
	old, ok := m.plans[id]
	if !ok {
		m.mu.Unlock()
		return Plan{}, ErrPlanNotFound
	}
	now := m.nowTime()
	p := old
	p.Input = in
	p.UpdatedAt = now.UnixMilli()
	rec, err := planToRecord(p)
	if err != nil {
		m.mu.Unlock()
		return Plan{}, err
	}
	if err := m.st.UpdateSavedPlan(ctx, rec); err != nil {
		m.mu.Unlock()
		return Plan{}, err
	}
	m.plans[id] = p
	if p.ScheduleMode == ScheduleDaily && p.Enabled {
		if old.ScheduleMode != ScheduleDaily || !old.Enabled || old.DailyTime != p.DailyTime {
			m.nextRun[id] = NextDailyOccurrence(now, p.DailyTime)
		}
	} else {
		delete(m.nextRun, id)
	}
	m.mu.Unlock()
	m.wake()
	m.notify()
	return clonePlan(p), nil
}

// Delete removes a saved plan. Running plans must finish first.
func (m *Manager) Delete(ctx context.Context, id string) error {
	if m == nil || m.st == nil {
		return errors.New("plans: manager unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrManagerClosed
	}
	if _, ok := m.plans[id]; !ok {
		m.mu.Unlock()
		return ErrPlanNotFound
	}
	if m.running[id] {
		m.mu.Unlock()
		return ErrPlanRunning
	}
	if err := m.st.DeleteSavedPlan(ctx, id); err != nil {
		m.mu.Unlock()
		return err
	}
	delete(m.plans, id)
	delete(m.nextRun, id)
	filtered := m.order[:0]
	for _, pid := range m.order {
		if pid != id {
			filtered = append(filtered, pid)
		}
	}
	m.order = filtered
	m.mu.Unlock()
	m.wake()
	m.notify()
	return nil
}

// SetEnabled enables or pauses the daily schedule of a plan.
func (m *Manager) SetEnabled(ctx context.Context, id string, enabled bool) error {
	if m == nil || m.st == nil {
		return errors.New("plans: manager unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrManagerClosed
	}
	p, ok := m.plans[id]
	if !ok {
		m.mu.Unlock()
		return ErrPlanNotFound
	}
	if p.ScheduleMode != ScheduleDaily {
		m.mu.Unlock()
		return validationErr("manual_schedule", "")
	}
	if p.Enabled == enabled {
		m.mu.Unlock()
		return nil
	}
	now := m.nowTime()
	p.Enabled = enabled
	p.UpdatedAt = now.UnixMilli()
	rec, err := planToRecord(p)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if err := m.st.UpdateSavedPlan(ctx, rec); err != nil {
		m.mu.Unlock()
		return err
	}
	m.plans[id] = p
	if enabled {
		m.nextRun[id] = NextDailyOccurrence(now, p.DailyTime)
	} else {
		delete(m.nextRun, id)
	}
	m.mu.Unlock()
	m.wake()
	m.notify()
	return nil
}

func (m *Manager) beginRun(id string) (Plan, bool) {
	if m == nil {
		return Plan{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.running[id] {
		return Plan{}, false
	}
	p, ok := m.plans[id]
	if !ok {
		return Plan{}, false
	}
	m.running[id] = true
	m.runWG.Add(1)
	return clonePlan(p), true
}

func (m *Manager) finishRun(id string) {
	m.mu.Lock()
	delete(m.running, id)
	m.mu.Unlock()
	m.notify()
	m.runWG.Done()
}

// Run executes a saved plan immediately through the shared compare + apply
// pipeline. Both manual and scheduled runs use this path.
func (m *Manager) Run(ctx context.Context, id string) (*RunResult, error) {
	if m == nil {
		return nil, ErrManagerClosed
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrManagerClosed
	}
	if _, ok := m.plans[id]; !ok {
		m.mu.Unlock()
		return nil, ErrPlanNotFound
	}
	if m.running[id] {
		m.mu.Unlock()
		return nil, ErrPlanRunning
	}
	m.mu.Unlock()
	p, ok := m.beginRun(id)
	if !ok {
		if _, exists := m.Get(id); !exists {
			return nil, ErrPlanNotFound
		}
		return nil, ErrPlanRunning
	}
	defer m.finishRun(id)
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.ctx, cancel)
	defer func() {
		stop()
		cancel()
	}()
	return m.execute(runCtx, p)
}

// ---- Scheduler ----

func (m *Manager) schedulerLoop() {
	defer m.loopWG.Done()
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		wait, ok := m.nextWait()
		var timerC <-chan time.Time
		if ok {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(wait)
			timerC = timer.C
		} else if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		select {
		case <-m.ctx.Done():
			return
		case <-m.wakeCh:
			continue
		case <-timerC:
			m.dispatchDue(m.nowTime())
		}
	}
}

func (m *Manager) nextWait() (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0, false
	}
	var earliest time.Time
	for id := range m.plans {
		due, ok := m.nextRun[id]
		if !ok || due.IsZero() {
			continue
		}
		if earliest.IsZero() || due.Before(earliest) {
			earliest = due
		}
	}
	if earliest.IsZero() {
		return 0, false
	}
	d := earliest.Sub(m.nowTime())
	if d < 0 {
		d = 0
	}
	return d, true
}

func (m *Manager) dispatchDue(now time.Time) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	var dueIDs []string
	for id, p := range m.plans {
		if p.ScheduleMode != ScheduleDaily || !p.Enabled {
			continue
		}
		at, ok := m.nextRun[id]
		if !ok || at.IsZero() || now.Before(at) {
			continue
		}
		// Advance first so a long run or a skipped duplicate never hot-loops.
		m.nextRun[id] = NextDailyOccurrence(now, p.DailyTime)
		dueIDs = append(dueIDs, id)
	}
	m.mu.Unlock()
	sort.Strings(dueIDs)
	for _, id := range dueIDs {
		m.launchScheduled(id)
	}
}

func (m *Manager) launchScheduled(id string) {
	p, ok := m.beginRun(id)
	if !ok {
		return
	}
	go func() {
		defer m.finishRun(id)
		_, _ = m.execute(m.ctx, p)
	}()
}

// ---- Execution ----

func (m *Manager) backupDir() string {
	if strings.TrimSpace(m.opts.BackupDir) != "" {
		return m.opts.BackupDir
	}
	return filepath.Join(config.DataDir(), "apply-backups")
}

func (m *Manager) cacheDir() string {
	if strings.TrimSpace(m.opts.CacheDir) != "" {
		return m.opts.CacheDir
	}
	return ""
}

func (m *Manager) execute(ctx context.Context, p Plan) (*RunResult, error) {
	started := m.nowTime()
	res := &RunResult{PlanID: p.ID, Status: StatusFailed, StartedAt: started}
	finish := func(status, errMsg string, applyRes *apply.Result) (*RunResult, error) {
		res.Status = status
		res.Error = errMsg
		res.ApplyResult = applyRes
		res.CompletedAt = m.nowTime()
		m.persistRun(p.ID, res)
		if status == StatusSuccess {
			return res, nil
		}
		if errMsg == "" {
			errMsg = status
		}
		return res, errors.New(errMsg)
	}
	if m.resolver == nil {
		return finish(StatusFailed, "plans: no provider resolver configured", nil)
	}
	cmpOpts := compare.DefaultOptions()
	cmpOpts.Hash = p.Hash
	cmpOpts.Include = append([]compare.Rule(nil), p.Include...)
	cmpOpts.Exclude = append([]compare.Rule(nil), p.Exclude...)
	cmpRes, err := compare.Compare(ctx, m.resolver, p.Left, p.Right, cmpOpts)
	if err != nil {
		return finish(StatusFailed, err.Error(), nil)
	}
	plan, err := apply.BuildPlan(cmpRes, p.Direction, apply.PlanOptions{
		DeleteExtras:   p.DeleteExtras,
		AllowWeak:      p.AllowWeak,
		AllowConflicts: p.AllowConflicts,
	})
	if err != nil {
		return finish(StatusFailed, err.Error(), nil)
	}
	res.Summary = RunSummary{
		Blocked:       plan.Summary.Blocked,
		PlannedCopy:   plan.Summary.Copy,
		PlannedDelete: plan.Summary.Delete,
		PlannedSkip:   plan.Summary.Skip,
		CompareErrors: len(cmpRes.Errors),
	}
	if m.st == nil {
		return finish(StatusFailed, "plans: operation recorder unavailable", nil)
	}
	applyOpts := apply.Options{
		Recorder:       m.st,
		BackupDir:      m.backupDir(),
		CacheDir:       m.cacheDir(),
		AllowWeak:      p.AllowWeak,
		AllowConflicts: p.AllowConflicts,
		VerifyRetries:  p.VerifyRetries,
	}
	applyRes, applyErr := apply.Apply(ctx, m.resolver, plan, applyOpts)
	if applyRes != nil {
		res.BatchID = applyRes.BatchID
		res.Summary.Total = applyRes.Summary.Total
		res.Summary.Success = applyRes.Summary.Success
		res.Summary.Skipped = applyRes.Summary.Skipped
		res.Summary.Conflict = applyRes.Summary.Conflict
		res.Summary.Failed = applyRes.Summary.Failed
		res.Summary.Canceled = applyRes.Summary.Canceled
		res.Summary.Logged = applyRes.Summary.Logged
		res.Summary.Undoable = applyRes.Summary.Undoable
		res.Summary.BytesCopied = applyRes.Summary.BytesCopied
	}
	status, errMsg := classifyRun(plan, applyRes, applyErr, len(cmpRes.Errors))
	return finish(status, errMsg, applyRes)
}

func classifyRun(plan *apply.Plan, res *apply.Result, applyErr error, compareErrors int) (string, string) {
	notes := make([]string, 0, 3)
	if applyErr != nil {
		notes = append(notes, applyErr.Error())
	}
	if compareErrors > 0 {
		notes = append(notes, fmt.Sprintf("comparison reported %d read error(s)", compareErrors))
	}
	if res == nil {
		msg := strings.Join(notes, "; ")
		if msg == "" {
			msg = "apply failed without a result"
		}
		return StatusFailed, msg
	}
	blocked := 0
	if plan != nil {
		blocked = plan.Summary.Blocked
	}
	switch res.Status {
	case apply.BatchCanceled:
		return StatusCanceled, strings.Join(notes, "; ")
	case apply.BatchFailed:
		return StatusFailed, strings.Join(notes, "; ")
	case apply.BatchPartial:
		return StatusPartial, strings.Join(notes, "; ")
	case apply.BatchCompleted:
		if blocked > 0 && res.Summary.Success == 0 {
			notes = append(notes, fmt.Sprintf("%d planned action(s) blocked pending explicit confirmation", blocked))
			return StatusBlocked, strings.Join(notes, "; ")
		}
		if blocked > 0 {
			notes = append(notes, fmt.Sprintf("%d blocked action(s) skipped", blocked))
			return StatusPartial, strings.Join(notes, "; ")
		}
		if compareErrors > 0 {
			return StatusPartial, strings.Join(notes, "; ")
		}
		return StatusSuccess, strings.Join(notes, "; ")
	default:
		return StatusFailed, strings.Join(notes, "; ")
	}
}

func (m *Manager) persistRun(planID string, res *RunResult) {
	if m.st == nil || res == nil {
		return
	}
	summaryJSON, err := json.Marshal(res.Summary)
	if err != nil {
		summaryJSON = []byte("{}")
	}
	runAt := res.CompletedAt.UnixMilli()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = m.st.RecordSavedPlanRun(ctx, store.SavedPlanRunRecord{
		PlanID: planID, RunAt: runAt, Status: res.Status, BatchID: res.BatchID,
		Error: res.Error, SummaryJSON: string(summaryJSON),
	})
	cancel()
	if err != nil {
		return
	}
	m.mu.Lock()
	if p, ok := m.plans[planID]; ok {
		p.LastRunAt = runAt
		p.LastStatus = res.Status
		p.LastBatchID = res.BatchID
		p.LastError = res.Error
		p.LastSummary = res.Summary
		m.plans[planID] = p
	}
	m.mu.Unlock()
}
