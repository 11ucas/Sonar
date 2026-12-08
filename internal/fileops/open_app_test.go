package fileops

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/11ucas/sonar/internal/config"
)

type fakeFileInfo struct{ os.FileInfo }

func TestOpenTargetWithAppDarwin(t *testing.T) {
	var ran [][]string
	env := appLaunchEnv{
		goos: "darwin",
		statFn: func(p string) (os.FileInfo, error) {
			if p == "/Applications/Preview.app" {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		runCmd: func(name string, args ...string) error {
			ran = append(ran, append([]string{name}, args...))
			return nil
		},
	}

	err := openTargetWithApp("/tmp/photo.png", config.DefaultAppConfig{
		Name: "Preview",
		ID:   "com.apple.Preview",
		Path: "/Applications/Preview.app",
	}, env)
	if err != nil {
		t.Fatalf("openTargetWithApp failed: %v", err)
	}
	want := [][]string{{"open", "-a", "/Applications/Preview.app", "/tmp/photo.png"}}
	if !reflect.DeepEqual(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}

	// Missing app path triggers ErrConfiguredAppNotFound.
	err = openTargetWithApp("/tmp/photo.png", config.DefaultAppConfig{
		Name: "RemovedApp",
		Path: "/Applications/RemovedApp.app",
	}, env)
	if !errors.Is(err, ErrConfiguredAppNotFound) {
		t.Fatalf("expected ErrConfiguredAppNotFound, got %v", err)
	}
}

func TestOpenTargetWithAppLinuxDesktop(t *testing.T) {
	var started [][]string
	env := appLaunchEnv{
		goos: "linux",
		statFn: func(p string) (os.FileInfo, error) {
			if p == "/usr/share/applications/org.gnome.eog.desktop" {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		lookPath: func(bin string) (string, error) {
			if bin == "gio" {
				return "/usr/bin/gio", nil
			}
			return "", errors.New("not found")
		},
		startCmd: func(name string, args ...string) error {
			started = append(started, append([]string{name}, args...))
			return nil
		},
	}

	err := openTargetWithApp("/tmp/a.png", config.DefaultAppConfig{
		Name: "Image Viewer",
		ID:   "org.gnome.eog.desktop",
		Path: "/usr/share/applications/org.gnome.eog.desktop",
	}, env)
	if err != nil {
		t.Fatalf("openTargetWithApp linux failed: %v", err)
	}
	want := [][]string{{"/usr/bin/gio", "launch", "/usr/share/applications/org.gnome.eog.desktop", "/tmp/a.png"}}
	if !reflect.DeepEqual(started, want) {
		t.Fatalf("started = %v, want %v", started, want)
	}
}

func TestOpenDirInEditorDarwinAndFallback(t *testing.T) {
	var ran [][]string
	var started [][]string
	env := appLaunchEnv{
		goos:    "darwin",
		homeDir: "/Users/alice",
		statFn: func(p string) (os.FileInfo, error) {
			if p == "/Applications/Visual Studio Code.app" {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		lookPath: func(bin string) (string, error) {
			if bin == "zed" {
				return "/opt/homebrew/bin/zed", nil
			}
			return "", errors.New("not found")
		},
		runCmd: func(name string, args ...string) error {
			ran = append(ran, append([]string{name}, args...))
			// Simulate bundle ID failing for Zed so it falls back to zed CLI.
			if len(args) >= 2 && args[0] == "-b" && args[1] == "dev.zed.Zed" {
				return errors.New("bundle not found")
			}
			return nil
		},
		startCmd: func(name string, args ...string) error {
			started = append(started, append([]string{name}, args...))
			return nil
		},
	}

	if err := openDirInEditor("/Users/alice/repo", config.GitQuickOpenVSCode, env); err != nil {
		t.Fatalf("openDirInEditor vscode failed: %v", err)
	}
	wantRan := [][]string{{"open", "-a", "/Applications/Visual Studio Code.app", "/Users/alice/repo"}}
	if !reflect.DeepEqual(ran, wantRan) {
		t.Fatalf("ran = %v, want %v", ran, wantRan)
	}

	if err := openDirInEditor("/Users/alice/repo", config.GitQuickOpenZed, env); err != nil {
		t.Fatalf("openDirInEditor zed failed: %v", err)
	}
	wantStarted := [][]string{{"/opt/homebrew/bin/zed", "/Users/alice/repo"}}
	if !reflect.DeepEqual(started, wantStarted) {
		t.Fatalf("started = %v, want %v", started, wantStarted)
	}

	// Returns error if neither app nor CLI is installed.
	emptyEnv := appLaunchEnv{
		goos:     "darwin",
		statFn:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		lookPath: func(string) (string, error) { return "", errors.New("not found") },
		runCmd:   func(string, ...string) error { return errors.New("not found") },
		startCmd: func(string, ...string) error { return errors.New("not found") },
	}
	if err := openDirInEditor("/tmp/repo", config.GitQuickOpenZed, emptyEnv); err == nil {
		t.Fatal("expected error when Zed is not installed")
	}
}

func TestOpenDirInEditorWindows(t *testing.T) {
	var started [][]string
	exePath := filepath.Join(`C:\Users\alice\AppData\Local`, "Programs", "Microsoft VS Code", "Code.exe")
	env := appLaunchEnv{
		goos: "windows",
		envFn: func(k string) string {
			if k == "LocalAppData" {
				return `C:\Users\alice\AppData\Local`
			}
			return ""
		},
		statFn: func(p string) (os.FileInfo, error) {
			if p == exePath {
				return fakeFileInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		lookPath: func(string) (string, error) { return "", errors.New("not found") },
		startCmd: func(name string, args ...string) error {
			started = append(started, append([]string{name}, args...))
			return nil
		},
	}

	if err := openDirInEditor(`C:\repo`, config.GitQuickOpenVSCode, env); err != nil {
		t.Fatalf("openDirInEditor windows failed: %v", err)
	}
	want := [][]string{{exePath, `C:\repo`}}
	if !reflect.DeepEqual(started, want) {
		t.Fatalf("started = %v, want %v", started, want)
	}
}
