package remote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func TestDaemonListDirAddedTimeCompatibility(t *testing.T) {
	added := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	current, err := json.Marshal(provider.Entry{Name: "current", Extras: provider.NewEntryExtras(provider.EntryExtras{AddedTime: added})})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"path":"/legacy","name":"legacy"},`+string(current)+`]`)
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "remote-test", Endpoint: server.URL},
		client: server.Client(),
	}
	entries, err := p.ListDir(t.Context(), "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Path != "/legacy" || !entries[0].AddedTime().IsZero() || !entries[1].AddedTime().Equal(added) {
		t.Fatalf("unexpected directory entries: %+v", entries)
	}
}

func TestLegacyDaemonWithoutNativeTagCapabilityDowngradesCleanly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/info":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"hostId":"legacy","name":"legacy","homeDir":"/",
				"capabilities":{"readable":true,"writable":true,"indexed":true,"aiSearch":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "legacy", Endpoint: server.URL},
		client: server.Client(),
	}
	if _, err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.Capabilities().NativeTags {
		t.Fatal("legacy daemon must not advertise native tags")
	}
	if _, err := p.ReadNativeTags(context.Background(), "/tmp/file.txt"); err == nil {
		t.Fatal("expected native tag read to fail against legacy daemon")
	}
	if err := p.WriteNativeTags(context.Background(), "/tmp/file.txt", nil); err == nil {
		t.Fatal("expected native tag write to fail against legacy daemon")
	}
	if favs, known := p.HostFavorites(); known || len(favs) != 0 {
		t.Fatalf("legacy daemon must report unknown favorites, got known=%v favs=%+v", known, favs)
	}
}

func TestDaemonFavoritesSyncEmptyOfflineAndAndroidShare(t *testing.T) {
	var body string
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()

	p := &DaemonProvider{
		cfg:    DaemonConfig{HostID: "remote-mac", Endpoint: server.URL},
		client: server.Client(),
	}

	// 1. Populated macOS favorites
	body = `{"hostId":"remote-mac","name":"MacBook","homeDir":"/Users/alice","os":"darwin","favorites":[{"kind":"home","label":"Home","path":"/Users/alice"},{"kind":"documents","label":"Documents","path":"/Users/alice/Documents"},{"kind":"custom","label":"Work","path":"/Users/alice/Work"}],"capabilities":{"readable":true,"writable":true,"indexed":true,"aiSearch":true}}`
	if _, err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.HostOS() != "darwin" {
		t.Fatalf("HostOS() = %q, want darwin", p.HostOS())
	}
	favs, known := p.HostFavorites()
	if !known || len(favs) != 3 || favs[2].Label != "Work" {
		t.Fatalf("unexpected favorites: known=%v favs=%+v", known, favs)
	}

	// 2. Offline Ping must retain cached OS and favorites.
	fail = true
	if _, err := p.Ping(context.Background()); err == nil {
		t.Fatal("expected Ping error when server returns 503")
	}
	if p.HostOS() != "darwin" {
		t.Fatalf("offline Ping cleared HostOS: %q", p.HostOS())
	}
	if cached, ok := p.HostFavorites(); !ok || len(cached) != 3 {
		t.Fatalf("offline Ping cleared cached favorites: ok=%v favs=%+v", ok, cached)
	}

	// 3. Explicit empty favorites list [] keeps known=true.
	fail = false
	body = `{"hostId":"remote-mac","name":"MacBook","homeDir":"/Users/alice","os":"darwin","favorites":[],"capabilities":{"readable":true,"writable":true,"indexed":true,"aiSearch":true}}`
	if _, err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if emptyFavs, ok := p.HostFavorites(); !ok || len(emptyFavs) != 0 {
		t.Fatalf("expected known empty favorites, got ok=%v favs=%+v", ok, emptyFavs)
	}

	// 4. Android share clears desktop favorites and reports known=false.
	body = `{"hostId":"remote-mac","name":"Pixel","homeDir":"/","capabilities":{"readable":true,"writable":true,"androidShare":true}}`
	if _, err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.HostOS() != "" {
		t.Fatalf("AndroidShare HostOS = %q, want empty", p.HostOS())
	}
	if androidFavs, ok := p.HostFavorites(); ok || len(androidFavs) != 0 {
		t.Fatalf("AndroidShare without favorites must report unknown, got ok=%v favs=%+v", ok, androidFavs)
	}

	// 5. Android share may advertise read-only media locations alongside home.
	body = `{"hostId":"remote-mac","name":"Pixel","homeDir":"/","favorites":[{"kind":"home","path":"/"},{"kind":"photos","path":"/Photos","readOnly":true},{"kind":"videos","path":"/Videos","readOnly":true}],"capabilities":{"readable":true,"writable":true,"androidShare":true}}`
	if _, err := p.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if p.HostOS() != "" {
		t.Fatalf("AndroidShare HostOS = %q, want empty", p.HostOS())
	}
	mediaFavs, ok := p.HostFavorites()
	if !ok || len(mediaFavs) != 3 || !mediaFavs[1].ReadOnly || mediaFavs[1].Path != "/Photos" {
		t.Fatalf("unexpected Android media favorites: ok=%v favs=%+v", ok, mediaFavs)
	}
	if !p.IsReadOnlyPath("/Photos/DCIM/Camera/a.jpg") || !p.IsReadOnlyPath("/Videos") {
		t.Fatal("Android media favorites must be read-only")
	}
	if p.IsReadOnlyPath("/Shared/a.jpg") || p.IsReadOnlyPath("/PhotosArchive/a.jpg") {
		t.Fatal("non-media Android paths must stay writable")
	}
}
