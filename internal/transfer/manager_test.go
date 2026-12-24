package transfer

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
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

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

// fakeRemoteProvider is an in-memory/dir-backed FileProvider implementing
// ResumableUploadProvider and ArchiveTransferProvider for deterministic transfer tests.
type fakeRemoteProvider struct {
	id              provider.HostID
	name            string
	kind            string
	root            string
	supportResume   bool
	supportArchive  bool
	readDelayPerKB  time.Duration
	writeHook       func(offset int64)
	packCount       atomic.Int32
	extractCount    atomic.Int32
	removeArchCount atomic.Int32
	abortCount      atomic.Int32
	corruptWrites   atomic.Bool
	writeChunks     atomic.Int32

	mu       sync.Mutex
	sessions map[string]string // sessionID -> staging file path
}

func newFakeRemote(t *testing.T, id provider.HostID, resume, archive bool) *fakeRemoteProvider {
	t.Helper()
	return &fakeRemoteProvider{
		id:             id,
		name:           string(id),
		kind:           "daemon",
		root:           t.TempDir(),
		supportResume:  resume,
		supportArchive: archive,
		sessions:       make(map[string]string),
	}
}

func (f *fakeRemoteProvider) hostPath(p string) string {
	clean := path.Clean("/" + p)
	return filepath.Join(f.root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
}

func (f *fakeRemoteProvider) HostID() provider.HostID { return f.id }
func (f *fakeRemoteProvider) DisplayName() string     { return f.name }
func (f *fakeRemoteProvider) Kind() string            { return f.kind }
func (f *fakeRemoteProvider) HomeDir() string         { return "/" }
func (f *fakeRemoteProvider) Online() bool            { return true }
func (f *fakeRemoteProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		Readable:        true,
		Writable:        true,
		ResumableUpload: f.supportResume,
		ArchiveTransfer: f.supportArchive,
	}
}

func (f *fakeRemoteProvider) ListDir(ctx context.Context, p string) ([]provider.Entry, error) {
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
		symlink := ""
		if info.Mode()&os.ModeSymlink != 0 {
			symlink = de.Name()
		}
		out = append(out, provider.Entry{
			HostID:  f.id,
			Path:    path.Join(path.Clean("/"+p), de.Name()),
			Name:    de.Name(),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			Mode:    uint32(info.Mode().Perm()),
			ModTime: info.ModTime(),
			Symlink: symlink,
		})
	}
	return out, nil
}

func (f *fakeRemoteProvider) Stat(ctx context.Context, p string) (provider.Entry, error) {
	hp := f.hostPath(p)
	info, err := os.Lstat(hp)
	if err != nil {
		return provider.Entry{}, err
	}
	symlink := ""
	if info.Mode()&os.ModeSymlink != 0 {
		symlink = info.Name()
	}
	return provider.Entry{
		HostID:  f.id,
		Path:    path.Clean("/" + p),
		Name:    info.Name(),
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		Mode:    uint32(info.Mode().Perm()),
		ModTime: info.ModTime(),
		Symlink: symlink,
	}, nil
}

func (f *fakeRemoteProvider) OpenRead(ctx context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	hp := f.hostPath(p)
	file, err := os.Open(hp)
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

func (f *fakeRemoteProvider) WriteFile(ctx context.Context, p string, r io.Reader, _ time.Time) error {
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

func (f *fakeRemoteProvider) Mkdir(ctx context.Context, p string) error {
	return os.MkdirAll(f.hostPath(p), 0o755)
}
func (f *fakeRemoteProvider) Rename(ctx context.Context, oldP, newP string) error {
	return os.Rename(f.hostPath(oldP), f.hostPath(newP))
}
func (f *fakeRemoteProvider) Copy(ctx context.Context, _, _ string) error {
	return provider.ErrUnsupported
}
func (f *fakeRemoteProvider) MoveToTrash(ctx context.Context, _ string) (string, error) {
	return "", provider.ErrUnsupported
}
func (f *fakeRemoteProvider) DeletePermanent(ctx context.Context, p string) error {
	return os.RemoveAll(f.hostPath(p))
}

func (f *fakeRemoteProvider) BeginOrResumeUpload(ctx context.Context, sessionID, targetPath string, totalSize int64, mode uint32, modTime time.Time) (provider.UploadSessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sessionID != "" {
		if stage, ok := f.sessions[sessionID]; ok {
			if info, err := os.Stat(stage); err == nil {
				return provider.UploadSessionInfo{SessionID: sessionID, Offset: info.Size()}, nil
			}
		}
	}
	sid := newTaskID()
	stage := f.hostPath(targetPath) + ".stage." + sid
	if err := os.MkdirAll(filepath.Dir(stage), 0o755); err != nil {
		return provider.UploadSessionInfo{}, err
	}
	f.sessions[sid] = stage
	return provider.UploadSessionInfo{SessionID: sid, Offset: 0}, nil
}

func (f *fakeRemoteProvider) WriteUploadChunk(ctx context.Context, sessionID, targetPath string, offset int64, data io.Reader, length int64) (int64, error) {
	if f.writeHook != nil {
		f.writeHook(offset)
	}
	f.writeChunks.Add(1)
	if f.corruptWrites.Load() {
		buf, rerr := io.ReadAll(data)
		if rerr != nil {
			return offset, rerr
		}
		if len(buf) > 0 {
			buf[0] ^= 0xff
		}
		data = bytes.NewReader(buf)
	}
	f.mu.Lock()
	stage, ok := f.sessions[sessionID]
	f.mu.Unlock()
	if !ok {
		return 0, os.ErrNotExist
	}
	file, err := os.OpenFile(stage, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.Copy(file, data)
	if err != nil {
		return offset, err
	}
	return offset + n, nil
}

func (f *fakeRemoteProvider) CommitUpload(ctx context.Context, sessionID, targetPath string, overwrite bool, mode uint32, modTime time.Time) error {
	f.mu.Lock()
	stage, ok := f.sessions[sessionID]
	delete(f.sessions, sessionID)
	f.mu.Unlock()
	if !ok {
		return os.ErrNotExist
	}
	hp := f.hostPath(targetPath)
	if err := os.MkdirAll(filepath.Dir(hp), 0o755); err != nil {
		return err
	}
	if mode != 0 {
		_ = os.Chmod(stage, os.FileMode(mode&0o777))
	}
	if !modTime.IsZero() && modTime.Unix() > 0 {
		_ = os.Chtimes(stage, modTime, modTime)
	}
	return os.Rename(stage, hp)
}

func (f *fakeRemoteProvider) AbortUpload(ctx context.Context, sessionID, targetPath string) error {
	f.abortCount.Add(1)
	f.mu.Lock()
	stage, ok := f.sessions[sessionID]
	delete(f.sessions, sessionID)
	f.mu.Unlock()
	if ok {
		_ = os.Remove(stage)
	}
	return nil
}

func (f *fakeRemoteProvider) SupportsArchiveTransfer(ctx context.Context) bool {
	return f.supportArchive
}

func (f *fakeRemoteProvider) ArchiveTempPath(destDir, taskID string) string {
	return path.Join(path.Clean("/"+destDir), ".sonar-pkg-"+taskID+".tar.gz")
}

func (f *fakeRemoteProvider) PackArchive(ctx context.Context, baseDir string, relPaths []string, archivePath string) (int64, error) {
	f.packCount.Add(1)
	var entries []PackEntry
	baseHost := f.hostPath(baseDir)
	for _, rel := range relPaths {
		root := filepath.Join(baseHost, filepath.FromSlash(rel))
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			r, err := filepath.Rel(baseHost, p)
			if err != nil {
				return err
			}
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil
			}
			entries = append(entries, PackEntry{
				SourcePath: p,
				ArchiveRel: filepath.ToSlash(r),
				IsDir:      info.IsDir(),
				Size:       info.Size(),
				Mode:       uint32(info.Mode().Perm()),
				ModTime:    info.ModTime(),
			})
			return nil
		})
		if err != nil {
			return 0, err
		}
	}
	return PackTarGz(ctx, entries, f.hostPath(archivePath), nil)
}

func (f *fakeRemoteProvider) ExtractArchive(ctx context.Context, archivePath, destDir string) error {
	f.extractCount.Add(1)
	_, err := ExtractTarGz(ctx, f.hostPath(archivePath), f.hostPath(destDir), ConflictOverwrite, nil, nil)
	return err
}

func (f *fakeRemoteProvider) RemoveArchive(ctx context.Context, archivePath string) error {
	f.removeArchCount.Add(1)
	return os.Remove(f.hostPath(archivePath))
}

func waitTaskTerminal(t *testing.T, m *Manager, id string) TaskView {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		v, ok := m.Get(id)
		if ok && v.Status.IsTerminal() {
			return v
		}
		time.Sleep(20 * time.Millisecond)
	}
	v, _ := m.Get(id)
	t.Fatalf("timeout waiting for task %s (status=%s, err=%s)", id, v.Status, v.ErrorMsg)
	return TaskView{}
}

func TestArchiveUploadAndDownloadOver50Files(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-1", true, true)
	reg.Register(rem)

	mgr := NewManager(reg, st, Options{CacheDir: t.TempDir()})
	defer mgr.Close()

	// Create 60 local files + 1 empty dir + 1 junk .DS_Store + 1 symlink.
	srcDir := filepath.Join(t.TempDir(), "bundle")
	if err := os.MkdirAll(filepath.Join(srcDir, "empty-sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		p := filepath.Join(srcDir, fmt.Sprintf("file-%02d.txt", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("hello-%d", i)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(srcDir, ".DS_Store"), []byte("junk"), 0o644)
	_ = os.Symlink(filepath.Join(srcDir, "file-00.txt"), filepath.Join(srcDir, "link.txt"))

	// 1. Archive Upload (>50 files).
	tv, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcDir},
		DestDir:      "/uploads",
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTaskTerminal(t, mgr, tv.ID)
	if done.Status != StatusCompleted {
		t.Fatalf("upload status=%s err=%s", done.Status, done.ErrorMsg)
	}
	if !done.ArchiveMode {
		t.Fatalf("expected ArchiveMode=true for 60 files")
	}
	if done.SkippedSymlinks != 1 {
		t.Fatalf("expected 1 skipped symlink, got %d", done.SkippedSymlinks)
	}
	if rem.extractCount.Load() != 1 || rem.removeArchCount.Load() != 1 {
		t.Fatalf("expected remote extract=1 remove=1, got extract=%d remove=%d", rem.extractCount.Load(), rem.removeArchCount.Load())
	}
	// Verify file content, empty dir, no .DS_Store, no symlink.
	got, err := os.ReadFile(rem.hostPath("/uploads/bundle/file-59.txt"))
	if err != nil || string(got) != "hello-59" {
		t.Fatalf("unexpected uploaded file: %q, err=%v", string(got), err)
	}
	if _, err := os.Stat(rem.hostPath("/uploads/bundle/empty-sub")); err != nil {
		t.Fatalf("expected empty dir preserved: %v", err)
	}
	if _, err := os.Stat(rem.hostPath("/uploads/bundle/.DS_Store")); !os.IsNotExist(err) {
		t.Fatalf("expected .DS_Store filtered out")
	}
	if _, err := os.Lstat(rem.hostPath("/uploads/bundle/link.txt")); !os.IsNotExist(err) {
		t.Fatalf("expected symlink skipped")
	}

	// 2. Archive Download (>50 files).
	dlDir := t.TempDir()
	tv2, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: rem.HostID(),
		DestHostID:   provider.LocalHostID,
		SourcePaths:  []string{"/uploads/bundle"},
		DestDir:      dlDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	done2 := waitTaskTerminal(t, mgr, tv2.ID)
	if done2.Status != StatusCompleted || !done2.ArchiveMode {
		t.Fatalf("download status=%s archive=%v err=%s", done2.Status, done2.ArchiveMode, done2.ErrorMsg)
	}
	if rem.packCount.Load() != 1 || rem.removeArchCount.Load() != 2 {
		t.Fatalf("expected pack=1 remove=2, got pack=%d remove=%d", rem.packCount.Load(), rem.removeArchCount.Load())
	}
	got2, err := os.ReadFile(filepath.Join(dlDir, "bundle", "file-42.txt"))
	if err != nil || string(got2) != "hello-42" {
		t.Fatalf("unexpected downloaded file: %q, err=%v", string(got2), err)
	}
}

func TestPauseResumeAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "resume.db")
	cacheDir := t.TempDir()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-r", true, false)
	reg.Register(rem)

	// 3.5 MiB local file so upload spans 4 chunks (DefaultChunkSize = 1 MiB).
	payload := bytes.Repeat([]byte("A"), 3*1024*1024+512*1024)
	srcPath := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(srcPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	pausedCh := make(chan struct{}, 1)
	var mgr1 *Manager
	var taskID atomic.Value
	var once sync.Once
	rem.writeHook = func(offset int64) {
		if offset >= DefaultChunkSize {
			once.Do(func() {
				go func() {
					for taskID.Load() == nil {
						time.Sleep(time.Millisecond)
					}
					_ = mgr1.Pause(taskID.Load().(string))
					pausedCh <- struct{}{}
				}()
				time.Sleep(100 * time.Millisecond)
			})
		}
	}

	mgr1 = NewManager(reg, st, Options{CacheDir: cacheDir})
	tv, err := mgr1.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcPath},
		DestDir:      "/resumed",
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID.Store(tv.ID)

	select {
	case <-pausedCh:
	case <-time.After(10 * time.Second):
		t.Fatal("timeout waiting for pause trigger")
	}

	// Wait until paused state is recorded.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		v, _ := mgr1.Get(tv.ID)
		if v.Status == StatusPaused {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mgr1.Close()
	st.Close()

	// Simulate app restart: reopen store & new Manager, clear writeHook, resume!
	rem.writeHook = nil
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	mgr2 := NewManager(reg, st2, Options{CacheDir: cacheDir})
	defer mgr2.Close()

	v, ok := mgr2.Get(tv.ID)
	if !ok || v.Status != StatusPaused {
		t.Fatalf("expected paused task restored after restart, got ok=%v status=%s", ok, v.Status)
	}
	if v.TransferredBytes == 0 {
		t.Fatalf("expected non-zero checkpoint progress before resume")
	}

	if err := mgr2.Resume(tv.ID); err != nil {
		t.Fatal(err)
	}
	done := waitTaskTerminal(t, mgr2, tv.ID)
	if done.Status != StatusCompleted {
		t.Fatalf("resumed upload failed: status=%s err=%s", done.Status, done.ErrorMsg)
	}
	got, err := os.ReadFile(rem.hostPath("/resumed/big.bin"))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("resumed payload mismatch: got %d bytes, err=%v", len(got), err)
	}
}

func TestExtractTarGzZipSlipRejected(t *testing.T) {
	archPath := filepath.Join(t.TempDir(), "evil.tar.gz")
	f, err := os.Create(archPath)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg,
		Name:     "../../escape.txt",
		Size:     4,
		Mode:     0o644,
	})
	_, _ = tw.Write([]byte("evil"))
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()

	dst := filepath.Join(t.TempDir(), "out")
	res, err := ExtractTarGz(context.Background(), archPath, dst, ConflictOverwrite, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error on sanitized/skipped invalid entry: %v", err)
	}
	if res.ExtractedFiles != 0 {
		t.Fatalf("expected 0 extracted files for zip-slip entry, got %d", res.ExtractedFiles)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "escape.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip-slip file escaped destination!")
	}
}

func TestConflictRenameAndSkipAndDeleteRecordPreservesFiles(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-c", true, false)
	reg.Register(rem)

	mgr := NewManager(reg, st, Options{CacheDir: t.TempDir()})
	defer mgr.Close()

	srcDir := t.TempDir()
	srcFile := filepath.Join(srcDir, "doc.txt")
	_ = os.WriteFile(srcFile, []byte("new-version"), 0o644)

	// Pre-populate existing file on remote.
	_ = rem.WriteFile(context.Background(), "/docs/doc.txt", bytes.NewReader([]byte("old-version")), time.Time{})

	// ScanConflicts should detect collision.
	conflicts, err := mgr.ScanConflicts(context.Background(), provider.LocalHostID, rem.HostID(), []string{srcFile}, "/docs")
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %d err=%v", len(conflicts), err)
	}

	// Upload with ConflictRename.
	tv, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID:   provider.LocalHostID,
		DestHostID:     rem.HostID(),
		SourcePaths:    []string{srcFile},
		DestDir:        "/docs",
		ConflictPolicy: ConflictRename,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTaskTerminal(t, mgr, tv.ID)
	if done.Status != StatusCompleted {
		t.Fatalf("rename upload status=%s err=%s", done.Status, done.ErrorMsg)
	}
	oldData, _ := os.ReadFile(rem.hostPath("/docs/doc.txt"))
	newData, _ := os.ReadFile(rem.hostPath("/docs/doc copy.txt"))
	if string(oldData) != "old-version" || string(newData) != "new-version" {
		t.Fatalf("unexpected rename outcome: old=%q new=%q", string(oldData), string(newData))
	}

	// DeleteRecord must NEVER delete completed destination files.
	if err := mgr.DeleteRecord(tv.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := mgr.Get(tv.ID); ok {
		t.Fatalf("expected record removed")
	}
	if _, err := os.Stat(rem.hostPath("/docs/doc copy.txt")); err != nil {
		t.Fatalf("DeleteRecord must not delete completed file: %v", err)
	}
}

func TestWindowsRemotePathHandling(t *testing.T) {
	rem := newFakeRemote(t, "win-daemon", true, true)
	p := `C:\Users\runner\AppData\Local\Temp\many`
	if got := baseNameForProvider(rem, p); got != "many" {
		t.Fatalf("baseNameForProvider = %q, want many", got)
	}
	if got := parentDirForProvider(rem, p); got != `C:\Users\runner\AppData\Local\Temp` {
		t.Fatalf("parentDirForProvider = %q", got)
	}
	base, rels, ok := commonRemoteParent(rem, []string{p, `C:\Users\runner\AppData\Local\Temp\other.txt`})
	if !ok || base != `C:\Users\runner\AppData\Local\Temp` || len(rels) != 2 || rels[0] != "many" || rels[1] != "other.txt" {
		t.Fatalf("commonRemoteParent = (%q, %v, %v)", base, rels, ok)
	}
	joined, err := joinChildForProvider(rem, `C:\Users\runner`, "docs", true)
	if err != nil || joined != `C:\Users\runner\docs` {
		t.Fatalf("joinChildForProvider = (%q, %v)", joined, err)
	}
}

// Compile-time check for helper error wrap
var _ = errors.Is
