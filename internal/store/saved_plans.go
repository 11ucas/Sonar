package store

import (
	"context"
	"database/sql"
	"time"
)

// SavedPlanRecord is one persisted Compare & Plan task stored in SQLite.
// Configuration columns are updated by the plan editor; the Last* columns are
// written only by RecordSavedPlanRun so editing never clears run history.
type SavedPlanRecord struct {
	ID               string
	Name             string
	LeftHostID       string
	LeftPath         string
	RightHostID      string
	RightPath        string
	Direction        string
	DeleteExtras     bool
	IncludeRulesJSON string
	ExcludeRulesJSON string
	AllowWeak        bool
	AllowConflicts   bool
	CompareHash      bool
	VerifyRetries    int
	ScheduleMode     string
	DailyTime        string
	Enabled          bool
	CreatedAt        int64
	UpdatedAt        int64
	LastRunAt        int64
	LastStatus       string
	LastBatchID      string
	LastError        string
	LastSummaryJSON  string
}

// SavedPlanRunRecord is the durable latest run outcome for a saved plan.
type SavedPlanRunRecord struct {
	PlanID      string
	RunAt       int64
	Status      string
	BatchID     string
	Error       string
	SummaryJSON string
}

const savedPlanColumns = `id, name, left_host_id, left_path, right_host_id, right_path, direction,
	delete_extras, include_rules_json, exclude_rules_json, allow_weak, allow_conflicts,
	compare_hash, verify_retries, schedule_mode, daily_time, enabled,
	created_at, updated_at, last_run_at, last_status, last_batch_id, last_error, last_summary_json`

func scanSavedPlan(sc interface{ Scan(...any) error }) (SavedPlanRecord, error) {
	var r SavedPlanRecord
	var deleteExtras, allowWeak, allowConflicts, compareHash, enabled int
	err := sc.Scan(
		&r.ID, &r.Name, &r.LeftHostID, &r.LeftPath, &r.RightHostID, &r.RightPath, &r.Direction,
		&deleteExtras, &r.IncludeRulesJSON, &r.ExcludeRulesJSON, &allowWeak, &allowConflicts,
		&compareHash, &r.VerifyRetries, &r.ScheduleMode, &r.DailyTime, &enabled,
		&r.CreatedAt, &r.UpdatedAt, &r.LastRunAt, &r.LastStatus, &r.LastBatchID, &r.LastError, &r.LastSummaryJSON,
	)
	r.DeleteExtras = deleteExtras != 0
	r.AllowWeak = allowWeak != 0
	r.AllowConflicts = allowConflicts != 0
	r.CompareHash = compareHash != 0
	r.Enabled = enabled != 0
	return r, err
}

func normalizeSavedPlanDefaults(r *SavedPlanRecord) {
	if r.Direction == "" {
		r.Direction = "left-to-right"
	}
	if r.IncludeRulesJSON == "" {
		r.IncludeRulesJSON = "[]"
	}
	if r.ExcludeRulesJSON == "" {
		r.ExcludeRulesJSON = "[]"
	}
	if r.VerifyRetries <= 0 {
		r.VerifyRetries = 1
	}
	if r.ScheduleMode == "" {
		r.ScheduleMode = "manual"
	}
	if r.DailyTime == "" {
		r.DailyTime = "02:00"
	}
	if r.LastSummaryJSON == "" {
		r.LastSummaryJSON = "{}"
	}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ListSavedPlans returns all saved plans ordered by creation time.
func (s *Store) ListSavedPlans(ctx context.Context) ([]SavedPlanRecord, error) {
	rows, err := s.readDB.QueryContext(ctx, "SELECT "+savedPlanColumns+" FROM saved_plans ORDER BY created_at ASC, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SavedPlanRecord
	for rows.Next() {
		r, err := scanSavedPlan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetSavedPlan returns one saved plan by ID.
func (s *Store) GetSavedPlan(ctx context.Context, id string) (SavedPlanRecord, bool, error) {
	row := s.readDB.QueryRowContext(ctx, "SELECT "+savedPlanColumns+" FROM saved_plans WHERE id = ?", id)
	r, err := scanSavedPlan(row)
	if err == sql.ErrNoRows {
		return SavedPlanRecord{}, false, nil
	}
	if err != nil {
		return SavedPlanRecord{}, false, err
	}
	return r, true, nil
}

// CreateSavedPlan inserts a new saved plan row.
func (s *Store) CreateSavedPlan(ctx context.Context, r SavedPlanRecord) error {
	normalizeSavedPlanDefaults(&r)
	if r.CreatedAt == 0 {
		r.CreatedAt = time.Now().UnixMilli()
	}
	if r.UpdatedAt == 0 {
		r.UpdatedAt = r.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO saved_plans (`+savedPlanColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		r.ID, r.Name, r.LeftHostID, r.LeftPath, r.RightHostID, r.RightPath, r.Direction,
		boolInt(r.DeleteExtras), r.IncludeRulesJSON, r.ExcludeRulesJSON, boolInt(r.AllowWeak), boolInt(r.AllowConflicts),
		boolInt(r.CompareHash), r.VerifyRetries, r.ScheduleMode, r.DailyTime, boolInt(r.Enabled),
		r.CreatedAt, r.UpdatedAt, r.LastRunAt, r.LastStatus, r.LastBatchID, r.LastError, r.LastSummaryJSON,
	)
	return err
}

// UpdateSavedPlan updates configuration columns while preserving the latest run
// result and creation timestamp.
func (s *Store) UpdateSavedPlan(ctx context.Context, r SavedPlanRecord) error {
	normalizeSavedPlanDefaults(&r)
	if r.UpdatedAt == 0 {
		r.UpdatedAt = time.Now().UnixMilli()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE saved_plans SET
			name = ?, left_host_id = ?, left_path = ?, right_host_id = ?, right_path = ?,
			direction = ?, delete_extras = ?, include_rules_json = ?, exclude_rules_json = ?,
			allow_weak = ?, allow_conflicts = ?, compare_hash = ?, verify_retries = ?,
			schedule_mode = ?, daily_time = ?, enabled = ?, updated_at = ?
		WHERE id = ?
	`,
		r.Name, r.LeftHostID, r.LeftPath, r.RightHostID, r.RightPath,
		r.Direction, boolInt(r.DeleteExtras), r.IncludeRulesJSON, r.ExcludeRulesJSON,
		boolInt(r.AllowWeak), boolInt(r.AllowConflicts), boolInt(r.CompareHash), r.VerifyRetries,
		r.ScheduleMode, r.DailyTime, boolInt(r.Enabled), r.UpdatedAt, r.ID,
	)
	if err != nil {
		return err
	}
	return requireSavedPlanRow(res)
}

// RecordSavedPlanRun persists the latest run outcome for a saved plan.
func (s *Store) RecordSavedPlanRun(ctx context.Context, r SavedPlanRunRecord) error {
	if r.RunAt == 0 {
		r.RunAt = time.Now().UnixMilli()
	}
	if r.SummaryJSON == "" {
		r.SummaryJSON = "{}"
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE saved_plans SET
			last_run_at = ?, last_status = ?, last_batch_id = ?, last_error = ?, last_summary_json = ?
		WHERE id = ?
	`,
		r.RunAt, r.Status, r.BatchID, r.Error, r.SummaryJSON, r.PlanID)
	if err != nil {
		return err
	}
	return requireSavedPlanRow(res)
}

// DeleteSavedPlan removes one saved plan.
func (s *Store) DeleteSavedPlan(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM saved_plans WHERE id = ?", id)
	return err
}

func requireSavedPlanRow(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
