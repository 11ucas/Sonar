package smb

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func perfSMBProvider(b *testing.B, payload []byte) *Provider {
	b.Helper()
	fs := newFakeFS()
	mod := time.Unix(1700000100, 0)
	for i := 0; i < 500; i++ {
		fs.addFile(fmt.Sprintf("file-%04d.txt", i), []byte("smb-bench"), mod)
	}
	fs.addFile("bench.bin", payload, mod)
	factory := newFakeFactory(fs)
	p := New(Config{HostID: "smb-bench", Name: "SMB Bench", Addr: "192.0.2.10", Share: "share", Username: "user", Password: "pass"})
	p.dial = factory.dial
	return p
}

func BenchmarkSMBListDir500(b *testing.B) {
	p := perfSMBProvider(b, []byte("x"))
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := p.ListDir(ctx, "/")
		if err != nil || len(entries) < 500 {
			b.Fatalf("entries=%d err=%v", len(entries), err)
		}
	}
}

func BenchmarkSMBRead1MB(b *testing.B) {
	payload := bytes.Repeat([]byte("smb-bench-data-!"), 1<<20/15+1)[:1<<20]
	p := perfSMBProvider(b, payload)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, _, err := p.OpenRead(ctx, "/bench.bin", provider.ReadRange{})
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
