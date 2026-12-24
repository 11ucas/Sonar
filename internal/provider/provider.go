package provider

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"time"
)

// HostID uniquely identifies a local or remote host.
type HostID string

const LocalHostID HostID = "local"

// ErrConflict is returned when writing a file whose modification time has changed externally.
var ErrConflict = errors.New("provider: file modified externally")

var ErrUnsupported = errors.New("provider: operation not supported")

// ErrReadOnly reports that the target location is read-only.
var ErrReadOnly = errors.New("provider: location is read-only")

// ErrHostOffline is returned when a remote host cannot be reached.
var ErrHostOffline = errors.New("provider: host is offline")

// ErrHostAccessDenied is returned when a remote host rejects this client's
// credentials (for example after revocation or unpairing).
var ErrHostAccessDenied = errors.New("provider: host authorization failed")

var ErrNativeTagsUnsupported = errors.New("provider: native tags are not supported")

// ErrTrashCrossVolume reports that Trash is not available across filesystem volumes.
var ErrTrashCrossVolume = errors.New("provider: cannot move to Trash across volumes")

// ErrTrashUnavailable reports that the system Trash/Recycle Bin cannot accept this item.
var ErrTrashUnavailable = errors.New("provider: system Trash is unavailable for this item")

// Capabilities describes which operations a provider supports.
type Capabilities struct {
	Readable        bool `json:"readable"`
	Writable        bool `json:"writable"`
	Indexed         bool `json:"indexed"`
	SystemSearch    bool `json:"systemSearch,omitempty"`
	Watchable       bool `json:"watchable"`
	NativeTags      bool `json:"nativeTags,omitempty"`
	SafeMutations   bool `json:"safeMutations,omitempty"`
	AndroidShare    bool `json:"androidShare,omitempty"`
	ResumableUpload bool `json:"resumableUpload,omitempty"`
	ArchiveTransfer bool `json:"archiveTransfer,omitempty"`
	Exec            bool `json:"exec,omitempty"`
	Hash            bool `json:"hash,omitempty"`
}

// NativeTag is a Finder tag attached directly to a filesystem item.
// Color follows Finder's on-disk 0-7 palette.
type NativeTag struct {
	Name  string `json:"name"`
	Color uint8  `json:"color"`
}

// Favorite describes a sidebar favorite location exposed by a host.
type Favorite struct {
	Kind     string `json:"kind"`
	Label    string `json:"label,omitempty"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// CloudState describes the local materialization state of an iCloud Drive file.
type CloudState uint8

const (
	CloudNone        CloudState = iota // Local or regular remote file (not a cloud-only placeholder)
	CloudOnly                          // Stored only in iCloud (legacy .icloud stub or macOS SF_DATALESS)
	CloudDownloading                   // Currently downloading via brctl download
)

// Entry represents a file or directory on any host.
type Entry struct {
	HostID     HostID      `json:"hostId"`
	Path       string      `json:"path"`
	SourcePath string      `json:"sourcePath,omitempty"` // original source path when Path points to a decoded app-resource cache file
	Name       string      `json:"name"`
	Ext        string      `json:"ext"`
	IsDir      bool        `json:"isDir"`
	Size       int64       `json:"size"`
	Mode       uint32      `json:"mode,omitempty"`
	ModTime    time.Time   `json:"modTime"`
	AddedTime  time.Time   `json:"addedTime,omitzero"` // Time this entry was added to its parent directory.
	MimeType   string      `json:"mimeType"`
	IsHidden   bool        `json:"isHidden"`
	Symlink    string      `json:"symlink,omitempty"`
	NativeTags []NativeTag `json:"nativeTags,omitempty"`
	// NativeTagsKnown avoids treating a failed metadata read as an empty set.
	NativeTagsKnown bool       `json:"nativeTagsKnown,omitempty"`
	CloudState      CloudState `json:"cloudState,omitempty"`
	CloudStub       string     `json:"cloudStub,omitempty"`   // On-disk path for legacy .name.icloud stub files.
	CloudAppDir     bool       `json:"cloudAppDir,omitempty"` // True for top-level aggregated iCloud App container folders.

	// Trash metadata populated when browsing local trash/recycle bin entries.
	TrashManaged      bool      `json:"trashManaged,omitempty"`
	TrashOriginalPath string    `json:"trashOriginalPath,omitempty"`
	TrashDeletedAt    time.Time `json:"trashDeletedAt,omitempty"`
	TrashRestorable   bool      `json:"trashRestorable,omitempty"`
	TrashBlockReason  string    `json:"trashBlockReason,omitempty"`
	TrashInfoPath     string    `json:"trashInfoPath,omitempty"`
}

// IsCloudOnly reports whether this entry is not yet downloaded locally.
func (e Entry) IsCloudOnly() bool {
	return e.CloudState != CloudNone
}

// IsLegacyCloudStub reports whether this entry is backed by a legacy `.xxx.icloud` stub file.
func (e Entry) IsLegacyCloudStub() bool {
	return e.CloudStub != ""
}

// LogicalPath returns the user-facing materialized path for a legacy `.icloud` stub,
// or e.Path for all other entries.
func (e Entry) LogicalPath() string {
	if e.CloudStub != "" && e.Name != "" {
		return filepath.Join(filepath.Dir(e.CloudStub), e.Name)
	}
	return e.Path
}

// ReadRange specifies a byte range for streaming file reads.
type ReadRange struct {
	Offset int64
	Length int64 // <= 0 reads to EOF
}

// RemoteSearchHit represents a search match returned by a remote SearchProvider.
type RemoteSearchHit struct {
	HostID       HostID      `json:"hostId"`
	Path         string      `json:"path"`
	DisplayPath  string      `json:"displayPath"`
	Name         string      `json:"name"`
	IsDir        bool        `json:"isDir"`
	Size         int64       `json:"size"`
	NativeTags   []NativeTag `json:"nativeTags,omitempty"`
	Snippet      string      `json:"snippet,omitempty"`
	Score        float64     `json:"score"`
	MatchIndices []int       `json:"matchIndices,omitempty"`
}

// Connector is optionally implemented by providers that can establish an
// on-demand connection (for example saved SSH, S3, or Sonar Connect hosts).
type Connector interface {
	Connect(ctx context.Context) error
}

// EnsureOnline returns nil when p is online. If p is offline and implements
// Connector, EnsureOnline asks it to connect once and then re-checks Online.
func EnsureOnline(ctx context.Context, p FileProvider) error {
	if p == nil {
		return ErrHostOffline
	}
	if p.Online() {
		return nil
	}
	if c, ok := p.(Connector); ok {
		if err := c.Connect(ctx); err != nil {
			return err
		}
	}
	if !p.Online() {
		return ErrHostOffline
	}
	return nil
}

// FileProvider abstracts file operations across local and remote locations.
type FileProvider interface {
	HostID() HostID
	DisplayName() string
	Kind() string // "local" | "daemon" | "ssh" | "s3"
	HomeDir() string
	Online() bool
	Capabilities() Capabilities

	ListDir(ctx context.Context, path string) ([]Entry, error)
	Stat(ctx context.Context, path string) (Entry, error)
	OpenRead(ctx context.Context, path string, r ReadRange) (io.ReadCloser, int64, error)
	WriteFile(ctx context.Context, path string, r io.Reader, expectedModTime time.Time) error

	Mkdir(ctx context.Context, path string) error
	Rename(ctx context.Context, oldPath, newPath string) error
	Copy(ctx context.Context, srcPath, dstPath string) error
	MoveToTrash(ctx context.Context, path string) (string, error)
	DeletePermanent(ctx context.Context, path string) error
}

// DirectorySizeBudget bounds one recursive directory size request.
type DirectorySizeBudget struct {
	MaxEntries  int
	MaxDuration time.Duration
}

// DirectorySizeResult carries a complete recursive size plus optional complete
// subtree totals discovered during the same walk. Partial results are never
// displayed and must have Complete=false.
type DirectorySizeResult struct {
	Bytes    int64
	Complete bool
	Sizes    map[string]int64
}

// DirectorySizer is an optional provider capability for hosts that can compute
// recursive directory sizes locally without expensive remote I/O.
type DirectorySizer interface {
	DirectorySize(ctx context.Context, path string, budget DirectorySizeBudget) (DirectorySizeResult, error)
}

// OperationProgress reports progress for a local copy or move operation.
// copied and total are in bytes; total may be 0 for metadata-only items.
type OperationProgress func(copied, total int64)

// ProgressCopyMoveProvider is optionally implemented by providers that can
// perform copy/move with progress reporting and platform-appropriate fidelity
// (metadata, permissions, symlinks, cross-volume fallback). The base
// FileProvider interface stays unchanged for backward compatibility.
type ProgressCopyMoveProvider interface {
	CopyWithProgress(ctx context.Context, srcPath, dstPath string, progress OperationProgress) error
	MoveWithProgress(ctx context.Context, srcPath, dstPath string, progress OperationProgress) error
}

// SafeFileProvider exposes mutations that never replace an existing target or
// recursively remove a directory.
type SafeFileProvider interface {
	CreateFile(context.Context, string, io.Reader) error
	MkdirSingle(context.Context, string) error
	RenameNoReplace(context.Context, string, string) error
	RemoveSingle(context.Context, string) error
}

// NativeTagProvider is implemented by filesystems that can read and write
// Finder-native tags. Set operations replace the complete tag list for a path.
type NativeTagProvider interface {
	ReadNativeTags(ctx context.Context, path string) ([]NativeTag, error)
	WriteNativeTags(ctx context.Context, path string, tags []NativeTag) error
}

// SearchProvider is optionally implemented by providers supporting live server-side federated search.
type SearchProvider interface {
	HostID() HostID
	DisplayName() string
	Online() bool
	RemoteSearch(ctx context.Context, query string, limit int) ([]RemoteSearchHit, error)
}

// HostFavoritesProvider is optionally implemented by providers that expose
// the target host's operating system and materialized sidebar favorites.
type HostFavoritesProvider interface {
	HostOS() string
	HostFavorites() ([]Favorite, bool)
}

// HostOSProvider is optionally implemented by providers that can report the
// target host's operating system (e.g. SSH hosts after detection).
type HostOSProvider interface {
	HostOS() string
}

// ReadOnlyPathProvider is optionally implemented by providers that expose
// per-path read-only locations, such as Android's read-only media library.
type ReadOnlyPathProvider interface {
	IsReadOnlyPath(path string) bool
}

// FileIconProvider is optionally implemented by providers that can load the
// target host's native application/file icon as PNG bytes.
type FileIconProvider interface {
	FileIconPNG(ctx context.Context, path string, size int) ([]byte, error)
}

// DefaultFavoritesProber is optionally implemented by providers that can
// discover a remote host's standard user folders on demand.
type DefaultFavoritesProber interface {
	ProbeDefaultFavorites(ctx context.Context) ([]Favorite, error)
}

// UploadSessionInfo reports the active session identifier and durable byte offset
// on a resumable upload destination.
type UploadSessionInfo struct {
	SessionID string `json:"sessionId"`
	Offset    int64  `json:"offset"`
}

// ResumableUploadProvider is optionally implemented by destinations that support
// chunked, offset-based resumable writes (local, SSH SFTP, Connect Daemon).
type ResumableUploadProvider interface {
	BeginOrResumeUpload(ctx context.Context, sessionID, targetPath string, totalSize int64, mode uint32, modTime time.Time) (UploadSessionInfo, error)
	WriteUploadChunk(ctx context.Context, sessionID, targetPath string, offset int64, data io.Reader, length int64) (int64, error)
	CommitUpload(ctx context.Context, sessionID, targetPath string, overwrite bool, mode uint32, modTime time.Time) error
	AbortUpload(ctx context.Context, sessionID, targetPath string) error
}

// MultipartPart represents one completed part of an S3-compatible multipart upload.
type MultipartPart struct {
	PartNumber int32  `json:"partNumber"`
	ETag       string `json:"etag"`
	Size       int64  `json:"size"`
}

// MultipartUploadProvider is optionally implemented by object-storage providers (S3)
// to support resumable multipart uploads with persisted upload IDs and part ETags.
type MultipartUploadProvider interface {
	StartMultipartUpload(ctx context.Context, targetPath, contentType string) (uploadID string, err error)
	UploadMultipartPart(ctx context.Context, targetPath, uploadID string, partNumber int32, body io.ReadSeeker, size int64) (etag string, err error)
	CompleteMultipartUpload(ctx context.Context, targetPath, uploadID string, parts []MultipartPart) error
	AbortMultipartUpload(ctx context.Context, targetPath, uploadID string) error
	PutObjectDirect(ctx context.Context, targetPath string, body io.ReadSeeker, size int64, contentType string) error
	ObjectETag(ctx context.Context, targetPath string) (string, error)
}

// ArchiveTransferProvider is optionally implemented by remote providers (SSH, Connect Daemon)
// that can pack or extract .tar.gz archives remotely to accelerate >50 file transfers.
type ArchiveTransferProvider interface {
	SupportsArchiveTransfer(ctx context.Context) bool
	ArchiveTempPath(destDir, taskID string) string
	PackArchive(ctx context.Context, baseDir string, relPaths []string, archivePath string) (int64, error)
	ExtractArchive(ctx context.Context, archivePath, destDir string) error
	RemoveArchive(ctx context.Context, archivePath string) error
}

// MetadataProvider is optionally implemented by providers that can apply file mode and mtime.
type MetadataProvider interface {
	SetMetadata(ctx context.Context, path string, mode uint32, modTime time.Time) error
}

// PathResolver is optionally implemented by providers with custom path encodings
// (such as S3's typed d-/f- path segments).
type PathResolver interface {
	JoinChild(dir, name string, isDir bool) (string, error)
	BaseName(p string) string
	DisplayPath(p string) string
}

// BadgeProvider is optionally implemented by providers that display a specific UI badge
// (for example, "AWS S3", "R2", "OSS", "COS", "Kodo", or "TOS").
type BadgeProvider interface {
	Badge() string
}

// ConnectionPath reports how a remote host is currently reached.
type ConnectionPath struct {
	Mode    string // "" | "lan" | "relay"
	Address string
	Reason  string
}

const (
	ConnectionPathLAN             = "lan"
	ConnectionPathRelay           = "relay"
	ConnectionPathProbing         = "probing"
	ConnectionPathNotSameLAN      = "not_same_lan"
	ConnectionPathHostUnavailable = "host_unavailable"
	ConnectionPathLegacyHost      = "legacy_host"
	ConnectionPathFallback        = "fallback"
)

// ConnectionPathProvider is implemented by providers that can report their transport.
type ConnectionPathProvider interface {
	ConnectionPath() ConnectionPath
}

// HostInfo describes a registered host for UI display.
type HostInfo struct {
	ID           HostID
	Name         string
	Kind         string // "local" | "daemon" | "ssh" | "s3"
	Badge        string
	HomeDir      string
	Online       bool
	Capabilities Capabilities
	Path         ConnectionPath
}

// Registry manages all active FileProviders.
type Registry struct {
	mu        sync.RWMutex
	providers map[HostID]FileProvider
	order     []HostID
}

func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[HostID]FileProvider),
	}
}

func (r *Registry) Register(p FileProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := p.HostID()
	if _, exists := r.providers[id]; !exists {
		r.order = append(r.order, id)
	}
	r.providers[id] = p
}

func (r *Registry) Unregister(id HostID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == LocalHostID {
		return
	}
	delete(r.providers, id)
	filtered := r.order[:0]
	for _, oid := range r.order {
		if oid != id {
			filtered = append(filtered, oid)
		}
	}
	r.order = filtered
}

func (r *Registry) Get(id HostID) (FileProvider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

func (r *Registry) Local() FileProvider {
	p, _ := r.Get(LocalHostID)
	return p
}

func (r *Registry) SearchProviders() []SearchProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []SearchProvider
	for _, id := range r.order {
		if sp, ok := r.providers[id].(SearchProvider); ok {
			out = append(out, sp)
		}
	}
	return out
}

func (r *Registry) Hosts() []HostInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]HostInfo, 0, len(r.order))
	for _, id := range r.order {
		p := r.providers[id]
		badge := ""
		if bp, ok := p.(BadgeProvider); ok {
			badge = bp.Badge()
		}
		var path ConnectionPath
		if pp, ok := p.(ConnectionPathProvider); ok {
			path = pp.ConnectionPath()
		}
		out = append(out, HostInfo{
			ID:           id,
			Name:         p.DisplayName(),
			Kind:         p.Kind(),
			Badge:        badge,
			HomeDir:      p.HomeDir(),
			Online:       p.Online(),
			Capabilities: p.Capabilities(),
			Path:         path,
		})
	}
	return out
}
