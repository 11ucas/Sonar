//go:build lives3 || liveconnect

package mountcli

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
)

const liveVerifyToken = "abcdef0123456789abcdef0123456789"

func startLiveOSMount(t *testing.T, fsys *mountfs.FS, mountpoint, device string) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	mounted := make(chan struct{})
	errCh := make(chan error, 1)
	go func() {
		errCh <- platformForOS().Mount(ctx, MountRequest{
			FS: fsys, Mountpoint: mountpoint, Device: device, Token: liveVerifyToken,
			OnMounted: func() { close(mounted) },
		})
	}()
	select {
	case <-mounted:
		return cancel, errCh
	case err := <-errCh:
		cancel()
		t.Fatalf("mount failed: %v", err)
	case <-time.After(30 * time.Second):
		cancel()
		t.Fatal("timed out waiting for mount")
	}
	return cancel, errCh
}

func stopLiveOSMount(t *testing.T, cancel context.CancelFunc, errCh <-chan error) {
	t.Helper()
	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("mount returned error: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for unmount")
	}
}

func waitLiveFileContent(t *testing.T, filePath string, want []byte) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var lastErr error
	var got []byte
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(filePath)
		if err == nil && bytes.Equal(data, want) {
			return
		}
		got, lastErr = data, err
		time.Sleep(100 * time.Millisecond)
	}
	if lastErr != nil {
		t.Fatalf("wait %s: %v", filePath, lastErr)
	}
	t.Fatalf("wait %s: got %q, want %q", filePath, got, want)
}
