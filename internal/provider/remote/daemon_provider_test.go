package remote

import (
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
