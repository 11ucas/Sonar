package mainwin

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

type audioTestFetch struct {
	mu      sync.Mutex
	payload []byte
	offsets []int64
	fail    func(offset int64) error
}

func (f *audioTestFetch) fetch(ctx context.Context, offset, length int64) ([]byte, int64, error) {
	f.mu.Lock()
	f.offsets = append(f.offsets, offset)
	fail := f.fail
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, int64(len(f.payload)), err
	}
	if fail != nil {
		if err := fail(offset); err != nil {
			return nil, int64(len(f.payload)), err
		}
	}
	if offset >= int64(len(f.payload)) {
		return nil, int64(len(f.payload)), nil
	}
	end := offset + length
	if end > int64(len(f.payload)) {
		end = int64(len(f.payload))
	}
	return append([]byte(nil), f.payload[offset:end]...), int64(len(f.payload)), nil
}

func (f *audioTestFetch) offsetSnapshot() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.offsets...)
}

func waitRemoteAudioIdle(t *testing.T, src *remoteAudioSource) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		src.mu.Lock()
		busy := false
		for _, b := range src.blocks {
			if b.loading {
				busy = true
				break
			}
		}
		src.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("remote audio block fetch did not settle")
}

func TestRemoteAudioSourceBlocksSeekPrefetchAndBuffered(t *testing.T) {
	payload := []byte("0123456789abcdefghij") // 20 bytes, 4 blocks of 5
	fetch := &audioTestFetch{payload: payload}
	src := newRemoteAudioSourceWithFetch(context.Background(), int64(len(payload)), 5, 2, fetch.fetch)

	got := make([]byte, 2)
	n, err := src.Read(got)
	if err != nil || n != 2 || string(got) != "01" {
		t.Fatalf("first read = %d %q err=%v", n, got, err)
	}
	if frac := src.BufferedFraction(); frac <= 0 || frac > 1 {
		t.Fatalf("buffered fraction after first block = %v", frac)
	}
	rest, err := io.ReadAll(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(append(got, rest...)) != string(payload) {
		t.Fatalf("full stream = %q, want %q", append(got, rest...), payload)
	}
	if frac := src.BufferedFraction(); frac != 1 {
		t.Fatalf("buffered fraction after full read = %v, want 1", frac)
	}
	waitRemoteAudioIdle(t, src)
	src.mu.Lock()
	cached := len(src.order)
	src.mu.Unlock()
	if cached > 2 {
		t.Fatalf("LRU cache kept %d blocks, want <= 2", cached)
	}
	offsets := fetch.offsetSnapshot()
	if len(offsets) < 4 {
		t.Fatalf("expected block fetches at offsets 0,5,10,15, got %v", offsets)
	}

	// SeekStart + SeekEnd map onto the block cache.
	if pos, err := src.Seek(7, io.SeekStart); err != nil || pos != 7 {
		t.Fatalf("SeekStart(7) = %d err=%v", pos, err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(src, buf); err != nil || string(buf) != string(payload[7:11]) {
		t.Fatalf("read at 7 = %q err=%v, want %q", buf, err, payload[7:11])
	}
	if pos, err := src.Seek(-3, io.SeekEnd); err != nil || pos != int64(len(payload)-3) {
		t.Fatalf("SeekEnd(-3) = %d err=%v", pos, err)
	}
	tail, err := io.ReadAll(src)
	if err != nil || string(tail) != string(payload[len(payload)-3:]) {
		t.Fatalf("tail read = %q err=%v, want %q", tail, err, payload[len(payload)-3:])
	}
	if n, err := src.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("read at EOF = %d err=%v, want 0/EOF", n, err)
	}
	if err := src.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := src.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	if _, err := src.Read(buf); err == nil {
		t.Fatal("read after close should fail")
	}
}

func TestRemoteAudioSourceErrorsRetryAndCancel(t *testing.T) {
	payload := []byte("0123456789ab") // 12 bytes, blockSize 8
	fetch := &audioTestFetch{payload: payload}
	blockErr := errors.New("range request failed")
	fetch.fail = func(offset int64) error {
		if offset >= 8 {
			return blockErr
		}
		return nil
	}
	src := newRemoteAudioSourceWithFetch(context.Background(), int64(len(payload)), 8, 2, fetch.fetch)
	buf := make([]byte, 1)
	if n, err := src.Read(buf); n != 1 || err != nil || buf[0] != '0' {
		t.Fatalf("first block read = %d %q err=%v", n, buf, err)
	}
	if _, err := src.Seek(8, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Read(buf); !errors.Is(err, blockErr) {
		t.Fatalf("second block error = %v, want %v", err, blockErr)
	}
	// A failed block is dropped, so a later read retries and succeeds.
	fetch.mu.Lock()
	fetch.fail = nil
	fetch.mu.Unlock()
	if _, err := src.Seek(8, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if n, err := src.Read(buf); n != 1 || err != nil || buf[0] != '8' {
		t.Fatalf("retried block read = %d %q err=%v", n, buf, err)
	}

	// Close cancels an in-flight block fetch and unblocks the reader.
	started := make(chan struct{})
	blocking := func(ctx context.Context, offset, length int64) ([]byte, int64, error) {
		select {
		case <-started:
		default:
			close(started)
		}
		<-ctx.Done()
		return nil, 0, ctx.Err()
	}
	slow := newRemoteAudioSourceWithFetch(context.Background(), 16, 4, 2, blocking)
	done := make(chan error, 1)
	go func() {
		_, err := slow.Read(make([]byte, 1))
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("block fetch did not start")
	}
	if err := slow.Close(); err != nil {
		t.Fatalf("close slow source: %v", err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("blocked read should return an error after close")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked read did not unblock after close")
	}
}

func TestRemoteAudioSourceSequentialPrefetch(t *testing.T) {
	payload := bytes.Repeat([]byte("abcd"), 32) // 128 bytes, blockSize 16
	fetch := &audioTestFetch{payload: payload}
	src := newRemoteAudioSourceWithFetch(context.Background(), int64(len(payload)), 16, 4, fetch.fetch)
	defer src.Close()
	buf := make([]byte, 10)
	if _, err := io.ReadFull(src, buf); err != nil {
		t.Fatal(err)
	}
	// Reading past the halfway point of block 0 prefetches block 1.
	waitRemoteAudioIdle(t, src)
	offsets := fetch.offsetSnapshot()
	foundPrefetch := false
	for _, off := range offsets {
		if off == 16 {
			foundPrefetch = true
		}
	}
	if !foundPrefetch {
		t.Fatalf("expected sequential prefetch of block 1, offsets=%v", offsets)
	}
	rest := make([]byte, 16)
	if _, err := io.ReadFull(src, rest); err != nil {
		t.Fatal(err)
	}
	if string(rest) != string(payload[10:26]) {
		t.Fatalf("continued read = %q, want %q", rest, payload[10:26])
	}
}
