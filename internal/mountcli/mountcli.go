// Package mountcli implements the sonar mount helper commands.
package mountcli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/11ucas/sonar/internal/config"
	"github.com/11ucas/sonar/internal/mountdep"
	"github.com/11ucas/sonar/internal/mountfs"
	"github.com/11ucas/sonar/internal/provider"
)

// Deps carries injectable dependencies for tests.
type Deps struct {
	LoadConfig  func() (*config.Config, error)
	NewResolver ResolverFactory
	Platform    Platform
	Detect      func(context.Context) mountdep.Status
	StateDir    string
	Stdout      io.Writer
	Stderr      io.Writer
	Now         func() time.Time
	PID         func() int
	Rand        io.Reader
}

// DefaultDeps returns production dependencies.
func DefaultDeps() Deps {
	return Deps{
		LoadConfig:  config.Load,
		NewResolver: newEngineResolver,
		Platform:    platformForOS(),
		Detect:      mountdep.Detect,
		StateDir:    filepath.Join(config.DataDir(), "mounts"),
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Now:         time.Now,
		PID:         os.Getpid,
		Rand:        rand.Reader,
	}
}

func fillDeps(d Deps) Deps {
	def := DefaultDeps()
	if d.LoadConfig == nil {
		d.LoadConfig = def.LoadConfig
	}
	if d.NewResolver == nil {
		d.NewResolver = def.NewResolver
	}
	if d.Platform == nil {
		d.Platform = def.Platform
	}
	if d.Detect == nil {
		d.Detect = def.Detect
	}
	if d.StateDir == "" {
		d.StateDir = def.StateDir
	}
	if d.Stdout == nil {
		d.Stdout = def.Stdout
	}
	if d.Stderr == nil {
		d.Stderr = def.Stderr
	}
	if d.Now == nil {
		d.Now = def.Now
	}
	if d.PID == nil {
		d.PID = def.PID
	}
	if d.Rand == nil {
		d.Rand = def.Rand
	}
	return d
}

// Main runs the helper with signal-aware cancellation.
func Main(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), terminationSignals()...)
	defer stop()
	return RunContext(ctx, args, DefaultDeps())
}

// RunContext executes a mount helper command and returns a process exit code.
func RunContext(ctx context.Context, args []string, deps Deps) int {
	deps = fillDeps(deps)
	if ctx == nil {
		ctx = context.Background()
	}
	if len(args) == 0 {
		fmt.Fprintln(deps.Stderr, usageText())
		return 2
	}
	switch args[0] {
	case "mount":
		if len(args) > 1 {
			switch args[1] {
			case "list":
				if err := runList(args[2:], deps); err != nil {
					fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
					return 1
				}
				return 0
			case "doctor":
				code, err := runDoctor(ctx, args[2:], deps)
				if err != nil {
					fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
					if code == 0 {
						code = 2
					}
				}
				return code
			case "unmount":
				if err := runUnmount(ctx, args[2:], deps); err != nil {
					fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
					return 1
				}
				return 0
			case "help", "-h", "--help":
				fmt.Fprintln(deps.Stdout, usageText())
				return 0
			}
		}
		if err := runMount(ctx, args[1:], deps); err != nil {
			fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
			return 1
		}
		return 0
	case "unmount":
		if err := runUnmount(ctx, args[1:], deps); err != nil {
			fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
			return 1
		}
		return 0
	case "list":
		if err := runList(args[1:], deps); err != nil {
			fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
			return 1
		}
		return 0
	case "doctor":
		code, err := runDoctor(ctx, args[1:], deps)
		if err != nil {
			fmt.Fprintf(deps.Stderr, "sonar mount: %v\n", err)
			if code == 0 {
				code = 2
			}
		}
		return code
	case "help", "-h", "--help":
		fmt.Fprintln(deps.Stdout, usageText())
		return 0
	default:
		fmt.Fprintf(deps.Stderr, "sonar mount: unknown command %q\n%s\n", args[0], usageText())
		return 2
	}
}

func usageText() string {
	return `Usage:
  sonar mount [--read-only] <device[:subpath]> <mountpoint>   Mount an S3 or Sonar Connect device (read-write when supported)
  sonar unmount [--force] <mountpoint>          Unmount a Sonar mount
  sonar mount list [--json]                     List active Sonar mounts
  sonar mount doctor                            Check native mount prerequisites

Disk mounting is disabled by default. Enable it in Settings → Mount first.`
}

func newSessionToken(r io.Reader) (string, error) {
	if r == nil {
		r = rand.Reader
	}
	buf := make([]byte, 32)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func mountStagingDir(hostID provider.HostID, subpath string) string {
	sum := sha256.Sum256([]byte(string(hostID) + "\x00" + subpath))
	return filepath.Join(config.DataDir(), "mount-staging", hex.EncodeToString(sum[:8]))
}

func runMount(ctx context.Context, args []string, deps Deps) error {
	flags := flag.NewFlagSet("mount", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	readOnly := flags.Bool("read-only", false, "force a read-only mount")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 2 {
		return errors.New("usage: mount [--read-only] <device[:subpath]> <mountpoint>")
	}
	spec, mountpointArg := flags.Arg(0), flags.Arg(1)
	mountpoint, err := canonicalMountpoint(mountpointArg)
	if err != nil {
		return err
	}
	if filepath.Dir(mountpoint) == mountpoint {
		return errors.New("refusing to mount over the filesystem root")
	}
	info, err := os.Stat(mountpoint)
	if err != nil {
		return fmt.Errorf("mountpoint %s: %w", mountpoint, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("mountpoint %s is not a directory", mountpoint)
	}
	hostQuery, subpath, err := parseDeviceSpec(spec)
	if err != nil {
		return err
	}
	cfg, err := deps.LoadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if cfg == nil || !cfg.Mount.Enabled {
		return errors.New("disk mounting is disabled; enable it in Settings → Mount")
	}
	if _, err := LoadState(deps.StateDir, mountpoint); err == nil {
		return fmt.Errorf("%s is already mounted by Sonar", mountpoint)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("check existing mount state: %w", err)
	}
	resolver, err := deps.NewResolver(ctx, cfg)
	if err != nil {
		return fmt.Errorf("open devices: %w", err)
	}
	defer resolver.Close()
	host, err := resolver.Resolve(ctx, hostQuery)
	if err != nil {
		return err
	}
	if host.Provider == nil {
		return fmt.Errorf("device %q has no provider", host.Name)
	}
	onlineCtx := ctx
	cancelOnline := func() {}
	if _, ok := ctx.Deadline(); !ok {
		onlineCtx, cancelOnline = context.WithTimeout(ctx, 10*time.Second)
	}
	err = provider.EnsureOnline(onlineCtx, host.Provider)
	cancelOnline()
	if err != nil {
		return fmt.Errorf("device %q is unavailable: %w", host.Name, err)
	}
	mountOpts := mountfs.Options{Provider: host.Provider, Root: subpath, Config: mountfs.DefaultConfig(), ReadOnly: *readOnly}
	if !*readOnly && host.Provider.Capabilities().Writable {
		mountOpts.StagingDir = mountStagingDir(host.ID, subpath)
	}
	fs, err := mountfs.New(mountOpts)
	if err != nil {
		return err
	}
	defer fs.Close()
	token, err := newSessionToken(deps.Rand)
	if err != nil {
		return fmt.Errorf("create session token: %w", err)
	}
	state := MountState{
		Version:    mountStateVersion,
		Mountpoint: mountpoint,
		Device:     hostQuery,
		HostID:     string(host.ID),
		Root:       subpath,
		PID:        deps.PID(),
		Token:      token,
		StartedAt:  deps.Now().UTC(),
	}
	if err := SaveState(deps.StateDir, &state); err != nil {
		return fmt.Errorf("save mount state: %w", err)
	}
	cleanupState := true
	defer func() {
		if cleanupState {
			_ = RemoveState(deps.StateDir, mountpoint)
		}
	}()
	cleanupState = false
	req := MountRequest{
		FS:         fs,
		Mountpoint: mountpoint,
		Device:     host.Name,
		HostID:     string(host.ID),
		Subpath:    subpath,
		Token:      token,
		OnMounted: func() {
			fmt.Fprintf(deps.Stdout, "Mounted %s at %s\n", host.Name, mountpoint)
		},
	}
	err = deps.Platform.Mount(ctx, req)
	cleanupState = true
	if err != nil && ctx.Err() != nil && errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func runUnmount(ctx context.Context, args []string, deps Deps) error {
	fs := flag.NewFlagSet("unmount", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force", false, "force unmount")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("usage: unmount [--force] <mountpoint>")
	}
	mountpoint, err := canonicalMountpoint(fs.Arg(0))
	if err != nil {
		return err
	}
	state, err := LoadState(deps.StateDir, mountpoint)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s is not a Sonar mount", mountpoint)
		}
		return err
	}
	req := UnmountRequest{Mountpoint: mountpoint, PID: state.PID, Force: *force}
	if err := deps.Platform.Unmount(ctx, req); err != nil {
		return err
	}
	if err := RemoveState(deps.StateDir, mountpoint); err != nil {
		return err
	}
	fmt.Fprintf(deps.Stdout, "Unmounted %s\n", mountpoint)
	return nil
}

// UnmountAll unmounts every active Sonar mount recorded in the user state
// directory and removes their state records.
func UnmountAll(ctx context.Context, deps Deps) error {
	deps = fillDeps(deps)
	states, err := ListStates(deps.StateDir)
	if err != nil {
		return err
	}
	var errs []error
	for _, st := range states {
		if err := deps.Platform.Unmount(ctx, UnmountRequest{Mountpoint: st.Mountpoint, PID: st.PID}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", st.Mountpoint, err))
			continue
		}
		if err := RemoveState(deps.StateDir, st.Mountpoint); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func runList(args []string, deps Deps) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: mount list [--json]")
	}
	states, err := ListStates(deps.StateDir)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(deps.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(states)
	}
	if len(states) == 0 {
		fmt.Fprintln(deps.Stdout, "No active mounts.")
		return nil
	}
	tw := tabwriter.NewWriter(deps.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "MOUNTPOINT\tDEVICE\tPID\tSTARTED")
	for _, st := range states {
		fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", st.Mountpoint, st.Device, st.PID, st.StartedAt.Format(time.RFC3339))
	}
	return tw.Flush()
}

func runDoctor(ctx context.Context, args []string, deps Deps) (int, error) {
	if len(args) != 0 {
		return 2, errors.New("usage: mount doctor")
	}
	status := deps.Detect(ctx)
	yesNo := func(v bool) string {
		if v {
			return "yes"
		}
		return "no"
	}
	fmt.Fprintf(deps.Stdout, "platform: %s\n", status.Platform)
	fmt.Fprintf(deps.Stdout, "component: %s\n", status.Component)
	fmt.Fprintf(deps.Stdout, "supported: %s\n", yesNo(status.Supported))
	fmt.Fprintf(deps.Stdout, "ready: %s\n", yesNo(status.Ready))
	if status.Version != "" {
		fmt.Fprintf(deps.Stdout, "version: %s\n", status.Version)
	}
	if status.Detail != "" {
		fmt.Fprintf(deps.Stdout, "detail: %s\n", status.Detail)
	}
	if status.Action != "" {
		fmt.Fprintf(deps.Stdout, "action: %s\n", actionText(status.Action))
	}
	if status.InstallURL != "" {
		fmt.Fprintf(deps.Stdout, "install_url: %s\n", status.InstallURL)
	}
	if status.Ready {
		return 0, nil
	}
	if !status.Supported {
		return 1, nil
	}
	return 1, nil
}

func actionText(action string) string {
	return strings.TrimSpace(action)
}
