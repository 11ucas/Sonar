package fileops

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/config"
)

// ErrConfiguredAppNotFound indicates a user-configured default application is missing or invalid.
var ErrConfiguredAppNotFound = errors.New("configured application not found")

type appLaunchEnv struct {
	goos     string
	homeDir  string
	envFn    func(string) string
	statFn   func(string) (os.FileInfo, error)
	lookPath func(string) (string, error)
	runCmd   func(name string, args ...string) error
	startCmd func(name string, args ...string) error
}

func defaultAppLaunchEnv() appLaunchEnv {
	home, _ := os.UserHomeDir()
	return appLaunchEnv{
		goos:     runtime.GOOS,
		homeDir:  home,
		envFn:    os.Getenv,
		statFn:   os.Stat,
		lookPath: exec.LookPath,
		runCmd: func(name string, args ...string) error {
			return exec.Command(name, args...).Run()
		},
		startCmd: func(name string, args ...string) error {
			return exec.Command(name, args...).Start()
		},
	}
}

func (e appLaunchEnv) pathExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	_, err := e.statFn(p)
	return err == nil
}

// OpenTargetWithApp opens a local file path or URL using the specified configured application.
func OpenTargetWithApp(target string, app config.DefaultAppConfig) error {
	return openTargetWithApp(target, app, defaultAppLaunchEnv())
}

func openTargetWithApp(target string, app config.DefaultAppConfig, env appLaunchEnv) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return errors.New("empty open target")
	}
	if !app.IsConfigured() {
		return ErrConfiguredAppNotFound
	}
	appPath := strings.TrimSpace(app.Path)
	appID := strings.TrimSpace(app.ID)

	switch env.goos {
	case "darwin":
		if appPath != "" {
			if !env.pathExists(appPath) {
				return ErrConfiguredAppNotFound
			}
			if err := env.runCmd("open", "-a", appPath, target); err != nil {
				return fmt.Errorf("%w: %v", ErrConfiguredAppNotFound, err)
			}
			return nil
		}
		if appID != "" {
			if err := env.runCmd("open", "-b", appID, target); err != nil {
				return fmt.Errorf("%w: %v", ErrConfiguredAppNotFound, err)
			}
			return nil
		}
		return ErrConfiguredAppNotFound

	case "linux":
		if appPath != "" {
			if strings.HasSuffix(strings.ToLower(appPath), ".desktop") {
				if !env.pathExists(appPath) {
					return ErrConfiguredAppNotFound
				}
				if gio, err := env.lookPath("gio"); err == nil {
					return env.startCmd(gio, "launch", appPath, target)
				}
				if appID != "" {
					if gtkLaunch, err := env.lookPath("gtk-launch"); err == nil {
						return env.startCmd(gtkLaunch, appID, target)
					}
				}
				return errors.New("neither gio nor gtk-launch is available to launch desktop entry")
			}
			execPath := appPath
			if !env.pathExists(execPath) {
				resolved, err := env.lookPath(execPath)
				if err != nil {
					return ErrConfiguredAppNotFound
				}
				execPath = resolved
			}
			return env.startCmd(execPath, target)
		}
		if appID != "" {
			if gtkLaunch, err := env.lookPath("gtk-launch"); err == nil {
				return env.startCmd(gtkLaunch, appID, target)
			}
		}
		return ErrConfiguredAppNotFound

	case "windows":
		if appPath == "" {
			return ErrConfiguredAppNotFound
		}
		if strings.HasPrefix(strings.ToLower(appPath), `shell:appsfolder\`) {
			return env.startCmd("explorer.exe", appPath)
		}
		execPath := appPath
		if !env.pathExists(execPath) {
			resolved, err := env.lookPath(execPath)
			if err != nil {
				return ErrConfiguredAppNotFound
			}
			execPath = resolved
		}
		return env.startCmd(execPath, target)

	default:
		if appPath != "" {
			if !env.pathExists(appPath) {
				return ErrConfiguredAppNotFound
			}
			return env.startCmd(appPath, target)
		}
		return ErrConfiguredAppNotFound
	}
}

// OpenDirInEditor opens dir in the configured Git quick-open editor ("vscode" or "zed").
func OpenDirInEditor(dir string, editor string) error {
	return openDirInEditor(dir, editor, defaultAppLaunchEnv())
}

func openDirInEditor(dir string, editor string, env appLaunchEnv) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("empty directory")
	}
	mode := config.NormalizeGitQuickOpenApp(editor)
	if mode == config.GitQuickOpenOff {
		return nil
	}

	switch env.goos {
	case "darwin":
		return openDirInEditorDarwin(dir, mode, env)
	case "linux":
		return openDirInEditorLinux(dir, mode, env)
	case "windows":
		return openDirInEditorWindows(dir, mode, env)
	default:
		return fmt.Errorf("unsupported platform %s", env.goos)
	}
}

func openDirInEditorDarwin(dir, mode string, env appLaunchEnv) error {
	var appPaths []string
	var bundleID string
	var cliNames []string

	switch mode {
	case config.GitQuickOpenZed:
		appPaths = []string{"/Applications/Zed.app"}
		if env.homeDir != "" {
			appPaths = append(appPaths, filepath.Join(env.homeDir, "Applications", "Zed.app"))
		}
		bundleID = "dev.zed.Zed"
		cliNames = []string{"zed", "/usr/local/bin/zed", "/opt/homebrew/bin/zed", "/Applications/Zed.app/Contents/MacOS/cli"}
	default:
		appPaths = []string{"/Applications/Visual Studio Code.app"}
		if env.homeDir != "" {
			appPaths = append(appPaths, filepath.Join(env.homeDir, "Applications", "Visual Studio Code.app"))
		}
		bundleID = "com.microsoft.VSCode"
		cliNames = []string{"code", "/usr/local/bin/code", "/opt/homebrew/bin/code", "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code"}
	}

	for _, p := range appPaths {
		if env.pathExists(p) {
			if err := env.runCmd("open", "-a", p, dir); err == nil {
				return nil
			}
		}
	}
	if bundleID != "" {
		if err := env.runCmd("open", "-b", bundleID, dir); err == nil {
			return nil
		}
	}
	for _, cli := range cliNames {
		resolved := cli
		if !filepath.IsAbs(cli) {
			var err error
			resolved, err = env.lookPath(cli)
			if err != nil {
				continue
			}
		} else if !env.pathExists(resolved) {
			continue
		}
		if err := env.startCmd(resolved, dir); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%s not found", EditorDisplayName(mode))
}

func openDirInEditorLinux(dir, mode string, env appLaunchEnv) error {
	var cliNames []string
	var desktopNames []string
	switch mode {
	case config.GitQuickOpenZed:
		cliNames = []string{"zed", "zeditor"}
		desktopNames = []string{"dev.zed.Zed.desktop", "zed.desktop"}
	default:
		cliNames = []string{"code"}
		desktopNames = []string{"code.desktop", "code_code.desktop", "com.visualstudio.code.desktop"}
	}

	for _, cli := range cliNames {
		if resolved, err := env.lookPath(cli); err == nil {
			if err := env.startCmd(resolved, dir); err == nil {
				return nil
			}
		}
	}

	desktopDirs := []string{
		"/usr/share/applications",
		"/usr/local/share/applications",
		"/var/lib/snapd/desktop/applications",
		"/var/lib/flatpak/exports/share/applications",
	}
	if env.homeDir != "" {
		desktopDirs = append([]string{
			filepath.Join(env.homeDir, ".local", "share", "applications"),
			filepath.Join(env.homeDir, ".local", "share", "flatpak", "exports", "share", "applications"),
		}, desktopDirs...)
	}
	if gio, err := env.lookPath("gio"); err == nil {
		for _, d := range desktopDirs {
			for _, name := range desktopNames {
				p := filepath.Join(d, name)
				if env.pathExists(p) {
					if err := env.startCmd(gio, "launch", p, dir); err == nil {
						return nil
					}
				}
			}
		}
	}
	return fmt.Errorf("%s not found", EditorDisplayName(mode))
}

func openDirInEditorWindows(dir, mode string, env appLaunchEnv) error {
	var cliNames []string
	var exeCandidates []string
	localAppData := env.envFn("LocalAppData")
	programFiles := env.envFn("ProgramFiles")

	switch mode {
	case config.GitQuickOpenZed:
		cliNames = []string{"zed.exe", "zed"}
		if localAppData != "" {
			exeCandidates = append(exeCandidates, filepath.Join(localAppData, "Programs", "Zed", "Zed.exe"))
		}
		if programFiles != "" {
			exeCandidates = append(exeCandidates, filepath.Join(programFiles, "Zed", "Zed.exe"))
		}
	default:
		cliNames = []string{"code.cmd", "code.exe", "code"}
		if localAppData != "" {
			exeCandidates = append(exeCandidates, filepath.Join(localAppData, "Programs", "Microsoft VS Code", "Code.exe"))
		}
		if programFiles != "" {
			exeCandidates = append(exeCandidates, filepath.Join(programFiles, "Microsoft VS Code", "Code.exe"))
		}
	}

	for _, cli := range cliNames {
		if resolved, err := env.lookPath(cli); err == nil {
			if err := env.startCmd(resolved, dir); err == nil {
				return nil
			}
		}
	}
	for _, exe := range exeCandidates {
		if env.pathExists(exe) {
			if err := env.startCmd(exe, dir); err == nil {
				return nil
			}
		}
	}
	return fmt.Errorf("%s not found", EditorDisplayName(mode))
}

// EditorDisplayName returns the human-readable name for a Git quick-open editor option.
func EditorDisplayName(mode string) string {
	switch config.NormalizeGitQuickOpenApp(mode) {
	case config.GitQuickOpenZed:
		return "Zed"
	default:
		return "VS Code"
	}
}

// EditorAppPath returns the local application bundle path for mode on macOS when present.
func EditorAppPath(mode string) string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	var candidates []string
	switch config.NormalizeGitQuickOpenApp(mode) {
	case config.GitQuickOpenZed:
		candidates = []string{"/Applications/Zed.app", "/Applications/Zed Preview.app"}
	default:
		candidates = []string{"/Applications/Visual Studio Code.app", "/Applications/Visual Studio Code - Insiders.app"}
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// SystemTerminalAppPath returns the macOS Terminal.app bundle path when present.
func SystemTerminalAppPath() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	for _, p := range []string{"/System/Applications/Utilities/Terminal.app", "/Applications/Utilities/Terminal.app"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
