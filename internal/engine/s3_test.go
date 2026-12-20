package engine

import (
	"encoding/json"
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

func TestS3PersistsProviderAndExposesVendorBadge(t *testing.T) {
	keyring.MockInit()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<ListBucketResult/>")
	}))
	defer s.Close()

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := Engine{Store: st, Registry: provider.NewRegistry(), Search: search.New(st)}
	cfg := s3prov.Config{
		Provider:  s3prov.ProviderAliyunOSS,
		Region:    "oss-cn-hangzhou",
		Bucket:    "my-oss-bucket",
		Manual:    true,
		Endpoint:  s.URL,
		PathStyle: true,
	}
	creds := s3prov.Credentials{AccessKey: "ak", SecretKey: "sk"}
	p, session, err := e.AddS3(t.Context(), cfg, &creds)
	if err != nil || session {
		t.Fatalf("add error=%v session=%v", err, session)
	}
	if p.Config().Provider != s3prov.ProviderAliyunOSS || p.Config().Region != "cn-hangzhou" {
		t.Fatalf("unexpected normalized config: %+v", p.Config())
	}

	// Active registry host and ListHostDevices both expose vendor badge "OSS".
	hosts := e.Registry.Hosts()
	if len(hosts) != 1 || hosts[0].Badge != "OSS" {
		t.Fatalf("expected active HostInfo badge=OSS, got %+v", hosts)
	}
	devices, err := e.ListHostDevices(t.Context())
	if err != nil || len(devices) != 1 || devices[0].Badge != "OSS" {
		t.Fatalf("expected active HostDevice badge=OSS, got %+v err=%v", devices, err)
	}

	// Persisted-only (not registered) still preserves Provider and badge="OSS".
	e.Registry.Unregister(p.HostID())
	devices, err = e.ListHostDevices(t.Context())
	if err != nil || len(devices) != 1 || devices[0].Badge != "OSS" {
		t.Fatalf("expected persisted HostDevice badge=OSS, got %+v err=%v", devices, err)
	}
	editState, err := e.GetHostEditState(t.Context(), p.HostID())
	if err != nil || editState.S3 == nil || editState.S3.Provider != s3prov.ProviderAliyunOSS {
		t.Fatalf("expected persisted Provider=aliyun-oss in edit state, got %+v err=%v", editState, err)
	}
}

func TestS3ExternalLinkPersistsAndUpdatesOffline(t *testing.T) {
	keyring.MockInit()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<ListBucketResult/>")
	}))
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	e := Engine{Store: st, Registry: provider.NewRegistry(), Search: search.New(st)}
	cfg := s3prov.Config{
		Provider: s3prov.ProviderCustom, Region: "us-east-1", Bucket: "test-bucket", Prefix: "photos/",
		Endpoint: s.URL, PathStyle: true, Manual: true, ExternalURL: "https://cdn.example.com/photos/",
	}
	creds := s3prov.Credentials{AccessKey: "ak", SecretKey: "very-secret-value"}
	p, session, err := e.AddS3(t.Context(), cfg, &creds)
	if err != nil || session {
		t.Fatalf("add error=%v session=%v", err, session)
	}
	if p.Config().ExternalURL != "https://cdn.example.com/photos" {
		t.Fatalf("external URL was not normalized: %+v", p.Config())
	}
	assertStoredExternalURL := func(want string) {
		t.Helper()
		hosts, err := st.ListHosts(t.Context())
		if err != nil || len(hosts) != 1 {
			t.Fatalf("hosts=%v err=%v", hosts, err)
		}
		var stored s3prov.Config
		if err := json.Unmarshal([]byte(hosts[0].ConfigJSON), &stored); err != nil {
			t.Fatal(err)
		}
		if stored.ExternalURL != want {
			t.Fatalf("stored external URL = %q, want %q", stored.ExternalURL, want)
		}
		if strings.Contains(hosts[0].ConfigJSON, "very-secret-value") {
			t.Fatal("credentials persisted in host JSON")
		}
	}
	assertStoredExternalURL("https://cdn.example.com/photos")

	// External link changes do not require a live S3 connection to save.
	s.Close()
	updatedCfg := p.Config()
	updatedCfg.ExternalURL = "https://new.example.com/root/"
	updated, err := e.UpdateS3Host(t.Context(), p.HostID(), updatedCfg, nil)
	if err != nil {
		t.Fatalf("update offline external URL: %v", err)
	}
	if updated.Config().ExternalURL != "https://new.example.com/root" {
		t.Fatalf("updated external URL = %q", updated.Config().ExternalURL)
	}
	assertStoredExternalURL("https://new.example.com/root")

	updatedCfg = updated.Config()
	updatedCfg.ExternalURL = ""
	cleared, err := e.UpdateS3Host(t.Context(), p.HostID(), updatedCfg, nil)
	if err != nil {
		t.Fatalf("clear offline external URL: %v", err)
	}
	if cleared.Config().ExternalURL != "" {
		t.Fatalf("cleared external URL = %q", cleared.Config().ExternalURL)
	}
	assertStoredExternalURL("")
}
