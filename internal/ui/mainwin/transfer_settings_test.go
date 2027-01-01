package mainwin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	"github.com/11ucas/sonar/internal/transfer"
	"github.com/egoist/mygo/ui"
)

func TestParseBandwidthLimitKBps(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"", 0, true},
		{"0", 0, true},
		{" 512 ", 512, true},
		{"0512", 512, true},
		{"-1", 0, false},
		{"abc", 0, false},
		{"1.5", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseBandwidthLimitKBps(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("parseBandwidthLimitKBps(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSettingsTransfersHardeningControlsAndRuntime(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, eng := newTestAppForTree(t, root)
	app.EnableConfigPersistence()

	// Per-task checksum override completes and records verified history even while global default is off.
	verify := true
	src := filepath.Join(root, "verify-me.txt")
	if err := os.WriteFile(src, []byte("verify payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	destDir := t.TempDir()
	tv, err := eng.Transfers.Enqueue(transfer.EnqueueRequest{
		SourceHostID:   provider.LocalHostID,
		DestHostID:     provider.LocalHostID,
		SourcePaths:    []string{src},
		DestDir:        destDir,
		VerifyChecksum: &verify,
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var done transfer.TaskView
	for time.Now().Before(deadline) {
		if v, ok := eng.Transfers.Get(tv.ID); ok && v.Status.IsTerminal() {
			done = v
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if done.Status != transfer.StatusCompleted || !done.ChecksumVerified {
		t.Fatalf("per-task verified transfer status=%s verified=%v err=%s", done.Status, done.ChecksumVerified, done.ErrorMsg)
	}

	app.OpenSettingsModal(SettingsTabTransfers)
	tt := ui.NewTester(app.View, 1100, 820)
	tt.Frame()
	if !tt.HasText(app.t("transfer.settings_bandwidth")) || !tt.HasText(app.t("transfer.settings_verify")) {
		t.Fatal("expected transfer hardening settings controls on Transfers settings page")
	}
	if !tt.HasText(app.t("transfer.checksum_verified")) {
		t.Fatal("expected verified checksum badge in transfer history row")
	}

	// Toggle checksum switch through the UI and verify live manager update.
	switchInfo, ok := tt.AccessByRole(ui.RoleSwitch, app.t("transfer.settings_verify"))
	if !ok {
		t.Fatal("missing checksum verification switch")
	}
	tt.ClickAt(switchInfo.Bounds.X+switchInfo.Bounds.W/2, switchInfo.Bounds.Y+switchInfo.Bounds.H/2)
	tt.Frame()
	if !app.TransferVerifyChecksum() || !eng.Config.TransferVerifyChecksum || !eng.Transfers.VerifyChecksum() {
		t.Fatalf("checksum switch did not update config/manager: app=%v cfg=%v mgr=%v",
			app.TransferVerifyChecksum(), eng.Config.TransferVerifyChecksum, eng.Transfers.VerifyChecksum())
	}

	// Enter a bandwidth limit via the text field and click Apply.
	fieldInfo, ok := tt.AccessByRole(ui.RoleTextField, app.t("transfer.settings_bandwidth_lbl"))
	if !ok {
		t.Fatal("missing bandwidth limit input")
	}
	tt.ClickAt(fieldInfo.Bounds.X+fieldInfo.Bounds.W/2, fieldInfo.Bounds.Y+fieldInfo.Bounds.H/2)
	tt.Type("512")
	tt.Frame()
	applyInfo, ok := tt.AccessByRole(ui.RoleButton, app.t("transfer.settings_apply"))
	if !ok {
		t.Fatal("missing apply bandwidth button")
	}
	tt.ClickAt(applyInfo.Bounds.X+applyInfo.Bounds.W/2, applyInfo.Bounds.Y+applyInfo.Bounds.H/2)
	tt.Frame()
	if got := app.TransferBandwidthLimitKBps(); got != 512 {
		t.Fatalf("bandwidth UI apply = %d, want 512", got)
	}
	if got := eng.Transfers.BandwidthLimitBytesPerSec(); got != 512*1024 {
		t.Fatalf("manager bandwidth = %d, want %d", got, 512*1024)
	}
	if got := eng.Config.TransferBandwidthLimitKBps; got != 512 {
		t.Fatalf("config bandwidth = %d, want 512", got)
	}

	// Invalid input keeps previous value and surfaces validation error.
	app.transferBandwidthInput = "nope"
	app.applyTransferBandwidthInput()
	if app.transferBandwidthErr == "" || app.TransferBandwidthLimitKBps() != 512 {
		t.Fatalf("invalid input should surface error and keep value: err=%q value=%d", app.transferBandwidthErr, app.TransferBandwidthLimitKBps())
	}

	// Config persistence eventually writes both transfer settings.
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		loaded, err := config.Load()
		if err == nil && loaded.TransferBandwidthLimitKBps == 512 && loaded.TransferVerifyChecksum {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	loaded, _ := config.Load()
	t.Fatalf("transfer settings were not persisted: kbps=%d verify=%v", loaded.TransferBandwidthLimitKBps, loaded.TransferVerifyChecksum)
}
