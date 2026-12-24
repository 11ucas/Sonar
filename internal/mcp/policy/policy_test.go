package policy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/provider"
	s3prov "github.com/11ucas/sonar/internal/provider/s3"
	"github.com/11ucas/sonar/internal/search"
)

// testEnv builds a temporary home with a Projects root and a separate config
// and data directory so control-plane checks have real paths to compare.
type testEnv struct {
	root      string
	home      string
	projects  string
	docs      string
	docsEvil  string
	configDir string
	dataDir   string
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	root := t.TempDir()
	// macOS resolves /var to /private/var; normalize once so expectations and
	// the guard's canonical output compare equal.
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	env := testEnv{
		root:      root,
		home:      filepath.Join(root, "home", "me"),
		projects:  filepath.Join(root, "home", "me", "Projects"),
		docs:      filepath.Join(root, "home", "me", "Docs"),
		docsEvil:  filepath.Join(root, "home", "me", "DocsEvil"),
		configDir: filepath.Join(root, "state", "config"),
		dataDir:   filepath.Join(root, "state", "data"),
	}
	for _, dir := range []string{
		env.projects, env.docs, env.docsEvil, env.configDir, env.dataDir,
		filepath.Join(env.home, ".ssh"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Give the denylist real files to point at.
	if err := os.WriteFile(filepath.Join(env.home, ".ssh", "id_rsa"), []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	return env
}

func (e testEnv) options(cfg config.MCPConfig) GuardOptions {
	return GuardOptions{
		Config:    cfg,
		HomeDir:   e.home,
		ConfigDir: e.configDir,
		DataDir:   e.dataDir,
		GOOS:      "darwin",
	}
}

func localReadWriteConfig(roots ...string) config.MCPConfig {
	cfg := config.MCPConfig{Enabled: true, Mode: config.MCPModeSafeWrite}
	cfg.SetHostRule(config.MCPHostRule{
		HostID:       "local",
		Permission:   config.MCPHostPermReadWrite,
		AllowedRoots: roots,
	})
	return cfg
}

func TestGuardDefaultsDenyEverything(t *testing.T) {
	env := newTestEnv(t)
	// Zero-value config mirrors an unconfigured install.
	g := NewGuard(GuardOptions{HomeDir: env.home, ConfigDir: env.configDir, DataDir: env.dataDir, GOOS: "darwin"})
	if g.Enabled() {
		t.Fatal("guard must default disabled")
	}
	if cfg := g.Config(); cfg.Mode != config.MCPModeReadOnly {
		t.Fatalf("default mode = %q, want read_only", cfg.Mode)
	}
	if perm, roots := g.HostPermission(provider.LocalHostID); perm != config.MCPHostPermDeny || roots != nil {
		t.Fatalf("unconfigured host = %q %v, want deny", perm, roots)
	}
	if _, err := g.CheckPath(provider.LocalHostID, env.projects, false); !errors.Is(err, ErrMCPDisabled) {
		t.Fatalf("CheckPath err = %v, want ErrMCPDisabled", err)
	}
	if err := g.CheckWeChat(); !errors.Is(err, ErrMCPDisabled) {
		t.Fatalf("CheckWeChat err = %v, want ErrMCPDisabled", err)
	}
}

func TestGuardCheckHostPermissionsAndModes(t *testing.T) {
	env := newTestEnv(t)

	readOnly := config.MCPConfig{Enabled: true, Mode: config.MCPModeReadOnly}
	readOnly.SetHostRule(config.MCPHostRule{HostID: "local", Permission: config.MCPHostPermRead, AllowedRoots: []string{env.projects}})
	readOnly.SetHostRule(config.MCPHostRule{HostID: "denied", Permission: config.MCPHostPermDeny})
	g := NewGuard(env.options(readOnly))

	if err := g.CheckHost(provider.LocalHostID, false); err != nil {
		t.Fatalf("read on read host: %v", err)
	}
	if err := g.CheckHost(provider.LocalHostID, true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("write err = %v, want ErrWriteNotAllowed", err)
	}
	if err := g.CheckHost("nope", false); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("unknown host err = %v, want ErrHostNotAllowed", err)
	}
	if err := g.CheckHost("denied", false); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("denied host err = %v, want ErrHostNotAllowed", err)
	}

	// safe_write mode alone is not enough: the host must be read_write.
	safeWriteReadOnlyHost := config.MCPConfig{Enabled: true, Mode: config.MCPModeSafeWrite}
	safeWriteReadOnlyHost.SetHostRule(config.MCPHostRule{HostID: "local", Permission: config.MCPHostPermRead, AllowedRoots: []string{env.projects}})
	g.UpdateConfig(safeWriteReadOnlyHost)
	if err := g.CheckHost(provider.LocalHostID, true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("read-only host in safe_write err = %v, want ErrWriteNotAllowed", err)
	}

	// read_write host in read_only mode is also rejected.
	readWriteInReadOnly := config.MCPConfig{Enabled: true, Mode: config.MCPModeReadOnly}
	readWriteInReadOnly.SetHostRule(config.MCPHostRule{HostID: "local", Permission: config.MCPHostPermReadWrite, AllowedRoots: []string{env.projects}})
	g.UpdateConfig(readWriteInReadOnly)
	if err := g.CheckHost(provider.LocalHostID, true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("read_write host in read_only err = %v, want ErrWriteNotAllowed", err)
	}
	if err := g.CheckHost(provider.LocalHostID, false); err != nil {
		t.Fatalf("read on read_write host: %v", err)
	}

	g.UpdateConfig(config.MCPConfig{Enabled: false})
	if err := g.CheckHost(provider.LocalHostID, false); !errors.Is(err, ErrMCPDisabled) {
		t.Fatalf("disabled err = %v, want ErrMCPDisabled", err)
	}
}

func TestGuardCheckWeChat(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(config.MCPConfig{Enabled: true, WeChatEnabled: false}))
	if err := g.CheckWeChat(); !errors.Is(err, ErrWeChatNotAllowed) {
		t.Fatalf("err = %v, want ErrWeChatNotAllowed", err)
	}
	g.UpdateConfig(config.MCPConfig{Enabled: true, WeChatEnabled: true})
	if err := g.CheckWeChat(); err != nil {
		t.Fatalf("enabled wechat: %v", err)
	}
}

func TestGuardPrefixBoundary(t *testing.T) {
	env := newTestEnv(t)
	if err := os.WriteFile(filepath.Join(env.docs, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.docsEvil, "b.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := NewGuard(env.options(localReadWriteConfig(env.docs)))

	for _, ok := range []string{env.docs, filepath.Join(env.docs, "a.txt"), env.docs + "/"} {
		if got, err := g.CheckPath(provider.LocalHostID, ok, false); err != nil {
			t.Fatalf("CheckPath(%q) = %q, %v", ok, got, err)
		}
	}
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(env.docsEvil, "b.txt"), false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("sibling prefix escape err = %v, want ErrPathNotAllowed", err)
	}
	if _, err := g.CheckPath(provider.LocalHostID, env.docs+"Evil", false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("DocsEvil err = %v, want ErrPathNotAllowed", err)
	}
	if _, err := g.CheckPath(provider.LocalHostID, env.home, false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("home outside root err = %v, want ErrPathNotAllowed", err)
	}
}

func TestGuardLocalEmptyRootsDeniesByDefault(t *testing.T) {
	env := newTestEnv(t)
	cfg := config.MCPConfig{Enabled: true, Mode: config.MCPModeReadOnly}
	cfg.SetHostRule(config.MCPHostRule{HostID: "local", Permission: config.MCPHostPermRead})
	g := NewGuard(env.options(cfg))
	if _, err := g.CheckPath(provider.LocalHostID, env.home, false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("err = %v, want ErrPathNotAllowed for local host without roots", err)
	}

	// Remote hosts treat empty roots as the host/bucket root.
	remoteOnly := config.MCPConfig{Enabled: true, Mode: config.MCPModeReadOnly}
	remoteOnly.SetHostRule(config.MCPHostRule{HostID: "s3-bucket", Permission: config.MCPHostPermRead})
	rg := NewGuard(env.options(remoteOnly))
	got, err := rg.CheckPath("s3-bucket", "invoices/2026", false)
	if err != nil {
		t.Fatalf("remote empty-root path: %v", err)
	}
	if got != "/invoices/2026" {
		t.Fatalf("remote canonical path = %q, want /invoices/2026", got)
	}
}

func TestGuardInvalidPaths(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWriteConfig(env.projects)))
	for _, bad := range []string{"", "   ", "a\x00b", filepath.Join(env.projects, "x\x00")} {
		if _, err := g.CheckPath(provider.LocalHostID, bad, false); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("CheckPath(%q) err = %v, want ErrInvalidPath", bad, err)
		}
	}
	// ".." segments are cleaned, then re-checked against the roots.
	if _, err := g.CheckPath(provider.LocalHostID, env.projects+"/../Docs", false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("dot-dot escape err = %v, want ErrPathNotAllowed", err)
	}
	if got, err := g.CheckPath(provider.LocalHostID, env.projects+"/sub/../.", false); err != nil || got != env.projects {
		t.Fatalf("interior dot-dot = %q, %v; want cleaned root", got, err)
	}
}

func TestGuardSymlinkEscapeIntoSSH(t *testing.T) {
	env := newTestEnv(t)
	evil := filepath.Join(env.projects, "evil")
	if err := os.Symlink(filepath.Join(env.home, ".ssh", "id_rsa"), evil); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	g := NewGuard(env.options(localReadWriteConfig(env.projects)))

	if _, err := g.CheckPath(provider.LocalHostID, evil, false); err == nil {
		t.Fatal("symlink to ~/.ssh/id_rsa must be rejected")
	}

	// A symlinked directory pointing at ~/.ssh must also fail.
	sshDirLink := filepath.Join(env.projects, "sshdir")
	if err := os.Symlink(filepath.Join(env.home, ".ssh"), sshDirLink); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(sshDirLink, "id_rsa"), false); err == nil {
		t.Fatal("symlinked directory escape must be rejected")
	}

	// A symlink out of the allowlist but into a benign directory is still an
	// escape and must be rejected by the root check.
	outside := filepath.Join(env.root, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	benignLink := filepath.Join(env.projects, "outside-link")
	if err := os.Symlink(outside, benignLink); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(benignLink, "file.txt"), false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("symlink outside root err = %v, want ErrPathNotAllowed", err)
	}

	// An in-root symlink resolves to its real target and stays usable.
	targetDir := filepath.Join(env.projects, "real")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	insideLink := filepath.Join(env.projects, "inside-link")
	if err := os.Symlink(targetDir, insideLink); err != nil {
		t.Fatal(err)
	}
	got, err := g.CheckPath(provider.LocalHostID, filepath.Join(insideLink, "new.txt"), true)
	if err != nil {
		t.Fatalf("in-root symlink rejected: %v", err)
	}
	if got != filepath.Join(targetDir, "new.txt") {
		t.Fatalf("canonical = %q, want %q", got, filepath.Join(targetDir, "new.txt"))
	}

	// A dangling symlink inside the allowlist must not be treated as a
	// creatable path, because the write would follow it elsewhere.
	dangling := filepath.Join(env.projects, "dangling")
	if err := os.Symlink(filepath.Join(env.home, ".ssh", "not-created-yet"), dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CheckPath(provider.LocalHostID, dangling, false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("dangling symlink err = %v, want ErrPathNotAllowed", err)
	}
}

func TestGuardSecretFilesDenylist(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWriteConfig(env.home)))

	cases := []struct {
		path    string
		blocked bool
	}{
		{filepath.Join(env.home, "project", ".env"), true},
		{filepath.Join(env.home, "project", ".env.local"), true},
		{filepath.Join(env.home, "project", ".env.production"), true},
		{filepath.Join(env.home, "project", ".env.example"), false},
		{filepath.Join(env.home, "project", ".env.sample"), false},
		{filepath.Join(env.home, "project", ".env.template"), false},
		{filepath.Join(env.home, "certs", "server.pem"), true},
		{filepath.Join(env.home, "certs", "server.KEY"), true},
		{filepath.Join(env.home, "certs", "client.p12"), true},
		{filepath.Join(env.home, "certs", "client.pfx"), true},
		{filepath.Join(env.home, ".ssh", "id_rsa"), true},
		{filepath.Join(env.home, ".ssh", "id_ed25519"), true},
		{filepath.Join(env.home, ".ssh", "config"), true},
		{filepath.Join(env.home, "cloud", "my-service-account-prod.json"), true},
		{filepath.Join(env.home, "cloud", "service-account.json"), true},
		{filepath.Join(env.home, "cloud", "regular.json"), false},
		{filepath.Join(env.home, ".aws", "credentials"), true},
		{filepath.Join(env.home, ".kube", "config"), true},
		{filepath.Join(env.home, ".docker", "config.json"), true},
		{filepath.Join(env.home, ".npmrc"), true},
		{filepath.Join(env.home, ".git-credentials"), true},
		{filepath.Join(env.home, ".config", "gh", "hosts.yml"), true},
		{filepath.Join(env.home, ".config", "gcloud", "application_default_credentials.json"), true},
		{filepath.Join(env.home, "vault.kdbx"), true},
		{filepath.Join(env.home, "Backups", "MyBitwardenExport.json"), true},
		{filepath.Join(env.home, "Library", "Keychains", "login.keychain-db"), true},
		{filepath.Join(env.home, "Library", "Group Containers", "2BUA8C4S2C.com.1password", "data.db"), true},
		{filepath.Join(env.home, "Library", "Safari", "Cookies.binarycookies"), true},
		{filepath.Join(env.home, "Library", "Application Support", "Google", "Chrome", "Default", "Login Data"), true},
		{filepath.Join(env.home, "Library", "Application Support", "Google", "Chrome", "Default", "Cookies"), true},
		{filepath.Join(env.home, "Library", "Application Support", "Google", "Chrome", "Local State"), true},
		{filepath.Join(env.home, "Library", "Application Support", "Firefox", "Profiles", "abc", "logins.json"), true},
		{filepath.Join(env.home, "Library", "Application Support", "Firefox", "Profiles", "abc", "key4.db"), true},
		{filepath.Join(env.home, "AppData", "Local", "Microsoft", "Credentials", "abc"), true},
		{filepath.Join(env.home, "Documents", "notes.md"), false},
		{filepath.Join(env.home, "Projects", "main.go"), false},
	}
	for _, tc := range cases {
		_, err := g.CheckPath(provider.LocalHostID, tc.path, false)
		blocked := errors.Is(err, ErrSensitivePathBlocked)
		if tc.blocked && !blocked {
			t.Errorf("%q should be blocked by the denylist, got %v", tc.path, err)
		}
		if !tc.blocked && err != nil {
			t.Errorf("%q should be allowed, got %v", tc.path, err)
		}
	}
}

func TestGuardCaseInsensitiveDenylistOnDarwinAndWindows(t *testing.T) {
	env := newTestEnv(t)
	upperSSH := filepath.Join(env.home, ".SSH", "id_rsa")
	for _, goos := range []string{"darwin", "windows"} {
		opts := env.options(localReadWriteConfig(env.home))
		opts.GOOS = goos
		g := NewGuard(opts)
		if _, err := g.CheckPath(provider.LocalHostID, upperSSH, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%s: %q err = %v, want ErrSensitivePathBlocked", goos, upperSSH, err)
		}
		if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(env.home, ".ENV"), false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%s: uppercase .ENV err = %v, want ErrSensitivePathBlocked", goos, err)
		}
	}
	// Linux stays case-sensitive, so ".SSH" is just an ordinary directory.
	if runtime.GOOS == "windows" {
		// Windows filesystems fold case regardless of the simulated GOOS value,
		// so the test's uppercase path is physically the same .ssh directory.
		t.Skip("case-sensitive filesystem assertion requires POSIX")
	}
	linuxOpts := env.options(localReadWriteConfig(env.home))
	linuxOpts.GOOS = "linux"
	upperSSHConfig := filepath.Join(env.home, ".SSH", "config")
	if err := os.MkdirAll(filepath.Dir(upperSSHConfig), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upperSSHConfig, []byte("Host *"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewGuard(linuxOpts).CheckPath(provider.LocalHostID, upperSSHConfig, false); err != nil {
		t.Fatalf("linux: uppercase .SSH should not match the lowercase denylist: %v", err)
	}
}

func TestGuardControlPlaneIsNotOverridable(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWriteConfig(env.root)
	cfg.DenylistExceptions = []string{
		env.configDir,
		filepath.Join(env.configDir, "config.toml"),
		env.dataDir,
		"*",
	}
	g := NewGuard(env.options(cfg))

	for _, p := range []string{
		filepath.Join(env.configDir, "config.toml"),
		filepath.Join(env.configDir, "mcp", "token"),
		filepath.Join(env.dataDir, "index.db"),
		env.dataDir,
	} {
		if _, err := g.CheckPath(provider.LocalHostID, p, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%q err = %v, want ErrSensitivePathBlocked", p, err)
		}
	}
}

func TestGuardDenylistExceptions(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWriteConfig(env.home)
	// Without exceptions ~/.ssh/config is blocked.
	if _, err := NewGuard(env.options(cfg)).CheckPath(provider.LocalHostID, filepath.Join(env.home, ".ssh", "config"), false); !errors.Is(err, ErrSensitivePathBlocked) {
		t.Fatalf("expected block without exception, got %v", err)
	}
	cfg.DenylistExceptions = []string{"~/.ssh/config"}
	g := NewGuard(env.options(cfg))
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(env.home, ".ssh", "config"), false); err != nil {
		t.Fatalf("exception should allow exact path: %v", err)
	}
	// The exception is path-scoped: private keys stay blocked.
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(env.home, ".ssh", "id_rsa"), false); !errors.Is(err, ErrSensitivePathBlocked) {
		t.Fatalf("exception must not widen to sibling keys, got %v", err)
	}

	// Glob exceptions work on the file basename too.
	cfg.DenylistExceptions = []string{"*.env.local"}
	g = NewGuard(env.options(cfg))
	if _, err := g.CheckPath(provider.LocalHostID, filepath.Join(env.home, "app", ".env.local"), false); err != nil {
		t.Fatalf("glob exception should allow .env.local: %v", err)
	}
}

func TestGuardRemotePaths(t *testing.T) {
	env := newTestEnv(t)
	cfg := config.MCPConfig{Enabled: true, Mode: config.MCPModeSafeWrite}
	cfg.SetHostRule(config.MCPHostRule{HostID: "ssh-prod", Permission: config.MCPHostPermRead, AllowedRoots: []string{"/srv/app"}})
	cfg.SetHostRule(config.MCPHostRule{HostID: "ssh-w", Permission: config.MCPHostPermRead, AllowedRoots: []string{`C:\data\shared`}})
	g := NewGuard(env.options(cfg))

	got, err := g.CheckPath("ssh-prod", "/srv/app/releases/../current", false)
	if err != nil {
		t.Fatalf("remote path: %v", err)
	}
	if got != "/srv/app/current" {
		t.Fatalf("remote canonical = %q", got)
	}
	if _, err := g.CheckPath("ssh-prod", "/srv/app-evil/x", false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("remote prefix escape err = %v", err)
	}
	if _, err := g.CheckPath("ssh-prod", "/etc/passwd", false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("/etc/passwd on remote err = %v", err)
	}
	// Remote credential dirs and private keys are denied even inside roots.
	for _, p := range []string{"/srv/app/.ssh/authorized_keys", "/srv/app/deploy.pem"} {
		if _, err := g.CheckPath("ssh-prod", p, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%q err = %v, want ErrSensitivePathBlocked", p, err)
		}
	}
	// Windows-ish roots normalize to POSIX for remote hosts.
	if got, err := g.CheckPath("ssh-w", `C:\data\shared\file.txt`, false); err != nil || got != "/C:/data/shared/file.txt" {
		t.Fatalf("windows-style remote path = %q, %v", got, err)
	}
}

func TestGuardFilterSearchHits(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Join(env.docs, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := localReadWriteConfig(env.docs)
	cfg.SetHostRule(config.MCPHostRule{HostID: "s3-media", Permission: config.MCPHostPermRead})
	g := NewGuard(env.options(cfg))

	hits := []search.Hit{
		{HostID: provider.LocalHostID, Path: filepath.Join(env.docs, "a.md"), Name: "a.md"},
		{HostID: provider.LocalHostID, Path: filepath.Join(env.docsEvil, "b.md"), Name: "b.md"},
		{HostID: provider.LocalHostID, Path: filepath.Join(env.home, ".ssh", "id_rsa"), Name: "id_rsa"},
		{HostID: "s3-media", Path: "/d-invoices/f-a.pdf", Name: "a.pdf"},
		{HostID: "unknown-host", Path: "/x", Name: "x"},
	}
	got := g.FilterSearchHits(hits)
	if len(got) != 2 {
		t.Fatalf("filtered hits = %+v, want 2", got)
	}
	if got[0].Name != "a.md" || got[1].Name != "a.pdf" {
		t.Fatalf("filter kept wrong hits / lost ordering: %+v", got)
	}
	if out := (*Guard)(nil).FilterSearchHits(hits); out != nil {
		t.Fatalf("nil guard must return nil, got %+v", out)
	}
	if out := g.FilterSearchHits(nil); len(out) != 0 {
		t.Fatalf("empty input = %+v", out)
	}
}

func TestGuardConfigSnapshotIsCopy(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWriteConfig(env.projects)
	cfg.DenylistExceptions = []string{"x"}
	g := NewGuard(env.options(cfg))
	snap := g.Config()
	snap.Hosts[0].AllowedRoots[0] = "/tampered"
	snap.DenylistExceptions[0] = "tampered"
	if roots := g.Config().Hosts[0].AllowedRoots; roots[0] != env.projects {
		t.Fatalf("Config() did not deep copy roots: %+v", roots)
	}
	if exc := g.Config().DenylistExceptions; exc[0] != "x" {
		t.Fatalf("Config() did not deep copy exceptions: %+v", exc)
	}
	g.UpdateConfig(config.MCPConfig{Enabled: true, Mode: "BOGUS"})
	if g.Config().Mode != config.MCPModeReadOnly {
		t.Fatal("UpdateConfig must renormalize the mode")
	}
}

func TestGuardConcurrentConfigUpdates(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWriteConfig(env.projects)))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				cfg := localReadWriteConfig(env.projects)
				cfg.Mode = []string{config.MCPModeSafeWrite, config.MCPModeReadOnly}[j%2]
				g.UpdateConfig(cfg)
				_, _ = g.CheckPath(provider.LocalHostID, env.projects, false)
				_ = g.Enabled()
				_ = g.Config()
			}
		}(i)
	}
	wg.Wait()
}

func TestSensitiveCategoriesSummary(t *testing.T) {
	env := newTestEnv(t)
	summary := NewGuard(env.options(config.MCPConfig{})).SensitiveCategoriesSummary()
	if len(summary) < 5 {
		t.Fatalf("expected several protected categories, got %+v", summary)
	}
	seen := map[string]bool{}
	for _, entry := range summary {
		if strings.TrimSpace(entry) == "" {
			t.Fatalf("empty category label in %+v", summary)
		}
		if seen[entry] {
			t.Fatalf("duplicate category label %q", entry)
		}
		seen[entry] = true
	}
	for _, want := range []string{"SSH", "Sonar", ".env"} {
		found := false
		for _, entry := range summary {
			if strings.Contains(entry, want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("summary missing %q: %+v", want, summary)
		}
	}
}

func TestS3DisplayAndInternalPathTranslation(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "HEAD" && r.URL.Path == "/bucket/base/invoices/a.pdf":
			w.Header().Set("Content-Length", "5")
			w.Header().Set("ETag", `"v1"`)
			w.WriteHeader(200)
		case r.Method == "HEAD":
			w.WriteHeader(404)
			fmt.Fprint(w, "<Error><Code>NotFound</Code></Error>")
		case r.Method == "GET" && r.URL.Path == "/bucket":
			w.Header().Set("Content-Type", "application/xml")
			if r.URL.Query().Get("prefix") == "base/invoices/" {
				io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>base/invoices/a.pdf</Key><Size>5</Size></Contents></ListBucketResult>`)
				return
			}
			io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()

	p, err := s3prov.New(ctx, s3prov.Config{
		ID: "s3-media", Name: "Media", Bucket: "bucket", Prefix: "base/",
		Region: "us-east-1", Endpoint: server.URL, Manual: true, PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "AK", SecretKey: "SK"})
	if err != nil {
		t.Fatal(err)
	}

	internalPath := "/d-invoices/f-a.pdf"
	if got := FormatDisplayPath(p, internalPath); got != "/invoices/a.pdf" {
		t.Fatalf("FormatDisplayPath = %q, want /invoices/a.pdf", got)
	}
	if got := FormatDisplayPath(nil, internalPath); got != internalPath {
		t.Fatalf("nil provider = %q", got)
	}

	got, isDir, err := ResolveS3Path(ctx, p, "/invoices")
	if err != nil || !isDir || got != "/d-invoices" {
		t.Fatalf("friendly dir = %q, %v, %v; want /d-invoices,true", got, isDir, err)
	}
	got, isDir, err = ResolveS3Path(ctx, p, "/invoices/a.pdf")
	if err != nil || isDir || got != internalPath {
		t.Fatalf("friendly file = %q, %v, %v; want %q,false", got, isDir, err, internalPath)
	}
	// Already-encoded paths pass through unchanged.
	got, isDir, err = ResolveS3Path(ctx, p, internalPath)
	if err != nil || isDir || got != internalPath {
		t.Fatalf("internal path = %q, %v, %v", got, isDir, err)
	}
	got, isDir, err = ResolveS3Path(ctx, p, "/")
	if err != nil || !isDir || got != "/" {
		t.Fatalf("root = %q, %v, %v", got, isDir, err)
	}
	if _, _, err := ResolveS3Path(ctx, p, "/invoices/missing.pdf"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing object err = %v, want os.ErrNotExist", err)
	}
	if _, _, err := ResolveS3Path(ctx, nil, "/"); err == nil {
		t.Fatal("nil provider must error")
	}
	if _, _, err := ResolveS3Path(ctx, p, "bad\x00"); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("NUL path err = %v, want ErrInvalidPath", err)
	}
}

func TestS3PathResolutionBoundedProbe(t *testing.T) {
	// Guard against accidentally issuing a full bucket scan while probing.
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.Method {
		case "HEAD":
			w.WriteHeader(404)
			fmt.Fprint(w, "<Error><Code>NotFound</Code></Error>")
		default:
			w.Header().Set("Content-Type", "application/xml")
			io.WriteString(w, `<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>`)
		}
	}))
	defer server.Close()
	p, err := s3prov.New(context.Background(), s3prov.Config{
		ID: "s3-empty", Bucket: "bucket", Region: "us-east-1",
		Endpoint: server.URL, Manual: true, PathStyle: true,
	}, &s3prov.Credentials{AccessKey: "AK", SecretKey: "SK"})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, _, err := ResolveS3Path(context.Background(), p, "/nothing-here"); err == nil {
		t.Fatal("expected not-found for empty bucket")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("resolve took %v", elapsed)
	}
	if calls > 8 {
		t.Fatalf("resolve issued %d requests, expected a bounded probe", calls)
	}
}
