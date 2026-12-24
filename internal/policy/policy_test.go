package policy

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/11ucas/sonar/internal/config"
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
	if err := os.WriteFile(filepath.Join(env.home, ".ssh", "id_rsa"), []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	return env
}

func (e testEnv) options(cfg config.PolicyConfig) GuardOptions {
	return GuardOptions{
		Config:    cfg,
		HomeDir:   e.home,
		ConfigDir: e.configDir,
		DataDir:   e.dataDir,
		GOOS:      "darwin",
	}
}

func localReadWritePolicy(roots ...string) config.PolicyConfig {
	cfg := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeSafeWrite}
	cfg.SetHostRule(config.PolicyHostRule{
		HostID:       "local",
		Permission:   config.PolicyHostPermReadWrite,
		AllowedRoots: roots,
	})
	return cfg
}

func execPolicy(hosts ...string) config.PolicyConfig {
	cfg := config.PolicyConfig{
		Enabled: true,
		Mode:    config.PolicyModeReadOnly,
		Exec: config.ExecConfig{
			Enabled:       true,
			DangerousMode: config.ExecDangerousBlock,
		},
	}
	for _, host := range hosts {
		cfg.SetHostRule(config.PolicyHostRule{HostID: host, Permission: config.PolicyHostPermExec})
	}
	return cfg
}

func TestGuardDefaultsDenyEverything(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(GuardOptions{HomeDir: env.home, ConfigDir: env.configDir, DataDir: env.dataDir, GOOS: "darwin"})
	if g.Enabled() {
		t.Fatal("guard must default disabled")
	}
	if cfg := g.Config(); cfg.Mode != config.PolicyModeReadOnly || cfg.Exec.Enabled || cfg.Exec.DangerousMode != config.ExecDangerousBlock {
		t.Fatalf("unsafe defaults: %+v", cfg)
	}
	if perm, roots := g.HostPermission("local"); perm != config.PolicyHostPermDeny || roots != nil {
		t.Fatalf("unconfigured host = %q %v, want deny", perm, roots)
	}
	if _, err := g.CheckPath("local", env.projects, false); !errors.Is(err, ErrDisabled) {
		t.Fatalf("CheckPath err = %v, want ErrDisabled", err)
	}
	if err := g.CheckCommand("local", "echo hi"); !errors.Is(err, ErrExecDisabled) {
		t.Fatalf("CheckCommand err = %v, want ErrExecDisabled", err)
	}
}

func TestGuardCheckHostPermissionsAndModes(t *testing.T) {
	env := newTestEnv(t)

	readOnly := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeReadOnly}
	readOnly.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermRead, AllowedRoots: []string{env.projects}})
	readOnly.SetHostRule(config.PolicyHostRule{HostID: "denied", Permission: config.PolicyHostPermDeny})
	readOnly.SetHostRule(config.PolicyHostRule{HostID: "exec-only", Permission: config.PolicyHostPermExec})
	g := NewGuard(env.options(readOnly))

	if err := g.CheckHost("local", false); err != nil {
		t.Fatalf("read on read host: %v", err)
	}
	if err := g.CheckHost("local", true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("write err = %v, want ErrWriteNotAllowed", err)
	}
	if err := g.CheckHost("nope", false); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("unknown host err = %v, want ErrHostNotAllowed", err)
	}
	if err := g.CheckHost("denied", false); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("denied host err = %v, want ErrHostNotAllowed", err)
	}
	if err := g.CheckHost("exec-only", false); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("exec host must not grant file access, got %v", err)
	}

	safeWriteReadOnlyHost := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeSafeWrite}
	safeWriteReadOnlyHost.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermRead, AllowedRoots: []string{env.projects}})
	g.UpdateConfig(safeWriteReadOnlyHost)
	if err := g.CheckHost("local", true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("read-only host in safe_write err = %v, want ErrWriteNotAllowed", err)
	}

	readWriteInReadOnly := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeReadOnly}
	readWriteInReadOnly.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermReadWrite, AllowedRoots: []string{env.projects}})
	g.UpdateConfig(readWriteInReadOnly)
	if err := g.CheckHost("local", true); !errors.Is(err, ErrWriteNotAllowed) {
		t.Fatalf("read_write host in read_only err = %v, want ErrWriteNotAllowed", err)
	}
	if err := g.CheckHost("local", false); err != nil {
		t.Fatalf("read on read_write host: %v", err)
	}

	g.UpdateConfig(config.PolicyConfig{Enabled: false})
	if err := g.CheckHost("local", false); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled err = %v, want ErrDisabled", err)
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
	g := NewGuard(env.options(localReadWritePolicy(env.docs)))

	for _, ok := range []string{env.docs, filepath.Join(env.docs, "a.txt"), env.docs + "/"} {
		if got, err := g.CheckPath("local", ok, true); err != nil {
			t.Fatalf("CheckPath(%q) = %q, %v", ok, got, err)
		}
	}
	if _, err := g.CheckPath("local", filepath.Join(env.docsEvil, "b.txt"), false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("sibling prefix escape err = %v, want ErrPathNotAllowed", err)
	}
	if _, err := g.CheckPath("local", filepath.Join(env.docs, "..", filepath.Base(env.docsEvil), "b.txt"), false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("dotdot escape err = %v, want ErrPathNotAllowed", err)
	}
	// Not-yet-created write target inside roots is allowed.
	if _, err := g.CheckPath("local", filepath.Join(env.docs, "new", "deep", "file.txt"), true); err != nil {
		t.Fatalf("future target err = %v", err)
	}
}

func TestGuardLocalEmptyRootsDenyByDefault(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWritePolicy()
	g := NewGuard(env.options(cfg))
	if _, err := g.CheckPath("local", env.home, false); !errors.Is(err, ErrPathNotAllowed) {
		t.Fatalf("local without roots err = %v, want ErrPathNotAllowed", err)
	}
}

func TestGuardInvalidPaths(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWritePolicy(env.docs)))
	for _, raw := range []string{"", "   ", "a\x00b"} {
		if _, err := g.CheckPath("local", raw, false); !errors.Is(err, ErrInvalidPath) {
			t.Errorf("CheckPath(%q) err = %v, want ErrInvalidPath", raw, err)
		}
	}
}

func TestGuardSymlinkEscapeIntoSSH(t *testing.T) {
	env := newTestEnv(t)
	link := filepath.Join(env.docs, "escape")
	if err := os.Symlink(filepath.Join(env.home, ".ssh"), link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	g := NewGuard(env.options(localReadWritePolicy(env.docs)))
	if _, err := g.CheckPath("local", filepath.Join(link, "id_rsa"), false); !errors.Is(err, ErrSensitivePathBlocked) {
		t.Fatalf("symlink into .ssh err = %v, want ErrSensitivePathBlocked", err)
	}
	dangling := filepath.Join(env.docs, "dangling")
	if err := os.Symlink(filepath.Join(env.home, ".ssh", "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := g.CheckPath("local", dangling, true); err == nil {
		t.Fatal("dangling symlink must not be accepted")
	}
}

func TestGuardSecretFilesDenylist(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWritePolicy(env.home)))
	blocked := []string{
		filepath.Join(env.home, ".ssh", "id_rsa"),
		filepath.Join(env.home, ".aws", "credentials"),
		filepath.Join(env.home, ".config", "gcloud", "application_default_credentials.json"),
		filepath.Join(env.home, ".npmrc"),
		filepath.Join(env.home, "Library", "Keychains", "login.keychain-db"),
		filepath.Join(env.home, "Library", "Safari", "Cookies.browser"),
		filepath.Join(env.home, "Library", "Application Support", "Google", "Chrome", "Default", "Login Data"),
		filepath.Join(env.home, "project", ".env"),
		filepath.Join(env.home, "project", ".env.local"),
		filepath.Join(env.home, "project", "server.pem"),
		filepath.Join(env.home, "project", "id_ed25519"),
		filepath.Join(env.home, "project", "service-account-prod.json"),
	}
	for _, p := range blocked {
		if _, err := g.CheckPath("local", p, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%q err = %v, want ErrSensitivePathBlocked", p, err)
		}
	}
	allowed := []string{
		filepath.Join(env.home, "project", ".env.example"),
		filepath.Join(env.home, "project", ".env.sample"),
		filepath.Join(env.home, "project", ".env.template"),
		filepath.Join(env.home, "project", "README.md"),
	}
	for _, p := range allowed {
		if _, err := g.CheckPath("local", p, false); err != nil {
			t.Errorf("%q err = %v, want allowed", p, err)
		}
	}
	// System-directory paths are platform-specific: on Windows a leading "/"
	// is drive-relative and canonicalizes under the home directory, so assert
	// the actual system roots for the host OS here.
	var systemPaths []string
	if runtime.GOOS == "windows" {
		systemRoot := os.Getenv("SystemRoot")
		if systemRoot == "" {
			systemRoot = `C:\Windows`
		}
		systemPaths = []string{
			filepath.Join(systemRoot, "System32", "drivers", "etc", "hosts"),
			filepath.Join(systemRoot, "win.ini"),
			`C:\Program Files\Common Files\x`,
			`C:\Program Files (x86)\Common Files\x`,
		}
	} else {
		systemPaths = []string{"/etc/passwd", "/usr/bin/env", "/System/Library/x", "/bin/sh"}
	}
	for _, root := range systemPaths {
		if _, err := g.CheckPath("local", root, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("system path %q err = %v, want ErrSensitivePathBlocked", root, err)
		}
	}
}

// TestSensitiveSystemDirsPlatformIndependent exercises the denylist matching
// for both Unix and Windows system roots on every host OS, independent of
// filepath semantics.
func TestSensitiveSystemDirsPlatformIndependent(t *testing.T) {
	env := newTestEnv(t)
	cases := []struct {
		name string
		goos string
		path string
	}{
		{"darwin etc", "darwin", "/etc/passwd"},
		{"darwin system", "darwin", "/System/Library/CoreServices"},
		{"linux usr", "linux", "/usr/bin/env"},
		{"linux bin", "linux", "/bin/sh"},
		{"windows dir", "windows", `C:\Windows\System32\cmd.exe`},
		{"windows dir lower", "windows", `c:\windows\system32\cmd.exe`},
		{"windows program files", "windows", `C:\Program Files\App\x.exe`},
		{"windows program files x86", "windows", `C:\Program Files (x86)\App\x.exe`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGuard(GuardOptions{
				Config: localReadWritePolicy(env.home), HomeDir: env.home,
				ConfigDir: env.configDir, DataDir: env.dataDir, GOOS: tc.goos,
			})
			category, blocked := g.matchSensitive(tc.path, true)
			if !blocked || category != categorySystemDirs {
				t.Fatalf("matchSensitive(%q) = %q, %v; want %q, true", tc.path, category, blocked, categorySystemDirs)
			}
		})
	}
}

func TestGuardCaseInsensitiveDenylistOnDarwinAndWindows(t *testing.T) {
	env := newTestEnv(t)
	for _, goos := range []string{"darwin", "windows"} {
		cfg := localReadWritePolicy(env.home)
		g := NewGuard(GuardOptions{Config: cfg, HomeDir: env.home, ConfigDir: env.configDir, DataDir: env.dataDir, GOOS: goos})
		if _, err := g.CheckPath("local", filepath.Join(env.home, ".SSH", "ID_RSA"), false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%s .SSH err = %v", goos, err)
		}
		if _, err := g.CheckPath("local", filepath.Join(env.home, "PROJECT", ".ENV"), false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%s .ENV err = %v", goos, err)
		}
	}
	cfg := localReadWritePolicy(env.home)
	g := NewGuard(GuardOptions{Config: cfg, HomeDir: env.home, ConfigDir: env.configDir, DataDir: env.dataDir, GOOS: "linux"})
	if _, err := g.CheckPath("local", filepath.Join(env.home, "project", ".ENV"), false); err != nil {
		t.Fatalf("case-sensitive linux root should allow .ENV, got %v", err)
	}
}

func TestGuardControlPlaneIsNotOverridable(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWritePolicy(env.home)
	cfg.DenylistExceptions = []string{env.configDir, env.dataDir, filepath.Join(env.configDir, "*")}
	g := NewGuard(env.options(cfg))
	for _, p := range []string{
		filepath.Join(env.configDir, "config.toml"),
		filepath.Join(env.dataDir, "index.db"),
	} {
		if _, err := g.CheckPath("local", p, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("control plane %q err = %v, want ErrSensitivePathBlocked", p, err)
		}
	}
}

func TestGuardDenylistExceptions(t *testing.T) {
	env := newTestEnv(t)
	if err := os.WriteFile(filepath.Join(env.home, ".ssh", "config"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := localReadWritePolicy(env.home)
	cfg.DenylistExceptions = []string{"~/.ssh/config", filepath.Join(env.home, "project", "*.pem")}
	g := NewGuard(env.options(cfg))
	if _, err := g.CheckPath("local", filepath.Join(env.home, ".ssh", "config"), false); err != nil {
		t.Fatalf("explicit exception rejected: %v", err)
	}
	if _, err := g.CheckPath("local", filepath.Join(env.home, ".ssh", "id_rsa"), false); !errors.Is(err, ErrSensitivePathBlocked) {
		t.Fatalf("non-excepted ssh key err = %v", err)
	}
	if _, err := g.CheckPath("local", filepath.Join(env.home, "project", "public.pem"), false); err != nil {
		t.Fatalf("glob exception rejected: %v", err)
	}
}

func TestGuardRemotePaths(t *testing.T) {
	env := newTestEnv(t)
	cfg := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeSafeWrite}
	cfg.SetHostRule(config.PolicyHostRule{HostID: "ssh-prod", Permission: config.PolicyHostPermRead, AllowedRoots: []string{"/srv/app"}})
	cfg.SetHostRule(config.PolicyHostRule{HostID: "ssh-w", Permission: config.PolicyHostPermRead, AllowedRoots: []string{`C:\data\shared`}})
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
	for _, p := range []string{"/srv/app/.ssh/authorized_keys", "/srv/app/deploy.pem"} {
		if _, err := g.CheckPath("ssh-prod", p, false); !errors.Is(err, ErrSensitivePathBlocked) {
			t.Errorf("%q err = %v, want ErrSensitivePathBlocked", p, err)
		}
	}
	if got, err := g.CheckPath("ssh-w", `C:\data\shared\file.txt`, false); err != nil || got != "/C:/data/shared/file.txt" {
		t.Fatalf("windows-style remote path = %q, %v", got, err)
	}
}

func TestGuardFilterPathsPreservesOrder(t *testing.T) {
	env := newTestEnv(t)
	if err := os.MkdirAll(filepath.Join(env.docs, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := localReadWritePolicy(env.docs)
	g := NewGuard(env.options(cfg))
	paths := []string{
		filepath.Join(env.docs, "a.md"),
		filepath.Join(env.docsEvil, "b.md"),
		filepath.Join(env.home, ".ssh", "id_rsa"),
		filepath.Join(env.docs, "sub", "c.md"),
	}
	got := g.FilterPaths("local", paths)
	want := []string{paths[0], paths[3]}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterPaths = %#v, want %#v", got, want)
	}
	if out := (*Guard)(nil).FilterPaths("local", paths); out != nil {
		t.Fatalf("nil guard must return nil, got %#v", out)
	}
}

func TestGuardConfigSnapshotIsCopy(t *testing.T) {
	env := newTestEnv(t)
	cfg := localReadWritePolicy(env.projects)
	cfg.DenylistExceptions = []string{"x"}
	cfg.Exec.AllowedCommands = []string{"git"}
	g := NewGuard(env.options(cfg))
	snap := g.Config()
	snap.Hosts[0].AllowedRoots[0] = "/tampered"
	snap.DenylistExceptions[0] = "tampered"
	snap.Exec.AllowedCommands[0] = "tampered"
	current := g.Config()
	if current.Hosts[0].AllowedRoots[0] != env.projects || current.DenylistExceptions[0] != "x" || current.Exec.AllowedCommands[0] != "git" {
		t.Fatalf("Config() did not deep copy: %+v", current)
	}
	g.UpdateConfig(config.PolicyConfig{Enabled: true, Mode: "BOGUS"})
	if g.Config().Mode != config.PolicyModeReadOnly {
		t.Fatal("UpdateConfig must renormalize the mode")
	}
}

func TestGuardConcurrentConfigUpdates(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(localReadWritePolicy(env.projects)))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				cfg := localReadWritePolicy(env.projects)
				cfg.Mode = []string{config.PolicyModeSafeWrite, config.PolicyModeReadOnly}[j%2]
				g.UpdateConfig(cfg)
				_, _ = g.CheckPath("local", env.projects, false)
				_ = g.Enabled()
				_ = g.Config()
			}
		}(i)
	}
	wg.Wait()
}

func TestSensitiveCategoriesSummary(t *testing.T) {
	summary := SensitiveCategoriesSummary()
	if len(summary) < 5 {
		t.Fatalf("expected several protected categories, got %+v", summary)
	}
	seen := map[string]bool{}
	for _, entry := range summary {
		if strings.TrimSpace(entry) == "" || seen[entry] {
			t.Fatalf("invalid or duplicate category label %q in %+v", entry, summary)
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

func TestCommandGuardRequiresEnabledExecPermission(t *testing.T) {
	env := newTestEnv(t)

	disabled := config.PolicyConfig{Enabled: true}
	disabled.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermExec})
	g := NewGuard(env.options(disabled))
	if err := g.CheckCommand("local", "ls"); !errors.Is(err, ErrExecDisabled) {
		t.Fatalf("disabled exec err = %v, want ErrExecDisabled", err)
	}

	cfg := execPolicy("local")
	g.UpdateConfig(cfg)
	if err := g.CheckCommand("local", "ls"); err != nil {
		t.Fatalf("allowed ls: %v", err)
	}
	if err := g.CheckCommand("other", "ls"); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("unknown exec host err = %v, want ErrHostNotAllowed", err)
	}

	// read_write file permission does not imply exec.
	rw := config.PolicyConfig{Enabled: true, Mode: config.PolicyModeSafeWrite, Exec: config.ExecConfig{Enabled: true}}
	rw.SetHostRule(config.PolicyHostRule{HostID: "local", Permission: config.PolicyHostPermReadWrite, AllowedRoots: []string{env.projects}})
	g.UpdateConfig(rw)
	if err := g.CheckCommand("local", "ls"); !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("read_write host exec err = %v, want ErrHostNotAllowed", err)
	}
}

func TestCommandGuardAllowlistAndDeniedPatterns(t *testing.T) {
	env := newTestEnv(t)
	cfg := execPolicy("local")
	cfg.Exec.AllowedCommands = []string{"git", "go", "echo", "ls"}
	g := NewGuard(env.options(cfg))
	for _, cmd := range []string{"git status", "go test ./...", "echo ok && ls -la", "git -C repo log"} {
		if err := g.CheckCommand("local", cmd); err != nil {
			t.Errorf("allowed %q: %v", cmd, err)
		}
	}
	for _, cmd := range []string{"cat /etc/passwd", "echo ok && curl example.com", "rm file"} {
		if err := g.CheckCommand("local", cmd); !errors.Is(err, ErrCommandNotAllowed) {
			t.Errorf("disallowed %q err = %v, want ErrCommandNotAllowed", cmd, err)
		}
	}

	cfg.Exec.AllowedCommands = []string{"*"}
	cfg.Exec.DeniedPatterns = []string{"curl", "wget *"}
	g.UpdateConfig(cfg)
	if err := g.CheckCommand("local", "curl https://example.com"); !errors.Is(err, ErrCommandNotAllowed) {
		t.Fatalf("custom denied curl err = %v", err)
	}
	if err := g.CheckCommand("local", "wget -O x https://example.com"); !errors.Is(err, ErrCommandNotAllowed) {
		t.Fatalf("custom denied wget err = %v", err)
	}
	if err := g.CheckCommand("local", "git status"); err != nil {
		t.Fatalf("wildcard allow git: %v", err)
	}
}

func TestCommandGuardDangerousBlocked(t *testing.T) {
	env := newTestEnv(t)
	cfg := execPolicy("local")
	cfg.Exec.AllowedCommands = []string{"*"}
	g := NewGuard(env.options(cfg))
	dangerous := []string{
		"rm -rf /tmp/x",
		"rm -fr ./build",
		"rm -r ./dir",
		"rm --recursive ./dir",
		"dd if=/dev/zero of=/dev/sda",
		"mkfs.ext4 /dev/sdb1",
		"shutdown -h now",
		"reboot",
		"sudo rm /etc/hosts",
		"chmod -R 777 /tmp/x",
		"git reset --hard HEAD~1",
		"git clean -fd",
		"echo ok && rm -rf ./tmp",
		"sh -c 'rm -rf /tmp/x'",
		"FOO=1 rm -rf /tmp/x",
		"powershell -Command 'Remove-Item -Recurse -Force C:\\tmp'",
		"cmd /c \"del /s /q C:\\tmp\"",
		"Remove-Item -Recurse -Force C:\\tmp",
	}
	for _, cmd := range dangerous {
		verdict, err := g.EvaluateCommand("local", cmd)
		if !errors.Is(err, ErrDangerousCommand) {
			t.Errorf("EvaluateCommand(%q) err = %v, want ErrDangerousCommand (verdict %+v)", cmd, err, verdict)
		}
		if verdict.Allowed || verdict.NeedsConfirmation || verdict.Category == "" || verdict.Reason == "" {
			t.Errorf("EvaluateCommand(%q) verdict = %+v", cmd, verdict)
		}
		if err := g.CheckCommand("local", cmd); !errors.Is(err, ErrDangerousCommand) {
			t.Errorf("CheckCommand(%q) err = %v, want ErrDangerousCommand", cmd, err)
		}
	}
	// Non-recursive deletion and ordinary commands stay allowed.
	for _, cmd := range []string{"rm file.txt", "rm -f file.txt", "git status", "ls -la"} {
		if err := g.CheckCommand("local", cmd); err != nil {
			t.Errorf("safe command %q rejected: %v", cmd, err)
		}
	}
}

func TestCommandGuardDangerousConfirmMode(t *testing.T) {
	env := newTestEnv(t)
	cfg := execPolicy("local")
	cfg.Exec.AllowedCommands = []string{"*"}
	cfg.Exec.DangerousMode = config.ExecDangerousConfirm
	g := NewGuard(env.options(cfg))

	verdict, err := g.EvaluateCommand("local", "rm -rf ./tmp")
	if err != nil {
		t.Fatalf("confirm verdict returned err: %v", err)
	}
	if verdict.Allowed || !verdict.NeedsConfirmation || verdict.Category != "destructive_delete" || verdict.Reason == "" {
		t.Fatalf("unexpected confirm verdict: %+v", verdict)
	}
	if err := g.CheckCommand("local", "rm -rf ./tmp"); !errors.Is(err, ErrCommandNeedsConfirm) {
		t.Fatalf("CheckCommand confirm err = %v, want ErrCommandNeedsConfirm", err)
	}
	if err := g.CheckCommand("local", "ls"); err != nil {
		t.Fatalf("non-dangerous command: %v", err)
	}
}

func TestCommandGuardInvalidInput(t *testing.T) {
	env := newTestEnv(t)
	g := NewGuard(env.options(execPolicy("local")))
	cfg := g.Config()
	cfg.Exec.AllowedCommands = []string{"*"}
	g.UpdateConfig(cfg)
	for _, cmd := range []string{"", "   ", "ls \"unterminated", "ls 'unterminated", "ls a\\"} {
		if err := g.CheckCommand("local", cmd); !errors.Is(err, ErrInvalidCommand) {
			t.Errorf("CheckCommand(%q) err = %v, want ErrInvalidCommand", cmd, err)
		}
	}
}
