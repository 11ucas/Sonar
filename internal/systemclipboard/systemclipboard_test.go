package systemclipboard

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/fileops"
	"github.com/11ucas/sonar/internal/provider"
)

type fakeBackend struct {
	mu        sync.Mutex
	supported bool
	snapshot  Snapshot
	serial    int64
	writes    []fakeWrite
	clears    int
}

type fakeWrite struct {
	paths []string
	cut   bool
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{supported: true}
}

func (f *fakeBackend) Supported() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.supported
}

func (f *fakeBackend) Read() (Observation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.supported {
		return Observation{}, ErrUnsupported
	}
	return Observation{Snapshot: f.snapshot.clone(), Serial: f.serial}, nil
}

func (f *fakeBackend) Serial() (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.supported {
		return 0, ErrUnsupported
	}
	return f.serial, nil
}

func (f *fakeBackend) Write(paths []string, cut bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.supported {
		return ErrUnsupported
	}
	f.serial++
	f.snapshot = Snapshot{Paths: append([]string(nil), paths...), Cut: cut}
	f.writes = append(f.writes, fakeWrite{paths: append([]string(nil), paths...), cut: cut})
	return nil
}

func (f *fakeBackend) Clear() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.supported {
		return ErrUnsupported
	}
	f.serial++
	f.snapshot = Snapshot{}
	f.clears++
	return nil
}

func (f *fakeBackend) SetExternal(paths []string, cut bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serial++
	f.snapshot = Snapshot{Paths: append([]string(nil), paths...), Cut: cut}
}

func (f *fakeBackend) Snapshot() Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snapshot.clone()
}

func (f *fakeBackend) WriteCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.writes)
}

func (f *fakeBackend) ClearCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clears
}

func newTestBridge(t *testing.T, backend Backend, cb *fileops.Clipboard) (*Bridge, *fileops.Clipboard) {
	t.Helper()
	if cb == nil {
		cb = &fileops.Clipboard{}
	}
	b := NewBridge(backend, cb)
	b.pollInterval = time.Hour
	unsub := b.Subscribe(nil)
	t.Cleanup(func() {
		unsub()
		b.Close()
	})
	return b, cb
}

func localItem(path string) fileops.ClipboardItem {
	return fileops.ClipboardItem{HostID: provider.LocalHostID, Path: path, Name: filepath.Base(path)}
}

func TestBridgeWriteLocalAndExternalSupersede(t *testing.T) {
	fake := newFakeBackend()
	b, cb := newTestBridge(t, fake, nil)
	a := filepath.Join(t.TempDir(), "a.txt")
	bPath := filepath.Join(t.TempDir(), "b.txt")

	b.SetInternal(cb, []fileops.ClipboardItem{localItem(a)}, false, []string{a})
	if fake.WriteCount() != 1 {
		t.Fatalf("writes = %d, want 1", fake.WriteCount())
	}
	snap := fake.Snapshot()
	if len(snap.Paths) != 1 || snap.Paths[0] != a || snap.Cut {
		t.Fatalf("system snapshot = %+v", snap)
	}
	if items, cut := cb.Snapshot(); len(items) != 1 || items[0].Path != a || cut {
		t.Fatalf("internal = %+v cut=%v", items, cut)
	}
	if b.Refresh() {
		t.Fatal("own write must not look like an external change")
	}
	if cb.Empty() {
		t.Fatal("internal clipboard cleared by own write refresh")
	}

	// Another application replaces the file clipboard.
	fake.SetExternal([]string{bPath}, true)
	if !b.Refresh() {
		t.Fatal("expected external change")
	}
	if !cb.Empty() {
		t.Fatal("external clipboard change must supersede internal clipboard")
	}
	sys := b.System()
	if len(sys.Paths) != 1 || sys.Paths[0] != bPath || !sys.Cut {
		t.Fatalf("system after external = %+v", sys)
	}

	// Copying plain text / clearing the OS clipboard also clears stale internal state.
	fake.SetExternal(nil, false)
	if !b.Refresh() {
		t.Fatal("expected external clear change")
	}
	if !cb.Empty() || len(b.System().Paths) != 0 {
		t.Fatalf("expected empty clipboard, internal empty=%v system=%+v", cb.Empty(), b.System())
	}
}

func TestBridgeInternalRemoteWinsUntilExternalChange(t *testing.T) {
	fake := newFakeBackend()
	b, cb := newTestBridge(t, fake, nil)
	local := filepath.Join(t.TempDir(), "local.txt")
	external := filepath.Join(t.TempDir(), "external.txt")

	b.SetInternal(cb, []fileops.ClipboardItem{localItem(local)}, false, []string{local})
	if fake.WriteCount() != 1 {
		t.Fatalf("writes = %d", fake.WriteCount())
	}
	remote := fileops.ClipboardItem{HostID: provider.HostID("ssh-remote"), Path: "/srv/remote.txt", Name: "remote.txt"}
	b.SetInternal(cb, []fileops.ClipboardItem{remote}, true, systemClipboardLocalPathsForTest(remote))
	if fake.WriteCount() != 1 {
		t.Fatal("remote entry must not be written to the OS clipboard")
	}
	if b.Refresh() {
		t.Fatal("unchanged OS clipboard should not clear the newer internal remote copy")
	}
	items, cut := cb.Snapshot()
	if len(items) != 1 || items[0].HostID != remote.HostID || !cut {
		t.Fatalf("internal = %+v cut=%v", items, cut)
	}
	if got := b.System(); len(got.Paths) != 1 || got.Paths[0] != local {
		t.Fatalf("system changed unexpectedly: %+v", got)
	}

	// An external change still supersedes the remote internal clipboard.
	fake.SetExternal([]string{external}, false)
	if !b.Refresh() || !cb.Empty() {
		t.Fatal("external change should supersede internal clipboard")
	}
}

func systemClipboardLocalPathsForTest(it fileops.ClipboardItem) []string {
	if it.HostID != provider.LocalHostID {
		return nil
	}
	return []string{it.Path}
}

func TestBridgeCutClearOwnedAndExternalMismatch(t *testing.T) {
	fake := newFakeBackend()
	b, cb := newTestBridge(t, fake, nil)
	a := filepath.Join(t.TempDir(), "a.txt")
	b.SetInternal(cb, []fileops.ClipboardItem{localItem(a)}, true, []string{a})

	// External change makes ClearIfOwned a no-op so the user's clipboard is kept.
	other := filepath.Join(t.TempDir(), "other.txt")
	fake.SetExternal([]string{other}, true)
	if b.ClearIfOwned([]string{a}, true) {
		t.Fatal("must not clear an externally replaced clipboard")
	}
	if fake.ClearCount() != 0 {
		t.Fatalf("clears = %d", fake.ClearCount())
	}
	if got := fake.Snapshot(); len(got.Paths) != 1 || got.Paths[0] != other || !got.Cut {
		t.Fatalf("external clipboard disturbed: %+v", got)
	}

	fake2 := newFakeBackend()
	b2, cb2 := newTestBridge(t, fake2, nil)
	b2.SetInternal(cb2, []fileops.ClipboardItem{localItem(a)}, true, []string{a})
	if !b2.ClearIfOwned([]string{a}, true) {
		t.Fatal("expected ClearIfOwned to clear own cut clipboard")
	}
	if fake2.ClearCount() != 1 || len(fake2.Snapshot().Paths) != 0 {
		t.Fatalf("cut clipboard not cleared: clears=%d snap=%+v", fake2.ClearCount(), fake2.Snapshot())
	}
}

func TestBridgeClearSystemCut(t *testing.T) {
	fake := newFakeBackend()
	b, cb := newTestBridge(t, fake, nil)
	p := filepath.Join(t.TempDir(), "from-finder.txt")
	fake.SetExternal([]string{p}, true)
	if !b.Refresh() {
		t.Fatal("expected external cut")
	}
	if !b.System().Cut || len(b.System().Paths) != 1 {
		t.Fatalf("system = %+v", b.System())
	}
	if !b.Clear() {
		t.Fatal("Clear failed")
	}
	if fake.ClearCount() != 1 || len(b.System().Paths) != 0 || b.System().Cut {
		t.Fatalf("system after Clear = %+v clears=%d", b.System(), fake.ClearCount())
	}
	if !cb.Empty() {
		t.Fatal("internal should stay empty")
	}
}

func TestBridgeUnsupportedBackendKeepsInternalClipboard(t *testing.T) {
	fake := newFakeBackend()
	fake.supported = false
	b, cb := newTestBridge(t, fake, nil)
	p := filepath.Join(t.TempDir(), "a.txt")
	b.SetInternal(cb, []fileops.ClipboardItem{localItem(p)}, false, []string{p})
	if fake.WriteCount() != 0 {
		t.Fatal("unsupported backend must not write")
	}
	if items, _ := cb.Snapshot(); len(items) != 1 {
		t.Fatalf("internal items = %+v", items)
	}
	if b.Refresh() || b.Clear() || len(b.System().Paths) != 0 {
		t.Fatal("unsupported backend should behave as a no-op")
	}
	if _, err := fake.Read(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("fake read err = %v", err)
	}
}

func TestBridgePollNotifiesAndClearsInternal(t *testing.T) {
	fake := newFakeBackend()
	cb := &fileops.Clipboard{}
	b := NewBridge(fake, cb)
	b.pollInterval = 5 * time.Millisecond
	notified := make(chan struct{}, 4)
	unsub := b.Subscribe(func() { notified <- struct{}{} })
	t.Cleanup(func() { unsub(); b.Close() })
	p := filepath.Join(t.TempDir(), "a.txt")
	b.SetInternal(cb, []fileops.ClipboardItem{localItem(p)}, false, []string{p})
	// Drain the notification from our own write.
	select {
	case <-notified:
	case <-time.After(time.Second):
		t.Fatal("own write did not notify")
	}
	external := filepath.Join(t.TempDir(), "external.txt")
	fake.SetExternal([]string{external}, false)
	select {
	case <-notified:
	case <-time.After(2 * time.Second):
		t.Fatal("external clipboard change was not observed")
	}
	if !cb.Empty() {
		t.Fatal("external change should clear internal clipboard")
	}
	if got := b.System(); len(got.Paths) != 1 || got.Paths[0] != external {
		t.Fatalf("system = %+v", got)
	}
}
