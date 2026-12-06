//go:build unix

package connectivity_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/11ucas/sonar/cmd/mobile"
	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/sys/unix"
)

func TestMobileConnectBothDirections(t *testing.T) {
	relay := newFakeRelay(t)
	root := t.TempDir()
	desktop := newConnectTestEngine(t, relay.URL(), root, t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()

	app, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := desktop.StartConnectHost(ctx, relay.URL(), "", "127.0.0.1:0"); err != nil {
		t.Fatal(err)
	}
	waitConnectOnline(t, desktop, 5*time.Second)
	pcInvite, err := desktop.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pc, err := app.PairConnect(pcInvite.URL, "Android test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.PairConnect(pcInvite.URL, "Android test"); err == nil {
		t.Fatal("a consumed invitation paired twice")
	}

	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("from Android"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "new.txt")
	if err := app.UploadFile(mobile.NewTransfer(), pc, target, source); err != nil {
		t.Fatal(err)
	}
	if err := app.UploadFile(mobile.NewTransfer(), pc, target, source); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}

	output := filepath.Join(t.TempDir(), "download")
	if err := os.WriteFile(output, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.DownloadFile(mobile.NewTransfer(), pc, target, output); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(output); err != nil || string(content) != "from Android" {
		t.Fatalf("download mismatch: %q (%v)", content, err)
	}
	empty := filepath.Join(root, "empty")
	if err := app.ModifyRemote(pc, "mkdir", empty, ""); err != nil {
		t.Fatal(err)
	}
	if err := app.ModifyRemote(pc, "delete", root, ""); err == nil {
		t.Fatal("the Android mutation endpoint deleted a nonempty PC directory")
	}
	if err := app.ModifyRemote(pc, "delete", empty, ""); err != nil {
		t.Fatal(err)
	}

	documents := &mobileTestDocuments{path: source}
	if err := app.StartSharing(relay.URL(), "", "Phone", documents); err != nil {
		t.Fatal(err)
	}
	waitMobileShare(t, app)
	if err := app.CreateInvite(); err != nil {
		t.Fatal(err)
	}
	phone, err := desktop.AddConnectHost(ctx, mobileShareStatus(t, app).InviteURL)
	if err != nil {
		t.Fatal(err)
	}
	if !phone.Capabilities().AndroidShare || phone.HomeDir() != "/" {
		t.Fatalf("incorrect Android share capabilities: %+v at %q", phone.Capabilities(), phone.HomeDir())
	}
	entries, err := phone.ListDir(ctx, "/")
	if err != nil || len(entries) != 1 || entries[0].Path != "/Shared" {
		t.Fatalf("wrong Android share roots: %+v (%v)", entries, err)
	}
	if _, err := phone.ListDir(ctx, "/Shared/../private"); err == nil {
		t.Fatal("noncanonical path reached the provider")
	}
	body, _, err := phone.OpenRead(ctx, "/Shared/file.txt", provider.ReadRange{Length: 1})
	if err != nil {
		t.Fatal(err)
	}
	first, readErr := io.ReadAll(body)
	body.Close()
	if readErr != nil || string(first) != "f" {
		t.Fatalf("single-byte range mismatch: %q (%v)", first, readErr)
	}
	if err := phone.RemoveSingle(ctx, "/Shared/subfolder"); err == nil {
		t.Fatal("Android share accepted folder removal")
	}
	documents.revoked.Store(true)
	if _, _, err := phone.StreamRead(ctx, "/Shared/file.txt"); err == nil {
		t.Fatal("reading the revoked Android folder succeeded")
	}
	if err := app.RevokePeer(desktop.Identity.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := phone.ListDir(ctx, "/"); err == nil {
		t.Fatal("revoked desktop still connected")
	}
}

type testMobileStatus struct {
	State     string
	InviteURL string
}

func mobileShareStatus(t *testing.T, app *mobile.Client) testMobileStatus {
	t.Helper()
	raw, err := app.ShareStatusJSON()
	if err != nil {
		t.Fatal(err)
	}
	var status testMobileStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func waitMobileShare(t *testing.T, app *mobile.Client) {
	t.Helper()
	for range 100 {
		if mobileShareStatus(t, app).State == "online" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("Android share never came online")
}

type mobileTestDocuments struct {
	path    string
	revoked atomic.Bool
}

func (d *mobileTestDocuments) ListJSON(path string) (string, error) {
	switch path {
	case "/":
		return `[{"path":"/Shared","name":"Shared","isDir":true}]`, nil
	case "/Shared":
		if !d.revoked.Load() {
			return `[{"path":"/Shared/file.txt","name":"file.txt","size":12}]`, nil
		}
	}
	return "", fmt.Errorf("unshared path %q", path)
}

func (d *mobileTestDocuments) StatJSON(path string) (string, error) {
	if strings.HasPrefix(path, "/Shared/") && !d.revoked.Load() {
		switch path {
		case "/Shared/subfolder":
			return `{"path":"/Shared/subfolder","name":"subfolder","isDir":true}`, nil
		case "/Shared/file.txt":
			return `{"path":"/Shared/file.txt","name":"file.txt","size":12}`, nil
		}
	}
	return "", errors.New("document unavailable")
}

func (d *mobileTestDocuments) AccessVersion(path string) (int64, error) {
	if d.revoked.Load() || !strings.HasPrefix(path, "/Shared/") {
		return 0, errors.New("document unavailable")
	}
	return 1, nil
}

func (d *mobileTestDocuments) OpenReadFD(path string) (int64, error) {
	if _, err := d.StatJSON(path); err != nil {
		return -1, err
	}
	f, err := os.Open(d.path)
	if err != nil {
		return -1, err
	}
	defer f.Close()
	fd, err := unix.Dup(int(f.Fd()))
	return int64(fd), err
}

func (*mobileTestDocuments) SaveNewFile(string, string, *mobile.ShareAccess) error {
	return provider.ErrUnsupported
}
func (*mobileTestDocuments) MakeDirectory(string) error          { return provider.ErrUnsupported }
func (*mobileTestDocuments) RenameDocument(string, string) error { return provider.ErrUnsupported }
func (*mobileTestDocuments) DeleteFile(string) error             { return provider.ErrUnsupported }

func TestMobileLegacyDesktopKeepsReadAccess(t *testing.T) {
	relay := newFakeRelay(t)
	root := t.TempDir()
	host := newConnectTestEngine(t, relay.URL(), root, t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := host.StartConnectHostWithFS(ctx, relay.URL(), "", "", "Legacy desktop", legacyMobileTestFS{host.Registry.Local()}); err != nil {
		t.Fatal(err)
	}
	waitConnectOnline(t, host, 5*time.Second)

	path := filepath.Join(root, "legacy.txt")
	if err := os.WriteFile(path, []byte("legacy file"), 0o600); err != nil {
		t.Fatal(err)
	}
	invite, err := host.CreateConnectInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	app, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	id, err := app.PairConnect(invite.URL, "Android")
	if err != nil {
		t.Fatal(err)
	}
	if listed, err := app.ListDirJSON(id, root); err != nil || !strings.Contains(listed, "legacy.txt") {
		t.Fatalf("legacy listing: %s (%v)", listed, err)
	}
	dest := filepath.Join(t.TempDir(), "download")
	if err := os.WriteFile(dest, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.DownloadFile(mobile.NewTransfer(), id, path, dest); err != nil {
		t.Fatal(err)
	}
	if err := app.ModifyRemote(id, "delete", path, ""); err == nil || !strings.Contains(err.Error(), "upgrade") {
		t.Fatalf("expected safe mutation upgrade message, got %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "legacy file" {
		t.Fatalf("legacy file changed: %q (%v)", data, err)
	}
}

type legacyMobileTestFS struct {
	provider.FileProvider
}

func (p legacyMobileTestFS) Capabilities() provider.Capabilities {
	caps := p.FileProvider.Capabilities()
	caps.SafeMutations = false
	return caps
}
