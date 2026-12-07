package mainwin

import (
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	mygotransfer "github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type stubTransferRemote struct {
	id   provider.HostID
	name string
	root string
}

func (s *stubTransferRemote) HostID() provider.HostID { return s.id }
func (s *stubTransferRemote) DisplayName() string     { return s.name }
func (s *stubTransferRemote) Kind() string            { return "ssh" }
func (s *stubTransferRemote) HomeDir() string         { return "/" }
func (s *stubTransferRemote) Online() bool            { return true }
func (s *stubTransferRemote) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: true, Writable: true}
}
func (s *stubTransferRemote) full(p string) string {
	clean := path.Clean("/" + p)
	return filepath.Join(s.root, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
}
func (s *stubTransferRemote) ListDir(ctx context.Context, p string) ([]provider.Entry, error) {
	des, err := os.ReadDir(s.full(p))
	if err != nil {
		return nil, err
	}
	var out []provider.Entry
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, provider.Entry{
			HostID:  s.id,
			Path:    path.Join(path.Clean("/"+p), de.Name()),
			Name:    de.Name(),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	return out, nil
}
func (s *stubTransferRemote) Stat(ctx context.Context, p string) (provider.Entry, error) {
	info, err := os.Stat(s.full(p))
	if err != nil {
		return provider.Entry{}, err
	}
	return provider.Entry{
		HostID:  s.id,
		Path:    path.Clean("/" + p),
		Name:    info.Name(),
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}, nil
}
func (s *stubTransferRemote) OpenRead(ctx context.Context, p string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	f, err := os.Open(s.full(p))
	if err != nil {
		return nil, 0, err
	}
	st, _ := f.Stat()
	if r.Offset > 0 {
		_, _ = f.Seek(r.Offset, io.SeekStart)
	}
	return f, st.Size(), nil
}
func (s *stubTransferRemote) WriteFile(ctx context.Context, p string, r io.Reader, _ time.Time) error {
	fp := s.full(p)
	if err := os.MkdirAll(filepath.Dir(fp), 0o755); err != nil {
		return err
	}
	out, err := os.Create(fp)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, r)
	return err
}
func (s *stubTransferRemote) Mkdir(ctx context.Context, p string) error {
	return os.MkdirAll(s.full(p), 0o755)
}
func (s *stubTransferRemote) Rename(ctx context.Context, oldP, newP string) error {
	return os.Rename(s.full(oldP), s.full(newP))
}
func (s *stubTransferRemote) Copy(ctx context.Context, _, _ string) error       { return provider.ErrUnsupported }
func (s *stubTransferRemote) MoveToTrash(ctx context.Context, _ string) (string, error) { return "", provider.ErrUnsupported }
func (s *stubTransferRemote) DeletePermanent(ctx context.Context, p string) error {
	return os.RemoveAll(s.full(p))
}

func TestSettingsTransfersTabAndRemoteDirPickerRender(t *testing.T) {
	cfg := config.Default()
	cfg.Language = "en"
	eng, err := engine.New(cfg, engine.Options{
		DBPath:         ":memory:",
		IdentityDir:    t.TempDir(),
		DisableWatcher: true,
		DisableConnect: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer eng.Close()

	remRoot := t.TempDir()
	_ = os.MkdirAll(filepath.Join(remRoot, "projects"), 0o755)
	rem := &stubTransferRemote{id: "ssh-demo", name: "Demo SSH", root: remRoot}
	eng.Registry.Register(rem)

	localDir := t.TempDir()
	localFile := filepath.Join(localDir, "hello.txt")
	_ = os.WriteFile(localFile, []byte("hello sonar transfer"), 0o644)

	tv, err := eng.Transfers.Enqueue(transfer.EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{localFile},
		DestDir:      "/projects",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v, ok := eng.Transfers.Get(tv.ID); ok && v.Status == transfer.StatusCompleted {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	app := NewAppForHost(eng, rem.HostID(), "/")
	defer app.Close()

	app.openTransfersSettings()
	tt := ui.NewTester(app.View, 1100, 720)
	tt.Frame()

	if !tt.HasText("Transfers") {
		t.Fatalf("expected Transfers category to render in Settings modal")
	}
	if !tt.HasText("hello.txt") {
		t.Fatalf("expected completed transfer item hello.txt in Transfers list")
	}

	app.CloseSettingsModal()
	app.OpenSendToRemoteModal(rem.HostID(), []string{localFile})
	tt.Frame()
	if !tt.HasText("Send to Remote Folder") || !tt.HasText("Demo SSH") {
		t.Fatalf("expected Remote Directory Picker modal to render")
	}
}

func TestSonarDragFormatRoundTrip(t *testing.T) {
	orig := DragPayload{
		HostID: "ssh-prod",
		Paths:  []string{"/data/a.bin", "/data/dir"},
	}
	d := mygotransfer.New(mygotransfer.NewItem(mygotransfer.Bytes(sonarDragFormat, encodeSonarDragPayload(orig))))
	got, ok := decodeSonarDragData(d)
	if !ok || got.HostID != orig.HostID || len(got.Paths) != 2 || got.Paths[1] != "/data/dir" {
		t.Fatalf("unexpected decoded payload: %+v ok=%v", got, ok)
	}
}
