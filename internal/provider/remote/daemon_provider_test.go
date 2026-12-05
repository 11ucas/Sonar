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
	current, err := json.Marshal(provider.Entry{Name: "current", AddedTime: added})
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
	if len(entries) != 2 || entries[0].Path != "/legacy" || !entries[0].AddedTime.IsZero() || !entries[1].AddedTime.Equal(added) {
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
}
