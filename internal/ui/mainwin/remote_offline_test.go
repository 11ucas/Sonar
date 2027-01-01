package mainwin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/provider"
	"github.com/egoist/mygo/ui"
)

type offlineTestProvider struct {
	*stubRemoteProvider
	mu           sync.Mutex
	listErr      error
	path         provider.ConnectionPath
	callCount    int
	androidShare bool
}

func (p *offlineTestProvider) ConnectionPath() provider.ConnectionPath { return p.path }

func (p *offlineTestProvider) Capabilities() provider.Capabilities {
	caps := p.stubRemoteProvider.Capabilities()
	caps.AndroidShare = p.androidShare
	return caps
}

func (p *offlineTestProvider) ListDir(_ context.Context, _ string) ([]provider.Entry, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.callCount++
	if p.listErr != nil {
		return nil, p.listErr
	}
	return append([]provider.Entry(nil), p.entries...), nil
}

func (p *offlineTestProvider) setError(err error, entries ...provider.Entry) {
	p.mu.Lock()
	p.listErr = err
	p.entries = append([]provider.Entry(nil), entries...)
	p.mu.Unlock()
}

func (p *offlineTestProvider) calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.callCount
}

func newOfflineFallbackTestApp(t *testing.T, listErr error, entries ...provider.Entry) (*App, *offlineTestProvider, provider.HostID) {
	t.Helper()
	app, eng, _ := newSettingsDevicesTestApp(t)
	const hostID provider.HostID = "offline-nas"
	p := &offlineTestProvider{
		stubRemoteProvider: &stubRemoteProvider{
			id:      hostID,
			name:    "Studio NAS",
			kind:    "daemon",
			homeDir: "/srv",
			online:  false,
			entries: entries,
		},
		listErr: listErr,
		path:    provider.ConnectionPath{Mode: provider.ConnectionPathRelay, Reason: provider.ConnectionPathNotSameLAN},
	}
	p.entries = entries
	eng.Registry.Register(p)
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	return app, p, hostID
}

func TestRemoteHostOfflineShowsGracefulFallback(t *testing.T) {
	raw := errors.New(`Get "https://sonar-connect.invalid/v1/fs/list?path=%2F": relay HTTP 409: {"error":"host is offline"}`)
	app, _, hostID := newOfflineFallbackTestApp(t, fmt.Errorf("%w: %v", provider.ErrHostOffline, raw))
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()

	for _, want := range []string{
		app.tf("remote_offline.title", "Studio NAS"),
		app.t("remote_offline.desc"),
		app.t("remote_offline.auto_retry"),
		app.t("remote_offline.retry"),
		app.t("remote_offline.back_local"),
		app.t("remote_offline.manage"),
		app.t("settings.path_relay"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("fallback page missing %q; texts=%v", want, tt.Texts())
		}
	}
	joined := strings.Join(tt.Texts(), "|")
	for _, hidden := range []string{"sonar-connect.invalid", "relay HTTP 409", "host is offline", app.tf("pane.error_prefix", raw.Error())} {
		if strings.Contains(joined, hidden) {
			t.Fatalf("fallback page leaked raw error %q; texts=%s", hidden, joined)
		}
	}
	if app.curTab().RemoteUnavailable != remoteUnavailableOffline {
		t.Fatalf("RemoteUnavailable = %q", app.curTab().RemoteUnavailable)
	}
}

func TestRemoteHostOfflineRetryRecovers(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("expected fallback before retry")
	}
	entry := provider.Entry{HostID: hostID, Path: "/srv/recovered.txt", Name: "recovered.txt"}
	p.setError(nil, entry)
	clickRoleButton(t, tt, app.t("remote_offline.retry"))
	tt.Frame()
	if tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("fallback should disappear after successful retry")
	}
	if !tt.HasText("recovered.txt") {
		t.Fatalf("recovered directory was not rendered; texts=%v", tt.Texts())
	}
	if app.curTab().RemoteUnavailable != "" || app.curTab().ErrMsg != "" {
		t.Fatalf("tab still in error state: %+v", app.curTab())
	}
}

func TestRemoteHostOfflineAutoRetryRecovers(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.remoteRetryDelay = 15 * time.Millisecond
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("expected fallback before auto retry")
	}
	before := p.calls()
	entry := provider.Entry{HostID: hostID, Path: "/srv/auto.txt", Name: "auto.txt"}
	p.setError(nil, entry)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if p.calls() > before && app.curTab().RemoteUnavailable == "" && len(app.curTab().Filtered) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p.calls() <= before || app.curTab().RemoteUnavailable != "" || len(app.curTab().Filtered) != 1 {
		t.Fatalf("auto retry did not recover: calls=%d unavailable=%q filtered=%d", p.calls(), app.curTab().RemoteUnavailable, len(app.curTab().Filtered))
	}
	tt.Frame()
	if tt.HasText(app.tf("remote_offline.title", "Studio NAS")) || !tt.HasText("auto.txt") {
		t.Fatalf("expected recovered directory UI; texts=%v", tt.Texts())
	}
}

func TestRemoteHostUnauthorizedShowsAccessFallback(t *testing.T) {
	app, _, hostID := newOfflineFallbackTestApp(t, fmt.Errorf("%w: untrusted peer certificate", provider.ErrHostAccessDenied))
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	for _, want := range []string{
		app.tf("remote_offline.denied_title", "Studio NAS"),
		app.t("remote_offline.denied_desc"),
		app.t("remote_offline.retry"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("denied fallback missing %q; texts=%v", want, tt.Texts())
		}
	}
	if tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("denied state should not use offline title")
	}
	if app.curTab().RemoteUnavailable != remoteUnavailableUnauthorized {
		t.Fatalf("RemoteUnavailable = %q", app.curTab().RemoteUnavailable)
	}
	if tt.HasText(app.t("remote_offline.auto_retry")) {
		t.Fatal("denied state should not promise automatic retry")
	}
}

func TestRemoteFallbackActionsBackLocalAndDevices(t *testing.T) {
	app, _, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	clickRoleButton(t, tt, app.t("remote_offline.manage"))
	if !app.settingsOpen || app.settingsTab != SettingsTabDevices {
		t.Fatalf("Devices action did not open device settings: open=%v tab=%q", app.settingsOpen, app.settingsTab)
	}
	app.settingsOpen = false
	tt2 := ui.NewTester(app.View, 1280, 800)
	tt2.Frame()
	clickRoleButton(t, tt2, app.t("remote_offline.back_local"))
	if app.curTab().HostID != provider.LocalHostID {
		t.Fatalf("This Machine action left host at %q", app.curTab().HostID)
	}
	tt2.Frame()
	if tt2.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("fallback should disappear after returning to local host")
	}
}

func TestRemoteHostOrdinaryErrorStillShowsRawError(t *testing.T) {
	app, _, hostID := newOfflineFallbackTestApp(t, errors.New("remote HTTP 400: path not found"))
	app.SelectDevice(hostID, "/missing")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.tf("pane.error_prefix", "remote HTTP 400: path not found")) {
		t.Fatalf("ordinary error should keep existing error rendering; texts=%v", tt.Texts())
	}
	if tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("ordinary path error must not show offline fallback")
	}
}

func TestSelectingOpenOfflineDeviceRetriesInsteadOfNoOp(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.remoteRetryDelay = time.Hour // disable the automatic retry for this assertion.
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatal("expected the offline fallback before reconnecting")
	}

	// The tab already shows this host, which used to make SelectDevice a no-op.
	before := p.calls()
	entry := provider.Entry{HostID: hostID, Path: "/srv/back.txt", Name: "back.txt"}
	p.setError(nil, entry)
	app.SelectDevice(hostID, "/srv")
	tt.Frame()

	if p.calls() <= before {
		t.Fatalf("re-selecting the open device did not reconnect: calls=%d", p.calls())
	}
	if app.curTab().RemoteUnavailable != "" {
		t.Fatalf("available host kept the offline fallback: %q", app.curTab().RemoteUnavailable)
	}
	if !tt.HasText("back.txt") {
		t.Fatalf("reconnected directory was not rendered; texts=%v", tt.Texts())
	}
}

func TestSelectingOpenHealthyDeviceRefreshesOnce(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, nil, provider.Entry{HostID: "offline-nas", Path: "/srv/ok.txt", Name: "ok.txt"})
	p.online = true
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if app.curTab().RemoteUnavailable != "" {
		t.Fatalf("healthy host should render normally: %q", app.curTab().RemoteUnavailable)
	}
	// Picking the open device is an explicit reconnect, so exactly one fresh
	// listing is requested instead of looping.
	before := p.calls()
	app.SelectDevice(hostID, "/srv")
	if p.calls() != before+1 {
		t.Fatalf("reselecting a healthy device should refresh once: calls %d -> %d", before, p.calls())
	}
	if !tt.HasText("ok.txt") {
		t.Fatalf("healthy directory should stay rendered; texts=%v", tt.Texts())
	}
}

func TestSelectingOpenOfflineDeviceKeepsFallbackWhenStillOffline(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.remoteRetryDelay = time.Hour
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	before := p.calls()
	app.SelectDevice(hostID, "/srv")
	tt.Frame()
	if p.calls() <= before {
		t.Fatalf("re-selecting the open device did not retry: calls=%d", p.calls())
	}
	if !tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatalf("still-offline device should keep the fallback; texts=%v", tt.Texts())
	}
}

func TestSelectingOpenLocalDeviceStaysNoOp(t *testing.T) {
	app, _, _ := newSettingsDevicesTestApp(t)
	app.dirLoadAsyncFn = func(fn func()) { fn() }
	host := provider.LocalHostID
	app.SelectDevice(host, app.hostHomeDir(host))
	before := app.curTab().DirGen
	app.SelectDevice(host, app.hostHomeDir(host))
	if app.curTab().DirGen != before {
		t.Fatalf("local reselect must not reload the directory: gen %d -> %d", before, app.curTab().DirGen)
	}
}

func TestMobileShareHostOfflineExplainsSharing(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	p.androidShare = true
	app.SelectDevice(hostID, "/srv")
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	if !tt.HasText(app.t("remote_offline.desc_mobile")) {
		t.Fatalf("mobile share host should explain that the phone stopped sharing; texts=%v", tt.Texts())
	}
	if tt.HasText(app.t("remote_offline.desc")) {
		t.Fatal("mobile share host must not use the generic desktop copy")
	}
}

func TestMultiColumnRemoteOfflineFallbackAndRetry(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	tab := app.curTab()
	col := &PreviewColumn{ID: 9, Kind: ColumnDir, HostID: hostID, SourcePath: "/srv"}
	app.startColumnLoad(tab, col, false)
	if col.Unavailable != remoteUnavailableOffline || col.ErrMsg == "" {
		t.Fatalf("column state unavailable=%q err=%q", col.Unavailable, col.ErrMsg)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		app.viewMultiColumnRemoteOffline(c, tab, col, 0)
	}, 360, 400)
	tt.Frame()
	for _, want := range []string{
		app.tf("remote_offline.title", "Studio NAS"),
		app.t("remote_offline.short_desc"),
		app.t("remote_offline.retry"),
	} {
		if !tt.HasText(want) {
			t.Fatalf("multi-column fallback missing %q; texts=%v", want, tt.Texts())
		}
	}
	if joined := strings.Join(tt.Texts(), "|"); strings.Contains(joined, "provider: host is offline") {
		t.Fatalf("multi-column fallback leaked raw error: %s", joined)
	}
	entry := provider.Entry{HostID: hostID, Path: "/srv/col.txt", Name: "col.txt"}
	p.setError(nil, entry)
	clickRoleButton(t, tt, app.t("remote_offline.retry"))
	if col.Unavailable != "" || col.ErrMsg != "" || len(col.RawEntries) != 1 {
		t.Fatalf("column retry failed: unavailable=%q err=%q entries=%d", col.Unavailable, col.ErrMsg, len(col.RawEntries))
	}
}

func TestSidebarRemoteDeviceOfflineClickOpensFallbackAndRetries(t *testing.T) {
	app, p, hostID := newOfflineFallbackTestApp(t, provider.ErrHostOffline)
	app.remoteRetryDelay = time.Hour
	tt := ui.NewTester(app.View, 1280, 800)
	tt.Frame()
	openOnboardingForTest(t, app, tt)

	if err := tt.Click("Studio NAS"); err != nil {
		t.Fatalf("click offline remote location: %v", err)
	}
	tt.Frame()
	if app.curTab().HostID != hostID {
		t.Fatalf("expected remote host tab, got %s", app.curTab().HostID)
	}
	if !tt.HasText(app.tf("remote_offline.title", "Studio NAS")) {
		t.Fatalf("offline location should open fallback page; texts=%v", tt.Texts())
	}

	before := p.calls()
	entry := provider.Entry{HostID: hostID, Path: "/srv/recovered.txt", Name: "recovered.txt"}
	p.setError(nil, entry)
	openOnboardingForTest(t, app, tt)
	if err := tt.Click("Studio NAS"); err != nil {
		t.Fatalf("click offline remote location again: %v", err)
	}
	tt.Frame()
	if p.calls() <= before {
		t.Fatalf("clicking offline location did not retry: calls=%d", p.calls())
	}
	if app.curTab().RemoteUnavailable != "" || !tt.HasText("recovered.txt") {
		t.Fatalf("reconnected location did not render: unavailable=%q texts=%v", app.curTab().RemoteUnavailable, tt.Texts())
	}
}
