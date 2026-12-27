//go:build liveconnect

package mountcli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/connectivity"
	"github.com/11ucas/sonar/internal/daemon"
	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/remote"
)

func waitConnectLAN(t *testing.T, ctx context.Context, dp *remote.DaemonProvider, probePath string) provider.ConnectionPath {
	t.Helper()
	if _, err := dp.Ping(ctx); err != nil {
		t.Fatalf("ping paired Connect host: %v", err)
	}
	deadline := time.Now().Add(25 * time.Second)
	var last provider.ConnectionPath
	for time.Now().Before(deadline) {
		last = dp.ConnectionPath()
		if last.Mode == provider.ConnectionPathLAN {
			return last
		}
		_, _ = dp.Stat(ctx, probePath)
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("Connect did not switch to direct LAN path (last=%+v): %v", last, last.Reason)
	return last
}

func readLinuxProcMetrics() (rssKiB int64, cpuTicks int64, err error) {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, 0, err
	}
	scanner := bufio.NewScanner(bytes.NewReader(status))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				rssKiB, _ = strconv.ParseInt(fields[1], 10, 64)
			}
		}
	}
	stat, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, 0, err
	}
	idx := strings.LastIndex(string(stat), ")")
	if idx < 0 || idx+2 >= len(stat) {
		return 0, 0, errors.New("malformed /proc/self/stat")
	}
	fields := strings.Fields(string(stat[idx+2:]))
	if len(fields) < 13 {
		return 0, 0, errors.New("short /proc/self/stat")
	}
	utime, _ := strconv.ParseInt(fields[11], 10, 64)
	stime, _ := strconv.ParseInt(fields[12], 10, 64)
	return rssKiB, utime + stime, nil
}

// TestLiveOSMountConnectLAN mounts a real Sonar Connect device over the
// direct LAN path through the current OS adapter, reads the configured 256 MiB
// file, asserts the Mount Kill Criteria throughput, and records idle RSS/CPU.
func TestLiveOSMountConnectLAN(t *testing.T) {
	inviteURL := strings.TrimSpace(os.Getenv("SONAR_CONNECT_INVITE_URL"))
	remoteDir := strings.TrimSpace(os.Getenv("SONAR_CONNECT_REMOTE_DIR"))
	if inviteURL == "" || remoteDir == "" {
		t.Skip("set SONAR_CONNECT_INVITE_URL and SONAR_CONNECT_REMOTE_DIR to run the live Connect LAN mount test")
	}
	fileName := strings.TrimSpace(os.Getenv("SONAR_CONNECT_FILE"))
	if fileName == "" {
		fileName = "connect-256m.bin"
	}
	minMiBps := 50.0
	if raw := strings.TrimSpace(os.Getenv("SONAR_CONNECT_MIN_MIBPS")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			minMiBps = v
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	identityDir := t.TempDir()
	localID, err := daemon.LoadOrCreateIdentity(identityDir)
	if err != nil {
		t.Fatal(err)
	}
	pairCtx, pairCancel := context.WithTimeout(ctx, 30*time.Second)
	pair, err := connectivity.PairWithInvite(pairCtx, inviteURL, "sonar-mount-live-client", localID)
	pairCancel()
	if err != nil {
		t.Fatalf("pair Sonar Connect: %v", err)
	}
	clientToken := connectivity.ClientToken{
		Token: pair.ClientToken, RelayURL: pair.RelayURL, RoomID: pair.RoomID, Fingerprint: pair.Fingerprint,
	}
	if err := connectivity.SaveClientToken(identityDir, pair.HostID, clientToken); err != nil {
		t.Fatal(err)
	}
	endpoint := strings.TrimRight(pair.RelayURL, "/") + "/c/" + url.PathEscape(pair.RoomID)
	dp, err := remote.NewDaemonProviderWithToken(remote.DaemonConfig{
		HostID: pair.HostID, Name: pair.Name, Transport: connectivity.TransportRelay,
		Endpoint: endpoint, Fingerprint: pair.Fingerprint, HomeDir: pair.HomeDir, OS: pair.OS,
		Favorites: pair.Favorites, RelayURL: pair.RelayURL, RoomID: pair.RoomID,
		AdvertisedCapabilities: pair.Capabilities, IdentityDir: identityDir,
	}, localID, pair.ClientToken)
	if err != nil {
		t.Fatal(err)
	}
	defer dp.Close()
	remoteFile := path.Join(remoteDir, fileName)
	connPath := waitConnectLAN(t, ctx, dp, remoteFile)
	entry, err := dp.Stat(ctx, remoteFile)
	if err != nil {
		t.Fatalf("stat remote file %s: %v", remoteFile, err)
	}
	if entry.Size < 256<<20 {
		t.Fatalf("remote file %s size = %d, want at least 256 MiB", remoteFile, entry.Size)
	}

	fsys, err := mountfs.New(mountfs.Options{
		Provider: dp, Root: remoteDir, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	mountpoint := filepath.Join(t.TempDir(), "mount")
	if err := os.Mkdir(mountpoint, 0o755); err != nil {
		t.Fatal(err)
	}
	mountCancel, mountErr := startLiveOSMount(t, fsys, mountpoint, "LiveConnectTest")
	start := time.Now()
	stopped := false
	defer func() {
		if !stopped {
			mountCancel()
			select {
			case <-mountErr:
			case <-time.After(5 * time.Second):
			}
		}
	}()
	idleSeconds := 0
	if raw := strings.TrimSpace(os.Getenv("SONAR_CONNECT_IDLE_SECONDS")); raw != "" {
		idleSeconds, _ = strconv.Atoi(raw)
	}
	if idleSeconds > 0 && runtime.GOOS == "linux" {
		time.Sleep(2 * time.Second)
		rssStart, ticksStart, err := readLinuxProcMetrics()
		if err != nil {
			t.Fatalf("read Linux proc metrics: %v", err)
		}
		start = time.Now()
		time.Sleep(time.Duration(idleSeconds) * time.Second)
		idleDur := time.Since(start)
		rssEnd, ticksEnd, err := readLinuxProcMetrics()
		if err != nil {
			t.Fatalf("read Linux proc metrics: %v", err)
		}
		// Linux USER_HZ is 100 on all supported architectures.
		cpuPercent := float64(ticksEnd-ticksStart) / 100.0 / idleDur.Seconds() * 100
		if rssEnd > 128*1024 {
			t.Fatalf("idle RSS %d KiB > 128 MiB", rssEnd)
		}
		if cpuPercent >= 1.0 {
			t.Fatalf("idle CPU %.2f%% >= 1%%", cpuPercent)
		}
		t.Logf("live_connect_idle: os=%s idle=%s rss_kib=%d (start=%d) cpu_percent=%.2f PASS",
			runtime.GOOS, idleDur.Round(time.Second), rssEnd, rssStart, cpuPercent)
	} else if idleSeconds > 0 {
		fmt.Printf("live_connect_idle: skipped OS proc sampling on %s\n", runtime.GOOS)
	}

	mountedFile := filepath.Join(mountpoint, fileName)
	visibleDeadline := time.Now().Add(15 * time.Second)
	for {
		st, statErr := os.Stat(mountedFile)
		if statErr == nil && st.Size() == entry.Size {
			break
		}
		if time.Now().After(visibleDeadline) {
			t.Fatalf("mounted file did not become visible: stat=%+v err=%v", st, statErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
	start = time.Now()
	f, err := os.Open(mountedFile)
	if err != nil {
		t.Fatalf("open mounted file: %v", err)
	}
	n, copyErr := io.Copy(io.Discard, f)
	closeErr := f.Close()
	elapsed := time.Since(start)
	if copyErr != nil {
		t.Fatalf("read mounted file: %v", copyErr)
	}
	if closeErr != nil {
		t.Fatalf("close mounted file: %v", closeErr)
	}
	if n != entry.Size {
		t.Fatalf("read %d bytes, want %d", n, entry.Size)
	}
	mibps := float64(n) / elapsed.Seconds() / (1 << 20)
	pathAfter := dp.ConnectionPath()
	if pathAfter.Mode != provider.ConnectionPathLAN {
		t.Fatalf("connection left LAN path during read: %+v", pathAfter)
	}
	if mibps < minMiBps {
		t.Fatalf("Connect LAN mounted throughput %.2f MiB/s < %.1f MiB/s", mibps, minMiBps)
	}
	t.Logf("live_connect_lan: os=%s mode=%s address=%s size_mib=%.1f elapsed=%s throughput_mibps=%.2f (min=%.1f) PASS",
		runtime.GOOS, connPath.Mode, connPath.Address, float64(n)/(1<<20), elapsed.Round(time.Millisecond), mibps, minMiBps)

	stopLiveOSMount(t, mountCancel, mountErr)
	stopped = true
	if entries, err := os.ReadDir(mountpoint); err != nil || len(entries) != 0 {
		t.Fatalf("mountpoint after unmount = %v, %v", entries, err)
	}
}
