package mountfs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func testPattern(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('a' + i%26)
	}
	return b
}

func TestFileReadCrossChunkAndEOF(t *testing.T) {
	data := []byte("abcdefghij")
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": string(data)})
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxChunkBytes = 64
	})
	ctx := context.Background()
	file, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if file.Size() != 10 || file.Path() != "/f.txt" {
		t.Fatalf("file meta = %d %s", file.Size(), file.Path())
	}
	got, err := file.Read(ctx, 0, 4)
	if err != nil || string(got) != "abcd" {
		t.Fatalf("Read(0,4) = %q, %v", got, err)
	}
	buf := make([]byte, 6)
	n, err := file.ReadAt(ctx, buf, 2)
	if err != nil || n != 6 || string(buf) != "cdefgh" {
		t.Fatalf("ReadAt(2,6) = %d %q %v", n, buf, err)
	}
	// Last partial chunk and EOF behavior.
	got, err = file.Read(ctx, 8, 4)
	if err != nil || string(got) != "ij" {
		t.Fatalf("Read(8,4) = %q, %v", got, err)
	}
	if got, err := file.Read(ctx, 10, 4); err != nil || len(got) != 0 {
		t.Fatalf("Read EOF = %q, %v", got, err)
	}
	partial := make([]byte, 10)
	n, err = file.ReadAt(ctx, partial, 7)
	if n != 3 || !errors.Is(err, io.EOF) || string(partial[:3]) != "hij" {
		t.Fatalf("ReadAt to EOF = %d %q %v", n, partial[:3], err)
	}
	if n, err := file.ReadAt(ctx, make([]byte, 0), 10); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("zero len EOF = %d %v", n, err)
	}
	if _, err := file.ReadAt(ctx, buf, -1); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("negative offset err = %v", err)
	}
	// Chunk reuse: three distinct chunks fetched once despite cross-chunk reads.
	_, _, openCalls := fp.counts()
	if openCalls != 3 {
		t.Fatalf("open calls = %d, want 3: %+v", openCalls, fp.rangeSnapshot())
	}
	ranges := fp.rangeSnapshot()
	want := []struct{ off, length int64 }{{0, 4}, {4, 4}, {8, 2}}
	for i, w := range want {
		if ranges[i].Offset != w.off || ranges[i].Length != w.length {
			t.Fatalf("range[%d] = %+v, want %+v", i, ranges[i], w)
		}
	}
}

func TestFileReadRetriesTransientErrors(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": "0123456789"})
	fp.setOpenFailure(2, provider.ErrHostOffline)
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxRetries = 2
		c.RetryBackoff = time.Millisecond
	})
	ctx := context.Background()
	file, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := file.Read(ctx, 0, 4)
	if err != nil || string(got) != "0123" {
		t.Fatalf("read after retries = %q, %v", got, err)
	}
	_, _, openCalls := fp.counts()
	if openCalls != 3 {
		t.Fatalf("open calls = %d, want 3", openCalls)
	}
	if stats := fs.Stats(); stats.Retries != 2 {
		t.Fatalf("retries = %d, want 2", stats.Retries)
	}
}

func TestFileReadExhaustsRetries(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": "0123456789"})
	fp.setOpenFailure(10, provider.ErrHostOffline)
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxRetries = 2
		c.RetryBackoff = time.Millisecond
	})
	file, err := fs.Open(context.Background(), "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Read(context.Background(), 0, 4); !errors.Is(err, provider.ErrHostOffline) {
		t.Fatalf("exhausted read err = %v", err)
	}
	_, _, openCalls := fp.counts()
	if openCalls != 3 {
		t.Fatalf("open calls = %d, want 3", openCalls)
	}
	if fs.Stats().Retries != 2 {
		t.Fatalf("retries = %d, want 2", fs.Stats().Retries)
	}
}

func TestFileReadDoesNotRetryPermanentError(t *testing.T) {
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": "0123456789"})
	fp.setOpenFailure(1, os.ErrNotExist)
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxRetries = 3
		c.RetryBackoff = time.Millisecond
	})
	file, err := fs.Open(context.Background(), "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Read(context.Background(), 0, 4); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("permanent err = %v", err)
	}
	_, _, openCalls := fp.counts()
	if openCalls != 1 || fs.Stats().Retries != 0 {
		t.Fatalf("openCalls=%d retries=%d", openCalls, fs.Stats().Retries)
	}
}

func TestFileReadAhead(t *testing.T) {
	data := testPattern(10)
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": string(data)})
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxChunkBytes = 64
		c.ReadAheadChunks = 2
	})
	ctx := context.Background()
	file, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := file.Read(ctx, 0, 4)
	if err != nil || !bytes.Equal(got, data[:4]) {
		t.Fatalf("first read = %q, %v", got, err)
	}
	// Wait for background prefetch of chunks 1 and 2 to populate the cache.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if fs.chunks.has(chunkKey{path: "/f.txt", index: 1}) && fs.chunks.has(chunkKey{path: "/f.txt", index: 2}) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !fs.chunks.has(chunkKey{path: "/f.txt", index: 1}) || !fs.chunks.has(chunkKey{path: "/f.txt", index: 2}) {
		t.Fatal("read-ahead did not populate following chunks")
	}
	rest, err := file.Read(ctx, 4, 6)
	if err != nil || !bytes.Equal(rest, data[4:]) {
		t.Fatalf("rest read = %q, %v", rest, err)
	}
	_, _, openCalls := fp.counts()
	if openCalls != 3 {
		t.Fatalf("open calls = %d, want 3 (no refetch for prefetched chunks)", openCalls)
	}
	if fs.Stats().ReadAhead == 0 {
		t.Fatal("expected read-ahead counter")
	}
}

func TestChunkCacheEvictionAndInvalidate(t *testing.T) {
	data := testPattern(16)
	fp := newFakeProvider("daemon", map[string]string{"/f.txt": string(data)})
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 4
		c.MaxChunkBytes = 8
	})
	ctx := context.Background()
	file, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	for off := int64(0); off < 12; off += 4 {
		if _, err := file.Read(ctx, off, 4); err != nil {
			t.Fatal(err)
		}
	}
	stats := fs.Stats()
	if stats.ChunkEntries > 2 || stats.ChunkBytes > 8 || stats.Evictions == 0 {
		t.Fatalf("chunk cache stats = %+v", stats)
	}
	// Chunk 1 is cached (chunk 0 was evicted by chunk 2).
	_, _, before := fp.counts()
	if _, err := file.Read(ctx, 4, 4); err != nil {
		t.Fatal(err)
	}
	_, _, after := fp.counts()
	if after != before {
		t.Fatalf("expected cached chunk read, open calls %d -> %d", before, after)
	}
	if fs.Stats().ChunkHits == 0 {
		t.Fatal("expected chunk hit counter")
	}
	if _, err := file.Read(ctx, 0, 4); err != nil {
		t.Fatal(err)
	}
	_, _, afterEvicted := fp.counts()
	if afterEvicted != after+1 {
		t.Fatalf("expected evicted chunk refetch, calls %d -> %d", after, afterEvicted)
	}
	// Invalidate clears caches and refreshes changed provider content.
	fp.setFile("/f.txt", []byte("newdata"))
	if err := fs.Invalidate("/f.txt"); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat(ctx, "/f.txt")
	if err != nil || e.Size != 7 {
		t.Fatalf("refreshed stat = %+v, %v", e, err)
	}
	fresh, err := fs.Open(ctx, "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Read(ctx, 0, 7); err != nil || string(got) != "newdata" {
		t.Fatalf("fresh read = %q, %v", got, err)
	}
	if stats := fs.Stats(); stats.ChunkBytes > 8 {
		t.Fatalf("chunk bytes after invalidate/read = %+v", stats)
	}
}

func TestFileReadConcurrencyLimitAndCancel(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c", "d"} {
		files["/"+name] = string(testPattern(8))
	}
	fp := newFakeProvider("daemon", files)
	fp.setOpenHook(func(provider.ReadRange) { time.Sleep(10 * time.Millisecond) })
	fs := newTestFS(t, fp, "", func(c *Config) {
		c.ChunkSize = 8
		c.MaxConcurrent = 2
	})
	ctx := context.Background()
	var wg sync.WaitGroup
	for name, content := range files {
		file, err := fs.Open(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func(file *File, want string) {
			defer wg.Done()
			got, err := file.Read(ctx, 0, len(want))
			if err != nil || string(got) != want {
				t.Errorf("read = %q, %v", got, err)
			}
		}(file, content)
	}
	wg.Wait()
	fp.mu.Lock()
	maxActive := fp.maxActive
	fp.mu.Unlock()
	if maxActive > 2 || maxActive == 0 {
		t.Fatalf("max active = %d, want 1..2", maxActive)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	file, _ := fs.Open(ctx, "/a")
	if _, err := file.Read(canceled, 0, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read err = %v", err)
	}
}
