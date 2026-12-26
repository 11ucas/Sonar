package s3

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func perfS3Provider(b *testing.B, payload []byte) *Provider {
	b.Helper()
	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method == http.MethodGet && q.Get("list-type") == "2" {
			w.Header().Set("Content-Type", "application/xml")
			var sb strings.Builder
			sb.WriteString(`<ListBucketResult><EncodingType>url</EncodingType><IsTruncated>false</IsTruncated>`)
			for i := 0; i < 1000; i++ {
				fmt.Fprintf(&sb, `<Contents><Key>base%%2Fitem-%04d.txt</Key><Size>16</Size></Contents>`, i)
			}
			sb.WriteString(`</ListBucketResult>`)
			io.WriteString(w, sb.String())
			return
		}
		if r.URL.Path == "/test-bucket/base/bench.bin" {
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			if r.Method == http.MethodHead {
				return
			}
			http.ServeContent(w, r, "bench.bin", time.Time{}, bytes.NewReader(payload))
			return
		}
		http.NotFound(w, r)
	}
	server := httptest.NewServer(http.HandlerFunc(handler))
	b.Cleanup(server.Close)
	p, err := New(context.Background(), Config{
		ID: "s3-bench", Bucket: "test-bucket", Prefix: "base/", Region: "us-east-1",
		Endpoint: server.URL, Manual: true, PathStyle: true,
	}, &Credentials{AccessKey: "test", SecretKey: "secret"})
	if err != nil {
		b.Fatal(err)
	}
	return p
}

func BenchmarkS3List1000(b *testing.B) {
	p := perfS3Provider(b, []byte("x"))
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		page, _, err := p.ListPage(ctx, "/", "")
		if err != nil || len(page) != 1000 {
			b.Fatalf("entries=%d err=%v", len(page), err)
		}
	}
}

func BenchmarkS3Read1MB(b *testing.B) {
	payload := bytes.Repeat([]byte("s3-bench-data-"), 1<<20/14+1)[:1<<20]
	p := perfS3Provider(b, payload)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, _, err := p.OpenRead(ctx, objectPath("bench.bin", false), provider.ReadRange{})
		if err != nil {
			b.Fatal(err)
		}
		n, err := io.Copy(io.Discard, rc)
		rc.Close()
		if err != nil || n != int64(len(payload)) {
			b.Fatalf("n=%d err=%v", n, err)
		}
	}
}
