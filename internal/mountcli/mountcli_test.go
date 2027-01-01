package mountcli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/provider"
)

type stubProvider struct {
	kind       string
	online     bool
	readable   bool
	writable   bool
	connectErr error
	connects   int
}

func (p *stubProvider) HostID() provider.HostID { return "stub" }
func (p *stubProvider) DisplayName() string     { return "Stub" }
func (p *stubProvider) Kind() string            { return p.kind }
func (p *stubProvider) HomeDir() string         { return "/" }
func (p *stubProvider) Online() bool            { return p.online }
func (p *stubProvider) Capabilities() provider.Capabilities {
	return provider.Capabilities{Readable: p.readable, Writable: p.writable}
}
func (p *stubProvider) Connect(context.Context) error {
	p.connects++
	if p.connectErr != nil {
		return p.connectErr
	}
	p.online = true
	return nil
}
func (p *stubProvider) ListDir(context.Context, string) ([]provider.Entry, error) {
	return nil, os.ErrNotExist
}
func (p *stubProvider) Stat(context.Context, string) (provider.Entry, error) {
	return provider.Entry{}, os.ErrNotExist
}
func (p *stubProvider) OpenRead(context.Context, string, provider.ReadRange) (io.ReadCloser, int64, error) {
	return nil, 0, os.ErrNotExist
}
func (p *stubProvider) WriteFile(context.Context, string, io.Reader, time.Time) error {
	return provider.ErrUnsupported
}
func (p *stubProvider) Mkdir(context.Context, string) error          { return provider.ErrUnsupported }
func (p *stubProvider) Rename(context.Context, string, string) error { return provider.ErrUnsupported }
func (p *stubProvider) Copy(context.Context, string, string) error   { return provider.ErrUnsupported }
func (p *stubProvider) MoveToTrash(context.Context, string) (string, error) {
	return "", provider.ErrUnsupported
}
func (p *stubProvider) DeletePermanent(context.Context, string) error { return provider.ErrUnsupported }

type fakeResolver struct {
	host   ResolvedHost
	err    error
	closed bool
}

func (r *fakeResolver) Resolve(context.Context, string) (ResolvedHost, error) {
	if r.err != nil {
		return ResolvedHost{}, r.err
	}
	return r.host, nil
}
func (r *fakeResolver) Close() error { r.closed = true; return nil }

type fakePlatform struct {
	mu         sync.Mutex
	mountReq   *MountRequest
	unmountReq *UnmountRequest
	mountErr   error
	unmountErr error
	block      bool
	started    chan struct{}
	release    chan struct{}
	mounted    int
	unmounted  int
}

func (p *fakePlatform) Mount(ctx context.Context, req MountRequest) error {
	p.mu.Lock()
	p.mounted++
	cp := req
	p.mountReq = &cp
	block := p.block
	start, release := p.started, p.release
	err := p.mountErr
	p.mu.Unlock()
	if req.OnMounted != nil && err == nil {
		req.OnMounted()
	}
	if block {
		close(start)
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func (p *fakePlatform) Unmount(_ context.Context, req UnmountRequest) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.unmounted++
	cp := req
	p.unmountReq = &cp
	return p.unmountErr
}

func baseDeps(t *testing.T, enabled bool, resolver HostResolver, platform Platform) (Deps, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	deps := Deps{
		LoadConfig: func() (*config.Config, error) {
			cfg := config.Default()
			cfg.Mount.Enabled = enabled
			return cfg, nil
		},
		NewResolver: func(context.Context, *config.Config) (HostResolver, error) {
			if resolver == nil {
				return nil, errors.New("unexpected resolver request")
			}
			return resolver, nil
		},
		Platform: platform,
		StateDir: t.TempDir(),
		Stdout:   stdout,
		Stderr:   stderr,
		Now:      func() time.Time { return time.Unix(1700000000, 0).UTC() },
		PID:      func() int { return 4242 },
		Rand:     bytes.NewReader(bytes.Repeat([]byte{0xab}, 32)),
		Detect: func(context.Context) mountdep.Status {
			return mountdep.Status{Platform: "linux", Component: "FUSE3", Supported: true, Ready: true}
		},
	}
	return deps, stdout, stderr
}

func TestParseDeviceSpec(t *testing.T) {
	host, sub, err := parseDeviceSpec("  My S3:/photos/2026 ")
	if err != nil || host != "My S3" || sub != "/photos/2026" {
		t.Fatalf("parse = %q %q %v", host, sub, err)
	}
	host, sub, err = parseDeviceSpec("device-1")
	if err != nil || host != "device-1" || sub != "/" {
		t.Fatalf("parse no subpath = %q %q %v", host, sub, err)
	}
	if _, _, err := parseDeviceSpec(""); err == nil {
		t.Fatal("empty spec should fail")
	}
	if _, _, err := parseDeviceSpec(":/x"); err == nil {
		t.Fatal("empty host should fail")
	}
}

func TestSelectHost(t *testing.T) {
	pS3 := &stubProvider{kind: "s3", online: true, readable: true}
	pDaemon := &stubProvider{kind: "daemon", online: true, readable: true}
	pLocal := &stubProvider{kind: "local", online: true, readable: true}
	pUnreadable := &stubProvider{kind: "s3", online: true, readable: false}
	hosts := []provider.HostInfo{
		{ID: "local", Name: "This Mac", Kind: "local"},
		{ID: "s3-main", Name: "Photos", Kind: "s3"},
		{ID: "daemon-1", Name: "Photos", Kind: "daemon"},
		{ID: "daemon-2", Name: "NAS", Kind: "daemon"},
		{ID: "s3-ro", Name: "Readonly", Kind: "s3"},
	}
	providers := map[provider.HostID]provider.FileProvider{
		"local": pLocal, "s3-main": pS3, "daemon-1": pDaemon, "daemon-2": pDaemon, "s3-ro": pUnreadable,
	}
	get := func(id provider.HostID) (provider.FileProvider, bool) {
		p, ok := providers[id]
		return p, ok
	}
	got, err := selectHost(hosts, "s3-main", get)
	if err != nil || got.ID != "s3-main" || got.Provider != pS3 {
		t.Fatalf("id lookup = %+v, %v", got, err)
	}
	got, err = selectHost(hosts, "nas", get)
	if err != nil || got.ID != "daemon-2" {
		t.Fatalf("name lookup = %+v, %v", got, err)
	}
	if _, err := selectHost(hosts, "Photos", get); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous err = %v", err)
	}
	if _, err := selectHost(hosts, "local", get); err == nil || !strings.Contains(err.Error(), "only S3 and Sonar Connect") {
		t.Fatalf("local err = %v", err)
	}
	if _, err := selectHost(hosts, "missing", get); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing err = %v", err)
	}
	if _, err := selectHost(hosts, "Readonly", get); err == nil || !strings.Contains(err.Error(), "does not support reading") {
		t.Fatalf("unreadable err = %v", err)
	}
}

func TestStateRoundTripPermissionsAndList(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mounts")
	mp1 := filepath.Join(t.TempDir(), "mnt-a")
	mp2 := filepath.Join(t.TempDir(), "mnt-b")
	if err := os.MkdirAll(mp1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mp2, 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(1700000000, 0).UTC()
	st1 := &MountState{Mountpoint: mp1, Device: "a", HostID: "h1", Root: "/", PID: 11, Token: "secret-token", StartedAt: start}
	st2 := &MountState{Mountpoint: mp2, Device: "b", HostID: "h2", Root: "/docs", PID: 22, Token: "token2", StartedAt: start}
	if err := SaveState(dir, st1); err != nil {
		t.Fatal(err)
	}
	if err := SaveState(dir, st2); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Fatalf("state dir perm = %o", info.Mode().Perm())
	}
	file, err := stateFile(dir, mp1)
	if err != nil {
		t.Fatal(err)
	}
	finfo, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && finfo.Mode().Perm() != 0o600 {
		t.Fatalf("state file perm = %o", finfo.Mode().Perm())
	}
	loaded, err := LoadState(dir, mp1)
	if err != nil || loaded.PID != 11 || loaded.Token != "secret-token" || loaded.Root != "/" || !loaded.StartedAt.Equal(start) {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}
	states, err := ListStates(dir)
	if err != nil || len(states) != 2 || states[0].Mountpoint > states[1].Mountpoint {
		t.Fatalf("states = %+v, %v", states, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if states, err := ListStates(dir); err != nil || len(states) != 2 {
		t.Fatalf("corrupt state should be skipped: %+v, %v", states, err)
	}
	if err := RemoveState(dir, mp1); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(dir, mp1); !os.IsNotExist(err) {
		t.Fatalf("load removed state err = %v", err)
	}
	if err := RemoveState(dir, mp1); err != nil {
		t.Fatalf("removing missing state should be idempotent: %v", err)
	}
}

func TestMountFlowGatedDisabled(t *testing.T) {
	mp := t.TempDir()
	resolver := &fakeResolver{host: ResolvedHost{ID: "s3-1", Name: "Photos", Kind: "s3", Provider: &stubProvider{kind: "s3", online: true, readable: true}}}
	platform := &fakePlatform{}
	deps, _, stderr := baseDeps(t, false, resolver, platform)
	code := RunContext(context.Background(), []string{"mount", "s3-1", mp}, deps)
	if code != 1 || !strings.Contains(stderr.String(), "disabled") {
		t.Fatalf("disabled mount code=%d stderr=%q", code, stderr.String())
	}
	if platform.mounted != 0 || resolver.closed {
		t.Fatalf("disabled mount should not resolve/platform: platform=%d closed=%v", platform.mounted, resolver.closed)
	}
}

func TestMountFlowBlockingAndStateLifecycle(t *testing.T) {
	mp := t.TempDir()
	p := &stubProvider{kind: "daemon", online: false, readable: true}
	resolver := &fakeResolver{host: ResolvedHost{ID: "daemon-1", Name: "My NAS", Kind: "daemon", Provider: p}}
	platform := &fakePlatform{block: true, started: make(chan struct{}), release: make(chan struct{})}
	deps, stdout, stderr := baseDeps(t, true, resolver, platform)
	ctx := context.Background()
	done := make(chan int, 1)
	go func() {
		done <- RunContext(ctx, []string{"mount", "My NAS:/photos", mp}, deps)
	}()
	<-platform.started
	// State exists while the mount is active and can be listed/unmounted.
	st, err := LoadState(deps.StateDir, mp)
	if err != nil {
		t.Fatalf("load active state: %v", err)
	}
	if st.PID != 4242 || st.HostID != "daemon-1" || st.Root != "/photos" || len(st.Token) != 64 || st.Device != "My NAS" {
		t.Fatalf("active state = %+v", st)
	}
	if p.connects != 1 {
		t.Fatalf("expected reconnect attempt, got %d", p.connects)
	}
	platform.mu.Lock()
	req := platform.mountReq
	platform.mu.Unlock()
	if req == nil || req.Mountpoint != mp || req.Subpath != "/photos" || req.FS == nil || req.Token != st.Token {
		t.Fatalf("mount request = %+v", req)
	}
	var listOut bytes.Buffer
	listDeps := deps
	listDeps.Stdout = &listOut
	if code := RunContext(ctx, []string{"mount", "list"}, listDeps); code != 0 || !strings.Contains(listOut.String(), mp) || !strings.Contains(listOut.String(), "My NAS") {
		t.Fatalf("list code=%d out=%q", code, listOut.String())
	}
	close(platform.release)
	if code := <-done; code != 0 {
		t.Fatalf("mount exit code = %d stderr=%q", code, stderr.String())
	}
	if !resolver.closed {
		t.Fatal("resolver was not closed")
	}
	if !strings.Contains(stdout.String(), "Mounted My NAS at "+mp) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	if _, err := LoadState(deps.StateDir, mp); !os.IsNotExist(err) {
		t.Fatalf("state should be removed after mount exits, err=%v", err)
	}
}

func TestMountFlowErrorsAndCleanup(t *testing.T) {
	mp := t.TempDir()
	goodResolver := &fakeResolver{host: ResolvedHost{ID: "s3-1", Name: "Photos", Kind: "s3", Provider: &stubProvider{kind: "s3", online: true, readable: true}}}

	t.Run("platform error cleans state", func(t *testing.T) {
		platform := &fakePlatform{mountErr: errors.New("mount failed")}
		deps, _, stderr := baseDeps(t, true, goodResolver, platform)
		code := RunContext(context.Background(), []string{"mount", "s3-1", mp}, deps)
		if code != 1 || !strings.Contains(stderr.String(), "mount failed") {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		if _, err := LoadState(deps.StateDir, mp); !os.IsNotExist(err) {
			t.Fatalf("state not cleaned: %v", err)
		}
	})
	t.Run("invalid subpath rejected", func(t *testing.T) {
		deps, _, stderr := baseDeps(t, true, goodResolver, &fakePlatform{})
		code := RunContext(context.Background(), []string{"mount", "s3-1:/../etc", mp}, deps)
		if code != 1 || stderr.Len() == 0 {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
	})
	t.Run("missing mountpoint", func(t *testing.T) {
		deps, _, _ := baseDeps(t, true, goodResolver, &fakePlatform{})
		code := RunContext(context.Background(), []string{"mount", "s3-1", filepath.Join(t.TempDir(), "missing")}, deps)
		if code != 1 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("mountpoint file", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		deps, _, _ := baseDeps(t, true, goodResolver, &fakePlatform{})
		if code := RunContext(context.Background(), []string{"mount", "s3-1", file}, deps); code != 1 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("root mountpoint rejected", func(t *testing.T) {
		deps, _, _ := baseDeps(t, true, goodResolver, &fakePlatform{})
		if code := RunContext(context.Background(), []string{"mount", "s3-1", string(os.PathSeparator)}, deps); code != 1 {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("already mounted", func(t *testing.T) {
		deps, _, stderr := baseDeps(t, true, goodResolver, &fakePlatform{})
		if err := SaveState(deps.StateDir, &MountState{Mountpoint: mp, Device: "x"}); err != nil {
			t.Fatal(err)
		}
		code := RunContext(context.Background(), []string{"mount", "s3-1", mp}, deps)
		if code != 1 || !strings.Contains(stderr.String(), "already mounted") {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
	})
	t.Run("offline device error", func(t *testing.T) {
		p := &stubProvider{kind: "s3", online: false, readable: true, connectErr: errors.New("offline")}
		resolver := &fakeResolver{host: ResolvedHost{ID: "s3-2", Name: "Offline", Kind: "s3", Provider: p}}
		deps, _, stderr := baseDeps(t, true, resolver, &fakePlatform{})
		code := RunContext(context.Background(), []string{"mount", "s3-2", mp}, deps)
		if code != 1 || !strings.Contains(stderr.String(), "unavailable") {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
	})
	t.Run("cancelled mount exits cleanly", func(t *testing.T) {
		platform := &fakePlatform{block: true, started: make(chan struct{}), release: make(chan struct{})}
		deps, _, _ := baseDeps(t, true, goodResolver, platform)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan int, 1)
		go func() { done <- RunContext(ctx, []string{"mount", "s3-1", mp}, deps) }()
		<-platform.started
		cancel()
		if code := <-done; code != 0 {
			t.Fatalf("cancelled mount code=%d", code)
		}
		if _, err := LoadState(deps.StateDir, mp); !os.IsNotExist(err) {
			t.Fatalf("state not cleaned after cancel: %v", err)
		}
	})
}

func TestUnmountListAndDoctor(t *testing.T) {
	mp := t.TempDir()
	deps, stdout, stderr := baseDeps(t, true, nil, &fakePlatform{})
	if err := SaveState(deps.StateDir, &MountState{Mountpoint: mp, Device: "Photos", HostID: "s3-1", Root: "/", PID: 99, Token: "tok", StartedAt: time.Unix(1700000000, 0).UTC()}); err != nil {
		t.Fatal(err)
	}
	if code := RunContext(context.Background(), []string{"unmount", "--force", mp}, deps); code != 0 {
		t.Fatalf("unmount code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Unmounted "+mp) {
		t.Fatalf("stdout = %q", stdout.String())
	}
	platform := deps.Platform.(*fakePlatform)
	if platform.unmountReq == nil || platform.unmountReq.PID != 99 || !platform.unmountReq.Force || platform.unmountReq.Mountpoint != mp {
		t.Fatalf("unmount req = %+v", platform.unmountReq)
	}
	if _, err := LoadState(deps.StateDir, mp); !os.IsNotExist(err) {
		t.Fatalf("state should be removed: %v", err)
	}
	if code := RunContext(context.Background(), []string{"unmount", mp}, deps); code != 1 {
		t.Fatalf("unmount missing code=%d", code)
	}

	// List empty, then JSON.
	listDeps, listOut, _ := baseDeps(t, true, nil, &fakePlatform{})
	if code := RunContext(context.Background(), []string{"mount", "list"}, listDeps); code != 0 || !strings.Contains(listOut.String(), "No active mounts") {
		t.Fatalf("empty list code=%d out=%q", code, listOut.String())
	}
	if err := SaveState(listDeps.StateDir, &MountState{Mountpoint: mp, Device: "Photos", HostID: "s3-1", Root: "/", PID: 7, StartedAt: time.Unix(1700000000, 0).UTC()}); err != nil {
		t.Fatal(err)
	}
	jsonDeps := listDeps
	jsonDeps.Stdout = &bytes.Buffer{}
	if code := RunContext(context.Background(), []string{"mount", "list", "--json"}, jsonDeps); code != 0 {
		t.Fatalf("list json code=%d", code)
	}
	var states []MountState
	if err := json.Unmarshal(jsonDeps.Stdout.(*bytes.Buffer).Bytes(), &states); err != nil || len(states) != 1 || states[0].Mountpoint != mp {
		t.Fatalf("json states = %+v err=%v", states, err)
	}

	// Doctor ready and not-ready.
	readyDeps, readyOut, _ := baseDeps(t, true, nil, &fakePlatform{})
	if code := RunContext(context.Background(), []string{"mount", "doctor"}, readyDeps); code != 0 || !strings.Contains(readyOut.String(), "ready: yes") {
		t.Fatalf("doctor ready code=%d out=%q", code, readyOut.String())
	}
	notReadyDeps, notReadyOut, _ := baseDeps(t, true, nil, &fakePlatform{})
	notReadyDeps.Detect = func(context.Context) mountdep.Status {
		return mountdep.Status{Platform: "windows", Component: "WinFsp", Supported: true, Ready: false, Detail: "missing", Action: "install", InstallURL: mountdep.WinFspDownloadURL}
	}
	if code := RunContext(context.Background(), []string{"mount", "doctor"}, notReadyDeps); code != 1 || !strings.Contains(notReadyOut.String(), "ready: no") || !strings.Contains(notReadyOut.String(), "install_url: https://winfsp.dev/rel/") {
		t.Fatalf("doctor not ready code=%d out=%q", code, notReadyOut.String())
	}
	// Unknown command.
	if code := RunContext(context.Background(), []string{"bogus"}, deps); code != 2 {
		t.Fatalf("unknown command code=%d", code)
	}
	// Help.
	helpDeps, helpOut, _ := baseDeps(t, true, nil, &fakePlatform{})
	if code := RunContext(context.Background(), []string{"--help"}, helpDeps); code != 0 || !strings.Contains(helpOut.String(), "sonar mount") {
		t.Fatalf("help code=%d out=%q", code, helpOut.String())
	}
}

func TestUnmountAllRemovesStatesAndReportsErrors(t *testing.T) {
	dir := t.TempDir()
	mp1 := filepath.Join(t.TempDir(), "mnt-1")
	mp2 := filepath.Join(t.TempDir(), "mnt-2")
	for _, mp := range []string{mp1, mp2} {
		if err := os.MkdirAll(mp, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := SaveState(dir, &MountState{Mountpoint: mp, Device: "dev", PID: 1}); err != nil {
			t.Fatal(err)
		}
	}
	platform := &fakePlatform{}
	deps := Deps{StateDir: dir, Platform: platform}
	if err := UnmountAll(context.Background(), deps); err != nil {
		t.Fatalf("UnmountAll: %v", err)
	}
	if platform.unmounted != 2 {
		t.Fatalf("unmounted = %d, want 2", platform.unmounted)
	}
	if states, err := ListStates(dir); err != nil || len(states) != 0 {
		t.Fatalf("states after UnmountAll = %+v, %v", states, err)
	}
	// A failing unmount leaves its state record so the user can retry.
	if err := SaveState(dir, &MountState{Mountpoint: mp1, Device: "dev", PID: 1}); err != nil {
		t.Fatal(err)
	}
	failing := &fakePlatform{unmountErr: errors.New("busy")}
	err := UnmountAll(context.Background(), Deps{StateDir: dir, Platform: failing})
	if err == nil || !strings.Contains(err.Error(), "busy") {
		t.Fatalf("UnmountAll error = %v", err)
	}
	if _, lerr := LoadState(dir, mp1); lerr != nil {
		t.Fatalf("failed unmount removed state: %v", lerr)
	}
}

func TestMountWritableDefaultsAndReadOnlyFlag(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataDir)
	mp := t.TempDir()
	providerWritable := &stubProvider{kind: "daemon", online: true, readable: true, writable: true}
	resolver := &fakeResolver{host: ResolvedHost{ID: "daemon-w", Name: "Writable", Kind: "daemon", Provider: providerWritable}}
	platform := &fakePlatform{}
	deps, _, stderr := baseDeps(t, true, resolver, platform)
	if code := RunContext(context.Background(), []string{"mount", "daemon-w:/docs", mp}, deps); code != 0 {
		t.Fatalf("writable mount code=%d stderr=%q", code, stderr.String())
	}
	if platform.mountReq == nil || platform.mountReq.FS == nil || !platform.mountReq.FS.Writable() {
		t.Fatalf("expected writable mount request, got %+v", platform.mountReq)
	}
	if _, err := os.Stat(filepath.Dir(mountStagingDir(provider.HostID("daemon-w"), "/docs"))); err != nil {
		// mountStagingDir nests under mount-staging/<hash>; New creates the leaf directory.
		if _, lerr := os.Stat(mountStagingDir(provider.HostID("daemon-w"), "/docs")); lerr != nil {
			t.Fatalf("staging dir not created: %v", lerr)
		}
	}
	// Forced read-only mount uses a fresh FS and no write capability.
	platform2 := &fakePlatform{}
	deps2, _, stderr2 := baseDeps(t, true, &fakeResolver{host: ResolvedHost{ID: "daemon-w", Name: "Writable", Kind: "daemon", Provider: &stubProvider{kind: "daemon", online: true, readable: true, writable: true}}}, platform2)
	if code := RunContext(context.Background(), []string{"mount", "--read-only", "daemon-w", mp}, deps2); code != 0 {
		t.Fatalf("read-only mount code=%d stderr=%q", code, stderr2.String())
	}
	if platform2.mountReq == nil || platform2.mountReq.FS.Writable() {
		t.Fatal("--read-only mount should force a read-only filesystem")
	}
}
