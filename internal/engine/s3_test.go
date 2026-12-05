package engine

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/search"
	"github.com/11ucas/sonar/internal/store"
	"github.com/zalando/go-keyring"
)

func TestS3StoreAndRestoreConnection(t *testing.T) {
	keyring.MockInit()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("prefix") != "photos/" || r.URL.Query().Get("max-keys") != "1" {
			t.Errorf("wrong connection probe: %s", r.URL)
		}
		if !strings.Contains(r.Header.Get("Authorization"), "known-access") {
			t.Error("credentials weren't used")
		}
		fmt.Fprint(w, "<ListBucketResult/>")
	}))
	defer s.Close()

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := Engine{Store: st, Registry: provider.NewRegistry(), Search: search.New(st)}
	cfg := s3prov.Config{Region: "us-east-1", Bucket: "test-bucket", Prefix: "photos", Manual: true, Endpoint: s.URL, PathStyle: true}
	creds := s3prov.Credentials{AccessKey: "known-access", SecretKey: "known-secret", SessionToken: "known-session"}
	p, session, err := e.AddS3(t.Context(), cfg, &creds)
	if err != nil || session {
		t.Fatalf("add error=%v session=%v", err, session)
	}
	hosts, err := st.ListHosts(t.Context())
	if err != nil || len(hosts) != 1 {
		t.Fatalf("hosts=%v err=%v", hosts, err)
	}
	if strings.Contains(hosts[0].ConfigJSON, "known-") {
		t.Fatal("credentials persisted in host JSON")
	}
	e.Registry.Unregister(p.HostID())
	e.loadSavedRemoteHosts(t.Context())
	restored, ok := e.Registry.Get(p.HostID())
	if !ok {
		t.Fatal("connection did not restore")
	}
	if err := restored.(*s3prov.Provider).Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := e.RemoveHost(t.Context(), p.HostID()); err != nil {
		t.Fatal(err)
	}
	if _, err := keyring.Get(s3CredentialService, string(p.HostID())); err != keyring.ErrNotFound {
		t.Fatalf("credential still exists or unexpected error: %v", err)
	}
}
