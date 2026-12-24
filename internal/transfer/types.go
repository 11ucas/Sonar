package transfer

import (
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// Direction indicates the high-level flow of a transfer task.
type Direction string

const (
	DirectionUpload     Direction = "upload"
	DirectionDownload   Direction = "download"
	DirectionRemoteCopy Direction = "remote_copy"
)

// Status describes the lifecycle state of a transfer task.
type Status string

const (
	StatusQueued     Status = "queued"
	StatusScanning   Status = "scanning"
	StatusPacking    Status = "packing"
	StatusRunning    Status = "running"
	StatusExtracting Status = "extracting"
	StatusPaused     Status = "paused"
	StatusCompleted  Status = "completed"
	StatusFailed     Status = "failed"
	StatusCanceled   Status = "canceled"
)

func (s Status) IsActive() bool {
	switch s {
	case StatusQueued, StatusScanning, StatusPacking, StatusRunning, StatusExtracting:
		return true
	}
	return false
}

func (s Status) IsTerminal() bool {
	switch s {
	case StatusCompleted, StatusFailed, StatusCanceled:
		return true
	}
	return false
}

// Phase gives finer-grained UI feedback for multi-stage transfers (e.g. >50 archive mode).
type Phase string

const (
	PhaseScanning     Phase = "scanning"
	PhasePacking      Phase = "packing"
	PhaseTransferring Phase = "transferring"
	PhaseExtracting   Phase = "extracting"
	PhaseCleaning     Phase = "cleaning"
)

// ConflictPolicy controls destination name collisions.
type ConflictPolicy string

const (
	ConflictOverwrite ConflictPolicy = "overwrite"
	ConflictRename    ConflictPolicy = "rename"
	ConflictSkip      ConflictPolicy = "skip"
)

// ItemStatus describes a single file/directory item within a transfer task.
type ItemStatus string

const (
	ItemPending   ItemStatus = "pending"
	ItemRunning   ItemStatus = "running"
	ItemCompleted ItemStatus = "completed"
	ItemFailed    ItemStatus = "failed"
	ItemSkipped   ItemStatus = "skipped"
)

// ConflictItem describes a top-level destination collision discovered prior to enqueueing.
type ConflictItem struct {
	SourcePath string
	DestPath   string
	Name       string
	SrcIsDir   bool
	DstIsDir   bool
}

// EnqueueRequest defines a new transfer job submitted to the Manager.
type EnqueueRequest struct {
	SourceHostID   provider.HostID
	DestHostID     provider.HostID
	SourcePaths    []string
	DestDir        string
	ConflictPolicy ConflictPolicy
	// PerSourcePolicy optionally overrides ConflictPolicy for specific top-level source paths
	// (populated by the 4-option conflict resolution dialog).
	PerSourcePolicy map[string]ConflictPolicy
	// DisplayName overrides the auto-generated task display name when non-empty.
	DisplayName string
	// RootNameOverrides maps a top-level source path to its planned destination name.
	// Used by batch operations that resolve naming conflicts globally before enqueueing.
	RootNameOverrides map[string]string
	// BandwidthLimitBytesPerSec optionally overrides the manager-wide bandwidth
	// limit for this task. Zero inherits the global setting.
	BandwidthLimitBytesPerSec int64
	// VerifyChecksum optionally overrides the manager-wide post-transfer
	// SHA-256 verification setting for this task. Nil inherits the global setting.
	VerifyChecksum *bool
	// OnComplete is an optional in-memory callback fired when the task reaches a terminal state
	// (used e.g. by macOS NSFilePromiseProvider completion handlers).
	OnComplete func(TaskView)
}

// TaskCheckpoint stores durable task-level resumable state (archive mode).
type TaskCheckpoint struct {
	ArchiveLocalPath  string `json:"archiveLocalPath,omitempty"`
	ArchiveRemotePath string `json:"archiveRemotePath,omitempty"`
	ArchiveSessionID  string `json:"archiveSessionId,omitempty"`
	ArchiveSize       int64  `json:"archiveSize,omitempty"`
	ArchiveOffset     int64  `json:"archiveOffset,omitempty"`
	ArchivePacked     bool   `json:"archivePacked,omitempty"`
	ArchiveUploaded   bool   `json:"archiveUploaded,omitempty"`
	ArchiveDownloaded bool   `json:"archiveDownloaded,omitempty"`
	// ResolvedRenames maps original top-level relPath -> resolved relPath (for ConflictRename).
	ResolvedRenames map[string]string `json:"resolvedRenames,omitempty"`
	// SkippedSources records top-level source paths explicitly skipped by user conflict decision.
	SkippedSources map[string]bool `json:"skippedSources,omitempty"`
	// PerSourcePolicy stores per-source conflict decisions across pauses/restarts.
	PerSourcePolicy map[string]ConflictPolicy `json:"perSourcePolicy,omitempty"`
	// RootNameOverrides preserves pre-planned top-level destination names.
	RootNameOverrides map[string]string `json:"rootNameOverrides,omitempty"`
	// Per-task transfer hardening options persisted with the task checkpoint.
	BandwidthLimitBytesPerSec int64 `json:"bandwidthLimitBytesPerSec,omitempty"`
	VerifyChecksum            *bool `json:"verifyChecksum,omitempty"`
	ChecksumVerified          bool  `json:"checksumVerified,omitempty"`
}

// ItemCheckpoint stores durable item-level resumable state.
type ItemCheckpoint struct {
	LocalPartPath   string                   `json:"localPartPath,omitempty"`
	UploadSessionID string                   `json:"uploadSessionId,omitempty"`
	UploadOffset    int64                    `json:"uploadOffset,omitempty"`
	S3UploadID      string                   `json:"s3UploadId,omitempty"`
	S3PartSize      int64                    `json:"s3PartSize,omitempty"`
	S3Parts         []provider.MultipartPart `json:"s3Parts,omitempty"`
	SourceSize      int64                    `json:"sourceSize,omitempty"`
	SourceModTimeNs int64                    `json:"sourceModTimeNs,omitempty"`
	SourceETag      string                   `json:"sourceEtag,omitempty"`
	// CreatedDir marks a destination directory that did not exist before this transfer.
	CreatedDir bool `json:"createdDir,omitempty"`
	// RollbackMeta stores opaque durable-rollback preparation metadata (e.g. backup ref).
	RollbackMeta map[string]any `json:"rollbackMeta,omitempty"`
}

// TaskView is an immutable UI-ready snapshot of a transfer task.
type TaskView struct {
	ID               string
	Direction        Direction
	SourceHostID     provider.HostID
	DestHostID       provider.HostID
	SourceHostName   string
	DestHostName     string
	DisplayName      string
	SourcePaths      []string
	DestDir          string
	Status           Status
	Phase            Phase
	ArchiveMode      bool
	TotalFiles       int
	CompletedFiles   int
	SkippedSymlinks  int
	TotalBytes       int64
	TransferredBytes int64
	SpeedBytesPerSec int64
	ConflictPolicy   ConflictPolicy
	ErrorMsg         string
	ChecksumVerified bool
	Duration         time.Duration
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CompletedAt      time.Time
}

// Progress returns a clamped [0, 1] completion ratio.
func (t TaskView) Progress() float64 {
	if t.Status == StatusCompleted {
		return 1
	}
	if t.TotalBytes > 0 {
		p := float64(t.TransferredBytes) / float64(t.TotalBytes)
		if p < 0 {
			return 0
		}
		if p > 1 {
			return 1
		}
		return p
	}
	if t.TotalFiles > 0 {
		p := float64(t.CompletedFiles) / float64(t.TotalFiles)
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

// ItemView is an immutable UI-ready snapshot of one file/dir inside a task.
type ItemView struct {
	RelPath          string
	SourcePath       string
	DestPath         string
	IsDir            bool
	Size             int64
	TransferredBytes int64
	Status           ItemStatus
	ErrorMsg         string
}

// HistoryEntry is one persisted transfer queue history row: task type,
// source/destination, size, duration, result and timestamps.
type HistoryEntry struct {
	ID               string
	Direction        Direction
	SourceHostID     provider.HostID
	DestHostID       provider.HostID
	SourceHostName   string
	DestHostName     string
	DisplayName      string
	SourcePaths      []string
	DestDir          string
	Status           Status
	ArchiveMode      bool
	TotalFiles       int
	CompletedFiles   int
	TotalBytes       int64
	TransferredBytes int64
	ErrorMsg         string
	ChecksumVerified bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
	CompletedAt      time.Time
	Duration         time.Duration
}

// Summary aggregates live transfer activity for the window status capsule.
type Summary struct {
	ActiveCount      int
	PausedCount      int
	FailedCount      int
	TotalBytes       int64
	TransferredBytes int64
	SpeedBytesPerSec int64
}

// Options tunes the transfer Manager.
type Options struct {
	CacheDir           string
	MaxConcurrentTasks int
	MaxSubFileWorkers  int
	MaxS3PartWorkers   int
	ArchiveThreshold   int
	MaxTerminalHistory int
	OrphanTTL          time.Duration
	// BandwidthLimitBytesPerSec caps global transfer throughput (0=unlimited).
	BandwidthLimitBytesPerSec int64
	// VerifyChecksum enables post-transfer SHA-256 verification by default.
	VerifyChecksum bool
	// RetryBaseDelay overrides the exponential retry base delay (tests use small values).
	RetryBaseDelay time.Duration
}

const (
	DefaultMaxConcurrentTasks = 3
	DefaultMaxSubFileWorkers  = 6
	DefaultMaxS3PartWorkers   = 4
	DefaultArchiveThreshold   = 50
	DefaultMaxTerminalHistory = 500
	DefaultOrphanTTL          = 7 * 24 * time.Hour
	DefaultChunkSize          = 1 << 20  // 1 MiB
	DefaultS3PartSize         = 16 << 20 // 16 MiB
	MaxRetries                = 3
)
