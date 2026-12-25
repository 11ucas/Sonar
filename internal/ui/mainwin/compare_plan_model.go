package mainwin

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
)

const (
	comparePlanStepSetup   = "setup"
	comparePlanStepResults = "results"
	comparePlanStepPlan    = "plan"
	comparePlanStepResult  = "result"
)

// comparePlanSide is one editable endpoint of the Compare & Plan modal.
type comparePlanSide struct {
	HostID provider.HostID
	Path   string
}

// comparePlanState holds all transient Compare & Plan UI state on App.
type comparePlanState struct {
	Open  bool
	Step  string
	Left  comparePlanSide
	Right comparePlanSide

	Hash bool

	Hosts    []engine.HostDevice
	HostsErr string

	LeftErr    string
	RightErr   string
	CompareErr string
	Busy       bool
	Cancel     context.CancelFunc
	Gen        uint64

	Result          *compare.Result
	CategoryFilter  compare.Category
	NameFilter      string
	SelectedCompare map[string]bool

	Direction      apply.Direction
	DeleteExtras   bool
	AllowWeak      bool
	AllowConflicts bool
	ConfirmAllow   string // "weak" | "conflicts" | ""

	Plan         *apply.Plan
	PlanSelected map[string]bool
	PlanErr      string
	SaveNotice   string

	ExecBusy   bool
	ExecResult *apply.Result
	ExecErr    string

	SelectOpen map[string]*bool
}

var comparePlanCategoryOrder = []compare.Category{
	compare.LeftOnly,
	compare.RightOnly,
	compare.TypeMismatch,
	compare.ModifiedStrong,
	compare.ModifiedWeak,
	compare.Conflict,
	compare.Identical,
	compare.IdenticalWeak,
}

func comparePlanCategoryLabelKey(cat compare.Category) string {
	switch cat {
	case compare.Identical:
		return "compare_plan.cat_identical"
	case compare.IdenticalWeak:
		return "compare_plan.cat_identical_weak"
	case compare.LeftOnly:
		return "compare_plan.cat_left_only"
	case compare.RightOnly:
		return "compare_plan.cat_right_only"
	case compare.TypeMismatch:
		return "compare_plan.cat_type_mismatch"
	case compare.ModifiedStrong:
		return "compare_plan.cat_modified_strong"
	case compare.ModifiedWeak:
		return "compare_plan.cat_modified_weak"
	case compare.Conflict:
		return "compare_plan.cat_conflict"
	default:
		return ""
	}
}

func comparePlanCategoryCount(s compare.Summary, cat compare.Category) int {
	switch cat {
	case compare.Identical:
		return s.Identical
	case compare.IdenticalWeak:
		return s.IdenticalWeak
	case compare.LeftOnly:
		return s.LeftOnly
	case compare.RightOnly:
		return s.RightOnly
	case compare.TypeMismatch:
		return s.TypeMismatch
	case compare.ModifiedStrong:
		return s.ModifiedStrong
	case compare.ModifiedWeak:
		return s.ModifiedWeak
	case compare.Conflict:
		return s.Conflict
	default:
		return s.Total
	}
}

// comparePlanVisibleItems filters result items by category and case-insensitive
// relative path substring.
func comparePlanVisibleItems(result *compare.Result, category compare.Category, query string) []compare.Item {
	if result == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]compare.Item, 0, len(result.Items))
	for _, item := range result.Items {
		if category != "" && item.Category != category {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(item.RelPath), q) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func comparePlanDefaultSelection(result *compare.Result) map[string]bool {
	selected := make(map[string]bool)
	if result == nil {
		return selected
	}
	for _, item := range result.Items {
		if item.Category == compare.Identical || item.Category == compare.IdenticalWeak {
			continue
		}
		selected[item.RelPath] = true
	}
	return selected
}

func comparePlanActionExecutable(act apply.Action) bool {
	if act.Disabled || act.Blocked {
		return false
	}
	return act.Kind == apply.ActionCopy || act.Kind == apply.ActionDelete
}

func comparePlanBlockedReasonKey(act apply.Action) string {
	if act.Kind == apply.ActionSkip && strings.Contains(strings.ToLower(act.BlockReason), "type mismatch") {
		return "compare_plan.plan.block_type_mismatch"
	}
	if act.Conflict && act.Weak {
		return "compare_plan.plan.block_conflict_weak"
	}
	if act.Conflict {
		return "compare_plan.plan.block_conflict"
	}
	if act.Weak {
		return "compare_plan.plan.block_weak"
	}
	return ""
}

// comparePlanFailedActionCount counts terminal actions that can be retried.
func comparePlanFailedActionCount(res *apply.Result) int {
	if res == nil {
		return 0
	}
	n := 0
	for _, r := range res.Actions {
		if r.Status == apply.StatusFailed || r.Status == apply.StatusCanceled {
			n++
		}
	}
	return n
}

// comparePlanRetryPlan builds a plan containing only failed/canceled actions
// from a previous apply result.
func comparePlanRetryPlan(res *apply.Result, base *apply.Plan) *apply.Plan {
	if res == nil {
		return nil
	}
	plan := &apply.Plan{Direction: res.Direction}
	if base != nil {
		plan.Left = base.Left
		plan.Right = base.Right
	}
	for _, r := range res.Actions {
		if r.Status != apply.StatusFailed && r.Status != apply.StatusCanceled {
			continue
		}
		act := r.Action
		act.Disabled = false
		plan.Actions = append(plan.Actions, act)
	}
	if len(plan.Actions) == 0 {
		return nil
	}
	plan.Summary.Total = len(plan.Actions)
	for _, act := range plan.Actions {
		if act.Blocked {
			plan.Summary.Blocked++
		}
		if act.Weak {
			plan.Summary.Weak++
		}
		if act.Conflict {
			plan.Summary.Conflict++
		}
		switch act.Kind {
		case apply.ActionCopy:
			plan.Summary.Copy++
		case apply.ActionDelete:
			plan.Summary.Delete++
		default:
			plan.Summary.Skip++
		}
	}
	return plan
}

func comparePlanSideEqual(a, b comparePlanSide) bool {
	if a.HostID != b.HostID {
		return false
	}
	pa := strings.TrimSpace(a.Path)
	pb := strings.TrimSpace(b.Path)
	if a.HostID == provider.LocalHostID {
		return filepath.Clean(pa) == filepath.Clean(pb)
	}
	norm := func(p string) string {
		p = strings.ReplaceAll(p, "\\", "/")
		p = strings.TrimSpace(p)
		if p == "" {
			return ""
		}
		return strings.TrimRight(p, "/")
	}
	return norm(pa) == norm(pb)
}

func comparePlanPathAbs(hostID provider.HostID, p string) bool {
	p = strings.TrimSpace(p)
	if p == "" {
		return false
	}
	if hostID == provider.LocalHostID {
		return filepath.IsAbs(p)
	}
	if strings.HasPrefix(p, "/") {
		return true
	}
	// Remote Windows drive paths such as C:\folder.
	if len(p) >= 3 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) && p[1] == ':' &&
		(p[2] == '\\' || p[2] == '/') {
		return true
	}
	return false
}

func (a *App) defaultComparePlanSides() (comparePlanSide, comparePlanSide) {
	left := comparePlanSide{HostID: provider.LocalHostID, Path: a.homeDir}
	if t := a.curTab(); t != nil && t.CategoryID == "" && !t.trashView() {
		left = comparePlanSide{HostID: t.HostID, Path: t.Dir}
	}
	right := left

	// Prefer another visible pane's active tab.
	if a.dirRoot != nil {
		found := false
		a.dirRoot.walkPanes(func(p *DirPane) {
			if found {
				return
			}
			tab := p.activeTab()
			if tab == nil || tab == a.curTab() || tab.CategoryID != "" || tab.trashView() {
				return
			}
			cand := comparePlanSide{HostID: tab.HostID, Path: tab.Dir}
			if cand.Path != "" && !comparePlanSideEqual(cand, left) {
				right = cand
				found = true
			}
		})
		if found {
			return left, right
		}
	}

	// Then another tab in the same or other pane.
	cur := a.curTab()
	for _, tab := range a.allTabs() {
		if tab == nil || tab == cur || tab.CategoryID != "" || tab.trashView() || tab.Dir == "" {
			continue
		}
		cand := comparePlanSide{HostID: tab.HostID, Path: tab.Dir}
		if !comparePlanSideEqual(cand, left) {
			right = cand
			return left, right
		}
	}

	// Then the folder of the most recently opened local file.
	if a.eng != nil && a.eng.Store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		records, err := a.eng.Store.ListRecentOpens(ctx, string(provider.LocalHostID), time.Now().Add(-7*24*time.Hour), 8)
		cancel()
		if err == nil {
			for _, rec := range records {
				if strings.TrimSpace(rec.Path) == "" {
					continue
				}
				dir := filepath.Dir(rec.Path)
				cand := comparePlanSide{HostID: provider.LocalHostID, Path: dir}
				if !comparePlanSideEqual(cand, left) {
					right = cand
					return left, right
				}
			}
		}
	}

	// Finally fall back to the home folder when it differs from the active pane.
	if a.homeDir != "" {
		cand := comparePlanSide{HostID: provider.LocalHostID, Path: a.homeDir}
		if !comparePlanSideEqual(cand, left) {
			right = cand
		}
	}
	return left, right
}

func (a *App) loadComparePlanHosts() {
	st := &a.comparePlan
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var list []engine.HostDevice
	var err error
	if a.eng != nil {
		list, err = a.eng.ListHostDevices(ctx)
	}
	seen := make(map[provider.HostID]bool, len(list))
	for _, h := range list {
		seen[h.ID] = true
	}
	if a.eng != nil && a.eng.Registry != nil {
		for _, info := range a.eng.Registry.Hosts() {
			if seen[info.ID] {
				continue
			}
			list = append(list, engine.HostDevice{
				ID:       info.ID,
				Name:     info.Name,
				Kind:     info.Kind,
				Badge:    info.Badge,
				HomeDir:  info.HomeDir,
				Online:   info.Online,
				Editable: info.ID != provider.LocalHostID,
				Location: info.Name,
				Path:     info.Path,
			})
			seen[info.ID] = true
		}
	}
	if !seen[provider.LocalHostID] {
		list = append([]engine.HostDevice{{
			ID:       provider.LocalHostID,
			Name:     a.t("compare_plan.local_device"),
			Kind:     "local",
			Online:   true,
			HomeDir:  a.homeDir,
			Location: a.homeDir,
		}}, list...)
	}
	st.Hosts = list
	if err != nil && len(list) == 0 {
		st.HostsErr = a.tf("compare_plan.err_generic", err.Error())
	} else {
		st.HostsErr = ""
	}
}

func (a *App) OpenComparePlan() {
	a.openComparePlanWithTarget(provider.HostID(""), "", false)
}

// OpenComparePlanForFolder opens Compare & Plan with the right side preset to
// the given folder.
func (a *App) OpenComparePlanForFolder(hostID provider.HostID, path string) {
	a.openComparePlanWithTarget(hostID, path, true)
}

func (a *App) openComparePlanWithTarget(targetHost provider.HostID, targetPath string, hasTarget bool) {
	if a == nil {
		return
	}
	a.markWindowInteracted()
	if a.comparePlan.Cancel != nil {
		a.comparePlan.Cancel()
	}
	gen := a.comparePlan.Gen + 1
	a.comparePlan = comparePlanState{
		Open:       true,
		Step:       comparePlanStepSetup,
		Hash:       true,
		Direction:  apply.LeftToRight,
		Gen:        gen,
		SelectOpen: map[string]*bool{},
	}
	a.loadComparePlanHosts()
	left, right := a.defaultComparePlanSides()
	a.comparePlan.Left = left
	if hasTarget {
		a.comparePlan.Right = comparePlanSide{HostID: targetHost, Path: strings.TrimSpace(targetPath)}
	} else {
		a.comparePlan.Right = right
	}
}

func (a *App) closeComparePlan() {
	if a.comparePlan.Cancel != nil {
		a.comparePlan.Cancel()
	}
	a.comparePlan.Open = false
	a.comparePlan.Busy = false
	a.comparePlan.ExecBusy = false
	a.comparePlan.Cancel = nil
	a.comparePlan.Gen++
	a.comparePlan.ConfirmAllow = ""
}

func (a *App) comparePlanHostByID(id provider.HostID) (engine.HostDevice, bool) {
	for _, h := range a.comparePlan.Hosts {
		if h.ID == id {
			return h, true
		}
	}
	return engine.HostDevice{}, false
}

func (a *App) comparePlanHostName(id provider.HostID) string {
	if id == "" {
		return ""
	}
	if h, ok := a.comparePlanHostByID(id); ok {
		if strings.TrimSpace(h.Name) != "" {
			return h.Name
		}
	}
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(id); ok && p != nil {
			if name := strings.TrimSpace(p.DisplayName()); name != "" {
				return name
			}
		}
	}
	return string(id)
}

func (a *App) comparePlanHostLabel(id provider.HostID) string {
	label := a.comparePlanHostName(id)
	h, ok := a.comparePlanHostByID(id)
	if !ok {
		if a.eng != nil && a.eng.Registry != nil {
			if _, found := a.eng.Registry.Get(id); !found {
				label = a.tf("compare_plan.host_missing_label", label)
			}
		}
		return label
	}
	if h.Badge != "" {
		label += " (" + h.Badge + ")"
	}
	if !h.Online {
		label += " · " + a.t("compare_plan.offline_suffix")
	}
	return label
}

func (a *App) comparePlanHostOptions(current provider.HostID) []syncSelectOption {
	st := &a.comparePlan
	opts := make([]syncSelectOption, 0, len(st.Hosts)+1)
	found := false
	for _, h := range st.Hosts {
		opts = append(opts, syncSelectOption{Value: string(h.ID), Label: a.comparePlanHostLabel(h.ID)})
		if h.ID == current {
			found = true
		}
	}
	if current != "" && !found {
		opts = append(opts, syncSelectOption{Value: string(current), Label: a.comparePlanHostLabel(current)})
	}
	return opts
}

func (a *App) comparePlanSetHost(side int, hostID provider.HostID) {
	st := &a.comparePlan
	var target *comparePlanSide
	if side == 0 {
		target = &st.Left
		st.LeftErr = ""
	} else {
		target = &st.Right
		st.RightErr = ""
	}
	if target.HostID == hostID {
		return
	}
	target.HostID = hostID
	home := ""
	if a.eng != nil && a.eng.Registry != nil {
		if p, ok := a.eng.Registry.Get(hostID); ok && p != nil {
			home = p.HomeDir()
		}
	}
	if home == "" {
		if h, ok := a.comparePlanHostByID(hostID); ok {
			home = h.HomeDir
		}
	}
	target.Path = home
	a.comparePlanResetDerived()
}

func (a *App) comparePlanResetDerived() {
	st := &a.comparePlan
	st.Result = nil
	st.CategoryFilter = ""
	st.NameFilter = ""
	st.SelectedCompare = nil
	st.Plan = nil
	st.PlanSelected = nil
	st.PlanErr = ""
	st.SaveNotice = ""
	st.ExecResult = nil
	st.ExecErr = ""
	st.ConfirmAllow = ""
	st.Step = comparePlanStepSetup
}

func (a *App) SwapComparePlanSides() {
	st := &a.comparePlan
	if st.Cancel != nil {
		st.Cancel()
	}
	st.Gen++
	st.Busy = false
	st.ExecBusy = false
	st.Cancel = nil
	st.Left, st.Right = st.Right, st.Left
	st.LeftErr, st.RightErr = "", ""
	st.CompareErr = ""
	a.comparePlanResetDerived()
}

func (a *App) validateComparePlanSide(side comparePlanSide) string {
	path := strings.TrimSpace(side.Path)
	if side.HostID == "" {
		return a.t("compare_plan.err_host_required")
	}
	if path == "" {
		return a.t("compare_plan.err_path_required")
	}
	if a.eng == nil || a.eng.Registry == nil {
		return a.t("compare_plan.err_no_engine")
	}
	p, ok := a.eng.Registry.Get(side.HostID)
	if !ok || p == nil {
		return a.t("compare_plan.err_provider_missing")
	}
	if !p.Online() {
		return a.t("compare_plan.err_offline")
	}
	if !p.Capabilities().Readable {
		return a.t("compare_plan.err_not_readable")
	}
	if !comparePlanPathAbs(side.HostID, path) {
		return a.t("compare_plan.err_path_absolute")
	}
	return ""
}

func (a *App) validateComparePlanForm() bool {
	st := &a.comparePlan
	st.LeftErr = a.validateComparePlanSide(st.Left)
	st.RightErr = a.validateComparePlanSide(st.Right)
	if st.LeftErr == "" && st.RightErr == "" && comparePlanSideEqual(st.Left, st.Right) {
		st.RightErr = a.t("compare_plan.err_same_side")
	}
	return st.LeftErr == "" && st.RightErr == ""
}

func (a *App) comparePlanErrText(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, context.Canceled):
		return a.t("compare_plan.err_canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return a.t("compare_plan.err_timeout")
	case errors.Is(err, provider.ErrHostOffline):
		return a.t("compare_plan.err_offline")
	case errors.Is(err, provider.ErrHostAccessDenied):
		return a.t("compare_plan.err_access_denied")
	case errors.Is(err, provider.ErrReadOnly):
		return a.t("compare_plan.err_read_only")
	case errors.Is(err, provider.ErrUnsupported):
		return a.t("compare_plan.err_unsupported")
	case errors.Is(err, os.ErrPermission), errors.Is(err, fs.ErrPermission):
		return a.t("compare_plan.err_permission")
	case errors.Is(err, os.ErrNotExist), errors.Is(err, fs.ErrNotExist):
		return a.t("compare_plan.err_not_found")
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "provider host") && strings.Contains(msg, "not found"),
		strings.Contains(msg, "no provider resolver"),
		strings.Contains(msg, "resolved to nil provider"):
		return a.t("compare_plan.err_provider_missing")
	case strings.Contains(msg, "offline"), strings.Contains(msg, "not connected"):
		return a.t("compare_plan.err_offline")
	case strings.Contains(msg, "authorization failed"), strings.Contains(msg, "access denied"),
		strings.Contains(msg, "permission denied"):
		return a.t("compare_plan.err_permission")
	case strings.Contains(msg, "no such file"), strings.Contains(msg, "does not exist"),
		strings.Contains(msg, "not exist"):
		return a.t("compare_plan.err_not_found")
	case strings.Contains(msg, "context canceled"):
		return a.t("compare_plan.err_canceled")
	case strings.Contains(msg, "deadline exceeded"):
		return a.t("compare_plan.err_timeout")
	case errors.Is(err, apply.ErrRecorderRequired):
		return a.t("compare_plan.err_recorder")
	}
	return a.tf("compare_plan.err_generic", err.Error())
}

func (a *App) comparePlanRunAsync(fn func()) {
	if a.comparePlanAsyncFn != nil {
		a.comparePlanAsyncFn(fn)
		return
	}
	go fn()
}

func (a *App) comparePlanOnUI(fn func()) {
	if a.win != nil {
		a.win.Update(func() {
			fn()
			if a.win != nil {
				a.win.Invalidate()
			}
		})
		return
	}
	fn()
}

func (a *App) startComparePlan() {
	st := &a.comparePlan
	if st.Busy || a.eng == nil || a.eng.Registry == nil {
		if a.eng == nil || a.eng.Registry == nil {
			st.CompareErr = a.t("compare_plan.err_no_engine")
		}
		return
	}
	if !a.validateComparePlanForm() {
		st.CompareErr = ""
		return
	}
	if st.Cancel != nil {
		st.Cancel()
	}
	st.Gen++
	gen := st.Gen
	ctx, cancel := context.WithCancel(context.Background())
	st.Cancel = cancel
	st.Busy = true
	st.CompareErr = ""
	st.ExecErr = ""
	st.PlanErr = ""
	st.Result = nil
	st.Plan = nil
	st.PlanSelected = nil
	st.ExecResult = nil
	st.ConfirmAllow = ""

	left := comparePlanSide{HostID: st.Left.HostID, Path: strings.TrimSpace(st.Left.Path)}
	right := comparePlanSide{HostID: st.Right.HostID, Path: strings.TrimSpace(st.Right.Path)}
	opts := compare.DefaultOptions()
	opts.Hash = st.Hash
	resolver := compare.FromRegistry(a.eng.Registry)

	a.comparePlanRunAsync(func() {
		res, err := compare.Compare(ctx, resolver,
			compare.Side{HostID: left.HostID, Path: left.Path},
			compare.Side{HostID: right.HostID, Path: right.Path}, opts)
		a.comparePlanOnUI(func() {
			if gen != st.Gen {
				return
			}
			st.Busy = false
			st.Cancel = nil
			if err != nil {
				st.CompareErr = a.comparePlanErrText(err)
				return
			}
			st.CompareErr = ""
			st.Result = res
			st.Step = comparePlanStepResults
			st.CategoryFilter = ""
			st.NameFilter = ""
			st.SelectedCompare = comparePlanDefaultSelection(res)
			st.Plan = nil
			st.PlanSelected = nil
			st.ExecResult = nil
			st.ExecErr = ""
		})
	})
}

func (a *App) cancelComparePlanCompare() {
	st := &a.comparePlan
	if !st.Busy {
		return
	}
	if st.Cancel != nil {
		st.Cancel()
		st.Cancel = nil
	}
	st.Gen++
	st.Busy = false
	st.CompareErr = a.t("compare_plan.err_canceled")
}

func (a *App) comparePlanToggleItem(rel string, selected bool) {
	st := &a.comparePlan
	if st.SelectedCompare == nil {
		st.SelectedCompare = map[string]bool{}
	}
	if selected {
		st.SelectedCompare[rel] = true
	} else {
		delete(st.SelectedCompare, rel)
	}
}

func (a *App) comparePlanSelectVisible(selected bool) {
	st := &a.comparePlan
	if st.Result == nil {
		return
	}
	if st.SelectedCompare == nil {
		st.SelectedCompare = map[string]bool{}
	}
	for _, item := range comparePlanVisibleItems(st.Result, st.CategoryFilter, st.NameFilter) {
		if selected {
			st.SelectedCompare[item.RelPath] = true
		} else {
			delete(st.SelectedCompare, item.RelPath)
		}
	}
}

func (a *App) comparePlanSelectedItemCount() int {
	st := &a.comparePlan
	if st.Result == nil {
		return 0
	}
	n := 0
	for _, item := range st.Result.Items {
		if st.SelectedCompare[item.RelPath] {
			n++
		}
	}
	return n
}

func (a *App) comparePlanBuildPlan(setStep bool) {
	st := &a.comparePlan
	st.PlanErr = ""
	if st.Result == nil {
		st.PlanErr = a.t("compare_plan.err_no_result")
		return
	}
	items := make([]compare.Item, 0, len(st.Result.Items))
	for _, item := range st.Result.Items {
		if st.SelectedCompare[item.RelPath] {
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		st.PlanErr = a.t("compare_plan.err_no_selection")
		return
	}
	filtered := *st.Result
	filtered.Items = items
	filtered.Summary = compare.Summary{Total: len(items)}
	for _, item := range items {
		switch item.Category {
		case compare.Identical:
			filtered.Summary.Identical++
		case compare.IdenticalWeak:
			filtered.Summary.IdenticalWeak++
		case compare.LeftOnly:
			filtered.Summary.LeftOnly++
		case compare.RightOnly:
			filtered.Summary.RightOnly++
		case compare.TypeMismatch:
			filtered.Summary.TypeMismatch++
		case compare.ModifiedStrong:
			filtered.Summary.ModifiedStrong++
		case compare.ModifiedWeak:
			filtered.Summary.ModifiedWeak++
		case compare.Conflict:
			filtered.Summary.Conflict++
		}
	}
	plan, err := apply.BuildPlan(&filtered, st.Direction, apply.PlanOptions{
		DeleteExtras:   st.DeleteExtras,
		AllowWeak:      st.AllowWeak,
		AllowConflicts: st.AllowConflicts,
	})
	if err != nil {
		st.PlanErr = a.tf("compare_plan.err_generic", err.Error())
		return
	}
	st.Plan = plan
	st.PlanSelected = make(map[string]bool)
	for _, act := range plan.Actions {
		if comparePlanActionExecutable(act) {
			st.PlanSelected[act.ID] = true
		}
	}
	if setStep {
		st.Step = comparePlanStepPlan
		st.ConfirmAllow = ""
		st.ExecResult = nil
		st.ExecErr = ""
	}
}

func (a *App) comparePlanGeneratePlan() {
	a.comparePlanBuildPlan(true)
}

func (a *App) comparePlanRebuildPlan() {
	if a.comparePlan.Result == nil {
		return
	}
	if len(a.comparePlan.SelectedCompare) == 0 {
		a.comparePlan.PlanErr = a.t("compare_plan.err_no_selection")
		return
	}
	a.comparePlanBuildPlan(false)
}

func (a *App) comparePlanSetDirection(dir apply.Direction) {
	if !dir.Valid() {
		return
	}
	st := &a.comparePlan
	if st.Direction == dir {
		return
	}
	st.Direction = dir
	st.ExecResult = nil
	st.ExecErr = ""
	a.comparePlanRebuildPlan()
}

func (a *App) comparePlanRequestAllow(kind string) {
	st := &a.comparePlan
	switch kind {
	case "weak":
		if st.AllowWeak {
			st.AllowWeak = false
			st.ConfirmAllow = ""
			st.ExecResult = nil
			st.ExecErr = ""
			a.comparePlanRebuildPlan()
			return
		}
		st.ConfirmAllow = "weak"
	case "conflicts":
		if st.AllowConflicts {
			st.AllowConflicts = false
			st.ConfirmAllow = ""
			st.ExecResult = nil
			st.ExecErr = ""
			a.comparePlanRebuildPlan()
			return
		}
		st.ConfirmAllow = "conflicts"
	}
}

func (a *App) comparePlanConfirmAllow(confirm bool) {
	st := &a.comparePlan
	kind := st.ConfirmAllow
	st.ConfirmAllow = ""
	if !confirm || kind == "" {
		return
	}
	switch kind {
	case "weak":
		st.AllowWeak = true
	case "conflicts":
		st.AllowConflicts = true
	}
	st.ExecResult = nil
	st.ExecErr = ""
	a.comparePlanRebuildPlan()
}

func (a *App) comparePlanAllowCandidateCount(kind string) int {
	st := &a.comparePlan
	if st.Plan == nil {
		return 0
	}
	n := 0
	for _, act := range st.Plan.Actions {
		if act.Kind != apply.ActionCopy && act.Kind != apply.ActionDelete {
			continue
		}
		if kind == "weak" && act.Weak {
			n++
		}
		if kind == "conflicts" && act.Conflict {
			n++
		}
	}
	return n
}

func (a *App) comparePlanToggleAction(id string, selected bool) {
	st := &a.comparePlan
	if st.Plan == nil {
		return
	}
	for _, act := range st.Plan.Actions {
		if act.ID != id {
			continue
		}
		if !comparePlanActionExecutable(act) {
			return
		}
		if st.PlanSelected == nil {
			st.PlanSelected = map[string]bool{}
		}
		if selected {
			st.PlanSelected[id] = true
		} else {
			delete(st.PlanSelected, id)
		}
		return
	}
}

func (a *App) comparePlanSelectAllActions(selected bool) {
	st := &a.comparePlan
	if st.Plan == nil {
		return
	}
	if st.PlanSelected == nil {
		st.PlanSelected = map[string]bool{}
	}
	for _, act := range st.Plan.Actions {
		if !comparePlanActionExecutable(act) {
			continue
		}
		if selected {
			st.PlanSelected[act.ID] = true
		} else {
			delete(st.PlanSelected, act.ID)
		}
	}
}

func (a *App) comparePlanSelectedActionCount() int {
	st := &a.comparePlan
	if st.Plan == nil {
		return 0
	}
	n := 0
	for _, act := range st.Plan.Actions {
		if comparePlanActionExecutable(act) && st.PlanSelected[act.ID] {
			n++
		}
	}
	return n
}

func (a *App) comparePlanExecutionPlan() *apply.Plan {
	st := &a.comparePlan
	if st.Plan == nil {
		return nil
	}
	out := *st.Plan
	out.Actions = make([]apply.Action, len(st.Plan.Actions))
	for i, act := range st.Plan.Actions {
		if comparePlanActionExecutable(act) && !st.PlanSelected[act.ID] {
			act.Disabled = true
		}
		out.Actions[i] = act
	}
	return &out
}

func (a *App) comparePlanApplyOptions() apply.Options {
	st := &a.comparePlan
	opts := apply.Options{
		BackupDir:      filepath.Join(config.DataDir(), "apply-backups"),
		AllowWeak:      st.AllowWeak,
		AllowConflicts: st.AllowConflicts,
	}
	if a.eng != nil && a.eng.Store != nil {
		opts.Recorder = a.eng.Store
	}
	return opts
}

func (a *App) startComparePlanApply() {
	st := &a.comparePlan
	if st.ExecBusy {
		return
	}
	if a.eng == nil || a.eng.Registry == nil {
		st.ExecErr = a.t("compare_plan.err_no_engine")
		return
	}
	if a.eng.Store == nil {
		st.ExecErr = a.t("compare_plan.err_recorder")
		return
	}
	plan := a.comparePlanExecutionPlan()
	if plan == nil || a.comparePlanSelectedActionCount() == 0 {
		st.ExecErr = a.t("compare_plan.err_no_actions")
		return
	}
	a.runComparePlanApply(plan)
}

func (a *App) retryComparePlanFailures() {
	st := &a.comparePlan
	if st.ExecBusy {
		return
	}
	retry := comparePlanRetryPlan(st.ExecResult, st.Plan)
	if retry == nil {
		st.ExecErr = a.t("compare_plan.err_no_failed")
		return
	}
	if a.eng == nil || a.eng.Registry == nil {
		st.ExecErr = a.t("compare_plan.err_no_engine")
		return
	}
	if a.eng.Store == nil {
		st.ExecErr = a.t("compare_plan.err_recorder")
		return
	}
	a.runComparePlanApply(retry)
}

func (a *App) runComparePlanApply(plan *apply.Plan) {
	st := &a.comparePlan
	if st.Cancel != nil {
		st.Cancel()
	}
	st.Gen++
	gen := st.Gen
	ctx, cancel := context.WithCancel(context.Background())
	st.Cancel = cancel
	st.ExecBusy = true
	st.ExecErr = ""
	opts := a.comparePlanApplyOptions()
	resolver := compare.FromRegistry(a.eng.Registry)
	eng := apply.NewEngine(resolver, opts)

	a.comparePlanRunAsync(func() {
		res, err := eng.Apply(ctx, plan)
		a.comparePlanOnUI(func() {
			if gen != st.Gen {
				return
			}
			st.ExecBusy = false
			st.Cancel = nil
			if res != nil {
				st.ExecResult = res
				st.ExecErr = ""
				st.Step = comparePlanStepResult
				if err != nil && res.Status == apply.BatchFailed && res.Summary.Total == 0 {
					st.ExecErr = a.comparePlanErrText(err)
				}
				return
			}
			st.ExecErr = a.comparePlanErrText(err)
		})
	})
}

func (a *App) cancelComparePlanApply() {
	st := &a.comparePlan
	if !st.ExecBusy || st.Cancel == nil {
		return
	}
	st.Cancel()
}

func comparePlanStatusKey(status apply.ActionStatus) string {
	switch status {
	case apply.StatusSuccess:
		return "compare_plan.result.action_success"
	case apply.StatusSkipped:
		return "compare_plan.result.action_skipped"
	case apply.StatusConflict:
		return "compare_plan.result.action_conflict"
	case apply.StatusFailed:
		return "compare_plan.result.action_failed"
	case apply.StatusCanceled:
		return "compare_plan.result.action_canceled"
	default:
		return ""
	}
}

func comparePlanBatchStatusKey(status apply.BatchStatus) string {
	switch status {
	case apply.BatchCompleted:
		return "compare_plan.result.status_completed"
	case apply.BatchPartial:
		return "compare_plan.result.status_partial"
	case apply.BatchFailed:
		return "compare_plan.result.status_failed"
	case apply.BatchCanceled:
		return "compare_plan.result.status_canceled"
	default:
		return ""
	}
}

func comparePlanActionKindKey(kind apply.ActionKind) string {
	switch kind {
	case apply.ActionCopy:
		return "compare_plan.plan.action_copy"
	case apply.ActionDelete:
		return "compare_plan.plan.action_delete"
	default:
		return "compare_plan.plan.action_skip"
	}
}

func comparePlanFormatSize(n int64) string {
	return formatSize(n)
}

func comparePlanFormatTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04")
}
