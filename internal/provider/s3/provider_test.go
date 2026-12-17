package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
)

func testProvider(t *testing.T, handler http.HandlerFunc, readOnly, conditional bool) *Provider {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	p, err := New(t.Context(), Config{
		ID: "s3-example", Bucket: "test-bucket", Prefix: "base/", Region: "us-east-1",
		Endpoint: server.URL, Manual: true, PathStyle: true, ReadOnly: readOnly, ConditionalWrites: conditional,
	}, &Credentials{AccessKey: "test", SecretKey: "secret", SessionToken: "test-session"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestListPaginationAndObjectIdentity(t *testing.T) {
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" || r.Header.Get("X-Amz-Security-Token") != "test-session" {
			t.Error("request was not signed with session credentials")
		}
		q := r.URL.Query()
		if r.Method == "GET" && q.Get("list-type") == "2" {
			if r.URL.Path != "/test-bucket" || q.Get("delimiter") != "/" || q.Get("encoding-type") != "url" {
				t.Errorf("invalid list request %s", r.URL)
			}
			fmt.Fprint(w, "<ListBucketResult><EncodingType>url</EncodingType>")
			switch q.Get("prefix") {
			case "base/":
				if q.Get("continuation-token") == "" {
					if q.Get("max-keys") != "1000" {
						t.Error("unexpected page size")
					}
					io.WriteString(w, "<IsTruncated>true</IsTruncated><NextContinuationToken>opaque+/=</NextContinuationToken>"+
						"<Contents><Key>base%2Fdocs</Key><Size>1</Size></Contents>"+
						"<CommonPrefixes><Prefix>base%2Fdocs%2F</Prefix></CommonPrefixes>")
					for i := 0; i < 998; i++ {
						fmt.Fprintf(w, "<Contents><Key>base/item-%04d</Key><Size>1</Size></Contents>", i)
					}
				} else if q.Get("continuation-token") == "opaque+/=" {
					io.WriteString(w, "<IsTruncated>false</IsTruncated><Contents><Key>base%2Fa%25%2B%E9%9B%AA.txt</Key><Size>5</Size></Contents>")
				} else {
					t.Errorf("unexpected token %q", q.Get("continuation-token"))
				}
			default:
				t.Errorf("wrong prefix %q", q.Get("prefix"))
			}
			fmt.Fprint(w, "</ListBucketResult>")
			return
		}
		if r.URL.Path != "/test-bucket/base/docs//./../a%+雪.txt" {
			t.Errorf("S3 key changed in HTTP request: %q", r.URL.Path)
		}
		w.Header().Set("ETag", `"v1"`)
		if r.Method == "HEAD" {
			w.Header().Set("Content-Length", "5")
			return
		}
		if r.Header.Get("Range") != "bytes=1-3" || r.Header.Get("If-Match") != `"v1"` {
			t.Errorf("invalid range headers %v", r.Header)
		}
		w.Header().Set("Content-Range", "bytes 1-3/5")
		w.WriteHeader(206)
		fmt.Fprint(w, "bcd")
	}, false, true)

	page, token, err := p.ListPage(t.Context(), "/", "")
	if err != nil || len(page) != 1000 || token == "" {
		t.Fatalf("page %v, token %q, error %v", page, token, err)
	}
	if page[0].Path == page[1].Path || !page[0].IsDir || page[1].IsDir {
		t.Fatalf("expected distinct directory and object: %v", page)
	}
	page, token, err = p.ListPage(t.Context(), "/", token)
	if err != nil || len(page) != 1 || page[0].Name != "a%+雪.txt" || token != "" {
		t.Fatalf("page %v, token %q, error %v", page, token, err)
	}

	target := objectPath("docs//./../a%+雪.txt", false)
	body, total, err := p.OpenRead(t.Context(), target, provider.ReadRange{Offset: 1, Length: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil || total != 5 || string(data) != "bcd" {
		t.Fatalf("range %q of %d, %v", data, total, err)
	}
}

func TestExactPathRoundTrip(t *testing.T) {
	for _, sample := range []struct {
		key string
		dir bool
	}{
		{"a//b", false}, {"a/./b", false}, {"a/b", false}, {"/", true},
		{"/a//", true}, {"a/", false}, {"a/", true}, {"a\\b%+雪", false},
	} {
		target := objectPath(sample.key, sample.dir)
		key, dir, err := parsePath(target)
		if err != nil || key != sample.key || dir != sample.dir {
			t.Fatalf("%q => %q, %v, %v", target, key, dir, err)
		}
	}
}

func TestConditionalWriteAndReadOnly(t *testing.T) {
	var writes atomic.Int64
	handler := func(w http.ResponseWriter, r *http.Request) {
		writes.Add(1)
		if r.Method != "PUT" || r.URL.Path != "/test-bucket/base/new.txt" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || string(data) != "new" {
			t.Errorf("body %q, %v", data, err)
		}
		switch writes.Load() {
		case 1:
			if r.Header.Get("If-None-Match") != "*" {
				t.Error("missing create guard")
			}
			w.WriteHeader(200)
		case 2:
			if r.Header.Get("If-Match") != `"stale"` {
				t.Error("missing replace guard")
			}
			w.WriteHeader(412)
			fmt.Fprint(w, "<Error><Code>PreconditionFailed</Code></Error>")
		default:
			t.Error("unexpected write")
		}
	}
	p := testProvider(t, handler, false, true)
	key, _ := Child("/", "new.txt", false)
	body := strings.NewReader("new")
	if err := p.Upload(t.Context(), key, body, 3, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Upload(t.Context(), key, body, 3, `"stale"`, nil); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("wanted conflict, got %v", err)
	}
	ro := testProvider(t, handler, true, true)
	if err := ro.Upload(t.Context(), key, body, 3, "", nil); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if err := ro.DeletePermanent(t.Context(), key); !errors.Is(err, ErrReadOnly) {
		t.Fatal(err)
	}
	if writes.Load() != 2 {
		t.Fatal("read-only provider sent a mutation")
	}
}

func TestMultipartCancelAndConditionalCommit(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprint("cancel=", cancel), func(t *testing.T) {
			var aborts, completions atomic.Int64
			p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch {
				case r.Method == "POST" && q.Has("uploads"):
					fmt.Fprint(w, "<InitiateMultipartUploadResult><UploadId>upload</UploadId></InitiateMultipartUploadResult>")
				case r.Method == "PUT" && q.Has("partNumber"):
					n, err := io.Copy(io.Discard, r.Body)
					if n == 0 || err != nil {
						t.Errorf("empty part: %v", err)
					}
					w.Header().Set("ETag", `"part"`)
				case r.Method == "DELETE" && q.Get("uploadId") == "upload":
					aborts.Add(1)
					w.WriteHeader(204)
				case r.Method == "POST" && q.Get("uploadId") == "upload":
					completions.Add(1)
					if r.Header.Get("If-None-Match") != "*" {
						t.Error("missing multipart completion condition")
					}
					fmt.Fprint(w, "<CompleteMultipartUploadResult><ETag>&quot;done&quot;</ETag></CompleteMultipartUploadResult>")
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL)
				}
			}, false, true)
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			data := make([]byte, (16<<20)+1)
			err := p.Upload(ctx, objectPath("large", false), bytes.NewReader(data), int64(len(data)), "", func(_ int64) {
				if cancel {
					stop()
				}
			})
			if cancel {
				if !errors.Is(err, context.Canceled) || aborts.Load() != 1 || completions.Load() != 0 {
					t.Fatalf("err=%v aborts=%d commits=%d", err, aborts.Load(), completions.Load())
				}
			} else if err != nil || aborts.Load() != 0 || completions.Load() != 1 {
				t.Fatalf("err=%v aborts=%d commits=%d", err, aborts.Load(), completions.Load())
			}
		})
	}
}

func TestDeleteOnlyEmptyFolderMarker(t *testing.T) {
	var deleted atomic.Int64
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deleted.Add(1)
			if r.URL.Path != "/test-bucket/base/empty/" {
				t.Errorf("unexpected deletion %s", r.URL)
			}
			w.WriteHeader(204)
			return
		}
		prefix := r.URL.Query().Get("prefix")
		if r.URL.Query().Get("max-keys") != "2" {
			t.Error("expected bounded emptiness check")
		}
		key := prefix
		if strings.Contains(prefix, "nonempty") {
			key += "file"
		}
		fmt.Fprintf(w, "<ListBucketResult><Contents><Key>%s</Key><Size>0</Size></Contents></ListBucketResult>", key)
	}, false, true)
	if err := p.DeletePermanent(t.Context(), objectPath("nonempty/", true)); !errors.Is(err, ErrNotEmpty) {
		t.Fatal(err)
	}
	if err := p.DeletePermanent(t.Context(), objectPath("empty/", true)); err != nil {
		t.Fatal(err)
	}
	if deleted.Load() != 1 {
		t.Fatalf("%d deletion requests", deleted.Load())
	}
}

func TestRangeFallbackIsBounded(t *testing.T) {
	for _, size := range []int{5, fullPreviewLimit + 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			var whole atomic.Int64
			p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "HEAD" {
					w.Header().Set("Content-Length", fmt.Sprint(size))
				} else if r.Header.Get("Range") != "" {
					w.WriteHeader(501)
					fmt.Fprint(w, "<Error><Code>NotImplemented</Code></Error>")
				} else {
					whole.Add(1)
					fmt.Fprint(w, "abcde")
				}
			}, false, true)
			body, total, err := p.OpenRead(t.Context(), objectPath("note", false), provider.ReadRange{Offset: 1, Length: 3})
			if size > fullPreviewLimit {
				if err == nil || whole.Load() != 0 {
					t.Fatalf("unbounded fallback: %v, requests=%d", err, whole.Load())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			got, err := io.ReadAll(body)
			if err != nil || string(got) != "bcd" || total != 5 || whole.Load() != 1 {
				t.Fatalf("%q, %d, %v, requests=%d", got, total, err, whole.Load())
			}
		})
	}
}

func TestNonConditionalWritesPreserveNamesCreateFoldersAndPrecheck(t *testing.T) {
	var created, replaced, mkdirDone atomic.Bool
	objectExists := false
	objectETag := `"v1"`
	folderExists := false

	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Match") != "" {
			t.Errorf("non-conditional write sent conditional header: If-None-Match=%q If-Match=%q",
				r.Header.Get("If-None-Match"), r.Header.Get("If-Match"))
		}
		switch {
		case r.Method == "GET" && r.URL.Query().Get("list-type") == "2":
			if folderExists {
				fmt.Fprint(w, "<ListBucketResult><Contents><Key>base/docs/</Key><Size>0</Size></Contents></ListBucketResult>")
			} else {
				fmt.Fprint(w, "<ListBucketResult/>")
			}
		case r.Method == "HEAD" && r.URL.Path == "/test-bucket/base/original.txt":
			if !objectExists {
				w.WriteHeader(404)
				return
			}
			w.Header().Set("ETag", objectETag)
			w.Header().Set("Content-Length", "3")
		case r.Method == "PUT" && r.URL.Path == "/test-bucket/base/docs/":
			folderExists = true
			mkdirDone.Store(true)
			w.WriteHeader(200)
		case r.Method == "PUT" && r.URL.Path == "/test-bucket/base/original.txt":
			data, _ := io.ReadAll(r.Body)
			if string(data) == "new" {
				objectExists = true
				created.Store(true)
			} else if string(data) == "updated" {
				objectETag = `"v2"`
				replaced.Store(true)
			} else {
				t.Errorf("unexpected upload body %q", data)
			}
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	}, false, false)

	target, err := p.NewObjectPath(objectPath("original.txt", false))
	if err != nil {
		t.Fatal(err)
	}
	if target != objectPath("original.txt", false) {
		t.Fatalf("expected original object path to be preserved, got %q", target)
	}

	folder, _ := Child("/", "docs", true)
	if err := p.Mkdir(t.Context(), folder); err != nil {
		t.Fatalf("expected non-conditional Mkdir to succeed: %v", err)
	}
	if err := p.Mkdir(t.Context(), folder); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("expected duplicate folder to return ErrConflict, got %v", err)
	}

	if err := p.Upload(t.Context(), target, strings.NewReader("new"), 3, "", nil); err != nil {
		t.Fatalf("expected non-conditional create to succeed: %v", err)
	}
	if err := p.Upload(t.Context(), target, strings.NewReader("dup"), 3, "", nil); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("expected duplicate create to return ErrConflict, got %v", err)
	}
	if err := p.Upload(t.Context(), target, strings.NewReader("stale"), 5, `"stale"`, nil); !errors.Is(err, provider.ErrConflict) {
		t.Fatalf("expected stale replace ETag to return ErrConflict, got %v", err)
	}
	if err := p.Upload(t.Context(), target, strings.NewReader("updated"), 7, `"v1"`, nil); err != nil {
		t.Fatalf("expected matching ETag replace to succeed: %v", err)
	}
	if !mkdirDone.Load() || !created.Load() || !replaced.Load() {
		t.Fatalf("missing expected writes: mkdir=%v created=%v replaced=%v", mkdirDone.Load(), created.Load(), replaced.Load())
	}
}

func TestPresetsAndEndpointDerivation(t *testing.T) {
	cases := []struct {
		provider string
		region   string
		override string
		wantEP   string
		wantReg  string
		wantBadg string
	}{
		{ProviderAWS, "us-west-2", "", "", "us-west-2", "AWS S3"},
		{ProviderR2, "auto", "https://abc.r2.cloudflarestorage.com", "https://abc.r2.cloudflarestorage.com", "auto", "R2"},
		{ProviderAliyunOSS, "cn-hangzhou", "", "https://s3.oss-cn-hangzhou.aliyuncs.com", "cn-hangzhou", "OSS"},
		{ProviderAliyunOSS, "oss-cn-shanghai", "", "https://s3.oss-cn-shanghai.aliyuncs.com", "cn-shanghai", "OSS"},
		{ProviderAliyunOSS, "cn-hangzhou", "https://oss.example.com", "https://oss.example.com", "cn-hangzhou", "OSS"},
		{ProviderTencentCOS, "ap-guangzhou", "", "https://cos.ap-guangzhou.myqcloud.com", "ap-guangzhou", "COS"},
		{ProviderQiniuKodo, "cn-east-1", "", "https://s3.cn-east-1.qiniucs.com", "cn-east-1", "Kodo"},
		{ProviderVolcengineTOS, "cn-beijing", "", "https://tos-s3-cn-beijing.volces.com", "cn-beijing", "TOS"},
		{ProviderCustom, "us-east-1", "https://minio.local:9000", "https://minio.local:9000", "us-east-1", "S3"},
	}
	for _, tc := range cases {
		p, err := New(t.Context(), Config{
			ID:       "s3-test",
			Provider: tc.provider,
			Bucket:   "demo-bucket",
			Region:   tc.region,
			Endpoint: tc.override,
			Manual:   true,
		}, &Credentials{AccessKey: "ak", SecretKey: "sk"})
		if err != nil {
			t.Fatalf("%s/%s: unexpected error: %v", tc.provider, tc.region, err)
		}
		if got := p.EffectiveEndpoint(); got != tc.wantEP {
			t.Fatalf("%s/%s: endpoint=%q, want %q", tc.provider, tc.region, got, tc.wantEP)
		}
		if got := p.Config().Region; got != tc.wantReg {
			t.Fatalf("%s/%s: region=%q, want %q", tc.provider, tc.region, got, tc.wantReg)
		}
		if got := p.Badge(); got != tc.wantBadg {
			t.Fatalf("%s/%s: badge=%q, want %q", tc.provider, tc.region, got, tc.wantBadg)
		}
	}

	// Reject invalid region when auto-deriving endpoint.
	if _, err := New(t.Context(), Config{
		ID:       "s3-bad",
		Provider: ProviderAliyunOSS,
		Bucket:   "demo-bucket",
		Region:   "bad/region",
		Manual:   true,
	}, &Credentials{AccessKey: "ak", SecretKey: "sk"}); err == nil {
		t.Fatal("expected invalid region slug to fail")
	}

	// Legacy endpoint inference without explicit Provider field.
	inferCases := map[string]string{
		"":                                            ProviderAWS,
		"https://acct.r2.cloudflarestorage.com":       ProviderR2,
		"https://s3.oss-cn-hangzhou.aliyuncs.com":     ProviderAliyunOSS,
		"https://oss-cn-beijing-internal.aliyuncs.com": ProviderAliyunOSS,
		"https://cos.ap-shanghai.myqcloud.com":        ProviderTencentCOS,
		"https://s3.cn-east-1.qiniucs.com":            ProviderQiniuKodo,
		"https://tos-s3-cn-beijing.volces.com":        ProviderVolcengineTOS,
		"https://tos-s3-cn-beijing.ivolces.com":       ProviderVolcengineTOS,
		"https://minio.internal:9000":                 ProviderCustom,
	}
	for ep, want := range inferCases {
		if got := ResolveProvider("", ep); got != want {
			t.Fatalf("ResolveProvider(%q)=%q, want %q", ep, got, want)
		}
	}
}

func TestLostUploadResponseReportsUncertainCommit(t *testing.T) {
	var writes atomic.Int64
	p := testProvider(t, func(w http.ResponseWriter, r *http.Request) {
		writes.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		conn.Close()
	}, false, true)
	err := p.Upload(t.Context(), objectPath("lost.txt", false), strings.NewReader("new"), 3, "", nil)
	if !errors.Is(err, ErrCommitUnknown) || writes.Load() != 1 {
		t.Fatalf("err=%v requests=%d", err, writes.Load())
	}
}
