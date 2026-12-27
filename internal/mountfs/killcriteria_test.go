package mountfs

import (
	"context"
	"io"
	"sort"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
)

func percentileDuration(samples []time.Duration, pct int) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), samples...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := (len(cp)*pct+99)/100 - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

func medianDuration(samples []time.Duration) time.Duration {
	if len(samples) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), samples...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	return cp[len(cp)/2]
}

// throttledProvider models a fast LAN Connect provider so the throughput
// comparison measures VFS overhead rather than raw memory-copy speed.
type throttledProvider struct {
	*fakeProvider
	bytesPerSec float64
}

func (p *throttledProvider) OpenRead(ctx context.Context, path string, r provider.ReadRange) (io.ReadCloser, int64, error) {
	rc, size, err := p.fakeProvider.OpenRead(ctx, path, r)
	if err != nil {
		return nil, 0, err
	}
	return &throttledReader{rc: rc, bytesPerSec: p.bytesPerSec}, size, nil
}

type throttledReader struct {
	rc          io.ReadCloser
	bytesPerSec float64
}

func (r *throttledReader) Read(p []byte) (int, error) {
	n, err := r.rc.Read(p)
	if n > 0 && r.bytesPerSec > 0 {
		time.Sleep(time.Duration(float64(n) / r.bytesPerSec * float64(time.Second)))
	}
	return n, err
}

func (r *throttledReader) Close() error { return r.rc.Close() }

func measureDirectRead(prov provider.FileProvider, path string, size int64, buf []byte) (time.Duration, error) {
	start := time.Now()
	rc, _, err := prov.OpenRead(context.Background(), path, provider.ReadRange{Offset: 0, Length: size})
	if err != nil {
		return 0, err
	}
	var total int64
	for total < size {
		n, readErr := rc.Read(buf)
		total += int64(n)
		if readErr != nil {
			_ = rc.Close()
			if readErr == io.EOF && total >= size {
				break
			}
			return 0, readErr
		}
		if n == 0 {
			_ = rc.Close()
			return 0, io.ErrUnexpectedEOF
		}
	}
	if err := rc.Close(); err != nil {
		return 0, err
	}
	return time.Since(start), nil
}

func measureMountRead(fsys *FS, path string, size int64, buf []byte) (time.Duration, error) {
	start := time.Now()
	f, err := fsys.Open(context.Background(), path)
	if err != nil {
		return 0, err
	}
	var off int64
	for off < size {
		n, err := f.ReadAt(context.Background(), buf, off)
		if n > 0 {
			off += int64(n)
		}
		if err != nil {
			_ = f.Close()
			return 0, err
		}
		if n == 0 {
			_ = f.Close()
			return 0, io.ErrUnexpectedEOF
		}
	}
	closeErr := f.Close()
	if closeErr != nil {
		return 0, closeErr
	}
	return time.Since(start), nil
}

// TestMountKillCriteriaBaseline measures the OS-independent Mount VFS metrics
// from the Mount Kill Criteria against an in-memory provider. Timing gates are
// intentionally generous (the criteria thresholds) so they catch algorithmic
// regressions rather than runner noise; measured values are logged for the
// baseline record.
func TestMountKillCriteriaBaseline(t *testing.T) {
	ctx := context.Background()
	const payloadSize = 16 << 20
	payload := make([]byte, payloadSize)
	for i := range payload {
		payload[i] = byte(i)
	}
	buf := make([]byte, 256<<10)

	// Sequential read throughput vs direct provider.OpenRead.
	const runs = 3
	directSamples := make([]time.Duration, 0, runs)
	mountSamples := make([]time.Duration, 0, runs)
	baseProv := newFakeProvider("daemon", map[string]string{"/big.bin": string(payload)})
	prov := &throttledProvider{fakeProvider: baseProv, bytesPerSec: 100 << 20}
	for i := 0; i < runs; i++ {
		d, err := measureDirectRead(prov, "/big.bin", payloadSize, buf)
		if err != nil {
			t.Fatalf("direct read: %v", err)
		}
		directSamples = append(directSamples, d)
		cfg := DefaultConfig()
		// Measure conservative single-stream copying without prefetch overlap;
		// default ReadAheadChunks=2 only improves sequential throughput further.
		cfg.ReadAheadChunks = 0
		fsys, err := New(Options{Provider: prov, Config: cfg})
		if err != nil {
			t.Fatal(err)
		}
		m, err := measureMountRead(fsys, "/big.bin", payloadSize, buf)
		_ = fsys.Close()
		if err != nil {
			t.Fatalf("mount read: %v", err)
		}
		mountSamples = append(mountSamples, m)
	}
	direct := medianDuration(directSamples)
	mount := medianDuration(mountSamples)
	ratio := float64(direct) / float64(mount)
	directMiBps := float64(payloadSize) / direct.Seconds() / (1 << 20)
	mountMiBps := float64(payloadSize) / mount.Seconds() / (1 << 20)
	if ratio < 0.80 {
		t.Errorf("sequential read throughput ratio %.2f < 0.80 (direct=%s mount=%s)", ratio, direct, mount)
	}

	// Stat cache hit p95, cold Stat p95 and 1000-entry cold directory p95.
	statFiles := make(map[string]string, 64)
	for i := 0; i < 64; i++ {
		statFiles["/stat-"+itoaBench(i)+".txt"] = "x"
	}
	statFS, err := New(Options{Provider: newFakeProvider("daemon", statFiles), Config: DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := statFS.Stat(ctx, "/stat-0.txt"); err != nil {
		t.Fatal(err)
	}
	cachedSamples := make([]time.Duration, 0, 200)
	for i := 0; i < 200; i++ {
		start := time.Now()
		if _, err := statFS.Stat(ctx, "/stat-0.txt"); err != nil {
			t.Fatal(err)
		}
		cachedSamples = append(cachedSamples, time.Since(start))
	}
	cachedP95 := percentileDuration(cachedSamples, 95)
	if cachedP95 >= 2*time.Millisecond {
		t.Errorf("cached Stat p95 %s >= 2ms", cachedP95)
	}
	coldSamples := make([]time.Duration, 0, 100)
	for i := 0; i < 100; i++ {
		p := "/stat-" + itoaBench(i%64) + ".txt"
		if err := statFS.Invalidate(p); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := statFS.Stat(ctx, p); err != nil {
			t.Fatal(err)
		}
		coldSamples = append(coldSamples, time.Since(start))
	}
	coldP95 := percentileDuration(coldSamples, 95)
	if coldP95 >= time.Second {
		t.Errorf("cold Stat p95 %s >= 1s", coldP95)
	}
	_ = statFS.Close()

	dirFiles := make(map[string]string, 1000)
	for i := 0; i < 1000; i++ {
		dirFiles["/dir/file-"+itoaBench(i)+".txt"] = "x"
	}
	dirFS, err := New(Options{Provider: newFakeProvider("daemon", dirFiles), Config: DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	listSamples := make([]time.Duration, 0, 10)
	for i := 0; i < 10; i++ {
		if err := dirFS.Invalidate("/dir"); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		entries, err := dirFS.ListDir(ctx, "/dir")
		if err != nil || len(entries) != 1000 {
			t.Fatalf("cold ListDir entries=%d err=%v", len(entries), err)
		}
		listSamples = append(listSamples, time.Since(start))
	}
	listP95 := percentileDuration(listSamples, 95)
	if listP95 >= 2*time.Second {
		t.Errorf("cold ListDir(1000) p95 %s >= 2s", listP95)
	}

	// Core "mount to readable" and cache budget (OS-level mount latency is
	// measured separately in the platform live E2E runs).
	mountStart := time.Now()
	coreFS, err := New(Options{Provider: newFakeProvider("daemon", map[string]string{"/ready.txt": "ready"}), Config: DefaultConfig()})
	if err != nil {
		t.Fatal(err)
	}
	readyFile, err := coreFS.Open(ctx, "/ready.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := readyFile.Read(ctx, 0, 5); err != nil {
		t.Fatal(err)
	}
	_ = readyFile.Close()
	mountToReadable := time.Since(mountStart)
	stats := coreFS.Stats()
	_ = coreFS.Close()
	if mountToReadable >= 5*time.Second {
		t.Errorf("core mount to readable %s >= 5s", mountToReadable)
	}
	cacheBytes := stats.MetaBytes + stats.ChunkBytes
	if cacheBytes > 128<<20 {
		t.Errorf("cache bytes %d > 128MiB", cacheBytes)
	}

	t.Logf("mount_killcriteria: direct_read=%.1fMiB/s mount_read=%.1fMiB/s ratio=%.2f", directMiBps, mountMiBps, ratio)
	t.Logf("mount_killcriteria: cached_stat_p95=%s cold_stat_p95=%s cold_list1000_p95=%s", cachedP95, coldP95, listP95)
	t.Logf("mount_killcriteria: core_mount_to_readable=%s cache_bytes=%d", mountToReadable, cacheBytes)
}
