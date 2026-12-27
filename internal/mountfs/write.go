package mountfs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

var (
	// ErrReadOnly reports a write attempted on a read-only provider or mount.
	ErrReadOnly = provider.ErrReadOnly
	// ErrConflict reports a version precondition mismatch or existing target.
	ErrConflict = provider.ErrConflict
	// ErrUnsupported reports an operation unsupported by the provider.
	ErrUnsupported = provider.ErrUnsupported
)

// WritePrecondition carries the version captured before replacing a file.
// CreateOnly requests exclusive creation (failing with ErrConflict if the
// target exists). Otherwise ModTime (Connect) or ETag (S3) must be set.
type WritePrecondition struct {
	CreateOnly bool
	ModTime    time.Time
	ETag       string
}

// Version identifies a file version for optimistic conflict detection.
type Version struct {
	ModTime time.Time `json:"modTime,omitempty"`
	Size    int64     `json:"size,omitempty"`
	ETag    string    `json:"etag,omitempty"`
}

type objectUploader interface {
	Upload(ctx context.Context, target string, src io.ReaderAt, size int64, etag string, progress func(int64)) error
	ObjectETag(ctx context.Context, target string) (string, error)
}

// Writable reports whether the underlying provider advertises write support.
func (fs *FS) Writable() bool {
	return fs != nil && fs.p != nil && !fs.forceReadOnly && fs.p.Capabilities().Writable
}

func (fs *FS) requireWritable() error {
	if !fs.Writable() {
		return ErrReadOnly
	}
	return nil
}

// Version returns the optimistic-concurrency token for an existing file.
// Connect/Daemon files use modification time; S3 files use object ETag.
func (fs *FS) Version(ctx context.Context, virtualPath string) (Version, error) {
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return Version{}, err
	}
	entry, err := fs.Stat(ctx, v)
	if err != nil {
		return Version{}, err
	}
	if entry.IsDir {
		return Version{}, ErrIsDir
	}
	version := Version{ModTime: entry.ModTime, Size: entry.Size}
	if fs.mapper.kind == "s3" {
		uploader, ok := fs.p.(objectUploader)
		if !ok {
			return Version{}, ErrUnsupported
		}
		pp, err := fs.mapper.providerPath(v, false)
		if err != nil {
			return Version{}, err
		}
		var etag string
		err = fs.doProvider(ctx, func(actx context.Context) error {
			if err := provider.EnsureOnline(actx, fs.p); err != nil {
				return err
			}
			got, err := uploader.ObjectETag(actx, pp)
			if err != nil {
				return err
			}
			etag = got
			return nil
		})
		if err != nil {
			return Version{}, err
		}
		version.ETag = etag
	}
	return version, nil
}

// WriteFile creates or atomically replaces a file with complete content.
// Commit operations are not blindly retried so a successful remote write is
// never replayed; callers can re-stat and retry explicitly after errors.
func (fs *FS) WriteFile(ctx context.Context, virtualPath string, data io.ReaderAt, size int64, pre WritePrecondition) error {
	if err := fs.requireWritable(); err != nil {
		return err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return err
	}
	if v == "/" {
		return fmt.Errorf("%w: cannot write root", ErrIsDir)
	}
	if data == nil {
		return errors.New("mountfs: nil file data")
	}
	if size < 0 {
		return errors.New("mountfs: negative file size")
	}
	if existing, ok := fs.peekMeta(v); ok && existing.IsDir {
		return ErrIsDir
	}
	pp, err := fs.mapper.providerPath(v, false)
	if err != nil {
		return err
	}
	reader := func() io.Reader {
		return io.NewSectionReader(data, 0, size)
	}
	commitErr := fs.withProviderWrite(ctx, func(actx context.Context) error {
		if fs.mapper.kind == "s3" {
			uploader, ok := fs.p.(objectUploader)
			if !ok {
				return ErrUnsupported
			}
			etag := ""
			if !pre.CreateOnly {
				if pre.ETag == "" {
					return fmt.Errorf("%w: missing S3 version precondition", ErrConflict)
				}
				etag = pre.ETag
			}
			return uploader.Upload(actx, pp, data, size, etag, nil)
		}
		if pre.CreateOnly {
			if safe, ok := fs.p.(provider.SafeFileProvider); ok {
				return safe.CreateFile(actx, pp, reader())
			}
			if _, err := fs.p.Stat(actx, pp); err == nil {
				return ErrConflict
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return fs.p.WriteFile(actx, pp, reader(), time.Time{})
		}
		if pre.ModTime.IsZero() {
			return fmt.Errorf("%w: missing modification-time precondition", ErrConflict)
		}
		return fs.p.WriteFile(actx, pp, reader(), pre.ModTime)
	})
	if commitErr != nil {
		return commitErr
	}
	fs.invalidateAfterMutation(v)
	return nil
}

// Mkdir creates one directory, failing with ErrConflict when it already exists.
func (fs *FS) Mkdir(ctx context.Context, virtualPath string) error {
	if err := fs.requireWritable(); err != nil {
		return err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return err
	}
	if v == "/" {
		return ErrConflict
	}
	pp, err := fs.mapper.providerPath(v, true)
	if err != nil {
		return err
	}
	err = fs.withProviderWrite(ctx, func(actx context.Context) error {
		if fs.mapper.kind != "s3" {
			if safe, ok := fs.p.(provider.SafeFileProvider); ok {
				return safe.MkdirSingle(actx, pp)
			}
		}
		return fs.p.Mkdir(actx, pp)
	})
	if err != nil {
		return err
	}
	fs.invalidateAfterMutation(v)
	return nil
}

// Remove deletes one file or an empty directory. It never recursively deletes.
func (fs *FS) Remove(ctx context.Context, virtualPath string) error {
	if err := fs.requireWritable(); err != nil {
		return err
	}
	v, err := normalizeVirtualPath(virtualPath)
	if err != nil {
		return err
	}
	if v == "/" {
		return ErrInvalidPath
	}
	entry, err := fs.Stat(ctx, v)
	if err != nil {
		return err
	}
	pp, err := fs.mapper.providerPath(v, entry.IsDir)
	if err != nil {
		return err
	}
	err = fs.withProviderWrite(ctx, func(actx context.Context) error {
		if fs.mapper.kind == "s3" {
			return fs.p.DeletePermanent(actx, pp)
		}
		safe, ok := fs.p.(provider.SafeFileProvider)
		if !ok {
			return ErrUnsupported
		}
		return safe.RemoveSingle(actx, pp)
	})
	if err != nil {
		return err
	}
	fs.invalidateAfterMutation(v)
	return nil
}

// Rename renames a file or directory without replacing an existing target.
// S3 has no atomic rename and returns ErrUnsupported.
func (fs *FS) Rename(ctx context.Context, oldPath, newPath string) error {
	if err := fs.requireWritable(); err != nil {
		return err
	}
	oldV, err := normalizeVirtualPath(oldPath)
	if err != nil {
		return err
	}
	newV, err := normalizeVirtualPath(newPath)
	if err != nil {
		return err
	}
	if oldV == "/" || newV == "/" {
		return ErrInvalidPath
	}
	if oldV == newV {
		if _, err := fs.Stat(ctx, oldV); err != nil {
			return err
		}
		return nil
	}
	if fs.mapper.kind == "s3" {
		return ErrUnsupported
	}
	oldPP, err := fs.mapper.providerPath(oldV, false)
	if err != nil {
		return err
	}
	newPP, err := fs.mapper.providerPath(newV, false)
	if err != nil {
		return err
	}
	err = fs.withProviderWrite(ctx, func(actx context.Context) error {
		if safe, ok := fs.p.(provider.SafeFileProvider); ok {
			return safe.RenameNoReplace(actx, oldPP, newPP)
		}
		return fs.p.Rename(actx, oldPP, newPP)
	})
	if err != nil {
		return err
	}
	fs.invalidateAfterMutation(oldV)
	fs.invalidateAfterMutation(newV)
	fs.meta.invalidate(oldV)
	fs.chunks.invalidatePath(oldV)
	return nil
}

// withProviderWrite executes one mutating provider call with timeout and
// concurrency control, without automatic retries (writes must not replay).
func (fs *FS) withProviderWrite(ctx context.Context, fn func(context.Context) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case fs.sem <- struct{}{}:
		defer func() { <-fs.sem }()
	case <-ctx.Done():
		return ctx.Err()
	case <-fs.ctx.Done():
		return fs.ctx.Err()
	}
	actx := ctx
	cancel := func() {}
	if fs.cfg.OpTimeout > 0 {
		actx, cancel = context.WithTimeout(ctx, fs.cfg.OpTimeout)
	}
	defer cancel()
	if err := provider.EnsureOnline(actx, fs.p); err != nil {
		return err
	}
	return fn(actx)
}

func (fs *FS) invalidateAfterMutation(v string) {
	parent := path.Dir(v)
	if parent == "." {
		parent = "/"
	}
	fs.cacheEpoch.Add(1)
	fs.meta.invalidate(v)
	fs.meta.invalidate(parent)
	fs.chunks.invalidatePath(v)
}
