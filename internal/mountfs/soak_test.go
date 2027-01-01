//go:build mountsoak

package mountfs

// Long-running Mount VFS soak test. Example:
//
//	SONAR_MOUNT_SOAK_DURATION=24h go test -tags mountsoak -run TestMountSoak -timeout 0 -v ./internal/mountfs

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMountSoak(t *testing.T) {
	raw := strings.TrimSpace(os.Getenv("SONAR_MOUNT_SOAK_DURATION"))
	if raw == "" {
		raw = "30s"
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration <= 0 {
		t.Fatalf("invalid SONAR_MOUNT_SOAK_DURATION=%q", raw)
	}
	workers := 4
	if v := strings.TrimSpace(os.Getenv("SONAR_MOUNT_SOAK_WORKERS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 32 {
			t.Fatalf("invalid SONAR_MOUNT_SOAK_WORKERS=%q", v)
		}
		workers = n
	}
	prov := newWritableConnectProvider(map[string]string{
		"/read.txt": strings.Repeat("0123456789abcdef", 8192), // 128 KiB
		"/edit.txt": "base",
	})
	fsys, err := New(Options{Provider: prov, Config: DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	ctx := context.Background()
	if _, err := fsys.Stat(ctx, "/read.txt"); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	var startMem runtime.MemStats
	runtime.ReadMemStats(&startMem)

	stop := make(chan struct{})
	errCh := make(chan error, workers*4)
	var ops atomic.Uint64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			workPath := fmt.Sprintf("/work-%d.txt", worker)
			payload := []byte(strings.Repeat("x", 4096+worker))
			edits := 0
			for {
				select {
				case <-stop:
					return
				default:
				}
				// Read path: stat/list/open/read.
				if err := func() error {
					if _, err := fsys.Stat(ctx, "/read.txt"); err != nil {
						return err
					}
					if entries, err := fsys.ListDir(ctx, "/"); err != nil || len(entries) == 0 {
						return fmt.Errorf("list: %v entries=%d", err, len(entries))
					}
					f, err := fsys.Open(ctx, "/read.txt")
					if err != nil {
						return err
					}
					if _, err := f.Read(ctx, int64(worker*4096), 4096); err != nil {
						_ = f.Close()
						return err
					}
					return f.Close()
				}(); err != nil {
					errCh <- fmt.Errorf("worker %d read: %w", worker, err)
					return
				}
				// Write path: exclusive create then overwrite/truncate/flush/close.
				if err := func() error {
					data := append(payload, byte('0'+edits%10))
					opts := OpenWriteOptions{Truncate: true}
					if edits == 0 {
						opts.Create = true
						opts.Exclusive = true
					}
					wh, err := fsys.OpenWrite(ctx, workPath, opts)
					if err != nil {
						return err
					}
					if _, err := wh.WriteAt(ctx, data, 0); err != nil {
						_ = wh.Discard()
						return err
					}
					if err := wh.Close(ctx); err != nil {
						return err
					}
					if got, err := readSoakPath(fsys, workPath); err != nil || got != string(data) {
						return fmt.Errorf("read back after create edits=%d want=%d got=%d err=%v", edits, len(data), len(got), err)
					}
					wh2, err := fsys.OpenWrite(ctx, workPath, OpenWriteOptions{Truncate: true})
					if err != nil {
						return err
					}
					data2 := append([]byte("edit-"), data...)
					if _, err := wh2.WriteAt(ctx, data2, 0); err != nil {
						_ = wh2.Discard()
						return err
					}
					if err := wh2.Close(ctx); err != nil {
						return err
					}
					if got, err := readSoakPath(fsys, workPath); err != nil || got != string(data2) {
						return fmt.Errorf("read back after edit edits=%d want=%d got=%d err=%v", edits, len(data2), len(got), err)
					}
					edits++
					return nil
				}(); err != nil {
					errCh <- fmt.Errorf("worker %d write: %w", worker, err)
					return
				}
				ops.Add(2)
			}
		}(w)
	}
	deadline := time.Now().Add(duration)
	nextLog := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		select {
		case err := <-errCh:
			close(stop)
			wg.Wait()
			t.Fatalf("soak error: %v", err)
		default:
		}
		if time.Now().After(nextLog) {
			stats := fsys.Stats()
			t.Logf("mount_soak: elapsed=%s ops=%d cache_bytes=%d", time.Since(deadline.Add(-duration)), ops.Load(), stats.MetaBytes+stats.ChunkBytes)
			nextLog = nextLog.Add(time.Minute)
		}
		time.Sleep(100 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
	select {
	case err := <-errCh:
		t.Fatalf("soak error: %v", err)
	default:
	}
	stats := fsys.StagingStats()
	if stats.ActiveHandles != 0 || stats.Bytes != 0 || stats.Recovered != 0 {
		t.Fatalf("staging not clean after soak: %+v", stats)
	}
	cache := fsys.Stats()
	if bytes := cache.MetaBytes + cache.ChunkBytes; bytes > 64<<20 {
		t.Fatalf("cache grew past 64MiB: %d", bytes)
	}
	runtime.GC()
	var endMem runtime.MemStats
	runtime.ReadMemStats(&endMem)
	if endMem.HeapAlloc > startMem.HeapAlloc+64<<20 {
		t.Fatalf("possible memory growth: start=%d end=%d", startMem.HeapAlloc, endMem.HeapAlloc)
	}
	t.Logf("mount_soak: duration=%s workers=%d ops=%d heap_start=%d heap_end=%d cache_bytes=%d",
		duration, workers, ops.Load(), startMem.HeapAlloc, endMem.HeapAlloc, cache.MetaBytes+cache.ChunkBytes)
}

func readSoakPath(fsys *FS, p string) (string, error) {
	f, err := fsys.Open(context.Background(), p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var out []byte
	var off int64
	for {
		data, err := f.Read(context.Background(), off, 256<<10)
		if len(data) > 0 {
			out = append(out, data...)
			off += int64(len(data))
		}
		if err != nil {
			if len(data) == 0 {
				return string(out), nil
			}
			return "", err
		}
		if len(data) == 0 {
			return string(out), nil
		}
	}
}
