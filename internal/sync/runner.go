package sonarsync

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

type trigger struct {
	full  bool
	paths map[string]struct{}
}

type retryEntry struct {
	Attempts int
	Next     time.Time
}

type fileTask struct {
	Rel       string
	Abs       string
	Base      string
	Size      int64
	ModTimeNs int64
}

type runner struct {
	m   *Manager
	cfg Config

	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	started  atomic.Bool
	stopOnce sync.Once

	triggerCh chan trigger

	mu                sync.Mutex
	scanning          bool
	unavailableCode   string
	unavailableDetail string

	// Main-goroutine-owned fields.
	active  map[string]bool
	states  map[string]store.SyncFileStateRecord
	retries map[string]*retryEntry
	watcher *configWatcher
}

func newRunner(m *Manager, cfg Config) *runner {
	ctx, cancel := context.WithCancel(m.ctx)
	return &runner{
		m: m, cfg: cfg, ctx: ctx, cancel: cancel, done: make(chan struct{}),
		triggerCh: make(chan trigger, 64),
		active:    map[string]bool{},
		states:    map[string]store.SyncFileStateRecord{},
		retries:   map[string]*retryEntry{},
	}
}

func (r *runner) stop() {
	if r == nil {
		return
	}
	r.stopOnce.Do(func() {
		r.cancel()
		if r.started.Load() {
			<-r.done
		}
	})
}

func (r *runner) trigger(t trigger) {
	if r == nil {
		return
	}
	select {
	case r.triggerCh <- t:
	default:
		select {
		case r.triggerCh <- trigger{full: true}:
		default:
		}
	}
}

func (r *runner) isScanning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.scanning
}

func (r *runner) unavailableState() (string, string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unavailableCode, r.unavailableDetail, r.unavailableCode != ""
}

func (r *runner) setScanning(v bool) {
	r.mu.Lock()
	changed := r.scanning != v
	r.scanning = v
	r.mu.Unlock()
	if changed {
		r.m.notify()
	}
}

func (r *runner) setUnavailable(code, detail string) {
	r.mu.Lock()
	r.unavailableCode = code
	r.unavailableDetail = detail
	r.mu.Unlock()
	r.m.notify()
}

func (r *runner) clearUnavailable() {
	r.mu.Lock()
	changed := r.unavailableCode != ""
	r.unavailableCode = ""
	r.unavailableDetail = ""
	r.mu.Unlock()
	if changed {
		r.m.notify()
	}
}

func (r *runner) markActive(rel string) {
	if r.active[rel] {
		return
	}
	r.active[rel] = true
	r.m.addActive(r.cfg, rel)
}

func (r *runner) unmarkActive(rel string) {
	if !r.active[rel] {
		return
	}
	delete(r.active, rel)
	r.m.removeActive(r.cfg.ID, rel)
}

func (r *runner) clearActive() {
	for rel := range r.active {
		r.m.removeActive(r.cfg.ID, rel)
	}
	r.active = map[string]bool{}
}

func (r *runner) targetSnapshot(dp provider.FileProvider) (name, kind, display string) {
	name = r.cfg.TargetHostName
	kind = r.cfg.TargetKind
	display = r.cfg.TargetDisplayPath
	if dp != nil {
		name = dp.DisplayName()
		kind = dp.Kind()
		display = targetDisplayPath(dp, r.cfg.TargetPath)
	}
	return
}

func (r *runner) run(immediate bool) {
	r.started.Store(true)
	defer close(r.done)
	defer r.clearActive()

	if states, err := r.m.st.ListSyncStates(r.ctx, r.cfg.ID); err == nil {
		for _, st := range states {
			r.states[st.RelPath] = st
			if st.FailureUnread {
				r.m.addUnread(r.cfg.ID, st.RelPath, st.SourcePath)
			}
		}
	}

	now := r.m.now()
	var nextDaily, nextVerify, unavailUntil time.Time
	if r.cfg.Mode == ModeScheduled {
		nextDaily = NextDailyOccurrence(now, r.cfg.DailyTime)
	} else {
		nextVerify = now.Add(r.m.opts.RealtimeVerify)
	}
	if r.cfg.Mode == ModeRealtime {
		r.ensureWatcher()
	}

	if !immediate && r.ctx.Err() == nil {
		var dp provider.FileProvider
		if r.m.reg != nil {
			dp, _ = r.m.reg.Get(r.cfg.TargetHostID)
		}
		if code, detail := r.checkAvailability(dp); code != "" {
			r.setUnavailable(code, detail)
			unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
		}
	}
	if immediate {
		if ok := r.runCycle(nil, true); ok {
			now = r.m.now()
			if r.cfg.Mode == ModeRealtime {
				nextVerify = now.Add(r.m.opts.RealtimeVerify)
			}
			if r.cfg.Enabled && r.cfg.Mode == ModeRealtime {
				r.ensureWatcher()
			}
		} else if r.ctx.Err() == nil {
			unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
		}
	}

	var timer *time.Timer
	for {
		if r.ctx.Err() != nil {
			if timer != nil {
				timer.Stop()
			}
			return
		}
		_, _, unavailable := r.unavailableState()
		now = r.m.now()
		if unavailable && unavailUntil.IsZero() {
			unavailUntil = now.Add(r.m.opts.UnavailableRetry)
		}
		if !unavailable {
			unavailUntil = time.Time{}
		}

		// Process due background work before waiting.
		if unavailable {
			if !now.Before(unavailUntil) {
				if ok := r.runCycle(nil, true); ok {
					now = r.m.now()
					unavailUntil = time.Time{}
					r.afterFullCycle(now, &nextDaily, &nextVerify)
					r.ensureWatcher()
					continue
				}
				unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
				if r.ctx.Err() != nil {
					return
				}
				continue
			}
		} else {
			if r.cfg.Mode == ModeScheduled && !nextDaily.IsZero() && !now.Before(nextDaily) {
				if ok := r.runCycle(nil, true); ok {
					now = r.m.now()
					nextDaily = NextDailyOccurrence(now, r.cfg.DailyTime)
					r.afterFullCycle(now, &nextDaily, &nextVerify)
					r.ensureWatcher()
				} else if r.ctx.Err() == nil {
					unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
					nextDaily = NextDailyOccurrence(r.m.now(), r.cfg.DailyTime)
				}
				continue
			}
			if r.cfg.Mode == ModeRealtime && !nextVerify.IsZero() && !now.Before(nextVerify) {
				if ok := r.runCycle(nil, true); ok {
					now = r.m.now()
					nextVerify = now.Add(r.m.opts.RealtimeVerify)
					r.ensureWatcher()
				} else if r.ctx.Err() == nil {
					unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
				}
				continue
			}
			due := r.dueRetries(now)
			if len(due) > 0 {
				paths := make(map[string]struct{}, len(due))
				for _, rel := range due {
					paths[filepath.Clean(joinRel(r.cfg.SourcePath, rel))] = struct{}{}
				}
				if ok := r.runCycle(paths, false); !ok && r.ctx.Err() == nil {
					unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
				}
				continue
			}
		}

		// Compute earliest timer.
		var dueAt time.Time
		consider := func(t time.Time) {
			if t.IsZero() {
				return
			}
			if dueAt.IsZero() || t.Before(dueAt) {
				dueAt = t
			}
		}
		if unavailable {
			consider(unavailUntil)
		} else {
			if r.cfg.Mode == ModeScheduled {
				consider(nextDaily)
			}
			if r.cfg.Mode == ModeRealtime {
				consider(nextVerify)
			}
			for _, re := range r.retries {
				consider(re.Next)
			}
		}

		var timerC <-chan time.Time
		if !dueAt.IsZero() {
			d := dueAt.Sub(r.m.now())
			if d < 0 {
				d = 0
			}
			if timer == nil {
				timer = time.NewTimer(d)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(d)
			}
			timerC = timer.C
		} else if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timerC = nil
		}

		select {
		case <-r.ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-timerC:
			continue
		case tr := <-r.triggerCh:
			if tr.full {
				if ok := r.runCycle(nil, true); ok {
					now = r.m.now()
					r.afterFullCycle(now, &nextDaily, &nextVerify)
					r.ensureWatcher()
				} else if r.ctx.Err() == nil {
					unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
				}
			} else {
				if unavailable {
					continue
				}
				if len(tr.paths) > 0 {
					if ok := r.runCycle(tr.paths, false); !ok && r.ctx.Err() == nil {
						unavailUntil = r.m.now().Add(r.m.opts.UnavailableRetry)
					}
				}
			}
		}
	}
}

func (r *runner) afterFullCycle(now time.Time, nextDaily, nextVerify *time.Time) {
	if r.cfg.Mode == ModeRealtime {
		*nextVerify = now.Add(r.m.opts.RealtimeVerify)
	} else if nextDaily.IsZero() || !nextDaily.After(now) {
		*nextDaily = NextDailyOccurrence(now, r.cfg.DailyTime)
	}
}

func (r *runner) dueRetries(now time.Time) []string {
	var due []string
	for rel, re := range r.retries {
		if !re.Next.After(now) {
			due = append(due, rel)
		}
	}
	sort.Strings(due)
	return due
}

func (r *runner) retryFailure(rel string) {
	re := r.retries[rel]
	if re == nil {
		re = &retryEntry{}
		r.retries[rel] = re
	}
	delay := RetryDelay(re.Attempts, r.m.opts.RetryDelays)
	re.Next = r.m.now().Add(delay)
	re.Attempts++
}

func (r *runner) ensureWatcher() {
	if r == nil || r.m == nil || r.m.opts.DisableWatchers || r.cfg.Mode != ModeRealtime || !r.cfg.Enabled {
		return
	}
	if r.watcher != nil && !r.watcher.exited() {
		return
	}
	r.watcher = startConfigWatcher(r.ctx, r.cfg, r.m.opts.WatchDebounce, r.triggerCh)
}

func (r *runner) checkAvailability(dp provider.FileProvider) (string, string) {
	info, err := os.Stat(r.cfg.SourcePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return UnavailableSourceMissing, ""
		}
		return UnavailableSourceUnreadable, err.Error()
	}
	if !info.IsDir() {
		return UnavailableSourceMissing, ""
	}
	if _, err := os.ReadDir(r.cfg.SourcePath); err != nil {
		return UnavailableSourceUnreadable, err.Error()
	}
	if dp == nil {
		return UnavailableTargetRemoved, ""
	}
	if !ensureTargetOnline(r.ctx, dp) {
		return UnavailableTargetOffline, dp.DisplayName()
	}
	if !dp.Capabilities().Writable {
		return UnavailableTargetReadOnly, dp.DisplayName()
	}
	if dp.Kind() != "s3" {
		stat := func() (provider.Entry, error) {
			ctx, cancel := context.WithTimeout(r.ctx, 15*time.Second)
			defer cancel()
			return dp.Stat(ctx, r.cfg.TargetPath)
		}
		st, err := stat()
		if err != nil && !dp.Online() && ensureTargetOnline(r.ctx, dp) {
			st, err = stat()
		}
		if err != nil {
			if !dp.Online() {
				return UnavailableTargetOffline, dp.DisplayName()
			}
			if errors.Is(err, os.ErrNotExist) || strings.Contains(strings.ToLower(err.Error()), "not exist") || strings.Contains(strings.ToLower(err.Error()), "not found") {
				return UnavailableTargetRoot, targetDisplayPath(dp, r.cfg.TargetPath)
			}
			return UnavailableTargetError, err.Error()
		}
		if !st.IsDir {
			return UnavailableTargetRoot, targetDisplayPath(dp, r.cfg.TargetPath)
		}
	}
	return "", ""
}

func (r *runner) runCycle(paths map[string]struct{}, full bool) bool {
	if r.ctx.Err() != nil {
		return false
	}
	var dp provider.FileProvider
	if r.m.reg != nil {
		dp, _ = r.m.reg.Get(r.cfg.TargetHostID)
	}
	if code, detail := r.checkAvailability(dp); code != "" {
		r.setScanning(false)
		r.setUnavailable(code, detail)
		r.clearActive()
		return false
	}
	r.clearUnavailable()
	r.setScanning(true)

	var tasks []fileTask
	if full {
		covered := map[string]bool{}
		ts, canceled := r.scanTree(r.cfg.SourcePath, covered, true)
		if canceled || r.ctx.Err() != nil {
			r.setScanning(false)
			r.clearActive()
			return false
		}
		tasks = ts
		r.pruneOutOfScope(covered)
	} else {
		tasks = r.scanPaths(paths)
		if r.ctx.Err() != nil {
			r.setScanning(false)
			r.clearActive()
			return false
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Rel < tasks[j].Rel })

	var selected []fileTask
	for _, t := range tasks {
		if r.ctx.Err() != nil {
			r.setScanning(false)
			r.clearActive()
			return false
		}
		st, has := r.states[t.Rel]
		need, err := r.needsUpload(dp, t, st, has)
		if err != nil && !dp.Online() && ensureTargetOnline(r.ctx, dp) {
			need, err = r.needsUpload(dp, t, st, has)
		}
		if err != nil {
			if !dp.Online() {
				r.setScanning(false)
				r.setUnavailable(UnavailableTargetOffline, dp.DisplayName())
				return false
			}
			// Let the upload attempt surface a concrete file-level error.
			need = true
		}
		if !need {
			delete(r.retries, t.Rel)
			continue
		}
		selected = append(selected, t)
	}
	r.setScanning(false)
	if len(selected) == 0 {
		return true
	}
	for _, t := range selected {
		r.markActive(t.Rel)
	}
	r.m.notify()

	targetName, targetKind, targetDisplay := r.targetSnapshot(dp)
	for _, t := range selected {
		if r.ctx.Err() != nil {
			break
		}
		out, err := r.applyFile(r.ctx, dp, t)
		if err != nil {
			if r.ctx.Err() != nil {
				r.unmarkActive(t.Rel)
				break
			}
			if isConfigLevelError(err, dp) {
				r.clearActive()
				if dp != nil && !dp.Online() {
					r.setUnavailable(UnavailableTargetOffline, dp.DisplayName())
				} else {
					r.setUnavailable(UnavailableTargetError, err.Error())
				}
				return false
			}
			nowMs := r.m.now().UnixMilli()
			stRec := r.states[t.Rel]
			stRec.ConfigID = r.cfg.ID
			stRec.RelPath = t.Rel
			stRec.SourcePath = t.Abs
			stRec.LastStatus = store.SyncStatusFailed
			stRec.LastAttemptAt = nowMs
			stRec.LastError = err.Error()
			hist := store.SyncHistoryRecord{
				ConfigID: r.cfg.ID, SourcePath: t.Abs, RelPath: t.Rel, FileName: t.Base,
				TargetHostID: string(r.cfg.TargetHostID), TargetHostName: targetName,
				TargetKind: targetKind, TargetDisplayPath: targetDisplay,
				Status: store.SyncStatusFailed, Error: err.Error(), CompletedAt: nowMs,
			}
			unread, dbErr := r.m.st.RecordSyncFailure(r.ctx, stRec, hist)
			if dbErr != nil {
				if r.ctx.Err() != nil {
					r.unmarkActive(t.Rel)
					break
				}
				unread = stRec.FailureUnread
			}
			stRec.FailureEvent = true
			stRec.FailureUnread = unread
			r.states[t.Rel] = stRec
			if unread {
				r.m.addUnread(r.cfg.ID, t.Rel, t.Abs)
			}
			r.retryFailure(t.Rel)
			r.unmarkActive(t.Rel)
			r.m.notify()
			continue
		}

		nowMs := r.m.now().UnixMilli()
		stRec := r.states[t.Rel]
		stRec.ConfigID = r.cfg.ID
		stRec.RelPath = t.Rel
		stRec.SourcePath = t.Abs
		stRec.LastStatus = store.SyncStatusSuccess
		stRec.LastError = ""
		stRec.LastAttemptAt = nowMs
		stRec.LastSuccessAt = nowMs
		stRec.SourceSize = out.SourceSize
		stRec.SourceMtimeNs = out.SourceMtimeNs
		stRec.TargetSize = out.Target.Size
		stRec.TargetMtimeNs = out.Target.ModTime.UnixNano()
		stRec.FailureEvent = false
		stRec.FailureUnread = false
		hist := store.SyncHistoryRecord{
			ConfigID: r.cfg.ID, SourcePath: t.Abs, RelPath: t.Rel, FileName: t.Base,
			TargetHostID: string(r.cfg.TargetHostID), TargetHostName: targetName,
			TargetKind: targetKind, TargetDisplayPath: targetDisplay,
			Status: store.SyncStatusSuccess, CompletedAt: nowMs,
		}
		dbErr := r.m.st.RecordSyncSuccess(r.ctx, stRec, hist)
		if dbErr != nil {
			if r.ctx.Err() != nil {
				r.unmarkActive(t.Rel)
				break
			}
		}
		r.states[t.Rel] = stRec
		r.m.removeUnread(r.cfg.ID, t.Rel)
		delete(r.retries, t.Rel)
		r.unmarkActive(t.Rel)
		r.m.notify()
	}
	r.clearActive()
	return true
}

type uploadOutcome struct {
	SourceSize    int64
	SourceMtimeNs int64
	Target        provider.Entry
}

func (r *runner) needsUpload(dp provider.FileProvider, t fileTask, st store.SyncFileStateRecord, has bool) (bool, error) {
	if !has || st.LastSuccessAt == 0 {
		return true, nil
	}
	if t.Size != st.SourceSize || t.ModTimeNs != st.SourceMtimeNs {
		return true, nil
	}
	tp, err := targetPathFor(dp, r.cfg.TargetPath, t.Rel)
	if err != nil {
		return true, err
	}
	ctx, cancel := context.WithTimeout(r.ctx, 15*time.Second)
	ent, err := dp.Stat(ctx, tp)
	cancel()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || isNotExistError(err) {
			return true, nil
		}
		return false, err
	}
	if ent.IsDir {
		return true, nil
	}
	if ent.Size != st.TargetSize {
		return true, nil
	}
	if st.TargetMtimeNs != 0 && ent.ModTime.UnixNano() != st.TargetMtimeNs {
		return true, nil
	}
	return false, nil
}

func isNotExistError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "not exist") || strings.Contains(s, "no such file") || strings.Contains(s, "not found") ||
		strings.Contains(s, "cannot find the file") || strings.Contains(s, "cannot find the path") || strings.Contains(s, "system cannot find")
}

// scanTree walks startAbs and returns matched regular files. covered receives
// every matched relative path. checkSourceRoot marks walk errors at the source
// root as cancellation (availability handled by checkAvailability).
func (r *runner) scanTree(startAbs string, covered map[string]bool, checkSourceRoot bool) ([]fileTask, bool) {
	startAbs = filepath.Clean(startAbs)
	var tasks []fileTask
	root := filepath.Clean(r.cfg.SourcePath)
	canceled := false
	_ = filepath.WalkDir(startAbs, func(p string, d fs.DirEntry, err error) error {
		if r.ctx.Err() != nil {
			canceled = true
			return r.ctx.Err()
		}
		if err != nil {
			if p == startAbs && checkSourceRoot {
				// Root read error; caller handles unavailability next cycle.
				if p == root {
					canceled = false
				}
				return nil
			}
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if p == startAbs && startAbs == root {
			return nil
		}
		relOS, relErr := filepath.Rel(root, p)
		if relErr != nil || relOS == "." || strings.HasPrefix(relOS, "..") {
			if d.IsDir() && p != startAbs {
				return filepath.SkipDir
			}
			return nil
		}
		rel := filepath.ToSlash(relOS)
		base := d.Name()
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != startAbs && r.cfg.IgnoredDir(rel, base) {
				return filepath.SkipDir
			}
			if p == startAbs && startAbs != root && r.cfg.IgnoredDir(rel, base) {
				return filepath.SkipDir
			}
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		if !r.cfg.Matches(rel, base, info.Size()) {
			return nil
		}
		if covered != nil {
			covered[rel] = true
		}
		tasks = append(tasks, fileTask{Rel: rel, Abs: filepath.Clean(p), Base: base, Size: info.Size(), ModTimeNs: info.ModTime().UnixNano()})
		return nil
	})
	return tasks, canceled
}

func (r *runner) scanPaths(paths map[string]struct{}) []fileTask {
	var tasks []fileTask
	seen := map[string]bool{}
	for raw := range paths {
		if r.ctx.Err() != nil {
			return tasks
		}
		clean := filepath.Clean(raw)
		rel, ok := absToRel(r.cfg.SourcePath, clean)
		if !ok {
			continue
		}
		info, err := os.Lstat(clean)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				r.pruneMissingPrefix(rel)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if info.IsDir() {
			localCovered := map[string]bool{}
			ts, _ := r.scanTree(clean, localCovered, false)
			r.pruneStatesUnderPrefix(rel, localCovered)
			for _, t := range ts {
				if !seen[t.Rel] {
					seen[t.Rel] = true
					tasks = append(tasks, t)
				}
			}
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		base := filepath.Base(clean)
		if !r.cfg.Matches(rel, base, info.Size()) {
			r.pruneStateIncident(rel)
			continue
		}
		if !seen[rel] {
			seen[rel] = true
			tasks = append(tasks, fileTask{Rel: rel, Abs: clean, Base: base, Size: info.Size(), ModTimeNs: info.ModTime().UnixNano()})
		}
	}
	return tasks
}

func (r *runner) clearIncidentCached(rel string) {
	st, ok := r.states[rel]
	if !ok {
		delete(r.retries, rel)
		r.m.removeUnread(r.cfg.ID, rel)
		return
	}
	if st.FailureEvent || st.FailureUnread {
		st.FailureEvent = false
		st.FailureUnread = false
		r.states[rel] = st
		_ = r.m.st.ClearSyncStateIncidents(r.ctx, r.cfg.ID, []string{rel})
	}
	delete(r.retries, rel)
	r.m.removeUnread(r.cfg.ID, rel)
	r.m.removeUnreadBySource(r.cfg.ID, st.SourcePath)
}

func (r *runner) pruneMissingPrefix(rel string) {
	var rels []string
	for srel := range r.states {
		if srel == rel || strings.HasPrefix(srel, rel+"/") {
			rels = append(rels, srel)
		}
	}
	for srel := range r.retries {
		if srel == rel || strings.HasPrefix(srel, rel+"/") {
			if !containsString(rels, srel) {
				rels = append(rels, srel)
			}
		}
	}
	for _, srel := range rels {
		r.clearIncidentCached(srel)
	}
}

func (r *runner) pruneStatesUnderPrefix(prefix string, covered map[string]bool) {
	for srel := range r.states {
		if srel != prefix && !strings.HasPrefix(srel, prefix+"/") {
			continue
		}
		if !covered[srel] {
			r.clearIncidentCached(srel)
		}
	}
	for srel := range r.retries {
		if (srel == prefix || strings.HasPrefix(srel, prefix+"/")) && !covered[srel] {
			delete(r.retries, srel)
		}
	}
}

func (r *runner) pruneStateIncident(rel string) {
	r.clearIncidentCached(rel)
}

func (r *runner) pruneOutOfScope(covered map[string]bool) {
	var clear []string
	for rel := range r.states {
		if covered[rel] {
			continue
		}
		st := r.states[rel]
		if st.FailureEvent || st.FailureUnread {
			clear = append(clear, rel)
			st.FailureEvent = false
			st.FailureUnread = false
			r.states[rel] = st
		}
		r.m.removeUnread(r.cfg.ID, rel)
		r.m.removeUnreadBySource(r.cfg.ID, st.SourcePath)
	}
	for rel := range r.retries {
		if !covered[rel] {
			delete(r.retries, rel)
		}
	}
	if len(clear) > 0 && r.ctx.Err() == nil {
		_ = r.m.st.ClearSyncStateIncidents(r.ctx, r.cfg.ID, clear)
	}
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func isConfigLevelError(err error, dp provider.FileProvider) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if dp != nil && !dp.Online() {
		return true
	}
	s := strings.ToLower(err.Error())
	for _, needle := range []string{
		"no space left on device", "disk full", "quota exceeded", "read-only file system",
		"storage full", "insufficient storage",
	} {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}
