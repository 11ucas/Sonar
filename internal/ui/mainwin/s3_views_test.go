package mainwin

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/engine"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/egoist/mygo/ui"
)

func TestS3DesktopListsPagesAndExactPrefixes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("list-type") != "2" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, "<ListBucketResult>")
		switch q.Get("prefix") {
		case "start/":
			if q.Get("continuation-token") == "root-next" {
				fmt.Fprint(w, "<Contents><Key>start/later.txt</Key><Size>5</Size></Contents>")
			} else {
				fmt.Fprint(w, "<IsTruncated>true</IsTruncated><NextContinuationToken>root-next</NextContinuationToken><CommonPrefixes><Prefix>start/docs/</Prefix></CommonPrefixes><Contents><Key>start/docs</Key><Size>5</Size></Contents>")
			}
		case "start/docs/":
			if q.Get("continuation-token") == "child-next" {
				fmt.Fprint(w, "<Contents><Key>start/docs/later-child</Key><Size>5</Size></Contents>")
			} else {
				fmt.Fprint(w, "<IsTruncated>true</IsTruncated><NextContinuationToken>child-next</NextContinuationToken><CommonPrefixes><Prefix>start/docs/./</Prefix></CommonPrefixes>")
			}
		default:
			t.Errorf("unexpected prefix %q", q.Get("prefix"))
		}
		fmt.Fprint(w, "</ListBucketResult>")
	}))
	defer server.Close()
	a := newS3DirectoryTestApp(t, server.URL)
	tab := a.curTab()
	if len(tab.Entries) != 2 || tab.s3Next != "root-next" {
		t.Fatalf("unexpected root page %#v, %q", tab.Entries, tab.s3Next)
	}
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	if !tt.HasText("Read only") || !tt.HasText("Load more") || tt.HasText("Upload files") {
		t.Fatal("read-only S3 controls are incorrect")
	}
	a.loadMoreS3(tab)
	if len(tab.Entries) != 3 || tab.s3Next != "" {
		t.Fatalf("unexpected final root page %#v, %q", tab.Entries, tab.s3Next)
	}
	a.SetViewMode(ViewTree)
	dir, _ := s3prov.Child("/", "docs", true)
	a.toggleTreeDir(tab, dir)
	if tab.s3TreeNext[dir] != "child-next" {
		t.Fatalf("missing child page token, rows: %#v", tab.TreeRows)
	}
	a.fetchTreeDirPage(tab, dir, tab.s3TreeNext[dir], false, nil)
	if entries := tab.TreeChildren[dir]; len(entries) != 2 || entries[0].Name != "." || tab.s3TreeNext[dir] != "" {
		t.Fatalf("unexpected child page %#v", entries)
	}
}

func newS3DirectoryTestApp(t *testing.T, endpoint string) *App {
	t.Helper()
	cfg := config.Default()
	cfg.Language = "en"
	cfg.IndexRoots = []string{t.TempDir()}
	e, err := engine.New(cfg, engine.Options{DBPath: ":memory:", IdentityDir: t.TempDir(), DisableWatcher: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	p, err := s3prov.New(t.Context(), s3prov.Config{
		ID: "s3-ui", Bucket: "test-bucket", Prefix: "start/", Region: "auto", PathStyle: true, Manual: true, ReadOnly: true,
		Endpoint: endpoint,
	}, &s3prov.Credentials{AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	e.Registry.Register(p)
	a := NewAppForHost(e, p.HostID(), "/")
	t.Cleanup(a.Close)
	a.setPreviewOpen(false)
	a.dirLoadAsyncFn = func(fn func()) { fn() }
	a.treeLoadAsyncFn = func(fn func()) { fn() }
	return a
}

func TestS3DirectorySearchPaginationRetryAndCancellation(t *testing.T) {
	var failLast atomic.Bool
	failLast.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("delimiter") != "/" {
			t.Error("search must list only direct entries")
		}
		if q.Get("prefix") == "start/next/" {
			fmt.Fprint(w, "<ListBucketResult><Contents><Key>start/next/fresh.txt</Key><Size>1</Size></Contents></ListBucketResult>")
			return
		}
		if q.Get("prefix") != "start/" {
			t.Errorf("unexpected listing: %s", r.URL.RawQuery)
		}
		switch q.Get("continuation-token") {
		case "":
			fmt.Fprint(w, "<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>two</NextContinuationToken><CommonPrefixes><Prefix>start/next/</Prefix></CommonPrefixes></ListBucketResult>")
		case "two":
			fmt.Fprint(w, "<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>three</NextContinuationToken><Contents><Key>start/other.txt</Key><Size>1</Size></Contents></ListBucketResult>")
		case "three":
			if failLast.Load() {
				http.Error(w, "<Error><Code>AccessDenied</Code></Error>", http.StatusForbidden)
				return
			}
			fmt.Fprint(w, "<ListBucketResult><Contents><Key>start/final-match.txt</Key><Size>1</Size></Contents></ListBucketResult>")
		default:
			t.Errorf("unexpected token: %s", q.Get("continuation-token"))
		}
	}))
	defer server.Close()

	a := newS3DirectoryTestApp(t, server.URL)
	tab := a.curTab()
	reveals := captureSkeletonReveals(t, a)
	var queued []func()
	a.dirLoadAsyncFn = func(fn func()) { queued = append(queued, fn) }
	pop := func() func() {
		t.Helper()
		if len(queued) != 1 {
			t.Fatalf("expected one queued page, got %d", len(queued))
		}
		fn := queued[0]
		queued = nil
		return fn
	}
	tt := ui.NewTester(a.View, 900, 670)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("final")
	if !tt.HasText(a.t("s3.searching_directory")) || tt.HasText(a.t("pane.no_directory_matches")) {
		t.Fatal("search must show progress before all pages arrive")
	}
	(*reveals)[0]()
	if !tab.s3PageSkeleton.visible || tab.browsingSkeletonVisible() {
		t.Fatal("a slow search page must show a local placeholder")
	}
	pop()()
	pop()()
	tt.Frame()
	if !tt.HasText(a.t("s3.search_incomplete")) || tt.HasText(a.t("pane.no_directory_matches")) ||
		len(tab.Entries) != 2 || tab.s3Next != "three" {
		t.Fatal("page failure should preserve partial entries and offer retry without a final empty state")
	}

	failLast.Store(false)
	if err := tt.Click(a.t("s3.search_retry")); err != nil {
		t.Fatal(err)
	}
	tt.Type("-match")
	pop()()
	tt.Frame()
	if tab.s3Next != "" || tab.FilterText != "final-match" || len(tab.Filtered) != 1 || tab.Filtered[0].Name != "final-match.txt" {
		t.Fatalf("retry should find a match on the final page using the latest query: %+v", tab.Filtered)
	}
	tt.Type("-missing")
	if !tt.HasText(a.t("pane.no_directory_matches")) {
		t.Fatal("expected final empty state after completing pagination")
	}

	a.refreshTabPreserveSelection(tab)
	pop()()
	stale := pop()
	tt.Key(0, ui.KeyEscape)
	stale()
	tt.Frame()
	if tab.s3LoadingMore || tab.SearchOpen || len(queued) != 0 || len(tab.Entries) != 1 {
		t.Fatal("closing search must cancel pagination and ignore stale results")
	}

	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("final")
	stale = pop()
	a.navigateTo(tab, tab.HostID, s3prov.DirectoryPath("/next/"), "")
	pop()()
	stale()
	tt.Frame()
	if tab.SearchOpen || len(tab.Entries) != 1 || tab.Entries[0].Name != "fresh.txt" || len(queued) != 0 {
		t.Fatalf("previous-directory page affected new directory: %+v", tab.Entries)
	}
}

func TestS3DownloadPublishesOnlyCompleteFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "4")
		if r.URL.Path == "/test-bucket/truncated" {
			io.WriteString(w, "bad")
			return
		}
		io.WriteString(w, "good")
	}))
	defer server.Close()
	p, err := s3prov.New(t.Context(), s3prov.Config{
		ID: "s3-ui", Bucket: "test-bucket", Region: "auto", PathStyle: true, Manual: true, Endpoint: server.URL,
	}, &s3prov.Credentials{AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dest := filepath.Join(dir, "download.txt")
	bad, _ := s3prov.Child("/", "truncated", false)
	ok, _ := s3prov.Child("/", "good", false)
	progress := func(string) {}
	if err := downloadS3File(t.Context(), p, bad, dest, false, progress); err == nil {
		t.Fatal("expected truncated stream error")
	}
	if names, err := os.ReadDir(dir); err != nil || len(names) != 0 {
		t.Fatalf("partial download left a file: %v, %v", names, err)
	}
	if err := downloadS3File(t.Context(), p, ok, dest, false, progress); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(dest); err != nil || string(data) != "good" {
		t.Fatalf("data=%q err=%v", data, err)
	}
	if err := downloadS3File(t.Context(), p, ok, dest, false, progress); err == nil {
		t.Fatal("existing file replaced without permission")
	}
}

func TestUsesS3(t *testing.T) {
	tab1 := &Tab{ID: 1, HostID: provider.LocalHostID}
	tab2 := &Tab{ID: 2}
	app := &App{dirRoot: &DirSplitNode{ID: 1, Pane: &DirPane{ID: 1, Tabs: []*Tab{tab1, tab2}}}}
	if app.UsesS3() {
		t.Fatal("local tabs reported as S3")
	}
	tab2.HostID = "s3-bucket"
	if !app.UsesS3() {
		t.Fatal("expected an S3 tab to mark the window")
	}
}

func TestS3DeleteBatchRetriesOnlyFailedObjects(t *testing.T) {
	var goodRequests, deniedRequests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/test-bucket/good":
			goodRequests.Add(1)
		case "/test-bucket/denied":
			if deniedRequests.Add(1) == 1 {
				w.WriteHeader(403)
				fmt.Fprint(w, "<Error><Code>AccessDenied</Code></Error>")
				return
			}
		default:
			t.Errorf("unexpected deletion %s", r.URL)
		}
		w.WriteHeader(204)
	}))
	defer server.Close()
	p, err := s3prov.New(t.Context(), s3prov.Config{
		ID: "s3-ui", Bucket: "test-bucket", Region: "auto", PathStyle: true, Manual: true, Endpoint: server.URL,
	}, &s3prov.Credentials{AccessKey: "test", SecretKey: "test"})
	if err != nil {
		t.Fatal(err)
	}
	good, _ := s3prov.Child("/", "good", false)
	denied, _ := s3prov.Child("/", "denied", false)
	entries := []provider.Entry{{Path: good}, {Path: denied}}
	progress := func(string) {}
	deleted, failed, detail, err := deleteS3Entries(t.Context(), p, entries, progress)
	if err != nil || len(deleted) != 1 || deleted[0] != good || len(failed) != 1 || failed[0].Path != denied || !strings.Contains(strings.Join(detail, ""), "AccessDenied") {
		t.Fatalf("deleted=%v, failed=%v, detail=%v, err=%v", deleted, failed, detail, err)
	}
	deleted, failed, detail, err = deleteS3Entries(t.Context(), p, failed, progress)
	if err != nil || len(deleted) != 1 || deleted[0] != denied || len(failed) != 0 || len(detail) != 0 || goodRequests.Load() != 1 || deniedRequests.Load() != 2 {
		t.Fatalf("retry did not isolate the failure: deleted=%v, failed=%v, detail=%v, err=%v", deleted, failed, detail, err)
	}
}
