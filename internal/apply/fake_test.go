package apply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/compare"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

// testEnv wires a local provider, temp roots and a real SQLite store.
type testEnv struct {
	root     string
	left     string
	right    string
	backup   string
	cache    string
	store    *store.Store
	local    *local.Provider
	reg      *provider.Registry
	resolver compare.Resolver
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	root := t.TempDir()
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	backup := filepath.Join(root, "backups")
	cache := filepath.Join(root, "cache")
	for _, d := range []string{left, right} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(filepath.Join(root, "ops.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	reg := provider.NewRegistry()
	lp := local.New(nil)
	reg.Register(lp)
	return &testEnv{
		root: root, left: left, right: right, backup: backup, cache: cache,
		store: st, local: lp, reg: reg, resolver: compare.FromRegistry(reg),
	}
}

func (e *testEnv) opts(batchID string) Options {
	return Options{
		Recorder:    e.store,
		BackupDir:   e.backup,
		CacheDir:    e.cache,
		BatchID:     batchID,
		Concurrency: 2,
		RetryDelay:  time.Millisecond,
	}
}

func (e *testEnv) planLocal(t *testing.T, cmpOpts compare.Options, planOpts PlanOptions) (*Plan, *compare.Result) {
	t.Helper()
	plan, res, err := CompareAndPlan(context.Background(), e.resolver,
		compare.Side{HostID: provider.LocalHostID, Path: e.left},
		compare.Side{HostID: provider.LocalHostID, Path: e.right},
		LeftToRight, cmpOpts, planOpts)
	if err != nil {
		t.Fatal(err)
	}
	return plan, res
}

func writeFile(t *testing.T, p string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func batchLogs(t *testing.T, st *store.Store, batchID string) []store.OperationRecord {
	t.Helper()
	recs, err := st.ListOperationsByBatch(context.Background(), batchID)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func metaOf(t *testing.T, rec store.OperationRecord) OperationMeta {
	t.Helper()
	var meta OperationMeta
	if err := json.Unmarshal([]byte(rec.MetaJSON), &meta); err != nil {
		t.Fatalf("meta json %q: %v", rec.MetaJSON, err)
	}
	return meta
}

// slowSourceProvider blocks the first Read after yielding a small prefix until
// the read context is canceled, letting tests exercise cancel cleanup.
type slowSourceProvider struct {
	provider.FileProvider

	id     provider.HostID
	path   string
	entry  provider.Entry
	data   []byte
	opened chan struct{}
	once   sync.Once
}

func newSlowSourceProvider(id provider.HostID, p string, data []byte) *slowSourceProvider {
	return &slowSourceProvider{
		id:   id,
		path: p,
		data: data,
		entry: provider.Entry{
			HostID: id, Path: p, Name: path.Base(p), Size: int64(len(data)),
			Mode: 0o644, ModTime: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC),
		},
		opened: make(chan struct{}),
	}
}

func (s *slowSourceProvider) HostID() provider.HostID { return s.id }
func (s *slowSourceProvider) DisplayName() string     { return string(s.id) }
func (s *slowSourceProvider) Kind() string            { return "fake" }
func (s *slowSourceProvider) HomeDir() string         { return "/" }
func (s *slowSourceProvider) Online() bool            { return true }
func (s *slowSourceProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true}
}
func (s *slowSourceProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	if p != s.path {
		return provider.Entry{}, os.ErrNotExist
	}
	return s.entry, nil
}
func (s *slowSourceProvider) OpenRead(ctx context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if p != s.path {
		return nil, 0, os.ErrNotExist
	}
	s.once.Do(func() { close(s.opened) })
	return &slowCtxReader{ctx: ctx, data: s.data}, int64(len(s.data)), nil
}
func (s *slowSourceProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrUnsupported
}
func (s *slowSourceProvider) Mkdir(context.Context, string) error { return provider.ErrUnsupported }
func (s *slowSourceProvider) Rename(context.Context, string, string) error {
	return provider.ErrUnsupported
}
func (s *slowSourceProvider) Copy(context.Context, string, string) error {
	return provider.ErrUnsupported
}
func (s *slowSourceProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrUnsupported
}
func (s *slowSourceProvider) DeletePermanent(context.Context, string) error {
	return provider.ErrUnsupported
}
func (s *slowSourceProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return nil, provider.ErrUnsupported
}

type slowCtxReader struct {
	ctx    context.Context
	data   []byte
	pos    int
	waited bool
}

func (r *slowCtxReader) Read(p []byte) (int, error) {
	if r.pos == 0 && len(r.data) > 0 {
		n := copy(p, r.data[:min(8, len(r.data))])
		r.pos += n
		return n, nil
	}
	if !r.waited {
		r.waited = true
		<-r.ctx.Done()
		return 0, r.ctx.Err()
	}
	return 0, r.ctx.Err()
}
func (r *slowCtxReader) Close() error { return nil }

// failingReadProvider delegates to local.Provider but fails OpenRead for paths
// containing failSubstr, recording how many attempts happened.
type failingReadProvider struct {
	*local.Provider

	host       provider.HostID
	failSubstr string
	failCalls  atomic.Int64
}

func (p *failingReadProvider) HostID() provider.HostID { return p.host }
func (p *failingReadProvider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	if p.failSubstr != "" && strings.Contains(path, p.failSubstr) {
		p.failCalls.Add(1)
		return nil, 0, errors.New("simulated read failure")
	}
	return p.Provider.OpenRead(ctx, path, r)
}

// hashLiarProvider delegates to local.Provider with a custom HostID and returns
// a wrong SHA-256 digest for targetPath on the configured call window.
type hashLiarProvider struct {
	*local.Provider

	host     provider.HostID
	target   string
	mu       sync.Mutex
	calls    int
	failFrom int
	failFor  int // -1 = every call >= failFrom
}

func (p *hashLiarProvider) HostID() provider.HostID { return p.host }
func (p *hashLiarProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true, Hash: true}
}
func (p *hashLiarProvider) resetCalls(failFrom, failFor int) {
	p.mu.Lock()
	p.calls = 0
	p.failFrom = failFrom
	p.failFor = failFor
	p.mu.Unlock()
}
func (p *hashLiarProvider) Hash(ctx context.Context, path string) (provider.HashResult, error) {
	res, err := p.Provider.Hash(ctx, path)
	if err != nil {
		return provider.HashResult{}, err
	}
	lie := false
	p.mu.Lock()
	if path == p.target {
		p.calls++
		if p.calls >= p.failFrom && (p.failFor < 0 || p.calls < p.failFrom+p.failFor) {
			lie = true
		}
	}
	p.mu.Unlock()
	if lie {
		res.Digest = strings.Repeat("de", 32)
		res.Reason = "simulated wrong digest"
	}
	return res, nil
}

// fakeRemoteProvider is a temp-dir backed remote provider with resumable upload
// sessions and controlled commit corruption for checksum retry tests.
type fakeRemoteProvider struct {
	id     provider.HostID
	root   string
	mu     sync.Mutex
	nextID int
	// corruptRemaining > 0 corrupts that many commits; -1 corrupts every commit.
	corruptRemaining int
	commits          int
	sessions         map[string]string
}

func newFakeRemoteProvider(t *testing.T, id provider.HostID) *fakeRemoteProvider {
	t.Helper()
	root := t.TempDir()
	return &fakeRemoteProvider{id: id, root: root, sessions: make(map[string]string)}
}

func (f *fakeRemoteProvider) hostPath(p string) string {
	clean := path.Clean("/" + p)
	return filepath.Join(f.root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
}
func (f *fakeRemoteProvider) HostID() provider.HostID { return f.id }
func (f *fakeRemoteProvider) DisplayName() string     { return string(f.id) }
func (f *fakeRemoteProvider) Kind() string            { return "daemon" }
func (f *fakeRemoteProvider) HomeDir() string         { return "/" }
func (f *fakeRemoteProvider) Online() bool            { return true }
func (f *fakeRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true, ResumableUpload: true}
}
func (f *fakeRemoteProvider) ListDir(_ context.Context, p string) ([]provider.Entry, error) {
	hp := f.hostPath(p)
	ents, err := os.ReadDir(hp)
	if err != nil {
		return nil, err
	}
	out := make([]provider.Entry, 0, len(ents))
	for _, de := range ents {
		info, err := de.Info()
		if err != nil {
			continue
		}
		clean := path.Clean("/" + p)
		out = append(out, provider.Entry{
			HostID: f.id, Path: path.Join(clean, de.Name()), Name: de.Name(),
			IsDir: info.IsDir(), Size: info.Size(), Mode: uint32(info.Mode().Perm()), ModTime: info.ModTime(),
		})
	}
	return out, nil
}
func (f *fakeRemoteProvider) Stat(_ context.Context, p string) (provider.Entry, error) {
	hp := f.hostPath(p)
	info, err := os.Lstat(hp)
	if err != nil {
		return provider.Entry{}, err
	}
	clean := path.Clean("/" + p)
	return provider.Entry{
		HostID: f.id, Path: clean, Name: path.Base(clean), IsDir: info.IsDir(),
		Size: info.Size(), Mode: uint32(info.Mode().Perm()), ModTime: info.ModTime(),
	}, nil
}
func (f *fakeRemoteProvider) OpenRead(_ context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	file, err := os.Open(f.hostPath(p))
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if r.Offset > 0 {
		if _, err := file.Seek(r.Offset, io.SeekStart); err != nil {
			file.Close()
			return nil, 0, err
		}
	}
	return file, info.Size(), nil
}
func (f *fakeRemoteProvider) WriteFile(_ context.Context, p string, r io.Reader, _ time.Time) error {
	hp := f.hostPath(p)
	if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
		return err
	}
	out, err := os.Create(hp)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, r)
	return err
}
func (f *fakeRemoteProvider) Mkdir(_ context.Context, p string) error {
	return os.MkdirAll(f.hostPath(p), 0o755)
}
func (f *fakeRemoteProvider) Rename(_ context.Context, oldP, newP string) error {
	return os.Rename(f.hostPath(oldP), f.hostPath(newP))
}
func (f *fakeRemoteProvider) Copy(context.Context, string, string) error {
	return provider.ErrUnsupported
}
func (f *fakeRemoteProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrUnsupported
}
func (f *fakeRemoteProvider) DeletePermanent(_ context.Context, p string) error {
	return os.RemoveAll(f.hostPath(p))
}
func (f *fakeRemoteProvider) BeginOrResumeUpload(_ context.Context, sessionID, targetPath string, _ int64, _ uint32, _ time.Time) (provider.UploadSessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sessionID != "" {
		if stage, ok := f.sessions[sessionID]; ok {
			if info, err := os.Stat(stage); err == nil {
				return provider.UploadSessionInfo{SessionID: sessionID, Offset: info.Size()}, nil
			}
		}
	}
	f.nextID++
	sid := fmt.Sprintf("sess-%d", f.nextID)
	stage := f.hostPath(targetPath) + ".stage." + sid
	if err := os.MkdirAll(filepath.Dir(stage), 0o755); err != nil {
		return provider.UploadSessionInfo{}, err
	}
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return provider.UploadSessionInfo{}, err
	}
	f.sessions[sid] = stage
	return provider.UploadSessionInfo{SessionID: sid}, nil
}
func (f *fakeRemoteProvider) WriteUploadChunk(ctx context.Context, sessionID, targetPath string, offset int64, data io.Reader, length int64) (int64, error) {
	if err := ctx.Err(); err != nil {
		return offset, err
	}
	f.mu.Lock()
	stage := f.sessions[sessionID]
	f.mu.Unlock()
	if stage == "" {
		return offset, errors.New("unknown upload session")
	}
	file, err := os.OpenFile(stage, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return offset, err
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return offset, err
	}
	n, err := io.Copy(file, io.LimitReader(data, length))
	return offset + n, err
}
func (f *fakeRemoteProvider) CommitUpload(ctx context.Context, sessionID, targetPath string, _ bool, mode uint32, modTime time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	stage := f.sessions[sessionID]
	delete(f.sessions, sessionID)
	corrupt := false
	if f.corruptRemaining < 0 {
		corrupt = true
	} else if f.corruptRemaining > 0 {
		f.corruptRemaining--
		corrupt = true
	}
	f.mu.Unlock()
	if stage == "" {
		return errors.New("unknown upload session")
	}
	defer os.Remove(stage)
	data, err := os.ReadFile(stage)
	if err != nil {
		return err
	}
	if corrupt && len(data) > 0 {
		data[0] ^= 0xff
	}
	hp := f.hostPath(targetPath)
	if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(hp, data, 0o644); err != nil {
		return err
	}
	if mode != 0 {
		_ = os.Chmod(hp, os.FileMode(mode&0o777))
	}
	if !modTime.IsZero() {
		_ = os.Chtimes(hp, modTime, modTime)
	}
	f.mu.Lock()
	f.commits++
	f.mu.Unlock()
	return nil
}
func (f *fakeRemoteProvider) AbortUpload(_ context.Context, sessionID, _ string) error {
	f.mu.Lock()
	stage := f.sessions[sessionID]
	delete(f.sessions, sessionID)
	f.mu.Unlock()
	if stage != "" {
		_ = os.Remove(stage)
	}
	return nil
}
func (f *fakeRemoteProvider) commitCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.commits
}
func (f *fakeRemoteProvider) setCorruptRemaining(n int) {
	f.mu.Lock()
	f.corruptRemaining = n
	f.mu.Unlock()
}

type failingRecorder struct{}

func (failingRecorder) InsertOperation(context.Context, store.OperationRecord) (int64, error) {
	return 0, errors.New("recorder unavailable")
}

type resolverFunc func(provider.HostID) (provider.FileProvider, error)

func (f resolverFunc) Resolve(id provider.HostID) (provider.FileProvider, error) { return f(id) }
