package store

import (
	"context"
	"time"
)

// MCPAuditRecord is the legacy MCP-shaped view over operation_logs rows with
// source = "mcp". New code should use OperationRecord directly; the adapter is
// kept so the MCP gateway branch can reuse the shared schema without changing
// its UI.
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

// InsertMCPAuditLog appends one MCP audit record to operation_logs.
func (s *Store) InsertMCPAuditLog(ctx context.Context, rec MCPAuditRecord) (int64, error) {
	return s.InsertOperation(ctx, OperationRecord{
		Timestamp:  rec.Timestamp,
		Source:     OperationSourceMCP,
		HostID:     rec.HostID,
		Path:       rec.Path,
		Action:     rec.ToolName,
		Result:     rec.Decision,
		Reason:     rec.Reason,
		RiskLevel:  rec.RiskLevel,
		ClientName: rec.ClientName,
		DurationMs: rec.DurationMs,
		MetaJSON:   rec.MetaJSON,
	})
}

// CountMCPAuditLogs returns the number of MCP audit records without loading rows.
func (s *Store) CountMCPAuditLogs(ctx context.Context) (int, error) {
	if s == nil {
		return 0, nil
	}
	var count int
	err := s.readDB.QueryRowContext(ctx, "SELECT COUNT(*) FROM operation_logs WHERE source = ?", OperationSourceMCP).Scan(&count)
	return count, err
}

// ListMCPAuditLogs returns the most recent MCP audit records, newest first.
func (s *Store) ListMCPAuditLogs(ctx context.Context, limit int) ([]MCPAuditRecord, error) {
	ops, err := s.ListOperations(ctx, OperationFilter{
		Source: OperationSourceMCP,
		Limit:  limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]MCPAuditRecord, 0, len(ops))
	for _, rec := range ops {
		out = append(out, MCPAuditRecord{
			ID:         rec.ID,
			Timestamp:  rec.Timestamp,
			ClientName: rec.ClientName,
			ToolName:   rec.Action,
			RiskLevel:  rec.RiskLevel,
			HostID:     rec.HostID,
			Path:       rec.Path,
			Decision:   rec.Result,
			Reason:     rec.Reason,
			DurationMs: rec.DurationMs,
			MetaJSON:   rec.MetaJSON,
		})
	}
	return out, nil
}

// PruneMCPAuditLogs keeps the most recent keep MCP rows and deletes the rest.
// Other operation sources are untouched.
func (s *Store) PruneMCPAuditLogs(ctx context.Context, keep int) error {
	return s.pruneOperationsBySource(ctx, OperationSourceMCP, keep)
}
