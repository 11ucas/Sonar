package transfer

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/local"
	"github.com/11ucas/sonar/internal/store"
)

func TestBandwidthLimiterWaitAndCancel(t *testing.T) {
	lim := newBandwidthLimiter(100_000) // 100 KB/s
	start := time.Now()
	if err := lim.WaitN(context.Background(), 20_000); err != nil {
		t.Fatalf("WaitN returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 150*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("expected ~200ms throttle wait, got %v", elapsed)
	}

	unlimited := newBandwidthLimiter(0)
	start = time.Now()
	if err := unlimited.WaitN(context.Background(), 10<<20); err != nil {
		t.Fatalf("unlimited WaitN returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 50*time.Millisecond {
		t.Fatalf("unlimited limiter should not delay, got %v", elapsed)
	}

	slow := newBandwidthLimiter(1024)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start = time.Now()
	err := slow.WaitN(ctx, 1<<20)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline from throttled wait, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("cancellable throttle wait took too long: %v", elapsed)
	}
}

func TestManagerBandwidthLimitThrottlesAndCancel(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-bw", true, false)
	reg.Register(rem)

	const globalRate = 128 * 1024 // 128 KB/s
	mgr := NewManager(reg, st, Options{
		CacheDir:                  t.TempDir(),
		BandwidthLimitBytesPerSec: globalRate,
		RetryBaseDelay:            5 * time.Millisecond,
	})
	defer mgr.Close()

	if got := mgr.BandwidthLimitBytesPerSec(); got != globalRate {
		t.Fatalf("BandwidthLimitBytesPerSec() = %d, want %d", got, globalRate)
	}
	if !mgr.globalLimiter.Active() {
		t.Fatal("expected global limiter to be active")
	}

	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "throttled.bin")
	payload := bytes.Repeat([]byte("B"), 64*1024)
	if err := os.WriteFile(srcPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	tv, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcPath},
		DestDir:      "/throttled",
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTaskTerminal(t, mgr, tv.ID)
	elapsed := time.Since(start)
	if done.Status != StatusCompleted {
		t.Fatalf("throttled upload status=%s err=%s", done.Status, done.ErrorMsg)
	}
	if elapsed < 300*time.Millisecond {
		t.Fatalf("expected throttled upload to take >=300ms, took %v", elapsed)
	}
	got, err := os.ReadFile(rem.hostPath("/throttled/throttled.bin"))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("throttled upload payload mismatch: got %d bytes err=%v", len(got), err)
	}

	// Per-task override throttles even when the global limit is unlimited.
	mgr.SetBandwidthLimitBytesPerSec(0)
	if mgr.BandwidthLimitBytesPerSec() != 0 {
		t.Fatal("expected global limit to be cleared")
	}
	overridePath := filepath.Join(srcDir, "override.bin")
	overridePayload := bytes.Repeat([]byte("C"), 8*1024)
	if err := os.WriteFile(overridePath, overridePayload, 0o644); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	tvOverride, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID:              provider.LocalHostID,
		DestHostID:                rem.HostID(),
		SourcePaths:               []string{overridePath},
		DestDir:                   "/override",
		BandwidthLimitBytesPerSec: 32 * 1024, // 32 KB/s -> ~250ms for 8 KB
	})
	if err != nil {
		t.Fatal(err)
	}
	ovDone := waitTaskTerminal(t, mgr, tvOverride.ID)
	if ovDone.Status != StatusCompleted {
		t.Fatalf("override upload status=%s err=%s", ovDone.Status, ovDone.ErrorMsg)
	}
	if elapsed := time.Since(start); elapsed < 180*time.Millisecond {
		t.Fatalf("expected per-task throttled upload to take >=180ms, took %v", elapsed)
	}

	// Cancel must interrupt a throttled transfer promptly.
	bigPath := filepath.Join(srcDir, "big.bin")
	if err := os.WriteFile(bigPath, bytes.Repeat([]byte("D"), 512*1024), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr.SetBandwidthLimitBytesPerSec(32 * 1024) // 16s unthrottled-free for 512KB
	bigView, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{bigPath},
		DestDir:      "/big",
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if v, ok := mgr.Get(bigView.ID); ok && v.Status == StatusRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	start = time.Now()
	if err := mgr.Cancel(bigView.ID); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if v, ok := mgr.Get(bigView.ID); ok && v.Status.IsTerminal() {
			if v.Status != StatusCanceled {
				t.Fatalf("canceled task status=%s", v.Status)
			}
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if v, _ := mgr.Get(bigView.ID); v.Status != StatusCanceled {
		t.Fatalf("expected canceled throttled task, got %s (elapsed %v)", v.Status, time.Since(start))
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancel took too long during throttle: %v", elapsed)
	}
}

func TestChecksumVerificationRetryFailureAndRestartHistory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	cacheDir := t.TempDir()
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-hash", true, false)
	reg.Register(rem)

	opts := Options{
		CacheDir:       cacheDir,
		VerifyChecksum: true,
		RetryBaseDelay: 5 * time.Millisecond,
	}
	mgr := NewManager(reg, st, opts)

	if !mgr.VerifyChecksum() {
		t.Fatal("expected VerifyChecksum true")
	}

	// Verified download path succeeds and records ChecksumVerified.
	remoteFile := rem.hostPath("/download/hash.txt")
	if err := os.MkdirAll(filepath.Dir(remoteFile), 0o755); err != nil {
		t.Fatal(err)
	}
	downloadPayload := []byte("verified download payload")
	if err := os.WriteFile(remoteFile, downloadPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	dlDir := t.TempDir()
	dlView, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: rem.HostID(),
		DestHostID:   provider.LocalHostID,
		SourcePaths:  []string{"/download/hash.txt"},
		DestDir:      dlDir,
	})
	if err != nil {
		t.Fatal(err)
	}
	dlDone := waitTaskTerminal(t, mgr, dlView.ID)
	if dlDone.Status != StatusCompleted || !dlDone.ChecksumVerified {
		t.Fatalf("download status=%s verified=%v err=%s", dlDone.Status, dlDone.ChecksumVerified, dlDone.ErrorMsg)
	}
	gotDL, err := os.ReadFile(filepath.Join(dlDir, "hash.txt"))
	if err != nil || !bytes.Equal(gotDL, downloadPayload) {
		t.Fatalf("download payload mismatch: %q err=%v", gotDL, err)
	}

	// Upload with corrupted destination bytes fails after retries with checksum mismatch.
	srcDir := t.TempDir()
	srcPath := filepath.Join(srcDir, "payload.bin")
	payload := bytes.Repeat([]byte("checksum-test-"), 300)
	if err := os.WriteFile(srcPath, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	rem.corruptWrites.Store(true)
	rem.writeChunks.Store(0)
	upView, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcPath},
		DestDir:      "/verified",
	})
	if err != nil {
		t.Fatal(err)
	}
	failed := waitTaskTerminal(t, mgr, upView.ID)
	if failed.Status != StatusFailed {
		t.Fatalf("expected failed status on checksum mismatch, got %s", failed.Status)
	}
	if !strings.Contains(failed.ErrorMsg, "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %q", failed.ErrorMsg)
	}
	if attempts := rem.writeChunks.Load(); attempts < MaxRetries+1 {
		t.Fatalf("expected retries after checksum mismatch, attempts=%d", attempts)
	}
	if failed.ChecksumVerified {
		t.Fatal("failed checksum task must not report ChecksumVerified")
	}

	// History row exposes direction, endpoints, size, duration, result, timestamps.
	hist := mgr.History("", 10)
	var failedEntry *HistoryEntry
	for i := range hist {
		if hist[i].ID == upView.ID {
			failedEntry = &hist[i]
			break
		}
	}
	if failedEntry == nil {
		t.Fatalf("failed task missing from history: %+v", hist)
	}
	if failedEntry.Direction != DirectionUpload || failedEntry.Status != StatusFailed {
		t.Fatalf("unexpected history entry: %+v", *failedEntry)
	}
	if failedEntry.TotalBytes != int64(len(payload)) || failedEntry.TransferredBytes != int64(len(payload)) {
		t.Fatalf("history size mismatch: %+v", *failedEntry)
	}
	if failedEntry.SourceHostName == "" || failedEntry.DestHostName == "" || failedEntry.DestDir != "/verified" {
		t.Fatalf("history endpoints missing: %+v", *failedEntry)
	}
	if failedEntry.CreatedAt.IsZero() || failedEntry.CompletedAt.IsZero() || failedEntry.Duration <= 0 {
		t.Fatalf("history timing missing: %+v", *failedEntry)
	}
	if !strings.Contains(failedEntry.ErrorMsg, "checksum mismatch") {
		t.Fatalf("history error mismatch: %q", failedEntry.ErrorMsg)
	}

	// Retry after destination corruption is fixed succeeds and verifies.
	rem.corruptWrites.Store(false)
	if err := mgr.Retry(upView.ID); err != nil {
		t.Fatal(err)
	}
	retried := waitTaskTerminal(t, mgr, upView.ID)
	if retried.Status != StatusCompleted || !retried.ChecksumVerified {
		t.Fatalf("retry after fix status=%s verified=%v err=%s", retried.Status, retried.ChecksumVerified, retried.ErrorMsg)
	}
	gotUp, err := os.ReadFile(rem.hostPath("/verified/payload.bin"))
	if err != nil || !bytes.Equal(gotUp, payload) {
		t.Fatalf("retried payload mismatch: got %d bytes err=%v", len(gotUp), err)
	}

	// Produce another failed history entry so restart restore covers both results.
	rem.corruptWrites.Store(true)
	up2View, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcPath},
		DestDir:      "/verified-fail",
	})
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTaskTerminal(t, mgr, up2View.ID); v.Status != StatusFailed {
		t.Fatalf("second corrupt upload status=%s", v.Status)
	}
	mgr.Close()
	st.Close()

	// Simulate restart: reopen store and restore persisted history.
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	mgr2 := NewManager(reg, st2, opts)
	restored := mgr2.History("", 10)
	if len(restored) < 3 {
		t.Fatalf("expected restored history entries, got %d: %+v", len(restored), restored)
	}
	foundCompleted, foundFailed := false, false
	for _, h := range restored {
		if h.ID == upView.ID && h.Status == StatusCompleted && h.ChecksumVerified && h.TotalBytes == int64(len(payload)) {
			foundCompleted = true
		}
		if h.ID == up2View.ID && h.Status == StatusFailed && strings.Contains(h.ErrorMsg, "checksum mismatch") {
			foundFailed = true
		}
	}
	if !foundCompleted || !foundFailed {
		t.Fatalf("restored history missing entries: completed=%v failed=%v entries=%+v", foundCompleted, foundFailed, restored)
	}

	// Clearing terminal history removes records durably.
	if err := mgr2.ClearHistory(""); err != nil {
		t.Fatal(err)
	}
	if got := mgr2.History("", 10); len(got) != 0 {
		t.Fatalf("expected history cleared, got %+v", got)
	}
	mgr2.Close()
	st2.Close()

	st3, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st3.Close()
	mgr3 := NewManager(reg, st3, opts)
	defer mgr3.Close()
	if got := mgr3.History("", 10); len(got) != 0 {
		t.Fatalf("cleared history returned after restart: %+v", got)
	}
}

func TestChecksumVerificationDisabledByDefault(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	reg := provider.NewRegistry()
	reg.Register(local.New(nil))
	rem := newFakeRemote(t, "remote-default", true, false)
	reg.Register(rem)

	mgr := NewManager(reg, st, Options{CacheDir: t.TempDir(), RetryBaseDelay: 5 * time.Millisecond})
	defer mgr.Close()
	if mgr.VerifyChecksum() {
		t.Fatal("checksum verification must default to off")
	}
	srcPath := filepath.Join(t.TempDir(), "legacy.bin")
	if err := os.WriteFile(srcPath, []byte("legacy payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	rem.corruptWrites.Store(true)
	tv, err := mgr.Enqueue(EnqueueRequest{
		SourceHostID: provider.LocalHostID,
		DestHostID:   rem.HostID(),
		SourcePaths:  []string{srcPath},
		DestDir:      "/legacy",
	})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTaskTerminal(t, mgr, tv.ID)
	if done.Status != StatusCompleted {
		t.Fatalf("legacy transfer should complete without checksum, status=%s err=%s", done.Status, done.ErrorMsg)
	}
	if done.ChecksumVerified {
		t.Fatal("default transfer must not report checksum verified")
	}
	if attempts := rem.writeChunks.Load(); attempts != 1 {
		t.Fatalf("expected single attempt with verification off, got %d", attempts)
	}
}
