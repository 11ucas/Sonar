package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/11ucas/sonar/internal/i18n"
	"github.com/11ucas/sonar/internal/osmenu"
	"github.com/egoist/mygo"
)

type shellOpenArgs struct {
	NewWindow bool
	Paths     []string
}

func isKnownCLICommand(arg string) bool {
	switch arg {
	case "index", "search", "daemon", "connect", "send", "version", "-v", "-h", "--help", "help":
		return true
	default:
		return false
	}
}

func isAbsAnyPath(p string) bool {
	if filepath.IsAbs(p) {
		return true
	}
	if strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, `//`) {
		return true
	}
	if len(p) >= 3 {
		c := p[0]
		if ((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')) && p[1] == ':' && (p[2] == '\\' || p[2] == '/') {
			return true
		}
	}
	return false
}

// parseShellOpenArgs interprets the command line produced by Explorer shell
// entries, file associations and Windows Jump List tasks. Paths may contain
// spaces, Chinese characters, or UNC prefixes because Windows quotes each
// substituted path argument separately.
func parseShellOpenArgs(args []string, workingDir string) (shellOpenArgs, bool) {
	var out shellOpenArgs
	recognized := false
	afterDashes := false
	for _, arg := range args {
		if arg == "" {
			continue
		}
		if !afterDashes {
			switch arg {
			case "--":
				afterDashes = true
				recognized = true
				continue
			case "--new-window":
				out.NewWindow = true
				recognized = true
				continue
			case "--open", "--activate":
				recognized = true
				continue
			}
			if strings.HasPrefix(arg, "-") {
				continue
			}
			if len(out.Paths) == 0 && isKnownCLICommand(arg) {
				return shellOpenArgs{}, false
			}
		}
		path := arg
		if workingDir != "" && !isAbsAnyPath(path) {
			path = filepath.Join(workingDir, path)
		}
		out.Paths = append(out.Paths, filepath.Clean(path))
		recognized = true
	}
	if !recognized {
		return shellOpenArgs{}, false
	}
	return out, true
}

// localOpenTarget resolves a path from a shell entry into the directory to
// browse and, for files, the file to select.
func localOpenTarget(raw string) (dir, selectFile string) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", ""
	}
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return path, ""
		}
		return filepath.Dir(path), path
	}
	if filepath.Ext(path) != "" {
		return filepath.Dir(path), path
	}
	return path, ""
}

// jumpListTasks returns the Windows taskbar Jump List Tasks category entries.
// Every task needs at least one argument for Windows to display it.
func jumpListTasks(lang string) []mygo.JumpListTask {
	tr := i18n.New(lang)
	return []mygo.JumpListTask{
		{
			Title:       tr.T("jump_list.new_window"),
			Description: tr.T("jump_list.new_window_desc"),
			Args:        []string{"--new-window"},
		},
		{
			Title:       tr.T("jump_list.open"),
			Description: tr.T("jump_list.open_desc"),
			Args:        []string{"--open"},
		},
	}
}

func applyJumpListTasks(lang string) {
	if runtime.GOOS != "windows" || !mygo.App.IsReady() {
		return
	}
	if err := mygo.App.JumpList.SetTasks(jumpListTasks(lang)); err != nil {
		log.Printf("configure taskbar Jump List: %v", err)
	}
}

func ensureWindowsShellIntegration() {
	if runtime.GOOS != "windows" {
		return
	}
	if err := osmenu.EnsureInstalled(); err != nil {
		log.Printf("sync Windows Explorer shell integration: %v", err)
	}
}
