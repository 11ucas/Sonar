package trash

import (
	"context"
	"errors"
	"time"
)

// RestoreBlockReason explains why an item cannot be put back to its original location.
type RestoreBlockReason string

const (
	ReasonNone          RestoreBlockReason = ""
	ReasonUnknownOrigin RestoreBlockReason = "unknown_origin"
	ReasonMissingData   RestoreBlockReason = "missing_data"
)

var (
	// ErrNoOriginalPath is returned when no original path metadata is available.
	ErrNoOriginalPath = errors.New("trash: original location is unknown")
	// ErrMissingData is returned when the trashed data file itself is missing.
	ErrMissingData = errors.New("trash: trashed item is missing")
	// ErrOriginalUnavailable is returned when the original parent directory or volume
	// cannot be created or accessed.
	ErrOriginalUnavailable = errors.New("trash: original location is unavailable")
)

// Item describes a single entry stored in the platform trash/recycle bin.
type Item struct {
	ID           string
	Name         string
	TrashPath    string
	InfoPath     string
	OriginalPath string
	DeletedAt    time.Time
	Size         int64
	IsDir        bool
	Restorable   bool
	Reason       RestoreBlockReason
}

// Record is the persisted mapping between a trashed item and its original location.
type Record struct {
	TrashPath    string
	OriginalPath string
	DeletedAt    time.Time
	Size         int64
	IsDir        bool
}

// RecordStore persists trash restore metadata across restarts.
type RecordStore interface {
	UpsertTrashRecord(ctx context.Context, rec Record) error
	ListTrashRecords(ctx context.Context) ([]Record, error)
	DeleteTrashRecords(ctx context.Context, trashPaths []string) error
	ClearTrashRecords(ctx context.Context) error
}

// Backend enumerates entries in the platform trash/recycle bin.
type Backend interface {
	List(ctx context.Context) ([]Item, error)
}

// RestoreResult reports the outcome of restoring one trashed item.
type RestoreResult struct {
	Item     Item
	DestPath string
	Renamed  bool
	Err      error
}
