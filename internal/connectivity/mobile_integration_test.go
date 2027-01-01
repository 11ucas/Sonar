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

func TestMobileHostAcceptsDesktop(t *testing.T) {
	relay := newFakeRelay(t)
	desktop := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("from Android"), 0o600); err != nil {
		t.Fatal(err)
	}
	documents := &mobileTestDocuments{root: root}
	app, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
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
	if mobileShareStatus(t, app).LANAvailable {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && phone.ConnectionPath().Mode != provider.ConnectionPathLAN {
			time.Sleep(25 * time.Millisecond)
		}
		if phone.ConnectionPath().Mode != provider.ConnectionPathLAN {
			t.Fatalf("phone desktop did not switch to LAN direct: %+v", phone.ConnectionPath())
		}
		if _, err := phone.ListDir(ctx, "/"); err != nil {
			t.Fatalf("LAN direct list failed: %v", err)
		}
		rawPeers, err := app.ListPeersJSON()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rawPeers, `"path":"lan"`) {
			t.Fatalf("Android peer list did not expose LAN path: %s", rawPeers)
		}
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

	if err := phone.CreateFile(ctx, "/Shared/new.txt", strings.NewReader("written by desktop")); err != nil {
		t.Fatal(err)
	}
	created, _, err := phone.OpenRead(ctx, "/Shared/new.txt", provider.ReadRange{})
	if err != nil {
		t.Fatal(err)
	}
	createdBody, readCreatedErr := io.ReadAll(created)
	created.Close()
	if readCreatedErr != nil || string(createdBody) != "written by desktop" {
		t.Fatalf("created file mismatch: %q (%v)", createdBody, readCreatedErr)
	}
	if err := phone.MkdirSingle(ctx, "/Shared/subfolder"); err != nil {
		t.Fatal(err)
	}
	if err := phone.RemoveSingle(ctx, "/Shared/subfolder"); err == nil {
		t.Fatal("Android share accepted folder removal")
	}
	if err := phone.RenameNoReplace(ctx, "/Shared/new.txt", "/Shared/renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := phone.RemoveSingle(ctx, "/Shared/renamed.txt"); err != nil {
		t.Fatal(err)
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

func TestMobileHostAdvertisesPlatformLANAddresses(t *testing.T) {
	relay := newFakeRelay(t)
	root := t.TempDir()
	documents := &mobileTestDocuments{root: root}
	app, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.SetLANAddresses(`["10.254.254.254"]`); err != nil {
		t.Fatal(err)
	}
	if err := app.StartSharing(relay.URL(), "", "Phone", documents); err != nil {
		t.Fatal(err)
	}
	waitMobileShare(t, app)
	status := mobileShareStatus(t, app)
	if !status.LANAvailable || !strings.HasPrefix(status.LANAddr, "10.254.254.254:") {
		t.Fatalf("mobile host did not advertise platform LAN address: %+v", status)
	}
	if err := app.SetLANAddresses("not-json"); err == nil {
		t.Fatal("expected invalid LAN address JSON to be rejected")
	}
}

func TestMobileHostAdvertisesReadOnlyMediaFavorites(t *testing.T) {
	relay := newFakeRelay(t)
	desktop := newConnectTestEngine(t, relay.URL(), t.TempDir(), t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()

	root := t.TempDir()
	mediaRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("shared"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mediaRoot, "photo.jpg"), []byte("jpeg-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	documents := &mobileTestDocuments{root: root, mediaRoot: mediaRoot}
	app, err := mobile.NewClient(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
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

	favs, known := phone.HostFavorites()
	if !known || len(favs) != 2 || favs[1].Kind != "photos" || favs[1].Path != "/Photos" || !favs[1].ReadOnly {
		t.Fatalf("unexpected Android media favorites: known=%v favs=%+v", known, favs)
	}
	if !phone.IsReadOnlyPath("/Photos/photo.jpg") || phone.IsReadOnlyPath("/Shared/file.txt") {
		t.Fatal("Android media favorites must mark only media paths read-only")
	}
	entries, err := phone.ListDir(ctx, "/Photos")
	if err != nil || len(entries) != 1 || entries[0].Name != "photo.jpg" {
		t.Fatalf("wrong Android media entries: %+v (%v)", entries, err)
	}
	body, _, err := phone.OpenRead(ctx, "/Photos/photo.jpg", provider.ReadRange{})
	if err != nil {
		t.Fatal(err)
	}
	got, readErr := io.ReadAll(body)
	body.Close()
	if readErr != nil || string(got) != "jpeg-bytes" {
		t.Fatalf("media read = %q (%v)", got, readErr)
	}
	if err := phone.CreateFile(ctx, "/Photos/new.jpg", strings.NewReader("x")); err == nil {
		t.Fatal("Android media accepted a write")
	}
	if err := phone.MkdirSingle(ctx, "/Photos/New"); err == nil {
		t.Fatal("Android media accepted mkdir")
	}
	if err := phone.RenameNoReplace(ctx, "/Photos/photo.jpg", "/Photos/renamed.jpg"); err == nil {
		t.Fatal("Android media accepted rename")
	}
	if err := phone.RemoveSingle(ctx, "/Photos/photo.jpg"); err == nil {
		t.Fatal("Android media accepted delete")
	}
	if err := phone.CreateFile(ctx, "/Shared/new.txt", strings.NewReader("ok")); err != nil {
		t.Fatalf("shared Android folder must stay writable: %v", err)
	}
}

type testMobileStatus struct {
	State        string
	InviteURL    string
	LANAvailable bool
	LANAddr      string
	LANError     string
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
	// Under loaded CI runners the relay handshake can take several seconds.
	for range 300 {
		if mobileShareStatus(t, app).State == "online" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("Android share never came online")
}

type mobileTestDocuments struct {
	root      string
	mediaRoot string
	revoked   atomic.Bool
}

func (d *mobileTestDocuments) mediaLocal(path string) (string, error) {
	if d.mediaRoot == "" || d.revoked.Load() || !strings.HasPrefix(path, "/Photos/") {
		return "", errors.New("media document unavailable")
	}
	name := strings.TrimPrefix(path, "/Photos/")
	if name == "" || strings.ContainsAny(name, "/\\") || strings.Contains(name, "..") {
		return "", errors.New("media document unavailable")
	}
	return filepath.Join(d.mediaRoot, name), nil
}

func (d *mobileTestDocuments) local(path string) (string, error) {
	if d.revoked.Load() || !strings.HasPrefix(path, "/Shared/") || strings.Contains(path, "..") {
		return "", errors.New("document unavailable")
	}
	name := strings.TrimPrefix(path, "/Shared/")
	if name == "" || strings.Contains(name, "/") {
		return "", errors.New("document unavailable")
	}
	return filepath.Join(d.root, name), nil
}

func (d *mobileTestDocuments) entryJSON(path, name string, info os.FileInfo) map[string]any {
	return map[string]any{
		"path":     path,
		"name":     name,
		"isDir":    info.IsDir(),
		"size":     info.Size(),
		"modTime":  info.ModTime().UTC().Format(time.RFC3339),
		"mimeType": "application/octet-stream",
	}
}

func (d *mobileTestDocuments) ListJSON(path string) (string, error) {
	if d.revoked.Load() {
		return "", errors.New("document unavailable")
	}
	switch path {
	case "/":
		if d.mediaRoot != "" {
			return `[{"path":"/Shared","name":"Shared","isDir":true},{"path":"/Photos","name":"Photos","isDir":true}]`, nil
		}
		return `[{"path":"/Shared","name":"Shared","isDir":true}]`, nil
	case "/Shared":
		return d.dirJSON(d.root, "/Shared")
	case "/Photos":
		if d.mediaRoot == "" {
			return "", errors.New("media document unavailable")
		}
		return d.dirJSON(d.mediaRoot, "/Photos")
	default:
		return "", fmt.Errorf("unshared path %q", path)
	}
}

func (d *mobileTestDocuments) dirJSON(root, prefix string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return "", err
		}
		out = append(out, d.entryJSON(prefix+"/"+entry.Name(), entry.Name(), info))
	}
	raw, err := json.Marshal(out)
	return string(raw), err
}

func (d *mobileTestDocuments) StatJSON(path string) (string, error) {
	if path == "/" {
		return `{"path":"/","name":"Android","isDir":true}`, nil
	}
	if path == "/Shared" && !d.revoked.Load() {
		return `{"path":"/Shared","name":"Shared","isDir":true}`, nil
	}
	if path == "/Photos" && d.mediaRoot != "" && !d.revoked.Load() {
		return `{"path":"/Photos","name":"Photos","isDir":true}`, nil
	}
	local, err := d.local(path)
	if err != nil {
		if strings.HasPrefix(path, "/Photos/") {
			local, err = d.mediaLocal(path)
		}
		if err != nil {
			return "", err
		}
	}
	info, err := os.Stat(local)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(d.entryJSON(path, filepath.Base(local), info))
	return string(raw), err
}

func (d *mobileTestDocuments) FavoritesJSON() (string, error) {
	if d.revoked.Load() {
		return "", errors.New("document unavailable")
	}
	if d.mediaRoot != "" {
		return `[{"kind":"home","path":"/"},{"kind":"photos","path":"/Photos","readOnly":true}]`, nil
	}
	return `[{"kind":"home","path":"/"}]`, nil
}

func (d *mobileTestDocuments) AccessVersion(path string) (int64, error) {
	if path == "/" || path == "/Shared" || path == "/Photos" {
		return 1, nil
	}
	local, err := d.local(path)
	if err != nil && strings.HasPrefix(path, "/Photos/") {
		local, err = d.mediaLocal(path)
	}
	if err != nil {
		return 0, err
	}
	if local == "" {
		return 0, errors.New("document unavailable")
	}
	return 1, nil
}

func (d *mobileTestDocuments) OpenReadFD(path string) (int64, error) {
	local, err := d.local(path)
	if err != nil && strings.HasPrefix(path, "/Photos/") {
		local, err = d.mediaLocal(path)
	}
	if err != nil {
		return -1, err
	}
	f, err := os.Open(local)
	if err != nil {
		return -1, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return -1, errors.New("expected a regular file")
	}
	fd, err := unix.Dup(int(f.Fd()))
	return int64(fd), err
}

func (d *mobileTestDocuments) SaveNewFile(path, stagingFile string, access *mobile.ShareAccess) error {
	local, err := d.local(path)
	if err != nil {
		return err
	}
	src, err := os.Open(stagingFile)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	if copyErr == nil && access.Cancelled() {
		copyErr = errors.New("shared directory changed")
	}
	if err := errors.Join(copyErr, dst.Close()); err != nil {
		_ = os.Remove(local)
		return err
	}
	return nil
}

func (d *mobileTestDocuments) MakeDirectory(path string) error {
	local, err := d.local(path)
	if err != nil {
		return err
	}
	return os.Mkdir(local, 0o755)
}

func (d *mobileTestDocuments) RenameDocument(oldPath, newPath string) error {
	oldLocal, err := d.local(oldPath)
	if err != nil {
		return err
	}
	newLocal, err := d.local(newPath)
	if err != nil {
		return err
	}
	return os.Rename(oldLocal, newLocal)
}

func (d *mobileTestDocuments) DeleteFile(path string) error {
	local, err := d.local(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(local)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("expected a regular file")
	}
	return os.Remove(local)
}
