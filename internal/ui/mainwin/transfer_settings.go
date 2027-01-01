package mainwin

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/11ucas/sonar/internal/config"
)

// TransferBandwidthLimitKBps returns the global transfer bandwidth cap in KB/s (0=unlimited).
func (a *App) TransferBandwidthLimitKBps() int {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return 0
	}
	return config.NormalizeTransferBandwidthLimitKBps(a.eng.Config.TransferBandwidthLimitKBps)
}

// SetTransferBandwidthLimitKBps updates the live global transfer bandwidth cap,
// persists it to config.toml and notifies other windows.
func (a *App) SetTransferBandwidthLimitKBps(kbps int) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	kbps = config.NormalizeTransferBandwidthLimitKBps(kbps)
	a.transferBandwidthInput = strconv.Itoa(kbps)
	a.transferBandwidthErr = ""
	if a.eng.Config.TransferBandwidthLimitKBps == kbps {
		return
	}
	a.eng.Config.TransferBandwidthLimitKBps = kbps
	if a.eng.Transfers != nil {
		a.eng.Transfers.SetBandwidthLimitBytesPerSec(int64(kbps) * 1024)
	}
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

// TransferVerifyChecksum reports whether post-transfer SHA-256 verification is enabled.
func (a *App) TransferVerifyChecksum() bool {
	if a == nil || a.eng == nil || a.eng.Config == nil {
		return false
	}
	return a.eng.Config.TransferVerifyChecksum
}

// SetTransferVerifyChecksum updates the post-transfer SHA-256 verification setting,
// applies it to the live transfer manager, persists it and notifies other windows.
func (a *App) SetTransferVerifyChecksum(enabled bool) {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.eng.Config.TransferVerifyChecksum == enabled {
		return
	}
	a.eng.Config.TransferVerifyChecksum = enabled
	if a.eng.Transfers != nil {
		a.eng.Transfers.SetVerifyChecksum(enabled)
	}
	a.saveConfigAsync()
	a.notifyPrefsChanged()
}

func parseBandwidthLimitKBps(raw string) (int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func (a *App) initTransferSettingsInput() {
	a.transferBandwidthInput = strconv.Itoa(a.TransferBandwidthLimitKBps())
	a.transferBandwidthErr = ""
}

func (a *App) applyTransferBandwidthInput() {
	n, ok := parseBandwidthLimitKBps(a.transferBandwidthInput)
	if !ok {
		a.transferBandwidthErr = a.t("transfer.settings_bandwidth_bad")
		return
	}
	a.transferBandwidthErr = ""
	a.transferBandwidthInput = strconv.Itoa(n)
	a.SetTransferBandwidthLimitKBps(n)
}

func (a *App) syncTransferRuntimeFromConfig() {
	if a.eng == nil || a.eng.Config == nil {
		return
	}
	if a.eng.Transfers != nil {
		a.eng.Transfers.SetBandwidthLimitBytesPerSec(a.eng.Config.TransferBandwidthLimitBytesPerSec())
		a.eng.Transfers.SetVerifyChecksum(a.eng.Config.TransferVerifyChecksum)
	}
}

func (a *App) syncTransferBandwidthInput() {
	a.transferBandwidthInput = strconv.Itoa(a.TransferBandwidthLimitKBps())
	a.transferBandwidthErr = ""
}

func formatTransferDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
