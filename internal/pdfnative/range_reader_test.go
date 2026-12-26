package pdfnative

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func rangeTestServer(t *testing.T, data []byte, delay time.Duration) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var requests atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		http.ServeContent(w, r, "data.bin", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv, &requests
}

func TestRangeReaderLRUAndRefetch(t *testing.T) {
	blockSize := 1024
	data := make([]byte, 4*blockSize+300)
	for i := range data {
		data[i] = byte((i*31 + 7) & 0xff)
	}
	srv, requests := rangeTestServer(t, data, 0)
	ctx := context.Background()
	r := newRangeReader(srv.Client(), ctx, srv.URL, int64(len(data)), blockSize)
	defer r.Close()
	r.mu.Lock()
	r.maxCacheBytes = int64(2 * blockSize)
	r.mu.Unlock()
	r.beginOp(ctx)
	defer r.endOp()

	// Read blocks 0 and 1.
	buf := make([]byte, 2*blockSize)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("read blocks 0-1: %v", err)
	}
	if !bytes.Equal(buf, data[:2*blockSize]) {
		t.Fatal("first read data mismatch")
	}
	// Read block 2, which must evict cached blocks under the 2-block budget.
	buf2 := make([]byte, blockSize)
	if _, err := io.ReadFull(r, buf2); err != nil {
		t.Fatalf("read block 2: %v", err)
	}
	if !bytes.Equal(buf2, data[2*blockSize:3*blockSize]) {
		t.Fatal("block 2 data mismatch")
	}
	// Read block 3 and the partial last block.
	block3 := make([]byte, blockSize)
	if _, err := io.ReadFull(r, block3); err != nil {
		t.Fatalf("read block 3: %v", err)
	}
	if !bytes.Equal(block3, data[3*blockSize:4*blockSize]) {
		t.Fatal("block 3 data mismatch")
	}
	last := make([]byte, 300)
	if _, err := io.ReadFull(r, last); err != nil {
		t.Fatalf("read last partial block: %v", err)
	}
	if !bytes.Equal(last, data[4*blockSize:]) {
		t.Fatal("last block data mismatch")
	}
	if _, err := r.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("read at EOF err = %v, want io.EOF", err)
	}
	// Seek back to the beginning: block 0 was evicted and must be re-fetched.
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	again := make([]byte, blockSize)
	if _, err := io.ReadFull(r, again); err != nil {
		t.Fatalf("re-read block 0: %v", err)
	}
	if !bytes.Equal(again, data[:blockSize]) {
		t.Fatal("re-fetched block 0 data mismatch")
	}
	if got := r.bytesFetchedCount(); got <= int64(len(data)) {
		t.Errorf("bytes fetched = %d, want > file size %d due to re-fetch after eviction", got, len(data))
	}
	if got := requests.Load(); got < 5 {
		t.Errorf("range requests = %d, want at least 5", got)
	}
	if r.cacheBytes > r.maxCacheBytes {
		t.Errorf("cache bytes %d exceed bound %d", r.cacheBytes, r.maxCacheBytes)
	}
	// Seeking before start must fail.
	if _, err := r.Seek(-1, io.SeekStart); err == nil {
		t.Error("Seek(-1) returned nil error")
	}
	// SeekEnd arithmetic.
	if pos, err := r.Seek(-300, io.SeekEnd); err != nil || pos != int64(len(data)-300) {
		t.Errorf("Seek(-300, End) = %d, %v", pos, err)
	}
}

func TestRangeReaderPrefetchParallel(t *testing.T) {
	blockSize := 1024
	data := make([]byte, 8*blockSize)
	for i := range data {
		data[i] = byte(i)
	}
	srv, _ := rangeTestServer(t, data, 150*time.Millisecond)
	ctx := context.Background()
	r := newRangeReader(srv.Client(), ctx, srv.URL, int64(len(data)), blockSize)
	defer r.Close()
	r.beginOp(ctx)
	defer r.endOp()

	start := time.Now()
	r.Prefetch(0, uint64(blockSize))
	r.Prefetch(4*uint64(blockSize), uint64(blockSize))
	if err := r.waitPrefetch(ctx); err != nil {
		t.Fatalf("waitPrefetch: %v", err)
	}
	elapsed := time.Since(start)
	if elapsed > 280*time.Millisecond {
		t.Errorf("two prefetch hints took %v, expected parallel execution (~150ms)", elapsed)
	}
	if !r.IsAvailable(0, uint64(blockSize)) || !r.IsAvailable(4*uint64(blockSize), uint64(blockSize)) {
		t.Errorf("prefetched ranges not available: avail0=%v avail4=%v", r.IsAvailable(0, uint64(blockSize)), r.IsAvailable(4*uint64(blockSize), uint64(blockSize)))
	}
	// Reading prefetched data must not issue another request.
	before := r.requestCountValue()
	if _, err := r.Seek(4*int64(blockSize), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, blockSize)
	if _, err := io.ReadFull(r, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data[4*blockSize:5*blockSize]) {
		t.Fatal("prefetched data mismatch")
	}
	if r.requestCountValue() != before {
		t.Errorf("reading prefetched block issued extra requests: %d -> %d", before, r.requestCountValue())
	}
}

func TestRangeReaderCancellation(t *testing.T) {
	data := make([]byte, 4*1024)
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	r := newRangeReader(srv.Client(), context.Background(), srv.URL, int64(len(data)), 1024)
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	r.beginOp(ctx)
	defer r.endOp()
	r.Prefetch(0, 1024)
	start := time.Now()
	err := r.waitPrefetch(ctx)
	if err == nil {
		t.Fatal("waitPrefetch with canceled context returned nil error")
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("canceled waitPrefetch returned after %v", time.Since(start))
	}
	if _, err := r.Read(make([]byte, 16)); err == nil {
		t.Error("Read after canceled context returned nil error")
	}
}
