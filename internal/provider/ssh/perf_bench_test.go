package sshprov

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/11ucas/sonar/internal/provider"
	"golang.org/x/crypto/ssh"
)

func perfSSHProvider(b *testing.B, payload []byte) (*Provider, string, string) {
	b.Helper()
	root := b.TempDir()
	for i := 0; i < 300; i++ {
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f-%04d.txt", i)), []byte("ssh-bench"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	file := filepath.Join(root, "bench.bin")
	if err := os.WriteFile(file, payload, 0o644); err != nil {
		b.Fatal(err)
	}
	addr, _ := startHashTestSSHServer(b, root)
	p := New(Config{
		Name: "ssh-bench", Addr: addr, User: "sonar", Password: "secret",
		RootDir: remoteHashTestPath(b, root), HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	b.Cleanup(func() { _ = p.Close() })
	if err := p.Connect(context.Background()); err != nil {
		b.Fatal(err)
	}
	return p, remoteHashTestPath(b, file), root
}

func BenchmarkSSHListDir300(b *testing.B) {
	p, _, root := perfSSHProvider(b, []byte("x"))
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, err := p.ListDir(ctx, root)
		if err != nil || len(entries) < 300 {
			b.Fatalf("entries=%d err=%v", len(entries), err)
		}
	}
}

func BenchmarkSSHRead1MB(b *testing.B) {
	payload := bytes.Repeat([]byte("ssh-bench-data-!"), 1<<20/15+1)[:1<<20]
	p, file, _ := perfSSHProvider(b, payload)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rc, _, err := p.OpenRead(ctx, file, provider.ReadRange{})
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

func BenchmarkSSHHash32KB(b *testing.B) {
	payload := bytes.Repeat([]byte("hash"), 8<<10)
	p, file, _ := perfSSHProvider(b, payload)
	ctx := context.Background()
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Hash(ctx, file); err != nil {
			b.Fatal(err)
		}
	}
}
