// Package apply implements the Sonar two-phase Apply engine: it turns a
// Compare result into a reviewable Plan, validates the planned preconditions
// again right before execution, backs up destructive targets, executes
// copy/delete actions through the Provider abstraction (reusing the hardened
// transfer manager for streaming, bandwidth limiting, resumable writes,
// retries and SHA-256 verification), and records every mutating action in the
// shared operation_logs store for audit and rollback.
package apply

import (
	"context"
	"errors"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/store"
)

// Direction selects which side of a comparison is the source and which is the
// target. LeftToRight copies left -> right; RightToLeft copies right -> left.
type Direction string

const (
	LeftToRight Direction = "left-to-right"
	RightToLeft Direction = "right-to-left"
)

// Valid reports whether d is a supported direction.
func (d Direction) Valid() bool {
	return d == LeftToRight || d == RightToLeft
}

// ActionKind is the operation a plan action performs.
type ActionKind string

const (
	ActionCopy   ActionKind = "copy"
	ActionDelete ActionKind = "delete"
	ActionSkip   ActionKind = "skip"
)

// Snapshot is the state of one side captured at plan time. It is used as the
// precondition re-checked before Apply executes an action. Entry may be nil
// when the side was expected to be absent.
type Snapshot struct {
	Entry *provider.Entry      `json:"entry,omitempty"`
	Hash  *provider.HashResult `json:"hash,omitempty"`
}

// Action is one reviewable unit in a Plan. Callers may remove actions from a
// plan or set Disabled=true before applying. Actions whose Blocked flag is set
// (conflicts and weak-confidence mutations) are skipped unless Force is set on
// the action (or globally in Options.Force), or the plan was generated with
// the corresponding Allow option.
type Action struct {
	ID      string     `json:"id"`
	Kind    ActionKind `json:"kind"`
	RelPath string     `json:"relPath"`
	Reason  string     `json:"reason,omitempty"`

	// SourceHostID/SourcePath identify the source item for copy actions and
	// the (expected absent) source-side path for delete actions.
	SourceHostID provider.HostID `json:"sourceHostId,omitempty"`
	SourcePath   string          `json:"sourcePath,omitempty"`
	// TargetHostID/TargetPath identify the destination item for copy/delete.
	TargetHostID provider.HostID `json:"targetHostId,omitempty"`
	TargetPath   string          `json:"targetPath,omitempty"`

	// Source and Target are the plan-time preconditions. A nil Snapshot means
	// the side was absent at plan time. For copy actions Source is populated
	// and Target may be nil (create) or populated (overwrite). For delete
	// actions Source is nil and Target is populated.
	Source *Snapshot `json:"source,omitempty"`
	Target *Snapshot `json:"target,omitempty"`

	Confidence  provider.HashConfidence `json:"confidence,omitempty"`
	Weak        bool                    `json:"weak,omitempty"`
	Conflict    bool                    `json:"conflict,omitempty"`
	Blocked     bool                    `json:"blocked,omitempty"`
	BlockReason string                  `json:"blockReason,omitempty"`
	Disabled    bool                    `json:"disabled,omitempty"`
	// Force explicitly overrides Blocked for this action.
	Force bool `json:"force,omitempty"`
}

// Plan is a reviewable apply plan generated from a compare result.
type Plan struct {
	Direction Direction    `json:"direction"`
	Left      compare.Side `json:"left"`
	Right     compare.Side `json:"right"`
	Actions   []Action     `json:"actions"`
	Summary   PlanSummary  `json:"summary"`
}

// PlanSummary counts plan actions by intent.
type PlanSummary struct {
	Total    int `json:"total"`
	Copy     int `json:"copy"`
	Delete   int `json:"delete"`
	Skip     int `json:"skip"`
	Blocked  int `json:"blocked"`
	Weak     int `json:"weak"`
	Conflict int `json:"conflict"`
}

// PlanOptions controls plan generation.
type PlanOptions struct {
	// DeleteExtras turns target-only items into Delete actions. It defaults to
	// false: target-only items become Skip actions instead.
	DeleteExtras bool `json:"deleteExtras,omitempty"`
	// AllowWeak allows mutating actions whose comparison confidence is weak.
	// Weak mutations are blocked by default.
	AllowWeak bool `json:"allowWeak,omitempty"`
	// AllowConflicts allows overwriting items classified as Conflict. They are
	// blocked by default.
	AllowConflicts bool `json:"allowConflicts,omitempty"`
}

// ActionStatus is the terminal state of one action after Apply.
type ActionStatus string

const (
	StatusSuccess  ActionStatus = "success"
	StatusSkipped  ActionStatus = "skipped"
	StatusConflict ActionStatus = "conflict"
	StatusFailed   ActionStatus = "failed"
	StatusCanceled ActionStatus = "canceled"
)

// BatchStatus summarizes one Apply batch.
type BatchStatus string

const (
	BatchCompleted BatchStatus = "completed"
	BatchPartial   BatchStatus = "partial"
	BatchFailed    BatchStatus = "failed"
	BatchCanceled  BatchStatus = "canceled"
)

// BackupInfo describes the local rollback copy made before overwriting or
// deleting an existing target.
type BackupInfo struct {
	HostID       provider.HostID `json:"hostId"`
	OriginalPath string          `json:"originalPath"`
	BackupPath   string          `json:"backupPath"`
	Size         int64           `json:"size"`
	ModTime      time.Time       `json:"modTime,zero"`
	SHA256       string          `json:"sha256"`
}

// ActionResult is the outcome of one plan action.
type ActionResult struct {
	Action           Action        `json:"action"`
	Status           ActionStatus  `json:"status"`
	Reason           string        `json:"reason,omitempty"`
	Error            string        `json:"error,omitempty"`
	Backup           *BackupInfo   `json:"backup,omitempty"`
	OperationID      int64         `json:"operationId,omitempty"`
	LogError         string        `json:"logError,omitempty"`
	Duration         time.Duration `json:"duration"`
	Attempts         int           `json:"attempts,omitempty"`
	ChecksumVerified bool          `json:"checksumVerified,omitempty"`
	Undoable         bool          `json:"undoable"`
	UndoState        string        `json:"undoState,omitempty"`
}

// ResultSummary counts terminal action outcomes.
type ResultSummary struct {
	Total       int   `json:"total"`
	Success     int   `json:"success"`
	Skipped     int   `json:"skipped"`
	Conflict    int   `json:"conflict"`
	Failed      int   `json:"failed"`
	Canceled    int   `json:"canceled"`
	Logged      int   `json:"logged"`
	Undoable    int   `json:"undoable"`
	BytesCopied int64 `json:"bytesCopied"`
}

// Result is the complete outcome of one Apply batch.
type Result struct {
	BatchID     string         `json:"batchId"`
	Status      BatchStatus    `json:"status"`
	Direction   Direction      `json:"direction"`
	Actions     []ActionResult `json:"actions"`
	Summary     ResultSummary  `json:"summary"`
	StartedAt   time.Time      `json:"startedAt"`
	CompletedAt time.Time      `json:"completedAt"`
	Duration    time.Duration  `json:"duration"`
}

// OperationRecorder is the subset of *store.Store needed to persist audit and
// rollback rows. *store.Store satisfies it directly.
type OperationRecorder interface {
	InsertOperation(ctx context.Context, rec store.OperationRecord) (int64, error)
}

// OperationMeta is the JSON payload stored in operation_logs.meta_json for an
// Apply action. It carries primal paths/entries, backup location and checksum
// so a later oplog rollback pass can restore or remove the target.
type OperationMeta struct {
	BatchID  string `json:"batchId"`
	ActionID string `json:"actionId"`
	RelPath  string `json:"relPath"`
	Kind     string `json:"kind"` // copy | overwrite | delete
	Status   string `json:"status"`

	SourceHostID  string               `json:"sourceHostId,omitempty"`
	SourcePath    string               `json:"sourcePath,omitempty"`
	SourceSize    int64                `json:"sourceSize,omitempty"`
	SourceModTime time.Time            `json:"sourceModTime,omitempty"`
	SourceHash    *provider.HashResult `json:"sourceHash,omitempty"`
	TargetHostID  string               `json:"targetHostId,omitempty"`
	TargetPath    string               `json:"targetPath,omitempty"`
	TargetSize    int64                `json:"targetSize,omitempty"`
	TargetModTime time.Time            `json:"targetModTime,omitempty"`
	TargetHash    *provider.HashResult `json:"targetHash,omitempty"`

	Overwrite     bool      `json:"overwrite,omitempty"`
	Created       bool      `json:"created,omitempty"`
	BackupPath    string    `json:"backupPath,omitempty"`
	BackupSHA256  string    `json:"backupSha256,omitempty"`
	BackupSize    int64     `json:"backupSize,omitempty"`
	BackupModTime time.Time `json:"backupModTime,omitempty"`

	ChecksumVerified bool `json:"checksumVerified,omitempty"`
	Attempts         int  `json:"attempts,omitempty"`
	// Partial marks failed/canceled attempts where the target may have been
	// modified and rollback/restore is advised.
	Partial bool   `json:"partial,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

var (
	// ErrInvalidPlan reports a nil or malformed plan/action.
	ErrInvalidPlan = errors.New("apply: invalid plan")
	// ErrRecorderRequired reports that Options.Recorder was nil.
	ErrRecorderRequired = errors.New("apply: operation recorder is required")
)
