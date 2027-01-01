package mountfs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

var (
	// ErrNoSpace reports that the local write staging cache exceeded its quota.
	ErrNoSpace = errors.New("mountfs: staging cache quota exceeded")
	// ErrNoStaging reports that staged write handles were requested without a
	// staging directory.
	ErrNoStaging = errors.New("mountfs: staging directory is not configured")
)

// OpenWriteOptions controls how a staged write handle is opened.
type OpenWriteOptions struct {
	// Create allows creating a new file when the path does not exist.
	Create bool
	// Exclusive fails with ErrConflict when the path already exists.
	Exclusive bool
	// Truncate discards existing content without downloading it.
	Truncate bool
}

// StagingRecord describes one dirty staged file persisted for crash recovery.
type StagingRecord struct {
	ID          string    `json:"id"`
	VirtualPath string    `json:"virtualPath"`
	Size        int64     `json:"size"`
	CreateOnly  bool      `json:"createOnly,omitempty"`
	ModTime     time.Time `json:"modTime,omitempty"`
	ETag        string    `json:"etag,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// StagingStats reports local staging cache usage.
type StagingStats struct {
	Bytes         int64
	Limit         int64
	ActiveHandles int
	Recovered     int
}

func (fs *FS) initStaging() error {
	if fs.stagingDir == "" {
		return nil
	}
	if err := os.MkdirAll(fs.stagingDir, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(fs.stagingDir)
	if err != nil {
		return err
	}
	metas := make(map[string]bool)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".tmp") {
			_ = os.Remove(filepath.Join(fs.stagingDir, name))
			continue
		}
		if !strings.HasSuffix(name, ".meta.json") {
			continue
		}
		id := strings.TrimSuffix(name, ".meta.json")
		metaPath := fs.stageMetaPath(id)
		data, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var rec StagingRecord
		if err := json.Unmarshal(data, &rec); err != nil || rec.VirtualPath == "" || rec.ID == "" {
			_ = os.Remove(metaPath)
			continue
		}
		info, err := os.Stat(fs.stageDataPath(id))
		if err != nil {
			_ = os.Remove(metaPath)
			continue
		}
		rec.ID = id
		rec.Size = info.Size()
		metas[id] = true
		fs.recovered = append(fs.recovered, rec)
		fs.stagingUsage += rec.Size
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, ".data") {
			id := strings.TrimSuffix(name, ".data")
			if !metas[id] {
				_ = os.Remove(filepath.Join(fs.stagingDir, name))
			}
		}
	}
	sort.Slice(fs.recovered, func(i, j int) bool { return fs.recovered[i].CreatedAt.Before(fs.recovered[j].CreatedAt) })
	return nil
}

func (fs *FS) stageDataPath(id string) string {
	return filepath.Join(fs.stagingDir, id+".data")
}

func (fs *FS) stageMetaPath(id string) string {
	return filepath.Join(fs.stagingDir, id+".meta.json")
}

func validStageID(id string) bool {
	if id == "" || strings.ContainsAny(id, "/\\") || strings.Contains(id, "..") {
		return false
	}
	return true
}

func newStageID() (string, error) {
	buf := make([]byte, 8)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// RecoveredStaging lists dirty staged files left by a previous process.
func (fs *FS) RecoveredStaging() []StagingRecord {
	fs.stagingMu.Lock()
	defer fs.stagingMu.Unlock()
	out := make([]StagingRecord, len(fs.recovered))
	copy(out, fs.recovered)
	return out
}

// DiscardStaging removes one recovered staged file and releases its quota.
func (fs *FS) DiscardStaging(id string) error {
	if !validStageID(id) {
		return ErrInvalidPath
	}
	fs.stagingMu.Lock()
	defer fs.stagingMu.Unlock()
	var found *StagingRecord
	for i := range fs.recovered {
		if fs.recovered[i].ID == id {
			found = &fs.recovered[i]
			break
		}
	}
	if found != nil {
		fs.releaseStagingLocked(found.Size)
		filtered := fs.recovered[:0]
		for _, rec := range fs.recovered {
			if rec.ID != id {
				filtered = append(filtered, rec)
			}
		}
		fs.recovered = filtered
	}
	_ = os.Remove(fs.stageMetaPath(id))
	if err := os.Remove(fs.stageDataPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// StagingStats returns a snapshot of local staging cache usage.
func (fs *FS) StagingStats() StagingStats {
	fs.stagingMu.Lock()
	defer fs.stagingMu.Unlock()
	return StagingStats{
		Bytes:         fs.stagingUsage,
		Limit:         fs.stagingQuota,
		ActiveHandles: len(fs.activeWrites),
		Recovered:     len(fs.recovered),
	}
}

func (fs *FS) reserveStaging(delta int64) error {
	if delta <= 0 {
		return nil
	}
	fs.stagingMu.Lock()
	defer fs.stagingMu.Unlock()
	if fs.stagingQuota > 0 && fs.stagingUsage+delta > fs.stagingQuota {
		return ErrNoSpace
	}
	fs.stagingUsage += delta
	return nil
}

func (fs *FS) releaseStaging(delta int64) {
	if delta <= 0 {
		return
	}
	fs.stagingMu.Lock()
	fs.releaseStagingLocked(delta)
	fs.stagingMu.Unlock()
}

func (fs *FS) releaseStagingLocked(delta int64) {
	fs.stagingUsage -= delta
	if fs.stagingUsage < 0 {
		fs.stagingUsage = 0
	}
}

// WriteHandle is one open copy-on-write staged file. Reads observe local
// writes; Flush/Close commit through the provider with the captured version.
type WriteHandle struct {
	fs          *FS
	virtualPath string
	id          string
	dataPath    string
	metaPath    string
	file        *os.File
	createdAt   time.Time

	mu           sync.Mutex
	size         int64
	expectedSize int64
	exists       bool
	materialized bool
	dirty        bool
	closed       bool
	pre          WritePrecondition
}

// OpenWrite opens a staged write handle. Reads and writes go to a local
// copy-on-write file; Flush/Close send complete content to the provider.
func (fs *FS) OpenWrite(ctx context.Context, virtualPath string, opts OpenWriteOptions) (*WriteHandle, error) {
	if err := fs.requireWritable(); err != nil {
		return nil, err
	}
	if fs.stagingDir == "" {
		return nil, ErrNoStaging
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return nil, err
	}
	if v == "/" {
		return nil, ErrIsDir
	}
	var entry provider.Entry
	exists := false
	statEntry, statErr := fs.Stat(ctx, v)
	switch {
	case statErr == nil:
		if statEntry.IsDir {
			return nil, ErrIsDir
		}
		if opts.Exclusive {
			return nil, ErrConflict
		}
		exists = true
		entry = statEntry
	case errors.Is(statErr, os.ErrNotExist):
		if !opts.Create {
			return nil, statErr
		}
	case statErr != nil:
		return nil, statErr
	}
	var pre WritePrecondition
	if exists {
		version, err := fs.Version(ctx, v)
		if err != nil {
			return nil, err
		}
		pre = WritePrecondition{ModTime: version.ModTime, ETag: version.ETag}
	} else {
		pre = WritePrecondition{CreateOnly: true}
	}
	id, err := newStageID()
	if err != nil {
		return nil, err
	}
	dataPath := fs.stageDataPath(id)
	metaPath := fs.stageMetaPath(id)
	file, err := os.OpenFile(dataPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	now := fs.nowTime()
	h := &WriteHandle{
		fs:           fs,
		virtualPath:  v,
		id:           id,
		dataPath:     dataPath,
		metaPath:     metaPath,
		file:         file,
		createdAt:    now,
		exists:       exists,
		materialized: !exists || opts.Truncate,
		dirty:        !exists || opts.Truncate,
		pre:          pre,
		expectedSize: entry.Size,
	}
	fs.stagingMu.Lock()
	fs.activeWrites[h] = struct{}{}
	fs.stagingMu.Unlock()
	if h.dirty {
		if err := h.writeMetaLocked(); err != nil {
			_ = h.Discard()
			return nil, err
		}
	}
	return h, nil
}

// Path returns the virtual path bound to this handle.
func (h *WriteHandle) Path() string { return h.virtualPath }

// Size returns the current staged size.
func (h *WriteHandle) Size() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.size
}

// Dirty reports whether the handle has changes not yet committed.
func (h *WriteHandle) Dirty() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dirty
}

func (h *WriteHandle) writeMetaLocked() error {
	rec := StagingRecord{
		ID:          h.id,
		VirtualPath: h.virtualPath,
		Size:        h.size,
		CreateOnly:  h.pre.CreateOnly,
		ModTime:     h.pre.ModTime,
		ETag:        h.pre.ETag,
		CreatedAt:   h.createdAt,
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(h.fs.stagingDir, ".meta-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_ = tmp.Chmod(0o600)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, h.metaPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func (h *WriteHandle) removeMetaLocked() {
	_ = os.Remove(h.metaPath)
}

func (h *WriteHandle) clearStagingLocked() {
	_ = os.Remove(h.metaPath)
	_ = os.Remove(h.dataPath)
}

func (h *WriteHandle) ensureMaterializedLocked(ctx context.Context) error {
	if h.materialized {
		return nil
	}
	entry, err := h.fs.Stat(ctx, h.virtualPath)
	if err != nil {
		return err
	}
	size := entry.Size
	if size > 0 {
		if err := h.fs.reserveStaging(size); err != nil {
			return err
		}
	}
	src, err := h.fs.Open(ctx, h.virtualPath)
	if err != nil {
		if size > 0 {
			h.fs.releaseStaging(size)
		}
		return err
	}
	defer src.Close()
	offset := int64(0)
	for offset < size {
		n := int64(256 << 10)
		if size-offset < n {
			n = size - offset
		}
		data, err := src.Read(ctx, offset, int(n))
		if err != nil {
			_ = h.file.Truncate(0)
			if size > 0 {
				h.fs.releaseStaging(size)
			}
			return err
		}
		if len(data) == 0 {
			_ = h.file.Truncate(0)
			if size > 0 {
				h.fs.releaseStaging(size)
			}
			return io.ErrUnexpectedEOF
		}
		if _, err := h.file.WriteAt(data, offset); err != nil {
			_ = h.file.Truncate(0)
			if size > 0 {
				h.fs.releaseStaging(size)
			}
			return err
		}
		offset += int64(len(data))
	}
	h.size = size
	h.materialized = true
	return nil
}

func (h *WriteHandle) ReadAt(ctx context.Context, dst []byte, off int64) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, ErrInvalidPath
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return 0, os.ErrClosed
	}
	if err := h.ensureMaterializedLocked(ctx); err != nil {
		return 0, err
	}
	if len(dst) == 0 {
		if off >= h.size {
			return 0, io.EOF
		}
		return 0, nil
	}
	if off >= h.size {
		return 0, io.EOF
	}
	return h.file.ReadAt(dst, off)
}

// Read returns up to size bytes at off from the staged content.
func (h *WriteHandle) Read(ctx context.Context, off int64, size int) ([]byte, error) {
	if size <= 0 {
		return []byte{}, nil
	}
	buf := make([]byte, size)
	n, err := h.ReadAt(ctx, buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:n], nil
}

func (h *WriteHandle) WriteAt(ctx context.Context, p []byte, off int64) (int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if off < 0 {
		return 0, ErrInvalidPath
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return 0, os.ErrClosed
	}
	if err := h.ensureMaterializedLocked(ctx); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	end := off + int64(len(p))
	newSize := h.size
	if end > newSize {
		newSize = end
	}
	delta := newSize - h.size
	if delta > 0 {
		if err := h.fs.reserveStaging(delta); err != nil {
			return 0, err
		}
	}
	n, err := h.file.WriteAt(p, off)
	if err != nil {
		if delta > 0 {
			h.fs.releaseStaging(delta)
		}
		return n, err
	}
	h.size = newSize
	h.dirty = true
	if err := h.writeMetaLocked(); err != nil {
		return n, err
	}
	return n, nil
}

// Truncate resizes the staged file, zero-extending or discarding content.
func (h *WriteHandle) Truncate(ctx context.Context, size int64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if size < 0 {
		return ErrInvalidPath
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	if h.exists && !h.materialized && size == 0 {
		if err := h.file.Truncate(0); err != nil {
			return err
		}
		h.size = 0
		h.materialized = true
	} else {
		if err := h.ensureMaterializedLocked(ctx); err != nil {
			return err
		}
		delta := size - h.size
		if delta > 0 {
			if err := h.fs.reserveStaging(delta); err != nil {
				return err
			}
		}
		if err := h.file.Truncate(size); err != nil {
			if delta > 0 {
				h.fs.releaseStaging(delta)
			}
			return err
		}
		if delta < 0 {
			h.fs.releaseStaging(-delta)
		}
		h.size = size
	}
	h.dirty = true
	return h.writeMetaLocked()
}

func (h *WriteHandle) flushLocked(ctx context.Context) error {
	if !h.dirty {
		return nil
	}
	if err := h.file.Sync(); err != nil {
		return err
	}
	if err := h.fs.WriteFile(ctx, h.virtualPath, h.file, h.size, h.pre); err != nil {
		return err
	}
	if version, err := h.fs.Version(ctx, h.virtualPath); err == nil {
		h.pre = WritePrecondition{ModTime: version.ModTime, ETag: version.ETag}
	}
	h.exists = true
	h.materialized = true
	h.dirty = false
	h.removeMetaLocked()
	return nil
}

// Flush commits the staged content to the provider. On conflict or failure the
// staged content and recovery metadata are preserved for a later retry.
func (h *WriteHandle) Flush(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return os.ErrClosed
	}
	return h.flushLocked(ctx)
}

// Close flushes dirty content and cleans staging files on success. On failure
// it preserves staging files for crash recovery and returns the error.
func (h *WriteHandle) Close(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	var flushErr error
	if h.dirty {
		flushErr = h.flushLocked(ctx)
	}
	h.closed = true
	file := h.file
	h.file = nil
	size := h.size
	if flushErr == nil {
		h.removeMetaLocked()
	}
	h.mu.Unlock()
	if file != nil {
		_ = file.Close()
	}
	if flushErr == nil {
		h.mu.Lock()
		_ = os.Remove(h.dataPath)
		h.mu.Unlock()
	}
	h.fs.stagingMu.Lock()
	delete(h.fs.activeWrites, h)
	if flushErr == nil {
		h.fs.releaseStagingLocked(size)
	}
	h.fs.stagingMu.Unlock()
	return flushErr
}

// Discard closes the handle without committing and removes staging files.
func (h *WriteHandle) Discard() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	h.dirty = false
	file := h.file
	h.file = nil
	size := h.size
	h.mu.Unlock()
	if file != nil {
		_ = file.Close()
	}
	h.mu.Lock()
	h.clearStagingLocked()
	h.mu.Unlock()
	h.fs.stagingMu.Lock()
	delete(h.fs.activeWrites, h)
	h.fs.releaseStagingLocked(size)
	h.fs.stagingMu.Unlock()
	return nil
}

// FlushWrites attempts to flush all active staged handles, returning any
// conflict/transport errors while leaving failed handles recoverable.
func (fs *FS) FlushWrites(ctx context.Context) error {
	fs.stagingMu.Lock()
	handles := make([]*WriteHandle, 0, len(fs.activeWrites))
	for h := range fs.activeWrites {
		handles = append(handles, h)
	}
	fs.stagingMu.Unlock()
	var errs []error
	for _, h := range handles {
		if err := h.Flush(ctx); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", h.virtualPath, err))
		}
	}
	return errors.Join(errs...)
}
