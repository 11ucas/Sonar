//go:build lives3

package mountcli

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/provider/s3"
)

func liveS3Vendor(t *testing.T) (envPrefix, providerID string) {
	t.Helper()
	vendors := []struct {
		name     string
		provider string
	}{
		{"AWS", s3.ProviderAWS},
		{"R2", s3.ProviderR2},
		{"ALIYUN_OSS", s3.ProviderAliyunOSS},
		{"TENCENT_COS", s3.ProviderTencentCOS},
		{"QINIU_KODO", s3.ProviderQiniuKodo},
		{"VOLCENGINE_TOS", s3.ProviderVolcengineTOS},
	}
	for _, v := range vendors {
		env := "SONAR_S3_TEST_" + v.name + "_"
		if os.Getenv(env+"BUCKET") != "" {
			return env, v.provider
		}
	}
	t.Skip("set SONAR_S3_TEST_<VENDOR>_BUCKET (via sonar-s3-op.sh) to run the live S3 mount test")
	return "", ""
}

// TestLiveOSMountS3 mounts a real S3 test bucket through the current OS
// adapter (FSKit / FUSE3 / WinFsp), verifies read/create/overwrite/delete
// through OS syscalls, and checks the provider contents match.
func TestLiveOSMountS3(t *testing.T) {
	env, providerID := liveS3Vendor(t)
	bucket := os.Getenv(env + "BUCKET")
	preset, _ := s3.PresetByID(providerID)
	region := os.Getenv(env + "REGION")
	endpoint := os.Getenv(env + "ENDPOINT")
	if providerID == s3.ProviderR2 && endpoint == "" {
		t.Fatal(env + "ENDPOINT is required")
	}
	if region == "" {
		region = preset.DefaultRegion
	}
	creds := &s3.Credentials{
		AccessKey:    os.Getenv(env + "ACCESS_KEY"),
		SecretKey:    os.Getenv(env + "SECRET_KEY"),
		SessionToken: os.Getenv(env + "SESSION_TOKEN"),
	}
	pathStyle := preset.DefaultPathStyle
	if raw := os.Getenv(env + "PATH_STYLE"); raw != "" {
		pathStyle = raw == "1" || strings.EqualFold(raw, "true")
	}
	conditional := preset.DefaultConditionalWrites
	if raw := os.Getenv(env + "CONDITIONAL"); raw != "" {
		conditional = raw == "1" || strings.EqualFold(raw, "true")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cfg := s3.Config{
		ID: "s3-live-mount", Provider: providerID, Bucket: bucket,
		Prefix: "sonar-mount-live/" + rand.Text() + "/", Region: region,
		Endpoint: endpoint, Profile: os.Getenv(env + "PROFILE"),
		PathStyle: pathStyle, ConditionalWrites: conditional,
		Manual: preset.ManualOnly || creds.AccessKey != "" || creds.SecretKey != "",
	}
	p, err := s3.New(ctx, cfg, creds)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	helloPath, _ := s3.Child("/", "hello.txt", false)
	writtenPath, _ := s3.Child("/", "written.txt", false)
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for _, target := range []string{writtenPath, helloPath} {
			if err := p.DeletePermanent(cleanupCtx, target); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Logf("cleanup %s: %v", target, err)
			}
		}
	})
	hello := []byte("hello from live s3")
	if err := p.Upload(ctx, helloPath, bytes.NewReader(hello), int64(len(hello)), "", nil); err != nil {
		t.Fatal(err)
	}
	fsys, err := mountfs.New(mountfs.Options{Provider: p, Config: mountfs.DefaultConfig(), StagingDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	mountpoint := filepath.Join(t.TempDir(), "mount")
	if err := os.Mkdir(mountpoint, 0o755); err != nil {
		t.Fatal(err)
	}
	mountCancel, mountErr := startLiveOSMount(t, fsys, mountpoint, "LiveS3Test")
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
	waitLiveFileContent(t, filepath.Join(mountpoint, "hello.txt"), hello)

	written := []byte("written through mounted s3")
	if err := os.WriteFile(filepath.Join(mountpoint, "written.txt"), written, 0o644); err != nil {
		t.Fatalf("write mounted S3 file: %v", err)
	}
	waitLiveFileContent(t, filepath.Join(mountpoint, "written.txt"), written)
	waitProviderContent(t, ctx, p, writtenPath, written)

	updated := []byte("hello updated through mount")
	if err := os.WriteFile(filepath.Join(mountpoint, "hello.txt"), updated, 0o644); err != nil {
		t.Fatalf("overwrite mounted S3 file: %v", err)
	}
	waitLiveFileContent(t, filepath.Join(mountpoint, "hello.txt"), updated)
	waitProviderContent(t, ctx, p, helloPath, updated)

	if err := os.Remove(filepath.Join(mountpoint, "written.txt")); err != nil {
		t.Fatalf("remove mounted S3 file: %v", err)
	}
	waitProviderMissing(t, ctx, p, writtenPath)

	stopLiveOSMount(t, mountCancel, mountErr)
	stopped = true
	if entries, err := os.ReadDir(mountpoint); err != nil || len(entries) != 0 {
		t.Fatalf("mountpoint after unmount = %v, %v", entries, err)
	}
	finalHello, err := os.ReadFile(filepath.Join(mountpoint, "hello.txt"))
	if err == nil {
		t.Fatalf("mountpoint still exposes hello.txt after unmount: %q", finalHello)
	}
	t.Logf("live_os_s3_mount: provider=%s bucket=%s prefix=%s PASS (read/create/overwrite/delete)", providerID, bucket, cfg.Prefix)
}

func waitProviderContent(t *testing.T, ctx context.Context, p provider.FileProvider, providerPath string, want []byte) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var last string
	var lastErr error
	for time.Now().Before(deadline) {
		rc, _, err := p.OpenRead(ctx, providerPath, provider.ReadRange{})
		if err == nil {
			data, readErr := io.ReadAll(rc)
			_ = rc.Close()
			if readErr == nil {
				if bytes.Equal(data, want) {
					return
				}
				last = string(data)
				lastErr = nil
			} else {
				lastErr = readErr
			}
		} else {
			lastErr = err
		}
		time.Sleep(100 * time.Millisecond)
	}
	if lastErr != nil {
		t.Fatalf("provider %s did not reach expected content: %v", providerPath, lastErr)
	}
	t.Fatalf("provider %s content = %q, want %q", providerPath, last, want)
}

func waitProviderMissing(t *testing.T, ctx context.Context, p provider.FileProvider, providerPath string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		_, err := p.Stat(ctx, providerPath)
		if err != nil && errors.Is(err, os.ErrNotExist) {
			return
		}
		lastErr = err
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("provider %s still exists: %v", providerPath, lastErr)
}
