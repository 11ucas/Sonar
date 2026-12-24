// Package plans persists reusable Compare & Plan tasks and runs them either
// manually or on a daily schedule through the shared compare + apply engines.
// It never performs continuous two-way sync.
package plans

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/apply"
	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

const (
	ScheduleManual = "manual"
	ScheduleDaily  = "daily"

	StatusSuccess  = "success"
	StatusPartial  = "partial"
	StatusFailed   = "failed"
	StatusCanceled = "canceled"
	StatusBlocked  = "blocked"

	DefaultDailyTime     = "02:00"
	DefaultVerifyRetries = 1
)

// ValidationError carries a stable code so the UI can localize validation errors.
type ValidationError struct {
	Code   string
	Detail string
}

func (e *ValidationError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

func validationErr(code, detail string) error {
	return &ValidationError{Code: code, Detail: detail}
}

// Input is the user-editable configuration of a saved plan.
type Input struct {
	Name           string          `json:"name"`
	Left           compare.Side    `json:"left"`
	Right          compare.Side    `json:"right"`
	Direction      apply.Direction `json:"direction"`
	DeleteExtras   bool            `json:"deleteExtras"`
	Include        []compare.Rule  `json:"include,omitempty"`
	Exclude        []compare.Rule  `json:"exclude,omitempty"`
	AllowWeak      bool            `json:"allowWeak"`
	AllowConflicts bool            `json:"allowConflicts"`
	Hash           bool            `json:"hash"`
	VerifyRetries  int             `json:"verifyRetries"`
	ScheduleMode   string          `json:"scheduleMode"`
	DailyTime      string          `json:"dailyTime"`
	Enabled        bool            `json:"enabled"`
}

// RunSummary is the durable, JSON-serializable digest of one plan run.
type RunSummary struct {
	Total         int   `json:"total"`
	Success       int   `json:"success"`
	Skipped       int   `json:"skipped"`
	Conflict      int   `json:"conflict"`
	Failed        int   `json:"failed"`
	Canceled      int   `json:"canceled"`
	Blocked       int   `json:"blocked"`
	Logged        int   `json:"logged"`
	Undoable      int   `json:"undoable"`
	BytesCopied   int64 `json:"bytesCopied"`
	PlannedCopy   int   `json:"plannedCopy"`
	PlannedDelete int   `json:"plannedDelete"`
	PlannedSkip   int   `json:"plannedSkip"`
	CompareErrors int   `json:"compareErrors,omitempty"`
}

// Plan is a persisted saved plan together with its last run summary.
type Plan struct {
	Input
	ID          string     `json:"id"`
	CreatedAt   int64      `json:"createdAt"`
	UpdatedAt   int64      `json:"updatedAt"`
	LastRunAt   int64      `json:"lastRunAt"`
	LastStatus  string     `json:"lastStatus"`
	LastBatchID string     `json:"lastBatchId"`
	LastError   string     `json:"lastError"`
	LastSummary RunSummary `json:"lastSummary"`
}

// RunResult is the outcome of one plan execution (manual or scheduled).
type RunResult struct {
	PlanID      string        `json:"planId"`
	Status      string        `json:"status"`
	BatchID     string        `json:"batchId,omitempty"`
	Error       string        `json:"error,omitempty"`
	Summary     RunSummary    `json:"summary"`
	StartedAt   time.Time     `json:"startedAt"`
	CompletedAt time.Time     `json:"completedAt"`
	ApplyResult *apply.Result `json:"-"`
}

// ParseDailyTime parses HH:mm using the same format as Sonar Sync.
func ParseDailyTime(s string) (int, int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// NextDailyOccurrence returns the next local wall-clock occurrence after now.
func NextDailyOccurrence(now time.Time, hhmm string) time.Time {
	h, m, ok := ParseDailyTime(hhmm)
	if !ok {
		h, m = 2, 0
	}
	loc := now.Location()
	next := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, loc)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// PathAbsolute reports whether path is an absolute path for hostID.
func PathAbsolute(hostID provider.HostID, p string) bool {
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
	// Remote Windows drive paths such as C:\\folder.
	if len(p) >= 3 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) &&
		p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
		return true
	}
	return false
}

func normalizeSide(side compare.Side) (compare.Side, error) {
	side.Path = strings.TrimSpace(side.Path)
	if side.HostID == "" {
		return side, validationErr("host_required", "")
	}
	if side.Path == "" {
		return side, validationErr("path_required", "")
	}
	if !PathAbsolute(side.HostID, side.Path) {
		return side, validationErr("path_absolute", side.Path)
	}
	if side.HostID == provider.LocalHostID {
		side.Path = filepath.Clean(side.Path)
	} else {
		side.Path = strings.ReplaceAll(side.Path, "\\", "/")
		for len(side.Path) > 1 && strings.HasSuffix(side.Path, "/") && len(side.Path) > 3 {
			side.Path = strings.TrimSuffix(side.Path, "/")
		}
	}
	return side, nil
}

func samePlanSide(a, b compare.Side) bool {
	if a.HostID != b.HostID {
		return false
	}
	if a.HostID == provider.LocalHostID {
		return filepath.Clean(a.Path) == filepath.Clean(b.Path)
	}
	norm := func(p string) string {
		p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
		return strings.TrimRight(p, "/")
	}
	return norm(a.Path) == norm(b.Path)
}

// NormalizeInput validates and canonicalizes a plan input. Safety options
// (AllowWeak, AllowConflicts, DeleteExtras) default to false.
func NormalizeInput(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return in, validationErr("name_required", "")
	}
	if len([]rune(in.Name)) > 120 {
		return in, validationErr("name_too_long", "")
	}
	left, err := normalizeSide(in.Left)
	if err != nil {
		return in, err
	}
	right, err := normalizeSide(in.Right)
	if err != nil {
		return in, err
	}
	if samePlanSide(left, right) {
		return in, validationErr("same_side", "")
	}
	in.Left, in.Right = left, right
	if in.Direction == "" {
		in.Direction = apply.LeftToRight
	}
	if !in.Direction.Valid() {
		return in, validationErr("invalid_direction", string(in.Direction))
	}
	include, err := compare.NormalizeRules(in.Include)
	if err != nil {
		return in, validationErr("invalid_rule", err.Error())
	}
	exclude, err := compare.NormalizeRules(in.Exclude)
	if err != nil {
		return in, validationErr("invalid_rule", err.Error())
	}
	in.Include, in.Exclude = include, exclude
	in.ScheduleMode = strings.ToLower(strings.TrimSpace(in.ScheduleMode))
	if in.ScheduleMode == "" {
		in.ScheduleMode = ScheduleManual
	}
	switch in.ScheduleMode {
	case ScheduleManual, ScheduleDaily:
	default:
		return in, validationErr("invalid_mode", in.ScheduleMode)
	}
	in.DailyTime = strings.TrimSpace(in.DailyTime)
	if in.DailyTime == "" {
		in.DailyTime = DefaultDailyTime
	}
	if _, _, ok := ParseDailyTime(in.DailyTime); !ok {
		return in, validationErr("invalid_schedule", in.DailyTime)
	}
	if in.ScheduleMode == ScheduleManual {
		in.Enabled = false
	}
	if in.VerifyRetries <= 0 {
		in.VerifyRetries = DefaultVerifyRetries
	}
	if in.VerifyRetries > 10 {
		in.VerifyRetries = 10
	}
	return in, nil
}

func encodeRules(rules []compare.Rule) (string, error) {
	if len(rules) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(rules)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func decodeRules(raw string) ([]compare.Rule, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" || raw == "[]" {
		return nil, nil
	}
	var rules []compare.Rule
	if err := json.Unmarshal([]byte(raw), &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func planToRecord(p Plan) (store.SavedPlanRecord, error) {
	inc, err := encodeRules(p.Include)
	if err != nil {
		return store.SavedPlanRecord{}, err
	}
	exc, err := encodeRules(p.Exclude)
	if err != nil {
		return store.SavedPlanRecord{}, err
	}
	return store.SavedPlanRecord{
		ID: p.ID, Name: p.Name,
		LeftHostID: string(p.Left.HostID), LeftPath: p.Left.Path,
		RightHostID: string(p.Right.HostID), RightPath: p.Right.Path,
		Direction: string(p.Direction), DeleteExtras: p.DeleteExtras,
		IncludeRulesJSON: inc, ExcludeRulesJSON: exc,
		AllowWeak: p.AllowWeak, AllowConflicts: p.AllowConflicts,
		CompareHash: p.Hash, VerifyRetries: p.VerifyRetries,
		ScheduleMode: p.ScheduleMode, DailyTime: p.DailyTime, Enabled: p.Enabled,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
		LastRunAt: p.LastRunAt, LastStatus: p.LastStatus, LastBatchID: p.LastBatchID,
		LastError: p.LastError,
	}, nil
}

func planFromRecord(rec store.SavedPlanRecord) (Plan, error) {
	inc, err := decodeRules(rec.IncludeRulesJSON)
	if err != nil {
		return Plan{}, fmt.Errorf("plan %s include rules: %w", rec.ID, err)
	}
	exc, err := decodeRules(rec.ExcludeRulesJSON)
	if err != nil {
		return Plan{}, fmt.Errorf("plan %s exclude rules: %w", rec.ID, err)
	}
	in, err := NormalizeInput(Input{
		Name:      rec.Name,
		Left:      compare.Side{HostID: provider.HostID(rec.LeftHostID), Path: rec.LeftPath},
		Right:     compare.Side{HostID: provider.HostID(rec.RightHostID), Path: rec.RightPath},
		Direction: apply.Direction(rec.Direction), DeleteExtras: rec.DeleteExtras,
		Include: inc, Exclude: exc,
		AllowWeak: rec.AllowWeak, AllowConflicts: rec.AllowConflicts,
		Hash: rec.CompareHash, VerifyRetries: rec.VerifyRetries,
		ScheduleMode: rec.ScheduleMode, DailyTime: rec.DailyTime, Enabled: rec.Enabled,
	})
	if err != nil {
		return Plan{}, fmt.Errorf("plan %s invalid: %w", rec.ID, err)
	}
	var summary RunSummary
	if raw := strings.TrimSpace(rec.LastSummaryJSON); raw != "" && raw != "{}" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &summary); err != nil {
			summary = RunSummary{}
		}
	}
	return Plan{
		Input: in, ID: rec.ID, CreatedAt: rec.CreatedAt, UpdatedAt: rec.UpdatedAt,
		LastRunAt: rec.LastRunAt, LastStatus: rec.LastStatus,
		LastBatchID: rec.LastBatchID, LastError: rec.LastError, LastSummary: summary,
	}, nil
}

func clonePlan(p Plan) Plan {
	if p.Include != nil {
		p.Include = append([]compare.Rule(nil), p.Include...)
	}
	if p.Exclude != nil {
		p.Exclude = append([]compare.Rule(nil), p.Exclude...)
	}
	return p
}
