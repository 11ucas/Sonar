package mobile

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"runtime"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

// SharedDocuments is implemented by the Android filesystem adapter (SAF roots
// plus optional read-only MediaStore collections) and the iOS document provider
// adapter. All paths are virtual and descriptors transfer ownership to Go.
type SharedDocuments interface {
	ListJSON(path string) (string, error)
	StatJSON(path string) (string, error)
	AccessVersion(path string) (int64, error)
	OpenReadFD(path string) (int64, error)
	FavoritesJSON() (string, error)
	SaveNewFile(path, stagingFile string, access *ShareAccess) error
	MakeDirectory(path string) error
	RenameDocument(oldPath, newPath string) error
	DeleteFile(path string) error
}

// ShareAccess lets mobile adapters abort publishing files after cancellation or revocation.
type ShareAccess struct {
	check func() error
}

func (a *ShareAccess) Cancelled() bool { return a.check() != nil }

type sharedFS struct {
	docs     SharedDocuments
	stageDir string
}

var _ provider.FileProvider = (*sharedFS)(nil)
var _ provider.SafeFileProvider = (*sharedFS)(nil)
var _ provider.HostFavoritesProvider = (*sharedFS)(nil)
var _ provider.ReadOnlyPathProvider = (*sharedFS)(nil)

func (*sharedFS) HostID() provider.HostID { return provider.LocalHostID }
func (*sharedFS) DisplayName() string {
	if runtime.GOOS == "ios" {
		return "iOS"
	}
	return "Android"
}
func (*sharedFS) Kind() string    { return "local" }
func (*sharedFS) HomeDir() string { return "/" }
func (*sharedFS) Online() bool    { return true }
func (*sharedFS) HostOS() string  { return "" }
func (*sharedFS) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true, SafeMutations: true, AndroidShare: true}
}

// HostFavorites exposes Android sidebar locations (home plus enabled read-only
// media collections) to the daemon's /v1/info response.
func (s *sharedFS) HostFavorites() ([]provider.Favorite, bool) {
	raw, err := s.docs.FavoritesJSON()
	if err != nil {
		return nil, false
	}
	var out []provider.Favorite
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, false
	}
	return out, true
}

// IsReadOnlyPath reports whether p falls under a read-only location advertised
// by the Android adapter.
func (s *sharedFS) IsReadOnlyPath(raw string) bool {
	favs, ok := s.HostFavorites()
	if !ok {
		return false
	}
	clean := path.Clean(raw)
	if clean == "." || clean == "" {
		return false
	}
	for _, fav := range favs {
		if !fav.ReadOnly {
			continue
		}
		base := path.Clean(fav.Path)
		if base == "/" {
			return true
		}
		if clean == base || strings.HasPrefix(clean, strings.TrimSuffix(base, "/")+"/") {
			return true
		}
	}
	return false
}

func (s *sharedFS) rejectReadOnly(paths ...string) error {
	for _, p := range paths {
		if s.IsReadOnlyPath(p) {
			return provider.ErrReadOnly
		}
	}
	return nil
}

func virtualPath(p string, depth int) error {
	if p == "/" && depth == 0 {
		return nil
	}
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p ||
		strings.ContainsAny(p, "\\\x00") || strings.Count(p, "/") < depth {
		return errors.New("invalid shared path")
	}
	return nil
}

func normalizeSharedEntryHidden(e *provider.Entry) {
	if e != nil && !e.IsHidden && strings.HasPrefix(e.Name, ".") {
		e.IsHidden = true
	}
}

func (s *sharedFS) ListDir(ctx context.Context, p string) ([]provider.Entry, error) {
	if err := errors.Join(ctx.Err(), virtualPath(p, 0)); err != nil {
		return nil, err
	}
	raw, err := s.docs.ListJSON(p)
	if err != nil {
		return nil, err
	}
	out := []provider.Entry{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	for i := range out {
		normalizeSharedEntryHidden(&out[i])
	}
	return out, nil
}

func (s *sharedFS) Stat(ctx context.Context, p string) (provider.Entry, error) {
	var out provider.Entry
	if err := errors.Join(ctx.Err(), virtualPath(p, 0)); err != nil {
		return out, err
	}
	raw, err := s.docs.StatJSON(p)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return out, err
	}
	normalizeSharedEntryHidden(&out)
	return out, nil
}

func (s *sharedFS) access(ctx context.Context, p string) (*ShareAccess, error) {
	if err := errors.Join(ctx.Err(), virtualPath(p, 2)); err != nil {
		return nil, err
	}
	version, err := s.docs.AccessVersion(p)
	if err != nil {
		return nil, err
	}
	return &ShareAccess{check: func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := s.docs.AccessVersion(p)
		if err != nil {
			return err
		}
		if current != version {
			return errors.New("the shared directory changed during the operation")
		}
		return nil
	}}, nil
}

func (s *sharedFS) OpenRead(ctx context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	access, err := s.access(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	fd, err := s.docs.OpenReadFD(p)
	if err != nil {
		return nil, 0, err
	}
	f := os.NewFile(uintptr(fd), p)
	if f == nil {
		return nil, 0, errors.New("invalid document file descriptor")
	}
	st, err := f.Stat()
	if err == nil {
		err = access.check()
	}
	if err == nil && !st.Mode().IsRegular() {
		err = errors.New("expected a local file")
	}
	if err == nil && r.Offset > 0 {
		_, err = f.Seek(r.Offset, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	var body io.Reader = f
	if r.Length > 0 {
		body = io.LimitReader(body, r.Length)
	}
	return &guardedReadCloser{guardedReader{body, access.check}, f}, st.Size(), nil
}

func (s *sharedFS) CreateFile(ctx context.Context, p string, source io.Reader) error {
	if err := s.rejectReadOnly(p); err != nil {
		return err
	}
	access, err := s.access(ctx, p)
	if err != nil {
		return err
	}
	stage, err := os.CreateTemp(s.stageDir, "sonar-share-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	_, copyErr := io.Copy(stage, guardedReader{source, access.check})
	if err := errors.Join(copyErr, stage.Close(), access.check()); err != nil {
		return err
	}
	return s.docs.SaveNewFile(p, stage.Name(), access)
}

func (s *sharedFS) WriteFile(ctx context.Context, p string, r io.Reader, expected time.Time) error {
	if !expected.IsZero() {
		return provider.ErrUnsupported
	}
	return s.CreateFile(ctx, p, r)
}

func (s *sharedFS) MkdirSingle(ctx context.Context, p string) error {
	if err := errors.Join(ctx.Err(), virtualPath(p, 2)); err != nil {
		return err
	}
	if err := s.rejectReadOnly(p); err != nil {
		return err
	}
	return s.docs.MakeDirectory(p)
}

func (s *sharedFS) Mkdir(ctx context.Context, p string) error { return s.MkdirSingle(ctx, p) }

func (s *sharedFS) RenameNoReplace(ctx context.Context, oldPath, newPath string) error {
	if err := errors.Join(ctx.Err(), virtualPath(oldPath, 2), virtualPath(newPath, 2)); err != nil {
		return err
	}
	if path.Dir(oldPath) != path.Dir(newPath) {
		return provider.ErrUnsupported
	}
	if err := s.rejectReadOnly(oldPath, newPath); err != nil {
		return err
	}
	return s.docs.RenameDocument(oldPath, newPath)
}

func (s *sharedFS) Rename(ctx context.Context, oldPath, newPath string) error {
	return s.RenameNoReplace(ctx, oldPath, newPath)
}

func (*sharedFS) Copy(context.Context, string, string) error { return provider.ErrUnsupported }

func (*sharedFS) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrUnsupported
}

func (s *sharedFS) RemoveSingle(ctx context.Context, p string) error {
	if err := errors.Join(ctx.Err(), virtualPath(p, 2)); err != nil {
		return err
	}
	if err := s.rejectReadOnly(p); err != nil {
		return err
	}
	if entry, err := s.Stat(ctx, p); err != nil {
		return err
	} else if entry.IsDir {
		return provider.ErrUnsupported
	}
	return s.docs.DeleteFile(p)
}

func (s *sharedFS) DeletePermanent(ctx context.Context, p string) error {
	return s.RemoveSingle(ctx, p)
}

type guardedReader struct {
	reader io.Reader
	check  func() error
}

func (r guardedReader) Read(p []byte) (int, error) {
	if err := r.check(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

type guardedReadCloser struct {
	guardedReader
	io.Closer
}
