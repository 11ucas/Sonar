package store

import (
	"context"
	"strings"
	"time"
)

// MCP audit list bounds.
const (
	defaultMCPAuditLimit = 50
	maxMCPAuditLimit     = 500
)

// MCPAuditRecord mirrors one row in the `mcp_audit_logs` table. Every MCP
// gateway decision (allow and deny) is persisted here for user review.
type MCPAuditRecord struct {
	ID         int64
	Timestamp  time.Time
	ClientName string
	ToolName   string
	RiskLevel  string
	HostID     string
	Path       string
	Decision   string
	Reason     string
	DurationMs int64
	MetaJSON   string
}

// InsertMCPAuditLog appends one audit record and returns its row ID.
func (s *Store) InsertMCPAuditLog(ctx context.Context, rec MCPAuditRecord) (int64, error) {
	if s == nil {
		return 0, nil
	}
	ts := rec.Timestamp
	if ts.IsZero() {
		ts = time.Now()
	}
	risk := strings.TrimSpace(rec.RiskLevel)
	if risk == "" {
		risk = "L0"
	}
	meta := strings.TrimSpace(rec.MetaJSON)
	if meta == "" {
		meta = "{}"
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO mcp_audit_logs(
			ts_ns, client_name, tool_name, risk_level, host_id, path,
			decision, reason, duration_ms, meta_json
		) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		ts.UnixNano(), rec.ClientName, rec.ToolName, risk, rec.HostID, rec.Path,
		rec.Decision, rec.Reason, rec.DurationMs, meta,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListMCPAuditLogs returns the most recent audit records, newest first.
// A non-positive limit uses the default of 50; limits above 500 are clamped.
func (s *Store) ListMCPAuditLogs(ctx context.Context, limit int) ([]MCPAuditRecord, error) {
	if s == nil {
		return nil, nil
	}
	limit = clampMCPAuditLimit(limit)
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, ts_ns, client_name, tool_name, risk_level, host_id, path,
		       decision, reason, duration_ms, meta_json
		FROM mcp_audit_logs
		ORDER BY ts_ns DESC, id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MCPAuditRecord, 0, limit)
	for rows.Next() {
		var rec MCPAuditRecord
		var tsNS int64
		if err := rows.Scan(
			&rec.ID, &tsNS, &rec.ClientName, &rec.ToolName, &rec.RiskLevel,
			&rec.HostID, &rec.Path, &rec.Decision, &rec.Reason, &rec.DurationMs,
			&rec.MetaJSON,
		); err != nil {
			return nil, err
		}
		rec.Timestamp = time.Unix(0, tsNS)
		out = append(out, rec)
	}
	return out, rows.Err()
}

// PruneMCPAuditLogs keeps the most recent `keep` rows and deletes the rest.
// A non-positive keep value clears the audit log.
func (s *Store) PruneMCPAuditLogs(ctx context.Context, keep int) error {
	if s == nil {
		return nil
	}
	if keep <= 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM mcp_audit_logs`)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM mcp_audit_logs
		WHERE id NOT IN (
			SELECT id FROM mcp_audit_logs ORDER BY ts_ns DESC, id DESC LIMIT ?
		)
	`, keep)
	return err
}

func clampMCPAuditLimit(limit int) int {
	if limit <= 0 {
		return defaultMCPAuditLimit
	}
	if limit > maxMCPAuditLimit {
		return maxMCPAuditLimit
	}
	return limit
}
